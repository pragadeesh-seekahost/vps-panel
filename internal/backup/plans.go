package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
)

type Plan struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	DestinationID int64     `json:"destination_id"`
	Destination   string    `json:"destination"`
	AllSites      bool      `json:"all_sites"`
	SiteIDs       []int64   `json:"site_ids"`
	IncludeSystem bool      `json:"include_system"`
	Frequency     string    `json:"frequency"`
	Weekday       int       `json:"weekday"`
	Hour          int       `json:"hour"`
	KeepDaily     int       `json:"keep_daily"`
	KeepWeekly    int       `json:"keep_weekly"`
	KeepMonthly   int       `json:"keep_monthly"`
	Enabled       bool      `json:"enabled"`
	NextRun       time.Time `json:"next_run,omitzero"`
	LastRun       *Run      `json:"last_run,omitempty"`
}

func (svc *Service) validatePlan(ctx context.Context, p *Plan) error {
	p.Name = strings.TrimSpace(p.Name)
	if !nameRe.MatchString(p.Name) {
		return fault.Invalid("give the plan a name (up to 60 letters, digits and spaces)")
	}
	if _, err := svc.Destination(ctx, p.DestinationID); err != nil {
		return fault.Invalid("choose a destination")
	}
	switch p.Frequency {
	case "daily":
		p.Weekday = 0
	case "weekly":
		if p.Weekday < 0 || p.Weekday > 6 {
			return fault.Invalid("choose a day of the week")
		}
	default:
		return fault.Invalid("the plan runs daily or weekly")
	}
	if p.Hour < 0 || p.Hour > 23 {
		return fault.Invalid("the hour must be between 0 and 23")
	}
	for _, n := range []int{p.KeepDaily, p.KeepWeekly, p.KeepMonthly} {
		if n < 0 || n > 365 {
			return fault.Invalid("keep between 0 and 365 backups of each kind")
		}
	}
	if p.KeepDaily+p.KeepWeekly+p.KeepMonthly == 0 {
		return fault.Invalid("keep at least one backup")
	}
	if p.AllSites {
		p.SiteIDs = []int64{}
	} else {
		if len(p.SiteIDs) == 0 && !p.IncludeSystem {
			return fault.Invalid("choose what to back up")
		}
		slices.Sort(p.SiteIDs)
		p.SiteIDs = slices.Compact(p.SiteIDs)
		for _, id := range p.SiteIDs {
			if _, err := svc.sites.Get(ctx, id); err != nil {
				return fault.Invalid("one of the chosen websites no longer exists")
			}
		}
	}
	return nil
}

func (svc *Service) CreatePlan(ctx context.Context, p Plan) (Plan, error) {
	if err := svc.validatePlan(ctx, &p); err != nil {
		return p, err
	}
	var id int64
	err := svc.db.Tx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `INSERT INTO backup_plans (name, destination_id, all_sites, include_system, frequency, weekday, hour, keep_daily, keep_weekly, keep_monthly, enabled, last_run_day, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.Name, p.DestinationID, p.AllSites, p.IncludeSystem, p.Frequency, p.Weekday, p.Hour,
			p.KeepDaily, p.KeepWeekly, p.KeepMonthly, p.Enabled, svc.skipToday(p), svc.now().Unix())
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		return setPlanSites(ctx, tx, id, p.SiteIDs)
	})
	if err != nil {
		return p, err
	}
	return svc.Plan(ctx, id)
}

func (svc *Service) UpdatePlan(ctx context.Context, id int64, p Plan) (Plan, error) {
	if _, err := svc.Plan(ctx, id); err != nil {
		return p, err
	}
	if err := svc.validatePlan(ctx, &p); err != nil {
		return p, err
	}
	err := svc.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE backup_plans SET name = ?, destination_id = ?, all_sites = ?, include_system = ?, frequency = ?, weekday = ?, hour = ?,
			keep_daily = ?, keep_weekly = ?, keep_monthly = ?, enabled = ?,
			last_run_day = CASE WHEN ? != '' THEN ? ELSE last_run_day END WHERE id = ?`,
			p.Name, p.DestinationID, p.AllSites, p.IncludeSystem, p.Frequency, p.Weekday, p.Hour,
			p.KeepDaily, p.KeepWeekly, p.KeepMonthly, p.Enabled, svc.skipToday(p), svc.skipToday(p), id)
		if err != nil {
			return err
		}
		return setPlanSites(ctx, tx, id, p.SiteIDs)
	})
	if err != nil {
		return p, err
	}
	return svc.Plan(ctx, id)
}

