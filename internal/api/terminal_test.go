package api

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// termAgent is a fakeAgent that also runs an "echo" shell: it repeats
// keystrokes in upper case, reports resizes, and exits on "exit".
type termAgent struct {
	*fakeAgent
	opened []string
}

func (t *termAgent) Interactive(_ context.Context, op string, params any) (io.ReadWriteCloser, error) {
	p := params.(agentproto.TerminalParams)
	t.opened = append(t.opened, op+" "+p.Slug)
	panel, agent := net.Pipe()
	go func() {
		defer agent.Close()
		for {
			typ, data, err := agentproto.ReadTermFrame(agent)
			if err != nil {
				return
			}
			switch {
			case typ == agentproto.TermResize:
				c, r, _ := agentproto.ParseResize(data)
				_ = agentproto.WriteTermFrame(agent, agentproto.TermData, []byte("size "+itoa(int64(c))+"x"+itoa(int64(r))))
			case bytes.Equal(data, []byte("exit")):
				_ = agentproto.WriteTermFrame(agent, agentproto.TermExit, []byte{0, 0, 0, 7})
				return
			default:
				_ = agentproto.WriteTermFrame(agent, agentproto.TermData, bytes.ToUpper(data))
			}
		}
	}()
	return panel, nil
}

func TestTerminals(t *testing.T) {
	ag := &termAgent{fakeAgent: &fakeAgent{}}
	e := newEnv(t, ag.fakeAgent)
	owner, _ := e.claim()
	if _, err := e.db.ExecContext(context.Background(), `INSERT INTO sites (domain, slug, system_user, kind, php_version, state, created_at) VALUES ('shop.example.com', 'shop', 's_shop', 'php', '8.3', 'active', 1)`); err != nil {
		t.Fatal(err)
	}
	// newEnv wires the plain fake; swap in the one with terminals.
	e.server.agent = ag
	srv := httptest.NewTLSServer(e.h)
	defer srv.Close()

	dial := func(path string, c *client) (*websocket.Conn, *http.Response, error) {
		h := http.Header{}
		h.Set("Origin", srv.URL)
		if c != nil && c.cookie != nil {
			h.Set("Cookie", c.cookie.Name+"="+c.cookie.Value)
		}
		u := strings.Replace(srv.URL, "https://", "wss://", 1) + path
		return websocket.Dial(context.Background(), u, &websocket.DialOptions{HTTPClient: srv.Client(), HTTPHeader: h})
	}

	// Not signed in: refused before any shell starts.
	if _, resp, err := dial("/api/v1/sites/1/terminal", nil); err == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous terminal: %v %v", err, resp)
	}

	ws, _, err := dial("/api/v1/sites/1/terminal?cols=90&rows=20", owner)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	read := func() (websocket.MessageType, string) {
		typ, b, err := ws.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return typ, string(b)
	}
	_ = ws.Write(ctx, websocket.MessageBinary, []byte("ls"))
	if typ, s := read(); typ != websocket.MessageBinary || s != "LS" {
		t.Fatalf("echo: %v %q", typ, s)
	}
	_ = ws.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":120,"rows":40}`))
	if _, s := read(); s != "size 120x40" {
		t.Fatalf("resize: %q", s)
	}
	_ = ws.Write(ctx, websocket.MessageBinary, []byte("exit"))
	if typ, s := read(); typ != websocket.MessageText || !strings.Contains(s, `"code":7`) {
		t.Fatalf("exit: %v %q", typ, s)
	}
	if len(ag.opened) != 1 || ag.opened[0] != agentproto.OpTerminalSite+" shop" {
		t.Fatalf("opened %v", ag.opened)
	}

	// Another site's page cannot be used from a foreign origin.
	h := http.Header{}
	h.Set("Origin", "https://evil.example")
	h.Set("Cookie", owner.cookie.Name+"="+owner.cookie.Value)
	if _, _, err := websocket.Dial(context.Background(), strings.Replace(srv.URL, "https://", "wss://", 1)+"/api/v1/sites/1/terminal", &websocket.DialOptions{HTTPClient: srv.Client(), HTTPHeader: h}); err == nil {
		t.Fatal("cross-origin terminal accepted")
	}

	// The root terminal needs a recent password.
	if _, err := e.db.ExecContext(context.Background(), `UPDATE sessions SET confirmed_until = 0`); err != nil {
		t.Fatal(err)
	}
	if _, resp, err := dial("/api/v1/terminal", owner); err == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("root terminal without password: %v", resp)
	}
	if rec := owner.do("POST", "/api/v1/terminal/ready", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("ready without password: %d", rec.Code)
	}
	owner.do("POST", "/api/v1/auth/confirm", map[string]string{"password": password})
	ws, _, err = dial("/api/v1/terminal", owner)
	if err != nil {
		t.Fatalf("root terminal after password: %v", err)
	}
	ws.CloseNow()

	// A viewer of the site cannot open its terminal.
	rec := owner.do("POST", "/api/v1/users", map[string]any{"email": "look@example.com", "role": "viewer", "site_ids": []int64{1}})
	temp := decode[struct{ Password string }](t, rec).Password
	viewer := e.signIn("look@example.com", temp)
	viewer.do("POST", "/api/v1/account/password", map[string]string{"current_password": temp, "new_password": "my-own-strong-passphrase-3"})
	if _, resp, err := dial("/api/v1/sites/1/terminal", viewer); err == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer terminal: %v", resp)
	}

	// An open terminal ends when its session does (sign-out, revocation).
	old := termRecheck
	termRecheck = 50 * time.Millisecond
	defer func() { termRecheck = old }()
	ws, _, err = dial("/api/v1/sites/1/terminal", owner)
	if err != nil {
		t.Fatal(err)
	}
	if rec := owner.do("POST", "/api/v1/auth/logout", nil); rec.Code >= 300 {
		t.Fatalf("logout: %d", rec.Code)
	}
	for {
		typ, b, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("terminal not closed with a reason after sign-out: %v", err)
		}
		if typ == websocket.MessageText && strings.Contains(string(b), `"signed_out"`) {
			break
		}
	}
}
