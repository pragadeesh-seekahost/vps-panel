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
	"time"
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
	// CodeNoSpace: the disk does not have room for the job.
	CodeNoSpace = "no_space"
	// CodeUnsupported: the server runs a system skpanel has no profile for.
	CodeUnsupported = "unsupported"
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

	OpLogsUnits   = "logs.units"
	OpLogsJournal = "logs.journal"

	OpUpdateStatus    = "update.status"
	OpUpdateCheck     = "update.check"
	OpUpdateApply     = "update.apply"
	OpUpdateSetPolicy = "update.set_policy"

	// Web stack and sites.
	OpStackStatus  = "stack.status"
	OpStackInstall = "stack.install"
	OpSiteApply    = "site.apply"
	OpSiteCheck    = "site.check" // compare the site's files with its settings
	OpServerRepair = "server.repair"
	OpSiteDelete   = "site.delete"
	OpSiteCert     = "site.cert"
	OpACMEPut      = "acme.put"
	OpACMEClear    = "acme.clear"

	// Databases (MariaDB). Names always start with the site's slug and "_".
	OpDBList      = "db.list"
	OpDBReplace   = "db.replace"
	OpSiteCopy    = "site.copy_files"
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

	// Server security (phase 6).
	OpSecurityInstall = "security.install" // ufw, fail2ban or clamav packages
	OpSecurityAudit   = "security.audit"   // facts for the security score
	OpSecurityUpdates = "security.updates" // unattended upgrades on/off, or install updates now

	OpFirewallStatus  = "firewall.status"
	OpFirewallChange  = "firewall.change"
	OpFirewallConfirm = "firewall.confirm"

	OpFail2banStatus = "fail2ban.status"
	OpFail2banApply  = "fail2ban.apply"
	OpFail2banUnban  = "fail2ban.unban"

	OpSSHDStatus = "sshd.status"
	OpSSHDApply  = "sshd.apply"

	OpMalwareScan       = "malware.scan"
	OpMalwareRecent     = "malware.recent"
	OpMalwareQuarantine = "malware.quarantine"
	OpMalwareRestore    = "malware.restore"
	OpMalwarePurge      = "malware.purge"
	OpMalwareCheckFile  = "malware.check_file"
	OpMalwareWatch      = "malware.watch"
	OpMalwareWatchAck   = "malware.watch_ack"
	OpMalwareAllow      = "malware.allow"
	OpMalwareDelete     = "malware.delete"

	// Backups (phase 7), with restic.
	OpBackupInit      = "backup.init"      // create or open a repository
	OpBackupRun       = "backup.run"       // back up one site, or the panel's own configuration
	OpBackupForget    = "backup.forget"    // apply retention
	OpBackupCheck     = "backup.check"     // verify the repository
	OpBackupSnapshots = "backup.snapshots" // list snapshots
	OpBackupLs        = "backup.ls"        // list a folder inside a snapshot
	OpBackupRestore   = "backup.restore"   // restore a site's files and/or databases
	OpBackupSSHKey    = "backup.ssh_key"   // the key for SFTP destinations (created on first use)

	// phpMyAdmin, opened from the panel with a temporary database login.
	OpPMAStatus  = "pma.status"
	OpPMAInstall = "pma.install" // download (pinned, checksummed), configure, or repair
	OpPMALogin   = "pma.login"   // a temporary MariaDB user for one site's databases
	OpPMALogout  = "pma.logout"  // drop one temporary user
	OpPMASweep   = "pma.sweep"   // drop expired temporary users

	// Node.js and Python apps.
	OpAppControl = "app.control" // start, stop or restart the app
	OpAppStatus  = "app.status"
	OpAppDeps    = "app.deps" // npm install / pip install as the site's user
	OpAppLog     = "app.log"

	// Support bundle for SeekaHost support (secrets removed).
	OpSupportBundle = "support.bundle"

	// Visitor stats, read from the sites' own web server logs.
	OpSiteStats = "site.stats" // the log lines added since the last read, summed up
	OpStatsGeo  = "stats.geo"  // fetch or refresh the free country database

	// Disk space of a site's home, measured as the site's user.
	OpSiteUsage = "site.usage"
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
	// PHPSettings tune a PHP site's limits; nil means the defaults.
	PHPSettings *PHPSettings `json:"php_settings,omitempty"`
	// App runs a Node.js or Python app (kind node or python).
	App *AppSpec `json:"app,omitempty"`
	// NoIndex keeps search engines away (a staging copy): every answer
	// carries X-Robots-Tag and robots.txt disallows everything.
	NoIndex bool `json:"no_index,omitempty"`
	// Redirects send one path of the site elsewhere.
	Redirects []Redirect `json:"redirects,omitempty"`
}

