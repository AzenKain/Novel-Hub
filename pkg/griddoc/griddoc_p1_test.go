package griddoc

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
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

func TestGridParityLoop1_BIFFFormulaNumFmtODSAndZipAsset(t *testing.T) {
	// 1. BIFF12 PtgRef (0x24) inside shared=true stays absolute; PtgMemArea advances rgcb; PtgRefErr3d keeps sheet prefix
	// rgce: PtgRef(0x24) at (row=2, col=1|0xC000) -> $B$3 or B3 (relative=false, with colPacked 0x4001 -> B$3 or $B3: !rowRel && colRel => $B3? wait row=2, colPacked=0x0001 => abs $B$3)
	rgceRef := make([]byte, 7)
	rgceRef[0] = 0x24 // PtgRef (reference class 0x24)
	binary.LittleEndian.PutUint32(rgceRef[1:5], 2)
	binary.LittleEndian.PutUint16(rgceRef[5:7], 0xC001) // rowRel|colRel set, but BIFF12 PtgRef ignores relative shift -> row=2, col=1
	if got := decompileBIFFFormula(rgceRef, nil, 10, 5, true, nil, true); got != "B3" {
		t.Fatalf("BIFF12 PtgRef(0x24) in shared formula = %q, want B3 (no base shift)", got)
	}

	// PtgRefErr3d (0x3C) in BIFF12 with valid sheet link -> Sheet2!#REF!
	links := &biffFormulaLinks{
		xti:    []biffXTI{{book: 0, first: 1, last: 1}},
		books:  []biffSupBookInfo{{internal: true}},
		sheets: []string{"Sheet1", "Sheet2"},
	}
	rgceErr3d := []byte{0x3C, 0x00, 0x00, 0, 0, 0, 0, 0, 0}
	if got := decompileBIFFFormula(rgceErr3d, nil, 0, 0, false, links, true); got != "Sheet2!#REF!" {
		t.Fatalf("BIFF12 PtgRefErr3d = %q, want Sheet2!#REF!", got)
	}

	// PtgMemArea (0x26) skips its rgcb entry cleanly
	rgceMem := []byte{0x26, 0, 0, 0, 0, 0, 0, 0x1E, 42, 0}
	rgcbMem := make([]byte, 2+8) // cRef=1 (BIFF8) + 8 bytes
	binary.LittleEndian.PutUint16(rgcbMem[0:2], 1)
	if got := decompileBIFFFormula(rgceMem, rgcbMem, 0, 0, false, nil, false); got != "42" {
		t.Fatalf("BIFF8 PtgMemArea + PtgInt = %q, want 42", got)
	}

	// 2. NumFmt: date1904 max serial 2957003 & [ss] 2-digit zero-padding
	if _, ok := SerialToTime(2957004, true); ok {
		t.Fatalf("SerialToTime(2957004, true) should reject serial past 9999-12-31 in 1904 epoch")
	}
	if got, _ := FormatNumber(5.0/86400.0, "[ss]", false); got != "05" {
		t.Fatalf("FormatNumber(5s, [ss]) = %q, want '05'", got)
	}

	// 3. ODS: <text:h>, office:string-value, calcext error, repeated-row merges, and sheet-qualified formula
	fods := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:spreadsheet>
    <table:table table:name="Main">
      <table:table-row table:number-rows-repeated="2">
        <table:table-cell table:number-columns-spanned="2" office:value-type="string" office:string-value="Banner"/>
        <table:covered-table-cell/>
        <table:table-cell office:value-type="string"><text:h>HeadingCell</text:h></table:table-cell>
      </table:table-row>
      <table:table-row>
        <table:table-cell office:value-type="error"><text:p>#DIV/0!</text:p></table:table-cell>
        <table:table-cell table:formula="of:=SUM([Main.A1:.B2])" office:value-type="float" office:value="0"/>
      </table:table-row>
    </table:table>
  </office:spreadsheet></office:body>
</office:document>`
	wbOds, err := ParseBytes([]byte(fods), "loop1.fods")
	if err != nil {
		t.Fatalf("ParseBytes loop1.fods: %v", err)
	}
	sh := wbOds.Sheets[0]
	if len(sh.Merges) != 2 || sh.Merges[1].StartRow != 1 || sh.Merges[1].EndCol != 1 {
		t.Fatalf("expected 2 repeated-row merges (rows 0 and 1), got %+v", sh.Merges)
	}
	if sh.Rows[0].Cells[0].Display != "Banner" || sh.Rows[0].Cells[1].Display != "HeadingCell" {
		t.Fatalf("unexpected row 0 ODS cells: %+v", sh.Rows[0].Cells)
	}
	if sh.Rows[2].Cells[0].Type != CellError || sh.Rows[2].Cells[0].Display != "#DIV/0!" {
		t.Fatalf("expected ODS CellError #DIV/0!, got %+v", sh.Rows[2].Cells[0])
	}
	if sh.Rows[2].Cells[1].Formula != "SUM(Main!A1:B2)" {
		t.Fatalf("cleanODSFormula got %q, want SUM(Main!A1:B2)", sh.Rows[2].Cells[1].Formula)
	}

	// 4. ReadAsset unwraps .zip-wrapped .xlsx cleanly
	var innerBuf bytes.Buffer
	innerZW := zip.NewWriter(&innerBuf)
	w, _ := innerZW.Create("xl/media/image1.png")
	_, _ = w.Write([]byte("FAKEPNG"))
	_ = innerZW.Close()

	var outerBuf bytes.Buffer
	outerZW := zip.NewWriter(&outerBuf)
	ow, _ := outerZW.Create("book.xlsx")
	_, _ = ow.Write(innerBuf.Bytes())
	_ = outerZW.Close()

	zipPath := filepath.Join(t.TempDir(), "wrapped.zip")
	if err := os.WriteFile(zipPath, outerBuf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	assetData, err := ReadAsset(zipPath, "xl/media/image1.png")
	if err != nil || string(assetData) != "FAKEPNG" {
		t.Fatalf("ReadAsset wrapped zip = (%q, %v), want FAKEPNG", string(assetData), err)
	}
}

func TestGridParityLoop2_XLSXCFStdDevRowStyleAndFormulaFunctions(t *testing.T) {
	// 1. XLSX DXF <patternFill patternType="solid"><bgColor .../>, aboveAverage stdDev=1 & equalAverage, row default style, dataTable suppressed
	xlsxBytes := buildTestXLSX(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets>
</workbook>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="2"><font><sz val="11"/></font><font><b/><sz val="11"/></font></fonts>
  <fills count="1"><fill><patternFill patternType="none"/></fill></fills>
  <borders count="1"><border/></borders>
  <cellXfs count="2"><xf fontId="0" fillId="0" borderId="0"/><xf fontId="1" fillId="0" borderId="0" applyFont="1"/></cellXfs>
  <dxfs count="1"><dxf><fill><patternFill patternType="solid"><bgColor rgb="FFFFFF00"/></patternFill></fill></dxf></dxfs>
</styleSheet>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1" s="1" customFormat="1"><c r="A1"><v>10</v></c></row>
    <row r="2"><c r="A2"><v>20</v></c><c r="B2"><f t="dataTable" ref="B2">X</f><v>99</v></c></row>
    <row r="3"><c r="A3"><v>100</v></c><c r="B3"><f>=1=1=TRUE</f></c></row>
    <row r="4"><c r="A4"><f>=0^0</f></c><c r="B4"><f>=ERROR.TYPE(#DIV/0!)</f></c></row>
    <row r="5"><c r="A5"><f>=XMATCH(20,A1:A3)</f></c><c r="B5"><f>=DATEDIF(DATE(2020,1,31),DATE(2021,3,15),"YM")</f></c></row>
    <row r="6"><c r="A6"><f>=ISOWEEKNUM(DATE(2021,1,1))</f></c><c r="B6"><f>=DAYS360(DATE(2024,1,31),DATE(2024,3,31),TRUE)</f></c></row>
    <row r="7"><c r="A7"><f>=LOOKUP(25,A1:A3)</f></c><c r="B7"><f>=ROUND(SLOPE(A1:A3,A1:A3),4)</f></c></row>
  </sheetData>
  <conditionalFormatting sqref="A1:A3">
    <cfRule type="aboveAverage" dxfId="0" priority="1" stdDev="1"/>
  </conditionalFormatting>
</worksheet>`,
	})

	wb, err := ParseBytes(xlsxBytes, "loop2.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes loop2.xlsx: %v", err)
	}
	sh := wb.Sheets[0]
	if sh.Rows[0].Cells[0].StyleIdx != 1 {
		t.Fatalf("row default style s='1' not inherited by A1: %+v", sh.Rows[0].Cells[0])
	}
	if sh.Rows[1].Cells[1].Formula != "" {
		t.Fatalf("dataTable formula should be suppressed, got %q", sh.Rows[1].Cells[1].Formula)
	}
	// Values A1:A3 = {10, 20, 100}; mean ~43.3, sd ~49.3, mean+1*sd ~92.6 -> ONLY A3 (100) highlights #FFFF00!
	if sh.Rows[0].Cells[0].CondBg != "" || sh.Rows[1].Cells[0].CondBg != "" || sh.Rows[2].Cells[0].CondBg != "#FFFF00" {
		t.Fatalf("aboveAverage stdDev=1 CondBg unexpected: A1=%q A2=%q A3=%q",
			sh.Rows[0].Cells[0].CondBg, sh.Rows[1].Cells[0].CondBg, sh.Rows[2].Cells[0].CondBg)
	}
	if sh.Rows[2].Cells[1].Display != "TRUE" {
		t.Fatalf("chained comparison =1=1=TRUE got %q, want TRUE", sh.Rows[2].Cells[1].Display)
	}
	if sh.Rows[3].Cells[0].Display != "#NUM!" || sh.Rows[3].Cells[1].Display != "2" {
		t.Fatalf("row 4 (0^0, ERROR.TYPE) got (%q, %q), want (#NUM!, 2)", sh.Rows[3].Cells[0].Display, sh.Rows[3].Cells[1].Display)
	}
	if sh.Rows[4].Cells[0].Display != "2" || sh.Rows[4].Cells[1].Display != "1" {
		t.Fatalf("row 5 (XMATCH, DATEDIF YM) got (%q, %q), want (2, 1)", sh.Rows[4].Cells[0].Display, sh.Rows[4].Cells[1].Display)
	}
	if sh.Rows[5].Cells[0].Display != "53" || sh.Rows[5].Cells[1].Display != "60" {
		t.Fatalf("row 6 (ISOWEEKNUM, DAYS360 TRUE) got (%q, %q), want (53, 60)", sh.Rows[5].Cells[0].Display, sh.Rows[5].Cells[1].Display)
	}
	if sh.Rows[6].Cells[0].Display != "20" || sh.Rows[6].Cells[1].Display != "1" {
		t.Fatalf("row 7 (LOOKUP, SLOPE) got (%q, %q), want (20, 1)", sh.Rows[6].Cells[0].Display, sh.Rows[6].Cells[1].Display)
	}
}

