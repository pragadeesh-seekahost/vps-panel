package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type sizeParams struct {
	Size int  `json:"size"`
	Fail bool `json:"fail"`
}

func (p sizeParams) Validate() error {
	if p.Size < 0 {
		return errors.New("negative size")
	}
	return nil
}

type sumResult struct {
	Bytes int    `json:"bytes"`
	Sum   string `json:"sum"`
}

func streamOps(payload []byte) func(*Server) {
	return func(s *Server) {
		s.Register(Op{Name: "test.upload", Upload: TypedUpload(func(_ context.Context, p sizeParams, r io.Reader) (sumResult, error) {
			h := sha256.New()
			n, err := io.Copy(h, r)
			if err != nil {
				return sumResult{}, err
			}
			if p.Fail {
				return sumResult{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "rejected after reading"}
			}
			return sumResult{Bytes: int(n), Sum: hex.EncodeToString(h.Sum(nil))}, nil
		})})
		s.Register(Op{Name: "test.early", Upload: TypedUpload(func(context.Context, sizeParams, io.Reader) (sumResult, error) {
			return sumResult{}, &agentproto.Error{Code: agentproto.CodeForbidden, Message: "no thanks"}
		})})
		s.Register(Op{Name: "test.download", Download: TypedDownload(func(_ context.Context, p sizeParams, w io.Writer) (sumResult, error) {
			if p.Size == 0 && p.Fail {
				return sumResult{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "no such file"}
			}
			if _, err := w.Write(payload[:p.Size]); err != nil {
				return sumResult{}, err
			}
			if p.Fail {
				return sumResult{}, errors.New("disk read error")
			}
			return sumResult{Bytes: p.Size}, nil
		})})
	}
}

func TestStreamUpload(t *testing.T) {
	c := startAgentOps(t, streamOps(nil), self())
	data := make([]byte, 5<<20+3)
	_, _ = rand.Read(data)
	var res sumResult
	if err := c.Upload(context.Background(), "test.upload", sizeParams{}, bytes.NewReader(data), &res); err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(data)
	if res.Bytes != len(data) || res.Sum != hex.EncodeToString(want[:]) {
		t.Fatalf("result %+v", res)
	}
	// Empty upload.
	if err := c.Upload(context.Background(), "test.upload", sizeParams{}, strings.NewReader(""), &res); err != nil || res.Bytes != 0 {
		t.Fatalf("empty: %+v %v", res, err)
	}
	// Errors before and after the stream reach the caller.
	err := c.Upload(context.Background(), "test.upload", sizeParams{Fail: true}, bytes.NewReader(data), nil)
	if code := agentCode(t, err); code != agentproto.CodeInvalidParams {
		t.Fatalf("code %s", code)
	}
	err = c.Upload(context.Background(), "test.early", sizeParams{}, bytes.NewReader(data), nil)
	if code := agentCode(t, err); code != agentproto.CodeForbidden {
		t.Fatalf("code %s", code)
	}
	err = c.Upload(context.Background(), "test.upload", sizeParams{Size: -1}, bytes.NewReader(data), nil)
	if code := agentCode(t, err); code != agentproto.CodeInvalidParams {
		t.Fatalf("invalid params code %s", code)
	}
}

type failingReader struct{ n int }

func (f *failingReader) Read(p []byte) (int, error) {
	if f.n > 1<<20 {
		return 0, errors.New("browser went away")
	}
	f.n += len(p)
	return len(p), nil
}

func TestStreamUploadAbortIsNotSuccess(t *testing.T) {
	c := startAgentOps(t, streamOps(nil), self())
	err := c.Upload(context.Background(), "test.upload", sizeParams{}, &failingReader{}, nil)
	if err == nil || !strings.Contains(err.Error(), "browser went away") {
		t.Fatalf("err = %v", err)
	}
}

func TestStreamDownload(t *testing.T) {
	payload := make([]byte, 3<<20)
	_, _ = rand.Read(payload)
	c := startAgentOps(t, streamOps(payload), self())
	var buf bytes.Buffer
	var res sumResult
	if err := c.Download(context.Background(), "test.download", sizeParams{Size: len(payload)}, &buf, &res); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), payload) || res.Bytes != len(payload) {
		t.Fatal("payload differs")
	}
	buf.Reset()
	if err := c.Download(context.Background(), "test.download", sizeParams{}, &buf, &res); err != nil || buf.Len() != 0 {
		t.Fatalf("empty download: %v", err)
	}
	// Error before data: plain error, nothing written.
	err := c.Download(context.Background(), "test.download", sizeParams{Fail: true}, &buf, nil)
	if code := agentCode(t, err); code != agentproto.CodeNotFound || buf.Len() != 0 {
		t.Fatalf("code %s, %d bytes", code, buf.Len())
	}
	// Error after data: reported by the trailer.
	err = c.Download(context.Background(), "test.download", sizeParams{Size: 1000, Fail: true}, &buf, nil)
	if code := agentCode(t, err); code != agentproto.CodeInternal {
		t.Fatalf("mid-stream failure code %s", code)
	}
}
