package store

import (
	"context"
	"fmt"
	"time"
)

// history lists the tables that only record what happened. Finished rows
// older than the cutoff go, except the newest row of each group, which the
// screens show as "last run".
var history = []struct{ table, finished, group string }{
	{"jobs", "finished_at", ""},
	{"alert_events", "resolved_at", ""},
	{"backup_runs", "finished_at", "plan_id"},
	{"malware_scans", "finished_at", "site_id"},
}

// PruneHistory deletes finished history recorded before cutoff.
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