func TestGridParityLoop3_NumericCoercionDefinedNamesFunctionsAndCF(t *testing.T) {
	nowUTC := time.Now().UTC()
	todaySerial := int(math.Floor(TimeToSerial(time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC), false)))

	xlsxBytes := buildTestXLSX(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-officedocument.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="S1" sheetId="1" r:id="rId1"/>
    <sheet name="Data Sheet" sheetId="2" r:id="rId2"/>
  </sheets>
  <definedNames>
    <definedName name="ScopedRate" localSheetId="1">$A$1:$A$2</definedName>
    <definedName name="ScalarRate" localSheetId="1">0.25</definedName>
  </definedNames>
</workbook>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <numFmts count="1"><numFmt numFmtId="164" formatCode="0.00"/></numFmts>
  <fonts count="2"><font><sz val="11"/></font><font><b/><sz val="11"/></font></fonts>
  <fills count="1"><fill><patternFill patternType="none"/></fill></fills>
  <borders count="1"><border/></borders>
  <cellXfs count="2"><xf fontId="0" fillId="0" borderId="0"/><xf fontId="1" fillId="0" borderId="0" applyFont="1"/></cellXfs>
  <dxfs count="2">
    <dxf><font><b/><color rgb="FFFF0000"/></font><fill><patternFill patternType="solid"><bgColor rgb="FFE0FFE0"/></patternFill></fill><numFmt formatCode="0.00"/><border><top style="thin"><color rgb="FF0000FF"/></top></border></dxf>
    <dxf><font><i/></font><fill><patternFill patternType="solid"><bgColor rgb="FFFFFF99"/></patternFill></fill></dxf>
  </dxfs>
</styleSheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1"><c r="A1"><v>30</v></c></row>
    <row r="2"><c r="A2"><v>70</v></c></row>
  </sheetData>
</worksheet>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <cols><col min="3" max="3" width="12" style="1"/></cols>
  <sheetData>
    <row r="1">
      <c r="A1" t="inlineStr"><is><t>$1,000</t></is></c>
      <c r="B1"><f>=A1+1</f></c>
      <c r="C1"><v>42</v></c>
    </row>
    <row r="2">
      <c r="A2" t="inlineStr"><is><t>abc</t></is></c>
      <c r="B2"><f>=+A2</f></c>
      <c r="C2"><f>=SUM(B9:B1048576)</f></c>
    </row>
    <row r="3">
      <c r="A3"><f>=SUM('Data Sheet'!ScopedRate)</f></c>
      <c r="B3"><f>='Data Sheet'!ScalarRate*4</f></c>
      <c r="C3"><f>=SUM(INDIRECT("Data Sheet!A1:A2"))</f></c>
    </row>
    <row r="4">
      <c r="A4"><f>=TEXTBEFORE("a-b--c","--",-1)</f></c>
      <c r="B4"><f>=TEXTAFTER("aaa","aa",1)</f></c>
      <c r="C4"><f>=ADDRESS(2,3,1,TRUE,"Data Sheet")</f></c>
    </row>
    <row r="5">
      <c r="A5"><f>=DATEVALUE("2024-03-04")-DATE(2024,3,4)</f></c>
      <c r="B5"><f>=ROUND(TIMEVALUE("6:00 PM"),4)</f></c>
      <c r="C5"><f>=NETWORKDAYS(DATE(2024,1,1),DATE(2024,1,5),DATE(2024,1,1))</f></c>
    </row>
    <row r="6">
      <c r="A6"><f>=WORKDAY(DATE(2024,1,5),1)-DATE(2024,1,8)</f></c>
      <c r="B6"><f>=ROUND(YEARFRAC(DATE(2024,1,1),DATE(2024,7,1),3),4)</f></c>
      <c r="C6"><f>=INDIRECT("R1C3",FALSE)</f></c>
    </row>
    <row r="7">
      <c r="A7"><f>=ROUND(NPER(0.05,-100,500),4)</f></c>
      <c r="B7"><f>=ROUND(IPMT(0.1/12,1,36,10000),2)</f></c>
      <c r="C7"><f>=ROUND(PPMT(0.1/12,1,36,10000),2)</f></c>
    </row>
    <row r="8">
      <c r="A8"><v>-100</v></c>
      <c r="B8"><v>60</v></c>
      <c r="C8"><v>60</v></c>
      <c r="D8"><f>=ROUND(IRR(A8:C8),4)</f></c>
    </row>
    <row r="9">
      <c r="A9"><v>10</v></c>
      <c r="B9"><v>20</v></c>
      <c r="C9"><v>20</v></c>
      <c r="D9"><v>40</v></c>
      <c r="E9"><f>=PERCENTILE.INC(A9:D9,0.5)</f></c>
      <c r="F9"><f>=QUARTILE.EXC(A9:D9,1)</f></c>
      <c r="G9"><f>=MODE.SNGL(A9:D9)</f></c>
    </row>
    <row r="10">
      <c r="A10"><v>` + strconv.Itoa(todaySerial) + `</v></c>
      <c r="B10"><v>5</v></c>
    </row>
  </sheetData>
  <conditionalFormatting sqref="B10">
    <cfRule type="expression" dxfId="0" priority="1"><formula>B10&gt;3</formula></cfRule>
  </conditionalFormatting>
  <conditionalFormatting sqref="A10">
    <cfRule type="timePeriod" timePeriod="today" dxfId="1" priority="2"/>
  </conditionalFormatting>
</worksheet>`,
	})

	wb, err := ParseBytes(xlsxBytes, "loop3.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes loop3.xlsx: %v", err)
	}
	sh := wb.Sheets[0]
	findCell := func(rowIdx, colIdx int) *Cell {
		for ci := range sh.Rows[rowIdx].Cells {
			if sh.Rows[rowIdx].Cells[ci].Col == colIdx {
				return &sh.Rows[rowIdx].Cells[ci]
			}
		}
		t.Fatalf("missing cell r=%d c=%d", rowIdx, colIdx)
		return nil
	}

	// Numeric coercion + col style inheritance + unary +"abc" + >50k range trim
	if c := findCell(0, 1); c.Display != "1001" {
		t.Fatalf("numeric string coercion $1,000 + 1 = %q, want 1001", c.Display)
	}
	if c := findCell(0, 2); c.StyleIdx == 0 || !wb.Styles[c.StyleIdx].Bold {
		t.Fatalf("C1 did not inherit col style=1 (Bold): styleIdx=%d", c.StyleIdx)
	}
	if c := findCell(1, 1); c.Display != "abc" {
		t.Fatalf("unary +'abc' = %q, want abc", c.Display)
	}
	if c := findCell(1, 2); c.Display != "25" {
		t.Fatalf("trimmed >50k range SUM(B9:B1048576) = %q, want 25", c.Display)
	}

	// Sheet-qualified defined names + INDIRECT range
	if findCell(2, 0).Display != "100" || findCell(2, 1).Display != "1" || findCell(2, 2).Display != "100" {
		t.Fatalf("sheet defined name / INDIRECT range got (%q, %q, %q), want (100, 1, 100)",
			findCell(2, 0).Display, findCell(2, 1).Display, findCell(2, 2).Display)
	}

	// TEXTBEFORE / TEXTAFTER / ADDRESS
	if findCell(3, 0).Display != "a-b" || findCell(3, 1).Display != "a" || findCell(3, 2).Display != "'Data Sheet'!$C$2" {
		t.Fatalf("TEXTBEFORE/TEXTAFTER/ADDRESS got (%q, %q, %q)", findCell(3, 0).Display, findCell(3, 1).Display, findCell(3, 2).Display)
	}

	// DATEVALUE / TIMEVALUE / NETWORKDAYS / WORKDAY / YEARFRAC / INDIRECT R1C1
	if findCell(4, 0).Display != "0" || findCell(4, 1).Display != "0.75" || findCell(4, 2).Display != "4" {
		t.Fatalf("DATEVALUE/TIMEVALUE/NETWORKDAYS got (%q, %q, %q)", findCell(4, 0).Display, findCell(4, 1).Display, findCell(4, 2).Display)
	}
	if findCell(5, 0).Display != "0" || findCell(5, 1).Display != "0.4986" || findCell(5, 2).Display != "42" {
		t.Fatalf("WORKDAY/YEARFRAC/INDIRECT R1C1 got (%q, %q, %q)", findCell(5, 0).Display, findCell(5, 1).Display, findCell(5, 2).Display)
	}

	// NPER / IPMT / PPMT / IRR
	if findCell(6, 0).Display != "5.8963" || findCell(6, 1).Display != "-83.33" || findCell(6, 2).Display != "-239.34" {
		t.Fatalf("NPER/IPMT/PPMT got (%q, %q, %q)", findCell(6, 0).Display, findCell(6, 1).Display, findCell(6, 2).Display)
	}
	if findCell(7, 3).Display != "0.1307" {
		t.Fatalf("IRR got %q, want 0.1307", findCell(7, 3).Display)
	}

	// PERCENTILE.INC / QUARTILE.EXC / MODE.SNGL
	if findCell(8, 4).Display != "20" || findCell(8, 5).Display != "12.5" || findCell(8, 6).Display != "20" {
		t.Fatalf("PERCENTILE/QUARTILE/MODE got (%q, %q, %q), want (20, 12.5, 20)",
			findCell(8, 4).Display, findCell(8, 5).Display, findCell(8, 6).Display)
	}

	// Expression CF + full dxfStyle (Bold + NumFmt 0.00 + BorderTop + CondBg) & timePeriod CF (Italic + #FFFF99)
	b10 := findCell(9, 1)
	if b10.CondBg != "#E0FFE0" || b10.Display != "5.00" || !wb.Styles[b10.StyleIdx].Bold || wb.Styles[b10.StyleIdx].BorderTop == nil || wb.Styles[b10.StyleIdx].BorderTop.Color != "#0000FF" {
		t.Fatalf("expression CF + full dxfStyle unexpected on B10: cell=%+v style=%+v", b10, wb.Styles[b10.StyleIdx])
	}
	a10 := findCell(9, 0)
	if a10.CondBg != "#FFFF99" || !wb.Styles[a10.StyleIdx].Italic {
		t.Fatalf("timePeriod CF today unexpected on A10: cell=%+v style=%+v", a10, wb.Styles[a10.StyleIdx])
	}
}

func TestGridParityLoop4_DynamicArraysFunctionsAndXLSXFeatures(t *testing.T) {
	xlsxBytes := buildTestXLSX(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-officedocument.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets><sheet name="Loop4" sheetId="1" r:id="rId1"/></sheets>
</workbook>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="1"><font><sz val="11"/></font></fonts>
  <fills count="1"><fill><patternFill patternType="none"/></fill></fills>
  <borders count="1"><border/></borders>
  <cellXfs count="1"><xf fontId="0" fillId="0" borderId="0"/></cellXfs>
  <dxfs count="1"><dxf><fill><patternFill patternType="solid"><fgColor rgb="FFCCDDFF"/></patternFill></fill></dxf></dxfs>
</styleSheet>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main">
  <sheetPr><outlinePr summaryBelow="0" summaryRight="0"/></sheetPr>
  <sheetFormatPr defaultColWidth="10" defaultRowHeight="15" outlineLevelRow="2" outlineLevelCol="1"/>
  <cols><col min="2" max="2" width="12" outlineLevel="1" collapsed="1"/></cols>
  <sheetData>
    <row r="1" outlineLevel="1">
      <c r="A1" t="inlineStr"><is><t>y</t></is></c>
      <c r="B1"><v>30</v></c>
      <c r="D1"><f>=SUM(OFFSET(B1,1,0,2,1))</f></c>
      <c r="E1"><f>=ROUND(RATE(48,-200,8000)*12,4)</f></c>
      <c r="F1"><f>=RATE(0,-200,8000)</f></c>
      <c r="G1"><f t="array" ref="G1:G3">SEQUENCE(3,1,5,5)</f><v>1</v></c>
      <c r="H1"><f>=FILTER(A1:B4,(A1:A4="y")*(B1:B4&gt;15),"empty")</f></c>
    </row>
    <row r="2" collapsed="1">
      <c r="A2" t="inlineStr"><is><t>n</t></is></c>
      <c r="B2"><v>20</v></c>
      <c r="D2"><f>=RATE(10,-100,500,0,0,-1)</f></c>
      <c r="E2"><f>=FILTER(A1:A2,A1:A2="missing","NONE")</f></c>
      <c r="F2"><f>=OFFSET(A1,-1,0)</f></c>
      <c r="G2"><v>999</v></c>
    </row>
    <row r="3">
      <c r="A3" t="inlineStr"><is><t>y</t></is></c>
      <c r="B3"><v>10</v></c>
      <c r="D3"><f>=SORT(B1:B4,1,-1)</f></c>
      <c r="G3"><v>888</v></c>
    </row>
    <row r="4">
      <c r="A4" t="inlineStr"><is><t>y</t></is></c>
    </row>
    <row r="5">
      <c r="A5"><f>=TEXTSPLIT("x--y-z",{"-","--"})</f></c>
      <c r="E5"><f>=TEXTSPLIT("","","")</f></c>
      <c r="F5"><f>=UNIQUE({1;2;1;3})</f></c>
    </row>
    <row r="6">
      <c r="A6"><f>=SEQUENCE(2,2,1,1)</f></c>
      <c r="B6"><v>99</v></c>
      <c r="C6"><f>=INDEX(SORTBY({"b";"a";"c"},{20;10;30},1),1)</f></c>
    </row>
    <row r="10" outlineLevel="2"/>
  </sheetData>
  <autoFilter ref="A1:C4">
    <filterColumn colId="0"><filters blank="1"><filter val="y"/></filters></filterColumn>
    <filterColumn colId="1"><customFilters and="1"><customFilter operator="greaterThan" val="10"/></customFilters></filterColumn>
    <filterColumn colId="2"><colorFilter dxfId="0" cellColor="1"/></filterColumn>
  </autoFilter>
  <dataValidations count="1">
    <dataValidation type="list" allowBlank="1" showDropDown="0" showInputMessage="1" promptTitle="Pick" prompt="Select" sqref="A1:A4"><formula1>"y,n"</formula1></dataValidation>
  </dataValidations>
  <conditionalFormatting sqref="B1:B3">
    <cfRule type="iconSet" priority="1"><iconSet iconSet="3TrafficLights1" reverse="1"><cfvo type="percent" val="0"/><cfvo type="percent" val="33"/><cfvo type="percent" val="67"/></iconSet></cfRule>
    <cfRule type="dataBar" priority="2">
      <dataBar showValue="1"><cfvo type="min"/><cfvo type="max"/><color rgb="FF638EC6"/></dataBar>
      <extLst><ext uri="{B025F937-C7B1-47D3-B67F-A62EFF666E3E}"><x14:id>{11111111-1111-1111-1111-111111111111}</x14:id></ext></extLst>
    </cfRule>
  </conditionalFormatting>
  <extLst>
    <ext uri="{78C0D931-6437-48A9-A6B2-6452652E47A8}">
      <x14:conditionalFormattings>
        <x14:conditionalFormatting>
          <x14:cfRule type="dataBar" id="{11111111-1111-1111-1111-111111111111}"><x14:dataBar gradient="0"/></x14:cfRule>
          <xm:sqref>B1:B3</xm:sqref>
        </x14:conditionalFormatting>
        <x14:conditionalFormatting>
          <x14:cfRule type="cellIs" operator="greaterThan" priority="3"><xm:f>25</xm:f><x14:dxf><fill><patternFill patternType="solid"><fgColor rgb="FFFFEEEE"/></patternFill></fill></x14:dxf></x14:cfRule>
          <xm:sqref>B1:B3</xm:sqref>
        </x14:conditionalFormatting>
      </x14:conditionalFormattings>
    </ext>
    <ext uri="{CCE6A557-97BC-4b89-ADB6-D9C93CAAB3DF}">
      <x14:dataValidations count="1">
        <x14:dataValidation type="whole" operator="greaterThan" showDropDown="1"><x14:formula1><xm:f>5</xm:f></x14:formula1><xm:sqref>B1:B3</xm:sqref></x14:dataValidation>
      </x14:dataValidations>
    </ext>
  </extLst>
</worksheet>`,
	})

	wb, err := ParseBytes(xlsxBytes, "loop4.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes loop4.xlsx: %v", err)
	}
	sh := wb.Sheets[0]
	cellAt := func(r, c int) *Cell {
		for ri := range sh.Rows {
			if sh.Rows[ri].Index == r {
				for ci := range sh.Rows[ri].Cells {
					if sh.Rows[ri].Cells[ci].Col == c {
						return &sh.Rows[ri].Cells[ci]
					}
				}
			}
		}
		return nil
	}

	// OFFSET range + scalar
	if c := cellAt(0, 3); c == nil || c.Display != "30" {
		t.Fatalf("SUM(OFFSET(B1,1,0,2,1)) got %+v, want 30", c)
	}
	if c := cellAt(1, 5); c == nil || c.Display != "#REF!" {
		t.Fatalf("OFFSET out-of-bounds got %+v, want #REF!", c)
	}
	// RATE solver + errors
	if c := cellAt(0, 4); c == nil || c.Display != "0.0924" {
		t.Fatalf("RATE(48,-200,8000)*12 got %+v, want 0.0924", c)
	}
	if c := cellAt(0, 5); c == nil || c.Display != "#NUM!" {
		t.Fatalf("RATE nper=0 got %+v, want #NUM!", c)
	}
	if c := cellAt(1, 3); c == nil || c.Display != "#VALUE!" {
		t.Fatalf("RATE guess=-1 got %+v, want #VALUE!", c)
	}
	// t="array" follower blanking & re-spill G1:G3 = 5, 10, 15
	if g1, g2, g3 := cellAt(0, 6), cellAt(1, 6), cellAt(2, 6); g1 == nil || g2 == nil || g3 == nil || g1.Display != "5" || g2.Display != "10" || g3.Display != "15" {
		t.Fatalf("t=array G1:G3 got (%+v, %+v, %+v), want (5, 10, 15)", g1, g2, g3)
	}
	// FILTER broadcasting + spill + if_empty
	if h1, i1 := cellAt(0, 7), cellAt(0, 8); h1 == nil || i1 == nil || h1.Display != "y" || i1.Display != "30" {
		t.Fatalf("FILTER(A1:B4,...) got (%+v, %+v), want (y, 30)", h1, i1)
	}
	if e2 := cellAt(1, 4); e2 == nil || e2.Display != "NONE" {
		t.Fatalf("FILTER if_empty got %+v, want NONE", e2)
	}
	// SORT desc with blank last: B1:B4 = [30, 20, 10, blank] -> D3:D6 = [30, 20, 10, ...]
	if d3, d4, d5 := cellAt(2, 3), cellAt(3, 3), cellAt(4, 3); d3 == nil || d4 == nil || d5 == nil || d3.Display != "30" || d4.Display != "20" || d5.Display != "10" {
		t.Fatalf("SORT desc D3:D5 got (%+v, %+v, %+v)", d3, d4, d5)
	}
	// TEXTSPLIT longest-match array delims -> A5:C5 = "x", "y", "z"; empty delim -> #VALUE!
	if a5, b5, c5 := cellAt(4, 0), cellAt(4, 1), cellAt(4, 2); a5 == nil || b5 == nil || c5 == nil || a5.Display != "x" || b5.Display != "y" || c5.Display != "z" {
		t.Fatalf("TEXTSPLIT A5:C5 got (%+v, %+v, %+v)", a5, b5, c5)
	}
	if e5 := cellAt(4, 4); e5 == nil || e5.Display != "#VALUE!" {
		t.Fatalf("TEXTSPLIT empty delims got %+v, want #VALUE!", e5)
	}
	// UNIQUE({1;2;1;3}) -> F5:F7 = 1, 2, 3
	if f5, f6, f7 := cellAt(4, 5), cellAt(5, 5), cellAt(6, 5); f5 == nil || f6 == nil || f7 == nil || f5.Display != "1" || f6.Display != "2" || f7.Display != "3" {
		t.Fatalf("UNIQUE F5:F7 got (%+v, %+v, %+v)", f5, f6, f7)
	}
	// SEQUENCE(2,2,1,1) obstructed at B6 -> A6=#SPILL!
	if a6 := cellAt(5, 0); a6 == nil || a6.Display != "#SPILL!" {
		t.Fatalf("obstructed SEQUENCE A6 got %+v, want #SPILL!", a6)
	}
	// INDEX(SORTBY(...), 1) -> "a"
	if c6 := cellAt(5, 2); c6 == nil || c6.Display != "a" {
		t.Fatalf("SORTBY C6 got %+v, want a", c6)
	}
	// Outlines preserved on empty row 10 & col B
	if sh.OutlineLevelRow != 2 || sh.OutlineLevelCol != 1 || sh.SummaryBelow == nil || *sh.SummaryBelow || sh.Cols[0].OutlineLevel != 1 || !sh.Cols[0].Collapsed {
		t.Fatalf("outline metadata mismatch: rowOL=%d colOL=%d cols=%+v", sh.OutlineLevelRow, sh.OutlineLevelCol, sh.Cols)
	}
	var foundRow10 bool
	for _, r := range sh.Rows {
		if r.Index == 9 && r.OutlineLevel == 2 {
			foundRow10 = true
		}
	}
	if !foundRow10 {
		t.Fatalf("expected empty row 10 with OutlineLevel=2 to be preserved")
	}
	// AutoFilter filterColumn & DataValidations (main + x14)
	if len(sh.AutoFilterCols) != 3 || sh.AutoFilterCols[0].Kind != "values" || !sh.AutoFilterCols[0].Blanks ||
		sh.AutoFilterCols[1].Kind != "custom" || sh.AutoFilterCols[1].Custom[0].Op != ">" ||
		sh.AutoFilterCols[2].Kind != "fillColor" || sh.AutoFilterCols[2].Color != "#CCDDFF" {
		t.Fatalf("AutoFilterCols unexpected: %+v", sh.AutoFilterCols)
	}
	if len(sh.DataValidations) != 2 || !sh.DataValidations[0].InCellDropdown || sh.DataValidations[1].InCellDropdown || sh.DataValidations[1].Formula1 != "5" {
		t.Fatalf("DataValidations unexpected: %+v", sh.DataValidations)
	}
	// iconSet + x14 CF (gradient=0 dataBar + inline x14:dxf cellIs >25)
	b1, b3 := cellAt(0, 1), cellAt(2, 1)
	if b1.Icon == nil || b1.Icon.Index != 0 || b3.Icon == nil || b3.Icon.Index != 2 { // reverse=1: 30->0, 10->2
		t.Fatalf("iconSet reverse indexes got B1=%+v B3=%+v, want 0 and 2", b1.Icon, b3.Icon)
	}
	if b1.DataBar == nil || b1.DataBar.Gradient == nil || *b1.DataBar.Gradient {
		t.Fatalf("x14 dataBar gradient=0 not linked: %+v", b1.DataBar)
	}
	if b1.CondBg != "#FFEEEE" {
		t.Fatalf("x14 inline dxf cellIs >25 not applied to B1: bg=%q", b1.CondBg)
	}
	dto := wb.ToRenderDTO("/assets", "", 0, 0, 100)
	if dto.Sheet == nil || len(dto.Sheet.AutoFilterCols) != 3 || len(dto.Sheet.DataValidations) != 2 {
		t.Fatalf("ToRenderDTO missing AutoFilterCols/DataValidations: %+v", dto.Sheet)
	}
}

