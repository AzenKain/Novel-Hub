//go:build darwin

package sysmem

import (
	"math"

	"golang.org/x/sys/unix"
)

// TotalMemoryBytes returns total physical RAM in bytes on macOS via hw.memsize.
func TotalMemoryBytes() int64 {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil || total == 0 {
		return 0
	}
	if total > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(total)
}
