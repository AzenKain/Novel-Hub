package comic

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
)

type Parser struct {
	format string
}

func NewParser(format string) *Parser {
	return &Parser{format: ebookparse.NormalizeFormat(format)}
}

func (p *Parser) resolveFormat(filePath string) string {
	if p.format != "" {
		return p.format
	}
	return ebookparse.FormatFromPath(filePath)
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	names, err := p.listAllFiles(filePath)
	if err != nil {
		return nil, err
	}
	images := filterComicImages(names)
	return p.parseMetadataFromFileLists(filePath, names, images)
}

func filterComicImages(names []string) []string {
	images := make([]string, 0, len(names))
	for _, n := range names {
		if isComicImage(n) {
			images = append(images, n)
		}
	}
	sortComicPaths(images)
	return images
}

func (p *Parser) parseMetadataFromFileLists(filePath string, allNames []string, images []string) (*ebookparse.BookMetadata, error) {
	meta := &ebookparse.BookMetadata{
		Title: ebookparse.TitleFromPath(filePath),
	}
	coverIdx := 0

	// Search case-insensitively for ComicInfo.xml at root or inside subfolders.
	if xmlName, xmlData := p.findComicInfoXMLFromNames(filePath, allNames); xmlName != "" && len(xmlData) > 0 {
		if parsed, err := ParseComicInfoDetailed(bytes.NewReader(xmlData)); err == nil && parsed != nil && parsed.Metadata != nil {
			xmlMeta := parsed.Metadata
			if xmlMeta.Title != "" {
				meta.Title = xmlMeta.Title
			}
			meta.Series = xmlMeta.Series
			meta.SeriesIndex = xmlMeta.SeriesIndex
			meta.Description = xmlMeta.Description
			meta.Author = xmlMeta.Author
			meta.Publisher = xmlMeta.Publisher
			meta.Language = xmlMeta.Language
			meta.Date = xmlMeta.Date
			meta.Subjects = xmlMeta.Subjects
			meta.ReadingDirection = xmlMeta.ReadingDirection
			if parsed.HasFrontCover && parsed.FrontCoverIndex >= 0 && parsed.FrontCoverIndex < len(images) {
				coverIdx = parsed.FrontCoverIndex
			}
			extra := map[string]any{
				"format":     p.resolveFormat(filePath),
				"pageCount":  len(images),
				"translator": parsed.Raw.Translator,
				"ageRating":  parsed.Raw.AgeRating,
				"web":        parsed.Raw.Web,
			}
			meta.MetadataJSON, _ = jsonx.MarshalString(extra)
		}
	}

	if len(images) > 0 && coverIdx >= 0 && coverIdx < len(images) {
		if coverData, err := p.GetAsset(filePath, images[coverIdx]); err == nil && len(coverData) > 0 {
			meta.CoverData = coverData
			meta.CoverType = ebookparse.NormalizeImageMIME(images[coverIdx], coverData)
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
	images, err := p.ListImages(filePath)
	if err != nil {
		return nil, err
	}
	title := ebookparse.TitleFromPath(filePath)
	if len(images) > 0 {
		title = fmt.Sprintf("%s (%d pages)", title, len(images))
	}
	return []ebookparse.ChapterData{{
		Title:       title,
		ContentPath: "comic",
		Index:       0,
	}}, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	names, err := p.listAllFiles(filePath)
	if err != nil {
		return nil, err
	}
	images := filterComicImages(names)
	meta, err := p.parseMetadataFromFileLists(filePath, names, images)
	if err != nil {
		return nil, err
	}
	title := ebookparse.TitleFromPath(filePath)
	if len(images) > 0 {
		title = fmt.Sprintf("%s (%d pages)", title, len(images))
	}
	chapter := ebookparse.ChapterData{
		Title:       title,
		ContentPath: "comic",
		Content:     renderComicChapterHTML(images),
		Index:       0,
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: []ebookparse.ChapterData{chapter}}, nil
}

func renderComicChapterHTML(images []string) string {
	if len(images) == 0 {
		return `<article><p>No comic pages were found in this archive.</p></article>`
	}
	var out strings.Builder
	out.Grow(len(images)*160 + 128)
	out.WriteString(`<article class="novelhub-comic" style="max-width: min(100%, 1100px); margin: 0 auto;">`)
	for index, imagePath := range images {
		out.WriteString(`<figure style="margin: 0 0 1.5rem;"><img src="`)
		out.WriteString(html.EscapeString(imagePath))
		out.WriteString(`" alt="Page `)
		out.WriteString(strconv.Itoa(index + 1))
		out.WriteString(`" loading="lazy" style="display: block; width: 100%; height: auto;" /></figure>`)
	}
	out.WriteString(`</article>`)
	return out.String()
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	images, err := p.ListImages(filePath)
	if err != nil {
		return "", err
	}
	return renderComicChapterHTML(images), nil
}

func (p *Parser) findComicInfoXMLFromNames(filePath string, names []string) (string, []byte) {
	var candidates []string
	for _, n := range names {
		if strings.EqualFold(path.Base(n), "comicinfo.xml") {
			candidates = append(candidates, n)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return strings.Count(candidates[i], "/") < strings.Count(candidates[j], "/")
	})
	for _, name := range candidates {
		if data, err := p.GetAsset(filePath, name); err == nil && len(data) > 0 {
			return name, data
		}
	}
	return "", nil
}

func (p *Parser) listAllFiles(filePath string) ([]string, error) {
	format := p.resolveFormat(filePath)
	switch format {
	case "cbz", "zip":
		return listZipFiles(filePath)
	case "cbr", "rar":
		return listRARFiles(filePath)
	case "cbt", "tar":
		return listTarFiles(filePath)
	case "cb7", "7z":
		return listSevenZipFiles(filePath)
	default:
		return nil, fmt.Errorf("comic parser does not support %q", format)
	}
}

func (p *Parser) GetAssets(filePath string, assetPaths []string) (map[string][]byte, error) {
	wanted := make(map[string]string, len(assetPaths))
	for _, raw := range assetPaths {
		if norm, ok := normalizeComicAsset(raw); ok {
			wanted[strings.ToLower(norm)] = raw
		}
	}
	out := make(map[string][]byte, len(wanted))
	if len(wanted) == 0 {
		return out, nil
	}
	format := p.resolveFormat(filePath)
	switch format {
	case "cbz", "zip":
		reader, err := zip.OpenReader(filePath)
		if err != nil {
			return nil, fmt.Errorf("open cbz: %w", err)
		}
		defer reader.Close()
		if err := ebookparse.ValidateZIPBudget(reader.File); err != nil {
			return nil, fmt.Errorf("validate cbz: %w", err)
		}
		for _, file := range reader.File {
			if file.FileInfo().IsDir() {
				continue
			}
			norm, ok := ebookparse.NormalizeArchiveEntryPath(file.Name)
			if !ok {
				continue
			}
			orig, need := wanted[strings.ToLower(norm)]
			if !need {
				continue
			}
			if data, rerr := ebookparse.ReadZIPFileLimit(file, constants.MaxArchiveAssetSize); rerr == nil {
				out[orig] = data
			}
		}
		return out, nil
	case "cbr", "rar":
		reader, err := rardecode.OpenReader(filePath)
		if err != nil {
			return nil, fmt.Errorf("open cbr: %w", err)
		}
		defer reader.Close()
		entries := 0
		var total int64
		for {
			header, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("read cbr: %w", err)
			}
			size, serr := rarEntrySize(header)
			if serr != nil {
				return nil, fmt.Errorf("validate cbr: %w", serr)
			}
			if berr := archiveBudgetAdd(&entries, &total, size); berr != nil {
				return nil, fmt.Errorf("validate cbr: %w", berr)
			}
			if header.IsDir {
				continue
			}
			norm, ok := ebookparse.NormalizeArchiveEntryPath(header.Name)
			if !ok {
				continue
			}
			orig, need := wanted[strings.ToLower(norm)]
			if !need {
				continue
			}
			if data, rerr := ebookparse.ReadAllLimit(reader, constants.MaxArchiveAssetSize); rerr == nil {
				out[orig] = data
				delete(wanted, strings.ToLower(norm))
				if len(wanted) == 0 {
					break
				}
			}
		}
		return out, nil
	case "cbt", "tar":
		file, err := os.Open(filePath)
		if err != nil {
			return nil, fmt.Errorf("open cbt: %w", err)
		}
		defer file.Close()
		reader, closeStream, err := openTarReader(file)
		if err != nil {
			return nil, fmt.Errorf("open cbt stream: %w", err)
		}
		defer closeStream()
		entries := 0
		var total int64
		for {
			header, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("read cbt: %w", err)
			}
			if berr := archiveBudgetAdd(&entries, &total, header.Size); berr != nil {
				return nil, fmt.Errorf("validate cbt: %w", berr)
			}
			if header.FileInfo().IsDir() {
				continue
			}
			norm, ok := ebookparse.NormalizeArchiveEntryPath(header.Name)
			if !ok {
				continue
			}
			orig, need := wanted[strings.ToLower(norm)]
			if !need {
				continue
			}
			if data, rerr := ebookparse.ReadAllLimit(reader, constants.MaxArchiveAssetSize); rerr == nil {
				out[orig] = data
				delete(wanted, strings.ToLower(norm))
				if len(wanted) == 0 {
					break
				}
			}
		}
		return out, nil
	case "cb7", "7z":
		reader, err := sevenzip.OpenReader(filePath)
		if err != nil {
			return nil, fmt.Errorf("open cb7: %w", err)
		}
		defer reader.Close()
		if err := sevenZipArchiveBudget(reader.File); err != nil {
			return nil, fmt.Errorf("validate cb7: %w", err)
		}
		for _, file := range reader.File {
			if file.FileInfo().IsDir() {
				continue
			}
			norm, ok := ebookparse.NormalizeArchiveEntryPath(file.Name)
			if !ok {
				continue
			}
			orig, need := wanted[strings.ToLower(norm)]
			if !need {
				continue
			}
			if rc, oerr := file.Open(); oerr == nil {
				if data, rerr := ebookparse.ReadAllLimit(rc, constants.MaxArchiveAssetSize); rerr == nil {
					out[orig] = data
				}
				_ = rc.Close()
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("comic parser does not support %q", format)
	}
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	normAsset, ok := normalizeComicAsset(assetPath)
	if !ok {
		return nil, fmt.Errorf("invalid comic asset path %q", assetPath)
	}
	format := p.resolveFormat(filePath)
	switch format {
	case "cbz", "zip":
		return getZipAsset(filePath, normAsset)
	case "cbr", "rar":
		return getRARAsset(filePath, normAsset)
	case "cbt", "tar":
		return getTarAsset(filePath, normAsset)
	case "cb7", "7z":
		return getSevenZipAsset(filePath, normAsset)
	default:
		return nil, fmt.Errorf("comic parser does not support %q", format)
	}
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	names, err := p.listAllFiles(filePath)
	if err != nil {
		return nil, err
	}
	images := make([]string, 0, len(names))
	for _, n := range names {
		if isComicImage(n) {
			images = append(images, n)
		}
	}
	sortComicPaths(images)
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func normalizeComicAsset(raw string) (string, bool) {
	s, _, _ := strings.Cut(raw, "?")
	s, _, _ = strings.Cut(s, "#")
	if decoded, err := url.PathUnescape(s); err == nil {
		s = decoded
	}
	return ebookparse.NormalizeArchiveEntryPath(s)
}

func archiveEntryMatches(entryName, target string) (string, bool) {
	norm, ok := ebookparse.NormalizeArchiveEntryPath(entryName)
	if !ok {
		return "", false
	}
	return norm, norm == target || strings.EqualFold(norm, target)
}

func archiveBudgetAdd(entries *int, total *int64, size int64) error {
	*entries = *entries + 1
	if *entries > constants.MaxArchiveEntries {
		return fmt.Errorf("archive has more than %d entries", constants.MaxArchiveEntries)
	}
	if size < 0 || size > int64(constants.MaxArchiveAssetSize) {
		return fmt.Errorf("archive entry exceeds %d-byte limit", constants.MaxArchiveAssetSize)
	}
	if *total > constants.MaxArchiveUncompressedBytes-size {
		return fmt.Errorf("archive exceeds %d-byte uncompressed limit", constants.MaxArchiveUncompressedBytes)
	}
	*total += size
	return nil
}

func sevenZipArchiveBudget(files []*sevenzip.File) error {
	entries := 0
	var total int64
	for _, file := range files {
		if err := archiveBudgetAdd(&entries, &total, int64(file.UncompressedSize)); err != nil {
			return err
		}
	}
	return nil
}

func listZipFiles(filePath string) ([]string, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cbz: %w", err)
	}
	defer reader.Close()
	if err := ebookparse.ValidateZIPBudget(reader.File); err != nil {
		return nil, fmt.Errorf("validate cbz: %w", err)
	}
	names := make([]string, 0, len(reader.File))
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

func getZipAsset(filePath string, assetPath string) ([]byte, error) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cbz: %w", err)
	}
	defer reader.Close()
	if err := ebookparse.ValidateZIPBudget(reader.File); err != nil {
		return nil, fmt.Errorf("validate cbz: %w", err)
	}
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if _, match := archiveEntryMatches(file.Name, assetPath); !match {
			continue
		}
		return ebookparse.ReadZIPFileLimit(file, constants.MaxArchiveAssetSize)
	}
	return nil, fmt.Errorf("cbz asset %q not found", assetPath)
}

