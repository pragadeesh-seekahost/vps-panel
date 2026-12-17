package store

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// ReserveSize is the room the panel keeps on its disk. When the disk fills up completely, SQLite
// cannot open the database (it needs a few blocks for its shared-memory file), so the panel would
// not start, just when it is needed to see what filled the disk. Releasing the reserve gives it
// that room.
const ReserveSize = 8 << 20

const reserveFile = "reserve"

// availableRoom is the room on dir's disk that a user other than root can still use.
var availableRoom = func(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// MakeRoom releases the reserve in dir when the disk has less room left than the reserve holds, and
// tells whether it did. `skpanel db make-room` runs it before the panel starts: on Ubuntu 22.04,
// systemd itself needs a little room to build the panel's sandbox.
func MakeRoom(dir string) (bool, error) {
	free, err := availableRoom(dir)
	if err != nil || free >= ReserveSize {
		return false, err
	}
	err = os.Remove(filepath.Join(dir, reserveFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// KeepReserve makes the reserve in dir when it is missing and the disk has room for it twice over,
// so that making it never takes the last of the room. It tells whether it made it.
func KeepReserve(dir string) (bool, error) {
	file := filepath.Join(dir, reserveFile)
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	free, err := availableRoom(dir)
	if err != nil || free < 2*ReserveSize {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, reserveFile+"*.tmp")
	if err != nil {
		return false, err
	}
	// fallocate takes the blocks now; a file of zeros written lazily, or a sparse one, would not.
	err = unix.Fallocate(int(tmp.Fd()), 0, 0, ReserveSize)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return false, err
	}
	return true, nil
}
