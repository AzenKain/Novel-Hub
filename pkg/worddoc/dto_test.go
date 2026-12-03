package worddoc

import (
	"strings"
	"testing"
)

func TestDocumentToRenderDTO_PageGeometryRulesTabsHeadingsAndAssets(t *testing.T) {
	docxBytes := buildTestZIP(map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/logo.png"/>
</Relationships>`,
		"word/media/logo.png": "png-bytes",
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
  xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
  xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
  xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"
  xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">
  <w:body>
    <w:p>
      <w:pPr><w:jc w:val="center"/></w:pPr>
      <w:r>
        <w:drawing>
          <wp:anchor><wp:positionV relativeFrom="paragraph"><wp:posOffset>209550</wp:posOffset></wp:positionV><wp:extent cx="1763395" cy="0"/><a:graphic><a:graphicData><wps:wsp><wps:spPr><a:prstGeom prst="line"/></wps:spPr></wps:wsp></a:graphicData></a:graphic></wp:anchor>
        </w:drawing>
      </w:r>
      <w:r><w:t>TRƯỜNG ĐẠI HỌC THĂNG LONG</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="center"/></w:pPr>
      <w:r>
        <w:drawing>
          <wp:inline><wp:extent cx="1447800" cy="787336"/><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rImg1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline>
        </w:drawing>
      </w:r>
    </w:p>
    <w:p>
      <w:pPr><w:tabs><w:tab w:val="left" w:pos="1276"/><w:tab w:val="left" w:pos="5103"/></w:tabs></w:pPr>
      <w:r><w:tab/><w:t>GIẢNG VIÊN: </w:t></w:r>
      <w:r><w:tab/><w:t>ThS. A</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:ind w:left="7200"/></w:pPr>
      <w:r><w:t>SINH VIÊN</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:pStyle w:val="u1"/></w:pPr>
      <w:bookmarkStart w:id="1" w:name="_Toc100"/>
      <w:r><w:t>GIỚI THIỆU</w:t></w:r>
      <w:bookmarkEnd w:id="1"/>
    </w:p>
    <w:sectPr><w:pgSz w:w="11907" w:h="16840"/><w:pgMar w:top="1134" w:right="851" w:bottom="1134" w:left="1701"/></w:sectPr>
  </w:body>
</w:document>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="u1">
    <w:name w:val="heading 1"/>
    <w:pPr><w:numPr><w:numId w:val="2"/></w:numPr><w:ind w:left="1699" w:hanging="1699"/><w:outlineLvl w:val="0"/></w:pPr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="2">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:pStyle w:val="u1"/><w:lvlText w:val="CHƯƠNG %1."/><w:pPr><w:ind w:left="3051" w:hanging="1701"/></w:pPr></w:lvl>
  </w:abstractNum>
  <w:num w:numId="2"><w:abstractNumId w:val="2"/></w:num>
</w:numbering>`,
	})

	doc, err := ParseDOCXBytes(docxBytes)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	dto := doc.ToRenderDTO("/api/v1/reader/b1/asset", "f1")

	if dto.Page.ContentWidthPt < 467 || dto.Page.ContentWidthPt > 469 {
		t.Fatalf("Page.ContentWidthPt = %.2f, want ~467.75", dto.Page.ContentWidthPt)
	}
	if dto.Page.WidthPt < 595 || dto.Page.HeightPt < 841 {
		t.Fatalf("expected A4 Page dimensions, got %.2f x %.2f", dto.Page.WidthPt, dto.Page.HeightPt)
	}
	if len(dto.Sections) < 1 || len(dto.Outline) != 1 {
		t.Fatalf("unexpected sections (%d) or outline (%d)", len(dto.Sections), len(dto.Outline))
	}
	if dto.Outline[0].Title != "CHƯƠNG 1. GIỚI THIỆU" || dto.Outline[0].ID != "_Toc100" {
		t.Fatalf("unexpected outline item: %+v", dto.Outline[0])
	}

	// Verify centered title + post rule + logo dimensions + tabs + 360pt indent + flush-left heading across sections.
	var foundRule, foundLogo, foundTabs, foundSig, foundHeading bool
	for _, sec := range dto.Sections {
		for _, blk := range sec.Blocks {
			p := blk.Paragraph
			if p == nil {
				continue
			}
			txt := paragraphDTOPlainText(p)
			if strings.Contains(txt, "TRƯỜNG ĐẠI HỌC THĂNG LONG") {
				if p.Align != "center" || len(p.PostRules) != 1 || p.PostRules[0].WidthPt < 138 {
					t.Fatalf("expected centered university title with PostRule below, got: %+v", p)
				}
				foundRule = true
			}
			for _, r := range p.Runs {
				if r.ImageURL != "" {
					if r.ImageURL != "/api/v1/reader/b1/asset/word/media/logo.png?file_id=f1" || r.ImageWidthPt < 113 || r.ImageWidthPt > 115 {
						t.Fatalf("unexpected logo asset URL/size: %+v", r)
					}
					foundLogo = true
				}
			}
			if strings.Contains(txt, "GIẢNG VIÊN") {
				if len(p.Tabs) != 2 {
					t.Fatalf("expected 2 tab stops, got %+v", p.Tabs)
				}
				foundTabs = true
			}
			if strings.Contains(txt, "SINH VIÊN") {
				if p.IndentLeftPt != 360 {
					t.Fatalf("expected 360pt indent on signature, got %.2f", p.IndentLeftPt)
				}
				foundSig = true
			}
			if p.Tag == "h1" {
				if p.IndentLeftPt != 0 {
					t.Fatalf("expected heading flush left (IndentLeftPt=0), got %.2f", p.IndentLeftPt)
				}
				foundHeading = true
			}
		}
	}
	if !foundRule || !foundLogo || !foundTabs || !foundSig || !foundHeading {
		t.Fatalf("missing expected DTO features: rule=%v logo=%v tabs=%v sig=%v heading=%v",
			foundRule, foundLogo, foundTabs, foundSig, foundHeading)
	}
}

