package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
)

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
		if err := updateUser(ctx, tx, u.ID, `password_hash = ?, failed_logins = 0, locked_until = 0, updated_at = ?`, h, s.now().Unix()); err != nil {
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

func (s *Service) DisableTOTP(ctx context.Context, email string) error {
	u, err := s.userByEmail(ctx, s.db, strings.TrimSpace(email))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.clearTOTP(ctx, u.ID); err != nil {
		return err
	}
	s.audit.MustRecord(ctx, audit.Entry{Actor: "cli", IP: "local", Action: "auth.totp_disable", Target: u.Email, Result: audit.ResultOK})
	return nil
}

func (s *Service) clearTOTP(ctx context.Context, userID int64) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		if err := updateUser(ctx, tx, userID, `totp_enabled = 0, totp_secret_enc = NULL, totp_last_step = 0, failed_logins = 0, locked_until = 0, updated_at = ?`, s.now().Unix()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}

func (s *Service) OwnerEmail(ctx context.Context) (string, error) {
	var email string
	err := s.db.QueryRowContext(ctx, `SELECT email FROM users WHERE role = 'owner'`).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return email, err
}
