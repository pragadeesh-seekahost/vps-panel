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

// LoginResult is either a finished sign-in (SessionToken set) or a request
// for the second step (Challenge set).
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
	// The typed email ends up in the audit and auth logs: bound it.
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
	if wait := time.Unix(u.lockedUntil, 0).Sub(s.now()); wait > 0 {
		s.authLog.Failure(m.IP, email, "locked")
		return LoginResult{}, &ErrRateLimited{wait}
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
	// Only reachable after `skpanel admin disable-2fa`: the session is limited
	// to enrolling a new authenticator until TOTP is on again.
	token, sess, err := s.finishLogin(ctx, u.User, m, "password")
	return LoginResult{SessionToken: token, Session: sess}, err
}

// VerifyMFA completes a login with a TOTP code or a recovery code.
func (s *Service) VerifyMFA(ctx context.Context, challenge, code, recoveryCode string, m Meta) (string, Session, error) {
	if ok, wait := s.loginLimit.Allow("login:" + limiterKey(m.IP)); !ok {
		return "", Session{}, &ErrRateLimited{wait}
	}
	h := hashToken(challenge)
	var userID int64
	var attempts int
	var expires int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id, attempts, expires_at FROM login_challenges WHERE token_hash = ?`, h).Scan(&userID, &attempts, &expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (s.now().Unix() >= expires || attempts >= challengeMaxTry)) {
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

	method := "totp"
	if recoveryCode != "" {
		method = "recovery_code"
		ok, err := s.useRecoveryCode(ctx, u.ID, recoveryCode)
		if err != nil {
			return "", Session{}, err
		}
		if !ok {
			return "", Session{}, s.mfaFailed(ctx, h, u, "bad_recovery_code", m)
		}
	} else {
		secret, err := s.box.Open(u.totpEnc, totpAAD(u.ID))
		if err != nil {
			return "", Session{}, fmt.Errorf("decrypt totp secret: %w", err)
		}
		step, ok := VerifyTOTP(string(secret), code, s.now(), u.lastStep)
		if !ok {
			return "", Session{}, s.mfaFailed(ctx, h, u, "bad_totp", m)
		}
		// Conditional update: of two concurrent requests with the same code,
		// only one can advance the step.
		res, err := s.db.ExecContext(ctx, `UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?`, step, u.ID, step)
		if err != nil {
			return "", Session{}, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return "", Session{}, s.mfaFailed(ctx, h, u, "replayed_totp", m)
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE token_hash = ?`, h); err != nil {
		return "", Session{}, err
	}
	return s.finishLogin(ctx, u.User, m, method)
}

func (s *Service) mfaFailed(ctx context.Context, challengeHash []byte, u userRow, reason string, m Meta) error {
	s.db.ExecLogged(ctx, s.log, `UPDATE login_challenges SET attempts = attempts + 1 WHERE token_hash = ?`, challengeHash)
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

// loginFailed counts a failure and locks the account with exponential
// backoff after lockAfter consecutive failures.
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
