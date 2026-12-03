package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stats"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
	"github.com/pragadeesh-seekahost/vps-panel/internal/usage"
)

type fakeAgent struct {
	err      error
	services []agentproto.ServiceStatus
	actions  []string
	pma      agentproto.PMAStatus
}

func (f *fakeAgent) Call(_ context.Context, op string, params, result any) error {
	if f.err != nil {
		return f.err
	}
	switch op {
	case agentproto.OpServiceList:
		*(result.(*agentproto.ServiceListResult)) = agentproto.ServiceListResult{Services: f.services}
	case agentproto.OpUpdateStatus, agentproto.OpUpdateCheck, agentproto.OpUpdateApply, agentproto.OpUpdateSetPolicy:
		f.actions = append(f.actions, op)
		*(result.(*agentproto.UpdateInfo)) = agentproto.UpdateInfo{Version: "1.0.0", Status: []byte(`{"state":"idle"}`), Policy: []byte(`{"auto":true}`)}
	case agentproto.OpLogsJournal:
		p := params.(agentproto.JournalParams)
		f.actions = append(f.actions, "journal "+p.Unit+" "+p.Search)
		*(result.(*agentproto.JournalResult)) = agentproto.JournalResult{Entries: []agentproto.JournalEntry{{Unit: "ssh.service", Message: "hello"}}}
	case agentproto.OpPMAStatus:
		*(result.(*agentproto.PMAStatus)) = f.pma
	case agentproto.OpPMALogin:
		p := params.(agentproto.PMALoginParams)
		f.actions = append(f.actions, "pma.login "+p.Slug)
		*(result.(*agentproto.PMALoginResult)) = agentproto.PMALoginResult{User: "skppma_" + p.Slug, Password: "pw", Expires: time.Now().Add(time.Duration(p.Minutes) * time.Minute)}
	case agentproto.OpPMALogout:
		f.actions = append(f.actions, "pma.logout "+params.(agentproto.PMALogoutParams).User)
	case agentproto.OpServiceAction:
		p := params.(agentproto.ServiceActionParams)
		f.actions = append(f.actions, p.Action+" "+p.Unit)
		*(result.(*agentproto.ServiceStatus)) = agentproto.ServiceStatus{Unit: p.Unit, ActiveState: "active"}
	}
	return nil
}

var testUI = fstest.MapFS{
	"index.html":       {Data: []byte("<!doctype html><div id=root></div>")},
	"assets/app-1.js":  {Data: []byte("console.log(1)")},
	"assets/app-1.css": {Data: []byte("body{}")},
}

type env struct {
	db      *store.DB
	t       *testing.T
	h       http.Handler
	svc     *auth.Service
	audit   *audit.Log
	agent   *fakeAgent
	metrics *metrics.Service
	server  *Server
}

