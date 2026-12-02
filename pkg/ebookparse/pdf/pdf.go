package pdf

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/pdfdoc"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func metadataFromDoc(filePath string, doc *pdfdoc.Document) *ebookparse.BookMetadata {
	meta := &ebookparse.BookMetadata{
		Title: ebookparse.TitleFromPath(filePath),
	}
	if doc == nil {
		return meta
	}
	pdfMeta := doc.Metadata()
	if pdfMeta.Title != "" {
		meta.Title = pdfMeta.Title
	}
	if pdfMeta.Author != "" {
		meta.Author = pdfMeta.Author
	}
	if pdfMeta.Description != "" {
		meta.Description = pdfMeta.Description
	} else if pdfMeta.Subject != "" {
		meta.Description = pdfMeta.Subject
	}
	if pdfMeta.Publisher != "" {
		meta.Publisher = pdfMeta.Publisher
	}
	if pdfMeta.Language != "" {
		meta.Language = pdfMeta.Language
	}
	if pdfMeta.CreationDate != "" {
		meta.Date = pdfMeta.CreationDate
	}
	if len(pdfMeta.Keywords) > 0 {
		meta.Subjects = pdfMeta.Keywords
	}

	firstPageTextLen := doc.FirstPageTextLength()
	if cover, ok := doc.ExtractCoverImage(1, func(im pdfdoc.ExtractedImage) bool {
		if ebookparse.IsBlankImage(im.Data) || !ebookparse.IsSuitablePDFCover(im.Data) {
			return false
		}
		// Heavy body text + small embedded image on Page 1 indicates an inline logo/headshot rather than a book cover.
		if firstPageTextLen > 500 && (im.Width < 350 || im.Height < 450) {
			return false
		}
		return true
	}); ok && cover != nil {
		meta.CoverData = cover.Data
		meta.CoverType = cover.MIMEType
	}
	return meta
}

func finalizeMetadata(filePath string, doc *pdfdoc.Document, meta *ebookparse.BookMetadata) *ebookparse.BookMetadata {
	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		if doc != nil {
			merged.CoverData = doc.RenderCoverSVG(merged.Title, merged.Author)
		} else {
			merged.CoverData = pdfdoc.RenderFallbackCoverSVG(merged.Title, merged.Author)
		}
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	doc, _ := pdfdoc.OpenFile(filePath)
	return finalizeMetadata(filePath, doc, metadataFromDoc(filePath, doc)), nil
}

