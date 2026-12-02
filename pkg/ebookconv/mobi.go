package ebookconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
)

const (
	palmDOCRecordSize = 4096
	mobiHeaderLen     = 232
)

func writeMOBI(book *ebookparse.BookData, images []Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeMOBIToWriter(book, images, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeMOBIToWriter(book *ebookparse.BookData, images []Image, w io.Writer) error {
	html := mobiHTML(book, images)
	compressed := palmDOCCompress(html)
	title := strings.TrimSpace(fallbackTitle(book))
	if title == "" {
		title = "Untitled"
	}

	coverOffset := -1
	for i, img := range images {
		if img.IsCover {
			coverOffset = i
			break
		}
	}
	exth := buildEXTHHeader(book, title, coverOffset)

	chunks := splitRecords(compressed)
	firstImageIndex := uint32(len(chunks) + 1)
	fullNameOffset := uint32(16 + mobiHeaderLen + len(exth))
	record0 := make([]byte, 0, int(fullNameOffset)+len(title))
	record0 = append(record0, palmDOCHeader(uint16(len(chunks)), uint32(len(html)))...)
	record0 = append(record0, mobiHeader(title, book.Metadata.Language, firstImageIndex, fullNameOffset, len(exth) > 0)...)
	record0 = append(record0, exth...)
	record0 = append(record0, title...)

	records := make([][]byte, 0, len(chunks)+1+len(images))
	records = append(records, record0)
	records = append(records, chunks...)
	for _, img := range images {
		records = append(records, img.Data)
	}

	return writePDB(title, records, w)
}

func palmDOCHeader(recordCount uint16, textLength uint32) []byte {
	h := make([]byte, 16)
	binary.BigEndian.PutUint16(h[0:2], 2)
	binary.BigEndian.PutUint32(h[4:8], textLength)
	binary.BigEndian.PutUint16(h[8:10], recordCount)
	binary.BigEndian.PutUint16(h[10:12], palmDOCRecordSize)
	return h
}

func mobiHeader(title string, lang string, firstImageIndex uint32, fullNameOffset uint32, hasEXTH bool) []byte {
	h := make([]byte, mobiHeaderLen)
	copy(h[0:4], "MOBI")
	binary.BigEndian.PutUint32(h[4:8], mobiHeaderLen)
	binary.BigEndian.PutUint32(h[8:12], 2)      // MOBI type: Book
	binary.BigEndian.PutUint32(h[12:16], 65001) // TextEncoding: UTF-8
	binary.BigEndian.PutUint32(h[16:20], 1)     // Unique ID
	binary.BigEndian.PutUint32(h[20:24], 6)     // File version
	binary.BigEndian.PutUint32(h[28:32], firstImageIndex)
	binary.BigEndian.PutUint32(h[0x4c:0x50], isoToMobiLocale(lang))
	binary.BigEndian.PutUint32(h[0x54:0x58], fullNameOffset)
	binary.BigEndian.PutUint32(h[0x58:0x5c], uint32(len(title)))
	binary.BigEndian.PutUint32(h[0x5c:0x60], firstImageIndex)
	if hasEXTH {
		binary.BigEndian.PutUint32(h[0x70:0x74], 0x50) // EXTH flags (0x40 present)
	}
	return h
}

type exthRecord struct {
	code uint32
	data []byte
}

func buildEXTHHeader(book *ebookparse.BookData, title string, coverOffset int) []byte {
	var recs []exthRecord
	addStr := func(code uint32, val string) {
		val = strings.TrimSpace(val)
		if val != "" {
			recs = append(recs, exthRecord{code: code, data: []byte(val)})
		}
	}
	addStr(100, book.Metadata.Author)
	addStr(101, book.Metadata.Publisher)
	addStr(103, book.Metadata.Description)
	for _, subj := range book.Metadata.Subjects {
		addStr(105, subj)
	}
	addStr(106, book.Metadata.Date)
	if coverOffset >= 0 {
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, uint32(coverOffset))
		recs = append(recs, exthRecord{code: 201, data: b})
	}
	addStr(503, title)
	lang := strings.TrimSpace(book.Metadata.Language)
	if lang == "" {
		lang = "en"
	}
	addStr(524, lang)

	if len(recs) == 0 {
		return nil
	}
	var body bytes.Buffer
	for _, r := range recs {
		var hdr [8]byte
		binary.BigEndian.PutUint32(hdr[0:4], r.code)
		binary.BigEndian.PutUint32(hdr[4:8], uint32(8+len(r.data)))
		body.Write(hdr[:])
		body.Write(r.data)
	}
	rawLen := 12 + body.Len()
	pad := (4 - (rawLen % 4)) % 4
	totalLen := rawLen + pad

	out := make([]byte, totalLen)
	copy(out[0:4], "EXTH")
	binary.BigEndian.PutUint32(out[4:8], uint32(totalLen))
	binary.BigEndian.PutUint32(out[8:12], uint32(len(recs)))
	copy(out[12:], body.Bytes())
	return out
}

func isoToMobiLocale(lang string) uint32 {
	base := strings.ToLower(strings.TrimSpace(lang))
	if idx := strings.IndexAny(base, "-_"); idx > 0 {
		base = base[:idx]
	}
	switch base {
	case "vi":
		return 0x042a
	case "ja":
		return 0x0411
	case "ko":
		return 0x0412
	case "zh":
		return 0x0804
	case "fr":
		return 0x040c
	case "de":
		return 0x0407
	case "es":
		return 0x040a
	case "ru":
		return 0x0419
	default:
		return 0x0409
	}
}

func writePDB(name string, records [][]byte, w io.Writer) error {
	total := len(records)
	hdr := make([]byte, 78)
	copy(hdr[0:31], name)
	copy(hdr[60:64], "BOOK")
	copy(hdr[64:68], "MOBI")
	binary.BigEndian.PutUint16(hdr[76:78], uint16(total))
	if _, err := w.Write(hdr); err != nil {
		return err
	}

	table := make([]byte, total*8)
	offset := 78 + total*8
	for i, rec := range records {
		binary.BigEndian.PutUint32(table[i*8:i*8+4], uint32(offset))
		offset += len(rec)
	}
	if _, err := w.Write(table); err != nil {
		return err
	}
	for _, rec := range records {
		if _, err := w.Write(rec); err != nil {
			return err
		}
	}
	return nil
}

func splitRecords(data []byte) [][]byte {
	var chunks [][]byte
	for len(data) > palmDOCRecordSize {
		chunks = append(chunks, data[:palmDOCRecordSize])
		data = data[palmDOCRecordSize:]
	}
	if len(data) > 0 {
		chunks = append(chunks, data)
	}
	return chunks
}

func mobiHTML(book *ebookparse.BookData, images []Image) []byte {
	resolver := newImageResolver(images)
	chapterIdxByPath := make(map[string]int, len(book.Chapters))
	for i, ch := range book.Chapters {
		if k := normAssetKey(ch.ContentPath); k != "" {
			if _, exists := chapterIdxByPath[k]; !exists {
				chapterIdxByPath[k] = i
			}
		}
	}

	linkKeys := buildChapterLinkKeys(book.Chapters, func(c ebookparse.ChapterData) string {
		if idx, ok := chapterIdxByPath[normAssetKey(c.ContentPath)]; ok {
			return fmt.Sprintf("mobi-section:%d", idx)
		}
		return fmt.Sprintf("mobi-section:%d", c.Index)
	})
	var b strings.Builder
	b.WriteString("<html><head><title>")
	b.WriteString(escapeXML(fallbackTitle(book)))
	b.WriteString("</title></head><body>\n")
	for i, ch := range book.Chapters {
		if i > 0 {
			b.WriteString("<mbp:pagebreak/>\n")
		}
		title := strings.TrimSpace(ch.Title)
		if title == "" {
			title = fallbackTitle(book)
		}
		b.WriteString("<h1>")
		b.WriteString(escapeXML(title))
		b.WriteString("</h1>\n")
		nodes := fragmentNodes(ch.Content)
		if len(nodes) > 0 {
			rewriteChapterLinkNodes(nodes, ch.ContentPath, linkKeys)
			rewriteMobiImageAndHeadingNodes(nodes, ch.ContentPath, images, resolver)
			renderMobiNodes(nodes, &b)
		}
		b.WriteString("\n")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

func rewriteMobiImageAndHeadingNodes(nodes []*nethtml.Node, chapterPath string, images []Image, resolver imageResolver) {
	var rewrite func(n *nethtml.Node)
	rewrite = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			switch strings.ToLower(n.Data) {
			case "img":
				for i, a := range n.Attr {
					if a.Key == "src" {
						if idx, ok := resolver.resolve(chapterPath, a.Val); ok {
							n.Attr[i] = nethtml.Attribute{Key: "recindex", Val: fmt.Sprintf("%05d", idx+1)}
						}
					}
				}
			case "image":
				for i, a := range n.Attr {
					if (a.Namespace == "xlink" && a.Key == "href") || a.Key == "xlink:href" {
						if idx, ok := resolver.resolve(chapterPath, a.Val); ok {
							n.Attr[i].Val = fmt.Sprintf("images/kindle-%04X.%s", idx+1, mobiImageExt(images[idx]))
						}
					}
				}
			case "h1", "h2", "h3", "h4", "h5", "h6":
				n.Data = "p"
				n.DataAtom = 0
				n.Attr = nil
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rewrite(c)
		}
	}
	for _, n := range nodes {
		rewrite(n)
	}
}

func renderMobiNodes(nodes []*nethtml.Node, b *strings.Builder) {
	for _, n := range nodes {
		switch strings.ToLower(n.Data) {
		case "html", "head", "body", "title", "meta", "link", "script", "style":
			continue
		}
		_ = nethtml.Render(b, n)
	}
}

func rebaseImagesToKindle(content string, chapterPath string, images []Image, resolver imageResolver) string {
	nodes := fragmentNodes(content)
	if len(nodes) == 0 {
		return ""
	}
	var rewrite func(n *nethtml.Node)
	rewrite = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			switch strings.ToLower(n.Data) {
			case "img":
				for i, a := range n.Attr {
					if a.Key == "src" {
						if idx, ok := resolver.resolve(chapterPath, a.Val); ok {
							// Standard MOBI6 recindex attribute; stripped of stale src so parsers rewrite cleanly without duplicates.
							n.Attr[i] = nethtml.Attribute{Key: "recindex", Val: fmt.Sprintf("%05d", idx+1)}
						}
					}
				}
			case "image":
				for i, a := range n.Attr {
					if (a.Namespace == "xlink" && a.Key == "href") || a.Key == "xlink:href" {
						if idx, ok := resolver.resolve(chapterPath, a.Val); ok {
							n.Attr[i].Val = fmt.Sprintf("images/kindle-%04X.%s", idx+1, mobiImageExt(images[idx]))
						}
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rewrite(c)
		}
	}
	for _, n := range nodes {
		rewrite(n)
	}
	var b strings.Builder
	for _, n := range nodes {
		switch strings.ToLower(n.Data) {
		case "html", "head", "body", "title", "meta", "link", "script", "style":
			continue
		}
		_ = nethtml.Render(&b, n)
	}
	return b.String()
}

func demoteMobiHeadings(content string) string {
	nodes := fragmentNodes(content)
	if len(nodes) == 0 {
		return ""
	}
	var rewrite func(n *nethtml.Node)
	rewrite = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			switch strings.ToLower(n.Data) {
			case "h1", "h2", "h3", "h4", "h5", "h6":
				n.Data = "p"
				n.DataAtom = 0
				n.Attr = nil
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rewrite(c)
		}
	}
	for _, n := range nodes {
		rewrite(n)
	}
	var b strings.Builder
	for _, n := range nodes {
		switch strings.ToLower(n.Data) {
		case "html", "head", "body", "title", "meta", "link", "script", "style":
			continue
		}
		_ = nethtml.Render(&b, n)
	}
	return b.String()
}

func mobiImageExt(img Image) string {
	switch {
	case bytes.HasPrefix(img.Data, []byte{0xff, 0xd8, 0xff}):
		return "jpg"
	case bytes.HasPrefix(img.Data, []byte{0x89, 'P', 'N', 'G'}):
		return "png"
	case bytes.HasPrefix(img.Data, []byte("GIF8")):
		return "gif"
	case bytes.HasPrefix(img.Data, []byte{'R', 'I', 'F', 'F'}) && len(img.Data) >= 12 && bytes.Equal(img.Data[8:12], []byte("WEBP")):
		return "webp"
	case bytes.HasPrefix(img.Data, []byte("BM")):
		return "bmp"
	default:
		return imageExt(img.Src)
	}
}

func palmDOCCompress(data []byte) []byte {
	const (
		hashBits = 15
		hashSize = 1 << hashBits
		hashMask = hashSize - 1
	)
	out := make([]byte, 0, len(data))
	var head [hashSize]int32
	for k := range head {
		head[k] = -1
	}
	prev := make([]int32, len(data))
	hashSlot := func(b []byte) uint32 {
		v := uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])
		return ((v * 2654435761) >> (32 - hashBits)) & hashMask
	}
	insertPos := func(pos int) {
		slot := hashSlot(data[pos : pos+3])
		prev[pos] = head[slot]
		head[slot] = int32(pos)
	}
	findMatch := func(pos int) (bestLen int, bestDist int) {
		slot := hashSlot(data[pos : pos+3])
		cur := head[slot]
		maxLen := len(data) - pos
		if maxLen > 10 {
			maxLen = 10
		}
		scanned := 0
		for cur >= 0 && scanned < 32 {
			scanned++
			p := int(cur)
			dist := pos - p
			if dist > 2047 {
				break
			}
			if data[p] == data[pos] && data[p+1] == data[pos+1] && data[p+2] == data[pos+2] {
				l := 3
				for l < maxLen && data[p+l] == data[pos+l] {
					l++
				}
				if l > bestLen {
					bestLen, bestDist = l, dist
					if l == 10 {
						break
					}
				}
			}
			cur = prev[cur]
		}
		return bestLen, bestDist
	}
	hasRecentMatch := func(pos int) bool {
		slot := hashSlot(data[pos : pos+3])
		cur := head[slot]
		scanned := 0
		for cur >= 0 && scanned < 32 {
			scanned++
			p := int(cur)
			if pos-p > 2047 {
				break
			}
			if data[p] == data[pos] && data[p+1] == data[pos+1] && data[p+2] == data[pos+2] {
				return true
			}
			cur = prev[cur]
		}
		return false
	}

	i := 0
	for i < len(data) {
		bestLen, bestDist := 0, 0
		if i+3 <= len(data) {
			bestLen, bestDist = findMatch(i)
		}
		if bestLen >= 3 {
			value := uint16(bestDist)<<3 | uint16(bestLen-3)
			out = append(out, 0x80|byte(value>>8), byte(value))
			for end := i + bestLen; i < end; i++ {
				if i+3 <= len(data) {
					insertPos(i)
				}
			}
			continue
		}
		j := i
		for j < len(data) {
			if j+3 <= len(data) && j-i >= 8 && hasRecentMatch(j) {
				break
			}
			j++
		}
		for i < j {
			n := j - i
			if n > 8 {
				n = 8
			}
			out = append(out, byte(n))
			out = append(out, data[i:i+n]...)
			for end := i + n; i < end; i++ {
				if i+3 <= len(data) {
					insertPos(i)
				}
			}
		}
	}
	return out
}
