package stack

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

func FuzzValidDomain(f *testing.F) {
	for _, s := range []string{"example.com", "www.shop.example.co.uk", "123.example", "1.2.3.4", "a..b", "-a.com", "xn--caf-dma.fr", "a.b\n", "UPPER.com"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, d string) {
		if ValidDomain(d) != nil {
			return
		}
		if strings.Trim(d, "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" || len(d) > 253 || !strings.Contains(d, ".") {
			t.Fatalf("%q accepted", d)
		}
		if err := ValidSlug(SlugFor(d)); err != nil {
			t.Fatalf("%q gives site id %q: %v", d, SlugFor(d), err)
		}
	})
}

func FuzzRedirect(f *testing.F) {
	for _, r := range [][2]string{
		{"/old", "/new"}, {"/%2541", "/x"}, {"/a%2Fb", "https://example.com/é"}, {"/x { } ;'", "/y"},
		{"/caf%C3%A9", "/menu?x=1#top"}, {"/100%", "/p"}, {"/a\tb", "/c"}, {"/\u2028", "/c"}, {"/a", "/b%"},
	} {
		f.Add(r[0], r[1], 301, false)
	}
	f.Fuzz(func(t *testing.T, from, to string, code int, noIndex bool) {
		r := NormalizeRedirect(agentproto.Redirect{From: from, To: to, Code: code})
		if ValidRedirect(r, noIndex) != nil {
			return
		}
		if again := NormalizeRedirect(r); again != r {
			t.Fatalf("saved %+v, saved again %+v", r, again)
		}
		s := agentproto.SiteSpec{Slug: "shop", Domain: "shop.example.com", Kind: "php", PHP: "8.3", WWW: "apex", NoIndex: noIndex, Redirects: []agentproto.Redirect{r}}
		conf, err := RenderVhost(s, Host{OS: fuzzProfile})
		if err != nil {
			t.Fatal(err)
		}
		blocks := checkNginx(t, conf)
		paths := RedirectPaths(r.From)
		want := make([]string, 0, len(paths))
		for _, p := range paths {
			want = append(want, "location = "+p)
		}
		if noIndex {
			want = append(want, "location = /robots.txt")
		}
		if got := blocks["location ="]; !slices.Equal(got, want) {
			t.Fatalf("redirect %+v: exact locations %q, want %q\n%s", r, got, want, conf)
		}
	})
}

func FuzzSiteSpec(f *testing.F) {
	f.Add("example.com", "www.example.org,shop.example.com", "apex", "php", "8.3", true, true, false)
	f.Add("app.example.com", "", "off", "node", "", false, false, true)
	f.Add("www.example.com", "a.b", "www", "static", "", true, false, false)
	f.Fuzz(func(t *testing.T, domain, aliases, www, kind, php string, tls, force, noIndex bool) {
		s := agentproto.SiteSpec{Slug: SlugFor(domain), Domain: domain, WWW: www, Kind: kind, PHP: php, TLS: tls, ForceHTTPS: force, NoIndex: noIndex}
		if aliases != "" {
			s.Aliases = strings.Split(aliases, ",")
		}
		if IsAppKind(kind) {
			s.App = &agentproto.AppSpec{Version: "22", Command: DefaultAppCommand(kind), Port: AppPort(1), MemoryMB: 512}
			if kind == "python" {
				s.App.Version = ""
			}
		}
		conf, err := RenderVhost(s, Host{OS: fuzzProfile, IPv6: tls})
		if err != nil {
			return
		}
		blocks := checkNginx(t, conf)
		names := map[string]bool{}
		for _, line := range blocks["server_name"] {
			hosts := strings.Fields(strings.TrimPrefix(line, "server_name"))
			for i, n := range hosts {
				if ValidDomain(n) != nil || slices.Contains(hosts[:i], n) {
					t.Fatalf("server_name %q in\n%s", n, conf)
				}
				names[n] = true
			}
		}
		for _, h := range CertHosts(s) {
			if !names[h] {
				t.Fatalf("%s not served:\n%s", h, conf)
			}
		}
		if len(names) != len(CertHosts(s)) {
			t.Fatalf("served %v, want %v", names, CertHosts(s))
		}
	})
}

var fuzzProfile = func() *platform.Profile {
	p, ok := platform.ByKey("ubuntu-24.04")
	if !ok {
		panic("no ubuntu-24.04 profile")
	}
	return p
}()

// checkNginx reads conf the way Nginx tokenizes it and fails unless every
// quote and block is closed and every directive ends. It returns the
// directives grouped by name, one string per directive.
func checkNginx(t *testing.T, conf []byte) map[string][]string {
	t.Helper()
	words, err := nginxWords(string(conf))
	if err != nil {
		t.Fatalf("%v:\n%s", err, conf)
	}
	out := map[string][]string{}
	depth := 0
	var stmt []string
	for _, w := range words {
		switch w {
		case "{", ";":
			if len(stmt) == 0 {
				t.Fatalf("empty directive before %q:\n%s", w, conf)
			}
			key := stmt[0]
			if key == "location" && len(stmt) > 1 && stmt[1] == "=" {
				key = "location ="
			}
			out[key] = append(out[key], strings.Join(stmt, " "))
			stmt = nil
			if w == "{" {
				depth++
			}
		case "}":
			if len(stmt) != 0 || depth == 0 {
				t.Fatalf("unexpected } after %q:\n%s", stmt, conf)
			}
			depth--
		default:
			stmt = append(stmt, w)
		}
	}
	if depth != 0 || len(stmt) != 0 {
		t.Fatalf("unclosed block or directive %q:\n%s", stmt, conf)
	}
	return out
}

func nginxWords(conf string) ([]string, error) {
	var words []string
	for i := 0; i < len(conf); {
		c := conf[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '#':
			for i < len(conf) && conf[i] != '\n' {
				i++
			}
		case c == '{' || c == '}' || c == ';':
			words = append(words, string(c))
			i++
		case c == '"' || c == '\'':
			var b strings.Builder
			j := i + 1
			for ; j < len(conf) && conf[j] != c; j++ {
				if conf[j] == '\\' && j+1 < len(conf) {
					j++
				}
				b.WriteByte(conf[j])
			}
			if j == len(conf) {
				return nil, fmt.Errorf("unclosed quote at byte %d", i)
			}
			words = append(words, b.String())
			i = j + 1
		default:
			j := i
			for j < len(conf) && !strings.ContainsRune(" \t\n\r{};\"'", rune(conf[j])) {
				j++
			}
			words = append(words, conf[i:j])
			i = j
		}
	}
	return words, nil
}
