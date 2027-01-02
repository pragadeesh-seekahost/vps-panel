package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func installOSUpdates(c *client) job {
	var r struct {
		Job job `json:"job"`
	}
	code, err := c.do("POST", "/api/v1/security/updates", map[string]string{"action": "install"}, &r)
	expect(err == nil && code == 202, "install updates: %d %v", code, err)
	return waitJobEnd(c, r.Job.ID, 90*time.Minute)
}

// osUpdates presses Install updates and expects every update installed and finished.
func osUpdates(c *client) error {
	j := installOSUpdates(c)
	expect(j.State == "succeeded", "install updates %s: %s\n%s", j.State, j.Error, j.Log)
	ov := securityOverview(c)
	expect(checkStatus(ov, "updates_finished") == "pass", "an update is left unfinished: %+v", ov)
	fmt.Println("ok: Install updates installed everything and every update finished")
	return nil
}

// osUpdatesStuck presses Install updates where pkg stops at a question, and expects the panel to
// stop safely and show it on the security score.
func osUpdatesStuck(c *client, pkg string) error {
	j := installOSUpdates(c)
	expect(j.State == "failed" && strings.Contains(j.Error, "cannot answer by itself ("+pkg+")"), "install updates %s: %s\n%s", j.State, j.Error, j.Log)
	ov := securityOverview(c)
	expect(checkStatus(ov, "updates_finished") == "fail", "the score does not show the stuck update: %+v", ov)
	fmt.Println("ok: the update stopped at " + pkg + "'s question and the score shows it")
	return nil
}

type updateView struct {
	ws  *websocket.Conn
	out strings.Builder
}

func openUpdateTerminal(ctx context.Context, c *client) *updateView {
	code, err := c.do("POST", "/api/v1/terminal/ready", nil, nil)
	expect(err == nil && code == 204, "terminal ready: %d %v", code, err)
	h := http.Header{}
	h.Set("Origin", c.st.Base)
	h.Set("Cookie", "__Host-skp_session="+c.st.Cookie)
	u := strings.Replace(c.st.Base, "https://", "wss://", 1) + "/api/v1/security/updates/terminal?cols=120&rows=30"
	ws, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: h})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		expect(false, "open the update terminal: %d %v", status, err)
	}
	ws.SetReadLimit(1 << 20)
	return &updateView{ws: ws}
}

// until reads until want appears, or with want empty until the update ends, and returns its code.
func (v *updateView) until(ctx context.Context, want string) int {
	for want == "" || !strings.Contains(v.out.String(), want) {
		typ, b, err := v.ws.Read(ctx)
		expect(err == nil, "update terminal ended early (waiting for %q): %v\n%s", want, err, v.out.String())
		if typ == websocket.MessageText {
			var m struct {
				Type string `json:"type"`
				Code *int   `json:"code"`
			}
			if json.Unmarshal(b, &m) == nil && m.Type == "exit" && m.Code != nil {
				expect(want == "", "update ended with %d before %q:\n%s", *m.Code, want, v.out.String())
				return *m.Code
			}
			continue
		}
		v.out.Write(b)
	}
	return -1
}

// updateTerminal finishes a stuck update as its owner would: opens Finish in terminal, closes the
// page while the question waits, opens it again, answers, and sees the update through.
func updateTerminal(c *client, question, answer string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Minute)
	defer cancel()
	first := openUpdateTerminal(ctx, c)
	first.until(ctx, question)
	first.ws.CloseNow()
	time.Sleep(5 * time.Second)

	again := openUpdateTerminal(ctx, c)
	defer again.ws.CloseNow()
	again.until(ctx, question)
	expect(again.ws.Write(ctx, websocket.MessageBinary, []byte(answer+"\r")) == nil, "answer the question")
	code := again.until(ctx, "")
	expect(code == 0 && strings.Contains(again.out.String(), "The update finished"), "update terminal ended with %d:\n%s", code, again.out.String())
	ov := securityOverview(c)
	expect(checkStatus(ov, "updates_finished") == "pass", "the update is still unfinished: %+v", ov)
	fmt.Println("ok: Finish in terminal carried on after the page closed, took the answer and finished the update")
	return nil
}

// osUpdatesRefused presses Install updates on a server that cannot take them and expects a refusal
// that says why before anything was installed.
func osUpdatesRefused(c *client, why string) error {
	j := installOSUpdates(c)
	expect(j.State == "failed" && strings.Contains(j.Error, why), "install updates %s, want %q: %s\n%s", j.State, why, j.Error, j.Log)
	fmt.Println("ok: Install updates refused: " + j.Error)
	return nil
}
