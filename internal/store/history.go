package store

import (
	"context"
	"fmt"
	"time"
)

var history = []struct{ table, finished, group string }{
	{"jobs", "finished_at", ""},
	{"alert_events", "resolved_at", ""},
	{"backup_runs", "finished_at", "plan_id"},
	{"malware_scans", "finished_at", "site_id"},
}

func (db *DB) PruneHistory(ctx context.Context, cutoff time.Time) error {
	for _, h := range history {
		q := `DELETE FROM ` + h.table + ` WHERE ` + h.finished + ` > 0 AND ` + h.finished + ` < ?`
		if h.group != "" {
			q += ` AND id NOT IN (SELECT MAX(id) FROM ` + h.table + ` GROUP BY ` + h.group + `)`
		}
		if _, err := db.ExecContext(ctx, q, cutoff.Unix()); err != nil {
			return fmt.Errorf("pruning %s: %w", h.table, err)
		}
	}
	return nil
}
