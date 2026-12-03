//go:build !linux && !windows && !darwin

package sysmem

// TotalMemoryBytes returns 0 on platforms without native memory introspection.
func TotalMemoryBytes() int64 {
	return 0
}
