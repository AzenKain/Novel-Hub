package spreadsheet

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/griddoc"
)

// Parser parses spreadsheets (.xlsx, .xlsm, .xltx, .xltm, .xlsb, .xls, .xlt, .ods, .ots, .fods, .slk, .sylk, .csv, .tsv, .tab)
// via the pure-Go pkg/griddoc engine.
type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	meta, _, err := p.ParseMetadataAndSpine(filePath)
	return meta, err
}

func (p *Parser) ParseMetadataAndSpine(filePath string) (*ebookparse.BookMetadata, []ebookparse.ChapterData, error) {
	wb, err := griddoc.Open(filePath)
	if err != nil {
		fallback := p.finalizeMeta(filePath, nil, &ebookparse.BookMetadata{
			Title: ebookparse.TitleFromPath(filePath),
		})
		return fallback, p.spineFromWorkbook(filePath, nil), nil
	}
	return p.metadataFromWorkbook(filePath, wb), p.spineFromWorkbook(filePath, wb), nil
}

func (p *Parser) metadataFromWorkbook(filePath string, wb *griddoc.Workbook) *ebookparse.BookMetadata {
	meta := &ebookparse.BookMetadata{
		Title: ebookparse.TitleFromPath(filePath),
	}
	if t := strings.TrimSpace(wb.Title); t != "" {
		meta.Title = t
	}
	if a := strings.TrimSpace(wb.Author); a != "" {
		meta.Author = a
	}
	if d := strings.TrimSpace(wb.Description); d != "" {
		meta.Description = d
	} else {
		meta.Description = fmt.Sprintf("Spreadsheet (%s, %d sheet(s))", strings.ToUpper(wb.Format), len(wb.Sheets))
	}
	return p.finalizeMeta(filePath, wb, meta)
}

func (p *Parser) finalizeMeta(filePath string, wb *griddoc.Workbook, meta *ebookparse.BookMetadata) *ebookparse.BookMetadata {
	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		if wb != nil {
			merged.CoverData = wb.RenderCoverSVGWithTitle(merged.Title)
		}
		if len(merged.CoverData) == 0 {
			merged.CoverData = griddoc.RenderFallbackCoverSVG(ebookparse.FormatFromPath(filePath), merged.Title)
		}
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	wb, err := griddoc.Open(filePath)
	if err != nil {
		return p.spineFromWorkbook(filePath, nil), nil
	}
	return p.spineFromWorkbook(filePath, wb), nil
}

func (p *Parser) spineFromWorkbook(filePath string, wb *griddoc.Workbook) []ebookparse.ChapterData {
	if wb == nil || len(wb.Sheets) == 0 {
		return []ebookparse.ChapterData{{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "sheet:0",
			Index:       0,
		}}
	}

	chapters := make([]ebookparse.ChapterData, 0, len(wb.Sheets))
	for i, sh := range wb.Sheets {
		title := strings.TrimSpace(sh.Name)
		if title == "" {
			title = fmt.Sprintf("Sheet %d", i+1)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: fmt.Sprintf("sheet:%d", i),
			Index:       i,
		})
	}
	return chapters
}

func (p *Parser) ExtractPlainTextChapters(filePath string) ([]ebookparse.ChapterData, error) {
	wb, err := griddoc.Open(filePath)
	if err != nil {
		return nil, err
	}
	chapters := p.spineFromWorkbook(filePath, wb)
	for i := range chapters {
		if i < len(wb.Sheets) {
			chapters[i].Content = wb.RenderSheetPlainText(i, 500)
		}
	}
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	wb, err := griddoc.Open(filePath)
	if err != nil {
		meta := p.finalizeMeta(filePath, nil, &ebookparse.BookMetadata{
			Title: ebookparse.TitleFromPath(filePath),
		})
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       ebookparse.TitleFromPath(filePath),
				ContentPath: "sheet:0",
				Content:     `<article class="griddoc-sheet"><p>Unable to parse spreadsheet.</p></article>`,
				Index:       0,
			}},
		}, nil
	}
	meta := p.metadataFromWorkbook(filePath, wb)

	chapters := make([]ebookparse.ChapterData, 0, len(wb.Sheets))
	for i, sh := range wb.Sheets {
		title := strings.TrimSpace(sh.Name)
		if title == "" {
			title = fmt.Sprintf("Sheet %d", i+1)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: fmt.Sprintf("sheet:%d", i),
			Content:     wb.RenderSheetHTML(i, 500),
			Index:       i,
		})
	}
	if len(chapters) == 0 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "sheet:0",
			Content:     `<article class="griddoc-sheet"><p>(Empty workbook)</p></article>`,
			Index:       0,
		})
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	wb, err := griddoc.Open(filePath)
	if err != nil {
		return "", err
	}
	idx := parseSheetIndex(contentPath)
	if idx < 0 || idx >= len(wb.Sheets) {
		idx = 0
	}
	return wb.RenderSheetHTML(idx, 500), nil
}

func parseSheetIndex(contentPath string) int {
	if strings.HasPrefix(contentPath, "sheet:") {
		if n, err := strconv.Atoi(strings.TrimPrefix(contentPath, "sheet:")); err == nil {
			return n
		}
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(contentPath, "sheet")); err == nil && n > 0 {
		return n - 1
	}
	return 0
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	assetPath = strings.TrimLeft(filepath.ToSlash(assetPath), "/")
	if assetPath == "" || !filepath.IsLocal(assetPath) {
		return nil, fmt.Errorf("invalid asset path")
	}
	return griddoc.ReadAsset(filePath, assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	wb, err := griddoc.Open(filePath)
	if err != nil {
		return []string{}, nil
	}
	out := make([]string, 0, len(wb.Assets))
	for k, data := range wb.Assets {
		if k != "" && len(data) > 0 {
			out = append(out, k)
		}
	}
	return out, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}
