package agentproto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Terminals: after the agent answers OK to a terminal op, both sides
// exchange frames of one type byte, a 4-byte big-endian length and the
// payload, until either side closes the connection.
const (
	OpTerminalSite = "terminal.site" // a shell as a website's user, in its home
	OpTerminalRoot = "terminal.root" // a root shell (owners and admins)

	TermData   byte = 'd' // keystrokes in, screen output out
	TermResize byte = 'r' // panel → agent: columns and rows, 2 bytes each
	TermExit   byte = 'x' // agent → panel: the shell ended; 4-byte exit code

	maxTermFrame = 64 << 10
)

// TerminalParams opens a terminal of the given size.
type TerminalParams struct {
	Slug string `json:"slug,omitempty"` // terminal.site only
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// ValidSize reports whether a terminal size is sensible.
func ValidSize(cols, rows int) error {
	if cols < 10 || cols > 1000 || rows < 3 || rows > 500 {
		return errors.New("terminal size out of range")
	}
	return nil
}

func WriteTermFrame(w io.Writer, typ byte, payload []byte) error {
	if len(payload) > maxTermFrame {
		return fmt.Errorf("terminal frame too large: %d", len(payload))
	}
	var h [5]byte
	h[0] = typ
	binary.BigEndian.PutUint32(h[1:], uint32(len(payload)))
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func ReadTermFrame(r io.Reader) (byte, []byte, error) {
	var h [5]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > maxTermFrame {
		return 0, nil, fmt.Errorf("terminal frame too large: %d", n)
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return 0, nil, err
	}
	return h[0], p, nil
}

// ResizePayload encodes a terminal size.
func ResizePayload(cols, rows int) []byte {
	var b [4]byte
	binary.BigEndian.PutUint16(b[:2], uint16(cols))
	binary.BigEndian.PutUint16(b[2:], uint16(rows))
	return b[:]
}

// ParseResize decodes a terminal size.
func ParseResize(p []byte) (cols, rows int, err error) {
	if len(p) != 4 {
		return 0, 0, errors.New("bad resize frame")
	}
	return int(binary.BigEndian.Uint16(p[:2])), int(binary.BigEndian.Uint16(p[2:])), nil
}
