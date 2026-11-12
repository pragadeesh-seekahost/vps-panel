package agent

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func problems(t *testing.T, w *WebStack, s agentproto.SiteSpec) map[string]string {
	t.Helper()
	c, err := w.Check(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range c.Problems {
		out[p.Path] = p.Problem
	}
	return out
}

// A check right after an apply finds nothing: both use the same renderers.
// Hand edits, deleted files, wrong modes and left-over pools are found, and
// an apply puts them right without reloading what did not change.
func TestCheckAndRepair(t *testing.T) {
	w, fs := newTestStack(t)
	ctx := context.Background()
	s := agentproto.SiteSpec{Slug: "examplecom", Domain: "example.com", Kind: "php", PHP: "8.3", WWW: "apex"}
	if p := problems(t, w, s); p[stack.SystemUser("examplecom")] != agentproto.ProblemNoUser || p[stack.VhostFile("examplecom")] != agentproto.ProblemMissing {
		t.Fatalf("before the first apply: %v", p)
	}
	if err := w.Apply(ctx, s); err != nil {
		t.Fatal(err)
	}
	if p := problems(t, w, s); len(p) != 0 {
		t.Fatalf("right after an apply: %v", p)
	}

	// Applying again with nothing changed reloads nothing.
	fs.cmds = nil
	if err := w.Apply(ctx, s); err != nil {
		t.Fatal(err)
	}
	for _, c := range fs.cmds {
		if strings.Contains(c, "reload") || strings.Contains(c, "restart") {
			t.Fatalf("an unchanged apply ran %q", c)
		}
	}
	if !fs.ran("systemctl start nginx.service") || !fs.ran("systemctl start php8.3-fpm.service") {
		t.Fatalf("an unchanged apply did not make sure the services run: %v", fs.cmds)
	}

	// Damage: a hand-edited vhost, a deleted pool, a stray pool for another
	// version, a deleted default site.
	vhost, pool := stack.VhostFile("examplecom"), testOS.PHP.PoolFile("8.3", stack.PoolName("examplecom"))
	stray := testOS.PHP.PoolFile("8.1", stack.PoolName("examplecom"))
	mustWrite(t, w.path(vhost), "# edited by hand\n")
	if err := os.Remove(w.path(pool)); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, w.path(stray), "[old]\n")
	if err := os.Remove(w.path(stack.DefaultSite)); err != nil {
		t.Fatal(err)
	}
	p := problems(t, w, s)
	want := map[string]string{vhost: agentproto.ProblemChanged, pool: agentproto.ProblemMissing, stray: agentproto.ProblemLeftOver, stack.DefaultSite: agentproto.ProblemMissing}
	for path, problem := range want {
		if p[path] != problem {
			t.Errorf("%s: %q, want %q (all: %v)", path, p[path], problem, p)
		}
	}
	if len(p) != len(want) {
		t.Errorf("unexpected problems: %v", p)
	}

	// The repair is an apply: everything is right again, and only what
	// changed is reloaded.
	fs.cmds = nil
	if err := w.Apply(ctx, s); err != nil {
		t.Fatal(err)
	}
	if p := problems(t, w, s); len(p) != 0 {
		t.Fatalf("after the repair: %v", p)
	}
	if !fs.ran("systemctl reload-or-restart php8.3-fpm.service") || !fs.ran("systemctl reload-or-restart nginx.service") {
		t.Fatalf("repair did not reload: %v", fs.cmds)
	}

	// HTTPS without its certificate cannot be repaired from settings.
	tls := s
	tls.TLS = true
	if p := problems(t, w, tls); p[stack.CertFile("examplecom")] != agentproto.ProblemNoCert {
		t.Fatalf("missing certificate: %v", p)
	}
}

func TestRepairServer(t *testing.T) {
	w, fs := newTestStack(t)
	sec := &SecurityOps{Stack: w}
	ctx := context.Background()
	res := sec.RepairServer(ctx)
	if len(res.Items) != 2 || res.Items[0].Result != agentproto.RepairRepaired || res.Items[1].Result != agentproto.RepairRepaired {
		t.Fatalf("first repair: %+v", res)
	}
	if !exists(w, stack.PanelConf) || !fs.ran("systemctl reload-or-restart nginx.service") {
		t.Fatalf("base not written or not reloaded: %v", fs.cmds)
	}
	// Nginx restarts by itself after a failure (a full disk at boot).
	dropIn := stack.SystemdDir + "/nginx.service.d/" + restartDropIn
	if b, err := os.ReadFile(w.path(dropIn)); err != nil || !strings.Contains(string(b), "Restart=on-failure") || !strings.Contains(string(b), "StartLimitIntervalSec=0") {
		t.Fatalf("restart drop-in: %q %v", b, err)
	}
	if !fs.ran("systemctl daemon-reload") {
		t.Fatalf("systemd not reloaded: %v", fs.cmds)
	}
	fs.cmds = nil
	res = sec.RepairServer(ctx)
	if len(res.Items) != 2 || res.Items[0].Result != agentproto.RepairOK || res.Items[1].Result != agentproto.RepairOK {
		t.Fatalf("second repair: %+v", res)
	}
	if err := os.Remove(w.path(dropIn)); err != nil {
		t.Fatal(err)
	}
	if res := sec.RepairServer(ctx); res.Items[1].Result != agentproto.RepairRepaired {
		t.Fatalf("removed drop-in not put back: %+v", res)
	}
	fs.cmds = nil
	res = sec.RepairServer(ctx)
	for _, c := range fs.cmds {
		if strings.Contains(c, "reload") || strings.Contains(c, "restart") {
			t.Fatalf("nothing changed but %q ran", c)
		}
	}
	// A broken shared file is put back.
	mustWrite(t, w.path(stack.PanelConf), "broken")
	if res = sec.RepairServer(ctx); res.Items[0].Result != agentproto.RepairRepaired {
		t.Fatalf("after damage: %+v", res)
	}
}
