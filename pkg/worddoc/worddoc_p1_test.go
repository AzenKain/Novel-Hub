package worddoc

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestWordP1_WORD04_WORD05_WORD06_DocxBudgetsThemesAndFlatOPC(t *testing.T) {
	// WORD-04: w:sz="NaN" / "Inf" / -5 ignored rather than producing NaNpt/Infpt CSS; tiny MaxFileBytes rejected.
	if v, ok := odtLenPt("Infpt"); ok || v != 0 {
		t.Fatalf("expected Infpt rejected by odtLenPt, got %v %v", v, ok)
	}
	if _, err := ParseRTFBytes(make([]byte, MaxFileBytes+1)); err == nil {
		t.Fatalf("expected error exceeding MaxFileBytes in ParseRTFBytes")
	}

	// WORD-05: asciiTheme takes precedence over explicit ascii when theme resolves it,
	// and resolveThemeColor applies HSL luminance (not linear sRGB).
	theme := newDocxTheme()
	theme.MajorLatin = "Cambria"
	theme.Colors["accent1"] = "4472C4"
	gotTint := theme.resolveThemeColor("accent1", "80", "")
	wantHSL := applyThemeHSL("4472C4", float64(0x80)/255.0, true)
	if gotTint != wantHSL || gotTint == applyLuminance("4472C4", float64(0x80)/255.0, true) {
		t.Fatalf("resolveThemeColor HSL mismatch: got %s want %s", gotTint, wantHSL)
	}

	raw := buildTestZIP(map[string]string{
		"word/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements>
    <a:clrScheme name="T"><a:accent1><a:srgbClr val="000000"/></a:accent1></a:clrScheme>
    <a:fontScheme name="T"><a:majorFont><a:latin typeface="Cambria"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:fontScheme>
  </a:themeElements>
</a:theme>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="Themed">
    <w:rPr><w:rFonts w:ascii="Arial" w:asciiTheme="majorHAnsi"/><w:sz w:val="NaN"/><w:color w:themeColor="accent1" w:themeTint="80"/></w:rPr>
  </w:style>
</w:styles>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Themed"/></w:pPr><w:r><w:t>Hello</w:t></w:r></w:p>
  </w:body>
</w:document>`,
	})
	doc, err := ParseDOCXBytes(raw)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	st := doc.Styles["Themed"]
	if st == nil || st.Char.FontFamily != "Cambria" {
		t.Fatalf("expected asciiTheme majorHAnsi -> Cambria over w:ascii Arial, got %+v", st)
	}
	if st.Char.FontSizePt != nil && (math.IsNaN(*st.Char.FontSizePt) || math.IsInf(*st.Char.FontSizePt, 0)) {
		t.Fatalf("NaN/Inf w:sz should be rejected")
	}
	if st.Char.ColorHex != "7F7F7F" {
		t.Fatalf("expected 50%% HSL tint (w:themeTint=80) of #000000 -> 7F7F7F, got %s", st.Char.ColorHex)
	}

	// WORD-06: FlatOPC split base64 CharData chunks (via comment inside binaryData forcing 2 CharData tokens) + XML escaping in xmlData.
	pngPayload := []byte("\x89PNG\r\n\x1a\nhello-image")
	b64 := base64.StdEncoding.EncodeToString(pngPayload)
	half := len(b64) / 2
	flat := `<?xml version="1.0" encoding="UTF-8"?>
<pkg:package xmlns:pkg="http://schemas.microsoft.com/office/2006/xmlPackage">
  <pkg:part pkg:name="/word/media/split.png" pkg:contentType="image/png">
    <pkg:binaryData>` + b64[:half] + `<!-- split -->` + b64[half:] + `</pkg:binaryData>
  </pkg:part>
  <pkg:part pkg:name="/word/document.xml" pkg:contentType="application/xml">
    <pkg:xmlData>
      <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
        <w:body><w:p><w:r><w:t>1 &lt; 2 &amp; 3</w:t></w:r></w:p></w:body>
      </w:document>
    </pkg:xmlData>
  </pkg:part>
</pkg:package>`
	fdoc, err := ParseDOCXBytes([]byte(flat))
	if err != nil {
		t.Fatalf("FlatOPC split base64 failed: %v", err)
	}
	if len(fdoc.Images) != 1 || string(fdoc.Images[0].Data) != string(pngPayload) {
		t.Fatalf("split binaryData mismatch: got %+v", fdoc.Images)
	}
	if !strings.Contains(fdoc.PlainText(), "1 < 2 & 3") {
		t.Fatalf("escaped XML CharData lost in FlatOPC: %q", fdoc.PlainText())
	}
}

func TestWordP1_WORD07_WORD08_DocBinTSetShdAndMultiMerges(t *testing.T) {
	// WORD-07: sprmTSetShd (0xD62D) with cb=12 -> prl.operand has itcFirst=0, itcLim=1, cvFore=FFFF00, cvBack=112233, ipat=0 (clear->cvBack).
	var grp []byte
	grp = appendU16(grp, sprmTSetShd)
	grp = append(grp, 12)                     // cb = 12
	grp = append(grp, 0, 1)                   // itc 0..1
	grp = append(grp, 0xFF, 0xFF, 0x00, 0x00) // cvFore = FFFF00
	grp = append(grp, 0x11, 0x22, 0x33, 0x00) // cvBack = 112233
	grp = appendU16(grp, 0)                   // ipat = clear (0 -> cvBack)

	// Solid pattern ipat=1 on col 1..2 -> uses cvFore (AABBCC).
	grp = appendU16(grp, sprmTSetShd)
	grp = append(grp, 12, 1, 2)
	grp = append(grp, 0xAA, 0xBB, 0xCC, 0x00)
	grp = append(grp, 0x00, 0x00, 0x00, 0x00)
	grp = appendU16(grp, 1)

	rm := decodeDocRowMeta(grp)
	if rm.shading[0] != "112233" {
		t.Fatalf("sprmTSetShd clear cvBack = %q, want 112233", rm.shading[0])
	}
	if rm.shading[1] != "AABBCC" {
		t.Fatalf("sprmTSetShd solid cvFore = %q, want AABBCC", rm.shading[1])
	}

	// WORD-08: 6-column row with two horizontal merges [0,2] and [3,5] and an empty last column (len(Blocks)==0).
	cellText := func(s string) TableCell {
		return TableCell{ColSpan: 1, Blocks: []Block{NewParaBlock(&Paragraph{Runs: []Run{{Text: s}}})}}
	}
	row := TableRow{
		Cells: []TableCell{
			cellText("A"),
			cellText("skip1"),
			cellText("C"),
			cellText("D"),
			cellText("skip2"),
			{ColSpan: 1}, // genuinely empty last column
		},
	}
	rmMerge := docRowMeta{
		merges: [][2]uint8{{0, 2}, {3, 5}},
		vmerge: make(map[uint8]string),
		valign: make(map[uint8]string),
		shading: map[uint8]string{
			5: "EEEEEE",
		},
	}
	applyRowMetaToCells(&row, rmMerge)
	if len(row.Cells) != 4 {
		t.Fatalf("expected 4 cells after two merges (preserving empty col 5), got %d: %+v", len(row.Cells), row.Cells)
	}
	if row.Cells[0].ColSpan != 2 || row.Cells[2].ColSpan != 2 {
		t.Fatalf("expected ColSpan=2 on cells 0 and 2, got %d and %d", row.Cells[0].ColSpan, row.Cells[2].ColSpan)
	}
	if row.Cells[3].ShadingHex != "EEEEEE" {
		t.Fatalf("expected trailing empty cell preserved with shading EEEEEE, got %+v", row.Cells[3])
	}
}

func TestWordP1_WORD09_WORD10_RTFSingleByteDepthAndODTLists(t *testing.T) {
	// WORD-09: CP1251 bytes 0xD0 0x9F happen to be valid UTF-8 U+041F ('П'),
	// but under \ansicpg1251 they must decode as two CP1251 characters ('Р' + 'Џ'), NOT 'П'.
	rtfCP1251 := "{\\rtf1\\ansi\\ansicpg1251 \\pard \xd0\x9f\\par}"
	rdoc, err := ParseRTFBytes([]byte(rtfCP1251))
	if err != nil {
		t.Fatalf("ParseRTFBytes CP1251: %v", err)
	}
	txt := rdoc.PlainText()
	if txt != "Рџ" {
		t.Fatalf("CP1251 0xD0 0x9F decoded as %q, want \"Рџ\"", txt)
	}

	// Explicitly \ansicpg65001 uses UTF-8 cleanly.
	rtfUTF8 := "{\\rtf1\\ansi\\ansicpg65001 \\pard \xd0\x9f\\par}"
	rdocU, err := ParseRTFBytes([]byte(rtfUTF8))
	if err != nil {
		t.Fatalf("ParseRTFBytes UTF8: %v", err)
	}
	if uTxt := rdocU.PlainText(); uTxt != "П" {
		t.Fatalf("CP65001 decoded as %q, want \"П\"", uTxt)
	}

	// WORD-04 RTF deep nesting cap: > MaxRTFGroupDepth groups must stay balanced and not corrupt parent text.
	deepOpen := strings.Repeat("{", MaxRTFGroupDepth+32)
	deepClose := strings.Repeat("}", MaxRTFGroupDepth+32)
	rdocDeep, err := ParseRTFBytes([]byte(`{\rtf1\ansi ` + deepOpen + `inner` + deepClose + ` After\par}`))
	if err != nil || !strings.Contains(rdocDeep.PlainText(), "After") {
		t.Fatalf("deep RTF parse failed: err=%v text=%q", err, rdocDeep.PlainText())
	}

	// WORD-10: Two separate lists reset to 1, continue-numbering="true" continues, multi-para list-item only numbers first para.
	odtRaw := buildTestZIP(map[string]string{
		"styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:styles>
    <text:list-style style:name="Num1">
      <text:list-level-style-number text:level="1" style:num-format="1" text:start-value="1"/>
    </text:list-style>
  </office:styles>
</office:document-styles>`,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:text>
    <text:list text:style-name="Num1">
      <text:list-item><text:p>ListA Item1 Para1</text:p><text:p>ListA Item1 Para2</text:p></text:list-item>
      <text:list-item><text:p>ListA Item2</text:p></text:list-item>
    </text:list>
    <text:list text:style-name="Num1">
      <text:list-item><text:p>ListB Fresh1</text:p></text:list-item>
    </text:list>
    <text:list text:style-name="Num1" text:continue-numbering="true">
      <text:list-item><text:p>ListC Cont2</text:p></text:list-item>
    </text:list>
  </office:text></office:body>
</office:document-content>`,
	})
	odoc, err := ParseODTBytes(odtRaw)
	if err != nil {
		t.Fatalf("ParseODTBytes ODT lists: %v", err)
	}
	resolved := odoc.resolveTopBlocks()
	var markers []string
	var para2Suppressed bool
	for _, rb := range resolved {
		if rb.block.Kind == BlockParagraph && rb.block.Paragraph != nil {
			txt := ""
			for _, r := range rb.block.Paragraph.Runs {
				txt += r.Text
			}
			markers = append(markers, txt+":"+rb.para.ListMarker)
			if txt == "ListA Item1 Para2" {
				para2Suppressed = rb.block.Paragraph.Props.SuppressNum && rb.para.ListMarker == ""
			}
		}
	}
	if !para2Suppressed {
		t.Fatalf("expected second paragraph in <text:list-item> to suppress numbering, got markers=%v", markers)
	}
	wantMarkers := map[string]string{
		"ListA Item1 Para1": "1.",
		"ListA Item2":       "2.",
		"ListB Fresh1":      "1.",
		"ListC Cont2":       "2.",
	}
	for _, rb := range resolved {
		if rb.block.Kind == BlockParagraph && rb.block.Paragraph != nil && len(rb.block.Paragraph.Runs) > 0 {
			txt := rb.block.Paragraph.Runs[0].Text
			if want, ok := wantMarkers[txt]; ok && rb.para.ListMarker != want {
				t.Fatalf("marker for %q = %q, want %q (all: %v)", txt, rb.para.ListMarker, want, markers)
			}
		}
	}

	// WORD-04 ODT deep nesting no stack overflow
	deepSpan := strings.Repeat(`<text:span>`, MaxXMLDepth+20) + "OK" + strings.Repeat(`</text:span>`, MaxXMLDepth+20)
	fodtDeep := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:text><text:p>` + deepSpan + `</text:p></office:text></office:body>
</office:document>`
	if _, err := ParseODTBytes([]byte(fodtDeep)); err != nil {
		t.Fatalf("deep ODT spans should safely cap without panic: %v", err)
	}
}

// Keep unused binary import used if needed across platforms
var _ = binary.LittleEndian
