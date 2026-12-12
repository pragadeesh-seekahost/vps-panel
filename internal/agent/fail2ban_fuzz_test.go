package agent

import (
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

var jailKeys = map[string]bool{
	"bantime": true, "findtime": true, "maxretry": true, "ignoreip": true, "enabled": true,
	"backend": true, "port": true, "filter": true, "logpath": true,
}

// Settings the agent accepts never add a section or a setting to Fail2ban's config.
func FuzzJailSettings(f *testing.F) {
	f.Add(3600, 600, 5, "203.0.113.0/24", "2001:db8::1", true)
	f.Add(60, 60, 1, "fe80::1%eth0", "198.51.100.7\n[sshd]", false)
	f.Add(60, 60, 1, "fe80::1%x\nbantime = 1", "192.0.2.1", false)
	f.Fuzz(func(t *testing.T, ban, find, retry int, ip1, ip2 string, sshd bool) {
		st := agentproto.Fail2banSettings{BanTime: ban, FindTime: find, MaxRetry: retry, IgnoreIP: []string{ip1, ip2},
			Jails: map[string]bool{"sshd": sshd, "skpanel": true, "wordpress": !sshd, "recidive": true}}
		if validF2BSettings(st) != nil {
			return
		}
		out := string(RenderJails(st, JailEnv{SSHPort: 22, PanelPort: 8443, PanelLog: defaultAuthLog, HavePanelLog: true, HaveSiteLogs: true}))
		sections, seen := 0, map[string]bool{}
		for line := range strings.SplitSeq(out, "\n") {
			switch {
			case line == "" || strings.HasPrefix(line, "#"):
			case strings.HasPrefix(line, "["):
				sections++
				clear(seen)
			default:
				key, _, ok := strings.Cut(line, " = ")
				if !ok || !jailKeys[key] || seen[key] {
					t.Fatalf("unexpected line %q for %+v:\n%s", line, st, out)
				}
				seen[key] = true
			}
		}
		if sections != 1+len(F2BJails) {
			t.Fatalf("%d sections for %+v:\n%s", sections, st, out)
		}
	})
}
