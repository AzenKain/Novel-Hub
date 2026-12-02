package griddoc

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"novelhub/pkg/jsonx"
)

func TestCellRefAndColConversion(t *testing.T) {
	cases := []struct {
		col     int
		letters string
	}{
		{0, "A"},
		{25, "Z"},
		{26, "AA"},
		{27, "AB"},
		{701, "ZZ"},
		{702, "AAA"},
	}
	for _, tc := range cases {
		if got := ColToLetters(tc.col); got != tc.letters {
			t.Errorf("ColToLetters(%d) = %q, want %q", tc.col, got, tc.letters)
		}
		if c, ok := LettersToCol(tc.letters); !ok || c != tc.col {
			t.Errorf("LettersToCol(%q) = (%d, %v), want (%d, true)", tc.letters, c, ok, tc.col)
		}
	}

	r, c, ok := ParseCellRef("$AB$125")
	if !ok || r != 124 || c != 27 {
		t.Fatalf("ParseCellRef($AB$125) = (%d,%d,%v), want (124,27,true)", r, c, ok)
	}
	r1, c1, r2, c2, ok := ParseRangeRef("Sheet1!C5:A2")
	if !ok || r1 != 1 || c1 != 0 || r2 != 4 || c2 != 2 {
		t.Fatalf("ParseRangeRef normalized = (%d,%d,%d,%d,%v)", r1, c1, r2, c2, ok)
	}
}

func TestNumFmtEngine(t *testing.T) {
	// Built-in comma + negative red
	txt, col := FormatNumber(-1234.5, BuiltinNumFmt(40), false)
	if txt != "(1,234.50)" || col != "#FF0000" {
		t.Errorf("numfmt 40(-1234.5) = (%q, %q), want ((1,234.50), #FF0000)", txt, col)
	}

	// Percentage
	txt, _ = FormatNumber(0.256, "0.0%", false)
	if txt != "25.6%" {
		t.Errorf("percentage = %q, want 25.6%%", txt)
	}

	// Fraction
	txt, _ = FormatNumber(2.5, "# ?/?", false)
	if txt != "2 1/2" {
		t.Errorf("fraction = %q, want 2 1/2", txt)
	}

	// 1900 epoch dates + month/minute context-sensitivity
	// Serial 45323 = 2024-02-01
	txt, _ = FormatNumber(45323.5625, "yyyy-mm-dd hh:mm", false)
	if txt != "2024-02-01 13:30" {
		t.Errorf("datetime = %q, want 2024-02-01 13:30", txt)
	}

	// Excel 1900 leap year bug: serial 59 -> Feb 28 1900, serial 61 -> Mar 1 1900
	t59, ok59 := SerialToTime(59, false)
	t61, ok61 := SerialToTime(61, false)
	if !ok59 || !ok61 || t59.Format("2006-01-02") != "1900-02-28" || t61.Format("2006-01-02") != "1900-03-01" {
		t.Errorf("1900 leap bug = %s / %s", t59.Format("2006-01-02"), t61.Format("2006-01-02"))
	}

	// 1904 epoch
	t04, ok04 := SerialToTime(1, true)
	if !ok04 || t04.Format("2006-01-02") != "1904-01-02" {
		t.Errorf("1904 epoch = %s, want 1904-01-02", t04.Format("2006-01-02"))
	}
}

