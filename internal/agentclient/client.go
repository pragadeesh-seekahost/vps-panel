// Package agentclient is the API-side client for the root agent.
package agentclient

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// ErrUnavailable marks a call the agent never answered.
var ErrUnavailable = errors.New("the panel agent is not responding")

func unavailable(what string, err error) error {
	return fmt.Errorf("%w (%s: %w)", ErrUnavailable, what, err)
}

type Client struct {
	socket        string
	timeout       time.Duration
	streamTimeout time.Duration
}

func New(socket string) *Client {
	return &Client{socket: socket, timeout: 2 * time.Minute, streamTimeout: 2 * time.Hour}
}

// conn is one agent connection with its deadline tied to ctx.
type conn struct {
	net.Conn
	stop func() bool
}

func (c *Client) dial(ctx context.Context, def time.Duration) (context.Context, context.CancelFunc, *conn, error) {
	cancel := context.CancelFunc(func() {})
	if _, ok := ctx.Deadline(); !ok {
		ctx, cancel = context.WithTimeout(ctx, def)
	}
	var d net.Dialer
	nc, err := d.DialContext(ctx, "unix", c.socket)
	if err != nil {
		cancel()
		return nil, nil, nil, unavailable("connect", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = nc.SetDeadline(dl)
	}
	// Unblock reads/writes if the context is cancelled before the deadline.
	stop := context.AfterFunc(ctx, func() { _ = nc.SetDeadline(time.Now()) })
	return ctx, cancel, &conn{Conn: nc, stop: stop}, nil
}

func (c *conn) close() {
	c.stop()
	c.Close()
}

func (c *conn) closeWrite() {
	if uc, ok := c.Conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
}

func encodeRequest(op string, params any) (agentproto.Request, error) {
	req := agentproto.Request{Op: op}
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return req, fmt.Errorf("encode params: %w", err)
		}
		req.Params = raw
	}
	return req, nil
}

