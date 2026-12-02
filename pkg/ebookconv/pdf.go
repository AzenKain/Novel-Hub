package ebookconv

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"sort"
	"strings"
	"sync"
	"unicode"

	_ "embed"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	nethtml "golang.org/x/net/html"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"novelhub/pkg/ebookparse"
)

//go:embed fonts/LiberationSans-Regular.ttf
var embeddedPDFFont []byte

var (
	compressedPDFFontOnce sync.Once
	compressedPDFFontData []byte
)

func getCompressedPDFFont() []byte {
	compressedPDFFontOnce.Do(func() {
		compressedPDFFontData = flate(embeddedPDFFont)
	})
	return compressedPDFFontData
}

const (
	pdfPageWidth    = 612
	pdfPageHeight   = 792
	pdfMargin       = 72
	pdfBodySize     = 11
	pdfHeaderSize   = 16
	pdfBodyLead     = 14.5
	pdfHeadLead     = 20.0
	pdfMaxImageW    = 216
	pdfMaxImageH    = 648
	pdfImageGap     = 18
	pdfParagraphGap = 8.0
	pdfHeaderGap    = 12.0
)

type pdfLine struct {
	text   string
	size   int
	lead   float64
	img    *pdfImage
	imgIdx int
	iw     float64
	ih     float64
	gap    float64
}

type pdfImage struct {
	src    string
	data   []byte
	filter string
	width  int
	height int
	alpha  []byte
}

