package sites

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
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
		return nil, fault.Invalid(name + " is not running, so the databases cannot be copied. Start it on the Services page.")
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
		err = fmt.Errorf("saving wp-config.php: %s", cmp.Or(res.Error, res.Code))
	}
	return err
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
	if err := svc.checkStageable(ctx, live); err != nil {
		return Site{}, jobs.Job{}, err
	}
	app, err := svc.app(ctx, live.ID)
	if err != nil {
		return Site{}, jobs.Job{}, err
	}
	steps := func(stg Site) []jobs.Step {
		c := &stagingCopy{svc: svc, live: live, stg: stg, app: app, copied: map[string]string{}}
		return []jobs.Step{
			{Name: "Copy the website's files", Run: c.copyFiles},
			{Name: "Copy the databases", Run: c.copyDatabases},
			{Name: "Point WordPress at the copy", Run: c.pointWordPress},
		}
	}
	domain := cmp.Or(strings.TrimSpace(req.Domain), "staging."+live.Domain)
	return svc.create(ctx, CreateRequest{Domain: domain, Kind: live.Kind, PHP: live.PHP, WWW: "off"}, actorID,
		createOpts{stagingOf: live.ID, php: live.PHPSettings, steps: steps})
}

func (svc *Service) checkStageable(ctx context.Context, live Site) error {
	switch {
	case live.StagingOf != 0:
		return fault.Invalid("this site is itself a staging copy")
	case live.Kind != "php" && live.Kind != "static":
		return fault.Invalid("staging copies are for PHP and static sites; a Node.js or Python app can be tried on a site of its own")
	case live.State != StateActive:
		return fault.Invalid("the site must be working (not being changed, and with no failed change) before it can be copied")
	case live.Busy:
		return jobs.ErrBusy
	}
	if stg, err := svc.StagingOf(ctx, live.ID); err != nil {
		return err
	} else if stg != nil {
		return fault.Invalid("this site already has a staging copy: " + stg.Display)
	}
	// Checked before anything is made: the copy would fail half-way.
	for _, e := range stagingEngines {
		if _, err := svc.siteDBs(ctx, live, e.engine, e.name); err != nil {
			return err
		}
	}
	return nil
}

type stagingCopy struct {
	svc       *Service
	live, stg Site
	app       *App
	copied    map[string]string // live database -> the copy's
}

func (c *stagingCopy) wordpress() bool { return c.app != nil && c.app.Kind == "wordpress" }

func (c *stagingCopy) copyFiles(ctx context.Context, p *jobs.Progress) error {
	var res agentproto.SiteCopyResult
	if err := c.svc.agent.Call(ctx, agentproto.OpSiteCopy, agentproto.SiteCopyParams{From: c.live.Slug, To: c.stg.Slug}, &res); err != nil {
		return err
	}
	p.Logf("Copied %s of files from %s", format.Bytes(res.Bytes), c.live.Display)
	return nil
}

func (c *stagingCopy) copyDatabases(ctx context.Context, p *jobs.Progress) error {
	for _, e := range stagingEngines {
		dbs, err := c.svc.siteDBs(ctx, c.live, e.engine, e.name)
		if err != nil {
			return err
		}
		for _, db := range dbs {
			if err := c.copyDatabase(ctx, p, e.engine, e.name, db); err != nil {
				return err
			}
		}
	}
	switch {
	case len(c.copied) == 0:
		p.Logf("The site has no databases")
	case !c.wordpress():
		p.Logf("The copy's code still names the live site's databases: change them in its settings, and make users for the copies on its Databases tab")
	}
	return nil
}

func (c *stagingCopy) copyDatabase(ctx context.Context, p *jobs.Progress, engine, engineName, db string) error {
	to, ok := renameDB(c.live, db, c.stg)
	if !ok {
		return nil
	}
	if err := c.svc.agent.Call(ctx, agentproto.OpDBCreate, agentproto.DBNameParams{Slug: c.stg.Slug, Name: to, Engine: engine}, nil); err != nil {
		return err
	}
	if err := c.svc.copyDB(ctx, engine, c.live, db, c.stg, to, false); err != nil {
		return err
	}
	c.copied[db] = to
	p.Logf("%s database %s copied to %s", engineName, db, to)
	return nil
}