// readResponse decodes one response and turns a failure into an error.
func readResponse(ctx context.Context, r io.Reader, result any, writeErr error) error {
	var resp agentproto.Response
	if err := json.NewDecoder(io.LimitReader(r, agentproto.MaxMessageBytes)).Decode(&resp); err != nil {
		if ctx.Err() != nil {
			return unavailable("wait", ctx.Err())
		}
		if writeErr != nil {
			return unavailable("send", writeErr)
		}
		return unavailable("read", err)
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

// Call runs op with params on the agent and decodes the result into result
// (which may be nil). Agent-side failures are returned as *agentproto.Error.
func (c *Client) Call(ctx context.Context, op string, params, result any) error {
	req, err := encodeRequest(op, params)
	if err != nil {
		return err
	}
	ctx, cancel, cn, err := c.dial(ctx, c.timeout)
	if err != nil {
		return err
	}
	defer cancel()
	defer cn.close()
	// The agent may refuse a caller and close before reading the request, so a
	// failed write still falls through to reading the agent's answer.
	writeErr := json.NewEncoder(cn).Encode(req)
	if writeErr == nil {
		cn.closeWrite()
	}
	return readResponse(ctx, cn, result, writeErr)
}

// Upload runs a streaming op that receives r's content after params.
func (c *Client) Upload(ctx context.Context, op string, params any, r io.Reader, result any) error {
	req, err := encodeRequest(op, params)
	if err != nil {
		return err
	}
	ctx, cancel, cn, err := c.dial(ctx, c.streamTimeout)
	if err != nil {
		return err
	}
	defer cancel()
	defer cn.close()

	// Read the answer concurrently: the agent may reject the request (bad
	// parameters, no space) before consuming the stream.
	answer := make(chan error, 1)
	go func() { answer <- readResponse(ctx, cn, result, nil) }()

	bw := bufio.NewWriterSize(cn, 64<<10)
	writeErr := json.NewEncoder(bw).Encode(req)
	if writeErr == nil {
		fw := agentproto.NewFrameWriter(bw)
		buf := make([]byte, agentproto.MaxFrame)
		var readErr error
		for writeErr == nil {
			n, err := r.Read(buf)
			if n > 0 {
				_, writeErr = fw.Write(buf[:n])
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				readErr = err
				break
			}
		}
		if readErr != nil {
			// Abort without an end frame: the agent sees a cut-short stream.
			cn.closeWrite()
			<-answer
			return fmt.Errorf("reading upload: %w", readErr)
		}
		if writeErr == nil {
			writeErr = fw.Close()
		}
		if writeErr == nil {
			writeErr = bw.Flush()
		}
	}
	cn.closeWrite()
	err = <-answer
	var ae *agentproto.Error
	if errors.As(err, &ae) || writeErr == nil {
		return err
	}
	if err == nil {
		return unavailable("send", writeErr)
	}
	return err
}

// Download runs a streaming op and copies its data into w. The header error
// (before any data) and the trailer error (after) are both reported.
func (c *Client) Download(ctx context.Context, op string, params any, w io.Writer, result any) error {
	req, err := encodeRequest(op, params)
	if err != nil {
		return err
	}
	ctx, cancel, cn, err := c.dial(ctx, c.streamTimeout)
	if err != nil {
		return err
	}
	defer cancel()
	defer cn.close()
	writeErr := json.NewEncoder(cn).Encode(req)
	if writeErr == nil {
		cn.closeWrite()
	}
	br := bufio.NewReaderSize(cn, 64<<10)
	var hdr agentproto.Response
	dec := json.NewDecoder(br)
	if err := dec.Decode(&hdr); err != nil {
		if ctx.Err() != nil {
			return unavailable("wait", ctx.Err())
		}
		return unavailable("read", err)
	}
	if !hdr.OK {
		if hdr.Error == nil {
			return &agentproto.Error{Code: agentproto.CodeInternal, Message: "agent returned failure without error"}
		}
		return hdr.Error
	}
	rest := agentproto.AfterJSON(dec, br)
	fr := agentproto.NewFrameReader(rest)
	if _, err := io.Copy(w, fr); err != nil {
		return fmt.Errorf("receiving from agent: %w", err)
	}
	return readResponse(ctx, rest, result, nil)
}

// Session is a two-way connection to an interactive op (a terminal).
type Session struct {
	io.Reader
	conn *conn
	done context.CancelFunc
}

func (s *Session) Write(p []byte) (int, error) { return s.conn.Write(p) }

// Close ends the session; the agent then stops what it started.
func (s *Session) Close() error {
	s.conn.close()
	s.done()
	return nil
}

// Interactive opens an interactive op. The session lasts until it is closed
// or ctx ends; errors before the session starts are returned as usual.
func (c *Client) Interactive(ctx context.Context, op string, params any) (io.ReadWriteCloser, error) {
	req, err := encodeRequest(op, params)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	var d net.Dialer
	dialCtx, dialCancel := context.WithTimeout(ctx, 30*time.Second)
	defer dialCancel()
	nc, err := d.DialContext(dialCtx, "unix", c.socket)
	if err != nil {
		cancel()
		return nil, unavailable("connect", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = nc.SetDeadline(time.Now()) })
	cn := &conn{Conn: nc, stop: stop}
	_ = nc.SetDeadline(time.Now().Add(30 * time.Second))
	if err := json.NewEncoder(cn).Encode(req); err != nil {
		cn.close()
		cancel()
		return nil, unavailable("send", err)
	}
	br := bufio.NewReaderSize(cn, 32<<10)
	dec := json.NewDecoder(br)
	var hdr agentproto.Response
	if err := dec.Decode(&hdr); err != nil {
		cn.close()
		cancel()
		return nil, fmt.Errorf("read from agent: %w", err)
	}
	if !hdr.OK {
		cn.close()
		cancel()
		if hdr.Error == nil {
			return nil, &agentproto.Error{Code: agentproto.CodeInternal, Message: "agent returned failure without error"}
		}
		return nil, hdr.Error
	}
	_ = nc.SetDeadline(time.Time{})
	return &Session{Reader: agentproto.AfterJSON(dec, br), conn: cn, done: cancel}, nil
}
