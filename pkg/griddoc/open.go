package griddoc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var ole2Signature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// Open reads and auto-detects a spreadsheet file across XLSX/XLSM/XLTX/XLTM, XLSB, XLS/XLT,
// ODS/OTS/FODS, CSV/TSV/TAB, and SYLK (.slk/.sylk).
func Open(filePath string) (*Workbook, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("read spreadsheet %q: %w", filePath, err)
	}
	defer f.Close()

	if stat, serr := f.Stat(); serr == nil && stat.Size() > MaxTotalDecompressedBytes {
		return nil, fmt.Errorf("spreadsheet %q exceeds maximum file size (%d bytes)", filePath, MaxTotalDecompressedBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxTotalDecompressedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read spreadsheet %q: %w", filePath, err)
	}
	if len(data) > MaxTotalDecompressedBytes {
		return nil, fmt.Errorf("spreadsheet %q exceeds maximum file size (%d bytes)", filePath, MaxTotalDecompressedBytes)
	}
	return ParseBytes(data, filePath)
}

// ParseBytes detects the spreadsheet format via magic bytes + filename extension and parses it.
func ParseBytes(data []byte, filename string) (*Workbook, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty spreadsheet data")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))

	// 1. OLE2 CFB container -> BIFF8 XLS or encrypted package
	if len(data) >= 8 && bytes.Equal(data[:8], ole2Signature) {
		return parseXLSBytes(data)
	}

	// 2. ZIP container -> ODS/OTS vs XLSB vs XLSX/XLSM/XLTX/XLTM
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5 || data[2] == 7) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("open spreadsheet zip: %w", err)
		}
		idx, ierr := buildZipIndex(zr)
		if ierr != nil {
			return nil, ierr
		}
		if _, hasContent := idx.files["content.xml"]; hasContent {
			fmtName := ext
			if fmtName != "ots" {
				fmtName = "ods"
			}
			return parseODSZipIndex(idx, fmtName)
		}
		if _, hasWbBin := idx.files["xl/workbook.bin"]; hasWbBin {
			return parseXLSBZip(zr)
		}
		if _, hasWbXML := idx.files["xl/workbook.xml"]; hasWbXML {
			fmtName := ext
			switch fmtName {
			case "xlsx", "xlsm", "xltx", "xltm":
			default:
				fmtName = "xlsx"
			}
			return parseXLSXZip(zr, fmtName)
		}
		switch ext {
		case "ods", "ots":
			return parseODSZipIndex(idx, ext)
		case "xlsb":
			return parseXLSBZip(zr)
		default:
			return parseXLSXZip(zr, ext)
		}
	}

	// 3. Flat XML (.fods)
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<office:document")) {
		head := trimmed
		if len(head) > 2048 {
			head = head[:2048]
		}
		if bytes.Contains(head, []byte("office:document")) {
			if len(data) > MaxPartBytes {
				return nil, fmt.Errorf("flat ODS document exceeds maximum size (%d bytes)", MaxPartBytes)
			}
			return parseODSBytes(data, "fods")
		}
	}

	// 4. Explicit delimited text extensions BEFORE SYLK magic sniffing so `ID;Name;Age` CSVs are never misrouted!
	switch ext {
	case "tsv", "tab":
		return parseDelimitedBytes(data, filename, '\t')
	case "csv":
		return parseDelimitedBytes(data, filename, 0)
	case "slk", "sylk":
		return parseSYLKBytes(data, filename)
	}

	// 5. Sniff SYLK for extensionless/unknown text starting with `ID;P` (after optional UTF-8 BOM)
	noBOM := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if bytes.HasPrefix(noBOM, []byte("ID;P")) {
		return parseSYLKBytes(data, filename)
	}

	// 6. Reject obvious binary files for unknown extensions
	if hasBinaryBytes(data) {
		return nil, fmt.Errorf("unsupported binary spreadsheet format %q", filename)
	}
	return parseDelimitedBytes(data, filename, 0)
}

func hasBinaryBytes(data []byte) bool {
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	if len(head) >= 2 && ((head[0] == 0xFF && head[1] == 0xFE) || (head[0] == 0xFE && head[1] == 0xFF)) {
		return false
	}
	if len(head) >= 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF {
		return false
	}
	ctrl := 0
	for _, b := range head {
		if b == 0 {
			return true
		}
		if b < 0x09 || (b >= 0x0E && b < 0x20) || b == 0x7F {
			ctrl++
		}
	}
	return ctrl*20 > len(head)
}

// ReadAsset retrieves an embedded asset by normalized internal path from ZIP-based workbooks.
func ReadAsset(filePath, assetPath string) ([]byte, error) {
	norm := strings.TrimLeft(strings.ReplaceAll(filepath.ToSlash(filepath.Clean(assetPath)), "\\", "/"), "/")
	if norm == "" || norm == "." || strings.HasPrefix(norm, "..") {
		return nil, fmt.Errorf("invalid asset path %q", assetPath)
	}

	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open spreadsheet %q: %w", filePath, err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}

	zr, err := zip.NewReader(f, stat.Size())
	if err != nil {
		return nil, fmt.Errorf("open spreadsheet archive: %w", err)
	}
	idx, ierr := buildZipIndex(zr)
	if ierr != nil {
		return nil, ierr
	}
	data, err := readZipPart(idx, norm)
	if err == nil {
		return data, nil
	}
	if strings.EqualFold(filepath.Ext(filePath), ".zip") {
		for _, zf := range zr.File {
			switch strings.ToLower(filepath.Ext(zf.Name)) {
			case ".xlsx", ".xlsm", ".xltx", ".xltm", ".ods", ".ots", ".xlsb":
				rc, oerr := zf.Open()
				if oerr != nil {
					continue
				}
				entryData, rerr := io.ReadAll(io.LimitReader(rc, MaxTotalDecompressedBytes+1))
				rc.Close()
				if rerr != nil || int64(len(entryData)) > MaxTotalDecompressedBytes {
					continue
				}
				innerZR, zerr := zip.NewReader(bytes.NewReader(entryData), int64(len(entryData)))
				if zerr != nil {
					continue
				}
				innerIdx, iierr := buildZipIndex(innerZR)
				if iierr != nil {
					continue
				}
				if innerData, ierr := readZipPart(innerIdx, norm); ierr == nil {
					return innerData, nil
				}
			}
		}
	}
	return nil, err
}
