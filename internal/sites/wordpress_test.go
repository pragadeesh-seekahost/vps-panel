package sites

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

type wpAgent struct {
	*fakeAgent
	mu        sync.Mutex
	wp        []agentproto.WPRunParams
	failOn    string
	dbs       []string
	users     []string
	files     map[string]string
	installed bool
	themes    string
	plugins   string
}

func (a *wpAgent) Call(ctx context.Context, op string, params, result any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	set := func(v any) {
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, result)
	}
	switch op {
	case agentproto.OpWPRun:
		p := params.(agentproto.WPRunParams)
		a.wp = append(a.wp, p)
		cmd := strings.Join(p.Args[:min(2, len(p.Args))], " ")
		res := agentproto.WPRunResult{}
		switch {
		case cmd == a.failOn:
			res.ExitCode, res.Errors = 1, "Error: simulated failure"
		case cmd == "core is-installed" && !a.installed:
			res.ExitCode = 1
		case cmd == "core install":
			a.installed = true
		case cmd == "core download":
			a.files["wp_6721f3a9c4b2e.tar.gz"] = "archive"
		case cmd == "core version":
			res.Output = "6.8.3\n"
		case cmd == "user get":
			res.Output = "1\n"
		case cmd == "option get":
			res.Output = "http://a.com\n"
		case cmd == "theme list":
			res.Output = a.themes
		case cmd == "plugin list":
			res.Output = a.plugins
		case cmd == "theme update" && slices.ContainsFunc(p.Args, func(a string) bool { return a == "--all" || a == "twentytwentyfive" }):
			res.ExitCode, res.Errors = 1, "Warning: twentytwentyfive: version higher than expected.\nError: No themes updated."
		}
		set(res)
		return nil
	case agentproto.OpDBList:
		users := []agentproto.DBUser{}
		for _, u := range a.users {
			users = append(users, agentproto.DBUser{Name: u})
		}
		dbs := []agentproto.DBInfo{}
		for _, d := range a.dbs {
			dbs = append(dbs, agentproto.DBInfo{Name: d})
		}
		set(agentproto.DBListResult{Installed: true, Running: true, DBs: dbs, Users: users})
		return nil
	case agentproto.OpDBCreate:
		a.dbs = append(a.dbs, params.(agentproto.DBNameParams).Name)
		return nil
	case agentproto.OpDBDrop:
		a.dbs = nil
		return nil
	case agentproto.OpDBUserApply:
		a.users = append(a.users, params.(agentproto.DBUserApplyParams).Name)
		return nil
	case agentproto.OpDBUserDrop:
		a.users = nil
		return nil
	case agentproto.OpFS:
		p := params.(agentproto.FSRequest)
		rel := func(path string) string { return strings.TrimPrefix(strings.TrimPrefix(path, "public"), "/") }
		switch p.Op {
		case "stat":
			if _, ok := a.files[rel(p.Path)]; !ok {
				return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "not found"}
			}
			set(agentproto.FSResponse{OK: true, Entry: &agentproto.FSEntry{Name: path.Base(p.Path)}})
		case "list":
			dir := rel(p.Path)
			seen := map[string]bool{}
			entries := []agentproto.FSEntry{}
			for name := range a.files {
				rest, ok := strings.CutPrefix(name, dir)
				if dir != "" && (!ok || !strings.HasPrefix(rest, "/")) {
					continue
				}
				rest = strings.TrimPrefix(rest, "/")
				child, _, nested := strings.Cut(rest, "/")
				if !seen[child] {
					seen[child] = true
					typ := "file"
					if nested {
						typ = "dir"
					}
					entries = append(entries, agentproto.FSEntry{Name: child, Type: typ})
				}
			}
			set(agentproto.FSResponse{OK: true, Entries: entries})
		case "delete":
			for _, path := range p.Paths {
				r := rel(path)
				for name := range a.files {
					if name == r || strings.HasPrefix(name, r+"/") {
						delete(a.files, name)
					}
				}
			}
		case "extract":
			to := rel(p.To)
			for _, f := range []string{"index.php", "wp-login.php", "wp-includes/version.php"} {
				a.files[to+"/wordpress/"+f] = "x"
			}
			set(agentproto.FSResponse{OK: true, Count: 3})
		case "rename":
			from, to := rel(p.Path), rel(p.To)
			for name, v := range a.files {
				if name == from || strings.HasPrefix(name, from+"/") {
					delete(a.files, name)
					a.files[to+strings.TrimPrefix(name, from)] = v
				}
			}
		}
		return nil
	}
	a.mu.Unlock()
	defer a.mu.Lock()
	return a.fakeAgent.Call(ctx, op, params, result)
}

