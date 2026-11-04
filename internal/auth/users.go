package auth

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
)

const (
	ErrUserExists     Message = "An account with that email already exists."
	ErrInvalidRole    Message = "Choose a role: admin, site manager or viewer."
	ErrCannotManage   Message = "You can't change that account."
	ErrNeedSites      Message = "Choose at least one site for this account."
	ErrUnknownSite    Message = "One of the chosen sites no longer exists."
	MaxUsers                  = 200
	ErrTooManyUsers   Message = "This server has the maximum number of accounts."
	ErrPasswordChange Message = "Choose a new password to continue."
)

// UserInfo is an account as shown on the Users page.
type UserInfo struct {
	User
	SiteIDs   []int64    `json:"site_ids"`
	CreatedAt time.Time  `json:"created_at"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
}

// ScopedRole reports whether role sees only the sites it is given.
func ScopedRole(role string) bool { return role == RoleSiteManager || role == RoleViewer }

// canManage reports whether actor may create, change or delete an account
// with role target. The owner manages everyone else; admins manage site
// managers and viewers.
func canManage(actor User, target string) bool {
	switch actor.Role {
	case RoleOwner:
		return target != RoleOwner
	case RoleAdmin:
		return ScopedRole(target)
	}
	return false
}

func (s *Service) siteIDs(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, userID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT site_id FROM user_site_scopes WHERE user_id = ? ORDER BY site_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SiteScopes returns the sites a scoped account may see.
func (s *Service) SiteScopes(ctx context.Context, userID int64) ([]int64, error) {
	return s.siteIDs(ctx, s.db, userID)
}

// ListUsers returns every account, the owner first.
func (s *Service) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.email, u.role, u.totp_enabled, u.must_change_password, u.created_at,
			(SELECT MAX(last_seen_at) FROM sessions WHERE user_id = u.id)
		FROM users u ORDER BY CASE u.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 WHEN 'site_manager' THEN 2 ELSE 3 END, u.email`)
	if err != nil {
		return nil, err
	}
	var out []UserInfo
	for rows.Next() {
		var u UserInfo
		var totp, must int
		var created int64
		var seen sql.NullInt64
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &totp, &must, &created, &seen); err != nil {
			rows.Close()
			return nil, err
		}
		u.TOTPEnabled, u.MustChangePassword = totp == 1, must == 1
		u.CreatedAt = time.Unix(created, 0).UTC()
		if seen.Valid {
			t := time.Unix(seen.Int64, 0).UTC()
			u.LastSeen = &t
		}
		out = append(out, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].SiteIDs, err = s.siteIDs(ctx, s.db, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func validRole(role string) bool {
	return slices.Contains([]string{RoleAdmin, RoleSiteManager, RoleViewer}, role)
}

func setScopes(ctx context.Context, tx *sql.Tx, userID int64, role string, siteIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_site_scopes WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if !ScopedRole(role) {
		return nil
	}
	if len(siteIDs) == 0 {
		return ErrNeedSites
	}
	for _, id := range siteIDs {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sites WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrUnknownSite
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_site_scopes (user_id, site_id) VALUES (?, ?)`, userID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) record(ctx context.Context, actor Session, m Meta, action, target string, details map[string]string) {
	s.audit.MustRecord(ctx, audit.Entry{ActorID: actor.User.ID, Actor: actor.User.Email, IP: m.IP, UserAgent: m.UserAgent,
		Action: action, Target: target, Details: details, Result: audit.ResultOK})
}

func idsString(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

// CreateUser adds an account with a temporary password (returned once) that
// must be changed at first sign-in. Admins must also set up two-step login.
func (s *Service) CreateUser(ctx context.Context, actor Session, email, role string, siteIDs []int64, m Meta) (User, string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return User{}, "", err
	}
	if !validRole(role) {
		return User{}, "", ErrInvalidRole
	}
	if !canManage(actor.User, role) {
		return User{}, "", ErrCannotManage
	}
	password := newHumanCode(4, 4)
	h, err := HashPassword(password)
	if err != nil {
		return User{}, "", err
	}
	u := User{Email: email, Role: role, MustChangePassword: true}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
			return err
		}
		if n >= MaxUsers {
			return ErrTooManyUsers
		}
		if _, err := s.userByEmail(ctx, tx, email); err == nil {
			return ErrUserExists
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		now := s.now().Unix()
		res, err := tx.ExecContext(ctx, `INSERT INTO users (email, password_hash, role, must_change_password, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?)`,
			email, h, role, now, now)
		if err != nil {
			return err
		}
		if u.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return setScopes(ctx, tx, u.ID, role, siteIDs)
	})
	if err != nil {
		return User{}, "", err
	}
	s.record(ctx, actor, m, "user.create", email, map[string]string{"role": role, "sites": idsString(siteIDs)})
	return u, password, nil
}

func (s *Service) managedUser(ctx context.Context, actor Session, id int64) (userRow, error) {
	if id == actor.User.ID {
		return userRow{}, ErrCannotManage
	}
	u, err := s.userByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return userRow{}, ErrNotFound
	}
	if err != nil {
		return userRow{}, err
	}
	if !canManage(actor.User, u.Role) {
		return userRow{}, ErrCannotManage
	}
	return u, nil
}

// UpdateUser changes an account's role and sites and signs it out, so the
// new rights apply at once.
func (s *Service) UpdateUser(ctx context.Context, actor Session, id int64, role string, siteIDs []int64, m Meta) error {
	u, err := s.managedUser(ctx, actor, id)
	if err != nil {
		return err
	}
	if !validRole(role) {
		return ErrInvalidRole
	}
	if !canManage(actor.User, role) {
		return ErrCannotManage
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET role = ?, updated_at = ? WHERE id = ?`, role, s.now().Unix(), id); err != nil {
			return err
		}
		if err := setScopes(ctx, tx, id, role, siteIDs); err != nil {
			return err
		}
		if role != u.Role {
			_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.record(ctx, actor, m, "user.update", u.Email, map[string]string{"role": role, "previous_role": u.Role, "sites": idsString(siteIDs)})
	return nil
}

// DeleteUser removes an account and its sessions.
func (s *Service) DeleteUser(ctx context.Context, actor Session, id int64, m Meta) error {
	u, err := s.managedUser(ctx, actor, id)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return err
	}
	s.record(ctx, actor, m, "user.delete", u.Email, map[string]string{"role": u.Role})
	return nil
}

// ResetUserPassword gives an account a new temporary password (returned
// once), clears its lockout and signs it out.
func (s *Service) ResetUserPassword(ctx context.Context, actor Session, id int64, m Meta) (string, error) {
	u, err := s.managedUser(ctx, actor, id)
	if err != nil {
		return "", err
	}
	password := newHumanCode(4, 4)
	h, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 1, failed_logins = 0, locked_until = 0, updated_at = ? WHERE id = ?`,
			h, s.now().Unix(), id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id)
		return err
	})
	if err != nil {
		return "", err
	}
	s.record(ctx, actor, m, "user.password_reset", u.Email, nil)
	return password, nil
}

// ResetUserTOTP removes an account's two-step login (a lost phone) and
// signs it out; admins must set it up again at next sign-in.
func (s *Service) ResetUserTOTP(ctx context.Context, actor Session, id int64, m Meta) error {
	u, err := s.managedUser(ctx, actor, id)
	if err != nil {
		return err
	}
	if err := s.DisableTOTP(ctx, u.Email); err != nil {
		return err
	}
	s.record(ctx, actor, m, "user.totp_reset", u.Email, nil)
	return nil
}
