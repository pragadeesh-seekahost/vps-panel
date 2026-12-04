package sites

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"database/sql"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

//go:embed wplogin.php
var wpLoginPlugin string

const wpLoginPluginPath = "public/wp-content/mu-plugins/skpanel-login.php"

// WPError is a WP-CLI failure; its message is meant for the user.
type WPError struct{ msg string }

func (e *WPError) Error() string { return e.msg }

// wp runs WP-CLI for the site and fails on a non-zero exit.
func (svc *Service) wp(ctx context.Context, site Site, stdin string, timeout int, args ...string) (string, error) {
	if site.Kind != "php" {
		return "", fault.Invalid("WordPress needs a PHP site")
	}
	var res agentproto.WPRunResult
	err := svc.agent.Call(ctx, agentproto.OpWPRun, agentproto.WPRunParams{Slug: site.Slug, PHP: site.PHP, Args: args, Stdin: stdin, Timeout: timeout}, &res)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.Errors)
		if msg == "" {
			msg = strings.TrimSpace(res.Output)
		}
		msg = strings.TrimPrefix(msg, "Error: ")
		if len(msg) > 800 {
			msg = msg[len(msg)-800:]
		}
		return res.Output, &WPError{msg: fmt.Sprintf("WP-CLI %s: %s", strings.Join(args[:min(2, len(args))], " "), msg)}
	}
	return res.Output, nil
}

// wpRaw runs WP-CLI and returns its full result without judging the exit code.
func (svc *Service) wpRaw(ctx context.Context, site Site, timeout int, args ...string) (agentproto.WPRunResult, error) {
	var res agentproto.WPRunResult
	err := svc.agent.Call(ctx, agentproto.OpWPRun, agentproto.WPRunParams{Slug: site.Slug, PHP: site.PHP, Args: args, Timeout: timeout}, &res)
	return res, err
}

// ChecksumReport classifies WP-CLI's checksum output. Files that changed or
// are missing mean the installation was altered; files WordPress.org's list
// does not mention are reported separately, because new releases sometimes
// ship files before the official list includes them.
type ChecksumReport struct {
	OK      bool     `json:"ok"`
	Changed []string `json:"changed"`
	Missing []string `json:"missing"`
	Extra   []string `json:"extra"`
	Detail  string   `json:"detail,omitempty"`
}

func parseChecksums(res agentproto.WPRunResult) ChecksumReport {
	r := ChecksumReport{Changed: []string{}, Missing: []string{}, Extra: []string{}}
	for line := range strings.SplitSeq(res.Output+"\n"+res.Errors, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Warning:"))
		switch {
		case strings.HasPrefix(line, "File doesn't verify against checksum:"):
			r.Changed = append(r.Changed, strings.TrimSpace(strings.TrimPrefix(line, "File doesn't verify against checksum:")))
		case strings.HasPrefix(line, "File doesn't exist:"):
			r.Missing = append(r.Missing, strings.TrimSpace(strings.TrimPrefix(line, "File doesn't exist:")))
		case strings.HasPrefix(line, "File should not exist:"):
			r.Extra = append(r.Extra, strings.TrimSpace(strings.TrimPrefix(line, "File should not exist:")))
		}
	}
	r.OK = len(r.Changed) == 0 && len(r.Missing) == 0
	if res.ExitCode != 0 && r.OK && len(r.Extra) == 0 {
		// Failed for another reason (no network, unknown version).
		r.OK = false
		r.Detail = strings.TrimSpace(res.Errors)
	}
	return r
}

// verifyCore checks WordPress core files.
func (svc *Service) verifyCore(ctx context.Context, site Site) (ChecksumReport, error) {
	res, err := svc.wpRaw(ctx, site, 300, "core", "verify-checksums")
	if err != nil {
		return ChecksumReport{}, err
	}
	return parseChecksums(res), nil
}

func (r ChecksumReport) summary() string {
	switch {
	case !r.OK && r.Detail != "":
		return "The check could not run: " + r.Detail
	case !r.OK:
		return fmt.Sprintf("%d changed and %d missing WordPress files", len(r.Changed), len(r.Missing))
	case len(r.Extra) > 0:
		return fmt.Sprintf("Every official WordPress file matches; %d file(s) are not on WordPress.org's list", len(r.Extra))
	}
	return "Every WordPress file matches the official checksums"
}

