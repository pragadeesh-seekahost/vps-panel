package sites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Staging copies. A staging copy is a site of its own (own system user,
// PHP pool and databases, isolated like any site) made from a live site's
// files and databases, at an address such as staging.example.com, hidden
// from search engines. Changes are tried there and pushed back to live,
// always after a safety backup of the live site.
//
// Databases map by name: the live site's <live>_<name> is the copy's
// <copy>_<name>, on the same engine.

// StagingRequest asks for a staging copy of a live site.
type StagingRequest struct {
	// Domain is the copy's address; empty means staging.<live domain>.
	Domain string `json:"domain"`
}

// PushRequest pushes a staging copy back to its live site.
type PushRequest struct {
	Files     bool `json:"files"`
	Databases bool `json:"databases"`
	// DestinationID is where the live site's safety backup goes.
	DestinationID int64 `json:"destination_id"`
}

// StagingOf returns the staging copy of a live site, or nil.
func (svc *Service) StagingOf(ctx context.Context, liveID int64) (*Site, error) {
	var id int64
	err := svc.db.QueryRowContext(ctx, `SELECT id FROM sites WHERE staging_of = ?`, liveID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := svc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// stagingEngines are the database engines copied, in order.
var stagingEngines = []struct{ engine, name string }{
	{agentproto.EngineMariaDB, "MariaDB"},
	{agentproto.EnginePostgres, "PostgreSQL"},
}

// siteDBs lists a site's databases on an engine; none when the engine is
// not installed. A database server that is installed but stopped is an
// error: its databases cannot be copied.
func (svc *Service) siteDBs(ctx context.Context, site Site, engine, name string) ([]string, error) {
	res, err := svc.DBs(engine).List(ctx, site)
	if err != nil {
		return nil, err
	}
	if !res.Installed {
		return nil, nil
	}
	if !res.Running {
		return nil, Invalid(name + " is not running, so the databases cannot be copied. Start it on the Services page.")
	}
	names := make([]string, 0, len(res.DBs))
	for _, d := range res.DBs {
		names = append(names, d.Name)
	}
	return names, nil
}

// renameDB maps a database of one site to the same name in another.
func renameDB(from Site, db string, to Site) (string, bool) {
	suffix, ok := strings.CutPrefix(db, from.Slug+"_")
	if !ok || !dbSuffixRe.MatchString(suffix) {
		return "", false
	}
	return to.Slug + "_" + suffix, true
}

// copyDB streams a database from one site into another's: imported into an
// existing (empty) database, or replacing a live one (its users keep their
// access).
func (svc *Service) copyDB(ctx context.Context, engine string, from Site, fromDB string, to Site, toDB string, replace bool) error {
	pr, pw := io.Pipe()
	exported := make(chan error, 1)
	go func() {
		err := svc.DBs(engine).Export(ctx, from, fromDB, pw)
		_ = pw.CloseWithError(err)
		exported <- err
	}()
	var err error
	if replace {
		var sa StreamAgent
		if sa, err = svc.streamAgent(); err == nil {
			err = sa.Upload(ctx, agentproto.OpDBReplace, agentproto.DBNameParams{Slug: to.Slug, Name: toDB, Engine: engine}, pr, nil)
		}
	} else {
		_, err = svc.DBs(engine).Import(ctx, to, toDB, 0, pr)
	}
	_ = pr.CloseWithError(errors.New("the copy stopped"))
	if eerr := <-exported; eerr != nil {
		return fmt.Errorf("reading %s: %w", fromDB, eerr)
	}
	if err != nil {
		return fmt.Errorf("writing %s: %w", toDB, err)
	}
	return nil
}

// wpOption reads a WordPress option.
func (svc *Service) wpOption(ctx context.Context, site Site, name string) (string, error) {
	out, err := svc.wp(ctx, site, "", 60, "option", "get", name)
	return strings.TrimSpace(out), err
}

// wpReplaceURL changes every old address in the site's database to the new
// one (serialized values included; guids stay, as WordPress asks).
func (svc *Service) wpReplaceURL(ctx context.Context, site Site, old, new string) error {
	if old == "" || old == new {
		return nil
	}
	_, err := svc.wp(ctx, site, "", 900, "search-replace", old, new, "--skip-columns=guid", "--all-tables-with-prefix", "--quiet")
	return err
}

// wpDefineRe matches define( 'NAME', 'value' ) in wp-config.php, with
// either quote style; %s is the constant's name.
const wpDefineRe = `define\(\s*['"]%s['"]\s*,\s*(?:'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*")\s*\)`

// setWPConfig changes string constants in the site's wp-config.php. It is
// read and written through the site's own user by the file operations, so
// the database password never appears on a command line. Values must not
// need quoting (database names, users and generated passwords never do).
func (svc *Service) setWPConfig(ctx context.Context, site Site, values map[string]string) error {
	const path = "public/wp-config.php"
	fc, err := svc.ReadText(ctx, site, path)
	if err != nil {
		return err
	}
	if fc.Binary || fc.Content == "" {
		return errors.New("wp-config.php could not be read as text")
	}
	content := fc.Content
	for name, v := range values {
		if strings.ContainsAny(v, `'\`) {
			return fmt.Errorf("invalid value for %s", name)
		}
		re := regexp.MustCompile(fmt.Sprintf(wpDefineRe, regexp.QuoteMeta(name)))
		if !re.MatchString(content) {
			return fmt.Errorf("wp-config.php does not set %s", name)
		}
		content = re.ReplaceAllLiteralString(content, fmt.Sprintf("define( '%s', '%s' )", name, v))
	}
	res, err := svc.WriteText(ctx, site, path, content, fc.ModTime, false)
	if err == nil && !res.OK {
		err = fmt.Errorf("saving wp-config.php: %s", firstNonEmpty(res.Error, res.Code))
	}
	return err
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// otherScheme turns http://x into https://x and back.
func otherScheme(u string) string {
	if rest, ok := strings.CutPrefix(u, "https://"); ok {
		return "http://" + rest
	}
	if rest, ok := strings.CutPrefix(u, "http://"); ok {
		return "https://" + rest
	}
	return ""
}

// CreateStaging makes a staging copy of a live PHP or static site.
func (svc *Service) CreateStaging(ctx context.Context, live Site, req StagingRequest, actorID int64) (Site, jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	switch {
	case live.StagingOf != 0:
		return Site{}, jobs.Job{}, Invalid("this site is itself a staging copy")
	case live.Kind != "php" && live.Kind != "static":
		return Site{}, jobs.Job{}, Invalid("staging copies are for PHP and static sites; a Node.js or Python app can be tried on a site of its own")
	case live.State != StateActive:
		return Site{}, jobs.Job{}, Invalid("the site must be working (not being changed, and with no failed change) before it can be copied")
	case live.Busy:
		return Site{}, jobs.Job{}, ErrBusy
	}
	if stg, err := svc.StagingOf(ctx, live.ID); err != nil {
		return Site{}, jobs.Job{}, err
	} else if stg != nil {
		return Site{}, jobs.Job{}, Invalid("this site already has a staging copy: " + stg.Display)
	}
	domain := strings.TrimSpace(req.Domain)
	if domain == "" {
		domain = "staging." + live.Domain
	}
	app, err := svc.app(ctx, live.ID)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	wordpress := app != nil && app.Kind == "wordpress"
	// Checked before anything is made: the copy would fail half-way.
	for _, e := range stagingEngines {
		if _, err := svc.siteDBs(ctx, live, e.engine, e.name); err != nil {
			return Site{}, jobs.Job{}, err
		}
	}

	steps := func(stg Site) []jobs.Step {
		copied := map[string]string{} // live database -> the copy's
		return []jobs.Step{
			{Name: "Copy the website's files", Run: func(ctx context.Context, p *jobs.Progress) error {
				var res agentproto.SiteCopyResult
				if err := svc.agent.Call(ctx, agentproto.OpSiteCopy, agentproto.SiteCopyParams{From: live.Slug, To: stg.Slug}, &res); err != nil {
					return err
				}
				p.Logf("Copied %s of files from %s", humanBytes(res.Bytes), live.Display)
				return nil
			}},
			{Name: "Copy the databases", Run: func(ctx context.Context, p *jobs.Progress) error {
				n := 0
				for _, e := range stagingEngines {
					dbs, err := svc.siteDBs(ctx, live, e.engine, e.name)
					if err != nil {
						return err
					}
					for _, db := range dbs {
						to, ok := renameDB(live, db, stg)
						if !ok {
							continue
						}
						if err := svc.agent.Call(ctx, agentproto.OpDBCreate, agentproto.DBNameParams{Slug: stg.Slug, Name: to, Engine: e.engine}, nil); err != nil {
							return err
						}
						if err := svc.copyDB(ctx, e.engine, live, db, stg, to, false); err != nil {
							return err
						}
						copied[db] = to
						p.Logf("%s database %s copied to %s", e.name, db, to)
						n++
					}
				}
				if n == 0 {
					p.Logf("The site has no databases")
				} else if !wordpress {
					p.Logf("The copy's code still names the live site's databases: change them in its settings, and make users for the copies on its Databases tab")
				}
				return nil
			}},
			{Name: "Point WordPress at the copy", Run: func(ctx context.Context, p *jobs.Progress) error {
				if !wordpress {
					p.Logf("No WordPress on this site")
					return nil
				}
				db, ok := copied[app.DBName]
				if !ok {
					return fmt.Errorf("WordPress's database %s was not copied", app.DBName)
				}
				user, ok := renameDB(live, app.DBUser, stg)
				if !ok {
					return fmt.Errorf("WordPress's database user %s does not belong to the site", app.DBUser)
				}
				pass := GeneratePassword()
				if _, err := svc.DBs("").applyUser(ctx, stg, user, pass, false, []string{db}); err != nil {
					return err
				}
				if err := svc.setWPConfig(ctx, stg, map[string]string{"DB_NAME": db, "DB_USER": user, "DB_PASSWORD": pass}); err != nil {
					return err
				}
				p.Logf("WordPress uses database %s as user %s", db, user)
				home, err := svc.wpOption(ctx, stg, "home")
				if err != nil {
					return err
				}
				url := siteURL(stg)
				for _, old := range []string{home, otherScheme(home)} {
					if err := svc.wpReplaceURL(ctx, stg, old, url); err != nil {
						return err
					}
				}
				p.Logf("Addresses changed from %s to %s", home, url)
				if _, err := svc.wp(ctx, stg, "", 60, "option", "update", "blog_public", "0"); err != nil {
					return err
				}
				p.Logf("Search engines are asked not to index the copy")
				id, err := svc.AddCronJob(ctx, stg, CronRequest{Label: "WordPress scheduled tasks", Schedule: "*/5 * * * *", Command: "php wp-cron.php", Enabled: true})
				if err != nil {
					return err
				}
				_, err = svc.db.ExecContext(ctx, `INSERT INTO apps (site_id, kind, admin_user, db_name, db_user, cron_job_id, installed_at) VALUES (?, 'wordpress', ?, ?, ?, ?, ?)`,
					stg.ID, app.AdminUser, db, user, id, svc.now().Unix())
				return err
			}},
		}
	}
	return svc.create(ctx, CreateRequest{Domain: domain, Kind: live.Kind, PHP: live.PHP, WWW: "off"}, actorID,
		createOpts{stagingOf: live.ID, php: live.PHPSettings, steps: steps})
}

// PushStaging copies a staging copy's files, databases or both over its
// live site. safety is the job step that backs the live site up first; the
// push stops if it fails.
func (svc *Service) PushStaging(ctx context.Context, stg Site, req PushRequest, actorID int64, safety jobs.Step) (jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	if stg.StagingOf == 0 {
		return jobs.Job{}, Invalid("this site is not a staging copy")
	}
	if !req.Files && !req.Databases {
		return jobs.Job{}, Invalid("choose files, databases or both")
	}
	live, err := svc.Get(ctx, stg.StagingOf)
	if err != nil {
		return jobs.Job{}, err
	}
	for _, s := range []Site{stg, live} {
		if s.Busy {
			return jobs.Job{}, ErrBusy
		}
		if s.State != StateActive {
			return jobs.Job{}, Invalid(s.Display + " has a change that failed; repair it before pushing")
		}
	}
	app, err := svc.app(ctx, live.ID)
	if err != nil {
		return jobs.Job{}, err
	}
	wordpress := app != nil && app.Kind == "wordpress" && req.Databases
	type pushDB struct{ engine, name, from, to string }
	var dbs []pushDB
	if req.Databases {
		for _, e := range stagingEngines {
			names, err := svc.siteDBs(ctx, stg, e.engine, e.name)
			if err != nil {
				return jobs.Job{}, err
			}
			for _, db := range names {
				if to, ok := renameDB(stg, db, live); ok {
					dbs = append(dbs, pushDB{e.engine, e.name, db, to})
				}
			}
		}
		if len(dbs) == 0 {
			return jobs.Job{}, Invalid("the staging copy has no databases to push")
		}
	}

	var home, public string // the live WordPress's address and search setting
	steps := []jobs.Step{
		{Name: "Check the live site", Run: func(ctx context.Context, p *jobs.Progress) error {
			if !wordpress {
				return nil
			}
			var err error
			if home, err = svc.wpOption(ctx, live, "home"); err != nil {
				return err
			}
			if public, err = svc.wpOption(ctx, live, "blog_public"); err != nil {
				return err
			}
			p.Logf("Live WordPress address: %s", home)
			return nil
		}},
		safety,
	}
	if req.Databases {
		steps = append(steps, jobs.Step{Name: "Push the databases", Run: func(ctx context.Context, p *jobs.Progress) error {
			for _, d := range dbs {
				if err := svc.copyDB(ctx, d.engine, stg, d.from, live, d.to, true); err != nil {
					return err
				}
				p.Logf("%s database %s replaced by %s", d.name, d.to, d.from)
			}
			return nil
		}})
	}
	if req.Files {
		steps = append(steps, jobs.Step{Name: "Push the files", Run: func(ctx context.Context, p *jobs.Progress) error {
			var res agentproto.SiteCopyResult
			err := svc.agent.Call(ctx, agentproto.OpSiteCopy, agentproto.SiteCopyParams{From: stg.Slug, To: live.Slug, Keep: []string{"wp-config.php"}}, &res)
			if err == nil {
				p.Logf("Copied %s of files; the live site kept its own wp-config.php", humanBytes(res.Bytes))
			}
			return err
		}})
	}
	if wordpress {
		steps = append(steps, jobs.Step{Name: "Point WordPress back at the live address", Run: func(ctx context.Context, p *jobs.Progress) error {
			host := stack.CanonicalHost(stg.spec())
			for _, old := range []string{"https://" + host, "http://" + host} {
				if err := svc.wpReplaceURL(ctx, live, old, home); err != nil {
					return err
				}
			}
			if public != "" {
				if _, err := svc.wp(ctx, live, "", 60, "option", "update", "blog_public", public); err != nil {
					return err
				}
			}
			p.Logf("Addresses changed back to %s; search engine setting restored", home)
			return nil
		}})
	}
	what := map[[2]bool]string{{true, true}: "files and databases", {true, false}: "files", {false, true}: "databases"}[[2]bool{req.Files, req.Databases}]
	return svc.jobs.Submit(ctx, "site.staging_push", live.target(), "Push "+what+" from "+stg.Display+" to "+live.Display, actorID, steps, nil)
}

// humanBytes writes a size for people.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
