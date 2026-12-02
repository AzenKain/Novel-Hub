package worddoc

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"path"
	"strings"
	"unicode/utf8"

	"novelhub/pkg/ebookparse/defaultcover"
)

var wordCoverTheme = defaultcover.CardTheme{
	IDPrefix:  "wc",
	BgTop:     "#1D4ED8",
	BgBottom:  "#1E3A8A",
	HeaderBg:  "#1D4ED8",
	BadgeBg:   "#60A5FA",
	BadgeText: "#0F172A",
	SubColor:  "#BFDBFE",
}

// RenderCoverSVG generates a WordCraft-styled blue SVG document cover with miniature Page 1 layout preview.
func (d *Document) RenderCoverSVG() []byte {
	return d.RenderCoverSVGWithMeta("", "", "")
}

// RenderCoverSVGWithMeta generates a WordCraft-styled blue SVG document cover using resolved format/title/author metadata.
func (d *Document) RenderCoverSVGWithMeta(format, title, author string) []byte {
	if d == nil {
		return RenderFallbackCoverSVG(format, title, author)
	}

	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = strings.ToUpper(strings.TrimSpace(string(d.Format)))
	}
	if badge == "" {
		badge = "DOCX"
	}

	resolvedTitle := strings.TrimSpace(title)
	if resolvedTitle == "" {
		resolvedTitle = strings.TrimSpace(d.Metadata.Title)
	}
	if resolvedTitle == "" {
		resolvedTitle = "Document"
	}

	resolvedAuthor := strings.TrimSpace(author)
	if resolvedAuthor == "" {
		resolvedAuthor = strings.TrimSpace(d.Metadata.Author)
	}

	wordCount, h1Count := collectWordDocMetrics(d)
	sub := buildWordSubtitle(resolvedAuthor, h1Count, wordCount)
	bodySVG := renderWordPage1Body(d)

	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        wordCoverTheme,
		Badge:        badge,
		Title:        resolvedTitle,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		BodySVG:      bodySVG,
	})
}

// RenderFallbackCoverSVG generates a WordCraft-styled blue fallback cover when a Word document cannot be parsed.
func RenderFallbackCoverSVG(format, title, author string) []byte {
	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = "DOCX"
	}
	sub := strings.TrimSpace(author)
	if sub == "" {
		sub = "Word document"
	}
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        wordCoverTheme,
		Badge:        badge,
		Title:        title,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		BodySVG:      defaultcover.RenderSkeletonBody("#2563EB", "#EFF6FF", "#1E3A8A", "Document"),
	})
}

func collectWordDocMetrics(d *Document) (wordCount int, h1Count int) {
	for _, blk := range d.Blocks {
		switch blk.Kind {
		case BlockParagraph:
			if blk.Paragraph == nil {
				continue
			}
			plain := strings.TrimSpace(paragraphPlainText(blk.Paragraph))
			if plain == "" {
				continue
			}
			wordCount += len(strings.Fields(plain))
			rp := ResolveParagraph(d, blk.Paragraph)
			if rp.HeadingLevel == 1 && !rp.IsTitle && !blk.Paragraph.InTOC {
				h1Count++
			}
		case BlockTable:
			if blk.Table == nil {
				continue
			}
			for _, row := range blk.Table.Rows {
				for _, cell := range row.Cells {
					if cell.VMerge == "continue" {
						continue
					}
					if t := cellPlainText(d, &cell); t != "" {
						wordCount += len(strings.Fields(t))
					}
				}
			}
		}
	}
	return wordCount, h1Count
}