func rarEntrySize(header *rardecode.FileHeader) (int64, error) {
	if header.UnKnownSize {
		return 0, fmt.Errorf("cbr entry %q declares no uncompressed size", header.Name)
	}
	return header.UnPackedSize, nil
}

func listRARFiles(filePath string) ([]string, error) {
	reader, err := rardecode.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cbr: %w", err)
	}
	defer reader.Close()
	var names []string
	entries := 0
	var total int64
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read cbr: %w", err)
		}
		size, err := rarEntrySize(header)
		if err != nil {
			return nil, fmt.Errorf("validate cbr: %w", err)
		}
		if err := archiveBudgetAdd(&entries, &total, size); err != nil {
			return nil, fmt.Errorf("validate cbr: %w", err)
		}
		if header.IsDir {
			continue
		}
		if norm, ok := ebookparse.NormalizeArchiveEntryPath(header.Name); ok {
			names = append(names, norm)
		}
	}
	return names, nil
}

func getRARAsset(filePath string, assetPath string) ([]byte, error) {
	reader, err := rardecode.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cbr: %w", err)
	}
	defer reader.Close()
	entries := 0
	var total int64
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read cbr: %w", err)
		}
		size, err := rarEntrySize(header)
		if err != nil {
			return nil, fmt.Errorf("validate cbr: %w", err)
		}
		if err := archiveBudgetAdd(&entries, &total, size); err != nil {
			return nil, fmt.Errorf("validate cbr: %w", err)
		}
		if header.IsDir {
			continue
		}
		if _, match := archiveEntryMatches(header.Name, assetPath); !match {
			continue
		}
		return ebookparse.ReadAllLimit(reader, constants.MaxArchiveAssetSize)
	}
	return nil, fmt.Errorf("cbr asset %q not found", assetPath)
}