func newEnv(t *testing.T, agent *fakeAgent) *env {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	box, _ := secretbox.New(make([]byte, 32))
	al := audit.New(db, log, "")
	svc := auth.NewService(auth.Config{DB: db, Box: box, Audit: al, Log: log, ClaimTokenFile: filepath.Join(dir, "claim-token"), AuthLog: auth.NewAuthLog(filepath.Join(dir, "auth.log"))})
	if err := svc.EnsureClaimToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	mstore, err := metrics.OpenStore(context.Background(), filepath.Join(dir, "metrics.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mstore.Close() })
	msvc := metrics.NewService(mstore, metrics.NewCollector("../metrics/testdata/root"), log)
	engine := alerts.NewEngine(alerts.Config{DB: db, Box: box, Log: log, Server: "test", Latest: msvc.Latest, Sender: &recordingSender{}})
	runner := jobs.NewRunner(db, log)
	sitesSvc := sites.New(sites.Config{DB: db, Agent: agent, Jobs: runner, Log: log})
	s := New(Deps{Log: log, Agent: agent, UI: testUI, Auth: svc, Audit: al, Metrics: msvc, AuthLogPath: filepath.Join(dir, "auth.log"), Alerts: engine, Sites: sitesSvc, Jobs: runner,
		Stats: stats.New(stats.Config{DB: db, Agent: agent, Log: log}),
		Usage: usage.New(usage.Config{DB: db, Agent: agent, Jobs: runner, Log: log})})
	s.procRoot = "../sysinfo/testdata/root"
	return &env{db: db, t: t, h: s.Handler(), svc: svc, audit: al, agent: agent, metrics: msvc, server: s}
}

// client is a minimal browser: it keeps the session cookie and CSRF token.
type client struct {
	e      *env
	cookie *http.Cookie
	csrf   string
}

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "https://panel.test"+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", "https://panel.test")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.e.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == sessionCookie {
			if ck.MaxAge < 0 {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	var parsed struct {
		CSRFToken string `json:"csrf_token"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &parsed) == nil && parsed.CSRFToken != "" {
		c.csrf = parsed.CSRFToken
	}
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

const (
	email    = "owner@example.com"
	password = "tidy-lamp-orbit-91"
)

// claim runs the claim wizard over HTTP and returns the signed-in client and TOTP secret.
func (e *env) claim() (*client, string) {
	e.t.Helper()
	c := &client{e: e}
	token, _ := e.svc.ClaimToken()
	rec := c.do("POST", "/api/v1/claim/start", map[string]string{"code": token})
	if rec.Code != 200 {
		e.t.Fatalf("claim start: %d %s", rec.Code, rec.Body)
	}
	start := decode[auth.ClaimStart](e.t, rec)
	if !strings.HasPrefix(start.QRCode, "data:image/png;base64,") {
		e.t.Fatal("no QR code")
	}
	code, _ := auth.TOTPCode(start.TOTPSecret, auth.TOTPStep(time.Now()))
	rec = c.do("POST", "/api/v1/claim/complete", map[string]string{"ticket": start.Ticket, "email": email, "password": password, "code": code})
	if rec.Code != 200 || c.cookie == nil || c.csrf == "" {
		e.t.Fatalf("claim complete: %d %s", rec.Code, rec.Body)
	}
	if !c.cookie.Secure || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteStrictMode {
		e.t.Fatalf("weak cookie %+v", c.cookie)
	}
	return c, start.TOTPSecret
}

func TestHealthz(t *testing.T) {
	c := &client{e: newEnv(t, &fakeAgent{})}
	if rec := c.do("GET", "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthy: %d", rec.Code)
	}
	c = &client{e: newEnv(t, &fakeAgent{err: errors.New("dial: no such file")})}
	rec := c.do("GET", "/healthz", nil)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"unreachable"`) {
		t.Fatalf("agent down: %d %s", rec.Code, rec.Body)
	}
}

func TestClaimThenLoginFlow(t *testing.T) {
	e := newEnv(t, &fakeAgent{services: []agentproto.ServiceStatus{{Unit: "nginx", ActiveState: "active"}}})
	anon := &client{e: e}
	if st := decode[statusResponse](t, anon.do("GET", "/api/v1/status", nil)); st.Claimed {
		t.Fatal("fresh server claimed")
	}
	if rec := anon.do("GET", "/api/v1/system/info", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous info: %d", rec.Code)
	}

	owner, secret := e.claim()
	if st := decode[statusResponse](t, anon.do("GET", "/api/v1/status", nil)); !st.Claimed {
		t.Fatal("not claimed after claim")
	}
	if rec := owner.do("GET", "/api/v1/system/info", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "vps-1234") {
		t.Fatalf("owner info: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do("GET", "/api/v1/services", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "nginx") {
		t.Fatalf("services: %d", rec.Code)
	}
	if rec := owner.do("POST", "/api/v1/auth/logout", nil); rec.Code != http.StatusNoContent || owner.cookie != nil {
		t.Fatalf("logout: %d", rec.Code)
	}

	// Fresh sign-in: password, then TOTP (next step: the claim's code is spent).
	c := &client{e: e}
	if rec := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": "wrong-password-xx"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad password: %d", rec.Code)
	}
	rec := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password})
	lr := decode[struct {
		MFA       bool   `json:"mfa_required"`
		Challenge string `json:"challenge"`
	}](t, rec)
	if !lr.MFA || c.cookie != nil {
		t.Fatalf("login must not sign in before TOTP: %s", rec.Body)
	}
	code, _ := auth.TOTPCode(secret, auth.TOTPStep(time.Now())+1)
	if rec := c.do("POST", "/api/v1/auth/mfa", map[string]string{"challenge": lr.Challenge, "code": code}); rec.Code != 200 || c.cookie == nil {
		t.Fatalf("mfa: %d %s", rec.Code, rec.Body)
	}
	me := decode[meResponse](t, c.do("GET", "/api/v1/auth/me", nil))
	if me.User.Email != email || me.RecoveryCodesLeft != 10 {
		t.Fatalf("me: %+v", me)
	}
}

