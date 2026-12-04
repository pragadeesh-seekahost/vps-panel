package agentproto

import (
	"time"
)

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
