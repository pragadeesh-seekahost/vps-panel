package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// moreRoutes calls, on a real server, the routes no other step does.
func moreRoutes(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	siteBase := fmt.Sprintf("/api/v1/sites/%d", s.ID)

	folderZip(c, siteBase)
	cronPreview(c)
	var dests struct {
		Destinations []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"destinations"`
	}
	code, err := c.do("GET", siteBase+"/backup-destinations", nil, &dests)
	expect(err == nil && code == 200 && len(dests.Destinations) > 0, "site backup destinations: %d %v %+v", code, err, dests)

	writeSiteFile(c, s.ID, "public/ci-recent.php", "<?php echo 'recent';")
	var recent struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/malware/recent?site=%d&days=1", s.ID), nil, &recent)
	expect(err == nil && code == 200 && strings.Contains(fmt.Sprint(recent.Files), "ci-recent.php"), "recently changed PHP files: %d %v %+v", code, err, recent)
	var sched map[string]any
	for _, on := range []bool{true, false} {
		code, err = c.do("PUT", "/api/v1/malware/schedule", map[string]any{"enabled": on, "hour": 4}, &sched)
		expect(err == nil && code == 200 && sched["enabled"] == on, "malware schedule %v: %d %v %v", on, code, err, sched)
	}

	var sources struct {
		Sources []struct {
			ID string `json:"id"`
		} `json:"sources"`
	}
	code, err = c.do("GET", "/api/v1/logs/sources", nil, &sources)
	expect(err == nil && code == 200 && hasSource(sources.Sources, "nginx"), "log sources: %d %v %+v", code, err, sources)

	alertChannel(c)
	supportBundle(c)
	securityFixes(c)
	resetTwoStep(c, s.ID)
	fmt.Println("ok: folder ZIP, cron preview, backup destinations, recent PHP files, malware schedule, log sources")
	return nil
}

func hasSource(list []struct {
	ID string `json:"id"`
}, id string) bool {
	for _, s := range list {
		if s.ID == id {
			return true
		}
	}
	return false
}

func folderZip(c *client, siteBase string) {
	code, body, err := c.raw("GET", siteBase+"/files/zip?path=public", nil, "")
	expect(err == nil && code == 200, "folder ZIP: %d %v %.200s", code, err, body)
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	expect(err == nil, "folder ZIP is not a ZIP: %v", err)
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	expect(strings.Contains(strings.Join(names, " "), "wp-config.php"), "folder ZIP lacks the site's files: %v", names)
	code, _, _ = c.raw("GET", siteBase+"/files/zip?path="+url.QueryEscape("../../etc"), nil, "")
	expect(code >= 400 && code < 500, "ZIP of a folder outside the site: %d", code)
}

func cronPreview(c *client) {
	var p struct {
		Valid bool     `json:"valid"`
		Next  []string `json:"next"`
	}
	code, err := c.do("GET", "/api/v1/cron/preview?schedule="+url.QueryEscape("*/15 * * * *"), nil, &p)
	expect(err == nil && code == 200 && p.Valid && len(p.Next) == 3, "cron preview: %d %v %+v", code, err, p)
	code, err = c.do("GET", "/api/v1/cron/preview?schedule="+url.QueryEscape("61 * * * *"), nil, &p)
	expect(err == nil && code == 200 && !p.Valid, "cron preview of a bad schedule: %d %v %+v", code, err, p)
}

// A webhook channel on this server receives the test message, and is gone after deleting it.
func alertChannel(c *client) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	expect(err == nil, "listen: %v", err)
	got := make(chan string, 1)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		select {
		case got <- string(b):
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	var ch struct {
		ID int64 `json:"id"`
	}
	code, err := c.do("POST", "/api/v1/alerts/channels", map[string]any{"kind": "webhook", "name": "CI hook", "config": map[string]any{"url": "http://" + ln.Addr().String() + "/hook"}}, &ch)
	expect(err == nil && code == 201 && ch.ID > 0, "add alert channel: %d %v", code, err)
	code, err = c.do("POST", fmt.Sprintf("/api/v1/alerts/channels/%d/test", ch.ID), nil, nil)
	expect(err == nil && code < 300, "test alert channel: %d %v", code, err)
	select {
	case body := <-got:
		expect(strings.Contains(body, "test"), "test message: %s", body)
	case <-time.After(30 * time.Second):
		expect(false, "the webhook never received the test message")
	}
	var list struct {
		Notifiers []struct {
			ID      int64 `json:"id"`
			Enabled bool  `json:"enabled"`
		} `json:"notifiers"`
	}
	enabled := func() bool {
		code, err := c.do("GET", "/api/v1/alerts/channels", nil, &list)
		expect(err == nil && code == 200, "alert channels: %d %v", code, err)
		for _, l := range list.Notifiers {
			if l.ID == ch.ID {
				return l.Enabled
			}
		}
		expect(false, "alert channel %d not listed", ch.ID)
		return false
	}
	expect(enabled(), "a new alert channel is off")
	code, err = c.do("PUT", fmt.Sprintf("/api/v1/alerts/channels/%d", ch.ID), map[string]bool{"enabled": false}, nil)
	expect(err == nil && code == 204, "switch alert channel off: %d %v", code, err)
	expect(!enabled(), "alert channel still on")
	code, err = c.do("DELETE", fmt.Sprintf("/api/v1/alerts/channels/%d", ch.ID), nil, nil)
	expect(err == nil && code == 204, "delete alert channel: %d %v", code, err)
	code, err = c.do("GET", "/api/v1/alerts/channels", nil, &list)
	expect(err == nil && code == 200, "alert channels: %d %v", code, err)
	for _, l := range list.Notifiers {
		expect(l.ID != ch.ID, "deleted alert channel still listed")
	}
	fmt.Println("ok: webhook alert channel added, tested, switched off, deleted")
}

// The support bundle holds diagnostics but none of the owner's secrets.
func supportBundle(c *client) {
	code, err := c.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}, nil)
	expect(err == nil && code == 200, "confirm password: %d %v", code, err)
	code, body, err := c.raw("GET", "/api/v1/support-bundle", nil, "")
	expect(err == nil && code == 200, "support bundle: %d %v %.200s", code, err, body)
	gz, err := gzip.NewReader(bytes.NewReader(body))
	expect(err == nil, "support bundle is not gzip: %v", err)
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		expect(err == nil, "support bundle tar: %v", err)
		names = append(names, h.Name)
		content, _ := io.ReadAll(tr)
		for _, secret := range []string{password, c.st.TOTPSecret, c.st.Cookie} {
			expect(!bytes.Contains(content, []byte(secret)), "the support bundle's %s holds a secret", h.Name)
		}
	}
	expect(len(names) > 3, "support bundle has only %v", names)
	fmt.Printf("ok: support bundle with %d files and no secrets\n", len(names))
}

func securityFixes(c *client) {
	var e map[string]any
	code, _ := c.do("POST", "/api/v1/security/fix/rm-rf", nil, &e)
	expect(code == 422, "unknown security fix: %d %v", code, e)
	if keys, _ := os.ReadFile("/root/.ssh/authorized_keys"); !bytes.Contains(keys, []byte("ssh-")) {
		code, _ = c.do("POST", "/api/v1/security/fix/ssh_root_keys", nil, &e)
		expect(code == 409, "keys only for root, while root has no key: %d %v", code, e)
		addRootKey()
	}
	for _, fix := range []string{"auto_updates_on", "fail2ban_setup", "ssh_root_keys", "ssh_passwords_off"} {
		var res map[string]any
		code, err := c.do("POST", "/api/v1/security/fix/"+fix, nil, &res)
		expect(err == nil && code == 200, "security fix %s: %d %v %v", fix, code, err, res)
	}
	out, _ := exec.Command("/usr/sbin/sshd", "-T").CombinedOutput()
	sshd := string(out)
	expect(strings.Contains(sshd, "passwordauthentication no") &&
		(strings.Contains(sshd, "permitrootlogin without-password") || strings.Contains(sshd, "permitrootlogin prohibit-password")), "sshd after the fixes:\n%s", sshd)
	ov := securityOverview(c)
	for _, id := range []string{"ssh_root", "ssh_password"} {
		st := checkStatus(ov, id)
		expect(st != "fail" && st != "warn", "security check %s is %q after its fix", id, st)
	}
	keys, _ := os.ReadFile("/root/.ssh/authorized_keys")
	var st struct {
		RootKeys []struct {
			Type        string `json:"type"`
			Fingerprint string `json:"fingerprint"`
			Comment     string `json:"comment"`
		} `json:"root_keys"`
	}
	code, err := c.do("GET", "/api/v1/ssh-server", nil, &st)
	expect(err == nil && code == 200, "SSH server: %d %v", code, err)
	want, err := exec.Command("ssh-keygen", "-l", "-f", "/root/.ssh/authorized_keys").Output()
	expect(err == nil, "ssh-keygen -l: %v", err)
	lines := strings.Split(strings.TrimSpace(string(want)), "\n")
	expect(len(st.RootKeys) == len(lines) && len(lines) > 0, "root's keys listed: %+v; authorized_keys:\n%s", st.RootKeys, keys)
	for i, l := range lines {
		// "256 SHA256:… comment (ED25519)"
		f := strings.Fields(l)
		expect(len(f) > 1 && st.RootKeys[i].Fingerprint == f[1], "key %d listed as %+v; ssh-keygen says %s", i, st.RootKeys[i], l)
	}
	fmt.Println("ok: security one-click fixes: automatic updates, Fail2ban, SSH keys only; root's keys listed")
}

func addRootKey() {
	dir, err := os.MkdirTemp("", "ci-root-key")
	expect(err == nil, "temp dir: %v", err)
	defer os.RemoveAll(dir)
	out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ci-root", "-f", dir+"/key").CombinedOutput()
	expect(err == nil, "ssh-keygen: %v %s", err, out)
	pub, err := os.ReadFile(dir + "/key.pub")
	expect(err == nil, "public key: %v", err)
	expect(os.MkdirAll("/root/.ssh", 0o700) == nil, "mkdir /root/.ssh")
	f, err := os.OpenFile("/root/.ssh/authorized_keys", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	expect(err == nil, "authorized_keys: %v", err)
	_, err = f.Write(pub)
	expect(err == nil && f.Close() == nil, "write authorized_keys: %v", err)
}

// Resetting another person's two-step sign-in signs them out, and they sign in with the password alone.
func resetTwoStep(c *client, siteID int64) {
	u, id, pw := roleAccount(c, "reset", "admin", siteID)
	code, err := c.do("POST", fmt.Sprintf("/api/v1/users/%d/reset-totp", id), nil, nil)
	expect(err == nil && code < 300, "reset two-step sign-in: %d %v", code, err)
	code, _ = u.do("GET", "/api/v1/sites", nil, &map[string]any{})
	expect(code == 401, "still signed in after the two-step reset: %d", code)
	var login map[string]any
	code, err = u.do("POST", "/api/v1/auth/login", map[string]string{"email": "reset-admin@ci.example.com", "password": pw}, &login)
	expect(err == nil && code == 200 && login["mfa_required"] == nil, "sign in after the reset: %d %v %v", code, err, login)
	fmt.Println("ok: another admin's two-step sign-in reset")
}
