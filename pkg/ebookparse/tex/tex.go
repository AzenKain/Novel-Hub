package tex

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/localfs"
)

type Parser struct{}

type texSection struct {
	Title   string
	Content string
}

var (
	texDocEnvRegex   = regexp.MustCompile(`(?is)\\begin\{document\}(.*?)\\end\{document\}`)
	texInputRegex    = regexp.MustCompile(`\\(?:input|include)\s*\{([^}]+)\}`)
	texPkgInputEnc   = regexp.MustCompile(`\\usepackage(?:\[([^\]]+)\])?\{inputenc\}`)
	texVerbatimRegex = regexp.MustCompile(`(?is)\\begin\{(verbatim|lstlisting|minted)(?:\*?)\}(?:\[[^\]]*\])?(.*?)\\end\{(verbatim|lstlisting|minted)(?:\*?)\}`)
	texTabularRegex  = regexp.MustCompile(`(?is)\\begin\{tabular\*?\}(?:\{[^}]*\})?(?:\{([^}]*)\})?(.*?)\\end\{tabular\*?\}`)
	texMathEnvRegex  = regexp.MustCompile(`(?is)\\begin\{(equation|align|gather|multline|eqnarray)\*?\}(.*?)\\end\{(equation|align|gather|multline|eqnarray)\*?\}`)
	texDisplayMathRe = regexp.MustCompile(`(?is)\\\[(.*?)\\\]|\$\$(.*?)\$\$`)
	texAbstractRegex = regexp.MustCompile(`(?is)\\begin\{abstract\}(.*?)\\end\{abstract\}`)
	texIncludeImgRe  = regexp.MustCompile(`(?is)\\includegraphics(?:\s*\[[^\]]*\])?\s*\{([^}]+)\}`)
	texFigureRegex   = regexp.MustCompile(`(?is)\\begin\{figure\*?\}(?:\[[^\]]*\])?(.*?)\\end\{figure\*?\}`)
	texCaptionCmdRe  = regexp.MustCompile(`\\caption\*?\s*\{`)
	texCenterRegex   = regexp.MustCompile(`(?is)\\begin\{center\}(.*?)\\end\{center\}`)
	texFlushRightRe  = regexp.MustCompile(`(?is)\\begin\{flushright\}(.*?)\\end\{flushright\}`)
	texQuoteRegex    = regexp.MustCompile(`(?is)\\begin\{(?:quote|quotation)\}(.*?)\\end\{(?:quote|quotation)\}`)
	texTheoremRegex  = regexp.MustCompile(`(?is)\\begin\{(theorem|lemma|proposition|corollary|definition|remark|example|proof)\}(?:\[([^\]]*)\])?(.*?)\\end\{(theorem|lemma|proposition|corollary|definition|remark|example|proof)\}`)
	texListEnvRegex  = regexp.MustCompile(`(?is)\\begin\{(itemize|enumerate|description)\}(.*?)\\end\{(itemize|enumerate|description)\}`)
	texSectionCmdRe  = regexp.MustCompile(`\\(part|chapter|section|subsection|subsubsection)\*?\s*(?:\[[^\]]*\])?\s*\{`)
	texMacroDropRe   = regexp.MustCompile(`\\(?:maketitle|tableofcontents|newpage|clearpage|cleardoublepage|noindent|centering|raggedright|raggedleft|smallskip|medskip|bigskip|vfill|hfill|label\{[^}]*\}|ref\{[^}]*\}|cite(?:\[[^\]]*\])?\{[^}]*\}|bibliographystyle\{[^}]*\}|bibliography\{[^}]*\})`)
	texRuleCleanRe   = regexp.MustCompile(`\\(?:hline|toprule|midrule|bottomrule|cline\{[^}]*\})`)
	texBlankSplitRe  = regexp.MustCompile(`\n\s*\n`)
	texTitleCmdRe    = regexp.MustCompile(`\\title\*?\s*(?:\[[^\]]*\])?\s*\{`)
	texAuthorCmdRe   = regexp.MustCompile(`\\author\*?\s*(?:\[[^\]]*\])?\s*\{`)
	texDateCmdRe     = regexp.MustCompile(`\\date\*?\s*(?:\[[^\]]*\])?\s*\{`)
)

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	source, err := readTeXDocument(filePath)
	if err != nil {
		return nil, err
	}
	meta, _ := p.parseMetaAndSections(filePath, source)
	return meta, nil
}

