package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// SecurityOps manages the server's protection: firewall, Fail2ban, SSH
// settings, updates and malware scans.
type SecurityOps struct {
	Stack *WebStack
	Files *FileOps
	Log   *slog.Logger
	// PanelPort is the panel's HTTPS port, always kept reachable.
	PanelPort int
	// AuthLog is the panel's sign-in failure log, watched by Fail2ban
	// (default /var/log/skpanel/auth.log).
	AuthLog string
	// StateDir holds the firewall's undo snapshot and the malware
	// quarantine (/var/lib/skpanel).
	StateDir string
	// ConfirmWindow is how long a risky firewall change waits for
	// confirmation (default 60s).
	ConfirmWindow time.Duration

	fwMu    sync.Mutex // one firewall change at a time
	mu      sync.Mutex // guards pending and timer
	pending *fwPending
	timer   *time.Timer
}

type securityInstallParams agentproto.SecurityInstallParams

func (p securityInstallParams) Validate() error {
	if _, ok := securityPackages[p.Tool]; !ok {
		return errors.New("tool must be ufw, fail2ban or clamav")
	}
	return nil
}

var securityPackages = map[string][]string{
	"ufw":      {"ufw"},
	"fail2ban": {"fail2ban", "python3-systemd", "whois"},
	"clamav":   {"clamav", "clamav-freshclam"},
}

// Install installs one tool and gives it the panel's configuration.
func (s *SecurityOps) Install(ctx context.Context, tool string) (agentproto.CommandOutput, error) {
	w := s.Stack
	w.aptMu.Lock()
	var log bytes.Buffer
	step := func(what string, out []byte, err error) error {
		log.WriteString("$ " + what + "\n")
		log.Write(tailBytes(out, 4000))
		if err != nil {
			return cmdError(what, out, err)
		}
		return nil
	}
	err := func() error {
		defer w.aptMu.Unlock()
		out, err := w.apt(ctx, "update")
		if err := step("apt-get update", out, err); err != nil {
			return err
		}
		args := append([]string{"install", "-y", "--no-install-recommends"}, securityPackages[tool]...)
		out, err = w.apt(ctx, args...)
		return step("apt-get "+strings.Join(args, " "), out, err)
	}()
	if err != nil {
		return agentproto.CommandOutput{Output: log.String()}, err
	}
	switch tool {
	case "fail2ban":
		st := s.fail2banSettings()
		if err := s.Fail2banApply(ctx, st); err != nil {
			return agentproto.CommandOutput{Output: log.String()}, err
		}
		log.WriteString("Fail2ban configured and started\n")
	case "clamav":
		// Signatures download in the background (clamav-freshclam). The
		// scanner runs only during scans, so it holds no memory otherwise.
		out, err := w.run(ctx, "systemctl", "enable", "--now", "clamav-freshclam.service")
		_ = step("systemctl enable --now clamav-freshclam", out, err)
	}
	return agentproto.CommandOutput{Output: log.String()}, nil
}

func (s *SecurityOps) installed(ctx context.Context, pkg string) bool {
	return s.Stack.packages(ctx, pkg)[pkg].Installed
}

// Audit gathers what the security score needs.
func (s *SecurityOps) Audit(ctx context.Context) agentproto.SecurityAudit {
	a := agentproto.SecurityAudit{Listening: []agentproto.ListeningPort{}, WorldWritable: []string{}}
	pk := s.Stack.packages(ctx, "ufw", "fail2ban", "clamav", "unattended-upgrades")
	a.FirewallInstalled = pk["ufw"].Installed && s.ufwInstalled()
	a.FirewallActive = a.FirewallInstalled && s.ufwActive(ctx)
	a.Fail2banInstalled = pk["fail2ban"].Installed
	if a.Fail2banInstalled {
		_, err := s.Stack.run(ctx, "systemctl", "is-active", "--quiet", "fail2ban.service")
		a.Fail2banRunning = err == nil
	}
	a.ClamAVInstalled = pk["clamav"].Installed
	a.ClamAVSignatures = s.clamSignatures()
	a.SSH = s.SSHDStatus(ctx)
	a.AutoUpdates = pk["unattended-upgrades"].Installed && s.autoUpdatesOn()
	a.PendingUpdates, a.SecurityUpdates = s.pendingUpdates(ctx)
	_, err := os.Stat(s.Stack.path("/var/run/reboot-required"))
	a.RebootRequired = err == nil
	a.Listening = s.listening(ctx)
	a.WorldWritable = s.worldWritable(ctx)
	return a
}

const autoUpgradesFile = "/etc/apt/apt.conf.d/20auto-upgrades"

