package worddoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWordParity_DOCXStylesHiddenTOCBookmarksMathAndLists(t *testing.T) {
	raw := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="Normal" w:default="1">
    <w:rPr><w:sz w:val="22"/></w:rPr>
  </w:style>
  <w:style w:type="table" w:styleId="FancyGrid">
    <w:rPr><w:color w:val="111111"/></w:rPr>
    <w:tblStylePr w:type="firstRow">
      <w:rPr><w:b/><w:color w:val="FFFFFF"/></w:rPr>
      <w:tcPr><w:shd w:fill="1F4E79"/><w:vAlign w:val="center"/></w:tcPr>
    </w:tblStylePr>
    <w:tblStylePr w:type="band1Horz">
      <w:tcPr><w:shd w:fill="EEF4FA"/></w:tcPr>
    </w:tblStylePr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="10">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="upperRoman"/><w:lvlText w:val="%1."/></w:lvl>
    <w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:isLgl/><w:lvlRestart w:val="0"/><w:lvlText w:val="%1.%2"/></w:lvl>
  </w:abstractNum>
  <w:num w:numId="5">
    <w:abstractNumId w:val="10"/>
    <w:lvlOverride w:ilvl="0"><w:lvl w:ilvl="0"><w:start w:val="4"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1)"/></w:lvl></w:lvlOverride>
  </w:num>
</w:numbering>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"
  xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">
  <w:body>
    <w:p>
      <w:pPr><w:pPrChange w:id="1"><w:pPr><w:jc w:val="right"/></w:pPr></w:pPrChange></w:pPr>
      <w:r><w:t>1. Intro</w:t></w:r>
      <w:r><w:rPr><w:webHidden/></w:rPr><w:tab/></w:r>
      <w:r><w:rPr><w:webHidden/></w:rPr><w:t>12</w:t></w:r>
    </w:p>
    <w:bookmarkStart w:id="1" w:name="_Toc999"/>
    <w:p>
      <w:r><w:t>Section Target </w:t></w:r>
      <m:oMath><m:f><m:num><m:r><m:t>a+b</m:t></m:r></m:num><m:den><m:r><m:t>c</m:t></m:r></m:den></m:f></m:oMath>
    </w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>ItemA</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>Sub1</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>ItemB</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>Sub2Cont</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblStyle w:val="FancyGrid"/><w:tblLook w:val="04A0" w:firstRow="1" w:noHBand="0"/></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/><w:cnfStyle w:val="100000000000"/></w:trPr>
        <w:tc><w:p><w:r><w:t>Head</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr><w:trPr><w:cnfStyle w:val="000000100000"/></w:trPr>
        <w:tc><w:p><w:r><w:t>Body</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`,
	})
	doc, err := ParseDOCXBytes(raw)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	// tblStylePr must NOT pollute FancyGrid base Para/Char
	fg := doc.Styles["FancyGrid"]
	if fg == nil || fg.Char.ColorHex != "111111" || fg.Char.Bold.IsTrue() {
		t.Fatalf("tblStylePr polluted base FancyGrid style: %+v", fg)
	}
	if fg.TableStyleParts["firstRow"] == nil || fg.TableStyleParts["firstRow"].CellShading != "1F4E79" {
		t.Fatalf("missing firstRow TableStylePart: %+v", fg.TableStyleParts)
	}

	html := doc.RenderHTML(RenderOptions{})
	if strings.Contains(html, "—") || strings.Contains(html, "\t") {
		t.Fatalf("webHidden tab leaked into HTML: %s", html)
	}
	if strings.Contains(html, `align="right"`) {
		t.Fatalf("pPrChange old alignment leaked into HTML: %s", html)
	}
	if !strings.Contains(html, `id="_Toc999"`) {
		t.Fatalf("expected bookmark anchor id=_Toc999 in HTML: %s", html)
	}
	if !strings.Contains(html, `a+b/c`) {
		t.Fatalf("expected structured OMML fraction a+b/c in HTML: %s", html)
	}
	if !strings.Contains(html, `background-color: #1F4E79`) || !strings.Contains(html, `color: #FFFFFF`) || !strings.Contains(html, `background-color: #EEF4FA`) {
		t.Fatalf("expected full table style cascade CSS in HTML: %s", html)
	}

	// Verify lvlOverride + lvlRestart=0 + ordinal + BulletRune
	resolved := doc.resolveTopBlocks()
	var markers []string
	for _, rb := range resolved {
		if rb.para.IsListItem {
			markers = append(markers, rb.para.ListMarker)
		}
	}
	if len(markers) != 4 || markers[0] != "4)" || markers[1] != "4.1" || markers[2] != "5)" || markers[3] != "5.2" {
		t.Fatalf("unexpected lvlOverride+lvlRestart=0 list markers: %v", markers)
	}
	if FormatCounter("ordinal", 1) != "1st" || FormatCounter("ordinal", 12) != "12th" || FormatCounter("ordinal", 23) != "23rd" {
		t.Fatalf("ordinal counter mismatch")
	}
	if BulletRune(0xF02B) != '+' || BulletRune(0xF02D) != '–' {
		t.Fatalf("BulletRune F02B/F02D mismatch")
	}
	if h := parseFieldHyperlinkTarget(`HYPERLINK "https://example.org" \l "sec2"`); h != "https://example.org#sec2" {
		t.Fatalf("hyperlink url+anchor mismatch: %q", h)
	}
}

