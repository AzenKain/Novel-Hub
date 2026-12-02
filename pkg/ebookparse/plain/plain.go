package plain

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/localfs"
)

type Parser struct{}

type plainSection struct {
	Title   string
	Content string
}

var (
	mdImageRegex      = regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	pgFieldRegex      = regexp.MustCompile(`(?im)^(Title|Author|Language|Release date|Posting date|Translator):\s*(.+)$`)
	txtChapterLineRe  = regexp.MustCompile(`^(?:CHAPTER|Chapter|CHƯƠNG|Chương|PART|Part|BOOK|Book|PROLOGUE|EPILOGUE|INTRODUCTION|APPENDIX)\b.*$`)
	romanLineRe       = regexp.MustCompile(`^[IVXLCDM]+\.?$`)
	trailingPageNumRe = regexp.MustCompile(`\s{3,}\d+\s*$`)
)

func NewParser() *Parser {
	return &Parser{}
}

func readPlainDecoded(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := ebookparse.ReadAllLimit(f, constants.MaxArchiveAssetSize)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(ebookparse.DecodeText(data, ""), "\r\n", "\n"), nil
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	text, err := readPlainDecoded(filePath)
	if err != nil {
		return nil, err
	}
	return p.buildMetadataFromText(filePath, text), nil
}

func (p *Parser) buildMetadataFromText(filePath, text string) *ebookparse.BookMetadata {
	meta := extractPlainMetadata(filePath, text)
	format := ebookparse.FormatFromPath(filePath)
	metaJSON, _ := jsonx.MarshalString(map[string]any{
		"title":       meta.Title,
		"creator":     meta.Author,
		"description": meta.Description,
		"language":    meta.Language,
		"date":        meta.Date,
		"subject":     meta.Subjects,
		"series":      meta.Series,
		"format":      format,
	})
	meta.MetadataJSON = metaJSON

	// For Markdown documents referencing local cover/illustration images, attempt loading first local image.
	if format == "md" {
		if imgs, ierr := p.ListImages(filePath); ierr == nil && len(imgs) > 0 {
			for _, img := range imgs {
				if coverData, gerr := p.GetAsset(filePath, img); gerr == nil && len(coverData) > 0 {
					meta.CoverData = coverData
					meta.CoverType = ebookparse.NormalizeImageMIME(img, coverData)
					break
				}
			}
		}
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func extractPlainMetadata(filePath, text string) *ebookparse.BookMetadata {
	format := ebookparse.FormatFromPath(filePath)
	meta := &ebookparse.BookMetadata{}
	body := text

	// 1. Parse YAML frontmatter for Markdown when present.
	if format == "md" {
		if fm, stripped, ok := parseYAMLFrontmatter(text); ok {
			body = stripped
			meta.Title = fm["title"]
			meta.Author = fm["author"]
			meta.Description = fm["description"]
			meta.Language = fm["language"]
			if meta.Language == "" {
				meta.Language = fm["lang"]
			}
			meta.Date = fm["date"]
			meta.Series = fm["series"]
		}
		if meta.Title == "" {
			meta.Title = ebookparse.FirstMarkdownHeading(body)
		}
	} else {
		// 2. Parse Project Gutenberg header fields if present near top of .txt file.
		headerLen := len(text)
		if headerLen > 4096 {
			headerLen = 4096
		}
		probe := text[:headerLen]
		if idx := strings.Index(probe, "*** START OF"); idx > 0 {
			probe = probe[:idx]
		}
		for _, m := range pgFieldRegex.FindAllStringSubmatch(probe, -1) {
			if len(m) < 3 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(m[1]))
			v := ebookparse.CleanChapterTitle(m[2])
			switch k {
			case "title":
				if meta.Title == "" {
					meta.Title = v
				}
			case "author":
				if meta.Author == "" {
					meta.Author = v
				}
			case "language":
				if meta.Language == "" {
					meta.Language = normalizePlainLanguage(v)
				}
			case "release date", "posting date":
				if meta.Date == "" {
					meta.Date = v
				}
			}
		}
	}

	if strings.TrimSpace(meta.Title) == "" {
		meta.Title = ebookparse.TitleFromPath(filePath)
	}
	if strings.TrimSpace(meta.Description) == "" {
		meta.Description = firstTextPreview(body)
	}
	return meta
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	text, err := readPlainDecoded(filePath)
	if err != nil {
		return nil, err
	}
	meta := extractPlainMetadata(filePath, text)
	sections := splitPlainSections(filePath, text, meta.Title)
	if len(sections) <= 1 {
		return []ebookparse.ChapterData{{
			Title:       meta.Title,
			ContentPath: "document",
			Index:       0,
		}}, nil
	}
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for i, sec := range sections {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       sec.Title,
			ContentPath: "section:" + strconv.Itoa(i),
			Index:       i,
		})
	}
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	text, err := readPlainDecoded(filePath)
	if err != nil {
		return nil, err
	}
	meta := p.buildMetadataFromText(filePath, text)
	sections := splitPlainSections(filePath, text, meta.Title)
	if len(sections) <= 1 {
		content := ""
		if len(sections) == 1 {
			content = sections[0].Content
		} else {
			content = renderPlainFullHTML(filePath, text)
		}
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				Content:     content,
				ContentPath: "document",
				Index:       0,
			}},
		}, nil
	}
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for i, sec := range sections {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       sec.Title,
			Content:     sec.Content,
			ContentPath: "section:" + strconv.Itoa(i),
			Index:       i,
		})
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	text, err := readPlainDecoded(filePath)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(contentPath, "section:") {
		idx, err := strconv.Atoi(strings.TrimPrefix(contentPath, "section:"))
		if err != nil {
			return "", fmt.Errorf("invalid plain section %q", contentPath)
		}
		meta := extractPlainMetadata(filePath, text)
		sections := splitPlainSections(filePath, text, meta.Title)
		if idx < 0 || idx >= len(sections) {
			return "", fmt.Errorf("plain section %d not found", idx)
		}
		return sections[idx].Content, nil
	}
	return renderPlainFullHTML(filePath, text), nil
}

