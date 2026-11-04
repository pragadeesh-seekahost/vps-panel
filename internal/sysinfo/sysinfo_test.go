package sysinfo

import "testing"

func TestRead(t *testing.T) {
	info, err := Read("testdata/root")
	if err != nil {
		t.Fatal(err)
	}
	if info.Hostname != "vps-1234" || info.OS != "Ubuntu 24.04.1 LTS" || info.Kernel != "6.8.0-45-generic" {
		t.Fatalf("identity fields: %+v", info)
	}
	if info.UptimeSeconds != 93784.52 || info.Load != [3]float64{0.42, 0.35, 0.30} {
		t.Fatalf("uptime/load: %+v", info)
	}
	if info.MemTotalBytes != 4015112*1024 || info.MemAvailBytes != 2801234*1024 || info.DiskTotal == 0 {
		t.Fatalf("memory: %+v", info)
	}
}