func renderWordPage1Body(d *Document) string {
	const (
		pageW    = 460.0
		pageH    = 466.0
		marginX  = 28.0
		rightX   = 432.0
		centerX  = 230.0
		usableW  = rightX - marginX
		maxPageY = 450.0
	)

	var pageContent strings.Builder
	curY := 26.0
	rendered := 0
	embeddedImgCount := 0
	tracker := newListTracker(d)
	bodySize := EffectiveBodyFontSize(d)

	for _, blk := range d.Blocks {
		if curY > maxPageY {
			break
		}
		switch blk.Kind {
		case BlockParagraph:
			p := blk.Paragraph
			if p == nil {
				continue
			}
			rp := ResolveParagraph(d, p)
			if rp.ListNumID != nil && *rp.ListNumID > 0 {
				rp.ListMarker, rp.ListCounter = tracker.nextMarkerWithCount(*rp.ListNumID, rp.ListLevel)
			}
			if p.InTOC {
				continue
			}

			// Stop cleanly at explicit or Word-rendered Page 1 -> Page 2 boundary.
			if rendered > 0 && (p.PageBreakBefore || rp.Para.PageBreakBefore.IsTrue() || paragraphStartsWithPageBreak(p)) {
				curY = maxPageY + 100
				break
			}

			if rendered > 0 && rp.Para.SpaceBeforePt != nil && *rp.Para.SpaceBeforePt > 0 {
				gap := math.Min(34.0, *rp.Para.SpaceBeforePt*0.35)
				if curY+gap <= maxPageY-18 {
					curY += gap
				}
			}

			// 1. Render Page 1 centered/inline raster logo or illustration when small & bounded.
			hasText := strings.TrimSpace(paragraphPlainText(p)) != ""
			var hasRule bool
			for ri := range p.Runs {
				r := &p.Runs[ri]
				if r.IsRule {
					hasRule = true
				}
				if rendered > 0 && hasText == false && (r.IsPageBreak || r.IsSoftPageBreak) {
					curY = maxPageY + 100
					break
				}
				if r.ImagePath != "" && embeddedImgCount < 2 {
					if imgSVG, imgH := renderWordEmbeddedImage(d, r.ImagePath, rp.Para.Align, curY, marginX, rightX, maxPageY); imgSVG != "" {
						pageContent.WriteString(imgSVG)
						curY += imgH + 8
						embeddedImgCount++
						rendered++
					}
				}
			}
			if curY > maxPageY {
				break
			}
			if !hasText {
				continue
			}

			// Advance mid-paragraph breaks only after rendering blocks before break? Stop before trailing break block.
			if tabCols := splitTabbedColumns(p); len(tabCols) == 2 && utf8.RuneCountInString(tabCols[0]) <= 32 && utf8.RuneCountInString(tabCols[1]) <= 64 {
				colBold, colColor := dominantRunStyle(d, rp, p)
				fw := "500"
				if colBold {
					fw = "700"
				}
				fmt.Fprintf(&pageContent,
					`<text x="72" y="%.1f" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="%s" fill="%s">%s</text>`,
					curY, fw, colColor, defaultcover.EscapeXML(defaultcover.TruncateRunes(tabCols[0], 26)))
				valLines := defaultcover.WrapLines(tabCols[1], 24, 2)
				for li, vl := range valLines {
					if curY+float64(li)*14 > maxPageY {
						break
					}
					fmt.Fprintf(&pageContent,
						`<text x="236" y="%.1f" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="%s" fill="%s">%s</text>`,
						curY+float64(li)*14, fw, colColor, defaultcover.EscapeXML(vl))
				}
				curY += float64(max(1, len(valLines)))*14 + 5
				rendered++
				continue
			}

			plain := strings.TrimSpace(paragraphPlainText(p))
			if rp.ListMarker != "" {
				plain = rp.ListMarker + " " + plain
			}
			plain = defaultcover.SanitizeText(plain)
			if plain == "" {
				continue
			}

			fsPt, bold, italic, underline, fill := resolveParagraphTypography(d, rp, p, bodySize)
			svgSize, lineH, maxRunes := mapWordFontMetrics(fsPt, rp, rp.Para.Align)
			maxLines := 4
			if fsPt >= 16 {
				maxLines = 5
			}
			lines := defaultcover.WrapLines(plain, maxRunes, maxLines)
			if len(lines) == 0 {
				continue
			}

			anchor := "start"
			xPos := marginX
			switch rp.Para.Align {
			case AlignCenter:
				anchor = "middle"
				xPos = centerX
			case AlignRight:
				anchor = "end"
				xPos = rightX
			}

			fwAttr := ""
			if bold {
				fwAttr = ` font-weight="700"`
			}
			fiAttr := ""
			if italic {
				fiAttr = ` font-style="italic"`
			}
			tdAttr := ""
			if underline {
				tdAttr = ` text-decoration="underline"`
			}

			for li, line := range lines {
				if curY+float64(li)*lineH > maxPageY {
					break
				}
				fmt.Fprintf(&pageContent,
					`<text x="%.1f" y="%.1f" text-anchor="%s" font-family="system-ui,-apple-system,sans-serif" font-size="%.1f"%s%s%s fill="%s">%s</text>`,
					xPos, curY+float64(li)*lineH, anchor, svgSize, fwAttr, fiAttr, tdAttr, fill, defaultcover.EscapeXML(line))
				rendered++
			}
			curY += float64(len(lines))*lineH + 5
			if hasRule && rp.Para.Align == AlignCenter && curY <= maxPageY {
				fmt.Fprintf(&pageContent, `<line x1="150" y1="%.1f" x2="310" y2="%.1f" stroke="#475569" stroke-width="1"/>`, curY-3, curY-3)
				curY += 4
			}

		case BlockTable:
			if blk.Table == nil || len(blk.Table.Rows) == 0 {
				continue
			}
			tableSVG, usedH := renderWordTablePreview(d, blk.Table, curY, marginX, usableW, maxPageY)
			if tableSVG != "" {
				pageContent.WriteString(tableSVG)
				curY += usedH + 8
				rendered++
			}
		}
	}

	if rendered == 0 {
		return defaultcover.RenderSkeletonBody("#2563EB", "#EFF6FF", "#1E3A8A", "Document")
	}

	var out strings.Builder
	out.WriteString(`<rect x="44" y="194" width="312" height="320" rx="8" fill="#FFFFFF" stroke="#CBD5E1" stroke-width="1"/>`)
	out.WriteString(`<rect x="44" y="194" width="312" height="4" rx="2" fill="#2563EB"/>`)
	fmt.Fprintf(&out, `<svg x="48" y="202" width="304" height="308" viewBox="0 0 %.0f %.0f" preserveAspectRatio="xMidYMin meet">`, pageW, pageH)
	out.WriteString(pageContent.String())
	out.WriteString(`</svg>`)
	return out.String()
}

