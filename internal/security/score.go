package security

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

// Check results.
const (
	Pass = "pass"
	Warn = "warn" // half the points
	Fail = "fail"
	NA   = "na" // does not apply; left out of the score
)

// Check is one line of the security score.
type Check struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
	Weight   int    `json:"weight"`
	Fix      string `json:"fix,omitempty"`       // a one-click fix (see Fix)
	FixLabel string `json:"fix_label,omitempty"` //
	Link     string `json:"link,omitempty"`      // panel page where it is handled
}

type Overview struct {
	Score   int                      `json:"score"`
	Checks  []Check                  `json:"checks"`
	Audit   agentproto.SecurityAudit `json:"audit"`
	Malware MalwareSummary           `json:"malware"`
	Checked time.Time                `json:"checked"`
}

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

// Overview runs every check.
func (svc *Service) Overview(ctx context.Context, panelPort int) (Overview, error) {
	var a agentproto.SecurityAudit
	if err := svc.agent.Call(ctx, agentproto.OpSecurityAudit, nil, &a); err != nil {
		return Overview{}, err
	}
	list, err := svc.sites.List(ctx)
	if err != nil {
		return Overview{}, err
	}
	mal, err := svc.MalwareSummary(ctx)
	if err != nil {
		return Overview{}, err
	}
	checks := Evaluate(a, list, mal, panelPort, svc.now())
	return Overview{Score: Score(checks), Checks: checks, Audit: a, Malware: mal, Checked: svc.now().UTC()}, nil
}

// Score is the weighted share of passed checks, 0-100.
func Score(checks []Check) int {
	var got, total float64
	for _, c := range checks {
		switch c.Status {
		case Pass:
			got += float64(c.Weight)
		case Warn:
			got += float64(c.Weight) / 2
		case NA:
			continue
		}
		total += float64(c.Weight)
	}
	if total == 0 {
		return 100
	}
	return int(math.Round(100 * got / total))
}

