package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func packageIndex(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	for _, n := range names {
		if _, err := zw.Write([]byte("Package: " + n + "\nVersion: 1\nDescription: x\n\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPHPAvailable(t *testing.T) {
	w, _ := newTestStack(t)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	w.Now = func() time.Time { return now }
	var fetched []string
	index := packageIndex(t, w.OS.PHP.Packages("8.2")...)
	w.Fetch = func(_ context.Context, url string) ([]byte, error) {
		fetched = append(fetched, url)
		return index, nil
	}
	ctx := t.Context()
	// 8.3 comes with the release, 8.1 is installed: neither needs the list.
	if !w.phpAvailable(ctx, "8.3") || !w.phpAvailable(ctx, "8.1") || len(fetched) != 0 {
		t.Fatalf("native or installed PHP needs no list: fetched %v", fetched)
	}
	if !w.phpAvailable(ctx, "8.2") {
		t.Error("8.2 is published with every package")
	}
	if w.phpAvailable(ctx, "8.4") {
		t.Error("8.4 is not published")
	}
	if len(fetched) != 1 || !strings.Contains(fetched[0], "/dists/"+w.OS.OS.Codename+"/main/binary-") {
		t.Fatalf("the list is read once per release and architecture: %v", fetched)
	}

	// A version missing one package cannot be installed.
	index = packageIndex(t, append(w.OS.PHP.Packages("8.2"), w.OS.PHP.Packages("8.4")[1:]...)...)
	now = now.Add(phpOfferKeep)
	if w.phpAvailable(ctx, "8.4") {
		t.Error("8.4 without its FPM package is not installable")
	}

	// An unreadable list keeps the last answer and is tried again later.
	w.Fetch = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	now = now.Add(phpOfferKeep)
	if w.phpAvailable(ctx, "8.4") || !w.phpAvailable(ctx, "8.2") {
		t.Error("the last list read is kept while the repository cannot be reached")
	}
}

func TestPHPAvailableUnknown(t *testing.T) {
	w, _ := newTestStack(t)
	// newTestStack cannot download: with no list, an install is allowed to ask apt itself.
	if !w.phpAvailable(t.Context(), "8.4") {
		t.Error("an unknown list must not hide a version")
	}
}

func TestInstallRefusesUnpublishedPHP(t *testing.T) {
	w, fs := newTestStack(t)
	w.Fetch = func(context.Context, string) ([]byte, error) { return packageIndex(t), nil }
	_, err := w.Install(t.Context(), agentproto.StackInstallParams{Component: "php", PHP: "8.4"})
	if err == nil || !strings.Contains(err.Error(), "PHP 8.4 is not published for "+w.OS.Name) {
		t.Fatalf("err = %v", err)
	}
	if fs.ran("systemd-run") || fs.ran("add-apt-repository") {
		t.Error("nothing is installed or added for an unpublished version")
	}
	if st := w.Status(t.Context()); st.PHP[3].Version != "8.4" || st.PHP[3].Available || !st.PHP[2].Available {
		t.Errorf("status: %+v", st.PHP)
	}
}

// On a release that ships only PHP newer than phpMyAdmin supports, and before the extra archive
// publishes older ones, phpMyAdmin says why it cannot be set up.
func TestPMABlockedWithoutSupportedPHP(t *testing.T) {
	p, _, _ := newTestPMA(t)
	for _, v := range []string{"8.1", "8.3"} {
		_ = os.Remove(filepath.Join(p.Stack.Root, "/usr/sbin/php-fpm"+v))
	}
	osNew := *p.Stack.OS
	osNew.Name, osNew.PHP.Native = "Ubuntu 26.04 LTS", "8.5"
	p.Stack.OS = &osNew
	p.Stack.Fetch = func(context.Context, string) ([]byte, error) { return packageIndex(t), nil }

	st := p.Status(t.Context())
	if !strings.Contains(st.Blocked, "none of them can be installed on Ubuntu 26.04 LTS yet") || !strings.Contains(st.Blocked, "supports PHP 8.5") {
		t.Fatalf("blocked = %q", st.Blocked)
	}
	if _, err := p.Install(t.Context()); err == nil || !strings.HasSuffix(err.Error(), st.Blocked) {
		t.Fatalf("install: %v", err)
	}

	// Once the archive publishes PHP 8.4, phpMyAdmin asks for it to be installed instead.
	p.Stack.phpOffer = phpOffer{}
	p.Stack.Fetch = func(context.Context, string) ([]byte, error) {
		return packageIndex(t, osNew.PHP.Packages("8.4")...), nil
	}
	if st := p.Status(t.Context()); st.Blocked != "" {
		t.Fatalf("blocked = %q", st.Blocked)
	}
}
