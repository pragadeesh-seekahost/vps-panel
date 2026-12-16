package agentproto

import (
	"time"
)

type SiteSpec struct {
	Slug        string       `json:"slug"`
	Domain      string       `json:"domain"`
	Aliases     []string     `json:"aliases"`
	Kind        string       `json:"kind"`
	PHP         string       `json:"php,omitempty"`
	WWW         string       `json:"www"`
	TLS         bool         `json:"tls"`
	ForceHTTPS  bool         `json:"force_https"`
	PHPSettings *PHPSettings `json:"php_settings,omitempty"`
	WebFolder   string       `json:"web_folder,omitempty"`
	App         *AppSpec     `json:"app,omitempty"`
	NoIndex     bool         `json:"no_index,omitempty"`
	Redirects   []Redirect   `json:"redirects,omitempty"`
}

type Redirect struct {
	From string `json:"from"`
	To   string `json:"to"`
	Code int    `json:"code"`
}

type AppSpec struct {
	Version  string            `json:"version,omitempty"`
	Command  string            `json:"command"`
	Port     int               `json:"port"`
	MemoryMB int               `json:"memory_mb"`
	Env      map[string]string `json:"env,omitempty"`
	Static   []StaticDir       `json:"static,omitempty"`
}

// StaticDir is a URL path whose files Nginx serves from a folder in the app, without asking the app.
type StaticDir struct {
	Path   string `json:"path"`
	Folder string `json:"folder"`
}

type AppParams struct {
	Slug    string `json:"slug"`
	Kind    string `json:"kind,omitempty"`
	Action  string `json:"action,omitempty"`
	Lines   int    `json:"lines,omitempty"`
	Version string `json:"version,omitempty"`
}

type AppStatus struct {
	Exists      bool      `json:"exists"`
	Active      string    `json:"active"`
	Enabled     bool      `json:"enabled"`
	Sub         string    `json:"sub"`
	Since       time.Time `json:"since,omitzero"`
	MemoryBytes int64     `json:"memory_bytes"`
	Restarts    int       `json:"restarts"`
}

type AppLogResult struct {
	Lines []string `json:"lines"`
}

type PHPSettings struct {
	MemoryMB      int  `json:"memory_mb"`
	UploadMB      int  `json:"upload_mb"`
	MaxExecution  int  `json:"max_execution"`
	MaxInputVars  int  `json:"max_input_vars"`
	DisplayErrors bool `json:"display_errors"`
}

type SiteDeleteParams struct {
	Slug string `json:"slug"`
}

type SiteCertParams struct {
	Slug    string `json:"slug"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

type ACMEPutParams struct {
	Token   string `json:"token"`
	KeyAuth string `json:"key_auth"`
}

type ACMEClearParams struct {
	Token string `json:"token"`
}

type SiteCopyParams struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Keep []string `json:"keep,omitempty"`
}

type SiteCopyResult struct {
	Bytes int64 `json:"bytes"`
}

const (
	MaxCronJobs = 100
	// For commands typed in the panel: leaves room for the log wrapper within cron's 998-character
	// command field. The agent checks the exact line, so longer commands saved by 1.0.0-beta.1 still run.
	MaxCronCommand = 850
)

type CronJob struct {
	ID       int64  `json:"id"`
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
}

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
	Modified int64  `json:"modified"`
}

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
