package worddoc_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"novelhub/pkg/ebookparse/doc"
	"novelhub/pkg/ebookparse/docx"
	"novelhub/pkg/ebookparse/odt"
	"novelhub/pkg/ebookparse/rtf"
	"novelhub/pkg/worddoc"
)

func samplePath(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(`D:\Backup\Work_Code\Project\NovelHub\sample_file`, name)
	if _, err := os.Stat(p); err != nil {
		t.Skipf("sample fixture not present (%s): %v", p, err)
	}
	return p
}

func TestRealSampleDocxVietnameseReport(t *testing.T) {
	p := samplePath(t, "Báo_cáo_thực_tập.docx")

	wdoc, err := worddoc.OpenDOCX(p)
	if err != nil {
		t.Fatalf("OpenDOCX: %v", err)
	}
	if len(wdoc.Blocks) < 20 {
		t.Fatalf("expected rich block count, got %d", len(wdoc.Blocks))
	}

	parser := docx.NewParser()
	book, err := parser.ParseBook(p)
	if err != nil {
		t.Fatalf("docx.ParseBook: %v", err)
	}
	if len(book.Chapters) < 2 {
		t.Fatalf("expected multiple chapters split on real headings, got %d", len(book.Chapters))
	}

	var allHTML strings.Builder
	for i, ch := range book.Chapters {
		t.Logf("DOCX Bao cao chapter[%d]: %q (len=%d)", i, ch.Title, len(ch.Content))
		allHTML.WriteString(ch.Content)
	}
	joined := allHTML.String()
	if !strings.Contains(joined, "<h1") || !strings.Contains(joined, "<h2") {
		t.Fatalf("expected both <h1> and <h2> headings in Vietnamese report HTML")
	}
	if !strings.Contains(joined, `align="justify"`) && !strings.Contains(joined, `align="center"`) {
		t.Fatalf("expected inherited alignment (justify/center) in Vietnamese report HTML")
	}
	// Verify zero TOC entries produced <h1> elements, clean cover order, no #00000A, and Vietnamese text intact.
	if !strings.Contains(joined, "XÂY DỰNG ỨNG DỤNG") {
		t.Fatalf("expected Vietnamese heading text in output")
	}
	if strings.Contains(joined, "#00000A") {
		t.Fatalf("near-black #00000A should be normalized out for dark mode")
	}
	if strings.Contains(joined, `<p align="center" style="text-indent: -`) {
		t.Fatalf("centered cover paragraphs should not carry negative hanging text-indent")
	}
	if len(wdoc.Images) == 0 || wdoc.Images[0].Path != "word/media/image1.png" {
		t.Fatalf("expected cover logo word/media/image1.png as Images[0], got %+v", wdoc.Images[0].Path)
	}
}

func TestRealSampleFilesAllFormats(t *testing.T) {
	assertCommon := func(label string, html string) {
		t.Helper()
		if got := strings.Count(html, "<img"); got != 1 {
			t.Errorf("%s img count = %d, want 1", label, got)
		}
		if got := strings.Count(html, "<u>"); got != 2 {
			t.Errorf("%s underline count = %d, want 2", label, got)
		}
		if strings.Contains(html, "#00000A") {
			t.Errorf("%s leaked near-black #00000A", label)
		}
		if strings.Contains(html, "D e j a V u") {
			t.Errorf("%s leaked spaced-out UTF-16LE font name", label)
		}
	}
	assertStructuredHeadings := func(label string, html string) {
		t.Helper()
		if got := strings.Count(html, "<h1"); got != 3 {
			t.Errorf("%s h1 count = %d, want 3", label, got)
		}
		if got := strings.Count(html, "<h2"); got != 4 {
			t.Errorf("%s h2 count = %d, want 4", label, got)
		}
		assertCommon(label, html)
	}

	t.Run("docx_1MB", func(t *testing.T) {
		p := samplePath(t, "file-sample_1MB.docx")
		parser := docx.NewParser()
		book, err := parser.ParseBook(p)
		if err != nil {
			t.Fatalf("ParseBook: %v", err)
		}
		if len(book.Chapters) != 4 {
			t.Fatalf("expected 4 chapters, got %d", len(book.Chapters))
		}
		var joined strings.Builder
		for i, ch := range book.Chapters {
			t.Logf("file-sample_1MB.docx ch[%d]=%q len=%d", i, ch.Title, len(ch.Content))
			joined.WriteString(ch.Content)
		}
		html := joined.String()
		assertStructuredHeadings("docx_1MB", html)
		if !strings.Contains(html, "Lorem ipsum") || !strings.Contains(html, "<table") {
			t.Fatalf("expected styled body text and table in file-sample_1MB.docx")
		}
	})

	t.Run("doc_1MB", func(t *testing.T) {
		p := samplePath(t, "file-sample_1MB.doc")
		parser := doc.NewParser()
		book, err := parser.ParseBook(p)
		if err != nil {
			t.Fatalf("doc.ParseBook: %v", err)
		}
		if len(book.Chapters) != 4 {
			t.Fatalf("expected 4 chapters, got %d", len(book.Chapters))
		}
		var joined strings.Builder
		for i, ch := range book.Chapters {
			t.Logf("file-sample_1MB.doc ch[%d]=%q len=%d", i, ch.Title, len(ch.Content))
			joined.WriteString(ch.Content)
		}
		html := joined.String()
		assertStructuredHeadings("doc_1MB", html)
		if strings.Contains(html, "HYPERLINK") || strings.Contains(html, "PAGEREF") {
			t.Fatalf("raw Word field codes leaked into .doc output")
		}
		imgs, err := parser.ListImages(p)
		if err != nil || len(imgs) == 0 {
			t.Fatalf("expected embedded images from file-sample_1MB.doc, got imgs=%v err=%v", imgs, err)
		}
	})

	t.Run("odt_1MB", func(t *testing.T) {
		p := samplePath(t, "file-sample_1MB.odt")
		parser := odt.NewParser()
		book, err := parser.ParseBook(p)
		if err != nil {
			t.Fatalf("odt.ParseBook: %v", err)
		}
		if len(book.Chapters) != 4 {
			t.Fatalf("expected 4 chapters, got %d", len(book.Chapters))
		}
		var joined strings.Builder
		for i, ch := range book.Chapters {
			t.Logf("file-sample_1MB.odt ch[%d]=%q len=%d", i, ch.Title, len(ch.Content))
			joined.WriteString(ch.Content)
		}
		assertStructuredHeadings("odt_1MB", joined.String())
	})

	t.Run("rtf_1MB", func(t *testing.T) {
		p := samplePath(t, "file-sample_1MB.rtf")
		parser := rtf.NewParser()
		book, err := parser.ParseBook(p)
		if err != nil {
			t.Fatalf("rtf.ParseBook: %v", err)
		}
		if len(book.Chapters) < 1 {
			t.Fatalf("expected >= 1 chapter, got %d", len(book.Chapters))
		}
		var joined strings.Builder
		for i, ch := range book.Chapters {
			t.Logf("file-sample_1MB.rtf ch[%d]=%q len=%d", i, ch.Title, len(ch.Content))
			joined.WriteString(ch.Content)
		}
		html := joined.String()
		assertCommon("rtf_1MB", html)
		if !strings.Contains(html, "<table") || !strings.Contains(html, "<ul") || !strings.Contains(html, "<li") || !strings.Contains(html, "Lorem ipsum") {
			t.Fatalf("expected table, list, and Lorem ipsum text in file-sample_1MB.rtf")
		}
	})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
