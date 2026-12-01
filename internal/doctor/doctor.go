// Package doctor checks that a server running the panel is healthy, for
// `skpanel doctor`, support bundles and the post-install smoke test.
package doctor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/updater"
)

type Level string

const (
	OK   Level = "ok"
	Warn Level = "warn"
	Fail Level = "fail"
)

type Result struct {
	Name   string `json:"name"`
	Level  Level  `json:"level"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Env is what the checks touch; tests substitute it.
type Env struct {
	Cfg     config.Config
	Root    string // filesystem root, "/" in production
	Command func(ctx context.Context, name string, args ...string) (string, error)
	HTTP    *http.Client
	Now     time.Time
}

func DefaultEnv(cfg config.Config) Env {
	return Env{
		Cfg:  cfg,
		Root: "/",
		Command: func(ctx context.Context, name string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
			return strings.TrimSpace(string(out)), err
		},
		HTTP: &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // loopback, self-signed
			Proxy:           nil,
		}},
		Now: time.Now(),
	}
}

func (e Env) path(p string) string { return filepath.Join(e.Root, p) }

// Run executes every check.
func Run(ctx context.Context, e Env) []Result {
	checks := []func(context.Context, Env) Result{
		checkOS, checkUnits, checkAgentSocket, checkHealth, checkCertificate,
		checkTimeSync, checkDisk, checkUpdates, checkFirewall,
	}
	out := make([]Result, 0, len(checks))
	for _, c := range checks {
		out = append(out, c(ctx, e))
	}
	return out
}

// Worst returns the most severe level in results.
func Worst(results []Result) Level {
	w := OK
	for _, r := range results {
		if r.Level == Fail {
			return Fail
		}
		if r.Level == Warn {
			w = Warn
		}
	}
	return w
}

func checkOS(_ context.Context, e Env) Result {
	r := Result{Name: "Operating system"}
	o, err := platform.ReadOS(e.path(""))
	if err != nil {
		return Result{Name: r.Name, Level: Fail, Detail: "cannot read /etc/os-release"}
	}
	r.Detail = o.String()
	if _, err := platform.ForOS(o); err != nil {
		r.Level = Fail
		r.Fix = "The panel can only sign you in, show logs and update itself here. Supported: " + platform.SupportedNames() + "."
		return r
	}
	r.Level = OK
	return r
}

func checkUnits(ctx context.Context, e Env) Result {
	r := Result{Name: "Panel services", Level: OK}
	var bad []string
	for _, u := range []string{"skpanel-agent.service", "skpanel.service"} {
		out, _ := e.Command(ctx, "systemctl", "is-active", u)
		if out != "active" {
			bad = append(bad, fmt.Sprintf("%s is %s", u, orUnknown(out)))
		}
	}
	timer, _ := e.Command(ctx, "systemctl", "is-active", "skpanel-update.timer")
	switch {
	case len(bad) > 0:
		r.Level, r.Detail, r.Fix = Fail, strings.Join(bad, "; "), "journalctl -u skpanel -u skpanel-agent -n 50"
	case !hasUpdateRoot(e):
		// Nothing to check updates against: the timer is off on purpose
		// (see "Signed updates"), not a fault to switch back on.
		r.Detail = "agent and panel running; the update timer is off because automatic updates are off"
	case timer != "active":
		r.Level, r.Detail, r.Fix = Warn, "agent and panel running; update timer is "+orUnknown(timer), "systemctl enable --now skpanel-update.timer"
	default:
		r.Detail = "agent, panel and update timer running"
	}
	return r
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func checkAgentSocket(_ context.Context, e Env) Result {
	r := Result{Name: "Agent socket"}
	var st unix.Stat_t
	if err := unix.Stat(e.path(e.Cfg.AgentSocket), &st); err != nil {
		return Result{Name: r.Name, Level: Fail, Detail: e.Cfg.AgentSocket + " is missing", Fix: "systemctl restart skpanel-agent"}
	}
	mode := st.Mode & 0o777
	if st.Mode&unix.S_IFMT != unix.S_IFSOCK || st.Uid != 0 || mode&0o007 != 0 {
		return Result{Name: r.Name, Level: Fail, Detail: fmt.Sprintf("unexpected owner/mode (uid %d, mode %o)", st.Uid, mode), Fix: "systemctl restart skpanel-agent"}
	}
	return Result{Name: r.Name, Level: OK, Detail: fmt.Sprintf("root-owned, mode %o", mode)}
}

func listenURL(listen, path string) string {
	_, port, _ := net.SplitHostPort(listen)
	return "https://" + net.JoinHostPort("127.0.0.1", port) + path
}

func checkHealth(ctx context.Context, e Env) Result {
	r := Result{Name: "Panel health"}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, listenURL(e.Cfg.Listen, "/healthz"), nil)
	resp, err := e.HTTP.Do(req)
	if err != nil {
		return Result{Name: r.Name, Level: Fail, Detail: "no answer on " + e.Cfg.Listen, Fix: "systemctl status skpanel"}
	}
	defer resp.Body.Close()
	var h struct{ Status, Version, Agent string }
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(body, &h)
	if resp.StatusCode != http.StatusOK || h.Status != "ok" {
		return Result{Name: r.Name, Level: Fail, Detail: fmt.Sprintf("healthz %d, agent %s", resp.StatusCode, orUnknown(h.Agent)), Fix: "systemctl restart skpanel-agent skpanel"}
	}
	return Result{Name: r.Name, Level: OK, Detail: "version " + h.Version + ", agent reachable"}
}

func checkCertificate(_ context.Context, e Env) Result {
	r := Result{Name: "Panel certificate"}
	raw, err := os.ReadFile(e.path(filepath.Join(e.Cfg.TLSDir, "panel.crt")))
	if err != nil {
		return Result{Name: r.Name, Level: Fail, Detail: "no certificate yet", Fix: "systemctl restart skpanel"}
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return Result{Name: r.Name, Level: Fail, Detail: "unreadable certificate"}
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return Result{Name: r.Name, Level: Fail, Detail: err.Error()}
	}
	days := int(cert.NotAfter.Sub(e.Now).Hours() / 24)
	kind := "self-signed"
	if cert.Issuer.String() != cert.Subject.String() {
		kind = "issued by " + cert.Issuer.CommonName
	}
	switch {
	case days < 0:
		return Result{Name: r.Name, Level: Fail, Detail: "expired", Fix: "systemctl restart skpanel"}
	case days < 14:
		return Result{Name: r.Name, Level: Warn, Detail: fmt.Sprintf("%s, expires in %d days", kind, days)}
	}
	return Result{Name: r.Name, Level: OK, Detail: fmt.Sprintf("%s, valid for %d days", kind, days)}
}

// Two-step login codes depend on an accurate clock.
func checkTimeSync(ctx context.Context, e Env) Result {
	out, err := e.Command(ctx, "timedatectl", "show", "-p", "NTPSynchronized", "--value")
	switch {
	case err == nil && out == "yes":
		return Result{Name: "Clock sync", Level: OK, Detail: "synchronised (two-step login codes depend on it)"}
	case err != nil:
		return Result{Name: "Clock sync", Level: Warn, Detail: "could not ask timedatectl"}
	}
	// Many VMs keep time through the hypervisor without NTP reporting as
	// synchronised, so this is a warning rather than a failure.
	return Result{Name: "Clock sync", Level: Warn, Detail: "NTP does not report the clock as synchronised; two-step login codes need accurate time", Fix: "timedatectl set-ntp true"}
}

func checkDisk(_ context.Context, e Env) Result {
	var st unix.Statfs_t
	if err := unix.Statfs(e.path(e.Cfg.DataDir), &st); err != nil {
		return Result{Name: "Disk space", Level: Warn, Detail: err.Error()}
	}
	free := st.Bavail * uint64(st.Bsize)
	total := st.Blocks * uint64(st.Bsize)
	detail := fmt.Sprintf("%.1f GB free of %.1f GB", float64(free)/1e9, float64(total)/1e9)
	switch {
	case free < 512<<20:
		return Result{Name: "Disk space", Level: Fail, Detail: detail, Fix: "free up space: updates and backups need room"}
	case total > 0 && free*10 < total:
		return Result{Name: "Disk space", Level: Warn, Detail: detail}
	}
	return Result{Name: "Disk space", Level: OK, Detail: detail}
}

// hasUpdateRoot reports whether this installation can check for signed
// updates: a release built for the update server bundles its trusted root.
func hasUpdateRoot(e Env) bool {
	_, err := os.Stat(e.path(e.Cfg.Update.RootFile))
	return err == nil
}

func checkUpdates(_ context.Context, e Env) Result {
	r := Result{Name: "Signed updates"}
	if !hasUpdateRoot(e) {
		// Builds made before the update server exists (test and hand-installed
		// releases) have no root to trust, so they never check. That is
		// expected, not a fault: they are updated by installing the next
		// release by hand.
		return Result{Name: r.Name, Level: OK,
			Detail: "automatic updates are off: this version was installed by hand and has no update server to check yet; install new versions with install.sh"}
	}
	st, err := updater.ReadStatus(e.path(filepath.Join(e.Cfg.Update.StateDir, "status.json")))
	switch {
	case err != nil:
		return Result{Name: r.Name, Level: Warn, Detail: "unreadable update status"}
	case st.LastCheck.IsZero():
		return Result{Name: r.Name, Level: OK, Detail: "configured; not checked yet"}
	case st.LastError != "":
		return Result{Name: r.Name, Level: Warn, Detail: "last check failed: " + st.LastError, Fix: "skpanel update check"}
	case e.Now.Sub(st.LastCheck) > 48*time.Hour:
		return Result{Name: r.Name, Level: Warn, Detail: "no successful check for " + e.Now.Sub(st.LastCheck).Round(time.Hour).String(), Fix: "systemctl status skpanel-update.timer"}
	}
	detail := "last checked " + st.LastCheck.Format(time.RFC3339)
	if st.Available {
		detail += "; " + st.Latest + " available"
	}
	return Result{Name: r.Name, Level: OK, Detail: detail}
}

func checkFirewall(ctx context.Context, e Env) Result {
	out, err := e.Command(ctx, "ufw", "status")
	if err != nil || !strings.Contains(out, "Status: active") {
		return Result{Name: "Firewall", Level: OK, Detail: "ufw inactive (turn it on in Security > Firewall)"}
	}
	_, port, _ := net.SplitHostPort(e.Cfg.Listen)
	if strings.Contains(out, port+"/tcp") || strings.Contains(out, port+" ") {
		return Result{Name: "Firewall", Level: OK, Detail: "ufw active; panel port " + port + " allowed"}
	}
	return Result{Name: "Firewall", Level: Fail, Detail: "ufw active but panel port " + port + " is not allowed", Fix: "ufw allow " + port + "/tcp"}
}