func TestSyntheticXLSXFullFeatures(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZipFile(t, zw, "[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/></Types>`)
	addZipFile(t, zw, "_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	addZipFile(t, zw, "docProps/core.xml", `<?xml version="1.0" encoding="UTF-8"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Q4 Financials</dc:title><dc:creator>Finance Team</dc:creator></cp:coreProperties>`)
	addZipFile(t, zw, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><workbookPr date1904="0"/><bookViews><workbookView activeTab="0"/></bookViews><sheets><sheet name="Summary" sheetId="1" r:id="rId1"/><sheet name="Hidden" sheetId="2" state="hidden" r:id="rId2"/></sheets></workbook>`)
	addZipFile(t, zw, "xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
		<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
		<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>
		<Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
		<Relationship Id="rId5" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
	</Relationships>`)
	addZipFile(t, zw, "xl/theme/theme1.xml", `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="Custom"><a:dk1><a:srgbClr val="112233"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:accent1><a:srgbClr val="147A40"/></a:accent1></a:clrScheme></a:themeElements></a:theme>`)
	addZipFile(t, zw, "xl/styles.xml", `<?xml version="1.0" encoding="UTF-8"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
		<numFmts count="1"><numFmt numFmtId="164" formatCode="$#,##0.00"/></numFmts>
		<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="12"/><color theme="4"/><name val="Calibri"/></font></fonts>
		<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFE6F4EA"/></patternFill></fill></fills>
		<borders count="1"><border><left/><right/><top/><bottom/></border></borders>
		<cellXfs count="2">
			<xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>
			<xf numFmtId="164" fontId="1" fillId="2" borderId="0" applyNumberFormat="1" applyFont="1" applyFill="1"/>
		</cellXfs>
	</styleSheet>`)
	addZipFile(t, zw, "xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>Quarter</t></si><si><r><t>Total </t></r><r><t xml:space="preserve">Revenue</t></r></si></sst>`)
	addZipFile(t, zw, "xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
		<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" state="frozen"/></sheetView></sheetViews>
		<cols><col min="1" max="2" width="18"/></cols>
		<sheetData>
			<row r="1" ht="24" customHeight="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="inlineStr"><is><t>Link</t></is></c></row>
			<row r="2"><c r="A2" t="n"><v>10</v></c><c r="B2" s="1"><f t="shared" ref="B2:B3" si="0">A2*2</f><v>1250.5</v></c><c r="C2" t="inlineStr"><is><t>Site</t></is></c></row>
			<row r="3"><c r="A3" t="n"><v>25</v></c><c r="B3" s="1"><f t="shared" si="0"/><v>50</v></c><c r="C3" t="b"><v>1</v></c></row>
		</sheetData>
		<mergeCells count="1"><mergeCell ref="A4:B4"/></mergeCells>
		<hyperlinks><hyperlink ref="C2" r:id="rLink1"/></hyperlinks>
	</worksheet>`)
	addZipFile(t, zw, "xl/worksheets/_rels/sheet1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rLink1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com" TargetMode="External"/>
		<Relationship Id="rCmt1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="../comments1.xml"/>
		<Relationship Id="rDrw1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>
	</Relationships>`)
	addZipFile(t, zw, "xl/comments1.xml", `<?xml version="1.0" encoding="UTF-8"?><comments xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><authors><author>Alice</author></authors><commentList><comment ref="B2" authorId="0"><text><t>Audited figure</t></text></comment></commentList></comments>`)
	addZipFile(t, zw, "xl/drawings/drawing1.xml", `<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><xdr:twoCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:row>5</xdr:row></xdr:from><xdr:pic><xdr:nvPicPr><xdr:cNvPr id="1" name="Logo" descr="Brand Logo"/></xdr:nvPicPr><xdr:blipFill><a:blip xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" r:embed="rImg1"/></xdr:blipFill></xdr:pic></xdr:twoCellAnchor><xdr:oneCellAnchor><xdr:from><xdr:col>3</xdr:col><xdr:row>0</xdr:row></xdr:from><xdr:graphicFrame><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rChart1"/></a:graphicData></a:graphic></xdr:graphicFrame></xdr:oneCellAnchor></xdr:wsDr>`)
	addZipFile(t, zw, "xl/drawings/_rels/drawing1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/logo.png"/>
		<Relationship Id="rChart1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/>
	</Relationships>`)
	addZipFile(t, zw, "xl/media/logo.png", string([]byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10}))
	addZipFile(t, zw, "xl/charts/chart1.xml", `<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><c:chart><c:title><c:tx><c:rich><a:p><a:r><a:t>Growth</a:t></a:r></a:p></c:rich></c:tx></c:title><c:plotArea><c:barChart><c:barDir val="col"/><c:ser><c:tx><c:v>Sales</c:v></c:tx><c:cat><c:strRef><c:strCache><c:pt idx="0"><c:v>Q1</c:v></c:pt><c:pt idx="1"><c:v>Q2</c:v></c:pt></c:strCache></c:strRef></c:cat><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>100</c:v></c:pt><c:pt idx="1"><c:v>250</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:barChart></c:plotArea></c:chart></c:chartSpace>`)
	addZipFile(t, zw, "xl/worksheets/sheet2.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Secret</t></is></c></row></sheetData></worksheet>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	wb, err := ParseBytes(buf.Bytes(), "report.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes xlsx failed: %v", err)
	}
	if wb.Title != "Q4 Financials" || wb.Author != "Finance Team" {
		t.Errorf("core props = (%q, %q)", wb.Title, wb.Author)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[1].Visibility != "hidden" {
		t.Fatalf("expected 2 sheets with hidden 2nd sheet, got %d", len(wb.Sheets))
	}
	sh := wb.Sheets[0]
	if sh.Freeze == nil || sh.Freeze.Rows != 1 {
		t.Errorf("expected frozen row 1, got %+v", sh.Freeze)
	}
	if sh.Rows[0].Cells[1].Display != "Total Revenue" {
		t.Errorf("rich shared string = %q, want Total Revenue", sh.Rows[0].Cells[1].Display)
	}
	b2 := sh.Rows[1].Cells[1]
	if b2.Display != "$1,250.50" || b2.Comment == nil || b2.Comment.Text != "Audited figure" {
		t.Errorf("B2 cell = %+v", b2)
	}
	if sh.Rows[1].Cells[2].Hyperlink != "https://example.com" {
		t.Errorf("hyperlink C2 = %q", sh.Rows[1].Cells[2].Hyperlink)
	}
	b3 := sh.Rows[2].Cells[1]
	if b3.Formula != "A3*2" {
		t.Errorf("shared formula shift B3 = %q, want A3*2", b3.Formula)
	}
	if len(sh.Charts) != 1 || sh.Charts[0].Title != "Growth" || len(sh.Charts[0].Series) != 1 || sh.Charts[0].Series[0].Name != "Sales" {
		t.Errorf("charts = %+v", sh.Charts)
	}
	if len(sh.Images) != 1 || len(wb.Assets) != 1 {
		t.Errorf("images/assets = %d / %d", len(sh.Images), len(wb.Assets))
	}

	// Render DTO URL rewrite + SVG cover + HTML fallback
	dto := wb.ToRenderDTO("/api/v1/reader/book-1/asset", "file-1", 0, 0, 2)
	if dto.Sheet == nil || dto.Sheet.RowCount != 2 || dto.Sheet.TotalRows != 3 || !dto.Sheet.HasMore {
		t.Fatalf("unexpected windowing DTO: %+v", dto.Sheet)
	}
	if !strings.Contains(dto.Sheet.Images[0].AssetURL, "/api/v1/reader/book-1/asset/xl/media/logo.png?file_id=file-1") {
		t.Errorf("AssetURL = %q", dto.Sheet.Images[0].AssetURL)
	}
	if cov := string(wb.RenderCoverSVG()); !strings.Contains(cov, "<svg") || !strings.Contains(cov, "Q4 Financials") {
		t.Errorf("unexpected SVG cover")
	}
	if htmlOut := wb.RenderSheetHTML(0, 100); !strings.Contains(htmlOut, "$1,250.50") {
		t.Errorf("expected formatted cell in HTML output")
	}
}

func TestSyntheticXLSB(t *testing.T) {
	biffRec := func(id uint32, payload []byte) []byte {
		var out bytes.Buffer
		if id < 0x80 {
			out.WriteByte(byte(id))
		} else {
			out.WriteByte(byte((id & 0x7F) | 0x80))
			out.WriteByte(byte(id >> 7))
		}
		l := uint32(len(payload))
		for {
			b := byte(l & 0x7F)
			l >>= 7
			if l > 0 {
				out.WriteByte(b | 0x80)
			} else {
				out.WriteByte(b)
				break
			}
		}
		out.Write(payload)
		return out.Bytes()
	}
	xlStr := func(s string) []byte {
		u := utf16.Encode([]rune(s))
		b := make([]byte, 4+len(u)*2)
		binary.LittleEndian.PutUint32(b[0:4], uint32(len(u)))
		for i, v := range u {
			binary.LittleEndian.PutUint16(b[4+i*2:4+i*2+2], v)
		}
		return b
	}

	var wbBin bytes.Buffer
	var shPayload bytes.Buffer
	shPayload.Write([]byte{0, 0, 0, 0, 1, 0, 0, 0})
	shPayload.Write(xlStr("rId1"))
	shPayload.Write(xlStr("BinarySheet"))
	wbBin.Write(biffRec(brtBundleSh, shPayload.Bytes()))

	var sstBin bytes.Buffer
	var sstItem bytes.Buffer
	sstItem.WriteByte(0)
	sstItem.Write(xlStr("Amount"))
	sstBin.Write(biffRec(brtSSTItem, sstItem.Bytes()))

	var shBin bytes.Buffer
	var rowHdr [16]byte
	binary.LittleEndian.PutUint32(rowHdr[0:4], 0)
	shBin.Write(biffRec(brtRowHdr, rowHdr[:]))

	// Cell A1 = SST[0]
	var cIsst [12]byte
	binary.LittleEndian.PutUint32(cIsst[0:4], 0)
	binary.LittleEndian.PutUint32(cIsst[8:12], 0)
	shBin.Write(biffRec(brtCellIsst, cIsst[:]))

	// Cell B1 = Real 98.75
	var cReal [16]byte
	binary.LittleEndian.PutUint32(cReal[0:4], 1)
	binary.LittleEndian.PutUint64(cReal[8:16], math.Float64bits(98.75))
	shBin.Write(biffRec(brtCellReal, cReal[:]))

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZipFile(t, zw, "xl/workbook.bin", wbBin.String())
	addZipFile(t, zw, "xl/_rels/workbook.bin.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.bin"/></Relationships>`)
	addZipFile(t, zw, "xl/sharedStrings.bin", sstBin.String())
	addZipFile(t, zw, "xl/worksheets/sheet1.bin", shBin.String())
	_ = zw.Close()

	wb, err := ParseBytes(buf.Bytes(), "book.xlsb")
	if err != nil {
		t.Fatalf("ParseBytes xlsb: %v", err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].Name != "BinarySheet" {
		t.Fatalf("xlsb sheets = %+v", wb.Sheets)
	}
	row := wb.Sheets[0].Rows[0]
	if len(row.Cells) != 2 || row.Cells[0].Display != "Amount" || row.Cells[1].Display != "98.75" {
		t.Errorf("xlsb row cells = %+v", row.Cells)
	}
}

func TestSyntheticODSandTrailingRepeatedRowsSafety(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZipFile(t, zw, "mimetype", "application/vnd.oasis.opendocument.spreadsheet")
	addZipFile(t, zw, "content.xml", `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0">
  <office:automatic-styles>
    <style:style style:name="ce1" style:family="table-cell"><style:table-cell-properties fo:background-color="#E6F4EA"/><style:text-properties fo:font-weight="bold"/></style:style>
  </office:automatic-styles>
  <office:body><office:spreadsheet>
    <table:table table:name="Sales">
      <table:table-row>
        <table:table-cell table:style-name="ce1" office:value-type="string"><text:p>Item</text:p></table:table-cell>
        <table:table-cell office:value-type="percentage" office:value="0.15"><text:p>15.0%</text:p></table:table-cell>
        <table:table-cell office:value-type="date" office:date-value="2025-05-10"/>
      </table:table-row>
      <table:table-row table:number-rows-repeated="1048575">
        <table:table-cell table:number-columns-repeated="1024"/>
      </table:table-row>
    </table:table>
  </office:spreadsheet></office:body>
</office:document-content>`)
	_ = zw.Close()

	wb, err := ParseBytes(buf.Bytes(), "budget.ods")
	if err != nil {
		t.Fatalf("ParseBytes ods: %v", err)
	}
	if len(wb.Sheets) != 1 || len(wb.Sheets[0].Rows) != 1 {
		t.Fatalf("expected exactly 1 materialized row (trailing repeated empty ignored), got %d rows", len(wb.Sheets[0].Rows))
	}
	cells := wb.Sheets[0].Rows[0].Cells
	if cells[0].Display != "Item" || cells[1].Display != "15.0%" || cells[2].Display != "2025-05-10" {
		t.Errorf("ods cells = %+v", cells)
	}
	if !wb.Styles[cells[0].StyleIdx].Bold || wb.Styles[cells[0].StyleIdx].FillColor != "#E6F4EA" {
		t.Errorf("ods style = %+v", wb.Styles[cells[0].StyleIdx])
	}
}

func TestCSVDelimitedAndSYLK(t *testing.T) {
	// CSV with sep=; + BOM + leading zero ZIP code + European date column
	csvData := append([]byte{0xEF, 0xBB, 0xBF}, []byte("sep=;\nZip;Joined;Rate\n02138;25/12/2024;12.5%\n00701;01/03/2025;1,250.00\n")...)
	wb, err := ParseBytes(csvData, "customers.csv")
	if err != nil {
		t.Fatalf("ParseBytes csv: %v", err)
	}
	sh := wb.Sheets[0]
	if sh.Rows[1].Cells[0].Type != CellString || sh.Rows[1].Cells[0].Display != "02138" {
		t.Errorf("ZIP leading-zero coerced unexpectedly: %+v", sh.Rows[1].Cells[0])
	}
	if sh.Rows[1].Cells[1].Type != CellDate {
		t.Errorf("expected DMY date column inference, got %+v", sh.Rows[1].Cells[1])
	}
	if sh.Rows[1].Cells[2].Type != CellNumber || math.Abs(sh.Rows[1].Cells[2].Num-0.125) > 1e-9 {
		t.Errorf("expected 0.125 percent numeric, got %+v", sh.Rows[1].Cells[2])
	}
	if sh.Rows[2].Cells[2].Type != CellNumber || sh.Rows[2].Cells[2].Num != 1250 {
		t.Errorf("expected 1250 numeric, got %+v", sh.Rows[2].Cells[2])
	}

	// BIFF8 RK & SST CONTINUE boundary unit check
	if got := decodeRK((123 << 2) | 0x02 | 0x01); math.Abs(got-1.23) > 1e-9 {
		t.Errorf("decodeRK int/100 = %v, want 1.23", got)
	}
	// SST across CONTINUE changing compression from ASCII (0) to UTF-16LE (1) mid-string
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 1)
	binary.LittleEndian.PutUint32(hdr[4:8], 1)
	c0 := append(hdr[:], 4, 0, 0, 'A', 'B') // cch=4, ASCII flags=0, only "AB" here
	// CONTINUE starts with grbit=1 (UTF-16LE) + 'C' (0x43, 0x00) + 'D' (0x44, 0x00)
	c1 := []byte{1, 'C', 0, 'D', 0}
	sst := parseBIFF8SST([][]byte{c0, c1})
	if len(sst) != 1 || sst[0] != "ABCD" {
		t.Errorf("parseBIFF8SST CONTINUE = %v, want [ABCD]", sst)
	}

	// SYLK test
	sylk := "ID;PCAL\nP;P#,##0.00\nF;W1 2 18\nC;Y1;X1;K10\nC;Y2;X1;K20\nC;Y3;X1;K30;ER[-2]C+R[-1]C\nC;Y4;X1;K\"Hello;;World\"\nE\n"
	wbSlk, err := ParseBytes([]byte(sylk), "sheet.slk")
	if err != nil {
		t.Fatalf("ParseBytes sylk: %v", err)
	}
	slkSh := wbSlk.Sheets[0]
	if slkSh.Rows[2].Cells[0].Formula != "A1+A2" {
		t.Errorf("SYLK R1C1->A1 = %q, want A1+A2", slkSh.Rows[2].Cells[0].Formula)
	}
	if slkSh.Rows[3].Cells[0].Display != "Hello;World" {
		t.Errorf("SYLK escaped semicolon = %q, want Hello;World", slkSh.Rows[3].Cells[0].Display)
	}
}

func TestRealSampleWorkbooks(t *testing.T) {
	samples := []struct {
		file      string
		format    string
		minRows   int
	}{
		{"file_example_XLSX_5000.xlsx", "xlsx", 5000},
		{"file_example_XLS_5000.xls", "xls", 5000},
		{"file_example_ODS_5000.ods", "ods", 5000},
		{"sample-1.csv", "csv", 10},
	}

	for _, sc := range samples {
		p := filepath.Join("..", "..", "sample_file", sc.file)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		wb, err := Open(p)
		if err != nil {
			t.Fatalf("Open(%s): %v", sc.file, err)
		}
		if wb.Format != sc.format {
			t.Errorf("%s format = %q, want %q", sc.file, wb.Format, sc.format)
		}
		if len(wb.Sheets) == 0 {
			t.Fatalf("%s returned 0 sheets", sc.file)
		}
		sh := wb.Sheets[0]
		if len(sh.Rows) < sc.minRows {
			t.Errorf("%s rows = %d, want >= %d", sc.file, len(sh.Rows), sc.minRows)
		}
		if sh.MaxCol < 3 {
			t.Errorf("%s maxCols = %d, want >= 3", sc.file, sh.MaxCol)
		}
		if sc.file == "file_example_ODS_5000.ods" {
			if sh.MaxRow != 5001 || sh.MaxCol != 8 {
				t.Errorf("ODS exact bounds = %dx%d, want 5001x8", sh.MaxRow, sh.MaxCol)
			}
		}
		if sc.file == "file_example_XLSX_5000.xlsx" && len(wb.Styles) > 0 {
			if wb.Styles[0].FontName != "Arial" || wb.Styles[0].FontSize != 10 {
				t.Errorf("XLSX style[0] = (%q, %.1f), want (Arial, 10)", wb.Styles[0].FontName, wb.Styles[0].FontSize)
			}
		}
	}
}

func TestParityReviewRegressions(t *testing.T) {
	// C1 & H5: XLSB 29-byte BrtPane (no panic!) + BrtRowHdr hidden bit 0x10 vs outline bit 0x01
	biffRec := func(id uint32, payload []byte) []byte {
		var out bytes.Buffer
		if id < 0x80 {
			out.WriteByte(byte(id))
		} else {
			out.WriteByte(byte((id & 0x7F) | 0x80))
			out.WriteByte(byte(id >> 7))
		}
		l := uint32(len(payload))
		for {
			b := byte(l & 0x7F)
			l >>= 7
			if l > 0 {
				out.WriteByte(b | 0x80)
			} else {
				out.WriteByte(b)
				break
			}
		}
		out.Write(payload)
		return out.Bytes()
	}
	xlStr := func(s string) []byte {
		u := utf16.Encode([]rune(s))
		b := make([]byte, 4+len(u)*2)
		binary.LittleEndian.PutUint32(b[0:4], uint32(len(u)))
		for i, v := range u {
			binary.LittleEndian.PutUint16(b[4+i*2:4+i*2+2], v)
		}
		return b
	}
	var wbBin bytes.Buffer
	var shP bytes.Buffer
	shP.Write([]byte{0, 0, 0, 0, 1, 0, 0, 0})
	shP.Write(xlStr("rId1"))
	shP.Write(xlStr("PaneSheet"))
	wbBin.Write(biffRec(brtBundleSh, shP.Bytes()))
	var shBin bytes.Buffer
	var pane [29]byte
	binary.LittleEndian.PutUint64(pane[0:8], math.Float64bits(2))
	binary.LittleEndian.PutUint64(pane[8:16], math.Float64bits(1))
	pane[28] = 0x01 // fFrozen
	shBin.Write(biffRec(brtPane, pane[:]))
	var row0 [12]byte
	binary.LittleEndian.PutUint32(row0[0:4], 0)
	row0[11] = 0x01 // outline level 1, NOT hidden
	shBin.Write(biffRec(brtRowHdr, row0[:]))
	var cell0 [16]byte
	binary.LittleEndian.PutUint32(cell0[0:4], 0)
	binary.LittleEndian.PutUint64(cell0[8:16], math.Float64bits(10))
	shBin.Write(biffRec(brtCellReal, cell0[:]))
	var row1 [12]byte
	binary.LittleEndian.PutUint32(row1[0:4], 1)
	row1[11] = 0x10 // fDyZero hidden
	shBin.Write(biffRec(brtRowHdr, row1[:]))
	var xlsbBuf bytes.Buffer
	zw := zip.NewWriter(&xlsbBuf)
	addZipFile(t, zw, "xl/workbook.bin", wbBin.String())
	addZipFile(t, zw, "xl/_rels/workbook.bin.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.bin"/></Relationships>`)
	addZipFile(t, zw, "xl/worksheets/sheet1.bin", shBin.String())
	_ = zw.Close()
	wbXlsb, err := ParseBytes(xlsbBuf.Bytes(), "pane.xlsb")
	if err != nil {
		t.Fatalf("ParseBytes xlsb 29B BrtPane: %v", err)
	}
	if wbXlsb.Sheets[0].Freeze == nil || wbXlsb.Sheets[0].Freeze.Rows != 1 || wbXlsb.Sheets[0].Freeze.Cols != 2 {
		t.Errorf("XLSB freeze = %+v, want {Rows:1 Cols:2}", wbXlsb.Sheets[0].Freeze)
	}
	if wbXlsb.Sheets[0].HiddenRows[0] || !wbXlsb.Sheets[0].HiddenRows[1] {
		t.Errorf("XLSB hidden rows = %+v, want row0 visible & row1 hidden", wbXlsb.Sheets[0].HiddenRows)
	}

	// C2 & H8: NumFmt [$USD-409], [$JPY-411], conditionals, accounting zero #44, TimeToSerial Feb 28 1900, special mask, #.##, elapsed [h]
	if got, _ := FormatNumber(1234.56, "[$USD-409]#,##0.00", false); got != "USD1,234.56" {
		t.Errorf("[$USD-409] = %q, want USD1,234.56", got)
	}
	if got, _ := FormatNumber(1234, "[$JPY-411]#,##0", false); got != "JPY1,234" {
		t.Errorf("[$JPY-411] = %q, want JPY1,234", got)
	}
	if got, _ := FormatNumber(50, `[>100]"High";0`, false); got != "50" {
		t.Errorf("conditional fallback = %q, want 50", got)
	}
	if got, _ := FormatNumber(-5, `[<0](0);0`, false); got != "(5)" {
		t.Errorf("conditional negative = %q, want (5)", got)
	}
	if got, _ := FormatNumber(0, BuiltinNumFmt(44), false); got != "$ -" {
		t.Errorf("accounting zero #44 = %q, want '$ -'", got)
	}
	if got, _ := FormatNumber(123456789, "000-00-0000", false); got != "123-45-6789" {
		t.Errorf("SSN mask = %q, want 123-45-6789", got)
	}
	if got, _ := FormatNumber(1.5, "#.##", false); got != "1.5" {
		t.Errorf("optional # decimal = %q, want 1.5", got)
	}
	if got, _ := FormatNumber(-1234.56, `"$"#,##0.00`, false); got != "-$1,234.56" {
		t.Errorf("negative currency = %q, want -$1,234.56", got)
	}
	if got, _ := FormatNumber(1.999999999, "[h]:mm:ss", false); got != "48:00:00" {
		t.Errorf("elapsed [h]:mm:ss rounding = %q, want 48:00:00", got)
	}
	if s := TimeToSerial(time.Date(1900, 2, 28, 0, 0, 0, 0, time.UTC), false); s != 59 {
		t.Errorf("TimeToSerial(1900-02-28) = %v, want 59", s)
	}

	// C3 & H9: CSV starting with `ID;`, zero-padded CSV dates (`01/15/2026`), `sep="`
	csvID, err := ParseBytes([]byte("ID;Joined;Zip;Name\n1;01/15/2026;02138;Alice\n"), "users.csv")
	if err != nil || len(csvID.Sheets[0].Rows) != 2 {
		t.Fatalf("CSV starting with ID; = %+v, err=%v", csvID, err)
	}
	if csvID.Sheets[0].Rows[1].Cells[1].Type != CellDate {
		t.Errorf("01/15/2026 CSV cell type = %s, want date", csvID.Sheets[0].Rows[1].Cells[1].Type)
	}
	if csvID.Sheets[0].Rows[1].Cells[2].Type != CellString || csvID.Sheets[0].Rows[1].Cells[2].Display != "02138" {
		t.Errorf("02138 ZIP cell = %+v", csvID.Sheets[0].Rows[1].Cells[2])
	}

	// H6 & H10: shared formula shifting (`LOG10`, `'Q1'!A1`, `1E2`) and SYLK `SEARCH` + EOF `E`
	if got := shiftFormulaA1(`LOG10(A1)+'Q1'!A1+1E2+"A1"`, 1, 1); got != `LOG10(B2)+'Q1'!B2+1E2+"A1"` {
		t.Errorf("shiftFormulaA1 = %q, want LOG10(B2)+'Q1'!B2+1E2+\"A1\"", got)
	}
	if got := sylkR1C1ToA1(`SEARCH("RC",R1C2)+PERCENTILE(R[0]C[-1]:R[1]C[-1],0.5)`, 2, 3); got != `SEARCH("RC",$B$1)+PERCENTILE(C3:C4,0.5)` {
		t.Errorf("sylkR1C1ToA1 = %q", got)
	}
	wbSlkE, err := ParseBytes([]byte("ID;PCAL\nC;Y1;X1;K10\nE\nC;Y2;X1;K99\n"), "eof.slk")
	if err != nil || len(wbSlkE.Sheets[0].Rows) != 1 {
		t.Errorf("SYLK EOF E failed to stop loop: rows=%d, err=%v", len(wbSlkE.Sheets[0].Rows), err)
	}

	// H13: UTF-8 multi-byte cover SVG validity
	viWb := &Workbook{
		Title:  "Báo cáo tài chính tổng hợp năm 2026 — Phòng Kế toán",
		Format: "xlsx",
		Sheets: []Sheet{{
			Name:   "Tổng hợp",
			MaxRow: 1,
			MaxCol: 1,
			Rows:   []Row{{Index: 0, Cells: []Cell{{Col: 0, Display: "Nguyễn Văn Định"}}}},
		}},
	}
	svg := viWb.RenderCoverSVG()
	if !utf8.Valid(svg) {
		t.Fatal("RenderCoverSVG produced invalid UTF-8 bytes")
	}
	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		_, xerr := dec.Token()
		if xerr != nil {
			if xerr.Error() == "EOF" {
				break
			}
			t.Fatalf("RenderCoverSVG produced invalid XML: %v", xerr)
		}
	}
}

func addZipFile(t *testing.T, zw *zip.Writer, name, content string) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
}

func TestNonFiniteFloatsDoNotBreakJSONMarshal(t *testing.T) {
	mustMarshalDTO := func(name string, wb *Workbook) {
		t.Helper()
		dto := wb.ToRenderDTO("/api/v1/reader/b/asset", "", 0, 0, 100)
		if _, err := jsonx.Marshal(dto); err != nil {
			t.Fatalf("%s jsonx.Marshal(ToRenderDTO) failed: %v", name, err)
		}
	}

	// 1. CSV: "NaN", "Infinity", "-Inf", "1_000" remain strings; JSON marshal succeeds
	csvWB, err := ParseBytes([]byte("Name,A,B,C\nrow1,NaN,Infinity,1_000\nrow2,-Inf,42.5,0\n"), "floats.csv")
	if err != nil {
		t.Fatalf("ParseBytes csv: %v", err)
	}
	r1 := csvWB.Sheets[0].Rows[1].Cells
	if r1[1].Type != CellString || r1[2].Type != CellString || r1[3].Type != CellString {
		t.Fatalf("expected non-finite / underscore CSV values to remain CellString, got %+v", r1)
	}
	mustMarshalDTO("csv", csvWB)

	// 2. XLSX: <v>NaN</v>, <v>+Inf</v>, <sz val="+Inf"/>, <pane xSplit="NaN"/>, chart <c:v>NaN</c:v>
	var xlsxBuf bytes.Buffer
	zw := zip.NewWriter(&xlsxBuf)
	addZipFile(t, zw, "[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/></Types>`)
	addZipFile(t, zw, "_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	addZipFile(t, zw, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	addZipFile(t, zw, "xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rSt" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`)
	addZipFile(t, zw, "xl/styles.xml", `<?xml version="1.0" encoding="UTF-8"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="1"><font><sz val="+Inf"/><name val="Arial"/></font></fonts><fills count="1"><fill><patternFill patternType="none"/></fill></fills><borders count="1"><border/></borders><cellXfs count="1"><xf fontId="0" fillId="0" borderId="0"/></cellXfs></styleSheet>`)
	addZipFile(t, zw, "xl/worksheets/_rels/sheet1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rD1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`)
	addZipFile(t, zw, "xl/drawings/drawing1.xml", `<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><xdr:oneCellAnchor><xdr:ext cx="1905000" cy="952500"/><xdr:graphicFrame><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rC1"/></a:graphicData></a:graphic></xdr:graphicFrame></xdr:oneCellAnchor></xdr:wsDr>`)
	addZipFile(t, zw, "xl/drawings/_rels/drawing1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rC1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/></Relationships>`)
	addZipFile(t, zw, "xl/charts/chart1.xml", `<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart><c:plotArea><c:lineChart><c:ser><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>NaN</c:v></c:pt><c:pt idx="1"><c:v>5.5</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:lineChart></c:plotArea></c:chart></c:chartSpace>`)
	addZipFile(t, zw, "xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheetViews><sheetView workbookViewId="0"><pane xSplit="NaN" ySplit="1" state="frozen"/></sheetView></sheetViews><sheetData><row r="1"><c r="A1"><v>NaN</v></c><c r="B1"><v>+Inf</v></c></row></sheetData><drawing r:id="rD1"/></worksheet>`)
	_ = zw.Close()
	xlsxWB, err := ParseBytes(xlsxBuf.Bytes(), "nan.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes xlsx: %v", err)
	}
	if xlsxWB.Styles[0].FontSize != 11 {
		t.Fatalf("expected +Inf font size fallback to 11, got %v", xlsxWB.Styles[0].FontSize)
	}
	if xlsxWB.Sheets[0].Rows[0].Cells[0].Type != CellError || xlsxWB.Sheets[0].Rows[0].Cells[0].Display != "#NUM!" {
		t.Fatalf("expected XLSX NaN cell to become #NUM!, got %+v", xlsxWB.Sheets[0].Rows[0].Cells[0])
	}
	mustMarshalDTO("xlsx", xlsxWB)

	// 3. XLSB: IEEE NaN & +Inf in brtCellReal + BrtPane NaN
	biffRec := func(id uint32, payload []byte) []byte {
		var out bytes.Buffer
		if id < 0x80 {
			out.WriteByte(byte(id))
		} else {
			out.WriteByte(byte((id & 0x7F) | 0x80))
			out.WriteByte(byte(id >> 7))
		}
		l := uint32(len(payload))
		for {
			b := byte(l & 0x7F)
			l >>= 7
			if l > 0 {
				out.WriteByte(b | 0x80)
			} else {
				out.WriteByte(b)
				break
			}
		}
		out.Write(payload)
		return out.Bytes()
	}
	xlStr := func(s string) []byte {
		u := utf16.Encode([]rune(s))
		b := make([]byte, 4+len(u)*2)
		binary.LittleEndian.PutUint32(b[0:4], uint32(len(u)))
		for i, v := range u {
			binary.LittleEndian.PutUint16(b[4+i*2:4+i*2+2], v)
		}
		return b
	}
	var wbBin, shBin bytes.Buffer
	var shP bytes.Buffer
	shP.Write([]byte{0, 0, 0, 0, 1, 0, 0, 0})
	shP.Write(xlStr("rId1"))
	shP.Write(xlStr("NanSheet"))
	wbBin.Write(biffRec(brtBundleSh, shP.Bytes()))
	var pane [29]byte
	binary.LittleEndian.PutUint64(pane[0:8], math.Float64bits(math.NaN()))
	binary.LittleEndian.PutUint64(pane[8:16], math.Float64bits(1))
	pane[28] = 0x01
	shBin.Write(biffRec(brtPane, pane[:]))
	var row0 [12]byte
	shBin.Write(biffRec(brtRowHdr, row0[:]))
	var cellNaN [16]byte
	binary.LittleEndian.PutUint64(cellNaN[8:16], math.Float64bits(math.NaN()))
	shBin.Write(biffRec(brtCellReal, cellNaN[:]))
	var xlsbBuf bytes.Buffer
	zwB := zip.NewWriter(&xlsbBuf)
	addZipFile(t, zwB, "xl/workbook.bin", wbBin.String())
	addZipFile(t, zwB, "xl/_rels/workbook.bin.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.bin"/></Relationships>`)
	addZipFile(t, zwB, "xl/worksheets/sheet1.bin", shBin.String())
	_ = zwB.Close()
	xlsbWB, err := ParseBytes(xlsbBuf.Bytes(), "nan.xlsb")
	if err != nil {
		t.Fatalf("ParseBytes xlsb: %v", err)
	}
	if xlsbWB.Sheets[0].Rows[0].Cells[0].Type != CellError {
		t.Fatalf("expected XLSB NaN cell -> CellError, got %+v", xlsbWB.Sheets[0].Rows[0].Cells[0])
	}
	mustMarshalDTO("xlsb", xlsbWB)
}

func TestODSRepeatOverflowAndEmptyStyledCells(t *testing.T) {
	fods := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  office:mimetype="application/vnd.oasis.opendocument.spreadsheet">
  <office:automatic-styles>
    <style:style style:name="ceYellow" style:family="table-cell"><style:table-cell-properties fo:background-color="#FFF3CD"/></style:style>
    <style:style style:name="ceFontInf" style:family="table-cell"><style:text-properties fo:font-size="+Infpt"/></style:style>
  </office:automatic-styles>
  <office:body><office:spreadsheet>
    <table:table table:name="Banner">
      <table:table-row>
        <table:table-cell table:style-name="ceYellow" table:number-columns-repeated="3"/>
        <table:table-cell table:style-name="ceFontInf" office:value-type="float" office:value="Inf"/>
      </table:table-row>
      <table:table-row table:number-rows-repeated="9223372036854775807">
        <table:table-cell table:number-columns-repeated="9223372036854775807"/>
      </table:table-row>
      <table:table-row>
        <table:table-cell office:value-type="string"><text:p>AfterOverflow</text:p></table:table-cell>
      </table:table-row>
    </table:table>
  </office:spreadsheet></office:body>
</office:document>`

	wb, err := ParseBytes([]byte(fods), "overflow.fods")
	if err != nil {
		t.Fatalf("ParseBytes fods: %v", err)
	}
	sh := wb.Sheets[0]
	if len(sh.Rows) != 1 || len(sh.Rows[0].Cells) != 4 {
		t.Fatalf("expected 1 materialized row with 4 cells (3 shaded empty + 1 #NUM!), got rows=%d cells0=%d", len(sh.Rows), len(sh.Rows[0].Cells))
	}
	for col := 0; col < 3; col++ {
		c := sh.Rows[0].Cells[col]
		if c.Col != col || wb.Styles[c.StyleIdx].FillColor != "#FFF3CD" {
			t.Fatalf("expected styled empty col %d fill #FFF3CD, got %+v style=%+v", col, c, wb.Styles[c.StyleIdx])
		}
	}
	if sh.Rows[0].Cells[3].Type != CellError || sh.Rows[0].Cells[3].Display != "#NUM!" {
		t.Fatalf("expected ODS Inf cell -> #NUM!, got %+v", sh.Rows[0].Cells[3])
	}
	for _, r := range sh.Rows {
		if r.Index < 0 {
			t.Fatalf("negative row index wrapped from repeat overflow: %d", r.Index)
		}
	}
	dto := wb.ToRenderDTO("/api/v1/reader/b/asset", "", 0, 0, 100)
	if _, merr := jsonx.Marshal(dto); merr != nil {
		t.Fatalf("jsonx.Marshal(fods) failed: %v", merr)
	}
}

func TestRenderCoverSVG_TitleFallbackAndEmptySheet(t *testing.T) {
	wb := &Workbook{
		Format: "csv",
		Sheets: []Sheet{
			{Name: "Sheet1", MaxRow: 0, MaxCol: 0},
		},
	}
	svg := wb.RenderCoverSVGWithTitle("Monthly Expenses")
	s := string(svg)
	if !strings.Contains(s, "Monthly Expenses") || !strings.Contains(s, "CSV") || !strings.Contains(s, "Empty worksheet") {
		t.Fatalf("expected fallback title and empty worksheet state in GridCraft SVG:\n%s", s)
	}

	wbNamed := &Workbook{
		Format: "xlsx",
		Sheets: []Sheet{
			{Name: "Tổng Hợp", MaxRow: 2, MaxCol: 2},
		},
	}
	svgNamed := string(wbNamed.RenderCoverSVGWithTitle("Tong Hop Chi Phi v2"))
	if !strings.Contains(svgNamed, "Tổng Hợp") {
		t.Fatalf("expected meaningful sheet name preserved in GridCraft SVG:\n%s", svgNamed)
	}
}

func TestWorkbookCoverMerges4ColsAndUncachedFormulas(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZipFile := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	addZipFile("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`)
	addZipFile("_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	addZipFile("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Tổng Hợp" sheetId="1" r:id="rId1"/><sheet name="Tờ 1" sheetId="2" r:id="rId2"/></sheets></workbook>`)
	addZipFile("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/></Relationships>`)
	addZipFile("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><mergeCells count="1"><mergeCell ref="A1:D1"/></mergeCells><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>BẢNG TỔNG HỢP CHI PHÍ THÁNG</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>Nguồn</t></is></c><c r="B2" t="inlineStr"><is><t>Số khoản</t></is></c><c r="C2" t="inlineStr"><is><t>Trống</t></is></c><c r="D2" t="inlineStr"><is><t>Tổng tiền</t></is></c></row><row r="3"><c r="A3" t="inlineStr"><is><t>Tờ 1</t></is></c><c r="B3"><f>COUNT('Tờ 1'!B2:B4)</f></c><c r="C3"><f>COUNTBLANK('Tờ 1'!B2:B4)</f></c><c r="D3"><f>'Tờ 1'!B5</f></c></row></sheetData></worksheet>`)
	addZipFile("xl/worksheets/sheet2.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="2"><c r="B2"><v>150</v></c></row><row r="3"><c r="B3"><v>250</v></c></row><row r="5"><c r="B5"><f>SUM(B2:B4)</f></c></row></sheetData></worksheet>`)
	_ = zw.Close()

	wb, err := ParseBytes(buf.Bytes(), "summary.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	svg := string(wb.RenderCoverSVGWithTitle("Summary"))
	for _, want := range []string{"BẢNG TỔNG HỢP CHI PHÍ THÁNG", "Tổng tiền", "Tờ 1", "400"} {
		if !strings.Contains(svg, want) {
			t.Fatalf("expected %q in GridCraft SVG:\n%s", want, svg)
		}
	}
	if strings.Contains(svg, "NovelHub GridCraft Engine") {
		t.Fatalf("unexpected engine watermark in griddoc cover:\n%s", svg)
	}
}

func TestFrozenBannerMergesAndUncachedFormulasWithMissingV(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	addZipFile := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	addZipFile("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`)
	addZipFile("_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
	addZipFile("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Tờ 2" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	addZipFile("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	addZipFile("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
		<sheetViews><sheetView workbookViewId="0"><pane ySplit="3" topLeftCell="A4" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>
		<mergeCells count="2"><mergeCell ref="A1:E1"/><mergeCell ref="A2:E2"/></mergeCells>
		<sheetData>
			<row r="1"><c r="A1" t="inlineStr"><is><t>CHI TIẾT CHI PHÍ — TỜ 2</t></is></c></row>
			<row r="2"><c r="A2" t="inlineStr"><is><t>Đơn vị: nghìn VNĐ</t></is></c></row>
			<row r="3"><c r="A3" t="inlineStr"><is><t>STT</t></is></c><c r="B3" t="inlineStr"><is><t>Hạng mục</t></is></c><c r="C3" t="inlineStr"><is><t>Số tiền</t></is></c><c r="D3" t="inlineStr"><is><t>Thành tiền</t></is></c><c r="E3" t="inlineStr"><is><t>Ghi chú</t></is></c></row>
			<row r="4"><c r="A4"><v>1</v></c><c r="B4" t="inlineStr"><is><t>Food</t></is></c><c r="C4"><v>350</v></c><c r="D4" t="str"><f>C4*1000</f></c><c r="E4" t="str"><f>"Total: "&amp;D4</f></c></row>
			<row r="5"><c r="A5"><v>2</v></c><c r="B5" t="inlineStr"><is><t>Food</t></is></c><c r="C5"><v>590</v></c><c r="D5" t="str"><f>IF(ISNUMBER(C5),C5*1000,"")</f></c><c r="E5" t="str"><f>IFERROR(C5*1000,"")</f></c></row>
			<row r="6"><c r="A6"><v>3</v></c><c r="B6" t="inlineStr"><is><t>Zero</t></is></c><c r="C6"><v>0</v></c><c r="D6" t="str"><f>IF(C6=0,0,100/C6)</f></c><c r="E6" t="str"><f>IF(ISBLANK(C7),"",C7*1000)</f></c></row>
			<row r="7"><c r="A7" t="str"><f>SUMIF(B4:B5,"Food",C4:C5)</f></c><c r="B7" t="str"><f>COUNTIF(C4:C5,"&gt;400")</f></c><c r="D7" t="str"><f>10^3</f></c><c r="E7" t="str"><f>C4*2</f><v></v></c></row>
		</sheetData>
	</worksheet>`)
	_ = zw.Close()

	wb, err := ParseBytes(buf.Bytes(), "chi-phi.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	sh := wb.Sheets[0]
	if sh.Freeze == nil || sh.Freeze.Rows != 3 {
		t.Fatalf("expected freeze.rows=3, got %+v", sh.Freeze)
	}
	if len(sh.Merges) != 2 || sh.Merges[0].EndCol != 4 || sh.Merges[1].EndCol != 4 {
		t.Fatalf("expected A1:E1 and A2:E2 merges, got %+v", sh.Merges)
	}

	dto := wb.ToRenderDTO("/api/v1/reader/b1/asset", "f1", 0, 0, 100)
	if len(dto.Sheet.Merges) != 2 || dto.Sheet.Freeze == nil || dto.Sheet.Freeze.Rows != 3 {
		t.Fatalf("expected merges and freeze preserved in DTO, got merges=%+v freeze=%+v", dto.Sheet.Merges, dto.Sheet.Freeze)
	}

	cellVal := func(rowIdx, colIdx int) (string, CellType) {
		for _, r := range sh.Rows {
			if r.Index == rowIdx {
				for _, c := range r.Cells {
					if c.Col == colIdx {
						return c.Display, c.Type
					}
				}
			}
		}
		t.Fatalf("missing cell r=%d c=%d", rowIdx, colIdx)
		return "", CellEmpty
	}

	if d4, typ := cellVal(3, 3); d4 != "350000" || typ != CellNumber {
		t.Fatalf("D4 expected 350000 (CellNumber), got %q (%v)", d4, typ)
	}
	if e4, typ := cellVal(3, 4); e4 != "Total: 350000" || typ != CellString {
		t.Fatalf("E4 expected 'Total: 350000', got %q (%v)", e4, typ)
	}
	if d5, _ := cellVal(4, 3); d5 != "590000" {
		t.Fatalf("D5 expected 590000, got %q", d5)
	}
	if e5, _ := cellVal(4, 4); e5 != "590000" {
		t.Fatalf("E5 expected 590000, got %q", e5)
	}
	if d6, _ := cellVal(5, 3); d6 != "0" {
		t.Fatalf("D6 expected 0 (lazy IF), got %q", d6)
	}
	if e6, typ := cellVal(5, 4); e6 != "" || typ != CellString {
		t.Fatalf("E6 expected blank string from ISBLANK, got %q (%v)", e6, typ)
	}
	if a7, _ := cellVal(6, 0); a7 != "940" {
		t.Fatalf("A7 SUMIF expected 940, got %q", a7)
	}
	if b7, _ := cellVal(6, 1); b7 != "1" {
		t.Fatalf("B7 COUNTIF expected 1, got %q", b7)
	}
	if d7, _ := cellVal(6, 3); d7 != "1000" {
		t.Fatalf("D7 10^3 expected 1000, got %q", d7)
	}
	if e7, typ := cellVal(6, 4); e7 != "" || typ != CellString {
		t.Fatalf("E7 explicit empty <v></v> should stay empty string, got %q (%v)", e7, typ)
	}
}
