package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

type Policy struct {
	Auto    bool   `json:"auto"`
	Channel string `json:"channel"`
	Window  string `json:"window"`
	Pin     string `json:"pin,omitempty"`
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
	return now >= start || now < end
}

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

func SavePolicy(path string, p Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(b, '\n'), 0o644)
}
