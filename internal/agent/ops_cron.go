package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/cron"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const (
	cronRunTimeout  = 5 * time.Minute
	cronOutputLimit = 64 << 10
)

func validCronCommand(c string) error {
	if strings.TrimSpace(c) == "" {
		return errors.New("enter a command")
	}
	if len(c) > maxCronLine {
		return fmt.Errorf("commands are limited to %d characters", maxCronLine)
	}
	if strings.ContainsAny(c, "\n\r\x00") {
		return errors.New("a command must be on one line")
	}
	return nil
}

type cronSetParams agentproto.CronSetParams

func (p cronSetParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if len(p.Jobs) > agentproto.MaxCronJobs {
		return fmt.Errorf("at most %d cron jobs per site", agentproto.MaxCronJobs)
	}
	for _, j := range p.Jobs {
		if j.ID <= 0 {
			return errors.New("invalid job id")
		}
		if _, err := cron.Parse(j.Schedule); err != nil {
			return err
		}
		if err := validCronCommand(j.Command); err != nil {
			return err
		}
		if over := len(cronLine(j)) - maxCronLine; over > 0 {
			return fault.Invalid(fmt.Sprintf("cron cannot run a command this long: shorten it by %d characters, or put it in a script and run that", over))
		}
	}
	return nil
}

type cronRunParams agentproto.CronRunParams

func (p cronRunParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	return validCronCommand(p.Command)
}

type cronLogParams agentproto.CronLogParams

func (p cronLogParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if p.ID <= 0 {
		return errors.New("invalid job id")
	}
	return nil
}

func cronLogPath(slug string, id int64) string {
	return fmt.Sprintf("%s/logs/cron-%d.log", stack.HomeDir(slug), id)
}

// Cron starts jobs in the site's home and refuses a command field longer than this.
const maxCronLine = 998

// eval in a subshell makes a trailing comment, "&" or "exit" behave as in "Run now".
// Cron turns an unescaped "%" into a newline, and a backslash typed before "%"
// would undo the escape, so each "%" is escaped outside the single quotes.
func cronLine(j agentproto.CronJob) string {
	quoted := strings.NewReplacer("'", `'\''`, "%", `'\%'`).Replace(j.Command)
	log := fmt.Sprintf("logs/cron-%d.log", j.ID)
	return fmt.Sprintf("( cd public && eval '%s' ) > %s 2>&1; echo \"[exit $? at $(date '+\\%%F \\%%T')]\" >> %s", quoted, log, log)
}

// BASH_ENV makes each job's bash load the site's runtime first, as the terminal does.
func RenderCrontab(slug string, jobs []agentproto.CronJob) string {
	var b strings.Builder
	b.WriteString("# Managed by skpanel: edit cron jobs in the panel. Changes here are overwritten.\n")
	b.WriteString("SHELL=/bin/bash\nPATH=/usr/local/bin:/usr/bin:/bin\nMAILTO=\"\"\n")
	b.WriteString("BASH_ENV=" + stack.SiteShellFile(slug) + "\n")
	for _, j := range jobs {
		sc, _ := cron.Parse(j.Schedule)
		fmt.Fprintf(&b, "%s %s\n", sc.String(), cronLine(j))
	}
	return b.String()
}

func (w *WebStack) siteUser(slug string) (int, int, error) {
	uid, gid, err := w.lookupUser(stack.SystemUser(slug))
	var ae *agentproto.Error
	if err != nil && !errors.As(err, &ae) {
		return 0, 0, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the site's system user does not exist; repair the site first"}
	}
	return uid, gid, err
}

func (w *WebStack) SetCron(ctx context.Context, p agentproto.CronSetParams) error {
	if _, _, err := w.siteUser(p.Slug); err != nil {
		return err
	}
	user := stack.SystemUser(p.Slug)
	if len(p.Jobs) == 0 {
		out, err := w.run(ctx, "crontab", "-u", user, "-r")
		if err != nil && !strings.Contains(string(out), "no crontab") {
			return cmdError("removing the crontab", out, err)
		}
		return nil
	}
	tmp, err := os.CreateTemp("", "skpanel-crontab-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(RenderCrontab(p.Slug, p.Jobs)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if out, err := w.run(ctx, "crontab", "-u", user, tmp.Name()); err != nil {
		return cmdError("installing the crontab", out, err)
	}
	return nil
}

