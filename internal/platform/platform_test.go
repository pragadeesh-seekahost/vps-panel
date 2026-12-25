package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const noble = `PRETTY_NAME="Ubuntu 24.04.1 LTS"
NAME="Ubuntu"
VERSION_ID="24.04"
VERSION="24.04.1 LTS (Noble Numbat)"
VERSION_CODENAME=noble
ID=ubuntu
ID_LIKE=debian
UBUNTU_CODENAME=noble
`

func writeOS(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc/os-release"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestParseOSRelease(t *testing.T) {
	o := ParseOSRelease([]byte(noble))
	if o.ID != "ubuntu" || o.VersionID != "24.04" || o.Codename != "noble" || o.PrettyName != "Ubuntu 24.04.1 LTS" || !slices.Equal(o.IDLike, []string{"debian"}) {
		t.Fatalf("%+v", o)
	}
	o = ParseOSRelease([]byte("# comment\nID='Ubuntu'\nPRETTY_NAME=\"A \\\"quoted\\\" name\"\nUBUNTU_CODENAME=jammy\nVERSION_ID=22.04\n"))
	if o.ID != "ubuntu" || o.PrettyName != `A "quoted" name` || o.Codename != "jammy" || o.VersionID != "22.04" {
		t.Fatalf("%+v", o)
	}
}

func TestDetect(t *testing.T) {
	p, err := Detect(writeOS(t, noble))
	if err != nil || p.Key != "ubuntu-24.04" || p.OS.Codename != "noble" || p.PHP.Native != "8.3" {
		t.Fatalf("%+v %v", p, err)
	}
	p, err = Detect(writeOS(t, "ID=ubuntu\nVERSION_ID=\"22.04\"\nVERSION_CODENAME=jammy\n"))
	if err != nil || p.Key != "ubuntu-22.04" || p.PHP.Native != "8.1" {
		t.Fatalf("%+v %v", p, err)
	}
	p, err = Detect(writeOS(t, "ID=ubuntu\nVERSION_ID=\"26.04\"\nVERSION_CODENAME=resolute\n"))
	if err != nil || p.Key != "ubuntu-26.04" || p.PHP.Native != "8.5" || p.Postgres.Version != "18" {
		t.Fatalf("%+v %v", p, err)
	}
	for _, unsupported := range []string{
		"ID=ubuntu\nVERSION_ID=\"20.04\"\nPRETTY_NAME=\"Ubuntu 20.04.6 LTS\"\n",
		"ID=debian\nVERSION_ID=\"12\"\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\n",
		"ID=almalinux\nVERSION_ID=\"9.4\"\nID_LIKE=\"rhel centos fedora\"\n",
	} {
		_, err := Detect(writeOS(t, unsupported))
		var ue *UnsupportedError
		if !errors.As(err, &ue) || !strings.Contains(err.Error(), "Ubuntu 22.04 LTS, Ubuntu 24.04 LTS and Ubuntu 26.04 LTS") {
			t.Fatalf("%q: %v", unsupported, err)
		}
	}
	if _, err := Detect(t.TempDir()); err == nil {
		t.Fatal("no os-release accepted")
	}
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "usr/lib"), 0o755)
	os.WriteFile(filepath.Join(root, "usr/lib/os-release"), []byte(noble), 0o644)
	if p, err := Detect(root); err != nil || p.Key != "ubuntu-24.04" {
		t.Fatalf("fallback: %v", err)
	}
}

func TestProfilesIndependent(t *testing.T) {
	a, _ := ByKey("ubuntu-24.04")
	a.packages[CompNginx][0] = "changed"
	b, _ := ByKey("ubuntu-24.04")
	if b.MainPackage(CompNginx) != "nginx" {
		t.Fatal("profiles share their package lists")
	}
}

