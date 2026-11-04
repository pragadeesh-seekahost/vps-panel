package updater

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

// Status is written to <state>/status.json after every check and update so
// the panel can show it. It never contains secrets.
type Status struct {
	Current     string    `json:"current"`
	Channel     string    `json:"channel"`
	Latest      string    `json:"latest,omitempty"`
	Available   bool      `json:"available"`
	Forced      bool      `json:"forced"`
	Reason      string    `json:"reason,omitempty"`
	LastCheck   time.Time `json:"last_check,omitzero"`
	LastError   string    `json:"last_error,omitempty"`
	State       string    `json:"state"` // idle, applying, updated, rolled_back, failed
	BadVersions []string  `json:"bad_versions,omitempty"`
	History     []Event   `json:"history,omitempty"`
}

type Event struct {
	Time   time.Time `json:"time"`
	From   string    `json:"from"`
	To     string    `json:"to"`
	Result string    `json:"result"` // updated, rolled_back, failed
	Detail string    `json:"detail,omitempty"`
}

const (
	StateIdle       = "idle"
	StateApplying   = "applying"
	StateUpdated    = "updated"
	StateRolledBack = "rolled_back"
	StateFailed     = "failed"

	maxHistory = 20
)

func ReadStatus(path string) (Status, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Status{State: StateIdle}, nil
	}
	if err != nil {
		return Status{}, err
	}
	var s Status
	err = json.Unmarshal(raw, &s)
	return s, err
}

func (s *Status) addEvent(e Event) {
	s.History = append([]Event{e}, s.History...)
	if len(s.History) > maxHistory {
		s.History = s.History[:maxHistory]
	}
}

func (s *Status) isBad(v string) bool {
	for _, b := range s.BadVersions {
		if b == v {
			return true
		}
	}
	return false
}
