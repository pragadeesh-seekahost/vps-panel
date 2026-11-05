// Package fastcgi is a small FastCGI client: it sends one HTTP request to a
// FastCGI responder (PHP-FPM) and streams the response back.
package fastcgi

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

const (
	version1 = 1

	typeBeginRequest = 1
	typeEndRequest   = 3
	typeParams       = 4
	typeStdin        = 5
	typeStdout       = 6
	typeStderr       = 7

	roleResponder = 1
	maxContent    = 65535
	requestID     = 1
)

// Client talks to one FastCGI server.
type Client struct {
	// Dial opens a connection to the server.
	Dial func(ctx context.Context) (net.Conn, error)
	// Stderr receives what the application writes to its error stream
	// (truncated to a few KB per request); it may be nil.
	Stderr func(msg string)
}

// Serve runs the request described by env (CGI variables) with body as its
// input, and writes the application's response to w.
func (c *Client) Serve(ctx context.Context, w http.ResponseWriter, env map[string]string, body io.Reader) error {
	conn, err := c.Dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	// Input is written while the response is read, so an application that
	// answers before reading all of its input cannot deadlock us.
	writeErr := make(chan error, 1)
	go func() {
		writeErr <- writeRequest(conn, env, body)
	}()

	r := &streamReader{br: bufio.NewReaderSize(conn, 64<<10)}
	err = readResponse(r, w)
	if r.stderr.Len() > 0 && c.Stderr != nil {
		c.Stderr(r.stderr.String())
	}
	// The response is complete (or failed); the application may not have
	// read all of its input, which is not an error. The input must not be
	// read once the caller returns, so wait for the writer to stop.
	conn.Close()
	<-writeErr
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func writeRequest(conn net.Conn, env map[string]string, body io.Reader) error {
	bw := bufio.NewWriterSize(conn, 64<<10)
	begin := [8]byte{0, roleResponder, 0}
	if err := writeRecord(bw, typeBeginRequest, begin[:]); err != nil {
		return err
	}
	var params []byte
	for k, v := range env {
		params = appendPair(params, k, v)
	}
	for len(params) > 0 {
		n := min(len(params), maxContent)
		if err := writeRecord(bw, typeParams, params[:n]); err != nil {
			return err
		}
		params = params[n:]
	}
	if err := writeRecord(bw, typeParams, nil); err != nil {
		return err
	}
	if body != nil {
		buf := make([]byte, maxContent)
		for {
			n, err := body.Read(buf)
			if n > 0 {
				if werr := writeRecord(bw, typeStdin, buf[:n]); werr != nil {
					return werr
				}
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
		}
	}
	if err := writeRecord(bw, typeStdin, nil); err != nil {
		return err
	}
	return bw.Flush()
}

func writeRecord(w io.Writer, typ byte, content []byte) error {
	pad := (8 - len(content)%8) % 8
	h := [8]byte{version1, typ, 0, requestID}
	binary.BigEndian.PutUint16(h[4:], uint16(len(content)))
	h[6] = byte(pad)
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	if _, err := w.Write(content); err != nil {
		return err
	}
	var zeros [8]byte
	_, err := w.Write(zeros[:pad])
	return err
}

func appendLen(b []byte, n int) []byte {
	if n < 128 {
		return append(b, byte(n))
	}
	return binary.BigEndian.AppendUint32(b, uint32(n)|1<<31)
}

func appendPair(b []byte, k, v string) []byte {
	b = appendLen(b, len(k))
	b = appendLen(b, len(v))
	return append(append(b, k...), v...)
}

// streamReader yields the application's output stream, collecting its
// error stream on the side, until the end of the request.
type streamReader struct {
	br     *bufio.Reader
	left   int // bytes of the current stdout record not read yet
	pad    int
	done   bool
	stderr strings.Builder
}

func (s *streamReader) Read(p []byte) (int, error) {
	for s.left == 0 {
		if s.done {
			return 0, io.EOF
		}
		if s.pad > 0 {
			if _, err := s.br.Discard(s.pad); err != nil {
				return 0, err
			}
			s.pad = 0
		}
		var h [8]byte
		if _, err := io.ReadFull(s.br, h[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return 0, io.ErrUnexpectedEOF
			}
			return 0, err
		}
		if h[0] != version1 {
			return 0, fmt.Errorf("fastcgi: bad record version %d", h[0])
		}
		n := int(binary.BigEndian.Uint16(h[4:]))
		pad := int(h[6])
		switch h[1] {
		case typeStdout:
			s.left, s.pad = n, pad
			if n == 0 {
				// End of the output stream; END_REQUEST follows.
				continue
			}
		case typeStderr:
			buf := make([]byte, n+pad)
			if _, err := io.ReadFull(s.br, buf); err != nil {
				return 0, err
			}
			if s.stderr.Len() < 4096 {
				s.stderr.Write(buf[:min(n, 4096-s.stderr.Len())])
			}
		case typeEndRequest:
			if _, err := s.br.Discard(n + pad); err != nil {
				return 0, err
			}
			s.done = true
		default:
			if _, err := s.br.Discard(n + pad); err != nil {
				return 0, err
			}
		}
	}
	if len(p) > s.left {
		p = p[:s.left]
	}
	n, err := s.br.Read(p)
	s.left -= n
	return n, err
}

// readResponse parses the CGI response headers and copies the body.
func readResponse(r io.Reader, w http.ResponseWriter) error {
	tp := textproto.NewReader(bufio.NewReaderSize(r, 16<<10))
	hdr, err := tp.ReadMIMEHeader()
	if err != nil && !(errors.Is(err, io.EOF) && len(hdr) > 0) {
		return fmt.Errorf("fastcgi: reading response headers: %w", err)
	}
	status := http.StatusOK
	if s := hdr.Get("Status"); s != "" {
		code, err := strconv.Atoi(strings.SplitN(s, " ", 2)[0])
		if err != nil || code < 100 || code > 999 {
			return fmt.Errorf("fastcgi: bad status %q", s)
		}
		status = code
	} else if hdr.Get("Location") != "" {
		status = http.StatusFound
	}
	h := w.Header()
	for k, vs := range hdr {
		if k == "Status" {
			continue
		}
		h[k] = vs
	}
	w.WriteHeader(status)
	_, err = io.Copy(flushWriter{w}, tp.R)
	return err
}

// flushWriter sends each chunk on so long downloads stream.
type flushWriter struct{ w http.ResponseWriter }

func (f flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}
	return n, err
}
