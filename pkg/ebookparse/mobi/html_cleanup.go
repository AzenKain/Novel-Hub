package mobi

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"novelhub/pkg/ebookparse"
)

var (
	bodyContentRegex        = regexp.MustCompile(`(?is)<body(?:\s[^>]*)?>(.*?)</body>`)
	headBlockRegex          = regexp.MustCompile(`(?is)<head(?:\s[^>]*)?>.*?</head>`)
	scriptBlockRegex        = regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>.*?</script>`)
	styleBlockRegex         = regexp.MustCompile(`(?is)<style(?:\s[^>]*)?>.*?</style>`)
	xmlDeclRegex            = regexp.MustCompile(`(?is)<\?xml[^>]*>`)
	doctypeRegex            = regexp.MustCompile(`(?is)<!DOCTYPE[^>]*>`)
	htmlBodyTagRegex        = regexp.MustCompile(`(?is)</?(html|body)(?:\s[^>]*)?>`)
	htmlTagRegex            = regexp.MustCompile(`(?is)<[^>]+>`)
	emptyParagraphRegex     = regexp.MustCompile(`(?is)<p(?:\s+[a-z][a-z0-9_-]*\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]*))*\s*>(?:\s|&nbsp;|<br\s*/?>)*</p>`)
	headingRegex            = regexp.MustCompile(`(?is)<h([1-3])\b[^>]*>(.*?)</h[1-3]>`)
	headingH4Regex          = regexp.MustCompile(`(?is)<h([1-4])\b[^>]*>(.*?)</h[1-4]>`)
	hgroupSubRegex          = regexp.MustCompile(`(?is)^\s*(?:<p\b[^>]*>(.*?)</p>|</div>|\s)*</hgroup>`)
	fileposLinkRegex        = regexp.MustCompile(`(?is)<a\b[^>]*\bfilepos\s*=\s*["']?([0-9]+)["']?[^>]*>(.*?)</a>`)
	flowImgTagRegex         = regexp.MustCompile(`(?is)<img\b[^>]*\bsrc=["']kindle:flow:([0-9a-z]+)[^"']*["'][^>]*>`)
	kindleImageRegex        = regexp.MustCompile(`(?is)<img\b[^>]*(?:src|href)=["']kindle:[^"']*["'][^>]*>`)
	kindleAttrRegex         = regexp.MustCompile(`(?is)\s+(?:src|href|xlink:href)=["']kindle:[^"']*["']`)
	srcsetAttrRegex         = regexp.MustCompile(`(?is)\s+srcset\s*=\s*(?:"[^"]*"|'[^']*')`)
	kindleRefRegex          = regexp.MustCompile(`(?i)kindle:(?:embed|flow):([0-9a-v]+)(?:\?[^\s"'<>)]*)?`)
	recindexAttrRegex       = regexp.MustCompile(`(?is)\s+recindex=["']?([0-9]+)["']?`)
	brokenAttrTextRegex     = regexp.MustCompile(`(?im)(^|[\s>])(?:[a-z][a-z0-9:_-]{0,31})\s*=\s*(?:"[^"\n<>]{0,160}"|'[^'\n<>]{0,160}')>`)
	escapedEmptyAnchorRegex = regexp.MustCompile(`(?is)&lt;a\b[^&]*&gt;\s*&lt;/a&gt;`)
	pagebreakTagRegex       = regexp.MustCompile(`(?is)<mbp:pagebreak\b[^>]*>(?:\s*</mbp:pagebreak>)?`)
	brPairRegex             = regexp.MustCompile(`(?is)<br\b([^>]*)>\s*</br>`)
	fontSizeTagRegex        = regexp.MustCompile(`(?is)<font\b([^>]*)>`)
	fontSizeAttrRegex       = regexp.MustCompile(`(?is)\bsize\s*=\s*["']?([+-]?\d+)["']?`)
)

func decodeText(data []byte, encoding uint32) string {
	charset := "utf-8"
	if encoding == 1252 {
		charset = "windows-1252"
	} else if encoding != 0 && encoding != 65001 {
		charset = strconv.FormatUint(uint64(encoding), 10)
	}
	return ebookparse.DecodeText(data, charset)
}

