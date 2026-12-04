// Package api serves the panel's HTTP API and the embedded web UI.
package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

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
		s.fail(w, err)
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
		s.fail(w, err)
		return
	}
	s.audit.MustRecord(r.Context(), entry)
	writeJSON(w, http.StatusOK, st)
}
