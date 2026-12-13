//go:build linux

package fsworker

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"golang.org/x/sys/unix"
)

func setup(t *testing.T) (*Worker, string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "home")
	outside := filepath.Join(base, "secret.txt")
	if err := os.MkdirAll(filepath.Join(root, "public", "css"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "public", "index.php"), []byte("<?php echo 1;"), 0o644)
	os.WriteFile(outside, []byte("TOP SECRET"), 0o600)
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, root, outside
}

func code(err error) string {
	var fe *Error
	if errors.As(err, &fe) {
		return fe.Code
	}
	return ""
}

func TestListAndRead(t *testing.T) {
	w, _, _ := setup(t)
	res, err := w.List("public")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Entries[0].Name != "css" || res.Entries[0].Type != "dir" || res.Entries[1].Name != "index.php" || res.Entries[1].Mode != "0644" {
		t.Fatalf("entries %+v", res.Entries)
	}
	f, e, err := w.Read("public/index.php", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "<?php echo 1;" || e.Size != 13 {
		t.Fatalf("read %q %+v", b, e)
	}
	if _, _, err := w.Read("public/index.php", 5); code(err) != "too_large" {
		t.Errorf("size cap: %v", err)
	}
	if _, _, err := w.Read("public", 0); code(err) != "invalid" {
		t.Errorf("read a folder: %v", err)
	}
	if _, err := w.List("nope"); code(err) != "not_found" {
		t.Errorf("missing folder: %v", err)
	}
}

func TestPathsCannotEscape(t *testing.T) {
	w, root, outside := setup(t)
	if res, err := w.List("../../.."); err != nil || len(res.Entries) != 1 || res.Entries[0].Name != "public" {
		t.Fatalf("../ listing: %+v %v", res, err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "public", "leak")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.Read("public/leak", 0); err == nil {
		t.Fatal("read through a symlink outside the root")
	}
	if _, err := w.Write("public/leak", strings.NewReader("x"), true, 0); err == nil {
		if b, _ := os.ReadFile(outside); string(b) != "TOP SECRET" {
			t.Fatal("wrote through a symlink outside the root")
		}
	}
	if b, _ := os.ReadFile(outside); string(b) != "TOP SECRET" {
		t.Fatal("outside file changed")
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "public", "up")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.List("public/up"); err == nil {
		t.Fatal("listed a folder outside the root")
	}
	if _, err := w.Write("public/up/new.txt", strings.NewReader("x"), false, 0); err == nil {
		t.Fatal("created a file outside the root")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(outside), "new.txt")); err == nil {
		t.Fatal("file created outside")
	}
	os.Symlink("index.php", filepath.Join(root, "public", "alias.php"))
	if f, _, err := w.Read("public/alias.php", 0); err != nil {
		t.Fatalf("in-root symlink: %v", err)
	} else {
		f.Close()
	}
	if _, err := w.Delete([]string{"public/leak", "public/up"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("deleting a link removed its target")
	}
	for _, p := range []string{"", "/", ".", "a\x00b"} {
		if _, err := w.Delete([]string{p}); err == nil {
			t.Errorf("deleted %q", p)
		}
	}
}

func TestWriteAtomicAndConflicts(t *testing.T) {
	w, root, _ := setup(t)
	if _, err := w.Write("public/index.php", strings.NewReader("new"), false, 0); code(err) != "exists" {
		t.Fatalf("overwrite without permission: %v", err)
	}
	st, _ := w.Stat("public/index.php")
	os.Chmod(filepath.Join(root, "public", "index.php"), 0o600)
	st, _ = w.Stat("public/index.php")
	if _, err := w.Write("public/index.php", strings.NewReader("stale"), true, st.Entry.ModTime-1); code(err) != "conflict" {
		t.Fatalf("stale save accepted: %v", err)
	}
	res, err := w.Write("public/index.php", strings.NewReader("<?php echo 2;"), true, st.Entry.ModTime)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Mode != "0600" {
		t.Errorf("mode not kept: %s", res.Entry.Mode)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "public", "index.php")); string(b) != "<?php echo 2;" {
		t.Fatal("content not written")
	}
	entries, _ := os.ReadDir(filepath.Join(root, "public"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) {
			t.Fatal("temporary file left behind")
		}
	}
}

func TestMkdirRenameCopyChmodDelete(t *testing.T) {
	w, root, _ := setup(t)
	if _, err := w.Mkdir("public/a/b/c"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Mkdir("public/a"); code(err) != "exists" {
		t.Errorf("mkdir existing: %v", err)
	}
	if _, err := w.Rename("public/index.php", "public/a/index.php"); err != nil {
		t.Fatal(err)
	}
	w.Write("public/x.txt", strings.NewReader("x"), false, 0)
	if _, err := w.Rename("public/x.txt", "public/a/index.php"); code(err) != "exists" {
		t.Errorf("rename over existing: %v", err)
	}
	if _, err := w.Copy("public/a", "public/a2"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "public", "a2", "b", "c")); err != nil {
		t.Error("copy missed a folder")
	}
	if _, err := w.Copy("public/a", "public/a/inside"); code(err) != "invalid" {
		t.Errorf("copy into itself: %v", err)
	}
	if _, err := w.Chmod("public/a/index.php", 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Chmod("public/a/index.php", 0o4755); code(err) != "invalid" {
		t.Errorf("setuid allowed: %v", err)
	}
	res, err := w.Delete([]string{"public/a", "public/a2"})
	if err != nil || res.Count != 2 {
		t.Fatal(res, err)
	}
	if _, err := os.Stat(filepath.Join(root, "public", "a")); !os.IsNotExist(err) {
		t.Error("folder not deleted")
	}
}

func zipOf(t *testing.T, files map[string]string, links map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		f, _ := zw.Create(name)
		io.WriteString(f, body)
	}
	for name, target := range links {
		h := &zip.FileHeader{Name: name}
		h.SetMode(os.ModeSymlink | 0o777)
		f, _ := zw.CreateHeader(h)
		io.WriteString(f, target)
	}
	zw.Close()
	return buf.Bytes()
}

func TestExtractIsContained(t *testing.T) {
	w, root, outside := setup(t)
	data := zipOf(t, map[string]string{
		"site/index.html":    "hello",
		"site/assets/app.js": "js",
		"../../evil.txt":     "escaped",
		"/abs/evil.txt":      "absolute",
	}, map[string]string{"site/link": outside})
	w.Write("public/upload.zip", bytes.NewReader(data), false, 0)
	res, err := w.Extract("public/upload.zip", "public/out", false)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "public", "out", "site", "assets", "app.js")); string(b) != "js" {
		t.Fatal("archive content missing")
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); err == nil {
		t.Fatal("zip-slip wrote outside the target")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "evil.txt")); err == nil {
		t.Fatal("zip-slip wrote outside the root")
	}
	if _, err := os.Lstat(filepath.Join(root, "public", "out", "site", "link")); err == nil {
		t.Fatal("archive symlink was created")
	}
	if res.Count != 4 {
		t.Errorf("count %d", res.Count)
	}

	var tbuf bytes.Buffer
	gz := gzip.NewWriter(&tbuf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: "dir/a.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	tw.Write([]byte("a"))
	tw.WriteHeader(&tar.Header{Name: "dir/dev", Typeflag: tar.TypeChar})
	tw.Close()
	gz.Close()
	w.Write("public/t.tar.gz", &tbuf, false, 0)
	if _, err := w.Extract("public/t.tar.gz", "public/t", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "public", "t", "dir", "a.txt")); string(b) != "a" {
		t.Fatal("tar content missing")
	}
	if _, err := w.Extract("public/index.php", "public/x", false); code(err) != "invalid" {
		t.Errorf("non-archive: %v", err)
	}
}

