package agent

import (
	"context"
	"io"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func newUpdateTerminal(steps ...string) *UpdateTerminal {
	u := &UpdateTerminal{SystemdRun: func() bool { return false }}
	for _, s := range steps {
		u.Steps = append(u.Steps, []string{"/bin/sh", "-c", s})
	}
	return u
}

// viewUpdate opens the update terminal as a browser does and returns the browser's end.
func viewUpdate(t *testing.T, u *UpdateTerminal) (net.Conn, <-chan error) {
	t.Helper()
	panel, agent := net.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- u.Attach(context.Background(), agentproto.TerminalParams{Cols: 80, Rows: 24}, func() (io.ReadWriter, error) { return agent, nil })
		agent.Close()
	}()
	return panel, done
}

// readUntil reads the terminal until want appears or it exits; it returns what it read and the
// exit code, -1 while running.
func readUntil(t *testing.T, c net.Conn, want string) (string, int) {
	t.Helper()
	var out strings.Builder
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		typ, p, err := agentproto.ReadTermFrame(c)
		if err != nil {
			t.Fatalf("read: %v (so far %q)", err, out.String())
		}
		switch typ {
		case agentproto.TermData:
			out.Write(p)
			if want != "" && strings.Contains(out.String(), want) {
				return out.String(), -1
			}
		case agentproto.TermExit:
			return out.String(), int(p[3])
		}
	}
}

func TestUpdateTerminalAsksAndFinishes(t *testing.T) {
	u := newUpdateTerminal(`printf 'Install GRUB to which disk? '; read d; echo chose-$d`, "echo second step")
	c, done := viewUpdate(t, u)
	defer c.Close()
	readUntil(t, c, "which disk? ")
	if err := agentproto.WriteTermFrame(c, agentproto.TermData, []byte("sda\n")); err != nil {
		t.Fatal(err)
	}
	out, code := readUntil(t, c, "")
	if code != 0 || !strings.Contains(out, "chose-sda") || !strings.Contains(out, "second step") || !strings.Contains(out, "The update finished") {
		t.Fatalf("code %d, output %q", code, out)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestUpdateTerminalGoesOnWhenTheBrowserCloses(t *testing.T) {
	u := newUpdateTerminal(`echo waiting-for-answer; read a; echo got-$a`)
	first, done := viewUpdate(t, u)
	readUntil(t, first, "waiting-for-answer")
	first.Close()
	<-done

	again, _ := viewUpdate(t, u)
	defer again.Close()
	readUntil(t, again, "waiting-for-answer")
	if err := agentproto.WriteTermFrame(again, agentproto.TermData, []byte("yes\n")); err != nil {
		t.Fatal(err)
	}
	if out, code := readUntil(t, again, ""); code != 0 || !strings.Contains(out, "got-yes") {
		t.Fatalf("code %d, output %q", code, out)
	}

}

func TestAFinishedUpdateIsShownOnceThenStartsAgain(t *testing.T) {
	u := newUpdateTerminal(`echo run-$$; sleep 0.3`)
	first, done := viewUpdate(t, u)
	readUntil(t, first, "run-")
	first.Close()
	<-done
	for !u.cur.finished() {
		time.Sleep(20 * time.Millisecond)
	}
	missed, _ := viewUpdate(t, u)
	out1, code := readUntil(t, missed, "")
	missed.Close()
	if code != 0 || !strings.Contains(out1, "The update finished") {
		t.Fatalf("the end no one saw: code %d, output %q", code, out1)
	}
	again, _ := viewUpdate(t, u)
	defer again.Close()
	runID := regexp.MustCompile(`run-\d+`)
	if out2, _ := readUntil(t, again, ""); runID.FindString(out2) == runID.FindString(out1) {
		t.Fatalf("opened again after seeing the end, the old run was shown: %q", out2)
	}
}

func TestUpdateTerminalStopsAtTheFirstFailure(t *testing.T) {
	u := newUpdateTerminal("exit 3", "echo never-run")
	c, _ := viewUpdate(t, u)
	defer c.Close()
	if out, code := readUntil(t, c, ""); code != 3 || strings.Contains(out, "never-run") || strings.Contains(out, "The update finished") {
		t.Fatalf("code %d, output %q", code, out)
	}
}

func TestUpdateNeverWaitsForABrowserThatStoppedReading(t *testing.T) {
	u := newUpdateTerminal("head -c 4000000 /dev/zero | tr '\\0' x; echo; echo all-written")
	stalled, done := viewUpdate(t, u)
	defer stalled.Close()
	<-done
	deadline := time.Now().Add(20 * time.Second)
	for !u.cur.finished() {
		if time.Now().After(deadline) {
			t.Fatal("the update waited for a browser that does not read")
		}
		time.Sleep(20 * time.Millisecond)
	}
	c, _ := viewUpdate(t, u)
	defer c.Close()
	if out, code := readUntil(t, c, ""); code != 0 || !strings.Contains(out, "all-written") {
		t.Fatalf("code %d, output tail %q", code, out[max(0, len(out)-200):])
	}
}
