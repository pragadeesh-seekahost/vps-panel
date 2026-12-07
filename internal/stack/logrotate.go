package stack

import (
	"fmt"
	"path/filepath"
)

func SiteLogrotateName(slug string) string { return "skpanel-site-" + slug }

const PanelLogrotateName = "skpanel"

const (
	SiteLogSize = "20M"
	SiteLogKeep = 4
)

func RenderSiteLogrotate(slug string) []byte {
	user := SystemUser(slug)
	return []byte(fmt.Sprintf(`# Managed by skpanel: this website's logs. Changes here are overwritten.
%s/logs/*.log {
	su %s %s
	size %s
	rotate %d
	compress
	missingok
	notifempty
	copytruncate
}
`, HomeDir(slug), user, user, SiteLogSize, SiteLogKeep))
}

func RenderPanelLogrotate(logDir, panelUser, panelGroup, webLogs string) []byte {
	b := fmt.Sprintf(`# Managed by skpanel: the panel's own logs. Changes here are overwritten.
%s {
	su %s %s
	weekly
	maxsize 50M
	rotate 8
	compress
	delaycompress
	missingok
	notifempty
	copytruncate
}
`, filepath.Join(logDir, "*.log"), panelUser, panelGroup)
	if webLogs != "" {
		b += fmt.Sprintf(`
%s {
	daily
	rotate 14
	compress
	delaycompress
	missingok
	notifempty
	copytruncate
}
`, filepath.Join(webLogs, "skp-*.log"))
	}
	return []byte(b)
}
