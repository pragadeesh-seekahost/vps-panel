package main

import (
	"fmt"
	"strings"
)

const legacyPyHost = "up-py.ci-test.example"

// A Python app made by a release before Python versions could be chosen.
func legacyApp(c *client) error {
	py := createApp(c, legacyPyHost, "python")
	code, body := appGet(legacyPyHost, "Your Python app is running")
	expect(code == 200, "a Python app before the upgrade: %d %q", code, body)
	writeAs(py.Slug, appDir(py)+"/.venv/ci-kept", "packages live here")
	fmt.Println("ok: a Python app on the server's Python 3")
	return nil
}

// The app keeps the server's Python after the upgrade, can change its other settings without
// choosing a version, and moves to a chosen Python when asked.
func legacyAppKept(c *client) {
	py := findSite(c, legacyPyHost)
	code, body := appGet(legacyPyHost, "Your Python app is running")
	expect(code == 200, "the Python app after the upgrade: %d %q", code, body)
	var r struct {
		App struct {
			Version string `json:"version"`
		} `json:"app"`
		Python []string `json:"python_versions"`
	}
	path := fmt.Sprintf("/api/v1/sites/%d/app", py.ID)
	code, err := c.do("GET", path, nil, &r)
	expect(err == nil && code == 200 && r.App.Version == "" && len(r.Python) > 0, "app settings after the upgrade: %d %v %+v", code, err, r)
	expect(fileExists(appDir(py)+"/.venv/ci-kept"), "the upgrade made the app's virtual environment again, losing its packages")
	terminal := fmt.Sprintf("/api/v1/sites/%d/terminal", py.ID)
	termRun(c, terminal, "readlink -f app/.venv/bin/python", "/usr/bin/python3")
	updateApp(c, py.ID, pySettings("", "python app.py"))
	j := runJob(c, "PUT", path, pySettings("3.13", "python app.py"))
	expect(strings.Contains(j.Log, "Python 3.13."), "moving to Python 3.13:\n%s", j.Log)
	code, body = appGet(legacyPyHost, "Your Python app is running")
	expect(code == 200, "the Python app on 3.13: %d %q", code, body)
	termRun(c, terminal, "python --version", "Python 3.13.")
	expect(!fileExists(appDir(py)+"/.venv/ci-kept"), "the virtual environment of the server's Python was kept for 3.13")
	code, _ = c.do("PUT", path, pySettings("", "python app.py"), nil)
	expect(code == 422, "moving back to the server's Python: %d", code)
	runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", py.ID), map[string]string{"confirm": legacyPyHost})
}

func upgradeCheck(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0 && s.State == "active", "%s after the upgrade: %+v", domain, s)
	var dbs struct {
		DBs []struct{ Name string }
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/databases", s.ID), nil, &dbs)
	expect(err == nil && code == 200 && len(dbs.DBs) == 1, "databases after the upgrade: %d %v %+v", code, err, dbs)
	cron, err := listCron(c, s.ID)
	expect(err == nil && cron != "", "cron jobs after the upgrade: %q %v", cron, err)

	legacyAppKept(c)

	const host = "up-node.ci-test.example"
	node := createApp(c, host, "node")
	code, body := appGet(host, "Your Node.js app is running")
	expect(code == 200, "a new Node.js site after the upgrade: %d %q", code, body)
	runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", node.ID), map[string]string{"confirm": host})
	expect(systemctlOut("is-active", "skp-app-"+node.Slug+".service") != "active", "app left running")
	fmt.Printf("ok: %s, its database and cron jobs survived the upgrade; a Python app kept its Python and moved to 3.13; Node.js sites can be added\n", domain)
	return nil
}

// A plan for one site, made before the upgrade: the release before must still read it after a rollback.
func keepPlan(c *client, domain string) error {
	s := findSite(c, domain)
	var created struct {
		Destination struct {
			ID int64 `json:"id"`
		} `json:"destination"`
	}
	code, err := c.do("POST", "/api/v1/backups/destinations", map[string]any{"name": "Upgrade", "kind": "local", "path": "/var/backups/skpanel-upgrade"}, &created)
	expect(err == nil && code == 201, "destination: %d %v", code, err)
	code, err = c.do("POST", "/api/v1/backups/plans", map[string]any{
		"name": "Keep", "destination_id": created.Destination.ID, "all_sites": false, "site_ids": []int64{s.ID}, "include_system": false,
		"frequency": "daily", "weekday": 0, "hour": 3, "keep_daily": 7, "keep_weekly": 0, "keep_monthly": 0, "enabled": false,
	}, nil)
	expect(err == nil && code == 201, "plan: %d %v", code, err)
	fmt.Printf("ok: backup plan for %s\n", domain)
	return nil
}

func planKept(c *client, domain string) error {
	s := findSite(c, domain)
	var res struct {
		Plans []struct {
			Name    string  `json:"name"`
			SiteIDs []int64 `json:"site_ids"`
		} `json:"plans"`
	}
	code, err := c.do("GET", "/api/v1/backups", nil, &res)
	expect(err == nil && code == 200, "backups page: %d %v", code, err)
	for _, p := range res.Plans {
		if p.Name == "Keep" {
			expect(len(p.SiteIDs) == 1 && p.SiteIDs[0] == s.ID, "plan Keep backs up %v, want [%d]", p.SiteIDs, s.ID)
			fmt.Printf("ok: backup plan still backs up %s\n", domain)
			return nil
		}
	}
	expect(false, "plan Keep is gone: %+v", res.Plans)
	return nil
}
