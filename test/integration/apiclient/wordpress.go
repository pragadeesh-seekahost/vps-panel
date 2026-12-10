package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

type wpStatus struct {
	Installed   bool   `json:"installed"`
	Managed     bool   `json:"managed"`
	Version     string `json:"version"`
	URL         string `json:"url"`
	Maintenance bool   `json:"maintenance"`
	Plugins     []struct {
		Name string `json:"name"`
	} `json:"plugins"`
	Themes []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"themes"`
}

func wordpress(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	base := fmt.Sprintf("/api/v1/sites/%d/wordpress", s.ID)
	st := installWordPress(c, base)
	browser := wpOneClickSignIn(c, base)

	var integ struct {
		Core struct {
			OK      bool     `json:"ok"`
			Changed []string `json:"changed"`
		} `json:"core"`
		Summary string `json:"summary"`
	}
	code, err := c.do("POST", base+"/verify", nil, &integ)
	expect(err == nil && code == 200 && integ.Core.OK, "verify: %d %v %+v", code, err, integ)
	var pw struct{ User, Password string }
	code, err = c.do("POST", base+"/reset-password", nil, &pw)
	expect(err == nil && code == 200 && pw.User == "cimanager" && pw.Password != "", "reset password: %d %v %+v", code, err, pw)

	code, _ = c.do("PUT", base+"/settings", map[string]any{"maintenance": true}, nil)
	expect(code == 204, "maintenance on: %d", code)
	resp, err := browser.Get(st.URL + "/")
	expect(err == nil && resp.StatusCode == 503, "maintenance mode not shown to visitors: %v %d", err, resp.StatusCode)
	resp.Body.Close()
	code, _ = c.do("PUT", base+"/settings", map[string]any{"maintenance": false, "plugin_auto_updates": true}, nil)
	expect(code == 204, "maintenance off: %d", code)

	runJob(c, "POST", base+"/update", map[string]any{"plugins": []string{"*"}, "themes": []string{"*"}})
	cron, _ := listCron(c, s.ID)
	expect(strings.Contains(cron, "php wp-cron.php"), "WordPress cron job missing: %s", cron)
	fmt.Printf("ok: WordPress %s installed at %s; one-time sign-in, checksums, password reset, maintenance mode, updates\n", st.Version, st.URL)
	return nil
}

func installWordPress(c *client, base string) wpStatus {
	var e map[string]any
	code, _ := c.do("POST", base+"/install", map[string]any{"title": "CI shop", "admin_user": "admin", "admin_email": "owner@ci.example.com"}, &e)
	expect(code == 422, "username admin accepted: %d", code)
	var started struct {
		Job           job    `json:"job"`
		AdminUser     string `json:"admin_user"`
		AdminPassword string `json:"admin_password"`
	}
	code, err := c.do("POST", base+"/install", map[string]any{"title": "CI shop", "admin_user": "cimanager", "admin_email": "owner@ci.example.com", "locale": "en_US", "replace": true}, &started)
	expect(err == nil && code == 202 && len(started.AdminPassword) >= 20, "install: %d %v %+v", code, err, started)
	j := waitJob(c, started.Job.ID, 10*time.Minute)
	expect(strings.Contains(j.Log, "official WordPress file") || strings.Contains(j.Log, "official checksums"), "install log lacks the checksum check:\n%s", j.Log)
	var st wpStatus
	code, err = c.do("GET", base, nil, &st)
	expect(err == nil && code == 200 && st.Installed && st.Managed && st.Version != "" && strings.HasPrefix(st.URL, "https://"), "status: %d %+v", code, st)
	return st
}

func wpOneClickSignIn(c *client, base string) *http.Client {
	var link struct{ URL string }
	code, err := c.do("POST", base+"/login", nil, &link)
	expect(err == nil && code == 200 && strings.Contains(link.URL, "skpanel_login="), "login link: %d %v", code, err)
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, Proxy: nil}} //nolint:gosec // local test CA
	resp, err := browser.Get(link.URL)
	expect(err == nil, "follow login link: %v", err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	expect(resp.StatusCode == 200 && strings.Contains(resp.Request.URL.Path, "/wp-admin") && strings.Contains(string(body), "Dashboard"), "login link did not reach wp-admin: %d %s", resp.StatusCode, resp.Request.URL)
	resp, err = (&http.Client{Timeout: 30 * time.Second, Transport: browser.Transport}).Get(link.URL)
	expect(err == nil && resp.StatusCode == 403, "login link worked twice: %v %d", err, resp.StatusCode)
	resp.Body.Close()
	return browser
}

func listCron(c *client, siteID int64) (string, error) {
	var r struct {
		Jobs []struct {
			Command string `json:"command"`
		} `json:"jobs"`
	}
	_, err := c.do("GET", fmt.Sprintf("/api/v1/sites/%d/cron", siteID), nil, &r)
	var cmds []string
	for _, j := range r.Jobs {
		cmds = append(cmds, j.Command)
	}
	return strings.Join(cmds, "; "), err
}

// Removing WordPress deletes its files and database but keeps the site, and is refused once WordPress is gone.
func removeWordPress(c *client, s site) {
	base := fmt.Sprintf("/api/v1/sites/%d/wordpress", s.ID)
	db := wordPressDatabase(c, s)
	code, err := c.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password}, nil)
	expect(err == nil && code == 200, "confirm password: %d %v", code, err)
	var e map[string]any
	code, _ = c.do("POST", base+"/uninstall", map[string]string{"confirm": "not-" + s.Domain}, &e)
	expect(code == 422, "removal with the wrong domain typed: %d %v", code, e)
	runJob(c, "POST", base+"/uninstall", map[string]string{"confirm": s.Domain})

	var st wpStatus
	code, err = c.do("GET", base, nil, &st)
	expect(err == nil && code == 200 && !st.Installed && !st.Managed, "status after removal: %d %v %+v", code, err, st)
	var dbs struct {
		DBs []struct {
			Name string `json:"name"`
		} `json:"dbs"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/databases", s.ID), nil, &dbs)
	expect(err == nil && code == 200, "databases: %d %v", code, err)
	for _, d := range dbs.DBs {
		expect(d.Name != db, "the WordPress database %s is still there", db)
	}
	var list struct{ Entries []struct{ Name string } }
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/files?path=public", s.ID), nil, &list)
	expect(err == nil && code == 200, "public folder: %d %v", code, err)
	for _, f := range list.Entries {
		expect(f.Name == ".well-known", "left in the public folder after removal: %s", f.Name)
	}
	code, _ = c.do("POST", base+"/uninstall", map[string]string{"confirm": s.Domain}, &e)
	expect(code == 422, "second removal: %d %v", code, e)
	writeSiteFile(c, s.ID, "public/v.php", "<?php echo 'php=' . PHP_MAJOR_VERSION . '.' . PHP_MINOR_VERSION;")
	expectPage("https://"+s.Domain+"/v.php", "php="+s.PHP)
}