func (p *Parser) parseMetaAndSections(filePath, source string) (*ebookparse.BookMetadata, []texSection) {
	title := cleanTeXInline(extractTeXCommandArg(source, "title"))
	author := cleanTeXInline(extractTeXCommandArg(source, "author"))
	date := cleanTeXInline(extractTeXCommandArg(source, "date"))

	sections := extractSections(source, title)
	if title == "" {
		if len(sections) > 0 && sections[0].Title != "" && sections[0].Title != "Document" && sections[0].Title != ebookparse.TitleFromPath(filePath) {
			title = sections[0].Title
		} else {
			title = ebookparse.TitleFromPath(filePath)
		}
	}

	desc := ""
	if m := texAbstractRegex.FindStringSubmatch(source); len(m) >= 2 {
		desc = ebookparse.TruncateRunes(latexTextOnly(m[1]), 500, "...")
	} else if len(sections) > 0 {
		desc = ebookparse.TruncateRunes(stripHTMLTags(sections[0].Content), 240, "...")
	}

	meta := &ebookparse.BookMetadata{
		Title:       title,
		Author:      author,
		Description: desc,
		Date:        date,
	}
	metaJSON, _ := jsonx.MarshalString(map[string]any{
		"title":       meta.Title,
		"creator":     meta.Author,
		"description": meta.Description,
		"date":        meta.Date,
		"format":      "tex",
	})
	meta.MetadataJSON = metaJSON

	images, _ := p.ListImages(filePath)
	if len(images) > 0 {
		if coverData, err := p.GetAsset(filePath, images[0]); err == nil && len(coverData) > 0 {
			meta.CoverData = coverData
			meta.CoverType = ebookparse.NormalizeImageMIME(images[0], coverData)
		}
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged, sections
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	source, err := readTeXDocument(filePath)
	if err != nil {
		return nil, err
	}
	fallbackTitle := ebookparse.TitleFromPath(filePath)
	if explicit := cleanTeXInline(extractTeXCommandArg(source, "title")); explicit != "" {
		fallbackTitle = explicit
	}
	sections := extractSections(source, fallbackTitle)
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for index, section := range sections {
		title := strings.TrimSpace(section.Title)
		if title == "" {
			title = fmt.Sprintf("Section %d", index+1)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: "section:" + strconv.Itoa(index),
			Index:       index,
		})
	}
	if len(chapters) == 0 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       fallbackTitle,
			ContentPath: "section:0",
			Index:       0,
		})
	}
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	source, err := readTeXDocument(filePath)
	if err != nil {
		return nil, err
	}
	meta, sections := p.parseMetaAndSections(filePath, source)
	chapters := make([]ebookparse.ChapterData, 0, max(1, len(sections)))
	if len(sections) == 0 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       meta.Title,
			Content:     latexBodyToHTML(extractDocumentBody(source)),
			ContentPath: "section:0",
			Index:       0,
		})
	} else {
		for index, sec := range sections {
			chapters = append(chapters, ebookparse.ChapterData{
				Title:       sec.Title,
				Content:     sec.Content,
				ContentPath: "section:" + strconv.Itoa(index),
				Index:       index,
			})
		}
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	source, err := readTeXDocument(filePath)
	if err != nil {
		return "", err
	}
	sections := extractSections(source, ebookparse.TitleFromPath(filePath))
	if strings.HasPrefix(contentPath, "section:") {
		index, err := strconv.Atoi(strings.TrimPrefix(contentPath, "section:"))
		if err != nil || index < 0 || index >= len(sections) {
			return "", fmt.Errorf("tex section %q not found", contentPath)
		}
		return sections[index].Content, nil
	}
	if len(sections) > 0 {
		return sections[0].Content, nil
	}
	return latexBodyToHTML(extractDocumentBody(source)), nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	baseDir := filepath.Dir(filePath)
	targetPath, _, _ := strings.Cut(assetPath, "?")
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
		// Try standard image extensions if LaTeX omitted extension in \includegraphics{chart}.
		if filepath.Ext(safeTarget) == "" {
			for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg"} {
				if alt, oerr := os.Open(safeTarget + ext); oerr == nil {
					defer alt.Close()
					return ebookparse.ReadAllLimit(alt, constants.MaxArchiveAssetSize)
				}
			}
		}
		return nil, err
	}
	defer f.Close()
	return ebookparse.ReadAllLimit(f, constants.MaxArchiveAssetSize)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	source, err := readTeXDocument(filePath)
	if err != nil {
		return nil, err
	}
	baseDir := filepath.Dir(filePath)
	seen := make(map[string]bool)
	var images []string

	// Collect images referenced via \includegraphics in document order first (if file exists locally).
	for _, m := range texIncludeImgRe.FindAllStringSubmatch(source, -1) {
		if len(m) < 2 {
			continue
		}
		rawRef := strings.TrimSpace(m[1])
		if rawRef == "" {
			continue
		}
		resolved := rawRef
		safe, err := localfs.SafeJoin(baseDir, filepath.FromSlash(rawRef))
		if err != nil {
			continue
		}
		if _, serr := os.Stat(safe); serr != nil && filepath.Ext(safe) == "" {
			for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg"} {
				if _, aerr := os.Stat(safe + ext); aerr == nil {
					resolved = rawRef + ext
					break
				}
			}
		}
		if _, serr := localfs.SafeJoin(baseDir, filepath.FromSlash(resolved)); serr == nil {
			norm := filepath.ToSlash(resolved)
			if !seen[norm] {
				if _, aerr := os.Stat(filepath.Join(baseDir, filepath.FromSlash(norm))); aerr == nil {
					seen[norm] = true
					images = append(images, norm)
				}
			}
		}
	}

	entries, err := os.ReadDir(baseDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			switch ext {
			case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".svg":
				if !seen[entry.Name()] {
					seen[entry.Name()] = true
					images = append(images, entry.Name())
				}
			}
		}
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func readTeXDocument(filePath string) (string, error) {
	absRoot, err := filepath.Abs(filePath)
	if err != nil {
		absRoot = filePath
	}
	baseDir := filepath.Dir(absRoot)
	visited := map[string]bool{absRoot: true}
	return readTeXRecursive(absRoot, baseDir, visited, 0)
}

