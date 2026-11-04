package api

import (
	"context"
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

const ctxSite ctxKey = 100

func siteFrom(r *http.Request) sites.Site {
	s, _ := r.Context().Value(ctxSite).(sites.Site)
	return s
}

// canManageSite reports whether the signed-in user may change the site.
func (s *Server) canManageSite(r *http.Request, site sites.Site) bool {
	switch sessionFrom(r).User.Role {
	case auth.RoleOwner, auth.RoleAdmin:
		return true
	}
	return false
}

// withSite loads the site named by {id} for routes about one site, after
// checking the user may manage it. Sites the user may not see answer 404.
func (s *Server) withSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		site, err := s.sites.Get(r.Context(), id)
		if err != nil {
			s.sitesError(w, err)
			return
		}
		if !s.canManageSite(r, site) {
			writeError(w, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		if site.State == sites.StateDeleting || site.State == sites.StateCreating {
			writeError(w, http.StatusConflict, "busy", "The site is being set up or deleted.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxSite, site)))
	})
}
