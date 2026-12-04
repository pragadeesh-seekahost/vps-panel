package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// The watcher checks website files as they arrive, however they arrive
// (SFTP, WordPress, an app, a cron job), not only uploads through the file
// manager. It follows every site's folders with inotify (no daemon, almost
// no memory), gathers new and changed files for a couple of seconds and
// checks them with the same fast web-malware signatures as uploads, as the
// site's own user. A match goes to quarantine at once and is kept as an
// event until the panel has recorded it (it asks every few seconds), so a
// restart of either loses nothing.
//
// A file someone restored from quarantine or chose to ignore is remembered
// by its content and not caught again unless it changes. A file the file
// manager is checking itself (an upload) is left to that check.

const (
	watchBatch     = 2 * time.Second
	watchRefresh   = time.Minute
	watchClaimTTL  = time.Minute
	watchMaxEvents = 1000
	watchMaxAllow  = 5000
	watchMaxFiles  = 200 // per scanner run
	watchMaxSize   = 50 << 20
	watchEventFile = "malware-watch.json"
	watchAllowFile = "malware-allow.json"
	watchMask      = unix.IN_CLOSE_WRITE | unix.IN_MOVED_TO | unix.IN_CREATE | unix.IN_DONT_FOLLOW | unix.IN_EXCL_UNLINK | unix.IN_ONLYDIR
)

// Folders never watched: anywhere, installed dependencies and version
// control; in the home folder, the site's logs, temporary files and PHP
// sessions (written constantly, never served).
var (
	watchSkipAnywhere = []string{"node_modules", ".venv", ".git"}
	watchSkipTop      = []string{"logs", "tmp", "sessions", ".cache"}
)

type watchDir struct{ slug, rel string } // rel is relative to the home ("" = home)

// Watcher is the agent's file watcher. Check and Quarantine are replaced in
// tests; by default they run the scanner and the quarantine.
type Watcher struct {
	Sec        *SecurityOps
	Log        *slog.Logger
	Check      func(ctx context.Context, slug string, rels []string) ([]agentproto.MalwareFinding, error)
	Quarantine func(ctx context.Context, slug, rel string) (string, error)

	mu      sync.Mutex
	fd      int
	dirs    map[int]watchDir
	homes   map[string]bool
	pending map[string]map[string]bool
	claims  map[string]time.Time
	limited bool // the system's inotify limit was reached

	stMu sync.Mutex // the event and allow files
}

func (w *Watcher) stack() *WebStack { return w.Sec.Stack }

func (w *Watcher) home(slug string) string { return w.stack().path(stack.HomeDir(slug)) }

func (w *Watcher) statePath(name string) string {
	return filepath.Join(w.stack().path(w.Sec.StateDir), name)
}

// Run watches until ctx ends.
func (w *Watcher) Run(ctx context.Context) error {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	w.mu.Lock()
	w.fd = fd
	w.dirs, w.homes = map[int]watchDir{}, map[string]bool{}
	w.pending, w.claims = map[string]map[string]bool{}, map[string]time.Time{}
	w.mu.Unlock()
	w.Sec.watch.Store(w)
	defer w.Sec.watch.CompareAndSwap(w, nil)

	w.refresh()
	batch := time.NewTicker(watchBatch)
	defer batch.Stop()
	refresh := time.NewTicker(watchRefresh)
	defer refresh.Stop()
	buf := make([]byte, 64<<10)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-batch.C:
			w.flush(ctx)
		case <-refresh.C:
			w.refresh()
		default:
		}
		n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 500)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return err
		}
		if n <= 0 {
			continue
		}
		n, err = unix.Read(fd, buf)
		if err != nil {
			if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
				continue
			}
			return err
		}
		w.handle(buf[:n])
	}
}

