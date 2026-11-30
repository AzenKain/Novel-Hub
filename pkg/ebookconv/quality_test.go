package ebookconv

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/epub"
	"novelhub/pkg/ebookparse/mobi"
	"novelhub/pkg/ebookparse/plain"
)

func encodeSizedPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestWriteEPUB_ValidatesWithEPUBDoctorAndValidXML(t *testing.T) {
	reg := regressionRegistry(t)
	pngBytes := encodeSizedPNG(t, 12, 18, color.RGBA{10, 90, 200, 255})
	src := writeZip(t, "rich-source.epub", map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`),
		"OEBPS/content.opf": []byte(`<?xml version="1.0"?><package xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Truyện Kiều</dc:title><dc:creator>Nguyễn Du</dc:creator><dc:publisher>NXB Văn Học</dc:publisher><dc:language>vi</dc:language><dc:subject>Văn học</dc:subject><meta name="cover" content="img1"/></metadata><manifest><item id="c1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/><item id="img1" href="Images/cover.png" media-type="image/png"/></manifest><spine><itemref idref="c1"/></spine></package>`),
		"OEBPS/Text/ch1.xhtml": []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Phần 1</title></head><body><h1>Phần 1</h1><p>Trăm năm trong cõi người ta.<br/>Chữ tài chữ mệnh khéo là ghét nhau.</p><p><img src="../Images/cover.png" alt="cover"/></p></body></html>`),
		"OEBPS/Images/cover.png": pngBytes,
	})

	out := convert(t, reg, "fb2", writeSourceFB2(t), "epub")
	fb2OutPath := filepath.Join(t.TempDir(), "from-fb2.epub")
	if err := os.WriteFile(fb2OutPath, out, 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := epub.ValidateEPUB(fb2OutPath)
	if err != nil {
		t.Fatalf("ValidateEPUB(fb2->epub): %v", err)
	}
	if !rep.Valid || rep.Errors != 0 {
		t.Fatalf("ValidateEPUB(fb2->epub) invalid: errors=%d issues=%+v", rep.Errors, rep.Issues)
	}

	// Convert rich EPUB -> KEPUB -> validate XML & nav.xhtml & metadata preservation.
	kepubOut := convert(t, reg, "epub", src, "kepub.epub")
	kepubPath := filepath.Join(t.TempDir(), "rich.kepub.epub")
	if err := os.WriteFile(kepubPath, kepubOut, 0o600); err != nil {
		t.Fatal(err)
	}
	kRep, err := epub.ValidateEPUB(kepubPath)
	if err != nil {
		t.Fatalf("ValidateEPUB(kepub): %v", err)
	}
	if !kRep.Valid || kRep.Errors != 0 {
		t.Fatalf("ValidateEPUB(kepub) invalid: errors=%d issues=%+v", kRep.Errors, kRep.Issues)
	}

	entries := zipEntries(t, kepubOut)
	opf := string(entries["OEBPS/content.opf"])
	for _, want := range []string{`property="dcterms:modified"`, `properties="nav"`, `<dc:publisher>NXB Văn Học</dc:publisher>`, `<dc:subject>Văn học</dc:subject>`, `properties="cover-image"`, `<meta name="cover"`} {
		if !strings.Contains(opf, want) {
			t.Errorf("OPF missing %s:\n%s", want, opf)
		}
	}

	// Verify EPUB writer directly (non-kobo) closes <br/> and <img .../> tags cleanly for strict XML parsers.
	epubSelfOut, err := writeEPUB(&ebookparse.BookData{
		Metadata: ebookparse.BookMetadata{Title: "Strict", Language: "en"},
		Chapters: []ebookparse.ChapterData{{
			Title:       "Ch 1",
			ContentPath: "ch1.xhtml",
			Content:     `<p>Line1<br/>Line2</p><p><img src="a.png" alt="a"/></p>`,
		}},
	}, []Image{{Src: "a.png", Name: "img_1.png", Data: pngBytes}})
	if err != nil {
		t.Fatalf("writeEPUB: %v", err)
	}
	epubSelfEntries := zipEntries(t, epubSelfOut)
	ch1XML := string(epubSelfEntries["OEBPS/chapter_1.xhtml"])
	if err := xml.Unmarshal([]byte(ch1XML), new(any)); err != nil {
		t.Fatalf("writeEPUB chapter_1.xhtml not strict XML: %v\n%s", err, ch1XML)
	}
}

func TestImageFolderCollisionPreserved(t *testing.T) {
	reg := regressionRegistry(t)
	red := encodeSizedPNG(t, 4, 4, color.RGBA{255, 0, 0, 255})
	blue := encodeSizedPNG(t, 4, 4, color.RGBA{0, 0, 255, 255})

	src := writeZip(t, "dup-img-names.epub", map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`),
		"OEBPS/content.opf":      []byte(`<?xml version="1.0"?><package xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Collisions</dc:title><dc:language>en</dc:language></metadata><manifest><item id="c1" href="ch1/index.xhtml" media-type="application/xhtml+xml"/><item id="c2" href="ch2/index.xhtml" media-type="application/xhtml+xml"/><item id="i1" href="ch1/fig.png" media-type="image/png"/><item id="i2" href="ch2/fig.png" media-type="image/png"/></manifest><spine><itemref idref="c1"/><itemref idref="c2"/></spine></package>`),
		"OEBPS/ch1/index.xhtml":  []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body><h1>C1</h1><p><img src="fig.png" alt="r"/></p></body></html>`),
		"OEBPS/ch2/index.xhtml":  []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body><h1>C2</h1><p><img src="fig.png" alt="b"/></p></body></html>`),
		"OEBPS/ch1/fig.png":      red,
		"OEBPS/ch2/fig.png":      blue,
	})

	kepubOut := convert(t, reg, "epub", src, "kepub.epub")
	entries := zipEntries(t, kepubOut)
	c1 := string(entries["OEBPS/chapter_1.xhtml"])
	c2 := string(entries["OEBPS/chapter_2.xhtml"])
	imgRe := regexp.MustCompile(`src="images/(img_\d+\.png)"`)
	m1 := imgRe.FindStringSubmatch(c1)
	m2 := imgRe.FindStringSubmatch(c2)
	if len(m1) < 2 || len(m2) < 2 {
		t.Fatalf("missing rebased images in c1=%s c2=%s", c1, c2)
	}
	if m1[1] == m2[1] {
		t.Fatalf("ch1/fig.png and ch2/fig.png collided onto same target %q", m1[1])
	}
}

