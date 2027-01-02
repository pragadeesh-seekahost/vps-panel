package agentproto

import (
	"time"
)

type SecurityInstallParams struct {
	Tool string `json:"tool"`
}

type FirewallRule struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Direction string `json:"direction"`
	Port      string `json:"port,omitempty"`
	Proto     string `json:"proto"`
	From      string `json:"from"`
	App       string `json:"app,omitempty"`
	Comment   string `json:"comment,omitempty"`
	Protects  string `json:"protects,omitempty"`
	Supported bool   `json:"supported"`
}

type FirewallPending struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Expires int64  `json:"expires"`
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

type FirewallRuleSpec struct {
	Action  string `json:"action"`
	Port    string `json:"port"`
	Proto   string `json:"proto"`
	From    string `json:"from"`
	Comment string `json:"comment,omitempty"`
}

type FirewallChangeParams struct {
	Action string            `json:"action"`
	Rule   *FirewallRuleSpec `json:"rule,omitempty"`
	RuleID string            `json:"rule_id,omitempty"`
	Force  bool              `json:"force,omitempty"`
}

type FirewallChangeResult struct {
	Added   []string         `json:"added,omitempty"`
	Pending *FirewallPending `json:"pending,omitempty"`
}

type FirewallConfirmParams struct {
	ID string `json:"id"`
}

type Fail2banSettings struct {
	BanTime  int             `json:"ban_time"`
	FindTime int             `json:"find_time"`
	MaxRetry int             `json:"max_retry"`
	IgnoreIP []string        `json:"ignore_ip"`
	Jails    map[string]bool `json:"jails"`
}

type Fail2banJail struct {
	Name            string        `json:"name"`
	Enabled         bool          `json:"enabled"`
	Running         bool          `json:"running"`
	CurrentlyFailed int           `json:"currently_failed"`
	TotalFailed     int           `json:"total_failed"`
	CurrentlyBanned int           `json:"currently_banned"`
	TotalBanned     int           `json:"total_banned"`
	Banned          []Fail2banBan `json:"banned"`
}

// Fail2banBan is an address banned now; Until is when the ban ends, zero for a ban that lasts until
// someone lifts it.
type Fail2banBan struct {
	IP    string    `json:"ip"`
	Until time.Time `json:"until,omitzero"`
}

type Fail2banStatus struct {
	Installed  bool             `json:"installed"`
	Running    bool             `json:"running"`
	Configured bool             `json:"configured"`
	Jails      []Fail2banJail   `json:"jails"`
	Settings   Fail2banSettings `json:"settings"`
}

type Fail2banUnbanParams struct {
	Jail string `json:"jail"`
	IP   string `json:"ip"`
}

type SSHDSettings struct {
	Port            int    `json:"port,omitempty"`
	PermitRootLogin string `json:"permit_root_login,omitempty"`
	PasswordAuth    string `json:"password_auth,omitempty"`
}

type SSHDStatus struct {
	Installed       bool         `json:"installed"`
	Port            int          `json:"port"`
	PermitRootLogin string       `json:"permit_root_login"`
	PasswordAuth    bool         `json:"password_auth"`
	RootKeys        []SSHKey     `json:"root_keys"`
	Managed         SSHDSettings `json:"managed"`
	Sessions        []SSHSession `json:"sessions"`
}

// SSHKey is a key in root's authorized_keys.
type SSHKey struct {
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment,omitempty"`
	Bits        int    `json:"bits,omitempty"`
}

type SSHSession struct {
	User  string `json:"user"`
	From  string `json:"from"`
	Since string `json:"since"`
}

type SSHDApplyParams struct {
	Settings SSHDSettings `json:"settings"`
	Force    bool         `json:"force,omitempty"`
}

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
	UnfinishedUpdates []string        `json:"unfinished_updates"`
	Listening         []ListeningPort `json:"listening"`
	WorldWritable     []string        `json:"world_writable"`
}

type ListeningPort struct {
	Proto   string `json:"proto"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	Process string `json:"process,omitempty"`
	Public  bool   `json:"public"`
}

type SecurityUpdatesParams struct {
	Action string `json:"action"`
}

type MalwareScanParams struct {
	Slug string `json:"slug"`
}

type MalwareFinding struct {
	Path      string `json:"path"`
	Signature string `json:"signature"`
}

type MalwareScanResult struct {
	Scanned            int              `json:"scanned"`
	Findings           []MalwareFinding `json:"findings"`
	OfficialSignatures bool             `json:"official_signatures"`
	LowMemory          bool             `json:"low_memory,omitempty"`
	Errors             string           `json:"errors,omitempty"`
}

type MalwareCheckResult struct {
	Checked      bool   `json:"checked"`
	Signature    string `json:"signature,omitempty"`
	QuarantineID string `json:"quarantine_id,omitempty"`
}

type MalwareWatchEvent struct {
	Seq          int64     `json:"seq"`
	Slug         string    `json:"slug"`
	Path         string    `json:"path"`
	Signature    string    `json:"signature"`
	QuarantineID string    `json:"quarantine_id"`
	At           time.Time `json:"at"`
}

type MalwareWatchStatus struct {
	Running bool                `json:"running"`
	Sites   int                 `json:"sites"`
	Folders int                 `json:"folders"`
	Limited bool                `json:"limited"`
	Events  []MalwareWatchEvent `json:"events"`
}

type MalwareWatchAckParams struct {
	Seq int64 `json:"seq"`
}

type MalwareRecentParams struct {
	Slug string `json:"slug"`
	Days int    `json:"days"`
}

type MalwareRecentFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

type MalwareRecentResult struct {
	Files     []MalwareRecentFile `json:"files"`
	Truncated bool                `json:"truncated"`
}

type MalwareFileParams struct {
	Slug string `json:"slug"`
	Path string `json:"path"`
}

type MalwareQuarantineResult struct {
	ID string `json:"id"`
}

type MalwareItemParams struct {
	ID string `json:"id"`
}
