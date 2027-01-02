package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

type Step func(what string, out []byte, err error) error

type Installed struct {
	Installed bool
	Version   string
}

type PackageManager interface {
	Query(ctx context.Context, names ...string) map[string]Installed
	Refresh(ctx context.Context, step Step) error
	Preseed(ctx context.Context, step Step, answers []string) error
	Install(ctx context.Context, step Step, names ...string) error
	UpgradeAll(ctx context.Context, step Step) error
	Unfinished(ctx context.Context) []string
	Finish(ctx context.Context, step Step) error
	RepairBootDisk(ctx context.Context, step Step) error
	AnsweredSteps() [][]string
	Pending(ctx context.Context) (all, security int)
	HasRepo(r Repo) bool
	AddRepo(ctx context.Context, step Step, r Repo) error
	AutoUpdates(ctx context.Context) bool
	SetAutoUpdates(ctx context.Context, step Step, on bool) error
	RebootRequired() bool
}

func (p *Profile) PackageManager(run Runner, root string) PackageManager {
	switch p.Family {
	case FamilyDebian:
		return &apt{run: run, root: root, autoUpdates: p.MainPackage(CompAutoUpdates)}
	}
	panic("platform: no package manager for family " + string(p.Family))
}

type apt struct {
	run         Runner
	root        string
	autoUpdates string
}

const (
	aptAutoUpgradesFile = "/etc/apt/apt.conf.d/20auto-upgrades"
	aptRebootFile       = "/var/run/reboot-required"
	aptLogDir           = "/run/skpanel/apt"
)

func (a *apt) path(p string) string { return filepath.Join(a.root, p) }

// A transient unit gives package scripts a clean environment (not the agent's sandbox), and its
// output goes to a file rather than the agent: a package install the agent started finishes even
// if the agent stops meanwhile, where a closed pipe would kill dpkg halfway. needrestart is
// suspended so unrelated services are not restarted, and ucf, which manages files such as
// sshd_config outside dpkg, keeps the owner's copy as dpkg does. Mirrors and PPAs answer 503 at
// busy times, so downloads are retried with apt's own backoff.
func (a *apt) aptGet(ctx context.Context, args ...string) ([]byte, error) {
	return a.unit(ctx, append([]string{"apt-get", "-q", "-o", "DPkg::Lock::Timeout=600", "-o", "Acquire::Retries=5"}, args...)...)
}

func (a *apt) unit(ctx context.Context, cmd ...string) ([]byte, error) {
	name := fmt.Sprintf("skpanel-apt-%x", time.Now().UnixNano())
	log := aptLogDir + "/" + name + ".log"
	if err := os.MkdirAll(a.path(aptLogDir), 0o700); err != nil {
		return nil, err
	}
	defer os.Remove(a.path(log))
	args := []string{"--quiet", "--wait", "--collect", "--service-type=exec", "--unit=" + name,
		"--property=StandardOutput=file:" + log, "--property=StandardError=inherit",
		"--setenv=DEBIAN_FRONTEND=noninteractive", "--setenv=NEEDRESTART_SUSPEND=1", "--setenv=APT_LISTCHANGES_FRONTEND=none",
		"--setenv=UCF_FORCE_CONFFOLD=1", "--"}
	_, err := a.run(ctx, "systemd-run", append(args, cmd...)...)
	out, _ := os.ReadFile(a.path(log))
	return out, err
}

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

func (a *apt) Preseed(ctx context.Context, step Step, answers []string) error {
	if len(answers) == 0 {
		return nil
	}
	f, err := os.CreateTemp(a.path("/run"), "skpanel-preseed-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(strings.Join(answers, "\n") + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	out, err := a.run(ctx, "debconf-set-selections", "--", filepath.Join("/run", filepath.Base(f.Name())))
	return step("debconf-set-selections "+strings.Join(answers, "; "), out, err)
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

// Unfinished lists the packages dpkg left half done, as after an install that stopped at a question
// nobody could answer: unpacked, half-configured, waiting for triggers or needing a reinstall.
func (a *apt) Unfinished(ctx context.Context) []string {
	out, _ := a.run(ctx, "dpkg-query", "-W", "-f", "${Package}|${db:Status-Abbrev}\n")
	var names []string
	for line := range strings.SplitSeq(string(out), "\n") {
		name, st, ok := strings.Cut(line, "|")
		if ok && len(st) >= 3 && (strings.ContainsRune("HUFWt", rune(st[1])) || st[2] == 'R') {
			names = append(names, name)
		}
	}
	return names
}

// Finish completes what an earlier install left half done, answering its questions with their
// defaults, as unattended-upgrades does before it starts.
func (a *apt) Finish(ctx context.Context, step Step) error {
	out, err := a.unit(ctx, append([]string{"dpkg"}, dpkgKeepConfig...)...)
	if err := step("dpkg --configure -a", out, err); err != nil {
		return err
	}
	out, err = a.aptGet(ctx, append(append([]string{"-y"}, aptKeepConfig...), "-f", "install")...)
	return step("apt-get -f install", out, err)
}

var dpkgKeepConfig = []string{"--force-confdef", "--force-confold", "--configure", "-a"}

// AnsweredSteps finish an update with a person at the terminal: the same steps as Finish and
// UpgradeAll, with the questions only a person can answer shown, and the owner's changed files
// still kept without asking.
func (a *apt) AnsweredSteps() [][]string {
	get := func(args ...string) []string {
		return append(append([]string{"apt-get", "-o", "DPkg::Lock::Timeout=600", "-y"}, aptKeepConfig...), args...)
	}
	return [][]string{append([]string{"dpkg"}, dpkgKeepConfig...), get("-f", "install"), get("update"), get("dist-upgrade")}
}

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
	return atomicfile.Write(a.path(aptAutoUpgradesFile), []byte(conf), 0o644)
}

func (a *apt) RebootRequired() bool {
	_, err := os.Stat(a.path(aptRebootFile))
	return err == nil
}
