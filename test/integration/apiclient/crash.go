package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// crash kills the panel and the agent in the middle of jobs (kill -9, as a
// crash or the kernel's out-of-memory killer would) and makes two changes
// at once. Afterwards nothing may be left half-done: sites work, records
// are honest, the next backup and prune work.
func crash(c *client, domain string) error {
	main := findSite(c, domain)
	expect(main.ID != 0, "site %s not found", domain)
	s := panelDiesDuringSiteCreate(c, main, "crash."+domain)
	dest := localDestination(c)
	agentDiesDuringBackup(c, s, dest)
	twoChangesAtOnce(c, s)
	updateWaitsForBackup(c, s, dest)
	runJob(c, "DELETE", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]string{"confirm": s.Domain})
	return nil
}

// panelDiesDuringSiteCreate kills the panel while a site is being created.
func panelDiesDuringSiteCreate(c *client, main site, crashDomain string) site {
	var created struct {
		Site site `json:"site"`
		Job  job  `json:"job"`
	}
	code, err := c.do("POST", "/api/v1/sites", map[string]any{"domain": crashDomain, "kind": "php", "php": main.PHP, "www": "off"}, &created)
	expect(err == nil && code == 202, "create %s: %d %v", crashDomain, code, err)
	killService("skpanel.service")
	waitPanel(c)
	// The cut-off job is recorded as such, and the site is repaired by
	// itself (the restart finishes what the creation began).
	j := jobState(c, created.Job.ID)
	expect(j.State == "interrupted" || j.State == "succeeded", "the cut-off creation is %q", j.State)
	s := waitSiteActive(c, crashDomain, 3*time.Minute)
	out, err := exec.Command("curl", "-fsS", "-o", "/dev/null", "-w", "%{http_code}", "-H", "Host: "+crashDomain, "http://127.0.0.1/").CombinedOutput()
	expect(err == nil && string(out) == "200", "%s after the crash: %s %v", crashDomain, out, err)
	if j.State == "interrupted" {
		expect(hasJob(c, "Repair "+crashDomain, "succeeded"), "no repair ran for %s after the restart", crashDomain)
	}
	fmt.Println("ok: the panel killed while creating a site: job marked interrupted, site repaired and serving after the restart")
	return s
}

// agentDiesDuringBackup kills the agent (restic with it) during a backup.
func agentDiesDuringBackup(c *client, s site, dest int64) {
	big := filepath.Join(sitePublic(s), "big.bin")
	run("sh", "-c", fmt.Sprintf("head -c 1500M /dev/urandom > %s && chown s_%s:s_%s %s", big, s.Slug, s.Slug, big))
	var started struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups", s.ID), map[string]any{"destination_id": dest}, &started)
	expect(err == nil && code == 202, "backup: %d %v", code, err)
	waitFor("restic to start", 2*time.Minute, func() bool {
		return exec.Command("pgrep", "-f", "restic-.* backup").Run() == nil
	})
	time.Sleep(time.Second)
	killService("skpanel-agent.service")
	j := waitDone(c, started.Job.ID, 3*time.Minute)
	expect(j.State == "failed", "a backup whose agent died is %q", j.State)
	waitAgent(c)
	expect(exec.Command("pgrep", "-f", "restic-.* backup").Run() != nil, "restic still runs after the agent died")
	locks, _ := os.ReadDir("/var/backups/skpanel-ci/locks")
	fmt.Printf("locks left by the killed backup: %d\n", len(locks))
	os.Remove(big)
	// The check (an exclusive lock) and the next backup work at once.
	runJob(c, "POST", fmt.Sprintf("/api/v1/backups/destinations/%d/check", dest), nil)
	runJob(c, "POST", fmt.Sprintf("/api/v1/sites/%d/backups", s.ID), map[string]any{"destination_id": dest})
	staging, _ := filepath.Glob("/var/lib/skpanel/backup-staging/*")
	expect(len(staging) == 0, "backup staging left behind: %v", staging)
	fmt.Println("ok: the agent killed during a backup: run failed honestly, stale lock cleared, check and the next backup work")
}

// twoChangesAtOnce: of two changes to one site at once, one runs and the
// other is told to wait; the settings are the ones that ran.
func twoChangesAtOnce(c *client, s site) {
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, alias := range []string{"one." + s.Domain, "two." + s.Domain} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cc, _, _ := c.send("PUT", fmt.Sprintf("/api/v1/sites/%d", s.ID), map[string]any{"aliases": []string{alias}, "php": s.PHP, "www": "off"}, nil)
			codes[i] = cc
		}()
	}
	wg.Wait()
	ok, busy := 0, 0
	for _, cc := range codes {
		switch cc {
		case http.StatusAccepted:
			ok++
		case http.StatusConflict:
			busy++
		}
	}
	expect(ok >= 1 && ok+busy == 2, "two changes at once: %v", codes)
	waitIdle(c, s.Slug)
	after := findSite(c, s.Domain)
	expect(len(after.Aliases) == 1, "site settings after two changes at once: %v", after.Aliases)
	vhost, _ := os.ReadFile(fmt.Sprintf("/etc/nginx/skpanel/sites/%s.conf", s.Slug))
	expect(strings.Contains(string(vhost), after.Aliases[0]), "the server runs other settings than the panel shows (%s)", after.Aliases[0])
	fmt.Printf("ok: two changes at once: %d ran, %d told to wait; server and panel agree\n", ok, busy)
}

