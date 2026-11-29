package pdf

import (
	"fmt"
	"os"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	meta := &ebookparse.BookMetadata{
		Title: ebookparse.TitleFromPath(filePath),
	}

	assets, err := readPDFImageAssets(filePath)
	if err == nil {
		for _, asset := range assets {
			if ebookparse.IsBlankImage(asset.Data) || !ebookparse.IsSuitablePDFCover(asset.Data) {
				continue
			}
			meta.CoverData = asset.Data
			if strings.HasSuffix(asset.Name, ".png") {
				meta.CoverType = "image/png"
			} else {
				meta.CoverType = "image/jpeg"
			}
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
	return []ebookparse.ChapterData{{
		Title:       ebookparse.TitleFromPath(filePath),
		ContentPath: ebookparse.RawFileContentPath,
		Index:       0,
	}}, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	meta, err := p.ParseMetadata(filePath)
	if err != nil {
		return nil, err
	}
	chapters, err := p.ParseSpine(filePath)
	if err != nil {
		return nil, err
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	return "", fmt.Errorf("pdf content is rendered through the raw-file reader")
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	assets, err := readPDFImageAssets(filePath)
	if err != nil {
		return nil, err
	}
	return ebookparse.FindEmbeddedImageAsset(assets, assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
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
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read pdf assets: %w", err)
	}
	return ebookparse.ExtractEmbeddedImageAssets(data), nil
}
