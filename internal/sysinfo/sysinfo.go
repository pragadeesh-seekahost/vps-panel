// Package sysinfo reads basic host facts from /proc and /etc. Detailed,
// historical metrics arrive with the Phase 2 collector.
package sysinfo

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Info struct {
	Hostname      string     `json:"hostname"`
	OS            string     `json:"os"`
	Kernel        string     `json:"kernel"`
	Arch          string     `json:"arch"`
	UptimeSeconds float64    `json:"uptime_seconds"`
	CPUs          int        `json:"cpus"`
	Load          [3]float64 `json:"load"`
	MemTotalBytes uint64     `json:"mem_total_bytes"`
	MemAvailBytes uint64     `json:"mem_available_bytes"`
	DiskTotal     uint64     `json:"disk_total_bytes"` // root filesystem
	DiskFree      uint64     `json:"disk_free_bytes"`  // available to unprivileged users
}

// Read gathers Info. root is "/" in production and a fixture dir in tests.
func Read(root string) (Info, error) {
	info := Info{Arch: runtime.GOARCH, CPUs: runtime.NumCPU()}
	var err error
	if info.Hostname, err = readTrim(root, "proc/sys/kernel/hostname"); err != nil {
		return info, err
	}
	if info.Kernel, err = readTrim(root, "proc/sys/kernel/osrelease"); err != nil {
		return info, err
	}
	if info.OS, err = prettyName(root); err != nil {
		return info, err
	}
	if info.UptimeSeconds, err = uptime(root); err != nil {
		return info, err
	}
	if info.Load, err = loadavg(root); err != nil {
		return info, err
	}
	if info.MemTotalBytes, info.MemAvailBytes, err = meminfo(root); err != nil {
		return info, err
	}
	info.DiskTotal, info.DiskFree, err = diskUsage(root)
	return info, err
}

func readTrim(root, rel string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, rel))
	return strings.TrimSpace(string(b)), err
}

func prettyName(root string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, "etc/os-release"))
	if err != nil {
		return "", err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"'`), nil
		}
	}
	return "Linux", nil
}

func uptime(root string) (float64, error) {
	s, err := readTrim(root, "proc/uptime")
	if err != nil {
		return 0, err
	}
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, fmt.Errorf("proc/uptime: empty")
	}
	return strconv.ParseFloat(f[0], 64)
}

func loadavg(root string) ([3]float64, error) {
	var l [3]float64
	s, err := readTrim(root, "proc/loadavg")
	if err != nil {
		return l, err
	}
	f := strings.Fields(s)
	if len(f) < 3 {
		return l, fmt.Errorf("proc/loadavg: malformed %q", s)
	}
	for i := range l {
		if l[i], err = strconv.ParseFloat(f[i], 64); err != nil {
			return l, err
		}
	}
	return l, nil
}

func meminfo(root string) (total, avail uint64, err error) {
	b, err := os.ReadFile(filepath.Join(root, "proc/meminfo"))
	if err != nil {
		return 0, 0, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		kb, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total = kb * 1024
		case "MemAvailable:":
			avail = kb * 1024
		}
	}
	if total == 0 {
		return 0, 0, fmt.Errorf("proc/meminfo: MemTotal missing")
	}
	return total, avail, nil
}