// siteURL is the address WordPress should use for the site.
func siteURL(site Site) string {
	scheme := "http"
	if site.SSLState == SSLActive {
		scheme = "https"
	}
	return scheme + "://" + stack.CanonicalHost(site.spec())
}

type App struct {
	Kind        string    `json:"kind"`
	AdminUser   string    `json:"admin_user"`
	DBName      string    `json:"db_name"`
	DBUser      string    `json:"db_user"`
	CronJobID   int64     `json:"cron_job_id"`
	InstalledAt time.Time `json:"installed_at"`
}

func (svc *Service) app(ctx context.Context, siteID int64) (*App, error) {
	var a App
	var at int64
	err := svc.db.QueryRowContext(ctx, `SELECT kind, admin_user, db_name, db_user, cron_job_id, installed_at FROM apps WHERE site_id = ?`, siteID).
		Scan(&a.Kind, &a.AdminUser, &a.DBName, &a.DBUser, &a.CronJobID, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.InstalledAt = time.Unix(at, 0).UTC()
	return &a, nil
}

type WPInstallRequest struct {
	Title      string `json:"title"`
	AdminUser  string `json:"admin_user"`
	AdminEmail string `json:"admin_email"`
	Locale     string `json:"locale"`
	// Replace removes files already in the public folder.
	Replace bool `json:"replace"`
}

var (
	wpUserRe   = regexp.MustCompile(`^[A-Za-z0-9._@-]{3,60}$`)
	wpLocaleRe = regexp.MustCompile(`^[a-z]{2,3}(_[A-Z]{2})?(_[a-z]+)?$`)
)

func (r *WPInstallRequest) normalize() error {
	r.Title = strings.TrimSpace(r.Title)
	r.AdminUser = strings.TrimSpace(r.AdminUser)
	r.AdminEmail = strings.TrimSpace(r.AdminEmail)
	switch {
	case r.Title == "" || len(r.Title) > 200 || strings.ContainsAny(r.Title, "\n\r\x00"):
		return fault.Invalid("enter a site title (up to 200 characters)")
	case !wpUserRe.MatchString(r.AdminUser):
		return fault.Invalid("the admin username needs 3-60 letters, digits or . _ @ -")
	case strings.EqualFold(r.AdminUser, "admin"):
		return fault.Invalid(`"admin" is the first name attackers try; choose another username`)
	case !strings.Contains(r.AdminEmail, "@") || len(r.AdminEmail) > 200 || strings.ContainsAny(r.AdminEmail, " \n\r\x00"):
		return fault.Invalid("enter a valid email address for the admin")
	}
	if r.Locale == "" {
		r.Locale = "en_US"
	}
	if !wpLocaleRe.MatchString(r.Locale) {
		return fault.Invalid("unknown language")
	}
	return nil
}

func randomPrefix() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return "wp" + hex.EncodeToString(b) + "_"
}

// InstallWordPress installs WordPress on the site as a background job and
// returns the admin password (shown once).
func (svc *Service) InstallWordPress(ctx context.Context, site Site, req WPInstallRequest, actorID int64) (jobs.Job, string, error) {
	in, err := svc.newWPInstall(ctx, site, req)
	if err != nil {
		return jobs.Job{}, "", err
	}
	steps := []jobs.Step{
		{Name: "Prepare the site folder", Run: in.clearPublic},
		{Name: "Create the database", Run: in.createDatabase},
		{Name: "Download WordPress", Run: in.download},
		{Name: "Configure WordPress", Run: in.configure},
		{Name: "Install WordPress", Run: in.install},
		{Name: "Check files and finish", Run: in.finish},
	}
	job, err := svc.jobs.Submit(ctx, "wordpress.install", site.target(), "Install WordPress on "+site.Display, actorID, steps, in.undo)
	if err != nil {
		return jobs.Job{}, "", err
	}
	return job, in.adminPass, nil
}

// wpInstall is one WordPress installation.
type wpInstall struct {
	svc       *Service
	site      Site
	req       WPInstallRequest
	dbSuffix  string
	dbName    string
	dbPass    string
	adminPass string
	dbCreated bool
	cronID    int64
}

