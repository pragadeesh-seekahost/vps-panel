//go:build !linux

package sysinfo

func diskUsage(string) (uint64, uint64, error) { return 0, 0, nil }
