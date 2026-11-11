package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// phpMyAdmin is installed from its official release, pinned by version and
// SHA-256 (the same pin phpMyAdmin's own Docker image uses), and runs in a
// PHP-FPM pool of its own as the unprivileged user skpanel-pma. Only the
// panel's user may connect to that pool's socket: the panel serves
// phpMyAdmin under /pma/ to signed-in users and hands it a temporary
// MariaDB login that can reach one site's databases. Nginx is not involved,
// so the customer's websites are never touched.
const (
	PMAVersion = "5.2.3"
	PMASHA256  = "57881348297c4412f86c410547cf76b4d8a236574dd2c6b7d6a2beebe7fc44e3"

	pmaBase     = "/usr/local/lib/skpanel/phpmyadmin"
	pmaApp      = pmaBase + "/pma" // served as /pma/
	pmaSignon   = pmaBase + "/skpanel-signon.php"
	pmaVersionF = pmaApp + "/.skpanel-version"
	pmaState    = "/var/lib/skpanel-pma"
	pmaUser     = "skpanel-pma"
	pmaMaxSize  = 64 << 20
	pmaMaxPHP   = "8.4" // newest PHP this phpMyAdmin release supports
)

func pmaURL() string {
	return fmt.Sprintf("https://files.phpmyadmin.net/phpMyAdmin/%s/phpMyAdmin-%s-all-languages.tar.xz", PMAVersion, PMAVersion)
}

// pmaPoolName names phpMyAdmin's PHP-FPM pool, socket and pool file.
const pmaPoolName = "skpanel-pma"

func (p *PMAOps) poolFile(php string) string { return p.Stack.OS.PHP.PoolFile(php, pmaPoolName) }
func (p *PMAOps) socket() string             { return p.Stack.OS.PHP.Socket(pmaPoolName) }

// Temporary logins are named skppma_<expiry unix time>_<random>, so expired
// ones can be found and dropped without keeping any state.
var pmaUserRe = regexp.MustCompile(`^skppma_([0-9]{10})_[0-9a-f]{8}$`)

// PMAOps installs phpMyAdmin and manages its temporary logins.
type PMAOps struct {
	Stack *WebStack
	DB    *DBOps
	// PanelUser owns the pool's socket.
	PanelUser string
	// Fetch downloads a URL; tests replace it.
	Fetch func(ctx context.Context, url string) ([]byte, error)
	// Now is the clock; tests replace it.
	Now func() time.Time
	// SHA256 overrides the pinned checksum (tests).
	SHA256 string

	mu sync.Mutex // install
}

func (p *PMAOps) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *PMAOps) fetch(ctx context.Context, url string) ([]byte, error) {
	if p.Fetch != nil {
		return p.Fetch(ctx, url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "skpanel")
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, pmaMaxSize))
}

// php picks the newest installed PHP version phpMyAdmin supports.
func (p *PMAOps) php() string {
	for _, v := range slices.Backward(stack.PHPVersions) {
		if v <= pmaMaxPHP && p.Stack.phpInstalled(v) {
			return v
		}
	}
	return ""
}

// poolPHP returns the PHP version whose pool directory holds the pool file.
func (p *PMAOps) poolPHP() string {
	for _, v := range stack.PHPVersions {
		if _, err := os.Stat(p.Stack.path(p.poolFile(v))); err == nil {
			return v
		}
	}
	return ""
}

