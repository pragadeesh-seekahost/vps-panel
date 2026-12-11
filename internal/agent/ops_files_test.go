//go:build linux

package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fsworker"
)

func inProcess(_ context.Context, root string, _, _ int) (io.WriteCloser, io.ReadCloser, func() error, error) {
	w, err := fsworker.Open(root)
	if err != nil {
		return nil, nil, nil, err
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := w.Serve(inR, outW)
		_, _ = io.Copy(io.Discard, inR)
		outW.CloseWithError(err)
		w.Close()
		done <- err
	}()
	return inW, outR, func() error { return <-done }, nil
}

func TestFileOpsThroughAgent(t *testing.T) {
	ws, fsys := newTestStack(t)
	fsys.users["s_shop"] = true
	home := filepath.Join(ws.Root, "home", "s_shop", "public")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	fo := &FileOps{Stack: ws, Spawn: inProcess}
	c := startAgentOps(t, func(s *Server) { registerFileOps(s, fo) }, self())
	ctx := context.Background()

	data := bytes.Repeat([]byte("0123456789"), 300_000)
	var res agentproto.FSResponse
	if err := c.Upload(ctx, agentproto.OpFSWrite, agentproto.FSRequest{Slug: "shop", Path: "public/big.bin"}, bytes.NewReader(data), &res); err != nil {
		t.Fatal(err)
	}
	if res.Entry == nil || res.Entry.Size != int64(len(data)) {
		t.Fatalf("upload result %+v", res)
	}
	var got bytes.Buffer
	if err := c.Download(ctx, agentproto.OpFSRead, agentproto.FSRequest{Slug: "shop", Path: "public/big.bin"}, &got, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), data) {
		t.Fatal("download differs from upload")
	}
	if err := c.Call(ctx, agentproto.OpFS, agentproto.FSRequest{Slug: "shop", Op: "list", Path: "public"}, &res); err != nil || len(res.Entries) != 1 {
		t.Fatalf("list: %+v %v", res, err)
	}
	err := c.Download(ctx, agentproto.OpFSRead, agentproto.FSRequest{Slug: "shop", Path: "public/missing"}, &got, nil)
	if code := agentCode(t, err); code != agentproto.CodeNotFound {
		t.Errorf("missing file code %s", code)
	}
	err = c.Upload(ctx, agentproto.OpFSWrite, agentproto.FSRequest{Slug: "shop", Path: "public/big.bin"}, strings.NewReader("x"), nil)
	if code := agentCode(t, err); code != agentproto.CodeConflict {
		t.Errorf("overwrite code %s", code)
	}
	err = c.Call(ctx, agentproto.OpFS, agentproto.FSRequest{Slug: "shop", Op: "write", Path: "public/x"}, nil)
	if code := agentCode(t, err); code != agentproto.CodeInvalidParams {
		t.Errorf("write through fs.op code %s", code)
	}
	var zipped bytes.Buffer
	if err := c.Download(ctx, agentproto.OpFSZip, agentproto.FSRequest{Slug: "shop", Paths: []string{"public"}}, &zipped, nil); err != nil || zipped.Len() < 1000 {
		t.Fatalf("zip: %d bytes, %v", zipped.Len(), err)
	}
	err = c.Call(ctx, agentproto.OpFS, agentproto.FSRequest{Slug: "other", Op: "list"}, nil)
	if code := agentCode(t, err); code != agentproto.CodeNotFound {
		t.Errorf("unknown site code %s", code)
	}
}

type cutReader struct{ left int }

func (r *cutReader) Read(p []byte) (int, error) {
	if r.left == 0 {
		return 0, errors.New("the browser went away")
	}
	n := min(len(p), r.left)
	r.left -= n
	return copy(p, bytes.Repeat([]byte("x"), n)), nil
}

func TestCutUploadKeepsTheFile(t *testing.T) {
	ws, fsys := newTestStack(t)
	fsys.users["s_shop"] = true
	public := filepath.Join(ws.Root, "home", "s_shop", "public")
	if err := os.MkdirAll(public, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(public, "index.php"), []byte("<?php echo 'whole site';"), 0o644); err != nil {
		t.Fatal(err)
	}
	fo := &FileOps{Stack: ws, Spawn: inProcess}
	c := startAgentOps(t, func(s *Server) { registerFileOps(s, fo) }, self())
	for _, overwrite := range []bool{true, false} {
		name := map[bool]string{true: "index.php", false: "new.php"}[overwrite]
		err := c.Upload(context.Background(), agentproto.OpFSWrite, agentproto.FSRequest{Slug: "shop", Path: "public/" + name, Overwrite: overwrite},
			&cutReader{left: 1 << 20}, nil)
		if err == nil {
			t.Fatalf("a cut upload of %s succeeded", name)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(public, "index.php")); string(b) != "<?php echo 'whole site';" {
		t.Fatalf("a cut upload replaced the file with %d bytes", len(b))
	}
	left, _ := os.ReadDir(public)
	if len(left) != 1 {
		t.Fatalf("left behind: %v", left)
	}
}
