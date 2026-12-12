package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type fixture struct {
	svc   *Service
	db    *store.DB
	audit *audit.Log
	dir   string
	clock *time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	box, _ := secretbox.New(make([]byte, 32))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	al := audit.New(db, log, "")
	svc := NewService(Config{DB: db, Box: box, Audit: al, AuthLog: NewAuthLog(filepath.Join(dir, "auth.log")), Log: log,
		ClaimTokenFile: filepath.Join(dir, "claim-token")})
	clock := time.Unix(1_800_000_000, 0)
	svc.now = func() time.Time { return clock }
	svc.loginLimit.now = svc.now
	svc.claimLimit.now = svc.now
	return &fixture{svc: svc, db: db, audit: al, dir: dir, clock: &clock}
}

func (f *fixture) advance(d time.Duration) { *f.clock = f.clock.Add(d) }

var meta = Meta{IP: "203.0.113.9", UserAgent: "test"}

const (
	ownerEmail = "owner@example.com"
	ownerPass  = "tidy-lamp-orbit-91"
)

func (f *fixture) claim(t *testing.T) (string, ClaimComplete) {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.EnsureClaimToken(ctx); err != nil {
		t.Fatal(err)
	}
	token, err := f.svc.ClaimToken()
	if err != nil {
		t.Fatal(err)
	}
	start, err := f.svc.StartClaim(ctx, ClaimProof{Code: strings.ToUpper(token)}, meta)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := TOTPCode(start.TOTPSecret, TOTPStep(f.svc.now()))
	done, err := f.svc.CompleteClaim(ctx, start.Ticket, ownerEmail, ownerPass, code, meta)
	if err != nil {
		t.Fatal(err)
	}
	return start.TOTPSecret, done
}

func TestClaimFlow(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if claimed, _ := f.svc.IsClaimed(ctx); claimed {
		t.Fatal("fresh server reports claimed")
	}
	f.svc.EnsureClaimToken(ctx)
	st, err := os.Stat(filepath.Join(f.dir, "claim-token"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("claim token file: %v %v", st, err)
	}
	if _, err := f.svc.StartClaim(ctx, ClaimProof{Code: "wrong-code"}, meta); !errors.Is(err, ErrInvalidClaimToken) {
		t.Fatalf("wrong code: %v", err)
	}

	_, done := f.claim(t)
	if len(done.RecoveryCodes) != 10 || done.SessionToken == "" || done.Session.User.Role != RoleOwner {
		t.Fatalf("claim result %+v", done)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "claim-token")); !os.IsNotExist(err) {
		t.Fatal("claim token file kept after claim")
	}
	if claimed, _ := f.svc.IsClaimed(ctx); !claimed {
		t.Fatal("not claimed")
	}
	if _, err := f.svc.RegenerateClaimToken(ctx); !errors.Is(err, ErrAlreadyClaimed) {
		t.Fatalf("regenerate after claim: %v", err)
	}
	if _, err := f.svc.StartClaim(ctx, ClaimProof{Code: "anything"}, meta); !errors.Is(err, ErrAlreadyClaimed) {
		t.Fatalf("second claim: %v", err)
	}
}

func TestClaimValidation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.svc.EnsureClaimToken(ctx)
	token, _ := f.svc.ClaimToken()
	start, err := f.svc.StartClaim(ctx, ClaimProof{Code: token}, meta)
	if err != nil {
		t.Fatal(err)
	}
	good, _ := TOTPCode(start.TOTPSecret, TOTPStep(f.svc.now()))
	var weak *ErrWeakPassword
	if _, err := f.svc.CompleteClaim(ctx, start.Ticket, ownerEmail, "short", good, meta); !errors.As(err, &weak) {
		t.Fatalf("weak password: %v", err)
	}
	if _, err := f.svc.CompleteClaim(ctx, start.Ticket, "not-an-email", ownerPass, good, meta); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("bad email: %v", err)
	}
	if _, err := f.svc.CompleteClaim(ctx, start.Ticket, ownerEmail, ownerPass, "000000", meta); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("bad totp: %v", err)
	}
	f.advance(claimTicketTTL + time.Second)
	if _, err := f.svc.CompleteClaim(ctx, start.Ticket, ownerEmail, ownerPass, good, meta); !errors.Is(err, ErrTicketExpired) {
		t.Fatalf("expired ticket: %v", err)
	}
}

