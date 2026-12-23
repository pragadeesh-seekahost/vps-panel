// Package agentproto is the wire contract between the panel and the root agent.
package agentproto

import (
	"encoding/json"
	"fmt"
)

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
	CodeConflict       = "conflict"
	CodeTooLarge       = "too_large"
	CodeNoSpace        = "no_space"
	CodeUnsupported    = "unsupported"
)

const (
	OpPing          = "system.ping"
	OpServiceList   = "service.list"
	OpServiceStatus = "service.status"
	OpServiceAction = "service.action"

	OpRootPasswordStatus = "auth.root_password_status"
	OpRootPasswordVerify = "auth.root_password_verify"

	OpLogsUnits   = "logs.units"
	OpLogsJournal = "logs.journal"

	OpUpdateStatus    = "update.status"
	OpUpdateCheck     = "update.check"
	OpUpdateApply     = "update.apply"
	OpUpdateSetPolicy = "update.set_policy"

	OpStackStatus  = "stack.status"
	OpStackInstall = "stack.install"
	OpSiteApply    = "site.apply"
	OpSiteCheck    = "site.check"
	OpServerRepair = "server.repair"
	OpSiteDelete   = "site.delete"
	OpSiteCert     = "site.cert"
	OpACMEPut      = "acme.put"
	OpACMEClear    = "acme.clear"

	OpDBList      = "db.list"
	OpDBReplace   = "db.replace"
	OpSiteCopy    = "site.copy_files"
	OpDBCreate    = "db.create"
	OpDBDrop      = "db.drop"
	OpDBUserApply = "db.user_apply"
	OpDBUserDrop  = "db.user_drop"
	OpDBExport    = "db.export"
	OpDBImport    = "db.import"

	OpCronSet = "cron.set"
	OpCronRun = "cron.run"
	OpCronLog = "cron.log"

	OpSSHApply = "ssh.apply"
	OpSSHInfo  = "ssh.info"

	OpFS      = "fs.op"
	OpFSRead  = "fs.read"
	OpFSZip   = "fs.zip"
	OpFSWrite = "fs.write"

	OpWPRun = "wp.run"

	OpSecurityInstall = "security.install"
	OpSecurityAudit   = "security.audit"
	OpSecurityUpdates = "security.updates"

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

	OpBackupInit      = "backup.init"
	OpBackupRun       = "backup.run"
	OpBackupForget    = "backup.forget"
	OpBackupCheck     = "backup.check"
	OpBackupSnapshots = "backup.snapshots"
	OpBackupStats     = "backup.stats"
	OpBackupLs        = "backup.ls"
	OpBackupRestore   = "backup.restore"
	OpBackupSSHKey    = "backup.ssh_key"

	OpPMAStatus  = "pma.status"
	OpPMAInstall = "pma.install"
	OpPMALogin   = "pma.login"
	OpPMALogout  = "pma.logout"
	OpPMASweep   = "pma.sweep"

	OpAppControl = "app.control"
	OpAppStatus  = "app.status"
	OpAppDeps    = "app.deps"
	OpAppLog     = "app.log"

	OpSupportBundle = "support.bundle"

	OpSiteStats = "site.stats"
	OpStatsGeo  = "stats.geo"

	OpSiteUsage = "site.usage"
)

type PingResult struct {
	Version string `json:"version"`
	PID     int    `json:"pid"`
}
