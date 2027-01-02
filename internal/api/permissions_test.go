package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

type routeKey struct{ method, route string }

func (k routeKey) String() string { return k.method + " " + k.route }

type answer struct {
	status int
	code   string
}

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

func apiRoutes(t *testing.T, h http.Handler) []routeKey {
	t.Helper()
	var out []routeKey
	err := chi.Walk(h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, "/api/") {
			out = append(out, routeKey{method, strings.TrimSuffix(strings.ReplaceAll(route, "/*/", "/"), "/")})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(out, func(a, b routeKey) int {
		if c := strings.Compare(a.route, b.route); c != 0 {
			return c
		}
		return strings.Compare(a.method, b.method)
	})
	if len(out) < 120 {
		t.Fatalf("only %d routes found; the walk is not seeing the route table", len(out))
	}
	return out
}

// User 1 is the owner, who cannot change or remove their own account; user 3 is the site manager.
func samplePath(route string) string {
	return routeParam.ReplaceAllStringFunc(route, func(p string) string {
		if p == "{id}" && strings.HasPrefix(route, "/api/v1/users/") {
			return "3"
		}
		if strings.HasSuffix(p, "id}") {
			return "1"
		}
		return "x1"
	})
}

func sampleBody(method string) any {
	if method == http.MethodGet {
		return nil
	}
	return map[string]any{}
}

func errorCode(body []byte) string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error.Code
}

var (
	publicRoutes = map[string]bool{"GET /api/v1/status": true, "POST /api/v1/claim/start": true, "POST /api/v1/claim/complete": true,
		"POST /api/v1/auth/login": true, "POST /api/v1/auth/mfa": true}
	ownAccountRoute = regexp.MustCompile(`^/api/v1/(auth|account)/`)
	everyRoleRoute  = regexp.MustCompile(`^GET /api/v1/(sites|jobs|jobs/\{id\}|cron/preview|stack|phpmyadmin)$`)
	siteRoute       = regexp.MustCompile(`^/api/v1/sites/\{id\}(/|$)`)
	serverOnly      = map[string]bool{"DELETE /api/v1/sites/{id}": true, "POST /api/v1/sites/{id}/staging": true, "POST /api/v1/sites/{id}/staging/push": true}
	viewerReadsNot  = map[string]bool{"GET /api/v1/sites/{id}/check": true, "GET /api/v1/sites/{id}/terminal": true, "GET /api/v1/sites/{id}/app/log": true}
	streams         = map[string]bool{"GET /api/v1/metrics/live": true, "GET /api/v1/terminal": true, "GET /api/v1/sites/{id}/terminal": true, "GET /api/v1/security/updates/terminal": true}
)

// permissionWorld builds the same panel for every actor, so the same requests
// meet the same data and only the actor's rights can change an answer.
func permissionWorld(t *testing.T, actor string) (*env, *client) {
	t.Helper()
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	now := time.Now().Unix()
	for _, d := range []string{"mine.example.com", "theirs.example.com"} {
		if _, err := e.db.ExecContext(context.Background(), `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES (?, ?, ?, 'static', 'active', ?)`,
			d, d[:4], "s_"+d[:4], now); err != nil {
			t.Fatal(err)
		}
	}
	clients := map[string]*client{auth.RoleOwner: owner}
	for _, role := range []string{auth.RoleAdmin, auth.RoleSiteManager, auth.RoleViewer} {
		email := role + "@example.com"
		rec := owner.do("POST", "/api/v1/users", map[string]any{"email": email, "role": role, "site_ids": []int64{1}})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", role, rec.Code, rec.Body)
		}
		temp := decode[struct{ Password string }](t, rec).Password
		c := e.signIn(email, temp)
		if rec := c.do("POST", "/api/v1/account/password", map[string]string{"current_password": temp, "new_password": "my-own-strong-passphrase-3"}); rec.Code != http.StatusNoContent {
			t.Fatalf("%s change password: %d %s", role, rec.Code, rec.Body)
		}
		if role == auth.RoleAdmin {
			enrollTOTP(t, c)
		}
		clients[role] = c
	}
	return e, clients[actor]
}

func enrollTOTP(t *testing.T, c *client) {
	t.Helper()
	rec := c.do("POST", "/api/v1/account/totp/setup", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("totp setup: %d %s", rec.Code, rec.Body)
	}
	st := decode[auth.ClaimStart](t, rec)
	code, _ := auth.TOTPCode(st.TOTPSecret, auth.TOTPStep(time.Now()))
	if rec := c.do("POST", "/api/v1/account/totp/confirm", map[string]string{"ticket": st.Ticket, "code": code}); rec.Code != http.StatusOK {
		t.Fatalf("totp confirm: %d %s", rec.Code, rec.Body)
	}
}

