package pdfdoc

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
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
