package store

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// The reserve is real room on the disk, kept so the panel can start on a full disk.
func TestReserveIsReleasedOnAFullDiskAndMadeAgainWithRoom(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, reserveFile)
	free := uint64(1 << 40)
	room := availableRoom
	availableRoom = func(string) (uint64, error) { return free, nil }
	t.Cleanup(func() { availableRoom = room })

	if made, err := KeepReserve(dir); err != nil || !made {
		t.Fatalf("with room: made %v, %v", made, err)
	}
	var st syscall.Stat_t
	if err := syscall.Stat(file, &st); err != nil {
		t.Fatal(err)
	}
	if st.Size != ReserveSize || st.Blocks*512 < ReserveSize {
		t.Fatalf("the reserve holds %d bytes on disk (size %d), want %d", st.Blocks*512, st.Size, ReserveSize)
	}
	if made, err := KeepReserve(dir); err != nil || made {
		t.Fatalf("kept twice: made %v, %v", made, err)
	}
	if released, err := MakeRoom(dir); err != nil || released {
		t.Fatalf("with room the reserve stays: released %v, %v", released, err)
	}

	free = 4096
	if released, err := MakeRoom(dir); err != nil || !released {
		t.Fatalf("on a full disk: released %v, %v", released, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the reserve is still there: %v", err)
	}
	if released, err := MakeRoom(dir); err != nil || released {
		t.Fatalf("nothing left to release: released %v, %v", released, err)
	}

	free = ReserveSize + ReserveSize/2
	if made, err := KeepReserve(dir); err != nil || made {
		t.Fatalf("the reserve must not take the last room: made %v, %v", made, err)
	}
	free = 2 * ReserveSize
	if made, err := KeepReserve(dir); err != nil || !made {
		t.Fatalf("room again: made %v, %v", made, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, reserveFile+"*.tmp")); len(left) > 0 {
		t.Fatalf("left over: %v", left)
	}
}
