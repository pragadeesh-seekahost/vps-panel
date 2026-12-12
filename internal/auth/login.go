package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
)

type LoginResult struct {
	Challenge    string
	SessionToken string
	Session      Session
}

type userRow struct {
	User
	passwordHash string
	totpEnc      []byte
	lastStep     int64
	failed       int
	lockedUntil  int64
}

func (s *Service) userByEmail(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, email string) (userRow, error) {
	var u userRow
	var totp, mustChange int
	err := q.QueryRowContext(ctx, `SELECT id, email, role, password_hash, totp_secret_enc, totp_enabled, totp_last_step, failed_logins, locked_until, must_change_password
		FROM users WHERE email = ?`, email).Scan(&u.ID, &u.Email, &u.Role, &u.passwordHash, &u.totpEnc, &totp, &u.lastStep, &u.failed, &u.lockedUntil, &mustChange)
	u.TOTPEnabled = totp == 1
	u.MustChangePassword = mustChange == 1
	return u, err
}

func (s *Service) userByID(ctx context.Context, id int64) (userRow, error) {
	var email string
	if err := s.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, id).Scan(&email); err != nil {
		return userRow{}, err
	}
	return s.userByEmail(ctx, s.db, email)
}

func (s *Service) Login(ctx context.Context, email, password string, m Meta) (LoginResult, error) {
	if ok, wait := s.loginLimit.Allow("login:" + limiterKey(m.IP)); !ok {
		return LoginResult{}, &ErrRateLimited{wait}
	}
	email = format.Truncate(strings.TrimSpace(email), 254)
	u, err := s.userByEmail(ctx, s.db, email)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = VerifyPassword(password, dummyHash()) // equalise timing
		s.loginFailed(ctx, 0, email, "unknown_user", m)
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}
	if err := s.refuseLocked(u, m); err != nil {
		return LoginResult{}, err
	}
	ok, err := VerifyPassword(password, u.passwordHash)
	if err != nil {
		return LoginResult{}, err
	}
	if !ok {
		s.loginFailed(ctx, u.ID, u.Email, "bad_password", m)
		return LoginResult{}, ErrInvalidCredentials
	}
	if u.TOTPEnabled {
		challenge := newToken(32)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO login_challenges (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
			hashToken(challenge), u.ID, s.now().Add(challengeTTL).Unix()); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{Challenge: challenge}, nil
	}
	token, sess, err := s.finishLogin(ctx, u.User, m, "password")
	return LoginResult{SessionToken: token, Session: sess}, err
}

func (s *Service) VerifyMFA(ctx context.Context, challenge, code, recoveryCode string, m Meta) (string, Session, error) {
	if ok, wait := s.loginLimit.Allow("login:" + limiterKey(m.IP)); !ok {
		return "", Session{}, &ErrRateLimited{wait}
	}
	h := hashToken(challenge)
	var userID int64
	// The try is counted before the code is checked, so guesses sent at once cannot pass the limit.
	err := s.db.QueryRowContext(ctx, `UPDATE login_challenges SET attempts = attempts + 1
		WHERE token_hash = ? AND attempts < ? AND expires_at > ? RETURNING user_id`, h, challengeMaxTry, s.now().Unix()).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		s.db.ExecLogged(ctx, s.log, `DELETE FROM login_challenges WHERE token_hash = ?`, h)
		return "", Session{}, ErrChallengeExpired
	}
	if err != nil {
		return "", Session{}, err
	}
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return "", Session{}, err
	}
	if err := s.refuseLocked(u, m); err != nil {
		return "", Session{}, err
	}

	method := "totp"
	if recoveryCode != "" {
		method = "recovery_code"
		ok, err := s.useRecoveryCode(ctx, u.ID, recoveryCode)
		if err != nil {
			return "", Session{}, err
		}
		if !ok {
			return "", Session{}, s.mfaFailed(ctx, u, "bad_recovery_code", m)
		}
	} else {
		secret, err := s.box.Open(u.totpEnc, totpAAD(u.ID))
		if err != nil {
			return "", Session{}, fmt.Errorf("decrypt totp secret: %w", err)
		}
		step, ok := VerifyTOTP(string(secret), code, s.now(), u.lastStep)
		if !ok {
			return "", Session{}, s.mfaFailed(ctx, u, "bad_totp", m)
		}
		res, err := s.db.ExecContext(ctx, `UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?`, step, u.ID, step)
		if err != nil {
			return "", Session{}, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return "", Session{}, s.mfaFailed(ctx, u, "replayed_totp", m)
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE token_hash = ?`, h); err != nil {
		return "", Session{}, err
	}
	return s.finishLogin(ctx, u.User, m, method)
}

func (s *Service) mfaFailed(ctx context.Context, u userRow, reason string, m Meta) error {
	s.loginFailed(ctx, u.ID, u.Email, reason, m)
	if reason == "bad_recovery_code" {
		return ErrBadRecoveryCode
	}
	return ErrInvalidCode
}

func (s *Service) finishLogin(ctx context.Context, u User, m Meta, method string) (string, Session, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET failed_logins = 0, locked_until = 0 WHERE id = ?`, u.ID); err != nil {
		return "", Session{}, err
	}
	token, sess, err := s.createSession(ctx, u, m)
	if err != nil {
		return "", Session{}, err
	}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: u.ID, Actor: u.Email, IP: m.IP, UserAgent: m.UserAgent,
		Action: "auth.login", Result: audit.ResultOK, Details: map[string]string{"method": method}})
	return token, sess, nil
}

func (s *Service) refuseLocked(u userRow, m Meta) error {
	if wait := time.Unix(u.lockedUntil, 0).Sub(s.now()); wait > 0 {
		s.authLog.Failure(m.IP, u.Email, "locked")
		return &ErrRateLimited{wait}
	}
	return nil
}

func (s *Service) loginFailed(ctx context.Context, userID int64, email, reason string, m Meta) {
	s.authLog.Failure(m.IP, email, reason)
	entry := audit.Entry{Actor: "anonymous", IP: m.IP, UserAgent: m.UserAgent, Action: "auth.login", Target: email,
		Result: audit.ResultFailed, Details: map[string]string{"reason": reason}}
	if userID == 0 {
		s.audit.MustRecord(ctx, entry)
		return
	}
	var failed int
	if err := s.db.QueryRowContext(ctx, `UPDATE users SET failed_logins = failed_logins + 1 WHERE id = ? RETURNING failed_logins`, userID).Scan(&failed); err != nil {
		s.log.Error("count failed login", "err", err)
		return
	}
	if failed >= lockAfter {
		lock := time.Minute << min(failed-lockAfter, 6)
		if lock > maxLock {
			lock = maxLock
		}
		s.db.ExecLogged(ctx, s.log, `UPDATE users SET locked_until = ? WHERE id = ?`, s.now().Add(lock).Unix(), userID)
		entry.Details["locked_for"] = lock.String()
	}
	entry.ActorID = userID
	s.audit.MustRecord(ctx, entry)
}
