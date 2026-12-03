package pdfdoc

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// InlineSpan preserves inline bold/italic runs within a reflowed paragraph or heading block.
type InlineSpan struct {
	Text   string
	Bold   bool
	Italic bool
}

// Block is a logical line or reflowed paragraph fragment on a page, modeled on pdfcraft::export::layout::Block.
type Block struct {
	Text         string
	Spans        []InlineSpan
	Rect         [4]float64 // overall bbox [x0, y0, x1, y1] in upright page points (y up)
	LastLineRect [4]float64 // last visual line bbox for accurate wrap detection
	FontSize     float64
	Bold         bool
	Italic       bool
	Heading      int // 0=body, 1=h1, 2=h2, 3=h3
	IsBullet     bool
}

// Section represents a semantic chapter/section exported from PDF pages.
type Section struct {
	Title       string
	HTML        string
	PlainText   string
	StartPage   int
	EndPage     int
	ImageAssets []string
}

var bulletRunes = map[rune]bool{
	'•': true, '◦': true, '▪': true, '‣': true, '⁃': true,
	'●': true, '○': true, '■': true, '□': true,
	'\uF0B7': true, '\uF0A7': true,
	'-': true, '–': true, '—': true, '·': true,
}

// ExtractPagesText returns clean reading-order plain text for each page.
func (d *Document) ExtractPagesText() ([]string, error) {
	pageBlocks, _, err := d.extractAllPageBlocks()
	if err != nil {
		return nil, err
	}
	out := make([]string, len(pageBlocks))
	var combined strings.Builder
	for i, blocks := range pageBlocks {
		out[i] = blocksToPlainText(blocks)
		if out[i] != "" {
			combined.WriteString(out[i])
			combined.WriteByte('\n')
		}
	}
	// Surface unattached AcroForm / XFA form values without duplicating values already on pages.
	if len(out) > 0 {
		if formVals := d.ExtractFormAndXFAText(); len(formVals) > 0 {
			existing := combined.String()
			var extra []string
			for _, v := range formVals {
				if !strings.Contains(existing, v) {
					extra = append(extra, v)
				}
			}
			if len(extra) > 0 {
				if strings.TrimSpace(out[0]) != "" {
					out[0] += "\n"
				}
				out[0] += strings.Join(extra, "\n")
			}
		}
	}
	return out, nil
}

// ExtractPlainText returns the full reflowed plain text across the document.
func (d *Document) ExtractPlainText() (string, error) {
	pages, err := d.ExtractPagesText()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, p := range pages {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(p)
	}
	return b.String(), nil
}

// ExtractPlainTextSections returns semantic sections with PlainText only, skipping image decoding/PNG encoding.
func (d *Document) ExtractPlainTextSections() ([]Section, error) {
	pageBlocks, _, err := d.extractAllPageBlocks()
	if err != nil {
		return nil, err
	}
	if len(pageBlocks) == 0 {
		return nil, nil
	}
	ranges := d.computeSectionRanges(len(pageBlocks))
	sections := make([]Section, 0, len(ranges))
	for _, r := range ranges {
		var textBuf strings.Builder
		for p := r.start; p <= r.end && p < len(pageBlocks); p++ {
			for _, blk := range pageBlocks[p] {
				if strings.TrimSpace(blk.Text) == "" {
					continue
				}
				if textBuf.Len() > 0 {
					textBuf.WriteString("\n\n")
				}
				textBuf.WriteString(blk.Text)
			}
		}
		if textBuf.Len() == 0 {
			continue
		}
		title := strings.TrimSpace(r.title)
		if title == "" {
			title = d.pageTitleFromNumber(r.start)
		}
		sections = append(sections, Section{
			Title:     title,
			PlainText: textBuf.String(),
			StartPage: r.start,
			EndPage:   r.end,
		})
	}
	return sections, nil
}

// ExtractSections exports structured HTML + plain text chapters, splitting by Outlines when meaningful.
func (d *Document) ExtractSections() ([]Section, error) {
	pageBlocks, pageImages, pageRules, err := d.extractAllPageBlocksWithRules()
	if err != nil {
		return nil, err
	}
	if len(pageBlocks) == 0 {
		return nil, nil
	}

	// Build image name mapping directly from decoded image dedup keys (immune to skipped/failed images).
	_, imgNameByKey := d.extractImagesWithKeys()

	ranges := d.computeSectionRanges(len(pageBlocks))
	sections := make([]Section, 0, len(ranges))

	for _, r := range ranges {
		var htmlBuf strings.Builder
		var textBuf strings.Builder
		var refs []string
		seenImg := make(map[string]bool)
		inList := false

		closeList := func() {
			if inList {
				htmlBuf.WriteString("</ul>\n")
				inList = false
			}
		}

		for p := r.start; p <= r.end && p < len(pageBlocks); p++ {
			type flowItem struct {
				isImage bool
				table   *detectedPDFTable
				yTop    float64
				blk     Block
				imgName string
			}
			tables, usedBlk := detectRuledTables(pageBlocks[p], pageRules[p])
			var items []flowItem
			for bi, blk := range pageBlocks[p] {
				if usedBlk[bi] {
					continue
				}
				items = append(items, flowItem{yTop: blk.Rect[3], blk: blk})
			}
			for ti := range tables {
				tb := &tables[ti]
				items = append(items, flowItem{yTop: tb.yTop, table: tb})
			}
			for _, pim := range pageImages[p] {
				name := imgNameByKey[imageDedupKey(pim)]
				if name != "" && !seenImg[name] {
					seenImg[name] = true
					refs = append(refs, name)
					items = append(items, flowItem{isImage: true, yTop: pim.Rect[3], imgName: name})
				}
			}
			// Interleave images and tables near their vertical Y position when a page mixes text and figures cleanly,
			// preserving relative text reading order from orderByColumns.
			if (len(pageImages[p]) > 0 || len(tables) > 0) && len(items) > 0 {
				var merged []flowItem
				blkItems := make([]flowItem, 0, len(items))
				floatItems := make([]flowItem, 0, len(pageImages[p])+len(tables))
				for _, it := range items {
					if it.isImage || it.table != nil {
						floatItems = append(floatItems, it)
					} else {
						blkItems = append(blkItems, it)
					}
				}
				sort.SliceStable(floatItems, func(i, j int) bool {
					return floatItems[i].yTop > floatItems[j].yTop
				})
				ii := 0
				for _, bi := range blkItems {
					for ii < len(floatItems) && floatItems[ii].yTop > bi.blk.Rect[3] {
						merged = append(merged, floatItems[ii])
						ii++
					}
					merged = append(merged, bi)
				}
				for ii < len(floatItems) {
					merged = append(merged, floatItems[ii])
					ii++
				}
				items = merged
			}

			for _, it := range items {
				if it.isImage {
					closeList()
					fmt.Fprintf(&htmlBuf, `<p><img src="%s" alt=""/></p>`+"\n", html.EscapeString(it.imgName))
					continue
				}
				if it.table != nil {
					closeList()
					appendDetectedTableHTML(&htmlBuf, &textBuf, it.table)
					continue
				}
				if strings.TrimSpace(it.blk.Text) == "" {
					continue
				}
				if textBuf.Len() > 0 {
					textBuf.WriteString("\n\n")
				}
				textBuf.WriteString(it.blk.Text)

				if it.blk.IsBullet {
					if !inList {
						htmlBuf.WriteString("<ul>\n")
						inList = true
					}
					appendBulletItemHTML(&htmlBuf, it.blk)
				} else {
					closeList()
					appendBlockHTML(&htmlBuf, it.blk)
				}
			}
		}
		closeList()

		if htmlBuf.Len() == 0 && textBuf.Len() == 0 {
			continue
		}
		title := strings.TrimSpace(r.title)
		if title == "" {
			title = d.pageTitleFromNumber(r.start)
		}
		sections = append(sections, Section{
			Title:       title,
			HTML:        htmlBuf.String(),
			PlainText:   textBuf.String(),
			StartPage:   r.start,
			EndPage:     r.end,
			ImageAssets: refs,
		})
	}

	if len(sections) == 0 {
		sections = append(sections, Section{
			Title:     d.pageTitleFromNumber(0),
			HTML:      "<p></p>",
			PlainText: "",
			StartPage: 0,
			EndPage:   len(pageBlocks) - 1,
		})
	}
	return sections, nil
}

