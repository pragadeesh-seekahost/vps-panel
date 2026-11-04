package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type fakeAgent struct {
	err      error
	services []agentproto.ServiceStatus
	actions  []string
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
	t     *testing.T
	h     http.Handler
	svc   *auth.Service
	audit *audit.Log
	agent *fakeAgent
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
	svc := auth.NewService(auth.Config{DB: db, Box: box, Audit: al, Log: log, ClaimTokenFile: filepath.Join(dir, "claim-token")})
	if err := svc.EnsureClaimToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := New(Deps{Log: log, Agent: agent, UI: testUI, Auth: svc, Audit: al})
	s.procRoot = "../sysinfo/testdata/root"
	return &env{t: t, h: s.Handler(), svc: svc, audit: al, agent: agent}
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
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "id=root") || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("client route fallback: %d %s", rec.Code, rec.Body)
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