func TestClaimCodeExpiresAndIsRateLimited(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.svc.EnsureClaimToken(ctx)
	old, _ := f.svc.ClaimToken()
	f.advance(claimTokenTTL + time.Second)
	if _, err := f.svc.StartClaim(ctx, ClaimProof{Code: old}, meta); !errors.Is(err, ErrInvalidClaimToken) {
		t.Fatalf("expired code accepted: %v", err)
	}
	f.svc.EnsureClaimToken(ctx)
	if fresh, _ := f.svc.ClaimToken(); fresh == old {
		t.Fatal("expired code was not replaced")
	}
	var rl *ErrRateLimited
	for i := 0; i < 10; i++ {
		_, err := f.svc.StartClaim(ctx, ClaimProof{Code: "nope"}, meta)
		if errors.As(err, &rl) {
			return
		}
	}
	t.Fatal("claim attempts are not rate limited")
}

func TestLoginWithTOTPAndRecoveryCode(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	secret, done := f.claim(t)

	if _, err := f.svc.Login(ctx, ownerEmail, "wrong-password-x", meta); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("bad password: %v", err)
	}
	if _, err := f.svc.Login(ctx, "nobody@example.com", ownerPass, meta); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user: %v", err)
	}
	res, err := f.svc.Login(ctx, ownerEmail, ownerPass, meta)
	if err != nil || res.Challenge == "" || res.SessionToken != "" {
		t.Fatalf("login must ask for second step: %+v %v", res, err)
	}
	if _, _, err := f.svc.VerifyMFA(ctx, res.Challenge, "123456", "", meta); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("bad code: %v", err)
	}
	f.advance(30 * time.Second)
	code, _ := TOTPCode(secret, TOTPStep(f.svc.now()))
	token, sess, err := f.svc.VerifyMFA(ctx, res.Challenge, code, "", meta)
	if err != nil || token == "" {
		t.Fatalf("good code: %v", err)
	}
	if got, err := f.svc.Authenticate(ctx, token); err != nil || got.User.Email != ownerEmail || got.CSRFToken == "" {
		t.Fatalf("authenticate: %+v %v", got, err)
	}
	if _, _, err := f.svc.VerifyMFA(ctx, res.Challenge, code, "", meta); !errors.Is(err, ErrChallengeExpired) {
		t.Fatalf("challenge reused: %v", err)
	}

	res2, _ := f.svc.Login(ctx, ownerEmail, ownerPass, meta)
	if _, _, err := f.svc.VerifyMFA(ctx, res2.Challenge, code, "", meta); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("replayed code: %v", err)
	}
	rc := done.RecoveryCodes[0]
	if _, _, err := f.svc.VerifyMFA(ctx, res2.Challenge, "", strings.ToUpper(rc), meta); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	res3, _ := f.svc.Login(ctx, ownerEmail, ownerPass, meta)
	if _, _, err := f.svc.VerifyMFA(ctx, res3.Challenge, "", rc, meta); err == nil {
		t.Fatal("recovery code used twice")
	}
	if left, _ := f.svc.RecoveryCodesLeft(ctx, sess.User.ID); left != 9 {
		t.Fatalf("recovery codes left = %d", left)
	}

	raw, _ := os.ReadFile(filepath.Join(f.dir, "auth.log"))
	if !strings.Contains(string(raw), "authentication failure; rhost=203.0.113.9") {
		t.Fatalf("auth log lacks fail2ban line: %s", raw)
	}
}

func TestAccountLockout(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.claim(t)
	other := Meta{IP: "198.51.100.1"}
	for i := 0; i < lockAfter; i++ {
		f.svc.Login(ctx, ownerEmail, "wrong-password-x", other)
		f.advance(31 * time.Second)
	}
	var rl *ErrRateLimited
	if _, err := f.svc.Login(ctx, ownerEmail, ownerPass, other); !errors.As(err, &rl) {
		t.Fatalf("account not locked: %v", err)
	}
	f.advance(2 * time.Minute)
	if _, err := f.svc.Login(ctx, ownerEmail, ownerPass, other); err != nil {
		t.Fatalf("lock did not expire: %v", err)
	}
}

