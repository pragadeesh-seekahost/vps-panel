package agent

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func TestWatcher(t *testing.T) {
	w, sys := newTestStack(t)
	sys.users["s_shop"] = true
	home := w.path(stack.HomeDir("shop"))
	for _, d := range []string{"public/wp-content", "tmp", "logs"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, w.path(clamscanBin), "")
	sec := &SecurityOps{Stack: w, StateDir: "/var/lib/skpanel", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := os.MkdirAll(w.path(sec.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var checked []string
	var quarantined []string
	wt := &Watcher{Sec: sec, Log: sec.Log,
		Check: func(_ context.Context, slug string, rels []string) ([]agentproto.MalwareFinding, error) {
			mu.Lock()
			defer mu.Unlock()
			var found []agentproto.MalwareFinding
			for _, r := range rels {
				checked = append(checked, slug+":"+r)
				if b, _ := os.ReadFile(filepath.Join(home, r)); strings.Contains(string(b), "eval($_POST") {
					found = append(found, agentproto.MalwareFinding{Path: r, Signature: "Skpanel.PHP.Backdoor.EvalPost"})
				}
			}
			return found, nil
		},
		Quarantine: func(_ context.Context, slug, rel string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			quarantined = append(quarantined, rel)
			return "00112233aabbccdd", os.Remove(filepath.Join(home, rel))
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = wt.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })

	waitUntil := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				mu.Lock()
				defer mu.Unlock()
				t.Fatalf("timed out waiting for %s; checked %v, quarantined %v", what, checked, quarantined)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	wasChecked := func(rel string) bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.Contains(checked, "shop:"+rel)
	}
	waitUntil("the site to be watched", func() bool { return wt.Status().Sites == 1 && sec.watch.Load() == wt })

	// A new file, however it arrives, is checked.
	mustWrite(t, filepath.Join(home, "public/index.php"), "<?php echo 1;")
	waitUntil("a new file to be checked", func() bool { return wasChecked("public/index.php") })

	// A folder that arrives whole (unpacked, moved in) is checked file by file.
	mustWrite(t, filepath.Join(home, "plugin-tmp/inc/x.php"), "<?php echo 2;")
	if err := os.Rename(filepath.Join(home, "plugin-tmp"), filepath.Join(home, "public/wp-content/plugin")); err != nil {
		t.Fatal(err)
	}
	waitUntil("a folder moved in to be checked", func() bool { return wasChecked("public/wp-content/plugin/inc/x.php") })

	// A backdoor goes to quarantine and is kept as an event for the panel.
	mustWrite(t, filepath.Join(home, "public/wp-content/plugin/shell.php"), `<?php eval($_POST["c"]);`)
	waitUntil("the backdoor to be quarantined", func() bool { return len(wt.Status().Events) == 1 })
	ev := wt.Status().Events[0]
	if ev.Slug != "shop" || ev.Path != "public/wp-content/plugin/shell.php" || ev.QuarantineID != "00112233aabbccdd" || ev.Signature != "Skpanel.PHP.Backdoor.EvalPost" {
		t.Fatalf("event: %+v", ev)
	}
	// Kept across a restart of the agent until acknowledged.
	if got := (&Watcher{Sec: sec}).Status().Events; len(got) != 1 {
		t.Fatalf("event not kept on disk: %+v", got)
	}
	if err := wt.Ack(ev.Seq); err != nil || len(wt.Status().Events) != 0 {
		t.Fatalf("ack: %v %+v", err, wt.Status().Events)
	}

	// Logs, temporary files and installed dependencies are not followed.
	mustWrite(t, filepath.Join(home, "tmp/cache.php"), "x")
	mustWrite(t, filepath.Join(home, "logs/access.log"), "x")
	mustWrite(t, filepath.Join(home, "public/node_modules/a/index.js"), "x")
	// A file an upload check owns is left to it.
	wt.Claim("shop", "public/upload.php")
	mustWrite(t, filepath.Join(home, "public/upload.php"), `<?php eval($_POST["u"]);`)
	// A file restored or ignored on purpose is not caught again.
	mustWrite(t, filepath.Join(home, "public/tool.php"), `<?php eval($_POST["admin"]);`)
	if err := wt.Allow("shop", "public/tool.php"); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(home, "public/tool.php"), `<?php eval($_POST["admin"]);`)
	mustWrite(t, filepath.Join(home, "public/marker.php"), "<?php echo 3;")
	waitUntil("the marker to be checked", func() bool { return wasChecked("public/marker.php") })
	time.Sleep(watchBatch + 500*time.Millisecond)
	for _, rel := range []string{"tmp/cache.php", "logs/access.log", "public/node_modules/a/index.js", "public/upload.php"} {
		if wasChecked(rel) {
			t.Errorf("%s was checked", rel)
		}
	}
	mu.Lock()
	if slices.Contains(quarantined, "public/tool.php") {
		t.Error("an allowed file was quarantined")
	}
	mu.Unlock()
	if _, err := os.Stat(filepath.Join(home, "public/tool.php")); err != nil {
		t.Errorf("allowed file: %v", err)
	}

	// Without the scanner nothing is watched.
	if err := os.Remove(w.path(clamscanBin)); err != nil {
		t.Fatal(err)
	}
	wt.refresh()
	if st := wt.Status(); st.Sites != 0 || st.Folders != 0 {
		t.Fatalf("still watching without a scanner: %+v", st)
	}
}

// A staging copy is checked once, when it becomes the public folder, not
// while it is unpacked.
func TestWatchSkipsStagingFolders(t *testing.T) {
	for rel, want := range map[string]bool{".skp-copy-ab12": true, ".skp-old-ab12": true, "public": false, "public/.skp-copy-x": false, "logs": true} {
		if got := skipDir(rel); got != want {
			t.Errorf("skipDir(%q) = %v, want %v", rel, got, want)
		}
	}
}
