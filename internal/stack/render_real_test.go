package stack

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

func realHost(t *testing.T) Host {
	t.Helper()
	profile, err := platform.Detect("/")
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat("/proc/net/if_inet6")
	return Host{OS: profile, IPv6: err == nil}
}

// Every combination of site settings gives a vhost the installed Nginx accepts.
func TestVhostsReal(t *testing.T) {
	if os.Getenv("SKPANEL_TEST_NGINX") == "" || os.Geteuid() != 0 {
		t.Skip("needs root, Nginx and SKPANEL_TEST_NGINX")
	}
	dir := t.TempDir()
	// The rendered files name the server's real paths; the test points them into its own folder.
	paths := strings.NewReplacer(ACMESnippet, dir+"/acme.conf", CertDir, dir+"/certs", NginxLogDir, dir+"/logs",
		DefaultSite, dir+"/default.conf", SitesDir, dir+"/sites")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(paths.Replace(text)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := realHost(t)
	write("nginx.conf", fmt.Sprintf("pid %s/nginx.pid;\nerror_log %s/error.log;\nevents {}\nhttp {\n    include /etc/nginx/mime.types;\n    include %s/panel.conf;\n}\n", dir, dir, dir))
	write("panel.conf", string(PanelNginxConf()))
	write("acme.conf", string(ACMESnippetConf()))
	write("default.conf", string(DefaultSiteConf(h)))
	write("logs/.keep", "")
	params, err := os.ReadFile("/etc/nginx/fastcgi_params")
	if err != nil {
		t.Fatal(err)
	}
	write("fastcgi_params", string(params))
	key, cert := selfSigned(t, dir)
	write("certs/default-server/cert.pem", cert)
	write("certs/default-server/key.pem", key)

	redirects := [][]agentproto.Redirect{nil, {
		{From: "/old", To: "/new", Code: 301},
		{From: "/über uns/", To: "https://example.org/a?b=c#top", Code: 302},
		{From: "/a{b};c", To: "/x;y", Code: 301},
	}}
	php := []*agentproto.PHPSettings{nil,
		{MemoryMB: MinPHPMemoryMB, UploadMB: MinPHPUploadMB, MaxExecution: MinPHPExecution, MaxInputVars: MinPHPInputVars},
		{MemoryMB: MaxPHPMemoryMB, UploadMB: MaxPHPUploadMB, MaxExecution: MaxPHPExecution, MaxInputVars: MaxPHPInputVars, DisplayErrors: true}}
	ipv6 := []bool{false}
	if h.IPv6 {
		ipv6 = append(ipv6, true)
	}
	// Nginx opens every site's logs at once; a batch stays under the usual limit of 1,024 open files.
	n, batch := 0, 0
	check := func() {
		t.Helper()
		if batch == 0 {
			return
		}
		out, err := exec.Command("nginx", "-t", "-q", "-p", dir, "-c", filepath.Join(dir, "nginx.conf")).CombinedOutput()
		if err != nil {
			t.Fatalf("Nginx refuses one of the %d sites up to v%d: %s", batch, n, out)
		}
		confs, _ := filepath.Glob(filepath.Join(dir, "sites", "*.conf"))
		for _, c := range confs {
			if err := os.Remove(c); err != nil {
				t.Fatal(err)
			}
		}
		batch = 0
	}
	for _, kind := range []string{"php", "static", "node", "python"} {
		for _, www := range []string{"apex", "www", "off"} {
			for _, tls := range [][2]bool{{false, false}, {true, false}, {true, true}} {
				for _, noIndex := range []bool{false, true} {
					for _, aliases := range [][]string{nil, {"shop.example.net", "xn--bcher-kva.example"}} {
						for _, rs := range redirects {
							for _, settings := range php {
								for _, v6 := range ipv6 {
									n++
									s := agentproto.SiteSpec{Slug: fmt.Sprintf("v%d", n), Domain: fmt.Sprintf("v%d.example.com", n), Kind: kind,
										WWW: www, TLS: tls[0], ForceHTTPS: tls[1], NoIndex: noIndex, Redirects: rs}
									for i, a := range aliases {
										s.Aliases = append(s.Aliases, fmt.Sprintf("a%d-%d.%s", n, i, a))
									}
									switch kind {
									case "php":
										s.PHP, s.PHPSettings = h.OS.PHP.Native, settings
									case "node":
										s.App = &agentproto.AppSpec{Version: NodeMajors()[0], Command: "npm start", Port: AppPortBase + n, MemoryMB: 512}
									case "python":
										s.App = &agentproto.AppSpec{Command: "gunicorn app:app", Port: AppPortBase + n, MemoryMB: 512}
									}
									if kind != "php" && settings != nil {
										continue
									}
									conf, err := RenderVhost(s, Host{OS: h.OS, IPv6: v6})
									if err != nil {
										t.Fatalf("%+v: %v", s, err)
									}
									write(fmt.Sprintf("sites/%s.conf", s.Slug), string(conf))
									write(fmt.Sprintf("certs/%s/fullchain.pem", s.Slug), cert)
									write(fmt.Sprintf("certs/%s/privkey.pem", s.Slug), key)
									if batch++; batch == 200 {
										check()
									}
								}
							}
						}
					}
				}
			}
		}
	}
	check()
	t.Logf("Nginx accepts all %d combinations", n)
}

func selfSigned(t *testing.T, dir string) (key, cert string) {
	t.Helper()
	k, c := filepath.Join(dir, "key.pem"), filepath.Join(dir, "cert.pem")
	if out, err := exec.Command("openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes",
		"-keyout", k, "-out", c, "-days", "1", "-subj", "/CN=test.example").CombinedOutput(); err != nil {
		t.Fatalf("openssl: %s", out)
	}
	kb, _ := os.ReadFile(k)
	cb, _ := os.ReadFile(c)
	return string(kb), string(cb)
}

// Every PHP limit at its edges gives a pool each installed PHP-FPM accepts.
func TestPoolsReal(t *testing.T) {
	slug := os.Getenv("SKPANEL_TEST_SITE")
	fpms, _ := filepath.Glob("/usr/sbin/php-fpm*")
	if slug == "" || os.Geteuid() != 0 || len(fpms) == 0 {
		t.Skip("needs root, PHP-FPM and SKPANEL_TEST_SITE")
	}
	h := realHost(t)
	dir := t.TempDir()
	checked := 0
	for _, fpm := range fpms {
		for _, mem := range []int{MinPHPMemoryMB, 256, MaxPHPMemoryMB} {
			for _, upload := range []int{MinPHPUploadMB, 128, MaxPHPUploadMB} {
				for _, exe := range []int{MinPHPExecution, 300, MaxPHPExecution} {
					for _, vars := range []int{MinPHPInputVars, MaxPHPInputVars} {
						for _, display := range []bool{false, true} {
							settings := agentproto.PHPSettings{MemoryMB: mem, UploadMB: upload, MaxExecution: exe, MaxInputVars: vars, DisplayErrors: display}
							pool, err := RenderPool(agentproto.SiteSpec{Slug: slug, PHPSettings: &settings}, h, 2<<30)
							if err != nil {
								t.Fatal(err)
							}
							conf := filepath.Join(dir, "php-fpm.conf")
							main := fmt.Sprintf("[global]\npid = %s/fpm.pid\nerror_log = %s/fpm.log\n%s", dir, dir, pool)
							if err := os.WriteFile(conf, []byte(main), 0o644); err != nil {
								t.Fatal(err)
							}
							if out, err := exec.Command(fpm, "-t", "-y", conf).CombinedOutput(); err != nil {
								t.Fatalf("%s refuses %+v: %s", fpm, settings, out)
							}
							checked++
						}
					}
				}
			}
		}
	}
	t.Logf("PHP-FPM accepts all %d pools", checked)
}
