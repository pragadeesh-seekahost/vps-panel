// Package backup is the panel's side of backups: where they go
// (destinations), when they run and how long they are kept (plans), what
// happened (runs), and restoring a site. The agent runs restic.
package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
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

// ---------------------------------------------------------------- destinations

type Destination struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Kind           string    `json:"kind"`
	Summary        string    `json:"summary"`
	CreatedAt      time.Time `json:"created_at"`
	LastCheckAt    time.Time `json:"last_check_at,omitzero"`
	LastCheckOK    bool      `json:"last_check_ok"`
	LastCheckError string    `json:"last_check_error,omitempty"`
	Plans          int       `json:"plans"`
}

// DestinationInput is a new destination as the owner typed it.
type DestinationInput struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	// Password opens an existing repository; empty creates a new one with a
	// generated password.
	Password string `json:"password"`
}

// CreatedDestination is returned once, with the repository password.
type CreatedDestination struct {
	Destination Destination `json:"destination"`
	Password    string      `json:"password"`
	Created     bool        `json:"created"` // false: an existing repository was connected
}

var snapshotRe = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

var nameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._()-]{0,59}$`)

func destAAD(id int64) []byte { return []byte("backup-destination:" + strconv.FormatInt(id, 10)) }

func summarize(r agentproto.BackupRepo) string {
	switch r.Kind {
	case "local":
		return r.Path + " (this server)"
	case "s3":
		s := r.Endpoint + "/" + r.Bucket
		if p := strings.Trim(r.Path, "/"); p != "" {
			s += "/" + p
		}
		return s
	case "sftp":
		port := ""
		if r.Port != 0 && r.Port != 22 {
			port = ":" + strconv.Itoa(r.Port)
		}
		return r.User + "@" + r.Host + port + ":" + r.Path
	}
	return ""
}

// generatePassword makes a 32-character repository password.
func generatePassword() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, 32)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[n.Int64()]
	}
	return string(b)
}

// CreateDestination connects a destination: it creates the restic
// repository (or opens an existing one) before anything is saved.
func (svc *Service) CreateDestination(ctx context.Context, in DestinationInput) (CreatedDestination, error) {
	var res CreatedDestination
	in.Name = strings.TrimSpace(in.Name)
	if !nameRe.MatchString(in.Name) {
		return res, fault.Invalid("give the destination a name (up to 60 letters, digits and spaces)")
	}
	repo := agentproto.BackupRepo{
		Kind: in.Kind, Path: strings.TrimSpace(in.Path), Endpoint: strings.TrimSpace(in.Endpoint), Bucket: strings.TrimSpace(in.Bucket),
		Region: strings.TrimSpace(in.Region), AccessKey: strings.TrimSpace(in.AccessKey), SecretKey: in.SecretKey,
		Host: strings.TrimSpace(in.Host), Port: in.Port, User: strings.TrimSpace(in.User), Password: in.Password,
	}
	if repo.Kind == "s3" {
		// People paste URLs; restic wants the host.
		repo.Endpoint = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(repo.Endpoint, "https://"), "http://"), "/")
	}
	if repo.Password == "" {
		repo.Password = generatePassword()
	} else if len(repo.Password) < 16 {
		return res, fault.Invalid("the existing repository's password must have at least 16 characters")
	}
	var exists int
	if err := svc.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_destinations WHERE name = ?`, in.Name).Scan(&exists); err != nil {
		return res, err
	}
	if exists > 0 {
		return res, fault.Invalid("a destination with that name already exists")
	}
	var init agentproto.BackupInitResult
	if err := svc.agent.Call(ctx, agentproto.OpBackupInit, agentproto.BackupRepoParams{Repo: repo}, &init); err != nil {
		return res, err
	}
	plain, _ := json.Marshal(repo)
	now := svc.now().Unix()
	tx, err := svc.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `INSERT INTO backup_destinations (name, kind, summary, config_enc, created_at) VALUES (?, ?, ?, x'', ?)`,
		in.Name, repo.Kind, summarize(repo), now)
	if err != nil {
		return res, err
	}
	id, _ := r.LastInsertId()
	enc, err := svc.box.Seal(plain, destAAD(id))
	if err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE backup_destinations SET config_enc = ? WHERE id = ?`, enc, id); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	d, err := svc.Destination(ctx, id)
	return CreatedDestination{Destination: d, Password: repo.Password, Created: init.Created}, err
}

func (svc *Service) Destinations(ctx context.Context) ([]Destination, error) {
	rows, err := svc.db.QueryContext(ctx, `SELECT d.id, d.name, d.kind, d.summary, d.created_at, d.last_check_at, d.last_check_ok, d.last_check_error,
		(SELECT COUNT(*) FROM backup_plans p WHERE p.destination_id = d.id)
		FROM backup_destinations d ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Destination{}
	for rows.Next() {
		var d Destination
		var created, checked int64
		var ok int
		if err := rows.Scan(&d.ID, &d.Name, &d.Kind, &d.Summary, &created, &checked, &ok, &d.LastCheckError, &d.Plans); err != nil {
			return nil, err
		}
		d.CreatedAt = time.Unix(created, 0).UTC()
		if checked > 0 {
			d.LastCheckAt = time.Unix(checked, 0).UTC()
		}
		d.LastCheckOK = ok == 1
		out = append(out, d)
	}
	return out, rows.Err()
}

