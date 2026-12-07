package main

import "fmt"

// upgradeCheck runs after the panel was upgraded over an earlier release:
// the website made before is intact, and the new site types work.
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
