package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

func TestUpdateEndpoints(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	if rec := owner.do("GET", "/api/v1/updates", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"idle"`) {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do("POST", "/api/v1/updates/check", nil); rec.Code != 200 {
		t.Fatalf("check: %d", rec.Code)
	}
	if rec := owner.do("PUT", "/api/v1/updates/policy", map[string]any{"auto": false, "channel": "beta", "window": "", "pin": ""}); rec.Code != 200 {
		t.Fatalf("policy: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do("POST", "/api/v1/updates/apply", nil); rec.Code != 200 {
		t.Fatalf("apply: %d", rec.Code)
	}
	entries, _ := e.audit.List(context.Background(), 0, 3)
	if entries[0].Action != "update.apply" || entries[1].Action != "update.policy" || entries[1].Details["channel"] != "beta" {
		t.Fatalf("updates not audited: %+v", entries[:2])
	}
	anon := &client{e: e}
	if rec := anon.do("GET", "/api/v1/updates", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
}

func TestUpdateWaitsForRunningJobs(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	release := make(chan struct{})
	_, err := e.server.jobs.Submit(context.Background(), "backup.run", "backup:1", "Back up: nightly", 0,
		[]jobs.Step{{Name: "wait", Run: func(context.Context, *jobs.Progress) error { <-release; return nil }}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := owner.do("POST", "/api/v1/updates/apply", nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Back up: nightly") {
		t.Fatalf("apply during a backup: %d %s", rec.Code, rec.Body)
	}
	close(release)
	e.server.jobs.Wait()
	if rec := owner.do("POST", "/api/v1/updates/apply", nil); rec.Code != 200 {
		t.Fatalf("apply when idle: %d %s", rec.Code, rec.Body)
	}
}

func TestMetricsHistory(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	e.metrics.Collect(context.Background(), time.Now())
	rec := owner.do("GET", "/api/v1/metrics?range=1h&series=mem.used_pct,fs.used_pct:*", nil)
	if rec.Code != 200 {
		t.Fatalf("history: %d %s", rec.Code, rec.Body)
	}
	got := decode[metricsResponse](t, rec)
	if got.Step != 10 || len(got.Series["mem.used_pct"]) != 1 || got.Series["mem.used_pct"][0].V != 25 {
		t.Fatalf("history body %+v", got)
	}
	for _, bad := range []string{"range=2h&series=mem.used_pct", "range=1h&series=", "range=1h&series=DROP%20TABLE", "range=1h&series=fs.used_pct:%00"} {
		if rec := owner.do("GET", "/api/v1/metrics?"+bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	anon := &client{e: e}
	if rec := anon.do("GET", "/api/v1/metrics?range=1h&series=mem.used_pct", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous history: %d", rec.Code)
	}
}

func TestMetricsLiveStream(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	e.metrics.Collect(context.Background(), time.Now())
	srv := httptest.NewServer(e.h)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/metrics/live", nil)
	req.Header.Set("Cookie", sessionCookie+"="+owner.cookie.Value)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	buf := make([]byte, 4096)
	done := make(chan string, 1)
	go func() {
		n, _ := resp.Body.Read(buf)
		done <- string(buf[:n])
	}()
	select {
	case first := <-done:
		if !strings.Contains(first, "event: sample") || !strings.Contains(first, "mem.used_pct") {
			t.Fatalf("first event %q", first)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event within 3s (stream not flushed through middleware?)")
	}
}

func TestLogsEndpoints(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	if rec := owner.do("GET", "/api/v1/logs/sources", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"panel-auth"`) {
		t.Fatalf("sources: %d %s", rec.Code, rec.Body)
	}
	rec := owner.do("GET", "/api/v1/logs?source=ssh&search=accepted&priority=6&limit=50", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "hello") || e.agent.actions[len(e.agent.actions)-1] != "journal ssh accepted" {
		t.Fatalf("journal: %d %s %v", rec.Code, rec.Body, e.agent.actions)
	}
	// A failed sign-in lands in the panel's auth log.
	(&client{e: e}).do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": "wrong-password-xx"})
	rec = owner.do("GET", "/api/v1/logs?source=panel-auth", nil)
	got := decode[agentproto.JournalResult](t, rec)
	if len(got.Entries) == 0 || !strings.Contains(got.Entries[len(got.Entries)-1].Message, "authentication failure") || got.Entries[0].Time == 0 {
		t.Fatalf("auth log entries %+v", got.Entries)
	}
}

type recordingSender struct{ n int }

func (r *recordingSender) Send(context.Context, string, alerts.ChannelConfig, alerts.Message) error {
	r.n++
	return nil
}

