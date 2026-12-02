package rtf

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/worddoc"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) metadataFromDoc(filePath string, doc *worddoc.Document) *ebookparse.BookMetadata {
	meta := &ebookparse.BookMetadata{
		Title:    ebookparse.TitleFromPath(filePath),
		Author:   strings.TrimSpace(doc.Metadata.Author),
		Subjects: append([]string(nil), doc.Metadata.Keywords...),
	}
	if strings.TrimSpace(doc.Metadata.Title) != "" {
		meta.Title = strings.TrimSpace(doc.Metadata.Title)
	}
	if strings.TrimSpace(doc.Metadata.Description) != "" {
		meta.Description = strings.TrimSpace(doc.Metadata.Description)
	} else {
		meta.Description = preview(doc.PlainText())
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = doc.RenderCoverSVGWithMeta("rtf", merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) spineFromDoc(filePath string, doc *worddoc.Document) ([]ebookparse.ChapterData, []worddoc.Section) {
	title := ebookparse.TitleFromPath(filePath)
	if doc != nil && strings.TrimSpace(doc.Metadata.Title) != "" {
		title = strings.TrimSpace(doc.Metadata.Title)
	}
	if doc == nil {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: "document",
			Index:       0,
		}}, nil
	}

	sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
	if len(sections) <= 1 {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: "document",
			Index:       0,
		}}, sections
	}

	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for i, sec := range sections {
		secTitle := strings.TrimSpace(sec.Title)
		if secTitle == "" {
			secTitle = fmt.Sprintf("Section %d", i+1)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       secTitle,
			ContentPath: fmt.Sprintf("rtf-section:%d", i),
			Index:       i,
		})
	}
	return chapters, sections
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return nil, fmt.Errorf("read rtf metadata: %w", err)
	}
	return p.metadataFromDoc(filePath, doc), nil
}

func (p *Parser) ParseMetadataAndSpine(filePath string) (*ebookparse.BookMetadata, []ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("read rtf metadata: %w", err)
	}
	chapters, _ := p.spineFromDoc(filePath, doc)
	return p.metadataFromDoc(filePath, doc), chapters, nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		chapters, _ := p.spineFromDoc(filePath, nil)
		return chapters, nil
	}
	chapters, _ := p.spineFromDoc(filePath, doc)
	return chapters, nil
}

func (p *Parser) ExtractPlainTextChapters(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return nil, fmt.Errorf("read rtf content: %w", err)
	}
	chapters, sections := p.spineFromDoc(filePath, doc)
	if len(sections) <= 1 {
		if len(sections) == 1 && strings.TrimSpace(sections[0].PlainText) != "" {
			chapters[0].Content = sections[0].PlainText
		} else {
			chapters[0].Content = doc.PlainText()
		}
		return chapters, nil
	}
	for i := range chapters {
		if i < len(sections) {
			chapters[i].Content = sections[i].PlainText
		}
	}
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return nil, fmt.Errorf("read rtf metadata: %w", err)
	}
	meta := p.metadataFromDoc(filePath, doc)
	sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	if len(sections) <= 1 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       meta.Title,
			Content:     doc.RenderHTML(worddoc.RenderOptions{IncludeFootnotes: true}),
			ContentPath: "document",
			Index:       0,
		})
	} else {
		for i, sec := range sections {
			secTitle := strings.TrimSpace(sec.Title)
			if secTitle == "" {
				secTitle = fmt.Sprintf("Section %d", i+1)
			}
			chapters = append(chapters, ebookparse.ChapterData{
				Title:       secTitle,
				Content:     sec.HTML,
				ContentPath: fmt.Sprintf("rtf-section:%d", i),
				Index:       i,
			})
		}
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return "", fmt.Errorf("read rtf content: %w", err)
	}
	if sectionIdx, ok := strings.CutPrefix(contentPath, "rtf-section:"); ok {
		n, convErr := strconv.Atoi(sectionIdx)
		sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
		if convErr != nil || n < 0 || n >= len(sections) {
			return "", fmt.Errorf("rtf section %q out of range", contentPath)
		}
		return sections[n].HTML, nil
	}
	return doc.RenderHTML(worddoc.RenderOptions{IncludeFootnotes: true}), nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return nil, err
	}
	assetPath = strings.TrimLeft(strings.SplitN(assetPath, "?", 2)[0], "/")
	normalized := strings.TrimSuffix(assetPath, filepath.Ext(assetPath))
	for _, img := range doc.Images {
		if img.Path == assetPath || strings.TrimSuffix(img.Path, filepath.Ext(img.Path)) == normalized {
			return img.Data, nil
		}
	}
	return nil, fmt.Errorf("rtf asset %q not found", assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	doc, err := worddoc.OpenRTF(filePath)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(doc.Images))
	for _, img := range doc.Images {
		names = append(names, img.Path)
	}
	return names, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func preview(text string) string {
	return ebookparse.TruncateRunes(text, 500, "...")
}
