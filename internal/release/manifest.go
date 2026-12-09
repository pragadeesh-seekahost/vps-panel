// Package release defines the signed update repository.
package release

import (
	"fmt"
	"strconv"
	"strings"
)

type Manifest struct {
	Schema     int               `json:"schema"`
	Channel    string            `json:"channel"`
	Latest     string            `json:"latest"`
	Artifacts  map[string]string `json:"artifacts"`
	MinVersion string            `json:"min_version,omitempty"`
	Revoked    []string          `json:"revoked,omitempty"`
	ReleasedAt string            `json:"released_at"`
	NotesURL   string            `json:"notes_url,omitempty"`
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

type Version struct {
	Major, Minor, Patch int
	Pre                 string
}

func ParseVersion(s string) (Version, error) {
	s, _, _ = strings.Cut(strings.TrimPrefix(s, "v"), "+")
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("version %q: want MAJOR.MINOR.PATCH", s)
	}
	var v Version
	for i, n := range []*int{&v.Major, &v.Minor, &v.Patch} {
		var ok bool
		if *n, ok = numericID(parts[i]); !ok {
			return Version{}, fmt.Errorf("version %q: bad number %q", s, parts[i])
		}
	}
	if hasPre {
		for id := range strings.SplitSeq(pre, ".") {
			if !validPreID(id) {
				return Version{}, fmt.Errorf("version %q: bad pre-release %q", s, pre)
			}
		}
	}
	v.Pre = pre
	return v, nil
}

// A word of letters, digits and "-", or a number.
func validPreID(id string) bool {
	if _, ok := numericID(id); ok {
		return true
	}
	const digits = "0123456789"
	return strings.Trim(id, digits) != "" && strings.Trim(id, digits+"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-") == ""
}

// Semantic versioning numbers: digits only, no leading zero.
func numericID(s string) (int, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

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
		an, anum := numericID(a[i])
		bn, bnum := numericID(b[i])
		switch {
		case anum && bnum:
			if an != bn {
				return sign(an - bn)
			}
		case anum:
			return -1
		case bnum:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	return sign(len(a) - len(b))
}

func Newer(a, b string) bool {
	va, err := ParseVersion(a)
	if err != nil {
		return false
	}
	vb, err := ParseVersion(b)
	if err != nil {
		return true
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