type sectionRange struct {
	title string
	start int
	end   int
}

func (d *Document) computeSectionRanges(pageCount int) []sectionRange {
	outlines := d.Outlines()
	for len(outlines) == 1 && len(outlines[0].Children) >= 2 {
		outlines = outlines[0].Children
	}

	var points []sectionRange
	for _, item := range outlines {
		if item.PageIndex >= 0 && item.PageIndex < pageCount {
			if len(points) == 0 || item.PageIndex > points[len(points)-1].start {
				points = append(points, sectionRange{title: item.Title, start: item.PageIndex})
			}
		}
	}

	if len(points) >= 2 {
		if points[0].start > 0 {
			points = append([]sectionRange{{title: d.pageTitleFromNumber(0), start: 0}}, points...)
		}
		for i := 0; i < len(points); i++ {
			if i+1 < len(points) {
				points[i].end = points[i+1].start - 1
			} else {
				points[i].end = pageCount - 1
			}
		}
		return points
	}

	// Default: batch up to 12 pages per section so large PDFs stay responsive when converted.
	const pagesPerSection = 12
	var out []sectionRange
	for start := 0; start < pageCount; start += pagesPerSection {
		end := start + pagesPerSection - 1
		if end >= pageCount {
			end = pageCount - 1
		}
		title := d.pageTitleFromNumber(start)
		if end > start {
			title = fmt.Sprintf("Pages %d–%d", start+1, end+1)
		}
		out = append(out, sectionRange{title: title, start: start, end: end})
	}
	return out
}

func (d *Document) extractAllPageBlocks() ([][]Block, [][]PlacedImage, error) {
	blocks, imgs, _, err := d.extractAllPageBlocksWithRules()
	return blocks, imgs, err
}

func (d *Document) extractAllPageBlocksWithRules() ([][]Block, [][]PlacedImage, [][][4]float64, error) {
	n := len(d.pages)
	rawPages := make([][]Block, n)
	pageImages := make([][]PlacedImage, n)
	pageRules := make([][][4]float64, n)
	pageHeights := make([]float64, n)
	pageWidths := make([]float64, n)

	sizeWeights := make(map[int]int)
	for i, page := range d.pages {
		pc, err := page.ExtractContent()
		if err != nil {
			continue
		}
		pageHeights[i] = pc.Height
		pageWidths[i] = pc.Width
		pageImages[i] = pc.Images
		pageRules[i] = pc.Rules
		lines := groupRunsIntoLines(pc.Runs, pc.Width)
		rawPages[i] = lines
		for _, blk := range lines {
			bucket := int(math.Round(blk.FontSize * 2))
			sizeWeights[bucket] += len([]rune(blk.Text))
		}
	}

	bodySize := dominantBodySize(sizeWeights)
	if n >= 3 {
		stripRunningHeadersFooters(rawPages, pageHeights, bodySize)
	}

	out := make([][]Block, n)
	for i := range rawPages {
		blocks := pairBulletItems(rawPages[i])
		classifyHeadings(blocks, bodySize)
		out[i] = joinWrappedLines(blocks, pageWidths[i])
	}
	return out, pageImages, pageRules, nil
}

// ExtractPageBlocks parses and lays out text blocks for a single page index without decoding the entire document.
func (d *Document) ExtractPageBlocks(pageIdx int) ([]Block, error) {
	if d == nil || pageIdx < 0 || pageIdx >= len(d.pages) {
		return nil, nil
	}
	pc, err := d.pages[pageIdx].ExtractContent()
	if err != nil {
		return nil, err
	}
	lines := groupRunsIntoLines(pc.Runs, pc.Width)
	if len(lines) == 0 {
		return nil, nil
	}
	sizeWeights := make(map[int]int, len(lines))
	for _, blk := range lines {
		bucket := int(math.Round(blk.FontSize * 2))
		sizeWeights[bucket] += len([]rune(blk.Text))
	}
	bodySize := dominantBodySize(sizeWeights)
	blocks := pairBulletItems(lines)
	classifyHeadings(blocks, bodySize)
	return joinWrappedLines(blocks, pc.Width), nil
}

func dominantBodySize(weights map[int]int) float64 {
	bestBucket := 24 // 12pt default
	bestWeight := -1
	for b, w := range weights {
		if w > bestWeight {
			bestWeight = w
			bestBucket = b
		}
	}
	return float64(bestBucket) / 2.0
}

func quarterTurnBucket(rotDeg float64) int {
	a := math.Mod(rotDeg, 360.0)
	if a <= -180.0 {
		a += 360.0
	} else if a > 180.0 {
		a -= 360.0
	}
	switch {
	case a > 45.0 && a <= 135.0:
		return 1 // 90 deg CCW
	case a > 135.0 || a <= -135.0:
		return 2 // 180 deg
	case a < -45.0 && a >= -135.0:
		return 3 // 270 deg (-90 deg)
	default:
		return 0
	}
}

