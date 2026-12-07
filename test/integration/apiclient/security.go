package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type fwRule struct {
	ID       string `json:"id"`
	Port     string `json:"port"`
	From     string `json:"from"`
	Protects string `json:"protects"`
}

type fwStatus struct {
	Installed bool     `json:"installed"`
	Active    bool     `json:"active"`
	Rules     []fwRule `json:"rules"`
	SSHPort   int      `json:"ssh_port"`
	PanelPort int      `json:"panel_port"`
	Pending   *struct {
		ID string `json:"id"`
	} `json:"pending"`
}

type secOverview struct {
	Score  int `json:"score"`
	Checks []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Fix    string `json:"fix"`
	} `json:"checks"`
}

func firewallStatus(c *client) fwStatus {
	var st fwStatus
	code, err := c.do("GET", "/api/v1/firewall", nil, &st)
	expect(err == nil && code == 200, "firewall status: %d %v", code, err)
	return st
}

func installTool(c *client, tool string) {
	var started struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", "/api/v1/security/install/"+tool, nil, &started)
	expect(err == nil && code == 202, "install %s: %d %v", tool, code, err)
	waitJob(c, started.Job.ID, 20*time.Minute)
}

func securityOverview(c *client) secOverview {
	var ov secOverview
	code, err := c.do("GET", "/api/v1/security", nil, &ov)
	expect(err == nil && code == 200 && len(ov.Checks) >= 10, "security overview: %d %v %+v", code, err, ov)
	return ov
}

func checkStatus(ov secOverview, id string) string {
	for _, c := range ov.Checks {
		if c.ID == id {
			return c.Status
		}
	}
	return "missing"
}

// security exercises the firewall (including the automatic undo), Fail2ban,
// the server-wide SSH settings and automatic updates.
func security(c *client) error {
	before := securityOverview(c)
	installTool(c, "ufw")
	firewallUndoesUnconfirmedChange(c)
	firewallRules(c)
	fail2banJails(c)
	sshServerSettings(c)
	autoUpdates(c)

	after := securityOverview(c)
	expect(checkStatus(after, "firewall") == "pass" && checkStatus(after, "fail2ban") == "pass" && checkStatus(after, "auto_updates") == "pass", "checks after fixes: %+v", after.Checks)
	expect(after.Score > before.Score, "score did not improve: %d -> %d", before.Score, after.Score)
	fmt.Printf("ok: security score %d -> %d\n", before.Score, after.Score)

	code, err := c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "disable"}, nil)
	expect(err == nil && code == 200, "disable firewall: %d %v", code, err)
	return nil
}

type fwChange struct {
	Added   []string `json:"added"`
	Pending *struct {
		ID string `json:"id"`
	} `json:"pending"`
}

func firewallUndoesUnconfirmedChange(c *client) {
	st := firewallStatus(c)
	expect(st.Installed && !st.Active, "firewall should start installed and off: %+v", st)
	var res fwChange
	code, err := c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "enable"}, &res)
	expect(err == nil && code == 200 && res.Pending != nil, "enable firewall: %d %v %+v", code, err, res)
	expect(slices.Contains(res.Added, strconv.Itoa(st.SSHPort)+"/tcp") && slices.Contains(res.Added, strconv.Itoa(st.PanelPort)+"/tcp"), "SSH and panel ports not kept open: %v", res.Added)
	st = firewallStatus(c)
	expect(st.Active && st.Pending != nil, "firewall not on and pending: %+v", st)
	waitFor("the unconfirmed firewall change to be undone", 100*time.Second, func() bool { return !firewallStatus(c).Active })
	fmt.Println("ok: unconfirmed firewall change undone automatically")
}

