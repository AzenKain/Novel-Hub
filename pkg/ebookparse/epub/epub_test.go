package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"novelhub/pkg/ebookparse"
)

func TestParseMetadataUsesPropertyCover(t *testing.T) {
	path := writeEPUBFixture(t, `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns:dc="http://purl.org/dc/elements/1.1/">
  <metadata>
    <dc:title>Property Cover</dc:title>
    <meta property="cover">cover-image</meta>
  </metadata>
  <manifest>
    <item id="cover-image" href="Images/cover.jpg" media-type="image/jpeg"/>
    <item id="chapter" href="Text/chapter.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="chapter"/></spine>
</package>`)

	meta, err := NewParser().ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata returned error: %v", err)
	}
	if meta.Title != "Property Cover" {
		t.Fatalf("title = %q, want Property Cover", meta.Title)
	}
	if string(meta.CoverData) != "jpeg-cover" || meta.CoverType != "image/jpeg" {
		t.Fatalf("unexpected cover data/type: %q %q", string(meta.CoverData), meta.CoverType)
	}
}

func TestParseMetadataFallsBackToFirstImageCover(t *testing.T) {
	path := writeEPUBFixture(t, `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns:dc="http://purl.org/dc/elements/1.1/">
  <metadata><dc:title>Image Fallback</dc:title></metadata>
  <manifest>
    <item id="front" href="Images/front.png" media-type="image/png"/>
    <item id="chapter" href="Text/chapter.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="chapter"/></spine>
</package>`)

	meta, err := NewParser().ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata returned error: %v", err)
	}
	if string(meta.CoverData) != "png-cover" || meta.CoverType != "image/png" {
		t.Fatalf("unexpected fallback cover data/type: %q %q", string(meta.CoverData), meta.CoverType)
	}
}

func TestParseSpinePreservesNCXHierarchyAndAnchors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ncx_test.epub")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create epub: %v", err)
	}
	defer file.Close()

	zw := zip.NewWriter(file)
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns:dc="http://purl.org/dc/elements/1.1/">
  <metadata><dc:title>NCX Test</dc:title></metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="sp0" href="Text/index_split_000.html" media-type="application/xhtml+xml"/>
    <item id="sp1" href="Text/index_split_001.html" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="sp0"/>
    <itemref idref="sp1"/>
  </spine>
</package>`,
		"OEBPS/toc.ncx": `<?xml version="1.0" encoding="utf-8" ?>
<ncx version="2005-1" xmlns="http://www.daisy.org/z3986/2005/ncx/">
  <navMap>
    <navPoint id="np1" playOrder="1">
      <navLabel><text>Prologue</text></navLabel>
      <content src="Text/index_split_000.html"/>
    </navPoint>
    <navPoint id="np2" playOrder="2">
      <navLabel><text>Chapter 1</text></navLabel>
      <content src="Text/index_split_001.html"/>
      <navPoint id="np3" playOrder="3">
        <navLabel><text>Part 1</text></navLabel>
        <content src="Text/index_split_001.html#part1"/>
      </navPoint>
      <navPoint id="np4" playOrder="4">
        <navLabel><text>Part 2</text></navLabel>
        <content src="Text/index_split_001.html#part2"/>
      </navPoint>
    </navPoint>
  </navMap>
