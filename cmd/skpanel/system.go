package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/doctor"
	"github.com/pragadeesh-seekahost/vps-panel/internal/support"
)

func runDoctor(args []string) error {
	f := newFlags("doctor")
	asJSON := f.Bool("json", false, "print results as JSON")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	results := doctor.Run(context.Background(), doctor.DefaultEnv(cfg))
	if *asJSON {
		b, _ := json.MarshalIndent(results, "", "  ")
		fmt.Println(string(b))
	} else {
		mark := map[doctor.Level]string{doctor.OK: "✓", doctor.Warn: "!", doctor.Fail: "✗"}
		for _, r := range results {
			fmt.Printf("  %s %-18s %s\n", mark[r.Level], r.Name, r.Detail)
			if r.Fix != "" && r.Level != doctor.OK {
				fmt.Printf("    %-18s fix: %s\n", "", r.Fix)
			}
		}
	}
	if doctor.Worst(results) == doctor.Fail {
		return errors.New("some checks failed")
	}
	return nil
}

// runSupportBundle writes a support bundle (secrets removed) to a file.
func runSupportBundle(args []string) error {
	f := newFlags("support-bundle")
	out := f.String("out", "", "where to write the bundle (default /root/skpanel-support-<date>.tar.gz)")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	if os.Geteuid() != 0 && !f.dev {
		return errors.New("run as root (it reads system logs)")
	}
	path := *out
	if path == "" {
		dir := "/root"
		if f.dev {
			dir = os.TempDir()
		}
		path = filepath.Join(dir, "skpanel-support-"+time.Now().UTC().Format("20060102-150405")+".tar.gz")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := support.Write(context.Background(), support.DefaultEnv(cfg, f.config), file); err != nil {
		file.Close()
		os.Remove(path)
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	fmt.Printf("Support bundle written to %s\nPasswords, keys and tokens were removed. Send this file to SeekaHost support.\n", path)
	return nil
}

const initializedMarker = ".initialized"

// runFirstboot prepares a freshly provisioned server built from the OS
// image. skpanel-firstboot.service runs it once, before the panel starts;
// per-server secrets (TLS key, secret key, claim code) are then created by
// the panel itself on its first start.
func runFirstboot(args []string) error {
	f := newFlags("firstboot")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("run as root")
	}
	marker := filepath.Join(cfg.DataDir, initializedMarker)
	if _, err := os.Stat(marker); err == nil {
		fmt.Println("Already initialised.")
		return nil
	}
	step := func(name string, fn func() error) {
		if err := fn(); err != nil {
			fmt.Printf("  ! %s: %v\n", name, err)
			return
		}
		fmt.Printf("  ✓ %s\n", name)
	}
	step("machine id", func() error {
		if b, _ := os.ReadFile("/etc/machine-id"); len(strings.TrimSpace(string(b))) == 32 {
			return nil
		}
		return exec.Command("systemd-machine-id-setup").Run()
	})
	step("SSH host keys", func() error {
		if keys, _ := filepath.Glob("/etc/ssh/ssh_host_*_key"); len(keys) > 0 {
			return nil
		}
		return exec.Command("ssh-keygen", "-A").Run()
	})
	step("swap", ensureSwap)
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte("ok\n"), 0o644)
}

// ensureSwap adds a 2 GB swap file when the server has none and the disk has
// room: it keeps small plans from hitting the OOM killer during updates.
func ensureSwap() error {
	raw, err := os.ReadFile("/proc/swaps")
	if err != nil {
		return err
	}
	if len(strings.Split(strings.TrimSpace(string(raw)), "\n")) > 1 {
		return nil // already has swap
	}
	if _, err := os.Stat("/swapfile"); err == nil {
		return errors.New("/swapfile exists but is not active; leaving it alone")
	}
	var free uint64
	if out, err := exec.Command("df", "--output=avail", "-B1", "/").Output(); err == nil {
		lines := strings.Fields(string(out))
		if len(lines) == 2 {
			free, _ = strconv.ParseUint(lines[1], 10, 64)
		}
	}
	if free < 10<<30 {
		return errors.New("less than 10 GB free; not creating swap")
	}
	for _, c := range [][]string{
		{"fallocate", "-l", "2G", "/swapfile"},
		{"chmod", "600", "/swapfile"},
		{"mkswap", "/swapfile"},
		{"swapon", "/swapfile"},
	} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v: %s", c[0], err, out)
		}
	}
	fstab, err := os.OpenFile("/etc/fstab", os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer fstab.Close()
	_, err = fstab.WriteString("/swapfile none swap sw 0 0\n")
	return err
}

// runImagePrep wipes everything specific to this machine so the disk can be
// captured as an OS template: panel state and secrets, TLS keys, logs, SSH
// host keys and the machine id. The next boot runs firstboot.
func runImagePrep(args []string) error {
	f := newFlags("image-prep")
	yes := f.Bool("yes", false, "confirm: this deletes the panel's data on this machine")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("run as root")
	}
	if !*yes {
		return errors.New("this erases all panel data and machine identity; re-run with --yes on the image build VM only")
	}
	if claimed, _ := claimedDB(cfg, f.config); claimed {
		return errors.New("this panel has been claimed by an owner; refusing to wipe a customer server")
	}
	for _, unit := range []string{"skpanel.service", "skpanel-agent.service", "skpanel-update.timer"} {
		_ = exec.Command("systemctl", "stop", unit).Run()
	}
	var removed []string
	wipe := func(globs ...string) {
		for _, g := range globs {
			matches, _ := filepath.Glob(g)
			for _, m := range matches {
				if err := os.RemoveAll(m); err == nil {
					removed = append(removed, m)
				}
			}
		}
	}
	wipe(filepath.Join(cfg.DataDir, "*"), filepath.Join(cfg.DataDir, ".*"), filepath.Join(cfg.TLSDir, "*"),
		filepath.Join(cfg.LogDir, "*"), "/etc/ssh/ssh_host_*", "/root/.bash_history", "/var/lib/dbus/machine-id")
	if err := os.WriteFile("/etc/machine-id", nil, 0o444); err != nil {
		return err
	}
	if _, err := exec.LookPath("cloud-init"); err == nil {
		_ = exec.Command("cloud-init", "clean", "--logs").Run()
	}
	_ = exec.Command("journalctl", "--rotate").Run()
	_ = exec.Command("journalctl", "--vacuum-time=1s").Run()
	_ = exec.Command("systemctl", "enable", "skpanel-firstboot.service").Run()
	fmt.Printf("Removed %d items. Power off and capture the disk now; do not start the panel again on this VM.\n", len(removed))
	return nil
}

// claimedDB reports whether the database records an owner. It asks a child
// `skpanel claim-token` (which drops to the panel user) so this root process
// never opens the database itself.
func claimedDB(cfg config.Config, configPath string) (bool, error) {
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "state.db")); err != nil {
		return false, nil
	}
	self, err := os.Executable()
	if err != nil {
		return false, err
	}
	out, err := exec.Command(self, "claim-token", "--config", configPath).Output()
	if err != nil {
		return false, err
	}
	return strings.Contains(string(out), "already claimed"), nil
}