func TestSessionTimeouts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, done := f.claim(t)
	tok := done.SessionToken

	f.advance(SessionIdle - time.Minute)
	if _, err := f.svc.Authenticate(ctx, tok); err != nil {
		t.Fatalf("active session rejected: %v", err)
	}
	f.advance(SessionIdle + time.Second)
	if _, err := f.svc.Authenticate(ctx, tok); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("idle session accepted: %v", err)
	}

	tok2, _, _ := f.svc.createSession(ctx, done.Session.User, meta)
	for i := 0; i < int(SessionAbsolute/(20*time.Minute))+1; i++ {
		f.advance(20 * time.Minute)
		f.svc.Authenticate(ctx, tok2)
	}
	if _, err := f.svc.Authenticate(ctx, tok2); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("session outlived absolute timeout: %v", err)
	}
}

func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, done := f.claim(t)
	other, _, _ := f.svc.createSession(ctx, done.Session.User, meta)
	if err := f.svc.ChangePassword(ctx, done.Session, "wrong", "new-password-pick-77", meta); err == nil {
		t.Fatal("wrong current password accepted")
	}
	if err := f.svc.ChangePassword(ctx, done.Session, ownerPass, "new-password-pick-77", meta); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, done.SessionToken); err != nil {
		t.Fatal("current session was revoked")
	}
	if _, err := f.svc.Authenticate(ctx, other); err == nil {
		t.Fatal("other session survived password change")
	}
}

func TestCLIRecovery(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.claim(t)
	pw, err := f.svc.ResetPassword(ctx, ownerEmail)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := f.svc.Login(ctx, ownerEmail, pw, meta); err != nil || res.Challenge == "" {
		t.Fatalf("login with reset password: %+v %v", res, err)
	}

	if err := f.svc.DisableTOTP(ctx, ownerEmail); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Login(ctx, ownerEmail, pw, meta)
	if err != nil || res.SessionToken == "" {
		t.Fatalf("login after disabling 2FA: %+v %v", res, err)
	}
	enroll, err := f.svc.StartTOTPEnrollment(ctx, res.Session)
	if err != nil {
		t.Fatal(err)
	}
	f.advance(30 * time.Second)
	code, _ := TOTPCode(enroll.TOTPSecret, TOTPStep(f.svc.now()))
	codes, err := f.svc.ConfirmTOTPEnrollment(ctx, res.Session, enroll.Ticket, code, meta)
	if err != nil || len(codes) != 10 {
		t.Fatalf("re-enroll: %v", err)
	}
	if res, _ := f.svc.Login(ctx, ownerEmail, pw, meta); res.Challenge == "" {
		t.Fatal("2FA not enforced after re-enrolment")
	}

	v, err := f.audit.Verify(ctx)
	if err != nil || !v.OK {
		t.Fatalf("audit chain: %+v %v", v, err)
	}
}

func TestHugeEmailIsBoundedInLogs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.svc.Login(ctx, strings.Repeat("a", 100_000)+"@example.com", "whatever-password", meta)
	entries, _ := f.audit.List(ctx, 0, 1)
	if len(entries) != 1 || len(entries[0].Target) > 254 {
		t.Fatalf("audit target length %d", len(entries[0].Target))
	}
	raw, _ := os.ReadFile(filepath.Join(f.dir, "auth.log"))
	if len(raw) > 600 {
		t.Fatalf("auth log line is %d bytes", len(raw))
	}
}

type fakeRoot struct {
	available bool
	password  string
}

func (f fakeRoot) Available(context.Context) (bool, error) { return f.available, nil }
func (f fakeRoot) Verify(_ context.Context, pw string) (bool, error) {
	return pw == f.password, nil
}

