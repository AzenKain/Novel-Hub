//go:build !linux && !windows
// +build !linux,!windows

package cache

func systemMemoryBytes() int64 {
	return 0
}
