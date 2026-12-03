package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

// signIn logs in with a temporary password and replaces it.
func (e *env) signIn(email, temp string) *client {
	e.t.Helper()
	c := &client{e: e}
	if rec := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": temp}); rec.Code != 200 {
		e.t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body)
	}
	return c
}

func TestSiteScopedRoles(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	ctx := context.Background()
	now := time.Now().Unix()
	for _, d := range []string{"mine.example.com", "other.example.com"} {
		if _, err := e.db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES (?, ?, ?, 'static', 'active', ?)`,
			d, d[:4], "s_"+d[:4], now); err != nil {
			t.Fatal(err)
		}
	}

	rec := owner.do("POST", "/api/v1/users", map[string]any{"email": "dev@example.com", "role": "site_manager", "site_ids": []int64{1}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user: %d %s", rec.Code, rec.Body)
	}
	temp := decode[struct{ Password string }](t, rec).Password
	rec = owner.do("POST", "/api/v1/users", map[string]any{"email": "look@example.com", "role": "viewer", "site_ids": []int64{1}})
	viewerTemp := decode[struct{ Password string }](t, rec).Password

	dev := e.signIn("dev@example.com", temp)
	// Nothing but changing the temporary password works first.
	if rec := dev.do("GET", "/api/v1/sites", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("temporary password allowed access: %d", rec.Code)
	}
	if rec := dev.do("POST", "/api/v1/account/password", map[string]string{"current_password": temp, "new_password": "my-own-strong-passphrase-3"}); rec.Code != http.StatusNoContent {
		t.Fatalf("change password: %d %s", rec.Code, rec.Body)
	}

	// Only the assigned site is visible; others answer 404 everywhere.
	list := decode[struct{ Sites []struct{ ID int64 } }](t, dev.do("GET", "/api/v1/sites", nil))
	if len(list.Sites) != 1 || list.Sites[0].ID != 1 {
		t.Fatalf("site list %+v", list)
	}
	for _, p := range []string{"/api/v1/sites/2", "/api/v1/sites/2/files?path=public", "/api/v1/sites/2/cron", "/api/v1/sites/2/databases",
		"/api/v1/sites/2/backups?destination=1", "/api/v1/sites/2/backup-destinations", "/api/v1/sites/2/backups/browse?destination=1&snapshot=abcdef12", "/api/v1/sites/2/stats", "/api/v1/sites/2/usage"} {
		if rec := dev.do("GET", p, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if rec := dev.do("GET", "/api/v1/sites/1/cron", nil); rec.Code != http.StatusOK {
		t.Errorf("own site cron: %d %s", rec.Code, rec.Body)
	}
	// The server itself stays with owners and admins.
	if rec := dev.do("POST", "/api/v1/sites/2/backups/restore", map[string]any{"destination_id": 1, "snapshot": "abcdef12", "files": true}); rec.Code != http.StatusNotFound {
		t.Errorf("restore into another site: %d", rec.Code)
	}
	for _, p := range []string{"/api/v1/system/info", "/api/v1/services", "/api/v1/users", "/api/v1/audit", "/api/v1/updates",
		"/api/v1/security", "/api/v1/firewall", "/api/v1/fail2ban", "/api/v1/ssh-server", "/api/v1/malware", "/api/v1/backups", "/api/v1/backups/ssh-key"} {
		if rec := dev.do("GET", p, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if rec := dev.do("DELETE", "/api/v1/sites/1", map[string]string{"confirm": "mine.example.com"}); rec.Code != http.StatusForbidden {
		t.Errorf("site manager deleted a site: %d", rec.Code)
	}
	if rec := dev.do("POST", "/api/v1/users", map[string]any{"email": "x@example.com", "role": "viewer", "site_ids": []int64{1}}); rec.Code != http.StatusForbidden {
		t.Errorf("site manager created a user: %d", rec.Code)
	}

	// A viewer may look but not change.
	viewer := e.signIn("look@example.com", viewerTemp)
	viewer.do("POST", "/api/v1/account/password", map[string]string{"current_password": viewerTemp, "new_password": "viewer-own-passphrase-44"})
	if rec := viewer.do("GET", "/api/v1/sites/1/cron", nil); rec.Code != http.StatusOK {
		t.Errorf("viewer read: %d", rec.Code)
	}
	if rec := viewer.do("GET", "/api/v1/sites/1/stats?range=30d", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"range":"30d"`) {
		t.Errorf("viewer read the visitor stats: %d %s", rec.Code, rec.Body)
	}
	if rec := viewer.do("GET", "/api/v1/sites/1/stats?range=forever", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown stats range: %d", rec.Code)
	}
	if rec := viewer.do("GET", "/api/v1/sites/1/usage", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"history":[]`) {
		t.Errorf("viewer read the disk usage: %d %s", rec.Code, rec.Body)
	}
	if rec := viewer.do("POST", "/api/v1/sites/1/usage/measure", nil); rec.Code != http.StatusForbidden {
		t.Errorf("viewer started a measure: %d", rec.Code)
	}
	if rec := dev.do("POST", "/api/v1/sites/2/usage/measure", nil); rec.Code != http.StatusNotFound {
		t.Errorf("measured another site: %d", rec.Code)
	}
	if rec := dev.do("POST", "/api/v1/sites/1/usage/measure", nil); rec.Code != http.StatusAccepted {
		t.Errorf("site manager measured their site: %d %s", rec.Code, rec.Body)
	}
	e.server.jobs.Wait()
	if rec := dev.do("GET", "/api/v1/sites", nil); !strings.Contains(rec.Body.String(), `"usage":{"1":{`) {
		t.Errorf("the site list has no sizes: %s", rec.Body)
	}
	if rec := viewer.do("POST", "/api/v1/sites/1/cron", map[string]any{"schedule": "* * * * *", "command": "id", "enabled": true}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer added a cron job: %d", rec.Code)
	}
	if rec := viewer.do("PUT", "/api/v1/sites/1", map[string]any{"www": "off"}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer changed site settings: %d", rec.Code)
	}
	if rec := viewer.do("POST", "/api/v1/sites/1/backups", map[string]any{"destination_id": 1}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer started a backup: %d", rec.Code)
	}
	if rec := viewer.do("POST", "/api/v1/sites/1/backups/restore", map[string]any{"destination_id": 1, "snapshot": "abcdef12", "files": true}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer restored: %d", rec.Code)
	}
	if rec := viewer.do("POST", "/api/v1/firewall/change", map[string]any{"action": "disable"}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer changed the firewall: %d", rec.Code)
	}

	// Removing the site from the account hides it at once.
	users := decode[struct{ Users []auth.UserInfo }](t, owner.do("GET", "/api/v1/users", nil))
	var devID int64
	for _, u := range users.Users {
		if u.Email == "dev@example.com" {
			devID = u.ID
		}
	}
	if rec := owner.do("PUT", "/api/v1/users/"+itoa(devID), map[string]any{"role": "site_manager", "site_ids": []int64{2}}); rec.Code != http.StatusNoContent {
		t.Fatalf("update scopes: %d %s", rec.Code, rec.Body)
	}
	if rec := dev.do("GET", "/api/v1/sites/1", nil); rec.Code != http.StatusNotFound {
		t.Errorf("site still visible after removal: %d", rec.Code)
	}
}

func itoa(n int64) string {
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestSensitiveActionsNeedPassword(t *testing.T) {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	// The sign-in was long ago.
	if _, err := e.db.ExecContext(context.Background(), `UPDATE sessions SET confirmed_until = 0`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ method, path string }{
		{"DELETE", "/api/v1/sites/1"}, {"POST", "/api/v1/users"}, {"POST", "/api/v1/firewall/change"},
		{"POST", "/api/v1/backups/destinations/1/password"}, {"POST", "/api/v1/updates/apply"},
	} {
		rec := owner.do(c.method, c.path, map[string]any{})
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "confirm_required") {
			t.Errorf("%s %s without a recent password: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
	// Ordinary actions still work.
	if rec := owner.do("GET", "/api/v1/sites", nil); rec.Code != http.StatusOK {
		t.Fatalf("list sites: %d", rec.Code)
	}
	if rec := owner.do("POST", "/api/v1/auth/confirm", map[string]string{"password": "nope-nope-nope"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", rec.Code)
	}
	if rec := owner.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}); rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do("POST", "/api/v1/users", map[string]any{"email": "dev@example.com", "role": "viewer", "site_ids": []int64{}}); rec.Code == http.StatusForbidden {
		t.Fatalf("still blocked after confirming: %s", rec.Body)
	}
}
