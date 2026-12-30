package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

func fakeRelease(t *testing.T, dir, version string, extra map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	top := fmt.Sprintf("skpanel_%s_linux_amd64/", version)
	files := map[string]string{"skpanel": fmt.Sprintf("#!/bin/sh\necho 'skpanel %s (commit test, built now)'\n", version)}
	for k, v := range extra {
		files[k] = v
	}
	tw.WriteHeader(&tar.Header{Name: top, Typeflag: tar.TypeDir, Mode: 0o755})
	for name, body := range files {
		mode := int64(0o644)
		if name == "skpanel" {
			mode = 0o755
		}
		tw.WriteHeader(&tar.Header{Name: top + name, Typeflag: tar.TypeReg, Mode: mode, Size: int64(len(body))})
		tw.Write([]byte(body))
	}
	tw.Close()
	zw.Close()
	p := filepath.Join(dir, fmt.Sprintf("skpanel_%s_linux_amd64.tar.gz", version))
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

type fakeServices struct {
	activated []string
	stopped   int
}

// Like systemctl run with exec.CommandContext: nothing happens once the context is cancelled.
func (f *fakeServices) Activate(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.activated = append(f.activated, filepath.Base(dir))
	return nil
}

func (f *fakeServices) StopPanel(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.stopped++
	return nil
}

type fakeDB struct {
	backups, restores []string
}

func (f *fakeDB) Backup(_ context.Context, dst string) error {
	f.backups = append(f.backups, dst)
	return os.WriteFile(dst, []byte("db"), 0o600)
}
func (f *fakeDB) Restore(_ context.Context, src string) error {
	f.restores = append(f.restores, src)
	return nil
}

type env struct {
	t        *testing.T
	repo     string
	keys     string
	work     string
	prefix   string
	srv      *httptest.Server
	services *fakeServices
	db       *fakeDB
	broken   map[string]bool
	onHealth func(version string)
	now      time.Time
}

func newEnv(t *testing.T) *env { return newEnvAt(t, time.Now()) }

// newEnvAt sets the update server up as it was at now, which may be in the past.
func newEnvAt(t *testing.T, now time.Time) *env {
	t.Helper()
	e := &env{t: t, repo: t.TempDir(), keys: t.TempDir(), work: t.TempDir(), prefix: t.TempDir(),
		services: &fakeServices{}, db: &fakeDB{}, broken: map[string]bool{}, now: now}
	if err := release.Init(e.repo, e.keys, e.now); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(http.FileServer(http.Dir(e.repo)))
	t.Cleanup(e.srv.Close)
	cur := filepath.Join(e.prefix, "releases", "1.0.0")
	os.MkdirAll(cur, 0o755)
	os.Symlink(cur, filepath.Join(e.prefix, "current"))
	return e
}

func (e *env) publish(version string, opts ...func(*release.PublishOptions)) {
	e.t.Helper()
	o := release.PublishOptions{Channel: "stable", Version: version, Artifacts: map[string]string{"amd64": fakeRelease(e.t, e.work, version, nil)}}
	for _, f := range opts {
		f(&o)
	}
	if err := release.Publish(e.repo, e.keys, o, e.now); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) updater(current string) *Updater {
	e.t.Helper()
	root, err := release.RootJSON(e.repo)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.updaterWithRoot(current, root)
}

func (e *env) updaterWithRoot(current string, root []byte) *Updater {
	e.t.Helper()
	u, err := New(Config{
		MetadataURL: e.srv.URL + "/metadata", TargetsURL: e.srv.URL + "/targets", TrustedRoot: root,
		StateDir: filepath.Join(e.work, "state"), Prefix: e.prefix, Arch: "amd64", Channel: "stable",
		CurrentVersion: current, Services: e.services, DB: e.db, HealthTimeout: time.Second,
		Health: func(ctx context.Context, v string) error {
			if e.onHealth != nil {
				e.onHealth(v)
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if e.broken[v] {
				return errors.New("healthz: 503")
			}
			return nil
		},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return u
}

func (e *env) current() string {
	target, err := os.Readlink(filepath.Join(e.prefix, "current"))
	if err != nil {
		e.t.Fatal(err)
	}
	return filepath.Base(target)
}

func TestApplyInstallsNewRelease(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	u := e.updater("1.0.0")
	res, err := u.Check(context.Background())
	if err != nil || !res.Available || res.Latest != "1.1.0" {
		t.Fatalf("check: %+v %v", res, err)
	}
	if _, err := u.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.current() != "1.1.0" {
		t.Fatalf("current -> %s", e.current())
	}
	if len(e.db.backups) != 1 || len(e.services.activated) != 1 || e.services.activated[0] != "1.1.0" {
		t.Fatalf("backups %v activated %v", e.db.backups, e.services.activated)
	}
	if _, err := os.Stat(filepath.Join(e.prefix, "releases", "1.1.0", "skpanel")); err != nil {
		t.Fatal("binary not unpacked")
	}
	st, _ := ReadStatus(filepath.Join(e.work, "state", "status.json"))
	if st.State != StateUpdated || st.Current != "1.1.0" || len(st.History) != 1 {
		t.Fatalf("status %+v", st)
	}

	if _, err := e.updater("1.1.0").Apply(context.Background()); !errors.Is(err, ErrNothingToDo) {
		t.Fatalf("second apply: %v", err)
	}
}

func TestUnhealthyReleaseIsRolledBackAndNotRetried(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	e.broken["1.1.0"] = true
	u := e.updater("1.0.0")
	if _, err := u.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("apply: %v", err)
	}
	if e.current() != "1.0.0" {
		t.Fatalf("current -> %s after failed update", e.current())
	}
	if len(e.db.restores) != 1 || e.db.restores[0] != e.db.backups[0] {
		t.Fatalf("database not restored from the pre-update backup: %v", e.db.restores)
	}
	if got := e.services.activated; len(got) != 2 || got[1] != "1.0.0" {
		t.Fatalf("activations %v", got)
	}
	st, _ := ReadStatus(filepath.Join(e.work, "state", "status.json"))
	if st.State != StateRolledBack || len(st.BadVersions) != 1 || st.BadVersions[0] != "1.1.0" {
		t.Fatalf("status %+v", st)
	}
	res, err := e.updater("1.0.0").Check(context.Background())
	if err != nil || res.Available {
		t.Fatalf("bad version offered again: %+v %v", res, err)
	}

	e.publish("1.1.1")
	if _, err := e.updater("1.0.0").Apply(context.Background()); err != nil || e.current() != "1.1.1" {
		t.Fatalf("apply 1.1.1: %v (current %s)", err, e.current())
	}
}

func TestTamperedArtifactIsRefused(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	matches, _ := filepath.Glob(filepath.Join(e.repo, "targets", "releases", "*.tar.gz"))
	if len(matches) != 1 {
		t.Fatal("artifact not found")
	}
	evil := fakeRelease(t, t.TempDir(), "1.1.0", map[string]string{"evil": "x"})
	data, _ := os.ReadFile(evil)
	os.WriteFile(matches[0], data, 0o644)

	if _, err := e.updater("1.0.0").Apply(context.Background()); err == nil {
		t.Fatal("tampered artifact installed")
	}
	if e.current() != "1.0.0" || len(e.db.backups) != 0 {
		t.Fatal("tampered artifact got past verification")
	}
}

func TestTamperedMetadataIsRefused(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	p := filepath.Join(e.repo, "metadata", "timestamp.json")
	raw, _ := os.ReadFile(p)
	os.WriteFile(p, bytes.Replace(raw, []byte(`"version": `), []byte(`"version": 9`), 1), 0o644)
	if _, err := e.updater("1.0.0").Check(context.Background()); err == nil {
		t.Fatal("tampered metadata accepted")
	}
}

func TestUntrustedRootIsRefused(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	other := t.TempDir()
	if err := release.Init(other, t.TempDir(), e.now); err != nil {
		t.Fatal(err)
	}
	root, _ := release.RootJSON(other)
	u := e.updater("1.0.0")
	u.cfg.TrustedRoot = root
	if _, err := u.Check(context.Background()); err == nil {
		t.Fatal("metadata accepted under a different root of trust")
	}
}

func TestRevokedCurrentVersionForcesUpdate(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0", func(o *release.PublishOptions) { o.Revoke = []string{"1.0.0"} })
	res, err := e.updater("1.0.0").Check(context.Background())
	if err != nil || !res.Forced || !res.Available {
		t.Fatalf("check: %+v %v", res, err)
	}
	e.publish("1.2.0", func(o *release.PublishOptions) { o.MinVersion = "1.1.0" })
	res, _ = e.updater("1.0.5").Check(context.Background())
	if !res.Forced {
		t.Fatalf("below minimum not forced: %+v", res)
	}
}

func TestPublishRefusesDowngradeAndRevokedVersion(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	err := release.Publish(e.repo, e.keys, release.PublishOptions{Channel: "stable", Version: "1.0.9", Artifacts: map[string]string{"amd64": fakeRelease(t, e.work, "1.0.9", nil)}}, e.now)
	if err == nil {
		t.Fatal("downgrade published")
	}
	err = release.Publish(e.repo, e.keys, release.PublishOptions{Channel: "stable", Version: "1.2.0", Revoke: []string{"1.2.0"}, Artifacts: map[string]string{"amd64": fakeRelease(t, e.work, "1.2.0", nil)}}, e.now)
	if err == nil {
		t.Fatal("revoked version published")
	}
}

func TestExpiredTimestampIsRefused(t *testing.T) {
	e := newEnv(t)
	e.now = time.Now().Add(-10 * 24 * time.Hour)
	e.publish("1.1.0")
	if _, err := e.updater("1.0.0").Check(context.Background()); err == nil {
		t.Fatal("expired metadata accepted")
	}
	if err := release.Refresh(e.repo, e.keys, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.updater("1.0.0").Check(context.Background()); err != nil {
		t.Fatalf("after timestamp refresh: %v", err)
	}
}

func TestManualRollback(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	u := e.updater("1.0.0")
	if _, err := u.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	v, err := e.updater("1.1.0").Rollback(context.Background())
	if err != nil || v != "1.0.0" || e.current() != "1.0.0" {
		t.Fatalf("rollback: %s %v (current %s)", v, err, e.current())
	}
}

// A server installed by hand has no trust root. Going back to the release before is local work
// and still has to work there; only checking for new releases needs the root.
func TestManualRollbackWithoutTrustRoot(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	if _, err := e.updater("1.0.0").Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	u := e.updaterWithRoot("1.1.0", nil)
	if _, err := u.Check(context.Background()); !errors.Is(err, ErrNoTrustRoot) {
		t.Fatalf("check without a trust root: %v", err)
	}
	v, err := u.Rollback(context.Background())
	if err != nil || v != "1.0.0" || e.current() != "1.0.0" {
		t.Fatalf("rollback: %s %v (current %s)", v, err, e.current())
	}
}

// After 1.0.0 -> 1.1.0 and a failed 1.2.0, the releases folder holds all three. Going back
// from 1.1.0 means 1.0.0, never the newer release that already failed.
func TestManualRollbackGoesToTheOlderRelease(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	if _, err := e.updater("1.0.0").Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.publish("1.2.0")
	e.broken["1.2.0"] = true
	if _, err := e.updater("1.1.0").Apply(context.Background()); err == nil {
		t.Fatal("broken 1.2.0 applied")
	}
	v, err := e.updater("1.1.0").Rollback(context.Background())
	if err != nil || v != "1.0.0" || e.current() != "1.0.0" {
		t.Fatalf("rollback: %s %v (current %s)", v, err, e.current())
	}
}

func TestManualRollbackToABrokenReleaseKeepsTheCurrentOne(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	if _, err := e.updater("1.0.0").Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.broken["1.0.0"] = true
	if _, err := e.updater("1.1.0").Rollback(context.Background()); err == nil {
		t.Fatal("rollback to an unhealthy release reported success")
	}
	if got := e.services.activated; e.current() != "1.1.0" || got[len(got)-1] != "1.1.0" {
		t.Fatalf("current %s, activations %v", e.current(), got)
	}
	st, _ := ReadStatus(filepath.Join(e.work, "state", "status.json"))
	if st.isBad("1.1.0") {
		t.Fatalf("the working release was marked bad: %+v", st)
	}
}

// Ctrl-C or a stop signal while the other release's health is checked: the way back still completes.
func TestInterruptedSwitchStillGoesBack(t *testing.T) {
	t.Run("update", func(t *testing.T) {
		e := newEnv(t)
		e.publish("1.1.0")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e.onHealth = func(v string) {
			if v == "1.1.0" {
				cancel()
			}
		}
		if _, err := e.updater("1.0.0").Apply(ctx); err == nil {
			t.Fatal("an interrupted update reported success")
		}
		if got := e.services.activated; e.current() != "1.0.0" || got[len(got)-1] != "1.0.0" || len(e.db.restores) != 1 {
			t.Fatalf("current %s, activations %v, database restores %v", e.current(), got, e.db.restores)
		}
	})
	t.Run("rollback", func(t *testing.T) {
		e := newEnv(t)
		e.publish("1.1.0")
		if _, err := e.updater("1.0.0").Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e.onHealth = func(v string) {
			if v == "1.0.0" {
				cancel()
			}
		}
		if _, err := e.updater("1.1.0").Rollback(ctx); err == nil {
			t.Fatal("an interrupted rollback reported success")
		}
		if got := e.services.activated; e.current() != "1.1.0" || got[len(got)-1] != "1.1.0" {
			t.Fatalf("current %s, activations %v", e.current(), got)
		}
	})
}

func TestExtractRejectsUnsafeEntries(t *testing.T) {
	for name, hdr := range map[string]tar.Header{
		"traversal": {Name: "top/../../etc/passwd", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644},
		"symlink":   {Name: "top/skpanel", Typeflag: tar.TypeSymlink, Linkname: "/bin/sh"},
		"absolute":  {Name: "/etc/cron.d/x", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			tw := tar.NewWriter(zw)
			h := hdr
			tw.WriteHeader(&h)
			if h.Size > 0 {
				tw.Write([]byte("x"))
			}
			tw.Close()
			zw.Close()
			p := filepath.Join(t.TempDir(), "r.tar.gz")
			os.WriteFile(p, buf.Bytes(), 0o644)
			if err := extract(p, filepath.Join(t.TempDir(), "out")); err == nil {
				t.Fatal("unsafe tarball extracted")
			}
		})
	}
}

func TestPolicyWindow(t *testing.T) {
	p := Policy{Channel: "stable", Window: "23:00-02:00"}
	at := func(h, m int) time.Time { return time.Date(2026, 1, 1, h, m, 0, 0, time.UTC) }
	if !p.InWindow(at(23, 30)) || !p.InWindow(at(1, 59)) || p.InWindow(at(2, 0)) || p.InWindow(at(12, 0)) {
		t.Fatal("wrapping window")
	}
	p.Window = "02:00-05:00"
	if !p.InWindow(at(2, 0)) || p.InWindow(at(5, 0)) {
		t.Fatal("plain window")
	}
	for _, bad := range []string{"25:00-01:00", "2-5", "03:00-03:00"} {
		if (Policy{Channel: "stable", Window: bad}).Validate() == nil {
			t.Errorf("window %q accepted", bad)
		}
	}
	path := filepath.Join(t.TempDir(), "update.json")
	if got, _ := LoadPolicy(path); got != DefaultPolicy() {
		t.Fatal("missing file should give defaults")
	}
	if err := SavePolicy(path, Policy{Auto: false, Channel: "beta", Window: ""}); err != nil {
		t.Fatal(err)
	}
	if got, _ := LoadPolicy(path); got.Auto || got.Channel != "beta" {
		t.Fatalf("round trip %+v", got)
	}
}

func TestStatusOmitsUnsetLastCheck(t *testing.T) {
	b, _ := json.Marshal(Status{State: StateIdle})
	if strings.Contains(string(b), "last_check") {
		t.Fatalf("zero last_check serialised: %s", b)
	}
}

func TestOnlyCurrentAndPreviousReleasesAreKept(t *testing.T) {
	e := newEnv(t)
	for _, v := range []string{"1.1.0", "1.2.0", "1.3.0"} {
		e.publish(v)
		if _, err := e.updater(e.current()).Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(e.prefix, "releases"))
	var kept []string
	for _, d := range entries {
		kept = append(kept, d.Name())
	}
	if strings.Join(kept, " ") != "1.2.0 1.3.0" {
		t.Errorf("releases on disk: %v", kept)
	}
}

// The Updates page shows these words as they are.
func TestCheckErrorsAreReadable(t *testing.T) {
	e := newEnv(t)
	u := e.updater("1.0.0")
	if _, err := u.Check(context.Background()); err == nil || err.Error() != `the update server offers no "stable" channel yet` {
		t.Fatalf("empty server: %v", err)
	}
	e.srv.Close()
	if _, err := u.Check(context.Background()); err == nil || !strings.HasPrefix(err.Error(), "could not reach the update server or verify its signed files: ") {
		t.Fatalf("server down: %v", err)
	}
}
