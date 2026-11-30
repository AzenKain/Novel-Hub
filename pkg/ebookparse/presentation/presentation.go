package presentation

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"novelhub/pkg/deckdoc"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	meta := &ebookparse.BookMetadata{Title: ebookparse.TitleFromPath(filePath)}
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return p.finalizeMeta(filePath, meta), nil
	}

	if t := strings.TrimSpace(deck.Metadata.Title); t != "" {
		meta.Title = t
	} else if len(deck.Slides) > 0 && strings.TrimSpace(deck.Slides[0].Title) != "" {
		meta.Title = strings.TrimSpace(deck.Slides[0].Title)
	}
	if a := strings.TrimSpace(deck.Metadata.Author); a != "" {
		meta.Author = a
	}
	if d := strings.TrimSpace(deck.Metadata.Description); d != "" {
		meta.Description = d
	}

	// Prefer package thumbnail if present, else first raster slide image, else SVG preview of Slide 1
	if thumb, ok := deck.FindAsset("Thumbnails/thumbnail.png"); ok && len(thumb.Data) > 0 {
		meta.CoverData = thumb.Data
		meta.CoverType = thumb.MediaType
	} else {
		for _, a := range deck.Assets {
			if deckdoc.ClassifyMediaExt(a.Path) == "image" && len(a.Data) > 0 {
				meta.CoverData = a.Data
				meta.CoverType = a.MediaType
				break
			}
		}
	}
	if len(meta.CoverData) == 0 && len(deck.Slides) > 0 {
		if svg := deck.RenderCoverSVG(); len(svg) > 0 {
			meta.CoverData = svg
			meta.CoverType = "image/svg+xml"
		}
	}

	return p.finalizeMeta(filePath, meta), nil
}

func (p *Parser) finalizeMeta(filePath string, meta *ebookparse.BookMetadata) *ebookparse.BookMetadata {
	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return []ebookparse.ChapterData{{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "slide:0",
			Index:       0,
		}}, nil
	}
	if len(deck.Slides) == 0 {
		return []ebookparse.ChapterData{{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "slide:0",
			Index:       0,
		}}, nil
	}

	chapters := make([]ebookparse.ChapterData, 0, len(deck.Slides))
	for i, sl := range deck.Slides {
		title := fmt.Sprintf("Slide %d", i+1)
		if t := strings.TrimSpace(sl.Title); t != "" {
			title = fmt.Sprintf("Slide %d: %s", i+1, t)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: fmt.Sprintf("slide:%d", i),
			Index:       i,
		})
	}
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	meta, err := p.ParseMetadata(filePath)
	if err != nil {
		return nil, err
	}
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       ebookparse.TitleFromPath(filePath),
				ContentPath: "slide:0",
				Content:     "<article class=\"deckdoc-slide\"><p>Unable to parse presentation.</p></article>",
				Index:       0,
			}},
		}, nil
	}

	chapters := make([]ebookparse.ChapterData, 0, len(deck.Slides))
	for i, sl := range deck.Slides {
		title := fmt.Sprintf("Slide %d", i+1)
		if t := strings.TrimSpace(sl.Title); t != "" {
			title = fmt.Sprintf("Slide %d: %s", i+1, t)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: fmt.Sprintf("slide:%d", i),
			Content:     deck.RenderSlideHTML(i, deckdoc.RenderOptions{IncludeNotes: true}),
			Index:       i,
		})
	}
	if len(chapters) == 0 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "slide:0",
			Content:     "<article class=\"deckdoc-slide\"><p>No slides found.</p></article>",
			Index:       0,
		})
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return "", err
	}
	idx := parseSlideContentIndex(contentPath)
	if idx < 0 || idx >= len(deck.Slides) {
		idx = 0
	}
	return deck.RenderSlideHTML(idx, deckdoc.RenderOptions{IncludeNotes: true}), nil
}

func parseSlideContentIndex(contentPath string) int {
	if strings.HasPrefix(contentPath, "slide:") {
		if n, err := strconv.Atoi(strings.TrimPrefix(contentPath, "slide:")); err == nil {
			return n
		}
	}
	// Legacy paths such as "ppt/slides/slide2.xml" or "slide:2" -> 0-based index
	base := filepath.Base(contentPath)
	var digits strings.Builder
	for _, r := range base {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() > 0 {
		if n, err := strconv.Atoi(digits.String()); err == nil && n > 0 {
			return n - 1
		}
	}
	return 0
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	assetPath = strings.TrimLeft(filepath.ToSlash(assetPath), "/")
	if assetPath == "" || !filepath.IsLocal(assetPath) {
		return nil, fmt.Errorf("invalid asset path")
	}
	return deckdoc.ReadAsset(filePath, assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return []string{}, nil
	}
	out := make([]string, 0, len(deck.Assets))
	for _, a := range deck.Assets {
		if a.Path != "" && len(a.Data) > 0 {
			out = append(out, a.Path)
		}
	}
	return out, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}
