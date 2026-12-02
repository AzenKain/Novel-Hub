package ebookconv

import (
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html/atom"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
)

var selfClosingNonVoidRegex = regexp.MustCompile(`(?is)<(a|div|span|p|section|em|strong|b|i|u|s|sub|sup|code|li|td|th|tr|h[1-6]|blockquote)\b([^<>]*?)/\s*>`)

func expandSelfClosingNonVoidTags(content string) string {
	if !strings.Contains(content, "/>") {
		return content
	}
	return selfClosingNonVoidRegex.ReplaceAllString(content, `<$1$2></$1>`)
}

func fragmentNodes(content string) []*nethtml.Node {
	content = expandSelfClosingNonVoidTags(content)
	nodes, err := nethtml.ParseFragment(strings.NewReader(content), &nethtml.Node{Type: nethtml.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return nil
	}
	return nodes
}

func buildChapterLinkKeys(chapters []ebookparse.ChapterData, keyFor func(ebookparse.ChapterData) string) map[string]string {
	keys := make(map[string]string, len(chapters)*2)
	for i, ch := range chapters {
		if ch.Index == 0 && i > 0 {
			ch.Index = i
		}
		if p := normAssetKey(ch.ContentPath); p != "" {
			keys[p] = keyFor(ch)
			if b := strings.ToLower(path.Base(p)); b != "" {
				if _, exists := keys[b]; !exists {
					keys[b] = keyFor(ch)
				}
			}
		}
	}
	return keys
}

func rewriteChapterLinkNodes(nodes []*nethtml.Node, basePath string, keys map[string]string) {
	if len(nodes) == 0 || len(keys) == 0 {
		return
	}
	baseDir := path.Dir(normAssetKey(basePath))
	if baseDir == "." {
		baseDir = ""
	}
	var rewrite func(n *nethtml.Node)
	rewrite = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode && n.Data == "a" {
			for i, attr := range n.Attr {
				if attr.Key != "href" {
					continue
				}
				value := strings.TrimSpace(attr.Val)
				lower := strings.ToLower(value)
				if value == "" || strings.HasPrefix(value, "#") ||
					strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") ||
					strings.HasPrefix(value, "//") ||
					strings.HasPrefix(lower, "kindle:") || strings.HasPrefix(lower, "mobi-section:") || strings.HasPrefix(lower, "section:") {
					continue
				}
				frag := ""
				cleanPath := value
				if hashIdx := strings.IndexByte(cleanPath, '#'); hashIdx >= 0 {
					frag = cleanPath[hashIdx:]
					cleanPath = cleanPath[:hashIdx]
				}
				if qIdx := strings.IndexByte(cleanPath, '?'); qIdx >= 0 {
					cleanPath = cleanPath[:qIdx]
				}
				if decoded, err := url.PathUnescape(cleanPath); err == nil {
					cleanPath = decoded
				}
				cleanPath = strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(cleanPath, "\\", "/"), "/"))
				resolved := cleanPath
				if baseDir != "" {
					resolved = strings.TrimPrefix(path.Clean("/"+baseDir+"/"+cleanPath), "/")
				}
				if key, ok := keys[resolved]; ok {
					n.Attr[i].Val = key + frag
				} else if key, ok := keys[cleanPath]; ok {
					n.Attr[i].Val = key + frag
				} else if b := path.Base(cleanPath); b != "" && b != "." {
					if key, ok := keys[b]; ok {
						n.Attr[i].Val = key + frag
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

func rebaseChapterLinks(content, basePath string, chapters []ebookparse.ChapterData, keyFor func(ebookparse.ChapterData) string) string {
	nodes := fragmentNodes(content)
	if len(nodes) == 0 {
		return content
	}
	keys := buildChapterLinkKeys(chapters, keyFor)
	rewriteChapterLinkNodes(nodes, basePath, keys)
	return renderXHTMLNodes(nodes)
}

var svgTagMap = map[string]string{
	"clippath":       "clipPath",
	"feblend":        "feBlend",
	"fecolormatrix":  "feColorMatrix",
	"feflood":        "feFlood",
	"fegaussianblur": "feGaussianBlur",
	"feoffset":       "feOffset",
	"foreignobject":  "foreignObject",
	"lineargradient": "linearGradient",
	"radialgradient": "radialGradient",
	"textpath":       "textPath",
}

var svgAttrMap = map[string]string{
	"viewbox":             "viewBox",
	"preserveaspectratio": "preserveAspectRatio",
	"clippathunits":       "clipPathUnits",
	"gradientunits":       "gradientUnits",
	"gradienttransform":   "gradientTransform",
	"patternunits":        "patternUnits",
	"patterntransform":    "patternTransform",
	"spreadmethod":        "spreadMethod",
	"markerwidth":         "markerWidth",
	"markerheight":        "markerHeight",
	"refx":                "refX",
	"refy":                "refY",
	"startoffset":         "startOffset",
	"stddeviation":        "stdDeviation",
}

func renderXHTMLNodes(nodes []*nethtml.Node) string {
	var b strings.Builder
	for _, n := range nodes {
		renderXHTMLNode(&b, n, false)
	}
	return b.String()
}

func renderXHTMLNode(b *strings.Builder, n *nethtml.Node, rawText bool) {
	switch n.Type {
	case nethtml.TextNode:
		if rawText {
			b.WriteString(n.Data)
		} else {
			b.WriteString(escapeXML(n.Data))
		}
	case nethtml.CommentNode:
		b.WriteString("<!--")
		b.WriteString(n.Data)
		b.WriteString("-->")
	case nethtml.ElementNode:
		tag := n.Data
		if mapped, ok := svgTagMap[strings.ToLower(tag)]; ok {
			tag = mapped
		}
		b.WriteByte('<')
		b.WriteString(tag)
		for _, a := range n.Attr {
			key := a.Key
			if mapped, ok := svgAttrMap[strings.ToLower(key)]; ok {
				key = mapped
			}
			b.WriteByte(' ')
			if a.Namespace != "" && !strings.Contains(key, ":") {
				b.WriteString(a.Namespace)
				b.WriteByte(':')
			}
			b.WriteString(key)
			b.WriteString(`="`)
			b.WriteString(escapeXML(a.Val))
			b.WriteByte('"')
		}
		if isVoidXHTMLElement(tag) && n.FirstChild == nil {
			b.WriteString("/>")
			return
		}
		b.WriteByte('>')
		childRaw := rawText || strings.EqualFold(tag, "script") || strings.EqualFold(tag, "style")
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderXHTMLNode(b, c, childRaw)
		}
		b.WriteString("</")
		b.WriteString(tag)
		b.WriteByte('>')
	case nethtml.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderXHTMLNode(b, c, rawText)
		}
	}
}

func isVoidXHTMLElement(tag string) bool {
	switch strings.ToLower(tag) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input",
		"link", "meta", "param", "source", "track", "wbr":
		return true
	default:
		return false
	}
}

func fragmentText(content string) string {
	var sb strings.Builder
	for _, n := range fragmentNodes(content) {
		writeText(n, &sb)
	}
	return strings.TrimSpace(sb.String())
}

func writeText(n *nethtml.Node, sb *strings.Builder) {
	switch n.Type {
	case nethtml.TextNode:
		sb.WriteString(n.Data)
	case nethtml.ElementNode:
		switch strings.ToLower(n.Data) {
		case "br":
			sb.WriteString("\n")
		case "p", "div", "article", "section", "figure", "figcaption", "h1", "h2", "h3", "h4", "h5", "h6",
			"li", "blockquote", "table", "tr", "td", "th", "pre", "ul", "ol":
			sb.WriteString("\n")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				writeText(c, sb)
			}
			sb.WriteString("\n")
			return
		case "script", "style", "head", "title":
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeText(c, sb)
	}
}

func splitParagraphs(content string) []string {
	var out []string
	var add func(n *nethtml.Node, inline bool)
	add = func(n *nethtml.Node, inline bool) {
		if n.Type == nethtml.TextNode {
			if strings.TrimSpace(n.Data) != "" && inline {
				out = append(out, n.Data)
			}
			return
		}
		if n.Type != nethtml.ElementNode {
			return
		}
		switch strings.ToLower(n.Data) {
		case "p", "h1", "h2", "h3", "h4", "h5", "h6", "figure", "blockquote", "li", "pre", "tr":
			inner := renderChildren(n)
			out = append(out, n.Data+"|"+strings.TrimSpace(inner))
			return
		case "br":
			return
		case "script", "style", "head", "title":
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			add(c, inline)
		}
	}
	for _, n := range fragmentNodes(content) {
		add(n, false)
	}
	return out
}

func renderChildren(n *nethtml.Node) string {
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		renderNode(c, &sb)
	}
	return sb.String()
}

