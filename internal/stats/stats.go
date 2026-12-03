// Package stats keeps each site's visitor stats: the panel reads the site's
// own web server log through the agent every few minutes and adds up what
// it finds per hour, day and month. Nothing is added to the site's pages
// and no address is stored: visitors are told apart by keyed hashes that
// are deleted when their day is over.
package stats

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// Agent is the subset of the agent client the service needs.
type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

// Site is a site whose log is read.
type Site struct {
	ID     int64
	Slug   string
	Domain string
	// Aliases are the site's other names: links from them are not
	// counted as referrers.
	Aliases []string
}

const (
	// Interval is how often every site's log is read.
	Interval = 5 * time.Minute
	// maxReads bounds the agent calls of one collection (each reads up to
	// a few megabytes); a larger backlog is finished on the next rounds.
	maxReads = 20
	// topCap bounds the entries of a top list in one day or month; more
	// are added up under the "" entry.
	topCap = 1000
	// TopShown is how many entries of each top list a report shows.
	TopShown = 10

	keepDays    = 400 // daily totals: 12 months and a bit
	keepHours   = 8   // days of hourly totals
	keepTopDays = 35  // days of daily top lists
	keepMonths  = 13  // months of monthly top lists
	geoEvery    = 24 * time.Hour
	keySetting  = "stats_key"
)

type Config struct {
	DB    *store.DB
	Agent Agent
	Log   *slog.Logger
	// Sites lists the sites to read.
	Sites func(ctx context.Context) ([]Site, error)
	// Now replaces the clock in tests.
	Now func() time.Time
}

type Service struct {
	db    *store.DB
	agent Agent
	log   *slog.Logger
	sites func(ctx context.Context) ([]Site, error)
	now   func() time.Time

	mu sync.Mutex // one collection at a time
}

func New(c Config) *Service {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Log == nil {
		c.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{db: c.DB, agent: c.Agent, log: c.Log, sites: c.Sites, now: c.Now}
}

// key is the server's key for visitor hashes, made on first use.
func (s *Service) key(ctx context.Context) ([]byte, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, keySetting).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		b := make([]byte, 32)
		rand.Read(b)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO NOTHING`, keySetting, hex.EncodeToString(b)); err != nil {
			return nil, err
		}
		err = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, keySetting).Scan(&v)
	}
	if err != nil {
		return nil, err
	}
	k, err := hex.DecodeString(v)
	if err != nil || len(k) != 32 {
		return nil, fmt.Errorf("stats key: not 32 bytes")
	}
	return k, nil
}

// Collect reads what a site's log gained since the last read.
func (s *Service) Collect(ctx context.Context, site Site) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, err := s.key(ctx)
	if err != nil {
		return err
	}
	hosts := []string{}
	for _, h := range append([]string{site.Domain}, site.Aliases...) {
		if stack.ValidDomain(h) == nil && len(hosts) < 100 {
			hosts = append(hosts, h)
		}
	}
	var inode, pos int64
	err = s.db.QueryRowContext(ctx, `SELECT inode, pos FROM site_stats_cursor WHERE site_id = ?`, site.ID).Scan(&inode, &pos)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for range maxReads {
		var res agentproto.SiteStatsResult
		p := agentproto.SiteStatsParams{Slug: site.Slug, Hosts: hosts, Inode: uint64(inode), Offset: pos, Key: key}
		if err := s.agent.Call(ctx, agentproto.OpSiteStats, p, &res); err != nil {
			return err
		}
		if err := s.merge(ctx, site.ID, res); err != nil {
			return err
		}
		inode, pos = int64(res.Inode), res.Offset
		if !res.More {
			break
		}
	}
	return nil
}

// CollectAll reads every site's log.
func (s *Service) CollectAll(ctx context.Context) {
	list, err := s.sites(ctx)
	if err != nil {
		s.log.Warn("visitor stats: list sites", "err", err)
		return
	}
	for _, site := range list {
		if ctx.Err() != nil {
			return
		}
		if err := s.Collect(ctx, site); err != nil {
			s.log.Warn("visitor stats", "site", site.Domain, "err", err)
		}
	}
}

// Run reads the logs every Interval, keeps the country database fresh and
// removes old stats, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	var lastGeo, lastClean time.Time
	first := time.After(time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
		case <-t.C:
		}
		now := s.now()
		if now.Sub(lastGeo) >= geoEvery {
			lastGeo = now
			s.updateGeo(ctx)
		}
		s.CollectAll(ctx)
		if now.Sub(lastClean) >= time.Hour {
			lastClean = now
			if err := s.Cleanup(ctx); err != nil {
				s.log.Warn("visitor stats: clean up", "err", err)
			}
		}
	}
}

func (s *Service) updateGeo(ctx context.Context) {
	var res agentproto.StatsGeoResult
	if err := s.agent.Call(ctx, agentproto.OpStatsGeo, agentproto.StatsGeoParams{}, &res); err != nil {
		s.log.Warn("visitor stats: country database", "err", err)
	} else if res.Updated {
		s.log.Info("visitor stats: country database updated", "built", res.Built)
	}
}

// merge adds a read to the site's stats and moves its cursor, together.
func (s *Service) merge(ctx context.Context, siteID int64, res agentproto.SiteStatsResult) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		m := &merger{tx: tx, ctx: ctx, site: siteID, keys: map[string]int{}}
		for _, day := range slices.Sorted(maps.Keys(res.Days)) {
			if err := m.day(day, res.Days[day]); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO site_stats_cursor (site_id, inode, pos, collected_at, geo) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (site_id) DO UPDATE SET inode = excluded.inode, pos = excluded.pos, collected_at = excluded.collected_at, geo = excluded.geo`,
			siteID, int64(res.Inode), res.Offset, s.now().Unix(), res.Geo)
		return err
	})
}

