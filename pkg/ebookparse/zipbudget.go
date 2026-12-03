package ebookparse

import (
	"archive/zip"
	"fmt"
	"path"
	"strings"

	"novelhub/pkg/constants"
)

// ValidateZIPBudget rejects ZIP archives that exceed configured entry count or total uncompressed byte limits.
func ValidateZIPBudget(files []*zip.File) error {
	if len(files) > constants.MaxArchiveEntries {
		return fmt.Errorf("archive entry count %d exceeds limit %d", len(files), constants.MaxArchiveEntries)
	}
	var total uint64
	for _, f := range files {
		if f.UncompressedSize64 > uint64(constants.MaxArchiveUncompressedBytes) {
			return fmt.Errorf("archive entry %q size %d exceeds limit %d", f.Name, f.UncompressedSize64, constants.MaxArchiveUncompressedBytes)
		}
		if total > uint64(constants.MaxArchiveUncompressedBytes)-f.UncompressedSize64 {
			return fmt.Errorf("archive total uncompressed size exceeds limit %d", constants.MaxArchiveUncompressedBytes)
		}
		total += f.UncompressedSize64
	}
	return nil
}

// ReadZIPFileLimit reads a single ZIP entry bounded by maxBytes (defaulting to MaxArchiveAssetSize if <= 0).
func ReadZIPFileLimit(f *zip.File, maxBytes int64) ([]byte, error) {
	if f == nil {
		return nil, fmt.Errorf("nil zip file entry")
	}
	if maxBytes <= 0 {
		maxBytes = constants.MaxArchiveAssetSize
	}
	if f.UncompressedSize64 > uint64(maxBytes) {
		return nil, fmt.Errorf("archive entry %q exceeds size limit (%d bytes)", f.Name, maxBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return ReadAllLimit(rc, maxBytes)
}

// NormalizeArchiveEntryPath normalizes archive member paths to forward slashes,
// rejecting absolute traversal attempts ("..").
func NormalizeArchiveEntryPath(raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", false
	}
	if isCleanArchivePath(p) {
		return p, true
	}
	p = strings.ReplaceAll(p, "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = strings.TrimLeft(p, "/")
	cleaned := strings.TrimPrefix(path.Clean("/"+p), "/")
	if cleaned == "" || cleaned == "." {
		return "", false
	}
	// Detect explicit parent traversal in original normalized segments without slice alloc.
	for start := 0; start <= len(p); {
		rel := strings.IndexByte(p[start:], '/')
		var seg string
		if rel < 0 {
			seg = p[start:]
			if seg == ".." {
				return "", false
			}
			break
		}
		seg = p[start : start+rel]
		if seg == ".." {
			return "", false
		}
		start += rel + 1
	}
	return cleaned, true
}

func isCleanArchivePath(p string) bool {
	if p[0] == '/' || p[len(p)-1] == '/' {
		return false
	}
	segStart := 0
	for i := 0; i <= len(p); i++ {
		if i < len(p) && p[i] == '\\' {
			return false
		}
		if i == len(p) || p[i] == '/' {
			seg := p[segStart:i]
			if seg == "" || seg == "." || seg == ".." {
				return false
			}
			segStart = i + 1
		}
	}
	return true
}
