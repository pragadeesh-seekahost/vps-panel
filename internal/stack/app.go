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

type NodeRelease struct {
	Version string
	SHA256  map[string]string
}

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

const DefaultNode = "22"

func NodeMajors() []string {
	m := make([]string, 0, len(NodeReleases))
	for k := range NodeReleases {
		m = append(m, k)
	}
	sort.Strings(m)
	return m
}

func NodeArch(goarch string) string {
	if goarch == "amd64" {
		return "x64"
	}
	return goarch
}

func NodeDir(major string) string {
	return "/usr/local/lib/skpanel/node-v" + NodeReleases[major].Version
}

const (
	SystemdDir  = "/etc/systemd/system"
	appUnitDir  = SystemdDir
	AppConfDir  = "/etc/skpanel-apps"
	AppPortBase = 20000
	appPortMax  = 64999
)

func AppDir(slug string) string       { return HomeDir(slug) + "/app" }
func AppUnit(slug string) string      { return "skp-app-" + slug }
func AppUnitFile(slug string) string  { return appUnitDir + "/" + AppUnit(slug) + ".service" }
func AppEnvFile(slug string) string   { return AppConfDir + "/" + slug + ".env" }
func AppStartFile(slug string) string { return AppConfDir + "/" + slug + ".start" }
func AppVenv(slug string) string      { return AppDir(slug) + "/.venv" }
func IsAppKind(kind string) bool      { return kind == "node" || kind == "python" }
func AppPort(siteID int64) int        { return AppPortBase + int(siteID) }
func DefaultAppCommand(kind string) string {
	if kind == "python" {
		return "python app.py"
	}
	return "npm start"
}

var (
	envKeyRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	reservedEnv = []string{"PORT", "HOST", "HOME", "USER", "LOGNAME", "PATH", "SHELL", "VIRTUAL_ENV"}
)

const (
	maxEnvVars    = 60
	maxEnvValue   = 4096
	maxAppCommand = 500
)

const DefaultAppMemoryMB = 512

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
	if err := validStatic(a.Static); err != nil {
		return err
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

const maxStaticDirs = 5

var (
	staticPathRe = regexp.MustCompile(`^(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)+/$`)
	// Folders may be hidden (.next/static), but never "." or "..".
	staticFolderRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+){0,3}$`)
)

// validStatic: a path ends in "/" (as does its alias), so "/static../" cannot reach outside the folder.
func validStatic(dirs []agentproto.StaticDir) error {
	if len(dirs) > maxStaticDirs {
		return fault.Invalid(fmt.Sprintf("an app can have at most %d static folders", maxStaticDirs))
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if !staticPathRe.MatchString(d.Path) || len(d.Path) > 100 || slices.Contains(strings.Split(d.Path, "/"), "..") || strings.HasPrefix(d.Path, "/.well-known/") {
			return fault.Invalid(fmt.Sprintf("%q is not a URL path for static files: write it like /static/, with a slash at both ends", d.Path))
		}
		if seen[d.Path] {
			return fault.Invalid(fmt.Sprintf("%s is listed twice", d.Path))
		}
		seen[d.Path] = true
		parts := strings.Split(d.Folder, "/")
		if !staticFolderRe.MatchString(d.Folder) || len(d.Folder) > 100 || slices.Contains(parts, ".") || slices.Contains(parts, "..") {
			return fault.Invalid(fmt.Sprintf("enter the folder for %s as a path inside the app folder, such as staticfiles or .next/static (up to 4 levels)", d.Path))
		}
	}
	return nil
}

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

// ParseAppEnv reads a file written by RenderAppEnv back into KEY=value pairs, for the commands the
// agent runs with the app's environment (the build). Lines it did not write are skipped.
func ParseAppEnv(b []byte) []string {
	var env []string
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok || !envKeyRe.MatchString(k) || len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
			continue
		}
		var val strings.Builder
		for i := 1; i < len(v)-1; i++ {
			if v[i] == '\\' && i+1 < len(v)-1 {
				i++
			}
			val.WriteByte(v[i])
		}
		env = append(env, k+"="+val.String())
	}
	return env
}

func RenderAppStart(s agentproto.SiteSpec) []byte {
	return []byte("#!/bin/bash\n# Managed by skpanel: the start command for " + s.Domain + ". Change it in the panel.\ncd " +
		AppDir(s.Slug) + " || exit 1\n" + strings.TrimSpace(s.App.Command) + "\n")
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
