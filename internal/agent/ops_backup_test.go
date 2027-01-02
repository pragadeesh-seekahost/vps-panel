//go:build linux

package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestValidRepo(t *testing.T) {
	pw := "0123456789abcdef0123"
	ok := []agentproto.BackupRepo{
		{Kind: "local", Path: "/var/backups/skpanel", Password: pw},
		{Kind: "local", Path: "/mnt/backup/server1", Password: pw},
		{Kind: "s3", Endpoint: "s3.eu-central-1.amazonaws.com", Bucket: "my-backups", Path: "server1", Region: "eu-central-1", AccessKey: "AKIAEXAMPLE", SecretKey: "secretsecret", Password: pw},
		{Kind: "s3", Endpoint: "minio.example.com:9000", Bucket: "bkp", AccessKey: "key", SecretKey: "secretsecret", Password: pw},
		{Kind: "sftp", Host: "backup.example.com", Port: 23, User: "u123", Path: "/backups/server1", Password: pw},
		{Kind: "sftp", Host: "2001:db8::1", User: "u", Path: "restic", Password: pw},
	}
	for _, r := range ok {
		if err := validRepo(r); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
	}
	bad := []agentproto.BackupRepo{
		{Kind: "local", Path: "/var/backups/skpanel", Password: "short"},
		{Kind: "local", Path: "var/backups", Password: pw},
		{Kind: "local", Path: "/", Password: pw},
		{Kind: "local", Path: "/home/s_shop/bk", Password: pw},
		{Kind: "local", Path: "/etc/x", Password: pw},
		{Kind: "local", Path: "/var/lib/skpanel/bk", Password: pw},
		{Kind: "local", Path: "/var/backups/../etc", Password: pw},
		{Kind: "s3", Endpoint: "https://s3.amazonaws.com", Bucket: "b-1", AccessKey: "k", SecretKey: "secretsecret", Password: pw},
		{Kind: "s3", Endpoint: "s3.amazonaws.com", Bucket: "B", AccessKey: "key", SecretKey: "secretsecret", Password: pw},
		{Kind: "s3", Endpoint: "s3.amazonaws.com", Bucket: "bucket", AccessKey: "key", SecretKey: "", Password: pw},
		{Kind: "sftp", Host: "-oProxyCommand=x", User: "u", Path: "/b", Password: pw},
		{Kind: "sftp", Host: "h", User: "u;x", Path: "/b", Password: pw},
		{Kind: "sftp", Host: "h", User: "u", Path: "/b/../../etc", Password: pw},
		{Kind: "sftp", Host: "h", User: "u", Password: pw},
		{Kind: "ftp", Path: "/x", Password: pw},
	}
	for _, r := range bad {
		if validRepo(r) == nil {
			t.Errorf("%+v: accepted", r)
		}
	}
	if _, err := relInPublic("../etc"); err == nil {
		t.Error("escape accepted")
	}
	if c, err := relInPublic("wp-content/uploads/"); err != nil || c != "wp-content/uploads" {
		t.Errorf("relInPublic: %q %v", c, err)
	}
	b := &BackupOps{Stack: &WebStack{OS: testOS}}
	repo, opts, env := b.repoArgs(agentproto.BackupRepo{Kind: "sftp", Host: "2001:db8::1", Port: 23, User: "u", Path: "/srv/bk", Password: pw})
	if repo != "sftp://u@[2001:db8::1]:23//srv/bk" || len(opts) != 2 || !strings.Contains(opts[1], "BatchMode=yes") || env[0] != "RESTIC_PASSWORD="+pw {
		t.Fatalf("sftp args: %s %v %v", repo, opts, env)
	}
	repo, _, env = b.repoArgs(agentproto.BackupRepo{Kind: "s3", Endpoint: "s3.amazonaws.com", Bucket: "bk", Path: "/srv1/", AccessKey: "AK", SecretKey: "SK", Password: pw})
	if repo != "s3:https://s3.amazonaws.com/bk/srv1" || !slices.Contains(env, "AWS_ACCESS_KEY_ID=AK") || !slices.Contains(env, "AWS_SECRET_ACCESS_KEY=SK") {
		t.Fatalf("s3 args: %s %v", repo, env)
	}
}