func (svc *Service) Destination(ctx context.Context, id int64) (Destination, error) {
	list, err := svc.Destinations(ctx)
	if err != nil {
		return Destination{}, err
	}
	for _, d := range list {
		if d.ID == id {
			return d, nil
		}
	}
	return Destination{}, fault.ErrNotFound
}

// repo opens a destination's sealed configuration.
func (svc *Service) repo(ctx context.Context, id int64) (agentproto.BackupRepo, string, error) {
	var r agentproto.BackupRepo
	var enc []byte
	var name string
	err := svc.db.QueryRowContext(ctx, `SELECT name, config_enc FROM backup_destinations WHERE id = ?`, id).Scan(&name, &enc)
	if errors.Is(err, sql.ErrNoRows) {
		return r, "", fault.ErrNotFound
	}
	if err != nil {
		return r, "", err
	}
	plain, err := svc.box.Open(enc, destAAD(id))
	if err != nil {
		return r, "", fmt.Errorf("opening the destination's settings: %w", err)
	}
	return r, name, json.Unmarshal(plain, &r)
}

// Password returns a destination's repository password (for safekeeping).
func (svc *Service) Password(ctx context.Context, id int64) (string, error) {
	r, _, err := svc.repo(ctx, id)
	return r.Password, err
}

// DeleteDestination forgets a destination. The backups stored there stay.
func (svc *Service) DeleteDestination(ctx context.Context, id int64) error {
	d, err := svc.Destination(ctx, id)
	if err != nil {
		return err
	}
	if d.Plans > 0 {
		return fault.Invalid("plans still back up to this destination; delete or change them first")
	}
	_, err = svc.db.ExecContext(ctx, `DELETE FROM backup_destinations WHERE id = ?`, id)
	return err
}

// SSHKey is the public key an SFTP server must accept.
func (svc *Service) SSHKey(ctx context.Context) (string, error) {
	var res agentproto.BackupSSHKeyResult
	err := svc.agent.Call(ctx, agentproto.OpBackupSSHKey, nil, &res)
	return res.PublicKey, err
}

// ---------------------------------------------------------------- plans

