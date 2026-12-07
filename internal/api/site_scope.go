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

func (s *Server) siteScope(r *http.Request) ([]int64, error) {
	if isAdmin(r) {
		return nil, nil
	}
	return s.auth.SiteScopes(r.Context(), sessionFrom(r).User.ID)
}

func (s *Server) canSeeSite(r *http.Request, site sites.Site) bool {
	if isAdmin(r) {
		return true
	}
	ids, err := s.siteScope(r)
	return err == nil && slices.Contains(ids, site.ID)
}

func (s *Server) canChangeSite(r *http.Request, site sites.Site) bool {
	return s.canSeeSite(r, site) && sessionFrom(r).User.Role != auth.RoleViewer
}

func (s *Server) withSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := urlID(r, "id")
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		site, err := s.sites.Get(r.Context(), id)
		if err != nil {
			s.fail(w, err)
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

func requireFreshPassword(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r).User.MustChangePassword {
			writeError(w, http.StatusForbidden, "password_change_required", "Choose a new password to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) jobVisible(r *http.Request, target string, slugs map[string]bool) bool {
	if isAdmin(r) {
		return true
	}
	slug, ok := strings.CutPrefix(target, "site:")
	return ok && slugs[slug]
}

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
