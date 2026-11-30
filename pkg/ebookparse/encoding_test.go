package ebookparse

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf8"

	"novelhub/pkg/constants"
)

func TestDecodeTextCharsetsAndBOMs(t *testing.T) {
	// UTF-8 BOM
	utf8BOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Xin chào Việt Nam")...)
	if got := DecodeText(utf8BOM, ""); got != "Xin chào Việt Nam" {
		t.Fatalf("UTF-8 BOM = %q", got)
	}

	// UTF-16 LE BOM ("Hi")
	utf16LE := []byte{0xFF, 0xFE, 'H', 0x00, 'i', 0x00}
	if got := DecodeText(utf16LE, ""); got != "Hi" {
		t.Fatalf("UTF-16 LE BOM = %q", got)
	}

	// UTF-16 BE BOM ("OK")
	utf16BE := []byte{0xFE, 0xFF, 0x00, 'O', 0x00, 'K'}
	if got := DecodeText(utf16BE, ""); got != "OK" {
		t.Fatalf("UTF-16 BE BOM = %q", got)
	}

	// Declared Windows-1252 ("café — "ok"")
	cp1252 := []byte{'c', 'a', 'f', 0xe9, ' ', 0x97, ' ', 0x93, 'o', 'k', 0x94}
	if got := DecodeText(cp1252, "1252"); got != "café — “ok”" {
		t.Fatalf("CP1252 = %q", got)
	}

	// Declared Windows-1251 Cyrillic ("Привет")
	cp1251 := []byte{0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2}
	if got := DecodeText(cp1251, "windows-1251"); got != "Привет" {
		t.Fatalf("CP1251 = %q", got)
	}
}

func TestXMLCharsetReaderSupportsWindows1251(t *testing.T) {
	// "Тест" in Windows-1251
	xmlDoc := append([]byte(`<?xml version="1.0" encoding="windows-1251"?><root>`), 0xd2, 0xe5, 0xf1, 0xf2)
	xmlDoc = append(xmlDoc, []byte(`</root>`)...)

	dec := xml.NewDecoder(bytes.NewReader(xmlDoc))
	dec.CharsetReader = XMLCharsetReader
	var root struct {
		Text string `xml:",chardata"`
	}
	if err := dec.Decode(&root); err != nil {
		t.Fatalf("Decode cp1251 xml: %v", err)
	}
	if root.Text != "Тест" {
		t.Fatalf("Text = %q, want Тест", root.Text)
	}
}

func TestTruncateRunesMultiByteSafety(t *testing.T) {
	vn := "Báo cáo thực tập tốt nghiệp về hệ thống quản lý thư viện điện tử thông minh"
	got := TruncateRunes(vn, 12, "...")
	if !utf8.ValidString(got) {
		t.Fatalf("invalid UTF-8 result: %q", got)
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("expected ellipsis suffix, got %q", got)
	}
}

func TestSanitizeHTMLFragmentBlocksXSSPreservesMarkup(t *testing.T) {
	raw := `<div><h1>Title</h1><p onclick="alert(1)">Hello <b>World</b></p><script>evil()</script><iframe src="https://x" srcdoc="<svg onload=alert(1)>"></iframe><a href="&#106;avascript:alert(2)">Bad</a><a href="chapter2.html">Next</a><img src="cover.png" onerror="alert(3)" /></div>`
	out := SanitizeHTMLFragment(raw)
	for _, forbidden := range []string{"<script", "evil()", "<iframe", "srcdoc", "onclick", "onerror", "javascript:"} {
		if strings.Contains(strings.ToLower(out), forbidden) {
			t.Fatalf("output retained forbidden %q: %s", forbidden, out)
		}
	}
	for _, want := range []string{"<h1>Title</h1>", "<b>World</b>", `href="chapter2.html"`, `src="cover.png"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing expected %q: %s", want, out)
		}
	}
}

func TestNormalizeImageMIME(t *testing.T) {
	cases := []struct {
		hint string
		data []byte
		want string
	}{
		{"cover.webp", nil, "image/webp"},
		{"IMAGE/PNG; charset=binary", nil, "image/png"},
		{"cover.svg", nil, "image/svg+xml"},
		{"unknown.bin", []byte("\x89PNG\r\n\x1a\n"), "image/png"},
		{"unknown.bin", []byte("GIF89a..."), "image/gif"},
		{"unknown.bin", []byte("RIFF\x00\x00\x00\x00WEBP"), "image/webp"},
		{"unknown.bin", []byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>"), "image/svg+xml"},
	}
	for _, tc := range cases {
		if got := NormalizeImageMIME(tc.hint, tc.data); got != tc.want {
			t.Errorf("NormalizeImageMIME(%q) = %q, want %q", tc.hint, got, tc.want)
		}
	}
}

func TestArchiveHelpersBudgetAndTraversal(t *testing.T) {
	if _, ok := NormalizeArchiveEntryPath("../etc/passwd"); ok {
		t.Fatal("expected parent traversal path to be rejected")
	}
	if _, ok := NormalizeArchiveEntryPath("OEBPS/../../secret"); ok {
		t.Fatal("expected nested traversal path to be rejected")
	}
	if got, ok := NormalizeArchiveEntryPath(`./OEBPS\Text/ch1.xhtml`); !ok || got != "OEBPS/Text/ch1.xhtml" {
		t.Fatalf("got (%q, %v), want (OEBPS/Text/ch1.xhtml, true)", got, ok)
	}

	var tooMany []*zip.File
	for i := 0; i <= constants.MaxArchiveEntries; i++ {
		tooMany = append(tooMany, &zip.File{})
	}
	if err := ValidateZIPBudget(tooMany); err == nil {
		t.Fatal("expected ValidateZIPBudget to reject excessive entries")
	}
}
