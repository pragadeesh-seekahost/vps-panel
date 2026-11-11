package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Terminals: the browser speaks WebSocket to the panel, the panel relays
// to the agent, which runs the shell. Binary messages carry keystrokes and
// screen output; text messages carry control:
//
//	browser → panel: {"type":"resize","cols":120,"rows":32}
//	panel → browser: {"type":"exit","code":0}, {"type":"error","message":"…"},
//	                 {"type":"closed","reason":"idle"}
const (
	termIdle    = 30 * time.Minute // close after this long without a keystroke
	maxTerminal = 20               // open terminals on the whole panel
)

type interactiveAgent interface {
	Interactive(ctx context.Context, op string, params any) (io.ReadWriteCloser, error)
}

type termControl struct {
	Type    string `json:"type"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	Code    *int   `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// terminalSite opens a shell as the website's user.
func (s *Server) terminalSite(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	if !s.canChangeSite(r, site) {
		writeError(w, http.StatusForbidden, "forbidden", "Your account can view this site but not change it.")
		return
	}
	s.runTerminal(w, r, agentproto.OpTerminalSite, site.Slug, site.Domain, func(r *http.Request) bool { return s.canChangeSite(r, site) })
}

// terminalRoot opens a root shell (owners and admins, password confirmed).
func (s *Server) terminalRoot(w http.ResponseWriter, r *http.Request) {
	s.runTerminal(w, r, agentproto.OpTerminalRoot, "", "server", isAdmin)
}

// termRecheck is how often an open terminal checks that its session is
// still valid and still allowed to use it.
var termRecheck = 30 * time.Second

// stillAllowed re-reads the session behind r: a terminal ends when the
// person signs out, the session is revoked or expires, or their role or
// site access no longer allows it.
func (s *Server) stillAllowed(r *http.Request, allowed func(*http.Request) bool) bool {
	token, _ := r.Context().Value(ctxToken).(string)
	sess, err := s.auth.Authenticate(r.Context(), token)
	if err != nil {
		return false
	}
	return allowed(r.WithContext(context.WithValue(r.Context(), ctxSession, sess)))
}

// terminalReady lets the UI ask for the password before opening a root
// terminal (a WebSocket cannot show the confirmation dialog itself).
func (s *Server) terminalReady(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) runTerminal(w http.ResponseWriter, r *http.Request, op, slug, target string, allowed func(*http.Request) bool) {
	ia, ok := s.agent.(interactiveAgent)
	if !ok {
		writeError(w, http.StatusNotImplemented, "unavailable", "Terminals are not available.")
		return
	}
	cols, _ := strconv.Atoi(r.URL.Query().Get("cols"))
	rows, _ := strconv.Atoi(r.URL.Query().Get("rows"))
	if agentproto.ValidSize(cols, rows) != nil {
		cols, rows = 100, 30
	}
	select {
	case s.terms <- struct{}{}:
		defer func() { <-s.terms }()
	default:
		writeError(w, http.StatusTooManyRequests, "busy", "Too many terminals are open. Close one and try again.")
		return
	}
	streaming(w)
	// Accept checks that the page asking is the panel itself (Origin).
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 << 10)
	ctx := r.Context()

	sendCtl := func(c termControl) {
		b, _ := json.Marshal(c)
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_ = ws.Write(wctx, websocket.MessageText, b)
	}

	sess, err := ia.Interactive(ctx, op, agentproto.TerminalParams{Slug: slug, Cols: cols, Rows: rows})
	s.auditAction(r, "terminal.open", target, nil, err)
	if err != nil {
		msg := "The terminal could not start."
		var ae *agentproto.Error
		if errors.As(err, &ae) {
			msg = ae.Message
		}
		sendCtl(termControl{Type: "error", Message: msg})
		_ = ws.Close(websocket.StatusNormalClosure, "")
		return
	}
	defer sess.Close()
	start := time.Now()
	exitCode := -1

	// Shell → browser.
	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		for {
			typ, p, err := agentproto.ReadTermFrame(sess)
			if err != nil {
				return
			}
			switch typ {
			case agentproto.TermData:
				wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				err = ws.Write(wctx, websocket.MessageBinary, p)
				cancel()
				if err != nil {
					return
				}
			case agentproto.TermExit:
				if len(p) == 4 {
					exitCode = int(int32(uint32(p[0])<<24 | uint32(p[1])<<16 | uint32(p[2])<<8 | uint32(p[3])))
				}
				code := exitCode
				sendCtl(termControl{Type: "exit", Code: &code})
				return
			}
		}
	}()

	// Browser → shell. A read waits at most termIdle for a keystroke.
	reason := ""
	readLoop := func() {
		for {
			rctx, cancel := context.WithTimeout(ctx, termIdle)
			typ, data, err := ws.Read(rctx)
			cancel()
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
					reason = "idle"
				}
				return
			}
			if typ == websocket.MessageBinary {
				if agentproto.WriteTermFrame(sess, agentproto.TermData, data) != nil {
					return
				}
				continue
			}
			var c termControl
			if json.Unmarshal(data, &c) == nil && c.Type == "resize" && agentproto.ValidSize(c.Cols, c.Rows) == nil {
				if agentproto.WriteTermFrame(sess, agentproto.TermResize, agentproto.ResizePayload(c.Cols, c.Rows)) != nil {
					return
				}
			}
		}
	}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		readLoop()
	}()
	recheck := time.NewTicker(termRecheck)
	defer recheck.Stop()
	revoked := false
wait:
	for {
		select {
		case <-agentDone:
			break wait
		case <-readDone:
			if reason == "idle" {
				sendCtl(termControl{Type: "closed", Reason: "idle"})
			}
			break wait
		case <-recheck.C:
			if !s.stillAllowed(r, allowed) {
				revoked = true
				sendCtl(termControl{Type: "closed", Reason: "signed_out"})
				break wait
			}
		}
	}
	_ = sess.Close()
	_ = ws.Close(websocket.StatusNormalClosure, "")
	// Both relays have stopped before their results are read.
	<-agentDone
	<-readDone
	details := map[string]string{"duration": time.Since(start).Round(time.Second).String()}
	if exitCode >= 0 {
		details["exit_code"] = strconv.Itoa(exitCode)
	}
	if revoked {
		reason = "signed_out"
	}
	if reason != "" {
		details["closed"] = reason
	}
	s.auditAction(r, "terminal.close", target, details, nil)
}
