package epub

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func buildBenchEPUB(b *testing.B, chapters int) string {
	b.Helper()
	var manifest, spine, ncx bytes.Buffer
	entries := map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`),
	}
	for i := 1; i <= chapters; i++ {
		id := fmt.Sprintf("c%d", i)
		href := fmt.Sprintf("Text/ch%d.xhtml", i)
		fmt.Fprintf(&manifest, `<item id="%s" href="%s" media-type="application/xhtml+xml"/>`, id, href)
		fmt.Fprintf(&spine, `<itemref idref="%s"/>`, id)
		fmt.Fprintf(&ncx, `<navPoint id="n%d" playOrder="%d"><navLabel><text>Chapter %d</text></navLabel><content src="%s"/></navPoint>`, i, i, i, href)
		entries["OEBPS/"+href] = fmt.Appendf(nil, `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Chapter %d</title></head><body><h1>Chapter %d</h1><p>NovelHub EPUB zip index benchmark body paragraph %d.</p></body></html>`, i, i, i)
	}
	entries["OEBPS/Images/img1.png"] = []byte("\x89PNG\r\n\x1a\n1234")
	entries["OEBPS/Images/img2.png"] = []byte("\x89PNG\r\n\x1a\n5678")
	manifest.WriteString(`<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="i1" href="Images/img1.png" media-type="image/png"/><item id="i2" href="Images/img2.png" media-type="image/png"/>`)
	entries["OEBPS/content.opf"] = fmt.Appendf(nil, `<?xml version="1.0"?><package xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Bench EPUB</dc:title><dc:creator>NovelHub</dc:creator><dc:language>en</dc:language></metadata><manifest>%s</manifest><spine toc="ncx">%s</spine></package>`, manifest.String(), spine.String())
	entries["OEBPS/toc.ncx"] = fmt.Appendf(nil, `<?xml version="1.0"?><ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>%s</navMap></ncx>`, ncx.String())

	p := filepath.Join(b.TempDir(), "bench.epub")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		b.Fatalf("write epub: %v", err)
	}
	return p
}

func BenchmarkEPUBParseBookAndBatchAssets(b *testing.B) {
	path := buildBenchEPUB(b, 30)
	p := NewParser()
	b.ReportAllocs()
	
	for b.Loop() {
		book, err := p.ParseBook(path)
		if err != nil || len(book.Chapters) != 30 {
			b.Fatalf("ParseBook = (%d, %v)", len(book.Chapters), err)
		}
		assets, err := p.GetAssets(path, []string{"OEBPS/Images/img1.png", "OEBPS/Images/img2.png"})
		if err != nil || len(assets) != 2 {
			b.Fatalf("GetAssets = (%d, %v)", len(assets), err)
		}
	}
}

func TestLookupZIPFileDirectMatchesIndexLookup(t *testing.T) {
	tmp := t.TempDir()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"./OEBPS/Text/ch1.xhtml", "OEBPS/Images/Cover.JPG", "OEBPS/Images/cover.jpg"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(name))
	}
	_ = zw.Close()
	epubPath := filepath.Join(tmp, "lookup.epub")
	if err := os.WriteFile(epubPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	idx := newZipEntryIndex(r)

	for _, query := range []string{
		"./OEBPS/Text/ch1.xhtml",
		"OEBPS/Text/ch1.xhtml",
		"OEBPS/Images/cover.jpg",
		"oebps/images/cover.jpg",
		"OEBPS/Images/Cover%2EJPG",
		"missing.png",
	} {
		wantFile, wantErr := idx.lookup(query)
		gotFile, gotErr := lookupZIPFileDirect(r.File, query)
		if (wantErr == nil) != (gotErr == nil) {
			t.Fatalf("query %q: err mismatch want=%v got=%v", query, wantErr, gotErr)
		}
		if wantFile != nil && gotFile != nil && wantFile.Name != gotFile.Name {
			t.Fatalf("query %q: got entry %q, want %q", query, gotFile.Name, wantFile.Name)
		}
	}
}

func BenchmarkEPUBGetAssetDirect(b *testing.B) {
	path := buildBenchEPUB(b, 60)
	p := NewParser()
	b.ReportAllocs()
	
	for b.Loop() {
		data, err := p.GetAsset(path, "OEBPS/Images/img2.png")
		if err != nil || len(data) == 0 {
			b.Fatalf("GetAsset = (%d, %v)", len(data), err)
		}
	}
}
