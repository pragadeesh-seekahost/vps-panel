package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

// postgres installs PostgreSQL through the panel and checks a site's
// databases end to end: local-only, a database and user the site's code
// uses over TCP, no way in for another site, export and import, backup and
// restore, and deleting a site removes its databases and users.

// psqlAs runs SQL as a database user over TCP, as a website would.
func psqlAs(user, password, db, sql string) (string, error) {
	cmd := exec.Command("psql", "-X", "-q", "-A", "-t", "-h", "127.0.0.1", "-U", user, "-d", db, "-c", sql)
	cmd.Env = append(os.Environ(), "PGPASSWORD="+password, "PGCONNECT_TIMEOUT=5")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// psqlRoot runs SQL as the postgres superuser. It starts in / (psql warns
// when the postgres user cannot enter the current folder) and returns only
// the answer, not warnings.
func psqlRoot(db, sql string) string {
	cmd := exec.Command("runuser", "-u", "postgres", "--", "psql", "-X", "-q", "-A", "-t", "-d", db, "-c", sql)
	cmd.Dir = "/"
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	expect(err == nil, "psql as postgres: %v %s%s", err, out, stderr.String())
	return strings.TrimSpace(string(out))
}

type pgCreated struct {
	Name, User, Password string
}

func pgCreate(c *client, siteID int64, name string) pgCreated {
	var r pgCreated
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/databases?engine=postgres", siteID), map[string]string{"name": name, "user": name}, &r)
	expect(err == nil && code == 201 && r.Password != "", "create PostgreSQL database %s: %d %v", name, code, err)
	return r
}

func postgres(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	pgInstall(c)
	app := pgSiteDatabase(c, s)
	o, odb := pgOtherSiteKeptOut(c, domain, app)
	cp := pgExportImport(c, s, app)
	pgBackupRestore(c, s, app)

	runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", o.ID), map[string]string{"confirm": o.Domain})
	expect(psqlRoot("postgres", fmt.Sprintf(`SELECT count(*) FROM pg_database WHERE datname = '%s'`, odb.Name)) == "0", "the deleted site's database is still there")
	expect(psqlRoot("postgres", fmt.Sprintf(`SELECT count(*) FROM pg_roles WHERE rolname LIKE '%s%%'`, odb.Name)) == "0", "the deleted site's roles are still there")

	// ---- Dropping a database (password confirmed above).
	code, err := c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d/databases", s.ID)+"/"+cp.Name+"?engine=postgres", map[string]string{"confirm": cp.Name}, nil)
	expect(err == nil && code == 204, "drop %s: %d %v", cp.Name, code, err)
	expect(psqlRoot("postgres", fmt.Sprintf(`SELECT count(*) FROM pg_roles WHERE rolname = '%s@owner'`, cp.Name)) == "0", "the dropped database's owner role is still there")

	fmt.Println("ok: PostgreSQL installed through the panel, local only, restarts by itself; a site's database and users work over TCP and share tables; other sites cannot get in; export, import, backup and restore work; deleting a site removes its databases and users")
	return nil
}

// pgInstall installs PostgreSQL through the panel, like the other components.
func pgInstall(c *client) {
	j := runJob(c, "POST", "/api/v1/stack/install", map[string]any{"nginx": false, "mariadb": false, "postgres": true, "php": []string{}})
	expect(strings.Contains(j.Log, "listens on this server only"), "install log:\n%s", j.Log)
	var st struct {
		Stack struct {
			Postgres struct {
				Installed bool   `json:"installed"`
				Version   string `json:"version"`
			} `json:"postgres"`
		} `json:"stack"`
	}
	code, err := c.do("GET", "/api/v1/stack", nil, &st)
	expect(err == nil && code == 200 && st.Stack.Postgres.Installed && st.Stack.Postgres.Version != "", "stack: %d %v %+v", code, err, st)
	unit := "postgresql@" + st.Stack.Postgres.Version + "-main"
	expect(systemctlOut("is-active", unit) == "active", "%s is not running", unit)
	expect(fileExists("/etc/systemd/system/"+unit+".service.d/skpanel-restart.conf"), "%s does not restart by itself", unit)
	out, _ := exec.Command("ss", "-Hltn", "sport = :5432").Output()
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		expect(l == "" || strings.Contains(l, "127.0.0.1:5432") || strings.Contains(l, "[::1]:5432"), "PostgreSQL listens beyond this server: %s", l)
	}
	var svc struct {
		Services []struct {
			Unit string `json:"unit"`
		} `json:"services"`
	}
	c.do("GET", "/api/v1/services", nil, &svc)
	listed := false
	for _, x := range svc.Services {
		listed = listed || x.Unit == unit
	}
	expect(listed, "%s missing from the services list", unit)
}