func renderPlainFullHTML(filePath, text string) string {
	if ebookparse.FormatFromPath(filePath) == "md" {
		_, body, ok := parseYAMLFrontmatter(text)
		if ok {
			text = body
		}
		return ebookparse.MarkdownToHTML(text)
	}
	return ebookparse.PlainTextToHTML(text)
}

func splitPlainSections(filePath, text, bookTitle string) []plainSection {
	format := ebookparse.FormatFromPath(filePath)
	if format == "md" {
		if _, stripped, ok := parseYAMLFrontmatter(text); ok {
			text = stripped
		}
		if secs := splitMarkdownByHeadings(text); len(secs) >= 2 {
			return secs
		}
		return []plainSection{{Title: bookTitle, Content: ebookparse.MarkdownToHTML(text)}}
	}

	// Only split large plain text files that demonstrate clear multi-chapter headings.
	if len(text) >= 8192 {
		if secs := splitPlainTextChapters(text, bookTitle); len(secs) >= 2 {
			return secs
		}
	}
	return []plainSection{{Title: bookTitle, Content: ebookparse.PlainTextToHTML(text)}}
}

func splitMarkdownByHeadings(md string) []plainSection {
	lines := strings.Split(md, "\n")
	type mdHeading struct {
		line  int
		title string
	}
	var headings []mdHeading
	inFence := false
	fenceChar := byte(0)

	for i, ln := range lines {
		trim := strings.TrimSpace(ln)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			ch := trim[0]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(trim, "# ") || strings.HasPrefix(trim, "## ") {
			title := strings.TrimSpace(strings.TrimLeft(trim, "#"))
			title = strings.TrimRight(title, "# ")
			if title != "" {
				headings = append(headings, mdHeading{line: i, title: title})
			}
		}
	}
	if len(headings) < 2 {
		return nil
	}

	var sections []plainSection
	if headings[0].line > 0 {
		lead := strings.TrimSpace(strings.Join(lines[:headings[0].line], "\n"))
		if lead != "" {
			sections = append(sections, plainSection{
				Title:   headings[0].title,
				Content: ebookparse.MarkdownToHTML(lead),
			})
		}
	}
	for i, h := range headings {
		end := len(lines)
		if i+1 < len(headings) {
			end = headings[i+1].line
		}
		chunk := strings.Join(lines[h.line:end], "\n")
		sections = append(sections, plainSection{
			Title:   h.title,
			Content: ebookparse.MarkdownToHTML(chunk),
		})
	}
	if len(sections) < 2 {
		return nil
	}
	return sections
}

