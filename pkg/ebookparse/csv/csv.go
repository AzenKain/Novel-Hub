package csv

import (
	"fmt"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/spreadsheet"
)

// Parser parses delimited spreadsheet files (.csv, .tsv, .tab) using the pure-Go pkg/griddoc engine.
type Parser struct {
	inner *spreadsheet.Parser
}

func NewParser() *Parser {
	return &Parser{inner: spreadsheet.NewParser()}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	return p.inner.ParseMetadata(filePath)
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	return p.inner.ParseSpine(filePath)
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	return p.inner.ParseBook(filePath)
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	return p.inner.GetChapterContent(filePath, contentPath)
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	return nil, fmt.Errorf("delimited spreadsheet does not contain embedded assets")
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	return []string{}, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}
