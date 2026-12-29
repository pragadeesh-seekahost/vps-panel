package sites

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
)

func deploySite(t *testing.T, svc *Service, r *jobs.Runner, req CreateRequest) Site {
	t.Helper()
	ctx := context.Background()
	if _, err := svc.db.ExecContext(ctx, `INSERT OR IGNORE INTO users (id, email, password_hash, role, created_at, updated_at) VALUES (1, 'priya@example.com', 'x', 'owner', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	site, _, err := svc.Create(ctx, req, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	site, err = svc.Get(ctx, site.ID)
	if err != nil {
		t.Fatal(err)
	}
	return site
}

func finished(t *testing.T, r *jobs.Runner, job jobs.Job) jobs.Job {
	t.Helper()
	r.Wait()
	got, err := r.Get(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func isInvalid(err error, says string) bool {
	var inv fault.Invalid
	return errors.As(err, &inv) && strings.Contains(err.Error(), says)
}

// A repository is saved only once Git has reached it.
func TestConnectRepoRefused(t *testing.T) {
	svc, ag, r := newService(t)
	site := deploySite(t, svc, r, CreateRequest{Domain: "shop.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	ctx := context.Background()

	st, err := svc.DeployStatus(ctx, site)
	if err != nil || st.Connected || st.Folder != "public" || !strings.HasPrefix(st.PublicKey, "ssh-ed25519 ") || len(st.Deploys) != 0 {
		t.Fatalf("before connecting: %+v %v", st, err)
	}
	for req, says := range map[DeployRequest]string{
		{Repo: "https://priya:token@github.com/priya/shop.git", Branch: "main"}: "Leave the username",
		{Repo: "git@github.com:priya/shop.git", Branch: "-x"}:                   "branch name",
	} {
		if _, err := svc.ConnectRepo(ctx, site, req, 1); !isInvalid(err, says) {
			t.Errorf("%+v: %v", req, err)
		}
	}
	req := DeployRequest{Repo: " git@GitHub.com:priya/shop.git ", Branch: "main"}
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Failed: true, Output: "git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository."}
	if _, err := svc.ConnectRepo(ctx, site, req, 1); !isInvalid(err, "refused the deploy key") {
		t.Fatalf("a refused key: %v", err)
	}
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{}
	if _, err := svc.ConnectRepo(ctx, site, req, 1); !isInvalid(err, "no branch") {
		t.Fatalf("a missing branch: %v", err)
	}
	if st, _ := svc.DeployStatus(ctx, site); st.Connected || slices.Contains(ag.calls, agentproto.OpDeployFetch) {
		t.Fatal("a repository Git could not reach was saved or deployed")
	}
}

func TestConnectRepo(t *testing.T) {
	svc, ag, r := newService(t)
	site := deploySite(t, svc, r, CreateRequest{Domain: "shop.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	ctx := context.Background()
	req := DeployRequest{Repo: " git@GitHub.com:priya/shop.git ", Branch: "main"}
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c1"}
	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c1c1c1c1c1", Subject: "First version"}
	job, err := svc.ConnectRepo(ctx, site, req, 1)
	if err != nil || job == nil {
		t.Fatalf("connect: %v", err)
	}
	got := finished(t, r, *job)
	if got.State != jobs.StateSucceeded || !slices.Equal(got.Steps, []string{"Get the code from priya/shop (main)", "Install packages with Composer"}) {
		t.Fatalf("deploy job %+v", got)
	}
	want := agentproto.DeployParams{Slug: site.Slug, Kind: "php", Repo: "git@github.com:priya/shop.git", Branch: "main"}
	if fetch := ag.deploys[len(ag.deploys)-1]; fetch != want {
		t.Fatalf("fetched %+v, want %+v", fetch, want)
	}
	st, _ := svc.DeployStatus(ctx, site)
	if !st.Connected || st.Name != "priya/shop" || !st.SSH || st.Auto || len(st.Deploys) != 1 {
		t.Fatalf("connected: %+v", st)
	}
	if d := st.Deploys[0]; d.Commit != "c1c1c1c1c1" || d.Subject != "First version" || d.By != "priya@example.com" || d.Auto || d.State != jobs.StateSucceeded || d.FinishedAt.IsZero() {
		t.Fatalf("deploy %+v", d)
	}

	asked := len(ag.deploys)
	if job, err := svc.ConnectRepo(ctx, site, DeployRequest{Repo: req.Repo, Branch: "main", Auto: true}, 1); err != nil || job != nil || len(ag.deploys) != asked {
		t.Fatalf("turning automatic deploys on deployed or checked: %v %v", job, err)
	}
	if st, _ := svc.DeployStatus(ctx, site); !st.Auto {
		t.Fatal("automatic deploys not turned on")
	}

	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Failed: true, Output: "fatal: couldn't find remote ref refs/heads/main"}
	now, err := svc.DeployNow(ctx, site, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := finished(t, r, now); got.State != jobs.StateFailed || !strings.Contains(got.Error, "no branch") || !strings.Contains(got.Log, "couldn't find remote ref") {
		t.Fatalf("a failed fetch: %+v", got)
	}

	if err := svc.DisconnectRepo(ctx, site); err != nil || !slices.Contains(ag.calls, agentproto.OpDeployForget) {
		t.Fatalf("disconnect: %v", err)
	}
	st, _ = svc.DeployStatus(ctx, site)
	if st.Connected || len(st.Deploys) != 2 || st.Deploys[0].State != jobs.StateFailed || st.Deploys[0].Commit != "" {
		t.Fatalf("after disconnecting, the past deploys stay: %+v", st)
	}
	if _, err := svc.DeployNow(ctx, site, 1); !isInvalid(err, "Connect a Git repository first") {
		t.Fatalf("deployed without a repository: %v", err)
	}
}

func TestDeploySteps(t *testing.T) {
	svc, ag, r := newService(t)
	box, _ := secretbox.New(bytes.Repeat([]byte{7}, 32))
	svc.box = box
	ctx := context.Background()
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c1"}
	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c1", Subject: "x"}
	for _, c := range []struct {
		req  CreateRequest
		want []string
	}{
		{CreateRequest{Domain: "docs.example.com", Kind: "static", WWW: "off"}, []string{"Get the code from priya/docs (main)"}},
		{CreateRequest{Domain: "api.example.com", Kind: "node", Node: "24", WWW: "off"}, []string{"Get the code from priya/docs (main)", "Install dependencies and build with npm", "Restart the app"}},
		{CreateRequest{Domain: "ml.example.com", Kind: "python", Python: "3.12", WWW: "off"}, []string{"Get the code from priya/docs (main)", "Install dependencies with pip", "Restart the app"}},
	} {
		req, want := c.req, c.want
		site := deploySite(t, svc, r, req)
		job, err := svc.ConnectRepo(ctx, site, DeployRequest{Repo: "https://github.com/priya/docs", Branch: "main"}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got := finished(t, r, *job); !slices.Equal(got.Steps, want) || got.State != jobs.StateSucceeded {
			t.Errorf("%s: %+v", req.Kind, got)
		}
		if fetch := ag.deploys[len(ag.deploys)-1]; fetch.Kind != req.Kind {
			t.Errorf("%s fetched as %+v", req.Kind, fetch)
		}
		if st, _ := svc.DeployStatus(ctx, site); st.SSH || (req.Kind == "node" || req.Kind == "python") != (st.Folder == "app") {
			t.Errorf("%s: %+v", req.Kind, st)
		}
	}
}

func TestAutoDeploy(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site := deploySite(t, svc, r, CreateRequest{Domain: "shop.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	manual := deploySite(t, svc, r, CreateRequest{Domain: "blog.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c1"}
	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c1", Subject: "First"}
	for _, s := range []struct {
		site Site
		auto bool
	}{{site, true}, {manual, false}} {
		job, err := svc.ConnectRepo(ctx, s.site, DeployRequest{Repo: "https://github.com/priya/shop", Branch: "main", Auto: s.auto}, 1)
		if err != nil {
			t.Fatal(err)
		}
		finished(t, r, *job)
	}
	round := func(head agentproto.DeployResult, fetch agentproto.DeployResult) DeployStatus {
		t.Helper()
		ag.deploy[agentproto.OpDeployCheck], ag.deploy[agentproto.OpDeployFetch] = head, fetch
		ag.deploys = nil
		if err := svc.AutoDeploy(ctx); err != nil {
			t.Fatal(err)
		}
		r.Wait()
		for _, p := range ag.deploys {
			if p.Slug == manual.Slug {
				t.Fatal("a website that deploys by hand was checked")
			}
		}
		st, _ := svc.DeployStatus(ctx, site)
		return st
	}

	if st := round(agentproto.DeployResult{Commit: "c1"}, agentproto.DeployResult{}); len(st.Deploys) != 1 || st.CheckedAt.IsZero() || st.CheckError != "" {
		t.Fatalf("deployed with nothing new: %+v", st)
	}
	st := round(agentproto.DeployResult{Commit: "c2"}, agentproto.DeployResult{Failed: true, Output: "error: unable to write file app.php: No space left on device"})
	if d := st.Deploys[0]; len(st.Deploys) != 2 || !d.Auto || d.By != "" || d.Commit != "c2" || d.State != jobs.StateFailed || !strings.Contains(d.Error, "disk is full") {
		t.Fatalf("automatic deploy of c2: %+v", st.Deploys)
	}
	if st := round(agentproto.DeployResult{Commit: "c2"}, agentproto.DeployResult{}); len(st.Deploys) != 2 {
		t.Fatal("a commit that failed to deploy was tried again")
	}
	st = round(agentproto.DeployResult{Commit: "c3"}, agentproto.DeployResult{Commit: "c3", Subject: "Third"})
	if d := st.Deploys[0]; len(st.Deploys) != 3 || d.Commit != "c3" || d.Subject != "Third" || d.State != jobs.StateSucceeded {
		t.Fatalf("automatic deploy of c3: %+v", st.Deploys)
	}
	st = round(agentproto.DeployResult{Failed: true, Output: "fatal: unable to access 'https://github.com/priya/shop/': Could not resolve host: github.com"}, agentproto.DeployResult{})
	if len(st.Deploys) != 3 || !strings.Contains(st.CheckError, "name was not found") {
		t.Fatalf("a failed check: %+v", st)
	}
	if st := round(agentproto.DeployResult{Commit: "c3"}, agentproto.DeployResult{}); st.CheckError != "" {
		t.Fatalf("the check error stayed after the repository answered again: %q", st.CheckError)
	}
}

// A website busy with another job is not deployed: by hand it says so, automatically it waits
// for the next round.
func TestDeployWhileBusy(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site := deploySite(t, svc, r, CreateRequest{Domain: "shop.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c1"}
	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c1", Subject: "First"}
	job, err := svc.ConnectRepo(ctx, site, DeployRequest{Repo: "https://github.com/priya/shop", Branch: "main", Auto: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, r, *job)

	release := make(chan struct{})
	hold := []jobs.Step{{Name: "Back up", Run: func(context.Context, *jobs.Progress) error { <-release; return nil }}}
	if _, err := r.Submit(ctx, "backup", site.target(), "Back up", 1, hold, nil); err != nil {
		t.Fatal(err)
	}
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c2"}
	ag.deploys = nil
	_, nowErr := svc.DeployNow(ctx, site, 1)
	_, changeErr := svc.ConnectRepo(ctx, site, DeployRequest{Repo: "https://github.com/priya/shop", Branch: "next", Auto: true}, 1)
	autoErr := svc.AutoDeploy(ctx)
	checked := len(ag.deploys)
	close(release)
	r.Wait()
	if !errors.Is(nowErr, jobs.ErrBusy) || !errors.Is(changeErr, jobs.ErrBusy) || autoErr != nil || checked != 0 {
		t.Fatalf("while busy: deploy now %v, change %v, automatic %v with %d checks", nowErr, changeErr, autoErr, checked)
	}
	if st, _ := svc.DeployStatus(ctx, site); st.Branch != "main" || len(st.Deploys) != 1 {
		t.Fatalf("a refused change was saved: %+v", st)
	}

	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c2", Subject: "Second"}
	if err := svc.AutoDeploy(ctx); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if st, _ := svc.DeployStatus(ctx, site); len(st.Deploys) != 2 || st.Deploys[0].Commit != "c2" {
		t.Fatalf("the next round did not deploy: %+v", st.Deploys)
	}
}

// A Git host that stops answering holds up only its own website's automatic deploys.
func TestAutoDeployPastHungHost(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	stuck := deploySite(t, svc, r, CreateRequest{Domain: "stuck.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	shop := deploySite(t, svc, r, CreateRequest{Domain: "shop.example.com", Kind: "php", PHP: "8.3", WWW: "off"})
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c1"}
	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c1", Subject: "First"}
	for _, s := range []Site{stuck, shop} {
		job, err := svc.ConnectRepo(ctx, s, DeployRequest{Repo: "https://github.com/priya/" + s.Slug, Branch: "main", Auto: true}, 1)
		if err != nil {
			t.Fatal(err)
		}
		finished(t, r, *job)
	}
	ag.mu.Lock()
	ag.deploy[agentproto.OpDeployCheck] = agentproto.DeployResult{Commit: "c2"}
	ag.deploy[agentproto.OpDeployFetch] = agentproto.DeployResult{Commit: "c2", Subject: "Second"}
	ag.hangSlug, ag.hang = stuck.Slug, make(chan struct{})
	ag.mu.Unlock()
	done := make(chan error)
	go func() { done <- svc.AutoDeploy(ctx) }()

	fetched := func() bool {
		ag.mu.Lock()
		defer ag.mu.Unlock()
		return slices.ContainsFunc(ag.deploys, func(p agentproto.DeployParams) bool { return p.Slug == shop.Slug && p.Kind != "" && p.Repo != "" })
	}
	for deadline := time.Now().Add(5 * time.Second); !fetched(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			close(ag.hang)
			t.Fatal("a website whose Git host stopped answering held up another website's automatic deploy")
		}
	}
	close(ag.hang)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	r.Wait()
}
