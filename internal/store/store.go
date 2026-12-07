// Package store owns the panel's SQLite state database: opening it, applying
// embedded migrations and running transactions.
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	_ "modernc.org/sqlite" // pure-Go driver: keeps the binary static
)

//go:embed migrations/*.sql
var migrations embed.FS

type DB struct {
	*sql.DB
}

// Open opens (creating if needed) the database at file and applies pending
// migrations. One connection is used: the panel's write volume is tiny and a
// single writer rules out SQLITE_BUSY between our own goroutines.
func Open(ctx context.Context, file string) (*DB, error) {
	// Create the file private before SQLite touches it; SQLite gives the
	// -wal and -shm files the same mode as the database.
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	if err := os.Chmod(file, 0o600); err != nil {
		return nil, err
	}
	dsn := "file:" + file + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)"
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(1)
	sqldb.SetConnMaxIdleTime(0)
	db := &DB{sqldb}
	if err := db.migrate(ctx); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("migrate %s: %w", file, err)
	}
	return db, nil
}

// ErrTestRelease is returned for a database made by a 0.9 test release:
// 1.0 starts from a new schema and does not upgrade those.
var ErrTestRelease = errors.New("this database comes from a 0.9 test release: reinstall the server")

// testRelease reports whether q's database was made by a 0.9 release
// (they kept their schema in schema_migrations).
func testRelease(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&n)
	return n > 0, err
}

// CheckUpgradable opens file read-only and fails with ErrTestRelease if
// this version cannot take it over. The installer asks before it switches
// to a new release; a missing file is fine (a new install).
func CheckUpgradable(ctx context.Context, file string) error {
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	sqldb, err := sql.Open("sqlite", "file:"+file+"?mode=ro")
	if err != nil {
		return err
	}
	defer sqldb.Close()
	old, err := testRelease(ctx, sqldb)
	if err != nil {
		return err
	}
	if old {
		return ErrTestRelease
	}
	return nil
}

func (db *DB) migrate(ctx context.Context) error {
	if old, err := testRelease(ctx, db); err != nil {
		return err
	} else if old {
		return ErrTestRelease
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_versions (
		version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	for _, e := range entries { // sorted by name, so by number
		num, _, ok := strings.Cut(e.Name(), "_")
		version, err := strconv.Atoi(num)
		if !ok || err != nil {
			return fmt.Errorf("migration %s: name must start with a number and _", e.Name())
		}
		if err := db.apply(ctx, version, e.Name()); err != nil {
			return err
		}
	}
	return nil
}

// apply runs one migration in a transaction, unless it already ran.
func (db *DB) apply(ctx context.Context, version int, name string) error {
	var applied int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_versions WHERE version = ?`, version).Scan(&applied); err != nil || applied > 0 {
		return err
	}
	body, err := migrations.ReadFile(path.Join("migrations", name))
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO schema_versions (version, applied_at) VALUES (?, ?)`, version, time.Now().Unix())
		return err
	})
}

// Setting reads the JSON value saved under key into v; false when unset.
func (db *DB) Setting(ctx context.Context, key string, v any) (bool, error) {
	var raw string
	err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

// SetSetting saves v as JSON under key.
func (db *DB) SetSetting(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

// ExecLogged runs a status write whose failure must not stop the caller
// but must not vanish either.
func (db *DB) ExecLogged(ctx context.Context, log *slog.Logger, query string, args ...any) {
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		log.Error("saving state", "query", format.Truncate(query, 60), "err", err)
	}
}

// Tx runs fn in a transaction, committing if it returns nil.
func (db *DB) Tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