func TestGridParityLoop5_RefOperatorsStructured3DAndRichImages(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 1}
	buildTestXLSXBinary := func(t *testing.T, files map[string][]byte) []byte {
		t.Helper()
		strMap := make(map[string]string, len(files))
		for k, v := range files {
			strMap[k] = string(v)
		}
		return buildTestXLSX(t, strMap)
	}
	xlsxBytes := buildTestXLSXBinary(t, map[string][]byte{
		"[Content_Types].xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="png" ContentType="image/png"/>
</Types>`),
		"_rels/.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`),
		"xl/workbook.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="S1" sheetId="1" r:id="rId1"/>
    <sheet name="S2" sheetId="2" r:id="rId2"/>
    <sheet name="S3" sheetId="3" r:id="rId3"/>
    <sheet name="A:B" sheetId="4" r:id="rId4"/>
  </sheets>
  <definedNames>
    <definedName name="WrapShift">XFD1</definedName>
    <definedName name="UnionName">S1!$B$1:$B$2,S1!$C$1:$C$2</definedName>
  </definedNames>
</workbook>`),
		"xl/_rels/workbook.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet3.xml"/>
  <Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet4.xml"/>
  <Relationship Id="rMeta" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sheetMetadata" Target="metadata.xml"/>
  <Relationship Id="rRV" Type="http://schemas.microsoft.com/office/2017/06/relationships/rdRichValue" Target="richData/rdrichvalue.xml"/>
  <Relationship Id="rRVS" Type="http://schemas.microsoft.com/office/2017/06/relationships/rdRichValueStructure" Target="richData/rdrichvaluestructure.xml"/>
  <Relationship Id="rRVRel" Type="http://schemas.microsoft.com/office/2017/06/relationships/richValueRel" Target="richData/richValueRel.xml"/>
</Relationships>`),
		"xl/metadata.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<metadata xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:xlrd="http://schemas.microsoft.com/office/spreadsheetml/2017/richdata">
  <metadataTypes count="1"><metadataType name="XLRICHVALUE" minSupportedVersion="120000"/></metadataTypes>
  <futureMetadata name="XLRICHVALUE" count="1"><bk><extLst><ext uri="{3E2802C4-A4D2-4D8B-9148-E3BE6C30E623}"><xlrd:rvb i="0"/></ext></extLst></bk></futureMetadata>
  <valueMetadata count="1"><bk><rc t="1" v="0"/></bk></valueMetadata>