func rotateRectQuarter(r [4]float64, q int) [4]float64 {
	var p [4][2]float64
	corners := [4][2]float64{{r[0], r[1]}, {r[2], r[1]}, {r[0], r[3]}, {r[2], r[3]}}
	for i, c := range corners {
		switch q {
		case 1: // 90 deg CCW -> bring rotated baseline upright via -90 deg: (y, -x)
			p[i] = [2]float64{c[1], -c[0]}
		case 2: // 180 deg -> (-x, -y)
			p[i] = [2]float64{-c[0], -c[1]}
		case 3: // 270 deg -> (-y, x)
			p[i] = [2]float64{-c[1], c[0]}
		default:
			p[i] = c
		}
	}
	x0, y0, x1, y1 := p[0][0], p[0][1], p[0][0], p[0][1]
	for _, pt := range p[1:] {
		x0, y0 = math.Min(x0, pt[0]), math.Min(y0, pt[1])
		x1, y1 = math.Max(x1, pt[0]), math.Max(y1, pt[1])
	}
	return [4]float64{x0, y0, x1, y1}
}

func groupRunsIntoLines(runs []TextRun, pageWidth float64) []Block {
	if len(runs) == 0 {
		return nil
	}

	var quarters [4][]TextRun
	for _, r := range runs {
		if r.IsArtifact {
			continue
		}
		if strings.TrimSpace(r.Text) == "" && r.Text != " " {
			continue
		}
		q := quarterTurnBucket(r.Rotation)
		quarters[q] = append(quarters[q], r)
	}

	type flowGroup struct {
		top    float64
		blocks []Block
	}
	var flows []flowGroup
	for q := 0; q < 4; q++ {
		if len(quarters[q]) == 0 {
			continue
		}
		var blocks []Block
		if q == 0 {
			blocks = groupQuarterRuns(quarters[q], pageWidth, false)
		} else {
			rotRuns := make([]TextRun, len(quarters[q]))
			for i, r := range quarters[q] {
				r.Rect = rotateRectQuarter(r.Rect, q)
				rotRuns[i] = r
			}
			rotBlocks := groupQuarterRuns(rotRuns, pageWidth, true)
			invQ := (4 - q) % 4
			blocks = make([]Block, len(rotBlocks))
			for i, b := range rotBlocks {
				b.Rect = rotateRectQuarter(b.Rect, invQ)
				b.LastLineRect = b.Rect
				blocks[i] = b
			}
		}
		if len(blocks) == 0 {
			continue
		}
		topY := blocks[0].Rect[3]
		for _, b := range blocks[1:] {
			if b.Rect[3] > topY {
				topY = b.Rect[3]
			}
		}
		flows = append(flows, flowGroup{top: topY, blocks: blocks})
	}
	if len(flows) == 0 {
		return nil
	}
	sort.SliceStable(flows, func(i, j int) bool {
		return flows[i].top > flows[j].top
	})
	var out []Block
	for _, fg := range flows {
		out = append(out, fg.blocks...)
	}
	return out
}

func groupQuarterRuns(sorted []TextRun, pageWidth float64, skipColumns bool) []Block {
	if len(sorted) == 0 {
		return nil
	}

	// Strict weak ordering: exact Y descending, X ascending.
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Rect[1] != sorted[j].Rect[1] {
			return sorted[i].Rect[1] > sorted[j].Rect[1]
		}
		return sorted[i].Rect[0] < sorted[j].Rect[0]
	})

	// Step 1: Cluster runs into horizontal baseline bands across the flow.
	type lineBand struct {
		runs []TextRun
		rect [4]float64
	}
	var bands []lineBand
	for _, run := range sorted {
		placed := false
		for i := len(bands) - 1; i >= 0 && i >= len(bands)-12; i-- {
			b := &bands[i]
			if runsShareLine(b.rect, run.Rect) {
				b.runs = append(b.runs, run)
				b.rect[0] = math.Min(b.rect[0], run.Rect[0])
				b.rect[1] = math.Min(b.rect[1], run.Rect[1])
				b.rect[2] = math.Max(b.rect[2], run.Rect[2])
				b.rect[3] = math.Max(b.rect[3], run.Rect[3])
				placed = true
				break
			}
		}
		if !placed {
			bands = append(bands, lineBand{runs: []TextRun{run}, rect: run.Rect})
		}
	}

	// Step 2: Within each baseline band, sort left-to-right and split on column gutters or standalone bullets.
	var blocks []Block
	for _, band := range bands {
		sort.SliceStable(band.runs, func(i, j int) bool {
			return band.runs[i].Rect[0] < band.runs[j].Rect[0]
		})

		startIdx := 0
		for i := 1; i <= len(band.runs); i++ {
			shouldSplit := i == len(band.runs)
			if !shouldSplit {
				prev := band.runs[i-1]
				cur := band.runs[i]
				avgSize := 0.5 * (prev.FontSize + cur.FontSize)
				if avgSize <= 0 {
					avgSize = 12
				}
				gap := cur.Rect[0] - prev.Rect[2]
				colThresh := math.Max(1.85*avgSize, 16.0)
				if startsWithCombiningMark(cur.Text) {
					shouldSplit = false
				} else if gap > colThresh {
					shouldSplit = true
				} else if i-startIdx == 1 && isStandaloneBulletText(prev.Text) && gap > 0.35*avgSize {
					shouldSplit = true
				}
			}
			if shouldSplit {
				if blk, ok := buildBlockFromRuns(band.runs[startIdx:i]); ok {
					blocks = append(blocks, blk)
				}
				startIdx = i
			}
		}
	}

	if skipColumns {
		return blocks
	}
	return orderByColumns(blocks, pageWidth)
}

func isStandaloneBulletText(s string) bool {
	runes := []rune(strings.TrimSpace(s))
	return len(runes) == 1 && bulletRunes[runes[0]]
}

func startsWithCombiningMark(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return false
	}
	return unicode.In(r, unicode.Mn, unicode.Mc, unicode.Me)
}

func isRTLText(s string) bool {
	hasRTL := false
	for _, r := range s {
		if unicode.In(r, unicode.Arabic, unicode.Hebrew) {
			hasRTL = true
		} else if unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic) {
			return false
		}
	}
	return hasRTL
}

// reorderVisualRTLRuns restores logical reading order for contiguous RTL run segments
// sorted visually left-to-right by X coordinate.
func reorderVisualRTLRuns(runs []TextRun) []TextRun {
	if len(runs) < 2 {
		return runs
	}
	hasRTL := false
	for i := range runs {
		if isRTLText(runs[i].Text) {
			hasRTL = true
			break
		}
	}
	if !hasRTL {
		return runs
	}
	out := append([]TextRun(nil), runs...)
	i := 0
	for i < len(out) {
		if !isRTLText(out[i].Text) {
			i++
			continue
		}
		j := i + 1
		for j < len(out) && isRTLText(out[j].Text) {
			j++
		}
		if j-i >= 2 {
			for l, r := i, j-1; l < r; l, r = l+1, r-1 {
				out[l], out[r] = out[r], out[l]
			}
		}
		i = j
	}
	return out
}

