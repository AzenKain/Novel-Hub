package ebookparse

import (
	"bufio"
	"bytes"
	"html"
	"io"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark"
	nethtml "golang.org/x/net/html"
)

func TitleFromPath(filePath string) string {
	name := filepath.Base(filePath)
	ext := filepath.Ext(name)
	if strings.HasSuffix(strings.ToLower(name), ".kepub.epub") {
		ext = ".kepub.epub"
	}
	title := strings.TrimSuffix(name, ext)
	title = CleanChapterTitle(title)
	title = strings.ReplaceAll(title, "_", " ")
	title = strings.ReplaceAll(title, "-", " ")
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return "Untitled"
	}
	return title
}

func PlainTextToHTML(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return `<article><p>No readable text was found in this file.</p></article>`
	}
	var out strings.Builder
	out.WriteString(`<article>`)
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 1024), 4*1024*1024)
	var paragraph bytes.Buffer
	flush := func() {
		value := strings.TrimSpace(paragraph.String())
		if value == "" {
			paragraph.Reset()
			return
		}
		out.WriteString("<p>")
		out.WriteString(html.EscapeString(value))
		out.WriteString("</p>")
		paragraph.Reset()
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			flush()
			continue
		}
		if paragraph.Len() > 0 {
			paragraph.WriteByte(' ')
		}
		paragraph.WriteString(line)
	}
	flush()
	out.WriteString(`</article>`)
	return out.String()
}

func PreformattedTextToHTML(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return `<article><p>No readable text was found in this file.</p></article>`
	}
	return `<article><pre style="white-space: pre-wrap; font-family: inherit; line-height: inherit;">` + html.EscapeString(text) + `</pre></article>`
}

func MarkdownToHTML(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return `<article><p>No readable text was found in this file.</p></article>`
	}
	var buf bytes.Buffer
	if err := goldmark.Convert([]byte(text), &buf); err != nil {
		return PlainTextToHTML(text)
	}
	return `<article>` + SanitizeHTMLFragment(buf.String()) + `</article>`
}

func FirstMarkdownHeading(text string) string {
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 1024), 4*1024*1024)
	inFence := false
	fenceChar := byte(0)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			ch := line[0]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			continue
		}
		value := strings.TrimLeft(line, "#")
		value = strings.TrimSpace(value)
		value = strings.TrimRight(value, "# ")
		if value != "" {
			return value
		}
	}
	return ""
}

// SanitizeHTMLFragment removes active script/plugin tags, inline event handlers,
// and unsafe URI schemes while preserving reader formatting elements and safe SVG/media.
func SanitizeHTMLFragment(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	tokenizer := nethtml.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	out.Grow(len(raw))

	skipDepth := 0
	for {
		tt := tokenizer.Next()
		if tt == nethtml.ErrorToken {
			if tokenizer.Err() == io.EOF {
				break
			}
			break
		}

		switch tt {
		case nethtml.TextToken:
			if skipDepth == 0 {
				out.WriteString(html.EscapeString(string(tokenizer.Text())))
			}
		case nethtml.CommentToken, nethtml.DoctypeToken:
			continue
		case nethtml.StartTagToken, nethtml.SelfClosingTagToken:
			tok := tokenizer.Token()
			tag := strings.ToLower(tok.Data)
			if isBlockedActiveTag(tag) {
				if tt == nethtml.StartTagToken {
					skipDepth++
				}
				continue
			}
			if skipDepth > 0 {
				continue
			}
			writeSanitizedToken(&out, tok, tt == nethtml.SelfClosingTagToken)
		case nethtml.EndTagToken:
			tok := tokenizer.Token()
			tag := strings.ToLower(tok.Data)
			if isBlockedActiveTag(tag) {
				if skipDepth > 0 {
					skipDepth--
				}
				continue
			}
			if skipDepth > 0 {
				continue
			}
			out.WriteString("</")
			out.WriteString(tag)
			out.WriteByte('>')
		}
	}
	return out.String()
}

func isBlockedActiveTag(tag string) bool {
	switch tag {
	case "script", "iframe", "frame", "frameset", "object", "embed", "applet", "base", "meta", "noscript":
		return true
	default:
		return false
	}
}

func isUnsafeURLValue(val string) bool {
	decoded := html.UnescapeString(val)
	var compact strings.Builder
	for _, r := range decoded {
		if r <= 0x20 || r == 0x7f {
			continue
		}
		compact.WriteRune(r)
	}
	lower := strings.ToLower(compact.String())
	return strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(lower, "vbscript:") ||
		strings.HasPrefix(lower, "data:text/html") ||
		strings.HasPrefix(lower, "data:application/xhtml+xml")
}

func writeSanitizedToken(out *strings.Builder, tok nethtml.Token, selfClosing bool) {
	tag := strings.ToLower(tok.Data)
	out.WriteByte('<')
	out.WriteString(tag)
	for _, attr := range tok.Attr {
		key := strings.ToLower(strings.TrimSpace(attr.Key))
		if key == "" || strings.HasPrefix(key, "on") || key == "srcdoc" {
			continue
		}
		if (key == "href" || key == "src" || key == "xlink:href" || key == "formaction" || key == "action" || key == "poster") && isUnsafeURLValue(attr.Val) {
			continue
		}
		if key == "style" {
			lowerStyle := strings.ToLower(attr.Val)
			if strings.Contains(lowerStyle, "expression(") || strings.Contains(lowerStyle, "javascript:") {
				continue
			}
		}
		out.WriteByte(' ')
		out.WriteString(attr.Key)
		out.WriteString(`="`)
		out.WriteString(html.EscapeString(attr.Val))
		out.WriteByte('"')
	}
	if selfClosing {
		out.WriteString(" />")
	} else {
		out.WriteByte('>')
	}
}
