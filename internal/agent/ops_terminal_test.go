package agent

import (
	"context"
	"io"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestTerminalSession(t *testing.T) {
	panel, agent := net.Pipe()
	defer panel.Close()
	done := make(chan error, 1)
	go func() {
		cmd := exec.Command("/bin/sh")
		cmd.Env = []string{"PS1=$ ", "TERM=xterm"}
		done <- runTerminal(context.Background(), cmd, 80, 24, func() (io.ReadWriter, error) { return agent, nil })
	}()
	if err := agentproto.WriteTermFrame(panel, agentproto.TermResize, agentproto.ResizePayload(120, 40)); err != nil {
		t.Fatal(err)
	}
	if err := agentproto.WriteTermFrame(panel, agentproto.TermData, []byte("stty size; echo hello-$((40+2)); exit 3\n")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	code := -1
	_ = panel.SetReadDeadline(time.Now().Add(10 * time.Second))
	for code < 0 {
		typ, p, err := agentproto.ReadTermFrame(panel)
		if err != nil {
			t.Fatalf("read: %v (output so far %q)", err, out.String())
		}
		switch typ {
		case agentproto.TermData:
			out.WriteString(string(p))
		case agentproto.TermExit:
			code = int(p[3])
		}
	}
	if code != 3 || !strings.Contains(out.String(), "hello-42") || !strings.Contains(out.String(), "40 120") {
		t.Fatalf("code %d, output %q", code, out.String())
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestTerminalHangup(t *testing.T) {
	panel, agent := net.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- runTerminal(context.Background(), exec.Command("/bin/sh", "-c", "sleep 300"), 80, 24, func() (io.ReadWriter, error) { return agent, nil })
	}()
	time.Sleep(200 * time.Millisecond)
	panel.Close() // the browser went away
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the shell kept running after the panel hung up")
	}
}

func TestTerminalValidation(t *testing.T) {
	if (siteTerminalParams{Slug: "../etc", Cols: 80, Rows: 24}).Validate() == nil {
		t.Error("bad slug accepted")
	}
	if (terminalParams{Cols: 5000, Rows: 24}).Validate() == nil {
		t.Error("huge terminal accepted")
	}
	if (siteTerminalParams{Slug: "shop", Cols: 80, Rows: 24}).Validate() != nil {
		t.Error("good params refused")
	}
}
