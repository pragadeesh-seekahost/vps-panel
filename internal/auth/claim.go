package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"rsc.io/qr"
)

type claimTicket struct {
	method   string // how ownership was proven, for the audit log
	secret   string
	expires  time.Time
	attempts int
}

func (s *Service) IsClaimed(ctx context.Context) (bool, error) {
	var at int64
	err := s.db.QueryRowContext(ctx, `SELECT claimed_at FROM claim WHERE id = 1`).Scan(&at)
	return at > 0, err
}

// EnsureClaimToken makes sure an unclaimed server has a valid claim code and
// that the code file exists. On a claimed server it removes the file.
func (s *Service) EnsureClaimToken(ctx context.Context) error {
	var hash []byte
	var expires, claimed int64
	if err := s.db.QueryRowContext(ctx, `SELECT token_hash, expires_at, claimed_at FROM claim WHERE id = 1`).Scan(&hash, &expires, &claimed); err != nil {
		return err
	}
	if claimed > 0 {
		if err := os.Remove(s.claimTokenFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	_, statErr := os.Stat(s.claimTokenFile)
	if hash != nil && s.now().Unix() < expires && statErr == nil {
		return nil
	}
	_, err := s.RegenerateClaimToken(ctx)
	return err
}

// RegenerateClaimToken issues a new claim code, invalidating the old one.
func (s *Service) RegenerateClaimToken(ctx context.Context) (string, error) {
	if claimed, err := s.IsClaimed(ctx); err != nil {
		return "", err
	} else if claimed {
		return "", ErrAlreadyClaimed
	}
	token := newHumanCode(4, 4)
	expires := s.now().Add(claimTokenTTL)
	if _, err := s.db.ExecContext(ctx, `UPDATE claim SET token_hash = ?, expires_at = ? WHERE id = 1`,
		hashToken(normalizeCode(token)), expires.Unix()); err != nil {
		return "", err
	}
	if err := writeSecretFile(s.claimTokenFile, token+"\n"); err != nil {
		return "", err
	}
	s.log.Info("claim code issued", "expires", expires.UTC().Format(time.RFC3339))
	return token, nil
}

// ClaimToken returns the current plaintext claim code from its file.
func (s *Service) ClaimToken() (string, error) {
	b, err := os.ReadFile(s.claimTokenFile)
	return strings.TrimSpace(string(b)), err
}

// ClaimStart is returned after a correct claim code: the browser shows the
// TOTP secret so the owner can add it to an authenticator app.
type ClaimStart struct {
	Ticket     string `json:"ticket"`
	TOTPSecret string `json:"totp_secret"`
	TOTPURI    string `json:"totp_uri"`
	QRCode     string `json:"qr_code"` // data: URL (PNG)
}

// ClaimProof is how the visitor proves they own the server: the claim code,
// or root's password when that option is enabled.
type ClaimProof struct {
	Code         string
	RootPassword string
}

// RootPasswordClaimAvailable reports whether claiming with root's password
// is possible right now.
func (s *Service) RootPasswordClaimAvailable(ctx context.Context) bool {
	if s.rootPassword == nil {
		return false
	}
	ok, err := s.rootPassword.Available(ctx)
	if err != nil {
		s.log.Warn("root password status", "err", err)
	}
	return err == nil && ok
}

func (s *Service) StartClaim(ctx context.Context, proof ClaimProof, m Meta) (ClaimStart, error) {
	if ok, wait := s.claimLimit.Allow("claim:" + limiterKey(m.IP)); !ok {
		return ClaimStart{}, &ErrRateLimited{wait}
	}
	var hash []byte
	var expires, claimed int64
	if err := s.db.QueryRowContext(ctx, `SELECT token_hash, expires_at, claimed_at FROM claim WHERE id = 1`).Scan(&hash, &expires, &claimed); err != nil {
		return ClaimStart{}, err
	}
	if claimed > 0 {
		return ClaimStart{}, ErrAlreadyClaimed
	}
	method := "claim_code"
	if proof.RootPassword != "" {
		method = "root_password"
		if !s.RootPasswordClaimAvailable(ctx) {
			return ClaimStart{}, ErrRootPasswordUnavailable
		}
		ok, err := s.rootPassword.Verify(ctx, proof.RootPassword)
		if err != nil {
			return ClaimStart{}, err
		}
		if !ok {
			s.authLog.Failure(m.IP, "root", "bad_root_password")
			s.audit.MustRecord(ctx, audit.Entry{Actor: "anonymous", IP: m.IP, UserAgent: m.UserAgent, Action: "panel.claim_code", Result: audit.ResultFailed, Details: map[string]string{"method": method}})
			return ClaimStart{}, ErrInvalidRootPassword
		}
	} else if hash == nil || s.now().Unix() >= expires || subtle.ConstantTimeCompare(hash, hashToken(normalizeCode(proof.Code))) != 1 {
		s.authLog.Failure(m.IP, "-", "bad_claim_code")
		s.audit.MustRecord(ctx, audit.Entry{Actor: "anonymous", IP: m.IP, UserAgent: m.UserAgent, Action: "panel.claim_code", Result: audit.ResultFailed, Details: map[string]string{"method": method}})
		return ClaimStart{}, ErrInvalidClaimToken
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		return ClaimStart{}, err
	}
	ticket := newToken(32)
	s.mu.Lock()
	s.pruneTicketsLocked()
	s.tickets[ticket] = &claimTicket{secret: secret, expires: s.now().Add(claimTicketTTL), method: method}
	s.mu.Unlock()
	return s.totpSetup(ticket, secret, "owner")
}

func (s *Service) totpSetup(ticket, secret, account string) (ClaimStart, error) {
	uri := TOTPURI(secret, totpIssuer, account)
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return ClaimStart{}, err
	}
	return ClaimStart{
		Ticket:     ticket,
		TOTPSecret: secret,
		TOTPURI:    uri,
		QRCode:     "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
	}, nil
}

// ClaimComplete is the result of a successful claim.
type ClaimComplete struct {
	SessionToken  string
	Session       Session
	RecoveryCodes []string
}

// CompleteClaim creates the owner account, enables TOTP and signs in.
func (s *Service) CompleteClaim(ctx context.Context, ticket, email, password, code string, m Meta) (ClaimComplete, error) {
	t, ok := s.useTicket(ticket)
	if !ok {
		return ClaimComplete{}, ErrTicketExpired
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return ClaimComplete{}, err
	}
	if err := CheckPasswordPolicy(password, email); err != nil {
		return ClaimComplete{}, err
	}
	step, valid := VerifyTOTP(t.secret, code, s.now(), 0)
	if !valid {
		return ClaimComplete{}, ErrInvalidCode
	}
	pwHash, err := HashPassword(password)
	if err != nil {
		return ClaimComplete{}, err
	}
	codes := make([]string, recoveryCodeN)
	for i := range codes {
		codes[i] = newHumanCode(3, 4)
	}
	userID, err := s.insertOwner(ctx, email, pwHash, step, t.secret, codes)
	if err != nil {
		return ClaimComplete{}, err
	}
	s.mu.Lock()
	delete(s.tickets, ticket)
	s.mu.Unlock()
	if err := os.Remove(s.claimTokenFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Warn("remove claim code file", "err", err)
	}
	user := User{ID: userID, Email: email, Role: RoleOwner, TOTPEnabled: true}
	s.audit.MustRecord(ctx, audit.Entry{ActorID: userID, Actor: email, IP: m.IP, UserAgent: m.UserAgent, Action: "panel.claim", Result: audit.ResultOK, Details: map[string]string{"method": t.method}})
	token, sess, err := s.createSession(ctx, user, m)
	if err != nil {
		return ClaimComplete{}, err
	}
	return ClaimComplete{SessionToken: token, Session: sess, RecoveryCodes: codes}, nil
}

// useTicket counts one attempt on a claim ticket; an expired or overused
// ticket is gone.
func (s *Service) useTicket(ticket string) (claimTicket, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tickets[ticket]
	if !ok {
		return claimTicket{}, false
	}
	t.attempts++
	if s.now().After(t.expires) || t.attempts > ticketMaxTry {
		delete(s.tickets, ticket)
		return claimTicket{}, false
	}
	return *t, true
}

// insertOwner stores the owner, unless someone claimed the panel first.
func (s *Service) insertOwner(ctx context.Context, email, pwHash string, step int64, secret string, codes []string) (int64, error) {
	now := s.now().Unix()
	var userID int64
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		var claimed int64
		if err := tx.QueryRowContext(ctx, `SELECT claimed_at FROM claim WHERE id = 1`).Scan(&claimed); err != nil {
			return err
		}
		if claimed > 0 {
			return ErrAlreadyClaimed
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO users (email, password_hash, role, totp_enabled, totp_last_step, created_at, updated_at)
			VALUES (?, ?, 'owner', 1, ?, ?, ?)`, email, pwHash, step, now, now)
		if err != nil {
			return err
		}
		if userID, err = res.LastInsertId(); err != nil {
			return err
		}
		enc, err := s.box.Seal([]byte(secret), totpAAD(userID))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET totp_secret_enc = ? WHERE id = ?`, enc, userID); err != nil {
			return err
		}
		if err := insertRecoveryCodes(ctx, tx, userID, codes); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE claim SET claimed_at = ?, token_hash = NULL, expires_at = 0 WHERE id = 1`, now)
		return err
	})
	return userID, err
}

func (s *Service) pruneTicketsLocked() {
	for k, t := range s.tickets {
		if s.now().After(t.expires) {
			delete(s.tickets, k)
		}
	}
}
