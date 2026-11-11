package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestDBValidation(t *testing.T) {
	good := []string{"shop_wp", "shop_a", "shop_wp_2", "shop_" + strings.Repeat("a", 32)}
	bad := []string{"shop", "shop_", "other_wp", "shopx_wp", "shop_WP", "shop_wp-1", "shop_`x`", "shop_" + strings.Repeat("a", 33), "shop_a'b"}
	for _, n := range good {
		if err := validDBName("shop", n); err != nil {
			t.Errorf("%s rejected: %v", n, err)
		}
	}
	for _, n := range bad {
		if validDBName("shop", n) == nil {
			t.Errorf("%s accepted", n)
		}
	}
	for _, pw := range []string{"short", "has'quote-long-enough", `back\slash-long-enough`, "space in password x", strings.Repeat("a", 73)} {
		if validDBPassword(pw) == nil {
			t.Errorf("password %q accepted", pw)
		}
	}
	if err := validDBPassword("Good-Pass_word.123"); err != nil {
		t.Error(err)
	}
	if grantName("shop_wp_2") != `shop\_wp\_2` {
		t.Error("grant name not escaped")
	}
	if (dbUserApplyParams{Slug: "shop", Name: "shop_u", DBs: []string{"other_db"}}).Validate() == nil {
		t.Error("user granted another site's database")
	}
}

// TestDBReal runs against a local MariaDB as root:
//
//	SKPANEL_TEST_MARIADB=1 SKPANEL_TEST_SITE=<slug with a real s_<slug> user and home> go test -run TestDBReal ./internal/agent/
func TestDBReal(t *testing.T) {
	slug := os.Getenv("SKPANEL_TEST_SITE")
	if os.Getenv("SKPANEL_TEST_MARIADB") == "" || slug == "" || os.Geteuid() != 0 {
		t.Skip("needs root, a running MariaDB and SKPANEL_TEST_SITE")
	}
	w := &WebStack{OS: testOS}
	d := &DBOps{Stack: w}
	w.DB = d
	ctx := context.Background()
	_ = d.dropSite(ctx, slug)
	t.Cleanup(func() { _ = d.dropSite(ctx, slug) })

	db, db2, usr := slug+"_wp", slug+"_wp2", slug+"_wpuser"
	if err := d.Create(ctx, slug, db); err != nil {
		t.Fatal(err)
	}
	if err := d.Create(ctx, slug, db); err == nil {
		t.Fatal("duplicate database created")
	}
	if err := d.Create(ctx, slug, db2); err != nil {
		t.Fatal(err)
	}
	if err := d.ApplyUser(ctx, agentproto.DBUserApplyParams{Slug: slug, Name: usr, DBs: []string{db}}); err == nil {
		t.Fatal("user created without a password")
	}
	if err := d.ApplyUser(ctx, agentproto.DBUserApplyParams{Slug: slug, Name: usr, Password: "Test-Password-123", DBs: []string{db}}); err != nil {
		t.Fatal(err)
	}
	list, err := d.List(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	if !list.Running || len(list.DBs) != 2 || len(list.Users) != 1 || strings.Join(list.Users[0].DBs, ",") != db {
		t.Fatalf("list %+v", list)
	}

	// The user can reach its database and not the other one.
	q := func(dbname, sql string) error {
		_, err := runProc(ctx, Proc{Name: "mariadb", Args: []string{"--protocol=socket", "-u" + usr, "-pTest-Password-123", "-e", sql, dbname}, UID: -1})
		return err
	}
	if err := q(db, "CREATE TABLE t (id INT)"); err != nil {
		t.Fatalf("user cannot use its database: %v", err)
	}
	if err := q(db2, "SELECT 1"); err == nil {
		t.Fatal("user reached a database it was not granted")
	}

	// Import plain and gzip SQL; it runs as the site user, not root.
	sql := "CREATE TABLE posts (id INT PRIMARY KEY, title VARCHAR(100));\nINSERT INTO posts VALUES (1, 'hello'), (2, 'world');\n"
	if _, err := d.Import(ctx, slug, db2, strings.NewReader(sql)); err != nil {
		t.Fatal(err)
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	io.WriteString(zw, "INSERT INTO posts VALUES (3, 'gz');\n")
	zw.Close()
	if res, err := d.Import(ctx, slug, db2, &gz); err != nil || res.Bytes == 0 {
		t.Fatalf("gzip import: %+v %v", res, err)
	}
	// Imports cannot reach other databases or grant themselves rights.
	for _, evil := range []string{"CREATE DATABASE evil;", "USE mysql; SELECT * FROM user;", "GRANT ALL ON *.* TO '" + usr + "'@'localhost';", "system id > /tmp/skpanel-pwned\n"} {
		if _, err := d.Import(ctx, slug, db2, strings.NewReader(evil)); err == nil {
			t.Errorf("import ran %q", evil)
		}
	}
	if _, err := os.Stat("/tmp/skpanel-pwned"); err == nil {
		t.Error("an import ran a shell command")
	}

	// Export and re-import into the first database.
	var dump bytes.Buffer
	if err := d.Export(ctx, slug, db2, &dump); err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(dump.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if !strings.Contains(string(plain), "'world'") || strings.Contains(string(plain), "USE `") {
		t.Fatalf("dump content:\n%s", plain)
	}
	if _, err := d.Import(ctx, slug, db, bytes.NewReader(dump.Bytes())); err != nil {
		t.Fatalf("re-import: %v", err)
	}
	list, _ = d.List(ctx, slug)
	for _, x := range list.DBs {
		if x.Name == db && x.Tables != 2 {
			t.Errorf("%s has %d tables after import", db, x.Tables)
		}
	}

	// No temporary import users are left behind.
	rows, _ := d.sql(ctx, "SELECT COUNT(*) FROM mysql.user WHERE User LIKE 'skpimp\\_%';")
	if rows[0][0] != "0" {
		t.Errorf("%s temporary users left", rows[0][0])
	}

	if err := d.Drop(ctx, slug, db2); err != nil {
		t.Fatal(err)
	}
	if err := d.DropUser(ctx, usr); err != nil {
		t.Fatal(err)
	}
	list, _ = d.List(ctx, slug)
	if len(list.DBs) != 1 || len(list.Users) != 0 {
		t.Fatalf("after drops %+v", list)
	}
}
