package sysmem

import (
	"math"
	"path"
	"strconv"
	"strings"
)

const unlimitedCgroupThreshold int64 = 1 << 60

// parseMeminfoTotalBytes extracts MemTotal in bytes from /proc/meminfo contents.
func parseMeminfoTotalBytes(data []byte) int64 {
	s := string(data)
	for len(s) > 0 {
		line, rest, _ := strings.Cut(s, "\n")
		s = rest
		key, afterKey, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "MemTotal" {
			continue
		}
		fields := strings.Fields(afterKey)
		if len(fields) == 0 {
			return 0
		}
		kib, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || kib <= 0 {
			return 0
		}
		if kib > math.MaxInt64/1024 {
			return math.MaxInt64
		}
		return kib * 1024
	}
	return 0
}

// parseCgroupPaths parses /proc/self/cgroup to locate the process's cgroup v2 and v1 memory paths.
func parseCgroupPaths(data []byte) (v2Path string, v1MemPath string) {
	s := string(data)
	for len(s) > 0 {
		line, rest, _ := strings.Cut(s, "\n")
		s = rest
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		id, controllers, cgPath := parts[0], parts[1], parts[2]
		if id == "0" && controllers == "" {
			v2Path = cgPath
			continue
		}
		for ctrl := range strings.SplitSeq(controllers, ",") {
			if ctrl == "memory" {
				v1MemPath = cgPath
				break
			}
		}
	}
	return v2Path, v1MemPath
}

// cgroupAncestorDirs returns candidate directories from the leaf cgroup path up to mountRoot.
func cgroupAncestorDirs(mountRoot, relPath string) []string {
	mountRoot = path.Clean(mountRoot)
	relPath = strings.TrimSpace(relPath)
	if relPath == "" || relPath == "/" || strings.Contains(relPath, "..") {
		return []string{mountRoot}
	}
	cleanRel := strings.TrimPrefix(path.Clean("/"+relPath), "/")
	if cleanRel == "" || cleanRel == "." {
		return []string{mountRoot}
	}

	var dirs []string
	cur := cleanRel
	for cur != "" && cur != "." {
		dirs = append(dirs, path.Join(mountRoot, cur))
		parent := path.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	dirs = append(dirs, mountRoot)
	return dirs
}

// parseCgroupLimitBytes parses a cgroup memory limit file, returning 0 if unlimited or invalid.
func parseCgroupLimitBytes(data []byte) int64 {
	str := strings.TrimSpace(string(data))
	if str == "" || str == "max" {
		return 0
	}
	limit, err := strconv.ParseInt(str, 10, 64)
	if err != nil || limit <= 0 || limit >= unlimitedCgroupThreshold {
		return 0
	}
	return limit
}
