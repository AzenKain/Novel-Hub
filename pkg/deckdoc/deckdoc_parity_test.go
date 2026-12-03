package deckdoc

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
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

	// 3. PPTX AutoShape default vertical alignment ("top" per ECMA-376), hslClr, and radarChart + firstSliceAng + grouping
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
	if autoShape.Text == nil || autoShape.Text.VertAlign != "top" {
		t.Fatalf("expected non-txBox AutoShape default VertAlign='top', got %+v", autoShape.Text)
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

func TestDeckParityLoop1_StrokePrecedencePlaceholderCompatAndMC(t *testing.T) {
	raw := buildTestDeckZIP(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
  <p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst>
  <p:sldSz cx="9144000" cy="6858000"/>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
</Relationships>`,
		"ppt/slideMasters/slideMaster1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:cSld><p:spTree>
    <p:sp><p:nvSpPr><p:cNvPr id="2" name="MstTitle"/><p:cNvSpPr/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="635000"/></a:xfrm><a:ln w="50800"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln></p:spPr>
    </p:sp>
    <p:sp><p:nvSpPr><p:cNvPr id="3" name="MstBody"/><p:cNvSpPr/><p:nvPr><p:ph type="body" idx="10"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:xfrm><a:off x="0" y="952500"/><a:ext cx="2540000" cy="1270000"/></a:xfrm></p:spPr>
    </p:sp>
  </p:spTree></p:cSld>
  <p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>
</p:sldMaster>`,
		"ppt/_rels/slideMaster1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:cSld><p:spTree>
    <p:sp><p:nvSpPr><p:cNvPr id="2" name="LayTitle"/><p:cNvSpPr/><p:nvPr><p:ph type="title" idx="1"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:ln w="38100"><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln></p:spPr>
    </p:sp>
    <p:sp><p:nvSpPr><p:cNvPr id="4" name="LayFooter"/><p:cNvSpPr/><p:nvPr><p:ph type="ftr" idx="5"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:xfrm><a:off x="952500" y="5000000"/><a:ext cx="1270000" cy="300000"/></a:xfrm></p:spPr>
    </p:sp>
  </p:spTree></p:cSld>
</p:sldLayout>`,
		"ppt/_rels/slideLayouts/slideLayout1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:x="urn:unsupported">
  <p:cSld><p:spTree>
    <p:sp>
      <p:nvSpPr><p:cNvPr id="2" name="SlideTitle"/><p:cNvSpPr/><p:nvPr><p:ph type="title" idx="1"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:ln w="25400"><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill></a:ln></p:spPr>
    </p:sp>
    <p:sp>
      <p:nvSpPr><p:cNvPr id="5" name="SlidePicIdx5"/><p:cNvSpPr/><p:nvPr><p:ph type="pic" idx="5"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:xfrm><a:off x="100000" y="100000"/><a:ext cx="1270000" cy="1270000"/></a:xfrm></p:spPr>
    </p:sp>
    <mc:AlternateContent>
      <mc:Choice Requires="x">
        <p:sp><p:nvSpPr><p:cNvPr id="9" name="UnsupportedChoice"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
          <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="127000" cy="127000"/></a:xfrm></p:spPr>
        </p:sp>
      </mc:Choice>
      <mc:Fallback>
        <p:sp><p:nvSpPr><p:cNvPr id="10" name="ValidFallback"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
          <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="127000" cy="127000"/></a:xfrm></p:spPr>
        </p:sp>
      </mc:Fallback>
    </mc:AlternateContent>
  </p:spTree></p:cSld>
</p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
</Relationships>`,
	})

	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes failed: %v", err)
	}
	sl := deck.Slides[0]
	var gotTitle, gotPic, gotChoice, gotFallback *Element
	for i := range sl.Elements {
		el := &sl.Elements[i]
		switch el.Name {
		case "SlideTitle":
			gotTitle = el
		case "SlidePicIdx5":
			gotPic = el
		case "UnsupportedChoice":
			gotChoice = el
		case "ValidFallback":
			gotFallback = el
		}
	}
	if gotTitle == nil || gotTitle.Stroke == nil || gotTitle.Stroke.Color != "#00FF00" || gotTitle.Stroke.WidthPt != 2 {
		t.Fatalf("SlideTitle stroke overwritten by layout/master: %+v", gotTitle)
	}
	if gotPic == nil || gotPic.Y > 200 {
		t.Fatalf("SlidePicIdx5 matched incompatible footer idx=5: %+v", gotPic)
	}
	if gotChoice != nil {
		t.Fatalf("expected unsupported mc:Choice Requires='x' to be skipped, got %+v", gotChoice)
	}
	if gotFallback == nil {
		t.Fatalf("expected mc:Fallback to be rendered when mc:Choice Requires='x' is unsupported")
	}
}

