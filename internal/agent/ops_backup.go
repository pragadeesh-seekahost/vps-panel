package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Backups use restic: deduplicated, compressed and encrypted snapshots in a
// local folder, an S3-compatible bucket or over SFTP. The binary is pinned
// and verified against the checksums restic publishes with each release.
//
// A site snapshot holds the site's home folder and a dump of each of its
// databases. Restores only accept snapshots tagged for the same site, land
// in a root-only folder inside the site's home first, and are moved into
// place by the site's own file worker, so restored data can never be
// written through a link the site planted.

const (
	ResticVersion = "0.18.1"
	resticDir     = "/usr/local/lib/skpanel"
	resticMaxSize = 64 << 20
	resticCache   = "/var/cache/skpanel/restic"
	backupKey     = "/etc/skpanel/backup_ssh_key"
	backupHosts   = "/etc/skpanel/backup_known_hosts"
	backupStaging = "backup-staging"
	restorePrefix = ".skpanel-restore-"
	stateCopy     = "backup-state.db" // written by the panel (VACUUM INTO) before a system backup
	initTimeout   = 2 * time.Minute
)

// ResticSHA256 are the published SHA-256 sums of the release's .bz2 files
// (SHA256SUMS, signed by the restic release key CF8F18F2844575973F79D4E191A6868BD3F7A907).
var ResticSHA256 = map[string]string{
	"amd64": "680838f19d67151adba227e1570cdd8af12c19cf1735783ed1ba928bc41f363d",
	"arm64": "87f53fddde38764095e9c058a3b31834052c37e5826d2acf34e18923c006bd45",
}

func resticPath() string { return resticDir + "/restic-" + ResticVersion }

func resticURL(arch string) string {
	return fmt.Sprintf("https://github.com/restic/restic/releases/download/v%s/restic_%s_linux_%s.bz2", ResticVersion, ResticVersion, arch)
}

// systemPaths are backed up in the "system" snapshot when they exist: the
// panel's own settings and what it wrote into the system's configuration.
func (b *BackupOps) systemPaths() []string {
	paths := []string{
		"/etc/skpanel", stack.AppConfDir, sshKeyDir, b.Stack.sshdDropIn(),
		stack.SitesDir, stack.PanelConf, stack.CertDir, f2bJailFile,
	}
	if b.Stack.OS.Firewall == "ufw" {
		paths = append(paths, ufwRuleFiles...)
	}
	return paths
}

var (
	backupTagRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9:_.-]{0,62}$`)
	snapshotIDRe = regexp.MustCompile(`^[0-9a-f]{8,64}$`)
	bucketRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	userRe       = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._-]{0,63}$`)
	regionRe     = regexp.MustCompile(`^[a-z0-9-]{0,40}$`)
	accessKeyRe  = regexp.MustCompile(`^[A-Za-z0-9/+=._-]{3,256}$`)
)

// BackupOps runs restic for the panel.
type BackupOps struct {
	Stack    *WebStack
	Files    *FileOps
	DB       *DBOps
	StateDir string // /var/lib/skpanel
	// Restic overrides the restic binary (tests).
	Restic string

	mu sync.Mutex // restic install
}

// Init creates the repository, or opens it if it exists with this password.
func (b *BackupOps) Init(ctx context.Context, r agentproto.BackupRepo) (agentproto.BackupInitResult, error) {
	if r.Kind == "local" {
		if err := os.MkdirAll(b.Stack.path(r.Path), 0o700); err != nil {
			return agentproto.BackupInitResult{}, &agentproto.Error{Code: agentproto.CodeInternal, Message: "creating the folder: " + err.Error()}
		}
	}
	if r.Kind == "sftp" {
		if _, err := b.SSHKey(ctx); err != nil {
			return agentproto.BackupInitResult{}, err
		}
	}
	// Creating comes first: on a new destination it is all that is needed,
	// and asking a storage service about a repository that is not there
	// can be retried by restic for minutes when the service answers oddly.
	ctx, cancel := context.WithTimeout(ctx, initTimeout)
	defer cancel()
	run, err := b.restic(ctx, r, nil, "init")
	if err == nil {
		return agentproto.BackupInitResult{Created: true}, nil
	}
	if ctx.Err() != nil {
		return agentproto.BackupInitResult{}, &agentproto.Error{Code: agentproto.CodeTimeout, Message: "the destination did not answer within " + initTimeout.String() + "; check the address, port and credentials"}
	}
	if !strings.Contains(string(run.stderr), "already exists") && !strings.Contains(string(run.stderr), "already initialized") {
		return agentproto.BackupInitResult{}, resticError("creating the repository", run, err)
	}
	// An existing repository: opening it proves the password.
	if run, err := b.restic(ctx, r, nil, "cat", "config"); err != nil {
		if ctx.Err() != nil {
			return agentproto.BackupInitResult{}, &agentproto.Error{Code: agentproto.CodeTimeout, Message: "the destination did not answer within " + initTimeout.String()}
		}
		return agentproto.BackupInitResult{}, resticError("opening the existing repository", run, err)
	}
	return agentproto.BackupInitResult{Created: false}, nil
}

