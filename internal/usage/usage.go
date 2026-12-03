// Package usage measures the disk space each site takes: its files
// (measured by a file worker running as the site's user), its databases
// and its backups. Measures run in the background every few hours, never
// on a page view, and are kept as a daily history. A site that grows fast
// raises an alert.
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
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// Agent is the subset of the agent client the service needs.
type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

// Announcer sends a one-off alert to the owner's channels.
type Announcer interface {
	Announce(rule, subject, severity, text string)
}

// Site is a site to measure.
type Site struct {
	ID     int64
	Slug   string
	Domain string
}

// BackupSize is the space one site's snapshots take at a destination.
type BackupSize struct {
	DestinationID int64  `json:"destination_id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"` // local (this server), s3 or sftp
	Bytes         int64  `json:"bytes"`
	Snapshots     int    `json:"snapshots"`
}

const (
	// Interval is how often every site is measured.
	Interval = 6 * time.Hour
	keepDays = 400

	// A site grows fast when it gains at least growBytes and growShare of
	// its size since the day before.
	growBytes = 1 << 30
	growShare = 0.5
)

type Config struct {
	DB    *store.DB
	Agent Agent
	Jobs  *jobs.Runner
	Log   *slog.Logger
	// Sites lists the sites to measure.
	Sites func(ctx context.Context) ([]Site, error)
	// Backups adds up the sites' backups per slug (nil: none).
	Backups func(ctx context.Context) (map[string][]BackupSize, error)
	Alerts  Announcer
	Now     func() time.Time
}

type Service struct {
	c  Config
	mu sync.Mutex // one measure at a time: they read the whole disk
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

// Database is one of the site's databases.
type Database struct {
	Name   string `json:"name"`
	Engine string `json:"engine"` // mariadb or postgres
	Bytes  int64  `json:"bytes"`
}

// Detail is a site's last measure.
type Detail struct {
	MeasuredAt time.Time                `json:"measured_at"`
	Files      int64                    `json:"files"` // bytes on disk in the site's home
	FileCount  int64                    `json:"file_count"`
	Databases  []Database               `json:"databases"`
	Backups    []BackupSize             `json:"backups"`
	Folders    []agentproto.FSUsageItem `json:"folders"`
	Largest    []agentproto.FSUsageItem `json:"largest"`
	Skipped    int64                    `json:"skipped"`
	Truncated  bool                     `json:"truncated,omitempty"`
	// Problems are the parts that could not be measured this time.
	Problems []string `json:"problems,omitempty"`
}

// Summary is what a measure adds up to. Total is the space on this
// server: files, databases and the backups kept here.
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

// Measure measures one site now. backups are the sites' backup sizes from
// BackupSizes (nil: the site's backups are left as last measured).
func (s *Service) Measure(ctx context.Context, site Site, backups map[string][]BackupSize) (Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := Detail{Databases: []Database{}, Backups: []BackupSize{}}

	var fs agentproto.FSUsage
	if err := s.c.Agent.Call(ctx, agentproto.OpSiteUsage, agentproto.SiteUsageParams{Slug: site.Slug}, &fs); err != nil {
		return d, fmt.Errorf("measuring the files of %s: %w", site.Domain, err)
	}
	d.Files, d.FileCount, d.Folders, d.Largest, d.Skipped, d.Truncated = fs.Bytes, fs.Files, fs.Folders, fs.Largest, fs.Skipped, fs.Truncated
	if d.Folders == nil {
		d.Folders = []agentproto.FSUsageItem{}
	}
	if d.Largest == nil {
		d.Largest = []agentproto.FSUsageItem{}
	}

	prev, alerted, err := s.detail(ctx, site.ID)
	if err != nil {
		return d, err
	}
	for _, e := range []struct{ engine, name, label string }{{agentproto.EngineMariaDB, "mariadb", "MariaDB"}, {agentproto.EnginePostgres, "postgres", "PostgreSQL"}} {
		var res agentproto.DBListResult
		var known []Database
		if prev != nil {
			for _, db := range prev.Databases {
				if db.Engine == e.name {
					known = append(known, db)
				}
			}
		}
		err := s.c.Agent.Call(ctx, agentproto.OpDBList, agentproto.DBSiteParams{Slug: site.Slug, Engine: e.engine}, &res)
		if err == nil && res.Installed && !res.Running {
			if len(known) == 0 {
				// Installed but stopped, and the site had no databases
				// there: nothing to measure, nothing to report.
				continue
			}
			err = errors.New("it is not running")
		}
		if err != nil {
			// Keep the last known sizes, so a stopped server does not read
			// as the databases gone (and then as sudden growth).
			d.Problems = append(d.Problems, fmt.Sprintf("the %s databases could not be measured (%v): their last known size is counted", e.label, err))
			d.Databases = append(d.Databases, known...)
			continue
		}
		for _, db := range res.DBs {
			d.Databases = append(d.Databases, Database{Name: db.Name, Engine: e.name, Bytes: db.Bytes})
		}
	}

	if backups != nil {
		if b := backups[site.Slug]; b != nil {
			d.Backups = b
		}
	} else if prev != nil {
		d.Backups = prev.Backups
	}

	now := s.c.Now()
	d.MeasuredAt = now.UTC().Truncate(time.Second)
	sum := d.Summary()
	day := now.Format("2006-01-02")
	raw, err := json.Marshal(d)
	if err != nil {
		return d, err
	}
	var before *Summary
	err = s.c.DB.Tx(ctx, func(tx *sql.Tx) error {
		var b Summary
		err := tx.QueryRowContext(ctx, `SELECT files, databases FROM site_usage WHERE site_id = ? AND day < ? ORDER BY day DESC LIMIT 1`, site.ID, day).Scan(&b.Files, &b.Databases)
		if err == nil {
			before = &b
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO site_usage (site_id, day, files, databases, backups_here, backups_elsewhere) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (site_id, day) DO UPDATE SET files = excluded.files, databases = excluded.databases,
				backups_here = excluded.backups_here, backups_elsewhere = excluded.backups_elsewhere`,
			site.ID, day, sum.Files, sum.Databases, sum.BackupsHere, sum.BackupsElsewhere); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO site_usage_detail (site_id, measured_at, detail) VALUES (?, ?, ?)
			ON CONFLICT (site_id) DO UPDATE SET measured_at = excluded.measured_at, detail = excluded.detail`, site.ID, d.MeasuredAt.Unix(), string(raw))
		return err
	})
	if err != nil {
		return d, err
	}

	// Growing fast: at least 1 GB and half its size more than the day
	// before. Once a day at most.
	if before != nil && alerted != day && s.c.Alerts != nil {
		was, is := before.Files+before.Databases, sum.Files+sum.Databases
		if grew := is - was; grew >= growBytes && float64(grew) >= growShare*float64(was) {
			text := fmt.Sprintf("%s grew by %s since the day before: from %s to %s (files and databases).", site.Domain, Human(grew), Human(was), Human(is))
			if len(d.Folders) > 0 {
				text += fmt.Sprintf(" Its largest folder is %s (%s).", d.Folders[0].Path, Human(d.Folders[0].Bytes))
			}
			s.c.Alerts.Announce("Website growing fast", site.Domain, "warning", text)
			if _, err := s.c.DB.ExecContext(ctx, `UPDATE site_usage_detail SET alerted_day = ? WHERE site_id = ?`, day, site.ID); err != nil {
				s.c.Log.Warn("disk usage: saving the alert day", "err", err)
			}
		}
	}
	return d, nil
}

// Human writes a size for people.
func Human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%d KB", (n+1023)>>10)
	}
}

