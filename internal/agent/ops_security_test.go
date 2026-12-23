package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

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
	for _, ip := range []string{"not-an-ip", "fe80::1%eth0", "fe80::1%x\n[sshd]\nenabled = false"} {
		bad.IgnoreIP = []string{ip}
		if validF2BSettings(bad) == nil {
			t.Errorf("never-ban address %q accepted", ip)
		}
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
	if j.CurrentlyFailed != 3 || j.TotalFailed != 17 || j.CurrentlyBanned != 2 || j.TotalBanned != 5 || !slices.Equal(j.Banned, []agentproto.Fail2banBan{{IP: "203.0.113.9"}, {IP: "2001:db8::1"}}) {
		t.Fatalf("%+v", j)
	}
	loc := time.FixedZone("server", 5*3600+1800)
	ends := parseF2BBanEnds("203.0.113.9 \t2026-12-23 10:00:00 + 600 = 2026-12-23 10:10:00\n"+
		"2001:db8::1 \t2026-12-23 09:00:00 + -1 = 9999-12-31 23:59:59\n", loc)
	if len(ends) != 1 || !ends["203.0.113.9"].Equal(time.Date(2026, 12, 23, 4, 40, 0, 0, time.UTC)) {
		t.Fatalf("ban ends %v", ends)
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

func TestSSHPortChangeWaitsForFirewallChange(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	sec.ConfirmWindow = time.Hour
	sec.Stack.rootUID = os.Getuid()
	_ = os.MkdirAll(filepath.Join(sec.Stack.Root, filepath.Dir(testOS.SSH.Daemon)), 0o755)
	_ = os.WriteFile(filepath.Join(sec.Stack.Root, testOS.SSH.Daemon), nil, 0o755)
	_ = os.MkdirAll(filepath.Join(sec.Stack.Root, "root/.ssh"), 0o700)
	_ = os.WriteFile(filepath.Join(sec.Stack.Root, "root/.ssh/authorized_keys"), []byte(testRootKey+"\n"), 0o600)
	sec.Stack.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "ufw":
			return f.run(ctx, name, args...)
		case testOS.SSH.Daemon:
			return []byte("port 22\npermitrootlogin prohibit-password\n"), nil
		}
		return nil, nil
	}
	res, err := sec.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
	if err != nil {
		t.Fatal(err)
	}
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
	if err := sec.SSHDApply(ctx, agentproto.SSHDApplyParams{Settings: agentproto.SSHDSettings{PermitRootLogin: "prohibit-password"}}); err != nil {
		t.Fatal(err)
	}
	if got := sec.Stack.sshdGlobal(); got.Port != 2222 || got.PermitRootLogin != "prohibit-password" {
		t.Fatalf("settings after a change without a port: %+v", got)
	}
}

func TestFailedSecurityChangesKeepTheOldSetup(t *testing.T) {
	ctx := context.Background()
	sec, f := newFirewallTest(t)
	root := sec.Stack.Root
	sec.Stack.rootUID = os.Getuid()
	for _, bin := range []string{testOS.SSH.Daemon, f2bClient} {
		_ = os.MkdirAll(filepath.Join(root, filepath.Dir(bin)), 0o755)
		_ = os.WriteFile(filepath.Join(root, bin), nil, 0o755)
	}
	_ = os.MkdirAll(filepath.Join(root, "root/.ssh"), 0o700)
	_ = os.WriteFile(filepath.Join(root, "root/.ssh/authorized_keys"), []byte(testRootKey+"\n"), 0o600)
	var sshdRejects, restartFails, f2bRejects bool
	restarts := 0
	sec.Stack.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		cmd := name + " " + strings.Join(args, " ")
		switch {
		case name == "ufw":
			return f.run(ctx, name, args...)
		case cmd == testOS.SSH.Daemon+" -T":
			return []byte("port 22\npermitrootlogin prohibit-password\n"), nil
		case cmd == testOS.SSH.Daemon+" -t" && sshdRejects:
			return []byte("bad configuration option"), errors.New("exit status 255")
		case strings.HasPrefix(cmd, "systemctl restart "+testOS.Services.SSH+"."):
			restarts++
			if restartFails {
				return []byte("Job failed"), errors.New("exit status 1")
			}
		case cmd == "fail2ban-client --test" && f2bRejects:
			return []byte("ERROR  No section: 'sshd'"), errors.New("exit status 255")
		}
		return nil, nil
	}
	read := func(paths ...string) string {
		var b strings.Builder
		for _, p := range paths {
			data, _ := os.ReadFile(filepath.Join(root, p))
			b.Write(data)
		}
		return b.String()
	}

	if err := sec.SSHDApply(ctx, agentproto.SSHDApplyParams{Settings: agentproto.SSHDSettings{PermitRootLogin: "prohibit-password"}}); err != nil {
		t.Fatal(err)
	}
	sshFiles := []string{sshdSettingsFile, sec.Stack.sshdDropIn()}
	before := read(sshFiles...)
	sshdRejects = true
	if err := sec.SSHDApply(ctx, agentproto.SSHDApplyParams{Settings: agentproto.SSHDSettings{PasswordAuth: "no"}}); err == nil || read(sshFiles...) != before {
		t.Fatalf("rejected SSH settings: err %v, files changed %t", err, read(sshFiles...) != before)
	}
	sshdRejects, restartFails = false, true
	err := sec.SSHDApply(ctx, agentproto.SSHDApplyParams{Settings: agentproto.SSHDSettings{Port: 2222}})
	if err == nil || !strings.Contains(err.Error(), "old port was kept") || read(sshFiles...) != before || restarts != 2 {
		t.Fatalf("SSH that fails on the new port: err %v, files changed %t, restarts %d", err, read(sshFiles...) != before, restarts)
	}

	if err := sec.Fail2banApply(ctx, defaultF2BSettings()); err != nil {
		t.Fatal(err)
	}
	f2bFiles := []string{f2bSettings, f2bJailFile}
	before = read(f2bFiles...)
	f2bRejects = true
	st := defaultF2BSettings()
	st.BanTime = 7200
	if err := sec.Fail2banApply(ctx, st); err == nil || read(f2bFiles...) != before {
		t.Fatalf("rejected Fail2ban settings: err %v, files changed %t", err, read(f2bFiles...) != before)
	}
	if got := sec.fail2banSettings(); got.BanTime != 3600 {
		t.Fatalf("settings shown after a rejected change: %+v", got)
	}
}

const testRootKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl test"
