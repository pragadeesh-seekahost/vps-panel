package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// On a full disk, systemd may not be able to build the panel's sandbox (Ubuntu 22.04's systemd needs
// room for its private /tmp), so the reserve is released before that, outside the sandbox ("+").
// Its failure never keeps the panel from starting ("-"): install.sh does not keep each release's
// unit files, so a release rolled back to runs under this unit without the command.
func TestPanelUnitMakesRoomBeforeItsSandbox(t *testing.T) {
	unit, err := os.ReadFile("../../packaging/systemd/skpanel.service")
	if err != nil {
		t.Fatal(err)
	}
	pre := strings.Index(string(unit), "\nExecStartPre=-+/opt/skpanel/current/skpanel db make-room --config /etc/skpanel/config.toml\n")
	start := strings.Index(string(unit), "\nExecStart=")
	if pre < 0 || pre > start {
		t.Fatalf("skpanel.service does not release the reserve, as root, before the panel starts and without depending on it:\n%s", unit)
	}
}

func TestDBMakeRoomUsesTheConfiguredDataDir(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("data_dir = \""+dir+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if made, err := store.KeepReserve(dir); err != nil || !made {
		t.Fatalf("made %v, %v", made, err)
	}
	// This disk has room, so the reserve stays.
	if err := runDB([]string{"make-room", "--config", cfg}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "reserve")); err != nil {
		t.Fatal(err)
	}
	if err := runDB([]string{"make-room", "--config", filepath.Join(dir, "bad.toml"), "extra"}); err == nil {
		t.Fatal("extra arguments accepted")
	}
}