func (b *BackupOps) stagingDir(name string) string {
	return filepath.Join(b.Stack.path(b.StateDir), backupStaging, name)
}

// In backups, PostgreSQL databases are named "pg:<db>" and dumped to
// <db>.pgsql; MariaDB's are plain names, dumped to <db>.sql.
const (
	pgPrefix  = "pg:"
	pgDumpExt = ".pgsql"
)

// dumpFile is the file a database's dump is kept in, in a snapshot.
func dumpFile(db string) string {
	if name, ok := strings.CutPrefix(db, pgPrefix); ok {
		return name + pgDumpExt
	}
	return db + ".sql"
}

// dumpDatabases writes a plain SQL dump of each database into dir.
func (b *BackupOps) dumpDatabases(ctx context.Context, slug string, dbs []string, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, db := range dbs {
		if name, ok := strings.CutPrefix(db, pgPrefix); ok {
			if err := b.DB.pg().exists(ctx, slug, name); err != nil {
				return err
			}
			f, err := os.OpenFile(filepath.Join(dir, name+pgDumpExt), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			err = b.DB.pg().dump(ctx, name, f)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
			continue
		}
		if err := b.DB.exists(ctx, slug, db); err != nil {
			return err
		}
		f, err := os.OpenFile(filepath.Join(dir, db+".sql"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		stderr, err := b.DB.run(ctx, Proc{
			Name: "mariadb-dump",
			Args: []string{"--protocol=socket", "--user=root", "--single-transaction", "--quick", "--routines", "--triggers", "--events",
				"--hex-blob", "--default-character-set=utf8mb4", "--", db},
			Stdout: f, UID: -1,
		})
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return mariadbError(stderr, err)
		}
	}
	return nil
}

// requireDumpSpace checks the staging folder has room for the databases'
// dumps (about the size of their data).
func (b *BackupOps) requireDumpSpace(ctx context.Context, slug string, dbs []string) error {
	var need uint64
	if list, err := b.DB.List(ctx, slug); err == nil {
		for _, d := range list.DBs {
			if slices.Contains(dbs, d.Name) {
				need += uint64(d.Bytes)
			}
		}
	}
	if list, err := b.DB.pg().List(ctx, slug); err == nil {
		for _, d := range list.DBs {
			if slices.Contains(dbs, pgPrefix+d.Name) {
				need += uint64(d.Bytes)
			}
		}
	}
	return b.Stack.requireFree(b.StateDir, need, "back up the databases")
}

// Run takes one snapshot.
func (b *BackupOps) Run(ctx context.Context, p agentproto.BackupRunParams) (agentproto.BackupRunResult, error) {
	var res agentproto.BackupRunResult
	args := []string{"backup", "--json", "--host", "skpanel", "--tag", "skpanel", "--one-file-system"}
	for _, t := range p.Tags {
		args = append(args, "--tag", t)
	}
	var paths []string
	if p.System {
		args = append(args, "--tag", "system")
		for _, sp := range append(b.systemPaths(), filepath.Join(b.StateDir, stateCopy)) {
			if _, err := os.Lstat(b.Stack.path(sp)); err == nil {
				paths = append(paths, b.Stack.path(sp))
			}
		}
	} else {
		if _, _, err := b.Stack.siteUser(p.Slug); err != nil {
			return res, err
		}
		home := b.Stack.path(stack.HomeDir(p.Slug))
		args = append(args, "--tag", "site:"+p.Slug,
			"--exclude", home+"/tmp", "--exclude", home+"/sessions", "--exclude", home+"/"+restorePrefix+"*")
		paths = append(paths, home)
		staging := b.stagingDir(p.Slug)
		_ = os.RemoveAll(staging)
		defer os.RemoveAll(staging)
		if len(p.DBs) > 0 {
			if err := b.requireDumpSpace(ctx, p.Slug, p.DBs); err != nil {
				return res, err
			}
			if err := b.dumpDatabases(ctx, p.Slug, p.DBs, filepath.Join(staging, "databases")); err != nil {
				return res, err
			}
			paths = append(paths, staging)
		}
	}
	if len(paths) == 0 {
		return res, &agentproto.Error{Code: agentproto.CodeInternal, Message: "nothing to back up"}
	}
	var out bytes.Buffer
	run, err := b.restic(ctx, p.Repo, &out, append(args, paths...)...)
	sum, warns := ParseBackupJSON(out.Bytes())
	// Exit code 3: some files could not be read, but the snapshot was made.
	if err != nil && !(run.code == 3 && sum.SnapshotID != "") {
		run.stdout = out.Bytes()
		return res, resticError("the backup", run, err)
	}
	res = agentproto.BackupRunResult{SnapshotID: sum.SnapshotID, Files: sum.TotalFiles, Bytes: sum.TotalBytes, Added: sum.DataAdded}
	if len(warns) > 0 {
		res.Warnings = "Some files could not be read: " + strings.Join(warns, "; ")
	}
	return res, nil
}

// Forget applies retention to one site's (or the system's) snapshots.
func (b *BackupOps) Forget(ctx context.Context, p agentproto.BackupForgetParams) (agentproto.BackupForgetResult, error) {
	args := []string{"forget", "--json", "--tag", p.Tag, "--group-by", "tags"}
	for _, k := range []struct {
		flag string
		n    int
	}{{"--keep-last", p.KeepLast}, {"--keep-daily", p.KeepDaily}, {"--keep-weekly", p.KeepWeekly}, {"--keep-monthly", p.KeepMonthly}} {
		if k.n > 0 {
			args = append(args, k.flag, strconv.Itoa(k.n))
		}
	}
	if p.Prune {
		args = append(args, "--prune")
	}
	var out bytes.Buffer
	run, err := b.restic(ctx, p.Repo, &out, args...)
	if err != nil {
		return agentproto.BackupForgetResult{}, resticError("applying retention", run, err)
	}
	var groups []struct {
		Remove []json.RawMessage `json:"remove"`
	}
	// With --prune, prune's text follows the JSON on stdout.
	line, _, _ := bytes.Cut(out.Bytes(), []byte("\n"))
	_ = json.Unmarshal(line, &groups)
	n := 0
	for _, g := range groups {
		n += len(g.Remove)
	}
	return agentproto.BackupForgetResult{Removed: n}, nil
}

// Check verifies the repository's structure and reads back part of the data.
func (b *BackupOps) Check(ctx context.Context, p agentproto.BackupCheckParams) (agentproto.CommandOutput, error) {
	args := []string{"check"}
	if p.ReadSubset > 0 {
		args = append(args, "--read-data-subset="+strconv.Itoa(p.ReadSubset)+"%")
	}
	var out bytes.Buffer
	run, err := b.restic(ctx, p.Repo, &out, args...)
	if err != nil {
		return agentproto.CommandOutput{Output: tail(out.Bytes(), 4000, nil)}, resticError("the repository check", run, err)
	}
	return agentproto.CommandOutput{Output: tail(out.Bytes(), 4000, nil)}, nil
}

// Snapshots lists snapshots, newest first.
func (b *BackupOps) Snapshots(ctx context.Context, p agentproto.BackupSnapshotsParams) (agentproto.BackupSnapshotsResult, error) {
	var filter []string
	if p.Tag != "" {
		filter = []string{"--tag", p.Tag}
	}
	list, err := b.snapshots(ctx, p.Repo, filter...)
	return agentproto.BackupSnapshotsResult{Snapshots: list}, err
}

// Ls lists one folder of the site's public folder in a snapshot, plus the
// database dumps it holds.
func (b *BackupOps) Ls(ctx context.Context, p agentproto.BackupLsParams) (agentproto.BackupLsResult, error) {
	res := agentproto.BackupLsResult{Entries: []agentproto.BackupEntry{}, Databases: []string{}}
	snap, err := b.siteSnapshot(ctx, p.Repo, p.Snapshot, p.Slug)
	if err != nil {
		return res, err
	}
	rel, _ := relInPublic(p.Path)
	dir := path.Join(stack.HomeDir(p.Slug), "public", rel)
	dbDir := path.Join(b.StateDir, backupStaging, p.Slug, "databases")
	var out bytes.Buffer
	run, err := b.restic(ctx, p.Repo, &out, "ls", "--json", snap.ID, b.Stack.path(dir), b.Stack.path(dbDir))
	if err != nil {
		return res, resticError("listing the snapshot", run, err)
	}
	sc := bufio.NewScanner(&out)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var n resticNode
		if json.Unmarshal(sc.Bytes(), &n) != nil || n.StructType != "node" {
			continue
		}
		parent := strings.TrimPrefix(path.Dir(n.Path), b.Stack.Root)
		switch parent {
		case dir:
			res.Entries = append(res.Entries, agentproto.BackupEntry{Name: n.Name, Type: n.Type, Size: n.Size, MTime: n.MTime.UTC()})
		case dbDir:
			if db, ok := strings.CutSuffix(n.Name, ".sql"); ok && n.Type == "file" {
				res.Databases = append(res.Databases, db)
			}
			if db, ok := strings.CutSuffix(n.Name, pgDumpExt); ok && n.Type == "file" {
				res.Databases = append(res.Databases, pgPrefix+db)
			}
		}
	}
	slices.SortFunc(res.Entries, func(a, b agentproto.BackupEntry) int {
		if (a.Type == "dir") != (b.Type == "dir") {
			if a.Type == "dir" {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return res, nil
}

// SSHKey returns the public key SFTP destinations must accept, creating it
// on first use.
func (b *BackupOps) SSHKey(ctx context.Context) (agentproto.BackupSSHKeyResult, error) {
	priv := b.Stack.path(backupKey)
	if _, err := os.Stat(priv); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(priv), 0o750); err != nil {
			return agentproto.BackupSSHKeyResult{}, err
		}
		host, _ := os.Hostname()
		if out, err := b.Stack.run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "skpanel-backup@"+host, "-f", priv); err != nil {
			return agentproto.BackupSSHKeyResult{}, cmdError("creating the backup SSH key", out, err)
		}
	}
	pub, err := os.ReadFile(priv + ".pub")
	if err != nil {
		return agentproto.BackupSSHKeyResult{}, err
	}
	return agentproto.BackupSSHKeyResult{PublicKey: strings.TrimSpace(string(pub))}, nil
}

func registerBackupOps(s *Server, b *BackupOps) {
	// Database dumps of backups a crash or restart cut off (copies of
	// customer data) are removed; no backup runs before the agent starts.
	if b.Stack != nil && b.StateDir != "" {
		_ = os.RemoveAll(filepath.Join(b.Stack.path(b.StateDir), backupStaging))
	}
	long := 6 * time.Hour
	s.Register(Op{Name: agentproto.OpBackupInit, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, p backupRepoParams) (agentproto.BackupInitResult, error) {
		return b.Init(ctx, p.Repo)
	})})
	s.Register(Op{Name: agentproto.OpBackupRun, Timeout: long, Handle: Typed(func(ctx context.Context, p backupRunParams) (agentproto.BackupRunResult, error) {
		return b.Run(ctx, agentproto.BackupRunParams(p))
	})})
	s.Register(Op{Name: agentproto.OpBackupForget, Timeout: long, Handle: Typed(func(ctx context.Context, p backupForgetParams) (agentproto.BackupForgetResult, error) {
		return b.Forget(ctx, agentproto.BackupForgetParams(p))
	})})
	s.Register(Op{Name: agentproto.OpBackupCheck, Timeout: long, Handle: Typed(func(ctx context.Context, p backupCheckParams) (agentproto.CommandOutput, error) {
		return b.Check(ctx, agentproto.BackupCheckParams(p))
	})})
	s.Register(Op{Name: agentproto.OpBackupSnapshots, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, p backupSnapshotsParams) (agentproto.BackupSnapshotsResult, error) {
		return b.Snapshots(ctx, agentproto.BackupSnapshotsParams(p))
	})})
	s.Register(Op{Name: agentproto.OpBackupLs, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, p backupLsParams) (agentproto.BackupLsResult, error) {
		return b.Ls(ctx, agentproto.BackupLsParams(p))
	})})
	s.Register(Op{Name: agentproto.OpBackupRestore, Timeout: long, Handle: Typed(func(ctx context.Context, p backupRestoreParams) (agentproto.BackupRestoreResult, error) {
		return b.Restore(ctx, agentproto.BackupRestoreParams(p))
	})})
	s.Register(Op{Name: agentproto.OpBackupSSHKey, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.BackupSSHKeyResult, error) {
		return b.SSHKey(ctx)
	})})
}
