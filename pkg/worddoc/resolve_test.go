package worddoc

import (
	"strings"
	"testing"
)

func TestStyleCascadeBasedOnAndToggleOff(t *testing.T) {
	doc := NewDocument(FormatDOCX)
	sz12 := 12.0
	sz16 := 16.0
	doc.Defaults.Char = CharProps{
		FontFamily: "Calibri",
		FontSizePt: &sz12,
	}
	doc.Defaults.BodyFontSizePt = 12.0

	// Normal inherits docDefaults, sets justify
	doc.AddStyle(&Style{
		ID:        "Normal",
		Name:      "Normal",
		Type:      "paragraph",
		IsDefault: true,
		Para:      ParaProps{Align: AlignJustify},
	})
	// CustomHeading inherits Normal, bold + Heading 1 via structural OutlineLevel
	ol0 := 0
	doc.AddStyle(&Style{
		ID:      "CustomH1",
		Name:    "Tiêu đề 1",
		Type:    "paragraph",
		BasedOn: "Normal",
		Para:    ParaProps{Align: AlignCenter, OutlineLevel: &ol0},
		Char:    CharProps{Bold: TriTrue, FontSizePt: &sz16},
	})
	// Direct override turns bold OFF and restores left align
	p := &Paragraph{
		Props: ParaProps{StyleID: "CustomH1", Align: AlignLeft},
		Runs: []Run{
			{Text: "Normal weight heading run", Props: CharProps{Bold: TriFalse}},
			{Text: " Inherited bold run"},
		},
	}
	rp := ResolveParagraph(doc, p)
	if rp.HeadingLevel != 1 {
		t.Fatalf("HeadingLevel = %d, want 1", rp.HeadingLevel)
	}
	if rp.Para.Align != AlignLeft {
		t.Fatalf("Align = %v, want AlignLeft", rp.Para.Align)
	}
	r0 := ResolveRun(doc, rp.BaseChar, &p.Runs[0])
	if r0.Bold {
		t.Fatalf("expected Bold=false when run explicitly sets TriFalse over bold style")
	}
	r1 := ResolveRun(doc, rp.BaseChar, &p.Runs[1])
	if !r1.Bold {
		t.Fatalf("expected Bold=true inherited from style chain")
	}
	if r1.FontFamily != "Calibri" {
		t.Fatalf("FontFamily = %q, want Calibri inherited from docDefaults", r1.FontFamily)
	}
}

func TestStyleCascadeCycleProtectionAndOutlineOverride(t *testing.T) {
	doc := NewDocument(FormatDOCX)
	ol0 := 0
	ol9 := 9
	doc.AddStyle(&Style{ID: "A", BasedOn: "B", Type: "paragraph", Para: ParaProps{OutlineLevel: &ol0}})
	doc.AddStyle(&Style{ID: "B", BasedOn: "A", Type: "paragraph"})

	pCycle := &Paragraph{Props: ParaProps{StyleID: "A"}, Runs: []Run{{Text: "Cycle heading"}}}
	if rp := ResolveParagraph(doc, pCycle); rp.HeadingLevel != 1 {
		t.Fatalf("cycle HeadingLevel = %d, want 1", rp.HeadingLevel)
	}

	// Direct outlineLvl = 9 explicitly downgrades heading style back to body text
	pBody := &Paragraph{Props: ParaProps{StyleID: "A", OutlineLevel: &ol9}, Runs: []Run{{Text: "Body override"}}}
	if rp := ResolveParagraph(doc, pBody); rp.HeadingLevel != 0 {
		t.Fatalf("outlineLvl=9 HeadingLevel = %d, want 0", rp.HeadingLevel)
	}

	// TOC styles (role="toc" or InTOC field/SDT) must NEVER become headings or section splits
	doc.AddStyle(&Style{ID: "TOC1", Name: "toc 1", Type: "paragraph", Para: ParaProps{OutlineLevel: &ol0, HeadingRole: "toc"}})
	pTOC := &Paragraph{Props: ParaProps{StyleID: "TOC1"}, Runs: []Run{{Text: "1. Introduction\t5"}}}
	if rp := ResolveParagraph(doc, pTOC); rp.HeadingLevel != 0 {
		t.Fatalf("TOC HeadingLevel = %d, want 0", rp.HeadingLevel)
	}
	pTOCField := &Paragraph{InTOC: true, Props: ParaProps{StyleID: "A"}, Runs: []Run{{Text: "Chapter One\t3"}}}
	if rp := ResolveParagraph(doc, pTOCField); rp.HeadingLevel != 0 {
		t.Fatalf("InTOC HeadingLevel = %d, want 0", rp.HeadingLevel)
	}
}

