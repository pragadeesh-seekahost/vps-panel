package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

type appResponse struct {
	App    *sites.AppSettings   `json:"app,omitempty"` // only for people who may change the site
	Status agentproto.AppStatus `json:"status"`
	Node   []string             `json:"node_versions"`
}

// getApp returns a Node.js or Python site's app: its state and, for those
// who may change the site, its settings with the variables' values.
func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	st, err := s.sites.AppStatus(r.Context(), site)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	resp := appResponse{Status: st, Node: stack.NodeMajors()}
	if s.canChangeSite(r, site) {
		app, err := s.sites.AppSettings(site)
		if err != nil {
			s.sitesError(w, err)
			return
		}
		resp.App = &app
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) updateApp(w http.ResponseWriter, r *http.Request) {
	var req sites.AppRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	next, job, err := s.sites.UpdateApp(r.Context(), site, req, sessionFrom(r).User.ID)
	names := make([]string, 0, len(req.Env))
	for k := range req.Env {
		names = append(names, k)
	}
	// Only the variables' names are recorded: their values may be secrets.
	s.auditAction(r, "site.app_update", site.Domain, map[string]string{
		"version": req.Version, "command": truncateRunes(req.Command, 300), "memory_mb": strconv.Itoa(req.MemoryMB),
		"variables": truncateRunes(strings.Join(names, " "), 500),
	}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job, Site: &next})
}

func (s *Server) controlApp(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	action := chi.URLParam(r, "action")
	err := s.sites.ControlApp(r.Context(), site, action)
	s.auditAction(r, "site.app_"+action, site.Domain, nil, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	st, err := s.sites.AppStatus(r.Context(), site)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": st})
}

func (s *Server) appDeps(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	job, err := s.sites.InstallAppDeps(r.Context(), site, sessionFrom(r).User.ID)
	s.auditAction(r, "site.app_deps", site.Domain, nil, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) appLog(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	if !s.canChangeSite(r, site) {
		writeError(w, http.StatusForbidden, "forbidden", "Your account can view this site but not change it.")
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	lines, err := s.sites.AppLog(r.Context(), site, n)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
}