func paragraphStartsWithPageBreak(p *Paragraph) bool {
	if p == nil {
		return false
	}
	seenText := false
	for _, r := range p.Runs {
		if (r.IsPageBreak || r.IsSoftPageBreak) && !seenText {
			return true
		}
		if strings.TrimSpace(r.Text) != "" || r.ImagePath != "" {
			seenText = true
		}
	}
	return false
}

func splitTabbedColumns(p *Paragraph) []string {
	if p == nil {
		return nil
	}
	hasTab := false
	var raw strings.Builder
	for _, r := range p.Runs {
		if r.IsTab {
			hasTab = true
			raw.WriteByte('\t')
		} else {
			raw.WriteString(r.Text)
		}
	}
	if !hasTab {
		return nil
	}
	rawParts := strings.Split(raw.String(), "\t")
	cols := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		if clean := defaultcover.SanitizeText(part); clean != "" {
			cols = append(cols, clean)
		}
	}
	return cols
}

func dominantRunStyle(d *Document, rp ResolvedParagraph, p *Paragraph) (bold bool, color string) {
	color = "#1E293B"
	for ri := range p.Runs {
		r := &p.Runs[ri]
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		rc := ResolveRun(d, rp.BaseChar, r)
		if rc.Bold {
			bold = true
		}
		if rc.ColorHex != "" && rc.ColorHex != "auto" && !strings.EqualFold(rc.ColorHex, "000000") && !strings.EqualFold(rc.ColorHex, "FFFFFF") && isWordHexRGB(rc.ColorHex) {
			color = "#" + rc.ColorHex
		}
		break
	}
	return bold, color
}

func resolveParagraphTypography(d *Document, rp ResolvedParagraph, p *Paragraph, bodySize float64) (sizePt float64, bold, italic, underline bool, color string) {
	sizePt = bodySize
	if rp.BaseChar.FontSizePt != nil && *rp.BaseChar.FontSizePt > 0 {
		sizePt = *rp.BaseChar.FontSizePt
	}
	color = "#334155"
	hasRun := false
	for ri := range p.Runs {
		r := &p.Runs[ri]
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		rc := ResolveRun(d, rp.BaseChar, r)
		if !hasRun || rc.FontSizePt > sizePt {
			sizePt = rc.FontSizePt
		}
		if rc.Bold {
			bold = true
		}
		if rc.Italic {
			italic = true
		}
		if rc.Underline {
			underline = true
		}
		if !hasRun && rc.ColorHex != "" && rc.ColorHex != "auto" && !strings.EqualFold(rc.ColorHex, "000000") && !strings.EqualFold(rc.ColorHex, "FFFFFF") && isWordHexRGB(rc.ColorHex) {
			color = "#" + rc.ColorHex
		}
		hasRun = true
	}
	if rp.HeadingLevel > 0 || rp.IsTitle {
		bold = true
		if rp.HeadingLevel == 1 && !rp.IsTitle && sizePt <= bodySize+1 {
			sizePt = bodySize + 4
		}
		if color == "#334155" {
			color = "#1E3A8A"
		}
	} else if bold && color == "#334155" {
		color = "#0F172A"
	}
	return sizePt, bold, italic, underline, color
}

func mapWordFontMetrics(fsPt float64, rp ResolvedParagraph, align Align) (svgSize, lineH float64, maxRunes int) {
	switch {
	case fsPt >= 24 || rp.IsTitle:
		return 19.5, 24.0, 25
	case fsPt >= 18:
		return 15.0, 19.5, 34
	case fsPt >= 14 || rp.HeadingLevel == 1 || rp.HeadingLevel == 2:
		return 13.0, 17.0, 40
	default:
		if align == AlignCenter || align == AlignRight {
			return 11.2, 15.0, 44
		}
		return 11.2, 15.0, 50
	}
}