func readTeXRecursive(targetPath, baseDir string, visited map[string]bool, depth int) (string, error) {
	f, err := os.Open(targetPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := ebookparse.ReadAllLimit(f, constants.MaxArchiveAssetSize)
	if err != nil {
		return "", err
	}
	declaredCharset := ""
	if m := texPkgInputEnc.FindStringSubmatch(string(data[:min(len(data), 4096)])); len(m) >= 2 {
		opt := strings.ToLower(strings.TrimSpace(m[1]))
		if strings.Contains(opt, "latin1") {
			declaredCharset = "iso-8859-1"
		} else if strings.Contains(opt, "cp1252") || strings.Contains(opt, "ansinew") {
			declaredCharset = "windows-1252"
		} else if strings.Contains(opt, "cp1251") {
			declaredCharset = "windows-1251"
		}
	}
	text := ebookparse.DecodeText(data, declaredCharset)
	text = stripTeXComments(text)
	if depth >= 4 {
		return text, nil
	}

	return texInputRegex.ReplaceAllStringFunc(text, func(call string) string {
		m := texInputRegex.FindStringSubmatch(call)
		if len(m) < 2 {
			return ""
		}
		incRef := strings.TrimSpace(m[1])
		if filepath.Ext(incRef) == "" {
			incRef += ".tex"
		}
		incPath, err := localfs.SafeJoin(baseDir, filepath.FromSlash(incRef))
		if err != nil {
			return ""
		}
		absInc, err := filepath.Abs(incPath)
		if err != nil || visited[absInc] {
			return ""
		}
		visited[absInc] = true
		sub, err := readTeXRecursive(absInc, baseDir, visited, depth+1)
		if err != nil {
			return ""
		}
		return "\n" + sub + "\n"
	}), nil
}

// stripTeXComments strips % line comments while preserving escaped \% and verbatim/lstlisting environments.
func stripTeXComments(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	var out strings.Builder
	inVerbatim := false
	for i, line := range lines {
		lower := strings.ToLower(line)
		if strings.Contains(lower, `\begin{verbatim}`) || strings.Contains(lower, `\begin{lstlisting}`) {
			inVerbatim = true
		}
		if inVerbatim {
			out.WriteString(line)
			if strings.Contains(lower, `\end{verbatim}`) || strings.Contains(lower, `\end{lstlisting}`) {
				inVerbatim = false
			}
		} else {
			cut := -1
			for j := 0; j < len(line); j++ {
				if line[j] == '%' {
					// Count consecutive preceding backslashes.
					slashes := 0
					for k := j - 1; k >= 0 && line[k] == '\\'; k-- {
						slashes++
					}
					if slashes%2 == 0 {
						cut = j
						break
					}
				}
			}
			if cut >= 0 {
				out.WriteString(line[:cut])
			} else {
				out.WriteString(line)
			}
		}
		if i+1 < len(lines) {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

var texCmdRegexCache sync.Map

// extractTeXCommandArg finds \cmd{...} and returns balanced brace content, supporting nested braces.
func extractTeXCommandArg(src, cmd string) string {
	var pattern *regexp.Regexp
	switch cmd {
	case "title":
		pattern = texTitleCmdRe
	case "author":
		pattern = texAuthorCmdRe
	case "date":
		pattern = texDateCmdRe
	default:
		if cached, ok := texCmdRegexCache.Load(cmd); ok {
			pattern = cached.(*regexp.Regexp)
		} else {
			compiled := regexp.MustCompile(`\\` + regexp.QuoteMeta(cmd) + `\*?\s*(?:\[[^\]]*\])?\s*\{`)
			actual, _ := texCmdRegexCache.LoadOrStore(cmd, compiled)
			pattern = actual.(*regexp.Regexp)
		}
	}
	loc := pattern.FindStringIndex(src)
	if loc == nil {
		return ""
	}
	arg, _, ok := readBalancedBraces(src, loc[1]-1)
	if !ok {
		return ""
	}
	return arg
}

func readBalancedBraces(s string, openPos int) (inner string, endPos int, ok bool) {
	if openPos < 0 || openPos >= len(s) || s[openPos] != '{' {
		return "", openPos, false
	}
	depth := 0
	for i := openPos; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '{' {
			depth++
		} else if s[i] == '}' {
			depth--
			if depth == 0 {
				return s[openPos+1 : i], i + 1, true
			}
		}
	}
	return "", openPos, false
}

func extractDocumentBody(source string) string {
	if m := texDocEnvRegex.FindStringSubmatch(source); len(m) >= 2 {
		return m[1]
	}
	return source
}

type secMatch struct {
	start    int
	argEnd   int
	cmdLevel string
	titleRaw string
}

func findTopLevelSections(body string) []secMatch {
	locs := texSectionCmdRe.FindAllStringSubmatchIndex(body, -1)
	var matches []secMatch
	for _, loc := range locs {
		if len(loc) < 4 {
			continue
		}
		cmd := strings.ToLower(body[loc[2]:loc[3]])
		if cmd != "part" && cmd != "chapter" && cmd != "section" {
			continue
		}
		titleRaw, endPos, ok := readBalancedBraces(body, loc[1]-1)
		if !ok {
			continue
		}
		matches = append(matches, secMatch{
			start:    loc[0],
			argEnd:   endPos,
			cmdLevel: cmd,
			titleRaw: titleRaw,
		})
	}
	return matches
}

func extractSections(source string, fallbackTitle string) []texSection {
	body := extractDocumentBody(source)
	matches := findTopLevelSections(body)
	if len(matches) == 0 {
		htmlContent := latexBodyToHTML(body)
		title := fallbackTitle
		if title == "" {
			title = "Document"
		}
		return []texSection{{Title: title, Content: htmlContent}}
	}

	sections := make([]texSection, 0, len(matches)+1)
	if lead := strings.TrimSpace(body[:matches[0].start]); lead != "" {
		leadHTML := latexBodyToHTML(lead)
		if stripHTMLTags(leadHTML) != "" {
			title := fallbackTitle
			if title == "" {
				title = "Introduction"
			}
			sections = append(sections, texSection{Title: title, Content: leadHTML})
		}
	}

	for i, m := range matches {
		end := len(body)
		if i+1 < len(matches) {
			end = matches[i+1].start
		}
		title := cleanTeXInline(m.titleRaw)
		if title == "" {
			title = fmt.Sprintf("Section %d", i+1)
		}
		secBody := body[m.argEnd:end]
		secHTML := latexSectionToHTML(title, m.cmdLevel, secBody)
		sections = append(sections, texSection{Title: title, Content: secHTML})
	}

	return sections
}

func latexSectionToHTML(title, level, body string) string {
	headingTag := "h2"
	if level == "part" || level == "chapter" {
		headingTag = "h1"
	}
	content := latexBodyToHTML(body)
	inner := strings.TrimPrefix(content, "<article>")
	inner = strings.TrimSuffix(inner, "</article>")
	return fmt.Sprintf("<article><%s>%s</%s>%s</article>", headingTag, html.EscapeString(title), headingTag, inner)
}

func latexBodyToHTML(body string) string {
	s := strings.TrimSpace(body)
	if s == "" {
		return "<article></article>"
	}

	// Preserve code/verbatim and math environments before text transforms.
	var placeholders []string
	stash := func(renderedHTML string) string {
		id := len(placeholders)
		placeholders = append(placeholders, renderedHTML)
		return fmt.Sprintf("\n\n__NOVELHUB_TEX_BLOCK_%d__\n\n", id)
	}

	s = texVerbatimRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texVerbatimRegex.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		return stash(`<pre><code>` + html.EscapeString(strings.Trim(sub[2], "\r\n")) + `</code></pre>`)
	})

	s = texTabularRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texTabularRegex.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		return stash(renderTabularHTML(sub[2]))
	})

	s = texMathEnvRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texMathEnvRegex.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		return stash(`<div class="tex-math" style="text-align:center;margin:1rem 0;font-family:serif;"><code>` + html.EscapeString(strings.TrimSpace(sub[2])) + `</code></div>`)
	})

	s = texDisplayMathRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := texDisplayMathRe.FindStringSubmatch(m)
		expr := ""
		if len(sub) >= 3 {
			if sub[1] != "" {
				expr = sub[1]
			} else {
				expr = sub[2]
			}
		}
		return stash(`<div class="tex-math" style="text-align:center;margin:1rem 0;font-family:serif;"><code>` + html.EscapeString(strings.TrimSpace(expr)) + `</code></div>`)
	})

	// Convert figure environments into structured HTML blocks.
	s = texFigureRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texFigureRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		inner := sub[1]
		var fig strings.Builder
		fig.WriteString(`<figure style="text-align: center; margin: 1.5rem 0;">`)
		if imgMatch := texIncludeImgRe.FindStringSubmatch(inner); len(imgMatch) >= 2 {
			fig.WriteString(`<img src="`)
			fig.WriteString(html.EscapeString(strings.TrimSpace(imgMatch[1])))
			fig.WriteString(`" style="max-width: 100%; height: auto;" />`)
		}
		if capArg := extractArgForRegex(inner, texCaptionCmdRe); capArg != "" {
			fig.WriteString(`<figcaption style="font-size: 0.9em; color: #666; margin-top: 0.5rem;">`)
			fig.WriteString(convertInlineFormatting(capArg))
			fig.WriteString(`</figcaption>`)
		}
		fig.WriteString(`</figure>`)
		return stash(fig.String())
	})

	s = texIncludeImgRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := texIncludeImgRe.FindStringSubmatch(m)
		if len(sub) >= 2 {
			return stash(`<figure style="text-align: center; margin: 1rem 0;"><img src="` + html.EscapeString(strings.TrimSpace(sub[1])) + `" style="max-width: 100%; height: auto;" /></figure>`)
		}
		return ""
	})

	s = texAbstractRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texAbstractRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return stash(`<section class="tex-abstract"><h3>Abstract</h3>` + wrapTeXParagraphs(sub[1]) + `</section>`)
	})

	s = texTheoremRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texTheoremRegex.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		label := strings.ToUpper(sub[1][:1]) + sub[1][1:]
		if opt := strings.TrimSpace(sub[2]); opt != "" {
			label += " (" + cleanTeXInline(opt) + ")"
		}
		return stash(`<blockquote class="tex-theorem"><p><b>` + html.EscapeString(label) + `.</b></p>` + wrapTeXParagraphs(sub[3]) + `</blockquote>`)
	})

	s = texCenterRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texCenterRegex.FindStringSubmatch(m)
		if len(sub) >= 2 {
			return stash(`<div align="center">` + wrapTeXParagraphs(sub[1]) + `</div>`)
		}
		return m
	})

	s = texFlushRightRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := texFlushRightRe.FindStringSubmatch(m)
		if len(sub) >= 2 {
			return stash(`<div align="right">` + wrapTeXParagraphs(sub[1]) + `</div>`)
		}
		return m
	})

	s = texQuoteRegex.ReplaceAllStringFunc(s, func(m string) string {
		sub := texQuoteRegex.FindStringSubmatch(m)
		if len(sub) >= 2 {
			return stash(`<blockquote>` + wrapTeXParagraphs(sub[1]) + `</blockquote>`)
		}
		return m
	})

	// Handle nested/flat itemize, enumerate, and description lists cleanly.
	for i := 0; i < 3; i++ {
		if !texListEnvRegex.MatchString(s) {
			break
		}
		s = texListEnvRegex.ReplaceAllStringFunc(s, func(m string) string {
			sub := texListEnvRegex.FindStringSubmatch(m)
			if len(sub) < 3 {
				return m
			}
			return stash(renderTeXList(strings.ToLower(sub[1]), sub[2]))
		})
	}

	// Render subsection / subsubsection headings as block placeholders.
	s = replaceCommandWithBalancedArg(s, texSectionCmdRe, func(cmd string, arg string) string {
		title := convertInlineFormatting(arg)
		tag := "h3"
		switch strings.ToLower(cmd) {
		case "subsubsection":
			tag = "h4"
		case "section":
			tag = "h2"
		case "chapter", "part":
			tag = "h1"
		}
		return stash("<" + tag + ">" + title + "</" + tag + ">")
	})

	rendered := wrapTeXParagraphs(s)
	for i, ph := range placeholders {
		token := fmt.Sprintf("__NOVELHUB_TEX_BLOCK_%d__", i)
		rendered = strings.ReplaceAll(rendered, "<p>"+token+"</p>", ph)
		rendered = strings.ReplaceAll(rendered, token, ph)
	}
	return `<article>` + rendered + `</article>`
}

