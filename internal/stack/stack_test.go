package stack

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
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
		out, err := RenderVhost(s, Host{IPv6: !strings.Contains(name, "static")})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		golden(t, name, out)
	}
	if _, err := RenderVhost(agentproto.SiteSpec{Slug: "x", Domain: "bad domain"}, Host{}); err == nil {
		t.Error("invalid site rendered")
	}
}

func TestRenderPool(t *testing.T) {
	out, err := RenderPool(agentproto.SiteSpec{Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 4<<30)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "pool.conf", out)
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
	pool, err := RenderPool(s, 4<<30)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"memory_limit] = 512M", "upload_max_filesize] = 1024M", "post_max_size] = 1024M",
		"max_execution_time] = 600", "max_input_time] = 600", "max_input_vars] = 10000", "display_errors] = on", "request_terminate_timeout = 630s"} {
		if !strings.Contains(string(pool), want) {
			t.Errorf("pool lacks %q", want)
		}
	}
	vhost, err := RenderVhost(s, Host{})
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
