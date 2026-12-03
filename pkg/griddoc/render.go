package griddoc

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"strings"

	"novelhub/pkg/ebookparse/defaultcover"
)

const (
	DefaultRenderRowLimit = 5000
	MaxRenderRowLimit     = 10000
)

// ToRenderDTO builds the windowed JSON DTO served to the frontend GridReader.
func (wb *Workbook) ToRenderDTO(assetURLPrefix, fileID string, sheetIdx int, rowStart int, rowLimit int) *RenderWorkbookDTO {
	if wb == nil {
		return nil
	}
	if rowStart < 0 {
		rowStart = 0
	}
	if rowLimit <= 0 {
		rowLimit = DefaultRenderRowLimit
	}
	if rowLimit > MaxRenderRowLimit {
		rowLimit = MaxRenderRowLimit
	}

	trimmedPrefix := strings.TrimRight(assetURLPrefix, "/")
	querySuffix := ""
	if fileID != "" {
		querySuffix = "?file_id=" + url.QueryEscape(fileID)
	}
	resolveURL := func(assetPath string) string {
		if assetPath == "" {
			return ""
		}
		clean := strings.TrimLeft(filepath.ToSlash(assetPath), "/")
		needsEscape := false
		for i := 0; i < len(clean); i++ {
			c := clean[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' || c == '/') {
				needsEscape = true
				break
			}
		}
		if !needsEscape {
			return trimmedPrefix + "/" + clean + querySuffix
		}
		parts := strings.Split(clean, "/")
		for i, seg := range parts {
			parts[i] = url.PathEscape(seg)
		}
		return trimmedPrefix + "/" + strings.Join(parts, "/") + querySuffix
	}

	summaries := make([]RenderSheetSummaryDTO, len(wb.Sheets))
	for i, s := range wb.Sheets {
		summaries[i] = RenderSheetSummaryDTO{
			Index:      i,
			Name:       s.Name,
			Visibility: s.Visibility,
			MaxRow:     s.MaxRow,
			MaxCol:     s.MaxCol,
		}
	}

	if len(wb.Sheets) == 0 {
		return &RenderWorkbookDTO{
			Title:       wb.Title,
			Author:      wb.Author,
			Format:      wb.Format,
			Date1904:    wb.Date1904,
			SheetCount:  0,
			ActiveSheet: 0,
			Sheets:      summaries,
			Styles:      wb.Styles,
			Warnings:    wb.Warnings,
		}
	}

	if sheetIdx < 0 || sheetIdx >= len(wb.Sheets) {
		sheetIdx = wb.ActiveSheet
	}
	if sheetIdx < 0 || sheetIdx >= len(wb.Sheets) {
		sheetIdx = 0
	}

	src := wb.Sheets[sheetIdx]
	totalRows := len(src.Rows)
	startIdx := rowStart
	if startIdx > totalRows {
		startIdx = totalRows
	}
	endIdx := startIdx + rowLimit
	if endIdx > totalRows {
		endIdx = totalRows
	}
	resolveRowImages := func(rows []Row) {
		for ri := range rows {
			hasImg := false
			for ci := range rows[ri].Cells {
				if rows[ri].Cells[ci].Image != nil {
					hasImg = true
					break
				}
			}
			if !hasImg {
				continue
			}
			cells := make([]Cell, len(rows[ri].Cells))
			copy(cells, rows[ri].Cells)
			for ci := range cells {
				if cells[ci].Image != nil {
					imgCopy := *cells[ci].Image
					imgCopy.AssetURL = resolveURL(imgCopy.AssetPath)
					cells[ci].Image = &imgCopy
				}
			}
			rows[ri].Cells = cells
		}
	}

	windowRows := make([]Row, endIdx-startIdx)
	copy(windowRows, src.Rows[startIdx:endIdx])
	resolveRowImages(windowRows)

	var frozenRows []Row
	var carryRows []Row
	if startIdx > 0 && len(windowRows) > 0 {
		winFirstRowIdx := windowRows[0].Index
		freezeLimit := 0
		if src.Freeze != nil && src.Freeze.Rows > 0 {
			freezeLimit = src.Freeze.Rows
		}
		carryNeed := make(map[int]bool)
		for _, m := range src.Merges {
			if m.StartRow < winFirstRowIdx && m.EndRow >= winFirstRowIdx && m.StartRow >= freezeLimit {
				carryNeed[m.StartRow] = true
				if len(carryNeed) >= 64 {
					break
				}
			}
		}
		if freezeLimit > 0 || len(carryNeed) > 0 {
			for _, r := range src.Rows[:startIdx] {
				if freezeLimit > 0 && r.Index < freezeLimit {
					frozenRows = append(frozenRows, r)
				} else if carryNeed[r.Index] {
					carryRows = append(carryRows, r)
				}
			}
			resolveRowImages(frozenRows)
			resolveRowImages(carryRows)
		}
	}

	showGrid := true
	if src.ShowGridLines != nil {
		showGrid = *src.ShowGridLines
	}

	imgs := make([]EmbeddedImage, len(src.Images))
	for i, img := range src.Images {
		cp := img
		cp.AssetURL = resolveURL(cp.AssetPath)
		imgs[i] = cp
	}

	sheetDTO := &RenderSheetDTO{
		Index:              sheetIdx,
		Name:               src.Name,
		Visibility:         src.Visibility,
		MaxRow:             src.MaxRow,
		MaxCol:             src.MaxCol,
		RowStart:           startIdx,
		RowCount:           len(windowRows),
		TotalRows:          totalRows,
		HasMore:            endIdx < totalRows,
		DefaultColWidthPx:  src.DefaultColWidthPx,
		DefaultRowHeightPx: src.DefaultRowHeightPx,
		OutlineLevelRow:    src.OutlineLevelRow,
		OutlineLevelCol:    src.OutlineLevelCol,
		SummaryBelow:       src.SummaryBelow,
		SummaryRight:       src.SummaryRight,
		ShowGridLines:      showGrid,
		Cols:               src.Cols,
		FrozenRows:         frozenRows,
		CarryRows:          carryRows,
		Rows:               windowRows,
		Merges:             src.Merges,
		Freeze:             src.Freeze,
		AutoFilter:         src.AutoFilter,
		AutoFilterCols:     src.AutoFilterCols,
		DataValidations:    src.DataValidations,
		Tables:             src.Tables,
		Charts:             src.Charts,
		Images:             imgs,
	}

	return &RenderWorkbookDTO{
		Title:       wb.Title,
		Author:      wb.Author,
		Format:      wb.Format,
		Date1904:    wb.Date1904,
		SheetCount:  len(wb.Sheets),
		ActiveSheet: sheetIdx,
		Sheets:      summaries,
		Styles:      wb.Styles,
		Sheet:       sheetDTO,
		Warnings:    wb.Warnings,
	}
}

