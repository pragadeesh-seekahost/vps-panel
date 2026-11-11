package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sysinfo"
)

// WebStack installs and configures Nginx, PHP-FPM and MariaDB and manages
// the sites on them. Every path it touches is derived from validated site
// slugs and fixed locations in package stack.
type WebStack struct {
	// Root prefixes every file path (tests use a temporary directory).
	Root string
	// Run executes a command and returns its combined output; tests replace it.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// LookupUser returns a system user's uid and gid; tests replace it.
	LookupUser func(name string) (uid, gid int, err error)
	// FetchURL downloads a file (Node.js); tests replace it.
	FetchURL func(ctx context.Context, url string) ([]byte, error)
	// Uptime and Now replace /proc/uptime and the clock in tests.
	Uptime func() (time.Duration, error)
	Now    func() time.Time
	// MemBytes is the server's RAM, used to size PHP and MariaDB.
	MemBytes uint64
	// DB manages the sites' databases (removed with the site).
	DB *DBOps

	// rootUID owns root-owned files; tests set it to their own uid.
	rootUID int
	// socketWait bounds the wait for a new PHP-FPM socket (default 10s).
	socketWait time.Duration

	aptMu sync.Mutex // one package operation at a time
	cfgMu sync.Mutex // one configuration change at a time
}

func (w *WebStack) path(p string) string { return filepath.Join(w.Root, p) }

func (w *WebStack) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if w.Run != nil {
		return w.Run(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8"}
	cmd.WaitDelay = 5 * time.Second
	return cmd.CombinedOutput()
}

// cmdError turns a failed command into a message the panel can show.
func cmdError(what string, out []byte, err error) error {
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: fmt.Sprintf("%s failed: %s", what, tail(out, 1500, err))}
}

func tail(out []byte, n int, err error) string {
	s := strings.TrimSpace(string(out))
	if s == "" && err != nil {
		s = err.Error()
	}
	if len(s) > n {
		s = "…" + s[len(s)-n:]
	}
	return s
}

func (w *WebStack) memBytes() uint64 {
	if w.MemBytes > 0 {
		return w.MemBytes
	}
	if info, err := sysinfo.Read("/"); err == nil && info.MemTotalBytes > 0 {
		return info.MemTotalBytes
	}
	return 4 << 30
}

func (w *WebStack) codename() string {
	data, err := os.ReadFile(w.path("/etc/os-release"))
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "VERSION_CODENAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// packages queries dpkg for the installed version of each package.
func (w *WebStack) packages(ctx context.Context, names ...string) map[string]agentproto.Package {
	res := map[string]agentproto.Package{}
	args := append([]string{"-W", "-f", "${Package}|${db:Status-Abbrev}|${Version}\n"}, names...)
	// dpkg-query exits 1 when some packages are unknown but still lists the rest.
	out, _ := w.run(ctx, "dpkg-query", args...)
	for line := range strings.SplitSeq(string(out), "\n") {
		parts := strings.Split(line, "|")
		if len(parts) != 3 {
			continue
		}
		if strings.HasPrefix(parts[1], "ii") {
			res[parts[0]] = agentproto.Package{Installed: true, Version: parts[2]}
		}
	}
	return res
}

func phpPackage(v string) string { return "php" + v + "-fpm" }

func (w *WebStack) Status(ctx context.Context) agentproto.StackStatus {
	names := []string{"nginx", "mariadb-server"}
	for _, v := range stack.PHPVersions {
		names = append(names, phpPackage(v))
	}
	pk := w.packages(ctx, names...)
	code := w.codename()
	st := agentproto.StackStatus{Codename: code, Nginx: pk["nginx"], MariaDB: pk["mariadb-server"]}
	for _, v := range stack.PHPVersions {
		p := pk[phpPackage(v)]
		st.PHP = append(st.PHP, agentproto.PHPStatus{Version: v, Installed: p.Installed, Package: p.Version, Native: stack.NativePHP[code] == v})
	}
	_, err := os.Stat(w.path(stack.PanelConf))
	st.Configured = st.Nginx.Installed && err == nil
	return st
}

func (w *WebStack) phpInstalled(v string) bool {
	_, err := os.Stat(w.path(stack.FPMBinary(v)))
	return err == nil
}

func (w *WebStack) nginxInstalled() bool {
	_, err := os.Stat(w.path("/usr/sbin/nginx"))
	return err == nil
}

// apt runs apt-get in a transient systemd unit, so package scripts get a
// clean environment instead of inheriting the agent's sandbox, and an
// install is not cut off if the agent restarts. needrestart is suspended so
// an install never restarts unrelated services behind the owner's back.
func (w *WebStack) apt(ctx context.Context, args ...string) ([]byte, error) {
	base := []string{"--quiet", "--wait", "--pipe", "--collect", "--service-type=exec",
		"--unit=skpanel-apt-" + randomSuffix(),
		"--setenv=DEBIAN_FRONTEND=noninteractive", "--setenv=NEEDRESTART_SUSPEND=1",
		"--", "apt-get", "-q", "-o", "DPkg::Lock::Timeout=600"}
	return w.run(ctx, "systemd-run", append(base, args...)...)
}

func randomSuffix() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

var errNoNginx = &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "Nginx is not installed yet; install the web stack first"}

