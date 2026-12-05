package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Server-wide SSH settings live in the panel's sshd drop-in, ahead of the
// site users' Match blocks. The choice is kept in sshdSettingsFile so the
// drop-in can be rewritten (site changes) without losing it.

const sshdSettingsFile = "/etc/skpanel/sshd.json"

func (w *WebStack) sshdGlobal() agentproto.SSHDSettings {
	var st agentproto.SSHDSettings
	b, err := os.ReadFile(w.path(sshdSettingsFile))
	if err != nil {
		return st
	}
	if json.Unmarshal(b, &st) != nil || validSSHD(st, 0) != nil {
		return agentproto.SSHDSettings{}
	}
	return st
}

func validSSHD(st agentproto.SSHDSettings, panelPort int) error {
	if st.Port != 0 {
		if st.Port < 1 || st.Port > 65535 {
			return errors.New("the SSH port must be between 1 and 65535")
		}
		if slices.Contains([]int{80, 443, 3306, 5432, 25, 53}, st.Port) || (panelPort > 0 && st.Port == panelPort) {
			return errors.New("that port is used by another service")
		}
	}
	switch st.PermitRootLogin {
	case "", "yes", "prohibit-password", "no":
	default:
		return errors.New("root login must be yes, prohibit-password (keys only) or no")
	}
	switch st.PasswordAuth {
	case "", "yes", "no":
	default:
		return errors.New("password login must be yes or no")
	}
	return nil
}

// rootKeys counts the keys in root's authorized_keys.
func (w *WebStack) rootKeys() int {
	b, err := os.ReadFile(w.path("/root/.ssh/authorized_keys"))
	if err != nil {
		return 0
	}
	n := 0
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			n++
		}
	}
	return n
}

// SSHDStatus reports sshd's effective server-wide settings.
func (s *SecurityOps) SSHDStatus(ctx context.Context) agentproto.SSHDStatus {
	w := s.Stack
	st := agentproto.SSHDStatus{Installed: w.sshdInstalled(), Port: 22, PermitRootLogin: "prohibit-password", Managed: w.sshdGlobal(), Sessions: []agentproto.SSHSession{}}
	if !st.Installed {
		return st
	}
	st.RootKeys = w.rootKeys()
	_ = w.ensureSSHDRuntimeDir()
	if out, err := w.run(ctx, w.OS.SSH.Daemon, "-T"); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			k, v, _ := strings.Cut(sc.Text(), " ")
			switch k {
			case "port":
				if n, err := strconv.Atoi(v); err == nil && st.Port == 22 {
					st.Port = n
				}
			case "permitrootlogin":
				if v == "without-password" {
					v = "prohibit-password"
				}
				st.PermitRootLogin = v
			case "passwordauthentication":
				st.PasswordAuth = v == "yes"
			}
		}
	}
	if out, err := w.run(ctx, "who"); err == nil {
		st.Sessions = parseWho(string(out))
	}
	return st
}

// parseWho reads `who` lines: "root pts/0 2026-11-05 06:00 (203.0.113.9)".
func parseWho(out string) []agentproto.SSHSession {
	res := []agentproto.SSHSession{}
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		sess := agentproto.SSHSession{User: f[0], Since: f[2] + " " + f[3]}
		if last := f[len(f)-1]; strings.HasPrefix(last, "(") {
			sess.From = strings.Trim(last, "()")
		}
		if sess.From == "" {
			continue // local console
		}
		res = append(res, sess)
	}
	return res
}

type sshdApplyParams agentproto.SSHDApplyParams

func (p sshdApplyParams) Validate() error { return validSSHD(p.Settings, 0) }

func (w *WebStack) portInUse(ctx context.Context, port int) bool {
	out, err := w.run(ctx, "ss", "-Hltn", "sport = :"+strconv.Itoa(port))
	return err == nil && len(bytes.TrimSpace(out)) > 0
}

func (w *WebStack) sshSocketActive(ctx context.Context) bool {
	_, err := w.run(ctx, "systemctl", "is-active", "--quiet", w.OS.Services.SSH+".socket")
	return err == nil
}

// restartSSH makes sshd listen on its configured port. Ubuntu 24.04 starts
// sshd from a socket unit, whose port is generated from sshd_config on
// daemon-reload. Existing sessions are separate processes and stay up.
func (w *WebStack) restartSSH(ctx context.Context) error {
	if w.sshSocketActive(ctx) {
		if out, err := w.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return cmdError("reloading systemd", out, err)
		}
		if out, err := w.run(ctx, "systemctl", "restart", w.OS.Services.SSH+".socket"); err != nil {
			return cmdError("restarting the SSH socket", out, err)
		}
		return nil
	}
	if out, err := w.run(ctx, "systemctl", "restart", w.OS.Services.SSH+".service"); err != nil {
		return cmdError("restarting SSH", out, err)
	}
	return nil
}

