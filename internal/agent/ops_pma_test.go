package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// fakeMariaDB records the SQL the agent sends and answers SELECTs.
type fakeMariaDB struct {
	mu   sync.Mutex
	sql  []string
	rows map[string]string // statement prefix -> tab-separated output
}

func (f *fakeMariaDB) run(_ context.Context, p Proc) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var in []byte
	if p.Stdin != nil {
		in, _ = io.ReadAll(p.Stdin)
	}
	f.sql = append(f.sql, string(in))
	for prefix, out := range f.rows {
		if strings.HasPrefix(string(in), prefix) && p.Stdout != nil {
			_, _ = io.WriteString(p.Stdout, out)
		}
	}
	return nil, nil
}

func (f *fakeMariaDB) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sql[len(f.sql)-1]
}

// pmaArchive builds a small stand-in for the phpMyAdmin release.
func pmaArchive(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("xz"); err != nil {
		t.Skip("needs tar and xz")
	}
	src := filepath.Join(t.TempDir(), "phpMyAdmin-"+PMAVersion+"-all-languages")
	mustWrite(t, filepath.Join(src, "index.php"), "<?php echo 'pma';")
	mustWrite(t, filepath.Join(src, "js", "app.js"), "x")
	mustWrite(t, filepath.Join(src, "setup", "index.php"), "<?php // wizard")
	mustWrite(t, filepath.Join(src, "config.inc.php"), "<?php // stray")
	if err := os.Chmod(filepath.Join(src, "js", "app.js"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/shadow", filepath.Join(src, "js", "link")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "pma.tar.xz")
	if b, err := exec.Command("tar", "-cJf", out, "-C", filepath.Dir(src), filepath.Base(src)).CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func newTestPMA(t *testing.T) (*PMAOps, *fakeSystem, *fakeMariaDB) {
	t.Helper()
	w, sys := newTestStack(t)
	// tar really runs; everything else is recorded.
	fake := w.Run
	w.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "tar" {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		}
		return fake(ctx, name, args...)
	}
	db := &fakeMariaDB{rows: map[string]string{}}
	w.DB = &DBOps{Stack: w, Run: db.run}
	mustWrite(t, filepath.Join(w.Root, "/usr/bin/mariadb"), "")
	return &PMAOps{Stack: w, DB: w.DB, PanelUser: "skpanel"}, sys, db
}

func TestPMAInstall(t *testing.T) {
	p, sys, _ := newTestPMA(t)
	archive := pmaArchive(t)
	sum := sha256.Sum256(archive)
	fetches := 0
	p.Stack.Fetch = func(_ context.Context, url string) ([]byte, error) {
		fetches++
		if !strings.Contains(url, "/phpMyAdmin/"+PMAVersion+"/") {
			t.Errorf("url %s", url)
		}
		return archive, nil
	}
	ctx := context.Background()
	root := p.Stack.Root

	// The wrong checksum: nothing is installed.
	p.SHA256 = strings.Repeat("0", 64)
	if _, err := p.Install(ctx); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("bad checksum: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, pmaApp)); !os.IsNotExist(err) {
		t.Fatal("unverified download installed")
	}

	p.SHA256 = hex.EncodeToString(sum[:])
	mustWrite(t, filepath.Join(root, testOS.PHP.PoolFile("8.1", pmaPoolName)), "; old pool")
	if _, err := p.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if !sys.users[pmaUser] || !sys.ran("useradd --system --user-group --no-create-home --home-dir "+pmaState) {
		t.Fatalf("no system user: %v", sys.cmds)
	}
	app := filepath.Join(root, pmaApp)
	if _, err := os.Stat(filepath.Join(app, "index.php")); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"setup", "js/link"} {
		if _, err := os.Lstat(filepath.Join(app, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still there", gone)
		}
	}
	if fi, _ := os.Stat(filepath.Join(app, "js", "app.js")); fi.Mode().Perm() != 0o644 {
		t.Errorf("app.js mode %v", fi.Mode())
	}
	cfg, err := os.ReadFile(filepath.Join(app, "config.inc.php"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), "'auth_type'] = 'signon'") || !strings.Contains(string(cfg), pmaSignon) {
		t.Fatalf("config %s", cfg)
	}
	if fi, _ := os.Stat(filepath.Join(app, "config.inc.php")); fi.Mode().Perm() != 0o640 {
		t.Errorf("config mode %v", fi.Mode())
	}
	if b, _ := os.ReadFile(filepath.Join(root, pmaSignon)); !strings.Contains(string(b), "HTTP_X_SKPANEL_PMA_USER") {
		t.Fatal("no signon script")
	}
	// The newest installed PHP (8.3) runs it; the 8.1 pool is gone.
	pool, err := os.ReadFile(filepath.Join(root, testOS.PHP.PoolFile("8.3", pmaPoolName)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"listen.owner = skpanel", "listen.mode = 0600", "user = " + pmaUser, "open_basedir] = " + pmaBase + "/:" + pmaState + "/"} {
		if !strings.Contains(string(pool), want) {
			t.Errorf("pool lacks %q", want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, testOS.PHP.PoolFile("8.1", pmaPoolName))); !os.IsNotExist(err) {
		t.Error("8.1 pool left behind")
	}
	if !sys.ran("/usr/sbin/php-fpm8.3 -t") || !sys.ran("systemctl reload-or-restart php8.3-fpm.service") {
		t.Errorf("pool not checked and loaded: %v", sys.cmds)
	}
	st := p.Status()
	if !st.Installed || st.Version != PMAVersion || st.PHP != "8.3" || st.Problem != "" || st.Socket != testOS.PHP.Socket(pmaPoolName) || st.Root != pmaApp {
		t.Fatalf("status %+v", st)
	}

	// Again: no download, the cookie secret survives.
	secret := blowfishRe.FindSubmatch(cfg)[1]
	if _, err := p.Install(ctx); err != nil {
		t.Fatal(err)
	}
	cfg2, _ := os.ReadFile(filepath.Join(app, "config.inc.php"))
	if fetches != 2 || string(blowfishRe.FindSubmatch(cfg2)[1]) != string(secret) {
		t.Fatalf("reinstall: %d fetches", fetches)
	}

	// Its PHP version removed: reported, and installing again repairs it.
	if err := os.Remove(filepath.Join(root, "/usr/sbin/php-fpm8.3")); err != nil {
		t.Fatal(err)
	}
	if st := p.Status(); st.Problem == "" || st.Socket != "" {
		t.Fatalf("broken status %+v", st)
	}
	if _, err := p.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if st := p.Status(); st.PHP != "8.1" || st.Problem != "" {
		t.Fatalf("repaired status %+v", st)
	}
}

func TestPMAInstallNeedsStack(t *testing.T) {
	p, _, _ := newTestPMA(t)
	for _, v := range []string{"8.1", "8.3"} {
		_ = os.Remove(filepath.Join(p.Stack.Root, "/usr/sbin/php-fpm"+v))
	}
	if _, err := p.Install(context.Background()); err == nil || !strings.Contains(err.Error(), "needs PHP") {
		t.Fatalf("no PHP: %v", err)
	}
	_ = os.Remove(filepath.Join(p.Stack.Root, "/usr/bin/mariadb"))
	if _, err := p.Install(context.Background()); err == nil || !strings.Contains(err.Error(), "MariaDB") {
		t.Fatalf("no MariaDB: %v", err)
	}
	if st := p.Status(); st.Installed || st.Latest != PMAVersion {
		t.Fatalf("status %+v", st)
	}
}

func TestPMALogins(t *testing.T) {
	p, _, db := newTestPMA(t)
	now := time.Unix(1_800_000_000, 0)
	p.Now = func() time.Time { return now }
	ctx := context.Background()

	db.rows["SELECT User FROM mysql.user"] = "skppma_1799999999_aabbccdd\nskppma_1800000600_00112233\nskppma_custom\nshop_wp\n"
	res, err := p.Login(ctx, agentproto.PMALoginParams{Slug: "shop", Minutes: 60})
	if err != nil {
		t.Fatal(err)
	}
	if !pmaUserRe.MatchString(res.User) || !strings.HasPrefix(res.User, "skppma_1800003600_") || len(res.Password) != 40 || !res.Expires.Equal(now.Add(time.Hour)) {
		t.Fatalf("login %+v", res)
	}
	all := strings.Join(db.sql, "\n")
	// Only the expired login of ours is swept.
	if !strings.Contains(all, "DROP USER IF EXISTS 'skppma_1799999999_aabbccdd'") || strings.Contains(all, "skppma_1800000600_00112233'@") || strings.Contains(all, "'skppma_custom'") {
		t.Fatalf("sweep: %s", all)
	}
	create := db.last()
	if !strings.Contains(create, "CREATE USER '"+res.User+"'@'localhost' IDENTIFIED BY '"+res.Password+"'") ||
		!strings.Contains(create, "GRANT ALL PRIVILEGES ON `shop\\_%`.* TO '"+res.User+"'@'localhost'") {
		t.Fatalf("create: %s", create)
	}

	if err := p.Logout(ctx, res.User); err != nil || !strings.Contains(db.last(), "DROP USER IF EXISTS '"+res.User+"'") {
		t.Fatalf("logout: %v %s", err, db.last())
	}

	// Deleting a site drops the logins that reach it.
	db.rows["SELECT User FROM mysql.db"] = "skppma_1800003600_0a0b0c0d\n"
	if err := p.DB.dropPMALogins(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`Db = 'shop\\\\_%'`).MatchString(strings.Join(db.sql, "\n")) || !strings.Contains(db.last(), "skppma_1800003600_0a0b0c0d") {
		t.Fatalf("site logins: %v", db.sql)
	}
}

func TestPMAValidation(t *testing.T) {
	for _, p := range []pmaLoginParams{{Slug: "shop", Minutes: 4}, {Slug: "shop", Minutes: 721}, {Slug: "Shop'", Minutes: 60}} {
		if p.Validate() == nil {
			t.Errorf("%+v accepted", p)
		}
	}
	if (pmaLoginParams{Slug: "shop", Minutes: 60}).Validate() != nil {
		t.Error("good login refused")
	}
	for _, u := range []string{"root", "shop_wp", "skppma_1800000000_AABBCCDD", "skppma_1800000000_aabbccdd' OR 1"} {
		if (pmaLogoutParams{User: u}).Validate() == nil {
			t.Errorf("logout of %q accepted", u)
		}
	}
}
