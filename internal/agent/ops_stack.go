package agent

import (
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
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sysinfo"
)

// WebStack installs and configures Nginx, PHP-FPM and MariaDB and manages
// the sites on them. Every path it touches is derived from validated site
// slugs and fixed locations in package stack.
type WebStack struct {
	// OS describes the distribution: packages, PHP layout, service names.
	// Everything that depends on the system asks it.
	OS *platform.Profile
	// Root prefixes every file path (tests use a temporary directory).
	Root string
	// Run executes a command and returns its combined output; tests replace it.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// Proc runs a program as a site's user (copies between sites); tests
	// replace it.
	Proc func(ctx context.Context, p Proc) ([]byte, error)
	// LookupUser returns a system user's uid and gid; tests replace it.
	LookupUser func(name string) (uid, gid int, err error)
	// Fetch replaces downloads in tests.
	Fetch func(ctx context.Context, url string) ([]byte, error)
	// FreeBytes replaces the free-space reading in tests.
	FreeBytes func(path string) (uint64, error)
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

// pkgs is the distribution's package manager. Callers hold aptMu for
// anything that changes packages.
func (w *WebStack) pkgs() platform.PackageManager {
	return w.OS.PackageManager(w.run, w.Root)
}

// packages reports the installed version of each package.
func (w *WebStack) packages(ctx context.Context, names ...string) map[string]agentproto.Package {
	res := map[string]agentproto.Package{}
	for name, p := range w.pkgs().Query(ctx, names...) {
		res[name] = agentproto.Package{Installed: p.Installed, Version: p.Version}
	}
	return res
}

func (w *WebStack) Status(ctx context.Context) agentproto.StackStatus {
	nginx, mariadb := w.OS.MainPackage(platform.CompNginx), w.OS.MainPackage(platform.CompMariaDB)
	names := []string{nginx, mariadb}
	for _, v := range stack.PHPVersions {
		names = append(names, w.OS.PHP.FPMPackage(v))
	}
	pk := w.packages(ctx, names...)
	st := agentproto.StackStatus{Codename: w.OS.OS.Codename, System: w.OS.Name, ExtraPHP: w.OS.PHP.Extra.Name, Nginx: pk[nginx], MariaDB: pk[mariadb]}
	for _, v := range stack.PHPVersions {
		p := pk[w.OS.PHP.FPMPackage(v)]
		st.PHP = append(st.PHP, agentproto.PHPStatus{Version: v, Installed: p.Installed, Package: p.Version, Native: w.OS.PHP.IsNative(v)})
	}
	_, err := os.Stat(w.path(stack.PanelConf))
	st.Configured = st.Nginx.Installed && err == nil
	if w.pgInstalled() {
		st.Postgres = agentproto.Package{Installed: true, Version: w.OS.Postgres.Version}
	} else {
		st.Postgres = agentproto.Package{}
	}
	return st
}

func (w *WebStack) pgInstalled() bool {
	if w.OS.Postgres.Version == "" {
		return false
	}
	_, err := os.Stat(w.path(w.OS.Postgres.BinDir() + "/postgres"))
	return err == nil
}

func (w *WebStack) phpInstalled(v string) bool {
	_, err := os.Stat(w.path(w.OS.PHP.FPMBinary(v)))
	return err == nil
}

func (w *WebStack) nginxInstalled() bool {
	_, err := os.Stat(w.path(w.OS.Web.Binary))
	return err == nil
}

// logStep records a command in an operation's log and turns its failure into
// the error the operation returns.
func logStep(log *bytes.Buffer, keep int) platform.Step {
	return func(what string, out []byte, err error) error {
		log.WriteString("$ " + what + "\n")
		log.Write(tailBytes(out, keep))
		if err != nil {
			return cmdError(what, out, err)
		}
		return nil
	}
}

var errNoNginx = &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "Nginx is not installed yet; install the web stack first"}

type stackInstallParams agentproto.StackInstallParams

func (p stackInstallParams) Validate() error {
	switch p.Component {
	case "nginx", "mariadb", "postgresql":
		if p.PHP != "" {
			return errors.New("php version only applies to the php component")
		}
		return nil
	case "php":
		return stack.ValidPHP(p.PHP)
	}
	return fmt.Errorf("component %q: want nginx, mariadb, postgresql or php", p.Component)
}

// Install installs one component and applies the panel's configuration.
func (w *WebStack) Install(ctx context.Context, p agentproto.StackInstallParams) (agentproto.CommandOutput, error) {
	need := map[string]uint64{"nginx": spaceNginx, "mariadb": spaceMariaDB, "postgresql": spaceMariaDB, "php": spacePHP}[p.Component]
	if err := w.requireFree("/", need, "install "+p.Component); err != nil {
		return agentproto.CommandOutput{}, err
	}
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := logStep(&log, 4000)
	if err := w.installPackages(ctx, p, step); err != nil {
		return agentproto.CommandOutput{Output: log.String()}, err
	}
	err := w.configureComponent(ctx, p, &log, step)
	if err == nil {
		unit := map[string]string{"nginx": w.OS.Services.WebServer, "mariadb": w.OS.Services.Database, "postgresql": w.OS.Services.PostgreSQL, "php": w.OS.PHP.FPMUnit(p.PHP)}[p.Component]
		if _, err = w.ensureRestart(ctx, unit); err == nil {
			log.WriteString("It starts again by itself if it ever stops or cannot start.\n")
		}
	}
	return agentproto.CommandOutput{Output: log.String()}, err
}

