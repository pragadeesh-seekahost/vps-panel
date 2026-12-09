package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A robot user: random sequences of changes through the API, with the panel's promises checked after every step.
func TestRobotUser(t *testing.T) {
	runs, steps := 8, 40
	if n, err := strconv.Atoi(os.Getenv("SKPANEL_ROBOT_RUNS")); err == nil {
		runs = n
	}
	for seed := range runs {
		t.Run(strconv.Itoa(seed), func(t *testing.T) {
			r := newRobot(t, uint64(seed))
			for step := range steps {
				action := r.pick()
				action(r)
				r.e.jobs.Wait()
				r.check(fmt.Sprintf("seed %d step %d after %s", seed, step, strings.Join(r.done[max(0, len(r.done)-3):], ", ")))
			}
		})
	}
}

type robot struct {
	t       *testing.T
	e       *env
	rnd     *rand.Rand
	owner   *client
	members map[string]*client
	twoStep map[string]bool
	done    []string
}

func newRobot(t *testing.T, seed uint64) *robot {
	e := newEnv(t, &fakeAgent{})
	owner, _ := e.claim()
	if rec := owner.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}); rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	return &robot{t: t, e: e, rnd: rand.New(rand.NewPCG(seed, 1)), owner: owner, members: map[string]*client{}, twoStep: map[string]bool{}}
}

type siteView struct {
	ID      int64    `json:"id"`
	Domain  string   `json:"domain"`
	WWW     string   `json:"www"`
	Aliases []string `json:"aliases"`
}

type backupsView struct {
	Destinations []struct {
		ID int64 `json:"id"`
	} `json:"destinations"`
	Plans []struct {
		ID      int64   `json:"id"`
		Name    string  `json:"name"`
		SiteIDs []int64 `json:"site_ids"`
	} `json:"plans"`
}

type userView struct {
	ID      int64   `json:"id"`
	Email   string  `json:"email"`
	Role    string  `json:"role"`
	SiteIDs []int64 `json:"site_ids"`
}

// Every answer is either done or refused with a reason; never a server error.
func (r *robot) call(c *client, what, method, path string, body any) (int, []byte) {
	rec := c.do(method, path, body)
	r.done = append(r.done, fmt.Sprintf("%s (%d)", what, rec.Code))
	if rec.Code >= 500 {
		r.t.Fatalf("%s: %s %s answered %d: %s", what, method, path, rec.Code, rec.Body)
	}
	return rec.Code, rec.Body.Bytes()
}

func (r *robot) sites() []siteView {
	return decode[struct{ Sites []siteView }](r.t, r.owner.do("GET", "/api/v1/sites", nil)).Sites
}

func (r *robot) users() []userView {
	return decode[struct{ Users []userView }](r.t, r.owner.do("GET", "/api/v1/users", nil)).Users
}

func (r *robot) backups() backupsView {
	return decode[backupsView](r.t, r.owner.do("GET", "/api/v1/backups", nil))
}

func (r *robot) siteIDs() []int64 {
	var ids []int64
	for _, s := range r.sites() {
		ids = append(ids, s.ID)
	}
	return ids
}

// A few names, so that the robot often reuses one another site already has.
func (r *robot) host() string {
	return []string{"shop", "blog", "www.shop", "api", "mail"}[r.rnd.IntN(5)] + "." + []string{"example.com", "example.net"}[r.rnd.IntN(2)]
}

func (r *robot) someSites() []int64 {
	var out []int64
	for _, id := range r.siteIDs() {
		if r.rnd.IntN(2) == 0 {
			out = append(out, id)
		}
	}
	if r.rnd.IntN(6) == 0 {
		out = append(out, 999)
	}
	return out
}

func (r *robot) anySite() (siteView, bool) {
	sites := r.sites()
	if len(sites) == 0 {
		return siteView{}, false
	}
	return sites[r.rnd.IntN(len(sites))], true
}

func (r *robot) anyUser() (userView, bool) {
	us := r.users()
	if len(us) < 2 {
		return userView{}, false
	}
	return us[1+r.rnd.IntN(len(us)-1)], true
}

// A person whose role changed or who was removed is signed out everywhere.
func (r *robot) signedOut(email string) {
	if c, ok := r.members[email]; ok {
		if rec := c.do("GET", "/api/v1/sites", nil); rec.Code != http.StatusUnauthorized {
			r.t.Fatalf("%s is still signed in (%d) after losing their account or role", email, rec.Code)
		}
		delete(r.members, email)
	}
}

func (r *robot) role() string {
	return []string{"admin", "site_manager", "viewer"}[r.rnd.IntN(3)]
}

func (r *robot) aliases() []string {
	var out []string
	for range r.rnd.IntN(3) {
		out = append(out, r.host())
	}
	return out
}

