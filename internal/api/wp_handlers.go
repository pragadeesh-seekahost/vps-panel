package api

import (
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func (s *Server) wordpressStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.sites.WordPress(r.Context(), siteFrom(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) wordpressInstall(w http.ResponseWriter, r *http.Request) {
	var req sites.WPInstallRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	job, pw, err := s.sites.InstallWordPress(r.Context(), site, req, sessionFrom(r).User.ID)
	s.auditAction(r, "wordpress.install", site.Domain, map[string]string{"admin_user": req.AdminUser, "locale": req.Locale, "replace": boolString(req.Replace)}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job, "admin_user": req.AdminUser, "admin_password": pw})
}

func (s *Server) wordpressUpdate(w http.ResponseWriter, r *http.Request) {
	var req sites.WPUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	job, err := s.sites.UpdateWordPress(r.Context(), site, req, sessionFrom(r).User.ID)
	s.auditAction(r, "wordpress.update", site.Domain, map[string]string{"core": boolString(req.Core), "plugins": joinComma(req.Plugins), "themes": joinComma(req.Themes)}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) wordpressVerify(w http.ResponseWriter, r *http.Request) {
	res, err := s.sites.VerifyWordPress(r.Context(), siteFrom(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) wordpressLogin(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	url, err := s.sites.LoginLink(r.Context(), site)
	s.auditAction(r, "wordpress.login", site.Domain, nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

func (s *Server) wordpressResetPassword(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	user, pw, err := s.sites.ResetWPPassword(r.Context(), site)
	s.auditAction(r, "wordpress.password_reset", site.Domain, map[string]string{"user": user}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"user": user, "password": pw})
}

func (s *Server) wordpressSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Maintenance       *bool `json:"maintenance"`
		PluginAutoUpdates *bool `json:"plugin_auto_updates"`
		HTTPS             bool  `json:"https"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	var err error
	details := map[string]string{}
	if req.Maintenance != nil {
		details["maintenance"] = boolString(*req.Maintenance)
		err = s.sites.SetMaintenance(r.Context(), site, *req.Maintenance)
	}
	if err == nil && req.PluginAutoUpdates != nil {
		details["plugin_auto_updates"] = boolString(*req.PluginAutoUpdates)
		err = s.sites.SetPluginAutoUpdates(r.Context(), site, *req.PluginAutoUpdates)
	}
	if err == nil && req.HTTPS {
		details["https"] = "on"
		if site.SSLState != sites.SSLActive {
			err = fault.Invalid("get a certificate for the site first")
		} else {
			err = s.sites.WordPressToHTTPS(r.Context(), site)
		}
	}
	s.auditAction(r, "wordpress.settings", site.Domain, details, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) wordpressUninstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	job, err := s.sites.UninstallWordPress(r.Context(), site, req.Confirm, sessionFrom(r).User.ID)
	s.auditAction(r, "wordpress.uninstall", site.Domain, nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}