func (w *WebStack) installPackages(ctx context.Context, p agentproto.StackInstallParams, step platform.Step) error {
	pm := w.pkgs()
	var pkgs []string
	switch p.Component {
	case "nginx":
		pkgs = w.OS.Packages(platform.CompNginx)
	case "mariadb":
		pkgs = w.OS.Packages(platform.CompMariaDB)
	case "postgresql":
		pkgs = w.OS.Packages(platform.CompPostgreSQL)
	case "php":
		pkgs = w.OS.PHP.Packages(p.PHP)
		if !w.OS.PHP.IsNative(p.PHP) && !pm.HasRepo(w.OS.PHP.Extra) {
			if err := pm.AddRepo(ctx, step, w.OS.PHP.Extra); err != nil {
				return err
			}
		}
	}
	if err := pm.Refresh(ctx, step); err != nil {
		return err
	}
	return pm.Install(ctx, step, pkgs...)
}

func (w *WebStack) configureComponent(ctx context.Context, p agentproto.StackInstallParams, log *bytes.Buffer, step platform.Step) error {
	var err error
	var done string
	switch p.Component {
	case "nginx":
		w.cfgMu.Lock()
		err = w.configureNginx(ctx)
		w.cfgMu.Unlock()
		done = "Applied the panel's Nginx configuration."
	case "mariadb":
		err = w.configureMariaDB(ctx)
		done = "Tuned MariaDB for this server's memory."
	case "postgresql":
		_, err = w.DB.pg().configure(ctx)
		done = "PostgreSQL listens on this server only; websites cannot reach each other's databases."
	case "php":
		unit := w.OS.PHP.FPMUnit(p.PHP)
		out, rerr := w.run(ctx, "systemctl", "enable", "--now", unit+".service")
		return step("systemctl enable --now "+unit, out, rerr)
	}
	if err == nil && done != "" {
		log.WriteString(done + "\n")
	}
	return err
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
	return stack.Host{OS: w.OS, IPv6: err == nil}
}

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
	// The distribution's welcome site claims default_server; the panel's
	// default replaces it (on Ubuntu it is a symlink into sites-available,
	// which stays in place).
	if stock := w.OS.Web.StockSite; stock != "" {
		if _, err := os.Lstat(w.path(stock)); err == nil {
			if _, err := txn.Remove(stock); err != nil {
				return false, err
			}
			changed = true
		}
	}
	return changed, nil
}

// configureNginx writes the base configuration, checks it and reloads.
// The caller holds cfgMu.
func (w *WebStack) configureNginx(ctx context.Context) error {
	_, err := w.repairNginx(ctx)
	return err
}

// repairNginx puts the panel's shared Nginx files back, reloading only if
// one changed and otherwise making sure Nginx runs. It reports a change.
// The caller holds cfgMu.
func (w *WebStack) repairNginx(ctx context.Context) (bool, error) {
	txn := &fileTxn{root: w.Root}
	changed, err := w.writeBase(txn)
	if err != nil {
		_ = txn.Rollback()
		return false, err
	}
	if err := w.nginxTest(ctx); err != nil {
		_ = txn.Rollback()
		return false, err
	}
	if changed {
		return true, w.reload(ctx, w.OS.Services.WebServer)
	}
	return false, w.ensureRunning(ctx, w.OS.Services.WebServer)
}

func (w *WebStack) nginxTest(ctx context.Context) error {
	if out, err := w.run(ctx, w.OS.Web.Binary, "-t", "-q"); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "Nginx rejected the configuration: " + tail(out, 1500, err)}
	}
	return nil
}

// ensureRunning starts a service that is stopped; a running one is left alone.
func (w *WebStack) ensureRunning(ctx context.Context, unit string) error {
	if out, err := w.run(ctx, "systemctl", "start", unit+".service"); err != nil {
		return cmdError("starting "+unit, out, err)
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

func (w *WebStack) configureMariaDB(ctx context.Context) error {
	_, err := w.tuneMariaDB(ctx)
	return err
}

// tuneMariaDB writes the memory settings, restarting MariaDB only when they
// changed (and taking them back out if it will not start). It reports a change.
func (w *WebStack) tuneMariaDB(ctx context.Context) (bool, error) {
	pool := w.memBytes() / 4 >> 20 // a quarter of RAM, in MB
	pool = max(128, pool)
	conf := fmt.Sprintf(`# Managed by skpanel: sized for this server's memory.
[mysqld]
bind-address = 127.0.0.1
innodb_buffer_pool_size = %dM
max_connections = 150
`, pool)
	txn := &fileTxn{root: w.Root}
	changed, err := txn.Write(w.OS.Database.TuningFile, []byte(conf), 0o644)
	if err != nil || !changed {
		return false, err
	}
	unit := w.OS.Services.Database + ".service"
	if out, err := w.run(ctx, "systemctl", "restart", unit); err != nil {
		journal, _ := w.run(ctx, "journalctl", "-u", unit, "-n", "15", "--no-pager", "-o", "cat")
		_ = txn.Rollback()
		if _, rerr := w.run(ctx, "systemctl", "restart", unit); rerr == nil {
			return false, &agentproto.Error{Code: agentproto.CodeInternal, Message: "MariaDB did not start with the tuned settings, so they were removed and MariaDB runs with its defaults: " + tail(journal, 1200, err)}
		}
		return false, cmdError("starting MariaDB", append(append(out, '\n'), journal...), err)
	}
	return true, nil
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
	registerStagingOps(s, w)
	registerStatsOps(s, w)
}