// Redirect sends requests for one path (From, decoded, as Nginx matches
// it; with or without a trailing slash) to To: a path on the site or a full
// http(s) URL. Code is 301 (permanent) or 302 (temporary).
type Redirect struct {
	From string `json:"from"`
	To   string `json:"to"`
	Code int    `json:"code"`
}

// AppSpec is a Node.js or Python app: its program runs as the site's user
// under systemd and Nginx forwards the site to it on Port.
type AppSpec struct {
	Version  string            `json:"version,omitempty"` // Node.js major (20, 22, 24); "" for Python
	Command  string            `json:"command"`           // start command, run in the app folder
	Port     int               `json:"port"`
	MemoryMB int               `json:"memory_mb"`
	Env      map[string]string `json:"env,omitempty"`
}

type AppParams struct {
	Slug   string `json:"slug"`
	Kind   string `json:"kind,omitempty"`   // app.deps: node or python
	Action string `json:"action,omitempty"` // app.control: start, stop or restart
	Lines  int    `json:"lines,omitempty"`  // app.log
	// Version is the Node.js major for app.deps.
	Version string `json:"version,omitempty"`
}

// AppStatus is the app's service state.
type AppStatus struct {
	Exists bool   `json:"exists"`
	Active string `json:"active"` // active, inactive, failed, activating…
	// Enabled is false once the app was stopped in the panel: it then
	// stays stopped, also after a reboot.
	Enabled     bool      `json:"enabled"`
	Sub         string    `json:"sub"`
	Since       time.Time `json:"since,omitzero"`
	MemoryBytes int64     `json:"memory_bytes"`
	Restarts    int       `json:"restarts"`
}

type AppLogResult struct {
	Lines []string `json:"lines"`
}

// PHPSettings are the PHP limits a site owner may change.
type PHPSettings struct {
	MemoryMB      int  `json:"memory_mb"`      // memory_limit
	UploadMB      int  `json:"upload_mb"`      // upload_max_filesize, post_max_size and the web server's body limit
	MaxExecution  int  `json:"max_execution"`  // max_execution_time and max_input_time, seconds
	MaxInputVars  int  `json:"max_input_vars"` // max_input_vars
	DisplayErrors bool `json:"display_errors"` // show PHP errors on the page (debugging only)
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

// SiteCopyParams makes To's public folder a copy of From's (a staging copy,
// or a staging copy pushed back). Keep names files in To's public folder
// that stay as they are (its wp-config.php).
type SiteCopyParams struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Keep []string `json:"keep,omitempty"`
}

type SiteCopyResult struct {
	Bytes int64 `json:"bytes"`
}

// DB engines: MariaDB ("", the default) and PostgreSQL.
const (
	EngineMariaDB  = ""
	EnginePostgres = "postgres"
)

type DBSiteParams struct {
	Slug   string `json:"slug"`
	Engine string `json:"engine,omitempty"`
}

type DBNameParams struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Engine string `json:"engine,omitempty"`
	// Size is an import's size when the panel knows it (checked against free space).
	Size int64 `json:"size,omitempty"`
}

// DBUserApplyParams creates or updates a database user. An empty Password
// keeps the current one (it is required for a new user). DBs lists every
// database of the site the user may use; access to others is removed.
type DBUserApplyParams struct {
	Engine   string   `json:"engine,omitempty"`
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

// PMAStatus describes the panel's phpMyAdmin.
type PMAStatus struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"` // installed release
	Latest    string `json:"latest"`            // the release this agent installs
	PHP       string `json:"php,omitempty"`     // PHP version of its pool
	// Socket is the PHP-FPM socket (only the panel's user may connect),
	// Root the directory served under /pma/.
	Socket string `json:"socket,omitempty"`
	Root   string `json:"root,omitempty"`
	// Problem says why it is not usable although installed (e.g. its PHP
	// version was removed); installing again repairs it.
	Problem string `json:"problem,omitempty"`
}

type PMALoginParams struct {
	Slug    string `json:"slug"`
	Minutes int    `json:"minutes"` // lifetime, 5-720
}

type PMALoginResult struct {
	User     string    `json:"user"`
	Password string    `json:"password"`
	Expires  time.Time `json:"expires"`
}

