package stack

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// Node.js and Python apps. An app site runs its own program as the site's
// user under systemd; Nginx forwards the site's domains to it on a local
// port, passed to the app as PORT.

// NodeRelease is a pinned Node.js LTS release with the SHA-256 of its
// official Linux tarballs (from nodejs.org/dist/vX/SHASUMS256.txt).
type NodeRelease struct {
	Version string
	SHA256  map[string]string // by Go architecture
}

// NodeReleases are the Node.js versions apps can use, by major version.
var NodeReleases = map[string]NodeRelease{
	"20": {Version: "20.20.2", SHA256: map[string]string{
		"amd64": "df770b2a6f130ed8627c9782c988fda9669fa23898329a61a871e32f965e007d",
		"arm64": "73093db209e4e9e09dd7d15a47aeaab1b74833830df03efa5f942a1122c5fa71",
	}},
	"22": {Version: "22.23.4", SHA256: map[string]string{
		"amd64": "1805bcd35e6815559bd2eb97db438d3fdb0eb3a5e6a977b7c1badca76337e9ce",
		"arm64": "6287aa46b6c375d816e63ae66d024fbbfd70404825aabdfdf898a970871d2f4b",
	}},
	"24": {Version: "24.22.2", SHA256: map[string]string{
		"amd64": "48cc0e21e048790e54c0cf5749c2725005313d652651c40b7a21feb9697aaf75",
		"arm64": "eb187837a2230d4047161ac0be008584e16b46f726e9c9490ee35dc6b17d9ba8",
	}},
}

// DefaultNode is the Node.js major version new apps use.
const DefaultNode = "22"

// NodeMajors lists the supported Node.js majors, oldest first.
func NodeMajors() []string {
	m := make([]string, 0, len(NodeReleases))
	for k := range NodeReleases {
		m = append(m, k)
	}
	sort.Strings(m)
	return m
}

// NodeArch is Node.js's name for a Go architecture.
func NodeArch(goarch string) string {
	if goarch == "amd64" {
		return "x64"
	}
	return goarch
}

// NodeDir is where a pinned Node.js release is unpacked.
func NodeDir(major string) string {
	return "/usr/local/lib/skpanel/node-v" + NodeReleases[major].Version
}

const (
	// SystemdDir holds unit files and drop-ins the panel writes (the same
	// on every systemd distribution).
	SystemdDir = "/etc/systemd/system"
	appUnitDir = SystemdDir
	AppConfDir = "/etc/skpanel-apps"
	// Ports for apps: AppPortBase + the site's id.
	AppPortBase = 20000
	appPortMax  = 64999
)

func AppDir(slug string) string       { return HomeDir(slug) + "/app" }
func AppUnit(slug string) string      { return "skp-app-" + slug }
func AppUnitFile(slug string) string  { return appUnitDir + "/" + AppUnit(slug) + ".service" }
func AppEnvFile(slug string) string   { return AppConfDir + "/" + slug + ".env" }
func AppStartFile(slug string) string { return AppConfDir + "/" + slug + ".start" }
func AppVenv(slug string) string      { return AppDir(slug) + "/.venv" }
func AppShellFile(slug string) string { return HomeDir(slug) + "/.skpanel-app-env" }
func IsAppKind(kind string) bool      { return kind == "node" || kind == "python" }
func AppPort(siteID int64) int        { return AppPortBase + int(siteID) }
func DefaultAppCommand(kind string) string {
	if kind == "python" {
		return "python app.py"
	}
	return "npm start"
}

var (
	envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	// Set by the panel; an app cannot override them.
	reservedEnv = []string{"PORT", "HOST", "HOME", "USER", "LOGNAME", "PATH", "SHELL", "VIRTUAL_ENV"}
)

const (
	maxEnvVars    = 60
	maxEnvValue   = 4096
	maxAppCommand = 500
)

// DefaultAppMemoryMB is an app's memory limit unless changed.
const DefaultAppMemoryMB = 512

// ValidApp checks an app's settings for a site of the given kind.
func ValidApp(kind string, a agentproto.AppSpec) error {
	switch kind {
	case "node":
		if _, ok := NodeReleases[a.Version]; !ok {
			return fault.Invalid(fmt.Sprintf("choose Node.js %s", strings.Join(NodeMajors(), ", ")))
		}
	case "python":
		if a.Version != "" {
			return fault.Invalid("Python apps use the server's Python 3")
		}
	default:
		return fault.Invalid("only Node.js and Python sites run an app")
	}
	cmd := strings.TrimSpace(a.Command)
	if cmd == "" || len(a.Command) > maxAppCommand || strings.ContainsAny(a.Command, "\n\r\x00") {
		return fault.Invalid(fmt.Sprintf("enter the start command on one line (up to %d characters)", maxAppCommand))
	}
	if a.Port < AppPortBase || a.Port > appPortMax {
		return fault.Invalid("the app's port is out of range")
	}
	if a.MemoryMB < 128 || a.MemoryMB > 16384 {
		return fault.Invalid("the memory limit must be 128 MB to 16 GB")
	}
	if len(a.Env) > maxEnvVars {
		return fault.Invalid(fmt.Sprintf("an app can have at most %d environment variables", maxEnvVars))
	}
	for k, v := range a.Env {
		if !envKeyRe.MatchString(k) {
			return fault.Invalid(fmt.Sprintf("%q is not a valid variable name: use letters, digits and _, not starting with a digit", k))
		}
		if slices.Contains(reservedEnv, strings.ToUpper(k)) {
			return fault.Invalid(fmt.Sprintf("%s is set by the panel and cannot be changed", k))
		}
		if len(v) > maxEnvValue || strings.ContainsAny(v, "\n\r\x00") {
			return fault.Invalid(fmt.Sprintf("the value of %s must be one line of up to %d characters", k, maxEnvValue))
		}
	}
	return nil
}

