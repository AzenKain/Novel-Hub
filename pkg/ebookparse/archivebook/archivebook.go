package archivebook

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/comic"
	"novelhub/pkg/ebookparse/csv"
	"novelhub/pkg/ebookparse/doc"
	"novelhub/pkg/ebookparse/docx"
	"novelhub/pkg/ebookparse/epub"
	"novelhub/pkg/ebookparse/fb2"
	"novelhub/pkg/ebookparse/htmlfile"
	"novelhub/pkg/ebookparse/mobi"
	"novelhub/pkg/ebookparse/odt"
	"novelhub/pkg/ebookparse/pdf"
	"novelhub/pkg/ebookparse/plain"
	"novelhub/pkg/ebookparse/presentation"
	"novelhub/pkg/ebookparse/rtf"
	"novelhub/pkg/ebookparse/spreadsheet"
	"novelhub/pkg/ebookparse/tex"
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

func (p *Parser) archiveContainer(filePath string) string {
	// Magic bytes first so misnamed archives (e.g. .rar in .zip wrapper or vice versa) still work.
	if f, err := os.Open(filePath); err == nil {
		var hdr [8]byte
		n, _ := io.ReadFull(f, hdr[:])
		_ = f.Close()
		b := hdr[:n]
		if len(b) >= 4 && b[0] == 'P' && b[1] == 'K' {
			return "zip"
		}
		if bytes.HasPrefix(b, []byte("Rar!")) {
			return "rar"
		}
		if len(b) >= 6 && bytes.Equal(b[:6], []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}) {
			return "7z"
		}
	}
	f := p.format
	if f == "" {
		f = ebookparse.FormatFromPath(filePath)
	}
	switch f {
	case "rar", "cbr":
		return "rar"
	case "7z", "cb7":
		return "7z"
	default:
		return "zip"
	}
}

