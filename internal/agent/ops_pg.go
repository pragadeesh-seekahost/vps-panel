package agent

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// PGOps manages each site's PostgreSQL databases and users. The agent talks
// to PostgreSQL as the postgres system user over the Unix socket (peer
// authentication), so no password is stored anywhere. Websites connect to
// 127.0.0.1 with their user's password; PostgreSQL listens on this server
// only.
//
// Names follow the MariaDB rules (the site's slug, "_" and a short suffix).
// Each database is owned by a role of its own, "<db>@owner", that cannot
// log in. A user given the database becomes a member of that role, and
// connecting to the database switches to it, so every table belongs to
// the database and all its users share them, as with MariaDB's grants. No
// one else may connect: CONNECT is taken from everyone (PUBLIC), and the
// public schema of a site's database belongs to its owner role.
type PGOps struct {
	Stack *WebStack
	// Run executes a program; tests replace it.
	Run func(ctx context.Context, p Proc) ([]byte, error)

	// imports is held (shared) by each import and (exclusive) by the sweep
	// of what interrupted imports left.
	imports sync.RWMutex
}

func ownerRole(db string) string { return db + "@owner" }

// pgIdent quotes an identifier (names are already restricted to [a-z0-9_@]).
func pgIdent(s string) string { return `"` + s + `"` }

func (g *PGOps) run(ctx context.Context, p Proc) ([]byte, error) {
	if g.Run != nil {
		return g.Run(ctx, p)
	}
	return runProc(ctx, p)
}

func (g *PGOps) installed() bool { return g.Stack.pgInstalled() }

var errNoPostgres = &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "PostgreSQL is not installed; install it from the Websites page first"}

