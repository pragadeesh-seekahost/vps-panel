package platform

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// OS identifies a Linux distribution release, from /etc/os-release.
type OS struct {
	ID         string   // "ubuntu", "debian", "almalinux", ...
	IDLike     []string // "debian", "rhel", ...
	VersionID  string   // "24.04", "12", "9.4"
	Codename   string   // "noble", "bookworm"; empty where not used
	PrettyName string   // "Ubuntu 24.04.1 LTS"
}

// String names the release for messages.
func (o OS) String() string {
	if o.PrettyName != "" {
		return o.PrettyName
	}
	if o.ID == "" {
		return "an unknown Linux system"
	}
	return strings.TrimSpace(o.ID + " " + o.VersionID)
}

// ReadOS reads root/etc/os-release (root is "/" on a real system; tests use
// a temporary directory). It falls back to root/usr/lib/os-release, as the
// os-release specification asks.
func ReadOS(root string) (OS, error) {
	var lastErr error
	for _, p := range []string{"etc/os-release", "usr/lib/os-release"} {
		b, err := os.ReadFile(filepath.Join(root, p))
		if err == nil {
			return ParseOSRelease(b), nil
		}
		lastErr = err
	}
	return OS{}, fmt.Errorf("reading os-release: %w", lastErr)
}

// ParseOSRelease parses the os-release format: KEY=value lines, values
// optionally quoted with shell quoting.
func ParseOSRelease(b []byte) OS {
	vals := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		vals[k] = unquote(v)
	}
	o := OS{
		ID:         strings.ToLower(vals["ID"]),
		VersionID:  vals["VERSION_ID"],
		Codename:   vals["VERSION_CODENAME"],
		PrettyName: vals["PRETTY_NAME"],
	}
	if o.Codename == "" {
		o.Codename = vals["UBUNTU_CODENAME"]
	}
	for f := range strings.FieldsSeq(strings.ToLower(vals["ID_LIKE"])) {
		o.IDLike = append(o.IDLike, f)
	}
	return o
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		if v[0] == '"' {
			if u, err := strconv.Unquote(v); err == nil {
				return u
			}
		}
		return v[1 : len(v)-1]
	}
	return v
}
