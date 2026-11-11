package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	writeJSON(w, status, b)
}

// agentError maps an agent failure onto an HTTP response.
func (s *Server) agentError(w http.ResponseWriter, err error) {
	var ae *agentproto.Error
	if !errors.As(err, &ae) {
		s.log.Error("agent call failed", "err", err)
		writeError(w, http.StatusBadGateway, "agent_unavailable", "the panel agent is not responding")
		return
	}
	status := http.StatusInternalServerError
	switch ae.Code {
	case agentproto.CodeInvalidParams, agentproto.CodeInvalidRequest:
		status = http.StatusBadRequest
	case agentproto.CodeForbidden:
		status = http.StatusForbidden
	case agentproto.CodeNotFound:
		status = http.StatusNotFound
	case agentproto.CodeTimeout:
		status = http.StatusGatewayTimeout
	case agentproto.CodeConflict:
		status = http.StatusConflict
	case agentproto.CodeTooLarge:
		status = http.StatusRequestEntityTooLarge
	case agentproto.CodeUnsupported:
		status = http.StatusNotImplemented
	case agentproto.CodeNoSpace:
		status = http.StatusInsufficientStorage
	}
	writeError(w, status, ae.Code, ae.Message)
}
