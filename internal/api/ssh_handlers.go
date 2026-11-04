package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func (s *Server) getSSH(w http.ResponseWriter, r *http.Request) {
	res, err := s.sites.SSH(r.Context(), siteFrom(r))
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) updateSSH(w http.ResponseWriter, r *http.Request) {
	var req sites.SSHSettings
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	pw, err := s.sites.UpdateSSH(r.Context(), site, req)
	s.auditAction(r, "ssh.update", site.Domain, map[string]string{
		"mode": req.Mode, "password_enabled": boolString(req.PasswordOn), "password_reset": boolString(pw != ""),
	}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": pw})
}

func (s *Server) addSSHKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Label string `json:"label"`
		Key   string `json:"key"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	key, err := s.sites.AddSSHKey(r.Context(), site, req.Label, req.Key)
	s.auditAction(r, "ssh.key_add", site.Domain, map[string]string{"fingerprint": key.Fingerprint, "label": key.Label}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, key)
}

func (s *Server) deleteSSHKey(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "kid"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	site := siteFrom(r)
	err = s.sites.DeleteSSHKey(r.Context(), site, id)
	s.auditAction(r, "ssh.key_delete", site.Domain, map[string]string{"key_id": chi.URLParam(r, "kid")}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
