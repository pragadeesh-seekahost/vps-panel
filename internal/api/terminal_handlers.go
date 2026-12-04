package api

import (
	"context"
	"encoding/binary"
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
	select {
	case s.terms <- struct{}{}:
		defer func() { <-s.terms }()
	default:
		writeError(w, http.StatusTooManyRequests, "busy", "Too many terminals are open. Close one and try again.")
		return
	}
	cols, rows := termSize(r)
	streaming(w)
	// Accept checks that the page asking is the panel itself (Origin).
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 << 10)
	t := &terminal{ctx: r.Context(), ws: ws, exitCode: -1}
	sess, err := ia.Interactive(t.ctx, op, agentproto.TerminalParams{Slug: slug, Cols: cols, Rows: rows})
	s.auditAction(r, "terminal.open", target, nil, err)
	if err != nil {
		t.fail(err)
		return
	}
	defer sess.Close()
	t.sess = sess
	start := time.Now()
	t.relay(func() bool { return s.stillAllowed(r, allowed) })
	s.auditAction(r, "terminal.close", target, t.details(start), nil)
}

func termSize(r *http.Request) (cols, rows int) {
	cols, _ = strconv.Atoi(r.URL.Query().Get("cols"))
	rows, _ = strconv.Atoi(r.URL.Query().Get("rows"))
	if agentproto.ValidSize(cols, rows) != nil {
		return 100, 30
	}
	return cols, rows
}

type terminal struct {
	ctx      context.Context
	ws       *websocket.Conn
	sess     io.ReadWriteCloser
	exitCode int
	idle     bool
	revoked  bool
}

func (t *terminal) send(c termControl) {
	b, _ := json.Marshal(c)
	_ = t.write(websocket.MessageText, b, 5*time.Second)
}

func (t *terminal) write(typ websocket.MessageType, b []byte, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(t.ctx, timeout)
	defer cancel()
	return t.ws.Write(ctx, typ, b)
}

func (t *terminal) fail(err error) {
	msg := "The terminal could not start."
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		msg = ae.Message
	}
	t.send(termControl{Type: "error", Message: msg})
	_ = t.ws.Close(websocket.StatusNormalClosure, "")
}

// relay copies both ways until the shell exits, the browser goes away or
// idles, or the person is no longer allowed in.
func (t *terminal) relay(allowed func() bool) {
	shellDone := runDone(t.toBrowser)
	browserDone := runDone(t.fromBrowser)
	t.wait(shellDone, browserDone, allowed)
	_ = t.sess.Close()
	_ = t.ws.Close(websocket.StatusNormalClosure, "")
	<-shellDone
	<-browserDone
}

func runDone(fn func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	return done
}

func (t *terminal) wait(shellDone, browserDone <-chan struct{}, allowed func() bool) {
	recheck := time.NewTicker(termRecheck)
	defer recheck.Stop()
	for {
		select {
		case <-shellDone:
			return
		case <-browserDone:
			if t.idle {
				t.send(termControl{Type: "closed", Reason: "idle"})
			}
			return
		case <-recheck.C:
			if !allowed() {
				t.revoked = true
				t.send(termControl{Type: "closed", Reason: "signed_out"})
				return
			}
		}
	}
}

func (t *terminal) toBrowser() {
	for {
		typ, p, err := agentproto.ReadTermFrame(t.sess)
		if err != nil {
			return
		}
		switch typ {
		case agentproto.TermData:
			if t.write(websocket.MessageBinary, p, 30*time.Second) != nil {
				return
			}
		case agentproto.TermExit:
			if len(p) == 4 {
				t.exitCode = int(int32(binary.BigEndian.Uint32(p)))
			}
			code := t.exitCode
			t.send(termControl{Type: "exit", Code: &code})
			return
		}
	}
}

// fromBrowser waits at most termIdle for each keystroke.
func (t *terminal) fromBrowser() {
	for {
		ctx, cancel := context.WithTimeout(t.ctx, termIdle)
		typ, data, err := t.ws.Read(ctx)
		cancel()
		if err != nil {
			t.idle = errors.Is(err, context.DeadlineExceeded) && t.ctx.Err() == nil
			return
		}
		if t.forward(typ, data) != nil {
			return
		}
	}
}

func (t *terminal) forward(typ websocket.MessageType, data []byte) error {
	if typ == websocket.MessageBinary {
		return agentproto.WriteTermFrame(t.sess, agentproto.TermData, data)
	}
	var c termControl
	if json.Unmarshal(data, &c) != nil || c.Type != "resize" || agentproto.ValidSize(c.Cols, c.Rows) != nil {
		return nil
	}
	return agentproto.WriteTermFrame(t.sess, agentproto.TermResize, agentproto.ResizePayload(c.Cols, c.Rows))
}

func (t *terminal) details(start time.Time) map[string]string {
	d := map[string]string{"duration": time.Since(start).Round(time.Second).String()}
	if t.exitCode >= 0 {
		d["exit_code"] = strconv.Itoa(t.exitCode)
	}
	switch {
	case t.revoked:
		d["closed"] = "signed_out"
	case t.idle:
		d["closed"] = "idle"
	}
	return d
}