func (svc *Service) newWPInstall(ctx context.Context, site Site, req WPInstallRequest) (*wpInstall, error) {
	if err := req.normalize(); err != nil {
		return nil, err
	}
	switch a, err := svc.app(ctx, site.ID); {
	case site.Kind != "php":
		return nil, fault.Invalid("WordPress needs a PHP site")
	case site.State != StateActive:
		return nil, fault.Invalid("the site must be set up before WordPress can be installed")
	case err != nil:
		return nil, err
	case a != nil:
		return nil, fault.Invalid("WordPress is already installed on this site")
	}
	dbs, err := svc.Databases(ctx, site)
	if err != nil {
		return nil, err
	}
	if !dbs.Installed || !dbs.Running {
		return nil, fault.Invalid("WordPress needs MariaDB. Install it on the Websites page first.")
	}
	if err := svc.checkPublicEmpty(ctx, site, req.Replace); err != nil {
		return nil, err
	}
	suffix := freeDatabaseSuffix(site.Slug, dbs)
	return &wpInstall{svc: svc, site: site, req: req, dbSuffix: suffix, dbName: site.Slug + "_" + suffix,
		dbPass: GeneratePassword(), adminPass: GeneratePassword()}, nil
}

// checkPublicEmpty refuses to install over files unless asked to replace them.
func (svc *Service) checkPublicEmpty(ctx context.Context, site Site, replace bool) error {
	listing, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "list", Path: "public"})
	if err != nil || replace {
		return err
	}
	var existing []string
	for _, e := range listing.Entries {
		if e.Name != "index.html" && e.Name != ".well-known" {
			existing = append(existing, e.Name)
		}
	}
	if len(existing) == 0 {
		return nil
	}
	return fault.Invalid(fmt.Sprintf("the public folder already has files (%s). Tick 'replace existing files' to remove them, or install on an empty site.",
		strings.Join(existing[:min(3, len(existing))], ", ")))
}

// freeDatabaseSuffix finds a free name: <slug>_wp, <slug>_wp2, ...
func freeDatabaseSuffix(slug string, dbs agentproto.DBListResult) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(dbs.DBs, func(d agentproto.DBInfo) bool { return d.Name == name }) ||
			slices.ContainsFunc(dbs.Users, func(u agentproto.DBUser) bool { return u.Name == name })
	}
	suffix := "wp"
	for i := 2; taken(slug + "_" + suffix); i++ {
		suffix = "wp" + strconv.Itoa(i)
	}
	return suffix
}

