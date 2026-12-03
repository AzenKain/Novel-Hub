//go:build linux

package sysmem

import (
	"math"
	"os"
	"path"
	"syscall"
)

// TotalMemoryBytes returns host RAM bounded by any active cgroup v1/v2 memory limit.
func TotalMemoryBytes() int64 {
	var total int64
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		total = parseMeminfoTotalBytes(data)
	}
	if total <= 0 {
		total = sysinfoMemoryBytes()
	}

	if cgLimit := cgroupMemoryLimit(); cgLimit > 0 && (total <= 0 || cgLimit < total) {
		return cgLimit
	}
	return total
}

func sysinfoMemoryBytes() int64 {
	var info syscall.Sysinfo_t
	if err := syscall.Sysinfo(&info); err != nil || info.Totalram == 0 || info.Unit <= 0 {
		return 0
	}
	ram := uint64(info.Totalram)
	unit := uint64(info.Unit)
	if ram > uint64(math.MaxInt64)/unit {
		return math.MaxInt64
	}
	return int64(ram * unit)
}

func cgroupMemoryLimit() int64 {
	var v2Path, v1MemPath string
	if cgData, err := os.ReadFile("/proc/self/cgroup"); err == nil {
		v2Path, v1MemPath = parseCgroupPaths(cgData)
	}

	var best int64
	updateBest := func(limit int64) {
		if limit > 0 && (best == 0 || limit < best) {
			best = limit
		}
	}

	// Walk cgroup v2 hierarchy from the process leaf up to /sys/fs/cgroup.
	for _, dir := range cgroupAncestorDirs("/sys/fs/cgroup", v2Path) {
		if data, err := os.ReadFile(path.Join(dir, "memory.max")); err == nil {
			updateBest(parseCgroupLimitBytes(data))
		}
	}

	// Walk cgroup v1 memory hierarchy (supports legacy, hybrid, and host-namespace mounts).
	for _, dir := range cgroupAncestorDirs("/sys/fs/cgroup/memory", v1MemPath) {
		if data, err := os.ReadFile(path.Join(dir, "memory.limit_in_bytes")); err == nil {
			updateBest(parseCgroupLimitBytes(data))
		}
	}

	return best
}
