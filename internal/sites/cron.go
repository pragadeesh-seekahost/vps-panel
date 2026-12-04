package sites

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/cron"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// MaxCronJobs bounds the jobs of one site.
const MaxCronJobs = 100

type CronJob struct {
	ID          int64      `json:"id"`
	Label       string     `json:"label"`
	Schedule    string     `json:"schedule"`
	Description string     `json:"description"` // the schedule in words
	NextRun     *time.Time `json:"next_run,omitempty"`
	Command     string     `json:"command"`
	Enabled     bool       `json:"enabled"`
	CreatedAt   time.Time  `json:"created_at"`
}

type CronRequest struct {
	Label    string `json:"label"`
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
	Enabled  bool   `json:"enabled"`
}

func (r *CronRequest) normalize() (cron.Schedule, error) {
	r.Label = strings.TrimSpace(r.Label)
	r.Command = strings.TrimSpace(r.Command)
	if len(r.Label) > 100 {
		return cron.Schedule{}, fault.Invalid("keep the name under 100 characters")
	}
	sc, err := cron.Parse(r.Schedule)
	if err != nil {
		return sc, fault.Invalid(err.Error())
	}
	r.Schedule = sc.String()
	switch {
	case r.Command == "":
		return sc, fault.Invalid("enter the command to run")
	case len(r.Command) > 2000:
		return sc, fault.Invalid("commands are limited to 2000 characters")
	case strings.ContainsAny(r.Command, "\n\r\x00"):
		return sc, fault.Invalid("a command must be on one line")
	}
	return sc, nil
}

func (svc *Service) cronRows(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, siteID int64) ([]CronJob, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, label, schedule, command, enabled, created_at FROM cron_jobs WHERE site_id = ? ORDER BY id`, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CronJob{}
	now := svc.now()
	for rows.Next() {
		var j CronJob
		var enabled int
		var created int64
		if err := rows.Scan(&j.ID, &j.Label, &j.Schedule, &j.Command, &enabled, &created); err != nil {
			return nil, err
		}
		j.Enabled = enabled != 0
		j.CreatedAt = time.Unix(created, 0).UTC()
		if sc, err := cron.Parse(j.Schedule); err == nil {
			j.Description = sc.Describe()
			if next := sc.Next(now); j.Enabled && !next.IsZero() {
				j.NextRun = &next
			}
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// CronJobs lists the site's cron jobs.
func (svc *Service) CronJobs(ctx context.Context, site Site) ([]CronJob, error) {
	return svc.cronRows(ctx, svc.db, site.ID)
}

// syncCron writes the enabled jobs to the server inside tx, so a failure
// rolls the database change back too.
func (svc *Service) syncCron(ctx context.Context, tx *sql.Tx, site Site) error {
	jobs, err := svc.cronRows(ctx, tx, site.ID)
	if err != nil {
		return err
	}
	set := agentproto.CronSetParams{Slug: site.Slug, Jobs: []agentproto.CronJob{}}
	for _, j := range jobs {
		if j.Enabled {
			set.Jobs = append(set.Jobs, agentproto.CronJob{ID: j.ID, Schedule: j.Schedule, Command: j.Command})
		}
	}
	return svc.agent.Call(ctx, agentproto.OpCronSet, set, nil)
}

func (svc *Service) AddCronJob(ctx context.Context, site Site, req CronRequest) (int64, error) {
	if _, err := req.normalize(); err != nil {
		return 0, err
	}
	var id int64
	err := svc.db.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cron_jobs WHERE site_id = ?`, site.ID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxCronJobs {
			return fault.Invalid("a site can have at most 100 cron jobs")
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO cron_jobs (site_id, label, schedule, command, enabled, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			site.ID, req.Label, req.Schedule, req.Command, req.Enabled, svc.now().Unix())
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return svc.syncCron(ctx, tx, site)
	})
	return id, err
}

func (svc *Service) UpdateCronJob(ctx context.Context, site Site, id int64, req CronRequest) error {
	if _, err := req.normalize(); err != nil {
		return err
	}
	return svc.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE cron_jobs SET label = ?, schedule = ?, command = ?, enabled = ? WHERE id = ? AND site_id = ?`,
			req.Label, req.Schedule, req.Command, req.Enabled, id, site.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fault.ErrNotFound
		}
		return svc.syncCron(ctx, tx, site)
	})
}

func (svc *Service) DeleteCronJob(ctx context.Context, site Site, id int64) error {
	return svc.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM cron_jobs WHERE id = ? AND site_id = ?`, id, site.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fault.ErrNotFound
		}
		return svc.syncCron(ctx, tx, site)
	})
}

func (svc *Service) cronJob(ctx context.Context, site Site, id int64) (CronJob, error) {
	jobs, err := svc.CronJobs(ctx, site)
	if err != nil {
		return CronJob{}, err
	}
	for _, j := range jobs {
		if j.ID == id {
			return j, nil
		}
	}
	return CronJob{}, fault.ErrNotFound
}

// RunCronJob runs a job now and returns its output.
func (svc *Service) RunCronJob(ctx context.Context, site Site, id int64) (agentproto.CronRunResult, error) {
	j, err := svc.cronJob(ctx, site, id)
	if err != nil {
		return agentproto.CronRunResult{}, err
	}
	var res agentproto.CronRunResult
	err = svc.agent.Call(ctx, agentproto.OpCronRun, agentproto.CronRunParams{Slug: site.Slug, Command: j.Command}, &res)
	return res, err
}

// CronLog returns the output of the job's last scheduled run.
func (svc *Service) CronLog(ctx context.Context, site Site, id int64) (agentproto.CronLogResult, error) {
	if _, err := svc.cronJob(ctx, site, id); err != nil {
		return agentproto.CronLogResult{}, err
	}
	var res agentproto.CronLogResult
	err := svc.agent.Call(ctx, agentproto.OpCronLog, agentproto.CronLogParams{Slug: site.Slug, ID: id}, &res)
	return res, err
}

// ResyncCron reinstalls the site's crontab from the database (after a repair).
func (svc *Service) ResyncCron(ctx context.Context, site Site) error {
	return svc.db.Tx(ctx, func(tx *sql.Tx) error { return svc.syncCron(ctx, tx, site) })
}
