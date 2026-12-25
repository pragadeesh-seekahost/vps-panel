package api

import (
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func (s *Server) deployStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.sites.DeployStatus(r.Context(), siteFrom(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// connectRepo saves the repository and deploys it when it is new; changing only whether it
// deploys automatically starts nothing.
func (s *Server) connectRepo(w http.ResponseWriter, r *http.Request) {
	var req sites.DeployRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	job, err := s.sites.ConnectRepo(r.Context(), site, req, sessionFrom(r).User.ID)
	action := "site.deploy_connect"
	if err == nil && job == nil {
		action = "site.deploy_auto"
	}
	s.auditAction(r, action, site.Domain, map[string]string{"repo": truncateRunes(req.Repo, 300), "branch": truncateRunes(req.Branch, 200), "auto": boolString(req.Auto)}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	if job == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: *job})
}

func (s *Server) deployNow(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	job, err := s.sites.DeployNow(r.Context(), site, sessionFrom(r).User.ID)
	s.auditAction(r, "site.deploy", site.Domain, nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) disconnectRepo(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	err := s.sites.DisconnectRepo(r.Context(), site)
	s.auditAction(r, "site.deploy_disconnect", site.Domain, nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
