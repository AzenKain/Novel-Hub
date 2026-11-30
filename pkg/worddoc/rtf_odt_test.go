package worddoc

import (
	"strings"
	"testing"
)

func TestRTFRichStylesVietnameseCodepageTablesAndHyperlinks(t *testing.T) {
	// Vietnamese CP1258 + stylesheet heading + center/justify alignment + table + hyperlink + ignorable destination
	rtfDoc := `{\rtf1\ansi\ansicpg1258\deff0
{\fonttbl{\f0\fcharset163 Times New Roman;}{\f1 Arial;}}
{\colortbl;\red255\green0\blue0;\red0\green128\blue0;}
{\stylesheet{\s0 Normal;}{\s1\sbasedon0\outlinelevel0\b\qc Heading 1;}{\s2\outlinelevel1 Heading 2;}}
{\info{\title B\u225?o C\u225?o RTF}{\author Tester}{\keywords go,rtf}}
{\*\generator Ignore Me Generator 1.0}
\pard\s1 Ch\u432?\u417?ng M\u7897?t\par
\pard\qj \u272?o\u7841?n v\u259?n ti\u7871?ng Vi\u7879?t: \cf1 \u273?\u7887?\cf0  v\u224? {\field{\*\fldinst HYPERLINK "https://novelhub.local"}{\fldrslt li\u234?n k\u7871?t}}.\par
\pard\s2 M\u7909?c Nh\u7887?\par
\trowd\trhdr\cellx2000\cellx4000\pard\intbl C\u7897?t 1\cell\pard\intbl C\u7897?t 2\cell\row
\trowd\cellx2000\cellx4000\pard\intbl D\u7919? li\u7879?u 1\cell\pard\intbl D\u7919? li\u7879?u 2\cell\row
}`
	doc, err := ParseRTFBytes([]byte(rtfDoc))
	if err != nil {
		t.Fatalf("ParseRTFBytes: %v", err)
	}
	if doc.Metadata.Title != "Báo Cáo RTF" || doc.Metadata.Author != "Tester" {
		t.Fatalf("metadata = %+v", doc.Metadata)
	}
	html := doc.RenderHTML(RenderOptions{})
	if strings.Contains(html, "Ignore Me Generator") {
		t.Fatalf("ignorable destination leaked into body: %s", html)
	}
	if !strings.Contains(html, `<h1 align="center">Chương Một</h1>`) {
		t.Fatalf("missing centered H1 from stylesheet: %s", html)
	}
	if !strings.Contains(html, `<p align="justify">`) {
		t.Fatalf("missing justify alignment: %s", html)
	}
	if !strings.Contains(html, `#FF0000`) {
		t.Fatalf("missing red color from colortbl: %s", html)
	}
	if !strings.Contains(html, `<a href="https://novelhub.local">liên kết</a>`) {
		t.Fatalf("missing hyperlink from field: %s", html)
	}
	if !strings.Contains(html, `<table class="novelhub-table"><thead><tr><th><p>Cột 1</p></th><th><p>Cột 2</p></th></tr></thead><tbody><tr><td><p>Dữ liệu 1</p></td><td><p>Dữ liệu 2</p></td></tr></tbody></table>`) {
		t.Fatalf("unexpected table HTML: %s", html)
	}
}

