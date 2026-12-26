package agentproto

import (
	"encoding/json"
)

type ServiceParams struct {
	Unit string `json:"unit"`
}

type ServiceActionParams struct {
	Unit   string `json:"unit"`
	Action string `json:"action"`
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
	Protected     bool   `json:"protected"`
}

type ServiceListResult struct {
	Services []ServiceStatus `json:"services"`
}

type RootPasswordStatus struct {
	Available bool `json:"available"`
}

type RootPasswordVerifyParams struct {
	Password string `json:"password"`
}

type RootPasswordVerifyResult struct {
	Valid bool `json:"valid"`
}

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

type JournalParams struct {
	Unit        string `json:"unit"`
	Priority    int    `json:"priority"`
	Since       string `json:"since"`
	Search      string `json:"search"`
	Limit       int    `json:"limit"`
	AfterCursor string `json:"after_cursor"`
}

type JournalEntry struct {
	Time     int64  `json:"time"`
	Unit     string `json:"unit"`
	Ident    string `json:"ident"`
	Priority int    `json:"priority"`
	Message  string `json:"message"`
	Cursor   string `json:"cursor"`
}

type LogUnitsResult struct {
	Units []string `json:"units"`
}

type JournalResult struct {
	Entries []JournalEntry `json:"entries"`
}

type Package struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

type PHPStatus struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Package   string `json:"package,omitempty"`
	Native    bool   `json:"native"`
	// Recommended: offered first for PHP sites on this server.
	Recommended bool `json:"recommended"`
	// Available: installed, or an install would find its packages.
	Available bool `json:"available"`
	// SecurityUntil is the last day PHP's developers fix security problems in it (YYYY-MM-DD).
	SecurityUntil string `json:"security_until"`
}

type ServerRepairResult struct {
	Items []RepairItem `json:"items"`
}

type RepairItem struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
}

const (
	RepairOK       = "ok"
	RepairRepaired = "repaired"
	RepairFailed   = "failed"
)

type SiteCheck struct {
	Problems []ConfigProblem `json:"problems"`
}

type ConfigProblem struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
}

const (
	ProblemMissing     = "missing"
	ProblemChanged     = "changed"
	ProblemPermissions = "permissions"
	ProblemLeftOver    = "left_over"
	ProblemNoUser      = "no_user"
	ProblemNoCert      = "no_cert"
)

type StackStatus struct {
	Codename   string      `json:"codename"`
	System     string      `json:"system"`
	ExtraPHP   string      `json:"extra_php"`
	Nginx      Package     `json:"nginx"`
	MariaDB    Package     `json:"mariadb"`
	Postgres   Package     `json:"postgres"`
	PHP        []PHPStatus `json:"php"`
	Configured bool        `json:"configured"`
}

type StackInstallParams struct {
	Component string `json:"component"`
	PHP       string `json:"php,omitempty"`
}

type CommandOutput struct {
	Output string `json:"output"`
	Failed bool   `json:"failed,omitempty"`
}
