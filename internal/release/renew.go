package release

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// Servers refuse metadata past its expiry, so each role is signed again while time is left: the
// timestamp every day, the others once they come this close to expiring. A quiet stretch without
// releases then never stops servers from updating.
const (
	targetsRenewBefore  = 30 * 24 * time.Hour
	snapshotRenewBefore = 7 * 24 * time.Hour
	rootWarnBefore      = 30 * 24 * time.Hour
)

// ErrRootExpiring: the root keys must be renewed on the offline machine (RenewRoot) before they
// expire, or servers stop accepting updates.
var ErrRootExpiring = errors.New("the root keys expire soon")

// Refresh is the daily job. It signs the timestamp, and the targets and snapshot when they are
// close to expiring or are not yet signed with the key root.json now names for them (after a key
// rotation). It reports ErrRootExpiring once the root keys are close to expiring.
func Refresh(dir, keysDir string, now time.Time) error {
	root, err := loadRoot(dir)
	if err != nil {
		return err
	}
	targets, err := loadTargets(dir)
	if err != nil {
		return err
	}
	snapshot, err := loadSnapshot(dir)
	if err != nil {
		return err
	}
	switch {
	case due(root, "targets", targets, targets.Signed.Expires, now, targetsRenewBefore):
		err = signTargets(dir, keysDir, targets, now)
	case due(root, "snapshot", snapshot, snapshot.Signed.Expires, now, snapshotRenewBefore):
		err = signSnapshot(dir, keysDir, targets.Signed.Version, now)
	default:
		err = signTimestamp(dir, keysDir, snapshot.Signed.Version, now)
	}
	if err != nil {
		return err
	}
	if root.Signed.Expires.Before(now.Add(rootWarnBefore)) {
		return fmt.Errorf("%w: on %s; renew them on the offline machine with skpanel-release renew-root",
			ErrRootExpiring, root.Signed.Expires.Format(time.DateOnly))
	}
	return nil
}

func due(root *metadata.Metadata[metadata.RootType], role string, md any, expires, now time.Time, before time.Duration) bool {
	return expires.Before(now.Add(before)) || root.VerifyDelegate(role, md) != nil
}

// RenewRoot writes the next root.json, valid for another year and signed with the root key in
// keysDir. Each role in rotate gets a new key, written to keysDir, in place of its old one; the
// release pipeline signs that role with the new key on its next Refresh.
func RenewRoot(dir, keysDir string, rotate []string, now time.Time) error {
	root, err := loadRoot(dir)
	if err != nil {
		return err
	}
	for _, role := range rotate {
		if role == "root" || !slices.Contains(roles, role) {
			return fmt.Errorf("cannot replace the %q key: only the targets, snapshot and timestamp keys can be replaced", role)
		}
		k, err := newKey(keysDir, role)
		if err != nil {
			return err
		}
		old := slices.Clone(root.Signed.Roles[role].KeyIDs)
		if err := root.Signed.AddKey(k, role); err != nil {
			return err
		}
		for _, id := range old {
			if err := root.Signed.RevokeKey(id, role); err != nil {
				return err
			}
		}
	}
	root.Signed.Version++
	root.Signed.Expires = now.Add(DefaultRootExpiry).UTC()
	return signAndWrite(dir, keysDir, "root", root, fmt.Sprintf("%d.root.json", root.Signed.Version))
}

// signTargets writes the next targets, then the snapshot and timestamp that name it.
func signTargets(dir, keysDir string, targets *metadata.Metadata[metadata.TargetsType], now time.Time) error {
	targets.Signed.Version++
	targets.Signed.Expires = now.Add(DefaultTargetsExpiry).UTC()
	if err := signAndWrite(dir, keysDir, "targets", targets, fmt.Sprintf("%d.targets.json", targets.Signed.Version)); err != nil {
		return err
	}
	return signSnapshot(dir, keysDir, targets.Signed.Version, now)
}

func signSnapshot(dir, keysDir string, targetsVersion int64, now time.Time) error {
	snapshot, err := loadSnapshot(dir)
	if err != nil {
		return err
	}
	snapshot.Signed.Meta["targets.json"] = &metadata.MetaFiles{Version: targetsVersion}
	snapshot.Signed.Version++
	snapshot.Signed.Expires = now.Add(DefaultSnapshotExpiry).UTC()
	if err := signAndWrite(dir, keysDir, "snapshot", snapshot, fmt.Sprintf("%d.snapshot.json", snapshot.Signed.Version)); err != nil {
		return err
	}
	return signTimestamp(dir, keysDir, snapshot.Signed.Version, now)
}

func signTimestamp(dir, keysDir string, snapshotVersion int64, now time.Time) error {
	timestamp, err := metadata.Timestamp().FromFile(filepath.Join(dir, "metadata", "timestamp.json"))
	if err != nil {
		return err
	}
	timestamp.Signed.Meta["snapshot.json"] = &metadata.MetaFiles{Version: snapshotVersion}
	timestamp.Signed.Version++
	timestamp.Signed.Expires = now.Add(DefaultTimestampExpiry).UTC()
	return signAndWrite(dir, keysDir, "timestamp", timestamp, "timestamp.json")
}

func loadRoot(dir string) (*metadata.Metadata[metadata.RootType], error) {
	p, err := latest(dir, "root")
	if err != nil {
		return nil, err
	}
	return metadata.Root().FromFile(p)
}

func loadTargets(dir string) (*metadata.Metadata[metadata.TargetsType], error) {
	p, err := latest(dir, "targets")
	if err != nil {
		return nil, err
	}
	return metadata.Targets().FromFile(p)
}

func loadSnapshot(dir string) (*metadata.Metadata[metadata.SnapshotType], error) {
	p, err := latest(dir, "snapshot")
	if err != nil {
		return nil, err
	}
	return metadata.Snapshot().FromFile(p)
}
