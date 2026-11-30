package griddoc

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"strings"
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

	resolveURL := func(assetPath string) string {
		if assetPath == "" {
			return ""
		}
		clean := strings.TrimLeft(filepath.ToSlash(assetPath), "/")
		parts := strings.Split(clean, "/")
		for i, seg := range parts {
			parts[i] = url.PathEscape(seg)
		}
		u := strings.TrimRight(assetURLPrefix, "/") + "/" + strings.Join(parts, "/")
		if fileID != "" {
			u += "?file_id=" + url.QueryEscape(fileID)
		}
		return u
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
	windowRows := make([]Row, endIdx-startIdx)
	copy(windowRows, src.Rows[startIdx:endIdx])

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
		ShowGridLines:      showGrid,
		Cols:               src.Cols,
		FrozenRows:         frozenRows,
		CarryRows:          carryRows,
		Rows:               windowRows,
		Merges:             src.Merges,
		Freeze:             src.Freeze,
		AutoFilter:         src.AutoFilter,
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
	for _, r := range sh.Rows {
		if count >= maxRows {
			break
		}
		count++
		cellMap := make(map[int]Cell, len(r.Cells))
		for _, c := range r.Cells {
			cellMap[c.Col] = c
		}
		out.WriteString(`<tr>`)
		for cIdx := 0; cIdx < maxCols; cIdx++ {
			if covered[[2]int{r.Index, cIdx}] {
				continue
			}
			cell, hasCell := cellMap[cIdx]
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

// RenderCoverSVG generates a clean GridCraft-inspired green SVG thumbnail cover showing workbook metadata and sample cells.
func (wb *Workbook) RenderCoverSVG() []byte {
	if wb == nil {
		return nil
	}
	title := strings.TrimSpace(wb.Title)
	if title == "" && len(wb.Sheets) > 0 {
		title = wb.Sheets[0].Name
	}
	if title == "" {
		title = "Spreadsheet"
	}
	title = truncateRunes(title, 42)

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
		y := 196
		for ri := 0; ri < len(sh.Rows) && ri < 7; ri++ {
			r := sh.Rows[ri]
			cellMap := make(map[int]string)
			for _, c := range r.Cells {
				if c.Col < 3 {
					cellMap[c.Col] = truncateRunes(c.Display, 12)
				}
			}
			bg := "#FFFFFF"
			fg := "#1F2937"
			fw := "400"
			if ri == 0 {
				bg = "#E6F4EA"
				fg = "#0F5132"
				fw = "700"
			} else if ri%2 == 1 {
				bg = "#F8FAFC"
			}
			fmt.Fprintf(&previewRows, `<rect x="44" y="%d" width="312" height="28" fill="%s" stroke="#E2E8F0" stroke-width="1"/>`, y, bg)
			for ci := 0; ci < 3; ci++ {
				x := 52 + ci*104
				if ci > 0 {
					fmt.Fprintf(&previewRows, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#E2E8F0" stroke-width="1"/>`, 44+ci*104, y, 44+ci*104, y+28)
				}
				fmt.Fprintf(&previewRows, `<text x="%d" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="%s" fill="%s">%s</text>`,
					x, y+18, fw, fg, html.EscapeString(cellMap[ci]))
			}
			y += 28
		}
	}

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 560" width="400" height="560">
  <defs>
    <linearGradient id="gc-bg" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%%" stop-color="#147A40"/>
      <stop offset="100%%" stop-color="#0D572D"/>
    </linearGradient>
  </defs>
  <rect width="400" height="560" rx="16" fill="url(#gc-bg)"/>
  <rect x="24" y="24" width="352" height="512" rx="12" fill="#FFFFFF" opacity="0.97"/>
  <rect x="24" y="24" width="352" height="120" rx="12" fill="#147A40"/>
  <rect x="24" y="128" width="352" height="16" fill="#147A40"/>
  <rect x="44" y="42" width="66" height="24" rx="6" fill="#22C55E"/>
  <text x="77" y="58" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="12" font-weight="700" fill="#052E16">%s</text>
  <text x="44" y="96" font-family="system-ui,-apple-system,sans-serif" font-size="20" font-weight="700" fill="#FFFFFF">%s</text>
  <text x="44" y="124" font-family="system-ui,-apple-system,sans-serif" font-size="12" fill="#BBF7D0">%s</text>
  <text x="44" y="178" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="600" fill="#64748B">WORKSHEET PREVIEW</text>
  %s
  <text x="200" y="512" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="11" fill="#94A3B8">NovelHub GridCraft Engine</text>
</svg>`, html.EscapeString(badge), html.EscapeString(title), html.EscapeString(sub), previewRows.String())

	return []byte(svg)
}
