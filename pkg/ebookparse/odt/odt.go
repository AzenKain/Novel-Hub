package odt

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
		Title: ebookparse.TitleFromPath(filePath),
	}
	if doc != nil {
		if strings.TrimSpace(doc.Metadata.Title) != "" {
			meta.Title = strings.TrimSpace(doc.Metadata.Title)
		}
		meta.Author = strings.TrimSpace(doc.Metadata.Author)
		meta.Description = strings.TrimSpace(doc.Metadata.Description)
		meta.Language = strings.TrimSpace(doc.Metadata.Language)
		meta.Date = strings.TrimSpace(doc.Metadata.Created)
		if meta.Date == "" {
			meta.Date = strings.TrimSpace(doc.Metadata.Modified)
		}
		meta.Subjects = append([]string(nil), doc.Metadata.Keywords...)
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		format := ebookparse.FormatFromPath(filePath)
		if format == "" {
			format = "odt"
		}
		if doc != nil {
			merged.CoverData = doc.RenderCoverSVGWithMeta(format, merged.Title, merged.Author)
		} else {
			merged.CoverData = worddoc.RenderFallbackCoverSVG(format, merged.Title, merged.Author)
		}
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
			ContentPath: "content.xml",
			Index:       0,
		}}, nil
	}

	sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
	if len(sections) <= 1 {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: "content.xml",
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
			ContentPath: fmt.Sprintf("odt-section:%d", i),
			Index:       i,
		})
	}
	return chapters, sections
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		doc = nil
	}
	return p.metadataFromDoc(filePath, doc), nil
}

func (p *Parser) ParseMetadataAndSpine(filePath string) (*ebookparse.BookMetadata, []ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		doc = nil
	}
	chapters, _ := p.spineFromDoc(filePath, doc)
	return p.metadataFromDoc(filePath, doc), chapters, nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		doc = nil
	}
	chapters, _ := p.spineFromDoc(filePath, doc)
	return chapters, nil
}

func (p *Parser) ExtractPlainTextChapters(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return nil, err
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
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return nil, err
	}
	meta := p.metadataFromDoc(filePath, doc)
	sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	if len(sections) <= 1 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       meta.Title,
			Content:     doc.RenderHTML(worddoc.RenderOptions{IncludeFootnotes: true}),
			ContentPath: "content.xml",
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
				ContentPath: fmt.Sprintf("odt-section:%d", i),
				Index:       i,
			})
		}
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return "", err
	}
	if sectionIdx, ok := strings.CutPrefix(contentPath, "odt-section:"); ok {
		n, convErr := strconv.Atoi(sectionIdx)
		sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
		if convErr != nil || n < 0 || n >= len(sections) {
			return "", fmt.Errorf("odt section %q out of range", contentPath)
		}
		return sections[n].HTML, nil
	}
	return doc.RenderHTML(worddoc.RenderOptions{IncludeFootnotes: true}), nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	assetPath = strings.TrimLeft(filepath.ToSlash(strings.SplitN(assetPath, "?", 2)[0]), "/")
	if assetPath == "" || !filepath.IsLocal(assetPath) {
		return nil, fmt.Errorf("invalid odt asset path")
	}
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return nil, err
	}
	for _, img := range doc.Images {
		if strings.EqualFold(strings.TrimLeft(filepath.ToSlash(img.Path), "/"), assetPath) {
			return img.Data, nil
		}
	}
	return nil, fmt.Errorf("odt asset %q not found", assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return nil, err
	}
	images := make([]string, 0, len(doc.Images))
	for _, img := range doc.Images {
		images = append(images, img.Path)
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}