func splitPlainTextChapters(text, bookTitle string) []plainSection {
	lines := strings.Split(text, "\n")
	type txtChapter struct {
		line  int
		title string
	}
	var hits []txtChapter

	for i := 0; i < len(lines); i++ {
		trim := strings.TrimSpace(lines[i])
		if trim == "" || len([]rune(trim)) > 90 || trailingPageNumRe.MatchString(lines[i]) {
			continue
		}
		// Require preceding blank line separation (or near start of body) to avoid prose false positives.
		blankBefore := i == 0 || strings.TrimSpace(lines[i-1]) == ""
		if !blankBefore {
			continue
		}

		// Pattern A: "CHAPTER I", "Chapter 1", "Chương 1", "PART I", etc.
		if txtChapterLineRe.MatchString(trim) && !strings.HasSuffix(trim, ".") {
			// Verify not just a single word inside TOC ("CHAPTER   PAGE").
			if !strings.Contains(strings.ToUpper(trim), "PAGE") {
				title := ebookparse.CleanChapterTitle(trim)
				// Combine optional subtitle immediately on next non-empty line if short all-caps/title line.
				if nextLine := nextNonEmptyLine(lines, i+1, 2); nextLine != "" && len([]rune(nextLine)) <= 70 && !strings.HasSuffix(nextLine, ".") {
					if strings.HasPrefix(strings.ToUpper(trim), "CHAPTER") || strings.HasPrefix(strings.ToUpper(trim), "CHƯƠNG") {
						title = title + ": " + nextLine
					}
				}
				hits = append(hits, txtChapter{line: i, title: title})
				continue
			}
		}

		// Pattern B: Gutenberg-style standalone Roman numeral ("I", "II.") preceded by >= 2 blank lines
		// and followed by a short uppercase title line or blank line.
		if romanLineRe.MatchString(trim) {
			twoBlanksBefore := i >= 2 && strings.TrimSpace(lines[i-1]) == "" && strings.TrimSpace(lines[i-2]) == ""
			if twoBlanksBefore {
				nextTitle := nextNonEmptyLine(lines, i+1, 2)
				if nextTitle != "" && len([]rune(nextTitle)) <= 75 && nextTitle == strings.ToUpper(nextTitle) {
					title := strings.TrimSuffix(trim, ".") + ": " + ebookparse.CleanChapterTitle(nextTitle)
					hits = append(hits, txtChapter{line: i, title: title})
				}
			}
		}
	}

	if len(hits) < 2 {
		return nil
	}

	sections := make([]plainSection, 0, len(hits)+1)
	if hits[0].line > 0 {
		lead := strings.TrimSpace(strings.Join(lines[:hits[0].line], "\n"))
		if len([]rune(lead)) >= 32 {
			sections = append(sections, plainSection{
				Title:   bookTitle,
				Content: ebookparse.PlainTextToHTML(lead),
			})
		}
	}

	for i, h := range hits {
		end := len(lines)
		if i+1 < len(hits) {
			end = hits[i+1].line
		}
		chunkLines := lines[h.line:end]
		if len(chunkLines) == 0 {
			continue
		}
		bodyText := strings.Join(chunkLines[1:], "\n")
		rendered := strings.TrimPrefix(ebookparse.PlainTextToHTML(bodyText), "<article>")
		rendered = strings.TrimSuffix(rendered, "</article>")
		sections = append(sections, plainSection{
			Title:   h.title,
			Content: `<article><h2>` + html.EscapeString(h.title) + `</h2>` + rendered + `</article>`,
		})
	}
	if len(sections) < 2 {
		return nil
	}
	return sections
}

func nextNonEmptyLine(lines []string, start, maxLookahead int) string {
	for i := start; i < len(lines) && i < start+maxLookahead; i++ {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

func parseYAMLFrontmatter(text string) (map[string]string, string, bool) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, text, false
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return nil, text, false
	}
	fmBlock := rest[:end]
	body := rest[end+5:]
	fields := make(map[string]string)
	for _, ln := range strings.Split(fmBlock, "\n") {
		if idx := strings.IndexByte(ln, ':'); idx > 0 {
			k := strings.ToLower(strings.TrimSpace(ln[:idx]))
			v := strings.Trim(strings.TrimSpace(ln[idx+1:]), `"'`)
			if k != "" && v != "" {
				fields[k] = ebookparse.CleanChapterTitle(v)
			}
		}
	}
	return fields, body, true
}

func normalizePlainLanguage(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "english":
		return "en"
	case "vietnamese", "tiếng việt":
		return "vi"
	case "french", "français":
		return "fr"
	case "german", "deutsch":
		return "de"
	case "spanish", "español":
		return "es"
	case "japanese":
		return "ja"
	case "chinese":
		return "zh"
	case "korean":
		return "ko"
	case "russian":
		return "ru"
	default:
		return lang
	}
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	baseDir := filepath.Dir(filePath)
	targetPath, _, _ := strings.Cut(assetPath, "?")
	targetPath, _, _ = strings.Cut(targetPath, "#")
	if unescaped, err := url.PathUnescape(targetPath); err == nil {
		targetPath = unescaped
	}
	targetPath = strings.TrimLeft(filepath.ToSlash(targetPath), "/")
	safeTarget, err := localfs.SafeJoin(baseDir, filepath.FromSlash(targetPath))
	if err != nil {
		return nil, fmt.Errorf("invalid asset path")
	}
	f, err := os.Open(safeTarget)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ebookparse.ReadAllLimit(f, constants.MaxArchiveAssetSize)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	if ebookparse.FormatFromPath(filePath) != "md" {
		return []string{}, nil
	}
	text, err := readPlainDecoded(filePath)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var images []string
	inFence := false
	fenceChar := byte(0)

	for _, ln := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(ln)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			ch := trim[0]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		for _, match := range mdImageRegex.FindAllStringSubmatch(ln, -1) {
			if len(match) < 2 {
				continue
			}
			src := strings.Trim(strings.TrimSpace(match[1]), "<>")
			lower := strings.ToLower(src)
			if src == "" || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") {
				continue
			}
			if !seen[src] {
				seen[src] = true
				images = append(images, src)
			}
		}
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func firstTextPreview(text string) string {
	return ebookparse.TruncateRunes(text, 240, "...")
}
