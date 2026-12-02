package ebookconv

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"io"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
)

const (
	docxEMUWideMax = int64(5486400) // ~6.0 in
	docxEMUTallMax = int64(7315200) // ~8.0 in
	docxEMUPerPx   = int64(9525)    // 96 DPI
)

func writeDOCX(book *ebookparse.BookData, images []Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeDOCXToWriter(book, images, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeDOCXToWriter(book *ebookparse.BookData, images []Image, w io.Writer) error {
	resolver := newImageResolver(images)
	extLinks := make([]string, 0)
	extLinkMap := make(map[string]string)

	docXML := docxDocument(book, images, resolver, &extLinks, extLinkMap)

	zw := zip.NewWriter(w)
	if err := writeZipString(zw, "[Content_Types].xml", docxContentTypes(images)); err != nil {
		return err
	}
	if err := writeZipString(zw, "_rels/.rels", docxRootRels()); err != nil {
		return err
	}
	if err := writeZipString(zw, "docProps/core.xml", docxCoreProps(book)); err != nil {
		return err
	}
	if err := writeZipString(zw, "word/styles.xml", docxStylesXML()); err != nil {
		return err
	}
	if err := writeZipString(zw, "word/document.xml", docXML); err != nil {
		return err
	}
	if err := writeZipString(zw, "word/_rels/document.xml.rels", docxDocRels(images, extLinks)); err != nil {
		return err
	}
	for i, img := range images {
		iw, err := zw.Create("word/media/image" + strconv.Itoa(i+1) + imageExtForBytes(img.Data, img.Src))
		if err != nil {
			return err
		}
		if _, err := iw.Write(img.Data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func docxContentTypes(images []Image) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + "\n")
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` + "\n")
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>` + "\n")
	seen := map[string]bool{}
	for _, img := range images {
		ext := strings.TrimPrefix(imageExtForBytes(img.Data, img.Src), ".")
		if ext == "jpeg" {
			ext = "jpg"
		}
		if seen[ext] {
			continue
		}
		seen[ext] = true
		switch ext {
		case "png":
			b.WriteString(`<Default Extension="png" ContentType="image/png"/>` + "\n")
		case "gif":
			b.WriteString(`<Default Extension="gif" ContentType="image/gif"/>` + "\n")
		case "webp":
			b.WriteString(`<Default Extension="webp" ContentType="image/webp"/>` + "\n")
		case "bmp":
			b.WriteString(`<Default Extension="bmp" ContentType="image/bmp"/>` + "\n")
		case "svg":
			b.WriteString(`<Default Extension="svg" ContentType="image/svg+xml"/>` + "\n")
		default:
			b.WriteString(`<Default Extension="jpg" ContentType="image/jpeg"/>` + "\n")
		}
	}
	b.WriteString(`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` + "\n")
	b.WriteString(`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` + "\n")
	b.WriteString(`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` + "\n")
	b.WriteString(`</Types>` + "\n")
	return b.String()
}

func docxRootRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + "\n" +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` + "\n" +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` + "\n" +
		`</Relationships>` + "\n"
}

func docxCoreProps(book *ebookparse.BookData) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + "\n")
	b.WriteString(`<dc:title>` + escapeXML(fallbackTitle(book)) + `</dc:title>` + "\n")
	if a := strings.TrimSpace(book.Metadata.Author); a != "" {
		b.WriteString(`<dc:creator>` + escapeXML(a) + `</dc:creator>` + "\n")
	}
	if d := strings.TrimSpace(book.Metadata.Description); d != "" {
		b.WriteString(`<dc:description>` + escapeXML(d) + `</dc:description>` + "\n")
	}
	if l := strings.TrimSpace(book.Metadata.Language); l != "" {
		b.WriteString(`<dc:language>` + escapeXML(l) + `</dc:language>` + "\n")
	}
	if len(book.Metadata.Subjects) > 0 {
		b.WriteString(`<dc:subject>` + escapeXML(strings.Join(book.Metadata.Subjects, ", ")) + `</dc:subject>` + "\n")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	b.WriteString(`<dcterms:created xsi:type="dcterms:W3CDTF">` + now + `</dcterms:created>` + "\n")
	b.WriteString(`</cp:coreProperties>` + "\n")
	return b.String()
}

func docxStylesXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` + "\n" +
		`  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:rPr><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr></w:style>` + "\n" +
		`  <w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:pPr><w:spacing w:after="240"/></w:pPr><w:rPr><w:b/><w:sz w:val="48"/><w:szCs w:val="48"/></w:rPr></w:style>` + "\n" +
		`  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="120"/></w:pPr><w:rPr><w:b/><w:sz w:val="36"/><w:szCs w:val="36"/></w:rPr></w:style>` + "\n" +
		`  <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="180" w:after="80"/></w:pPr><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` + "\n" +
		`  <w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/><w:basedOn w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="140" w:after="60"/></w:pPr><w:rPr><w:b/><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr></w:style>` + "\n" +
		`</w:styles>` + "\n"
}

func docxDocRels(images []Image, extLinks []string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + "\n")
	b.WriteString(`<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` + "\n")
	for i, img := range images {
		b.WriteString(`<Relationship Id="rIdImg`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(imageExtForBytes(img.Data, img.Src))
		b.WriteString(`"/>` + "\n")
	}
	for i, target := range extLinks {
		b.WriteString(`<Relationship Id="rIdLink`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="`)
		b.WriteString(escapeXML(target))
		b.WriteString(`" TargetMode="External"/>` + "\n")
	}
	b.WriteString(`</Relationships>` + "\n")
	return b.String()
}

type docxStyleFlags struct {
	bold   bool
	italic bool
	under  bool
	strike bool
	code   bool
}

