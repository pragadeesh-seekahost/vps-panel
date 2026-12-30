package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

const day = 24 * time.Hour

// dailyJob runs the update server's daily job for each day from start to now, renewing the root
// keys whenever the job asks for it, as the runbook says. It returns how often root was renewed.
func (e *env) dailyJob(start time.Time, days int) int {
	e.t.Helper()
	renewals := 0
	for d := 1; d <= days; d++ {
		now := start.Add(time.Duration(d) * day)
		err := release.Refresh(e.repo, e.keys, now)
		if errors.Is(err, release.ErrRootExpiring) {
			if err := release.RenewRoot(e.repo, e.keys, nil, now); err != nil {
				e.t.Fatalf("day %d: renew root: %v", d, err)
			}
			renewals++
			err = release.Refresh(e.repo, e.keys, now)
		}
		if err != nil {
			e.t.Fatalf("day %d: %v", d, err)
		}
	}
	return renewals
}

func pinnedRoot(t *testing.T, e *env) []byte {
	t.Helper()
	root, err := os.ReadFile(filepath.Join(e.repo, "metadata", "1.root.json"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestUpdatesKeepWorkingWithoutReleases(t *testing.T) {
	for _, tc := range []struct{ days, renewals int }{{40, 0}, {100, 0}, {800, 2}} {
		t.Run(fmt.Sprintf("%d days", tc.days), func(t *testing.T) {
			days := tc.days
			start := time.Now().Add(-time.Duration(days) * day)
			e := newEnvAt(t, start)
			e.publish("1.1.0")
			if renewals := e.dailyJob(start, days); renewals != tc.renewals {
				t.Fatalf("root renewed %d times in %d days, want %d", renewals, days, tc.renewals)
			}
			res, err := e.updaterWithRoot("1.0.0", pinnedRoot(t, e)).Check(context.Background())
			if err != nil || res.Latest != "1.1.0" {
				t.Fatalf("a server installed %d days ago: %+v %v", days, res, err)
			}
		})
	}
}

func TestRefreshWarnsBeforeRootExpires(t *testing.T) {
	e := newEnvAt(t, time.Now().Add(-340*day))
	e.publish("1.1.0")
	if err := release.Refresh(e.repo, e.keys, time.Now()); !errors.Is(err, release.ErrRootExpiring) {
		t.Fatalf("refresh 25 days before root expires: %v", err)
	}
	if _, err := e.updater("1.0.0").Check(context.Background()); err != nil {
		t.Fatalf("the warning stopped the timestamp being signed: %v", err)
	}
}

func TestReplacedKeyIsTrustedAndOldKeyIsNot(t *testing.T) {
	e := newEnv(t)
	e.publish("1.1.0")
	pinned := pinnedRoot(t, e)
	offline, oldKey := t.TempDir(), filepath.Join(t.TempDir(), "targets.key")
	for _, mv := range [][2]string{{"root.key", filepath.Join(offline, "root.key")}, {"targets.key", oldKey}} {
		if err := os.Rename(filepath.Join(e.keys, mv[0]), mv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := release.RenewRoot(e.repo, offline, []string{"targets"}, e.now); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(offline, "targets.key"), filepath.Join(e.keys, "targets.key")); err != nil {
		t.Fatal(err)
	}
	if err := release.Refresh(e.repo, e.keys, e.now); err != nil {
		t.Fatal(err)
	}
	e.publish("1.2.0")
	if res, err := e.updaterWithRoot("1.0.0", pinned).Check(context.Background()); err != nil || res.Latest != "1.2.0" {
		t.Fatalf("release signed with the new key: %+v %v", res, err)
	}
	if err := os.Rename(oldKey, filepath.Join(e.keys, "targets.key")); err != nil {
		t.Fatal(err)
	}
	e.publish("1.3.0")
	if res, err := e.updaterWithRoot("1.0.0", pinned).Check(context.Background()); err == nil {
		t.Fatalf("release signed with the replaced key accepted: %+v", res)
	}
}

func TestRenewRootKeepsTheRootKey(t *testing.T) {
	e := newEnv(t)
	if err := release.RenewRoot(e.repo, e.keys, []string{"root"}, e.now); err == nil {
		t.Fatal("renew-root replaced the root key")
	}
}