func buildBlockFromRuns(runs []TextRun) (Block, bool) {
	if len(runs) == 0 {
		return Block{}, false
	}
	runs = reorderVisualRTLRuns(runs)
	var text strings.Builder
	var spans []InlineSpan
	var sizeSum float64
	var charSum int
	boldCount, italicCount := 0, 0
	rect := runs[0].Rect

	appendSpan := func(txt string, bold, italic bool) {
		if txt == "" {
			return
		}
		if n := len(spans); n > 0 && spans[n-1].Bold == bold && spans[n-1].Italic == italic {
			spans[n-1].Text += txt
		} else {
			spans = append(spans, InlineSpan{Text: txt, Bold: bold, Italic: italic})
		}
	}

	for idx, r := range runs {
		if idx > 0 {
			prev := runs[idx-1]
			rect[0] = math.Min(rect[0], r.Rect[0])
			rect[1] = math.Min(rect[1], r.Rect[1])
			rect[2] = math.Max(rect[2], r.Rect[2])
			rect[3] = math.Max(rect[3], r.Rect[3])

			gap := r.Rect[0] - prev.Rect[2]
			if gap < 0 && isRTLText(prev.Text) && isRTLText(r.Text) {
				gap = prev.Rect[0] - r.Rect[2]
			}
			avgSize := 0.5 * (prev.FontSize + r.FontSize)
			spaceThresh := 0.22 * avgSize
			if lastPrev, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(prev.Text, unicode.IsSpace)); lastPrev != utf8.RuneError && isCJKLikeRune(lastPrev) {
				if firstCur, _ := utf8.DecodeRuneInString(strings.TrimLeftFunc(r.Text, unicode.IsSpace)); firstCur != utf8.RuneError && isCJKLikeRune(firstCur) {
					spaceThresh = 0.85 * avgSize
				}
			}
			if !startsWithCombiningMark(r.Text) && gap > spaceThresh && !strings.HasSuffix(text.String(), " ") && !strings.HasPrefix(r.Text, " ") {
				text.WriteByte(' ')
				appendSpan(" ", prev.Bold, prev.Italic)
			}
		}
		text.WriteString(r.Text)
		appendSpan(r.Text, r.Bold, r.Italic)

		nRunes := utf8.RuneCountInString(strings.TrimSpace(r.Text))
		if nRunes == 0 {
			nRunes = 1
		}
		sizeSum += r.FontSize * float64(nRunes)
		charSum += nRunes
		if r.Bold {
			boldCount += nRunes
		}
		if r.Italic {
			italicCount += nRunes
		}
	}

	trimmed := strings.TrimSpace(text.String())
	if trimmed == "" {
		return Block{}, false
	}
	if len(spans) > 0 {
		spans[0].Text = strings.TrimLeftFunc(spans[0].Text, unicode.IsSpace)
		spans[len(spans)-1].Text = strings.TrimRightFunc(spans[len(spans)-1].Text, unicode.IsSpace)
	}
	avgSize := 12.0
	if charSum > 0 {
		avgSize = sizeSum / float64(charSum)
	}
	return Block{
		Text:         trimmed,
		Spans:        spans,
		Rect:         rect,
		LastLineRect: rect,
		FontSize:     avgSize,
		Bold:         boldCount*2 >= charSum,
		Italic:       italicCount*2 >= charSum,
	}, true
}

func runsShareLine(a, b [4]float64) bool {
	minH := math.Min(a[3]-a[1], b[3]-b[1])
	if minH <= 0 {
		minH = 1
	}
	overlap := math.Min(a[3], b[3]) - math.Max(a[1], b[1])
	return overlap > 0.5*minH
}

// orderByColumns detects 2-column and 3-column whitespace gutters dynamically via X-coverage histogram.
func orderByColumns(blocks []Block, pageWidth float64) []Block {
	if len(blocks) < 4 || pageWidth <= 0 {
		sortTopToBottom(blocks)
		return blocks
	}

	pw := int(math.Ceil(pageWidth))
	if pw < 40 || pw > 10000 {
		sortTopToBottom(blocks)
		return blocks
	}

	// Build 1pt horizontal occupancy coverage over non-spanning narrow blocks in O(blocks + pw).
	cov := make([]int, pw+1)
	narrowCount := 0
	for _, b := range blocks {
		w := b.Rect[2] - b.Rect[0]
		if w <= 0 || w >= pageWidth*0.55 {
			continue
		}
		narrowCount++
		x0 := int(math.Max(0, math.Floor(b.Rect[0])))
		x1 := int(math.Min(float64(pw), math.Ceil(b.Rect[2])))
		if x0 < x1 {
			cov[x0]++
			cov[x1]--
		}
	}
	if narrowCount < 4 {
		sortTopToBottom(blocks)
		return blocks
	}
	running := 0
	for x := 0; x <= pw; x++ {
		running += cov[x]
		cov[x] = running
	}

	// Find clean whitespace gutters in [20% .. 80%] of page width.
	type gapSpan struct {
		start int
		end   int
		mid   float64
		width int
	}
	searchStart := int(pageWidth * 0.20)
	searchEnd := int(pageWidth * 0.80)
	var gutters []gapSpan
	curStart := -1
	for x := searchStart; x <= searchEnd; x++ {
		if cov[x] == 0 {
			if curStart < 0 {
				curStart = x
			}
		} else if curStart >= 0 {
			gw := x - curStart
			if gw >= 10 {
				gutters = append(gutters, gapSpan{start: curStart, end: x, mid: 0.5 * float64(curStart+x), width: gw})
			}
			curStart = -1
		}
	}
	if curStart >= 0 && searchEnd-curStart >= 10 {
		gutters = append(gutters, gapSpan{start: curStart, end: searchEnd, mid: 0.5 * float64(curStart+searchEnd), width: searchEnd - curStart})
	}
	if len(gutters) == 0 {
		sortTopToBottom(blocks)
		return blocks
	}

	// Sort gutters widest-first and keep up to 2 well-separated gutters (for 2-col or 3-col pages).
	sort.Slice(gutters, func(i, j int) bool {
		return gutters[i].width > gutters[j].width
	})
	var splits []float64
	for _, g := range gutters {
		far := true
		for _, s := range splits {
			if math.Abs(g.mid-s) < pageWidth*0.18 {
				far = false
				break
			}
		}
		if far {
			splits = append(splits, g.mid)
			if len(splits) == 2 {
				break
			}
		}
	}
	sort.Float64s(splits)

	// Try assigning blocks into len(splits)+1 columns vs spanning blocks.
	tryColumns := func(cSplits []float64) ([]Block, bool) {
		kCols := len(cSplits) + 1
		cols := make([][]Block, kCols)
		var spanning []Block

		for _, b := range blocks {
			assigned := -1
			for c := 0; c < kCols; c++ {
				minB := 0.0
				maxB := pageWidth * 2
				if c > 0 {
					minB = cSplits[c-1] - 4.0
				}
				if c < len(cSplits) {
					maxB = cSplits[c] + 4.0
				}
				if b.Rect[0] >= minB && b.Rect[2] <= maxB {
					assigned = c
					break
				}
			}
			if assigned >= 0 {
				cols[assigned] = append(cols[assigned], b)
			} else {
				spanning = append(spanning, b)
			}
		}

		for c := 0; c < kCols; c++ {
			if len(cols[c]) < 2 {
				return nil, false
			}
		}
		if len(spanning) > narrowCount/2 && len(spanning) > 3 {
			return nil, false
		}

		sortTopToBottom(spanning)
		for c := 0; c < kCols; c++ {
			sortTopToBottom(cols[c])
		}

		colNext := make([]int, kCols)
		out := make([]Block, 0, len(blocks))
		for _, sp := range spanning {
			for c := 0; c < kCols; c++ {
				for colNext[c] < len(cols[c]) && cols[c][colNext[c]].Rect[1] >= sp.Rect[3]-2.0 {
					out = append(out, cols[c][colNext[c]])
					colNext[c]++
				}
			}
			out = append(out, sp)
		}
		for c := 0; c < kCols; c++ {
			out = append(out, cols[c][colNext[c]:]...)
		}
		return out, true
	}

	if len(splits) == 2 {
		if ordered, ok := tryColumns(splits); ok {
			return ordered
		}
		if ordered, ok := tryColumns(splits[:1]); ok {
			return ordered
		}
		if ordered, ok := tryColumns(splits[1:2]); ok {
			return ordered
		}
	} else if len(splits) == 1 {
		if ordered, ok := tryColumns(splits); ok {
			return ordered
		}
	}

	sortTopToBottom(blocks)
	return blocks
}

