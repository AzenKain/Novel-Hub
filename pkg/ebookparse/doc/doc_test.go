package doc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParserHandlesRealDOCAndMissingInvalidFallback(t *testing.T) {
	p := NewParser()

	// Invalid / non-OLE .doc file should produce fallback cover and non-crashing spine/error handling.
	badPath := filepath.Join(t.TempDir(), "broken.doc")
	if err := os.WriteFile(badPath, []byte("not-an-ole2-doc"), 0600); err != nil {
		t.Fatal(err)
	}
	meta, err := p.ParseMetadata(badPath)
	if err != nil {
		t.Fatalf("ParseMetadata fallback failed: %v", err)
	}
	if !meta.IsDefaultCover || len(meta.CoverData) == 0 {
		t.Fatalf("expected default SVG cover on invalid .doc")
	}
	spine, err := p.ParseSpine(badPath)
	if err != nil || len(spine) != 1 || spine[0].ContentPath != "document" {
		t.Fatalf("unexpected fallback spine: %+v err=%v", spine, err)
	}
	if _, err := p.GetChapterContent(badPath, "document"); err == nil {
		t.Fatalf("expected GetChapterContent error on corrupt .doc")
	}

	// When repository sample_file fixture is available, exercise full end-to-end Parser methods.
	sampleDoc := filepath.Join("..", "..", "..", "sample_file", "file-sample_1MB.doc")
	if _, statErr := os.Stat(sampleDoc); statErr == nil {
		m, err := p.ParseMetadata(sampleDoc)
		if err != nil || len(m.CoverData) == 0 {
			t.Fatalf("sample .doc ParseMetadata failed: err=%v", err)
		}
		book, err := p.ParseBook(sampleDoc)
		if err != nil || len(book.Chapters) < 2 {
			t.Fatalf("sample .doc ParseBook failed: err=%v chapters=%d", err, len(book.Chapters))
		}
		ch, err := p.GetChapterContent(sampleDoc, book.Chapters[0].ContentPath)
		if err != nil || !strings.Contains(ch, "Lorem") {
			t.Fatalf("sample .doc GetChapterContent failed: err=%v len=%d", err, len(ch))
		}
		imgs, err := p.ListImages(sampleDoc)
		if err != nil || len(imgs) == 0 {
			t.Fatalf("sample .doc ListImages failed: err=%v imgs=%v", err, imgs)
		}
		if imgData, err := p.GetAsset(sampleDoc, imgs[0]); err != nil || len(imgData) == 0 {
			t.Fatalf("sample .doc GetAsset failed: err=%v", err)
		}
	}
}
