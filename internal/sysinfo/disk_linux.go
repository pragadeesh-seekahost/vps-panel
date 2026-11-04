//go:build linux

package sysinfo

import "golang.org/x/sys/unix"

// diskUsage reports the size and free space of the filesystem holding root.
func diskUsage(root string) (total, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(root, &st); err != nil {
		return 0, 0, err
	}
	bs := uint64(st.Bsize)
	return st.Blocks * bs, st.Bavail * bs, nil
}
