package security

import (
	"context"
	"strconv"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs/jobstest"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

type securityJob func(ctx context.Context, svc *Service, siteID int64) (jobs.Job, error)

var securityJobs = map[string]securityJob{
	"scan every site": func(ctx context.Context, svc *Service, _ int64) (jobs.Job, error) {
		return svc.StartScan(ctx, 1, 0, "manual")
	},
	"scan one site": func(ctx context.Context, svc *Service, siteID int64) (jobs.Job, error) {
		return svc.StartScan(ctx, 1, siteID, "manual")
	},
	"install a tool": func(ctx context.Context, svc *Service, _ int64) (jobs.Job, error) {
		return svc.Install(ctx, 1, "fail2ban")
	},
	"install system updates": func(ctx context.Context, svc *Service, _ int64) (jobs.Job, error) {
		return svc.InstallUpdates(ctx, 1)
	},
}

// The panel can be killed at any call a security job makes; after the restart no scan is left
// running and the job can be run again.
func TestPanelKilledAnywhereInASecurityJob(t *testing.T) {
	for name, start := range securityJobs {
		for at := 1; securityKilledAt(t, name, start, at); at++ {
		}
	}
}

func securityKilledAt(t *testing.T, name string, start securityJob, at int) bool {
	reached := true
	t.Run(name+"/call "+strconv.Itoa(at), func(t *testing.T) {
		ctx := jobstest.ByTest(context.Background())
		svc, ag, r, siteID := newTestService(t)
		d := &jobstest.Dying{Caller: ag, At: at}
		svc.agent = d
		if _, err := start(ctx, svc, siteID); err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if reached = d.Died(); !reached {
			return
		}

		r2 := jobs.NewRunner(svc.db, svc.log)
		ss2 := sites.New(sites.Config{DB: svc.db, Agent: ag, Jobs: r2, Log: svc.log})
		svc2 := New(Config{DB: svc.db, Agent: ag, Jobs: r2, Sites: ss2, Log: svc.log})
		if cut, err := r2.Recover(ctx); err != nil || len(cut) != 1 {
			t.Fatalf("jobs cut off: %v %v", cut, err)
		}
		if err := svc2.Recover(ctx); err != nil {
			t.Fatal(err)
		}
		job, err := start(ctx, svc2, siteID)
		if err != nil {
			t.Fatalf("the job cannot run again: %v", err)
		}
		r2.Wait()
		if j, _ := r2.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
			t.Fatalf("running it again: %s %s\n%s", j.State, j.Error, j.Log)
		}
		var running int
		if err := svc.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM malware_scans WHERE state = 'running'`).Scan(&running); err != nil || running != 0 {
			t.Fatalf("%d scans left running (%v)", running, err)
		}
	})
	return reached
}

// The agent can stop at any call a security job makes; the job and its scan fail and the job
// works once the agent is back.
func TestAgentLostAnywhereInASecurityJob(t *testing.T) {
	for name, start := range securityJobs {
		for at := 1; securityAgentLostAt(t, name, start, at); at++ {
		}
	}
}

func securityAgentLostAt(t *testing.T, name string, start securityJob, at int) bool {
	reached := true
	t.Run(name+"/call "+strconv.Itoa(at), func(t *testing.T) {
		ctx := jobstest.ByTest(context.Background())
		svc, ag, r, siteID := newTestService(t)
		d := &jobstest.Dying{Caller: ag, At: at, Err: agentclient.ErrUnavailable}
		svc.agent = d
		job, err := start(ctx, svc, siteID)
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if reached = d.Died(); !reached {
			return
		}
		if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateFailed {
			t.Fatalf("the job is %s\n%s", j.State, j.Log)
		}
		var running int
		if err := svc.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM malware_scans WHERE state = 'running'`).Scan(&running); err != nil || running != 0 {
			t.Fatalf("%d scans left running (%v)", running, err)
		}
		svc.agent = ag
		job, err = start(ctx, svc, siteID)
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
