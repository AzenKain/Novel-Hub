package worddoc

import (
	"fmt"
	"html"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// RenderOptions controls HTML and section rendering behavior.
type RenderOptions struct {
	ImagePrefix      string // e.g. "" for relative "media/image1.png", or "images/" etc.
	StripImageDir    string // optional prefix trimmed from ImagePath before prepending ImagePrefix
	IncludeFootnotes bool
}

// Section represents a semantic chapter/section of a Document.
type Section struct {
	Title     string
	Level     int
	HTML      string
	PlainText string
	Blocks    []Block
}

type resolvedBlock struct {
	block Block
	para  ResolvedParagraph
}

// ResolveAll resolves every top-level block in document order while preserving
// stateful list counters across headings and lists.
func (d *Document) resolveTopBlocks() []resolvedBlock {
	if d == nil {
		return nil
	}
	cache := newStyleCache(d)
	tracker := newListTracker(d)
	out := make([]resolvedBlock, 0, len(d.Blocks))
	for _, blk := range d.Blocks {
		if blk.Kind == BlockParagraph && blk.Paragraph != nil {
			rp := cache.resolveParagraph(blk.Paragraph)
			if rp.ListNumID != nil && *rp.ListNumID > 0 {
				rp.ListMarker, rp.ListCounter = tracker.nextMarkerWithCount(*rp.ListNumID, rp.ListLevel)
			}
			cleanParagraphArtifactRuns(blk.Paragraph)
			out = append(out, resolvedBlock{block: blk, para: rp})
		} else {
			out = append(out, resolvedBlock{block: blk})
		}
	}
	return out
}

// ExtractSections splits the Document into logical chapters/sections based on
// resolved Heading 1 (or Heading 2 for deep flat-H1 documents), never splitting
// on TOC items or empty headings.
func (d *Document) ExtractSections(opts RenderOptions) []Section {
	resolved := d.resolveTopBlocks()
	if len(resolved) == 0 {
		title := d.Metadata.Title
		if title == "" {
			title = "Document"
		}
		return []Section{{
			Title: title,
			HTML:  `<article class="worddoc-content"><p>No readable content found.</p></article>`,
		}}
	}

	splitLevel := chooseSplitLevel(resolved)
	if splitLevel == 0 {
		return []Section{{
			Title:     fallbackSectionTitle(d, resolved),
			Level:     1,
			HTML:      renderResolvedBlocksHTML(d, resolved, opts),
			PlainText: renderResolvedBlocksText(d, resolved),
			Blocks:    d.Blocks,
		}}
	}

	var sections []Section
	start := 0
	currentTitle := ""
	currentLevel := 1

	flush := func(end int) {
		if end <= start {
			return
		}
		slice := resolved[start:end]
		if !hasVisibleContent(slice) {
			return
		}
		title := strings.TrimSpace(currentTitle)
		if title == "" {
			title = fallbackSectionTitle(d, slice)
		}
		rawBlocks := make([]Block, 0, len(slice))
		for _, rb := range slice {
			rawBlocks = append(rawBlocks, rb.block)
		}
		sections = append(sections, Section{
			Title:     title,
			Level:     currentLevel,
			HTML:      renderResolvedBlocksHTML(d, slice, opts),
			PlainText: renderResolvedBlocksText(d, slice),
			Blocks:    rawBlocks,
		})
	}

	for i, rb := range resolved {
		if rb.block.Kind != BlockParagraph || rb.block.Paragraph == nil {
			continue
		}
		if rb.para.HeadingLevel == splitLevel && !rb.para.IsTitle {
			headingText := strings.TrimSpace(paragraphTextWithMarker(rb.block.Paragraph, rb.para))
			if headingText == "" {
				continue
			}
			if i > start {
				flush(i)
			}
			start = i
			currentTitle = headingText
			currentLevel = rb.para.HeadingLevel
		}
	}
	flush(len(resolved))

	if len(sections) == 0 {
		return []Section{{
			Title:     fallbackSectionTitle(d, resolved),
			Level:     1,
			HTML:      renderResolvedBlocksHTML(d, resolved, opts),
			PlainText: renderResolvedBlocksText(d, resolved),
			Blocks:    d.Blocks,
		}}
	}
	return sections
}

func chooseSplitLevel(resolved []resolvedBlock) int {
	h1Count := 0
	h2Count := 0
	firstH1Idx := -1
	for i, rb := range resolved {
		if rb.block.Kind != BlockParagraph || rb.block.Paragraph == nil {
			continue
		}
		if rb.para.HeadingLevel == 1 && !rb.para.IsTitle && strings.TrimSpace(paragraphPlainText(rb.block.Paragraph)) != "" {
			h1Count++
			if firstH1Idx < 0 {
				firstH1Idx = i
			}
		} else if rb.para.HeadingLevel == 2 && strings.TrimSpace(paragraphPlainText(rb.block.Paragraph)) != "" {
			h2Count++
		}
	}
	if h1Count >= 2 {
		return 1
	}
	// If single Heading1 appears after substantial front matter, allow 2 sections (Front matter + H1).
	if h1Count == 1 && firstH1Idx > 5 && len(resolved)-firstH1Idx > 3 {
		return 1
	}
	if len(resolved) > 30 && h2Count >= 2 {
		return 2
	}
	return 0
}

func hasVisibleContent(slice []resolvedBlock) bool {
	for _, rb := range slice {
		if rb.block.Kind == BlockTable && rb.block.Table != nil && len(rb.block.Table.Rows) > 0 {
			return true
		}
		if rb.block.Kind == BlockParagraph && rb.block.Paragraph != nil {
			if strings.TrimSpace(paragraphPlainText(rb.block.Paragraph)) != "" {
				return true
			}
			for _, r := range rb.block.Paragraph.Runs {
				if r.ImagePath != "" {
					return true
				}
			}
		}
	}
	return false
}

func fallbackSectionTitle(doc *Document, slice []resolvedBlock) string {
	for _, rb := range slice {
		if rb.block.Kind == BlockParagraph && rb.block.Paragraph != nil {
			if rb.para.IsTitle || rb.para.HeadingLevel > 0 {
				t := strings.TrimSpace(paragraphTextWithMarker(rb.block.Paragraph, rb.para))
				if t != "" {
					return t
				}
			}
		}
	}
	if doc != nil && strings.TrimSpace(doc.Metadata.Title) != "" {
		return strings.TrimSpace(doc.Metadata.Title)
	}
	for _, rb := range slice {
		if rb.block.Kind == BlockParagraph && rb.block.Paragraph != nil {
			t := strings.TrimSpace(paragraphPlainText(rb.block.Paragraph))
			if t != "" {
				if len([]rune(t)) > 80 {
					runes := []rune(t)
					return string(runes[:80]) + "..."
				}
				return t
			}
		}
	}
	return "Document"
}

// RenderHTML renders the full Document into clean semantic HTML wrapped in <article class="worddoc-content">.
func (d *Document) RenderHTML(opts RenderOptions) string {
	resolved := d.resolveTopBlocks()
	return renderResolvedBlocksHTML(d, resolved, opts)
}

// PlainText returns reflowed plain text across the full document.
func (d *Document) PlainText() string {
	resolved := d.resolveTopBlocks()
	return renderResolvedBlocksText(d, resolved)
}

func renderResolvedBlocksText(doc *Document, blocks []resolvedBlock) string {
	var out strings.Builder
	for _, rb := range blocks {
		if rb.block.Kind == BlockParagraph && rb.block.Paragraph != nil {
			p := rb.block.Paragraph
			txt := paragraphTextWithMarker(p, rb.para)
			if txt == "" {
				continue
			}
			out.WriteString(txt)
			out.WriteString("\n\n")
		} else if rb.block.Kind == BlockTable && rb.block.Table != nil {
			for _, row := range rb.block.Table.Rows {
				var rowCells []string
				for _, cell := range row.Cells {
					if cell.VMerge == "continue" {
						continue
					}
					rowCells = append(rowCells, strings.TrimSpace(cellPlainText(doc, &cell)))
				}
				line := strings.Join(rowCells, "\t")
				if strings.TrimSpace(line) != "" {
					out.WriteString(line)
					out.WriteByte('\n')
				}
			}
			out.WriteByte('\n')
		}
	}
	return strings.TrimSpace(out.String())
}

func cellPlainText(doc *Document, cell *TableCell) string {
	var parts []string
	for _, b := range cell.Blocks {
		if b.Kind == BlockParagraph && b.Paragraph != nil {
			rp := ResolveParagraph(doc, b.Paragraph)
			t := strings.TrimSpace(paragraphTextWithMarker(b.Paragraph, rp))
			if t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, " ")
}

type listFrame struct {
	tag       string // "ul" or "ol"
	level     int
	numID     int
	hasOpenLI bool
}

type renderContext struct {
	doc          *Document
	cache        *styleCache
	opts         RenderOptions
	bodySizePt   float64
	bodyFamily   string
	tracker      *listTracker
	footnoteRefs []string
	endnoteRefs  []string
	seenFN       map[string]bool
	seenEN       map[string]bool
	seenIDs      map[string]bool
}

func renderResolvedBlocksHTML(doc *Document, blocks []resolvedBlock, opts RenderOptions) string {
	cache := newStyleCache(doc)
	rc := &renderContext{
		doc:        doc,
		cache:      cache,
		opts:       opts,
		bodySizePt: cache.bodySizePt,
		bodyFamily: EffectiveBodyFontFamily(doc),
		tracker:    newListTracker(doc),
		seenFN:     make(map[string]bool),
		seenEN:     make(map[string]bool),
		seenIDs:    make(map[string]bool),
	}

	var out strings.Builder
	out.WriteString(`<article class="worddoc-content">`)
	rc.writeResolvedBlocks(&out, blocks, false)

	if opts.IncludeFootnotes && doc != nil {
		rc.writeNotesSection(&out)
	}
	out.WriteString(`</article>`)
	return out.String()
}

func (rc *renderContext) writeResolvedBlocks(out *strings.Builder, blocks []resolvedBlock, inTableCell bool) {
	var listStack []listFrame

	closeListsToLevel := func(targetLevel int) {
		for len(listStack) > 0 && listStack[len(listStack)-1].level >= targetLevel {
			top := listStack[len(listStack)-1]
			listStack = listStack[:len(listStack)-1]
			if top.hasOpenLI {
				out.WriteString("</li>")
			}
			out.WriteString("</")
			out.WriteString(top.tag)
			out.WriteString(">")
		}
	}
	closeAllLists := func() {
		closeListsToLevel(-1)
	}

	for _, rb := range blocks {
		if rb.block.Kind == BlockTable && rb.block.Table != nil {
			closeAllLists()
			rc.writeTable(out, rb.block.Table)
			continue
		}
		if rb.block.Kind != BlockParagraph || rb.block.Paragraph == nil {
			continue
		}
		p := rb.block.Paragraph
		rp := rb.para

		innerHTML := rc.renderRunsHTML(p, rp)
		hasPageBreak := p.PageBreakBefore || rp.Para.PageBreakBefore.IsTrue()
		if !hasPageBreak {
			for _, r := range p.Runs {
				if r.IsPageBreak {
					hasPageBreak = true
					break
				}
			}
		}

		// Non-heading list items get grouped into <ul>/<ol>.
		if rp.HeadingLevel == 0 && rp.IsListItem {
			if strings.TrimSpace(innerHTML) == "" {
				continue
			}
			numID := 0
			if rp.ListNumID != nil {
				numID = *rp.ListNumID
			}
			tag, olType, olStart := listTagAttrs(rc.doc, numID, rp.ListLevel, rp.ListFormat)
			lvl := rp.ListLevel
			// Pop deeper lists or mismatched list tag at the same level.
			for len(listStack) > 0 {
				top := listStack[len(listStack)-1]
				if top.level > lvl || (top.level == lvl && (top.tag != tag || top.numID != numID)) {
					listStack = listStack[:len(listStack)-1]
					if top.hasOpenLI {
						out.WriteString("</li>")
					}
					out.WriteString("</")
					out.WriteString(top.tag)
					out.WriteString(">")
				} else {
					break
				}
			}
			if len(listStack) == 0 || listStack[len(listStack)-1].level < lvl {
				if tag == "ol" && rp.ListCounter > 1 {
					olStart = rp.ListCounter
				}
				out.WriteByte('<')
				out.WriteString(tag)
				if tag == "ol" {
					if olType != "" && olType != "1" {
						out.WriteString(` type="`)
						out.WriteString(olType)
						out.WriteString(`"`)
					}
					if olStart > 1 {
						out.WriteString(` start="`)
						out.WriteString(strconv.Itoa(olStart))
						out.WriteString(`"`)
					}
				}
				out.WriteByte('>')
				listStack = append(listStack, listFrame{tag: tag, level: lvl, numID: numID})
			} else if len(listStack) > 0 && listStack[len(listStack)-1].hasOpenLI {
				out.WriteString("</li>")
				listStack[len(listStack)-1].hasOpenLI = false
			}

			trimmedMarker := strings.TrimSuffix(rp.ListMarker, ".")
			customMarker := rp.ListMarker != "" && strings.Count(trimmedMarker, ".") >= 1 && (rp.ListFormat == "decimal" || strings.Contains(trimmedMarker, "-")) && rp.ListLevel > 0
			out.WriteString(`<li`)
			rc.writeParaBookmarksAttr(out, p)
			rc.writeParaAttrs(out, rp, true, inTableCell, customMarker)
			out.WriteByte('>')
			rc.writeExtraBookmarkAnchors(out, p)
			if customMarker {
				out.WriteString(`<span class="worddoc-list-marker">`)
				out.WriteString(html.EscapeString(rp.ListMarker))
				out.WriteString(`</span> `)
			}
			out.WriteString(innerHTML)
			listStack[len(listStack)-1].hasOpenLI = true
			continue
		}

		closeAllLists()

		if hasPageBreak && strings.TrimSpace(innerHTML) == "" {
			continue
		}

		if strings.TrimSpace(innerHTML) == "" && rp.Para.ShadingHex == "" {
			continue
		}

		if rp.HeadingLevel > 0 {
			tag := fmt.Sprintf("h%d", rp.HeadingLevel)
			out.WriteByte('<')
			out.WriteString(tag)
			rc.writeParaBookmarksAttr(out, p)
			if rp.IsTitle {
				out.WriteString(` class="worddoc-title"`)
			}
			rc.writeParaAttrs(out, rp, false, inTableCell, false)
			out.WriteByte('>')
			rc.writeExtraBookmarkAnchors(out, p)
			if rp.ListMarker != "" && rp.ListFormat != "bullet" && rp.ListFormat != "none" {
				out.WriteString(html.EscapeString(rp.ListMarker))
				out.WriteByte(' ')
			}
			out.WriteString(innerHTML)
			out.WriteString("</")
			out.WriteString(tag)
			out.WriteString(">")
			continue
		}

		tag := "p"
		classAttr := ""
		switch {
		case rp.Para.HeadingRole == "quote" || rp.Para.HasLeftBorder:
			tag = "blockquote"
			classAttr = "worddoc-blockquote"
		case rp.Para.HeadingRole == "subtitle":
			classAttr = "worddoc-subtitle"
		case rp.Para.HeadingRole == "toc" || p.InTOC:
			classAttr = "worddoc-toc"
		}

		out.WriteByte('<')
		out.WriteString(tag)
		rc.writeParaBookmarksAttr(out, p)
		if classAttr != "" {
			out.WriteString(` class="`)
			out.WriteString(classAttr)
			out.WriteString(`"`)
		}
		rc.writeParaAttrs(out, rp, false, inTableCell, false)
		out.WriteByte('>')
		rc.writeExtraBookmarkAnchors(out, p)
		out.WriteString(innerHTML)
		out.WriteString("</")
		out.WriteString(tag)
		out.WriteString(">")
	}

	closeAllLists()
}

func listTagAttrs(doc *Document, numID int, lvlIdx int, listFormat string) (tag string, olType string, start int) {
	if listFormat == "" || listFormat == "bullet" {
		return "ul", "", 1
	}
	start = 1
	if lvl := lookupListLevel(doc, &numID, &lvlIdx); lvl != nil && lvl.Start > 1 {
		start = lvl.Start
	}
	if doc != nil && doc.Numbering != nil {
		if inst, ok := doc.Numbering.Nums[numID]; ok {
			if ov, okOv := inst.StartOverrides[lvlIdx]; okOv && ov > 0 {
				start = ov
			}
		}
	}
	switch listFormat {
	case "lowerLetter":
		return "ol", "a", start
	case "upperLetter":
		return "ol", "A", start
	case "lowerRoman":
		return "ol", "i", start
	case "upperRoman":
		return "ol", "I", start
	default:
		return "ol", "1", start
	}
}

func (rc *renderContext) writeParaAttrs(out *strings.Builder, rp ResolvedParagraph, isListItem bool, inTableCell bool, customListMarker bool) {
	if alignStr := rp.Para.Align.String(); alignStr != "" && alignStr != "left" {
		out.WriteString(` align="`)
		out.WriteString(alignStr)
		out.WriteString(`"`)
	}

	var css strings.Builder
	var numBuf [32]byte
	addProp := func(prefix string, val string) {
		if css.Len() > 0 {
			css.WriteString("; ")
		}
		css.WriteString(prefix)
		css.WriteString(val)
	}
	addFloatProp := func(prefix string, val float64, prec int, unit string) {
		if css.Len() > 0 {
			css.WriteString("; ")
		}
		css.WriteString(prefix)
		css.Write(strconv.AppendFloat(numBuf[:0], val, 'f', prec, 64))
		css.WriteString(unit)
	}

	if customListMarker {
		addProp("list-style-type: ", "none")
	}
	bodySz := rc.bodySizePt
	if bodySz <= 0 {
		bodySz = 11.0
	}

	if !isListItem && !inTableCell {
		leftPt := 0.0
		if rp.Para.IndentLeftPt != nil && *rp.Para.IndentLeftPt > 1.0 {
			leftPt = *rp.Para.IndentLeftPt
		}
		firstPt := 0.0
		if rp.Para.FirstLinePt != nil {
			v := *rp.Para.FirstLinePt
			if v < 0 {
				// Suppress negative hanging indent on headings and center/right aligned paragraphs.
				if rp.HeadingLevel == 0 && rp.Para.Align != AlignCenter && rp.Para.Align != AlignRight && v < -2.0 {
					firstPt = v
					if leftPt < -firstPt {
						leftPt = -firstPt
					}
				}
			} else if v > 2.0 {
				firstPt = v
			}
		}
		if leftPt > 1.0 {
			em := clampFloat(leftPt/bodySz, 0, 12)
			if em >= 0.1 {
				addFloatProp("margin-left: ", em, 2, "em")
			}
		}
		if rp.Para.IndentRightPt != nil && *rp.Para.IndentRightPt > 1.0 {
			em := clampFloat(*rp.Para.IndentRightPt/bodySz, 0, 10)
			if em >= 0.1 {
				addFloatProp("margin-right: ", em, 2, "em")
			}
		}
		if firstPt > 2.0 || firstPt < -2.0 {
			em := clampFloat(firstPt/bodySz, -4, 6)
			if em >= 0.15 || em <= -0.15 {
				addFloatProp("text-indent: ", em, 2, "em")
			}
		}
	}

	if rp.HeadingLevel == 0 && !isListItem && !inTableCell {
		if rp.Para.SpaceBeforePt != nil && *rp.Para.SpaceBeforePt > 1.0 {
			em := clampFloat(*rp.Para.SpaceBeforePt/bodySz, 0, 4)
			if em >= 0.15 {
				addFloatProp("margin-top: ", em, 2, "em")
			}
		}
		if rp.Para.SpaceAfterPt != nil && *rp.Para.SpaceAfterPt > 1.0 {
			em := clampFloat(*rp.Para.SpaceAfterPt/bodySz, 0, 4)
			if em >= 0.15 {
				addFloatProp("margin-bottom: ", em, 2, "em")
			}
		}
	}

	if shd := normalizeHexColor(rp.Para.ShadingHex); shd != "" && !strings.EqualFold(shd, "auto") && !strings.EqualFold(shd, "FFFFFF") {
		addProp("background-color: #", shd)
	}
	if rp.Para.LineSpacingPt != nil && *rp.Para.LineSpacingPt > 0 {
		addFloatProp("line-height: ", clampFloat(*rp.Para.LineSpacingPt, 6, 120), 1, "pt")
	} else if rp.Para.LineSpacingMult != nil && *rp.Para.LineSpacingMult > 0 && math.Abs(*rp.Para.LineSpacingMult-1.0) > 0.05 {
		addFloatProp("line-height: ", clampFloat(*rp.Para.LineSpacingMult, 0.8, 3.0), 2, "")
	}

	if css.Len() > 0 {
		out.WriteString(` style="`)
		out.WriteString(css.String())
		out.WriteString(`"`)
	}
}

func (rc *renderContext) renderRunsHTML(p *Paragraph, rp ResolvedParagraph) string {
	var out strings.Builder
	bodySize := rc.bodySizePt
	if bodySize <= 0 {
		bodySize = 11.0
	}
	var cssBuf strings.Builder
	var numBuf [32]byte

	for i := range p.Runs {
		r := &p.Runs[i]
		res := rc.cache.resolveRun(rp.BaseChar, r)
		if res.Hidden {
			continue
		}
		if r.FootnoteID != "" {
			rc.seenNoteRef(r.FootnoteID, false)
			escID := html.EscapeString(r.FootnoteID)
			out.WriteString(`<a class="worddoc-fn-ref" href="#fn-`)
			out.WriteString(escID)
			out.WriteString(`"><sup>[`)
			out.WriteString(escID)
			out.WriteString(`]</sup></a>`)
			continue
		}
		if r.EndnoteID != "" {
			rc.seenNoteRef(r.EndnoteID, true)
			escID := html.EscapeString(r.EndnoteID)
			out.WriteString(`<a class="worddoc-fn-ref" href="#en-`)
			out.WriteString(escID)
			out.WriteString(`"><sup>[`)
			out.WriteString(escID)
			out.WriteString(`]</sup></a>`)
			continue
		}
		if r.ImagePath != "" {
			src := rc.formatImageSrc(r.ImagePath)
			if src != "" {
				out.WriteString(`<img src="`)
				out.WriteString(html.EscapeString(src))
				if r.ImageAlt != "" {
					out.WriteString(`" alt="`)
					out.WriteString(html.EscapeString(r.ImageAlt))
				}
				out.WriteString(`" />`)
			}
			continue
		}
		if r.IsRule {
			out.WriteString("<hr />")
			continue
		}
		if r.IsLineBreak {
			out.WriteString("<br />")
			continue
		}
		if r.IsTab {
			if p.InTOC || rp.Para.HeadingRole == "toc" {
				out.WriteString(" — ")
			} else {
				out.WriteString(`<span style="white-space:pre">&#9;</span>`)
			}
			continue
		}
		if r.Text == "" {
			continue
		}

		cssBuf.Reset()
		writeCSSProp := func(k, v string) {
			if cssBuf.Len() > 0 {
				cssBuf.WriteString("; ")
			}
			cssBuf.WriteString(k)
			cssBuf.WriteString(v)
		}
		if res.ColorHex != "" {
			writeCSSProp("color: #", res.ColorHex)
		}
		if res.HighlightHex != "" {
			writeCSSProp("background-color: #", res.HighlightHex)
		}
		if rp.HeadingLevel == 0 && res.HasSizeDiff {
			em := clampFloat(res.FontSizePt/bodySize, 0.65, 2.5)
			if cssBuf.Len() > 0 {
				cssBuf.WriteString("; ")
			}
			cssBuf.WriteString("font-size: ")
			cssBuf.Write(strconv.AppendFloat(numBuf[:0], em, 'f', 2, 64))
			cssBuf.WriteString("em")
		}
		if res.FontFamily != "" && !strings.EqualFold(res.FontFamily, rc.bodyFamily) && rp.HeadingLevel == 0 {
			if ff := formatCSSFontFamily(res.FontFamily); ff != "" {
				writeCSSProp("font-family: ", ff)
			}
		}
		if rp.HeadingLevel > 0 && rp.BaseChar.Bold.IsTrue() && !res.Bold {
			writeCSSProp("font-weight: ", "normal")
		}

		hasHref := false
		if r.Hyperlink != "" {
			href := strings.TrimSpace(r.Hyperlink)
			if safeHref(href) {
				hasHref = true
				out.WriteString(`<a href="`)
				out.WriteString(html.EscapeString(href))
				out.WriteString(`">`)
			}
		}
		hasBold := (rp.HeadingLevel == 0 && res.Bold) || (rp.HeadingLevel > 0 && res.DirectBold && !rp.BaseChar.Bold.IsTrue())
		if hasBold {
			out.WriteString("<b>")
		}
		if res.Italic {
			out.WriteString("<i>")
		}
		if res.Underline {
			out.WriteString("<u>")
		}
		if res.Strike {
			out.WriteString("<s>")
		}
		if res.Caps {
			out.WriteString(`<span class="uppercase">`)
		}
		if res.SmallCaps {
			out.WriteString(`<span class="small-caps">`)
		}
		switch res.VertAlign {
		case "superscript":
			out.WriteString("<sup>")
		case "subscript":
			out.WriteString("<sub>")
		}
		if cssBuf.Len() > 0 {
			out.WriteString(`<span style="`)
			out.WriteString(cssBuf.String())
			out.WriteString(`">`)
		}

		out.WriteString(html.EscapeString(r.Text))

		if cssBuf.Len() > 0 {
			out.WriteString("</span>")
		}
		switch res.VertAlign {
		case "superscript":
			out.WriteString("</sup>")
		case "subscript":
			out.WriteString("</sub>")
		}
		if res.SmallCaps {
			out.WriteString("</span>")
		}
		if res.Caps {
			out.WriteString("</span>")
		}
		if res.Strike {
			out.WriteString("</s>")
		}
		if res.Underline {
			out.WriteString("</u>")
		}
		if res.Italic {
			out.WriteString("</i>")
		}
		if hasBold {
			out.WriteString("</b>")
		}
		if hasHref {
			out.WriteString("</a>")
		}
	}

	return out.String()
}

func (rc *renderContext) seenNoteRef(id string, endnote bool) {
	if endnote {
		if !rc.seenEN[id] {
			rc.seenEN[id] = true
			rc.endnoteRefs = append(rc.endnoteRefs, id)
		}
	} else {
		if !rc.seenFN[id] {
			rc.seenFN[id] = true
			rc.footnoteRefs = append(rc.footnoteRefs, id)
		}
	}
}

func (rc *renderContext) writeNotesSection(out *strings.Builder) {
	hasFN := len(rc.footnoteRefs) > 0 && len(rc.doc.Footnotes) > 0
	hasEN := len(rc.endnoteRefs) > 0 && len(rc.doc.Endnotes) > 0
	if !hasFN && !hasEN {
		return
	}
	out.WriteString(`<section class="worddoc-footnotes"><hr /><ol>`)
	if hasFN {
		for _, id := range rc.footnoteRefs {
			blks := rc.doc.Footnotes[id]
			if len(blks) == 0 {
				continue
			}
			escID := html.EscapeString(id)
			out.WriteString(`<li id="fn-`)
			out.WriteString(escID)
			out.WriteString(`">`)
			rc.writeResolvedBlocks(out, rc.resolveSlice(blks, CharProps{}), true)
			out.WriteString(`</li>`)
		}
	}
	if hasEN {
		for _, id := range rc.endnoteRefs {
			blks := rc.doc.Endnotes[id]
			if len(blks) == 0 {
				continue
			}
			escID := html.EscapeString(id)
			out.WriteString(`<li id="en-`)
			out.WriteString(escID)
			out.WriteString(`">`)
			rc.writeResolvedBlocks(out, rc.resolveSlice(blks, CharProps{}), true)
			out.WriteString(`</li>`)
		}
	}
	out.WriteString(`</ol></section>`)
}

func sanitizeBookmarkID(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == ':' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func (rc *renderContext) writeParaBookmarksAttr(out *strings.Builder, p *Paragraph) {
	if p == nil || len(p.Bookmarks) == 0 {
		return
	}
	for _, bm := range p.Bookmarks {
		id := sanitizeBookmarkID(bm)
		if id != "" && !rc.seenIDs[id] {
			rc.seenIDs[id] = true
			out.WriteString(` id="`)
			out.WriteString(html.EscapeString(id))
			out.WriteByte('"')
			return
		}
	}
}

func (rc *renderContext) writeExtraBookmarkAnchors(out *strings.Builder, p *Paragraph) {
	if p == nil || len(p.Bookmarks) <= 1 {
		return
	}
	for _, bm := range p.Bookmarks[1:] {
		id := sanitizeBookmarkID(bm)
		if id != "" && !rc.seenIDs[id] {
			rc.seenIDs[id] = true
			out.WriteString(`<a id="`)
			out.WriteString(html.EscapeString(id))
			out.WriteString(`"></a>`)
		}
	}
}

func (rc *renderContext) resolveSlice(blocks []Block, cellChar CharProps) []resolvedBlock {
	out := make([]resolvedBlock, 0, len(blocks))
	for _, b := range blocks {
		if b.Kind == BlockParagraph && b.Paragraph != nil {
			rp := rc.cache.resolveParagraph(b.Paragraph)
			rp.BaseChar = mergeCharProps(cellChar, rp.BaseChar)
			if rp.ListNumID != nil && *rp.ListNumID > 0 && rc.tracker != nil {
				rp.ListMarker, rp.ListCounter = rc.tracker.nextMarkerWithCount(*rp.ListNumID, rp.ListLevel)
			}
			cleanParagraphArtifactRuns(b.Paragraph)
			out = append(out, resolvedBlock{block: b, para: rp})
		} else {
			out = append(out, resolvedBlock{block: b})
		}
	}
	return out
}

func collectTableStyleChain(doc *Document, styleID string) []*Style {
	if doc == nil || styleID == "" {
		return nil
	}
	var chain []*Style
	visited := make(map[string]bool)
	cur := styleID
	for cur != "" && len(chain) < MaxStyleChainDepth {
		low := strings.ToLower(strings.TrimSpace(cur))
		if visited[low] {
			break
		}
		visited[low] = true
		st := findStyle(doc, cur)
		if st == nil {
			break
		}
		chain = append(chain, st)
		cur = st.BasedOn
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func cnfBit(cnf string, idx int) (val bool, set bool) {
	if len(cnf) > idx && (cnf[idx] == '0' || cnf[idx] == '1') {
		return cnf[idx] == '1', true
	}
	return false, false
}

func resolveCellTableStyle(chain []*Style, tbl *Table, row TableRow, cell TableCell, rIdx, totalRows, colIdx, totalCols int) (shading, valign string, align Align, charP CharProps, paraP ParaProps) {
	if len(chain) == 0 {
		return tbl.ShadingHex, "", 0, CharProps{}, ParaProps{}
	}
	var baseChar CharProps
	var basePara ParaProps
	for _, st := range chain {
		baseChar = mergeCharProps(baseChar, st.Char)
		basePara = mergeParaProps(basePara, st.Para)
		if st.TableCellShading != "" {
			shading = st.TableCellShading
		}
		if st.TableCellVAlign != "" {
			valign = st.TableCellVAlign
		}
		if st.Para.Align != 0 {
			align = st.Para.Align
		}
		if whole := st.TableStyleParts["wholeTable"]; whole != nil {
			baseChar = mergeCharProps(baseChar, whole.Char)
			if whole.CellShading != "" {
				shading = whole.CellShading
			}
			if whole.CellVAlign != "" {
				valign = whole.CellVAlign
			}
			if whole.Align != 0 {
				align = whole.Align
			}
		}
	}
	if align != 0 && basePara.Align == AlignUnset {
		basePara.Align = align
	}
	if tbl.ShadingHex != "" {
		shading = tbl.ShadingHex
	}

	cnf := cell.CnfStyle
	if cnf == "" {
		cnf = row.CnfStyle
	}
	checkCond := func(bitIdx int, fallback bool) bool {
		if b, ok := cnfBit(cnf, bitIdx); ok {
			return b
		}
		return fallback
	}
	isFirstRow := checkCond(0, (tbl.Look.FirstRow || !tbl.Look.HasLook) && (row.IsHeader || rIdx == 0))
	isLastRow := checkCond(1, tbl.Look.LastRow && rIdx == totalRows-1)
	isFirstCol := checkCond(2, tbl.Look.FirstCol && colIdx == 0)
	isLastCol := checkCond(3, tbl.Look.LastCol && totalCols > 0 && colIdx == totalCols-1)
	isBand1V := checkCond(4, tbl.Look.HasLook && !tbl.Look.NoVBand && !isFirstCol && !isLastCol && colIdx%2 == 1)
	isBand2V := checkCond(5, tbl.Look.HasLook && !tbl.Look.NoVBand && !isFirstCol && !isLastCol && colIdx%2 == 0)
	isBand1H := checkCond(6, tbl.Look.HasLook && !tbl.Look.NoHBand && !isFirstRow && !isLastRow && rIdx%2 == 1)
	isBand2H := checkCond(7, tbl.Look.HasLook && !tbl.Look.NoHBand && !isFirstRow && !isLastRow && rIdx%2 == 0)
	isNE := checkCond(8, isFirstRow && isLastCol)
	isNW := checkCond(9, isFirstRow && isFirstCol)
	isSE := checkCond(10, isLastRow && isLastCol)
	isSW := checkCond(11, isLastRow && isFirstCol)

	applyPart := func(partName string) {
		for _, st := range chain {
			if p := st.TableStyleParts[partName]; p != nil {
				baseChar = mergeCharProps(baseChar, p.Char)
				if p.CellShading != "" {
					shading = p.CellShading
				}
				if p.CellVAlign != "" {
					valign = p.CellVAlign
				}
				if p.Align != 0 {
					align = p.Align
					basePara.Align = p.Align
				}
			}
		}
	}
	if isBand2V {
		applyPart("band2Vert")
	}
	if isBand1V {
		applyPart("band1Vert")
	}
	if isBand2H {
		applyPart("band2Horz")
	}
	if isBand1H {
		applyPart("band1Horz")
	}
	if isLastCol {
		applyPart("lastCol")
	}
	if isFirstCol {
		applyPart("firstCol")
	}
	if isLastRow {
		applyPart("lastRow")
	}
	if isFirstRow {
		applyPart("firstRow")
	}
	if isNW {
		applyPart("nwCell")
	}
	if isNE {
		applyPart("neCell")
	}
	if isSW {
		applyPart("swCell")
	}
	if isSE {
		applyPart("seCell")
	}
	return shading, valign, align, baseChar, basePara
}

func (rc *renderContext) writeTable(out *strings.Builder, tbl *Table) {
	if tbl == nil || len(tbl.Rows) == 0 {
		return
	}
	// Resolve vMerge spans per grid column.
	rowSpans := computeTableRowSpans(tbl)
	styleChain := collectTableStyleChain(rc.doc, tbl.StyleID)
	totalRows := len(tbl.Rows)
	totalCols := 0
	for _, r := range tbl.Rows {
		cols := 0
		for _, c := range r.Cells {
			cs := c.ColSpan
			if cs < 1 {
				cs = 1
			}
			cols += cs
		}
		if cols > totalCols {
			totalCols = cols
		}
	}

	out.WriteString(`<div class="novelhub-table-wrapper"><table class="novelhub-table">`)
	inHead := false
	inBody := false

	for rIdx, row := range tbl.Rows {
		if row.IsHeader && !inBody {
			if !inHead {
				out.WriteString("<thead>")
				inHead = true
			}
		} else {
			if inHead {
				out.WriteString("</thead>")
				inHead = false
			}
			if !inBody {
				out.WriteString("<tbody>")
				inBody = true
			}
		}

		out.WriteString("<tr>")
		colIdx := 0
		for cIdx, cell := range row.Cells {
			colSpan := cell.ColSpan
			if colSpan < 1 {
				colSpan = 1
			}
			if cell.VMerge == "continue" {
				colIdx += colSpan
				continue
			}
			cellTag := "td"
			if row.IsHeader && !inBody {
				cellTag = "th"
			}
			out.WriteByte('<')
			out.WriteString(cellTag)
			if colSpan > 1 {
				out.WriteString(` colspan="`)
				out.WriteString(strconv.Itoa(colSpan))
				out.WriteByte('"')
			}
			rowSpan := cell.RowSpan
			if rowSpan < 1 && rIdx < len(rowSpans) && cIdx < len(rowSpans[rIdx]) {
				rowSpan = rowSpans[rIdx][cIdx]
			}
			if rowSpan > 1 {
				out.WriteString(` rowspan="`)
				out.WriteString(strconv.Itoa(rowSpan))
				out.WriteByte('"')
			}

			stShading, stVAlign, stAlign, stChar, stPara := resolveCellTableStyle(styleChain, tbl, row, cell, rIdx, totalRows, colIdx, totalCols)
			shdHex := cell.ShadingHex
			if shdHex == "" {
				shdHex = stShading
			}
			vAlign := cell.VAlign
			if vAlign == "" {
				vAlign = stVAlign
			}
			cAlign := cell.Align
			if cAlign == 0 {
				cAlign = stAlign
			}

			var cellCSS strings.Builder
			if shd := normalizeHexColor(shdHex); shd != "" && !strings.EqualFold(shd, "auto") {
				cellCSS.WriteString("background-color: #")
				cellCSS.WriteString(shd)
			}
			if va := renderVAlignCSS(vAlign); va != "" {
				if cellCSS.Len() > 0 {
					cellCSS.WriteString("; ")
				}
				cellCSS.WriteString("vertical-align: ")
				cellCSS.WriteString(va)
			}
			if a := cAlign.String(); a != "" {
				if cellCSS.Len() > 0 {
					cellCSS.WriteString("; ")
				}
				cellCSS.WriteString("text-align: ")
				cellCSS.WriteString(a)
			}
			if cellCSS.Len() > 0 {
				out.WriteString(` style="`)
				out.WriteString(cellCSS.String())
				out.WriteString(`"`)
			}
			out.WriteByte('>')

			cellBlks := rc.resolveSlice(cell.Blocks, stChar)
			for ci := range cellBlks {
				if cellBlks[ci].block.Kind == BlockParagraph && cellBlks[ci].block.Paragraph != nil {
					bp := cellBlks[ci].block.Paragraph
					if bp.Props.StyleID == "" || bp.Props.StyleID == "Normal" {
						cellBlks[ci].para.Para = mergeParaProps(stPara, bp.Props)
					} else {
						if cellBlks[ci].para.Para.Align == AlignUnset && stPara.Align != AlignUnset {
							cellBlks[ci].para.Para.Align = stPara.Align
						}
						if cellBlks[ci].para.Para.SpaceAfterPt == nil && stPara.SpaceAfterPt != nil {
							cellBlks[ci].para.Para.SpaceAfterPt = stPara.SpaceAfterPt
						}
						if cellBlks[ci].para.Para.LineSpacingMult == nil && stPara.LineSpacingMult != nil {
							cellBlks[ci].para.Para.LineSpacingMult = stPara.LineSpacingMult
						}
					}
				}
			}
			rc.writeResolvedBlocks(out, cellBlks, true)
			out.WriteString("</")
			out.WriteString(cellTag)
			out.WriteString(">")
			colIdx += colSpan
		}
		out.WriteString("</tr>")
	}

	if inHead {
		out.WriteString("</thead>")
	}
	if inBody {
		out.WriteString("</tbody>")
	}
	out.WriteString("</table></div>")
}

func computeTableRowSpans(tbl *Table) [][]int {
	spans := make([][]int, len(tbl.Rows))
	type openMerge struct {
		rowIdx  int
		cellIdx int
	}
	activeCols := make(map[int]openMerge)

	for rIdx, row := range tbl.Rows {
		spans[rIdx] = make([]int, len(row.Cells))
		col := 0
		for cIdx, cell := range row.Cells {
			cs := cell.ColSpan
			if cs < 1 {
				cs = 1
			}
			spans[rIdx][cIdx] = 1
			switch cell.VMerge {
			case "restart":
				for k := 0; k < cs; k++ {
					activeCols[col+k] = openMerge{rowIdx: rIdx, cellIdx: cIdx}
				}
			case "continue":
				if om, ok := activeCols[col]; ok {
					// Increment once per continuing row if this cell sits at the start col.
					spans[om.rowIdx][om.cellIdx]++
				}
			default:
				for k := 0; k < cs; k++ {
					delete(activeCols, col+k)
				}
			}
			col += cs
		}
	}
	return spans
}

func (rc *renderContext) formatImageSrc(raw string) string {
	p := filepath.ToSlash(strings.TrimLeft(raw, "/"))
	if p == "" {
		return ""
	}
	if rc.opts.StripImageDir != "" && strings.HasPrefix(p, rc.opts.StripImageDir) {
		p = strings.TrimPrefix(p, rc.opts.StripImageDir)
	}
	if rc.opts.ImagePrefix != "" && !strings.HasPrefix(p, rc.opts.ImagePrefix) {
		p = rc.opts.ImagePrefix + p
	}
	return p
}

func paragraphPlainText(p *Paragraph) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	for _, r := range p.Runs {
		if r.Props.Hidden.IsTrue() {
			continue
		}
		if r.IsTab {
			b.WriteByte('\t')
			continue
		}
		if r.IsLineBreak {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(r.Text)
	}
	return strings.TrimSpace(b.String())
}

func paragraphTextWithMarker(p *Paragraph, rp ResolvedParagraph) string {
	base := paragraphPlainText(p)
	if base == "" {
		return ""
	}
	if rp.IsListItem && rp.ListMarker != "" {
		return rp.ListMarker + " " + base
	}
	if rp.HeadingLevel > 0 && rp.ListMarker != "" && rp.ListFormat != "bullet" && rp.ListFormat != "none" {
		return rp.ListMarker + " " + base
	}
	return base
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func cleanParagraphArtifactRuns(p *Paragraph) {
	if p == nil || len(p.Runs) == 0 {
		return
	}
	for i := range p.Runs {
		if p.Runs[i].Text == "" {
			continue
		}
		trimmed := strings.TrimLeft(p.Runs[i].Text, " \t")
		for _, prefix := range []string{"□?", "□ ?", "\uF0B7", "\uF0A7", "\uF06F", "\uF076", "\uF0D8"} {
			if strings.HasPrefix(trimmed, prefix) {
				rest := strings.TrimLeft(strings.TrimPrefix(trimmed, prefix), " \t")
				p.Runs[i].Text = "• " + rest
				break
			}
		}
		break
	}
}

func formatCSSFontFamily(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == ','
	})
	var cleaned []string
	seen := make(map[string]bool)
	for _, part := range parts {
		p := sanitizeFontName(part)
		low := strings.ToLower(p)
		if p == "" || low == "serif" || low == "sans-serif" || low == "monospace" || seen[low] {
			continue
		}
		seen[low] = true
		cleaned = append(cleaned, "'"+p+"'")
	}
	if len(cleaned) == 0 {
		return ""
	}
	generic := "serif"
	lowFirst := strings.ToLower(cleaned[0])
	switch {
	case strings.Contains(lowFirst, "mono") || strings.Contains(lowFirst, "courier") || strings.Contains(lowFirst, "consolas") || strings.Contains(lowFirst, "menlo"):
		generic = "monospace"
	case strings.Contains(lowFirst, "sans") || strings.Contains(lowFirst, "arial") || strings.Contains(lowFirst, "calibri") ||
		strings.Contains(lowFirst, "helvetica") || strings.Contains(lowFirst, "segoe") || strings.Contains(lowFirst, "tahoma") ||
		strings.Contains(lowFirst, "verdana") || strings.Contains(lowFirst, "roboto") || strings.Contains(lowFirst, "inter"):
		generic = "sans-serif"
	}
	return strings.Join(cleaned, ", ") + ", " + generic
}

func sanitizeFontName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			continue
		}
		switch r {
		case '\'', '"', ';', '<', '>', '\\', ':', '(', ')', '{', '}':
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// safeHref permits only document-internal fragments (#...) and safe external web/mail links
// (http://, https://, mailto:), matching storytold craft-pdf safe_url semantics and rejecting
// ASCII control characters that browsers strip when sniffing schemes (e.g. "java\tscript:").
func safeHref(href string) bool {
	u := strings.TrimSpace(href)
	if u == "" {
		return false
	}
	for i := 0; i < len(u); i++ {
		if u[i] < 0x20 || u[i] == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(u, "#") {
		return len(u) > 1
	}
	colon := strings.IndexByte(u, ':')
	if colon <= 0 {
		return false
	}
	scheme := strings.ToLower(u[:colon])
	rest := u[colon+1:]
	switch scheme {
	case "http", "https":
		if !strings.HasPrefix(rest, "//") {
			return false
		}
		after := rest[2:]
		auth := after
		if idx := strings.IndexAny(after, "/?#\\"); idx >= 0 {
			auth = after[:idx]
		}
		if at := strings.LastIndexByte(auth, '@'); at >= 0 {
			auth = auth[at+1:]
		}
		host := auth
		if strings.HasPrefix(auth, "[") {
			if closeIdx := strings.IndexByte(auth, ']'); closeIdx > 1 {
				host = auth[1:closeIdx]
			} else {
				return false
			}
		} else if colIdx := strings.IndexByte(auth, ':'); colIdx >= 0 {
			host = auth[:colIdx]
		}
		return host != ""
	case "mailto":
		toPart := rest
		query := ""
		if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
			toPart = rest[:qIdx]
			query = rest[qIdx+1:]
		}
		if strings.TrimSpace(toPart) != "" {
			return true
		}
		for _, kv := range strings.Split(query, "&") {
			k, v, ok := strings.Cut(kv, "=")
			if ok && strings.EqualFold(k, "to") && strings.TrimSpace(v) != "" {
				return true
			}
		}
		return false
	default:
		return false
	}
}
