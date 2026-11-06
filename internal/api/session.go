package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
)

// The __Host- prefix makes browsers require Secure, Path=/ and no Domain,
// so the cookie cannot be set or overridden by another origin.
const sessionCookie = "__Host-skp_session"

type ctxKey int

const (
	ctxSession ctxKey = iota
	ctxToken
)

func sessionFrom(r *http.Request) auth.Session {
	s, _ := r.Context().Value(ctxSession).(auth.Session)
	return s
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func metaFrom(r *http.Request) auth.Meta {
	return auth.Meta{IP: clientIP(r), UserAgent: r.UserAgent()}
}

func setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: expires,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func isSafeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOrigin rejects cross-site state-changing requests before any handler
// runs: the Origin (when sent) must match the Host, and bodies must be JSON,
// which a cross-site HTML form cannot send without a CORS preflight.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "bad_origin", "cross-site request refused")
				return
			}
		} else if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			writeError(w, http.StatusForbidden, "bad_origin", "cross-site request refused")
			return
		}
		if r.ContentLength != 0 {
			ct := r.Header.Get("Content-Type")
			// Uploads send raw bytes; application/octet-stream also needs a
			// CORS preflight, so the same protection holds.
			if r.Method == http.MethodPost && isUploadPath(r.URL.Path) && ct == "application/octet-stream" {
				next.ServeHTTP(w, r)
				return
			}
			if ct != "application/json" && !hasPrefix(ct, "application/json;") {
				writeError(w, http.StatusUnsupportedMediaType, "bad_content_type", "send JSON")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func hasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }

var errNoSession = errors.New("no session cookie")

// authenticate resolves the session cookie.
func (s *Server) authenticate(r *http.Request) (auth.Session, string, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return auth.Session{}, "", errNoSession
	}
	sess, err := s.auth.Authenticate(r.Context(), c.Value)
	return sess, c.Value, err
}

// requireSession resolves the session cookie and, for state-changing
// requests, checks the per-session CSRF token header.
func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, token, err := s.authenticate(r)
		if errors.Is(err, errNoSession) {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Please sign in.")
			return
		}
		if errors.Is(err, auth.ErrSessionInvalid) {
			clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", err.Error())
			return
		}
		if err != nil {
			s.internalError(w, err)
			return
		}
		if !isSafeMethod(r.Method) {
			got := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRFToken)) != 1 {
				writeError(w, http.StatusForbidden, "bad_csrf", "Your page is out of date. Reload and try again.")
				return
			}
		}
		ctx := context.WithValue(r.Context(), ctxSession, sess)
		ctx = context.WithValue(ctx, ctxToken, token)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireTOTP blocks owners and admins who have no authenticator yet (only
// possible after a CLI reset) from everything but enrolling one.
func requireTOTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := sessionFrom(r).User
		if !u.TOTPEnabled && (u.Role == auth.RoleOwner || u.Role == auth.RoleAdmin) {
			writeError(w, http.StatusForbidden, "totp_required", "Set up two-step login to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !slices.Contains(roles, sessionFrom(r).User.Role) {
				writeError(w, http.StatusForbidden, "forbidden", "You don't have permission to do that.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireConfirmed guards sensitive actions: the password must have been
// entered (or the user signed in) within auth.ConfirmWindow. The UI asks
// for the password and repeats the request.
func (s *Server) requireConfirmed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.Confirmed(sessionFrom(r)) {
			writeError(w, http.StatusForbidden, "confirm_required", "Enter your password to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// confirmPassword unlocks sensitive actions for a few minutes.
func (s *Server) confirmPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	until, err := s.auth.ConfirmPassword(r.Context(), sessionFrom(r), req.Password, metaFrom(r))
	if err != nil {
		s.authError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"confirmed_until": until})
}
