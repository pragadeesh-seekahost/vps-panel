//go:build linux

package fsworker

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestUsage(t *testing.T) {
	w, root, outside := setup(t)
	write := func(p string, n int) {
		t.Helper()
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, bytes.Repeat([]byte{'x'}, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("public/wp-content/uploads/2024/photo.jpg", 3<<20)
	write("public/backup.zip", 1<<20)
	write("logs/access.log", 100<<10)
	if err := os.Link(filepath.Join(root, "public/backup.zip"), filepath.Join(root, "public/copy.zip")); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(filepath.Dir(outside), "big")
	os.MkdirAll(big, 0o755)
	os.WriteFile(filepath.Join(big, "huge.bin"), bytes.Repeat([]byte{'y'}, 8<<20), 0o644)
	if err := os.Symlink(big, filepath.Join(root, "public/outside")); err != nil {
		t.Fatal(err)
	}

	res, err := w.Usage()
	if err != nil || res.Usage == nil {
		t.Fatalf("usage: %+v %v", res, err)
	}
	u := res.Usage
	if u.Files != 4 {
		t.Errorf("files: %d, want 4 (photo, zip once, log, index.php)", u.Files)
	}
	want := int64(3<<20 + 1<<20 + 100<<10)
	if u.Bytes < want || u.Bytes > want+200<<10 {
		t.Errorf("bytes: %d, want about %d (the outside folder not counted)", u.Bytes, want)
	}
	if len(u.Largest) != 4 || u.Largest[0].Path != "public/wp-content/uploads/2024/photo.jpg" || u.Largest[1].Bytes < 1<<20 {
		t.Errorf("largest files: %+v", u.Largest)
	}
	paths := []string{}
	for _, f := range u.Folders {
		paths = append(paths, f.Path)
	}
	if len(paths) != 3 || paths[0] != "public" || paths[1] != "public/wp-content/uploads/2024" || paths[2] != "logs" {
		t.Errorf("folders: %v", paths)
	}
	if u.Truncated {
		t.Error("truncated")
	}
}

func TestPickFolders(t *testing.T) {
	got := pickFolders(map[string]int64{"a": 100, "a/b": 90, "a/b/c": 50, "d": 10})
	if len(got) != 3 || got[0].Path != "a/b" || got[1].Path != "a/b/c" || got[2].Path != "d" {
		t.Errorf("%+v", got)
	}
	if got := pickFolders(nil); got == nil || len(got) != 0 {
		t.Errorf("no folders: %+v", got)
	}
}

func TestUsageRemovesUploadsCutLongAgo(t *testing.T) {
	w, root, _ := setup(t)
	public := filepath.Join(root, "public")
	old, running := randomName(), randomName()
	for _, name := range []string{old, running} {
		if err := os.WriteFile(filepath.Join(public, name), make([]byte, 1<<20), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(public, old), long, long); err != nil {
		t.Fatal(err)
	}
	res, err := w.Usage()
	if err != nil {
		t.Fatal(err)
	}
	if left := entriesIn(t, public, tempPrefix); !slices.Equal(left, []string{running}) {
		t.Fatalf("left: %v", left)
	}
	if res.Usage.Bytes >= 2<<20 {
		t.Fatalf("usage still counts the removed upload: %d bytes", res.Usage.Bytes)
	}
}

func TestOwnFilesNamedLikeUploadsStay(t *testing.T) {
	w, root, _ := setup(t)
	public := filepath.Join(root, "public")
	name := tempPrefix + "notes.txt"
	if err := os.WriteFile(filepath.Join(public, name), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	long := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(public, name), long, long); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Usage(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(public, name)); err != nil {
		t.Fatalf("the site's own %s was removed: %v", name, err)
	}
	res, err := w.List("public")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Entries, func(e Entry) bool { return e.Name == name }) {
		t.Fatalf("the site's own %s is hidden: %+v", name, res.Entries)
	}
}