var robotActions = []struct {
	weight int
	run    func(*robot)
}{
	{5, memberActs},
	{4, func(r *robot) {
		r.call(r.owner, "add site", "POST", "/api/v1/sites", map[string]any{"domain": r.host(), "kind": []string{"static", "php"}[r.rnd.IntN(2)], "php": "8.3",
			"www": []string{"apex", "www", "off"}[r.rnd.IntN(3)], "aliases": r.aliases()})
	}},
	{3, func(r *robot) {
		if s, ok := r.anySite(); ok {
			r.call(r.owner, "change site", "PUT", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]any{"php": "8.3", "www": []string{"apex", "www", "off"}[r.rnd.IntN(3)], "aliases": r.aliases()})
		}
	}},
	{2, func(r *robot) {
		if s, ok := r.anySite(); ok {
			r.call(r.owner, "delete site", "DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": s.Domain})
		}
	}},
	{2, func(r *robot) {
		if s, ok := r.anySite(); ok {
			r.call(r.owner, "add cron job", "POST", fmt.Sprintf("/api/v1/sites/%d/cron", s.ID), map[string]any{"schedule": "*/5 * * * *", "command": "php cron.php"})
		}
	}},
	{2, func(r *robot) {
		if s, ok := r.anySite(); ok {
			r.call(r.owner, "set redirects", "PUT", fmt.Sprintf("/api/v1/sites/%d/redirects", s.ID), map[string]any{"redirects": []map[string]any{
				{"from": "/old", "to": []string{"/new", "https://" + r.host() + "/"}[r.rnd.IntN(2)], "code": 301}}})
		}
	}},
	{3, func(r *robot) {
		r.call(r.owner, "add user", "POST", "/api/v1/users", map[string]any{"email": fmt.Sprintf("u%d@example.com", r.rnd.IntN(4)),
			"role": r.role(), "site_ids": r.someSites()})
	}},
	{2, func(r *robot) {
		if u, ok := r.anyUser(); ok {
			role := r.role()
			code, _ := r.call(r.owner, "change user", "PUT", fmt.Sprintf("/api/v1/users/%d", u.ID), map[string]any{"email": u.Email, "role": role, "site_ids": r.someSites()})
			if code == http.StatusNoContent && role != u.Role {
				r.signedOut(u.Email)
			}
		}
	}},
	{1, func(r *robot) {
		if u, ok := r.anyUser(); ok {
			if code, _ := r.call(r.owner, "delete user", "DELETE", fmt.Sprintf("/api/v1/users/%d", u.ID), nil); code == http.StatusNoContent {
				r.signedOut(u.Email)
				delete(r.twoStep, u.Email)
			}
		}
	}},
	{5, func(r *robot) {
		u, ok := r.anyUser()
		if !ok {
			return
		}
		if _, ok := r.members[u.Email]; ok {
			return
		}
		if r.twoStep[u.Email] {
			if code, body := r.call(r.owner, "reset two-step sign-in", "POST", fmt.Sprintf("/api/v1/users/%d/reset-totp", u.ID), nil); code != http.StatusOK && code != http.StatusNoContent {
				r.t.Fatalf("reset two-step sign-in: %d %s", code, body)
			}
			delete(r.twoStep, u.Email)
		}
		code, body := r.call(r.owner, "new password", "POST", fmt.Sprintf("/api/v1/users/%d/reset-password", u.ID), nil)
		if code != http.StatusOK {
			r.t.Fatalf("reset password: %d %s", code, body)
		}
		var reset struct{ Password string }
		if err := json.Unmarshal(body, &reset); err != nil {
			r.t.Fatal(err)
		}
		c := &client{e: r.e, ip: fmt.Sprintf("198.51.100.%d", u.ID)}
		if rec := c.do("POST", "/api/v1/auth/login", map[string]string{"email": u.Email, "password": reset.Password}); rec.Code != http.StatusOK {
			r.t.Fatalf("sign in as %s: %d %s", u.Email, rec.Code, rec.Body)
		}
		if rec := c.do("POST", "/api/v1/account/password", map[string]string{"current_password": reset.Password, "new_password": "robot-strong-passphrase-7"}); rec.Code != http.StatusNoContent {
			r.t.Fatalf("change password: %d %s", rec.Code, rec.Body)
		}
		if u.Role == "admin" {
			enrollTOTP(r.t, c)
			r.twoStep[u.Email] = true
		}
		r.members[u.Email] = c
		r.done = append(r.done, "sign in as "+u.Email)
	}},
	{1, func(r *robot) {
		r.call(r.owner, "add destination", "POST", "/api/v1/backups/destinations", map[string]any{"name": fmt.Sprintf("Disk %d", r.rnd.IntN(3)), "kind": "local", "path": "/var/backups/skpanel"})
	}},
	{2, func(r *robot) {
		dests := r.backups().Destinations
		if len(dests) == 0 {
			return
		}
		r.call(r.owner, "add backup plan", "POST", "/api/v1/backups/plans", map[string]any{"name": fmt.Sprintf("Plan %d", r.rnd.IntN(3)),
			"destination_id": dests[r.rnd.IntN(len(dests))].ID, "all_sites": r.rnd.IntN(3) == 0, "site_ids": r.someSites(),
			"frequency": "daily", "hour": 3, "keep_daily": 7, "enabled": true})
	}},
	{1, func(r *robot) {
		dests := r.backups().Destinations
		if len(dests) > 0 {
			r.call(r.owner, "delete destination", "DELETE", fmt.Sprintf("/api/v1/backups/destinations/%d", dests[r.rnd.IntN(len(dests))].ID), nil)
		}
	}},
}

