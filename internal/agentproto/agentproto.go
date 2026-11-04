// Package agentproto is the wire contract between the unprivileged API and
// the root agent. Both sides import it, so every operation, its parameters
// and its result are typed in one place.
//
// Transport: one JSON Request per connection on a Unix socket, answered by
// one JSON Response, then the connection closes.
package agentproto

import (
	"encoding/json"
	"fmt"
)

// MaxMessageBytes caps a single request or response.
const MaxMessageBytes = 1 << 20

type Request struct {
	Op     string          `json:"op"`
	Params json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Error is returned by the agent for any failed operation. Message is safe to
// show to an authenticated panel user; internal details stay in the agent log.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("agent: %s: %s", e.Code, e.Message) }

const (
	CodeInvalidRequest = "invalid_request"
	CodeUnknownOp      = "unknown_op"
	CodeInvalidParams  = "invalid_params"
	CodeForbidden      = "forbidden"
	CodeNotFound       = "not_found"
	CodeTimeout        = "timeout"
	CodeInternal       = "internal"
)

// Operation names.
const (
	OpPing          = "system.ping"
	OpServiceList   = "service.list"
	OpServiceStatus = "service.status"
	OpServiceAction = "service.action"

	// Root password checks back the "claim with root password" option.
	OpRootPasswordStatus = "auth.root_password_status"
	OpRootPasswordVerify = "auth.root_password_verify"

	OpLogsJournal = "logs.journal"

	OpUpdateStatus    = "update.status"
	OpUpdateCheck     = "update.check"
	OpUpdateApply     = "update.apply"
	OpUpdateSetPolicy = "update.set_policy"
)

type PingResult struct {
	Version string `json:"version"`
	PID     int    `json:"pid"`
}

type ServiceParams struct {
	Unit string `json:"unit"`
}

type ServiceActionParams struct {
	Unit   string `json:"unit"`
	Action string `json:"action"` // start, stop, restart, reload
}

type ServiceStatus struct {
	Unit          string `json:"unit"`
	Description   string `json:"description"`
	LoadState     string `json:"load_state"`
	ActiveState   string `json:"active_state"`
	SubState      string `json:"sub_state"`
	UnitFileState string `json:"unit_file_state"`
	MainPID       int    `json:"main_pid"`
	ActiveSince   string `json:"active_since,omitempty"`
}

type ServiceListResult struct {
	Services []ServiceStatus `json:"services"`
}

type RootPasswordStatus struct {
	// Available is false when root has no usable password (locked, key-only
	// login, or a hash scheme the agent does not support).
	Available bool `json:"available"`
}

type RootPasswordVerifyParams struct {
	Password string `json:"password"`
}

type RootPasswordVerifyResult struct {
	Valid bool `json:"valid"`
}

// UpdateInfo carries the updater's status file and the owner's policy as
// JSON (their Go types live in internal/updater).
type UpdateInfo struct {
	Version string          `json:"version"`
	Status  json.RawMessage `json:"status"`
	Policy  json.RawMessage `json:"policy"`
}

type UpdatePolicy struct {
	Auto    bool   `json:"auto"`
	Channel string `json:"channel"`
	Window  string `json:"window"`
	Pin     string `json:"pin"`
}

// JournalParams filters a read of the systemd journal.
type JournalParams struct {
	Unit        string `json:"unit"`         // "" = all units; else an allow-listed unit
	Priority    int    `json:"priority"`     // 0 (emerg) .. 7 (debug): show this level and more severe
	Since       string `json:"since"`        // "15m", "1h", "24h", "7d" or "" (no limit)
	Search      string `json:"search"`       // case-insensitive text match
	Limit       int    `json:"limit"`        // 1..500, newest entries
	AfterCursor string `json:"after_cursor"` // only entries after this one (live tail)
}

type JournalEntry struct {
	Time     int64  `json:"time"` // Unix milliseconds
	Unit     string `json:"unit"`
	Ident    string `json:"ident"`
	Priority int    `json:"priority"`
	Message  string `json:"message"`
	Cursor   string `json:"cursor"`
}

type JournalResult struct {
	Entries []JournalEntry `json:"entries"`
}