// SSHDApply changes the server-wide SSH settings.
func (s *SecurityOps) SSHDApply(ctx context.Context, p agentproto.SSHDApplyParams) error {
	w := s.Stack
	cur, err := s.checkSSHDChange(ctx, p)
	if err != nil {
		return err
	}
	next := p.Settings
	if next.Port == 0 {
		// No port keeps the current one, as the page says. Dropping it would
		// move SSH back to its default port without opening that port in
		// the firewall.
		next.Port = cur.Managed.Port
	}
	portChange := next.Port != cur.Managed.Port
	if next.Port != 0 && next.Port != cur.Port {
		unlock, err := s.openSSHPort(ctx, next.Port)
		defer unlock()
		if err != nil {
			return err
		}
	}
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	if err := w.ensureSSHDRuntimeDir(); err != nil {
		return err
	}
	txn := &fileTxn{root: w.Root}
	if err := w.writeSSHD(ctx, txn, next); err != nil {
		_ = txn.Rollback()
		return err
	}
	if !portChange {
		w.reloadSSH(ctx)
		return nil
	}
	newPort := w.SSHInfo(ctx).Port
	err = w.restartSSH(ctx)
	if err == nil && !w.waitListening(ctx, newPort) {
		err = errors.New("nothing listens on the new port")
	}
	if err != nil {
		_ = txn.Rollback()
		_ = w.restartSSH(context.WithoutCancel(ctx))
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "SSH did not start on port " + strconv.Itoa(newPort) + ", so the old port was kept: " + err.Error()}
	}
	s.refreshFail2ban(ctx)
	return nil
}

func (s *SecurityOps) checkSSHDChange(ctx context.Context, p agentproto.SSHDApplyParams) (agentproto.SSHDStatus, error) {
	if err := validSSHD(p.Settings, s.PanelPort); err != nil {
		return agentproto.SSHDStatus{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: err.Error()}
	}
	if !s.Stack.sshdInstalled() {
		return agentproto.SSHDStatus{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the SSH server (openssh-server) is not installed"}
	}
	cur := s.SSHDStatus(ctx)
	next := p.Settings
	keysOnly := next.PasswordAuth == "no" || next.PermitRootLogin == "prohibit-password" || next.PermitRootLogin == "no"
	if keysOnly && cur.RootKeys == 0 && !p.Force {
		return cur, &agentproto.Error{Code: agentproto.CodeConflict, Message: "root has no SSH key on this server, so root could no longer log in over SSH with a password; add your key to /root/.ssh/authorized_keys first"}
	}
	if next.Port != 0 && next.Port != cur.Port && s.Stack.portInUse(ctx, next.Port) {
		return cur, &agentproto.Error{Code: agentproto.CodeConflict, Message: "port " + strconv.Itoa(next.Port) + " is already in use on this server"}
	}
	return cur, nil
}

// openSSHPort opens the new port before sshd moves to it. Not while a
// firewall change waits for confirmation: its undo would remove the rule.
// The firewall stays locked until unlock.
func (s *SecurityOps) openSSHPort(ctx context.Context, port int) (unlock func(), err error) {
	if !s.ufwInstalled() {
		return func() {}, nil
	}
	s.fwMu.Lock()
	s.mu.Lock()
	pending := s.pending != nil
	s.mu.Unlock()
	if pending {
		return s.fwMu.Unlock, &agentproto.Error{Code: agentproto.CodeConflict, Message: "a firewall change is waiting for confirmation; confirm it (or let it undo itself) before changing the SSH port"}
	}
	if s.ufwActive(ctx) {
		spec := agentproto.FirewallRuleSpec{Action: "allow", Port: strconv.Itoa(port), Proto: "tcp", From: "any", Comment: "skpanel: SSH"}
		if out, err := s.Stack.run(ctx, "ufw", ufwArgs(spec)...); err != nil {
			return s.fwMu.Unlock, cmdError("opening port "+spec.Port+" in the firewall", out, err)
		}
	}
	return s.fwMu.Unlock, nil
}

// writeSSHD saves the choice with the drop-in, so both change or neither
// (the drop-in is rewritten from it on every site change), and has sshd
// check the result.
func (w *WebStack) writeSSHD(ctx context.Context, txn *fileTxn, next agentproto.SSHDSettings) error {
	b, _ := json.Marshal(next)
	if _, err := txn.Write(sshdSettingsFile, b, 0o640); err != nil {
		return err
	}
	if _, err := txn.Write(w.sshdDropIn(), SSHDConfig(next), 0o644); err != nil {
		return err
	}
	if out, err := w.run(ctx, w.OS.SSH.Daemon, "-t"); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the SSH server rejected the configuration, so nothing was changed: " + tail(out, 800, err)}
	}
	return nil
}

func (w *WebStack) waitListening(ctx context.Context, port int) bool {
	if w.Run != nil {
		return true // tests
	}
	for range 20 {
		if w.portInUse(ctx, port) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
	return false
}

func registerSSHDOps(s *Server, sec *SecurityOps) {
	s.Register(Op{Name: agentproto.OpSSHDStatus, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.SSHDStatus, error) {
		return sec.SSHDStatus(ctx), nil
	})})
	s.Register(Op{Name: agentproto.OpSSHDApply, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, p sshdApplyParams) (struct{}, error) {
		return struct{}{}, sec.SSHDApply(ctx, agentproto.SSHDApplyParams(p))
	})})
}