func firewallRules(c *client) {
	var res fwChange
	code, err := c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "enable"}, &res)
	expect(err == nil && code == 200 && res.Pending != nil, "enable firewall again: %d %v", code, err)
	code, err = c.do("POST", "/api/v1/firewall/confirm", map[string]any{"id": res.Pending.ID}, nil)
	expect(err == nil && code == 204, "confirm: %d %v", code, err)
	code, err = c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "add", "rule": map[string]any{"action": "allow", "port": "3306", "proto": "tcp", "from": "203.0.113.0/24", "comment": "ci office"}}, nil)
	expect(err == nil && code == 200, "add rule: %d %v", code, err)
	var bad map[string]any
	code, _ = c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "add", "rule": map[string]any{"action": "allow", "port": "22; reboot", "proto": "tcp", "from": "any"}}, &bad)
	expect(code == 400, "malformed rule accepted: %d", code)
	var dbRule, sshRule fwRule
	for _, r := range firewallStatus(c).Rules {
		if r.Port == "3306" && r.From == "203.0.113.0/24" {
			dbRule = r
		}
		if r.Protects == "ssh" {
			sshRule = r
		}
	}
	expect(dbRule.ID != "" && sshRule.ID != "", "rules missing: %+v %+v", dbRule, sshRule)
	out, _ := exec.Command("ufw", "status").CombinedOutput()
	expect(strings.Contains(string(out), "Status: active") && strings.Contains(string(out), "203.0.113.0/24"), "ufw disagrees:\n%s", out)
	code, _ = c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "delete", "rule_id": sshRule.ID}, &bad)
	expect(code == 409, "deleting the SSH rule without confirmation: %d", code)
	code, err = c.do("POST", "/api/v1/firewall/change", map[string]any{"action": "delete", "rule_id": dbRule.ID}, nil)
	expect(err == nil && code == 200, "delete rule: %d %v", code, err)
	fmt.Println("ok: firewall on with confirmation, rules added and removed, SSH rule protected")
}

func fail2banJails(c *client) {
	installTool(c, "fail2ban")
	var f2b struct {
		Running    bool `json:"running"`
		Configured bool `json:"configured"`
		Jails      []struct {
			Name    string `json:"name"`
			Running bool   `json:"running"`
		} `json:"jails"`
		Settings map[string]any `json:"settings"`
	}
	code, err := c.do("GET", "/api/v1/fail2ban", nil, &f2b)
	expect(err == nil && code == 200 && f2b.Running && f2b.Configured, "fail2ban: %d %v %+v", code, err, f2b)
	running := map[string]bool{}
	for _, j := range f2b.Jails {
		running[j.Name] = j.Running
	}
	expect(running["sshd"] && running["skpanel"] && running["recidive"] && running["wordpress"], "jails not running: %+v", f2b.Jails)
	settings := f2b.Settings
	settings["ignore_ip"] = []string{"203.0.113.7"}
	settings["max_retry"] = 4
	code, err = c.do("PUT", "/api/v1/fail2ban", settings, nil)
	expect(err == nil && code == 204, "fail2ban settings: %d %v", code, err)
	settings["ignore_ip"] = []string{"not an address"}
	var bad map[string]any
	code, _ = c.do("PUT", "/api/v1/fail2ban", settings, &bad)
	expect(code == 400, "bad never-ban address accepted: %d", code)
	fmt.Println("ok: Fail2ban installed with sshd, panel, WordPress and repeat-offender jails")
}

func listening(port int) bool {
	out, _ := exec.Command("ss", "-Hltn", "sport = :"+strconv.Itoa(port)).CombinedOutput()
	return len(strings.TrimSpace(string(out))) > 0
}

// sshServerSettings sets keys only for root and a new port, then moves back.
func sshServerSettings(c *client) {
	var ssh struct {
		Port int `json:"port"`
	}
	code, err := c.do("GET", "/api/v1/ssh-server", nil, &ssh)
	expect(err == nil && code == 200 && ssh.Port > 0, "ssh status: %d %v", code, err)
	code, err = c.do("PUT", "/api/v1/ssh-server", map[string]any{"settings": map[string]any{"permit_root_login": "prohibit-password", "port": 2222}, "force": true}, nil)
	expect(err == nil && code == 204, "ssh settings: %d %v", code, err)
	out, _ := exec.Command("sshd", "-T").CombinedOutput()
	expect(strings.Contains(string(out), "port 2222") && (strings.Contains(string(out), "permitrootlogin without-password") || strings.Contains(string(out), "permitrootlogin prohibit-password")), "sshd -T:\n%s", out)
	expect(listening(2222), "sshd is not listening on 2222")
	out, _ = exec.Command("ufw", "status").CombinedOutput()
	expect(strings.Contains(string(out), "2222/tcp"), "firewall did not open the new SSH port:\n%s", out)
	code, err = c.do("PUT", "/api/v1/ssh-server", map[string]any{"settings": map[string]any{}}, nil)
	expect(err == nil && code == 204, "ssh settings reset: %d %v", code, err)
	// On 22.04 a reload restarts sshd's listener, so give it a moment.
	waitFor("sshd to stay on 2222 after an empty port", 10*time.Second, func() bool { return listening(2222) })
	code, err = c.do("PUT", "/api/v1/ssh-server", map[string]any{"settings": map[string]any{"port": ssh.Port}}, nil)
	expect(err == nil && code == 204, "ssh port back: %d %v", code, err)
	expect(listening(ssh.Port), "sshd is not back on port %d", ssh.Port)
	fmt.Println("ok: SSH moved to port 2222 with root keys only, then back")
}