func (s *SecurityOps) autoUpdatesOn() bool {
	b, err := os.ReadFile(s.Stack.path(autoUpgradesFile))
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

// pendingUpdates simulates an upgrade with the package lists as they are.
func (s *SecurityOps) pendingUpdates(ctx context.Context) (all, security int) {
	out, err := s.Stack.run(ctx, "apt-get", "-s", "-o", "Debug::NoLocking=1", "dist-upgrade")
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

// listening lists open ports from `ss`.
func (s *SecurityOps) listening(ctx context.Context) []agentproto.ListeningPort {
	out, err := s.Stack.run(ctx, "ss", "-Hltunp")
	if err != nil {
		return []agentproto.ListeningPort{}
	}
	return parseSS(string(out))
}

func parseSS(out string) []agentproto.ListeningPort {
	ports := []agentproto.ListeningPort{}
	seen := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 5 {
			continue
		}
		local := f[4]
		i := strings.LastIndex(local, ":")
		if i < 0 {
			continue
		}
		port, err := strconv.Atoi(local[i+1:])
		if err != nil {
			continue
		}
		addr := strings.Trim(local[:i], "[]")
		iface := ""
		if j := strings.Index(addr, "%"); j >= 0 {
			addr, iface = addr[:j], addr[j+1:]
		}
		lp := agentproto.ListeningPort{Proto: f[0], Address: addr, Port: port, Public: true}
		if iface == "lo" {
			lp.Public = false
		} else if ip, err := netip.ParseAddr(addr); err == nil && ip.IsLoopback() {
			lp.Public = false
		}
		if len(f) >= 7 {
			if _, rest, ok := strings.Cut(f[6], `(("`); ok {
				lp.Process, _, _ = strings.Cut(rest, `"`)
			}
		}
		key := lp.Proto + "|" + lp.Address + "|" + strconv.Itoa(lp.Port)
		if seen[key] {
			continue
		}
		seen[key] = true
		ports = append(ports, lp)
	}
	return ports
}

// worldWritable finds files in the sites' public folders that any user
// may change.
func (s *SecurityOps) worldWritable(ctx context.Context) []string {
	dirs, _ := filepath.Glob(s.Stack.path("/home/s_*/public"))
	if len(dirs) == 0 {
		return []string{}
	}
	args := append(dirs, "-xdev", "-perm", "-0002", "!", "-type", "l", "!", "-path", "*/.well-known*", "-print")
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, _ := s.Stack.run(ctx, "find", args...)
	res := []string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		res = append(res, strings.TrimPrefix(line, s.Stack.Root))
		if len(res) >= 20 {
			break
		}
	}
	return res
}

type securityUpdatesParams agentproto.SecurityUpdatesParams

func (p securityUpdatesParams) Validate() error {
	switch p.Action {
	case "auto_on", "auto_off", "install":
		return nil
	}
	return errors.New("action must be auto_on, auto_off or install")
}

// Updates switches automatic security updates or installs updates now.
func (s *SecurityOps) Updates(ctx context.Context, action string) (agentproto.CommandOutput, error) {
	w := s.Stack
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := func(what string, out []byte, err error) error {
		log.WriteString("$ " + what + "\n")
		log.Write(tailBytes(out, 6000))
		if err != nil {
			return cmdError(what, out, err)
		}
		return nil
	}
	switch action {
	case "auto_on", "auto_off":
		if action == "auto_on" && !s.installed(ctx, "unattended-upgrades") {
			out, err := w.apt(ctx, "install", "-y", "--no-install-recommends", "unattended-upgrades")
			if err := step("apt-get install unattended-upgrades", out, err); err != nil {
				return agentproto.CommandOutput{Output: log.String()}, err
			}
		}
		v := "1"
		if action == "auto_off" {
			v = "0"
		}
		conf := "// Managed by skpanel (Security > Updates).\nAPT::Periodic::Update-Package-Lists \"" + v + "\";\nAPT::Periodic::Unattended-Upgrade \"" + v + "\";\n"
		if err := writeAtomic(w.path(autoUpgradesFile), []byte(conf), 0o644); err != nil {
			return agentproto.CommandOutput{Output: log.String()}, err
		}
	case "install":
		out, err := w.apt(ctx, "update")
		if err := step("apt-get update", out, err); err != nil {
			return agentproto.CommandOutput{Output: log.String()}, err
		}
		args := []string{"-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "dist-upgrade"}
		out, err = w.apt(ctx, args...)
		if err := step("apt-get dist-upgrade", out, err); err != nil {
			return agentproto.CommandOutput{Output: log.String()}, err
		}
	}
	return agentproto.CommandOutput{Output: log.String()}, nil
}

func registerSecurityOps(s *Server, sec *SecurityOps) {
	s.Register(Op{Name: agentproto.OpSecurityInstall, Timeout: 30 * time.Minute, Handle: Typed(func(ctx context.Context, p securityInstallParams) (agentproto.CommandOutput, error) {
		return sec.Install(ctx, p.Tool)
	})})
	s.Register(Op{Name: agentproto.OpSecurityAudit, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.SecurityAudit, error) {
		return sec.Audit(ctx), nil
	})})
	s.Register(Op{Name: agentproto.OpSecurityUpdates, Timeout: time.Hour, Handle: Typed(func(ctx context.Context, p securityUpdatesParams) (agentproto.CommandOutput, error) {
		return sec.Updates(ctx, p.Action)
	})})
	registerFirewallOps(s, sec)
	registerFail2banOps(s, sec)
	registerSSHDOps(s, sec)
	registerMalwareOps(s, sec)
}