// RenderSheetHTML renders a single sheet as a semantic HTML table for OPDS/FTS indexing and fallback views.
func (wb *Workbook) RenderSheetHTML(sheetIdx int, maxRows int) string {
	if wb == nil || sheetIdx < 0 || sheetIdx >= len(wb.Sheets) {
		return `<article class="griddoc-sheet"><p>Sheet not found.</p></article>`
	}
	sh := wb.Sheets[sheetIdx]
	if maxRows <= 0 {
		maxRows = 500
	}

	var out strings.Builder
	out.WriteString(`<article class="griddoc-sheet novelhub-spreadsheet-sheet">`)
	out.WriteString(`<h2>`)
	out.WriteString(html.EscapeString(sh.Name))
	out.WriteString(`</h2>`)

	if len(sh.Rows) == 0 {
		out.WriteString(`<p>(Empty sheet)</p></article>`)
		return out.String()
	}

	// Build merge lookup maps
	type spanInfo struct{ rs, cs int }
	masterSpan := make(map[[2]int]spanInfo)
	covered := make(map[[2]int]bool)
	for _, m := range sh.Merges {
		rs := m.EndRow - m.StartRow + 1
		cs := m.EndCol - m.StartCol + 1
		masterSpan[[2]int{m.StartRow, m.StartCol}] = spanInfo{rs: rs, cs: cs}
		for r := m.StartRow; r <= m.EndRow && r-m.StartRow < 200; r++ {
			for c := m.StartCol; c <= m.EndCol && c-m.StartCol < 64; c++ {
				if r != m.StartRow || c != m.StartCol {
					covered[[2]int{r, c}] = true
				}
			}
		}
	}

	maxCols := sh.MaxCol
	if maxCols > 64 {
		maxCols = 64
	}
	if maxCols < 1 {
		maxCols = 1
	}

	out.WriteString(`<div style="overflow-x:auto"><table border="1" cellspacing="0" cellpadding="6" style="border-collapse:collapse;width:100%;font-size:0.9rem">`)
	count := 0
	var cellMap map[int]Cell
	for _, r := range sh.Rows {
		if count >= maxRows {
			break
		}
		count++
		cellsSorted := true
		for i := 1; i < len(r.Cells); i++ {
			if r.Cells[i].Col <= r.Cells[i-1].Col {
				cellsSorted = false
				break
			}
		}
		var cursor int
		if !cellsSorted {
			if cellMap == nil {
				cellMap = make(map[int]Cell, len(r.Cells))
			} else {
				clear(cellMap)
			}
			for _, c := range r.Cells {
				cellMap[c.Col] = c
			}
		}
		out.WriteString(`<tr>`)
		for cIdx := 0; cIdx < maxCols; cIdx++ {
			var cell Cell
			var hasCell bool
			if cellsSorted {
				for cursor < len(r.Cells) && r.Cells[cursor].Col < cIdx {
					cursor++
				}
				if cursor < len(r.Cells) && r.Cells[cursor].Col == cIdx {
					cell = r.Cells[cursor]
					hasCell = true
					cursor++
				}
			} else {
				cell, hasCell = cellMap[cIdx]
			}
			if covered[[2]int{r.Index, cIdx}] {
				continue
			}
			tag := "td"
			if r.Index == 0 {
				tag = "th"
			}
			out.WriteString("<")
			out.WriteString(tag)
			if sp, ok := masterSpan[[2]int{r.Index, cIdx}]; ok {
				if sp.cs > 1 {
					fmt.Fprintf(&out, ` colspan="%d"`, sp.cs)
				}
				if sp.rs > 1 {
					fmt.Fprintf(&out, ` rowspan="%d"`, sp.rs)
				}
			}
			if hasCell && cell.Type == CellNumber {
				out.WriteString(` style="text-align:right"`)
			}
			out.WriteByte('>')
			if hasCell {
				text := cell.Display
				if cell.Hyperlink != "" && text != "" {
					out.WriteString(`<a href="`)
					out.WriteString(html.EscapeString(cell.Hyperlink))
					out.WriteString(`" target="_blank" rel="noopener noreferrer">`)
					out.WriteString(html.EscapeString(text))
					out.WriteString(`</a>`)
				} else {
					out.WriteString(html.EscapeString(text))
				}
			}
			out.WriteString("</")
			out.WriteString(tag)
			out.WriteString(">")
		}
		out.WriteString(`</tr>`)
	}
	out.WriteString(`</table></div>`)
	if len(sh.Rows) > maxRows {
		fmt.Fprintf(&out, `<p class="griddoc-truncated">Showing first %d of %d populated rows.</p>`, maxRows, len(sh.Rows))
	}
	out.WriteString(`</article>`)
	return out.String()
}

