package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func (s *SecurityOps) RepairServer(ctx context.Context) agentproto.ServerRepairResult {
	w := s.Stack
	res := agentproto.ServerRepairResult{Items: []agentproto.RepairItem{}}
	add := func(name string, changed bool, err error) {
		it := agentproto.RepairItem{Name: name, Result: agentproto.RepairOK}
		switch {
		case err != nil:
			it.Result, it.Detail = agentproto.RepairFailed, err.Error()
		case changed:
			it.Result = agentproto.RepairRepaired
		}
		res.Items = append(res.Items, it)
	}
	if s.LogDir != "" && s.PanelUser != "" {
		changed, err := s.RepairPanelLogrotate()
		add("Log rotation for the panel's own logs", changed, err)
	}
	if w.nginxInstalled() {
		w.cfgMu.Lock()
		changed, err := w.repairNginx(ctx)
		w.cfgMu.Unlock()
		add("Web server (Nginx) shared settings", changed, err)
	}
	db := w.OS.MainPackage(platform.CompMariaDB)
	if w.packages(ctx, db)[db].Installed {
		changed, err := w.tuneMariaDB(ctx)
		add("Database (MariaDB) memory settings", changed, err)
	}
	if w.pgInstalled() && w.DB != nil {
		changed, err := w.DB.pg().configure(ctx)
		add("Database (PostgreSQL) local-only settings", changed, err)
	}
	if _, err := os.Stat(w.path(w.sshdDropIn())); err == nil {
		changed, err := w.repairSSHBase(ctx)
		add("SSH and SFTP settings", changed, err)
	}
	if _, err := os.Stat(w.path(f2bJailFile)); err == nil && s.f2bInstalled() {
		changed, err := s.applyFail2ban(ctx, s.fail2banSettings())
		add("Fail2ban jails", changed, err)
	}
	if apps, _ := filepath.Glob(w.path(stack.AppUnitFile("*"))); len(apps) > 0 {
		if err := w.ensureAppGuardTool(ctx); err != nil {
			add("Each app's port answers only its own website", false, err)
		} else {
			w.cfgMu.Lock()
			changed, err := w.syncAppGuard(ctx)
			w.cfgMu.Unlock()
			add("Each app's port answers only its own website", changed, err)
		}
	}
	if slices.ContainsFunc(stack.PHPVersions, w.phpInstalled) {
		changed, err := w.ensurePHPExtensions(ctx)
		add("PHP extensions", changed, err)
		changed, err = w.ensureComposer(ctx)
		add("Composer for website terminals and cron jobs", changed, err)
	}
	units := w.coreUnits(ctx)
	if _, err := os.Stat(w.path(f2bJailFile)); err == nil && s.f2bInstalled() {
		units = append(units, w.OS.Services.Fail2ban)
	}
	if len(units) > 0 {
		changed, err := w.ensureRestart(ctx, units...)
		add("Automatic restart of the web server, database, PHP and Fail2ban", changed, err)
	}
	return res
}

// ensurePHPExtensions installs the extensions that a newer panel added to every PHP version (such
// as pgsql), on servers that installed PHP before, and reloads PHP-FPM so it loads them.
func (w *WebStack) ensurePHPExtensions(ctx context.Context) (bool, error) {
	var missing, reload []string
	for _, v := range stack.PHPVersions {
		if !w.phpInstalled(v) {
			continue
		}
		pkgs := w.OS.PHP.Packages(v)
		have := w.packages(ctx, pkgs...)
		n := len(missing)
		for _, p := range pkgs {
			if !have[p].Installed {
				missing = append(missing, p)
			}
		}
		if len(missing) > n {
			reload = append(reload, w.OS.PHP.FPMUnit(v))
		}
	}
	if len(missing) == 0 {
		return false, nil
	}
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := logStep(&log, 2000)
	pm := w.pkgs()
	if err := pm.Refresh(ctx, step); err != nil {
		return false, fmt.Errorf("installing %s: %w", strings.Join(missing, ", "), err)
	}
	if err := pm.Install(ctx, step, missing...); err != nil {
		return false, fmt.Errorf("installing %s: %w", strings.Join(missing, ", "), err)
	}
	for _, unit := range reload {
		if err := w.reload(ctx, unit); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (s *SecurityOps) RepairPanelLogrotate() (bool, error) {
	w := s.Stack
	webLogs := ""
	if !w.OS.Web.LogsRotated {
		webLogs = stack.NginxLogDir
	}
	u, err := user.Lookup(s.PanelUser)
	if err != nil {
		return false, err
	}
	g, err := user.LookupGroupId(u.Gid)
	if err != nil {
		return false, err
	}
	txn := &fileTxn{root: w.Root}
	return txn.Write(w.OS.LogrotateDir+"/"+stack.PanelLogrotateName, stack.RenderPanelLogrotate(s.LogDir, s.PanelUser, g.Name, webLogs), 0o644)
}

func registerRepairOps(s *Server, sec *SecurityOps) {
	s.Register(Op{Name: agentproto.OpServerRepair, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.ServerRepairResult, error) {
		return sec.RepairServer(ctx), nil
	})})
}
