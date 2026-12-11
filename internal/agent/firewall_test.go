package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestParseUFWRule(t *testing.T) {
	cases := []struct {
		in   string
		want agentproto.FirewallRule
	}{
		{"allow 22/tcp", agentproto.FirewallRule{Action: "allow", Direction: "in", Port: "22", Proto: "tcp", From: "any", Supported: true}},
		{"allow 80", agentproto.FirewallRule{Action: "allow", Direction: "in", Port: "80", Proto: "any", From: "any", Supported: true}},
		{"limit 22/tcp comment 'skpanel: SSH'", agentproto.FirewallRule{Action: "limit", Direction: "in", Port: "22", Proto: "tcp", From: "any", Comment: "skpanel: SSH", Supported: true}},
		{"allow OpenSSH", agentproto.FirewallRule{Action: "allow", Direction: "in", Proto: "any", From: "any", App: "OpenSSH", Supported: true}},
		{"allow from 203.0.113.0/24 to any port 3306 proto tcp comment 'db'", agentproto.FirewallRule{Action: "allow", Direction: "in", Port: "3306", Proto: "tcp", From: "203.0.113.0/24", Comment: "db", Supported: true}},
		{"deny from 198.51.100.7", agentproto.FirewallRule{Action: "deny", Direction: "in", Proto: "any", From: "198.51.100.7", Supported: true}},
		{"allow 1000:2000/udp", agentproto.FirewallRule{Action: "allow", Direction: "in", Port: "1000:2000", Proto: "udp", From: "any", Supported: true}},
		{"deny out 25/tcp", agentproto.FirewallRule{Action: "deny", Direction: "out", Port: "25", Proto: "tcp", From: "any", Supported: true}},
		{"allow in on eth0 to any port 80", agentproto.FirewallRule{Action: "allow", Direction: "in", Port: "80", Proto: "any", From: "any", Supported: false}},
		{"route allow in on eth1 out on eth2", agentproto.FirewallRule{Direction: "in", Proto: "any", From: "any", Supported: false}},
	}
	for _, c := range cases {
		c.want.ID = c.in
		if got := parseUFWRule(c.in); got != c.want {
			t.Errorf("parseUFWRule(%q)\n got %+v\nwant %+v", c.in, got, c.want)
		}
	}
}

func TestOpenToAndProtects(t *testing.T) {
	rules := []agentproto.FirewallRule{
		parseUFWRule("allow from 203.0.113.9 to any port 22 proto tcp"),
		parseUFWRule("limit 22/tcp"),
		parseUFWRule("allow 8000:9000/tcp"),
		parseUFWRule("allow 443/tcp"),
	}
	if openTo(rules[0], 22) || !openTo(rules[1], 22) || !openTo(rules[2], 8443) || openTo(rules[3], 8443) {
		t.Fatal("openTo")
	}
	markProtecting(rules, 22, "ssh")
	markProtecting(rules, 8443, "panel")
	if rules[1].Protects != "ssh" || rules[2].Protects != "panel" || rules[0].Protects != "" || rules[3].Protects != "" {
		t.Fatalf("protects: %+v", rules)
	}
	two := []agentproto.FirewallRule{parseUFWRule("allow 22/tcp"), parseUFWRule("allow OpenSSH")}
	markProtecting(two, 22, "ssh")
	if two[0].Protects != "" || two[1].Protects != "" {
		t.Fatalf("protects with two rules: %+v", two)
	}
}

func TestValidRuleSpec(t *testing.T) {
	ok := []agentproto.FirewallRuleSpec{
		{Action: "allow", Port: "80", Proto: "tcp", From: "any"},
		{Action: "allow", Port: "3306", Proto: "tcp", From: "203.0.113.0/24", Comment: "office (db)"},
		{Action: "deny", Proto: "any", From: "198.51.100.7"},
		{Action: "limit", Port: "22", Proto: "tcp", From: "any"},
		{Action: "allow", Port: "6000:6010", Proto: "udp", From: "2001:db8::/32"},
	}
	for _, r := range ok {
		if err := validRuleSpec(r); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
	}
	bad := []agentproto.FirewallRuleSpec{
		{Action: "accept", Port: "80", Proto: "tcp", From: "any"},
		{Action: "allow", Port: "0", Proto: "tcp", From: "any"},
		{Action: "allow", Port: "70000", Proto: "tcp", From: "any"},
		{Action: "allow", Port: "2000:1000", Proto: "tcp", From: "any"},
		{Action: "allow", Port: "1000:2000", Proto: "any", From: "any"},
		{Action: "allow", Proto: "tcp", From: "any"},
		{Action: "allow", Proto: "any", From: "any"},
		{Action: "allow", Port: "80", Proto: "tcp", From: "evil; rm -rf /"},
		{Action: "allow", Port: "80", Proto: "tcp", From: "any", Comment: "it's"},
		{Action: "limit", Proto: "any", From: "203.0.113.1"},
		{Action: "deny", Proto: "any", From: "fe80::1%eth0"},
	}
	for _, r := range bad {
		if validRuleSpec(r) == nil {
			t.Errorf("%+v: accepted", r)
		}
	}
	got := strings.Join(ufwArgs(agentproto.FirewallRuleSpec{Action: "allow", Port: "22", Proto: "tcp", From: "any", Comment: "skpanel: SSH"}), "|")
	if got != "allow|proto|tcp|from|any|to|any|port|22|comment|skpanel: SSH" {
		t.Fatal(got)
	}
}

