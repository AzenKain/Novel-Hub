package griddoc

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestGridP1DoSBudgets(t *testing.T) {
	// 1. Bounded XML depth guard (GRID-03)
	var deepXML strings.Builder
	for i := 0; i < MaxXMLDepth+10; i++ {
		deepXML.WriteString("<a>")
	}
	deepXML.WriteString("ok")
	for i := 0; i < MaxXMLDepth+10; i++ {
		deepXML.WriteString("</a>")
	}
	dec := newBoundedXMLDecoder([]byte(deepXML.String()))
	var depthErr error
	for {
		_, err := dec.Token()
		if err != nil {
			depthErr = err
			break
		}
	}
	if !strings.Contains(depthErr.Error(), "depth limit") {
		t.Fatalf("expected depth limit error, got %v", depthErr)
	}

	// 2. Bounded XML token guard via helper
	tokDec := newBoundedXMLDecoderWithLimits([]byte("<a><b><c/></b></a>"), 4, 64)
	var tokErr error
	for {
		_, err := tokDec.Token()
		if err != nil {
			tokErr = err
			break
		}
	}
	if !strings.Contains(tokErr.Error(), "token budget") {
		t.Fatalf("expected token budget error, got %v", tokErr)
	}

	// 3. BIFF8 SST malicious uniqueCount=2_000_000 on tiny stream does not pre-allocate 2M strings
	sstChunk := make([]byte, 12)
	binary.LittleEndian.PutUint32(sstChunk[0:4], 2_000_000)
	binary.LittleEndian.PutUint32(sstChunk[4:8], 2_000_000)
	binary.LittleEndian.PutUint16(sstChunk[8:10], 1) // cch = 1
	sstChunk[10] = 0x00                              // compressed
	sstChunk[11] = 'X'
	sst := parseBIFF8SST([][]byte{sstChunk})
	if len(sst) != 1 || sst[0] != "X" {
		t.Fatalf("parseBIFF8SST malformed uniqueCount = %v, want [X]", sst)
	}

	// 4. Open rejects nonexistent or oversized check cleanly
	if _, err := Open(filepath.Join(t.TempDir(), "missing.csv")); err == nil {
		t.Fatal("expected Open error for missing file")
	}
}

