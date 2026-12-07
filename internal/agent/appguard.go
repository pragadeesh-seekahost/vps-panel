package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func (w *WebStack) ensureAppGuardTool(ctx context.Context) error {
	if _, err := os.Stat(w.path(stack.NftBinary)); err == nil {
		return nil
	}
	want := w.OS.Packages(platform.CompAppGuard)
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := logStep(&log, 2000)
	pm := w.pkgs()
	if err := pm.Refresh(ctx, step); err != nil {
		return err
	}
	return pm.Install(ctx, step, want...)
}

func (w *WebStack) appGuardEntries() ([]stack.AppGuardEntry, error) {
	units, err := filepath.Glob(w.path(stack.AppUnitFile("*")))
	if err != nil {
		return nil, err
	}
	var entries []stack.AppGuardEntry
	var errs []error
	for _, f := range units {
		slug := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), stack.AppUnit("")), ".service")
		if stack.ValidSlug(slug) != nil {
			continue
		}
		port, err := unitPort(f)
		if err != nil {
			errs = append(errs, fmt.Errorf("app of %s: %w", slug, err))
			continue
		}
		uid, _, err := w.siteUser(slug)
		if err != nil {
			errs = append(errs, fmt.Errorf("app of %s: %w", slug, err))
			continue
		}
		entries = append(entries, stack.AppGuardEntry{Port: port, UID: uid})
	}
	return entries, errors.Join(errs...)
}

func unitPort(file string) (int, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if !strings.HasPrefix(line, "Environment=PORT=") {
			continue
		}
		v, _, _ := strings.Cut(strings.TrimPrefix(line, "Environment=PORT="), " ")
		return strconv.Atoi(v)
	}
	return 0, fmt.Errorf("no PORT in %s", file)
}

func (w *WebStack) webUID() (int, error) {
	if w.LookupUser != nil {
		uid, _, err := w.LookupUser(w.OS.Web.User)
		return uid, err
	}
	u, err := user.Lookup(w.OS.Web.User)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(u.Uid)
}

func (w *WebStack) syncAppGuard(ctx context.Context) (bool, error) {
	changed, err, skipped := w.loadAppGuard(ctx)
	return changed, errors.Join(err, skipped)
}

func (w *WebStack) loadAppGuard(ctx context.Context) (changed bool, err, skipped error) {
	entries, skipped := w.appGuardEntries()
	if len(entries) == 0 && skipped == nil {
		if _, err := os.Stat(w.path(stack.AppGuardFile)); errors.Is(err, os.ErrNotExist) {
			return false, nil, nil
		}
	}
	if _, err := os.Stat(w.path(stack.NftBinary)); err != nil {
		return false, fmt.Errorf("the app port guard needs nftables, which is not installed"), skipped
	}
	webUID, err := w.webUID()
	if err != nil {
		return false, fmt.Errorf("the web server's user: %w", err), skipped
	}
	rules, err := stack.RenderAppGuard(entries, webUID)
	if err != nil {
		return false, err, skipped
	}
	if err := os.MkdirAll(w.path(stack.AppConfDir), 0o711); err != nil {
		return false, err, skipped
	}
	txn := &fileTxn{root: w.Root}
	rulesChanged, err := txn.Write(stack.AppGuardFile, rules, 0o600)
	if err != nil {
		return false, err, skipped
	}
	if out, err := w.run(ctx, stack.NftBinary, "-f", w.path(stack.AppGuardFile)); err != nil {
		_ = txn.Rollback()
		return false, cmdError("loading the app port guard", out, err), skipped
	}
	unitChanged, err := txn.Write(stack.AppGuardUnitFile(), stack.AppGuardUnitBody, 0o644)
	if err != nil {
		return rulesChanged, err, skipped
	}
	if unitChanged {
		if out, err := w.systemctl(ctx, "daemon-reload"); err != nil {
			return true, cmdError("reloading systemd", out, err), skipped
		}
	}
	if out, _ := w.systemctl(ctx, "is-enabled", stack.AppGuardUnit+".service"); strings.TrimSpace(string(out)) != "enabled" {
		if out, err := w.systemctl(ctx, "enable", "--now", stack.AppGuardUnit+".service"); err != nil {
			return true, cmdError("enabling the app port guard at boot", out, err), skipped
		}
		unitChanged = true
	}
	return rulesChanged || unitChanged, nil, skipped
}

func (w *WebStack) SyncAppGuard(ctx context.Context) error {
	if apps, _ := filepath.Glob(w.path(stack.AppUnitFile("*"))); len(apps) > 0 {
		if err := w.ensureAppGuardTool(ctx); err != nil {
			return err
		}
	}
	w.cfgMu.Lock()
	defer w.cfgMu.Unlock()
	_, err := w.syncAppGuard(ctx)
	return err
}