type PMALogoutParams struct {
	User string `json:"user"`
}

type PMASweepResult struct {
	Dropped int `json:"dropped"`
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
	// Size is an upload's size when the panel knows it (checked against free space).
	Size int64 `json:"size,omitempty"`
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
	Usage     *FSUsage  `json:"usage,omitempty"`
}

// FSUsage is the disk space a site's home takes, measured by the file
// worker as the site's user.
type FSUsage struct {
	Bytes     int64         `json:"bytes"` // on disk, each hard-linked file once
	Files     int64         `json:"files"`
	Folders   []FSUsageItem `json:"folders"` // the largest folders, most explaining first
	Largest   []FSUsageItem `json:"largest"` // the largest files
	Skipped   int64         `json:"skipped"` // folders the site's user cannot read
	Truncated bool          `json:"truncated,omitempty"`
}

type FSUsageItem struct {
	Path  string `json:"path"` // relative to the site's home
	Bytes int64  `json:"bytes"`
}

// SiteUsageParams asks for the disk space of a site's home.
type SiteUsageParams struct {
	Slug string `json:"slug"`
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

// SecurityInstallParams installs one security tool.
type SecurityInstallParams struct {
	Tool string `json:"tool"` // ufw, fail2ban, clamav
}

// FirewallRule is one rule as UFW stores it. ID is the rule in UFW's own
// command form ("allow 22/tcp"), which is also how it is deleted.
type FirewallRule struct {
	ID        string `json:"id"`
	Action    string `json:"action"`             // allow, deny, reject, limit
	Direction string `json:"direction"`          // in, out
	Port      string `json:"port,omitempty"`     // "22", "1000:2000", or empty for every port
	Proto     string `json:"proto"`              // tcp, udp, any
	From      string `json:"from"`               // "any" or an address/network
	App       string `json:"app,omitempty"`      // UFW application profile (e.g. OpenSSH)
	Comment   string `json:"comment,omitempty"`  //
	Protects  string `json:"protects,omitempty"` // ssh or panel: removing it could lock the owner out
	Supported bool   `json:"supported"`          // false: shown as written, managed outside the panel
}

type FirewallPending struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Expires int64  `json:"expires"` // unix seconds; the change is undone then unless confirmed
}

type FirewallStatus struct {
	Installed       bool             `json:"installed"`
	Active          bool             `json:"active"`
	DefaultIncoming string           `json:"default_incoming"`
	DefaultOutgoing string           `json:"default_outgoing"`
	Rules           []FirewallRule   `json:"rules"`
	SSHPort         int              `json:"ssh_port"`
	PanelPort       int              `json:"panel_port"`
	Pending         *FirewallPending `json:"pending,omitempty"`
}

// FirewallRuleSpec is a rule to add.
type FirewallRuleSpec struct {
	Action  string `json:"action"` // allow, deny, limit
	Port    string `json:"port"`   // "22", "1000:2000", or empty for every port
	Proto   string `json:"proto"`  // tcp, udp, any
	From    string `json:"from"`   // "any", an IP address or a network (CIDR)
	Comment string `json:"comment,omitempty"`
}

// FirewallChangeParams changes the firewall. Turning it on and removing a
// rule that keeps SSH or the panel reachable are undone automatically
// unless confirmed in time.
type FirewallChangeParams struct {
	Action string            `json:"action"` // enable, disable, add, delete
	Rule   *FirewallRuleSpec `json:"rule,omitempty"`
	RuleID string            `json:"rule_id,omitempty"`
	Force  bool              `json:"force,omitempty"` // allow removing SSH or panel access
}

type FirewallChangeResult struct {
	Added   []string         `json:"added,omitempty"` // rules added to keep access (enable)
	Pending *FirewallPending `json:"pending,omitempty"`
}

type FirewallConfirmParams struct {
	ID string `json:"id"`
}

// Fail2banSettings is the panel's Fail2ban configuration.
type Fail2banSettings struct {
	BanTime  int             `json:"ban_time"`  // seconds
	FindTime int             `json:"find_time"` // seconds
	MaxRetry int             `json:"max_retry"`
	IgnoreIP []string        `json:"ignore_ip"` // never banned
	Jails    map[string]bool `json:"jails"`     // sshd, skpanel, wordpress, recidive
}

