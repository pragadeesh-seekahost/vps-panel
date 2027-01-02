package backup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type fakeAgent struct {
	mu       sync.Mutex
	calls    []string
	repos    []agentproto.BackupRepo
	connects []bool
	failSlug map[string]bool
	failAll  bool
}

func (f *fakeAgent) Call(_ context.Context, op string, params, result any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.Marshal(params)
	f.calls = append(f.calls, op+" "+string(b))
	set := func(v any) {
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, result)
	}
	switch op {
	case agentproto.OpBackupInit:
		p := params.(agentproto.BackupInitParams)
		f.repos = append(f.repos, p.Repo)
		f.connects = append(f.connects, p.Connect)
	case agentproto.OpBackupRun:
		p := params.(agentproto.BackupRunParams)
		if f.failAll || f.failSlug[p.Slug] {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the backup: disk full"}
		}
		set(agentproto.BackupRunResult{SnapshotID: "0123456789abcdef", Files: 10, Bytes: 2048, Added: 1024})
	case agentproto.OpBackupForget:
		set(agentproto.BackupForgetResult{Removed: 1})
	case agentproto.OpBackupStats:
		set(agentproto.BackupStatsResult{Bytes: 4096, Snapshots: 3})
	case agentproto.OpDBList:
		p := params.(agentproto.DBSiteParams)
		if p.Engine == agentproto.EnginePostgres {
			set(agentproto.DBListResult{Installed: true, Running: true, DBs: []agentproto.DBInfo{{Name: p.Slug + "_app"}}})
			break
		}
		set(agentproto.DBListResult{Installed: true, Running: true, DBs: []agentproto.DBInfo{{Name: p.Slug + "_wp"}}})
	case agentproto.OpBackupSnapshots:
		if strings.Contains(string(b), "unreachable") {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: "connection refused"}
		}
		set(agentproto.BackupSnapshotsResult{Snapshots: []agentproto.BackupSnapshot{
			{ID: "aaaaaaaa11111111", Tags: []string{"skpanel", "site:shopexample"}, Added: 5000, Stored: 3000},
			{ID: "bbbbbbbb22222222", Tags: []string{"skpanel", "system"}},
			{ID: "cccccccc33333333", Tags: []string{"skpanel", "site:goneexample", "pre-restore"}, Added: 700},
			{ID: "dddddddd44444444", Tags: []string{"made-by-hand"}},
		}})
	case agentproto.OpBackupRestore:
		set(agentproto.BackupRestoreResult{Files: 1, DBs: []string{}})
	}
	return nil
}

func (f *fakeAgent) count(op string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, op+" ") {
			n++
		}
	}
	return n
}

