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
