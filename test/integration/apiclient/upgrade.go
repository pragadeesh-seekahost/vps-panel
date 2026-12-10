package main

import "fmt"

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

	const host = "up-node.ci-test.example"
	node := createApp(c, host, "node")
	code, body := appGet(host, "Your Node.js app is running")
	expect(code == 200, "a new Node.js site after the upgrade: %d %q", code, body)
	runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", node.ID), map[string]string{"confirm": host})
	expect(systemctlOut("is-active", "skp-app-"+node.Slug+".service") != "active", "app left running")
	fmt.Printf("ok: %s, its database and cron jobs survived the upgrade; Node.js sites can be added\n", domain)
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