// postgresUser is the postgres system user's uid and gid.
func (g *PGOps) postgresUser() (int, int, error) {
	if g.Stack.LookupUser != nil {
		return g.Stack.LookupUser("postgres")
	}
	u, err := user.Lookup("postgres")
	if err != nil {
		return 0, 0, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid, nil
}

// sql runs statements in a database as the postgres superuser and returns
// the tab-separated rows. Each statement commits on its own (CREATE
// DATABASE cannot run inside a transaction); the first error stops it.
func (g *PGOps) sql(ctx context.Context, db, statements string) ([][]string, error) {
	if !g.installed() {
		return nil, errNoPostgres
	}
	uid, gid, err := g.postgresUser()
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	stderr, err := g.run(ctx, Proc{
		Name: "psql", Args: []string{"-X", "-q", "-A", "-t", "-F", "\t", "-v", "ON_ERROR_STOP=1", "-d", db},
		Stdin: strings.NewReader(statements), Stdout: &out, UID: uid, GID: gid, Dir: "/",
		Env: []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "PSQL_HISTORY=/dev/null"},
	})
	if err != nil {
		return nil, pgError(stderr, err)
	}
	var rows [][]string
	for line := range strings.SplitSeq(strings.TrimRight(out.String(), "\n"), "\n") {
		if line != "" {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	return rows, nil
}

// pgError turns psql's output into a message for the panel.
func pgError(stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if strings.Contains(msg, "could not connect") || strings.Contains(msg, "No such file or directory") && strings.Contains(msg, "socket") ||
		strings.Contains(msg, "connection to server") && strings.Contains(msg, "failed") && strings.Contains(msg, "socket") {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PostgreSQL is not running. Start it on the Overview page (Services) and try again."}
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	// "psql:<stdin>:3: ERROR:  database ... already exists" → keep the text.
	if i := strings.Index(msg, "ERROR:"); i >= 0 {
		msg = strings.TrimSpace(msg[i+len("ERROR:"):])
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PostgreSQL: " + tail([]byte(msg), 500, nil)}
}

func notRunning(err error) bool {
	var ae *agentproto.Error
	return errors.As(err, &ae) && strings.Contains(ae.Message, "not running")
}

// likeSite is a LIKE pattern (with ESCAPE '\') for every name of the site.
func likeSite(slug string) string { return slug + `\_%` }

// List returns the site's databases and users as PostgreSQL sees them.
func (g *PGOps) List(ctx context.Context, slug string) (agentproto.DBListResult, error) {
	res := agentproto.DBListResult{Installed: g.installed(), DBs: []agentproto.DBInfo{}, Users: []agentproto.DBUser{}}
	if !res.Installed {
		return res, nil
	}
	like := likeSite(slug)
	rows, err := g.sql(ctx, "postgres", fmt.Sprintf(`SELECT 'v', current_setting('server_version');
SELECT 'd', datname, pg_database_size(datname) FROM pg_database WHERE NOT datistemplate AND datname LIKE '%s' ESCAPE '\' ORDER BY 2;
SELECT 'u', rolname FROM pg_roles WHERE rolcanlogin AND rolname LIKE '%s' ESCAPE '\' ORDER BY 2;
SELECT 'm', m.rolname, g.rolname FROM pg_auth_members a JOIN pg_roles g ON g.oid = a.roleid JOIN pg_roles m ON m.oid = a.member
  WHERE m.rolname LIKE '%s' ESCAPE '\' AND g.rolname LIKE '%%@owner' ORDER BY 3;`, like, like, like))
	if err != nil {
		if notRunning(err) {
			return res, nil
		}
		return res, err
	}
	res.Running = true
	dbsOf := map[string][]string{}
	var users []string
	for _, r := range rows {
		switch {
		case r[0] == "v" && len(r) == 2:
			res.Version = strings.Fields(r[1])[0]
		case r[0] == "d" && len(r) == 3 && validDBName(slug, r[1]) == nil:
			b, _ := strconv.ParseInt(r[2], 10, 64)
			res.DBs = append(res.DBs, agentproto.DBInfo{Name: r[1], Bytes: b})
		case r[0] == "u" && len(r) == 2 && validDBName(slug, r[1]) == nil:
			users = append(users, r[1])
		case r[0] == "m" && len(r) == 3:
			dbsOf[r[1]] = append(dbsOf[r[1]], strings.TrimSuffix(r[2], "@owner"))
		}
	}
	for i, d := range res.DBs {
		// Tables of the site's own schemas; a database that cannot be read
		// right now (being restored) just shows none.
		if t, err := g.sql(ctx, d.Name, "SELECT count(*) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema');"); err == nil && len(t) > 0 {
			res.DBs[i].Tables, _ = strconv.Atoi(t[0][0])
		}
	}
	for _, u := range users {
		dbs := dbsOf[u]
		if dbs == nil {
			dbs = []string{}
		}
		res.Users = append(res.Users, agentproto.DBUser{Name: u, DBs: dbs})
	}
	return res, nil
}

func (g *PGOps) running(ctx context.Context, slug string) (agentproto.DBListResult, error) {
	cur, err := g.List(ctx, slug)
	if err != nil {
		return cur, err
	}
	if !cur.Installed {
		return cur, errNoPostgres
	}
	if !cur.Running {
		return cur, pgError([]byte("could not connect"), nil)
	}
	return cur, nil
}

// createSQL makes a database owned by its own role, closed to everyone
// else. The role may be left from an interrupted attempt.
func createSQL(db string) string {
	o := pgIdent(ownerRole(db))
	return fmt.Sprintf(`DO $$ BEGIN CREATE ROLE %s NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
CREATE DATABASE %s OWNER %s ENCODING 'UTF8' TEMPLATE template0;
REVOKE ALL ON DATABASE %s FROM PUBLIC;
`, o, pgIdent(db), o, pgIdent(db))
}

// schemaSQL gives the database's public schema to its owner role.
func schemaSQL(db string) string {
	return fmt.Sprintf("ALTER SCHEMA public OWNER TO %s;\nREVOKE ALL ON SCHEMA public FROM PUBLIC;\n", pgIdent(ownerRole(db)))
}

// terminateSQL ends every session of a database (before dropping it).
func terminateSQL(db string) string {
	return fmt.Sprintf("SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE datname = '%s' AND pid <> pg_backend_pid();\n", db)
}

func (g *PGOps) Create(ctx context.Context, slug, name string) error {
	cur, err := g.running(ctx, slug)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(cur.DBs, func(x agentproto.DBInfo) bool { return x.Name == name }) {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: fmt.Sprintf("a database named %s already exists", name)}
	}
	if _, err := g.sql(ctx, "postgres", createSQL(name)); err != nil {
		return err
	}
	_, err = g.sql(ctx, name, schemaSQL(name))
	return err
}

func (g *PGOps) Drop(ctx context.Context, slug, name string) error {
	if _, err := g.running(ctx, slug); err != nil {
		return err
	}
	_, err := g.sql(ctx, "postgres", terminateSQL(name)+fmt.Sprintf("DROP DATABASE IF EXISTS %s;\nDROP ROLE IF EXISTS %s;\n", pgIdent(name), pgIdent(ownerRole(name))))
	return err
}

// grantSQL lets a user use a database: membership of its owner role, and
// switching to that role on connecting, so what it creates is shared.
func grantSQL(user, db string) string {
	return fmt.Sprintf("GRANT %s TO %s;\nALTER ROLE %s IN DATABASE %s SET role TO '%s';\n",
		pgIdent(ownerRole(db)), pgIdent(user), pgIdent(user), pgIdent(db), ownerRole(db))
}

func revokeSQL(user, db string) string {
	return fmt.Sprintf("REVOKE %s FROM %s;\nALTER ROLE %s IN DATABASE %s RESET role;\n",
		pgIdent(ownerRole(db)), pgIdent(user), pgIdent(user), pgIdent(db))
}

// ApplyUser creates or updates a user so it can use exactly p.DBs.
func (g *PGOps) ApplyUser(ctx context.Context, p agentproto.DBUserApplyParams) error {
	cur, err := g.running(ctx, p.Slug)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cur.Users, func(u agentproto.DBUser) bool { return u.Name == p.Name })
	if i < 0 && p.Password == "" {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "a new database user needs a password"}
	}
	for _, db := range p.DBs {
		if !slices.ContainsFunc(cur.DBs, func(x agentproto.DBInfo) bool { return x.Name == db }) {
			return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: fmt.Sprintf("database %s does not exist", db)}
		}
	}
	var b strings.Builder
	switch {
	case i < 0:
		fmt.Fprintf(&b, "CREATE ROLE %s LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '%s';\n", pgIdent(p.Name), p.Password)
	case p.Password != "":
		fmt.Fprintf(&b, "ALTER ROLE %s PASSWORD '%s';\n", pgIdent(p.Name), p.Password)
	}
	var had []string
	if i >= 0 {
		had = cur.Users[i].DBs
	}
	for _, db := range had {
		if !slices.Contains(p.DBs, db) {
			b.WriteString(revokeSQL(p.Name, db))
		}
	}
	for _, db := range p.DBs {
		b.WriteString(grantSQL(p.Name, db))
	}
	_, err = g.sql(ctx, "postgres", b.String())
	return err
}

