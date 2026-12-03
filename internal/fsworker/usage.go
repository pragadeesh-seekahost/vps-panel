package fsworker

import (
	"container/heap"
	"errors"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Usage measures the disk space under the root, as du does: blocks on
// disk, each hard-linked file once, no link followed. Every folder is
// opened from its parent's descriptor with O_NOFOLLOW, so a folder swapped
// for a link during the walk is not entered. It also finds the largest
// folders and files.

const (
	// MaxUsageEntries bounds the walk; past it the result is marked
	// truncated.
	MaxUsageEntries = 5_000_000
	usageMaxDepth   = 128
	usageDirDepth   = 6 // folders this deep are candidates for the largest
	usageTop        = 10
)

type usageWalk struct {
	res     agentproto.FSUsage
	entries int
	links   map[uint64]bool
	dirs    map[string]int64
	files   fileHeap
}

// Usage measures the root.
func (w *Worker) Usage() (Response, error) {
	fd, err := unix.Openat(w.root, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return Response{}, mapErr(err, "the top folder")
	}
	u := &usageWalk{links: map[uint64]bool{}, dirs: map[string]int64{}}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err == nil {
		u.res.Bytes += st.Blocks * 512
	}
	u.dir(fd, "", 0)
	u.res.Folders = pickFolders(u.dirs)
	slices.SortFunc(u.files, func(a, b agentproto.FSUsageItem) int { return cmpBytes(a, b) })
	u.res.Largest = append([]agentproto.FSUsageItem{}, u.files...)
	res := u.res
	return Response{OK: true, Usage: &res}, nil
}

func cmpBytes(a, b agentproto.FSUsageItem) int {
	switch {
	case a.Bytes > b.Bytes:
		return -1
	case a.Bytes < b.Bytes:
		return 1
	}
	return strings.Compare(a.Path, b.Path)
}

// dir adds up the folder open on fd (closed here), at rel, and returns its
// size.
func (u *usageWalk) dir(fd int, rel string, depth int) int64 {
	f := os.NewFile(uintptr(fd), rel)
	defer f.Close()
	var total int64
	for {
		names, err := f.Readdirnames(1024)
		for _, name := range names {
			if u.entries >= MaxUsageEntries {
				u.res.Truncated = true
				break
			}
			u.entries++
			total += u.entry(fd, rel, name, depth)
		}
		if err != nil || len(names) == 0 || u.res.Truncated {
			break
		}
	}
	if rel != "" && depth <= usageDirDepth {
		u.dirs[rel] = total
	}
	return total
}

func (u *usageWalk) entry(dirfd int, rel, name string, depth int) int64 {
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return 0
	}
	path := name
	if rel != "" {
		path = rel + "/" + name
	}
	size := st.Blocks * 512
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		u.res.Bytes += size
		if depth+1 > usageMaxDepth {
			u.res.Truncated = true
			return size
		}
		sub, err := unix.Openat(dirfd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) {
				u.res.Skipped++
			}
			return size
		}
		return size + u.dir(sub, path, depth+1)
	case unix.S_IFREG:
		if st.Nlink > 1 {
			if u.links[st.Ino] {
				return 0
			}
			u.links[st.Ino] = true
		}
		u.res.Files++
		u.res.Bytes += size
		u.files.offer(agentproto.FSUsageItem{Path: path, Bytes: size})
		return size
	default: // links and the rest take a block at most
		u.res.Bytes += size
		return size
	}
}

// pickFolders chooses the folders that explain the space best: the largest
// first, a folder replaced by its subfolder when that holds most of it.
func pickFolders(dirs map[string]int64) []agentproto.FSUsageItem {
	all := make([]agentproto.FSUsageItem, 0, len(dirs))
	for p, b := range dirs {
		if b > 0 {
			all = append(all, agentproto.FSUsageItem{Path: p, Bytes: b})
		}
	}
	slices.SortFunc(all, cmpBytes)
	var picked []agentproto.FSUsageItem
	for _, d := range all {
		// The deepest folder already picked that holds this one.
		at := -1
		for i, p := range picked {
			if strings.HasPrefix(d.Path, p.Path+"/") && (at < 0 || len(p.Path) > len(picked[at].Path)) {
				at = i
			}
		}
		switch {
		case at >= 0 && d.Bytes*10 >= picked[at].Bytes*8:
			picked[at] = d // it holds most of its parent: show it instead
		case len(picked) < usageTop:
			picked = append(picked, d)
		}
	}
	slices.SortFunc(picked, cmpBytes)
	if picked == nil {
		picked = []agentproto.FSUsageItem{}
	}
	return picked
}

// fileHeap keeps the largest files (smallest on top).
type fileHeap []agentproto.FSUsageItem

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return h[i].Bytes < h[j].Bytes }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x any)        { *h = append(*h, x.(agentproto.FSUsageItem)) }
func (h *fileHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

func (h *fileHeap) offer(it agentproto.FSUsageItem) {
	if it.Bytes <= 0 {
		return
	}
	if h.Len() < usageTop {
		heap.Push(h, it)
		return
	}
	if (*h)[0].Bytes < it.Bytes {
		(*h)[0] = it
		heap.Fix(h, 0)
	}
}
