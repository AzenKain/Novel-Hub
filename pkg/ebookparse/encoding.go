package ebookparse

import (
	"bytes"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// DecodeText converts raw text bytes into valid UTF-8 using BOM inspection,
// an optional declared charset name (e.g. "windows-1252", "cp1251", "1252"),
// or UTF-16 / Windows-1252 heuristics when bytes are not valid UTF-8.
func DecodeText(data []byte, declaredCharset string) string {
	if len(data) == 0 {
		return ""
	}

	// Strip UTF-8 BOM immediately when present.
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return strings.ToValidUTF8(string(data[3:]), "")
	}

	// Detect UTF-16 BOM.
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) {
		if s, err := decodeWithEncoding(data, unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)); err == nil {
			return s
		}
	}
	if bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		if s, err := decodeWithEncoding(data, unicode.UTF16(unicode.BigEndian, unicode.UseBOM)); err == nil {
			return s
		}
	}

	if enc := resolveEncoding(declaredCharset); enc != nil {
		if declaredCharsetNormalized(declaredCharset) == "utf-8" && utf8.Valid(data) {
			return string(data)
		}
		if s, err := decodeWithEncoding(data, enc); err == nil {
			return s
		}
	}

	if utf8.Valid(data) {
		return string(data)
	}

	// Heuristic for BOM-less UTF-16LE / UTF-16BE ASCII/Latin text.
	if guessUTF16 := detectBOMlessUTF16(data); guessUTF16 != nil {
		if s, err := decodeWithEncoding(data, guessUTF16); err == nil {
			return s
		}
	}

	// Fallback to Windows-1252 so western European/smart punctuation bytes
	// decode cleanly instead of vanishing in strings.ToValidUTF8.
	if s, err := decodeWithEncoding(data, charmap.Windows1252); err == nil {
		return s
	}
	return strings.ToValidUTF8(string(data), "")
}

// XMLCharsetReader implements encoding/xml.Decoder.CharsetReader so non-UTF-8
// XML documents (e.g. FB2 in windows-1251, iso-8859-1, koi8-r) parse cleanly.
func XMLCharsetReader(charset string, input io.Reader) (io.Reader, error) {
	enc := resolveEncoding(charset)
	if enc == nil {
		return input, nil
	}
	return transform.NewReader(input, enc.NewDecoder()), nil
}

func decodeWithEncoding(data []byte, enc encoding.Encoding) (string, error) {
	decoded, err := enc.NewDecoder().Bytes(data)
	if err != nil {
		return "", err
	}
	return strings.ToValidUTF8(string(decoded), ""), nil
}

func declaredCharsetNormalized(charset string) string {
	c := strings.ToLower(strings.TrimSpace(charset))
	c = strings.Trim(c, `"'`)
	if c == "65001" || c == "utf8" || c == "utf-8" {
		return "utf-8"
	}
	return c
}

func resolveEncoding(charset string) encoding.Encoding {
	c := declaredCharsetNormalized(charset)
	if c == "" {
		return nil
	}
	switch c {
	case "utf-8":
		return unicode.UTF8
	case "1252", "cp1252", "windows-1252", "latin1", "iso-8859-1":
		return charmap.Windows1252
	case "1251", "cp1251", "windows-1251":
		return charmap.Windows1251
	case "1250", "cp1250", "windows-1250":
		return charmap.Windows1250
	case "1254", "cp1254", "windows-1254":
		return charmap.Windows1254
	case "koi8-r":
		return charmap.KOI8R
	case "koi8-u":
		return charmap.KOI8U
	case "utf-16le", "utf16le":
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	case "utf-16be", "utf16be":
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	}
	if enc, err := htmlindex.Get(c); err == nil && enc != nil {
		return enc
	}
	return nil
}

func detectBOMlessUTF16(data []byte) encoding.Encoding {
	if len(data) < 4 || len(data)%2 != 0 {
		return nil
	}
	probeLen := len(data)
	if probeLen > 512 {
		probeLen = 512
	}
	var evenNulls, oddNulls int
	for i := 0; i < probeLen-1; i += 2 {
		if data[i] == 0 {
			evenNulls++
		}
		if data[i+1] == 0 {
			oddNulls++
		}
	}
	pairs := probeLen / 2
	if oddNulls > pairs/3 && evenNulls == 0 {
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	}
	if evenNulls > pairs/3 && oddNulls == 0 {
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	}
	return nil
}

// TruncateRunes collapses surrounding whitespace and truncates s to at most maxRunes runes,
// appending suffix when truncated. Safe for multi-byte UTF-8 text (Vietnamese, CJK, etc.).
func TruncateRunes(s string, maxRunes int, suffix string) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if maxRunes <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxRunes])) + suffix
}

// NormalizeImageMIME returns a canonical MIME type from an extension, MIME string, or magic header bytes.
func NormalizeImageMIME(extOrMIME string, data []byte) string {
	lower := strings.ToLower(strings.TrimSpace(extOrMIME))
	if strings.HasPrefix(lower, "image/") {
		if idx := strings.IndexByte(lower, ';'); idx > 0 {
			lower = strings.TrimSpace(lower[:idx])
		}
		if lower == "image/jpg" {
			return "image/jpeg"
		}
		return lower
	}
	var ext string
	if strings.Contains(lower, ".") {
		ext = strings.ToLower(path.Ext(lower))
	} else if lower != "" && !strings.ContainsAny(lower, "/\\ ") {
		ext = "." + lower
	}
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".avif":
		return "image/avif"
	case ".svg":
		return "image/svg+xml"
	}

	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg"
	}
	if bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png"
	}
	if bytes.HasPrefix(data, []byte("GIF8")) {
		return "image/gif"
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	if bytes.HasPrefix(data, []byte("BM")) {
		return "image/bmp"
	}
	probe := bytes.TrimSpace(data)
	if len(probe) > 256 {
		probe = probe[:256]
	}
	lowerProbe := bytes.ToLower(probe)
	if bytes.HasPrefix(lowerProbe, []byte("<svg")) || (bytes.HasPrefix(lowerProbe, []byte("<?xml")) && bytes.Contains(lowerProbe, []byte("<svg"))) {
		return "image/svg+xml"
	}
	return "image/jpeg"
}
