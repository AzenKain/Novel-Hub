package worddoc

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWordDocRenderCoverSVG(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	img.Set(1, 1, color.RGBA{R: 29, G: 78, B: 216, A: 255})
	_ = png.Encode(&pngBuf, img)

	doc := NewDocument(FormatDOCX)
	doc.Metadata.Title = "KLTN A44519 DoDuyKhanh — Thesis Report"
	doc.Metadata.Author = "TUNG HA"
	doc.AddImage(EmbeddedImage{
		Path:      "word/media/logo.png",
		MediaType: "image/png",
		Data:      pngBuf.Bytes(),
	})

	bigSz := 28.0
	doc.Blocks = []Block{
		NewParaBlock(&Paragraph{
			Props: ParaProps{Align: AlignCenter},
			Runs: []Run{
				{Text: "TRƯỜNG ĐẠI HỌC THĂNG LONG", Props: CharProps{Bold: TriTrue}},
				{IsRule: true},
			},
		}),
		NewParaBlock(&Paragraph{
			Props: ParaProps{Align: AlignCenter},
			Runs:  []Run{{ImagePath: "word/media/logo.png"}},
		}),
		NewParaBlock(&Paragraph{
			Props: ParaProps{Align: AlignCenter},
			Runs:  []Run{{Text: "KHÓA LUẬN TỐT NGHIỆP", Props: CharProps{Bold: TriTrue, FontSizePt: &bigSz}}},
		}),
		NewParaBlock(&Paragraph{
			Runs: []Run{
				{IsTab: true},
				{Text: "GIẢNG VIÊN HƯỚNG DẪN:", Props: CharProps{Bold: TriTrue}},
				{IsTab: true},
				{Text: "ThS. NGÔ MẠNH CƯỜNG", Props: CharProps{Bold: TriTrue}},
			},
		}),
		NewParaBlock(&Paragraph{
			Props: ParaProps{Align: AlignCenter},
			Runs: []Run{
				{IsSoftPageBreak: true},
				{Text: "LỜI CẢM ƠN (PAGE 2 SHOULD NOT LEAK)"},
			},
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
	for _, want := range []string{
		"DOCX",
		"KLTN A44519",
		"TUNG HA",
		"DOCUMENT PREVIEW",
		`text-anchor="middle"`,
		"<line ",
		`href="data:image/png;base64,`,
		"KHÓA LUẬN TỐT NGHIỆP",
		`x="72"`,
		`x="236"`,
		"GIẢNG VIÊN HƯỚNG DẪN:",
		"ThS. NGÔ MẠNH CƯỜNG",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in worddoc SVG cover:\n%s", want, s)
		}
	}
	if strings.Contains(s, "PAGE 2 SHOULD NOT LEAK") {
		t.Fatalf("Page 2 content leaked past soft page break:\n%s", s)
	}
	if strings.Contains(s, "NovelHub WordCraft Engine") {
		t.Fatalf("unexpected engine watermark in worddoc cover:\n%s", s)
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
