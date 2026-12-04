package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneHistory(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	old, recent := now.AddDate(-2, 0, 0).Unix(), now.AddDate(0, -1, 0).Unix()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO sites (id, domain, slug, system_user, kind, state, created_at) VALUES (1, 'a.example', 'aexample', 's_aexample', 'php', 'active', 1)`, nil},
		{`INSERT INTO jobs (id, kind, target, title, state, steps, created_at, finished_at) VALUES
			(1, 'k', 't', 'old', 'succeeded', '[]', 1, ?), (2, 'k', 't', 'recent', 'failed', '[]', 1, ?), (3, 'k', 't', 'running', 'running', '[]', 1, 0)`,
			[]any{old, recent}},
		{`INSERT INTO alert_events (id, rule_id, subject, state, value, message, started_at, resolved_at) VALUES
			(1, (SELECT MIN(id) FROM alert_rules), '', 'resolved', 1, 'old', 1, ?), (2, (SELECT MIN(id) FROM alert_rules), '', 'firing', 1, 'now', 1, 0)`,
			[]any{old}},
		{`INSERT INTO malware_scans (id, site_id, site_domain, origin, state, started_at, finished_at) VALUES
			(1, 1, 'a.example', 'manual', 'done', 1, ?), (2, 1, 'a.example', 'manual', 'done', 1, ?)`,
			[]any{old, old + 10}},
	} {
		if _, err := db.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%v\n%s", err, q.sql)
		}
	}
	if err := db.PruneHistory(ctx, now.AddDate(-1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]string{"jobs": "2,3", "alert_events": "2", "malware_scans": "2"} {
		var got string
		if err := db.QueryRowContext(ctx, `SELECT group_concat(id) FROM (SELECT id FROM `+table+` ORDER BY id)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s kept %q, want %q", table, got, want)
		}
	}
}
