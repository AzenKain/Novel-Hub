package deckdoc

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeckParity_ColorTransformsBulletsAndPresetGeoms(t *testing.T) {
	theme := Theme{
		Colors: map[string]string{
			"accent1": "#FF0000",
			"dk1":     "#112233",
		},
		ColorMap: map[string]string{
			"tx1": "dk1",
		},
	}
	// Channel & HSL color transforms
	if got, _ := ResolveThemeColor("schemeClr", "accent1", "", theme, nil, []ColorTransform{{Name: "greenOff", Value: 50000}}); got != "#FF8000" && got != "#FF7F00" {
		t.Fatalf("expected greenOff transform around #FF8000, got %s", got)
	}
	if got, _ := ResolveThemeColor("srgbClr", "808080", "", theme, nil, []ColorTransform{{Name: "lum", Value: 80000}}); got == "" || got == "#808080" {
		t.Fatalf("expected lum transform to adjust color, got %s", got)
	}
	if got, _ := ResolveThemeColor("srgbClr", "FF0000", "", theme, nil, []ColorTransform{{Name: "sat", Value: 50000}}); got == "" || got == "#FF0000" {
		t.Fatalf("expected sat transform to desaturate color, got %s", got)
	}
	if got, _ := ResolveThemeColor("srgbClr", "FF0000", "", theme, nil, []ColorTransform{{Name: "hue", Value: 7200000}}); got == "" || got == "#FF0000" {
		t.Fatalf("expected hue transform to shift hue, got %s", got)
	}
	if got, _ := ResolveThemeColor("srgbClr", "808080", "", theme, nil, []ColorTransform{{Name: "gamma", Value: 0}}); got == "" {
		t.Fatalf("expected gamma transform valid hex")
	}

	// Wingdings / Symbol bullet normalization
	if got := NormalizeDrawingMLBullet("\uF0A7", "Wingdings"); got != "▪" {
		t.Fatalf("expected Wingdings F0A7 -> ▪, got %q", got)
	}
	if got := NormalizeDrawingMLBullet("l", "Wingdings"); got != "●" {
		t.Fatalf("expected Wingdings 'l' -> ●, got %q", got)
	}
	if got := NormalizeDrawingMLBullet("v", "Wingdings"); got != "❖" {
		t.Fatalf("expected Wingdings 'v' -> ❖, got %q", got)
	}

	// Newly added OOXML preset geometries
	newPresets := []string{
		"round1Rect", "round2SameRect", "round2DiagRect", "snip2DiagRect",
		"snipRoundRect", "blockArc", "pie", "pieWedge", "chord", "teardrop",
		"frame", "halfFrame", "corner", "rightArrowCallout", "leftArrowCallout",
		"upArrowCallout", "downArrowCallout", "arc", "bentConnector3",
	}
	for _, p := range newPresets {
		d := PresetGeomSVGPath(p, 100, 60, map[string]float64{"adj1": 25000, "adj2": 50000})
		if d == "" || !strings.HasPrefix(d, "M ") {
			t.Fatalf("preset %q did not generate expected SVG path: %q", p, d)
		}
	}
	// Check frame inner cutout emits two subpaths (winding)
	if framePath := PresetGeomSVGPath("frame", 100, 100, nil); strings.Count(framePath, "M ") < 2 {
		t.Fatalf("expected frame preset to emit outer + inner subpath, got %q", framePath)
	}
	// Check custGeom full-circle arcTo splits into 2 SVG arcs
	fullArcXML := `<a:custGeom><a:pathLst><a:path w="100" h="100"><a:moveTo><a:pt x="100" y="50"/></a:moveTo><a:arcTo wR="50" hR="50" stAng="0" swAng="21600000"/><a:close/></a:path></a:pathLst></a:custGeom>`
	if p := parseCustGeomSVGBytes([]byte(fullArcXML), 100, 100); strings.Count(p, "A ") < 2 {
		t.Fatalf("expected full 360deg arcTo to split into 2 SVG arcs, path=%q", p)
	}
}

