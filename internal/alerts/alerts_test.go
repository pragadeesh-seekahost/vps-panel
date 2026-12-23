package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type recorder struct {
	mu   sync.Mutex
	msgs []Message
	err  error
}

func (r *recorder) Send(_ context.Context, _ string, _ ChannelConfig, m Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, m)
	return r.err
}

func (r *recorder) states() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, m := range r.msgs {
		out = append(out, m.State+" "+m.Rule+" "+m.Subject)
	}
	return out
}

type fixture struct {
	e        *Engine
	db       *store.DB
	sample   metrics.Sample
	services []agentproto.ServiceStatus
	clockMu  sync.Mutex
	clock    time.Time
	rec      *recorder
}

func (f *fixture) now() time.Time {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	return f.clock
}

func (f *fixture) advance(d time.Duration) {
	f.clockMu.Lock()
	f.clock = f.clock.Add(d)
	f.clockMu.Unlock()
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	box, _ := secretbox.New(make([]byte, 32))
	f := &fixture{db: db, rec: &recorder{}, clock: time.Unix(1_800_000_000, 0)}
	f.e = NewEngine(Config{DB: db, Box: box, Sender: f.rec, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Server: "vps-test",
		Latest:   func() metrics.Sample { return f.sample },
		Services: func(context.Context) ([]agentproto.ServiceStatus, error) { return f.services, nil },
	})
	f.e.now = f.now
	if _, err := f.e.AddNotifier(context.Background(), KindWebhook, "test hook", ChannelConfig{URL: "https://example.com/hook"}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) set(values map[string]float64) {
	f.sample = metrics.Sample{Time: f.now(), Values: values}
}

func (f *fixture) step(t *testing.T, d time.Duration) {
	t.Helper()
	f.advance(d)
	f.sample.Time = f.now()
	if err := f.e.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
}

func TestCPUAlertWaitsFiresAndResolvesWithMargin(t *testing.T) {
	f := newFixture(t)
	f.set(map[string]float64{metrics.CPUUsed: 95})
	f.step(t, 0)
	f.step(t, 9*time.Minute)
	if got := f.rec.states(); len(got) != 0 {
		t.Fatalf("fired before 10 minutes: %v", got)
	}
	f.step(t, time.Minute+time.Second)
	if got := f.rec.states(); len(got) != 1 || got[0] != "firing High CPU usage " {
		t.Fatalf("after 10 minutes: %v", got)
	}
	f.step(t, 30*time.Second)
	f.sample.Values[metrics.CPUUsed] = 89
	f.step(t, 30*time.Second)
	if len(f.rec.states()) != 1 {
		t.Fatalf("resolved inside the margin: %v", f.rec.states())
	}
	f.sample.Values[metrics.CPUUsed] = 70
	f.step(t, 30*time.Second)
	if got := f.rec.states(); len(got) != 2 || got[1] != "resolved High CPU usage " {
		t.Fatalf("after recovery: %v", got)
	}
	evs, _ := f.e.Events(context.Background(), false, 10)
	if len(evs) != 1 || evs[0].State != "resolved" || evs[0].ResolvedAt.IsZero() {
		t.Fatalf("history %+v", evs)
	}
}

func TestDiskAlertsPerMount(t *testing.T) {
	f := newFixture(t)
	f.set(map[string]float64{"fs.used_pct:/": 96, "fs.used_pct:/home": 50, "fs.inodes_pct:/": 10})
	f.step(t, 0)
	got := strings.Join(f.rec.states(), "|")
	if !strings.Contains(got, "firing Disk almost full /") || !strings.Contains(got, "firing Disk full /") || strings.Contains(got, "/home") {
		t.Fatalf("disk alerts: %s", got)
	}
	active, _ := f.e.Events(context.Background(), true, 10)
	if len(active) != 2 {
		t.Fatalf("active %+v", active)
	}
	f.set(map[string]float64{"fs.used_pct:/home": 50})
	f.step(t, 30*time.Second)
	if active, _ := f.e.Events(context.Background(), true, 10); len(active) != 0 {
		t.Fatalf("alerts for a vanished mount still firing: %+v", active)
	}
}

func TestServiceStoppedAlert(t *testing.T) {
	f := newFixture(t)
	f.set(map[string]float64{})
	f.services = []agentproto.ServiceStatus{
		{Unit: "nginx", ActiveState: "failed", UnitFileState: "enabled"},
		{Unit: "clamav-daemon", ActiveState: "inactive", UnitFileState: "disabled"},
	}
	f.step(t, 0)
	f.step(t, time.Minute)
	if len(f.rec.states()) != 0 {
		t.Fatal("fired before 2 minutes")
	}
	f.step(t, 61*time.Second)
	if got := f.rec.states(); len(got) != 1 || got[0] != "firing Service stopped nginx" {
		t.Fatalf("service alert: %v", got)
	}
	f.services[0].ActiveState = "active"
	f.step(t, 30*time.Second)
	if got := f.rec.states(); len(got) != 2 || got[1] != "resolved Service stopped nginx" {
		t.Fatalf("service recovery: %v", got)
	}
}

func TestStaleDataAndDisabledRules(t *testing.T) {
	f := newFixture(t)
	f.set(map[string]float64{"fs.used_pct:/": 99})
	f.sample.Time = f.now().Add(-10 * time.Minute)
	f.advance(time.Second)
	f.e.Evaluate(context.Background())
	if len(f.rec.states()) != 0 {
		t.Fatal("fired on stale data")
	}
	rules, _ := f.e.Rules(context.Background())
	for _, r := range rules {
		if _, err := f.e.UpdateRule(context.Background(), r.ID, false, r.Threshold, r.ForSeconds); err != nil {
			t.Fatal(err)
		}
	}
	f.set(map[string]float64{"fs.used_pct:/": 99})
	f.step(t, 0)
	if len(f.rec.states()) != 0 {
		t.Fatal("disabled rule fired")
	}
	if _, err := f.e.UpdateRule(context.Background(), rules[0].ID, true, 150, 0); err == nil {
		t.Fatal("threshold above 100% accepted")
	}
	if _, err := f.e.UpdateRule(context.Background(), 9999, true, 50, 0); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("unknown rule: %v", err)
	}
}

