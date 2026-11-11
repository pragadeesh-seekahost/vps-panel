package api

import (
	"fmt"
	"net/http"
	"strings"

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
		if op == agentproto.OpUpdateApply && s.jobs != nil {
			// Installing restarts the panel, which would cut a running
			// backup, restore or install off half-way.
			running, err := s.jobs.RunningNow(r.Context())
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal", "could not check the running tasks")
				return
			}
			if len(running) > 0 {
				titles := make([]string, len(running))
				for i, j := range running {
					titles[i] = j.Title
				}
				writeError(w, http.StatusConflict, "busy", fmt.Sprintf("Wait for the running tasks to finish first; the update restarts the panel. Running: %s.", strings.Join(titles, "; ")))
				return
			}
		}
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
