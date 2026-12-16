package stack

import (
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestWebFolder(t *testing.T) {
	for _, ok := range []string{"", "public", "web", "public_html", "app/webroot", "a/b/c", "v1.2-x"} {
		if err := ValidWebFolder(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"/public", "public/", "..", "a/../b", ".", "./web", "a//b", ".hidden", "a/b/c/d", "we b", "web\n", `web\x`, "${x}", "a;b", strings.Repeat("a", 101)} {
		if err := ValidWebFolder(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}

	s := agentproto.SiteSpec{Slug: "shop", Domain: "shop.example", Kind: "php", PHP: "8.3", WWW: "off", WebFolder: "public"}
	v, err := RenderVhost(s, Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	// Symlinks are checked from the site's files on, so the web folder itself cannot be a link to
	// another site's files.
	for _, want := range []string{"root /home/s_shop/public/public;", "disable_symlinks if_not_owner from=/home/s_shop/public;"} {
		if !strings.Contains(string(v), want) {
			t.Errorf("no %q in\n%s", want, v)
		}
	}
	s.Kind, s.PHP = "static", ""
	if _, err := RenderVhost(s, Host{OS: ubuntu(t)}); err != nil {
		t.Errorf("static site: %v", err)
	}
	s.Kind, s.App = "node", &agentproto.AppSpec{Version: NodeMajors()[0], Command: "npm start", Port: AppPortBase + 1, MemoryMB: 512}
	if err := ValidateSite(s); err == nil {
		t.Error("an app site took a web folder")
	}
	s.Kind, s.App, s.PHP, s.WebFolder = "php", nil, "8.3", "../x"
	if err := ValidateSite(s); err == nil {
		t.Error("ValidateSite took a bad web folder")
	}
}