// clearPublic empties the public folder, keeping .well-known (certificate checks).
func (in *wpInstall) clearPublic(ctx context.Context, p *jobs.Progress) error {
	listing, err := in.svc.FileOp(ctx, in.site, agentproto.FSRequest{Op: "list", Path: "public"})
	if err != nil {
		return err
	}
	var paths []string
	for _, e := range listing.Entries {
		if e.Name != ".well-known" {
			paths = append(paths, "public/"+e.Name)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	if p != nil {
		p.Logf("Removing %d item(s) from the public folder", len(paths))
	}
	_, err = in.svc.FileOp(ctx, in.site, agentproto.FSRequest{Op: "delete", Paths: paths})
	return err
}

func (in *wpInstall) createDatabase(ctx context.Context, p *jobs.Progress) error {
	if _, err := in.svc.CreateDatabase(ctx, in.site, in.dbSuffix); err != nil {
		return err
	}
	in.dbCreated = true
	if _, err := in.svc.applyDatabaseUser(ctx, in.site, in.dbName, in.dbPass, false, []string{in.dbName}); err != nil {
		return err
	}
	p.Logf("Database %s with user %s", in.dbName, in.dbName)
	return nil
}

// download has WP-CLI download and verify the package; the panel unpacks
// it, because PHP's tar reader cuts names longer than 100 characters,
// which breaks files in recent WordPress releases.
func (in *wpInstall) download(ctx context.Context, p *jobs.Progress) error {
	out, err := in.svc.wp(ctx, in.site, "", 900, "core", "download", "--locale="+in.req.Locale, "--no-extract")
	p.Logf("%s", strings.TrimSpace(out))
	if err != nil {
		return err
	}
	n, err := in.svc.unpackWordPress(ctx, in.site)
	if err == nil {
		p.Logf("Unpacked %d files", n)
	}
	return err
}

func (in *wpInstall) configure(ctx context.Context, p *jobs.Progress) error {
	if _, err := in.svc.wp(ctx, in.site, in.dbPass+"\n", 0, "config", "create", "--dbname="+in.dbName, "--dbuser="+in.dbName,
		"--dbhost=localhost", "--dbprefix="+randomPrefix(), "--dbcharset=utf8mb4", "--skip-check", "--prompt=dbpass"); err != nil {
		return err
	}
	for _, kv := range [][2]string{{"DISALLOW_FILE_EDIT", "true"}, {"DISABLE_WP_CRON", "true"}, {"WP_AUTO_UPDATE_CORE", "'minor'"}} {
		if _, err := in.svc.wp(ctx, in.site, "", 0, "config", "set", kv[0], kv[1], "--raw", "--type=constant"); err != nil {
			return err
		}
	}
	p.Logf("Unique security keys generated; theme and plugin file editing in wp-admin is switched off")
	return nil
}

func (in *wpInstall) install(ctx context.Context, p *jobs.Progress) error {
	url := siteURL(in.site)
	_, err := in.svc.wp(ctx, in.site, in.adminPass+"\n", 0, "core", "install", "--url="+url, "--title="+in.req.Title,
		"--admin_user="+in.req.AdminUser, "--admin_email="+in.req.AdminEmail, "--skip-email", "--prompt=admin_password")
	if err == nil {
		p.Logf("Installed at %s for %s", url, in.req.AdminUser)
	}
	return err
}

// finish checks the files against WordPress's checksums, then adds the
// panel's login plugin, pretty links and the cron job, and records the app.
func (in *wpInstall) finish(ctx context.Context, p *jobs.Progress) error {
	svc, site := in.svc, in.site
	rep, err := svc.verifyCore(ctx, site)
	if err != nil {
		return err
	}
	p.Logf("%s", rep.summary())
	if !rep.OK {
		return fmt.Errorf("the downloaded WordPress did not match its checksums: %s", rep.summary())
	}
	if err := svc.ensureLoginPlugin(ctx, site); err != nil {
		return err
	}
	if _, err := svc.wp(ctx, site, "", 0, "rewrite", "structure", "/%postname%/"); err != nil {
		return err
	}
	if in.cronID, err = svc.AddCronJob(ctx, site, CronRequest{Label: "WordPress scheduled tasks", Schedule: "*/5 * * * *", Command: "php wp-cron.php", Enabled: true}); err != nil {
		return err
	}
	p.Logf("WordPress scheduled tasks run every 5 minutes from the server's cron")
	_, err = svc.db.ExecContext(ctx, `INSERT INTO apps (site_id, kind, admin_user, db_name, db_user, cron_job_id, installed_at) VALUES (?, 'wordpress', ?, ?, ?, ?, ?)`,
		site.ID, in.req.AdminUser, in.dbName, in.dbName, in.cronID, svc.now().Unix())
	return err
}

// undo removes a half-finished install, so it can simply be tried again.
func (in *wpInstall) undo(ctx context.Context, err error) {
	if err == nil {
		return
	}
	if in.cronID != 0 {
		_ = in.svc.DeleteCronJob(ctx, in.site, in.cronID)
	}
	_ = in.clearPublic(ctx, nil)
	if in.dbCreated {
		_ = in.svc.dropDatabaseUser(ctx, in.site, in.dbName)
		_ = in.svc.dropDatabase(ctx, in.site, in.dbName)
	}
}

// wpArchiveRe matches the archive "core download --no-extract" leaves in
// the target folder: a fresh download keeps its temporary name
// (wp_<uniqid>.tar.gz) while a cached one is named after the release.
var wpArchiveRe = regexp.MustCompile(`^(wordpress-[0-9A-Za-z._-]+|wp_[0-9a-f]+)\.(tar\.gz|zip)$`)

// unpackWordPress extracts the archive WP-CLI downloaded into public/ and
// moves the files out of its wordpress/ folder.
func (svc *Service) unpackWordPress(ctx context.Context, site Site) (int, error) {
	l, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "list", Path: "public"})
	if err != nil {
		return 0, err
	}
	archive := ""
	for _, e := range l.Entries {
		if e.Type == "file" && wpArchiveRe.MatchString(e.Name) {
			archive = "public/" + e.Name
		}
	}
	if archive == "" {
		return 0, fmt.Errorf("the WordPress download was not found in the public folder")
	}
	const tmp = "public/.wordpress-unpack"
	defer func() {
		_, _ = svc.FileOp(context.WithoutCancel(ctx), site, agentproto.FSRequest{Op: "delete", Paths: []string{tmp, archive}})
	}()
	res, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "extract", Path: archive, To: tmp})
	if err != nil {
		return 0, err
	}
	inner, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "list", Path: tmp + "/wordpress"})
	if err != nil {
		return 0, fmt.Errorf("the WordPress archive has an unexpected layout: %w", err)
	}
	for _, e := range inner.Entries {
		if _, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "rename", Path: tmp + "/wordpress/" + e.Name, To: "public/" + e.Name}); err != nil {
			return 0, err
		}
	}
	return res.Count, nil
}

