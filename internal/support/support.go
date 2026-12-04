// Package support builds the support bundle: a .tar.gz with what SeekaHost
// support needs to diagnose a server (health checks, service states, recent
// logs, versions) and nothing secret. Passwords, keys and tokens are
// removed from every file; private keys, the panel's databases and backup
// credentials are never read.
package support

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/doctor"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

const (
	maxFile    = 512 << 10 // per file, keeping the end
	cmdTimeout = 20 * time.Second
)

// Env is what the bundle reads; tests substitute it.
type Env struct {
	Cfg config.Config
	// ConfigPath is the panel's config file (copied, secrets removed).
	ConfigPath string
	Root       string // filesystem root, "/" in production
	Doctor     doctor.Env
	// Command runs a program and returns its combined output.
	Command func(ctx context.Context, name string, args ...string) ([]byte, error)
	Now     time.Time
}

// DefaultEnv reads the real server.
func DefaultEnv(cfg config.Config, configPath string) Env {
	return Env{
		Cfg: cfg, ConfigPath: configPath, Root: "/", Doctor: doctor.DefaultEnv(cfg), Now: time.Now(),
		Command: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			ctx, cancel := context.WithTimeout(ctx, cmdTimeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8", "SYSTEMD_COLORS=0", "SYSTEMD_PAGER="}
			cmd.WaitDelay = 2 * time.Second
			return cmd.CombinedOutput()
		},
	}
}

var (
	// key = value, key: value and "key": "value" where the key names a secret.
	secretAssign = regexp.MustCompile(`(?i)("?[A-Za-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|private[_-]?key|access[_-]?key|credential)[A-Za-z0-9_.-]*"?\s*[:=]\s*)("[^"]*"|'[^']*'|\S+)`)
	authHeader   = regexp.MustCompile(`(?i)((?:authorization|cookie|x-csrf-token)\s*:\s*)\S.*`)
	pemPrivate   = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
	urlUserinfo  = regexp.MustCompile(`([a-z][a-z0-9+.-]*://[^/\s:@]+:)[^@\s/]+@`)
	sessionToken = regexp.MustCompile(`__Host-skp_session=[^;\s]+`)
)

// Redact removes anything that looks like a secret.
func Redact(s string) string {
	s = pemPrivate.ReplaceAllString(s, "[private key removed]")
	s = secretAssign.ReplaceAllString(s, "${1}[removed]")
	s = authHeader.ReplaceAllString(s, "${1}[removed]")
	s = urlUserinfo.ReplaceAllString(s, "${1}[removed]@")
	return sessionToken.ReplaceAllString(s, "__Host-skp_session=[removed]")
}

type bundle struct {
	ctx     context.Context
	env     Env
	tw      *tar.Writer
	written []string
}

func (b *bundle) add(name string, data []byte) error {
	if len(data) > maxFile {
		data = append([]byte("[… earlier lines cut …]\n"), data[len(data)-maxFile:]...)
	}
	data = []byte(Redact(string(data)))
	hdr := &tar.Header{Name: "skpanel-support/" + name, Mode: 0o600, Size: int64(len(data)), ModTime: b.env.Now, Typeflag: tar.TypeReg}
	if err := b.tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := b.tw.Write(data)
	b.written = append(b.written, name)
	return err
}

// part is one file of the bundle: a command's output, or the last lines
// of a file (all of it when tail is 0).
type part struct {
	name string
	cmd  []string
	path string
	tail int
}

func run(name string, cmd ...string) part { return part{name: name, cmd: cmd} }

func journal(name string, lines string, args ...string) part {
	return run(name, append(append([]string{"journalctl"}, args...), "-n", lines, "--no-pager", "-o", "short-iso")...)
}

var commonParts = []part{
	{name: "system/os-release", path: "/etc/os-release"},
	run("system/uname.txt", "uname", "-a"),
	run("system/uptime.txt", "uptime"),
	run("system/memory.txt", "free", "-m"),
	run("system/disk.txt", "df", "-h", "-x", "tmpfs", "-x", "devtmpfs"),
	run("system/inodes.txt", "df", "-i", "-x", "tmpfs", "-x", "devtmpfs"),
	run("system/listening.txt", "ss", "-ltnup"),
	run("system/failed-units.txt", "systemctl", "--failed", "--no-pager"),
	journal("logs/panel.txt", "3000", "-u", "skpanel.service", "-u", "skpanel-agent.service"),
	journal("logs/updates.txt", "500", "-u", "skpanel-update.service"),
	journal("logs/system-errors.txt", "500", "-p", "err"),
	{name: "logs/nginx-error.txt", path: "/var/log/nginx/error.log", tail: 1000},
}

func (b *bundle) addParts(parts []part) error {
	for _, p := range parts {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		if err := b.addPart(p); err != nil {
			return err
		}
	}
	return nil
}

