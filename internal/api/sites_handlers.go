package api

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/usage"
)

// sitesError maps site and job errors onto responses.
func (s *Server) sitesError(w http.ResponseWriter, err error) {
	var inv sites.Invalid
	var ae *agentproto.Error
	switch {
	case errors.Is(err, sites.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, jobs.ErrBusy):
		writeError(w, http.StatusConflict, "busy", err.Error())
	case errors.As(err, &inv):
		writeError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
	case errors.As(err, &ae):
		s.agentError(w, err)
	case isWPError(err):
		writeError(w, http.StatusUnprocessableEntity, "wordpress", err.Error())
	default:
		s.internalError(w, err)
	}
}

type jobResponse struct {
	Job  jobs.Job    `json:"job"`
	Site *sites.Site `json:"site,omitempty"`
}

func (s *Server) stackStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.sites.Stack(r.Context())
	if err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stack": st, "busy": s.jobs.Busy("stack"), "node_versions": stack.NodeMajors(), "default_node": stack.DefaultNode})
}

func (s *Server) stackInstall(w http.ResponseWriter, r *http.Request) {
	var req sites.StackRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	job, err := s.sites.InstallStack(r.Context(), req, sessionFrom(r).User.ID)
	s.auditAction(r, "stack.install", "stack", map[string]string{
		"nginx": boolString(req.Nginx), "mariadb": boolString(req.MariaDB), "postgresql": boolString(req.Postgres), "php": strings.Join(req.PHP, ","),
	}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.jobs.List(r.Context(), limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	slugs, err := s.scopedSlugs(r)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := list[:0]
	for _, j := range list {
		if s.jobVisible(r, j.Target, slugs) {
			j.Log = "" // the list stays small; fetch one job for its log
			out = append(out, j)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": out})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.jobs.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.sitesError(w, err)
		return
	}
	slugs, err := s.scopedSlugs(r)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if !s.jobVisible(r, j.Target, slugs) {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": j})
}

func (s *Server) listSites(w http.ResponseWriter, r *http.Request) {
	list, err := s.sites.List(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	ids, err := s.siteScope(r)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if ids != nil {
		visible := list[:0]
		for _, site := range list {
			if slices.Contains(ids, site.ID) {
				visible = append(visible, site)
			}
		}
		list = visible
	}
	sizes := map[int64]usage.Summary{}
	if s.usage != nil {
		all, err := s.usage.Latest(r.Context())
		if err != nil {
			s.log.Warn("disk usage for the site list", "err", err)
		}
		for _, site := range list {
			if sum, ok := all[site.ID]; ok {
				sizes[site.ID] = sum
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": list, "usage": sizes})
}

// scopedSite loads the site named by {id} if the user may see it (and, with
// change, modify it).
func (s *Server) scopedSite(w http.ResponseWriter, r *http.Request, change bool) (sites.Site, bool) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return sites.Site{}, false
	}
	site, err := s.sites.Get(r.Context(), id)
	if err != nil {
		s.sitesError(w, err)
		return site, false
	}
	if !s.canSeeSite(r, site) {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return site, false
	}
	if change && !s.canChangeSite(r, site) {
		writeError(w, http.StatusForbidden, "forbidden", "Your account can view this site but not change it.")
		return site, false
	}
	return site, true
}

func (s *Server) getSite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.scopedSite(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site": site})
}

func (s *Server) createSite(w http.ResponseWriter, r *http.Request) {
	var req sites.CreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site, job, err := s.sites.Create(r.Context(), req, sessionFrom(r).User.ID)
	target := site.Domain
	if target == "" {
		target = req.Domain
	}
	s.auditAction(r, "site.create", truncateRunes(target, 253), map[string]string{"kind": req.Kind, "php": req.PHP, "www": req.WWW}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job, Site: &site})
}

func (s *Server) updateSite(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.scopedSite(w, r, true)
	if !ok {
		return
	}
	id := cur.ID
	var req sites.UpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site, job, err := s.sites.Update(r.Context(), id, req, sessionFrom(r).User.ID)
	details := map[string]string{
		"php": req.PHP, "www": req.WWW, "aliases": truncateRunes(strings.Join(req.Aliases, " "), 500), "force_https": boolString(req.ForceHTTPS),
	}
	if p := req.PHPSettings; p != nil {
		details["php_settings"] = fmt.Sprintf("memory %d MB, upload %d MB, time %d s, input vars %d, errors shown %t", p.MemoryMB, p.UploadMB, p.MaxExecution, p.MaxInputVars, p.DisplayErrors)
	}
	s.auditAction(r, "site.update", chi.URLParam(r, "id"), details, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job, Site: &site})
}

func (s *Server) deleteSite(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site, _ := s.sites.Get(r.Context(), id)
	job, err := s.sites.Delete(r.Context(), id, req.Confirm, sessionFrom(r).User.ID)
	s.auditAction(r, "site.delete", site.Domain, nil, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) issueCert(w http.ResponseWriter, r *http.Request) {
	site, ok := s.scopedSite(w, r, true)
	if !ok {
		return
	}
	id := site.ID
	job, err := s.sites.IssueCert(r.Context(), id, sessionFrom(r).User.ID)
	s.auditAction(r, "site.ssl_issue", site.Domain, nil, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) uploadCert(w http.ResponseWriter, r *http.Request) {
	site, ok := s.scopedSite(w, r, true)
	if !ok {
		return
	}
	var req sites.CertUpload
	if !decodeJSON(w, r, &req) {
		return
	}
	job, checked, err := s.sites.UploadCert(r.Context(), site.ID, req, sessionFrom(r).User.ID)
	s.auditAction(r, "site.ssl_upload", site.Domain, map[string]string{
		"issuer": checked.Issuer, "covers": strings.Join(checked.Hosts, " "), "untrusted_allowed": boolString(req.AllowUntrusted),
	}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job, "covers": checked.Hosts, "missing": checked.Missing, "expires": checked.NotAfter})
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// isWPError reports a WP-CLI failure (its message is meant for the user).
func isWPError(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), "WP-CLI ")
}

// createStaging makes a staging copy of a live site (owners and admins).
func (s *Server) createStaging(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req sites.StagingRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	live, err := s.sites.Get(r.Context(), id)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	stg, job, err := s.sites.CreateStaging(r.Context(), live, req, sessionFrom(r).User.ID)
	s.auditAction(r, "site.staging", live.Domain, map[string]string{"copy": truncateRunes(firstNonEmpty(stg.Domain, req.Domain), 253)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job, Site: &stg})
}

// pushStaging copies a staging copy over its live site, after a safety
// backup of the live site.
func (s *Server) pushStaging(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req sites.PushRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	stg, err := s.sites.Get(r.Context(), id)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	if stg.StagingOf == 0 {
		writeError(w, http.StatusUnprocessableEntity, "invalid", "This site is not a staging copy.")
		return
	}
	live, err := s.sites.Get(r.Context(), stg.StagingOf)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	safety, err := s.backups.SafetyStep(r.Context(), live, req.DestinationID, "pushing the staging copy to", "push")
	if err != nil {
		s.backupError(w, err)
		return
	}
	job, err := s.sites.PushStaging(r.Context(), stg, req, sessionFrom(r).User.ID, safety)
	s.auditAction(r, "site.staging_push", live.Domain, map[string]string{"from": stg.Domain, "files": boolString(req.Files), "databases": boolString(req.Databases)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// updateRedirects replaces a site's redirects (anyone who may change the
// site's settings).
func (s *Server) updateRedirects(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.scopedSite(w, r, true)
	if !ok {
		return
	}
	var req struct {
		Redirects []agentproto.Redirect `json:"redirects"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site, job, err := s.sites.SetRedirects(r.Context(), cur.ID, req.Redirects, sessionFrom(r).User.ID)
	s.auditAction(r, "site.redirects", cur.Domain, map[string]string{"count": strconv.Itoa(len(req.Redirects))}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job, Site: &site})
}
