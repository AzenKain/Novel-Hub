package archivebook

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParserReadsZippedMarkdown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.zip")
	writeZip(t, path, map[string]string{
		"book.md": "# Zipped Title\n\nHello from archive.",
	})

	parser := NewParser("zip")
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Zipped Title" {
		t.Fatalf("unexpected title %q", meta.Title)
	}

	html, err := parser.GetChapterContent(path, "book.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "<h1>Zipped Title</h1>") {
		t.Fatalf("unexpected html: %s", html)
	}
}

func TestParserReadsFBZ(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.fbz")
	writeZip(t, path, map[string]string{
		"book.fb2": `<?xml version="1.0"?><FictionBook><description><title-info><book-title>FBZ Book</book-title></title-info></description><body><section><title><p>One</p></title><p>Hello one.</p></section><section><title><p>Two</p></title><p>Hello two.</p></section></body></FictionBook>`,
	})

	parser := NewParser("fbz")
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "FBZ Book" {
		t.Fatalf("unexpected title %q", meta.Title)
	}
	chapters, err := parser.ParseSpine(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 2 {
		t.Fatalf("chapters = %d, want 2: %#v", len(chapters), chapters)
	}
	html, err := parser.GetChapterContent(path, chapters[1].ContentPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Hello two.") || strings.Contains(html, "Hello one.") {
		t.Fatalf("unexpected html: %s", html)
	}
}

func TestParserReadsZippedSpreadsheetAndPresentationFormats(t *testing.T) {
	// Zipped .sylk (formerly omitted from archive wanted list)
	slkZip := filepath.Join(t.TempDir(), "sheet.zip")
	writeZip(t, slkZip, map[string]string{
		"folder/ledger.sylk": "ID;PWXL\nC;Y1;X1;K\"Hello\"\nE\n",
	})
	name, fmtName, data, err := ReadPrimaryEntryBytes(slkZip)
	if err != nil {
		t.Fatalf("ReadPrimaryEntryBytes sylk: %v", err)
	}
	if name != "folder/ledger.sylk" || fmtName != "sylk" || len(data) == 0 {
		t.Fatalf("unexpected entry: name=%q fmt=%q len=%d", name, fmtName, len(data))
	}
	spine, err := NewParser("zip").ParseSpine(slkZip)
	if err != nil || len(spine) == 0 || !strings.HasPrefix(spine[0].ContentPath, "folder/ledger.sylk/") {
		t.Fatalf("ParseSpine sylk zip = %+v, err=%v", spine, err)
	}

	// Verify parserForEntry handles doc, pdf, odt, odp, xlsb, sylk, tex, azw3, mobi
	for _, ext := range []string{"doc", "pdf", "docm", "odt", "fodt", "pptx", "odp", "fodp", "xlsb", "xlsm", "ods", "tab", "sylk", "tex", "latex", "ltx", "azw3", "mobi"} {
		if p := parserForEntry(ext); p == nil {
			t.Errorf("parserForEntry(%q) returned nil", ext)
		}
	}
}

func TestArchiveBookHandlesZippedTeXComicFallbackAndTraversal(t *testing.T) {
	// Zipped .tex book
	texZip := filepath.Join(t.TempDir(), "notes.zip")
	writeZip(t, texZip, map[string]string{
		"paper/main.tex": `\documentclass{article}\title{Zipped LaTeX}\author{Gauss}\begin{document}\section{Intro}Hello TeX in ZIP.\end{document}`,
	})
	book, err := NewParser("zip").ParseBook(texZip)
	if err != nil {
		t.Fatal(err)
	}
	if book.Metadata.Title != "Zipped LaTeX" || book.Metadata.Author != "Gauss" {
		t.Fatalf("unexpected zipped tex meta: %+v", book.Metadata)
	}
	if len(book.Chapters) == 0 || !strings.Contains(book.Chapters[0].Content, "Hello TeX in ZIP.") {
		t.Fatalf("unexpected zipped tex content: %+v", book.Chapters)
	}

	// Image-only .zip delegates cleanly to comic gallery
	comicZip := filepath.Join(t.TempDir(), "gallery.zip")
	writeZip(t, comicZip, map[string]string{
		"./page1.png": "\x89PNG\r\n\x1a\np1",
		"./page2.jpg": "\xff\xd8\xffp2",
	})
	p := NewParser("zip")
	cBook, err := p.ParseBook(comicZip)
	if err != nil {
		t.Fatalf("comic fallback failed: %v", err)
	}
	if !strings.Contains(cBook.Chapters[0].Content, "page1.png") || !strings.Contains(cBook.Chapters[0].Content, "page2.jpg") {
		t.Fatalf("expected gallery HTML for image zip, got: %s", cBook.Chapters[0].Content)
	}

	// Path traversal rejected in GetAsset
	if _, err := p.GetAsset(texZip, "../../etc/passwd"); err == nil {
		t.Fatal("expected traversal asset request to fail")
	}
}

func writeZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	defer writer.Close()
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
}
