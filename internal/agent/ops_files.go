package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// FileOps runs file operations in `skpanel fs-worker` processes started
// with the site user's uid and gid. The agent never opens a site's files
// itself, so even a bug in the path handling would meet the kernel's
// permission checks for that user.
type FileOps struct {
	Stack *WebStack
	// Self is this binary; defaults to os.Executable().
	Self string
	// Spawn starts a worker; tests replace it to run the worker in-process.
	Spawn func(ctx context.Context, root string, uid, gid int) (stdin io.WriteCloser, stdout io.ReadCloser, wait func() error, err error)
}

var fsOps = []string{"list", "stat", "mkdir", "rename", "copy", "delete", "chmod", "extract", "compress"}

func validFSPath(p string) error {
	if len(p) > 4096 || strings.ContainsRune(p, 0) {
		return errors.New("invalid path")
	}
	return nil
}

type fsParams agentproto.FSRequest

func (p fsParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if p.Op != "" && !slices.Contains(fsOps, p.Op) && p.Op != "read" && p.Op != "write" && p.Op != "zip" {
		return fmt.Errorf("unknown file operation %q", p.Op)
	}
	if len(p.Paths) > 10000 {
		return errors.New("too many paths")
	}
	for _, x := range append([]string{p.Path, p.To}, p.Paths...) {
		if err := validFSPath(x); err != nil {
			return err
		}
	}
	return nil
}

func (f *FileOps) self() (string, error) {
	if f.Self != "" {
		return f.Self, nil
	}
	return os.Executable()
}

func (f *FileOps) spawn(ctx context.Context, slug string) (io.WriteCloser, io.ReadCloser, func() error, error) {
	uid, gid, err := f.Stack.siteUser(slug)
	if err != nil {
		return nil, nil, nil, err
	}
	root := f.Stack.path(stack.HomeDir(slug))
	if f.Spawn != nil {
		return f.Spawn(ctx, root, uid, gid)
	}
	self, err := f.self()
	if err != nil {
		return nil, nil, nil, err
	}
	cmd := exec.CommandContext(ctx, self, "fs-worker", "--root", root)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	cmd.Dir = "/"
	var stderr cappedBuffer
	stderr.limit = 4 << 10
	cmd.Stderr = &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}},
		Setsid:     true,
	}
	cmd.WaitDelay = 5 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	wait := func() error {
		if err := cmd.Wait(); err != nil {
			return fmt.Errorf("file worker: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return nil
	}
	return stdin, stdout, wait, nil
}

// fsError turns a worker failure into an agent error.
func fsError(res agentproto.FSResponse) error {
	code := agentproto.CodeInternal
	switch res.Code {
	case "not_found":
		code = agentproto.CodeNotFound
	case "exists", "conflict":
		code = agentproto.CodeConflict
	case "too_large":
		code = agentproto.CodeTooLarge
	case "no_space":
		code = agentproto.CodeNoSpace
	case "invalid":
		code = agentproto.CodeInvalidParams
	case "denied":
		code = agentproto.CodeForbidden
	}
	return &agentproto.Error{Code: code, Message: res.Error}
}

// call sends req (and body, for writes) to a new worker and reads its
// response line. For downloads, out receives the data that follows.
func (f *FileOps) call(ctx context.Context, req agentproto.FSRequest, body io.Reader, out io.Writer) (agentproto.FSResponse, error) {
	stdin, stdout, wait, err := f.spawn(ctx, req.Slug)
	if err != nil {
		return agentproto.FSResponse{}, err
	}
	slug := req.Slug
	req.Slug = ""
	line, _ := json.Marshal(req)
	writeErr := make(chan error, 1)
	go func() {
		_, err := stdin.Write(append(line, '\n'))
		if err == nil && body != nil {
			_, err = io.Copy(stdin, body)
		}
		if cerr := stdin.Close(); err == nil {
			err = cerr
		}
		writeErr <- err
	}()
	br := bufio.NewReaderSize(stdout, 64<<10)
	respLine, readErr := br.ReadBytes('\n')
	var res agentproto.FSResponse
	if readErr == nil {
		readErr = json.Unmarshal(respLine, &res)
	}
	if readErr == nil && res.OK && out != nil {
		_, readErr = io.Copy(out, br)
	}
	_, _ = io.Copy(io.Discard, br)
	werr := <-writeErr
	waitErr := wait()
	switch {
	case readErr != nil:
		return res, fmt.Errorf("file worker for %s: %v (%v)", slug, readErr, waitErr)
	case !res.OK:
		return res, fsError(res)
	case werr != nil && body != nil:
		return res, fmt.Errorf("sending data to the file worker: %w", werr)
	case waitErr != nil:
		return res, waitErr
	}
	return res, nil
}

type siteUsageParams agentproto.SiteUsageParams

func (p siteUsageParams) Validate() error { return stack.ValidSlug(p.Slug) }

func registerFileOps(s *Server, f *FileOps) {
	// The disk space of a site's home, measured by a file worker running
	// as the site's user: it sees only what the site itself can.
	s.Register(Op{Name: agentproto.OpSiteUsage, Timeout: 30 * time.Minute, Handle: Typed(func(ctx context.Context, p siteUsageParams) (agentproto.FSUsage, error) {
		res, err := f.call(ctx, agentproto.FSRequest{Slug: p.Slug, Op: "usage"}, nil, nil)
		if err != nil {
			return agentproto.FSUsage{}, err
		}
		if res.Usage == nil {
			return agentproto.FSUsage{}, errors.New("the file worker did not measure the folder")
		}
		return *res.Usage, nil
	})})
	s.Register(Op{Name: agentproto.OpFS, Timeout: 30 * time.Minute, Handle: Typed(func(ctx context.Context, p fsParams) (agentproto.FSResponse, error) {
		if !slices.Contains(fsOps, p.Op) {
			return agentproto.FSResponse{}, invalidParams("unknown file operation")
		}
		return f.call(ctx, agentproto.FSRequest(p), nil, nil)
	})})
	s.Register(Op{Name: agentproto.OpFSRead, Timeout: 2 * time.Hour, Download: TypedDownload(func(ctx context.Context, p fsParams, w io.Writer) (agentproto.FSResponse, error) {
		p.Op = "read"
		return f.call(ctx, agentproto.FSRequest(p), nil, w)
	})})
	s.Register(Op{Name: agentproto.OpFSZip, Timeout: 2 * time.Hour, Download: TypedDownload(func(ctx context.Context, p fsParams, w io.Writer) (agentproto.FSResponse, error) {
		p.Op = "zip"
		return f.call(ctx, agentproto.FSRequest(p), nil, w)
	})})
	s.Register(Op{Name: agentproto.OpFSWrite, Timeout: 2 * time.Hour, Upload: TypedUpload(func(ctx context.Context, p fsParams, r io.Reader) (agentproto.FSResponse, error) {
		if p.Size > 0 {
			if err := f.Stack.requireFree(stack.HomeDir(p.Slug), uint64(p.Size), "upload this file"); err != nil {
				return agentproto.FSResponse{}, err
			}
		}
		p.Op = "write"
		return f.call(ctx, agentproto.FSRequest(p), r, nil)
	})})
}
