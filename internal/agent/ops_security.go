package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
)

// SecurityOps manages the server's protection: firewall, Fail2ban, SSH
// settings, updates and malware scans.
type SecurityOps struct {
	// watch is the running file watcher, if any.
	watch atomic.Pointer[Watcher]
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
	// LogDir holds the panel's logs and PanelUser owns them; their
	// rotation rule is written from these.
	LogDir    string
	PanelUser string

	fwMu    sync.Mutex // one firewall change at a time
	f2bMu   sync.Mutex // one Fail2ban configuration write at a time
	mu      sync.Mutex // guards pending and timer
	pending *fwPending
	timer   *time.Timer
}

type securityInstallParams agentproto.SecurityInstallParams

func (p securityInstallParams) Validate() error {
	if _, ok := securityTools[p.Tool]; !ok {
		return errors.New("tool must be ufw, fail2ban or clamav")
	}
	return nil
}

// securityTools maps the tools the panel offers to install to components;
// the profile names their packages.
var securityTools = map[string]platform.Component{
	"ufw":      platform.CompFirewall,
	"fail2ban": platform.CompFail2ban,
	"clamav":   platform.CompClamAV,
}

// Install installs one tool and gives it the panel's configuration.
func (s *SecurityOps) Install(ctx context.Context, tool string) (agentproto.CommandOutput, error) {
	w := s.Stack
	if err := w.requireFree("/", spaceSecurityApp, "install "+tool); err != nil {
		return agentproto.CommandOutput{}, err
	}
	var log bytes.Buffer
	step := logStep(&log, 4000)
	err := func() error {
		w.aptMu.Lock()
		defer w.aptMu.Unlock()
		pm := w.pkgs()
		if err := pm.Refresh(ctx, step); err != nil {
			return err
		}
		return pm.Install(ctx, step, w.OS.Packages(securityTools[tool])...)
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
		if _, err := w.ensureRestart(ctx, w.OS.Services.Fail2ban); err != nil {
			log.WriteString("Fail2ban will not restart by itself after a failure: " + err.Error() + "\n")
		}
	case "clamav":
		// Signatures download in the background (clamav-freshclam). The
		// scanner runs only during scans, so it holds no memory otherwise.
		unit := w.OS.Services.FreshClam
		out, err := w.run(ctx, "systemctl", "enable", "--now", unit+".service")
		if err := step("systemctl enable --now "+unit, out, err); err != nil {
			// Scans still work with the signatures ClamAV installed with;
			// the log says why they are not updating.
			log.WriteString("Signature updates did not start; scans use the signatures installed with ClamAV.\n")
		}
	}
	return agentproto.CommandOutput{Output: log.String()}, nil
}

// Audit gathers what the security score needs.
func (s *SecurityOps) Audit(ctx context.Context) agentproto.SecurityAudit {
	a := agentproto.SecurityAudit{Listening: []agentproto.ListeningPort{}, WorldWritable: []string{}}
	w := s.Stack
	fw, f2b, clam := w.OS.MainPackage(platform.CompFirewall), w.OS.MainPackage(platform.CompFail2ban), w.OS.MainPackage(platform.CompClamAV)
	pk := w.packages(ctx, fw, f2b, clam)
	a.FirewallInstalled = pk[fw].Installed && s.ufwInstalled()
	a.FirewallActive = a.FirewallInstalled && s.ufwActive(ctx)
	a.Fail2banInstalled = pk[f2b].Installed
	if a.Fail2banInstalled {
		_, err := w.run(ctx, "systemctl", "is-active", "--quiet", w.OS.Services.Fail2ban+".service")
		a.Fail2banRunning = err == nil
	}
	a.ClamAVInstalled = pk[clam].Installed
	a.ClamAVSignatures = s.clamSignatures()
	a.SSH = s.SSHDStatus(ctx)
	pm := w.pkgs()
	a.AutoUpdates = pm.AutoUpdates(ctx)
	a.PendingUpdates, a.SecurityUpdates = pm.Pending(ctx)
	a.RebootRequired = pm.RebootRequired()
	a.Listening = s.listening(ctx)
	a.WorldWritable = s.worldWritable(ctx)
	return a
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
	step := logStep(&log, 6000)
	pm := w.pkgs()
	var err error
	switch action {
	case "auto_on", "auto_off":
		err = pm.SetAutoUpdates(ctx, step, action == "auto_on")
	case "install":
		if err = pm.Refresh(ctx, step); err == nil {
			err = pm.UpgradeAll(ctx, step)
		}
	}
	return agentproto.CommandOutput{Output: log.String()}, err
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
	registerRepairOps(s, sec)
	registerFirewallOps(s, sec)
	registerFail2banOps(s, sec)
	registerSSHDOps(s, sec)
	registerMalwareOps(s, sec)
}
