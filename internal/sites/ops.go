package sites

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const MaxSites = 500

type CreateRequest struct {
	Domain  string   `json:"domain"`
	Kind    string   `json:"kind"`
	Node    string   `json:"node,omitempty"`
	Python  string   `json:"python,omitempty"`
	PHP     string   `json:"php"`
	WWW     string   `json:"www"`
	Aliases []string `json:"aliases"`
}

func (svc *Service) Create(ctx context.Context, req CreateRequest, actorID int64) (Site, jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	return svc.create(ctx, req, actorID, createOpts{})
}

type createOpts struct {
	stagingOf int64
	php       *agentproto.PHPSettings
	webFolder string
	steps     func(Site) []jobs.Step
}

func (svc *Service) create(ctx context.Context, req CreateRequest, actorID int64, o createOpts) (Site, jobs.Job, error) {
	spec, err := svc.newSpec(ctx, req, o)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	id, err := svc.insertSite(ctx, spec, o)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	site, job, err := svc.startCreate(ctx, id, actorID, o)
	if err == nil {
		return site, job, nil
	}
	if _, derr := svc.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM sites WHERE id = ?`, id); derr != nil {
		svc.log.Error("removing a site whose creation did not start", "site", spec.Domain, "err", derr)
	}
	return Site{}, jobs.Job{}, err
}

func (svc *Service) newSpec(ctx context.Context, req CreateRequest, o createOpts) (agentproto.SiteSpec, error) {
	domain, err := NormalizeDomain(req.Domain)
	if err != nil {
		return agentproto.SiteSpec{}, err
	}
	req.WWW = cmp.Or(req.WWW, "apex")
	if req.WWW != "off" {
		domain = strings.TrimPrefix(domain, "www.")
	}
	if req.Kind != "php" {
		req.PHP = ""
	}
	aliases, err := svc.normalizeAliases(req.Aliases, domain)
	if err != nil {
		return agentproto.SiteSpec{}, err
	}
	var n int
	if err := svc.db.QueryRowContext(ctx, `SELECT count(*) FROM sites`).Scan(&n); err != nil {
		return agentproto.SiteSpec{}, err
	}
	if n >= MaxSites {
		return agentproto.SiteSpec{}, fault.Invalid(fmt.Sprintf("this server already has the maximum of %d sites", MaxSites))
	}
	slug, err := svc.freeSlug(ctx, stack.SlugFor(domain))
	if err != nil {
		return agentproto.SiteSpec{}, err
	}
	spec := agentproto.SiteSpec{Slug: slug, Domain: domain, Aliases: aliases, Kind: req.Kind, PHP: req.PHP, WWW: req.WWW,
		PHPSettings: o.php, WebFolder: o.webFolder, NoIndex: o.stagingOf != 0, App: newAppSpec(req)}
	if err := stack.ValidateSite(spec); err != nil {
		return spec, fault.Invalid(err.Error())
	}
	if spec.App != nil {
		if err := stack.OfferedVersion(spec.Kind, spec.App.Version); err != nil {
			return spec, err
		}
	}
	if err := svc.checkFree(ctx, spec, 0); err != nil {
		return spec, err
	}
	return spec, svc.checkStack(ctx, spec)
}

func newAppSpec(req CreateRequest) *agentproto.AppSpec {
	if !stack.IsAppKind(req.Kind) {
		return nil
	}
	version := cmp.Or(req.Python, stack.DefaultPython)
	if req.Kind == "node" {
		version = cmp.Or(req.Node, stack.DefaultNode)
	}
	return &agentproto.AppSpec{Version: version, Command: stack.DefaultAppCommand(req.Kind), Port: stack.AppPortBase, MemoryMB: stack.DefaultAppMemoryMB}
}

func (svc *Service) insertSite(ctx context.Context, spec agentproto.SiteSpec, o createOpts) (int64, error) {
	var id int64
	err := svc.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO sites (domain, slug, system_user, kind, php_version, www, web_folder, state, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'creating', ?)`, spec.Domain, spec.Slug, stack.SystemUser(spec.Slug), spec.Kind, spec.PHP, spec.WWW, spec.WebFolder, svc.now().Unix())
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if o.stagingOf != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE sites SET staging_of = ? WHERE id = ?`, o.stagingOf, id); err != nil {
				return err
			}
		}
		if o.php != nil && *o.php != stack.DefaultPHPSettings() {
			b, _ := json.Marshal(o.php)
			if _, err := tx.ExecContext(ctx, `UPDATE sites SET php_settings = ? WHERE id = ?`, string(b), id); err != nil {
				return err
			}
		}
		if spec.App != nil {
			app := *spec.App
			app.Port = stack.AppPort(id)
			if _, err := tx.ExecContext(ctx, `UPDATE sites SET app = ? WHERE id = ?`, appJSON(app), id); err != nil {
				return err
			}
		}
		return insertAliases(ctx, tx, id, spec.Aliases)
	})
	return id, err
}

func (svc *Service) startCreate(ctx context.Context, id, actorID int64, o createOpts) (Site, jobs.Job, error) {
	site, err := svc.Get(ctx, id)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	kind, title, steps := "site.create", "Create "+site.Display, []jobs.Step(nil)
	if o.steps != nil {
		kind, title, steps = "site.staging", "Create the staging copy "+site.Display, o.steps(site)
	}
	job, err := svc.applyJob(ctx, site, kind, title, actorID, steps...)
	return site, job, err
}

func insertAliases(ctx context.Context, tx *sql.Tx, id int64, aliases []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM site_aliases WHERE site_id = ?`, id); err != nil {
		return err
	}
	for _, a := range aliases {
		if _, err := tx.ExecContext(ctx, `INSERT INTO site_aliases (name, site_id) VALUES (?, ?)`, a, id); err != nil {
			return err
		}
	}
	return nil
}

