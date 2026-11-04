// Package updater installs signed panel releases and rolls back failed ones.
//
// Trust: every byte comes through a TUF client pinned to a root of trust that
// shipped with the panel. Metadata is checked for signatures, expiry and
// version rollback; artifacts for length and SHA-256. Nothing from the update
// server is executed until it has passed those checks.
//
// Apply, step by step:
//
//  1. Refresh TUF metadata and read the channel manifest.
//  2. Download the tarball for this architecture (verified).
//  3. Unpack it into releases/<version> and run its `skpanel version`.
//  4. Back up the panel database.
//  5. Point the `current` symlink at the new release and restart services.
//  6. Wait for /healthz to report the new version.
//  7. On failure: point `current` back, restore the database, restart, and
//     mark the version bad so it is never retried.
package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	tufupdater "github.com/theupdateframework/go-tuf/v2/metadata/updater"
	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

// Services controls the panel's systemd units.
type Services interface {
	// Activate installs the release's unit files, reloads systemd and
	// restarts the agent and the panel.
	Activate(ctx context.Context, releaseDir string) error
	// StopPanel stops the panel (not the agent), e.g. before a DB restore.
	StopPanel(ctx context.Context) error
}

// DB backs up and restores the panel's state database.
type DB interface {
	Backup(ctx context.Context, dst string) error
	Restore(ctx context.Context, src string) error
}

// HealthChecker returns nil once the panel answers healthy with version.
type HealthChecker func(ctx context.Context, version string) error

type Config struct {
	MetadataURL    string
	TargetsURL     string
	TrustedRoot    []byte // root.json shipped with the panel
	StateDir       string // e.g. /var/lib/skpanel/update
	Prefix         string // e.g. /opt/skpanel
	Arch           string
	Channel        string
	CurrentVersion string

	Services      Services
	DB            DB
	Health        HealthChecker
	HealthTimeout time.Duration // default 90s
	Keep          int           // releases kept on disk, default 3
	Log           *slog.Logger
	Now           func() time.Time
}

type Updater struct {
	cfg Config
}