</ncx>`,
		"OEBPS/Text/index_split_000.html": "<html><body>Prologue</body></html>",
		"OEBPS/Text/index_split_001.html": "<html><body>Chapter 1</body></html>",
	}
	for name, content := range files {
		writer, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	}
	_ = zw.Close()

	chapters, err := NewParser().ParseSpine(path)
	if err != nil {
		t.Fatalf("ParseSpine returned error: %v", err)
	}

	if len(chapters) != 4 {
		t.Fatalf("len(chapters) = %d, want 4", len(chapters))
	}

	expected := []struct {
		title string
		path  string
	}{
		{"Prologue", "OEBPS/Text/index_split_000.html"},
		{"Chapter 1", "OEBPS/Text/index_split_001.html"},
		{"Part 1", "OEBPS/Text/index_split_001.html#part1"},
		{"Part 2", "OEBPS/Text/index_split_001.html#part2"},
	}

	for i, exp := range expected {
		if chapters[i].Title != exp.title || chapters[i].ContentPath != exp.path {
			t.Errorf("chapter[%d] = {%q, %q}, want {%q, %q}", i, chapters[i].Title, chapters[i].ContentPath, exp.title, exp.path)
		}
	}
}

func writeEPUBFixture(t *testing.T, opf string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.epub")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create epub: %v", err)
	}
	defer file.Close()

	zw := zip.NewWriter(file)
	defer zw.Close()
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OPS/content.opf":        opf,
		"OPS/Images/cover.jpg":   "jpeg-cover",
		"OPS/Images/front.png":   "png-cover",
		"OPS/Text/chapter.xhtml": "<html><head><title>Chapter</title></head><body><p>Text</p></body></html>",
	}
	for name, content := range files {
		writer, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	}
	return path
}

func TestSaveOriginalMetadataAndFix(t *testing.T) {
	path := writeEPUBFixture(t, `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns:dc="http://purl.org/dc/elements/1.1/">
  <metadata>
    <dc:title>Original Title</dc:title>
    <dc:creator>Original Author</dc:creator>
  </metadata>
  <manifest>
    <item id="chapter" href="Text/chapter.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="chapter"/></spine>
</package>`)

	parser := NewParser()
	update := &ebookparse.BookMetadata{
		Title:       "Updated Title",
		Author:      "Updated Author",
		Description: "Updated Description",
		Publisher:   "NovelHub Publishing",
		Language:    "vi",
		Subjects:    []string{"Fantasy", "Adventure"},
		Series:      "Novel Series",
		SeriesIndex: "2.5",
	}

	if err := parser.SaveOriginalMetadataAndFix(path, update); err != nil {
		t.Fatalf("SaveOriginalMetadataAndFix failed: %v", err)
	}

	parsed, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata after update failed: %v", err)
	}

	if parsed.Title != "Updated Title" {
		t.Errorf("Title = %q, want 'Updated Title'", parsed.Title)
	}
	if parsed.Author != "Updated Author" {
		t.Errorf("Author = %q, want 'Updated Author'", parsed.Author)
	}
	if parsed.Publisher != "NovelHub Publishing" {
		t.Errorf("Publisher = %q, want 'NovelHub Publishing'", parsed.Publisher)
	}
	if parsed.Language != "vi" {
		t.Errorf("Language = %q, want 'vi'", parsed.Language)
	}
	if parsed.Series != "Novel Series" {
		t.Errorf("Series = %q, want 'Novel Series'", parsed.Series)
	}
	if parsed.SeriesIndex != "2.5" {
		t.Errorf("SeriesIndex = %q, want '2.5'", parsed.SeriesIndex)
	}
}

func TestCheckUserEPUBFiles(t *testing.T) {
	files := []string{
		"../../../Và Rồi, Tháng 9 Không Có Cậu Đã Tới.epub",
		"../../../Tập 07 - Omiya Yuu.epub",
	}
	parser := NewParser()
	for _, f := range files {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			continue
		}
		chapters, err := parser.ParseSpine(f)
		if err != nil {
			t.Errorf("ParseSpine failed for %s: %v", f, err)
			continue
		}
		if len(chapters) == 0 {
			t.Errorf("ParseSpine returned 0 chapters for %s", f)
		}
		t.Logf("File: %s -> %d chapters parsed cleanly", filepath.Base(f), len(chapters))
		for i, ch := range chapters {
			t.Logf("  [%d] %s -> %s", i+1, ch.Title, ch.ContentPath)
		}
	}
}

func TestEPUB3NavLandmarksFilteredAndCollectionsParsed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "epub3.epub")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(file)
	entries := map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="EPUB/package.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"EPUB/package.opf": `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">id-1</dc:identifier>
    <dc:title>EPUB3 Features</dc:title>
    <dc:creator id="c1">Primary Author</dc:creator>
    <dc:creator id="c2">Cover Illustrator</dc:creator>
    <meta refines="#c1" property="role" scheme="marc:relators">aut</meta>
    <meta refines="#c2" property="role" scheme="marc:relators">ill</meta>
    <meta id="col1" property="belongs-to-collection">Grand Trilogy</meta>
    <meta refines="#col1" property="collection-type">series</meta>
    <meta refines="#col1" property="group-position">2</meta>
    <meta name="cover" content="cover-page"/>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="cover-page" href="cover.xhtml" media-type="application/xhtml+xml"/>
    <item id="cover-img" href="cover.png" media-type="image/png"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="epilogue" href="epilogue.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="cover-page"/>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
    <itemref idref="epilogue"/>
  </spine>
