package agent

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// A Composer that does not match its published checksum is never written, and PHP still installs.
func TestComposerChecksum(t *testing.T) {
	w, _ := newTestStack(t)
	fetched := ""
	w.Fetch = func(_ context.Context, url string) ([]byte, error) {
		fetched = url
		return []byte("not the real composer"), nil
	}
	if _, err := w.ensureComposer(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered Composer accepted: %v", err)
	}
	if fetched != composerRelease.URL {
		t.Errorf("fetched %s", fetched)
	}
	out, err := w.Install(context.Background(), agentproto.StackInstallParams{Component: "php", PHP: "8.3"})
	if err != nil || !strings.Contains(out.Output, "Composer is not installed yet") {
		t.Fatalf("PHP install: %v\n%s", err, out.Output)
	}
	for _, p := range []string{composerPath(), stack.ToolsBinDir + "/composer"} {
		if _, err := os.Stat(w.path(p)); err == nil {
			t.Errorf("%s written for a tampered download", p)
		}
	}
}

// fakeComposer pins a release whose contents the test serves, and counts the downloads.
func fakeComposer(t *testing.T, w *WebStack, version string) *int {
	t.Helper()
	body := []byte("composer " + version)
	saved := composerRelease
	composerRelease = pinnedDownload{Version: version, URL: "https://example.test/composer-" + version, SHA256: sha256Hex(body)}
	t.Cleanup(func() { composerRelease = saved })
	n := 0
	w.Fetch = func(_ context.Context, url string) ([]byte, error) {
		n++
		if url != composerRelease.URL {
			t.Errorf("fetched %s", url)
		}
		return body, nil
	}
	return &n
}

func TestComposerInstall(t *testing.T) {
	w, _ := newTestStack(t)
	ctx := context.Background()
	downloads := fakeComposer(t, w, "9.0.0")
	if changed, err := w.ensureComposer(ctx); err != nil || !changed {
		t.Fatalf("first install: %v %v", changed, err)
	}
	cmd := w.path(stack.ToolsBinDir + "/composer")
	if b, _ := os.ReadFile(cmd); string(b) != "#!/bin/sh\n# Managed by skpanel: Composer for website terminals and cron jobs.\nexec php /usr/local/lib/skpanel/composer-9.0.0.phar \"$@\"\n" {
		t.Fatalf("composer command:\n%s", b)
	}
	if st, _ := os.Stat(cmd); st.Mode().Perm() != 0o755 {
		t.Errorf("composer command mode %v", st.Mode().Perm())
	}
	if changed, err := w.ensureComposer(ctx); err != nil || changed || *downloads != 1 {
		t.Fatalf("second run: changed %v, %d downloads, %v", changed, *downloads, err)
	}

	old := composerPath()
	fakeComposer(t, w, "9.1.0")
	if changed, err := w.ensureComposer(ctx); err != nil || !changed {
		t.Fatalf("upgrade: %v %v", changed, err)
	}
	if _, err := os.Stat(w.path(old)); err == nil {
		t.Error("the old Composer was left behind")
	}
	if b, _ := os.ReadFile(cmd); !strings.Contains(string(b), "composer-9.1.0.phar") {
		t.Errorf("command not moved to the new version:\n%s", b)
	}
}