type Fail2banJail struct {
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"` // switched on in the panel's configuration
	Running         bool     `json:"running"`
	CurrentlyFailed int      `json:"currently_failed"`
	TotalFailed     int      `json:"total_failed"`
	CurrentlyBanned int      `json:"currently_banned"`
	TotalBanned     int      `json:"total_banned"`
	Banned          []string `json:"banned"`
}

type Fail2banStatus struct {
	Installed  bool             `json:"installed"`
	Running    bool             `json:"running"`
	Configured bool             `json:"configured"` // the panel's jail file is in place
	Jails      []Fail2banJail   `json:"jails"`
	Settings   Fail2banSettings `json:"settings"`
}

type Fail2banUnbanParams struct {
	Jail string `json:"jail"`
	IP   string `json:"ip"`
}

// SSHDSettings are server-wide SSH settings. Empty values keep the
// server's own configuration.
type SSHDSettings struct {
	Port            int    `json:"port,omitempty"`
	PermitRootLogin string `json:"permit_root_login,omitempty"` // yes, prohibit-password, no
	PasswordAuth    string `json:"password_auth,omitempty"`     // yes, no
}

type SSHDStatus struct {
	Installed       bool         `json:"installed"`
	Port            int          `json:"port"`
	PermitRootLogin string       `json:"permit_root_login"`
	PasswordAuth    bool         `json:"password_auth"`
	RootKeys        int          `json:"root_keys"` // keys in /root/.ssh/authorized_keys
	Managed         SSHDSettings `json:"managed"`   // what the panel set
	Sessions        []SSHSession `json:"sessions"`
}

type SSHSession struct {
	User  string `json:"user"`
	From  string `json:"from"`
	Since string `json:"since"`
}

type SSHDApplyParams struct {
	Settings SSHDSettings `json:"settings"`
	Force    bool         `json:"force,omitempty"` // allow turning off password login for root without a key
}

// SecurityAudit is what the agent can see for the security score.
type SecurityAudit struct {
	FirewallInstalled bool            `json:"firewall_installed"`
	FirewallActive    bool            `json:"firewall_active"`
	Fail2banInstalled bool            `json:"fail2ban_installed"`
	Fail2banRunning   bool            `json:"fail2ban_running"`
	ClamAVInstalled   bool            `json:"clamav_installed"`
	ClamAVSignatures  bool            `json:"clamav_signatures"`
	SSH               SSHDStatus      `json:"ssh"`
	AutoUpdates       bool            `json:"auto_updates"`
	PendingUpdates    int             `json:"pending_updates"`
	SecurityUpdates   int             `json:"security_updates"`
	RebootRequired    bool            `json:"reboot_required"`
	Listening         []ListeningPort `json:"listening"`
	WorldWritable     []string        `json:"world_writable"` // site files anyone can change (first few)
}

type ListeningPort struct {
	Proto   string `json:"proto"` // tcp, udp
	Address string `json:"address"`
	Port    int    `json:"port"`
	Process string `json:"process,omitempty"`
	Public  bool   `json:"public"` // reachable from outside (not loopback)
}

type SecurityUpdatesParams struct {
	Action string `json:"action"` // auto_on, auto_off, install
}

// MalwareScanParams scans one site's home folder.
type MalwareScanParams struct {
	Slug string `json:"slug"`
}

type MalwareFinding struct {
	Path      string `json:"path"` // relative to the site's home
	Signature string `json:"signature"`
}

type MalwareScanResult struct {
	Scanned            int              `json:"scanned"`
	Findings           []MalwareFinding `json:"findings"`
	OfficialSignatures bool             `json:"official_signatures"`  // ClamAV's database was used
	LowMemory          bool             `json:"low_memory,omitempty"` // it was not: the server has too little memory
	Errors             string           `json:"errors,omitempty"`
}

// MalwareCheckResult is one file checked as it arrived (an upload). A file
// that matches is already in quarantine.
type MalwareCheckResult struct {
	Checked      bool   `json:"checked"` // false: no scanner installed
	Signature    string `json:"signature,omitempty"`
	QuarantineID string `json:"quarantine_id,omitempty"`
}

// MalwareWatchEvent is a file the agent's watcher caught as it arrived and
// moved to quarantine, kept until the panel has recorded it.
type MalwareWatchEvent struct {
	Seq          int64     `json:"seq"`
	Slug         string    `json:"slug"`
	Path         string    `json:"path"` // relative to the site's home
	Signature    string    `json:"signature"`
	QuarantineID string    `json:"quarantine_id"`
	At           time.Time `json:"at"`
}

