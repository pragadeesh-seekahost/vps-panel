package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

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