func TestDeckParityLoop2_ClrMapOvrUseBgFillAndSVGBlip(t *testing.T) {
	svgIcon := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><circle cx="5" cy="5" r="4" fill="#FFFFFF"/></svg>`
	raw := buildTestDeckZIP(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="png" ContentType="image/png"/>
  <Default Extension="svg" ContentType="image/svg+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
  <p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst>
  <p:sldSz cx="9144000" cy="6858000"/>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Office">
  <a:themeElements>
    <a:clrScheme name="Test">
      <a:dk1><a:srgbClr val="111111"/></a:dk1>
      <a:lt1><a:srgbClr val="EEEEEE"/></a:lt1>
      <a:dk2><a:srgbClr val="222222"/></a:dk2>
      <a:lt2><a:srgbClr val="DDDDDD"/></a:lt2>
      <a:accent1><a:srgbClr val="4472C4"/></a:accent1>
      <a:accent2><a:srgbClr val="ED7D31"/></a:accent2>
      <a:accent3><a:srgbClr val="A5A5A5"/></a:accent3>
      <a:accent4><a:srgbClr val="FFC000"/></a:accent4>
      <a:accent5><a:srgbClr val="5B9BD5"/></a:accent5>
      <a:accent6><a:srgbClr val="70AD47"/></a:accent6>
      <a:hlink><a:srgbClr val="0563C1"/></a:hlink>
      <a:folHlink><a:srgbClr val="954F72"/></a:folHlink>
    </a:clrScheme>
    <a:fontScheme name="Std"><a:majorFont><a:latin typeface="Calibri"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:fontScheme>
    <a:fmtScheme name="Std"><a:fillStyleLst/><a:lnStyleLst/><a:effectStyleLst/><a:bgFillStyleLst/></a:fmtScheme>
  </a:themeElements>
</a:theme>`,
		"ppt/slideMasters/slideMaster1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:cSld>
    <p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:bgPr></p:bg>
    <p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree>
  </p:cSld>
  <p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
  <p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>
</p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>
</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
</p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:asvg="http://schemas.microsoft.com/office/drawing/2016/SVG/main">
  <p:cSld><p:spTree>
    <p:sp useBgFill="1">
      <p:nvSpPr><p:cNvPr id="2" name="BgMaskBox"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
      <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="1270000"/></a:xfrm></p:spPr>
    </p:sp>
    <p:pic>
      <p:nvPicPr><p:cNvPr id="3" name="VectorIcon"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr>
      <p:blipFill>
        <a:blip r:embed="rId2">
          <a:extLst><a:ext uri="{96DAC541-7B7A-43D3-8B79-37D633B846F1}"><asvg:svgBlip r:embed="rId3"/></a:ext></a:extLst>
        </a:blip>
      </p:blipFill>
      <p:spPr><a:xfrm><a:off x="200000" y="200000"/><a:ext cx="635000" cy="635000"/></a:xfrm></p:spPr>
    </p:pic>
  </p:spTree></p:cSld>
  <p:clrMapOvr><a:overrideClrMapping bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:clrMapOvr>
</p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/fallback.png"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/icon.svg"/>
</Relationships>`,
		"ppt/media/fallback.png": "FAKEPNG",
		"ppt/media/icon.svg":     svgIcon,
	})

	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes clrMapOvr/svgBlip failed: %v", err)
	}
	sl := deck.Slides[0]
	// Master background uses schemeClr bg1 -> overridden by slide clrMapOvr to dk1 (#111111)
	if sl.Background == nil || sl.Background.Color != "#111111" {
		t.Fatalf("expected master bg1 resolved via slide clrMapOvr -> #111111, got %+v", sl.Background)
	}
	if len(sl.Elements) < 2 {
		t.Fatalf("expected 2 elements on slide, got %d", len(sl.Elements))
	}
	if sl.Elements[0].Fill == nil || sl.Elements[0].Fill.Color != "#111111" {
		t.Fatalf("expected p:sp useBgFill='1' to inherit resolved #111111 background, got %+v", sl.Elements[0].Fill)
	}
	if !strings.HasSuffix(sl.Elements[1].AssetPath, "icon.svg") || sl.Elements[1].MediaKind != "image" {
		t.Fatalf("expected asvg:svgBlip to select icon.svg asset, got %+v", sl.Elements[1])
	}
	svgCover := string(deck.RenderCoverSVGWithMeta("Vector Deck", "", ".pptx"))
	if !strings.Contains(svgCover, "data:image/svg+xml;base64,") {
		t.Fatalf("expected cover SVG to embed data:image/svg+xml for svgBlip icon")
	}
}

func TestDeckParityLoop3_ScrgbGammaLayoutTypeBodyPrPresetsCustGeomSmartArtAndGroup(t *testing.T) {
	// 1. DECK-H2a: un-stubbed preset geometries
	rectPath := PresetGeomSVGPath("rect", 100, 80, nil)
	for _, p := range []string{"leftRightArrowCallout", "upDownArrowCallout", "quadArrowCallout", "flowChartPredefinedProcess", "flowChartInternalStorage", "flowChartDelay"} {
		d := PresetGeomSVGPath(p, 100, 80, nil)
		if d == rectPath || !strings.HasPrefix(d, "M ") {
			t.Fatalf("preset %q still stubbed or invalid: %q", p, d)
		}
	}
	if delay := PresetGeomSVGPath("flowChartDelay", 100, 80, nil); !strings.Contains(delay, " A ") {
		t.Fatalf("flowChartDelay missing circular arc: %q", delay)
	}
	if pred := PresetGeomSVGPath("flowChartPredefinedProcess", 100, 80, nil); strings.Count(pred, "M ") < 3 {
		t.Fatalf("flowChartPredefinedProcess missing side bars: %q", pred)
	}

	// 2. End-to-end PPTX package covering DECK-L1, DECK-H1c, DECK-H2a (custGeom guides + per-path), DECK-H4b (SmartArt + Group shadow)
	raw := buildTestDeckZip(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
  <Override PartName="/ppt/slides/slide1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>
  <Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>
  <Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>
  <Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.theme+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
  <p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst>
  <p:sldSz cx="9144000" cy="6858000"/>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements><a:clrScheme name="O">
    <a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
    <a:dk2><a:srgbClr val="1F2937"/></a:dk2><a:lt2><a:srgbClr val="F3F4F6"/></a:lt2>
    <a:accent1><a:scrgbClr r="21586" g="50000" b="0"/></a:accent1>
    <a:accent2><a:srgbClr val="10B981"/></a:accent2><a:accent3><a:srgbClr val="F59E0B"/></a:accent3>
    <a:accent4><a:srgbClr val="EF4444"/></a:accent4><a:accent5><a:srgbClr val="8B5CF6"/></a:accent5>
    <a:accent6><a:srgbClr val="EC4899"/></a:accent6><a:hlink><a:srgbClr val="2563EB"/></a:hlink>
    <a:folHlink><a:srgbClr val="7C3AED"/></a:folHlink>
  </a:clrScheme><a:fontScheme name="O"><a:majorFont><a:latin typeface="Calibri"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:fontScheme><a:fmtScheme name="O"/></a:themeElements>
</a:theme>`,
		"ppt/slideMasters/slideMaster1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
  <p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
</p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>
</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" type="twoColTx" showMasterPhAnim="0">
  <p:cSld name="Two Col"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
</p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`,
		"ppt/diagrams/smartData.xml": `<?xml version="1.0" encoding="UTF-8"?>
<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram">
  <dgm:extLst><a:ext xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" uri="{000}"><dsp:dataModelExt relId="rId9"/></a:ext></dgm:extLst>
</dgm:dataModel>`,
		"ppt/diagrams/customDraw.xml": `<?xml version="1.0" encoding="UTF-8"?>
<dsp:drawing xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <dsp:spTree>
    <dsp:sp modelId="s1">
      <dsp:nvSpPr><dsp:cNvPr id="10" name="SAInset"/><dsp:cNvSpPr/></dsp:nvSpPr>
      <dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="1270000"/></a:xfrm><a:prstGeom prst="rect"/></dsp:spPr>
      <dsp:txBody><a:bodyPr/><a:p><a:r><a:t>InsetText</a:t></a:r></a:p></dsp:txBody>
      <dsp:txXfrm><a:off x="127000" y="254000"/><a:ext cx="762000" cy="762000"/></dsp:txXfrm>
    </dsp:sp>
    <dsp:sp modelId="s2">
      <dsp:nvSpPr><dsp:cNvPr id="11" name="SARotated"/><dsp:cNvSpPr/></dsp:nvSpPr>
      <dsp:spPr><a:xfrm><a:off x="1270000" y="0"/><a:ext cx="1270000" cy="1270000"/></a:xfrm><a:prstGeom prst="rect"/></dsp:spPr>
      <dsp:txBody><a:bodyPr/><a:p><a:r><a:t>DetachedText</a:t></a:r></a:p></dsp:txBody>
      <dsp:txXfrm rot="5400000"><a:off x="1270000" y="0"/><a:ext cx="1270000" cy="635000"/></dsp:txXfrm>
    </dsp:sp>
  </dsp:spTree>
</dsp:drawing>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram">
  <p:cSld><p:spTree>
    <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>
    <p:sp>
      <p:nvSpPr><p:cNvPr id="2" name="CustBox"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
      <p:spPr>
        <a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="1270000"/></a:xfrm>
        <a:custGeom>
          <a:gdLst><a:gd name="g1" fmla="+- wd16 0 ssd3"/></a:gdLst>
          <a:pathLst>
            <a:path w="1270000" h="1270000" fill="none" stroke="1"><a:moveTo><a:pt x="0" y="0"/></a:moveTo><a:lnTo><a:pt x="g1" y="hd16"/></a:lnTo><a:close/></a:path>
            <a:path w="1270000" h="1270000" fill="darken" stroke="0"><a:moveTo><a:pt x="0" y="0"/></a:moveTo><a:lnTo><a:pt x="ssd5" y="ssd10"/></a:lnTo><a:close/></a:path>
          </a:pathLst>
        </a:custGeom>
        <a:solidFill><a:scrgbClr r="21586" g="50000" b="0"/></a:solidFill>
        <a:ln w="12700"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln>
      </p:spPr>
      <p:txBody><a:bodyPr/><a:p><a:r><a:t>TopDefault</a:t></a:r></a:p></p:txBody>
    </p:sp>
    <p:grpSp>
      <p:nvGrpSpPr><p:cNvPr id="3" name="Grp"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr>
        <a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="1270000"/><a:chOff x="0" y="0"/><a:chExt cx="1270000" cy="1270000"/></a:xfrm>
        <a:effectLst><a:outerShdw blurRad="63500" dist="38100" dir="2700000"><a:srgbClr val="112233"/></a:outerShdw></a:effectLst>
      </p:grpSpPr>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="4" name="InGrp"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="635000" cy="635000"/></a:xfrm><a:prstGeom prst="rect"/></p:spPr>
      </p:sp>
    </p:grpSp>
    <p:graphicFrame>
      <p:nvGraphicFramePr><p:cNvPr id="5" name="SAFrame"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>
      <p:xfrm><a:off x="0" y="1270000"/><a:ext cx="2540000" cy="1270000"/></p:xfrm>
      <a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/diagram"><dgm:relIds r:dm="rId8"/></a:graphicData></a:graphic>
    </p:graphicFrame>
  </p:spTree></p:cSld>
</p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId8" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData" Target="../diagrams/smartData.xml"/>
  <Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramDrawing" Target="../diagrams/customDraw.xml"/>
</Relationships>`,
	})

	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes loop3 failed: %v", err)
	}
	sl := deck.Slides[0]
	if sl.LayoutType != "twoColTx" {
		t.Fatalf("LayoutType = %q, want twoColTx", sl.LayoutType)
	}
	if sl.ShowMasterPhAnim == nil || *sl.ShowMasterPhAnim {
		t.Fatalf("ShowMasterPhAnim = %v, want false", sl.ShowMasterPhAnim)
	}
	// Element 0: CustBox -> scrgbClr gamma (#80BC00), default VertAlign="top", SVGSubPaths len=2
	el0 := sl.Elements[0]
	if el0.Fill == nil || el0.Fill.Color != "#80BC00" {
		t.Fatalf("scrgbClr gamma fill = %+v, want #80BC00", el0.Fill)
	}
	if el0.Text == nil || el0.Text.VertAlign != "top" {
		t.Fatalf("default bodyPr VertAlign = %+v, want top", el0.Text)
	}
	if len(el0.SVGSubPaths) != 2 || el0.SVGSubPaths[0].FillMode != "none" || !el0.SVGSubPaths[0].Stroke || el0.SVGSubPaths[1].FillMode != "darken" || el0.SVGSubPaths[1].Stroke {
		t.Fatalf("custGeom SVGSubPaths unexpected: %+v", el0.SVGSubPaths)
	}
	// Element 1: Group child inherits grpSpPr effectLst shadow (#112233)
	if sl.Elements[1].Shadow == nil || sl.Elements[1].Shadow.Color != "#112233" {
		t.Fatalf("group effectLst shadow not propagated: %+v", sl.Elements[1].Shadow)
	}
	// SmartArt elements loaded via dataModelExt/@relId (customDraw.xml) + dsp:txXfrm:
	var foundInset, foundDetached bool
	for _, el := range sl.Elements {
		if el.Name == "SAInset" && el.Text != nil && el.Text.MarginLeftPt > 15 {
			foundInset = true
		}
		if el.Name == "SARotated" && el.Text != nil && el.Fill == nil && el.Stroke == nil && el.RotationDeg == 90 {
			foundDetached = true
		}
	}
	if !foundInset || !foundDetached {
		t.Fatalf("SmartArt dataModelExt / txXfrm assertions failed: foundInset=%v foundDetached=%v elems=%+v", foundInset, foundDetached, sl.Elements)
	}
}

func TestDeckParityLoop4_Scene3DShearTextGapsAndStrokes(t *testing.T) {
	raw := buildTestDeckZIP(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/contenttypes">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="png" ContentType="image/png"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
  <p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst>
  <p:sldSz cx="9144000" cy="5143500"/>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Loop4">
  <a:themeElements>
    <a:clrScheme name="Loop4">
      <a:dk1><a:srgbClr val="111111"/></a:dk1>
      <a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
      <a:dk2><a:srgbClr val="222222"/></a:dk2>
      <a:lt2><a:srgbClr val="EEEEEE"/></a:lt2>
      <a:accent1><a:srgbClr val="1D4ED8"/></a:accent1>
      <a:accent2><a:srgbClr val="DC2626"/></a:accent2>
      <a:accent3><a:srgbClr val="16A34A"/></a:accent3>
      <a:accent4><a:srgbClr val="D97706"/></a:accent4>
      <a:accent5><a:srgbClr val="7C3AED"/></a:accent5>
      <a:accent6><a:srgbClr val="0891B2"/></a:accent6>
      <a:hlink><a:srgbClr val="0563C1"/></a:hlink>
      <a:folHlink><a:srgbClr val="954F72"/></a:folHlink>
    </a:clrScheme>
    <a:fontScheme name="Std">
      <a:majorFont><a:latin typeface="Calibri"/><a:ea typeface="MS Gothic"/><a:cs typeface="Arial"/><a:font script="Hans" typeface="SimSun"/></a:majorFont>
      <a:minorFont><a:latin typeface="Calibri"/><a:ea typeface="Yu Mincho"/><a:cs typeface="Tahoma"/><a:font script="Arab" typeface="Tahoma"/></a:minorFont>
    </a:fontScheme>
    <a:fmtScheme name="Std"><a:fillStyleLst/><a:lnStyleLst/><a:effectStyleLst/><a:bgFillStyleLst/></a:fmtScheme>
  </a:themeElements>
</a:theme>`,
		"ppt/slideMasters/slideMaster1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
  <p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
  <p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>
</p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>
</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
</p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`,
		"ppt/media/bullet1.png": "FAKEPNG",
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/bullet1.png"/>
  <Relationship Id="rIdExt" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com" TargetMode="External"/>
</Relationships>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math">
  <p:cSld><p:spTree>
    <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>
    <p:grpSp>
      <p:nvGrpSpPr><p:cNvPr id="2" name="ShearGroup"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr>
        <a:xfrm>
          <a:off x="0" y="0"/><a:ext cx="2540000" cy="635000"/>
          <a:chOff x="0" y="0"/><a:chExt cx="1270000" cy="1270000"/>
        </a:xfrm>
      </p:grpSpPr>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="3" name="RotatedInNonUniformGroup"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr>
          <a:xfrm rot="2700000"><a:off x="0" y="0"/><a:ext cx="635000" cy="635000"/></a:xfrm>
          <a:prstGeom prst="rect"/>
        </p:spPr>
      </p:sp>
    </p:grpSp>
    <p:sp>
      <p:nvSpPr><p:cNvPr id="4" name="Scene3DTextShape"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>
      <p:spPr>
        <a:xfrm><a:off x="1270000" y="1270000"/><a:ext cx="2540000" cy="1270000"/></a:xfrm>
        <a:prstGeom prst="rect"/>
        <a:scene3d><a:camera prst="isometricLeftDown"><a:rot lat="1200000" lon="1800000" rev="0"/></a:camera></a:scene3d>
        <a:ln w="38100" cmpd="dbl" cap="rnd" algn="in">
          <a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="FF0000"/></a:gs><a:gs pos="100000"><a:srgbClr val="0000FF"/></a:gs></a:gsLst></a:gradFill>
          <a:custDash><a:ds d="300000" sp="150000"/></a:custDash>
          <a:tailEnd type="triangle" w="lg" len="sm"/>
        </a:ln>
      </p:spPr>
      <p:txBody>
        <a:bodyPr vert="vert" rot="5400000" numCol="2" spcCol="127000" rtlCol="1">
          <a:normAutofit lnSpcReduction="15000"/>
        </a:bodyPr>
        <a:p>
          <a:pPr marR="190500" defTabSz="457200" rtl="1">
            <a:buBlip><a:blip r:embed="rId2"/></a:buBlip>
            <a:tabLst><a:tab pos="914400" algn="ctr"/></a:tabLst>
          </a:pPr>
          <a:r>
            <a:rPr lang="en-US">
              <a:ea typeface="+mj-ea"/><a:cs typeface="+mn-cs"/>
              <a:hlinkClick r:id="rIdExt"/>
            </a:rPr>
            <a:t>LinkText</a:t>
          </a:r>
          <a:r><a:rPr><a:sym typeface="Symbol"/></a:rPr><a:t>` + "\uF041" + `</a:t></a:r>
          <a:fld type="datetime2"><a:rPr lang="en-US"/><a:t/></a:fld>
          <a14:m><m:oMathPara><m:oMath><m:r><m:t>x+y</m:t></m:r><m:f><m:num><m:r><m:t>=z</m:t></m:r></m:num><m:den><m:r><m:t>2</m:t></m:r></m:den></m:f></m:oMath></m:oMathPara></a14:m>
        </a:p>
      </p:txBody>
    </p:sp>
    <p:sp>
      <p:nvSpPr><p:cNvPr id="5" name="PlainTxBox"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>
      <p:spPr><a:xfrm><a:off x="0" y="2540000"/><a:ext cx="1270000" cy="635000"/></a:xfrm><a:prstGeom prst="rect"/></p:spPr>
      <p:txBody><a:bodyPr/><a:p><a:r><a:t>ShapeFit</a:t></a:r></a:p></a:txBody>
    </p:sp>
  </p:spTree></p:cSld>
</p:sld>`,
	})
	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes loop4 failed: %v", err)
	}
	if deck.Theme.MajorFontEA != "MS Gothic" || deck.Theme.MinorFontCS != "Tahoma" || deck.Theme.MajorScriptFonts["Hans"] != "SimSun" {
		t.Fatalf("Theme script fonts unexpected: %+v", deck.Theme)
	}
	sl := deck.Slides[0]
	if len(sl.Elements) < 3 {
		t.Fatalf("expected 3 elements, got %d", len(sl.Elements))
	}
	// DECK-H4c sheared child in non-uniform group -> baked path, RotationDeg=0
	shearEl := sl.Elements[0]
	if shearEl.RotationDeg != 0 || shearEl.Width <= shearEl.Height || !strings.Contains(shearEl.SVGPath, "L") {
		t.Fatalf("expected baked sheared SVGPath with RotationDeg=0 and wider bbox, got w=%.2f h=%.2f rot=%.2f path=%q",
			shearEl.Width, shearEl.Height, shearEl.RotationDeg, shearEl.SVGPath)
	}
	// DECK-H4c scene3d + DECK-H5a strokes + DECK-H6 text gaps
	s3d := sl.Elements[1]
	if s3d.RotationDeg != 0 || s3d.Stroke == nil || s3d.Stroke.Compound != "dbl" || s3d.Stroke.Cap != "rnd" ||
		s3d.Stroke.Align != "in" || s3d.Stroke.Gradient == nil || len(s3d.Stroke.Gradient.Stops) != 2 ||
		len(s3d.Stroke.CustomDash) != 2 || s3d.Stroke.TailArrowW != "lg" || s3d.Stroke.TailArrowLen != "sm" {
		t.Fatalf("scene3d/stroke parity mismatch: rot=%.2f stroke=%+v", s3d.RotationDeg, s3d.Stroke)
	}
	tb := s3d.Text
	if tb == nil || tb.VertDir != "vert" || tb.TextRotDeg != 90 || tb.NumCol != 2 || tb.ColSpacingPt != 10 || !tb.RTLCol || tb.LnSpcReduction != 0.15 {
		t.Fatalf("bodyPr parity mismatch: %+v", tb)
	}
	p0 := tb.Paragraphs[0]
	if p0.BulletType != "picture" || p0.BulletAssetPath != "ppt/media/bullet1.png" || p0.MarginRightPt != 15 ||
		p0.DefaultTabPt != 36 || !p0.RTL || len(p0.Tabs) != 1 || p0.Tabs[0].PosPt != 72 || p0.Tabs[0].Align != "ctr" {
		t.Fatalf("paragraph gaps mismatch: %+v", p0)
	}
	if len(p0.Runs) < 4 {
		t.Fatalf("expected >= 4 runs (link, sym, datetime2, math), got %+v", p0.Runs)
	}
	r0 := p0.Runs[0]
	if r0.FontEA != "MS Gothic" || r0.FontCS != "Tahoma" || r0.Color != "#0563C1" || !r0.Underline {
		t.Fatalf("run0 script fonts / hlink default mismatch: %+v", r0)
	}
	if p0.Runs[1].FontSym != "Symbol" || p0.Runs[1].Text != "Α" {
		t.Fatalf("Symbol PUA run mismatch: %+v", p0.Runs[1])
	}
	if p0.Runs[2].FieldType != "datetime2" || p0.Runs[2].Text == "" {
		t.Fatalf("datetime2 field not formatted: %+v", p0.Runs[2])
	}
	if !strings.Contains(p0.Runs[3].Text, "x+y=z") {
		t.Fatalf("a14:m OMML math text missing: %+v", p0.Runs[3])
	}
	if sl.Elements[2].Text == nil || sl.Elements[2].Text.AutoFit != "shape" {
		t.Fatalf("expected txBox=1 default AutoFit='shape', got %+v", sl.Elements[2].Text)
	}
	dto := deck.ToRenderDTO("/assets", "")
	if dto.Slides[0].Elements[1].Text.Paragraphs[0].BulletAssetURL != "/assets/ppt/media/bullet1.png" {
		t.Fatalf("BulletAssetURL not resolved in DTO: %+v", dto.Slides[0].Elements[1].Text.Paragraphs[0])
	}
	if htmlOut := deck.RenderSlideHTML(0, RenderOptions{}); !strings.Contains(htmlOut, `dir="rtl"`) || !strings.Contains(htmlOut, "x+y=z2") {
		t.Fatalf("RenderSlideHTML missing dir=rtl or math text: %s", htmlOut)
	}
	if svgCover := string(deck.RenderCoverSVGWithMeta("PPTX", "Loop 4", "")); !strings.Contains(svgCover, `stroke-linecap="round"`) || !strings.Contains(svgCover, `stroke-dasharray=`) {
		t.Fatalf("RenderCoverSVGWithMeta missing cap/custDash attributes: %s", svgCover)
	}
}