// MalwareWatchStatus is what the watcher follows, and its unrecorded events.
type MalwareWatchStatus struct {
	Running bool                `json:"running"`
	Sites   int                 `json:"sites"`
	Folders int                 `json:"folders"`
	Limited bool                `json:"limited"` // the system's inotify limit was reached
	Events  []MalwareWatchEvent `json:"events"`
}

type MalwareWatchAckParams struct {
	Seq int64 `json:"seq"` // events up to and including this one are recorded
}

type MalwareRecentParams struct {
	Slug string `json:"slug"`
	Days int    `json:"days"`
}

type MalwareRecentFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"` // unix seconds
}

type MalwareRecentResult struct {
	Files     []MalwareRecentFile `json:"files"`
	Truncated bool                `json:"truncated"`
}

type MalwareFileParams struct {
	Slug string `json:"slug"`
	Path string `json:"path"` // relative to the site's home
}

type MalwareQuarantineResult struct {
	ID string `json:"id"`
}

type MalwareItemParams struct {
	ID string `json:"id"`
}

// BackupRepo says where a restic repository is and how to open it.
type BackupRepo struct {
	Kind      string `json:"kind"`                 // local, s3, sftp
	Path      string `json:"path,omitempty"`       // local folder, or folder on the SFTP server, or prefix inside the bucket
	Endpoint  string `json:"endpoint,omitempty"`   // s3: host[:port], e.g. s3.eu-central-1.amazonaws.com
	Bucket    string `json:"bucket,omitempty"`     // s3
	Region    string `json:"region,omitempty"`     // s3 (optional)
	AccessKey string `json:"access_key,omitempty"` // s3
	SecretKey string `json:"secret_key,omitempty"` // s3
	Host      string `json:"host,omitempty"`       // sftp
	Port      int    `json:"port,omitempty"`       // sftp (default 22)
	User      string `json:"user,omitempty"`       // sftp
	Password  string `json:"password"`             // the repository's encryption password
}

type BackupRepoParams struct {
	Repo BackupRepo `json:"repo"`
}

type BackupInitResult struct {
	Created bool `json:"created"` // false: an existing repository was opened
}

// BackupRunParams backs up one site (Slug set) or the panel's own
// configuration (System true) as one snapshot.
type BackupRunParams struct {
	Repo   BackupRepo `json:"repo"`
	Slug   string     `json:"slug,omitempty"`
	DBs    []string   `json:"dbs,omitempty"` // the site's databases to dump into the snapshot
	System bool       `json:"system,omitempty"`
	Tags   []string   `json:"tags,omitempty"` // extra tags, e.g. pre-restore
}

type BackupRunResult struct {
	SnapshotID string `json:"snapshot_id"`
	Files      int64  `json:"files"`
	Bytes      int64  `json:"bytes"` // total size of what was backed up
	Added      int64  `json:"added"` // new data stored in the repository
	Warnings   string `json:"warnings,omitempty"`
}

type BackupForgetParams struct {
	Repo        BackupRepo `json:"repo"`
	Tag         string     `json:"tag"` // site:<slug> or system
	KeepLast    int        `json:"keep_last,omitempty"`
	KeepDaily   int        `json:"keep_daily,omitempty"`
	KeepWeekly  int        `json:"keep_weekly,omitempty"`
	KeepMonthly int        `json:"keep_monthly,omitempty"`
	Prune       bool       `json:"prune,omitempty"`
}

type BackupForgetResult struct {
	Removed int `json:"removed"`
}

type BackupCheckParams struct {
	Repo       BackupRepo `json:"repo"`
	ReadSubset int        `json:"read_subset"` // percent of the stored data to read back (0 = structure only)
}

type BackupSnapshotsParams struct {
	Repo BackupRepo `json:"repo"`
	Tag  string     `json:"tag,omitempty"` // only snapshots with this tag
}

type BackupSnapshot struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Tags  []string  `json:"tags"`
	Files int64     `json:"files"`
	Bytes int64     `json:"bytes"`
	Added int64     `json:"added"`
	// Stored is the space the snapshot added to the repository after
	// compression (0 when restic did not record it).
	Stored int64 `json:"stored,omitempty"`
}

type BackupSnapshotsResult struct {
	Snapshots []BackupSnapshot `json:"snapshots"`
}

// BackupLsParams lists one folder of a site's public folder in a snapshot.
type BackupLsParams struct {
	Repo     BackupRepo `json:"repo"`
	Snapshot string     `json:"snapshot"`
	Slug     string     `json:"slug"`
	Path     string     `json:"path"` // inside public/, "" for public itself
}

