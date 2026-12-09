package api

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
)

// Every action the panel records must read as plain words in the activity log.
func TestEveryAuditActionHasALabel(t *testing.T) {
	literal := regexp.MustCompile(`(?:auditAction\(r, |Action: +|\.record\(ctx, [^"\n]*|action :?= )"([a-z_]+\.[a-z_]*[a-z])"`)
	actions := map[string]bool{}
	files, _ := filepath.Glob("../*/*.go")
	for _, f := range files {
		if filepath.Ext(f) != ".go" || regexp.MustCompile(`_test\.go$|/agentproto/|/agent/`).MatchString(f) {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range literal.FindAllSubmatch(b, -1) {
			actions[string(m[1])] = true
		}
	}
	for op := range mutatingFileOps {
		actions["file."+op] = true
	}
	for _, a := range []string{"firewall.enable", "firewall.disable", "firewall.add", "firewall.delete",
		"malware.quarantine", "malware.delete", "malware.ignore", "malware.reopen", "malware.restore", "malware.purge",
		"site.app_start", "site.app_stop", "site.app_restart"} {
		actions[a] = true
	}
	if len(actions) < 90 {
		t.Fatalf("found only %d actions; is the pattern still right?", len(actions))
	}
	for a := range actions {
		if audit.Label(a) == a {
			t.Errorf("%s has no label", a)
		}
	}
}
