package ebookconv

import (
	"archive/zip"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/constants"
)

var (
	whitespaceSplit = regexp.MustCompile(`(\s+)`)
	bodyOpenRegex   = regexp.MustCompile(`(?i)<body(?:\s[^>]*)?>`)
	bodyCloseRegex  = regexp.MustCompile(`(?i)</body>`)
)

func writeKEPUB(book *ebookparse.BookData, images []Image) ([]byte, error) {
	return writeEPUBWithKobo(book, images, true)
}

// InjectKoboSpans wraps readable text inside Kobo span elements while
// preserving XML declarations, <head>, scripts, styles, and existing koboSpans.
func InjectKoboSpans(input string) string {
	if strings.TrimSpace(input) == "" {
		return input
	}

	if openLoc := bodyOpenRegex.FindStringIndex(input); openLoc != nil {
		if closeLocs := bodyCloseRegex.FindAllStringIndex(input, -1); len(closeLocs) > 0 {
			closeLoc := closeLocs[len(closeLocs)-1]
			if closeLoc[0] >= openLoc[1] {
				prefix := input[:openLoc[1]]
				bodyInner := input[openLoc[1]:closeLoc[0]]
				suffix := input[closeLoc[0]:]
				return prefix + kepubify(bodyInner) + suffix
			}
		}
	}

	nodes := fragmentNodes(input)
	if len(nodes) == 0 || !hasElementNode(nodes) {
		return input
	}
	return kepubifyNodes(nodes)
}

// ConvertEPUBToKePub streams an EPUB archive into a KePub archive with Kobo
// reading spans injected into HTML/XHTML documents while keeping assets intact.
func ConvertEPUBToKePub(epubReader io.ReaderAt, size int64, out io.Writer) (err error) {
	zr, err := zip.NewReader(epubReader, size)
	if err != nil {
		return fmt.Errorf("failed to open epub zip reader: %w", err)
	}
	if len(zr.File) > constants.MaxArchiveEntries {
		return fmt.Errorf("epub archive has too many entries")
	}

	var total uint64
	for _, file := range zr.File {
		if file.UncompressedSize64 > constants.MaxArchiveAssetSize {
			return fmt.Errorf("epub entry %s exceeds size limit", file.Name)
		}
		if file.UncompressedSize64 > uint64(constants.MaxArchiveUncompressedBytes)-total {
			return fmt.Errorf("epub archive exceeds uncompressed size limit")
		}
		total += file.UncompressedSize64
	}

	zw := zip.NewWriter(out)
	defer func() {
		if closeErr := zw.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("failed to close kepub zip writer: %w", closeErr)
		}
	}()

	var actualTotal int64
	for _, file := range zr.File {
		rc, openErr := file.Open()
		if openErr != nil {
			return fmt.Errorf("failed to open file %s in epub: %w", file.Name, openErr)
		}

		ext := strings.ToLower(filepath.Ext(file.Name))
		if ext == ".xhtml" || ext == ".html" || ext == ".htm" {
			buf, readErr := ebookparse.ReadAllLimit(rc, constants.MaxArchiveAssetSize)
			closeErr := rc.Close()
			if readErr != nil {
				return fmt.Errorf("failed to read file %s: %w", file.Name, readErr)
			}
			if closeErr != nil {
				return fmt.Errorf("failed to close file %s: %w", file.Name, closeErr)
			}
			actualTotal += int64(len(buf))
			if actualTotal > constants.MaxArchiveUncompressedBytes {
				return fmt.Errorf("epub archive exceeds uncompressed size limit")
			}

			method := file.Method
			if method != zip.Store && method != zip.Deflate {
				method = zip.Deflate
			}
			fh := zip.FileHeader{
				Name:     file.Name,
				Method:   method,
				Modified: file.Modified,
			}
			fw, createErr := zw.CreateHeader(&fh)
			if createErr != nil {
				return fmt.Errorf("failed to create zip header for %s: %w", file.Name, createErr)
			}
			if _, err = io.WriteString(fw, InjectKoboSpans(string(buf))); err != nil {
				return fmt.Errorf("failed to write zip file content for %s: %w", file.Name, err)
			}
			continue
		}

		fh := file.FileHeader
		fw, createErr := zw.CreateHeader(&fh)
		if createErr != nil {
			_ = rc.Close()
			return fmt.Errorf("failed to create zip header for %s: %w", file.Name, createErr)
		}

		written, copyErr := io.Copy(fw, io.LimitReader(rc, constants.MaxArchiveAssetSize+1))
		closeErr := rc.Close()
		if copyErr != nil {
			return fmt.Errorf("failed to copy file %s: %w", file.Name, copyErr)
		}
		if written > constants.MaxArchiveAssetSize {
			return fmt.Errorf("epub entry %s exceeds size limit", file.Name)
		}
		actualTotal += written
		if actualTotal > constants.MaxArchiveUncompressedBytes {
			return fmt.Errorf("epub archive exceeds uncompressed size limit")
		}
		if closeErr != nil {
			return fmt.Errorf("failed to close file %s: %w", file.Name, closeErr)
		}
	}

	return nil
}

