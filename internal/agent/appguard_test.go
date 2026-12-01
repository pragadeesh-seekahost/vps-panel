package agent

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func TestAppGuardSync(t *testing.T) {
	w, sys := newTestStack(t)
	ctx := context.Background()

	// A server without apps gets no guard and runs nothing.
	if changed, err := w.syncAppGuard(ctx); err != nil || changed || len(sys.cmds) != 0 || exists(w, stack.AppGuardFile) {
		t.Fatalf("no apps: %v %v %v", changed, err, sys.cmds)
	}

	addApp := func(slug string, port int) {
		t.Helper()
		sys.users[stack.SystemUser(slug)] = true
		unit, err := stack.RenderAppUnit(agentproto.SiteSpec{Slug: slug, Domain: slug + ".example.com", Kind: "python", WWW: "off",
			App: &agentproto.AppSpec{Command: "python app.py", Port: port, MemoryMB: 256}}, w.host())
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(t, w.path(stack.AppUnitFile(slug)), string(unit))
	}
	addApp("shop", 20002)
	addApp("blog", 20005)
	if changed, err := w.syncAppGuard(ctx); err != nil || !changed {
		t.Fatalf("two apps: %v %v", changed, err)
	}
	rules, _ := os.ReadFile(w.path(stack.AppGuardFile))
	for _, port := range []string{"20002", "20005"} {
		if !strings.Contains(string(rules), "tcp sport "+port+" meta skuid != ") || !strings.Contains(string(rules), "tcp dport "+port+" meta skuid != { 0, 33, ") {
			t.Fatalf("port %s not guarded:\n%s", port, rules)
		}
	}
	if fi, err := os.Stat(w.path(stack.AppGuardFile)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("rules file: %v %v", fi, err)
	}
	unit, _ := os.ReadFile(w.path(stack.AppGuardUnitFile()))
	if !strings.Contains(string(unit), "ExecStart=/usr/sbin/nft -f "+stack.AppGuardFile) || !strings.Contains(string(unit), "Before=network-pre.target") {
		t.Fatalf("boot unit:\n%s", unit)
	}
	if !sys.ran("/usr/sbin/nft -f "+w.path(stack.AppGuardFile)) || !sys.ran("systemctl enable --now skpanel-app-guard.service") {
		t.Fatalf("not loaded or not enabled at boot: %v", sys.cmds)
	}

	// Loaded again every time (a rule set flushed by hand comes back).
	sys.cmds = nil
	sys.out["systemctl is-enabled"] = "enabled\n"
	if changed, err := w.syncAppGuard(ctx); err != nil || changed || !sys.ran("/usr/sbin/nft -f") {
		t.Fatalf("unchanged: %v %v %v", changed, err, sys.cmds)
	}

	// A removed app's rules go.
	if err := os.Remove(w.path(stack.AppUnitFile("blog"))); err != nil {
		t.Fatal(err)
	}
	if _, err := w.syncAppGuard(ctx); err != nil {
		t.Fatal(err)
	}
	rules, _ = os.ReadFile(w.path(stack.AppGuardFile))
	if strings.Contains(string(rules), "20005") || !strings.Contains(string(rules), "20002") {
		t.Fatalf("after removing an app:\n%s", rules)
	}

	// nft refuses the rules: the file on disk stays as loaded before.
	before := rules
	addApp("docs", 20009)
	sys.fail["/usr/sbin/nft"] = "Error: syntax error"
	if _, err := w.syncAppGuard(ctx); err == nil || !strings.Contains(err.Error(), "loading the app port guard") {
		t.Fatalf("nft failure not reported: %v", err)
	}
	if rules, _ = os.ReadFile(w.path(stack.AppGuardFile)); string(rules) != string(before) {
		t.Fatalf("rules file not rolled back:\n%s", rules)
	}
	delete(sys.fail, "/usr/sbin/nft")

	// A site whose user is gone: the others are still guarded, and it is reported.
	delete(sys.users, stack.SystemUser("docs"))
	_, err := w.syncAppGuard(ctx)
	var ae *agentproto.Error
	if err == nil || !errors.As(err, &ae) {
		t.Fatalf("missing site user not reported: %v", err)
	}
	if rules, _ = os.ReadFile(w.path(stack.AppGuardFile)); !strings.Contains(string(rules), "20002") {
		t.Fatalf("other apps lost their guard:\n%s", rules)
	}

	// Without nftables the guard cannot load: said plainly.
	if err := os.Remove(w.path(stack.NftBinary)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.syncAppGuard(ctx); err == nil || !strings.Contains(err.Error(), "needs nftables") {
		t.Fatalf("missing nft: %v", err)
	}
}
