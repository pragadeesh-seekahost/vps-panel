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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	tufupdater "github.com/theupdateframework/go-tuf/v2/metadata/updater"
	"golang.org/x/sys/unix"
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
	if err := atomicfile.Write(u.statusPath(), append(b, '\n'), 0o644); err != nil {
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
	a := &applyRun{u: u, from: u.cfg.CurrentVersion, to: res.Latest}
	a.log = u.cfg.Log.With("from", a.from, "to", a.to)
	newDir, prevDir, backup, err := a.prepare(ctx, res)
	if err != nil {
		return res, err
	}
	a.log.Info("switching release")
	if err := u.switchTo(newDir); err != nil {
		return res, a.fail(StateFailed, "could not switch release: "+err.Error(), err)
	}
	healthErr := a.health(ctx, newDir)
	if healthErr == nil {
		a.succeeded(newDir, prevDir)
		return res, nil
	}
	a.log.Error("update unhealthy; rolling back", "err", healthErr)
	if err := u.rollbackTo(ctx, prevDir, backup, a.from); err != nil {
		a.log.Error("ROLLBACK FAILED", "err", err)
		return res, a.fail(StateFailed, fmt.Sprintf("update failed (%v) and rollback failed (%v)", healthErr, err), err)
	}
	return res, a.fail(StateRolledBack, "the new version failed its health check: "+healthErr.Error(), fmt.Errorf("rolled back to %s: %w", a.from, healthErr))
}

// applyRun is one update from one version to another.
type applyRun struct {
	u        *Updater
	from, to string
	log      *slog.Logger
}

// fail records how the update ended; a version that was rolled back is
// not offered again.
func (a *applyRun) fail(result, detail string, err error) error {
	st := a.u.loadStatus()
	st.State, st.LastError = result, detail
	if result == StateRolledBack && !st.isBad(a.to) {
		st.BadVersions = append(st.BadVersions, a.to)
	}
	st.addEvent(Event{Time: a.u.cfg.Now().UTC(), From: a.from, To: a.to, Result: result, Detail: detail})
	a.u.saveStatus(st)
	return err
}

// prepare stages the new release and backs the database up.
func (a *applyRun) prepare(ctx context.Context, res CheckResult) (newDir, prevDir, backup string, err error) {
	newDir, err = a.u.stage(ctx, res, a.to)
	if err != nil {
		a.log.Error("stage release", "err", err)
		return "", "", "", a.fail(StateFailed, "could not prepare the release: "+err.Error(), err)
	}
	prevDir, err = a.u.currentDir()
	if err != nil {
		return "", "", "", a.fail(StateFailed, err.Error(), err)
	}
	backup = filepath.Join(a.u.cfg.StateDir, "backups", fmt.Sprintf("state-%s-%d.db", a.from, a.u.cfg.Now().Unix()))
	if err := a.u.cfg.DB.Backup(ctx, backup); err != nil {
		a.log.Error("database backup", "err", err)
		return "", "", "", a.fail(StateFailed, "could not back up the database: "+err.Error(), err)
	}
	return newDir, prevDir, backup, nil
}

func (a *applyRun) health(ctx context.Context, newDir string) error {
	if err := a.u.cfg.Services.Activate(ctx, newDir); err != nil {
		return err
	}
	hctx, cancel := context.WithTimeout(ctx, a.u.cfg.HealthTimeout)
	defer cancel()
	return a.u.cfg.Health(hctx, a.to)
}

func (a *applyRun) succeeded(newDir, prevDir string) {
	a.log.Info("update healthy")
	st := a.u.loadStatus()
	st.Current, st.State, st.LastError, st.Available, st.Forced, st.Reason = a.to, StateUpdated, "", false, false, "up to date"
	st.addEvent(Event{Time: a.u.cfg.Now().UTC(), From: a.from, To: a.to, Result: StateUpdated})
	a.u.saveStatus(st)
	a.u.prune(newDir, prevDir)
	a.u.pruneBackups()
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
