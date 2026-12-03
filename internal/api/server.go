// Package api serves the panel's HTTP API and the embedded web UI.
package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/backup"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/security"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stats"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sysinfo"
	"github.com/pragadeesh-seekahost/vps-panel/internal/usage"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

// AgentCaller is the subset of agentclient.Client the API needs.
type AgentCaller interface {
	Call(ctx context.Context, op string, params, result any) error
}

type Deps struct {
	Log     *slog.Logger
	Agent   AgentCaller
	UI      fs.FS
	Auth    *auth.Service
	Audit   *audit.Log
	Metrics *metrics.Service
	// AuthLogPath is the panel's sign-in failure log, shown in the logs viewer.
	AuthLogPath string
	Alerts      *alerts.Engine
	Sites       *sites.Service
	Jobs        *jobs.Runner
	Security    *security.Service
	Backups     *backup.Service
	// PanelPort is the panel's HTTPS port (the security score expects it open).
	PanelPort int
	Stats     *stats.Service
	Usage     *usage.Service
}

type Server struct {
	log         *slog.Logger
	agent       AgentCaller
	ui          fs.FS
	auth        *auth.Service
	audit       *audit.Log
	metrics     *metrics.Service
	authLogPath string
	alerts      *alerts.Engine
	sites       *sites.Service
	jobs        *jobs.Runner
	security    *security.Service
	backups     *backup.Service
	stats       *stats.Service
	usage       *usage.Service
	panelPort   int
	procRoot    string
	pma         pmaGateway
	terms       chan struct{} // open terminals
}

