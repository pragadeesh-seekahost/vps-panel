package agent

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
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

// ---------------------------------------------------------------- validation

// forbiddenLocal are folders a local repository may not live in.
var forbiddenLocal = []string{"/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var/lib", "/var/log", "/var/www", "/var/cache", "/opt/skpanel"}

func validRepo(r agentproto.BackupRepo) error {
	if len(r.Password) < 16 || len(r.Password) > 256 || strings.ContainsAny(r.Password, "\x00\n\r") {
		return errors.New("the repository password must have 16 to 256 characters")
	}
	switch r.Kind {
	case "local":
		p := filepath.Clean(r.Path)
		if !filepath.IsAbs(r.Path) || p != strings.TrimSuffix(r.Path, "/") || len(p) > 200 || strings.ContainsAny(p, "\x00\n\r:") {
			return errors.New("the folder must be an absolute path such as /var/backups/skpanel")
		}
		if p == "/" || p == "/var" || p == "/opt" || p == "/mnt" || p == "/srv" {
			return errors.New("choose a folder of its own, such as /var/backups/skpanel")
		}
		for _, f := range forbiddenLocal {
			if p == f || strings.HasPrefix(p, f+"/") {
				return fmt.Errorf("backups cannot be kept in %s; use /var/backups or a mounted disk", f)
			}
		}
	case "s3":
		host, port, err := net.SplitHostPort(r.Endpoint)
		if err != nil {
			host, port = r.Endpoint, ""
		}
		if host == "" || len(host) > 253 || strings.ContainsAny(host, "/ \x00@") || !regexp.MustCompile(`^[A-Za-z0-9.-]+$`).MatchString(host) {
			return errors.New("the endpoint must be a host name such as s3.amazonaws.com")
		}
		if port != "" {
			if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
				return errors.New("invalid endpoint port")
			}
		}
		if !bucketRe.MatchString(r.Bucket) {
			return errors.New("invalid bucket name")
		}
		if !regionRe.MatchString(r.Region) {
			return errors.New("invalid region")
		}
		if !accessKeyRe.MatchString(r.AccessKey) || len(r.SecretKey) < 8 || len(r.SecretKey) > 256 || strings.ContainsAny(r.SecretKey, "\x00\n\r") {
			return errors.New("the access key and secret key are required")
		}
		if err := validRemotePath(r.Path, false); err != nil {
			return err
		}
	case "sftp":
		if r.Host == "" || len(r.Host) > 253 || !regexp.MustCompile(`^[A-Za-z0-9.:-]+$`).MatchString(r.Host) || strings.HasPrefix(r.Host, "-") {
			return errors.New("invalid SFTP host")
		}
		if r.Port < 0 || r.Port > 65535 {
			return errors.New("invalid SFTP port")
		}
		if !userRe.MatchString(r.User) {
			return errors.New("invalid SFTP user name")
		}
		if err := validRemotePath(r.Path, true); err != nil {
			return err
		}
	default:
		return errors.New("the destination type must be local, s3 or sftp")
	}
	return nil
}

func validRemotePath(p string, required bool) error {
	if p == "" {
		if required {
			return errors.New("the folder on the server is required")
		}
		return nil
	}
	if len(p) > 200 || strings.ContainsAny(p, "\x00\n\r ") || strings.Contains(p, "..") || !regexp.MustCompile(`^[A-Za-z0-9/._~-]+$`).MatchString(p) {
		return errors.New("the folder may use letters, digits and / . _ ~ -")
	}
	return nil
}

// relInPublic checks a path inside a site's public folder.
func relInPublic(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	c := path.Clean("/" + p)[1:]
	if c != strings.Trim(p, "/") || strings.HasPrefix(c, "..") || len(c) > 1024 || strings.ContainsAny(c, "\x00\n\r") {
		return "", errors.New("invalid path")
	}
	return c, nil
}

type backupRepoParams agentproto.BackupRepoParams

func (p backupRepoParams) Validate() error { return validRepo(p.Repo) }

type backupRunParams agentproto.BackupRunParams