func renderTeXList(kind, body string) string {
	if kind == "description" {
		parts := strings.Split(body, `\item`)
		var out strings.Builder
		out.WriteString("<dl>")
		for _, item := range parts[1:] {
			trimmed := strings.TrimSpace(item)
			term := ""
			if strings.HasPrefix(trimmed, "[") {
				if closeIdx := strings.IndexByte(trimmed, ']'); closeIdx > 0 {
					term = strings.TrimSpace(trimmed[1:closeIdx])
					trimmed = strings.TrimSpace(trimmed[closeIdx+1:])
				}
			}
			if term != "" {
				out.WriteString("<dt><b>" + convertInlineFormatting(term) + "</b></dt>")
			}
			if trimmed != "" {
				out.WriteString("<dd>" + convertInlineFormatting(trimmed) + "</dd>")
			}
		}
		out.WriteString("</dl>")
		return out.String()
	}

	tag := "ul"
	if kind == "enumerate" {
		tag = "ol"
	}
	parts := strings.Split(body, `\item`)
	var out strings.Builder
	out.WriteString("<" + tag + ">")
	for _, item := range parts[1:] {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		out.WriteString("<li>" + convertInlineFormatting(trimmed) + "</li>")
	}
	out.WriteString("</" + tag + ">")
	return out.String()
}

