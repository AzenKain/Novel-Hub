package worddoc

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func buildTestZIP(entries map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestDOCXThemeStylesListsSDTTrackedChangesTablesFootnotes(t *testing.T) {
	raw := buildTestZIP(map[string]string{
		"docProps/core.xml": `<?xml version="1.0" encoding="UTF-8"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <dc:title>Wordcraft Architecture</dc:title>
  <dc:creator>Nguyen Van A</dc:creator>
</cp:coreProperties>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/pic.png"/>
  <Relationship Id="rUrl" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org" TargetMode="External"/>
</Relationships>`,
		"word/theme/theme1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements>
    <a:clrScheme name="Custom">
      <a:accent1><a:srgbClr val="1B4F72"/></a:accent1>
    </a:clrScheme>
    <a:fontScheme name="Custom">
      <a:majorFont><a:latin typeface="Cambria"/></a:majorFont>
      <a:minorFont><a:latin typeface="Calibri"/></a:minorFont>
    </a:fontScheme>
  </a:themeElements>
</a:theme>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr><w:rFonts w:asciiTheme="minorHAnsi"/><w:sz w:val="24"/></w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr><w:jc w:val="both"/></w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Thuong">
    <w:name w:val="Normal"/>
  </w:style>
  <w:style w:type="paragraph" w:styleId="DeMuc1">
    <w:name w:val="Custom Chap"/>
    <w:basedOn w:val="Thuong"/>
    <w:pPr><w:outlineLvl w:val="0"/><w:jc w:val="center"/></w:pPr>
    <w:rPr><w:rFonts w:asciiTheme="majorHAnsi"/><w:b/><w:color w:themeColor="accent1"/></w:rPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="TOC1">
    <w:name w:val="toc 1"/>
    <w:pPr><w:outlineLvl w:val="0"/></w:pPr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="1">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl>
    <w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val=""/></w:lvl>
  </w:abstractNum>
  <w:num w:numId="5"><w:abstractNumId w:val="1"/></w:num>
</w:numbering>`,
		"word/footnotes.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:footnotes xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:footnote w:id="1"><w:p><w:r><w:t>Footnotes work cleanly.</w:t></w:r></w:p></w:footnote>
</w:footnotes>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
  xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"
  xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
  xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
  xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
  <w:body>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:pStyle w:val="DeMuc1"/></w:pPr><w:r><w:t>Chapter One TOC</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>
    <w:p>
      <w:pPr><w:pStyle w:val="DeMuc1"/></w:pPr>
      <w:r><w:t>Chapter One</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:t>Justified </w:t></w:r>
      <w:ins><w:r><w:t>inserted</w:t></w:r></w:ins>
      <w:del><w:r><w:delText>DELETED</w:delText></w:r></w:del>
      <w:r><w:t> text</w:t><w:footnoteReference w:id="1"/></w:r>
      <w:hyperlink r:id="rUrl"><w:r><w:t> link</w:t></w:r></w:hyperlink>
    </w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>Item 1</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>Nested bullet</w:t></w:r></w:p>
    <w:p>
      <w:pPr><w:pStyle w:val="DeMuc1"/></w:pPr>
      <w:r><w:t>Chapter Two</w:t></w:r>
    </w:p>
    <w:tbl>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:tcPr><w:gridSpan w:val="2"/><w:shd w:fill="EEEEEE"/></w:tcPr><w:p><w:r><w:t>Header Span</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr><w:p><w:r><w:t>Merged V</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Cell B</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p><w:r><w:t></w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Cell C</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
  </w:body>
</w:document>`,
		"word/media/pic.png": "png",
	})

	doc, err := ParseDOCXBytes(raw)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	if doc.Metadata.Title != "Wordcraft Architecture" || doc.Metadata.Author != "Nguyen Van A" {
		t.Fatalf("unexpected metadata: %+v", doc.Metadata)
	}

	secs := doc.ExtractSections(RenderOptions{IncludeFootnotes: true})
	// Should be 3 sections? Wait: front matter TOC + Chapter One + Chapter Two, OR does TOC merge before Chapter One?
	// Let's check exact sections: TOC has no headingLevel > 0, so section[0]=TOC/Front matter, section[1]=Chapter One, section[2]=Chapter Two!
	if len(secs) != 3 {
		t.Fatalf("sections count = %d, want 3 (front-matter TOC + 2 chapters); got %#v", len(secs), func() []string {
			var s []string
			for _, x := range secs {
				s = append(s, x.Title)
			}
			return s
		}())
	}
	if strings.Contains(secs[0].HTML, "<h1") {
		t.Fatalf("TOC entry should not emit <h1>: %s", secs[0].HTML)
	}
	if !strings.Contains(secs[1].HTML, `<h1 align="center">`) || !strings.Contains(secs[1].HTML, `#1B4F72`) {
		t.Fatalf("Chapter One missing centered H1 or theme color #1B4F72: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[1].HTML, `align="justify"`) {
		t.Fatalf("expected inherited justify alignment from docDefaults->Normal: %s", secs[1].HTML)
	}
	if strings.Contains(secs[1].HTML, "DELETED") || !strings.Contains(secs[1].HTML, "inserted") {
		t.Fatalf("tracked change handling failed: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[1].HTML, `https://example.org`) {
		t.Fatalf("hyperlink missing: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[1].HTML, `Footnotes work cleanly.`) {
		t.Fatalf("footnote missing: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[1].HTML, `<ol><li align="justify">Item 1<ul><li align="justify">Nested bullet</li></ul></li></ol>`) {
		t.Fatalf("nested numbering HTML unexpected: %s", secs[1].HTML)
	}
	if !strings.Contains(secs[2].HTML, `colspan="2"`) || !strings.Contains(secs[2].HTML, `rowspan="2"`) || !strings.Contains(secs[2].HTML, `<thead>`) {
		t.Fatalf("table spans/thead missing in Chapter Two: %s", secs[2].HTML)
	}
}

func TestFlatOPCAndWordMLParsing(t *testing.T) {
	flatOPC := `<?xml version="1.0" encoding="UTF-8"?>
<pkg:package xmlns:pkg="http://schemas.microsoft.com/office/2006/xmlPackage">
  <pkg:part pkg:name="/word/styles.xml">
    <pkg:xmlData>
      <w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
        <w:style w:type="paragraph" w:styleId="Heading1"><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style>
      </w:styles>
    </pkg:xmlData>
  </pkg:part>
  <pkg:part pkg:name="/word/document.xml">
    <pkg:xmlData>
      <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
        <w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Flat Heading</w:t></w:r></w:p></w:body>
      </w:document>
    </pkg:xmlData>
  </pkg:part>
</pkg:package>`

	doc, err := ParseDOCXBytes([]byte(flatOPC))
	if err != nil {
		t.Fatalf("FlatOPC parse: %v", err)
	}
	html := doc.RenderHTML(RenderOptions{})
	if !strings.Contains(html, "<h1>Flat Heading</h1>") {
		t.Fatalf("FlatOPC HTML = %s", html)
	}

	wordML := `<?xml version="1.0" encoding="UTF-8"?>
<w:wordDocument xmlns:w="http://schemas.microsoft.com/office/word/2003/wordml">
  <w:body><w:p><w:pPr><w:jc w:val="right"/></w:pPr><w:r><w:t>WordML Right</w:t></w:r></w:p></w:body>
</w:wordDocument>`
	doc2, err := ParseDOCXBytes([]byte(wordML))
	if err != nil {
		t.Fatalf("WordML parse: %v", err)
	}
	if html2 := doc2.RenderHTML(RenderOptions{}); !strings.Contains(html2, `<p align="right">WordML Right</p>`) {
		t.Fatalf("WordML HTML = %s", html2)
	}
}

func TestDOCXTextBoxLinearTintImageOrder(t *testing.T) {
	// Linear light 50% tint of #000000 -> ~0xBC = 188 (vs sRGB byte mixing 0x80 = 128)
	got := applyLuminance("000000", 0.5, true)
	if got != "BCBCBC" {
		t.Fatalf("linear luminance tint(000000, 0.5) = %s, want BCBCBC", got)
	}

	// Verify txbxContent without AlternateContent Fallback duplication, and document image ordering
	raw := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/first_in_doc.png"/>
  <Relationship Id="r2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/a_unused_or_second.png"/>
</Relationships>`,
		"word/media/a_unused_or_second.png": "png2",
		"word/media/first_in_doc.png":       "png1",
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
  xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"
  xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
  xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
  <w:body>
    <w:p><w:r><w:drawing><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="r1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></w:drawing></w:r></w:p>
    <w:p><w:r><w:drawing><mc:AlternateContent><mc:Choice><w:txbxContent><w:p><w:r><w:t>Box Text</w:t></w:r></w:p></w:txbxContent></mc:Choice><mc:Fallback><w:txbxContent><w:p><w:r><w:t>Duplicate Box</w:t></w:r></w:p></w:txbxContent></mc:Fallback></mc:AlternateContent></w:drawing></w:r></w:p>
  </w:body>
</w:document>`,
	})
	doc, err := ParseDOCXBytes(raw)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	if len(doc.Images) != 2 || doc.Images[0].Path != "word/media/first_in_doc.png" {
		t.Fatalf("expected Images[0]=first_in_doc.png in document appearance order, got %+v", doc.Images)
	}
	html := doc.RenderHTML(RenderOptions{})
	if !strings.Contains(html, "Box Text") || strings.Contains(html, "Duplicate Box") {
		t.Fatalf("expected single Box Text without Fallback duplicate, got %s", html)
	}
}

func TestDOCXTableVAlignColorAndLinkSanitization(t *testing.T) {
	raw := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rBad" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="java&#x9;script:alert(1)" TargetMode="External"/>
</Relationships>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <w:body>
    <w:tbl><w:tr><w:tc>
      <w:tcPr>
        <w:vAlign w:val="top&quot; onmouseover=&quot;alert(1)"/>
        <w:shd w:fill="nothex;background:url(x)"/>
      </w:tcPr>
      <w:p>
        <w:r><w:rPr><w:color w:val="badcolor&quot;onclick=1"/></w:rPr><w:t>Body</w:t></w:r>
        <w:hyperlink r:id="rBad"><w:r><w:t>BadLink</w:t></w:r></w:hyperlink>
      </w:p>
    </w:tc></w:tr></w:tbl>
  </w:body>
</w:document>`,
	})
	doc, err := ParseDOCXBytes(raw)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	html := doc.RenderHTML(RenderOptions{})
	for _, bad := range []string{"onmouseover", "onclick", "url(", "javascript", "java\tscript", "badcolor", "nothex"} {
		if strings.Contains(strings.ToLower(html), bad) {
			t.Fatalf("DOCX rendered unsafe payload %q in HTML: %s", bad, html)
		}
	}
	if !strings.Contains(html, "Body") || !strings.Contains(html, "BadLink") {
		t.Fatalf("expected visible cell text kept: %s", html)
	}
}
