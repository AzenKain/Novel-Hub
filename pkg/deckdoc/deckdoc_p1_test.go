package deckdoc

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func buildTestDeckZip(entries map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestDeckP1_DECK04_ODPNestedGroupsAndBudgets(t *testing.T) {
	deepOpen := strings.Repeat(`<draw:g>`, MaxGroupDepth+10)
	deepClose := strings.Repeat(`</draw:g>`, MaxGroupDepth+10)
	fodp := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0">
  <office:body><office:presentation>
    <draw:page draw:name="Slide1">` +
		deepOpen + `<draw:rect svg:x="1pt" svg:y="1pt" svg:width="10pt" svg:height="10pt"><text:p>DeepHidden</text:p></draw:rect>` + deepClose +
		`<draw:rect svg:x="2pt" svg:y="2pt" svg:width="10pt" svg:height="10pt"><text:p>OuterKept</text:p></draw:rect>
    </draw:page>
  </office:presentation></office:body>
</office:document>`
	deck, err := ParseODPBytes([]byte(fodp))
	if err != nil {
		t.Fatalf("ParseODPBytes deep group failed: %v", err)
	}
	if len(deck.Slides) != 1 || len(deck.Slides[0].Elements) != 1 {
		t.Fatalf("expected deep rect beyond MaxGroupDepth skipped leaving 1 rect, got %+v", deck.Slides)
	}

	if _, err := ParseBytes(make([]byte, MaxFileBytes+1), "huge.pptx"); err == nil {
		t.Fatalf("expected MaxFileBytes error on oversized deck")
	}
}

func TestDeckP1_DECK05_MSOSPTPresetAlignment(t *testing.T) {
	checks := map[uint16]string{
		58:  "star8",
		59:  "star16",
		60:  "star32",
		66:  "leftArrow",
		67:  "downArrow",
		68:  "upArrow",
		69:  "leftRightArrow",
		70:  "upDownArrow",
		71:  "irregularSeal1",
		72:  "irregularSeal2",
		73:  "lightningBolt",
		190: "actionButtonHome",
	}
	for id, want := range checks {
		if got := msosptToPreset(id); got != want {
			t.Fatalf("msosptToPreset(%d) = %q, want %q", id, got, want)
		}
	}
}

func TestDeckP1_DECK06_CustGeomSpaceEllipticArcCloseAndPresets(t *testing.T) {
	// Per-path space w=100 h=100 using guide "r" (must resolve to 100 in path space, NOT emuW!),
	// plus close restoring (curX, curY) back to moveTo point, plus elliptical arcTo.
	custXML := `<a:custGeom xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:gdLst><a:gd name="halfW" fmla="*/ w 1 2"/></a:gdLst>
  <a:pathLst>
    <a:path w="100" h="100">
      <a:moveTo><a:pt x="10" y="20"/></a:moveTo>
      <a:lnTo><a:pt x="r" y="50"/></a:lnTo>
      <a:close/>
      <a:lnTo><a:pt x="halfW" y="0"/></a:lnTo>
    </a:path>
    <a:path w="200" h="100">
      <a:moveTo><a:pt x="100" y="50"/></a:moveTo>
      <a:arcTo wR="100" hR="50" stAng="0" swAng="5400000"/>
    </a:path>
  </a:pathLst>
</a:custGeom>`
	d := parseCustGeomSVGBytes([]byte(custXML), 100, 100)
	if !strings.Contains(d, "L 100.00 50.00 Z L 50.00 0.00") {
		t.Fatalf("custGeom per-path guide space failed: %q", d)
	}
	// Ellipse wR=100, hR=50 scaled to (w=100,h=100) path w=200 h=100 -> rx=50, ry=50 -> start (50,50) stAng=0, end (25?, 100) at pi/2: cx=0,cy=50 -> endX=0, endY=100
	if !strings.Contains(d, "A 50.00 50.00 0 0 1 ") {
		t.Fatalf("custGeom arcTo SVG missing expected arc command: %q", d)
	}

	// Verify prominent presets no longer fall back to plain rectangle.
	rect := PresetGeomSVGPath("rect", 100, 100, nil)
	for _, prst := range []string{"donut", "moon", "lightningBolt", "foldedCorner", "quadArrow"} {
		if got := PresetGeomSVGPath(prst, 100, 100, nil); got == rect {
			t.Fatalf("preset %q still fell back to plain rect %q", prst, rect)
		}
	}
}

func TestDeckP1_DECK07_ErrBarsTwoPassClrMapNoFillAndMultiSmartArt(t *testing.T) {
	// 1. Chart <c:errBars> must not clobber series <c:val>.
	chartXML := `<?xml version="1.0" encoding="UTF-8"?>
<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart">
  <c:chart><c:plotArea><c:barChart>
    <c:ser>
      <c:cat><c:strRef><c:strCache><c:pt idx="0"><c:v>Q1</c:v></c:pt></c:strCache></c:strRef></c:cat>
      <c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>42</c:v></c:pt></c:numCache></c:numRef></c:val>
      <c:errBars><c:val><c:numRef><c:numCache><c:pt idx="0"><c:v>999</c:v></c:pt></c:numCache></c:numRef></c:val></c:errBars>
    </c:ser>
  </c:barChart></c:plotArea></c:chart>
</c:chartSpace>`
	ch := parseOOXMLChart([]byte(chartXML), Theme{})
	if ch == nil || len(ch.Series) != 1 || len(ch.Series[0].Values) != 1 || ch.Series[0].Values[0] != 42 {
		t.Fatalf("errBars leaked into series values: %+v", ch)
	}

	// 2. PPTX package with:
	// - <p:clrMap> placed AFTER <p:cSld> in master (two-pass clrMap check)
	// - Master placeholder has solidFill, layout overrides with <a:noFill/>
	// - Two distinct SmartArt frames (data1->drawing1, data2->drawing2) on the same slide
	pptxZip := buildTestDeckZip(map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml": `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/>
</Relationships>`,
		"ppt/theme/theme1.xml": `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements><a:clrScheme name="C">
    <a:dk1><a:srgbClr val="111111"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
    <a:dk2><a:srgbClr val="222222"/></a:dk2><a:lt2><a:srgbClr val="EEEEEE"/></a:lt2>
    <a:accent1><a:srgbClr val="123456"/></a:accent1><a:accent2><a:srgbClr val="654321"/></a:accent2>
    <a:accent3><a:srgbClr val="333333"/></a:accent3><a:accent4><a:srgbClr val="444444"/></a:accent4>
    <a:accent5><a:srgbClr val="555555"/></a:accent5><a:accent6><a:srgbClr val="666666"/></a:accent6>
    <a:hlink><a:srgbClr val="0000FF"/></a:hlink><a:folHlink><a:srgbClr val="800080"/></a:folHlink>
  </a:clrScheme></a:themeElements>
</a:theme>`,
		"ppt/slideMasters/slideMaster1.xml": `<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld>
    <p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:bgPr></p:bg>
    <p:spTree>
      <p:sp><p:nvSpPr><p:cNvPr id="2" name="Title"/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>
        <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="635000"/></a:xfrm><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></p:spPr>
      </p:sp>
    </p:spTree>
  </p:cSld>
  <p:clrMap bg1="accent2" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
</p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"ppt/slideLayouts/slideLayout1.xml": `<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree>
    <p:sp><p:nvSpPr><p:cNvPr id="2" name="Title"/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>
      <p:spPr><a:noFill/></p:spPr>
    </p:sp>
  </p:spTree></p:cSld>
</p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`,
		"ppt/slides/slide1.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram">
  <p:cSld><p:spTree>
    <p:sp><p:nvSpPr><p:cNvPr id="2" name="Title"/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>
    <p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="10" name="D1"/></p:nvGraphicFramePr><a:graphic><a:graphicData><dgm:relIds r:dm="rDm1"/></a:graphicData></a:graphic></p:graphicFrame>
    <p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="11" name="D2"/></p:nvGraphicFramePr><a:graphic><a:graphicData><dgm:relIds r:dm="rDm2"/></a:graphicData></a:graphic></p:graphicFrame>
  </p:spTree></p:cSld>
</p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdL" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
  <Relationship Id="rDm1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData" Target="../diagrams/data1.xml"/>
  <Relationship Id="rDr1" Type="http://schemas.microsoft.com/office/2007/relationships/diagramDrawing" Target="../diagrams/drawing1.xml"/>
  <Relationship Id="rDm2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData" Target="../diagrams/data2.xml"/>
  <Relationship Id="rDr2" Type="http://schemas.microsoft.com/office/2007/relationships/diagramDrawing" Target="../diagrams/drawing2.xml"/>
</Relationships>`,
		"ppt/diagrams/data1.xml":    `<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram"/>`,
		"ppt/diagrams/data2.xml":    `<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram"/>`,
		"ppt/diagrams/drawing1.xml": `<dsp:drawing xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><dsp:spTree><dsp:sp><dsp:nvSpPr><dsp:cNvPr id="1" name="S1"/><dsp:cNvSpPr/><dsp:nvPr/></dsp:nvSpPr><dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="127000" cy="127000"/></a:xfrm></dsp:spPr><dsp:txBody><a:bodyPr/><a:p><a:r><a:t>SmartFirst</a:t></a:r></a:p></dsp:txBody></dsp:sp></dsp:spTree></dsp:drawing>`,
		"ppt/diagrams/drawing2.xml": `<dsp:drawing xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><dsp:spTree><dsp:sp><dsp:nvSpPr><dsp:cNvPr id="2" name="S2"/><dsp:cNvSpPr/><dsp:nvPr/></dsp:nvSpPr><dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="127000" cy="127000"/></a:xfrm></dsp:spPr><dsp:txBody><a:bodyPr/><a:p><a:r><a:t>SmartSecond</a:t></a:r></a:p></dsp:txBody></dsp:sp></dsp:spTree></dsp:drawing>`,
	})

	deck, err := ParsePPTXBytes(pptxZip)
	if err != nil {
		t.Fatalf("ParsePPTXBytes: %v", err)
	}
	if len(deck.Slides) != 1 {
		t.Fatalf("slides = %d, want 1", len(deck.Slides))
	}
	sl := deck.Slides[0]
	// Master bg used bg1 -> remapped to accent2 (#654321) AFTER cSld
	if sl.Background == nil || sl.Background.Color != "#654321" {
		t.Fatalf("expected master bg color #654321 from trailing clrMap, got %+v", sl.Background)
	}
	// Title placeholder inherited layout noFill overriding master's FF0000 fill!
	if sl.Elements[0].Fill != nil {
		t.Fatalf("expected layout noFill to suppress master placeholder fill, got %+v", sl.Elements[0].Fill)
	}
	// Both distinct SmartArt drawings rendered!
	rendered := deck.RenderSlideHTML(0, RenderOptions{})
	if !strings.Contains(rendered, "SmartFirst") || !strings.Contains(rendered, "SmartSecond") {
		t.Fatalf("expected both distinct SmartArt diagrams rendered, got %s", rendered)
	}
}