func renderNode(n *nethtml.Node, sb *strings.Builder) {
	switch n.Type {
	case nethtml.TextNode:
		sb.WriteString(escapeXML(n.Data))
	case nethtml.ElementNode:
		tag := strings.ToLower(n.Data)
		switch tag {
		case "strong", "b":
			sb.WriteString("<b>")
			sb.WriteString(renderChildren(n))
			sb.WriteString("</b>")
		case "em", "i":
			sb.WriteString("<i>")
			sb.WriteString(renderChildren(n))
			sb.WriteString("</i>")
		case "u":
			sb.WriteString("<u>")
			sb.WriteString(renderChildren(n))
			sb.WriteString("</u>")
		case "s", "del", "strike":
			sb.WriteString("<s>")
			sb.WriteString(renderChildren(n))
			sb.WriteString("</s>")
		case "code":
			sb.WriteString("<code>")
			sb.WriteString(renderChildren(n))
			sb.WriteString("</code>")
		case "a":
			href := strings.TrimSpace(fileAttr(n, "href"))
			if href != "" {
				sb.WriteString(`<a href="`)
				sb.WriteString(escapeXML(href))
				sb.WriteString(`">`)
				sb.WriteString(renderChildren(n))
				sb.WriteString("</a>")
			} else {
				sb.WriteString(renderChildren(n))
			}
		case "br":
			sb.WriteString(" ")
		case "img":
			for _, a := range n.Attr {
				if a.Key == "src" {
					sb.WriteString(` <img src="`)
					sb.WriteString(escapeXML(a.Val))
					sb.WriteString(`"/>`)
				}
			}
		case "script", "style", "head", "title":
			return
		default:
			sb.WriteString(renderChildren(n))
		}
	}
}

func escapeXML(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func imageExt(src string) string {
	src = strings.SplitN(src, "?", 2)[0]
	src = strings.SplitN(src, "#", 2)[0]
	ext := strings.ToLower(filepath.Ext(src))
	if ext == ".jpeg" || ext == ".jpg" {
		return ".jpg"
	}
	if ext == ".png" || ext == ".gif" || ext == ".webp" || ext == ".svg" || ext == ".bmp" {
		return ext
	}
	return ".jpg"
}

func imageFilename(src string, idx int) string {
	return "img_" + strconv.Itoa(idx) + imageExt(src)
}

func mediaType(src string) string {
	ext := strings.ToLower(filepath.Ext(src))
	switch ext {
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	default:
		return "image/jpeg"
	}
}
