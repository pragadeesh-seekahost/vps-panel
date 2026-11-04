package agent

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// Proc is one program the agent runs with explicit input, output and
// identity. UID < 0 runs it as the agent (root).
type Proc struct {
	Name   string
	Args   []string
	Stdin  io.Reader
	Stdout io.Writer
	UID    int
	GID    int
	Env    []string
	Dir    string
}

// procStderr keeps the last few KB a program wrote to stderr for errors.
type procStderr struct{ buf bytes.Buffer }

func (p *procStderr) Write(b []byte) (int, error) {
	p.buf.Write(b)
	if p.buf.Len() > 16<<10 {
		tail := append([]byte(nil), p.buf.Bytes()[p.buf.Len()-8<<10:]...)
		p.buf.Reset()
		p.buf.Write(tail)
	}
	return len(b), nil
}

// runProc runs p and returns its stderr (tail) with any error.
func runProc(ctx context.Context, p Proc) ([]byte, error) {
	cmd := exec.CommandContext(ctx, p.Name, p.Args...)
	cmd.Stdin = p.Stdin
	cmd.Stdout = p.Stdout
	var stderr procStderr
	cmd.Stderr = &stderr
	cmd.Dir = p.Dir
	cmd.Env = p.Env
	if cmd.Env == nil {
		cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8"}
	}
	cmd.WaitDelay = 5 * time.Second
	if p.UID >= 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Credential: &syscall.Credential{Uid: uint32(p.UID), Gid: uint32(p.GID), Groups: []uint32{}},
			Setsid:     true,
		}
	}
	err := cmd.Run()
	return stderr.buf.Bytes(), err
}
