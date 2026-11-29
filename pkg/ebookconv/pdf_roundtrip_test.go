package ebookconv

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPDFRoundTripViaPdfdoc(t *testing.T) {
	reg := regressionRegistry(t)
	pngBytes := encodePNG(t, color.RGBA{20, 120, 220, 255})
	manifest := `<?xml version="1.0"?><package xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Vietnamese PDF RoundTrip</dc:title><dc:creator>NovelHub Author</dc:creator><dc:language>vi</dc:language></metadata><manifest><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="c1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/><item id="img1" href="Images/cover.png" media-type="image/png"/></manifest><spine toc="ncx"><itemref idref="c1"/></spine></package>`
	chapter := `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Chương một</title></head><body><h1>Chương một</h1><p>Chương một có hình minh họa tiếng Việt rõ nét.</p><p><img src="../Images/cover.png" alt="cover"/></p></body></html>`
	src := writeZip(t, "real_vn.epub", map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`),
		"OEBPS/content.opf":      []byte(manifest),
		"OEBPS/toc.ncx":          []byte(`<?xml version="1.0"?><ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap><navPoint id="n1" playOrder="1"><navLabel><text>Chương một</text></navLabel><content src="Text/ch1.xhtml"/></navPoint></navMap></ncx>`),
		"OEBPS/Text/ch1.xhtml":   []byte(chapter),
		"OEBPS/Images/cover.png": pngBytes,
	})

	// Convert Vietnamese EPUB -> PDF using ebookconv's pure-Go writer.
	pdfBytes := convert(t, reg, "epub", src, "pdf")
	pdfPath := filepath.Join(t.TempDir(), "roundtrip.pdf")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o600); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	// Parse that PDF back and convert PDF -> TXT to prove full round-trip decoding.
	txtBytes := convert(t, reg, "pdf", pdfPath, "txt")
	text := string(txtBytes)
	if !strings.Contains(text, "Chương một có hình minh họa tiếng Việt rõ nét.") {
		t.Fatalf("PDF -> TXT round-trip lost Vietnamese prose, got:\n%s", text)
	}

	// Also verify PNG image embedded inside the generated PDF survives PDF -> CBZ conversion!
	cbzBytes := convert(t, reg, "pdf", pdfPath, "cbz")
	names := zipNames(t, cbzBytes)
	if len(names) == 0 {
		t.Fatalf("PDF -> CBZ produced no extracted images")
	}
}
