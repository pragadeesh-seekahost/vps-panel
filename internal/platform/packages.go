package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Runner executes a command and returns its combined output.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Step records one command of a longer operation for the job log and turns
// a failure into the error the operation returns. The agent provides it.
type Step func(what string, out []byte, err error) error

// Installed is a package's state.
type Installed struct {
	Installed bool
	Version   string
}

// PackageManager installs and updates the distribution's packages. Callers
// serialise package operations; implementations do not lock.
type PackageManager interface {
	// Query reports which of the packages are installed, and their versions.
	Query(ctx context.Context, names ...string) map[string]Installed
	// Refresh downloads the package lists.
	Refresh(ctx context.Context, step Step) error
	// Install installs packages, keeping configuration files the owner changed.
	Install(ctx context.Context, step Step, names ...string) error
	// UpgradeAll installs every available update.
	UpgradeAll(ctx context.Context, step Step) error
	// Pending counts available updates, and how many are security updates.
	Pending(ctx context.Context) (all, security int)
	// HasRepo reports whether an extra repository is set up.
	HasRepo(r Repo) bool
	// AddRepo sets up an extra repository (its package lists are not
	// refreshed; call Refresh).
	AddRepo(ctx context.Context, step Step, r Repo) error
	// AutoUpdates reports whether security updates install by themselves.
	AutoUpdates(ctx context.Context) bool
	// SetAutoUpdates switches automatic security updates on or off,
	// installing what that needs.
	SetAutoUpdates(ctx context.Context, step Step, on bool) error
	// RebootRequired reports whether installed updates need a restart.
	RebootRequired() bool
}

// PackageManager returns the profile's package manager, running commands
// with run and reading files under root ("/" on a real system).
func (p *Profile) PackageManager(run Runner, root string) PackageManager {
	switch p.Family {
	case FamilyDebian:
		return &apt{run: run, root: root, autoUpdates: p.MainPackage(CompAutoUpdates)}
	}
	panic("platform: no package manager for family " + string(p.Family))
}

// apt drives apt-get and dpkg.
type apt struct {
	run         Runner
	root        string
	autoUpdates string // the package that installs updates by itself
}

const (
	aptAutoUpgradesFile = "/etc/apt/apt.conf.d/20auto-upgrades"
	aptRebootFile       = "/var/run/reboot-required"
)

func (a *apt) path(p string) string { return filepath.Join(a.root, p) }

// aptGet runs apt-get in a transient systemd unit: package scripts get a
// clean environment instead of the agent's sandbox, and an install is not
// cut off if the agent restarts. needrestart is suspended so an install
// never restarts unrelated services behind the owner's back.
func (a *apt) aptGet(ctx context.Context, args ...string) ([]byte, error) {
	base := []string{"--quiet", "--wait", "--pipe", "--collect", "--service-type=exec",
		fmt.Sprintf("--unit=skpanel-apt-%x", time.Now().UnixNano()),
		"--setenv=DEBIAN_FRONTEND=noninteractive", "--setenv=NEEDRESTART_SUSPEND=1",
		"--", "apt-get", "-q", "-o", "DPkg::Lock::Timeout=600"}
	return a.run(ctx, "systemd-run", append(base, args...)...)
}

// Keep configuration files the owner changed; take the package's version
// of files nobody touched.
var aptKeepConfig = []string{"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}

func (a *apt) Query(ctx context.Context, names ...string) map[string]Installed {
	res := map[string]Installed{}
	args := append([]string{"-W", "-f", "${Package}|${db:Status-Abbrev}|${Version}\n"}, names...)
	// dpkg-query exits 1 when some packages are unknown but still lists the rest.
	out, _ := a.run(ctx, "dpkg-query", args...)
	for line := range strings.SplitSeq(string(out), "\n") {
		parts := strings.Split(line, "|")
		if len(parts) == 3 && strings.HasPrefix(parts[1], "ii") {
			res[parts[0]] = Installed{Installed: true, Version: parts[2]}
		}
	}
	return res
}

func (a *apt) Refresh(ctx context.Context, step Step) error {
	out, err := a.aptGet(ctx, "update")
	return step("apt-get update", out, err)
}

func (a *apt) Install(ctx context.Context, step Step, names ...string) error {
	args := append(append([]string{"install", "-y", "--no-install-recommends"}, aptKeepConfig...), names...)
	out, err := a.aptGet(ctx, args...)
	return step("apt-get install "+strings.Join(names, " "), out, err)
}

func (a *apt) UpgradeAll(ctx context.Context, step Step) error {
	out, err := a.aptGet(ctx, append(append([]string{"-y"}, aptKeepConfig...), "dist-upgrade")...)
	return step("apt-get dist-upgrade", out, err)
}

// Pending simulates an upgrade with the package lists as they are.
func (a *apt) Pending(ctx context.Context) (all, security int) {
	out, err := a.run(ctx, "apt-get", "-s", "-o", "Debug::NoLocking=1", "dist-upgrade")
	if err != nil {
		return 0, 0
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.HasPrefix(line, "Inst ") {
			all++
			if strings.Contains(line, "-security") {
				security++
			}
		}
	}
	return all, security
}

func (a *apt) HasRepo(r Repo) bool {
	m, _ := filepath.Glob(a.path(r.Marker))
	return len(m) > 0
}

func (a *apt) AddRepo(ctx context.Context, step Step, r Repo) error {
	if _, err := os.Stat(a.path("/usr/bin/add-apt-repository")); err != nil {
		if err := a.Refresh(ctx, step); err != nil {
			return err
		}
		if err := a.Install(ctx, step, "software-properties-common"); err != nil {
			return err
		}
	}
	out, err := a.run(ctx, "add-apt-repository", "-y", "--no-update", r.Name)
	return step("add-apt-repository "+r.Name, out, err)
}

func (a *apt) AutoUpdates(ctx context.Context) bool {
	if !a.Query(ctx, a.autoUpdates)[a.autoUpdates].Installed {
		return false
	}
	b, err := os.ReadFile(a.path(aptAutoUpgradesFile))
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "APT::Periodic::Unattended-Upgrade") {
			return strings.Contains(line, `"1"`)
		}
	}
	return false
}

func (a *apt) SetAutoUpdates(ctx context.Context, step Step, on bool) error {
	if on && !a.Query(ctx, a.autoUpdates)[a.autoUpdates].Installed {
		if err := a.Install(ctx, step, a.autoUpdates); err != nil {
			return err
		}
	}
	v := "0"
	if on {
		v = "1"
	}
	conf := "// Managed by skpanel (Security > Updates).\nAPT::Periodic::Update-Package-Lists \"" + v + "\";\nAPT::Periodic::Unattended-Upgrade \"" + v + "\";\n"
	return writeFileAtomic(a.path(aptAutoUpgradesFile), []byte(conf), 0o644)
}

func (a *apt) RebootRequired() bool {
	_, err := os.Stat(a.path(aptRebootFile))
	return err == nil
}

// writeFileAtomic replaces a file through a temporary file in the same folder.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".skpanel-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
