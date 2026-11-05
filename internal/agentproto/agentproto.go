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
	CodeConflict       = "conflict" // already exists, or changed since it was read
	CodeTooLarge       = "too_large"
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

	// Web stack and sites.
	OpStackStatus  = "stack.status"
	OpStackInstall = "stack.install"
	OpSiteApply    = "site.apply"
	OpSiteDelete   = "site.delete"
	OpSiteCert     = "site.cert"
	OpACMEPut      = "acme.put"
	OpACMEClear    = "acme.clear"

	// Databases (MariaDB). Names always start with the site's slug and "_".
	OpDBList      = "db.list"
	OpDBCreate    = "db.create"
	OpDBDrop      = "db.drop"
	OpDBUserApply = "db.user_apply"
	OpDBUserDrop  = "db.user_drop"
	OpDBExport    = "db.export" // download stream: gzip-compressed SQL
	OpDBImport    = "db.import" // upload stream: SQL, optionally gzip-compressed

	// Cron jobs run as the site's system user.
	OpCronSet = "cron.set"
	OpCronRun = "cron.run"
	OpCronLog = "cron.log"

	// SSH and SFTP access for a site's system user.
	OpSSHApply = "ssh.apply"
	OpSSHInfo  = "ssh.info"

	// Files: every operation runs in a worker process as the site user.
	OpFS      = "fs.op"    // list, stat, mkdir, rename, copy, delete, chmod, extract, compress
	OpFSRead  = "fs.read"  // download stream: one file
	OpFSZip   = "fs.zip"   // download stream: zip of paths
	OpFSWrite = "fs.write" // upload stream: one file

	// WordPress: WP-CLI runs as the site user.
	OpWPRun = "wp.run"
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

// Package is one installed (or missing) Debian package.
type Package struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

// PHPStatus describes one PHP release the panel manages.
type PHPStatus struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Package   string `json:"package,omitempty"` // Debian package version
	Native    bool   `json:"native"`            // shipped by Ubuntu itself (no PPA needed)
}

type StackStatus struct {
	Codename string      `json:"codename"` // jammy, noble, ...
	Nginx    Package     `json:"nginx"`
	MariaDB  Package     `json:"mariadb"`
	PHP      []PHPStatus `json:"php"`
	// Configured is true once the panel's base Nginx config is in place.
	Configured bool `json:"configured"`
}

// StackInstallParams installs one component. Component is "nginx",
// "mariadb" or "php" (with PHP set to a managed version).
type StackInstallParams struct {
	Component string `json:"component"`
	PHP       string `json:"php,omitempty"`
}

// CommandOutput carries the tail of a command's output for the job log.
type CommandOutput struct {
	Output string `json:"output"`
}

// SiteSpec is the full desired state of one site. site.apply makes the
// server match it and is safe to repeat.
type SiteSpec struct {
	Slug       string   `json:"slug"`
	Domain     string   `json:"domain"`  // ASCII, lowercase, without "www."
	Aliases    []string `json:"aliases"` // extra host names served by the site
	Kind       string   `json:"kind"`    // php or static
	PHP        string   `json:"php,omitempty"`
	WWW        string   `json:"www"` // apex (www redirects to apex), www (apex redirects to www), off
	TLS        bool     `json:"tls"` // a certificate was installed with site.cert
	ForceHTTPS bool     `json:"force_https"`
}

type SiteDeleteParams struct {
	Slug string `json:"slug"`
}

