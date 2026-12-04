package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/updater"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

// `skpanel update` runs as root from systemd (skpanel-update.service, on a
// timer) or by hand. It is a separate process from the panel and agent so it
// can restart both.

func newUpdater(cfg config.Config, configPath string, policy updater.Policy) (*updater.Updater, error) {
	root, err := os.ReadFile(cfg.Update.RootFile)
	if err != nil {
		return nil, fmt.Errorf("trusted update root: %w", err)
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return updater.New(updater.Config{
		MetadataURL:    cfg.Update.MetadataURL,
		TargetsURL:     cfg.Update.TargetsURL,
		TrustedRoot:    root,
		StateDir:       cfg.Update.StateDir,
		Prefix:         cfg.Update.Prefix,
		Arch:           runtime.GOARCH,
		Channel:        policy.Channel,
		CurrentVersion: version.Version,
		Services:       systemdServices{},
		DB:             panelDB{cfg: cfg, self: self, configPath: configPath},
		Health:         healthCheck(cfg.Listen),
		Log:            newLogger(cfg.LogLevel).With("component", "updater"),
	})
}

func runUpdate(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: skpanel update <check|apply|auto|rollback|status>")
	}
	sub := args[0]
	f := newFlags("update " + sub)
	cfg, err := f.load(args[1:])
	if err != nil {
		return err
	}
	policy, err := updater.LoadPolicy(cfg.Update.PolicyFile)
	if err != nil {
		return err
	}
	if sub == "status" {
		return printUpdateStatus(cfg.Update.StateDir, policy)
	}
	if os.Geteuid() != 0 && !f.dev {
		return errors.New("run this command as root (sudo)")
	}
	u, err := newUpdater(cfg, f.config, policy)
	if err != nil {
		return err
	}
	ctx, stop := signalContext()
	defer stop()
	switch sub {
	case "check":
		return printCheck(ctx, u, policy)
	case "apply":
		return reportApply(u.Apply(ctx))
	case "auto":
		return autoUpdate(ctx, u, policy, panelBusy(f.config))
	case "rollback":
		v, err := u.Rollback(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("Rolled back to %s.\n", v)
		return nil
	}
	return fmt.Errorf("unknown update command %q", sub)
}

func printUpdateStatus(stateDir string, policy updater.Policy) error {
	st, err := updater.ReadStatus(filepath.Join(stateDir, "status.json"))
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(map[string]any{"status": st, "policy": policy, "version": version.Version}, "", "  ")
	fmt.Println(string(b))
	return nil
}

func printCheck(ctx context.Context, u *updater.Updater, policy updater.Policy) error {
	res, err := u.Check(ctx)
	if err != nil {
		return err
	}
	if !res.Available {
		fmt.Printf("No update to install (%s). Running %s; %s channel offers %s.\n", res.Reason, version.Version, policy.Channel, res.Latest)
		return nil
	}
	fmt.Printf("Update available: %s → %s", version.Version, res.Latest)
	if res.Forced {
		fmt.Printf(" (required: %s)", res.Reason)
	}
	fmt.Println()
	return nil
}

func reportApply(res updater.CheckResult, err error) error {
	if errors.Is(err, updater.ErrNothingToDo) {
		fmt.Printf("Nothing to install (%s).\n", res.Reason)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Updated to %s.\n", res.Latest)
	return nil
}

// autoUpdate applies the owner's policy: forced updates always install;
// otherwise only when auto-update is on, no version is pinned and the time
// is inside the update window. Either way it waits while the panel runs a
// job (a backup, a restore, a WordPress install): installing restarts the
// panel and would cut the job off half-way. The timer asks again hourly.
func autoUpdate(ctx context.Context, u updateChecker, p updater.Policy, busy func(context.Context) ([]string, error)) error {
	res, err := u.Check(ctx)
	if err != nil {
		return err
	}
	switch {
	case !res.Available:
		fmt.Printf("Nothing to install (%s).\n", res.Reason)
		return nil
	case res.Forced:
		fmt.Printf("Required update: %s.\n", res.Reason)
	case !p.Auto:
		fmt.Printf("%s is available; automatic updates are off.\n", res.Latest)
		return nil
	case p.Pin != "":
		fmt.Printf("%s is available; the panel is pinned to %s.\n", res.Latest, p.Pin)
		return nil
	case !p.InWindow(time.Now()):
		fmt.Printf("%s is available; waiting for the update window %s.\n", res.Latest, p.Window)
		return nil
	}
	running, err := busy(ctx)
	if err != nil {
		// The panel's database can't be read: nothing it runs can be cut
		// off, and the update may be what repairs it.
		fmt.Printf("Could not check the panel's running tasks (%v); installing anyway.\n", err)
	} else if len(running) > 0 {
		fmt.Printf("%s is available; waiting for %d running task(s) to finish: %s.\n", res.Latest, len(running), strings.Join(running, "; "))
		return nil
	}
	return reportApply(u.Apply(ctx))
}

// updateChecker is the part of the updater autoUpdate uses.
type updateChecker interface {
	Check(context.Context) (updater.CheckResult, error)
	Apply(context.Context) (updater.CheckResult, error)
}

// panelBusy lists the jobs the panel is running, read as the panel user by
// `skpanel db busy`.
func panelBusy(configPath string) func(context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		self, err := os.Executable()
		if err != nil {
			return nil, err
		}
		args := []string{"db", "busy"}
		if configPath != "" {
			args = append(args, "--config", configPath)
		}
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, self, args...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		var titles []string
		for _, l := range strings.Split(string(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				titles = append(titles, l)
			}
		}
		return titles, nil
	}
}

// systemdServices restarts the panel's units, installing the unit files that
// ship with the release first.
type systemdServices struct{}

var panelUnits = []string{"skpanel-agent.service", "skpanel.service"}

func systemctl(ctx context.Context, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (systemdServices) Activate(ctx context.Context, releaseDir string) error {
	units, _ := filepath.Glob(filepath.Join(releaseDir, "systemd", "*"))
	for _, src := range units {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		dst := filepath.Join("/etc/systemd/system", filepath.Base(src))
		if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.WriteFile(dst+".tmp", data, 0o644); err != nil {
			return err
		}
		if err := os.Rename(dst+".tmp", dst); err != nil {
			return err
		}
	}
	if motd := filepath.Join(releaseDir, "motd", "90-skpanel"); fileExists(motd) && fileExists("/etc/update-motd.d") {
		if data, err := os.ReadFile(motd); err == nil {
			_ = os.WriteFile("/etc/update-motd.d/90-skpanel", data, 0o755)
		}
	}
	if err := systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	// A crashing release can trip systemd's start limit; clear it so the
	// restart (including the one that rolls back) is not refused.
	_ = systemctl(ctx, append([]string{"reset-failed"}, panelUnits...)...)
	for _, unit := range panelUnits {
		if err := systemctl(ctx, "restart", unit); err != nil {
			return err
		}
	}
	return nil
}

func (systemdServices) StopPanel(ctx context.Context) error {
	return systemctl(ctx, "stop", "skpanel.service")
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// panelDB backs the database up with `skpanel db backup` (which runs as the
// panel user, so SQLite's own files keep their owner) and restores it while
// the panel is stopped.
type panelDB struct {
	cfg        config.Config
	self       string
	configPath string
}

func (d panelDB) Backup(ctx context.Context, dst string) error {
	tmp := filepath.Join(d.cfg.DataDir, ".update-backup.db")
	_ = os.Remove(tmp)
	out, err := exec.CommandContext(ctx, d.self, "db", "backup", "--config", d.configPath, "--out", tmp).CombinedOutput()
	if err != nil {
		return fmt.Errorf("db backup: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	return os.Chmod(dst, 0o600)
}

func (d panelDB) Restore(_ context.Context, src string) error {
	u, err := user.Lookup(d.cfg.PanelUser)
	if err != nil {
		return err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	db := filepath.Join(d.cfg.DataDir, "state.db")
	tmp := db + ".restore"
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chown(tmp, uid, gid); err != nil {
		return err
	}
	for _, f := range []string{db + "-wal", db + "-shm"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(tmp, db)
}

// healthCheck polls the local /healthz until it reports the wanted version.
func healthCheck(listen string) updater.HealthChecker {
	_, port, _ := net.SplitHostPort(listen)
	url := "https://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			// Loopback only, against the panel's own self-signed certificate.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
			Proxy:           nil,
		},
	}
	return func(ctx context.Context, want string) error {
		var last error
		for {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			resp, err := client.Do(req)
			if err == nil {
				var h struct {
					Status  string `json:"status"`
					Version string `json:"version"`
				}
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
				resp.Body.Close()
				_ = json.Unmarshal(body, &h)
				switch {
				case resp.StatusCode == http.StatusOK && h.Status == "ok" && h.Version == want:
					return nil
				case h.Version != "" && h.Version != want:
					last = fmt.Errorf("panel reports version %s, want %s", h.Version, want)
				default:
					last = fmt.Errorf("healthz returned %d (%s)", resp.StatusCode, strings.TrimSpace(string(body)))
				}
			} else {
				last = err
			}
			select {
			case <-ctx.Done():
				if last == nil {
					last = ctx.Err()
				}
				return last
			case <-time.After(2 * time.Second):
			}
		}
	}
}
