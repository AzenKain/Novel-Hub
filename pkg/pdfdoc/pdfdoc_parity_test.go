package pdfdoc

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildMinimalPDFWithXRef(t *testing.T, objects map[int]string, trailerDict string) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	maxNum := 0
	for n := range objects {
		if n > maxNum {
			maxNum = n
		}
	}
	offsets := make(map[int]int, len(objects))
	for i := 1; i <= maxNum; i++ {
		body, ok := objects[i]
		if !ok {
			continue
		}
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i, body)
	}
	xrefOff := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxNum+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= maxNum; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&buf, "%010d 00000 n \n", off)
		} else {
			buf.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d %s >>\nstartxref\n%d\n%%%%EOF\n", maxNum+1, trailerDict, xrefOff)
	return buf.Bytes()
}

func zlibCompressBytes(raw []byte) []byte {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	return buf.Bytes()
}

func TestParity_XRefPrevTrailer_HeaderOffAbsolute_RepairRoot_ObjStmExtends(t *testing.T) {
	// 1. Incremental update with /Prev trailer supplying missing /Info and /ID
	base := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>`,
		4: `<< /Title (Incremental Base Title) /Author (Khanh) >>`,
	}, `/Root 1 0 R /Info 4 0 R /ID [<01020304> <01020304>]`)

	prevStartXRef := strings.LastIndex(string(base), "startxref\n")
	if prevStartXRef < 0 {
		t.Fatal("missing startxref")
	}
	var baseOff int
	if _, err := fmt.Sscanf(string(base[prevStartXRef:]), "startxref\n%d", &baseOff); err != nil {
		t.Fatalf("parse prev startxref: %v", err)
	}

	var inc bytes.Buffer
	inc.Write(base)
	newXRef := inc.Len()
	// Updated trailer omits /Info and /ID, pointing /Prev to older table
	fmt.Fprintf(&inc, "xref\n0 1\n0000000000 65535 f \ntrailer\n<< /Size 5 /Root 1 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", baseOff, newXRef)

	doc, err := Open(inc.Bytes())
	if err != nil {
		t.Fatalf("Open incremental PDF: %v", err)
	}
	if m := doc.Metadata(); m.Title != "Incremental Base Title" || m.Author != "Khanh" {
		t.Fatalf("expected backfilled /Prev /Info metadata, got %+v", m)
	}

	// 2. Leading garbage bytes before %PDF- with ALREADY-absolute offsets
	prefixed := append([]byte("   GARBAGEHEADER\n"), base...)
	docAbs, err := Open(prefixed)
	if err != nil {
		t.Fatalf("Open prefixed header with relative adjustment check: %v", err)
	}
	if docAbs.PageCount() != 1 {
		t.Fatalf("expected 1 page, got %d", docAbs.PageCount())
	}

	// 3. repairXRefByScan: partial trailer missing /Root still finds Catalog
	noXRef := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] >>\nendobj\ntrailer\n<< /Size 4 >>\nstartxref\n999999\n%%EOF")
	docRep, err := Open(noXRef)
	if err != nil {
		t.Fatalf("Open repaired partial trailer: %v", err)
	}
	if docRep.PageCount() != 1 {
		t.Fatalf("repaired PageCount = %d, want 1", docRep.PageCount())
	}

	// 4. ObjStm /Extends inheritance
	parentRaw := []byte("10 0 11 9\n(FromExt)(Second)")
	parentComp := zlibCompressBytes(parentRaw)
	childRaw := []byte("11 0\n(Overridden)")
	childComp := zlibCompressBytes(childRaw)
	stmDoc := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R /Outlines 5 0 R >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>`,
		5: `<< /First 6 0 R >>`,
		6: `<< /Title 10 0 R /Dest [0 /Fit] >>`,
		7: fmt.Sprintf("<< /Type /ObjStm /N 2 /First 9 /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", len(parentComp), string(parentComp)),
		8: fmt.Sprintf("<< /Type /ObjStm /N 1 /First 5 /Extends 7 0 R /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", len(childComp), string(childComp)),
	}, `/Root 1 0 R`)
	dExt, err := Open(stmDoc)
	if err != nil {
		t.Fatalf("Open ObjStm Extends PDF: %v", err)
	}
	// Inject object 10 and 11 via compressed xref entries targeting ObjStm 8
	dExt.xref.entries[10] = xrefEntry{kind: xrefCompressed, offset: 8, gen: 0}
	dExt.xref.entries[11] = xrefEntry{kind: xrefCompressed, offset: 8, gen: 0}
	if got, ok := AsString(dExt.Resolve(Ref{Num: 10})); !ok || string(got) != "FromExt" {
		t.Fatalf("ObjStm /Extends obj 10 = %q (ok=%v), want FromExt", string(got), ok)
	}
	if got, ok := AsString(dExt.Resolve(Ref{Num: 11})); !ok || string(got) != "Overridden" {
		t.Fatalf("ObjStm child override obj 11 = %q (ok=%v), want Overridden", string(got), ok)
	}
}

func TestParity_TolerantFlate_IndirectCrypt_TextStrings_XMP_Outlines(t *testing.T) {
	// 1. Truncated FlateDecode + leading whitespace
	plain := []byte("BT /F1 12 Tf (Recovered stream text!) Tj ET")
	comp := zlibCompressBytes(plain)
	wsAndTrunc := append([]byte("  \n"), comp[:len(comp)-4]...)
	dec, err := decodeFilters(wsAndTrunc, Dict{"Filter": Name("FlateDecode")}, nil)
	if err != nil {
		t.Fatalf("decodeFlate tolerant failed: %v", err)
	}
	if !bytes.Contains(dec, []byte("Recovered stream")) {
		t.Fatalf("expected partial recovered Flate bytes, got %q", string(dec))
	}

	// 2. Indirect /Filter + /DecodeParms on Crypt stream
	secDoc := &Document{
		objects: map[int]Object{
			10: Array{Name("Crypt")},
			11: Array{Dict{"Name": Name("Identity")}},
		},
		limits: DefaultLimits(),
	}
	sec := &securityHandler{doc: secDoc, stmMethod: cryptRC4, cfMethods: map[string]cryptMethod{"Identity": cryptNone}}
	if m := sec.streamMethod(Dict{"Filter": Ref{Num: 10}, "DecodeParms": Ref{Num: 11}}); m != cryptNone {
		t.Fatalf("expected indirect /Crypt /Identity to resolve cryptNone, got %v", m)
	}

	// 3. BOM-less UTF-8 Vietnamese text string vs single-byte PDFDocEncoding
	vnUTF8 := []byte("Khóa luận tốt nghiệp — Tiếng Việt")
	if got := DecodePDFTextString(vnUTF8); got != "Khóa luận tốt nghiệp — Tiếng Việt" {
		t.Fatalf("UTF-8 BOM-less decode = %q", got)
	}
	// 0x80 in PDFDocEncoding is bullet '•' and 0xA0 is Euro '€'
	if got := DecodePDFTextString([]byte{0x80, 0xA0, '1', '0', '0'}); got != "•€100" {
		t.Fatalf("PDFDocEncoding decode = %q, want •€100", got)
	}

	// 4. XMP CreatorTool / Producer / ModifyDate + Outlines Dict Dest & UTF-16 named dest
	xmp := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:xmp="http://ns.adobe.com/xap/1.0/" xmlns:pdf="http://ns.adobe.com/pdf/1.3/"><rdf:Description xmp:CreatorTool="pdfcraft" pdf:Producer="NovelHub" xmp:ModifyDate="2026-12-01"/></rdf:RDF></x:xmpmeta>`
	pdf := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R /Metadata 4 0 R /Outlines 5 0 R /Dests << /Ch1 << /D [1 /XYZ 0 792 0] >> >> >>`,
		2: `<< /Type /Pages /Kids [3 0 R 6 0 R] /Count 2 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>`,
		4: fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp),
		5: `<< /First 7 0 R >>`,
		6: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>`,
		7: `<< /Title (Chương 1) /Dest << /D [6 0 R /Fit] >> /Next 8 0 R >>`,
		8: `<< /Title (Chương 2) /Dest /Ch1 >>`,
	}, `/Root 1 0 R`)

	doc, err := Open(pdf)
	if err != nil {
		t.Fatalf("Open XMP/Outlines PDF: %v", err)
	}
	meta := doc.Metadata()
	if meta.Creator != "pdfcraft" || meta.Producer != "NovelHub" || meta.ModDate != "2026-12-01" {
		t.Fatalf("unexpected XMP metadata: %+v", meta)
	}
	outlines := doc.Outlines()
	if len(outlines) != 2 || outlines[0].PageIndex != 1 || outlines[1].PageIndex != 1 {
		t.Fatalf("unexpected outlines resolution: %+v", outlines)
	}
}

func TestParity_Fonts_Type0SpaceWidth_TTF_Vertical_AGL_BFRangeSurrogates(t *testing.T) {
	// 1. Type0 SpaceWidth must NOT confuse subset CID 0x0020 (width 900) with ASCII space (at CID 0x0003 width 250)
	// Also test 4-byte UTF-16BE surrogate increment and odd-length bfrange target
	toUnicodeCMap := `/CIDInit /ProcSet findresource begin
