package sites

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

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
				if err := svc.DBs("").dropUser(ctx, site, app.DBUser); err != nil {
					return err
				}
			}
			if app.DBName != "" {
				if err := svc.DBs("").drop(ctx, site, app.DBName); err != nil {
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