func TestZipAndCompress(t *testing.T) {
	w, root, _ := setup(t)
	var buf bytes.Buffer
	n, err := w.WriteZip([]string{"public"}, &buf)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "public/,public/css/,public/index.php" {
		t.Errorf("zip names %v", names)
	}
	res, err := w.Compress([]string{"public/index.php", "public/css"}, "public/backup.zip")
	if err != nil || res.Count != 1 {
		t.Fatal(res, err)
	}
	if st, _ := os.Stat(filepath.Join(root, "public", "backup.zip")); st == nil || st.Size() == 0 {
		t.Fatal("compressed file missing")
	}
}

func TestCompressIntoTheFolderBeingZipped(t *testing.T) {
	w, root, _ := setup(t)
	if _, err := w.Compress([]string{"public"}, "public/all.zip"); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(filepath.Join(root, "public", "all.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "public/,public/css/,public/index.php" {
		t.Errorf("zip names %v", names)
	}
}

func TestCompressReportsWhyTheZipCouldNotBeSaved(t *testing.T) {
	w, _, _ := setup(t)
	_, err := w.Compress([]string{"public/index.php"}, "public/missing/backup.zip")
	if code(err) != "not_found" {
		t.Fatalf("zip into a missing folder: %v", err)
	}
}

func TestServeProtocol(t *testing.T) {
	w, root, _ := setup(t)
	var out bytes.Buffer
	req, _ := json.Marshal(Request{Op: "write", Path: "public/new.txt"})
	var framed bytes.Buffer
	fw := agentproto.NewFrameWriter(&framed)
	fw.Write([]byte("body bytes"))
	cut := slices.Clone(framed.Bytes())
	fw.Close()
	if err := w.Serve(io.MultiReader(bytes.NewReader(append(req, '\n')), &framed), &out); err != nil {
		t.Fatal(err)
	}
	var res Response
	json.Unmarshal(out.Bytes(), &res)
	if !res.OK || res.Entry.Size != 10 {
		t.Fatalf("write response %s", out.String())
	}
	out.Reset()
	req, _ = json.Marshal(Request{Op: "write", Path: "public/cut.txt"})
	w.Serve(io.MultiReader(bytes.NewReader(append(req, '\n')), bytes.NewReader(cut)), &out)
	if strings.Contains(out.String(), `"ok":true`) || len(entriesIn(t, filepath.Join(root, "public"), "cut")) > 0 {
		t.Fatalf("an upload without its end mark was saved: %s", out.String())
	}
	out.Reset()
	req, _ = json.Marshal(Request{Op: "read", Path: "public/new.txt"})
	w.Serve(bytes.NewReader(append(req, '\n')), &out)
	header, body, _ := strings.Cut(out.String(), "\n")
	if !strings.Contains(header, `"ok":true`) || body != "body bytes" {
		t.Fatalf("read: %q %q", header, body)
	}
	out.Reset()
	req, _ = json.Marshal(Request{Op: "read", Path: "public/missing"})
	w.Serve(bytes.NewReader(append(req, '\n')), &out)
	if !strings.Contains(out.String(), `"code":"not_found"`) {
		t.Fatalf("missing: %s", out.String())
	}
	for _, paths := range [][]string{{"public/missing"}, {"public", "../../etc"}, {"/etc/passwd"}} {
		out.Reset()
		req, _ = json.Marshal(Request{Op: "zip", Paths: paths})
		w.Serve(bytes.NewReader(append(req, '\n')), &out)
		if !strings.Contains(out.String(), `"code":"not_found"`) && !strings.Contains(out.String(), `"code":"invalid"`) {
			t.Fatalf("zip of %v answered %.200q", paths, out.String())
		}
	}
}

func TestWalkFallback(t *testing.T) {
	walkOnly.Store(true)
	t.Cleanup(func() { walkOnly.Store(false) })
	t.Run("list", TestListAndRead)
	t.Run("escape", func(t *testing.T) {
		w, root, outside := setup(t)
		if err := os.Symlink(outside, filepath.Join(root, "public", "leak")); err != nil {
			t.Fatal(err)
		}
		if _, _, err := w.Read("public/leak", 0); err == nil {
			t.Fatal("read through a symlink")
		}
		if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "public", "up")); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write("public/up/new.txt", strings.NewReader("x"), false, 0); err == nil {
			t.Fatal("wrote through a symlinked folder")
		}
		if res, err := w.List("../.."); err != nil || len(res.Entries) != 1 {
			t.Fatalf("../ listing: %+v %v", res, err)
		}
		if _, err := w.Delete([]string{"public/leak", "public/up"}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(outside); err != nil {
			t.Fatal("deleting a link removed its target")
		}
	})
	t.Run("write", TestWriteAtomicAndConflicts)
	t.Run("ops", TestMkdirRenameCopyChmodDelete)
	t.Run("extract", TestExtractIsContained)
	t.Run("zip", TestZipAndCompress)
}

