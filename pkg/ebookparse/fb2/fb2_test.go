package fb2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParserReadsFB2MetadataContentAndAssets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.fb2")
	content := `<?xml version="1.0" encoding="utf-8"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink">
  <description>
    <title-info>
      <genre>sf</genre>
      <author><first-name>Ada</first-name><last-name>Lovelace</last-name></author>
      <book-title>Analytical Tales</book-title>
      <annotation><p>A <strong>machine</strong> story.</p></annotation>
      <lang>en</lang>
      <sequence name="Engines" number="2"/>
      <coverpage><image l:href="#cover.png"/></coverpage>
    </title-info>
  </description>
  <body>
    <section>
      <title><p>Chapter One</p></title>
      <p>Hello <emphasis>reader</emphasis>.</p>
      <image l:href="#cover.png"/>
    </section>
  </body>
  <binary id="cover.png" content-type="image/png">iVBORw0KGgo=</binary>
</FictionBook>`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	parser := NewParser()
	meta, err := parser.ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata failed: %v", err)
	}
	if meta.Title != "Analytical Tales" || meta.Author != "Ada Lovelace" || meta.Series != "Engines" || meta.SeriesIndex != "2" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	if len(meta.CoverData) == 0 || meta.CoverType != "image/png" {
		t.Fatalf("expected cover data, got type=%q len=%d", meta.CoverType, len(meta.CoverData))
	}

	spine, err := parser.ParseSpine(path)
	if err != nil {
		t.Fatalf("ParseSpine failed: %v", err)
	}
	if len(spine) != 1 || spine[0].Title != "Chapter One" {
		t.Fatalf("unexpected spine: %+v", spine)
	}
	html, err := parser.GetChapterContent(path, spine[0].ContentPath)
	if err != nil {
		t.Fatalf("GetChapterContent failed: %v", err)
	}
	if !strings.Contains(html, "<em>reader</em>") || !strings.Contains(html, `src="images/cover.png"`) {
		t.Fatalf("unexpected html: %s", html)
	}
	asset, err := parser.GetAsset(path, "images/cover.png")
	if err != nil {
		t.Fatalf("GetAsset failed: %v", err)
	}
	if len(asset) == 0 {
		t.Fatal("expected decoded asset")
	}
}

func TestFB2CrossSectionLinksAndParagraphAnchors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.fb2")
	content := `<?xml version="1.0" encoding="utf-8"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink">
  <body>
    <section id="s_1">
      <title><p>Chapter One</p></title>
      <p>Go to <a l:href="#s_2">Chapter 2</a>.</p>
      <p>Jump to <a l:href="#p_2">last paragraph</a>.</p>
    </section>
    <section id="s_2">
      <title><p>Chapter Two</p></title>
      <p id="p_2">Destination paragraph.</p>
    </section>
  </body>
</FictionBook>`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	parser := NewParser()
	spine, err := parser.ParseSpine(path)
	if err != nil {
		t.Fatalf("ParseSpine failed: %v", err)
	}
	if len(spine) != 2 {
		t.Fatalf("unexpected spine length: %d", len(spine))
	}

	chapterOne, err := parser.GetChapterContent(path, spine[0].ContentPath)
	if err != nil {
		t.Fatalf("GetChapterContent chapter one failed: %v", err)
	}
	if !strings.Contains(chapterOne, `href="section:1#s_2"`) {
		t.Fatalf("expected cross-section href, got %s", chapterOne)
	}
	if !strings.Contains(chapterOne, `href="section:1#p_2"`) {
		t.Fatalf("expected cross-paragraph href, got %s", chapterOne)
	}

	chapterTwo, err := parser.GetChapterContent(path, spine[1].ContentPath)
	if err != nil {
		t.Fatalf("GetChapterContent chapter two failed: %v", err)
	}
	if !strings.Contains(chapterTwo, `<section id="s_2">`) || !strings.Contains(chapterTwo, `<p id="p_2">`) {
		t.Fatalf("expected destination ids to be preserved, got %s", chapterTwo)
	}
}

func TestFB2RichStructureCP1251AndNotesBody(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rich.fb2")
	// Use windows-1251 Cyrillic XML header + epigraph + poem + cite + table + empty-line + notes body!
	docPrefix := `<?xml version="1.0" encoding="windows-1251"?>
<FictionBook xmlns:l="http://www.w3.org/1999/xlink">
  <description>
    <title-info>
      <author><first-name>`
	cp1251Author := []byte{0xc8, 0xe2, 0xe0, 0xed} // "Иван"
	docMid := `</first-name><last-name>Test</last-name></author>
      <book-title>Rich FB2</book-title>
      <lang>ru</lang>
    </title-info>
    <publish-info>
      <publisher>Science Press</publisher>
      <year>2024</year>
      <isbn>978-0-00-000001-9</isbn>
    </publish-info>
  </description>
  <body>
    <section id="ch1">
      <title><p>Verse Section</p></title>
      <epigraph><p>Wise motto</p><text-author>Sage</text-author></epigraph>
      <poem><stanza><v>Line one</v><v>Line two</v></stanza></poem>
      <empty-line/>
      <empty-line/>
      <table><tr><th>Col</th><td>Val</td></tr></table>
      <p>See note<a l:href="#n_1">1</a>.</p>
    </section>
  </body>
  <body name="notes">
    <section id="n_1"><title><p>1</p></title><p>Footnote details.</p></section>
  </body>
</FictionBook>`
	raw := append([]byte(docPrefix), cp1251Author...)
	raw = append(raw, []byte(docMid)...)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	book, err := NewParser().ParseBook(path)
	if err != nil {
		t.Fatalf("ParseBook cp1251: %v", err)
	}
	if book.Metadata.Author != "Иван Test" || book.Metadata.Publisher != "Science Press" || book.Metadata.Date != "2024" {
		t.Fatalf("unexpected metadata: %+v", book.Metadata)
	}
	if !book.Metadata.IsDefaultCover || book.Metadata.CoverType != "image/svg+xml" {
		t.Fatalf("expected default SVG cover fallback, got default=%v type=%q", book.Metadata.IsDefaultCover, book.Metadata.CoverType)
	}
	if len(book.Chapters) != 2 {
		t.Fatalf("expected 2 chapters (main + notes), got %d", len(book.Chapters))
	}
	ch0 := book.Chapters[0].Content
	for _, want := range []string{"<h1>Verse Section</h1>", "fb2-epigraph", "Wise motto", "Sage", "fb2-poem", "fb2-verse", "Line one", "fb2-empty-line", "<table", "<th>Col</th>", `href="section:1#n_1"`} {
		if !strings.Contains(ch0, want) {
			t.Fatalf("missing %q in FB2 chapter HTML: %s", want, ch0)
		}
	}
	if count := strings.Count(ch0, "fb2-empty-line"); count != 1 {
		t.Fatalf("expected consecutive empty-line elements collapsed to 1, got %d", count)
	}
	if !strings.Contains(book.Chapters[1].Content, "Footnote details.") {
		t.Fatalf("missing notes body content: %s", book.Chapters[1].Content)
	}
}
