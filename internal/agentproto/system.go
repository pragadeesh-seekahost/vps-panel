package agentproto

import (
	"encoding/json"
)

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
	// Protected units cannot be stopped from the panel (SSH: stopping it
	// would lock the owner out).
	Protected bool `json:"protected"`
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

// LogUnitsResult lists the units whose logs the panel shows.
type LogUnitsResult struct {
	Units []string `json:"units"`
}

type JournalResult struct {
	Entries []JournalEntry `json:"entries"`
}

// Package is one installed (or missing) Debian package.
type Package struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

// PHPStatus describes one PHP release the panel manages.
type PHPStatus struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Package   string `json:"package,omitempty"` // the package's version
	Native    bool   `json:"native"`            // shipped by the distribution itself (no extra repository)
}

// ServerRepairResult reports each server-wide part a repair went over.
type ServerRepairResult struct {
	Items []RepairItem `json:"items"`
}

// RepairItem is one part of a repair and how it went.
type RepairItem struct {
	Name   string `json:"name"`
	Result string `json:"result"` // RepairOK, RepairRepaired, RepairFailed
	Detail string `json:"detail,omitempty"`
}

const (
	RepairOK       = "ok"       // already right
	RepairRepaired = "repaired" // was different and has been put back
	RepairFailed   = "failed"   // could not be put right; Detail says why
)

// SiteCheck lists how a site's configuration on the server differs from
// what its settings produce.
type SiteCheck struct {
	Problems []ConfigProblem `json:"problems"`
}

// ConfigProblem is one difference: a file (or user, or folder) and what is
// wrong with it.
type ConfigProblem struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
}

// Kinds of ConfigProblem. A repair fixes all of them but ProblemNoCert,
// which needs the certificate issued or uploaded again.
const (
	ProblemMissing     = "missing"     // the file or folder is not there
	ProblemChanged     = "changed"     // its content differs (edited by hand, or written by an older panel)
	ProblemPermissions = "permissions" // right content, wrong mode
	ProblemLeftOver    = "left_over"   // a file the settings no longer produce
	ProblemNoUser      = "no_user"     // the site's system user is missing
	ProblemNoCert      = "no_cert"     // HTTPS is on but the certificate files are gone
)

type StackStatus struct {
	Codename string `json:"codename"` // jammy, noble, ...
	System   string `json:"system"`   // "Ubuntu 24.04 LTS"
	// ExtraPHP is where PHP versions the system does not ship come from
	// ("ppa:ondrej/php").
	ExtraPHP string      `json:"extra_php"`
	Nginx    Package     `json:"nginx"`
	MariaDB  Package     `json:"mariadb"`
	Postgres Package     `json:"postgres"`
	PHP      []PHPStatus `json:"php"`
	// Configured is true once the panel's base Nginx config is in place.
	Configured bool `json:"configured"`
}

// StackInstallParams installs one component. Component is "nginx",
// "mariadb", "postgresql" or "php" (with PHP set to a managed version).
type StackInstallParams struct {
	Component string `json:"component"`
	PHP       string `json:"php,omitempty"`
}

// CommandOutput carries the tail of a command's output for the job log.
type CommandOutput struct {
	Output string `json:"output"`
	// Failed says the command ran but did not succeed; Output says why.
	Failed bool `json:"failed,omitempty"`
}