// SiteCertParams installs a certificate chain and key for a site.
type SiteCertParams struct {
	Slug    string `json:"slug"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

// ACMEPutParams publishes an HTTP-01 challenge response.
type ACMEPutParams struct {
	Token   string `json:"token"`
	KeyAuth string `json:"key_auth"`
}

type ACMEClearParams struct {
	Token string `json:"token"`
}

type DBSiteParams struct {
	Slug string `json:"slug"`
}

type DBNameParams struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// DBUserApplyParams creates or updates a database user. An empty Password
// keeps the current one (it is required for a new user). DBs lists every
// database of the site the user may use; access to others is removed.
type DBUserApplyParams struct {
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
	Password string   `json:"password,omitempty"`
	DBs      []string `json:"dbs"`
}

type DBInfo struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Tables int    `json:"tables"`
}

type DBUser struct {
	Name string   `json:"name"`
	DBs  []string `json:"dbs"`
}

type DBListResult struct {
	Installed bool     `json:"installed"`
	Running   bool     `json:"running"`
	Version   string   `json:"version,omitempty"`
	DBs       []DBInfo `json:"dbs"`
	Users     []DBUser `json:"users"`
}

type DBImportResult struct {
	Bytes int64 `json:"bytes"` // uncompressed SQL read
}

type CronJob struct {
	ID       int64  `json:"id"`
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
}

// CronSetParams replaces the site's whole crontab with Jobs.
type CronSetParams struct {
	Slug string    `json:"slug"`
	Jobs []CronJob `json:"jobs"`
}

type CronRunParams struct {
	Slug    string `json:"slug"`
	Command string `json:"command"`
}

type CronRunResult struct {
	Output     string `json:"output"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms"`
	TimedOut   bool   `json:"timed_out"`
}

type CronLogParams struct {
	Slug string `json:"slug"`
	ID   int64  `json:"id"`
}

type CronLogResult struct {
	Output   string `json:"output"`
	Modified int64  `json:"modified"` // Unix seconds; 0 if it never ran
}

// SSHApplyParams sets how a site's system user may log in. Mode is none,
// sftp (chrooted to the site's home) or shell. Keys are authorized_keys
// lines. Password "" keeps the current password; PasswordAuth allows
// password logins (the user must then have a password).
type SSHApplyParams struct {
	Slug         string   `json:"slug"`
	Mode         string   `json:"mode"`
	Keys         []string `json:"keys"`
	Password     string   `json:"password,omitempty"`
	PasswordAuth bool     `json:"password_auth"`
}

type SSHInfo struct {
	Installed bool `json:"installed"`
	Port      int  `json:"port"`
}

// FSRequest is one file operation inside a site's home. Paths are relative
// to the home (e.g. "public/index.php").
type FSRequest struct {
	Slug        string   `json:"slug,omitempty"`
	Op          string   `json:"op"`
	Path        string   `json:"path,omitempty"`
	To          string   `json:"to,omitempty"`
	Paths       []string `json:"paths,omitempty"`
	Mode        uint32   `json:"mode,omitempty"`
	Overwrite   bool     `json:"overwrite,omitempty"`
	MaxBytes    int64    `json:"max_bytes,omitempty"`
	ExpectMtime int64    `json:"expect_mtime,omitempty,string"` // unix nanoseconds; 0 = don't check
}

type FSEntry struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // file, dir, symlink, other
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`         // octal permissions, e.g. "0644"
	ModTime int64  `json:"mtime,string"` // unix nanoseconds, as a string: too large for a JavaScript number
	Target  string `json:"target,omitempty"`
}

type FSResponse struct {
	OK        bool      `json:"ok"`
	Code      string    `json:"code,omitempty"` // not_found, exists, conflict, too_large, invalid, denied, error
	Error     string    `json:"error,omitempty"`
	Entries   []FSEntry `json:"entries,omitempty"`
	Entry     *FSEntry  `json:"entry,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	Count     int       `json:"count,omitempty"`
}

// WPRunParams runs one allow-listed WP-CLI command in the site's public
// folder with the site's PHP version. Stdin feeds --prompt values
// (passwords), so secrets never appear in a process list.
type WPRunParams struct {
	Slug    string   `json:"slug"`
	PHP     string   `json:"php"`
	Args    []string `json:"args"`
	Stdin   string   `json:"stdin,omitempty"`
	Timeout int      `json:"timeout,omitempty"` // seconds; default 300, at most 1800
}

type WPRunResult struct {
	Output   string `json:"output"` // stdout
	Errors   string `json:"errors"` // stderr (tail)
	ExitCode int    `json:"exit_code"`
}
