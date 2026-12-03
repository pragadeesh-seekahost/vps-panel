package api

import (
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/usage"
)

// UsageSite is what the disk usage service needs of a site.
func UsageSite(s sites.Site) usage.Site {
	return usage.Site{ID: s.ID, Slug: s.Slug, Domain: s.Domain}
}

// siteUsage reports the disk space a site last took, and its history.
func (s *Server) siteUsage(w http.ResponseWriter, r *http.Request) {
	if s.usage == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Disk usage is not available.")
		return
	}
	site := siteFrom(r)
	rep, err := s.usage.Report(r.Context(), site.ID)
	if err != nil {
		s.log.Error("disk usage", "site", site.Domain, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "The disk usage could not be read.")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// siteUsageMeasure measures a site now, as a job.
func (s *Server) siteUsageMeasure(w http.ResponseWriter, r *http.Request) {
	if s.usage == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Disk usage is not available.")
		return
	}
	site := siteFrom(r)
	job, err := s.usage.StartMeasure(r.Context(), UsageSite(site), sessionFrom(r).User.ID)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}