func (p *PMAOps) installedVersion() string {
	b, err := os.ReadFile(p.Stack.path(pmaVersionF))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (p *PMAOps) Status() agentproto.PMAStatus {
	st := agentproto.PMAStatus{Latest: PMAVersion, Version: p.installedVersion()}
	if st.Version == "" {
		return st
	}
	st.Installed = true
	st.PHP = p.poolPHP()
	switch {
	case st.PHP == "":
		st.Problem = "phpMyAdmin has no PHP pool; set it up again to repair it"
	case !p.Stack.phpInstalled(st.PHP):
		st.Problem = "PHP " + st.PHP + " that phpMyAdmin ran on is no longer installed; set it up again to repair it"
	case !p.DB.installed():
		st.Problem = "MariaDB is not installed"
	default:
		st.Socket, st.Root = p.socket(), pmaApp
	}
	return st
}

// lookupPMAUser returns skpanel-pma's ids, creating the user if needed.
func (p *PMAOps) ensureUser(ctx context.Context) (int, int, error) {
	lookup := func() (int, int, error) {
		if p.Stack.LookupUser != nil {
			return p.Stack.LookupUser(pmaUser)
		}
		u, err := user.Lookup(pmaUser)
		if err != nil {
			return 0, 0, err
		}
		if u.HomeDir != pmaState {
			return 0, 0, &agentproto.Error{Code: agentproto.CodeForbidden, Message: "system user " + pmaUser + " exists but was not created by the panel"}
		}
		uid, err := strconv.Atoi(u.Uid)
		if err != nil {
			return 0, 0, err
		}
		gid, err := strconv.Atoi(u.Gid)
		return uid, gid, err
	}
	uid, gid, err := lookup()
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		return 0, 0, err
	}
	if err != nil {
		out, err := p.Stack.run(ctx, "useradd", "--system", "--user-group", "--no-create-home", "--home-dir", pmaState,
			"--shell", p.Stack.OS.SSH.NoLogin, "--comment", "skpanel phpMyAdmin", pmaUser)
		if err != nil {
			return 0, 0, cmdError("creating system user "+pmaUser, out, err)
		}
		return lookup()
	}
	return uid, gid, nil
}

// Install downloads phpMyAdmin when the pinned release is not installed yet
// and (re)writes its configuration and PHP pool. Running it again repairs a
// broken installation, for example after its PHP version was removed.
func (p *PMAOps) Install(ctx context.Context) (agentproto.CommandOutput, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var log strings.Builder
	out := func() agentproto.CommandOutput { return agentproto.CommandOutput{Output: log.String()} }

	if !p.DB.installed() {
		return out(), errNoMariaDB
	}
	php := p.php()
	if php == "" {
		return out(), &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "phpMyAdmin needs PHP 8.1 to " + pmaMaxPHP + "; install one from the Websites page first"}
	}
	uid, gid, err := p.ensureUser(ctx)
	if err != nil {
		return out(), err
	}
	if err := os.MkdirAll(p.Stack.path(filepath.Dir(pmaState)), 0o755); err != nil {
		return out(), err
	}
	for _, d := range []struct {
		path string
		mode fs.FileMode
	}{{pmaState, 0o750}, {pmaState + "/tmp", 0o700}, {pmaState + "/sessions", 0o700}} {
		if _, err := ensureDir(p.Stack.path(d.path), uid, gid, d.mode); err != nil {
			return out(), err
		}
	}

	if p.installedVersion() != PMAVersion {
		if err := p.download(ctx, &log); err != nil {
			return out(), err
		}
	} else {
		log.WriteString("phpMyAdmin " + PMAVersion + " is already installed; checking its configuration.\n")
	}
	if err := p.writeConfig(gid); err != nil {
		return out(), err
	}
	if err := p.applyPool(ctx, php); err != nil {
		return out(), err
	}
	fmt.Fprintf(&log, "phpMyAdmin runs on PHP %s as %s.\n", php, pmaUser)
	return out(), nil
}

// download fetches, verifies and unpacks the pinned release, then swaps it
// into place.
func (p *PMAOps) download(ctx context.Context, log *strings.Builder) error {
	fmt.Fprintf(log, "Downloading phpMyAdmin %s…\n", PMAVersion)
	body, err := p.fetch(ctx, pmaURL())
	if err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading phpMyAdmin failed: " + err.Error()}
	}
	want := PMASHA256
	if p.SHA256 != "" {
		want = p.SHA256
	}
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != want {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded phpMyAdmin did not match its published checksum, so it was not used"}
	}
	log.WriteString("Checksum verified.\n")

	base := p.Stack.path(pmaBase)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	// Leftovers of an interrupted install.
	if old, _ := filepath.Glob(filepath.Join(base, ".new-*")); len(old) > 0 {
		for _, o := range old {
			_ = os.RemoveAll(o)
		}
	}
	tmp, err := os.MkdirTemp(base, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, "phpMyAdmin.tar.xz")
	if err := os.WriteFile(archive, body, 0o600); err != nil {
		return err
	}
	app := filepath.Join(tmp, "pma")
	if err := os.Mkdir(app, 0o755); err != nil {
		return err
	}
	if o, err := p.Stack.run(ctx, "tar", "-xJf", archive, "-C", app, "--strip-components=1", "--no-same-owner", "--no-same-permissions"); err != nil {
		return cmdError("unpacking phpMyAdmin", o, err)
	}
	if _, err := os.Stat(filepath.Join(app, "index.php")); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the phpMyAdmin archive has no index.php"}
	}
	// The setup wizard writes configuration and the examples are not
	// needed; neither should ever be reachable.
	for _, d := range []string{"setup", "examples", "test", "config.inc.php"} {
		if err := os.RemoveAll(filepath.Join(app, d)); err != nil {
			return err
		}
	}
	if err := normalizeTree(app, p.Stack.rootUID); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(app, ".skpanel-version"), []byte(PMAVersion+"\n"), 0o644); err != nil {
		return err
	}

	cur := p.Stack.path(pmaApp)
	retired := filepath.Join(tmp, "old")
	if _, err := os.Lstat(cur); err == nil {
		if err := os.Rename(cur, retired); err != nil {
			return err
		}
	}
	if err := os.Rename(app, cur); err != nil {
		_ = os.Rename(retired, cur)
		return err
	}
	fmt.Fprintf(log, "Installed phpMyAdmin %s.\n", PMAVersion)
	return nil
}