// pgSiteDatabase creates a database and user the site's code uses over TCP.
func pgSiteDatabase(c *client, s site) pgCreated {
	app := pgCreate(c, s.ID, "pgapp")
	got, err := psqlAs(app.User, app.Password, app.Name, "CREATE TABLE notes (id int, body text); INSERT INTO notes VALUES (1, 'kept'); SELECT current_user;")
	expect(err == nil && got == app.Name+"@owner", "the site's user cannot use its database: %v %q", err, got)
	var list struct {
		DBs []struct {
			Name   string `json:"name"`
			Tables int    `json:"tables"`
		} `json:"dbs"`
		Users []struct {
			Name string   `json:"name"`
			DBs  []string `json:"dbs"`
		} `json:"users"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/databases?engine=postgres", s.ID), nil, &list)
	expect(err == nil && code == 200 && len(list.DBs) == 1 && list.DBs[0].Tables == 1 && len(list.Users) == 1, "list: %d %v %+v", code, err, list)
	// A second user given the database shares the tables.
	var u2 struct{ Name, Password string }
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/database-users?engine=postgres", s.ID), map[string]any{"name": "pgreader", "dbs": []string{app.Name}}, &u2)
	expect(err == nil && code == 200 && u2.Password != "", "second user: %d %v", code, err)
	got, err = psqlAs(u2.Name, u2.Password, app.Name, "SELECT body FROM notes;")
	expect(err == nil && got == "kept", "a second user does not see the tables: %v %q", err, got)
	return app
}

// pgOtherSiteKeptOut: another site cannot get in, nor into the shared database.
func pgOtherSiteKeptOut(c *client, domain string, app pgCreated) (site, pgCreated) {
	other := "pg-other." + domain
	expect(siteCreate(c, other, "") == nil, "create %s", other)
	o := findSite(c, other)
	odb := pgCreate(c, o.ID, "pgdata")
	got, err := psqlAs(odb.User, odb.Password, app.Name, "SELECT 1;")
	expect(err != nil && strings.Contains(got, "permission denied"), "another site's user reached the database: %v %q", err, got)
	got, err = psqlAs(odb.User, odb.Password, "postgres", "SELECT 1;")
	expect(err != nil && strings.Contains(got, "permission denied"), "a site's user reached the shared postgres database: %v %q", err, got)
	code, _, _ := c.send("POST", fmt.Sprintf("/api/v1/sites/%d/database-users?engine=postgres", o.ID), map[string]any{"name": "sneak", "dbs": []string{app.Name}}, nil)
	expect(code >= 400, "another site was given this site's database: %d", code)
	return o, odb
}

// pgExportImport exports the site's database and imports it into a new one.
func pgExportImport(c *client, s site, app pgCreated) pgCreated {
	base := fmt.Sprintf("/api/v1/sites/%d/databases", s.ID)
	code, dump, err := c.raw("GET", base+"/"+app.Name+"/export?engine=postgres", nil, "")
	expect(err == nil && code == http.StatusOK && len(dump) > 0, "export: %d %v", code, err)
	cp := pgCreate(c, s.ID, "pgcopy")
	code, body, err := c.raw("POST", base+"/"+cp.Name+"/import?engine=postgres", strings.NewReader(string(dump)), "application/octet-stream")
	expect(err == nil && code == 200, "import: %d %v %s", code, err, body)
	got, err := psqlAs(cp.User, cp.Password, cp.Name, "SELECT body FROM notes;")
	expect(err == nil && got == "kept", "imported data: %v %q", err, got)
	code, body, _ = c.raw("POST", base+"/"+cp.Name+"/import?engine=postgres", strings.NewReader("CREATE TABLE broken(;"), "application/octet-stream")
	expect(code >= 400 && strings.Contains(string(body), "The import stopped there"), "a broken import: %d %s", code, body)
	left := psqlRoot("postgres", `SELECT string_agg(rolname, ', ') FROM pg_roles WHERE rolname LIKE 'skpimp\_%'`)
	expect(left == "", "an import's temporary role was left behind: %s", left)
	return cp
}

// pgBackupRestore backs the database up with the site and restores it.
func pgBackupRestore(c *client, s site, app pgCreated) {
	dest := localDestination(c)
	runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/backups", s.ID), map[string]any{"destination_id": dest})
	var snaps struct {
		Snapshots []struct {
			ID string `json:"id"`
		} `json:"snapshots"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/backups?destination=%d", s.ID, dest), nil, &snaps)
	expect(err == nil && code == 200 && len(snaps.Snapshots) > 0, "snapshots: %d %v", code, err)
	snap := snaps.Snapshots[0].ID
	var browse struct {
		Databases []string `json:"databases"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/backups/browse?destination=%d&snapshot=%s&path=", s.ID, dest, snap), nil, &browse)
	expect(err == nil && code == 200 && strings.Contains(strings.Join(browse.Databases, " "), "pg:"+app.Name), "the snapshot lacks the PostgreSQL dump: %d %v %v", code, err, browse.Databases)
	_, err = psqlAs(app.User, app.Password, app.Name, "DELETE FROM notes;")
	expect(err == nil, "delete rows: %v", err)
	code, err = c.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}, nil)
	expect(err == nil && code == 200, "confirm password: %d %v", code, err)
	runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", s.ID), map[string]any{
		"destination_id": dest, "snapshot": snap, "files": false, "dbs": []string{"pg:" + app.Name}})
	got, err := psqlAs(app.User, app.Password, app.Name, "SELECT body FROM notes;")
	expect(err == nil && got == "kept", "after the restore (the user must still get in): %v %q", err, got)
}
