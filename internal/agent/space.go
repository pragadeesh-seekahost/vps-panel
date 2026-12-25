package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
)

const spaceReserve uint64 = 1 << 30

const (
	spaceNginx       uint64 = 100 << 20
	spaceMariaDB     uint64 = 600 << 20
	spacePHP         uint64 = 300 << 20
	spaceNode        uint64 = 250 << 20
	spacePython      uint64 = 400 << 20
	spaceAppDeps     uint64 = 1 << 30
	spaceDeploy      uint64 = 512 << 20
	spaceGit         uint64 = 60 << 20
	spacePMA         uint64 = 150 << 20
	spaceWordPress   uint64 = 300 << 20
	spaceSecurityApp uint64 = 300 << 20
	importExpansion         = 4
)

func (w *WebStack) freeBytes(path string) (uint64, error) {
	if w.FreeBytes != nil {
		return w.FreeBytes(path)
	}
	p := w.path(path)
	for {
		var st unix.Statfs_t
		err := unix.Statfs(p, &st)
		if err == nil {
			return st.Bavail * uint64(st.Bsize), nil
		}
		if !errors.Is(err, os.ErrNotExist) || p == filepath.Dir(p) {
			return 0, err
		}
		p = filepath.Dir(p)
	}
}

func (w *WebStack) requireFree(path string, need uint64, what string) error {
	free, err := w.freeBytes(path)
	if err != nil || free >= need+spaceReserve {
		return nil
	}
	return &agentproto.Error{Code: agentproto.CodeNoSpace, Message: fmt.Sprintf(
		"not enough disk space to %s: it needs about %s, and %s more stays free for the server, but only %s is free. Free up space (old backups, files, logs) or enlarge the disk, then try again",
		what, format.Bytes(need), format.Bytes(spaceReserve), format.Bytes(free))}
}
