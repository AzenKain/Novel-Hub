package worddoc

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
)

// Open auto-detects and parses any Word-supported document format
// (.docx, .docm, .dotx, .dotm, Flat OPC XML, WordML 2003, .doc, .rtf, .odt, .ott, .fodt).
func Open(filePath string) (*Document, error) {
	data, err := readFileBounded(filePath, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("open word document %s: %w", filePath, err)
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filePath)), ".")
	return ParseBytes(data, ext)
}

// ParseBytes auto-detects and parses raw bytes of any supported Word document format.
func ParseBytes(data []byte, formatHint string) (*Document, error) {
	return ParseBytesWithPassword(data, formatHint, "")
}

// ParseBytesWithPassword parses raw bytes of any supported Word document format,
// using password when decrypting password-protected binary MS-DOC files.
func ParseBytesWithPassword(data []byte, formatHint string, password string) (*Document, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("document size %d exceeds maximum (%d bytes)", len(data), MaxFileBytes)
	}
	if len(data) < 4 {
		return nil, fmt.Errorf("document too small (%d bytes)", len(data))
	}

	// 1. Magic-byte detection (reliable even when extension/hint is missing or wrong).
	// OLE2 Compound File: D0 CF 11 E0 A1 B1 1A E1
	if len(data) >= 8 && bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		streams, err := readOLEStreams(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return ParseDOCStreamsWithPassword(streams, password)
	}

	noBOM := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(noBOM)
	// RTF: {\rtf
	if bytes.HasPrefix(trimmed, []byte(`{\rtf`)) {
		return ParseRTFBytes(data)
	}

	// ZIP-based OOXML (.docx/.docm/.dotx) or OpenDocument (.odt/.ott)
	if data[0] == 'P' && data[1] == 'K' {
		zr, err := openZipReaderBounded(data)
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			name := strings.ToLower(cleanZipMemberPath(f.Name))
			if strings.HasPrefix(name, "word/") {
				return parseOOXMLPackage(newZipDocxPackage(zr), FormatDOCX)
			}
			if name == "content.xml" || name == "styles.xml" {
				return parseODTZipPackage(newZipDocxPackage(zr))
			}
		}
	}

	// XML-based formats (Flat OPC, WordML 2003, Flat ODT)
	if bytes.HasPrefix(trimmed, []byte("<")) {
		head := string(trimmed[:minInt(len(trimmed), 2048)])
		if strings.Contains(head, "urn:oasis:names:tc:opendocument") || strings.Contains(head, "office:document") {
			return ParseODTBytes(noBOM)
		}
		if strings.Contains(head, "xmlPackage") || strings.Contains(head, "wordDocument") {
			return ParseDOCXBytes(noBOM)
		}
	}

	// Extension hint fallback.
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(formatHint), ".")) {
	case "docx", "docm", "dotx", "dotm":
		return ParseDOCXBytes(data)
	case "odt", "ott", "fodt":
		return ParseODTBytes(data)
	case "rtf":
		return ParseRTFBytes(data)
	case "doc":
		streams, err := readOLEStreams(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return ParseDOCStreamsWithPassword(streams, password)
	}

	return nil, fmt.Errorf("unrecognized Word document format (hint=%q)", formatHint)
}
