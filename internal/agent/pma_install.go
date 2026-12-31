package agent

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// lookupUser finds phpMyAdmin's system user, refusing one of the same name the panel did not make.
func (p *PMAOps) lookupUser() (int, int, error) {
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

func (p *PMAOps) ensureUser(ctx context.Context) (int, int, error) {
	uid, gid, err := p.lookupUser()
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
		return p.lookupUser()
	}
	return uid, gid, nil
}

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
		if why := p.blocked(ctx); why != "" {
			return out(), &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: why}
		}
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
		if err := p.Stack.requireFree(pmaBase, spacePMA, "set up phpMyAdmin"); err != nil {
			return out(), err
		}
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

func (p *PMAOps) download(ctx context.Context, log *strings.Builder) error {
	body, err := p.fetchVerified(ctx, log)
	if err != nil {
		return err
	}
	base := p.Stack.path(pmaBase)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(base, ".new-*"))
	for _, o := range old {
		_ = os.RemoveAll(o)
	}
	tmp, err := os.MkdirTemp(base, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	app, err := p.unpack(ctx, tmp, body)
	if err != nil {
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

func (p *PMAOps) fetchVerified(ctx context.Context, log *strings.Builder) ([]byte, error) {
	fmt.Fprintf(log, "Downloading phpMyAdmin %s…\n", PMAVersion)
	body, err := p.Stack.fetch(ctx, pmaURL(), pmaMaxSize)
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading phpMyAdmin failed: " + err.Error()}
	}
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != cmp.Or(p.SHA256, PMASHA256) {
		return nil, &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded phpMyAdmin did not match its published checksum, so it was not used"}
	}
	log.WriteString("Checksum verified.\n")
	return body, nil
}

func (p *PMAOps) unpack(ctx context.Context, tmp string, body []byte) (string, error) {
	archive := filepath.Join(tmp, "phpMyAdmin.tar.xz")
	if err := os.WriteFile(archive, body, 0o600); err != nil {
		return "", err
	}
	app := filepath.Join(tmp, "pma")
	if err := os.Mkdir(app, 0o755); err != nil {
		return "", err
	}
	if o, err := p.Stack.run(ctx, "tar", "-xJf", archive, "-C", app, "--strip-components=1", "--no-same-owner", "--no-same-permissions"); err != nil {
		return "", cmdError("unpacking phpMyAdmin", o, err)
	}
	if _, err := os.Stat(filepath.Join(app, "index.php")); err != nil {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "the phpMyAdmin archive has no index.php"}
	}
	for _, d := range []string{"setup", "examples", "test", "config.inc.php"} {
		if err := os.RemoveAll(filepath.Join(app, d)); err != nil {
			return "", err
		}
	}
	if err := normalizeTree(app, p.Stack.rootUID); err != nil {
		return "", err
	}
	return app, os.WriteFile(filepath.Join(app, ".skpanel-version"), []byte(PMAVersion+"\n"), 0o644)
}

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

// Only the panel reaches the pool, and it strips any such header the browser sends.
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
			secret = string(m[1])
		}
	}
	if err := atomicfile.Write(cfgPath, pmaConfig(secret), 0o640); err != nil {
		return err
	}
	if err := os.Chown(cfgPath, p.Stack.rootUID, gid); err != nil && p.Stack.rootUID == 0 {
		return err
	}
	return atomicfile.Write(p.Stack.path(pmaSignon), []byte(pmaSignonScript), 0o644)
}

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

func (p *PMAOps) applyPool(ctx context.Context, php string) error {
	w := p.Stack
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	txn := &fileTxn{root: w.Root}
	changed, err := txn.Write(p.poolFile(php), pmaPool(p.PanelUser, p.socket(php)), 0o644)
	if err != nil {
		return err
	}
	if o, err := w.run(ctx, w.OS.PHP.FPMBinary(php), "-t"); err != nil {
		_ = txn.Rollback()
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PHP-FPM rejected phpMyAdmin's pool: " + tail(o, 1500, err)}
	}
	if _, err := os.Stat(w.path(p.socket(php))); changed || err != nil {
		if err := w.reload(ctx, w.OS.PHP.FPMUnit(php)); err != nil {
			_ = txn.Rollback()
			return err
		}
		w.waitFor(ctx, p.socket(php), w.socketWait)
	}
	return p.removePools(ctx, php)
}

// removePools removes phpMyAdmin's pool from every PHP version but keep.
func (p *PMAOps) removePools(ctx context.Context, keep string) error {
	w := p.Stack
	for _, v := range stack.PHPVersions {
		if v == keep {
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
