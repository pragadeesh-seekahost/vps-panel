package agentproto

import (
	"time"
)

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
