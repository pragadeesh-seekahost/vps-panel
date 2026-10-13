// Package agentclient is the API-side client for the root agent.
package agentclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type Client struct {
	socket  string
	timeout time.Duration
}

func New(socket string) *Client {
	return &Client{socket: socket, timeout: 2 * time.Minute}
}

// Call runs op with params on the agent and decodes the result into result
// (which may be nil). Agent-side failures are returned as *agentproto.Error.
func (c *Client) Call(ctx context.Context, op string, params, result any) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	req := agentproto.Request{Op: op}
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("encode params: %w", err)
		}
		req.Params = raw
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.socket)
	if err != nil {
		return fmt.Errorf("connect to agent: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	// Unblock reads/writes if the context is cancelled before the deadline.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	// The agent may refuse a caller and close before reading the request, so a
	// failed write still falls through to reading the agent's answer.
	writeErr := json.NewEncoder(conn).Encode(req)
	if writeErr == nil {
		if uc, ok := conn.(*net.UnixConn); ok {
			_ = uc.CloseWrite()
		}
	}
	var resp agentproto.Response
	dec := json.NewDecoder(io.LimitReader(conn, agentproto.MaxMessageBytes))
	if err := dec.Decode(&resp); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if writeErr != nil {
			return fmt.Errorf("send to agent: %w", writeErr)
		}
		return fmt.Errorf("read from agent: %w", err)
	}
	if !resp.OK {
		if resp.Error == nil {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: "agent returned failure without error"}
		}
		return resp.Error
	}
	if result != nil && len(resp.Result) > 0 {
		if err := json.Unmarshal(resp.Result, result); err != nil {
			return fmt.Errorf("decode agent result: %w", err)
		}
	}
	return nil
}
