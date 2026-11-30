package csv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSVParserFeaturesAndSample(t *testing.T) {
	p := NewParser()

	// Real sample file
	samplePath := filepath.Join("..", "..", "..", "sample_file", "sample-1.csv")
	if _, err := os.Stat(samplePath); err == nil {
		meta, err := p.ParseMetadata(samplePath)
		if err != nil {
			t.Fatalf("ParseMetadata sample-1.csv: %v", err)
		}
		if meta.Title == "" || len(meta.CoverData) == 0 {
			t.Errorf("expected metadata title and SVG cover, got %+v", meta)
		}
		spine, err := p.ParseSpine(samplePath)
		if err != nil || len(spine) != 1 || spine[0].ContentPath != "sheet:0" {
			t.Fatalf("ParseSpine sample-1.csv = %+v, err=%v", spine, err)
		}
		htmlOut, err := p.GetChapterContent(samplePath, spine[0].ContentPath)
		if err != nil || !strings.Contains(htmlOut, "<table") {
			t.Errorf("GetChapterContent sample-1.csv err=%v", err)
		}
	}

	// Semicolon + UTF-8 BOM temporary file
	tmpDir := t.TempDir()
	tmpCSV := filepath.Join(tmpDir, "europe.csv")
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Name;Code;Amount\nAlpha;007;1234.50\n")...)
	if err := os.WriteFile(tmpCSV, raw, 0600); err != nil {
		t.Fatal(err)
	}
	book, err := p.ParseBook(tmpCSV)
	if err != nil {
		t.Fatalf("ParseBook europe.csv: %v", err)
	}
	if len(book.Chapters) != 1 || !strings.Contains(book.Chapters[0].Content, "007") {
		t.Errorf("unexpected rendered CSV book: %+v", book.Chapters)
	}
}