type WPItem struct {
	Name          string `json:"name"`
	Title         string `json:"title"`
	Status        string `json:"status"`
	Version       string `json:"version"`
	Update        string `json:"update"`
	UpdateVersion string `json:"update_version"`
	AutoUpdate    string `json:"auto_update,omitempty"`
}

type WPStatus struct {
	Installed  bool     `json:"installed"`
	Managed    bool     `json:"managed"` // installed by the panel
	App        *App     `json:"app,omitempty"`
	Version    string   `json:"version,omitempty"`
	CoreUpdate string   `json:"core_update,omitempty"`
	Plugins    []WPItem `json:"plugins"`
	Themes     []WPItem `json:"themes"`
	// ListError says why the plugin or theme list could not be read (they
	// are then shown empty).
	ListError      string   `json:"list_error,omitempty"`
	Maintenance    bool     `json:"maintenance"`
	URL            string   `json:"url,omitempty"`
	MariaDB        bool     `json:"mariadb"`
	PublicHasFiles []string `json:"public_files,omitempty"`
}

// WordPress reports the site's WordPress (installed by the panel or not).
func (svc *Service) WordPress(ctx context.Context, site Site) (WPStatus, error) {
	st := WPStatus{Plugins: []WPItem{}, Themes: []WPItem{}}
	app, err := svc.app(ctx, site.ID)
	if err != nil {
		return st, err
	}
	st.App, st.Managed = app, app != nil
	if site.Kind != "php" {
		return st, nil
	}
	installed, err := svc.wordpressInstalled(ctx, site)
	if err != nil {
		return st, err
	}
	if !installed {
		svc.describeEmptySite(ctx, site, &st)
		return st, nil
	}
	st.Installed, st.MariaDB = true, true
	svc.readWordPress(ctx, site, &st)
	return st, nil
}

// wordpressInstalled tells without WP-CLI when there is no wp-config.php.
func (svc *Service) wordpressInstalled(ctx context.Context, site Site) (bool, error) {
	_, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "stat", Path: "public/wp-config.php"})
	var ae *agentproto.Error
	if errors.As(err, &ae) && ae.Code == agentproto.CodeNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = svc.wp(ctx, site, "", 60, "core", "is-installed")
	var we *WPError
	if errors.As(err, &we) {
		return false, nil
	}
	return err == nil, err
}

// describeEmptySite says what an install would need and would replace.
func (svc *Service) describeEmptySite(ctx context.Context, site Site, st *WPStatus) {
	dbs, err := svc.Databases(ctx, site)
	st.MariaDB = err == nil && dbs.Installed && dbs.Running
	if l, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "list", Path: "public"}); err == nil {
		for _, e := range l.Entries {
			if e.Name != "index.html" && e.Name != ".well-known" {
				st.PublicHasFiles = append(st.PublicHasFiles, e.Name)
			}
		}
	}
}

// readWordPress fills the status. Each WP-CLI run boots WordPress (about
// half a second), so the reads run side by side, each into its own fields.
func (svc *Service) readWordPress(ctx context.Context, site Site, st *WPStatus) {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		problems []string
	)
	text := func(out *string, args ...string) {
		if v, err := svc.wp(ctx, site, "", 60, args...); err == nil {
			*out = strings.TrimSpace(v)
		}
	}
	list := func(what string, out *[]WPItem, args ...string) {
		raw, err := svc.wp(ctx, site, "", 120, args...)
		if err == nil {
			err = json.Unmarshal([]byte(raw), out)
		}
		if err != nil || *out == nil {
			*out = []WPItem{}
		}
		if err != nil {
			mu.Lock()
			problems = append(problems, "could not read the "+what+": "+format.Truncate(err.Error(), 300))
			mu.Unlock()
		}
	}
	wg.Go(func() { text(&st.Version, "core", "version") })
	wg.Go(func() { text(&st.URL, "option", "get", "home") })
	wg.Go(func() { st.CoreUpdate = svc.coreUpdate(ctx, site) })
	wg.Go(func() {
		list("plugins", &st.Plugins, "plugin", "list", "--format=json", "--fields=name,title,status,version,update,update_version,auto_update")
	})
	wg.Go(func() {
		list("themes", &st.Themes, "theme", "list", "--format=json", "--fields=name,title,status,version,update,update_version")
	})
	wg.Go(func() {
		// Maintenance mode is the .maintenance file, which is what WP-CLI checks too.
		_, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "stat", Path: "public/.maintenance"})
		st.Maintenance = err == nil
	})
	wg.Wait()
	st.ListError = strings.Join(problems, "; ")
}