func (p backupRunParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.System == (p.Slug != "") {
		return errors.New("back up either a site or the system configuration")
	}
	if p.Slug != "" {
		if err := stack.ValidSlug(p.Slug); err != nil {
			return err
		}
	}
	if len(p.DBs) > 100 {
		return errors.New("too many databases")
	}
	for _, db := range p.DBs {
		if p.System {
			return errors.New("the system snapshot has no databases")
		}
		if err := validDBName(p.Slug, strings.TrimPrefix(db, pgPrefix)); err != nil {
			return err
		}
	}
	for _, t := range p.Tags {
		if !backupTagRe.MatchString(t) || t == "system" || strings.HasPrefix(t, "site:") {
			return fmt.Errorf("invalid tag %q", t)
		}
	}
	return nil
}

type backupForgetParams agentproto.BackupForgetParams

func (p backupForgetParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.Tag != "system" && !(strings.HasPrefix(p.Tag, "site:") && stack.ValidSlug(strings.TrimPrefix(p.Tag, "site:")) == nil) {
		return errors.New("retention applies to site:<slug> or system")
	}
	for _, n := range []int{p.KeepLast, p.KeepDaily, p.KeepWeekly, p.KeepMonthly} {
		if n < 0 || n > 1000 {
			return errors.New("keep counts must be between 0 and 1000")
		}
	}
	if p.KeepLast+p.KeepDaily+p.KeepWeekly+p.KeepMonthly == 0 {
		return errors.New("keep at least one snapshot")
	}
	return nil
}

type backupCheckParams agentproto.BackupCheckParams

func (p backupCheckParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.ReadSubset < 0 || p.ReadSubset > 100 {
		return errors.New("the read subset is a percentage")
	}
	return nil
}

type backupSnapshotsParams agentproto.BackupSnapshotsParams

func (p backupSnapshotsParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if p.Tag != "" && !backupTagRe.MatchString(p.Tag) {
		return errors.New("invalid tag")
	}
	return nil
}

type backupLsParams agentproto.BackupLsParams

func (p backupLsParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if !snapshotIDRe.MatchString(p.Snapshot) {
		return errors.New("invalid snapshot id")
	}
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	_, err := relInPublic(p.Path)
	return err
}

type backupRestoreParams agentproto.BackupRestoreParams