func looksLikeHTML(value string) bool {
	probe := value
	if len(probe) > 4096 {
		probe = probe[:4096]
	}
	probe = strings.ToLower(probe)
	return strings.Contains(probe, "<html") ||
		strings.Contains(probe, "<body") ||
		strings.Contains(probe, "<p") ||
		strings.Contains(probe, "<div") ||
		strings.Contains(probe, "<section") ||
		strings.Contains(probe, "<mbp:")
}

// buildAssetLookup creates quick lookup maps from Kindle base32/decimal index to canonical filename.
func buildAssetNameMap(assets []mobiAsset) (byKindle map[int]string, byRecord map[int]string) {
	byKindle = make(map[int]string, len(assets))
	byRecord = make(map[int]string, len(assets))
	for _, a := range assets {
		if a.KindleIndex > 0 {
			byKindle[a.KindleIndex] = a.Name
		}
		if a.RecordIndex > 0 {
			byRecord[a.RecordIndex] = a.Name
		}
	}
	return byKindle, byRecord
}

func inlineFlowResources(value string, flows map[int]string, byKindle, byRecord map[int]string, assets []mobiAsset) string {
	if len(flows) == 0 {
		return value
	}
	return flowImgTagRegex.ReplaceAllStringFunc(value, func(tag string) string {
		m := flowImgTagRegex.FindStringSubmatch(tag)
		if len(m) < 2 {
			return tag
		}
		flowIdx, err := strconv.ParseInt(m[1], 32, 32)
		if err != nil {
			flowIdx, err = strconv.ParseInt(m[1], 16, 32)
		}
		if err != nil {
			return tag
		}
		flowContent, ok := flows[int(flowIdx)]
		if !ok {
			return tag
		}
		// If flow contains an SVG wrapper referencing a kindle:embed cover image, extract concrete <img>.
		if idxMatch := kindleRefRegex.FindStringSubmatch(flowContent); len(idxMatch) >= 2 {
			resolved := resolveKindleEmbedName(idxMatch[1], byKindle, byRecord, assets)
			if resolved != "" {
				return `<img src="` + html.EscapeString(resolved) + `" alt="" />`
			}
		}
		return rewriteMobiImageRefs(flowContent, byKindle, byRecord, assets)
	})
}

func resolveKindleEmbedName(token string, byKindle, byRecord map[int]string, assets []mobiAsset) string {
	// KF8 uses base-32 (0-9, a-v) for kindle:embed IDs!
	idx, err := strconv.ParseInt(token, 32, 32)
	if err != nil || idx <= 0 {
		return fmt.Sprintf("images/kindle-%s.img", strings.ToUpper(token))
	}
	if name, ok := byKindle[int(idx)]; ok {
		return name
	}
	if int(idx) <= len(assets) {
		return assets[int(idx)-1].Name
	}
	return fmt.Sprintf("images/kindle-%04X.img", idx)
}

func rewriteMobiImageRefs(value string, byKindle, byRecord map[int]string, assets []mobiAsset) string {
	value = recindexAttrRegex.ReplaceAllStringFunc(value, func(m string) string {
		sub := recindexAttrRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		recIdx, err := strconv.Atoi(sub[1])
		if err != nil || recIdx <= 0 {
			return m
		}
		if name, ok := byKindle[recIdx]; ok {
			return fmt.Sprintf(` src="%s"`, name)
		}
		if name, ok := byRecord[recIdx]; ok {
			return fmt.Sprintf(` src="%s"`, name)
		}
		if recIdx <= len(assets) {
			return fmt.Sprintf(` src="%s"`, assets[recIdx-1].Name)
		}
		return fmt.Sprintf(` src="images/record-%04d.img"`, recIdx)
	})
	value = kindleRefRegex.ReplaceAllStringFunc(value, func(m string) string {
		lower := strings.ToLower(m)
		if strings.HasPrefix(lower, "kindle:flow:") {
			return m
		}
		sub := kindleRefRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return resolveKindleEmbedName(sub[1], byKindle, byRecord, assets)
	})
	return value
}

func htmlDocumentToReaderHTML(value string) string {
	return htmlDocumentToReaderHTMLWithResources(value, nil, nil)
}