type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
	cut   bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.buf.Write(p)
	if c.buf.Len() > 2*c.limit {
		keep := append([]byte(nil), c.buf.Bytes()[c.buf.Len()-c.limit:]...)
		c.buf.Reset()
		c.buf.Write(keep)
		c.cut = true
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	b := c.buf.Bytes()
	if len(b) > c.limit {
		b, c.cut = b[len(b)-c.limit:], true
	}
	if c.cut {
		return "…(earlier output cut)\n" + string(b)
	}
	return string(b)
}

func (w *WebStack) RunCron(ctx context.Context, p agentproto.CronRunParams) (agentproto.CronRunResult, error) {
	uid, gid, err := w.siteUser(p.Slug)
	if err != nil {
		return agentproto.CronRunResult{}, err
	}
	if w.Run != nil {
		out, err := w.Run(ctx, "bash", "-c", p.Command)
		code := 0
		if err != nil {
			code = 1
		}
		return agentproto.CronRunResult{Output: string(out), ExitCode: code}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, cronRunTimeout)
	defer cancel()
	home := stack.HomeDir(p.Slug)
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", p.Command)
	cmd.Dir = stack.DocRoot(p.Slug)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + home, "SHELL=/bin/bash", "LANG=C.UTF-8", "USER=" + stack.SystemUser(p.Slug),
		"BASH_ENV=" + stack.SiteShellFile(p.Slug)}
	out := &cappedBuffer{limit: cronOutputLimit}
	cmd.Stdout, cmd.Stderr, cmd.Stdin = out, out, nil
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}},
		Setpgid:    true,
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	start := time.Now()
	err = cmd.Run()
	res := agentproto.CronRunResult{Output: out.String(), DurationMS: time.Since(start).Milliseconds()}
	var ee *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		res.TimedOut, res.ExitCode = true, -1
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode()
	case err != nil:
		return res, err
	}
	return res, nil
}

// The log folder is the site user's: no symlinks, and only a regular file that user owns.
func (w *WebStack) CronLog(_ context.Context, p agentproto.CronLogParams) (agentproto.CronLogResult, error) {
	uid, _, err := w.siteUser(p.Slug)
	if err != nil {
		return agentproto.CronLogResult{}, err
	}
	path := w.path(cronLogPath(p.Slug, p.ID))
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ENOENT) {
		return agentproto.CronLogResult{}, nil
	}
	if err != nil {
		return agentproto.CronLogResult{Output: "(the log cannot be read)"}, nil
	}
	f := os.NewFile(uintptr(fd), filepath.Base(path))
	defer f.Close()
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFREG || int(st.Uid) != uid && w.Run == nil {
		return agentproto.CronLogResult{Output: "(the log is not a regular file owned by the site)"}, nil
	}
	if st.Size > cronOutputLimit {
		if _, err := f.Seek(st.Size-cronOutputLimit, io.SeekStart); err != nil {
			return agentproto.CronLogResult{}, err
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, cronOutputLimit))
	if err != nil {
		return agentproto.CronLogResult{}, err
	}
	out := string(b)
	if st.Size > cronOutputLimit {
		out = "…(earlier output cut)\n" + out
	}
	return agentproto.CronLogResult{Output: out, Modified: st.Mtim.Sec}, nil
}

func registerCronOps(s *Server, w *WebStack) {
	s.Register(Op{Name: agentproto.OpCronSet, Handle: Typed(func(ctx context.Context, p cronSetParams) (struct{}, error) {
		return struct{}{}, w.SetCron(ctx, agentproto.CronSetParams(p))
	})})
	s.Register(Op{Name: agentproto.OpCronRun, Timeout: cronRunTimeout + 30*time.Second, Handle: Typed(func(ctx context.Context, p cronRunParams) (agentproto.CronRunResult, error) {
		return w.RunCron(ctx, agentproto.CronRunParams(p))
	})})
	s.Register(Op{Name: agentproto.OpCronLog, Handle: Typed(func(ctx context.Context, p cronLogParams) (agentproto.CronLogResult, error) {
		return w.CronLog(ctx, agentproto.CronLogParams(p))
	})})
}
