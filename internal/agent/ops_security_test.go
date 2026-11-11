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
		parseUFWRule("allow from 203.0.113.9 to any port 22 proto tcp"), // one address only: not "open"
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
	// Two rules keep the port open: either may go.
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

// fakeUFW keeps rules in /etc/ufw/user.rules and the on/off state in
// /etc/ufw/ufw.conf, so snapshots and restores work on the real files.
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
		// An add, in UFW's own form for "from any": "allow 22/tcp comment '...'".
		spec := map[string]string{"action": args[0]}
		for i := 1; i+1 < len(args); i += 2 {
			spec[args[i]] = args[i+1]
		}
		rule := spec["action"] + " " + spec["port"] + "/" + spec["proto"]
		if spec["from"] != "any" {
			rule = spec["action"] + " from " + spec["from"] + " to any port " + spec["port"] + " proto " + spec["proto"]
		}
		if c := spec["comment"]; c != "" {
			rule += " comment '" + c + "'"
		}
		f.setRules(append(f.rules(), rule))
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
	// A second risky change waits for the first.
	var ae *agentproto.Error
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: st.Rules[1].ID, Force: true}); !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
		t.Fatalf("risky change while one is pending: %v", err)
	}

	// Not confirmed: the firewall goes back off with the rules it had.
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

	// Confirmed: it stays.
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
	// An ordinary rule goes without confirmation.
	_, _ = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "allow", Port: "8080", Proto: "tcp", From: "any"}})
	res, err = sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "delete", RuleID: "allow 8080/tcp"})
	if err != nil || res.Pending != nil || slices.Contains(f.rules(), "allow 8080/tcp") {
		t.Fatalf("plain delete: %+v %v %v", res, err, f.rules())
	}
}

func TestFirewallChangesWaitForPendingOne(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	sec.ConfirmWindow = time.Hour
	if _, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"}); err != nil {
		t.Fatal(err)
	}
	// A rule added now would vanish with the undo: it waits.
	var ae *agentproto.Error
	_, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "add", Rule: &agentproto.FirewallRuleSpec{Action: "allow", Port: "3000", Proto: "tcp", From: "any"}})
	if !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
		t.Fatalf("add while pending: %v", err)
	}
	// Turning the firewall off is always allowed and replaces the undo.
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
	// The agent restarts inside the window: the new instance finds the
	// change on disk and still undoes it.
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

func TestParseSSAndWho(t *testing.T) {
	ss := `tcp LISTEN 0 4096 0.0.0.0:22 0.0.0.0:* users:(("sshd",pid=812,fd=3))
tcp LISTEN 0 4096 [::]:22 [::]:* users:(("sshd",pid=812,fd=4))
tcp LISTEN 0 80 127.0.0.1:3306 0.0.0.0:* users:(("mariadbd",pid=900,fd=21))
tcp LISTEN 0 4096 127.0.0.53%lo:53 0.0.0.0:* users:(("systemd-resolve",pid=500,fd=14))
udp UNCONN 0 0 *:5353 *:* users:(("avahi",pid=1,fd=1))
tcp LISTEN 0 4096 *:8443 *:* users:(("skpanel",pid=77,fd=7))
`
	got := parseSS(ss)
	if len(got) != 6 {
		t.Fatalf("%+v", got)
	}
	if !got[0].Public || got[0].Process != "sshd" || got[0].Port != 22 || got[1].Address != "::" {
		t.Fatalf("%+v", got[:2])
	}
	if got[2].Public || got[3].Public || got[3].Address != "127.0.0.53" || !got[5].Public || got[4].Proto != "udp" {
		t.Fatalf("%+v", got)
	}
	who := parseWho("root     pts/0        2026-11-05 06:00 (203.0.113.9)\nroot     tty1         2026-11-05 05:00\n")
	if len(who) != 1 || who[0].From != "203.0.113.9" || who[0].User != "root" || who[0].Since != "2026-11-05 06:00" {
		t.Fatalf("%+v", who)
	}
}

func TestParseClamscanAndRecent(t *testing.T) {
	out := `/home/s_shop/public/wp-content/uploads/x.php: Skpanel.PHP.Backdoor.EvalPost FOUND
/home/s_shop/public/odd: name.txt: Win.Test.EICAR_HDB-1 FOUND

----------- SCAN SUMMARY -----------
Known viruses: 8700000
Scanned files: 1523
Infected files: 2
`
	f, n := ParseClamscan(out, "/home/s_shop")
	if n != 1523 || len(f) != 2 || f[0].Path != "public/wp-content/uploads/x.php" || f[0].Signature != "Skpanel.PHP.Backdoor.EvalPost" || f[1].Path != "public/odd: name.txt" {
		t.Fatalf("%d %+v", n, f)
	}
	files, trunc := parseRecent("1730790000.5 120 index.php\n1730800000.0 99 wp-content/a b.php\nbad line\n")
	if trunc || len(files) != 2 || files[0].Path != "public/wp-content/a b.php" || files[1].ModTime != 1730790000 {
		t.Fatalf("%+v", files)
	}
}