func askEveryRoute(t *testing.T, actor string) map[string]answer {
	t.Helper()
	e, c := permissionWorld(t, actor)
	out := map[string]answer{}
	for _, k := range apiRoutes(t, e.h) {
		if publicRoutes[k.String()] || ownAccountRoute.MatchString(k.route) || streams[k.String()] {
			continue
		}
		rec := c.do(k.method, samplePath(k.route), sampleBody(k.method))
		e.server.jobs.Wait()
		out[k.String()] = answer{rec.Code, errorCode(rec.Body.Bytes())}
	}
	return out
}

func TestEveryRoleOnEveryRoute(t *testing.T) {
	answers := map[string]map[string]answer{}
	for _, role := range []string{auth.RoleOwner, auth.RoleAdmin, auth.RoleSiteManager, auth.RoleViewer} {
		answers[role] = askEveryRoute(t, role)
	}
	forbidden := answer{http.StatusForbidden, "forbidden"}
	for key, want := range answers[auth.RoleOwner] {
		if want.status == http.StatusUnauthorized || want.status == http.StatusForbidden {
			t.Errorf("%s: the owner is refused: %+v", key, want)
		}
		method, route, _ := strings.Cut(key, " ")
		siteWide := siteRoute.MatchString(route) && !serverOnly[key]
		for _, role := range []string{auth.RoleAdmin, auth.RoleSiteManager, auth.RoleViewer} {
			got := answers[role][key]
			exp := want
			switch {
			case role == auth.RoleAdmin, everyRoleRoute.MatchString(key):
			case !siteWide:
				exp = forbidden
			case role == auth.RoleViewer && (!isSafeMethod(method) || viewerReadsNot[key]):
				exp = forbidden
			}
			if got != exp {
				t.Errorf("%s as %s: %+v, want %+v (owner: %+v)", key, role, got, exp, want)
			}
		}
	}
	byStatus := map[int]int{}
	for key, a := range answers[auth.RoleOwner] {
		byStatus[a.status]++
		if a.status >= 500 {
			t.Errorf("%s: the owner's request failed inside the panel: %+v", key, a)
		}
	}
	t.Logf("%d routes × 4 roles compared; the owner's answers by status: %v", len(answers[auth.RoleOwner]), byStatus)
}

var (
	beforeGates = map[string]bool{"GET /api/v1/auth/me": true, "POST /api/v1/auth/logout": true, "POST /api/v1/account/totp/setup": true,
		"POST /api/v1/account/totp/confirm": true, "POST /api/v1/account/password": true}
	needConfirmation = []string{
		"DELETE /api/v1/backups/destinations/{did}", "DELETE /api/v1/sites/{id}", "DELETE /api/v1/sites/{id}/databases/{name}",
		"DELETE /api/v1/users/{id}", "GET /api/v1/support-bundle", "POST /api/v1/backups/destinations/{did}/password",
		"POST /api/v1/firewall/change", "POST /api/v1/security/fix/{fix}", "POST /api/v1/sites/{id}/backups/restore",
		"POST /api/v1/sites/{id}/staging/push", "POST /api/v1/sites/{id}/wordpress/uninstall", "POST /api/v1/terminal/ready",
		"POST /api/v1/updates/apply", "POST /api/v1/users", "POST /api/v1/users/{id}/reset-password", "POST /api/v1/users/{id}/reset-totp",
		"PUT /api/v1/mail", "PUT /api/v1/ssh-server", "PUT /api/v1/users/{id}",
	}
)

func expectEveryRoute(t *testing.T, e *env, c *client, skip func(routeKey) bool, want func(routeKey) answer) {
	t.Helper()
	for _, k := range apiRoutes(t, e.h) {
		if publicRoutes[k.String()] || skip(k) {
			continue
		}
		rec := c.do(k.method, samplePath(k.route), sampleBody(k.method))
		e.server.jobs.Wait()
		if got, exp := (answer{rec.Code, errorCode(rec.Body.Bytes())}), want(k); got != exp {
			t.Errorf("%s: %+v, want %+v", k, got, exp)
		}
	}
}

