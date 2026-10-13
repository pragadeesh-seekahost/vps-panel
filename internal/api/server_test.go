package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type fakeAgent struct {
	err      error
	services []agentproto.ServiceStatus
}

func (f *fakeAgent) Call(_ context.Context, op string, _, result any) error {
	if f.err != nil {
		return f.err
	}
	if op == agentproto.OpServiceList {
		*(result.(*agentproto.ServiceListResult)) = agentproto.ServiceListResult{Services: f.services}
	}
	return nil
}

var testUI = fstest.MapFS{
	"index.html":       {Data: []byte("<!doctype html><div id=root></div>")},
	"assets/app-1.js":  {Data: []byte("console.log(1)")},
	"assets/app-1.css": {Data: []byte("body{}")},
}

func newTestServer(agent AgentCaller) http.Handler {
	s := New(slog.New(slog.NewTextHandler(io.Discard, nil)), agent, testUI)
	s.procRoot = "../sysinfo/testdata/root"
	return s.Handler()
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	if rec := get(t, newTestServer(&fakeAgent{}), "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("healthy: status %d", rec.Code)
	}
	rec := get(t, newTestServer(&fakeAgent{err: errors.New("dial: no such file")}), "/healthz")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"unreachable"`) {
		t.Fatalf("agent down: status %d body %s", rec.Code, rec.Body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := get(t, newTestServer(&fakeAgent{}), "/")
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
}

func TestSystemInfo(t *testing.T) {
	rec := get(t, newTestServer(&fakeAgent{}), "/api/v1/system/info")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("API response is cacheable")
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["hostname"] != "vps-1234" || body["panel_version"] == "" {
		t.Fatalf("body %v", body)
	}
}

func TestServices(t *testing.T) {
	agent := &fakeAgent{services: []agentproto.ServiceStatus{{Unit: "nginx", ActiveState: "active"}}}
	rec := get(t, newTestServer(agent), "/api/v1/services")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"nginx"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}

	rec = get(t, newTestServer(&fakeAgent{err: &agentproto.Error{Code: agentproto.CodeForbidden, Message: "no"}}), "/api/v1/services")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("agent forbidden mapped to %d", rec.Code)
	}
	rec = get(t, newTestServer(&fakeAgent{err: errors.New("connection refused")}), "/api/v1/services")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("agent down mapped to %d", rec.Code)
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	rec := get(t, newTestServer(&fakeAgent{}), "/api/v1/nope")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status %d type %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestSPA(t *testing.T) {
	h := newTestServer(&fakeAgent{})
	rec := get(t, h, "/sites/42")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "id=root") {
		t.Fatalf("client route fallback: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-cache" {
		t.Error("index.html must not be cached long-term")
	}
	rec = get(t, h, "/assets/app-1.js")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	rec = get(t, h, "/../../etc/passwd")
	if strings.Contains(rec.Body.String(), "root:") {
		t.Fatal("path traversal served a file outside the UI")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST to UI: %d", rec.Code)
	}
}

func TestUINotBuilt(t *testing.T) {
	s := New(slog.New(slog.NewTextHandler(io.Discard, nil)), &fakeAgent{}, fstest.MapFS{})
	rec := get(t, s.Handler(), "/")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "make web") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
}