// Evaluate turns what the agent and the panel know into checks.
func Evaluate(a agentproto.SecurityAudit, list []sites.Site, mal MalwareSummary, panelPort int, now time.Time) []Check {
	var cs []Check
	add := func(c Check) { cs = append(cs, c) }

	fw := Check{ID: "firewall", Title: "Firewall is on", Weight: 15, Link: "/security/firewall"}
	switch {
	case a.FirewallActive:
		fw.Status, fw.Detail = Pass, "Only the ports you allow can be reached from the internet."
	case !a.FirewallInstalled:
		fw.Status, fw.Detail, fw.Fix, fw.FixLabel = Fail, "The firewall (UFW) is not installed, so every listening service can be reached from the internet.", "install_ufw", "Install firewall"
	default:
		fw.Status, fw.Detail, fw.Fix, fw.FixLabel = Fail, "The firewall is off, so every listening service can be reached from the internet.", "firewall_enable", "Turn on"
	}
	add(fw)

	f2b := Check{ID: "fail2ban", Title: "Password guessing is blocked (Fail2ban)", Weight: 10, Link: "/security/fail2ban"}
	switch {
	case a.Fail2banRunning:
		f2b.Status, f2b.Detail = Pass, "Addresses that keep failing to log in are banned automatically."
	case !a.Fail2banInstalled:
		f2b.Status, f2b.Detail, f2b.Fix, f2b.FixLabel = Fail, "Nothing stops bots from guessing passwords for SSH, the panel or WordPress.", "install_fail2ban", "Install Fail2ban"
	default:
		f2b.Status, f2b.Detail, f2b.Fix, f2b.FixLabel = Fail, "Fail2ban is installed but not running.", "fail2ban_setup", "Start Fail2ban"
	}
	add(f2b)

	root := Check{ID: "ssh_root", Title: "Root cannot log in with a password", Weight: 10, Link: "/security/ssh"}
	switch {
	case !a.SSH.Installed:
		root.Status, root.Detail = NA, "No SSH server is installed."
	case a.SSH.PermitRootLogin == "no":
		root.Status, root.Detail = Pass, "Root cannot log in over SSH at all."
	case a.SSH.PermitRootLogin == "prohibit-password" || a.SSH.PermitRootLogin == "forced-commands-only" || !a.SSH.PasswordAuth:
		root.Status, root.Detail = Pass, "Root can log in over SSH only with a key."
	case a.SSH.RootKeys == 0:
		root.Status, root.Detail = Fail, "Root can log in with a password, the account bots attack most. Add your SSH key for root first; then this can be switched to keys only."
	default:
		root.Status, root.Detail, root.Fix, root.FixLabel = Fail, "Root can log in with a password, the account bots attack most. Root has "+plural(a.SSH.RootKeys, "SSH key", "SSH keys")+", so password login can be switched off.", "ssh_root_keys", "Keys only for root"
	}
	add(root)

	pw := Check{ID: "ssh_password", Title: "SSH uses keys, not passwords", Weight: 5, Link: "/security/ssh"}
	switch {
	case !a.SSH.Installed:
		pw.Status, pw.Detail = NA, "No SSH server is installed."
	case !a.SSH.PasswordAuth:
		pw.Status, pw.Detail = Pass, "SSH accepts keys only (sites with SFTP passwords switched on are the exception)."
	case a.SSH.RootKeys > 0:
		pw.Status, pw.Detail, pw.Fix, pw.FixLabel = Warn, "SSH accepts passwords for every account.", "ssh_passwords_off", "Keys only"
	default:
		pw.Status, pw.Detail = Warn, "SSH accepts passwords for every account. Add your SSH key for root before switching to keys only."
	}
	add(pw)

	au := Check{ID: "auto_updates", Title: "Security updates install automatically", Weight: 10}
	if a.AutoUpdates {
		au.Status, au.Detail = Pass, "Ubuntu installs security fixes every day on its own."
	} else {
		au.Status, au.Detail, au.Fix, au.FixLabel = Fail, "Security fixes wait until someone installs them by hand.", "auto_updates_on", "Turn on"
	}
	add(au)

	up := Check{ID: "pending_updates", Title: "No security updates waiting", Weight: 10}
	switch {
	case a.SecurityUpdates > 0:
		up.Status, up.Fix, up.FixLabel = Fail, "install_updates", "Install updates"
		up.Detail = plural(a.SecurityUpdates, "security update is", "security updates are") + " waiting (" + plural(a.PendingUpdates, "update", "updates") + " in total)."
	case a.PendingUpdates > 0:
		up.Status, up.Fix, up.FixLabel = Pass, "install_updates", "Install updates"
		up.Detail = plural(a.PendingUpdates, "regular update is", "regular updates are") + " available; none of them fix security problems."
	default:
		up.Status, up.Detail = Pass, "Every installed package is up to date."
	}
	add(up)

	rb := Check{ID: "reboot", Title: "No restart pending", Weight: 5}
	if a.RebootRequired {
		rb.Status, rb.Detail = Warn, "Updates (usually a new kernel) take effect after the server restarts. Restart it at a quiet time."
	} else {
		rb.Status, rb.Detail = Pass, "The server runs its latest installed kernel and libraries."
	}
	add(rb)

	db := Check{ID: "mariadb_public", Title: "Databases are not open to the internet", Weight: 10}
	db.Status, db.Detail = Pass, "MariaDB and PostgreSQL only listen on this server."
	dbNames := map[int]string{3306: "MariaDB", 5432: "PostgreSQL"}
	for _, l := range a.Listening {
		if name := dbNames[l.Port]; l.Proto == "tcp" && name != "" && l.Public {
			db.Status = Fail
			db.Detail = fmt.Sprintf("%s listens on %s:%d, reachable from outside. Keep it on this server unless you need remote access, and then allow only your addresses in the firewall.", name, l.Address, l.Port)
			if a.FirewallActive {
				db.Status = Warn
				db.Detail += " The firewall decides who can actually reach it."
			}
			break
		}
	}
	add(db)

	known := map[int]bool{80: true, 443: true, a.SSH.Port: true, panelPort: true}
	var extra []string
	for _, l := range a.Listening {
		if !l.Public || known[l.Port] || l.Port == 3306 || l.Port == 5432 || (l.Proto == "udp" && (l.Port == 68 || l.Port == 546 || l.Port == 323)) {
			continue // DHCP and chrony are client sockets
		}
		name := l.Proto + "/" + strconv.Itoa(l.Port)
		if l.Process != "" {
			name += " (" + l.Process + ")"
		}
		if !slices.Contains(extra, name) {
			extra = append(extra, name)
		}
	}
	ports := Check{ID: "open_ports", Title: "No unexpected open ports", Weight: 5, Link: "/security/firewall"}
	switch {
	case len(extra) == 0:
		ports.Status, ports.Detail = Pass, "Only SSH, the panel and websites listen for outside connections."
	case a.FirewallActive:
		ports.Status, ports.Detail = Pass, "Other services listen ("+strings.Join(extra, ", ")+"), but the firewall decides who reaches them."
	default:
		ports.Status, ports.Detail = Warn, "These services accept connections from anywhere: "+strings.Join(extra, ", ")+". Turn on the firewall or stop what you do not use."
	}
	add(ports)

	ssl := Check{ID: "certificates", Title: "Website certificates are valid", Weight: 5, Link: "/sites"}
	var withCert, bad []string
	for _, s := range list {
		switch s.SSLState {
		case "active":
			withCert = append(withCert, s.Display)
			if !s.SSLExpires.IsZero() && s.SSLExpires.Sub(now) < 14*24*time.Hour {
				bad = append(bad, s.Display+" (expires "+s.SSLExpires.Format("2 Jan")+")")
			}
		case "error":
			bad = append(bad, s.Display+" (certificate failed)")
		}
	}
	switch {
	case len(bad) > 0:
		ssl.Status, ssl.Detail = Fail, "Needs attention: "+strings.Join(bad, ", ")+"."
	case len(withCert) == 0:
		ssl.Status, ssl.Detail = NA, "No website has a certificate yet."
	default:
		ssl.Status, ssl.Detail = Pass, plural(len(withCert), "certificate is", "certificates are")+" valid for at least two more weeks."
	}
	add(ssl)

	php := Check{ID: "php_versions", Title: "Websites run supported PHP versions", Weight: 5, Link: "/sites"}
	var old []string
	phpSites := 0
	for _, s := range list {
		if s.Kind != "php" || s.PHP == "" {
			continue
		}
		phpSites++
		if eol, ok := PHPEndOfLife[s.PHP]; ok && now.After(eol) {
			old = append(old, s.Display+" (PHP "+s.PHP+")")
		}
	}
	switch {
	case phpSites == 0:
		php.Status, php.Detail = NA, "No PHP websites."
	case len(old) > 0:
		php.Status, php.Detail = Fail, "PHP no longer gets security fixes for: "+strings.Join(old, ", ")+". Switch them to a newer PHP in the site's settings."
	default:
		php.Status, php.Detail = Pass, "Every PHP website runs a version that still gets security fixes."
	}
	add(php)

	ww := Check{ID: "world_writable", Title: "No website files writable by everyone", Weight: 5}
	if len(a.WorldWritable) == 0 {
		ww.Status, ww.Detail = Pass, "Website files can only be changed by their own site."
	} else {
		ww.Status = Fail
		ww.Detail = "Any account on the server can change: " + strings.Join(a.WorldWritable[:min(5, len(a.WorldWritable))], ", ")
		if len(a.WorldWritable) > 5 {
			ww.Detail += fmt.Sprintf(" and %d more", len(a.WorldWritable)-5)
		}
		ww.Detail += ". Set them to 644 (files) or 755 (folders) in the file manager."
	}
	add(ww)

	mw := Check{ID: "malware", Title: "Websites are scanned for malware", Weight: 10, Link: "/security/malware"}
	switch {
	case !a.ClamAVInstalled:
		mw.Status, mw.Detail, mw.Fix, mw.FixLabel = Fail, "No malware scanner is installed.", "install_clamav", "Install scanner"
	case mal.Open > 0:
		mw.Status, mw.Detail = Fail, plural(mal.Open, "suspicious file needs", "suspicious files need")+" a decision."
	case len(list) == 0:
		mw.Status, mw.Detail = NA, "No websites to scan yet."
	case mal.LastScan.IsZero() || now.Sub(mal.LastScan) > 8*24*time.Hour:
		mw.Status, mw.Detail, mw.Fix, mw.FixLabel = Warn, "The websites have not been scanned in the last week.", "malware_scan", "Scan now"
	default:
		mw.Status, mw.Detail = Pass, "The last scan ("+mal.LastScan.Format("2 Jan 15:04")+") found nothing that needs a decision."
	}
	add(mw)
	return cs
}

