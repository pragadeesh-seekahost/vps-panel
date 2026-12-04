package agent

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Terminals give the panel a shell in the browser.
//
// A website's terminal runs bash as the website's own user in its home, the
// same as the "SSH shell" login: it cannot read other websites. The server
// terminal is a root shell for owners and admins; under systemd it is
// started with systemd-run, so it is a normal root session rather than
// one limited by the agent's own sandbox.
const (
	termBinDir  = "/usr/local/lib/skpanel/bin" // small helpers on the PATH (wp)
	termMaxTime = 12 * time.Hour
)

type terminalParams agentproto.TerminalParams

func (p terminalParams) Validate() error { return agentproto.ValidSize(p.Cols, p.Rows) }

type siteTerminalParams agentproto.TerminalParams

func (p siteTerminalParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	return agentproto.ValidSize(p.Cols, p.Rows)
}

// TerminalOps starts shells.
type TerminalOps struct {
	Stack *WebStack
	// SystemdRun reports whether root shells go through systemd-run;
	// tests and systems without systemd use a plain shell.
	SystemdRun func() bool
}

func (t *TerminalOps) useSystemdRun() bool {
	if t.SystemdRun != nil {
		return t.SystemdRun()
	}
	_, err := os.Stat("/run/systemd/system")
	return err == nil
}

// ensureWP puts a `wp` command on the terminal's PATH when WP-CLI is there.
func (t *TerminalOps) ensureWP() {
	phar := t.Stack.path(wpcliPath())
	if _, err := os.Stat(phar); err != nil {
		return
	}
	script := "#!/bin/sh\n# Managed by skpanel: WP-CLI for website terminals.\nexec php " + wpcliPath() + " \"$@\"\n"
	p := t.Stack.path(termBinDir + "/wp")
	if cur, err := os.ReadFile(p); err == nil && string(cur) == script {
		return
	}
	_ = atomicfile.Write(p, []byte(script), 0o755)
}

func baseTermEnv() []string {
	return []string{"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
}

// Site starts bash as the website's user.
func (t *TerminalOps) Site(ctx context.Context, p agentproto.TerminalParams, open func() (io.ReadWriter, error)) error {
	uid, gid, err := t.Stack.siteUser(p.Slug)
	if err != nil {
		return err
	}
	t.ensureWP()
	home := stack.HomeDir(p.Slug)
	user := stack.SystemUser(p.Slug)
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Dir = t.Stack.path(home)
	cmd.Env = append(baseTermEnv(),
		"HOME="+home, "USER="+user, "LOGNAME="+user, "SHELL=/bin/bash",
		"PATH="+termBinDir+":/usr/local/bin:/usr/bin:/bin",
		// The home itself belongs to root; the site's own tmp folder is writable.
		"HISTFILE="+home+"/tmp/.bash_history",
		"WP_CLI_CACHE_DIR="+home+"/tmp/.wp-cli-cache",
		"WP_CLI_PACKAGES_DIR="+home+"/tmp/.wp-cli-packages",
		"PS1=\\u:\\w\\$ ",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{uint32(gid)}}}
	return runTerminal(ctx, cmd, p.Cols, p.Rows, open)
}

// Root starts a root login shell.
func (t *TerminalOps) Root(ctx context.Context, p agentproto.TerminalParams, open func() (io.ReadWriter, error)) error {
	env := append(baseTermEnv(), "HOME=/root", "USER=root", "LOGNAME=root", "SHELL=/bin/bash", "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	var cmd *exec.Cmd
	if t.useSystemdRun() {
		cmd = exec.Command("systemd-run", "--pty", "--quiet", "--collect", "--wait", "--service-type=exec",
			"--description=skpanel root terminal", "--working-directory=/root",
			"--setenv=TERM=xterm-256color", "--setenv=COLORTERM=truecolor", "--setenv=LANG=C.UTF-8",
			"--", "/bin/bash", "-l")
	} else {
		cmd = exec.Command("/bin/bash", "-l")
	}
	cmd.Dir = "/root"
	cmd.Env = env
	return runTerminal(ctx, cmd, p.Cols, p.Rows, open)
}

// runTerminal starts cmd on a new pseudo-terminal and relays it until the
// shell ends, the panel hangs up or ctx ends.
func runTerminal(ctx context.Context, cmd *exec.Cmd, cols, rows int, open func() (io.ReadWriter, error)) error {
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "could not start the shell: " + err.Error()}
	}
	defer ptmx.Close()
	sh := &shell{cmd: cmd, ptmx: ptmx, exited: make(chan int, 1)}
	go sh.wait()
	rw, err := open()
	if err != nil {
		sh.stop()
		<-sh.exited
		return err
	}
	sh.rw = rw
	outDone := make(chan struct{})
	go func() {
		defer close(outDone)
		sh.output()
	}()
	go sh.input()
	sh.until(ctx, outDone)
	return nil
}