func TestClaimWithRootPassword(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.StartClaim(ctx, ClaimProof{RootPassword: "x"}, meta); !errors.Is(err, ErrRootPasswordUnavailable) {
		t.Fatalf("no checker configured: %v", err)
	}
	f.svc.rootPassword = fakeRoot{available: false, password: "root-pass"}
	if f.svc.RootPasswordClaimAvailable(ctx) {
		t.Fatal("reported available")
	}
	f.svc.rootPassword = fakeRoot{available: true, password: "root-pass"}
	if _, err := f.svc.StartClaim(ctx, ClaimProof{RootPassword: "wrong"}, meta); !errors.Is(err, ErrInvalidRootPassword) {
		t.Fatalf("wrong root password: %v", err)
	}
	start, err := f.svc.StartClaim(ctx, ClaimProof{RootPassword: "root-pass"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := TOTPCode(start.TOTPSecret, TOTPStep(f.svc.now()))
	if _, err := f.svc.CompleteClaim(ctx, start.Ticket, ownerEmail, ownerPass, code, meta); err != nil {
		t.Fatal(err)
	}
	entries, _ := f.audit.List(ctx, 0, 5)
	if entries[0].Action != "panel.claim" || entries[0].Details["method"] != "root_password" {
		t.Fatalf("claim method not audited: %+v", entries[0])
	}
}

func TestConfirmPassword(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_, done := f.claim(t)
	sess := done.Session
	if !f.svc.Confirmed(sess) {
		t.Fatal("a fresh sign-in should allow sensitive actions")
	}
	f.advance(ConfirmWindow + time.Second)
	sess, _ = f.svc.Authenticate(ctx, done.SessionToken)
	if f.svc.Confirmed(sess) {
		t.Fatal("still confirmed after the window")
	}
	if _, err := f.svc.ConfirmPassword(ctx, sess, "wrong-password", meta); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := f.svc.ConfirmPassword(ctx, sess, ownerPass, meta); err != nil {
		t.Fatal(err)
	}
	sess, _ = f.svc.Authenticate(ctx, done.SessionToken)
	if !f.svc.Confirmed(sess) {
		t.Fatal("not confirmed after entering the password")
	}
	var err error
	for range 12 {
		if _, err = f.svc.ConfirmPassword(ctx, sess, "guess-guess-guess", meta); err != nil && !errors.Is(err, ErrWrongPassword) {
			break
		}
	}
	var rl *ErrRateLimited
	if !errors.As(err, &rl) {
		t.Fatalf("guessing was not limited: %v", err)
	}
}

func TestCodeGuessesStopAtTheLimitAndTheLock(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	secret, _ := f.claim(t)
	f.advance(30 * time.Second)
	from := func(i int) Meta { return Meta{IP: fmt.Sprintf("198.51.100.%d", i)} }
	first, err1 := f.svc.Login(ctx, ownerEmail, ownerPass, from(1))
	second, err2 := f.svc.Login(ctx, ownerEmail, ownerPass, from(2))
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	step := TOTPStep(f.svc.now())
	wrong := "000000"
	for n := 0; ; n++ {
		wrong = fmt.Sprintf("%06d", n)
		a, _ := TOTPCode(secret, step-1)
		b, _ := TOTPCode(secret, step)
		c, _ := TOTPCode(secret, step+1)
		if wrong != a && wrong != b && wrong != c {
			break
		}
	}

	var wg sync.WaitGroup
	var counted, other atomic.Int32
	for i := range 20 {
		wg.Go(func() {
			_, _, err := f.svc.VerifyMFA(ctx, first.Challenge, wrong, "", from(10+i))
			switch {
			case errors.Is(err, ErrInvalidCode):
				counted.Add(1)
			case !errors.Is(err, ErrChallengeExpired):
				other.Add(1)
				t.Log(err)
			}
		})
	}
	wg.Wait()
	if counted.Load() > challengeMaxTry || other.Load() > 0 {
		t.Fatalf("guesses at once on one prompt: %d counted (limit %d), %d other errors", counted.Load(), challengeMaxTry, other.Load())
	}

	code, _ := TOTPCode(secret, step)
	var rl *ErrRateLimited
	if _, _, err := f.svc.VerifyMFA(ctx, second.Challenge, code, "", from(3)); !errors.As(err, &rl) {
		t.Fatalf("a prompt opened before the lock still lets the right code in: %v", err)
	}
}