func renderTabularHTML(body string) string {
	clean := texRuleCleanRe.ReplaceAllString(body, "")
	rows := strings.Split(clean, `\\`)
	var out strings.Builder
	out.WriteString(`<div style="overflow-x:auto"><table border="1" cellspacing="0" cellpadding="6" style="border-collapse:collapse;width:100%">`)
	for rowIdx, row := range rows {
		rTrim := strings.TrimSpace(row)
		if rTrim == "" {
			continue
		}
		cells := splitUnescapedAmp(rTrim)
		out.WriteString("<tr>")
		tag := "td"
		if rowIdx == 0 {
			tag = "th"
		}
		for _, cell := range cells {
			out.WriteString("<" + tag + ">" + convertInlineFormatting(strings.TrimSpace(cell)) + "</" + tag + ">")
		}
		out.WriteString("</tr>")
	}
	out.WriteString("</table></div>")
	return out.String()
}

func splitUnescapedAmp(row string) []string {
	var cells []string
	start := 0
	for i := 0; i < len(row); i++ {
		if row[i] == '&' {
			slashes := 0
			for k := i - 1; k >= 0 && row[k] == '\\'; k-- {
				slashes++
			}
			if slashes%2 == 0 {
				cells = append(cells, row[start:i])
				start = i + 1
			}
		}
	}
	cells = append(cells, row[start:])
	return cells
}

