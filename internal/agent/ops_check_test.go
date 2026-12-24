package agent

import (
	"context"
	"os"
	"slices"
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
	fakeComposer(t, w, "9.0.0")
	fs.out["dpkg-query"] = dpkgInstalled(append(testOS.PHP.Packages("8.3"), testOS.PHP.Packages("8.1")...)...)
	const (
		nginx    = "Web server (Nginx) shared settings"
		ext      = "PHP extensions"
		composer = "Composer for website terminals and cron jobs"
		restart  = "Automatic restart of the web server, database, PHP and Fail2ban"
	)
	result := func(res agentproto.ServerRepairResult) map[string]string {
		m := map[string]string{}
		for _, it := range res.Items {
			m[it.Name] = it.Result
		}
		return m
	}
	res := sec.RepairServer(ctx)
	if r := result(res); len(r) != 4 || r[nginx] != agentproto.RepairRepaired || r[ext] != agentproto.RepairOK || r[composer] != agentproto.RepairRepaired || r[restart] != agentproto.RepairRepaired {
		t.Fatalf("first repair: %+v", res)
	}
	if !exists(w, stack.PanelConf) || !fs.ran("systemctl reload-or-restart nginx.service") {
		t.Fatalf("base not written or not reloaded: %v", fs.cmds)
	}
	dropIn := stack.SystemdDir + "/nginx.service.d/" + restartDropIn
	if b, err := os.ReadFile(w.path(dropIn)); err != nil || !strings.Contains(string(b), "Restart=on-failure") || !strings.Contains(string(b), "StartLimitIntervalSec=0") {
		t.Fatalf("restart drop-in: %q %v", b, err)
	}
	if !fs.ran("systemctl daemon-reload") {
		t.Fatalf("systemd not reloaded: %v", fs.cmds)
	}
	fs.cmds = nil
	res = sec.RepairServer(ctx)
	if r := result(res); len(r) != 4 || r[nginx] != agentproto.RepairOK || r[ext] != agentproto.RepairOK || r[composer] != agentproto.RepairOK || r[restart] != agentproto.RepairOK {
		t.Fatalf("second repair: %+v", res)
	}
	if err := os.Remove(w.path(dropIn)); err != nil {
		t.Fatal(err)
	}
	if res := sec.RepairServer(ctx); result(res)[restart] != agentproto.RepairRepaired {
		t.Fatalf("removed drop-in not put back: %+v", res)
	}
	fs.cmds = nil
	sec.RepairServer(ctx)
	for _, c := range fs.cmds {
		if strings.Contains(c, "reload") || strings.Contains(c, "restart") {
			t.Fatalf("nothing changed but %q ran", c)
		}
	}
	mustWrite(t, w.path(stack.PanelConf), "broken")
	if res = sec.RepairServer(ctx); result(res)[nginx] != agentproto.RepairRepaired {
		t.Fatalf("after damage: %+v", res)
	}
}

// dpkgInstalled answers dpkg-query as if these packages were installed.
func dpkgInstalled(pkgs ...string) string {
	var b strings.Builder
	for _, p := range pkgs {
		b.WriteString(p + "|ii |1\n")
	}
	return b.String()
}

// Servers set up before an extension joined the list get it from the repair, and PHP-FPM reloads
// to load it.
func TestRepairAddsMissingPHPExtensions(t *testing.T) {
	w, fs := newTestStack(t)
	sec := &SecurityOps{Stack: w}
	fakeComposer(t, w, "9.0.0")
	have := slices.DeleteFunc(append(testOS.PHP.Packages("8.3"), testOS.PHP.Packages("8.1")...), func(p string) bool {
		return p == "php8.3-pgsql" || p == "php8.3-sqlite3"
	})
	fs.out["dpkg-query"] = dpkgInstalled(have...)
	item := func(res agentproto.ServerRepairResult) agentproto.RepairItem {
		for _, it := range res.Items {
			if it.Name == "PHP extensions" {
				return it
			}
		}
		t.Fatalf("no PHP extensions item: %+v", res)
		return agentproto.RepairItem{}
	}
	if it := item(sec.RepairServer(context.Background())); it.Result != agentproto.RepairRepaired {
		t.Fatalf("missing extensions: %+v", it)
	}
	if !fs.ran("systemd-run") || !slices.ContainsFunc(fs.cmds, func(c string) bool {
		return strings.Contains(c, "apt-get -q -o DPkg::Lock::Timeout=600 -o Acquire::Retries=5 install") && strings.HasSuffix(c, " php8.3-pgsql php8.3-sqlite3")
	}) || !fs.ran("systemctl reload-or-restart php8.3-fpm.service") || fs.ran("systemctl reload-or-restart php8.1-fpm.service") {
		t.Fatalf("commands: %v", fs.cmds)
	}
	fs.out["dpkg-query"] = dpkgInstalled(append(testOS.PHP.Packages("8.3"), testOS.PHP.Packages("8.1")...)...)
	fs.cmds = nil
	if it := item(sec.RepairServer(context.Background())); it.Result != agentproto.RepairOK || fs.ran("systemd-run") {
		t.Fatalf("nothing missing: %+v %v", it, fs.cmds)
	}
}
