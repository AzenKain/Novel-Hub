package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"novelhub/pkg/ebookparse"
)

func TestPDFEmbeddedImageAssets(t *testing.T) {
	jpeg := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0xff, 0xd9}
	data := append([]byte("%PDF-1.7\nstream\n"), jpeg...)
	data = append(data, []byte("\nendstream\n%%EOF")...)

	path := filepath.Join(t.TempDir(), "fixture.pdf")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	parser := NewParser()
	images, err := parser.ListImages(path)
	if err != nil {
		t.Fatalf("ListImages returned error: %v", err)
	}
	if len(images) != 1 || images[0] != "images/embedded-0001.jpg" {
		t.Fatalf("images = %#v, want embedded jpeg", images)
	}

	asset, err := parser.GetAsset(path, images[0])
	if err != nil {
		t.Fatalf("GetAsset returned error: %v", err)
	}
	if !bytes.Equal(asset, jpeg) {
		t.Fatalf("asset = %x, want %x", asset, jpeg)
	}
}

func TestPDFMetadataTextAndCoverExtraction(t *testing.T) {
	var rgb []byte
	for i := 0; i < 120*180; i++ {
		rgb = append(rgb, byte(i%250), byte((i*3)%250), 180)
	}
	var imgZ bytes.Buffer
	zw := zlib.NewWriter(&imgZ)
	_, _ = zw.Write(rgb)
	_ = zw.Close()

	content := "BT /F1 18 Tf 72 720 Td (Chapter One) Tj ET\nBT /F1 12 Tf 72 690 Td (Real PDF prose extracted cleanly.) Tj ET\nq 120 0 0 180 72 480 cm /Im1 Do Q"
	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R /Outlines 6 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> /XObject << /Im1 5 0 R >> >> /Contents 4 0 R >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 120 /Height 180 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", imgZ.Len(), imgZ.Bytes()),
		`<< /Type /Outlines /First << /Title (Chapter One) /Dest [3 0 R /Fit] >> >>`,
		`<< /Title (Parsed PDF Book) /Author (Ada Lovelace) /Subject (Computer Science) /Keywords (math, engines) >>`,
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
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 7 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)

	path := filepath.Join(t.TempDir(), "real.pdf")
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatalf("write real.pdf: %v", err)
	}

	p := NewParser()
	meta, err := p.ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.Title != "Parsed PDF Book" || meta.Author != "Ada Lovelace" || meta.Description != "Computer Science" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	if meta.IsDefaultCover || meta.CoverType != "image/png" || len(meta.CoverData) == 0 {
		t.Fatalf("expected extracted PNG cover, got default=%v type=%s len=%d", meta.IsDefaultCover, meta.CoverType, len(meta.CoverData))
	}

	spine, err := p.ParseSpine(path)
	if err != nil || len(spine) != 1 || spine[0].ContentPath != ebookparse.RawFileContentPath {
		t.Fatalf("ParseSpine should preserve RawFileContentPath for reader, got: %+v, err=%v", spine, err)
	}

	plainChapters, err := p.ExtractPlainTextChapters(path)
	if err != nil || len(plainChapters) == 0 {
		t.Fatalf("ExtractPlainTextChapters: %v", err)
	}
	if !strings.Contains(plainChapters[0].Content, "Real PDF prose extracted cleanly.") {
		t.Fatalf("extracted plain text missing prose: %q", plainChapters[0].Content)
	}

	book, err := p.ParseBook(path)
	if err != nil || len(book.Chapters) == 0 {
		t.Fatalf("ParseBook: %v", err)
	}
	if !strings.Contains(book.Chapters[0].Content, "<h2>Chapter One</h2>") {
		t.Fatalf("expected heading HTML in ParseBook chapter: %s", book.Chapters[0].Content)
	}

	imgs, err := p.ListImages(path)
	if err != nil || len(imgs) != 1 || imgs[0] != "images/pdf-img-0001.png" {
		t.Fatalf("ListImages = %#v, err=%v", imgs, err)
	}
	if gotImg, err := p.GetAsset(path, imgs[0]); err != nil || !bytes.Equal(gotImg, meta.CoverData) {
		t.Fatalf("GetAsset mismatch: err=%v len=%d", err, len(gotImg))
	}
}

func TestPDFTextOnlyUsesPDFCraftCoverNotDefaultPurpleSVG(t *testing.T) {
	content := "BT /F1 18 Tf 72 720 Td (Resume - Do Duy Khanh) Tj ET\nBT /F1 12 Tf 72 690 Td (Software Engineer resume without images.) Tj ET"
	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> >> /Contents 4 0 R >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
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
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)

	path := filepath.Join(t.TempDir(), "resume.pdf")
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	meta, err := NewParser().ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	s := string(meta.CoverData)
	if !meta.IsDefaultCover || meta.CoverType != "image/svg+xml" || !strings.Contains(s, "DOCUMENT PREVIEW") {
		t.Fatalf("expected PDFCraft SVG cover, got default=%v type=%q body=%s", meta.IsDefaultCover, meta.CoverType, s)
	}
	if strings.Contains(s, "NOVELHUB DIGITAL") || strings.Contains(s, "NovelHub PDFCraft Engine") {
		t.Fatalf("unexpected legacy or engine watermark text cover:\n%s", s)
	}
	combMeta, combSpine, err := NewParser().ParseMetadataAndSpine(path)
	if err != nil || combMeta == nil || len(combSpine) == 0 {
		t.Fatalf("ParseMetadataAndSpine: err=%v spine=%v", err, combSpine)
	}
}
