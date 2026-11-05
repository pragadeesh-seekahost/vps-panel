package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "malformed request body")
		return false
	}
	return true
}

// authError maps auth package errors onto HTTP responses.
func (s *Server) authError(w http.ResponseWriter, err error) {
	var rl *auth.ErrRateLimited
	var weak *auth.ErrWeakPassword
	switch {
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
	case errors.As(err, &weak):
		writeError(w, http.StatusUnprocessableEntity, "weak_password", err.Error())
	case errors.Is(err, auth.ErrInvalidEmail):
		writeError(w, http.StatusUnprocessableEntity, "invalid_email", err.Error())
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrInvalidCode),
		errors.Is(err, auth.ErrInvalidClaimToken), errors.Is(err, auth.ErrBadRecoveryCode),
		errors.Is(err, auth.ErrWrongPassword), errors.Is(err, auth.ErrInvalidRootPassword):
		writeError(w, http.StatusUnauthorized, "invalid", err.Error())
	case errors.Is(err, auth.ErrTicketExpired), errors.Is(err, auth.ErrChallengeExpired), errors.Is(err, auth.ErrSessionInvalid):
		writeError(w, http.StatusUnauthorized, "expired", err.Error())
	case errors.Is(err, auth.ErrAlreadyClaimed), errors.Is(err, auth.ErrTOTPAlreadyEnabled):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, auth.ErrRootPasswordUnavailable):
		writeError(w, http.StatusConflict, "unavailable", err.Error())
	case errors.Is(err, auth.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, auth.ErrCannotManage):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, auth.ErrUserExists):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, auth.ErrInvalidRole), errors.Is(err, auth.ErrNeedSites), errors.Is(err, auth.ErrUnknownSite), errors.Is(err, auth.ErrTooManyUsers):
		writeError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
	default:
		s.internalError(w, err)
	}
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	s.log.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
}

// ------------------------------------------------------------ bootstrap

type statusResponse struct {
	Claimed bool `json:"claimed"`
	// RootPasswordClaim is true while unclaimed when root's password can be
	// used instead of the claim code.
	RootPasswordClaim bool `json:"root_password_claim"`
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	claimed, err := s.auth.IsClaimed(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	resp := statusResponse{Claimed: claimed}
	if !claimed {
		resp.RootPasswordClaim = s.auth.RootPasswordClaimAvailable(r.Context())
	}
	writeJSON(w, http.StatusOK, resp)
}

// ------------------------------------------------------------ claim

func (s *Server) claimStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code         string `json:"code"`
		RootPassword string `json:"root_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	start, err := s.auth.StartClaim(r.Context(), auth.ClaimProof{Code: req.Code, RootPassword: req.RootPassword}, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, start)
}

type signedIn struct {
	User          auth.User `json:"user"`
	CSRFToken     string    `json:"csrf_token"`
	RecoveryCodes []string  `json:"recovery_codes,omitempty"`
}

func (s *Server) claimComplete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ticket   string `json:"ticket"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	done, err := s.auth.CompleteClaim(r.Context(), req.Ticket, req.Email, req.Password, req.Code, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	setSessionCookie(w, done.SessionToken, done.Session.ExpiresAt)
	writeJSON(w, http.StatusOK, signedIn{User: done.Session.User, CSRFToken: done.Session.CSRFToken, RecoveryCodes: done.RecoveryCodes})
}

// ------------------------------------------------------------ sign-in

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.auth.Login(r.Context(), req.Email, req.Password, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	if res.Challenge != "" {
		writeJSON(w, http.StatusOK, map[string]any{"mfa_required": true, "challenge": res.Challenge})
		return
	}
	setSessionCookie(w, res.SessionToken, res.Session.ExpiresAt)
	writeJSON(w, http.StatusOK, signedIn{User: res.Session.User, CSRFToken: res.Session.CSRFToken})
}

func (s *Server) mfa(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Challenge    string `json:"challenge"`
		Code         string `json:"code"`
		RecoveryCode string `json:"recovery_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	token, sess, err := s.auth.VerifyMFA(r.Context(), req.Challenge, req.Code, req.RecoveryCode, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	setSessionCookie(w, token, sess.ExpiresAt)
	writeJSON(w, http.StatusOK, signedIn{User: sess.User, CSRFToken: sess.CSRFToken})
}

type meResponse struct {
	User              auth.User `json:"user"`
	CSRFToken         string    `json:"csrf_token"`
	RecoveryCodesLeft int       `json:"recovery_codes_left"`
	SessionID         string    `json:"session_id"`
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	left, err := s.auth.RecoveryCodesLeft(r.Context(), sess.User.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meResponse{User: sess.User, CSRFToken: sess.CSRFToken, RecoveryCodesLeft: left, SessionID: sess.PublicID})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	token, _ := r.Context().Value(ctxToken).(string)
	s.pmaForget(r.Context(), sessionFrom(r).PublicID)
	if err := s.auth.Logout(r.Context(), token, sessionFrom(r), metaFrom(r)); err != nil {
		s.internalError(w, err)
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------------ account

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	list, err := s.auth.ListSessions(r.Context(), sessionFrom(r).User.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list, "current": sessionFrom(r).PublicID})
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.RevokeSession(r.Context(), sessionFrom(r), chi.URLParam(r, "id"), metaFrom(r)); err != nil {
		s.authError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.auth.ChangePassword(r.Context(), sessionFrom(r), req.Current, req.New, metaFrom(r)); err != nil {
		s.authError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) regenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	codes, err := s.auth.RegenerateRecoveryCodes(r.Context(), sessionFrom(r), req.Password, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (s *Server) totpSetup(w http.ResponseWriter, r *http.Request) {
	setup, err := s.auth.StartTOTPEnrollment(r.Context(), sessionFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, setup)
}

func (s *Server) totpConfirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ticket string `json:"ticket"`
		Code   string `json:"code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	codes, err := s.auth.ConfirmTOTPEnrollment(r.Context(), sessionFrom(r), req.Ticket, req.Code, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

// ------------------------------------------------------------ audit

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	entries, err := s.audit.List(r.Context(), before, limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) verifyAudit(w http.ResponseWriter, r *http.Request) {
	res, err := s.audit.Verify(r.Context())
	if err != nil {
		s.internalError(w, fmt.Errorf("verify audit: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, res)
}