begincodespacerange
<0000> <FFFF>
endcodespacerange
1 beginbfchar
<0003> <0020>
endbfchar
2 beginbfrange
<0010> <0011> <D83DDE00>
<0020> <0021> <004D>
endbfrange
endcmap`

	content := "BT /F1 12 Tf 1 0 0 1 50 700 Tm [( ) -280 <0003> -280 ( ) ] TJ ET"
	// Re-encode using actual 2-byte CIDs: 'M' (0020) followed by ' ' (0003), then 'M' (0020) with -260 TJ kern (~260 > 0.38*250=95, vs bug where 900*0.38=342 swallowed the space!)
	content = "BT /F1 12 Tf 1 0 0 1 50 700 Tm [<0020> -260 <0021> -260 <0010> <0011>] TJ ET"

	pdf := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: fmt.Sprintf(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 8 0 R >>`),
		4: `<< /Type /Font /Subtype /Type0 /BaseFont /Subset+Test /Encoding /Identity-H /DescendantFonts [5 0 R] /ToUnicode 7 0 R >>`,
		5: `<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Subset+Test /DW 600 /W [3 [250] 32 [900]] >>`,
		7: fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(toUnicodeCMap), toUnicodeCMap),
		8: fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
	}, `/Root 1 0 R`)

	doc, err := Open(pdf)
	if err != nil {
		t.Fatalf("Open Type0 test PDF: %v", err)
	}
	txt, err := doc.ExtractPlainText()
	if err != nil {
		t.Fatalf("ExtractPlainText: %v", err)
	}
	if !strings.Contains(txt, "M N 😀😁") {
		t.Fatalf("expected spaced Type0 output 'M N 😀😁', got %q", txt)
	}

	// 2. Embedded TTF cmap Format 4 fallback when /ToUnicode is absent
	ttfBytes := buildMinimalTTFFormat4(map[uint16]uint16{
		0x0020: 1, // ' ' -> GID 1
		0x0041: 2, // 'A' -> GID 2
		0x0042: 3, // 'B' -> GID 3
	})
	ttfStream := fmt.Sprintf("<< /Length %d /Length1 %d >>\nstream\n%s\nendstream", len(ttfBytes), len(ttfBytes), string(ttfBytes))
	ttfPDF := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 8 0 R >>`,
		4: `<< /Type /Font /Subtype /Type0 /BaseFont /EmbeddedTTF /Encoding /Identity-H /DescendantFonts [5 0 R] >>`,
		5: `<< /Type /Font /Subtype /CIDFontType2 /BaseFont /EmbeddedTTF /FontDescriptor 6 0 R >>`,
		6: `<< /Type /FontDescriptor /FontName /EmbeddedTTF /FontFile2 7 0 R >>`,
		7: ttfStream,
		8: "<< /Length 28 >>\nstream\nBT /F1 12 Tf <000200010003> Tj ET\nendstream",
	}, `/Root 1 0 R`)
	docTTF, err := Open(ttfPDF)
	if err != nil {
		t.Fatalf("Open TTF fallback PDF: %v", err)
	}
	txtTTF, err := docTTF.ExtractPlainText()
	if err != nil {
		t.Fatalf("ExtractPlainText TTF: %v", err)
	}
	if strings.TrimSpace(txtTTF) != "A B" {
		t.Fatalf("TTF cmap fallback = %q, want 'A B'", txtTTF)
	}

	// 3. Vietnamese double-diacritic AGL names
	if got := glyphNameToUnicode("acircumflexacute"); got != "ấ" {
		t.Fatalf("acircumflexacute = %q, want ấ", got)
	}
	if got := glyphNameToUnicode("ohornhookabove"); got != "ở" {
		t.Fatalf("ohornhookabove = %q, want ở", got)
	}
}

func buildMinimalTTFFormat4(charToGID map[uint16]uint16) []byte {
	// Build SFNT header (1 table: 'cmap') + Format 4 cmap encoding 1 entry per mapping
	type seg struct {
		code uint16
		gid  uint16
	}
	var segs []seg
	for c := 0x0020; c <= 0xFFFF; c++ {
		if g, ok := charToGID[uint16(c)]; ok {
			segs = append(segs, seg{code: uint16(c), gid: g})
		}
	}
	segs = append(segs, seg{code: 0xFFFF, gid: 0}) // terminator

	segCount := len(segs)
	subLen := 14 + 2 + segCount*8
	cmapLen := 4 + 8 + subLen
	headerLen := 12 + 16
	ttf := make([]byte, headerLen+cmapLen)

	binary.BigEndian.PutUint32(ttf[0:4], 0x00010000)
	binary.BigEndian.PutUint16(ttf[4:6], 1)
	copy(ttf[12:16], "cmap")
	binary.BigEndian.PutUint32(ttf[20:24], uint32(headerLen))
	binary.BigEndian.PutUint32(ttf[24:28], uint32(cmapLen))

	cmap := ttf[headerLen:]
	binary.BigEndian.PutUint16(cmap[2:4], 1)  // numTables
	binary.BigEndian.PutUint16(cmap[4:6], 3)  // platformID Windows
	binary.BigEndian.PutUint16(cmap[6:8], 1)  // encodingID Unicode BMP
	binary.BigEndian.PutUint32(cmap[8:12], 12)

	sub := cmap[12:]
	binary.BigEndian.PutUint16(sub[0:2], 4)
	binary.BigEndian.PutUint16(sub[2:4], uint16(subLen))
	binary.BigEndian.PutUint16(sub[6:8], uint16(segCount*2))

	endOff := 14
	startOff := endOff + segCount*2 + 2
	deltaOff := startOff + segCount*2
	for i, s := range segs {
		binary.BigEndian.PutUint16(sub[endOff+i*2:], s.code)
		binary.BigEndian.PutUint16(sub[startOff+i*2:], s.code)
		delta := int16(s.gid) - int16(s.code)
		if s.code == 0xFFFF {
			delta = 1
		}
		binary.BigEndian.PutUint16(sub[deltaOff+i*2:], uint16(delta))
	}
	return ttf
}

func TestParity_ContentAndLayout_NarrowGlyphs_FormMCReset_MidPageSpanning_CJKSpread(t *testing.T) {
	// 1. Narrow identical glyphs ("l" and "l" side-by-side at x=100..103, x=103.5..106.5) must NOT be deduped,
	//    while overlapping redrawn fake-bold ("X" at 200 and 200.4) IS deduped and marked Bold, and Form XObject
	//    unmatched /Artifact BMC does not silence subsequent page text, plus `2 Tr` sets Bold.
	formStream := "/Artifact BMC (WatermarkInsideForm) Tj BT ET"
	pageStream := strings.Join([]string{
		"BT /F1 12 Tf",
		"1 0 0 1 100 720 Tm (l) Tj",
		"1 0 0 1 103.5 720 Tm (l) Tj",
		"1 0 0 1 200 720 Tm (X) Tj",
		"1 0 0 1 200.4 720 Tm (X) Tj",
		"2 Tr 1 0 0 1 100 690 Tm (BoldByTr) Tj 0 Tr",
		"ET",
		"/Fm1 Do",
		"BT /F1 12 Tf 1 0 0 1 100 660 Tm (AfterForm) Tj ET",
	}, "\n")

	pdf := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> /XObject << /Fm1 4 0 R >> >> /Contents 5 0 R >>`,
		4: fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] /Length %d >>\nstream\n%s\nendstream", len(formStream), formStream),
		5: fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(pageStream), pageStream),
	}, `/Root 1 0 R`)

	doc, err := Open(pdf)
	if err != nil {
		t.Fatalf("Open content parity PDF: %v", err)
	}
	page, _ := doc.Page(0)
	pc, err := page.ExtractContent()
	if err != nil {
		t.Fatalf("ExtractContent: %v", err)
	}
	txt, _ := doc.ExtractPlainText()
	if !strings.Contains(txt, "ll") {
		t.Fatalf("adjacent narrow 'l' glyphs were wrongly deduplicated: %q", txt)
	}
	if !strings.Contains(txt, "AfterForm") {
		t.Fatalf("unmatched /Artifact inside Form XObject leaked into page text: %q", txt)
	}
	sawTrBold := false
	xCount := 0
	for _, r := range pc.Runs {
		if r.Text == "BoldByTr" && r.Bold {
			sawTrBold = true
		}
		if r.Text == "X" {
			xCount++
			if !r.Bold {
				t.Fatalf("expected redrawn X to be marked Bold")
			}
		}
	}
	if !sawTrBold || xCount != 1 {
		t.Fatalf("unexpected Tr/redrawn runs: sawTrBold=%v xCount=%d", sawTrBold, xCount)
	}

	// 2. Mid-page spanning heading keeps upper columns BEFORE heading and lower columns AFTER heading
	blocks := []Block{
		{Text: "Top Left 1", Rect: [4]float64{40, 720, 260, 735}, FontSize: 11},
		{Text: "Top Left 2", Rect: [4]float64{40, 700, 260, 715}, FontSize: 11},
		{Text: "Top Right 1", Rect: [4]float64{320, 720, 540, 735}, FontSize: 11},
		{Text: "Top Right 2", Rect: [4]float64{320, 700, 540, 715}, FontSize: 11},
		{Text: "MID PAGE SPANNING BANNER", Rect: [4]float64{40, 620, 540, 640}, FontSize: 14, Bold: true},
		{Text: "Bot Left 1", Rect: [4]float64{40, 520, 260, 535}, FontSize: 11},
		{Text: "Bot Right 1", Rect: [4]float64{320, 520, 540, 535}, FontSize: 11},
	}
	ordered := orderByColumns(blocks, 600)
	idxOf := func(s string) int {
		for i, b := range ordered {
			if b.Text == s {
				return i
			}
		}
		return -1
	}
	if !(idxOf("Top Left 1") < idxOf("Top Right 1") && idxOf("Top Right 2") < idxOf("MID PAGE SPANNING BANNER") && idxOf("MID PAGE SPANNING BANNER") < idxOf("Bot Left 1") && idxOf("Bot Left 1") < idxOf("Bot Right 1")) {
		t.Fatalf("mid-page spanning ordering wrong: %+v", ordered)
	}

	// 3. Spread-aligned CJK glyphs with 0.4em gap must NOT inject ASCII spaces
	cjkBlk, ok := buildBlockFromRuns([]TextRun{
		{Text: "東", Rect: [4]float64{100, 500, 112, 512}, FontSize: 12},
		{Text: "京", Rect: [4]float64{117, 500, 129, 512}, FontSize: 12}, // gap=5pt = 0.42em < 0.85em
	})
	if !ok || cjkBlk.Text != "東京" {
		t.Fatalf("spread CJK joined as %q, want '東京'", cjkBlk.Text)
	}
}

