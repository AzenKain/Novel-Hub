package htmlfile

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/localfs"
)

type Parser struct{}

var (
	metaCharsetRe = regexp.MustCompile(`(?is)<meta[^>]+charset\s*=\s*["']?\s*([a-zA-Z0-9._-]+)`)
	bodyRegex     = regexp.MustCompile(`(?is)<body\b[^>]*>(.*?)</body>`)
)

func NewParser() *Parser {
	return &Parser{}
}

func readHTMLDecoded(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := ebookparse.ReadAllLimit(f, constants.MaxArchiveAssetSize)
	if err != nil {
		return "", err
	}
	probeLen := len(data)
	if probeLen > 4096 {
		probeLen = 4096
	}
	charset := ""
	if m := metaCharsetRe.FindStringSubmatch(string(data[:probeLen])); len(m) >= 2 {
		charset = m[1]
	}
	return ebookparse.DecodeText(data, charset), nil
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	content, err := readHTMLDecoded(filePath)
	if err != nil {
		return nil, err
	}

	meta := extractHTMLMetadata(content, filePath)
	metaJSON, _ := jsonx.MarshalString(map[string]any{
		"title":       meta.Title,
		"creator":     meta.Author,
		"description": meta.Description,
		"language":    meta.Language,
		"subject":     meta.Subjects,
		"format":      "html",
	})
	meta.MetadataJSON = metaJSON

	// Try resolving local cover image from og:image or first image reference.
	images, _ := p.ListImages(filePath)
	for _, img := range images {
		if data, aerr := p.GetAsset(filePath, img); aerr == nil && len(data) > 0 {
			meta.CoverData = data
			meta.CoverType = ebookparse.NormalizeImageMIME(img, data)
			break
		}
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged, nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	meta, err := p.ParseMetadata(filePath)
	if err != nil {
		return nil, err
	}
	return []ebookparse.ChapterData{{
		Title:       meta.Title,
		ContentPath: filepath.Base(filePath),
		Index:       0,
	}}, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	meta, err := p.ParseMetadata(filePath)
	if err != nil {
		return nil, err
	}
	contentPath := filepath.Base(filePath)
	content, err := p.GetChapterContent(filePath, contentPath)
	if err != nil {
		return nil, err
	}
	return &ebookparse.BookData{
		Metadata: *meta,
		Chapters: []ebookparse.ChapterData{{
			Title:       meta.Title,
			Content:     content,
			ContentPath: contentPath,
			Index:       0,
		}},
	}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	raw, err := readHTMLDecoded(filePath)
	if err != nil {
		return "", err
	}
	return toSafeReaderHTML(raw), nil
}

func toSafeReaderHTML(raw string) string {
	inner := raw
	if m := bodyRegex.FindStringSubmatch(raw); len(m) >= 2 {
		inner = m[1]
	}
	sanitized := ebookparse.SanitizeHTMLFragment(inner)
	return `<article class="novelhub-html">` + strings.TrimSpace(sanitized) + `</article>`
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	baseDir := filepath.Dir(filePath)
	targetPath, _, _ := strings.Cut(assetPath, "?")
	targetPath, _, _ = strings.Cut(targetPath, "#")
	if unescaped, err := url.PathUnescape(targetPath); err == nil {
		targetPath = unescaped
	}
	targetPath = strings.TrimLeft(filepath.ToSlash(targetPath), "/")
	safeTarget, err := localfs.SafeJoin(baseDir, filepath.FromSlash(targetPath))
	if err != nil {
		return nil, fmt.Errorf("invalid asset path")
	}
	f, err := os.Open(safeTarget)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ebookparse.ReadAllLimit(f, constants.MaxArchiveAssetSize)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	content, err := readHTMLDecoded(filePath)
	if err != nil {
		return nil, err
	}

	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return nil, nil
	}

	var ogImage string
	seen := make(map[string]bool)
	var images []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "meta":
				var prop, val string
				for _, attr := range n.Attr {
					switch strings.ToLower(attr.Key) {
					case "property", "name":
						prop = strings.ToLower(strings.TrimSpace(attr.Val))
					case "content":
						val = strings.TrimSpace(attr.Val)
					}
				}
				if (prop == "og:image" || prop == "twitter:image") && isLocalRelativeImage(val) {
					ogImage = val
				}
			case "img":
				for _, attr := range n.Attr {
					if strings.EqualFold(attr.Key, "src") {
						src := strings.TrimSpace(attr.Val)
						if isLocalRelativeImage(src) && !seen[src] {
							seen[src] = true
							images = append(images, src)
						}
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	if ogImage != "" && !seen[ogImage] {
		images = append([]string{ogImage}, images...)
	}
	return images, nil
}

func isLocalRelativeImage(src string) bool {
	if src == "" {
		return false
	}
	lower := strings.ToLower(src)
	return !strings.HasPrefix(lower, "http://") &&
		!strings.HasPrefix(lower, "https://") &&
		!strings.HasPrefix(lower, "data:") &&
		!strings.HasPrefix(src, "//")
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func extractHTMLMetadata(content string, filePath string) *ebookparse.BookMetadata {
	meta := &ebookparse.BookMetadata{}
	doc, err := html.Parse(strings.NewReader(content))
	if err == nil {
		var bodyPreview strings.Builder
		var walk func(*html.Node, bool)
		walk = func(n *html.Node, inBody bool) {
			if n.Type == html.ElementNode {
				switch strings.ToLower(n.Data) {
				case "html":
					for _, attr := range n.Attr {
						if strings.EqualFold(attr.Key, "lang") || strings.EqualFold(attr.Key, "xml:lang") {
							if meta.Language == "" {
								meta.Language = strings.TrimSpace(attr.Val)
							}
						}
					}
				case "title":
					if meta.Title == "" && n.FirstChild != nil {
						meta.Title = ebookparse.CleanChapterTitle(n.FirstChild.Data)
					}
				case "h1":
					if meta.Title == "" {
						if txt := nodePlainText(n); txt != "" {
							meta.Title = ebookparse.CleanChapterTitle(txt)
						}
					}
				case "meta":
					var name, contentVal string
					for _, attr := range n.Attr {
						switch strings.ToLower(attr.Key) {
						case "name", "property":
							name = strings.ToLower(strings.TrimSpace(attr.Val))
						case "content":
							contentVal = strings.TrimSpace(attr.Val)
						}
					}
					switch name {
					case "author", "dc.creator", "article:author":
						if meta.Author == "" && contentVal != "" {
							meta.Author = ebookparse.CleanChapterTitle(contentVal)
						}
					case "description", "og:description", "dc.description":
						if meta.Description == "" && contentVal != "" {
							meta.Description = ebookparse.CleanChapterTitle(contentVal)
						}
					case "publisher", "dc.publisher":
						if meta.Publisher == "" && contentVal != "" {
							meta.Publisher = ebookparse.CleanChapterTitle(contentVal)
						}
					case "keywords":
						if len(meta.Subjects) == 0 && contentVal != "" {
							for _, part := range strings.Split(contentVal, ",") {
								if s := ebookparse.CleanChapterTitle(part); s != "" {
									meta.Subjects = append(meta.Subjects, s)
								}
							}
						}
					}
				case "body":
					inBody = true
				case "script", "style":
					return
				}
			} else if inBody && n.Type == html.TextNode && bodyPreview.Len() < 1024 {
				bodyPreview.WriteString(" ")
				bodyPreview.WriteString(n.Data)
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, inBody)
			}
		}
		walk(doc, false)
		if meta.Description == "" {
			meta.Description = ebookparse.TruncateRunes(bodyPreview.String(), 220, "...")
		}
	}

	if strings.TrimSpace(meta.Title) == "" {
		meta.Title = ebookparse.TitleFromPath(filePath)
	}
	return meta
}

func nodePlainText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var out strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			out.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out.String()
}
