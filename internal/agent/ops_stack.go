package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sysinfo"
	"github.com/pragadeesh-seekahost/vps-panel/internal/tlsutil"
)

type WebStack struct {
	OS         *platform.Profile
	Root       string
	Run        func(ctx context.Context, name string, args ...string) ([]byte, error)
	Proc       func(ctx context.Context, p Proc) ([]byte, error)
	LookupUser func(name string) (uid, gid int, err error)
	Fetch      func(ctx context.Context, url string) ([]byte, error)
	FreeBytes  func(path string) (uint64, error)
	Uptime     func() (time.Duration, error)
	Now        func() time.Time
	MemBytes   uint64
	DB         *DBOps

	rootUID    int
	socketWait time.Duration
	reloadWait time.Duration

	aptMu    sync.Mutex
	cfgMu    sync.Mutex
	phpOffer phpOffer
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

func (w *WebStack) pkgs() platform.PackageManager {
	return w.OS.PackageManager(w.run, w.Root)
}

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
		st.PHP = append(st.PHP, agentproto.PHPStatus{Version: v, Installed: p.Installed, Package: p.Version, Native: w.OS.PHP.IsNative(v),
			Recommended: v == w.OS.PHP.Recommended,
			Available:   p.Installed || w.phpAvailable(ctx, v), SecurityUntil: stack.PHPSecurityUntil(v).Format(time.DateOnly)})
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

func (w *WebStack) Install(ctx context.Context, p agentproto.StackInstallParams) (agentproto.CommandOutput, error) {
	if p.Component == "php" && !w.phpAvailable(ctx, p.PHP) {
		return agentproto.CommandOutput{}, w.phpUnavailable(p.PHP)
	}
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
		if err := step("systemctl enable --now "+unit, out, rerr); err != nil {
			return err
		}
		// PHP works without Composer, so a failed download does not undo the install; the server
		// repair tries again.
		if _, err := w.ensureComposer(ctx); err != nil {
			log.WriteString("Composer is not installed yet (" + err.Error() + `); "Repair everything" on the Websites page tries again.` + "\n")
		} else {
			log.WriteString("Composer " + ComposerVersion + " is ready in website terminals and cron jobs.\n")
		}
		return nil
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

func baseNginxFiles(h stack.Host) map[string][]byte {
	return map[string][]byte{
		stack.PanelConf:   stack.PanelNginxConf(),
		stack.ACMESnippet: stack.ACMESnippetConf(),
		stack.DefaultSite: stack.DefaultSiteConf(h),
	}
}

func (w *WebStack) host() stack.Host {
	_, err := os.Stat(w.path("/proc/net/if_inet6"))
	return stack.Host{OS: w.OS, IPv6: err == nil}
}

func (w *WebStack) writeBase(txn *fileTxn) (bool, error) {
	changed, err := w.ensureDefaultCert()
	if err != nil {
		return false, err
	}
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
	// On Ubuntu the welcome site is a symlink into sites-available, which stays.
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

func (w *WebStack) configureNginx(ctx context.Context) error {
	_, err := w.repairNginx(ctx)
	return err
}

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

func (w *WebStack) ensureRunning(ctx context.Context, unit string) error {
	if out, err := w.run(ctx, "systemctl", "start", unit+".service"); err != nil {
		return w.unitError(ctx, "starting "+unit, unit+".service", out, err)
	}
	return nil
}

// systemctl only points at the journal; the error carries the service's own last lines and, when
// the service could not open its port, names the programs that hold it.
func (w *WebStack) unitError(ctx context.Context, what, unit string, out []byte, err error) error {
	journal, _ := w.run(ctx, "journalctl", "-u", unit, "-n", "15", "--no-pager", "-o", "cat")
	msg := append(append(out, '\n'), journal...)
	if holders := w.portHolders(ctx, journal); holders != "" {
		msg = append(append(msg, '\n'), holders...)
	}
	return cmdError(what, msg, err)
}

var (
	// Error 98 is "address already in use"; some Nginx builds print it as "Unknown error".
	portInUse   = regexp.MustCompile(`bind\(\) to \S+:(\d+) failed \(98: `)
	portProcess = regexp.MustCompile(`\("([^"]+)",pid=(\d+)`)
)

func (w *WebStack) portHolders(ctx context.Context, journal []byte) string {
	var lines []string
	seen := map[string]bool{}
	for _, m := range portInUse.FindAllSubmatch(journal, -1) {
		port := string(m[1])
		if seen[port] {
			continue
		}
		seen[port] = true
		listening, _ := w.run(ctx, "ss", "-Hltnp", "sport = :"+port)
		var names []string
		pids := map[string][]string{}
		for _, p := range portProcess.FindAllSubmatch(listening, -1) {
			name, pid := string(p[1]), string(p[2])
			if !slices.Contains(pids[name], pid) {
				if pids[name] == nil {
					names = append(names, name)
				}
				pids[name] = append(pids[name], pid)
			}
		}
		if len(names) == 0 {
			lines = append(lines, "Port "+port+" is free again now: the program that held it has stopped.")
			continue
		}
		var who []string
		for _, n := range names {
			who = append(who, fmt.Sprintf("%s (process %s)", n, strings.Join(pids[n], ", ")))
		}
		lines = append(lines, "Port "+port+" is in use by "+strings.Join(who, ", ")+".")
	}
	return strings.Join(lines, "\n")
}

func (w *WebStack) reload(ctx context.Context, unit string) error {
	nginx := unit == w.OS.Services.WebServer
	var before map[int]bool
	if nginx {
		_, before = w.nginxWorkers()
	}
	if out, err := w.run(ctx, "systemctl", "reload-or-restart", unit+".service"); err != nil {
		return w.unitError(ctx, "reloading "+unit, unit+".service", out, err)
	}
	if nginx {
		return w.waitNginxReloaded(ctx, before)
	}
	return nil
}

// systemctl returns as soon as Nginx has the signal. Its new configuration answers once the master has
// started workers with it; until then a visitor could still get the old one.
func (w *WebStack) waitNginxReloaded(ctx context.Context, before map[int]bool) error {
	d := w.reloadWait
	if d == 0 {
		d = 30 * time.Second
	}
	deadline := time.Now().Add(d)
	for {
		master, workers := w.nginxWorkers()
		if master == 0 {
			return nil
		}
		for pid := range workers {
			if !before[pid] {
				return nil
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: fmt.Sprintf("Nginx did not start with the new configuration within %s", d)}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The running Nginx master and the processes it started. A master of 0: Nginx is not running.
func (w *WebStack) nginxWorkers() (int, map[int]bool) {
	b, err := os.ReadFile(w.path(w.OS.Web.PIDFile))
	if err != nil {
		return 0, nil
	}
	master, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || master <= 0 {
		return 0, nil
	}
	stats, _ := filepath.Glob(w.path("/proc/[0-9]*/stat"))
	children := map[int]bool{}
	for _, f := range stats {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...; comm may hold spaces and brackets.
		rest := string(b[strings.LastIndexByte(string(b), ')')+1:])
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			continue
		}
		if ppid, err := strconv.Atoi(fields[1]); err == nil && ppid == master {
			if pid, err := strconv.Atoi(filepath.Base(filepath.Dir(f))); err == nil {
				children[pid] = true
			}
		}
	}
	return master, children
}

// The HTTPS server for host names no site serves needs a certificate of its own. Nothing is ever sent
// with it, so it is made once and not renewed.
func (w *WebStack) ensureDefaultCert() (bool, error) {
	_, cerr := os.Stat(w.path(stack.DefaultCertFile))
	_, kerr := os.Stat(w.path(stack.DefaultKeyFile))
	if cerr == nil && kerr == nil {
		return false, nil
	}
	if err := os.MkdirAll(w.path(filepath.Dir(stack.CertDir)), 0o755); err != nil {
		return false, err
	}
	for _, dir := range []string{stack.CertDir, filepath.Dir(stack.DefaultCertFile)} {
		if _, err := ensureDir(w.path(dir), w.rootUID, -1, 0o700); err != nil {
			return false, err
		}
	}
	certPEM, keyPEM, err := tlsutil.Generate([]string{"unknown-site.invalid"}, w.now())
	if err != nil {
		return false, err
	}
	if err := atomicfile.Write(w.path(stack.DefaultKeyFile), keyPEM, 0o600); err != nil {
		return false, err
	}
	return true, atomicfile.Write(w.path(stack.DefaultCertFile), certPEM, 0o644)
}

func (w *WebStack) configureMariaDB(ctx context.Context) error {
	_, err := w.tuneMariaDB(ctx)
	return err
}

func (w *WebStack) tuneMariaDB(ctx context.Context) (bool, error) {
	pool := w.memBytes() / 4 >> 20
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
