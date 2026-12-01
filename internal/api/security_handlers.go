package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/security"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func (s *Server) securityError(w http.ResponseWriter, err error) {
	var inv security.Invalid
	var ae *agentproto.Error
	switch {
	case errors.Is(err, security.ErrNotFound), errors.Is(err, sites.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, jobs.ErrBusy):
		writeError(w, http.StatusConflict, "busy", err.Error())
	case errors.As(err, &inv):
		writeError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
	case errors.As(err, &ae):
		s.agentError(w, err)
	default:
		s.internalError(w, err)
	}
}

func (s *Server) securityOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.security.Overview(r.Context(), s.panelPort)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) securityFix(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "fix")
	res, err := s.security.Fix(r.Context(), sessionFrom(r).User.ID, id)
	s.auditAction(r, "security.fix", id, nil, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) securityInstall(w http.ResponseWriter, r *http.Request) {
	tool := chi.URLParam(r, "tool")
	job, err := s.security.Install(r.Context(), sessionFrom(r).User.ID, tool)
	s.auditAction(r, "security.install", tool, nil, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) securityUpdates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // auto_on, auto_off, install
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	switch req.Action {
	case "install":
		job, err := s.security.InstallUpdates(r.Context(), sessionFrom(r).User.ID)
		s.auditAction(r, "security.updates_install", "system", nil, err)
		if err != nil {
			s.securityError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
	case "auto_on", "auto_off":
		err := s.security.SetAutoUpdates(r.Context(), req.Action == "auto_on")
		s.auditAction(r, "security.auto_updates", "system", map[string]string{"enabled": boolString(req.Action == "auto_on")}, err)
		if err != nil {
			s.securityError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusUnprocessableEntity, "invalid", "action must be auto_on, auto_off or install")
	}
}

// ------------------------------------------------------------ firewall

func (s *Server) firewallStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.security.Firewall(r.Context())
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) firewallChange(w http.ResponseWriter, r *http.Request) {
	var req agentproto.FirewallChangeParams
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.security.FirewallChange(r.Context(), req)
	details := map[string]string{"action": req.Action, "force": boolString(req.Force)}
	if req.Rule != nil {
		details["rule"] = strings.Join([]string{req.Rule.Action, req.Rule.Port, req.Rule.Proto, "from", req.Rule.From}, " ")
	}
	if req.RuleID != "" {
		details["rule"] = req.RuleID
	}
	s.auditAction(r, "firewall."+req.Action, "firewall", details, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) firewallConfirm(w http.ResponseWriter, r *http.Request) {
	var req agentproto.FirewallConfirmParams
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.security.FirewallConfirm(r.Context(), req.ID)
	s.auditAction(r, "firewall.confirm", "firewall", nil, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------------ fail2ban

func (s *Server) fail2banStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.security.Fail2ban(r.Context())
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) fail2banApply(w http.ResponseWriter, r *http.Request) {
	var req agentproto.Fail2banSettings
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.security.Fail2banApply(r.Context(), req)
	s.auditAction(r, "fail2ban.settings", "fail2ban", map[string]string{
		"ban_time": strconv.Itoa(req.BanTime), "find_time": strconv.Itoa(req.FindTime), "max_retry": strconv.Itoa(req.MaxRetry),
		"ignore_ip": strings.Join(req.IgnoreIP, " "),
	}, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) fail2banUnban(w http.ResponseWriter, r *http.Request) {
	var req agentproto.Fail2banUnbanParams
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.security.Fail2banUnban(r.Context(), req.Jail, req.IP)
	s.auditAction(r, "fail2ban.unban", req.IP, map[string]string{"jail": req.Jail}, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------------ SSH

func (s *Server) sshServerStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.security.SSH(r.Context())
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) sshServerApply(w http.ResponseWriter, r *http.Request) {
	var req agentproto.SSHDApplyParams
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.security.SSHApply(r.Context(), req)
	s.auditAction(r, "ssh_server.update", "sshd", map[string]string{
		"port": strconv.Itoa(req.Settings.Port), "permit_root_login": req.Settings.PermitRootLogin,
		"password_auth": req.Settings.PasswordAuth, "force": boolString(req.Force),
	}, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------------ malware

type malwareResponse struct {
	Summary  security.MalwareSummary `json:"summary"`
	Schedule security.Schedule       `json:"schedule"`
	Scans    []security.Scan         `json:"scans"`
	Findings []security.Finding      `json:"findings"`
	Watch    security.WatchStatus    `json:"watch"`
	TimeZone string                  `json:"time_zone"`
}

func (s *Server) malwareStatus(w http.ResponseWriter, r *http.Request) {
	res := malwareResponse{TimeZone: serverTimeZone()}
	var err error
	if res.Summary, err = s.security.MalwareSummary(r.Context()); err == nil {
		if res.Schedule, err = s.security.Schedule(r.Context()); err == nil {
			if res.Scans, err = s.security.Scans(r.Context(), 30); err == nil {
				res.Findings, err = s.security.Findings(r.Context())
			}
		}
	}
	if err != nil {
		s.securityError(w, err)
		return
	}
	res.Watch = s.security.Watch(r.Context())
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) malwareScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SiteID int64 `json:"site_id"` // 0 = every site
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	job, err := s.security.StartScan(r.Context(), sessionFrom(r).User.ID, req.SiteID, "manual")
	s.auditAction(r, "malware.scan", strconv.FormatInt(req.SiteID, 10), nil, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) malwareSchedule(w http.ResponseWriter, r *http.Request) {
	var req security.Schedule
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.security.SetSchedule(r.Context(), req)
	s.auditAction(r, "malware.schedule", "malware", map[string]string{"enabled": boolString(req.Enabled), "hour": strconv.Itoa(req.Hour)}, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) malwareAct(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "fid"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	action := chi.URLParam(r, "action")
	f, err := s.security.Act(r.Context(), id, action)
	s.auditAction(r, "malware."+action, f.Site+":"+f.Path, map[string]string{"finding": chi.URLParam(r, "fid")}, err)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) malwareRecent(w http.ResponseWriter, r *http.Request) {
	siteID, _ := strconv.ParseInt(r.URL.Query().Get("site"), 10, 64)
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days == 0 {
		days = 7
	}
	res, err := s.security.RecentPHP(r.Context(), siteID, days)
	if err != nil {
		s.securityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
