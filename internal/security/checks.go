package security

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

// PHPEndOfLife is when each PHP release stops getting security fixes
// (php.net/supported-versions).
var PHPEndOfLife = map[string]time.Time{
	"7.4": time.Date(2022, 11, 28, 0, 0, 0, 0, time.UTC),
	"8.0": time.Date(2023, 11, 26, 0, 0, 0, 0, time.UTC),
	"8.1": time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.2": time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.3": time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC),
	"8.4": time.Date(2028, 12, 31, 0, 0, 0, 0, time.UTC),
}

// facts is what the score is worked out from.
type facts struct {
	audit     agentproto.SecurityAudit
	sites     []sites.Site
	malware   MalwareSummary
	panelPort int
	now       time.Time
}

var checks = []func(facts) Check{
	firewallCheck, fail2banCheck, sshRootCheck, sshPasswordCheck, autoUpdatesCheck, pendingUpdatesCheck,
	rebootCheck, databasesCheck, openPortsCheck, certificatesCheck, phpCheck, worldWritableCheck, malwareCheck,
}

// Evaluate turns what the agent and the panel know into checks.
func Evaluate(a agentproto.SecurityAudit, list []sites.Site, mal MalwareSummary, panelPort int, now time.Time) []Check {
	f := facts{audit: a, sites: list, malware: mal, panelPort: panelPort, now: now}
	out := make([]Check, len(checks))
	for i, check := range checks {
		out[i] = check(f)
	}
	return out
}

func (c Check) is(status, detail string) Check {
	c.Status, c.Detail = status, detail
	return c
}

func (c Check) fixedBy(fix, label string) Check {
	c.Fix, c.FixLabel = fix, label
	return c
}

func firewallCheck(f facts) Check {
	c := Check{ID: "firewall", Title: "Firewall is on", Weight: 15, Link: "/security/firewall"}
	switch {
	case f.audit.FirewallActive:
		return c.is(Pass, "Only the ports you allow can be reached from the internet.")
	case !f.audit.FirewallInstalled:
		return c.is(Fail, "The firewall (UFW) is not installed, so every listening service can be reached from the internet.").fixedBy("install_ufw", "Install firewall")
	}
	return c.is(Fail, "The firewall is off, so every listening service can be reached from the internet.").fixedBy("firewall_enable", "Turn on")
}

func fail2banCheck(f facts) Check {
	c := Check{ID: "fail2ban", Title: "Password guessing is blocked (Fail2ban)", Weight: 10, Link: "/security/fail2ban"}
	switch {
	case f.audit.Fail2banRunning:
		return c.is(Pass, "Addresses that keep failing to log in are banned automatically.")
	case !f.audit.Fail2banInstalled:
		return c.is(Fail, "Nothing stops bots from guessing passwords for SSH, the panel or WordPress.").fixedBy("install_fail2ban", "Install Fail2ban")
	}
	return c.is(Fail, "Fail2ban is installed but not running.").fixedBy("fail2ban_setup", "Start Fail2ban")
}

func sshRootCheck(f facts) Check {
	c := Check{ID: "ssh_root", Title: "Root cannot log in with a password", Weight: 10, Link: "/security/ssh"}
	ssh := f.audit.SSH
	const attacked = "Root can log in with a password, the account bots attack most. "
	switch {
	case !ssh.Installed:
		return c.is(NA, "No SSH server is installed.")
	case ssh.PermitRootLogin == "no":
		return c.is(Pass, "Root cannot log in over SSH at all.")
	case ssh.PermitRootLogin == "prohibit-password" || ssh.PermitRootLogin == "forced-commands-only" || !ssh.PasswordAuth:
		return c.is(Pass, "Root can log in over SSH only with a key.")
	case ssh.RootKeys == 0:
		return c.is(Fail, attacked+"Add your SSH key for root first; then this can be switched to keys only.")
	}
	return c.is(Fail, attacked+"Root has "+plural(ssh.RootKeys, "SSH key", "SSH keys")+", so password login can be switched off.").fixedBy("ssh_root_keys", "Keys only for root")
}