type fakeUFW struct {
	root string
	mu   sync.Mutex
	cmds []string
}

func (f *fakeUFW) rules() []string {
	b, _ := os.ReadFile(filepath.Join(f.root, "etc/ufw/user.rules"))
	var r []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l != "" {
			r = append(r, l)
		}
	}
	return r
}

func (f *fakeUFW) setRules(r []string) {
	_ = os.WriteFile(filepath.Join(f.root, "etc/ufw/user.rules"), []byte(strings.Join(r, "\n")+"\n"), 0o640)
}

func (f *fakeUFW) active() bool {
	b, _ := os.ReadFile(filepath.Join(f.root, "etc/ufw/ufw.conf"))
	return strings.Contains(string(b), "ENABLED=yes")
}

func (f *fakeUFW) setActive(on bool) {
	v := "no"
	if on {
		v = "yes"
	}
	_ = os.WriteFile(filepath.Join(f.root, "etc/ufw/ufw.conf"), []byte("ENABLED="+v+"\n"), 0o644)
}

func (f *fakeUFW) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmds = append(f.cmds, name+" "+strings.Join(args, " "))
	if name != "ufw" {
		return nil, errors.New("not available")
	}
	switch {
	case slices.Equal(args, []string{"status"}):
		if f.active() {
			return []byte("Status: active\n"), nil
		}
		return []byte("Status: inactive\n"), nil
	case slices.Equal(args, []string{"show", "added"}):
		out := "Added user rules (see 'ufw status' for running firewall):\n"
		for _, r := range f.rules() {
			out += "ufw " + r + "\n"
		}
		return []byte(out), nil
	case slices.Equal(args, []string{"--force", "enable"}):
		f.setActive(true)
	case slices.Equal(args, []string{"disable"}):
		f.setActive(false)
	case slices.Equal(args, []string{"reload"}):
	case len(args) > 2 && args[0] == "--force" && args[1] == "delete":
		want := strings.Join(args[2:], " ")
		var keep []string
		for _, r := range f.rules() {
			w := splitUFW(r)
			if i := slices.Index(w, "comment"); i >= 0 {
				w = w[:i]
			}
			if strings.Join(w, " ") != want {
				keep = append(keep, r)
			}
		}
		f.setRules(keep)
	default:
		prepend := args[0] == "prepend"
		if prepend {
			args = args[1:]
		}
		spec := map[string]string{"action": args[0]}
		for i := 1; i+1 < len(args); i += 2 {
			spec[args[i]] = args[i+1]
		}
		rule := spec["action"] + " " + spec["port"] + "/" + spec["proto"]
		if spec["from"] != "any" {
			rule = spec["action"] + " from " + spec["from"]
			if spec["port"] != "" {
				rule += " to any port " + spec["port"] + " proto " + spec["proto"]
			}
		}
		if c := spec["comment"]; c != "" {
			rule += " comment '" + c + "'"
		}
		if prepend {
			// Real ufw keeps a rule for the same traffic in place when asked to put another one first.
			n := parseUFWRule(rule)
			for _, have := range f.rules() {
				h := parseUFWRule(have)
				if h.Port == n.Port && h.Proto == n.Proto && h.From == n.From {
					return []byte("Skipping inserting existing rule\n"), nil
				}
			}
			f.setRules(append([]string{rule}, f.rules()...))
		} else {
			f.setRules(append(f.rules(), rule))
		}
	}
	return nil, nil
}

func newFirewallTest(t *testing.T) (*SecurityOps, *fakeUFW) {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"usr/sbin", "etc/ufw", "etc/default", "var/lib/skpanel"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(root, ufwBin), nil, 0o755)
	_ = os.WriteFile(filepath.Join(root, "etc/default/ufw"), []byte("IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\nDEFAULT_OUTPUT_POLICY=\"ACCEPT\"\n"), 0o644)
	f := &fakeUFW{root: root}
	f.setActive(false)
	f.setRules(nil)
	sec := &SecurityOps{Stack: &WebStack{OS: testOS, Root: root, Run: f.run}, PanelPort: 8443, StateDir: "/var/lib/skpanel", ConfirmWindow: 150 * time.Millisecond}
	return sec, f
}