func kepubify(content string) string {
	nodes := fragmentNodes(content)
	if len(nodes) == 0 {
		return content
	}
	return kepubifyNodes(nodes)
}

func kepubifyNodes(nodes []*nethtml.Node) string {
	uuid := strings.ReplaceAll(newID(), "-", "")
	span := 1
	var rewrite func(n *nethtml.Node)
	rewrite = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			if shouldSkipKepubElement(n) {
				return
			}
		}
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == nethtml.TextNode {
				replacement := koboSpans(c.Data, uuid, &span)
				if len(replacement) > 0 {
					for _, sn := range replacement {
						n.InsertBefore(sn, c)
					}
					n.RemoveChild(c)
				}
			} else {
				rewrite(c)
			}
			c = next
		}
	}
	for _, n := range nodes {
		if n.Type == nethtml.TextNode {
			// Top-level text nodes outside any wrapper element are preserved via fragment wrapper below.
			continue
		}
		rewrite(n)
	}
	var b strings.Builder
	for _, n := range nodes {
		if n.Type == nethtml.TextNode {
			replacement := koboSpans(n.Data, uuid, &span)
			if len(replacement) > 0 {
				for _, sn := range replacement {
					renderXHTMLNode(&b, sn, false)
				}
				continue
			}
		}
		renderXHTMLNode(&b, n, false)
	}
	return b.String()
}

func hasElementNode(nodes []*nethtml.Node) bool {
	for _, n := range nodes {
		if n.Type == nethtml.ElementNode {
			return true
		}
	}
	return false
}

func shouldSkipKepubElement(n *nethtml.Node) bool {
	switch strings.ToLower(n.Data) {
	case "script", "style", "title", "head", "svg", "math",
		"pre", "code", "textarea", "option", "noscript",
		"iframe", "object", "embed", "video", "audio", "canvas":
		return true
	}
	for _, attr := range n.Attr {
		if attr.Key == "class" {
			for _, cls := range strings.Fields(attr.Val) {
				if cls == "koboSpan" {
					return true
				}
			}
		}
	}
	return false
}

func koboSpans(text, uuid string, counter *int) []*nethtml.Node {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	runs := whitespaceSplit.FindAllStringIndex(text, -1)
	if len(runs) == 0 {
		*counter++
		return []*nethtml.Node{koboWord(text, uuid, *counter)}
	}
	out := make([]*nethtml.Node, 0, len(runs)*2+1)
	last := 0
	for _, loc := range runs {
		if loc[0] > last {
			*counter++
			out = append(out, koboWord(text[last:loc[0]], uuid, *counter))
		}
		out = append(out, &nethtml.Node{Type: nethtml.TextNode, Data: text[loc[0]:loc[1]]})
		last = loc[1]
	}
	if last < len(text) {
		*counter++
		out = append(out, koboWord(text[last:], uuid, *counter))
	}
	return out
}

func koboWord(word, uuid string, n int) *nethtml.Node {
	return &nethtml.Node{
		Type: nethtml.ElementNode,
		Data: "span",
		Attr: []nethtml.Attribute{
			{Key: "class", Val: "koboSpan"},
			{Key: "id", Val: fmt.Sprintf("kobo.%s.%d", uuid, n)},
		},
		FirstChild: &nethtml.Node{Type: nethtml.TextNode, Data: word},
	}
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
		b.WriteByte('<')
		b.WriteString(tag)
		for _, a := range n.Attr {
			b.WriteByte(' ')
			if a.Namespace != "" && !strings.Contains(a.Key, ":") {
				b.WriteString(a.Namespace)
				b.WriteByte(':')
			}
			b.WriteString(a.Key)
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