func TestExtractStopsBeforeTheDiskFills(t *testing.T) {
	w, _, _ := setup(t)
	data := zipOf(t, map[string]string{"a.txt": "a", "b.txt": "b"}, nil)
	w.Write("public/up.zip", bytes.NewReader(data), false, 0)
	w.FreeBytes = func() (uint64, error) { return 200 << 20, nil }
	if _, err := w.Extract("public/up.zip", "public/out", false); code(err) != "no_space" {
		t.Fatalf("extract on a nearly full disk: %v", err)
	}
	w.FreeBytes = func() (uint64, error) { return 5 << 30, nil }
	if _, err := w.Extract("public/up.zip", "public/out", true); err != nil {
		t.Fatalf("extract with room: %v", err)
	}
}

func TestMapErrFullDisk(t *testing.T) {
	for _, e := range []error{unix.ENOSPC, unix.EDQUOT} {
		var fe *Error
		if !errors.As(mapErr(e, "x"), &fe) || fe.Code != "no_space" {
			t.Errorf("%v: %+v", e, fe)
		}
	}
}

func TestTreeWalksSeeWholeFolders(t *testing.T) {
	w, root, _ := setup(t)
	big := filepath.Join(root, "public", "cache")
	if err := os.Mkdir(big, 0o755); err != nil {
		t.Fatal(err)
	}
	defer func(l int) { listLimit = l }(listLimit)
	listLimit = 10
	n := listLimit + 1
	for i := range n {
		f, err := os.Create(filepath.Join(big, fmt.Sprintf("f%02d", i)))
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	var buf bytes.Buffer
	if _, err := w.WriteZip([]string{"public/cache"}, &buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(zr.File); got != n+1 {
		t.Errorf("zip has %d entries, want %d", got, n+1)
	}
	if _, err := w.Copy("public/cache", "public/cache2"); err != nil {
		t.Fatal(err)
	}
	if names, _ := os.ReadDir(filepath.Join(root, "public", "cache2")); len(names) != n {
		t.Errorf("copy has %d files, want %d", len(names), n)
	}
}

// A site user's links to files and folders outside the site never bring their contents into a
// ZIP the owner downloads or an archive made in the site.
func TestArchivesDoNotFollowLinksOut(t *testing.T) {
	w, root, outside := setup(t)
	for name, target := range map[string]string{"leak": outside, "up": filepath.Dir(outside)} {
		if err := os.Symlink(target, filepath.Join(root, "public", name)); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := w.WriteZip([]string{"public"}, &buf); err != nil {
		t.Fatal(err)
	}
	expectOnlyInside(t, "the download", buf.Bytes())
	if _, err := w.Compress([]string{"public"}, "public.zip"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "public.zip"))
	if err != nil {
		t.Fatal(err)
	}
	expectOnlyInside(t, "the archive", b)
}

func expectOnlyInside(t *testing.T, what string, archive []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		rc, _ := f.Open()
		c, _ := io.ReadAll(rc)
		rc.Close()
		if strings.Contains(string(c), "TOP SECRET") || strings.HasPrefix(f.Name, "public/up/") {
			t.Fatalf("%s holds %s from outside the site", what, f.Name)
		}
	}
}

func entriesIn(t *testing.T, dir, part string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range des {
		if strings.Contains(d.Name(), part) || strings.HasPrefix(d.Name(), tempPrefix) {
			names = append(names, d.Name())
		}
	}
	return names
}

type arrivesMeanwhile struct {
	path string
	done bool
}

func (r *arrivesMeanwhile) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	if err := os.WriteFile(r.path, []byte("someone else's"), 0o644); err != nil {
		return 0, err
	}
	return copy(p, "mine"), nil
}

func TestWriteNeverReplacesAFileThatArrivedMeanwhile(t *testing.T) {
	w, root, _ := setup(t)
	target := filepath.Join(root, "public", "report.txt")
	if _, err := w.Write("public/report.txt", &arrivesMeanwhile{path: target}, false, 0); err == nil {
		t.Fatal("the upload replaced a file that arrived while it ran")
	}
	if b, _ := os.ReadFile(target); string(b) != "someone else's" {
		t.Fatalf("report.txt holds %q", b)
	}
	if left := entriesIn(t, filepath.Join(root, "public"), "report"); !slices.Equal(left, []string{"report.txt"}) {
		t.Fatalf("left behind: %v", left)
	}
}
