package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// DBOps manages each site's MariaDB databases and users. The agent talks to
// MariaDB as root over the Unix socket (Ubuntu's root@localhost uses
// unix_socket authentication), so no password is stored anywhere.
//
// Every name is the site's slug, "_" and a short suffix, so one site can
// never name another site's database. Grants escape "_" because it is a
// wildcard in database-level privileges.
type DBOps struct {
	Stack *WebStack
	// Run executes a program; tests replace it.
	Run func(ctx context.Context, p Proc) ([]byte, error)
	// PG is the PostgreSQL side (made on first use).
	PG     *PGOps
	pgOnce sync.Once

	sandboxOnce sync.Once
	sandbox     bool
	// imports is held (shared) by each import and (exclusive) by the sweep
	// of what interrupted imports left, so the sweep never removes a
	// running import's user.
	imports sync.RWMutex
}

var (
	dbSuffixRe   = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	dbPasswordRe = regexp.MustCompile(`^[A-Za-z0-9!#%*+,.:=?@^_~-]{12,72}$`)
)

func (d *DBOps) run(ctx context.Context, p Proc) ([]byte, error) {
	if d.Run != nil {
		return d.Run(ctx, p)
	}
	return runProc(ctx, p)
}

// validDBName checks name is slug_ plus an allowed suffix.
func validDBName(slug, name string) error {
	if err := stack.ValidSlug(slug); err != nil {
		return err
	}
	suffix, ok := strings.CutPrefix(name, slug+"_")
	if !ok || !dbSuffixRe.MatchString(suffix) {
		return fault.Invalid(fmt.Sprintf("names must start with %s_ followed by up to 32 lowercase letters, digits or _", slug))
	}
	return nil
}

func validDBPassword(pw string) error {
	if !dbPasswordRe.MatchString(pw) {
		return fault.Invalid("database passwords need 12-72 characters: letters, digits and !#%*+,.:=?@^_~-")
	}
	return nil
}

// grantName escapes the LIKE wildcards "_" and "%" in a database name for
// GRANT and REVOKE (names are already restricted to [a-z0-9_]).
func grantName(db string) string { return strings.ReplaceAll(db, "_", `\_`) }

// likePrefix is a LIKE pattern for every name of the site.
func likePrefix(slug string) string { return slug + `\_%` }

func validEngine(e string) error {
	if e != agentproto.EngineMariaDB && e != agentproto.EnginePostgres {
		return fmt.Errorf("unknown database engine %q", e)
	}
	return nil
}

type dbSiteParams agentproto.DBSiteParams

func (p dbSiteParams) Validate() error {
	if err := validEngine(p.Engine); err != nil {
		return err
	}
	return stack.ValidSlug(p.Slug)
}

type dbNameParams agentproto.DBNameParams

func (p dbNameParams) Validate() error {
	if err := validEngine(p.Engine); err != nil {
		return err
	}
	return validDBName(p.Slug, p.Name)
}

type dbUserApplyParams agentproto.DBUserApplyParams

func (p dbUserApplyParams) Validate() error {
	if err := validEngine(p.Engine); err != nil {
		return err
	}
	if err := validDBName(p.Slug, p.Name); err != nil {
		return err
	}
	if p.Password != "" {
		if err := validDBPassword(p.Password); err != nil {
			return err
		}
	}
	if len(p.DBs) > 100 {
		return errors.New("too many databases")
	}
	for _, db := range p.DBs {
		if err := validDBName(p.Slug, db); err != nil {
			return err
		}
	}
	return nil
}

func (d *DBOps) installed() bool {
	_, err := os.Stat(d.Stack.path(d.Stack.OS.Database.Client))
	return err == nil
}

var errNoMariaDB = &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "MariaDB is not installed; install it from the Websites page first"}