func TestParseBackupJSON(t *testing.T) {
	out := `{"message_type":"status","percent_done":0.5}
{"message_type":"error","error":{"message":"permission denied"},"during":"archival","item":"/home/s_shop/public/secret"}
{"message_type":"summary","files_new":3,"data_added":1234,"total_files_processed":10,"total_bytes_processed":5000,"snapshot_id":"abcdef0123456789"}
`
	sum, warns := ParseBackupJSON([]byte(out))
	if sum.SnapshotID != "abcdef0123456789" || sum.DataAdded != 1234 || sum.TotalFiles != 10 || sum.TotalBytes != 5000 {
		t.Fatalf("%+v", sum)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "permission denied") {
		t.Fatalf("%v", warns)
	}
}

func TestBackupRestoreWithRestic(t *testing.T) {
	bin, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("restic is not installed")
	}
	ws, fsys := newTestStack(t)
	fsys.users["s_shop"] = true
	fsys.users["s_blog"] = true
	pub := filepath.Join(ws.Root, "home/s_shop/public")
	mustWrite(t, filepath.Join(pub, "index.php"), "v1")
	mustWrite(t, filepath.Join(pub, "wp/a.txt"), "a")
	mustWrite(t, filepath.Join(ws.Root, "home/s_shop/tmp/skip.txt"), "temporary")
	mustWrite(t, filepath.Join(ws.Root, "home/s_blog/public/blog.txt"), "blog secret")
	mustWrite(t, filepath.Join(ws.Root, "etc/skpanel/config.toml"), "listen = ':8443'")
	b := &BackupOps{Stack: ws, Files: &FileOps{Stack: ws, Spawn: inProcess}, DB: &DBOps{Stack: ws}, StateDir: "/var/lib/skpanel", Restic: bin}
	ctx := context.Background()
	repo := agentproto.BackupRepo{Kind: "local", Path: "/var/backups/skpanel", Password: "correct horse battery staple"}

	if err := b.Init(ctx, agentproto.BackupInitParams{Repo: repo}); err != nil {
		t.Fatalf("init: %v", err)
	}
	fresh := repo
	fresh.Password = "a new password for new backups"
	var ae *agentproto.Error
	if err := b.Init(ctx, agentproto.BackupInitParams{Repo: fresh}); !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict || !strings.Contains(ae.Message, "already holds backups") {
		t.Fatalf("new backups where some already are: %v", err)
	}
	if err := b.Init(ctx, agentproto.BackupInitParams{Repo: repo, Connect: true}); err != nil {
		t.Fatalf("connecting with the right password: %v", err)
	}
	if err := b.Init(ctx, agentproto.BackupInitParams{Repo: fresh, Connect: true}); !errors.As(err, &ae) || !strings.Contains(ae.Message, "password is wrong") {
		t.Fatalf("connecting with a wrong password: %v", err)
	}
	empty := repo
	empty.Path = "/var/backups/nothing-here"
	if err := b.Init(ctx, agentproto.BackupInitParams{Repo: empty, Connect: true}); !errors.As(err, &ae) || !strings.Contains(ae.Message, "no backup repository") {
		t.Fatalf("connecting where there are no backups: %v", err)
	}

	snap1, err := b.Run(ctx, agentproto.BackupRunParams{Repo: repo, Slug: "shop"})
	if err != nil || snap1.SnapshotID == "" || snap1.Files < 2 {
		t.Fatalf("backup: %+v %v", snap1, err)
	}
	blogSnap, err := b.Run(ctx, agentproto.BackupRunParams{Repo: repo, Slug: "blog"})
	if err != nil {
		t.Fatal(err)
	}
	sys, err := b.Run(ctx, agentproto.BackupRunParams{Repo: repo, System: true})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := b.Stats(ctx, repo); err != nil || st.Snapshots != 3 || st.Bytes <= 0 {
		t.Fatalf("stats: %+v %v", st, err)
	}

	mustWrite(t, filepath.Join(pub, "index.php"), "v2")
	mustWrite(t, filepath.Join(pub, "new.txt"), "new")
	if err := os.RemoveAll(filepath.Join(pub, "wp")); err != nil {
		t.Fatal(err)
	}

	list, err := b.Snapshots(ctx, agentproto.BackupSnapshotsParams{Repo: repo, Tag: "site:shop"})
	if err != nil || len(list.Snapshots) != 1 || !slices.Contains(list.Snapshots[0].Tags, "skpanel") {
		t.Fatalf("snapshots: %+v %v", list, err)
	}
	all, _ := b.Snapshots(ctx, agentproto.BackupSnapshotsParams{Repo: repo})
	if len(all.Snapshots) != 3 || !slices.ContainsFunc(all.Snapshots, func(s agentproto.BackupSnapshot) bool {
		return strings.HasPrefix(s.ID, sys.SnapshotID[:8]) && slices.Contains(s.Tags, "system")
	}) {
		t.Fatalf("all snapshots: %+v", all)
	}

	ls, err := b.Ls(ctx, agentproto.BackupLsParams{Repo: repo, Snapshot: snap1.SnapshotID, Slug: "shop"})
	if err != nil || len(ls.Entries) != 2 || ls.Entries[0].Name != "wp" || ls.Entries[0].Type != "dir" || ls.Entries[1].Name != "index.php" {
		t.Fatalf("ls: %+v %v", ls, err)
	}
	ls, err = b.Ls(ctx, agentproto.BackupLsParams{Repo: repo, Snapshot: snap1.SnapshotID, Slug: "shop", Path: "wp"})
	if err != nil || len(ls.Entries) != 1 || ls.Entries[0].Name != "a.txt" {
		t.Fatalf("ls wp: %+v %v", ls, err)
	}

	if _, err := b.Restore(ctx, agentproto.BackupRestoreParams{Repo: repo, Snapshot: blogSnap.SnapshotID, Slug: "shop", Files: true}); !errors.As(err, &ae) || ae.Code != agentproto.CodeNotFound {
		t.Fatalf("restoring another site's snapshot: %v", err)
	}
	if _, err := b.Ls(ctx, agentproto.BackupLsParams{Repo: repo, Snapshot: blogSnap.SnapshotID, Slug: "shop"}); err == nil {
		t.Fatal("listed another site's snapshot")
	}

	r, err := b.Restore(ctx, agentproto.BackupRestoreParams{Repo: repo, Snapshot: snap1.SnapshotID, Slug: "shop", Files: true, Paths: []string{"wp/a.txt"}})
	if err != nil || r.Files != 1 {
		t.Fatalf("restore one file: %+v %v", r, err)
	}
	expectFile(t, filepath.Join(pub, "wp/a.txt"), "a")
	expectFile(t, filepath.Join(pub, "index.php"), "v2")
	r, err = b.Restore(ctx, agentproto.BackupRestoreParams{Repo: repo, Snapshot: snap1.SnapshotID[:8], Slug: "shop", Files: true, Paths: []string{"index.php"}})
	if err != nil || r.Files != 1 {
		t.Fatalf("restore over a file: %+v %v", r, err)
	}
	expectFile(t, filepath.Join(pub, "index.php"), "v1")

	mustWrite(t, filepath.Join(pub, "index.php"), "v3")
	if _, err := b.Restore(ctx, agentproto.BackupRestoreParams{Repo: repo, Snapshot: snap1.SnapshotID, Slug: "shop", Files: true}); err != nil {
		t.Fatal(err)
	}
	expectFile(t, filepath.Join(pub, "index.php"), "v1")
	expectFile(t, filepath.Join(pub, "wp/a.txt"), "a")
	if _, err := os.Stat(filepath.Join(pub, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("file added after the backup survived a full restore")
	}
	left, _ := filepath.Glob(filepath.Join(ws.Root, "home/s_shop", restorePrefix+"*"))
	if len(left) != 0 {
		t.Fatalf("staging left behind: %v", left)
	}
	if _, err := os.Stat(filepath.Join(ws.Root, "home/s_shop/tmp/skip.txt")); err != nil {
		t.Fatal("tmp touched")
	}

	if _, err := b.Run(ctx, agentproto.BackupRunParams{Repo: repo, Slug: "shop", Tags: []string{"pre-restore"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Run(ctx, agentproto.BackupRunParams{Repo: repo, Slug: "shop"}); err != nil {
		t.Fatal(err)
	}
	fr, err := b.Forget(ctx, agentproto.BackupForgetParams{Repo: repo, Tag: "site:shop", KeepLast: 1, Prune: true})
	if err != nil || fr.Removed != 1 {
		t.Fatalf("forget: %+v %v", fr, err)
	}
	if _, err := b.Check(ctx, agentproto.BackupCheckParams{Repo: repo, ReadSubset: 10}); err != nil {
		t.Fatal(err)
	}
}

func TestCleanStaleRestores(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, restorePrefix+"aaaa/previous-public/index.php"), "old")
	mustWrite(t, filepath.Join(home, restorePrefix+"bbbb/home/x"), "junk")
	cleanStaleRestores(home)
	expectFile(t, filepath.Join(home, "public/index.php"), "old")
	if left, _ := filepath.Glob(filepath.Join(home, restorePrefix+"*")); len(left) != 0 {
		t.Fatalf("left: %v", left)
	}
	mustWrite(t, filepath.Join(home, restorePrefix+"cccc/previous-public/index.php"), "older")
	cleanStaleRestores(home)
	expectFile(t, filepath.Join(home, "public/index.php"), "old")
}

func expectFile(t *testing.T, p, want string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil || string(b) != want {
		t.Fatalf("%s: %q %v (want %q)", p, b, err, want)
	}
}

func TestPruneAfterCrashedBackup(t *testing.T) {
	bin, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("restic is not installed")
	}
	ws, fsys := newTestStack(t)
	fsys.users["s_shop"] = true
	mustWrite(t, filepath.Join(ws.Root, "home/s_shop/public/index.php"), "v1")
	b := &BackupOps{Stack: ws, Files: &FileOps{Stack: ws, Spawn: inProcess}, DB: &DBOps{Stack: ws}, StateDir: "/var/lib/skpanel", Restic: bin}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	repo := agentproto.BackupRepo{Kind: "local", Path: "/var/backups/skpanel", Password: "correct horse battery staple"}
	if err := b.Init(ctx, agentproto.BackupInitParams{Repo: repo}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Run(ctx, agentproto.BackupRunParams{Repo: repo, Slug: "shop"}); err != nil {
		t.Fatal(err)
	}

	dir := ws.path(repo.Path)
	pr, pw, _ := os.Pipe()
	cmd := exec.Command(bin, "--repo", dir, "backup", "--stdin")
	cmd.Env = append(os.Environ(), "RESTIC_PASSWORD="+repo.Password)
	cmd.Stdin = pr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for {
		if locks, _ := os.ReadDir(filepath.Join(dir, "locks")); len(locks) > 0 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("the backup never took its lock")
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	pw.Close()
	pr.Close()
	if locks, _ := os.ReadDir(filepath.Join(dir, "locks")); len(locks) == 0 {
		t.Fatal("no stale lock to test with")
	}

	if _, err := b.Forget(ctx, agentproto.BackupForgetParams{Repo: repo, Tag: "site:shop", KeepLast: 1, Prune: true}); err != nil {
		t.Fatalf("prune after a crashed backup: %v", err)
	}
	if _, err := b.Check(ctx, agentproto.BackupCheckParams{Repo: repo}); err != nil {
		t.Fatalf("check after a crashed backup: %v", err)
	}
}

func TestResticChecksum(t *testing.T) {
	w, _ := newTestStack(t)
	w.Fetch = func(context.Context, string) ([]byte, error) { return []byte("not the real restic"), nil }
	b := &BackupOps{Stack: w}
	if _, err := b.ensureRestic(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered restic accepted: %v", err)
	}
	if _, err := os.Stat(w.path(resticPath())); err == nil {
		t.Fatal("tampered restic written to disk")
	}
}