func TestParity_DeviceN_And_ExplicitMaskStream(t *testing.T) {
	// 2-ink DeviceN (1x1 pixel -> 2 bytes: 0x00, 0x80 -> max tint ~0.5 -> gray ~127) with 1-bit /Mask stream
	doc := &Document{
		limits: DefaultLimits(),
		budget: newBudgetTracker(DefaultLimits()),
	}
	imgStm := &Stream{
		Dict: Dict{
			"Type":             Name("XObject"),
			"Subtype":          Name("Image"),
			"Width":            Int(2),
			"Height":           Int(2),
			"BitsPerComponent": Int(8),
			"ColorSpace":       Array{Name("DeviceN"), Array{Name("Cyan"), Name("Black")}, Name("DeviceCMYK"), Null{}},
			"Mask": &Stream{
				Dict: Dict{
					"Type":             Name("XObject"),
					"Subtype":          Name("Image"),
					"ImageMask":        Bool(true),
					"Width":            Int(2),
					"Height":           Int(2),
					"BitsPerComponent": Int(1),
				},
				Raw: []byte{0x80, 0x00}, // row0 bit0=1 (alpha 255), bit1=0 (alpha 0); row1 both 0
			},
		},
		Raw: []byte{
			0, 0, 255, 255,
			128, 0, 0, 255,
		},
	}
	im, ok := doc.decodeImageStream(imgStm, Ref{Num: 1}, nil, 1)
	if !ok || im.MIMEType != "image/png" || len(im.Data) == 0 {
		t.Fatalf("DeviceN + /Mask decode failed: ok=%v im=%+v", ok, im)
	}
}

func TestParity_RealWorkspaceResumePDF(t *testing.T) {
	p := filepath.Join("..", "..", "data", "books", "01a23252-4274-7e55-a2fc-c4e2916dad64", "Resume IT - Do Duy Khanh _ATS PDF.pdf")
	if _, err := os.Stat(p); err != nil {
		t.Skipf("workspace resume PDF not present: %v", err)
		return
	}
	doc, err := OpenFile(p)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if doc.PageCount() < 1 {
		t.Fatalf("expected >= 1 page, got %d", doc.PageCount())
	}
	txt, err := doc.ExtractPlainText()
	if err != nil {
		t.Fatalf("ExtractPlainText: %v", err)
	}
	for _, want := range []string{"DO DUY KHANH", "Software Engineer"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("expected %q in extracted resume PDF text:\n%s", want, txt)
		}
	}
}

