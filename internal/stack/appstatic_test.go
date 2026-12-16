package stack

import (
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestAppStatic(t *testing.T) {
	app := func(static ...agentproto.StaticDir) agentproto.SiteSpec {
		return agentproto.SiteSpec{Slug: "dj", Domain: "dj.example", Kind: "python", WWW: "off",
			App: &agentproto.AppSpec{Command: "gunicorn app:app", Port: AppPortBase + 1, MemoryMB: 512, Static: static}}
	}
	for _, ok := range [][]agentproto.StaticDir{
		{{Path: "/static/", Folder: "staticfiles"}},
		{{Path: "/_next/static/", Folder: ".next/static"}, {Path: "/media/", Folder: "media"}},
		{{Path: "/assets/v1/", Folder: "public/build/assets"}},
	} {
		if err := ValidateSite(app(ok...)); err != nil {
			t.Errorf("%v refused: %v", ok, err)
		}
	}
	bad := [][]agentproto.StaticDir{
		{{Path: "/", Folder: "public"}},                                    // would hide the whole app
		{{Path: "/static", Folder: "staticfiles"}},                         // no trailing slash: /static../ would escape
		{{Path: "static/", Folder: "staticfiles"}},                         // not a URL path
		{{Path: "/a/../b/", Folder: "staticfiles"}},                        // ..
		{{Path: "/.well-known/", Folder: "wk"}},                            // certificates
		{{Path: "/st atic/", Folder: "staticfiles"}},                       // space
		{{Path: "/static/", Folder: ""}},                                   // no folder
		{{Path: "/static/", Folder: "../other"}},                           // outside the app
		{{Path: "/static/", Folder: "/etc"}},                               // absolute
		{{Path: "/static/", Folder: "a/./b"}},                              // .
		{{Path: "/static/", Folder: "a/b/c/d/e"}},                          // too deep
		{{Path: "/static/", Folder: "s;deny all"}},                         // not a name
		{{Path: "/static/", Folder: "a"}, {Path: "/static/", Folder: "b"}}, // twice
		{{Path: "/a/", Folder: "a"}, {Path: "/b/", Folder: "b"}, {Path: "/c/", Folder: "c"}, {Path: "/d/", Folder: "d"}, {Path: "/e/", Folder: "e"}, {Path: "/f/", Folder: "f"}},
	}
	for _, b := range bad {
		if err := ValidateSite(app(b...)); err == nil {
			t.Errorf("%v accepted", b)
		}
	}

	v, err := RenderVhost(app(agentproto.StaticDir{Path: "/static/", Folder: "staticfiles"}), Host{OS: ubuntu(t)})
	if err != nil {
		t.Fatal(err)
	}
	want := `    location ^~ /static/ {
        alias /home/s_dj/app/staticfiles/;
        location ~ /\. {
            deny all;
        }
    }
`
	if !strings.Contains(string(v), want) || strings.Index(string(v), want) > strings.Index(string(v), "proxy_pass") {
		t.Errorf("no static location before the app's in\n%s", v)
	}
}