// refresh starts watching new sites and stops for sites that are gone.
// Without the scanner nothing is watched.
func (w *Watcher) refresh() {
	if _, err := os.Stat(w.stack().path(clamscanBin)); err != nil {
		w.mu.Lock()
		for wd := range w.dirs {
			_, _ = unix.InotifyRmWatch(w.fd, uint32(wd))
		}
		w.dirs, w.homes, w.pending = map[int]watchDir{}, map[string]bool{}, map[string]map[string]bool{}
		w.mu.Unlock()
		return
	}
	entries, _ := os.ReadDir(w.stack().path("/home"))
	seen := map[string]bool{}
	for _, e := range entries {
		slug, ok := strings.CutPrefix(e.Name(), "s_")
		if !ok || !e.IsDir() || stack.ValidSlug(slug) != nil {
			continue
		}
		if _, _, err := w.stack().siteUser(slug); err != nil {
			continue
		}
		seen[slug] = true
		w.mu.Lock()
		known := w.homes[slug]
		w.homes[slug] = true
		w.mu.Unlock()
		if !known {
			w.addTree(slug, "", false)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for slug := range w.homes {
		if !seen[slug] {
			delete(w.homes, slug)
			delete(w.pending, slug)
			for wd, d := range w.dirs {
				if d.slug == slug {
					_, _ = unix.InotifyRmWatch(w.fd, uint32(wd))
					delete(w.dirs, wd)
				}
			}
		}
	}
}

func skipDir(rel string) bool {
	parts := strings.Split(rel, "/")
	if len(parts) == 1 && slices.Contains(watchSkipTop, parts[0]) {
		return true
	}
	// A staging copy being unpacked or an old public folder being removed
	// (ops_staging.go): the copy is checked when it becomes the public
	// folder.
	if strings.HasPrefix(parts[0], ".skp-copy-") || strings.HasPrefix(parts[0], ".skp-old-") {
		return true
	}
	return slices.Contains(watchSkipAnywhere, parts[len(parts)-1])
}

// addTree watches a folder and everything below it. queue also queues its
// files (a folder that arrived whole: unpacked, moved in, copied).
func (w *Watcher) addTree(slug, rel string, queue bool) {
	home := w.home(slug)
	_ = filepath.WalkDir(filepath.Join(home, rel), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		r, _ := filepath.Rel(home, p)
		if r == "." {
			r = ""
		}
		if d.IsDir() {
			if r != "" && skipDir(r) {
				return filepath.SkipDir
			}
			wd, err := unix.InotifyAddWatch(w.fd, p, watchMask)
			if err != nil {
				if errors.Is(err, unix.ENOSPC) {
					w.mu.Lock()
					first := !w.limited
					w.limited = true
					w.mu.Unlock()
					if first {
						w.Log.Warn("file watcher: the system's inotify limit is reached; files in further folders are left to the nightly scan")
					}
					return filepath.SkipAll
				}
				return nil
			}
			w.mu.Lock()
			w.dirs[wd] = watchDir{slug: slug, rel: r}
			w.mu.Unlock()
			return nil
		}
		if queue && d.Type().IsRegular() {
			w.queue(slug, r)
		}
		return nil
	})
}

// handle reads inotify events.
func (w *Watcher) handle(buf []byte) {
	for off := 0; off+unix.SizeofInotifyEvent <= len(buf); {
		wd := int(int32(binary.NativeEndian.Uint32(buf[off:])))
		mask := binary.NativeEndian.Uint32(buf[off+4:])
		n := int(binary.NativeEndian.Uint32(buf[off+12:]))
		name := strings.TrimRight(string(buf[off+unix.SizeofInotifyEvent:off+unix.SizeofInotifyEvent+n]), "\x00")
		off += unix.SizeofInotifyEvent + n

		if mask&unix.IN_Q_OVERFLOW != 0 {
			w.Log.Warn("file watcher: too many changes at once; some are left to the nightly scan")
			continue
		}
		w.mu.Lock()
		d, ok := w.dirs[wd]
		if mask&unix.IN_IGNORED != 0 {
			delete(w.dirs, wd)
		}
		w.mu.Unlock()
		if !ok || name == "" {
			continue
		}
		rel := name
		if d.rel != "" {
			rel = d.rel + "/" + name
		}
		switch {
		case mask&unix.IN_ISDIR != 0 && mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0:
			if !skipDir(rel) {
				w.addTree(d.slug, rel, true)
			}
		case mask&unix.IN_ISDIR != 0, mask&unix.IN_CREATE != 0:
			// A new file is checked once it is written and closed.
		case mask&(unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO) != 0:
			w.queue(d.slug, rel)
		}
	}
}

func claimKey(slug, rel string) string { return slug + "\x00" + rel }

func (w *Watcher) queue(slug, rel string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if t, ok := w.claims[claimKey(slug, rel)]; ok && time.Since(t) < watchClaimTTL {
		return
	}
	if w.pending[slug] == nil {
		w.pending[slug] = map[string]bool{}
	}
	w.pending[slug][rel] = true
}

// Claim leaves a file to a check that runs elsewhere (an upload) for a
// minute.
func (w *Watcher) Claim(slug, rel string) {
	rel = strings.TrimPrefix(filepath.Clean("/"+rel), "/")
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	for k, t := range w.claims {
		if now.Sub(t) >= watchClaimTTL {
			delete(w.claims, k)
		}
	}
	w.claims[claimKey(slug, rel)] = now
	delete(w.pending[slug], rel)
}

// flush checks the files gathered since the last batch.
func (w *Watcher) flush(ctx context.Context) {
	w.mu.Lock()
	pending := w.pending
	w.pending = map[string]map[string]bool{}
	w.mu.Unlock()
	for slug, set := range pending {
		home := w.home(slug)
		var rels []string
		for rel := range set {
			// Only regular files the site could serve; not through symlinks.
			fi, err := os.Lstat(filepath.Join(home, rel))
			if err != nil || !fi.Mode().IsRegular() || fi.Size() > watchMaxSize {
				continue
			}
			rels = append(rels, rel)
		}
		slices.Sort(rels)
		for len(rels) > 0 {
			chunk := rels[:min(len(rels), watchMaxFiles)]
			rels = rels[len(chunk):]
			found, err := w.check(ctx, slug, chunk)
			if err != nil {
				w.Log.Warn("file watcher: checking new files", "site", slug, "err", err)
				continue
			}
			for _, f := range found {
				w.caught(ctx, slug, f)
			}
		}
	}
}

func (w *Watcher) check(ctx context.Context, slug string, rels []string) ([]agentproto.MalwareFinding, error) {
	if w.Check != nil {
		return w.Check(ctx, slug, rels)
	}
	return w.Sec.checkFiles(ctx, slug, rels)
}

// caught quarantines a matching file and keeps the event for the panel.
func (w *Watcher) caught(ctx context.Context, slug string, f agentproto.MalwareFinding) {
	if sum, err := fileSum(filepath.Join(w.home(slug), f.Path)); err == nil && w.allowed(slug, sum) {
		return
	}
	var qid string
	var err error
	if w.Quarantine != nil {
		qid, err = w.Quarantine(ctx, slug, f.Path)
	} else {
		var q agentproto.MalwareQuarantineResult
		q, err = w.Sec.Quarantine(ctx, slug, f.Path)
		qid = q.ID
	}
	if err != nil {
		// Gone already (deleted, or taken by an upload check): nothing to keep.
		w.Log.Warn("file watcher: quarantine", "site", slug, "path", f.Path, "err", err)
		return
	}
	w.Log.Warn("file watcher: malware caught and quarantined", "site", slug, "path", f.Path, "signature", f.Signature)
	if err := w.addEvent(agentproto.MalwareWatchEvent{Slug: slug, Path: f.Path, Signature: f.Signature, QuarantineID: qid, At: time.Now().UTC().Truncate(time.Second)}); err != nil {
		w.Log.Error("file watcher: keeping the event", "err", err)
	}
}

type watchEvents struct {
	Next   int64                          `json:"next"`
	Events []agentproto.MalwareWatchEvent `json:"events"`
}

func (w *Watcher) readEvents() watchEvents {
	var ev watchEvents
	b, err := os.ReadFile(w.statePath(watchEventFile))
	if err == nil {
		_ = json.Unmarshal(b, &ev)
	}
	if ev.Next == 0 {
		ev.Next = 1
	}
	return ev
}

func (w *Watcher) writeEvents(ev watchEvents) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return atomicfile.Write(w.statePath(watchEventFile), b, 0o600)
}

