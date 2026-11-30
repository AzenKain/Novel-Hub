package htmlfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParserReadsHTMLMetadataAndContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.html")
	err := os.WriteFile(path, []byte(`<!doctype html><html><head><title>HTML Book</title><meta name="description" content="Short description"></head><body><h1>Hello</h1><img src="cover.jpg"></body></html>`), 0600)
	if err != nil {
		t.Fatal(err)
	}

	parser := NewParser()
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "HTML Book" || meta.Description != "Short description" {
		t.Fatalf("unexpected metadata: %#v", meta)
	}

	html, err := parser.GetChapterContent(path, "book.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "<h1>Hello</h1>") {
		t.Fatalf("expected html body, got %q", html)
	}

	images, err := parser.ListImages(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 1 || images[0] != "cover.jpg" {
		t.Fatalf("unexpected images: %#v", images)
	}
}

func TestHTMLParserSanitizesXSSAndDecodesCP1252(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "legacy.html")
	raw := []byte(`<html lang="fr"><head><meta charset="windows-1252"><meta name="author" content="Jules Verne"><title>Caf`)
	raw = append(raw, 0xe9) // 'é' in Windows-1252
	raw = append(raw, []byte(` Extraordinaire</title></head><body><h1>Caf`)...)
	raw = append(raw, 0xe9)
	raw = append(raw, []byte(`</h1><script>alert(1)</script><p onclick="bad()">Bonjour <a href="javascript:alert(2)">link</a></p></body></html>`)...)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	parser := NewParser()
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Café Extraordinaire" || meta.Author != "Jules Verne" || meta.Language != "fr" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	if !meta.IsDefaultCover || meta.CoverType != "image/svg+xml" {
		t.Fatalf("expected default SVG fallback cover, got default=%v type=%q", meta.IsDefaultCover, meta.CoverType)
	}

	out, err := parser.GetChapterContent(path, "legacy.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<script") || strings.Contains(out, "onclick") || strings.Contains(out, "javascript:") {
		t.Fatalf("XSS payload leaked into reader HTML: %s", out)
	}
	if !strings.Contains(out, "<h1>Café</h1>") || !strings.Contains(out, "Bonjour") {
		t.Fatalf("unexpected decoded HTML: %s", out)
	}
}
