package main

import (
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
)

// raw sends a non-JSON request (uploads, downloads) with the session.
func (c *client) raw(method, path string, body io.Reader, contentType string) (int, []byte, error) {
	req, _ := http.NewRequest(method, c.st.Base+path, body)
	req.Header.Set("Origin", c.st.Base)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Cookie", "__Host-skp_session="+c.st.Cookie)
	if method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", c.st.CSRF)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

// databases creates a database with a user, imports gzip SQL and exports it.
func databases(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	base := fmt.Sprintf("/api/v1/sites/%d", s.ID)
	var created struct{ Name, User, Password string }
	code, err := c.do("POST", base+"/databases", map[string]string{"name": "app", "user": "app"}, &created)
	expect(err == nil && code == 201 && created.Password != "", "create database: %d %v %+v", code, err, created)

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	io.WriteString(zw, "CREATE TABLE notes (id INT PRIMARY KEY, body TEXT);\nINSERT INTO notes VALUES (1, 'imported over the panel');\n")
	zw.Close()
	code, body, err := c.raw("POST", base+"/databases/"+created.Name+"/import", &gz, "application/octet-stream")
	expect(err == nil && code == 200, "import: %d %s %v", code, body, err)
	code, body, _ = c.raw("POST", base+"/databases/"+created.Name+"/import", strings.NewReader("CREATE DATABASE evil;"), "application/octet-stream")
	expect(code >= 400, "import that creates a database was accepted: %d %s", code, body)

	var list struct {
		DBs []struct {
			Name   string
			Tables int
		}
		Users []struct {
			Name string
			DBs  []string
		}
	}
	code, err = c.do("GET", base+"/databases", nil, &list)
	expect(err == nil && code == 200 && len(list.DBs) == 1 && list.DBs[0].Tables == 1 && len(list.Users) == 1, "list: %d %+v", code, list)

	code, body, err = c.raw("GET", base+"/databases/"+created.Name+"/export", nil, "")
	expect(err == nil && code == 200, "export: %d %v", code, err)
	zr, err := gzip.NewReader(bytes.NewReader(body))
	expect(err == nil, "export is not gzip: %v", err)
	dump, _ := io.ReadAll(zr)
	expect(strings.Contains(string(dump), "imported over the panel"), "export lacks the imported row")
	os.WriteFile("/tmp/skpanel-it-db.txt", []byte(created.Name+" "+created.User+" "+created.Password+"\n"), 0o600)
	fmt.Printf("ok: database %s with user %s; gzip import, rejected escape import, export round trip\n", created.Name, created.User)
	return nil
}

// cronJobs adds a job, checks the crontab via run-now and removes it.
func cronJobs(c *client, domain string) error {
	s := findSite(c, domain)
	base := fmt.Sprintf("/api/v1/sites/%d", s.ID)
	var add struct{ ID int64 }
	code, err := c.do("POST", base+"/cron", map[string]any{"label": "CI", "schedule": "*/5 * * * *", "command": "echo cron-ok $(id -un)", "enabled": true}, &add)
	expect(err == nil && code == 201 && add.ID > 0, "add cron: %d %v", code, err)
	var run struct {
		Output   string `json:"output"`
		ExitCode int    `json:"exit_code"`
	}
	code, err = c.do("POST", fmt.Sprintf("%s/cron/%d/run", base, add.ID), nil, &run)
	expect(err == nil && code == 200 && run.ExitCode == 0 && strings.Contains(run.Output, "cron-ok s_"), "run now: %d %+v", code, run)
	var e map[string]any
	code, _ = c.do("POST", base+"/cron", map[string]any{"schedule": "* * *", "command": "x", "enabled": true}, &e)
	expect(code == 422, "bad schedule accepted: %d", code)
	fmt.Printf("ok: cron job %d installed and run as the site user\n", add.ID)
	return nil
}

// files uploads, edits, extracts and downloads through the file manager.
func files(c *client, domain string) error {
	s := findSite(c, domain)
	base := fmt.Sprintf("/api/v1/sites/%d", s.ID)
	code, body, err := c.raw("POST", base+"/files/upload?path="+url.QueryEscape("public/info.php"), strings.NewReader("<?php echo 'files-ok';"), "application/octet-stream")
	expect(err == nil && code == 200, "upload: %d %s %v", code, body, err)
	var content struct {
		Content string `json:"content"`
		Mtime   string `json:"mtime"`
	}
	code, err = c.do("GET", base+"/files/content?path=public/info.php", nil, &content)
	expect(err == nil && code == 200 && strings.Contains(content.Content, "files-ok"), "read: %d %+v", code, content)
	var saved map[string]any
	code, err = c.do("PUT", base+"/files/content", map[string]string{"path": "public/info.php", "content": "<?php echo 'edited-ok';", "expect_mtime": content.Mtime}, &saved)
	expect(err == nil && code == 200, "save: %d %v %v", code, err, saved)
	code, _ = c.do("PUT", base+"/files/content", map[string]string{"path": "public/info.php", "content": "stale", "expect_mtime": content.Mtime}, &saved)
	expect(code == 409, "stale save not detected: %d", code)
	var op map[string]any
	code, err = c.do("POST", base+"/files/op", map[string]any{"op": "compress", "paths": []string{"public/info.php"}, "to": "public/b.zip"}, &op)
	expect(err == nil && code == 200, "compress: %d %v", code, err)
	code, err = c.do("POST", base+"/files/op", map[string]any{"op": "extract", "path": "public/b.zip", "to": "public/unz"}, &op)
	expect(err == nil && code == 200, "extract: %d %v", code, err)
	code, err = c.do("POST", base+"/files/op", map[string]any{"op": "rename", "path": "public/unz/info.php", "to": "../../../etc/passwd-panel"}, &op)
	expect(code != 200 || !fileExists("/etc/passwd-panel"), "rename escaped the site")
	code, body, _ = c.raw("GET", base+"/files/download?path=public/unz/info.php", nil, "")
	expect(code == 200 && strings.Contains(string(body), "edited-ok"), "download: %d %s", code, body)
	var list struct{ Entries []struct{ Name string } }
	code, _ = c.do("GET", base+"/files?path=../../etc", nil, &list)
	for _, e := range list.Entries {
		expect(e.Name != "shadow" && e.Name != "passwd", "listing escaped the site home")
	}
	fmt.Println("ok: files uploaded, edited with conflict check, compressed, extracted, downloaded; no escapes")
	return nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// sshAccess adds a new key and switches the site to SFTP; the private key
// is written to keyPath for the shell test.
func sshAccess(c *client, domain, keyPath string) error {
	s := findSite(c, domain)
	base := fmt.Sprintf("/api/v1/sites/%d", s.ID)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(priv, "")
	expect(os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600) == nil, "write key")
	sp, _ := ssh.NewPublicKey(pub)
	var key map[string]any
	code, err := c.do("POST", base+"/ssh/keys", map[string]string{"label": "CI", "key": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " ci@runner"}, &key)
	expect(err == nil && code == 201, "add key: %d %v %v", code, err, key)
	var res map[string]string
	code, err = c.do("PUT", base+"/ssh", map[string]any{"mode": "sftp", "password_enabled": false}, &res)
	expect(err == nil && code == 200, "set sftp: %d %v", code, err)
	fmt.Println("ok: SFTP access with a key for", s.Slug)
	return nil
}

// roles creates a site manager for the site and checks what it can reach.
func roles(c *client, domain string) error {
	s := findSite(c, domain)
	var created struct{ Password string }
	code, err := c.do("POST", "/api/v1/users", map[string]any{"email": "manager@ci.example.com", "role": "site_manager", "site_ids": []int64{s.ID}}, &created)
	expect(err == nil && code == 201 && created.Password != "", "create user: %d %v", code, err)
	m := &client{st: &state{Base: c.st.Base}, http: c.http}
	var lr map[string]any
	code, err = m.do("POST", "/api/v1/auth/login", map[string]string{"email": "manager@ci.example.com", "password": created.Password}, &lr)
	expect(err == nil && code == 200 && m.st.Cookie != "", "manager login: %d %v", code, err)
	var e map[string]any
	code, _ = m.do("GET", "/api/v1/sites", nil, &e)
	expect(code == 403, "temporary password allowed access: %d", code)
	code, _ = m.do("POST", "/api/v1/account/password", map[string]string{"current_password": created.Password, "new_password": "manager-own-passphrase-9"}, nil)
	expect(code == 204, "change password: %d", code)
	var list struct{ Sites []struct{ ID int64 } }
	code, _ = m.do("GET", "/api/v1/sites", nil, &list)
	expect(code == 200 && len(list.Sites) == 1, "manager sites: %d %+v", code, list)
	code, _ = m.do("GET", "/api/v1/system/info", nil, &e)
	expect(code == 403, "manager reached server info: %d", code)
	code, _ = m.do("GET", fmt.Sprintf("/api/v1/sites/%d/files?path=public", s.ID), nil, &e)
	expect(code == 200, "manager file list: %d", code)
	fmt.Println("ok: site manager limited to its site after replacing its temporary password")
	return nil
}