func wrapTeXParagraphs(raw string) string {
	blocks := texBlankSplitRe.Split(strings.TrimSpace(raw), -1)
	var out strings.Builder
	for _, block := range blocks {
		b := strings.TrimSpace(block)
		if b == "" {
			continue
		}
		if strings.HasPrefix(b, "__NOVELHUB_TEX_BLOCK_") && strings.HasSuffix(b, "__") && !strings.Contains(b, "\n") {
			out.WriteString(b)
			continue
		}
		// Handle blocks mixing placeholders and prose lines.
		bLines := strings.Split(b, "\n")
		var prose strings.Builder
		flushProse := func() {
			text := strings.TrimSpace(prose.String())
			if text == "" {
				prose.Reset()
				return
			}
			formatted := convertInlineFormatting(text)
			if formatted != "" {
				out.WriteString("<p>")
				out.WriteString(formatted)
				out.WriteString("</p>")
			}
			prose.Reset()
		}
		for _, ln := range bLines {
			t := strings.TrimSpace(ln)
			if t == "" {
				continue
			}
			if strings.HasPrefix(t, "__NOVELHUB_TEX_BLOCK_") && strings.HasSuffix(t, "__") {
				flushProse()
				out.WriteString(t)
				continue
			}
			if prose.Len() > 0 {
				prose.WriteByte(' ')
			}
			prose.WriteString(t)
		}
		flushProse()
	}
	return out.String()
}

