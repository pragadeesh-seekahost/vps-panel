// Package release defines the signed update repository: the channel
// manifest the updater reads, and (in repo.go) the tooling that builds and
// signs the repository. The repository is plain static files, served by any
// web server or CDN:
//
//	metadata/1.root.json, N.root.json   trusted root history (rotations)
//	metadata/N.targets.json             what can be installed (signed by targets key)
//	metadata/N.snapshot.json            consistent view of targets (snapshot key)
//	metadata/timestamp.json             freshness, re-signed daily (timestamp key)
//	targets/channels/<hash>.<channel>.json
//	targets/releases/<hash>.skpanel_<version>_linux_<arch>.tar.gz
package release

import (
	"fmt"
	"strconv"
	"strings"
)

// Manifest is the signed per-channel description of what servers on that
// channel should run. It is itself a TUF target, so it is covered by the
// same signatures, expiry and rollback protection as the artifacts.
type Manifest struct {
	Schema  int    `json:"schema"`
	Channel string `json:"channel"`
	// Latest is the version servers on this channel should move to.
	Latest string `json:"latest"`
	// Artifacts maps a GOARCH ("amd64", "arm64") to the target path of the
	// release tarball for Latest.
	Artifacts map[string]string `json:"artifacts"`
	// MinVersion forces servers below it to update even if auto-update is off.
	MinVersion string `json:"min_version,omitempty"`
	// Revoked versions must not run: servers on them update at once, and the
	// updater never installs them.
	Revoked    []string `json:"revoked,omitempty"`
	ReleasedAt string   `json:"released_at"`
	NotesURL   string   `json:"notes_url,omitempty"`
}

func ChannelTarget(channel string) string { return "channels/" + channel + ".json" }

func ArtifactTarget(version, arch string) string {
	return fmt.Sprintf("releases/skpanel_%s_linux_%s.tar.gz", version, arch)
}

func (m Manifest) IsRevoked(v string) bool {
	for _, r := range m.Revoked {
		if r == v {
			return true
		}
	}
	return false
}

// ValidChannel accepts lowercase channel names such as "stable" or "beta".
func ValidChannel(c string) bool {
	if c == "" || len(c) > 32 {
		return false
	}
	for _, r := range c {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// Version is a parsed semantic version (MAJOR.MINOR.PATCH[-PRERELEASE]).
type Version struct {
	Major, Minor, Patch int
	Pre                 string
}

func ParseVersion(s string) (Version, error) {
	s = strings.TrimPrefix(s, "v")
	core, pre, _ := strings.Cut(s, "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("version %q: want MAJOR.MINOR.PATCH", s)
	}
	var v Version
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || (len(p) > 1 && p[0] == '0') {
			return Version{}, fmt.Errorf("version %q: bad number %q", s, p)
		}
		switch i {
		case 0:
			v.Major = n
		case 1:
			v.Minor = n
		case 2:
			v.Patch = n
		}
	}
	v.Pre = pre
	return v, nil
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

// Compare returns -1, 0 or 1. A pre-release sorts before its release;
// pre-release identifiers compare per SemVer 2.0 (numeric < alphanumeric).
func (v Version) Compare(o Version) int {
	for _, d := range [3]int{v.Major - o.Major, v.Minor - o.Minor, v.Patch - o.Patch} {
		if d != 0 {
			return sign(d)
		}
	}
	switch {
	case v.Pre == o.Pre:
		return 0
	case v.Pre == "":
		return 1
	case o.Pre == "":
		return -1
	}
	a, b := strings.Split(v.Pre, "."), strings.Split(o.Pre, ".")
	for i := 0; i < len(a) && i < len(b); i++ {
		an, aerr := strconv.Atoi(a[i])
		bn, berr := strconv.Atoi(b[i])
		switch {
		case aerr == nil && berr == nil:
			if an != bn {
				return sign(an - bn)
			}
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	return sign(len(a) - len(b))
}

// Newer reports whether a is a strictly higher version than b. Unparseable
// versions (such as development builds) are never newer.
func Newer(a, b string) bool {
	va, err := ParseVersion(a)
	if err != nil {
		return false
	}
	vb, err := ParseVersion(b)
	if err != nil {
		return true // anything released beats a dev build
	}
	return va.Compare(vb) > 0
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
