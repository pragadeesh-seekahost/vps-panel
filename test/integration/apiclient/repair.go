package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type configProblem struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
	Text    string `json:"text"`
}

type repairStatus struct {
	Sites []struct {
		ID       int64           `json:"id"`
		Domain   string          `json:"domain"`
		Problems []configProblem `json:"problems"`
	} `json:"sites"`
	Busy bool `json:"busy"`
	Last *job `json:"last"`
}

func siteCheck(c *client, id int64) map[string]string {
	var r struct {
		Problems []configProblem `json:"problems"`
	}
	code, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/check", id), nil, &r)
	expect(err == nil && code == 200, "check: %d %v", code, err)
	out := map[string]string{}
	for _, p := range r.Problems {
		out[p.Path] = p.Problem
	}
	return out
}

// repair damages a PHP site's configuration the way a hand edit or an old
// panel would, then checks the panel finds every difference and a repair
// puts it back with the site still serving; then repairs everything.
func repair(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	var st repairStatus
	code, err := c.do("GET", "/api/v1/repair", nil, &st)
	expect(err == nil && code == 200, "repair status: %d %v", code, err)
	expect(len(st.Sites) == 0, "sites differ from their settings before any damage: %+v", st.Sites)
	expect(len(siteCheck(c, s.ID)) == 0, "a fresh site has problems: %v", siteCheck(c, s.ID))

	vhost := "/etc/nginx/skpanel/sites/" + s.Slug + ".conf"
	pool := "/etc/php/" + s.PHP + "/fpm/pool.d/skp-" + s.Slug + ".conf"
	stray := ""
	for _, v := range []string{"8.1", "8.2", "8.3", "8.4"} {
		if v != s.PHP && fileExists("/etc/php/"+v+"/fpm") {
			stray = "/etc/php/" + v + "/fpm/pool.d/skp-" + s.Slug + ".conf"
			break
		}
	}
	f, err := os.OpenFile(vhost, os.O_APPEND|os.O_WRONLY, 0)
	expect(err == nil, "open vhost: %v", err)
	f.WriteString("# edited by hand\n")
	f.Close()
	expect(os.Remove(pool) == nil, "remove pool")
	if stray != "" {
		expect(os.WriteFile(stray, []byte("; left over\n"), 0o644) == nil, "write stray pool")
	}
	p := siteCheck(c, s.ID)
	expect(p[vhost] == "changed" && p[pool] == "missing", "damage not found: %v", p)
	if stray != "" {
		expect(p[stray] == "left_over", "left-over pool not found: %v", p)
	}
	code, err = c.do("GET", "/api/v1/repair", nil, &st)
	expect(err == nil && code == 200 && len(st.Sites) == 1 && st.Sites[0].ID == s.ID, "repair status after damage: %d %v %+v", code, err, st.Sites)

	j := appJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/repair", s.ID), nil)
	expect(strings.Contains(j.Log, "was changed outside the panel") && strings.Contains(j.Log, "Put back."), "repair log:\n%s", j.Log)
	expect(len(siteCheck(c, s.ID)) == 0, "problems after the repair: %v", siteCheck(c, s.ID))
	expect(!strings.Contains(readFile(vhost), "edited by hand") && fileExists(pool), "files not put back")
	if stray != "" {
		expect(!fileExists(stray), "left-over pool not removed")
	}

	j = appJob(c, "POST", "/api/v1/repair", nil)
	expect(strings.Contains(j.Log, "Fail2ban jails: ") && !strings.Contains(j.Log, "FAILED") && strings.Contains(j.Log, "match the panel's settings"), "repair everything:\n%s", j.Log)
	fmt.Println("ok: hand edits, missing and left-over files are found and repaired; repairing everything succeeds")
	return nil
}

// repairAfterUpdate waits for the repair the panel runs by itself after an
// update to version, and checks it succeeded.
func repairAfterUpdate(c *client, version string) error {
	deadline := time.Now().Add(10 * time.Minute)
	for {
		var st repairStatus
		code, err := c.do("GET", "/api/v1/repair", nil, &st)
		expect(err == nil && code == 200, "repair status: %d %v", code, err)
		if st.Last != nil && strings.HasSuffix(st.Last.Title, "after the update to "+version) && st.Last.State != "running" {
			expect(st.Last.State == "succeeded", "repair after the update to %s: %s %s\n%s", version, st.Last.State, st.Last.Error, st.Last.Log)
			expect(len(st.Sites) == 0, "sites differ after the repair: %+v", st.Sites)
			fmt.Printf("ok: after the update to %s every site was repaired by itself\n", version)
			return nil
		}
		expect(time.Now().Before(deadline), "no repair after the update to %s; last: %+v", version, st.Last)
		time.Sleep(3 * time.Second)
	}
}
