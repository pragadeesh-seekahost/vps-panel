// Package support builds the support bundle: a .tar.gz with what SeekaHost
// support needs to diagnose a server (health checks, service states, recent
// logs, versions) and nothing secret. Passwords, keys and tokens are
// removed from every file; private keys, the panel's databases and backup
// credentials are never read.
package support

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	tw      *tar.Writer
	now     time.Time
	written []string
}

func (b *bundle) add(name string, data []byte) error {
	if len(data) > maxFile {
		data = append([]byte("[… earlier lines cut …]\n"), data[len(data)-maxFile:]...)
	}
	data = []byte(Redact(string(data)))
	hdr := &tar.Header{Name: "skpanel-support/" + name, Mode: 0o600, Size: int64(len(data)), ModTime: b.now, Typeflag: tar.TypeReg}
	if err := b.tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := b.tw.Write(data)
	b.written = append(b.written, name)
	return err
}

// Write streams the bundle to w as .tar.gz.
func Write(ctx context.Context, e Env, w io.Writer) error {
	zw := gzip.NewWriter(w)
	b := &bundle{tw: tar.NewWriter(zw), now: e.Now}
	run := func(name string, prog string, args ...string) error {
		out, err := e.Command(ctx, prog, args...)
		if err != nil && len(out) == 0 {
			out = []byte(err.Error() + "\n")
		}
		return b.add(name, out)
	}
	file := func(name, path string, tailLines int) error {
		data, err := os.ReadFile(filepath.Join(e.Root, path))
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			data = []byte(err.Error() + "\n")
		}
		if tailLines > 0 {
			data = tail(data, tailLines)
		}
		return b.add(name, data)
	}

	// What depends on the distribution comes from its profile; on a system
	// skpanel does not support, the bundle says why and skips those parts.
	profile, osErr := platform.Detect(e.Root)
	if osErr != nil {
		if err := b.add("system/unsupported.txt", []byte(osErr.Error()+"\n")); err != nil {
			return err
		}
	} else if err := systemSteps(ctx, profile, b, run, e.Command, e.Root); err != nil {
		return err
	}

	results := doctor.Run(ctx, e.Doctor)
	doc, _ := json.MarshalIndent(results, "", "  ")
	steps := []func() error{
		func() error { return b.add("doctor.json", doc) },
		func() error { return file("system/os-release", "/etc/os-release", 0) },
		func() error { return run("system/uname.txt", "uname", "-a") },
		func() error { return run("system/uptime.txt", "uptime") },
		func() error { return run("system/memory.txt", "free", "-m") },
		func() error { return run("system/disk.txt", "df", "-h", "-x", "tmpfs", "-x", "devtmpfs") },
		func() error { return run("system/inodes.txt", "df", "-i", "-x", "tmpfs", "-x", "devtmpfs") },
		func() error { return run("system/listening.txt", "ss", "-ltnup") },
		func() error { return run("system/failed-units.txt", "systemctl", "--failed", "--no-pager") },
		func() error {
			return run("logs/panel.txt", "journalctl", "-u", "skpanel.service", "-u", "skpanel-agent.service", "-n", "3000", "--no-pager", "-o", "short-iso")
		},
		func() error {
			return run("logs/updates.txt", "journalctl", "-u", "skpanel-update.service", "-n", "500", "--no-pager", "-o", "short-iso")
		},
		func() error {
			return run("logs/system-errors.txt", "journalctl", "-p", "err", "-n", "500", "--no-pager", "-o", "short-iso")
		},
		func() error { return file("logs/nginx-error.txt", "/var/log/nginx/error.log", 1000) },
		func() error {
			return file("logs/panel-sign-in-failures.txt", filepath.Join(e.Cfg.LogDir, "auth.log"), 300)
		},
		func() error {
			p := e.ConfigPath
			if p == "" {
				p = config.DefaultPath
			}
			cfg, _ := os.ReadFile(filepath.Join(e.Root, p))
			return b.add("config/config.toml", cfg)
		},
	}
	for _, step := range steps {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := step(); err != nil {
			return err
		}
	}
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
`, version.Version, e.Now.UTC().Format(time.RFC1123), strings.Join(b.written, "\n  "))
	if err := b.add("README.txt", []byte(readme)); err != nil {
		return err
	}
	if err := b.tw.Close(); err != nil {
		return err
	}
	return zw.Close()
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

// systemSteps adds the parts of the bundle that depend on the distribution.
func systemSteps(ctx context.Context, p *platform.Profile, b *bundle, run func(name, prog string, args ...string) error, command platform.Runner, root string) error {
	units := []string{"skpanel.service", "skpanel-agent.service", p.Services.WebServer + ".service", p.Services.Database + ".service", p.Services.Fail2ban + ".service"}
	pkgs := []string{}
	for _, c := range []platform.Component{platform.CompNginx, platform.CompMariaDB, platform.CompFail2ban, platform.CompFirewall, platform.CompClamAV, platform.CompOpenSSH} {
		pkgs = append(pkgs, p.MainPackage(c))
	}
	for _, v := range stack.PHPVersions {
		units = append(units, p.PHP.FPMUnit(v)+".service")
		pkgs = append(pkgs, p.PHP.FPMPackage(v))
	}
	steps := []func() error{
		func() error { return b.add("system/platform.txt", []byte(p.Key+" ("+p.Name+")\n")) },
		func() error {
			return run("system/services.txt", "systemctl", append([]string{"status", "--no-pager", "--lines=20"}, units...)...)
		},
		func() error {
			var out strings.Builder
			installed := p.PackageManager(command, root).Query(ctx, pkgs...)
			for _, name := range pkgs {
				v := "not installed"
				if pk := installed[name]; pk.Installed {
					v = pk.Version
				}
				fmt.Fprintf(&out, "%s %s\n", name, v)
			}
			return b.add("system/packages.txt", []byte(out.String()))
		},
		func() error { return run("system/nginx-test.txt", p.Web.Binary, "-t") },
		func() error {
			return run("logs/database.txt", "journalctl", "-u", p.Services.Database+".service", "-n", "300", "--no-pager", "-o", "short-iso")
		},
	}
	if p.Firewall == "ufw" {
		steps = append(steps, func() error { return run("system/firewall.txt", "ufw", "status", "verbose") })
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
