package sites

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type fakeAgent struct {
	mu        sync.Mutex
	calls     []string
	specs     []agentproto.SiteSpec
	challenge map[string]string
	fail      map[string]error
	stack     agentproto.StackStatus
	checks    [][]agentproto.ConfigProblem
	// deploy is what the agent answers a deploy check or fetch with; deploys lists what it was asked.
	deploy  map[string]agentproto.DeployResult
	deploys []agentproto.DeployParams
	// A deploy check of the website hangSlug waits until hang is closed, as with a Git host that
	// stops answering.
	hangSlug string
	hang     chan struct{}
}

func (f *fakeAgent) Call(_ context.Context, op string, params, result any) error {
	if p, ok := params.(agentproto.DeployParams); ok && op == agentproto.OpDeployCheck && f.hangSlug != "" && p.Slug == f.hangSlug {
		<-f.hang
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, op)
	if err := f.fail[op]; err != nil {
		return err
	}
	switch op {
	case agentproto.OpStackStatus:
		b, _ := json.Marshal(f.stack)
		return json.Unmarshal(b, result)
	case agentproto.OpSiteApply:
		f.specs = append(f.specs, params.(agentproto.SiteSpec))
	case agentproto.OpSiteCheck:
		res := agentproto.SiteCheck{Problems: []agentproto.ConfigProblem{}}
		if len(f.checks) > 0 {
			res.Problems, f.checks = f.checks[0], f.checks[1:]
		}
		*result.(*agentproto.SiteCheck) = res
	case agentproto.OpServerRepair:
		*result.(*agentproto.ServerRepairResult) = agentproto.ServerRepairResult{Items: []agentproto.RepairItem{{Name: "Web server (Nginx) shared settings", Result: agentproto.RepairRepaired}}}
	case agentproto.OpACMEPut:
		p := params.(agentproto.ACMEPutParams)
		f.challenge[p.Token] = p.KeyAuth
	case agentproto.OpACMEClear:
		delete(f.challenge, params.(agentproto.ACMEClearParams).Token)
	case agentproto.OpDeployKey:
		*result.(*agentproto.DeployKey) = agentproto.DeployKey{PublicKey: "ssh-ed25519 AAAAC3Nz skpanel-deploy-" + params.(agentproto.DeployParams).Slug}
	case agentproto.OpDeployCheck, agentproto.OpDeployFetch:
		f.deploys = append(f.deploys, params.(agentproto.DeployParams))
		*result.(*agentproto.DeployResult) = f.deploy[op]
	}
	return nil
}

