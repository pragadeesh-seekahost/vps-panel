package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

// snapshotUFW copies UFW's files aside so a change can be undone.
func (s *SecurityOps) snapshotUFW() (string, error) {
	dir := filepath.Join(s.Stack.path(s.StateDir), fwSnapshotDir)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, f := range ufwFiles {
		b, err := os.ReadFile(s.Stack.path(f))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), b, 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// restoreUFW puts a snapshot back and applies it.
func (s *SecurityOps) restoreUFW(ctx context.Context, dir string, wasOn bool) error {
	for _, f := range ufwFiles {
		b, err := os.ReadFile(filepath.Join(dir, filepath.Base(f)))
		if err != nil {
			continue
		}
		mode := os.FileMode(0o640)
		if fi, err := os.Stat(s.Stack.path(f)); err == nil {
			mode = fi.Mode().Perm()
		}
		if err := atomicfile.Write(s.Stack.path(f), b, mode); err != nil {
			return err
		}
	}
	var out []byte
	var err error
	if wasOn {
		out, err = s.Stack.run(ctx, "ufw", "reload")
	} else {
		out, err = s.Stack.run(ctx, "ufw", "disable")
	}
	if err != nil {
		return cmdError("restoring the firewall", out, err)
	}
	return nil
}

// armRevert schedules the undo of a change and records it on disk, so an
// agent restart inside the window still undoes it.
// If the undo cannot be recorded, the change must not stay: the caller
// undoes it at once.
func (s *SecurityOps) armRevert(snapshot string, wasOn bool, summary string) (*agentproto.FirewallPending, error) {
	id := make([]byte, 8)
	_, _ = rand.Read(id) // crypto/rand does not fail on Linux
	p := &fwPending{ID: hex.EncodeToString(id), Summary: summary, Expires: time.Now().Add(s.window()).Unix(), WasOn: wasOn, Snapshot: snapshot}
	b, err := json.Marshal(p)
	if err == nil {
		err = atomicfile.Write(filepath.Join(s.Stack.path(s.StateDir), fwPendingFile), b, 0o600)
	}
	if err != nil {
		return nil, &agentproto.Error{Code: agentproto.CodeInternal, Message: "the change was undone because its automatic undo could not be recorded: " + err.Error()}
	}
	s.mu.Lock()
	s.pending = p
	s.timer = time.AfterFunc(s.window(), func() { s.revert(p.ID) })
	s.mu.Unlock()
	return &agentproto.FirewallPending{ID: p.ID, Summary: p.Summary, Expires: p.Expires}, nil
}

// withUndo adds a failed undo to the error that caused it: the firewall may
// then not be as it was, and the owner must know to look.
func withUndo(err, undo error) error {
	if undo == nil {
		return err
	}
	msg := err.Error()
	var ae *agentproto.Error
	if errors.As(err, &ae) {
		msg = ae.Message
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: msg + "; undoing the change also failed, so check the firewall: " + undo.Error()}
}

// revert undoes the pending change if it is still the one with id.
func (s *SecurityOps) revert(id string) {
	s.fwMu.Lock()
	defer s.fwMu.Unlock()
	s.mu.Lock()
	p := s.pending
	if p == nil || p.ID != id {
		s.mu.Unlock()
		return
	}
	s.pending, s.timer = nil, nil
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err := s.restoreUFW(ctx, p.Snapshot, p.WasOn)
	if s.Log != nil {
		s.Log.Warn("firewall change not confirmed in time; undone", "change", p.Summary, "err", err)
	}
	s.clearPending()
}

func (s *SecurityOps) clearPending() {
	_ = os.Remove(filepath.Join(s.Stack.path(s.StateDir), fwPendingFile))
}

// FirewallConfirm keeps the pending change.
func (s *SecurityOps) FirewallConfirm(id string) error {
	if !s.dropPending(id) {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "there is no firewall change waiting for confirmation (it may have been undone already)"}
	}
	return nil
}

// dropPending forgets the pending change without undoing it: the one with
// id, or any when id is "". It reports whether there was one.
func (s *SecurityOps) dropPending(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil || (id != "" && s.pending.ID != id) {
		return false
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	s.pending, s.timer = nil, nil
	s.clearPending()
	return true
}

// resumePending picks up a change recorded before an agent restart: undone
// now if its window has passed, otherwise on time.
func (s *SecurityOps) resumePending() {
	b, err := os.ReadFile(filepath.Join(s.Stack.path(s.StateDir), fwPendingFile))
	if err != nil {
		return
	}
	var p fwPending
	if json.Unmarshal(b, &p) != nil || p.ID == "" {
		s.clearPending()
		return
	}
	left := time.Until(time.Unix(p.Expires, 0))
	if left < 0 {
		left = 0
	}
	s.mu.Lock()
	s.pending = &p
	s.timer = time.AfterFunc(left, func() { s.revert(p.ID) })
	s.mu.Unlock()
}

type firewallConfirmParams agentproto.FirewallConfirmParams

func (p firewallConfirmParams) Validate() error {
	if len(p.ID) != 16 {
		return errors.New("invalid change id")
	}
	return nil
}