func setPlanSites(ctx context.Context, tx *sql.Tx, planID int64, siteIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM backup_plan_sites WHERE plan_id = ?`, planID); err != nil {
		return err
	}
	for _, id := range siteIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO backup_plan_sites (plan_id, site_id) VALUES (?, ?)`, planID, id); err != nil {
			return err
		}
	}
	return nil
}

func (svc *Service) skipToday(p Plan) string {
	now := svc.now()
	if at := scheduledAt(p, now); !at.IsZero() && !now.Before(at) {
		return now.Format(time.DateOnly)
	}
	return ""
}

func (svc *Service) DeletePlan(ctx context.Context, id int64) error {
	r, err := svc.db.ExecContext(ctx, `DELETE FROM backup_plans WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fault.ErrNotFound
	}
	return nil
}

func (svc *Service) Plans(ctx context.Context) ([]Plan, error) {
	rows, err := svc.db.QueryContext(ctx, `SELECT p.id, p.name, p.destination_id, d.name, p.all_sites,
		(SELECT json_group_array(site_id) FROM (SELECT site_id FROM backup_plan_sites WHERE plan_id = p.id ORDER BY site_id)), p.include_system, p.frequency, p.weekday, p.hour,
		p.keep_daily, p.keep_weekly, p.keep_monthly, p.enabled, p.last_run_day
		FROM backup_plans p JOIN backup_destinations d ON d.id = p.destination_id ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	var out []Plan
	var lastDays []string
	for rows.Next() {
		var p Plan
		var all, sys, en int
		var ids, lastDay string
		if err := rows.Scan(&p.ID, &p.Name, &p.DestinationID, &p.Destination, &all, &ids, &sys, &p.Frequency, &p.Weekday, &p.Hour,
			&p.KeepDaily, &p.KeepWeekly, &p.KeepMonthly, &en, &lastDay); err != nil {
			rows.Close()
			return nil, err
		}
		p.AllSites, p.IncludeSystem, p.Enabled = all == 1, sys == 1, en == 1
		p.SiteIDs = []int64{}
		if err := json.Unmarshal([]byte(ids), &p.SiteIDs); err != nil {
			rows.Close()
			return nil, fmt.Errorf("reading the websites of backup plan %q: %w", p.Name, err)
		}
		out = append(out, p)
		lastDays = append(lastDays, lastDay)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := svc.now()
	for i := range out {
		if out[i].Enabled {
			out[i].NextRun = nextRun(out[i], lastDays[i], now).UTC()
		}
		var runID int64
		err := svc.db.QueryRowContext(ctx, `SELECT id FROM backup_runs WHERE plan_id = ? ORDER BY started_at DESC, id DESC LIMIT 1`, out[i].ID).Scan(&runID)
		if err == nil {
			if r, err := svc.Run(ctx, runID); err == nil {
				out[i].LastRun = &r
			}
		}
	}
	if out == nil {
		out = []Plan{}
	}
	return out, nil
}

func (svc *Service) Plan(ctx context.Context, id int64) (Plan, error) {
	list, err := svc.Plans(ctx)
	if err != nil {
		return Plan{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return Plan{}, fault.ErrNotFound
}

// The plan's hour on t's day; when the clocks skip that hour, the moment they jump.
func scheduledAt(p Plan, t time.Time) time.Time {
	if p.Frequency == "weekly" && int(t.Weekday()) != p.Weekday {
		return time.Time{}
	}
	at := time.Date(t.Year(), t.Month(), t.Day(), p.Hour, 0, 0, 0, t.Location())
	if at.Hour() == p.Hour {
		return at
	}
	start, end := at.ZoneBounds()
	wall := time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), 0, 0, 0, time.UTC)
	if wall.Before(time.Date(t.Year(), t.Month(), t.Day(), p.Hour, 0, 0, 0, time.UTC)) {
		return end
	}
	return start
}

func nextRun(p Plan, lastDay string, now time.Time) time.Time {
	for d := 0; d <= 7; d++ {
		// Midday, because some zones skip midnight when the clocks change.
		day := time.Date(now.Year(), now.Month(), now.Day()+d, 12, 0, 0, 0, now.Location())
		at := scheduledAt(p, day)
		if at.IsZero() || day.Format(time.DateOnly) == lastDay {
			continue
		}
		if d == 0 && at.Before(now) {
			return now
		}
		return at
	}
	return time.Time{}
}

func due(p Plan, lastDay string, now time.Time) bool {
	at := scheduledAt(p, now)
	return p.Enabled && !at.IsZero() && !now.Before(at) && lastDay != now.Format(time.DateOnly)
}

func (svc *Service) Tasks() []schedule.Task {
	return []schedule.Task{{Name: "backup schedule", First: time.Minute, Every: time.Minute, Run: svc.tick}}
}

func (svc *Service) tick(ctx context.Context) error {
	if svc.jobs.Busy(JobTarget) {
		return nil
	}
	started, err := svc.startDuePlan(ctx)
	if err != nil || started {
		return err
	}
	return svc.startDueCheck(ctx)
}

func (svc *Service) startDuePlan(ctx context.Context) (bool, error) {
	now := svc.now()
	rows, err := svc.db.QueryContext(ctx, `SELECT id, last_run_day FROM backup_plans WHERE enabled = 1 ORDER BY id`)
	if err != nil {
		return false, err
	}
	lastRun := map[int64]string{}
	var ids []int64
	for rows.Next() {
		var id int64
		var day string
		if err := rows.Scan(&id, &day); err != nil {
			rows.Close()
			return false, err
		}
		lastRun[id] = day
		ids = append(ids, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	for _, id := range ids {
		p, err := svc.Plan(ctx, id)
		if err != nil || !due(p, lastRun[id], now) {
			continue
		}
		if _, err := svc.db.ExecContext(ctx, `UPDATE backup_plans SET last_run_day = ? WHERE id = ?`, now.Format(time.DateOnly), p.ID); err != nil {
			return false, err
		}
		if _, err := svc.StartPlan(ctx, 0, p.ID, "schedule"); err != nil {
			svc.recordUnstarted(ctx, p, err)
		}
		return true, nil
	}
	return false, nil
}

func (svc *Service) recordUnstarted(ctx context.Context, p Plan, err error) {
	now := svc.now().Unix()
	svc.log.Warn("scheduled backup not started", "plan", p.Name, "err", err)
	svc.db.ExecLogged(ctx, svc.log, `INSERT INTO backup_runs (plan_id, destination_id, destination_name, title, origin, state, error, started_at, finished_at)
		VALUES (?, ?, ?, ?, 'schedule', 'failed', ?, ?, ?)`, p.ID, p.DestinationID, p.Destination, "Back up: "+p.Name, err.Error(), now, now)
	svc.alerts.Announce("Backup failed", p.Destination, "critical", "The scheduled backup "+p.Name+" could not start: "+err.Error())
}

func (svc *Service) startDueCheck(ctx context.Context) error {
	dests, err := svc.Destinations(ctx)
	if err != nil {
		return err
	}
	now := svc.now()
	for _, d := range dests {
		if d.Plans == 0 || now.Sub(maxTime(d.LastCheckAt, d.CreatedAt)) <= checkEvery {
			continue
		}
		svc.db.ExecLogged(ctx, svc.log, `UPDATE backup_destinations SET last_check_at = ? WHERE id = ?`, now.Unix(), d.ID)
		if _, err := svc.StartCheck(ctx, 0, d.ID, "schedule"); err != nil && !errors.Is(err, jobs.ErrBusy) {
			svc.log.Warn("scheduled repository check not started", "destination", d.Name, "err", err)
		}
		return nil
	}
	return nil
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
