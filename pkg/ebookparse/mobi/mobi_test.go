package mobi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTMLDocumentToReaderHTMLFallsBackToFragments(t *testing.T) {
	raw := `<html><body><div></div></body></html><html><body><p>Readable KF8 fragment text lives here.</p></body></html>`
	html := htmlDocumentToReaderHTML(raw)
	if strings.Contains(html, "cannot decode yet") {
		t.Fatalf("unexpected unsupported html: %s", html)
	}
	if !strings.Contains(html, "Readable KF8 fragment text lives here.") {
		t.Fatalf("expected readable fragment, got %s", html)
	}
}

func TestHTMLDocumentToReaderHTMLRewritesKindleImages(t *testing.T) {
	raw := `<html><body><p>Readable text</p><a href="kindle:pos:fid:0002:off:0000000000">TOC item</a><img src="kindle:embed:0008?mime=image/jpeg" alt="cover"><img src="kindle:flow:0005?mime=image/svg+xml"><img recindex="00003"><p>More text</p></body></html>`
	html := htmlDocumentToReaderHTML(raw)
	if strings.Contains(html, "kindle:") {
		t.Fatalf("expected kindle scheme references to be rewritten, got %s", html)
	}
	if !strings.Contains(html, `src="images/kindle-0008.img`) {
		t.Fatalf("expected kindle:embed rewritten to asset path, got %s", html)
	}
	if !strings.Contains(html, `src="images/record-0003.img"`) {
		t.Fatalf("expected recindex rewritten to asset path, got %s", html)
	}
	if strings.Contains(html, "href=") {
		t.Fatalf("expected kindle link href to be removed, got %s", html)
	}
	if !strings.Contains(html, "Readable text") || !strings.Contains(html, "TOC item") || !strings.Contains(html, "More text") {
		t.Fatalf("expected text content to remain, got %s", html)
	}
}

func TestMobiRecordRefIndexResolution(t *testing.T) {
	if idx, ok := mobiRecordRefIndex("images/record-0001.img"); !ok || idx != 1 {
		t.Fatalf("expected record 1, got %d %v", idx, ok)
	}
}

func TestHTMLDocumentToReaderHTMLStripsBrokenAttributeText(t *testing.T) {
	raw := `<html><body><h1>Quyển Thứ Nhất</h1><p>Tôi yêu em.</p> ize="4">-- Rabindranath Tagore<p>HỒ SƠ TÂM LÝ PHẠM TỘI</p></body></html>`
	html := htmlDocumentToReaderHTML(raw)
	if strings.Contains(html, `ize="4">`) {
		t.Fatalf("expected broken attribute fragment to be removed, got %s", html)
	}
	if !strings.Contains(html, "Rabindranath Tagore") {
		t.Fatalf("expected readable text to remain, got %s", html)
	}
}

func TestHTMLDocumentToReaderHTMLKeepsValidTagAttributes(t *testing.T) {
	raw := `<html><body><p><font size="4">Tôi chữa trị cho em.</font></p></body></html>`
	html := normalizeMobiSectionHTML(htmlDocumentToReaderHTML(raw))
	if !strings.Contains(html, `<font size="4">`) {
		t.Fatalf("expected valid font tag to remain, got %s", html)
	}
	if !strings.Contains(html, "Tôi chữa trị cho em.") {
		t.Fatalf("expected readable text to remain, got %s", html)
	}
}

func TestHTMLDocumentToReaderHTMLNormalizesParagraphPresentationAttrs(t *testing.T) {
	raw := `<html><body><p height="1em" width="0pt" align="center"><font size="4"><b>Chương 1</b></font></p></body></html>`
	html := normalizeMobiSectionHTML(htmlDocumentToReaderHTML(raw))
	if !strings.Contains(html, `height="1em"`) || !strings.Contains(html, `width="0pt"`) {
		t.Fatalf("expected legacy paragraph attrs to remain, got %s", html)
	}
	if !strings.Contains(html, `<font size="4"><b>Chương 1</b></font>`) {
		t.Fatalf("expected centered paragraph formatting to remain, got %s", html)
	}
}