func replaceCommandWithBalancedArg(s string, re *regexp.Regexp, fn func(cmd, arg string) string) string {
	var out strings.Builder
	pos := 0
	for {
		loc := re.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			out.WriteString(s[pos:])
			break
		}
		absStart := pos + loc[0]
		absBrace := pos + loc[1] - 1
		cmd := ""
		if len(loc) >= 4 && loc[2] >= 0 && loc[3] >= 0 {
			cmd = s[pos+loc[2] : pos+loc[3]]
		}
		arg, afterBrace, ok := readBalancedBraces(s, absBrace)
		if !ok {
			out.WriteString(s[pos : absBrace+1])
			pos = absBrace + 1
			continue
		}
		out.WriteString(s[pos:absStart])
		out.WriteString(fn(cmd, arg))
		pos = afterBrace
	}
	return out.String()
}

func extractArgForRegex(s string, re *regexp.Regexp) string {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return ""
	}
	arg, _, ok := readBalancedBraces(s, loc[1]-1)
	if !ok {
		return ""
	}
	return arg
}

var (
	inlineCmdRe      = regexp.MustCompile(`\\(textbf|mathbf|bfseries|textit|emph|mathit|itshape|underline|texttt|textsc|sout|text|footnote)\s*\{`)
	hrefCmdRe        = regexp.MustCompile(`\\href\s*\{`)
	urlCmdRe         = regexp.MustCompile(`\\url\s*\{`)
	accentReplaceTbl = strings.NewReplacer(
		`\'{a}`, "á", `\'a`, "á", `\'{e}`, "é", `\'e`, "é", `\'{i}`, "í", `\'i`, "í", `\'{o}`, "ó", `\'o`, "ó", `\'{u}`, "ú", `\'u`, "ú",
		`\'{A}`, "Á", `\'A`, "Á", `\'{E}`, "É", `\'E`, "É", `\'{O}`, "Ó", `\'O`, "Ó", `\'{U}`, "Ú", `\'U`, "Ú",
		"\\`{a}", "à", "\\`a", "à", "\\`{e}", "è", "\\`e", "è", "\\`{i}", "ì", "\\`i", "ì", "\\`{o}", "ò", "\\`o", "ò", "\\`{u}", "ù", "\\`u", "ù",
		`\^{a}`, "â", `\^a`, "â", `\^{e}`, "ê", `\^e`, "ê", `\^{o}`, "ô", `\^o`, "ô",
		`\"{a}`, "ä", `\"a`, "ä", `\"{o}`, "ö", `\"o`, "ö", `\"{u}`, "ü", `\"u`, "ü", `\"{A}`, "Ä", `\"A`, "Ä", `\"{O}`, "Ö", `\"O`, "Ö", `\"{U}`, "Ü", `\"U`, "Ü",
		`\~{n}`, "ñ", `\~n`, "ñ", `\~{a}`, "ã", `\~a`, "ã", `\~{o}`, "õ", `\~o`, "õ",
		`\c{c}`, "ç", `\c{C}`, "Ç", `\ss`, "ß", `\ae`, "æ", `\AE`, "Æ", `\oe`, "œ", `\OE`, "Œ",
		`\LaTeX`, "LaTeX", `\TeX`, "TeX",
		`\&`, "&", `\%`, "%", `\$`, "$", `\#`, "#", `\_`, "_", `\{`, "{", `\}`, "}",
	)
)

func convertInlineFormatting(input string) string {
	s := texMacroDropRe.ReplaceAllString(input, "")
	s = strings.ReplaceAll(s, `\\`, "\n")
	s = accentReplaceTbl.Replace(s)
	s = strings.ReplaceAll(s, "---", "—")
	s = strings.ReplaceAll(s, "--", "–")
	s = strings.ReplaceAll(s, "``", "“")
	s = strings.ReplaceAll(s, "''", "”")
	s = strings.ReplaceAll(s, "~", "\u00a0")

	var links []string
	stashLink := func(rendered string) string {
		id := len(links)
		links = append(links, rendered)
		return fmt.Sprintf("__TEX_INL_%d__", id)
	}

	s = replaceHrefCommands(s, stashLink)
	s = replaceCommandWithBalancedArg(s, urlCmdRe, func(_ string, urlStr string) string {
		trimmed := strings.TrimSpace(urlStr)
		return stashLink(fmt.Sprintf(`<a href="%s" rel="noopener noreferrer">%s</a>`, html.EscapeString(safeTeXURL(trimmed)), html.EscapeString(trimmed)))
	})

	// Escape plain text first, then expand formatting commands recursively.
	s = convertInlineWithNesting(s, 0)
	s = strings.ReplaceAll(s, "\n", "<br />")

	for i, lnk := range links {
		token := fmt.Sprintf("__TEX_INL_%d__", i)
		s = strings.ReplaceAll(s, token, lnk)
	}
	return s
}

