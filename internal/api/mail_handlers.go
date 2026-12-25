package api

import (
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/relay"
)

func (s *Server) mailStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.mail.Status(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) mailTurnOn(w http.ResponseWriter, r *http.Request) {
	var req relay.Settings
	if !decodeJSON(w, r, &req) {
		return
	}
	job, err := s.mail.TurnOn(r.Context(), sessionFrom(r).User.ID, req)
	s.auditAction(r, "mail.on", req.Host, map[string]string{"username": req.Username, "from": req.From}, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) mailTurnOff(w http.ResponseWriter, r *http.Request) {
	err := s.mail.TurnOff(r.Context())
	s.auditAction(r, "mail.off", "", nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mailLog(w http.ResponseWriter, r *http.Request) {
	l, err := s.mail.Log(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) mailTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string `json:"to"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.mail.Test(r.Context(), req.To)
	s.auditAction(r, "mail.test", req.To, nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mailRetry(w http.ResponseWriter, r *http.Request) {
	err := s.mail.Retry(r.Context())
	s.auditAction(r, "mail.retry", "", nil, err)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