func newService(t *testing.T) (*Service, *fakeAgent, *jobs.Runner) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ag := &fakeAgent{challenge: map[string]string{}, fail: map[string]error{}, deploy: map[string]agentproto.DeployResult{}, stack: agentproto.StackStatus{
		Nginx: agentproto.Package{Installed: true},
		PHP:   []agentproto.PHPStatus{{Version: "8.3", Installed: true}, {Version: "8.4"}},
	}}
	r := jobs.NewRunner(db, log)
	return New(Config{DB: db, Agent: ag, Jobs: r, Log: log}), ag, r
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"Example.COM":                  "example.com",
		" https://example.com/path?q ": "example.com",
		"example.com.":                 "example.com",
		"shop.example.com:8080":        "shop.example.com",
		"bücher.example":               "xn--bcher-kva.example",
	}
	for in, want := range cases {
		got, err := NormalizeDomain(in)
		if err != nil || got != want {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "localhost", "1.2.3.4", "exa mple.com", "a..b"} {
		if _, err := NormalizeDomain(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	if display("xn--bcher-kva.example") != "bücher.example" {
		t.Error("display form")
	}
}

func TestCreateSite(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site, job, err := svc.Create(ctx, CreateRequest{Domain: "www.Example.com", Kind: "php", PHP: "8.3", WWW: "www", Aliases: []string{"shop.example.net", "example.com", ""}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if site.Domain != "example.com" || site.Slug != "examplecom" || site.SystemUser != "s_examplecom" || site.State != StateCreating {
		t.Errorf("site %+v", site)
	}
	if strings.Join(site.Aliases, ",") != "shop.example.net" {
		t.Errorf("aliases %v", site.Aliases)
	}
	r.Wait()
	got, _ := svc.Get(ctx, site.ID)
	if got.State != StateActive {
		t.Errorf("state %s", got.State)
	}
	j, _ := r.Get(ctx, job.ID)
	if j.State != jobs.StateSucceeded {
		t.Errorf("job %+v", j)
	}
	if len(ag.specs) != 1 || ag.specs[0].WWW != "www" || ag.specs[0].TLS {
		t.Errorf("specs %+v", ag.specs)
	}

	for _, d := range []string{"example.com", "www.example.com", "shop.example.net"} {
		if _, _, err := svc.Create(ctx, CreateRequest{Domain: d, Kind: "static", WWW: "off"}, 1); err == nil {
			t.Errorf("duplicate %s accepted", d)
		}
	}
	if _, _, err := svc.Create(ctx, CreateRequest{Domain: "other.org", Kind: "static", WWW: "apex", Aliases: []string{"shop.example.net"}}, 1); err == nil {
		t.Error("alias reused")
	}
	s2, _, err := svc.Create(ctx, CreateRequest{Domain: "example.co", Kind: "static", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	s3, _, err := svc.Create(ctx, CreateRequest{Domain: "example-co.com", Kind: "static", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if s2.Slug != "exampleco" || s3.Slug != "examplecocom" {
		t.Errorf("slugs %s %s", s2.Slug, s3.Slug)
	}
}

func TestCreateNeedsStack(t *testing.T) {
	svc, _, _ := newService(t)
	_, _, err := svc.Create(context.Background(), CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.4", WWW: "apex"}, 1)
	var inv fault.Invalid
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "PHP 8.4 is not installed") {
		t.Errorf("err = %v", err)
	}
	if _, _, err := svc.Create(context.Background(), CreateRequest{Domain: "a.com", Kind: "php", PHP: "7.0", WWW: "apex"}, 1); err == nil {
		t.Error("bad PHP accepted")
	}
}

func TestFailedCreateMarksError(t *testing.T) {
	svc, ag, r := newService(t)
	ag.fail[agentproto.OpSiteApply] = &agentproto.Error{Code: agentproto.CodeInternal, Message: "Nginx rejected the configuration"}
	site, job, err := svc.Create(context.Background(), CreateRequest{Domain: "a.com", Kind: "static", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	got, _ := svc.Get(context.Background(), site.ID)
	j, _ := r.Get(context.Background(), job.ID)
	if got.State != StateError || !strings.Contains(j.Error, "Nginx rejected") {
		t.Errorf("state %s job %+v", got.State, j)
	}
	delete(ag.fail, agentproto.OpSiteApply)
	if _, _, err := svc.Update(context.Background(), site.ID, UpdateRequest{WWW: "apex"}, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if got, _ := svc.Get(context.Background(), site.ID); got.State != StateActive {
		t.Errorf("state after repair %s", got.State)
	}
}

func TestUpdateAndDelete(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if _, _, err := svc.Update(ctx, site.ID, UpdateRequest{PHP: "8.3", WWW: "off", Aliases: []string{"b.com"}, ForceHTTPS: true}, 1); err == nil {
		t.Error("forced HTTPS without a certificate")
	}
	upd, _, err := svc.Update(ctx, site.ID, UpdateRequest{PHP: "8.3", WWW: "off", Aliases: []string{"B.com"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if upd.WWW != "off" || strings.Join(upd.Aliases, ",") != "b.com" {
		t.Errorf("updated %+v", upd)
	}
	if last := ag.specs[len(ag.specs)-1]; last.WWW != "off" || last.Aliases[0] != "b.com" {
		t.Errorf("applied %+v", last)
	}

	if _, err := svc.Delete(ctx, site.ID, "wrong.com", 1); err == nil {
		t.Error("deleted without the right confirmation")
	}
	if _, err := svc.Delete(ctx, site.ID, "A.com", 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if _, err := svc.Get(ctx, site.ID); !errors.Is(err, fault.ErrNotFound) {
		t.Errorf("site still there: %v", err)
	}
	if _, _, err := svc.Create(ctx, CreateRequest{Domain: "b.com", Kind: "static", WWW: "apex"}, 1); err != nil {
		t.Error(err)
	}
	r.Wait()
}

func TestInstallStackJob(t *testing.T) {
	svc, ag, r := newService(t)
	if _, err := svc.InstallStack(context.Background(), StackRequest{}, 1); err == nil {
		t.Error("empty install accepted")
	}
	job, err := svc.InstallStack(context.Background(), StackRequest{Nginx: true, PHP: []string{"8.3", "8.4"}, MariaDB: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := 4
	switch _, err := svc.InstallStack(context.Background(), StackRequest{Nginx: true}, 1); {
	case err == nil:
		want++
	case !errors.Is(err, jobs.ErrBusy):
		t.Fatalf("second install: %v", err)
	}
	r.Wait()
	j, _ := r.Get(context.Background(), job.ID)
	if j.State != jobs.StateSucceeded || len(j.Steps) != 4 || j.Title != "Install Nginx, PHP 8.3, PHP 8.4, MariaDB" {
		t.Errorf("job %+v", j)
	}
	n := 0
	for _, c := range ag.calls {
		if c == agentproto.OpStackInstall {
			n++
		}
	}
	if n != want {
		t.Errorf("%d install calls, want %d", n, want)
	}
}

func TestPreflight(t *testing.T) {
	_, ag, _ := newService(t)
	a := NewACME(ACMEConfig{})
	a.lookup = func(_ context.Context, h string) ([]string, error) {
		if h == "nodns.example.com" {
			return nil, errors.New("no such host")
		}
		return []string{"203.0.113.7"}, nil
	}
	a.probe = func(_ context.Context, url string) (string, error) {
		if strings.Contains(url, "elsewhere.example.com") {
			return "", errors.New("HTTP 404")
		}
		tok := url[strings.LastIndex(url, "/")+1:]
		ag.mu.Lock()
		defer ag.mu.Unlock()
		return ag.challenge[tok], nil
	}
	ok, failed := a.Preflight(context.Background(), ag, []string{"example.com", "nodns.example.com", "elsewhere.example.com"})
	if strings.Join(ok, ",") != "example.com" {
		t.Errorf("ok = %v", ok)
	}
	if !strings.Contains(failed["nodns.example.com"], "no DNS record") || !strings.Contains(failed["elsewhere.example.com"], "203.0.113.7") {
		t.Errorf("failed = %v", failed)
	}
	if len(ag.challenge) != 0 {
		t.Error("check token left behind")
	}
}

func TestIssueCertRequiresACME(t *testing.T) {
	svc, _, r := newService(t)
	site, _, _ := svc.Create(context.Background(), CreateRequest{Domain: "a.com", Kind: "static", WWW: "apex"}, 1)
	r.Wait()
	if _, err := svc.IssueCert(context.Background(), site.ID, 1); err == nil {
		t.Error("issued without ACME configured")
	}
}

func TestCreateThatCannotStartLeavesNothing(t *testing.T) {
	svc, _, r := newService(t)
	ctx := context.Background()
	release := make(chan struct{})
	if _, err := r.Submit(ctx, "test", "site:examplecom", "Hold the slot", 0, []jobs.Step{{Name: "wait", Run: func(context.Context, *jobs.Progress) error {
		<-release
		return nil
	}}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Create(ctx, CreateRequest{Domain: "example.com", Kind: "static", WWW: "apex"}, 1); !errors.Is(err, jobs.ErrBusy) {
		t.Fatalf("create while the slot is held: %v", err)
	}
	close(release)
	r.Wait()
	list, _ := svc.List(ctx)
	if len(list) != 0 {
		t.Fatalf("a site was left behind: %+v", list)
	}
	if _, _, err := svc.Create(ctx, CreateRequest{Domain: "example.com", Kind: "static", WWW: "apex"}, 1); err != nil {
		t.Fatalf("second try: %v", err)
	}
	r.Wait()
}

func TestUpdateExtendsCertificate(t *testing.T) {
	svc, _, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "example.com", Kind: "static", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	setCert := func(source string) {
		if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET ssl_state = 'active', ssl_expires = ?, ssl_hosts = 'example.com www.example.com', ssl_source = ? WHERE id = ?`,
			svc.now().Add(60*24*time.Hour).Unix(), source, site.ID); err != nil {
			t.Fatal(err)
		}
	}
	setCert(SourceLetsEncrypt)
	cur, _ := svc.Get(ctx, site.ID)
	if len(uncovered(cur)) != 0 {
		t.Fatalf("names uncovered before any change: %v", uncovered(cur))
	}
	_, job, err := svc.Update(ctx, site.ID, UpdateRequest{WWW: "apex", Aliases: []string{"shop.example.net"}, ForceHTTPS: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if !slices.Contains(job.Steps, "Extend the certificate to the new names") {
		t.Fatalf("no certificate step: %v", job.Steps)
	}
	cur, _ = svc.Get(ctx, site.ID)
	if got := uncovered(cur); len(got) != 1 || got[0] != "shop.example.net" {
		t.Fatalf("uncovered: %v", got)
	}
	_, job, _ = svc.Update(ctx, site.ID, UpdateRequest{WWW: "apex", Aliases: []string{}, ForceHTTPS: true}, 1)
	r.Wait()
	if slices.Contains(job.Steps, "Extend the certificate to the new names") {
		t.Fatalf("certificate step without new names: %v", job.Steps)
	}
	setCert(SourceCustom)
	_, job, _ = svc.Update(ctx, site.ID, UpdateRequest{WWW: "apex", Aliases: []string{"shop.example.net"}, ForceHTTPS: true}, 1)
	r.Wait()
	if slices.Contains(job.Steps, "Extend the certificate to the new names") {
		t.Fatalf("a custom certificate would be replaced: %v", job.Steps)
	}
}

func TestSitesNeverGetTheAgentsOwnLoginNames(t *testing.T) {
	svc, _, r := newService(t)
	ctx := context.Background()
	for domain, want := range map[string]string{"sk.pimp": "skpimp2", "skp.pma": "skppma2", "skpimp.com": "skpimpcom"} {
		site, _, err := svc.Create(ctx, CreateRequest{Domain: domain, Kind: "static", WWW: "off"}, 1)
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		if site.Slug != want {
			t.Errorf("%s got site id %s, want %s", domain, site.Slug, want)
		}
	}
}

func TestUpdateWebFolder(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "laravel.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	folder := func(f string) *string { return &f }
	req := UpdateRequest{PHP: "8.3", WWW: "apex", WebFolder: folder("public")}
	if upd, _, err := svc.Update(ctx, site.ID, req, 1); err != nil || upd.WebFolder != "public" {
		t.Fatalf("set: %+v %v", upd, err)
	}
	r.Wait()
	if last := ag.specs[len(ag.specs)-1]; last.WebFolder != "public" {
		t.Errorf("applied %+v", last)
	}
	req.WebFolder = nil
	if _, _, err := svc.Update(ctx, site.ID, req, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if got, _ := svc.Get(ctx, site.ID); got.WebFolder != "public" {
		t.Errorf("an update without a web folder changed it to %q", got.WebFolder)
	}
	for _, bad := range []string{"../other", "/etc", "a/b/c/d"} {
		req.WebFolder = folder(bad)
		if _, _, err := svc.Update(ctx, site.ID, req, 1); err == nil {
			t.Errorf("web folder %q accepted", bad)
		}
	}
	req.WebFolder = folder("")
	if upd, _, err := svc.Update(ctx, site.ID, req, 1); err != nil || upd.WebFolder != "" {
		t.Fatalf("clear: %+v %v", upd, err)
	}
	r.Wait()
	if got, _ := svc.Get(ctx, site.ID); got.WebFolder != "" {
		t.Errorf("cleared web folder still %q", got.WebFolder)
	}

	app, _, err := svc.Create(ctx, CreateRequest{Domain: "api.com", Kind: "node", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if _, _, err := svc.Update(ctx, app.ID, UpdateRequest{WWW: "apex", WebFolder: folder("public")}, 1); err == nil {
		t.Error("an app site took a web folder")
	}
}