func TestMultiLevelListFormattingAndSectionSplit(t *testing.T) {
	doc := NewDocument(FormatDOCX)
	doc.Numbering.Abstracts[1] = &AbstractNum{
		ID: 1,
		Levels: map[int]*NumLevel{
			0: {Level: 0, Start: 1, Format: "upperRoman", LevelText: "%1."},
			1: {Level: 1, Start: 1, Format: "lowerLetter", LevelText: "%1.%2)"},
		},
	}
	doc.Numbering.Nums[10] = &NumInstance{
		NumID:          10,
		AbstractNumID:  1,
		StartOverrides: map[int]int{},
	}

	n10 := 10
	l0, l1 := 0, 1
	ol0 := 0
	doc.Blocks = []Block{
		NewParaBlock(&Paragraph{Props: ParaProps{OutlineLevel: &ol0, NumID: &n10, NumLevel: &l0}, Runs: []Run{{Text: "Part One"}}}),
		NewParaBlock(&Paragraph{Props: ParaProps{NumID: &n10, NumLevel: &l1}, Runs: []Run{{Text: "Sub item A"}}}),
		NewParaBlock(&Paragraph{Props: ParaProps{NumID: &n10, NumLevel: &l1}, Runs: []Run{{Text: "Sub item B"}}}),
		NewParaBlock(&Paragraph{Props: ParaProps{OutlineLevel: &ol0, NumID: &n10, NumLevel: &l0}, Runs: []Run{{Text: "Part Two"}}}),
		NewParaBlock(&Paragraph{Runs: []Run{{Text: "Final paragraph"}}}),
	}

	secs := doc.ExtractSections(RenderOptions{})
	if len(secs) != 2 {
		t.Fatalf("len(sections) = %d, want 2", len(secs))
	}
	if !strings.HasPrefix(secs[0].Title, "I. Part One") {
		t.Fatalf("section[0].Title = %q, want prefix 'I. Part One'", secs[0].Title)
	}
	if !strings.HasPrefix(secs[1].Title, "II. Part Two") {
		t.Fatalf("section[1].Title = %q, want prefix 'II. Part Two'", secs[1].Title)
	}
	if !strings.Contains(secs[0].HTML, `<ol type="a">`) || !strings.Contains(secs[0].HTML, `<li>Sub item A</li>`) {
		t.Fatalf("expected nested ordered list HTML in section 0, got %s", secs[0].HTML)
	}
}

func TestAutoDetectParseBytes(t *testing.T) {
	if _, err := ParseBytes([]byte(`{\rtf1\ansi Auto RTF}`), ""); err != nil {
		t.Fatalf("ParseBytes RTF: %v", err)
	}
	fodt := `<?xml version="1.0" encoding="UTF-8"?><office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:text><text:p>Auto FODT</text:p></office:text></office:body></office:document>`
	if _, err := ParseBytes([]byte(fodt), ""); err != nil {
		t.Fatalf("ParseBytes FODT: %v", err)
	}
}

func TestCSSFontFallbackNearBlackAndSafeIndents(t *testing.T) {
	if got := formatCSSFontFamily("Open Sans;Arial"); got != `'Open Sans', 'Arial', sans-serif` {
		t.Fatalf("formatCSSFontFamily = %q", got)
	}
	if got := formatCSSFontFamily("Courier New"); got != `'Courier New', monospace` {
		t.Fatalf("formatCSSFontFamily mono = %q", got)
	}

	doc := NewDocument(FormatDOCX)
	neg := -24.0
	ol0 := 0
	doc.Blocks = []Block{
		NewParaBlock(&Paragraph{Props: ParaProps{Align: AlignCenter, FirstLinePt: &neg}, Runs: []Run{{Text: "Centered Cover"}}}),
		NewParaBlock(&Paragraph{Props: ParaProps{OutlineLevel: &ol0, FirstLinePt: &neg}, Runs: []Run{{Text: "Heading"}}}),
		NewParaBlock(&Paragraph{Props: ParaProps{FirstLinePt: &neg}, Runs: []Run{{Text: "Near-black body", Props: CharProps{ColorHex: "00000A"}}}}),
	}
	html := doc.RenderHTML(RenderOptions{})
	if strings.Contains(html, "#00000A") {
		t.Fatalf("near-black #00000A should be stripped for dark mode compatibility: %s", html)
	}
	if strings.Contains(html, `<p align="center" style="text-indent: -`) || strings.Contains(html, `<h1 style="text-indent: -`) {
		t.Fatalf("negative text-indent must not apply to centered paragraph or heading: %s", html)
	}
	if !strings.Contains(html, `margin-left: 2.18em; text-indent: -2.18em`) {
		t.Fatalf("expected hanging indent paragraph to ensure margin-left >= -text-indent: %s", html)
	}
}

