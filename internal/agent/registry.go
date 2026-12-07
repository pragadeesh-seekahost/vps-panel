package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type Handler func(ctx context.Context, params json.RawMessage) (any, error)

type UploadHandler func(ctx context.Context, params json.RawMessage, r io.Reader) (any, error)

type DownloadHandler func(ctx context.Context, params json.RawMessage, w io.Writer) (any, error)

type Op struct {
	Name        string
	Timeout     time.Duration
	Handle      Handler
	Upload      UploadHandler
	Download    DownloadHandler
	Interactive InteractiveHandler
}

type Params interface {
	Validate() error
}

type NoParams struct{}

func (NoParams) Validate() error { return nil }

func decodeParams[P Params](raw json.RawMessage) (P, error) {
	var p P
	if len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return p, invalidParams("malformed parameters")
		}
	}
	if err := p.Validate(); err != nil {
		var ae *agentproto.Error
		if errors.As(err, &ae) {
			return p, ae
		}
		return p, invalidParams(err.Error())
	}
	return p, nil
}

func Typed[P Params, R any](fn func(context.Context, P) (R, error)) Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := decodeParams[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p)
	}
}

func TypedUpload[P Params, R any](fn func(context.Context, P, io.Reader) (R, error)) UploadHandler {
	return func(ctx context.Context, raw json.RawMessage, r io.Reader) (any, error) {
		p, err := decodeParams[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p, r)
	}
}

func TypedDownload[P Params, R any](fn func(context.Context, P, io.Writer) (R, error)) DownloadHandler {
	return func(ctx context.Context, raw json.RawMessage, w io.Writer) (any, error) {
		p, err := decodeParams[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p, w)
	}
}

type InteractiveHandler func(ctx context.Context, raw json.RawMessage, open func() (io.ReadWriter, error)) error

func TypedInteractive[P Params](fn func(context.Context, P, func() (io.ReadWriter, error)) error) InteractiveHandler {
	return func(ctx context.Context, raw json.RawMessage, open func() (io.ReadWriter, error)) error {
		p, err := decodeParams[P](raw)
		if err != nil {
			return err
		}
		return fn(ctx, p, open)
	}
}

func invalidParams(msg string) *agentproto.Error {
	return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: msg}
}

var profileFree = []string{"system.", "auth.", "update.", "support.", "logs.", "fs.", "terminal.root"}

func (s *Server) requireProfile(reason error) {
	refuse := &agentproto.Error{Code: agentproto.CodeUnsupported, Message: reason.Error()}
	for name, op := range s.ops {
		free := false
		for _, prefix := range profileFree {
			free = free || strings.HasPrefix(name, prefix)
		}
		if free {
			continue
		}
		if op.Handle != nil {
			op.Handle = func(context.Context, json.RawMessage) (any, error) { return nil, refuse }
		}
		if op.Upload != nil {
			op.Upload = func(context.Context, json.RawMessage, io.Reader) (any, error) { return nil, refuse }
		}
		if op.Download != nil {
			op.Download = func(context.Context, json.RawMessage, io.Writer) (any, error) { return nil, refuse }
		}
		if op.Interactive != nil {
			op.Interactive = func(context.Context, json.RawMessage, func() (io.ReadWriter, error)) error { return refuse }
		}
		s.ops[name] = op
	}
}