func TestDocumentToRenderDTO_PreservesWebHiddenTOCPageNumbers(t *testing.T) {
	docxBytes := buildTestZIP(map[string]string{
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p>
          <w:pPr><w:tabs><w:tab w:val="left" w:pos="1276"/><w:tab w:val="right" w:leader="dot" w:pos="9345"/></w:tabs></w:pPr>
          <w:hyperlink w:anchor="_Toc1">
            <w:r><w:t>1.1.</w:t></w:r>
            <w:r><w:tab/></w:r>
            <w:r><w:t>Phat bieu bai toan</w:t></w:r>
            <w:r><w:rPr><w:webHidden/></w:rPr><w:tab/></w:r>
            <w:r><w:rPr><w:webHidden/></w:rPr><w:fldChar w:fldCharType="begin"/></w:r>
            <w:r><w:rPr><w:webHidden/></w:rPr><w:instrText xml:space="preserve"> PAGEREF _Toc1 \h </w:instrText></w:r>
            <w:r><w:rPr><w:webHidden/></w:rPr><w:fldChar w:fldCharType="separate"/></w:r>
            <w:r><w:rPr><w:webHidden/></w:rPr><w:t>12</w:t></w:r>
            <w:r><w:rPr><w:webHidden/></w:rPr><w:fldChar w:fldCharType="end"/></w:r>
          </w:hyperlink>
        </w:p>
      </w:sdtContent>
    </w:sdt>
  </w:body>
</w:document>`,
	})
	doc, err := ParseDOCXBytes(docxBytes)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	dto := doc.ToRenderDTO("/api/v1/reader/b1/asset", "f1")
	if len(dto.Sections) == 0 || len(dto.Sections[0].Blocks) == 0 || dto.Sections[0].Blocks[0].Paragraph == nil {
		t.Fatalf("expected TOC paragraph in DTO")
	}
	p := dto.Sections[0].Blocks[0].Paragraph
	if !p.InTOC {
		t.Fatalf("expected InTOC=true")
	}
	tabCount := 0
	var combined strings.Builder
	for _, r := range p.Runs {
		if r.IsTab {
			tabCount++
			combined.WriteString("\t")
		} else {
			combined.WriteString(r.Text)
		}
	}
	if tabCount != 2 || combined.String() != "1.1.\tPhat bieu bai toan\t12" {
		t.Fatalf("expected preserved webHidden tab and page number 12, got tabs=%d text=%q", tabCount, combined.String())
	}
}

func TestDocumentToRenderDTO_PerSectionFooterProfilesAndPageFields(t *testing.T) {
	docxBytes := buildTestZIP(map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>
  <Override PartName="/word/footer2.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdF1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
  <Relationship Id="rIdF2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer2.xml"/>
</Relationships>`,
		"word/footer1.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p/></w:ftr>`,
		"word/footer2.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>2</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>
</w:ftr>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <w:body>
    <w:p><w:r><w:t>Cover Page</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr><w:footerReference w:type="default" r:id="rIdF1"/><w:pgNumType w:start="1"/></w:sectPr></w:pPr></w:p>
    <w:p><w:r><w:t>Chapter 1 Body</w:t></w:r></w:p>
    <w:sectPr><w:footerReference w:type="default" r:id="rIdF2"/><w:pgNumType w:start="1"/></w:sectPr>
  </w:body>
</w:document>`,
	})
	doc, err := ParseDOCXBytes(docxBytes)
	if err != nil {
		t.Fatalf("ParseDOCXBytes: %v", err)
	}
	dto := doc.ToRenderDTO("/api/v1/reader/b1/asset", "f1")
	if len(dto.FooterProfiles) != 2 {
		t.Fatalf("expected 2 FooterProfiles, got %d", len(dto.FooterProfiles))
	}
	if len(dto.FooterProfiles[0].Blocks) != 0 {
		t.Fatalf("expected cover FooterProfiles[0] empty, got %+v", dto.FooterProfiles[0].Blocks)
	}
	if dto.FooterProfiles[1].PageNumStart == nil || *dto.FooterProfiles[1].PageNumStart != 1 {
		t.Fatalf("expected FooterProfiles[1] PageNumStart=1, got %+v", dto.FooterProfiles[1].PageNumStart)
	}
	if len(dto.FooterProfiles[1].Blocks) == 0 || dto.FooterProfiles[1].Blocks[0].Paragraph == nil || len(dto.FooterProfiles[1].Blocks[0].Paragraph.Runs) == 0 || dto.FooterProfiles[1].Blocks[0].Paragraph.Runs[0].FieldType != "page" {
		t.Fatalf("expected FooterProfiles[1] dynamic PAGE run, got %+v", dto.FooterProfiles[1].Blocks)
	}
	if len(dto.Sections[0].Blocks) < 2 || dto.Sections[0].Blocks[1].SectionLayoutIdx != 1 {
		t.Fatalf("expected second paragraph mapped to SectionLayoutIdx=1, got %+v", dto.Sections[0].Blocks)
	}
}
