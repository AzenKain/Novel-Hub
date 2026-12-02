package presentation

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"novelhub/pkg/deckdoc"
	"novelhub/pkg/ebookparse"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	meta, _, err := p.ParseMetadataAndSpine(filePath)
	return meta, err
}

func (p *Parser) ParseMetadataAndSpine(filePath string) (*ebookparse.BookMetadata, []ebookparse.ChapterData, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		fallback := p.finalizeMeta(filePath, nil, &ebookparse.BookMetadata{Title: ebookparse.TitleFromPath(filePath)})
		return fallback, p.spineFromDeck(filePath, nil), nil
	}
	return p.metadataFromDeck(filePath, deck), p.spineFromDeck(filePath, deck), nil
}

func (p *Parser) metadataFromDeck(filePath string, deck *deckdoc.Deck) *ebookparse.BookMetadata {
	meta := &ebookparse.BookMetadata{Title: ebookparse.TitleFromPath(filePath)}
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
	return p.finalizeMeta(filePath, deck, meta)
}

func (p *Parser) finalizeMeta(filePath string, deck *deckdoc.Deck, meta *ebookparse.BookMetadata) *ebookparse.BookMetadata {
	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		format := ebookparse.FormatFromPath(filePath)
		if deck != nil {
			merged.CoverData = deck.RenderCoverSVGWithMeta(format, merged.Title, merged.Author)
		}
		if len(merged.CoverData) == 0 {
			merged.CoverData = deckdoc.RenderFallbackCoverSVG(format, merged.Title, merged.Author)
		}
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return p.spineFromDeck(filePath, nil), nil
	}
	return p.spineFromDeck(filePath, deck), nil
}

func (p *Parser) spineFromDeck(filePath string, deck *deckdoc.Deck) []ebookparse.ChapterData {
	if deck == nil || len(deck.Slides) == 0 {
		return []ebookparse.ChapterData{{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "slide:0",
			Index:       0,
		}}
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
	return chapters
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		meta := p.finalizeMeta(filePath, nil, &ebookparse.BookMetadata{Title: ebookparse.TitleFromPath(filePath)})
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
	meta := p.metadataFromDeck(filePath, deck)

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

func (p *Parser) ExtractPlainTextChapters(filePath string) ([]ebookparse.ChapterData, error) {
	deck, err := deckdoc.Open(filePath)
	if err != nil {
		return nil, err
	}
	chapters := p.spineFromDeck(filePath, deck)
	for i := range chapters {
		if i < len(deck.Slides) {
			chapters[i].Content = deck.RenderSlidePlainText(i, true)
		}
	}
	return chapters, nil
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