func docxDocument(book *ebookparse.BookData, images []Image, resolver imageResolver, extLinks *[]string, extLinkMap map[string]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` + "\n")
	b.WriteString(`<w:body>` + "\n")

	title := fallbackTitle(book)
	if strings.TrimSpace(book.Metadata.Author) != "" {
		title += " — " + strings.TrimSpace(book.Metadata.Author)
	}
	b.WriteString(docxParagraph(escapeXML(title), "", "Title", "48", docxStyleFlags{bold: true, italic: true}, images, resolver, extLinks, extLinkMap))

	for _, ch := range book.Chapters {
		if strings.TrimSpace(ch.Title) != "" {
			b.WriteString(docxParagraph(escapeXML(strings.TrimSpace(ch.Title)), ch.ContentPath, "Heading1", "36", docxStyleFlags{bold: true}, images, resolver, extLinks, extLinkMap))
		}
		for _, blk := range extractDocxBlockNodes(ch.Content) {
			if !docxBlockHasContent(blk.firstChild) {
				continue
			}
			flags := docxStyleFlags{}
			pStyle := "Normal"
			sz := "24"
			prefix := ""
			switch strings.ToLower(blk.tag) {
			case "h1":
				pStyle, sz, flags.bold = "Heading2", "28", true
			case "h2", "h3", "h4", "h5", "h6":
				pStyle, sz, flags.bold = "Heading3", "24", true
			case "pre":
				flags.code = true
			case "li":
				prefix = "• "
			}
			var runs strings.Builder
			if prefix != "" {
				writeDocxTextRun(&runs, prefix, flags)
			}
			writeRunChildren(blk.firstChild, &runs, ch.ContentPath, flags, images, resolver, extLinks, extLinkMap)
			if runs.Len() == 0 {
				continue
			}
			b.WriteString(`<w:p><w:pPr><w:pStyle w:val="` + pStyle + `"/><w:rPr><w:sz w:val="` + sz + `"/><w:szCs w:val="` + sz + `"/></w:rPr></w:pPr>` + runs.String() + `</w:p>` + "\n")
		}
	}
	b.WriteString(`<w:sectPr/></w:body></w:document>` + "\n")
	return b.String()
}

type docxBlockNode struct {
	tag        string
	firstChild *nethtml.Node
}

func extractDocxBlockNodes(content string) []docxBlockNode {
	var out []docxBlockNode
	var add func(n *nethtml.Node)
	add = func(n *nethtml.Node) {
		if n.Type != nethtml.ElementNode {
			return
		}
		switch strings.ToLower(n.Data) {
		case "p", "h1", "h2", "h3", "h4", "h5", "h6", "figure", "blockquote", "li", "pre", "tr":
			out = append(out, docxBlockNode{tag: n.Data, firstChild: n.FirstChild})
			return
		case "br", "script", "style", "head", "title":
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			add(c)
		}
	}
	for _, n := range fragmentNodes(content) {
		add(n)
	}
	return out
}

func docxBlockHasContent(first *nethtml.Node) bool {
	for c := first; c != nil; c = c.NextSibling {
		if c.Type == nethtml.TextNode {
			if strings.TrimSpace(c.Data) != "" {
				return true
			}
		} else if c.Type == nethtml.ElementNode {
			if strings.EqualFold(c.Data, "img") || docxBlockHasContent(c.FirstChild) {
				return true
			}
		}
	}
	return false
}

func writeDocxTextRun(runs *strings.Builder, txt string, flags docxStyleFlags) {
	runs.WriteString(`<w:r>`)
	if flags.bold || flags.italic || flags.under || flags.strike || flags.code {
		runs.WriteString(`<w:rPr>`)
		if flags.code {
			runs.WriteString(`<w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/>`)
		}
		if flags.bold {
			runs.WriteString(`<w:b/>`)
		}
		if flags.italic {
			runs.WriteString(`<w:i/>`)
		}
		if flags.under {
			runs.WriteString(`<w:u w:val="single"/>`)
		}
		if flags.strike {
			runs.WriteString(`<w:strike/>`)
		}
		runs.WriteString(`</w:rPr>`)
	}
	runs.WriteString(`<w:t xml:space="preserve">`)
	runs.WriteString(escapeXML(txt))
	runs.WriteString(`</w:t></w:r>`)
}

func docxParagraph(inner string, chapterPath string, pStyle string, sz string, flags docxStyleFlags, images []Image, resolver imageResolver, extLinks *[]string, extLinkMap map[string]string) string {
	var runs strings.Builder
	for _, n := range fragmentNodes(inner) {
		writeRunNode(n, &runs, chapterPath, flags, images, resolver, extLinks, extLinkMap)
	}
	if runs.Len() == 0 {
		return ""
	}
	styleTag := ""
	if pStyle != "" {
		styleTag = `<w:pStyle w:val="` + pStyle + `"/>`
	}
	return `<w:p><w:pPr>` + styleTag + `<w:rPr><w:sz w:val="` + sz + `"/><w:szCs w:val="` + sz + `"/></w:rPr></w:pPr>` + runs.String() + `</w:p>` + "\n"
}

func writeRunChildren(first *nethtml.Node, runs *strings.Builder, chapterPath string, flags docxStyleFlags, images []Image, resolver imageResolver, extLinks *[]string, extLinkMap map[string]string) {
	for c := first; c != nil; c = c.NextSibling {
		writeRunNode(c, runs, chapterPath, flags, images, resolver, extLinks, extLinkMap)
	}
}

func writeRunNode(n *nethtml.Node, runs *strings.Builder, chapterPath string, flags docxStyleFlags, images []Image, resolver imageResolver, extLinks *[]string, extLinkMap map[string]string) {
	switch n.Type {
	case nethtml.TextNode:
		if strings.TrimSpace(n.Data) != "" || n.Data == " " {
			writeDocxTextRun(runs, n.Data, flags)
		}
	case nethtml.ElementNode:
		switch strings.ToLower(n.Data) {
		case "b", "strong":
			next := flags
			next.bold = true
			writeRunChildren(n.FirstChild, runs, chapterPath, next, images, resolver, extLinks, extLinkMap)
		case "i", "em":
			next := flags
			next.italic = true
			writeRunChildren(n.FirstChild, runs, chapterPath, next, images, resolver, extLinks, extLinkMap)
		case "u":
			next := flags
			next.under = true
			writeRunChildren(n.FirstChild, runs, chapterPath, next, images, resolver, extLinks, extLinkMap)
		case "s", "del", "strike":
			next := flags
			next.strike = true
			writeRunChildren(n.FirstChild, runs, chapterPath, next, images, resolver, extLinks, extLinkMap)
		case "code":
			next := flags
			next.code = true
			writeRunChildren(n.FirstChild, runs, chapterPath, next, images, resolver, extLinks, extLinkMap)
		case "a":
			href := strings.TrimSpace(fileAttr(n, "href"))
			lower := strings.ToLower(href)
			if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
				relID, ok := extLinkMap[href]
				if !ok {
					*extLinks = append(*extLinks, href)
					relID = "rIdLink" + strconv.Itoa(len(*extLinks))
					extLinkMap[href] = relID
				}
				next := flags
				next.under = true
				runs.WriteString(`<w:hyperlink r:id="` + relID + `">`)
				writeRunChildren(n.FirstChild, runs, chapterPath, next, images, resolver, extLinks, extLinkMap)
				runs.WriteString(`</w:hyperlink>`)
			} else {
				writeRunChildren(n.FirstChild, runs, chapterPath, flags, images, resolver, extLinks, extLinkMap)
			}
		case "img":
			runs.WriteString(docxDrawing(images, resolver, chapterPath, fileAttr(n, "src")))
		default:
			writeRunChildren(n.FirstChild, runs, chapterPath, flags, images, resolver, extLinks, extLinkMap)
		}
	}
}

func docxImageExtent(data []byte) (int64, int64) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 5486400, 4114800
	}
	cx := int64(cfg.Width) * docxEMUPerPx
	cy := int64(cfg.Height) * docxEMUPerPx
	if cx > docxEMUWideMax {
		cy = (cy * docxEMUWideMax) / cx
		cx = docxEMUWideMax
	}
	if cy > docxEMUTallMax {
		cx = (cx * docxEMUTallMax) / cy
		cy = docxEMUTallMax
	}
	if cx < 1 {
		cx = 1
	}
	if cy < 1 {
		cy = 1
	}
	return cx, cy
}

func docxDrawing(images []Image, resolver imageResolver, chapterPath string, src string) string {
	idx, ok := resolver.resolve(chapterPath, src)
	if !ok {
		return ""
	}
	cx, cy := docxImageExtent(images[idx].Data)
	cxStr := strconv.FormatInt(cx, 10)
	cyStr := strconv.FormatInt(cy, 10)
	return `<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">` +
		`<wp:extent cx="` + cxStr + `" cy="` + cyStr + `"/>` +
		`<wp:effectExtent l="0" t="0" r="0" b="0"/>` +
		`<wp:docPr id="` + strconv.Itoa(idx+1) + `" name="Picture ` + strconv.Itoa(idx+1) + `"/>` +
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:pic><pic:nvPicPr><pic:cNvPr id="` + strconv.Itoa(idx+1) + `" name="Picture ` + strconv.Itoa(idx+1) + `"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:embed="rIdImg` + strconv.Itoa(idx+1) + `"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + cxStr + `" cy="` + cyStr + `"/></a:xfrm>` +
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>` +
		`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`
}

func childrenOf(n *nethtml.Node) []*nethtml.Node {
	var out []*nethtml.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

func writeCBZ(images []Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeCBZToWriter(nil, images, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeCBZToWriter(book *ebookparse.BookData, images []Image, out io.Writer) error {
	if len(images) == 0 {
		return errors.New("no images available to export as CBZ")
	}
	zw := zip.NewWriter(out)
	pageSeq := 1
	for _, img := range images {
		ext := imageExtForBytes(img.Data, img.Src)
		var name string
		if img.IsCover {
			name = "0000_cover" + ext
		} else {
			name = pad4(pageSeq) + ext
			pageSeq++
		}
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(img.Data); err != nil {
			return err
		}
	}
	if book != nil && (strings.TrimSpace(book.Metadata.Title) != "" || strings.TrimSpace(book.Metadata.Author) != "" || strings.TrimSpace(book.Metadata.Series) != "") {
		if err := writeZipString(zw, "ComicInfo.xml", comicInfoXML(book, len(images))); err != nil {
			return err
		}
	}
	return zw.Close()
}

func comicInfoXML(book *ebookparse.BookData, pageCount int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	b.WriteString(`<ComicInfo>` + "\n")
	if t := strings.TrimSpace(book.Metadata.Title); t != "" {
		b.WriteString(`  <Title>` + escapeXML(t) + `</Title>` + "\n")
	}
	if s := strings.TrimSpace(book.Metadata.Series); s != "" {
		b.WriteString(`  <Series>` + escapeXML(s) + `</Series>` + "\n")
	}
	if n := strings.TrimSpace(book.Metadata.SeriesIndex); n != "" {
		b.WriteString(`  <Number>` + escapeXML(n) + `</Number>` + "\n")
	}
	if a := strings.TrimSpace(book.Metadata.Author); a != "" {
		b.WriteString(`  <Writer>` + escapeXML(a) + `</Writer>` + "\n")
	}
	if p := strings.TrimSpace(book.Metadata.Publisher); p != "" {
		b.WriteString(`  <Publisher>` + escapeXML(p) + `</Publisher>` + "\n")
	}
	if d := strings.TrimSpace(book.Metadata.Description); d != "" {
		b.WriteString(`  <Summary>` + escapeXML(d) + `</Summary>` + "\n")
	}
	if l := strings.TrimSpace(book.Metadata.Language); l != "" {
		b.WriteString(`  <LanguageISO>` + escapeXML(l) + `</LanguageISO>` + "\n")
	}
	b.WriteString(`  <PageCount>` + strconv.Itoa(pageCount) + `</PageCount>` + "\n")
	b.WriteString(`</ComicInfo>` + "\n")
	return b.String()
}

func pad4(n int) string {
	s := strconv.Itoa(n)
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}
