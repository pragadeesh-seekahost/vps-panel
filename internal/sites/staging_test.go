package sites

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
)

type stagingAgent struct {
	*fakeAgent
	mu        sync.Mutex
	log       []string
	dbs       map[string][]string
	loaded    map[string]string
	wpArgs    [][]string
	stdin     []string
	config    map[string]string
	uploadErr error
}

const wpConfigSample = `<?php
define( 'DB_NAME', 'acom_wp' );
define( 'DB_USER', "acom_wp" );
define( 'DB_PASSWORD', 'old-pass\'word' );
define( 'DB_HOST', 'localhost' );
$table_prefix = 'wpx_';
`

func (a *stagingAgent) record(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.log = append(a.log, s)
}

func (a *stagingAgent) Call(ctx context.Context, op string, params, result any) error {
	set := func(v any) {
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, result)
	}
	switch op {
	case agentproto.OpDBList:
		p := params.(agentproto.DBSiteParams)
		a.mu.Lock()
		dbs := []agentproto.DBInfo{}
		for _, d := range a.dbs[p.Slug+"/"+p.Engine] {
			dbs = append(dbs, agentproto.DBInfo{Name: d})
		}
		a.mu.Unlock()
		set(agentproto.DBListResult{Installed: true, Running: true, DBs: dbs, Users: []agentproto.DBUser{}})
		return nil
	case agentproto.OpDBCreate:
		p := params.(agentproto.DBNameParams)
		a.mu.Lock()
		a.dbs[p.Slug+"/"+p.Engine] = append(a.dbs[p.Slug+"/"+p.Engine], p.Name)
		a.mu.Unlock()
		a.record("db.create " + p.Engine + " " + p.Name)
		return nil
	case agentproto.OpDBUserApply:
		p := params.(agentproto.DBUserApplyParams)
		a.record(fmt.Sprintf("db.user %s %v pw=%t", p.Name, p.DBs, p.Password != ""))
		return nil
	case agentproto.OpSiteCopy:
		p := params.(agentproto.SiteCopyParams)
		a.record(fmt.Sprintf("copy %s -> %s keep=%v", p.From, p.To, p.Keep))
		set(agentproto.SiteCopyResult{Bytes: 2048})
		return nil
	case agentproto.OpWPRun:
		p := params.(agentproto.WPRunParams)
		a.mu.Lock()
		a.wpArgs = append(a.wpArgs, append([]string{p.Slug}, p.Args...))
		a.stdin = append(a.stdin, p.Stdin)
		a.mu.Unlock()
		res := agentproto.WPRunResult{}
		switch strings.Join(p.Args[:min(3, len(p.Args))], " ") {
		case "option get home":
			res.Output = "https://a.com\n"
		case "option get blog_public":
			res.Output = "1\n"
		}
		a.record("wp " + p.Slug + " " + strings.Join(p.Args, " "))
		set(res)
		return nil
	}
	return a.fakeAgent.Call(ctx, op, params, result)
}

func (a *stagingAgent) Download(_ context.Context, op string, params any, w io.Writer, result any) error {
	if op == agentproto.OpFSRead {
		p := params.(agentproto.FSRequest)
		a.mu.Lock()
		defer a.mu.Unlock()
		cfg, ok := a.config[p.Slug]
		if !ok {
			cfg = wpConfigSample
		}
		*result.(*agentproto.FSResponse) = agentproto.FSResponse{OK: true, Entry: &agentproto.FSEntry{Name: "wp-config.php", ModTime: 42}}
		_, err := io.WriteString(w, cfg)
		return err
	}
	p := params.(agentproto.DBNameParams)
	_, err := io.WriteString(w, "dump of "+p.Name)
	return err
}