func TestTemporaryPasswordOpensNothingElse(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	rec := owner.do("POST", "/api/v1/users", map[string]any{"email": "new@example.com", "role": auth.RoleAdmin, "site_ids": []int64{}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user: %d %s", rec.Code, rec.Body)
	}
	c := e.signIn("new@example.com", decode[struct{ Password string }](t, rec).Password)
	expectEveryRoute(t, e, c, func(k routeKey) bool { return beforeGates[k.String()] }, func(routeKey) answer {
		return answer{http.StatusForbidden, "password_change_required"}
	})
}

func TestNoTwoStepLoginOpensNothingElse(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	e.claim()
	if err := e.svc.DisableTOTP(context.Background(), email); err != nil {
		t.Fatal(err)
	}
	c := &client{e: e}
	if rec := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password}); rec.Code != http.StatusOK {
		t.Fatalf("login: %d", rec.Code)
	}
	expectEveryRoute(t, e, c, func(k routeKey) bool { return beforeGates[k.String()] }, func(routeKey) answer {
		return answer{http.StatusForbidden, "totp_required"}
	})
}

func TestEveryWriteRefusesForgedRequests(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	forged := []struct {
		name string
		edit func(*http.Request)
		want answer
	}{
		{"wrong CSRF token", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "forged") }, answer{http.StatusForbidden, "bad_csrf"}},
		{"no CSRF token", func(r *http.Request) { r.Header.Del("X-CSRF-Token") }, answer{http.StatusForbidden, "bad_csrf"}},
		{"another origin", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, answer{http.StatusForbidden, "bad_origin"}},
		{"a cross-site form", func(r *http.Request) { r.Header.Del("Origin"); r.Header.Set("Sec-Fetch-Site", "cross-site") }, answer{http.StatusForbidden, "bad_origin"}},
		{"a form body", func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }, answer{http.StatusUnsupportedMediaType, "bad_content_type"}},
	}
	n := 0
	for _, k := range apiRoutes(t, e.h) {
		if isSafeMethod(k.method) {
			continue
		}
		n++
		for _, f := range forged {
			if publicRoutes[k.String()] && strings.Contains(f.name, "CSRF") {
				continue
			}
			req := httptest.NewRequest(k.method, "https://panel.test"+samplePath(k.route), strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://panel.test")
			req.AddCookie(owner.cookie)
			req.Header.Set("X-CSRF-Token", owner.csrf)
			f.edit(req)
			rec := httptest.NewRecorder()
			e.h.ServeHTTP(rec, req)
			if got := (answer{rec.Code, errorCode(rec.Body.Bytes())}); got != f.want {
				t.Errorf("%s with %s: %+v, want %+v", k, f.name, got, f.want)
			}
		}
	}
	t.Logf("%d writes × %d forgeries", n, len(forged))
}

func TestExactlyTheSensitiveActionsNeedThePassword(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	if _, err := e.db.ExecContext(context.Background(), `UPDATE sessions SET confirmed_until = 0`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(context.Background(), `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES ('mine.example.com', 'mine', 's_mine', 'static', 'active', 1)`); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, k := range apiRoutes(t, e.h) {
		if publicRoutes[k.String()] || streams[k.String()] || ownAccountRoute.MatchString(k.route) {
			continue
		}
		rec := owner.do(k.method, samplePath(k.route), sampleBody(k.method))
		e.server.jobs.Wait()
		if errorCode(rec.Body.Bytes()) == "confirm_required" {
			got = append(got, k.String())
		}
	}
	slices.Sort(got)
	want := slices.Sorted(slices.Values(needConfirmation))
	if !slices.Equal(got, want) {
		t.Errorf("routes that need the password entered again:\n got  %q\n want %q", got, want)
	}
}

func TestSignedOutAndOtherAccountsWebsites(t *testing.T) {
	e, manager := permissionWorld(t, auth.RoleSiteManager)
	theirs := regexp.MustCompile(`^/api/v1/sites/\{id\}`)
	for _, k := range apiRoutes(t, e.h) {
		if publicRoutes[k.String()] {
			continue
		}
		path := samplePath(k.route)
		if rec := (&client{e: e}).do(k.method, path, sampleBody(k.method)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s signed out: %d", k, rec.Code)
		}
		if !theirs.MatchString(k.route) || serverOnly[k.String()] {
			continue
		}
		other := strings.Replace(path, "/sites/1", "/sites/2", 1)
		if rec := manager.do(k.method, other, sampleBody(k.method)); rec.Code != http.StatusNotFound {
			t.Errorf("%s on another account's website: %d %s", k, rec.Code, rec.Body)
		}
	}
}