func newTest(t *testing.T) (*Service, *fakeAgent, *jobs.Runner, []sites.Site) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	box, err := secretbox.LoadOrCreate(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := jobs.NewRunner(db, log)
	ag := &fakeAgent{failSlug: map[string]bool{}}
	for _, s := range []string{"shop.example", "blog.example"} {
		slug := strings.ReplaceAll(s, ".", "")
		if _, err := db.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, php_version, state, created_at) VALUES (?, ?, ?, 'php', '8.3', 'active', 1)`, s, slug, "s_"+slug); err != nil {
			t.Fatal(err)
		}
	}
	ss := sites.New(sites.Config{DB: db, Agent: ag, Jobs: r, Log: log})
	list, err := ss.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return New(Config{DB: db, Box: box, Agent: ag, Jobs: r, Sites: ss, Log: log, DataDir: dir}), ag, r, list
}

func TestSchedule(t *testing.T) {
	loc := time.UTC
	mon := time.Date(2026, 11, 2, 10, 30, 0, 0, loc)
	daily := Plan{Enabled: true, Frequency: "daily", Hour: 3}
	if !due(daily, "", mon) || due(daily, "2026-11-02", mon) {
		t.Fatal("daily due")
	}
	if due(daily, "", time.Date(2026, 11, 2, 2, 59, 0, 0, loc)) {
		t.Fatal("due before its hour")
	}
	if got := nextRun(daily, "2026-11-02", mon); !got.Equal(time.Date(2026, 11, 3, 3, 0, 0, 0, loc)) {
		t.Fatalf("next daily: %v", got)
	}
	if got := nextRun(daily, "", mon); !got.Equal(mon) {
		t.Fatalf("overdue run should be now: %v", got)
	}
	weekly := Plan{Enabled: true, Frequency: "weekly", Weekday: 0, Hour: 4}
	if due(weekly, "", mon) {
		t.Fatal("weekly due on a Monday")
	}
	if got := nextRun(weekly, "", mon); !got.Equal(time.Date(2026, 11, 8, 4, 0, 0, 0, loc)) {
		t.Fatalf("next weekly: %v", got)
	}
	weekly.Enabled = false
	if due(weekly, "", time.Date(2026, 11, 8, 5, 0, 0, 0, loc)) {
		t.Fatal("disabled plan due")
	}
}

// A year of ticks in zones with clock changes: every plan runs once on each of its days, never before
// its hour, and the next run shown on the screen is when it really starts.
func TestScheduleThroughAYear(t *testing.T) {
	const tick = 15 * time.Minute
	var plans []Plan
	for hour := range 24 {
		plans = append(plans, Plan{Enabled: true, Frequency: "daily", Hour: hour})
		for day := range 7 {
			plans = append(plans, Plan{Enabled: true, Frequency: "weekly", Weekday: day, Hour: hour})
		}
	}
	for _, zone := range []string{"UTC", "Europe/London", "America/New_York", "Asia/Kolkata", "Australia/Lord_Howe", "America/Santiago", "Asia/Beirut"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		start, end := time.Date(2026, 1, 1, 0, 0, 0, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc)
		for _, p := range plans {
			lastDay, runs := "", map[string]bool{}
			promised := nextRun(p, lastDay, start)
			for now := start; now.Before(end); now = now.Add(tick) {
				if !due(p, lastDay, now) {
					continue
				}
				day := now.Format(time.DateOnly)
				if runs[day] || now.Before(scheduledAt(p, now)) {
					t.Fatalf("%s %+v ran twice or early at %v", zone, p, now)
				}
				if now.Before(promised) || now.Sub(promised) >= tick {
					t.Fatalf("%s %+v: promised %v, ran %v", zone, p, promised, now)
				}
				runs[day], lastDay = true, day
				promised = nextRun(p, lastDay, now)
			}
			for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
				if want := p.Frequency == "daily" || int(d.Weekday()) == p.Weekday; want != runs[d.Format(time.DateOnly)] {
					t.Fatalf("%s %+v: ran on %s = %v", zone, p, d.Format(time.DateOnly), !want)
				}
			}
		}
	}
}

func TestDestinationsAndPlans(t *testing.T) {
	ctx := context.Background()
	svc, ag, _, list := newTest(t)
	if _, err := svc.CreateDestination(ctx, DestinationInput{Name: "", Kind: "local", Path: "/var/backups/skpanel"}); err == nil {
		t.Fatal("nameless destination accepted")
	}
	created, err := svc.CreateDestination(ctx, DestinationInput{Name: "This server", Kind: "local", Path: "/var/backups/skpanel"})
	if err != nil || len(created.Password) != 32 || !created.Created || created.Destination.Summary != "/var/backups/skpanel (this server)" {
		t.Fatalf("create: %+v %v", created, err)
	}
	if _, err := svc.CreateDestination(ctx, DestinationInput{Name: "This server", Kind: "local", Path: "/var/backups/other"}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	s3, err := svc.CreateDestination(ctx, DestinationInput{Name: "Offsite", Kind: "s3", Endpoint: "https://s3.eu-central-1.amazonaws.com/", Bucket: "bk1", AccessKey: "AK", SecretKey: "secretsecret", Password: "an existing password 123"})
	if err != nil || s3.Password != "an existing password 123" || s3.Created || s3.Destination.Summary != "s3.eu-central-1.amazonaws.com/bk1" {
		t.Fatalf("s3: %+v %v", s3, err)
	}
	if !reflect.DeepEqual(ag.connects, []bool{false, true}) {
		t.Fatalf("a new destination must start new backups and one with a password connect the old ones: %v", ag.connects)
	}
	if ag.repos[1].Endpoint != "s3.eu-central-1.amazonaws.com" {
		t.Fatalf("endpoint not cleaned: %q", ag.repos[1].Endpoint)
	}
	var enc []byte
	_ = svc.db.QueryRowContext(ctx, `SELECT config_enc FROM backup_destinations WHERE id = ?`, s3.Destination.ID).Scan(&enc)
	if strings.Contains(string(enc), "secretsecret") || len(enc) == 0 {
		t.Fatal("destination secrets stored in the clear")
	}
	if pw, err := svc.Password(ctx, created.Destination.ID); err != nil || pw != created.Password {
		t.Fatalf("password: %q %v", pw, err)
	}

	bad := Plan{Name: "Nightly", DestinationID: created.Destination.ID, AllSites: true, Frequency: "daily", Hour: 3}
	if _, err := svc.CreatePlan(ctx, bad); err == nil {
		t.Fatal("plan keeping nothing accepted")
	}
	bad.KeepDaily, bad.Hour = 7, 24
	if _, err := svc.CreatePlan(ctx, bad); err == nil {
		t.Fatal("hour 24 accepted")
	}
	p, err := svc.CreatePlan(ctx, Plan{Name: "Nightly", DestinationID: created.Destination.ID, AllSites: true, IncludeSystem: true, Frequency: "daily", Hour: 3, KeepDaily: 7, KeepWeekly: 4, Enabled: true})
	if err != nil || p.Destination != "This server" || p.NextRun.IsZero() {
		t.Fatalf("plan: %+v %v", p, err)
	}
	if _, err := svc.CreatePlan(ctx, Plan{Name: "Some", DestinationID: created.Destination.ID, SiteIDs: []int64{999}, Frequency: "daily", KeepDaily: 1}); err == nil {
		t.Fatal("plan with a missing site accepted")
	}
	sel, err := svc.CreatePlan(ctx, Plan{Name: "Shop weekly", DestinationID: s3.Destination.ID, SiteIDs: []int64{list[1].ID, list[1].ID}, Frequency: "weekly", Weekday: 6, Hour: 1, KeepWeekly: 8})
	if err != nil || len(sel.SiteIDs) != 1 || sel.Enabled || !sel.NextRun.IsZero() {
		t.Fatalf("selected plan: %+v %v", sel, err)
	}
	if err := svc.DeleteDestination(ctx, created.Destination.ID); err == nil {
		t.Fatal("deleted a destination a plan uses")
	}
	if err := svc.DeletePlan(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteDestination(ctx, created.Destination.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRunsAndRetention(t *testing.T) {
	ctx := context.Background()
	svc, ag, r, _ := newTest(t)
	d, _ := svc.CreateDestination(ctx, DestinationInput{Name: "Local", Kind: "local", Path: "/var/backups/skpanel"})
	p, _ := svc.CreatePlan(ctx, Plan{Name: "Nightly", DestinationID: d.Destination.ID, AllSites: true, IncludeSystem: true, Frequency: "daily", Hour: 3, KeepDaily: 7, Enabled: true})

	j, err := svc.StartPlan(ctx, 1, p.ID, "manual")
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if got, _ := r.Get(ctx, j.ID); got.State != jobs.StateSucceeded || len(got.Steps) != 4 {
		t.Fatalf("job: %+v", got)
	}
	runs, _ := svc.Runs(ctx, 10)
	if len(runs) != 1 || runs[0].State != "done" || runs[0].Snapshots != 3 || runs[0].Added != 3072 || runs[0].PlanID != p.ID {
		t.Fatalf("run: %+v", runs)
	}
	if ag.count(agentproto.OpBackupForget) != 3 {
		t.Fatalf("retention calls: %d", ag.count(agentproto.OpBackupForget))
	}
	found := false
	for _, c := range ag.calls {
		if strings.HasPrefix(c, agentproto.OpBackupRun) && strings.Contains(c, `"dbs":["shopexample_wp","pg:shopexample_app"]`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("database not included: %v", ag.calls)
	}
	var pruned int64
	_ = svc.db.QueryRowContext(ctx, `SELECT last_prune_at FROM backup_destinations WHERE id = ?`, d.Destination.ID).Scan(&pruned)
	if pruned == 0 {
		t.Fatal("first run did not prune")
	}
	if dest, _ := svc.Destination(ctx, d.Destination.ID); dest.StoredBytes != 4096 || dest.StoredAt.IsZero() || ag.count(agentproto.OpBackupStats) != 1 {
		t.Fatalf("stored size after the run: %+v, %d measurements", dest, ag.count(agentproto.OpBackupStats))
	}

	ag.failSlug["blogexample"] = true
	j, _ = svc.StartPlan(ctx, 1, p.ID, "manual")
	r.Wait()
	got, _ := r.Get(ctx, j.ID)
	runs, _ = svc.Runs(ctx, 10)
	if got.State != jobs.StateFailed || runs[0].State != "partial" || runs[0].Snapshots != 2 || runs[0].Failures != 1 || !strings.Contains(runs[0].Error, "blog.example") {
		t.Fatalf("partial: %+v %+v", got, runs[0])
	}
	ag.failAll = true
	_, _ = svc.StartPlan(ctx, 1, p.ID, "manual")
	r.Wait()
	runs, _ = svc.Runs(ctx, 10)
	if runs[0].State != "failed" || runs[0].Snapshots != 0 {
		t.Fatalf("failed: %+v", runs[0])
	}
	plans, _ := svc.Plans(ctx)
	if plans[0].LastRun == nil || plans[0].LastRun.State != "failed" {
		t.Fatalf("last run on plan: %+v", plans[0].LastRun)
	}
}

func TestSnapshotsAndRestore(t *testing.T) {
	ctx := context.Background()
	svc, ag, r, list := newTest(t)
	d, _ := svc.CreateDestination(ctx, DestinationInput{Name: "Local", Kind: "local", Path: "/var/backups/skpanel"})
	snaps, err := svc.Snapshots(ctx, d.Destination.ID, nil)
	if err != nil || len(snaps) != 3 {
		t.Fatalf("snapshots: %+v %v", snaps, err)
	}
	if snaps[0].Site != "shop.example" || snaps[0].SiteID == 0 || !snaps[1].System || !snaps[2].Deleted || !snaps[2].Safety {
		t.Fatalf("labels: %+v", snaps)
	}
	shop := list[1]
	if shop.Domain != "shop.example" {
		shop = list[0]
	}
	if _, err := svc.StartRestore(ctx, 1, shop, RestoreRequest{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa"}); err == nil {
		t.Fatal("restore of nothing accepted")
	}
	if _, err := svc.StartRestore(ctx, 1, shop, RestoreRequest{DestinationID: d.Destination.ID, Snapshot: "zz;rm", Files: true}); err == nil {
		t.Fatal("bad snapshot id accepted")
	}
	for _, bad := range []RestoreRequest{
		{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa", Files: true, Paths: []string{"../../etc/passwd"}},
		{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa", Files: true, Paths: []string{"/"}},
		{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa", DBs: []string{"blogexample_wp"}},
		{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa", Paths: []string{"a.txt"}, DBs: []string{"shopexample_wp"}},
	} {
		if _, err := svc.StartRestore(ctx, 1, shop, bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	j, err := svc.StartRestore(ctx, 1, shop, RestoreRequest{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa11111111", Files: true, DBs: []string{"shopexample_wp"}})
	if err != nil || j.Target != "site:shopexample" {
		t.Fatalf("restore: %+v %v", j, err)
	}
	r.Wait()
	if got, _ := r.Get(ctx, j.ID); got.State != jobs.StateSucceeded || ag.count(agentproto.OpBackupRestore) != 1 {
		t.Fatalf("restore job: %+v", got)
	}
	if !strings.Contains(strings.Join(ag.calls, "\n"), `"tags":["pre-restore"]`) {
		t.Fatal("no safety backup before the restore")
	}
	runs, _ := svc.Runs(ctx, 5)
	if len(runs) != 1 || runs[0].Origin != "pre_restore" || runs[0].State != "done" {
		t.Fatalf("safety run: %+v", runs)
	}

	ag.failAll = true
	j, _ = svc.StartRestore(ctx, 1, shop, RestoreRequest{DestinationID: d.Destination.ID, Snapshot: "aaaaaaaa11111111", Files: true})
	r.Wait()
	got, _ := r.Get(ctx, j.ID)
	if got.State != jobs.StateFailed || !strings.Contains(got.Error, "nothing was changed") || ag.count(agentproto.OpBackupRestore) != 1 {
		t.Fatalf("restore after a failed safety backup: %+v", got)
	}
}

func TestTickStartsDuePlansOnce(t *testing.T) {
	ctx := context.Background()
	svc, ag, r, _ := newTest(t)
	svc.now = func() time.Time { return time.Date(2026, 11, 4, 9, 0, 0, 0, time.Local) }
	d, _ := svc.CreateDestination(ctx, DestinationInput{Name: "Local", Kind: "local", Path: "/var/backups/skpanel"})
	_, _ = svc.CreatePlan(ctx, Plan{Name: "Nightly", DestinationID: d.Destination.ID, AllSites: true, Frequency: "daily", Hour: 3, KeepDaily: 7, Enabled: true})
	late, _ := svc.CreatePlan(ctx, Plan{Name: "Created late", DestinationID: d.Destination.ID, AllSites: true, Frequency: "daily", Hour: 3, KeepDaily: 7, Enabled: true})
	if !late.NextRun.Equal(time.Date(2026, 11, 5, 3, 0, 0, 0, time.Local).UTC()) {
		t.Fatalf("next run of a plan created after its time: %v", late.NextRun)
	}
	svc.tick(ctx)
	r.Wait()
	if ag.count(agentproto.OpBackupRun) != 0 {
		t.Fatal("a new plan ran at once")
	}
	_ = svc.DeletePlan(ctx, late.ID)
	svc.now = func() time.Time { return time.Date(2026, 11, 5, 2, 0, 0, 0, time.Local) }
	svc.tick(ctx)
	r.Wait()
	if ag.count(agentproto.OpBackupRun) != 0 {
		t.Fatal("ran before its hour")
	}
	svc.now = func() time.Time { return time.Date(2026, 11, 5, 3, 1, 0, 0, time.Local) }
	svc.tick(ctx)
	r.Wait()
	if ag.count(agentproto.OpBackupRun) != 2 {
		t.Fatalf("scheduled run: %d", ag.count(agentproto.OpBackupRun))
	}
	svc.tick(ctx)
	r.Wait()
	if ag.count(agentproto.OpBackupRun) != 2 {
		t.Fatal("ran twice in a day")
	}
	if ag.count(agentproto.OpBackupCheck) != 0 {
		t.Fatalf("a new destination was checked at once: %d", ag.count(agentproto.OpBackupCheck))
	}
	svc.now = func() time.Time { return time.Date(2026, 11, 11, 10, 0, 0, 0, time.Local) }
	svc.tick(ctx)
	r.Wait()
	svc.tick(ctx)
	r.Wait()
	if ag.count(agentproto.OpBackupCheck) != 1 {
		t.Fatalf("weekly check: %d", ag.count(agentproto.OpBackupCheck))
	}
	if !errors.Is(svc.DeletePlan(ctx, 999), fault.ErrNotFound) {
		t.Fatal("deleting a missing plan")
	}
}

func TestScheduledRunThatCannotStartIsRecorded(t *testing.T) {
	ctx := context.Background()
	svc, ag, r, list := newTest(t)
	svc.now = func() time.Time { return time.Date(2026, 11, 4, 1, 0, 0, 0, time.Local) }
	d, _ := svc.CreateDestination(ctx, DestinationInput{Name: "Local", Kind: "local", Path: "/var/backups/skpanel"})
	p, err := svc.CreatePlan(ctx, Plan{Name: "Shop only", DestinationID: d.Destination.ID, SiteIDs: []int64{list[1].ID}, Frequency: "daily", Hour: 3, KeepDaily: 7, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, list[1].ID); err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return time.Date(2026, 11, 4, 3, 5, 0, 0, time.Local) }
	svc.tick(ctx)
	r.Wait()
	if ag.count(agentproto.OpBackupRun) != 0 {
		t.Fatal("backed up a deleted site")
	}
	runs, err := svc.Runs(ctx, 10)
	if err != nil || len(runs) != 1 || runs[0].State != "failed" || !strings.Contains(runs[0].Error, "websites were deleted") || runs[0].Title != "Back up: "+p.Name {
		t.Fatalf("runs: %+v %v", runs, err)
	}
}

func TestSiteSizes(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTest(t)
	if _, err := svc.CreateDestination(ctx, DestinationInput{Name: "This server", Kind: "local", Path: "/var/backups/skpanel"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDestination(ctx, DestinationInput{Name: "Away", Kind: "local", Path: "/var/backups/unreachable"}); err != nil {
		t.Fatal(err)
	}
	sizes, err := svc.SiteSizes(ctx)
	if err == nil || !strings.Contains(err.Error(), "Away") {
		t.Errorf("the unreadable destination was not reported: %v", err)
	}
	shop := sizes["shopexample"]
	if len(shop) != 1 || shop[0].Name != "This server" || shop[0].Kind != "local" || shop[0].Snapshots != 1 || shop[0].Bytes != 3000 {
		t.Errorf("shop: %+v", shop)
	}
	if g := sizes["goneexample"]; len(g) != 1 || g[0].Snapshots != 1 || g[0].Bytes != 700 {
		t.Errorf("a site's pre-restore snapshot: %+v", g)
	}
	if len(sizes) != 2 {
		t.Errorf("snapshots without a site were counted: %+v", sizes)
	}
}

// A deleted site leaves every plan, so a new site that later gets its number is never backed up by mistake.
func TestDeletedSiteLeavesPlans(t *testing.T) {
	ctx := context.Background()
	svc, _, _, list := newTest(t)
	dest, err := svc.CreateDestination(ctx, DestinationInput{Name: "This server", Kind: "local", Path: "/var/backups/skpanel"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.CreatePlan(ctx, Plan{Name: "Both", DestinationID: dest.Destination.ID, SiteIDs: []int64{list[0].ID, list[1].ID}, Frequency: "daily", KeepDaily: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, list[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, `INSERT INTO sites (id, domain, slug, system_user, kind, php_version, state, created_at) VALUES (?, 'new.example', 'newexample', 's_newexample', 'php', '8.3', 'active', 2)`, list[1].ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Plan(ctx, p.ID)
	if err != nil || !slices.Equal(got.SiteIDs, []int64{list[0].ID}) {
		t.Fatalf("plan after the site was deleted: %v %v", got.SiteIDs, err)
	}
	if _, err := svc.UpdatePlan(ctx, p.ID, got); err != nil {
		t.Fatalf("the plan cannot be saved again: %v", err)
	}
}
