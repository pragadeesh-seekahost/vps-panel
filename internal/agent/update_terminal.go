package agent

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

const (
	updateOutputKeep = 256 << 10
	updateMaxTime    = 6 * time.Hour
	updateShownFor   = 10 * time.Minute
	viewerQueue      = 256
	replayPiece      = 32 << 10
)

// UpdateTerminal finishes a stuck system update with a person answering its questions. One runs at
// a time and apart from any browser: closing the page leaves it running, and whoever opens it
// next sees where it is, or how it ended if no one saw; after that, opening it starts again.
type UpdateTerminal struct {
	Stack      *WebStack
	SystemdRun func() bool
	Steps      [][]string

	mu  sync.Mutex
	cur *updateRun
}

type updateRun struct {
	ptmx *os.File
	mu   sync.Mutex
	out  []byte
	view *updateViewer
	code int
	end  time.Time
	told bool
}

type termFrame struct {
	typ  byte
	data []byte
}

// A viewer gets output through a queue: a browser that stops reading loses its place and opens the
// page again, and the update never waits for it.
type updateViewer struct {
	rw   io.ReadWriter
	ch   chan termFrame
	gone chan struct{}
	once sync.Once
}

func (v *updateViewer) leave() { v.once.Do(func() { close(v.gone) }) }

func (v *updateViewer) push(f termFrame) {
	select {
	case v.ch <- f:
	default:
		v.leave()
	}
}

func (v *updateViewer) pump() {
	for {
		select {
		case f := <-v.ch:
			if agentproto.WriteTermFrame(v.rw, f.typ, f.data) != nil || f.typ == agentproto.TermExit {
				v.leave()
				return
			}
		case <-v.gone:
			return
		}
	}
}

func (u *UpdateTerminal) Attach(ctx context.Context, p agentproto.TerminalParams, open func() (io.ReadWriter, error)) error {
	r, err := u.current(p.Cols, p.Rows)
	if err != nil {
		return err
	}
	rw, err := open()
	if err != nil {
		return err
	}
	v := &updateViewer{rw: rw, ch: make(chan termFrame, viewerQueue), gone: make(chan struct{})}
	r.attach(v)
	go v.pump()
	input := make(chan struct{})
	go func() {
		defer close(input)
		r.input(rw, v)
	}()
	select {
	case <-v.gone:
	case <-input:
	case <-ctx.Done():
	}
	v.leave()
	r.detach(v)
	return nil
}

func (u *UpdateTerminal) current(cols, rows int) (*updateRun, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r := u.cur; r != nil && r.showing() {
		return r, nil
	}
	ptmx, tty, err := pty.Open()
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInternal, Message: "could not open a terminal: " + err.Error()}
	}
	_ = pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	r := &updateRun{ptmx: ptmx, code: -1}
	u.cur = r
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		r.collect()
	}()
	go u.run(r, tty, collected)
	return r, nil
}

func (r *updateRun) showing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.end.IsZero() || !r.told && time.Since(r.end) < updateShownFor
}

func (r *updateRun) finished() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.end.IsZero()
}

func (r *updateRun) attach(v *updateViewer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.view != nil {
		r.view.leave()
	}
	r.view = v
	for out := r.out; len(out) > 0; {
		n := min(len(out), replayPiece)
		v.push(termFrame{agentproto.TermData, append([]byte(nil), out[:n]...)})
		out = out[n:]
	}
	if !r.end.IsZero() {
		v.push(exitFrame(r.code))
		r.told = true
	}
}

func (r *updateRun) detach(v *updateViewer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.view == v {
		r.view = nil
	}
}

func exitFrame(code int) termFrame {
	return termFrame{agentproto.TermExit, binary.BigEndian.AppendUint32(nil, uint32(code))}
}

