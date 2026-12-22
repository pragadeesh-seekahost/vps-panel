package store

import (
	"database/sql"
	"errors"

	"modernc.org/sqlite"
)

// driverName is SQLite with one change: a database keeps its -wal and -shm
// files when the last connection closes. The next start reuses their disk
// blocks instead of creating the files again, which a completely full disk
// does not allow: the panel would not start until someone freed space.
const driverName = "sqlite-keep"

func init() {
	drv := &sqlite.Driver{}
	drv.RegisterConnectionHook(func(c sqlite.ExecQuerierContext, _ string) error {
		fc, ok := c.(sqlite.FileControl)
		if !ok {
			return errors.New("sqlite: the driver cannot keep the WAL files")
		}
		_, err := fc.FileControlPersistWAL("main", 1)
		return err
	})
	sql.Register(driverName, drv)
}

// OpenSQLite opens file in WAL mode, followed by any extra pragmas.
//
// journal_size_limit trims the WAL back to one checkpoint's worth (SQLite's
// default of 1000 pages) after a large write, and empties it when the last
// connection closes, so a kept WAL never holds disk space or old pages
// between runs.
func OpenSQLite(file string, pragmas ...string) (*sql.DB, error) {
	dsn := "file:" + file + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=journal_size_limit(4096000)"
	for _, p := range pragmas {
		dsn += "&_pragma=" + p
	}
	return sql.Open(driverName, dsn)
}
