package deckdoc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func readFileBounded(filePath string, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = MaxFileBytes
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("file size %d exceeds maximum allowed (%d bytes)", info.Size(), limit)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file size exceeds maximum allowed (%d bytes)", limit)
	}
	return data, nil
}

func openZipReaderBounded(data []byte) (*zip.Reader, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("zip size %d exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(zr.File) > MaxZipEntries {
		return nil, fmt.Errorf("zip entry count %d exceeds maximum (%d)", len(zr.File), MaxZipEntries)
	}
	var totalDeclared uint64
	for _, f := range zr.File {
		if f.UncompressedSize64 > uint64(MaxZipTotalBytes) {
			return nil, fmt.Errorf("zip entry %q exceeds total budget", f.Name)
		}
		totalDeclared += f.UncompressedSize64
		if totalDeclared > uint64(MaxZipTotalBytes) {
			return nil, fmt.Errorf("zip cumulative uncompressed size exceeds maximum (%d)", MaxZipTotalBytes)
		}
	}
	return zr, nil
}

// Open reads and auto-detects a presentation file (.pptx, .pptm, .potx, .potm, .ppsx, .ppsm, .ppt, .pot, .pps, .odp, .otp, .fodp).
func Open(filePath string) (*Deck, error) {
	return openWithOpts(filePath, false)
}

// OpenForRender reads a presentation optimized for slide rendering DTO generation (skips eager binary media asset decompression).
func OpenForRender(filePath string) (*Deck, error) {
	return openWithOpts(filePath, true)
}

func openWithOpts(filePath string, skipAssets bool) (*Deck, error) {
	data, err := readFileBounded(filePath, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("read presentation %q: %w", filePath, err)
	}
	return parseBytesWithOpts(data, filePath, skipAssets)
}

// ParseBytes detects format by magic signature (falling back to filename extension) and parses the deck.
func ParseBytes(data []byte, filename string) (*Deck, error) {
	return parseBytesWithOpts(data, filename, false)
}

// ParseBytesForRender parses presentation bytes optimized for slide rendering DTO generation without eager binary media asset extraction.
func ParseBytesForRender(data []byte, filename string) (*Deck, error) {
	return parseBytesWithOpts(data, filename, true)
}

func parseBytesWithOpts(data []byte, filename string, skipAssets bool) (*Deck, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty presentation data")
	}
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("presentation size %d exceeds maximum (%d)", len(data), MaxFileBytes)
	}

	// OLE2 magic -> check MS-PPT binary vs encrypted OOXML package
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		if streams, err := readPPTStreams(data); err == nil {
			if _, hasEnc := streams["EncryptedPackage"]; hasEnc {
				return nil, fmt.Errorf("presentation is encrypted (EncryptedPackage)")
			}
		}
		return ParsePPTBytes(data)
	}

	// ZIP magic -> inspect container entries for PPTX vs ODP
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5) {
		zr, err := openZipReaderBounded(data)
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			low := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
			if low == "ppt/presentation.xml" {
				return parsePPTXZipWithOpts(zr, skipAssets)
			}
			if low == "content.xml" {
				return parseODPZipWithOpts(zr, skipAssets)
			}
		}
		// Fallback: inspect mimetype content or default by extension
		ext := strings.ToLower(filepath.Ext(filename))
		switch ext {
		case ".odp", ".otp":
			return parseODPZipWithOpts(zr, skipAssets)
		default:
			return parsePPTXZipWithOpts(zr, skipAssets)
		}
	}

	// Flat XML (.fodp)
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<office:document")) {
		if bytes.Contains(trimmed[:minInt(len(trimmed), 2048)], []byte("office:document")) {
			return ParseODPBytes(data)
		}
	}

	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".pptx", ".pptm", ".potx", ".potm", ".ppsx", ".ppsm":
		if skipAssets {
			return ParsePPTXBytesForRender(data)
		}
		return ParsePPTXBytes(data)
	case ".ppt", ".pot", ".pps":
		return ParsePPTBytes(data)
	case ".odp", ".otp", ".fodp":
		return ParseODPBytes(data)
	default:
		return nil, fmt.Errorf("unrecognized presentation format for %q", filename)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ReadAsset extracts a single embedded media asset by normalized internal path without full slide parsing where possible.
func ReadAsset(filePath, assetPath string) ([]byte, error) {
	norm := strings.TrimLeft(strings.ReplaceAll(filepath.ToSlash(filepath.Clean(assetPath)), "\\", "/"), "/")
	if norm == "" || norm == "." || strings.HasPrefix(norm, "..") {
		return nil, fmt.Errorf("invalid asset path %q", assetPath)
	}

	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open presentation %q: %w", filePath, err)
	}
	var hdr [8]byte
	n, _ := f.Read(hdr[:])
	_ = f.Close()

	// Fast-path 1: ZIP container (.pptx/.pptm/.potx/.potm/.ppsx/.ppsm/.odp/.otp)
	if n >= 4 && hdr[0] == 'P' && hdr[1] == 'K' && (hdr[2] == 3 || hdr[2] == 5) {
		zr, zerr := zip.OpenReader(filePath)
		if zerr == nil {
			defer zr.Close()
			if len(zr.File) > MaxZipEntries {
				return nil, fmt.Errorf("zip entry count %d exceeds maximum (%d)", len(zr.File), MaxZipEntries)
			}
			files := readZipFileMap(&zr.Reader)
			if data, ok := readZipEntry(files, norm); ok {
				return data, nil
			}
			return nil, fmt.Errorf("asset %q not found", assetPath)
		}
	}

	// Fast-path 2: OLE2 MS-PPT binary (.ppt/.pot/.pps) — read only Pictures / BStore BLIPs without parsing slides
	if n >= 8 && bytes.Equal(hdr[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		raw, rerr := readFileBounded(filePath, MaxFileBytes)
		if rerr != nil {
			return nil, rerr
		}
		streams, serr := readPPTStreams(raw)
		if serr == nil {
			if _, enc := streams["EncryptedPackage"]; enc {
				return nil, fmt.Errorf("presentation is encrypted (EncryptedPackage)")
			}
			var docPayload []byte
			if ppDoc := streams["PowerPoint Document"]; len(ppDoc) >= 8 {
				iterPPTRecords(ppDoc, func(h pptRecHeader) bool {
					if h.recType == pptRecDocumentContainer {
						docPayload = h.payload
						return false
					}
					return true
				})
			}
			assets := extractPPTStreamAssets(docPayload, streams["Pictures"])
			for _, a := range assets {
				if strings.EqualFold(a.Path, norm) && len(a.Data) > 0 {
					return a.Data, nil
				}
			}
		}
	}

	// Fallback (.fodp inline binary-data or unknown extension)
	deck, oerr := Open(filePath)
	if oerr != nil {
		return nil, oerr
	}
	if asset, ok := deck.FindAsset(norm); ok {
		return asset.Data, nil
	}
	return nil, fmt.Errorf("asset %q not found", assetPath)
}
