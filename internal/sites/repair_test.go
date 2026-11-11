package sites

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

func calls(ag *fakeAgent, op string) int {
	ag.mu.Lock()
	defer ag.mu.Unlock()
	n := 0
	for _, c := range ag.calls {
		if c == op {
			n++
		}
	}
	return n
}

func TestRepairSite(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	site, _, err := svc.Create(ctx, CreateRequest{Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	svc.setState(ctx, site.ID, StateError)
	ag.checks = [][]agentproto.ConfigProblem{{{Path: "/etc/nginx/skpanel/sites/examplecom.conf", Problem: agentproto.ProblemChanged}}}
	before := calls(ag, agentproto.OpSiteApply)
	job, err := svc.RepairSite(ctx, site.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	j, _ := r.Get(ctx, job.ID)
	if j.State != jobs.StateSucceeded || !strings.Contains(j.Log, "examplecom.conf was changed outside the panel") || !strings.Contains(j.Log, "Put back.") {
		t.Fatalf("job %s: %s\n%s", j.State, j.Error, j.Log)
	}
	if calls(ag, agentproto.OpSiteApply) != before+1 || calls(ag, agentproto.OpCronSet) == 0 || calls(ag, agentproto.OpSSHApply) == 0 {
		t.Fatalf("calls: %v", ag.calls)
	}
	if got, _ := svc.Get(ctx, site.ID); got.State != StateActive {
		t.Fatalf("state after a repair: %s", got.State)
	}

	// A missing certificate is reported, not papered over.
	ag.checks = [][]agentproto.ConfigProblem{{{Path: "/etc/ssl/skpanel/examplecom/fullchain.pem", Problem: agentproto.ProblemNoCert}}}
	job, _ = svc.RepairSite(ctx, site.ID, 1)
	r.Wait()
	if j, _ = r.Get(ctx, job.ID); j.State != jobs.StateFailed || !strings.Contains(j.Error, "issue or upload the certificate again") {
		t.Fatalf("missing certificate: %s %s", j.State, j.Error)
	}

	// Problems left after the apply fail the repair with what is left.
	ag.checks = [][]agentproto.ConfigProblem{
		{{Path: "/x", Problem: agentproto.ProblemChanged}},
		{{Path: "/x", Problem: agentproto.ProblemChanged}},
	}
	job, _ = svc.RepairSite(ctx, site.ID, 1)
	r.Wait()
	if j, _ = r.Get(ctx, job.ID); j.State != jobs.StateFailed || !strings.Contains(j.Error, "still different after the repair: /x was changed") {
		t.Fatalf("unrepairable: %s %s", j.State, j.Error)
	}
}

func TestRepairAllAndAfterUpdate(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	for _, d := range []string{"a.example.com", "b.example.com"} {
		if _, _, err := svc.Create(ctx, CreateRequest{Domain: d, Kind: "static", WWW: "off"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	r.Wait()

	// Nothing installed yet: the version is recorded, nothing repaired.
	if err := svc.RepairAfterUpdate(ctx, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if calls(ag, agentproto.OpServerRepair) != 0 {
		t.Fatal("repaired before the web server was set up")
	}

	ag.stack.Configured = true
	if err := svc.RepairAfterUpdate(ctx, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if calls(ag, agentproto.OpServerRepair) != 0 {
		t.Fatal("repaired twice for the same version")
	}

	// A new version repairs the server and every site, once.
	applies := calls(ag, agentproto.OpSiteApply)
	if err := svc.RepairAfterUpdate(ctx, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if calls(ag, agentproto.OpServerRepair) != 1 || calls(ag, agentproto.OpSiteApply) != applies+2 {
		t.Fatalf("repair after update: %v", ag.calls)
	}
	list, _ := r.ListKind(ctx, "repair.all", 5)
	if len(list) != 1 || list[0].State != jobs.StateSucceeded || !strings.Contains(list[0].Title, "after the update to 1.3.0") ||
		!strings.Contains(list[0].Log, "Web server (Nginx) shared settings: put back") {
		t.Fatalf("job: %+v", list)
	}
	if err := svc.RepairAfterUpdate(ctx, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if calls(ag, agentproto.OpServerRepair) != 1 {
		t.Fatal("repeated after the same update")
	}

	// One failing site does not stop the others; the job names it.
	ag.fail[agentproto.OpCronSet] = &agentproto.Error{Code: agentproto.CodeInternal, Message: "crontab broke"}
	job, err := svc.RepairAll(ctx, 1, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	j, _ := r.Get(ctx, job.ID)
	if j.State != jobs.StateFailed || !strings.Contains(j.Error, "a.example.com") || !strings.Contains(j.Error, "b.example.com") ||
		!slices.Contains(j.Steps, "Repair b.example.com") {
		t.Fatalf("partial failure: %s %s %v", j.State, j.Error, j.Steps)
	}

	// Development builds never repair by themselves.
	if err := svc.RepairAfterUpdate(ctx, "0.0.0-dev"); err != nil {
		t.Fatal(err)
	}
}

func TestRepairInterrupted(t *testing.T) {
	svc, ag, r := newService(t)
	ctx := context.Background()
	shop, _, _ := svc.Create(ctx, CreateRequest{Domain: "shop.example", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	gone, _, _ := svc.Create(ctx, CreateRequest{Domain: "gone.example", Kind: "php", PHP: "8.3", WWW: "apex"}, 1)
	r.Wait()
	// A crash cut off a change to shop and the deletion of gone; the panel
	// starts again.
	for _, q := range []string{
		`INSERT INTO jobs (id, kind, target, title, state, steps, created_at) VALUES ('a', 'site.update', 'site:` + shop.Slug + `', 'x', 'running', '[]', 1)`,
		`INSERT INTO jobs (id, kind, target, title, state, steps, created_at) VALUES ('b', 'site.delete', 'site:` + gone.Slug + `', 'x', 'running', '[]', 1)`,
		`UPDATE sites SET state = 'deleting' WHERE id = ` + strconv.FormatInt(gone.ID, 10),
	} {
		if _, err := svc.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	cut, err := r.Recover(ctx)
	if err != nil || len(cut) != 2 {
		t.Fatalf("recover: %v %d", err, len(cut))
	}
	if err := svc.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	before := calls(ag, agentproto.OpSiteApply)
	if err := svc.RepairInterrupted(ctx, cut); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	if n := calls(ag, agentproto.OpSiteApply) - before; n != 1 {
		t.Fatalf("site applies after the restart: %d, want 1 (shop only)", n)
	}
	ag.mu.Lock()
	last := ag.specs[len(ag.specs)-1].Slug
	ag.mu.Unlock()
	if last != shop.Slug {
		t.Fatalf("repaired %s, want %s", last, shop.Slug)
	}
	if s, _ := svc.Get(ctx, shop.ID); s.State != StateActive {
		t.Fatalf("shop after repair: %s", s.State)
	}
	// The cut-off deletion is not undone: gone waits in error to be deleted again.
	if s, _ := svc.Get(ctx, gone.ID); s.State != StateError {
		t.Fatalf("gone after restart: %s", s.State)
	}
}