func (a *stagingAgent) Upload(_ context.Context, op string, params any, r io.Reader, result any) error {
	if op == agentproto.OpFSWrite {
		p := params.(agentproto.FSRequest)
		b, _ := io.ReadAll(r)
		a.mu.Lock()
		a.config[p.Slug] = string(b)
		a.mu.Unlock()
		a.record(fmt.Sprintf("write %s %s mtime=%d", p.Slug, p.Path, p.ExpectMtime))
		*result.(*agentproto.FSResponse) = agentproto.FSResponse{OK: true}
		return nil
	}
	p := params.(agentproto.DBNameParams)
	a.mu.Lock()
	failed := a.uploadErr
	a.mu.Unlock()
	if failed != nil {
		return failed
	}
	b, _ := io.ReadAll(r)
	a.mu.Lock()
	a.loaded[p.Name] = string(b)
	a.mu.Unlock()
	a.record(op + " " + p.Engine + " " + p.Name)
	return nil
}

func (a *stagingAgent) index(prefix string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.IndexFunc(a.log, func(s string) bool { return strings.HasPrefix(s, prefix) })
}

func (a *stagingAgent) has(s string) bool { return a.index(s) >= 0 }

func newStagingService(t *testing.T) (*Service, *stagingAgent, *jobs.Runner, Site) {
	t.Helper()
	svc, base, r := newService(t)
	ag := &stagingAgent{fakeAgent: base, dbs: map[string][]string{}, loaded: map[string]string{}, config: map[string]string{}}
	svc.agent = ag
	ctx := context.Background()
	live, _, err := svc.Create(ctx, CreateRequest{Domain: "a.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	ag.dbs["acom/"] = []string{"acom_wp", "acom_extra"}
	ag.dbs["acom/postgres"] = []string{"acom_pg"}
	if _, err := svc.db.ExecContext(ctx, `INSERT INTO apps (site_id, kind, admin_user, db_name, db_user, cron_job_id, installed_at) VALUES (?, 'wordpress', 'admin', 'acom_wp', 'acom_wp', 0, 0)`, live.ID); err != nil {
		t.Fatal(err)
	}
	live, _ = svc.Get(ctx, live.ID)
	return svc, ag, r, live
}

func TestCreateStaging(t *testing.T) {
	svc, ag, r, live := newStagingService(t)
	ctx := context.Background()
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET web_folder = 'web' WHERE id = ?`, live.ID); err != nil {
		t.Fatal(err)
	}
	stg, job, err := svc.CreateStaging(ctx, live, StagingRequest{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateSucceeded {
		t.Fatalf("job: %+v", j)
	}
	stg, _ = svc.Get(ctx, stg.ID)
	if stg.Domain != "staging.a.com" || stg.Slug != "stagingacom" || stg.WWW != "off" || stg.StagingOf != live.ID || stg.State != StateActive {
		t.Fatalf("staging site: %+v", stg)
	}
	ag.fakeAgent.mu.Lock()
	spec := ag.specs[len(ag.specs)-1]
	ag.fakeAgent.mu.Unlock()
	if !spec.NoIndex || spec.Slug != "stagingacom" {
		t.Errorf("the copy is not hidden from search engines: %+v", spec)
	}
	if spec.WebFolder != "web" || stg.WebFolder != "web" {
		t.Errorf("the copy does not serve the same web folder: %+v", spec)
	}

	if !ag.has("copy acom -> stagingacom keep=[]") {
		t.Errorf("files not copied:\n%s", strings.Join(ag.log, "\n"))
	}
	for db, want := range map[string]string{"stagingacom_wp": "dump of acom_wp", "stagingacom_extra": "dump of acom_extra", "stagingacom_pg": "dump of acom_pg"} {
		if ag.loaded[db] != want {
			t.Errorf("%s holds %q, want %q", db, ag.loaded[db], want)
		}
	}
	if !ag.has("db.create postgres stagingacom_pg") || !ag.has(agentproto.OpDBImport+" postgres stagingacom_pg") {
		t.Errorf("the PostgreSQL database went to the wrong engine:\n%s", strings.Join(ag.log, "\n"))
	}

	for _, want := range []string{
		"db.user stagingacom_wp [stagingacom_wp] pw=true",
		"write stagingacom public/wp-config.php mtime=42",
		"wp stagingacom search-replace https://a.com http://staging.a.com",
		"wp stagingacom search-replace http://a.com http://staging.a.com",
		"wp stagingacom option update blog_public 0",
	} {
		if !ag.has(want) {
			t.Errorf("missing %q in:\n%s", want, strings.Join(ag.log, "\n"))
		}
	}
	if ag.has("wp acom ") {
		t.Errorf("the live WordPress was changed:\n%s", strings.Join(ag.log, "\n"))
	}
	cfg := ag.config["stagingacom"]
	for _, want := range []string{"define( 'DB_NAME', 'stagingacom_wp' )", "define( 'DB_USER', 'stagingacom_wp' )", "define( 'DB_HOST', 'localhost' );", "$table_prefix = 'wpx_';"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("the copy's wp-config.php lacks %q:\n%s", want, cfg)
		}
	}
	if strings.Contains(cfg, "old-pass") || !regexp.MustCompile(`define\( 'DB_PASSWORD', '[A-Za-z0-9_-]{24}' \)`).MatchString(cfg) {
		t.Errorf("the copy's database password:\n%s", cfg)
	}
	if ag.has("write acom ") {
		t.Error("the live wp-config.php was written")
	}
	app, _ := svc.app(ctx, stg.ID)
	if app == nil || app.DBName != "stagingacom_wp" || app.DBUser != "stagingacom_wp" || app.CronJobID == 0 {
		t.Errorf("the copy's WordPress record: %+v", app)
	}

	if _, _, err := svc.CreateStaging(ctx, live, StagingRequest{Domain: "test.a.com"}, 1); err == nil || !strings.Contains(err.Error(), "already has a staging copy") {
		t.Errorf("second copy: %v", err)
	}
	if _, _, err := svc.CreateStaging(ctx, stg, StagingRequest{}, 1); err == nil {
		t.Error("a staging copy was copied")
	}
	if _, err := svc.Delete(ctx, live.ID, "a.com", 1); err == nil || !strings.Contains(err.Error(), "delete the staging copy first") {
		t.Errorf("delete live: %v", err)
	}
}

func TestCreateStagingRefusesApps(t *testing.T) {
	svc, _, r := newService(t)
	box, _ := secretbox.New(bytes.Repeat([]byte{7}, 32))
	svc.box = box
	ctx := context.Background()
	app, _, err := svc.Create(ctx, CreateRequest{Domain: "app.com", Kind: "node", Node: "24", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	app, _ = svc.Get(ctx, app.ID)
	if _, _, err := svc.CreateStaging(ctx, app, StagingRequest{}, 1); err == nil {
		t.Error("a Node.js app was copied")
	}
}

func TestPushStaging(t *testing.T) {
	svc, ag, r, live := newStagingService(t)
	ctx := context.Background()
	stg, _, err := svc.CreateStaging(ctx, live, StagingRequest{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	stg, _ = svc.Get(ctx, stg.ID)
	if _, err := svc.PushStaging(ctx, live, PushRequest{Files: true}, 1, jobs.Step{}); err == nil {
		t.Error("a live site was pushed")
	}
	if _, err := svc.PushStaging(ctx, stg, PushRequest{}, 1, jobs.Step{}); err == nil {
		t.Error("a push of nothing")
	}

	ag.log = nil
	failing := jobs.Step{Name: "Safety backup", Run: func(context.Context, *jobs.Progress) error { return errors.New("disk full") }}
	job, err := svc.PushStaging(ctx, stg, PushRequest{Files: true, Databases: true}, 1, failing)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateFailed || ag.has(agentproto.OpDBReplace) || ag.has("copy ") {
		t.Fatalf("pushed after a failed safety backup: %+v\n%s", j, strings.Join(ag.log, "\n"))
	}

	ag.log = nil
	safe := jobs.Step{Name: "Safety backup", Run: func(context.Context, *jobs.Progress) error { ag.record("safety"); return nil }}
	job, err = svc.PushStaging(ctx, stg, PushRequest{Files: true, Databases: true}, 1, safe)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	j, _ := r.Get(ctx, job.ID)
	if j.State != jobs.StateSucceeded || j.Target != live.target() {
		t.Fatalf("push: %+v", j)
	}
	log := strings.Join(ag.log, "\n")
	first := ag.index(agentproto.OpDBReplace)
	if s := ag.index("safety"); s < 0 || first < 0 || s > first || ag.index("wp acom option get home") > s {
		t.Fatalf("order (live checked, then safety backup, then the push):\n%s", log)
	}
	for db, want := range map[string]string{"acom_wp": "dump of stagingacom_wp", "acom_extra": "dump of stagingacom_extra", "acom_pg": "dump of stagingacom_pg"} {
		if ag.loaded[db] != want {
			t.Errorf("%s holds %q, want %q", db, ag.loaded[db], want)
		}
	}
	for _, want := range []string{
		agentproto.OpDBReplace + " postgres acom_pg",
		"copy stagingacom -> acom keep=[wp-config.php]",
		"wp acom search-replace https://staging.a.com https://a.com",
		"wp acom search-replace http://staging.a.com https://a.com",
		"wp acom option update blog_public 1",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}

	ag.log = nil
	if _, err := svc.PushStaging(ctx, stg, PushRequest{Files: true}, 1, safe); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if ag.has(agentproto.OpDBReplace) || ag.has("wp acom search-replace") || !ag.has("copy stagingacom -> acom") {
		t.Errorf("files only:\n%s", strings.Join(ag.log, "\n"))
	}
}

func TestPushStagingReportsWhyTheDatabaseCopyStopped(t *testing.T) {
	svc, ag, r, live := newStagingService(t)
	ctx := context.Background()
	stg, _, err := svc.CreateStaging(ctx, live, StagingRequest{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	stg, _ = svc.Get(ctx, stg.ID)
	ag.mu.Lock()
	ag.uploadErr = errors.New("No space left on device")
	ag.mu.Unlock()
	safe := jobs.Step{Name: "Safety backup", Run: func(context.Context, *jobs.Progress) error { return nil }}
	job, err := svc.PushStaging(ctx, stg, PushRequest{Databases: true}, 1, safe)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if j, _ := r.Get(ctx, job.ID); j.State != jobs.StateFailed || !strings.Contains(j.Error, "writing acom_") || !strings.Contains(j.Error, "No space left") {
		t.Fatalf("push onto a full disk: %+v", j)
	}
}

func TestRenameDB(t *testing.T) {
	a, b := Site{Slug: "acom"}, Site{Slug: "stagingacom"}
	if got, ok := renameDB(a, "acom_wp", b); !ok || got != "stagingacom_wp" {
		t.Errorf("renameDB: %q %v", got, ok)
	}
	if _, ok := renameDB(a, "other_wp", b); ok {
		t.Error("another site's database mapped")
	}
	if otherScheme("https://a.com") != "http://a.com" || otherScheme("http://a.com") != "https://a.com" || otherScheme("a.com") != "" {
		t.Error("otherScheme")
	}
}

func TestDeleteStagingDuringPush(t *testing.T) {
	svc, _, r, live := newStagingService(t)
	ctx := context.Background()
	stg, _, err := svc.CreateStaging(ctx, live, StagingRequest{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	stg, _ = svc.Get(ctx, stg.ID)
	release := make(chan struct{})
	hold := jobs.Step{Name: "Safety backup", Run: func(context.Context, *jobs.Progress) error { <-release; return nil }}
	if _, err := svc.PushStaging(ctx, stg, PushRequest{Files: true}, 1, hold); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Delete(ctx, stg.ID, stg.Domain, 1)
	close(release)
	r.Wait()
	if !errors.Is(err, jobs.ErrBusy) {
		t.Fatalf("deleting the staging copy during a push: %v", err)
	}
}

// A screen can send a staging action for a site that another request has just deleted.
func TestStagingOfADeletedSite(t *testing.T) {
	ctx := context.Background()
	svc, _, r, stg := stagingSite(t)
	live, _ := svc.Get(ctx, stg.StagingOf)
	if _, err := svc.Delete(ctx, stg.ID, stg.Domain, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if _, err := svc.PushStaging(ctx, stg, PushRequest{Files: true}, 1, noSafetyBackup); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("push from a deleted staging copy: %v", err)
	}
	if _, err := svc.Delete(ctx, live.ID, live.Domain, 1); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if _, _, err := svc.CreateStaging(ctx, live, StagingRequest{}, 1); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("staging copy of a deleted site: %v", err)
	}
}
