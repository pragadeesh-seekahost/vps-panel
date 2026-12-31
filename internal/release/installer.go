package release

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

// InstallerFile is the script behind the one-line install command, at the root of the repository.
const InstallerFile = "install.sh"

//go:embed install.sh.tmpl
var installerText string

var installerTmpl = template.Must(template.New(InstallerFile).Parse(installerText))

// Every value is written into a shell script, so each is held to characters that mean nothing to
// the shell inside double quotes.
var (
	installURL     = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:[0-9]{1,5})?(/[A-Za-z0-9._~-]+)*$`)
	installVersion = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,64}$`)
	installPath    = regexp.MustCompile(`^targets/releases/[0-9a-f]{64}\.skpanel_[0-9A-Za-z.+-]{1,64}_linux_(amd64|arm64)\.tar\.gz$`)
	installSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// InstallerRelease is one build the install script can download: its path under the
// repository's URL, its SHA-256 and its size in bytes.
type InstallerRelease struct {
	Arch, Path, SHA256 string
	Size               int
}

// ValidInstallURL checks the address the repository is served from, as the install script and the
// installed panel will use it.
func ValidInstallURL(u string) error {
	if !installURL.MatchString(u) {
		return fmt.Errorf("install URL %q: want https://host[:port][/path] with no trailing slash", u)
	}
	return nil
}

// Installer returns the install script for version, served from base.
func Installer(base, version string, files []InstallerRelease) ([]byte, error) {
	if err := ValidInstallURL(base); err != nil {
		return nil, err
	}
	if !installVersion.MatchString(version) {
		return nil, fmt.Errorf("version %q cannot go in the install script", version)
	}
	if len(files) == 0 {
		return nil, errors.New("the install script needs at least one build")
	}
	for _, f := range files {
		if (f.Arch != "amd64" && f.Arch != "arm64") || !installPath.MatchString(f.Path) || !installSum.MatchString(f.SHA256) ||
			!strings.HasSuffix(f.Path, "_linux_"+f.Arch+".tar.gz") {
			return nil, fmt.Errorf("build %+v cannot go in the install script", f)
		}
	}
	var b bytes.Buffer
	err := installerTmpl.Execute(&b, struct {
		Base, Version string
		Files         []InstallerRelease
	}{base, version, files})
	return b.Bytes(), err
}
