package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSampleFileRegressionSuite(t *testing.T) {
	sampleDir := filepath.Join("..", "..", "sample_file")
	if _, err := os.Stat(sampleDir); err != nil {
		t.Skipf("sample_file fixture directory not found: %v", err)
	}

	var files []string
	err := filepath.Walk(sampleDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr == nil && !info.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk sample_file: %v", err)
	}
	if len(files) < 25 {
		t.Fatalf("expected full sample_file fixture suite, found only %d files", len(files))
	}

	registry := newParserRegistry()

	expectedChapters := map[string]int{
		"anna-katharine-green_hand-and-ring.azw3":          53,
		"anna-katharine-green_hand-and-ring.epub":          53,
		"anna-katharine-green_hand-and-ring.kepub.epub":    53,
		"anna-katharine-green_hand-and-ring_advanced.epub": 53,
		"Alices Adventures in Wonderland.fb2":              13,
		"Around the World in 28 Languages.azw3":            50,
		"Báo_cáo_thực_tập.docx":                            8,
		"famouspaintings.azw3":                             31,
		"famouspaintings.fb2":                              18,
		"pg23025.txt":                                      20,
	}

	for _, file := range files {
		base := filepath.Base(file)
		t.Run(base, func(t *testing.T) {
			res := checkPath(registry, file)
			if !res.OK {
				t.Fatalf("parsecheck failed for %s: errors=%v", file, res.Errors)
			}
			if res.Title == "" || !utf8.ValidString(res.Title) {
				t.Fatalf("invalid title %q", res.Title)
			}
			if res.Chapters < 1 {
				t.Fatalf("expected >= 1 chapter, got %d", res.Chapters)
			}
			if res.EmptyContent > 0 {
				t.Fatalf("expected zero empty chapter content, got %d", res.EmptyContent)
			}
			if want, ok := expectedChapters[base]; ok && res.Chapters != want {
				t.Fatalf("%s chapters = %d, want %d", base, res.Chapters, want)
			}

			parser, ok := registry.ParserForPath(file)
			if !ok {
				t.Fatal("missing parser")
			}
			meta, merr := parser.ParseMetadata(file)
			if merr != nil {
				t.Fatalf("ParseMetadata(%s): %v", base, merr)
			}
			if !utf8.ValidString(meta.Author) || !utf8.ValidString(meta.Description) || !utf8.ValidString(meta.Title) {
				t.Fatalf("invalid UTF-8 metadata fields for %s: %+v", base, meta)
			}
			if len(meta.CoverData) == 0 || meta.CoverType == "" {
				t.Fatalf("expected non-empty cover (or SVG fallback) for %s, got type=%q len=%d", base, meta.CoverType, len(meta.CoverData))
			}
			if strings.HasSuffix(base, ".azw3") && meta.Language == "" {
				t.Fatalf("expected metadata language for %s, got %+v", base, meta)
			}
		})
	}
}