func TestDeckParityLoop5_FillsEffectsPatternAnd3D(t *testing.T) {
	if len(drawingMLPatternTiles) != 54 {
		t.Fatalf("expected 54 DrawingML pattern presets, got %d", len(drawingMLPatternTiles))
	}
	// Build a valid 2x2 red/white PNG in-memory for blipFill recolor/tile tests.
	var pngBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	img.SetNRGBA(1, 0, color.NRGBA{255, 255, 255, 255})
	img.SetNRGBA(0, 1, color.NRGBA{0, 0, 255, 255})
	img.SetNRGBA(1, 1, color.NRGBA{0, 255, 0, 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	raw := buildTestDeckZIP(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="png" ContentType="image/png"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst>
  <p:sldSz cx="12192000" cy="6858000"/>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
  <Relationship Id="rTheme1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Loop5Theme">
  <a:themeElements>
    <a:clrScheme name="C1">
      <a:dk1><a:srgbClr val="111111"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
      <a:dk2><a:srgbClr val="222222"/></a:dk2><a:lt2><a:srgbClr val="EEEEEE"/></a:lt2>
      <a:accent1><a:srgbClr val="2563EB"/></a:accent1><a:accent2><a:srgbClr val="DC2626"/></a:accent2>
      <a:accent3><a:srgbClr val="16A34A"/></a:accent3><a:accent4><a:srgbClr val="9333EA"/></a:accent4>
      <a:accent5><a:srgbClr val="EA580C"/></a:accent5><a:accent6><a:srgbClr val="0891B2"/></a:accent6>
      <a:hlink><a:srgbClr val="0563C1"/></a:hlink><a:folHlink><a:srgbClr val="954F72"/></a:folHlink>
    </a:clrScheme>
    <a:fontScheme name="F1"><a:majorFont><a:latin typeface="Arial"/></a:majorFont><a:minorFont><a:latin typeface="Arial"/></a:minorFont></a:fontScheme>
    <a:fmtScheme name="Fmt">
      <a:fillStyleLst>
        <a:solidFill><a:schemeClr val="phClr"/></a:solidFill>
        <a:gradFill rotWithShape="1">
          <a:gsLst>
            <a:gs pos="0"><a:schemeClr val="phClr"><a:tint val="50000"/></a:schemeClr></a:gs>
            <a:gs pos="100000"><a:schemeClr val="phClr"><a:shade val="50000"/></a:schemeClr></a:gs>
          </a:gsLst>
          <a:lin ang="5400000" scaled="0"/>
        </a:gradFill>
      </a:fillStyleLst>
      <a:lnStyleLst><a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst>
      <a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>
      <a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst>
    </a:fmtScheme>
  </a:themeElements>
</a:theme>`,
		"ppt/slides/_rels/slide1.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/tile1.png"/>
</Relationships>`,
		"ppt/media/tile1.png": pngBuf.String(),
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr/>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="2" name="PatternGlow"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr>
          <a:xfrm><a:off x="0" y="0"/><a:ext cx="1828800" cy="1828800"/></a:xfrm>
          <a:prstGeom prst="rect"/>
          <a:pattFill prst="diagCross"><a:fgClr><a:srgbClr val="AA1122"/></a:fgClr><a:bgClr><a:srgbClr val="FFEECC"/></a:bgClr></a:pattFill>
          <a:effectLst>
            <a:glow rad="76200"><a:srgbClr val="FF9900"><a:alpha val="60000"/></a:srgbClr></a:glow>
            <a:softEdge rad="25400"/>
            <a:reflection blurRad="12700" stA="50000" endA="0" dist="25400" sy="-100000"/>
          </a:effectLst>
          <a:sp3d extrusionH="76200" contourW="12700" prstMaterial="plastic">
            <a:bevelT prst="circle" w="38100" h="38100"/>
            <a:extrusionClr><a:srgbClr val="1E293B"/></a:extrusionClr>
            <a:contourClr><a:srgbClr val="64748B"/></a:contourClr>
          </a:sp3d>
        </p:spPr>
      </p:sp>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="3" name="RadialRectFillRef"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr>
          <a:xfrm><a:off x="2000000" y="0"/><a:ext cx="1828800" cy="1828800"/></a:xfrm>
          <a:prstGeom prst="ellipse"/>
          <a:gradFill flip="xy"><a:path path="rect"><a:fillToRect l="25000" t="25000" r="25000" b="25000"/></a:path><a:tileRect l="10000" t="0" r="10000" b="0"/></a:gradFill>
        </p:spPr>
        <p:style><a:fillRef idx="2"><a:schemeClr val="accent1"/></a:fillRef><a:lnRef idx="0"><a:schemeClr val="accent1"/></a:lnRef><a:effectRef idx="0"><a:schemeClr val="accent1"/></a:effectRef><a:fontRef idx="minor"><a:schemeClr val="tx1"/></a:fontRef></p:style>
      </p:sp>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="4" name="BlipTileRecolor"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr>
          <a:xfrm><a:off x="4000000" y="0"/><a:ext cx="1828800" cy="1828800"/></a:xfrm>
          <a:prstGeom prst="rect"/>
          <a:blipFill>
            <a:blip r:embed="rImg1">
              <a:alphaModFix amt="75000"/>
              <a:grayscl/>
              <a:clrChange><a:clrFrom><a:srgbClr val="FF0000"/></a:clrFrom><a:clrTo><a:srgbClr val="00FF00"/></a:clrTo></a:clrChange>
            </a:blip>
            <a:srcRect l="10000" t="10000" r="10000" b="10000"/>
            <a:tile tx="63500" ty="63500" sx="200000" sy="200000" flip="xy" algn="ctr"/>
          </a:blipFill>
        </p:spPr>
      </p:sp>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="5" name="BlipDefaultTile"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr>
          <a:xfrm><a:off x="6000000" y="0"/><a:ext cx="914400" cy="914400"/></a:xfrm>
          <a:prstGeom prst="rect"/>
          <a:blipFill><a:blip r:embed="rImg1"/></a:blipFill>
        </p:spPr>
      </p:sp>
    </p:spTree>
  </p:cSld>
</p:sld>`,
	})

	deck, err := ParsePPTXBytes(raw)
	if err != nil {
		t.Fatalf("ParsePPTXBytes loop5 failed: %v", err)
	}
	els := deck.Slides[0].Elements
	if len(els) != 4 {
		t.Fatalf("expected 4 shapes, got %d", len(els))
	}
	// 1. Pattern + Glow/SoftEdge/Reflection + Shape3D
	s1 := els[0]
	if s1.Fill == nil || s1.Fill.Kind != "pattern" || s1.Fill.PatternPreset != "diagCross" || s1.Fill.PatternBgColor != "#FFEECC" {
		t.Fatalf("pattFill mismatch: %+v", s1.Fill)
	}
	if s1.Effects == nil || s1.Effects.Glow == nil || s1.Effects.SoftEdge == nil || s1.Effects.Reflection == nil {
		t.Fatalf("effects mismatch: %+v", s1.Effects)
	}
	if s1.Shape3D == nil || s1.Shape3D.BevelTopType != "circle" || s1.Shape3D.ExtrusionColor != "#1E293B" || s1.Shape3D.ExtrusionHPt <= 0 {
		t.Fatalf("sp3d mismatch: %+v", s1.Shape3D)
	}
	// 2. Radial rect gradFill inheriting fillRef stops
	s2 := els[1]
	if s2.Fill == nil || s2.Fill.Kind != "radial" || s2.Fill.GradPath != "rect" || s2.Fill.FillToRect == nil || s2.Fill.TileRect == nil || s2.Fill.GradFlip != "xy" || len(s2.Fill.Stops) != 2 {
		t.Fatalf("gradFill path/fillRef inheritance mismatch: %+v", s2.Fill)
	}
	// 3. blipFill explicit tile & recolor
	s3 := els[2]
	if s3.Fill == nil || !s3.Fill.Tile || s3.Fill.TileSpec == nil || s3.Fill.TileSpec.Sx != 2 || s3.Fill.TileSpec.Flip != "xy" || s3.Fill.SrcRect == nil || s3.Fill.BlipEffects == nil || !s3.Fill.BlipEffects.Grayscale || s3.Fill.BlipEffects.ClrChangeFrom != "#FF0000" {
		t.Fatalf("blipFill tile/recolor mismatch: %+v", s3.Fill)
	}
	// 4. blipFill default tile when neither stretch nor tile
	s4 := els[3]
	if s4.Fill == nil || !s4.Fill.Tile || s4.Fill.TileSpec == nil || s4.Fill.TileSpec.Sx != 1 {
		t.Fatalf("blipFill default tile mismatch: %+v", s4.Fill)
	}
	svg := string(deck.RenderCoverSVGWithMeta("PPTX", "Loop 5", ""))
	if !strings.Contains(svg, `<pattern id="`) || !strings.Contains(svg, `width="6" height="6"`) || !strings.Contains(svg, `<filter id="`) || !strings.Contains(svg, `data:image/png;base64,`) {
		t.Fatalf("RenderCoverSVGWithMeta missing pattern/filter/raster-gradient/tile SVG: %s", svg)
	}
}

func TestDeckParityBatch_H2bH3bM1M2M3(t *testing.T) {
	// 1. DECK-H2b: ECMA-376 preset geometries & avLst adjustments
	rectSVG := PresetGeomSVGPath("rect", 120, 80, nil)
	newPresets := []string{
		"lineInv", "nonIsoscelesTrapezoid", "decagon", "dodecagon", "diagStripe",
		"cornerTabs", "squareTabs", "plaqueTabs", "gear6", "gear9", "funnel",
		"chartX", "chartStar", "chartPlus",
		"star7", "star10", "star12",
		"bentArrow", "uturnArrow", "leftUpArrow", "bentUpArrow", "stripedRightArrow", "swooshArrow",
		"curvedRightArrow", "curvedLeftArrow", "curvedUpArrow", "curvedDownArrow",
		"circularArrow", "leftCircularArrow", "leftRightCircularArrow",
		"ribbon", "ribbon2", "ellipseRibbon", "ellipseRibbon2", "leftRightRibbon",
		"verticalScroll", "horizontalScroll",
		"flowChartAlternateProcess", "flowChartMultidocument", "flowChartManualInput",
		"flowChartManualOperation", "flowChartOffpageConnector", "flowChartPunchedCard",
		"flowChartPunchedTape", "flowChartCollate", "flowChartSort", "flowChartExtract",
		"flowChartMerge", "flowChartOnlineStorage", "flowChartOfflineStorage",
		"flowChartMagneticTape", "flowChartMagneticDisk", "flowChartMagneticDrum", "flowChartDisplay",
		"cloudCallout", "callout1", "callout2", "callout3",
		"accentCallout1", "accentCallout2", "accentCallout3",
		"borderCallout1", "borderCallout2", "borderCallout3",
		"accentBorderCallout1", "accentBorderCallout2", "accentBorderCallout3",
		"actionButtonBackPrevious", "actionButtonForwardNext", "actionButtonBeginning",
		"actionButtonEnd", "actionButtonHome", "actionButtonInformation",
		"actionButtonReturn", "actionButtonMovie", "actionButtonDocument",
		"actionButtonSound", "actionButtonHelp", "actionButtonBlank",
	}
	for _, p := range newPresets {
		d := PresetGeomSVGPath(p, 120, 80, nil)
		if !strings.HasPrefix(d, "M ") {
			t.Fatalf("preset %s invalid SVG path: %q", p, d)
		}
		if p != "actionButtonBlank" && p != "flowChartProcess" && d == rectSVG {
			t.Fatalf("preset %s fell back to plain rect unexpectedly: %q", p, d)
		}
	}
	// Verify avLst changes output on updated presets & edge case clamping
	if PresetGeomSVGPath("bevel", 100, 100, map[string]float64{"adj": 5000}) == PresetGeomSVGPath("bevel", 100, 100, map[string]float64{"adj": 30000}) {
		t.Fatalf("bevel did not honor avLst adj")
	}
	if PresetGeomSVGPath("mathPlus", 100, 100, nil) == PresetGeomSVGPath("mathMultiply", 100, 100, nil) {
		t.Fatalf("mathMultiply should differ geometrically from mathPlus")
	}
	if d := PresetGeomSVGPath("bentConnector4", -5, -10, map[string]float64{"adj1": 25000, "adj2": 75000}); !strings.HasPrefix(d, "M ") {
		t.Fatalf("bentConnector4 invalid on non-positive box: %q", d)
	}

	// 2. DECK-H3b + DECK-M3: WMF/EMF/EMZ/WMZ/PICT MIME, p:oleObj + VML fallback, and ChartEx (cx:chartSpace)
	if MediaTypeForExt("a.emf") != "image/x-emf" || MediaTypeForExt("b.emz") != "image/x-emf" ||
		MediaTypeForExt("c.wmf") != "image/x-wmf" || MediaTypeForExt("d.wmz") != "image/x-wmf" ||
		MediaTypeForExt("e.pict") != "image/x-pict" {
		t.Fatalf("unexpected metafile MIME types")
	}
	var wmzBuf bytes.Buffer
	wmfRaw := []byte{0xD7, 0xCD, 0xC6, 0x9A, 0x00, 0x00, 0x01, 0x02}
	gz := gzip.NewWriter(&wmzBuf)
	_, _ = gz.Write(wmfRaw)
	_ = gz.Close()

	var pptxBuf bytes.Buffer
	zw := zip.NewWriter(&pptxBuf)
	addZip := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		_, _ = w.Write([]byte(content))
	}
	addZip("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="wmz" ContentType="image/x-wmf"/><Default Extension="emz" ContentType="image/x-emf"/></Types>`)
	addZip("_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`)
	addZip("ppt/presentation.xml", `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldSz cx="9144000" cy="5143500"/><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`)
	addZip("ppt/_rels/presentation.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`)
	addZip("ppt/slides/_rels/slide1.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rVml" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing1.vml"/><Relationship Id="rChartEx1" Type="http://schemas.microsoft.com/office/2014/relationships/chartEx" Target="../charts/chartEx1.xml"/><Relationship Id="rBadEmz" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/corrupt.emz"/></Relationships>`)
	addZip("ppt/drawings/vmlDrawing1.vml", `<xml xmlns:v="urn:schemas-microsoft-com:vml" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><v:shape id="_x0000_s1025"><v:imagedata r:id="rImg1"/></v:shape></xml>`)
	addZip("ppt/drawings/_rels/vmlDrawing1.vml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.wmz"/></Relationships>`)
	addZip("ppt/media/image1.wmz", wmzBuf.String())
	addZip("ppt/media/corrupt.emz", "NOT_A_GZIP_STREAM")
	addZip("ppt/charts/chartEx1.xml", `<cx:chartSpace xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chartData><cx:data id="0"><cx:strDim type="cat"><cx:lvl><cx:pt idx="0">Alpha</cx:pt><cx:pt idx="1">Beta</cx:pt></cx:lvl></cx:strDim><cx:numDim type="val"><cx:lvl><cx:pt idx="0">100</cx:pt><cx:pt idx="1">65</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart><cx:title><cx:tx><cx:rich><cx:p><cx:r><cx:t>Conversion Funnel</cx:t></cx:r></cx:p></cx:rich></cx:tx></cx:title><cx:legend pos="b"/><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="funnel"><cx:tx><cx:v>Stage Count</cx:v></cx:tx><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`)
	addZip("ppt/slides/slide1.xml", `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex"><p:cSld><p:spTree><p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="OLE Frame"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="1270000"/></p:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/presentationml/2006/ole"><p:oleObj spid="_x0000_s1025" name="Spreadsheet"/></a:graphicData></a:graphic></p:graphicFrame><p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="3" name="OLE Pic Frame"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="1270000" y="0"/><a:ext cx="1270000" cy="1270000"/></p:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/presentationml/2006/ole"><p:oleObj spid="_x0000_s999" name="InlineOle"><p:pic><p:blipFill><a:blip r:embed="rBadEmz"/></p:blipFill></p:pic></p:oleObj></a:graphicData></a:graphic></p:graphicFrame><mc:AlternateContent><mc:Choice Requires="cx"><p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Funnel Chart"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="2540000" y="0"/><a:ext cx="3810000" cy="2540000"/></p:xfrm><a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chart r:id="rChartEx1"/></a:graphicData></a:graphic></p:graphicFrame></mc:Choice></mc:AlternateContent></p:spTree></p:cSld></p:sld>`)
	_ = zw.Close()

	deck, err := ParsePPTXBytes(pptxBuf.Bytes())
	if err != nil {
		t.Fatalf("ParsePPTXBytes failed: %v", err)
	}
	if len(deck.Slides) != 1 || len(deck.Slides[0].Elements) != 3 {
		t.Fatalf("expected 3 slide elements, got %+v", deck.Slides)
	}
	ole1 := deck.Slides[0].Elements[0]
	if ole1.Kind != ElementPicture || ole1.AssetPath != "ppt/media/image1.wmz" {
		t.Fatalf("expected VML OLE fallback picture, got %+v", ole1)
	}
	wmzAsset, ok := deck.FindAsset("ppt/media/image1.wmz")
	if !ok || !bytes.Equal(wmzAsset.Data, wmfRaw) {
		t.Fatalf("expected decompressed .wmz asset matching raw WMF, got ok=%v len=%d", ok, len(wmzAsset.Data))
	}
	ole2 := deck.Slides[0].Elements[1]
	if ole2.Kind != ElementPicture || ole2.AssetPath != "ppt/media/corrupt.emz" {
		t.Fatalf("expected inline OLE p:pic fallback, got %+v", ole2)
	}
	chEl := deck.Slides[0].Elements[2]
	if chEl.Kind != ElementChart || chEl.Chart == nil || chEl.Chart.ChartType != "funnel" || chEl.Chart.Title != "Conversion Funnel" || !chEl.Chart.ShowLegend || len(chEl.Chart.Categories) != 2 || len(chEl.Chart.Series) != 1 || chEl.Chart.Series[0].Values[1] != 65 {
		t.Fatalf("ChartEx funnel mismatch: %+v", chEl.Chart)
	}
	if svg := string(deck.RenderCoverSVGWithMeta("PPTX", "Funnel", "")); !strings.Contains(svg, "<svg") {
		t.Fatalf("cover render failed on ChartEx funnel")
	}
	// Verify additional ChartEx layouts (waterfall subtotals, pareto binning, boxWhisker quartileMethod, treemap multi-level, invalid/empty)
	if ch := parseChartExXML([]byte(`<cx:chartSpace><cx:chartData><cx:data id="0"><cx:strDim type="cat"><cx:lvl><cx:pt idx="0">L1</cx:pt><cx:pt idx="1">L2</cx:pt></cx:lvl><cx:lvl><cx:pt idx="0">Parent</cx:pt><cx:pt idx="1">Parent</cx:pt></cx:lvl></cx:strDim><cx:numDim type="size"><cx:lvl><cx:pt idx="0">10</cx:pt><cx:pt idx="1">20</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="treemap"><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`)); ch == nil || ch.ChartType != "treemap" || len(ch.CategoryLevels) != 1 || ch.Series[0].Values[1] != 20 {
		t.Fatalf("ChartEx treemap mismatch: %+v", ch)
	}
	if ch := parseChartExXML([]byte(`<cx:chartSpace><cx:chartData><cx:data id="0"><cx:numDim type="val"><cx:lvl><cx:pt idx="0">5</cx:pt><cx:pt idx="1">15</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="waterfall"><cx:layoutPr><cx:subtotals><cx:idx val="1"/></cx:subtotals></cx:layoutPr><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`)); ch == nil || ch.ChartType != "waterfall" || len(ch.Subtotals) != 1 || ch.Subtotals[0] != 1 {
		t.Fatalf("ChartEx waterfall mismatch: %+v", ch)
	}
	if ch := parseChartExXML([]byte(`<cx:chartSpace><cx:chartData><cx:data id="0"><cx:numDim type="val"><cx:lvl><cx:pt idx="0">4</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="clusteredColumn"><cx:layoutPr><cx:binning><cx:binCount val="5"/><cx:binSize val="2.5"/></cx:binning></cx:layoutPr><cx:dataId val="0"/></cx:series><cx:series layoutId="paretoLine"><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`)); ch == nil || ch.ChartType != "pareto" || ch.BinCount != 5 || ch.BinSize != 2.5 {
		t.Fatalf("ChartEx pareto mismatch: %+v", ch)
	}
	if ch := parseChartExXML([]byte(`<cx:chartSpace><cx:chartData><cx:data id="0"><cx:numDim type="val"><cx:lvl><cx:pt idx="0">9</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="boxWhisker"><cx:layoutPr><cx:statistics quartileMethod="inclusive"/></cx:layoutPr><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`)); ch == nil || ch.ChartType != "boxWhisker" || !ch.InclusiveQuartiles {
		t.Fatalf("ChartEx boxWhisker mismatch: %+v", ch)
	}
	if parseChartExXML([]byte(`<cx:chartSpace/>`)) != nil {
		t.Fatalf("expected nil on malformed/empty chartEx")
	}

	// 3. DECK-M1: PPT binary EMF/WMF/PICT BLIP, TextRulerAtom + StyleTextProp9Atom, pVertices/pSegmentInfo freeform, and PPT95
	var zBuf bytes.Buffer
	zwBlip := zlib.NewWriter(&zBuf)
	_, _ = zwBlip.Write([]byte("WMF_RAW_DATA"))
	_ = zwBlip.Close()
	wmfBlip := make([]byte, 16+34)
	binary.LittleEndian.PutUint32(wmfBlip[16:20], 12)
	wmfBlip[16+32] = 0 // compressed
	wmfBlip = append(wmfBlip, zBuf.Bytes()...)
	if ext, rawOut := extractBlipImage(0xF01B, 0x216, wmfBlip); ext != "wmf" || string(rawOut) != "WMF_RAW_DATA" {
		t.Fatalf("extractBlipImage WMF failed: ext=%q raw=%q", ext, string(rawOut))
	}
	emfBlip := make([]byte, 32+34) // 2 UIDs for instance 0x3D5
	binary.LittleEndian.PutUint32(emfBlip[32:36], 6)
	emfBlip[32+32] = 0xFE // uncompressed
	emfBlip = append(emfBlip, []byte("EMFRAW")...)
	if ext, rawOut := extractBlipImage(0xF01A, 0x3D5, emfBlip); ext != "emf" || string(rawOut) != "EMFRAW" {
		t.Fatalf("extractBlipImage uncompressed 2-UID EMF failed: ext=%q raw=%q", ext, string(rawOut))
	}
	if ext, _ := extractBlipImage(0xF01C, 0x542, append(make([]byte, 50), []byte("BAD_ZLIB")...)); ext != "" {
		t.Fatalf("expected corrupt zlib PICT BLIP to fail gracefully, got %q", ext)
	}

	// TextRulerAtom (4006) + StyleTextProp9Atom (4012) + pp9rt in TextCFException
	var rulerBuf bytes.Buffer
	_ = binary.Write(&rulerBuf, binary.LittleEndian, uint32((1<<3)|(1<<8))) // lvl 0 leftMargin + indent
	_ = binary.Write(&rulerBuf, binary.LittleEndian, int16(144))            // 18pt
	_ = binary.Write(&rulerBuf, binary.LittleEndian, int16(-72))            // -9pt
	var s9Buf bytes.Buffer
	_ = binary.Write(&s9Buf, binary.LittleEndian, uint32((1<<25)|(1<<24))) // hasAuto + scheme
	_ = binary.Write(&s9Buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&s9Buf, binary.LittleEndian, uint16(1)) // alphaUcPeriod
	_ = binary.Write(&s9Buf, binary.LittleEndian, int16(3))  // startAt = 3
	_ = binary.Write(&s9Buf, binary.LittleEndian, uint32(0)) // TextCFException9
	_ = binary.Write(&s9Buf, binary.LittleEndian, uint32(0)) // TextSIException

	var stBuf bytes.Buffer
	txt := "Numbered Item"
	_ = binary.Write(&stBuf, binary.LittleEndian, uint32(len(txt)+1))
	_ = binary.Write(&stBuf, binary.LittleEndian, uint16(0)) // lvl 0
	_ = binary.Write(&stBuf, binary.LittleEndian, uint32(0)) // PF mask = 0
	_ = binary.Write(&stBuf, binary.LittleEndian, uint32(len(txt)+1))
	_ = binary.Write(&stBuf, binary.LittleEndian, uint32(0x3C00)) // masks: fHasStyle (bits 10..13)
	_ = binary.Write(&stBuf, binary.LittleEndian, uint16(0))      // fontStyle (pp9rt=0)

	tbPay := append(pptRec(0, pptRecTextHeaderAtom, []byte{1, 0, 0, 0}),
		pptRec(0, pptRecTextBytesAtom, []byte(txt))...)
	tbPay = append(tbPay, pptRec(0, pptRecStyleTextPropAtom, stBuf.Bytes())...)
	tbPay = append(tbPay, pptRec(0, pptRecStyleTextProp9Atom, s9Buf.Bytes())...)
	tbPay = append(tbPay, pptRec(0, pptRecTextRulerAtom, rulerBuf.Bytes())...)

	tb, _ := parsePPTClientTextbox(tbPay, nil, [8]string{"#FFFFFF", "#000000"}, nil, nil)
	if tb == nil || len(tb.Paragraphs) != 1 || tb.Paragraphs[0].BulletType != "auto" ||
		tb.Paragraphs[0].AutoNumType != "alphaUcPeriod" || tb.Paragraphs[0].AutoNumStart != 3 ||
		tb.Paragraphs[0].MarginLeftPt != 18 || tb.Paragraphs[0].IndentPt != -9 {
		t.Fatalf("TextRulerAtom/StyleTextProp9Atom mismatch: %+v", tb)
	}

	// Freeform shape pVertices (0x0145) + pSegmentInfo (0x0146)
	var vertsArr bytes.Buffer
	_ = binary.Write(&vertsArr, binary.LittleEndian, uint16(3))
	_ = binary.Write(&vertsArr, binary.LittleEndian, uint16(3))
	_ = binary.Write(&vertsArr, binary.LittleEndian, uint16(4))
	for _, pt := range [][2]int16{{0, 100}, {50, 0}, {100, 100}} {
		_ = binary.Write(&vertsArr, binary.LittleEndian, pt[0])
		_ = binary.Write(&vertsArr, binary.LittleEndian, pt[1])
	}
	var segsArr bytes.Buffer
	_ = binary.Write(&segsArr, binary.LittleEndian, uint16(4))
	_ = binary.Write(&segsArr, binary.LittleEndian, uint16(4))
	_ = binary.Write(&segsArr, binary.LittleEndian, uint16(2))
	for _, seg := range []uint16{0x4000, 0x0002, 0x6001, 0x8000} {
		_ = binary.Write(&segsArr, binary.LittleEndian, seg)
	}
	var fopt bytes.Buffer
	writeProp := func(id uint16, val uint32) {
		_ = binary.Write(&fopt, binary.LittleEndian, id)
		_ = binary.Write(&fopt, binary.LittleEndian, val)
	}
	writeProp(0x0142, 100) // geoRight
	writeProp(0x0143, 100) // geoBottom
	writeProp(0x8145, uint32(vertsArr.Len()))
	writeProp(0x8146, uint32(segsArr.Len()))
	fopt.Write(vertsArr.Bytes())
	fopt.Write(segsArr.Bytes())
	var spPay bytes.Buffer
	spPay.Write(pptRec(0x0002, odrawRecSp, make([]byte, 8))) // spType 0 = msosptNotPrimitive
	spPay.Write(pptRec(uint16(4<<4)|3, odrawRecOpt, fopt.Bytes()))
	ca := make([]byte, 8)
	binary.LittleEndian.PutUint16(ca[4:6], 800)
	binary.LittleEndian.PutUint16(ca[6:8], 400)
	spPay.Write(pptRec(0, odrawRecClientAnchor, ca))
	_, freeEl, fok := parseODrawSp(spPay.Bytes(), nil, nil, [8]string{}, nil, nil, false, 0, 0, 0, 0, 0, 0, 0, 0)
	if !fok || !strings.HasPrefix(freeEl.SVGPath, "M 0.00 50.00 L 50.00 0.00 L 100.00 50.00 Z") {
		t.Fatalf("unexpected OfficeArt freeform SVGPath: ok=%v path=%q", fok, freeEl.SVGPath)
	}

	// PowerPoint 95 stream (16-byte record tree)
	p95Rec := func(kind, inst uint32, body []byte) []byte {
		out := make([]byte, 16+len(body))
		binary.LittleEndian.PutUint32(out[0:4], kind)
		binary.LittleEndian.PutUint32(out[4:8], inst)
		binary.LittleEndian.PutUint32(out[8:12], uint32(len(body)))
		copy(out[16:], body)
		return out
	}
	docAtom95 := make([]byte, 36)
	binary.LittleEndian.PutUint32(docAtom95[0:4], 5760)
	binary.LittleEndian.PutUint32(docAtom95[4:8], 4320)
	geom95 := make([]byte, 24)
	geom95[0] = 2 // oval
	l95, t95, r95, b95 := int32(-1440), int32(-720), int32(1440), int32(720)
	binary.LittleEndian.PutUint32(geom95[8:12], uint32(l95))
	binary.LittleEndian.PutUint32(geom95[12:16], uint32(t95))
	binary.LittleEndian.PutUint32(geom95[16:20], uint32(r95))
	binary.LittleEndian.PutUint32(geom95[20:24], uint32(b95))
	txtAtom95 := append([]byte{0, 0, 0, 0}, []byte("Hello PPT95")...)
	shape95 := p95Rec(ppt95RecShape, 0xFFFF, append(p95Rec(ppt95RecGeometry, 0xFFFF, geom95), p95Rec(ppt95RecTextBody, 0xFFFF, p95Rec(ppt95RecTextAtom, 0xFFFF, txtAtom95))...))
	notesTxt95 := append([]byte{2, 0, 0, 0}, []byte("PPT95 Notes")...)
	notesShape95 := p95Rec(ppt95RecShape, 0xFFFF, append(p95Rec(ppt95RecGeometry, 0xFFFF, geom95), p95Rec(ppt95RecTextAtom, 0xFFFF, notesTxt95)...))
	notes95 := p95Rec(ppt95RecNotes, 0xFFFF, p95Rec(ppt95RecObjects, 0xFFFF, notesShape95))
	slideAtom95 := make([]byte, 8)
	binary.LittleEndian.PutUint32(slideAtom95[0:4], 256)
	slideBody95 := append(p95Rec(ppt95RecSlideAtom, 0xFFFF, slideAtom95), p95Rec(ppt95RecObjects, 0xFFFF, shape95)...)
	slideBody95 = append(slideBody95, notes95...)
	slide95 := p95Rec(ppt95RecSlide, 0xFFFF, slideBody95)
	docBody95 := append(p95Rec(ppt95RecDocumentAtom, 0xFFFF, docAtom95), p95Rec(ppt95RecList, 0xFFFF, slide95)...)
	stream95 := p95Rec(ppt95RecRoot, 0xFFFF, p95Rec(ppt95RecDocument, 0xFFFF, docBody95))
	if !isPPT95DocumentStream(stream95) {
		t.Fatalf("isPPT95DocumentStream rejected valid PPT95 stream")
	}
	deck95, err := parsePPT95Stream(stream95, nil)
	if err != nil || len(deck95.Slides) != 1 || len(deck95.Slides[0].Elements) != 1 ||
		deck95.Slides[0].Elements[0].PresetGeom != "ellipse" ||
		textBodyPlainText(deck95.Slides[0].Elements[0].Text) != "Hello PPT95" ||
		deck95.Slides[0].Notes != "PPT95 Notes" {
		t.Fatalf("parsePPT95Stream mismatch: err=%v deck=%+v", err, deck95)
	}
	if isPPT95DocumentStream([]byte{1, 2, 3, 4}) {
		t.Fatalf("isPPT95DocumentStream accepted truncated bytes")
	}

	// 4. DECK-M2: ODP draw:enhanced-geometry custom path/modifiers/equations & shorthand border reset
	var odpBuf bytes.Buffer
	zwOdp := zip.NewWriter(&odpBuf)
	addOdpZip := func(name, content string) {
		w, _ := zwOdp.Create(name)
		_, _ = w.Write([]byte(content))
	}
	addOdpZip("mimetype", "application/vnd.oasis.opendocument.presentation")
	addOdpZip("styles.xml", `<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"><office:styles><style:style style:name="gr1" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#3B82F6"/></style:style><style:style style:name="parentCell" style:family="table-cell"><style:table-cell-properties fo:border-top="2pt solid #FF0000" fo:border-bottom="2pt solid #FF0000"/></style:style><style:style style:name="resetAll" style:family="table-cell" style:parent-style-name="parentCell"><style:table-cell-properties fo:border="none"/></style:style><style:style style:name="resetSideKeep" style:family="table-cell" style:parent-style-name="parentCell"><style:table-cell-properties fo:border-left="1.5pt dashed #00FF00" fo:border="none"/></style:style></office:styles></office:document-styles>`)
	addOdpZip("content.xml", `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:presentation><draw:page draw:name="Slide1"><draw:custom-shape draw:style-name="gr1" draw:name="CustomEqShape" svg:x="1in" svg:y="1in" svg:width="100pt" svg:height="80pt"><draw:enhanced-geometry svg:viewBox="0 0 100 100" draw:modifiers="20 30" draw:enhanced-path="M 0 0 L ?p1 0 L 100 100 Z"><draw:equation draw:name="p1" draw:formula="$0 + $1"/></draw:enhanced-geometry></draw:custom-shape><draw:frame svg:x="1in" svg:y="3in" svg:width="200pt" svg:height="60pt"><table:table><table:table-column/><table:table-column/><table:table-row><table:table-cell table:style-name="resetAll"><text:p>A</text:p></table:table-cell><table:table-cell table:style-name="resetSideKeep"><text:p>B</text:p></table:table-cell></table:table-row></table:table></draw:frame></draw:page></office:presentation></office:body></office:document-content>`)
	_ = zwOdp.Close()

	odpDeck, err := ParseODPBytes(odpBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseODPBytes failed: %v", err)
	}
	if len(odpDeck.Slides) != 1 || len(odpDeck.Slides[0].Elements) != 2 {
		t.Fatalf("unexpected ODP slide elements: %+v", odpDeck.Slides)
	}
	csEl := odpDeck.Slides[0].Elements[0]
	if csEl.SVGPath != "M 0.00 0.00 L 50.00 0.00 L 100.00 80.00 Z" {
		t.Fatalf("ODP enhanced-geometry custom path mismatch: %q", csEl.SVGPath)
	}
	tblEl := odpDeck.Slides[0].Elements[1]
	if tblEl.Table == nil || len(tblEl.Table.Rows) != 1 || len(tblEl.Table.Rows[0].Cells) != 2 {
		t.Fatalf("ODP table mismatch: %+v", tblEl.Table)
	}
	c0 := tblEl.Table.Rows[0].Cells[0]
	if c0.BorderTop != nil || c0.BorderBottom != nil || c0.BorderLeft != nil || c0.BorderRight != nil {
		t.Fatalf("expected fo:border=none to reset inherited borders, got %+v", c0)
	}
	c1 := tblEl.Table.Rows[0].Cells[1]
	if c1.BorderTop != nil || c1.BorderBottom != nil || c1.BorderLeft == nil || c1.BorderLeft.Color != "#00FF00" || c1.BorderLeft.Dash != "dash" {
		t.Fatalf("expected fo:border-left to override fo:border=none shorthand regardless of attr order, got %+v", c1)
	}
	// Edge safety: division by zero in ODF equation formula should not NaN/Inf
	if bad := evalODPEnhancedGeometry("0 0 100 100", "M 0 0 L ?d 50 Z", "", []odpEquationDef{{name: "d", formula: "10 / 0"}}, 100, 100); bad != "M 0.00 0.00 L 0.00 50.00 Z" {
		t.Fatalf("unexpected div-by-zero formula output: %q", bad)
	}
}

func TestDeckParityLow_L2L3(t *testing.T) {
	// 1. DECK-L2: varyColors palette cycling & combo chart (bar + line overlay) in SVG preview
	comboXML := `<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><c:chart><c:plotArea><c:barChart><c:barDir val="col"/><c:varyColors val="1"/><c:ser><c:idx val="0"/><c:tx><c:v>Sales</c:v></c:tx><c:cat><c:strRef><c:strCache><c:pt idx="0"><c:v>Q1</c:v></c:pt><c:pt idx="1"><c:v>Q2</c:v></c:pt></c:strCache></c:strRef></c:cat><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>40</c:v></c:pt><c:pt idx="1"><c:v>80</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:barChart><c:lineChart><c:ser><c:idx val="1"/><c:tx><c:v>Margin</c:v></c:tx><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>20</c:v></c:pt><c:pt idx="1"><c:v>60</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser></c:lineChart></c:plotArea></c:chart></c:chartSpace>`
	ch := parseOOXMLChart([]byte(comboXML), Theme{})
	if ch == nil || !ch.VaryColors || ch.ChartType != "col" || len(ch.Series) != 2 || ch.Series[1].SeriesType != "line" {
		t.Fatalf("expected varyColors + combo line series mismatch: %+v", ch)
	}
	deck := NewDeck(FormatPPTX)
	deck.Slides = []Slide{{
		Index:  0,
		Number: 1,
		Elements: []Element{{
			Kind:   ElementChart,
			X:      40,
			Y:      40,
			Width:  400,
			Height: 240,
			Chart:  ch,
		}},
	}}
	svg := string(deck.RenderCoverSVG())
	if !strings.Contains(svg, `<polyline`) || !strings.Contains(svg, `#2563EB`) {
		t.Fatalf("expected combo polyline and varyColors cycling in SVG: %s", svg)
	}

	// 2. DECK-L3: BMP/TIFF cover transcoding + overflowing text box auto-shrink
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var bmpBuf bytes.Buffer
	// Construct minimal 24-bit 2x2 uncompressed BMP (14+40+8 bytes padded)
	_ = bmpBuf.WriteByte('B')
	_ = bmpBuf.WriteByte('M')
	_ = binary.Write(&bmpBuf, binary.LittleEndian, uint32(14+40+16))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, uint32(54))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, uint32(40))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, int32(2))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, int32(2))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, uint16(24))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, make([]byte, 24))
	_ = binary.Write(&bmpBuf, binary.LittleEndian, make([]byte, 16))

	deck2 := NewDeck(FormatPPTX)
	deck2.AddAsset(EmbeddedAsset{Path: "ppt/media/img1.bmp", MediaType: "image/bmp", Data: bmpBuf.Bytes()})
	deck2.Slides = []Slide{{
		Index:  0,
		Number: 1,
		Elements: []Element{
			{Kind: ElementPicture, X: 20, Y: 20, Width: 100, Height: 100, AssetPath: "ppt/media/img1.bmp"},
			{Kind: ElementShape, X: 20, Y: 140, Width: 180, Height: 30, Text: &TextBody{
				Paragraphs: []TextParagraph{
					{Runs: []TextRun{{Text: "Line 1 overflowing box", FontSizePt: 18}}},
					{Runs: []TextRun{{Text: "Line 2 overflowing box", FontSizePt: 18}}},
					{Runs: []TextRun{{Text: "Line 3 overflowing box", FontSizePt: 18}}},
				},
			}},
		},
	}}
	svg2 := string(deck2.RenderCoverSVG())
	if !strings.Contains(svg2, "data:image/png;base64,") {
		t.Fatalf("expected BMP transcoded to PNG in cover SVG: %s", svg2)
	}
	// Verify overflowing text shrank below original 18pt fontSize
	if strings.Contains(svg2, `font-size="18.0"`) {
		t.Fatalf("expected vertical overflow text shrink below 18.0pt in cover SVG: %s", svg2)
	}
}