func (a *wpAgent) Upload(_ context.Context, _ string, params any, r io.Reader, _ any) error {
	b, _ := io.ReadAll(r)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.files[strings.TrimPrefix(params.(agentproto.FSRequest).Path, "public/")] = string(b)
	return nil
}

func (a *wpAgent) Download(context.Context, string, any, io.Writer, any) error { return nil }

func newWPService(t *testing.T) (*Service, *wpAgent, *jobs.Runner, Site) {
	t.Helper()
	svc, base, r := newService(t)
	ag := &wpAgent{fakeAgent: base, files: map[string]string{"index.html": "welcome"}}
	svc.agent = ag
	site, _, err := svc.Create(context.Background(), CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	site, _ = svc.Get(context.Background(), site.ID)
	return svc, ag, r, site
}

func TestInstallWordPress(t *testing.T) {
	svc, ag, r, site := newWPService(t)
	ctx := context.Background()
	req := WPInstallRequest{Title: "My shop", AdminUser: "owner", AdminEmail: "me@a.com"}
	for name, bad := range map[string]WPInstallRequest{
		"admin":     {Title: "x", AdminUser: "admin", AdminEmail: "me@a.com"},
		"no title":  {AdminUser: "owner", AdminEmail: "me@a.com"},
		"bad email": {Title: "x", AdminUser: "owner", AdminEmail: "nope"},
		"bad user":  {Title: "x", AdminUser: "o w", AdminEmail: "me@a.com"},
	} {
		if _, _, err := svc.InstallWordPress(ctx, site, bad, 1); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	job, pw, err := svc.InstallWordPress(ctx, site, req, 1)
	if err != nil || len(pw) < 20 {
		t.Fatalf("install: %v %q", err, pw)
	}
	r.Wait()
	got, _ := svc.jobs.Get(ctx, job.ID)
	if got.State != jobs.StateSucceeded {
		t.Fatalf("job %s: %s\n%s", got.State, got.Error, got.Log)
	}
	var install, config *agentproto.WPRunParams
	for i, c := range ag.wp {
		for _, a := range c.Args {
			if strings.Contains(a, pw) {
				t.Fatalf("admin password in arguments: %v", c.Args)
			}
		}
		switch strings.Join(c.Args[:2], " ") {
		case "core install":
			install = &ag.wp[i]
		case "config create":
			config = &ag.wp[i]
		}
	}
	if install == nil || install.Stdin != pw+"\n" || !strings.Contains(strings.Join(install.Args, " "), "--url=http://a.com") {
		t.Fatalf("core install %+v", install)
	}
	if config == nil || config.Stdin == "" || strings.Contains(strings.Join(config.Args, " "), config.Stdin[:10]) {
		t.Fatalf("config create %+v", config)
	}
	if _, ok := ag.files["wp-content/mu-plugins/skpanel-login.php"]; !ok {
		t.Error("sign-in plugin not written")
	}
	if _, ok := ag.files["index.html"]; ok {
		t.Error("welcome page left in place")
	}
	if _, ok := ag.files["wp-includes/version.php"]; !ok {
		t.Errorf("WordPress not unpacked into public/: %v", ag.files)
	}
	for name := range ag.files {
		if strings.HasPrefix(name, ".wordpress-unpack") || strings.HasSuffix(name, ".tar.gz") {
			t.Errorf("leftover %s", name)
		}
	}
	app, _ := svc.app(ctx, site.ID)
	if app == nil || app.AdminUser != "owner" || app.DBName != "acom_wp" || app.CronJobID == 0 {
		t.Fatalf("app %+v", app)
	}
	cron, _ := svc.CronJobs(ctx, site)
	if len(cron) != 1 || cron[0].Command != "php wp-cron.php" {
		t.Fatalf("cron %+v", cron)
	}
	if _, _, err := svc.InstallWordPress(ctx, site, req, 1); err == nil {
		t.Error("installed twice")
	}
	if err := svc.DBs("").Drop(ctx, site, app.DBName); err == nil || !strings.Contains(err.Error(), "remove WordPress") {
		t.Errorf("dropped WordPress's database: %v", err)
	}
	if err := svc.DBs("").DropUser(ctx, site, app.DBUser); err == nil {
		t.Error("dropped WordPress's database user")
	}
	if _, err := svc.DBs("").ApplyUser(ctx, site, app.DBUser, "", true, []string{app.DBName}); err == nil {
		t.Error("changed WordPress's database user")
	}
	url, err := svc.LoginLink(ctx, site)
	if err != nil || !strings.HasPrefix(url, "http://a.com/?skpanel_login=") {
		t.Fatalf("login link %q %v", url, err)
	}
	token := url[strings.Index(url, "=")+1:]
	last := ag.wp[len(ag.wp)-2]
	if strings.Join(last.Args[:2], " ") != "option update" || strings.Contains(strings.Join(last.Args, " "), token) {
		t.Fatalf("token stored in clear: %+v", last.Args)
	}
}

func TestInstallWordPressFailureCleansUp(t *testing.T) {
	svc, ag, r, site := newWPService(t)
	ctx := context.Background()
	ag.failOn = "core install"
	job, _, err := svc.InstallWordPress(ctx, site, WPInstallRequest{Title: "T", AdminUser: "owner", AdminEmail: "me@a.com"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	got, _ := svc.jobs.Get(ctx, job.ID)
	if got.State != jobs.StateFailed || !strings.Contains(got.Error, "simulated failure") {
		t.Fatalf("job %s: %s", got.State, got.Error)
	}
	if len(ag.dbs) != 0 || len(ag.users) != 0 {
		t.Errorf("database left behind: %v %v", ag.dbs, ag.users)
	}
	if app, _ := svc.app(ctx, site.ID); app != nil {
		t.Error("app recorded after a failed install")
	}
	ag.files["custom.php"] = "x"
	ag.failOn = ""
	if _, _, err := svc.InstallWordPress(ctx, site, WPInstallRequest{Title: "T", AdminUser: "owner", AdminEmail: "me@a.com"}, 1); err == nil {
		t.Error("installed over existing files without replace")
	}
}

func TestUpdateWordPressValidation(t *testing.T) {
	svc, _, r, site := newWPService(t)
	if _, err := svc.UpdateWordPress(context.Background(), site, WPUpdateRequest{}, 1); err == nil {
		t.Error("empty update accepted")
	}
	if _, err := svc.UpdateWordPress(context.Background(), site, WPUpdateRequest{Plugins: []string{"--require=x"}}, 1); err == nil {
		t.Error("flag as plugin name accepted")
	}
	if _, err := svc.UpdateWordPress(context.Background(), site, WPUpdateRequest{Core: true, Plugins: []string{"*"}}, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
}

// WordPress.org sometimes offers an older version than the one installed; WP-CLI then refuses the whole batch.
func TestUpdateWordPressUpdatesOnlyWhatIsOffered(t *testing.T) {
	svc, ag, r, site := newWPService(t)
	ctx := context.Background()
	update := func(themes ...string) (jobs.Job, []string) {
		ag.wp = nil
		job, err := svc.UpdateWordPress(ctx, site, WPUpdateRequest{Themes: themes}, 1)
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		job, _ = svc.jobs.Get(ctx, job.ID)
		var updates []string
		for _, c := range ag.wp {
			if c.Args[1] == "update" {
				updates = append(updates, strings.Join(c.Args, " "))
			}
		}
		return job, updates
	}
	ag.themes = `[{"name":"twentytwentyfive","update":"version higher than expected"},{"name":"astra","update":"available"},{"name":"neve","update":"none"}]`
	for _, themes := range [][]string{{"*"}, {"astra", "twentytwentyfive", "neve"}} {
		job, updates := update(themes...)
		if job.State != jobs.StateSucceeded || len(updates) != 1 || updates[0] != "theme update astra" {
			t.Fatalf("%v: %s %s, ran %q", themes, job.State, job.Error, updates)
		}
	}
	ag.themes = `[{"name":"twentytwentyfive","update":"version higher than expected"}]`
	if job, updates := update("*"); job.State != jobs.StateSucceeded || len(updates) != 0 || !strings.Contains(job.Log, "up to date") {
		t.Fatalf("nothing to update: %s %s, ran %q\n%s", job.State, job.Error, updates, job.Log)
	}
}

// WP-CLI lists must-use plugins, like the panel's own sign-in helper, with "update": false.
func TestMustUsePluginsDoNotBreakWordPress(t *testing.T) {
	svc, ag, r, site := newWPService(t)
	ctx := context.Background()
	ag.installed, ag.themes, ag.files["wp-config.php"] = true, "[]", "<?php"
	ag.plugins = `[{"name":"skpanel-login","status":"must-use","update":false},{"name":"akismet","status":"active","update":"available"}]`
	st, err := svc.WordPress(ctx, site)
	if err != nil || len(st.Plugins) != 2 || st.Plugins[0].Update != "none" || st.Plugins[1].Update != "available" || st.ListError != "" {
		t.Fatalf("status: %+v %v", st, err)
	}
	ag.wp = nil
	job, err := svc.UpdateWordPress(ctx, site, WPUpdateRequest{Plugins: []string{"*"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	job, _ = svc.jobs.Get(ctx, job.ID)
	var updates []string
	for _, c := range ag.wp {
		if c.Args[1] == "update" {
			updates = append(updates, strings.Join(c.Args, " "))
		}
	}
	if job.State != jobs.StateSucceeded || !slices.Equal(updates, []string{"plugin update akismet"}) {
		t.Fatalf("update: %s %s, ran %q", job.State, job.Error, updates)
	}
}

func TestWPHomeIsAWebAddress(t *testing.T) {
	for option, want := range map[string]string{
		"https://shop.example.com/\n":       "https://shop.example.com",
		"http://a.com/blog":                 "http://a.com/blog",
		"javascript:alert(document.cookie)": "",
		"JavaScript://a.com/%0Aalert(1)":    "",
		"httpx://a.com":                     "",
		"http:/a.com":                       "",
		"//a.com":                           "",
		"":                                  "",
	} {
		if got := wpHome(option); got != want {
			t.Errorf("wpHome(%q) = %q, want %q", option, got, want)
		}
	}
}

func TestParseChecksums(t *testing.T) {
	extraOnly := parseChecksums(agentproto.WPRunResult{ExitCode: 1, Errors: "Warning: File should not exist: wp-includes/php-ai-client/src/A.php\nWarning: File should not exist: wp-includes/php-ai-client/src/B.php\nError: WordPress installation doesn't verify against checksums."})
	if !extraOnly.OK || len(extraOnly.Extra) != 2 {
		t.Fatalf("extra files only: %+v", extraOnly)
	}
	tampered := parseChecksums(agentproto.WPRunResult{ExitCode: 1, Errors: "Warning: File doesn't verify against checksum: wp-login.php\nWarning: File doesn't exist: wp-includes/version.php\nError: WordPress installation doesn't verify against checksums."})
	if tampered.OK || len(tampered.Changed) != 1 || len(tampered.Missing) != 1 {
		t.Fatalf("tampered: %+v", tampered)
	}
	broken := parseChecksums(agentproto.WPRunResult{ExitCode: 1, Errors: "Error: Couldn't get checksums from WordPress.org."})
	if broken.OK || broken.Detail == "" {
		t.Fatalf("no checksums: %+v", broken)
	}
	clean := parseChecksums(agentproto.WPRunResult{Output: "Success: WordPress installation verifies against checksums."})
	if !clean.OK || clean.summary() != "Every WordPress file matches the official checksums" {
		t.Fatalf("clean: %+v", clean)
	}
}

func TestParsePluginCheck(t *testing.T) {
	type row struct {
		Plugin  string `json:"plugin_name"`
		Message string `json:"message"`
	}
	cases := []struct {
		out  string
		rows int
		ok   bool
	}{
		{"", 0, true},
		{"Success: Verified 2 of 2 plugins.\n", 0, true},
		{"[{\"plugin_name\":\"akismet\",\"file\":\"a.php\",\"message\":\"Checksum does not match\"}]\nWarning: Could not retrieve the checksums for version 1.0 of plugin custom, skipping.\n", 1, true},
		{"PHP Fatal error: something broke\n", 0, false},
		{"[{\"plugin_name\":", 0, false},
	}
	for _, c := range cases {
		var rows []row
		err := parsePluginCheck(c.out, &rows)
		if (err == nil) != c.ok || len(rows) != c.rows {
			t.Errorf("%q: %d rows, %v", c.out, len(rows), err)
		}
	}
}

// Removing WordPress empties the public folder, so it is refused on a site without WordPress.
func TestRemoveWordPressOnlyWhereItIs(t *testing.T) {
	svc, ag, r, site := newWPService(t)
	ctx := context.Background()
	var inv fault.Invalid
	if _, err := svc.UninstallWordPress(ctx, site, site.Domain, 1); !errors.As(err, &inv) {
		t.Fatalf("removing WordPress from a site without it: %v", err)
	}
	r.Wait()
	if ag.files["index.html"] != "welcome" {
		t.Fatalf("the site's own files were touched: %v", ag.files)
	}

	ag.files["wp-config.php"], ag.installed = "<?php", true
	job, err := svc.UninstallWordPress(ctx, site, site.Domain, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if j, _ := svc.jobs.Get(ctx, job.ID); j.State != jobs.StateSucceeded || len(ag.files) != 0 {
		t.Fatalf("removing WordPress installed by hand: %s %s, left %v", j.State, j.Error, ag.files)
	}
}
