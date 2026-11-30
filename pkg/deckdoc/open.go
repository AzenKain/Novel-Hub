package deckdoc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Open reads and auto-detects a presentation file (.pptx, .pptm, .potx, .potm, .ppsx, .ppsm, .ppt, .pot, .pps, .odp, .otp, .fodp).
func Open(filePath string) (*Deck, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read presentation %q: %w", filePath, err)
	}
	return ParseBytes(data, filePath)
}

// ParseBytes detects format by magic signature (falling back to filename extension) and parses the deck.
func ParseBytes(data []byte, filename string) (*Deck, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty presentation data")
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
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err == nil {
			for _, f := range zr.File {
				low := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
				if low == "ppt/presentation.xml" {
					return parsePPTXZip(zr)
				}
				if low == "content.xml" || low == "mimetype" {
					if low == "content.xml" {
						return ParseODPBytes(data)
					}
				}
			}
			// Fallback: inspect mimetype content or default by extension
			ext := strings.ToLower(filepath.Ext(filename))
			switch ext {
			case ".odp", ".otp":
				return ParseODPBytes(data)
			default:
				return ParsePPTXBytes(data)
			}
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
			files := readZipFileMap(&zr.Reader)
			if data, ok := readZipEntry(files, norm); ok {
				return data, nil
			}
			return nil, fmt.Errorf("asset %q not found", assetPath)
		}
	}

	// Fast-path 2: OLE2 MS-PPT binary (.ppt/.pot/.pps) — read only Pictures / BStore BLIPs without parsing slides
	if n >= 8 && bytes.Equal(hdr[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		raw, rerr := os.ReadFile(filePath)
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
