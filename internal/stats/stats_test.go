package stats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agent"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type wireAgent struct {
	w     *agent.WebStack
	calls int
}

func (a *wireAgent) Call(ctx context.Context, op string, params, result any) error {
	a.calls++
	b, _ := json.Marshal(params)
	switch op {
	case agentproto.OpSiteStats:
		var p agentproto.SiteStatsParams
		if err := json.Unmarshal(b, &p); err != nil {
			return err
		}
		res, err := a.w.SiteStats(ctx, p)
		if err != nil {
			return err
		}
		out, _ := json.Marshal(res)
		return json.Unmarshal(out, result)
	}
	return errors.New("unexpected op " + op)
}

type fixture struct {
	svc   *Service
	db    *store.DB
	ag    *wireAgent
	log   string
	site  sites.Site
	clock time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r, err := db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES ('example.com', 'examplecom', 's_examplecom', 'static', 'active', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	root := t.TempDir()
	f := &fixture{db: db, ag: &wireAgent{w: &agent.WebStack{Root: root}},
		log: filepath.Join(root, "var/log/nginx/skp-examplecom.access.log"), site: sites.Site{ID: id, Slug: "examplecom", Domain: "example.com", Aliases: []string{"*.bad alias", "shop.example.com"}},
		clock: time.Date(2026, 12, 3, 15, 30, 0, 0, time.Local)}
	if err := os.MkdirAll(filepath.Dir(f.log), 0o755); err != nil {
		t.Fatal(err)
	}
	f.svc = New(Config{DB: db, Agent: f.ag, Now: func() time.Time { return f.clock },
		Sites: func(context.Context) ([]sites.Site, error) { return []sites.Site{f.site}, nil }})
	return f
}

const browser = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/140.0 Safari/537.36"

func (f *fixture) write(t *testing.T, lines ...string) {
	t.Helper()
	fh, err := os.OpenFile(f.log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	for _, l := range lines {
		fmt.Fprintln(fh, l)
	}
}

func hit(at, ip, uri string, status int, ref, ua string) string {
	return fmt.Sprintf(`{"t":"%s+00:00","ip":"%s","host":"example.com","m":"GET","u":"%s","s":%d,"b":100,"rt":0.001,"ref":"%s","ua":"%s"}`, at, ip, uri, status, ref, ua)
}

func TestCollectAndReport(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	rep, err := f.svc.Report(ctx, f.site.ID, RangeToday)
	if err != nil || rep.Totals != (Counts{}) || rep.Since != "" || !rep.CollectedAt.IsZero() || len(rep.Series) != 16 {
		t.Fatalf("empty: %+v %v", rep, err)
	}

	f.write(t,
		hit("2026-12-02T22:00:00", "81.1.1.1", "/", 200, "-", browser),
		hit("2026-12-03T01:00:00", "81.3.3.3", "/", 200, "-", browser),
		hit("2026-12-03T10:00:00", "81.1.1.1", "/", 200, "https://news.example.net/a", browser),
		hit("2026-12-03T10:05:00", "81.1.1.1", "/about", 200, "https://shop.example.com/", browser),
		hit("2026-12-03T10:06:00", "81.1.1.1", "/logo.png", 200, "-", browser),
		hit("2026-12-03T11:00:00", "81.2.2.2", "/about", 200, "-", browser),
		hit("2026-12-03T11:00:01", "81.2.2.2", "/nope", 404, "-", browser),
		hit("2026-12-03T11:00:02", "66.1.1.1", "/", 200, "-", "Googlebot/2.1"),
	)
	f.svc.CollectAll(ctx)
	f.write(t, hit("2026-12-03T12:00:00", "81.1.1.1", "/contact", 200, "-", browser))
	if err := f.svc.Collect(ctx, f.site); err != nil {
		t.Fatal(err)
	}

	rep, err = f.svc.Report(ctx, f.site.ID, RangeToday)
	if err != nil {
		t.Fatal(err)
	}
	want := Counts{Visitors: 3, PageViews: 5, Requests: 8, Bytes: 800, Bots: 1, S2xx: 7, S4xx: 1}
	if rep.Totals != want {
		t.Errorf("today: %+v, want %+v", rep.Totals, want)
	}
	if rep.From != "2026-12-03" || rep.Since != "2026-12-02" || rep.CollectedAt.IsZero() {
		t.Errorf("report: from %s since %s collected %v", rep.From, rep.Since, rep.CollectedAt)
	}
	if p := rep.Series[10]; p.Label != "10:00" || p.Visitors != 1 || p.PageViews != 2 || p.Requests != 3 {
		t.Errorf("10:00: %+v", p)
	}
	hours := 0
	for _, p := range rep.Series {
		hours += int(p.Visitors)
	}
	if hours != int(rep.Totals.Visitors) {
		t.Errorf("hourly visitors add up to %d, the day's to %d: %+v", hours, rep.Totals.Visitors, rep.Series)
	}
	if p := rep.Series[12]; p.Visitors != 0 || p.PageViews != 1 {
		t.Errorf("12:00 (a visitor already counted): %+v", p)
	}
	if got := fmt.Sprint(rep.Top[agentproto.StatsPages]); got != "[{/ 2} {/about 2} {/contact 1}]" {
		t.Errorf("pages: %s", got)
	}
	if got := fmt.Sprint(rep.Top[agentproto.StatsReferrers]); got != "[{news.example.net 1}]" {
		t.Errorf("referrers (an alias is not one): %s", got)
	}
	if got := fmt.Sprint(rep.Top[agentproto.StatsNotFound]); got != "[{/nope 1}]" {
		t.Errorf("not found: %s", got)
	}
	if rep.Top[agentproto.StatsCountries] == nil || len(rep.Top[agentproto.StatsCountries]) != 0 || rep.Geo {
		t.Errorf("countries without a database: %v %v", rep.Top[agentproto.StatsCountries], rep.Geo)
	}

	rep, err = f.svc.Report(ctx, f.site.ID, Range7Days)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Series) != 7 || rep.Series[6].Label != "2026-12-03" || rep.Series[5].PageViews != 1 || rep.Totals.Visitors != 4 || rep.Totals.PageViews != 6 {
		t.Errorf("7 days: %+v", rep)
	}
	rep, err = f.svc.Report(ctx, f.site.ID, Range12Mon)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Series) != 12 || rep.Series[0].Label != "2026-01" || rep.Series[11].Label != "2026-12" || rep.Series[11].Visitors != 4 || rep.From != "2026-01-01" {
		t.Errorf("12 months: %+v", rep.Series)
	}
	if got := fmt.Sprint(rep.Top[agentproto.StatsPages]); got != "[{/ 3} {/about 2} {/contact 1}]" {
		t.Errorf("pages of the month: %s", got)
	}
	if _, err := f.svc.Report(ctx, f.site.ID, "1y"); !errors.Is(err, ErrRange) {
		t.Errorf("unknown range: %v", err)
	}
}