// DropUser removes a site's user. What it owns belongs to the databases'
// owner roles (it switched to them), so nothing stops the drop.
func (g *PGOps) DropUser(ctx context.Context, name string) error {
	_, err := g.sql(ctx, "postgres", fmt.Sprintf("DROP ROLE IF EXISTS %s;", pgIdent(name)))
	return err
}

// dropSite removes every database and user of a site (site deletion).
func (g *PGOps) dropSite(ctx context.Context, slug string) error {
	if !g.installed() {
		return nil
	}
	cur, err := g.List(ctx, slug)
	if err != nil || !cur.Running {
		return err
	}
	var b strings.Builder
	for _, db := range cur.DBs {
		b.WriteString(terminateSQL(db.Name))
		fmt.Fprintf(&b, "DROP DATABASE IF EXISTS %s;\nDROP ROLE IF EXISTS %s;\n", pgIdent(db.Name), pgIdent(ownerRole(db.Name)))
	}
	for _, u := range cur.Users {
		fmt.Fprintf(&b, "DROP ROLE IF EXISTS %s;\n", pgIdent(u.Name))
	}
	if b.Len() == 0 {
		return nil
	}
	_, err = g.sql(ctx, "postgres", b.String())
	return err
}

func (g *PGOps) exists(ctx context.Context, slug, name string) error {
	cur, err := g.running(ctx, slug)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(cur.DBs, func(x agentproto.DBInfo) bool { return x.Name == name }) {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: fmt.Sprintf("database %s does not exist", name)}
	}
	return nil
}

