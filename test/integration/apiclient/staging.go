package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// staging makes a staging copy of the WordPress site (with its MariaDB and
// PostgreSQL databases), checks it is a separate, isolated site hidden from
// search engines, changes it, pushes it back to live after a safety backup,
// and removes it.

// fetchHTTP gets a page over plain HTTP (a new copy has no certificate yet).
func fetchHTTP(host, path string) (int, http.Header, string) {
	cl := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get("http://" + host + path)
	expect(err == nil, "GET http://%s%s: %v", host, path, err)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

// wpOptionsTable finds a WordPress database's options table (the prefix is
// random).
func wpOptionsTable(db string) string {
	t := mariadb("information_schema", fmt.Sprintf("SELECT table_name FROM tables WHERE table_schema = '%s' AND table_name LIKE '%%\\_options' LIMIT 1", db))
	expect(t != "", "no options table in %s", db)
	return t
}

func staging(c *client, domain string) error {
	live := findSite(c, domain)
	expect(live.ID != 0, "site %s not found", domain)
	stg := createStagingCopy(c, live)
	stagingIsolatedAndHidden(c, live, stg)
	pushStaging(c, live, stg)

	// Removing the copy removes its databases; live stays.
	runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", stg.ID), map[string]string{"confirm": stg.Domain})
	expect(mariadb("information_schema", fmt.Sprintf("SELECT count(*) FROM schemata WHERE schema_name = '%s_wp'", stg.Slug)) == "0", "the copy's database is still there")
	expect(psqlRoot("postgres", fmt.Sprintf(`SELECT count(*) FROM pg_database WHERE datname = '%s_pgapp'`, stg.Slug)) == "0", "the copy's PostgreSQL database is still there")
	code, body := fetchSite(domain, "/")
	expect(code == 200 && strings.Contains(body, "CI shop"), "the live site after removing the copy: %d", code)

	fmt.Println("ok: staging copy with its own user and databases (MariaDB and PostgreSQL), hidden from search engines, WordPress moved to its address; pushed back after a safety backup with the live wp-config.php and address kept; removed cleanly")
	return nil
}

// createStagingCopy makes the copy: its own site, user and databases.
func createStagingCopy(c *client, live site) site {
	domain, host := live.Domain, "staging."+live.Domain
	var started struct {
		Job  job  `json:"job"`
		Site site `json:"site"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/staging", live.ID), map[string]string{}, &started)
	expect(err == nil && code == 202 && started.Site.Domain == host, "create staging: %d %v %+v", code, err, started.Site)
	j := waitJob(c, started.Job.ID, 15*time.Minute)
	expect(strings.Contains(j.Log, "Addresses changed from https://"+domain+" to http://"+host), "the copy's addresses were not changed:\n%s", j.Log)
	stg := findSite(c, host)
	expect(stg.State == "active" && stg.Slug != live.Slug, "staging site: %+v", stg)
	code, _ = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/staging", live.ID), map[string]string{"domain": "test." + domain}, nil)
	expect(code == 422, "a second staging copy was allowed: %d", code)
	return stg
}

// stagingIsolatedAndHidden: the copy's user cannot reach live, the copy is
// hidden from search engines, and live cannot be deleted while it exists.
func stagingIsolatedAndHidden(c *client, live, stg site) {
	domain, host := live.Domain, stg.Domain
	liveUser, stgUser := "s_"+live.Slug, "s_"+stg.Slug
	cfg, err := os.ReadFile("/home/" + stgUser + "/public/wp-config.php")
	expect(err == nil, "read the copy's wp-config.php: %v", err)
	expect(strings.Contains(string(cfg), "'"+stg.Slug+"_wp'") && !strings.Contains(string(cfg), "'"+live.Slug+"_wp'"), "the copy's WordPress still uses the live database:\n%s", cfg)
	expect(owner("/home/"+stgUser+"/public/wp-config.php") == stgUser && owner("/home/"+stgUser+"/public/index.php") == stgUser, "the copy's files are not its own user's")
	expect(psqlRoot("postgres", fmt.Sprintf(`SELECT count(*) FROM pg_database WHERE datname = '%s_pgapp'`, stg.Slug)) == "1", "the PostgreSQL database was not copied")
	// The copy's user cannot read the live site's files.
	out, err := exec.Command("runuser", "-u", stgUser, "--", "cat", "/home/"+liveUser+"/public/wp-config.php").CombinedOutput()
	expect(err != nil, "the copy's user read the live site's wp-config.php: %s", out)

	code, hdr, body := fetchHTTP(host, "/")
	expect(code == 200 && strings.Contains(body, "CI shop") && !strings.Contains(body, "https://"+domain), "the copy does not serve its own pages: %d\n%.400s", code, body)
	expect(strings.Contains(hdr.Get("X-Robots-Tag"), "noindex"), "the copy is not hidden from search engines: %v", hdr)
	code, _, body = fetchHTTP(host, "/robots.txt")
	expect(code == 200 && strings.Contains(body, "Disallow: /"), "robots.txt of the copy: %d %q", code, body)
	stgDB := stg.Slug + "_wp"
	expect(mariadb(stgDB, "SELECT option_value FROM "+wpOptionsTable(stgDB)+" WHERE option_name = 'blog_public'") == "0", "the copy's WordPress lets search engines index it")

	// The live site cannot be deleted while it has a copy.
	code, err = c.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}, nil)
	expect(err == nil && code == 200, "confirm password: %d %v", code, err)
	code, _ = c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d", live.ID), map[string]string{"confirm": domain}, nil)
	expect(code == 422, "the live site was deleted while it had a staging copy: %d", code)
}

// pushStaging: changes on the copy do not reach live until pushed, after a
// safety backup; live keeps its wp-config.php and address.
func pushStaging(c *client, live, stg site) {
	domain, host := live.Domain, stg.Domain
	liveUser, stgUser := "s_"+live.Slug, "s_"+stg.Slug
	stgDB, liveDB := stg.Slug+"_wp", live.Slug+"_wp"
	mariadb(stgDB, "UPDATE "+wpOptionsTable(stgDB)+" SET option_value = 'CI shop staged' WHERE option_name = 'blogname'")
	writeAs(stg.Slug, "/home/"+stgUser+"/public/staged.txt", "staged")
	_, body := fetchSite(domain, "/")
	expect(!strings.Contains(body, "CI shop staged"), "a change on the copy reached the live site before the push")

	j := runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/staging/push", stg.ID), map[string]any{"files": true, "databases": true, "destination_id": localDestination(c)})
	expect(strings.Contains(j.Log, "Safety snapshot"), "no safety backup before the push:\n%s", j.Log)
	expect(strings.Index(j.Log, "Safety snapshot") < strings.Index(j.Log, "replaced by"), "the push started before the safety backup:\n%s", j.Log)

	code, body := fetchSite(domain, "/")
	expect(code == 200 && strings.Contains(body, "CI shop staged") && !strings.Contains(body, host), "the live site after the push: %d\n%.400s", code, body)
	code, body = fetchSite(domain, "/staged.txt")
	expect(code == 200 && body == "staged", "the pushed file: %d %q", code, body)
	expect(owner("/home/"+liveUser+"/public/staged.txt") == liveUser, "pushed files are not the live user's")
	cfg, _ := os.ReadFile("/home/" + liveUser + "/public/wp-config.php")
	expect(strings.Contains(string(cfg), "'"+liveDB+"'"), "the live site lost its own wp-config.php:\n%s", cfg)
	opts := wpOptionsTable(liveDB)
	expect(mariadb(liveDB, "SELECT option_value FROM "+opts+" WHERE option_name = 'home'") == "https://"+domain, "the live address was not put back")
	expect(mariadb(liveDB, "SELECT option_value FROM "+opts+" WHERE option_name = 'blog_public'") == "1", "the live site is still hidden from search engines")
}
