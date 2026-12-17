package agent

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

type fakeSystem struct {
	mu    sync.Mutex
	cmds  []string
	users map[string]bool
	fail  map[string]string
	out   map[string]string
}

func (f *fakeSystem) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	f.cmds = append(f.cmds, line)
	for prefix, out := range f.fail {
		if strings.HasPrefix(line, prefix) {
			return []byte(out), errors.New("exit status 1")
		}
	}
	for prefix, o := range f.out {
		if strings.HasPrefix(line, prefix) {
			return []byte(o), nil
		}
	}
	switch name {
	case "useradd":
		f.users[args[len(args)-1]] = true
	case "userdel":
		delete(f.users, args[len(args)-1])
	}
	return nil, nil
}

func (f *fakeSystem) ran(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.cmds, func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func newTestStack(t *testing.T) (*WebStack, *fakeSystem) {
	t.Helper()
	root := t.TempDir()
	fs := &fakeSystem{users: map[string]bool{}, fail: map[string]string{}, out: map[string]string{}}
	uid, gid := os.Getuid(), os.Getgid()
	w := &WebStack{
		OS:   testOS,
		Root: root, Run: fs.run, MemBytes: 4 << 30, rootUID: uid, socketWait: time.Millisecond,
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			return nil, fmt.Errorf("tests do not download %s", url)
		},
		LookupUser: func(name string) (int, int, error) {
			if name == testOS.Web.User {
				return 33, 33, nil
			}
			if name == "postgres" {
				return 114, 114, nil
			}
			fs.mu.Lock()
			defer fs.mu.Unlock()
			if !fs.users[name] {
				return 0, 0, user.UnknownUserError(name)
			}
			return uid, gid, nil
		},
	}
	for _, f := range []string{"/usr/sbin/nginx", "/usr/sbin/php-fpm8.3", "/usr/sbin/php-fpm8.1", stack.NftBinary} {
		mustWrite(t, filepath.Join(root, f), "")
	}
	mustWrite(t, filepath.Join(root, "/etc/os-release"), "NAME=Ubuntu\nVERSION_CODENAME=noble\n")
	if err := os.MkdirAll(filepath.Join(root, "/etc/nginx/sites-enabled"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/nginx/sites-available/default", filepath.Join(root, testOS.Web.StockSite)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "/home"), 0o755); err != nil {
		t.Fatal(err)
	}
	return w, fs
}

func mustWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(w *WebStack, p string) bool {
	_, err := os.Lstat(w.path(p))
	return err == nil
}

// The home folder is root's (SSH and SFTP lock the site user into it), so the site gets the
// standard folders for settings, caches and data that tools such as Laravel's tinker write to.
func TestApplyGivesToolsTheirStandardFolders(t *testing.T) {
	w, _ := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".config", ".cache", ".local"} {
		st, err := os.Lstat(w.path("/home/s_examplecom/" + d))
		if err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
			t.Errorf("~/%s: %v %v", d, st, err)
		}
	}
}

var phpSite = agentproto.SiteSpec{Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"}

func TestApplyCreatesSite(t *testing.T) {
	w, fs := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		stack.VhostFile("examplecom"), testOS.PHP.PoolFile("8.3", stack.PoolName("examplecom")),
		stack.PanelConf, stack.ACMESnippet, stack.DefaultSite,
		"/home/s_examplecom/public/index.html", "/home/s_examplecom/tmp", "/home/s_examplecom/sessions",
	} {
		if !exists(w, p) {
			t.Errorf("%s missing", p)
		}
	}
	if exists(w, testOS.Web.StockSite) {
		t.Error("Ubuntu's default site still enabled")
	}
	st, _ := os.Stat(w.path("/home/s_examplecom"))
	if st.Mode().Perm() != 0o750 {
		t.Errorf("home mode %v", st.Mode().Perm())
	}
	for _, c := range []string{"useradd", "usermod --append --groups s_examplecom www-data",
		"/usr/sbin/php-fpm8.3 -t", "/usr/sbin/nginx -t", "systemctl reload-or-restart php8.3-fpm.service", "systemctl reload-or-restart nginx.service"} {
		if !fs.ran(c) {
			t.Errorf("did not run %q; ran %v", c, fs.cmds)
		}
	}

	mustWrite(t, w.path("/home/s_examplecom/public/index.html"), "mine")
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(w.path("/home/s_examplecom/public/index.html")); string(b) != "mine" {
		t.Error("re-apply replaced the site's files")
	}
}