// updateWaitsForBackup: a panel update waits for a running backup.
func updateWaitsForBackup(c *client, s site, dest int64) {
	big := filepath.Join(sitePublic(s), "big.bin")
	run("sh", "-c", fmt.Sprintf("head -c 400M /dev/urandom > %s && chown s_%s:s_%s %s", big, s.Slug, s.Slug, big))
	defer os.Remove(big)
	var started struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups", s.ID), map[string]any{"destination_id": dest}, &started)
	expect(err == nil && code == 202, "backup: %d %v", code, err)
	busyOut, err := exec.Command("skpanel", "db", "busy").CombinedOutput()
	expect(err == nil && strings.Contains(string(busyOut), "Back up "), "skpanel db busy during a backup: %s %v", busyOut, err)
	var e struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	// "Update now" asks for the password first; send it, then ask once
	// (c.do would wait the busy answer out and then really update).
	code, err = c.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}, nil)
	expect(err == nil && code == 200, "confirm password: %d %v", code, err)
	code, _, _ = c.send("POST", "/api/v1/updates/apply", nil, &e)
	expect(code == http.StatusConflict && strings.Contains(e.Error.Message, "Back up "), "update now during a backup: %d %+v", code, e)
	waitJob(c, started.Job.ID, 10*time.Minute)
	fmt.Println("ok: updates wait for a running backup (automatic and \"Update now\")")
}

func run(name string, args ...string) {
	out, err := exec.Command(name, args...).CombinedOutput()
	expect(err == nil, "%s %v: %v\n%s", name, args, err, out)
}

// killService kills every process of a unit at once, like a crash.
func killService(unit string) {
	run("systemctl", "kill", "--signal=KILL", unit)
}

func waitFor(what string, timeout time.Duration, ok func() bool) {
	deadline := time.Now().Add(timeout)
	for !ok() {
		expect(time.Now().Before(deadline), "timed out waiting for %s", what)
		time.Sleep(500 * time.Millisecond)
	}
}

// waitPanel waits for the panel to answer again (systemd restarts it).
func waitPanel(c *client) {
	time.Sleep(time.Second)
	waitFor("the panel to restart", 2*time.Minute, func() bool {
		resp, err := c.http.Get(c.st.Base + "/healthz")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
}

func waitAgent(c *client) {
	waitFor("the agent to restart", 2*time.Minute, func() bool {
		code, _, _ := c.send("GET", "/api/v1/stack", nil, nil)
		return code == http.StatusOK
	})
}

func jobState(c *client, id string) job {
	var r struct {
		Job job `json:"job"`
	}
	code, err := c.do("GET", "/api/v1/jobs/"+id, nil, &r)
	expect(err == nil && code == 200, "job %s: %d %v", id, code, err)
	return r.Job
}

// waitDone waits for a job to finish, whatever its outcome.
func waitDone(c *client, id string, timeout time.Duration) job {
	var j job
	waitFor("job "+id, timeout, func() bool {
		j = jobState(c, id)
		return j.State != "running"
	})
	return j
}

func hasJob(c *client, title, state string) bool {
	var r struct {
		Jobs []job `json:"jobs"`
	}
	code, err := c.do("GET", "/api/v1/jobs", nil, &r)
	expect(err == nil && code == 200, "jobs: %d %v", code, err)
	for _, j := range r.Jobs {
		if j.Title == title && j.State == state {
			return true
		}
	}
	return false
}

func waitSiteActive(c *client, domain string, timeout time.Duration) site {
	var s site
	waitFor(domain+" to become active", timeout, func() bool {
		s = findSite(c, domain)
		return s.State == "active"
	})
	return s
}

// waitIdle waits until no job of the site runs.
func waitIdle(c *client, slug string) {
	waitFor("the site's jobs to finish", 5*time.Minute, func() bool {
		var r struct {
			Jobs []struct {
				Target string `json:"target"`
				State  string `json:"state"`
			} `json:"jobs"`
		}
		c.do("GET", "/api/v1/jobs", nil, &r)
		for _, j := range r.Jobs {
			if j.Target == "site:"+slug && j.State == "running" {
				return false
			}
		}
		return true
	})
}

func localDestination(c *client) int64 {
	var r struct {
		Destinations []struct {
			ID   int64  `json:"id"`
			Kind string `json:"kind"`
		} `json:"destinations"`
	}
	code, err := c.do("GET", "/api/v1/backups", nil, &r)
	expect(err == nil && code == 200, "destinations: %d %v", code, err)
	for _, d := range r.Destinations {
		if d.Kind == "local" {
			return d.ID
		}
	}
	expect(false, "no local backup destination")
	return 0
}
