package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Handler runs one operation. Returning an *agentproto.Error passes its code
// and message to the caller; any other error is reported as "internal" and
// its details are only logged.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

type Op struct {
	Name    string
	Timeout time.Duration
	Handle  Handler
}

// Params is implemented by every operation's parameter struct. Validate must
// reject anything that is not explicitly allowed.
type Params interface {
	Validate() error
}

// NoParams is the parameter type for operations that take none.
type NoParams struct{}

func (NoParams) Validate() error { return nil }

// Typed adapts a strongly typed function into a Handler. Unknown JSON fields
// are rejected and Validate runs before fn is called.
func Typed[P Params, R any](fn func(context.Context, P) (R, error)) Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p P
		if len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&p); err != nil {
				return nil, invalidParams("malformed parameters")
			}
		}
		if err := p.Validate(); err != nil {
			var ae *agentproto.Error
			if errors.As(err, &ae) {
				return nil, ae
			}
			return nil, invalidParams(err.Error())
		}
		return fn(ctx, p)
	}
}

func invalidParams(msg string) *agentproto.Error {
	return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: msg}
}