func openTarReader(file *os.File) (*tar.Reader, func(), error) {
	var magic [2]byte
	if _, err := io.ReadFull(file, magic[:]); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		if _, serr := file.Seek(0, io.SeekStart); serr != nil {
			return nil, nil, serr
		}
		gz, gerr := gzip.NewReader(file)
		if gerr != nil {
			return nil, nil, gerr
		}
		return tar.NewReader(gz), func() { _ = gz.Close() }, nil
	}
	if _, serr := file.Seek(0, io.SeekStart); serr != nil {
		return nil, nil, serr
	}
	return tar.NewReader(file), func() {}, nil
}

func listTarFiles(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cbt: %w", err)
	}
	defer file.Close()
	reader, closeStream, err := openTarReader(file)
	if err != nil {
		return nil, fmt.Errorf("open cbt stream: %w", err)
	}
	defer closeStream()

	var names []string
	entries := 0
	var total int64
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read cbt: %w", err)
		}
		if err := archiveBudgetAdd(&entries, &total, header.Size); err != nil {
			return nil, fmt.Errorf("validate cbt: %w", err)
		}
		if header.FileInfo().IsDir() {
			continue
		}
		if norm, ok := ebookparse.NormalizeArchiveEntryPath(header.Name); ok {
			names = append(names, norm)
		}
	}
	return names, nil
}

