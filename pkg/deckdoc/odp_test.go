package deckdoc

import (
	"strings"
	"testing"
)

func TestODPPageLayoutChartTableNotesAndSVMFilter(t *testing.T) {
	raw := buildTestDeckZIP(map[string]string{
		"meta.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <office:meta><dc:title>ODP Architecture</dc:title><dc:creator>Tester</dc:creator></office:meta>
</office:document-meta>`,
		"styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
  xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0">
  <office:automatic-styles>
    <style:page-layout style:name="PM0"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm"/></style:page-layout>
    <style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="25.4cm" fo:page-height="19.05cm"/></style:page-layout>
    <style:style style:name="Mdp1" style:family="drawing-page"><style:drawing-page-properties draw:fill="solid" draw:fill-color="#F1F5F9"/></style:style>
  </office:automatic-styles>
  <office:master-styles>
    <style:handout-master style:page-layout-name="PM0"/>
    <style:master-page style:name="Default" style:page-layout-name="PM1" draw:style-name="Mdp1"/>
  </office:master-styles>
</office:document-styles>`,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
  xmlns:xlink="http://www.w3.org/1999/xlink"
  xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0">
  <office:automatic-styles>
    <style:style style:name="TTitle" style:family="text"><style:text-properties fo:font-size="28pt" fo:font-weight="bold" fo:color="#1E3A8A"/></style:style>
  </office:automatic-styles>
  <office:body><office:presentation>
    <draw:page draw:name="page1" draw:master-page-name="Default">
      <draw:frame presentation:class="title" svg:x="2cm" svg:y="1cm" svg:width="20cm" svg:height="3cm">
        <draw:text-box><text:p><text:span text:style-name="TTitle">ODP First Slide</text:span></text:p></draw:text-box>
      </draw:frame>
      <draw:frame svg:x="2cm" svg:y="5cm" svg:width="10cm" svg:height="8cm">
        <draw:object xlink:href="./Object 1"/>
        <draw:image xlink:href="ObjectReplacements/Object 1"/>
      </draw:frame>
      <draw:frame svg:x="13cm" svg:y="5cm" svg:width="10cm" svg:height="6cm">
        <table:table><table:table-column/><table:table-column/>
          <table:table-row><table:table-cell><text:p>K</text:p></table:table-cell><table:table-cell><text:p>V</text:p></table:table-cell></table:table-row>
          <table:table-row><table:table-cell><text:p>A</text:p></table:table-cell><table:table-cell><text:p>1</text:p></table:table-cell></table:table-row>
        </table:table>
      </draw:frame>
      <draw:custom-shape draw:name="Badge" svg:x="20cm" svg:y="1cm" svg:width="3cm" svg:height="2cm">
        <draw:enhanced-geometry draw:type="ooxml-roundRect"/>
      </draw:custom-shape>
      <presentation:notes>
        <draw:frame svg:x="1cm" svg:y="1cm" svg:width="15cm" svg:height="5cm">
          <draw:text-box><text:p>Explain Q1 chart clearly.</text:p></draw:text-box>
        </draw:frame>
      </presentation:notes>
    </draw:page>
  </office:presentation></office:body>
</office:document-content>`,
		"Object 1/content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:chart="urn:oasis:names:tc:opendocument:xmlns:chart:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body><office:chart><chart:chart chart:class="chart:bar">
    <chart:plot-area><chart:series/></chart:plot-area>
    <table:table>
      <table:table-header-columns><table:table-column/></table:table-header-columns>
      <table:table-row><table:table-cell><text:p></text:p></table:table-cell><table:table-cell><text:p>Users</text:p></table:table-cell></table:table-row>
      <table:table-row><table:table-cell><text:p>Jan</text:p></table:table-cell><table:table-cell><text:p>42</text:p></table:table-cell></table:table-row>
      <table:table-row><table:table-cell><text:p>Feb</text:p></table:table-cell><table:table-cell><text:p>88</text:p></table:table-cell></table:table-row>
    </table:table>
  </chart:chart></office:chart></office:body>
</office:document-content>`,
		"Pictures/preview.svm": "SVM-BINARY",
		"Pictures/real.png":    "\x89PNG\r\n\x1a\n",
	})

	deck, err := ParseBytes(raw, "deck.odp")
	if err != nil {
		t.Fatalf("ParseBytes(odp): %v", err)
	}
	// Must pick PM1 (25.4cm = 720pt x 19.05cm = 540pt), NOT PM0 handout portrait!
	if deck.SlideWidthPt < 719 || deck.SlideWidthPt > 721 || deck.SlideHeightPt < 539 || deck.SlideHeightPt > 541 {
		t.Fatalf("dimensions = %vx%v, want 720x540 (from PM1, not handout PM0)", deck.SlideWidthPt, deck.SlideHeightPt)
	}
	if len(deck.Slides) != 1 {
		t.Fatalf("slides = %d, want 1", len(deck.Slides))
	}
	sl := deck.Slides[0]
	if sl.Background == nil || sl.Background.Color != "#F1F5F9" {
		t.Fatalf("background = %+v, want #F1F5F9", sl.Background)
	}
	if sl.Title != "ODP First Slide" {
		t.Fatalf("slide title = %q", sl.Title)
	}
	if !strings.Contains(sl.Notes, "Explain Q1 chart clearly.") {
		t.Fatalf("notes = %q", sl.Notes)
	}
	var hasChart, hasTable bool
	for _, el := range sl.Elements {
		if el.Kind == ElementChart && el.Chart != nil && len(el.Chart.Series) == 1 && el.Chart.Series[0].Values[1] == 88 {
			hasChart = true
		}
		if el.Kind == ElementTable && el.Table != nil && len(el.Table.Rows) == 2 {
			hasTable = true
		}
	}
	if !hasChart || !hasTable {
		t.Fatalf("expected embedded chart and table: chart=%v table=%v", hasChart, hasTable)
	}
	for _, a := range deck.Assets {
		if strings.HasSuffix(strings.ToLower(a.Path), ".svm") {
			t.Fatalf("non-web .svm asset leaked: %s", a.Path)
		}
	}
}

