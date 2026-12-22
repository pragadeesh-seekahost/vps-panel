package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A clean stop keeps the WAL files, empty, so a start on a full disk needs no
// new room for them.
func TestStopKeepsWALFiles(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "state.db")
	db, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE kept (x TEXT); INSERT INTO kept VALUES ('before the stop')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	wal, err := os.Stat(file + "-wal")
	if err != nil {
		t.Fatalf("the WAL file is gone after a clean stop: %v", err)
	}
	if wal.Size() != 0 {
		t.Errorf("the kept WAL file holds %d bytes; want it emptied", wal.Size())
	}
	if _, err := os.Stat(file + "-shm"); err != nil {
		t.Fatalf("the shared-memory file is gone after a clean stop: %v", err)
	}

	db, err = Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var x string
	if err := db.QueryRowContext(ctx, `SELECT x FROM kept`).Scan(&x); err != nil || x != "before the stop" {
		t.Fatalf("after reopening: %q, %v", x, err)
	}
}
