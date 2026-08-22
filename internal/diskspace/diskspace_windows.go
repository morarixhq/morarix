//go:build windows

// Package diskspace reports free disk space for `morarix doctor`, without
// pulling in an external dependency for something this small.
package diskspace

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// Free returns the number of free bytes available to the current user on
// the volume containing path.
func Free(path string) (uint64, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var freeBytes, totalBytes, totalFreeBytes uint64
	r, _, callErr := procGetDiskFreeEx.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeBytes)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if r == 0 {
		return 0, fmt.Errorf("GetDiskFreeSpaceExW: %w", callErr)
	}
	return freeBytes, nil
}