func htmlDocumentToReaderHTMLWithResources(value string, flows map[int]string, assets []mobiAsset) string {
	value = strings.ReplaceAll(value, "\x00", "")
	value = scriptBlockRegex.ReplaceAllString(value, "")
	value = headBlockRegex.ReplaceAllString(value, "")

	matches := bodyContentRegex.FindAllStringSubmatch(value, -1)
	if len(matches) == 1 {
		// Single HTML document with substantive body content: use body directly.
		if readableHTMLTextLength(matches[0][1]) >= 32 || mobiSectionHasImage(matches[0][1]) {
			// Also retain any trailing fragment content immediately after </body></html> if non-empty.
			bodyEnd := bodyContentRegex.FindStringIndex(value)
			if len(bodyEnd) == 2 {
				trailing := htmlFragmentsToReaderHTML(value[bodyEnd[1]:])
				if readableHTMLTextLength(trailing) >= 32 || mobiSectionHasImage(trailing) {
					value = matches[0][1] + "\n" + trailing
				} else {
					value = matches[0][1]
				}
			} else {
				value = matches[0][1]
			}
		} else {
			value = htmlFragmentsToReaderHTML(value)
		}
	} else {
		// Concatenated KF8 XHTML documents or fragments: strip wrappers in place so ALL chapters remain.
		value = htmlFragmentsToReaderHTML(value)
	}

	byKindle, byRecord := buildAssetNameMap(assets)
	value = inlineFlowResources(value, flows, byKindle, byRecord, assets)
	value = rewriteMobiImageRefs(value, byKindle, byRecord, assets)
	value = kindleImageRegex.ReplaceAllString(value, "")
	value = kindleAttrRegex.ReplaceAllString(value, "")
	value = srcsetAttrRegex.ReplaceAllString(value, "")
	value = stripBrokenMobiTextNodes(value)
	value = normalizeLegacyMobiHTML(value)
	value = ebookparse.SanitizeHTMLFragment(value)
	return `<article class="novelhub-mobi">` + strings.TrimSpace(value) + `</article>`
}

func normalizeLegacyMobiHTML(value string) string {
	// Convert <br></br> (double break in HTML5 parsers!) to self-closing <br />.
	return brPairRegex.ReplaceAllString(value, "<br$1 />")
}

func splitMobiSections(readerHTML string, fallbackTitle string) []mobiSection {
	inner := articleInnerHTML(readerHTML)
	if sections := splitMobiSectionsByHeadings(inner, headingRegex, fallbackTitle); len(sections) > 0 {
		return finalizeMobiSections(sections)
	}
	if sections := splitMobiSectionsByHeadings(inner, headingH4Regex, fallbackTitle); len(sections) > 0 {
		return finalizeMobiSections(sections)
	}
	if sections := splitMobiSectionsByFilepos(inner, fallbackTitle); len(sections) > 0 {
		return finalizeMobiSections(sections)
	}
	if sections := splitMobiSectionsByPagebreak(inner, fallbackTitle); len(sections) > 0 {
		return finalizeMobiSections(sections)
	}
	return []mobiSection{{
		Title:   fallbackTitle,
		Content: normalizeMobiSectionHTML(`<article class="novelhub-mobi">` + stripPagebreaks(inner) + `</article>`),
	}}
}

func finalizeMobiSections(sections []mobiSection) []mobiSection {
	for i := range sections {
		sections[i].Content = normalizeMobiSectionHTML(stripPagebreaks(sections[i].Content))
	}
	return sections
}

func stripPagebreaks(value string) string {
	return pagebreakTagRegex.ReplaceAllString(value, "")
}

