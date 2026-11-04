package api

import (
	"net/http"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.auth.ListUsers(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

type userRequest struct {
	Email   string  `json:"email"`
	Role    string  `json:"role"`
	SiteIDs []int64 `json:"site_ids"`
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req userRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	u, pw, err := s.auth.CreateUser(r.Context(), sessionFrom(r), req.Email, req.Role, req.SiteIDs, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "password": pw})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req userRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.auth.UpdateUser(r.Context(), sessionFrom(r), id, req.Role, req.SiteIDs, metaFrom(r)); err != nil {
		s.authError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	if err := s.auth.DeleteUser(r.Context(), sessionFrom(r), id, metaFrom(r)); err != nil {
		s.authError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	pw, err := s.auth.ResetUserPassword(r.Context(), sessionFrom(r), id, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": pw})
}

func (s *Server) resetUserTOTP(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	if err := s.auth.ResetUserTOTP(r.Context(), sessionFrom(r), id, metaFrom(r)); err != nil {
		s.authError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