// sortTopToBottom uses quantized 2pt Y buckets for strict weak ordering (transitive comparator).
func sortTopToBottom(blocks []Block) {
	sort.SliceStable(blocks, func(i, j int) bool {
		yi := int(math.Round(blocks[i].Rect[1] / 2.0))
		yj := int(math.Round(blocks[j].Rect[1] / 2.0))
		if yi != yj {
			return yi > yj
		}
		return blocks[i].Rect[0] < blocks[j].Rect[0]
	})
}

// pairBulletItems pairs standalone bullet glyph blocks with the following text block on the same line.
func pairBulletItems(blocks []Block) []Block {
	if len(blocks) == 0 {
		return blocks
	}
	used := make([]bool, len(blocks))
	out := make([]Block, 0, len(blocks))

	for i := 0; i < len(blocks); i++ {
		if used[i] {
			continue
		}
		b := blocks[i]
		if isStandaloneBullet(b) && i+1 < len(blocks) && !used[i+1] {
			next := blocks[i+1]
			if runsShareLine(b.Rect, next.Rect) && next.Rect[0] >= b.Rect[0] && (next.Rect[0]-b.Rect[2]) <= 3.5*math.Max(b.FontSize, 6.0) {
				used[i+1] = true
				next.Text = "• " + next.Text
				next.IsBullet = true
				next.Rect[0] = math.Min(b.Rect[0], next.Rect[0])
				next.LastLineRect = next.Rect
				out = append(out, next)
				continue
			}
		}
		if startsWithBullet(b.Text) {
			b.IsBullet = true
		}
		out = append(out, b)
	}
	return out
}

func isStandaloneBullet(b Block) bool {
	if !isStandaloneBulletText(b.Text) {
		return false
	}
	return (b.Rect[2] - b.Rect[0]) <= 2.2*math.Max(b.FontSize, 6.0)
}

func startsWithBullet(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	runes := []rune(t)
	return len(runes) >= 2 && bulletRunes[runes[0]] && unicode.IsSpace(runes[1])
}

func stripRunningHeadersFooters(pages [][]Block, heights []float64, bodySize float64) {
	type marginKey struct {
		top     bool
		yBucket int
		norm    string
	}
	counts := make(map[marginKey]int)
	normCounts := make(map[string]int)

	for p, blocks := range pages {
		h := heights[p]
		if h <= 0 {
			h = 792
		}
		seenKey := make(map[marginKey]bool)
		seenNorm := make(map[string]bool)
		for _, b := range blocks {
			if len([]rune(b.Text)) > 80 || (bodySize > 0 && b.FontSize >= bodySize*1.25) {
				continue
			}
			isTop := b.Rect[1] > h*0.91
			isBot := b.Rect[3] < h*0.09
			if !isTop && !isBot {
				continue
			}
			norm := normalizeMarginText(b.Text)
			if norm == "" {
				continue
			}
			yb := int(math.Round(b.Rect[1] / 12.0))
			mk := marginKey{top: isTop, yBucket: yb, norm: norm}
			if !seenKey[mk] {
				seenKey[mk] = true
				counts[mk]++
			}
			if !seenNorm[norm] {
				seenNorm[norm] = true
				normCounts[norm]++
			}
		}
	}

	minPages := len(pages) * 4 / 10
	if minPages < 3 {
		minPages = 3
	}
	for p, blocks := range pages {
		h := heights[p]
		if h <= 0 {
			h = 792
		}
		filtered := make([]Block, 0, len(blocks))
		for _, b := range blocks {
			isTop := b.Rect[1] > h*0.91
			isBot := b.Rect[3] < h*0.09
			if (isTop || isBot) && len([]rune(b.Text)) <= 80 && !(bodySize > 0 && b.FontSize >= bodySize*1.25) {
				norm := normalizeMarginText(b.Text)
				yb := int(math.Round(b.Rect[1] / 12.0))
				mk := marginKey{top: isTop, yBucket: yb, norm: norm}
				if counts[mk] >= minPages || normCounts[norm] >= minPages+1 || isStandalonePageNumber(b.Text) {
					continue
				}
			}
			filtered = append(filtered, b)
		}
		pages[p] = filtered
	}
}

func normalizeMarginText(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsDigit(r) {
			b.WriteByte('#')
		} else if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isRomanNumeral(s string) bool {
	if s == "" || len(s) > 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'i', 'v', 'x', 'l', 'c', 'd', 'm':
		default:
			return false
		}
	}
	return true
}

