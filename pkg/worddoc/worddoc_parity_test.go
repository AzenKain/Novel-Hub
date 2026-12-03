package worddoc

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"math/bits"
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

func TestWordParityLoop1_TrackedDelNestedTableAndMCRequires(t *testing.T) {
	// 1. MS-DOC sprmCFRMarkDel (0x0800) + isprm 0x41 marks deleted text cleanly while 0x0801 keeps inserts
	var delFlag, insFlag bool
	var cp CharProps
	applyCharSprmsWithDeleted([]byte{0x00, 0x08, 0x01}, &cp, nil, nil, nil, nil, &delFlag, nil)
	if !delFlag {
		t.Fatalf("expected sprmCFRMarkDel (0x0800) with 1 to mark deleted")
	}
	applyCharSprmsWithDeleted([]byte{0x01, 0x08, 0x01}, &cp, nil, nil, nil, nil, &insFlag, nil)
	if insFlag {
		t.Fatalf("expected sprmCFRMarkIns (0x0801) not to mark deleted")
	}
	delPiece := docPieceGrpprl(nil, 0x0100|(0x41<<1))
	if len(delPiece) != 3 || delPiece[0] != 0x00 || delPiece[1] != 0x08 || delPiece[2] != 0x01 {
		t.Fatalf("unexpected docPieceGrpprl for isprm 0x41: %x", delPiece)
	}

	// Build a minimal synthetic PieceTable + Word buffer verifying deleted run is omitted in output
	// Piece 0: "Keep " (0..5), Piece 1: "Gone" (5..9, prm isprm 0x41=1), Piece 2: "Stay\r" (9..14)
	wordBytes := []byte("Keep GoneStay\r")
	pt := &docPieceTable{
		pieces: []docPiece{
			{cpStart: 0, cpEnd: 5, byteOffset: 0, compressed: true},
			{cpStart: 5, cpEnd: 9, byteOffset: 5, compressed: true, prm: 0x0100 | (0x41 << 1)},
			{cpStart: 9, cpEnd: 14, byteOffset: 9, compressed: true},
		},
		totalCP: 14,
	}
	d := NewDocument(FormatDOC)
	d.Blocks = buildDocBlocks(d, wordBytes, pt, 0, 14, nil, nil, nil, nil, nil)
	if len(d.Blocks) != 1 || d.Blocks[0].Paragraph == nil {
		t.Fatalf("expected 1 paragraph block, got %+v", d.Blocks)
	}
	gotText := d.PlainText()
	if strings.Contains(gotText, "Gone") || !strings.Contains(gotText, "Keep Stay") {
		t.Fatalf("expected deleted piece omitted ('Keep Stay'), got %q", gotText)
	}

	// 2. DOCX mc:AlternateContent checks Requires attribute before picking Choice over Fallback
	mcZip := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">
  <w:body>
    <mc:AlternateContent>
      <mc:Choice Requires="extUnknown"><w:p><w:r><w:t>WrongChoice</w:t></w:r></w:p></mc:Choice>
      <mc:Fallback><w:p><w:r><w:t>FallbackBlock</w:t></w:r></w:p></mc:Fallback>
    </mc:AlternateContent>
    <w:p>
      <mc:AlternateContent>
        <mc:Choice Requires="extUnknown"><w:r><w:t>WrongInline</w:t></w:r></mc:Choice>
        <mc:Fallback><w:r><w:t>FallbackInline</w:t></w:r></mc:Fallback>
      </mc:AlternateContent>
    </w:p>
  </w:body>
</w:document>`,
	})
	docMC, err := ParseDOCXBytes(mcZip)
	if err != nil {
		t.Fatalf("ParseDOCXBytes mc Zip: %v", err)
	}
	mcTxt := docMC.PlainText()
	if strings.Contains(mcTxt, "WrongChoice") || strings.Contains(mcTxt, "WrongInline") ||
		!strings.Contains(mcTxt, "FallbackBlock") || !strings.Contains(mcTxt, "FallbackInline") {
		t.Fatalf("unexpected mc:AlternateContent result: %q", mcTxt)
	}
}

func TestWordParityLoop2_UnsortedFKPRTFDBCSLevelTextAndWordML2003Images(t *testing.T) {
	// 1. Unsorted FKP linear reverse scan fallback (WORD-H4b)
	pRuns := []docPapxRun{
		{fcStart: 200, fcEnd: 300, istd: 2},
		{fcStart: 100, fcEnd: 150, istd: 1},
	}
	if got := lookupPapxRun(pRuns, 120); got == nil || got.istd != 1 {
		t.Fatalf("unsorted FKP lookupPapxRun failed: got %+v, want istd=1", got)
	}
	cRuns := []docChpxRun{
		{fcStart: 50, fcEnd: 90, grpprl: []byte{0x35, 0x08, 0x01}},
		{fcStart: 10, fcEnd: 30, grpprl: []byte{0x36, 0x08, 0x01}},
	}
	if got := lookupChpxRun(cRuns, 20); got == nil || got.fcStart != 10 {
		t.Fatalf("unsorted FKP lookupChpxRun failed: got %+v, want fcStart=10", got)
	}

	// 2. RTF Japanese Shift-JIS (932), Chinese GBK (936), charset0 reset & \leveltext length >= 32 (WORD-H7, WORD-M5)
	rtfCJK := `{\rtf1\ansi\ansicpg1252\deff0` +
		`{\fonttbl{\f0\fcharset0 Arial;}{\f1\fcharset128 MS Gothic;}{\f2\fcharset134 SimSun;}}` +
		`{\*\listtable{\list\listtemplateid1{\listlevel\levelnfc0\levelstartat1{\leveltext\'20Step \'00 - Prefix With Length 32:;}{\levelnumbers\'20;}}\listid1}}` +
		`{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}` +
		`\pard\ls1\f1 \'93\'fa\'96\'7b \f2 \'d6\'d0\'ce\'c4 \f0 \'4fK\par}`
	docCJK, err := ParseBytes([]byte(rtfCJK), "cjk.rtf")
	if err != nil {
		t.Fatalf("ParseBytes cjk.rtf: %v", err)
	}
	txtCJK := docCJK.PlainText()
	if !strings.Contains(txtCJK, "日本") || !strings.Contains(txtCJK, "中文") || !strings.Contains(txtCJK, "OK") {
		t.Fatalf("RTF DBCS decode failed: %q", txtCJK)
	}
	lvl := docCJK.Numbering.Abstracts[1].Levels[0]
	if strings.HasPrefix(lvl.LevelText, " ") || !strings.HasPrefix(lvl.LevelText, "Step %1") {
		t.Fatalf("expected \\leveltext length >= 32 prefix stripped cleanly, got %q", lvl.LevelText)
	}

	// 3. WordML 2003 <w:binData> + <v:imagedata src="wordml://..."/> + <w:hlink w:dest="..."> (WORD-H6b)
	wml := `<?xml version="1.0" encoding="UTF-8"?>
<w:wordDocument xmlns:w="http://schemas.microsoft.com/office/word/2003/wordml" xmlns:v="urn:schemas-microsoft-com:vml">
  <w:body>
    <w:p>
      <w:hlink w:dest="https://example.org/docs"><w:r><w:t>Docs</w:t></w:r></w:hlink>
      <w:r><w:pict><w:binData w:name="wordml://icon.png">ZmFrZS1wbmc=</w:binData><v:shape><v:imagedata src="wordml://icon.png"/></v:shape></w:pict></w:r>
    </w:p>
  </w:body>
</w:wordDocument>`
	docWML, err := ParseBytes([]byte(wml), "doc2003.xml")
	if err != nil {
		t.Fatalf("ParseBytes doc2003.xml: %v", err)
	}
	if len(docWML.Images) != 1 || string(docWML.Images[0].Data) != "fake-png" {
		t.Fatalf("expected WordML binData image decoded, got %+v", docWML.Images)
	}
	htmlWML := docWML.RenderHTML(RenderOptions{})
	if !strings.Contains(htmlWML, `href="https://example.org/docs"`) || !strings.Contains(htmlWML, `icon.png`) {
		t.Fatalf("expected WordML hlink & image in HTML, got: %s", htmlWML)
	}
}

func TestWordParityLoop3_WordML2003RTFGridNestTableFootnoteAndOMMLRubyBidiChars(t *testing.T) {
	// 1. WORD-H6c: WordML 2003 w:lists + w:listPr + inline w:footnote (skip separator) + hyphenated attrs
	wml2003 := `<?xml version="1.0" encoding="UTF-8"?>
<w:wordDocument xmlns:w="http://schemas.microsoft.com/office/word/2003/wordml">
  <w:lists>
    <w:listDef w:listDefId="1"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:nfc w:val="0"/><w:lvlText w:val="%1."/></w:lvl></w:listDef>
    <w:list w:ilfo="5"><w:ilst w:val="1"/></w:list>
  </w:lists>
  <w:body>
    <w:p>
      <w:pPr><w:listPr><w:ilvl w:val="0"/><w:ilfo w:val="5"/></w:listPr><w:ind w:first-line-chars="200"/></w:pPr>
      <w:r><w:rPr><w:small-caps/><w:rFonts w:fareast="SimSun"/></w:rPr><w:t>ListItem</w:t></w:r>
      <w:r><w:footnote w:type="separator"><w:p><w:r><w:t>---</w:t></w:r></w:p></w:footnote></w:r>
      <w:r><w:footnote><w:p><w:r><w:rPr><w:b/></w:rPr><w:t>WMLFootnote</w:t></w:r></w:p></w:footnote></w:r>
    </w:p>
  </w:body>
</w:wordDocument>`
	doc2003, err := ParseBytes([]byte(wml2003), "wordml2003.xml")
	if err != nil {
		t.Fatalf("ParseBytes wordml2003: %v", err)
	}
	p0 := doc2003.Blocks[0].Paragraph
	if p0.Props.NumID == nil || *p0.Props.NumID != 5 || p0.Props.FirstLineChars == nil || *p0.Props.FirstLineChars != 2.0 {
		t.Fatalf("WordML 2003 listPr / first-line-chars unexpected: %+v", p0.Props)
	}
	if len(doc2003.Footnotes) != 1 || strings.Contains(doc2003.PlainText(), "---") {
		t.Fatalf("expected 1 real footnote (separator skipped), footnotes=%+v txt=%q", doc2003.Footnotes, doc2003.PlainText())
	}

	// 2. WORD-H8: RTF \cellxN grid, orphan \clmrg guard, nested table (\nestcell/\nesttableprops), structured \footnote
	rtfDoc, err := ParseBytes([]byte(
		`{\rtf1\ansi\deff0`+
			`\pard Hello{\footnote {\b RichFoot} note{\i end}} world\par`+
			// Table row 0: 2 cells spanning 1000 and 3000; row 1: 3 cells (with orphan \clmrg on cell 2 -> must NOT merge!)
			`\trowd\cellx1000\cellx3000\intbl A\cell B\cell\row`+
			`\trowd\cellx1000\cellx2000\clmrg\cellx3000\intbl C\cell D\cell E\cell\row`+
			// Row 2 with nested table inside cell 1
			`\trowd\cellx1500\cellx3000\intbl OuterBefore\par`+
			`\intbl\itap2 N1\nestcell N2\nestcell{\*\nesttableprops\trowd\cellx750\cellx1500\nestrow}`+
			`\pard\intbl\cell R2C2\cell\row`+
			`\pard After\par}`,
	), "complex.rtf")
	if err != nil {
		t.Fatalf("ParseBytes complex.rtf: %v", err)
	}
	if fn := rtfDoc.Footnotes["1"]; len(fn) != 1 || len(fn[0].Paragraph.Runs) < 3 || !fn[0].Paragraph.Runs[0].Props.Bold.IsTrue() || !fn[0].Paragraph.Runs[2].Props.Italic.IsTrue() {
		t.Fatalf("structured RTF footnote lost nested formatting or split early: %+v", fn)
	}
	var tbl *Table
	for _, b := range rtfDoc.Blocks {
		if b.Kind == BlockTable {
			tbl = b.Table
			break
		}
	}
	if tbl == nil || len(tbl.Rows) != 3 {
		t.Fatalf("expected 3-row RTF table, got %+v", tbl)
	}
	if tbl.Rows[0].Cells[0].ColSpan != 1 || tbl.Rows[0].Cells[1].ColSpan != 3 ||
		tbl.Rows[2].Cells[0].ColSpan != 2 || tbl.Rows[2].Cells[1].ColSpan != 2 {
		t.Fatalf("RTF \\cellxN grid colspans: row0=(%d,%d) row2=(%d,%d), want row0=(1,3) row2=(2,2)",
			tbl.Rows[0].Cells[0].ColSpan, tbl.Rows[0].Cells[1].ColSpan,
			tbl.Rows[2].Cells[0].ColSpan, tbl.Rows[2].Cells[1].ColSpan)
	}
	if len(tbl.Rows[1].Cells) != 3 {
		t.Fatalf("orphan \\clmrg without \\clmgf should not merge cells, got %d cells", len(tbl.Rows[1].Cells))
	}
	var hasNestedTbl bool
	for _, cb := range tbl.Rows[2].Cells[0].Blocks {
		if cb.Kind == BlockTable && len(cb.Table.Rows) == 1 && len(cb.Table.Rows[0].Cells) == 2 {
			hasNestedTbl = true
		}
	}
	if !hasNestedTbl {
		t.Fatalf("expected real nested Table block inside outer cell, got %+v", tbl.Rows[2].Cells[0].Blocks)
	}

	// 3. WORD-M2: DOCX OMML m:m/m:func/m:phant/m:d, w:ruby, w:bidi/w:rtl, *Chars indents
	rawDOCX := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="Normal" w:default="1"><w:rPr><w:sz w:val="28"/></w:rPr></w:style>
</w:styles>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math">
  <w:body>
    <w:p>
      <w:pPr><w:bidi/><w:ind w:firstLine="120" w:firstLineChars="200"/></w:pPr>
      <w:r><w:rPr><w:rtl/></w:rPr><w:t>שלום</w:t></w:r>
      <w:r><w:ruby><w:rt><w:r><w:t>かん</w:t></w:r></w:rt><w:rubyBase><w:r><w:t>漢</w:t></w:r></w:rubyBase></w:ruby></w:r>
      <m:oMath>
        <m:m><m:mr><m:e><m:t>1</m:t></m:e><m:e><m:t>2</m:t></m:e></m:mr><m:mr><m:e><m:t>3</m:t></m:e><m:e><m:t>4</m:t></m:e></m:mr></m:m>
        <m:func><m:fName><m:t>sin</m:t></m:fName><m:e><m:t>x</m:t></m:e></m:func>
        <m:phant><m:phantPr><m:show m:val="0"/></m:phantPr><m:e><m:t>SECRET</m:t></m:e></m:phant>
        <m:d><m:dPr><m:begChr m:val=""/><m:endChr m:val=""/><m:sepChr m:val=";"/></m:dPr><m:e><m:t>a</m:t></m:e><m:e><m:t>b</m:t></m:e></m:d>
      </m:oMath>
    </w:p>
  </w:body>
</w:document>`,
	})
	docM2, err := ParseBytes(rawDOCX, "m2.docx")
	if err != nil {
		t.Fatalf("ParseBytes m2.docx: %v", err)
	}
	rp := ResolveParagraph(docM2, docM2.Blocks[0].Paragraph)
	// 2.0 chars * 14pt (sz=28) = 28pt (overrides firstLine=120=6pt)
	if rp.Para.FirstLinePt == nil || *rp.Para.FirstLinePt != 28.0 || !rp.Para.Bidi.IsTrue() {
		t.Fatalf("*Chars / bidi resolution failed: FirstLinePt=%v Bidi=%v", rp.Para.FirstLinePt, rp.Para.Bidi)
	}
	htmlM2 := docM2.RenderHTML(RenderOptions{})
	if !strings.Contains(htmlM2, `dir="rtl"`) || !strings.Contains(htmlM2, `<ruby>漢<rt>かん</rt></ruby>`) {
		t.Fatalf("expected dir=rtl and ruby HTML, got:\n%s", htmlM2)
	}
	plainM2 := docM2.PlainText()
	if strings.Contains(plainM2, "SECRET") || strings.Contains(plainM2, "かん") || !strings.Contains(plainM2, "[1, 2; 3, 4]") || !strings.Contains(plainM2, "sin(x)") || !strings.Contains(plainM2, "a;b") {
		t.Fatalf("OMML/Ruby plain text mismatch: %q", plainM2)
	}
}

func TestWordParityLoop4_DocCryptWord6AndStructuredImages(t *testing.T) {
	// --- Helpers to construct valid minimal Word 97-2003 & Word 6.0/95 binaries ---
	buildPlainWord97 := func(text string) (*docOLEStreams, int) {
		word := make([]byte, 0x600)
		binary.LittleEndian.PutUint16(word[0:2], fibIdentWord97)
		binary.LittleEndian.PutUint16(word[2:4], 0x00C1)
		binary.LittleEndian.PutUint16(word[fibOffFlags:fibOffFlags+2], fibFlagTable1)
		binary.LittleEndian.PutUint16(word[fibOffCSW:fibOffCSW+2], 14)
		binary.LittleEndian.PutUint16(word[fibOffCSLW:fibOffCSLW+2], 22)
		binary.LittleEndian.PutUint32(word[fibOffRgLW+12:fibOffRgLW+16], uint32(len(text)))
		copy(word[0x200:], []byte(text))

		pairsOff := fibOffRgLW + 22*4
		binary.LittleEndian.PutUint16(word[pairsOff:pairsOff+2], 93)
		pairsStart := pairsOff + 2

		// CLX: Pcdt with 1 compressed piece at offset 0x200
		clx := make([]byte, 5+16)
		clx[0] = 0x02
		binary.LittleEndian.PutUint32(clx[1:5], 16)
		binary.LittleEndian.PutUint32(clx[5:9], 0)
		binary.LittleEndian.PutUint32(clx[9:13], uint32(len(text)))
		fcVal := uint32(0x40000000) | uint32(0x200*2)
		binary.LittleEndian.PutUint32(clx[13+2:13+6], fcVal)

		// Put CLX at offset 0x300 inside 1Table so RC4 block > 0 is exercised too
		table := make([]byte, 0x300+len(clx))
		copy(table[0x300:], clx)
		binary.LittleEndian.PutUint32(word[pairsStart+fibPairClx*8:pairsStart+fibPairClx*8+4], 0x300)
		binary.LittleEndian.PutUint32(word[pairsStart+fibPairClx*8+4:pairsStart+fibPairClx*8+8], uint32(len(clx)))
		return &docOLEStreams{word: word, table1: table}, 0
	}

	// 1. XOR obfuscation round-trip + wrong password
	plainText := "Secret XOR Word97 payload spanning past block boundary! " + strings.Repeat("ABC", 180) + "\r"
	stXOR, _ := buildPlainWord97(plainText)
	pwXOR := "hunter2"
	pwBytes := []byte(pwXOR)
	verif := docXORVerifier(pwBytes)
	xarr := docXORArray(pwBytes)
	encryptXOR := func(buf []byte, skip int) []byte {
		out := append([]byte(nil), buf...)
		for i := skip; i < len(out); i++ {
			a := xarr[i%16]
			if out[i] != 0 && out[i] != a {
				out[i] ^= a
			}
		}
		return out
	}
	xorWord := encryptXOR(stXOR.word, docFibPlainBytes)
	binary.LittleEndian.PutUint16(xorWord[fibOffFlags:fibOffFlags+2], fibFlagTable1|fibFlagEncrypted|fibFlagObfuscated)
	binary.LittleEndian.PutUint32(xorWord[0x0E:0x12], verif)
	xorTable := encryptXOR(stXOR.table1, 0)

	if _, err := ParseDOCStreamsWithPassword(&docOLEStreams{word: xorWord, table1: xorTable}, "wrongpw"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword for wrong XOR password, got %v", err)
	}
	docXOR, err := ParseDOCStreamsWithPassword(&docOLEStreams{word: xorWord, table1: xorTable}, pwXOR)
	if err != nil {
		t.Fatalf("XOR ParseDOCStreamsWithPassword failed: %v", err)
	}
	if !strings.Contains(docXOR.PlainText(), "Secret XOR Word97 payload") {
		t.Fatalf("XOR decrypted text mismatch: %q", docXOR.PlainText())
	}

	// 2. RC4 v1.1 (MD5, version 1.1) multi-block (>512B) encryption + wrong password
	encryptBlocksWithKey := func(buf []byte, skip int, cipherForBlock func(blk uint32) []byte) []byte {
		out := append([]byte(nil), buf...)
		for n := 0; n*docRC4BlockBytes < len(out); n++ {
			s := n * docRC4BlockBytes
			e := minInt(s+docRC4BlockBytes, len(out))
			chunk := out[s:e]
			plain := 0
			if skip > s {
				plain = minInt(skip-s, len(chunk))
			}
			head := append([]byte(nil), chunk[:plain]...)
			rc, _ := rc4.NewCipher(cipherForBlock(uint32(n)))
			rc.XORKeyStream(chunk, chunk)
			copy(chunk[:plain], head)
		}
		return out
	}

	stRC4, _ := buildPlainWord97(plainText)
	pwRC4 := "SecretRC4"
	salt16 := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	h0 := md5.Sum(passwordUTF16LE(pwRC4))
	var md5Buf []byte
	for i := 0; i < 16; i++ {
		md5Buf = append(md5Buf, h0[:5]...)
		md5Buf = append(md5Buf, salt16...)
	}
	h1 := md5.Sum(md5Buf)
	rc4BlkKey := func(blk uint32) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], blk)
		hm := md5.New()
		hm.Write(h1[:5])
		hm.Write(b[:])
		return hm.Sum(nil)
	}
	verifierPlain := []byte("0123456789ABCDEF")
	verifierHash := md5.Sum(verifierPlain)
	vh := append(append([]byte(nil), verifierPlain...), verifierHash[:]...)
	c0, _ := rc4.NewCipher(rc4BlkKey(0))
	c0.XORKeyStream(vh, vh)

	rc4Header := make([]byte, 52)
	binary.LittleEndian.PutUint16(rc4Header[0:2], 1)
	binary.LittleEndian.PutUint16(rc4Header[2:4], 1)
	copy(rc4Header[4:20], salt16)
	copy(rc4Header[20:36], vh[:16])
	copy(rc4Header[36:52], vh[16:32])

	encTableRC4 := append([]byte(nil), stRC4.table1...)
	copy(encTableRC4[:52], rc4Header)
	encTableRC4 = encryptBlocksWithKey(encTableRC4, 52, rc4BlkKey)
	encWordRC4 := encryptBlocksWithKey(stRC4.word, docFibPlainBytes, rc4BlkKey)
	binary.LittleEndian.PutUint16(encWordRC4[fibOffFlags:fibOffFlags+2], fibFlagTable1|fibFlagEncrypted)

	if _, err := ParseDOCStreamsWithPassword(&docOLEStreams{word: encWordRC4, table1: encTableRC4}, "bad"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword for RC4 v1.1 wrong password, got %v", err)
	}
	docRC4, err := ParseDOCStreamsWithPassword(&docOLEStreams{word: encWordRC4, table1: encTableRC4}, pwRC4)
	if err != nil {
		t.Fatalf("RC4 v1.1 ParseDOCStreamsWithPassword failed: %v", err)
	}
	if !strings.Contains(docRC4.PlainText(), "Secret XOR Word97 payload") {
		t.Fatalf("RC4 v1.1 decrypted text mismatch: %q", docRC4.PlainText())
	}

	// 3. RC4 CryptoAPI (version 3.2, both 40-bit zero-padded and 128-bit) + AES rejection
	for _, keyBits := range []uint32{40, 128} {
		stCA, _ := buildPlainWord97(plainText)
		pwCA := "CryptoAPI-pw"
		hs := sha1.New()
		hs.Write(salt16)
		hs.Write(passwordUTF16LE(pwCA))
		baseCA := hs.Sum(nil)
		caBlkKey := func(blk uint32) []byte {
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], blk)
			hb := sha1.New()
			hb.Write(baseCA)
			hb.Write(b[:])
			d := hb.Sum(nil)
			k := d[:keyBits/8]
			if keyBits == 40 {
				p := make([]byte, 16)
				copy(p, k)
				return p
			}
			return k
		}
		vSha := sha1.Sum(verifierPlain)
		vhCA := append(append([]byte(nil), verifierPlain...), vSha[:]...)
		cc, _ := rc4.NewCipher(caBlkKey(0))
		cc.XORKeyStream(vhCA, vhCA)

		hdrSize := uint32(32)
		tableSkip := 12 + int(hdrSize) + 60
		encTableCA := append([]byte(nil), stCA.table1...)
		binary.LittleEndian.PutUint16(encTableCA[0:2], 3)
		binary.LittleEndian.PutUint16(encTableCA[2:4], 2)
		binary.LittleEndian.PutUint32(encTableCA[4:8], rc4FlagCryptoAPI)
		binary.LittleEndian.PutUint32(encTableCA[8:12], hdrSize)
		binary.LittleEndian.PutUint32(encTableCA[20:24], 0x6801)
		binary.LittleEndian.PutUint32(encTableCA[24:28], 0x8004)
		binary.LittleEndian.PutUint32(encTableCA[28:32], keyBits)
		vOff := int(12 + hdrSize)
		binary.LittleEndian.PutUint32(encTableCA[vOff:vOff+4], 16)
		copy(encTableCA[vOff+4:vOff+20], salt16)
		copy(encTableCA[vOff+20:vOff+36], vhCA[:16])
		binary.LittleEndian.PutUint32(encTableCA[vOff+36:vOff+40], 20)
		copy(encTableCA[vOff+40:vOff+60], vhCA[16:36])

		encTableCA = encryptBlocksWithKey(encTableCA, tableSkip, caBlkKey)
		encWordCA := encryptBlocksWithKey(stCA.word, docFibPlainBytes, caBlkKey)
		binary.LittleEndian.PutUint16(encWordCA[fibOffFlags:fibOffFlags+2], fibFlagTable1|fibFlagEncrypted)

		if _, err := ParseDOCStreamsWithPassword(&docOLEStreams{word: encWordCA, table1: encTableCA}, "wrong"); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("CryptoAPI %d-bit expected ErrWrongPassword, got %v", keyBits, err)
		}
		docCA, err := ParseDOCStreamsWithPassword(&docOLEStreams{word: encWordCA, table1: encTableCA}, pwCA)
		if err != nil {
			t.Fatalf("CryptoAPI %d-bit failed: %v", keyBits, err)
		}
		if !strings.Contains(docCA.PlainText(), "Secret XOR Word97 payload") {
			t.Fatalf("CryptoAPI %d-bit text mismatch: %q", keyBits, docCA.PlainText())
		}
	}
	// Malformed / AES flag rejection on binary .doc
	badAESWord := make([]byte, 0x100)
	binary.LittleEndian.PutUint16(badAESWord[0:2], fibIdentWord97)
	binary.LittleEndian.PutUint16(badAESWord[fibOffFlags:fibOffFlags+2], fibFlagEncrypted)
	badAESTable := make([]byte, 40)
	binary.LittleEndian.PutUint16(badAESTable[0:2], 4)
	binary.LittleEndian.PutUint16(badAESTable[2:4], 2)
	binary.LittleEndian.PutUint32(badAESTable[4:8], rc4FlagAES)
	if _, err := ParseDOCStreams(&docOLEStreams{word: badAESWord, table0: badAESTable}); err == nil {
		t.Fatalf("expected error for AES flag on binary Word 97-2003 stream")
	}

	// 4. Word 6.0/95: MacRoman, Symbol, Cyrillic font charset, fast-saved piece + 1-byte SPRMs + table merge + encrypted rejection
	// Reject encrypted Word 6/95
	w6Enc := make([]byte, 0x200)
	binary.LittleEndian.PutUint16(w6Enc[0:2], fibIdentWord6)
	binary.LittleEndian.PutUint16(w6Enc[2:4], 0x0065)
	binary.LittleEndian.PutUint16(w6Enc[fibOffFlags:fibOffFlags+2], fibFlagEncrypted)
	if _, err := ParseDOCStreams(&docOLEStreams{word: w6Enc}); err == nil {
		t.Fatalf("expected error for encrypted Word 6.0/95 file")
	}

	// Full Word 6.0/95 MacRoman (chse=0x0100) with fast-save piece + bold 1-byte SPRM
	w6Mac := make([]byte, 0x400)
	binary.LittleEndian.PutUint16(w6Mac[0:2], fibIdentWord6)
	binary.LittleEndian.PutUint16(w6Mac[2:4], 0x0065)
	binary.LittleEndian.PutUint16(w6Mac[fibOffFlags:fibOffFlags+2], fibFlagComplex)
	binary.LittleEndian.PutUint16(w6Mac[w6OffChse:w6OffChse+2], 0x0100)
	macBytes := []byte{'C', 'a', 'f', 0x8E, '\r'} // MacRoman 0x8E = 'é'
	copy(w6Mac[0x1C0:], macBytes)
	binary.LittleEndian.PutUint32(w6Mac[w6OffFcMin:w6OffFcMin+4], 0x1C0)
	binary.LittleEndian.PutUint32(w6Mac[w6OffFcMac:w6OffFcMac+4], 0x1C0+uint32(len(macBytes)))
	binary.LittleEndian.PutUint32(w6Mac[w6OffCcpText:w6OffCcpText+4], uint32(len(macBytes)))
	// Fast-save CLX at 0x200: Prc[0] with bold=1 (0x55, 0x01), jc=1 center (0x05, 0x01), plus Pcdt referencing fc=0x1C0
	w6Clx := []byte{
		0x01, 4, 0, 0x55, 0x01, 0x05, 0x01, // Prc 0
		0x02, 16, 0, 0, 0, // Pcdt lcb=16 (4+4+8)
		0, 0, 0, 0,
		byte(len(macBytes)), 0, 0, 0,
		0, 0, 0xC0, 0x01, 0, 0, 1, 0, // prm=0x0001 -> Prc[0]
	}
	copy(w6Mac[0x200:], w6Clx)
	pairW6ClxOff := w6OffPairs + fibPairClx*8
	binary.LittleEndian.PutUint32(w6Mac[pairW6ClxOff:pairW6ClxOff+4], 0x200)
	binary.LittleEndian.PutUint32(w6Mac[pairW6ClxOff+4:pairW6ClxOff+8], uint32(len(w6Clx)))
	docW6Mac, err := ParseDOCStreams(&docOLEStreams{word: w6Mac})
	if err != nil {
		t.Fatalf("Word 6 MacRoman parse failed: %v", err)
	}
	if !strings.Contains(docW6Mac.PlainText(), "Café") {
		t.Fatalf("expected Word 6 MacRoman 'Café', got %q", docW6Mac.PlainText())
	}
	if docW6Mac.Blocks[0].Paragraph.Props.Align != AlignCenter || !docW6Mac.Blocks[0].Paragraph.Runs[0].Props.Bold.IsTrue() {
		t.Fatalf("expected Word 6 Prc bold & center align, got para=%+v run=%+v", docW6Mac.Blocks[0].Paragraph.Props, docW6Mac.Blocks[0].Paragraph.Runs[0].Props)
	}

	// Word 6.0/95 Windows mode (chse=0) with font table (charset 204 = CP1251), 2B BTE CHPX+PAPX, and 10B TCs table merge
	w6Win := make([]byte, 0x1000) // multiple 512B pages: FKP page 3 = 0x600, FKP page 4 = 0x800
	binary.LittleEndian.PutUint16(w6Win[0:2], fibIdentWord6)
	binary.LittleEndian.PutUint16(w6Win[2:4], 0x0068)
	// Row 1 merged cell0..cell1 + cell2: "\x07\x07\x07\r" wait: cells separated by \x07, row end by \x07 with TTP
	cyrBytes := []byte{0xCF, 0xF0, 0x07, 0xC1, 0x07, 0x07} // "Пр\x07Б\x07\x07" -> Wait: 2 cells + TTP para "\x07"
	txtFC := uint32(0x1C0)
	copy(w6Win[txtFC:], cyrBytes)
	binary.LittleEndian.PutUint32(w6Win[w6OffFcMin:w6OffFcMin+4], txtFC)
	binary.LittleEndian.PutUint32(w6Win[w6OffFcMac:w6OffFcMac+4], txtFC+uint32(len(cyrBytes)))
	binary.LittleEndian.PutUint32(w6Win[w6OffCcpText:w6OffCcpText+4], uint32(len(cyrBytes)))

	// Font table (pair 15) at 0x200: 1 font at index 0 with charset=204 (CP1251 Cyrillic)
	fntEntry := append([]byte{10, 0, 0, 0, 204, 0}, []byte("Arial\x00")...)
	binary.LittleEndian.PutUint16(w6Win[0x200:0x202], uint16(2+len(fntEntry)))
	copy(w6Win[0x202:], fntEntry)
	binary.LittleEndian.PutUint32(w6Win[w6OffPairs+fibPairSttbfFfn*8:], 0x200)
	binary.LittleEndian.PutUint32(w6Win[w6OffPairs+fibPairSttbfFfn*8+4:], uint32(2+len(fntEntry)))

	// CHPX FKP on page 3 (0x600): cover cyrBytes with sprmCFtc=0 (0x5D, 0x00, 0x00) + sprmCBold=1 (0x55, 0x01)
	chpFKP := w6Win[0x600:0x800]
	binary.LittleEndian.PutUint32(chpFKP[0:4], txtFC)
	binary.LittleEndian.PutUint32(chpFKP[4:8], txtFC+uint32(len(cyrBytes)))
	chpFKP[8] = 0x20 // offset 0x40 (even)
	chpFKP[0x40] = 5
	copy(chpFKP[0x41:], []byte{0x5D, 0, 0, 0x55, 1})
	chpFKP[511] = 1
	// CHPX BTE (pair 12) at 0x240: 2B PN=3
	bteChp := make([]byte, 4+4+2)
	binary.LittleEndian.PutUint32(bteChp[0:4], txtFC)
	binary.LittleEndian.PutUint32(bteChp[4:8], txtFC+uint32(len(cyrBytes)))
	binary.LittleEndian.PutUint16(bteChp[8:10], 3)
	copy(w6Win[0x240:], bteChp)
	binary.LittleEndian.PutUint32(w6Win[w6OffPairs+fibPairPlcfBteChp*8:], 0x240)
	binary.LittleEndian.PutUint32(w6Win[w6OffPairs+fibPairPlcfBteChp*8+4:], uint32(len(bteChp)))

	// PAPX FKP on page 4 (0x800): 7-byte BX! run0 (in table) + run1 (TTP + 2-cell merge)
	papFKP := w6Win[0x800:0xA00]
	binary.LittleEndian.PutUint32(papFKP[0:4], txtFC)
	binary.LittleEndian.PutUint32(papFKP[4:8], txtFC+5)
	binary.LittleEndian.PutUint32(papFKP[8:12], txtFC+6)
	papFKP[12] = 0x20 // run 0 at 0x40
	papFKP[19] = 0x30 // run 1 at 0x60 (7 bytes after offset 12: 12+7=19)
	papFKP[511] = 2
	// run 0 papx at 0x40: cw=2 (4 bytes: istd=0, 0x18=1, pad)
	papFKP[0x40] = 2
	copy(papFKP[0x41:], []byte{0, 0, 0x18, 1})
	// run 1 papx at 0x60: 0x18=1, 0x19=1 (TTP), 0xBE defTable (itc=2, 3 edges, two 10B TCs merged!)
	defOp := make([]byte, 3+6+20)
	defOp[2] = 2
	binary.LittleEndian.PutUint16(defOp[9:11], 0x0001)  // cell 0 fFirstMerged
	binary.LittleEndian.PutUint16(defOp[19:21], 0x0002) // cell 1 fMerged
	binary.LittleEndian.PutUint16(defOp[0:2], uint16(len(defOp)-1))
	ttpGrp := append([]byte{0, 0, 0x18, 1, 0x19, 1, 0xBE}, defOp...)
	if len(ttpGrp)%2 == 1 {
		ttpGrp = append(ttpGrp, 0)
	}
	papFKP[0x60] = byte(len(ttpGrp) / 2)
	copy(papFKP[0x61:], ttpGrp)
	// PAPX BTE (pair 13) at 0x260: PN=4
	btePap := make([]byte, 4+4+2)
	binary.LittleEndian.PutUint32(btePap[0:4], txtFC)
	binary.LittleEndian.PutUint32(btePap[4:8], txtFC+6)
	binary.LittleEndian.PutUint16(btePap[8:10], 4)
	copy(w6Win[0x260:], btePap)
	binary.LittleEndian.PutUint32(w6Win[w6OffPairs+fibPairPlcfBtePap*8:], 0x260)
	binary.LittleEndian.PutUint32(w6Win[w6OffPairs+fibPairPlcfBtePap*8+4:], uint32(len(btePap)))

	docW6Win, err := ParseDOCStreams(&docOLEStreams{word: w6Win})
	if err != nil {
		t.Fatalf("Word 6 Windows/CP1251 parse failed: %v", err)
	}
	if !strings.Contains(docW6Win.PlainText(), "Пр") {
		t.Fatalf("expected Word 6 Cyrillic 'Пр', got %q", docW6Win.PlainText())
	}
	if len(docW6Win.Blocks) == 0 || docW6Win.Blocks[0].Kind != BlockTable || docW6Win.Blocks[0].Table.Rows[0].Cells[0].ColSpan != 2 {
		t.Fatalf("expected Word 6 table merge ColSpan=2, got %+v", docW6Win.Blocks)
	}
	// Quick rotate check so Go import math/bits stays exercised cleanly
	if bits.RotateLeft8(0xAA, -1) != 0x55 {
		t.Fatalf("rotate mismatch")
	}

	// 5. WORD-H2: Structured PICF (DIB->BMP, EMF zlib), OfficeArt BStore (main PNG, deleted JPEG_CMYK, header WMF, orphan PNG) & zero body leakage
	makeOA := func(ver, inst, typ uint16, body []byte) []byte {
		rec := make([]byte, 8+len(body))
		binary.LittleEndian.PutUint16(rec[0:2], (ver&0x0F)|(inst<<4))
		binary.LittleEndian.PutUint16(rec[2:4], typ)
		binary.LittleEndian.PutUint32(rec[4:8], uint32(len(body)))
		copy(rec[8:], body)
		return rec
	}
	makeFBSEEmbedded := func(blip []byte) []byte {
		fbse := make([]byte, 36+len(blip))
		binary.LittleEndian.PutUint32(fbse[28:32], 0xFFFFFFFF)
		copy(fbse[36:], blip)
		return makeOA(2, 1, oaRT_FBSE, fbse)
	}
	makeStandardBlip := func(typ uint16, raw []byte) []byte {
		b := make([]byte, 17+len(raw))
		copy(b[17:], raw)
		return makeOA(0, 0x6E0, typ, b)
	}
	makeMetafileBlip := func(typ uint16, raw []byte) []byte {
		var zbuf bytes.Buffer
		zw := zlib.NewWriter(&zbuf)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		comp := zbuf.Bytes()
		hdr := make([]byte, 16+34+len(comp))
		binary.LittleEndian.PutUint32(hdr[16:20], uint32(len(raw)))
		binary.LittleEndian.PutUint32(hdr[44:48], uint32(len(comp)))
		hdr[48] = 0 // compression == 0 (zlib)
		copy(hdr[16+34:], comp)
		return makeOA(0, 0x3D4, typ, hdr)
	}
	makeShape := func(spid, flags, pib uint32) []byte {
		fsp := make([]byte, 8)
		binary.LittleEndian.PutUint32(fsp[0:4], spid)
		binary.LittleEndian.PutUint32(fsp[4:8], flags)
		fopt := make([]byte, 6)
		binary.LittleEndian.PutUint16(fopt[0:2], 0x0104)
		binary.LittleEndian.PutUint32(fopt[2:6], pib)
		body := append(makeOA(2, 75, oaRT_FSP, fsp), makeOA(3, 1, oaRT_FOPT, fopt)...)
		return makeOA(0xF, 0, oaRT_SPContainer, body)
	}

	// Minimal valid 40-byte BITMAPINFOHEADER DIB (1x1 24-bit BGR)
	dibRaw := make([]byte, 44)
	binary.LittleEndian.PutUint32(dibRaw[0:4], 40)
	binary.LittleEndian.PutUint32(dibRaw[4:8], 1)
	binary.LittleEndian.PutUint32(dibRaw[8:12], 1)
	binary.LittleEndian.PutUint16(dibRaw[12:14], 1)
	binary.LittleEndian.PutUint16(dibRaw[14:16], 24)
	pngSig := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 'M', 'A', 'I', 'N', 'P', 'N', 'G'}
	delJpg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 'D', 'E', 'L', 'E', 'T', 'E', 'D'}
	hdrWmf := []byte("HEADER_WMF_PAYLOAD_DO_NOT_LEAK")
	orphanPng := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 'O', 'R', 'P', 'H', 'A', 'N'}
	emfPayload := []byte("EMF_VECTOR_INLINE_DATA")

	// Data stream: offset 0 = MM_SHAPE PICF containing BLIP_DIB; offset 0x200 = MM_SHAPEFILE PICF containing compressed BLIP_EMF
	dataStream := make([]byte, 0x500)
	buildInlinePICF := func(mm uint16, fname string, fbseRec []byte) []byte {
		var buf bytes.Buffer
		hdr := make([]byte, picfCBHeader)
		binary.LittleEndian.PutUint16(hdr[4:6], picfCBHeader)
		binary.LittleEndian.PutUint16(hdr[6:8], mm)
		buf.Write(hdr)
		if mm == picfMMShpFile {
			buf.WriteByte(byte(len(fname)))
			buf.WriteString(fname)
		}
		buf.Write(makeShape(1, 0, 1))
		buf.Write(fbseRec)
		b := buf.Bytes()
		binary.LittleEndian.PutUint32(b[0:4], uint32(len(b)))
		return b
	}
	copy(dataStream[0:], buildInlinePICF(picfMMShape, "", makeFBSEEmbedded(makeStandardBlip(oaRT_BlipDIB, dibRaw))))
	copy(dataStream[0x200:], buildInlinePICF(picfMMShpFile, "x", makeFBSEEmbedded(makeMetafileBlip(oaRT_BlipEMF, emfPayload))))

	// WordDocument body: "\x01\x01\x08\x08\x08\r" (inline DIB, inline EMF, float main PNG, float deleted, float header, end)
	bodyChars := "\x01\x01\x08\x08\x08\r"
	stImg, _ := buildPlainWord97(bodyChars)
	stImg.data = dataStream

	// CHPX for CP 0 (\x01 fc=0x200) and CP 1 (\x01 fc=0x201) -> FKP page 2 (0x400)
	if len(stImg.word) < 0x600 {
		pad := make([]byte, 0x600)
		copy(pad, stImg.word)
		stImg.word = pad
	}
	chpFKPImg := stImg.word[0x400:0x600]
	binary.LittleEndian.PutUint32(chpFKPImg[0:4], 0x200)
	binary.LittleEndian.PutUint32(chpFKPImg[4:8], 0x201)
	binary.LittleEndian.PutUint32(chpFKPImg[8:12], 0x202)
	binary.LittleEndian.PutUint32(chpFKPImg[12:16], 0x206)
	chpFKPImg[16] = 0x20 // run 0 at 0x40
	chpFKPImg[17] = 0x30 // run 1 at 0x60
	chpFKPImg[511] = 3
	// run 0: sprmCFSpec=1 (0x0855, 1), sprmCPicLoc=0 (0x6A03, 0)
	chpFKPImg[0x40] = 9
	copy(chpFKPImg[0x41:], []byte{0x55, 0x08, 0x01, 0x03, 0x6A, 0x00, 0x00, 0x00, 0x00})
	// run 1: sprmCFSpec=1, sprmCPicLoc=0x200
	chpFKPImg[0x60] = 9
	copy(chpFKPImg[0x61:], []byte{0x55, 0x08, 0x01, 0x03, 0x6A, 0x00, 0x02, 0x00, 0x00})

	// Put BTE CHPX, DggInfo, PlcSpaMom in stImg.table1
	pairsStartImg := fibOffRgLW + 22*4 + 2
	appendTableBlock := func(pairIdx int, blob []byte) {
		off := uint32(len(stImg.table1))
		stImg.table1 = append(stImg.table1, blob...)
		binary.LittleEndian.PutUint32(stImg.word[pairsStartImg+pairIdx*8:], off)
		binary.LittleEndian.PutUint32(stImg.word[pairsStartImg+pairIdx*8+4:], uint32(len(blob)))
	}
	bteChpImg := make([]byte, 4+4+4)
	binary.LittleEndian.PutUint32(bteChpImg[0:4], 0x200)
	binary.LittleEndian.PutUint32(bteChpImg[4:8], 0x206)
	binary.LittleEndian.PutUint32(bteChpImg[8:12], 2) // page 2
	appendTableBlock(fibPairPlcfBteChp, bteChpImg)

	// Build OfficeArtContent: DggContainer(BStore[png, deletedJpg, hdrWmf, orphanPng]) + label 0 DG(patriarch, mainShape spid=100 pib=1, delShape spid=101 flags=8 pib=2) + label 1 DG(patriarch, hdrShape spid=200 pib=3)
	bstoreBody := bytes.Join([][]byte{
		makeFBSEEmbedded(makeStandardBlip(oaRT_BlipPNG, pngSig)),
		makeFBSEEmbedded(makeStandardBlip(oaRT_BlipJPEG_CMYK, delJpg)),
		makeFBSEEmbedded(makeMetafileBlip(oaRT_BlipWMF, hdrWmf)),
		makeFBSEEmbedded(makeStandardBlip(oaRT_BlipPNG, orphanPng)),
	}, nil)
	dggRec := makeOA(0xF, 0, oaRT_DGGContainer, makeOA(0xF, 4, oaRT_BStoreContainer, bstoreBody))
	mainSpgr := makeOA(0xF, 0, oaRT_SPGRContainer, bytes.Join([][]byte{
		makeShape(1, 5, 0),
		makeShape(100, 0, 1),
		makeShape(101, 8, 2), // fDeleted (bit 3) -> MUST NOT appear
	}, nil))
	mainDg := append([]byte{0}, makeOA(0xF, 0, oaRT_DGContainer, mainSpgr)...)
	hdrSpgr := makeOA(0xF, 0, oaRT_SPGRContainer, bytes.Join([][]byte{
		makeShape(2, 5, 0),
		makeShape(200, 0, 3), // header shape -> MUST NOT leak into body
	}, nil))
	hdrDg := append([]byte{1}, makeOA(0xF, 0, oaRT_DGContainer, hdrSpgr)...)
	oaBlob := append(append(dggRec, mainDg...), hdrDg...)
	appendTableBlock(fibPairDggInfo, oaBlob)

	// PlcSpaMom for CP 2 (spid 100), CP 3 (spid 101 deleted), CP 4 (spid 200 header)
	spaBlob := make([]byte, 4*4+3*26)
	binary.LittleEndian.PutUint32(spaBlob[0:4], 2)
	binary.LittleEndian.PutUint32(spaBlob[4:8], 3)
	binary.LittleEndian.PutUint32(spaBlob[8:12], 4)
	binary.LittleEndian.PutUint32(spaBlob[12:16], 5)
	binary.LittleEndian.PutUint32(spaBlob[16:20], 100)
	binary.LittleEndian.PutUint32(spaBlob[16+26:20+26], 101)
	binary.LittleEndian.PutUint32(spaBlob[16+52:20+52], 200)
	appendTableBlock(fibPairPlcSpaMom, spaBlob)

	docImg, err := ParseDOCStreams(stImg)
	if err != nil {
		t.Fatalf("ParseDOCStreams structured images failed: %v", err)
	}
	// Expect exactly 3 extracted images: main floating PNG, inline DIB->BMP, and inline EMF!
	// Header WMF, deleted JPEG, and orphan PNG must NEVER be materialized or leaked into body.
	if len(docImg.Images) != 3 {
		t.Fatalf("expected exactly 3 non-leaked images (main png, bmp, emf), got %d: %+v", len(docImg.Images), docImg.Images)
	}
	var gotBMP, gotEMF, gotMainPNG bool
	for _, im := range docImg.Images {
		if bytes.HasPrefix(im.Data, []byte("BM")) {
			gotBMP = true
		} else if bytes.Equal(im.Data, emfPayload) {
			gotEMF = true
		} else if bytes.Equal(im.Data, pngSig) {
			gotMainPNG = true
		}
	}
	if !gotBMP || !gotEMF || !gotMainPNG {
		t.Fatalf("missing expected decoded image variants: bmp=%v emf=%v mainPNG=%v", gotBMP, gotEMF, gotMainPNG)
	}
	runs := docImg.Blocks[0].Paragraph.Runs
	if len(runs) != 3 || !strings.HasSuffix(runs[0].ImagePath, ".bmp") || !strings.HasSuffix(runs[1].ImagePath, ".emf") || !strings.HasSuffix(runs[2].ImagePath, ".png") {
		t.Fatalf("expected ordered image runs (.bmp, .emf, .png), got %+v", runs)
	}
	htmlImg := docImg.RenderHTML(RenderOptions{})
	// RenderHTML skips non-browser .emf <img>, leaving the 2 browser-renderable images (.bmp and .png)
	if strings.Count(htmlImg, "<img ") != 2 || strings.Contains(htmlImg, ".emf") {
		t.Fatalf("expected 2 browser-renderable <img> tags without .emf, got:\n%s", htmlImg)
	}

	// Extra edge checks: Symbol chse=0x0002, BLIP_TIFF, and legacy PICF JPEG offset sniff
	if gotPUA := decodeCodePageByte('a', wordSymbolCodePage); gotPUA != rune(0xF061) {
		t.Fatalf("expected Symbol codepage byte 'a' -> U+F061, got %U", gotPUA)
	}
	w6Sym := make([]byte, 0x300)
	binary.LittleEndian.PutUint16(w6Sym[0:2], fibIdentWord6)
	binary.LittleEndian.PutUint16(w6Sym[2:4], 0x0065)
	binary.LittleEndian.PutUint16(w6Sym[w6OffChse:w6OffChse+2], 0x0002)
	copy(w6Sym[0x1C0:], []byte{'a', 0xFC, '\r'})
	binary.LittleEndian.PutUint32(w6Sym[w6OffFcMin:w6OffFcMin+4], 0x1C0)
	binary.LittleEndian.PutUint32(w6Sym[w6OffFcMac:w6OffFcMac+4], 0x1C3)
	binary.LittleEndian.PutUint32(w6Sym[w6OffCcpText:w6OffCcpText+4], 3)
	docSym, err := ParseDOCStreams(&docOLEStreams{word: w6Sym})
	if err != nil {
		t.Fatalf("Word 6 Symbol chse=2 parse failed: %v", err)
	}
	if !strings.Contains(docSym.PlainText(), "•✓") {
		t.Fatalf("expected Word 6 Symbol mapped runes '•✓', got %q", docSym.PlainText())
	}

	if outTiff, extTiff, okTiff := decodeOABlip(oaRecord{typ: oaRT_BlipTIFF, body: append(make([]byte, 17), []byte("II*\x00TIF")...)}, 1024); !okTiff || extTiff != "tiff" || !bytes.HasPrefix(outTiff, []byte("II*")) {
		t.Fatalf("expected TIFF BLIP decode, got ok=%v ext=%q data=%q", okTiff, extTiff, outTiff)
	}
	legacyJpg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0xFF, 0xD9}
	legacyPic := make([]byte, picfCBHeader+8+len(legacyJpg))
	binary.LittleEndian.PutUint32(legacyPic[0:4], uint32(len(legacyPic)))
	binary.LittleEndian.PutUint16(legacyPic[4:6], picfCBHeader)
	binary.LittleEndian.PutUint16(legacyPic[6:8], 8) // MM_ANISOTROPIC legacy
	copy(legacyPic[picfCBHeader+8:], legacyJpg)
	legStore := newDocMediaStore(NewDocument(FormatDOC), &docOLEStreams{data: legacyPic}, nil)
	if pLeg := legStore.ResolveInline(0); !strings.HasSuffix(pLeg, ".jpg") || len(legStore.doc.Images) != 1 || !bytes.Equal(legStore.doc.Images[0].Data, legacyJpg) {
		t.Fatalf("expected legacy PICF JPEG extraction, got path=%q imgs=%+v", pLeg, legStore.doc.Images)
	}
}

func TestWordParityLoop5_CommentsHeadersFootersAndTextBoxes(t *testing.T) {
	// 1. DOCX: Comments + CommentsExtended (threaded parent + done), Headers/Footers (default/first/even), and block-structured TextBox (headings + tables!)
	docxRaw := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rCm" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="comments.xml"/>
  <Relationship Id="rCmEx" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/commentsExtended" Target="commentsExtended.xml"/>
  <Relationship Id="rHdrDef" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/>
  <Relationship Id="rHdrFirst" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header2.xml"/>
  <Relationship Id="rFtrDef" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
</Relationships>`,
		"word/comments.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml">
  <w:comment w:id="1" w:author="Alice" w:initials="AL" w:date="2026-01-01T10:00:00Z"><w:p w14:paraId="AAAA0001"><w:r><w:t>Root comment</w:t></w:r></w:p></w:comment>
  <w:comment w:id="2" w:author="Bob" w:initials="BO" w:date="2026-01-02T11:00:00Z"><w:p w14:paraId="BBBB0002"><w:r><w:t>Reply done</w:t></w:r></w:p></w:comment>
</w:comments>`,
		"word/commentsExtended.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w15:commentsEx xmlns:w15="http://schemas.microsoft.com/office/word/2012/wordml">
  <w15:commentEx w15:paraId="BBBB0002" w15:paraIdParent="AAAA0001" w15:done="1"/>
</w15:commentsEx>`,
		"word/header1.xml": `<?xml version="1.0" encoding="UTF-8"?><w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p><w:r><w:t>DOCX Header Default</w:t></w:r></w:p></w:hdr>`,
		"word/header2.xml": `<?xml version="1.0" encoding="UTF-8"?><w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p><w:r><w:t>DOCX Header First</w:t></w:r></w:p></w:hdr>`,
		"word/footer1.xml": `<?xml version="1.0" encoding="UTF-8"?><w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p><w:r><w:t>DOCX Footer Default</w:t></w:r></w:p></w:ftr>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">
  <w:body>
    <w:p>
      <w:commentRangeStart w:id="1"/>
      <w:r><w:t>Main body text</w:t></w:r>
      <w:commentRangeEnd w:id="1"/>
      <w:r><w:commentReference w:id="1"/></w:r>
      <w:r><w:drawing><mc:AlternateContent><mc:Choice Requires="wps"><wps:txbx><w:txbxContent>
        <w:p><w:pPr><w:outlineLvl w:val="1"/></w:pPr><w:r><w:t>Box Heading</w:t></w:r></w:p>
        <w:tbl><w:tr><w:tc><w:p><w:r><w:t>Cell inside box</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
      </w:txbxContent></wps:txbx></mc:Choice><mc:Fallback><w:txbxContent><w:p><w:r><w:t>Fallback Dup</w:t></w:r></w:p></w:txbxContent></mc:Fallback></mc:AlternateContent></w:drawing></w:r>
    </w:p>
    <w:sectPr>
      <w:headerReference w:type="default" r:id="rHdrDef"/>
      <w:headerReference w:type="first" r:id="rHdrFirst"/>
      <w:footerReference w:type="default" r:id="rFtrDef"/>
    </w:sectPr>
  </w:body>
</w:document>`,
	})
	docX, err := ParseDOCXBytes(docxRaw)
	if err != nil {
		t.Fatalf("ParseDOCXBytes WORD-H5 failed: %v", err)
	}
	if len(docX.Comments) != 2 || docX.Comments["2"].ParentID != "1" || !docX.Comments["2"].Resolved {
		t.Fatalf("DOCX comments/threading failed: %+v", docX.Comments)
	}
	if len(docX.Headers) != 1 || len(docX.Headers[0].Default) == 0 || len(docX.Headers[0].First) == 0 || len(docX.Footers) != 1 {
		t.Fatalf("DOCX headers/footers failed: hdr=%+v ftr=%+v", docX.Headers, docX.Footers)
	}
	if len(docX.TextBoxes) != 1 {
		t.Fatalf("expected 1 structured DOCX textbox, got %d", len(docX.TextBoxes))
	}
	htmlDefault := docX.RenderHTML(RenderOptions{})
	if strings.Contains(htmlDefault, "DOCX Header Default") || strings.Contains(htmlDefault, "Root comment") || strings.Contains(htmlDefault, "Fallback Dup") {
		t.Fatalf("headers/comments/fallback leaked into default HTML:\n%s", htmlDefault)
	}
	if !strings.Contains(htmlDefault, `<aside class="worddoc-textbox">`) || !strings.Contains(htmlDefault, "<table") || !strings.Contains(htmlDefault, "Box Heading") {
		t.Fatalf("expected block-structured <aside> textbox with heading & table, got:\n%s", htmlDefault)
	}
	htmlAll := docX.RenderHTML(RenderOptions{IncludeComments: true, IncludeHeadersFooters: true})
	if !strings.Contains(htmlAll, "DOCX Header Default") || !strings.Contains(htmlAll, "DOCX Footer Default") || !strings.Contains(htmlAll, "Root comment") || !strings.Contains(htmlAll, "Alice") {
		t.Fatalf("expected headers/footers/comments when Include flags enabled, got:\n%s", htmlAll)
	}

	// 2. ODT: master-page headers/footers, office:annotation comment, block-structured draw:text-box
	odtRaw := buildTestZIP(map[string]string{
		"mimetype": "application/vnd.oasis.opendocument.text",
		"styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:master-styles>
    <style:master-page style:name="Standard">
      <style:header><text:p>ODT HeaderText</text:p></style:header>
      <style:header-left><text:p>ODT EvenHeader</text:p></style:header-left>
      <style:footer><text:p>ODT FooterText</text:p></style:footer>
    </style:master-page>
  </office:master-styles>
</office:document-styles>`,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <office:body><office:text>
    <text:p>BodyLine<office:annotation office:name="cm1"><dc:creator>Carol</dc:creator><dc:date>2026-02-01</dc:date><text:p>ODT Comment Body</text:p></office:annotation><office:annotation-end office:name="cm1"/></text:p>
    <draw:frame><draw:text-box><text:h text:outline-level="2">ODT Box H2</text:h><table:table><table:table-row><table:table-cell><text:p>ODT Box Cell</text:p></table:table-cell></table:table-row></table:table></draw:text-box></draw:frame>
  </office:text></office:body>
</office:document-content>`,
	})
	docO, err := ParseODTBytes(odtRaw)
	if err != nil {
		t.Fatalf("ParseODTBytes WORD-H5 failed: %v", err)
	}
	if len(docO.Headers) != 1 || len(docO.Headers[0].Even) == 0 || len(docO.Footers) != 1 || len(docO.Comments) != 1 || docO.Comments["cm1"].Author != "Carol" {
		t.Fatalf("ODT headers/footers/comments failed: hdr=%+v ftr=%+v cm=%+v", docO.Headers, docO.Footers, docO.Comments)
	}
	htmlODef := docO.RenderHTML(RenderOptions{})
	if strings.Contains(htmlODef, "ODT HeaderText") || strings.Contains(htmlODef, "ODT Comment Body") {
		t.Fatalf("ODT header/comment leaked into default HTML:\n%s", htmlODef)
	}
	if !strings.Contains(htmlODef, `<aside class="worddoc-textbox">`) || !strings.Contains(htmlODef, "<table") || !strings.Contains(htmlODef, "ODT Box H2") {
		t.Fatalf("ODT structured textbox failed:\n%s", htmlODef)
	}

	// 3. RTF: \header/\footer, \*\annotation (\*\atnauthor/\*\atnid), \shp/\shpinst/\shptxt (skipping \shprslt)
	rtfSample := `{\rtf1\ansi {\header HeaderRTF\par}{\footerf FirstFooterRTF\par}BodyRTF {\*\atnid JD}{\*\atnauthor Jane Doe}{\*\annotation CommentRTF\par}{\shp{\*\shpinst{\shptxt {\b BoxTitle\par}\trowd\cellx2000 CellA\cell\row}}{\shprslt BoxTitle Dup}}\par}`
	docR, err := ParseRTFBytes([]byte(rtfSample))
	if err != nil {
		t.Fatalf("ParseRTFBytes WORD-H5 failed: %v", err)
	}
	if len(docR.Headers) != 1 || len(docR.Footers) != 1 || len(docR.Footers[0].First) == 0 {
		t.Fatalf("RTF headers/footers failed: hdr=%+v ftr=%+v", docR.Headers, docR.Footers)
	}
	if len(docR.Comments) != 1 || docR.Comments["cm-1"].Author != "Jane Doe" || docR.Comments["cm-1"].Initials != "JD" {
		t.Fatalf("RTF comment metadata failed: %+v", docR.Comments)
	}
	htmlRDef := docR.RenderHTML(RenderOptions{})
	if strings.Contains(htmlRDef, "HeaderRTF") || strings.Contains(htmlRDef, "CommentRTF") || strings.Contains(htmlRDef, "BoxTitle Dup") {
		t.Fatalf("RTF header/comment/shprslt leaked:\n%s", htmlRDef)
	}
	if !strings.Contains(htmlRDef, `<aside class="worddoc-textbox">`) || !strings.Contains(htmlRDef, "<table") || !strings.Contains(htmlRDef, "CellA") {
		t.Fatalf("RTF structured textbox failed:\n%s", htmlRDef)
	}

	// 4. DOC Binary: subdoc ranges main + hdd (headers/footers) + atn (comments) + txbx (block textbox)
	docBody := "MainDoc \x05 \x08\r" // cp 0..11 (len 11)
	docHdd := "evenH\rdefH\reF\rdefF\rfH\rfF\r"
	// Note: Plcfhdd has 6 separator stories (empty) + 6 section-0 stories:
	// len(docHdd): "evenH\r"(6) + "defH\r"(5) + "eF\r"(3) + "defF\r"(5) + "fH\r"(3) + "fF\r"(3) = 25
	docAtn := "BinCmt\r"      // len 7
	docTxbx := "BinBoxBody\r" // len 11
	allTxt := docBody + docHdd + docAtn + docTxbx
	word := make([]byte, 0x1000)
	binary.LittleEndian.PutUint16(word[0:2], fibIdentWord97)
	binary.LittleEndian.PutUint16(word[2:4], 0x00C1)
	binary.LittleEndian.PutUint16(word[fibOffFlags:fibOffFlags+2], fibFlagTable1)
	binary.LittleEndian.PutUint16(word[fibOffCSW:fibOffCSW+2], 14)
	binary.LittleEndian.PutUint16(word[fibOffCSLW:fibOffCSLW+2], 22)
	binary.LittleEndian.PutUint32(word[fibOffRgLW+3*4:], uint32(len(docBody))) // ccpText
	binary.LittleEndian.PutUint32(word[fibOffRgLW+5*4:], uint32(len(docHdd)))  // ccpHdd
	binary.LittleEndian.PutUint32(word[fibOffRgLW+7*4:], uint32(len(docAtn)))  // ccpAtn
	binary.LittleEndian.PutUint32(word[fibOffRgLW+9*4:], uint32(len(docTxbx))) // ccpTxbx
	copy(word[0x400:], []byte(allTxt))
	pairsOff := fibOffRgLW + 22*4
	binary.LittleEndian.PutUint16(word[pairsOff:pairsOff+2], 93)
	pStart := pairsOff + 2

	// CHPX FKP on page 1 (0x200) marking \x05 (at offset 0x400+8) with sprmCFSpec=1
	chpFKP := word[0x200:0x400]
	binary.LittleEndian.PutUint32(chpFKP[0:4], 0x400)
	binary.LittleEndian.PutUint32(chpFKP[4:8], 0x400+8)
	binary.LittleEndian.PutUint32(chpFKP[8:12], 0x400+9)
	binary.LittleEndian.PutUint32(chpFKP[12:16], 0x400+uint32(len(allTxt)))
	chpFKP[16] = 0
	chpFKP[17] = 0x20 // offset 0x40
	chpFKP[511] = 3
	chpFKP[0x40] = 3
	copy(chpFKP[0x41:], []byte{0x55, 0x08, 0x01}) // sprmCFSpec = 1

	var table []byte
	addPair := func(idx int, b []byte) {
		off := uint32(len(table))
		table = append(table, b...)
		binary.LittleEndian.PutUint32(word[pStart+idx*8:], off)
		binary.LittleEndian.PutUint32(word[pStart+idx*8+4:], uint32(len(b)))
	}
	// CLX
	clx := make([]byte, 5+16)
	clx[0] = 2
	binary.LittleEndian.PutUint32(clx[1:5], 16)
	binary.LittleEndian.PutUint32(clx[9:13], uint32(len(allTxt)))
	binary.LittleEndian.PutUint32(clx[15:19], 0x40000000|(0x400*2))
	addPair(fibPairClx, clx)
	// CHPX BTE
	bteC := make([]byte, 12)
	binary.LittleEndian.PutUint32(bteC[0:4], 0x400)
	binary.LittleEndian.PutUint32(bteC[4:8], 0x400+uint32(len(allTxt)))
	binary.LittleEndian.PutUint32(bteC[8:12], 1)
	addPair(fibPairPlcfBteChp, bteC)
	// Plcfhdd (12 stories + sentinel = 13 uint32s)
	hddOffsets := []uint32{0, 0, 0, 0, 0, 0, 0, 6, 11, 14, 19, 22, 25}
	hddPlc := make([]byte, len(hddOffsets)*4)
	for i, v := range hddOffsets {
		binary.LittleEndian.PutUint32(hddPlc[i*4:], v)
	}
	addPair(fibPairPlcfHdd, hddPlc)
	// GrpXstAtnOwners: 1 owner "DocOwner"
	ownBytes := []byte("D\x00o\x00c\x00O\x00w\x00n\x00e\x00r\x00")
	sttb := make([]byte, 6+2+len(ownBytes))
	binary.LittleEndian.PutUint16(sttb[0:2], 0xFFFF)
	binary.LittleEndian.PutUint16(sttb[2:4], 1)
	binary.LittleEndian.PutUint16(sttb[6:8], 8)
	copy(sttb[8:], ownBytes)
	addPair(fibPairGrpXstAtnOwners, sttb)
	// PlcfandTxt (0..7, sentinel)
	andTxt := make([]byte, 12)
	binary.LittleEndian.PutUint32(andTxt[4:8], uint32(len(docAtn)))
	binary.LittleEndian.PutUint32(andTxt[8:12], uint32(len(docAtn)))
	addPair(fibPairPlcfAndTxt, andTxt)
	// PlcfandRef (1 entry at CP 8, ibst=0)
	andRef := make([]byte, 8+30)
	binary.LittleEndian.PutUint32(andRef[0:4], 8)
	binary.LittleEndian.PutUint32(andRef[4:8], uint32(len(docBody)))
	addPair(fibPairPlcfAndRef, andRef)
	// PlcftxbxTxt (0..11, sentinel, 22B ftxbxs with spid=77 at +14)
	txbxPlc := make([]byte, 12+22*2)
	binary.LittleEndian.PutUint32(txbxPlc[4:8], uint32(len(docTxbx)))
	binary.LittleEndian.PutUint32(txbxPlc[8:12], uint32(len(docTxbx)))
	binary.LittleEndian.PutUint32(txbxPlc[12+14:12+18], 77)
	addPair(fibPairPlcfTxbx, txbxPlc)
	// PlcSpaMom (CP 10 -> spid 77)
	spaB := make([]byte, 8+26)
	binary.LittleEndian.PutUint32(spaB[0:4], 10)
	binary.LittleEndian.PutUint32(spaB[4:8], uint32(len(docBody)))
	binary.LittleEndian.PutUint32(spaB[8:12], 77)
	addPair(fibPairPlcSpaMom, spaB)

	docBin, err := ParseDOCStreams(&docOLEStreams{word: word, table1: table})
	if err != nil {
		t.Fatalf("ParseDOCStreams WORD-H5 failed: %v", err)
	}
	if len(docBin.Headers) != 1 || len(docBin.Headers[0].Default) == 0 || len(docBin.Footers) != 1 {
		t.Fatalf("DOC binary headers/footers failed: hdr=%+v ftr=%+v", docBin.Headers, docBin.Footers)
	}
	if len(docBin.Comments) != 1 || docBin.Comments["cm-1"].Author != "DocOwner" {
		t.Fatalf("DOC binary comments failed: %+v", docBin.Comments)
	}
	if len(docBin.TextBoxes) != 1 {
		t.Fatalf("DOC binary textbox failed: %+v", docBin.TextBoxes)
	}
	htmlBin := docBin.RenderHTML(RenderOptions{})
	if strings.Contains(htmlBin, "defH") || strings.Contains(htmlBin, "BinCmt") {
		t.Fatalf("DOC binary header/comment leaked into body:\n%s", htmlBin)
	}
	if !strings.Contains(htmlBin, `<aside class="worddoc-textbox">`) || !strings.Contains(htmlBin, "BinBoxBody") {
		t.Fatalf("DOC binary textbox not rendered cleanly:\n%s", htmlBin)
	}
}

func TestWordParityMedium_M1M3M4M5bM6(t *testing.T) {
	// ---- WORD-M1: MS-DOC SPRM borders, tabs, symbol, table props, extended STTB fonts ----
	var chpSym CharProps
	var symR rune
	// sprmCSymbol (0x6A09): ftc=0 ("Wingdings"), ch=0xFC ('✓')
	applyCharSprmsWithDeleted([]byte{
		0x09, 0x6A, 0x00, 0x00, 0xFC, 0x00,
		0x3E, 0x2A, 0x06, // sprmCKul thick/single wave=11, 6=dotted
	}, &chpSym, []string{"Wingdings"}, nil, nil, nil, nil, &symR)
	if symR != '✓' || chpSym.FontFamily != "Wingdings" || chpSym.Underline != "thick" {
		t.Fatalf("WORD-M1 symbol/underline decode failed: sym=%q font=%q ul=%q", symR, chpSym.FontFamily, chpSym.Underline)
	}

	var ppDoc ParaProps
	// sprmPBrcTop80 (0x6424: dpt=8 (1pt), ty=1 (single), ico=6 (FF0000), space=4), sprmPKeep (0x2405: 1)
	applyParaSprms([]byte{
		0x24, 0x64, 8, 1, 6, 4,
		0x05, 0x24, 1,
	}, &ppDoc)
	if ppDoc.Borders == nil || ppDoc.Borders.Top == nil || ppDoc.Borders.Top.ColorHex != "FF0000" || ppDoc.KeepLines != TriTrue {
		t.Fatalf("WORD-M1 para border/keep failed: %+v", ppDoc)
	}
	if msDocBuiltInNames[154] != "Table Grid" {
		t.Fatalf("WORD-M1 built-in sti=154 expected Table Grid, got %q", msDocBuiltInNames[154])
	}
	// Extended 0xFFFF SttbfFfn (FFN_HEADER=39 + 6 bytes UTF-16LE = 45 -> pad/23*2 = 46)
	extFfn := make([]byte, 6+2+46)
	binary.LittleEndian.PutUint16(extFfn[0:2], 0xFFFF)
	binary.LittleEndian.PutUint16(extFfn[2:4], 1)
	binary.LittleEndian.PutUint16(extFfn[6:8], 23) // 23 UTF-16 units = 46 bytes
	copy(extFfn[8+39:], []byte{'A', 0, 'r', 0, 'i', 0})
	if fonts := parseSttbfFfn(extFfn, 0, uint32(len(extFfn))); len(fonts) != 1 || fonts[0] != "Ari" {
		t.Fatalf("WORD-M1 extended SttbfFfn failed: %v", fonts)
	}
	// Table row SPRMs: TDxaLeft=240 (12pt), TDxaGapHalf=40 (2pt -> indent=10pt), TRowHeight=-400 (exact 20pt), TCantSplit=1, TCellWidth
	tSprm := []byte{
		0x01, 0x96, 0xF0, 0x00, // TDxaLeft = 240
		0x02, 0x96, 0x28, 0x00, // TDxaGapHalf = 40
		0x07, 0x94, 0x70, 0xFE, // TRowHeight = -400
		0x66, 0x34, 0x01, // TCantSplit = 1
		0x35, 0xD6, 0x05, 0x00, 0x01, 0x03, 0xA0, 0x05, // TCellWidth: cb=5, [0..1), fts=3 twips, 1440 (72pt)
	}
	rm := decodeDocRowMeta(tSprm)
	if !rm.cantSplit || rm.heightRule != "exact" || rm.heightPt != 20 || rm.indentPt == nil || *rm.indentPt != 10 || rm.widths[0] != 72 {
		t.Fatalf("WORD-M1 table SPRMs failed: %+v", rm)
	}

	// ---- WORD-M3 + M6: DOCX borders, gridBefore/After, hMerge, altChunk, SDT checkbox/showingPlcHdr, v:shape hr, table override ----
	tinyPNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 1}
	docxBuf := new(bytes.Buffer)
	zw := zip.NewWriter(docxBuf)
	writeZip := func(name, content string) {
		f, _ := zw.Create(name)
		_, _ = f.Write([]byte(content))
	}
	writeZipBin := func(name string, b []byte) {
		f, _ := zw.Create(name)
		_, _ = f.Write(b)
	}
	writeZip("[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`)
	writeZip("_rels/.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`)
	writeZip("word/_rels/document.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/obj.png"/>
		<Relationship Id="rAlt" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/aFChunk" Target="chunk.html"/>
	</Relationships>`)
	writeZipBin("word/media/obj.png", tinyPNG)
	writeZip("word/chunk.html", `<html><head><style>.x{}</style></head><body><p>ChunkHello</p></body></html>`)
	writeZip("word/styles.xml", `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="table" w:styleId="GridStyled">
    <w:tblStylePr w:type="firstRow"><w:tcPr><w:shd w:val="clear" w:fill="AAAAAA"/></w:tcPr></w:tblStylePr>
  </w:style>
</w:styles>`)
	writeZip("word/document.xml", `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
  xmlns:v="urn:schemas-microsoft-com:vml"
  xmlns:o="urn:schemas-microsoft-com:office:office"
  xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml">
  <w:body>
    <w:p><w:pPr><w:pBdr><w:top w:val="single" w:sz="12" w:color="112233"/></w:pBdr></w:pPr><w:r><w:t>Boxed</w:t></w:r></w:p>
    <w:p><w:pPr><w:shd w:val="solid" w:color="224466"/></w:pPr><w:r><w:t>SolidShd</w:t></w:r></w:p>
    <w:p><w:r><w:pict><v:shape o:hr="t"/></w:pict></w:r><w:r><w:object><v:shape><v:imagedata r:id="rImg"/></v:shape></w:object></w:r></w:p>
    <w:sdt><w:sdtPr><w:showingPlcHdr/></w:sdtPr><w:sdtContent><w:p><w:r><w:t>HiddenPlaceholder</w:t></w:r></w:p></w:sdtContent></w:sdt>
    <w:sdt><w:sdtPr><w14:checkbox><w14:checked w14:val="1"/></w14:checkbox></w:sdtPr><w:sdtContent><w:p><w:r><w:t>DoneItem</w:t></w:r></w:p></w:sdtContent></w:sdt>
    <w:tbl>
      <w:tblPr><w:tblStyle w:val="GridStyled"/><w:tblW w:w="5000" w:type="pct"/><w:shd w:val="clear" w:fill="123456"/></w:tblPr>
      <w:tblGrid><w:gridCol w:w="1440"/><w:gridCol w:w="2880"/><w:gridCol w:w="1440"/></w:tblGrid>
      <w:tr>
        <w:trPr><w:cantSplit/><w:trHeight w:val="600" w:hRule="exact"/><w:gridBefore w:val="1"/><w:gridAfter w:val="1"/></w:trPr>
        <w:tc><w:tcPr><w:hMerge w:val="restart"/><w:tcBorders><w:bottom w:val="single" w:sz="8" w:color="FF0000"/></w:tcBorders></w:tcPr><w:p><w:r><w:t>M1</w:t></w:r></w:p></w:tc>
        <w:tc><w:tcPr><w:hMerge/></w:tcPr><w:p/></w:tc>
      </w:tr>
    </w:tbl>
    <w:altChunk r:id="rAlt"/>
  </w:body>
</w:document>`)
	_ = zw.Close()

	docxDoc, err := ParseDOCXBytes(docxBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseDOCXBytes WORD-M3 failed: %v", err)
	}
	docxHTML := docxDoc.RenderHTML(RenderOptions{})
	if strings.Contains(docxHTML, "HiddenPlaceholder") {
		t.Fatalf("WORD-M3 showingPlcHdr should be omitted: %s", docxHTML)
	}
	for _, want := range []string{"border-top: 1.5pt solid #112233", "background-color: #224466", "<hr />", "word/media/obj.png", "☑", "DoneItem", "ChunkHello", "width: 100.0%", "background-color: #123456", `colspan="2"`, "break-inside: avoid", "<colgroup>"} {
		if !strings.Contains(docxHTML, want) {
			t.Fatalf("WORD-M3/M6 missing %q in HTML:\n%s", want, docxHTML)
		}
	}

	// ---- WORD-M4: ODT table-column widths, interior rep>16 preserved, ruby, hidden section, draw:object ----
	odtBuf := new(bytes.Buffer)
	oz := zip.NewWriter(odtBuf)
	writeODT := func(name, content string) {
		f, _ := oz.Create(name)
		_, _ = f.Write([]byte(content))
	}
	writeODT("mimetype", "application/vnd.oasis.opendocument.text")
	writeODT("Obj1/content.xml", `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>+</mo><mn>1</mn></math>`)
	writeODT("content.xml", `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:xlink="http://www.w3.org/1999/xlink">
  <office:automatic-styles>
    <style:style style:name="C1" style:family="table-column"><style:table-column-properties style:column-width="72pt"/></style:style>
  </office:automatic-styles>
  <office:body><office:text>
    <text:section text:name="SecHide" text:display="none"><text:p>SecretSection</text:p></text:section>
    <text:p><text:ruby><text:ruby-base>漢</text:ruby-base><text:ruby-text>かん</text:ruby-text></text:ruby> <draw:frame><draw:object xlink:href="./Obj1"/></draw:frame></text:p>
    <table:table>
      <table:table-column table:style-name="C1"/>
      <table:table-row>
        <table:table-cell table:number-columns-repeated="18"/>
        <table:table-cell><text:p>Col19</text:p></table:table-cell>
        <table:table-cell table:number-columns-repeated="50"/>
      </table:table-row>
    </table:table>
  </office:text></office:body>
</office:document-content>`)
	_ = oz.Close()
	odtDoc, err := ParseODTBytes(odtBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseODTBytes WORD-M4 failed: %v", err)
	}
	odtHTML := odtDoc.RenderHTML(RenderOptions{})
	if strings.Contains(odtHTML, "SecretSection") {
		t.Fatalf("WORD-M4 hidden section leaked: %s", odtHTML)
	}
	if !strings.Contains(odtHTML, "<ruby>漢<rt>かん</rt></ruby>") || !strings.Contains(odtHTML, "x + 1") {
		t.Fatalf("WORD-M4 ruby or draw:object MathML missing: %s", odtHTML)
	}
	if !strings.Contains(odtHTML, `<col style="width: 72.0pt"/>`) || strings.Count(odtHTML, "<td>") != 19 {
		t.Fatalf("WORD-M4 colgroup or interior rep=18 preservation failed (td count=%d):\n%s", strings.Count(odtHTML, "<td>"), odtHTML)
	}
	if _, mt, ok := detectODTBinaryImageType([]byte{'I', 'I', 0x2A, 0x00}); !ok || mt != "image/tiff" {
		t.Fatalf("WORD-M4 TIFF detection failed")
	}

	// ---- WORD-M5b: RTF emfblip/wmetafile, nonshppict, object objdata/result, bkmkstart ----
	rtfSrc := `{\rtf1\ansi {\*\bkmkstart MarkA}{\*\bkmkend MarkA}Start {\object{\*\objdata 010203}{\result ObjOK}}` +
		`{\*\shppict{\pict\emfblip 0100000010000000}}` +
		`{\nonshppict{\pict\pngblip 89504e470d0a1a0a0000000d}}` +
		`{\nonshppict{\pict\wmetafile8 d7cdc69a00000000}} End}`
	rtfDoc, err := ParseRTFBytes([]byte(rtfSrc))
	if err != nil {
		t.Fatalf("ParseRTFBytes WORD-M5b failed: %v", err)
	}
	if len(rtfDoc.Images) != 2 {
		t.Fatalf("WORD-M5b expected 2 images (emf from shppict + standalone wmf nonshppict, skipping duplicate after shppict), got %d (%+v)", len(rtfDoc.Images), rtfDoc.Images)
	}
	rtfHTML := rtfDoc.RenderHTML(RenderOptions{})
	if !strings.Contains(rtfHTML, `id="MarkA"`) || !strings.Contains(rtfHTML, "ObjOK") || strings.Contains(rtfHTML, "010203") {
		t.Fatalf("WORD-M5b bookmark/object result failed:\n%s", rtfHTML)
	}
}

func TestWordParityLow_L1L2L3L4(t *testing.T) {
	// 1. WORD-L1: Flat XML .fodt with UTF-8 BOM + .ott ZIP template
	fodtBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 office:mimetype="application/vnd.oasis.opendocument.text">
  <office:body><office:text><text:p>FODT With BOM</text:p></office:text></office:body>
</office:document>`)...)
	fodtDoc, err := ParseBytesWithPassword(fodtBOM, "sample.fodt", "")
	if err != nil {
		t.Fatalf("ParseBytesWithPassword fodt BOM failed: %v", err)
	}
	if !strings.Contains(fodtDoc.RenderHTML(RenderOptions{}), "FODT With BOM") {
		t.Fatalf("expected FODT With BOM text")
	}

	var ottBuf bytes.Buffer
	zw := zip.NewWriter(&ottBuf)
	addZipFile := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	addZipFile("mimetype", "application/vnd.oasis.opendocument.text-template")
	addZipFile("content.xml", `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:text><text:p>OTT Template Body</text:p></office:text></office:body>
</office:document-content>`)
	_ = zw.Close()
	ottDoc, err := ParseBytesWithPassword(ottBuf.Bytes(), "template.ott", "")
	if err != nil {
		t.Fatalf("ParseBytesWithPassword ott failed: %v", err)
	}
	if !strings.Contains(ottDoc.RenderHTML(RenderOptions{}), "OTT Template Body") {
		t.Fatalf("expected OTT Template Body text")
	}

	// 2. WORD-L2: DOCX w:framePr dropCap, w:ptab, beforeAutospacing/afterAutospacing, w:tabs, pPr/rPr/vanish, underline styles
	var docxBuf bytes.Buffer
	dzw := zip.NewWriter(&docxBuf)
	addDocxFile := func(name, content string) {
		w, _ := dzw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	addDocxFile("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	addDocxFile("_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`)
	addDocxFile("word/document.xml", `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p>
      <w:pPr>
        <w:framePr w:dropCap="drop" w:lines="3"/>
        <w:spacing w:beforeAutospacing="1" w:afterAutospacing="1"/>
        <w:tabs>
          <w:tab w:val="right" w:leader="dot" w:pos="720"/>
          <w:tab w:val="right" w:leader="hyphen" w:pos="1440"/>
          <w:tab w:val="clear" w:pos="720"/>
        </w:tabs>
      </w:pPr>
      <w:r><w:rPr><w:u w:val="double"/></w:rPr><w:t>Double</w:t></w:r>
      <w:r><w:ptab w:alignment="right" w:relativeTo="margin"/></w:r>
      <w:r><w:rPr><w:u w:val="wave"/></w:rPr><w:t>Wavy</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:shd w:fill="FFFF00"/><w:rPr><w:vanish/></w:rPr></w:pPr>
    </w:p>
  </w:body>
</w:document>`)
	_ = dzw.Close()
	dxDoc, err := ParseDOCXBytes(docxBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseDOCXBytes WORD-L2 failed: %v", err)
	}
	if len(dxDoc.Blocks) < 2 || dxDoc.Blocks[0].Paragraph == nil {
		t.Fatalf("expected 2 paragraph blocks, got %d", len(dxDoc.Blocks))
	}
	p0 := dxDoc.Blocks[0].Paragraph
	if p0.Props.DropCap != "drop" || p0.Props.DropCapLines != 3 {
		t.Fatalf("DropCap mismatch: %q (%d)", p0.Props.DropCap, p0.Props.DropCapLines)
	}
	if p0.Props.SpaceBeforePt == nil || *p0.Props.SpaceBeforePt != 14.0 || p0.Props.SpaceAfterPt == nil || *p0.Props.SpaceAfterPt != 14.0 {
		t.Fatalf("autospacing mismatch: before=%v after=%v", p0.Props.SpaceBeforePt, p0.Props.SpaceAfterPt)
	}
	if len(p0.Props.Tabs) != 1 || p0.Props.Tabs[0].Leader != "hyphen" || p0.Props.Tabs[0].PosPt != 72.0 {
		t.Fatalf("tab stops after clear mismatch: %+v", p0.Props.Tabs)
	}
	hasPTab := false
	for _, r := range p0.Runs {
		if r.IsTab {
			hasPTab = true
		}
	}
	if !hasPTab {
		t.Fatalf("expected w:ptab emitted as IsTab run")
	}
	dxHTML := dxDoc.RenderHTML(RenderOptions{})
	if !strings.Contains(dxHTML, `class="worddoc-dropcap"`) || !strings.Contains(dxHTML, `text-decoration: underline double`) || !strings.Contains(dxHTML, `text-decoration: underline wavy`) {
		t.Fatalf("WORD-L2 HTML mismatch:\n%s", dxHTML)
	}
	if strings.Contains(dxHTML, "FFFF00") {
		t.Fatalf("expected vanished empty shaded paragraph omitted, got:\n%s", dxHTML)
	}

	// 3. WORD-L3: RTF \creatim, \*\revtbl, \shp geometry (shapeType=20 line -> hr)
	rtfLow := `{\rtf1\ansi{\info{\creatim\yr2025\mo3\dy14\hr9\min30}}{\*\revtbl {Unknown;}{Alice;}{Bob;}}Hello{\shp{\*\shpinst\shpleft0\shptop0\shpright2880\shpbottom0{\sp{\sn shapeType}{\sv 20}}}}World\par}`
	rDoc, err := ParseRTFBytes([]byte(rtfLow))
	if err != nil {
		t.Fatalf("ParseRTFBytes WORD-L3 failed: %v", err)
	}
	if rDoc.Metadata.Created != "2025-03-14T09:30:00" {
		t.Fatalf("expected RTF Created=2025-03-14T09:30:00, got %q", rDoc.Metadata.Created)
	}
	rHTML := rDoc.RenderHTML(RenderOptions{})
	if !strings.Contains(rHTML, "<hr />") || strings.Contains(rHTML, "Unknown") || strings.Contains(rHTML, "Alice") || strings.Contains(rHTML, "shapeType") {
		t.Fatalf("WORD-L3 RTF HTML mismatch:\n%s", rHTML)
	}

	// 4. WORD-L4: ODT alphabetical-index-mark*, text:placeholder, fo:clip, draw:g, draw:custom-shape + malformed clip
	fodtL4 := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0">
  <office:automatic-styles>
    <style:style style:name="ClipFrame" style:family="graphic">
      <style:graphic-properties fo:clip="rect(10pt, 20pt, 5pt, 0pt)"/>
    </style:style>
    <style:style style:name="BadClip" style:family="graphic">
      <style:graphic-properties fo:clip="not-a-rect"/>
    </style:style>
  </office:automatic-styles>
  <office:body><office:text>
    <text:p>Start<text:alphabetical-index-mark-start text:id="idx1"/><text:alphabetical-index-mark text:string-value="LeakMe"/><text:alphabetical-index-mark-end text:id="idx1"/> <text:placeholder text:placeholder-type="text">&lt;Enter Name&gt;</text:placeholder><draw:frame draw:style-name="ClipFrame"><draw:image><office:binary-data>iVBORw0KGgo=</office:binary-data></draw:image></draw:frame><draw:frame draw:style-name="BadClip"><draw:image><office:binary-data>iVBORw0KGgo=</office:binary-data></draw:image></draw:frame></text:p>
    <draw:g>
      <draw:custom-shape><text:p>Inside Custom Shape</text:p></draw:custom-shape>
    </draw:g>
  </office:text></office:body>
</office:document>`
	l4Doc, err := ParseODTBytes([]byte(fodtL4))
	if err != nil {
		t.Fatalf("ParseODTBytes WORD-L4 failed: %v", err)
	}
	l4HTML := l4Doc.RenderHTML(RenderOptions{})
	if strings.Contains(l4HTML, "LeakMe") || !strings.Contains(l4HTML, "&lt;Enter Name&gt;") || !strings.Contains(l4HTML, "Inside Custom Shape") {
		t.Fatalf("WORD-L4 HTML mismatch:\n%s", l4HTML)
	}
	if !strings.Contains(l4HTML, `clip-path: inset(10pt 20pt 5pt 0pt)`) {
		t.Fatalf("expected fo:clip CSS inset in HTML, got:\n%s", l4HTML)
	}
	if parseODTClipCSS("not-a-rect") != "" {
		t.Fatalf("expected empty clip CSS on malformed input")
	}
}
