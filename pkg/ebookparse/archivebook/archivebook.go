package archivebook

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/csv"
	"novelhub/pkg/ebookparse/doc"
	"novelhub/pkg/ebookparse/docx"
	"novelhub/pkg/ebookparse/epub"
	"novelhub/pkg/ebookparse/fb2"
	"novelhub/pkg/ebookparse/htmlfile"
	"novelhub/pkg/ebookparse/odt"
	"novelhub/pkg/ebookparse/pdf"
	"novelhub/pkg/ebookparse/plain"
	"novelhub/pkg/ebookparse/presentation"
	"novelhub/pkg/ebookparse/rtf"
	"novelhub/pkg/ebookparse/spreadsheet"
	"novelhub/pkg/constants"
)

type Parser struct {
	format string
}

type entryData struct {
	name   string
	format string
	data   []byte
}

func NewParser(format string) *Parser {
	return &Parser{format: ebookparse.NormalizeFormat(format)}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	entry, err := readPrimaryEntry(filePath)
	if err != nil {
		return nil, err
	}
	meta, err := withEntryParser(entry, func(parser ebookparse.Parser, path string) (*ebookparse.BookMetadata, error) {
		return parser.ParseMetadata(path)
	})
	if err != nil {
		return nil, err
	}
	if meta.Title == "" || strings.HasPrefix(meta.Title, "novelhub-archive-") {
		meta.Title = ebookparse.TitleFromPath(entry.name)
	}
	return ebookparse.MergeMetadataSidecar(filePath, meta), nil
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	entry, err := readPrimaryEntry(filePath)
	if err != nil {
		return nil, err
	}
	meta, _ := p.ParseMetadata(filePath)
	title := ebookparse.TitleFromPath(entry.name)
	if meta != nil && meta.Title != "" {
		title = meta.Title
	}
	chapters, err := withEntryParser(entry, func(parser ebookparse.Parser, path string) ([]ebookparse.ChapterData, error) {
		return parser.ParseSpine(path)
	})
	if err != nil || len(chapters) == 0 {
		return []ebookparse.ChapterData{{
			Title:       title,
			ContentPath: entry.name,
			Index:       0,
		}}, nil
	}
	for index := range chapters {
		chapters[index].ContentPath = entry.name + "/" + strings.TrimLeft(filepath.ToSlash(chapters[index].ContentPath), "/")
		chapters[index].Index = index
	}
	return chapters, nil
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
	for i := range chapters {
		content, err := p.GetChapterContent(filePath, chapters[i].ContentPath)
		if err == nil {
			chapters[i].Content = content
		}
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	entry, err := readPrimaryEntry(filePath)
	if err != nil {
		return "", err
	}
	innerContentPath := ""
	if strings.HasPrefix(filepath.ToSlash(contentPath), entry.name+"/") {
		innerContentPath = strings.TrimPrefix(filepath.ToSlash(contentPath), entry.name+"/")
	}
	return withEntryParser(entry, func(parser ebookparse.Parser, path string) (string, error) {
		if innerContentPath != "" {
			return parser.GetChapterContent(path, innerContentPath)
		}
		book, err := parser.ParseBook(path)
		if err != nil {
			return "", err
		}
		if len(book.Chapters) == 0 {
			return `<article><p>No readable text was found in this archive.</p></article>`, nil
		}
		var out strings.Builder
		out.WriteString("<article>")
		for _, chapter := range book.Chapters {
			content := chapter.Content
			if content == "" {
				content, _ = parser.GetChapterContent(path, chapter.ContentPath)
			}
			content = strings.TrimSpace(content)
			content = strings.TrimPrefix(content, "<article>")
			content = strings.TrimSuffix(content, "</article>")
			out.WriteString(content)
		}
		out.WriteString("</article>")
		return out.String(), nil
	})
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	assetPath = strings.TrimLeft(filepath.ToSlash(assetPath), "/")
	if assetPath == "" || !filepath.IsLocal(assetPath) {
		return nil, fmt.Errorf("invalid archive asset path")
	}
	if data, err := readNamedEntry(filePath, assetPath); err == nil {
		return data, nil
	}
	entry, err := readPrimaryEntry(filePath)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(assetPath, entry.name+"/") {
		assetPath = strings.TrimPrefix(assetPath, entry.name+"/")
	}
	return withEntryParser(entry, func(parser ebookparse.Parser, path string) ([]byte, error) {
		return parser.GetAsset(path, assetPath)
	})
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer reader.Close()
	var images []string
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(file.Name)
		if isImage(name) {
			images = append(images, name)
		}
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

// ReadPrimaryEntryBytes extracts the primary readable document entry from a ZIP archive.
func ReadPrimaryEntryBytes(filePath string) (name string, format string, data []byte, err error) {
	entry, err := readPrimaryEntry(filePath)
	if err != nil {
		return "", "", nil, err
	}
	return entry.name, entry.format, entry.data, nil
}

var readableArchiveFormats = []string{
	"fb2", "epub", "kepub.epub", "pdf", "html", "htm", "md", "markdown", "txt", "rtf",
	"doc", "docx", "docm", "dotx", "dotm", "odt", "ott", "fodt",
	"pptx", "pptm", "potx", "potm", "ppsx", "ppsm", "ppt", "pot", "pps", "odp", "otp", "fodp",
	"xlsx", "xlsm", "xltx", "xltm", "xlsb", "xls", "xlt", "ods", "ots", "fods", "csv", "tsv", "tab", "slk", "sylk",
}

func readPrimaryEntry(filePath string) (*entryData, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer reader.Close()
	if len(reader.File) > constants.MaxArchiveEntries {
		return nil, fmt.Errorf("archive has too many entries")
	}
	for _, wanted := range readableArchiveFormats {
		for _, file := range reader.File {
			if file.FileInfo().IsDir() || entryFormat(file.Name) != wanted {
				continue
			}
			data, err := readZipFile(file)
			if err != nil {
				return nil, err
			}
			return &entryData{name: filepath.ToSlash(file.Name), format: wanted, data: data}, nil
		}
	}
	return nil, fmt.Errorf("archive does not contain a readable book file")
}

func readNamedEntry(filePath string, name string) ([]byte, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if filepath.ToSlash(file.Name) != name {
			continue
		}
		return readZipFile(file)
	}
	return nil, fmt.Errorf("archive asset %q not found", name)
}

func readZipFile(file *zip.File) ([]byte, error) {
	if file.UncompressedSize64 > constants.MaxArchiveAssetSize {
		return nil, fmt.Errorf("archive entry exceeds size limit")
	}
	rc, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open archive entry: %w", err)
	}
	defer rc.Close()
	return ebookparse.ReadAllLimit(rc, constants.MaxArchiveAssetSize)
}