func TestDeckParity_PPTXAlternateContentPlaceholdersBuiltinTablesAndCharts(t *testing.T) {
	raw := buildTestDeckZip(map[string]string{
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst>
  <p:sldSz cx="9144000" cy="5143500"/>
  <p:defaultTextStyle><a:lvl1pPr><a:defRPr sz="1600"><a:solidFill><a:srgbClr val="112233"/></a:solidFill></a:defRPr></a:lvl1pPr></p:defaultTextStyle>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements>
    <a:clrScheme name="Default">
      <a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1>
      <a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>
      <a:dk2><a:srgbClr val="1F497D"/></a:dk2>
      <a:lt2><a:srgbClr val="EEECE1"/></a:lt2>
      <a:accent1><a:srgbClr val="4472C4"/></a:accent1>
      <a:accent2><a:srgbClr val="ED7D31"/></a:accent2>
      <a:hlink><a:srgbClr val="0563C1"/></a:hlink>
    </a:clrScheme>
    <a:fontScheme name="Default"><a:majorFont><a:latin typeface="Calibri Light"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:fontScheme>
  </a:themeElements>
</a:theme>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"ppt/slideLayouts/slideLayout1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree>
    <p:sp>
      <p:nvSpPr><p:cNvPr id="2" name="TitlePh"/><p:cNvSpPr/><p:nvPr><p:ph type="title" idx="0"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:xfrm rot="5400000" flipH="1"><a:off x="0" y="0"/><a:ext cx="1270000" cy="635000"/></a:xfrm></p:spPr>
    </p:sp>
  </p:spTree></p:cSld>
</p:sldLayout>`,
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdLayout" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rIdHlink" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org" TargetMode="External"/>
  <Relationship Id="rIdChart" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/>
</Relationships>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart">
  <p:cSld><p:spTree>
    <mc:AlternateContent>
      <mc:Choice Requires="p14">
        <p:sp>
          <p:nvSpPr><p:cNvPr id="10" name="ChoiceTitle"><a:hlinkClick r:id="rIdHlink"/></p:cNvPr><p:cNvSpPr/><p:nvPr><p:ph idx="0"/></p:nvPr></p:nvSpPr>
          <p:spPr/>
          <p:txBody><a:bodyPr/><a:p><a:r><a:t>Choice Title</a:t></a:r></a:p></p:txBody>
        </p:sp>
      </mc:Choice>
      <mc:Fallback>
        <p:sp>
          <p:nvSpPr><p:cNvPr id="11" name="DupFallback"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
          <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="100000" cy="100000"/></a:xfrm></p:spPr>
          <p:txBody><a:bodyPr/><a:p><a:r><a:t>DuplicateFallback</a:t></a:r></a:p></p:txBody>
        </p:sp>
      </mc:Fallback>
    </mc:AlternateContent>
    <p:graphicFrame>
      <p:nvGraphicFramePr><p:cNvPr id="20" name="Table1"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>
      <p:xfrm><a:off x="0" y="1270000"/><a:ext cx="3810000" cy="1270000"/></p:xfrm>
      <a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table">
        <a:tbl>
          <a:tblPr firstRow="1" bandRow="1"><a:tableStyleId>{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}</a:tableStyleId></a:tblPr>
          <a:tblGrid><a:gridCol w="1905000"/><a:gridCol w="1905000"/></a:tblGrid>
          <a:tr h="381000"><a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>Header</a:t></a:r></a:p></a:txBody><a:tcPr/></a:tc><a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>Col2</a:t></a:r></a:p></a:txBody><a:tcPr/></a:tc></a:tr>
          <a:tr h="381000"><a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>Row1</a:t></a:r></a:p></a:txBody><a:tcPr/></a:tc><a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>Val1</a:t></a:r></a:p></a:txBody><a:tcPr/></a:tc></a:tr>
        </a:tbl>
      </a:graphicData></a:graphic>
    </p:graphicFrame>
    <p:graphicFrame>
      <p:nvGraphicFramePr><p:cNvPr id="30" name="Chart1"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>
      <p:xfrm><a:off x="4000000" y="1270000"/><a:ext cx="3000000" cy="2000000"/></p:xfrm>
      <a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rIdChart"/></a:graphicData></a:graphic>
    </p:graphicFrame>
  </p:spTree></p:cSld>
</p:sld>`,
		"ppt/slides/slide2.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree/></p:cSld></p:sld>`,
		"ppt/charts/chart1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <c:chart>
    <c:title><c:tx><c:rich><a:p><a:r><a:t>Ring </a:t></a:r><a:r><a:t>KPI</a:t></a:r></a:p></c:rich></c:tx></c:title>
    <c:plotArea>
      <c:doughnutChart>
        <c:holeSize val="82"/>
        <c:ser>
          <c:idx val="0"/><c:tx><c:v>Share</c:v></c:tx>
          <c:spPr><a:pattFill prst="pct20"><a:fgClr><a:srgbClr val="1188CC"/></a:fgClr></a:pattFill></c:spPr>
          <c:dLbls><c:numFmt formatCode="0%" sourceLinked="0"/></c:dLbls>
          <c:cat><c:strRef><c:strCache><c:pt idx="0"><c:v>A</c:v></c:pt><c:pt idx="1"><c:v>B</c:v></c:pt></c:strCache></c:strRef></c:cat>
          <c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>80</c:v></c:pt><c:pt idx="1"><c:v>20</c:v></c:pt></c:numCache></c:numRef></c:val>
        </c:ser>
      </c:doughnutChart>
    </c:plotArea>
  </c:chart>
</c:chartSpace>`,
	})
	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes failed: %v", err)
	}
	if len(deck.Slides) != 2 {
		t.Fatalf("expected 2 slides, got %d", len(deck.Slides))
	}
	s1 := deck.Slides[0]
	for _, el := range s1.Elements {
		if el.Text != nil {
			for _, p := range el.Text.Paragraphs {
				for _, r := range p.Runs {
					if strings.Contains(r.Text, "DuplicateFallback") {
						t.Fatalf("mc:Fallback should be skipped after mc:Choice")
					}
				}
			}
		}
	}
	if len(s1.Elements) != 3 {
		t.Fatalf("expected 3 elements (ChoiceTitle, Table1, Chart1), got %d", len(s1.Elements))
	}
	titleEl := s1.Elements[0]
	if !titleEl.FlipH || titleEl.RotationDeg != 90 || titleEl.Width <= 0 {
		t.Fatalf("expected idx->layout placeholder inheritance (rot=90, flipH=true), got %+v", titleEl)
	}
	if titleEl.Text == nil || len(titleEl.Text.Paragraphs) == 0 || titleEl.Text.Paragraphs[0].Runs[0].Hyperlink != "https://example.org" {
		t.Fatalf("expected shape-level hlinkClick inherited onto runs, got %+v", titleEl.Text)
	}
	tblEl := s1.Elements[1]
	if tblEl.Table == nil || len(tblEl.Table.Rows) < 2 {
		t.Fatalf("expected table with 2 rows")
	}
	hdrCell := tblEl.Table.Rows[0].Cells[0]
	if hdrCell.Fill == nil || hdrCell.Fill.Color == "" {
		t.Fatalf("expected built-in table style fill on header cell")
	}
	if hdrCell.Text == nil || hdrCell.Text.Paragraphs[0].Runs[0].Color != "#FFFFFF" {
		t.Fatalf("expected white header text from built-in table style, got %+v", hdrCell.Text)
	}
	chEl := s1.Elements[2]
	if chEl.Chart == nil || chEl.Chart.HoleSizePct != 82 || chEl.Chart.Title != "Ring KPI" {
		t.Fatalf("expected doughnut HoleSizePct=82 and Title='Ring KPI', got %+v", chEl.Chart)
	}
	if len(chEl.Chart.Series) != 1 || chEl.Chart.Series[0].Color != "#1188CC" {
		t.Fatalf("expected pattFill fgClr #1188CC on series, got %+v", chEl.Chart.Series)
	}
}

func TestDeckParity_ODPAndPPTBinaryEdgeCases(t *testing.T) {
	fodp := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0">
  <office:automatic-styles>
    <draw:gradient draw:name="AutoGrad" draw:style="linear" draw:start-color="#112233" draw:end-color="#445566" draw:angle="900"/>
    <style:style style:name="grGrad" style:family="graphic"><style:graphic-properties draw:fill="gradient" draw:fill-gradient-name="AutoGrad"/></style:style>
    <text:list-style style:name="NumList"><text:list-level-style-number text:level="1" style:num-format="A" text:start-value="3"/></text:list-style>
  </office:automatic-styles>
  <office:body><office:presentation>
    <draw:page draw:name="S1">
      <draw:rect draw:style-name="grGrad" svg:x="10pt" svg:y="10pt" svg:width="200pt" svg:height="80pt">
        <text:h>HeadingLine</text:h>
        <text:list text:style-name="NumList"><text:list-item><text:p>ThirdAlpha</text:p></text:list-item></text:list>
      </draw:rect>
      <draw:frame svg:x="10pt" svg:y="100pt" svg:width="200pt" svg:height="100pt">
        <table:table>
          <table:table-row table:number-rows-repeated="2">
            <table:table-cell table:number-columns-repeated="2"><text:p>RepCell</text:p></table:table-cell>
          </table:table-row>
        </table:table>
      </draw:frame>
    </draw:page>
  </office:presentation></office:body>
</office:document>`
	deck, err := ParseODPBytes([]byte(fodp))
	if err != nil {
		t.Fatalf("ParseODPBytes failed: %v", err)
	}
	if len(deck.Slides) != 1 || len(deck.Slides[0].Elements) != 2 {
		t.Fatalf("expected 1 slide with 2 elements, got %+v", deck.Slides)
	}
	el0 := deck.Slides[0].Elements[0]
	if el0.Fill == nil || el0.Fill.Kind != "linear" || el0.Fill.Color != "#112233" {
		t.Fatalf("expected auto-style gradient #112233, got %+v", el0.Fill)
	}
	if el0.Text == nil || len(el0.Text.Paragraphs) != 2 || el0.Text.Paragraphs[0].Runs[0].Text != "HeadingLine" {
		t.Fatalf("expected text:h parsed in shape, got %+v", el0.Text)
	}
	pList := el0.Text.Paragraphs[1]
	if pList.AutoNumType != "alphaUcPeriod" || pList.AutoNumStart != 3 {
		t.Fatalf("expected alphaUcPeriod start=3, got type=%s start=%d", pList.AutoNumType, pList.AutoNumStart)
	}
	tbl := deck.Slides[0].Elements[1].Table
	if tbl == nil || len(tbl.Rows) != 2 || len(tbl.Rows[0].Cells) != 2 {
		t.Fatalf("expected 2x2 repeated table, got %+v", tbl)
	}

	// PPT binary ODRAW color distinction: #000000 explicit black with top byte 0x00 vs scheme 0x08
	scheme := [8]string{"#FFFFFF", "#111111", "#222222", "#333333", "#444444", "#555555", "#666666", "#777777"}
	if c, ok := resolveODrawColor(0x00000000, scheme); !ok || c != "#000000" {
		t.Fatalf("expected explicit RGB black #000000 for 0x00000000, got ok=%v c=%q", ok, c)
	}
	if c, ok := resolveODrawColor(0xFF000000, scheme); ok || c != "" {
		t.Fatalf("expected 0xFF000000 no-color -> false, got ok=%v c=%q", ok, c)
	}
	if c, ok := resolveODrawColor(0x08000004, scheme); !ok || c != "#444444" {
		t.Fatalf("expected 0x08000004 scheme[4] -> #444444, got ok=%v c=%q", ok, c)
	}
}

func TestDeckParity_WorkspaceSamplePPTXSmoke(t *testing.T) {
	sample := filepath.Join("..", "..", "data", "books", "01a23252-6304-7917-ac68-55e471c3d51d", "industry 4.0-Revolution-PowerPoint-Templates.pptx")
	if _, err := os.Stat(sample); os.IsNotExist(err) {
		t.Skip("workspace sample pptx not present")
	}
	deck, err := Open(sample)
	if err != nil {
		t.Fatalf("Open sample pptx: %v", err)
	}
	if len(deck.Slides) == 0 {
		t.Fatalf("expected non-empty slides in sample pptx")
	}
	foundDoughnut84 := false
	foundStyledTable := false
	for _, s := range deck.Slides {
		for _, el := range s.Elements {
			if el.Chart != nil && el.Chart.HoleSizePct == 84 {
				foundDoughnut84 = true
			}
			if el.Table != nil && len(el.Table.Rows) > 0 && len(el.Table.Rows[0].Cells) > 0 && el.Table.Rows[0].Cells[0].Fill != nil {
				foundStyledTable = true
			}
		}
	}
	if !foundDoughnut84 {
		t.Fatalf("expected sample chart with hole_size_pct=84 to be parsed")
	}
	if !foundStyledTable {
		t.Fatalf("expected sample table in slide22 to receive built-in table style fill")
	}
}

func TestDeckParity_Phase2_StrokeHSLChartODPBin(t *testing.T) {
	// 1. mergeStroke preserves base color/dash while overriding width
	baseSt := &Stroke{Color: "#112233", Opacity: 1, WidthPt: 1, Dash: "dash"}
	mergedSt := mergeStroke(baseSt, &Stroke{WidthPt: 3})
	if mergedSt.Color != "#112233" || mergedSt.Dash != "dash" || mergedSt.WidthPt != 3 {
		t.Fatalf("mergeStroke mismatch: %+v", mergedSt)
	}

	// 2. ODP 1.3 gradient angle (90 - odfDeg), radial stop reversal, and table-header-columns labels
	fodp := `<?xml version="1.0" encoding="UTF-8"?>
<office:document office:version="1.3"
  xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0">
  <office:automatic-styles>
    <draw:gradient draw:name="G13" draw:style="linear" draw:start-color="#111111" draw:end-color="#EEEEEE" draw:angle="90"/>
    <draw:gradient draw:name="GRad" draw:style="radial" draw:start-color="#AA0000" draw:end-color="#00AA00"/>
    <style:style style:name="stLin" style:family="graphic"><style:graphic-properties draw:fill="gradient" draw:fill-gradient-name="G13"/></style:style>
    <style:style style:name="stRad" style:family="graphic"><style:graphic-properties draw:fill="gradient" draw:fill-gradient-name="GRad"/></style:style>
  </office:automatic-styles>
  <office:body><office:presentation>
    <draw:page draw:name="P1">
      <draw:rect draw:style-name="stLin" svg:x="10pt" svg:y="10pt" svg:width="100pt" svg:height="50pt"/>
      <draw:rect draw:style-name="stRad" svg:x="120pt" svg:y="10pt" svg:width="100pt" svg:height="50pt"/>
    </draw:page>
  </office:presentation></office:body>
</office:document>`
	d, err := ParseODPBytes([]byte(fodp))
	if err != nil {
		t.Fatalf("ParseODPBytes: %v", err)
	}
	if d.Slides[0].Elements[0].Fill.AngleDeg != 0 {
		t.Fatalf("expected ODP 1.3 bare 90 -> 0deg DrawingML, got %v", d.Slides[0].Elements[0].Fill.AngleDeg)
	}
	radStops := d.Slides[0].Elements[1].Fill.Stops
	if len(radStops) != 2 || radStops[0].Color != "#00AA00" || radStops[1].Color != "#AA0000" {
		t.Fatalf("expected radial stops reversed (#00AA00 -> #AA0000), got %+v", radStops)
	}

	// 3. PPTX AutoShape default vertical alignment ("middle"), hslClr, and radarChart + firstSliceAng + grouping
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`,
		"_rels/.rels":          `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?><p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldSz cx="9144000" cy="6858000"/><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree><p:sp><p:nvSpPr><p:cNvPr id="2" name="AutoBox"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="914400" cy="914400"/></a:xfrm><a:prstGeom prst="rect"/><a:solidFill><a:hslClr hue="0" sat="100000" lum="50000"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:t>Hello</a:t></a:r></a:p></p:txBody></p:sp><p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="3" name="Chart"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="914400"/><a:ext cx="1828800" cy="1828800"/></p:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rId1"/></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld></p:sld>`,
		"ppt/charts/chart1.xml": `<?xml version="1.0" encoding="UTF-8"?><c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart><c:plotArea><c:radarChart><c:ser><c:val><c:numRef><c:numCache><c:ptCount val="2"/><c:pt idx="0"><c:v>10</c:v></c:pt><c:pt idx="1"><c:v>20</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:radarChart></c:plotArea></c:chart></c:chartSpace>`,
	}
	for k, v := range files {
		w, _ := zw.Create(k)
		_, _ = w.Write([]byte(v))
	}
	_ = zw.Close()
	deckPPTX, err := ParseBytes(buf.Bytes(), "test.pptx")
	if err != nil {
		t.Fatalf("ParseBytes pptx: %v", err)
	}
	autoShape := deckPPTX.Slides[0].Elements[0]
	if autoShape.Fill == nil || autoShape.Fill.Color != "#FF0000" {
		t.Fatalf("expected hslClr #FF0000, got %+v", autoShape.Fill)
	}
	if autoShape.Text == nil || autoShape.Text.VertAlign != "middle" {
		t.Fatalf("expected non-txBox AutoShape VertAlign='middle', got %+v", autoShape.Text)
	}
	chartEl := deckPPTX.Slides[0].Elements[1]
	if chartEl.Chart == nil || chartEl.Chart.ChartType != "radar" {
		t.Fatalf("expected radar chart, got %+v", chartEl.Chart)
	}

	// 4. OfficeArt trapezoid uses wide-at-top path
	trapPath := PresetGeomSVGPath("officeTrapezoid", 100, 50, nil)
	if !strings.HasPrefix(trapPath, "M 0 0 L 100.00 0.00") {
		t.Fatalf("expected officeTrapezoid wide-at-top path, got %q", trapPath)
	}
}

func TestDeckParity_DegenerateLineConnectorsAndGrpFill(t *testing.T) {
	raw := buildTestDeckZip(map[string]string{
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst>
  <p:sldSz cx="12192000" cy="6858000"/>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements>
    <a:clrScheme name="Default">
      <a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
      <a:dk2><a:srgbClr val="1F497D"/></a:dk2><a:lt2><a:srgbClr val="EEECE1"/></a:lt2>
      <a:accent1><a:srgbClr val="4472C4"/></a:accent1><a:accent2><a:srgbClr val="ED7D31"/></a:accent2>
      <a:accent3><a:srgbClr val="A5A5A5"/></a:accent3><a:accent4><a:srgbClr val="FFC000"/></a:accent4>
      <a:accent5><a:srgbClr val="5B9BD5"/></a:accent5><a:accent6><a:srgbClr val="70AD47"/></a:accent6>
      <a:hlink><a:srgbClr val="0563C1"/></a:hlink><a:folHlink><a:srgbClr val="954F72"/></a:folHlink>
    </a:clrScheme>
    <a:fontScheme name="Office"><a:majorFont><a:latin typeface="Arial"/></a:majorFont><a:minorFont><a:latin typeface="Arial"/></a:minorFont></a:fontScheme>
    <a:fmtScheme name="Office"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst><a:lnStyleLst><a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst><a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst><a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst></a:fmtScheme>
  </a:themeElements>
</a:theme>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr/>
      <p:cxnSp>
        <p:nvCxnSpPr><p:cNvPr id="2" name="HorizConn"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr>
        <p:spPr>
          <a:xfrm><a:off x="1270000" y="1270000"/><a:ext cx="1270000" cy="1"/></a:xfrm>
          <a:prstGeom prst="line"><a:avLst/></a:prstGeom>
          <a:ln w="66675"><a:solidFill><a:srgbClr val="BFBFBF"/></a:solidFill></a:ln>
        </p:spPr>
      </p:cxnSp>
      <p:cxnSp>
        <p:nvCxnSpPr><p:cNvPr id="3" name="VertConn"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr>
        <p:spPr>
          <a:xfrm><a:off x="2540000" y="1270000"/><a:ext cx="1" cy="762000"/></a:xfrm>
          <a:prstGeom prst="line"><a:avLst/></a:prstGeom>
          <a:ln w="66675"><a:solidFill><a:srgbClr val="BFBFBF"/></a:solidFill></a:ln>
        </p:spPr>
      </p:cxnSp>
      <p:grpSp>
        <p:nvGrpSpPr><p:cNvPr id="4" name="GearGroup"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
        <p:grpSpPr>
          <a:xfrm><a:off x="3810000" y="1270000"/><a:ext cx="1270000" cy="1270000"/><a:chOff x="3810000" y="1270000"/><a:chExt cx="1270000" cy="1270000"/></a:xfrm>
          <a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill>
        </p:grpSpPr>
        <p:sp>
          <p:nvSpPr><p:cNvPr id="5" name="OuterGear"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
          <p:spPr>
            <a:xfrm><a:off x="3810000" y="1270000"/><a:ext cx="1270000" cy="1270000"/></a:xfrm>
            <a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom>
            <a:grpFill/>
          </p:spPr>
        </p:sp>
        <p:grpSp>
          <p:nvGrpSpPr><p:cNvPr id="6" name="InnerGearGroup"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
          <p:grpSpPr>
            <a:xfrm><a:off x="4000000" y="1400000"/><a:ext cx="635000" cy="635000"/><a:chOff x="4000000" y="1400000"/><a:chExt cx="635000" cy="635000"/></a:xfrm>
          </p:grpSpPr>
          <p:sp>
            <p:nvSpPr><p:cNvPr id="7" name="InnerRing"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
            <p:spPr>
              <a:xfrm><a:off x="4000000" y="1400000"/><a:ext cx="635000" cy="635000"/></a:xfrm>
              <a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom>
              <a:grpFill/>
            </p:spPr>
          </p:sp>
        </p:grpSp>
      </p:grpSp>
    </p:spTree>
  </p:cSld>
</p:sld>`,
	})

	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes failed: %v", err)
	}
	if len(deck.Slides) != 1 || len(deck.Slides[0].Elements) != 4 {
		t.Fatalf("expected 1 slide with 4 elements, got %d elements", len(deck.Slides[0].Elements))
	}

	horiz := deck.Slides[0].Elements[0]
	if horiz.ViewBoxW < 99 || horiz.ViewBoxH < 1 {
		t.Fatalf("expected horizontal connector ViewBox >= 100x1, got %.4fx%.4f", horiz.ViewBoxW, horiz.ViewBoxH)
	}
	if horiz.SVGPath != "M 0 0 L 100.00 0.00" {
		t.Fatalf("expected horizontal SVGPath 'M 0 0 L 100.00 0.00', got %q", horiz.SVGPath)
	}

	vert := deck.Slides[0].Elements[1]
	if vert.ViewBoxW < 1 || vert.ViewBoxH < 59 {
		t.Fatalf("expected vertical connector ViewBox >= 1x60, got %.4fx%.4f", vert.ViewBoxW, vert.ViewBoxH)
	}
	if vert.SVGPath != "M 0 0 L 0.00 60.00" {
		t.Fatalf("expected vertical SVGPath 'M 0 0 L 0.00 60.00', got %q", vert.SVGPath)
	}

	outerGear := deck.Slides[0].Elements[2]
	if outerGear.Fill == nil || outerGear.Fill.Kind != "solid" || outerGear.Fill.Color != "#FFFFFF" {
		t.Fatalf("expected OuterGear to inherit group solidFill #FFFFFF, got %+v", outerGear.Fill)
	}
	innerRing := deck.Slides[0].Elements[3]
	if innerRing.Fill == nil || innerRing.Fill.Kind != "solid" || innerRing.Fill.Color != "#FFFFFF" {
		t.Fatalf("expected nested InnerRing to inherit parent group solidFill #FFFFFF, got %+v", innerRing.Fill)
	}
}

func TestRealIndustry40PPTX_ViewBoxAndGrpFillIfPresent(t *testing.T) {
	realPath := filepath.Join("..", "..", "data", "books", "01a23252-6304-7917-ac68-55e471c3d51d", "industry 4.0-Revolution-PowerPoint-Templates.pptx")
	raw, err := os.ReadFile(realPath)
	if err != nil {
		t.Skipf("real sample PPTX not present: %v", err)
	}
	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes real file failed: %v", err)
	}
	if len(deck.Slides) < 40 {
		t.Fatalf("expected at least 40 slides, got %d", len(deck.Slides))
	}

	for _, slideNum := range []int{24, 40} {
		sl := deck.Slides[slideNum-1]
		for _, el := range sl.Elements {
			if el.SVGPath != "" && (el.ViewBoxW < 1 || el.ViewBoxH < 1) {
				t.Fatalf("slide %d element %q has sub-1px ViewBox (%.6fx%.6f) which causes stroke blow-up",
					slideNum, el.Name, el.ViewBoxW, el.ViewBoxH)
			}
		}
	}

	// Verify Slide 24 Freeform gear shapes inherited solid #FFFFFF from Group 41
	var foundGearWhite int
	for _, el := range deck.Slides[23].Elements {
		if (el.Name == "Freeform: Shape 42" || el.Name == "Freeform: Shape 43") &&
			el.Fill != nil && el.Fill.Color == "#FFFFFF" {
			foundGearWhite++
		}
	}
	if foundGearWhite < 2 {
		t.Fatalf("expected Freeform: Shape 42 & 43 on Slide 24 to inherit white grpFill, matched %d", foundGearWhite)
	}

	// Verify Slide 40 grouped icon shapes (Group 34, Group 37 -> Group 38/40, Group 47) inherited white #FFFFFF grpFill and no stroke
	expectedWhiteS40 := map[string]bool{
		"Freeform: Shape 35": false,
		"Freeform: Shape 36": false,
		"Freeform: Shape 39": false,
		"Freeform: Shape 41": false,
		"Freeform: Shape 42": false,
		"Freeform: Shape 43": false,
		"Freeform: Shape 44": false,
		"Freeform: Shape 45": false,
		"Freeform: Shape 48": false,
		"Freeform: Shape 49": false,
		"Freeform: Shape 50": false,
		"Freeform: Shape 51": false,
		"Freeform: Shape 52": false,
	}
	for _, el := range deck.Slides[39].Elements {
		if _, wanted := expectedWhiteS40[el.Name]; wanted {
			if el.Fill == nil || el.Fill.Color != "#FFFFFF" {
				t.Fatalf("slide 40 %q fill = %+v, want solid #FFFFFF (grpFill)", el.Name, el.Fill)
			}
			if el.Stroke != nil {
				t.Fatalf("slide 40 %q stroke = %+v, want nil (explicit noFill)", el.Name, el.Stroke)
			}
			expectedWhiteS40[el.Name] = true
		}
	}
	for name, seen := range expectedWhiteS40 {
		if !seen {
			t.Fatalf("slide 40 missing expected element %q", name)
		}
	}

	dto := deck.ToRenderDTO("/api/v1/reader/book-1/asset", "file-1")
	if dto == nil || len(dto.Slides) < 40 {
		t.Fatalf("expected ToRenderDTO with >= 40 slides")
	}
	dtoMatches := 0
	for _, el := range dto.Slides[39].Elements {
		if _, wanted := expectedWhiteS40[el.Name]; wanted || el.Name == "Freeform: Shape 46" {
			if el.Fill == nil || el.Fill.Kind != "solid" || el.Fill.Color != "#FFFFFF" {
				t.Fatalf("DTO slide 40 %q fill = %+v, want solid #FFFFFF", el.Name, el.Fill)
			}
			if el.Stroke != nil {
				t.Fatalf("DTO slide 40 %q stroke = %+v, want nil", el.Name, el.Stroke)
			}
			dtoMatches++
		}
	}
	if dtoMatches < len(expectedWhiteS40)+1 {
		t.Fatalf("DTO slide 40 verified %d white icon elements, want %d", dtoMatches, len(expectedWhiteS40)+1)
	}

	// Verify Slide 36 world map inherited #D9D9D9 from Group 10 and doughnut charts capture ltDnDiag pattern
	mapParts := map[string]bool{
		"Freeform 8":  false,
		"Freeform 9":  false,
		"Freeform 10": false,
		"Freeform 11": false,
	}
	doughnutPatCount := 0
	for _, el := range dto.Slides[35].Elements {
		if _, isMap := mapParts[el.Name]; isMap {
			if el.Fill == nil || el.Fill.Kind != "solid" || el.Fill.Color != "#D9D9D9" {
				t.Fatalf("slide 36 map %q fill = %+v, want solid #D9D9D9", el.Name, el.Fill)
			}
			mapParts[el.Name] = true
		}
		if el.Chart != nil && el.Chart.ChartType == "doughnut" && len(el.Chart.Series) > 0 {
			pats := el.Chart.Series[0].PointPatterns
			if len(pats) >= 2 && pats[1].Preset == "ltDnDiag" && pats[1].FgColor != "" && pats[1].BgColor != "" {
				doughnutPatCount++
			}
		}
	}
	for name, seen := range mapParts {
		if !seen {
			t.Fatalf("slide 36 missing world map piece %q", name)
		}
	}
	if doughnutPatCount != 4 {
		t.Fatalf("slide 36 expected 4 doughnut charts with ltDnDiag pattern, got %d", doughnutPatCount)
	}

	renderDeck, err := ParseBytesForRender(raw, "industry 4.0.pptx")
	if err != nil {
		t.Fatalf("ParseBytesForRender failed: %v", err)
	}
	if len(renderDeck.Assets) != 0 {
		t.Fatalf("ParseBytesForRender should skip eager binary asset extraction, got %d assets", len(renderDeck.Assets))
	}
	if len(renderDeck.Slides) != len(deck.Slides) || len(renderDeck.Slides[39].Elements) != len(deck.Slides[39].Elements) {
		t.Fatalf("ParseBytesForRender slide count/elements mismatch: got %d slides vs %d", len(renderDeck.Slides), len(deck.Slides))
	}
}