func (svc *Service) freeSlug(ctx context.Context, base string) (string, error) {
	for i := 0; i < 1000; i++ {
		slug := base
		if i > 0 {
			slug = fmt.Sprintf("%s%d", base, i+1)
		}
		if stack.ReservedSlug(slug) {
			continue
		}
		var n int
		if err := svc.db.QueryRowContext(ctx, `SELECT count(*) FROM sites WHERE slug = ?`, slug).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return slug, nil
		}
	}
	return "", errors.New("no free site id")
}

func (svc *Service) applyJob(ctx context.Context, site Site, kind, title string, actorID int64, extra ...jobs.Step) (jobs.Job, error) {
	return svc.applyJobThen(ctx, site, kind, title, actorID, nil, extra...)
}

func (svc *Service) applyJobThen(ctx context.Context, site Site, kind, title string, actorID int64, then func(context.Context, error), extra ...jobs.Step) (jobs.Job, error) {
	spec := site.spec()
	steps := []jobs.Step{{
		Name: "Set up the site user, files, PHP or app, and Nginx",
		Run: func(ctx context.Context, p *jobs.Progress) error {
			p.Logf("System user %s, files in %s", site.SystemUser, site.DocRoot)
			if spec.Kind == "php" {
				p.Logf("PHP %s pool %s", spec.PHP, stack.PoolName(spec.Slug))
			}
			if spec.App != nil {
				runtime := "Node.js " + stack.NodeReleases[spec.App.Version].Version
				if spec.Kind == "python" {
					runtime = "Python " + stack.PythonReleases[spec.App.Version].Version
					if spec.App.Version == stack.ServerPython {
						runtime = "The server's Python 3"
					}
				}
				p.Logf("%s app in %s, on port %d, started with: %s", runtime, stack.AppDir(spec.Slug), spec.App.Port, spec.App.Command)
			}
			p.Logf("Serving %s", strings.Join(stack.CertHosts(spec), ", "))
			return svc.agent.Call(ctx, agentproto.OpSiteApply, spec, nil)
		},
	}}
	steps = append(steps, extra...)
	return svc.jobs.Submit(ctx, kind, site.target(), title, actorID, steps, func(ctx context.Context, err error) {
		if then != nil {
			then(ctx, err)
		}
		state := StateActive
		if err != nil {
			state = StateError
		}
		svc.setState(ctx, site.ID, state)
	})
}

