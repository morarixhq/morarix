//go:build !windows

// Package diskspace reports free disk space for `morarix doctor`, without
// pulling in an external dependency for something this small.
package diskspace

import "syscall"

// Free returns the number of free bytes available to the current user on
// the volume containing path.
func Free(path string) (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return uint64(stat.Bavail) * uint64(stat.Bsize), nil
}
