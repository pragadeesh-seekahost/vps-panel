//go:build linux

// Package fsworker performs file operations inside one site's home on
// behalf of the agent. It runs as a separate process with the site user's
// uid and gid (`skpanel fs-worker`), so the kernel's permission checks
// apply, and resolves every path with openat2(RESOLVE_BENEATH) from the
// home directory, so neither ".." nor a symlink can lead outside it.
//
// Protocol: one JSON Request line on stdin, then (for "write") the file's
// bytes until EOF. The worker answers with one JSON Response line on
// stdout, followed (for "read" and "zip") by the data.
package fsworker

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Limits on what one request may do.
const (
	MaxListEntries  = 20000
	MaxArchiveFiles = 50000
	MaxArchiveBytes = 10 << 30
	maxPathLen      = 4096
	resolveFlags    = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS
	tempPrefix      = ".skp-tmp-"
)

type (
	Request  = agentproto.FSRequest
	Entry    = agentproto.FSEntry
	Response = agentproto.FSResponse
)

// Error is a failure with a code the panel maps to a status.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func fail(code, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// Worker serves requests for one root directory.
type Worker struct {
	root int // O_PATH descriptor of the site home
	// FreeBytes reports the space free to the site user; tests set it.
	FreeBytes func() (uint64, error)
}

