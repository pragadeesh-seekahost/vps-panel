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
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"golang.org/x/sys/unix"
)

// Limits on what one request may do.
const (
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
		return fail("no_space", "the disk is full")
	case errors.Is(err, unix.ELOOP):
		return fail("denied", "%s is a link that points outside the site's folder", what)
	}
	return fail("error", "%s: %v", what, err)
}

// listLimit is how many entries a folder listing shows; tests lower it.
var listLimit = 20000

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
	return w.entries(p, listLimit)
}

// contents lists a folder for a copy or zip, which must see all of it: a
// folder over the whole archive's file limit fails rather than being cut.
func (w *Worker) contents(p string) ([]Entry, error) {
	res, err := w.entries(p, MaxArchiveFiles)
	if err == nil && res.Truncated {
		err = fail("too_large", "%s has more than %d files", p, MaxArchiveFiles)
	}
	return res.Entries, err
}

func (w *Worker) entries(p string, limit int) (Response, error) {
	fd, err := w.open(p, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return Response{}, err
	}
	f := os.NewFile(uintptr(fd), "dir")
	defer f.Close()
	names, err := f.Readdirnames(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return Response{}, mapErr(err, p)
	}
	res := Response{OK: true, Entries: []Entry{}}
	if len(names) > limit {
		names, res.Truncated = names[:limit], true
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
