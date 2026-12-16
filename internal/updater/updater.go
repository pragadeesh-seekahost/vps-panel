// Package updater installs signed panel releases and rolls back failed ones.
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
	"slices"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	tufupdater "github.com/theupdateframework/go-tuf/v2/metadata/updater"
	"golang.org/x/sys/unix"
)

type Services interface {
	Activate(ctx context.Context, releaseDir string) error
	StopPanel(ctx context.Context) error
}

type DB interface {
	Backup(ctx context.Context, dst string) error
	Restore(ctx context.Context, src string) error
}

type HealthChecker func(ctx context.Context, version string) error

type Config struct {
	MetadataURL    string
	TargetsURL     string
	TrustedRoot    []byte
	StateDir       string
	Prefix         string
	Arch           string
	Channel        string
	CurrentVersion string

	Services      Services
	DB            DB
	Health        HealthChecker
	HealthTimeout time.Duration
	Log           *slog.Logger
	Now           func() time.Time
}

type Updater struct {
	cfg Config
}

// ErrNoTrustRoot: the server was installed without an update trust root, so it cannot check for
// signed releases. Going back to an installed release works without one.
var ErrNoTrustRoot = errors.New("this server has no update trust root, so it cannot check for updates; install new versions with install.sh")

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

type CheckResult struct {
	Latest    string
	Available bool
	Forced    bool
	Reason    string
	artifact  string
	client    *tufupdater.Updater
}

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
	if len(u.cfg.TrustedRoot) == 0 {
		return CheckResult{}, ErrNoTrustRoot
	}
	client, err := u.tuf()
	if err != nil {
		return CheckResult{}, fmt.Errorf("the saved update keys could not be read: %w", err)
	}
	if err := client.Refresh(); err != nil {
		return CheckResult{}, fmt.Errorf("could not reach the update server or verify its signed files: %w", err)
	}
	info, err := client.GetTargetInfo(release.ChannelTarget(u.cfg.Channel))
	if err != nil {
		return CheckResult{}, fmt.Errorf("the update server offers no %q channel yet", u.cfg.Channel)
	}
	_, data, err := client.DownloadTarget(info, filepath.Join(u.cfg.StateDir, "downloads", u.cfg.Channel+".json"), "")
	if err != nil {
		return CheckResult{}, fmt.Errorf("could not download the %q release list: %w", u.cfg.Channel, err)
	}
	var m release.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return CheckResult{}, fmt.Errorf("the %q release list is damaged: %w", u.cfg.Channel, err)
	}
	if m.Channel != u.cfg.Channel {
		return CheckResult{}, fmt.Errorf("the %q release list is for channel %q", u.cfg.Channel, m.Channel)
	}

	res := CheckResult{Latest: m.Latest, client: client}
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

var ErrNothingToDo = errors.New("no update available")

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
	if err := u.rollbackTo(context.WithoutCancel(ctx), prevDir, backup, a.from); err != nil {
		a.log.Error("ROLLBACK FAILED", "err", err)
		return res, a.fail(StateFailed, fmt.Sprintf("update failed (%v) and rollback failed (%v)", healthErr, err), err)
	}
	return res, a.fail(StateRolledBack, "the new version failed its health check: "+healthErr.Error(), fmt.Errorf("rolled back to %s: %w", a.from, healthErr))
}

type applyRun struct {
	u        *Updater
	from, to string
	log      *slog.Logger
}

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

// Called with a context that cannot be cancelled: once the release is switched, the way back must finish.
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
	prev := u.olderRelease(cur)
	if prev == "" {
		return "", errors.New("no earlier release is installed")
	}
	version := filepath.Base(prev)
	if err := u.activate(ctx, prev, version); err != nil {
		if rerr := u.activate(context.WithoutCancel(ctx), cur, filepath.Base(cur)); rerr != nil {
			return "", fmt.Errorf("%s is not healthy after rollback (%w), and going back to %s failed: %w", version, err, filepath.Base(cur), rerr)
		}
		return "", fmt.Errorf("%s is not healthy, so %s stays: %w", version, filepath.Base(cur), err)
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

// The newest installed release older than cur: a newer one there is a release that failed.
func (u *Updater) olderRelease(cur string) string {
	all := u.releases()
	i := slices.IndexFunc(all, func(r installed) bool { return r.dir == cur })
	if i < 0 || !all[i].ok {
		return ""
	}
	for _, r := range all[i+1:] {
		if r.ok && r.version.Compare(all[i].version) < 0 {
			return r.dir
		}
	}
	return ""
}

func (u *Updater) activate(ctx context.Context, dir, version string) error {
	if err := u.switchTo(dir); err != nil {
		return err
	}
	if err := u.cfg.Services.Activate(ctx, dir); err != nil {
		return err
	}
	hctx, cancel := context.WithTimeout(ctx, u.cfg.HealthTimeout)
	defer cancel()
	return u.cfg.Health(hctx, version)
}
