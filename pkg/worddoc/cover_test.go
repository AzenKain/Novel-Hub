package worddoc

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWordDocRenderCoverSVG(t *testing.T) {
	doc := NewDocument(FormatDOCX)
	doc.Metadata.Title = "KLTN A44519 DoDuyKhanh — Thesis Report"
	doc.Metadata.Author = "TUNG HA"
	doc.AddImage(EmbeddedImage{
		Path:      "word/media/logo.png",
		MediaType: "image/png",
		Data:      []byte{0x89, 'P', 'N', 'G', 1, 2, 3},
	})
	h1 := 0
	doc.Blocks = []Block{
		NewParaBlock(&Paragraph{
			Props: ParaProps{OutlineLevel: &h1},
			Runs:  []Run{{Text: "Chương 1: Tổng quan hệ thống"}},
		}),
		NewParaBlock(&Paragraph{
			Runs: []Run{{Text: "Tài liệu trình bày kiến trúc phân tầng và bộ đọc đa định dạng cho NovelHub."}},
		}),
		NewTableBlock(&Table{
			Rows: []TableRow{{
				Cells: []TableCell{
					{Blocks: []Block{NewParaBlock(&Paragraph{Runs: []Run{{Text: "Hạng mục"}}})}},
					{Blocks: []Block{NewParaBlock(&Paragraph{Runs: []Run{{Text: "Trạng thái"}}})}},
				},
			}},
		}),
	}

	svg := doc.RenderCoverSVGWithMeta("docx", "", "")
	if !utf8.Valid(svg) {
		t.Fatal("RenderCoverSVGWithMeta produced invalid UTF-8")
	}
	var parsed any
	if err := xml.Unmarshal(svg, &parsed); err != nil {
		t.Fatalf("RenderCoverSVGWithMeta produced invalid XML: %v\n%s", err, string(svg))
	}
	s := string(svg)
	for _, want := range []string{"DOCX", "KLTN A44519", "TUNG HA", "DOCUMENT PREVIEW", "Chương 1:", "NovelHub WordCraft Engine"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in worddoc SVG cover:\n%s", want, s)
		}
	}

	var nilDoc *Document
	fb := nilDoc.RenderCoverSVGWithMeta("doc", "Broken Doc", "")
	if err := xml.Unmarshal(fb, &parsed); err != nil {
		t.Fatalf("nil RenderCoverSVGWithMeta invalid XML: %v", err)
	}
	if !strings.Contains(string(fb), "DOC") || !strings.Contains(string(fb), "Broken Doc") {
		t.Fatalf("expected fallback WordCraft SVG, got:\n%s", string(fb))
	}
}
