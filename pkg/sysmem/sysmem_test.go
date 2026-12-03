package sysmem

import (
	"reflect"
	"testing"
)

func TestParseMeminfoTotalBytes(t *testing.T) {
	sample := []byte("MemTotal:       16384000 kB\nMemFree:         123456 kB\n")
	want := int64(16384000) * 1024
	if got := parseMeminfoTotalBytes(sample); got != want {
		t.Fatalf("parseMeminfoTotalBytes() = %d, want %d", got, want)
	}
	if got := parseMeminfoTotalBytes([]byte("MemFree: 100 kB\n")); got != 0 {
		t.Fatalf("expected 0 when MemTotal missing, got %d", got)
	}
}

func TestParseCgroupPaths(t *testing.T) {
	hybrid := []byte("12:pids:/kubepods/burstable/pod123\n8:memory:/kubepods/burstable/pod123/cid\n0::/system.slice/novelhub.service\n")
	v2, v1 := parseCgroupPaths(hybrid)
	if v2 != "/system.slice/novelhub.service" {
		t.Fatalf("v2Path = %q, want /system.slice/novelhub.service", v2)
	}
	if v1 != "/kubepods/burstable/pod123/cid" {
		t.Fatalf("v1MemPath = %q, want /kubepods/burstable/pod123/cid", v1)
	}

	unified := []byte("0::/\n")
	v2, v1 = parseCgroupPaths(unified)
	if v2 != "/" || v1 != "" {
		t.Fatalf("unified = (%q, %q), want (\"/\", \"\")", v2, v1)
	}
}

func TestCgroupAncestorDirs(t *testing.T) {
	got := cgroupAncestorDirs("/sys/fs/cgroup", "/system.slice/novelhub.service")
	want := []string{
		"/sys/fs/cgroup/system.slice/novelhub.service",
		"/sys/fs/cgroup/system.slice",
		"/sys/fs/cgroup",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cgroupAncestorDirs() = %v, want %v", got, want)
	}

	if gotRoot := cgroupAncestorDirs("/sys/fs/cgroup", "/"); !reflect.DeepEqual(gotRoot, []string{"/sys/fs/cgroup"}) {
		t.Fatalf("root dirs = %v", gotRoot)
	}
	if gotEscape := cgroupAncestorDirs("/sys/fs/cgroup", "/../../etc"); !reflect.DeepEqual(gotEscape, []string{"/sys/fs/cgroup"}) {
		t.Fatalf("traversal dirs = %v", gotEscape)
	}
}

func TestParseCgroupLimitBytes(t *testing.T) {
	if got := parseCgroupLimitBytes([]byte("max\n")); got != 0 {
		t.Fatalf("max should return 0, got %d", got)
	}
	if got := parseCgroupLimitBytes([]byte("9223372036854771712\n")); got != 0 {
		t.Fatalf("unlimited v1 sentinel should return 0, got %d", got)
	}
	if got := parseCgroupLimitBytes([]byte("536870912\n")); got != 536870912 {
		t.Fatalf("512MiB limit = %d", got)
	}
}