func TestFODPTablesDiagonalLineGradientAndInlineImage(t *testing.T) {
	fodp := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:document:1.0"
  xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
  xmlns:dc="http://purl.org/dc/elements/1.1/"
  xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
  xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:meta><dc:title>True Meta Title</dc:title></office:meta>
  <office:styles>
    <draw:gradient draw:name="G1" draw:style="linear" draw:start-color="#1E40AF" draw:end-color="#93C5FD" draw:angle="45deg"/>
    <style:page-layout style:name="PL1"><style:page-layout-properties fo:page-width="25.4cm" fo:page-height="19.05cm"/></style:page-layout>
    <style:style style:name="dp1" style:family="drawing-page"><style:drawing-page-properties draw:fill="gradient" draw:fill-gradient-name="G1"/></style:style>
  </office:styles>
  <office:automatic-styles>
    <style:style style:name="co1" style:family="table-column"><style:table-column-properties style:column-width="4cm"/></style:style>
    <style:style style:name="ro1" style:family="table-row"><style:table-row-properties style:row-height="2cm"/></style:style>
    <style:style style:name="ce1" style:family="table-cell"><style:table-cell-properties fo:background-color="#E2E8F0" fo:border="1.5pt solid #334155"/></style:style>
  </office:automatic-styles>
  <office:master-styles>
    <style:master-page style:name="Default" style:page-layout-name="PL1" draw:style-name="dp1"/>
  </office:master-styles>
  <office:body><office:presentation>
    <draw:page draw:name="p1" draw:master-page-name="Default" draw:style-name="dp1">
      <draw:line svg:x1="10cm" svg:y1="10cm" svg:x2="2cm" svg:y2="2cm"><svg:title>Noise</svg:title></draw:line>
      <draw:frame svg:x="1cm" svg:y="1cm" svg:width="10cm" svg:height="4cm">
        <table:table>
          <table:table-column table:style-name="co1"/>
          <table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce1"><text:p>Styled Cell</text:p></table:table-cell></table:table-row>
        </table:table>
      </draw:frame>
      <draw:frame svg:x="12cm" svg:y="1cm" svg:width="5cm" svg:height="5cm">
        <draw:image><office:binary-data>iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=</office:binary-data></draw:image>
      </draw:frame>
    </draw:page>
  </office:presentation></office:body>
</office:document>`

	deck, err := ParseBytes([]byte(fodp), "sample.fodp")
	if err != nil {
		t.Fatalf("ParseBytes(fodp): %v", err)
	}
	if deck.Metadata.Title != "True Meta Title" {
		t.Fatalf("expected scoped meta title, got %q", deck.Metadata.Title)
	}
	sl := deck.Slides[0]
	if sl.Background == nil || sl.Background.Kind != "linear" || sl.Background.AngleDeg != 225 {
		t.Fatalf("expected linear gradient deg=225, got %+v", sl.Background)
	}
	var sawLine, sawTable, sawInlinePic bool
	for _, el := range sl.Elements {
		switch {
		case el.Kind == ElementConnector:
			sawLine = el.FlipH && el.FlipV
		case el.Kind == ElementTable && el.Table != nil:
			tbl := el.Table
			sawTable = len(tbl.ColWidthsPt) == 1 && tbl.ColWidthsPt[0] > 110 &&
				len(tbl.Rows) == 1 && tbl.Rows[0].HeightPt > 50 &&
				tbl.Rows[0].Cells[0].Fill != nil && tbl.Rows[0].Cells[0].Fill.Color == "#E2E8F0" &&
				tbl.Rows[0].Cells[0].BorderTop != nil && tbl.Rows[0].Cells[0].BorderTop.Color == "#334155"
		case el.Kind == ElementPicture && strings.HasSuffix(el.AssetPath, ".png"):
			sawInlinePic = true
		}
	}
	if !sawLine || !sawTable || !sawInlinePic || len(deck.Assets) == 0 {
		t.Fatalf("fodp assertions failed: line=%v table=%v pic=%v assets=%d", sawLine, sawTable, sawInlinePic, len(deck.Assets))
	}
}

func TestODPSpaceRepeatBoundAndHyperlinkSanitization(t *testing.T) {
	fodp := `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:xlink="http://www.w3.org/1999/xlink"
  xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
  office:mimetype="application/vnd.oasis.opendocument.presentation">
  <office:body><office:presentation>
    <draw:page draw:name="page1">
      <draw:frame svg:x="1cm" svg:y="1cm" svg:width="10cm" svg:height="4cm">
        <draw:text-box>
          <text:p>A<text:s text:c="2000000000"/>B</text:p>
          <text:p><text:a xlink:href="javascript:alert(1)">BadJS</text:a><text:a xlink:href="http:not-host">BadScheme</text:a><text:a xlink:href="HTTPS://EXAMPLE.COM/ok">Good</text:a></text:p>
        </draw:text-box>
      </draw:frame>
    </draw:page>
  </office:presentation></office:body>
</office:document>`

	deck, err := ParseODPBytes([]byte(fodp))
	if err != nil {
		t.Fatalf("ParseODPBytes: %v", err)
	}
	p0 := deck.Slides[0].Elements[0].Text.Paragraphs[0]
	totalSpaces := 0
	for _, r := range p0.Runs {
		if strings.Trim(r.Text, " ") == "" {
			totalSpaces += len(r.Text)
		}
	}
	if totalSpaces > MaxODPSpaceCount {
		t.Fatalf("expected ODP <text:s> spaces bounded <= %d, got %d", MaxODPSpaceCount, totalSpaces)
	}
	p1 := deck.Slides[0].Elements[0].Text.Paragraphs[1]
	if p1.Runs[0].Hyperlink != "" || p1.Runs[1].Hyperlink != "" {
		t.Fatalf("expected unsafe ODP links cleared, got %q and %q", p1.Runs[0].Hyperlink, p1.Runs[1].Hyperlink)
	}
	if p1.Runs[2].Hyperlink != "HTTPS://EXAMPLE.COM/ok" {
		t.Fatalf("expected valid uppercase HTTPS link kept, got %q", p1.Runs[2].Hyperlink)
	}
}