type BackupEntry struct {
	Name  string    `json:"name"`
	Type  string    `json:"type"` // file, dir, symlink
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

type BackupLsResult struct {
	Entries   []BackupEntry `json:"entries"`
	Databases []string      `json:"databases"` // database dumps in the snapshot
}

// BackupRestoreParams restores into the site the snapshot was taken of.
type BackupRestoreParams struct {
	Repo     BackupRepo `json:"repo"`
	Snapshot string     `json:"snapshot"`
	Slug     string     `json:"slug"`
	Files    bool       `json:"files"`           // restore website files
	Paths    []string   `json:"paths,omitempty"` // only these, inside public/ (empty: the whole folder)
	DBs      []string   `json:"dbs,omitempty"`   // databases to restore
}

type BackupRestoreResult struct {
	Files int      `json:"files"` // paths put back
	DBs   []string `json:"dbs"`
	// Warning reports something that went wrong after the data was put
	// back (the app did not restart).
	Warning string `json:"warning,omitempty"`
}

type BackupSSHKeyResult struct {
	PublicKey string `json:"public_key"`
}

// SiteStatsParams asks for a site's log lines after a position. Inode and
// Offset are where the previous read stopped (zero: from the start of the
// current log). Key keys the visitor hashes, so the hashes of one server
// cannot be compared with another's; addresses never leave the agent.
type SiteStatsParams struct {
	Slug   string   `json:"slug"`
	Hosts  []string `json:"hosts"` // the site's names: links from them are not referrers
	Inode  uint64   `json:"inode"`
	Offset int64    `json:"offset"`
	Key    []byte   `json:"key"`
}

// SiteStatsResult sums up the lines read, per day of the server's clock
// ("2006-01-02"). Inode and Offset are where the next read starts; More is
// true when lines were left for the next read.
type SiteStatsResult struct {
	Inode   uint64               `json:"inode"`
	Offset  int64                `json:"offset"`
	More    bool                 `json:"more"`
	Lines   int                  `json:"lines"`
	Skipped int                  `json:"skipped"` // lines that were not the panel's log format
	Geo     bool                 `json:"geo"`     // countries were looked up
	Days    map[string]*StatsDay `json:"days"`
}

// Top lists of a day (StatsDay.Top).
const (
	StatsPages     = "pages"
	StatsReferrers = "referrers"
	StatsNotFound  = "not_found"
	StatsCountries = "countries" // counted by the panel, from new visitors
)

// StatsDay is one day of a read: counts per hour ("00" to "23"), the
// visitors seen (each once, at the first hour seen) and the top lists.
type StatsDay struct {
	Hours    map[string]*StatsCounts     `json:"hours"`
	Visitors []StatsVisitor              `json:"visitors"`
	Top      map[string]map[string]int64 `json:"top"`
}

// StatsCounts are the requests of an hour. Page views are pages (not
// images, scripts or admin calls) served to people; bots are counted apart.
type StatsCounts struct {
	Requests  int64 `json:"requests"`
	PageViews int64 `json:"page_views"`
	Bytes     int64 `json:"bytes"`
	Bots      int64 `json:"bots"`
	S2xx      int64 `json:"s2xx"`
	S3xx      int64 `json:"s3xx"`
	S4xx      int64 `json:"s4xx"`
	S5xx      int64 `json:"s5xx"`
}

// Add adds o to c.
func (c *StatsCounts) Add(o StatsCounts) {
	c.Requests += o.Requests
	c.PageViews += o.PageViews
	c.Bytes += o.Bytes
	c.Bots += o.Bots
	c.S2xx += o.S2xx
	c.S3xx += o.S3xx
	c.S4xx += o.S4xx
	c.S5xx += o.S5xx
}

// StatsVisitor is a visitor of a day: a keyed hash of the day, address and
// browser, the hour first seen in this read and the country ("" unknown).
type StatsVisitor struct {
	Hash    string `json:"h"`
	Hour    string `json:"hr"`
	Country string `json:"c,omitempty"`
}

// StatsGeoParams asks for the country database to be fetched when it is
// missing or older than a month (or now, with Force).
type StatsGeoParams struct {
	Force bool `json:"force,omitempty"`
}

type StatsGeoResult struct {
	Available bool   `json:"available"`
	Updated   bool   `json:"updated"`
	Built     string `json:"built,omitempty"` // the database's date
}
