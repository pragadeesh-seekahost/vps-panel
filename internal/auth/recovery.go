package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
)

// ResetPassword sets a random password for the account, clears its lockout
// and signs out all its sessions. It returns the new password.
func (s *Service) ResetPassword(ctx context.Context, email string) (string, error) {
	u, err := s.userByEmail(ctx, s.db, strings.TrimSpace(email))
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	password := newHumanCode(5, 4)
	h, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, failed_logins = 0, locked_until = 0, updated_at = ? WHERE id = ?`, h, s.now().Unix(), u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, u.ID)
		return err
	})
	if err != nil {
		return "", err
	}
	s.audit.MustRecord(ctx, audit.Entry{Actor: "cli", IP: "local", Action: "auth.password_reset", Target: u.Email, Result: audit.ResultOK})
	return password, nil
}

// DisableTOTP turns off two-step login for the account and signs it out. On
// next sign-in the user must enrol a new authenticator before doing anything else.
func (s *Service) DisableTOTP(ctx context.Context, email string) error {
	u, err := s.userByEmail(ctx, s.db, strings.TrimSpace(email))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET totp_enabled = 0, totp_secret_enc = NULL, totp_last_step = 0, failed_logins = 0, locked_until = 0, updated_at = ? WHERE id = ?`, s.now().Unix(), u.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, u.ID)
		return err
	})
	if err != nil {
		return err
	}
	s.audit.MustRecord(ctx, audit.Entry{Actor: "cli", IP: "local", Action: "auth.totp_disable", Target: u.Email, Result: audit.ResultOK})
	return nil
}

// OwnerEmail returns the owner's email ("" when unclaimed).
func (s *Service) OwnerEmail(ctx context.Context) (string, error) {
	var email string
	err := s.db.QueryRowContext(ctx, `SELECT email FROM users WHERE role = 'owner'`).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return email, err
}