func TestProfileContract(t *testing.T) {
	comps := []Component{CompNginx, CompMariaDB, CompPythonApps, CompFirewall, CompFail2ban, CompClamAV, CompAutoUpdates, CompOpenSSH, CompAppGuard, CompPostgreSQL, CompMailRelay, CompGit}
	keys := map[string]bool{}
	for _, p := range All() {
		t.Run(p.Key, func(t *testing.T) {
			if keys[p.Key] || p.Name == "" || p.Family == "" || p.match == nil {
				t.Fatalf("identity: %+v", p)
			}
			keys[p.Key] = true
			for _, c := range comps {
				if len(p.Packages(c)) == 0 || p.MainPackage(c) == "" {
					t.Errorf("no packages for %s", c)
				}
			}
			if p.PHP.Native == "" || p.PHP.Extra.Name == "" || p.PHP.Extra.Marker == "" || !strings.HasPrefix(p.PHP.SharedDir, "/") {
				t.Errorf("PHP sources: %+v", p.PHP)
			}
			for _, v := range []string{"8.1", "8.4"} {
				for _, path := range []string{p.PHP.PoolDir(v), p.PHP.FPMBinary(v), p.PHP.CLI(v), p.PHP.PoolFile(v, "skp-a")} {
					if !strings.HasPrefix(path, "/") || !strings.Contains(path, v) {
						t.Errorf("PHP %s path %q", v, path)
					}
				}
				if s := p.PHP.Socket(v, "skp-a"); !strings.HasPrefix(s, "/") || !strings.HasSuffix(s, "/skp-a-php"+v+".sock") {
					t.Errorf("socket %q", s)
				}
				if p.PHP.FPMUnit(v) == "" || len(p.PHP.Packages(v)) < 5 || p.PHP.Packages(v)[0] != p.PHP.FPMPackage(v) {
					t.Errorf("PHP %s packages/unit", v)
				}
			}
			s := p.Services
			for _, name := range []string{s.WebServer, s.Database, s.SSH, s.Cron, s.Fail2ban, s.Redis, s.ClamDaemon, s.FreshClam} {
				if name == "" || strings.HasSuffix(name, ".service") {
					t.Errorf("service name %q", name)
				}
			}
			for _, path := range []string{p.Database.DataDir, p.LogrotateDir, p.Web.Binary, p.Database.TuningFile, p.Database.Client, p.SSH.Daemon, p.SSH.DropInDir, p.SSH.RuntimeDir, p.SSH.NoLogin} {
				if !strings.HasPrefix(path, "/") {
					t.Errorf("path %q", path)
				}
			}
			if p.Web.User == "" || p.Web.Group == "" || p.Firewall == "" {
				t.Errorf("web user or firewall: %+v %q", p.Web, p.Firewall)
			}
			if p.PackageManager(func(context.Context, string, ...string) ([]byte, error) { return nil, nil }, "/") == nil {
				t.Error("no package manager")
			}
		})
	}
}

func TestUbuntuPHPLayout(t *testing.T) {
	p, _ := ByKey("ubuntu-24.04")
	if p.PHP.PoolFile("8.2", "skp-shop") != "/etc/php/8.2/fpm/pool.d/skp-shop.conf" ||
		p.PHP.Socket("8.2", "skp-shop") != "/run/php/skp-shop-php8.2.sock" ||
		p.PHP.FPMUnit("8.2") != "php8.2-fpm" || p.PHP.FPMBinary("8.2") != "/usr/sbin/php-fpm8.2" ||
		p.PHP.CLI("8.2") != "/usr/bin/php8.2" || p.PHP.FPMPackage("8.2") != "php8.2-fpm" ||
		!slices.Contains(p.PHP.Packages("8.2"), "php8.2-mysql") || !p.PHP.IsNative("8.3") || p.PHP.IsNative("8.2") {
		t.Fatalf("%+v", p.PHP)
	}
}

// Postfix 3.9.1 moved the default instance from postfix@-.service into postfix.service.
func TestUbuntuMailUnit(t *testing.T) {
	for key, want := range map[string]string{"ubuntu-22.04": "postfix@-.service", "ubuntu-24.04": "postfix@-.service", "ubuntu-26.04": "postfix.service"} {
		if p, _ := ByKey(key); p.Services.Mail != want {
			t.Errorf("%s runs Postfix in %q, want %q", key, p.Services.Mail, want)
		}
	}
}

type fakeRun struct {
	cmds []string
	out  map[string]string
	fail map[string]bool
}

func (f *fakeRun) run(_ context.Context, name string, args ...string) ([]byte, error) {
	c := strings.Join(append([]string{name}, args...), " ")
	f.cmds = append(f.cmds, c)
	for k, v := range f.out {
		if strings.Contains(c, k) {
			if f.fail[k] {
				return []byte(v), errors.New("exit status 1")
			}
			return []byte(v), nil
		}
	}
	return nil, nil
}