func sshPasswordCheck(f facts) Check {
	c := Check{ID: "ssh_password", Title: "SSH uses keys, not passwords", Weight: 5, Link: "/security/ssh"}
	switch {
	case !f.audit.SSH.Installed:
		return c.is(NA, "No SSH server is installed.")
	case !f.audit.SSH.PasswordAuth:
		return c.is(Pass, "SSH accepts keys only (sites with SFTP passwords switched on are the exception).")
	case f.audit.SSH.RootKeys > 0:
		return c.is(Warn, "SSH accepts passwords for every account.").fixedBy("ssh_passwords_off", "Keys only")
	}
	return c.is(Warn, "SSH accepts passwords for every account. Add your SSH key for root before switching to keys only.")
}

func autoUpdatesCheck(f facts) Check {
	c := Check{ID: "auto_updates", Title: "Security updates install automatically", Weight: 10}
	if f.audit.AutoUpdates {
		return c.is(Pass, "Ubuntu installs security fixes every day on its own.")
	}
	return c.is(Fail, "Security fixes wait until someone installs them by hand.").fixedBy("auto_updates_on", "Turn on")
}

func pendingUpdatesCheck(f facts) Check {
	c := Check{ID: "pending_updates", Title: "No security updates waiting", Weight: 10}
	a := f.audit
	switch {
	case a.SecurityUpdates > 0:
		return c.is(Fail, plural(a.SecurityUpdates, "security update is", "security updates are")+" waiting ("+plural(a.PendingUpdates, "update", "updates")+" in total).").
			fixedBy("install_updates", "Install updates")
	case a.PendingUpdates > 0:
		return c.is(Pass, plural(a.PendingUpdates, "regular update is", "regular updates are")+" available; none of them fix security problems.").
			fixedBy("install_updates", "Install updates")
	}
	return c.is(Pass, "Every installed package is up to date.")
}

func rebootCheck(f facts) Check {
	c := Check{ID: "reboot", Title: "No restart pending", Weight: 5}
	if f.audit.RebootRequired {
		return c.is(Warn, "Updates (usually a new kernel) take effect after the server restarts. Restart it at a quiet time.")
	}
	return c.is(Pass, "The server runs its latest installed kernel and libraries.")
}

var databasePorts = map[int]string{3306: "MariaDB", 5432: "PostgreSQL"}

func databasesCheck(f facts) Check {
	c := Check{ID: "mariadb_public", Title: "Databases are not open to the internet", Weight: 10}
	for _, l := range f.audit.Listening {
		name := databasePorts[l.Port]
		if l.Proto != "tcp" || name == "" || !l.Public {
			continue
		}
		detail := fmt.Sprintf("%s listens on %s:%d, reachable from outside. Keep it on this server unless you need remote access, and then allow only your addresses in the firewall.", name, l.Address, l.Port)
		if f.audit.FirewallActive {
			return c.is(Warn, detail+" The firewall decides who can actually reach it.")
		}
		return c.is(Fail, detail)
	}
	return c.is(Pass, "MariaDB and PostgreSQL only listen on this server.")
}

func openPortsCheck(f facts) Check {
	c := Check{ID: "open_ports", Title: "No unexpected open ports", Weight: 5, Link: "/security/firewall"}
	extra := unexpectedPorts(f)
	switch {
	case len(extra) == 0:
		return c.is(Pass, "Only SSH, the panel and websites listen for outside connections.")
	case f.audit.FirewallActive:
		return c.is(Pass, "Other services listen ("+strings.Join(extra, ", ")+"), but the firewall decides who reaches them.")
	}
	return c.is(Warn, "These services accept connections from anywhere: "+strings.Join(extra, ", ")+". Turn on the firewall or stop what you do not use.")
}