func TestHTMLSanitizationAndXSSPrevention(t *testing.T) {
	// 1. normalizeHexColor strictness + 3-digit shorthand
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"#a1b2c3", "A1B2C3"},
		{"#abc", "AABBCC"},
		{"auto", ""},
		{"FF0000; background-image: url(https://evil)", ""},
		{`red" onload="alert(1)`, ""},
		{"12345", ""},
	} {
		if got := normalizeHexColor(tc.in); got != tc.want {
			t.Fatalf("normalizeHexColor(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// 2. safeHref whitelist & control character smuggling defense
	allowedLinks := []string{
		"https://example.com/a?x=1",
		"http://example.org",
		"HTTPS://EXAMPLE.COM",
		"mailto:user@example.com",
		"mailto:?to=user@example.com",
		"#section-1",
	}
	for _, u := range allowedLinks {
		if !safeHref(u) {
			t.Fatalf("expected safeHref(%q) == true", u)
		}
	}
	blockedLinks := []string{
		"",
		"   ",
		"#",
		"javascript:alert(1)",
		"java\tscript:alert(1)",
		"java\nscript:alert(1)",
		"java\rscript:alert(1)",
		"vbscript:msgbox(1)",
		"data:text/html,<script>alert(1)</script>",
		"file:///etc/passwd",
		"//evil.com/path",
		`\\server\share`,
		"https://",
		"https:///path",
		"mailto:",
	}
	for _, u := range blockedLinks {
		if safeHref(u) {
			t.Fatalf("expected safeHref(%q) == false", u)
		}
	}

	// 3. RenderHTML strips injected CSS/attrs in ColorHex, HighlightHex, ShadingHex, TableCell.VAlign, FontFamily, and unsafe links
	doc := NewDocument(FormatDOCX)
	doc.Blocks = []Block{
		NewParaBlock(&Paragraph{
			Props: ParaProps{ShadingHex: `FFF" onclick="alert(1)`},
			Runs: []Run{
				{
					Text: "styled",
					Props: CharProps{
						ColorHex:     "123456;background:url(x)",
						HighlightHex: "red;expression(alert(1))",
						FontFamily:   "Arial\\';content:url(x)",
					},
					Hyperlink: "java\tscript:alert(1)",
				},
				{
					Text:      "safe",
					Hyperlink: "https://example.com",
				},
			},
		}),
		NewTableBlock(&Table{
			Rows: []TableRow{{
				Cells: []TableCell{{
					VAlign: `top" onmouseover="alert(1)`,
					Blocks: []Block{NewParaBlock(&Paragraph{Runs: []Run{{Text: "cell"}}})},
				}},
			}},
		}),
	}
	html := doc.RenderHTML(RenderOptions{})
	for _, forbidden := range []string{"onclick", "onmouseover", "expression(", "url(", "javascript", "java\tscript"} {
		if strings.Contains(strings.ToLower(html), forbidden) {
			t.Fatalf("rendered HTML leaked unsafe token %q: %s", forbidden, html)
		}
	}
	if !strings.Contains(html, `<a href="https://example.com">safe</a>`) {
		t.Fatalf("expected safe hyperlink preserved, got: %s", html)
	}
}

func TestWordLayoutFidelityRulesTabsHeadingsAndLargeIndents(t *testing.T) {
	// 1. Anchored horizontal rule in centered paragraph must never sit inside <p> (which auto-closes <p> in HTML5).
	docxBytes := buildTestZIP(map[string]string{
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">
  <w:body>
    <w:p>
      <w:pPr><w:jc w:val="center"/></w:pPr>
      <w:r>
        <w:drawing>
          <wp:anchor><wp:positionV relativeFrom="paragraph"><wp:posOffset>209550</wp:posOffset></wp:positionV><wp:extent cx="1763395" cy="0"/><a:graphic><a:graphicData><wps:wsp><wps:spPr><a:prstGeom prst="line"/></wps:spPr></wps:wsp></a:graphicData></a:graphic></wp:anchor>
        </w:drawing>
      </w:r>
      <w:r><w:t>TRƯỜNG ĐẠI HỌC THĂNG LONG</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr>
        <w:tabs><w:tab w:val="left" w:pos="1276"/><w:tab w:val="left" w:pos="5103"/></w:tabs>
      </w:pPr>
      <w:r><w:tab/><w:t>GIẢNG VIÊN HƯỚNG DẪN: </w:t></w:r>
      <w:r><w:tab/><w:t>ThS. NGÔ MẠNH CƯỜNG</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:ind w:left="7200"/><w:jc w:val="left"/></w:pPr>
      <w:r><w:t>SINH VIÊN</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:pStyle w:val="u1"/></w:pPr>
      <w:r><w:t>GIỚI THIỆU</w:t></w:r>
    </w:p>
    <w:sectPr><w:pgSz w:w="11907" w:h="16840"/><w:pgMar w:left="1701" w:right="851"/></w:sectPr>
  </w:body>
</w:document>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="u1">
    <w:name w:val="heading 1"/>
    <w:pPr><w:numPr><w:numId w:val="2"/></w:numPr><w:ind w:left="1699" w:hanging="1699"/><w:outlineLvl w:val="0"/></w:pPr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="2">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:pStyle w:val="u1"/><w:lvlText w:val="CHƯƠNG %1."/><w:pPr><w:ind w:left="3051" w:hanging="1701"/></w:pPr></w:lvl>
  </w:abstractNum>
  <w:num w:numId="2"><w:abstractNumId w:val="2"/></w:num>
</w:numbering>`,
	})

	doc, err := ParseDOCXBytes(docxBytes)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	rendered := doc.RenderHTML(RenderOptions{})

	if !strings.Contains(rendered, `<p align="center">TRƯỜNG ĐẠI HỌC THĂNG LONG</p><hr `) {
		t.Fatalf("expected <hr> placed cleanly after centered paragraph instead of inside <p>: %s", rendered)
	}
	if !strings.Contains(rendered, `worddoc-tab-row`) || !strings.Contains(rendered, `worddoc-tab-cell`) {
		t.Fatalf("expected tabbed line to render with aligned tab columns: %s", rendered)
	}
	if strings.Contains(rendered, `margin-left: 12.00em`) || !strings.Contains(rendered, `margin-left: 72.00%`) {
		t.Fatalf("expected large 7200-twip signature indent to scale proportionally instead of clamping at 12em: %s", rendered)
	}
	if !strings.Contains(rendered, `<h1>CHƯƠNG 1. GIỚI THIỆU</h1>`) {
		t.Fatalf("expected styled heading with equal left==hanging to render flush left without margin-left: %s", rendered)
	}
}

func TestWordOOXMLFontSlotIsolation(t *testing.T) {
	docxBytes := buildTestZIP(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
  <Override PartName="/word/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
</Relationships>`,
		"word/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Office">
  <a:themeElements>
    <a:fontScheme name="Office">
      <a:majorFont><a:latin typeface="Calibri Light"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>
      <a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont>
    </a:fontScheme>
  </a:themeElements>
</a:theme>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:asciiTheme="minorHAnsi"/><w:sz w:val="22"/></w:rPr></w:rPrDefault></w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Binhthng">
    <w:name w:val="Normal"/>
    <w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="26"/></w:rPr>
  </w:style>
  <w:style w:type="paragraph" w:customStyle="1" w:styleId="DoanVB">
    <w:name w:val="DoanVB"/>
    <w:basedOn w:val="Binhthng"/>
    <w:rPr><w:rFonts w:cs="Arial"/></w:rPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="u1">
    <w:name w:val="heading 1"/>
    <w:basedOn w:val="Binhthng"/>
    <w:rPr><w:rFonts w:eastAsiaTheme="majorEastAsia" w:cstheme="majorBidi"/><w:b/></w:rPr>
  </w:style>
</w:styles>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="u1"/></w:pPr><w:r><w:t>CHƯƠNG 1. GIỚI THIỆU</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="DoanVB"/></w:pPr><w:r><w:t>Đoạn văn tiếng Việt chuẩn.</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="DoanVB"/></w:pPr><w:r><w:rPr><w:rtl/></w:rPr><w:t>مرحبا</w:t></w:r></w:p>
  </w:body>
</w:document>`,
	})

	doc, err := ParseDOCXBytes(docxBytes)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	dto := doc.ToRenderDTO("/api/v1/reader/b1/asset", "f1")
	if dto.Page.BodyFamily != "'Times New Roman', serif" {
		t.Fatalf("BodyFamily = %q, want %q", dto.Page.BodyFamily, "'Times New Roman', serif")
	}
	for _, s := range dto.Sections {
		for _, blk := range s.Blocks {
			if blk.Paragraph == nil {
				continue
			}
			for _, r := range blk.Paragraph.Runs {
				if strings.Contains(r.Text, "CHƯƠNG 1") || strings.Contains(r.Text, "Đoạn văn") {
					if r.FontFamily != "" {
						t.Fatalf("Latin/Vietnamese run %q got FontFamily=%q, want inherit Times New Roman", r.Text, r.FontFamily)
					}
				}
				if strings.Contains(r.Text, "مرحبا") && r.FontFamily != "'Arial', sans-serif" {
					t.Fatalf("RTL complex-script run %q got FontFamily=%q, want 'Arial', sans-serif", r.Text, r.FontFamily)
				}
			}
		}
	}
}
