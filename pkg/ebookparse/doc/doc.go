package doc

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/worddoc"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	doc, err := worddoc.OpenDOC(filePath)
	meta := &ebookparse.BookMetadata{
		Title: ebookparse.TitleFromPath(filePath),
	}
	if err == nil && doc != nil {
		if strings.TrimSpace(doc.Metadata.Title) != "" {
			meta.Title = strings.TrimSpace(doc.Metadata.Title)
		}
		meta.Author = strings.TrimSpace(doc.Metadata.Author)
		meta.Subjects = append([]string(nil), doc.Metadata.Keywords...)
		if strings.TrimSpace(doc.Metadata.Description) != "" {
			meta.Description = strings.TrimSpace(doc.Metadata.Description)
		} else {
			meta.Description = preview(doc.PlainText())
		}
		if len(doc.Images) > 0 {
			meta.CoverData = doc.Images[0].Data
			meta.CoverType = doc.Images[0].MediaType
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
	doc, err := worddoc.OpenDOC(filePath)
	if err != nil {
		return []ebookparse.ChapterData{{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "document",
			Index:       0,
		}}, nil
	}

	title := ebookparse.TitleFromPath(filePath)
	if strings.TrimSpace(doc.Metadata.Title) != "" {
		title = strings.TrimSpace(doc.Metadata.Title)
	}

	sections := doc.ExtractSections(worddoc.RenderOptions{
		IncludeFootnotes: true,
	})
	if len(sections) <= 1 {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: "document",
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
			ContentPath: fmt.Sprintf("doc-section:%d", i),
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
	doc, err := worddoc.OpenDOC(filePath)
	if err != nil {
		return nil, err
	}

	sections := doc.ExtractSections(worddoc.RenderOptions{
		IncludeFootnotes: true,
	})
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
				ContentPath: fmt.Sprintf("doc-section:%d", i),
				Index:       i,
			})
		}
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	doc, err := worddoc.OpenDOC(filePath)
	if err != nil {
		return "", err
	}
	if sectionIdx, ok := strings.CutPrefix(contentPath, "doc-section:"); ok {
		n, convErr := strconv.Atoi(sectionIdx)
		sections := doc.ExtractSections(worddoc.RenderOptions{IncludeFootnotes: true})
		if convErr != nil || n < 0 || n >= len(sections) {
			return "", fmt.Errorf("doc section %q out of range", contentPath)
		}
		return sections[n].HTML, nil
	}
	return doc.RenderHTML(worddoc.RenderOptions{IncludeFootnotes: true}), nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	doc, err := worddoc.OpenDOC(filePath)
	if err != nil {
		return nil, err
	}
	clean := strings.TrimLeft(filepath.ToSlash(strings.SplitN(assetPath, "?", 2)[0]), "/")
	assets := make([]ebookparse.EmbeddedImageAsset, 0, len(doc.Images))
	for _, img := range doc.Images {
		assets = append(assets, ebookparse.EmbeddedImageAsset{
			Name: img.Path,
			Data: img.Data,
		})
	}
	return ebookparse.FindEmbeddedImageAsset(assets, clean)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	doc, err := worddoc.OpenDOC(filePath)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(doc.Images))
	for _, img := range doc.Images {
		out = append(out, img.Path)
	}
	return out, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func preview(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 500 {
		return strings.TrimSpace(text[:500]) + "..."
	}
	return text
}
