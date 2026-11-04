package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

// Policy is the owner's update preference, stored at
// /etc/skpanel/update.json (root-owned, written by the agent).
type Policy struct {
	// Auto installs new releases inside Window. Forced updates (a revoked
	// version, or one below the channel's minimum) install regardless.
	Auto    bool   `json:"auto"`
	Channel string `json:"channel"`
	// Window is a daily local-time range "HH:MM-HH:MM" (may wrap midnight).
	// Empty means any time.
	Window string `json:"window"`
	// Pin, when set, holds the server on this version: no automatic updates
	// except forced ones.
	Pin string `json:"pin,omitempty"`
}

func DefaultPolicy() Policy {
	return Policy{Auto: true, Channel: "stable", Window: "02:00-05:00"}
}

func (p Policy) Validate() error {
	if !release.ValidChannel(p.Channel) {
		return fmt.Errorf("invalid channel %q", p.Channel)
	}
	if p.Window != "" {
		if _, _, err := parseWindow(p.Window); err != nil {
			return err
		}
	}
	if p.Pin != "" {
		if _, err := release.ParseVersion(p.Pin); err != nil {
			return fmt.Errorf("pin: %w", err)
		}
	}
	return nil
}

func parseWindow(w string) (start, end time.Duration, err error) {
	var sh, sm, eh, em int
	if _, err := fmt.Sscanf(w, "%d:%d-%d:%d", &sh, &sm, &eh, &em); err != nil {
		return 0, 0, fmt.Errorf("window %q: want HH:MM-HH:MM", w)
	}
	for _, v := range []int{sh, eh} {
		if v < 0 || v > 23 {
			return 0, 0, fmt.Errorf("window %q: hour out of range", w)
		}
	}
	for _, v := range []int{sm, em} {
		if v < 0 || v > 59 {
			return 0, 0, fmt.Errorf("window %q: minute out of range", w)
		}
	}
	start = time.Duration(sh)*time.Hour + time.Duration(sm)*time.Minute
	end = time.Duration(eh)*time.Hour + time.Duration(em)*time.Minute
	if start == end {
		return 0, 0, fmt.Errorf("window %q: start and end are equal", w)
	}
	return start, end, nil
}

// InWindow reports whether t (in its own location) falls inside the window.
func (p Policy) InWindow(t time.Time) bool {
	if p.Window == "" {
		return true
	}
	start, end, err := parseWindow(p.Window)
	if err != nil {
		return false
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	now := t.Sub(day)
	if start < end {
		return now >= start && now < end
	}
	return now >= start || now < end // wraps midnight
}

// LoadPolicy reads the policy file, returning defaults when it is missing.
func LoadPolicy(path string) (Policy, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultPolicy(), nil
	}
	if err != nil {
		return Policy{}, err
	}
	p := DefaultPolicy()
	if err := json.Unmarshal(raw, &p); err != nil {
		return Policy{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, p.Validate()
}

// SavePolicy writes the policy atomically (0644: the panel may read it).
func SavePolicy(path string, p Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(b, '\n'), 0o644)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