// FixResult is what a one-click fix started.
type FixResult struct {
	Job     *jobs.Job                   `json:"job,omitempty"`
	Pending *agentproto.FirewallPending `json:"pending,omitempty"` // confirm it like any firewall change
	Added   []string                    `json:"added,omitempty"`
}

// Fix runs a check's one-click fix.
func (svc *Service) Fix(ctx context.Context, actorID int64, id string) (FixResult, error) {
	var res FixResult
	job := func(j jobs.Job, err error) (FixResult, error) {
		if err != nil {
			return res, err
		}
		res.Job = &j
		return res, nil
	}
	switch id {
	case "install_ufw":
		return job(svc.Install(ctx, actorID, "ufw"))
	case "install_fail2ban":
		return job(svc.Install(ctx, actorID, "fail2ban"))
	case "install_clamav":
		return job(svc.Install(ctx, actorID, "clamav"))
	case "install_updates":
		return job(svc.InstallUpdates(ctx, actorID))
	case "malware_scan":
		return job(svc.StartScan(ctx, actorID, 0, "manual"))
	case "firewall_enable":
		r, err := svc.FirewallChange(ctx, agentproto.FirewallChangeParams{Action: "enable"})
		res.Pending, res.Added = r.Pending, r.Added
		return res, err
	case "fail2ban_setup":
		st, err := svc.Fail2ban(ctx)
		if err != nil {
			return res, err
		}
		return res, svc.Fail2banApply(ctx, st.Settings)
	case "auto_updates_on":
		return res, svc.SetAutoUpdates(ctx, true)
	case "ssh_root_keys", "ssh_passwords_off":
		st, err := svc.SSH(ctx)
		if err != nil {
			return res, err
		}
		next := st.Managed
		if id == "ssh_root_keys" {
			next.PermitRootLogin = "prohibit-password"
		} else {
			next.PasswordAuth = "no"
		}
		return res, svc.SSHApply(ctx, agentproto.SSHDApplyParams{Settings: next})
	}
	return res, fault.Invalid("unknown fix")
}
