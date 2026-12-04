package fsworker

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
)

type archiveBudget struct {
	files int
	bytes int64
	// checked is bytes at the last free-space check.
	checked int64
	free    func() (uint64, error)
}

// ArchiveReserve stays free while an archive is unpacked: a full disk
// stops the websites and databases too.
const ArchiveReserve uint64 = 1 << 30

// archiveCheckEvery is how much is unpacked between free-space checks.
const archiveCheckEvery = 32 << 20

// space fails once the disk is down to ArchiveReserve. Unpacking stops
// there; what was unpacked so far stays, as the message says.
func (b *archiveBudget) space() error {
	if b.free == nil || b.bytes-b.checked < archiveCheckEvery && b.checked != 0 {
		return nil
	}
	b.checked = max(b.bytes, 1)
	free, err := b.free()
	if err != nil || free >= ArchiveReserve {
		return nil
	}
	return fail("no_space", "the disk is almost full (%d MB free), so unpacking stopped; the files unpacked so far are in the folder. Free up space and extract again", free>>20)
}

func (b *archiveBudget) add(n int64) error {
	b.files++
	b.bytes += n
	if b.files > MaxArchiveFiles {
		return fail("too_large", "more than %d files", MaxArchiveFiles)
	}
	if b.bytes > MaxArchiveBytes {
		return fail("too_large", "more than %d GB", MaxArchiveBytes>>30)
	}
	return b.space()
}

// limitedReader fails instead of silently stopping at the limit, so an
// archive entry larger than it claims is caught (zip bombs).
type limitedReader struct {
	r io.Reader
	b *archiveBudget
}

func (l *limitedReader) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	l.b.bytes += int64(n)
	if l.b.bytes > MaxArchiveBytes {
		return n, fail("too_large", "the archive expands to more than %d GB", MaxArchiveBytes>>30)
	}
	if serr := l.b.space(); serr != nil {
		return n, serr
	}
	return n, err
}

// Extract unpacks a .zip, .tar, .tar.gz or .tgz archive into the folder to.
// Entries are written through the same beneath-the-root checks as every
// other write, so names like "../x" or absolute paths cannot escape; links
// and special files in the archive are skipped.
func (w *Worker) Extract(archive, to string, overwrite bool) (Response, error) {
	f, e, err := w.Read(archive, 0)
	if err != nil {
		return Response{}, err
	}
	defer f.Close()
	if err := w.ensureDir(to); err != nil {
		return Response{}, err
	}
	x := &extractor{w: w, to: to, overwrite: overwrite, b: &archiveBudget{free: w.freeBytes}}
	lower := strings.ToLower(e.Name)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		err = x.zip(f, e.Size, archive)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		err = x.tar(f, true, archive)
	case strings.HasSuffix(lower, ".tar"):
		err = x.tar(f, false, archive)
	default:
		return Response{}, fail("invalid", "only .zip, .tar, .tar.gz and .tgz archives can be extracted")
	}
	if err != nil {
		return Response{Count: x.b.files}, err
	}
	return Response{OK: true, Count: x.b.files}, nil
}

// ensureDir makes the folder p unless it is there already.
func (w *Worker) ensureDir(p string) error {
	_, err := w.Mkdir(p)
	var fe *Error
	if errors.As(err, &fe) && fe.Code == "exists" {
		return nil
	}
	return err
}

type extractor struct {
	w         *Worker
	to        string
	overwrite bool
	b         *archiveBudget
}

func (x *extractor) put(name string, isDir bool, r io.Reader) error {
	rel, err := clean(name)
	if err != nil || rel == "." {
		return nil
	}
	dst := path.Join(x.to, rel)
	if isDir {
		return x.w.ensureDir(dst)
	}
	if err := x.b.add(0); err != nil {
		return err
	}
	if dir := path.Dir(dst); dir != "." {
		if err := x.w.ensureDir(dir); err != nil {
			return err
		}
	}
	_, err = x.w.Write(dst, &limitedReader{r: r, b: x.b}, x.overwrite, 0)
	return err
}