func (svc *Service) setState(ctx context.Context, id int64, state string) {
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET state = ? WHERE id = ?`, state, id); err != nil {
		svc.log.Error("site state", "site", id, "err", err)
	}
}

type UpdateRequest struct {
	PHP         string                  `json:"php"`
	WWW         string                  `json:"www"`
	Aliases     []string                `json:"aliases"`
	ForceHTTPS  bool                    `json:"force_https"`
	PHPSettings *agentproto.PHPSettings `json:"php_settings,omitempty"`
	// WebFolder left out keeps the current one; "" serves the files folder itself.
	WebFolder *string `json:"web_folder,omitempty"`
}

func (svc *Service) Update(ctx context.Context, id int64, req UpdateRequest, actorID int64) (Site, jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	site, err := svc.Get(ctx, id)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	if site.State == StateDeleting {
		return Site{}, jobs.Job{}, fault.Invalid("this site is being deleted")
	}
	if site.Busy {
		return Site{}, jobs.Job{}, jobs.ErrBusy
	}
	aliases, err := svc.normalizeAliases(req.Aliases, site.Domain)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	next := site
	next.Aliases = aliases
	next.WWW = req.WWW
	next.ForceHTTPS = req.ForceHTTPS
	if site.Kind == "php" {
		next.PHP = req.PHP
		if req.PHPSettings != nil {
			php := *req.PHPSettings
			next.PHPSettings = &php
		}
	} else if req.PHPSettings != nil {
		return Site{}, jobs.Job{}, fault.Invalid("only PHP sites have PHP settings")
	}
	if req.WebFolder != nil {
		next.WebFolder = *req.WebFolder
	}
	spec := next.spec()
	if err := stack.ValidateSite(spec); err != nil {
		return Site{}, jobs.Job{}, fault.Invalid(err.Error())
	}
	if err := svc.checkFree(ctx, spec, id); err != nil {
		return Site{}, jobs.Job{}, err
	}
	if err := svc.checkStack(ctx, spec); err != nil {
		return Site{}, jobs.Job{}, err
	}
	if err := svc.saveSettings(ctx, next); err != nil {
		return Site{}, jobs.Job{}, err
	}
	var extra []jobs.Step
	if missing := uncovered(next); len(missing) > 0 {
		extra = append(extra, svc.extendCertStep(next))
	}
	job, err := svc.applyJob(ctx, next, "site.update", "Update "+site.Display, actorID, extra...)
	if err != nil {
		if rerr := svc.saveSettings(context.WithoutCancel(ctx), site); rerr != nil {
			svc.log.Error("restoring site settings", "site", site.Domain, "err", rerr)
		}
		return Site{}, jobs.Job{}, err
	}
	return next, job, nil
}

func (svc *Service) saveSettings(ctx context.Context, s Site) error {
	return svc.db.Tx(ctx, func(tx *sql.Tx) error {
		phpJSON := ""
		if s.PHPSettings != nil && *s.PHPSettings != stack.DefaultPHPSettings() {
			b, _ := json.Marshal(s.PHPSettings)
			phpJSON = string(b)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sites SET php_version = ?, www = ?, force_https = ?, php_settings = ?, web_folder = ? WHERE id = ?`,
			s.PHP, s.WWW, s.ForceHTTPS, phpJSON, s.WebFolder, s.ID); err != nil {
			return err
		}
		return insertAliases(ctx, tx, s.ID, s.Aliases)
	})
}