func (p *Parser) comicDelegate(filePath string) *comic.Parser {
	return comic.NewParser(p.archiveContainer(filePath))
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	entry, err := p.readPrimaryEntryForFile(filePath)
	if err != nil {
		// Fall back cleanly to comic gallery mode when archive contains images instead of a document file.
		c := p.comicDelegate(filePath)
		if imgs, ierr := c.ListImages(filePath); ierr == nil && len(imgs) > 0 {
			return c.ParseMetadata(filePath)
		}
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
	entry, err := p.readPrimaryEntryForFile(filePath)
	if err != nil {
		c := p.comicDelegate(filePath)
		if imgs, ierr := c.ListImages(filePath); ierr == nil && len(imgs) > 0 {
			return c.ParseSpine(filePath)
		}
		return nil, err
	}
	var title string
	chapters, err := withEntryParser(entry, func(parser ebookparse.Parser, path string) ([]ebookparse.ChapterData, error) {
		if m, merr := parser.ParseMetadata(path); merr == nil && m != nil && m.Title != "" && !strings.HasPrefix(m.Title, "novelhub-archive-") {
			title = m.Title
		}
		return parser.ParseSpine(path)
	})
	if title == "" {
		title = ebookparse.TitleFromPath(entry.name)
	}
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
	entry, err := p.readPrimaryEntryForFile(filePath)
	if err != nil {
		c := p.comicDelegate(filePath)
		if imgs, ierr := c.ListImages(filePath); ierr == nil && len(imgs) > 0 {
			return c.ParseBook(filePath)
		}
		return nil, err
	}

	book, err := withEntryParser(entry, func(parser ebookparse.Parser, path string) (*ebookparse.BookData, error) {
		return parser.ParseBook(path)
	})
	if err != nil {
		return nil, err
	}
	if book.Metadata.Title == "" || strings.HasPrefix(book.Metadata.Title, "novelhub-archive-") {
		book.Metadata.Title = ebookparse.TitleFromPath(entry.name)
	}
	merged := ebookparse.MergeMetadataSidecar(filePath, &book.Metadata)
	book.Metadata = *merged
	for index := range book.Chapters {
		book.Chapters[index].ContentPath = entry.name + "/" + strings.TrimLeft(filepath.ToSlash(book.Chapters[index].ContentPath), "/")
		book.Chapters[index].Index = index
	}
	return book, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	entry, err := p.readPrimaryEntryForFile(filePath)
	if err != nil {
		c := p.comicDelegate(filePath)
		if imgs, ierr := c.ListImages(filePath); ierr == nil && len(imgs) > 0 {
			return c.GetChapterContent(filePath, contentPath)
		}
		return "", err
	}
	innerContentPath := ""
	normPath := filepath.ToSlash(contentPath)
	if strings.HasPrefix(normPath, entry.name+"/") {
		innerContentPath = strings.TrimPrefix(normPath, entry.name+"/")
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
	if decoded, err := url.PathUnescape(assetPath); err == nil {
		assetPath = decoded
	}
	cleanAsset, ok := ebookparse.NormalizeArchiveEntryPath(assetPath)
	if !ok {
		return nil, fmt.Errorf("invalid archive asset path")
	}
	if data, err := p.readNamedEntryForFile(filePath, cleanAsset); err == nil {
		return data, nil
	}
	entry, err := p.readPrimaryEntryForFile(filePath)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(cleanAsset, entry.name+"/") {
		cleanAsset = strings.TrimPrefix(cleanAsset, entry.name+"/")
	}
	return withEntryParser(entry, func(parser ebookparse.Parser, path string) ([]byte, error) {
		return parser.GetAsset(path, cleanAsset)
	})
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	names, err := p.listArchiveEntries(filePath)
	if err != nil {
		return nil, err
	}
	var images []string
	for _, name := range names {
		if isImage(name) {
			images = append(images, name)
		}
	}
	if len(images) == 0 {
		// Delegate to primary embedded document images when archive stores assets inside EPUB/DOCX/FB2.
		if entry, eerr := p.readPrimaryEntryForFile(filePath); eerr == nil {
			if innerImgs, lerr := withEntryParser(entry, func(parser ebookparse.Parser, path string) ([]string, error) {
				return parser.ListImages(path)
			}); lerr == nil && len(innerImgs) > 0 {
				for _, img := range innerImgs {
					images = append(images, entry.name+"/"+strings.TrimLeft(filepath.ToSlash(img), "/"))
				}
			}
		}
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

// ReadPrimaryEntryBytes extracts the primary readable document entry from a ZIP/RAR/7z archive.
func ReadPrimaryEntryBytes(filePath string) (name string, format string, data []byte, err error) {
	p := NewParser("")
	entry, err := p.readPrimaryEntryForFile(filePath)
	if err != nil {
		return "", "", nil, err
	}
	return entry.name, entry.format, entry.data, nil
}

var readableArchiveFormats = []string{
	"fb2", "epub", "kepub.epub", "mobi", "azw3", "azw", "pdf", "html", "htm", "md", "markdown", "txt", "tex", "latex", "ltx", "rtf",
	"doc", "docx", "docm", "dotx", "dotm", "odt", "ott", "fodt",
	"pptx", "pptm", "potx", "potm", "ppsx", "ppsm", "ppt", "pot", "pps", "odp", "otp", "fodp",
	"xlsx", "xlsm", "xltx", "xltm", "xlsb", "xls", "xlt", "ods", "ots", "fods", "csv", "tsv", "tab", "slk", "sylk",
}

func (p *Parser) listArchiveEntries(filePath string) ([]string, error) {
	switch p.archiveContainer(filePath) {
	case "rar":
		return comic.NewParser("rar").ListImages(filePath)
	case "7z":
		reader, err := sevenzip.OpenReader(filePath)
		if err != nil {
			return nil, fmt.Errorf("open 7z archive: %w", err)
		}
		defer reader.Close()
		var names []string
		for _, f := range reader.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if norm, ok := ebookparse.NormalizeArchiveEntryPath(f.Name); ok {
				names = append(names, norm)
			}
		}
		return names, nil
	default:
		reader, err := zip.OpenReader(filePath)
		if err != nil {
			return nil, fmt.Errorf("open archive: %w", err)
		}
		defer reader.Close()
		if err := ebookparse.ValidateZIPBudget(reader.File); err != nil {
			return nil, err
		}
		var names []string
		for _, file := range reader.File {
			if file.FileInfo().IsDir() {
				continue
			}
			if norm, ok := ebookparse.NormalizeArchiveEntryPath(file.Name); ok {
				names = append(names, norm)
			}
		}
		return names, nil
	}
}

func (p *Parser) readPrimaryEntryForFile(filePath string) (*entryData, error) {
	switch p.archiveContainer(filePath) {
	case "rar":
		return readPrimaryRAREntry(filePath)
	case "7z":
		return readPrimary7zEntry(filePath)
	default:
		return readPrimaryEntry(filePath)
	}
}

func (p *Parser) readNamedEntryForFile(filePath, name string) ([]byte, error) {
	switch p.archiveContainer(filePath) {
	case "rar":
		return comic.NewParser("rar").GetAsset(filePath, name)
	case "7z":
		return comic.NewParser("7z").GetAsset(filePath, name)
	default:
		return readNamedEntry(filePath, name)
	}
}

func formatPriority(fmtName string) int {
	for idx, w := range readableArchiveFormats {
		if w == fmtName {
			return idx
		}
	}
	return -1
}

func readPrimaryEntry(filePath string) (*entryData, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer reader.Close()
	if err := ebookparse.ValidateZIPBudget(reader.File); err != nil {
		return nil, err
	}
	bestPriority := len(readableArchiveFormats) + 1
	var bestFile *zip.File
	var bestName, bestFormat string
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		norm, ok := ebookparse.NormalizeArchiveEntryPath(file.Name)
		if !ok {
			continue
		}
		f := entryFormat(norm)
		prio := formatPriority(f)
		if prio >= 0 && prio < bestPriority {
			bestPriority = prio
			bestFile = file
			bestName = norm
			bestFormat = f
			if prio == 0 {
				break
			}
		}
	}
	if bestFile == nil {
		return nil, fmt.Errorf("archive does not contain a readable book file")
	}
	data, err := readZipFile(bestFile)
	if err != nil {
		return nil, err
	}
	return &entryData{name: bestName, format: bestFormat, data: data}, nil
}

func readPrimaryRAREntry(filePath string) (*entryData, error) {
	bestPriority := len(readableArchiveFormats) + 1
	var bestName, bestFormat string
	var bestData []byte

	priorityOf := func(fmtName string) int {
		for idx, w := range readableArchiveFormats {
			if w == fmtName {
				return idx
			}
		}
		return -1
	}

	reader, err := rardecode.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open rar archive: %w", err)
	}
	defer reader.Close()
	entries := 0
	var total int64
	for {
		hdr, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read rar archive: %w", err)
		}
		entries++
		if entries > constants.MaxArchiveEntries || hdr.UnKnownSize || hdr.UnPackedSize > constants.MaxArchiveAssetSize {
			return nil, fmt.Errorf("rar archive entry violates safety limits")
		}
		total += hdr.UnPackedSize
		if total > constants.MaxArchiveUncompressedBytes {
			return nil, fmt.Errorf("rar archive exceeds uncompressed limit")
		}
		if hdr.IsDir {
			continue
		}
		norm, ok := ebookparse.NormalizeArchiveEntryPath(hdr.Name)
		if !ok {
			continue
		}
		f := entryFormat(norm)
		prio := priorityOf(f)
		if prio >= 0 && prio < bestPriority {
			data, rerr := ebookparse.ReadAllLimit(reader, constants.MaxArchiveAssetSize)
			if rerr != nil {
				return nil, rerr
			}
			bestPriority, bestName, bestFormat, bestData = prio, norm, f, data
			if prio == 0 {
				break
			}
		}
	}
	if bestName == "" {
		return nil, fmt.Errorf("archive does not contain a readable book file")
	}
	return &entryData{name: bestName, format: bestFormat, data: bestData}, nil
}

