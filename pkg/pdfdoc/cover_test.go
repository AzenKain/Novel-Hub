package pdfdoc

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPDFDocRenderCoverSVG(t *testing.T) {
	content := strings.Join([]string{
		"BT /F1 18 Tf 24 720 Td (Resume - Do Duy Khanh) Tj ET",
		"BT /F1 10 Tf 24 680 Td (EDUCATION) Tj ET",
		"BT /F1 10 Tf 440 680 Td (DUAL DEGREE CANDIDATE) Tj ET",
		"BT /F1 11 Tf 24 650 Td (Backend Engineer experienced in Go and SQLite.) Tj ET",
	}, "\n")
	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R /Outlines 5 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> >> /Contents 4 0 R >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		`<< /Type /Outlines /First << /Title (Experience) /Dest [3 0 R /Fit] >> >>`,
		`<< /Title (Resume - Do Duy Khanh (ATS PDF)) /Author (Do Duy Khanh) >>`,
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objs)+1)
	for i, body := range objs {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)

	doc, err := Open(out.Bytes())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	svg := doc.RenderCoverSVG("", "")
	if !utf8.Valid(svg) {
		t.Fatal("RenderCoverSVG produced invalid UTF-8")
	}
	var parsed any
	if err := xml.Unmarshal(svg, &parsed); err != nil {
		t.Fatalf("RenderCoverSVG invalid XML: %v\n%s", err, string(svg))
	}
	s := string(svg)
	for _, want := range []string{
		`viewBox="0 0 400 560"`,
		`viewBox="0 0 612.0 792.0"`,
		"PDF",
		"Resume - Do Duy Khanh",
		"1 page · Do Duy Khanh",
		"DOCUMENT PREVIEW",
		"EDUCATION",
		"DUAL DEGREE CANDIDATE",
		"Backend Engineer experienced",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in pdfdoc SVG cover:\n%s", want, s)
		}
	}
	if strings.Contains(s, "NovelHub PDFCraft Engine") {
		t.Fatalf("unexpected engine watermark in pdfdoc cover:\n%s", s)
	}

	fb := RenderFallbackCoverSVG("Encrypted PDF", "")
	if err := xml.Unmarshal(fb, &parsed); err != nil {
		t.Fatalf("RenderFallbackCoverSVG invalid XML: %v", err)
	}
	if !strings.Contains(string(fb), "Encrypted PDF") || strings.Contains(string(fb), "NovelHub PDFCraft Engine") {
		t.Fatalf("unexpected fallback pdf cover: %s", string(fb))
	}
}
