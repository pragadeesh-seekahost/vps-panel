package api

import (
	"context"
	"net"
	"net/http"
	"net/http/fcgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// get sends a browser-style GET to the gateway.
func (c *client) get(path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "https://panel.test"+path, nil)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	for k, v := range header {
		if k == "Cookie" && req.Header.Get("Cookie") != "" {
			v = req.Header.Get("Cookie") + "; " + v
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.e.h.ServeHTTP(rec, req)
	return rec
}

func TestPhpMyAdminGateway(t *testing.T) {
	agent := &fakeAgent{pma: agentproto.PMAStatus{Latest: "5.2.3"}}
	e := newEnv(t, agent)
	owner, _ := e.claim()
	if _, err := e.db.ExecContext(context.Background(), `INSERT INTO sites (domain, slug, system_user, kind, php_version, state, created_at) VALUES ('shop.example.com', 'shop', 's_shop', 'php', '8.3', 'active', 1)`); err != nil {
		t.Fatal(err)
	}

	// Not set up yet.
	if rec := owner.do("POST", "/api/v1/sites/1/phpmyadmin", map[string]string{}); rec.Code != http.StatusConflict {
		t.Fatalf("open before setup: %d %s", rec.Code, rec.Body)
	}

	// A fake phpMyAdmin: files on disk and a FastCGI responder.
	root := filepath.Join(t.TempDir(), "pma")
	for name, body := range map[string]string{"index.php": "<?php", "config.inc.php": "secret", "js/app.js": "app()", "vendor/x.js": "v"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sock := filepath.Join(t.TempDir(), "pma.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	var seen *http.Request
	var seenEnv map[string]string
	go fcgi.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen, seenEnv = r, fcgi.ProcessEnv(r)
		mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "phpMyAdmin", Value: "s1", Path: "/pma/"})
		w.Write([]byte("pma page"))
	}))
	agent.pma = agentproto.PMAStatus{Installed: true, Version: "5.2.3", Latest: "5.2.3", PHP: "8.3", Socket: sock, Root: root}

	if rec := owner.do("POST", "/api/v1/sites/1/phpmyadmin", map[string]string{"db": "other_db"}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("another site's database: %d", rec.Code)
	}
	rec := owner.do("POST", "/api/v1/sites/1/phpmyadmin", map[string]string{"db": "shop_wp"})
	if rec.Code != http.StatusOK || decode[struct{ URL string }](t, rec).URL != "/pma/index.php?route=/database/structure&db=shop_wp" {
		t.Fatalf("open: %d %s", rec.Code, rec.Body)
	}
	// Opening again reuses the login.
	owner.do("POST", "/api/v1/sites/1/phpmyadmin", map[string]string{})
	if n := len(slices.DeleteFunc(slices.Clone(agent.actions), func(a string) bool { return a != "pma.login shop" })); n != 1 {
		t.Fatalf("logins %v", agent.actions)
	}

	rec = owner.get("/pma/index.php?route=/", map[string]string{
		"X-Skpanel-Pma-User": "root", "X-Skpanel_Pma_Password": "x", "Proxy": "http://evil", "Cookie": "pma_lang=en",
	})
	if rec.Code != http.StatusOK || rec.Body.String() != "pma page" || !strings.Contains(rec.Header().Get("Set-Cookie"), "phpMyAdmin=s1") {
		t.Fatalf("php: %d %s %v", rec.Code, rec.Body, rec.Header())
	}
	if rec.Header().Get("Content-Security-Policy") != "" {
		t.Error("the panel's CSP was sent with phpMyAdmin's page")
	}
	mu.Lock()
	if got := seen.Header.Get("X-Skpanel-Pma-User"); got != "skppma_shop" {
		t.Errorf("login header %q", got)
	}
	if seen.Header.Get("X-Skpanel-Pma-Password") != "pw" || seen.Header.Get("Proxy") != "" {
		t.Errorf("headers %v", seen.Header)
	}
	if c := seen.Header.Get("Cookie"); strings.Contains(c, sessionCookie) || !strings.Contains(c, "pma_lang=en") {
		t.Errorf("cookies passed on: %q", c)
	}
	// (net/http/fcgi keeps the standard variables out of ProcessEnv.)
	if seenEnv["SCRIPT_FILENAME"] != root+"/index.php" || seen.URL.Path != "/pma/index.php" || seen.TLS == nil {
		t.Errorf("env %v", seenEnv)
	}
	mu.Unlock()

	for path, want := range map[string]int{
		"/pma/js/app.js": 200, "/pma/config.inc.php": 404, "/pma/vendor/x.js": 404, "/pma/js/../config.inc.php": 404,
		"/pma/setup/index.php": 404, "/pma": 302,
	} {
		if rec := owner.get(path, nil); rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
	if rec := (&client{e: e}).get("/pma/index.php", nil); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		t.Fatalf("signed out: %d %v", rec.Code, rec.Header())
	}

	// A viewer may not open it.
	rec = owner.do("POST", "/api/v1/users", map[string]any{"email": "look@example.com", "role": "viewer", "site_ids": []int64{1}})
	viewer := e.signIn("look@example.com", decode[struct{ Password string }](t, rec).Password)
	viewer.do("POST", "/api/v1/account/password", map[string]string{"current_password": decode[struct{ Password string }](t, rec).Password, "new_password": "my-own-strong-passphrase-3"})
	if rec := viewer.do("POST", "/api/v1/sites/1/phpmyadmin", map[string]string{}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer opened phpMyAdmin: %d %s", rec.Code, rec.Body)
	}

	// Signing out of phpMyAdmin drops the login; the next page gets none.
	if rec := owner.get("/pma/skpanel-logout", nil); rec.Code != 200 || !slices.Contains(agent.actions, "pma.logout skppma_shop") {
		t.Fatalf("logout: %d %v", rec.Code, agent.actions)
	}
	owner.get("/pma/index.php", nil)
	mu.Lock()
	if seen.Header.Get("X-Skpanel-Pma-User") != "" {
		t.Error("login sent after signing out")
	}
	mu.Unlock()

	// Signing out of the panel drops it too.
	owner.do("POST", "/api/v1/sites/1/phpmyadmin", map[string]string{})
	agent.actions = nil
	owner.do("POST", "/api/v1/auth/logout", nil)
	if !slices.Contains(agent.actions, "pma.logout skppma_shop") {
		t.Fatalf("panel logout kept the login: %v", agent.actions)
	}
}