func getTarAsset(filePath string, assetPath string) ([]byte, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cbt: %w", err)
	}
	defer file.Close()
	reader, closeStream, err := openTarReader(file)
	if err != nil {
		return nil, fmt.Errorf("open cbt stream: %w", err)
	}
	defer closeStream()

	entries := 0
	var total int64
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read cbt: %w", err)
		}
		if err := archiveBudgetAdd(&entries, &total, header.Size); err != nil {
			return nil, fmt.Errorf("validate cbt: %w", err)
		}
		if header.FileInfo().IsDir() {
			continue
		}
		if _, match := archiveEntryMatches(header.Name, assetPath); !match {
			continue
		}
		return ebookparse.ReadAllLimit(reader, constants.MaxArchiveAssetSize)
	}
	return nil, fmt.Errorf("cbt asset %q not found", assetPath)
}

func listSevenZipFiles(filePath string) ([]string, error) {
	reader, err := sevenzip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cb7: %w", err)
	}
	defer reader.Close()
	if err := sevenZipArchiveBudget(reader.File); err != nil {
		return nil, fmt.Errorf("validate cb7: %w", err)
	}
	names := make([]string, 0, len(reader.File))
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

func getSevenZipAsset(filePath string, assetPath string) ([]byte, error) {
	reader, err := sevenzip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open cb7: %w", err)
	}
	defer reader.Close()
	if err := sevenZipArchiveBudget(reader.File); err != nil {
		return nil, fmt.Errorf("validate cb7: %w", err)
	}
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if _, match := archiveEntryMatches(file.Name, assetPath); !match {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("open cb7 asset: %w", err)
		}
		data, rerr := ebookparse.ReadAllLimit(rc, constants.MaxArchiveAssetSize)
		_ = rc.Close()
		return data, rerr
	}
	return nil, fmt.Errorf("cb7 asset %q not found", assetPath)
}