func (c *stagingCopy) pointWordPress(ctx context.Context, p *jobs.Progress) error {
	if !c.wordpress() {
		p.Logf("No WordPress on this site")
		return nil
	}
	db, user, err := c.useCopiedDatabase(ctx, p)
	if err != nil {
		return err
	}
	if err := c.moveAddress(ctx, p); err != nil {
		return err
	}
	if _, err := c.svc.wp(ctx, c.stg, "", 60, "option", "update", "blog_public", "0"); err != nil {
		return err
	}
	p.Logf("Search engines are asked not to index the copy")
	id, err := c.svc.AddCronJob(ctx, c.stg, CronRequest{Label: "WordPress scheduled tasks", Schedule: "*/5 * * * *", Command: "php wp-cron.php", Enabled: true})
	if err != nil {
		return err
	}
	_, err = c.svc.db.ExecContext(ctx, `INSERT INTO apps (site_id, kind, admin_user, db_name, db_user, cron_job_id, installed_at) VALUES (?, 'wordpress', ?, ?, ?, ?, ?)`,
		c.stg.ID, c.app.AdminUser, db, user, id, c.svc.now().Unix())
	return err
}

func (c *stagingCopy) useCopiedDatabase(ctx context.Context, p *jobs.Progress) (db, user string, err error) {
	db, ok := c.copied[c.app.DBName]
	if !ok {
		return "", "", fmt.Errorf("WordPress's database %s was not copied", c.app.DBName)
	}
	user, ok = renameDB(c.live, c.app.DBUser, c.stg)
	if !ok {
		return "", "", fmt.Errorf("WordPress's database user %s does not belong to the site", c.app.DBUser)
	}
	pass := GeneratePassword()
	if _, err := c.svc.DBs("").applyUser(ctx, c.stg, user, pass, false, []string{db}); err != nil {
		return "", "", err
	}
	if err := c.svc.setWPConfig(ctx, c.stg, map[string]string{"DB_NAME": db, "DB_USER": user, "DB_PASSWORD": pass}); err != nil {
		return "", "", err
	}
	p.Logf("WordPress uses database %s as user %s", db, user)
	return db, user, nil
}

func (c *stagingCopy) moveAddress(ctx context.Context, p *jobs.Progress) error {
	home, err := c.svc.wpOption(ctx, c.stg, "home")
	if err != nil {
		return err
	}
	url := siteURL(c.stg)
	for _, old := range []string{home, otherScheme(home)} {
		if err := c.svc.wpReplaceURL(ctx, c.stg, old, url); err != nil {
			return err
		}
	}
	p.Logf("Addresses changed from %s to %s", home, url)
	return nil
}

// PushStaging copies a staging copy's files, databases or both over its
// live site. safety is the job step that backs the live site up first; the
// push stops if it fails.
func (svc *Service) PushStaging(ctx context.Context, stg Site, req PushRequest, actorID int64, safety jobs.Step) (jobs.Job, error) {
	svc.changeMu.Lock()
	defer svc.changeMu.Unlock()
	ps, err := svc.newPush(ctx, stg, req)
	if err != nil {
		return jobs.Job{}, err
	}
	return svc.jobs.Submit(ctx, "site.staging_push", ps.live.target(), "Push "+req.what()+" from "+stg.Display+" to "+ps.live.Display, actorID, ps.steps(safety), nil)
}

func (r PushRequest) what() string {
	switch {
	case r.Files && r.Databases:
		return "files and databases"
	case r.Files:
		return "files"
	}
	return "databases"
}

type pushDB struct{ engine, name, from, to string }

type stagingPush struct {
	svc          *Service
	stg, live    Site
	req          PushRequest
	wordpress    bool
	dbs          []pushDB
	home, public string // the live WordPress's address and search setting
}

