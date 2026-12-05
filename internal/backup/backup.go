// Package backup is the panel's side of backups: where they go
// (destinations), when they run and how long they are kept (plans), what
// happened (runs), and restoring a site. The agent runs restic.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// Agent is the subset of agentclient.Client the service needs.
type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

// JobTarget serialises backup runs and checks: restic locks a repository
// for most operations, and a backup takes disk and network bandwidth.
const JobTarget = "backup"

const (
	stateCopy   = "backup-state.db" // the agent backs this up in the system snapshot
	pruneEvery  = 7 * 24 * time.Hour
	checkEvery  = 7 * 24 * time.Hour
	checkSubset = 5 // percent of the data read back by the weekly check
	// keepLast backups are always kept besides the plan's daily, weekly and
	// monthly ones, so a manual or safety backup made today survives the
	// night's retention.
	keepLast = 3
)

type Service struct {
	db      *store.DB
	box     *secretbox.Box
	agent   Agent
	jobs    *jobs.Runner
	sites   *sites.Service
	alerts  *alerts.Engine
	log     *slog.Logger
	dataDir string
	now     func() time.Time
}

type Config struct {
	DB      *store.DB
	Box     *secretbox.Box
	Agent   Agent
	Jobs    *jobs.Runner
	Sites   *sites.Service
	Alerts  *alerts.Engine
	Log     *slog.Logger
	DataDir string // the panel's data folder (/var/lib/skpanel), shared with the agent
}

func New(c Config) *Service {
	return &Service{db: c.DB, box: c.Box, agent: c.Agent, jobs: c.Jobs, sites: c.Sites, alerts: c.Alerts, log: c.Log, dataDir: c.DataDir, now: time.Now}
}

type Run struct {
	ID            int64     `json:"id"`
	PlanID        int64     `json:"plan_id,omitempty"`
	DestinationID int64     `json:"destination_id,omitempty"`
	Destination   string    `json:"destination"`
	Title         string    `json:"title"`
	Origin        string    `json:"origin"`
	State         string    `json:"state"` // running, done, partial, failed
	JobID         string    `json:"job_id,omitempty"`
	Snapshots     int       `json:"snapshots"`
	Failures      int       `json:"failures"`
	Bytes         int64     `json:"bytes"`
	Added         int64     `json:"added"`
	Error         string    `json:"error,omitempty"`
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at,omitzero"`
}

const runCols = `id, COALESCE(plan_id, 0), COALESCE(destination_id, 0), destination_name, title, origin, state, job_id, snapshots, failures, bytes, added, error, started_at, finished_at`

func scanRun(s interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var started, finished int64
	err := s.Scan(&r.ID, &r.PlanID, &r.DestinationID, &r.Destination, &r.Title, &r.Origin, &r.State, &r.JobID, &r.Snapshots, &r.Failures, &r.Bytes, &r.Added, &r.Error, &started, &finished)
	r.StartedAt = time.Unix(started, 0).UTC()
	if finished > 0 {
		r.FinishedAt = time.Unix(finished, 0).UTC()
	}
	return r, err
}