type merger struct {
	tx   *sql.Tx
	ctx  context.Context
	site int64
	keys map[string]int // entries per period and kind
}

func validDay(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func validHour(h string) bool { return len(h) == 2 && h >= "00" && h <= "23" }

func (m *merger) day(day string, d *agentproto.StatsDay) error {
	if d == nil || !validDay(day) {
		return nil
	}
	// Visitors new to the day, at the hour first seen, and their countries.
	var visitors int64
	hourVisitors := map[string]int64{}
	countries := map[string]int64{}
	for _, v := range d.Visitors {
		r, err := m.tx.ExecContext(m.ctx, `INSERT OR IGNORE INTO site_stats_seen (site_id, day, hash) VALUES (?, ?, ?)`, m.site, day, v.Hash)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 1 {
			visitors++
			if validHour(v.Hour) {
				hourVisitors[v.Hour]++
			}
			if len(v.Country) == 2 {
				countries[v.Country]++
			}
		}
	}
	var total agentproto.StatsCounts
	for h, c := range d.Hours {
		if c == nil || !validHour(h) {
			continue
		}
		if err := m.counts("site_stats_hourly", "hour", day+"T"+h, *c, hourVisitors[h]); err != nil {
			return err
		}
		total.Add(*c)
	}
	if err := m.counts("site_stats_daily", "day", day, total, visitors); err != nil {
		return err
	}
	top := maps.Clone(d.Top)
	if top == nil {
		top = map[string]map[string]int64{}
	}
	top[agentproto.StatsCountries] = countries
	for kind, entries := range top {
		switch kind {
		case agentproto.StatsPages, agentproto.StatsReferrers, agentproto.StatsNotFound, agentproto.StatsCountries:
		default:
			continue
		}
		for key, n := range entries {
			if n <= 0 {
				continue
			}
			for _, period := range []string{day, day[:7]} {
				if err := m.top(period, kind, key, n); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (m *merger) counts(table, col, at string, c agentproto.StatsCounts, visitors int64) error {
	_, err := m.tx.ExecContext(m.ctx, fmt.Sprintf(`INSERT INTO %s (site_id, %s, visitors, page_views, requests, bytes, bots, s2xx, s3xx, s4xx, s5xx)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (site_id, %s) DO UPDATE SET visitors = visitors + excluded.visitors, page_views = page_views + excluded.page_views,
			requests = requests + excluded.requests, bytes = bytes + excluded.bytes, bots = bots + excluded.bots,
			s2xx = s2xx + excluded.s2xx, s3xx = s3xx + excluded.s3xx, s4xx = s4xx + excluded.s4xx, s5xx = s5xx + excluded.s5xx`, table, col, col),
		m.site, at, visitors, c.PageViews, c.Requests, c.Bytes, c.Bots, c.S2xx, c.S3xx, c.S4xx, c.S5xx)
	return err
}

// top adds n to an entry of a period's top list; a new entry past the cap
// is added to the "" entry instead.
func (m *merger) top(period, kind, key string, n int64) error {
	r, err := m.tx.ExecContext(m.ctx, `UPDATE site_stats_top SET count = count + ? WHERE site_id = ? AND period = ? AND kind = ? AND key = ?`, n, m.site, period, kind, key)
	if err != nil {
		return err
	}
	if done, _ := r.RowsAffected(); done == 1 {
		return nil
	}
	ck := period + "\x00" + kind
	have, ok := m.keys[ck]
	if !ok {
		if err := m.tx.QueryRowContext(m.ctx, `SELECT count(*) FROM site_stats_top WHERE site_id = ? AND period = ? AND kind = ?`, m.site, period, kind).Scan(&have); err != nil {
			return err
		}
	}
	if have >= topCap {
		key = ""
	}
	m.keys[ck] = have + 1
	_, err = m.tx.ExecContext(m.ctx, `INSERT INTO site_stats_top (site_id, period, kind, key, count) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (site_id, period, kind, key) DO UPDATE SET count = count + excluded.count`, m.site, period, kind, key, n)
	return err
}

// Cleanup removes stats past their keeping time.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.now()
	day := func(back int) string { return now.AddDate(0, 0, -back).Format("2006-01-02") }
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -keepMonths, 0).Format("2006-01")
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql string
			arg string
		}{
			{`DELETE FROM site_stats_daily WHERE day < ?`, day(keepDays)},
			{`DELETE FROM site_stats_hourly WHERE hour < ?`, day(keepHours)},
			{`DELETE FROM site_stats_seen WHERE day < ?`, day(1)},
			{`DELETE FROM site_stats_top WHERE length(period) = 10 AND period < ?`, day(keepTopDays)},
			{`DELETE FROM site_stats_top WHERE length(period) = 7 AND period < ?`, month},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.arg); err != nil {
				return err
			}
		}
		return nil
	})
}
