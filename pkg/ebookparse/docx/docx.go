package docx

import (
	"fmt"
	"io"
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
		Title:       ebookparse.TitleFromPath(filePath),
		Author:      doc.Metadata.Author,
		Description: doc.Metadata.Description,
		Language:    doc.Metadata.Language,
		Date:        doc.Metadata.Created,
		Subjects:    append([]string(nil), doc.Metadata.Keywords...),
	}
	if strings.TrimSpace(doc.Metadata.Title) != "" {
		meta.Title = strings.TrimSpace(doc.Metadata.Title)
	}
	if len(meta.Subjects) == 0 && strings.TrimSpace(doc.Metadata.Subject) != "" {
		meta.Subjects = []string{strings.TrimSpace(doc.Metadata.Subject)}
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = doc.RenderCoverSVGWithMeta(ebookparse.FormatFromPath(filePath), merged.Title, merged.Author)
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
			ContentPath: "word/document.xml",
			Index:       0,
		}}, nil
	}

	sections := doc.ExtractSections(worddoc.RenderOptions{
		IncludeFootnotes: true,
	})
	if len(sections) <= 1 {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: "word/document.xml",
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
			ContentPath: fmt.Sprintf("docx-section:%d", i),
			Index:       i,
		})
	}
	return chapters, sections
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return nil, fmt.Errorf("open docx: %w", err)
	}
	return p.metadataFromDoc(filePath, doc), nil
}

func (p *Parser) ParseMetadataAndSpine(filePath string) (*ebookparse.BookMetadata, []ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open docx: %w", err)
	}
	chapters, _ := p.spineFromDoc(filePath, doc)
	return p.metadataFromDoc(filePath, doc), chapters, nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		chapters, _ := p.spineFromDoc(filePath, nil)
		return chapters, nil
	}
	chapters, _ := p.spineFromDoc(filePath, doc)
	return chapters, nil
}

func (p *Parser) ExtractPlainTextChapters(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return nil, fmt.Errorf("open docx: %w", err)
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
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return nil, fmt.Errorf("open docx: %w", err)
	}
	meta := p.metadataFromDoc(filePath, doc)
	sections := doc.ExtractSections(worddoc.RenderOptions{
		IncludeFootnotes: true,
	})

	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	if len(sections) <= 1 {
		content := doc.RenderHTML(worddoc.RenderOptions{
			StripImageDir:    "word/",
			IncludeFootnotes: true,
		})
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       meta.Title,
			Content:     content,
			ContentPath: "word/document.xml",
			Index:       0,
		})
	} else {
		for i, sec := range sections {
			secTitle := strings.TrimSpace(sec.Title)
			if secTitle == "" {
				secTitle = fmt.Sprintf("Section %d", i+1)
			}
			// Section contentPath is "docx-section:i" (dir=""), so keep "word/media/..." paths intact.
			chapters = append(chapters, ebookparse.ChapterData{
				Title:       secTitle,
				Content:     sec.HTML,
				ContentPath: fmt.Sprintf("docx-section:%d", i),
				Index:       i,
			})
		}
	}

	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return "", err
	}

	if sectionIdx, ok := strings.CutPrefix(contentPath, "docx-section:"); ok {
		n, convErr := strconv.Atoi(sectionIdx)
		sections := doc.ExtractSections(worddoc.RenderOptions{
			IncludeFootnotes: true,
		})
		if convErr != nil || n < 0 || n >= len(sections) {
			return "", fmt.Errorf("docx section %q out of range", contentPath)
		}
		return sections[n].HTML, nil
	}

	return doc.RenderHTML(worddoc.RenderOptions{
		StripImageDir:    "word/",
		IncludeFootnotes: true,
	}), nil
}

func (p *Parser) GetAssets(filePath string, assetPaths []string) (map[string][]byte, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string][]byte, len(doc.Images)*2)
	for _, img := range doc.Images {
		pSlash := strings.TrimLeft(filepath.ToSlash(img.Path), "/")
		byKey[strings.ToLower(pSlash)] = img.Data
		byKey[strings.ToLower(strings.TrimPrefix(pSlash, "word/"))] = img.Data
	}
	out := make(map[string][]byte, len(assetPaths))
	for _, ap := range assetPaths {
		clean := strings.ToLower(strings.TrimLeft(filepath.ToSlash(strings.SplitN(ap, "?", 2)[0]), "/"))
		if data, ok := byKey[clean]; ok {
			out[ap] = data
		} else if data, ok := byKey["word/"+clean]; ok {
			out[ap] = data
		}
	}
	return out, nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	doc, err := worddoc.OpenDOCX(filePath)
	if err != nil {
		return nil, err
	}
	clean := strings.TrimLeft(filepath.ToSlash(strings.SplitN(assetPath, "?", 2)[0]), "/")
	for _, img := range doc.Images {
		pSlash := strings.TrimLeft(filepath.ToSlash(img.Path), "/")
		if strings.EqualFold(pSlash, clean) ||
			strings.EqualFold(strings.TrimPrefix(pSlash, "word/"), clean) ||
			strings.EqualFold("word/"+clean, pSlash) {
			return img.Data, nil
		}
	}
	return nil, fmt.Errorf("asset not found: %s", assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	doc, err := worddoc.OpenDOCX(filePath)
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

func extractDocumentText(r io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 32<<20))
	if err != nil {
		return "", err
	}
	doc, err := worddoc.ParseDOCXBytes(raw)
	if err != nil {
		doc, err = worddoc.ParseDOCXFragment(raw)
		if err != nil {
			return "", err
		}
	}
	return doc.PlainText(), nil
}