func TestTopCap(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var lines []string
	for i := range topCap + 5 {
		lines = append(lines, hit("2026-12-03T09:00:00", "81.1.1.1", fmt.Sprintf("/missing-%d", i), 404, "-", browser))
	}
	f.write(t, lines...)
	if err := f.svc.Collect(ctx, f.site); err != nil {
		t.Fatal(err)
	}
	var n, other int64
	if err := f.db.QueryRowContext(ctx, `SELECT count(*), COALESCE(SUM(CASE WHEN key = '' THEN count END), 0) FROM site_stats_top WHERE period = '2026-12-03' AND kind = 'not_found'`).Scan(&n, &other); err != nil {
		t.Fatal(err)
	}
	if n != topCap+1 || other != 5 {
		t.Errorf("entries %d (want %d with the rest), rest %d", n, topCap+1, other)
	}
}

func TestCleanupAndDelete(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO site_stats_daily (site_id, day, requests) VALUES (?, '2025-10-01', 1), (?, '2026-12-01', 1)`,
		`INSERT INTO site_stats_hourly (site_id, hour, requests) VALUES (?, '2026-11-20T10', 1), (?, '2026-12-01T10', 1)`,
		`INSERT INTO site_stats_seen (site_id, day, hash) VALUES (?, '2026-12-01', 'a'), (?, '2026-12-02', 'b')`,
		`INSERT INTO site_stats_top (site_id, period, kind, key, count) VALUES (?, '2026-10-01', 'pages', '/', 1), (?, '2026-11-20', 'pages', '/', 1)`,
		`INSERT INTO site_stats_top (site_id, period, kind, key, count) VALUES (?, '2025-10', 'pages', '/', 1), (?, '2025-12', 'pages', '/', 1)`,
	} {
		if _, err := f.db.ExecContext(ctx, q, f.site.ID, f.site.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]string{
		"site_stats_daily": "2026-12-01", "site_stats_hourly": "2026-12-01T10", "site_stats_seen": "2026-12-02",
	} {
		col := map[string]string{"site_stats_daily": "day", "site_stats_hourly": "hour", "site_stats_seen": "day"}[table]
		var got string
		if err := f.db.QueryRowContext(ctx, `SELECT group_concat(`+col+`) FROM `+table).Scan(&got); err != nil || got != want {
			t.Errorf("%s kept %q (%v), want %q", table, got, err, want)
		}
	}
	var got string
	if err := f.db.QueryRowContext(ctx, `SELECT group_concat(period, ' ') FROM (SELECT period FROM site_stats_top ORDER BY period)`).Scan(&got); err != nil || got != "2025-12 2026-11-20" {
		t.Errorf("top lists kept %q (%v)", got, err)
	}

	f.write(t, hit("2026-12-03T09:00:00", "81.1.1.1", "/", 200, "-", browser))
	if err := f.svc.Collect(ctx, f.site); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, f.site.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"site_stats_cursor", "site_stats_daily", "site_stats_hourly", "site_stats_seen", "site_stats_top"} {
		var n int
		if err := f.db.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows after the site was removed (%v)", table, n, err)
		}
	}
}

func TestWeekAgoAndVisitorsToday(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	// The clock is 15:30 on 2026-12-03; a week earlier is 2026-11-26.
	for _, h := range []struct {
		hour string
		n    int
	}{
		{"2026-12-03T09", 4}, {"2026-12-03T15", 2},
		{"2026-11-26T09", 3}, {"2026-11-26T15", 6}, {"2026-11-26T16", 50},
		{"2026-11-25T09", 99},
	} {
		if _, err := f.db.ExecContext(ctx, `INSERT INTO site_stats_hourly (site_id, hour, visitors, page_views, requests, bytes, bots, s2xx, s3xx, s4xx, s5xx)
			VALUES (?, ?, ?, 0, 0, 0, 0, 0, 0, 0, 0)`, f.site.ID, h.hour, h.n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO site_stats_daily (site_id, day, visitors, page_views, requests, bytes, bots, s2xx, s3xx, s4xx, s5xx)
		VALUES (?, '2026-12-03', 5, 0, 0, 0, 0, 0, 0, 0, 0), (?, '2026-12-02', 7, 0, 0, 0, 0, 0, 0, 0, 0)`, f.site.ID, f.site.ID); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.Report(ctx, f.site.ID, RangeToday)
	if err != nil {
		t.Fatal(err)
	}
	// Today 4 + 2; a week ago 3 + half of the 15:00 hour's 6; the 16:00 hour is still to come.
	if r.WeekAgo == nil || r.WeekAgo.Now != 6 || r.WeekAgo.Then != 6 {
		t.Fatalf("week ago = %+v", r.WeekAgo)
	}
	if r, _ := f.svc.Report(ctx, f.site.ID, Range7Days); r.WeekAgo != nil {
		t.Error("only today compares with a week ago")
	}
	v, err := f.svc.VisitorsToday(ctx)
	if err != nil || len(v) != 1 || v[f.site.ID] != 5 {
		t.Fatalf("visitors today = %v, %v", v, err)
	}
}