// sql runs statements as root and returns the tab-separated rows.
func (d *DBOps) sql(ctx context.Context, statements string) ([][]string, error) {
	if !d.installed() {
		return nil, errNoMariaDB
	}
	var out bytes.Buffer
	stderr, err := d.run(ctx, Proc{
		Name: "mariadb", Args: []string{"--protocol=socket", "--user=root", "--batch", "--skip-column-names", "--raw"},
		Stdin: strings.NewReader(statements), Stdout: &out, UID: -1,
	})
	if err != nil {
		return nil, mariadbError(stderr, err)
	}
	var rows [][]string
	for line := range strings.SplitSeq(strings.TrimRight(out.String(), "\n"), "\n") {
		if line != "" {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	return rows, nil
}

// mariadbError turns client output into a message for the panel.
func mariadbError(stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if strings.Contains(msg, "Can't connect") || strings.Contains(msg, "No such file or directory") && strings.Contains(msg, "socket") {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "MariaDB is not running. Start it on the Overview page (Services) and try again."}
	}
	if msg == "" {
		msg = err.Error()
	}
	// "ERROR 1007 (HY000) at line 1: Can't create database ..." → keep the text.
	if i := strings.Index(msg, ": "); strings.HasPrefix(msg, "ERROR") && i > 0 {
		msg = msg[i+2:]
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: "MariaDB: " + tail([]byte(msg), 500, nil)}
}

// List returns the site's databases and users as MariaDB sees them.
func (d *DBOps) List(ctx context.Context, slug string) (agentproto.DBListResult, error) {
	res := agentproto.DBListResult{Installed: d.installed(), DBs: []agentproto.DBInfo{}, Users: []agentproto.DBUser{}}
	if !res.Installed {
		return res, nil
	}
	ver, err := d.sql(ctx, "SELECT VERSION();")
	if err != nil {
		var ae *agentproto.Error
		if errors.As(err, &ae) && strings.Contains(ae.Message, "not running") {
			return res, nil
		}
		return res, err
	}
	res.Running = true
	if len(ver) > 0 {
		res.Version = strings.SplitN(ver[0][0], "-", 2)[0]
	}
	if res.DBs, err = d.listDBs(ctx, slug); err != nil {
		return res, err
	}
	res.Users, err = d.listUsers(ctx, slug)
	return res, err
}

func (d *DBOps) listDBs(ctx context.Context, slug string) ([]agentproto.DBInfo, error) {
	like := likePrefix(slug)
	schemas, err := d.sql(ctx, fmt.Sprintf("SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME LIKE '%s' ORDER BY 1;", like))
	if err != nil {
		return nil, err
	}
	sizes, err := d.sql(ctx, fmt.Sprintf("SELECT TABLE_SCHEMA, COALESCE(SUM(DATA_LENGTH + INDEX_LENGTH), 0), COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA LIKE '%s' GROUP BY TABLE_SCHEMA;", like))
	if err != nil {
		return nil, err
	}
	bySchema := map[string][2]int64{}
	for _, r := range sizes {
		if len(r) == 3 {
			b, _ := strconv.ParseInt(r[1], 10, 64)
			n, _ := strconv.ParseInt(r[2], 10, 64)
			bySchema[r[0]] = [2]int64{b, n}
		}
	}
	dbs := []agentproto.DBInfo{}
	for _, r := range schemas {
		if validDBName(slug, r[0]) == nil {
			s := bySchema[r[0]]
			dbs = append(dbs, agentproto.DBInfo{Name: r[0], Bytes: s[0], Tables: int(s[1])})
		}
	}
	return dbs, nil
}

func (d *DBOps) listUsers(ctx context.Context, slug string) ([]agentproto.DBUser, error) {
	like := likePrefix(slug)
	users, err := d.sql(ctx, fmt.Sprintf("SELECT User FROM mysql.user WHERE Host = 'localhost' AND User LIKE '%s' ORDER BY 1;", like))
	if err != nil {
		return nil, err
	}
	grants, err := d.sql(ctx, fmt.Sprintf("SELECT User, Db FROM mysql.db WHERE Host = 'localhost' AND User LIKE '%s' ORDER BY 2;", like))
	if err != nil {
		return nil, err
	}
	dbsOf := map[string][]string{}
	for _, g := range grants {
		if len(g) == 2 {
			dbsOf[g[0]] = append(dbsOf[g[0]], strings.ReplaceAll(g[1], `\_`, "_"))
		}
	}
	out := []agentproto.DBUser{}
	for _, u := range users {
		if validDBName(slug, u[0]) == nil {
			out = append(out, agentproto.DBUser{Name: u[0], DBs: append([]string{}, dbsOf[u[0]]...)})
		}
	}
	return out, nil
}

func (d *DBOps) Create(ctx context.Context, slug, name string) error {
	cur, err := d.List(ctx, slug)
	if err != nil {
		return err
	}
	if !cur.Running {
		return mariadbError([]byte("Can't connect"), nil)
	}
	if slices.ContainsFunc(cur.DBs, func(x agentproto.DBInfo) bool { return x.Name == name }) {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: fmt.Sprintf("a database named %s already exists", name)}
	}
	_, err = d.sql(ctx, fmt.Sprintf("CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", name))
	return err
}

