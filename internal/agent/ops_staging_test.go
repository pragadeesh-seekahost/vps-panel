package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func TestCopySite(t *testing.T) {
	w, sys := newTestStack(t)
	sys.users["s_shop"], sys.users["s_shopstg"] = true, true
	// Real tar, without switching users (tests are not root).
	w.Proc = func(ctx context.Context, p Proc) ([]byte, error) {
		p.UID = -1
		return runProc(ctx, p)
	}
	live, stg := w.path(stack.HomeDir("shop")), w.path(stack.HomeDir("shopstg"))
	mustWrite(t, live+"/public/index.php", "<?php echo 'live';")
	mustWrite(t, live+"/public/wp-config.php", "live config")
	mustWrite(t, live+"/public/gone.txt", "only on live")
	mustWrite(t, stg+"/public/index.php", "<?php echo 'staged';")
	mustWrite(t, stg+"/public/wp-config.php", "staging config")
	mustWrite(t, stg+"/public/wp-content/uploads/new.jpg", "picture")
	ctx := context.Background()

	// Pushed to live: the staging files replace live's, live keeps its config.
	res, err := w.CopySite(ctx, agentproto.SiteCopyParams{From: "shopstg", To: "shop", Keep: []string{"wp-config.php"}})
	if err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			return "missing"
		}
		return string(b)
	}
	for p, want := range map[string]string{
		live + "/public/index.php":                  "<?php echo 'staged';",
		live + "/public/wp-config.php":              "live config",
		live + "/public/wp-content/uploads/new.jpg": "picture",
		live + "/public/gone.txt":                   "missing",
	} {
		if got := read(p); got != want {
			t.Errorf("%s = %q, want %q", p, got, want)
		}
	}
	if res.Bytes <= 0 {
		t.Errorf("bytes: %d", res.Bytes)
	}
	if fi, err := os.Stat(live + "/public"); err != nil || fi.Mode().Perm() != 0o750 {
		t.Errorf("public folder: %v %v", fi, err)
	}
	left, _ := filepath.Glob(live + "/.skp-*")
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	// The source is untouched.
	if read(stg+"/public/wp-config.php") != "staging config" {
		t.Error("the source changed")
	}

	// Names to keep are names in the public folder, never paths.
	for _, bad := range []agentproto.SiteCopyParams{
		{From: "shop", To: "shop"},
		{From: "shopstg", To: "shop", Keep: []string{"../etc/passwd"}},
		{From: "shopstg", To: "shop", Keep: []string{"wp-content/x"}},
	} {
		if siteCopyParams(bad).Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	// A copy cut off by a crash is swept when the agent starts.
	if err := os.Mkdir(live+"/.skp-copy-abc", 0o750); err != nil {
		t.Fatal(err)
	}
	w.sweepCopies()
	if _, err := os.Stat(live + "/.skp-copy-abc"); err == nil {
		t.Error("an unfinished copy was not swept")
	}
}