func isComicImage(name string) bool {
	base := path.Base(name)
	if strings.HasPrefix(base, "._") || strings.Contains(name, "__MACOSX/") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".avif":
		return true
	default:
		return false
	}
}

func sortComicPaths(paths []string) {
	sort.Slice(paths, func(i, j int) bool {
		return naturalLess(paths[i], paths[j])
	})
}

func naturalLess(a, b string) bool {
	a = strings.ToLower(a)
	b = strings.ToLower(b)
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ra, rb := a[ia], b[ib]
		if isDigit(ra) && isDigit(rb) {
			ja := ia
			for ja < len(a) && isDigit(a[ja]) {
				ja++
			}
			jb := ib
			for jb < len(b) && isDigit(b[jb]) {
				jb++
			}
			if cmp := compareDigitRuns(a[ia:ja], b[ib:jb]); cmp != 0 {
				return cmp < 0
			}
			ia, ib = ja, jb
			continue
		}
		if ra != rb {
			return ra < rb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

// compareDigitRuns compares arbitrary-length decimal runs without integer overflow.
func compareDigitRuns(a, b string) int {
	ta := strings.TrimLeft(a, "0")
	tb := strings.TrimLeft(b, "0")
	if len(ta) != len(tb) {
		if len(ta) < len(tb) {
			return -1
		}
		return 1
	}
	if ta != tb {
		if ta < tb {
			return -1
		}
		return 1
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return 0
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