func New(cfg Config) (*Updater, error) {
	if cfg.HealthTimeout == 0 {
		cfg.HealthTimeout = 90 * time.Second
	}
	if cfg.Keep < 2 {
		cfg.Keep = 3
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if !release.ValidChannel(cfg.Channel) {
		return nil, fmt.Errorf("invalid channel %q", cfg.Channel)
	}
	if len(cfg.TrustedRoot) == 0 {
		return nil, errors.New("no trusted root")
	}
	for _, d := range []string{cfg.StateDir, filepath.Join(cfg.StateDir, "metadata"), filepath.Join(cfg.StateDir, "downloads"), filepath.Join(cfg.StateDir, "backups")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	return &Updater{cfg: cfg}, nil
}

func (u *Updater) statusPath() string { return filepath.Join(u.cfg.StateDir, "status.json") }

func (u *Updater) loadStatus() Status {
	s, err := ReadStatus(u.statusPath())
	if err != nil {
		u.cfg.Log.Warn("unreadable update status; starting fresh", "err", err)
		s = Status{}
	}
	s.Current, s.Channel = u.cfg.CurrentVersion, u.cfg.Channel
	if s.State == "" || s.State == StateApplying {
		s.State = StateIdle
	}
	return s
}

func (u *Updater) saveStatus(s Status) {
	b, _ := json.MarshalIndent(s, "", "  ")
	if err := writeFileAtomic(u.statusPath(), append(b, '\n'), 0o644); err != nil {
		u.cfg.Log.Error("write update status", "err", err)
	}
}

// lock takes an exclusive lock so only one updater runs at a time.
func (u *Updater) lock() (func(), error) {
	f, err := os.OpenFile(filepath.Join(u.cfg.StateDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another update is already running")
	}
	return func() {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		f.Close()
	}, nil
}

func (u *Updater) tuf() (*tufupdater.Updater, error) {
	// Prefer the newest root we have already verified (after rotations);
	// fall back to the root that shipped with the panel.
	root := u.cfg.TrustedRoot
	if cached, err := os.ReadFile(filepath.Join(u.cfg.StateDir, "metadata", "root.json")); err == nil {
		root = cached
	}
	cfg, err := config.New(u.cfg.MetadataURL, root)
	if err != nil {
		return nil, err
	}
	cfg.LocalMetadataDir = filepath.Join(u.cfg.StateDir, "metadata")
	cfg.LocalTargetsDir = filepath.Join(u.cfg.StateDir, "downloads")
	cfg.RemoteTargetsURL = u.cfg.TargetsURL
	cfg.PrefixTargetsWithHash = true
	return tufupdater.New(cfg)
}

// CheckResult says what the channel offers this server.
type CheckResult struct {
	Manifest  release.Manifest
	Latest    string
	Available bool   // a newer, installable release exists
	Forced    bool   // must update regardless of policy
	Reason    string // why Forced, or why not Available
	artifact  string
	client    *tufupdater.Updater
}

// Check refreshes signed metadata and compares the channel to this server.
func (u *Updater) Check(ctx context.Context) (CheckResult, error) {
	st := u.loadStatus()
	res, err := u.check(ctx, st)
	st.LastCheck = u.cfg.Now().UTC()
	if err != nil {
		st.LastError = err.Error()
	} else {
		st.LastError = ""
		st.Latest, st.Available, st.Forced, st.Reason = res.Latest, res.Available, res.Forced, res.Reason
	}
	u.saveStatus(st)
	return res, err
}

func (u *Updater) check(ctx context.Context, st Status) (CheckResult, error) {
	if err := ctx.Err(); err != nil {
		return CheckResult{}, err
	}
	client, err := u.tuf()
	if err != nil {
		return CheckResult{}, fmt.Errorf("update metadata: %w", err)
	}
	if err := client.Refresh(); err != nil {
		return CheckResult{}, fmt.Errorf("verify update metadata: %w", err)
	}
	info, err := client.GetTargetInfo(release.ChannelTarget(u.cfg.Channel))
	if err != nil {
		return CheckResult{}, fmt.Errorf("channel %q not found: %w", u.cfg.Channel, err)
	}
	_, data, err := client.DownloadTarget(info, filepath.Join(u.cfg.StateDir, "downloads", u.cfg.Channel+".json"), "")
	if err != nil {
		return CheckResult{}, fmt.Errorf("download channel manifest: %w", err)
	}
	var m release.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return CheckResult{}, fmt.Errorf("channel manifest: %w", err)
	}
	if m.Channel != u.cfg.Channel {
		return CheckResult{}, fmt.Errorf("manifest is for channel %q, not %q", m.Channel, u.cfg.Channel)
	}

	res := CheckResult{Manifest: m, Latest: m.Latest, client: client}
	cur := u.cfg.CurrentVersion
	switch {
	case m.IsRevoked(cur):
		res.Forced, res.Reason = true, fmt.Sprintf("version %s was withdrawn", cur)
	case m.MinVersion != "" && release.Newer(m.MinVersion, cur):
		res.Forced, res.Reason = true, fmt.Sprintf("version %s is below the minimum %s", cur, m.MinVersion)
	}
	switch art, ok := m.Artifacts[u.cfg.Arch]; {
	case !release.Newer(m.Latest, cur):
		if res.Reason == "" {
			res.Reason = "up to date"
		}
	case m.IsRevoked(m.Latest):
		res.Reason = fmt.Sprintf("%s is withdrawn", m.Latest)
	case st.isBad(m.Latest):
		res.Reason = fmt.Sprintf("%s failed its health check here before", m.Latest)
	case !ok:
		res.Reason = fmt.Sprintf("no %s build of %s", u.cfg.Arch, m.Latest)
	default:
		res.Available, res.artifact = true, art
	}
	return res, nil
}

// ErrNothingToDo is returned by Apply when no update is available.
var ErrNothingToDo = errors.New("no update available")

// Apply installs the channel's latest release if one is available.
func (u *Updater) Apply(ctx context.Context) (CheckResult, error) {
	unlock, err := u.lock()
	if err != nil {
		return CheckResult{}, err
	}
	defer unlock()

	res, err := u.Check(ctx)
	if err != nil {
		return res, err
	}
	if !res.Available {
		return res, ErrNothingToDo
	}
	st := u.loadStatus()
	st.State = StateApplying
	u.saveStatus(st)

	from, to := u.cfg.CurrentVersion, res.Latest
	log := u.cfg.Log.With("from", from, "to", to)
	fail := func(result, detail string, err error) (CheckResult, error) {
		st := u.loadStatus()
		st.State, st.LastError = result, detail
		if result == StateRolledBack && !st.isBad(to) {
			st.BadVersions = append(st.BadVersions, to)
		}
		st.addEvent(Event{Time: u.cfg.Now().UTC(), From: from, To: to, Result: result, Detail: detail})
		u.saveStatus(st)
		return res, err
	}

	newDir, err := u.stage(ctx, res, to)
	if err != nil {
		log.Error("stage release", "err", err)
		return fail(StateFailed, "could not prepare the release: "+err.Error(), err)
	}
	prevDir, err := u.currentDir()
	if err != nil {
		return fail(StateFailed, err.Error(), err)
	}
	backup := filepath.Join(u.cfg.StateDir, "backups", fmt.Sprintf("state-%s-%d.db", from, u.cfg.Now().Unix()))
	if err := u.cfg.DB.Backup(ctx, backup); err != nil {
		log.Error("database backup", "err", err)
		return fail(StateFailed, "could not back up the database: "+err.Error(), err)
	}

	log.Info("switching release")
	if err := u.switchTo(newDir); err != nil {
		return fail(StateFailed, "could not switch release: "+err.Error(), err)
	}
	healthErr := u.cfg.Services.Activate(ctx, newDir)
	if healthErr == nil {
		hctx, cancel := context.WithTimeout(ctx, u.cfg.HealthTimeout)
		healthErr = u.cfg.Health(hctx, to)
		cancel()
	}
	if healthErr == nil {
		log.Info("update healthy")
		st := u.loadStatus()
		st.Current, st.State, st.LastError, st.Available, st.Forced, st.Reason = to, StateUpdated, "", false, false, "up to date"
		st.addEvent(Event{Time: u.cfg.Now().UTC(), From: from, To: to, Result: StateUpdated})
		u.saveStatus(st)
		u.prune(newDir, prevDir)
		u.pruneBackups()
		return res, nil
	}

	log.Error("update unhealthy; rolling back", "err", healthErr)
	if err := u.rollbackTo(ctx, prevDir, backup, from); err != nil {
		log.Error("ROLLBACK FAILED", "err", err)
		return fail(StateFailed, fmt.Sprintf("update failed (%v) and rollback failed (%v)", healthErr, err), err)
	}
	return fail(StateRolledBack, "the new version failed its health check: "+healthErr.Error(), fmt.Errorf("rolled back to %s: %w", from, healthErr))
}

func (u *Updater) rollbackTo(ctx context.Context, prevDir, backup, version string) error {
	if err := u.switchTo(prevDir); err != nil {
		return err
	}
	if err := u.cfg.Services.StopPanel(ctx); err != nil {
		return fmt.Errorf("stop panel: %w", err)
	}
	if backup != "" {
		if err := u.cfg.DB.Restore(ctx, backup); err != nil {
			return fmt.Errorf("restore database: %w", err)
		}
	}
	if err := u.cfg.Services.Activate(ctx, prevDir); err != nil {
		return err
	}
	hctx, cancel := context.WithTimeout(ctx, u.cfg.HealthTimeout)
	defer cancel()
	return u.cfg.Health(hctx, version)
}

// Rollback switches back to the newest other installed release without
// touching the database (migrations are expand/contract, so the previous
// release runs on the newer schema).
func (u *Updater) Rollback(ctx context.Context) (string, error) {
	unlock, err := u.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	cur, err := u.currentDir()
	if err != nil {
		return "", err
	}
	prev := ""
	for _, r := range u.releases() {
		if r.dir != cur {
			prev = r.dir
			break
		}
	}
	if prev == "" {
		return "", errors.New("no earlier release is installed")
	}
	version := filepath.Base(prev)
	if err := u.switchTo(prev); err != nil {
		return "", err
	}
	if err := u.cfg.Services.Activate(ctx, prev); err != nil {
		return "", err
	}
	hctx, cancel := context.WithTimeout(ctx, u.cfg.HealthTimeout)
	defer cancel()
	if err := u.cfg.Health(hctx, version); err != nil {
		return "", fmt.Errorf("%s is not healthy after rollback: %w", version, err)
	}
	st := u.loadStatus()
	st.Current, st.State = version, StateRolledBack
	if !st.isBad(filepath.Base(cur)) {
		st.BadVersions = append(st.BadVersions, filepath.Base(cur))
	}
	st.addEvent(Event{Time: u.cfg.Now().UTC(), From: filepath.Base(cur), To: version, Result: StateRolledBack, Detail: "manual rollback"})
	u.saveStatus(st)
	return version, nil
}

// stage downloads, verifies and unpacks a release into releases/<version>.
func (u *Updater) stage(ctx context.Context, res CheckResult, version string) (string, error) {
	info, err := res.client.GetTargetInfo(res.artifact)
	if err != nil {
		return "", err
	}
	var custom struct {
		Version string `json:"version"`
		Arch    string `json:"arch"`
	}
	if info.Custom == nil || json.Unmarshal(*info.Custom, &custom) != nil || custom.Version != version || custom.Arch != u.cfg.Arch {
		return "", fmt.Errorf("artifact %s is not signed as %s/%s", res.artifact, version, u.cfg.Arch)
	}
	tarball := filepath.Join(u.cfg.StateDir, "downloads", path.Base(res.artifact))
	if _, _, err := res.client.DownloadTarget(info, tarball, ""); err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer os.Remove(tarball)

	dest := filepath.Join(u.cfg.Prefix, "releases", version)
	tmp := dest + ".partial"
	_ = os.RemoveAll(tmp)
	if err := extract(tarball, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	if err := verifyBinary(ctx, filepath.Join(tmp, "skpanel"), version); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	_ = os.RemoveAll(dest) // a stale copy from an earlier failed attempt
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

const maxReleaseBytes = 256 << 20

// extract unpacks a release tarball, stripping its top-level directory and
// refusing anything but regular files and directories inside dest.
func extract(tarball, dest string) error {
	f, err := os.Open(tarball)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name := path.Clean(h.Name)
		if path.IsAbs(name) || strings.HasPrefix(name, "../") || name == ".." {
			return fmt.Errorf("unsafe path %q in release", h.Name)
		}
		_, rel, ok := strings.Cut(name, "/") // strip skpanel_<v>_linux_<arch>/
		if !ok || rel == "" {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path %q in release", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			total += h.Size
			if total > maxReleaseBytes {
				return errors.New("release is too large")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, io.LimitReader(tr, h.Size)); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("release contains unsupported entry %q", h.Name)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "skpanel")); err != nil {
		return errors.New("release has no skpanel binary")
	}
	return nil
}

// verifyBinary runs the new binary's `version` command and checks it reports
// the version the signed metadata promised.
func verifyBinary(ctx context.Context, bin, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return fmt.Errorf("new binary does not run: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 || fields[1] != version {
		return fmt.Errorf("new binary reports %q, expected version %s", strings.TrimSpace(string(out)), version)
	}
	return nil
}

func (u *Updater) currentDir() (string, error) {
	link := filepath.Join(u.cfg.Prefix, "current")
	target, err := os.Readlink(link)
	if err != nil {
		return "", fmt.Errorf("%s is not a release symlink: %w", link, err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(u.cfg.Prefix, target)
	}
	return filepath.Clean(target), nil
}

// switchTo atomically repoints <prefix>/current.
func (u *Updater) switchTo(dir string) error {
	link := filepath.Join(u.cfg.Prefix, "current")
	tmp := link + ".new"
	_ = os.Remove(tmp)
	if err := os.Symlink(dir, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, link)
}

type installed struct {
	dir     string
	version release.Version
	ok      bool
}

// releases lists installed releases, newest version first.
func (u *Updater) releases() []installed {
	entries, err := os.ReadDir(filepath.Join(u.cfg.Prefix, "releases"))
	if err != nil {
		return nil
	}
	var out []installed
	for _, e := range entries {
		if !e.IsDir() || strings.HasSuffix(e.Name(), ".partial") {
			continue
		}
		v, err := release.ParseVersion(e.Name())
		out = append(out, installed{dir: filepath.Join(u.cfg.Prefix, "releases", e.Name()), version: v, ok: err == nil})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ok != out[j].ok {
			return out[i].ok
		}
		return out[i].version.Compare(out[j].version) > 0
	})
	return out
}

// prune keeps the newest Keep releases plus the current and previous ones.
func (u *Updater) prune(current, previous string) {
	kept := 0
	for _, r := range u.releases() {
		if r.dir == current || r.dir == previous {
			kept++
			continue
		}
		if kept < u.cfg.Keep {
			kept++
			continue
		}
		if err := os.RemoveAll(r.dir); err != nil {
			u.cfg.Log.Warn("prune release", "dir", r.dir, "err", err)
		}
	}
}

// pruneBackups keeps the five newest database backups.
func (u *Updater) pruneBackups() {
	dir := filepath.Join(u.cfg.StateDir, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fi struct {
		name string
		mod  time.Time
	}
	var files []fi
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			files = append(files, fi{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for i := 5; i < len(files); i++ {
		_ = os.Remove(filepath.Join(dir, files[i].name))
	}
}