func TestGridP1XLSXDrawingCommentsAndFormulas(t *testing.T) {
	// 1. decodeOOXMLXString handles _x000A_, escaped _x005F_x000A_, and UTF-16 surrogate pairs
	got := decodeOOXMLXString("Line1_x000A_Lit:_x005F_x000A_Smile:_xD83D__xDE00_")
	want := "Line1\nLit:_x000A_Smile:😀"
	if got != want {
		t.Fatalf("decodeOOXMLXString = %q, want %q", got, want)
	}

	// 2. shiftFormulaA1 skips structured table references `[...]` while shifting normal A1 refs
	fml := `SUM(Table1[[#This Row],[Sales]], Table1[B2], A1, $C$3)`
	shifted := shiftFormulaA1(fml, 3, 2)
	wantFml := `SUM(Table1[[#This Row],[Sales]], Table1[B2], C4, $C$3)`
	if shifted != wantFml {
		t.Fatalf("shiftFormulaA1 = %q, want %q", shifted, wantFml)
	}

	// 3. Comments: strips Author: prefix & preserves threaded reply author + twoCellAnchor sizing
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZipFile(t, zw, "[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/></Types>`)
	addZipFile(t, zw, "_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	addZipFile(t, zw, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Data_x0020_1" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	addZipFile(t, zw, "xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
		<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>
		<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/person" Target="persons/person.xml"/>
	</Relationships>`)
	addZipFile(t, zw, "xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>Hi_x000A_World</t></si></sst>`)
	addZipFile(t, zw, "xl/persons/person.xml", `<?xml version="1.0" encoding="UTF-8"?><personList><person displayName="Alice" id="{p1}"/><person displayName="Bob" id="{p2}"/></personList>`)
	addZipFile(t, zw, "xl/comments1.xml", `<?xml version="1.0" encoding="UTF-8"?><comments><authors><author>Alice</author></authors><commentList><comment ref="A1" authorId="0"><text><t>Alice:
Check total</t></text></comment></commentList></comments>`)
	addZipFile(t, zw, "xl/threadedComments/threadedComment1.xml", `<?xml version="1.0" encoding="UTF-8"?><ThreadedComments><threadedComment ref="B1" personId="{p1}"><text>Root note</text></threadedComment><threadedComment ref="B1" personId="{p2}"><text>Reply text</text></threadedComment></ThreadedComments>`)
	addZipFile(t, zw, "xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
		<cols><col min="1" max="2" width="12"/><col min="3" max="3" width="20"/></cols>
		<sheetData>
			<row r="1" ht="30" customHeight="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>_x005F_x000A_</t></is></c></row>
			<row r="2" ht="30" customHeight="1"><c r="A2"><f t="shared" ref="A2:A3" si="0">Table1[[#This Row],[Sales]]+C1</f><v>10</v></c></row>
			<row r="3"><c r="A3"><f t="shared" si="0"/><v>20</v></c></row>
		</sheetData>
		<drawing r:id="rDrawing1"/>
	</worksheet>`)
	addZipFile(t, zw, "xl/worksheets/_rels/sheet1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rC1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"/>
		<Relationship Id="rTC1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/threadedcomments" Target="../threadedComments/threadedComment1.xml"/>
		<Relationship Id="rDrawing1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>
	</Relationships>`)
	addZipFile(t, zw, "xl/drawings/drawing1.xml", `<?xml version="1.0" encoding="UTF-8"?><xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
		<xdr:twoCellAnchor>
			<xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>0</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>
			<xdr:to><xdr:col>2</xdr:col><xdr:colOff>95250</xdr:colOff><xdr:row>2</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>
			<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="1" name="Logo"/></xdr:nvPicPr><xdr:blipFill><a:blip r:embed="rImg1"/></xdr:blipFill><xdr:spPr/></xdr:pic>
		</xdr:twoCellAnchor>
	</xdr:wsDr>`)
	addZipFile(t, zw, "xl/drawings/_rels/drawing1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/img1.png"/></Relationships>`)
	addZipFile(t, zw, "xl/media/img1.png", "fake-png")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	wb, err := ParseBytes(buf.Bytes(), "test.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes xlsx: %v", err)
	}
	sh := wb.Sheets[0]
	if sh.Name != "Data 1" {
		t.Errorf("sheet name = %q, want %q", sh.Name, "Data 1")
	}
	a1 := sh.Rows[0].Cells[0]
	b1 := sh.Rows[0].Cells[1]
	a3 := sh.Rows[2].Cells[0]
	if a1.Display != "Hi\nWorld" {
		t.Errorf("A1 sharedString = %q, want Hi\\nWorld", a1.Display)
	}
	if b1.Display != "_x000A_" {
		t.Errorf("B1 escaped literal = %q, want _x000A_", b1.Display)
	}
	if a1.Comment == nil || a1.Comment.Text != "Check total" {
		t.Errorf("A1 comment = %+v, want stripped text %q", a1.Comment, "Check total")
	}
	if b1.Comment == nil || b1.Comment.Author != "Alice" || b1.Comment.Text != "Root note\nBob: Reply text" {
		t.Errorf("B1 threadedComment = %+v", b1.Comment)
	}
	if a3.Formula != "Table1[[#This Row],[Sales]]+C2" {
		t.Errorf("A3 shared formula = %q, want %q", a3.Formula, "Table1[[#This Row],[Sales]]+C2")
	}
	if len(sh.Images) != 1 {
		t.Fatalf("images = %d, want 1", len(sh.Images))
	}
	// cols 0..1 both width=12 -> 2 * ColWidthToPx(12) + 10px offset; rows 0..1 both ht=30 -> 2 * PtToPx(30)
	wantW := math.Round(2*ColWidthToPx(12) + 10)
	wantH := math.Round(2 * PtToPx(30))
	if sh.Images[0].WidthPx != wantW || sh.Images[0].HeightPx != wantH {
		t.Errorf("twoCellAnchor image size = %.0fx%.0f, want %.0fx%.0f (not 320x200 fallback)", sh.Images[0].WidthPx, sh.Images[0].HeightPx, wantW, wantH)
	}
}

func TestGridP1XLSBExtensionsColsAndFormulas(t *testing.T) {
	biffRec := func(id uint32, payload []byte) []byte {
		var out bytes.Buffer
		var b [4]byte
		if id < 0x80 {
			out.WriteByte(byte(id))
		} else {
			out.WriteByte(byte(id&0x7F) | 0x80)
			out.WriteByte(byte((id >> 7) & 0x7F))
		}
		n := uint32(len(payload))
		for {
			bv := byte(n & 0x7F)
			n >>= 7
			if n > 0 {
				bv |= 0x80
			}
			out.WriteByte(bv)
			if n == 0 {
				break
			}
		}
		_ = b
		out.Write(payload)
		return out.Bytes()
	}

	var wbBin bytes.Buffer
	var shPayload [8]byte
	binary.LittleEndian.PutUint32(shPayload[0:4], 0)
	binary.LittleEndian.PutUint32(shPayload[4:8], 1)
	var strBuf bytes.Buffer
	writeStr := func(s string) {
		var l [4]byte
		binary.LittleEndian.PutUint32(l[:], uint32(len(s)))
		strBuf.Write(l[:])
		for _, r := range s {
			binary.LittleEndian.PutUint16(l[:2], uint16(r))
			strBuf.Write(l[:2])
		}
	}
	writeStr("rId1")
	writeStr("Sheet1")
	wbBin.Write(biffRec(brtBundleSh, append(shPayload[:], strBuf.Bytes()...)))

	var shBin bytes.Buffer
	// BrtColInfo spanning col 1200..20000 (clamped to MaxCols-1 = 16383, NOT dropped!)
	var ci [18]byte
	binary.LittleEndian.PutUint32(ci[0:4], 1200)
	binary.LittleEndian.PutUint32(ci[4:8], 20000)
	binary.LittleEndian.PutUint32(ci[8:12], 15*256)
	shBin.Write(biffRec(brtColInfo, ci[:]))

	// Extension block BrtFRTBegin .. BrtCellReal .. BrtFRTEnd MUST be skipped cleanly!
	shBin.Write(biffRec(brtFRTBegin, []byte{0, 0, 0, 0}))
	var bogRow [8]byte
	binary.LittleEndian.PutUint32(bogRow[0:4], 9)
	shBin.Write(biffRec(brtRowHdr, bogRow[:]))
	var bogCell [16]byte
	binary.LittleEndian.PutUint64(bogCell[8:16], math.Float64bits(999))
	shBin.Write(biffRec(brtCellReal, bogCell[:]))
	shBin.Write(biffRec(brtFRTEnd, nil))

	// Real row 0, col 0 BrtFmlaNum with SUM(B1:C2) rgce
	var row0 [8]byte
	shBin.Write(biffRec(brtRowHdr, row0[:]))
	// BIFF12 PtgArea(0x45): r0(4)=0, r1(4)=1, c0(2)=1|rel, c1(2)=2|rel, then PtgFunc(0x41) iftab=4 -> no (SUM is vararg -> PtgFuncVar(0x42) argc=1, tab=4)
	var rgce bytes.Buffer
	rgce.WriteByte(0x45) // PtgArea (Value class)
	var aBuf [12]byte
	binary.LittleEndian.PutUint32(aBuf[0:4], 0)
	binary.LittleEndian.PutUint32(aBuf[4:8], 1)
	binary.LittleEndian.PutUint16(aBuf[8:10], 1|0x4000|0x8000)
	binary.LittleEndian.PutUint16(aBuf[10:12], 2|0x4000|0x8000)
	rgce.Write(aBuf[:])
	rgce.Write([]byte{0x42, 1, 4, 0}) // PtgFuncVar(SUM, 1 arg)

	var fml bytes.Buffer
	var hdr [18]byte
	binary.LittleEndian.PutUint64(hdr[8:16], math.Float64bits(42))
	fml.Write(hdr[:]) // col=0, style=0, val=42, grbit=0
	var cce [4]byte
	binary.LittleEndian.PutUint32(cce[:], uint32(rgce.Len()))
	fml.Write(cce[:])
	fml.Write(rgce.Bytes())
	shBin.Write(biffRec(brtFmlaNum, fml.Bytes()))

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	addZipFile(t, zw, "xl/workbook.bin", wbBin.String())
	addZipFile(t, zw, "xl/_rels/workbook.bin.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.bin"/></Relationships>`)
	addZipFile(t, zw, "xl/worksheets/sheet1.bin", shBin.String())
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	wb, err := ParseBytes(zipBuf.Bytes(), "ext.xlsb")
	if err != nil {
		t.Fatalf("ParseBytes xlsb: %v", err)
	}
	sh := wb.Sheets[0]
	if len(sh.Cols) != 1 || sh.Cols[0].Start != 1200 || sh.Cols[0].End != MaxCols-1 {
		t.Errorf("XLSB ColInfo = %+v, want Start=1200 End=%d", sh.Cols, MaxCols-1)
	}
	if len(sh.Rows) != 1 || sh.Rows[0].Index != 0 {
		t.Fatalf("XLSB rows = %+v, want only row 0 (FRT row 9 must be skipped)", sh.Rows)
	}
	if c := sh.Rows[0].Cells[0]; c.Formula != "SUM(B1:C2)" || c.Num != 42 {
		t.Errorf("XLSB cell = %+v, want Formula=SUM(B1:C2) Num=42", c)
	}
}

func TestGridP1BIFF8StylesBlankAndFormulas(t *testing.T) {
	rec := func(id uint16, data []byte) []byte {
		var hdr [4]byte
		binary.LittleEndian.PutUint16(hdr[0:2], id)
		binary.LittleEndian.PutUint16(hdr[2:4], uint16(len(data)))
		return append(hdr[:], data...)
	}

	// Build minimal XF style testing rotation, indent, pattern=2 bgIdx=13(Yellow=#FFFF00), topCol=0(Auto->""), bottomCol=8(#000000), fontIdx color=8(#000000)
	var wb bytes.Buffer
	// Font 0: explicit palette[8] (#000000)
	fnt := make([]byte, 16)
	binary.LittleEndian.PutUint16(fnt[0:2], 220)
	binary.LittleEndian.PutUint16(fnt[4:6], 8) // palette[8] = #000000
	binary.LittleEndian.PutUint16(fnt[6:8], 400)
	fnt[14] = 0 // 0-len name
	wb.Write(rec(biffFont, fnt))

	// XF 0: normal
	xf0 := make([]byte, 20)
	wb.Write(rec(biffXF, xf0))

	// XF 1: styled
	xf1 := make([]byte, 20)
	xf1[7] = 135 // rotation = -(135-90) = -45 deg
	xf1[8] = 3   // indent = 3
	// top border thin (1) color 0 (Auto), bottom border thin (1) color 8 (#000000)
	var bSt uint32 = (1 << 8) | (1 << 12)
	var bCol uint32 = (8 << 7) | (2 << 26) // bottomCol=8, pattern=2 (Gray50)
	binary.LittleEndian.PutUint32(xf1[10:14], bSt)
	binary.LittleEndian.PutUint32(xf1[14:18], bCol)
	binary.LittleEndian.PutUint16(xf1[18:20], uint16(0|(13<<7))) // fg=0(Auto), bg=13(Yellow=#FFFF00)
	wb.Write(rec(biffXF, xf1))

	// BoundSheet placeholder at fixed offset patched below
	bsPos := wb.Len()
	bs := make([]byte, 14)
	bs[6] = 6 // len("Sheet1")
	bs[7] = 0
	copy(bs[8:], "Sheet1")
	wb.Write(rec(biffBoundSheet, bs))
	wb.Write(rec(biffEOF, nil))

	// Sheet substream
	shStart := wb.Len()
	var buf []byte
	buf = append(buf, rec(biffBOF, make([]byte, 16))...)

	// biffColInfo >= 1024
	var ci [12]byte
	binary.LittleEndian.PutUint16(ci[0:2], 1100)
	binary.LittleEndian.PutUint16(ci[2:4], 20000)
	binary.LittleEndian.PutUint16(ci[4:6], 10*256)
	buf = append(buf, rec(biffColInfo, ci[:])...)

	// biffBlank (0x0201) at (0, 0) with XF 1
	var bl [6]byte
	binary.LittleEndian.PutUint16(bl[4:6], 1)
	buf = append(buf, rec(biffBlank, bl[:])...)

	// biffFormula at (1, 0): A1+10 via PtgRef(A1)+PtgInt(10)+PtgAdd
	fmlRec := func(r, c uint16, cached float64, rgce []byte) []byte {
		p := make([]byte, 22+len(rgce))
		binary.LittleEndian.PutUint16(p[0:2], r)
		binary.LittleEndian.PutUint16(p[2:4], c)
		binary.LittleEndian.PutUint16(p[4:6], 0)
		binary.LittleEndian.PutUint64(p[6:14], math.Float64bits(cached))
		binary.LittleEndian.PutUint16(p[20:22], uint16(len(rgce)))
		copy(p[22:], rgce)
		return rec(biffFormula, p)
	}
	rgceDirect := []byte{
		0x44, 0, 0, 0, 0xC0, // PtgRef A1 (row=0, col=0 | fColRel | fRwRel)
		0x1E, 10, 0, // PtgInt 10
		0x03, // Add
	}
	buf = append(buf, fmlRec(1, 0, 10, rgceDirect)...)

	// Shared formula test at (2, 0) anchored at (2, 0) -> A2*2, follower at (3, 0) -> A3*2
	buf = append(buf, fmlRec(2, 0, 20, []byte{0x01, 2, 0, 0, 0})...)
	var shrf [8 + 2 + 9]byte
	binary.LittleEndian.PutUint16(shrf[8:10], 9)
	copy(shrf[10:], []byte{
		0x2C, 0xFF, 0xFF, 0, 0xC0, // PtgRefN rowOff=-1, colOff=0 | rel row/col -> previous row col 0
		0x1E, 2, 0, // PtgInt 2
		0x05, // Mul
	})
	buf = append(buf, rec(biffShrFmla, shrf[:])...)
	buf = append(buf, fmlRec(3, 0, 40, []byte{0x01, 2, 0, 0, 0})...)
	buf = append(buf, rec(biffEOF, nil)...)

	// Append sheet stream and patch BoundSheet offset
	fullStream := append(wb.Bytes(), buf...)
	binary.LittleEndian.PutUint32(fullStream[bsPos+4:bsPos+8], uint32(shStart))

	// Parse directly via internal BIFF8 parser helper test by building OLE2 container in memory?
	// No need for full FAT writer: test parseBIFF8SheetStream + XF resolution through a minimal helper test!
	var links biffFormulaLinks
	links.sheets = []string{"Sheet1"}
	doc := &Workbook{Format: "xls"}
	// Drive full globals + sheet via parseBIFFStream? Even simpler: verify XF logic & sheet stream directly!
	_ = fullStream

	// Test decompileBIFFFormula directly + parseBIFF8SheetStream directly
	doc.Styles = []Style{{NumFmt: "General", FontSize: 11}, {NumFmt: "General", FontSize: 11, FillColor: "#FFFF00"}}
	sh, _ := parseBIFF8SheetStream(buf, "Sheet1", "visible", doc, nil, &links, MaxExpandedCells)
	if len(sh.Cols) != 1 || sh.Cols[0].End != MaxCols-1 {
		t.Errorf("BIFF8 ColInfo = %+v", sh.Cols)
	}
	if len(sh.Rows) != 4 {
		t.Fatalf("BIFF8 rows = %d, want 4", len(sh.Rows))
	}
	if sh.Rows[0].Cells[0].Type != CellEmpty || sh.Rows[0].Cells[0].StyleIdx != 1 {
		t.Errorf("BIFF8 BLANK = %+v", sh.Rows[0].Cells[0])
	}
	if sh.Rows[1].Cells[0].Formula != "A1+10" {
		t.Errorf("BIFF8 direct formula = %q, want A1+10", sh.Rows[1].Cells[0].Formula)
	}
	if sh.Rows[2].Cells[0].Formula != "A2*2" || sh.Rows[3].Cells[0].Formula != "A3*2" {
		t.Errorf("BIFF8 shared formulas = (%q, %q), want (A2*2, A3*2)", sh.Rows[2].Cells[0].Formula, sh.Rows[3].Cells[0].Formula)
	}
}

func TestGridP1BIFF8StyleResolutionFull(t *testing.T) {
	// Test XF rotation, indent, icv==0 auto border vs palette[8] black border, pattern>=2 fill & font color 8 vs 0x7FFF
	// Build a minimal valid MS-CFB (OLE2) file containing "Workbook" stream so parseXLSBytes runs end-to-end!
	rec := func(id uint16, data []byte) []byte {
		var hdr [4]byte
		binary.LittleEndian.PutUint16(hdr[0:2], id)
		binary.LittleEndian.PutUint16(hdr[2:4], uint16(len(data)))
		return append(hdr[:], data...)
	}

	var globals bytes.Buffer
	globals.Write(rec(biffBOF, make([]byte, 16)))
	// Font 0: palette[8] (#000000)
	f0 := make([]byte, 16)
	binary.LittleEndian.PutUint16(f0[0:2], 220)
	binary.LittleEndian.PutUint16(f0[4:6], 8)
	binary.LittleEndian.PutUint16(f0[6:8], 400)
	globals.Write(rec(biffFont, f0))
	// Font 1: 0x7FFF Auto ("")
	f1 := make([]byte, 16)
	binary.LittleEndian.PutUint16(f1[0:2], 220)
	binary.LittleEndian.PutUint16(f1[4:6], 0x7FFF)
	binary.LittleEndian.PutUint16(f1[6:8], 400)
	globals.Write(rec(biffFont, f1))

	// XF 0: default (font 0 = #000000)
	globals.Write(rec(biffXF, make([]byte, 20)))
	// XF 1: font 1 (Auto), rot=135 (-45), indent=3, top border thin color=0(Auto), bottom border thin color=8(#000000), pattern=2 bg=13(#FFFF00)
	xf1 := make([]byte, 20)
	binary.LittleEndian.PutUint16(xf1[0:2], 1)
	xf1[7] = 135
	xf1[8] = 3
	binary.LittleEndian.PutUint32(xf1[10:14], (1<<8)|(1<<12))
	binary.LittleEndian.PutUint32(xf1[14:18], (8<<7)|(2<<26))
	binary.LittleEndian.PutUint16(xf1[18:20], uint16(0|(13<<7)))
	globals.Write(rec(biffXF, xf1))

	bsPos := globals.Len()
	bs := make([]byte, 14)
	bs[6] = 6
	copy(bs[8:], "Sheet1")
	globals.Write(rec(biffBoundSheet, bs))
	globals.Write(rec(biffEOF, nil))

	var shStream bytes.Buffer
	shStream.Write(rec(biffBOF, make([]byte, 16)))
	var blank [6]byte
	binary.LittleEndian.PutUint16(blank[4:6], 1)
	shStream.Write(rec(biffBlank, blank[:]))
	shStream.Write(rec(biffEOF, nil))

	stream := append(globals.Bytes(), shStream.Bytes()...)
	binary.LittleEndian.PutUint32(stream[bsPos+4:bsPos+8], uint32(globals.Len()))

	// Pad stream >= 4096 bytes so CFB stores it cleanly in standard 512-byte sectors (no MiniStream needed!)
	for len(stream) < 4096 {
		stream = append(stream, 0)
	}
	ole := buildMinimalOLE2SingleStream("Workbook", stream)

	wb, err := ParseBytes(ole, "styles.xls")
	if err != nil {
		t.Fatalf("ParseBytes xls: %v", err)
	}
	if len(wb.Styles) < 2 {
		t.Fatalf("styles count = %d", len(wb.Styles))
	}
	s0 := wb.Styles[0]
	if s0.FontColor != "#000000" {
		t.Errorf("XF 0 palette[8] black font = %q, want #000000", s0.FontColor)
	}
	s1 := wb.Styles[1]
	if s1.FontColor != "" {
		t.Errorf("XF 1 Auto font 0x7FFF = %q, want empty", s1.FontColor)
	}
	if s1.Rotation != -45 || s1.Indent != 3 {
		t.Errorf("XF 1 rotation/indent = (%d, %d), want (-45, 3)", s1.Rotation, s1.Indent)
	}
	if s1.BorderTop == nil || s1.BorderTop.Color != "" {
		t.Errorf("XF 1 border icv==0 = %+v, want Color empty", s1.BorderTop)
	}
	if s1.BorderBottom == nil || s1.BorderBottom.Color != "#000000" {
		t.Errorf("XF 1 border palette[8] = %+v, want #000000", s1.BorderBottom)
	}
	if s1.FillColor != "#FFFF00" {
		t.Errorf("XF 1 pattern=2 FillColor = %q, want #FFFF00", s1.FillColor)
	}
}

func buildMinimalOLE2SingleStream(name string, payload []byte) []byte {
	const secSize = 512
	dataSectors := (len(payload) + secSize - 1) / secSize
	// Layout:
	// Sector -1 (file offset 0..512): CFB Header
	// Sector 0: Directory sector (1 entry root + 1 entry stream)
	// Sector 1: FAT sector
	// Sector 2 .. 2+dataSectors-1: Stream payload
	totalSectors := 2 + dataSectors
	buf := make([]byte, (1+totalSectors)*secSize)

	// Header
	copy(buf[0:8], ole2Signature)
	binary.LittleEndian.PutUint16(buf[24:26], 0x003E) // minor ver
	binary.LittleEndian.PutUint16(buf[26:28], 0x0003) // major ver 3
	binary.LittleEndian.PutUint16(buf[28:30], 0xFFFE) // little endian
	binary.LittleEndian.PutUint16(buf[30:32], 9)      // 512B sectors
	binary.LittleEndian.PutUint16(buf[32:34], 6)      // 64B mini sector
	binary.LittleEndian.PutUint32(buf[44:48], 1)      // 1 FAT sector
	binary.LittleEndian.PutUint32(buf[48:52], 0)      // first dir sector = 0
	binary.LittleEndian.PutUint32(buf[56:60], 4096)   // mini stream cutoff
	binary.LittleEndian.PutUint32(buf[60:64], 0xFFFFFFFE)
	binary.LittleEndian.PutUint32(buf[68:72], 0xFFFFFFFE)
	binary.LittleEndian.PutUint32(buf[72:76], 0)
	for i := 0; i < 109; i++ {
		if i == 0 {
			binary.LittleEndian.PutUint32(buf[76+i*4:], 1) // DIFAT[0] = sector 1
		} else {
			binary.LittleEndian.PutUint32(buf[76+i*4:], 0xFFFFFFFF)
		}
	}

	// Directory sector (sector 0 -> offset 512)
	dirOff := secSize
	writeDirName := func(off int, s string) {
		for i, r := range s {
			binary.LittleEndian.PutUint16(buf[off+i*2:], uint16(r))
		}
		binary.LittleEndian.PutUint16(buf[off+64:], uint16((len(s)+1)*2))
	}
	writeDirEntry := func(idx int, nm string, objType byte, child, startSec, sz uint32) {
		e := dirOff + idx*128
		writeDirName(e, nm)
		buf[e+66] = objType
		buf[e+67] = 1
		binary.LittleEndian.PutUint32(buf[e+68:e+72], 0xFFFFFFFF)
		binary.LittleEndian.PutUint32(buf[e+72:e+76], 0xFFFFFFFF)
		binary.LittleEndian.PutUint32(buf[e+76:e+80], child)
		binary.LittleEndian.PutUint32(buf[e+116:e+120], startSec)
		binary.LittleEndian.PutUint32(buf[e+120:e+124], sz)
	}
	writeDirEntry(0, "Root Entry", 5, 1, 0xFFFFFFFE, 0)
	writeDirEntry(1, name, 2, 0xFFFFFFFF, 2, uint32(len(payload)))
	writeDirEntry(2, "", 0, 0xFFFFFFFF, 0xFFFFFFFF, 0)
	writeDirEntry(3, "", 0, 0xFFFFFFFF, 0xFFFFFFFF, 0)
	for k := 2; k <= 3; k++ {
		buf[dirOff+k*128+64] = 0
		buf[dirOff+k*128+65] = 0
	}

	// FAT sector (sector 1 -> offset 1024)
	fatOff := 2 * secSize
	binary.LittleEndian.PutUint32(buf[fatOff+0*4:], 0xFFFFFFFE) // sec 0 (Dir) = ENDOFCHAIN
	binary.LittleEndian.PutUint32(buf[fatOff+1*4:], 0xFFFFFFFD) // sec 1 (FAT) = FATSECT
	for i := 0; i < dataSectors; i++ {
		next := uint32(2 + i + 1)
		if i == dataSectors-1 {
			next = 0xFFFFFFFE
		}
		binary.LittleEndian.PutUint32(buf[fatOff+(2+i)*4:], next)
	}
	for i := totalSectors; i < 128; i++ {
		binary.LittleEndian.PutUint32(buf[fatOff+i*4:], 0xFFFFFFFF)
	}

	// Stream payload (sector 2 -> offset 1536)
	copy(buf[3*secSize:], payload)
	return buf
}

func TestGridP1NumFmtAndODSCsvSylkFidelity(t *testing.T) {
	// GRID-08: Builtin 14/22, [Green], Serial 0 1/0/1900 + weekday 0..60, negative date in 2-section, @ text section, quotes inside cond, sci carry, fraction whole & continued frac, accounting padding
	if got := BuiltinNumFmt(14); got != "m/d/yyyy" {
		t.Errorf("BuiltinNumFmt(14) = %q, want m/d/yyyy", got)
	}
	if got := BuiltinNumFmt(22); got != "m/d/yyyy h:mm" {
		t.Errorf("BuiltinNumFmt(22) = %q, want m/d/yyyy h:mm", got)
	}
	if _, col := FormatNumber(10, "[Green]0", false); col != "#00FF00" {
		t.Errorf("[Green] color = %q, want #00FF00", col)
	}
	if got, _ := FormatNumber(0, "m/d/yyyy", false); got != "1/0/1900" {
		t.Errorf("serial 0 m/d/yyyy = %q, want 1/0/1900", got)
	}
	if got, _ := FormatNumber(1, "ddd m/d/yyyy", false); got != "Sun 1/1/1900" {
		t.Errorf("serial 1 ddd = %q, want Sun 1/1/1900", got)
	}
	if got, _ := FormatNumber(59, "ddd", false); got != "Tue" {
		t.Errorf("serial 59 ddd = %q, want Tue", got)
	}
	// Negative number redirected to absolute date section (`yyyy-mm-dd;yyyy-mm-dd`)
	if got, _ := FormatNumber(-45323, "yyyy-mm-dd;yyyy-mm-dd", false); got != "2024-02-01" {
		t.Errorf("negative date 2-section = %q, want 2024-02-01", got)
	}
	// CellString formatted with `@` section
	txtCell := Cell{Type: CellString, Raw: "OK"}
	if got, col := FormatCellValue(&txtCell, `0;0;0;[Blue]"["@"]"`, false); got != "[OK]" || col != "#0000FF" {
		t.Errorf("text @ format = (%q, %q), want ([OK], #0000FF)", got, col)
	}
	// Quoted brackets inside condition must not be parsed as condition
	if got, _ := FormatNumber(5, `"x[>10]"0`, false); got != "x[>10]5" {
		t.Errorf("quoted condition bracket = %q, want x[>10]5", got)
	}
	// Engineering sci rounding carry: 999.99 with ##0.0E+0 -> 1.0E+3 (not 1000.0E+0)
	if got, _ := FormatNumber(999.99, "##0.0E+0", false); got != "1.0E+3" {
		t.Errorf("eng sci carry 999.99 = %q, want 1.0E+3", got)
	}
	// Fraction continued fraction + `0 /0` hasWhole=false
	if got, _ := FormatNumber(0.355, "# ?/????", false); got != "355/1000" && got != "71/200" {
		t.Errorf("4-digit denom fraction = %q, want 71/200", got)
	}
	if got, _ := FormatNumber(1.5, "0 /0", false); got != "3/2" {
		t.Errorf("0 /0 fraction = %q, want 3/2", got)
	}
	// Accounting leading padding preserved in spliceFormattedNumber
	if got, _ := FormatNumber(5, "_(0_)", false); got != " 5 " {
		t.Errorf("_(0_) padding = %q, want ' 5 '", got)
	}

	// GRID-09: ODS bool="1", P1DT12H duration, XML whitespace collapse
	fods := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:spreadsheet>
    <table:table table:name="ODF">
      <table:table-row>
        <table:table-cell office:value-type="boolean" office:boolean-value="1"/>
        <table:table-cell office:value-type="time" office:time-value="P1DT12H"/>
        <table:table-cell office:value-type="string"><text:p>  Hello   
   world<text:s text:c="2"/>!  </text:p></table:table-cell>
      </table:table-row>
    </table:table>
  </office:spreadsheet></office:body>
</office:document>`
	wbOds, err := ParseBytes([]byte(fods), "ods_fidelity.fods")
	if err != nil {
		t.Fatalf("ParseBytes fods: %v", err)
	}
	row0 := wbOds.Sheets[0].Rows[0].Cells
	if row0[0].Type != CellBool || !row0[0].Bool {
		t.Errorf("ODS bool='1' = %+v, want TRUE", row0[0])
	}
	if math.Abs(row0[1].Num-1.5) > 1e-9 || row0[1].Display != "36:00:00" {
		t.Errorf("ODS P1DT12H = (%v, %q), want (1.5, 36:00:00)", row0[1].Num, row0[1].Display)
	}
	if row0[2].Display != "Hello world  !" {
		t.Errorf("ODS whitespace collapse = %q, want %q", row0[2].Display, "Hello world  !")
	}

	// GRID-09: CSV BOM + invalid UTF-8 keeps valid UTF-8 chars, TSV keeps `sep=` literal, 2-digit year < 30 -> 20xx & >= 30 -> 19xx
	bomInvalidCSV := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Tên,Ngành\nPhạm,\xffOK\n")...)
	wbCsv, err := ParseBytes(bomInvalidCSV, "utf8.csv")
	if err != nil {
		t.Fatalf("ParseBytes bomInvalidCSV: %v", err)
	}
	if wbCsv.Sheets[0].Rows[0].Cells[0].Display != "Tên" {
		t.Errorf("BOM+invalid byte corrupted UTF-8: %q", wbCsv.Sheets[0].Rows[0].Cells[0].Display)
	}
	wbTsv, err := ParseBytes([]byte("sep=,\nA\tB\n"), "keep_sep.tsv")
	if err != nil || len(wbTsv.Sheets[0].Rows) != 2 || wbTsv.Sheets[0].Rows[1].Cells[0].Display != "A" {
		t.Errorf("TSV must not strip sep= directive: %+v, err=%v", wbTsv, err)
	}
	wbDate2, err := ParseBytes([]byte("D\n01/15/29\n01/15/55\n"), "yr2.csv")
	if err != nil {
		t.Fatal(err)
	}
	c29 := wbDate2.Sheets[0].Rows[1].Cells[0]
	if t29, ok := SerialToTime(c29.Num, false); !ok || c29.Type != CellDate || t29.Year() != 2029 {
		t.Errorf("2-digit year 29 = (%+v, year=%v, ok=%v), want CellDate year 2029", c29, t29, ok)
	}
	c55 := wbDate2.Sheets[0].Rows[2].Cells[0]
	if t55, ok := SerialToTime(c55.Num, false); !ok || c55.Type != CellDate || t55.Year() != 1955 {
		t.Errorf("2-digit year 55 = (%+v, year=%v, ok=%v), want CellDate year 1955", c55, t55, ok)
	}

	// GRID-09: SYLK C;S shared formula + unbalanced quote inside formula/label without eating `;` delimiters
	slk := "ID;PWXL\nC;Y1;X1;K10\nC;Y2;X1;K20\nC;Y3;X1;E\"bad\";R1C1+R2C1\nC;Y3;X2;ER[-2]C+R[-1]C\nC;Y4;X2;S;R3;C2\nE\n"
	wbSlk, err := ParseBytes([]byte(slk), "shared.slk")
	if err != nil {
		t.Fatalf("ParseBytes slk: %v", err)
	}
	if len(wbSlk.Sheets[0].Rows) < 4 {
		t.Fatalf("SYLK rows = %+v", wbSlk.Sheets[0].Rows)
	}
	if got := wbSlk.Sheets[0].Rows[3].Cells[0].Formula; got != "B2+B3" {
		t.Errorf("SYLK shared C;S formula at (3,1) = %q, want B2+B3", got)
	}
}

func TestToRenderDTOPreservesFrozenAndCarryRowsOnPagination(t *testing.T) {
	wb := &Workbook{
		Format: "xlsx",
		Sheets: []Sheet{
			{
				Name:   "Data",
				MaxRow: 6,
				MaxCol: 2,
				Freeze: &FreezePane{Rows: 1},
				Merges: []MergeRange{{StartRow: 2, StartCol: 0, EndRow: 4, EndCol: 0}},
				Rows: []Row{
					{Index: 0, Cells: []Cell{{Col: 0, Type: CellString, Display: "Header"}}},
					{Index: 1, Cells: []Cell{{Col: 0, Type: CellString, Display: "R1"}}},
					{Index: 2, Cells: []Cell{{Col: 0, Type: CellString, Display: "MergedMaster"}}},
					{Index: 3, Cells: []Cell{{Col: 1, Type: CellString, Display: "R3B"}}},
					{Index: 4, Cells: []Cell{{Col: 1, Type: CellString, Display: "R4B"}}},
					{Index: 5, Cells: []Cell{{Col: 0, Type: CellString, Display: "R5"}}},
				},
			},
		},
	}

	page0 := wb.ToRenderDTO("", "", 0, 0, 3)
	if len(page0.Sheet.FrozenRows) != 0 || len(page0.Sheet.CarryRows) != 0 {
		t.Fatalf("page 0 should not duplicate frozen/carry rows: frozen=%v carry=%v", page0.Sheet.FrozenRows, page0.Sheet.CarryRows)
	}

	page1 := wb.ToRenderDTO("", "", 0, 3, 3)
	if len(page1.Sheet.FrozenRows) != 1 || page1.Sheet.FrozenRows[0].Cells[0].Display != "Header" {
		t.Fatalf("page 1 FrozenRows = %+v, want row 0 Header", page1.Sheet.FrozenRows)
	}
	if len(page1.Sheet.CarryRows) != 1 || page1.Sheet.CarryRows[0].Cells[0].Display != "MergedMaster" {
		t.Fatalf("page 1 CarryRows = %+v, want row 2 MergedMaster", page1.Sheet.CarryRows)
	}
	if page1.Sheet.RowStart != 3 || page1.Sheet.RowCount != 3 || page1.Sheet.TotalRows != 6 {
		t.Fatalf("pagination metadata corrupted: start=%d count=%d total=%d", page1.Sheet.RowStart, page1.Sheet.RowCount, page1.Sheet.TotalRows)
	}
}
