//go:build windows

package store

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// diskSpace reports free and total bytes of the volume holding path.
func diskSpace(path string) (free, total int64) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, 0
	}
	ptr, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return 0, 0
	}
	var freeToCaller, totalBytes, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeToCaller, &totalBytes, &totalFree); err != nil {
		return 0, 0
	}
	return int64(totalFree), int64(totalBytes)
}
