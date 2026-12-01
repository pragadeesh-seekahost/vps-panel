package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Core services restart by themselves. Ubuntu's units restart MariaDB only
// after a crash and Nginx and PHP-FPM not at all: one that could not start
// (a full disk at boot, memory pressure) stayed down after the cause was
// gone, and every website with it, until someone logged in over SSH. The
// real-VM test found it: MariaDB failed at a boot with a full disk and was
// still down after the disk was freed.
//
// A systemd drop-in makes each of them start again every 30 seconds,
// without a limit. It works while the panel itself is down. A service
// someone stops on purpose stays stopped (a clean stop is not a failure).

const restartDropIn = "skpanel-restart.conf"

var restartDropInBody = []byte(`# Managed by skpanel. A service that stops or cannot start (a full disk,
# memory pressure) is started again every 30 seconds, without a limit, so
# websites come back by themselves once the cause is gone.
[Unit]
StartLimitIntervalSec=0

[Service]
Restart=on-failure
RestartSec=30s
`)

// coreUnits lists the installed services websites depend on.
func (w *WebStack) coreUnits(ctx context.Context) []string {
	var units []string
	if w.nginxInstalled() {
		units = append(units, w.OS.Services.WebServer)
	}
	db := w.OS.MainPackage(platform.CompMariaDB)
	if w.packages(ctx, db)[db].Installed {
		units = append(units, w.OS.Services.Database)
	}
	if w.pgInstalled() {
		units = append(units, w.OS.Services.PostgreSQL)
	}
	for _, v := range stack.PHPVersions {
		if w.phpInstalled(v) {
			units = append(units, w.OS.PHP.FPMUnit(v))
		}
	}
	return units
}

// ensureRestart writes the drop-in for each unit and reloads systemd when
// one changed. A unit that is down after a failure is started again now.
// It reports a change.
func (w *WebStack) ensureRestart(ctx context.Context, units ...string) (bool, error) {
	txn := &fileTxn{root: w.Root}
	changed := false
	for _, u := range units {
		c, err := txn.Write(fmt.Sprintf("%s/%s.service.d/%s", stack.SystemdDir, u, restartDropIn), restartDropInBody, 0o644)
		if err != nil {
			_ = txn.Rollback()
			return false, err
		}
		changed = changed || c
	}
	if !changed {
		return false, nil
	}
	if out, err := w.run(ctx, "systemctl", "daemon-reload"); err != nil {
		_ = txn.Rollback()
		return false, cmdError("reloading systemd", out, err)
	}
	for _, u := range units {
		if out, _ := w.run(ctx, "systemctl", "is-failed", u+".service"); strings.TrimSpace(string(out)) == "failed" {
			_, _ = w.run(ctx, "systemctl", "start", "--no-block", u+".service")
		}
	}
	return true, nil
}
