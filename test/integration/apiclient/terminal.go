package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// terminals opens a website's terminal and the root terminal over the
// panel's WebSocket and runs commands in them.
// termRun opens a terminal, waits for the prompt, types input and exit, and
// returns everything the shell printed.
func termRun(c *client, path, input string, want ...string) string {
	h := http.Header{}
	h.Set("Origin", c.st.Base)
	h.Set("Cookie", "__Host-skp_session="+c.st.Cookie)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	u := strings.Replace(c.st.Base, "https://", "wss://", 1) + path + "?cols=120&rows=30"
	ws, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: h})
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		expect(false, "open %s: %d %v", path, code, err)
	}
	defer ws.CloseNow()
	// Type once the shell shows its prompt, as a person would: input
	// sent before the shell starts (systemd-run --pty is still
	// setting up the root session) can be discarded.
	var out strings.Builder
	for !strings.Contains(out.String(), "$ ") && !strings.Contains(out.String(), "# ") {
		typ, b, err := ws.Read(ctx)
		expect(err == nil && typ == websocket.MessageBinary, "%s: no prompt: %v\n%s", path, err, out.String())
		out.Write(b)
	}
	expect(ws.Write(ctx, websocket.MessageBinary, []byte(input+"\nexit\n")) == nil, "type into %s", path)
	for {
		typ, b, err := ws.Read(ctx)
		expect(err == nil, "%s ended before the shell did: %v\n%s", path, err, out.String())
		if typ == websocket.MessageText {
			expect(strings.Contains(string(b), `"type":"exit"`), "%s: %s\n%s", path, b, out.String())
			break
		}
		out.Write(b)
	}
	for _, w := range want {
		expect(strings.Contains(out.String(), w), "%s output lacks %q:\n%s", path, w, out.String())
	}
	return out.String()
}

func terminals(c *client, domain string) error {
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)

	user := "s_" + s.Slug
	out := termRun(c, fmt.Sprintf("/api/v1/sites/%d/terminal", s.ID),
		"id -un; echo sum-$((6*7)); ls /root; cat /etc/shadow; wp --version",
		user, "sum-42", "WP-CLI")
	expect(strings.Count(out, "Permission denied") >= 2, "the website terminal could read /root or /etc/shadow:\n%s", out)

	// The root terminal asks for a recent password first.
	code, err := c.do("POST", "/api/v1/terminal/ready", nil, nil)
	expect(err == nil && code == 204, "terminal ready: %d %v", code, err)
	termRun(c, "/api/v1/terminal", "whoami; echo root-$((2+3))", "root", "root-5")
	fmt.Println("ok: website terminal runs as " + user + " and cannot read root's files; root terminal works")
	return nil
}