func (d *DBOps) Drop(ctx context.Context, slug, name string) error {
	cur, err := d.List(ctx, slug)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "DROP DATABASE IF EXISTS `%s`;\n", name)
	for _, u := range cur.Users {
		if slices.Contains(u.DBs, name) {
			fmt.Fprintf(&b, "REVOKE ALL PRIVILEGES ON `%s`.* FROM '%s'@'localhost';\n", grantName(name), u.Name)
		}
	}
	_, err = d.sql(ctx, b.String())
	return err
}

// ApplyUser creates or updates a user so it can use exactly p.DBs.
func (d *DBOps) ApplyUser(ctx context.Context, p agentproto.DBUserApplyParams) error {
	cur, err := d.List(ctx, p.Slug)
	if err != nil {
		return err
	}
	exists := slices.ContainsFunc(cur.Users, func(u agentproto.DBUser) bool { return u.Name == p.Name })
	if !exists && p.Password == "" {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "a new database user needs a password"}
	}
	for _, db := range p.DBs {
		if !slices.ContainsFunc(cur.DBs, func(x agentproto.DBInfo) bool { return x.Name == db }) {
			return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: fmt.Sprintf("database %s does not exist", db)}
		}
	}
	var b strings.Builder
	if !exists {
		fmt.Fprintf(&b, "CREATE USER '%s'@'localhost' IDENTIFIED BY '%s';\n", p.Name, p.Password)
	} else if p.Password != "" {
		fmt.Fprintf(&b, "ALTER USER '%s'@'localhost' IDENTIFIED BY '%s';\n", p.Name, p.Password)
	}
	fmt.Fprintf(&b, "REVOKE ALL PRIVILEGES, GRANT OPTION FROM '%s'@'localhost';\n", p.Name)
	for _, db := range p.DBs {
		fmt.Fprintf(&b, "GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'localhost';\n", grantName(db), p.Name)
	}
	_, err = d.sql(ctx, b.String())
	return err
}

func (d *DBOps) DropUser(ctx context.Context, name string) error {
	_, err := d.sql(ctx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'localhost';", name))
	return err
}

// dropSite removes every database and user of a site (site deletion).
func (d *DBOps) dropSite(ctx context.Context, slug string) error {
	cur, err := d.List(ctx, slug)
	if err != nil || !cur.Running {
		return err
	}
	if err := d.dropPMALogins(ctx, slug); err != nil {
		return err
	}
	var b strings.Builder
	for _, db := range cur.DBs {
		fmt.Fprintf(&b, "DROP DATABASE IF EXISTS `%s`;\n", db.Name)
	}
	for _, u := range cur.Users {
		fmt.Fprintf(&b, "DROP USER IF EXISTS '%s'@'localhost';\n", u.Name)
	}
	if b.Len() == 0 {
		return nil
	}
	_, err = d.sql(ctx, b.String())
	return err
}

func (d *DBOps) exists(ctx context.Context, slug, name string) error {
	cur, err := d.List(ctx, slug)
	if err != nil {
		return err
	}
	if !cur.Running {
		return mariadbError([]byte("Can't connect"), nil)
	}
	if !slices.ContainsFunc(cur.DBs, func(x agentproto.DBInfo) bool { return x.Name == name }) {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: fmt.Sprintf("database %s does not exist", name)}
	}
	return nil
}

