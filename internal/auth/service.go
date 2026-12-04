package auth

import (
	"context"
	"log/slog"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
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