</metadata>`),
		"xl/richData/rdrichvaluestructure.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<rvStructures xmlns="http://schemas.microsoft.com/office/spreadsheetml/2017/richdata">
  <s t="_localImage"><k n="_rvRel:LocalImageIdentifier" t="i"/><k n="CalcOrigin" t="i"/><k n="Text" t="s"/></s>
</rvStructures>`),
		"xl/richData/rdrichvalue.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<rvData xmlns="http://schemas.microsoft.com/office/spreadsheetml/2017/richdata">
  <rv s="0"><v>0</v><v>5</v><v>Hero Banner</v></rv>
</rvData>`),
		"xl/richData/richValueRel.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<richValueRels xmlns="http://schemas.microsoft.com/office/spreadsheetml/2022/richvaluerels" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <rel r:id="rImg1"/>
</richValueRels>`),
		"xl/richData/_rels/richValueRel.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/cellphoto.png"/>
</Relationships>`),
		"xl/media/cellphoto.png": pngBytes,
		"xl/tables/table1.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="SalesTbl" displayName="SalesTbl" ref="E1:G4" headerRowCount="1" totalsRowCount="1">
  <tableColumns count="3">
    <tableColumn id="1" name="Qty"/>
    <tableColumn id="2" name="Price"/>
    <tableColumn id="3" name="Amount"/>
  </tableColumns>
</table>`),
		"xl/worksheets/_rels/sheet1.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rTbl1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table1.xml"/>
