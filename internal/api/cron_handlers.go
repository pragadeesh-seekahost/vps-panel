package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/cron"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func cronID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "cid"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) listCron(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.sites.CronJobs(r.Context(), siteFrom(r))
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func cronAudit(req sites.CronRequest) map[string]string {
	return map[string]string{"schedule": req.Schedule, "command": truncateRunes(req.Command, 300), "enabled": boolString(req.Enabled)}
}

func (s *Server) addCron(w http.ResponseWriter, r *http.Request) {
	var req sites.CronRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	id, err := s.sites.AddCronJob(r.Context(), site, req)
	d := cronAudit(req)
	d["site"] = site.Domain
	s.auditAction(r, "cron.add", strconv.FormatInt(id, 10), d, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) updateCron(w http.ResponseWriter, r *http.Request) {
	id, ok := cronID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req sites.CronRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	err := s.sites.UpdateCronJob(r.Context(), site, id, req)
	d := cronAudit(req)
	d["site"] = site.Domain
	s.auditAction(r, "cron.update", strconv.FormatInt(id, 10), d, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteCron(w http.ResponseWriter, r *http.Request) {
	id, ok := cronID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	site := siteFrom(r)
	err := s.sites.DeleteCronJob(r.Context(), site, id)
	s.auditAction(r, "cron.delete", strconv.FormatInt(id, 10), map[string]string{"site": site.Domain}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) runCron(w http.ResponseWriter, r *http.Request) {
	id, ok := cronID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	site := siteFrom(r)
	res, err := s.sites.RunCronJob(r.Context(), site, id)
	s.auditAction(r, "cron.run", strconv.FormatInt(id, 10), map[string]string{"site": site.Domain, "exit": strconv.Itoa(res.ExitCode)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) cronLog(w http.ResponseWriter, r *http.Request) {
	id, ok := cronID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	res, err := s.sites.CronLog(r.Context(), siteFrom(r), id)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// cronPreview describes a schedule as the person types it.
func (s *Server) cronPreview(w http.ResponseWriter, r *http.Request) {
	sc, err := cron.Parse(r.URL.Query().Get("schedule"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	var next []string
	t := time.Now()
	for range 3 {
		t = sc.Next(t)
		if t.IsZero() {
			break
		}
		next = append(next, t.UTC().Format("2006-01-02T15:04:05Z"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "description": sc.Describe(), "next": next})
}
