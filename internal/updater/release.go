package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/release"
)

// stage downloads, verifies and unpacks a release into releases/<version>.
func (u *Updater) stage(ctx context.Context, res CheckResult, version string) (string, error) {
	info, err := res.client.GetTargetInfo(res.artifact)
	if err != nil {
		return "", err
	}
	var custom struct {
		Version string `json:"version"`
		Arch    string `json:"arch"`
	}
	if info.Custom == nil || json.Unmarshal(*info.Custom, &custom) != nil || custom.Version != version || custom.Arch != u.cfg.Arch {
		return "", fmt.Errorf("artifact %s is not signed as %s/%s", res.artifact, version, u.cfg.Arch)
	}
	tarball := filepath.Join(u.cfg.StateDir, "downloads", path.Base(res.artifact))
	if _, _, err := res.client.DownloadTarget(info, tarball, ""); err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer os.Remove(tarball)

	dest := filepath.Join(u.cfg.Prefix, "releases", version)
	tmp := dest + ".partial"
	_ = os.RemoveAll(tmp)
	if err := extract(tarball, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	if err := verifyBinary(ctx, filepath.Join(tmp, "skpanel"), version); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	_ = os.RemoveAll(dest) // a stale copy from an earlier failed attempt
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

const maxReleaseBytes = 256 << 20

// extract unpacks a release tarball, stripping its top-level directory and
// refusing anything but regular files and directories inside dest.
func extract(tarball, dest string) error {
	f, err := os.Open(tarball)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if err := extractEntry(tr, h, dest, &total); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "skpanel")); err != nil {
		return errors.New("release has no skpanel binary")
	}
	return nil
}

// extractEntry writes one entry under dest, without its top folder
// (skpanel_<v>_linux_<arch>/).
func extractEntry(tr *tar.Reader, h *tar.Header, dest string, total *int64) error {
	name := path.Clean(h.Name)
	if path.IsAbs(name) || strings.HasPrefix(name, "../") || name == ".." {
		return fmt.Errorf("unsafe path %q in release", h.Name)
	}
	_, rel, ok := strings.Cut(name, "/")
	if !ok || rel == "" {
		return nil
	}
	target := filepath.Join(dest, filepath.FromSlash(rel))
	if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
		return fmt.Errorf("unsafe path %q in release", h.Name)
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0o755)
	case tar.TypeReg:
	default:
		return fmt.Errorf("release contains unsupported entry %q", h.Name)
	}
	if *total += h.Size; *total > maxReleaseBytes {
		return errors.New("release is too large")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if h.Mode&0o111 != 0 {
		mode = 0o755
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(tr, h.Size)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// verifyBinary runs the new binary's `version` command and checks it reports
// the version the signed metadata promised.
func verifyBinary(ctx context.Context, bin, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return fmt.Errorf("new binary does not run: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 || fields[1] != version {
		return fmt.Errorf("new binary reports %q, expected version %s", strings.TrimSpace(string(out)), version)
	}
	return nil
}

func (u *Updater) currentDir() (string, error) {
	link := filepath.Join(u.cfg.Prefix, "current")
	target, err := os.Readlink(link)
	if err != nil {
		return "", fmt.Errorf("%s is not a release symlink: %w", link, err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(u.cfg.Prefix, target)
	}
	return filepath.Clean(target), nil
}

// switchTo atomically repoints <prefix>/current.
func (u *Updater) switchTo(dir string) error {
	link := filepath.Join(u.cfg.Prefix, "current")
	tmp := link + ".new"
	_ = os.Remove(tmp)
	if err := os.Symlink(dir, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, link)
}

type installed struct {
	dir     string
	version release.Version
	ok      bool
}

// releases lists installed releases, newest version first.
func (u *Updater) releases() []installed {
	entries, err := os.ReadDir(filepath.Join(u.cfg.Prefix, "releases"))
	if err != nil {
		return nil
	}
	var out []installed
	for _, e := range entries {
		if !e.IsDir() || strings.HasSuffix(e.Name(), ".partial") {
			continue
		}
		v, err := release.ParseVersion(e.Name())
		out = append(out, installed{dir: filepath.Join(u.cfg.Prefix, "releases", e.Name()), version: v, ok: err == nil})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ok != out[j].ok {
			return out[i].ok
		}
		return out[i].version.Compare(out[j].version) > 0
	})
	return out
}

// prune keeps only the current release and the previous one (to roll back).
func (u *Updater) prune(current, previous string) {
	for _, r := range u.releases() {
		if r.dir == current || r.dir == previous {
			continue
		}
		if err := os.RemoveAll(r.dir); err != nil {
			u.cfg.Log.Warn("prune release", "dir", r.dir, "err", err)
		}
	}
}

// pruneBackups keeps the five newest database backups.
func (u *Updater) pruneBackups() {
	dir := filepath.Join(u.cfg.StateDir, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fi struct {
		name string
		mod  time.Time
	}
	var files []fi
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			files = append(files, fi{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for i := 5; i < len(files); i++ {
		_ = os.Remove(filepath.Join(dir, files[i].name))
	}
}