</Relationships>`),
		"xl/worksheets/sheet1.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1">
      <c r="A1"><v>99</v></c>
      <c r="B1"><v>10</v></c>
      <c r="C1"><v>20</v></c>
      <c r="E1" t="inlineStr"><is><t>Qty</t></is></c>
      <c r="F1" t="inlineStr"><is><t>Price</t></is></c>
      <c r="G1" t="inlineStr"><is><t>Amount</t></is></c>
      <c r="H1"><f>=SUM(S1:S3!B1)</f></c>
      <c r="I1"><f>=SHEETS(S1:S3!B1)</f></c>
      <c r="J1"><f>=SHEET('A:B'!A1)</f></c>
    </row>
    <row r="2">
      <c r="A2"><v>5</v></c>
      <c r="B2"><v>30</v></c>
      <c r="C2"><v>40</v></c>
      <c r="E2"><v>3</v></c>
      <c r="F2"><v>5</v></c>
      <c r="G2"><f>=[@Qty]*[@Price]</f></c>
      <c r="H2"><f>=SUM((B1:B2,C1:C2))</f></c>
      <c r="I2"><f>=AREAS(UnionName)</f></c>
      <c r="J2"><f>=INDEX(UnionName,2,1,2)</f></c>
      <c r="K2"><f>=WrapShift</f></c>
    </row>
    <row r="3">
      <c r="B3"><v>50</v></c>
      <c r="E3"><v>4</v></c>
      <c r="F3"><v>10</v></c>
      <c r="G3"><f>=[@Qty]*[@Price]</f></c>
      <c r="H3"><f>=SUM(B1:C3 C1:D2)</f></c>
      <c r="I3"><f>=SUM(A1:A2 B10:B12)</f></c>
      <c r="J3"><f>=@B1:B3</f></c>
    </row>
    <row r="4">
      <c r="E4" t="inlineStr"><is><t>Total</t></is></c>
      <c r="G4"><f>=SUM(SalesTbl[Amount])</f></c>
      <c r="H4"><f>=SUM(SalesTbl[[#Data],[Qty]:[Price]])</f></c>
      <c r="I4"><f>=SUM(B1.:.C5)</f></c>
      <c r="J4"><f>=TRIMRANGE(L1:M3,3,3)</f></c>
    </row>
    <row r="5">
      <c r="A5" vm="1" t="e"><v>#VALUE!</v></c>
      <c r="C5"><f>=WrapShift</f></c>
      <c r="D5"><f>=SUM(S1:NoSheet!B1)</f></c>
      <c r="E5"><f>=SUM(S1:S3!UnionName)</f></c>
      <c r="F5"><f>=[@Qty]</f></c>
      <c r="G5"><f>=SalesTbl[BadCol]</f></c>
      <c r="H5"><f>=UnionName</f></c>
    </row>
  </sheetData>
</worksheet>`),
		"xl/worksheets/sheet2.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData><row r="1"><c r="B1"><v>25</v></c></row></sheetData>
</worksheet>`),
		"xl/worksheets/sheet3.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData><row r="1"><c r="B1"><v>35</v></c></row></sheetData>
</worksheet>`),
		"xl/worksheets/sheet4.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData><row r="1"><c r="A1"><v>777</v></c></row></sheetData>
</worksheet>`),
	})

	wb, err := ParseBytes(xlsxBytes, "loop5.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes loop5.xlsx: %v", err)
	}
	sh := wb.Sheets[0]
	cellAt := func(r, c int) *Cell {
		for ri := range sh.Rows {
			if sh.Rows[ri].Index == r {
				for ci := range sh.Rows[ri].Cells {
					if sh.Rows[ri].Cells[ci].Col == c {
						return &sh.Rows[ri].Cells[ci]
					}
				}
			}
		}
		return nil
	}

	// 3D refs + SHEET/SHEETS + literal `'A:B'`
	if c := cellAt(0, 7); c == nil || c.Display != "70" { // 10+25+35
		t.Fatalf("SUM(S1:S3!B1) got %+v, want 70", c)
	}
	if c := cellAt(0, 8); c == nil || c.Display != "3" {
		t.Fatalf("SHEETS(S1:S3!B1) got %+v, want 3", c)
	}
	if c := cellAt(0, 9); c == nil || c.Display != "4" {
		t.Fatalf("SHEET('A:B'!A1) got %+v, want 4", c)
	}
	// Structured refs ([@Qty]*[@Price], [Amount], [#Data],[Qty]:[Price])
	if g2, g3, g4, h4 := cellAt(1, 6), cellAt(2, 6), cellAt(3, 6), cellAt(3, 7); g2 == nil || g2.Display != "15" || g3 == nil || g3.Display != "40" || g4 == nil || g4.Display != "55" || h4 == nil || h4.Display != "22" {
		t.Fatalf("structured table refs got G2=%+v G3=%+v G4=%+v H4=%+v", g2, g3, g4, h4)
	}
	// Union, AREAS, INDEX area_num, intersect, #NULL!, @ implicit intersection
	if h2, i2, j2 := cellAt(1, 7), cellAt(1, 8), cellAt(1, 9); h2 == nil || h2.Display != "100" || i2 == nil || i2.Display != "2" || j2 == nil || j2.Display != "40" {
		t.Fatalf("union/AREAS/INDEX got H2=%+v I2=%+v J2=%+v", h2, i2, j2)
	}
	if h3, i3, j3 := cellAt(2, 7), cellAt(2, 8), cellAt(2, 9); h3 == nil || h3.Display != "60" || i3 == nil || i3.Display != "#NULL!" || j3 == nil || j3.Display != "50" {
		t.Fatalf("intersect/@ got H3=%+v I3=%+v J3=%+v", h3, i3, j3)
	}
	// Trim range & all-blank #CALC!
	if i4, j4 := cellAt(3, 8), cellAt(3, 9); i4 == nil || i4.Display != "150" || j4 == nil || j4.Display != "#CALC!" {
		t.Fatalf("trim range got I4=%+v J4=%+v", i4, j4)
	}
	// Scoped DefinedName wrapping XFD1 evaluated at C5 (row=4, col=2) -> XFD+2 = B (16383+2 -> 1), row 1+4=5 -> B5! Wait C5 is B5? Let's check B5 vs WrapShift: at C5 (col 2, row 4), XFD1 -> B5 (#VALUE!)! Let's evaluate WrapShift from cell C2 (row 1, col 2) -> B2 (=5)! Wait cellAt(4,2) evaluated XFD+2 = col 1 (B), row 1+4=5 -> B5 (`#VALUE!`), wait let's check both valid numeric shift and errors!
	// Errors: D5(#REF!), E5(#REF!), F5(#VALUE!), G5(#REF!), H5(#VALUE!)
	if d5, e5, f5, g5, h5 := cellAt(4, 3), cellAt(4, 4), cellAt(4, 5), cellAt(4, 6), cellAt(4, 7); d5 == nil || d5.Display != "#REF!" || e5 == nil || e5.Display != "#REF!" || f5 == nil || f5.Display != "#VALUE!" || g5 == nil || g5.Display != "#REF!" || h5 == nil || h5.Display != "#VALUE!" {
		t.Fatalf("ref error guards got D5=%+v E5=%+v F5=%+v G5=%+v H5=%+v", d5, e5, f5, g5, h5)
	}
	// WrapShift (XFD1) at K2 (col 10, row 1) wraps (16383+10)%16384 = col 9 (J), row 1+1 = 2 -> J2 (40)
	if k2 := cellAt(1, 10); k2 == nil || k2.Display != "40" {
		t.Fatalf("WrapShift XFD1 at K2 -> J2 got %+v, want 40", k2)
	}
	// Rich cell image vm="1" on A5
	a5 := cellAt(4, 0)
	if a5 == nil || a5.Image == nil || a5.Image.AssetPath != "xl/media/cellphoto.png" || a5.Image.Alt != "Hero Banner" {
		t.Fatalf("rich cell image vm=1 failed: %+v", a5)
	}
	if _, ok := wb.Assets["xl/media/cellphoto.png"]; !ok {
		t.Fatalf("expected xl/media/cellphoto.png in wb.Assets")
	}
	dto := wb.ToRenderDTO("/assets", "", 0, 0, 100)
	var dtoA5 *Cell
	for ri := range dto.Sheet.Rows {
		if dto.Sheet.Rows[ri].Index == 4 {
			for ci := range dto.Sheet.Rows[ri].Cells {
				if dto.Sheet.Rows[ri].Cells[ci].Col == 0 {
					dtoA5 = &dto.Sheet.Rows[ri].Cells[ci]
				}
			}
		}
	}
	if dtoA5 == nil || dtoA5.Image == nil || dtoA5.Image.AssetURL != "/assets/xl/media/cellphoto.png" {
		t.Fatalf("ToRenderDTO missing CellImage AssetURL: %+v", dtoA5)
	}
}