func renderWordEmbeddedImage(d *Document, imgPath string, align Align, curY, marginX, rightX, maxPageY float64) (string, float64) {
	img := findWordEmbeddedImage(d, imgPath)
	if img == nil || len(img.Data) == 0 || len(img.Data) > 250*1024 {
		return "", 0
	}
	mime := strings.ToLower(strings.TrimSpace(img.MediaType))
	if mime == "" || mime == "application/octet-stream" {
		mime = MediaTypeForExt(img.Path)
	}
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return "", 0
	}

	wPx, hPx := 120.0, 48.0
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(img.Data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		wPx = float64(cfg.Width)
		hPx = float64(cfg.Height)
	}
	const maxW, maxH = 190.0, 44.0
	scale := math.Min(maxW/wPx, maxH/hPx)
	drawW := math.Max(16.0, wPx*scale)
	drawH := math.Max(16.0, hPx*scale)
	if curY+drawH > maxPageY {
		return "", 0
	}

	x := marginX
	switch align {
	case AlignCenter:
		x = (marginX + rightX - drawW) / 2.0
	case AlignRight:
		x = rightX - drawW
	}

	encoded := base64.StdEncoding.EncodeToString(img.Data)
	el := fmt.Sprintf(`<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="data:%s;base64,%s" preserveAspectRatio="xMidYMid meet"/>`,
		x, curY, drawW, drawH, html.EscapeString(mime), encoded)
	return el, drawH
}

func findWordEmbeddedImage(d *Document, relPath string) *EmbeddedImage {
	if d == nil || relPath == "" {
		return nil
	}
	clean := strings.TrimLeft(path.Clean(strings.ReplaceAll(relPath, "\\", "/")), "/")
	for i := range d.Images {
		cand := strings.TrimLeft(path.Clean(strings.ReplaceAll(d.Images[i].Path, "\\", "/")), "/")
		if strings.EqualFold(cand, clean) ||
			strings.EqualFold(strings.TrimPrefix(cand, "word/"), clean) ||
			strings.EqualFold(cand, "word/"+clean) {
			return &d.Images[i]
		}
	}
	return nil
}

func renderWordTablePreview(d *Document, tbl *Table, curY, marginX, usableW, maxPageY float64) (string, float64) {
	if len(tbl.Rows) == 0 {
		return "", 0
	}
	cols := 0
	for _, cell := range tbl.Rows[0].Cells {
		if cell.VMerge != "continue" {
			cols++
		}
	}
	if cols <= 0 {
		return "", 0
	}
	if cols > 4 {
		cols = 4
	}
	maxRows := min(6, len(tbl.Rows))
	const rowH = 22.0
	if curY+rowH > maxPageY {
		return "", 0
	}
	colW := usableW / float64(cols)

	var b strings.Builder
	totalH := 0.0
	for ri := 0; ri < maxRows; ri++ {
		if curY+totalH+rowH > maxPageY {
			break
		}
		rowY := curY + totalH
		bg := "#FFFFFF"
		fg := "#334155"
		fw := "400"
		if ri == 0 && tbl.Rows[0].IsHeader {
			bg = "#EFF6FF"
			fg = "#1E3A8A"
			fw = "700"
		} else if ri%2 == 1 {
			bg = "#F8FAFC"
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="#CBD5E1" stroke-width="0.9"/>`,
			marginX, rowY, usableW, rowH, bg)
		for ci := 0; ci < cols; ci++ {
			cellX := marginX + float64(ci)*colW
			if ci > 0 {
				fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#CBD5E1" stroke-width="0.9"/>`,
					cellX, rowY, cellX, rowY+rowH)
			}
			var txt string
			if ci < len(tbl.Rows[ri].Cells) {
				txt = defaultcover.TruncateRunes(cellPlainText(d, &tbl.Rows[ri].Cells[ci]), max(8, int(colW/6.5)))
			}
			if txt != "" {
				fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-family="system-ui,-apple-system,sans-serif" font-size="10" font-weight="%s" fill="%s">%s</text>`,
					cellX+6, rowY+14.5, fw, fg, defaultcover.EscapeXML(txt))
			}
		}
		totalH += rowH
	}
	return b.String(), totalH
}

func isWordHexRGB(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func buildWordSubtitle(author string, h1Count, wordCount int) string {
	var parts []string
	if author != "" {
		parts = append(parts, defaultcover.TruncateRunes(author, 20))
	}
	if h1Count > 1 {
		parts = append(parts, fmt.Sprintf("%d sections", h1Count))
	}
	if wordCount > 0 {
		parts = append(parts, formatWordCount(wordCount))
	}
	if len(parts) == 0 {
		return "Word document"
	}
	return strings.Join(parts, " · ")
}

func formatWordCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1fk words", float64(n)/1000.0)
	}
	if n == 1 {
		return "1 word"
	}
	return fmt.Sprintf("%d words", n)
}