// coreUpdate names the WordPress release available, if any.
func (svc *Service) coreUpdate(ctx context.Context, site Site) string {
	out, err := svc.wp(ctx, site, "", 120, "core", "check-update", "--format=json", "--fields=version,update_type")
	var ups []struct{ Version string }
	if err != nil || !strings.HasPrefix(strings.TrimSpace(out), "[") || json.Unmarshal([]byte(out), &ups) != nil || len(ups) == 0 {
		return ""
	}
	return ups[0].Version
}

var wpSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

type WPUpdateRequest struct {
	Core    bool     `json:"core"`
	Plugins []string `json:"plugins"` // names, or ["*"] for all
	Themes  []string `json:"themes"`
}

// UpdateWordPress updates core, plugins and themes as a job.
func (svc *Service) UpdateWordPress(ctx context.Context, site Site, req WPUpdateRequest, actorID int64) (jobs.Job, error) {
	plugins, err := updateTargets(req.Plugins)
	if err != nil {
		return jobs.Job{}, err
	}
	themes, err := updateTargets(req.Themes)
	if err != nil {
		return jobs.Job{}, err
	}
	var steps []jobs.Step
	if req.Core {
		steps = append(steps, svc.wpStep(site, "Update WordPress", []string{"core", "update"}, []string{"core", "update-db"}))
	}
	if len(plugins) > 0 {
		steps = append(steps, svc.wpStep(site, "Update plugins", append([]string{"plugin", "update"}, plugins...)))
	}
	if len(themes) > 0 {
		steps = append(steps, svc.wpStep(site, "Update themes", append([]string{"theme", "update"}, themes...)))
	}
	if len(steps) == 0 {
		return jobs.Job{}, fault.Invalid("choose something to update")
	}
	steps = append(steps, jobs.Step{Name: "Check WordPress files", Run: func(ctx context.Context, p *jobs.Progress) error {
		rep, err := svc.verifyCore(ctx, site)
		if err == nil {
			p.Logf("%s", rep.summary())
		}
		if err == nil && !rep.OK {
			err = fmt.Errorf("%s; open the WordPress tab and run the security check", rep.summary())
		}
		return err
	}})
	return svc.jobs.Submit(ctx, "wordpress.update", site.target(), "Update WordPress on "+site.Display, actorID, steps, nil)
}

// updateTargets checks plugin or theme names; "*" means all.
func updateTargets(names []string) ([]string, error) {
	if slices.Contains(names, "*") {
		return []string{"--all"}, nil
	}
	for _, n := range names {
		if !wpSlugRe.MatchString(n) {
			return nil, fault.Invalid("invalid plugin or theme name")
		}
	}
	return names, nil
}

// wpStep is a job step that runs WP-CLI commands in turn, logging their output.
func (svc *Service) wpStep(site Site, name string, commands ...[]string) jobs.Step {
	return jobs.Step{Name: name, Run: func(ctx context.Context, p *jobs.Progress) error {
		for _, args := range commands {
			out, err := svc.wp(ctx, site, "", 900, args...)
			p.Logf("%s", strings.TrimSpace(out))
			if err != nil {
				return err
			}
		}
		return nil
	}}
}

type WPIntegrity struct {
	Core    ChecksumReport `json:"core"`
	Plugins ChecksumReport `json:"plugins"`
	Summary string         `json:"summary"`
}