</package>`,
		"EPUB/nav.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<body>
  <nav epub:type="toc"><ol><li><a href="ch1.xhtml">Chapter 1</a></li><li><a href="ch2.xhtml">Chapter 2</a></li></ol></nav>
  <nav epub:type="landmarks"><ol><li><a href="ch1.xhtml">Start Reading</a></li></ol></nav>
</body></html>`,
		"EPUB/cover.xhtml":    `<html><body><img src="cover.png"/></body></html>`,
		"EPUB/cover.png":      "\x89PNG\r\n\x1a\ncover-bytes",
		"EPUB/ch1.xhtml":      `<html><body><h1>Chapter 1</h1><p>First</p></body></html>`,
		"EPUB/ch2.xhtml":      `<html><body><h1>Chapter 2</h1><p>Second</p></body></html>`,
		"EPUB/epilogue.xhtml": `<html><body><h1>Epilogue</h1><p>Final note</p></body></html>`,
	}
	for name, body := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = file.Close()

	p := NewParser()
	meta, err := p.ParseMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Author != "Primary Author" {
		t.Fatalf("Author = %q, want Primary Author (filtered by role=aut)", meta.Author)
	}
	if meta.Series != "Grand Trilogy" || meta.SeriesIndex != "2" {
		t.Fatalf("Series = (%q, %q), want (Grand Trilogy, 2)", meta.Series, meta.SeriesIndex)
	}
	if meta.CoverType != "image/png" || !stringContains(string(meta.CoverData), "cover-bytes") {
		t.Fatalf("expected cover resolved through XHTML cover wrapper, got type=%q len=%d", meta.CoverType, len(meta.CoverData))
	}

	spine, err := p.ParseSpine(path)
	if err != nil {
		t.Fatal(err)
	}
	// Expect Cover + Chapter 1 + Chapter 2 + Epilogue = 4 (landmarks "Start Reading" excluded!).
	if len(spine) != 4 {
		t.Fatalf("spine len = %d, want 4: %+v", len(spine), spine)
	}
	for _, ch := range spine {
		if ch.Title == "Start Reading" {
			t.Fatalf("landmarks entry leaked into spine: %+v", spine)
		}
	}
}

func TestSampleEPUBVariantsSpineConsistency(t *testing.T) {
	p := NewParser()
	for _, name := range []string{
		"anna-katharine-green_hand-and-ring.epub",
		"anna-katharine-green_hand-and-ring.kepub.epub",
		"anna-katharine-green_hand-and-ring_advanced.epub",
	} {
		path := filepath.Join("..", "..", "..", "sample_file", name)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		spine, err := p.ParseSpine(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(spine) != 53 {
			t.Fatalf("%s spine = %d, want 53", name, len(spine))
		}
	}
}

func stringContains(s, sub string) bool {
	return len(s) >= len(sub) && (sub == "" || func() bool {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}())
}
