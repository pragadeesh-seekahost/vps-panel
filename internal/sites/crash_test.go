package sites

import (
	"context"
	"strconv"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs/jobstest"
)

type crashCase struct {
	name string
	// setup returns the service with the fake server it talks to and the site the change is about.
	setup func(t *testing.T) (*Service, Agent, *jobs.Runner, Site)
	// act starts the change; again finishes it after the restart (nil when the restart's repair is enough).
	act   func(ctx context.Context, svc *Service, s Site) error
	again func(ctx context.Context, svc *Service, s Site) (jobs.Job, error)
}

func activeSite(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
	t.Helper()
	svc, ag, r := newService(t)
	s, _, err := svc.Create(context.Background(), CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	s, _ = svc.Get(context.Background(), s.ID)
	return svc, ag, r, s
}

var wpRequest = WPInstallRequest{Title: "My shop", AdminUser: "owner", AdminEmail: "me@a.com"}

func wordPressSite(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
	t.Helper()
	svc, ag, r, s := newWPService(t)
	job, _, err := svc.InstallWordPress(context.Background(), s, wpRequest, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if j, _ := r.Get(context.Background(), job.ID); j.State != jobs.StateSucceeded {
		t.Fatalf("install: %s %s", j.State, j.Error)
	}
	ag.plugins, ag.themes = `[{"name":"akismet","update":"available"}]`, `[{"name":"astra","update":"available"}]`
	return svc, ag, r, s
}

func stagingSite(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
	t.Helper()
	svc, ag, r, live := newStagingService(t)
	stg, _, err := svc.CreateStaging(context.Background(), live, StagingRequest{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	stg, _ = svc.Get(context.Background(), stg.ID)
	return svc, ag, r, stg
}

func liveSite(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
	t.Helper()
	svc, ag, r, live := newStagingService(t)
	return svc, ag, r, live
}

var noSafetyBackup = jobs.Step{Name: "Safety backup", Run: func(context.Context, *jobs.Progress) error { return nil }}

var siteChange = UpdateRequest{PHP: "8.3", WWW: "www", Aliases: []string{"shop.example.net"}}

var crashCases = []crashCase{
	{
		name: "create a site",
		setup: func(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
			svc, ag, r := newService(t)
			return svc, ag, r, Site{}
		},
		act: func(ctx context.Context, svc *Service, _ Site) error {
			_, _, err := svc.Create(ctx, CreateRequest{Domain: "b.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
			return err
		},
	},
	{
		name:  "change a site",
		setup: activeSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, _, err := svc.Update(ctx, s.ID, siteChange, 1)
			return err
		},
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			_, job, err := svc.Update(ctx, s.ID, siteChange, 1)
			return job, err
		},
	},
	{
		name:  "set redirects",
		setup: activeSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, _, err := svc.SetRedirects(ctx, s.ID, []agentproto.Redirect{{From: "/old", To: "/new", Code: 301}}, 1)
			return err
		},
	},
	{
		name:  "repair a site",
		setup: activeSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, err := svc.RepairSite(ctx, s.ID, 1)
			return err
		},
	},
	{
		name: "install WordPress",
		setup: func(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
			svc, ag, r, s := newWPService(t)
			return svc, ag, r, s
		},
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, _, err := svc.InstallWordPress(ctx, s, wpRequest, 1)
			return err
		},
		// The half-installed files stay; the screen's message says to tick "replace existing files".
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			req := wpRequest
			req.Replace = true
			job, _, err := svc.InstallWordPress(ctx, s, req, 1)
			return job, err
		},
	},
	{
		name:  "update WordPress",
		setup: wordPressSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, err := svc.UpdateWordPress(ctx, s, WPUpdateRequest{Core: true, Plugins: []string{"*"}, Themes: []string{"*"}}, 1)
			return err
		},
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			return svc.UpdateWordPress(ctx, s, WPUpdateRequest{Core: true, Plugins: []string{"*"}, Themes: []string{"*"}}, 1)
		},
	},
	{
		name:  "remove WordPress",
		setup: wordPressSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, err := svc.UninstallWordPress(ctx, s, s.Domain, 1)
			return err
		},
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			return svc.UninstallWordPress(ctx, s, s.Domain, 1)
		},
	},
	{
		name:  "create a staging copy",
		setup: liveSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, _, err := svc.CreateStaging(ctx, s, StagingRequest{}, 1)
			return err
		},
	},
	{
		name:  "push a staging copy",
		setup: stagingSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, err := svc.PushStaging(ctx, s, PushRequest{Files: true, Databases: true}, 1, noSafetyBackup)
			return err
		},
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			return svc.PushStaging(ctx, s, PushRequest{Files: true, Databases: true}, 1, noSafetyBackup)
		},
	},
	{
		name:  "install the web stack",
		setup: activeSite,
		act: func(ctx context.Context, svc *Service, _ Site) error {
			_, err := svc.InstallStack(ctx, StackRequest{Nginx: true, MariaDB: true, PHP: []string{"8.4"}}, 1)
			return err
		},
		again: func(ctx context.Context, svc *Service, _ Site) (jobs.Job, error) {
			return svc.InstallStack(ctx, StackRequest{Nginx: true, MariaDB: true, PHP: []string{"8.4"}}, 1)
		},
	},
	{
		name:  "repair every site",
		setup: activeSite,
		act: func(ctx context.Context, svc *Service, _ Site) error {
			_, err := svc.RepairAll(ctx, 1, "test", nil)
			return err
		},
		again: func(ctx context.Context, svc *Service, _ Site) (jobs.Job, error) {
			return svc.RepairAll(ctx, 1, "test", nil)
		},
	},
	{
		name: "install an app's dependencies",
		setup: func(t *testing.T) (*Service, Agent, *jobs.Runner, Site) {
			svc, ag, r := newService(t)
			s, _, err := svc.Create(context.Background(), CreateRequest{Domain: "api.example.com", Kind: "node", Node: "24", WWW: "off"}, 1)
			if err != nil {
				t.Fatal(err)
			}
			r.Wait()
			s, _ = svc.Get(context.Background(), s.ID)
			return svc, ag, r, s
		},
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, err := svc.InstallAppDeps(ctx, s, 1)
			return err
		},
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			return svc.InstallAppDeps(ctx, s, 1)
		},
	},
	{
		name:  "delete a site",
		setup: activeSite,
		act: func(ctx context.Context, svc *Service, s Site) error {
			_, err := svc.Delete(ctx, s.ID, s.Domain, 1)
			return err
		},
		again: func(ctx context.Context, svc *Service, s Site) (jobs.Job, error) {
			return svc.Delete(ctx, s.ID, s.Domain, 1)
		},
	},
}