// VerifyWordPress compares core and plugin files with the official checksums.
func (svc *Service) VerifyWordPress(ctx context.Context, site Site) (WPIntegrity, error) {
	var r WPIntegrity
	var err error
	if r.Core, err = svc.verifyCore(ctx, site); err != nil {
		return r, err
	}
	res, err := svc.wpRaw(ctx, site, 600, "plugin", "verify-checksums", "--all", "--format=json")
	if err != nil {
		return r, err
	}
	r.Plugins = ChecksumReport{OK: true, Changed: []string{}, Missing: []string{}, Extra: []string{}}
	var rows []struct {
		Plugin  string `json:"plugin_name"`
		File    string `json:"file"`
		Message string `json:"message"`
	}
	if err := parsePluginCheck(res.Output, &rows); err != nil {
		return r, err
	}
	for _, row := range rows {
		name := row.Plugin + "/" + row.File
		switch {
		case strings.Contains(row.Message, "does not match"):
			r.Plugins.Changed = append(r.Plugins.Changed, name)
		case strings.Contains(row.Message, "missing"):
			r.Plugins.Missing = append(r.Plugins.Missing, name)
		default:
			r.Plugins.Extra = append(r.Plugins.Extra, name)
		}
	}
	r.Plugins.OK = len(r.Plugins.Changed) == 0 && len(r.Plugins.Missing) == 0
	if strings.Contains(res.Errors, "Could not retrieve the checksums") {
		// Plugins not hosted on WordPress.org have no official checksums.
		r.Plugins.Detail = "Some plugins are not hosted on WordPress.org, so they cannot be checked."
	}
	r.Summary = r.Core.summary()
	return r, nil
}

// adminID returns the panel-recorded admin's ID, or the first administrator.
func (svc *Service) adminID(ctx context.Context, site Site) (int, error) {
	if app, _ := svc.app(ctx, site.ID); app != nil && app.AdminUser != "" {
		if out, err := svc.wp(ctx, site, "", 60, "user", "get", app.AdminUser, "--field=ID"); err == nil {
			if id, err := strconv.Atoi(strings.TrimSpace(out)); err == nil {
				return id, nil
			}
		}
	}
	out, err := svc.wp(ctx, site, "", 60, "user", "list", "--role=administrator", "--field=ID", "--orderby=ID", "--number=1")
	if err != nil {
		return 0, err
	}
	id, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fault.Invalid("this WordPress has no administrator account")
	}
	return id, nil
}

// ensureLoginPlugin writes the one-time sign-in plugin (WordPress does not
// create wp-content/mu-plugins by default).
func (svc *Service) ensureLoginPlugin(ctx context.Context, site Site) error {
	if _, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "mkdir", Path: "public/wp-content/mu-plugins"}); err != nil {
		var ae *agentproto.Error
		if !errors.As(err, &ae) || ae.Code != agentproto.CodeConflict {
			return err
		}
	}
	_, err := svc.UploadFile(ctx, site, wpLoginPluginPath, true, 0, int64(len(wpLoginPlugin)), strings.NewReader(wpLoginPlugin))
	return err
}

// LoginLink creates a one-time link (valid 2 minutes) that signs in to
// wp-admin as the site's administrator.
func (svc *Service) LoginLink(ctx context.Context, site Site) (string, error) {
	id, err := svc.adminID(ctx, site)
	if err != nil {
		return "", err
	}
	// The sign-in plugin may be missing on sites not installed by the panel.
	if err := svc.ensureLoginPlugin(ctx, site); err != nil {
		return "", err
	}
	tokenBytes := make([]byte, 32)
	_, _ = rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)
	sum := sha256.Sum256([]byte(token))
	value, _ := json.Marshal(map[string]any{"hash": hex.EncodeToString(sum[:]), "user": id, "expires": svc.now().Add(2 * time.Minute).Unix()})
	if _, err := svc.wp(ctx, site, "", 60, "option", "update", "skpanel_login", string(value), "--format=json", "--autoload=no"); err != nil {
		return "", err
	}
	home := siteURL(site)
	if out, err := svc.wp(ctx, site, "", 60, "option", "get", "home"); err == nil && strings.HasPrefix(strings.TrimSpace(out), "http") {
		home = strings.TrimRight(strings.TrimSpace(out), "/")
	}
	return home + "/?skpanel_login=" + token, nil
}

// ResetWPPassword gives the administrator a new password (returned once).
func (svc *Service) ResetWPPassword(ctx context.Context, site Site) (string, string, error) {
	id, err := svc.adminID(ctx, site)
	if err != nil {
		return "", "", err
	}
	login, err := svc.wp(ctx, site, "", 60, "user", "get", strconv.Itoa(id), "--field=user_login")
	if err != nil {
		return "", "", err
	}
	pw := GeneratePassword()
	if _, err := svc.wp(ctx, site, pw+"\n", 60, "user", "update", strconv.Itoa(id), "--prompt=user_pass", "--skip-email"); err != nil {
		return "", "", err
	}
	return strings.TrimSpace(login), pw, nil
}

