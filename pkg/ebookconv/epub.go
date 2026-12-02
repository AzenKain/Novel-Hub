package ebookconv

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
)

func writeEPUB(book *ebookparse.BookData, images []Image) ([]byte, error) {
	return writeEPUBWithKobo(book, images, false)
}

func writeEPUBWithKobo(book *ebookparse.BookData, images []Image, kobo bool) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeEPUBWithKoboToWriter(book, images, kobo, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeEPUBWithKoboToWriter(book *ebookparse.BookData, images []Image, kobo bool, out io.Writer) error {
	resolver := newImageResolver(images)
	bookUID := "urn:uuid:" + newID()
	chapterNumByPath := make(map[string]int, len(book.Chapters))
	for i, ch := range book.Chapters {
		if k := normAssetKey(ch.ContentPath); k != "" {
			if _, exists := chapterNumByPath[k]; !exists {
				chapterNumByPath[k] = i + 1
			}
		}
	}

	zw := zip.NewWriter(out)

	hdr := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	mw, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	if _, err := mw.Write([]byte("application/epub+zip")); err != nil {
		return err
	}
	if err := writeZipString(zw, "META-INF/container.xml", containerXML()); err != nil {
		return err
	}
	if err := writeZipString(zw, "OEBPS/content.opf", opfXML(book, images, bookUID)); err != nil {
		return err
	}
	if err := writeZipString(zw, "OEBPS/toc.ncx", ncxXML(book, bookUID)); err != nil {
		return err
	}
	if err := writeZipString(zw, "OEBPS/nav.xhtml", navXHTML(book)); err != nil {
		return err
	}
	linkKeys := buildChapterLinkKeys(book.Chapters, func(c ebookparse.ChapterData) string {
		if n, ok := chapterNumByPath[normAssetKey(c.ContentPath)]; ok {
			return "chapter_" + strconv.Itoa(n) + ".xhtml"
		}
		return "chapter_" + strconv.Itoa(c.Index+1) + ".xhtml"
	})
	for i, ch := range book.Chapters {
		nodes := fragmentNodes(ch.Content)
		var body string
		if len(nodes) > 0 {
			rewriteChapterLinkNodes(nodes, ch.ContentPath, linkKeys)
			rewriteEPUBImageNodes(nodes, ch.ContentPath, images, resolver)
			if kobo {
				body = kepubifyNodes(nodes)
			} else {
				body = renderXHTMLNodes(nodes)
			}
		} else {
			body = ch.Content
		}
		xhtml := chapterXHTML(book, ch, body)
		if err := writeZipString(zw, "OEBPS/chapter_"+strconv.Itoa(i+1)+".xhtml", xhtml); err != nil {
			return err
		}
	}
	for _, img := range images {
		w, err := zw.Create("OEBPS/images/" + img.Name)
		if err != nil {
			return err
		}
		if _, err := w.Write(img.Data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeZipString(zw *zip.Writer, name string, content string) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write([]byte(content))
	return err
}

func containerXML() string {
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">` + "\n" +
		`  <rootfiles>` + "\n" +
		`    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>` + "\n" +
		`  </rootfiles>` + "\n" +
		`</container>` + "\n"
}

func opfXML(book *ebookparse.BookData, images []Image, bookUID string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">` + "\n")
	b.WriteString(`  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + "\n")
	b.WriteString(`    <dc:identifier id="uid">`)
	b.WriteString(escapeXML(bookUID))
	b.WriteString(`</dc:identifier>` + "\n")
	b.WriteString(`    <dc:title>`)
	b.WriteString(escapeXML(fallbackTitle(book)))
	b.WriteString(`</dc:title>` + "\n")
	if strings.TrimSpace(book.Metadata.Author) != "" {
		b.WriteString(`    <dc:creator>`)
		b.WriteString(escapeXML(strings.TrimSpace(book.Metadata.Author)))
		b.WriteString(`</dc:creator>` + "\n")
	}
	lang := strings.TrimSpace(book.Metadata.Language)
	if lang == "" {
		lang = "en"
	}
	b.WriteString(`    <dc:language>`)
	b.WriteString(escapeXML(lang))
	b.WriteString(`</dc:language>` + "\n")
	if pub := strings.TrimSpace(book.Metadata.Publisher); pub != "" {
		b.WriteString(`    <dc:publisher>`)
		b.WriteString(escapeXML(pub))
		b.WriteString(`</dc:publisher>` + "\n")
	}
	if date := strings.TrimSpace(book.Metadata.Date); date != "" {
		b.WriteString(`    <dc:date>`)
		b.WriteString(escapeXML(date))
		b.WriteString(`</dc:date>` + "\n")
	}
	if desc := strings.TrimSpace(book.Metadata.Description); desc != "" {
		b.WriteString(`    <dc:description>`)
		b.WriteString(escapeXML(desc))
		b.WriteString(`</dc:description>` + "\n")
	}
	for _, subj := range book.Metadata.Subjects {
		if s := strings.TrimSpace(subj); s != "" {
			b.WriteString(`    <dc:subject>`)
			b.WriteString(escapeXML(s))
			b.WriteString(`</dc:subject>` + "\n")
		}
	}
	if series := strings.TrimSpace(book.Metadata.Series); series != "" {
		b.WriteString(`    <meta property="belongs-to-collection" id="series">`)
		b.WriteString(escapeXML(series))
		b.WriteString(`</meta>` + "\n")
		b.WriteString(`    <meta refines="#series" property="collection-type">series</meta>` + "\n")
		b.WriteString(`    <meta name="calibre:series" content="`)
		b.WriteString(escapeXML(series))
		b.WriteString(`"/>` + "\n")
		if idx := strings.TrimSpace(book.Metadata.SeriesIndex); idx != "" {
			b.WriteString(`    <meta refines="#series" property="group-position">`)
			b.WriteString(escapeXML(idx))
			b.WriteString(`</meta>` + "\n")
			b.WriteString(`    <meta name="calibre:series_index" content="`)
			b.WriteString(escapeXML(idx))
			b.WriteString(`"/>` + "\n")
		}
	}
	b.WriteString(`    <meta property="dcterms:modified">`)
	b.WriteString(time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	b.WriteString(`</meta>` + "\n")
	for i, img := range images {
		if img.IsCover {
			b.WriteString(`    <meta name="cover" content="img_`)
			b.WriteString(strconv.Itoa(i + 1))
			b.WriteString(`"/>` + "\n")
			break
		}
	}
	b.WriteString(`    <meta name="generator" content="NovelHub"/>` + "\n")
	b.WriteString(`  </metadata>` + "\n")

	b.WriteString(`  <manifest>` + "\n")
	b.WriteString(`    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>` + "\n")
	b.WriteString(`    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
	for i := range book.Chapters {
		b.WriteString(`    <item id="chapter_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`" href="chapter_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`.xhtml" media-type="application/xhtml+xml"/>` + "\n")
	}
	for i, img := range images {
		b.WriteString(`    <item id="img_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`" href="images/`)
		b.WriteString(escapeXML(img.Name))
		b.WriteString(`" media-type="`)
		b.WriteString(mediaTypeForBytes(img.Data, mediaType(img.Src)))
		if img.IsCover {
			b.WriteString(`" properties="cover-image"/>` + "\n")
		} else {
			b.WriteString(`"/>` + "\n")
		}
	}
	b.WriteString(`  </manifest>` + "\n")

	b.WriteString(`  <spine toc="ncx">` + "\n")
	for i := range book.Chapters {
		b.WriteString(`    <itemref idref="chapter_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`"/>` + "\n")
	}
	b.WriteString(`  </spine>` + "\n")
	b.WriteString(`</package>` + "\n")
	return b.String()
}

func ncxXML(book *ebookparse.BookData, bookUID string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">` + "\n")
	b.WriteString(`  <head><meta name="dtb:uid" content="`)
	b.WriteString(escapeXML(bookUID))
	b.WriteString(`"/></head>` + "\n")
	b.WriteString(`  <docTitle><text>`)
	b.WriteString(escapeXML(fallbackTitle(book)))
	b.WriteString(`</text></docTitle>` + "\n")
	b.WriteString(`  <navMap>` + "\n")
	for i, ch := range book.Chapters {
		title := strings.TrimSpace(ch.Title)
		if title == "" {
			title = fmt.Sprintf("Chapter %d", i+1)
		}
		b.WriteString(`    <navPoint id="nav_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`" playOrder="`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`">` + "\n")
		b.WriteString(`      <navLabel><text>`)
		b.WriteString(escapeXML(title))
		b.WriteString(`</text></navLabel>` + "\n")
		b.WriteString(`      <content src="chapter_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`.xhtml"/>` + "\n")
		b.WriteString(`    </navPoint>` + "\n")
	}
	b.WriteString(`  </navMap>` + "\n")
	b.WriteString(`</ncx>` + "\n")
	return b.String()
}

func navXHTML(book *ebookparse.BookData) string {
	lang := strings.TrimSpace(book.Metadata.Language)
	if lang == "" {
		lang = "en"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE html>` + "\n")
	b.WriteString(`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="` + escapeXML(lang) + `" lang="` + escapeXML(lang) + `">` + "\n")
	b.WriteString(`<head><meta charset="utf-8"/><title>`)
	b.WriteString(escapeXML(fallbackTitle(book)))
	b.WriteString(`</title></head>` + "\n")
	b.WriteString(`<body>` + "\n")
	b.WriteString(`  <nav epub:type="toc" id="toc">` + "\n")
	b.WriteString(`    <ol>` + "\n")
	for i, ch := range book.Chapters {
		title := strings.TrimSpace(ch.Title)
		if title == "" {
			title = fmt.Sprintf("Chapter %d", i+1)
		}
		b.WriteString(`      <li><a href="chapter_`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`.xhtml">`)
		b.WriteString(escapeXML(title))
		b.WriteString(`</a></li>` + "\n")
	}
	b.WriteString(`    </ol>` + "\n")
	b.WriteString(`  </nav>` + "\n")
	b.WriteString(`</body>` + "\n")
	b.WriteString(`</html>` + "\n")
	return b.String()
}

func chapterXHTML(book *ebookparse.BookData, ch ebookparse.ChapterData, body string) string {
	title := strings.TrimSpace(ch.Title)
	if title == "" {
		title = fallbackTitle(book)
	}
	lang := strings.TrimSpace(book.Metadata.Language)
	if lang == "" {
		lang = "en"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<!DOCTYPE html>` + "\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml" xml:lang="` + escapeXML(lang) + `" lang="` + escapeXML(lang) + `">` + "\n" +
		`<head><meta charset="utf-8"/><title>` + escapeXML(title) + `</title>` + "\n" +
		`<style>body{margin:1em;font-family:serif;line-height:1.5}img{max-width:100%;height:auto}</style>` + "\n" +
		`</head>` + "\n" +
		`<body>` + "\n" +
		body + "\n" +
		`</body>` + "\n" +
		`</html>` + "\n"
}

func rewriteEPUBImageNodes(nodes []*nethtml.Node, chapterPath string, images []Image, resolver imageResolver) {
	var rewrite func(n *nethtml.Node)
	rewrite = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			switch strings.ToLower(n.Data) {
			case "img":
				for i, a := range n.Attr {
					if a.Key == "src" {
						if idx, ok := resolver.resolve(chapterPath, a.Val); ok {
							n.Attr[i].Val = "images/" + images[idx].Name
						}
					}
				}
			case "image":
				for i, a := range n.Attr {
					if (a.Namespace == "xlink" && a.Key == "href") || a.Key == "xlink:href" {
						if idx, ok := resolver.resolve(chapterPath, a.Val); ok {
							n.Attr[i].Val = "images/" + images[idx].Name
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
}

func rebaseImages(content string, chapterPath string, images []Image, resolver imageResolver) string {
	nodes := fragmentNodes(content)
	if len(nodes) == 0 {
		return content
	}
	rewriteEPUBImageNodes(nodes, chapterPath, images, resolver)
	return renderXHTMLNodes(nodes)
}
