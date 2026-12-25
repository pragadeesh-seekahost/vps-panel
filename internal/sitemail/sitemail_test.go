package sitemail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/relay"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type fakeAgent struct {
	mu       sync.Mutex
	calls    []string
	status   agentproto.MailStatus
	applied  *agentproto.MailApplyParams
	emails   []agentproto.MailEmail
	test     agentproto.MailTestParams
	applyErr error
}

func (f *fakeAgent) Call(_ context.Context, op string, params, result any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, op)
	set := func(v any) {
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, result)
	}
	switch op {
	case agentproto.OpMailStatus:
		set(f.status)
	case agentproto.OpMailInstall:
		f.status.Installed = true
		set(agentproto.CommandOutput{Output: "Setting up postfix"})
	case agentproto.OpMailApply:
		if f.applyErr != nil {
			return f.applyErr
		}
		p := params.(agentproto.MailApplyParams)
		f.applied = &p
	case agentproto.OpMailLog:
		set(agentproto.MailLogResult{Emails: f.emails})
	case agentproto.OpMailTest:
		f.test = params.(agentproto.MailTestParams)
	}
	return nil
}

func (f *fakeAgent) ran(op string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == op {
			return true
		}
	}
	return false
}

func newTestService(t *testing.T) (*Service, *fakeAgent, *jobs.Runner) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, php_version, state, created_at) VALUES ('shop.example', 'shopexample', 's_shopexample', 'php', '8.3', 'active', 1)`); err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := jobs.NewRunner(db, log)
	ag := &fakeAgent{}
	svc := New(Config{DB: db, Agent: ag, Jobs: r, Sites: sites.New(sites.Config{DB: db, Agent: ag, Jobs: r, Log: log}), Box: box, Log: log})
	svc.check = func(context.Context, relay.Settings) error { return nil }
	return svc, ag, r
}

func isInvalid(err error) bool {
	var inv fault.Invalid
	return errors.As(err, &inv)
}

func settings() relay.Settings {
	return relay.Settings{Host: " SMTP-relay.brevo.com", Port: 587, Security: relay.SecurityStartTLS, Username: "me@example.com", Password: "secret", From: "noreply@example.com"}
}

func turnOn(t *testing.T, svc *Service, r *jobs.Runner, s relay.Settings) jobs.Job {
	t.Helper()
	j, err := svc.TurnOn(context.Background(), 1, s)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	got, _ := r.Get(context.Background(), j.ID)
	return got
}

func TestTurnOnInstallsThenApplies(t *testing.T) {
	svc, ag, r := newTestService(t)
	ctx := context.Background()
	if j := turnOn(t, svc, r, settings()); j.State != jobs.StateSucceeded || len(j.Steps) != 2 || !ag.ran(agentproto.OpMailInstall) {
		t.Fatalf("job %+v", j)
	}
	if ag.applied == nil || ag.applied.Relay.Host != "smtp-relay.brevo.com" || ag.applied.Relay.Password != "secret" {
		t.Fatalf("applied %+v", ag.applied)
	}
	st, err := svc.Status(ctx)
	if err != nil || !st.Enabled || st.Settings.Password != "" || st.Settings.Username != "me@example.com" {
		t.Fatalf("status %+v %v", st, err)
	}

	// Changing settings without typing the password again keeps it; a new account needs one.
	s := settings()
	s.Password, s.From = "", "shop@example.com"
	if j := turnOn(t, svc, r, s); j.State != jobs.StateSucceeded || len(j.Steps) != 1 || ag.applied.Relay.Password != "secret" {
		t.Fatalf("job %+v applied %+v", j, ag.applied.Relay)
	}
	s.Username = "other@example.com"
	if _, err := svc.TurnOn(ctx, 1, s); !isInvalid(err) {
		t.Fatalf("new account without a password: %v", err)
	}
}

func TestTurnOnChecksSignInFirst(t *testing.T) {
	svc, ag, _ := newTestService(t)
	svc.check = func(context.Context, relay.Settings) error {
		return errors.New("login: 535 5.7.8 Authentication credentials invalid")
	}
	_, err := svc.TurnOn(context.Background(), 1, settings())
	if !isInvalid(err) || !strings.Contains(err.Error(), "refused the username or password") || !strings.Contains(err.Error(), "Nothing was changed") {
		t.Fatalf("err = %v", err)
	}
	if len(ag.calls) != 0 {
		t.Fatalf("the server was touched: %v", ag.calls)
	}
}

// Settings the server could not use are not saved as the ones in use.
func TestTurnOnFailedApplyNotSaved(t *testing.T) {
	svc, ag, r := newTestService(t)
	ag.status.Installed = true
	ag.applyErr = errors.New("checking the mail relay's settings failed")
	if j := turnOn(t, svc, r, settings()); j.State != jobs.StateFailed || ag.ran(agentproto.OpMailInstall) {
		t.Fatalf("job %+v", j)
	}
	if st, _ := svc.Status(context.Background()); st.Enabled || st.Settings != nil {
		t.Fatalf("saved after a failed apply: %+v", st)
	}
}

func TestTurnOffKeepsSettings(t *testing.T) {
	svc, ag, r := newTestService(t)
	ctx := context.Background()
	turnOn(t, svc, r, settings())
	if err := svc.TurnOff(ctx); err != nil {
		t.Fatal(err)
	}
	if ag.applied.Relay != nil {
		t.Fatal("still sending after turning off")
	}
	st, _ := svc.Status(ctx)
	if st.Enabled || st.Settings == nil || st.Settings.Host != "smtp-relay.brevo.com" {
		t.Fatalf("status %+v", st)
	}
	if err := svc.Test(ctx, "me@example.com"); !isInvalid(err) {
		t.Fatalf("test email while off: %v", err)
	}
	ag.applied = nil
	if err := svc.Sync(ctx); err != nil || ag.applied != nil {
		t.Fatalf("sync while off applied %+v (%v)", ag.applied, err)
	}
}

func TestSyncReapplies(t *testing.T) {
	svc, ag, r := newTestService(t)
	turnOn(t, svc, r, settings())
	ag.applied = nil
	if err := svc.Sync(context.Background()); err != nil || ag.applied == nil || ag.applied.Relay.Password != "secret" {
		t.Fatalf("sync applied %+v (%v)", ag.applied, err)
	}
}

func TestLogAndTest(t *testing.T) {
	svc, ag, r := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	turnOn(t, svc, r, settings())
	if err := svc.Test(ctx, " Me@Example.COM "); err != nil {
		t.Fatal(err)
	}
	if ag.test.To != "Me@example.com" || !strings.HasPrefix(ag.test.ID, relay.TestPrefix) || len(ag.test.ID) != len(relay.TestPrefix)+16 {
		t.Fatalf("test %+v", ag.test)
	}
	ag.emails = []agentproto.MailEmail{
		{Time: now.Add(-time.Minute), User: "root", MessageID: ag.test.ID + "@vps1", To: "Me@example.com", Status: relay.StatusSent},
		{Time: now.Add(-time.Hour), User: "s_shopexample", To: "a@x.com", Status: relay.StatusSent},
		{Time: now.Add(-2 * time.Hour), User: "s_shopexample", To: "reject@x.com", Status: relay.StatusFailed, Reason: "This address does not exist."},
		{Time: now.Add(-3 * time.Hour), To: "b@x.com", Status: relay.StatusWaiting},
		{Time: now.Add(-48 * time.Hour), User: "s_shopexample", To: "old@x.com", Status: relay.StatusSent},
	}
	l, err := svc.Log(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Emails) != 5 || l.Emails[0].Source != SourceTest || l.Emails[1].Source != SourceSite || l.Emails[1].Site != "shop.example" || l.Emails[3].Source != SourceServer {
		t.Fatalf("emails %+v", l.Emails)
	}
	if l.Day != (Counts{Sent: 2, Waiting: 1, Failed: 1}) {
		t.Fatalf("day %+v", l.Day)
	}
	if len(l.BySite) != 1 || l.BySite[0].Counts != (Counts{Sent: 1, Failed: 1}) {
		t.Fatalf("by site %+v", l.BySite)
	}
	for _, bad := range []string{"", "not an address", "a@b.com\nBcc: c@d.com"} {
		if err := svc.Test(ctx, bad); !isInvalid(err) {
			t.Errorf("test to %q: %v", bad, err)
		}
	}
}

func TestRetry(t *testing.T) {
	svc, ag, _ := newTestService(t)
	if err := svc.Retry(context.Background()); err != nil || !ag.ran(agentproto.OpMailRetry) {
		t.Fatalf("retry: %v %v", err, ag.calls)
	}
}
