package auth

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
)

// ChangePassword verifies the current password, sets the new one and signs
// out every other session.
func (s *Service) ChangePassword(ctx context.Context, sess Session, current, next string, m Meta) error {
	u, err := s.checkPassword(ctx, sess, current, "bad_password_change", m)
	if err != nil {
		return err
	}
	if err := CheckPasswordPolicy(next, u.Email); err != nil {
		return err
	}
	h, err := HashPassword(next)
	if err != nil {
		return err
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 0, updated_at = ? WHERE id = ?`, h, s.now().Unix(), u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND public_id != ?`, u.ID, sess.PublicID)
		return err
	})
	if err != nil {
		return err
	}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: u.ID, Actor: u.Email, IP: m.IP, UserAgent: m.UserAgent, Action: "auth.password_change", Result: audit.ResultOK})
	return nil
}

// RegenerateRecoveryCodes replaces all recovery codes after re-checking the password.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, sess Session, password string, m Meta) ([]string, error) {
	u, err := s.checkPassword(ctx, sess, password, "bad_password_confirm", m)
	if err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodeN)
	for i := range codes {
		codes[i] = newHumanCode(3, 4)
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, u.ID); err != nil {
			return err
		}
		return insertRecoveryCodes(ctx, tx, u.ID, codes)
	})
	if err != nil {
		return nil, err
	}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: u.ID, Actor: u.Email, IP: m.IP, UserAgent: m.UserAgent, Action: "auth.recovery_codes_regenerate", Result: audit.ResultOK})
	return codes, nil
}

// RecoveryCodesLeft counts unused recovery codes.
func (s *Service) RecoveryCodesLeft(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_codes WHERE user_id = ? AND used_at = 0`, userID).Scan(&n)
	return n, err
}

// StartTOTPEnrollment issues a new secret for a signed-in user without TOTP
// (after a CLI reset). The secret is held server-side until confirmed.
func (s *Service) StartTOTPEnrollment(ctx context.Context, sess Session) (ClaimStart, error) {
	if sess.User.TOTPEnabled {
		return ClaimStart{}, ErrTOTPAlreadyEnabled
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		return ClaimStart{}, err
	}
	ticket := newToken(32)
	s.mu.Lock()
	s.pruneTicketsLocked()
	s.tickets["enroll:"+strconv.FormatInt(sess.User.ID, 10)+":"+ticket] = &claimTicket{secret: secret, expires: s.now().Add(claimTicketTTL)}
	s.mu.Unlock()
	return s.totpSetup(ticket, secret, sess.User.Email)
}

// ConfirmTOTPEnrollment turns TOTP on once the user proves their app works,
// and issues fresh recovery codes.
func (s *Service) ConfirmTOTPEnrollment(ctx context.Context, sess Session, ticket, code string, m Meta) ([]string, error) {
	key := "enroll:" + strconv.FormatInt(sess.User.ID, 10) + ":" + ticket
	s.mu.Lock()
	t, ok := s.tickets[key]
	if ok && s.now().After(t.expires) {
		delete(s.tickets, key)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return nil, ErrTicketExpired
	}
	step, valid := VerifyTOTP(t.secret, code, s.now(), 0)
	if !valid {
		return nil, ErrInvalidCode
	}
	enc, err := s.box.Seal([]byte(t.secret), totpAAD(sess.User.ID))
	if err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodeN)
	for i := range codes {
		codes[i] = newHumanCode(3, 4)
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET totp_secret_enc = ?, totp_enabled = 1, totp_last_step = ?, updated_at = ? WHERE id = ?`,
			enc, step, s.now().Unix(), sess.User.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, sess.User.ID); err != nil {
			return err
		}
		return insertRecoveryCodes(ctx, tx, sess.User.ID, codes)
	})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	delete(s.tickets, key)
	s.mu.Unlock()
	s.audit.MustRecord(ctx, audit.Entry{ActorID: sess.User.ID, Actor: sess.User.Email, IP: m.IP, UserAgent: m.UserAgent, Action: "auth.totp_enable", Result: audit.ResultOK})
	return codes, nil
}

func (s *Service) useRecoveryCode(ctx context.Context, userID int64, code string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE recovery_codes SET used_at = ? WHERE user_id = ? AND code_hash = ? AND used_at = 0`,
		s.now().Unix(), userID, hashToken(normalizeCode(code)))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func insertRecoveryCodes(ctx context.Context, tx *sql.Tx, userID int64, codes []string) error {
	for _, c := range codes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, userID, hashToken(normalizeCode(c))); err != nil {
			return err
		}
	}
	return nil
}
