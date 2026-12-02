package griddoc

import (
	"archive/zip"
	"bytes"
	"math"
	"novelhub/pkg/jsonx"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestXLSX(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if _, hasCT := files["[Content_Types].xml"]; !hasCT {
		files["[Content_Types].xml"] = `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`
	}
	if _, hasRootRels := files["_rels/.rels"]; !hasRootRels {
		files["_rels/.rels"] = `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func findSheetCell(t *testing.T, sh *Sheet, ref string) *Cell {
	t.Helper()
	rIdx, cIdx, ok := ParseCellRef(ref)
	if !ok {
		t.Fatalf("invalid ref %q", ref)
	}
	for ri := range sh.Rows {
		if sh.Rows[ri].Index == rIdx {
			for ci := range sh.Rows[ri].Cells {
				if sh.Rows[ri].Cells[ci].Col == cIdx {
					return &sh.Rows[ri].Cells[ci]
				}
			}
		}
	}
	return nil
}

func TestTongHopStyleWorkbook_ChartsDataBarsAndFormulas(t *testing.T) {
	data := buildTestXLSX(t, map[string]string{
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Tổng Hợp" sheetId="1" r:id="rId1"/>
    <sheet name="Tờ 1" sheetId="2" r:id="rId2"/>
    <sheet name="Tờ 2" sheetId="3" r:id="rId3"/>
  </sheets>
  <calcPr calcId="124519" fullCalcOnLoad="1"/>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet3.xml"/>
  <Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <numFmts count="1"><numFmt numFmtId="164" formatCode="0.0%"/></numFmts>
  <cellXfs count="3">
    <xf numFmtId="0"/>
    <xf numFmtId="3"/>
    <xf numFmtId="164"/>
  </cellXfs>
</styleSheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>
</Relationships>`,
		"xl/drawings/_rels/drawing1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/>
</Relationships>`,
		"xl/drawings/drawing1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<wsDr xmlns="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing">
  <oneCellAnchor>
    <from><col>0</col><colOff>0</colOff><row>10</row><rowOff>0</rowOff></from>
    <ext cx="4800000" cy="3000000"/>
    <graphicFrame><nvGraphicFramePr><cNvPr id="1" name="Chart 1"/><cNvGraphicFramePr/></nvGraphicFramePr><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" r:id="rId1"/></a:graphicData></a:graphic></graphicFrame>
  </oneCellAnchor>
</wsDr>`,
		"xl/charts/chart1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<chartSpace xmlns="http://schemas.openxmlformats.org/drawingml/2006/chart">
  <chart>
    <title><tx><rich><a:p xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:r><a:t>Tỷ trọng chi phí</a:t></a:r></a:p></rich></tx></title>
    <plotArea><pieChart><ser><idx val="0"/><order val="0"/>
      <tx><strRef><f>'Tổng Hợp'!D4</f></strRef></tx>
      <cat><strRef><f>'Tổng Hợp'!$A$5:$A$6</f></strRef></cat>
      <val><numRef><f>'Tổng Hợp'!$D$5:$D$6</f></numRef></val>
    </ser></pieChart></plotArea>
  </chart>
</chartSpace>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheetData>
    <row r="4"><c r="D4" t="inlineStr"><is><t>Thành tiền</t></is></c></row>
    <row r="5"><c r="A5" t="inlineStr"><is><t>Tờ 1</t></is></c><c r="B5"><f>COUNT('Tờ 1'!C4:C5)</f><v></v></c><c r="C5"><f>COUNTBLANK('Tờ 1'!C4:C5)</f><v></v></c><c r="D5" s="1"><f>'Tờ 1'!D6</f><v></v></c><c r="E5" s="2"><f>D5/$D$7</f><v></v></c></row>
    <row r="6"><c r="A6" t="inlineStr"><is><t>Tờ 2</t></is></c><c r="B6"><f>COUNT('Tờ 2'!C4:C6)</f><v></v></c><c r="C6"><f>COUNTBLANK('Tờ 2'!C4:C6)</f><v></v></c><c r="D6" s="1"><f>'Tờ 2'!D7</f><v></v></c><c r="E6" s="2"><f>D6/$D$7</f><v></v></c></row>
    <row r="7"><c r="A7" t="inlineStr"><is><t>TỔNG CỘNG</t></is></c><c r="D7" s="1"><f>SUM(D5:D6)</f><v></v></c><c r="E7" s="2"><f>SUM(E5:E6)</f><v></v></c></row>
  </sheetData>
  <drawing r:id="rId1"/>
</worksheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="4"><c r="C4" t="n"><v>1000</v></c><c r="D4" s="1"><f>IF(ISNUMBER(C4), C4*1000, "")</f><v></v></c></row>
    <row r="5"><c r="C5" t="n"><v>300</v></c><c r="D5" s="1"><f>IF(ISNUMBER(C5), C5*1000, "")</f><v></v></c></row>
    <row r="6"><c r="D6" s="1"><f>SUM(D4:D5)</f><v></v></c></row>
  </sheetData>
</worksheet>`,
		"xl/worksheets/sheet3.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="4"><c r="C4" t="n"><v>350</v></c><c r="D4" s="1"><f>IF(ISNUMBER(C4), C4*1000, "")</f><v></v></c></row>
    <row r="5"><c r="C5" t="n"><v>11000</v></c><c r="D5" s="1"><f>IF(ISNUMBER(C5), C5*1000, "")</f><v></v></c></row>
    <row r="6"><c r="C6" t="n"></c><c r="D6" s="1"><f>IF(ISNUMBER(C6), C6*1000, "")</f><v></v></c></row>
    <row r="7"><c r="D7" s="1"><f>SUM(D4:D6)</f><v></v></c></row>
  </sheetData>
  <conditionalFormatting sqref="D4:D6">
    <cfRule type="dataBar" priority="1"><dataBar showValue="1"><cfvo type="min"/><cfvo type="max"/><color rgb="007BA7BC"/></dataBar></cfRule>
  </conditionalFormatting>
</worksheet>`,
	})

	wb, err := ParseBytes(data, "tong_hop.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	// Verify Tờ 2 computed values & blank fallback row + DataBar
	to2 := &wb.Sheets[2]
	if c := findSheetCell(t, to2, "D4"); c == nil || c.Display != "350,000" || c.DataBar == nil || c.DataBar.Color != "#7BA7BC" {
		t.Fatalf("Tờ 2 D4 unexpected: %+v", c)
	}
	if c := findSheetCell(t, to2, "D5"); c == nil || c.Display != "11,000,000" || c.DataBar == nil || c.DataBar.Ratio != 1.0 {
		t.Fatalf("Tờ 2 D5 unexpected: %+v", c)
	}
	if c := findSheetCell(t, to2, "D6"); c == nil || c.Type != CellString || c.Display != "" || c.DataBar != nil {
		t.Fatalf("Tờ 2 D6 (empty C6) unexpected: %+v", c)
	}
	if c := findSheetCell(t, to2, "D7"); c == nil || c.Display != "11,350,000" {
		t.Fatalf("Tờ 2 D7 SUM unexpected: %+v", c)
	}

	// Verify Tổng Hợp cross-sheet formulas and resolved Chart 1 (from cell references without <numCache>)
	summary := &wb.Sheets[0]
	if c := findSheetCell(t, summary, "D5"); c == nil || c.Display != "1,300,000" {
		t.Fatalf("Tổng Hợp D5 = %+v, want 1,300,000", c)
	}
	if c := findSheetCell(t, summary, "D6"); c == nil || c.Display != "11,350,000" {
		t.Fatalf("Tổng Hợp D6 = %+v, want 11,350,000", c)
	}
	if c := findSheetCell(t, summary, "E7"); c == nil || c.Display != "100.0%" {
		t.Fatalf("Tổng Hợp E7 = %+v, want 100.0%%", c)
	}
	if len(summary.Charts) != 1 {
		t.Fatalf("expected 1 resolved chart on Tổng Hợp, got %d", len(summary.Charts))
	}
	ch := summary.Charts[0]
	if ch.Title != "Tỷ trọng chi phí" || len(ch.Categories) != 2 || ch.Categories[0] != "Tờ 1" || ch.Categories[1] != "Tờ 2" {
		t.Fatalf("unexpected chart categories/title: %+v", ch)
	}
	if len(ch.Series) != 1 || ch.Series[0].Name != "Thành tiền" || len(ch.Series[0].Values) != 2 || ch.Series[0].Values[0] != 1300000 || ch.Series[0].Values[1] != 11350000 {
		t.Fatalf("unexpected chart series: %+v", ch.Series)
	}
}

func TestFormulaParity_OperatorsRangesNamesAndFunctions(t *testing.T) {
	data := buildTestXLSX(t, map[string]string{
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="TờDữLiệu" sheetId="1" r:id="rId1"/>
    <sheet name="Report" sheetId="2" r:id="rId2"/>
  </sheets>
  <definedNames>
    <definedName name="TAX_RATE">0.1</definedName>
    <definedName name="SALES_COL">'TờDữLiệu'!$B$2:$B$5</definedName>
  </definedNames>
  <calcPr fullCalcOnLoad="1"/>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
</Relationships>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1"><c r="A1" t="inlineStr"><is><t>Item</t></is></c><c r="B1" t="inlineStr"><is><t>Amount</t></is></c><c r="C1" t="inlineStr"><is><t>Qty</t></is></c></row>
    <row r="2"><c r="A2" t="inlineStr"><is><t>Apple Pie</t></is></c><c r="B2"><v>100</v></c><c r="C2"><v>2</v></c></row>
    <row r="3" hidden="1"><c r="A3" t="inlineStr"><is><t>Banana Split</t></is></c><c r="B3"><v>200</v></c><c r="C3"><v>3</v></c></row>
    <row r="4"><c r="A4" t="inlineStr"><is><t>Apricot Tart</t></is></c><c r="B4"><v>300</v></c><c r="C4"><v>4</v></c></row>
    <row r="5"><c r="A5" t="inlineStr"><is><t>Cherry</t></is></c><c r="B5"><v>400</v></c><c r="C5"><v>5</v></c></row>
  </sheetData>
  <conditionalFormatting sqref="B2:B5">
    <cfRule type="colorScale" priority="1">
      <colorScale>
        <cfvo type="min"/><cfvo type="max"/>
        <color rgb="00FF0000"/><color rgb="0000FF00"/>
      </colorScale>
    </cfRule>
  </conditionalFormatting>
</worksheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1"><c r="A1" t="str"><f>=50%+10%^2</f><v></v></c><c r="B1" t="str"><f>SUM(TờDữLiệu!B:B)</f><v></v></c></row>
    <row r="2"><c r="A2" t="str"><f>SUM(SALES_COL)*TAX_RATE</f><v></v></c><c r="B2" t="str"><f>SUM(TờDữLiệu!B2:TờDữLiệu!B5)</f><v></v></c></row>
    <row r="3"><c r="A3" t="str"><f>SUMIFS(TờDữLiệu!B2:B5, TờDữLiệu!A2:A5, "Ap*", TờDữLiệu!C2:C5, "&gt;=2")</f><v></v></c><c r="B3" t="str"><f>COUNTIFS(TờDữLiệu!A2:A5, "*a*", TờDữLiệu!B2:B5, "&gt;150")</f><v></v></c></row>
    <row r="4"><c r="A4" t="str"><f>SUBTOTAL(109, TờDữLiệu!B2:B5)</f><v></v></c><c r="B4" t="str"><f>SUMPRODUCT(TờDữLiệu!B2:B5, TờDữLiệu!C2:C5)</f><v></v></c></row>
    <row r="5"><c r="A5" t="str"><f>VLOOKUP("Apricot*", TờDữLiệu!A2:C5, 2, FALSE)</f><v></v></c><c r="B5" t="str"><f>_xlfn.XLOOKUP("Cherry", TờDữLiệu!A2:A5, TờDữLiệu!C2:C5, -1)</f><v></v></c></row>
    <row r="6"><c r="A6" t="str"><f>INDEX(TờDữLiệu!B2:B5, MATCH(300, TờDữLiệu!B2:B5, 0))</f><v></v></c><c r="B6" t="str"><f>_xlfn.IFS(1=2, "no", 100="100", "bad", 2&gt;1, "yes")</f><v></v></c></row>
    <row r="7"><c r="A7" t="str"><f>_xlfn.SWITCH(2, 1, "one", 2, "two", "other")</f><v></v></c><c r="B7" t="str"><f>CHOOSE(2, 1/0, "picked", 1/0)</f><v></v></c></row>
    <row r="8"><c r="A8" t="str"><f>IFERROR(1/0, "div0")</f><v></v></c><c r="B8" t="b"><f>ISERROR(1/0)</f><v></v></c></row>
    <row r="9"><c r="A9" t="str"><f>_xlfn.TEXTJOIN("-", TRUE, TờDữLiệu!A2, "", TờDữLiệu!A4)</f><v></v></c><c r="B9" t="str"><f>LEFT("Việt Nam", 4)&amp;"-"&amp;PROPER("hello world")</f><v></v></c></row>
    <row r="10"><c r="A10" t="str"><f>YEAR(EOMONTH(DATE(2025, 1, 15), 1))&amp;"-"&amp;DAY(EOMONTH(DATE(2025, 1, 15), 1))</f><v></v></c><c r="B10" t="str"><f>MEDIAN(10, 40, 20, 30)+LARGE(TờDữLiệu!B2:B5, 2)</f><v></v></c></row>
  </sheetData>
</worksheet>`,
	})

	wb, err := ParseBytes(data, "parity.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	// Verify ColorScale on sheet1 B2 (min = #FF0000) and B5 (max = #00FF00)
	s1 := &wb.Sheets[0]
	if b2 := findSheetCell(t, s1, "B2"); b2 == nil || b2.CondBg != "#FF0000" {
		t.Fatalf("B2 colorScale = %+v", b2)
	}
	if b5 := findSheetCell(t, s1, "B5"); b5 == nil || b5.CondBg != "#00FF00" {
		t.Fatalf("B5 colorScale = %+v", b5)
	}

	rep := &wb.Sheets[1]
	expect := map[string]string{
		"A1": "0.51",
		"B1": "1000",
		"A2": "100",
		"B2": "1000",
		"A3": "400",
		"B3": "2",
		"A4": "800",
		"B4": "4000",
		"A5": "300",
		"B5": "5",
		"A6": "300",
		"B6": "yes",
		"A7": "two",
		"B7": "picked",
		"A8": "div0",
		"B8": "TRUE",
		"A9": "Apple Pie-Apricot Tart",
		"B9": "Việt-Hello World",
		"A10": "2025-28",
		"B10": "325",
	}
	for ref, want := range expect {
		c := findSheetCell(t, rep, ref)
		if c == nil {
			t.Fatalf("%s missing", ref)
		}
		if math.Abs(c.Num-0) >= 0 && c.Display != want {
			t.Fatalf("%s display = %q (type=%s, f=%q), want %q", ref, c.Display, c.Type, c.Formula, want)
		}
	}
}

func TestRealTongHopChiPhiWorkbookIfPresent(t *testing.T) {
	p := filepath.Join("..", "..", "data", "books", "01a23252-42fd-773e-ac6c-101f5d4fa9ee", "Tong_Hop_Chi_Phi-v2.xlsx")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("sample workbook not present: %v", err)
		return
	}
	wb, err := ParseBytes(raw, "Tong_Hop_Chi_Phi-v2.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes(Tong_Hop_Chi_Phi-v2.xlsx): %v", err)
	}
	if len(wb.Sheets) != 3 {
		t.Fatalf("expected 3 sheets, got %d", len(wb.Sheets))
	}

	// Sheet 0: Tổng Hợp — verify resolved charts & formulas
	summary := &wb.Sheets[0]
	if len(summary.Charts) != 2 {
		t.Fatalf("expected 2 charts on Tổng Hợp, got %d", len(summary.Charts))
	}
	ch0 := summary.Charts[0]
	if ch0.Kind != "bar" || len(ch0.Categories) != 10 || ch0.CatAxisTitle != "Nghìn VNĐ" || ch0.AnchorRow != 23 || ch0.AnchorCol != 0 {
		t.Fatalf("Tổng Hợp chart 0 mismatch: %+v", ch0)
	}
	if rawJSON, err := jsonx.MarshalString(ch0); err != nil || !strings.Contains(rawJSON, `"anchor_col":0`) {
		t.Fatalf("expected AnchorCol=0 serialized cleanly in JSON, got %q err=%v", rawJSON, err)
	}
	ch1 := summary.Charts[1]
	if ch1.Kind != "pie" || len(ch1.Categories) != 2 || ch1.AnchorRow != 23 || ch1.AnchorCol != 4 {
		t.Fatalf("Tổng Hợp chart 1 mismatch: %+v", ch1)
	}
	if d5 := findSheetCell(t, summary, "D5"); d5 == nil || d5.Type != CellNumber || d5.Num <= 0 {
		t.Fatalf("Tổng Hợp D5 failed: %+v", d5)
	}
	if e5 := findSheetCell(t, summary, "E5"); e5 == nil || e5.Type != CellNumber || e5.Num <= 0 {
		t.Fatalf("Tổng Hợp E5 failed: %+v", e5)
	}
	if d6 := findSheetCell(t, summary, "D6"); d6 == nil || d6.Type != CellNumber || d6.Num <= 0 {
		t.Fatalf("Tổng Hợp D6 failed: %+v", d6)
	}
	if e6 := findSheetCell(t, summary, "E6"); e6 == nil || e6.Type != CellNumber || e6.Num <= 0 {
		t.Fatalf("Tổng Hợp E6 failed: %+v", e6)
	}

	// Sheet 2: Tờ 2 — every D4..D27 must be C*1000 formatted with DataBar, D28..D29 blank, D30 total > 0
	to2 := &wb.Sheets[2]
	if d4 := findSheetCell(t, to2, "D4"); d4 == nil || d4.Display != "350,000" || d4.DataBar == nil || d4.DataBar.Ratio <= 0 {
		t.Fatalf("Tờ 2 D4 = %+v, want 350,000 + DataBar", d4)
	}
	if d24 := findSheetCell(t, to2, "D24"); d24 == nil || d24.Display != "11,000,000" || d24.DataBar == nil || d24.DataBar.Ratio != 1.0 {
		t.Fatalf("Tờ 2 D24 = %+v, want 11,000,000 + ratio=1", d24)
	}
	if d28 := findSheetCell(t, to2, "D28"); d28 == nil || d28.Display != "" {
		t.Fatalf("Tờ 2 D28 expected blank string, got %+v", d28)
	}
	if d30 := findSheetCell(t, to2, "D30"); d30 == nil || d30.Type != CellNumber || d30.Num <= 0 {
		t.Fatalf("Tờ 2 D30 total failed: %+v", d30)
	}
}

func TestCFExtendedRulesAndNewEvalFuncs(t *testing.T) {
	wbBytes := buildTestXLSX(t, map[string]string{
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets><sheet name="Stats" sheetId="1" r:id="rId1"/></sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <numFmts count="1"><numFmt numFmtId="164" formatCode="0.00"/></numFmts>
  <fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>
  <fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>
  <borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
  <cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
  <cellXfs count="1"><xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>
  <dxfs count="2">
    <dxf><fill><patternFill patternType="solid"><fgColor rgb="FFC6EFCE"/></patternFill></fill></dxf>
    <dxf><fill><patternFill patternType="solid"><fgColor rgb="FFFFC7CE"/></patternFill></fill></dxf>
  </dxfs>
</styleSheet>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1"><c r="A1"><v>10</v></c><c r="B1" s="0"><f>_xlfn.STDEV.S(A1:A4)</f></c></row>
    <row r="2"><c r="A2"><v>20</v></c><c r="B2" s="0"><f>RANK(20, A1:A4)</f></c></row>
    <row r="3"><c r="A3"><v>20</v></c><c r="B3" s="0"><f>PMT(0.01, 12, -1200)</f></c></row>
    <row r="4"><c r="A4"><v>30</v></c><c r="B4"><f>ROW()</f></c><c r="C4"><f>COLUMN()</f></c></row>
    <row r="5"><c r="A5"><f>CHAR(65)</f></c></row>
  </sheetData>
  <conditionalFormatting sqref="A1:A4">
    <cfRule type="duplicateValues" dxfId="1" priority="1"/>
    <cfRule type="cellIs" operator="greaterThan" dxfId="0" priority="2"><formula>25</formula></cfRule>
  </conditionalFormatting>
</worksheet>`,
	})

	wb, err := ParseBytes(wbBytes, "cf_funcs.xlsx")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	sh := &wb.Sheets[0]

	b1 := findSheetCell(t, sh, "B1")
	if b1 == nil || math.Abs(b1.Num-8.1649658) > 0.01 {
		t.Fatalf("STDEV.S = %+v, want ~8.165", b1)
	}
	b2 := findSheetCell(t, sh, "B2")
	if b2 == nil || b2.Num != 2 {
		t.Fatalf("RANK = %+v, want 2", b2)
	}
	b3 := findSheetCell(t, sh, "B3")
	if b3 == nil || math.Abs(b3.Num-106.6185) > 0.05 {
		t.Fatalf("PMT = %+v, want ~106.62", b3)
	}
	if b4 := findSheetCell(t, sh, "B4"); b4 == nil || b4.Num != 4 {
		t.Fatalf("ROW() = %+v, want 4", b4)
	}
	if c4 := findSheetCell(t, sh, "C4"); c4 == nil || c4.Num != 3 {
		t.Fatalf("COLUMN() = %+v, want 3", c4)
	}
	if a5 := findSheetCell(t, sh, "A5"); a5 == nil || a5.Display != "A" {
		t.Fatalf("CHAR(65) = %+v, want 'A'", a5)
	}

	// duplicateValues colors A2 and A3 with dxfId=1 (#FFC7CE), cellIs(>25) colors A4 with dxfId=0 (#C6EFCE)
	if a2 := findSheetCell(t, sh, "A2"); a2 == nil || a2.CondBg != "#FFC7CE" {
		t.Fatalf("A2 duplicateValues CondBg = %+v, want #FFC7CE", a2)
	}
	if a4 := findSheetCell(t, sh, "A4"); a4 == nil || a4.CondBg != "#C6EFCE" {
		t.Fatalf("A4 cellIs(>25) CondBg = %+v, want #C6EFCE", a4)
	}
}
