package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// pgCall is one program the PostgreSQL operations ran.
type pgCall struct {
	name, db, sql string
	uid           int
	env           []string
}

// fakePG answers psql like a server holding one site's databases and users.
type fakePG struct {
	mu    sync.Mutex
	calls []pgCall
	dbs   []string
	users map[string][]string // user -> databases
}

func (f *fakePG) run(_ context.Context, p Proc) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var in []byte
	if p.Stdin != nil {
		in, _ = io.ReadAll(p.Stdin)
	}
	db := ""
	for i, a := range p.Args {
		if a == "-d" && i+1 < len(p.Args) {
			db = p.Args[i+1]
		}
	}
	f.calls = append(f.calls, pgCall{name: p.Name, db: db, sql: string(in), uid: p.UID, env: p.Env})
	if p.Stdout != nil && strings.Contains(string(in), "current_setting('server_version')") {
		out := "v\t16.4 (Ubuntu 16.4-1)\n"
		for _, d := range f.dbs {
			out += "d\t" + d + "\t8192\n"
		}
		for u, dbs := range f.users {
			out += "u\t" + u + "\n"
			for _, d := range dbs {
				out += "m\t" + u + "\t" + d + "@owner\n"
			}
		}
		_, _ = io.WriteString(p.Stdout, out)
	}
	return nil, nil
}

func (f *fakePG) sqlIn(db string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b strings.Builder
	for _, c := range f.calls {
		if c.name == "psql" && c.db == db {
			b.WriteString(c.sql)
		}
	}
	return b.String()
}

func newTestPG(t *testing.T) (*PGOps, *fakePG, *WebStack) {
	t.Helper()
	w, sys := newTestStack(t)
	sys.users["s_shop"] = true
	mustWrite(t, w.path(testOS.Postgres.BinDir()+"/postgres"), "")
	if err := os.MkdirAll(w.path(stack.HomeDir("shop")+"/tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := &fakePG{users: map[string][]string{}}
	return &PGOps{Stack: w, Run: fake.run}, fake, w
}

func TestPGCreateAndGrants(t *testing.T) {
	g, fake, _ := newTestPG(t)
	ctx := context.Background()
	if err := g.Create(ctx, "shop", "shop_app"); err != nil {
		t.Fatal(err)
	}
	sql := fake.sqlIn("postgres")
	for _, want := range []string{
		`CREATE ROLE "shop_app@owner" NOLOGIN`,
		`CREATE DATABASE "shop_app" OWNER "shop_app@owner" ENCODING 'UTF8' TEMPLATE template0;`,
		`REVOKE ALL ON DATABASE "shop_app" FROM PUBLIC;`,
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("create: missing %q in\n%s", want, sql)
		}
	}
	if s := fake.sqlIn("shop_app"); !strings.Contains(s, `ALTER SCHEMA public OWNER TO "shop_app@owner";`) || !strings.Contains(s, "REVOKE ALL ON SCHEMA public FROM PUBLIC;") {
		t.Errorf("the database's schema not given to its owner role:\n%s", s)
	}

	// An existing user moved from one database to another: access to the
	// old one is taken away, the new one granted with the switch to its
	// owner role.
	fake.dbs = []string{"shop_app", "shop_old"}
	fake.users["shop_web"] = []string{"shop_old"}
	fake.calls = nil
	if err := g.ApplyUser(ctx, agentproto.DBUserApplyParams{Slug: "shop", Name: "shop_web", DBs: []string{"shop_app"}}); err != nil {
		t.Fatal(err)
	}
	sql = fake.sqlIn("postgres")
	for _, want := range []string{
		`REVOKE "shop_old@owner" FROM "shop_web";`, `ALTER ROLE "shop_web" IN DATABASE "shop_old" RESET role;`,
		`GRANT "shop_app@owner" TO "shop_web";`, `ALTER ROLE "shop_web" IN DATABASE "shop_app" SET role TO 'shop_app@owner';`,
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("apply user: missing %q in\n%s", want, sql)
		}
	}
	if strings.Contains(sql, "PASSWORD") {
		t.Error("the password changed without being asked")
	}
	// A new user needs a password and gets no extra powers.
	if err := g.ApplyUser(ctx, agentproto.DBUserApplyParams{Slug: "shop", Name: "shop_new", DBs: []string{"shop_app"}}); err == nil {
		t.Fatal("new user without a password")
	}
	fake.calls = nil
	if err := g.ApplyUser(ctx, agentproto.DBUserApplyParams{Slug: "shop", Name: "shop_new", Password: "Long-Enough-Pass-1", DBs: []string{"shop_app"}}); err != nil {
		t.Fatal(err)
	}
	if sql := fake.sqlIn("postgres"); !strings.Contains(sql, `CREATE ROLE "shop_new" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD 'Long-Enough-Pass-1';`) {
		t.Errorf("new user:\n%s", sql)
	}
	// Only the site's own databases.
	if err := g.ApplyUser(ctx, agentproto.DBUserApplyParams{Slug: "shop", Name: "shop_web", DBs: []string{"shop_missing"}}); err == nil {
		t.Fatal("granted a database that does not exist")
	}

	// Dropping a database ends its sessions and removes its owner role.
	fake.calls = nil
	if err := g.Drop(ctx, "shop", "shop_old"); err != nil {
		t.Fatal(err)
	}
	if sql := fake.sqlIn("postgres"); !strings.Contains(sql, "pg_terminate_backend") || !strings.Contains(sql, `DROP DATABASE IF EXISTS "shop_old";`) || !strings.Contains(sql, `DROP ROLE IF EXISTS "shop_old@owner";`) {
		t.Errorf("drop:\n%s", sql)
	}
}