// detail is a site's last measure (nil: never measured) and the last day
// a growth alert went out.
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
		return nil, alerted, nil // an unreadable old detail is measured again
	}
	return &d, alerted, nil
}

func (s *Service) backups(ctx context.Context) map[string][]BackupSize {
	if s.c.Backups == nil {
		return map[string][]BackupSize{}
	}
	b, err := s.c.Backups(ctx)
	if err != nil {
		s.c.Log.Warn("disk usage: backups", "err", err)
	}
	if b == nil {
		b = map[string][]BackupSize{}
	}
	return b
}

// MeasureAll measures every site, then removes history past a year.
func (s *Service) MeasureAll(ctx context.Context) {
	list, err := s.c.Sites(ctx)
	if err != nil {
		s.c.Log.Warn("disk usage: list sites", "err", err)
		return
	}
	backups := s.backups(ctx)
	for _, site := range list {
		if ctx.Err() != nil {
			return
		}
		if _, err := s.Measure(ctx, site, backups); err != nil {
			s.c.Log.Warn("disk usage", "site", site.Domain, "err", err)
		}
	}
	cut := s.c.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	if _, err := s.c.DB.ExecContext(ctx, `DELETE FROM site_usage WHERE day < ?`, cut); err != nil {
		s.c.Log.Warn("disk usage: clean up", "err", err)
	}
}

// Run measures every site a few minutes after start, then every Interval.
func (s *Service) Run(ctx context.Context) {
	first := time.After(3 * time.Minute)
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
		case <-t.C:
		}
		s.MeasureAll(ctx)
	}
}

// StartMeasure measures one site now, as a job.
func (s *Service) StartMeasure(ctx context.Context, site Site, actorID int64) (jobs.Job, error) {
	var backups map[string][]BackupSize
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
				Human(sum.Files), d.FileCount, Human(sum.Databases), Human(sum.BackupsHere), Human(sum.BackupsElsewhere))
			for _, msg := range d.Problems {
				p.Logf("%s", msg)
			}
			return nil
		}},
	}
	return s.c.Jobs.SubmitTimeout(ctx, 45*time.Minute, "site.usage", "usage:"+site.Slug, "Measure the disk space of "+site.Domain, actorID, steps, nil)
}

// Day is one day of a site's history.
type Day struct {
	Day              string `json:"day"`
	Files            int64  `json:"files"`
	Databases        int64  `json:"databases"`
	BackupsHere      int64  `json:"backups_here"`
	BackupsElsewhere int64  `json:"backups_elsewhere"`
}

// Report is a site's last measure and its history, oldest day first.
type Report struct {
	Detail  *Detail  `json:"detail"`
	Summary *Summary `json:"summary"`
	History []Day    `json:"history"`
}

// Report returns a site's disk space.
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

// Latest returns every measured site's last summary, by site id.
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