// unexpectedPorts names the public sockets other than SSH, the panel, the
// websites and the databases (checked on their own). DHCP and chrony are
// client sockets.
func unexpectedPorts(f facts) []string {
	known := map[int]bool{80: true, 443: true, f.audit.SSH.Port: true, f.panelPort: true, 3306: true, 5432: true}
	client := map[int]bool{68: true, 546: true, 323: true}
	var out []string
	for _, l := range f.audit.Listening {
		if !l.Public || known[l.Port] || (l.Proto == "udp" && client[l.Port]) {
			continue
		}
		name := l.Proto + "/" + strconv.Itoa(l.Port)
		if l.Process != "" {
			name += " (" + l.Process + ")"
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func certificatesCheck(f facts) Check {
	c := Check{ID: "certificates", Title: "Website certificates are valid", Weight: 5, Link: "/sites"}
	var valid, bad []string
	for _, s := range f.sites {
		switch s.SSLState {
		case sites.SSLActive:
			valid = append(valid, s.Display)
			if !s.SSLExpires.IsZero() && s.SSLExpires.Sub(f.now) < 14*24*time.Hour {
				bad = append(bad, s.Display+" (expires "+s.SSLExpires.Format("2 Jan")+")")
			}
		case sites.SSLError:
			bad = append(bad, s.Display+" (certificate failed)")
		}
	}
	switch {
	case len(bad) > 0:
		return c.is(Fail, "Needs attention: "+strings.Join(bad, ", ")+".")
	case len(valid) == 0:
		return c.is(NA, "No website has a certificate yet.")
	}
	return c.is(Pass, plural(len(valid), "certificate is", "certificates are")+" valid for at least two more weeks.")
}

func phpCheck(f facts) Check {
	c := Check{ID: "php_versions", Title: "Websites run supported PHP versions", Weight: 5, Link: "/sites"}
	var old []string
	phpSites := 0
	for _, s := range f.sites {
		if s.Kind != "php" || s.PHP == "" {
			continue
		}
		phpSites++
		if eol, ok := PHPEndOfLife[s.PHP]; ok && f.now.After(eol) {
			old = append(old, s.Display+" (PHP "+s.PHP+")")
		}
	}
	switch {
	case phpSites == 0:
		return c.is(NA, "No PHP websites.")
	case len(old) > 0:
		return c.is(Fail, "PHP no longer gets security fixes for: "+strings.Join(old, ", ")+". Switch them to a newer PHP in the site's settings.")
	}
	return c.is(Pass, "Every PHP website runs a version that still gets security fixes.")
}

func worldWritableCheck(f facts) Check {
	c := Check{ID: "world_writable", Title: "No website files writable by everyone", Weight: 5}
	ww := f.audit.WorldWritable
	if len(ww) == 0 {
		return c.is(Pass, "Website files can only be changed by their own site.")
	}
	detail := "Any account on the server can change: " + strings.Join(ww[:min(5, len(ww))], ", ")
	if len(ww) > 5 {
		detail += fmt.Sprintf(" and %d more", len(ww)-5)
	}
	return c.is(Fail, detail+". Set them to 644 (files) or 755 (folders) in the file manager.")
}

func malwareCheck(f facts) Check {
	c := Check{ID: "malware", Title: "Websites are scanned for malware", Weight: 10, Link: "/security/malware"}
	switch last := f.malware.LastScan; {
	case !f.audit.ClamAVInstalled:
		return c.is(Fail, "No malware scanner is installed.").fixedBy("install_clamav", "Install scanner")
	case f.malware.Open > 0:
		return c.is(Fail, plural(f.malware.Open, "suspicious file needs", "suspicious files need")+" a decision.")
	case len(f.sites) == 0:
		return c.is(NA, "No websites to scan yet.")
	case last.IsZero() || f.now.Sub(last) > 8*24*time.Hour:
		return c.is(Warn, "The websites have not been scanned in the last week.").fixedBy("malware_scan", "Scan now")
	default:
		return c.is(Pass, "The last scan ("+last.Format("2 Jan 15:04")+") found nothing that needs a decision.")
	}
}
