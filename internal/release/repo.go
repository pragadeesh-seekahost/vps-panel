package release

import (
	"cmp"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"

	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

var roles = []string{"root", "targets", "snapshot", "timestamp"}

// Short timestamp expiry bounds how long an attacker can replay old signed metadata to freeze updates.
const (
	DefaultRootExpiry      = 365 * 24 * time.Hour
	DefaultTargetsExpiry   = 90 * 24 * time.Hour
	DefaultSnapshotExpiry  = 30 * 24 * time.Hour
	DefaultTimestampExpiry = 3 * 24 * time.Hour
)

func keyPath(keysDir, role string) string { return filepath.Join(keysDir, role+".key") }

func writeKey(keysDir, role string, k ed25519.PrivateKey) error {
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return err
	}
	p := keyPath(keysDir, role)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func LoadSigner(keysDir, role string) (signature.Signer, error) {
	raw, err := os.ReadFile(keyPath(keysDir, role))
	if err != nil {
		return nil, fmt.Errorf("%s key: %w", role, err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s key: no PEM block", role)
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s key: %w", role, err)
	}
	ek, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s key: not ed25519", role)
	}
	return signature.LoadSigner(ek, crypto.Hash(0))
}

func Init(dir, keysDir string, now time.Time) error {
	if err := os.MkdirAll(keysDir, 0o700); err != nil {
		return err
	}
	for _, sub := range []string{"metadata", "targets"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "metadata", "1.root.json")); err == nil {
		return errors.New("repository already initialised")
	}

	root := metadata.Root(now.Add(DefaultRootExpiry))
	for _, role := range roles {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		if err := writeKey(keysDir, role, priv); err != nil {
			return err
		}
		k, err := metadata.KeyFromPublicKey(priv.Public())
		if err != nil {
			return err
		}
		if err := root.Signed.AddKey(k, role); err != nil {
			return err
		}
	}
	targets := metadata.Targets(now.Add(DefaultTargetsExpiry))
	snapshot := metadata.Snapshot(now.Add(DefaultSnapshotExpiry))
	timestamp := metadata.Timestamp(now.Add(DefaultTimestampExpiry))

	if err := signAndWrite(dir, keysDir, "root", root, "1.root.json"); err != nil {
		return err
	}
	if err := signAndWrite(dir, keysDir, "targets", targets, "1.targets.json"); err != nil {
		return err
	}
	if err := signAndWrite(dir, keysDir, "snapshot", snapshot, "1.snapshot.json"); err != nil {
		return err
	}
	return signAndWrite(dir, keysDir, "timestamp", timestamp, "timestamp.json")
}

type signable interface {
	ClearSignatures()
	Sign(signature.Signer) (*metadata.Signature, error)
	ToFile(string, bool) error
}

func signAndWrite(dir, keysDir, role string, m signable, name string) error {
	s, err := LoadSigner(keysDir, role)
	if err != nil {
		return err
	}
	m.ClearSignatures()
	if _, err := m.Sign(s); err != nil {
		return fmt.Errorf("sign %s: %w", role, err)
	}
	return m.ToFile(filepath.Join(dir, "metadata", name), true)
}

var versionedName = regexp.MustCompile(`^(\d+)\.(root|targets|snapshot)\.json$`)

func latest(dir, role string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "metadata"))
	if err != nil {
		return "", err
	}
	best, bestN := "", 0
	for _, e := range entries {
		m := versionedName.FindStringSubmatch(e.Name())
		if m == nil || m[2] != role {
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n > bestN {
			best, bestN = e.Name(), n
		}
	}
	if best == "" {
		return "", fmt.Errorf("no %s metadata in %s", role, dir)
	}
	return filepath.Join(dir, "metadata", best), nil
}

func RootJSON(dir string) ([]byte, error) {
	p, err := latest(dir, "root")
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

type PublishOptions struct {
	Channel        string
	Version        string
	Artifacts      map[string]string
	Revoke         []string
	MinVersion     string
	NotesURL       string
	AllowDowngrade bool
	// InstallURL is the address the repository is served from. With it, a stable release also
	// gets the install script behind the one-line install command.
	InstallURL string
}

func Publish(dir, keysDir string, o PublishOptions, now time.Time) error {
	if err := o.validate(); err != nil {
		return err
	}
	tp, err := latest(dir, "targets")
	if err != nil {
		return err
	}
	targets, err := metadata.Targets().FromFile(tp)
	if err != nil {
		return err
	}
	prev, err := readManifest(dir, targets, o.Channel)
	if err != nil {
		return err
	}
	m, err := newManifest(o, prev, now)
	if err != nil {
		return err
	}
	builds, err := addArtifacts(dir, targets, o, &m)
	if err != nil {
		return err
	}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if _, err := addTarget(dir, targets, ChannelTarget(o.Channel), mb, nil); err != nil {
		return err
	}
	targets.Signed.Version++
	targets.Signed.Expires = now.Add(DefaultTargetsExpiry).UTC()
	if err := signAndWrite(dir, keysDir, "targets", targets, fmt.Sprintf("%d.targets.json", targets.Signed.Version)); err != nil {
		return err
	}
	if err := resignSnapshotAndTimestamp(dir, keysDir, targets.Signed.Version, now); err != nil {
		return err
	}
	return writeInstaller(dir, o, builds)
}

// writeInstaller writes the install script once everything it points at is in place.
func writeInstaller(dir string, o PublishOptions, builds []InstallerRelease) error {
	if o.Channel != "stable" || o.InstallURL == "" {
		return nil
	}
	script, err := Installer(o.InstallURL, o.Version, builds)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, InstallerFile), script, 0o644)
}