// A signed-in member adds a cron job to any site: allowed exactly when their role and sites permit it.
func memberActs(r *robot) {
	var who []userView
	for _, u := range r.users() {
		if _, ok := r.members[u.Email]; ok {
			who = append(who, u)
		}
	}
	site, ok := r.anySite()
	if len(who) == 0 || !ok {
		return
	}
	u := who[r.rnd.IntN(len(who))]
	mine := u.Role == "admin" || slices.Contains(u.SiteIDs, site.ID)
	want := http.StatusNotFound
	switch {
	case mine && u.Role == "viewer":
		want = http.StatusForbidden
	case mine:
		want = http.StatusCreated
	}
	code, body := r.call(r.members[u.Email], "member adds cron job", "POST", fmt.Sprintf("/api/v1/sites/%d/cron", site.ID), map[string]any{"schedule": "0 * * * *", "command": "php member.php"})
	if code != want {
		r.t.Fatalf("%s (%s) adding a cron job to site %d: %d, want %d: %s", u.Email, u.Role, site.ID, code, want, body)
	}
}

func (r *robot) pick() func(*robot) {
	total := 0
	for _, a := range robotActions {
		total += a.weight
	}
	n := r.rnd.IntN(total)
	for _, a := range robotActions {
		if n -= a.weight; n < 0 {
			return a.run
		}
	}
	panic("unreachable")
}

func (r *robot) check(where string) {
	t := r.t
	ctx := context.Background()
	if v := decode[struct{ OK bool }](t, r.owner.do("GET", "/api/v1/audit/verify", nil)); !v.OK {
		t.Fatalf("%s: activity log chain broken", where)
	}
	sites := r.sites()
	ids := r.siteIDs()
	hosts := map[string]int64{}
	for _, s := range sites {
		names := append([]string{s.Domain}, s.Aliases...)
		if s.WWW != "off" {
			names = append(names, "www."+s.Domain)
		}
		for _, h := range names {
			if other, ok := hosts[h]; ok && other != s.ID {
				t.Fatalf("%s: %s is served by sites %d and %d", where, h, other, s.ID)
			}
			hosts[h] = s.ID
		}
		if rec := r.owner.do("GET", fmt.Sprintf("/api/v1/sites/%d", s.ID), nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: site %d listed but answers %d", where, s.ID, rec.Code)
		}
	}
	for _, u := range r.users() {
		for _, id := range u.SiteIDs {
			if !slices.Contains(ids, id) {
				t.Fatalf("%s: %s still has deleted site %d", where, u.Email, id)
			}
		}
		c, ok := r.members[u.Email]
		if !ok {
			continue
		}
		want := u.SiteIDs
		if u.Role == "admin" {
			want = ids
		}
		rec := c.do("GET", "/api/v1/sites", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %s was signed out (%d)", where, u.Email, rec.Code)
		}
		var got []int64
		for _, s := range decode[struct{ Sites []siteView }](t, rec).Sites {
			got = append(got, s.ID)
		}
		slices.Sort(got)
		want = slices.Sorted(slices.Values(want))
		if !slices.Equal(got, want) {
			t.Fatalf("%s: %s (%s) sees sites %v, should see %v", where, u.Email, u.Role, got, want)
		}
	}
	for _, p := range r.backups().Plans {
		for _, id := range p.SiteIDs {
			if !slices.Contains(ids, id) {
				t.Fatalf("%s: backup plan %s still lists deleted site %d", where, p.Name, id)
			}
		}
	}
	var running int
	if err := r.e.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE state IN ('queued', 'running')`).Scan(&running); err != nil || running != 0 {
		t.Fatalf("%s: %d jobs left running (%v)", where, running, err)
	}
	rows, err := r.e.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		var table string
		var rowid, parent, fk any
		_ = rows.Scan(&table, &rowid, &parent, &fk)
		t.Fatalf("%s: a row in %s points to a deleted %v", where, table, parent)
	}
}
