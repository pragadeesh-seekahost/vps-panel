package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

const ctxSite ctxKey = 100

func siteFrom(r *http.Request) sites.Site {
	s, _ := r.Context().Value(ctxSite).(sites.Site)
	return s
}

func isAdmin(r *http.Request) bool {
	role := sessionFrom(r).User.Role
	return role == auth.RoleOwner || role == auth.RoleAdmin
}

// siteScope returns nil when the user sees every site, or the IDs of the
// sites a site manager or viewer was given.
func (s *Server) siteScope(r *http.Request) ([]int64, error) {
	if isAdmin(r) {
		return nil, nil
	}
	return s.auth.SiteScopes(r.Context(), sessionFrom(r).User.ID)
}

// canSeeSite reports whether the user may see the site at all.
func (s *Server) canSeeSite(r *http.Request, site sites.Site) bool {
	if isAdmin(r) {
		return true
	}
	ids, err := s.siteScope(r)
	return err == nil && slices.Contains(ids, site.ID)
}

// canChangeSite reports whether the user may change the site: admins, and
// site managers for their own sites. Viewers only look.
func (s *Server) canChangeSite(r *http.Request, site sites.Site) bool {
	return s.canSeeSite(r, site) && sessionFrom(r).User.Role != auth.RoleViewer
}

// withSite loads the site named by {id} for routes about one site. Sites the
// user may not see answer 404; viewers may only read.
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
		if !s.canSeeSite(r, site) {
			writeError(w, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		if !isSafeMethod(r.Method) && !s.canChangeSite(r, site) {
			writeError(w, http.StatusForbidden, "forbidden", "Your account can view this site but not change it.")
			return
		}
		if site.State == sites.StateDeleting || site.State == sites.StateCreating {
			writeError(w, http.StatusConflict, "busy", "The site is being set up or deleted.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxSite, site)))
	})
}

// requireFreshPassword blocks accounts that still have a temporary password.
func requireFreshPassword(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r).User.MustChangePassword {
			writeError(w, http.StatusForbidden, "password_change_required", "Choose a new password to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// jobVisible reports whether a scoped user may see a job (only jobs about
// their own sites).
func (s *Server) jobVisible(r *http.Request, target string, slugs map[string]bool) bool {
	if isAdmin(r) {
		return true
	}
	slug, ok := strings.CutPrefix(target, "site:")
	return ok && slugs[slug]
}

// scopedSlugs returns the slugs of the sites a scoped user may see.
func (s *Server) scopedSlugs(r *http.Request) (map[string]bool, error) {
	ids, err := s.siteScope(r)
	if err != nil || ids == nil {
		return nil, err
	}
	all, err := s.sites.List(r.Context())
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, site := range all {
		if slices.Contains(ids, site.ID) {
			out[site.Slug] = true
		}
	}
	return out, nil
}