func TestFirewallEnableRevertsUnlessConfirmed(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "allow", Port: "3306", Proto: "tcp", From: "203.0.113.0/24"}}); err != nil {
		t.Fatal(err)
	}
	st, err := sec.FirewallStatus(ctx)
	if err != nil || st.Active || len(st.Rules) != 1 || st.DefaultIncoming != "deny" || st.DefaultOutgoing != "allow" {
		t.Fatalf("status %+v %v", st, err)
	}

	res, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Added, []string{"22/tcp", "8443/tcp"}) || res.Pending == nil || !f.active() {
		t.Fatalf("enable: %+v active=%v", res, f.active())
	}
	st, _ = sec.FirewallStatus(ctx)
	if st.Pending == nil || len(st.Rules) != 3 || st.Rules[1].Protects != "ssh" || st.Rules[2].Protects != "panel" {
		t.Fatalf("after enable: %+v", st)
	}
	var ae *agentproto.Error
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: st.Rules[1].ID, Force: true}); !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
		t.Fatalf("risky change while one is pending: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for f.active() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if f.active() || len(f.rules()) != 1 {
		t.Fatalf("not reverted: active=%v rules=%v", f.active(), f.rules())
	}
	if st, _ := sec.FirewallStatus(ctx); st.Pending != nil {
		t.Fatal("pending after revert")
	}
	if err := sec.FirewallConfirm(res.Pending.ID); err == nil {
		t.Fatal("confirmed a reverted change")
	}

	res, err = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.FirewallConfirm(res.Pending.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if !f.active() || len(f.rules()) != 3 {
		t.Fatalf("confirmed change undone: active=%v rules=%v", f.active(), f.rules())
	}
	if _, err := os.Stat(filepath.Join(sec.Stack.Root, "var/lib/skpanel", fwPendingFile)); !os.IsNotExist(err) {
		t.Fatal("pending file left behind")
	}
}

func TestFirewallDeleteProtectedRule(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	res, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	if err != nil {
		t.Fatal(err)
	}
	_ = sec.FirewallConfirm(res.Pending.ID)
	ssh := "allow 22/tcp comment 'skpanel: SSH'"
	var ae *agentproto.Error
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: ssh}); !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
		t.Fatalf("deleting the SSH rule without force: %v", err)
	}
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: "allow 9/tcp"}); !errors.As(err, &ae) || ae.Code != agentproto.CodeNotFound {
		t.Fatalf("deleting a missing rule: %v", err)
	}
	res, err = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: ssh, Force: true})
	if err != nil || res.Pending == nil {
		t.Fatalf("forced delete: %+v %v", res, err)
	}
	if slices.Contains(f.rules(), ssh) {
		t.Fatal("rule not deleted")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !slices.Contains(f.rules(), ssh) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !slices.Contains(f.rules(), ssh) || !f.active() {
		t.Fatalf("SSH rule not restored: %v active=%v", f.rules(), f.active())
	}
	_, _ = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "allow", Port: "8080", Proto: "tcp", From: "any"}})
	res, err = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: "allow 8080/tcp"})
	if err != nil || res.Pending != nil || slices.Contains(f.rules(), "allow 8080/tcp") {
		t.Fatalf("plain delete: %+v %v %v", res, err, f.rules())
	}
}

// ufw uses the first rule that matches, so a block placed after "allow 22/tcp" would never block SSH.
func TestFirewallBlockComesFirstAndUndoesItself(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	block := agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "deny", Proto: "any", From: "203.0.113.7"}}
	res, err := sec.FirewallChange(ctx, block)
	if err != nil || res.Pending != nil || f.rules()[0] != "deny from 203.0.113.7" {
		t.Fatalf("block while off: %+v %v %v", res, err, f.rules())
	}
	_, _ = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: "deny from 203.0.113.7"})
	res, _ = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	_ = sec.FirewallConfirm(res.Pending.ID)

	res, err = sec.FirewallChange(ctx, block)
	if err != nil || res.Pending == nil || f.rules()[0] != "deny from 203.0.113.7" || len(f.rules()) != 3 {
		t.Fatalf("block: %+v %v %v", res, err, f.rules())
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(f.rules()) != 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if len(f.rules()) != 2 || !f.active() {
		t.Fatalf("unconfirmed block not undone: %v active=%v", f.rules(), f.active())
	}
	res, err = sec.FirewallChange(ctx, block)
	if err != nil || sec.FirewallConfirm(res.Pending.ID) != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if f.rules()[0] != "deny from 203.0.113.7" {
		t.Fatalf("confirmed block undone: %v", f.rules())
	}
}