// RenderSheetPlainText extracts plain cell text from a sheet for search indexing without HTML overhead.
func (wb *Workbook) RenderSheetPlainText(sheetIdx int, maxRows int) string {
	if wb == nil || sheetIdx < 0 || sheetIdx >= len(wb.Sheets) {
		return ""
	}
	sh := wb.Sheets[sheetIdx]
	if maxRows <= 0 {
		maxRows = 500
	}
	var out strings.Builder
	if sh.Name != "" {
		out.WriteString(sh.Name)
	}
	count := 0
	for _, r := range sh.Rows {
		if count >= maxRows {
			break
		}
		count++
		var rowVals []string
		for _, c := range r.Cells {
			if t := strings.TrimSpace(c.Display); t != "" {
				rowVals = append(rowVals, t)
			}
		}
		if len(rowVals) > 0 {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(strings.Join(rowVals, " "))
		}
	}
	return out.String()
}

var gridCoverTheme = defaultcover.CardTheme{
	IDPrefix:  "gc",
	BgTop:     "#147A40",
	BgBottom:  "#0D572D",
	HeaderBg:  "#147A40",
	BadgeBg:   "#22C55E",
	BadgeText: "#052E16",
	SubColor:  "#BBF7D0",
}

// RenderCoverSVG generates a clean GridCraft-inspired green SVG thumbnail cover showing workbook metadata and sample cells.
func (wb *Workbook) RenderCoverSVG() []byte {
	return wb.RenderCoverSVGWithTitle("")
}