func TestODTStyleCascadeListsTablesFootnotesAndFODT(t *testing.T) {
	raw := buildTestZIP(map[string]string{
		"meta.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <office:meta><dc:title>ODT Rich</dc:title><dc:creator>Author ODT</dc:creator></office:meta>
</office:document-meta>`,
		"styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:styles>
    <style:default-style style:family="paragraph">
      <style:paragraph-properties fo:text-align="justify"/>
      <style:text-properties fo:font-size="12pt" fo:font-family="Liberation Serif"/>
    </style:default-style>
    <style:style style:name="Standard" style:family="paragraph"/>
    <style:style style:name="CenterQuote" style:family="paragraph" style:parent-style-name="Standard">
      <style:paragraph-properties fo:text-align="center" fo:border-left="1pt solid #000000"/>
    </style:style>
    <text:list-style style:name="L1">
      <text:list-level-style-number text:level="1" style:num-format="1" text:start-value="1"/>
    </text:list-style>
  </office:styles>
</office:document-styles>`,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0">
  <office:body>
    <office:text>
      <text:table-of-content><text:index-body><text:p>Table of Contents Entry</text:p></text:index-body></text:table-of-content>
      <text:h text:outline-level="1">Part I</text:h>
      <text:p text:style-name="Standard">Body justified<text:note text:id="fn1" text:note-class="footnote"><text:note-body><text:p>Note body</text:p></text:note-body></text:note>.</text:p>
      <text:p text:style-name="CenterQuote">Quoted line</text:p>
      <text:list text:style-name="L1"><text:list-item><text:p>First item</text:p></text:list-item></text:list>
      <text:h text:outline-level="1">Part II</text:h>
      <table:table><table:table-row><table:table-cell table:number-columns-spanned="2"><text:p>Span</text:p></table:table-cell><table:covered-table-cell/></table:table-row></table:table>
    </office:text>
  </office:body>
</office:document>`,
	})

	doc, err := ParseODTBytes(raw)
	if err != nil {
		t.Fatalf("ParseODTBytes: %v", err)
	}
	secs := doc.ExtractSections(RenderOptions{IncludeFootnotes: true})
	if len(secs) != 3 {
		t.Fatalf("len(sections) = %d, want 3", len(secs))
	}
	if !strings.Contains(secs[1].HTML, `align="justify"`) || !strings.Contains(secs[1].HTML, `Note body`) {
		t.Fatalf("unexpected ODT section 1 HTML: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[1].HTML, `<blockquote class="worddoc-blockquote" align="center">Quoted line</blockquote>`) {
		t.Fatalf("unexpected blockquote HTML: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[1].HTML, `<ol><li align="justify">First item</li></ol>`) {
		t.Fatalf("unexpected list HTML: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[2].HTML, `colspan="2"`) {
		t.Fatalf("expected colspan=2 in ODT table: %s", secs[2].HTML)
	}

	// Flat ODT (.fodt)
	fodt := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:text><text:h text:outline-level="2">Flat ODT H2</text:h></office:text></office:body>
</office:document>`
	docF, err := ParseODTBytes([]byte(fodt))
	if err != nil {
		t.Fatalf("FODT parse: %v", err)
	}
	if !strings.Contains(docF.RenderHTML(RenderOptions{}), "<h2>Flat ODT H2</h2>") {
		t.Fatalf("expected <h2> in FODT output: %s", docF.RenderHTML(RenderOptions{}))
	}
}

func TestRTFListtextFootnoteBinSkipAndODTNestedSpanFontFaceFilter(t *testing.T) {
	// RTF with {\listtext}, {\footnote}, and \bin4 payload containing bogus "{}\\" bytes
	rtfSrc := `{\rtf1\ansi\ansicpg1252
{\fonttbl{\f0 Arial;}}
{\*\listtable{\list\listtemplateid1{\listlevel\levelnfc23\levelstartat1{\leveltext\'01\u8226?;}\listid1}}}
{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}
\pard\ls1\ilvl0{\listtext\pard\plain \'95\tab}Clean bullet item\par
\pard Body with note{\footnote \chftn Note body text.} and {\bin4 {\}\}}after bin.\par
}`
	rdoc, err := ParseRTFBytes([]byte(rtfSrc))
	if err != nil {
		t.Fatalf("ParseRTFBytes: %v", err)
	}
	rhtml := rdoc.RenderHTML(RenderOptions{IncludeFootnotes: true})
	if strings.Contains(rhtml, "•<li>") || strings.Contains(rhtml, "<li>•") {
		t.Fatalf("listtext leaked bullet into li: %s", rhtml)
	}
	if !strings.Contains(rhtml, "<li>Clean bullet item</li>") {
		t.Fatalf("expected clean list item: %s", rhtml)
	}
	if !strings.Contains(rhtml, "Note body text.") || !strings.Contains(rhtml, "after bin.") {
		t.Fatalf("expected footnote & post-bin text: %s", rhtml)
	}

	// ODT with font-face-decls, nested <text:span>, ObjectReplacements SVM filter, and % font-size
	odtRaw := buildTestZIP(map[string]string{
		"styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0">
  <office:font-face-decls>
    <style:font-face style:name="CustomOpenSans1" svg:font-family="'Open Sans'"/>
  </office:font-face-decls>
  <office:styles>
    <style:style style:name="Standard" style:family="paragraph">
      <style:text-properties fo:font-size="12pt" style:font-name="CustomOpenSans1"/>
    </style:style>
    <style:style style:name="LinkStyle" style:family="text">
      <style:text-properties fo:color="#000080" style:text-underline-style="solid"/>
    </style:style>
    <style:style style:name="InnerFont" style:family="text">
      <style:text-properties fo:font-size="150%" style:font-name="CustomOpenSans1"/>
    </style:style>
  </office:styles>
</office:document-styles>`,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:xlink="http://www.w3.org/1999/xlink">
  <office:body><office:text>
    <text:p text:style-name="Standard"><text:a xlink:href="https://example.org"><text:span text:style-name="LinkStyle"><text:span text:style-name="InnerFont">Styled link</text:span></text:span></text:a></text:p>
    <text:p><draw:frame><draw:image xlink:href="./ObjectReplacements/Object 1"/></draw:frame><draw:frame><draw:image xlink:href="Pictures/ok.png"/></draw:frame></text:p>
  </office:text></office:body>
</office:document>`,
		"Pictures/ok.png": "png",
	})
	odoc, err := ParseODTBytes(odtRaw)
	if err != nil {
		t.Fatalf("ParseODTBytes: %v", err)
	}
	ohtml := odoc.RenderHTML(RenderOptions{})
	if !strings.Contains(ohtml, "<u>") || !strings.Contains(ohtml, "#000080") || !strings.Contains(ohtml, "1.50em") {
		t.Fatalf("nested span failed to compose LinkStyle + InnerFont: %s", ohtml)
	}
	if strings.Contains(ohtml, "ObjectReplacements") || !strings.Contains(ohtml, `Pictures/ok.png`) {
		t.Fatalf("expected ObjectReplacements SVM filtered and Pictures/ok.png kept: %s", ohtml)
	}
}

func TestRTFBinHugeParamNoOverflowPanic(t *testing.T) {
	// Malicious \bin9223372036854775807 previously overflowed signed int (p.pos + param < 0) and panicked.
	samples := []string{
		`{\rtf1\ansi{\pict\pngblip\bin9223372036854775807 payload}After\par}`,
		`{\rtf1\ansi\bin9223372036854775807 trailing text}`,
	}
	for _, rtfRaw := range samples {
		doc, err := ParseRTFBytes([]byte(rtfRaw))
		if err != nil {
			t.Fatalf("ParseRTFBytes unexpected err for %q: %v", rtfRaw, err)
		}
		if doc == nil {
			t.Fatalf("expected non-nil Document")
		}
	}
}