func TestWordParity_ODTRTFAndDocBinary(t *testing.T) {
	// Flat ODT: binary-data image, svg:desc alt text, text-position percentages, annotation skip, table cell valign/bg, num-prefix/suffix
	fodt := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0">
  <office:automatic-styles>
    <style:style style:name="SupSt" style:family="text"><style:text-properties style:text-position="33% 58%"/></style:style>
    <style:style style:name="CellSt" style:family="table-cell"><style:table-cell-properties fo:background-color="#DCE6F1" style:vertical-align="middle"/></style:style>
  </office:automatic-styles>
  <office:body><office:text>
    <text:bookmark-start text:name="bm1"/>
    <text:p>Base<text:span text:style-name="SupSt">2</text:span><office:annotation><text:p>SecretNote</text:p></office:annotation></text:p>
    <text:p><draw:frame><draw:image><office:binary-data>iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=</office:binary-data></draw:image><svg:desc>DotAlt</svg:desc></draw:frame></text:p>
    <table:table><table:table-row><table:table-cell table:style-name="CellSt"><text:p>Cell</text:p></table:table-cell></table:table-row></table:table>
  </office:text></office:body>
</office:document>`
	odtDoc, err := ParseODTBytes([]byte(fodt))
	if err != nil {
		t.Fatalf("ParseODTBytes fodt: %v", err)
	}
	odtHTML := odtDoc.RenderHTML(RenderOptions{})
	if strings.Contains(odtHTML, "SecretNote") {
		t.Fatalf("office:annotation text leaked into HTML: %s", odtHTML)
	}
	if !strings.Contains(odtHTML, "<sup>2</sup>") || !strings.Contains(odtHTML, `alt="DotAlt"`) || !strings.Contains(odtHTML, "vertical-align: middle") {
		t.Fatalf("expected fodt sup + alt + middle valign in HTML: %s", odtHTML)
	}
	if len(odtDoc.Images) != 1 {
		t.Fatalf("expected 1 base64 image decoded from fodt, got %d", len(odtDoc.Images))
	}

	// RTF UTF-8 multi-byte hex batching & paragraph controls & trailing trowd preservation
	rtfSrc := `{\rtf1\ansi\ansicpg65001\deff0{\*\listtable{\list\listtemplateid1{\listlevel\levelnfc23\levelstartat1{\leveltext\'01\u8226?;}{\levelnumbers;}\fi-360\li720}\listid1}}{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}\pard\pagebb\brdrl\'e2\'82\'ac Quote\par\trowd\intbl\cellx2000 RowVal\cell\trowd\row}`
	rtfDoc, err := ParseRTFBytes([]byte(rtfSrc))
	if err != nil {
		t.Fatalf("ParseRTFBytes: %v", err)
	}
	rtfHTML := rtfDoc.RenderHTML(RenderOptions{})
	if !strings.Contains(rtfHTML, "€") || !strings.Contains(rtfHTML, "blockquote") || !strings.Contains(rtfHTML, "RowVal") {
		t.Fatalf("expected UTF-8 hex euro, brdrl blockquote, and preserved RowVal across trailing trowd, got: %s", rtfHTML)
	}

	// DOC binary: zero-alloc CP1252 lookup & sprmTDefTbl TC80 horizontal+vertical merges
	if decodeCP1252Byte(0x80) != '€' || decodeCP1252Byte(0x97) != '—' || decodeCP1252Byte(0xE9) != 'é' {
		t.Fatalf("CP1252 table mismatch")
	}
	// Construct sprmTDefTbl for 2 cols: col0 fFirstMerged (0x0001) + fVertRestart (0x0040), col1 fMerged (0x0002)
	op := make([]byte, 3+6+40)
	op[0] = byte(len(op) - 1)
	op[2] = 2 // itcMac
	// col0 TC80 at offset 9:
	op[9] = 0x41
	// col1 TC80 at offset 29:
	op[29] = 0x02
	grp := append([]byte{0x08, 0xD6}, op...)
	rm := decodeDocRowMeta(grp)
	if len(rm.merges) != 1 || rm.merges[0] != [2]uint8{0, 2} || rm.vmerge[0] != "restart" {
		t.Fatalf("expected sprmTDefTbl merge [0,2] & vmerge restart, got merges=%v vmerge=%v", rm.merges, rm.vmerge)
	}
}

func TestWordParity_WorkspaceSampleDOCXSmoke(t *testing.T) {
	sample := filepath.Join("..", "..", "data", "books", "01a23252-0e1c-70f9-ac85-adef54184508", "KLTN_A44519_DoDuyKhanh_XayDungHeThonAIAgentHoTroTuVanHocVuVaToiUuHoaLoTrinhHocTa.docx")
	if _, err := os.Stat(sample); os.IsNotExist(err) {
		t.Skip("workspace sample docx not present")
	}
	doc, err := Open(sample)
	if err != nil {
		t.Fatalf("Open sample docx: %v", err)
	}
	html := doc.RenderHTML(RenderOptions{})
	if len(html) == 0 {
		t.Fatalf("expected non-empty HTML for sample docx")
	}
	// Previously <w:webHidden/><w:tab/> inside TOC entries emitted phantom " — " right next to hidden page numbers
	if strings.Contains(html, "worddoc-toc") && strings.Contains(html, " — </a>") {
		t.Fatalf("hidden webHidden tab still emitting phantom ' — ' inside TOC links")
	}
}

func TestWordParity_Phase2_HeadingsFallbackRenderODTAndRTF(t *testing.T) {
	// 1. DOCX built-in "heading 2" OutlineLevel derivation, TOC Heading alias, and undefined StyleID fallback to Normal
	raw := buildTestZIP(map[string]string{
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="Normal" w:default="1"><w:rPr><w:color w:val="123456"/></w:rPr></w:style>
  <w:style w:type="paragraph" w:styleId="H2"><w:name w:val="heading 2"/></w:style>
  <w:style w:type="paragraph" w:styleId="TOCHdr"><w:name w:val="TOC Heading"/></w:style>
</w:styles>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
  <w:p><w:pPr><w:pStyle w:val="H2"/></w:pPr><w:r><w:t>Section Two</w:t></w:r></w:p>
  <w:p><w:pPr><w:pStyle w:val="TOCHdr"/></w:pPr><w:r><w:t>Contents</w:t></w:r></w:p>
  <w:p><w:pPr><w:pStyle w:val="UnknownStyle"/></w:pPr><w:r><w:t>FallbackText</w:t></w:r></w:p>
</w:body></w:document>`,
	})
	doc, err := ParseBytes(raw, "phase2.docx")
	if err != nil {
		t.Fatalf("ParseBytes docx: %v", err)
	}
	rpH2 := ResolveParagraph(doc, doc.Blocks[0].Paragraph)
	if rpH2.HeadingLevel != 2 {
		t.Fatalf("expected heading 2 derived OutlineLevel -> HeadingLevel=2, got %+v", rpH2)
	}
	rpTOC := ResolveParagraph(doc, doc.Blocks[1].Paragraph)
	if rpTOC.HeadingLevel != 0 || rpTOC.Para.HeadingRole != "toc" {
		t.Fatalf("expected TOC Heading role=toc, HeadingLevel=0, got %+v", rpTOC)
	}
	rpFB := ResolveParagraph(doc, doc.Blocks[2].Paragraph)
	if rpFB.BaseChar.ColorHex != "123456" {
		t.Fatalf("expected undefined StyleID to inherit Normal color #123456, got %+v", rpFB.BaseChar)
	}

	// 2. Render: line-height, IsRule <hr />, Tab <span white-space:pre>, explicit #FFFFFF cell bg
	doc.Blocks = append(doc.Blocks,
		NewParaBlock(&Paragraph{
			Props: ParaProps{LineSpacingMult: floatPtr(1.5)},
			Runs:  []Run{{IsTab: true}, {Text: "AfterTab"}, {IsRule: true}},
		}),
		NewTableBlock(&Table{Rows: []TableRow{{Cells: []TableCell{{ColSpan: 1, ShadingHex: "FFFFFF", Blocks: []Block{NewParaBlock(&Paragraph{Runs: []Run{{Text: "WhiteCell"}}})}}}}}}),
	)
	htmlOut := doc.RenderHTML(RenderOptions{})
	for _, want := range []string{"line-height: 1.50", `<hr />`, `white-space:pre`, `background-color: #FFFFFF`} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("expected %q in rendered HTML: %s", want, htmlOut)
		}
	}

	// 3. ODT horizontal covered-table-cell must not add duplicate cells
	fodt := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:text>
    <table:table>
      <table:table-row>
        <table:table-cell table:number-columns-spanned="2"><text:p>MergedAB</text:p></table:table-cell>
        <table:covered-table-cell/>
        <table:table-cell><text:p>ColC</text:p></table:table-cell>
      </table:table-row>
    </table:table>
  </office:text></office:body>
</office:document>`
	odtDoc, err := ParseBytes([]byte(fodt), "span.fodt")
	if err != nil {
		t.Fatalf("ParseBytes fodt: %v", err)
	}
	tbl := odtDoc.Blocks[0].Table
	if tbl == nil || len(tbl.Rows) != 1 || len(tbl.Rows[0].Cells) != 2 || tbl.Rows[0].Cells[0].ColSpan != 2 {
		t.Fatalf("expected 2 cells (colspan=2 + ColC), got %+v", tbl)
	}

	// 4. RTF: \_, \-, \ , \sl/\slmult, \clvertalb, \leveltext placeholders
	rtfSrc := `{\rtf1\ansi\ansicpg1252\pard\sl360\slmult1 Non\_Break\-Soft\ Space\par\trowd\clvertalb\cellx2000\intbl BottomCell\cell\row}`
	rtfDoc, err := ParseBytes([]byte(rtfSrc), "phase2.rtf")
	if err != nil {
		t.Fatalf("ParseBytes rtf: %v", err)
	}
	p0 := rtfDoc.Blocks[0].Paragraph
	if p0.Props.LineSpacingMult == nil || *p0.Props.LineSpacingMult != 1.5 {
		t.Fatalf("expected \\sl360\\slmult1 -> 1.5, got %+v", p0.Props.LineSpacingMult)
	}
	txt := p0.Runs[0].Text
	if txt != "Non\u2011Break\u00ADSoft\u00A0Space" {
		t.Fatalf("unexpected RTF special escapes: %q", txt)
	}
	rtfTbl := rtfDoc.Blocks[1].Table
	if rtfTbl == nil || rtfTbl.Rows[0].Cells[0].VAlign != "bottom" {
		t.Fatalf("expected \\clvertalb VAlign='bottom', got %+v", rtfTbl)
	}
}