func replaceHrefCommands(s string, stashLink func(string) string) string {
	var out strings.Builder
	pos := 0
	for {
		loc := hrefCmdRe.FindStringIndex(s[pos:])
		if loc == nil {
			out.WriteString(s[pos:])
			break
		}
		absStart := pos + loc[0]
		urlBrace := pos + loc[1] - 1
		rawURL, afterURL, ok1 := readBalancedBraces(s, urlBrace)
		if !ok1 {
			out.WriteString(s[pos : urlBrace+1])
			pos = urlBrace + 1
			continue
		}
		// Skip optional whitespace between {url} and {label}.
		labelBrace := afterURL
		for labelBrace < len(s) && (s[labelBrace] == ' ' || s[labelBrace] == '\t' || s[labelBrace] == '\r' || s[labelBrace] == '\n') {
			labelBrace++
		}
		rawLabel, afterLabel, ok2 := readBalancedBraces(s, labelBrace)
		if !ok2 {
			safeHref := safeTeXURL(strings.TrimSpace(rawURL))
			rendered := fmt.Sprintf(`<a href="%s" rel="noopener noreferrer">%s</a>`, html.EscapeString(safeHref), html.EscapeString(strings.TrimSpace(rawURL)))
			out.WriteString(s[pos:absStart])
			out.WriteString(stashLink(rendered))
			pos = afterURL
			continue
		}
		safeHref := safeTeXURL(strings.TrimSpace(rawURL))
		labelHTML := convertInlineWithNesting(rawLabel, 1)
		rendered := fmt.Sprintf(`<a href="%s" rel="noopener noreferrer">%s</a>`, html.EscapeString(safeHref), labelHTML)
		out.WriteString(s[pos:absStart])
		out.WriteString(stashLink(rendered))
		pos = afterLabel
	}
	return out.String()
}

func convertInlineWithNesting(s string, depth int) string {
	if depth > 6 {
		return html.EscapeString(s)
	}
	var out strings.Builder
	pos := 0
	for {
		loc := inlineCmdRe.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			out.WriteString(html.EscapeString(s[pos:]))
			break
		}
		absStart := pos + loc[0]
		absBrace := pos + loc[1] - 1
		cmd := strings.ToLower(s[pos+loc[2] : pos+loc[3]])
		arg, afterBrace, ok := readBalancedBraces(s, absBrace)
		if !ok {
			out.WriteString(html.EscapeString(s[pos : absBrace+1]))
			pos = absBrace + 1
			continue
		}
		out.WriteString(html.EscapeString(s[pos:absStart]))
		inner := convertInlineWithNesting(arg, depth+1)
		switch cmd {
		case "textbf", "mathbf", "bfseries":
			out.WriteString("<b>" + inner + "</b>")
		case "textit", "emph", "mathit", "itshape":
			out.WriteString("<i>" + inner + "</i>")
		case "underline":
			out.WriteString("<u>" + inner + "</u>")
		case "texttt":
			out.WriteString("<code>" + inner + "</code>")
		case "textsc":
			out.WriteString(`<span style="font-variant: small-caps;">` + inner + "</span>")
		case "sout":
			out.WriteString("<s>" + inner + "</s>")
		case "footnote":
			out.WriteString(` <span class="tex-footnote">(` + inner + `)</span>`)
		default:
			out.WriteString(inner)
		}
		pos = afterBrace
	}
	return out.String()
}

func safeTeXURL(u string) string {
	lower := strings.ToLower(strings.TrimSpace(u))
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") || strings.HasPrefix(lower, "data:") {
		return "#"
	}
	return u
}

func cleanTeXInline(value string) string {
	value = htmlTagStripper(convertInlineFormatting(value))
	return ebookparse.CleanChapterTitle(value)
}

func latexTextOnly(raw string) string {
	return stripHTMLTags(latexBodyToHTML(raw))
}

func stripHTMLTags(raw string) string {
	return ebookparse.CleanChapterTitle(htmlTagStripper(raw))
}

var htmlStripRegex = regexp.MustCompile(`<[^>]*>`)

func htmlTagStripper(raw string) string {
	return htmlStripRegex.ReplaceAllString(raw, " ")
}