func TestHTMLDocumentToReaderHTMLStripsEscapedEmptyAnchorText(t *testing.T) {
	raw := `<html><body><p>chạy từ &lt;a id="x.10355"&gt;&lt;/a&gt;Cách Thử đến Phương Mai</p></body></html>`
	html := normalizeMobiSectionHTML(htmlDocumentToReaderHTML(raw))
	if strings.Contains(html, `&lt;a id="x.10355"&gt;&lt;/a&gt;`) {
		t.Fatalf("expected escaped empty anchor fragment to be removed, got %s", html)
	}
	if !strings.Contains(html, "Cách Thử đến Phương Mai") {
		t.Fatalf("expected readable text to remain, got %s", html)
	}
}

func TestSplitMobiSectionsKeepsTOCAndSplitsChapters(t *testing.T) {
	readerHTML := htmlDocumentToReaderHTML(`<html><body>
		<h2>Table of Contents</h2>
		<ul><li><a href="kindle:pos:fid:0002:off:0">Chapter One</a></li></ul>
		<h1>Chapter One</h1>
		<p>This is the first chapter with enough readable words to keep the section.</p>
		<h1>Chapter Two</h1>
		<p>This is the second chapter with enough readable words to keep the section.</p>
	</body></html>`)

	sections := splitMobiSections(readerHTML, "Fallback")
	if len(sections) != 3 {
		t.Fatalf("sections = %d, want 3: %#v", len(sections), sections)
	}
	if sections[0].Title != "Table of Contents" ||
		sections[1].Title != "Chapter One" || sections[2].Title != "Chapter Two" {
		t.Fatalf("unexpected section titles: %#v", sections)
	}
	if strings.Contains(sections[1].Content, "Chapter Two") {
		t.Fatalf("second section contains third section content: %s", sections[1].Content)
	}
}

func TestSplitMobiSectionsUsesFileposNavigationWhenHeadingsAreMissing(t *testing.T) {
	body := `<p>Mục lục</p>` +
		`<a filepos=0000000000><b>Chapter One</b></a>` +
		`<a filepos=1111111111><b>Chapter Two</b></a>` +
		`<p>` + strings.Repeat("toc filler ", 180) + `</p>` +
		`<p><b>Chapter One</b></p><p>This is the first chapter with enough readable words to keep the section.</p>` +
		`<p><b>Chapter Two</b></p><p>This is the second chapter with enough readable words to keep the section.</p>`
	firstOffset := strings.LastIndex(body, `<p><b>Chapter One`)
	secondOffset := strings.LastIndex(body, `<p><b>Chapter Two`)
	body = strings.Replace(body, "filepos=0000000000", fmt.Sprintf("filepos=%010d", firstOffset), 1)
	body = strings.Replace(body, "filepos=1111111111", fmt.Sprintf("filepos=%010d", secondOffset), 1)

	sections := splitMobiSections(`<article class="novelhub-mobi">`+body+`</article>`, "Fallback")
	if len(sections) != 2 {
		t.Fatalf("sections = %d, want 2: %#v", len(sections), sections)
	}
	if sections[0].Title != "Chapter One" || sections[1].Title != "Chapter Two" {
		t.Fatalf("unexpected section titles: %#v", sections)
	}
	if strings.Contains(sections[0].Content, "Mục lục") || strings.Contains(sections[0].Content, "Chapter Two") {
		t.Fatalf("filepos section was not cut correctly: %s", sections[0].Content)
	}
}

func TestMobiListsAndLoadsEmbeddedImageAssets(t *testing.T) {
	jpeg := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0xff, 0xd9}
	path := writeMobiFixture(t, [][]byte{
		mobiHeaderRecord(2),
		[]byte("<html><body>text</body></html>"),
		jpeg,
	})

	parser := NewParser()
	images, err := parser.ListImages(path)
	if err != nil {
		t.Fatalf("ListImages returned error: %v", err)
	}
	if len(images) != 1 || images[0] != "images/kindle-0001.jpg" {
		t.Fatalf("images = %#v, want kindle image", images)
	}

	data, err := parser.GetAsset(path, images[0])
	if err != nil {
		t.Fatalf("GetAsset by listed name returned error: %v", err)
	}
	if !bytes.Equal(data, jpeg) {
		t.Fatalf("listed asset bytes = %x, want %x", data, jpeg)
	}

	data, err = parser.GetAsset(path, "kindle:embed:0001?mime=image/jpeg")
	if err != nil {
		t.Fatalf("GetAsset by kindle ref returned error: %v", err)
	}
	if !bytes.Equal(data, jpeg) {
		t.Fatalf("kindle asset bytes = %x, want %x", data, jpeg)
	}

	data, err = parser.GetAsset(path, "images/record-0002.jpg")
	if err != nil {
		t.Fatalf("GetAsset by record alias returned error: %v", err)
	}
	if !bytes.Equal(data, jpeg) {
		t.Fatalf("record asset bytes = %x, want %x", data, jpeg)
	}
}

