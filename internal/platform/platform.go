// Package platform knows the supported Linux releases: packages, paths and service names.
package platform

import (
	"fmt"
	"slices"
	"strings"
)

type Family string

const FamilyDebian Family = "debian"

type Component string

const (
	CompNginx       Component = "nginx"
	CompMariaDB     Component = "mariadb"
	CompPythonApps  Component = "python-apps"
	CompFirewall    Component = "firewall"
	CompFail2ban    Component = "fail2ban"
	CompClamAV      Component = "clamav"
	CompAutoUpdates Component = "auto-updates"
	CompOpenSSH     Component = "openssh"
	CompAppGuard    Component = "app-guard"
	CompPostgreSQL  Component = "postgresql"
	CompMailRelay   Component = "mail-relay"
	CompGit         Component = "git"
)

type Profile struct {
	Key    string
	Name   string
	OS     OS
	Family Family

	PHP          PHP
	Web          WebServer
	Database     Database
	Postgres     PostgreSQL
	SSH          SSH
	Services     Services
	Firewall     string
	LogrotateDir string
	packages     map[Component][]string
	preseed      map[Component][]string

	match func(OS) bool
}

func (p *Profile) Packages(c Component) []string {
	return slices.Clone(p.packages[c])
}

// Preseed is the answers a component's packages need before they are installed, in
// debconf-set-selections form, so the install asks nothing and starts nothing unconfigured.
func (p *Profile) Preseed(c Component) []string {
	return slices.Clone(p.preseed[c])
}

func (p *Profile) MainPackage(c Component) string {
	if pk := p.packages[c]; len(pk) > 0 {
		return pk[0]
	}
	return ""
}

type PHP struct {
	Native      string
	Recommended string
	Extra       Repo
	SocketDir   string
	SharedDir   string

	confRoot   string
	unit       string
	binary     string
	cli        string
	pkg        string
	extensions []string
}

func (p PHP) PoolDir(v string) string        { return p.confRoot + "/" + v + "/fpm/pool.d" }
func (p PHP) PoolFile(v, name string) string { return p.PoolDir(v) + "/" + name + ".conf" }
func (p PHP) Socket(v, name string) string   { return p.SocketDir + "/" + name + "-php" + v + ".sock" }
func (p PHP) FPMUnit(v string) string        { return fmt.Sprintf(p.unit, v) }
func (p PHP) FPMBinary(v string) string      { return fmt.Sprintf(p.binary, v) }
func (p PHP) CLI(v string) string            { return fmt.Sprintf(p.cli, v) }
func (p PHP) IsNative(v string) bool         { return v == p.Native }
func (p PHP) FPMPackage(v string) string     { return fmt.Sprintf(p.pkg, v, p.extensions[0]) }
func (p PHP) Packages(v string) (pkgs []string) {
	for _, e := range p.extensions {
		if e == "opcache" && opcacheBuiltIn(v) {
			continue
		}
		pkgs = append(pkgs, fmt.Sprintf(p.pkg, v, e))
	}
	return pkgs
}

// opcacheBuiltIn tells whether PHP v has OPcache as part of PHP itself, with no package of its
// own: from PHP 8.5 on.
func opcacheBuiltIn(v string) bool {
	var major, minor int
	if _, err := fmt.Sscanf(v, "%d.%d", &major, &minor); err != nil {
		return false
	}
	return major > 8 || major == 8 && minor >= 5
}

type Repo struct {
	Name   string
	Marker string
	// Index is the URL of the package list it publishes, with the release codename and the
	// architecture as %s, so what it offers is known before it is added to the server.
	Index string
}

func (r Repo) IndexURL(codename, arch string) string { return fmt.Sprintf(r.Index, codename, arch) }

type WebServer struct {
	User, Group string
	Binary      string
	PIDFile     string
	StockSite   string
	LogsRotated bool
}

type Database struct {
	TuningFile string
	Client     string
	DataDir    string
}

type SSH struct {
	Daemon     string
	DropInDir  string
	RuntimeDir string
	NoLogin    string
}

type Services struct {
	WebServer  string
	Database   string
	PostgreSQL string
	SSH        string
	Cron       string
	Fail2ban   string
	Redis      string
	ClamDaemon string
	FreshClam  string
	// Mail is the systemd unit that runs Postfix.
	Mail string
}

type PostgreSQL struct {
	Version string
}

func (p PostgreSQL) BinDir() string { return "/usr/lib/postgresql/" + p.Version + "/bin" }

func (p PostgreSQL) ConfDir() string { return "/etc/postgresql/" + p.Version + "/main/conf.d" }

func (p PostgreSQL) DataDir() string { return "/var/lib/postgresql/" + p.Version + "/main" }

type UnsupportedError struct{ OS OS }

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("skpanel supports %s; this server runs %s", SupportedNames(), e.OS)
}

var supported = []Profile{
	ubuntu(release{version: "22.04", name: "Ubuntu 22.04 LTS", nativePHP: "8.1", recommendedPHP: "8.3", postgres: "14", mailUnit: "postfix@-.service"}),
	ubuntu(release{version: "24.04", name: "Ubuntu 24.04 LTS", nativePHP: "8.3", recommendedPHP: "8.3", postgres: "16", mailUnit: "postfix@-.service"}),
	ubuntu(release{version: "26.04", name: "Ubuntu 26.04 LTS", nativePHP: "8.5", recommendedPHP: "8.5", postgres: "18", mailUnit: "postfix.service"}),
}

func Detect(root string) (*Profile, error) {
	o, err := ReadOS(root)
	if err != nil {
		return nil, err
	}
	return ForOS(o)
}

func ForOS(o OS) (*Profile, error) {
	for i := range supported {
		if supported[i].match(o) {
			p := supported[i]
			p.OS = o
			p.packages = cloneMap(p.packages)
			return &p, nil
		}
	}
	return nil, &UnsupportedError{OS: o}
}

func ByKey(key string) (*Profile, bool) {
	for i := range supported {
		if supported[i].Key == key {
			p := supported[i]
			p.packages = cloneMap(p.packages)
			return &p, true
		}
	}
	return nil, false
}

func All() []*Profile {
	out := make([]*Profile, 0, len(supported))
	for _, s := range supported {
		p, _ := ByKey(s.Key)
		out = append(out, p)
	}
	return out
}

func SupportedNames() string {
	names := make([]string, len(supported))
	for i, s := range supported {
		names[i] = s.Name
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func cloneMap(m map[Component][]string) map[Component][]string {
	out := make(map[Component][]string, len(m))
	for k, v := range m {
		out[k] = slices.Clone(v)
	}
	return out
}