func TestFail2banRenderAndParse(t *testing.T) {
	st := defaultF2BSettings()
	st.IgnoreIP = []string{"203.0.113.0/24"}
	st.Jails["recidive"] = false
	out := string(RenderJails(st, JailEnv{SSHPort: 2222, PanelPort: 8443, PanelLog: "/var/log/skpanel/auth.log", HavePanelLog: true}))
	for _, want := range []string{"bantime = 3600", "ignoreip = 127.0.0.1/8 ::1 203.0.113.0/24", "[sshd]\nenabled = true\nbackend = systemd\nport = 2222",
		"[skpanel]\nenabled = true", "port = 8443", "[wordpress]\nenabled = false", "[recidive]\nenabled = false"} {
		if !strings.Contains(out, want) {
			t.Errorf("jail file lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(string(RenderJails(st, JailEnv{SSHPort: 22, PanelPort: 8443, HavePanelLog: true, HaveSiteLogs: true})), "[wordpress]\nenabled = true") {
		t.Error("wordpress jail stays off with site logs present")
	}
	bad := st
	bad.IgnoreIP = []string{"not-an-ip"}
	if validF2BSettings(bad) == nil {
		t.Error("bad ignore address accepted")
	}
	bad = defaultF2BSettings()
	bad.Jails["apache"] = true
	if validF2BSettings(bad) == nil {
		t.Error("unknown jail accepted")
	}

	var j agentproto.Fail2banJail
	parseF2BJail(`Status for the jail: sshd
|- Filter
|  |- Currently failed:	3
|  |- Total failed:	17
|  `+"`"+`- Journal matches:	_SYSTEMD_UNIT=sshd.service + _COMM=sshd
`+"`"+`- Actions
   |- Currently banned:	2
   |- Total banned:	5
   `+"`"+`- Banned IP list:	203.0.113.9 2001:db8::1
`, &j)
	if j.CurrentlyFailed != 3 || j.TotalFailed != 17 || j.CurrentlyBanned != 2 || j.TotalBanned != 5 || !slices.Equal(j.Banned, []string{"203.0.113.9", "2001:db8::1"}) {
		t.Fatalf("%+v", j)
	}
	if got := parseF2BList("Status\n|- Number of jail:	2\n`- Jail list:	sshd, skpanel\n", "Jail list"); !slices.Equal(got, []string{"sshd", "skpanel"}) {
		t.Fatal(got)
	}
}

func TestSSHDConfigGlobal(t *testing.T) {
	cfg := string(SSHDConfig(agentproto.SSHDSettings{Port: 2222, PermitRootLogin: "prohibit-password", PasswordAuth: "no"}))
	head, _, _ := strings.Cut(cfg, "Match ")
	for _, want := range []string{"Port 2222\n", "PermitRootLogin prohibit-password\n", "PasswordAuthentication no\n", "KbdInteractiveAuthentication no\n"} {
		if !strings.Contains(head, want) {
			t.Errorf("global section lacks %q:\n%s", want, cfg)
		}
	}
	if strings.Contains(string(SSHDConfig(agentproto.SSHDSettings{})), "Port ") {
		t.Error("empty settings set a port")
	}
	if validSSHD(agentproto.SSHDSettings{Port: 8443}, 8443) == nil || validSSHD(agentproto.SSHDSettings{PermitRootLogin: "maybe"}, 0) == nil {
		t.Error("bad settings accepted")
	}
}

// If the automatic undo of a risky change cannot be recorded, the change
// is undone at once: an agent restart would otherwise forget the undo.
func TestFirewallUndoneWhenUndoCannotBeRecorded(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	// A folder where the undo's record goes: it cannot be written.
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

func TestSSHPortChangeWaitsForFirewallChange(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	sec.ConfirmWindow = time.Hour
	sec.Stack.rootUID = os.Getuid() // CI runs tests as a normal user
	_ = os.MkdirAll(filepath.Join(sec.Stack.Root, filepath.Dir(testOS.SSH.Daemon)), 0o755)
	_ = os.WriteFile(filepath.Join(sec.Stack.Root, testOS.SSH.Daemon), nil, 0o755)
	_ = os.MkdirAll(filepath.Join(sec.Stack.Root, "root/.ssh"), 0o700)
	_ = os.WriteFile(filepath.Join(sec.Stack.Root, "root/.ssh/authorized_keys"), []byte("ssh-ed25519 AAAA test\n"), 0o600)
	sec.Stack.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "ufw":
			return f.run(ctx, name, args...)
		case testOS.SSH.Daemon:
			return []byte("port 22\npermitrootlogin prohibit-password\n"), nil
		}
		return nil, nil // ss: port free; systemctl, who: fine
	}
	res, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	if err != nil {
		t.Fatal(err)
	}
	// The undo would remove the new SSH port's rule and lock SSH out.
	var ae *agentproto.Error
	err = sec.SSHDApply(ctx, agentproto.SSHDApplyParams{Settings: agentproto.SSHDSettings{Port: 2222}})
	if !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
		t.Fatalf("port change while a firewall change waits: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sec.Stack.Root, sshdSettingsFile)); !os.IsNotExist(err) {
		t.Fatal("settings saved for a refused change")
	}
	if err := sec.FirewallConfirm(res.Pending.ID); err != nil {
		t.Fatal(err)
	}
	if err := sec.SSHDApply(ctx, agentproto.SSHDApplyParams{Settings: agentproto.SSHDSettings{Port: 2222}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.rules(), "allow 2222/tcp comment 'skpanel: SSH'") {
		t.Fatalf("new port not opened: %v", f.rules())
	}
	if got := sec.Stack.sshdGlobal(); got.Port != 2222 {
		t.Fatalf("saved settings: %+v", got)
	}
	drop, _ := os.ReadFile(filepath.Join(sec.Stack.Root, sec.Stack.sshdDropIn()))
	if !strings.Contains(string(drop), "Port 2222") {
		t.Fatalf("drop-in:\n%s", drop)
	}
}