func TestApt(t *testing.T) {
	p, _ := ByKey("ubuntu-22.04")
	root := t.TempDir()
	f := &fakeRun{out: map[string]string{
		"dpkg-query":         "nginx|ii |1.24.0-2ubuntu7\nmariadb-server|un |\nunattended-upgrades|ii |2.9\n",
		"apt-get -s":         "Inst libc6 [2.39-0ubuntu8] (2.39-0ubuntu8.3 Ubuntu:24.04/noble-updates, Ubuntu:24.04/noble-security [amd64])\nInst curl [8.5] (8.5.1 Ubuntu:24.04/noble-updates [amd64])\nConf libc6\n",
		"install -y":         "Setting up nginx",
		"add-apt-repository": "",
	}}
	pm := p.PackageManager(f.run, root)
	ctx := context.Background()
	q := pm.Query(ctx, "nginx", "mariadb-server")
	if !q["nginx"].Installed || q["nginx"].Version != "1.24.0-2ubuntu7" || q["mariadb-server"].Installed {
		t.Fatalf("query: %+v", q)
	}
	if all, sec := pm.Pending(ctx); all != 2 || sec != 1 {
		t.Fatalf("pending %d %d", all, sec)
	}
	var log []string
	step := func(what string, out []byte, err error) error { log = append(log, what); return err }
	if err := pm.Install(ctx, step, "nginx"); err != nil {
		t.Fatal(err)
	}
	last := f.cmds[len(f.cmds)-1]
	if !strings.HasPrefix(last, "systemd-run ") || !strings.Contains(last, "--setenv=DEBIAN_FRONTEND=noninteractive") ||
		!strings.Contains(last, "Dpkg::Options::=--force-confold") || !strings.HasSuffix(last, " nginx") {
		t.Fatalf("install command: %s", last)
	}
	if pm.HasRepo(p.PHP.Extra) {
		t.Fatal("repository present in an empty root")
	}
	f.cmds = nil
	if err := pm.AddRepo(ctx, step, p.PHP.Extra); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(f.cmds, "\n"), "software-properties-common") || f.cmds[len(f.cmds)-1] != "add-apt-repository -y --no-update ppa:ondrej/php" {
		t.Fatalf("add repo: %v", f.cmds)
	}
	os.MkdirAll(filepath.Join(root, "etc/apt/sources.list.d"), 0o755)
	os.WriteFile(filepath.Join(root, "etc/apt/sources.list.d/ondrej-ubuntu-php-noble.sources"), nil, 0o644)
	if !pm.HasRepo(p.PHP.Extra) {
		t.Fatal("repository not seen")
	}
	if pm.AutoUpdates(ctx) {
		t.Fatal("auto updates on without a configuration")
	}
	if err := pm.SetAutoUpdates(ctx, step, true); err != nil || !pm.AutoUpdates(ctx) {
		t.Fatalf("auto on: %v", err)
	}
	if err := pm.SetAutoUpdates(ctx, step, false); err != nil || pm.AutoUpdates(ctx) {
		t.Fatalf("auto off: %v", err)
	}
	if pm.RebootRequired() {
		t.Fatal("reboot required")
	}
	os.MkdirAll(filepath.Join(root, "var/run"), 0o755)
	os.WriteFile(filepath.Join(root, "var/run/reboot-required"), nil, 0o644)
	if !pm.RebootRequired() {
		t.Fatal("reboot not seen")
	}
	f.out["install -y"], f.fail = "E: Unable to locate package nope", map[string]bool{"install -y": true}
	if err := pm.Install(ctx, step, "nope"); err == nil {
		t.Fatal("failed install succeeded")
	}
}

// OPcache is part of PHP itself from 8.5 on: Ubuntu 26.04 has no php8.5-opcache to install.
func TestOPcachePackage(t *testing.T) {
	p, _ := ByKey("ubuntu-26.04")
	for v, want := range map[string]bool{"8.1": true, "8.4": true, "8.5": false, "9.0": false} {
		if got := slices.Contains(p.PHP.Packages(v), "php"+v+"-opcache"); got != want {
			t.Errorf("PHP %s: php%s-opcache listed %v, want %v", v, v, got, want)
		}
		if p.PHP.Packages(v)[0] != p.PHP.FPMPackage(v) {
			t.Errorf("PHP %s: %v does not start with the FPM package", v, p.PHP.Packages(v))
		}
	}
}

// The mail relay's answers reach debconf through a file the runner can read, which is gone after.
func TestAptPreseed(t *testing.T) {
	p, _ := ByKey("ubuntu-24.04")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	var file, seen string
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		file = args[len(args)-1]
		b, err := os.ReadFile(filepath.Join(root, file))
		seen = name + " " + string(b)
		return nil, err
	}
	step := func(_ string, _ []byte, err error) error { return err }
	if err := p.PackageManager(run, root).Preseed(context.Background(), step, p.Preseed(CompMailRelay)); err != nil {
		t.Fatal(err)
	}
	if seen != "debconf-set-selections postfix postfix/main_mailer_type select No configuration\n" || !strings.HasPrefix(file, "/run/") {
		t.Fatalf("ran %q with %s", seen, file)
	}
	if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
		t.Fatal("the answers file was left behind")
	}
	if err := p.PackageManager(run, root).Preseed(context.Background(), step, nil); err != nil {
		t.Fatal(err)
	}
}
