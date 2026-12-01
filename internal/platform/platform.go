// Package platform is the only part of skpanel that knows about Linux
// distributions: package names and the package manager, where PHP-FPM keeps
// its pools, service names, the web server's user, the firewall tool and how
// automatic updates are switched on.
//
// Everything else asks a Profile. Adding a distribution means adding a
// Profile (and, for a new family, a PackageManager) and a CI job; features do
// not change. A system without a Profile is refused with one message, the
// same in the installer, the agent and `skpanel doctor`.
package platform

import (
	"fmt"
	"slices"
	"strings"
)

// Family groups distributions that share a package manager and layout.
type Family string

const FamilyDebian Family = "debian" // Ubuntu, Debian: apt, dpkg

// Component names a piece of software the panel installs. Profiles map each
// to the distribution's package names.
type Component string

const (
	CompNginx       Component = "nginx"
	CompMariaDB     Component = "mariadb"
	CompPythonApps  Component = "python-apps" // Python 3, venv and pip for apps
	CompFirewall    Component = "firewall"
	CompFail2ban    Component = "fail2ban"
	CompClamAV      Component = "clamav"
	CompAutoUpdates Component = "auto-updates"
	CompOpenSSH     Component = "openssh"
	CompAppGuard    Component = "app-guard" // nftables, for the app port guard
	CompPostgreSQL  Component = "postgresql"
)

// Profile describes one supported release.
type Profile struct {
	// Key identifies the release: "ubuntu-24.04".
	Key string
	// Name is how messages name it: "Ubuntu 24.04 LTS".
	Name string
	// OS is what the server reported (set by Detect).
	OS     OS
	Family Family

	PHP      PHP
	Web      WebServer
	Database Database
	Postgres PostgreSQL
	SSH      SSH
	Services Services
	// Firewall is the firewall tool the panel drives: "ufw".
	Firewall string
	// LogrotateDir holds logrotate's per-package rules.
	LogrotateDir string
	packages     map[Component][]string

	match func(OS) bool
}

// Packages returns the distribution's packages for a component; the first
// one is the component's main package (its version is the one shown).
func (p *Profile) Packages(c Component) []string {
	return slices.Clone(p.packages[c])
}

// MainPackage is the package whose installed version stands for c.
func (p *Profile) MainPackage(c Component) string {
	if pk := p.packages[c]; len(pk) > 0 {
		return pk[0]
	}
	return ""
}

// PHP is how the distribution packages PHP-FPM, one release per version.
type PHP struct {
	// Native is the PHP version the distribution ships itself; others come
	// from Extra.
	Native string
	// Extra is the repository with the other versions.
	Extra Repo
	// SocketDir holds the pools' sockets.
	SocketDir string
	// SharedDir holds PHP libraries the distribution installs for every
	// site (PEAR and friends); sites' open_basedir includes it.
	SharedDir string

	confRoot   string   // "/etc/php": confRoot/<v>/fpm/pool.d
	unit       string   // "php%s-fpm"
	binary     string   // "/usr/sbin/php-fpm%s"
	cli        string   // "/usr/bin/php%s"
	pkg        string   // "php%s-%s": version, extension
	extensions []string // installed with every version; "fpm" first
}

func (p PHP) PoolDir(v string) string        { return p.confRoot + "/" + v + "/fpm/pool.d" }
func (p PHP) PoolFile(v, name string) string { return p.PoolDir(v) + "/" + name + ".conf" }
func (p PHP) Socket(name string) string      { return p.SocketDir + "/" + name + ".sock" }
func (p PHP) FPMUnit(v string) string        { return fmt.Sprintf(p.unit, v) }
func (p PHP) FPMBinary(v string) string      { return fmt.Sprintf(p.binary, v) }
func (p PHP) CLI(v string) string            { return fmt.Sprintf(p.cli, v) }
func (p PHP) IsNative(v string) bool         { return v == p.Native }
func (p PHP) FPMPackage(v string) string     { return fmt.Sprintf(p.pkg, v, p.extensions[0]) }
func (p PHP) Packages(v string) (pkgs []string) {
	for _, e := range p.extensions {
		pkgs = append(pkgs, fmt.Sprintf(p.pkg, v, e))
	}
	return pkgs
}

