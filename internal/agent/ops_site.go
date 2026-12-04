package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

type siteSpecParams agentproto.SiteSpec

func (p siteSpecParams) Validate() error { return stack.ValidateSite(agentproto.SiteSpec(p)) }

type siteDeleteParams agentproto.SiteDeleteParams

func (p siteDeleteParams) Validate() error { return stack.ValidSlug(p.Slug) }

func (w *WebStack) lookupUser(name string) (int, int, error) {
	if w.LookupUser != nil {
		return w.LookupUser(name)
	}
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return 0, 0, err
	}
	if u.HomeDir != stack.HomeDir(strings.TrimPrefix(name, "s_")) {
		return 0, 0, &agentproto.Error{Code: agentproto.CodeForbidden,
			Message: fmt.Sprintf("system user %s exists but was not created by the panel", name)}
	}
	return uid, gid, nil
}

// ensureUser creates the site's system user (with its own group) if needed
// and lets Nginx read the site's files through that group.
func (w *WebStack) ensureUser(ctx context.Context, slug string) (int, int, error) {
	name := stack.SystemUser(slug)
	uid, gid, err := w.lookupUser(name)
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		return 0, 0, err
	}
	if err != nil {
		out, err := w.run(ctx, "useradd", "--no-create-home", "--home-dir", stack.HomeDir(slug),
			"--shell", w.OS.SSH.NoLogin, "--user-group", "--comment", "skpanel site", name)
		if err != nil {
			return 0, 0, cmdError("creating system user "+name, out, err)
		}
		if uid, gid, err = w.lookupUser(name); err != nil {
			return 0, 0, err
		}
	}
	if out, err := w.run(ctx, "usermod", "--append", "--groups", name, w.OS.Web.User); err != nil {
		return 0, 0, cmdError("adding "+w.OS.Web.User+" to "+name, out, err)
	}
	return uid, gid, nil
}