func New(d Deps) *Server {
	return &Server{log: d.Log, agent: d.Agent, ui: d.UI, auth: d.Auth, audit: d.Audit, metrics: d.Metrics, authLogPath: d.AuthLogPath, alerts: d.Alerts, sites: d.Sites, jobs: d.Jobs, security: d.Security, backups: d.Backups, stats: d.Stats, usage: d.Usage, panelPort: d.PanelPort, procRoot: "/", terms: make(chan struct{}, maxTerminal)}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(s.requestLogger)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(maxBody(1 << 20))

	r.Get("/healthz", s.healthz)
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(noStore)
		r.Use(sameOrigin)

		// Public: bootstrap, claim and sign-in.
		r.Get("/status", s.status)
		r.Post("/claim/start", s.claimStart)
		r.Post("/claim/complete", s.claimComplete)
		r.Post("/auth/login", s.login)
		r.Post("/auth/mfa", s.mfa)

		// Signed in.
		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Get("/auth/me", s.me)
			r.Post("/auth/logout", s.logout)
			r.Post("/account/totp/setup", s.totpSetup)
			r.Post("/account/totp/confirm", s.totpConfirm)

			// A temporary password must be replaced before anything else.
			r.Post("/account/password", s.changePassword)

			// Everything else needs a password of the user's own and, for
			// owners and admins, two-step login.
			r.Group(func(r chi.Router) {
				r.Use(requireFreshPassword)
				r.Use(requireTOTP)
				r.Get("/account/sessions", s.listSessions)
				r.Delete("/account/sessions/{id}", s.revokeSession)
				r.Post("/account/recovery-codes", s.regenerateRecoveryCodes)
				r.Post("/auth/confirm", s.confirmPassword)

				// Every role, limited to the sites the account was given.
				r.Get("/sites", s.listSites)
				r.Get("/sites/{id}", s.getSite)
				r.Put("/sites/{id}", s.updateSite)
				r.Put("/sites/{id}/redirects", s.updateRedirects)
				r.Post("/sites/{id}/ssl", s.issueCert)
				r.Post("/sites/{id}/ssl/upload", s.uploadCert)
				r.Get("/sites/{id}/check", s.checkSite)
				r.Post("/sites/{id}/repair", s.repairSite)
				r.Get("/jobs", s.listJobs)
				r.Get("/jobs/{id}", s.getJob)
				r.Get("/cron/preview", s.cronPreview)
				r.Get("/stack", s.stackStatus) // installed PHP versions for site settings
				r.Get("/phpmyadmin", s.phpMyAdminStatus)
				r.Route("/sites/{id}/", func(r chi.Router) {
					r.Use(s.withSite)
					r.Get("/stats", s.siteStats)
					r.Get("/usage", s.siteUsage)
					r.Post("/usage/measure", s.siteUsageMeasure)
					r.Get("/databases", s.listDatabases)
					r.Post("/databases", s.createDatabase)
					r.With(s.requireConfirmed).Delete("/databases/{name}", s.dropDatabase)
					r.Get("/databases/{name}/export", s.exportDatabase)
					r.Post("/databases/{name}/import", s.importDatabase)
					r.Post("/database-users", s.applyDatabaseUser(true))
					r.Put("/database-users/{name}", s.applyDatabaseUser(false))
					r.Delete("/database-users/{name}", s.dropDatabaseUser)
					r.Post("/phpmyadmin", s.openPhpMyAdmin)
					r.Get("/terminal", s.terminalSite)
					r.Get("/app", s.getApp)
					r.Put("/app", s.updateApp)
					r.Post("/app/deps", s.appDeps)
					r.Post("/app/{action}", s.controlApp)
					r.Get("/app/log", s.appLog)
					r.Get("/cron", s.listCron)
					r.Post("/cron", s.addCron)
					r.Put("/cron/{cid}", s.updateCron)
					r.Delete("/cron/{cid}", s.deleteCron)
					r.Post("/cron/{cid}/run", s.runCron)
					r.Get("/cron/{cid}/log", s.cronLog)
					r.Get("/ssh", s.getSSH)
					r.Put("/ssh", s.updateSSH)
					r.Post("/ssh/keys", s.addSSHKey)
					r.Delete("/ssh/keys/{kid}", s.deleteSSHKey)
					r.Get("/files", s.listFiles)
					r.Post("/files/op", s.fileOp)
					r.Get("/files/content", s.readFileContent)
					r.Put("/files/content", s.writeFileContent)
					r.Get("/files/download", s.downloadFile)
					r.Get("/files/zip", s.downloadZip)
					r.Post("/files/upload", s.uploadFile)
					r.Get("/wordpress", s.wordpressStatus)
					r.Post("/wordpress/install", s.wordpressInstall)
					r.Post("/wordpress/update", s.wordpressUpdate)
					r.Post("/wordpress/verify", s.wordpressVerify)
					r.Post("/wordpress/login", s.wordpressLogin)
					r.Post("/wordpress/reset-password", s.wordpressResetPassword)
					r.Put("/wordpress/settings", s.wordpressSettings)
					r.With(s.requireConfirmed).Post("/wordpress/uninstall", s.wordpressUninstall)
					r.Get("/backup-destinations", s.siteBackupDestinations)
					r.Get("/backups", s.siteBackups)
					r.Post("/backups", s.siteBackupNow)
					r.Get("/backups/browse", s.siteBackupBrowse)
					r.With(s.requireConfirmed).Post("/backups/restore", s.siteBackupRestore)
				})

				// Owners and admins: the server itself.
				r.Group(func(r chi.Router) {
					r.Use(requireRole(auth.RoleOwner, auth.RoleAdmin))
					r.Get("/system/info", s.systemInfo)
					r.Get("/services", s.services)
					r.Get("/metrics", s.metricsHistory)
					r.Get("/metrics/live", s.metricsLive)
					r.Post("/services/{unit}/{action}", s.serviceAction)
					r.Get("/audit", s.listAudit)
					r.Get("/audit/verify", s.verifyAudit)
					r.With(s.requireConfirmed).Get("/support-bundle", s.supportBundle)
					r.With(s.requireConfirmed).Post("/terminal/ready", s.terminalReady)
					r.With(s.requireConfirmed).Get("/terminal", s.terminalRoot)
					r.Get("/updates", s.updateInfo)
					r.Post("/updates/check", s.updateAction(agentproto.OpUpdateCheck, "update.check", nil))
					r.With(s.requireConfirmed).Post("/updates/apply", s.updateAction(agentproto.OpUpdateApply, "update.apply", nil))
					r.Put("/updates/policy", s.updatePolicy)
					r.Get("/logs", s.logs)
					r.Get("/logs/sources", s.logSources)
					r.Get("/alerts", s.alertsSummary)
					r.Get("/alerts/rules", s.alertRules)
					r.Put("/alerts/rules/{id}", s.updateAlertRule)
					r.Get("/alerts/channels", s.listNotifiers)
					r.Post("/alerts/channels", s.addNotifier)
					r.Delete("/alerts/channels/{id}", s.deleteNotifier)
					r.Post("/alerts/channels/{id}/test", s.testNotifier)
					r.Post("/stack/install", s.stackInstall)
					r.Post("/phpmyadmin/install", s.phpMyAdminInstall)
					r.Get("/repair", s.repairStatus)
					r.Post("/repair", s.repairAll)
					r.Post("/sites", s.createSite)
					r.With(s.requireConfirmed).Delete("/sites/{id}", s.deleteSite)
					r.Post("/sites/{id}/staging", s.createStaging)
					r.With(s.requireConfirmed).Post("/sites/{id}/staging/push", s.pushStaging)
					r.Get("/users", s.listUsers)
					r.With(s.requireConfirmed).Post("/users", s.createUser)
					r.With(s.requireConfirmed).Put("/users/{id}", s.updateUser)
					r.With(s.requireConfirmed).Delete("/users/{id}", s.deleteUser)
					r.With(s.requireConfirmed).Post("/users/{id}/reset-password", s.resetUserPassword)
					r.With(s.requireConfirmed).Post("/users/{id}/reset-totp", s.resetUserTOTP)

					r.Get("/security", s.securityOverview)
					r.With(s.requireConfirmed).Post("/security/fix/{fix}", s.securityFix)
					r.Post("/security/install/{tool}", s.securityInstall)
					r.Post("/security/updates", s.securityUpdates)
					r.Get("/firewall", s.firewallStatus)
					r.With(s.requireConfirmed).Post("/firewall/change", s.firewallChange)
					r.Post("/firewall/confirm", s.firewallConfirm)
					r.Get("/fail2ban", s.fail2banStatus)
					r.Put("/fail2ban", s.fail2banApply)
					r.Post("/fail2ban/unban", s.fail2banUnban)
					r.Get("/ssh-server", s.sshServerStatus)
					r.With(s.requireConfirmed).Put("/ssh-server", s.sshServerApply)
					r.Get("/malware", s.malwareStatus)
					r.Post("/malware/scan", s.malwareScan)
					r.Put("/malware/schedule", s.malwareSchedule)
					r.Get("/malware/recent", s.malwareRecent)
					r.Post("/malware/findings/{fid}/{action}", s.malwareAct)
					r.Get("/backups", s.backupsOverview)
					r.Get("/backups/ssh-key", s.backupSSHKey)
					r.Post("/backups/destinations", s.createBackupDestination)
					r.With(s.requireConfirmed).Delete("/backups/destinations/{did}", s.deleteBackupDestination)
					r.With(s.requireConfirmed).Post("/backups/destinations/{did}/password", s.backupDestinationPassword)
					r.Post("/backups/destinations/{did}/check", s.checkBackupDestination)
					r.Get("/backups/destinations/{did}/snapshots", s.backupDestinationSnapshots)
					r.Post("/backups/plans", s.createBackupPlan)
					r.Put("/backups/plans/{pid}", s.updateBackupPlan)
					r.Delete("/backups/plans/{pid}", s.deleteBackupPlan)
					r.Post("/backups/plans/{pid}/run", s.runBackupPlan)
				})
			})
		})

		r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
		})
		r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		})
	})
	r.HandleFunc("/pma", s.pmaHandler)
	r.HandleFunc("/pma/*", s.pmaHandler)
	r.Handle("/*", spaHandler(s.ui))
	return r
}

type healthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Agent   string `json:"agent"`
}

// healthz is the updater's health gate: it fails unless the agent answers.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	resp := healthResponse{Status: "ok", Version: version.Version, Agent: "ok"}
	if err := s.agent.Call(ctx, agentproto.OpPing, nil, nil); err != nil {
		s.log.Warn("health check: agent unreachable", "err", err)
		resp.Status, resp.Agent = "degraded", "unreachable"
		writeJSON(w, http.StatusServiceUnavailable, resp)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

type systemInfoResponse struct {
	sysinfo.Info
	PanelVersion string `json:"panel_version"`
	// Platform is the supported system this is ("ubuntu-24.04"); empty with
	// PlatformError saying why when the panel does not support it.
	Platform      string `json:"platform"`
	PlatformError string `json:"platform_error,omitempty"`
}

func (s *Server) systemInfo(w http.ResponseWriter, _ *http.Request) {
	info, err := sysinfo.Read(s.procRoot)
	if err != nil {
		s.log.Error("read system info", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "could not read system information")
		return
	}
	resp := systemInfoResponse{Info: info, PanelVersion: version.Version}
	if p, err := platform.Detect(s.procRoot); err != nil {
		resp.PlatformError = err.Error()
	} else {
		resp.Platform = p.Key
	}
	writeJSON(w, http.StatusOK, resp)
}

// serviceView is a service as the panel shows it: a service someone stopped
// from the panel says who and when, so a stop is not taken for a crash.
type serviceView struct {
	agentproto.ServiceStatus
	StoppedBy string     `json:"stopped_by,omitempty"`
	StoppedAt *time.Time `json:"stopped_at,omitempty"`
}

func (s *Server) services(w http.ResponseWriter, r *http.Request) {
	var res agentproto.ServiceListResult
	if err := s.agent.Call(r.Context(), agentproto.OpServiceList, nil, &res); err != nil {
		s.agentError(w, err)
		return
	}
	last, err := s.audit.LastServiceActions(r.Context())
	if err != nil {
		s.log.Warn("last service actions", "err", err)
	}
	out := make([]serviceView, 0, len(res.Services))
	for _, st := range res.Services {
		v := serviceView{ServiceStatus: st}
		// Only while it is still down cleanly: a service that failed, or
		// was started again since, is not "stopped by" anyone.
		if e, ok := last[st.Unit]; ok && e.Action == "service.stop" && st.ActiveState == "inactive" {
			v.StoppedBy, v.StoppedAt = e.Actor, &e.Time
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": out})
}

func (s *Server) serviceAction(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	unit, action := chi.URLParam(r, "unit"), chi.URLParam(r, "action")
	var st agentproto.ServiceStatus
	err := s.agent.Call(r.Context(), agentproto.OpServiceAction, agentproto.ServiceActionParams{Unit: unit, Action: action}, &st)
	entry := audit.Entry{ActorID: sess.User.ID, Actor: sess.User.Email, IP: clientIP(r), UserAgent: r.UserAgent(),
		Action: "service." + action, Target: unit, Result: audit.ResultOK}
	if err != nil {
		entry.Result = audit.ResultFailed
		s.audit.MustRecord(r.Context(), entry)
		s.agentError(w, err)
		return
	}
	s.audit.MustRecord(r.Context(), entry)
	writeJSON(w, http.StatusOK, st)
}
