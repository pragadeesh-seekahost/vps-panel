package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Tier is one resolution of stored history.
type Tier struct {
	Step      time.Duration
	Retention time.Duration
}

// Tiers: raw 10-second samples are averaged into 1-minute, 5-minute and
// 1-hour points, each kept for longer. About 2.5 MB per series per year.
var Tiers = []Tier{
	{10 * time.Second, 48 * time.Hour},
	{time.Minute, 14 * 24 * time.Hour},
	{5 * time.Minute, 90 * 24 * time.Hour},
	{time.Hour, 730 * 24 * time.Hour},
}

// Store is the metrics history in its own SQLite file, kept apart from the
// panel state so heavy writes never contend with logins.
type Store struct {
	db  *sql.DB
	mu  sync.Mutex
	ids map[string]int64 // series name -> series.id
}

// Points refer to their series by number: most of a point's size was its
// name.
const schema = `
CREATE TABLE IF NOT EXISTS series (
    id   INTEGER PRIMARY KEY,
    name TEXT    NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS points (
    res    INTEGER NOT NULL,
    series INTEGER NOT NULL,
    ts     INTEGER NOT NULL,
    value  REAL    NOT NULL,
    PRIMARY KEY (res, series, ts)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rollup_state (
    res        INTEGER PRIMARY KEY,
    done_until INTEGER NOT NULL
);`

func OpenStore(ctx context.Context, file string) (*Store, error) {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", "file:"+file+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("metrics schema: %w", err)
	}
	return &Store{db: db, ids: map[string]int64{}}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func step(t Tier) int64 { return int64(t.Step / time.Second) }

// seriesID returns the number of a series, adding it the first time. New
// numbers go into added, to be remembered once the transaction commits.
func (s *Store) seriesID(ctx context.Context, tx *sql.Tx, name string, added map[string]int64) (int64, error) {
	s.mu.Lock()
	id, ok := s.ids[name]
	s.mu.Unlock()
	if ok {
		return id, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO series (name) VALUES (?)`, name); err != nil {
		return 0, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT id FROM series WHERE name = ?`, name).Scan(&id); err != nil {
		return 0, err
	}
	added[name] = id
	return id, nil
}

// Write stores one raw sample, aligned to its 10-second slot.
func (s *Store) Write(ctx context.Context, smp Sample) error {
	res := step(Tiers[0])
	ts := smp.Time.Unix() / res * res
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO points (res, series, ts, value) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	added := map[string]int64{}
	for k, v := range smp.Values {
		id, err := s.seriesID(ctx, tx, k, added)
		if err != nil {
			return err
		}
		if _, err := stmt.ExecContext(ctx, res, id, ts, v); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.mu.Lock()
	maps.Copy(s.ids, added)
	s.mu.Unlock()
	return nil
}

// Rollup averages each finer tier into the next coarser one for every
// bucket that has completed, then drops points past their retention.
func (s *Store) Rollup(ctx context.Context, now time.Time) error {
	for i := 1; i < len(Tiers); i++ {
		src, dst := step(Tiers[i-1]), step(Tiers[i])
		var done int64
		err := s.db.QueryRowContext(ctx, `SELECT done_until FROM rollup_state WHERE res = ?`, dst).Scan(&done)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		end := now.Unix() / dst * dst // start of the bucket still in progress
		if end <= done {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO points (res, series, ts, value)
			SELECT ?, series, (ts / ?) * ?, AVG(value) FROM points
			WHERE res = ? AND ts >= ? AND ts < ? GROUP BY series, ts / ?`,
			dst, dst, dst, src, done, end, dst); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO rollup_state (res, done_until) VALUES (?, ?)`, dst, end); err != nil {
			return err
		}
	}
	for _, t := range Tiers {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM points WHERE res = ? AND ts < ?`, step(t), now.Add(-t.Retention).Unix()); err != nil {
			return err
		}
	}
	return nil
}

// Point is one value at a Unix time.
type Point struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Resolution picks the finest tier that covers the range in at most
// maxPoints points and still holds data that far back.
func Resolution(rng time.Duration, maxPoints int) Tier {
	for _, t := range Tiers {
		if rng <= t.Retention && int(rng/t.Step) <= maxPoints {
			return t
		}
	}
	return Tiers[len(Tiers)-1]
}

// Query returns points for the given series over [from, to]. A series
// ending in ":*" matches every filesystem, e.g. "fs.used_pct:*".
func (s *Store) Query(ctx context.Context, series []string, from, to time.Time, t Tier) (map[string][]Point, error) {
	out := map[string][]Point{}
	const sel = `SELECT s.name, p.ts, p.value FROM points p JOIN series s ON s.id = p.series WHERE p.res = ? AND `
	for _, name := range series {
		q := sel + `s.name = ? AND p.ts >= ? AND p.ts <= ? ORDER BY p.ts`
		arg := name
		if prefix, ok := strings.CutSuffix(name, ":*"); ok {
			q = sel + `s.name >= ? AND s.name < ? AND p.ts >= ? AND p.ts <= ? ORDER BY s.name, p.ts`
			rows, err := s.db.QueryContext(ctx, q, step(t), prefix+":", prefix+";", from.Unix(), to.Unix())
			if err != nil {
				return nil, err
			}
			if err := scanInto(rows, out); err != nil {
				return nil, err
			}
			continue
		}
		rows, err := s.db.QueryContext(ctx, q, step(t), arg, from.Unix(), to.Unix())
		if err != nil {
			return nil, err
		}
		if err := scanInto(rows, out); err != nil {
			return nil, err
		}
		if _, ok := out[name]; !ok {
			out[name] = []Point{}
		}
	}
	return out, nil
}

func scanInto(rows *sql.Rows, out map[string][]Point) error {
	defer rows.Close()
	for rows.Next() {
		var name string
		var p Point
		if err := rows.Scan(&name, &p.T, &p.V); err != nil {
			return err
		}
		out[name] = append(out[name], p)
	}
	return rows.Err()
}

// Mounts lists filesystems with recent data, for chart legends.
func (s *Store) Mounts(ctx context.Context, since time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT s.name FROM series s JOIN points p ON p.series = s.id
		WHERE p.res = ? AND s.name >= ? AND s.name < ? AND p.ts >= ?`,
		step(Tiers[0]), FSUsedPct+":", FSUsedPct+";", since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, strings.TrimPrefix(n, FSUsedPct+":"))
	}
	sort.Strings(out)
	return out, rows.Err()
}
