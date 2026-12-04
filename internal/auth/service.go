package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

const (
	SessionIdle     = 30 * time.Minute
	SessionAbsolute = 12 * time.Hour
	// ConfirmWindow is how long a password entry (or the sign-in itself)
	// unlocks sensitive actions.
	ConfirmWindow = 10 * time.Minute
	touchEvery    = time.Minute

	claimTokenTTL    = 7 * 24 * time.Hour
	claimTicketTTL   = 30 * time.Minute
	challengeTTL     = 5 * time.Minute
	challengeMaxTry  = 5
	ticketMaxTry     = 10
	lockAfter        = 5
	maxLock          = time.Hour
	recoveryCodeN    = 10
	totpIssuer       = "SeekaDock"
	sessionTokenSize = 32
)

// Roles.
const (
	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleSiteManager = "site_manager"
	RoleViewer      = "viewer"
)

type User struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	// MustChangePassword is set for accounts with a temporary password.
	MustChangePassword bool `json:"must_change_password"`
}

// Session is an authenticated browser session.
type Session struct {
	PublicID  string    `json:"id"`
	User      User      `json:"user"`
	CSRFToken string    `json:"-"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	ExpiresAt time.Time `json:"expires_at"`
	// ConfirmedUntil: sensitive actions are allowed until then.
	ConfirmedUntil time.Time `json:"-"`
}

// Meta describes the request an action came from.
type Meta struct {
	IP        string
	UserAgent string
}

type Service struct {
	db             *store.DB
	box            *secretbox.Box
	audit          *audit.Log
	authLog        *AuthLog
	log            *slog.Logger
	claimTokenFile string
	rootPassword   RootPasswordChecker
	now            func() time.Time

	loginLimit *Limiter
	claimLimit *Limiter

	mu      sync.Mutex
	tickets map[string]*claimTicket // in memory: a restart simply restarts the claim wizard
}

type claimTicket struct {
	method   string // how ownership was proven, for the audit log
	secret   string
	expires  time.Time
	attempts int
}

// RootPasswordChecker verifies root's system password (through the agent).
type RootPasswordChecker interface {
	Available(ctx context.Context) (bool, error)
	Verify(ctx context.Context, password string) (bool, error)
}

type Config struct {
	DB             *store.DB
	Box            *secretbox.Box
	Audit          *audit.Log
	AuthLog        *AuthLog
	Log            *slog.Logger
	ClaimTokenFile string // plaintext claim code for the owner to read (0600)
	// RootPassword, when set, lets the owner claim with root's password
	// instead of the claim code.
	RootPassword RootPasswordChecker
}

func NewService(c Config) *Service {
	return &Service{
		db: c.DB, box: c.Box, audit: c.Audit, authLog: c.AuthLog, log: c.Log,
		claimTokenFile: c.ClaimTokenFile,
		rootPassword:   c.RootPassword,
		now:            time.Now,
		loginLimit:     NewLimiter(10, 30*time.Second),
		claimLimit:     NewLimiter(5, time.Minute),
		tickets:        map[string]*claimTicket{},
	}
}

// ---------------------------------------------------------------- claim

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

// ---------------------------------------------------------------- login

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

// ---------------------------------------------------------------- sessions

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

// ---------------------------------------------------------------- account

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

// ---------------------------------------------------------------- recovery (CLI, run as root on the server)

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

// Cleanup removes expired sessions and challenges and prunes rate limiters.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.now().Unix()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR last_seen_at <= ?`, now, now-int64(SessionIdle.Seconds())); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE expires_at <= ?`, now); err != nil {
		return err
	}
	s.loginLimit.Prune()
	s.claimLimit.Prune()
	s.mu.Lock()
	s.pruneTicketsLocked()
	s.mu.Unlock()
	return nil
}

// ---------------------------------------------------------------- helpers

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

func totpAAD(userID int64) []byte { return []byte("totp:user:" + strconv.FormatInt(userID, 10)) }

func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 254 || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func writeSecretFile(path, content string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