func (svc *Service) newPush(ctx context.Context, stg Site, req PushRequest) (*stagingPush, error) {
	if stg.StagingOf == 0 {
		return nil, fault.Invalid("this site is not a staging copy")
	}
	if !req.Files && !req.Databases {
		return nil, fault.Invalid("choose files, databases or both")
	}
	live, err := svc.Get(ctx, stg.StagingOf)
	if err != nil {
		return nil, err
	}
	for _, s := range []Site{stg, live} {
		if s.Busy {
			return nil, jobs.ErrBusy
		}
		if s.State != StateActive {
			return nil, fault.Invalid(s.Display + " has a change that failed; repair it before pushing")
		}
	}
	app, err := svc.app(ctx, live.ID)
	if err != nil {
		return nil, err
	}
	ps := &stagingPush{svc: svc, stg: stg, live: live, req: req, wordpress: app != nil && app.Kind == "wordpress" && req.Databases}
	if req.Databases {
		if ps.dbs, err = ps.databases(ctx); err != nil {
			return nil, err
		}
	}
	return ps, nil
}

func (ps *stagingPush) databases(ctx context.Context) ([]pushDB, error) {
	var dbs []pushDB
	for _, e := range stagingEngines {
		names, err := ps.svc.siteDBs(ctx, ps.stg, e.engine, e.name)
		if err != nil {
			return nil, err
		}
		for _, db := range names {
			if to, ok := renameDB(ps.stg, db, ps.live); ok {
				dbs = append(dbs, pushDB{e.engine, e.name, db, to})
			}
		}
	}
	if len(dbs) == 0 {
		return nil, fault.Invalid("the staging copy has no databases to push")
	}
	return dbs, nil
}

func (ps *stagingPush) steps(safety jobs.Step) []jobs.Step {
	steps := []jobs.Step{{Name: "Check the live site", Run: ps.checkLive}, safety}
	if ps.req.Databases {
		steps = append(steps, jobs.Step{Name: "Push the databases", Run: ps.pushDatabases})
	}
	if ps.req.Files {
		steps = append(steps, jobs.Step{Name: "Push the files", Run: ps.pushFiles})
	}
	if ps.wordpress {
		steps = append(steps, jobs.Step{Name: "Point WordPress back at the live address", Run: ps.restoreAddress})
	}
	return steps
}

func (ps *stagingPush) checkLive(ctx context.Context, p *jobs.Progress) error {
	if !ps.wordpress {
		return nil
	}
	var err error
	if ps.home, err = ps.svc.wpOption(ctx, ps.live, "home"); err != nil {
		return err
	}
	if ps.public, err = ps.svc.wpOption(ctx, ps.live, "blog_public"); err != nil {
		return err
	}
	p.Logf("Live WordPress address: %s", ps.home)
	return nil
}

func (ps *stagingPush) pushDatabases(ctx context.Context, p *jobs.Progress) error {
	for _, d := range ps.dbs {
		if err := ps.svc.copyDB(ctx, d.engine, ps.stg, d.from, ps.live, d.to, true); err != nil {
			return err
		}
		p.Logf("%s database %s replaced by %s", d.name, d.to, d.from)
	}
	return nil
}

func (ps *stagingPush) pushFiles(ctx context.Context, p *jobs.Progress) error {
	var res agentproto.SiteCopyResult
	err := ps.svc.agent.Call(ctx, agentproto.OpSiteCopy, agentproto.SiteCopyParams{From: ps.stg.Slug, To: ps.live.Slug, Keep: []string{"wp-config.php"}}, &res)
	if err == nil {
		p.Logf("Copied %s of files; the live site kept its own wp-config.php", format.Bytes(res.Bytes))
	}
	return err
}

func (ps *stagingPush) restoreAddress(ctx context.Context, p *jobs.Progress) error {
	host := stack.CanonicalHost(ps.stg.spec())
	for _, old := range []string{"https://" + host, "http://" + host} {
		if err := ps.svc.wpReplaceURL(ctx, ps.live, old, ps.home); err != nil {
			return err
		}
	}
	if ps.public != "" {
		if _, err := ps.svc.wp(ctx, ps.live, "", 60, "option", "update", "blog_public", ps.public); err != nil {
			return err
		}
	}
	p.Logf("Addresses changed back to %s; search engine setting restored", ps.home)
	return nil
}
