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
	Plugins []string `json:"plugins"`
	Themes  []string `json:"themes"`
}

func (svc *Service) UpdateWordPress(ctx context.Context, site Site, req WPUpdateRequest, actorID int64) (jobs.Job, error) {
	for _, n := range slices.Concat(req.Plugins, req.Themes) {
		if n != "*" && !wpSlugRe.MatchString(n) {
			return jobs.Job{}, fault.Invalid("invalid plugin or theme name")
		}
	}
	var steps []jobs.Step
	if req.Core {
		steps = append(steps, svc.wpStep(site, "Update WordPress", []string{"core", "update"}, []string{"core", "update-db"}))
	}
	if len(req.Plugins) > 0 {
		steps = append(steps, svc.wpUpdateStep(site, "plugin", req.Plugins))
	}
	if len(req.Themes) > 0 {
		steps = append(steps, svc.wpUpdateStep(site, "theme", req.Themes))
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

// Updates the chosen plugins or themes ("*" for all) that WordPress.org offers a newer version of.
// WP-CLI refuses a whole batch when one installed version is already newer than the offer.
func (svc *Service) wpUpdateStep(site Site, kind string, names []string) jobs.Step {
	return jobs.Step{Name: "Update " + kind + "s", Run: func(ctx context.Context, p *jobs.Progress) error {
		raw, err := svc.wp(ctx, site, "", 120, kind, "list", "--format=json", "--fields=name,update")
		var items []WPItem
		if err == nil {
			err = json.Unmarshal([]byte(raw), &items)
		}
		if err != nil {
			return fmt.Errorf("reading the %s list: %w", kind, err)
		}
		args := []string{kind, "update"}
		for _, it := range items {
			if it.Update == "available" && (slices.Contains(names, "*") || slices.Contains(names, it.Name)) {
				args = append(args, it.Name)
			}
		}
		if len(args) == 2 {
			p.Logf("Every chosen %s is up to date", kind)
			return nil
		}
		out, err := svc.wp(ctx, site, "", 900, args...)
		p.Logf("%s", strings.TrimSpace(out))
		return err
	}}
}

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

func (svc *Service) LoginLink(ctx context.Context, site Site) (string, error) {
	id, err := svc.adminID(ctx, site)
	if err != nil {
		return "", err
	}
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
	if out, err := svc.wp(ctx, site, "", 60, "option", "get", "home"); err == nil && wpHome(out) != "" {
		home = wpHome(out)
	}
	return home + "/?skpanel_login=" + token, nil
}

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

func (svc *Service) WordPressToHTTPS(ctx context.Context, site Site) error {
	host := stack.CanonicalHost(site.spec())
	if _, err := svc.wp(ctx, site, "", 60, "core", "is-installed"); err != nil {
		return nil
	}
	for _, opt := range []string{"home", "siteurl"} {
		if _, err := svc.wp(ctx, site, "", 60, "option", "update", opt, "https://"+host); err != nil {
			return err
		}
	}
	_, err := svc.wp(ctx, site, "", 900, "search-replace", "http://"+host, "https://"+host, "--skip-columns=guid", "--all-tables-with-prefix", "--quiet")
	return err
}

func (svc *Service) UninstallWordPress(ctx context.Context, site Site, confirm string, actorID int64) (jobs.Job, error) {
	if confirm != site.Domain && confirm != site.Display {
		return jobs.Job{}, fault.Invalid("type the site's domain to confirm")
	}
	app, err := svc.app(ctx, site.ID)
	if err != nil {
		return jobs.Job{}, err
	}
	if app == nil {
		installed := false
		if site.Kind == "php" {
			if installed, err = svc.wordpressInstalled(ctx, site); err != nil {
				return jobs.Job{}, err
			}
		}
		if !installed {
			return jobs.Job{}, fault.Invalid("WordPress is not installed on this site")
		}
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