// dump writes a plain SQL dump without owners or privileges, so it loads
// into any database whatever its roles are called.
func (g *PGOps) dump(ctx context.Context, name string, w io.Writer) error {
	uid, gid, err := g.postgresUser()
	if err != nil {
		return err
	}
	stderr, err := g.run(ctx, Proc{
		Name: "pg_dump", Args: []string{"--no-owner", "--no-privileges", "--format=plain", "--encoding=UTF8", "-d", name},
		Stdout: w, UID: uid, GID: gid, Dir: "/", Env: []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"},
	})
	if err != nil {
		return pgError(stderr, err)
	}
	return nil
}

// Export streams a gzip-compressed dump of one database.
func (g *PGOps) Export(ctx context.Context, slug, name string, w io.Writer) error {
	if err := g.exists(ctx, slug, name); err != nil {
		return err
	}
	zw := gzip.NewWriter(w)
	if err := g.dump(ctx, name, zw); err != nil {
		return err
	}
	return zw.Close()
}

// pgImportPrefix names the temporary roles imports run as.
const pgImportPrefix = "skpimp_"

// Import loads SQL (plain or gzip) into one database. The SQL comes from the
// customer, so it never runs as the superuser: a temporary role that is a
// member of the database's owner role only runs it, through psql running as
// the site's system user, connecting to 127.0.0.1 with a password file only
// that user can read. The first error stops it.
func (g *PGOps) Import(ctx context.Context, slug, name string, r io.Reader) (res agentproto.DBImportResult, retErr error) {
	g.imports.RLock()
	defer g.imports.RUnlock()
	if err := g.exists(ctx, slug, name); err != nil {
		return agentproto.DBImportResult{}, err
	}
	uid, gid, err := g.Stack.lookupUser(stack.SystemUser(slug))
	if err != nil {
		return agentproto.DBImportResult{}, err
	}

	br := bufio.NewReaderSize(r, 64<<10)
	var sqlIn io.Reader = br
	if magic, err := br.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return agentproto.DBImportResult{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the file looks compressed but is not valid gzip"}
		}
		defer zr.Close()
		sqlIn = zr
	}
	counter := &countingReader{r: sqlIn}

	tmpUser := pgImportPrefix + randomHex(6)
	tmpPass := randomHex(16)
	if _, err := g.sql(ctx, "postgres", fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s';\n", pgIdent(tmpUser), tmpPass)+grantSQL(tmpUser, name)); err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer func() {
		// The role must not outlive the import: a failure to remove it is
		// reported, never hidden (the next agent start sweeps it as well).
		derr := g.dropTempRole(context.WithoutCancel(ctx), name, tmpUser)
		if derr == nil {
			return
		}
		msg := "its temporary login (" + tmpUser + ") could not be removed: " + derr.Error()
		var ae *agentproto.Error
		switch {
		case retErr == nil:
			retErr = &agentproto.Error{Code: agentproto.CodeInternal, Message: "The import finished, but " + msg}
		case errors.As(retErr, &ae):
			ae.Message += "; also, " + msg
		}
	}()

	f, err := os.CreateTemp(g.Stack.path(filepath.Join(stack.HomeDir(slug), "tmp")), ".skpanel-import-*.pgpass")
	if err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer os.Remove(f.Name())
	fmt.Fprintf(f, "127.0.0.1:5432:%s:%s:%s\n", name, tmpUser, tmpPass)
	if err := f.Chown(uid, gid); err != nil {
		f.Close()
		return agentproto.DBImportResult{}, err
	}
	if err := f.Chmod(0o600); err != nil { // psql refuses a password file others could read
		f.Close()
		return agentproto.DBImportResult{}, err
	}
	if err := f.Close(); err != nil {
		return agentproto.DBImportResult{}, err
	}

	home := stack.HomeDir(slug)
	stderr, err := g.run(ctx, Proc{
		Name: "psql", Args: []string{"-X", "-q", "-v", "ON_ERROR_STOP=1", "-h", "127.0.0.1", "-p", "5432", "-U", tmpUser, "-d", name, "-f", "-"},
		Stdin: counter, Stdout: io.Discard, UID: uid, GID: gid, Dir: home,
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + home, "LANG=C.UTF-8", "PGPASSFILE=" + f.Name(), "PSQL_HISTORY=/dev/null"},
	})
	res.Bytes = counter.n
	if err != nil {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		err = pgError(stderr, err)
		var ae *agentproto.Error
		if errors.As(err, &ae) {
			ae.Message += ". The import stopped there; what came before it is in the database. Dumps made with pg_dump --no-owner --no-privileges load best. To start over, import into an empty database or restore a backup"
		}
		return res, err
	}
	return res, nil
}