func (svc *Service) Run(ctx context.Context, id int64) (Run, error) {
	r, err := scanRun(svc.db.QueryRowContext(ctx, `SELECT `+runCols+` FROM backup_runs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, fault.ErrNotFound
	}
	return r, err
}

func (svc *Service) Runs(ctx context.Context, limit int) ([]Run, error) {
	rows, err := svc.db.QueryContext(ctx, `SELECT `+runCols+` FROM backup_runs ORDER BY started_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Recover marks runs left "running" by a panel restart.
func (svc *Service) Recover(ctx context.Context) error {
	_, err := svc.db.ExecContext(ctx, `UPDATE backup_runs SET state = 'failed', error = 'The panel restarted while this was running.', finished_at = ? WHERE state = 'running'`, svc.now().Unix())
	return err
}

// target is one snapshot a run takes.
type target struct {
	site   *sites.Site // nil for the system configuration
	system bool
}

func (t target) label() string {
	if t.system {
		return "panel configuration"
	}
	return t.site.Display
}

func (t target) tag() string {
	if t.system {
		return "system"
	}
	return "site:" + t.site.Slug
}

// planTargets resolves what a plan backs up now (sites deleted since are skipped).
func (svc *Service) planTargets(ctx context.Context, p Plan) ([]target, error) {
	all, err := svc.sites.List(ctx)
	if err != nil {
		return nil, err
	}
	var ts []target
	for i := range all {
		s := all[i]
		if s.State == "deleting" || s.State == "creating" {
			continue
		}
		if p.AllSites || slices.Contains(p.SiteIDs, s.ID) {
			ts = append(ts, target{site: &s})
		}
	}
	if p.IncludeSystem {
		ts = append(ts, target{system: true})
	}
	return ts, nil
}

type retention struct{ daily, weekly, monthly int }

// StartPlan runs a plan now in the background.
func (svc *Service) StartPlan(ctx context.Context, actorID, planID int64, origin string) (jobs.Job, error) {
	p, err := svc.Plan(ctx, planID)
	if err != nil {
		return jobs.Job{}, err
	}
	ts, err := svc.planTargets(ctx, p)
	if err != nil {
		return jobs.Job{}, err
	}
	if len(ts) == 0 {
		return jobs.Job{}, fault.Invalid("this plan has nothing to back up: its websites were deleted. Edit the plan or switch it off")
	}
	keep := &retention{p.KeepDaily, p.KeepWeekly, p.KeepMonthly}
	return svc.startRun(ctx, actorID, p.ID, p.DestinationID, JobTarget, "Back up: "+p.Name, origin, ts, keep)
}

// StartSite backs up one site to a destination now.
func (svc *Service) StartSite(ctx context.Context, actorID int64, site sites.Site, destID int64) (jobs.Job, error) {
	if _, err := svc.Destination(ctx, destID); err != nil {
		return jobs.Job{}, fault.Invalid("choose a destination")
	}
	// The site's own job slot: its managers can follow it, and it keeps
	// the site's other changes out meanwhile. restic lets backups to the
	// same repository run side by side.
	return svc.startRun(ctx, actorID, 0, destID, "site:"+site.Slug, "Back up "+site.Display, "manual", []target{{site: &site}}, nil)
}

func (svc *Service) startRun(ctx context.Context, actorID, planID, destID int64, jobTarget, title, origin string, ts []target, keep *retention) (jobs.Job, error) {
	repo, destName, err := svc.repo(ctx, destID)
	if err != nil {
		return jobs.Job{}, err
	}
	if svc.jobs.Busy(jobTarget) {
		return jobs.Job{}, jobs.ErrBusy
	}
	run := &backupRun{svc: svc, destID: destID, destName: destName, title: title, origin: origin, repo: repo, keep: keep, targets: len(ts)}
	if run.id, err = svc.insertRun(ctx, planID, destID, destName, title, origin); err != nil {
		return jobs.Job{}, err
	}
	steps := make([]jobs.Step, 0, len(ts)+1)
	for _, t := range ts {
		steps = append(steps, jobs.Step{Name: "Back up " + t.label(), Run: func(ctx context.Context, p *jobs.Progress) error {
			run.backUp(ctx, p, t)
			return nil
		}})
	}
	steps = append(steps, jobs.Step{Name: "Finish", Run: run.finish})
	job, err := svc.jobs.SubmitTimeout(ctx, 12*time.Hour, "backup.run", jobTarget, title, actorID, steps, run.record)
	if err != nil {
		svc.db.ExecLogged(context.WithoutCancel(ctx), svc.log, `DELETE FROM backup_runs WHERE id = ?`, run.id)
		return job, err
	}
	svc.db.ExecLogged(ctx, svc.log, `UPDATE backup_runs SET job_id = ? WHERE id = ?`, job.ID, run.id)
	return job, nil
}

func (svc *Service) insertRun(ctx context.Context, planID, destID int64, destName, title, origin string) (int64, error) {
	var plan any
	if planID > 0 {
		plan = planID
	}
	r, err := svc.db.ExecContext(ctx, `INSERT INTO backup_runs (plan_id, destination_id, destination_name, title, origin, state, started_at) VALUES (?, ?, ?, ?, ?, 'running', ?)`,
		plan, destID, destName, title, origin, svc.now().Unix())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// backupRun is one run of backups to a destination, added up for its record.
type backupRun struct {
	svc      *Service
	id       int64
	destID   int64
	destName string
	title    string
	origin   string
	repo     agentproto.BackupRepo
	keep     *retention
	targets  int

	snaps, failures int
	bytes, added    int64
	failed          []string
}

// backUp takes one target's snapshot. A failure does not stop the others;
// the run reports it.
func (r *backupRun) backUp(ctx context.Context, p *jobs.Progress, t target) {
	res, err := r.svc.backupTarget(ctx, r.repo, t, nil)
	if err != nil {
		r.failures++
		r.failed = append(r.failed, t.label())
		p.Logf("✗ %s: %v", t.label(), err)
		return
	}
	r.snaps++
	r.bytes += res.Bytes
	r.added += res.Added
	p.Logf("Snapshot %s: %s files, %s, %s new", short(res.SnapshotID), strconv.FormatInt(res.Files, 10), format.Bytes(res.Bytes), format.Bytes(res.Added))
	if res.Warnings != "" {
		p.Logf("%s", res.Warnings)
	}
	if r.keep != nil {
		r.svc.applyRetention(ctx, p, r.destID, r.repo, t.tag(), *r.keep)
	}
}

func (r *backupRun) finish(context.Context, *jobs.Progress) error {
	if r.failures > 0 {
		return fmt.Errorf("%d of %d backups failed: %s", r.failures, r.targets, strings.Join(r.failed, ", "))
	}
	return nil
}

// record saves how the run ended; a scheduled run that failed raises an alert.
func (r *backupRun) record(ctx context.Context, jobErr error) {
	state, msg := "done", ""
	switch {
	case r.failures > 0 && r.snaps > 0:
		state, msg = "partial", jobErr.Error()
	case jobErr != nil:
		state, msg = "failed", jobErr.Error()
	}
	r.svc.db.ExecLogged(context.WithoutCancel(ctx), r.svc.log, `UPDATE backup_runs SET state = ?, snapshots = ?, failures = ?, bytes = ?, added = ?, error = ?, finished_at = ? WHERE id = ?`,
		state, r.snaps, r.failures, r.bytes, r.added, format.Truncate(msg, 2000), r.svc.now().Unix(), r.id)
	if state != "done" && r.origin == "schedule" {
		r.svc.alerts.Announce("Backup failed", r.destName, "critical", fmt.Sprintf("%s: %s", r.title, msg))
	}
}

// backupTarget takes one snapshot.
func (svc *Service) backupTarget(ctx context.Context, repo agentproto.BackupRepo, t target, tags []string) (agentproto.BackupRunResult, error) {
	var res agentproto.BackupRunResult
	params := agentproto.BackupRunParams{Repo: repo, Tags: tags}
	if t.system {
		params.System = true
		cp := filepath.Join(svc.dataDir, stateCopy)
		_ = os.Remove(cp)
		// A consistent copy of the panel's database while it keeps running.
		if _, err := svc.db.ExecContext(ctx, `VACUUM INTO ?`, cp); err != nil {
			return res, fmt.Errorf("copying the panel database: %w", err)
		}
		defer os.Remove(cp)
	} else {
		params.Slug = t.site.Slug
		dbs, err := svc.sites.DBs("").List(ctx, *t.site)
		switch {
		case err != nil:
			return res, fmt.Errorf("listing the site's databases: %w", err)
		case dbs.Installed && !dbs.Running:
			return res, errors.New("MariaDB is not running, so the site's databases cannot be backed up")
		}
		for _, d := range dbs.DBs {
			params.DBs = append(params.DBs, d.Name)
		}
		// PostgreSQL databases go in as "pg:<name>" (dumped to <name>.pgsql).
		pg, err := svc.sites.DBs(agentproto.EnginePostgres).List(ctx, *t.site)
		switch {
		case err != nil:
			return res, fmt.Errorf("listing the site's PostgreSQL databases: %w", err)
		case pg.Installed && !pg.Running:
			return res, errors.New("PostgreSQL is not running, so the site's databases cannot be backed up")
		}
		for _, d := range pg.DBs {
			params.DBs = append(params.DBs, "pg:"+d.Name)
		}
	}
	err := svc.agent.Call(ctx, agentproto.OpBackupRun, params, &res)
	return res, err
}

// applyRetention forgets snapshots the plan no longer keeps; once a week
// it also frees their space (prune), which takes longer.
func (svc *Service) applyRetention(ctx context.Context, p *jobs.Progress, destID int64, repo agentproto.BackupRepo, tag string, keep retention) {
	var lastPrune int64
	_ = svc.db.QueryRowContext(ctx, `SELECT last_prune_at FROM backup_destinations WHERE id = ?`, destID).Scan(&lastPrune)
	prune := svc.now().Sub(time.Unix(lastPrune, 0)) > pruneEvery
	var res agentproto.BackupForgetResult
	err := svc.agent.Call(ctx, agentproto.OpBackupForget, agentproto.BackupForgetParams{
		Repo: repo, Tag: tag, KeepLast: keepLast, KeepDaily: keep.daily, KeepWeekly: keep.weekly, KeepMonthly: keep.monthly, Prune: prune,
	}, &res)
	if err != nil {
		p.Logf("Retention could not be applied: %v", err)
		return
	}
	if res.Removed > 0 {
		p.Logf("Removed %d old snapshot(s) by the plan's retention", res.Removed)
	}
	if prune {
		svc.db.ExecLogged(ctx, svc.log, `UPDATE backup_destinations SET last_prune_at = ? WHERE id = ?`, svc.now().Unix(), destID)
		p.Logf("Freed the space of removed snapshots")
	}
}

// StartCheck verifies a destination's repository in the background.
func (svc *Service) StartCheck(ctx context.Context, actorID, destID int64, origin string) (jobs.Job, error) {
	repo, name, err := svc.repo(ctx, destID)
	if err != nil {
		return jobs.Job{}, err
	}
	return svc.jobs.SubmitTimeout(ctx, 12*time.Hour, "backup.check", JobTarget, "Check backups at "+name, actorID, []jobs.Step{{
		Name: "Check the repository and read back " + strconv.Itoa(checkSubset) + "% of the data",
		Run: func(ctx context.Context, p *jobs.Progress) error {
			var out agentproto.CommandOutput
			err := svc.agent.Call(ctx, agentproto.OpBackupCheck, agentproto.BackupCheckParams{Repo: repo, ReadSubset: checkSubset}, &out)
			if out.Output != "" {
				p.Logf("%s", out.Output)
			}
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			svc.db.ExecLogged(context.WithoutCancel(ctx), svc.log, `UPDATE backup_destinations SET last_check_at = ?, last_check_ok = ?, last_check_error = ? WHERE id = ?`,
				svc.now().Unix(), err == nil, format.Truncate(msg, 1000), destID)
			if err != nil && origin == "schedule" {
				svc.alerts.Announce("Backup check failed", name, "critical", "The weekly check of the backups at "+name+" failed: "+msg)
			}
			return err
		},
	}}, nil)
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// SiteBackupSize is the space one site's snapshots take at a destination.
type SiteBackupSize struct {
	DestinationID int64  `json:"destination_id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"` // local (this server), s3 or sftp
	Bytes         int64  `json:"bytes"`
	Snapshots     int    `json:"snapshots"`
}

// SiteSizes adds up, per site slug, the space each site's snapshots added
// at each destination (after compression when restic recorded it).
// Repositories share data between snapshots, so this is what the site's
// backups brought in, not what deleting them would free exactly. A
// destination that cannot be read is left out and its error returned
// with the rest.
func (svc *Service) SiteSizes(ctx context.Context) (map[string][]SiteBackupSize, error) {
	dests, err := svc.Destinations(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]SiteBackupSize{}
	var errs []error
	for _, d := range dests {
		repo, _, err := svc.repo(ctx, d.ID)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d.Name, err))
			continue
		}
		var res agentproto.BackupSnapshotsResult
		if err := svc.agent.Call(ctx, agentproto.OpBackupSnapshots, agentproto.BackupSnapshotsParams{Repo: repo}, &res); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d.Name, err))
			continue
		}
		per := map[string]*SiteBackupSize{}
		for _, s := range res.Snapshots {
			for _, t := range s.Tags {
				slug, ok := strings.CutPrefix(t, "site:")
				if !ok {
					continue
				}
				b := per[slug]
				if b == nil {
					b = &SiteBackupSize{DestinationID: d.ID, Name: d.Name, Kind: d.Kind}
					per[slug] = b
				}
				b.Snapshots++
				if s.Stored > 0 {
					b.Bytes += s.Stored
				} else {
					b.Bytes += s.Added
				}
			}
		}
		for slug, b := range per {
			out[slug] = append(out[slug], *b)
		}
	}
	return out, errors.Join(errs...)
}
