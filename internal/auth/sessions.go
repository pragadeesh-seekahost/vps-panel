package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
)

func (s *Service) createSession(ctx context.Context, u User, m Meta) (string, Session, error) {
	token := newToken(sessionTokenSize)
	now := s.now()
	sess := Session{
		PublicID:  newToken(12),
		User:      u,
		CSRFToken: newToken(32),
		IP:        m.IP,
		UserAgent: format.Truncate(m.UserAgent, 300),
		CreatedAt: now.UTC().Truncate(time.Second),
		LastSeen:  now.UTC().Truncate(time.Second),
		ExpiresAt: now.Add(SessionAbsolute).UTC().Truncate(time.Second),
		// Signing in has just proved the password.
		ConfirmedUntil: now.Add(ConfirmWindow).UTC().Truncate(time.Second),
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, public_id, user_id, csrf_token, ip, user_agent, created_at, last_seen_at, expires_at, confirmed_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		hashToken(token), sess.PublicID, u.ID, sess.CSRFToken, sess.IP, sess.UserAgent, now.Unix(), now.Unix(), sess.ExpiresAt.Unix(), sess.ConfirmedUntil.Unix())
	return token, sess, err
}

// Authenticate resolves a session cookie, enforcing idle and absolute timeouts.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrSessionInvalid
	}
	h := hashToken(token)
	var sess Session
	var created, lastSeen, expires, confirmed int64
	var totp, mustChange int
	err := s.db.QueryRowContext(ctx, `SELECT s.public_id, s.csrf_token, s.ip, s.user_agent, s.created_at, s.last_seen_at, s.expires_at, s.confirmed_until,
			u.id, u.email, u.role, u.totp_enabled, u.must_change_password
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`, h).Scan(
		&sess.PublicID, &sess.CSRFToken, &sess.IP, &sess.UserAgent, &created, &lastSeen, &expires, &confirmed,
		&sess.User.ID, &sess.User.Email, &sess.User.Role, &totp, &mustChange)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrSessionInvalid
	}
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	if now.Unix() >= expires || now.Sub(time.Unix(lastSeen, 0)) > SessionIdle {
		s.db.ExecLogged(ctx, s.log, `DELETE FROM sessions WHERE token_hash = ?`, h)
		return Session{}, ErrSessionInvalid
	}
	if now.Sub(time.Unix(lastSeen, 0)) > touchEvery {
		if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, now.Unix(), h); err != nil {
			return Session{}, err
		}
		lastSeen = now.Unix()
	}
	sess.User.TOTPEnabled = totp == 1
	sess.User.MustChangePassword = mustChange == 1
	sess.CreatedAt, sess.LastSeen, sess.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(lastSeen, 0).UTC(), time.Unix(expires, 0).UTC()
	sess.ConfirmedUntil = time.Unix(confirmed, 0).UTC()
	return sess, nil
}

// Confirmed reports whether the session may take sensitive actions now.
func (s *Service) Confirmed(sess Session) bool { return s.now().Before(sess.ConfirmedUntil) }

// checkPassword verifies the signed-in user's password for a sensitive
// step. Wrong guesses count like failed sign-ins (rate limit, lockout), so
// a stolen session cannot be used to guess the password.
func (s *Service) checkPassword(ctx context.Context, sess Session, password, reason string, m Meta) (userRow, error) {
	if ok, wait := s.loginLimit.Allow("login:" + limiterKey(m.IP)); !ok {
		return userRow{}, &ErrRateLimited{wait}
	}
	u, err := s.userByID(ctx, sess.User.ID)
	if err != nil {
		return userRow{}, err
	}
	if wait := time.Unix(u.lockedUntil, 0).Sub(s.now()); wait > 0 {
		s.authLog.Failure(m.IP, u.Email, "locked")
		return userRow{}, &ErrRateLimited{wait}
	}
	ok, err := VerifyPassword(password, u.passwordHash)
	if err != nil {
		return userRow{}, err
	}
	if !ok {
		s.loginFailed(ctx, u.ID, u.Email, reason, m)
		return userRow{}, ErrWrongPassword
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET failed_logins = 0, locked_until = 0 WHERE id = ?`, u.ID); err != nil {
		return userRow{}, err
	}
	return u, nil
}

// ConfirmPassword unlocks sensitive actions for ConfirmWindow.
func (s *Service) ConfirmPassword(ctx context.Context, sess Session, password string, m Meta) (time.Time, error) {
	u, err := s.checkPassword(ctx, sess, password, "bad_password_confirm", m)
	if err != nil {
		return time.Time{}, err
	}
	until := s.now().Add(ConfirmWindow).UTC().Truncate(time.Second)
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET confirmed_until = ? WHERE public_id = ? AND user_id = ?`, until.Unix(), sess.PublicID, u.ID); err != nil {
		return time.Time{}, err
	}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: u.ID, Actor: u.Email, IP: m.IP, UserAgent: m.UserAgent, Action: "auth.password_confirm", Result: audit.ResultOK})
	return until, nil
}

func (s *Service) Logout(ctx context.Context, token string, sess Session, m Meta) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token)); err != nil {
		return err
	}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: sess.User.ID, Actor: sess.User.Email, IP: m.IP, UserAgent: m.UserAgent, Action: "auth.logout", Result: audit.ResultOK})
	return nil
}

// ListSessions returns the user's active sessions, newest first.
func (s *Service) ListSessions(ctx context.Context, userID int64) ([]Session, error) {
	cutoff := s.now().Add(-SessionIdle).Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT public_id, ip, user_agent, created_at, last_seen_at, expires_at FROM sessions
		WHERE user_id = ? AND expires_at > ? AND last_seen_at > ? ORDER BY last_seen_at DESC`, userID, s.now().Unix(), cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var x Session
		var c, l, e int64
		if err := rows.Scan(&x.PublicID, &x.IP, &x.UserAgent, &c, &l, &e); err != nil {
			return nil, err
		}
		x.CreatedAt, x.LastSeen, x.ExpiresAt = time.Unix(c, 0).UTC(), time.Unix(l, 0).UTC(), time.Unix(e, 0).UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) RevokeSession(ctx context.Context, actor Session, publicID string, m Meta) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE public_id = ? AND user_id = ?`, publicID, actor.User.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: actor.User.ID, Actor: actor.User.Email, IP: m.IP, UserAgent: m.UserAgent,
		Action: "auth.session_revoke", Target: publicID, Result: audit.ResultOK})
	return nil
}
