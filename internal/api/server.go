// Package api serves the panel's HTTP API and the embedded web UI.
//
// Phase 0 exposes read-only endpoints only. Endpoints that change the server
// are added together with authentication in Phase 1.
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
	"github.com/pragadeesh-seekahost/vps-panel/internal/sysinfo"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

// AgentCaller is the subset of agentclient.Client the API needs.
type AgentCaller interface {
	Call(ctx context.Context, op string, params, result any) error
}

type Server struct {
	log      *slog.Logger
	agent    AgentCaller
	ui       fs.FS
	procRoot string
}

// New builds the API. ui is the built web app (may be empty in development).
func New(log *slog.Logger, agent AgentCaller, ui fs.FS) *Server {
	return &Server{log: log, agent: agent, ui: ui, procRoot: "/"}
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
		r.Get("/system/info", s.systemInfo)
		r.Get("/services", s.services)
		r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
		})
		r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		})
	})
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
}

func (s *Server) systemInfo(w http.ResponseWriter, _ *http.Request) {
	info, err := sysinfo.Read(s.procRoot)
	if err != nil {
		s.log.Error("read system info", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "could not read system information")
		return
	}
	writeJSON(w, http.StatusOK, systemInfoResponse{Info: info, PanelVersion: version.Version})
}

func (s *Server) services(w http.ResponseWriter, r *http.Request) {
	var res agentproto.ServiceListResult
	if err := s.agent.Call(r.Context(), agentproto.OpServiceList, nil, &res); err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