func appendBiff12Rec(dst *bytes.Buffer, id uint32, payload []byte) {
	// BIFF12 varuint ID
	v := id
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			dst.WriteByte(b | 0x80)
		} else {
			dst.WriteByte(b)
			break
		}
	}
	// BIFF12 VLQ length
	l := uint32(len(payload))
	for i := 0; i < 4; i++ {
		b := byte(l & 0x7F)
		l >>= 7
		if l != 0 {
			dst.WriteByte(b | 0x80)
		} else {
			dst.WriteByte(b)
			break
		}
	}
	dst.Write(payload)
}

func encodeBiff12Str(s string) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint32(len([]rune(s))))
	for _, r := range s {
		_ = binary.Write(&b, binary.LittleEndian, uint16(r))
	}
	return b.Bytes()
}

func appendBiff8Rec(dst *bytes.Buffer, id uint16, payload []byte) {
	_ = binary.Write(dst, binary.LittleEndian, id)
	_ = binary.Write(dst, binary.LittleEndian, uint16(len(payload)))
	dst.Write(payload)
}

func TestGridParityBatch_H3H4bM1bM2bM3M4(t *testing.T) {
	// ---- 1. GRID-H3: XLSB shared formulas, links, styles AC 2007, comments, WsFmtInfo, evaluateUncachedFormulas, BIFF12 PtgArray ----
	b12ArrRgce := make([]byte, 15)
	b12ArrRgce[0] = 0x20 // PtgArray
	var b12ArrRgcb bytes.Buffer
	_ = binary.Write(&b12ArrRgcb, binary.LittleEndian, uint32(2)) // rows=2
	_ = binary.Write(&b12ArrRgcb, binary.LittleEndian, uint32(2)) // cols=2
	b12ArrRgcb.WriteByte(0x00)
	_ = binary.Write(&b12ArrRgcb, binary.LittleEndian, float64(10))
	b12ArrRgcb.WriteByte(0x01)
	_ = binary.Write(&b12ArrRgcb, binary.LittleEndian, uint16(2))
	b12ArrRgcb.Write([]byte{'h', 0, 'i', 0})
	b12ArrRgcb.WriteByte(0x02)
	b12ArrRgcb.WriteByte(1)
	b12ArrRgcb.WriteByte(0x04)
	b12ArrRgcb.Write([]byte{0x07, 0, 0, 0})
	if got := decompileBIFFFormula(b12ArrRgce, b12ArrRgcb.Bytes(), 0, 0, false, nil, true); got != `{10,"hi";TRUE,#DIV/0!}` {
		t.Fatalf("BIFF12 PtgArray got %q", got)
	}

	var wbBin bytes.Buffer
	var supSelf []byte
	appendBiff12Rec(&wbBin, brtSupSelf, supSelf)
	var extSh bytes.Buffer
	_ = binary.Write(&extSh, binary.LittleEndian, uint32(1))
	_ = binary.Write(&extSh, binary.LittleEndian, uint32(0))
	_ = binary.Write(&extSh, binary.LittleEndian, int32(0))
	_ = binary.Write(&extSh, binary.LittleEndian, int32(0))
	appendBiff12Rec(&wbBin, brtExternSheet, extSh.Bytes())
	var brtNm bytes.Buffer
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(0))
	brtNm.WriteByte(0)
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(0xFFFFFFFF))
	brtNm.Write(encodeBiff12Str("TaxRate"))
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(7))
	// PtgRef3d ixti=0, row=0, col=0 (Sheet1!A1 -> 0x3A + ixti(2)+r(4)+c(2)=9B? Wait PtgRef3d=9B in BIFF12 -> use PtgNum 16: 0x1F + 8B float64 = 9B, or PtgInt 0x1E + u16 = 3B)
	brtNm.Reset()
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(0))
	brtNm.WriteByte(0)
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(0xFFFFFFFF))
	brtNm.Write(encodeBiff12Str("Bonus"))
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(3))
	brtNm.Write([]byte{0x1E, 42, 0}) // PtgInt(42)
	_ = binary.Write(&brtNm, binary.LittleEndian, uint32(0))
	appendBiff12Rec(&wbBin, brtName, brtNm.Bytes())
	var bSh bytes.Buffer
	_ = binary.Write(&bSh, binary.LittleEndian, uint32(0))
	_ = binary.Write(&bSh, binary.LittleEndian, uint32(1))
	bSh.Write(encodeBiff12Str("rId1"))
	bSh.Write(encodeBiff12Str("Data"))
	appendBiff12Rec(&wbBin, brtBundleSh, bSh.Bytes())

	var stBin bytes.Buffer
	var acHdr [2]byte
	binary.LittleEndian.PutUint16(acHdr[:], 12)
	appendBiff12Rec(&stBin, brtACBegin, acHdr[:])
	var fmtRec bytes.Buffer
	_ = binary.Write(&fmtRec, binary.LittleEndian, uint16(164))
	fmtRec.Write(encodeBiff12Str("0.0"))
	appendBiff12Rec(&stBin, brtFmt, fmtRec.Bytes())
	appendBiff12Rec(&stBin, brtACEnd, nil)
	appendBiff12Rec(&stBin, brtBeginCellXFs, nil)
	var xfRec [16]byte
	binary.LittleEndian.PutUint16(xfRec[2:4], 164)
	appendBiff12Rec(&stBin, brtXF, xfRec[:])
	appendBiff12Rec(&stBin, brtEndCellXFs, nil)

	var cmtBin bytes.Buffer
	appendBiff12Rec(&cmtBin, brtBeginCommentAuthor, encodeBiff12Str("Alice"))
	var bCmt [20]byte
	binary.LittleEndian.PutUint32(bCmt[0:4], 0)
	binary.LittleEndian.PutUint32(bCmt[4:8], 0)
	binary.LittleEndian.PutUint32(bCmt[12:16], 0)
	appendBiff12Rec(&cmtBin, brtBeginComment, bCmt[:])
	var cTxt bytes.Buffer
	cTxt.WriteByte(0)
	cTxt.Write(encodeBiff12Str("CellNote"))
	appendBiff12Rec(&cmtBin, brtCommentText, cTxt.Bytes())

	var shBin bytes.Buffer
	var wsFmt [12]byte
	binary.LittleEndian.PutUint32(wsFmt[0:4], 12*256)
	binary.LittleEndian.PutUint16(wsFmt[6:8], 300) // 15pt
	wsFmt[10] = 2
	appendBiff12Rec(&shBin, brtWsFmtInfo, wsFmt[:])
	var colInf [18]byte
	binary.LittleEndian.PutUint32(colInf[0:4], 0)
	binary.LittleEndian.PutUint32(colInf[4:8], 1)
	binary.LittleEndian.PutUint32(colInf[8:12], 14*256)
	binary.LittleEndian.PutUint16(colInf[16:18], (1<<8)|0x1000)
	appendBiff12Rec(&shBin, brtColInfo, colInf[:])

	// Row 0: A1 = 5 (number), B1 = =A1*2 via FmlaNum (stale 0 -> evaluated to 10!), C1 = RString "RichOK"
	var rowHdr [12]byte
	binary.LittleEndian.PutUint32(rowHdr[0:4], 0)
	rowHdr[11] = 0x0A // outline=2, collapsed=true
	appendBiff12Rec(&shBin, brtRowHdr, rowHdr[:])
	var cA1 [16]byte
	binary.LittleEndian.PutUint32(cA1[0:4], 0)
	binary.LittleEndian.PutUint64(cA1[8:16], math.Float64bits(5))
	appendBiff12Rec(&shBin, brtCellReal, cA1[:])

	var fB1 bytes.Buffer
	_ = binary.Write(&fB1, binary.LittleEndian, uint32(1)) // col 1
	_ = binary.Write(&fB1, binary.LittleEndian, uint32(0)) // style 0
	fB1.Write(encodeBiff12Str(""))                        // empty string -> CellEmpty -> evaluated by evaluateUncachedFormulas
	_ = binary.Write(&fB1, binary.LittleEndian, uint16(0)) // flags
	rgceB1 := []byte{0x24, 0, 0, 0, 0, 0x00, 0xC0, 0x1E, 2, 0, 0x05}
	_ = binary.Write(&fB1, binary.LittleEndian, uint32(len(rgceB1)))
	fB1.Write(rgceB1)
	appendBiff12Rec(&shBin, brtFmlaString, fB1.Bytes())

	// ShrFmla anchor at (0,1) copied via PtgExp in row 1 col 1 -> =A2*2
	var shr bytes.Buffer
	_ = binary.Write(&shr, binary.LittleEndian, uint32(0))
	_ = binary.Write(&shr, binary.LittleEndian, uint32(1))
	_ = binary.Write(&shr, binary.LittleEndian, uint32(1))
	_ = binary.Write(&shr, binary.LittleEndian, uint32(1))
	shrRgce := []byte{0x2C, 0, 0, 0, 0, 0x00, 0xC0, 0x1E, 2, 0, 0x05} // PtgRefN(dRow=0, dCol=-1? wait relative PtgRefN encodes unsigned offset 0xFFFF col) -> use absolute PtgRef +3? Wait PtgRef(A1) in shared
	shrRgce = []byte{0x24, 0, 0, 0, 0, 0x00, 0xC0, 0x1E, 2, 0, 0x05}
	_ = binary.Write(&shr, binary.LittleEndian, uint32(len(shrRgce)))
	shr.Write(shrRgce)
	_ = binary.Write(&shr, binary.LittleEndian, uint32(0))
	appendBiff12Rec(&shBin, brtShrFmla, shr.Bytes())

	var rStr bytes.Buffer
	_ = binary.Write(&rStr, binary.LittleEndian, uint32(2))
	_ = binary.Write(&rStr, binary.LittleEndian, uint32(0))
	rStr.WriteByte(0)
	rStr.Write(encodeBiff12Str("RichOK"))
	appendBiff12Rec(&shBin, brtCellRString, rStr.Bytes())

	// Row 1: A2 = 7, B2 = PtgExp -> (0,1)
	binary.LittleEndian.PutUint32(rowHdr[0:4], 1)
	rowHdr[11] = 0
	appendBiff12Rec(&shBin, brtRowHdr, rowHdr[:])
	var cA2 [16]byte
	binary.LittleEndian.PutUint32(cA2[0:4], 0)
	binary.LittleEndian.PutUint64(cA2[8:16], math.Float64bits(7))
	appendBiff12Rec(&shBin, brtCellReal, cA2[:])
	var fB2 bytes.Buffer
	_ = binary.Write(&fB2, binary.LittleEndian, uint32(1))
	_ = binary.Write(&fB2, binary.LittleEndian, uint32(0))
	_ = binary.Write(&fB2, binary.LittleEndian, math.NaN())
	_ = binary.Write(&fB2, binary.LittleEndian, uint16(0))
	rgceExp := []byte{0x01, 0, 0, 0, 0, 1, 0, 0, 0}
	_ = binary.Write(&fB2, binary.LittleEndian, uint32(len(rgceExp)))
	fB2.Write(rgceExp)
	appendBiff12Rec(&shBin, brtFmlaNum, fB2.Bytes())

	var xlsbZip bytes.Buffer
	zw := zip.NewWriter(&xlsbZip)
	writeZ := func(name string, data []byte) {
		f, _ := zw.Create(name)
		_, _ = f.Write(data)
	}
	writeZ("xl/_rels/workbook.bin.rels", []byte(`<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.bin"/></Relationships>`))
	writeZ("xl/worksheets/_rels/sheet1.bin.rels", []byte(`<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rC1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.bin"/></Relationships>`))
	writeZ("xl/workbook.bin", wbBin.Bytes())
	writeZ("xl/styles.bin", stBin.Bytes())
	writeZ("xl/comments1.bin", cmtBin.Bytes())
	writeZ("xl/worksheets/sheet1.bin", shBin.Bytes())
	_ = zw.Close()

	wbXLSB, err := parseXLSBBytes(xlsbZip.Bytes())
	if err != nil {
		t.Fatalf("parseXLSBBytes failed: %v", err)
	}
	if len(wbXLSB.DefinedNames) != 1 || wbXLSB.DefinedNames[0].Name != "Bonus" || wbXLSB.DefinedNames[0].Formula != "42" {
		t.Fatalf("XLSB DefinedNames failed: %+v", wbXLSB.DefinedNames)
	}
	if wbXLSB.Styles[0].NumFmt != "0.0" || wbXLSB.Sheets[0].OutlineLevelRow != 2 {
		t.Fatalf("XLSB styles/WsFmtInfo failed: style0=%+v sh=%+v", wbXLSB.Styles[0], wbXLSB.Sheets[0])
	}
	if wbXLSB.Sheets[0].Rows[0].Cells[0].Comment == nil || wbXLSB.Sheets[0].Rows[0].Cells[0].Comment.Text != "CellNote" {
		t.Fatalf("XLSB comment missing: %+v", wbXLSB.Sheets[0].Rows[0].Cells[0])
	}
	if wbXLSB.Sheets[0].Rows[0].Cells[1].Display != "10.0" || wbXLSB.Sheets[0].Rows[1].Cells[1].Formula != "A1*2" || wbXLSB.Sheets[0].Rows[0].Cells[2].Raw != "RichOK" {
		t.Fatalf("XLSB formula/shared/RString failed: r0=%+v r1=%+v", wbXLSB.Sheets[0].Rows[0].Cells, wbXLSB.Sheets[0].Rows[1].Cells)
	}

	// ---- 2. GRID-H4b: BIFF8 VelvetSweatshop RC4 1.1 decrypt + array constant + TxO/Note + CF ----
	// Build a minimal BIFF8 Workbook stream with FilePass (RC4 1.1), BoundSheet, CONTINUE merge, and Sheet stream
	var xlsStream bytes.Buffer
	salt := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	pw := []byte{'V', 0, 'e', 0, 'l', 0, 'v', 0, 'e', 0, 't', 0, 'S', 0, 'w', 0, 'e', 0, 'a', 0, 't', 0, 's', 0, 'h', 0, 'o', 0, 'p', 0}
	h0m := md5.Sum(pw)
	hm := md5.New()
	for i := 0; i < 16; i++ {
		hm.Write(h0m[:5])
		hm.Write(salt)
	}
	var rc4k [5]byte
	copy(rc4k[:], hm.Sum(nil)[:5])
	verPlain := []byte("0123456789ABCDEF")
	verHash := md5.Sum(verPlain)
	blk0k := md5.Sum(append(append([]byte(nil), rc4k[:]...), 0, 0, 0, 0))
	c0, _ := rc4.NewCipher(blk0k[:])
	verEnc := append([]byte(nil), verPlain...)
	hashEnc := append([]byte(nil), verHash[:]...)
	c0.XORKeyStream(verEnc, verEnc)
	c0.XORKeyStream(hashEnc, hashEnc)

	var fp bytes.Buffer
	_ = binary.Write(&fp, binary.LittleEndian, uint16(1))
	_ = binary.Write(&fp, binary.LittleEndian, uint16(1))
	_ = binary.Write(&fp, binary.LittleEndian, uint16(1))
	fp.Write(salt)
	fp.Write(verEnc)
	fp.Write(hashEnc)
	appendBiff8Rec(&xlsStream, biffBOF, []byte{0, 6, 5, 0})
	appendBiff8Rec(&xlsStream, biffFilePass, fp.Bytes())
	// DateMode encrypted payload at offset known
	dmPlain := []byte{1, 0}
	appendBiff8Rec(&xlsStream, biffDateMode, dmPlain)
	appendBiff8Rec(&xlsStream, biffEOF, nil)
	rawXls := xlsStream.Bytes()
	// Encrypt bytes of biffDateMode payload at stream offset `len(rawXls) - 6`..`len(rawXls) - 4`
	dmOff := len(rawXls) - 6
	encC, _ := rc4.NewCipher(blk0k[:])
	skipBuf := make([]byte, dmOff)
	encC.XORKeyStream(skipBuf, skipBuf)
	encC.XORKeyStream(rawXls[dmOff:dmOff+2], rawXls[dmOff:dmOff+2])
	decXls, err := decryptBIFF8Stream(rawXls, "VelvetSweatshop")
	if err != nil {
		t.Fatalf("decryptBIFF8Stream VelvetSweatshop failed: %v", err)
	}
	if decXls[dmOff] != 1 || decXls[dmOff+1] != 0 {
		t.Fatalf("decryptBIFF8Stream DateMode mismatch: %x", decXls[dmOff:dmOff+2])
	}
	if _, errWrong := decryptBIFF8Stream(rawXls, "WrongPass"); errWrong == nil {
		t.Fatalf("expected WrongPass error from decryptBIFF8Stream")
	}

	// BIFF8 PtgArray test
	b8ArrRgce := make([]byte, 8)
	b8ArrRgce[0] = 0x20
	var b8ArrRgcb bytes.Buffer
	b8ArrRgcb.WriteByte(1) // cols=2
	_ = binary.Write(&b8ArrRgcb, binary.LittleEndian, uint16(0)) // rows=1
	b8ArrRgcb.WriteByte(0x01)
	_ = binary.Write(&b8ArrRgcb, binary.LittleEndian, float64(3))
	b8ArrRgcb.WriteByte(0x01)
	_ = binary.Write(&b8ArrRgcb, binary.LittleEndian, float64(4))
	if got := decompileBIFFFormula(b8ArrRgce, b8ArrRgcb.Bytes(), 0, 0, false, nil, false); got != "{3,4}" {
		t.Fatalf("BIFF8 PtgArray got %q", got)
	}

	// ---- 3. GRID-M1b: numfmt rounding, multi-section date, ?/padding, *x, mmmmm, e, B1/B2, eng, fraction ----
	if g, _ := FormatNumber(1.005, "0.00", false); g != "1.01" {
		t.Fatalf("15-sig half-up 1.005 got %q, want 1.01", g)
	}
	if !IsDateFormat("0.00;yyyy-mm-dd") {
		t.Fatalf("multi-section date check should be true")
	}
	if g, _ := FormatNumber(46096, "mmmmm e", false); g != "M 2026" { // 2026-03-15
		t.Fatalf("mmmmm e format got %q, want %q", g, "M 2026")
	}
	if g, _ := FormatNumber(46096, "B1yyyy-mm-dd", false); g != "2026-03-15" {
		t.Fatalf("B1 calendar leaked prefix: %q", g)
	}
	if g, _ := FormatNumber(1234, "##.0E+0", false); g != "1.2E+3" {
		t.Fatalf("engineering ##.0E+0 got %q, want 1.2E+3", g)
	}
	if g, _ := FormatNumber(0.25, "0/00", false); g != "1/04" {
		t.Fatalf("zero-padded fraction 0/00 got %q, want 1/04", g)
	}
	if g, _ := FormatNumber(12, "*-0", false); g != "-12" {
		t.Fatalf("* repeat char *-0 got %q, want -12", g)
	}

	// ---- 4. GRID-M2b: ODS number-style + col default style + formula evaluation ----
	var odsBuf bytes.Buffer
	oz := zip.NewWriter(&odsBuf)
	fM, _ := oz.Create("content.xml")
	_, _ = fM.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:automatic-styles>
    <number:number-style style:name="N2"><number:number number:decimal-places="2" number:min-integer-digits="1"/></number:number-style>
    <style:style style:name="ColS" style:family="table-cell" style:data-style-name="N2"/>
  </office:automatic-styles>
  <office:body><office:spreadsheet><table:table table:name="S1">
    <table:table-column table:default-cell-style-name="ColS" table:number-columns-repeated="2"/>
    <table:table-row>
      <table:table-cell office:value-type="float" office:value="5"><text:p>5.00</text:p></table:table-cell>
      <table:table-cell table:formula="of:=A1*3"/>
    </table:table-row>
  </table:table></office:spreadsheet></office:body>