type Plan struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	DestinationID int64     `json:"destination_id"`
	Destination   string    `json:"destination"`
	AllSites      bool      `json:"all_sites"`
	SiteIDs       []int64   `json:"site_ids"`
	IncludeSystem bool      `json:"include_system"`
	Frequency     string    `json:"frequency"` // daily, weekly
	Weekday       int       `json:"weekday"`   // 0 = Sunday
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
	ids, _ := json.Marshal(p.SiteIDs)
	r, err := svc.db.ExecContext(ctx, `INSERT INTO backup_plans (name, destination_id, all_sites, site_ids, include_system, frequency, weekday, hour, keep_daily, keep_weekly, keep_monthly, enabled, last_run_day, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Name, p.DestinationID, p.AllSites, string(ids), p.IncludeSystem, p.Frequency, p.Weekday, p.Hour,
		p.KeepDaily, p.KeepWeekly, p.KeepMonthly, p.Enabled, svc.skipToday(p), svc.now().Unix())
	if err != nil {
		return p, err
	}
	id, _ := r.LastInsertId()
	return svc.Plan(ctx, id)
}

func (svc *Service) UpdatePlan(ctx context.Context, id int64, p Plan) (Plan, error) {
	if _, err := svc.Plan(ctx, id); err != nil {
		return p, err
	}
	if err := svc.validatePlan(ctx, &p); err != nil {
		return p, err
	}
	ids, _ := json.Marshal(p.SiteIDs)
	// A changed schedule starts counting from now, like a new plan; a run
	// already done today stays done.
	_, err := svc.db.ExecContext(ctx, `UPDATE backup_plans SET name = ?, destination_id = ?, all_sites = ?, site_ids = ?, include_system = ?, frequency = ?, weekday = ?, hour = ?,
		keep_daily = ?, keep_weekly = ?, keep_monthly = ?, enabled = ?,
		last_run_day = CASE WHEN ? != '' THEN ? ELSE last_run_day END WHERE id = ?`,
		p.Name, p.DestinationID, p.AllSites, string(ids), p.IncludeSystem, p.Frequency, p.Weekday, p.Hour,
		p.KeepDaily, p.KeepWeekly, p.KeepMonthly, p.Enabled, svc.skipToday(p), svc.skipToday(p), id)
	if err != nil {
		return p, err
	}
	return svc.Plan(ctx, id)
}

// skipToday returns today's date when today's run time has already
// passed, so a plan created or changed after it first runs at its next
// time instead of at once.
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
	rows, err := svc.db.QueryContext(ctx, `SELECT p.id, p.name, p.destination_id, d.name, p.all_sites, p.site_ids, p.include_system, p.frequency, p.weekday, p.hour,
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
			// A plan must never quietly back up nothing.
			rows.Close()
			return nil, fmt.Errorf("the website list of backup plan %q is damaged: %w", p.Name, err)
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

// scheduledAt is the plan's run time on the day of t (server time), or the
// zero time when the plan does not run that day.
func scheduledAt(p Plan, t time.Time) time.Time {
	if p.Frequency == "weekly" && int(t.Weekday()) != p.Weekday {
		return time.Time{}
	}
	return time.Date(t.Year(), t.Month(), t.Day(), p.Hour, 0, 0, 0, t.Location())
}

// nextRun is when the plan runs next. A run that is due but not done yet
// (another backup still running) is "now".
func nextRun(p Plan, lastDay string, now time.Time) time.Time {
	for d := 0; d <= 7; d++ {
		day := now.AddDate(0, 0, d)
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

// due reports whether the plan should run now: today's run time has passed
// and today's run has not started yet.
func due(p Plan, lastDay string, now time.Time) bool {
	at := scheduledAt(p, now)
	return p.Enabled && !at.IsZero() && !now.Before(at) && lastDay != now.Format(time.DateOnly)
}

// ---------------------------------------------------------------- runs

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
		dbs, err := svc.sites.Databases(ctx, *t.site)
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

// ---------------------------------------------------------------- snapshots and restore

type Snapshot struct {
	agentproto.BackupSnapshot
	Site    string `json:"site,omitempty"` // site domain, when the snapshot is of a site
	SiteID  int64  `json:"site_id,omitempty"`
	System  bool   `json:"system"`
	Safety  bool   `json:"safety"` // taken automatically before a restore
	Deleted bool   `json:"site_deleted,omitempty"`
}

// Snapshots lists a destination's snapshots, optionally of one site.
func (svc *Service) Snapshots(ctx context.Context, destID int64, site *sites.Site) ([]Snapshot, error) {
	repo, _, err := svc.repo(ctx, destID)
	if err != nil {
		return nil, err
	}
	params := agentproto.BackupSnapshotsParams{Repo: repo}
	if site != nil {
		params.Tag = "site:" + site.Slug
	}
	var res agentproto.BackupSnapshotsResult
	if err := svc.agent.Call(ctx, agentproto.OpBackupSnapshots, params, &res); err != nil {
		return nil, err
	}
	all, err := svc.sites.List(ctx)
	if err != nil {
		return nil, err
	}
	bySlug := map[string]sites.Site{}
	for _, s := range all {
		bySlug[s.Slug] = s
	}
	out := []Snapshot{}
	for _, s := range res.Snapshots {
		snap := Snapshot{BackupSnapshot: s, System: slices.Contains(s.Tags, "system"), Safety: slices.Contains(s.Tags, "pre-restore")}
		for _, t := range s.Tags {
			if slug, ok := strings.CutPrefix(t, "site:"); ok {
				if st, ok := bySlug[slug]; ok {
					snap.Site, snap.SiteID = st.Display, st.ID
				} else {
					snap.Site, snap.Deleted = slug, true
				}
			}
		}
		if !snap.System && snap.Site == "" {
			continue // not made by the panel
		}
		out = append(out, snap)
	}
	return out, nil
}

// Browse lists a folder of a site's public folder inside a snapshot.
func (svc *Service) Browse(ctx context.Context, destID int64, site sites.Site, snapshot, path string) (agentproto.BackupLsResult, error) {
	var res agentproto.BackupLsResult
	repo, _, err := svc.repo(ctx, destID)
	if err != nil {
		return res, err
	}
	err = svc.agent.Call(ctx, agentproto.OpBackupLs, agentproto.BackupLsParams{Repo: repo, Snapshot: snapshot, Slug: site.Slug, Path: path}, &res)
	return res, err
}

// RestoreRequest says what to put back.
type RestoreRequest struct {
	DestinationID int64    `json:"destination_id"`
	Snapshot      string   `json:"snapshot"`
	Files         bool     `json:"files"`
	Paths         []string `json:"paths"`
	DBs           []string `json:"dbs"`
}

// StartRestore restores a site from one of its snapshots. A safety backup
// of the site as it is now goes to the same destination first, so a
// restore can always be undone; if that fails, nothing is restored.
// SafetyStep is a job step that backs a site up before something replaces
// it (a staging copy pushed to live); the job stops if the backup fails.
func (svc *Service) SafetyStep(ctx context.Context, site sites.Site, destinationID int64, doing, undo string) (jobs.Step, error) {
	repo, destName, err := svc.repo(ctx, destinationID)
	if err != nil {
		return jobs.Step{}, fault.Invalid("choose where the safety backup goes")
	}
	return svc.safetyStep(repo, destinationID, destName, site, doing, undo), nil
}

// safetyStep backs the site up, tagged pre-restore, as part of a job that
// is about to replace its files or databases. doing names what replaces
// them ("restoring"), undo what the snapshot undoes ("restore").
func (svc *Service) safetyStep(repo agentproto.BackupRepo, destID int64, destName string, site sites.Site, doing, undo string) jobs.Step {
	t := target{site: &site}
	return jobs.Step{Name: "Safety backup of the site as it is now", Run: func(ctx context.Context, p *jobs.Progress) error {
		r, err := svc.db.ExecContext(ctx, `INSERT INTO backup_runs (destination_id, destination_name, title, origin, state, started_at) VALUES (?, ?, ?, 'pre_restore', 'running', ?)`,
			destID, destName, "Safety backup before "+doing+" "+site.Display, svc.now().Unix())
		if err != nil {
			return err
		}
		runID, _ := r.LastInsertId()
		res, err := svc.backupTarget(ctx, repo, t, []string{"pre-restore"})
		state, msg, n := "done", "", 1
		if err != nil {
			state, msg, n = "failed", err.Error(), 0
		}
		svc.db.ExecLogged(context.WithoutCancel(ctx), svc.log, `UPDATE backup_runs SET state = ?, snapshots = ?, failures = ?, bytes = ?, added = ?, error = ?, finished_at = ? WHERE id = ?`,
			state, n, 1-n, res.Bytes, res.Added, format.Truncate(msg, 2000), svc.now().Unix(), runID)
		if err != nil {
			return fmt.Errorf("the safety backup failed, so nothing was changed: %w", err)
		}
		p.Logf("Safety snapshot %s (restore it to undo this %s)", short(res.SnapshotID), undo)
		return nil
	}}
}

func (svc *Service) StartRestore(ctx context.Context, actorID int64, site sites.Site, req RestoreRequest) (jobs.Job, error) {
	repo, destName, err := svc.repo(ctx, req.DestinationID)
	if err != nil {
		return jobs.Job{}, fault.Invalid("choose a destination")
	}
	if err := req.validate(site); err != nil {
		return jobs.Job{}, err
	}
	steps := []jobs.Step{
		svc.safetyStep(repo, req.DestinationID, destName, site, "restoring", "restore"),
		{Name: "Restore " + req.what() + " from " + short(req.Snapshot), Run: func(ctx context.Context, p *jobs.Progress) error {
			return svc.restore(ctx, p, repo, site, req)
		}},
	}
	// The site's job slot keeps the site's other changes (and other
	// restores) out meanwhile.
	return svc.jobs.SubmitTimeout(ctx, 12*time.Hour, "backup.restore", "site:"+site.Slug, "Restore "+site.Display, actorID, steps, nil)
}

func (req RestoreRequest) validate(site sites.Site) error {
	switch {
	case !req.Files && len(req.DBs) == 0:
		return fault.Invalid("choose the files, databases or both")
	case !snapshotRe.MatchString(req.Snapshot):
		return fault.Invalid("choose a snapshot")
	case !req.Files && len(req.Paths) > 0:
		return fault.Invalid("choosing files needs a files restore")
	case len(req.Paths) > 200 || len(req.DBs) > 100:
		return fault.Invalid("too many items; restore the whole folder instead")
	}
	for _, p := range req.Paths {
		c := path.Clean("/" + p)
		if p == "" || c == "/" || c[1:] != strings.Trim(p, "/") || strings.ContainsAny(p, "\x00\n\r") {
			return fault.Invalid("invalid path: " + p)
		}
	}
	for _, db := range req.DBs {
		if !strings.HasPrefix(strings.TrimPrefix(db, "pg:"), site.Slug+"_") {
			return fault.Invalid("database " + db + " does not belong to this website")
		}
	}
	return nil
}

func (req RestoreRequest) what() string {
	switch {
	case !req.Files:
		return "databases"
	case len(req.DBs) == 0 && len(req.Paths) > 0:
		return strconv.Itoa(len(req.Paths)) + " item(s)"
	case len(req.DBs) == 0:
		return "files"
	}
	return "files and databases"
}

func (svc *Service) restore(ctx context.Context, p *jobs.Progress, repo agentproto.BackupRepo, site sites.Site, req RestoreRequest) error {
	var res agentproto.BackupRestoreResult
	err := svc.agent.Call(ctx, agentproto.OpBackupRestore, agentproto.BackupRestoreParams{
		Repo: repo, Snapshot: req.Snapshot, Slug: site.Slug, Files: req.Files, Paths: req.Paths, DBs: req.DBs,
	}, &res)
	if err != nil {
		return err
	}
	if res.Warning != "" {
		p.Logf("Warning: %s", res.Warning)
	}
	switch {
	case req.Files && len(req.Paths) == 0:
		p.Logf("Website files restored")
	case req.Files:
		p.Logf("%d item(s) restored", res.Files)
	}
	if len(res.DBs) > 0 {
		p.Logf("Databases restored: %s", strings.Join(res.DBs, ", "))
	}
	return nil
}

// ---------------------------------------------------------------- schedule

// Tasks start due plans and the weekly repository checks.
func (svc *Service) Tasks() []schedule.Task {
	return []schedule.Task{{Name: "backup schedule", First: time.Minute, Every: time.Minute, Run: svc.tick}}
}

// tick starts at most one thing: a due plan first, else a due check.
func (svc *Service) tick(ctx context.Context) error {
	if svc.jobs.Busy(JobTarget) {
		return nil // the next tick tries again; a late run is still today's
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
	rows.Close()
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

// recordUnstarted records a scheduled plan that could not start as a failed
// run, so the Backups page and the Overview show it, not only the alert.
func (svc *Service) recordUnstarted(ctx context.Context, p Plan, err error) {
	now := svc.now().Unix()
	svc.log.Warn("scheduled backup not started", "plan", p.Name, "err", err)
	svc.db.ExecLogged(ctx, svc.log, `INSERT INTO backup_runs (plan_id, destination_id, destination_name, title, origin, state, error, started_at, finished_at)
		VALUES (?, ?, ?, ?, 'schedule', 'failed', ?, ?, ?)`, p.ID, p.DestinationID, p.Destination, "Back up: "+p.Name, err.Error(), now, now)
	svc.alerts.Announce("Backup failed", p.Destination, "critical", "The scheduled backup "+p.Name+" could not start: "+err.Error())
}

// startDueCheck checks a destination that plans use once a week; a new
// destination holds nothing worth checking until a week after it was added.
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
		// Recorded first so a failing destination is not retried every minute.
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

// ---------------------------------------------------------------- helpers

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
