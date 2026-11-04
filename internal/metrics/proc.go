// Package metrics collects host metrics from /proc every 10 seconds, keeps
// a downsampled history in metrics.db and streams live samples to the UI.
package metrics

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// cpuTimes are cumulative jiffies from the aggregate "cpu" line of /proc/stat.
type cpuTimes struct {
	user, nice, system, idle, iowait, irq, softirq, steal uint64
}

func (c cpuTimes) total() uint64 {
	return c.user + c.nice + c.system + c.idle + c.iowait + c.irq + c.softirq + c.steal
}

func readCPU(root string) (cpuTimes, error) {
	f, err := os.Open(filepath.Join(root, "proc/stat"))
	if err != nil {
		return cpuTimes{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 9 || fields[0] != "cpu" {
			continue
		}
		var v [8]uint64
		for i := range v {
			v[i], _ = strconv.ParseUint(fields[i+1], 10, 64)
		}
		return cpuTimes{v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]}, nil
	}
	return cpuTimes{}, fmt.Errorf("proc/stat: no cpu line")
}

type memInfo struct {
	total, available, swapTotal, swapFree uint64 // bytes
}

func readMem(root string) (memInfo, error) {
	b, err := os.ReadFile(filepath.Join(root, "proc/meminfo"))
	if err != nil {
		return memInfo{}, err
	}
	var m memInfo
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
			m.total = kb * 1024
		case "MemAvailable:":
			m.available = kb * 1024
		case "SwapTotal:":
			m.swapTotal = kb * 1024
		case "SwapFree:":
			m.swapFree = kb * 1024
		}
	}
	if m.total == 0 {
		return m, fmt.Errorf("proc/meminfo: no MemTotal")
	}
	return m, nil
}

func readLoad(root string) ([3]float64, error) {
	var l [3]float64
	b, err := os.ReadFile(filepath.Join(root, "proc/loadavg"))
	if err != nil {
		return l, err
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return l, fmt.Errorf("proc/loadavg: malformed")
	}
	for i := range l {
		l[i], _ = strconv.ParseFloat(f[i], 64)
	}
	return l, nil
}

// Virtual interfaces whose traffic is already counted on a real one.
var virtualIface = regexp.MustCompile(`^(lo|veth.*|docker.*|br-.*|virbr.*|ifb.*|tun.*|tap.*|wg.*)$`)

// readNet sums received and transmitted bytes over physical interfaces.
func readNet(root string) (rx, tx uint64, err error) {
	b, err := os.ReadFile(filepath.Join(root, "proc/net/dev"))
	if err != nil {
		return 0, 0, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if virtualIface.MatchString(name) {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(f[0], 10, 64)
		t, _ := strconv.ParseUint(f[8], 10, 64)
		rx += r
		tx += t
	}
	return rx, tx, nil
}

// Whole disks only: partitions would double-count their parent.
var wholeDisk = regexp.MustCompile(`^(sd[a-z]+|vd[a-z]+|xvd[a-z]+|hd[a-z]+|nvme\d+n\d+|mmcblk\d+)$`)

// readDisk sums bytes read and written on physical disks.
func readDisk(root string) (read, written uint64, err error) {
	b, err := os.ReadFile(filepath.Join(root, "proc/diskstats"))
	if err != nil {
		return 0, 0, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || !wholeDisk.MatchString(f[2]) {
			continue
		}
		r, _ := strconv.ParseUint(f[5], 10, 64) // sectors read
		w, _ := strconv.ParseUint(f[9], 10, 64) // sectors written
		read += r * 512
		written += w * 512
	}
	return read, written, nil
}

var realFS = map[string]bool{"ext4": true, "ext3": true, "ext2": true, "xfs": true, "btrfs": true, "zfs": true, "f2fs": true, "jfs": true, "reiserfs": true}

// readMounts lists mount points of real filesystems, one per device.
func readMounts(root string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "proc/self/mounts"))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || !realFS[f[2]] || seen[f[0]] {
			continue
		}
		// /proc/mounts escapes spaces as \040.
		mp := strings.ReplaceAll(f[1], `\040`, " ")
		if strings.HasPrefix(mp, "/snap/") {
			continue
		}
		seen[f[0]] = true
		out = append(out, mp)
	}
	return out, nil
}

// countProcs counts running processes (numeric directories in /proc).
func countProcs(root string) int {
	entries, err := os.ReadDir(filepath.Join(root, "proc"))
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() && e.Name()[0] >= '0' && e.Name()[0] <= '9' {
			n++
		}
	}
	return n
}
