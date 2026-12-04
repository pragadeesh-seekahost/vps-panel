package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sshkeys"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const (
	// sshdDropInName sorts before cloud-init's 50-cloud-init.conf, so its
	// Match blocks are read before any global setting that would otherwise
	// win (sshd uses the first value it reads for each keyword).
	sshdDropInName = "10-skpanel.conf"
	// sshKeyDir holds each site user's keys, root-owned and outside the
	// chroot, so a site user can never change who may log in. sshd reads
	// authorized keys with the user's identity, so the directory must be
	// traversable by everyone (unlike /etc/skpanel, which is 0750).
	sshKeyDir = "/etc/ssh/skpanel_keys"

	groupSFTP     = "skp-sftp"
	groupShell    = "skp-shell"
	groupPassword = "skp-password"

	maxSSHKeys = 50
)

// SSHDConfig is the panel's sshd drop-in. Site users log in only with the
// keys the panel manages, with password logins only when switched on per
// site; SFTP users are locked into their site's home.
//
// Server-wide settings chosen in Security > SSH come first: sshd uses the
// first value it reads, and this file is read before the rest.
func SSHDConfig(global agentproto.SSHDSettings) []byte {
	var g strings.Builder
	if global.Port > 0 {
		fmt.Fprintf(&g, "Port %d\n", global.Port)
	}
	if global.PermitRootLogin != "" {
		g.WriteString("PermitRootLogin " + global.PermitRootLogin + "\n")
	}
	if global.PasswordAuth != "" {
		g.WriteString("PasswordAuthentication " + global.PasswordAuth + "\n")
		g.WriteString("KbdInteractiveAuthentication " + global.PasswordAuth + "\n")
	}
	head := "# Managed by skpanel. Changes here are overwritten.\n"
	if g.Len() > 0 {
		head += "# Server-wide settings (Security > SSH):\n" + g.String() + "\n"
	}
	return []byte(head + `# SSH and SFTP access for site users. Only users in the skp-* groups are
# affected; root and other accounts keep the server-wide settings.
Match Group ` + groupPassword + `
    PasswordAuthentication yes
    KbdInteractiveAuthentication yes

Match Group ` + groupSFTP + `,` + groupShell + `
    AuthorizedKeysFile ` + sshKeyDir + `/%u.keys
    PasswordAuthentication no
    KbdInteractiveAuthentication no
    AllowTcpForwarding no
    AllowAgentForwarding no
    AllowStreamLocalForwarding no
    X11Forwarding no
    PermitTunnel no
    PermitUserRC no

Match Group ` + groupSFTP + `
    ChrootDirectory %h
    ForceCommand internal-sftp -d /public
`)
}

func sshKeyFile(slug string) string { return sshKeyDir + "/" + stack.SystemUser(slug) + ".keys" }

type sshApplyParams agentproto.SSHApplyParams

func (p sshApplyParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	switch p.Mode {
	case "none", "sftp", "shell":
	default:
		return errors.New("mode must be none, sftp or shell")
	}
	if len(p.Keys) > maxSSHKeys {
		return fmt.Errorf("at most %d keys per site", maxSSHKeys)
	}
	for _, k := range p.Keys {
		if _, err := sshkeys.Parse(k); err != nil {
			return err
		}
	}
	if p.Password != "" && (len(p.Password) < 12 || len(p.Password) > 128 || strings.ContainsAny(p.Password, ":\n\r\x00")) {
		return errors.New("passwords need 12-128 characters and no colon or line breaks")
	}
	return nil
}

func (w *WebStack) sshdInstalled() bool {
	_, err := os.Stat(w.path(w.OS.SSH.Daemon))
	return err == nil
}

// ensureSSHBase writes the drop-in and groups, checks the whole sshd
// configuration and reloads sshd. A config sshd rejects is never left in
// place: SSH is how the owner reaches the server.
func (w *WebStack) ensureSSHBase(ctx context.Context) error {
	_, err := w.repairSSHBase(ctx)
	return err
}

// repairSSHBase is ensureSSHBase reporting whether the drop-in changed.
func (w *WebStack) repairSSHBase(ctx context.Context) (bool, error) {
	if !w.sshdInstalled() {
		return false, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the SSH server (openssh-server) is not installed"}
	}
	for _, g := range []string{groupSFTP, groupShell, groupPassword} {
		if out, err := w.run(ctx, "groupadd", "--force", "--system", g); err != nil {
			return false, cmdError("creating group "+g, out, err)
		}
	}
	if err := os.MkdirAll(w.path(w.OS.SSH.DropInDir), 0o755); err != nil {
		return false, err
	}
	if _, err := ensureDir(w.path(sshKeyDir), w.rootUID, -1, 0o755); err != nil {
		return false, err
	}
	if err := w.ensureSSHDRuntimeDir(); err != nil {
		return false, err
	}
	txn := &fileTxn{root: w.Root}
	changed, err := txn.Write(w.sshdDropIn(), SSHDConfig(w.sshdGlobal()), 0o644)
	if err != nil || !changed {
		return false, err
	}
	if out, err := w.run(ctx, w.OS.SSH.Daemon, "-t"); err != nil {
		_ = txn.Rollback()
		return false, &agentproto.Error{Code: agentproto.CodeInternal, Message: "the SSH server rejected the configuration, so nothing was changed: " + tail(out, 800, err)}
	}
	w.reloadSSH(ctx)
	return true, nil
}

