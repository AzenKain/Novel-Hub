package ebookconv

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
)

func writeTXT(book *ebookparse.BookData) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeTXTToWriter(book, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeTXTToWriter(book *ebookparse.BookData, w io.Writer) error {
	var b strings.Builder
	ruler := 0
	if n := utf8.RuneCountInString(book.Metadata.Title); n > ruler {
		ruler = n
	}
	if n := utf8.RuneCountInString(book.Metadata.Author); n > ruler {
		ruler = n
	}
	if ruler < 24 {
		ruler = 24
	}
	if book.Metadata.Title != "" {
		b.WriteString(book.Metadata.Title)
		b.WriteString("\n")
	}
	if book.Metadata.Author != "" {
		b.WriteString(book.Metadata.Author)
		b.WriteString("\n")
	}
	if book.Metadata.Title != "" || book.Metadata.Author != "" {
		b.WriteString(strings.Repeat("=", ruler))
		b.WriteString("\n\n")
	}
	for _, ch := range book.Chapters {
		if ch.Title != "" {
			b.WriteString("\n")
			b.WriteString(ch.Title)
			b.WriteString("\n")
			b.WriteString(strings.Repeat("-", ruler))
			b.WriteString("\n\n")
		}
		b.WriteString(fragmentText(ch.Content))
		b.WriteString("\n\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeFB2(book *ebookparse.BookData, images []Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeFB2ToWriter(book, images, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeFB2ToWriter(book *ebookparse.BookData, images []Image, w io.Writer) error {
	resolver := newImageResolver(images)
	chapterIdxByPath := make(map[string]int, len(book.Chapters))
	for i, ch := range book.Chapters {
		if k := normAssetKey(ch.ContentPath); k != "" {
			if _, exists := chapterIdxByPath[k]; !exists {
				chapterIdxByPath[k] = i
			}
		}
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">` + "\n")

	b.WriteString("<description><title-info>")
	for _, subj := range book.Metadata.Subjects {
		if s := strings.TrimSpace(subj); s != "" {
			b.WriteString("<genre>")
			b.WriteString(escapeXML(s))
			b.WriteString("</genre>")
		}
	}
	if book.Metadata.Author != "" {
		first, last := splitAuthor(book.Metadata.Author)
		b.WriteString("<author>")
		if first != "" {
			b.WriteString("<first-name>")
			b.WriteString(escapeXML(first))
			b.WriteString("</first-name>")
		}
		if last != "" {
			b.WriteString("<last-name>")
			b.WriteString(escapeXML(last))
			b.WriteString("</last-name>")
		}
		b.WriteString("</author>")
	}
	b.WriteString("<book-title>")
	b.WriteString(escapeXML(fallbackTitle(book)))
	b.WriteString("</book-title>")
	if book.Metadata.Language != "" {
		b.WriteString("<lang>")
		b.WriteString(escapeXML(book.Metadata.Language))
		b.WriteString("</lang>")
	}
	if strings.TrimSpace(book.Metadata.Description) != "" {
		b.WriteString("<annotation><p>")
		b.WriteString(escapeXML(strings.TrimSpace(book.Metadata.Description)))
		b.WriteString("</p></annotation>")
	}
	if date := strings.TrimSpace(book.Metadata.Date); date != "" {
		b.WriteString("<date>")
		b.WriteString(escapeXML(date))
		b.WriteString("</date>")
	}
	hasCoverData := len(book.Metadata.CoverData) > 0 && !book.Metadata.IsDefaultCover
	if hasCoverData {
		b.WriteString(`<coverpage><image l:href="#cover"/></coverpage>`)
	}
	if series := strings.TrimSpace(book.Metadata.Series); series != "" {
		b.WriteString(`<sequence name="`)
		b.WriteString(escapeXML(series))
		b.WriteByte('"')
		if idx := strings.TrimSpace(book.Metadata.SeriesIndex); idx != "" {
			b.WriteString(` number="`)
			b.WriteString(escapeXML(idx))
			b.WriteByte('"')
		}
		b.WriteString(`/>`)
	}
	b.WriteString("</title-info>")
	b.WriteString("<document-info><id>")
	b.WriteString(newID())
	b.WriteString("</id><program-used>NovelHub</program-used><date>")
	b.WriteString(today())
	b.WriteString("</date></document-info>")
	if pub := strings.TrimSpace(book.Metadata.Publisher); pub != "" {
		b.WriteString("<publish-info><publisher>")
		b.WriteString(escapeXML(pub))
		b.WriteString("</publisher></publish-info>")
	}
	b.WriteString("</description>")

	b.WriteString("<body>")
	for i, ch := range book.Chapters {
		b.WriteString(`<section id="sec_`)
		b.WriteString(strconv.Itoa(i))
		b.WriteString(`">`)
		if strings.TrimSpace(ch.Title) != "" {
			b.WriteString("<title><p>")
			b.WriteString(escapeXML(strings.TrimSpace(ch.Title)))
			b.WriteString("</p></title>")
		}
		content := rebaseChapterLinks(ch.Content, ch.ContentPath, book.Chapters, func(c ebookparse.ChapterData) string {
			if idx, ok := chapterIdxByPath[normAssetKey(c.ContentPath)]; ok {
				return fmt.Sprintf("section:%d", idx)
			}
			return fmt.Sprintf("section:%d", c.Index)
		})
		for _, n := range fragmentNodes(content) {
			writeFB2Node(n, &b, ch.ContentPath, resolver, fb2ListContext{})
		}
		b.WriteString("</section>")
	}
	b.WriteString("</body>")

	if hasCoverData {
		b.WriteString(`<binary id="cover" content-type="`)
		b.WriteString(mediaTypeForBytes(book.Metadata.CoverData, book.Metadata.CoverType))
		b.WriteString(`">`)
		b.WriteString(base64Encode(book.Metadata.CoverData))
		b.WriteString("</binary>")
	}
	for i, img := range images {
		b.WriteString(`<binary id="fb2img`)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(`" content-type="`)
		b.WriteString(mediaTypeForBytes(img.Data, mediaType(img.Src)))
		b.WriteString(`">`)
		b.WriteString(base64Encode(img.Data))
		b.WriteString("</binary>")
	}
	b.WriteString("</FictionBook>")
	_, err := io.WriteString(w, b.String())
	return err
}

type fb2ListContext struct {
	ordered bool
	index   *int
}

func writeFB2Node(n *nethtml.Node, b *strings.Builder, chapterPath string, resolver imageResolver, listCtx fb2ListContext) {
	switch n.Type {
	case nethtml.TextNode:
		b.WriteString(escapeXML(n.Data))
	case nethtml.ElementNode:
		switch strings.ToLower(n.Data) {
		case "ul":
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{ordered: false})
		case "ol":
			counter := 0
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{ordered: true, index: &counter})
		case "li":
			b.WriteString("<p>")
			if listCtx.ordered && listCtx.index != nil {
				*listCtx.index++
				b.WriteString(strconv.Itoa(*listCtx.index))
				b.WriteString(". ")
			} else {
				b.WriteString("• ")
			}
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</p>")
		case "h1", "h2", "h3", "h4", "h5", "h6":
			b.WriteString("<p><strong>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</strong></p>")
		case "p":
			b.WriteString("<p>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</p>")
		case "blockquote":
			b.WriteString("<cite><p>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</p></cite>")
		case "cite":
			b.WriteString("<p>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</p>")
		case "strong", "b":
			b.WriteString("<strong>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</strong>")
		case "em", "i":
			b.WriteString("<emphasis>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</emphasis>")
		case "s", "del", "strike":
			b.WriteString("<strikethrough>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</strikethrough>")
		case "sup":
			b.WriteString("<sup>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</sup>")
		case "sub":
			b.WriteString("<sub>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</sub>")
		case "code", "pre":
			b.WriteString("<code>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</code>")
		case "table":
			b.WriteString("<table>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</table>")
		case "tr":
			b.WriteString("<tr>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</tr>")
		case "th":
			b.WriteString("<th>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</th>")
		case "td":
			b.WriteString("<td>")
			writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			b.WriteString("</td>")
		case "img":
			if idx, ok := resolver.resolve(chapterPath, fileAttr(n, "src")); ok {
				b.WriteString(`<image l:href="#fb2img`)
				b.WriteString(strconv.Itoa(idx + 1))
				b.WriteString(`"/>`)
			}
		case "image":
			href := fileAttr(n, "xlink:href")
			if href == "" {
				href = fileAttr(n, "href")
			}
			if idx, ok := resolver.resolve(chapterPath, href); ok {
				b.WriteString(`<image l:href="#fb2img`)
				b.WriteString(strconv.Itoa(idx + 1))
				b.WriteString(`"/>`)
			}
		case "a":
			if href := fileAttr(n, "href"); href != "" && href != "#" {
				fbHref := href
				if secPart, ok := strings.CutPrefix(strings.ToLower(href), "section:"); ok {
					secNum := strings.SplitN(secPart, "#", 2)[0]
					if _, err := strconv.Atoi(secNum); err == nil {
						fbHref = "#sec_" + secNum
					}
				}
				b.WriteString(`<a l:href="`)
				b.WriteString(escapeXML(fbHref))
				b.WriteString(`">`)
				writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
				b.WriteString("</a>")
			} else {
				writeFB2Children(n, b, chapterPath, resolver, fb2ListContext{})
			}
		case "br":
			b.WriteString("\n")
		case "script", "style", "head", "title":
			return
		default:
			writeFB2Children(n, b, chapterPath, resolver, listCtx)
		}
	}
}

func writeFB2Children(n *nethtml.Node, b *strings.Builder, chapterPath string, resolver imageResolver, listCtx fb2ListContext) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeFB2Node(c, b, chapterPath, resolver, listCtx)
	}
}