const welcomePage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Site ready</title>
<style>body{font-family:system-ui,sans-serif;background:#0f1115;color:#e6e8eb;display:grid;place-items:center;min-height:100vh;margin:0}
main{background:#171a21;border-radius:20px;padding:40px;max-width:480px}h1{color:#2196F3;margin-top:0}</style></head>
<body><main><h1>Your site is ready</h1><p>Upload your files to replace this page.</p></main></body></html>
`

// ensureHome lays out the site's home. The home itself is root-owned so
// the site user cannot replace its subdirectories with symlinks.
func (w *WebStack) ensureHome(slug string, uid, gid int) error {
	home := w.path(stack.HomeDir(slug))
	if _, err := ensureDir(home, w.rootUID, gid, 0o750); err != nil {
		return err
	}
	for _, d := range []struct {
		name string
		mode fs.FileMode
	}{{"public", 0o750}, {"logs", 0o750}, {"tmp", 0o700}, {"sessions", 0o700}} {
		created, err := ensureDir(filepath.Join(home, d.name), uid, gid, d.mode)
		if err != nil {
			return err
		}
		if created && d.name == "public" {
			idx := filepath.Join(home, "public", "index.html")
			if err := os.WriteFile(idx, []byte(welcomePage), 0o644); err != nil {
				return err
			}
			if err := os.Lchown(idx, uid, gid); err != nil {
				return err
			}
		}
	}
	return nil
}

// Apply makes the server match a site spec. Configuration is written in one
// transaction and checked with php-fpm -t and nginx -t before anything is
// reloaded; if a check fails every file is put back.
func (w *WebStack) Apply(ctx context.Context, s agentproto.SiteSpec) error {
	if stack.IsAppKind(s.Kind) && s.App != nil {
		if err := w.ensureRuntime(ctx, s); err != nil {
			return err
		}
	}
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	if err := w.checkApplicable(s); err != nil {
		return err
	}
	vhost, err := stack.RenderVhost(s, w.host())
	if err != nil {
		return err
	}
	if err := w.prepareSite(ctx, s); err != nil {
		return err
	}
	a := &siteApply{w: w, s: s, txn: &fileTxn{root: w.Root}}
	if err := a.write(ctx, vhost); err != nil {
		return a.rollback(err)
	}
	if err := a.reloadPHP(ctx); err != nil {
		return err
	}
	if err := w.reloadOrStart(ctx, w.OS.Services.WebServer, a.nginxChanged); err != nil {
		return err
	}
	// The site's own logs rotate, so they never fill the disk.
	rot := w.siteLogrotate(s.Slug)
	if err := atomicfile.Write(w.path(rot.Path), rot.Data, rot.Mode); err != nil {
		return err
	}
	return a.removeStalePools(ctx)
}

func (w *WebStack) checkApplicable(s agentproto.SiteSpec) error {
	if !w.nginxInstalled() {
		return errNoNginx
	}
	if s.Kind == "php" && !w.phpInstalled(s.PHP) {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: fmt.Sprintf("PHP %s is not installed yet; install it from the web stack page first", s.PHP)}
	}
	if !s.TLS {
		return nil
	}
	for _, f := range []string{stack.CertFile(s.Slug), stack.KeyFile(s.Slug)} {
		if _, err := os.Stat(w.path(f)); err != nil {
			return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the site has no certificate installed yet"}
		}
	}
	return nil
}

// prepareSite makes the site's user and home, and starts an app before
// Nginx forwards to it.
func (w *WebStack) prepareSite(ctx context.Context, s agentproto.SiteSpec) error {
	uid, gid, err := w.ensureUser(ctx, s.Slug)
	if err != nil {
		return err
	}
	if err := w.ensureHome(s.Slug, uid, gid); err != nil {
		return err
	}
	if stack.IsAppKind(s.Kind) {
		return w.applyApp(ctx, s, uid, gid)
	}
	return nil
}

// reloadOrStart reloads a service only for a change; otherwise it only
// starts it if stopped, so repairing many sites does not reload it over and
// over.
func (w *WebStack) reloadOrStart(ctx context.Context, unit string, changed bool) error {
	if changed {
		return w.reload(ctx, unit)
	}
	return w.ensureRunning(ctx, unit)
}

type siteApply struct {
	w            *WebStack
	s            agentproto.SiteSpec
	txn          *fileTxn
	nginxChanged bool
	poolChanged  bool
	stale        []string // PHP versions with an old pool for the site
}

func (a *siteApply) rollback(err error) error {
	if rerr := a.txn.Rollback(); rerr != nil {
		return errors.Join(err, fmt.Errorf("restoring previous configuration: %w", rerr))
	}
	return err
}

// write puts the new PHP pool live before Nginx points at it; pools for
// other versions are removed only after Nginx has switched over.
func (a *siteApply) write(ctx context.Context, vhost []byte) error {
	var err error
	if a.nginxChanged, err = a.w.writeBase(a.txn); err != nil {
		return err
	}
	if a.s.Kind == "php" {
		if err := a.writePool(ctx); err != nil {
			return err
		}
	}
	for _, v := range stack.PHPVersions {
		if v == a.s.PHP && a.s.Kind == "php" {
			continue
		}
		if _, err := os.Stat(a.w.path(a.w.OS.PHP.PoolFile(v, stack.PoolName(a.s.Slug)))); err == nil {
			a.stale = append(a.stale, v)
		}
	}
	vhostChanged, err := a.txn.Write(stack.VhostFile(a.s.Slug), vhost, 0o644)
	if err != nil {
		return err
	}
	a.nginxChanged = a.nginxChanged || vhostChanged || len(a.stale) > 0
	return a.w.nginxTest(ctx)
}

func (a *siteApply) writePool(ctx context.Context) error {
	pool, err := stack.RenderPool(a.s, a.w.host(), a.w.memBytes())
	if err != nil {
		return err
	}
	if a.poolChanged, err = a.txn.Write(a.w.OS.PHP.PoolFile(a.s.PHP, stack.PoolName(a.s.Slug)), pool, 0o644); err != nil {
		return err
	}
	if out, err := a.w.run(ctx, a.w.OS.PHP.FPMBinary(a.s.PHP), "-t"); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PHP-FPM rejected the pool: " + tail(out, 1500, err)}
	}
	return nil
}

func (a *siteApply) reloadPHP(ctx context.Context) error {
	if a.s.Kind != "php" {
		return nil
	}
	if err := a.w.reloadOrStart(ctx, a.w.OS.PHP.FPMUnit(a.s.PHP), a.poolChanged); err != nil {
		if a.poolChanged {
			return a.rollback(err)
		}
		return err
	}
	a.w.waitFor(ctx, a.w.OS.PHP.Socket(stack.PoolName(a.s.Slug)), a.w.socketWait)
	return nil
}

func (a *siteApply) removeStalePools(ctx context.Context) error {
	for _, v := range a.stale {
		if err := a.w.removePool(ctx, a.s.Slug, v); err != nil {
			return err
		}
	}
	return nil
}

// removePool removes a site's pool for one PHP version, if it has one.
func (w *WebStack) removePool(ctx context.Context, slug, version string) error {
	err := os.Remove(w.path(w.OS.PHP.PoolFile(version, stack.PoolName(slug))))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !w.phpInstalled(version) {
		return err
	}
	return w.reload(ctx, w.OS.PHP.FPMUnit(version))
}

func (w *WebStack) waitFor(ctx context.Context, path string, d time.Duration) {
	if d == 0 {
		d = 10 * time.Second
	}
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		if _, err := os.Stat(w.path(path)); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Delete removes everything the panel created for a site: its vhost, PHP
// pools, certificate, logs, system user and home with all files. It is safe
// to repeat.
func (w *WebStack) Delete(ctx context.Context, slug string) error {
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	name := stack.SystemUser(slug)
	_, _, userErr := w.lookupUser(name)
	var ae *agentproto.Error
	if errors.As(userErr, &ae) {
		return userErr // a user the panel did not create: touch nothing
	}
	if w.DB != nil {
		if err := w.DB.dropSite(ctx, slug); err != nil {
			return err
		}
		if err := w.DB.pg().dropSite(ctx, slug); err != nil {
			return err
		}
	}
	if err := w.removeSiteConfig(ctx, slug); err != nil {
		return err
	}
	w.removeApp(ctx, slug)
	if userErr == nil {
		if err := w.removeSiteUser(ctx, name); err != nil {
			return err
		}
	}
	return w.removeSiteFiles(slug)
}

func (w *WebStack) removeSiteConfig(ctx context.Context, slug string) error {
	// The log rule goes first: it names the site's user, removed later.
	if err := os.Remove(w.path(w.siteLogrotate(slug).Path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Remove(w.path(stack.VhostFile(slug))); err == nil {
		if err := w.nginxTest(ctx); err != nil {
			return err
		}
		if err := w.reload(ctx, w.OS.Services.WebServer); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, v := range stack.PHPVersions {
		if err := w.removePool(ctx, slug, v); err != nil {
			return err
		}
	}
	return nil
}

// removeSiteUser removes the user's cron jobs, stops anything still running
// as the user (cron jobs, SSH sessions) and deletes the user.
func (w *WebStack) removeSiteUser(ctx context.Context, name string) error {
	_, _ = w.run(ctx, "crontab", "-u", name, "-r")
	_, _ = w.run(ctx, "pkill", "-KILL", "-u", name)
	if out, err := w.run(ctx, "userdel", name); err != nil {
		return cmdError("removing system user "+name, out, err)
	}
	return nil
}

func (w *WebStack) removeSiteFiles(slug string) error {
	// RemoveAll does not follow symlinks, so nothing outside the home is touched.
	if err := os.RemoveAll(w.path(stack.HomeDir(slug))); err != nil {
		return err
	}
	w.removeSSH(slug)
	if err := os.RemoveAll(w.path(filepath.Join(stack.CertDir, slug))); err != nil {
		return err
	}
	logs, _ := filepath.Glob(w.path(filepath.Join(stack.NginxLogDir, "skp-"+slug+".*")))
	for _, l := range logs {
		_ = os.Remove(l)
	}
	return nil
}

type siteCertParams agentproto.SiteCertParams

func (p siteCertParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if len(p.CertPEM) == 0 || len(p.KeyPEM) == 0 {
		return errors.New("certificate and key are required")
	}
	return nil
}

// parseCert checks that the chain and key belong together and returns the
// leaf certificate.
func parseCert(certPEM, keyPEM string) (*x509.Certificate, error) {
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the certificate and key do not match or are not valid PEM"}
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the certificate cannot be read"}
	}
	if time.Now().After(leaf.NotAfter) {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the certificate has expired"}
	}
	if b, _ := pem.Decode([]byte(keyPEM)); b == nil || !strings.HasSuffix(b.Type, "PRIVATE KEY") {
		return nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the key is not a PEM private key"}
	}
	return leaf, nil
}

type SiteCertResult struct {
	NotAfter int64 `json:"not_after"`
}

// InstallCert stores a site's certificate (root-only) and reloads Nginx if
// the site already uses it.
func (w *WebStack) InstallCert(ctx context.Context, p agentproto.SiteCertParams) (SiteCertResult, error) {
	leaf, err := parseCert(p.CertPEM, p.KeyPEM)
	if err != nil {
		return SiteCertResult{}, err
	}
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	if err := os.MkdirAll(w.path(filepath.Dir(stack.CertDir)), 0o755); err != nil {
		return SiteCertResult{}, err
	}
	if _, err := ensureDir(w.path(stack.CertDir), w.rootUID, -1, 0o700); err != nil {
		return SiteCertResult{}, err
	}
	if _, err := ensureDir(w.path(filepath.Join(stack.CertDir, p.Slug)), w.rootUID, -1, 0o700); err != nil {
		return SiteCertResult{}, err
	}
	txn := &fileTxn{root: w.Root}
	if _, err := txn.Write(stack.CertFile(p.Slug), []byte(p.CertPEM), 0o644); err != nil {
		_ = txn.Rollback()
		return SiteCertResult{}, err
	}
	if _, err := txn.Write(stack.KeyFile(p.Slug), []byte(p.KeyPEM), 0o600); err != nil {
		_ = txn.Rollback()
		return SiteCertResult{}, err
	}
	if vhost, err := os.ReadFile(w.path(stack.VhostFile(p.Slug))); err == nil && strings.Contains(string(vhost), stack.CertFile(p.Slug)) {
		if err := w.nginxTest(ctx); err != nil {
			_ = txn.Rollback()
			return SiteCertResult{}, err
		}
		if err := w.reload(ctx, w.OS.Services.WebServer); err != nil {
			return SiteCertResult{}, err
		}
	}
	return SiteCertResult{NotAfter: leaf.NotAfter.Unix()}, nil
}

var (
	acmeTokenRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,256}$`)
	acmeKeyAuthRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,256}\.[A-Za-z0-9_-]{16,128}$`)
)

type acmePutParams agentproto.ACMEPutParams

func (p acmePutParams) Validate() error {
	if !acmeTokenRe.MatchString(p.Token) || !acmeKeyAuthRe.MatchString(p.KeyAuth) {
		return errors.New("malformed ACME challenge")
	}
	return nil
}

type acmeClearParams agentproto.ACMEClearParams

func (p acmeClearParams) Validate() error {
	if !acmeTokenRe.MatchString(p.Token) {
		return errors.New("malformed ACME token")
	}
	return nil
}

func (w *WebStack) challengePath(token string) string {
	return w.path(filepath.Join(stack.ACMERoot, ".well-known", "acme-challenge", token))
}

func registerSiteOps(s *Server, w *WebStack) {
	s.Register(Op{Name: agentproto.OpSiteCheck, Handle: Typed(func(ctx context.Context, p siteSpecParams) (agentproto.SiteCheck, error) {
		return w.Check(ctx, agentproto.SiteSpec(p))
	})})
	s.Register(Op{
		Name: agentproto.OpSiteApply,
		// An app site may first download Node.js or install Python.
		Timeout: 15 * time.Minute,
		Handle: Typed(func(ctx context.Context, p siteSpecParams) (struct{}, error) {
			return struct{}{}, w.Apply(ctx, agentproto.SiteSpec(p))
		}),
	})
	s.Register(Op{
		Name:    agentproto.OpSiteDelete,
		Timeout: 5 * time.Minute,
		Handle: Typed(func(ctx context.Context, p siteDeleteParams) (struct{}, error) {
			return struct{}{}, w.Delete(ctx, p.Slug)
		}),
	})
	s.Register(Op{
		Name: agentproto.OpSiteCert,
		Handle: Typed(func(ctx context.Context, p siteCertParams) (SiteCertResult, error) {
			return w.InstallCert(ctx, agentproto.SiteCertParams(p))
		}),
	})
	s.Register(Op{
		Name: agentproto.OpACMEPut,
		Handle: Typed(func(_ context.Context, p acmePutParams) (struct{}, error) {
			return struct{}{}, atomicfile.Write(w.challengePath(p.Token), []byte(p.KeyAuth), 0o644)
		}),
	})
	s.Register(Op{
		Name: agentproto.OpACMEClear,
		Handle: Typed(func(_ context.Context, p acmeClearParams) (struct{}, error) {
			if err := os.Remove(w.challengePath(p.Token)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return struct{}{}, err
			}
			return struct{}{}, nil
		}),
	})
}
