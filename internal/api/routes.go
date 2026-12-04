package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, s.requestLogger, middleware.Recoverer, securityHeaders, maxBody(1<<20))
	r.Get("/healthz", s.healthz)
	r.Route("/api/v1", s.apiRoutes)
	r.HandleFunc("/pma", s.pmaHandler)
	r.HandleFunc("/pma/*", s.pmaHandler)
	r.Handle("/*", spaHandler(s.ui))
	return r
}

func (s *Server) apiRoutes(r chi.Router) {
	r.Use(noStore, sameOrigin)
	r.Get("/status", s.status)
	r.Post("/claim/start", s.claimStart)
	r.Post("/claim/complete", s.claimComplete)
	r.Post("/auth/login", s.login)
	r.Post("/auth/mfa", s.mfa)
	r.Group(func(r chi.Router) {
		r.Use(s.requireSession)
		r.Get("/auth/me", s.me)
		r.Post("/auth/logout", s.logout)
		r.Post("/account/totp/setup", s.totpSetup)
		r.Post("/account/totp/confirm", s.totpConfirm)
		// A temporary password must be replaced before anything else.
		r.Post("/account/password", s.changePassword)
		r.Group(func(r chi.Router) {
			// Everything else needs a password of the user's own and, for
			// owners and admins, two-step login.
			r.Use(requireFreshPassword, requireTOTP)
			s.everyRoleRoutes(r)
			r.Group(func(r chi.Router) {
				r.Use(requireRole(auth.RoleOwner, auth.RoleAdmin))
				s.serverRoutes(r)
				s.securityRoutes(r)
				s.backupRoutes(r)
			})
		})
	})
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})
}

// everyRoleRoutes serve every role, limited to the sites the account was given.
func (s *Server) everyRoleRoutes(r chi.Router) {
	r.Get("/account/sessions", s.listSessions)
	r.Delete("/account/sessions/{id}", s.revokeSession)
	r.Post("/account/recovery-codes", s.regenerateRecoveryCodes)
	r.Post("/auth/confirm", s.confirmPassword)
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
		s.siteRoutes(r)
		s.siteFileRoutes(r)
	})
}

// siteRoutes manage one site.
func (s *Server) siteRoutes(r chi.Router) {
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
}

// siteFileRoutes manage one site's files, WordPress and backups.
func (s *Server) siteFileRoutes(r chi.Router) {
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
}

// serverRoutes manage the server itself.
func (s *Server) serverRoutes(r chi.Router) {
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
}

// securityRoutes manage the firewall, SSH, Fail2ban and malware scans.
func (s *Server) securityRoutes(r chi.Router) {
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
}

// backupRoutes manage backup destinations and plans.
func (s *Server) backupRoutes(r chi.Router) {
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
}
