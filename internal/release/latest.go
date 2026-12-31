package release

import (
	"encoding/json"
	"path/filepath"

	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

// LatestFile describes the current stable release for the website's download page, at the root
// of the repository next to the install script.
const LatestFile = "latest.json"

type Latest struct {
	Version        string     `json:"version"`
	ReleasedAt     string     `json:"released_at"`
	NotesURL       string     `json:"notes_url,omitempty"`
	InstallCommand string     `json:"install_command"`
	Downloads      []Download `json:"downloads"`
}

// Download is one release tarball, for downloading by hand.
type Download struct {
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

// InstallCommand is the one-line install command for a repository served from base.
func InstallCommand(base string) string {
	return "curl -fsSL " + base + "/" + InstallerFile + " | sudo bash"
}

// writeInstaller writes the install script, then the download page's description of the
// release, once everything they point at is in place. Only stable releases have them.
func writeInstaller(dir string, o PublishOptions, m Manifest, builds []InstallerRelease) error {
	if o.Channel != "stable" || o.InstallURL == "" {
		return nil
	}
	script, err := Installer(o.InstallURL, o.Version, builds)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(filepath.Join(dir, InstallerFile), script, 0o644); err != nil {
		return err
	}
	latest := Latest{Version: o.Version, ReleasedAt: m.ReleasedAt, NotesURL: o.NotesURL, InstallCommand: InstallCommand(o.InstallURL)}
	for _, b := range builds {
		latest.Downloads = append(latest.Downloads, Download{Arch: b.Arch, URL: o.InstallURL + "/" + b.Path, SHA256: b.SHA256, Size: b.Size})
	}
	data, err := json.MarshalIndent(latest, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, LatestFile), append(data, '\n'), 0o644)
}