// RenderCoverSVGWithTitle generates the GridCraft green SVG cover using fallbackTitle when workbook title is unset or generic.
func (wb *Workbook) RenderCoverSVGWithTitle(fallbackTitle string) []byte {
	if wb == nil {
		return nil
	}
	title := strings.TrimSpace(wb.Title)
	if title == "" && len(wb.Sheets) > 0 {
		sheetName := strings.TrimSpace(wb.Sheets[0].Name)
		if sheetName != "" && !strings.EqualFold(sheetName, "Sheet1") && !strings.EqualFold(sheetName, "Sheet 1") {
			title = sheetName
		}
	}
	if title == "" {
		title = strings.TrimSpace(fallbackTitle)
	}
	if title == "" && len(wb.Sheets) > 0 {
		title = strings.TrimSpace(wb.Sheets[0].Name)
	}
	if title == "" {
		title = "Spreadsheet"
	}

	badge := strings.ToUpper(strings.TrimSpace(wb.Format))
	if badge == "" {
		badge = "GRID"
	}

	sheetCount := len(wb.Sheets)
	sub := fmt.Sprintf("%d sheet", sheetCount)
	if sheetCount != 1 {
		sub += "s"
	}
	if sheetCount > 0 {
		sub += fmt.Sprintf(" · %d rows × %d cols", wb.Sheets[0].MaxRow, wb.Sheets[0].MaxCol)
	}

	var previewRows strings.Builder
	if sheetCount > 0 {
		sh := wb.Sheets[0]
		var sampled []Row
		for _, r := range sh.Rows {
			hasVisible := false
			for _, c := range r.Cells {
				if strings.TrimSpace(c.Display) != "" {
					hasVisible = true
					break
				}
			}
			if hasVisible {
				sampled = append(sampled, r)
				if len(sampled) >= 10 {
					break
				}
			}
		}
		if len(sampled) == 0 && len(sh.Rows) > 0 {
			limit := min(10, len(sh.Rows))
			sampled = sh.Rows[:limit]
		}

		y := 196
		const rowH = 30
		if len(sampled) > 0 {
			visCols := pickCoverGridColumns(sh, sampled)
			colWidths := computeCoverColWidths(sh, visCols, 312)
			mergeMap := buildCoverRowMergeMap(sh)

			// Identify the main column header row when row 0 is a wide title banner.
			headerRowIdx := sampled[0].Index
			if _, wideBanner := mergeMap[[2]int{sampled[0].Index, 0}]; wideBanner && len(sampled) > 1 {
				for _, cand := range sampled[1:] {
					nonEmpty := 0
					for _, c := range cand.Cells {
						if strings.TrimSpace(c.Display) != "" {
							nonEmpty++
						}
					}
					if nonEmpty >= 2 {
						headerRowIdx = cand.Index
						break
					}
				}
			}

			for ri, r := range sampled {
				if y+rowH > 514 {
					break
				}
				cellByCol := make(map[int]Cell, len(r.Cells))
				for _, c := range r.Cells {
					cellByCol[c.Col] = c
				}

				// Full or multi-column merged banner cell starting at col 0
				if endMergeCol, isMerged := mergeMap[[2]int{r.Index, 0}]; isMerged && endMergeCol >= 1 {
					c0 := cellByCol[0]
					bg, fg, fw := resolveCoverCellPalette(wb, c0, ri == 0, ri%2 == 1, false)
					fmt.Fprintf(&previewRows, `<rect x="44" y="%d" width="312" height="%d" fill="%s" stroke="#E2E8F0" stroke-width="1"/>`, y, rowH, bg)
					bannerText := defaultcover.TruncateRunes(c0.Display, 44)
					if bannerText != "" {
						alignAttr, textX := resolveCoverTextAlign(wb, c0, 44, 312, false)
						fmt.Fprintf(&previewRows, `<text x="%d" y="%d"%s font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="%s" fill="%s">%s</text>`,
							textX, y+19, alignAttr, fw, fg, defaultcover.EscapeXML(bannerText))
					}
					y += rowH
					continue
				}

				isHeaderRow := r.Index == headerRowIdx
				rowDefaultBg := "#FFFFFF"
				if ri%2 == 1 {
					rowDefaultBg = "#F8FAFC"
				}
				fmt.Fprintf(&previewRows, `<rect x="44" y="%d" width="312" height="%d" fill="%s" stroke="#E2E8F0" stroke-width="1"/>`, y, rowH, rowDefaultBg)

				curX := 44
				for vi, cIdx := range visCols {
					cw := colWidths[vi]
					cell := cellByCol[cIdx]
					bg, fg, fw := resolveCoverCellPalette(wb, cell, isHeaderRow, ri%2 == 1, cell.Type == CellNumber)
					if bg != rowDefaultBg {
						fmt.Fprintf(&previewRows, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s" stroke="#E2E8F0" stroke-width="0.8"/>`, curX, y, cw, rowH, bg)
					}
					if vi > 0 {
						fmt.Fprintf(&previewRows, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#E2E8F0" stroke-width="1"/>`, curX, y, curX, y+rowH)
					}
					maxChars := max(5, (cw-10)/6)
					txt := defaultcover.TruncateRunes(cell.Display, maxChars)
					if txt != "" {
						isNum := cell.Type == CellNumber || cell.Type == CellDate
						alignAttr, textX := resolveCoverTextAlign(wb, cell, curX, cw, isNum && !isHeaderRow)
						fmt.Fprintf(&previewRows, `<text x="%d" y="%d"%s font-family="system-ui,-apple-system,sans-serif" font-size="10.5" font-weight="%s" fill="%s">%s</text>`,
							textX, y+19, alignAttr, fw, fg, defaultcover.EscapeXML(txt))
					}
					curX += cw
				}
				y += rowH
			}
		} else {
			for ri := 0; ri < 6; ri++ {
				bg := "#FFFFFF"
				if ri == 0 {
					bg = "#E6F4EA"
				} else if ri%2 == 1 {
					bg = "#F8FAFC"
				}
				fmt.Fprintf(&previewRows, `<rect x="44" y="%d" width="312" height="%d" fill="%s" stroke="#E2E8F0" stroke-width="1"/>`, y, rowH, bg)
				for ci := 1; ci < 3; ci++ {
					fmt.Fprintf(&previewRows, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#E2E8F0" stroke-width="1"/>`, 44+ci*104, y, 44+ci*104, y+rowH)
				}
				if ri == 0 {
					fmt.Fprintf(&previewRows, `<text x="52" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="700" fill="#0F5132">Empty worksheet</text>`, y+19)
				}
				y += rowH
			}
		}
	}

	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        gridCoverTheme,
		Badge:        badge,
		Title:        title,
		Subtitle:     sub,
		SectionLabel: "WORKSHEET PREVIEW",
		BodySVG:      previewRows.String(),
	})
}

func pickCoverGridColumns(sh Sheet, sampled []Row) []int {
	hasMergedBanner := make(map[int]bool)
	for _, m := range sh.Merges {
		if m.EndCol > m.StartCol {
			hasMergedBanner[m.StartRow] = true
		}
	}
	popCols := make(map[int]bool)
	maxColSeen := 0
	for _, r := range sampled {
		if hasMergedBanner[r.Index] && len(r.Cells) <= 1 {
			continue
		}
		for _, c := range r.Cells {
			if strings.TrimSpace(c.Display) != "" && c.Col < 8 {
				popCols[c.Col] = true
				if c.Col > maxColSeen {
					maxColSeen = c.Col
				}
			}
		}
	}
	target := 3
	if maxColSeen >= 3 || len(popCols) >= 4 {
		target = 4
	}
	cols := make([]int, 0, target)
	for c := 0; c <= maxColSeen && len(cols) < target; c++ {
		if popCols[c] || c < 3 {
			cols = append(cols, c)
		}
	}
	for c := 0; len(cols) < 3; c++ {
		found := false
		for _, ec := range cols {
			if ec == c {
				found = true
				break
			}
		}
		if !found {
			cols = append(cols, c)
		}
	}
	return cols
}

func computeCoverColWidths(sh Sheet, cols []int, totalWidth int) []int {
	if len(cols) == 0 {
		return nil
	}
	raw := make([]float64, len(cols))
	sum := 0.0
	for i, c := range cols {
		w := sh.DefaultColWidthPx
		if w <= 0 {
			w = DefaultColWidthPx
		}
		for _, cd := range sh.Cols {
			if c >= cd.Start && c <= cd.End && cd.WidthPx > 0 {
				w = cd.WidthPx
				break
			}
		}
		if i == 0 {
			w = max(w, 120.0)
		} else if w > 180 {
			w = 180
		} else if w < 64 {
			w = 64
		}
		raw[i] = w
		sum += w
	}
	widths := make([]int, len(cols))
	used := 0
	for i := range cols {
		if i == len(cols)-1 {
			widths[i] = totalWidth - used
		} else {
			widths[i] = max(48, int(float64(totalWidth)*raw[i]/sum))
			used += widths[i]
		}
	}
	return widths
}

func buildCoverRowMergeMap(sh Sheet) map[[2]int]int {
	m := make(map[[2]int]int)
	for _, rng := range sh.Merges {
		if rng.EndCol > rng.StartCol {
			m[[2]int{rng.StartRow, rng.StartCol}] = rng.EndCol
		}
	}
	return m
}

func resolveCoverCellPalette(wb *Workbook, cell Cell, isHeader, isAlt, isNumeric bool) (bg, fg, fw string) {
	bg = "#FFFFFF"
	if isAlt {
		bg = "#F8FAFC"
	}
	fg = "#1F2937"
	fw = "400"
	if isHeader {
		bg = "#E6F4EA"
		fg = "#0F5132"
		fw = "700"
	}
	if wb != nil && cell.StyleIdx > 0 && cell.StyleIdx < len(wb.Styles) {
		st := wb.Styles[cell.StyleIdx]
		if st.Bold {
			fw = "700"
		}
		if !isHeader && strings.HasPrefix(st.FillColor, "#") && len(st.FillColor) == 7 && !strings.EqualFold(st.FillColor, "#000000") {
			bg = st.FillColor
		}
		if strings.HasPrefix(st.FontColor, "#") && len(st.FontColor) == 7 && !strings.EqualFold(bg, st.FontColor) {
			if !(strings.EqualFold(st.FontColor, "#FFFFFF") && (bg == "#FFFFFF" || bg == "#F8FAFC" || bg == "#E6F4EA")) {
				fg = st.FontColor
			}
		}
	}
	return bg, fg, fw
}

func resolveCoverTextAlign(wb *Workbook, cell Cell, cellX, cellW int, defaultRight bool) (attr string, x int) {
	align := ""
	if wb != nil && cell.StyleIdx >= 0 && cell.StyleIdx < len(wb.Styles) {
		align = wb.Styles[cell.StyleIdx].HAlign
	}
	if align == "" && defaultRight {
		align = "right"
	}
	switch align {
	case "center":
		return ` text-anchor="middle"`, cellX + cellW/2
	case "right":
		return ` text-anchor="end"`, cellX + cellW - 7
	default:
		return "", cellX + 7
	}
}

// RenderFallbackCoverSVG generates a GridCraft green cover when a spreadsheet cannot be opened.
func RenderFallbackCoverSVG(format, title string) []byte {
	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = "GRID"
	}
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        gridCoverTheme,
		Badge:        badge,
		Title:        title,
		Subtitle:     "Spreadsheet document",
		SectionLabel: "WORKSHEET PREVIEW",
		BodySVG:      defaultcover.RenderSkeletonBody("#22C55E", "#E6F4EA", "#0F5132", "Spreadsheet"),
	})
}