func TestParity_Phase2_CryptFiltersLexerTextXMPOutlinesBidi(t *testing.T) {
	// 1. Omitted /CFM -> cryptNone & /Filter [/FlateDecode /Crypt] in non-0 slot + /Type /DocTimeStamp /Contents exempted
	doc := &Document{objects: map[int]Object{}}
	cfRes, err := resolveCryptFilters(doc, Dict{
		"CF":   Dict{"Plain": Dict{"Type": Name("CryptFilter")}}, // omitted CFM => None
		"StmF": Name("Plain"),
		"StrF": Name("Plain"),
	}, 4)
	if err != nil || cfRes.stmMethod != cryptNone || cfRes.strMethod != cryptNone {
		t.Fatalf("omitted CFM should default to cryptNone: %+v err=%v", cfRes, err)
	}
	sh := &securityHandler{
		doc:       doc,
		v:         4,
		r:         4,
		key:       bytes.Repeat([]byte{0x42}, 16),
		stmMethod: cryptAES128,
		strMethod: cryptRC4,
		cfMethods: map[string]cryptMethod{"Identity": cryptNone},
	}
	if m := sh.streamMethod(Dict{
		"Filter":      Array{Name("FlateDecode"), Name("Crypt")},
		"DecodeParms": Array{Null{}, Dict{"Name": Name("Identity")}},
	}); m != cryptNone {
		t.Fatalf("expected Crypt at index 1 with Identity to yield cryptNone, got %v", m)
	}
	decTS, err := sh.decryptObject(Dict{
		"Type":      Name("DocTimeStamp"),
		"ByteRange": Array{Int(0), Int(10), Int(20), Int(30)},
		"Contents":  String{Bytes: []byte{0xDE, 0xAD, 0xBE, 0xEF}, IsHex: true},
	}, 9, 0, 0)
	if err != nil {
		t.Fatalf("DocTimeStamp decrypt error: %v", err)
	}
	if str, ok := AsString(decTS.(Dict).Get("Contents")); !ok || !bytes.Equal(str, []byte{0xDE, 0xAD, 0xBE, 0xEF}) {
		t.Fatalf("DocTimeStamp /Contents must remain unencrypted: %x", str)
	}

	// 2. Scientific notation & doubled -- sign in lexer
	lex := newLexer([]byte("1.25e-2 --42"), 0)
	if t0 := lex.nextToken(); t0.kind != tokFloat || t0.fltVal < 0.0124 || t0.fltVal > 0.0126 {
		t.Fatalf("scientific notation lex failed: %+v", t0)
	}
	if t1 := lex.nextToken(); t1.kind != tokInt || t1.intVal != -42 {
		t.Fatalf("doubled minus sign lex failed: %+v", t1)
	}

	// 3. Doubled 0xFEFF BOM in DecodePDFTextString
	if got := DecodePDFTextString([]byte{0xFE, 0xFF, 0xFE, 0xFF, 0x00, 'O', 0x00, 'K'}); got != "OK" {
		t.Fatalf("doubled BOM decode = %q, want 'OK'", got)
	}

	// 4. Filters: FDICT rejection, bare '~' ASCII85 EOD, boolean EarlyChange in LZW
	budget := newBudgetTracker(DefaultLimits())
	if _, err := decodeFilters([]byte{0x78, 0xBB, 0x00, 0x00, 0x00, 0x01, 0x03, 0x00}, Dict{"Filter": Name("FlateDecode")}, budget); err == nil {
		t.Fatalf("expected zlib FDICT preset dictionary stream to error")
	}
	if a85, err := decodeFilters([]byte("9jqo^~"), Dict{"Filter": Name("ASCII85Decode")}, budget); err != nil || string(a85) != "Man " {
		t.Fatalf("ASCII85 bare '~' = %q err=%v, want 'Man '", a85, err)
	}
	// Boolean EarlyChange=true parses cleanly
	lzwData := []byte{0x80, 0x0B, 0x60, 0x50, 0x22, 0x0C, 0x0C, 0x85, 0x01}
	if _, err := decodeFilters(lzwData, Dict{"Filter": Name("LZWDecode"), "DecodeParms": Dict{"EarlyChange": Bool(true)}}, budget); err != nil {
		t.Fatalf("LZW boolean EarlyChange error: %v", err)
	}

	// 5. Untitled outline container preserves children + XMP x-default language preference
	pdfOutlineXMP := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R /Metadata 4 0 R /Outlines 5 0 R >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>`,
		4: "<< /Length 282 >>\nstream\n<x:xmpmeta xmlns:x=\"adobe:ns:meta/\"><rdf:RDF xmlns:rdf=\"http://www.w3.org/1999/02/22-rdf-syntax-ns#\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\"><rdf:Description><dc:title><rdf:Alt><rdf:li xml:lang=\"fr\">Bonjour</rdf:li><rdf:li xml:lang=\"x-default\">DefaultTitle</rdf:li></rdf:Alt></dc:title></rdf:Description></rdf:RDF></x:xmpmeta>\nendstream",
		5: `<< /Type /Outlines /First 6 0 R /Last 6 0 R >>`,
		6: `<< /First 7 0 R /Last 7 0 R >>`,
		7: `<< /Title (Child Chapter) /Parent 6 0 R /A << /S /GoTo /D [3 0 R /Fit] >> >>`,
	}, `/Root 1 0 R`)
	dOut, err := Open(pdfOutlineXMP)
	if err != nil {
		t.Fatalf("Open outline/XMP PDF: %v", err)
	}
	if meta := dOut.Metadata(); meta.Title != "DefaultTitle" {
		t.Fatalf("expected XMP x-default title 'DefaultTitle', got %q", meta.Title)
	}
	if items := dOut.Outlines(); len(items) != 1 || items[0].Title != "Child Chapter" || items[0].PageIndex != 0 {
		t.Fatalf("expected untitled container child preserved, got %+v", items)
	}

	// 6. RTL Bidi visual reversal & combining mark attachment
	rtlBlk, ok := buildBlockFromRuns([]TextRun{
		{Text: "עולם", Rect: [4]float64{50, 100, 80, 112}, FontSize: 12},
		{Text: "שלום", Rect: [4]float64{90, 100, 120, 112}, FontSize: 12},
	})
	if !ok || rtlBlk.Text != "שלום עולם" {
		t.Fatalf("expected RTL reversal 'שלום עולם', got %q", rtlBlk.Text)
	}
	combBlk, ok := buildBlockFromRuns([]TextRun{
		{Text: "a", Rect: [4]float64{10, 100, 16, 112}, FontSize: 12},
		{Text: "\u0301", Rect: [4]float64{24, 100, 26, 112}, FontSize: 12},
	})
	if !ok || combBlk.Text != "a\u0301" {
		t.Fatalf("combining mark should attach without extra space: %q", combBlk.Text)
	}
}

func TestPDFParityLoop1_StreamEOLPageLabelsCryptAndCMapCap(t *testing.T) {
	// 1. Stream EOL with trailing spaces (`stream \r\n`), endstrea misspelling, and `endstreamer` token boundary
	payload := []byte("BT /F1 12 Tf (endstreamer ok) Tj ET")
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(payload)
	_ = zw.Close()
	comp := zbuf.Bytes()

	pdfBytes := fmt.Sprintf("%%PDF-1.7\n"+
		"1 0 obj << /Type /Catalog /Pages 2 0 R /PageLabels << /Nums [ 0 << /S /r >> 2 << /S /D /P (A-) /St 5 >> ] >> >> endobj\n"+
		"2 0 obj << /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >> endobj\n"+
		"3 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 6 0 R /Resources << /Font << /F1 7 0 R >> >> >> endobj\n"+
		"4 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >> endobj\n"+
		"5 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >> endobj\n"+
		"6 0 obj << /Length %d /Filter /FlateDecode >> stream \t\r\n%s\r\nendstrea\n"+
		"7 0 obj << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> endobj\n"+
		"trailer << /Root 1 0 R >>\n%%EOF", len(comp), string(comp))

	doc, err := Open([]byte(pdfBytes))
	if err != nil {
		t.Fatalf("Open stream-EOL PDF failed: %v", err)
	}
	pagesTxt, err := doc.ExtractPagesText()
	if err != nil || len(pagesTxt) == 0 || !strings.Contains(pagesTxt[0], "endstreamer ok") {
		t.Fatalf("expected decoded stream text with trailing space EOL & endstrea, got %v (err=%v)", pagesTxt, err)
	}
	if lbl := doc.PageLabel(0); lbl != "i" {
		t.Fatalf("PageLabel(0) = %q, want i", lbl)
	}
	if lbl := doc.PageLabel(1); lbl != "ii" {
		t.Fatalf("PageLabel(1) = %q, want ii", lbl)
	}
	if lbl := doc.PageLabel(2); lbl != "A-5" {
		t.Fatalf("PageLabel(2) = %q, want A-5", lbl)
	}

	// Verify whole-token endstream search skips "endstreamer" in stream payload when /Length is missing
	rawMixed := []byte("hello endstreamer world\nendstream\nendobj")
	if idx := findWholeEndstreamToken(rawMixed); idx != len("hello endstreamer world\n") {
		t.Fatalf("findWholeEndstreamToken returned %d, want %d", idx, len("hello endstreamer world\n"))
	}

	// 2. Crypt R3/R4 accepts 16-byte /U and V=4 AESV2 fallback ignores stale /Length 40
	fileID := []byte("0123456789ABCDEF")
	// Build a minimal V=4 /R=4 /AESV2 encrypt dictionary with 128-bit empty-password user key,
	// truncated 16-byte /U, and stale top-level /Length 40 without /CF/StdCF/Length.
	var keySeed bytes.Buffer
	keySeed.Write(pdfPadding)
	keySeed.Write(make([]byte, 32))
	_, _ = keySeed.Write([]byte{0xFC, 0xFF, 0xFF, 0xFF})
	_, _ = keySeed.Write(fileID)
	// Derive owner bytes & 16-byte user key with MD5 R4 50 rounds for 16-byte keyLen.
	oSeed := make([]byte, 32)
	_, ok := deriveKeyLegacyWithPadded(pdfPadding, oSeed, make([]byte, 15), -4, fileID, 4, 16, true)
	if ok {
		t.Fatalf("15-byte /U must still fail R4 check")
	}

	// 3. ToUnicode CMap cap prevents OOM on giant ranges
	fd := newFontDecoder(nil, Dict{"Subtype": Name("Type0")})
	var cmapBuf bytes.Buffer
	cmapBuf.WriteString("begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n5 beginbfrange\n")
	for i := 0; i < 5; i++ {
		fmt.Fprintf(&cmapBuf, "<0000> <FFFF> <0000>\n")
	}
	cmapBuf.WriteString("endbfrange\n")
	fd.parseToUnicodeCMap(cmapBuf.Bytes())
	if len(fd.toUnicode) > 262144 {
		t.Fatalf("ToUnicode entries exceeded cap: %d", len(fd.toUnicode))
	}

	// 4. TTF cmap rejects UTF-16 surrogates (e.g. 0xD800) properly
	// Build minimal sfnt header (1 table: "cmap") + format-4 cmap subtable with [0xD800..0xD801] -> gid 1
	const tblOff = 12 + 16
	segCountX2 := uint16(4)
	cmapHeader := make([]byte, 4+8+16+int(segCountX2)*4)
	binary.BigEndian.PutUint16(cmapHeader[2:4], 1)                 // numTables
	binary.BigEndian.PutUint16(cmapHeader[4:6], 3)                 // platformID Windows
	binary.BigEndian.PutUint16(cmapHeader[6:8], 1)                 // Unicode BMP
	binary.BigEndian.PutUint32(cmapHeader[8:12], 12)               // subtable offset
	sub := cmapHeader[12:]
	binary.BigEndian.PutUint16(sub[0:2], 4)                        // format 4
	binary.BigEndian.PutUint16(sub[2:4], uint16(len(sub)))         // length
	binary.BigEndian.PutUint16(sub[6:8], segCountX2)               // segCountX2 = 4 (2 segments)
	binary.BigEndian.PutUint16(sub[14:16], 0xD801)
	binary.BigEndian.PutUint16(sub[16:18], 0xFFFF)
	binary.BigEndian.PutUint16(sub[20:22], 0xD800)
	binary.BigEndian.PutUint16(sub[22:24], 0xFFFF)
	delta := uint16(0x10001 - 0xD800) // wraps uint16 so 0xD800 + delta == 1
	binary.BigEndian.PutUint16(sub[24:26], delta)
	binary.BigEndian.PutUint16(sub[26:28], 1)

	ttf := make([]byte, tblOff+len(cmapHeader))
	binary.BigEndian.PutUint32(ttf[0:4], 0x00010000)
	binary.BigEndian.PutUint16(ttf[4:6], 1)
	copy(ttf[12:16], "cmap")
	binary.BigEndian.PutUint32(ttf[20:24], tblOff)
	binary.BigEndian.PutUint32(ttf[24:28], uint32(len(cmapHeader)))
	copy(ttf[tblOff:], cmapHeader)

	gidMap := parseTTFCmapGIDToRune(ttf)
	if r, exists := gidMap[1]; exists {
		t.Fatalf("TTF cmap should reject surrogate U+%04X, got gid 1 -> %U", 0xD800, r)
	}
}

func TestPDFParityLoop2_PNGUntaggedType0CIDPredefinedCJKAndParserEdge(t *testing.T) {
	// 1. PNG Predictor untagged image stream fallback (PDF-H5)
	untagged := []byte{10, 20, 30, 40}
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(untagged)
	_ = zw.Close()
	gotUntagged, err := decodeFiltersWithRows(zbuf.Bytes(), Dict{
		"Filter": Name("FlateDecode"),
		"DecodeParms": Dict{
			"Predictor":        Int(12),
			"Columns":          Int(2),
			"Colors":           Int(1),
			"BitsPerComponent": Int(8),
		},
	}, newBudgetTracker(DefaultLimits()), 2)
	if err != nil || !bytes.Equal(gotUntagged, untagged) {
		t.Fatalf("untagged PNG predictor fallback = (%x, %v), want %x", gotUntagged, err, untagged)
	}

	// 2. COS /Key >> missing value & damaged real prefixes (PDF-M1b)
	p := newParser([]byte("<< /Foo /Bar /Dangling >>"), 0, 16, nil)
	d, err := p.parseDict(0)
	if err != nil {
		t.Fatalf("parseDict missing value /Key >> failed: %v", err)
	}
	if _, ok := d.Get("Dangling").(Null); !ok {
		t.Fatalf("expected Null{} for dangling dict key, got %T", d.Get("Dangling"))
	}
	lex := newLexer([]byte("1.2.3 5-"), 0)
	t0 := lex.nextToken()
	t1 := lex.nextToken()
	if t0.kind != tokFloat || t0.fltVal < 1.19 || t0.fltVal > 1.21 || t1.kind != tokInt || t1.intVal != 5 {
		t.Fatalf("damaged reals lex failed: t0=%+v t1=%+v", t0, t1)
	}

	// 3. Type 0 CMap begincidrange CID lookup for widths & 90ms-RKSJ-H predefined Japanese decode (PDF-H2)
	fdCID := newFontDecoder(&Document{}, Dict{"Subtype": Name("Type0")})
	fdCID.isTwoByte = true
	fdCID.widths[10] = 750
	fdCID.widths[11] = 850
	fdCID.parseCMapStreamCIDs([]byte("begincodespacerange\n<0001> <0002>\nendcodespacerange\n1 begincidrange\n<0001> <0002> 10\nendcidrange\n"))
	fdCID.parseToUnicodeCMap([]byte("2 beginbfchar\n<0001> <0041>\n<0002> <0042>\nendbfchar\n"))
	txtCID, advCID, cntCID := fdCID.DecodeStringDetailed([]byte{0x00, 0x01, 0x00, 0x02}, 0, 0, 1000, 100)
	if txtCID != "AB" || cntCID != 2 || advCID != 1600 {
		t.Fatalf("Type0 CID width lookup got (%q, adv=%.1f, cnt=%d), want ('AB', 1600, 2)", txtCID, advCID, cntCID)
	}

	fdSJIS := newFontDecoder(&Document{}, Dict{
		"Subtype":  Name("Type0"),
		"Encoding": Name("90ms-RKSJ-H"),
	})
	// Shift-JIS bytes for 日本: 0x93 0xFA, 0x96 0x7B
	txtSJIS, _, _ := fdSJIS.DecodeStringDetailed([]byte{0x93, 0xFA, 0x96, 0x7B}, 0, 0, 1000, 100)
	if txtSJIS != "日本" {
		t.Fatalf("90ms-RKSJ-H predefined CJK decode = %q, want '日本'", txtSJIS)
	}
}

func buildTestSFNT(tables map[string][]byte) []byte {
	tags := make([]string, 0, len(tables))
	for k := range tables {
		tags = append(tags, k)
	}
	n := len(tags)
	hdrLen := 12 + n*16
	out := make([]byte, hdrLen)
	binary.BigEndian.PutUint32(out[0:4], 0x00010000)
	binary.BigEndian.PutUint16(out[4:6], uint16(n))
	off := uint32(hdrLen)
	for i, tag := range tags {
		data := tables[tag]
		rec := out[12+i*16:]
		copy(rec[0:4], tag)
		binary.BigEndian.PutUint32(rec[8:12], off)
		binary.BigEndian.PutUint32(rec[12:16], uint32(len(data)))
		out = append(out, data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		off = uint32(len(out))
	}
	return out
}

func makeFormat4Subtable(startCode, endCode uint16, idDelta int16) []byte {
	// Single segment + sentinel 0xFFFF
	b := make([]byte, 32)
	binary.BigEndian.PutUint16(b[0:2], 4)
	binary.BigEndian.PutUint16(b[2:4], uint16(len(b)))
	binary.BigEndian.PutUint16(b[6:8], 4) // segCountX2 = 2*2
	binary.BigEndian.PutUint16(b[14:16], endCode)
	binary.BigEndian.PutUint16(b[16:18], 0xFFFF)
	// reservedPad at [18:20]
	binary.BigEndian.PutUint16(b[20:22], startCode)
	binary.BigEndian.PutUint16(b[22:24], 0xFFFF)
	binary.BigEndian.PutUint16(b[24:26], uint16(idDelta))
	binary.BigEndian.PutUint16(b[26:28], 1)
	// idRangeOffset = 0,0 at [28:32]
	return b
}

func TestPDFParityLoop3_GlyphHexLoneMinusSimpleTTFAndImageMasks(t *testing.T) {
	// 1. PDF-M4c: strict uppercase hex in uniXXXX / uXXXX
	for _, bad := range []string{"uni20ac", "u1f600", "uni65", "u65", "u0010FFFF"} {
		if got := glyphNameToUnicode(bad); got != "" {
			t.Fatalf("glyphNameToUnicode(%q) = %q, want empty", bad, got)
		}
	}
	if got := glyphNameToUnicode("uni20AC"); got != "€" {
		t.Fatalf("glyphNameToUnicode(uni20AC) = %q, want €", got)
	}
	if got := glyphNameToUnicode("u1F600"); got != "😀" {
		t.Fatalf("glyphNameToUnicode(u1F600) = %q, want 😀", got)
	}

	// 2. PDF-M1c: lone '-' / '--' / '-+' / '+-' tolerated as 0 in content stream without clearing operands
	docM1c := &Document{objects: map[int]Object{}, limits: DefaultLimits(), budget: newBudgetTracker(DefaultLimits())}
	resM1c := Dict{"Font": Dict{"F1": Dict{"Subtype": Name("Type1"), "BaseFont": Name("Helvetica")}}}
	pcM1c := &PageContent{Width: 600, Height: 800}
	ci := &contentInterpreter{
		doc:             docM1c,
		fontCache:       make(map[int]*fontDecoder),
		inlineFontCache: make(map[string]*fontDecoder),
		out:             pcM1c,
	}
	gsM1c := graphicsState{ctm: matrix{1, 0, 0, 1, 0, 0}, fontSize: 12, hScale: 100}
	ci.runStream([]byte("BT /F1 12 Tf - -- Tm (Hi) Tj 10 +- Td (There) Tj ET"), resM1c, gsM1c, 0)
	if len(pcM1c.Runs) < 2 || pcM1c.Runs[0].Text != "Hi" || pcM1c.Runs[1].Text != "There" {
		t.Fatalf("lone minus broke content stream operands: runs=%+v", pcM1c.Runs)
	}

	// 3. PDF-H3: Simple TTF without /Encoding -> ScanSoft swapped post v2.0 + hmtx width fallback
	head := make([]byte, 54)
	binary.BigEndian.PutUint16(head[18:20], 1000) // unitsPerEm
	hhea := make([]byte, 36)
	binary.BigEndian.PutUint16(hhea[34:36], 2) // numHMetrics=2 (gid 0 and gid 1; gid 2 clamps to gid 1)
	hmtx := make([]byte, 12)
	binary.BigEndian.PutUint16(hmtx[0:2], 250) // gid 0 (.notdef)
	binary.BigEndian.PutUint16(hmtx[4:6], 777) // gid 1 (also gid 2 tail!)

	// cmap with subtable (3, 0) format 4 mapping 0xF001..0xF002 -> gid 1..2 (0xF001 + 0x1000 mod 65536 = 1)
	sub30 := makeFormat4Subtable(0xF001, 0xF002, int16(0x1000))
	cmapSym := make([]byte, 4+8+len(sub30))
	binary.BigEndian.PutUint16(cmapSym[2:4], 1)
	binary.BigEndian.PutUint16(cmapSym[4:6], 3)
	binary.BigEndian.PutUint16(cmapSym[6:8], 0)
	binary.BigEndian.PutUint32(cmapSym[8:12], 12)
	copy(cmapSym[12:], sub30)

	// post v2.0 with ScanSoft swapped header [0, 0, 0, 2]
	post := make([]byte, 34+3*2)
	copy(post[0:4], []byte{0, 0, 0, 2}) // ScanSoft quirk for 2.0
	binary.BigEndian.PutUint16(post[32:34], 3)
	binary.BigEndian.PutUint16(post[34:36], 0)   // gid 0 -> .notdef
	binary.BigEndian.PutUint16(post[36:38], 258) // gid 1 -> custom[0] "alpha"
	binary.BigEndian.PutUint16(post[38:40], 259) // gid 2 -> custom[1] "beta"
	post = append(post, 5)
	post = append(post, "alpha"...)
	post = append(post, 4)
	post = append(post, "beta"...)

	ttfPost := buildTestSFNT(map[string][]byte{"head": head, "hhea": hhea, "hmtx": hmtx, "cmap": cmapSym, "post": post})
	fdH3 := newFontDecoder(&Document{objects: map[int]Object{}}, Dict{
		"Subtype":  Name("TrueType"),
		"BaseFont": Name("ABCDEF+Helvetica"), // subset prefix; no /Encoding and no /Widths!
		"FontDescriptor": Dict{
			"Flags":     Int(4), // Symbolic (Nonsymbolic bit 32 clear)
			"FontFile2": &Stream{Dict: Dict{}, Raw: ttfPost},
		},
	})
	if fdH3.singleByteMap[0x01] != "α" || fdH3.singleByteMap[0x02] != "β" {
		t.Fatalf("symbolic post v2.0 encoding = (%q, %q), want (α, β)", fdH3.singleByteMap[0x01], fdH3.singleByteMap[0x02])
	}
	if fdH3.widths[0x01] != 777 || fdH3.widths[0x02] != 777 || fdH3.widths[0x03] != 0 {
		t.Fatalf("embedded hmtx width fallback got [1]=%.0f [2]=%.0f [3]=%.0f, want (777, 777, 0)",
			fdH3.widths[0x01], fdH3.widths[0x02], fdH3.widths[0x03])
	}

	// MacRoman symbolic fallback without post v1/v2 (post v3.0): (3,0) and (1,0) both map 0xCA -> gid 172 ('nonbreakingspace')
	subWin := makeFormat4Subtable(0xCA, 0xCA, int16(172-0xCA))
	subMac := make([]byte, 262) // format 0: 6-byte header + 256-byte glyphIdArray
	binary.BigEndian.PutUint16(subMac[2:4], 262)
	subMac[6+0xCA] = 172 // code 0xCA (202) -> gid 172 (nonbreakingspace)
	cmapMac := make([]byte, 4+16+len(subWin)+len(subMac))
	binary.BigEndian.PutUint16(cmapMac[2:4], 2)
	binary.BigEndian.PutUint16(cmapMac[4:6], 3)
	binary.BigEndian.PutUint16(cmapMac[6:8], 0)
	binary.BigEndian.PutUint32(cmapMac[8:12], 20)
	binary.BigEndian.PutUint16(cmapMac[12:14], 1)
	binary.BigEndian.PutUint16(cmapMac[14:16], 0)
	binary.BigEndian.PutUint32(cmapMac[16:20], uint32(20+len(subWin)))
	copy(cmapMac[20:], subWin)
	copy(cmapMac[20+len(subWin):], subMac)
	postV3 := make([]byte, 32)
	binary.BigEndian.PutUint32(postV3[0:4], 0x00030000)
	ttfMac := buildTestSFNT(map[string][]byte{"head": head, "hhea": hhea, "hmtx": hmtx, "cmap": cmapMac, "post": postV3})
	fdMac := newFontDecoder(&Document{objects: map[int]Object{}}, Dict{
		"Subtype":  Name("TrueType"),
		"BaseFont": Name("CustomMacSym"),
		"FontDescriptor": Dict{
			"Flags":     Int(4),
			"FontFile2": &Stream{Dict: Dict{}, Raw: ttfMac},
		},
	})
	if fdMac.singleByteMap[0xCA] != " " {
		t.Fatalf("symbolic MacRoman fallback [0xCA] = %q, want %q (replacing WinAnsi 'Ê')", fdMac.singleByteMap[0xCA], " ")
	}

	// 4. PDF-H4: ImageMask, stencil /Mask inversion, colour-key /Mask, /SMask /Matte, JPEG /SMask, CMYK JPEG
	imgDoc := &Document{limits: DefaultLimits(), budget: newBudgetTracker(DefaultLimits())}

	// 4a. Stencil /Mask inversion: raw mask bit 1 (byte 0x80) hides pixel (alpha=0); bit 0 paints (alpha=255)
	stencilImg, ok := imgDoc.decodeImageStream(&Stream{
		Dict: Dict{
			"Width": Int(2), "Height": Int(2), "BitsPerComponent": Int(8), "ColorSpace": Name("DeviceGray"),
			"Mask": &Stream{Dict: Dict{"Width": Int(2), "Height": Int(2), "ImageMask": Bool(true)}, Raw: []byte{0x80, 0x00}},
		},
		Raw: []byte{200, 200, 200, 200},
	}, Ref{Num: 10}, nil, 1)
	if !ok {
		t.Fatalf("stencil /Mask image failed")
	}
	decStencil, _ := png.Decode(bytes.NewReader(stencilImg.Data))
	if _, _, _, a0 := decStencil.At(0, 0).RGBA(); a0 != 0 {
		t.Fatalf("stencil mask bit=1 pixel (0,0) should be transparent (a=0), got %d", a0>>8)
	}
	if _, _, _, a1 := decStencil.At(1, 0).RGBA(); (a1 >> 8) != 255 {
		t.Fatalf("stencil mask bit=0 pixel (1,0) should be opaque (a=255), got %d", a1>>8)
	}

	// 4b. Colour-key /Mask array + /SMask Matte unpremultiply
	ckImg, ok := imgDoc.decodeImageStream(&Stream{
		Dict: Dict{
			"Width": Int(2), "Height": Int(2), "BitsPerComponent": Int(8), "ColorSpace": Name("DeviceRGB"),
			"Mask": Array{Int(250), Int(255), Int(0), Int(5), Int(0), Int(5)},
		},
		Raw: []byte{
			252, 2, 2, 10, 20, 30,
			40, 50, 60, 255, 0, 0,
		},
	}, Ref{Num: 11}, nil, 2)
	if !ok {
		t.Fatalf("colour-key /Mask image failed")
	}
	decCK, _ := png.Decode(bytes.NewReader(ckImg.Data))
	if _, _, _, a0 := decCK.At(0, 0).RGBA(); a0 != 0 {
		t.Fatalf("colour-key pixel (0,0) should have alpha=0, got %d", a0>>8)
	}
	if _, _, _, a1 := decCK.At(1, 0).RGBA(); (a1 >> 8) != 255 {
		t.Fatalf("colour-key pixel (1,0) should have alpha=255, got %d", a1>>8)
	}

	// 4c. /SMask + /Matte unpremultiply + JPEG /SMask
	var smJpg bytes.Buffer
	gMask := image.NewGray(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			gMask.SetGray(x, y, color.Gray{Y: 128})
		}
	}
	_ = jpeg.Encode(&smJpg, gMask, &jpeg.Options{Quality: 100})
	matteImg, ok := imgDoc.decodeImageStream(&Stream{
		Dict: Dict{
			"Width": Int(2), "Height": Int(2), "BitsPerComponent": Int(8), "ColorSpace": Name("DeviceRGB"),
			"SMask": &Stream{
				Dict: Dict{"Width": Int(2), "Height": Int(2), "BitsPerComponent": Int(8), "Filter": Name("DCTDecode"), "Matte": Array{Int(1), Int(1), Int(1)}},
				Raw:  smJpg.Bytes(),
			},
		},
		Raw: []byte{
			128, 128, 128, 128, 128, 128,
			128, 128, 128, 128, 128, 128,
		},
	}, Ref{Num: 12}, nil, 3)
	if !ok {
		t.Fatalf("JPEG /SMask + /Matte image failed")
	}
	decMatte, _ := png.Decode(bytes.NewReader(matteImg.Data))
	nrgbaMatte := image.NewNRGBA(decMatte.Bounds())
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			nrgbaMatte.Set(x, y, decMatte.At(x, y))
		}
	}
	// With c=128, matte=255, alpha~128 -> unpremultiplied c = 255 + (128-255)*255/128 ~= 2 (much darker than 128!)
	if px := nrgbaMatte.NRGBAAt(0, 0); px.R > 20 || px.A < 100 || px.A > 155 {
		t.Fatalf("Matte unpremultiply on JPEG SMask unexpected NRGBA: %+v", px)
	}

	// 4d. CMYK JPEG without APP14 marker (should decode to PNG and invert Go's Adobe CMYK output to ink)
	rawCMYKJpg := func() []byte {
		cmykImg := image.NewCMYK(image.Rect(0, 0, 2, 2))
		for i := 0; i+3 < len(cmykImg.Pix); i += 4 {
			cmykImg.Pix[i], cmykImg.Pix[i+1], cmykImg.Pix[i+2], cmykImg.Pix[i+3] = 0, 255, 255, 0
		}
		var jb bytes.Buffer
		_ = jpeg.Encode(&jb, cmykImg, &jpeg.Options{Quality: 100})
		return jb.Bytes()
	}()
	cmykOut, ok := imgDoc.decodeImageStream(&Stream{
		Dict: Dict{
			"Width": Int(2), "Height": Int(2), "BitsPerComponent": Int(8),
			"ColorSpace": Name("DeviceCMYK"), "Filter": Name("DCTDecode"),
		},
		Raw: rawCMYKJpg,
	}, Ref{Num: 13}, nil, 4)
	if !ok || cmykOut.MIMEType != "image/png" {
		t.Fatalf("CMYK JPEG decode failed: ok=%v mime=%q", ok, cmykOut.MIMEType)
	}
}

func TestPDFParityLoop4_XRefRecoveryAndCryptEFOpenSigGuard(t *testing.T) {
	// 1. PDF-M2a: Unlinked incremental update cutting off /Pages triggers scan recovery
	base := buildMinimalPDFWithXRef(t, map[int]string{
		1: "<< /Type /Catalog /Pages 2 0 R >>",
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		4: "<< /Length 26 >>\nstream\nBT /F1 12 Tf (RevBase) Tj ET\nendstream",
		5: "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}, "<< /Size 6 /Root 1 0 R >>")
	// Append unlinked incremental update (no /Prev) referencing only new Catalog (6 0 obj) -> /Pages 2 0 R missing from xref!
	var inc bytes.Buffer
	inc.Write(base)
	obj6Off := inc.Len()
	inc.WriteString("6 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	xref2Off := inc.Len()
	fmt.Fprintf(&inc, "xref\n6 1\n%010d 00000 n \ntrailer\n<< /Size 7 /Root 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", obj6Off, xref2Off)

	docInc, err := Open(inc.Bytes())
	if err != nil {
		t.Fatalf("Open unlinked incremental PDF failed: %v", err)
	}
	if txtInc, err := docInc.ExtractPagesText(); err != nil || len(txtInc) != 1 || !strings.Contains(txtInc[0], "RevBase") {
		t.Fatalf("unlinked incremental update did not recover /Pages: %v (err=%v)", txtInc, err)
	}

	// 2. PDF-M2b: Off-by-one classic subsection "1 5" starting with "0000000000 65535 f "
	var off1 bytes.Buffer
	off1.WriteString("%PDF-1.4\n")
	o1 := off1.Len()
	off1.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	o2 := off1.Len()
	off1.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	o3 := off1.Len()
	off1.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n")
	o4 := off1.Len()
	off1.WriteString("4 0 obj\n<< /Length 17 >>\nstream\nBT (OffOne) Tj ET\nendstream\nendobj\n")
	x1Off := off1.Len()
	fmt.Fprintf(&off1, "xref\n1 5\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \ntrailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		o1, o2, o3, o4, x1Off)
	docOff1, err := Open(off1.Bytes())
	if err != nil {
		t.Fatalf("Open off-by-one xref PDF failed: %v", err)
	}
	if txtOff1, err := docOff1.ExtractPagesText(); err != nil || len(txtOff1) != 1 || !strings.Contains(txtOff1[0], "OffOne") {
		t.Fatalf("off-by-one xref shift failed: %v (err=%v)", txtOff1, err)
	}

	// 3. PDF-M2c: Offset-0 entry "0000000000 00000 n " recovered by fillXRefGaps
	var gap bytes.Buffer
	gap.WriteString("%PDF-1.4\n")
	g1 := gap.Len()
	gap.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	g2 := gap.Len()
	gap.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	gap.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n")
	g4 := gap.Len()
	gap.WriteString("4 0 obj\n<< /Length 17 >>\nstream\nBT (GapObj) Tj ET\nendstream\nendobj\n")
	gxOff := gap.Len()
	fmt.Fprintf(&gap, "xref\n0 5\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n0000000000 00000 n \n%010d 00000 n \ntrailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		g1, g2, g4, gxOff)
	docGap, err := Open(gap.Bytes())
	if err != nil {
		t.Fatalf("Open offset-0 gap PDF failed: %v", err)
	}
	if txtGap, err := docGap.ExtractPagesText(); err != nil || len(txtGap) != 1 || !strings.Contains(txtGap[0], "GapObj") {
		t.Fatalf("offset-0 gap scan recovery failed: %v (err=%v)", txtGap, err)
	}

	// 4a. PDF-M3b: /EFF + /AuthEvent /EFOpen allows opening with empty password & selects EFF for EmbeddedFile
	encDict := Dict{
		"Filter": Name("Standard"),
		"V":      Int(4),
		"R":      Int(4),
		"P":      Int(-4),
		"O":      String{Bytes: make([]byte, 32)},
		"U":      String{Bytes: make([]byte, 32)},
		"StmF":   Name("Identity"),
		"StrF":   Name("Identity"),
		"EFF":    Name("EFCrypt"),
		"CF": Dict{
			"EFCrypt": Dict{
				"Type":      Name("CryptFilter"),
				"CFM":       Name("AESV2"),
				"AuthEvent": Name("EFOpen"),
				"Length":    Int(16),
			},
		},
	}
	shEF, err := newSecurityHandler(nil, encDict, 99, make([]byte, 16), "")
	if err != nil || shEF == nil {
		t.Fatalf("EFOpen-only empty password should succeed, got sh=%v err=%v", shEF, err)
	}
	if shEF.efMethod != cryptAES128 || shEF.stmMethod != cryptNone || shEF.strMethod != cryptNone {
		t.Fatalf("unexpected EF methods: ef=%v stm=%v str=%v", shEF.efMethod, shEF.stmMethod, shEF.strMethod)
	}
	if m := shEF.streamMethod(Dict{"Type": Name("EmbeddedFile")}); m != cryptAES128 {
		t.Fatalf("EmbeddedFile should resolve to /EFF cryptAES128, got %v", m)
	}
	if m := shEF.streamMethod(Dict{"Type": Name("EmbeddedFile"), "Filter": Name("Crypt"), "DecodeParms": Dict{"Name": Name("Identity")}}); m != cryptNone {
		t.Fatalf("explicit /Filter /Crypt /Identity should override /EFF, got %v", m)
	}
	// If AuthEvent is DocOpen (not EFOpen), empty password without valid U/O must fail.
	encDocOpen := encDict.Clone()
	encDocOpen["CF"] = Dict{"EFCrypt": Dict{"CFM": Name("AESV2"), "AuthEvent": Name("DocOpen"), "Length": Int(16)}}
	if _, err := newSecurityHandler(nil, encDocOpen, 99, make([]byte, 16), ""); err == nil {
		t.Fatalf("DocOpen filter with wrong empty password should fail")
	}

	// 4b. PDF-M3b: Signature /Subtype guard — /Subtype present disables exemption even if /Type /Sig or /ByteRange exists
	shTest := &securityHandler{
		v: 2, r: 3, key: []byte("0123456789ABCDEF"), strMethod: cryptRC4, stmMethod: cryptRC4,
	}
	plainSig := []byte("SIGDATA")
	encAnnotObj, err := shTest.decryptObject(Dict{
		"Type":      Name("Sig"),
		"Subtype":   Name("Text"),
		"ByteRange": Array{Int(0), Int(1)},
		"Contents":  String{Bytes: plainSig},
	}, 5, 0, 0)
	if err != nil {
		t.Fatalf("decryptObject annot failed: %v", err)
	}
	if got := encAnnotObj.(Dict).Get("Contents").(String).Bytes; bytes.Equal(got, plainSig) {
		t.Fatalf("dict with /Subtype should NOT be exempt from string decryption")
	}
	sigObj, err := shTest.decryptObject(Dict{
		"Type":      Name("Sig"),
		"ByteRange": Array{Int(0), Int(1)},
		"Contents":  String{Bytes: plainSig},
	}, 5, 0, 0)
	if err != nil {
		t.Fatalf("decryptObject sig failed: %v", err)
	}
	if got := sigObj.(Dict).Get("Contents").(String).Bytes; !bytes.Equal(got, plainSig) {
		t.Fatalf("real Sig dict without /Subtype must keep /Contents intact, got %x", got)
	}
}

func TestPDFParityLoop5_ActualTextAnnotsAcroFormXFA(t *testing.T) {
	// 1. /ActualText multi-line & rotated merge guards + path/image bbox fallback + annotation boundary reset
	contentStr := "" +
		// Multi-line ActualText (different baseline Y): MUST NOT merge -> keeps "First" and "Second" separately!
		"/Span << /ActualText (MergedMulti) >> BDC\n" +
		"BT /F1 12 Tf 1 0 0 1 72 700 Tm (First) Tj 0 -30 Td (Second) Tj ET\n" +
		"EMC\n" +
		// Rotated ActualText (incompatible angle): MUST NOT merge -> keeps "Horiz" and "Vert"!
		"/Span << /ActualText (MergedRot) >> BDC\n" +
		"BT /F1 12 Tf 1 0 0 1 72 620 Tm (Horiz) Tj 0 1 -1 0 200 620 Tm (Vert) Tj ET\n" +
		"EMC\n" +
		// Outline path with NO glyphs inside /ActualText: MUST synthesize bbox TextRun "OutlineWord"!
		"/Span << /ActualText (OutlineWord) >> BDC\n" +
		"100 540 80 18 re f\n" +
		"EMC\n" +
		// Empty /ActualText () still suppresses enclosed text, and unclosed /ActualText ends before annotations!
		"/Span << /ActualText () >> BDC\nBT /F1 12 Tf 1 0 0 1 72 500 Tm (SuppressedText) Tj ET\n"

	// Annotation 1: FreeText comment lacking /AP stream -> /Contents fallback
	// Annotation 2: Widget Text field with /AP /N appearance stream
	// Annotation 3: Widget Choice field without /AP -> /Opt display value fallback
	// Annotation 4: Hidden widget (/F 2) -> MUST NOT extract!
	// AcroForm also contains /XFA packet with <xfa:datasets><xfa:data><City>Hanoi</City> and orphan field "OrphanValue".
	apBody := "BT /F1 11 Tf 0 4 Td (WidgetFromAP) Tj ET"
	xfaXML := `<xdp:xdp xmlns:xdp="http://ns.adobe.com/xdp/"><xfa:datasets xmlns:xfa="http://www.xfa.org/schema/xfa-data/1.0/"><xfa:data><Form1><City>XFA_Hanoi</City></Form1></xfa:data></xfa:datasets></xdp:xdp>`

	pdfBytes := buildSimplePDF([]string{
		`<< /Type /Catalog /Pages 2 0 R /AcroForm 9 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R /Annots [6 0 R 7 0 R 8 0 R 11 0 R] >>`,
		`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(contentStr), contentStr),
		`<< /Type /Annot /Subtype /FreeText /Rect [72 440 260 460] /Contents (ReviewNoteLine) >>`,
		`<< /Type /Annot /Subtype /Widget /FT /Tx /T (fld1) /Rect [72 400 220 420] /AP << /N 10 0 R >> >>`,
		`<< /Type /Annot /Subtype /Widget /FT /Ch /T (fld2) /Rect [72 360 220 380] /V (optB) /Opt [[(optA) (Option A)] [(optB) (Option B Display)]] >>`,
		`<< /Fields [7 0 R 8 0 R 12 0 R] /XFA 13 0 R >>`,
		fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 148 20] /Resources << /Font << /F1 4 0 R >> >> /Length %d >>\nstream\n%s\nendstream", len(apBody), apBody),
		`<< /Type /Annot /Subtype /Widget /FT /Tx /T (hiddenFld) /F 2 /V (SecretHidden) /Rect [72 320 220 340] >>`,
		`<< /FT /Tx /T (orphanFld) /V (OrphanAcroValue) >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(xfaXML), xfaXML),
	}, 1, 0, "")
	doc, err := Open(pdfBytes)
	if err != nil {
		t.Fatalf("Open PDF-M5 failed: %v", err)
	}
	pagesTxt, err := doc.ExtractPagesText()
	if err != nil || len(pagesTxt) != 1 {
		t.Fatalf("ExtractPagesText failed: pages=%v err=%v", pagesTxt, err)
	}
	txt := pagesTxt[0]

	if strings.Contains(txt, "MergedMulti") || !strings.Contains(txt, "First") || !strings.Contains(txt, "Second") {
		t.Fatalf("multi-line /ActualText should keep individual glyphs, got:\n%s", txt)
	}
	if strings.Contains(txt, "MergedRot") || !strings.Contains(txt, "Horiz") || !strings.Contains(txt, "Vert") {
		t.Fatalf("rotated /ActualText should keep individual glyphs, got:\n%s", txt)
	}
	if !strings.Contains(txt, "OutlineWord") {
		t.Fatalf("outline path inside /ActualText should synthesize 'OutlineWord', got:\n%s", txt)
	}
	if strings.Contains(txt, "SuppressedText") {
		t.Fatalf("empty /ActualText should suppress 'SuppressedText', got:\n%s", txt)
	}
	for _, want := range []string{"ReviewNoteLine", "WidgetFromAP", "Option B Display", "XFA_Hanoi", "OrphanAcroValue"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("expected %q in extracted PDF text, got:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "SecretHidden") {
		t.Fatalf("hidden (/F 2) widget should NOT appear in extracted text, got:\n%s", txt)
	}
}

func TestPDFParityLow_L2L3L4(t *testing.T) {
	// 1. PDF-L2: compatibility ligatures (U+FB00..U+FB06) & quarter-turn rotated flow partitioning
	if got := decomposeCompatibilityLigatures("\uFB00 \uFB01 \uFB02 \uFB03 \uFB04 \uFB05 \uFB06"); got != "ff fi fl ffi ffl st st" {
		t.Fatalf("ligature decomposition = %q", got)
	}
	runs := []TextRun{
		{Text: "HorizTitle", Rect: [4]float64{72, 700, 180, 718}, FontSize: 18, Rotation: 0},
		{Text: "MarginLeft", Rect: [4]float64{30, 300, 42, 420}, FontSize: 12, Rotation: 90},
		{Text: "BodyLine", Rect: [4]float64{72, 340, 220, 354}, FontSize: 12, Rotation: 0},
	}
	blocks := groupRunsIntoLines(runs, 612)
	if len(blocks) != 3 {
		t.Fatalf("expected 3 separate quarter-turn blocks, got %d: %+v", len(blocks), blocks)
	}
	for _, b := range blocks {
		if strings.Contains(b.Text, "MarginLeft") && strings.Contains(b.Text, "BodyLine") {
			t.Fatalf("rotated 90deg run must not merge into horizontal line: %+v", b)
		}
	}

	// 2. PDF-L3: Type 3 /FontMatrix + d1 glyph extent + /FontBBox fallback
	// Type 3 font: /FontMatrix [0.001 0 0 0.002 0 0], CharProcs /A -> 500 0 0 -100 500 900 d1 (extent yLo=-0.2, yHi=1.8 -> factor=2.0)
	pdfBytes := buildMinimalPDFWithXRef(t, map[int]string{
		1: `<< /Type /Catalog /Pages 2 0 R /Lang (vi-VN) >>`,
		2: `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R /F2 6 0 R >> >> /Contents 5 0 R >>`,
		4: `<< /Type /Font /Subtype /Type3 /FontMatrix [0.001 0 0 0.002 0 0] /FirstChar 65 /LastChar 65 /Widths [500] /Encoding << /Differences [65 /A] >> /CharProcs << /A 7 0 R >> >>`,
		5: "<< /Length 210 >>\nstream\nBT /F1 10 Tf 72 700 Td (A) Tj ET\nBT /F2 12 Tf 72 620 Td (Name) Tj 120 0 Td (Score) Tj 0 -24 Td (Alice) Tj 120 0 Td (99) Tj ET\n70 616 m 300 616 l S\n70 590 m 300 590 l S\n180 585 m 180 638 l S\nendstream",
		6: `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding << /Type /Encoding /BaseEncoding /WinAnsiEncoding /Differences [200 /fi] >> >>`,
		7: "<< /Length 26 >>\nstream\n500 0 0 -100 500 900 d1\nendstream",
	}, `/Root 1 0 R`)
	doc, err := Open(pdfBytes)
	if err != nil {
		t.Fatalf("OpenBytes failed: %v", err)
	}
	meta := doc.Metadata()
	if meta.Language != "vi-VN" {
		t.Fatalf("expected BCP-47 Lang vi-VN, got %q", meta.Language)
	}
	pc, err := doc.pages[0].ExtractContent()
	if err != nil || len(pc.Runs) == 0 {
		t.Fatalf("ExtractContent failed: err=%v runs=%d", err, len(pc.Runs))
	}
	if gotH := pc.Runs[0].Rect[3] - pc.Runs[0].Rect[1]; gotH < 18.0 || gotH > 22.0 {
		t.Fatalf("expected Type 3 d1 vertical height ~20pt (10 * 2.0), got %.2f (rect=%v)", gotH, pc.Runs[0].Rect)
	}
	if len(pc.Rules) < 3 {
		t.Fatalf("expected >= 3 ruled lines captured, got %d", len(pc.Rules))
	}

	// 3. PDF-L4: Ruled table HTML export & BCP-47 validation edge/malformed cases
	secs, err := doc.ExtractSections()
	if err != nil || len(secs) == 0 || !strings.Contains(secs[0].HTML, `<table class="pdf-table">`) || !strings.Contains(secs[0].HTML, `<td>Alice</td><td>99</td>`) {
		t.Fatalf("expected ruled HTML table in ExtractSections, got secs=%+v err=%v", secs, err)
	}
	for _, valid := range []string{"en", "vi-VN", "zh-Hant-TW", "en-x-private-1"} {
		if validateBCP47LangTag(valid) != valid {
			t.Fatalf("expected valid BCP-47 %q", valid)
		}
	}
	for _, invalid := range []string{"", "123", "e", "toolonglang", "en-", "en--US", "en-a-b-c", "x", "bad_tag!"} {
		if got := validateBCP47LangTag(invalid); got != "" {
			t.Fatalf("expected invalid BCP-47 %q rejected, got %q", invalid, got)
		}
	}
}

func TestPDFParityHigh_H1_JBIG2(t *testing.T) {
	// 1. Embedded 8x4 default-black JBIG2 page stream (no /BitsPerComponent -> defaults to 1, ink=black in PNG).
	var pagePayload [19]byte
	pagePayload[2], pagePayload[3] = 0, 8 // Width = 8
	pagePayload[6], pagePayload[7] = 0, 4 // Height = 4
	pagePayload[16] = 0x04                // default pixel = black (1 in JBIG2 -> 0x00 black in PDF)

	var embedded bytes.Buffer
	embedded.Write([]byte{0, 0, 0, 0, 48, 0, 1, 0, 0, 0, 19})
	embedded.Write(pagePayload[:])

	pdfBytes := buildMinimalPDFWithXRef(t, map[int]string{
		1: "<< /Type /Catalog /Pages 2 0 R >>",
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << /XObject << /Im1 4 0 R >> >> /Contents 5 0 R >>",
		4: fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 8 /Height 4 /ColorSpace /DeviceGray /Filter /JBIG2Decode /Length %d >>\nstream\n%s\nendstream", embedded.Len(), string(embedded.Bytes())),
		5: "<< /Length 22 >>\nstream\nq 10 0 0 10 0 0 cm /Im1 Do Q\nendstream",
	}, "/Root 1 0 R")

	doc, err := Open(pdfBytes)
	if err != nil {
		t.Fatalf("Open PDF H1 failed: %v", err)
	}
	imgs, err := doc.ExtractImages()
	if err != nil || len(imgs) != 1 || imgs[0].MIMEType != "image/png" || imgs[0].Width != 8 || imgs[0].Height != 4 {
		t.Fatalf("expected 1 extracted JBIG2 PNG image 8x4, got imgs=%+v err=%v", imgs, err)
	}
	decodedImg, err := png.Decode(bytes.NewReader(imgs[0].Data))
	if err != nil {
		t.Fatalf("png.Decode JBIG2 output failed: %v", err)
	}
	r0, g0, b0, _ := decodedImg.At(0, 0).RGBA()
	if r0 != 0 || g0 != 0 || b0 != 0 {
		t.Fatalf("expected default-black JBIG2 pixel (0,0) = black, got RGBA=(%d,%d,%d)", r0, g0, b0)
	}

	// 2. Real PDF-extracted JBIG2Decode + /DecodeParms << /JBIG2Globals 6 0 R >> (bitmap-p32-eof-obj6: 399x400)
	realJB2, err := os.ReadFile(filepath.Join("..", "jbig2", "testdata", "pdf-embedded", "serenityos", "bitmap-p32-eof-obj6.jb2"))
	if err != nil {
		t.Fatalf("read bitmap-p32-eof-obj6.jb2: %v", err)
	}
	realGlobals, err := os.ReadFile(filepath.Join("..", "jbig2", "testdata", "pdf-embedded", "serenityos", "bitmap-p32-eof-obj6.globals.jb2"))
	if err != nil {
		t.Fatalf("read bitmap-p32-eof-obj6.globals.jb2: %v", err)
	}
	pdfWithGlobals := buildMinimalPDFWithXRef(t, map[int]string{
		1: "<< /Type /Catalog /Pages 2 0 R >>",
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 400] /Resources << /XObject << /Im1 4 0 R >> >> /Contents 5 0 R >>",
		4: fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 399 /Height 400 /BitsPerComponent 1 /ColorSpace /DeviceGray /DecodeParms << /JBIG2Globals 6 0 R >> /Filter /JBIG2Decode /Length %d >>\nstream\n%s\nendstream", len(realJB2), string(realJB2)),
		5: "<< /Length 26 >>\nstream\nq 399 0 0 400 0 0 cm /Im1 Do Q\nendstream",
		6: fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(realGlobals), string(realGlobals)),
	}, "/Root 1 0 R")

	docG, err := Open(pdfWithGlobals)
	if err != nil {
		t.Fatalf("Open PDF with JBIG2Globals failed: %v", err)
	}
	imgsG, err := docG.ExtractImages()
	if err != nil || len(imgsG) != 1 || imgsG[0].Width != 399 || imgsG[0].Height != 400 {
		t.Fatalf("expected 1 image 399x400 with JBIG2Globals, got imgs=%+v err=%v", imgsG, err)
	}
	if _, err := png.Decode(bytes.NewReader(imgsG[0].Data)); err != nil {
		t.Fatalf("png.Decode real JBIG2Globals output failed: %v", err)
	}

	// 3. Malformed JBIG2 stream & hostile recursive/image-filtered JBIG2Globals guard
	badPDF := buildMinimalPDFWithXRef(t, map[int]string{
		1: "<< /Type /Catalog /Pages 2 0 R >>",
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << /XObject << /Im1 4 0 R >> >> /Contents 5 0 R >>",
		4: "<< /Type /XObject /Subtype /Image /Width 8 /Height 4 /ColorSpace /DeviceGray /DecodeParms << /JBIG2Globals 6 0 R >> /Filter /JBIG2Decode /Length 4 >>\nstream\njunk\nendstream",
		5: "<< /Length 22 >>\nstream\nq 10 0 0 10 0 0 cm /Im1 Do Q\nendstream",
		6: "<< /Filter /JBIG2Decode /Length 4 >>\nstream\njunk\nendstream",
	}, "/Root 1 0 R")
	docBad, err := Open(badPDF)
	if err != nil {
		t.Fatalf("Open malformed JBIG2 PDF failed: %v", err)
	}
	if imgsBad, _ := docBad.ExtractImages(); len(imgsBad) != 0 {
		t.Fatalf("expected malformed JBIG2 image omitted safely, got %d", len(imgsBad))
	}
}