// SetMaintenance turns WordPress maintenance mode on or off.
func (svc *Service) SetMaintenance(ctx context.Context, site Site, on bool) error {
	action := "deactivate"
	if on {
		action = "activate"
	}
	_, err := svc.wp(ctx, site, "", 60, "maintenance-mode", action)
	var we *WPError
	if errors.As(err, &we) && (strings.Contains(we.msg, "already") || strings.Contains(we.msg, "not active")) {
		return nil
	}
	return err
}

// SetPluginAutoUpdates turns automatic plugin updates on or off for all plugins.
func (svc *Service) SetPluginAutoUpdates(ctx context.Context, site Site, on bool) error {
	action := "disable"
	if on {
		action = "enable"
	}
	_, err := svc.wp(ctx, site, "", 120, "plugin", "auto-updates", action, "--all")
	var we *WPError
	if errors.As(err, &we) && strings.Contains(we.msg, "No plugins") {
		return nil
	}
	return err
}

// WordPressToHTTPS switches the site's URLs to https after a certificate.
func (svc *Service) WordPressToHTTPS(ctx context.Context, site Site) error {
	host := stack.CanonicalHost(site.spec())
	if _, err := svc.wp(ctx, site, "", 60, "core", "is-installed"); err != nil {
		return nil // no WordPress here
	}
	for _, opt := range []string{"home", "siteurl"} {
		if _, err := svc.wp(ctx, site, "", 60, "option", "update", opt, "https://"+host); err != nil {
			return err
		}
	}
	_, err := svc.wp(ctx, site, "", 900, "search-replace", "http://"+host, "https://"+host, "--skip-columns=guid", "--all-tables-with-prefix", "--quiet")
	return err
}

// UninstallWordPress removes WordPress files, its database and user, and
// its cron job.
func (svc *Service) UninstallWordPress(ctx context.Context, site Site, confirm string, actorID int64) (jobs.Job, error) {
	if confirm != site.Domain && confirm != site.Display {
		return jobs.Job{}, fault.Invalid("type the site's domain to confirm")
	}
	app, err := svc.app(ctx, site.ID)
	if err != nil {
		return jobs.Job{}, err
	}
	steps := []jobs.Step{{Name: "Remove WordPress", Run: func(ctx context.Context, p *jobs.Progress) error {
		if app != nil {
			if app.CronJobID != 0 {
				if err := svc.DeleteCronJob(ctx, site, app.CronJobID); err != nil && !errors.Is(err, fault.ErrNotFound) {
					return err
				}
			}
			if app.DBUser != "" {
				if err := svc.dropDatabaseUser(ctx, site, app.DBUser); err != nil {
					return err
				}
			}
			if app.DBName != "" {
				if err := svc.dropDatabase(ctx, site, app.DBName); err != nil {
					return err
				}
				p.Logf("Database %s removed", app.DBName)
			}
		}
		l, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "list", Path: "public"})
		if err != nil {
			return err
		}
		var paths []string
		for _, e := range l.Entries {
			if e.Name != ".well-known" {
				paths = append(paths, "public/"+e.Name)
			}
		}
		if len(paths) > 0 {
			if _, err := svc.FileOp(ctx, site, agentproto.FSRequest{Op: "delete", Paths: paths}); err != nil {
				return err
			}
		}
		p.Logf("Removed %d item(s) from the public folder", len(paths))
		_, err = svc.db.ExecContext(ctx, `DELETE FROM apps WHERE site_id = ?`, site.ID)
		return err
	}}}
	return svc.jobs.Submit(ctx, "wordpress.uninstall", site.target(), "Remove WordPress from "+site.Display, actorID, steps, nil)
}

// parsePluginCheck reads `wp plugin verify-checksums --format=json`: a JSON
// list of differences and WP-CLI's own "Success:" or "Warning:" lines
// ("Success: Verified 2 of 2 plugins."). Any other output is a result that
// cannot be trusted either way, so it is an error, never "all verified".
func parsePluginCheck[T any](out string, rows *[]T) error {
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "", strings.HasPrefix(line, "Success:"), strings.HasPrefix(line, "Warning:"):
		case strings.HasPrefix(line, "["):
			var part []T
			if err := json.Unmarshal([]byte(line), &part); err != nil {
				return fmt.Errorf("could not read the result of the plugin check: %s", format.Truncate(line, 300))
			}
			*rows = append(*rows, part...)
		default:
			return fmt.Errorf("could not read the result of the plugin check: %s", format.Truncate(line, 300))
		}
	}
	return nil
}