// sshdDropIn is the panel's sshd configuration file.
func (w *WebStack) sshdDropIn() string { return w.OS.SSH.DropInDir + "/" + sshdDropInName }

// ensureSSHDRuntimeDir creates sshd's privilege separation directory.
// systemd makes it only while the SSH service runs, so on socket-activated
// servers (Ubuntu 24.04) `sshd -t` and `sshd -T` fail without it.
func (w *WebStack) ensureSSHDRuntimeDir() error {
	dir := w.OS.SSH.RuntimeDir
	_, err := ensureDir(w.path(dir), w.rootUID, -1, 0o755)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(w.path(filepath.Dir(dir)), 0o755); err != nil {
			return err
		}
		_, err = ensureDir(w.path(dir), w.rootUID, -1, 0o755)
	}
	return err
}

// reloadSSH applies sshd configuration when the SSH service runs; a
// socket-activated sshd (Ubuntu 24.04) reads it per connection anyway.
// The configuration was checked with sshd -t, so a failed reload means the
// service is stopping or restarting, which also picks the file up.
func (w *WebStack) reloadSSH(ctx context.Context) {
	unit := w.OS.Services.SSH + ".service"
	if _, err := w.run(ctx, "systemctl", "is-active", "--quiet", unit); err == nil {
		_, _ = w.run(ctx, "systemctl", "reload", unit)
	}
}

// ApplySSH sets a site user's login mode, keys and password.
func (w *WebStack) ApplySSH(ctx context.Context, p agentproto.SSHApplyParams) error {
	if _, _, err := w.siteUser(p.Slug); err != nil {
		return err
	}
	if err := w.ensureSSHBase(ctx); err != nil {
		return err
	}
	user := stack.SystemUser(p.Slug)

	var keys bytes.Buffer
	keys.WriteString("# Managed by skpanel. Add keys in the panel.\n")
	if p.Mode != "none" {
		for _, k := range p.Keys {
			key, _ := sshkeys.Parse(k)
			keys.WriteString("no-agent-forwarding,no-port-forwarding,no-X11-forwarding " + key.Line + "\n")
		}
	}
	if err := atomicfile.Write(w.path(sshKeyFile(p.Slug)), keys.Bytes(), 0o644); err != nil {
		return err
	}

	var groups []string
	shell := w.OS.SSH.NoLogin
	switch p.Mode {
	case "sftp":
		groups = append(groups, groupSFTP)
	case "shell":
		groups = append(groups, groupShell)
		shell = "/bin/bash"
	}
	if p.Mode != "none" && p.PasswordAuth {
		groups = append(groups, groupPassword)
	}
	if p.Password != "" {
		out, err := w.runInput(ctx, user+":"+p.Password+"\n", "chpasswd")
		if err != nil {
			return cmdError("setting the password", out, err)
		}
	}
	if !p.PasswordAuth {
		// "!" is what useradd sets: no password can match it, keys still work.
		if out, err := w.run(ctx, "usermod", "--password", "!", user); err != nil {
			return cmdError("disabling the password", out, err)
		}
	}
	if out, err := w.run(ctx, "usermod", "--shell", shell, "--groups", strings.Join(groups, ","), user); err != nil {
		return cmdError("updating the user's access", out, err)
	}
	return nil
}

// runInput runs a command with input on stdin (the password never appears
// in a process list).
func (w *WebStack) runInput(ctx context.Context, input, name string, args ...string) ([]byte, error) {
	if w.Run != nil {
		return w.Run(ctx, name, append(args, "<<stdin>>")...)
	}
	var out bytes.Buffer
	stderr, err := runProc(ctx, Proc{Name: name, Args: args, Stdin: strings.NewReader(input), Stdout: &out, UID: -1})
	return append(out.Bytes(), stderr...), err
}

// SSHInfo reports whether sshd is installed and the port it listens on.
func (w *WebStack) SSHInfo(ctx context.Context) agentproto.SSHInfo {
	info := agentproto.SSHInfo{Installed: w.sshdInstalled(), Port: 22}
	if !info.Installed {
		return info
	}
	_ = w.ensureSSHDRuntimeDir()
	out, err := w.run(ctx, w.OS.SSH.Daemon, "-T")
	if err != nil {
		return info
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "port "); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				info.Port = n
				break
			}
		}
	}
	return info
}

func (w *WebStack) removeSSH(slug string) {
	_ = os.Remove(w.path(sshKeyFile(slug)))
}

func registerSSHOps(s *Server, w *WebStack) {
	s.Register(Op{Name: agentproto.OpSSHApply, Timeout: time.Minute, Handle: Typed(func(ctx context.Context, p sshApplyParams) (struct{}, error) {
		return struct{}{}, w.ApplySSH(ctx, agentproto.SSHApplyParams(p))
	})})
	s.Register(Op{Name: agentproto.OpSSHInfo, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.SSHInfo, error) {
		return w.SSHInfo(ctx), nil
	})})
}
