package plain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMarkdownParser(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.md")
	if err := os.WriteFile(filepath.Join(dir, "cover.png"), []byte("image-data"), 0600); err != nil {
		t.Fatalf("write image: %v", err)
	}
	if err := os.WriteFile(path, []byte("# My Title\n\n![Cover](cover.png)\n\nHello **world**"), 0600); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	parser := NewParser()
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.Title != "My Title" {
		t.Fatalf("title = %q, want My Title", meta.Title)
	}
	html, err := parser.GetChapterContent(path, "document")
	if err != nil {
		t.Fatalf("GetChapterContent: %v", err)
	}
	if !strings.Contains(html, "<h1>My Title</h1>") {
		t.Fatalf("expected markdown heading in html, got %s", html)
	}
	images, err := parser.ListImages(path)
	if err != nil {
		t.Fatalf("ListImages: %v", err)
	}
	if len(images) != 1 || images[0] != "cover.png" {
		t.Fatalf("unexpected images: %#v", images)
	}
	asset, err := parser.GetAsset(path, images[0])
	if err != nil {
		t.Fatalf("GetAsset: %v", err)
	}
	if string(asset) != "image-data" {
		t.Fatalf("unexpected asset: %q", string(asset))
	}
}

func TestPlainMarkdownYAMLAndCodeFenceSafety(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "guide.md")
	doc := `---
title: Go Internals
author: Gopher Team
language: en
date: 2025-02-01
---
` + "```markdown\n# Fake Comment Inside Code\n![fake](not-an-image.png)\n```" + `

# Chapter 1: Memory
Details here.

# Chapter 2: Scheduler
More details here.
`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	meta, err := p.ParseMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Go Internals" || meta.Author != "Gopher Team" || meta.Language != "en" || meta.Date != "2025-02-01" {
		t.Fatalf("unexpected YAML metadata: %+v", meta)
	}
	imgs, err := p.ListImages(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 0 {
		t.Fatalf("expected fenced code block images ignored, got %v", imgs)
	}
	spine, err := p.ParseSpine(path)
	if err != nil || len(spine) != 3 {
		t.Fatalf("expected 3 sections (preface + 2 chapters), got %+v err=%v", spine, err)
	}
	ch2, err := p.GetChapterContent(path, spine[2].ContentPath)
	if err != nil || !strings.Contains(ch2, "More details here") {
		t.Fatalf("unexpected chapter 2 content: %q err=%v", ch2, err)
	}
}

func TestPlainTextSampleGutenbergAndVietnameseEncoding(t *testing.T) {
	// Test UTF-16 LE BOM + Vietnamese multi-byte preview safety
	dir := t.TempDir()
	utf16Path := filepath.Join(dir, "utf16.txt")
	// UTF-8 BOM + Vietnamese text
	vnText := "Chương mở đầu về trí tuệ nhân tạo và xử lý ngôn ngữ tự nhiên tiếng Việt rất dài để kiểm tra hàm cắt chuỗi an toàn theo rune"
	if err := os.WriteFile(utf16Path, append([]byte{0xEF, 0xBB, 0xBF}, []byte(vnText)...), 0o600); err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	meta, err := p.ParseMetadata(utf16Path)
	if err != nil || !strings.Contains(meta.Description, "tiếng Việt") {
		t.Fatalf("unexpected vn metadata: %+v err=%v", meta, err)
	}

	// Regression check on real Project Gutenberg txt fixture if available
	pgPath := filepath.Join("..", "..", "..", "sample_file", "pg23025.txt")
	if _, err := os.Stat(pgPath); err == nil {
		book, err := p.ParseBook(pgPath)
		if err != nil {
			t.Fatal(err)
		}
		if book.Metadata.Title != "The Book of Business Etiquette" || book.Metadata.Author != "Nella Braddy" || book.Metadata.Language != "en" {
			t.Fatalf("unexpected pg23025.txt metadata: %+v", book.Metadata)
		}
		if len(book.Chapters) < 10 {
			t.Fatalf("expected multi-chapter split on pg23025.txt, got %d chapters", len(book.Chapters))
		}
	}
}
