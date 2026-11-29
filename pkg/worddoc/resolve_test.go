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