func withEntryParser[T any](entry *entryData, fn func(ebookparse.Parser, string) (T, error)) (T, error) {
	var zero T
	parser := parserForEntry(entry.format)
	if parser == nil {
		return zero, fmt.Errorf("archive entry %q is not readable", entry.name)
	}
	temp, err := os.CreateTemp("", "novelhub-archive-*."+entry.format)
	if err != nil {
		return zero, fmt.Errorf("create temp archive entry: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(entry.data); err != nil {
		_ = temp.Close()
		return zero, fmt.Errorf("write temp archive entry: %w", err)
	}
	if err := temp.Close(); err != nil {
		return zero, fmt.Errorf("close temp archive entry: %w", err)
	}
	return fn(parser, tempPath)
}

func parserForEntry(format string) ebookparse.Parser {
	switch format {
	case "epub", "kepub.epub":
		return epub.NewParser()
	case "fb2":
		return fb2.NewParser()
	case "html", "htm":
		return htmlfile.NewParser()
	case "md", "markdown", "txt":
		return plain.NewParser()
	case "pdf":
		return pdf.NewParser()
	case "rtf":
		return rtf.NewParser()
	case "doc":
		return doc.NewParser()
	case "docx", "docm", "dotx", "dotm":
		return docx.NewParser()
	case "odt", "ott", "fodt":
		return odt.NewParser()
	case "pptx", "pptm", "potx", "potm", "ppsx", "ppsm", "ppt", "pot", "pps", "odp", "otp", "fodp":
		return presentation.NewParser()
	case "csv", "tsv", "tab":
		return csv.NewParser()
	case "xlsx", "xlsm", "xltx", "xltm", "xlsb", "xls", "xlt", "ods", "ots", "fods", "slk", "sylk":
		return spreadsheet.NewParser()
	default:
		return nil
	}
}

func entryFormat(name string) string {
	return ebookparse.FormatFromPath(name)
}

func isImage(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".avif", ".svg":
		return true
	default:
		return false
	}
}