func isStandalonePageNumber(s string) bool {
	t := strings.TrimSpace(strings.ToLower(s))
	t = strings.TrimPrefix(t, "page ")
	t = strings.TrimPrefix(t, "trang ")
	t = strings.Trim(t, "-–—|[]()")
	t = strings.TrimSpace(t)
	if t == "" {
		return false
	}
	if _, err := strconv.Atoi(t); err == nil {
		return true
	}
	return isRomanNumeral(t)
}

func classifyHeadings(blocks []Block, bodySize float64) {
	if bodySize <= 0 {
		bodySize = 12
	}
	for i := range blocks {
		b := &blocks[i]
		if b.IsBullet || len([]rune(b.Text)) > 140 {
			continue
		}
		ratio := b.FontSize / bodySize
		switch {
		case ratio >= 1.55:
			b.Heading = 1
		case ratio >= 1.25:
			b.Heading = 2
		case ratio >= 1.12 || (b.Bold && len([]rune(b.Text)) <= 70 && !endsWithSentencePunct(b.Text)):
			b.Heading = 3
		}
	}
}

// joinWrappedLines adapts pdfcraft::export::flow::join_wrapped with indented paragraph detection, de-hyphenation, and CJK joining.
func joinWrappedLines(blocks []Block, pageWidth float64) []Block {
	if len(blocks) <= 1 {
		return blocks
	}

	minX, maxX := math.Inf(1), math.Inf(-1)
	leftBuckets := make(map[int]int)
	for _, b := range blocks {
		if b.Rect[0] < minX {
			minX = b.Rect[0]
		}
		if b.Rect[2] > maxX {
			maxX = b.Rect[2]
		}
		if b.Heading == 0 {
			lb := int(math.Round(b.Rect[0] / 4.0))
			leftBuckets[lb]++
		}
	}
	bodyLeft := minX
	bestLeftCount := -1
	for lb, cnt := range leftBuckets {
		if cnt > bestLeftCount {
			bestLeftCount = cnt
			bodyLeft = float64(lb) * 4.0
		}
	}

	textWidth := maxX - minX
	if textWidth <= 0 && pageWidth > 0 {
		textWidth = pageWidth * 0.7
	}
	fullMargin := math.Max(3.0*12.0, 0.14*textWidth)

	out := make([]Block, 0, len(blocks))
	cur := blocks[0]
	cur.LastLineRect = cur.Rect
	var curText strings.Builder
	curText.WriteString(cur.Text)
	curSpans := append([]InlineSpan(nil), cur.Spans...)
	if len(curSpans) == 0 {
		curSpans = []InlineSpan{{Text: cur.Text, Bold: cur.Bold, Italic: cur.Italic}}
	}
	var lastSpanText strings.Builder
	lastSpanText.WriteString(curSpans[len(curSpans)-1].Text)

	flushCur := func() {
		cur.Text = curText.String()
		curSpans[len(curSpans)-1].Text = lastSpanText.String()
		cur.Spans = curSpans
		out = append(out, cur)
	}

	for i := 1; i < len(blocks); i++ {
		next := blocks[i]
		next.LastLineRect = next.Rect
		cur.Text = curText.String()
		if shouldJoinWrapped(cur, next, bodyLeft, maxX, fullMargin) {
			ta, sep, tb, stripped := joinSeparator(cur.Text, next.Text)
			curText.Reset()
			curText.WriteString(ta)
			curText.WriteString(sep)
			curText.WriteString(tb)

			prevSpan := strings.TrimRightFunc(lastSpanText.String(), unicode.IsSpace)
			if stripped {
				for _, hyph := range []string{"\u00AD", "\u2010", "-"} {
					if strings.HasSuffix(prevSpan, hyph) {
						prevSpan = strings.TrimSuffix(prevSpan, hyph)
						break
					}
				}
			}
			lastSpanText.Reset()
			lastSpanText.WriteString(prevSpan)

			nextSpans := next.Spans
			if len(nextSpans) == 0 {
				nextSpans = []InlineSpan{{Text: next.Text, Bold: next.Bold, Italic: next.Italic}}
			}
			for si, sp := range nextSpans {
				txt := sp.Text
				if si == 0 {
					trimmedLeft := strings.TrimLeftFunc(txt, unicode.IsSpace)
					if sep != "" {
						txt = sep + trimmedLeft
					} else {
						txt = trimmedLeft
					}
				}
				last := &curSpans[len(curSpans)-1]
				if last.Bold == sp.Bold && last.Italic == sp.Italic {
					lastSpanText.WriteString(txt)
				} else {
					last.Text = lastSpanText.String()
					curSpans = append(curSpans, InlineSpan{Text: txt, Bold: sp.Bold, Italic: sp.Italic})
					lastSpanText.Reset()
					lastSpanText.WriteString(txt)
				}
			}

			cur.Rect[0] = math.Min(cur.Rect[0], next.Rect[0])
			cur.Rect[1] = math.Min(cur.Rect[1], next.Rect[1])
			cur.Rect[2] = math.Max(cur.Rect[2], next.Rect[2])
			cur.Rect[3] = math.Max(cur.Rect[3], next.Rect[3])
			cur.LastLineRect = next.Rect
			continue
		}
		flushCur()
		cur = next
		curText.Reset()
		curText.WriteString(cur.Text)
		curSpans = append([]InlineSpan(nil), cur.Spans...)
		if len(curSpans) == 0 {
			curSpans = []InlineSpan{{Text: cur.Text, Bold: cur.Bold, Italic: cur.Italic}}
		}
		lastSpanText.Reset()
		lastSpanText.WriteString(curSpans[len(curSpans)-1].Text)
	}
	flushCur()
	return out
}

func shouldJoinWrapped(cur, next Block, bodyLeft, rightEdge, fullMargin float64) bool {
	if cur.Heading > 0 || next.Heading > 0 || next.IsBullet {
		return false
	}
	if math.Abs(cur.FontSize-next.FontSize) > 0.6 {
		return false
	}
	// Check vertical spacing relative to cur's LAST visual line (not overall block bottom/right).
	gap := cur.LastLineRect[1] - next.Rect[3]
	if gap < -0.5*cur.FontSize || gap > 0.8*cur.FontSize {
		return false
	}
	// If cur's last line ended well short of right margin with sentence punctuation, start a new paragraph.
	if endsWithSentencePunct(cur.Text) && (rightEdge-cur.LastLineRect[2]) > fullMargin {
		return false
	}
	// If next line is indented rightward compared to cur's last line, next starts a new paragraph.
	if next.Rect[0]-cur.LastLineRect[0] > 0.5*cur.FontSize {
		return false
	}
	sameLeft := math.Abs(cur.LastLineRect[0]-next.Rect[0]) <= math.Max(3.0, 0.35*cur.FontSize)
	// Support classic novel paragraph where line 1 is indented relative to line 2 at bodyLeft.
	firstLineIndent := cur.Rect[0]-next.Rect[0] >= 0.45*cur.FontSize &&
		cur.Rect[0]-next.Rect[0] <= 4.0*cur.FontSize &&
		math.Abs(next.Rect[0]-bodyLeft) <= 6.0 &&
		!endsWithSentencePunct(cur.Text)
	if !sameLeft && !cur.IsBullet && !firstLineIndent {
		return false
	}
	return true
}

