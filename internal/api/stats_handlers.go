package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stats"
)

// StatsSite is what the stats collector needs of a site.
func StatsSite(s sites.Site) stats.Site {
	return stats.Site{ID: s.ID, Slug: s.Slug, Domain: s.Domain, Aliases: s.Aliases}
}

// siteStats reports a site's visitor stats over ?range= (today, 7d, 30d or
// 12m), after reading what its log gained since the last collection.
func (s *Server) siteStats(w http.ResponseWriter, r *http.Request) {
	if s.stats == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Visitor stats are not available.")
		return
	}
	site := siteFrom(r)
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = stats.RangeToday
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	if err := s.stats.Collect(ctx, StatsSite(site)); err != nil {
		s.log.Debug("visitor stats: read on request", "site", site.Domain, "err", err)
	}
	cancel()
	rep, err := s.stats.Report(r.Context(), site.ID, rng)
	if errors.Is(err, stats.ErrRange) {
		writeError(w, http.StatusUnprocessableEntity, "invalid", "The range is today, 7d, 30d or 12m.")
		return
	}
	if err != nil {
		s.log.Error("visitor stats", "site", site.Domain, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "The stats could not be read.")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