func TestApplySwitchesPHPVersion(t *testing.T) {
	w, fs := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	s := phpSite
	s.PHP = "8.1"
	if err := w.Apply(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if exists(w, testOS.PHP.PoolFile("8.3", stack.PoolName("examplecom"))) || !exists(w, testOS.PHP.PoolFile("8.1", stack.PoolName("examplecom"))) {
		t.Error("pool not moved to PHP 8.1")
	}
	if !fs.ran("systemctl reload-or-restart php8.1-fpm") {
		t.Error("new PHP-FPM not reloaded")
	}
}

func TestApplyRollsBackWhenNginxRejects(t *testing.T) {
	w, fs := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(w.path(stack.VhostFile("examplecom")))

	fs.fail["/usr/sbin/nginx -t"] = "nginx: [emerg] something is wrong"
	s := phpSite
	s.Aliases = []string{"shop.example.net"}
	s.PHP = "8.1"
	err := w.Apply(context.Background(), s)
	if err == nil || !strings.Contains(err.Error(), "something is wrong") {
		t.Fatalf("err = %v", err)
	}
	after, _ := os.ReadFile(w.path(stack.VhostFile("examplecom")))
	if string(before) != string(after) {
		t.Error("vhost not restored after failed check")
	}
	if exists(w, testOS.PHP.PoolFile("8.1", stack.PoolName("examplecom"))) || !exists(w, testOS.PHP.PoolFile("8.3", stack.PoolName("examplecom"))) {
		t.Error("pool not restored after failed check")
	}
}

func TestApplyNeedsStack(t *testing.T) {
	w, _ := newTestStack(t)
	s := phpSite
	s.PHP = "8.4"
	if err := w.Apply(context.Background(), s); err == nil || !strings.Contains(err.Error(), "PHP 8.4 is not installed") {
		t.Errorf("err = %v", err)
	}
	s = phpSite
	s.TLS = true
	if err := w.Apply(context.Background(), s); err == nil || !strings.Contains(err.Error(), "no certificate") {
		t.Errorf("err = %v", err)
	}
	os.Remove(w.path("/usr/sbin/nginx"))
	if err := w.Apply(context.Background(), phpSite); !errors.Is(err, error(errNoNginx)) {
		t.Errorf("err = %v", err)
	}
}

func TestApplyRefusesSymlinkedDirs(t *testing.T) {
	w, fs := newTestStack(t)
	fs.users["s_examplecom"] = true
	outside := t.TempDir()
	if err := os.MkdirAll(w.path("/home/s_examplecom"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, w.path("/home/s_examplecom/public")); err != nil {
		t.Fatal(err)
	}
	if err := w.Apply(context.Background(), phpSite); err == nil {
		t.Fatal("applied through a symlinked public directory")
	}
	if st, _ := os.Stat(outside); st.Mode().Perm() == 0o750 {
		t.Error("followed the symlink and changed the target")
	}
}

func TestDeleteRemovesEverything(t *testing.T) {
	w, fs := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, w.path("/var/log/nginx/skp-examplecom.access.log"), "x")
	mustWrite(t, w.path("/var/log/nginx/skp-other.access.log"), "x")
	if err := w.Delete(context.Background(), "examplecom"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{stack.VhostFile("examplecom"), testOS.PHP.PoolFile("8.3", stack.PoolName("examplecom")), "/home/s_examplecom", "/var/log/nginx/skp-examplecom.access.log"} {
		if exists(w, p) {
			t.Errorf("%s still exists", p)
		}
	}
	if !exists(w, "/var/log/nginx/skp-other.access.log") {
		t.Error("removed another site's log")
	}
	if !fs.ran("userdel s_examplecom") {
		t.Error("user not removed")
	}
	if err := w.Delete(context.Background(), "examplecom"); err != nil {
		t.Errorf("second delete: %v", err)
	}
}

func selfSigned(t *testing.T, notAfter time.Time) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "example.com"},
		DNSNames: []string{"example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalPKCS8PrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb}))
}

func TestInstallCertThenTLS(t *testing.T) {
	w, fs := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	cert, key := selfSigned(t, time.Now().Add(90*24*time.Hour))
	if _, err := w.InstallCert(context.Background(), agentproto.SiteCertParams{Slug: "examplecom", CertPEM: cert, KeyPEM: key}); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(w.path(stack.KeyFile("examplecom"))); st.Mode().Perm() != 0o600 {
		t.Errorf("key mode %v", st.Mode().Perm())
	}
	s := phpSite
	s.TLS, s.ForceHTTPS = true, true
	if err := w.Apply(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	vhost, _ := os.ReadFile(w.path(stack.VhostFile("examplecom")))
	if !strings.Contains(string(vhost), "listen 443 ssl") {
		t.Error("vhost has no TLS server")
	}

	fs.cmds = nil
	if _, err := w.InstallCert(context.Background(), agentproto.SiteCertParams{Slug: "examplecom", CertPEM: cert, KeyPEM: key}); err != nil {
		t.Fatal(err)
	}
	_ = fs
	_, otherKey := selfSigned(t, time.Now().Add(time.Hour))
	if _, err := w.InstallCert(context.Background(), agentproto.SiteCertParams{Slug: "examplecom", CertPEM: cert, KeyPEM: otherKey}); err == nil {
		t.Error("accepted a key that does not match")
	}
	expired, ekey := selfSigned(t, time.Now().Add(-time.Minute))
	if _, err := w.InstallCert(context.Background(), agentproto.SiteCertParams{Slug: "examplecom", CertPEM: expired, KeyPEM: ekey}); err == nil {
		t.Error("accepted an expired certificate")
	}
}

func TestACMEParams(t *testing.T) {
	tok := strings.Repeat("A", 43)
	if err := (acmePutParams{Token: tok, KeyAuth: tok + "." + strings.Repeat("b", 43)}).Validate(); err != nil {
		t.Error(err)
	}
	for _, p := range []acmePutParams{
		{Token: "../../etc/passwd", KeyAuth: tok + "." + tok},
		{Token: tok, KeyAuth: "<script>"},
		{Token: "short", KeyAuth: "short.x"},
	} {
		if p.Validate() == nil {
			t.Errorf("accepted %+v", p)
		}
	}
}

func TestStatus(t *testing.T) {
	w, fs := newTestStack(t)
	w.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "dpkg-query" {
			return []byte("nginx|ii |1.24.0-2ubuntu7\nphp8.3-fpm|ii |8.3.6-0ubuntu0.24.04.1\nphp8.1-fpm|rc |8.1.2\n"), errors.New("exit status 1")
		}
		return fs.run(ctx, name, args...)
	}
	st := w.Status(context.Background())
	if !st.Nginx.Installed || st.MariaDB.Installed || st.Codename != "noble" || st.Configured {
		t.Errorf("status %+v", st)
	}
	for _, p := range st.PHP {
		want := p.Version == "8.3"
		if p.Installed != want || p.Native != want {
			t.Errorf("php %+v", p)
		}
	}
}

func TestInstallParams(t *testing.T) {
	for _, p := range []stackInstallParams{{Component: "nginx"}, {Component: "mariadb"}, {Component: "php", PHP: "8.4"}} {
		if err := p.Validate(); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
	for _, p := range []stackInstallParams{{Component: "apache2"}, {Component: "php", PHP: "5.6"}, {Component: "nginx", PHP: "8.3"}, {Component: "php"}} {
		if p.Validate() == nil {
			t.Errorf("%+v accepted", p)
		}
	}
}

func TestInstallPHPAddsPPAOnlyWhenNeeded(t *testing.T) {
	w, fs := newTestStack(t)
	mustWrite(t, w.path("/usr/bin/add-apt-repository"), "")
	if _, err := w.Install(context.Background(), agentproto.StackInstallParams{Component: "php", PHP: "8.3"}); err != nil {
		t.Fatal(err)
	}
	if fs.ran("add-apt-repository") {
		t.Error("added the PPA for Ubuntu's own PHP")
	}
	if _, err := w.Install(context.Background(), agentproto.StackInstallParams{Component: "php", PHP: "8.4"}); err != nil {
		t.Fatal(err)
	}
	if !fs.ran("add-apt-repository -y --no-update ppa:ondrej/php") {
		t.Error("PPA not added for PHP 8.4")
	}
	if !fs.ran("systemd-run") || !fs.ran("systemctl enable --now php8.4-fpm.service") {
		t.Errorf("commands: %v", fs.cmds)
	}
}

func TestSiteAccount(t *testing.T) {
	ok := &user.User{Username: "s_shop", Uid: "1001", Gid: "1001", HomeDir: "/home/s_shop"}
	if uid, gid, err := siteAccount(ok); err != nil || uid != 1001 || gid != 1001 {
		t.Fatalf("panel user: %d %d %v", uid, gid, err)
	}
	for name, u := range map[string]*user.User{
		"other home": {Username: "s_shop", Uid: "1001", Gid: "1001", HomeDir: "/root"},
		"root uid":   {Username: "s_shop", Uid: "0", Gid: "1001", HomeDir: "/home/s_shop"},
		"root gid":   {Username: "s_shop", Uid: "1001", Gid: "0", HomeDir: "/home/s_shop"},
	} {
		var ae *agentproto.Error
		if _, _, err := siteAccount(u); !errors.As(err, &ae) || ae.Code != agentproto.CodeForbidden {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCreateOwnedRefusesLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	mustWrite(t, target, "keep")
	link := filepath.Join(dir, "index.html")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := createOwned(link, []byte("welcome"), os.Getuid(), os.Getgid()); err == nil {
		t.Fatal("wrote through a symlink")
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("target changed: %q", b)
	}
	fresh := filepath.Join(dir, "new.html")
	if err := createOwned(fresh, []byte("welcome"), os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(fresh); err != nil || st.Mode().Perm() != 0o644 {
		t.Fatalf("new file: %v %v", st, err)
	}
}

// HTTPS for a name no site serves is answered by a server of its own, which needs a certificate.
func TestApplyMakesTheCertificateForUnknownHTTPSNames(t *testing.T) {
	w, _ := newTestStack(t)
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	cert, err := os.ReadFile(w.path(stack.DefaultCertFile))
	if err != nil {
		t.Fatal(err)
	}
	if block, _ := pem.Decode(cert); block == nil || block.Type != "CERTIFICATE" {
		t.Fatalf("not a certificate: %.80s", cert)
	}
	st, err := os.Stat(w.path(stack.DefaultKeyFile))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key: %v %v", st, err)
	}
	if err := w.Apply(context.Background(), phpSite); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(w.path(stack.DefaultCertFile)); !bytes.Equal(again, cert) {
		t.Error("the certificate was made again")
	}
}

func fakeProcess(t *testing.T, w *WebStack, pid, ppid int) {
	t.Helper()
	mustWrite(t, w.path(fmt.Sprintf("/proc/%d/stat", pid)), fmt.Sprintf("%d (nginx: worker) S %d 1 1 0 -1", pid, ppid))
}

// A reload of Nginx returns once the new configuration answers: Nginx has started workers with it.
func TestNginxReloadWaitsForNewWorkers(t *testing.T) {
	w, _ := newTestStack(t)
	w.reloadWait = 5 * time.Second
	mustWrite(t, w.path(testOS.Web.PIDFile), "100\n")
	fakeProcess(t, w, 100, 1)
	fakeProcess(t, w, 101, 100)
	fake := w.Run
	w.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "systemctl" && slices.Contains(args, "nginx.service") {
			go func() {
				time.Sleep(50 * time.Millisecond)
				fakeProcess(t, w, 102, 100)
			}()
		}
		return fake(ctx, name, args...)
	}
	if err := w.reload(context.Background(), "nginx"); err != nil {
		t.Fatal(err)
	}
	if !exists(w, "/proc/102/stat") {
		t.Fatal("returned before Nginx started a worker with the new configuration")
	}

	w.Run = fake
	w.reloadWait = 200 * time.Millisecond
	if err := w.reload(context.Background(), "nginx"); err == nil || !strings.Contains(err.Error(), "Nginx") {
		t.Fatalf("no new workers: %v", err)
	}
}

// systemd only says "see journalctl"; the error shows what the service itself said.
func TestServiceFailureShowsTheServiceLog(t *testing.T) {
	w, fs := newTestStack(t)
	fs.fail["systemctl reload-or-restart nginx.service"] = `Job for nginx.service failed because the control process exited with error code.`
	fs.out["journalctl -u nginx.service"] = "nginx: [emerg] bind() to 0.0.0.0:443 failed (98: Address already in use)\n" +
		"nginx: [emerg] bind() to [::]:443 failed (98: Address already in use)\nnginx: [emerg] still could not bind()"
	// The error also says which program holds the port.
	fs.out["ss -Hltnp sport = :443"] = `LISTEN 0 511 0.0.0.0:443 0.0.0.0:* users:(("apache2",pid=812,fd=4),("apache2",pid=813,fd=4))`
	err := w.reload(context.Background(), "nginx")
	if err == nil || !strings.Contains(err.Error(), "Address already in use") || !strings.Contains(err.Error(), "Port 443 is in use by apache2 (process 812, 813)") {
		t.Fatalf("reload: %v", err)
	}
	if strings.Count(err.Error(), "Port 443") != 1 {
		t.Fatalf("the port is named more than once: %v", err)
	}
	// Nginx 1.18 (Ubuntu 22.04) names the same error 98 "Unknown error".
	fs.out["journalctl -u nginx.service"] = "nginx: [emerg] bind() to 0.0.0.0:443 failed (98: Unknown error)"
	fs.out["ss -Hltnp sport = :443"] = `LISTEN 0 4096 127.0.0.2:443 0.0.0.0:* users:(("outbound-proxy",pid=1832,fd=4))`
	if err := w.reload(context.Background(), "nginx"); err == nil || !strings.Contains(err.Error(), "Port 443 is in use by outbound-proxy (process 1832)") {
		t.Fatalf("Nginx 1.18 wording: %v", err)
	}
	fs.fail["systemctl start php8.3-fpm.service"] = `Job for php8.3-fpm.service failed.`
	fs.out["journalctl -u php8.3-fpm.service"] = `ERROR: unable to bind listening socket`
	err = w.ensureRunning(context.Background(), "php8.3-fpm")
	if err == nil || !strings.Contains(err.Error(), "unable to bind") {
		t.Fatalf("start: %v", err)
	}
}

// A PHP site's shells and cron jobs run its own PHP version; a static site has nothing to load.
func TestApplyGivesTheSiteItsRuntime(t *testing.T) {
	w, _ := newTestStack(t)
	ctx := context.Background()
	if err := w.Apply(ctx, phpSite); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string { b, _ := os.ReadFile(w.path(p)); return string(b) }
	if !strings.Contains(read(stack.SiteShellFile("examplecom")), stack.PHPBinDir("8.3")) || read(stack.SiteProfileHook) != stack.SiteProfileHookScript {
		t.Fatalf("shell environment:\n%s", read(stack.SiteShellFile("examplecom")))
	}
	if st, err := os.Stat(w.path(stack.PHPBinDir("8.3") + "/php")); err != nil || st.Mode().Perm() != 0o755 || read(stack.PHPBinDir("8.3")+"/php") != string(stack.RenderPHPCommand(testOS.PHP.CLI("8.3"))) {
		t.Fatalf("php command: %v", err)
	}
	s := phpSite
	s.PHP = "8.1"
	if err := w.Apply(ctx, s); err != nil {
		t.Fatal(err)
	}
	if sh := read(stack.SiteShellFile("examplecom")); !strings.Contains(sh, stack.PHPBinDir("8.1")) || strings.Contains(sh, "8.3") || !exists(w, stack.PHPBinDir("8.1")+"/php") {
		t.Fatalf("after switching to PHP 8.1:\n%s", sh)
	}
	if err := os.Remove(w.path(stack.SiteShellFile("examplecom"))); err != nil {
		t.Fatal(err)
	}
	if res, _ := w.Check(ctx, s); !slices.ContainsFunc(res.Problems, func(p agentproto.ConfigProblem) bool { return p.Path == stack.SiteShellFile("examplecom") }) {
		t.Fatalf("check does not notice the missing file: %+v", res.Problems)
	}

	static := agentproto.SiteSpec{Slug: "plaincom", Domain: "plain.com", Kind: "static", WWW: "apex"}
	if err := w.Apply(ctx, static); err != nil {
		t.Fatal(err)
	}
	if exists(w, stack.SiteShellFile("plaincom")) {
		t.Error("a static site got a shell environment")
	}
}
