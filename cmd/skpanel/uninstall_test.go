package main

import (
	"os"
	"slices"
	"testing"
)

// The uninstall removes every systemd unit the installer puts in place, and only those.
func TestUninstallRemovesEveryPanelUnit(t *testing.T) {
	entries, err := os.ReadDir("../../packaging/systemd")
	if err != nil {
		t.Fatal(err)
	}
	var shipped []string
	for _, e := range entries {
		shipped = append(shipped, e.Name())
	}
	if !slices.Equal(slices.Sorted(slices.Values(shipped)), slices.Sorted(slices.Values(installedUnits))) {
		t.Fatalf("units shipped %v, removed by uninstall %v", shipped, installedUnits)
	}
}