func splitMobiSectionsByHeadings(inner string, re *regexp.Regexp, fallbackTitle string) []mobiSection {
	matches := re.FindAllStringSubmatchIndex(inner, -1)
	if len(matches) < 2 {
		return nil
	}

	all := make([]mobiSection, 0, len(matches)+1)

	firstStart := mobiNormalizeHeadingStart(inner, matches[0][0])
	// Preserve meaningful front matter before the first heading (e.g., cover/title page image).
	if firstStart > 0 {
		lead := strings.TrimSpace(inner[:firstStart])
		if readableHTMLTextLength(lead) >= 32 || mobiSectionHasImage(lead) {
			leadTitle := fallbackTitle
			if strings.TrimSpace(leadTitle) == "" {
				leadTitle = "Cover"
			}
			all = append(all, mobiSection{
				Title:   leadTitle,
				Content: `<article class="novelhub-mobi">` + lead + `</article>`,
			})
		}
	}

	contentEnd := len(inner)
	for index, match := range matches {
		if len(match) < 6 || match[4] < 0 || match[5] < 0 {
			continue
		}
		start := mobiNormalizeHeadingStart(inner, match[0])
		end := contentEnd
		if index+1 < len(matches) {
			nextStart := mobiNormalizeHeadingStart(inner, matches[index+1][0])
			if nextStart > start {
				end = nextStart
			}
		}
		title := cleanHTMLText(inner[match[4]:match[5]])
		// Enrich <hgroup> ordinal headings (e.g. "I" + "A Startling Coincidence" -> "I: A Startling Coincidence").
		if end > match[1] {
			after := inner[match[1]:end]
			if subM := hgroupSubRegex.FindStringSubmatch(after); len(subM) >= 2 {
				if sub := cleanHTMLText(subM[1]); sub != "" && title != "" && !strings.EqualFold(sub, title) {
					title = title + ": " + sub
				}
			}
		}
		if title == "" {
			title = fallbackTitle
		}
		content := strings.TrimSpace(inner[start:end])
		if readableHTMLTextLength(content) < 24 && !mobiSectionHasImage(content) {
			continue
		}
		all = append(all, mobiSection{
			Title:   title,
			Content: `<article class="novelhub-mobi">` + content + `</article>`,
		})
	}
	if len(all) < 2 {
		return nil
	}
	return all
}

func mobiNormalizeHeadingStart(inner string, pos int) int {
	// Include opening <header> / <hgroup> / <section> wrappers immediately preceding a heading if close by.
	probeStart := pos - 240
	if probeStart < 0 {
		probeStart = 0
	}
	probe := inner[probeStart:pos]
	lower := strings.ToLower(probe)
	for _, wrapper := range []string{"<section", "<header", "<hgroup"} {
		if idx := strings.LastIndex(lower, wrapper); idx >= 0 {
			between := strings.TrimSpace(htmlTagRegex.ReplaceAllString(probe[idx:], ""))
			if between == "" {
				return probeStart + idx
			}
		}
	}
	return pos
}

func splitMobiSectionsByPagebreak(inner string, fallbackTitle string) []mobiSection {
	locs := pagebreakTagRegex.FindAllStringIndex(inner, -1)
	if len(locs) == 0 {
		return nil
	}
	bounds := make([][2]int, 0, len(locs)+1)
	prev := 0
	for _, loc := range locs {
		if loc[0] > prev {
			bounds = append(bounds, [2]int{prev, loc[0]})
		}
		prev = loc[1]
	}
	if prev < len(inner) {
		bounds = append(bounds, [2]int{prev, len(inner)})
	}

	sections := make([]mobiSection, 0, len(bounds))
	for _, b := range bounds {
		chunk := strings.TrimSpace(inner[b[0]:b[1]])
		if readableHTMLTextLength(chunk) < 24 && !mobiSectionHasImage(chunk) {
			continue
		}
		title := firstTextLine(chunk)
		if title == "" {
			if len(sections) == 0 && fallbackTitle != "" {
				title = fallbackTitle
			} else {
				title = fmt.Sprintf("Section %d", len(sections)+1)
			}
		}
		sections = append(sections, mobiSection{
			Title:   title,
			Content: `<article class="novelhub-mobi">` + chunk + `</article>`,
		})
	}
	if len(sections) < 2 {
		return nil
	}
	return sections
}

func firstTextLine(htmlChunk string) string {
	stripped := htmlTagRegex.ReplaceAllString(htmlChunk, "\n")
	for _, ln := range strings.Split(stripped, "\n") {
		c := ebookparse.CleanChapterTitle(ln)
		if c == "" {
			continue
		}
		if len([]rune(c)) > 90 {
			c = ebookparse.TruncateRunes(c, 80, "...")
		}
		return c
	}
	return ""
}

type mobiFileposPoint struct {
	Title  string
	Offset int
	Start  int
}

