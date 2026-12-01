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

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	doc, err := worddoc.OpenODT(filePath)
	meta := &ebookparse.BookMetadata{
		Title: ebookparse.TitleFromPath(filePath),
	}
	if err == nil && doc != nil {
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
		if err == nil && doc != nil {
			merged.CoverData = doc.RenderCoverSVGWithMeta(format, merged.Title, merged.Author)
		} else {
			merged.CoverData = worddoc.RenderFallbackCoverSVG(format, merged.Title, merged.Author)
		}
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged, nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return []ebookparse.ChapterData{{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "content.xml",
			Index:       0,
		}}, nil
	}

	title := ebookparse.TitleFromPath(filePath)
	if strings.TrimSpace(doc.Metadata.Title) != "" {
		title = strings.TrimSpace(doc.Metadata.Title)
	}

	sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
	if len(sections) <= 1 {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: "content.xml",
			Index:       0,
		}}, nil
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
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	meta, err := p.ParseMetadata(filePath)
	if err != nil {
		return nil, err
	}
	doc, err := worddoc.OpenODT(filePath)
	if err != nil {
		return nil, err
	}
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
