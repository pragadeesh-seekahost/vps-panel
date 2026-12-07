package store

import (
	"context"
	"database/sql"
	"errors"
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
	var v int
	if err := db.QueryRow(`SELECT MAX(version) FROM schema_versions`).Scan(&v); err != nil || v != 1 {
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

func TestTestReleaseDatabaseIsRefused(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "state.db")
	if err := CheckUpgradable(ctx, file); err != nil {
		t.Fatalf("no database yet: %v", err)
	}
	old, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL);
		INSERT INTO schema_migrations VALUES (17, 0); CREATE TABLE sites (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	if err := CheckUpgradable(ctx, file); !errors.Is(err, ErrTestRelease) {
		t.Fatalf("check: %v, want ErrTestRelease", err)
	}
	if db, err := Open(ctx, file); !errors.Is(err, ErrTestRelease) {
		if db != nil {
			db.Close()
		}
		t.Fatalf("open: %v, want ErrTestRelease", err)
	}
	old, _ = sql.Open("sqlite", file)
	defer old.Close()
	var n int
	if err := old.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'schema_versions'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the refused database was changed: %d %v", n, err)
	}
}
