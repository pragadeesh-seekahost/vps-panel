package sites

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
)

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
	dbs, err := svc.DBs("").List(ctx, site)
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
	if _, err := in.svc.DBs("").Create(ctx, in.site, in.dbSuffix); err != nil {
		return err
	}
	in.dbCreated = true
	if _, err := in.svc.DBs("").applyUser(ctx, in.site, in.dbName, in.dbPass, false, []string{in.dbName}); err != nil {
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
		_ = in.svc.DBs("").dropUser(ctx, in.site, in.dbName)
		_ = in.svc.DBs("").drop(ctx, in.site, in.dbName)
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