func TestPGList(t *testing.T) {
	g, fake, _ := newTestPG(t)
	fake.dbs = []string{"shop_app", "other_db"} // the query filters by site; a stray row is ignored
	fake.users["shop_web"] = []string{"shop_app"}
	res, err := g.List(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Installed || !res.Running || res.Version != "16.4" || len(res.DBs) != 1 || res.DBs[0].Name != "shop_app" || res.DBs[0].Bytes != 8192 ||
		len(res.Users) != 1 || res.Users[0].Name != "shop_web" || strings.Join(res.Users[0].DBs, ",") != "shop_app" {
		t.Fatalf("list: %+v", res)
	}
}

// Imports run as the site's user, through a temporary role that is a
// member of the database's owner role only, with a password file only the
// site can read; the role and the file are gone afterwards.
func TestPGImport(t *testing.T) {
	g, fake, w := newTestPG(t)
	fake.dbs = []string{"shop_app"}
	if _, err := g.Import(context.Background(), "shop", "shop_app", strings.NewReader("CREATE TABLE t (id int);")); err != nil {
		t.Fatal(err)
	}
	var imp *pgCall
	for i, c := range fake.calls {
		if c.name == "psql" && strings.Contains(strings.Join(c.env, " "), "PGPASSFILE=") {
			imp = &fake.calls[i]
		}
	}
	if imp == nil {
		t.Fatalf("no import run: %+v", fake.calls)
	}
	if imp.uid != os.Getuid() {
		t.Errorf("the import ran as uid %d, not the site's user", imp.uid)
	}
	for i, c := range fake.calls {
		if &fake.calls[i] != imp && c.uid != 114 {
			t.Errorf("an administrative statement ran as uid %d, not the postgres user", c.uid)
		}
	}
	if imp.sql != "CREATE TABLE t (id int);" {
		t.Errorf("the dump did not reach psql: %q", imp.sql)
	}
	sql := fake.sqlIn("postgres")
	if !strings.Contains(sql, `CREATE ROLE "skpimp_`) || !strings.Contains(sql, `GRANT "shop_app@owner" TO "skpimp_`) || !strings.Contains(sql, `DROP ROLE IF EXISTS "skpimp_`) {
		t.Errorf("temporary role:\n%s", sql)
	}
	if strings.Contains(sql, "SUPERUSER") && !strings.Contains(sql, "NOSUPERUSER") {
		t.Error("the import role is a superuser")
	}
	left, _ := filepath.Glob(w.path(stack.HomeDir("shop") + "/tmp/.skpanel-import-*"))
	if len(left) != 0 {
		t.Errorf("password file left behind: %v", left)
	}
}

func TestPGEngineValidation(t *testing.T) {
	if (dbSiteParams{Slug: "shop", Engine: "oracle"}).Validate() == nil {
		t.Error("unknown engine accepted")
	}
	if (dbNameParams{Slug: "shop", Name: "shop_app", Engine: agentproto.EnginePostgres}).Validate() != nil {
		t.Error("postgres refused")
	}
	if (dbNameParams{Slug: "shop", Name: "other_app", Engine: agentproto.EnginePostgres}).Validate() == nil {
		t.Error("another site's database accepted")
	}
	if dumpFile("pg:shop_app") != "shop_app.pgsql" || dumpFile("shop_wp") != "shop_wp.sql" {
		t.Error("dump file names")
	}
}

// Installing sets PostgreSQL to this server only, starts it (and at boot),
// and closes the shared databases to site users.
func TestPGConfigure(t *testing.T) {
	g, fake, w := newTestPG(t)
	sys := w.Run
	var cmds []string
	w.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		cmds = append(cmds, name+" "+strings.Join(args, " "))
		return sys(ctx, name, args...)
	}
	changed, err := g.configure(context.Background())
	if err != nil || !changed {
		t.Fatalf("configure: %v %v", changed, err)
	}
	conf, _ := os.ReadFile(w.path(testOS.Postgres.ConfDir() + "/" + pgConfName))
	if !strings.Contains(string(conf), "listen_addresses = 'localhost'") {
		t.Fatalf("conf:\n%s", conf)
	}
	joined := strings.Join(cmds, "\n")
	if !strings.Contains(joined, "systemctl restart postgresql@16-main.service") || !strings.Contains(joined, "systemctl enable postgresql.service") {
		t.Fatalf("not started or not enabled at boot:\n%s", joined)
	}
	if !strings.Contains(fake.sqlIn("postgres"), "REVOKE CONNECT, TEMPORARY ON DATABASE postgres FROM PUBLIC;") || !strings.Contains(fake.sqlIn("template1"), "REVOKE CREATE ON SCHEMA public FROM PUBLIC;") {
		t.Fatalf("shared databases still open:\n%s\n%s", fake.sqlIn("postgres"), fake.sqlIn("template1"))
	}
	// Unchanged: no restart, but a stopped server is started.
	cmds = nil
	if changed, err := g.configure(context.Background()); err != nil || changed {
		t.Fatalf("second configure: %v %v", changed, err)
	}
	if joined := strings.Join(cmds, "\n"); strings.Contains(joined, "restart") || !strings.Contains(joined, "systemctl start postgresql@16-main.service") {
		t.Fatalf("second run:\n%s", joined)
	}
}