func TestAlertEndpoints(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	rules := decode[struct {
		Rules []alerts.Rule `json:"rules"`
	}](t, owner.do("GET", "/api/v1/alerts/rules", nil))
	if len(rules.Rules) != 7 {
		t.Fatalf("default rules: %+v", rules.Rules)
	}
	id := strconv.FormatInt(rules.Rules[0].ID, 10)
	if rec := owner.do("PUT", "/api/v1/alerts/rules/"+id, map[string]any{"enabled": true, "threshold": 80, "for_seconds": 300}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"threshold":80`) {
		t.Fatalf("update rule: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do("PUT", "/api/v1/alerts/rules/"+id, map[string]any{"enabled": true, "threshold": 500, "for_seconds": 300}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad threshold: %d", rec.Code)
	}
	rec := owner.do("POST", "/api/v1/alerts/channels", map[string]any{"kind": "telegram", "name": "My phone", "config": map[string]string{"bot_token": "123456:ABCdefGHIjklMNOpqrSTUvwxYZ012345", "chat_id": "42"}})
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "ABCdef") {
		t.Fatalf("add channel: %d %s", rec.Code, rec.Body)
	}
	ch := decode[alerts.Notifier](t, rec)
	if rec := owner.do("POST", "/api/v1/alerts/channels/"+strconv.FormatInt(ch.ID, 10)+"/test", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("test channel: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do("GET", "/api/v1/alerts/channels", nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "ABCdef") {
		t.Fatalf("list channels leaks token: %s", rec.Body)
	}
	if rec := owner.do("POST", "/api/v1/alerts/channels", map[string]any{"kind": "slack", "name": "x", "config": map[string]string{"url": "https://evil.example/x"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad slack url: %d", rec.Code)
	}
	if rec := owner.do("DELETE", "/api/v1/alerts/channels/"+strconv.FormatInt(ch.ID, 10), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := owner.do("GET", "/api/v1/alerts", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"active":[]`) {
		t.Fatalf("summary: %d %s", rec.Code, rec.Body)
	}
	entries, _ := e.audit.List(context.Background(), 0, 10)
	var actions []string
	for _, en := range entries {
		actions = append(actions, en.Action)
	}
	if !strings.Contains(strings.Join(actions, ","), "alert.channel_add") || !strings.Contains(strings.Join(actions, ","), "alert.rule_update") {
		t.Fatalf("alert changes not audited: %v", actions)
	}
}

// A service stopped from the panel says who stopped it and when, while it
// stays down; started again, or failed, it says nothing.
func TestServiceStoppedBy(t *testing.T) {
	agent := &fakeAgent{services: []agentproto.ServiceStatus{
		{Unit: "nginx", ActiveState: "active"}, {Unit: "mariadb", ActiveState: "active"},
	}}
	e := newEnv(t, agent)
	owner, _ := e.claim()
	type view struct {
		Unit      string     `json:"unit"`
		StoppedBy string     `json:"stopped_by"`
		StoppedAt *time.Time `json:"stopped_at"`
	}
	list := func() map[string]view {
		t.Helper()
		r := decode[struct {
			Services []view `json:"services"`
		}](t, owner.do("GET", "/api/v1/services", nil))
		out := map[string]view{}
		for _, v := range r.Services {
			out[v.Unit] = v
		}
		return out
	}
	for _, unit := range []string{"nginx", "mariadb"} {
		if rec := owner.do("POST", "/api/v1/services/"+unit+"/stop", nil); rec.Code != 200 {
			t.Fatalf("stop %s: %d %s", unit, rec.Code, rec.Body)
		}
	}
	agent.services = []agentproto.ServiceStatus{{Unit: "nginx", ActiveState: "inactive"}, {Unit: "mariadb", ActiveState: "failed"}}
	got := list()
	if got["nginx"].StoppedBy != email || got["nginx"].StoppedAt == nil || time.Since(*got["nginx"].StoppedAt) > time.Minute {
		t.Fatalf("nginx stopped from the panel: %+v", got["nginx"])
	}
	if got["mariadb"].StoppedBy != "" {
		t.Fatalf("a failed service is not stopped by anyone: %+v", got["mariadb"])
	}
	// Started again, then down by itself: no longer "stopped by".
	if rec := owner.do("POST", "/api/v1/services/nginx/start", nil); rec.Code != 200 {
		t.Fatalf("start: %d", rec.Code)
	}
	if got := list(); got["nginx"].StoppedBy != "" {
		t.Fatalf("started again: %+v", got["nginx"])
	}
}
