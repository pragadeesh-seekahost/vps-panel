package agent

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// sqlInput reads an uploaded dump, plain or gzip, counting what is read.
func sqlInput(r io.Reader) (*countingReader, func(), error) {
	br := bufio.NewReaderSize(r, 64<<10)
	magic, err := br.Peek(2)
	if err != nil || magic[0] != 0x1f || magic[1] != 0x8b {
		return &countingReader{r: br}, func() {}, nil
	}
	zr, err := gzip.NewReader(br)
	if err != nil {
		return nil, nil, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the file looks compressed but is not valid gzip"}
	}
	return &countingReader{r: zr}, func() { _ = zr.Close() }, nil
}

// writeSiteSecret writes a file only the site's user can read, in the
// site's private tmp folder, and returns its path.
func (w *WebStack) writeSiteSecret(slug, pattern, content string, uid, gid int, mode os.FileMode) (string, error) {
	f, err := os.CreateTemp(w.path(filepath.Join(stack.HomeDir(slug), "tmp")), pattern)
	if err != nil {
		return "", err
	}
	err = errors.Join(f.Chown(uid, gid), f.Chmod(mode))
	if err == nil {
		_, err = f.WriteString(content)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// importError says that a dump is not one transaction: what ran before the
// error stays, and the owner must know before they retry.
func importError(ctx context.Context, err error, advice string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		ae.Message += ". The import stopped there; what came before it is in the database. " + advice
	}
	return err
}