func endsWithSentencePunct(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(t)
	switch last {
	case '.', '!', '?', '。', '！', '？', ':':
		return true
	default:
		return false
	}
}

func isCJKLikeRune(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || // CJK Unified Ideographs
		(r >= 0x3400 && r <= 0x4DBF) || // CJK Ext A
		(r >= 0x3040 && r <= 0x30FF) || // Hiragana & Katakana
		(r >= 0x3000 && r <= 0x303F) || // CJK Punctuation
		(r >= 0xFF00 && r <= 0xFFEF) || // Fullwidth forms
		(r >= 0xAC00 && r <= 0xD7AF) // Hangul
}

func joinSeparator(a, b string) (trimmedA, sep, trimmedB string, strippedHyphen bool) {
	ta := strings.TrimRightFunc(a, unicode.IsSpace)
	tb := strings.TrimLeftFunc(b, unicode.IsSpace)
	if tb == "" {
		return ta, "", "", false
	}
	firstB, _ := utf8.DecodeRuneInString(tb)

	// Handle soft hyphen (U+00AD) for any letter, or ASCII/Unicode hyphen (-, U+2010) before lowercase letter.
	for _, hyph := range []string{"\u00AD", "\u2010", "-"} {
		if strings.HasSuffix(ta, hyph) && !strings.HasSuffix(ta, " "+hyph) {
			canJoin := (hyph == "\u00AD" && unicode.IsLetter(firstB)) || unicode.IsLower(firstB)
			if canJoin {
				return strings.TrimSuffix(ta, hyph), "", tb, true
			}
		}
	}

	if ta == "" {
		return "", "", tb, false
	}
	lastA, _ := utf8.DecodeLastRuneInString(ta)
	if isCJKLikeRune(lastA) || isCJKLikeRune(firstB) {
		return ta, "", tb, false
	}
	return ta, " ", tb, false
}

func joinDeHyphenated(a, b string) string {
	ta, sep, tb, _ := joinSeparator(a, b)
	return ta + sep + tb
}

func joinBlocksTextAndSpans(cur, next Block) (string, []InlineSpan) {
	ta, sep, tb, stripped := joinSeparator(cur.Text, next.Text)
	joinedText := ta + sep + tb

	spans := append([]InlineSpan(nil), cur.Spans...)
	if len(spans) == 0 {
		spans = []InlineSpan{{Text: cur.Text, Bold: cur.Bold, Italic: cur.Italic}}
	}
	if stripped && len(spans) > 0 {
		last := &spans[len(spans)-1]
		last.Text = strings.TrimRightFunc(last.Text, unicode.IsSpace)
		for _, hyph := range []string{"\u00AD", "\u2010", "-"} {
			if strings.HasSuffix(last.Text, hyph) {
				last.Text = strings.TrimSuffix(last.Text, hyph)
				break
			}
		}
	} else if len(spans) > 0 {
		spans[len(spans)-1].Text = strings.TrimRightFunc(spans[len(spans)-1].Text, unicode.IsSpace)
	}

	nextSpans := next.Spans
	if len(nextSpans) == 0 {
		nextSpans = []InlineSpan{{Text: next.Text, Bold: next.Bold, Italic: next.Italic}}
	}
	for i, sp := range nextSpans {
		txt := sp.Text
		if i == 0 {
			txt = sep + strings.TrimLeftFunc(txt, unicode.IsSpace)
		}
		if n := len(spans); n > 0 && spans[n-1].Bold == sp.Bold && spans[n-1].Italic == sp.Italic {
			spans[n-1].Text += txt
		} else {
			spans = append(spans, InlineSpan{Text: txt, Bold: sp.Bold, Italic: sp.Italic})
		}
	}
	return joinedText, spans
}

func blocksToPlainText(blocks []Block) string {
	var b strings.Builder
	for _, blk := range blocks {
		if strings.TrimSpace(blk.Text) == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(blk.Text)
	}
	return b.String()
}

func stripLeadingBulletMarker(s string) string {
	t := strings.TrimSpace(s)
	runes := []rune(t)
	if len(runes) > 0 && bulletRunes[runes[0]] {
		return strings.TrimSpace(string(runes[1:]))
	}
	return t
}

func writeSpansHTML(b *strings.Builder, blk Block, stripBullet bool) {
	if len(blk.Spans) > 0 {
		for idx, sp := range blk.Spans {
			txt := sp.Text
			if idx == 0 && stripBullet {
				trimmed := strings.TrimSpace(txt)
				runes := []rune(trimmed)
				if len(runes) > 0 && bulletRunes[runes[0]] {
					txt = strings.TrimLeftFunc(string(runes[1:]), unicode.IsSpace)
				} else {
					txt = strings.TrimLeftFunc(txt, unicode.IsSpace)
				}
			}
			if txt == "" {
				continue
			}
			esc := html.EscapeString(txt)
			if sp.Bold {
				b.WriteString("<strong>")
			}
			if sp.Italic {
				b.WriteString("<em>")
			}
			b.WriteString(esc)
			if sp.Italic {
				b.WriteString("</em>")
			}
			if sp.Bold {
				b.WriteString("</strong>")
			}
		}
		return
	}
	raw := strings.TrimSpace(blk.Text)
	if stripBullet {
		raw = stripLeadingBulletMarker(raw)
	}
	b.WriteString(html.EscapeString(raw))
}

func appendBulletItemHTML(b *strings.Builder, blk Block) {
	b.WriteString("  <li>")
	writeSpansHTML(b, blk, true)
	b.WriteString("</li>\n")
}

func appendBlockHTML(b *strings.Builder, blk Block) {
	txt := html.EscapeString(strings.TrimSpace(blk.Text))
	if txt == "" {
		return
	}
	switch blk.Heading {
	case 1:
		b.WriteString("<h1>")
		b.WriteString(txt)
		b.WriteString("</h1>\n")
	case 2:
		b.WriteString("<h2>")
		b.WriteString(txt)
		b.WriteString("</h2>\n")
	case 3:
		b.WriteString("<h3>")
		b.WriteString(txt)
		b.WriteString("</h3>\n")
	default:
		b.WriteString("<p>")
		writeSpansHTML(b, blk, false)
		b.WriteString("</p>\n")
	}
}