func TestFirewallChangesWaitForPendingOne(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	sec.ConfirmWindow = time.Hour
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"}); err != nil {
		t.Fatal(err)
	}
	var ae *agentproto.Error
	_, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "allow", Port: "3000", Proto: "tcp", From: "any"}})
	if !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
		t.Fatalf("add while pending: %v", err)
	}
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "disable"}); err != nil {
		t.Fatal(err)
	}
	if st, _ := sec.FirewallStatus(ctx); st.Pending != nil || f.active() {
		t.Fatalf("after disable: pending=%+v active=%v", st.Pending, f.active())
	}
	if _, err := os.Stat(filepath.Join(sec.Stack.Root, "var/lib/skpanel", fwPendingFile)); !os.IsNotExist(err) {
		t.Fatal("pending file left behind")
	}
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "allow", Port: "3000", Proto: "tcp", From: "any"}}); err != nil {
		t.Fatalf("add after disable: %v", err)
	}
}

func TestFirewallResumeAfterRestart(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"}); err != nil {
		t.Fatal(err)
	}
	sec.mu.Lock()
	sec.timer.Stop()
	sec.mu.Unlock()
	again := &SecurityOps{Stack: sec.Stack, PanelPort: 8443, StateDir: sec.StateDir, ConfirmWindow: time.Hour}
	again.resumePending()
	deadline := time.Now().Add(3 * time.Second)
	for f.active() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if f.active() {
		t.Fatal("change not undone after restart")
	}
}

func TestFirewallUndoneWhenUndoCannotBeRecorded(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	if err := os.MkdirAll(filepath.Join(sec.Stack.Root, sec.StateDir, fwPendingFile, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	if err == nil || !strings.Contains(err.Error(), "the change was undone because its automatic undo could not be recorded") {
		t.Fatalf("enable without a place for the undo: %v", err)
	}
	if f.active() {
		t.Fatal("the firewall stayed on without a recorded undo")
	}
	if st, _ := sec.FirewallStatus(ctx); st.Pending != nil {
		t.Fatalf("a pending change without its record: %+v", st.Pending)
	}
}

func TestBlockingAnAllowedAddress(t *testing.T) {
	sec, f := newFirewallTest(t)
	ctx := context.Background()
	f.setRules([]string{"allow from 203.0.113.9 to any port 22 proto tcp", "deny from 198.51.100.7 comment 'spam'"})
	var ae *agentproto.Error
	for _, from := range []string{"203.0.113.9", "203.0.113.9/32"} {
		block := agentproto.FirewallRuleSpec{Action: "deny", Port: "22", Proto: "tcp", From: from}
		_, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &block})
		if !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict || !strings.Contains(ae.Message, "allow from 203.0.113.9") {
			t.Fatalf("blocking %s, which a rule lets in: %v (rules %q)", from, err, f.rules())
		}
	}
	again := agentproto.FirewallRuleSpec{Action: "deny", Proto: "any", From: "198.51.100.7", Comment: "again"}
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &again}); err != nil {
		t.Fatalf("blocking a blocked address: %v", err)
	}
	other := agentproto.FirewallRuleSpec{Action: "deny", Port: "22", Proto: "tcp", From: "203.0.113.0/24"}
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &other}); err != nil {
		t.Fatal(err)
	}
	want := []string{"deny from 203.0.113.0/24 to any port 22 proto tcp", "allow from 203.0.113.9 to any port 22 proto tcp", "deny from 198.51.100.7 comment 'spam'"}
	if !slices.Equal(f.rules(), want) {
		t.Fatalf("rules %q, want %q", f.rules(), want)
	}
}

func TestSameSource(t *testing.T) {
	same := [][2]string{{"any", "any"}, {"203.0.113.9", "203.0.113.9/32"}, {"203.0.113.0/24", "203.0.113.7/24"}, {"2001:db8::1", "2001:0db8:0::1/128"}}
	for _, c := range same {
		if !sameSource(c[0], c[1]) {
			t.Errorf("%s and %s differ", c[0], c[1])
		}
	}
	differ := [][2]string{{"any", "203.0.113.9"}, {"203.0.113.9", "203.0.113.0/24"}, {"bad", "any"}, {"bad", "bad"}, {"2001:db8::1", "203.0.113.9"}}
	for _, c := range differ {
		if sameSource(c[0], c[1]) {
			t.Errorf("%s and %s are the same", c[0], c[1])
		}
	}
}
