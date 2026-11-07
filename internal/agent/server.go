// Package agent is the root-privileged half of the panel. It exposes a fixed
// allow-list of typed operations on a Unix socket and refuses every caller
// except root and the panel's own system user.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

const (
	defaultOpTimeout = 30 * time.Second
	readTimeout      = 10 * time.Second
)

type Server struct {
	log         *slog.Logger
	allowedUIDs map[uint32]bool
	ops         map[string]Op
}

func NewServer(log *slog.Logger, allowedUIDs ...uint32) *Server {
	s := &Server{log: log, allowedUIDs: map[uint32]bool{}, ops: map[string]Op{}}
	for _, uid := range allowedUIDs {
		s.allowedUIDs[uid] = true
	}
	return s
}

func (s *Server) Register(op Op) {
	if _, dup := s.ops[op.Name]; dup {
		panic("agent: duplicate op " + op.Name)
	}
	if op.Timeout == 0 {
		op.Timeout = defaultOpTimeout
	}
	s.ops[op.Name] = op
}

// Listen creates the agent socket at path, replacing a stale one, owned by
// root and the given group with mode 0660. gid < 0 leaves the group as is.
func Listen(path string, gid int) (*net.UnixListener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove stale socket: %w", err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	if gid >= 0 {
		if err := os.Chown(path, -1, gid); err != nil {
			ln.Close()
			return nil, fmt.Errorf("chown socket: %w", err)
		}
	}
	if err := os.Chmod(path, 0o660); err != nil {
		ln.Close()
		return nil, fmt.Errorf("chmod socket: %w", err)
	}
	return ln, nil
}

// Serve accepts connections until ctx is cancelled, then waits for in-flight
// operations to finish.
func (s *Server) Serve(ctx context.Context, ln *net.UnixListener) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	for {
		conn, err := ln.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.handle(ctx, conn)
		}()
	}
}