// The panel can be killed at any call a change makes; after the restart nothing is stuck and the
// change can be finished.
func TestPanelKilledAnywhereInAChange(t *testing.T) {
	for _, c := range crashCases {
		for at := 1; ; at++ {
			if !panelKilledAt(t, c, at) {
				break
			}
		}
	}
}

// Kills the panel at the at-th call of the change; false when the change makes fewer calls.
func panelKilledAt(t *testing.T, c crashCase, at int) bool {
	ok := true
	t.Run(c.name+"/call "+strconv.Itoa(at), func(t *testing.T) {
		ctx := jobstest.ByTest(context.Background())
		svc, inner, r, site := c.setup(t)
		d := &jobstest.Dying{Caller: inner, At: at}
		svc.agent = d
		if err := c.act(ctx, svc, site); err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if !d.Died() {
			ok = false
			return
		}

		r2 := jobs.NewRunner(svc.db, svc.log)
		svc2 := New(Config{DB: svc.db, Agent: inner, Jobs: r2, Log: svc.log})
		cut, err := r2.Recover(ctx)
		if err != nil || len(cut) != 1 {
			t.Fatalf("jobs cut off: %v %v", cut, err)
		}
		if err := svc2.Recover(ctx); err != nil {
			t.Fatal(err)
		}
		if err := svc2.RepairInterrupted(ctx, cut); err != nil {
			t.Fatal(err)
		}
		r2.Wait()
		if j, _ := r2.Get(ctx, cut[0].ID); j.State != jobs.StateInterrupted {
			t.Fatalf("the cut-off job is %s", j.State)
		}
		if c.again != nil {
			job, err := c.again(ctx, svc2, site)
			if err != nil {
				t.Fatalf("the change cannot be done again: %v", err)
			}
			r2.Wait()
			if j, _ := r2.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
				t.Fatalf("doing the change again: %s %s\n%s", j.State, j.Error, j.Log)
			}
		}
		list, err := svc2.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.State != StateActive {
				t.Errorf("%s is %s after the restart", s.Domain, s.State)
			}
		}
		if running, _ := r2.RunningNow(ctx); len(running) != 0 {
			t.Errorf("jobs still running: %+v", running)
		}
	})
	return ok
}

// The agent can stop at any call a change makes; the job fails with nothing left half-done in the
// panel, and the change works once the agent is back.
func TestAgentLostAnywhereInAChange(t *testing.T) {
	for _, c := range crashCases {
		for at := 1; ; at++ {
			if !agentLostAt(t, c, at) {
				break
			}
		}
	}
}

// Fails the at-th agent call of the change; false when the change makes fewer calls.
func agentLostAt(t *testing.T, c crashCase, at int) bool {
	ok := true
	t.Run(c.name+"/call "+strconv.Itoa(at), func(t *testing.T) {
		ctx := jobstest.ByTest(context.Background())
		svc, inner, r, site := c.setup(t)
		d := &jobstest.Dying{Caller: inner, At: at, Err: agentclient.ErrUnavailable}
		svc.agent = d
		if err := c.act(ctx, svc, site); err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if !d.Died() {
			ok = false
			return
		}
		if running, _ := r.RunningNow(ctx); len(running) != 0 {
			t.Fatalf("jobs still running: %+v", running)
		}
		if last, _ := r.List(ctx, 1); len(last) != 1 || last[0].State != jobs.StateFailed {
			t.Fatalf("the job did not fail: %+v", last)
		}
		svc.agent = inner
		if c.again != nil {
			job, err := c.again(ctx, svc, site)
			if err != nil {
				t.Fatalf("the change cannot be done again: %v", err)
			}
			r.Wait()
			if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
				t.Fatalf("doing the change again: %s %s\n%s", j.State, j.Error, j.Log)
			}
		}
		list, err := svc.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.State == StateCreating || s.State == StateDeleting {
				t.Errorf("%s is left %s", s.Domain, s.State)
			}
		}
	})
	return ok
}
