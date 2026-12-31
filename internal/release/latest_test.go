package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The download page's description names the stable release, its install command, and for each
// build a download the repository holds, with its SHA-256 and size. Beta releases leave it alone.
func TestPublishWritesDownloadDescription(t *testing.T) {
	repo, artifacts := publishWithInstaller(t)
	raw, err := os.ReadFile(filepath.Join(repo, LatestFile))
	if err != nil {
		t.Fatal(err)
	}
	var l Latest
	if err := json.Unmarshal(raw, &l); err != nil {
		t.Fatal(err)
	}
	if l.Version != "1.2.0" || l.ReleasedAt == "" || l.InstallCommand != "curl -fsSL "+testInstallURL+"/install.sh | sudo bash" {
		t.Fatalf("latest.json: %+v", l)
	}
	if len(l.Downloads) != len(artifacts) {
		t.Fatalf("downloads: %+v", l.Downloads)
	}
	for _, d := range l.Downloads {
		data, _ := os.ReadFile(artifacts[d.Arch])
		sum := sha256.Sum256(data)
		served, err := os.ReadFile(filepath.Join(repo, strings.TrimPrefix(d.URL, testInstallURL+"/")))
		if err != nil || string(served) != string(data) || d.SHA256 != hex.EncodeToString(sum[:]) || d.Size != len(data) {
			t.Errorf("%s download %+v does not match the build: %v", d.Arch, d, err)
		}
	}
}