func splitMobiSectionsByFilepos(inner string, fallbackTitle string) []mobiSection {
	matches := fileposLinkRegex.FindAllStringSubmatch(inner, -1)
	if len(matches) < 2 {
		return nil
	}

	points := make([]mobiFileposPoint, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, match := range matches {
		if len(match) < 3 {
			continue
		}
		title := cleanHTMLText(match[2])
		if title == "" {
			continue
		}
		offset, err := strconv.Atoi(strings.TrimLeft(match[1], "0"))
		if err != nil {
			offset = 0
		}
		if offset <= 0 || offset >= len(inner) {
			continue
		}
		start, ok := mobiFileposSectionStart(inner, offset, title)
		if !ok {
			continue
		}
		key := strconv.Itoa(start) + "\x00" + strings.ToLower(title)
		if seen[key] {
			continue
		}
		seen[key] = true
		points = append(points, mobiFileposPoint{Title: title, Offset: offset, Start: start})
	}
	if len(points) < 2 {
		return nil
	}

	sort.SliceStable(points, func(i, j int) bool {
		if points[i].Start == points[j].Start {
			return points[i].Offset < points[j].Offset
		}
		return points[i].Start < points[j].Start
	})

	ordered := points[:0]
	lastStart := -1
	for _, point := range points {
		if point.Start <= lastStart {
			continue
		}
		ordered = append(ordered, point)
		lastStart = point.Start
	}
	if len(ordered) < 2 {
		return nil
	}

	sections := make([]mobiSection, 0, len(ordered))
	for index, point := range ordered {
		end := len(inner)
		if index+1 < len(ordered) {
			end = ordered[index+1].Start
		}
		if point.Start < 0 || point.Start >= end || end > len(inner) {
			continue
		}
		title := point.Title
		if title == "" {
			title = fallbackTitle
		}
		content := strings.TrimSpace(inner[point.Start:end])
		if readableHTMLTextLength(content) < 24 && !mobiSectionHasImage(content) {
			continue
		}
		sections = append(sections, mobiSection{
			Title:   title,
			Content: `<article class="novelhub-mobi">` + content + `</article>`,
		})
	}
	if len(sections) < 2 {
		return nil
	}
	return sections
}

func mobiFileposSectionStart(inner string, offset int, title string) (int, bool) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(inner) {
		offset = len(inner)
	}
	start := offset - 4000
	if start < 0 {
		start = 0
	}
	end := offset + 4000
	if end > len(inner) {
		end = len(inner)
	}
	window := inner[start:end]

	if idx, ok := mobiFindTitleMatch(window, title); ok {
		return mobiNormalizeSectionStart(inner, start+idx), true
	}
	return 0, false
}

func mobiFindTitleMatch(window string, title string) (int, bool) {
	title = cleanText(title)
	if title == "" {
		return 0, false
	}
	lowerWindow := strings.ToLower(window)
	lowerTitle := strings.ToLower(title)

	center := len(window) / 2
	best := -1
	bestDistance := len(window) + 1
	searchFrom := 0
	for {
		idx := strings.Index(lowerWindow[searchFrom:], lowerTitle)
		if idx < 0 {
			break
		}
		abs := searchFrom + idx
		if !mobiMatchInsideHref(lowerWindow, abs) {
			dist := abs - center
			if dist < 0 {
				dist = -dist
			}
			if dist < bestDistance {
				best = abs
				bestDistance = dist
			}
		}
		searchFrom = abs + len(lowerTitle)
	}
	if best >= 0 {
		return best, true
	}
	return 0, false
}

func mobiMatchInsideHref(lowerWindow string, index int) bool {
	if index <= 0 {
		return false
	}
	probeStart := index - 240
	if probeStart < 0 {
		probeStart = 0
	}
	probe := lowerWindow[probeStart:index]
	lastOpen := strings.LastIndex(probe, "<a ")
	if lastOpen < 0 {
		return false
	}
	lastClose := strings.LastIndex(probe, "</a>")
	if lastClose > lastOpen {
		return false
	}
	return strings.Contains(probe[lastOpen:], "filepos=") || strings.Contains(probe[lastOpen:], "href=")
}

func mobiSectionHasImage(content string) bool {
	lower := strings.ToLower(content)
	return strings.Contains(lower, "<img") ||
		strings.Contains(lower, "<svg") ||
		strings.Contains(lower, "kindle:embed:") ||
		strings.Contains(lower, "kindle:flow:") ||
		strings.Contains(lower, `src="images/`)
}

