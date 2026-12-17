package stack

import (
	"fmt"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// A site's runtime (its PHP version, or its app's Node.js or virtual environment) for the commands
// people run as the site's user: the terminal loads it through the profile hook, cron jobs and
// "Run now" through BASH_ENV. The file keeps its first name, from when only apps had one.
func SiteShellFile(slug string) string { return HomeDir(slug) + "/.skpanel-app-env" }

const SiteProfileHook = "/etc/profile.d/skpanel-app.sh"

const SiteProfileHookScript = `# Managed by skpanel: loads a website's PHP, Node.js or Python environment.
if [ -n "$HOME" ] && [ -r "$HOME/.skpanel-app-env" ] && [ "$(id -u)" -ne 0 ]; then
	. "$HOME/.skpanel-app-env"
fi
`

// ToolsBinDir holds the panel's commands for websites (wp, composer). They run "php" from PATH, so
// they use the website's own PHP version.
const ToolsBinDir = "/usr/local/lib/skpanel/bin"

// PHPBinDir holds a "php" that runs one PHP version, so a site's PATH can choose its version while
// /usr/bin/php stays the server's default.
func PHPBinDir(version string) string { return "/usr/local/lib/skpanel/php" + version + "/bin" }

func RenderPHPCommand(cli string) []byte {
	return []byte("#!/bin/sh\n# Managed by skpanel: PHP for the sites that use this version.\nexec " + cli + " \"$@\"\n")
}

// RenderSiteShellEnv returns nil for a site without a runtime (a static site, or an app not set up
// yet). The file is read by every bash a cron job starts, so PATH is only extended once.
func RenderSiteShellEnv(s agentproto.SiteSpec) []byte {
	home := HomeDir(s.Slug)
	var b strings.Builder
	b.WriteString("# Managed by skpanel: the website's environment for your shells and cron jobs. Changes here are overwritten.\n")
	switch {
	case s.Kind == "php":
		b.WriteString(prependPath(ToolsBinDir))
		b.WriteString(prependPath(PHPBinDir(s.PHP)))
		fmt.Fprintf(&b, "export COMPOSER_HOME=\"%s/tmp/.composer\"\n", home)
	case s.Kind == "node" && s.App != nil:
		b.WriteString(prependPath(NodeDir(s.App.Version) + "/bin"))
		fmt.Fprintf(&b, "export npm_config_cache=\"%s/tmp/.npm\"\nexport npm_config_update_notifier=false\n", home)
	case s.Kind == "python" && s.App != nil:
		fmt.Fprintf(&b, "export VIRTUAL_ENV=\"%s\"\n", AppVenv(s.Slug))
		if s.App.Version != ServerPython {
			b.WriteString(prependPath(PythonDir(s.App.Version) + "/bin"))
		}
		b.WriteString(prependPath(AppVenv(s.Slug) + "/bin"))
		fmt.Fprintf(&b, "export PIP_CACHE_DIR=\"%s/tmp/.pip-cache\"\n", home)
	default:
		return nil
	}
	return []byte(b.String())
}

func prependPath(dir string) string {
	return fmt.Sprintf("case \":$PATH:\" in *\":%s:\"*) ;; *) export PATH=\"%s:$PATH\" ;; esac\n", dir, dir)
}
