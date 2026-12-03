package usage

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type fakeAgent struct {
	mu           sync.Mutex
	files        int64
	filesErr     error
	pgErr        error
	mariaStopped bool
	asked        []string
}

func (a *fakeAgent) Call(_ context.Context, op string, params, result any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, _ := json.Marshal(params)
	a.asked = append(a.asked, op+" "+string(b))
	var out any
	switch op {
	case agentproto.OpSiteUsage:
		if a.filesErr != nil {
			return a.filesErr
		}
		out = agentproto.FSUsage{Bytes: a.files, Files: 12, Folders: []agentproto.FSUsageItem{{Path: "public/wp-content/uploads", Bytes: a.files - 1000}}}
	case agentproto.OpDBList:
		var p agentproto.DBSiteParams
		json.Unmarshal(b, &p)
		if p.Engine == agentproto.EnginePostgres {
			if a.pgErr != nil {
				return a.pgErr
			}
			out = agentproto.DBListResult{Installed: true, Running: !a.mariaStopped || p.Engine == agentproto.EnginePostgres, DBs: []agentproto.DBInfo{{Name: "examplecom_pg", Bytes: 8 << 20}}}
		} else {
			out = agentproto.DBListResult{Installed: true, Running: !a.mariaStopped || p.Engine == agentproto.EnginePostgres, DBs: []agentproto.DBInfo{{Name: "examplecom_wp", Bytes: 50 << 20}}}
		}
	default:
		return errors.New("unexpected op " + op)
	}
	raw, _ := json.Marshal(out)
	return json.Unmarshal(raw, result)
}

type alerts struct{ sent []string }

func (a *alerts) Announce(rule, subject, severity, text string) {
	a.sent = append(a.sent, rule+"|"+subject+"|"+severity+"|"+text)
}

type fixture struct {
	svc    *Service
	db     *store.DB
	agent  *fakeAgent
	alerts *alerts
	site   Site
	clock  time.Time
	runner *jobs.Runner
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r, err := db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, state, created_at) VALUES ('example.com', 'examplecom', 's_examplecom', 'php', 'active', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	f := &fixture{db: db, agent: &fakeAgent{files: 1 << 30}, alerts: &alerts{}, site: Site{ID: id, Slug: "examplecom", Domain: "example.com"},
		clock: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), runner: jobs.NewRunner(db, slog.New(slog.DiscardHandler))}
	f.svc = New(Config{DB: db, Agent: f.agent, Jobs: f.runner, Alerts: f.alerts, Now: func() time.Time { return f.clock },
		Sites: func(context.Context) ([]Site, error) { return []Site{f.site}, nil },
		Backups: func(context.Context) (map[string][]BackupSize, error) {
			return map[string][]BackupSize{
				"examplecom": {{DestinationID: 1, Name: "This server", Kind: "local", Bytes: 300 << 20, Snapshots: 4}, {DestinationID: 2, Name: "S3", Kind: "s3", Bytes: 280 << 20, Snapshots: 4}},
				"othersite":  {{DestinationID: 1, Name: "This server", Kind: "local", Bytes: 1}},
			}, errors.New("SFTP box: unreachable")
		}})
	return f
}