// normalizeTree makes an unpacked tree root-owned and read-only for
// everyone else, and removes anything but plain files and directories.
func normalizeTree(root string, uid int) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		switch {
		case d.IsDir():
			mode = 0o755
		case !d.Type().IsRegular():
			return os.Remove(path)
		}
		if err := os.Lchown(path, uid, 0); err != nil && uid == 0 {
			return err
		}
		return os.Chmod(path, mode)
	})
}

// pmaConfig is phpMyAdmin's configuration. Credentials come from the
// signon script on every request, never from a form or a cookie.
func pmaConfig(secret string) []byte {
	return []byte(`<?php
// Managed by skpanel: changes are overwritten.
declare(strict_types=1);

$cfg['blowfish_secret'] = sodium_hex2bin('` + secret + `');

$i = 1;
$cfg['Servers'][$i]['auth_type'] = 'signon';
$cfg['Servers'][$i]['host'] = 'localhost';
$cfg['Servers'][$i]['SignonScript'] = '` + pmaSignon + `';
$cfg['Servers'][$i]['SignonURL'] = '/pma/skpanel-ended';
$cfg['Servers'][$i]['LogoutURL'] = '/pma/skpanel-logout';
$cfg['Servers'][$i]['AllowRoot'] = false;
$cfg['Servers'][$i]['AllowNoPassword'] = false;
$cfg['Servers'][$i]['hide_db'] = '^(information_schema|performance_schema|mysql|sys)$';

$cfg['TempDir'] = '` + pmaState + `/tmp';
$cfg['UploadDir'] = '';
$cfg['SaveDir'] = '';
$cfg['VersionCheck'] = false;
$cfg['SendErrorReports'] = 'never';
$cfg['ShowPhpInfo'] = false;
$cfg['ShowChgPassword'] = false;
$cfg['ShowCreateDb'] = false;
$cfg['PmaNoRelation_DisableWarning'] = true;
$cfg['ServerLibraryDifference_DisableWarning'] = true;
$cfg['NavigationDisplayServers'] = false;
$cfg['LoginCookieValidity'] = 3600;
$cfg['CookieSameSite'] = 'Strict';
$cfg['ExecTimeLimit'] = 600;
$cfg['ThemeDefault'] = 'pmahomme';
`)
}

// pmaSignonScript hands phpMyAdmin the login the panel sends with each
// request. Only the panel can reach the pool, and it removes any such
// header the browser sends.
const pmaSignonScript = `<?php
// Managed by skpanel: changes are overwritten.
declare(strict_types=1);

if (!function_exists('get_login_credentials')) {
    function get_login_credentials($user)
    {
        return [
            (string) ($_SERVER['HTTP_X_SKPANEL_PMA_USER'] ?? ''),
            (string) ($_SERVER['HTTP_X_SKPANEL_PMA_PASSWORD'] ?? ''),
        ];
    }
}
`

var blowfishRe = regexp.MustCompile(`sodium_hex2bin\('([0-9a-f]{64})'\)`)

