// Package usage measures the disk space each site takes.
package usage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/backup"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

type Announcer interface {
	Announce(rule, subject, severity, text string)
}

const (
	Interval = 6 * time.Hour
	keepDays = 400

	growBytes = 1 << 30
	growShare = 0.5
)

type Config struct {
	DB      *store.DB
	Agent   Agent
	Jobs    *jobs.Runner
	Log     *slog.Logger
	Sites   func(ctx context.Context) ([]sites.Site, error)
	Backups func(ctx context.Context) (map[string][]backup.SiteBackupSize, error)
	Alerts  Announcer
	Now     func() time.Time
}

type Service struct {
	c  Config
	mu sync.Mutex
}

func New(c Config) *Service {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Log == nil {
		c.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{c: c}
}

type Database struct {
	Name   string `json:"name"`
	Engine string `json:"engine"`
	Bytes  int64  `json:"bytes"`
}

type Detail struct {
	MeasuredAt time.Time                `json:"measured_at"`
	Files      int64                    `json:"files"`
	FileCount  int64                    `json:"file_count"`
	Databases  []Database               `json:"databases"`
	Backups    []backup.SiteBackupSize  `json:"backups"`
	Folders    []agentproto.FSUsageItem `json:"folders"`
	Largest    []agentproto.FSUsageItem `json:"largest"`
	Skipped    int64                    `json:"skipped"`
	Truncated  bool                     `json:"truncated,omitempty"`
	Problems   []string                 `json:"problems,omitempty"`
}

type Summary struct {
	Files            int64     `json:"files"`
	Databases        int64     `json:"databases"`
	BackupsHere      int64     `json:"backups_here"`
	BackupsElsewhere int64     `json:"backups_elsewhere"`
	Total            int64     `json:"total"`
	MeasuredAt       time.Time `json:"measured_at"`
}

func (d Detail) Summary() Summary {
	s := Summary{Files: d.Files, MeasuredAt: d.MeasuredAt}
	for _, db := range d.Databases {
		s.Databases += db.Bytes
	}
	for _, b := range d.Backups {
		if b.Kind == "local" {
			s.BackupsHere += b.Bytes
		} else {
			s.BackupsElsewhere += b.Bytes
		}
	}
	s.Total = s.Files + s.Databases + s.BackupsHere
	return s
}

func (s *Service) Measure(ctx context.Context, site sites.Site, backups map[string][]backup.SiteBackupSize) (Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := Detail{Databases: []Database{}, Backups: []backup.SiteBackupSize{}}
	if err := s.measureFiles(ctx, site, &d); err != nil {
		return d, err
	}
	prev, alerted, err := s.detail(ctx, site.ID)
	if err != nil {
		return d, err
	}
	for _, e := range dbEngines {
		s.measureDatabases(ctx, site, e, prev, &d)
	}
	switch {
	case backups != nil:
		if b := backups[site.Slug]; b != nil {
			d.Backups = b
		}
	case prev != nil:
		d.Backups = prev.Backups
	}
	now := s.c.Now()
	d.MeasuredAt = now.UTC().Truncate(time.Second)
	day := now.Format("2006-01-02")
	before, err := s.save(ctx, site.ID, day, d)
	if err != nil {
		return d, err
	}
	if before != nil && alerted != day && s.c.Alerts != nil {
		s.alertGrowth(ctx, site, day, *before, d)
	}
	return d, nil
}

func (s *Service) measureFiles(ctx context.Context, site sites.Site, d *Detail) error {
	var fs agentproto.FSUsage
	if err := s.c.Agent.Call(ctx, agentproto.OpSiteUsage, agentproto.SiteUsageParams{Slug: site.Slug}, &fs); err != nil {
		return fmt.Errorf("measuring the files of %s: %w", site.Domain, err)
	}
	d.Files, d.FileCount, d.Skipped, d.Truncated = fs.Bytes, fs.Files, fs.Skipped, fs.Truncated
	d.Folders = append([]agentproto.FSUsageItem{}, fs.Folders...)
	d.Largest = append([]agentproto.FSUsageItem{}, fs.Largest...)
	return nil
}

type dbEngine struct{ engine, name, label string }

var dbEngines = []dbEngine{
	{agentproto.EngineMariaDB, "mariadb", "MariaDB"},
	{agentproto.EnginePostgres, "postgres", "PostgreSQL"},
}

func (s *Service) measureDatabases(ctx context.Context, site sites.Site, e dbEngine, prev *Detail, d *Detail) {
	var known []Database
	if prev != nil {
		for _, db := range prev.Databases {
			if db.Engine == e.name {
				known = append(known, db)
			}
		}
	}
	var res agentproto.DBListResult
	err := s.c.Agent.Call(ctx, agentproto.OpDBList, agentproto.DBSiteParams{Slug: site.Slug, Engine: e.engine}, &res)
	if err == nil && res.Installed && !res.Running {
		if len(known) == 0 {
			return
		}
		err = errors.New("it is not running")
	}
	if err != nil {
		d.Problems = append(d.Problems, fmt.Sprintf("the %s databases could not be measured (%v): their last known size is counted", e.label, err))
		d.Databases = append(d.Databases, known...)
		return
	}
	for _, db := range res.DBs {
		d.Databases = append(d.Databases, Database{Name: db.Name, Engine: e.name, Bytes: db.Bytes})
	}
}

func (s *Service) save(ctx context.Context, siteID int64, day string, d Detail) (*Summary, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	sum := d.Summary()
	var before *Summary
	err = s.c.DB.Tx(ctx, func(tx *sql.Tx) error {
		var b Summary
		err := tx.QueryRowContext(ctx, `SELECT files, databases FROM site_usage WHERE site_id = ? AND day < ? ORDER BY day DESC LIMIT 1`, siteID, day).Scan(&b.Files, &b.Databases)
		if err == nil {
			before = &b
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO site_usage (site_id, day, files, databases, backups_here, backups_elsewhere) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (site_id, day) DO UPDATE SET files = excluded.files, databases = excluded.databases,
				backups_here = excluded.backups_here, backups_elsewhere = excluded.backups_elsewhere`,
			siteID, day, sum.Files, sum.Databases, sum.BackupsHere, sum.BackupsElsewhere); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO site_usage_detail (site_id, measured_at, detail) VALUES (?, ?, ?)
			ON CONFLICT (site_id) DO UPDATE SET measured_at = excluded.measured_at, detail = excluded.detail`, siteID, d.MeasuredAt.Unix(), string(raw))
		return err
	})
	return before, err
}

func (s *Service) alertGrowth(ctx context.Context, site sites.Site, day string, before Summary, d Detail) {
	sum := d.Summary()
	was, is := before.Files+before.Databases, sum.Files+sum.Databases
	grew := is - was
	if grew < growBytes || float64(grew) < growShare*float64(was) {
		return
	}
	text := fmt.Sprintf("%s grew by %s since the day before: from %s to %s (files and databases).", site.Domain, format.Bytes(grew), format.Bytes(was), format.Bytes(is))
	if len(d.Folders) > 0 {
		text += fmt.Sprintf(" Its largest folder is %s (%s).", d.Folders[0].Path, format.Bytes(d.Folders[0].Bytes))
	}
	s.c.Alerts.Announce("Website growing fast", site.Domain, "warning", text)
	if _, err := s.c.DB.ExecContext(ctx, `UPDATE site_usage_detail SET alerted_day = ? WHERE site_id = ?`, day, site.ID); err != nil {
		s.c.Log.Warn("disk usage: saving the alert day", "err", err)
	}
}

func (s *Service) detail(ctx context.Context, siteID int64) (*Detail, string, error) {
	var raw, alerted string
	err := s.c.DB.QueryRowContext(ctx, `SELECT detail, alerted_day FROM site_usage_detail WHERE site_id = ?`, siteID).Scan(&raw, &alerted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var d Detail
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, alerted, nil
	}
	return &d, alerted, nil
}

func (s *Service) backups(ctx context.Context) map[string][]backup.SiteBackupSize {
	if s.c.Backups == nil {
		return map[string][]backup.SiteBackupSize{}
	}
	b, err := s.c.Backups(ctx)
	if err != nil {
		s.c.Log.Warn("disk usage: backups", "err", err)
	}
	if b == nil {
		b = map[string][]backup.SiteBackupSize{}
	}
	return b
}

func (s *Service) MeasureAll(ctx context.Context) error {
	list, err := s.c.Sites(ctx)
	if err != nil {
		return err
	}
	backups := s.backups(ctx)
	for _, site := range list {
		if ctx.Err() != nil {
			return nil
		}
		if _, err := s.Measure(ctx, site, backups); err != nil {
			s.c.Log.Warn("disk usage", "site", site.Domain, "err", err)
		}
	}
	cut := s.c.Now().AddDate(0, 0, -keepDays).Format(time.DateOnly)
	_, err = s.c.DB.ExecContext(ctx, `DELETE FROM site_usage WHERE day < ?`, cut)
	return err
}

func (s *Service) Tasks() []schedule.Task {
	return []schedule.Task{{Name: "disk usage", First: 3 * time.Minute, Every: Interval, Run: s.MeasureAll}}
}

func (s *Service) StartMeasure(ctx context.Context, site sites.Site, actorID int64) (jobs.Job, error) {
	var backups map[string][]backup.SiteBackupSize
	steps := []jobs.Step{
		{Name: "Add up the backups", Run: func(ctx context.Context, p *jobs.Progress) error {
			backups = s.backups(ctx)
			return nil
		}},
		{Name: "Measure the files and databases", Run: func(ctx context.Context, p *jobs.Progress) error {
			d, err := s.Measure(ctx, site, backups)
			if err != nil {
				return err
			}
			sum := d.Summary()
			p.Logf("Files: %s in %d files. Databases: %s. Backups on this server: %s; elsewhere: %s.",
				format.Bytes(sum.Files), d.FileCount, format.Bytes(sum.Databases), format.Bytes(sum.BackupsHere), format.Bytes(sum.BackupsElsewhere))
			for _, msg := range d.Problems {
				p.Logf("%s", msg)
			}
			return nil
		}},
	}
	return s.c.Jobs.SubmitTimeout(ctx, 45*time.Minute, "site.usage", "usage:"+site.Slug, "Measure the disk space of "+site.Domain, actorID, steps, nil)
}

type Day struct {
	Day              string `json:"day"`
	Files            int64  `json:"files"`
	Databases        int64  `json:"databases"`
	BackupsHere      int64  `json:"backups_here"`
	BackupsElsewhere int64  `json:"backups_elsewhere"`
}

type Report struct {
	Detail  *Detail  `json:"detail"`
	Summary *Summary `json:"summary"`
	History []Day    `json:"history"`
}

func (s *Service) Report(ctx context.Context, siteID int64) (Report, error) {
	r := Report{History: []Day{}}
	d, _, err := s.detail(ctx, siteID)
	if err != nil {
		return r, err
	}
	if d != nil {
		sum := d.Summary()
		r.Detail, r.Summary = d, &sum
	}
	rows, err := s.c.DB.QueryContext(ctx, `SELECT day, files, databases, backups_here, backups_elsewhere FROM site_usage WHERE site_id = ? AND day >= ? ORDER BY day`,
		siteID, s.c.Now().AddDate(-1, 0, 0).Format("2006-01-02"))
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Day
		if err := rows.Scan(&x.Day, &x.Files, &x.Databases, &x.BackupsHere, &x.BackupsElsewhere); err != nil {
			return r, err
		}
		r.History = append(r.History, x)
	}
	return r, rows.Err()
}

func (s *Service) Latest(ctx context.Context) (map[int64]Summary, error) {
	rows, err := s.c.DB.QueryContext(ctx, `SELECT site_id, detail FROM site_usage_detail`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Summary{}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var d Detail
		if json.Unmarshal([]byte(raw), &d) == nil {
			out[id] = d.Summary()
		}
	}
	return out, rows.Err()
}