func (p *Parser) ParseMetadataAndSpine(filePath string) (*ebookparse.BookMetadata, []ebookparse.ChapterData, error) {
	doc, _ := pdfdoc.OpenFile(filePath)
	meta := finalizeMetadata(filePath, doc, metadataFromDoc(filePath, doc))
	title := ebookparse.TitleFromPath(filePath)
	if doc != nil {
		if m := doc.Metadata(); m.Title != "" {
			title = m.Title
		}
	}
	return meta, []ebookparse.ChapterData{{
		Title:       title,
		ContentPath: ebookparse.RawFileContentPath,
		Index:       0,
	}}, nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	title := ebookparse.TitleFromPath(filePath)
	if doc, err := pdfdoc.OpenFile(filePath); err == nil {
		if m := doc.Metadata(); m.Title != "" {
			title = m.Title
		}
	}
	return []ebookparse.ChapterData{{
		Title:       title,
		ContentPath: ebookparse.RawFileContentPath,
		Index:       0,
	}}, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	doc, openErr := pdfdoc.OpenFile(filePath)
	meta := finalizeMetadata(filePath, doc, metadataFromDoc(filePath, doc))
	if openErr != nil || doc == nil {
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				ContentPath: ebookparse.RawFileContentPath,
				Index:       0,
			}},
		}, nil
	}

	sections, secErr := doc.ExtractSections()
	if secErr != nil || len(sections) == 0 {
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				ContentPath: ebookparse.RawFileContentPath,
				Index:       0,
			}},
		}, nil
	}

	chapters := make([]ebookparse.ChapterData, len(sections))
	for i, sec := range sections {
		chapters[i] = ebookparse.ChapterData{
			Title:       sec.Title,
			Content:     sec.HTML,
			ContentPath: fmt.Sprintf("section:%d", i),
			Index:       i,
		}
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) ExtractPlainTextChapters(filePath string) ([]ebookparse.ChapterData, error) {
	doc, err := pdfdoc.OpenFile(filePath)
	if err != nil {
		return nil, err
	}
	sections, err := doc.ExtractPlainTextSections()
	if err != nil {
		return nil, err
	}
	out := make([]ebookparse.ChapterData, 0, len(sections))
	for i, sec := range sections {
		if strings.TrimSpace(sec.PlainText) == "" {
			continue
		}
		out = append(out, ebookparse.ChapterData{
			Title:       sec.Title,
			Content:     sec.PlainText,
			ContentPath: fmt.Sprintf("section:%d", i),
			Index:       i,
		})
	}
	return out, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	if contentPath == "" || contentPath == ebookparse.RawFileContentPath {
		return "", fmt.Errorf("pdf content is rendered through the raw-file reader")
	}

	doc, err := pdfdoc.OpenFile(filePath)
	if err != nil {
		return "", err
	}

	if strings.HasPrefix(contentPath, "section:") {
		idx, parseErr := strconv.Atoi(strings.TrimPrefix(contentPath, "section:"))
		if parseErr != nil || idx < 0 {
			return "", fmt.Errorf("invalid pdf section path %q", contentPath)
		}
		sections, err := doc.ExtractSections()
		if err != nil {
			return "", err
		}
		if idx >= len(sections) {
			return "", fmt.Errorf("pdf section %d out of range", idx)
		}
		return sections[idx].HTML, nil
	}

	if strings.HasPrefix(contentPath, "page:") {
		idx, parseErr := strconv.Atoi(strings.TrimPrefix(contentPath, "page:"))
		if parseErr != nil || idx < 0 {
			return "", fmt.Errorf("invalid pdf page path %q", contentPath)
		}
		pages, err := doc.ExtractPagesText()
		if err != nil {
			return "", err
		}
		if idx >= len(pages) {
			return "", fmt.Errorf("pdf page %d out of range", idx)
		}
		return ebookparse.PlainTextToHTML(pages[idx]), nil
	}

	return "", fmt.Errorf("pdf content is rendered through the raw-file reader")
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	if doc, err := pdfdoc.OpenFile(filePath); err == nil {
		if imgs, imgErr := doc.ExtractImages(); imgErr == nil && len(imgs) > 0 {
			normTarget := strings.TrimPrefix(strings.ReplaceAll(assetPath, "\\", "/"), "/")
			for _, im := range imgs {
				if im.Filename == normTarget || strings.HasSuffix(im.Filename, "/"+normTarget) {
					return im.Data, nil
				}
			}
		}
	}
	assets, err := readPDFImageAssets(filePath)
	if err != nil {
		return nil, err
	}
	return ebookparse.FindEmbeddedImageAsset(assets, assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	if doc, err := pdfdoc.OpenFile(filePath); err == nil {
		if imgs, imgErr := doc.ExtractImages(); imgErr == nil && len(imgs) > 0 {
			names := make([]string, len(imgs))
			for i, im := range imgs {
				names[i] = im.Filename
			}
			return names, nil
		}
	}
	assets, err := readPDFImageAssets(filePath)
	if err != nil {
		return nil, err
	}
	return ebookparse.EmbeddedImageNames(assets), nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func readPDFImageAssets(filePath string) ([]ebookparse.EmbeddedImageAsset, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("stat pdf assets: %w", err)
	}
	maxBytes := pdfdoc.DefaultLimits().MaxInputBytes
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("%w: file size %d > %d", pdfdoc.ErrInputLimit, info.Size(), maxBytes)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read pdf assets: %w", err)
	}
	return ebookparse.ExtractEmbeddedImageAssets(data), nil
}