func (o PublishOptions) validate() error {
	if !ValidChannel(o.Channel) {
		return fmt.Errorf("invalid channel %q", o.Channel)
	}
	if _, err := ParseVersion(o.Version); err != nil {
		return err
	}
	if len(o.Artifacts) == 0 {
		return errors.New("at least one artifact is required")
	}
	if o.InstallURL != "" {
		if err := ValidInstallURL(o.InstallURL); err != nil {
			return err
		}
	}
	for arch := range o.Artifacts {
		if arch != "amd64" && arch != "arm64" {
			return fmt.Errorf("unsupported arch %q", arch)
		}
	}
	for _, r := range o.Revoke {
		if _, err := ParseVersion(r); err != nil {
			return fmt.Errorf("revoke: %w", err)
		}
	}
	if o.MinVersion != "" {
		if _, err := ParseVersion(o.MinVersion); err != nil {
			return fmt.Errorf("min version: %w", err)
		}
	}
	return nil
}

func newManifest(o PublishOptions, prev *Manifest, now time.Time) (Manifest, error) {
	m := Manifest{Schema: 1, Channel: o.Channel, Latest: o.Version, Artifacts: map[string]string{},
		MinVersion: o.MinVersion, NotesURL: o.NotesURL, ReleasedAt: now.UTC().Format(time.RFC3339)}
	if prev != nil {
		if !o.AllowDowngrade && !Newer(o.Version, prev.Latest) {
			return m, fmt.Errorf("version %s is not newer than %s on %s (use AllowDowngrade to force)", o.Version, prev.Latest, o.Channel)
		}
		m.Revoked = append(m.Revoked, prev.Revoked...)
		m.MinVersion = cmp.Or(m.MinVersion, prev.MinVersion)
	}
	for _, r := range o.Revoke {
		if !m.IsRevoked(r) {
			m.Revoked = append(m.Revoked, r)
		}
	}
	if m.IsRevoked(o.Version) {
		return m, fmt.Errorf("version %s is revoked on %s", o.Version, o.Channel)
	}
	sort.Strings(m.Revoked)
	return m, nil
}

func addArtifacts(dir string, targets *metadata.Metadata[metadata.TargetsType], o PublishOptions, m *Manifest) ([]InstallerRelease, error) {
	var builds []InstallerRelease
	for _, arch := range slices.Sorted(maps.Keys(o.Artifacts)) {
		data, err := os.ReadFile(o.Artifacts[arch])
		if err != nil {
			return nil, err
		}
		name := ArtifactTarget(o.Version, arch)
		custom, _ := json.Marshal(map[string]string{"version": o.Version, "arch": arch})
		stored, err := addTarget(dir, targets, name, data, custom)
		if err != nil {
			return nil, err
		}
		m.Artifacts[arch] = name
		sum := sha256.Sum256(data)
		builds = append(builds, InstallerRelease{Arch: arch, Path: stored, SHA256: hex.EncodeToString(sum[:])})
	}
	return builds, nil
}

// addTarget stores data under its hashed name and returns that name's path in the repository.
func addTarget(dir string, targets *metadata.Metadata[metadata.TargetsType], name string, data, custom []byte) (string, error) {
	info, err := metadata.TargetFile().FromBytes(name, data, "sha256")
	if err != nil {
		return "", err
	}
	if custom != nil {
		raw := json.RawMessage(custom)
		info.Custom = &raw
	}
	targets.Signed.Targets[name] = info
	sum := sha256.Sum256(data)
	stored := path.Join("targets", path.Dir(name), hex.EncodeToString(sum[:])+"."+path.Base(name))
	out := filepath.Join(dir, filepath.FromSlash(stored))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	return stored, os.WriteFile(out, data, 0o644)
}

func readManifest(dir string, targets *metadata.Metadata[metadata.TargetsType], channel string) (*Manifest, error) {
	name := ChannelTarget(channel)
	info, ok := targets.Signed.Targets[name]
	if !ok {
		return nil, nil
	}
	h := hex.EncodeToString(info.Hashes["sha256"])
	data, err := os.ReadFile(filepath.Join(dir, "targets", "channels", h+"."+channel+".json"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func resignSnapshotAndTimestamp(dir, keysDir string, targetsVersion int64, now time.Time) error {
	sp, err := latest(dir, "snapshot")
	if err != nil {
		return err
	}
	snapshot, err := metadata.Snapshot().FromFile(sp)
	if err != nil {
		return err
	}
	snapshot.Signed.Meta["targets.json"] = &metadata.MetaFiles{Version: targetsVersion}
	snapshot.Signed.Version++
	snapshot.Signed.Expires = now.Add(DefaultSnapshotExpiry).UTC()
	if err := signAndWrite(dir, keysDir, "snapshot", snapshot, fmt.Sprintf("%d.snapshot.json", snapshot.Signed.Version)); err != nil {
		return err
	}
	return resignTimestamp(dir, keysDir, snapshot.Signed.Version, now)
}

func resignTimestamp(dir, keysDir string, snapshotVersion int64, now time.Time) error {
	timestamp, err := metadata.Timestamp().FromFile(filepath.Join(dir, "metadata", "timestamp.json"))
	if err != nil {
		return err
	}
	if snapshotVersion > 0 {
		timestamp.Signed.Meta["snapshot.json"] = &metadata.MetaFiles{Version: snapshotVersion}
	}
	timestamp.Signed.Version++
	timestamp.Signed.Expires = now.Add(DefaultTimestampExpiry).UTC()
	return signAndWrite(dir, keysDir, "timestamp", timestamp, "timestamp.json")
}

func RefreshTimestamp(dir, keysDir string, now time.Time) error {
	return resignTimestamp(dir, keysDir, 0, now)
}
