package agentproto

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const MaxFrame = 256 << 10

var ErrFrameTooLarge = errors.New("agentproto: frame too large")

type FrameWriter struct {
	w      io.Writer
	closed bool
}

func NewFrameWriter(w io.Writer) *FrameWriter { return &FrameWriter{w: w} }

func (f *FrameWriter) Write(p []byte) (int, error) {
	if f.closed {
		return 0, errors.New("agentproto: write after close")
	}
	n := 0
	for len(p) > 0 {
		chunk := p
		if len(chunk) > MaxFrame {
			chunk = chunk[:MaxFrame]
		}
		var hdr [4]byte
		binary.BigEndian.PutUint32(hdr[:], uint32(len(chunk)))
		if _, err := f.w.Write(hdr[:]); err != nil {
			return n, err
		}
		if _, err := f.w.Write(chunk); err != nil {
			return n, err
		}
		n += len(chunk)
		p = p[len(chunk):]
	}
	return n, nil
}

func (f *FrameWriter) Close() error {
	if f.closed {
		return nil
	}
	f.closed = true
	_, err := f.w.Write([]byte{0, 0, 0, 0})
	return err
}

type FrameReader struct {
	r         io.Reader
	remaining int
	done      bool
}

func NewFrameReader(r io.Reader) *FrameReader { return &FrameReader{r: r} }

func (f *FrameReader) Read(p []byte) (int, error) {
	if f.done {
		return 0, io.EOF
	}
	for f.remaining == 0 {
		var hdr [4]byte
		if _, err := io.ReadFull(f.r, hdr[:]); err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return 0, fmt.Errorf("agentproto: stream cut short: %w", err)
		}
		n := binary.BigEndian.Uint32(hdr[:])
		if n == 0 {
			f.done = true
			return 0, io.EOF
		}
		if n > MaxFrame {
			return 0, ErrFrameTooLarge
		}
		f.remaining = int(n)
	}
	if len(p) > f.remaining {
		p = p[:f.remaining]
	}
	n, err := f.r.Read(p)
	f.remaining -= n
	if err == io.EOF && f.remaining > 0 {
		return n, fmt.Errorf("agentproto: stream cut short: %w", io.ErrUnexpectedEOF)
	}
	if err == io.EOF {
		err = nil
	}
	return n, err
}

func (f *FrameReader) Drain() error {
	_, err := io.Copy(io.Discard, f)
	return err
}

func (f *FrameReader) Done() bool { return f.done }

func AfterJSON(dec interface{ Buffered() io.Reader }, r io.Reader) io.Reader {
	br := bufio.NewReader(io.MultiReader(dec.Buffered(), r))
	if b, err := br.Peek(1); err == nil && b[0] == '\n' {
		_, _ = br.Discard(1)
	}
	return br
}
