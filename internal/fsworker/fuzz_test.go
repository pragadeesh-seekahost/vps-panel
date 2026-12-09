//go:build linux

package fsworker

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Each line of script is one archive entry: "d name", "f name", "l name>target" or "h name>target".
func archiveOf(script string, zipped bool) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	zw := zip.NewWriter(&buf)
	for _, line := range strings.Split(script, "\n") {
		if len(line) < 3 {
			continue
		}
		name, target, _ := strings.Cut(line[2:], ">")
		h := &tar.Header{Name: name, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(target))}
		switch line[0] {
		case 'd':
			h.Typeflag, h.Mode, h.Size = tar.TypeDir, 0o755, 0
		case 'l':
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, target, 0
		case 'h':
			h.Typeflag, h.Linkname, h.Size = tar.TypeLink, target, 0
		}
		if zipped {
			zh, err := zip.FileInfoHeader(h.FileInfo())
			if err != nil {
				continue
			}
			zh.Name = name
			f, err := zw.CreateHeader(zh)
			if err == nil && h.Typeflag != tar.TypeDir {
				f.Write([]byte(target))
			}
			continue
		}
		if tw.WriteHeader(h) == nil && h.Typeflag == tar.TypeReg {
			tw.Write([]byte(target))
		}
	}
	if zipped {
		zw.Close()
	} else {
		tw.Close()
	}
	return buf.Bytes()
}

func FuzzExtract(f *testing.F) {
	f.Add("d site/\nf site/a.txt>hi\nf ../../evil>x\nf /abs>x", false, false, false)
	f.Add("l site/up>../../..\nf site/up/evil>x\nh site/pw>/etc/passwd", true, false, false)
	f.Add("f escape/x>through the planted link\nf ./../home/public/y>z", false, true, false)
	f.Add("d a/b/../../../c/\nf a/./b//c>1\nf \x00>x", false, false, true)
	f.Add("PK\x03\x04garbage", false, false, true)
	f.Fuzz(func(t *testing.T, script string, zipped, walk, raw bool) {
		walkOnly.Store(walk)
		t.Cleanup(func() { walkOnly.Store(false) })
		w, root, outside := setup(t)
		base := filepath.Dir(root)
		if err := os.Symlink(base, filepath.Join(root, "public", "escape")); err != nil {
			t.Fatal(err)
		}
		data := []byte(script)
		if !raw {
			data = archiveOf(script, zipped)
		}
		name := "public/upload.tar"
		if zipped {
			name = "public/upload.zip"
		}
		if _, err := w.Write(name, bytes.NewReader(data), false, 0); err != nil {
			t.Fatal(err)
		}
		w.Extract(name, "public/out", true)

		if b, err := os.ReadFile(outside); err != nil || string(b) != "TOP SECRET" {
			t.Fatalf("outside file changed: %q %v", b, err)
		}
		above, _ := os.ReadDir(base)
		if len(above) != 2 {
			t.Fatalf("written beside the site: %v", above)
		}
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				t.Fatal(err)
			}
			info, _ := d.Info()
			switch {
			case d.Type()&fs.ModeSymlink != 0 && p != filepath.Join(root, "public", "escape"):
				t.Fatalf("archive made a link: %s", p)
			case d.Type().IsRegular() && info.Sys().(*syscall.Stat_t).Nlink != 1:
				t.Fatalf("archive made a hard link: %s", p)
			}
			return nil
		})
	})
}