func (p *PMAOps) writeConfig(gid int) error {
	cfgPath := p.Stack.path(pmaApp + "/config.inc.php")
	secret := randomHex(32)
	if cur, err := os.ReadFile(cfgPath); err == nil {
		if m := blowfishRe.FindSubmatch(cur); m != nil {
			secret = string(m[1]) // keep phpMyAdmin's cookies valid
		}
	}
	if err := writeAtomic(cfgPath, pmaConfig(secret), 0o640); err != nil {
		return err
	}
	if err := os.Chown(cfgPath, p.Stack.rootUID, gid); err != nil && p.Stack.rootUID == 0 {
		return err
	}
	return writeAtomic(p.Stack.path(pmaSignon), []byte(pmaSignonScript), 0o644)
}

// pmaPool is phpMyAdmin's PHP-FPM pool. Its socket belongs to the panel's
// user alone; PHP can only reach phpMyAdmin's own files.
func pmaPool(panelUser, socket string) []byte {
	return []byte(`; Managed by skpanel: phpMyAdmin. Changes are overwritten.
[skpanel-pma]
user = ` + pmaUser + `
group = ` + pmaUser + `
listen = ` + socket + `
listen.owner = ` + panelUser + `
listen.group = ` + pmaUser + `
listen.mode = 0600
pm = ondemand
pm.max_children = 3
pm.process_idle_timeout = 60s
pm.max_requests = 200
request_terminate_timeout = 660s
security.limit_extensions = .php
env[TMPDIR] = ` + pmaState + `/tmp
php_admin_value[open_basedir] = ` + pmaBase + `/:` + pmaState + `/
php_admin_value[upload_tmp_dir] = ` + pmaState + `/tmp
php_admin_value[sys_temp_dir] = ` + pmaState + `/tmp
php_admin_value[session.save_path] = ` + pmaState + `/sessions
php_admin_value[session.gc_maxlifetime] = 3600
php_admin_value[memory_limit] = 256M
php_admin_value[upload_max_filesize] = 512M
php_admin_value[post_max_size] = 520M
php_admin_value[max_execution_time] = 600
php_admin_value[max_input_time] = 600
php_admin_value[max_input_vars] = 10000
php_admin_value[error_log] = ` + pmaState + `/php-error.log
php_admin_flag[log_errors] = on
php_admin_flag[display_errors] = off
php_admin_flag[allow_url_fopen] = off
php_admin_flag[expose_php] = off
php_admin_value[disable_functions] = exec,passthru,shell_exec,system,proc_open,popen,pcntl_exec
`)
}

// applyPool writes the pool for php, removes pools under other versions and
// reloads PHP-FPM; a pool PHP-FPM rejects is put back.
func (p *PMAOps) applyPool(ctx context.Context, php string) error {
	w := p.Stack
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	txn := &fileTxn{root: w.Root}
	changed, err := txn.Write(p.poolFile(php), pmaPool(p.PanelUser, p.socket()), 0o644)
	if err != nil {
		return err
	}
	if o, err := w.run(ctx, w.OS.PHP.FPMBinary(php), "-t"); err != nil {
		_ = txn.Rollback()
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PHP-FPM rejected phpMyAdmin's pool: " + tail(o, 1500, err)}
	}
	if _, err := os.Stat(w.path(p.socket())); changed || err != nil {
		if err := w.reload(ctx, w.OS.PHP.FPMUnit(php)); err != nil {
			_ = txn.Rollback()
			return err
		}
		w.waitFor(ctx, p.socket(), w.socketWait)
	}
	for _, v := range stack.PHPVersions {
		if v == php {
			continue
		}
		if _, err := os.Stat(w.path(p.poolFile(v))); err != nil {
			continue
		}
		if err := os.Remove(w.path(p.poolFile(v))); err != nil {
			return err
		}
		if w.phpInstalled(v) {
			if err := w.reload(ctx, w.OS.PHP.FPMUnit(v)); err != nil {
				return err
			}
		}
	}
	return nil
}

type pmaLoginParams agentproto.PMALoginParams

func (p pmaLoginParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if p.Minutes < 5 || p.Minutes > 720 {
		return errors.New("minutes must be 5-720")
	}
	return nil
}

type pmaLogoutParams agentproto.PMALogoutParams

func (p pmaLogoutParams) Validate() error {
	if !pmaUserRe.MatchString(p.User) {
		return errors.New("not a phpMyAdmin login")
	}
	return nil
}

