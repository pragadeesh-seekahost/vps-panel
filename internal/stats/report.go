package stats

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Ranges a report covers.
const (
	RangeToday  = "today"
	Range7Days  = "7d"
	Range30Days = "30d"
	Range12Mon  = "12m"
)

// ErrRange is returned for a range that is not one of the above.
var ErrRange = errors.New("the range is today, 7d, 30d or 12m")

// Counts are the totals of a period. Visitors are counted once a day: over
// several days, a visitor who came back on another day counts again.
type Counts struct {
	Visitors  int64 `json:"visitors"`
	PageViews int64 `json:"page_views"`
	Requests  int64 `json:"requests"`
	Bytes     int64 `json:"bytes"`
	Bots      int64 `json:"bots"`
	S2xx      int64 `json:"s2xx"`
	S3xx      int64 `json:"s3xx"`
	S4xx      int64 `json:"s4xx"`
	S5xx      int64 `json:"s5xx"`
}

// Point is one bar of the chart: an hour ("10:00"), a day ("2026-12-03")
// or a month ("2026-12").
type Point struct {
	Label     string `json:"label"`
	Visitors  int64  `json:"visitors"`
	PageViews int64  `json:"page_views"`
	Requests  int64  `json:"requests"`
}

type Entry struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

type Report struct {
	Range  string             `json:"range"`
	From   string             `json:"from"`
	To     string             `json:"to"`
	Totals Counts             `json:"totals"`
	Series []Point            `json:"series"`
	Top    map[string][]Entry `json:"top"`
	// Geo is true when countries were looked up in the last read.
	Geo bool `json:"geo"`
	// CollectedAt is when the log was last read (zero: never).
	CollectedAt time.Time `json:"collected_at,omitzero"`
	// Since is the first day with stats ("" when none yet).
	Since string `json:"since"`
}

const countCols = `COALESCE(SUM(visitors), 0), COALESCE(SUM(page_views), 0), COALESCE(SUM(requests), 0), COALESCE(SUM(bytes), 0),
	COALESCE(SUM(bots), 0), COALESCE(SUM(s2xx), 0), COALESCE(SUM(s3xx), 0), COALESCE(SUM(s4xx), 0), COALESCE(SUM(s5xx), 0)`

func scanCounts(row interface{ Scan(...any) error }, c *Counts) error {
	return row.Scan(&c.Visitors, &c.PageViews, &c.Requests, &c.Bytes, &c.Bots, &c.S2xx, &c.S3xx, &c.S4xx, &c.S5xx)
}

// Report sums up a site's stats over a range ending now.
func (s *Service) Report(ctx context.Context, siteID int64, rng string) (Report, error) {
	now := s.now()
	today := now.Format("2006-01-02")
	r := Report{Range: rng, To: today, Top: map[string][]Entry{}}
	var (
		series []Point
		where  string // the rows of the daily table in range
		args   []any
		top    string // the periods of the top lists in range
		tops   []any
	)
	switch rng {
	case RangeToday:
		r.From = today
		series = make([]Point, now.Hour()+1)
		bars := map[string]*Point{}
		for h := range series {
			series[h].Label = fmt.Sprintf("%02d:00", h)
			bars[fmt.Sprintf("%sT%02d", today, h)] = &series[h]
		}
		rows, err := s.db.QueryContext(ctx, `SELECT hour, visitors, page_views, requests FROM site_stats_hourly WHERE site_id = ? AND hour >= ? AND hour <= ?`,
			siteID, today+"T00", today+"T23")
		if err != nil {
			return r, err
		}
		for rows.Next() {
			var h string
			var p Point
			if err := rows.Scan(&h, &p.Visitors, &p.PageViews, &p.Requests); err != nil {
				rows.Close()
				return r, err
			}
			if b := bars[h]; b != nil {
				b.Visitors, b.PageViews, b.Requests = p.Visitors, p.PageViews, p.Requests
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return r, err
		}
		where, args = `day = ?`, []any{today}
		top, tops = `length(period) = 10 AND period = ?`, []any{today}
	case Range7Days, Range30Days:
		n := 7
		if rng == Range30Days {
			n = 30
		}
		from := now.AddDate(0, 0, -(n - 1))
		r.From = from.Format("2006-01-02")
		for i := range n {
			series = append(series, Point{Label: from.AddDate(0, 0, i).Format("2006-01-02")})
		}
		where, args = `day >= ? AND day <= ?`, []any{r.From, today}
		top, tops = `length(period) = 10 AND period >= ? AND period <= ?`, []any{r.From, today}
		if err := s.fill(ctx, siteID, `day`, where, args, series); err != nil {
			return r, err
		}
	case Range12Mon:
		first := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, now.Location()).AddDate(0, -11, 0)
		r.From = first.Format("2006-01-02")
		for i := range 12 {
			series = append(series, Point{Label: first.AddDate(0, i, 0).Format("2006-01")})
		}
		where, args = `day >= ? AND day <= ?`, []any{r.From, today}
		top, tops = `length(period) = 7 AND period >= ?`, []any{first.Format("2006-01")}
		if err := s.fill(ctx, siteID, `substr(day, 1, 7)`, where, args, series); err != nil {
			return r, err
		}
	default:
		return r, ErrRange
	}
	r.Series = series

	if err := scanCounts(s.db.QueryRowContext(ctx, `SELECT `+countCols+` FROM site_stats_daily WHERE site_id = ? AND `+where,
		append([]any{siteID}, args...)...), &r.Totals); err != nil {
		return r, err
	}
	for _, kind := range []string{agentproto.StatsPages, agentproto.StatsReferrers, agentproto.StatsCountries, agentproto.StatsNotFound} {
		list, err := s.topList(ctx, siteID, kind, top, tops)
		if err != nil {
			return r, err
		}
		r.Top[kind] = list
	}

	var at sql.NullInt64
	var geo sql.NullBool
	err := s.db.QueryRowContext(ctx, `SELECT collected_at, geo FROM site_stats_cursor WHERE site_id = ?`, siteID).Scan(&at, &geo)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	if at.Valid && at.Int64 > 0 {
		r.CollectedAt = time.Unix(at.Int64, 0).UTC()
	}
	r.Geo = geo.Bool
	var since sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(day) FROM site_stats_daily WHERE site_id = ?`, siteID).Scan(&since); err != nil {
		return r, err
	}
	r.Since = since.String
	return r, nil
}

// fill puts the daily table's sums, grouped by label, into the series.
func (s *Service) fill(ctx context.Context, siteID int64, label, where string, args []any, series []Point) error {
	at := map[string]*Point{}
	for i := range series {
		at[series[i].Label] = &series[i]
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+label+`, SUM(visitors), SUM(page_views), SUM(requests) FROM site_stats_daily
		WHERE site_id = ? AND `+where+` GROUP BY 1`, append([]any{siteID}, args...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l string
		var p Point
		if err := rows.Scan(&l, &p.Visitors, &p.PageViews, &p.Requests); err != nil {
			return err
		}
		if b := at[l]; b != nil {
			b.Visitors, b.PageViews, b.Requests = p.Visitors, p.PageViews, p.Requests
		}
	}
	return rows.Err()
}

func (s *Service) topList(ctx context.Context, siteID int64, kind, where string, args []any) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, SUM(count) AS n FROM site_stats_top WHERE site_id = ? AND kind = ? AND key != '' AND `+where+`
		GROUP BY key ORDER BY n DESC, key LIMIT ?`, append(append([]any{siteID, kind}, args...), TopShown)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Key, &e.Count); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