func writePDF(book *ebookparse.BookData, images []Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := writePDFToWriter(book, images, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writePDFToWriter(book *ebookparse.BookData, images []Image, out io.Writer) error {
	f, err := sfnt.Parse(embeddedPDFFont)
	if err != nil {
		return fmt.Errorf("parse embedded pdf font: %w", err)
	}
	w := &pdfWriter{
		font:     f,
		buf:      new(sfnt.Buffer),
		upem:     int(f.UnitsPerEm()),
		glyphIDs: make(map[rune]uint16),
		widths:   make(map[uint16]int),
		unicode:  make(map[uint16]rune),
	}
	// Pre-populate space glyph metrics so fallback spacing never uses width 0.
	w.gid(' ')
	data, err := w.render(book, images)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

type pdfWriter struct {
	font     *sfnt.Font
	buf      *sfnt.Buffer
	upem     int
	glyphIDs map[rune]uint16
	widths   map[uint16]int
	unicode  map[uint16]rune
}

type pdfBookmark struct {
	title   string
	pageIdx int
	yTop    float64
}

func (w *pdfWriter) gid(r rune) uint16 {
	if id, ok := w.glyphIDs[r]; ok {
		return id
	}
	index, _ := w.font.GlyphIndex(w.buf, r)
	id := uint16(index)
	if id == 0 {
		fallbackRune := '?'
		if unicode.IsSpace(r) {
			fallbackRune = ' '
		}
		if fallbackID, err := w.font.GlyphIndex(w.buf, fallbackRune); err == nil && fallbackID != 0 {
			id = uint16(fallbackID)
			r = fallbackRune
		}
	}
	w.glyphIDs[r] = id
	if _, ok := w.widths[id]; !ok {
		adv, _ := w.font.GlyphAdvance(w.buf, sfnt.GlyphIndex(id), fixed.I(w.upem), font.HintingNone)
		w.widths[id] = int(adv)>>6*1000 + w.upem/2
		w.widths[id] /= w.upem
		w.unicode[id] = r
	}
	return id
}

func (w *pdfWriter) runeWidth(r rune, size int) float64 {
	return float64(w.widths[w.gid(r)]) * (float64(size) / 1000.0)
}

func (w *pdfWriter) lineWidth(text string, size int) float64 {
	pt := float64(size) / 1000.0
	sum := 0.0
	for _, r := range text {
		sum += float64(w.widths[w.gid(r)]) * pt
	}
	return sum
}

func (w *pdfWriter) wrap(text string, size int) []string {
	maxW := float64(pdfPageWidth - 2*pdfMargin)
	spaceW := w.runeWidth(' ', size)
	var out []string
	var cur strings.Builder
	curW := 0.0

	appendCharByChar := func(word string) {
		for _, r := range word {
			cw := w.runeWidth(r, size)
			if cur.Len() > 0 && curW+cw > maxW {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += cw
		}
	}

	for _, word := range strings.Fields(text) {
		ww := w.lineWidth(word, size)
		if cur.Len() > 0 {
			if curW+spaceW+ww > maxW {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			} else {
				cur.WriteString(" ")
				curW += spaceW
			}
		}
		if ww > maxW {
			appendCharByChar(word)
			continue
		}
		cur.WriteString(word)
		curW += ww
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (w *pdfWriter) render(book *ebookparse.BookData, images []Image) ([]byte, error) {
	imgs := make([]*pdfImage, 0, len(images))
	imgByPos := make(map[string]int)
	for _, img := range images {
		p, err := resolvePDFImage(img)
		if err != nil {
			continue
		}
		imgByPos[base(p.src)] = len(imgs)
		imgs = append(imgs, p)
	}
	resolver := newImageResolver(images)
	resolvedToPDF := make(map[int]int, len(imgs))
	for i, img := range images {
		for j, pi := range imgs {
			if pi.src == img.Src {
				resolvedToPDF[i] = j
				break
			}
		}
	}

	var pages [][]pdfLine
	var page []pdfLine
	var bookmarks []pdfBookmark
	pageBottom := float64(pdfPageHeight - pdfMargin)
	pageTop := float64(pdfMargin)
	used := 0.0
	push := func(l pdfLine) {
		if used > 0 && used+l.lead+l.gap > pageBottom-pageTop {
			pages = append(pages, page)
			page = nil
			used = 0
		}
		page = append(page, l)
		used += l.lead + l.gap
	}
	imageLine := func(p *pdfImage, idx int) pdfLine {
		scale := pdfMaxImageW / float64(p.width)
		if h := float64(p.height) * scale; h > pdfMaxImageH {
			scale = pdfMaxImageH / float64(p.height)
		}
		return pdfLine{img: p, imgIdx: idx, lead: float64(p.height) * scale, iw: float64(p.width) * scale, ih: float64(p.height) * scale}
	}

	for _, ch := range book.Chapters {
		title := strings.TrimSpace(ch.Title)
		if title == "" {
			title = fallbackTitle(book)
		}
		bookmarkRecorded := false
		headerLines := w.wrap(title, pdfHeaderSize)
		for i, line := range headerLines {
			gap := 0.0
			if i == len(headerLines)-1 {
				gap = pdfHeaderGap
			}
			l := pdfLine{text: line, size: pdfHeaderSize, lead: pdfHeadLead, gap: gap}
			push(l)
			if !bookmarkRecorded {
				yPos := float64(pdfPageHeight-pdfMargin) - (used - l.lead - l.gap)
				bookmarks = append(bookmarks, pdfBookmark{title: title, pageIdx: len(pages), yTop: yPos})
				bookmarkRecorded = true
			}
		}
		var cur strings.Builder
		flush := func() {
			t := strings.TrimSpace(cur.String())
			cur.Reset()
			if t == "" {
				return
			}
			wrapped := w.wrap(t, pdfBodySize)
			for i, line := range wrapped {
				gap := 0.0
				if i == len(wrapped)-1 {
					gap = pdfParagraphGap
				}
				push(pdfLine{text: line, size: pdfBodySize, lead: pdfBodyLead, gap: gap})
			}
		}
		var walk func(n *nethtml.Node)
		walk = func(n *nethtml.Node) {
			switch n.Type {
			case nethtml.TextNode:
				cur.WriteString(n.Data)
			case nethtml.ElementNode:
				switch strings.ToLower(n.Data) {
				case "img":
					flush()
					if rawIdx, ok := resolver.resolve(ch.ContentPath, fileAttr(n, "src")); ok {
						if pi, ok := resolvedToPDF[rawIdx]; ok {
							push(imageLine(imgs[pi], pi))
						}
					} else if i, ok := imgByPos[base(fileAttr(n, "src"))]; ok {
						push(imageLine(imgs[i], i))
					}
				case "br":
					flush()
				case "p", "div", "article", "section", "figure", "figcaption", "blockquote", "li", "pre",
					"h1", "h2", "h3", "h4", "h5", "h6":
					flush()
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						walk(c)
					}
					flush()
				case "script", "style", "head", "title":
					return
				default:
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						walk(c)
					}
				}
			}
		}
		for _, n := range fragmentNodes(ch.Content) {
			walk(n)
		}
		flush()
	}
	if len(page) > 0 {
		pages = append(pages, page)
	}
	if len(pages) == 0 {
		pages = [][]pdfLine{{}}
	}
	return w.buildPDF(book, pages, imgs, bookmarks)
}

func resolvePDFImage(img Image) (*pdfImage, error) {
	if bytes.HasPrefix(img.Data, []byte{0xff, 0xd8}) {
		cfg, err := decodeImageConfig(img.Data)
		if err != nil {
			return nil, err
		}
		return &pdfImage{src: img.Src, data: img.Data, filter: "/DCTDecode", width: cfg.Width, height: cfg.Height}, nil
	}
	src, _, err := image.Decode(bytes.NewReader(img.Data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	opaque := true
	if o, ok := src.(interface{ Opaque() bool }); ok {
		opaque = o.Opaque()
	}
	rgb := make([]byte, w*h*3)
	var alpha []byte
	if !opaque {
		alpha = make([]byte, w*h)
	}
	switch typed := src.(type) {
	case *image.NRGBA:
		rgbIdx, aIdx := 0, 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			off := (y - typed.Rect.Min.Y) * typed.Stride
			for x := b.Min.X; x < b.Max.X; x++ {
				p := off + (x-typed.Rect.Min.X)*4
				rgb[rgbIdx] = typed.Pix[p]
				rgb[rgbIdx+1] = typed.Pix[p+1]
				rgb[rgbIdx+2] = typed.Pix[p+2]
				rgbIdx += 3
				if !opaque {
					alpha[aIdx] = typed.Pix[p+3]
					aIdx++
				}
			}
		}
	case *image.Gray:
		rgbIdx, aIdx := 0, 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			off := (y - typed.Rect.Min.Y) * typed.Stride
			for x := b.Min.X; x < b.Max.X; x++ {
				g := typed.Pix[off+(x-typed.Rect.Min.X)]
				rgb[rgbIdx] = g
				rgb[rgbIdx+1] = g
				rgb[rgbIdx+2] = g
				rgbIdx += 3
				if !opaque {
					alpha[aIdx] = 0xff
					aIdx++
				}
			}
		}
	default:
		rgbIdx, aIdx := 0, 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, a := src.At(x, y).RGBA()
				rgb[rgbIdx] = byte(r >> 8)
				rgb[rgbIdx+1] = byte(g >> 8)
				rgb[rgbIdx+2] = byte(bl >> 8)
				rgbIdx += 3
				if !opaque {
					alpha[aIdx] = byte(a >> 8)
					aIdx++
				}
			}
		}
	}
	return &pdfImage{src: img.Src, data: flate(rgb), filter: "/FlateDecode", width: w, height: h, alpha: flateOrNil(alpha)}, nil
}

func decodeImageConfig(data []byte) (image.Config, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	return cfg, err
}

func flate(data []byte) []byte {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	zw.Write(data)
	zw.Close()
	return buf.Bytes()
}

func flateOrNil(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	return flate(data)
}

func pdfUTF16HexString(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, r := range s {
		b.WriteString(utf16Hex(r))
	}
	b.WriteByte('>')
	return b.String()
}

func (w *pdfWriter) buildPDF(book *ebookparse.BookData, pages [][]pdfLine, imgs []*pdfImage, bookmarks []pdfBookmark) ([]byte, error) {
	P := len(pages)
	numFontFile := 3 + 2*P
	numDescriptor := numFontFile + 1
	numCIDFont := numDescriptor + 1
	numType0 := numCIDFont + 1
	numToUnicode := numType0 + 1
	imgObj := make([]int, len(imgs))
	total := numToUnicode + 1
	for i := range imgs {
		imgObj[i] = total
		total++
		if len(imgs[i].alpha) > 0 {
			total++
		}
	}
	numInfo := total
	total++

	numOutlines := 0
	if len(bookmarks) > 0 {
		numOutlines = total
		total += 1 + len(bookmarks)
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	var offsets []int
	offsets = append(offsets, 0)
	writeObj := func(body string) int {
		offsets = append(offsets, out.Len())
		num := len(offsets) - 1
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", num, body)
		return num
	}
	writeStreamObj := func(dictHeader string, data []byte) int {
		offsets = append(offsets, out.Len())
		num := len(offsets) - 1
		fmt.Fprintf(&out, "%d 0 obj\n%s\nstream\n", num, dictHeader)
		out.Write(data)
		out.WriteString("\nendstream\nendobj\n")
		return num
	}

	catalog := "<< /Type /Catalog /Pages 2 0 R >>"
	if numOutlines > 0 {
		catalog = fmt.Sprintf("<< /Type /Catalog /Pages 2 0 R /Outlines %d 0 R /PageMode /UseOutlines >>", numOutlines)
	}
	writeObj(catalog)
	kids := make([]string, P)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}
	writeObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), P))

	startY := float64(pdfPageHeight - pdfMargin)
	for _, items := range pages {
		xo := make(map[int]string)
		for _, it := range items {
			if it.img != nil {
				xo[it.imgIdx] = fmt.Sprintf("/Im%d %d 0 R", it.imgIdx, imgObj[it.imgIdx])
			}
		}
		var xoStr strings.Builder
		for _, s := range xo {
			xoStr.WriteString(s)
			xoStr.WriteString(" ")
		}
		var content strings.Builder
		y := startY
		inText := false
		needPos := true
		lastSize := 0
		prevGap := 0.0
		closeText := func() {
			if inText {
				content.WriteString("ET\n")
				inText = false
			}
		}
		for _, it := range items {
			if it.img != nil {
				closeText()
				y -= pdfImageGap
				y -= it.ih
				fmt.Fprintf(&content, "q\n%.1f 0 0 %.1f 72 %.2f cm\n/Im%d Do\nQ\n", it.iw, it.ih, y, it.imgIdx)
				y -= pdfImageGap
				needPos = true
				prevGap = 0.0
				continue
			}
			if !inText {
				content.WriteString("BT\n")
				inText = true
				lastSize = 0
			}
			if it.size != lastSize {
				fmt.Fprintf(&content, "/F1 %d Tf\n", it.size)
				lastSize = it.size
			}
			if needPos {
				y -= it.lead
				fmt.Fprintf(&content, "72 %.1f Td\n", y)
				needPos = false
			} else {
				dy := it.lead + prevGap
				fmt.Fprintf(&content, "0 -%.1f Td\n", dy)
				y -= dy
			}
			prevGap = it.gap
			content.WriteString("<")
			content.WriteString(w.hexGIDs(it.text))
			content.WriteString("> Tj\n")
		}
		closeText()
		contentObj := writeObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", content.Len(), content.String()))
		pageObj := fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << /Font << /F1 %d 0 R >> /XObject << %s>> >> /Contents %d 0 R >>",
			pdfPageWidth, pdfPageHeight, numType0, xoStr.String(), contentObj)
		writeObj(pageObj)
	}

	compressedFont := getCompressedPDFFont()
	writeStreamObj(fmt.Sprintf("<< /Filter /FlateDecode /Length %d /Length1 %d >>", len(compressedFont), len(embeddedPDFFont)), compressedFont)

	metrics, err := w.font.Metrics(w.buf, fixed.I(w.upem), font.HintingNone)
	if err != nil {
		return nil, err
	}
	bounds, err := w.font.Bounds(w.buf, fixed.I(w.upem), font.HintingNone)
	if err != nil {
		return nil, err
	}
	ascent := int(metrics.Ascent) >> 6
	descent := -(int(metrics.Descent) >> 6)
	capHeight := os2CapHeight(embeddedPDFFont, ascent)
	descriptor := fmt.Sprintf(
		"<< /Type /FontDescriptor /FontName /LiberationSans /Flags 4 /FontBBox [%d %d %d %d] /ItalicAngle 0 /Ascent %d /Descent %d /CapHeight %d /StemV 80 /FontFile2 %d 0 R >>",
		int(bounds.Min.X)>>6, int(bounds.Min.Y)>>6, int(bounds.Max.X)>>6, int(bounds.Max.Y)>>6,
		ascent, descent, capHeight, numFontFile)
	writeObj(descriptor)

	descendant := fmt.Sprintf(
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /LiberationSans /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /W [%s] /CIDToGIDMap /Identity >>",
		numDescriptor, w.widthRuns())
	writeObj(descendant)

	type0 := fmt.Sprintf(
		"<< /Type /Font /Subtype /Type0 /BaseFont /LiberationSans /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>",
		numCIDFont, numToUnicode)
	writeObj(type0)

	cmap := w.toUnicodeCMap()
	writeObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cmap), cmap))

	for i, im := range imgs {
		writeImg := func(smask int) {
			if smask > 0 {
				writeStreamObj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter %s /SMask %d 0 R /Length %d >>",
					im.width, im.height, im.filter, smask, len(im.data)), im.data)
				return
			}
			writeStreamObj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter %s /Length %d >>",
				im.width, im.height, im.filter, len(im.data)), im.data)
		}
		if len(im.alpha) > 0 {
			writeImg(imgObj[i] + 1)
			writeStreamObj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
				im.width, im.height, len(im.alpha)), im.alpha)
		} else {
			writeImg(0)
		}
	}

	var infoParts []string
	infoParts = append(infoParts, "/Title "+pdfUTF16HexString(fallbackTitle(book)))
	if author := strings.TrimSpace(book.Metadata.Author); author != "" {
		infoParts = append(infoParts, "/Author "+pdfUTF16HexString(author))
	}
	if len(book.Metadata.Subjects) > 0 {
		infoParts = append(infoParts, "/Subject "+pdfUTF16HexString(strings.Join(book.Metadata.Subjects, ", ")))
	}
	infoParts = append(infoParts, "/Creator (NovelHub)", "/Producer (NovelHub)")
	writeObj("<< " + strings.Join(infoParts, " ") + " >>")

	if numOutlines > 0 {
		firstID := numOutlines + 1
		lastID := numOutlines + len(bookmarks)
		writeObj(fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count %d >>", firstID, lastID, len(bookmarks)))
		for i, bm := range bookmarks {
			pageObj := 4 + 2*bm.pageIdx
			var attrs []string
			attrs = append(attrs, "/Title "+pdfUTF16HexString(bm.title))
			attrs = append(attrs, fmt.Sprintf("/Parent %d 0 R", numOutlines))
			if i > 0 {
				attrs = append(attrs, fmt.Sprintf("/Prev %d 0 R", numOutlines+i))
			}
			if i+1 < len(bookmarks) {
				attrs = append(attrs, fmt.Sprintf("/Next %d 0 R", numOutlines+i+2))
			}
			attrs = append(attrs, fmt.Sprintf("/Dest [%d 0 R /XYZ 72 %.1f null]", pageObj, bm.yTop))
			writeObj("<< " + strings.Join(attrs, " ") + " >>")
		}
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", total)
	fmt.Fprintf(&out, "0000000000 65535 f \n")
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	for i := len(offsets); i < total; i++ {
		fmt.Fprintf(&out, "0000000000 00000 n \n")
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", total, numInfo, xref)

	return out.Bytes(), nil
}

func (w *pdfWriter) hexGIDs(text string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(text) * 4)
	for _, r := range text {
		g := w.gid(r)
		b.WriteByte(hexDigits[(g>>12)&0xF])
		b.WriteByte(hexDigits[(g>>8)&0xF])
		b.WriteByte(hexDigits[(g>>4)&0xF])
		b.WriteByte(hexDigits[g&0xF])
	}
	return b.String()
}

func (w *pdfWriter) widthRuns() string {
	gids := make([]int, 0, len(w.widths))
	for g := range w.widths {
		gids = append(gids, int(g))
	}
	sort.Ints(gids)
	var b strings.Builder
	for i := 0; i < len(gids); {
		j := i
		for j+1 < len(gids) && gids[j+1] == gids[j]+1 {
			j++
		}
		if i > 0 {
			b.WriteString(" ")
		}
		fmt.Fprintf(&b, "%d [", gids[i])
		for k := i; k <= j; k++ {
			if k > i {
				b.WriteString(" ")
			}
			fmt.Fprintf(&b, "%d", w.widths[uint16(gids[k])])
		}
		b.WriteString("]")
		i = j + 1
	}
	return b.String()
}

func (w *pdfWriter) toUnicodeCMap() string {
	gids := make([]int, 0, len(w.unicode))
	for g := range w.unicode {
		gids = append(gids, int(g))
	}
	sort.Ints(gids)
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	b.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	b.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	b.WriteString("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	fmt.Fprintf(&b, "%d beginbfchar\n", len(gids))
	for _, g := range gids {
		fmt.Fprintf(&b, "<%04X> <%s>\n", g, utf16Hex(w.unicode[uint16(g)]))
	}
	b.WriteString("endbfchar\nendcmap\nCMapName currentdict /CMap defineresource pop\nend\nend")
	return b.String()
}

func utf16Hex(r rune) string {
	if r <= 0xFFFF {
		return fmt.Sprintf("%04X", r)
	}
	r1 := rune(0xD800 + (r-0x10000)>>10)
	r2 := rune(0xDC00 + (r-0x10000)&0x3FF)
	return fmt.Sprintf("%04X%04X", r1, r2)
}

func os2CapHeight(ttf []byte, fallback int) int {
	table := ttfTable(ttf, []byte("OS/2"))
	if len(table) < 100 {
		return fallback
	}
	version := binary.BigEndian.Uint16(table[0:2])
	if version < 2 {
		return fallback
	}
	v := int(int16(binary.BigEndian.Uint16(table[98:100])))
	if v > 0 {
		return v
	}
	return fallback
}

func ttfTable(data []byte, tag []byte) []byte {
	if len(data) < 12 {
		return nil
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	for i := 0; i < numTables; i++ {
		entry := data[12+i*16 : 12+i*16+16]
		if bytes.Equal(entry[0:4], tag) {
			offset := int(binary.BigEndian.Uint32(entry[8:12]))
			length := int(binary.BigEndian.Uint32(entry[12:16]))
			if offset+length <= len(data) {
				return data[offset : offset+length]
			}
		}
	}
	return nil
}
