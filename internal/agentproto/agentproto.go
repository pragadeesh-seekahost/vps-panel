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