// Export streams a gzip-compressed dump of one database.
func (d *DBOps) Export(ctx context.Context, slug, name string, w io.Writer) error {
	if err := d.exists(ctx, slug, name); err != nil {
		return err
	}
	zw := gzip.NewWriter(w)
	stderr, err := d.run(ctx, Proc{
		Name: "mariadb-dump",
		Args: []string{"--protocol=socket", "--user=root", "--single-transaction", "--quick", "--routines", "--triggers",
			"--hex-blob", "--default-character-set=utf8mb4", "--", name},
		Stdout: zw, UID: -1,
	})
	if err != nil {
		return mariadbError(stderr, err)
	}
	return zw.Close()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// dbEngine is MariaDB or PostgreSQL behind the same operations.
type dbEngine interface {
	List(ctx context.Context, slug string) (agentproto.DBListResult, error)
	Create(ctx context.Context, slug, name string) error
	Drop(ctx context.Context, slug, name string) error
	ApplyUser(ctx context.Context, p agentproto.DBUserApplyParams) error
	DropUser(ctx context.Context, name string) error
	Export(ctx context.Context, slug, name string, w io.Writer) error
	Import(ctx context.Context, slug, name string, r io.Reader) (agentproto.DBImportResult, error)
	Replace(ctx context.Context, slug, db string, r io.Reader) error
	dataDir() string
}

func (d *DBOps) dataDir() string { return d.Stack.OS.Database.DataDir }

func (g *PGOps) dataDir() string { return g.Stack.OS.Postgres.DataDir() }

// engine picks MariaDB (empty) or PostgreSQL.
func (d *DBOps) engine(name string) dbEngine {
	if name == agentproto.EnginePostgres {
		return d.pg()
	}
	return d
}

// loadSpace checks there is room for a dump of size bytes to load.
func (d *DBOps) loadSpace(e dbEngine, size int64, what string) error {
	if size <= 0 {
		return nil
	}
	return d.Stack.requireFree(e.dataDir(), uint64(size)*importExpansion, what)
}

// registerDBOps serves both engines through the same operations.
func registerDBOps(s *Server, d *DBOps) {
	go d.sweepImports(context.Background())
	go d.pg().sweepImports(context.Background())
	s.Register(Op{Name: agentproto.OpDBList, Handle: Typed(func(ctx context.Context, p dbSiteParams) (agentproto.DBListResult, error) {
		return d.engine(p.Engine).List(ctx, p.Slug)
	})})
	s.Register(Op{Name: agentproto.OpDBCreate, Handle: Typed(func(ctx context.Context, p dbNameParams) (struct{}, error) {
		return struct{}{}, d.engine(p.Engine).Create(ctx, p.Slug, p.Name)
	})})
	s.Register(Op{Name: agentproto.OpDBDrop, Handle: Typed(func(ctx context.Context, p dbNameParams) (struct{}, error) {
		return struct{}{}, d.engine(p.Engine).Drop(ctx, p.Slug, p.Name)
	})})
	s.Register(Op{Name: agentproto.OpDBUserApply, Handle: Typed(func(ctx context.Context, p dbUserApplyParams) (struct{}, error) {
		return struct{}{}, d.engine(p.Engine).ApplyUser(ctx, agentproto.DBUserApplyParams(p))
	})})
	s.Register(Op{Name: agentproto.OpDBUserDrop, Handle: Typed(func(ctx context.Context, p dbNameParams) (struct{}, error) {
		return struct{}{}, d.engine(p.Engine).DropUser(ctx, p.Name)
	})})
	s.Register(Op{Name: agentproto.OpDBExport, Timeout: 2 * time.Hour, Download: TypedDownload(func(ctx context.Context, p dbNameParams, w io.Writer) (struct{}, error) {
		return struct{}{}, d.engine(p.Engine).Export(ctx, p.Slug, p.Name, w)
	})})
	s.Register(Op{Name: agentproto.OpDBImport, Timeout: 2 * time.Hour, Upload: TypedUpload(func(ctx context.Context, p dbNameParams, r io.Reader) (agentproto.DBImportResult, error) {
		e := d.engine(p.Engine)
		if err := d.loadSpace(e, p.Size, "import this database"); err != nil {
			return agentproto.DBImportResult{}, err
		}
		return e.Import(ctx, p.Slug, p.Name, r)
	})})
	// db.replace empties a database (making it if missing) and loads a dump
	// into it; its users keep their access (a staging copy pushed to live).
	s.Register(Op{Name: agentproto.OpDBReplace, Timeout: 2 * time.Hour, Upload: TypedUpload(func(ctx context.Context, p dbNameParams, r io.Reader) (struct{}, error) {
		e := d.engine(p.Engine)
		if err := d.loadSpace(e, p.Size, "load this database"); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, e.Replace(ctx, p.Slug, p.Name, r)
	})})
}