func autoUpdates(c *client) {
	code, err := c.do("POST", "/api/v1/security/updates", map[string]any{"action": "auto_on"}, nil)
	expect(err == nil && code == 204, "auto updates: %d %v", code, err)
	b, _ := os.ReadFile("/etc/apt/apt.conf.d/20auto-upgrades")
	expect(strings.Contains(string(b), `APT::Periodic::Unattended-Upgrade "1"`), "auto updates not on:\n%s", b)
}

// fail2banUnban checks that a ban made on the server shows in the panel and
// that the panel lifts it.
func fail2banUnban(c *client, ip string) error {
	var f2b struct {
		Jails []struct {
			Name   string   `json:"name"`
			Banned []string `json:"banned"`
		} `json:"jails"`
	}
	banned := func() bool {
		code, err := c.do("GET", "/api/v1/fail2ban", nil, &f2b)
		expect(err == nil && code == 200, "fail2ban: %d %v", code, err)
		for _, j := range f2b.Jails {
			if j.Name == "skpanel" && slices.Contains(j.Banned, ip) {
				return true
			}
		}
		return false
	}
	expect(banned(), "%s not listed as banned: %+v", ip, f2b.Jails)
	code, err := c.do("POST", "/api/v1/fail2ban/unban", map[string]any{"jail": "skpanel", "ip": ip}, nil)
	expect(err == nil && code == 204, "unban: %d %v", code, err)
	expect(!banned(), "%s still banned", ip)
	fmt.Println("ok: ban shown in the panel and lifted")
	return nil
}

const eicar = `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`