// Repo is an extra package repository.
type Repo struct {
	// Name is how the repository is added (an apt "ppa:owner/name").
	Name string
	// Marker is a glob that exists once the repository is set up.
	Marker string
}

// WebServer describes the distribution's Nginx.
type WebServer struct {
	// User and Group run Nginx; site groups include the user so Nginx can
	// read static files, and PHP sockets belong to them.
	User, Group string
	// Binary is the nginx program.
	Binary string
	// StockSite is the distribution's default site, which the panel
	// replaces with its own ("" when there is none).
	StockSite string
	// LogsRotated is true when the distribution's own logrotate rule covers
	// every file in the web server's log folder (the panel's site logs).
	LogsRotated bool
}

// Database describes the distribution's MariaDB.
type Database struct {
	// TuningFile is where the panel's memory settings go (a directory the
	// server reads last).
	TuningFile string
	// Client is the mariadb command-line client.
	Client string
	// DataDir holds the databases (imports grow it).
	DataDir string
}

// SSH describes the distribution's OpenSSH server.
type SSH struct {
	Daemon string // sshd program
	// DropInDir is read by sshd_config's Include.
	DropInDir string
	// RuntimeDir must exist for `sshd -t` (privilege separation).
	RuntimeDir string
	// NoLogin is the shell of accounts that may not log in.
	NoLogin string
}

// Services names the systemd units, without ".service".
type Services struct {
	WebServer string
	Database  string
	// PostgreSQL is the main cluster's unit ("postgresql@16-main"); the
	// distribution's postgresql.service only starts clusters and always
	// looks active.
	PostgreSQL string
	SSH        string
	Cron       string
	Fail2ban   string
	Redis      string
	// ClamDaemon is ClamAV's scanner daemon (the panel scans with
	// clamscan, but the daemon may be installed); FreshClam updates
	// signatures.
	ClamDaemon string
	FreshClam  string
}

// PostgreSQL is the release's PostgreSQL: one cluster, "main", of the
// version the release ships.
type PostgreSQL struct {
	Version string // major version: "16"
}

// BinDir holds the server's programs (postgres, pg_ctl).
func (p PostgreSQL) BinDir() string { return "/usr/lib/postgresql/" + p.Version + "/bin" }

// ConfDir is the main cluster's drop-in folder (postgresql.conf includes it).
func (p PostgreSQL) ConfDir() string { return "/etc/postgresql/" + p.Version + "/main/conf.d" }

// DataDir is the main cluster's data.
func (p PostgreSQL) DataDir() string { return "/var/lib/postgresql/" + p.Version + "/main" }

// UnsupportedError is returned for a system without a Profile.
type UnsupportedError struct{ OS OS }

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("skpanel supports %s; this server runs %s", SupportedNames(), e.OS)
}

// supported lists every release skpanel runs on.
var supported = []Profile{
	ubuntu("22.04", "Ubuntu 22.04 LTS", "8.1", "14"),
	ubuntu("24.04", "Ubuntu 24.04 LTS", "8.3", "16"),
}

// Detect reads the server's os-release under root and returns its Profile,
// or an *UnsupportedError.
func Detect(root string) (*Profile, error) {
	o, err := ReadOS(root)
	if err != nil {
		return nil, err
	}
	return ForOS(o)
}

// ForOS returns the Profile for a release, or an *UnsupportedError.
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

// ByKey returns a supported release's Profile by key ("ubuntu-24.04"), for
// tests and tools.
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

// All returns every supported release's Profile.
func All() []*Profile {
	out := make([]*Profile, 0, len(supported))
	for _, s := range supported {
		p, _ := ByKey(s.Key)
		out = append(out, p)
	}
	return out
}

// SupportedNames lists the supported releases for messages:
// "Ubuntu 22.04 LTS and Ubuntu 24.04 LTS".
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
