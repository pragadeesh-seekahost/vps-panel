package stack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// The file is sourced by every bash a cron job starts (BASH_ENV is inherited), so sourcing it again
// must not grow PATH; and the site's PHP comes first.
func TestSiteShellEnv(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(file, RenderSiteShellEnv(agentproto.SiteSpec{Slug: "blog", Kind: "php", PHP: "8.2"}), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/bash", "-c", `. "$F"; . "$F"; echo "$PATH"`)
	cmd.Env = []string{"F=" + file, "PATH=/usr/bin:/bin"}
	out, err := cmd.Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != "/usr/local/lib/skpanel/php8.2/bin:/usr/local/lib/skpanel/bin:/usr/bin:/bin" {
		t.Fatalf("PATH %q %v", got, err)
	}
	for _, s := range []agentproto.SiteSpec{{Slug: "a", Kind: "static"}, {Slug: "b", Kind: "node"}} {
		if RenderSiteShellEnv(s) != nil {
			t.Errorf("%s site without a runtime has a shell environment", s.Kind)
		}
	}
	dir := t.TempDir()
	php := filepath.Join(dir, "php")
	if err := os.WriteFile(php, RenderPHPCommand("/bin/echo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(php, "-r", "a b").Output(); err != nil || string(out) != "-r a b\n" {
		t.Fatalf("php command: %q %v", out, err)
	}
}