func TestCSRFAndOriginProtection(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()

	noToken := *owner
	noToken.csrf = ""
	if rec := noToken.do("POST", "/api/v1/services/nginx/restart", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF token: %d", rec.Code)
	}
	if len(e.agent.actions) != 0 {
		t.Fatal("CSRF-less request reached the agent")
	}

	req := httptest.NewRequest("POST", "https://panel.test/api/v1/services/nginx/restart", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(owner.cookie)
	req.Header.Set("X-CSRF-Token", owner.csrf)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request: %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "https://panel.test/api/v1/auth/login", strings.NewReader("email=a&password=b"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("form post: %d", rec.Code)
	}

	if rec := owner.do("POST", "/api/v1/services/nginx/restart", nil); rec.Code != 200 {
		t.Fatalf("legit restart: %d %s", rec.Code, rec.Body)
	}
	if len(e.agent.actions) != 1 || e.agent.actions[0] != "restart nginx" {
		t.Fatalf("agent actions %v", e.agent.actions)
	}
	entries, _ := e.audit.List(context.Background(), 0, 1)
	if entries[0].Action != "service.restart" || entries[0].Target != "nginx" || entries[0].Actor != email {
		t.Fatalf("restart not audited: %+v", entries[0])
	}
}

func TestTOTPRequiredAfterCLIReset(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	e.claim()
	if err := e.svc.DisableTOTP(context.Background(), email); err != nil {
		t.Fatal(err)
	}
	c := &client{e: e}
	if rec := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password}); rec.Code != 200 || c.cookie == nil {
		t.Fatalf("login without TOTP: %d", rec.Code)
	}
	rec := c.do("GET", "/api/v1/system/info", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "totp_required") {
		t.Fatalf("TOTP gate: %d %s", rec.Code, rec.Body)
	}
	setup := decode[auth.ClaimStart](t, c.do("POST", "/api/v1/account/totp/setup", nil))
	code, _ := auth.TOTPCode(setup.TOTPSecret, auth.TOTPStep(time.Now()))
	if rec := c.do("POST", "/api/v1/account/totp/confirm", map[string]string{"ticket": setup.Ticket, "code": code}); rec.Code != 200 {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
}

func TestSessionsAndAudit(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	list := decode[struct {
		Sessions []auth.Session `json:"sessions"`
		Current  string         `json:"current"`
	}](t, owner.do("GET", "/api/v1/account/sessions", nil))
	if len(list.Sessions) != 1 || list.Sessions[0].PublicID != list.Current {
		t.Fatalf("sessions %+v", list)
	}
	if rec := owner.do("DELETE", "/api/v1/account/sessions/nope", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("revoke unknown: %d", rec.Code)
	}
	if rec := owner.do("GET", "/api/v1/audit", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "panel.claim") {
		t.Fatalf("audit: %d %s", rec.Code, rec.Body)
	}
	if v := decode[audit.VerifyResult](t, owner.do("GET", "/api/v1/audit/verify", nil)); !v.OK {
		t.Fatalf("audit verify %+v", v)
	}
	if rec := owner.do("POST", "/api/v1/account/password", map[string]string{"current_password": "nope", "new_password": "another-good-pass-1"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong current password: %d", rec.Code)
	}
	if rec := owner.do("POST", "/api/v1/account/password", map[string]string{"current_password": password, "new_password": "short"}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("weak password: %d", rec.Code)
	}
}

func TestSecurityHeadersAndSPA(t *testing.T) {
	c := &client{e: newEnv(t, &fakeAgent{})}
	rec := c.do("GET", "/sites/42", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "id=root") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("client route fallback: %d %s", rec.Code, rec.Body)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "style-src 'self' 'nonce-") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("page CSP %q", csp)
	}
	if again := c.do("GET", "/", nil).Header().Get("Content-Security-Policy"); again == csp {
		t.Error("the style nonce is reused")
	}
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	rec = c.do("GET", "/assets/app-1.js", nil)
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d", rec.Code)
	}
	if rec := c.do("GET", "/api/v1/nope", nil); rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Fatalf("unknown API route: %d", rec.Code)
	}
	if rec := c.do("GET", "/api/v1/status", nil); rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("API response is cacheable")
	}
}

func TestUINotBuilt(t *testing.T) {
	rec := httptest.NewRecorder()
	spaHandler(fstest.MapFS{}).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "make web") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
}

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

func TestAssetsGzip(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	big := strings.Repeat("console.log('hello world');\n", 200)
	e.h = spaHandler(fstest.MapFS{"index.html": {Data: []byte("x")}, "assets/a.js": {Data: []byte(big)}})
	req := httptest.NewRequest("GET", "/assets/a.js", nil)
	req.Header.Set("Accept-Encoding", "br, gzip")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" || rec.Body.Len() >= len(big) || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("gzip: %v %d", rec.Header(), rec.Body.Len())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(zr); string(b) != big {
		t.Fatal("content changed")
	}
	req = httptest.NewRequest("GET", "/assets/a.js", nil)
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != big {
		t.Fatalf("plain: %v", rec.Header())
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
