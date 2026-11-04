package agent

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// fileTxn writes configuration files so they can all be put back if a later
// check (nginx -t, php-fpm -t) fails. Each write is atomic: a temporary file
// in the same directory is synced and renamed over the target.
type fileTxn struct {
	root  string
	saved []savedFile
}

type savedFile struct {
	path    string
	data    []byte
	mode    fs.FileMode
	link    string // symlink target, when the file was a symlink
	existed bool
}

func (t *fileTxn) abs(p string) string { return filepath.Join(t.root, p) }

func (t *fileTxn) save(path string) error {
	for _, s := range t.saved {
		if s.path == path {
			return nil // first state wins
		}
	}
	st, err := os.Lstat(t.abs(path))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		t.saved = append(t.saved, savedFile{path: path})
		return nil
	case err != nil:
		return err
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(t.abs(path))
		if err != nil {
			return err
		}
		t.saved = append(t.saved, savedFile{path: path, link: target, existed: true})
		return nil
	}
	data, err := os.ReadFile(t.abs(path))
	if err != nil {
		return err
	}
	t.saved = append(t.saved, savedFile{path: path, data: data, mode: st.Mode().Perm(), existed: true})
	return nil
}

// Write replaces path with data. It reports whether the content changed.
func (t *fileTxn) Write(path string, data []byte, mode fs.FileMode) (bool, error) {
	if cur, err := os.ReadFile(t.abs(path)); err == nil && bytes.Equal(cur, data) {
		return false, nil
	}
	if err := t.save(path); err != nil {
		return false, err
	}
	return true, writeAtomic(t.abs(path), data, mode)
}

// Remove deletes path if it exists and reports whether it did.
func (t *fileTxn) Remove(path string) (bool, error) {
	if _, err := os.Lstat(t.abs(path)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err := t.save(path); err != nil {
		return false, err
	}
	return true, os.Remove(t.abs(path))
}

// Rollback restores every touched file to its state before the transaction.
func (t *fileTxn) Rollback() error {
	var errs []error
	for i := len(t.saved) - 1; i >= 0; i-- {
		s := t.saved[i]
		if s.link != "" {
			_ = os.Remove(t.abs(s.path))
			errs = append(errs, os.Symlink(s.link, t.abs(s.path)))
		} else if s.existed {
			errs = append(errs, writeAtomic(t.abs(s.path), s.data, s.mode))
		} else if err := os.Remove(t.abs(s.path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	t.saved = nil
	return errors.Join(errs...)
}

func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".skpanel-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ensureDir makes path a real directory (never a symlink) with the given
// owner and mode. Ownership and mode are set through a descriptor opened
// with O_NOFOLLOW, so a symlink swapped in cannot redirect them. It reports
// whether the directory was created.
func ensureDir(path string, uid, gid int, mode fs.FileMode) (bool, error) {
	created := false
	if err := os.Mkdir(path, 0o700); err == nil {
		created = true
	} else if !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return false, fmt.Errorf("%s is not a plain directory: %w", path, err)
	}
	defer syscall.Close(fd)
	if uid >= 0 {
		if err := syscall.Fchown(fd, uid, gid); err != nil {
			return false, err
		}
	}
	if err := syscall.Fchmod(fd, uint32(mode.Perm())); err != nil {
		return false, err
	}
	return created, nil
}
