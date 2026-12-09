package agent

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Resets ufw: only for disposable test machines.
func TestUFWReal(t *testing.T) {
	if os.Getenv("SKPANEL_TEST_UFW") == "" || os.Geteuid() != 0 {
		t.Skip("needs root and SKPANEL_TEST_UFW on a disposable machine")
	}
	ufw := func(args ...string) string {
		out, err := exec.Command("ufw", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("ufw %v: %s %v", args, out, err)
		}
		return string(out)
	}
	ufw("--force", "reset")
	checked := 0
	for _, action := range []string{"allow", "deny", "limit"} {
		for _, proto := range []string{"tcp", "udp", "any"} {
			for _, port := range []string{"", "22", "6000:6010"} {
				for _, from := range []string{"any", "203.0.113.7", "203.0.113.0/24", "2001:db8::/32", "0.0.0.0/0"} {
					for _, comment := range []string{"", "office (db) + x", "a:b/c-d_e.f"} {
						r := agentproto.FirewallRuleSpec{Action: action, Proto: proto, Port: port, From: from, Comment: comment}
						if validRuleSpec(r) != nil {
							continue
						}
						ufw(ufwArgs(r)...)
						added := strings.Split(strings.TrimSpace(ufw("show", "added")), "\n")
						id := strings.TrimPrefix(added[len(added)-1], "ufw ")
						want := r
						if want.From == "0.0.0.0/0" {
							want.From = "any"
						}
						got := parseUFWRule(id)
						if !got.Supported || got.Action != want.Action || got.Proto != want.Proto || got.Port != want.Port || got.From != want.From || got.Comment != want.Comment {
							t.Errorf("%+v is listed by ufw as %q and read back as %+v", r, id, got)
						}
						ufw(append([]string{"delete"}, ufwArgs(r)...)...)
						checked++
					}
				}
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d rules checked", checked)
	}
}
