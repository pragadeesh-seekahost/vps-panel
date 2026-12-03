package stack

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestNormalizeRedirect(t *testing.T) {
	r := NormalizeRedirect(agentproto.Redirect{From: " /caf%C3%A9 ", To: " https://example.com/café "})
	if r.From != "/café" || r.To != "https://example.com/caf%C3%A9" || r.Code != 301 {
		t.Fatalf("normalized: %+v", r)
	}
}

func TestValidRedirect(t *testing.T) {
	good := []agentproto.Redirect{
		{From: "/old", To: "/new", Code: 301},
		{From: "/old-page/", To: "https://example.com/new?x=1#top", Code: 302},
		{From: "/", To: "https://other.example/", Code: 301},
		{From: "/my page", To: "/my%20page-2", Code: 301},
		{From: "/café", To: "/menu", Code: 301},
		{From: "/a{b};c", To: "/x(1)", Code: 301},
	}
	for _, r := range good {
		if err := ValidRedirect(r, false); err != nil {
			t.Errorf("%+v refused: %v", r, err)
		}
	}
	bad := map[string]agentproto.Redirect{
		"no slash":          {From: "old", To: "/new", Code: 301},
		"query in source":   {From: "/old?id=1", To: "/new", Code: 301},
		"quote in source":   {From: `/a"; return 200 "x`, To: "/new", Code: 301},
		"backslash":         {From: `/a\b`, To: "/new", Code: 301},
		"variable source":   {From: "/$host", To: "/new", Code: 301},
		"control":           {From: "/a\nb", To: "/new", Code: 301},
		"dot segments":      {From: "/a/../b", To: "/new", Code: 301},
		"double slash":      {From: "/a//b", To: "/new", Code: 301},
		"acme":              {From: "/.well-known/acme-challenge/x", To: "/new", Code: 301},
		"variable target":   {From: "/old", To: "/new$request_uri", Code: 301},
		"quote in target":   {From: "/old", To: `/new";`, Code: 301},
		"space in target":   {From: "/old", To: "/new page", Code: 301},
		"brace in target":   {From: "/old", To: "/new{x}", Code: 301},
		"bad escape":        {From: "/old", To: "/new%2", Code: 301},
		"no scheme":         {From: "/old", To: "example.com/new", Code: 301},
		"other scheme":      {From: "/old", To: "javascript:alert(1)", Code: 301},
		"protocol relative": {From: "/old", To: "//evil.example/", Code: 301},
		"user info":         {From: "/old", To: "https://user:pw@example.com/", Code: 301},
		"to itself":         {From: "/old", To: "/old/", Code: 301},
		"to itself, query":  {From: "/old/", To: "/old?x=1", Code: 301},
		"code":              {From: "/old", To: "/new", Code: 307},
		"empty target":      {From: "/old", To: "", Code: 301},
	}
	for name, r := range bad {
		if err := ValidRedirect(r, false); err == nil {
			t.Errorf("%s: %+v accepted", name, r)
		}
	}
	if ValidRedirect(agentproto.Redirect{From: "/robots.txt", To: "/x", Code: 301}, true) == nil {
		t.Error("a staging copy's robots.txt redirected")
	}
	if err := ValidRedirects([]agentproto.Redirect{{From: "/a", To: "/b", Code: 301}, {From: "/a/", To: "/c", Code: 301}}, false); err == nil {
		t.Error("the same path redirected twice")
	}
}

// The rendered redirects are accepted by Nginx itself and answer as
// expected: exact paths, with and without the slash, before PHP.
func TestRenderRedirects(t *testing.T) {
	s := agentproto.SiteSpec{Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex", Redirects: []agentproto.Redirect{
		{From: "/old.php", To: "/new", Code: 301},
		{From: "/shop/", To: "https://shop.example.net/?ref=old", Code: 302},
		{From: "/my page", To: "/a%20b", Code: 301},
		// Braces, semicolons and quotes of the other kind stay inside the
		// quoted path.
		{From: "/x { } ;'", To: "/y", Code: 301},
	}}
	out, err := RenderVhost(s, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	conf := string(out)
	for _, want := range []string{
		"location = \"/old.php\" {\n        return 301 \"/new$is_args$args\";",
		"location = \"/old.php/\" {",
		"location = \"/shop\" {\n        return 302 \"https://shop.example.net/?ref=old\";",
		"location = \"/shop/\" {",
		"location = \"/my page\" {\n        return 301 \"/a%20b$is_args$args\";",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("missing %q in:\n%s", want, conf)
		}
	}
	nginxCheck(t, out)

	// A staging copy with redirects: its robots.txt location stays alone.
	s.NoIndex = true
	out, err = RenderVhost(s, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	nginxCheck(t, out)
}

// nginxCheck runs nginx -t on a rendered site, when Nginx is installed.
func nginxCheck(t *testing.T, vhost []byte) {
	t.Helper()
	bin, err := exec.LookPath("nginx")
	if err != nil {
		t.Log("nginx not installed; config not checked by Nginx")
		return
	}
	dir := t.TempDir()
	// nginx -t opens the listening sockets: a free high port, so the test
	// runs without root.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	conf := strings.NewReplacer(ACMESnippet, filepath.Join(dir, "acme.conf"), NginxLogDir, dir,
		"listen 80;", fmt.Sprintf("listen 127.0.0.1:%d;", port)).Replace(string(vhost))
	files := map[string]string{
		"fastcgi_params": "",
		"acme.conf":      "location ^~ /.well-known/acme-challenge/ { root " + dir + "; }\n",
		"site.conf":      conf,
		"nginx.conf": "pid " + dir + "/nginx.pid;\nerror_log " + dir + "/error.log;\nevents {}\nhttp {\n" +
			"    log_format skpanel '$remote_addr';\n    map $http_upgrade $skp_connection_upgrade { default upgrade; '' close; }\n" +
			"    access_log off;\n    client_body_temp_path " + dir + ";\n    proxy_temp_path " + dir + ";\n    fastcgi_temp_path " + dir + ";\n" +
			"    uwsgi_temp_path " + dir + ";\n    scgi_temp_path " + dir + ";\n    include " + dir + "/site.conf;\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command(bin, "-t", "-q", "-p", dir, "-c", filepath.Join(dir, "nginx.conf"), "-e", filepath.Join(dir, "error.log")).CombinedOutput(); err != nil {
		t.Fatalf("nginx -t: %v\n%s\n%s", err, out, conf)
	}
}