func readPrimary7zEntry(filePath string) (*entryData, error) {
	reader, err := sevenzip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open 7z archive: %w", err)
	}
	defer reader.Close()
	if len(reader.File) > constants.MaxArchiveEntries {
		return nil, fmt.Errorf("archive has too many entries")
	}
	bestPriority := len(readableArchiveFormats) + 1
	var bestFile *sevenzip.File
	var bestName, bestFormat string
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		norm, ok := ebookparse.NormalizeArchiveEntryPath(file.Name)
		if !ok {
			continue
		}
		f := entryFormat(norm)
		prio := formatPriority(f)
		if prio >= 0 && prio < bestPriority {
			bestPriority = prio
			bestFile = file
			bestName = norm
			bestFormat = f
			if prio == 0 {
				break
			}
		}
	}
	if bestFile == nil {
		return nil, fmt.Errorf("archive does not contain a readable book file")
	}
	if bestFile.UncompressedSize > constants.MaxArchiveAssetSize {
		return nil, fmt.Errorf("archive entry exceeds size limit")
	}
	rc, err := bestFile.Open()
	if err != nil {
		return nil, err
	}
	data, rerr := ebookparse.ReadAllLimit(rc, constants.MaxArchiveAssetSize)
	_ = rc.Close()
	if rerr != nil {
		return nil, rerr
	}
	return &entryData{name: bestName, format: bestFormat, data: data}, nil
}

func readNamedEntry(filePath string, name string) ([]byte, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer reader.Close()
	if err := ebookparse.ValidateZIPBudget(reader.File); err != nil {
		return nil, err
	}
	for _, file := range reader.File {
		norm, ok := ebookparse.NormalizeArchiveEntryPath(file.Name)
		if !ok || (norm != name && !strings.EqualFold(norm, name)) {
			continue
		}
		return readZipFile(file)
	}
	return nil, fmt.Errorf("archive asset %q not found", name)
}

func readZipFile(file *zip.File) ([]byte, error) {
	return ebookparse.ReadZIPFileLimit(file, constants.MaxArchiveAssetSize)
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
	switch ebookparse.NormalizeFormat(format) {
	case "epub", "kepub.epub":
		return epub.NewParser()
	case "mobi", "azw", "azw3", "amz":
		return mobi.NewParser()
	case "fb2":
		return fb2.NewParser()
	case "html", "htm":
		return htmlfile.NewParser()
	case "md", "markdown", "txt":
		return plain.NewParser()
	case "tex", "latex", "ltx":
		return tex.NewParser()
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