func (b *bundle) addPart(p part) error {
	if len(p.cmd) > 0 {
		out, err := b.env.Command(b.ctx, p.cmd[0], p.cmd[1:]...)
		if err != nil && len(out) == 0 {
			out = []byte(err.Error() + "\n")
		}
		return b.add(p.name, out)
	}
	data, err := os.ReadFile(filepath.Join(b.env.Root, p.path))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		data = []byte(err.Error() + "\n")
	}
	if p.tail > 0 {
		data = tail(data, p.tail)
	}
	return b.add(p.name, data)
}

// Write streams the bundle to w as .tar.gz.
func Write(ctx context.Context, e Env, w io.Writer) error {
	zw := gzip.NewWriter(w)
	b := &bundle{ctx: ctx, env: e, tw: tar.NewWriter(zw)}
	// What depends on the distribution comes from its profile; on a system
	// skpanel does not support, the bundle says why and skips those parts.
	profile, osErr := platform.Detect(e.Root)
	if osErr != nil {
		if err := b.add("system/unsupported.txt", []byte(osErr.Error()+"\n")); err != nil {
			return err
		}
	} else if err := b.addSystem(profile); err != nil {
		return err
	}
	doc, _ := json.MarshalIndent(doctor.Run(ctx, e.Doctor), "", "  ")
	if err := b.add("doctor.json", doc); err != nil {
		return err
	}
	parts := append(slices.Clone(commonParts), part{name: "logs/panel-sign-in-failures.txt", path: filepath.Join(e.Cfg.LogDir, "auth.log"), tail: 300})
	if err := b.addParts(parts); err != nil {
		return err
	}
	cfg, _ := os.ReadFile(filepath.Join(e.Root, cmp.Or(e.ConfigPath, config.DefaultPath)))
	if err := b.add("config/config.toml", cfg); err != nil {
		return err
	}
	if err := b.addReadme(); err != nil {
		return err
	}
	if err := b.tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

func (b *bundle) addReadme() error {
	sort.Strings(b.written)
	readme := fmt.Sprintf(`skpanel support bundle
Panel version: %s
Created: %s

This file helps SeekaHost support find out what is wrong with the panel or
its services. It holds health checks, service states, versions and recent
logs. Passwords, keys and tokens were removed from every file; private keys,
the panel's databases, website files and backup credentials are never
included.

Files:
  %s
`, version.Version, b.env.Now.UTC().Format(time.RFC1123), strings.Join(b.written, "\n  "))
	return b.add("README.txt", []byte(readme))
}

func tail(data []byte, lines int) []byte {
	data = bytes.TrimRight(data, "\n")
	n := 0
	for i := len(data) - 1; i >= 0; i-- {
		if data[i] == '\n' {
			n++
			if n == lines {
				return append(data[i+1:], '\n')
			}
		}
	}
	return append(data, '\n')
}

// addSystem adds the parts of the bundle that depend on the distribution.
func (b *bundle) addSystem(p *platform.Profile) error {
	units := []string{"skpanel.service", "skpanel-agent.service", p.Services.WebServer + ".service", p.Services.Database + ".service", p.Services.Fail2ban + ".service"}
	pkgs := []string{}
	for _, c := range []platform.Component{platform.CompNginx, platform.CompMariaDB, platform.CompFail2ban, platform.CompFirewall, platform.CompClamAV, platform.CompOpenSSH} {
		pkgs = append(pkgs, p.MainPackage(c))
	}
	for _, v := range stack.PHPVersions {
		units = append(units, p.PHP.FPMUnit(v)+".service")
		pkgs = append(pkgs, p.PHP.FPMPackage(v))
	}
	if err := b.add("system/platform.txt", []byte(p.Key+" ("+p.Name+")\n")); err != nil {
		return err
	}
	if err := b.addPart(run("system/services.txt", append([]string{"systemctl", "status", "--no-pager", "--lines=20"}, units...)...)); err != nil {
		return err
	}
	if err := b.addPackages(p, pkgs); err != nil {
		return err
	}
	parts := []part{
		run("system/nginx-test.txt", p.Web.Binary, "-t"),
		journal("logs/database.txt", "300", "-u", p.Services.Database+".service"),
	}
	if p.Firewall == "ufw" {
		parts = append(parts, run("system/firewall.txt", "ufw", "status", "verbose"))
	}
	return b.addParts(parts)
}

func (b *bundle) addPackages(p *platform.Profile, pkgs []string) error {
	var out strings.Builder
	installed := p.PackageManager(b.env.Command, b.env.Root).Query(b.ctx, pkgs...)
	for _, name := range pkgs {
		v := "not installed"
		if pk := installed[name]; pk.Installed {
			v = pk.Version
		}
		fmt.Fprintf(&out, "%s %s\n", name, v)
	}
	return b.add("system/packages.txt", []byte(out.String()))
}
