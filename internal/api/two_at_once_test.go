package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type pairWorld struct {
	site, dest, plan, user int64
	domain                 string
}

type pairAction struct {
	name string
	run  func(c *client, w pairWorld) int
}

func send(method, path string, body any) func(c *client, w pairWorld) int {
	return func(c *client, w pairWorld) int {
		r := strings.NewReplacer("{site}", fmt.Sprint(w.site), "{dest}", fmt.Sprint(w.dest), "{plan}", fmt.Sprint(w.plan), "{user}", fmt.Sprint(w.user))
		if b, ok := body.(func(pairWorld) any); ok {
			return c.do(method, r.Replace(path), b(w)).Code
		}
		return c.do(method, r.Replace(path), body).Code
	}
}

var pairActions = []pairAction{
	{"add a site", send("POST", "/api/v1/sites", map[string]any{"domain": "new.example.com", "kind": "static", "www": "off"})},
	{"change the site", send("PUT", "/api/v1/sites/{site}", map[string]any{"php": "8.3", "www": "off", "aliases": []string{"shop.example.net"}})},
	{"delete the site", send("DELETE", "/api/v1/sites/{site}", func(w pairWorld) any { return map[string]string{"confirm": w.domain} })},
	{"set redirects", send("PUT", "/api/v1/sites/{site}/redirects", map[string]any{"redirects": []map[string]any{{"from": "/old", "to": "/new", "code": 301}}})},
	{"add a cron job", send("POST", "/api/v1/sites/{site}/cron", map[string]any{"schedule": "*/5 * * * *", "command": "php cron.php"})},
	{"repair the site", send("POST", "/api/v1/sites/{site}/repair", nil)},
	{"repair every site", send("POST", "/api/v1/repair", nil)},
	{"create a staging copy", send("POST", "/api/v1/sites/{site}/staging", map[string]any{})},
	{"measure disk usage", send("POST", "/api/v1/sites/{site}/usage/measure", nil)},
	{"back up the site", send("POST", "/api/v1/sites/{site}/backups", func(w pairWorld) any { return map[string]int64{"destination_id": w.dest} })},
	{"run the backup plan", send("POST", "/api/v1/backups/plans/{plan}/run", nil)},
	{"delete the backup plan", send("DELETE", "/api/v1/backups/plans/{plan}", nil)},
	{"delete the destination", send("DELETE", "/api/v1/backups/destinations/{dest}", nil)},
	{"scan the site", send("POST", "/api/v1/malware/scan", func(w pairWorld) any { return map[string]int64{"site_id": w.site} })},
	{"give a user the site", send("PUT", "/api/v1/users/{user}", func(w pairWorld) any {
		return map[string]any{"email": "pair@example.com", "role": "viewer", "site_ids": []int64{w.site}}
	})},
	{"delete the user", send("DELETE", "/api/v1/users/{user}", nil)},
}

// Any two actions, the second sent while the first one's job still runs, or both at the same
// moment: each is done or refused with a reason, and the panel stays consistent.
func TestTwoActionsAtOnce(t *testing.T) {
	tmpl := pairTemplate(t)
	for i, a := range pairActions {
		for j, b := range pairActions {
			t.Run(a.name+" then "+b.name, func(t *testing.T) { t.Parallel(); twoActions(t, tmpl, a, b, false) })
			if j >= i {
				t.Run(a.name+" with "+b.name, func(t *testing.T) { t.Parallel(); twoActions(t, tmpl, a, b, true) })
			}
		}
	}
}

type template struct {
	db    string
	owner client
	world pairWorld
}

// Two sites, a backup destination with a plan for one of them, and a viewer of the other.
func pairTemplate(t *testing.T) template {
	r := newRobot(t, 0)
	w := pairWorld{domain: "shop.example.com"}
	setup := []struct {
		path string
		body any
	}{
		{"/api/v1/sites", map[string]any{"domain": w.domain, "kind": "php", "php": "8.3", "www": "apex"}},
		{"/api/v1/sites", map[string]any{"domain": "blog.example.com", "kind": "static", "www": "off"}},
		{"/api/v1/backups/destinations", map[string]any{"name": "Disk", "kind": "local", "path": "/var/backups/skpanel"}},
	}
	for _, s := range setup {
		if rec := r.owner.do("POST", s.path, s.body); rec.Code >= 300 {
			t.Fatalf("set up %s: %d %s", s.path, rec.Code, rec.Body)
		}
		r.e.jobs.Wait()
	}
	var blog int64
	for _, s := range r.sites() {
		if s.Domain == w.domain {
			w.site = s.ID
		} else {
			blog = s.ID
		}
	}
	if rec := r.owner.do("POST", "/api/v1/users", map[string]any{"email": "pair@example.com", "role": "viewer", "site_ids": []int64{blog}}); rec.Code >= 300 {
		t.Fatalf("set up a user: %d %s", rec.Code, rec.Body)
	}
	for _, u := range r.users() {
		if u.Email == "pair@example.com" {
			w.user = u.ID
		}
	}
	w.dest = r.backups().Destinations[0].ID
	if rec := r.owner.do("POST", "/api/v1/backups/plans", map[string]any{"name": "Nightly", "destination_id": w.dest, "site_ids": []int64{w.site},
		"frequency": "daily", "hour": 3, "keep_daily": 7, "enabled": true}); rec.Code >= 300 {
		t.Fatalf("set up a plan: %d %s", rec.Code, rec.Body)
	}
	w.plan = r.backups().Plans[0].ID
	db := filepath.Join(t.TempDir(), "state.db")
	if _, err := r.e.db.ExecContext(context.Background(), `VACUUM INTO ?`, db); err != nil {
		t.Fatal(err)
	}
	return template{db: db, owner: *r.owner, world: w}
}

func twoActions(t *testing.T, tmpl template, a, b pairAction, together bool) {
	dir := t.TempDir()
	data, err := os.ReadFile(tmpl.db)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.db"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvIn(t, &fakeAgent{delay: time.Millisecond}, dir)
	owner := tmpl.owner
	owner.e = e
	r := &robot{t: t, e: e, owner: &owner, members: map[string]*client{}, twoStep: map[string]bool{}}

	codes := make([]int, 2)
	first, second := owner, owner
	if together {
		var wg sync.WaitGroup
		wg.Go(func() { codes[0] = a.run(&first, tmpl.world) })
		wg.Go(func() { codes[1] = b.run(&second, tmpl.world) })
		wg.Wait()
	} else {
		codes[0] = a.run(&first, tmpl.world)
		codes[1] = b.run(&second, tmpl.world)
	}
	e.jobs.Wait()
	for k, code := range codes {
		if code >= 500 {
			t.Fatalf("%s answered %d", []string{a.name, b.name}[k], code)
		}
	}
	r.done = append(r.done, fmt.Sprintf("%s (%d)", a.name, codes[0]), fmt.Sprintf("%s (%d)", b.name, codes[1]))
	r.check(strings.Join(r.done, ", "))
}
