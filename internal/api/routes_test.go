package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

// TestEveryRouteIsProtected walks the panel's real route table, so a route
// added later without the right checks fails here:
//   - signed out, every API route answers 401 (except sign-in and claim);
//   - server-wide routes refuse site managers and viewers (403);
//   - routes about one website hide websites the account was not given
//     (404), whatever the method.
func TestEveryRouteIsProtected(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	ctx := context.Background()
	now := time.Now().Unix()
	for _, d := range []string{"theirs.example.com", "mine.example.com"} {
		if _, err := e.db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES (?, ?, ?, 'static', 'active', ?)`,
			d, d[:4], "s_"+d[:4], now); err != nil {
			t.Fatal(err)
		}
	}
	// A site manager and a viewer of site 2; site 1 belongs to neither.
	users := map[string]*client{}
	for _, role := range []string{"site_manager", "viewer"} {
		email := role + "@example.com"
		rec := owner.do("POST", "/api/v1/users", map[string]any{"email": email, "role": role, "site_ids": []int64{2}})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", role, rec.Code, rec.Body)
		}
		temp := decode[struct{ Password string }](t, rec).Password
		c := e.signIn(email, temp)
		if rec := c.do("POST", "/api/v1/account/password", map[string]string{"current_password": temp, "new_password": "my-own-strong-passphrase-3"}); rec.Code != http.StatusNoContent {
			t.Fatalf("change password: %d %s", rec.Code, rec.Body)
		}
		users[role] = c
	}

	public := map[string]bool{"GET /api/v1/status": true, "POST /api/v1/claim/start": true, "POST /api/v1/claim/complete": true,
		"POST /api/v1/auth/login": true, "POST /api/v1/auth/mfa": true, "GET /api/v1/healthz": true, "GET /healthz": true}
	// Routes every signed-in account may use (each limits itself to the
	// account's websites or shows nothing about the server).
	everyone := regexp.MustCompile(`^((GET|POST|DELETE|PUT) /api/v1/(auth|account)/.*|GET /api/v1/(sites|jobs|jobs/\{id\}|cron/preview|stack|phpmyadmin))$`)
	oneSite := regexp.MustCompile(`^/api/v1/sites/\{id\}`)
	param := regexp.MustCompile(`\{[^}]+\}`)

	n := 0
	err := chi.Walk(e.server.Handler().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api/") {
			return nil
		}
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*/", "/"), "/")
		key := method + " " + route
		if public[key] {
			return nil
		}
		n++
		// Site 1: not given to the site manager or the viewer.
		path := param.ReplaceAllStringFunc(route, func(p string) string {
			if p == "{id}" {
				return "1"
			}
			return "x1"
		})
		body := map[string]any{}
		if method == http.MethodGet {
			body = nil
		}
		if rec := (&client{e: e}).do(method, path, body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s signed out: %d", key, rec.Code)
		}
		if everyone.MatchString(key) {
			return nil // (calling them as the users would sign them out)
		}
		for role, c := range users {
			rec := c.do(method, path, body)
			switch {
			case oneSite.MatchString(route):
				// 404: the website is hidden; 403: the route is for owners
				// and admins and refuses before looking the website up.
				if rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
					t.Errorf("%s as %s, another account's website: %d %s", key, role, rec.Code, rec.Body)
				}
			default:
				if rec.Code != http.StatusForbidden {
					t.Errorf("%s as %s, a server-wide route: %d %s", key, role, rec.Code, rec.Body)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 100 {
		t.Fatalf("only %d routes walked; the walk is not seeing the route table", n)
	}
	t.Logf("%d routes checked", n)
}