func TestMobiListsRecordAssetsWithoutImageIndex(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00}
	path := writeMobiFixture(t, [][]byte{
		mobiHeaderRecord(0xffffffff),
		[]byte("text"),
		png,
	})

	parser := NewParser()
	images, err := parser.ListImages(path)
	if err != nil {
		t.Fatalf("ListImages returned error: %v", err)
	}
	if len(images) != 1 || images[0] != "images/record-0002.png" {
		t.Fatalf("images = %#v, want record image", images)
	}
}

func mobiHeaderRecord(firstImageIndex uint32) []byte {
	record := make([]byte, 16+0x60)
	mobiStart := 16
	copy(record[mobiStart:], []byte("MOBI"))
	binary.BigEndian.PutUint32(record[mobiStart+4:mobiStart+8], 0x60)
	binary.BigEndian.PutUint32(record[mobiStart+0x5c:mobiStart+0x60], firstImageIndex)
	return record
}

func writeMobiFixture(t *testing.T, records [][]byte) string {
	t.Helper()
	header := make([]byte, 78)
	copy(header[:32], []byte("Asset Fixture"))
	binary.BigEndian.PutUint16(header[76:78], uint16(len(records)))
	tableEnd := len(header) + len(records)*8
	data := make([]byte, tableEnd)
	copy(data, header)

	offset := tableEnd
	for index, record := range records {
		binary.BigEndian.PutUint32(data[78+index*8:82+index*8], uint32(offset))
		offset += len(record)
	}
	for _, record := range records {
		data = append(data, record...)
	}

	path := filepath.Join(t.TempDir(), "fixture.mobi")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func TestMobiHuffCDICAndCP1252AndTrailingFlags(t *testing.T) {
	// Construct a valid HUFF + CDIC compressed MOBI with Windows-1252 encoding and ExtraDataFlags.
	phrase0 := []byte("<html><body><p>Caf")
	phrase0 = append(phrase0, 0xe9, ' ', 0x97, ' ') // 'é' and '—' in Windows-1252
	phrase1 := []byte("HUFF/CDIC decompression decoded cleanly with full readable prose!</p></body></html>")
	totalText := len(phrase0) + len(phrase1)

	// Record 0: PalmDOC + MOBI header + EXTH Language (524)
	r0 := make([]byte, 16+0xe4+24)
	binary.BigEndian.PutUint16(r0[0:2], compressionHuff)
	binary.BigEndian.PutUint32(r0[4:8], uint32(totalText))
	binary.BigEndian.PutUint16(r0[8:10], 1) // 1 text record
	binary.BigEndian.PutUint16(r0[10:12], 4096)
	m := 16
	copy(r0[m:], []byte("MOBI"))
	binary.BigEndian.PutUint32(r0[m+4:m+8], 0xe4)   // headerLen
	binary.BigEndian.PutUint32(r0[m+12:m+16], 1252) // CP1252 encoding
	binary.BigEndian.PutUint32(r0[m+0x5c:m+0x60], 0xffffffff)
	binary.BigEndian.PutUint32(r0[m+0x60:m+0x64], 2) // HuffOffset = record 2
	binary.BigEndian.PutUint32(r0[m+0x64:m+0x68], 2) // HuffCount = 2 (HUFF + 1 CDIC)
	binary.BigEndian.PutUint32(r0[m+0xe0:m+0xe4], 1) // ExtraDataFlags bit 0 (overlap)
	exthOff := m + 0xe4
	copy(r0[exthOff:], []byte("EXTH"))
	binary.BigEndian.PutUint32(r0[exthOff+4:exthOff+8], 24)
	binary.BigEndian.PutUint32(r0[exthOff+8:exthOff+12], 1)
	binary.BigEndian.PutUint32(r0[exthOff+12:exthOff+16], 524) // Language
	binary.BigEndian.PutUint32(r0[exthOff+16:exthOff+20], 10)
	copy(r0[exthOff+20:exthOff+22], []byte("fr"))

	// Record 1: 1 text record: bits 0 then 1 (byte 0x40), plus 2-byte trailing overlap marker (size=1 -> last byte & 3 = 1 -> 2 bytes trimmed)
	rec1 := []byte{0x40, 0xaa, 0x01}

	// Record 2: HUFF table
	huff := make([]byte, 24+256*4+64*4)
	copy(huff[:4], []byte("HUFF"))
	binary.BigEndian.PutUint32(huff[16:20], 24)
	binary.BigEndian.PutUint32(huff[20:24], 24+256*4)
	for i := 0; i < 128; i++ {
		binary.BigEndian.PutUint32(huff[24+i*4:28+i*4], (0<<8)|0x80|1)
	}
	for i := 128; i < 256; i++ {
		binary.BigEndian.PutUint32(huff[24+i*4:28+i*4], (1<<8)|0x80|1)
	}

	// Record 3: CDIC table
	cdicHdr := 16
	offTableLen := 4 // 2 entries * 2 bytes
	p0Start := offTableLen
	p1Start := p0Start + 2 + len(phrase0)
	cdic := make([]byte, cdicHdr+p1Start+2+len(phrase1))
	copy(cdic[:4], []byte("CDIC"))
	binary.BigEndian.PutUint32(cdic[4:8], 16)
	binary.BigEndian.PutUint32(cdic[8:12], 2)
	binary.BigEndian.PutUint32(cdic[12:16], 4)
	binary.BigEndian.PutUint16(cdic[cdicHdr:cdicHdr+2], uint16(p0Start))
	binary.BigEndian.PutUint16(cdic[cdicHdr+2:cdicHdr+4], uint16(p1Start))
	binary.BigEndian.PutUint16(cdic[cdicHdr+p0Start:], uint16(0x8000|len(phrase0)))
	copy(cdic[cdicHdr+p0Start+2:], phrase0)
	binary.BigEndian.PutUint16(cdic[cdicHdr+p1Start:], uint16(0x8000|len(phrase1)))
	copy(cdic[cdicHdr+p1Start+2:], phrase1)

	path := writeMobiFixture(t, [][]byte{r0, rec1, huff, cdic})
	book, err := NewParser().ParseBook(path)
	if err != nil {
		t.Fatalf("ParseBook huff: %v", err)
	}
	if book.Metadata.Language != "fr" {
		t.Fatalf("Language = %q, want fr", book.Metadata.Language)
	}
	if len(book.Chapters) == 0 || !strings.Contains(book.Chapters[0].Content, "Café — HUFF/CDIC decompression decoded cleanly with full readable prose!") {
		t.Fatalf("unexpected HUFF CP1252 output: %+v", book.Chapters)
	}
}

func TestMobiRejectsDRMGracefully(t *testing.T) {
	r0 := mobiHeaderRecord(0xffffffff)
	binary.BigEndian.PutUint16(r0[0:2], compressionPalmDOC)
	binary.BigEndian.PutUint16(r0[12:14], 2) // Kindle DRM
	path := writeMobiFixture(t, [][]byte{r0, []byte("encrypted")})

	book, err := NewParser().ParseBook(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(book.Chapters[0].Content, "DRM-protected") {
		t.Fatalf("expected DRM explanation HTML, got: %s", book.Chapters[0].Content)
	}
}

func TestMobiSampleAZW3RegressionCheck(t *testing.T) {
	handPath := filepath.Join("..", "..", "..", "sample_file", "anna-katharine-green_hand-and-ring.azw3")
	if _, err := os.Stat(handPath); err == nil {
		book, err := NewParser().ParseBook(handPath)
		if err != nil {
			t.Fatal(err)
		}
		if book.Metadata.Language != "en" || book.Metadata.Author != "Anna Katharine Green" {
			t.Fatalf("unexpected hand-and-ring metadata: %+v", book.Metadata)
		}
		if len(book.Chapters) != 53 {
			t.Fatalf("chapters = %d, want 53 (all KF8 chapters preserved)", len(book.Chapters))
		}
		if len(book.Chapters[3].Content) < 10000 {
			t.Fatalf("chapter 1 content truncated (%d bytes)", len(book.Chapters[3].Content))
		}
	}

	famousPath := filepath.Join("..", "..", "..", "sample_file", "famouspaintings.azw3")
	if _, err := os.Stat(famousPath); err == nil {
		book, err := NewParser().ParseBook(famousPath)
		if err != nil {
			t.Fatal(err)
		}
		for _, ch := range book.Chapters {
			if strings.Contains(ch.Content, "kindle:embed:") {
				t.Fatalf("unresolved kindle:embed in chapter %q", ch.Title)
			}
		}
	}
}
