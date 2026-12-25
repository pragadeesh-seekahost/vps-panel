package stack

// DeployDir holds each website's deploy key and the Git hosts it has met. It is outside the
// site's home, so the site can use its key but not replace it.
const DeployDir = "/etc/skpanel-git"

func DeployKeyDir(slug string) string     { return DeployDir + "/" + slug }
func DeployKeyFile(slug string) string    { return DeployKeyDir(slug) + "/id_ed25519" }
func DeployKnownHosts(slug string) string { return DeployKeyDir(slug) + "/known_hosts" }

// CodeDir is the folder a website's code lives in: the app folder of an app, else the web folder.
func CodeDir(slug, kind string) string {
	if IsAppKind(kind) {
		return AppDir(slug)
	}
	return DocRoot(slug)
}
