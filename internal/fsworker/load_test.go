package fsworker

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A folder of 100,000 files (a cache plugin's folder, say): listing stops at the limit, a zip
// or a delete refuses or finishes, each in bounded time and memory. Run with SKPANEL_LOAD_TEST=1.
func TestHugeFolderLoad(t *testing.T) {
	if os.Getenv("SKPANEL_LOAD_TEST") != "1" {
		t.Skip("load test: set SKPANEL_LOAD_TEST=1")
	}
	const files = 100_000
	w, root, _ := setup(t)
	dir := filepath.Join(root, "public", "cache")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range files {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("page-%06d.html", i)), []byte("cached"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	measure(t, "list", func() {
		res, err := w.List("public/cache")
		if err != nil || !res.Truncated || len(res.Entries) != listLimit {
			t.Fatalf("list: %d entries, truncated %v, %v", len(res.Entries), res.Truncated, err)
		}
	})
	measure(t, "zip", func() {
		if _, err := w.WriteZip([]string{"public/cache"}, io.Discard); code(err) != "too_large" {
			t.Fatalf("zip of %d files: %v, want too_large", files, err)
		}
	})
	measure(t, "delete", func() {
		if _, err := w.Delete([]string{"public/cache"}); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("cache folder still there: %v", err)
	}
}

func measure(t *testing.T, what string, f func()) {
	t.Helper()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	f()
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	allocated := (after.TotalAlloc - before.TotalAlloc) >> 20
	t.Logf("%s: %v, %d MB allocated, heap %d MB", what, took.Round(time.Millisecond), allocated, after.HeapInuse>>20)
	if took > 30*time.Second || after.HeapInuse > 256<<20 {
		t.Fatalf("%s took %v with %d MB heap", what, took, after.HeapInuse>>20)
	}
}
