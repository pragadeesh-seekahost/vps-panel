package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

func (s *Server) auditAction(r *http.Request, action, target string, details map[string]string, err error) {
	sess := sessionFrom(r)
	e := audit.Entry{ActorID: sess.User.ID, Actor: sess.User.Email, IP: clientIP(r), UserAgent: r.UserAgent(),
		Action: action, Target: target, Details: details, Result: audit.ResultOK}
	if err != nil {
		e.Result = audit.ResultFailed
	}
	s.audit.MustRecord(r.Context(), e)
}

func (s *Server) alertsSummary(w http.ResponseWriter, r *http.Request) {
	active, err := s.alerts.Events(r.Context(), true, 100)
	if err != nil {
		s.fail(w, err)
		return
	}
	recent, err := s.alerts.Events(r.Context(), false, 50)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"active": active, "recent": recent})
}

func (s *Server) alertRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.alerts.Rules(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) updateAlertRule(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req struct {
		Enabled    bool    `json:"enabled"`
		Threshold  float64 `json:"threshold"`
		ForSeconds int     `json:"for_seconds"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	rule, err := s.alerts.UpdateRule(r.Context(), id, req.Enabled, req.Threshold, req.ForSeconds)
	s.auditAction(r, "alert.rule_update", chi.URLParam(r, "id"), map[string]string{
		"enabled": boolString(req.Enabled), "threshold": strconv.FormatFloat(req.Threshold, 'f', -1, 64), "for_seconds": strconv.Itoa(req.ForSeconds),
	}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) listNotifiers(w http.ResponseWriter, r *http.Request) {
	list, err := s.alerts.Notifiers(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifiers": list})
}

func (s *Server) addNotifier(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind   string               `json:"kind"`
		Name   string               `json:"name"`
		Config alerts.ChannelConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	n, err := s.alerts.AddNotifier(r.Context(), req.Kind, req.Name, req.Config)
	s.auditAction(r, "alert.channel_add", req.Kind, map[string]string{"name": req.Name}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) updateNotifier(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.alerts.SetNotifierEnabled(r.Context(), id, req.Enabled)
	s.auditAction(r, "alert.channel_update", chi.URLParam(r, "id"), map[string]string{"enabled": boolString(req.Enabled)}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteNotifier(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	err := s.alerts.DeleteNotifier(r.Context(), id)
	s.auditAction(r, "alert.channel_delete", chi.URLParam(r, "id"), nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) testNotifier(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	err := s.alerts.TestNotifier(r.Context(), id)
	s.auditAction(r, "alert.channel_test", chi.URLParam(r, "id"), nil, err)
	switch {
	case errors.Is(err, fault.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
	case err != nil:
		writeError(w, http.StatusBadGateway, "delivery_failed", "Could not send: "+err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
