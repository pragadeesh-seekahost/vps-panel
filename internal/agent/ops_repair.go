package agent

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// RepairServer puts back the server-wide configuration the panel manages:
// the shared Nginx files, MariaDB's memory settings, the SSH drop-in and
// Fail2ban's jails. Each is rewritten from the panel's settings, checked,
// and its service reloaded only when something changed. A part that is not
// installed (or not managed by the panel yet) is skipped.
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

// RepairPanelLogrotate writes the rule that rotates the panel's own logs
// (and the web server's site logs where the distribution does not). It
// reports a change. The agent runs it at start, so a new installation has
// it before any log grows.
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
