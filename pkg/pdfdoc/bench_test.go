package pdfdoc

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"
)

func buildBenchPDF(pageCount int) []byte {
	var streamBuf bytes.Buffer
	streamBuf.WriteString("BT /F1 12 Tf ")
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&streamBuf, "1 0 0 1 72 %d Tm (Line %d: NovelHub fast PDF lexer and font cache verification.) Tj ", 760-i*14, i)
	}
	streamBuf.WriteString("ET")

	var zBuf bytes.Buffer
	zw := zlib.NewWriter(&zBuf)
	_, _ = zw.Write(streamBuf.Bytes())
	_ = zw.Close()
	zData := zBuf.Bytes()

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	var kids strings.Builder
	totalObjs := 3 + pageCount
	offsets := make([]int, totalObjs+1)

	offsets[1] = out.Len()
	out.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	for p := 0; p < pageCount; p++ {
		fmt.Fprintf(&kids, "%d 0 R ", 4+p)
	}
	offsets[2] = out.Len()
	fmt.Fprintf(&out, "2 0 obj\n<< /Type /Pages /Kids [%s] /Count %d >>\nendobj\n", kids.String(), pageCount)

	offsets[3] = out.Len()
	out.WriteString("3 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>\nendobj\n")

	for p := 0; p < pageCount; p++ {
		id := 4 + p
		offsets[id] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n<< /Type /Page /Parent 2 0 R /Resources << /Font << /F1 3 0 R >> >> /MediaBox [0 0 612 792] /Contents %d 0 R >>\nendobj\n", id, totalObjs+1)
	}

	offsets = append(offsets, out.Len())
	fmt.Fprintf(&out, "%d 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n", totalObjs+1, len(zData))
	out.Write(zData)
	out.WriteString("\nendstream\nendobj\n")

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return out.Bytes()
}

func BenchmarkOpenAndExtractPages(b *testing.B) {
	raw := buildBenchPDF(24)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := Open(raw)
		if err != nil {
			b.Fatalf("Open: %v", err)
		}
		pages, err := doc.ExtractPagesText()
		if err != nil || len(pages) != 24 {
			b.Fatalf("ExtractPagesText = (%d, %v)", len(pages), err)
		}
	}
}

func BenchmarkPDFLayoutHelpers(b *testing.B) {
	runs := []TextRun{
		{Text: "Chapter", FontSize: 18, Bold: true, Rect: [4]float64{72, 740, 130, 758}},
		{Text: "One:", FontSize: 18, Bold: true, Rect: [4]float64{136, 740, 175, 758}},
		{Text: "Overview", FontSize: 18, Bold: true, Rect: [4]float64{181, 740, 260, 758}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		blk, ok := buildBlockFromRuns(runs)
		if !ok || blk.Text == "" {
			b.Fatal("unexpected empty block")
		}
		_ = startsWithBullet("• First bullet item")
		_ = isStandaloneBulletText("•")
	}
}