type stackInstallParams agentproto.StackInstallParams

func (p stackInstallParams) Validate() error {
	switch p.Component {
	case "nginx", "mariadb":
		if p.PHP != "" {
			return errors.New("php version only applies to the php component")
		}
		return nil
	case "php":
		return stack.ValidPHP(p.PHP)
	}
	return fmt.Errorf("component %q: want nginx, mariadb or php", p.Component)
}

// Install installs one component and applies the panel's configuration.
func (w *WebStack) Install(ctx context.Context, p agentproto.StackInstallParams) (agentproto.CommandOutput, error) {
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := func(what string, out []byte, err error) error {
		log.WriteString("$ " + what + "\n")
		log.Write(tailBytes(out, 4000))
		if err != nil {
			return cmdError(what, out, err)
		}
		return nil
	}

	var pkgs []string
	switch p.Component {
	case "nginx":
		pkgs = []string{"nginx"}
	case "mariadb":
		pkgs = []string{"mariadb-server", "mariadb-client"}
	case "php":
		v := p.PHP
		for _, ext := range []string{"fpm", "cli", "common", "mysql", "curl", "gd", "mbstring", "xml", "zip", "intl", "bcmath", "opcache", "readline"} {
			pkgs = append(pkgs, "php"+v+"-"+ext)
		}
		if stack.NativePHP[w.codename()] != v && !w.hasOndrejPPA() {
			if _, err := os.Stat(w.path("/usr/bin/add-apt-repository")); err != nil {
				out, err := w.apt(ctx, "update")
				if err := step("apt-get update", out, err); err != nil {
					return agentproto.CommandOutput{Output: log.String()}, err
				}
				out, err = w.apt(ctx, "install", "-y", "--no-install-recommends", "software-properties-common")
				if err := step("apt-get install software-properties-common", out, err); err != nil {
					return agentproto.CommandOutput{Output: log.String()}, err
				}
			}
			out, err := w.run(ctx, "add-apt-repository", "-y", "--no-update", "ppa:ondrej/php")
			if err := step("add-apt-repository ppa:ondrej/php", out, err); err != nil {
				return agentproto.CommandOutput{Output: log.String()}, err
			}
		}
	}

	out, err := w.apt(ctx, "update")
	if err := step("apt-get update", out, err); err != nil {
		return agentproto.CommandOutput{Output: log.String()}, err
	}
	args := append([]string{"install", "-y", "--no-install-recommends",
		"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}, pkgs...)
	out, err = w.apt(ctx, args...)
	if err := step("apt-get install "+strings.Join(pkgs, " "), out, err); err != nil {
		return agentproto.CommandOutput{Output: log.String()}, err
	}

	switch p.Component {
	case "nginx":
		w.cfgMu.Lock()
		err = w.configureNginx(ctx)
		w.cfgMu.Unlock()
		if err == nil {
			log.WriteString("Applied the panel's Nginx configuration.\n")
		}
	case "mariadb":
		err = w.configureMariaDB(ctx)
		if err == nil {
			log.WriteString("Tuned MariaDB for this server's memory.\n")
		}
	case "php":
		out, err = w.run(ctx, "systemctl", "enable", "--now", stack.FPMUnit(p.PHP)+".service")
		err = step("systemctl enable --now "+stack.FPMUnit(p.PHP), out, err)
	}
	return agentproto.CommandOutput{Output: log.String()}, err
}

func tailBytes(b []byte, n int) []byte {
	if len(b) > n {
		b = append([]byte("…"), b[len(b)-n:]...)
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	return b
}

func (w *WebStack) hasOndrejPPA() bool {
	m, _ := filepath.Glob(w.path("/etc/apt/sources.list.d/ondrej-ubuntu-php*"))
	return len(m) > 0
}

// baseNginxFiles are the panel's shared Nginx files.
func baseNginxFiles(h stack.Host) map[string][]byte {
	return map[string][]byte{
		stack.PanelConf:   stack.PanelNginxConf(),
		stack.ACMESnippet: stack.ACMESnippetConf(),
		stack.DefaultSite: stack.DefaultSiteConf(h),
	}
}

// host describes this server for config rendering.
func (w *WebStack) host() stack.Host {
	_, err := os.Stat(w.path("/proc/net/if_inet6"))
	return stack.Host{IPv6: err == nil}
}

// stockDefaultSite is Ubuntu's welcome-page site (normally a symlink to
// sites-available/default, which stays in place).
const stockDefaultSite = "/etc/nginx/sites-enabled/default"

// writeBase writes the shared Nginx files into txn and reports whether any changed.
func (w *WebStack) writeBase(txn *fileTxn) (bool, error) {
	changed := false
	for _, dir := range []string{stack.SitesDir, stack.ACMERoot + "/.well-known/acme-challenge"} {
		if err := os.MkdirAll(w.path(dir), 0o755); err != nil {
			return false, err
		}
	}
	paths := make([]string, 0, 3)
	files := baseNginxFiles(w.host())
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		c, err := txn.Write(p, files[p], 0o644)
		if err != nil {
			return false, err
		}
		changed = changed || c
	}
	// Ubuntu's welcome site claims default_server; the panel's default replaces it.
	if _, err := os.Lstat(w.path(stockDefaultSite)); err == nil {
		if _, err := txn.Remove(stockDefaultSite); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

// configureNginx writes the base configuration, checks it and reloads.
// The caller holds cfgMu.
func (w *WebStack) configureNginx(ctx context.Context) error {
	txn := &fileTxn{root: w.Root}
	changed, err := w.writeBase(txn)
	if err != nil {
		_ = txn.Rollback()
		return err
	}
	if err := w.nginxTest(ctx); err != nil {
		_ = txn.Rollback()
		return err
	}
	if changed {
		return w.reload(ctx, "nginx")
	}
	return nil
}

func (w *WebStack) nginxTest(ctx context.Context) error {
	if out, err := w.run(ctx, "nginx", "-t", "-q"); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "Nginx rejected the configuration: " + tail(out, 1500, err)}
	}
	return nil
}

// reload applies new configuration, starting the service if it is stopped.
func (w *WebStack) reload(ctx context.Context, unit string) error {
	if out, err := w.run(ctx, "systemctl", "reload-or-restart", unit+".service"); err != nil {
		return cmdError("reloading "+unit, out, err)
	}
	return nil
}

const mariadbTuning = "/etc/mysql/mariadb.conf.d/90-skpanel.cnf"

func (w *WebStack) configureMariaDB(ctx context.Context) error {
	pool := w.memBytes() / 4 >> 20 // a quarter of RAM, in MB
	pool = max(128, pool)
	conf := fmt.Sprintf(`# Managed by skpanel: sized for this server's memory.
[mysqld]
bind-address = 127.0.0.1
innodb_buffer_pool_size = %dM
max_connections = 150
`, pool)
	txn := &fileTxn{root: w.Root}
	changed, err := txn.Write(mariadbTuning, []byte(conf), 0o644)
	if err != nil || !changed {
		return err
	}
	if out, err := w.run(ctx, "systemctl", "restart", "mariadb.service"); err != nil {
		journal, _ := w.run(ctx, "journalctl", "-u", "mariadb.service", "-n", "15", "--no-pager", "-o", "cat")
		_ = txn.Rollback()
		if _, rerr := w.run(ctx, "systemctl", "restart", "mariadb.service"); rerr == nil {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: "MariaDB did not start with the tuned settings, so they were removed and MariaDB runs with its defaults: " + tail(journal, 1200, err)}
		}
		return cmdError("starting MariaDB", append(append(out, '\n'), journal...), err)
	}
	return nil
}

func registerStackOps(s *Server, w *WebStack) {
	s.Register(Op{
		Name: agentproto.OpStackStatus,
		Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.StackStatus, error) {
			return w.Status(ctx), nil
		}),
	})
	s.Register(Op{
		Name:    agentproto.OpStackInstall,
		Timeout: 25 * time.Minute,
		Handle: Typed(func(ctx context.Context, p stackInstallParams) (agentproto.CommandOutput, error) {
			return w.Install(ctx, agentproto.StackInstallParams(p))
		}),
	})
	registerSiteOps(s, w)
	registerAppOps(s, w)
}