// dropTempRole removes an import's role: its sessions end first (psql may
// have just exited, its server process not yet), anything it owns in the
// database goes, and the drop is tried again for a few seconds.
func (g *PGOps) dropTempRole(ctx context.Context, db, role string) error {
	var err error
	for range 5 {
		_, _ = g.sql(ctx, db, fmt.Sprintf("DROP OWNED BY %s;", pgIdent(role)))
		_, err = g.sql(ctx, "postgres", fmt.Sprintf(
			"SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE usename = '%s';\nDROP ROLE IF EXISTS %s;\n", role, pgIdent(role)))
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
	return err
}

// sweepImports removes what imports cut off by an agent crash or restart
// left: temporary roles and their password files. It runs when the agent
// starts.
func (g *PGOps) sweepImports(ctx context.Context) {
	if g.Stack == nil || g.Stack.OS == nil || !g.installed() {
		return
	}
	g.imports.Lock()
	defer g.imports.Unlock()
	files, _ := filepath.Glob(g.Stack.path(filepath.Join(stack.HomeDir("*"), "tmp", ".skpanel-import-*.pgpass")))
	for _, f := range files {
		_ = os.Remove(f)
	}
	var rows [][]string
	var err error
	for range 12 { // PostgreSQL may still be starting after a reboot
		if rows, err = g.sql(ctx, "postgres", fmt.Sprintf(`SELECT rolname FROM pg_roles WHERE rolname LIKE '%s%%' ESCAPE '\';`, strings.ReplaceAll(pgImportPrefix, "_", `\_`))); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
	if err != nil {
		return
	}
	var b strings.Builder
	for _, r := range rows {
		if len(r) > 0 && strings.HasPrefix(r[0], pgImportPrefix) {
			fmt.Fprintf(&b, "DROP ROLE IF EXISTS %s;\n", pgIdent(r[0]))
		}
	}
	if b.Len() > 0 {
		_, _ = g.sql(ctx, "postgres", b.String())
	}
}

// restore empties a database and loads a dump into it. The owner role and
// its members stay; their switch to it is set again (dropping a database
// drops its per-database settings).
func (g *PGOps) restore(ctx context.Context, slug, db string, r io.Reader) error {
	members, err := g.sql(ctx, "postgres", fmt.Sprintf(`SELECT m.rolname FROM pg_auth_members a JOIN pg_roles g ON g.oid = a.roleid JOIN pg_roles m ON m.oid = a.member WHERE g.rolname = '%s';`, ownerRole(db)))
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(terminateSQL(db))
	fmt.Fprintf(&b, "DROP DATABASE IF EXISTS %s;\n", pgIdent(db))
	b.WriteString(createSQL(db))
	for _, m := range members {
		if len(m) > 0 && validDBName(slug, m[0]) == nil {
			b.WriteString(grantSQL(m[0], db))
		}
	}
	if _, err := g.sql(ctx, "postgres", b.String()); err != nil {
		return err
	}
	if _, err := g.sql(ctx, db, schemaSQL(db)); err != nil {
		return err
	}
	_, err = g.Import(ctx, slug, db, r)
	return err
}

// pgConfFile keeps PostgreSQL on this server only.
const pgConfName = "90-skpanel.conf"

var pgConf = []byte(`# Managed by skpanel. PostgreSQL answers on this server only: websites
# connect to 127.0.0.1; nothing from the internet reaches it.
listen_addresses = 'localhost'
password_encryption = 'scram-sha-256'
`)

// configure writes the panel's settings (restarting PostgreSQL only when
// they changed, and taking them back out if it will not start) and closes
// the shared databases to site users. It reports a change.
func (g *PGOps) configure(ctx context.Context) (bool, error) {
	w := g.Stack
	if !g.installed() {
		return false, errNoPostgres
	}
	txn := &fileTxn{root: w.Root}
	changed, err := txn.Write(w.OS.Postgres.ConfDir()+"/"+pgConfName, pgConf, 0o644)
	if err != nil {
		return false, err
	}
	unit := w.OS.Services.PostgreSQL + ".service"
	action := "start" // installed earlier but stopped: it runs from now on
	if changed {
		action = "restart"
	}
	if out, err := w.run(ctx, "systemctl", action, unit); err != nil {
		journal, _ := w.run(ctx, "journalctl", "-u", unit, "-n", "15", "--no-pager", "-o", "cat")
		if changed {
			_ = txn.Rollback()
			_, _ = w.run(ctx, "systemctl", "restart", unit)
		}
		return false, cmdError("starting PostgreSQL", append(append(out, '\n'), journal...), err)
	}
	// The distribution's postgresql.service starts the clusters at boot.
	if out, err := w.run(ctx, "systemctl", "enable", "postgresql.service"); err != nil {
		return changed, cmdError("starting PostgreSQL at boot", out, err)
	}
	// Every role may connect to the shared "postgres" database and, before
	// PostgreSQL 15, create tables in any database's public schema. Site
	// users get neither: their own databases are all they reach.
	var lastErr error
	for range 15 { // just started or restarted: wait for it to answer
		_, lastErr = g.sql(ctx, "postgres", "REVOKE CONNECT, TEMPORARY ON DATABASE postgres FROM PUBLIC;\nREVOKE CREATE ON SCHEMA public FROM PUBLIC;\n")
		if lastErr == nil || !notRunning(lastErr) {
			break
		}
		select {
		case <-ctx.Done():
			return changed, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if lastErr != nil {
		return changed, lastErr
	}
	_, err = g.sql(ctx, "template1", "REVOKE CREATE ON SCHEMA public FROM PUBLIC;\n")
	return changed, err
}

// pg returns the PostgreSQL side of the database operations.
func (d *DBOps) pg() *PGOps {
	d.pgOnce.Do(func() {
		if d.PG == nil {
			d.PG = &PGOps{Stack: d.Stack, Run: d.Run}
		}
	})
	return d.PG
}
