package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func TestOpenMigratesIdempotently(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "state.db")
	db, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := fs.ReadDir(migrations, "migrations")
	var v int
	if err := db.QueryRow(`SELECT MAX(version) FROM schema_versions`).Scan(&v); err != nil || v != len(files) {
		t.Fatalf("schema version %d of %d, err %v", v, len(files), err)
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

// 1.0.0-beta.1 kept a plan's sites as a list that could still name deleted sites.
func TestDeletedSiteLeavesPlans(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "state.db")
	old, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	schema, _ := migrations.ReadFile("migrations/0001_schema.sql")
	if _, err := old.Exec(string(schema) + `;
		CREATE TABLE schema_versions (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL);
		INSERT INTO schema_versions VALUES (1, 0);
		INSERT INTO sites (id, domain, slug, system_user, kind, php_version, state, created_at) VALUES
			(1, 'a.example', 'aexample', 's_aexample', 'php', '8.3', 'active', 1), (3, 'c.example', 'cexample', 's_cexample', 'php', '8.3', 'active', 1);
		INSERT INTO backup_destinations (id, name, kind, summary, config_enc, created_at) VALUES (1, 'Here', 'local', '/b', x'00', 1);
		INSERT INTO backup_plans (id, name, destination_id, all_sites, site_ids, frequency, hour, created_at) VALUES
			(1, 'Some', 1, 0, '[3,2,1,3]', 'daily', 3, 1), (2, 'All', 1, 1, '[]', 'daily', 3, 1)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	planSites := func() string {
		t.Helper()
		var got string
		if err := db.QueryRow(`SELECT group_concat(site_ids, ' ') FROM (SELECT site_ids FROM backup_plans ORDER BY id)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := planSites(); got != "[1,3] []" {
		t.Fatalf("plan sites after the upgrade: %s", got)
	}
	if _, err := db.Exec(`DELETE FROM sites WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	if got := planSites(); got != "[1] []" {
		t.Fatalf("after deleting a site: %s", got)
	}
	if _, err := db.Exec(`DELETE FROM sites WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if got := planSites(); got != "[] []" {
		t.Fatalf("after deleting the last site: %s", got)
	}
}

// A manual rollback keeps the database, so the release before must still find every table and column it knew.
func TestLaterStepsOnlyAdd(t *testing.T) {
	ctx := context.Background()
	first, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "first.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	schema, _ := migrations.ReadFile("migrations/0001_schema.sql")
	if _, err := first.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	want, got := columns(t, first), columns(t, db.DB)
	for table, cols := range want {
		for _, c := range cols {
			if !slices.Contains(got[table], c) {
				t.Errorf("%s.%s is gone after the later steps", table, c)
			}
		}
	}
}

func columns(t *testing.T, db *sql.DB) map[string][]string {
	t.Helper()
	rows, err := db.Query(`SELECT m.name, p.name FROM sqlite_master m, pragma_table_info(m.name) p WHERE m.type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			t.Fatal(err)
		}
		out[table] = append(out[table], col)
	}
	return out
}

func TestIsDiskFull(t *testing.T) {
	if !IsDiskFull(&os.PathError{Op: "write", Path: "/var/lib/skpanel/x", Err: syscall.ENOSPC}) {
		t.Error("a file write on a full disk")
	}
	if IsDiskFull(errors.New("database is locked")) || IsDiskFull(nil) {
		t.Error("other errors")
	}
}