func (r *updateRun) write(b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out = append(r.out, b...)
	if over := len(r.out) - updateOutputKeep; over > 0 {
		r.out = append([]byte(nil), r.out[over:]...)
	}
	if r.view != nil {
		r.view.push(termFrame{agentproto.TermData, append([]byte(nil), b...)})
	}
}

func (r *updateRun) collect() {
	buf := make([]byte, 16<<10)
	for {
		n, err := r.ptmx.Read(buf)
		if n > 0 {
			r.write(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func (r *updateRun) input(rw io.Reader, v *updateViewer) {
	for {
		typ, p, err := agentproto.ReadTermFrame(rw)
		if err != nil {
			return
		}
		select {
		case <-v.gone:
			return
		default:
		}
		switch typ {
		case agentproto.TermData:
			_, _ = r.ptmx.Write(p)
		case agentproto.TermResize:
			if c, rows, err := agentproto.ParseResize(p); err == nil && agentproto.ValidSize(c, rows) == nil {
				_ = pty.Setsize(r.ptmx, &pty.Winsize{Cols: uint16(c), Rows: uint16(rows)})
			}
		}
	}
}

// run goes through the steps on the terminal and stops at the first that fails, so a person sees
// why. The terminal closes only when every program on it has ended.
func (u *UpdateTerminal) run(r *updateRun, tty *os.File, collected <-chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), updateMaxTime)
	defer cancel()
	code := 0
	for _, step := range u.steps() {
		r.write([]byte("\r\n\x1b[1m==> " + strings.Join(step, " ") + "\x1b[0m\r\n"))
		if err := u.command(ctx, step, tty).Run(); err != nil {
			code = exitCode(err)
			break
		}
	}
	if code == 0 {
		r.write([]byte("\r\n\x1b[1mThe update finished. You can close this page.\x1b[0m\r\n"))
	}
	_ = tty.Close()
	<-collected
	_ = r.ptmx.Close()
	r.mu.Lock()
	r.code, r.end = code, time.Now()
	if r.view != nil {
		r.view.push(exitFrame(code))
		r.told = true
	}
	r.mu.Unlock()
}

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() > 0 {
		return ee.ExitCode()
	}
	return 1
}

func (u *UpdateTerminal) steps() [][]string {
	if u.Steps != nil {
		return u.Steps
	}
	return u.Stack.pkgs().AnsweredSteps()
}

var updateEnv = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "NEEDRESTART_SUSPEND=1", "APT_LISTCHANGES_FRONTEND=none", "UCF_FORCE_CONFFOLD=1", "PAGER=cat"}

// Package scripts run in a transient unit, outside the agent's sandbox, as with the panel's own
// installs; the terminal is the unit's, forwarded here.
func (u *UpdateTerminal) command(ctx context.Context, step []string, tty *os.File) *exec.Cmd {
	var cmd *exec.Cmd
	if u.systemdRun() {
		args := []string{"--pty", "--quiet", "--wait", "--collect", "--service-type=exec", "--description=skpanel update terminal"}
		for _, e := range updateEnv {
			args = append(args, "--setenv="+e)
		}
		cmd = exec.CommandContext(ctx, "systemd-run", append(append(args, "--"), step...)...)
	} else {
		cmd = exec.CommandContext(ctx, step[0], step[1:]...)
	}
	cmd.Env = append([]string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}, updateEnv...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	return cmd
}

func (u *UpdateTerminal) systemdRun() bool {
	if u.SystemdRun != nil {
		return u.SystemdRun()
	}
	_, err := os.Stat("/run/systemd/system")
	return err == nil
}

func registerUpdateTerminalOps(s *Server, u *UpdateTerminal) {
	s.Register(Op{Name: agentproto.OpTerminalUpdates, Timeout: updateMaxTime + time.Minute, Interactive: TypedInteractive(func(ctx context.Context, p terminalParams, open func() (io.ReadWriter, error)) error {
		return u.Attach(ctx, agentproto.TerminalParams(p), open)
	})})
}