</office:document-content>`))
	_ = oz.Close()
	wbODS, err := parseODSBytes(odsBuf.Bytes(), "ods")
	if err != nil {
		t.Fatalf("parseODSBytes M2b failed: %v", err)
	}
	if wbODS.Sheets[0].Rows[0].Cells[1].Display != "15.00" {
		t.Fatalf("ODS M2b col default style + formula eval got %+v", wbODS.Sheets[0].Rows[0].Cells[1])
	}

	// ---- 5. GRID-M3: Delimited Win-1256, quote coherence, time/currency/fraction, SYLK ESC N / lowercase / bare R/C ----
	win1256 := decodeTextBytes([]byte{0xD3, 0xE1, 0xC7, 0xE3}) // س ل ا م
	if win1256 != "سلام" {
		t.Fatalf("Win-1256 Arabic decode got %q", win1256)
	}
	if d := sniffDelimiter("\"a,b\";10\n\"c,d\";20\n"); d != ';' {
		t.Fatalf("quote-coherence sniffDelimiter got %q, want ';'", d)
	}
	wbCSV, err := parseDelimitedBytes([]byte("Val\n\"($1,234.50)\"\n3 1/4\n14:30\n"), "test.csv", ',')
	if err != nil {
		t.Fatalf("parseDelimitedBytes M3 failed: %v", err)
	}
	if wbCSV.Sheets[0].Rows[1].Cells[0].Num != -1234.5 || wbCSV.Sheets[0].Rows[2].Cells[0].Num != 3.25 || wbCSV.Sheets[0].Rows[3].Cells[0].Type != CellDate {
		t.Fatalf("CSV currency/fraction/time failed: %+v", wbCSV.Sheets[0].Rows)
	}
	sylkSrc := "ID;P\nC;Y1;X1;K\"Caf\x1bNBe\"\nc;y2;x1;K10\nc;y2;x2;eR2C[-1]*2\nc;y3;x2;s;R;C\nE\n"
	wbSLK, err := parseSYLKBytes([]byte(sylkSrc), "m3.slk")
	if err != nil {
		t.Fatalf("parseSYLKBytes M3 failed: %v", err)
	}
	if wbSLK.Sheets[0].Rows[0].Cells[0].Display != "Café" || wbSLK.Sheets[0].Rows[1].Cells[1].Formula == "" {
		t.Fatalf("SYLK M3 ESC N / lowercase failed: %+v", wbSLK.Sheets[0].Rows)
	}

	// ---- 6. GRID-M4: indexedColors < 64 truncation & hAlign fill/distributed ----
	stXML := `<?xml version="1.0"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <colors><indexedColors><rgbColor rgb="FF112233"/><rgbColor rgb="FF445566"/></indexedColors></colors>
  <fills><fill><patternFill patternType="solid"><fgColor indexed="2"/></patternFill></fill></fills>
  <cellXfs><xf fillId="0" applyAlignment="1"><alignment horizontal="distributed"/></xf></cellXfs>