// Login creates a MariaDB user that can use every database of the site
// (names "<slug>_…") and nothing else, valid for p.Minutes.
func (p *PMAOps) Login(ctx context.Context, lp agentproto.PMALoginParams) (agentproto.PMALoginResult, error) {
	if _, err := p.Sweep(ctx); err != nil {
		return agentproto.PMALoginResult{}, err
	}
	expires := p.now().Add(time.Duration(lp.Minutes) * time.Minute).Truncate(time.Second)
	res := agentproto.PMALoginResult{
		User:     fmt.Sprintf("skppma_%d_%s", expires.Unix(), randomHex(4)),
		Password: randomHex(20),
		Expires:  expires,
	}
	_, err := p.DB.sql(ctx, fmt.Sprintf("CREATE USER '%s'@'localhost' IDENTIFIED BY '%s' WITH MAX_USER_CONNECTIONS 20;\nGRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'localhost';\n",
		res.User, res.Password, likePrefix(lp.Slug), res.User))
	return res, err
}

func (p *PMAOps) Logout(ctx context.Context, name string) error {
	_, err := p.DB.sql(ctx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'localhost';", name))
	return err
}

// Sweep drops expired temporary logins. Without a running MariaDB there is
// nothing to drop.
func (p *PMAOps) Sweep(ctx context.Context) (agentproto.PMASweepResult, error) {
	if !p.DB.installed() {
		return agentproto.PMASweepResult{}, nil
	}
	rows, err := p.DB.sql(ctx, `SELECT User FROM mysql.user WHERE User LIKE 'skppma\_%';`)
	if err != nil {
		return agentproto.PMASweepResult{}, err
	}
	return p.drop(ctx, rows, func(name string) bool {
		m := pmaUserRe.FindStringSubmatch(name)
		if m == nil {
			return false // not ours: leave it alone
		}
		exp, _ := strconv.ParseInt(m[1], 10, 64)
		return !time.Unix(exp, 0).After(p.now())
	})
}

// dropPMALogins drops every temporary phpMyAdmin login that can reach a
// site's databases (the site is being deleted; its name may be reused).
func (d *DBOps) dropPMALogins(ctx context.Context, slug string) error {
	rows, err := d.sql(ctx, fmt.Sprintf(`SELECT User FROM mysql.db WHERE User LIKE 'skppma\_%%' AND Db = '%s';`, strings.ReplaceAll(likePrefix(slug), `\`, `\\`)))
	if err != nil {
		return err
	}
	_, err = dropUsers(ctx, d, rows, pmaUserRe.MatchString)
	return err
}

func (p *PMAOps) drop(ctx context.Context, rows [][]string, want func(string) bool) (agentproto.PMASweepResult, error) {
	return dropUsers(ctx, p.DB, rows, want)
}

func dropUsers(ctx context.Context, d *DBOps, rows [][]string, want func(string) bool) (agentproto.PMASweepResult, error) {
	var b strings.Builder
	n := 0
	for _, r := range rows {
		if len(r) == 0 || !want(r[0]) {
			continue
		}
		fmt.Fprintf(&b, "DROP USER IF EXISTS '%s'@'localhost';\n", r[0])
		n++
	}
	if n == 0 {
		return agentproto.PMASweepResult{}, nil
	}
	_, err := d.sql(ctx, b.String())
	return agentproto.PMASweepResult{Dropped: n}, err
}

func registerPMAOps(s *Server, p *PMAOps) {
	s.Register(Op{Name: agentproto.OpPMAStatus, Handle: Typed(func(_ context.Context, _ NoParams) (agentproto.PMAStatus, error) {
		return p.Status(), nil
	})})
	s.Register(Op{Name: agentproto.OpPMAInstall, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.CommandOutput, error) {
		return p.Install(ctx)
	})})
	s.Register(Op{Name: agentproto.OpPMALogin, Handle: Typed(func(ctx context.Context, lp pmaLoginParams) (agentproto.PMALoginResult, error) {
		return p.Login(ctx, agentproto.PMALoginParams(lp))
	})})
	s.Register(Op{Name: agentproto.OpPMALogout, Handle: Typed(func(ctx context.Context, lp pmaLogoutParams) (struct{}, error) {
		return struct{}{}, p.Logout(ctx, lp.User)
	})})
	s.Register(Op{Name: agentproto.OpPMASweep, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.PMASweepResult, error) {
		return p.Sweep(ctx)
	})})
}
