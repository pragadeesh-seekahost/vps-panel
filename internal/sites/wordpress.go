package sites

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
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
	dbs, err := svc.DBs("").List(ctx, site)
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