func (x *extractor) zip(f io.ReaderAt, size int64, archive string) error {
	zr, err := zip.NewReader(f, size)
	if err != nil {
		return fail("invalid", "%s is not a valid zip file", archive)
	}
	for _, zf := range zr.File {
		if err := x.zipEntry(zf); err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) zipEntry(zf *zip.File) error {
	mode := zf.Mode()
	if mode.IsDir() {
		return x.put(zf.Name, true, nil)
	}
	if !mode.IsRegular() {
		return nil
	}
	rc, err := zf.Open()
	if err != nil {
		return fail("invalid", "cannot read %s from the archive", zf.Name)
	}
	defer rc.Close()
	return x.put(zf.Name, false, rc)
}

func (x *extractor) tar(f io.Reader, gzipped bool, archive string) error {
	var r io.Reader = bufio.NewReader(f)
	if gzipped {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return fail("invalid", "%s is not a valid gzip file", archive)
		}
		defer gz.Close()
		r = gz
	}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fail("invalid", "the archive is damaged: %v", err)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = x.put(h.Name, true, nil)
		case tar.TypeReg:
			err = x.put(h.Name, false, tr)
		}
		if err != nil {
			return err
		}
	}
}

// WriteZip writes a zip of paths (files and folders, recursively) to out.
func (w *Worker) WriteZip(paths []string, out io.Writer) (int, error) {
	z := &zipper{w: w, zw: zip.NewWriter(out)}
	for _, p := range paths {
		c, err := clean(p)
		if err != nil {
			return z.b.files, err
		}
		name := path.Base(c)
		if c == "." {
			name = "files"
		}
		if err := z.add(c, name); err != nil {
			return z.b.files, err
		}
	}
	return z.b.files, z.zw.Close()
}

type zipper struct {
	w  *Worker
	zw *zip.Writer
	b  archiveBudget
}

func (z *zipper) add(p, name string) error {
	st, err := z.w.Stat(p)
	if err != nil {
		return err
	}
	switch st.Entry.Type {
	case "dir":
		return z.addDir(p, name, st.Entry)
	case "file":
		return z.addFile(p, name, st.Entry)
	}
	return nil
}

func (z *zipper) addDir(p, name string, e *Entry) error {
	if _, err := z.zw.CreateHeader(&zip.FileHeader{Name: name + "/", Modified: time.Unix(0, e.ModTime)}); err != nil {
		return err
	}
	list, err := z.w.List(p)
	if err != nil {
		return err
	}
	for _, c := range list.Entries {
		if err := z.add(path.Join(p, c.Name), name+"/"+c.Name); err != nil {
			return err
		}
	}
	return nil
}

func (z *zipper) addFile(p, name string, e *Entry) error {
	if err := z.b.add(e.Size); err != nil {
		return err
	}
	f, _, err := z.w.Read(p, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Unix(0, e.ModTime)}
	var m uint32
	fmt.Sscanf(e.Mode, "%o", &m)
	h.SetMode(os.FileMode(m))
	zfw, err := z.zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(zfw, f)
	return err
}

// Compress writes a zip of paths to the file to.
func (w *Worker) Compress(paths []string, to string) (Response, error) {
	if _, err := w.Stat(to); err == nil {
		return Response{}, fail("exists", "%s already exists", to)
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	var count int
	go func() {
		n, err := w.WriteZip(paths, pw)
		count = n
		pw.CloseWithError(err)
		done <- err
	}()
	_, werr := w.Write(to, pr, false, 0)
	pr.Close()
	zerr := <-done
	if zerr != nil {
		if werr == nil {
			_, _ = w.Delete([]string{to})
		}
		return Response{}, zerr
	}
	if werr != nil {
		return Response{}, werr
	}
	res, err := w.Stat(to)
	res.Count = count
	return res, err
}