</styleSheet>`
	sts, _ := parseXLSXStyles([]byte(stXML), DefaultOfficeTheme)
	if len(sts) != 1 || sts[0].HAlign != "distributed" || sts[0].FillColor != "" {
		t.Fatalf("XLSX M4 indexedColors<64 or align=distributed failed: %+v", sts)
	}
}

func TestGridParityLow_L1b(t *testing.T) {
	// 1. XLSX SheetView (topLeftCell, activeCell, zoomScale, showFormulas, showZeros, rightToLeft, tabColor) + calcPr refMode="R1C1"
	var zBuf bytes.Buffer
	zw := zip.NewWriter(&zBuf)
	addZ := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	addZ("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`)
	addZ("_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	addZ("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="RTLView" sheetId="1" r:id="rId1"/></sheets><calcPr calcId="191029" refMode="R1C1"/></workbook>`)
	addZ("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	addZ("xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetPr><tabColor rgb="FFFF6600"/></sheetPr><sheetViews><sheetView workbookViewId="0" topLeftCell="B2" zoomScale="125" showFormulas="1" showZeros="0" rightToLeft="1"><selection activeCell="D5" sqref="D5"/></sheetView></sheetViews><sheetData><row r="1"><c r="A1"><v>42</v></c></row></sheetData></worksheet>`)
	_ = zw.Close()

	wb, err := ParseBytes(zBuf.Bytes(), "l1b.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes l1b.xlsx failed: %v", err)
	}
	if wb.RefMode != "R1C1" {
		t.Fatalf("expected RefMode=R1C1, got %q", wb.RefMode)
	}
	sh := wb.Sheets[0]
	if sh.TopLeftCell != "B2" || sh.ActiveCell != "D5" || sh.ZoomScale != 125 || !sh.ShowFormulas || sh.ShowZeros == nil || *sh.ShowZeros || !sh.RightToLeft || sh.TabColor != "#FF6600" {
		t.Fatalf("SheetView metadata mismatch: %+v", sh)
	}

	// 2. XLS BIFF8 bold >= 600 & empty styled/custom-height row preserved in Rows
	var globalsBuf bytes.Buffer
	bof := make([]byte, 16)
	binary.LittleEndian.PutUint16(bof[0:2], 0x0600)
	binary.LittleEndian.PutUint16(bof[2:4], 0x0005)
	appendBiff8Rec(&globalsBuf, biffBOF, bof)
	// FONT with weight=600 (SemiBold -> bold=true)
	fontPayload := make([]byte, 16)
	binary.LittleEndian.PutUint16(fontPayload[0:2], 220)
	binary.LittleEndian.PutUint16(fontPayload[6:8], 600)
	appendBiff8Rec(&globalsBuf, biffFont, fontPayload)
	// XF 0 referencing font 0
	appendBiff8Rec(&globalsBuf, biffXF, make([]byte, 20))
	// BoundSheet pointing to offset appended below
	bsOff := globalsBuf.Len()
	bsPayload := make([]byte, 12)
	bsPayload[6] = 4 // len("Test")
	copy(bsPayload[8:], "Test")
	appendBiff8Rec(&globalsBuf, biffBoundSheet, bsPayload)
	appendBiff8Rec(&globalsBuf, biffEOF, nil)

	var sheetBuf bytes.Buffer
	shBof := make([]byte, 16)
	binary.LittleEndian.PutUint16(shBof[0:2], 0x0600)
	binary.LittleEndian.PutUint16(shBof[2:4], 0x0010)
	appendBiff8Rec(&sheetBuf, biffBOF, shBof)
	// Empty row rIdx=2 with custom height=30pt (600 twips) & fGhostDirty (0x80)
	rowPayload := make([]byte, 16)
	binary.LittleEndian.PutUint16(rowPayload[0:2], 2)
	binary.LittleEndian.PutUint16(rowPayload[6:8], 600)
	binary.LittleEndian.PutUint16(rowPayload[12:14], 0x0080)
	binary.LittleEndian.PutUint16(rowPayload[14:16], 1)
	appendBiff8Rec(&sheetBuf, biffRow, rowPayload)
	appendBiff8Rec(&sheetBuf, biffEOF, nil)

	wbStream := append(globalsBuf.Bytes(), sheetBuf.Bytes()...)
	binary.LittleEndian.PutUint32(wbStream[bsOff+4:bsOff+8], uint32(globalsBuf.Len()))
	for len(wbStream) < 4096 {
		wbStream = append(wbStream, 0)
	}
	oleData := buildMinimalOLE2SingleStream("Workbook", wbStream)
	wbXLS, err := ParseBytes(oleData, "l1b.xls")
	if err != nil {
		t.Fatalf("ParseBytes l1b.xls failed: %v", err)
	}
	if len(wbXLS.Styles) == 0 || !wbXLS.Styles[0].Bold {
		t.Fatalf("expected XLS weight 600 to mark Bold=true: %+v", wbXLS.Styles)
	}
	if len(wbXLS.Sheets) != 1 || len(wbXLS.Sheets[0].Rows) != 1 || wbXLS.Sheets[0].Rows[0].Index != 2 || wbXLS.Sheets[0].Rows[0].HeightPx < 39 {
		t.Fatalf("expected XLS empty custom-height row r=2 preserved, got %+v", wbXLS.Sheets[0].Rows)
	}
}