// RenderAppEnv renders the app's environment file for systemd
// (EnvironmentFile: one KEY="value" per line; no variable expansion).
func RenderAppEnv(a agentproto.AppSpec) []byte {
	keys := make([]string, 0, len(a.Env))
	for k := range a.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# Managed by skpanel: the app's environment variables. Changes here are overwritten.\n")
	for _, k := range keys {
		v := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a.Env[k])
		fmt.Fprintf(&b, "%s=\"%s\"\n", k, v)
	}
	return []byte(b.String())
}

// RenderAppStart renders the script systemd runs: the start command in the
// app's folder.
func RenderAppStart(s agentproto.SiteSpec) []byte {
	return []byte("#!/bin/bash\n# Managed by skpanel: the start command for " + s.Domain + ". Change it in the panel.\ncd " +
		AppDir(s.Slug) + " || exit 1\n" + strings.TrimSpace(s.App.Command) + "\n")
}

// AppProfileHook makes login shells (SSH and the browser terminal) load a
// website's app environment, so node, npm, python and pip are the app's.
const AppProfileHook = "/etc/profile.d/skpanel-app.sh"

// AppProfileHookScript is the content of AppProfileHook.
const AppProfileHookScript = `# Managed by skpanel: loads a website's Node.js or Python environment.
if [ -n "$HOME" ] && [ -r "$HOME/.skpanel-app-env" ] && [ "$(id -u)" -ne 0 ]; then
	. "$HOME/.skpanel-app-env"
fi
`

// RenderAppShellEnv renders the shell settings for a website's own shells:
// the app's Node.js or virtual environment first on PATH, and package
// caches in the site's writable tmp folder (its home belongs to root).
func RenderAppShellEnv(s agentproto.SiteSpec) []byte {
	home := HomeDir(s.Slug)
	var b strings.Builder
	b.WriteString("# Managed by skpanel: the app's environment for your shells. Changes here are overwritten.\n")
	if s.Kind == "node" {
		fmt.Fprintf(&b, "export PATH=\"%s/bin:$PATH\"\n", NodeDir(s.App.Version))
		fmt.Fprintf(&b, "export npm_config_cache=\"%s/tmp/.npm\"\nexport npm_config_update_notifier=false\n", home)
	} else {
		fmt.Fprintf(&b, "export VIRTUAL_ENV=\"%s\"\nexport PATH=\"$VIRTUAL_ENV/bin:$PATH\"\n", AppVenv(s.Slug))
		fmt.Fprintf(&b, "export PIP_CACHE_DIR=\"%s/tmp/.pip-cache\"\n", home)
	}
	return []byte(b.String())
}

var appUnitTmpl = template.Must(template.New("unit").Parse(`# Managed by skpanel: the app for {{.Domain}}. Changes here are overwritten.
[Unit]
Description=App for {{.Domain}} (skpanel)
After=network.target {{.Database}}.service
# An app that crashes is started again every RestartSec for as long as it
# is switched on, however often it was started before (systemd would
# otherwise give up after 5 starts in 10 seconds).
StartLimitIntervalSec=0

[Service]
Type=simple
User={{.User}}
Group={{.User}}
WorkingDirectory={{.Dir}}
Environment=PORT={{.Port}} HOST=127.0.0.1 HOME={{.Home}} USER={{.User}} PATH={{.Path}}
{{- range .Extra}}
Environment={{.}}
{{- end}}
EnvironmentFile=-{{.EnvFile}}
ExecStart=/bin/bash {{.Start}}
Restart=always
RestartSec=3
TimeoutStopSec=20
MemoryMax={{.MemoryMB}}M
MemorySwapMax=0
TasksMax=512
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=full
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
LockPersonality=yes
SyslogIdentifier={{.Unit}}

[Install]
WantedBy=multi-user.target
`))

// RenderAppUnit renders the app's systemd service.
func RenderAppUnit(s agentproto.SiteSpec, h Host) ([]byte, error) {
	if err := ValidateSite(s); err != nil {
		return nil, err
	}
	if !IsAppKind(s.Kind) {
		return nil, fault.Invalid("not an app site")
	}
	path := "/usr/local/bin:/usr/bin:/bin"
	var extra []string
	if s.Kind == "node" {
		path = NodeDir(s.App.Version) + "/bin:" + path
		extra = append(extra, "NODE_ENV=production")
	} else {
		path = AppVenv(s.Slug) + "/bin:" + path
		extra = append(extra, "VIRTUAL_ENV="+AppVenv(s.Slug), "PYTHONUNBUFFERED=1")
	}
	var b bytes.Buffer
	err := appUnitTmpl.Execute(&b, map[string]any{
		"Database": h.OS.Services.Database,
		"Domain":   s.Domain, "User": SystemUser(s.Slug), "Dir": AppDir(s.Slug), "Home": HomeDir(s.Slug),
		"Port": strconv.Itoa(s.App.Port), "Path": path, "Extra": extra, "EnvFile": AppEnvFile(s.Slug),
		"Start": AppStartFile(s.Slug), "MemoryMB": s.App.MemoryMB, "Unit": AppUnit(s.Slug),
	})
	return b.Bytes(), err
}
