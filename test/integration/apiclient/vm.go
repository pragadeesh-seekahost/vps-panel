package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The real-VM test (test/vm/run.sh) boots Ubuntu in QEMU/KVM, installs the
// panel and runs these inside the VM: vm-setup builds a server like a
// customer's (a PHP site with a database, a cron job, a Python app, the
// firewall and Fail2ban on); vm-verify checks all of it works after a real
// reboot, a full disk or the out-of-memory killer.

// In the site's tmp folder: the home folder itself belongs to root (the
// SFTP jail needs that), so the site user cannot write there.
const vmCronStamp = "/home/s_%s/tmp/cron-stamp"

func vmSetup(c *client, domain string) error {
	expect(stackInstall(c) == nil, "stack install")
	expect(siteCreate(c, domain, "") == nil, "site create")
	s := findSite(c, domain)

	// A page that needs PHP-FPM and MariaDB.
	var db struct{ Name, User, Password string }
	code, err := c.do("POST", fmt.Sprintf("/api/v1/sites/%d/databases", s.ID), map[string]string{"name": "app", "user": "app"}, &db)
	expect(err == nil && code == 201, "database: %d %v", code, err)
	writeAs(s.Slug, fmt.Sprintf("/home/s_%s/public/index.php", s.Slug), fmt.Sprintf(
		"<?php $m = new mysqli('localhost', '%s', '%s', '%s'); $r = $m->query('SELECT 40 + 2')->fetch_row(); echo 'db-ok ', $r[0];", db.User, db.Password, db.Name))

	// A cron job that leaves a time stamp every minute.
	var cron struct{ ID int64 }
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/cron", s.ID), map[string]any{
		"label": "stamp", "schedule": "* * * * *", "command": "date +%s > " + fmt.Sprintf(vmCronStamp, s.Slug), "enabled": true}, &cron)
	expect(err == nil && code == 201, "cron: %d %v", code, err)

	// A Python app (systemd unit, venv, gunicorn).
	createApp(c, "py."+domain, "python")
	code, body := appGet("py."+domain, "Your Python app is running")
	expect(code == 200, "python app: %d %q", code, body)

	// Firewall on (confirmed) and Fail2ban.
	if !firewallStatus(c).Installed {
		installTool(c, "ufw")
	}
	var res struct {
		Pending *struct {
			ID string `json:"id"`
		} `json:"pending"`
	}
	code, err = c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "enable"}, &res)
	expect(err == nil && code == 200 && res.Pending != nil, "firewall on: %d %v", code, err)
	code, err = c.do("POST", "/api/v1/firewall/confirm", map[string]any{"id": res.Pending.ID}, nil)
	expect(err == nil && code < 300, "firewall confirm: %d %v", code, err)
	installTool(c, "fail2ban")
	expect(vmCheck(c, domain) == nil, "check before the reboot")
	fmt.Println("ok: VM set up: PHP site with a database, cron, Python app, firewall and Fail2ban")
	return nil
}

// vmCheck verifies the whole server; vm-verify retries it while the server
// is still coming up.
func vmCheck(c *client, domain string) error {
	var fails []string
	fail := func(f string, a ...any) { fails = append(fails, fmt.Sprintf(f, a...)) }

	for _, unit := range []string{"skpanel", "skpanel-agent", "nginx", "mariadb", "fail2ban", "cron"} {
		if out := systemctlOut("is-active", unit); out != "active" {
			fail("%s is %s", unit, out)
		}
	}
	if out, err := exec.Command("ufw", "status").Output(); err != nil || !strings.Contains(string(out), "Status: active") {
		fail("firewall not active: %s", out)
	}
	if out, err := exec.Command("curl", "-sS", "-H", "Host: "+domain, "http://127.0.0.1/").Output(); err != nil || !strings.Contains(string(out), "db-ok 42") {
		fail("PHP site with database: %q %v", out, err)
	}
	if out, err := exec.Command("curl", "-sS", "-H", "Host: py."+domain, "http://127.0.0.1/").Output(); err != nil || !strings.Contains(string(out), "Your Python app is running") {
		fail("Python app: %q %v", out, err)
	}
	if out, err := exec.Command("fail2ban-client", "status").Output(); err != nil || !strings.Contains(string(out), "sshd") {
		fail("Fail2ban jails: %q %v", out, err)
	}
	code, _, err := c.send("GET", "/api/v1/stack", nil, nil)
	if err != nil || code != 200 {
		fail("panel and agent: %d %v", code, err)
	} else {
		var r struct {
			Jobs []job `json:"jobs"`
		}
		c.do("GET", "/api/v1/jobs", nil, &r)
		for _, j := range r.Jobs {
			if j.State == "running" && !strings.HasPrefix(j.Title, "Repair") {
				fail("job still running: %s", j.Title)
			}
		}
		for _, d := range []string{domain, "py." + domain} {
			if s := findSite(c, d); s.State != "active" {
				fail("%s is %s", d, s.State)
			}
		}
		// The app port guard is loaded, by its boot unit before the apps.
		if s := findSite(c, "py."+domain); !strings.Contains(guardRules(), fmt.Sprintf("tcp sport %d meta skuid != ", appPort(s))) {
			fail("the app port guard is not loaded")
		}
		if out := systemctlOut("is-active", "skpanel-app-guard.service"); out != "active" {
			fail("the app port guard's boot unit is %s", out)
		}
	}
	if len(fails) > 0 {
		return fmt.Errorf("%s", strings.Join(fails, "; "))
	}
	return nil
}

// vmVerify checks the server after a reboot or a crisis: everything comes
// back by itself within a few minutes, and cron runs again.
func vmVerify(c *client, domain string) error {
	waitPanel(c)
	deadline := time.Now().Add(5 * time.Minute)
	var err error
	for {
		if err = vmCheck(c, domain); err == nil {
			break
		}
		expect(time.Now().Before(deadline), "after the event: %v", err)
		time.Sleep(5 * time.Second)
	}
	// Cron runs after the event: the stamp is newer than the boot (or
	// than this check's start, for events without a reboot).
	s := findSite(c, domain)
	since := time.Now().Unix()
	if up, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(up)); len(f) > 0 {
			if sec, err := strconv.ParseFloat(f[0], 64); err == nil && sec < 600 {
				since = time.Now().Unix() - int64(sec)
			}
		}
	}
	waitFor("cron to run", 3*time.Minute, func() bool {
		b, err := os.ReadFile(fmt.Sprintf(vmCronStamp, s.Slug))
		n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		return err == nil && n >= since
	})
	fmt.Println("ok: panel, agent, Nginx, PHP site with MariaDB, Python app, cron, firewall and Fail2ban all work")
	return nil
}
