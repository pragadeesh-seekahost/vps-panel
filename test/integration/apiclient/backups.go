package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func mariadb(db, sql string) string {
	out, err := exec.Command("mariadb", "--protocol=socket", "-uroot", "-N", "-B", db, "-e", sql).CombinedOutput()
	expect(err == nil, "mariadb %q: %v\n%s", sql, err, out)
	return strings.TrimSpace(string(out))
}

// backups backs everything up to a local repository, damages the site's
// files and database, and restores them: everything, then one file.
func backups(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	db := s.Slug + "_wp"
	pub := filepath.Join("/home", "s_"+s.Slug, "public")

	var created struct {
		Destination struct {
			ID int64 `json:"id"`
		} `json:"destination"`
		Password string `json:"password"`
		Created  bool   `json:"created"`
	}
	var bad map[string]any
	code, _ := c.do("POST", "/api/v1/backups/destinations", map[string]any{"name": "Bad", "kind": "local", "path": "/etc/backups"}, &bad)
	expect(code == 400, "a repository in /etc accepted: %d", code)
	code, err := c.do("POST", "/api/v1/backups/destinations", map[string]any{"name": "This server", "kind": "local", "path": "/var/backups/skpanel-ci"}, &created)
	expect(err == nil && code == 201 && created.Created && len(created.Password) == 32, "destination: %d %v %+v", code, err, created)
	dest := created.Destination.ID
	_, err = os.Stat("/var/backups/skpanel-ci/config")
	expect(err == nil, "no restic repository was created")
	expect(fileExists("/usr/local/lib/skpanel/restic-0.18.1"), "pinned restic not installed")

	var plan struct {
		ID int64 `json:"id"`
	}
	code, err = c.do("POST", "/api/v1/backups/plans", map[string]any{
		"name": "Nightly", "destination_id": dest, "all_sites": true, "site_ids": []int64{}, "include_system": true,
		"frequency": "daily", "weekday": 0, "hour": 3, "keep_daily": 7, "keep_weekly": 4, "keep_monthly": 6, "enabled": true,
	}, &plan)
	expect(err == nil && code == 201, "plan: %d %v", code, err)

	// Known state, backed up.
	mariadb(db, "CREATE TABLE IF NOT EXISTS ci_backup (v VARCHAR(20)); DELETE FROM ci_backup; INSERT INTO ci_backup VALUES ('before');")
	writeAs(s.Slug, filepath.Join(pub, "ci-backup.txt"), "version 1")
	var started struct {
		Job job `json:"job"`
	}
	code, err = c.do("POST", fmt.Sprintf("/api/v1/backups/plans/%d/run", plan.ID), nil, &started)
	expect(err == nil && code == 202, "run plan: %d %v", code, err)
	j := waitJob(c, started.Job.ID, 20*time.Minute)
	expect(strings.Contains(j.Log, "Snapshot "), "no snapshot in the log:\n%s", j.Log)

	var snaps struct {
		Snapshots []struct {
			ID     string `json:"id"`
			Site   string `json:"site"`
			SiteID int64  `json:"site_id"`
			System bool   `json:"system"`
			Files  int64  `json:"files"`
		} `json:"snapshots"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/backups/destinations/%d/snapshots", dest), nil, &snaps)
	expect(err == nil && code == 200, "snapshots: %d %v", code, err)
	var siteSnap string
	system := false
	for _, sn := range snaps.Snapshots {
		if sn.SiteID == s.ID {
			siteSnap = sn.ID
			expect(sn.Files > 0, "snapshot without a file count: %+v", sn)
		}
		system = system || sn.System
	}
	expect(siteSnap != "" && system, "site and system snapshots missing: %+v", snaps.Snapshots)

	var browse struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
		Databases []string `json:"databases"`
	}
	code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/backups/browse?destination=%d&snapshot=%s&path=", s.ID, dest, siteSnap), nil, &browse)
	expect(err == nil && code == 200 && slices.Contains(browse.Databases, db), "browse: %d %v %+v", code, err, browse)
	foundFile := false
	for _, e := range browse.Entries {
		foundFile = foundFile || e.Name == "ci-backup.txt"
	}
	expect(foundFile, "ci-backup.txt not in the snapshot: %+v", browse.Entries)

	// Damage, then restore everything.
	mariadb(db, "UPDATE ci_backup SET v = 'after';")
	writeAs(s.Slug, filepath.Join(pub, "ci-backup.txt"), "version 2")
	writeAs(s.Slug, filepath.Join(pub, "ci-added-later.txt"), "new")
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", s.ID), map[string]any{
		"destination_id": dest, "snapshot": siteSnap, "files": true, "paths": []string{}, "dbs": []string{db},
	}, &started)
	expect(err == nil && code == 202, "restore: %d %v", code, err)
	j = waitJob(c, started.Job.ID, 20*time.Minute)
	expect(strings.Contains(j.Log, "Safety snapshot"), "no safety backup:\n%s", j.Log)
	expect(readFile(filepath.Join(pub, "ci-backup.txt")) == "version 1", "file not restored")
	expect(!fileExists(filepath.Join(pub, "ci-added-later.txt")), "a file added after the backup survived a full restore")
	expect(mariadb(db, "SELECT v FROM ci_backup") == "before", "database not restored")
	expect(owner(filepath.Join(pub, "ci-backup.txt")) == "s_"+s.Slug, "restored file not owned by the site user")
	left, _ := filepath.Glob(filepath.Join("/home", "s_"+s.Slug, ".skpanel-restore-*"))
	expect(len(left) == 0, "restore staging left behind: %v", left)

	// One file.
	writeAs(s.Slug, filepath.Join(pub, "ci-backup.txt"), "version 3")
	code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", s.ID), map[string]any{
		"destination_id": dest, "snapshot": siteSnap[:8], "files": true, "paths": []string{"ci-backup.txt"}, "dbs": []string{},
	}, &started)
	expect(err == nil && code == 202, "restore one file: %d %v", code, err)
	waitJob(c, started.Job.ID, 20*time.Minute)
	expect(readFile(filepath.Join(pub, "ci-backup.txt")) == "version 1", "single file not restored")
	code, _ = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", s.ID), map[string]any{
		"destination_id": dest, "snapshot": siteSnap, "files": true, "paths": []string{"../../etc/shadow"}, "dbs": []string{},
	}, &bad)
	expect(code == 422, "path escape accepted: %d", code)

	code, err = c.do("POST", fmt.Sprintf("/api/v1/backups/destinations/%d/check", dest), nil, &started)
	expect(err == nil && code == 202, "check: %d %v", code, err)
	waitJob(c, started.Job.ID, 20*time.Minute)

	var pw struct{ Password string }
	code, err = c.do("POST", fmt.Sprintf("/api/v1/backups/destinations/%d/password", dest), nil, &pw)
	expect(err == nil && code == 200 && pw.Password == created.Password, "password: %d %v", code, err)
	cmd := exec.Command("/usr/local/lib/skpanel/restic-0.18.1", "--repo", "/var/backups/skpanel-ci", "snapshots", "--tag", "site:"+s.Slug)
	cmd.Env = []string{"RESTIC_PASSWORD=" + pw.Password, "HOME=/root"}
	out, err := cmd.CombinedOutput()
	expect(err == nil && strings.Contains(string(out), "snapshots"), "the repository does not open with its password: %v\n%s", err, out)
	fmt.Println("ok: backups of every site and the panel; full and single-file restore with databases; safety backup; check")
	return nil
}

func readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func owner(p string) string {
	out, _ := exec.Command("stat", "-c", "%U", p).Output()
	return strings.TrimSpace(string(out))
}

func writeAs(slug, p, body string) {
	expect(os.WriteFile(p, []byte(body), 0o644) == nil, "write %s", p)
	out, err := exec.Command("chown", "s_"+slug+":s_"+slug, p).CombinedOutput()
	expect(err == nil, "chown %s: %s", p, out)
}

// remoteBackups backs a site up to an S3-compatible server and over SFTP,
// and restores a file from each. run.sh starts the S3 server (trusted by
// the system) and creates the SFTP account.
func remoteBackups(c *client, domain, sftpUser string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	pub := filepath.Join("/home", "s_"+s.Slug, "public")

	// The SFTP account accepts the panel's backup key.
	var key struct {
		PublicKey string `json:"public_key"`
	}
	code, err := c.do("GET", "/api/v1/backups/ssh-key", nil, &key)
	expect(err == nil && code == 200 && strings.HasPrefix(key.PublicKey, "ssh-ed25519 "), "backup key: %d %v", code, err)
	home := filepath.Join("/home", sftpUser)
	expect(os.MkdirAll(filepath.Join(home, ".ssh"), 0o700) == nil, "ssh dir")
	expect(os.WriteFile(filepath.Join(home, ".ssh", "authorized_keys"), []byte(key.PublicKey+"\n"), 0o600) == nil, "authorized_keys")
	out, err := exec.Command("chown", "-R", sftpUser+":"+sftpUser, filepath.Join(home, ".ssh")).CombinedOutput()
	expect(err == nil, "chown: %s", out)

	var bad map[string]any
	code, _ = c.do("POST", "/api/v1/backups/destinations", map[string]any{"name": "Wrong user", "kind": "sftp", "host": "127.0.0.1", "port": 22, "user": "root-nobody", "path": "repo"}, &bad)
	expect(code >= 400, "an SFTP destination without access was saved: %d", code)

	dests := []map[string]any{
		{"name": "Test S3", "kind": "s3", "endpoint": "https://localhost:9000/", "bucket": "skpanel-ci", "path": "server1", "access_key": "testkey", "secret_key": "testsecret123"},
		{"name": "Test SFTP", "kind": "sftp", "host": "127.0.0.1", "port": 22, "user": sftpUser, "path": "repo"},
	}
	for i, d := range dests {
		var created struct {
			Destination struct {
				ID      int64  `json:"id"`
				Summary string `json:"summary"`
			} `json:"destination"`
		}
		code, err := c.do("POST", "/api/v1/backups/destinations", d, &created)
		expect(err == nil && code == 201, "%s: %d %v %+v", d["name"], code, err, bad)
		dest := created.Destination.ID
		if d["kind"] == "sftp" {
			expect(fileExists(filepath.Join(home, "repo", "config")), "no repository on the SFTP account")
		}

		body := fmt.Sprintf("remote %d", i)
		writeAs(s.Slug, filepath.Join(pub, "ci-remote.txt"), body)
		var started struct {
			Job job `json:"job"`
		}
		code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups", s.ID), map[string]any{"destination_id": dest}, &started)
		expect(err == nil && code == 202, "%s backup: %d %v", d["name"], code, err)
		waitJob(c, started.Job.ID, 20*time.Minute)

		var snaps struct {
			Snapshots []struct {
				ID string `json:"id"`
			} `json:"snapshots"`
		}
		code, err = c.do("GET", fmt.Sprintf("/api/v1/sites/%d/backups?destination=%d", s.ID, dest), nil, &snaps)
		expect(err == nil && code == 200 && len(snaps.Snapshots) == 1, "%s snapshots: %d %v %+v", d["name"], code, err, snaps)

		writeAs(s.Slug, filepath.Join(pub, "ci-remote.txt"), "changed")
		code, err = c.do("POST", fmt.Sprintf("/api/v1/sites/%d/backups/restore", s.ID), map[string]any{
			"destination_id": dest, "snapshot": snaps.Snapshots[0].ID, "files": true, "paths": []string{"ci-remote.txt"}, "dbs": []string{},
		}, &started)
		expect(err == nil && code == 202, "%s restore: %d %v", d["name"], code, err)
		waitJob(c, started.Job.ID, 20*time.Minute)
		expect(readFile(filepath.Join(pub, "ci-remote.txt")) == body, "%s: file not restored", d["name"])

		code, err = c.do("POST", fmt.Sprintf("/api/v1/backups/destinations/%d/check", dest), nil, &started)
		expect(err == nil && code == 202, "%s check: %d %v", d["name"], code, err)
		waitJob(c, started.Job.ID, 20*time.Minute)
		fmt.Printf("ok: backup, restore and check through %s (%s)\n", d["name"], created.Destination.Summary)
	}
	return nil
}
