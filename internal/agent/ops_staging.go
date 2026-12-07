package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Never as root: tar reads as the source site's user and unpacks as the target's, so a link reaches
// only what the source could read and nothing lands outside the target.

type siteCopyParams agentproto.SiteCopyParams

func (p siteCopyParams) Validate() error {
	if err := stack.ValidSlug(p.From); err != nil {
		return err
	}
	if err := stack.ValidSlug(p.To); err != nil {
		return err
	}
	if p.From == p.To {
		return errors.New("a site cannot be copied onto itself")
	}
	if len(p.Keep) > 10 {
		return errors.New("too many files to keep")
	}
	for _, k := range p.Keep {
		if k == "" || k == "." || k == ".." || strings.ContainsAny(k, "/\x00") || len(k) > 255 {
			return fmt.Errorf("invalid name to keep %q", k)
		}
	}
	return nil
}

func (w *WebStack) proc(ctx context.Context, p Proc) ([]byte, error) {
	if w.Proc != nil {
		return w.Proc(ctx, p)
	}
	return runProc(ctx, p)
}

func treeSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func (w *WebStack) CopySite(ctx context.Context, p agentproto.SiteCopyParams) (agentproto.SiteCopyResult, error) {
	var res agentproto.SiteCopyResult
	fromUID, fromGID, err := w.siteUser(p.From)
	if err != nil {
		return res, err
	}
	toUID, toGID, err := w.siteUser(p.To)
	if err != nil {
		return res, err
	}
	src := w.path(stack.HomeDir(p.From) + "/public")
	toHome := w.path(stack.HomeDir(p.To))
	if _, err := os.Stat(src); err != nil {
		return res, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the website has no public folder to copy"}
	}
	res.Bytes = treeSize(src)
	if err := w.requireFree(stack.HomeDir(p.To), uint64(res.Bytes), "copy the website's files"); err != nil {
		return res, err
	}
	stage := filepath.Join(toHome, ".skp-copy-"+randomHex(6))
	if err := os.Mkdir(stage, 0o750); err != nil {
		return res, err
	}
	moved := false
	defer func() {
		if !moved {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := os.Chown(stage, toUID, toGID); err != nil {
		return res, err
	}
	if err := w.tarCopy(ctx, src, fromUID, fromGID, stage, toUID, toGID); err != nil {
		return res, err
	}
	if err := keepFiles(toHome+"/public", stage, p.Keep); err != nil {
		return res, err
	}
	moved, err = replacePublic(toHome, stage)
	return res, err
}

func (w *WebStack) tarCopy(ctx context.Context, src string, fromUID, fromGID int, stage string, toUID, toGID int) error {
	pr, pw := io.Pipe()
	packErr := make(chan error, 1)
	go func() {
		stderr, err := w.proc(ctx, Proc{Name: "tar", Args: []string{"-C", src, "--one-file-system", "-cf", "-", "."},
			Stdout: pw, UID: fromUID, GID: fromGID, Dir: "/"})
		var ee interface{ ExitCode() int }
		if errors.As(err, &ee) && ee.ExitCode() == 1 {
			err = nil
		}
		if err != nil {
			err = cmdError("reading the website's files", stderr, err)
		}
		_ = pw.CloseWithError(err)
		packErr <- err
	}()
	stderr, err := w.proc(ctx, Proc{Name: "tar", Args: []string{"-C", stage, "-xpf", "-", "--no-same-owner"},
		Stdin: pr, UID: toUID, GID: toGID, Dir: "/"})
	_ = pr.CloseWithError(errors.New("unpacking stopped"))
	if perr := <-packErr; perr != nil {
		return perr
	}
	if err != nil {
		return cmdError("writing the copied files", stderr, err)
	}
	return nil
}

func keepFiles(dst, stage string, keep []string) error {
	for _, k := range keep {
		old := filepath.Join(dst, k)
		if _, err := os.Lstat(old); err != nil {
			continue
		}
		into := filepath.Join(stage, k)
		if err := os.RemoveAll(into); err != nil {
			return err
		}
		if err := os.Rename(old, into); err != nil {
			return err
		}
	}
	return nil
}

func replacePublic(home, stage string) (bool, error) {
	dst := home + "/public"
	old := filepath.Join(home, ".skp-old-"+randomHex(6))
	if _, err := os.Lstat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			return false, err
		}
	}
	if err := os.Rename(stage, dst); err != nil {
		_ = os.Rename(old, dst)
		return false, err
	}
	if err := os.Chmod(dst, 0o750); err != nil {
		return true, err
	}
	_ = os.RemoveAll(old)
	return true, nil
}

func (w *WebStack) sweepCopies() {
	for _, pat := range []string{".skp-copy-*", ".skp-old-*"} {
		m, _ := filepath.Glob(w.path(filepath.Join(stack.HomeDir("*"), pat)))
		for _, d := range m {
			_ = os.RemoveAll(d)
		}
	}
}

func registerStagingOps(s *Server, w *WebStack) {
	w.sweepCopies()
	s.Register(Op{Name: agentproto.OpSiteCopy, Timeout: 2 * time.Hour, Handle: Typed(func(ctx context.Context, p siteCopyParams) (agentproto.SiteCopyResult, error) {
		w.cfgMu.Lock()
		defer w.cfgMu.Unlock()
		return w.CopySite(ctx, agentproto.SiteCopyParams(p))
	})})
}