func (svc *Service) Delete(ctx context.Context, id int64, confirm string, actorID int64) (jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	site, err := svc.Get(ctx, id)
	if err != nil {
		return jobs.Job{}, err
	}
	if c, err := NormalizeDomain(confirm); err != nil || c != site.Domain {
		return jobs.Job{}, fault.Invalid("type the site's domain to confirm")
	}
	if site.Busy {
		return jobs.Job{}, jobs.ErrBusy
	}
	if site.StagingOf != 0 {
		if live, err := svc.Get(ctx, site.StagingOf); err == nil && live.Busy {
			return jobs.Job{}, jobs.ErrBusy
		}
	}
	if stg, err := svc.StagingOf(ctx, site.ID); err != nil {
		return jobs.Job{}, err
	} else if stg != nil {
		return jobs.Job{}, fault.Invalid("this site has a staging copy (" + stg.Display + "); delete the staging copy first")
	}
	svc.setState(ctx, id, StateDeleting)
	steps := []jobs.Step{{
		Name: "Remove the site's web server config, PHP pool, user and files",
		Run: func(ctx context.Context, p *jobs.Progress) error {
			p.Logf("Deleting %s and everything in %s", site.Display, stack.HomeDir(site.Slug))
			return svc.agent.Call(ctx, agentproto.OpSiteDelete, agentproto.SiteDeleteParams{Slug: site.Slug}, nil)
		},
	}}
	job, err := svc.jobs.Submit(ctx, "site.delete", site.target(), "Delete "+site.Display, actorID, steps, func(ctx context.Context, err error) {
		if err != nil {
			svc.setState(ctx, id, StateError)
			return
		}
		if _, err := svc.db.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, id); err != nil {
			svc.log.Error("delete site row", "site", id, "err", err)
		}
	})
	if err != nil {
		svc.setState(ctx, id, site.State)
	}
	return job, err
}

type StackRequest struct {
	Nginx    bool     `json:"nginx"`
	MariaDB  bool     `json:"mariadb"`
	Postgres bool     `json:"postgres"`
	PHP      []string `json:"php"`
}

func (svc *Service) InstallStack(ctx context.Context, req StackRequest, actorID int64) (jobs.Job, error) {
	var comps []agentproto.StackInstallParams
	var names []string
	if req.Nginx {
		comps = append(comps, agentproto.StackInstallParams{Component: "nginx"})
		names = append(names, "Nginx")
	}
	for _, v := range req.PHP {
		if err := stack.ValidPHP(v); err != nil {
			return jobs.Job{}, fault.Invalid(err.Error())
		}
		comps = append(comps, agentproto.StackInstallParams{Component: "php", PHP: v})
		names = append(names, "PHP "+v)
	}
	if req.MariaDB {
		comps = append(comps, agentproto.StackInstallParams{Component: "mariadb"})
		names = append(names, "MariaDB")
	}
	if req.Postgres {
		comps = append(comps, agentproto.StackInstallParams{Component: "postgresql"})
		names = append(names, "PostgreSQL")
	}
	if len(comps) == 0 {
		return jobs.Job{}, fault.Invalid("choose at least one component to install")
	}
	var steps []jobs.Step
	for i, c := range comps {
		steps = append(steps, jobs.Step{
			Name: "Install " + names[i],
			Run: func(ctx context.Context, p *jobs.Progress) error {
				p.Logf("Downloading and installing packages; this can take a few minutes.")
				var out agentproto.CommandOutput
				err := svc.agent.Call(ctx, agentproto.OpStackInstall, c, &out)
				if out.Output != "" {
					p.Logf("%s", out.Output)
				}
				return err
			},
		})
	}
	return svc.jobs.Submit(ctx, "stack.install", "stack", "Install "+strings.Join(names, ", "), actorID, steps, nil)
}
