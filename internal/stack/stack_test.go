package stack

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestValidDomain(t *testing.T) {
	good := []string{"example.com", "a.b.c.example.co.uk", "xn--bcher-kva.example", "my-site1.io", "1example.com"}
	bad := []string{"", "localhost", "Example.com", "-a.com", "a-.com", "a..com", "a.com.", "1.2.3.4",
		"exa mple.com", "ex_ample.com", "a.com;", "a.com\nb", strings.Repeat("a", 64) + ".com", "*.example.com"}
	for _, d := range good {
		if err := ValidDomain(d); err != nil {
			t.Errorf("%q rejected: %v", d, err)
		}
	}
	for _, d := range bad {
		if ValidDomain(d) == nil {
			t.Errorf("%q accepted", d)
		}
	}
}

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"example.com":                         "examplecom",
		"www.shop.example.com":                "shopexamplecom",
		"1shop.io":                            "s1shopio",
		"averyveryverylongdomainname.example": "averyveryverylongdom",
		"---":                                 "site",
	}
	for in, want := range cases {
		got := SlugFor(in)
		if got != want {
			t.Errorf("SlugFor(%q) = %q, want %q", in, got, want)
		}
		if err := ValidSlug(got); err != nil {
			t.Errorf("SlugFor(%q) = %q is not valid: %v", in, got, err)
		}
	}
	for _, s := range []string{"", "1abc", "ABC", "a_b", "a/b", "abcdefghijabcdefghijabcde", "../x"} {
		if ValidSlug(s) == nil {
			t.Errorf("slug %q accepted", s)
		}
	}
}

func TestValidateSite(t *testing.T) {
	base := agentproto.SiteSpec{Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"}
	if err := ValidateSite(base); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*agentproto.SiteSpec){
		"bad php":           func(s *agentproto.SiteSpec) { s.PHP = "7.4" },
		"static with php":   func(s *agentproto.SiteSpec) { s.Kind = "static" },
		"bad kind":          func(s *agentproto.SiteSpec) { s.Kind = "node" },
		"bad www":           func(s *agentproto.SiteSpec) { s.WWW = "both" },
		"force without tls": func(s *agentproto.SiteSpec) { s.ForceHTTPS = true },
		"www domain":        func(s *agentproto.SiteSpec) { s.Domain = "www.example.com" },
		"alias dup of www":  func(s *agentproto.SiteSpec) { s.Aliases = []string{"www.example.com"} },
		"alias twice":       func(s *agentproto.SiteSpec) { s.Aliases = []string{"a.example.net", "a.example.net"} },
		"alias injection":   func(s *agentproto.SiteSpec) { s.Aliases = []string{"a.com; include /etc/passwd"} },
		"bad slug":          func(s *agentproto.SiteSpec) { s.Slug = "../etc" },
	}
	for name, mut := range bad {
		s := base
		mut(&s)
		if ValidateSite(s) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -update)", err)
	}
	if string(got) != string(want) {
		t.Errorf("%s differs from golden file:\n%s", name, got)
	}
}

