package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Free space. A job that runs out of disk half-way leaves half-written
// files and a confusing error; worse, a full disk stops the websites and
// databases too. So every heavy job checks first: what it is about to
// write, plus a reserve that is never handed out, must fit.

// spaceReserve stays free for the server itself (logs, databases, sites).
const spaceReserve uint64 = 1 << 30

// Sizes the jobs need, beyond what they measure themselves.
const (
	spaceNginx       uint64 = 100 << 20
	spaceMariaDB     uint64 = 600 << 20
	spacePHP         uint64 = 300 << 20
	spaceNode        uint64 = 250 << 20
	spacePython      uint64 = 400 << 20
	spaceAppDeps     uint64 = 1 << 30
	spacePMA         uint64 = 150 << 20
	spaceWordPress   uint64 = 300 << 20
	spaceSecurityApp uint64 = 300 << 20 // ClamAV with signatures is the largest
	// importExpansion: a compressed SQL dump grows several times in the database.
	importExpansion = 4
)

// freeBytes is the space available (to unprivileged users, as df shows)
// on the filesystem that holds path, or its nearest existing parent.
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

// requireFree refuses a job that needs more space at path than is free,
// keeping spaceReserve. If the space cannot be read, the job goes ahead.
func (w *WebStack) requireFree(path string, need uint64, what string) error {
	free, err := w.freeBytes(path)
	if err != nil || free >= need+spaceReserve {
		return nil
	}
	return &agentproto.Error{Code: agentproto.CodeNoSpace, Message: fmt.Sprintf(
		"not enough disk space to %s: it needs about %s, and %s more stays free for the server, but only %s is free. Free up space (old backups, files, logs) or enlarge the disk, then try again",
		what, humanBytes(need), humanBytes(spaceReserve), humanBytes(free))}
}

func humanBytes(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%d MB", n>>20)
	default:
		return fmt.Sprintf("%d KB", (n+1023)>>10)
	}
}
