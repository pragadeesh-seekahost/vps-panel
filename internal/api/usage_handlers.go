package api

import (
	"net/http"
)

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

func (s *Server) siteUsageMeasure(w http.ResponseWriter, r *http.Request) {
	if s.usage == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Disk usage is not available.")
		return
	}
	site := siteFrom(r)
	job, err := s.usage.StartMeasure(r.Context(), site, sessionFrom(r).User.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}
