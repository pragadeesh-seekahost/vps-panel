package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testInstallURL = "https://updates.example.com:8443/skpanel"

// fakeRelease is a release tarball whose install.sh writes down how it was run.
func fakeRelease(t *testing.T, version, arch string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	script := "#!/bin/sh\nread -r line && echo \"stdin: $line\" >>\"$MARKER\"\necho \"args: $* url: $SKPANEL_UPDATE_URL\" >>\"$MARKER\"\n"
	if err := tw.WriteHeader(&tar.Header{Name: "skpanel_" + version + "_linux_" + arch + "/install.sh", Mode: 0o755, Size: int64(len(script))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(script)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), arch+".tar.gz")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func publishWithInstaller(t *testing.T) (repo string, artifacts map[string]string) {
	t.Helper()
	repo, keys, now := t.TempDir(), t.TempDir(), time.Now()
	if err := Init(repo, keys, now); err != nil {
		t.Fatal(err)
	}
	artifacts = map[string]string{"amd64": fakeRelease(t, "1.2.0", "amd64"), "arm64": fakeRelease(t, "1.2.0", "arm64")}
	if err := Publish(repo, keys, PublishOptions{Channel: "stable", Version: "1.2.0", Artifacts: artifacts, InstallURL: testInstallURL}, now); err != nil {
		t.Fatal(err)
	}
	beta := map[string]string{"amd64": fakeRelease(t, "1.3.0-beta.1", "amd64")}
	if err := Publish(repo, keys, PublishOptions{Channel: "beta", Version: "1.3.0-beta.1", Artifacts: beta, InstallURL: testInstallURL}, now); err != nil {
		t.Fatal(err)
	}
	return repo, artifacts
}

// The install script installs the latest stable release and points at the builds the update
// server serves, by their hashes.
func TestPublishWritesInstaller(t *testing.T) {
	repo, artifacts := publishWithInstaller(t)
	script, err := os.ReadFile(filepath.Join(repo, InstallerFile))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", filepath.Join(repo, InstallerFile)).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v %s", err, out)
	}
	if !strings.Contains(string(script), `version="1.2.0"`) || strings.Contains(string(script), "beta") {
		t.Fatalf("the install script is not for the stable release:\n%s", script)
	}
	for arch, p := range artifacts {
		data, _ := os.ReadFile(p)
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		stored := "targets/releases/" + hash + ".skpanel_1.2.0_linux_" + arch + ".tar.gz"
		if !strings.Contains(string(script), arch+`) file="`+stored+`" sum="`+hash+`"`) {
			t.Errorf("%s build missing from the install script:\n%s", arch, script)
		}
		if got, err := os.ReadFile(filepath.Join(repo, stored)); err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s: the script points at %s, which the repository does not hold: %v", arch, stored, err)
		}
	}
}

// runInstaller runs the install script with stand-ins for id, uname and curl; curl serves files
// from the repository, or the file named by $SERVE.
func runInstaller(t *testing.T, repo string, env ...string) (string, error) {
	t.Helper()
	bin := t.TempDir()
	shims := map[string]string{
		"id":    "#!/bin/sh\necho 0\n",
		"uname": "#!/bin/sh\necho x86_64\n",
		"curl": "#!/bin/sh\nout=\nwhile [ $# -gt 1 ]; do [ \"$1\" = -o ] && out=$2; shift; done\n" +
			"cp \"${SERVE:-$REPO/${1#" + testInstallURL + "/}}\" \"$out\"\n",
	}
	for name, body := range shims {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-s", "--", "--force")
	cmd.Stdin = strings.NewReader(mustRead(t, filepath.Join(repo, InstallerFile)))
	cmd.Env = append([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "REPO=" + repo}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Piped into bash as the one-line command does, the script runs the release's installer with the
// options given, the update server's address and nothing on its input.
func TestInstallerRunsRelease(t *testing.T) {
	repo, _ := publishWithInstaller(t)
	marker := filepath.Join(t.TempDir(), "ran")
	out, err := runInstaller(t, repo, "MARKER="+marker)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := mustRead(t, marker); got != "args: --force url: "+testInstallURL+"\n" {
		t.Fatalf("the release's installer ran with %q", got)
	}
}

// A download that does not match the published SHA-256 is never unpacked or run.
func TestInstallerRefusesTamperedDownload(t *testing.T) {
	repo, _ := publishWithInstaller(t)
	marker := filepath.Join(t.TempDir(), "ran")
	out, err := runInstaller(t, repo, "MARKER="+marker, "SERVE="+fakeRelease(t, "1.2.0", "amd64")+".x")
	if err == nil {
		t.Fatalf("a missing download installed: %s", out)
	}
	other := fakeRelease(t, "1.2.0", "amd64")
	if err := os.WriteFile(other, append([]byte(mustRead(t, other)), 0), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runInstaller(t, repo, "MARKER="+marker, "SERVE="+other)
	if err == nil || !strings.Contains(out, "does not match this release's SHA-256") {
		t.Fatalf("a tampered download: %v %s", err, out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a tampered release's installer ran")
	}
}

func TestInstallerRefusesUnsafeValues(t *testing.T) {
	sum := strings.Repeat("a", 64)
	good := []InstallerRelease{{Arch: "amd64", Path: "targets/releases/" + sum + ".skpanel_1.0.0_linux_amd64.tar.gz", SHA256: sum}}
	if _, err := Installer(testInstallURL, "1.0.0", good); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"http://updates.example.com", "https://updates.example.com/", "https://updates.example.com/$(id)",
		`https://updates.example.com/a"b`, "https://updates.example.com/a b", "https://user@updates.example.com", "https://Updates.example.com", ""} {
		if _, err := Installer(u, "1.0.0", good); err == nil {
			t.Errorf("URL %q accepted", u)
		}
	}
	if _, err := Installer(testInstallURL, "1.0.0$(id)", good); err == nil {
		t.Error("unsafe version accepted")
	}
	for _, b := range []InstallerRelease{
		{Arch: "386", Path: good[0].Path, SHA256: sum},
		{Arch: "arm64", Path: good[0].Path, SHA256: sum},
		{Arch: "amd64", Path: good[0].Path + "`id`", SHA256: sum},
		{Arch: "amd64", Path: good[0].Path, SHA256: "zz"},
	} {
		if _, err := Installer(testInstallURL, "1.0.0", []InstallerRelease{b}); err == nil {
			t.Errorf("build %+v accepted", b)
		}
	}
	if _, err := Installer(testInstallURL, "1.0.0", nil); err == nil {
		t.Error("no builds accepted")
	}
}
