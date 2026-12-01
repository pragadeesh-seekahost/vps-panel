package doctor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
)

func fakeEnv(t *testing.T, cmds map[string]string) Env {
	t.Helper()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	os.WriteFile(filepath.Join(root, "etc/os-release"), []byte("ID=ubuntu\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n"), 0o644)
	cfg := config.Default()
	return Env{Cfg: cfg, Root: root, Now: time.Now(), HTTP: http.DefaultClient,
		Command: func(_ context.Context, name string, args ...string) (string, error) {
			key := name + " " + strings.Join(args, " ")
			if out, ok := cmds[key]; ok {
				return out, nil
			}
			return "", errors.New("not found")
		}}
}

func TestOSAndUnits(t *testing.T) {
	e := fakeEnv(t, map[string]string{
		"systemctl is-active skpanel-agent.service": "active",
		"systemctl is-active skpanel.service":       "failed",
		"systemctl is-active skpanel-update.timer":  "active",
	})
	if r := checkOS(context.Background(), e); r.Level != OK || r.Detail != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("os: %+v", r)
	}
	os.WriteFile(filepath.Join(e.Root, "etc/os-release"), []byte("ID=ubuntu\nVERSION_ID=\"20.04\"\nPRETTY_NAME=\"Ubuntu 20.04.6 LTS\"\n"), 0o644)
	if r := checkOS(context.Background(), e); r.Level != Fail || !strings.Contains(r.Fix, "Ubuntu 22.04 LTS and Ubuntu 24.04 LTS") {
		t.Fatalf("unsupported os: %+v", r)
	}
	os.WriteFile(filepath.Join(e.Root, "etc/os-release"), []byte("ID=ubuntu\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n"), 0o644)
	if r := checkUnits(context.Background(), e); r.Level != Fail || !strings.Contains(r.Detail, "skpanel.service is failed") {
		t.Fatalf("units: %+v", r)
	}
}

// Without an update root (a release installed by hand before the update
// server exists) the stopped update timer and the missing root are
// expected: doctor says so plainly, and never tells you to start the timer.
func TestNoUpdateRoot(t *testing.T) {
	e := fakeEnv(t, map[string]string{
		"systemctl is-active skpanel-agent.service": "active",
		"systemctl is-active skpanel.service":       "active",
		"systemctl is-active skpanel-update.timer":  "inactive",
	})
	if r := checkUnits(context.Background(), e); r.Level != OK || r.Fix != "" || !strings.Contains(r.Detail, "off because automatic updates are off") {
		t.Fatalf("units without a root: %+v", r)
	}
	if r := checkUpdates(context.Background(), e); r.Level != OK || r.Fix != "" || !strings.Contains(r.Detail, "install new versions with install.sh") {
		t.Fatalf("updates without a root: %+v", r)
	}
	// With a root, a stopped timer is a fault again.
	root := e.path(e.Cfg.Update.RootFile)
	os.MkdirAll(filepath.Dir(root), 0o755)
	os.WriteFile(root, []byte("{}"), 0o644)
	if r := checkUnits(context.Background(), e); r.Level != Warn || r.Fix != "systemctl enable --now skpanel-update.timer" {
		t.Fatalf("units with a root: %+v", r)
	}
}

func TestTimeSyncAndFirewall(t *testing.T) {
	e := fakeEnv(t, map[string]string{
		"timedatectl show -p NTPSynchronized --value": "no",
		"ufw status": "Status: active\n\nTo Action From\n22/tcp ALLOW Anywhere\n",
	})
	if r := checkTimeSync(context.Background(), e); r.Level != Warn {
		t.Fatalf("time: %+v", r)
	}
	if r := checkFirewall(context.Background(), e); r.Level != Fail || r.Fix != "ufw allow 8443/tcp" {
		t.Fatalf("firewall: %+v", r)
	}
}

func TestHealthCheck(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"status":"ok","version":"1.2.3","agent":"ok"}`))
	}))
	defer srv.Close()
	e := fakeEnv(t, nil)
	e.HTTP = srv.Client()
	e.Cfg.Listen = strings.TrimPrefix(srv.URL, "https://")
	if r := checkHealth(context.Background(), e); r.Level != OK || !strings.Contains(r.Detail, "1.2.3") {
		t.Fatalf("health: %+v", r)
	}
}

func TestWorst(t *testing.T) {
	if Worst([]Result{{Level: OK}, {Level: Warn}}) != Warn || Worst([]Result{{Level: Warn}, {Level: Fail}}) != Fail {
		t.Fatal("worst")
	}
}