func (p backupRestoreParams) Validate() error {
	if err := validRepo(p.Repo); err != nil {
		return err
	}
	if !snapshotIDRe.MatchString(p.Snapshot) {
		return errors.New("invalid snapshot id")
	}
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if !p.Files && len(p.DBs) == 0 {
		return errors.New("choose files, databases or both")
	}
	if !p.Files && len(p.Paths) > 0 {
		return errors.New("paths need files")
	}
	if len(p.Paths) > 200 || len(p.DBs) > 100 {
		return errors.New("too many items")
	}
	for _, x := range p.Paths {
		if c, err := relInPublic(x); err != nil || c == "" {
			return errors.New("invalid path")
		}
	}
	for _, db := range p.DBs {
		if err := validDBName(p.Slug, strings.TrimPrefix(db, pgPrefix)); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- restic

// ensureRestic installs the pinned restic if it is missing.
func (b *BackupOps) ensureRestic(ctx context.Context) (string, error) {
	if b.Restic != "" {
		return b.Restic, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.Stack.path(resticPath())
	if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o022 == 0 {
		return p, nil
	}
	sum, ok := ResticSHA256[runtime.GOARCH]
	if !ok {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "backups are not available on " + runtime.GOARCH}
	}
	body, err := b.Stack.fetch(ctx, resticURL(runtime.GOARCH), resticMaxSize)
	if err != nil {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading restic failed: " + err.Error()}
	}
	got := sha256.Sum256(body)
	if hex.EncodeToString(got[:]) != sum {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded restic did not match its published checksum, so it was not used"}
	}
	bin, err := io.ReadAll(io.LimitReader(bzip2.NewReader(bytes.NewReader(body)), resticMaxSize*2))
	if err != nil {
		return "", fmt.Errorf("unpacking restic: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := atomicfile.Write(p, bin, 0o755); err != nil {
		return "", err
	}
	return p, nil
}

// repoArgs turns a destination into restic's repository argument, options
// and environment. Secrets travel only in the environment of the restic
// process (readable by root alone).
func (b *BackupOps) repoArgs(r agentproto.BackupRepo) (repo string, opts []string, env []string) {
	env = []string{"RESTIC_PASSWORD=" + r.Password}
	switch r.Kind {
	case "local":
		repo = b.Stack.path(r.Path)
	case "s3":
		repo = "s3:https://" + r.Endpoint + "/" + r.Bucket
		if p := strings.Trim(r.Path, "/"); p != "" {
			repo += "/" + p
		}
		env = append(env, "AWS_ACCESS_KEY_ID="+r.AccessKey, "AWS_SECRET_ACCESS_KEY="+r.SecretKey)
		if r.Region != "" {
			env = append(env, "AWS_DEFAULT_REGION="+r.Region)
		}
	case "sftp":
		port := r.Port
		if port == 0 {
			port = 22
		}
		host := r.Host
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		// sftp://user@host:port/relative or sftp://user@host:port//absolute
		repo = fmt.Sprintf("sftp://%s@%s:%d/%s", r.User, host, port, r.Path)
		opts = append(opts, "-o", "sftp.args=-i "+b.Stack.path(backupKey)+" -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="+b.Stack.path(backupHosts)+" -o ServerAliveInterval=30")
	}
	return repo, opts, env
}

type resticRun struct {
	stdout []byte
	stderr []byte
	code   int
}

// lockArgs chooses how a command deals with repository locks. A check
// or prune holds an exclusive lock for minutes: listing does not need a
// lock at all, and writing commands wait for it instead of failing.
func lockArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	switch args[0] {
	case "snapshots", "ls", "cat":
		return []string{"--no-lock"}
	case "backup", "restore", "forget", "prune", "check":
		return []string{"--retry-lock", "10m"}
	}
	return nil
}

// exclusive reports whether a restic command needs the repository to
// itself.
func exclusive(args []string) bool {
	return len(args) > 0 && (args[0] == "prune" || args[0] == "check" || (args[0] == "forget" && slices.Contains(args, "--prune")))
}

// restic runs one restic command against r.
func (b *BackupOps) restic(ctx context.Context, r agentproto.BackupRepo, stdout io.Writer, args ...string) (resticRun, error) {
	bin, err := b.ensureRestic(ctx)
	if err != nil {
		return resticRun{}, err
	}
	if exclusive(args) {
		// A backup cut off by a crash, a kill or a power loss leaves its
		// lock behind, and every prune and check after it would wait and
		// then fail ("repository is already locked") until someone ran
		// `restic unlock` by hand. Plain unlock removes only stale locks
		// (a process of this server that no longer runs, or older than 30
		// minutes); a running backup keeps its lock. If unlocking fails, the
		// command that follows reports the lock itself.
		_, _ = b.restic(ctx, r, nil, "unlock")
	}
	repo, opts, env := b.repoArgs(r)
	cache := b.Stack.path(resticCache)
	_ = os.MkdirAll(cache, 0o700)
	full := append(append([]string{"--repo", repo, "--cache-dir", cache}, opts...), lockArgs(args)...)
	full = append(full, args...)
	var out bytes.Buffer
	if stdout == nil {
		stdout = &out
	}
	env = append(env, "PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LANG=C.UTF-8")
	stderr, err := runProc(ctx, Proc{Name: bin, Args: full, Stdout: stdout, UID: -1, Env: env, Dir: "/", Low: true})
	res := resticRun{stdout: out.Bytes(), stderr: stderr}
	var ee interface{ ExitCode() int }
	if errors.As(err, &ee) {
		res.code = ee.ExitCode()
	}
	return res, err
}

// resticError turns restic's message into one for the panel.
func resticError(what string, run resticRun, err error) error {
	msg := strings.TrimSpace(string(run.stderr))
	// Keep the last meaningful lines; restic prints its own explanation last.
	if lines := strings.Split(msg, "\n"); len(lines) > 6 {
		msg = strings.Join(lines[len(lines)-6:], "\n")
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	switch {
	case strings.Contains(msg, "wrong password"):
		msg = "the repository password is wrong"
	case strings.Contains(msg, "Is there a repository at the following location?"), strings.Contains(msg, "repository does not exist"):
		msg = "there is no backup repository at this destination"
	case strings.Contains(msg, "Permission denied (publickey"):
		msg = "the SFTP server refused the panel's key; add the public key shown in the panel to the server's authorized_keys"
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: what + ": " + msg}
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

// resticSummary is the last line of `restic backup --json`.
type resticSummary struct {
	MessageType string `json:"message_type"`
	SnapshotID  string `json:"snapshot_id"`
	DataAdded   int64  `json:"data_added"`
	TotalFiles  int64  `json:"total_files_processed"`
	TotalBytes  int64  `json:"total_bytes_processed"`
	Error       *struct {
		Message string `json:"message"`
	} `json:"error"`
	Item string `json:"item"`
}

// ParseBackupJSON reads restic's JSON progress and returns the summary and
// the per-file errors it reported.
func ParseBackupJSON(out []byte) (resticSummary, []string) {
	var sum resticSummary
	var warns []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var m resticSummary
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch m.MessageType {
		case "summary":
			sum = m
		case "error":
			if m.Error != nil && len(warns) < 20 {
				warns = append(warns, strings.TrimSpace(m.Item+": "+m.Error.Message))
			}
		}
	}
	return sum, warns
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

// rollbackErr reports a failure and, if putting things back failed too,
// that the site may be half restored.
func rollbackErr(cause, undo error) error {
	if undo == nil {
		return cause
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: cause.Error() + "; putting the previous files back also failed (" + undo.Error() + "), so the site may be half restored: restore again, or use the safety backup taken before this restore"}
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

type resticSnapshot struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Tags    []string  `json:"tags"`
	Summary *struct {
		TotalFiles int64 `json:"total_files_processed"`
		TotalBytes int64 `json:"total_bytes_processed"`
		DataAdded  int64 `json:"data_added"`
		Packed     int64 `json:"data_added_packed"`
	} `json:"summary"`
}

func (b *BackupOps) snapshots(ctx context.Context, r agentproto.BackupRepo, filter ...string) ([]agentproto.BackupSnapshot, error) {
	var out bytes.Buffer
	run, err := b.restic(ctx, r, &out, append([]string{"snapshots", "--json"}, filter...)...)
	if err != nil {
		return nil, resticError("listing snapshots", run, err)
	}
	var raw []resticSnapshot
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return nil, fmt.Errorf("reading the snapshot list: %w", err)
	}
	list := make([]agentproto.BackupSnapshot, 0, len(raw))
	for _, s := range raw {
		snap := agentproto.BackupSnapshot{ID: s.ID, Time: s.Time.UTC(), Tags: s.Tags}
		if snap.Tags == nil {
			snap.Tags = []string{}
		}
		if s.Summary != nil {
			snap.Files, snap.Bytes, snap.Added, snap.Stored = s.Summary.TotalFiles, s.Summary.TotalBytes, s.Summary.DataAdded, s.Summary.Packed
		}
		list = append(list, snap)
	}
	slices.SortFunc(list, func(a, b agentproto.BackupSnapshot) int { return b.Time.Compare(a.Time) })
	return list, nil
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

// siteSnapshot finds a snapshot and refuses it unless it was taken of slug.
func (b *BackupOps) siteSnapshot(ctx context.Context, r agentproto.BackupRepo, id, slug string) (agentproto.BackupSnapshot, error) {
	list, err := b.snapshots(ctx, r, "--tag", "site:"+slug)
	if err != nil {
		return agentproto.BackupSnapshot{}, err
	}
	for _, s := range list {
		if strings.HasPrefix(s.ID, id) {
			return s, nil
		}
	}
	return agentproto.BackupSnapshot{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "that snapshot does not exist or belongs to another site"}
}

type resticNode struct {
	StructType string    `json:"struct_type"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	MTime      time.Time `json:"mtime"`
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

// Restore puts a site's files and/or databases back from a snapshot of
// that same site.
func (b *BackupOps) Restore(ctx context.Context, p agentproto.BackupRestoreParams) (agentproto.BackupRestoreResult, error) {
	r, err := b.newRestore(ctx, p)
	if err != nil {
		return agentproto.BackupRestoreResult{DBs: []string{}}, err
	}
	defer os.RemoveAll(r.stage) // RemoveAll never follows symlinks
	if err := r.extract(ctx); err != nil {
		return r.res, err
	}
	if err := r.databases(ctx); err != nil {
		return r.res, err
	}
	switch {
	case !p.Files:
	case len(p.Paths) == 0:
		err = r.swapWholeSite(ctx)
	default:
		err = r.moveChosen(ctx)
	}
	return r.res, err
}

// restore is one restore of a site from a snapshot.
type restore struct {
	b          *BackupOps
	p          agentproto.BackupRestoreParams
	snapID     string
	uid, gid   int
	homeRel    string
	home       string
	stageName  string
	stage      string
	stagedRoot string
	res        agentproto.BackupRestoreResult
}

// newRestore makes the staging folder. It sits in the site's home, which
// only root can change, so the site cannot interfere while restic writes
// as root.
func (b *BackupOps) newRestore(ctx context.Context, p agentproto.BackupRestoreParams) (*restore, error) {
	uid, gid, err := b.Stack.siteUser(p.Slug)
	if err != nil {
		return nil, err
	}
	snap, err := b.siteSnapshot(ctx, p.Repo, p.Snapshot, p.Slug)
	if err != nil {
		return nil, err
	}
	r := &restore{b: b, p: p, snapID: snap.ID, uid: uid, gid: gid, homeRel: stack.HomeDir(p.Slug),
		stageName: restorePrefix + randomHex(6), res: agentproto.BackupRestoreResult{DBs: []string{}}}
	r.home = b.Stack.path(r.homeRel)
	r.stage = filepath.Join(r.home, r.stageName)
	cleanStaleRestores(r.home)
	// A whole-site restore stages the snapshot next to the live files first.
	if p.Files && len(p.Paths) == 0 && snap.Bytes > 0 {
		if err := b.Stack.requireFree(r.homeRel, uint64(snap.Bytes), "restore this backup"); err != nil {
			return nil, err
		}
	}
	if err := os.Mkdir(r.stage, 0o700); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *restore) dumpDir() string { return path.Join(r.b.StateDir, backupStaging, r.p.Slug, "databases") }

func (r *restore) publicInSnapshot() string { return path.Join(r.homeRel, "public") }

// extract has restic write what is asked for into the staging folder.
func (r *restore) extract(ctx context.Context) error {
	var includes []string
	if r.p.Files && len(r.p.Paths) == 0 {
		// A Node.js or Python site's code lives in app/.
		includes = append(includes, r.b.Stack.path(r.publicInSnapshot()), r.b.Stack.path(path.Join(r.homeRel, "app")))
	}
	if r.p.Files {
		for _, x := range r.p.Paths {
			c, _ := relInPublic(x)
			includes = append(includes, r.b.Stack.path(path.Join(r.publicInSnapshot(), c)))
		}
	}
	for _, db := range r.p.DBs {
		includes = append(includes, r.b.Stack.path(path.Join(r.dumpDir(), dumpFile(db))))
	}
	args := []string{"restore", r.snapID, "--target", r.stage}
	for _, inc := range includes {
		args = append(args, "--include", inc)
	}
	if run, err := r.b.restic(ctx, r.p.Repo, nil, args...); err != nil {
		return resticError("restoring from the snapshot", run, err)
	}
	r.stagedRoot = filepath.Join(r.stage, r.b.Stack.Root) // restic recreates the full path under --target
	return nil
}

// databases are restored first, while their dumps are still root-only.
func (r *restore) databases(ctx context.Context) error {
	for _, db := range r.p.DBs {
		f, err := os.Open(filepath.Join(r.stagedRoot, r.dumpDir(), dumpFile(db)))
		if err != nil {
			return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the snapshot has no dump of database " + db}
		}
		err = r.b.restoreDatabase(ctx, r.p.Slug, db, f)
		f.Close()
		if err != nil {
			return err
		}
		r.res.DBs = append(r.res.DBs, db)
	}
	_ = os.RemoveAll(filepath.Join(r.stagedRoot, strings.TrimPrefix(r.b.StateDir, "/")))
	return nil
}

// swapWholeSite puts the restored public folder, and an app's code, in
// place. The site cannot rename them itself (its home belongs to root), so
// root swaps them while the staging folder is still root-only. A failure
// puts the previous folders back: a restore is all or nothing.
func (r *restore) swapWholeSite(ctx context.Context) error {
	stagedPub := filepath.Join(r.stagedRoot, r.publicInSnapshot())
	if _, err := os.Lstat(stagedPub); err != nil {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the snapshot has no website files"}
	}
	if err := r.swap(stagedPub, filepath.Join(r.home, "public"), "previous-public"); err != nil {
		return err
	}
	r.res.Files = 1
	stagedApp := filepath.Join(r.stagedRoot, r.homeRel, "app")
	if _, err := os.Lstat(stagedApp); err != nil {
		return nil
	}
	if err := r.swap(stagedApp, filepath.Join(r.home, "app"), "previous-app"); err != nil {
		return r.undoPublic(err)
	}
	r.res.Files++
	r.restartApp(ctx)
	return nil
}

// swap gives staged to the site and puts it in place of live, which moves
// into the staging folder under the name keep.
func (r *restore) swap(staged, live, keep string) error {
	if err := lchownTree(staged, r.uid, r.gid); err != nil {
		return err
	}
	old := filepath.Join(r.stage, keep)
	if err := os.Rename(live, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, live); err != nil {
		return rollbackErr(err, os.Rename(old, live))
	}
	return nil
}

func (r *restore) undoPublic(cause error) error {
	pub := filepath.Join(r.home, "public")
	undo := os.Rename(pub, filepath.Join(r.stage, "failed-public"))
	if undo == nil {
		undo = os.Rename(filepath.Join(r.stage, "previous-public"), pub)
	}
	return rollbackErr(cause, undo)
}

func (r *restore) restartApp(ctx context.Context) {
	if _, err := os.Stat(r.b.Stack.path(stack.AppUnitFile(r.p.Slug))); err != nil {
		return
	}
	if out, err := r.b.Stack.run(ctx, "systemctl", "try-restart", stack.AppUnit(r.p.Slug)+".service"); err != nil {
		r.res.Warning = "the app's code was put back but the app did not restart: " + tail(out, 500, err) + ". Start it from the App tab"
	}
}

// moveChosen hands the restored items to the site, then lets its file
// worker move them into place with the site's own permissions, so nothing
// is written through a link inside the site.
func (r *restore) moveChosen(ctx context.Context) error {
	if err := lchownTree(r.stage, r.uid, r.gid); err != nil {
		return err
	}
	stagedPub := filepath.Join(r.stagedRoot, r.publicInSnapshot())
	for i, x := range r.p.Paths {
		c, _ := relInPublic(x)
		src := filepath.Join(stagedPub, c)
		if _, err := os.Lstat(src); err != nil {
			return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the snapshot has no public/" + c}
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(src, r.home), "/")
		if err := r.moveInto(ctx, rel, "public/"+c, fmt.Sprintf("%s/replaced-%d", r.stageName, i)); err != nil {
			return err
		}
		r.res.Files++
	}
	return nil
}

// moveInto moves src to dst as the site. What is at dst now moves aside,
// into the staging folder, and goes with it.
func (r *restore) moveInto(ctx context.Context, src, dst, aside string) error {
	if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "stat", Path: dst}); err == nil {
		if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "rename", Path: dst, To: aside}); err != nil {
			return err
		}
	}
	if parent := path.Dir(dst); parent != "public" {
		if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "stat", Path: parent}); err != nil {
			if _, err := r.fileOp(ctx, agentproto.FSRequest{Op: "mkdir", Path: parent}); err != nil {
				return err
			}
		}
	}
	_, err := r.fileOp(ctx, agentproto.FSRequest{Op: "rename", Path: src, To: dst})
	return err
}

func (r *restore) fileOp(ctx context.Context, req agentproto.FSRequest) (agentproto.FSResponse, error) {
	req.Slug = r.p.Slug
	return r.b.Files.call(ctx, req, nil, nil)
}

// cleanStaleRestores removes staging folders an interrupted restore left
// (only one restore per site runs at a time). If the interruption came
// between moving public out and the restored one in, public goes back.
func cleanStaleRestores(home string) {
	stale, _ := filepath.Glob(filepath.Join(home, restorePrefix+"*"))
	for _, dir := range stale {
		pub := filepath.Join(home, "public")
		if _, err := os.Lstat(pub); errors.Is(err, os.ErrNotExist) {
			_ = os.Rename(filepath.Join(dir, "previous-public"), pub)
		}
		app := filepath.Join(home, "app")
		if _, err := os.Lstat(app); errors.Is(err, os.ErrNotExist) {
			_ = os.Rename(filepath.Join(dir, "previous-app"), app)
		}
		_ = os.RemoveAll(dir)
	}
}

// restoreDatabase empties the database and loads the dump into it. Grants
// on the database survive (MariaDB keeps database-level privileges when a
// database is dropped).
func (b *BackupOps) restoreDatabase(ctx context.Context, slug, db string, r io.Reader) error {
	if name, ok := strings.CutPrefix(db, pgPrefix); ok {
		return b.DB.pg().restore(ctx, slug, name, r)
	}
	return b.DB.Replace(ctx, slug, db, r)
}

// lchownTree gives every entry under dir to uid:gid without following links.
func lchownTree(dir string, uid, gid int) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, uid, gid)
	})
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