func mobiNormalizeSectionStart(inner string, start int) int {
	if start <= 0 {
		return 0
	}
	if start >= len(inner) {
		return len(inner)
	}
	searchStart := start - 320
	if searchStart < 0 {
		searchStart = 0
	}
	probe := inner[searchStart:start]
	lowerProbe := strings.ToLower(probe)

	best := -1
	for _, marker := range []string{"<p", "<h1", "<h2", "<h3", "<h4", "<div"} {
		if idx := strings.LastIndex(lowerProbe, marker); idx >= 0 {
			candidate := searchStart + idx
			if candidate > best {
				best = candidate
			}
		}
	}
	if best >= 0 {
		return best
	}
	if rel := strings.LastIndex(inner[:start], "<"); rel >= 0 && start-rel <= 300 {
		segment := inner[rel:start]
		if !strings.Contains(segment, ">") {
			return rel
		}
	}
	return start
}

func articleInnerHTML(value string) string {
	lower := strings.ToLower(value)
	start := strings.Index(lower, "<article")
	if start < 0 {
		return strings.TrimSpace(value)
	}
	openEnd := strings.Index(value[start:], ">")
	if openEnd < 0 {
		return strings.TrimSpace(value)
	}
	innerStart := start + openEnd + 1
	end := strings.LastIndex(lower, "</article>")
	if end < innerStart {
		end = len(value)
	}
	return strings.TrimSpace(value[innerStart:end])
}

func cleanHTMLText(value string) string {
	value = htmlTagRegex.ReplaceAllString(value, " ")
	return ebookparse.CleanChapterTitle(value)
}

func htmlFragmentsToReaderHTML(value string) string {
	value = xmlDeclRegex.ReplaceAllString(value, "")
	value = doctypeRegex.ReplaceAllString(value, "")
	value = headBlockRegex.ReplaceAllString(value, "")
	value = htmlBodyTagRegex.ReplaceAllString(value, "")
	return value
}

func stripBrokenMobiTextNodes(value string) string {
	matches := htmlTagRegex.FindAllStringIndex(value, -1)
	if len(matches) == 0 {
		return stripBrokenMobiTextFragment(value)
	}

	var out strings.Builder
	out.Grow(len(value))
	last := 0
	for _, match := range matches {
		if match[0] > last {
			out.WriteString(stripBrokenMobiTextFragment(value[last:match[0]]))
		}
		out.WriteString(value[match[0]:match[1]])
		last = match[1]
	}
	if last < len(value) {
		out.WriteString(stripBrokenMobiTextFragment(value[last:]))
	}
	return out.String()
}

func stripBrokenMobiTextFragment(value string) string {
	value = escapedEmptyAnchorRegex.ReplaceAllString(value, "")
	return brokenAttrTextRegex.ReplaceAllStringFunc(value, func(fragment string) string {
		prefixLength := 0
		for prefixLength < len(fragment) {
			switch fragment[prefixLength] {
			case ' ', '\n', '\r', '\t', '>':
				prefixLength++
			default:
				return fragment[:prefixLength]
			}
		}
		return ""
	})
}

func normalizeMobiReaderMarkup(value string) string {
	value = emptyParagraphRegex.ReplaceAllString(value, "")
	return strings.TrimSpace(value)
}

func normalizeMobiSectionHTML(value string) string {
	if strings.TrimSpace(value) == "" {
		return value
	}
	return normalizeMobiReaderMarkup(value)
}

func unsupportedHTML(filePath string, err error) string {
	title := html.EscapeString(ebookparse.TitleFromPath(filePath))
	message := html.EscapeString(err.Error())
	return `<article><h2>` + title + `</h2><p>NovelHub opened this MOBI/AZW file, but this variant uses a MOBI feature that the native reader cannot decode yet.</p><p><strong>Reason:</strong> ` + message + `.</p><p>Attach an EPUB, PDF, TXT, or DOCX copy for full in-browser reading while this parser is expanded.</p></article>`
}

func readableHTMLTextLength(value string) int {
	text := htmlTagRegex.ReplaceAllString(value, " ")
	text = strings.Join(strings.Fields(text), " ")
	return len([]rune(text))
}

func cleanText(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}