func TestNotifiersAreEncryptedAndRedacted(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	n, err := f.e.AddNotifier(ctx, KindEmail, "Ops mail", ChannelConfig{Host: "smtp.example.com", Port: 587, Security: "starttls",
		Username: "ops", Password: "s3cret-smtp-pass", From: "panel@example.com", To: []string{"me@example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	f.db.QueryRow(`SELECT config_enc FROM notifiers WHERE id = ?`, n.ID).Scan(&raw)
	if strings.Contains(string(raw), "s3cret") {
		t.Fatal("password stored in clear")
	}
	list, _ := f.e.Notifiers(ctx)
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), "s3cret") || strings.Contains(string(b), "example.com/hook") {
		t.Fatalf("secrets leak in listing: %s", b)
	}
	if err := f.e.TestNotifier(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.rec.states(); len(got) != 1 || got[0] != "test Test notification " {
		t.Fatalf("test message: %v", got)
	}
	f.rec.err = errors.New("smtp: 535 bad credentials")
	if err := f.e.TestNotifier(ctx, n.ID); err == nil {
		t.Fatal("delivery error swallowed")
	}
	list, _ = f.e.Notifiers(ctx)
	if list[1].LastError == "" {
		t.Fatal("last error not recorded")
	}
	for _, bad := range []struct {
		kind string
		c    ChannelConfig
	}{
		{KindSlack, ChannelConfig{URL: "https://evil.example/hook"}},
		{KindWebhook, ChannelConfig{URL: "file:///etc/passwd"}},
		{KindTelegram, ChannelConfig{BotToken: "nope", ChatID: "1"}},
		{KindEmail, ChannelConfig{Host: "smtp.example.com", Port: 587, Security: "starttls", From: "a@b.c", To: []string{"x@y.z\r\nBcc: z@z.z"}}},
	} {
		if _, err := f.e.AddNotifier(ctx, bad.kind, "bad", bad.c); err == nil {
			t.Errorf("%s config %+v accepted", bad.kind, bad.c)
		}
	}
	if err := f.e.DeleteNotifier(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPSenders(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.URL.Path+" "+string(b))
	}))
	defer srv.Close()
	s := DefaultSender{TelegramAPI: srv.URL}
	m := Message{Server: "vps", Rule: "Disk full", Subject: "/", Severity: "critical", State: "firing", Value: 97, Text: "Disk usage on / is 97.0%.", Time: time.Now()}
	ctx := context.Background()
	if err := s.Send(ctx, KindWebhook, ChannelConfig{URL: srv.URL + "/hook"}, m); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(ctx, KindTelegram, ChannelConfig{BotToken: "123:abc", ChatID: "42"}, m); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !strings.Contains(got[0], `"rule":"Disk full"`) || !strings.HasPrefix(got[1], "/bot123:abc/sendMessage") || !strings.Contains(got[1], "CRITICAL: Disk full") {
		t.Fatalf("requests %v", got)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "nope", http.StatusForbidden) }))
	defer bad.Close()
	if err := s.Send(ctx, KindWebhook, ChannelConfig{URL: bad.URL}, m); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("error status not reported: %v", err)
	}
}

func TestSendErrorsKeepSecretAddressesHidden(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	s := DefaultSender{TelegramAPI: down.URL}
	m := Message{Server: "vps", Rule: "Disk full", State: "firing", Time: time.Now()}
	ctx := context.Background()
	for kind, c := range map[string]ChannelConfig{
		KindWebhook:  {URL: down.URL + "/hooks/T00/B00/secretpath"},
		KindTelegram: {BotToken: "123456:secretpath", ChatID: "42"},
	} {
		err := s.Send(ctx, kind, c, m)
		if err == nil || strings.Contains(err.Error(), "secretpath") {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestChannelOffGetsNoAlerts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	list, _ := f.e.Notifiers(ctx)
	if len(list) != 1 || !list[0].Enabled {
		t.Fatalf("a new channel is on: %+v", list)
	}
	id := list[0].ID
	if err := f.e.SetNotifierEnabled(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.e.Notifiers(ctx); list[0].Enabled {
		t.Fatal("still on")
	}
	f.set(map[string]float64{metrics.CPUUsed: 95})
	f.step(t, 0)
	f.step(t, 11*time.Minute)
	if got := f.rec.states(); len(got) != 0 {
		t.Fatalf("a channel that is off was sent %v", got)
	}
	if err := f.e.TestNotifier(ctx, id); err != nil || len(f.rec.states()) != 1 {
		t.Fatalf("a test still goes to a channel that is off: %v %v", err, f.rec.states())
	}
	if err := f.e.SetNotifierEnabled(ctx, id+100, true); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("unknown channel: %v", err)
	}
}
