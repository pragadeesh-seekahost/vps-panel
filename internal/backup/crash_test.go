package backup

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs/jobstest"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

type backupJob func(ctx context.Context, svc *Service, shop sites.Site, dest int64) (jobs.Job, error)

var backupJobs = map[string]backupJob{
	"back up a site": func(ctx context.Context, svc *Service, shop sites.Site, dest int64) (jobs.Job, error) {
		return svc.StartSite(ctx, 1, shop, dest)
	},
	"run a plan": func(ctx context.Context, svc *Service, _ sites.Site, dest int64) (jobs.Job, error) {
		p, err := svc.CreatePlan(ctx, Plan{Name: "All", DestinationID: dest, AllSites: true, IncludeSystem: true, Frequency: "daily", KeepDaily: 1})
		if err != nil {
			p, err = svc.Plan(ctx, 1)
		}
		if err != nil {
			return jobs.Job{}, err
		}
		return svc.StartPlan(ctx, 1, p.ID, "manual")
	},
	"restore a site": func(ctx context.Context, svc *Service, shop sites.Site, dest int64) (jobs.Job, error) {
		return svc.StartRestore(ctx, 1, shop, RestoreRequest{DestinationID: dest, Snapshot: "aaaaaaaa11111111", Files: true, DBs: []string{"shopexample_wp"}})
	},
	"check a destination": func(ctx context.Context, svc *Service, _ sites.Site, dest int64) (jobs.Job, error) {
		return svc.StartCheck(ctx, 1, dest, "manual")
	},
}

// The panel can be killed at any call a backup job makes; after the restart no run is left
// running, the sites are served, and the job can be run again.
func TestPanelKilledAnywhereInABackupJob(t *testing.T) {
	for name, start := range backupJobs {
		for at := 1; backupKilledAt(t, name, start, at); at++ {
		}
	}
}

func backupKilledAt(t *testing.T, name string, start backupJob, at int) bool {
	reached := true
	t.Run(name+"/call "+strconv.Itoa(at), func(t *testing.T) {
		ctx := jobstest.ByTest(context.Background())
		svc, ag, r, list := newTest(t)
		dest, err := svc.CreateDestination(ctx, DestinationInput{Name: "This server", Kind: "local", Path: "/var/backups/skpanel"})
		if err != nil {
			t.Fatal(err)
		}
		var shop sites.Site
		for _, s := range list {
			if s.Slug == "shopexample" {
				shop = s
			}
		}
		d := &jobstest.Dying{Caller: ag, At: at}
		svc.agent = d
		if _, err := start(ctx, svc, shop, dest.Destination.ID); err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if reached = d.Died(); !reached {
			return
		}

		r2 := jobs.NewRunner(svc.db, svc.log)
		ss2 := sites.New(sites.Config{DB: svc.db, Agent: ag, Jobs: r2, Log: svc.log})
		svc2 := New(Config{DB: svc.db, Box: svc.box, Agent: ag, Jobs: r2, Sites: ss2, Log: svc.log, DataDir: svc.dataDir})
		cut, err := r2.Recover(ctx)
		if err != nil || len(cut) != 1 {
			t.Fatalf("jobs cut off: %v %v", cut, err)
		}
		for _, recover := range []func(context.Context) error{ss2.Recover, svc2.Recover} {
			if err := recover(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if err := ss2.RepairInterrupted(ctx, cut); err != nil {
			t.Fatal(err)
		}
		r2.Wait()
		job, err := start(ctx, svc2, shop, dest.Destination.ID)
		if err != nil {
			t.Fatalf("the job cannot run again: %v", err)
		}
		r2.Wait()
		if j, _ := r2.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
			t.Fatalf("running it again: %s %s\n%s", j.State, j.Error, j.Log)
		}
		var running int
		if err := svc.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_runs WHERE state = 'running'`).Scan(&running); err != nil || running != 0 {
			t.Fatalf("%d backup runs left running (%v)", running, err)
		}
		all, _ := ss2.List(ctx)
		for _, s := range all {
			if s.State != sites.StateActive {
				t.Errorf("%s is %s after the restart", s.Domain, s.State)
			}
		}
	})
	return reached
}

// The agent can stop at any call a backup job makes; the job and its run fail and the job works
// once the agent is back.
func TestAgentLostAnywhereInABackupJob(t *testing.T) {
	for name, start := range backupJobs {
		for at := 1; backupAgentLostAt(t, name, start, at); at++ {
		}
	}
}

func backupAgentLostAt(t *testing.T, name string, start backupJob, at int) bool {
	reached := true
	t.Run(name+"/call "+strconv.Itoa(at), func(t *testing.T) {
		ctx := jobstest.ByTest(context.Background())
		svc, ag, r, list := newTest(t)
		dest, err := svc.CreateDestination(ctx, DestinationInput{Name: "This server", Kind: "local", Path: "/var/backups/skpanel"})
		if err != nil {
			t.Fatal(err)
		}
		var shop sites.Site
		for _, s := range list {
			if s.Slug == "shopexample" {
				shop = s
			}
		}
		d := &jobstest.Dying{Caller: ag, At: at, Err: agentclient.ErrUnavailable}
		svc.agent = d
		job, err := start(ctx, svc, shop, dest.Destination.ID)
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if reached = d.Died(); !reached {
			return
		}
		// The snapshot is saved before old ones are removed and before the backups are measured; the
		// next run removes and measures them.
		j, _ := r.Get(ctx, job.ID)
		afterSnapshot := j.State == jobs.StateSucceeded &&
			(strings.Contains(j.Log, "Retention could not be applied") || strings.Contains(j.Log, "Could not measure the backups"))
		if j.State != jobs.StateFailed && !afterSnapshot {
			t.Fatalf("the job is %s\n%s", j.State, j.Log)
		}
		var running int
		if err := svc.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_runs WHERE state = 'running'`).Scan(&running); err != nil || running != 0 {
			t.Fatalf("%d backup runs left running (%v)", running, err)
		}
		svc.agent = ag
		job, err = start(ctx, svc, shop, dest.Destination.ID)
		if err != nil {
			t.Fatalf("the job cannot run again: %v", err)
		}
		r.Wait()
		if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
			t.Fatalf("running it again: %s %s\n%s", j.State, j.Error, j.Log)
		}
	})
	return reached
}