type shell struct {
	cmd    *exec.Cmd
	ptmx   *os.File
	rw     io.ReadWriter
	wmu    sync.Mutex
	once   sync.Once
	exited chan int
}

// stop hangs up the shell's whole process group (it leads its own session).
func (sh *shell) stop() {
	sh.once.Do(func() {
		_ = syscall.Kill(-sh.cmd.Process.Pid, syscall.SIGHUP)
		time.AfterFunc(3*time.Second, func() { _ = syscall.Kill(-sh.cmd.Process.Pid, syscall.SIGKILL) })
	})
}

func (sh *shell) wait() {
	err := sh.cmd.Wait()
	var ee *exec.ExitError
	switch {
	case err == nil:
		sh.exited <- 0
	case errors.As(err, &ee):
		sh.exited <- ee.ExitCode()
	default:
		sh.exited <- -1
	}
}

func (sh *shell) send(typ byte, p []byte) error {
	sh.wmu.Lock()
	defer sh.wmu.Unlock()
	return agentproto.WriteTermFrame(sh.rw, typ, p)
}

// output ends once the shell and everything it started closed the terminal.
func (sh *shell) output() {
	buf := make([]byte, 16<<10)
	for {
		n, err := sh.ptmx.Read(buf)
		if n > 0 && sh.send(agentproto.TermData, buf[:n]) != nil {
			sh.stop()
			return
		}
		if err != nil {
			return
		}
	}
}

// input ends when the panel hangs up.
func (sh *shell) input() {
	for {
		typ, p, err := agentproto.ReadTermFrame(sh.rw)
		if err != nil {
			sh.stop()
			return
		}
		switch typ {
		case agentproto.TermData:
			if _, err := sh.ptmx.Write(p); err != nil {
				sh.stop()
				return
			}
		case agentproto.TermResize:
			if c, r, err := agentproto.ParseResize(p); err == nil && agentproto.ValidSize(c, r) == nil {
				_ = pty.Setsize(sh.ptmx, &pty.Winsize{Cols: uint16(c), Rows: uint16(r)})
			}
		}
	}
}

func (sh *shell) until(ctx context.Context, outDone <-chan struct{}) {
	limit := time.NewTimer(termMaxTime)
	defer limit.Stop()
	select {
	case code := <-sh.exited:
		select {
		case <-outDone:
		case <-time.After(500 * time.Millisecond):
		}
		_ = sh.send(agentproto.TermExit, binary.BigEndian.AppendUint32(nil, uint32(code)))
		return
	case <-ctx.Done():
	case <-limit.C:
	}
	sh.stop()
	<-sh.exited
}

func registerTerminalOps(s *Server, t *TerminalOps) {
	s.Register(Op{Name: agentproto.OpTerminalSite, Timeout: termMaxTime + time.Minute, Interactive: TypedInteractive(func(ctx context.Context, p siteTerminalParams, open func() (io.ReadWriter, error)) error {
		return t.Site(ctx, agentproto.TerminalParams(p), open)
	})})
	s.Register(Op{Name: agentproto.OpTerminalRoot, Timeout: termMaxTime + time.Minute, Interactive: TypedInteractive(func(ctx context.Context, p terminalParams, open func() (io.ReadWriter, error)) error {
		return t.Root(ctx, agentproto.TerminalParams(p), open)
	})})
}
