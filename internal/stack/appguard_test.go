package stack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderAppGuard(t *testing.T) {
	got, err := RenderAppGuard([]AppGuardEntry{{Port: 20007, UID: 30007}, {Port: 20002, UID: 30002}}, 33)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"table inet skpanel_apps\ndelete table inet skpanel_apps\n",
		"type filter hook output priority filter; policy accept;",
		// Only the site's user answers on its port...
		"meta l4proto tcp tcp sport 20002 meta skuid != 30002 drop\n",
		// ...and only it, the web server and root connect to it.
		"oifname \"lo\" tcp dport 20002 meta skuid != { 0, 33, 30002 } reject with tcp reset\n",
		"tcp sport 20007 meta skuid != 30007 drop\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Index(s, "20002") > strings.Index(s, "20007") {
		t.Error("ports not in order (the file must not change between runs)")
	}

	empty, err := RenderAppGuard(nil, 33)
	if err != nil || !strings.Contains(string(empty), "policy accept;\n\t}\n}\n") {
		t.Fatalf("no apps: %v\n%s", err, empty)
	}

	for name, c := range map[string]struct {
		e   []AppGuardEntry
		web int
	}{
		"port below the range":   {[]AppGuardEntry{{Port: 8080, UID: 30001}}, 33},
		"port above the range":   {[]AppGuardEntry{{Port: 65000, UID: 30001}}, 33},
		"the web server's user":  {[]AppGuardEntry{{Port: 20001, UID: 33}}, 33},
		"no web server user":     {[]AppGuardEntry{{Port: 20001, UID: 30001}}, 0},
		"one port for two sites": {[]AppGuardEntry{{Port: 20001, UID: 30001}, {Port: 20001, UID: 30002}}, 33},
	} {
		if _, err := RenderAppGuard(c.e, c.web); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	// The real nft checks the script without applying it (needs root).
	if os.Geteuid() != 0 {
		return
	}
	if _, err := exec.LookPath("nft"); err != nil {
		return
	}
	f := filepath.Join(t.TempDir(), "guard.nft")
	if err := os.WriteFile(f, got, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("nft", "-c", "-f", f).CombinedOutput(); err != nil {
		t.Fatalf("nft rejects the script: %v\n%s", err, out)
	}
}
