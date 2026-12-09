package api

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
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

var agentStatus = map[string]int{
	agentproto.CodeInvalidParams:  http.StatusBadRequest,
	agentproto.CodeInvalidRequest: http.StatusBadRequest,
	agentproto.CodeForbidden:      http.StatusForbidden,
	agentproto.CodeNotFound:       http.StatusNotFound,
	agentproto.CodeTimeout:        http.StatusGatewayTimeout,
	agentproto.CodeConflict:       http.StatusConflict,
	agentproto.CodeTooLarge:       http.StatusRequestEntityTooLarge,
	agentproto.CodeUnsupported:    http.StatusNotImplemented,
	agentproto.CodeNoSpace:        http.StatusInsufficientStorage,
}

var authErrors = []struct {
	err    error
	status int
	code   string
}{
	{auth.ErrInvalidEmail, http.StatusUnprocessableEntity, "invalid_email"},
	{auth.ErrInvalidCredentials, http.StatusUnauthorized, "invalid"},
	{auth.ErrInvalidCode, http.StatusUnauthorized, "invalid"},
	{auth.ErrInvalidClaimToken, http.StatusUnauthorized, "invalid"},
	{auth.ErrBadRecoveryCode, http.StatusUnauthorized, "invalid"},
	{auth.ErrWrongPassword, http.StatusUnauthorized, "invalid"},
	{auth.ErrInvalidRootPassword, http.StatusUnauthorized, "invalid"},
	{auth.ErrTicketExpired, http.StatusUnauthorized, "expired"},
	{auth.ErrChallengeExpired, http.StatusUnauthorized, "expired"},
	{auth.ErrSessionInvalid, http.StatusUnauthorized, "expired"},
	{auth.ErrAlreadyClaimed, http.StatusConflict, "conflict"},
	{auth.ErrTOTPAlreadyEnabled, http.StatusConflict, "conflict"},
	{auth.ErrUserExists, http.StatusConflict, "conflict"},
	{auth.ErrRootPasswordUnavailable, http.StatusConflict, "unavailable"},
	{auth.ErrNotFound, http.StatusNotFound, "not_found"},
	{auth.ErrCannotManage, http.StatusForbidden, "forbidden"},
	{auth.ErrInvalidRole, http.StatusUnprocessableEntity, "invalid"},
	{auth.ErrNeedSites, http.StatusUnprocessableEntity, "invalid"},
	{auth.ErrUnknownSite, http.StatusUnprocessableEntity, "invalid"},
	{auth.ErrTooManyUsers, http.StatusUnprocessableEntity, "invalid"},
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var (
		inv  fault.Invalid
		ae   *agentproto.Error
		rl   *auth.ErrRateLimited
		weak *auth.ErrWeakPassword
		wp   *sites.WPError
	)
	switch {
	case errors.Is(err, fault.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, jobs.ErrBusy):
		writeError(w, http.StatusConflict, "busy", err.Error())
	case errors.As(err, &inv):
		writeError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
	case errors.As(err, &ae):
		writeError(w, cmp.Or(agentStatus[ae.Code], http.StatusInternalServerError), ae.Code, ae.Message)
	case errors.Is(err, agentclient.ErrUnavailable):
		s.log.Error("agent call failed", "err", err)
		writeError(w, http.StatusBadGateway, "agent_unavailable", agentclient.ErrUnavailable.Error())
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
	case errors.As(err, &weak):
		writeError(w, http.StatusUnprocessableEntity, "weak_password", err.Error())
	case errors.As(err, &wp):
		writeError(w, http.StatusUnprocessableEntity, "wordpress", err.Error())
	case store.IsMissingParent(err):
		writeError(w, http.StatusNotFound, "not_found", "Something this change refers to was deleted a moment ago, perhaps by another person. Reload the page and try again.")
	case store.IsDiskFull(err):
		s.log.Error("disk full", "err", err)
		writeError(w, http.StatusInsufficientStorage, "disk_full", "The server's disk is full. Free some space, for example by deleting old backups or logs, then try again.")
	default:
		for _, e := range authErrors {
			if errors.Is(err, e.err) {
				writeError(w, e.status, e.code, err.Error())
				return
			}
		}
		s.log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
	}
}
