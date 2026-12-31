package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agent"
	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// What install.sh and the panel put on a server for the panel alone, at the places install.sh
// uses. The websites' own setup is not in it.
var (
	installedUnits = []string{"skpanel.service", "skpanel-agent.service", "skpanel-update.timer",
		"skpanel-update.service", "skpanel-update-now.service", "skpanel-firstboot.service"}
	panelPaths = []string{"/opt/skpanel", "/etc/skpanel", "/var/lib/skpanel", "/var/log/skpanel",
		"/var/cache/skpanel", "/var/lib/skpanel-geo", "/run/skpanel", "/usr/local/bin/skpanel",
		"/etc/update-motd.d/90-skpanel"}
)

const uninstallNote = `Your websites keep running: their files, databases, web server and PHP, certificates,
apps, website email, SSH and firewall settings, and backups (in /var/backups/skpanel) stay.
Without the panel, nothing renews the websites' certificates (they last 90 days), takes
scheduled backups, scans for malware or installs panel updates.
`

func runUninstall(args []string) error {
	f := newFlags("uninstall")
	yes := f.Bool("yes", false, "confirm: remove the panel from this server")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("run as root")
	}
	// Stopping the agent ends every process it started, the panel's terminal included.
	if cg, _ := os.ReadFile("/proc/self/cgroup"); strings.Contains(string(cg), "/skpanel-agent.service") {
		return errors.New("run this over SSH, not in the panel's terminal: removing the panel closes that terminal")
	}
	if !*yes {
		fmt.Print("This removes the panel from this server.\n" + uninstallNote + "\n" +
			"Before you go on, copy the password of each backup storage from the panel's Backups page:\n" +
			"the backups cannot be opened without it, and it goes with the panel.\n")
		return errors.New("re-run with --yes to remove the panel")
	}
	for _, u := range installedUnits {
		_ = exec.Command("systemctl", "disable", "--now", u).Run()
	}
	if err := detachPanel(cfg); err != nil {
		return fmt.Errorf("%w\nNothing was deleted. Start the panel again with: systemctl enable --now skpanel-agent skpanel", err)
	}
	if err := removePanel(cfg); err != nil {
		return err
	}
	fmt.Print("The panel was removed.\n" + uninstallNote)
	return nil
}

// detachPanel undoes what the panel set up in the system for itself: Fail2ban stops watching its
// sign-in log, phpMyAdmin goes, and the firewall closes the panel's port.
func detachPanel(cfg config.Config) error {
	ctx := context.Background()
	if profile, err := platform.Detect("/"); err == nil {
		w := &agent.WebStack{OS: profile}
		sec := &agent.SecurityOps{Stack: w, PanelPort: panelPort(cfg.Listen), AuthLog: filepath.Join(cfg.LogDir, "auth.log")}
		if err := sec.DetachFail2ban(ctx); err != nil {
			return fmt.Errorf("Fail2ban: %w", err)
		}
		if err := (&agent.PMAOps{Stack: w, DB: &agent.DBOps{Stack: w}}).Remove(ctx); err != nil {
			return fmt.Errorf("phpMyAdmin: %w", err)
		}
	}
	if _, err := exec.LookPath("ufw"); err != nil {
		return nil
	}
	out, err := exec.Command("ufw", "delete", "allow", fmt.Sprintf("%d/tcp", panelPort(cfg.Listen))).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "non-existent rule") {
		return fmt.Errorf("closing the panel's port: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func removePanel(cfg config.Config) error {
	paths := slices.Concat(panelPaths, []string{"/etc/logrotate.d/" + stack.PanelLogrotateName})
	for _, u := range installedUnits {
		paths = append(paths, "/etc/systemd/system/"+u)
	}
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
	if out, err := exec.Command("userdel", cfg.PanelUser).CombinedOutput(); err != nil && !strings.Contains(string(out), "does not exist") {
		return fmt.Errorf("removing the system user %s: %s", cfg.PanelUser, strings.TrimSpace(string(out)))
	}
	return nil
}
