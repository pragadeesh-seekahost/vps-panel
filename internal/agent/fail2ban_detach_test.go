package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// When the panel goes, Fail2ban stops watching its sign-in log and keeps the owner's other jails
// and settings.
func TestDetachFail2banKeepsOtherJails(t *testing.T) {
	ctx := context.Background()
	sec, _ := newFirewallTest(t)
	root := sec.Stack.Root
	sec.AuthLog = "/var/log/skpanel/auth.log"
	for _, bin := range []string{testOS.SSH.Daemon, f2bClient} {
		mustWrite(t, filepath.Join(root, bin), "")
	}
	if err := os.MkdirAll(filepath.Join(root, "/var/log/skpanel"), 0o750); err != nil {
		t.Fatal(err)
	}
	var cmds []string
	sec.Stack.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		cmds = append(cmds, name+" "+strings.Join(args, " "))
		if name == testOS.SSH.Daemon {
			return []byte("port 22\n"), nil
		}
		return nil, nil
	}
	st := defaultF2BSettings()
	st.BanTime = 7200
	if err := sec.Fail2banApply(ctx, st); err != nil {
		t.Fatal(err)
	}
	jail := func() string {
		data, _ := os.ReadFile(filepath.Join(root, f2bJailFile))
		return string(data)
	}
	if !strings.Contains(jail(), "[skpanel]\nenabled = true") {
		t.Fatalf("panel jail not on before:\n%s", jail())
	}
	if err := sec.DetachFail2ban(ctx); err != nil {
		t.Fatal(err)
	}
	j := jail()
	if !strings.Contains(j, "[skpanel]\nenabled = false") || !strings.Contains(j, "[sshd]\nenabled = true") ||
		!strings.Contains(j, "bantime = 7200") {
		t.Fatalf("jails after the panel went:\n%s", j)
	}
	if cmds[len(cmds)-1] != "fail2ban-client reload" {
		t.Fatalf("Fail2ban not reloaded: %v", cmds)
	}
}