func (s *Server) handle(ctx context.Context, conn *net.UnixConn) {
	defer conn.Close()
	uid, pid, err := peerUID(conn)
	if err != nil {
		s.log.Error("peer credentials unavailable", "err", err)
		return
	}
	log := s.log.With("peer_uid", uid, "peer_pid", pid)
	if !s.allowedUIDs[uid] {
		log.Warn("rejected agent connection from unauthorised uid")
		s.write(conn, log, nil, &agentproto.Error{Code: agentproto.CodeForbidden, Message: "caller not permitted"})
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	var req agentproto.Request
	dec := json.NewDecoder(io.LimitReader(conn, agentproto.MaxMessageBytes))
	if err := dec.Decode(&req); err != nil {
		s.write(conn, log, nil, &agentproto.Error{Code: agentproto.CodeInvalidRequest, Message: "malformed request"})
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	op, ok := s.ops[req.Op]
	if !ok {
		log.Warn("unknown op", "op", req.Op)
		s.write(conn, log, nil, &agentproto.Error{Code: agentproto.CodeUnknownOp, Message: "unknown operation"})
		return
	}
	log = log.With("op", op.Name)

	opCtx, cancel := context.WithTimeout(ctx, op.Timeout)
	defer cancel()
	// A stalled peer must not hold a stream open past the op's timeout.
	stopDeadline := context.AfterFunc(opCtx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stopDeadline()
	start := time.Now()
	var result any
	switch {
	case op.Upload != nil:
		fr := agentproto.NewFrameReader(agentproto.AfterJSON(dec, conn))
		result, err = op.Upload(opCtx, req.Params, fr)
		if err == nil && !fr.Done() {
			// The handler stopped early; the stream must still be complete.
			if derr := fr.Drain(); derr != nil {
				err = &agentproto.Error{Code: agentproto.CodeInvalidRequest, Message: "upload was cut short"}
			}
		}
	case op.Download != nil:
		s.download(opCtx, conn, log, op, req.Params, start)
		return
	case op.Interactive != nil:
		s.interactive(opCtx, conn, dec, log, op, req.Params, start)
		return
	default:
		result, err = op.Handle(opCtx, req.Params)
	}
	dur := time.Since(start)
	if err != nil {
		ae := s.opError(opCtx, log, err, dur)
		s.write(conn, log, nil, ae)
		return
	}
	log.Info("op finished", "ok", true, "duration", dur)
	s.write(conn, log, result, nil)
}

// opError converts a handler error into what the caller is told.
func (s *Server) opError(ctx context.Context, log *slog.Logger, err error, dur time.Duration) *agentproto.Error {
	var ae *agentproto.Error
	switch {
	case errors.As(err, &ae):
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		ae = &agentproto.Error{Code: agentproto.CodeTimeout, Message: "operation timed out"}
	default:
		log.Error("op failed", "err", err, "duration", dur)
		ae = &agentproto.Error{Code: agentproto.CodeInternal, Message: "operation failed"}
	}
	log.Info("op finished", "ok", false, "code", ae.Code, "duration", dur)
	return ae
}

// lazyHeader writes the OK response header before the first data frame, so
// a handler that fails before producing data reports a plain error.
type lazyHeader struct {
	conn    net.Conn
	fw      *agentproto.FrameWriter
	started bool
	err     error
}

func (l *lazyHeader) start() error {
	if l.started {
		return l.err
	}
	l.started = true
	_ = l.conn.SetWriteDeadline(time.Time{})
	l.err = json.NewEncoder(l.conn).Encode(agentproto.Response{OK: true})
	return l.err
}

func (l *lazyHeader) Write(p []byte) (int, error) {
	if err := l.start(); err != nil {
		return 0, err
	}
	return l.fw.Write(p)
}

func (s *Server) download(ctx context.Context, conn *net.UnixConn, log *slog.Logger, op Op, params json.RawMessage, start time.Time) {
	lw := &lazyHeader{conn: conn, fw: agentproto.NewFrameWriter(conn)}
	result, err := op.Download(ctx, params, lw)
	dur := time.Since(start)
	var ae *agentproto.Error
	if err != nil {
		ae = s.opError(ctx, log, err, dur)
		if !lw.started {
			s.write(conn, log, nil, ae)
			return
		}
	} else {
		log.Info("op finished", "ok", true, "duration", dur)
	}
	if err := lw.start(); err != nil {
		log.Warn("write stream header", "err", err)
		return
	}
	if err := lw.fw.Close(); err != nil {
		log.Warn("end stream", "err", err)
		return
	}
	s.write(conn, log, result, ae)
}

// interactive runs a two-way session. Once the handler opens it, the
// connection belongs to the session until either side closes it.
func (s *Server) interactive(ctx context.Context, conn *net.UnixConn, dec *json.Decoder, log *slog.Logger, op Op, params json.RawMessage, start time.Time) {
	opened := false
	open := func() (io.ReadWriter, error) {
		if opened {
			return nil, errors.New("session already open")
		}
		opened = true
		_ = conn.SetWriteDeadline(time.Time{})
		if err := json.NewEncoder(conn).Encode(agentproto.Response{OK: true}); err != nil {
			return nil, err
		}
		return struct {
			io.Reader
			io.Writer
		}{agentproto.AfterJSON(dec, conn), conn}, nil
	}
	err := op.Interactive(ctx, params, open)
	dur := time.Since(start)
	if !opened {
		if err == nil {
			err = errors.New("session was not opened")
		}
		s.write(conn, log, nil, s.opError(ctx, log, err, dur))
		return
	}
	if err != nil {
		log.Warn("session ended with an error", "err", err, "duration", dur)
		return
	}
	log.Info("session ended", "duration", dur)
}

func (s *Server) write(conn net.Conn, log *slog.Logger, result any, opErr *agentproto.Error) {
	resp := agentproto.Response{OK: opErr == nil, Error: opErr}
	if opErr == nil && result != nil {
		raw, err := json.Marshal(result)
		if err != nil {
			log.Error("encode result", "err", err)
			resp = agentproto.Response{Error: &agentproto.Error{Code: agentproto.CodeInternal, Message: "operation failed"}}
		} else {
			resp.Result = raw
		}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(readTimeout))
	if err := json.NewEncoder(conn).Encode(resp); err != nil {
		log.Warn("write response", "err", err)
	}
}