func (w *Worker) freeBytes() (uint64, error) {
	if w.FreeBytes != nil {
		return w.FreeBytes()
	}
	var st unix.Statfs_t
	if err := unix.Fstatfs(w.root, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// Open prepares a worker for root (which must be a directory).
func Open(root string) (*Worker, error) {
	fd, err := unix.Open(root, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return &Worker{root: fd}, nil
}

func (w *Worker) Close() error { return unix.Close(w.root) }

// clean turns a request path into a relative path inside the root.
func clean(p string) (string, error) {
	if len(p) > maxPathLen || strings.ContainsRune(p, 0) {
		return "", fail("invalid", "invalid path")
	}
	c := path.Clean("/" + p)
	if c == "/" {
		return ".", nil
	}
	return c[1:], nil
}

// split returns the parent directory and final name of a path that must not
// be the root itself.
func split(p string) (string, string, error) {
	c, err := clean(p)
	if err != nil {
		return "", "", err
	}
	if c == "." {
		return "", "", fail("invalid", "that is the top folder")
	}
	dir, name := path.Split(c)
	if dir == "" {
		dir = "."
	}
	return strings.TrimSuffix(dir, "/"), name, nil
}

func mapErr(err error, what string) error {
	var fe *Error
	if errors.As(err, &fe) {
		return err
	}
	switch {
	case errors.Is(err, unix.ENOENT):
		return fail("not_found", "%s does not exist", what)
	case errors.Is(err, unix.EEXIST), errors.Is(err, unix.ENOTEMPTY):
		return fail("exists", "%s already exists", what)
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		return fail("denied", "permission denied: %s", what)
	case errors.Is(err, unix.EXDEV):
		return fail("denied", "%s is outside the site's folder", what)
	case errors.Is(err, unix.ENOTDIR):
		return fail("invalid", "%s is not a folder", what)
	case errors.Is(err, unix.EISDIR):
		return fail("invalid", "%s is a folder", what)
	case errors.Is(err, unix.ENOSPC), errors.Is(err, unix.EDQUOT):
		return fail("error", "the disk is full")
	case errors.Is(err, unix.ELOOP):
		return fail("denied", "%s is a link that points outside the site's folder", what)
	}
	return fail("error", "%s: %v", what, err)
}

// walkOnly makes every lookup use the component-by-component walk; it is
// set when openat2 is unavailable (an old kernel or a seccomp filter that
// predates it) and by tests.
var walkOnly atomic.Bool

// open opens p beneath the root. openat2(RESOLVE_BENEATH) is preferred;
// without it the path is walked one component at a time with O_NOFOLLOW,
// which refuses every symlink (stricter, equally contained).
func (w *Worker) open(p string, flags int, mode uint32) (int, error) {
	c, err := clean(p)
	if err != nil {
		return -1, err
	}
	if !walkOnly.Load() {
		fd, err := unix.Openat2(w.root, c, &unix.OpenHow{Flags: uint64(flags | unix.O_CLOEXEC), Mode: uint64(mode), Resolve: resolveFlags})
		if err == nil {
			return fd, nil
		}
		if !errors.Is(err, unix.ENOSYS) {
			return -1, mapErr(err, displayName(c))
		}
		walkOnly.Store(true)
	}
	fd, err := w.walk(c, flags, mode)
	if err != nil {
		if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) && strings.Contains(c, "/") {
			return -1, fail("denied", "%s goes through a link, which can't be opened here", displayName(c))
		}
		return -1, mapErr(err, displayName(c))
	}
	return fd, nil
}

// walk resolves c (already cleaned: no "..", no leading "/") from the root
// without following any symlink.
func (w *Worker) walk(c string, flags int, mode uint32) (int, error) {
	if c == "." {
		return unix.Openat(w.root, ".", flags|unix.O_CLOEXEC, mode)
	}
	parts := strings.Split(c, "/")
	cur := w.root
	for _, part := range parts[:len(parts)-1] {
		next, err := unix.Openat(cur, part, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if cur != w.root {
			unix.Close(cur)
		}
		if err != nil {
			return -1, err
		}
		cur = next
	}
	fd, err := unix.Openat(cur, parts[len(parts)-1], flags|unix.O_NOFOLLOW|unix.O_CLOEXEC, mode)
	if cur != w.root {
		unix.Close(cur)
	}
	return fd, err
}

func displayName(c string) string {
	if c == "." || c == "" {
		return "the top folder"
	}
	return c
}

// openDir opens p as a directory usable for *at() calls.
func (w *Worker) openDir(p string) (int, error) {
	return w.open(p, unix.O_PATH|unix.O_DIRECTORY, 0)
}

func entryFromStat(name string, st *unix.Stat_t) Entry {
	e := Entry{Name: name, Size: st.Size, Mode: fmt.Sprintf("%04o", st.Mode&0o7777), ModTime: st.Mtim.Nano()}
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFREG:
		e.Type = "file"
	case unix.S_IFDIR:
		e.Type, e.Size = "dir", 0
	case unix.S_IFLNK:
		e.Type = "symlink"
	default:
		e.Type = "other"
	}
	return e
}

func (w *Worker) statAt(dirfd int, name string) (Entry, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return Entry{}, err
	}
	e := entryFromStat(name, &st)
	if e.Type == "symlink" {
		buf := make([]byte, 4096)
		if n, err := unix.Readlinkat(dirfd, name, buf); err == nil {
			e.Target = string(buf[:n])
		}
	}
	return e, nil
}

// List returns a directory's entries, folders first.
func (w *Worker) List(p string) (Response, error) {
	fd, err := w.open(p, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return Response{}, err
	}
	f := os.NewFile(uintptr(fd), "dir")
	defer f.Close()
	names, err := f.Readdirnames(MaxListEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return Response{}, mapErr(err, p)
	}
	res := Response{OK: true, Entries: []Entry{}}
	if len(names) > MaxListEntries {
		names, res.Truncated = names[:MaxListEntries], true
	}
	for _, n := range names {
		if strings.HasPrefix(n, tempPrefix) {
			continue
		}
		e, err := w.statAt(fd, n)
		if err != nil {
			continue // vanished meanwhile
		}
		res.Entries = append(res.Entries, e)
	}
	sort.Slice(res.Entries, func(i, j int) bool {
		a, b := res.Entries[i], res.Entries[j]
		if (a.Type == "dir") != (b.Type == "dir") {
			return a.Type == "dir"
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return res, nil
}

// Stat describes one path (without following a final symlink).
func (w *Worker) Stat(p string) (Response, error) {
	if c, err := clean(p); err != nil {
		return Response{}, err
	} else if c == "." {
		var st unix.Stat_t
		if err := unix.Fstat(w.root, &st); err != nil {
			return Response{}, mapErr(err, p)
		}
		e := entryFromStat("", &st)
		return Response{OK: true, Entry: &e}, nil
	}
	dir, name, err := split(p)
	if err != nil {
		return Response{}, err
	}
	dfd, err := w.openDir(dir)
	if err != nil {
		return Response{}, err
	}
	defer unix.Close(dfd)
	e, err := w.statAt(dfd, name)
	if err != nil {
		return Response{}, mapErr(err, p)
	}
	return Response{OK: true, Entry: &e}, nil
}

// Read opens a regular file for streaming; the caller writes the header.
func (w *Worker) Read(p string, maxBytes int64) (*os.File, Entry, error) {
	fd, err := w.open(p, unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, Entry{}, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		unix.Close(fd)
		return nil, Entry{}, mapErr(err, p)
	}
	e := entryFromStat(path.Base(p), &st)
	if e.Type != "file" {
		unix.Close(fd)
		return nil, e, fail("invalid", "%s is not a file", p)
	}
	if maxBytes > 0 && st.Size > maxBytes {
		unix.Close(fd)
		return nil, e, fail("too_large", "%s is too large to open here (%d bytes)", p, st.Size)
	}
	// Back to blocking reads.
	_ = unix.SetNonblock(fd, false)
	return os.NewFile(uintptr(fd), e.Name), e, nil
}

func randomName() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return tempPrefix + hex.EncodeToString(b)
}

// Write stores r at p atomically: a temporary file in the same folder is
// filled, synced and renamed over the target, keeping its permissions.
func (w *Worker) Write(p string, r io.Reader, overwrite bool, expectMtime int64) (Response, error) {
	dir, name, err := split(p)
	if err != nil {
		return Response{}, err
	}
	dfd, err := w.openDir(dir)
	if err != nil {
		return Response{}, err
	}
	defer unix.Close(dfd)
	mode := uint32(0o644)
	if cur, err := w.statAt(dfd, name); err == nil {
		switch {
		case cur.Type != "file":
			return Response{}, fail("exists", "%s exists and is not a file", p)
		case !overwrite:
			return Response{}, fail("exists", "%s already exists", p)
		case expectMtime != 0 && cur.ModTime != expectMtime:
			return Response{}, fail("conflict", "%s was changed by someone else since you opened it", p)
		}
		var m uint32
		fmt.Sscanf(cur.Mode, "%o", &m)
		mode = m & 0o777
	}
	tmp := randomName()
	fd, err := unix.Openat(dfd, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, mode)
	if err != nil {
		return Response{}, mapErr(err, p)
	}
	f := os.NewFile(uintptr(fd), tmp)
	_, err = io.Copy(f, r)
	if err == nil {
		err = f.Chmod(os.FileMode(mode))
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = unix.Renameat(dfd, tmp, dfd, name)
	}
	if err != nil {
		_ = unix.Unlinkat(dfd, tmp, 0)
		return Response{}, mapErr(err, p)
	}
	e, err := w.statAt(dfd, name)
	if err != nil {
		return Response{}, mapErr(err, p)
	}
	return Response{OK: true, Entry: &e}, nil
}

// Mkdir creates a folder (and missing parents).
func (w *Worker) Mkdir(p string) (Response, error) {
	c, err := clean(p)
	if err != nil {
		return Response{}, err
	}
	if c == "." {
		return Response{}, fail("exists", "the top folder already exists")
	}
	parts := strings.Split(c, "/")
	cur := "."
	for i, part := range parts {
		dfd, err := w.openDir(cur)
		if err != nil {
			return Response{}, err
		}
		err = unix.Mkdirat(dfd, part, 0o755)
		unix.Close(dfd)
		if err != nil && !(errors.Is(err, unix.EEXIST) && i < len(parts)-1) {
			return Response{}, mapErr(err, c)
		}
		cur = path.Join(cur, part)
	}
	return w.Stat(c)
}

// Rename moves from to to (never replacing an existing target).
func (w *Worker) Rename(from, to string) (Response, error) {
	fdir, fname, err := split(from)
	if err != nil {
		return Response{}, err
	}
	tdir, tname, err := split(to)
	if err != nil {
		return Response{}, err
	}
	ffd, err := w.openDir(fdir)
	if err != nil {
		return Response{}, err
	}
	defer unix.Close(ffd)
	tfd, err := w.openDir(tdir)
	if err != nil {
		return Response{}, err
	}
	defer unix.Close(tfd)
	if err := unix.Renameat2(ffd, fname, tfd, tname, unix.RENAME_NOREPLACE); err != nil {
		return Response{}, mapErr(err, to)
	}
	return w.Stat(to)
}

// Delete removes each path; folders are removed with their contents.
// Symlinks are removed themselves, never followed.
func (w *Worker) Delete(paths []string) (Response, error) {
	n := 0
	for _, p := range paths {
		dir, name, err := split(p)
		if err != nil {
			return Response{Count: n}, err
		}
		dfd, err := w.openDir(dir)
		if err != nil {
			return Response{Count: n}, err
		}
		err = removeAllAt(dfd, name)
		unix.Close(dfd)
		if err != nil {
			return Response{Count: n}, mapErr(err, p)
		}
		n++
	}
	return Response{OK: true, Count: n}, nil
}

func removeAllAt(dfd int, name string) error {
	err := unix.Unlinkat(dfd, name, 0)
	if err == nil || errors.Is(err, unix.ENOENT) {
		return nil
	}
	if !errors.Is(err, unix.EISDIR) && !errors.Is(err, unix.EPERM) {
		return err
	}
	sub, err := unix.Openat(dfd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(sub), name)
	for {
		names, err := f.Readdirnames(1024)
		for _, n := range names {
			if err := removeAllAt(sub, n); err != nil {
				f.Close()
				return err
			}
		}
		if err != nil || len(names) == 0 {
			break
		}
	}
	f.Close()
	return unix.Unlinkat(dfd, name, unix.AT_REMOVEDIR)
}

// Chmod changes permissions. Set-user/group-ID bits are not allowed.
func (w *Worker) Chmod(p string, mode uint32) (Response, error) {
	if mode&^0o1777 != 0 {
		return Response{}, fail("invalid", "only read, write and execute permissions can be set")
	}
	dir, name, err := split(p)
	if err != nil {
		return Response{}, err
	}
	dfd, err := w.openDir(dir)
	if err != nil {
		return Response{}, err
	}
	defer unix.Close(dfd)
	cur, err := w.statAt(dfd, name)
	if err != nil {
		return Response{}, mapErr(err, p)
	}
	if cur.Type == "symlink" {
		return Response{}, fail("invalid", "permissions of a link cannot be changed")
	}
	if err := unix.Fchmodat(dfd, name, mode, 0); err != nil {
		return Response{}, mapErr(err, p)
	}
	return w.Stat(p)
}

// Copy copies a file or folder to a new path.
func (w *Worker) Copy(from, to string) (Response, error) {
	if _, err := w.Stat(to); err == nil {
		return Response{}, fail("exists", "%s already exists", to)
	}
	cf, _ := clean(from)
	ct, _ := clean(to)
	if ct == cf || strings.HasPrefix(ct, cf+"/") {
		return Response{}, fail("invalid", "a folder cannot be copied into itself")
	}
	budget := &archiveBudget{}
	if err := w.copyTree(cf, ct, budget); err != nil {
		return Response{}, err
	}
	return w.Stat(to)
}

func (w *Worker) copyTree(from, to string, b *archiveBudget) error {
	st, err := w.Stat(from)
	if err != nil {
		return err
	}
	switch st.Entry.Type {
	case "dir":
		if _, err := w.Mkdir(to); err != nil {
			return err
		}
		list, err := w.List(from)
		if err != nil {
			return err
		}
		for _, e := range list.Entries {
			if err := w.copyTree(path.Join(from, e.Name), path.Join(to, e.Name), b); err != nil {
				return err
			}
		}
		return nil
	case "file":
		if err := b.add(st.Entry.Size); err != nil {
			return err
		}
		f, _, err := w.Read(from, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = w.Write(to, f, false, 0)
		return err
	}
	return nil // links and special files are skipped
}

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

// Serve handles one request from in and answers on out.
func (w *Worker) Serve(in io.Reader, out io.Writer) error {
	br := bufio.NewReader(in)
	line, err := br.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return err
	}
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return writeResp(out, Response{}, fail("invalid", "malformed request"))
	}
	var res Response
	switch req.Op {
	case "list":
		res, err = w.List(req.Path)
	case "stat":
		res, err = w.Stat(req.Path)
	case "usage":
		res, err = w.Usage()
	case "write":
		res, err = w.Write(req.Path, br, req.Overwrite, req.ExpectMtime)
	case "mkdir":
		res, err = w.Mkdir(req.Path)
	case "rename":
		res, err = w.Rename(req.Path, req.To)
	case "copy":
		res, err = w.Copy(req.Path, req.To)
	case "delete":
		res, err = w.Delete(req.Paths)
	case "chmod":
		res, err = w.Chmod(req.Path, req.Mode)
	case "extract":
		res, err = w.Extract(req.Path, req.To, req.Overwrite)
	case "compress":
		res, err = w.Compress(req.Paths, req.To)
	case "read":
		f, e, rerr := w.Read(req.Path, req.MaxBytes)
		if rerr != nil {
			return writeResp(out, Response{}, rerr)
		}
		defer f.Close()
		if err := writeResp(out, Response{OK: true, Entry: &e}, nil); err != nil {
			return err
		}
		_, err := io.Copy(out, f)
		return err
	case "zip":
		if err := writeResp(out, Response{OK: true}, nil); err != nil {
			return err
		}
		_, err := w.WriteZip(req.Paths, out)
		return err
	default:
		err = fail("invalid", "unknown operation")
	}
	return writeResp(out, res, err)
}

func writeResp(out io.Writer, res Response, err error) error {
	if err != nil {
		var fe *Error
		if !errors.As(err, &fe) {
			fe = fail("error", "%v", err)
		}
		res = Response{Code: fe.Code, Error: fe.Msg, Count: res.Count}
	} else {
		res.OK = true
	}
	b, _ := json.Marshal(res)
	_, werr := out.Write(append(b, '\n'))
	return werr
}

// ValidOp reports whether op is a worker operation.
func ValidOp(op string) bool {
	return slices.Contains([]string{"list", "stat", "read", "write", "mkdir", "rename", "copy", "delete", "chmod", "extract", "compress", "zip", "usage"}, op)
}
