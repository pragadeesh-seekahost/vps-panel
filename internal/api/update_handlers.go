package api

import (
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
)

func (s *Server) updateInfo(w http.ResponseWriter, r *http.Request) {
	var info agentproto.UpdateInfo
	if err := s.agent.Call(r.Context(), agentproto.OpUpdateStatus, nil, &info); err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// updateAction runs an update op and audits it.
func (s *Server) updateAction(op, action string, params any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionFrom(r)
		var info agentproto.UpdateInfo
		err := s.agent.Call(r.Context(), op, params, &info)
		entry := audit.Entry{ActorID: sess.User.ID, Actor: sess.User.Email, IP: clientIP(r), UserAgent: r.UserAgent(), Action: action, Result: audit.ResultOK}
		if err != nil {
			entry.Result = audit.ResultFailed
			s.audit.MustRecord(r.Context(), entry)
			s.agentError(w, err)
			return
		}
		s.audit.MustRecord(r.Context(), entry)
		writeJSON(w, http.StatusOK, info)
	}
}

func (s *Server) updatePolicy(w http.ResponseWriter, r *http.Request) {
	var p agentproto.UpdatePolicy
	if !decodeJSON(w, r, &p) {
		return
	}
	sess := sessionFrom(r)
	var info agentproto.UpdateInfo
	err := s.agent.Call(r.Context(), agentproto.OpUpdateSetPolicy, p, &info)
	entry := audit.Entry{ActorID: sess.User.ID, Actor: sess.User.Email, IP: clientIP(r), UserAgent: r.UserAgent(), Action: "update.policy",
		Result: audit.ResultOK, Details: map[string]string{"channel": p.Channel, "window": p.Window, "pin": p.Pin, "auto": boolString(p.Auto)}}
	if err != nil {
		entry.Result = audit.ResultFailed
		s.audit.MustRecord(r.Context(), entry)
		s.agentError(w, err)
		return
	}
	s.audit.MustRecord(r.Context(), entry)
	writeJSON(w, http.StatusOK, info)
}

func boolString(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
