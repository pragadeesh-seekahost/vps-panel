package stack

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// App port guard. Every website's app listens on its own TCP port on the
// loopback interface, and any local user may connect to any port or listen
// on any free port above 1023. On a server where different people manage
// different websites, one site's code (its app, PHP, cron jobs, shell) could
// then:
//   - talk to another site's app directly, past Nginx (apps often trust
//     requests from 127.0.0.1);
//   - listen on another site's port while that app is stopped, so Nginx
//     sends the other site's visitors, cookies and passwords to it.
//
// The guard is an nftables table on locally sent packets. For each app's
// port:
//   - only the site's own user may send from it, so only that site can
//     answer on it (another user's listener never completes a handshake);
//   - only the site's own user, the web server's user and root may connect
//     to it over the loopback interface.
//
// It keys on the sending process's user, so it covers every way a site runs
// code. Connections to other machines are not affected.

const (
	AppGuardTable = "skpanel_apps"
	AppGuardFile  = AppConfDir + "/guard.nft"
	AppGuardUnit  = "skpanel-app-guard"
	NftBinary     = "/usr/sbin/nft"
)

// AppGuardUnitFile is the guard's systemd unit.
func AppGuardUnitFile() string { return SystemdDir + "/" + AppGuardUnit + ".service" }

// AppGuardEntry is one app: its port and the uid of its site's user.
type AppGuardEntry struct {
	Port int
	UID  int
}

// RenderAppGuard renders the nftables script that replaces the guard table
// at once (nft applies a file as one transaction). webUID is the web
// server's user. With no entries the table stays, empty.
func RenderAppGuard(entries []AppGuardEntry, webUID int) ([]byte, error) {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(a, b AppGuardEntry) int { return a.Port - b.Port })
	var b bytes.Buffer
	b.WriteString("#!" + NftBinary + " -f\n")
	b.WriteString("# Managed by skpanel: each website's app port answers only that website.\n")
	b.WriteString("# Changes here are overwritten.\n")
	fmt.Fprintf(&b, "table inet %s\ndelete table inet %s\n", AppGuardTable, AppGuardTable)
	fmt.Fprintf(&b, "table inet %s {\n\tchain output {\n\t\ttype filter hook output priority filter; policy accept;\n", AppGuardTable)
	for i, e := range sorted {
		if e.Port < AppPortBase || e.Port > appPortMax {
			return nil, fault.Invalid("an app's port is out of range")
		}
		if webUID <= 0 || e.UID < 0 || e.UID == webUID {
			return nil, fault.Invalid("an app's user is not a website user")
		}
		if i > 0 && sorted[i-1].Port == e.Port {
			return nil, fault.Invalid("two apps have the same port")
		}
		p, u := strconv.Itoa(e.Port), strconv.Itoa(e.UID)
		fmt.Fprintf(&b, "\t\tmeta l4proto tcp tcp sport %s meta skuid != %s drop\n", p, u)
		fmt.Fprintf(&b, "\t\toifname \"lo\" tcp dport %s meta skuid != { 0, %d, %s } reject with tcp reset\n", p, webUID, u)
	}
	b.WriteString("\t}\n}\n")
	return b.Bytes(), nil
}

// AppGuardUnitBody loads the guard at boot, before the network and so
// before any app starts (apps start after network.target).
var AppGuardUnitBody = []byte(`# Managed by skpanel. Changes here are overwritten.
[Unit]
Description=skpanel: each website's app port answers only that website
DefaultDependencies=no
Wants=network-pre.target
Before=network-pre.target shutdown.target
Conflicts=shutdown.target
ConditionPathExists=` + AppGuardFile + `

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=` + NftBinary + ` -f ` + AppGuardFile + `

[Install]
WantedBy=sysinit.target
`)
