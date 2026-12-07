package main

import (
	"fmt"
	"strings"
	"time"
)

type job struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	State string   `json:"state"`
	Steps []string `json:"steps"`
	Log   string   `json:"log"`
	Error string   `json:"error"`
}

type site struct {
	ID         int64    `json:"id"`
	Domain     string   `json:"domain"`
	Slug       string   `json:"slug"`
	State      string   `json:"state"`
	SSLState   string   `json:"ssl_state"`
	SSLHosts   []string `json:"ssl_hosts"`
	ForceHTTPS bool     `json:"force_https"`
	Aliases    []string `json:"aliases"`
	PHP        string   `json:"php"`
	WWW        string   `json:"www"`
}

// waitJob polls a job until it finishes and fails the test unless it succeeded.
func waitJob(c *client, id string, timeout time.Duration) job {
	deadline := time.Now().Add(timeout)
	var r struct {
		Job job `json:"job"`
	}
	for {
		code, err := c.do("GET", "/api/v1/jobs/"+id, nil, &r)
		expect(err == nil && code == 200, "job %s: %d %v", id, code, err)
		if r.Job.State != "running" {
			break
		}
		expect(time.Now().Before(deadline), "job %q still running after %s:\n%s", r.Job.Title, timeout, r.Job.Log)
		time.Sleep(2 * time.Second)
	}
	expect(r.Job.State == "succeeded", "job %q %s: %s\n%s", r.Job.Title, r.Job.State, r.Job.Error, r.Job.Log)
	return r.Job
}

// runJob starts a job with one request and waits for it to succeed.
func runJob(c *client, method, path string, body any) job {
	var r struct {
		Job job `json:"job"`
	}
	code, err := c.do(method, path, body, &r)
	expect(err == nil && code == 202, "%s %s: %d %v", method, path, code, err)
	return waitJob(c, r.Job.ID, 20*time.Minute)
}

func findSite(c *client, domain string) site {
	var list struct {
		Sites []site `json:"sites"`
	}
	code, err := c.do("GET", "/api/v1/sites", nil, &list)
	expect(err == nil && code == 200, "sites: %d %v", code, err)
	for _, s := range list.Sites {
		if s.Domain == domain {
			return s
		}
	}
	return site{}
}

type stackStatus struct {
	Stack struct {
		Codename string `json:"codename"`
		Nginx    struct {
			Installed bool `json:"installed"`
		} `json:"nginx"`
		MariaDB struct {
			Installed bool `json:"installed"`
		} `json:"mariadb"`
		PHP []struct {
			Version   string `json:"version"`
			Installed bool   `json:"installed"`
			Native    bool   `json:"native"`
		} `json:"php"`
		Configured bool `json:"configured"`
	} `json:"stack"`
}

func nativePHP(st stackStatus) string {
	for _, p := range st.Stack.PHP {
		if p.Native {
			return p.Version
		}
	}
	return "8.3"
}

// stackInstall installs Nginx, Ubuntu's own PHP and MariaDB through the panel.
func stackInstall(c *client) error {
	var st stackStatus
	code, err := c.do("GET", "/api/v1/stack", nil, &st)
	expect(err == nil && code == 200, "stack status: %d %v", code, err)
	php := nativePHP(st)
	var r struct{ Job job }
	code, err = c.do("POST", "/api/v1/stack/install", map[string]any{"nginx": true, "mariadb": true, "php": []string{php}}, &r)
	expect(err == nil && code == 202, "stack install: %d %v", code, err)
	j := waitJob(c, r.Job.ID, 25*time.Minute)
	code, err = c.do("GET", "/api/v1/stack", nil, &st)
	expect(err == nil && code == 200 && st.Stack.Nginx.Installed && st.Stack.MariaDB.Installed && st.Stack.Configured, "stack after install: %+v", st)
	ok := false
	for _, p := range st.Stack.PHP {
		ok = ok || (p.Version == php && p.Installed)
	}
	expect(ok, "PHP %s not installed: %+v", php, st.Stack.PHP)
	fmt.Printf("ok: installed Nginx, PHP %s and MariaDB on %s (%d steps)\n", php, st.Stack.Codename, len(j.Steps))
	return nil
}

func siteCreate(c *client, domain, aliases string) error {
	var st stackStatus
	c.do("GET", "/api/v1/stack", nil, &st)
	php := nativePHP(st)
	var r struct {
		Job  job  `json:"job"`
		Site site `json:"site"`
	}
	req := map[string]any{"domain": domain, "kind": "php", "php": php, "www": "apex", "aliases": splitList(aliases)}
	code, err := c.do("POST", "/api/v1/sites", req, &r)
	expect(err == nil && code == 202, "create site: %d %v", code, err)
	waitJob(c, r.Job.ID, 3*time.Minute)
	s := findSite(c, domain)
	expect(s.State == "active", "site state %q", s.State)

	var e map[string]any
	code, _ = c.do("POST", "/api/v1/sites", map[string]any{"domain": "www." + domain, "kind": "static", "www": "off"}, &e)
	expect(code == 422, "duplicate www host accepted: %d %v", code, e)
	code, _ = c.do("POST", "/api/v1/sites", map[string]any{"domain": "bad domain", "kind": "static", "www": "off"}, &e)
	expect(code == 422, "invalid domain accepted: %d", code)
	fmt.Printf("ok: created %s (user s_%s, PHP %s); duplicates and bad names refused\n", domain, s.Slug, php)
	return nil
}

func siteUpdate(c *client, domain, aliases string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	var r struct{ Job job }
	code, err := c.do("PUT", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]any{"php": s.PHP, "www": s.WWW, "aliases": splitList(aliases), "force_https": s.ForceHTTPS}, &r)
	expect(err == nil && code == 202, "update site: %d %v", code, err)
	waitJob(c, r.Job.ID, 3*time.Minute)
	s = findSite(c, domain)
	expect(strings.Join(s.Aliases, ",") == strings.Join(splitList(aliases), ","), "aliases %v", s.Aliases)
	fmt.Printf("ok: %s now also serves %v\n", domain, s.Aliases)
	return nil
}

func siteSSL(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	var r struct{ Job job }
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/ssl", s.ID), nil, &r)
	expect(err == nil && code == 202, "issue certificate: %d %v", code, err)
	j := waitJob(c, r.Job.ID, 5*time.Minute)
	s = findSite(c, domain)
	expect(s.SSLState == "active" && s.ForceHTTPS && len(s.SSLHosts) > 0, "after issue: %+v\n%s", s, j.Log)
	fmt.Printf("ok: certificate issued for %v; HTTP redirects to HTTPS\n", s.SSLHosts)
	return nil
}

func siteDelete(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	var e map[string]any
	code, _ := c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": "wrong.example"}, &e)
	expect(code == 422, "delete without confirmation: %d", code)
	var r struct{ Job job }
	code, err := c.do("DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": domain}, &r)
	expect(err == nil && code == 202, "delete site: %d %v", code, err)
	waitJob(c, r.Job.ID, 3*time.Minute)
	expect(findSite(c, domain).ID == 0, "site still listed after delete")
	fmt.Printf("ok: deleted %s\n", domain)
	return nil
}

func splitList(s string) []string {
	return append([]string{}, strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })...)
}
