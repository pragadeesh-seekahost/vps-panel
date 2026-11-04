package metrics

import (
	"math"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Series names. Filesystem series carry the mount point after a colon,
// e.g. "fs.used_pct:/".
const (
	CPUUsed     = "cpu.used_pct"
	CPUIOWait   = "cpu.iowait_pct"
	CPUSteal    = "cpu.steal_pct"
	Load1       = "load.1"
	Load5       = "load.5"
	Load15      = "load.15"
	MemUsedPct  = "mem.used_pct"
	MemUsed     = "mem.used_bytes"
	MemTotal    = "mem.total_bytes"
	SwapUsedPct = "swap.used_pct"
	NetRx       = "net.rx_bps"
	NetTx       = "net.tx_bps"
	DiskRead    = "disk.read_bps"
	DiskWrite   = "disk.write_bps"
	Procs       = "procs.total"

	FSUsedPct   = "fs.used_pct"
	FSInodesPct = "fs.inodes_pct"
	FSUsed      = "fs.used_bytes"
	FSTotal     = "fs.total_bytes"
)

func FSSeries(name, mount string) string { return name + ":" + mount }

// Sample is one collection: series name -> value.
type Sample struct {
	Time   time.Time          `json:"time"`
	Values map[string]float64 `json:"values"`
}

// Collector turns cumulative /proc counters into rates between calls.
type Collector struct {
	root    string
	statfs  func(path string, st *unix.Statfs_t) error
	prev    time.Time
	prevCPU cpuTimes
	prevRx  uint64
	prevTx  uint64
	prevRd  uint64
	prevWr  uint64
	primed  bool
}

func NewCollector(root string) *Collector {
	return &Collector{root: root, statfs: unix.Statfs}
}

func pct(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return math.Round(part/whole*1000) / 10
}

// rate returns a per-second rate, treating counter resets as zero.
func rate(cur, prev uint64, secs float64) float64 {
	if cur < prev || secs <= 0 {
		return 0
	}
	return math.Round(float64(cur-prev) / secs)
}

// Collect reads every source. Rates (CPU, network, disk I/O) appear from
// the second call on, once there is a previous reading to compare with.
func (c *Collector) Collect(now time.Time) Sample {
	s := Sample{Time: now.UTC(), Values: map[string]float64{}}
	v := s.Values

	cpu, cpuErr := readCPU(c.root)
	rx, tx, netErr := readNet(c.root)
	rd, wr, diskErr := readDisk(c.root)
	secs := now.Sub(c.prev).Seconds()
	if c.primed {
		if cpuErr == nil {
			dt := float64(cpu.total() - c.prevCPU.total())
			if dt > 0 && cpu.total() >= c.prevCPU.total() {
				idle := float64((cpu.idle + cpu.iowait) - (c.prevCPU.idle + c.prevCPU.iowait))
				v[CPUUsed] = pct(dt-idle, dt)
				v[CPUIOWait] = pct(float64(cpu.iowait-c.prevCPU.iowait), dt)
				v[CPUSteal] = pct(float64(cpu.steal-c.prevCPU.steal), dt)
			}
		}
		if netErr == nil {
			v[NetRx] = rate(rx, c.prevRx, secs)
			v[NetTx] = rate(tx, c.prevTx, secs)
		}
		if diskErr == nil {
			v[DiskRead] = rate(rd, c.prevRd, secs)
			v[DiskWrite] = rate(wr, c.prevWr, secs)
		}
	}
	c.prev, c.prevCPU, c.prevRx, c.prevTx, c.prevRd, c.prevWr, c.primed = now, cpu, rx, tx, rd, wr, true

	if l, err := readLoad(c.root); err == nil {
		v[Load1], v[Load5], v[Load15] = l[0], l[1], l[2]
	}
	if m, err := readMem(c.root); err == nil {
		used := float64(m.total - m.available)
		v[MemUsed], v[MemTotal], v[MemUsedPct] = used, float64(m.total), pct(used, float64(m.total))
		v[SwapUsedPct] = pct(float64(m.swapTotal-m.swapFree), float64(m.swapTotal))
	}
	if mounts, err := readMounts(c.root); err == nil {
		for _, mp := range mounts {
			var st unix.Statfs_t
			if err := c.statfs(filepath.Join(c.root, mp), &st); err != nil {
				continue
			}
			bs := float64(st.Bsize)
			total := float64(st.Blocks) * bs
			// Used as df reports it: total minus what unprivileged users can use.
			used := total - float64(st.Bavail)*bs
			v[FSSeries(FSTotal, mp)] = total
			v[FSSeries(FSUsed, mp)] = used
			v[FSSeries(FSUsedPct, mp)] = pct(used, total)
			if st.Files > 0 {
				v[FSSeries(FSInodesPct, mp)] = pct(float64(st.Files-st.Ffree), float64(st.Files))
			}
		}
	}
	v[Procs] = float64(countProcs(c.root))
	return s
}