func TestRenderVhost(t *testing.T) {
	cases := map[string]agentproto.SiteSpec{
		"vhost-php-apex.conf": {Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"},
		"vhost-static-off.conf": {Slug: "docs", Domain: "docs.example.com", Kind: "static", WWW: "off",
			Aliases: []string{"help.example.com"}},
		"vhost-php-www-tls.conf": {Slug: "shop", Domain: "shop.io", Kind: "php", PHP: "8.1", WWW: "www",
			TLS: true, ForceHTTPS: true, Aliases: []string{"shop.example.net"}},
	}
	for name, s := range cases {
		out, err := RenderVhost(s, Host{OS: ubuntu(t), IPv6: !strings.Contains(name, "static")})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		golden(t, name, out)
	}
	if _, err := RenderVhost(agentproto.SiteSpec{Slug: "x", Domain: "bad domain"}, Host{OS: ubuntu(t)}); err == nil {
		t.Error("invalid site rendered")
	}
}

func TestRenderPool(t *testing.T) {
	out, err := RenderPool(agentproto.SiteSpec{Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"}, Host{OS: ubuntu(t)}, 4<<30)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "pool.conf", out)
}

// While a site moves to another PHP version both pools run for a moment. Each version's
// pool needs its own socket: a reload of the old version deletes the socket it listened on.
func TestEachPHPVersionHasItsOwnSocket(t *testing.T) {
	listen := regexp.MustCompile(`(?m)^listen = (\S+)$`)
	pass := regexp.MustCompile(`fastcgi_pass unix:(\S+);`)
	seen := map[string]string{}
	for _, v := range PHPVersions {
		s := agentproto.SiteSpec{Slug: "shop", Domain: "shop.example", Kind: "php", PHP: v, WWW: "apex"}
		pool, err := RenderPool(s, Host{OS: ubuntu(t)}, 4<<30)
		if err != nil {
			t.Fatal(err)
		}
		vhost, err := RenderVhost(s, Host{OS: ubuntu(t)})
		if err != nil {
			t.Fatal(err)
		}
		sock := listen.FindSubmatch(pool)[1]
		if got := pass.FindSubmatch(vhost)[1]; string(got) != string(sock) {
			t.Errorf("PHP %s: Nginx passes to %s, the pool listens on %s", v, got, sock)
		}
		if other, ok := seen[string(sock)]; ok {
			t.Errorf("PHP %s and %s both listen on %s", other, v, sock)
		}
		seen[string(sock)] = v
	}
}

func TestMaxChildren(t *testing.T) {
	for mem, want := range map[uint64]int{512 << 20: 2, 4 << 30: 16, 64 << 30: 20} {
		if got := MaxChildren(mem); got != want {
			t.Errorf("MaxChildren(%d) = %d, want %d", mem, got, want)
		}
	}
}

func TestCertHosts(t *testing.T) {
	s := agentproto.SiteSpec{Domain: "example.com", WWW: "www", Aliases: []string{"a.net"}}
	if got := strings.Join(CertHosts(s), ","); got != "www.example.com,example.com,a.net" {
		t.Errorf("CertHosts = %s", got)
	}
}

func TestPHPSettings(t *testing.T) {
	s := agentproto.SiteSpec{Slug: "shop", Domain: "shop.example", Kind: "php", PHP: "8.3", WWW: "apex",
		PHPSettings: &agentproto.PHPSettings{MemoryMB: 512, UploadMB: 1024, MaxExecution: 600, MaxInputVars: 10000, DisplayErrors: true}}
	pool, err := RenderPool(s, Host{OS: ubuntu(t)}, 4<<30)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"memory_limit] = 512M", "upload_max_filesize] = 1024M", "post_max_size] = 1024M",
		"max_execution_time] = 600", "max_input_time] = 600", "max_input_vars] = 10000", "display_errors] = on", "request_terminate_timeout = 630s"} {
		if !strings.Contains(string(pool), want) {
			t.Errorf("pool lacks %q", want)
		}
	}
	vhost, err := RenderVhost(s, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(vhost), "client_max_body_size 1025m;") || !strings.Contains(string(vhost), "fastcgi_read_timeout 630s;") {
		t.Errorf("vhost limits:\n%s", vhost)
	}
	for _, bad := range []agentproto.PHPSettings{
		{MemoryMB: 32, UploadMB: 128, MaxExecution: 300, MaxInputVars: 3000},
		{MemoryMB: 256, UploadMB: 9000, MaxExecution: 300, MaxInputVars: 3000},
		{MemoryMB: 256, UploadMB: 128, MaxExecution: 5, MaxInputVars: 3000},
		{MemoryMB: 256, UploadMB: 128, MaxExecution: 300, MaxInputVars: 10},
	} {
		b := bad
		s.PHPSettings = &b
		if ValidateSite(s) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	static := agentproto.SiteSpec{Slug: "st", Domain: "st.example", Kind: "static", WWW: "apex", PHPSettings: &agentproto.PHPSettings{MemoryMB: 256, UploadMB: 128, MaxExecution: 300, MaxInputVars: 3000}}
	if ValidateSite(static) == nil {
		t.Error("PHP settings accepted on a static site")
	}
}

func TestApps(t *testing.T) {
	node := agentproto.SiteSpec{Slug: "api", Domain: "api.example.com", Kind: "node", WWW: "off", TLS: true, ForceHTTPS: true,
		App: &agentproto.AppSpec{Version: "22", Command: "npm start", Port: 20007, MemoryMB: 512, Env: map[string]string{"DB_PASS": `a"b\c`, "NODE_OPTIONS": "--max-old-space-size=400"}}}
	v, err := RenderVhost(node, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "vhost-node-tls.conf", v)
	unit, err := RenderAppUnit(node, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "app-node.service", unit)
	if got := ParseAppEnv(RenderAppEnv(*node.App)); !slices.Contains(got, `DB_PASS=a"b\c`) || !slices.Contains(got, "NODE_OPTIONS=--max-old-space-size=400") || len(got) != len(node.App.Env) {
		t.Fatalf("the env file does not read back: %q", got)
	}
	if env := string(RenderAppEnv(*node.App)); !strings.Contains(env, `DB_PASS="a\"b\\c"`) || !strings.Contains(env, `NODE_OPTIONS="--max-old-space-size=400"`) {
		t.Fatalf("env file:\n%s", env)
	}
	if s := string(RenderAppStart(node)); !strings.Contains(s, "cd /home/s_api/app || exit 1\nnpm start\n") {
		t.Fatalf("start script:\n%s", s)
	}

	py := agentproto.SiteSpec{Slug: "flask", Domain: "flask.example.com", Kind: "python", WWW: "off",
		App: &agentproto.AppSpec{Command: "gunicorn -b 127.0.0.1:$PORT app:app", Port: 20008, MemoryMB: 256}}
	unit, err = RenderAppUnit(py, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "PATH=/home/s_flask/app/.venv/bin:") || !strings.Contains(string(unit), "VIRTUAL_ENV=/home/s_flask/app/.venv") {
		t.Fatalf("python unit:\n%s", unit)
	}

	if sh := string(RenderSiteShellEnv(node)); !strings.Contains(sh, `export PATH="/usr/local/lib/skpanel/node-v22.24.0/bin:$PATH"`) || !strings.Contains(sh, `npm_config_cache="/home/s_api/tmp/.npm"`) {
		t.Fatalf("node shell env:\n%s", sh)
	}
	if sh := string(RenderSiteShellEnv(py)); !strings.Contains(sh, `VIRTUAL_ENV="/home/s_flask/app/.venv"`) || !strings.Contains(sh, `PIP_CACHE_DIR="/home/s_flask/tmp/.pip-cache"`) {
		t.Fatalf("python shell env:\n%s", sh)
	}

	bad := map[string]agentproto.SiteSpec{}
	mut := func(name string, f func(s *agentproto.SiteSpec)) {
		s := node
		a := *node.App
		s.App = &a
		f(&s)
		bad[name] = s
	}
	mut("no app", func(s *agentproto.SiteSpec) { s.App = nil })
	mut("node 18", func(s *agentproto.SiteSpec) { s.App.Version = "18" })
	mut("python version on node", func(s *agentproto.SiteSpec) { s.App.Version = "3.13" })
	mut("two lines", func(s *agentproto.SiteSpec) { s.App.Command = "npm start\nrm -rf /" })
	mut("empty command", func(s *agentproto.SiteSpec) { s.App.Command = "  " })
	mut("port", func(s *agentproto.SiteSpec) { s.App.Port = 80 })
	mut("memory", func(s *agentproto.SiteSpec) { s.App.MemoryMB = 64 })
	mut("reserved env", func(s *agentproto.SiteSpec) { s.App.Env = map[string]string{"PORT": "1"} })
	mut("bad env name", func(s *agentproto.SiteSpec) { s.App.Env = map[string]string{"1X": "1"} })
	mut("env newline", func(s *agentproto.SiteSpec) { s.App.Env = map[string]string{"X": "a\nb"} })
	mut("php version", func(s *agentproto.SiteSpec) { s.PHP = "8.3" })
	for name, s := range bad {
		if ValidateSite(s) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	static := agentproto.SiteSpec{Slug: "s", Domain: "s.example.com", Kind: "static", WWW: "off", App: node.App}
	if ValidateSite(static) == nil {
		t.Error("a static site with an app accepted")
	}
}

// A Python app made before versions could be chosen keeps the server's Python; a chosen version
// comes first after the virtual environment, in the service and in the site's shells.
func TestPythonVersions(t *testing.T) {
	if got := PythonVersions(); !slices.Equal(got, []string{"3.12", "3.13", "3.14"}) || !slices.Contains(got, DefaultPython) {
		t.Fatalf("versions %v, default %s", got, DefaultPython)
	}
	for v, rel := range PythonReleases {
		for _, arch := range []string{"amd64", "arm64"} {
			if len(rel.SHA256[arch]) != 64 {
				t.Errorf("Python %s has no checksum for %s", v, arch)
			}
		}
	}
	name, url := PythonArchive("3.13", "arm64")
	if name != "cpython-3.13.18+20261215-aarch64-unknown-linux-gnu-install_only_stripped.tar.gz" ||
		url != "https://github.com/astral-sh/python-build-standalone/releases/download/20261215/cpython-3.13.18%2B20261215-aarch64-unknown-linux-gnu-install_only_stripped.tar.gz" {
		t.Fatalf("archive %s from %s", name, url)
	}

	py := func(version string) agentproto.SiteSpec {
		return agentproto.SiteSpec{Slug: "dj", Domain: "dj.example.com", Kind: "python", WWW: "off",
			App: &agentproto.AppSpec{Version: version, Command: "gunicorn app:app", Port: 20009, MemoryMB: 256}}
	}
	for _, v := range []string{ServerPython, "3.12", "3.13", "3.14"} {
		if err := ValidateSite(py(v)); err != nil {
			t.Errorf("Python %q refused: %v", v, err)
		}
	}
	for _, v := range []string{"3.9", "3", "22", "3.13.18"} {
		if ValidateSite(py(v)) == nil {
			t.Errorf("Python %q accepted", v)
		}
	}

	unit, err := RenderAppUnit(py("3.13"), Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "PATH=/home/s_dj/app/.venv/bin:/usr/local/lib/skpanel/python-3.13.18/bin:/usr/local/bin:") {
		t.Fatalf("unit:\n%s", unit)
	}
	sh := string(RenderSiteShellEnv(py("3.13")))
	if i, j := strings.Index(sh, "/python-3.13.18/bin"), strings.Index(sh, "/app/.venv/bin"); i < 0 || j < i {
		t.Fatalf("the venv must be put in front of Python 3.13 (later lines go first):\n%s", sh)
	}
	for _, out := range []string{string(RenderSiteShellEnv(py(ServerPython))), func() string { u, _ := RenderAppUnit(py(ServerPython), Host{OS: ubuntu(t)}); return string(u) }()} {
		if strings.Contains(out, "/usr/local/lib/skpanel/python-") {
			t.Fatalf("an app on the server's Python got a pinned one:\n%s", out)
		}
	}
	if PythonBin(ServerPython) != "/usr/bin/python3" || PythonBin("3.14") != "/usr/local/lib/skpanel/python-3.14.11/bin/python3" {
		t.Fatal(PythonBin(ServerPython), PythonBin("3.14"))
	}
}

// Node.js 20 gets no more security fixes: it is no longer offered, but apps on it still run.
func TestNodeVersions(t *testing.T) {
	if got := NodeMajors(); !slices.Equal(got, []string{"22", "24", "26"}) || !slices.Contains(got, DefaultNode) {
		t.Fatalf("offered %v, default %s", got, DefaultNode)
	}
	if !NodeReleases["20"].Retired {
		t.Fatal("Node.js 20 is not marked retired")
	}
	s := agentproto.SiteSpec{Slug: "old", Domain: "old.example.com", Kind: "node", WWW: "off",
		App: &agentproto.AppSpec{Version: "20", Command: "npm start", Port: 20010, MemoryMB: 256}}
	if err := ValidateSite(s); err != nil {
		t.Fatalf("an app on Node.js 20 can no longer be applied: %v", err)
	}
}

func ubuntu(t *testing.T) *platform.Profile {
	t.Helper()
	p, ok := platform.ByKey("ubuntu-24.04")
	if !ok {
		t.Fatal("no ubuntu-24.04 profile")
	}
	return p
}

func TestRenderEveryProfile(t *testing.T) {
	php := agentproto.SiteSpec{Slug: "shop", Domain: "shop.example.com", Kind: "php", PHP: "8.2", WWW: "apex", TLS: true, ForceHTTPS: true}
	node := agentproto.SiteSpec{Slug: "api", Domain: "api.example.com", Kind: "node", WWW: "off",
		App: &agentproto.AppSpec{Version: "22", Command: "npm start", Port: 20007, MemoryMB: 512}}
	for _, p := range platform.All() {
		t.Run(p.Key, func(t *testing.T) {
			h := Host{OS: p, IPv6: true}
			v, err := RenderVhost(php, h)
			if err != nil || !strings.Contains(string(v), "unix:"+p.PHP.Socket(php.PHP, PoolName("shop"))) {
				t.Fatalf("vhost: %v\n%s", err, v)
			}
			pool, err := RenderPool(php, h, 4<<30)
			if err != nil || !strings.Contains(string(pool), "listen.owner = "+p.Web.User) ||
				!strings.Contains(string(pool), "listen = "+p.PHP.Socket(php.PHP, PoolName("shop"))) ||
				!strings.Contains(string(pool), ":"+p.PHP.SharedDir+"/") {
				t.Fatalf("pool: %v\n%s", err, pool)
			}
			unit, err := RenderAppUnit(node, h)
			if err != nil || !strings.Contains(string(unit), "After=network.target "+p.Services.Database+".service") {
				t.Fatalf("app unit: %v\n%s", err, unit)
			}
		})
	}
}

func TestLogrotate(t *testing.T) {
	site := string(RenderSiteLogrotate("shop"))
	for _, want := range []string{"/home/s_shop/logs/*.log {", "su s_shop s_shop", "size 20M", "rotate 4", "copytruncate", "missingok"} {
		if !strings.Contains(site, want) {
			t.Errorf("site rule lacks %q:\n%s", want, site)
		}
	}
	panel := string(RenderPanelLogrotate("/var/log/skpanel", "skpanel", "skpanel", ""))
	if !strings.Contains(panel, "/var/log/skpanel/*.log {") || !strings.Contains(panel, "su skpanel skpanel") || strings.Contains(panel, "skp-*.log") {
		t.Errorf("panel rule:\n%s", panel)
	}
	if !strings.Contains(string(RenderPanelLogrotate("/var/log/skpanel", "skpanel", "skpanel", "/var/log/nginx")), "/var/log/nginx/skp-*.log {") {
		t.Error("web logs not rotated")
	}
}
