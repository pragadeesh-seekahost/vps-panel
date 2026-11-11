package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

// configProblem is a ConfigProblem with a sentence for people.
type configProblem struct {
	agentproto.ConfigProblem
	Text string `json:"text"`
}

func describe(ps []agentproto.ConfigProblem) []configProblem {
	out := make([]configProblem, len(ps))
	for i, p := range ps {
		out[i] = configProblem{ConfigProblem: p, Text: sites.DescribeProblem(p)}
	}
	return out
}

// checkSite compares a site's configuration on the server with its settings.
func (s *Server) checkSite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.scopedSite(w, r, true)
	if !ok {
		return
	}
	res, err := s.sites.CheckSite(r.Context(), site)
	if err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"problems": describe(res.Problems)})
}

// repairSite puts the site's configuration, cron jobs and SSH access back.
func (s *Server) repairSite(w http.ResponseWriter, r *http.Request) {
	site, ok := s.scopedSite(w, r, true)
	if !ok {
		return
	}
	job, err := s.sites.RepairSite(r.Context(), site.ID, sessionFrom(r).User.ID)
	s.auditAction(r, "site.repair", chi.URLParam(r, "id"), nil, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

type siteProblems struct {
	ID       int64           `json:"id"`
	Domain   string          `json:"domain"`
	Problems []configProblem `json:"problems"`
}

// repairStatus checks every site and reports the last repair of everything.
func (s *Server) repairStatus(w http.ResponseWriter, r *http.Request) {
	list, err := s.sites.List(r.Context())
	if err != nil {
		s.sitesError(w, err)
		return
	}
	out := []siteProblems{}
	for _, site := range list {
		if site.State == sites.StateCreating || site.State == sites.StateDeleting || s.jobs.Busy("site:"+site.Slug) {
			continue
		}
		res, err := s.sites.CheckSite(r.Context(), site)
		if err != nil {
			s.agentError(w, err)
			return
		}
		if len(res.Problems) > 0 {
			out = append(out, siteProblems{ID: site.ID, Domain: site.Display, Problems: describe(res.Problems)})
		}
	}
	var last *jobs.Job
	if recent, err := s.jobs.ListKind(r.Context(), "repair.all", 1); err == nil && len(recent) > 0 {
		last = &recent[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": out, "busy": s.jobs.Busy(sites.RepairAllTarget), "last": last})
}

// repairAll puts the server-wide settings and every site back.
func (s *Server) repairAll(w http.ResponseWriter, r *http.Request) {
	job, err := s.sites.RepairAll(r.Context(), sessionFrom(r).User.ID, "", nil)
	s.auditAction(r, "repair.all", "server", map[string]string{"job": job.ID, "sites": strconv.Itoa(len(job.Steps) - 2)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}
