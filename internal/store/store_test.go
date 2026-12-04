package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenMigratesIdempotently(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "state.db")
	db, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	v, err := db.SchemaVersion(ctx)
	if err != nil || v < 1 {
		t.Fatalf("schema version %d, err %v", v, err)
	}
	db.Close()

	db, err = Open(ctx, file)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM claim`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("claim rows %d, err %v", n, err)
	}
}

func TestOnlyOneOwner(t *testing.T) {
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ins := `INSERT INTO users (email, password_hash, role, created_at, updated_at) VALUES (?, 'x', ?, 0, 0)`
	if _, err := db.Exec(ins, "a@example.com", "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ins, "b@example.com", "owner"); err == nil {
		t.Fatal("second owner was accepted")
	}
	if _, err := db.Exec(ins, "A@EXAMPLE.COM", "admin"); err == nil {
		t.Fatal("email uniqueness is not case-insensitive")
	}
}

func TestDatabaseFilesArePrivate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state.db")
	db, err := Open(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, f := range []string{file, file + "-wal", file + "-shm"} {
		st, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %v, want 0600", filepath.Base(f), st.Mode().Perm())
		}
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v struct{ Hour int }
	if ok, err := db.Setting(ctx, "k", &v); ok || err != nil {
		t.Fatalf("unset key: %v %v", ok, err)
	}
	for _, hour := range []int{3, 4} {
		if err := db.SetSetting(ctx, "k", struct{ Hour int }{hour}); err != nil {
			t.Fatal(err)
		}
		if ok, err := db.Setting(ctx, "k", &v); !ok || err != nil || v.Hour != hour {
			t.Fatalf("got %+v %v %v, want %d", v, ok, err, hour)
		}
	}
}