func TestMeasure(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if r, err := f.svc.Report(ctx, f.site.ID); err != nil || r.Detail != nil || r.Summary != nil || len(r.History) != 0 {
		t.Fatalf("before any measure: %+v %v", r, err)
	}

	f.svc.MeasureAll(ctx)
	r, err := f.svc.Report(ctx, f.site.ID)
	if err != nil || r.Detail == nil {
		t.Fatalf("report: %+v %v", r, err)
	}
	want := Summary{Files: 1 << 30, Databases: 58 << 20, BackupsHere: 300 << 20, BackupsElsewhere: 280 << 20, Total: 1<<30 + 58<<20 + 300<<20, MeasuredAt: f.clock}
	if *r.Summary != want {
		t.Errorf("summary: %+v, want %+v", *r.Summary, want)
	}
	if len(r.Detail.Databases) != 2 || r.Detail.Databases[1].Engine != "postgres" || len(r.Detail.Folders) != 1 || r.Detail.FileCount != 12 {
		t.Errorf("detail: %+v", r.Detail)
	}
	if len(r.History) != 1 || r.History[0].Day != "2026-12-03" || r.History[0].Files != 1<<30 {
		t.Errorf("history: %+v", r.History)
	}
	latest, err := f.svc.Latest(ctx)
	if err != nil || latest[f.site.ID] != want {
		t.Errorf("latest: %+v %v", latest, err)
	}

	// Measured again the same day: still one day of history, the latest
	// numbers. Without backup sizes, the last ones stay.
	f.agent.files = 2 << 30
	f.clock = f.clock.Add(time.Hour)
	if _, err := f.svc.Measure(ctx, f.site, nil); err != nil {
		t.Fatal(err)
	}
	r, _ = f.svc.Report(ctx, f.site.ID)
	if len(r.History) != 1 || r.History[0].Files != 2<<30 || r.Summary.BackupsHere != 300<<20 || len(f.alerts.sent) != 0 {
		t.Errorf("same day: %+v %+v %v", r.History, r.Summary, f.alerts.sent)
	}

	// The next day, much larger: one alert, not two.
	f.clock = f.clock.AddDate(0, 0, 1)
	f.agent.files = 4 << 30
	f.svc.MeasureAll(ctx)
	f.svc.MeasureAll(ctx)
	if len(f.alerts.sent) != 1 || !strings.Contains(f.alerts.sent[0], "Website growing fast|example.com|warning|example.com grew by 2.0 GB") ||
		!strings.Contains(f.alerts.sent[0], "public/wp-content/uploads") {
		t.Errorf("alerts: %v", f.alerts.sent)
	}
	r, _ = f.svc.Report(ctx, f.site.ID)
	if len(r.History) != 2 {
		t.Errorf("history over two days: %+v", r.History)
	}

	// Slow growth: no alert.
	f.clock = f.clock.AddDate(0, 0, 1)
	f.agent.files = 4<<30 + 500<<20
	f.svc.MeasureAll(ctx)
	if len(f.alerts.sent) != 1 {
		t.Errorf("an alert for slow growth: %v", f.alerts.sent)
	}

	// A part that cannot be measured is reported; the rest is kept.
	f.agent.pgErr = errors.New("connection refused")
	d, err := f.svc.Measure(ctx, f.site, nil)
	if err != nil || len(d.Problems) != 1 || !strings.Contains(d.Problems[0], "PostgreSQL") || len(d.Databases) != 2 || d.Summary().Databases != 58<<20 {
		t.Errorf("PostgreSQL down: the last known size is not kept: %+v %v", d, err)
	}
	// A stopped MariaDB lists nothing: that is not the databases gone.
	f.agent.pgErr, f.agent.mariaStopped = nil, true
	d, err = f.svc.Measure(ctx, f.site, nil)
	if err != nil || len(d.Problems) != 1 || !strings.Contains(d.Problems[0], "MariaDB") || d.Summary().Databases != 58<<20 {
		t.Errorf("MariaDB stopped: %+v %v", d, err)
	}
	f.agent.mariaStopped = false
	// The files cannot be measured: nothing is saved over the last measure.
	f.agent.filesErr = errors.New("worker failed")
	if _, err := f.svc.Measure(ctx, f.site, nil); err == nil {
		t.Error("a failed measure was accepted")
	}
	r, _ = f.svc.Report(ctx, f.site.ID)
	if r.Summary.Files != 4<<30+500<<20 {
		t.Errorf("after a failed measure: %+v", r.Summary)
	}

	// Old history goes; the site's rows go with it.
	if _, err := f.db.ExecContext(ctx, `INSERT INTO site_usage (site_id, day, files, databases, backups_here, backups_elsewhere) VALUES (?, '2025-01-01', 1, 1, 1, 1)`, f.site.ID); err != nil {
		t.Fatal(err)
	}
	f.agent.filesErr, f.agent.pgErr = nil, nil
	f.svc.MeasureAll(ctx)
	var n int
	f.db.QueryRowContext(ctx, `SELECT count(*) FROM site_usage WHERE day = '2025-01-01'`).Scan(&n)
	if n != 0 {
		t.Error("history older than 13 months kept")
	}
	if _, err := f.db.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, f.site.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"site_usage", "site_usage_detail"} {
		f.db.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n)
		if n != 0 {
			t.Errorf("%s: %d rows after the site was removed", table, n)
		}
	}
}

// A database server that is installed but stopped, on which the site never
// had databases, is not a problem (Ubuntu images ship PostgreSQL stopped).
func TestStoppedServerWithoutDatabases(t *testing.T) {
	f := newFixture(t)
	f.agent.mariaStopped = true
	d, err := f.svc.Measure(context.Background(), f.site, nil)
	if err != nil || len(d.Problems) != 0 || len(d.Databases) != 1 || d.Databases[0].Engine != "postgres" {
		t.Errorf("first measure with MariaDB stopped: %+v %v", d, err)
	}
}

func TestStartMeasure(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	j, err := f.svc.StartMeasure(ctx, f.site, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.runner.Wait()
	j, err = f.runner.Get(ctx, j.ID)
	if err != nil || j.State != jobs.StateSucceeded || !strings.Contains(j.Log, "Files: 1.0 GB in 12 files. Databases: 58.0 MB. Backups on this server: 300.0 MB; elsewhere: 280.0 MB.") {
		t.Fatalf("job: %+v %v", j, err)
	}
	if r, _ := f.svc.Report(ctx, f.site.ID); r.Summary == nil {
		t.Error("the job did not save the measure")
	}
}

func TestHuman(t *testing.T) {
	for n, want := range map[int64]string{0: "0 KB", 1500: "2 KB", 5 << 20: "5.0 MB", 3 << 30: "3.0 GB"} {
		if got := Human(n); got != want {
			t.Errorf("Human(%d) = %s, want %s", n, got, want)
		}
	}
}