func (w *Watcher) addEvent(e agentproto.MalwareWatchEvent) error {
	w.stMu.Lock()
	defer w.stMu.Unlock()
	ev := w.readEvents()
	e.Seq = ev.Next
	ev.Next++
	ev.Events = append(ev.Events, e)
	if len(ev.Events) > watchMaxEvents {
		ev.Events = ev.Events[len(ev.Events)-watchMaxEvents:]
	}
	return w.writeEvents(ev)
}

// Status reports what the watcher follows and the events the panel has not
// recorded yet.
func (w *Watcher) Status() agentproto.MalwareWatchStatus {
	w.mu.Lock()
	st := agentproto.MalwareWatchStatus{Running: w.dirs != nil, Sites: len(w.homes), Folders: len(w.dirs), Limited: w.limited}
	w.mu.Unlock()
	w.stMu.Lock()
	defer w.stMu.Unlock()
	st.Events = w.readEvents().Events
	if st.Events == nil {
		st.Events = []agentproto.MalwareWatchEvent{}
	}
	return st
}

// Ack drops the events the panel has recorded.
func (w *Watcher) Ack(upto int64) error {
	w.stMu.Lock()
	defer w.stMu.Unlock()
	ev := w.readEvents()
	ev.Events = slices.DeleteFunc(ev.Events, func(e agentproto.MalwareWatchEvent) bool { return e.Seq <= upto })
	return w.writeEvents(ev)
}