type detectedPDFTable struct {
	yTop float64
	rows [][]Block
}

func detectRuledTables(blocks []Block, rules [][4]float64) ([]detectedPDFTable, []bool) {
	used := make([]bool, len(blocks))
	if len(blocks) < 4 || len(rules) < 2 {
		return nil, used
	}

	// Separate horizontal and vertical ruled segments cleanly.
	var hRules, vRules [][4]float64
	for _, r := range rules {
		rw, rh := r[2]-r[0], r[3]-r[1]
		if rw >= 12.0 && rh <= 3.0 {
			hRules = append(hRules, r)
		} else if rh >= 12.0 && rw <= 3.0 {
			vRules = append(vRules, r)
		}
	}
	if len(hRules) < 2 && (len(hRules) < 1 || len(vRules) < 1) {
		return nil, used
	}

	// Find candidate upright blocks (non-heading, non-bullet) intersecting or framed by ruled grid bounds.
	var cands []int
	for i, blk := range blocks {
		if blk.Heading > 0 || blk.IsBullet || strings.TrimSpace(blk.Text) == "" {
			continue
		}
		if blockNearAnyRule(blk.Rect, hRules, vRules, 28.0) {
			cands = append(cands, i)
		}
	}
	if len(cands) < 4 {
		return nil, used
	}

	sort.SliceStable(cands, func(i, j int) bool {
		yi := 0.5 * (blocks[cands[i]].Rect[1] + blocks[cands[i]].Rect[3])
		yj := 0.5 * (blocks[cands[j]].Rect[1] + blocks[cands[j]].Rect[3])
		if math.Abs(yi-yj) > 4.0 {
			return yi > yj
		}
		return blocks[cands[i]].Rect[0] < blocks[cands[j]].Rect[0]
	})

	// Cluster candidates into horizontal rows.
	type rowCluster struct {
		yMin, yMax float64
		idxs       []int
	}
	var rows []rowCluster
	for _, bi := range cands {
		b := blocks[bi]
		yMid := 0.5 * (b.Rect[1] + b.Rect[3])
		if len(rows) > 0 && yMid >= rows[len(rows)-1].yMin-4.0 && yMid <= rows[len(rows)-1].yMax+4.0 {
			rc := &rows[len(rows)-1]
			rc.idxs = append(rc.idxs, bi)
			rc.yMin = math.Min(rc.yMin, b.Rect[1])
			rc.yMax = math.Max(rc.yMax, b.Rect[3])
		} else {
			rows = append(rows, rowCluster{yMin: b.Rect[1], yMax: b.Rect[3], idxs: []int{bi}})
		}
	}

	// Extract contiguous multi-column row bands backed by >= 2 rules.
	var tables []detectedPDFTable
	i := 0
	for i < len(rows) {
		if len(rows[i].idxs) < 2 {
			i++
			continue
		}
		j := i + 1
		for j < len(rows) && len(rows[j].idxs) >= 2 && (rows[j-1].yMin-rows[j].yMax) <= 36.0 {
			j++
		}
		if j-i >= 2 {
			var box [4]float64
			first := true
			var tRows [][]Block
			for rIdx := i; rIdx < j; rIdx++ {
				sort.SliceStable(rows[rIdx].idxs, func(a, b int) bool {
					return blocks[rows[rIdx].idxs[a]].Rect[0] < blocks[rows[rIdx].idxs[b]].Rect[0]
				})
				var rowCells []Block
				for _, bi := range rows[rIdx].idxs {
					blk := blocks[bi]
					rowCells = append(rowCells, blk)
					if first {
						box = blk.Rect
						first = false
					} else {
						box[0] = math.Min(box[0], blk.Rect[0])
						box[1] = math.Min(box[1], blk.Rect[1])
						box[2] = math.Max(box[2], blk.Rect[2])
						box[3] = math.Max(box[3], blk.Rect[3])
					}
				}
				tRows = append(tRows, rowCells)
			}
			if countIntersectingRules(box, hRules, vRules, 18.0) >= 2 {
				for rIdx := i; rIdx < j; rIdx++ {
					for _, bi := range rows[rIdx].idxs {
						used[bi] = true
					}
				}
				tables = append(tables, detectedPDFTable{yTop: box[3], rows: tRows})
			}
		}
		i = j
	}
	return tables, used
}

func blockNearAnyRule(rect [4]float64, hRules, vRules [][4]float64, tol float64) bool {
	for _, r := range hRules {
		if r[2] >= rect[0]-tol && r[0] <= rect[2]+tol && r[3] >= rect[1]-tol && r[1] <= rect[3]+tol {
			return true
		}
	}
	for _, r := range vRules {
		if r[2] >= rect[0]-tol && r[0] <= rect[2]+tol && r[3] >= rect[1]-tol && r[1] <= rect[3]+tol {
			return true
		}
	}
	return false
}

func countIntersectingRules(box [4]float64, hRules, vRules [][4]float64, tol float64) int {
	cnt := 0
	for _, r := range hRules {
		if r[2] >= box[0]-tol && r[0] <= box[2]+tol && r[3] >= box[1]-tol && r[1] <= box[3]+tol {
			cnt++
		}
	}
	for _, r := range vRules {
		if r[2] >= box[0]-tol && r[0] <= box[2]+tol && r[3] >= box[1]-tol && r[1] <= box[3]+tol {
			cnt++
		}
	}
	return cnt
}

func appendDetectedTableHTML(htmlBuf, textBuf *strings.Builder, tbl *detectedPDFTable) {
	if tbl == nil || len(tbl.rows) == 0 {
		return
	}
	htmlBuf.WriteString(`<table class="pdf-table"><tbody>` + "\n")
	for _, row := range tbl.rows {
		htmlBuf.WriteString("  <tr>")
		var rowTexts []string
		for _, cell := range row {
			htmlBuf.WriteString("<td>")
			writeSpansHTML(htmlBuf, cell, false)
			htmlBuf.WriteString("</td>")
			rowTexts = append(rowTexts, strings.TrimSpace(cell.Text))
		}
		htmlBuf.WriteString("</tr>\n")
		if textBuf != nil {
			if textBuf.Len() > 0 {
				textBuf.WriteString("\n")
			}
			textBuf.WriteString(strings.Join(rowTexts, "\t"))
		}
	}
	htmlBuf.WriteString("</tbody></table>\n")
}