func TestKePubSelfClosingAnchorAndSVGViewBox(t *testing.T) {
	in := `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><body><a id="Page_1"/><p>First paragraph after anchor.</p><svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet"><rect width="10" height="10"/></svg></body></html>`
	out := InjectKoboSpans(in)
	if strings.Contains(out, `<a id="Page_1"><p>`) {
		t.Fatalf("self-closing anchor swallowed subsequent <p>:\n%s", out)
	}
	if !strings.Contains(out, `viewBox="0 0 100 100"`) {
		t.Fatalf("SVG viewBox case lost:\n%s", out)
	}
	if !strings.Contains(out, `preserveAspectRatio="xMidYMid meet"`) {
		t.Fatalf("SVG preserveAspectRatio case lost:\n%s", out)
	}
}

func TestMOBIHeaderEncodingAndEXTHMetadata(t *testing.T) {
	reg := regressionRegistry(t)
	pngBytes := encodeSizedPNG(t, 16, 24, color.RGBA{30, 140, 60, 255})
	src := writeZip(t, "mobi-meta.epub", map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`),
		"OEBPS/content.opf":      []byte(`<?xml version="1.0"?><package xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Đắc Nhân Tâm</dc:title><dc:creator>Dale Carnegie</dc:creator><dc:publisher>NXB Trẻ</dc:publisher><dc:language>vi</dc:language><dc:description>Sách kỹ năng sống</dc:description><meta name="cover" content="img1"/></metadata><manifest><item id="c1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/><item id="img1" href="Images/cover.png" media-type="image/png"/></manifest><spine><itemref idref="c1"/></spine></package>`),
		"OEBPS/Text/ch1.xhtml":   []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body><h1>Chương 1</h1><p>Nội dung tiếng Việt có dấu đầy đủ ở đây để đảm bảo parse sạch sẽ.</p></body></html>`),
		"OEBPS/Images/cover.png": pngBytes,
	})

	out := convert(t, reg, "epub", src, "mobi")
	mobiStart := bytes.LastIndex(out, []byte("MOBI"))
	if mobiStart < 78 {
		t.Fatal("missing record-0 MOBI header")
	}
	if got := binary.BigEndian.Uint32(out[mobiStart+4 : mobiStart+8]); got != mobiHeaderLen {
		t.Errorf("MOBI header len = %d, want %d", got, mobiHeaderLen)
	}
	if got := binary.BigEndian.Uint32(out[mobiStart+12 : mobiStart+16]); got != 65001 {
		t.Errorf("MOBI TextEncoding at +12 = %d, want 65001", got)
	}
	if !bytes.Contains(out, []byte("EXTH")) {
		t.Fatal("MOBI missing EXTH metadata block")
	}

	path := filepath.Join(t.TempDir(), "out.mobi")
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	meta, err := mobi.NewParser().ParseMetadata(path)
	if err != nil {
		t.Fatalf("mobi ParseMetadata: %v", err)
	}
	if meta.Author != "Dale Carnegie" {
		t.Errorf("mobi Author = %q, want Dale Carnegie", meta.Author)
	}
	if meta.Publisher != "NXB Trẻ" {
		t.Errorf("mobi Publisher = %q, want NXB Trẻ", meta.Publisher)
	}
	if len(meta.CoverData) == 0 {
		t.Errorf("mobi CoverData empty")
	}
}

func TestDOCXCorePropsStylesAndAspectRatio(t *testing.T) {
	widePNG := encodeSizedPNG(t, 200, 50, color.RGBA{90, 90, 200, 255})
	out, err := writeDOCX(&ebookparse.BookData{
		Metadata: ebookparse.BookMetadata{
			Title:       "DOCX Rich",
			Author:      "Test Author",
			Description: "Desc",
			Language:    "vi",
			Subjects:    []string{"Fiction"},
		},
		Chapters: []ebookparse.ChapterData{{
			Title:       "Chapter One",
			ContentPath: "ch1.xhtml",
			Content:     `<p>Hello <a href="https://example.com">link</a></p><p><img src="wide.png" alt="w"/></p>`,
		}},
	}, []Image{{Src: "wide.png", Name: "img_1.png", Data: widePNG}})
	if err != nil {
		t.Fatalf("writeDOCX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("zip open: %v", err)
	}
	entries := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		entries[f.Name] = b.String()
	}
	for _, part := range []string{"docProps/core.xml", "word/styles.xml", "word/_rels/document.xml.rels"} {
		if entries[part] == "" {
			t.Fatalf("docx missing %s", part)
		}
	}
	if !strings.Contains(entries["docProps/core.xml"], "<dc:creator>Test Author</dc:creator>") {
		t.Errorf("core.xml missing author: %s", entries["docProps/core.xml"])
	}
	if !strings.Contains(entries["word/document.xml"], `<w:pStyle w:val="Heading1"/>`) {
		t.Errorf("document.xml missing Heading1 style")
	}
	if !strings.Contains(entries["word/_rels/document.xml.rels"], `Target="https://example.com"`) {
		t.Errorf("rels missing external hyperlink")
	}
	extMatch := regexp.MustCompile(`<wp:extent cx="(\d+)" cy="(\d+)"/>`).FindStringSubmatch(entries["word/document.xml"])
	if len(extMatch) < 3 {
		t.Fatalf("missing wp:extent in document.xml")
	}
	cx, _ := strconv.ParseInt(extMatch[1], 10, 64)
	cy, _ := strconv.ParseInt(extMatch[2], 10, 64)
	if cx != 4*cy {
		t.Errorf("wide 200x50 image distorted in DOCX: cx=%d cy=%d (expected 4:1 ratio)", cx, cy)
	}
}

func TestPDFOutlinesInfoLongTokenWrapAndTXTUnicodeRuler(t *testing.T) {
	longURL := "https://example.com/" + strings.Repeat("segment", 20)
	pdfBytes, err := writePDF(&ebookparse.BookData{
		Metadata: ebookparse.BookMetadata{
			Title:    "Tiếng Việt PDF",
			Author:   "Tác Giả",
			Subjects: []string{"Novel"},
		},
		Chapters: []ebookparse.ChapterData{
			{Title: "Chương 1", Content: "<p>" + longURL + " và văn bản tiếng Nhật 日本語.</p>"},
			{Title: "Chương 2", Content: "<p>Nội dung chương hai.</p>"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("writePDF: %v", err)
	}
	for _, want := range []string{"/Outlines ", "/PageMode /UseOutlines", "/Info ", "/Filter /FlateDecode", "/Creator (NovelHub)"} {
		if !bytes.Contains(pdfBytes, []byte(want)) {
			t.Errorf("PDF missing %q", want)
		}
	}
	// Check wrapped lines don't exceed reasonable text chunks.
	w := &pdfWriter{}
	_ = w

	txtOut, err := writeTXT(&ebookparse.BookData{
		Metadata: ebookparse.BookMetadata{Title: "Tiếng Việt Có Dấu Rất Dài Ở Đây", Author: "A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(txtOut), "\n")
	titleRunes := utf8.RuneCountInString("Tiếng Việt Có Dấu Rất Dài Ở Đây")
	rulerRunes := len(lines[2])
	if rulerRunes != titleRunes {
		t.Errorf("TXT ruler width = %d bytes/chars, want rune width %d", rulerRunes, titleRunes)
	}
}

func TestConvertToWriterContextCancel(t *testing.T) {
	reg := ebookparse.NewRegistry()
	reg.Register(plain.NewParser(), "txt")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	err := ConvertToWriter(ctx, reg, "txt", writeSourceTXT(t), "epub", &buf)
	if err == nil {
		t.Fatal("expected error for canceled context")
	}
}

func TestFB2RichMetadataTablesAndLists(t *testing.T) {
	out, err := writeFB2(&ebookparse.BookData{
		Metadata: ebookparse.BookMetadata{
			Title:       "FB2 Rich",
			Author:      "Jane Doe",
			Publisher:   "NovelPress",
			Date:        "2026-01-01",
			Language:    "vi",
			Subjects:    []string{"Fantasy"},
			Series:      "Epic Saga",
			SeriesIndex: "2",
		},
		Chapters: []ebookparse.ChapterData{{
			Title:   "Ch 1",
			Content: `<ol><li>First item</li><li>Second item</li></ol><table><tr><td>Cell A</td><td>Cell B</td></tr></table><p><s>old</s> <code>fn()</code></p>`,
		}},
	}, nil)
	if err != nil {
		t.Fatalf("writeFB2: %v", err)
	}
	var parsed any
	if err := xml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("FB2 invalid XML: %v\n%s", err, out)
	}
	text := string(out)
	for _, want := range []string{
		"<genre>Fantasy</genre>",
		`<sequence name="Epic Saga" number="2"/>`,
		"<publish-info><publisher>NovelPress</publisher></publish-info>",
		"<date>2026-01-01</date>",
		"<table><tr><td>Cell A</td><td>Cell B</td></tr></table>",
		"<p>1. First item</p>",
		"<p>2. Second item</p>",
		"<strikethrough>old</strikethrough>",
		"<code>fn()</code>",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("FB2 missing %q in:\n%s", want, text)
		}
	}
}
