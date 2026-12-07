package stack

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// Any local user may reach any loopback port or listen on a free one. Per app port, only the site's
// own user may send from it, and only it, the web server and root may connect to it.

const (
	AppGuardTable = "skpanel_apps"
	AppGuardFile  = AppConfDir + "/guard.nft"
	AppGuardUnit  = "skpanel-app-guard"
	NftBinary     = "/usr/sbin/nft"
)

func AppGuardUnitFile() string { return SystemdDir + "/" + AppGuardUnit + ".service" }

type AppGuardEntry struct {
	Port int
	UID  int
}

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
