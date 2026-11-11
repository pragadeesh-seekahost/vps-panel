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

// Handler runs one operation. Returning an *agentproto.Error passes its code
// and message to the caller; any other error is reported as "internal" and
// its details are only logged.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

// UploadHandler runs an operation that receives a data stream after its
// parameters (file uploads, database imports).
type UploadHandler func(ctx context.Context, params json.RawMessage, r io.Reader) (any, error)

// DownloadHandler runs an operation that sends a data stream (file
// downloads, database dumps). Nothing written before an error is returned
// reaches the caller as data: the error is reported instead.
type DownloadHandler func(ctx context.Context, params json.RawMessage, w io.Writer) (any, error)

// Op is one operation. Exactly one of Handle, Upload and Download is set.
type Op struct {
	Name     string
	Timeout  time.Duration
	Handle   Handler
	Upload   UploadHandler
	Download DownloadHandler
	// Interactive ops keep the connection for a two-way session (terminals).
	Interactive InteractiveHandler
}

// Params is implemented by every operation's parameter struct. Validate must
// reject anything that is not explicitly allowed.
type Params interface {
	Validate() error
}

// NoParams is the parameter type for operations that take none.
type NoParams struct{}

func (NoParams) Validate() error { return nil }

// decodeParams decodes and validates parameters strictly: unknown JSON
// fields are rejected and Validate must pass.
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

// Typed adapts a strongly typed function into a Handler. Unknown JSON fields
// are rejected and Validate runs before fn is called.
func Typed[P Params, R any](fn func(context.Context, P) (R, error)) Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := decodeParams[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p)
	}
}

// TypedUpload is Typed for operations that receive a data stream.
func TypedUpload[P Params, R any](fn func(context.Context, P, io.Reader) (R, error)) UploadHandler {
	return func(ctx context.Context, raw json.RawMessage, r io.Reader) (any, error) {
		p, err := decodeParams[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p, r)
	}
}

// TypedDownload is Typed for operations that send a data stream.
func TypedDownload[P Params, R any](fn func(context.Context, P, io.Writer) (R, error)) DownloadHandler {
	return func(ctx context.Context, raw json.RawMessage, w io.Writer) (any, error) {
		p, err := decodeParams[P](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p, w)
	}
}

// InteractiveHandler validates its parameters, prepares the session and
// calls open, which answers OK and returns the connection for the session.
// An error returned before open is called is sent to the caller as usual.
type InteractiveHandler func(ctx context.Context, raw json.RawMessage, open func() (io.ReadWriter, error)) error

// TypedInteractive is Typed for interactive operations.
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

// profileFree are the operations that work without a distribution profile:
// signing in, reading logs and files, the root terminal, support bundles
// and panel updates (which may bring support for the system).
var profileFree = []string{"system.", "auth.", "update.", "support.", "logs.", "fs.", "terminal.root"}

// requireProfile makes every other operation answer with why the system is
// not supported, instead of guessing at its packages and paths.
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