// recent returns the event for a file caught in the last minute, if any.
func (w *Watcher) recent(slug, rel string) (agentproto.MalwareWatchEvent, bool) {
	w.stMu.Lock()
	defer w.stMu.Unlock()
	for _, e := range slices.Backward(w.readEvents().Events) {
		if e.Slug == slug && e.Path == rel && time.Since(e.At) < watchClaimTTL {
			return e, true
		}
	}
	return agentproto.MalwareWatchEvent{}, false
}

func fileSum(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, watchMaxSize+1)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (w *Watcher) allowed(slug, sum string) bool {
	w.stMu.Lock()
	defer w.stMu.Unlock()
	var list []string
	if b, err := os.ReadFile(w.statePath(watchAllowFile)); err == nil {
		_ = json.Unmarshal(b, &list)
	}
	return slices.Contains(list, slug+":"+sum)
}

// Allow remembers a file's content as wanted (restored or ignored), so it
// is not caught again unless it changes.
func (w *Watcher) Allow(slug, rel string) error {
	sum, err := fileSum(filepath.Join(w.home(slug), filepath.Clean("/"+rel)))
	if err != nil {
		return err
	}
	w.stMu.Lock()
	defer w.stMu.Unlock()
	var list []string
	if b, err := os.ReadFile(w.statePath(watchAllowFile)); err == nil {
		_ = json.Unmarshal(b, &list)
	}
	key := slug + ":" + sum
	if slices.Contains(list, key) {
		return nil
	}
	list = append(list, key)
	if len(list) > watchMaxAllow {
		list = list[len(list)-watchMaxAllow:]
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return atomicfile.Write(w.statePath(watchAllowFile), b, 0o600)
}

// checkFiles runs the fast check on files of one site, as the site's user.
func (s *SecurityOps) checkFiles(ctx context.Context, slug string, rels []string) ([]agentproto.MalwareFinding, error) {
	uid, gid, err := s.Stack.siteUser(slug)
	if err != nil {
		return nil, err
	}
	sigs, err := s.writeSignatures()
	if err != nil {
		return nil, err
	}
	home := s.Stack.path(stack.HomeDir(slug))
	args := []string{"--no-summary", "--infected", "--stdout", "--follow-file-symlinks=0",
		"--max-filesize=50M", "--max-scansize=200M", "--database=" + sigs, "--"}
	for _, r := range rels {
		args = append(args, filepath.Join(home, filepath.Clean("/"+r)))
	}
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	stderr, err := runProc(ctx, Proc{Name: "clamscan", Args: args, Stdout: &out, UID: uid, GID: gid, Dir: "/", Low: true})
	var ee interface{ ExitCode() int }
	switch {
	case err == nil:
	case errors.As(err, &ee) && ee.ExitCode() == 1: // found
	case errors.As(err, &ee) && ee.ExitCode() == 2:
		// Some files went away or could not be read; the rest were checked.
	default:
		return nil, cmdError("checking new files", stderr, err)
	}
	found, _ := ParseClamscan(out.String(), home)
	return found, nil
}
