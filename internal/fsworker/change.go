package fsworker

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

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
