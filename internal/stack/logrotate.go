package stack

import (
	"fmt"
	"path/filepath"
)

// Log rotation. Every log the panel creates has a rule, so none can fill
// the disk: a site's own logs (PHP errors, cron output) rotate as the
// site's user, because its log folder is the user's to write; the panel's
// logs rotate as the panel's user. copytruncate keeps the open file of a
// running PHP-FPM or panel process valid.

// SiteLogrotateName names a site's rule file in logrotate's folder.
func SiteLogrotateName(slug string) string { return "skpanel-site-" + slug }

// PanelLogrotateName names the panel's own rule file.
const PanelLogrotateName = "skpanel"

// SiteLogSize is the size at which a site's log is rotated (logrotate runs
// daily); SiteLogKeep is how many old ones are kept, compressed.
const (
	SiteLogSize = "20M"
	SiteLogKeep = 4
)

// RenderSiteLogrotate renders the rule for a site's logs folder.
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

// RenderPanelLogrotate renders the rule for the panel's logs in logDir,
// owned by panelUser and panelGroup. webLogs, when not empty, is the web
// server's log folder for distributions that do not rotate it themselves.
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
