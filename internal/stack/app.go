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
	// Retired: no longer offered for new apps or as a change, because it gets no more security
	// fixes. It stays here so that apps already on it keep running until their owner moves them.
	Retired bool
}

var NodeReleases = map[string]NodeRelease{
	"20": {Version: "20.20.2", Retired: true, SHA256: map[string]string{
		"amd64": "df770b2a6f130ed8627c9782c988fda9669fa23898329a61a871e32f965e007d",
		"arm64": "73093db209e4e9e09dd7d15a47aeaab1b74833830df03efa5f942a1122c5fa71",
	}},
	"22": {Version: "22.24.0", SHA256: map[string]string{
		"amd64": "d97f6cf3dcda8aac8401ffc168b0e6b6debb387a10816752e40e4bc88de33fa2",
		"arm64": "2c80687029b236cb3db838be270e061391b6cee0bf32ac9aa303a3f15c405152",
	}},
	"24": {Version: "24.24.0", SHA256: map[string]string{
		"amd64": "e18f625c59096773a08eabc889e41a9b44a265478ca3ad36441b66f8216dde17",
		"arm64": "1d72b6c0f94bed300f455af7a57c373b1b899cf6768c51176b336a200db5de31",
	}},
	"26": {Version: "26.15.0", SHA256: map[string]string{
		"amd64": "8cca2e7a67e8e7d21ba7929638b18c5ad1c77a3229c1105b687dd1522b7c3fc6",
		"arm64": "9e5b85bcf94d014fa1790a3215f9d72974ad5832fa9f9b9459fa01d415fd30af",
	}},
}

const DefaultNode = "24"

// NodeMajors lists the versions offered for new apps and changes.
func NodeMajors() []string {
	m := make([]string, 0, len(NodeReleases))
	for k, r := range NodeReleases {
		if !r.Retired {
			m = append(m, k)
		}
	}
	sort.Slice(m, func(i, j int) bool { return versionLess(m[i], m[j]) })
	return m
}

// OfferedVersion says whether an app may be made with, or moved to, this version. A retired
// Node.js and the server's Python stay valid for the apps already on them, but are not offered.
func OfferedVersion(kind, version string) error {
	switch kind {
	case "node":
		if r, ok := NodeReleases[version]; ok && r.Retired {
			return fault.Invalid(fmt.Sprintf("Node.js %s no longer gets security fixes: choose %s", version, strings.Join(NodeMajors(), ", ")))
		}
	case "python":
		if version == ServerPython {
			return fault.Invalid(fmt.Sprintf("choose Python %s", strings.Join(PythonVersions(), ", ")))
		}
	}
	return nil
}

// PythonRelease is an official CPython build from the python-build-standalone project, the builds
// uv and other installers use: the same Python on every supported Ubuntu, independent of the
// system's Python, checked against the project's published checksum.
type PythonRelease struct {
	Version string
	Build   string
	SHA256  map[string]string
}

var PythonReleases = map[string]PythonRelease{
	"3.12": {Version: "3.12.16", Build: "20261215", SHA256: map[string]string{
		"amd64": "482ab7e324d42b0701f9ae88a8a86e9591b84a9a89d69e91d760796474609aad",
		"arm64": "377068f63325422b75679c9c1b3f9a73d5630ea545b289cfe4bc6b969dfd1c20",
	}},
	"3.13": {Version: "3.13.18", Build: "20261215", SHA256: map[string]string{
		"amd64": "ff74eb4cbfedf13968cb04545b4626bbcd1c05bf976f7dbaa625cb5143ef44b7",
		"arm64": "6ba18019c976442543df14609e3c8d32943a85dff417900cea3fc9290a61748d",
	}},
	"3.14": {Version: "3.14.11", Build: "20261215", SHA256: map[string]string{
		"amd64": "af8720bd1e0d71d84f3da6cbf0d8ac93fc1bc381e868f173c880a3f134bd0b19",
		"arm64": "0d5e1d3b73331d78d11d2d8653f20fb6efb1ac2fac62845cd7fdd87dc2da2758",
	}},
}

// DefaultPython is the version the most packages support.
const DefaultPython = "3.13"

// ServerPython is the Version of Python apps made before a version could be chosen: they use the
// server's own python3 (3.10 on Ubuntu 22.04, 3.12 on 24.04, 3.14 on 26.04) until their owner picks a version.
const ServerPython = ""

func PythonVersions() []string {
	m := make([]string, 0, len(PythonReleases))
	for k := range PythonReleases {
		m = append(m, k)
	}
	sort.Slice(m, func(i, j int) bool { return versionLess(m[i], m[j]) })
	return m
}

func PythonDir(minor string) string {
	return "/usr/local/lib/skpanel/python-" + PythonReleases[minor].Version
}

// PythonBin is the python3 an app's virtual environment is made with.
func PythonBin(minor string) string {
	if minor == ServerPython {
		return "/usr/bin/python3"
	}
	return PythonDir(minor) + "/bin/python3"
}

func PythonArchive(minor, goarch string) (name, url string) {
	rel := PythonReleases[minor]
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[goarch]
	name = fmt.Sprintf("cpython-%s+%s-%s-unknown-linux-gnu-install_only_stripped.tar.gz", rel.Version, rel.Build, arch)
	return name, "https://github.com/astral-sh/python-build-standalone/releases/download/" + rel.Build + "/" + strings.Replace(name, "+", "%2B", 1)
}

// versionLess compares dotted numbers: 3.9 before 3.10.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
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
		if _, ok := PythonReleases[a.Version]; !ok && a.Version != ServerPython {
			return fault.Invalid(fmt.Sprintf("choose Python %s", strings.Join(PythonVersions(), ", ")))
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
		if s.App.Version != ServerPython {
			path = PythonDir(s.App.Version) + "/bin:" + path
		}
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
