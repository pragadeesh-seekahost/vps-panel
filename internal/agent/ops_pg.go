package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Peer auth as postgres: no password is stored. Each database belongs to a NOLOGIN role "<db>@owner";
// users are its members and switch to it on connect, so tables are shared. CONNECT is revoked from PUBLIC.
type PGOps struct {
	Stack *WebStack
	Run   func(ctx context.Context, p Proc) ([]byte, error)

	imports sync.RWMutex
}

func ownerRole(db string) string { return db + "@owner" }

func pgIdent(s string) string { return `"` + s + `"` }

func (g *PGOps) run(ctx context.Context, p Proc) ([]byte, error) {
	if g.Run != nil {
		return g.Run(ctx, p)
	}
	return runProc(ctx, p)
}

func (g *PGOps) installed() bool { return g.Stack.pgInstalled() }

var errNoPostgres = &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "PostgreSQL is not installed; install it from the Websites page first"}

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

func pgError(stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if strings.Contains(msg, "could not connect") || strings.Contains(msg, "No such file or directory") && strings.Contains(msg, "socket") ||
		strings.Contains(msg, "connection to server") && strings.Contains(msg, "failed") && strings.Contains(msg, "socket") {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PostgreSQL is not running. Start it on the Overview page (Services) and try again."}
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if i := strings.Index(msg, "ERROR:"); i >= 0 {
		msg = strings.TrimSpace(msg[i+len("ERROR:"):])
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: "PostgreSQL: " + tail([]byte(msg), 500, nil)}
}

func notRunning(err error) bool {
	var ae *agentproto.Error
	return errors.As(err, &ae) && strings.Contains(ae.Message, "not running")
}

func likeSite(slug string) string { return slug + `\_%` }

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

func createSQL(db string) string {
	o := pgIdent(ownerRole(db))
	return fmt.Sprintf(`DO $$ BEGIN CREATE ROLE %s NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
CREATE DATABASE %s OWNER %s ENCODING 'UTF8' TEMPLATE template0;
REVOKE ALL ON DATABASE %s FROM PUBLIC;
`, o, pgIdent(db), o, pgIdent(db))
}

func schemaSQL(db string) string {
	return fmt.Sprintf("ALTER SCHEMA public OWNER TO %s;\nREVOKE ALL ON SCHEMA public FROM PUBLIC;\n", pgIdent(ownerRole(db)))
}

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

func grantSQL(user, db string) string {
	return fmt.Sprintf("GRANT %s TO %s;\nALTER ROLE %s IN DATABASE %s SET role TO '%s';\n",
		pgIdent(ownerRole(db)), pgIdent(user), pgIdent(user), pgIdent(db), ownerRole(db))
}

func revokeSQL(user, db string) string {
	return fmt.Sprintf("REVOKE %s FROM %s;\nALTER ROLE %s IN DATABASE %s RESET role;\n",
		pgIdent(ownerRole(db)), pgIdent(user), pgIdent(user), pgIdent(db))
}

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

func (g *PGOps) DropUser(ctx context.Context, name string) error {
	_, err := g.sql(ctx, "postgres", fmt.Sprintf("DROP ROLE IF EXISTS %s;", pgIdent(name)))
	return err
}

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

// Dropping a database drops its per-database settings, so the role switch is set again.
func (g *PGOps) Replace(ctx context.Context, slug, db string, r io.Reader) error {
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

const pgConfName = "90-skpanel.conf"

var pgConf = []byte(`# Managed by skpanel. PostgreSQL answers on this server only: websites
# connect to 127.0.0.1; nothing from the internet reaches it.
listen_addresses = 'localhost'
password_encryption = 'scram-sha-256'
`)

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
	action := "start"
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
	if out, err := w.run(ctx, "systemctl", "enable", "postgresql.service"); err != nil {
		return changed, cmdError("starting PostgreSQL at boot", out, err)
	}
	var lastErr error
	for range 15 {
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

func (d *DBOps) pg() *PGOps {
	d.pgOnce.Do(func() {
		if d.PG == nil {
			d.PG = &PGOps{Stack: d.Stack, Run: d.Run}
		}
	})
	return d.PG
}