type malwareFinding struct {
	ID     int64  `json:"id"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Source string `json:"source"`
}

type malwareState struct {
	Watch struct {
		Running bool `json:"running"`
		Sites   int  `json:"sites"`
	} `json:"watch"`
	Findings []malwareFinding `json:"findings"`
	Scans    []struct {
		Scanned int `json:"scanned"`
	} `json:"scans"`
}

func malwareStatus(c *client) malwareState {
	var st malwareState
	code, err := c.do("GET", "/api/v1/malware", nil, &st)
	expect(err == nil && code == 200, "malware status: %d %v", code, err)
	return st
}

// findingID is the newest finding at path with that status and source ("" for any).
func findingID(st malwareState, path, status, source string) int64 {
	for _, f := range st.Findings {
		if f.Path == path && f.Status == status && (source == "" || f.Source == source) {
			return f.ID
		}
	}
	return 0
}

func malwareAction(c *client, id int64, action, want string) {
	var f struct{ Status string }
	code, err := c.do("POST", fmt.Sprintf("/api/v1/malware/findings/%d/%s", id, action), nil, &f)
	expect(err == nil && code == 200 && f.Status == want, "%s: %d %v %+v", action, code, err, f)
}

type siteAccount struct {
	uid, gid  int
	home, pub string
}

func lookupSiteAccount(s site) siteAccount {
	u, err := user.Lookup("s_" + s.Slug)
	expect(err == nil, "site user: %v", err)
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return siteAccount{uid: uid, gid: gid, home: u.HomeDir, pub: filepath.Join(u.HomeDir, "public")}
}

func (a siteAccount) write(p, body string) {
	expect(os.WriteFile(p, []byte(body), 0o644) == nil && os.Chown(p, a.uid, a.gid) == nil, "write %s", p)
}

// malware installs ClamAV, finds a planted EICAR file and a PHP backdoor,
// and walks the quarantine actions.
func malware(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	installTool(c, "clamav")
	acct := lookupSiteAccount(s)
	scanFindsPlantedFiles(c, s, acct)
	uploadsAreChecked(c, s, acct)
	watcherCatchesNewFiles(c, acct)
	m, _ := filepath.Glob("/var/lib/skpanel/quarantine/*")
	expect(len(m) == 0, "quarantine not empty: %v", m)
	fmt.Println("ok: EICAR and a PHP backdoor found; quarantine, restore and delete work; an infected upload is blocked and quarantined, a clean one stays; a file arriving another way is caught by the watcher, a restored one stays")
	return nil
}

func scanFindsPlantedFiles(c *client, s site, acct siteAccount) {
	// Planted where scans look but the file watcher does not (it would
	// quarantine them before the scan runs): the site's tmp folder.
	eicarPath := filepath.Join(acct.home, "tmp", "ci-eicar.txt")
	shellPath := filepath.Join(acct.home, "tmp", "ci-shell.php")
	acct.write(eicarPath, eicar)
	acct.write(shellPath, `<?php eval($_POST["c"]); ?>`+"\n")

	var started struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", "/api/v1/malware/scan", map[string]any{"site_id": s.ID}, &started)
	expect(err == nil && code == 202, "scan: %d %v", code, err)
	j := waitJob(c, started.Job.ID, 20*time.Minute)
	st := malwareStatus(c)
	expect(len(st.Scans) > 0 && st.Scans[0].Scanned > 0, "malware status: %+v\n%s", st, j.Log)
	eicarID := findingID(st, "tmp/ci-eicar.txt", "open", "")
	shellID := findingID(st, "tmp/ci-shell.php", "open", "")
	expect(eicarID != 0 && shellID != 0, "planted files not found: %+v\n%s", st.Findings, j.Log)

	malwareAction(c, shellID, "quarantine", "quarantined")
	expect(!fileExists(shellPath), "quarantined file still in the site")
	malwareAction(c, shellID, "restore", "restored")
	fi, err := os.Stat(shellPath)
	expect(err == nil, "restored file missing")
	sys, ok := fi.Sys().(*syscall.Stat_t)
	expect(ok && int(sys.Uid) == acct.uid, "restored file is not owned by the site user")
	malwareAction(c, shellID, "quarantine", "quarantined")
	malwareAction(c, shellID, "purge", "deleted")
	malwareAction(c, eicarID, "delete", "deleted")
	expect(!fileExists(eicarPath) && !fileExists(shellPath), "files left behind")
}

// uploadsAreChecked: a backdoor uploaded through the file manager is refused
// and goes to quarantine; a clean file stays.
func uploadsAreChecked(c *client, s site, acct siteAccount) {
	base := fmt.Sprintf("/api/v1/sites/%d/files/upload?path=", s.ID)
	code, body, err := c.raw("POST", base+url.QueryEscape("public/ci-upload.php"), strings.NewReader(`<?php eval($_POST["u"]); ?>`+"\n"), "application/octet-stream")
	expect(err == nil && code == http.StatusUnprocessableEntity && strings.Contains(string(body), "Upload blocked") && strings.Contains(string(body), "quarantine"),
		"infected upload: %d %v %s", code, err, body)
	expect(!fileExists(filepath.Join(acct.pub, "ci-upload.php")), "the infected upload is on the website")
	code, body, err = c.raw("POST", base+url.QueryEscape("public/ci-clean.php"), strings.NewReader("<?php echo 'clean upload';\n"), "application/octet-stream")
	expect(err == nil && code == 200, "clean upload: %d %v %s", code, err, body)
	expect(fileExists(filepath.Join(acct.pub, "ci-clean.php")), "the clean upload is missing")
	os.Remove(filepath.Join(acct.pub, "ci-clean.php"))
	st := malwareStatus(c)
	uploadID := findingID(st, "public/ci-upload.php", "quarantined", "upload")
	expect(uploadID != 0, "the blocked upload is not listed as quarantined from an upload: %+v", st.Findings)
	malwareAction(c, uploadID, "purge", "deleted")
}

// watcherCatchesNewFiles: a file that arrives another way (SFTP, WordPress,
// an app) is caught by the agent's watcher within seconds and recorded by the
// panel; one restored on purpose stays.
func watcherCatchesNewFiles(c *client, acct siteAccount) {
	waitFor("the file watcher to follow the site", 2*time.Minute, func() bool {
		st := malwareStatus(c)
		return st.Watch.Running && st.Watch.Sites > 0
	})
	sftp := filepath.Join(acct.pub, "ci-sftp.php")
	acct.write(sftp, `<?php eval($_POST["s"]); ?>`+"\n")
	waitFor("the watcher to quarantine the file", 30*time.Second, func() bool { return !fileExists(sftp) })
	var watchID int64
	waitFor("the panel to record it", time.Minute, func() bool {
		watchID = findingID(malwareStatus(c), "public/ci-sftp.php", "quarantined", "watch")
		return watchID != 0
	})
	malwareAction(c, watchID, "restore", "restored")
	time.Sleep(6 * time.Second)
	expect(fileExists(sftp), "a restored file was caught again")
	malwareAction(c, watchID, "delete", "deleted")
	expect(!fileExists(sftp), "the deleted file is still there")
}
