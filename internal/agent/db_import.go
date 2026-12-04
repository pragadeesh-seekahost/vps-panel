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
	"path/filepath"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// sqlInput reads an uploaded dump, plain or gzip, counting what is read.
func sqlInput(r io.Reader) (*countingReader, func(), error) {
	br := bufio.NewReaderSize(r, 64<<10)
	magic, err := br.Peek(2)
	if err != nil || magic[0] != 0x1f || magic[1] != 0x8b {
		return &countingReader{r: br}, func() {}, nil
	}
	zr, err := gzip.NewReader(br)
	if err != nil {
		return nil, nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the file looks compressed but is not valid gzip"}
	}
	return &countingReader{r: zr}, func() { _ = zr.Close() }, nil
}

// writeSiteSecret writes a file only the site's user can read, in the
// site's private tmp folder, and returns its path.
func (w *WebStack) writeSiteSecret(slug, pattern, content string, uid, gid int, mode os.FileMode) (string, error) {
	f, err := os.CreateTemp(w.path(filepath.Join(stack.HomeDir(slug), "tmp")), pattern)
	if err != nil {
		return "", err
	}
	err = errors.Join(f.Chown(uid, gid), f.Chmod(mode))
	if err == nil {
		_, err = f.WriteString(content)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// importError says that a dump is not one transaction: what ran before the
// error stays, and the owner must know before they retry.
func importError(ctx context.Context, err error, advice string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		ae.Message += ". The import stopped there; what came before it is in the database. " + advice
	}
	return err
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (d *DBOps) hasSandbox(ctx context.Context) bool {
	d.sandboxOnce.Do(func() {
		var out bytes.Buffer
		_, _ = d.run(ctx, Proc{Name: "mariadb", Args: []string{"--help"}, Stdout: &out, UID: -1})
		d.sandbox = strings.Contains(out.String(), "--sandbox")
	})
	return d.sandbox
}

// Import loads SQL (plain or gzip) into one database. The SQL comes from the
// customer, so it never runs with root's privileges: a temporary MariaDB user
// that can touch only this database runs it, through a client process that
// runs as the site's system user with local files and shell commands off.
func (d *DBOps) Import(ctx context.Context, slug, name string, r io.Reader) (agentproto.DBImportResult, error) {
	d.imports.RLock()
	defer d.imports.RUnlock()
	if err := d.exists(ctx, slug, name); err != nil {
		return agentproto.DBImportResult{}, err
	}
	uid, gid, err := d.Stack.lookupUser(stack.SystemUser(slug))
	if err != nil {
		return agentproto.DBImportResult{}, err
	}
	in, closeIn, err := sqlInput(r)
	if err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer closeIn()
	tmpUser, tmpPass := importUserPrefix+randomHex(6), randomHex(16)
	if _, err := d.sql(ctx, fmt.Sprintf("CREATE USER '%s'@'localhost' IDENTIFIED BY '%s';\nGRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'localhost';\n",
		tmpUser, tmpPass, grantName(name), tmpUser)); err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer func() {
		_, _ = d.sql(context.WithoutCancel(ctx), fmt.Sprintf("DROP USER IF EXISTS '%s'@'localhost';", tmpUser))
	}()
	conf, err := d.Stack.writeSiteSecret(slug, ".skpanel-import-*.cnf", fmt.Sprintf("[client]\nuser=%s\npassword=%s\n", tmpUser, tmpPass), uid, gid, 0o400)
	if err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer os.Remove(conf)
	args := []string{"--defaults-extra-file=" + conf, "--protocol=socket", "--local-infile=0", "--default-character-set=utf8mb4"}
	if d.hasSandbox(ctx) {
		args = append(args, "--sandbox")
	}
	home := stack.HomeDir(slug)
	stderr, err := d.run(ctx, Proc{
		Name: "mariadb", Args: append(args, "--", name), Stdin: in, Stdout: io.Discard,
		UID: uid, GID: gid, Dir: home,
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + home, "LANG=C.UTF-8", "MYSQL_HISTFILE=/dev/null"},
	})
	res := agentproto.DBImportResult{Bytes: in.n}
	if err != nil {
		return res, importError(ctx, mariadbError(stderr, err), "To start over, import into an empty database or restore a backup")
	}
	return res, nil
}

// Replace empties a database (making it if missing) and loads a dump into
// it. The users' grants stay: MariaDB keeps database-level privileges when
// a database is dropped.
func (d *DBOps) Replace(ctx context.Context, slug, db string, r io.Reader) error {
	if _, err := d.sql(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`;\nCREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", db, db)); err != nil {
		return err
	}
	_, err := d.Import(ctx, slug, db, r)
	return err
}

// importUserPrefix names the temporary MariaDB users imports run as.
const importUserPrefix = "skpimp_"

// sweepImports removes what imports cut off by an agent crash or restart
// left behind: temporary MariaDB users with rights on a site's database,
// and their credential files. It runs when the agent starts, before any
// import can.
func (d *DBOps) sweepImports(ctx context.Context) {
	if d.Stack == nil || d.Stack.OS == nil || !d.installed() {
		return
	}
	d.imports.Lock()
	defer d.imports.Unlock()
	files, _ := filepath.Glob(d.Stack.path(filepath.Join(stack.HomeDir("*"), "tmp", ".skpanel-import-*.cnf")))
	for _, f := range files {
		_ = os.Remove(f)
	}
	var rows [][]string
	var err error
	// MariaDB may still be starting after a reboot.
	for range 12 {
		if rows, err = d.sql(ctx, fmt.Sprintf("SELECT User FROM mysql.user WHERE User LIKE '%s%%';", strings.ReplaceAll(importUserPrefix, "_", `\_`))); err == nil {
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
		if len(r) > 0 && strings.HasPrefix(r[0], importUserPrefix) {
			fmt.Fprintf(&b, "DROP USER IF EXISTS '%s'@'localhost';\n", r[0])
		}
	}
	if b.Len() > 0 {
		_, _ = d.sql(ctx, b.String())
	}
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
	in, closeIn, err := sqlInput(r)
	if err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer closeIn()
	tmpUser, tmpPass := pgImportPrefix+randomHex(6), randomHex(16)
	if _, err := g.sql(ctx, "postgres", fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s';\n", pgIdent(tmpUser), tmpPass)+grantSQL(tmpUser, name)); err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer g.removeImportRole(ctx, name, tmpUser, &retErr)
	// psql refuses a password file others could read.
	pass, err := g.Stack.writeSiteSecret(slug, ".skpanel-import-*.pgpass", fmt.Sprintf("127.0.0.1:5432:%s:%s:%s\n", name, tmpUser, tmpPass), uid, gid, 0o600)
	if err != nil {
		return agentproto.DBImportResult{}, err
	}
	defer os.Remove(pass)
	home := stack.HomeDir(slug)
	stderr, err := g.run(ctx, Proc{
		Name: "psql", Args: []string{"-X", "-q", "-v", "ON_ERROR_STOP=1", "-h", "127.0.0.1", "-p", "5432", "-U", tmpUser, "-d", name, "-f", "-"},
		Stdin: in, Stdout: io.Discard, UID: uid, GID: gid, Dir: home,
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + home, "LANG=C.UTF-8", "PGPASSFILE=" + pass, "PSQL_HISTORY=/dev/null"},
	})
	res.Bytes = in.n
	if err != nil {
		return res, importError(ctx, pgError(stderr, err), "Dumps made with pg_dump --no-owner --no-privileges load best. To start over, import into an empty database or restore a backup")
	}
	return res, nil
}

// removeImportRole removes an import's role. It must not outlive the
// import: a failure to remove it is reported, never hidden (the next agent
// start sweeps it as well).
func (g *PGOps) removeImportRole(ctx context.Context, db, role string, retErr *error) {
	derr := g.dropTempRole(context.WithoutCancel(ctx), db, role)
	if derr == nil {
		return
	}
	msg := "its temporary login (" + role + ") could not be removed: " + derr.Error()
	var ae *agentproto.Error
	switch {
	case *retErr == nil:
		*retErr = &agentproto.Error{Code: agentproto.CodeInternal, Message: "The import finished, but " + msg}
	case errors.As(*retErr, &ae):
		ae.Message += "; also, " + msg
	}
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
