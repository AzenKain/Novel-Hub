package griddoc

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeTextBytes converts UTF-8 (with or without BOM), UTF-16LE/BE (BOM), or Windows-1252 bytes to UTF-8 string.
func decodeTextBytes(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		rest := data[3:]
		if utf8.Valid(rest) {
			return string(rest)
		}
		// UTF-8 BOM explicitly declares UTF-8; replace isolated invalid bytes rather than corrupting valid sequences as cp1252.
		return strings.ToValidUTF8(string(rest), "\uFFFD")
	} else if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16Bytes(data[2:], binary.LittleEndian)
	} else if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16Bytes(data[2:], binary.BigEndian)
	}
	if utf8.Valid(data) {
		return string(data)
	}
	return decodeWindows1252Bytes(data)
}

func decodeUTF16Bytes(b []byte, order binary.ByteOrder) string {
	n := len(b) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = order.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

var cp1252Extras = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

func decodeWindows1252Bytes(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for _, c := range b {
		if c < 0x80 {
			out.WriteByte(c)
		} else if c >= 0x80 && c <= 0x9F {
			out.WriteRune(cp1252Extras[c-0x80])
		} else {
			out.WriteRune(rune(c))
		}
	}
	return out.String()
}

// extractSepDirective checks for Excel's leading `sep=<char>` directive line.
func extractSepDirective(text string) (delim rune, hasSep bool, rest string) {
	end := strings.IndexAny(text, "\r\n")
	var line, tail string
	if end < 0 {
		line = text
	} else {
		line = text[:end]
		if end+1 < len(text) && text[end] == '\r' && text[end+1] == '\n' {
			tail = text[end+2:]
		} else {
			tail = text[end+1:]
		}
	}
	cleaned := strings.ReplaceAll(line, " ", "")
	cleaned = strings.TrimPrefix(strings.TrimSuffix(cleaned, `"`), `"`)
	if len(cleaned) >= 4 && strings.EqualFold(cleaned[:4], "sep=") {
		arg := cleaned[4:]
		r, size := utf8.DecodeRuneInString(arg)
		if len(arg) == size && r > 0 && r < 128 {
			return r, true, tail
		}
		if arg == "" {
			return 0, true, tail
		}
	}
	return 0, false, text
}

// sniffDelimiter chooses the best delimiter among `,`, `;`, `\t`, `|` based on consistent column counts.
func sniffDelimiter(text string) rune {
	candidates := []rune{',', ';', '\t', '|'}
	bestDelim := ','
	bestScore := -1

	for _, cand := range candidates {
		counts := make(map[int]int)
		rowsSampled := 0
		parseDelimitedRecords(text, cand, '"', 64, 40, func(rec []string) bool {
			if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
				return true
			}
			counts[len(rec)]++
			rowsSampled++
			return rowsSampled < 40
		})
		if rowsSampled == 0 {
			continue
		}
		for cols, freq := range counts {
			if cols <= 1 {
				continue
			}
			score := freq*100 + cols
			if score > bestScore {
				bestScore = score
				bestDelim = cand
			}
		}
	}
	return bestDelim
}

func parseDelimitedRecords(text string, delim rune, quote rune, maxCols int, maxRows int, fn func([]string) bool) {
	var row []string
	var field strings.Builder
	inQuote := false
	fieldStart := true
	nRows := 0

	emitField := func() {
		if len(row) < maxCols {
			row = append(row, field.String())
		}
		field.Reset()
		fieldStart = true
	}

	emitRow := func() bool {
		emitField()
		cont := fn(row)
		nRows++
		row = row[:0]
		if maxRows > 0 && nRows >= maxRows {
			return false
		}
		return cont
	}

	for i := 0; i < len(text); {
		r, w := utf8.DecodeRuneInString(text[i:])
		if inQuote {
			if r == quote {
				if i+w < len(text) {
					nextR, nextW := utf8.DecodeRuneInString(text[i+w:])
					if nextR == quote {
						field.WriteRune(quote)
						i += w + nextW
						continue
					}
				}
				inQuote = false
				i += w
				continue
			}
			field.WriteRune(r)
			i += w
			continue
		}

		if fieldStart && quote != 0 && r == quote {
			inQuote = true
			fieldStart = false
			i += w
			continue
		}
		if delim != 0 && r == delim {
			emitField()
			i += w
			continue
		}
		if r == '\r' || r == '\n' {
			if !emitRow() {
				return
			}
			i += w
			if r == '\r' && i < len(text) && text[i] == '\n' {
				i++
			}
			continue
		}
		field.WriteRune(r)
		fieldStart = false
		i += w
	}

	if !fieldStart || field.Len() > 0 || len(row) > 0 {
		_ = emitRow()
	}
}

type csvDateRule int

const (
	csvDateUnknown csvDateRule = iota
	csvDateMDY
	csvDateDMY
	csvDateConflict
)

func inferCSVDateRules(records [][]string) ([]csvDateRule, bool) {
	maxCols := 0
	limit := len(records)
	if limit > 200 {
		limit = 200
	}
	for i := 0; i < limit; i++ {
		if len(records[i]) > maxCols {
			maxCols = len(records[i])
		}
	}
	rules := make([]csvDateRule, maxCols)
	hasConflict := false
	for col := 0; col < maxCols; col++ {
		var sawMDYOnly, sawDMYOnly bool
		for r := 0; r < limit; r++ {
			if col >= len(records[r]) {
				continue
			}
			val := strings.TrimSpace(records[r][col])
			a, b, _, ok := splitSlashOrDashDateParts(val)
			if !ok {
				continue
			}
			if a > 12 && b >= 1 && b <= 12 {
				sawDMYOnly = true
			} else if b > 12 && a >= 1 && a <= 12 {
				sawMDYOnly = true
			}
		}
		if sawDMYOnly && sawMDYOnly {
			rules[col] = csvDateConflict
			hasConflict = true
		} else if sawDMYOnly {
			rules[col] = csvDateDMY
		} else if sawMDYOnly {
			rules[col] = csvDateMDY
		}
	}
	return rules, hasConflict
}

func parseDelimitedBytes(data []byte, filename string, forcedDelim rune) (*Workbook, error) {
	if len(data) > MaxPartBytes {
		return nil, fmt.Errorf("delimited spreadsheet exceeds maximum size (%d bytes)", MaxPartBytes)
	}
	text := decodeTextBytes(data)
	delim := forcedDelim
	body := text
	quote := '"'
	if forcedDelim == 0 {
		sepDelim, hasSep, trimmedBody := extractSepDirective(text)
		if hasSep {
			delim = sepDelim
			body = trimmedBody
			if delim == quote {
				// Disable quoting when delimiter itself is `"`, matching GridCraft csv.rs
				quote = 0
			}
		} else {
			delim = sniffDelimiter(body)
		}
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	if ext == "" {
		if delim == '\t' {
			ext = "tsv"
		} else {
			ext = "csv"
		}
	}

	var rawRecords [][]string
	nonEmptySeen := 0
	truncatedByCap := false
	parseDelimitedRecords(body, delim, quote, MaxCols, MaxRows, func(rec []string) bool {
		rowNonEmpty := 0
		for cIdx, rawVal := range rec {
			if cIdx >= MaxCols {
				break
			}
			if strings.TrimSpace(rawVal) != "" {
				rowNonEmpty++
			}
		}
		cp := make([]string, len(rec))
		copy(cp, rec)
		rawRecords = append(rawRecords, cp)
		nonEmptySeen += rowNonEmpty
		if nonEmptySeen >= MaxExpandedCells {
			truncatedByCap = true
			return false
		}
		return true
	})

	dateRules, hasDateConflict := inferCSVDateRules(rawRecords)

	baseName := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if baseName == "" || baseName == "." {
		baseName = "Sheet1"
	}

	wb := &Workbook{
		Title:  baseName,
		Format: ext,
		Styles: []Style{
			{FontSize: 11},
		},
		Assets: make(map[string][]byte),
	}
	if hasDateConflict {
		wb.addWarning("Some columns contain conflicting date formats (DMY & MDY) and were kept as text.")
	}
	if truncatedByCap {
		wb.addWarning(fmt.Sprintf("Reached workbook cell cap (%d)", MaxExpandedCells))
	}

	showGrid := true
	sh := Sheet{
		Name:               baseName,
		Visibility:         "visible",
		DefaultColWidthPx:  DefaultColWidthPx,
		DefaultRowHeightPx: DefaultRowHeightPx,
		RowHeights:         make(map[int]float64),
		HiddenRows:         make(map[int]bool),
		ShowGridLines:      &showGrid,
	}

	colMaxLens := make(map[int]int)
	cellCount := 0
	for rIdx, rec := range rawRecords {
		if cellCount >= MaxExpandedCells {
			wb.addWarning(fmt.Sprintf("Reached workbook cell cap (%d)", MaxExpandedCells))
			break
		}
		var cells []Cell
		for cIdx, rawVal := range rec {
			if cIdx >= MaxCols || cellCount >= MaxExpandedCells {
				break
			}
			if strings.TrimSpace(rawVal) == "" {
				continue
			}
			var rule csvDateRule
			if cIdx < len(dateRules) {
				rule = dateRules[cIdx]
			}
			c := parseSmartDelimitedCell(cIdx, rawVal, rule)
			if len(c.Display) > colMaxLens[cIdx] {
				colMaxLens[cIdx] = len(c.Display)
			}
			cells = append(cells, c)
			cellCount++
			if cIdx+1 > sh.MaxCol {
				sh.MaxCol = cIdx + 1
			}
		}
		if len(cells) > 0 {
			sh.Rows = append(sh.Rows, Row{Index: rIdx, Cells: cells})
			if rIdx+1 > sh.MaxRow {
				sh.MaxRow = rIdx + 1
			}
		}
	}

	for col, maxLen := range colMaxLens {
		if maxLen < 6 {
			continue
		}
		chars := float64(maxLen + 3)
		if chars > 42 {
			chars = 42
		}
		sh.Cols = append(sh.Cols, ColDef{
			Start:   col,
			End:     col,
			WidthPx: ColWidthToPx(chars),
		})
	}
	sort.Slice(sh.Cols, func(i, j int) bool { return sh.Cols[i].Start < sh.Cols[j].Start })

	wb.Sheets = []Sheet{sh}
	return wb, nil
}

func parseSmartDelimitedCell(col int, raw string, dateRule csvDateRule) Cell {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Cell{Col: col, Type: CellEmpty}
	}

	// Preserve leading-zero numeric identifiers (`"00123"`, `"01234-5678"`, `"+123"`) without blocking zero-padded dates (`"01/15/2026"`).
	if looksLikeLeadingZeroIdentifier(trimmed) {
		return Cell{Col: col, Type: CellString, Raw: raw, Display: raw}
	}

	// Booleans
	if strings.EqualFold(trimmed, "true") {
		return Cell{Col: col, Type: CellBool, Bool: true, Raw: raw, Display: "TRUE"}
	}
	if strings.EqualFold(trimmed, "false") {
		return Cell{Col: col, Type: CellBool, Bool: false, Raw: raw, Display: "FALSE"}
	}

	// ISO dates
	if serial, _, ok := parseODSISO8601Date(trimmed, false); ok {
		return Cell{Col: col, Type: CellDate, Num: serial, Raw: trimmed, Display: trimmed}
	}

	// Slash/dash dates respecting inferred column DateRule
	if dateRule != csvDateConflict {
		if a, b, y, ok := splitSlashOrDashDateParts(trimmed); ok && y >= 1900 && y <= 2999 {
			var m, d int
			switch dateRule {
			case csvDateDMY:
				d, m = a, b
			default:
				if a > 12 {
					d, m = a, b
				} else {
					m, d = a, b
				}
			}
			if m >= 1 && m <= 12 && d >= 1 && d <= 31 {
				t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
				if int(t.Month()) == m && t.Day() == d {
					return Cell{Col: col, Type: CellDate, Num: TimeToSerial(t, false), Raw: trimmed, Display: trimmed}
				}
			}
		}
	}

	// Numbers (plain, grouped 1,234.56, or percentage)
	if strings.HasSuffix(trimmed, "%") {
		inner := strings.TrimSpace(strings.TrimSuffix(trimmed, "%"))
		if num, err := parseCommaFloat(inner); err == nil {
			return Cell{Col: col, Type: CellNumber, Num: num / 100.0, Raw: raw, Display: trimmed}
		}
	}
	if len(digitsOnlyCount(trimmed)) <= 15 {
		if num, err := parseCommaFloat(trimmed); err == nil {
			return Cell{Col: col, Type: CellNumber, Num: num, Raw: raw, Display: trimmed}
		}
	}

	return Cell{Col: col, Type: CellString, Raw: raw, Display: raw}
}

func looksLikeLeadingZeroIdentifier(s string) bool {
	if len(s) >= 2 && s[0] == '0' && isAllDigits(s[1:]) {
		return true
	}
	// ZIP+4 with leading zero (`02138-1234`)
	if len(s) == 10 && s[0] == '0' && s[5] == '-' && isAllDigits(s[:5]) && isAllDigits(s[6:]) {
		return true
	}
	if len(s) >= 2 && s[0] == '+' && isAllDigits(s[1:]) {
		return true
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func digitsOnlyCount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func parseCommaFloat(s string) (float64, error) {
	if strings.ContainsAny(s, " _") {
		return 0, fmt.Errorf("invalid numeric characters")
	}
	if strings.Contains(s, ",") {
		unsigned := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
		parts := strings.Split(unsigned, ".")
		intGroups := strings.Split(parts[0], ",")
		if len(intGroups[0]) < 1 || len(intGroups[0]) > 3 {
			return 0, fmt.Errorf("invalid leading thousands group")
		}
		for i := 1; i < len(intGroups); i++ {
			if len(intGroups[i]) != 3 {
				return 0, fmt.Errorf("invalid thousands grouping")
			}
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !isFiniteFloat(v) {
		return 0, fmt.Errorf("non-finite or invalid float")
	}
	return v, nil
}

func splitSlashOrDashDateParts(s string) (a, b, year int, ok bool) {
	sep := "/"
	if !strings.Contains(s, "/") {
		if strings.Contains(s, "-") {
			sep = "-"
		} else {
			return 0, 0, 0, false
		}
	}
	parts := strings.Split(s, sep)
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	if len(parts[0]) == 4 {
		return 0, 0, 0, false
	}
	p0, err0 := strconv.Atoi(parts[0])
	p1, err1 := strconv.Atoi(parts[1])
	p2, err2 := strconv.Atoi(parts[2])
	if err0 != nil || err1 != nil || err2 != nil {
		return 0, 0, 0, false
	}
	if p2 >= 0 && p2 < 100 {
		if p2 >= 30 {
			p2 += 1900
		} else {
			p2 += 2000
		}
	}
	return p0, p1, p2, true
}

// parseSYLKBytes parses SYLK (.slk/.sylk) Symbolic Link spreadsheet files.
func parseSYLKBytes(data []byte, filename string) (*Workbook, error) {
	text := decodeTextBytes(data)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "ID;") {
		return nil, fmt.Errorf("not a valid SYLK file (missing leading ID record)")
	}

	wb := &Workbook{
		Title:  strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)),
		Format: "slk",
		Styles: []Style{{FontSize: 11}},
		Assets: make(map[string][]byte),
	}
	showGrid := true
	sh := Sheet{
		Name:               "Sheet1",
		Visibility:         "visible",
		DefaultColWidthPx:  DefaultColWidthPx,
		DefaultRowHeightPx: DefaultRowHeightPx,
		RowHeights:         make(map[int]float64),
		HiddenRows:         make(map[int]bool),
		ShowGridLines:      &showGrid,
	}

	var fmtPalette []string
	styleByCode := make(map[string]int)
	getFmtStyle := func(code string) int {
		if code == "" {
			return 0
		}
		if idx, ok := styleByCode[code]; ok {
			return idx
		}
		wb.Styles = append(wb.Styles, Style{FontSize: 11, NumFmt: code})
		idx := len(wb.Styles) - 1
		styleByCode[code] = idx
		return idx
	}

	curRow, curCol := 0, 0
	rowCells := make(map[int]map[int]Cell)
	sylkFormulas := make(map[[2]int]string)
	cellCount := 0
	setCell := func(r, c int, mutate func(*Cell)) {
		if r < 0 || c < 0 || r >= MaxRows || c >= MaxCols {
			return
		}
		if rowCells[r] == nil {
			rowCells[r] = make(map[int]Cell)
		}
		cell, ok := rowCells[r][c]
		if !ok {
			if cellCount >= MaxExpandedCells {
				return
			}
			cell = Cell{Col: c, Type: CellEmpty}
			cellCount++
		}
		mutate(&cell)
		rowCells[r][c] = cell
		if r+1 > sh.MaxRow {
			sh.MaxRow = r + 1
		}
		if c+1 > sh.MaxCol {
			sh.MaxCol = c + 1
		}
	}

sylkLoop:
	for _, rawLine := range lines {
		line := strings.TrimRight(rawLine, "\r\n")
		if line == "" {
			continue
		}
		fields := splitSYLKFields(line)
		if len(fields) == 0 {
			continue
		}
		recType := fields[0]
		switch recType {
		case "E":
			break sylkLoop
		case "P":
			for _, f := range fields[1:] {
				if strings.HasPrefix(f, "P") {
					fmtPalette = append(fmtPalette, unescapeSYLK(f[1:]))
				}
			}
		case "F":
			targetRow := curRow
			targetCol := curCol
			hasCellTarget := false
			pIdx := -1
			for _, f := range fields[1:] {
				if f == "" {
					continue
				}
				switch {
				case strings.HasPrefix(f, "Y"):
					if r, err := strconv.Atoi(f[1:]); err == nil && r > 0 {
						targetRow = r - 1
						curRow = targetRow
						hasCellTarget = true
					}
				case strings.HasPrefix(f, "X"):
					if c, err := strconv.Atoi(f[1:]); err == nil && c > 0 {
						targetCol = c - 1
						curCol = targetCol
						hasCellTarget = true
					}
				case strings.HasPrefix(f, "P"):
					if p, err := strconv.Atoi(f[1:]); err == nil {
						pIdx = p
					}
				case strings.HasPrefix(f, "W"):
					parts := strings.Fields(f[1:])
					if len(parts) == 3 {
						c1, err1 := strconv.Atoi(parts[0])
						c2, err2 := strconv.Atoi(parts[1])
						w, okW := parseFiniteFloat(parts[2])
						if err1 == nil && err2 == nil && okW && c1 > 0 && c2 >= c1 && c2 <= 1024 {
							sh.Cols = append(sh.Cols, ColDef{
								Start:   c1 - 1,
								End:     c2 - 1,
								WidthPx: ColWidthToPx(w),
							})
						}
					}
				}
			}
			if pIdx >= 0 && pIdx < len(fmtPalette) && hasCellTarget {
				sIdx := getFmtStyle(fmtPalette[pIdx])
				setCell(targetRow, targetCol, func(c *Cell) {
					c.StyleIdx = sIdx
				})
			}
		case "C":
			r := curRow
			c := curCol
			valStr := ""
			hasVal := false
			formulaR1C1 := ""
			isShared := false
			sharedRow, sharedCol := -1, -1
			for _, f := range fields[1:] {
				if f == "" {
					continue
				}
				switch f[0] {
				case 'Y':
					if parsed, err := strconv.Atoi(f[1:]); err == nil && parsed > 0 {
						r = parsed - 1
						curRow = r
					}
				case 'X':
					if parsed, err := strconv.Atoi(f[1:]); err == nil && parsed > 0 {
						c = parsed - 1
						curCol = c
					}
				case 'K':
					hasVal = true
					valStr = f[1:]
				case 'E':
					formulaR1C1 = unescapeSYLK(f[1:])
				case 'S':
					isShared = true
				case 'R':
					if isShared {
						if parsed, err := strconv.Atoi(f[1:]); err == nil && parsed > 0 {
							sharedRow = parsed - 1
						}
					}
				case 'C':
					if isShared {
						if parsed, err := strconv.Atoi(f[1:]); err == nil && parsed > 0 {
							sharedCol = parsed - 1
						}
					}
				}
			}
			if formulaR1C1 == "" && isShared && sharedRow >= 0 && sharedCol >= 0 {
				formulaR1C1 = sylkFormulas[[2]int{sharedRow, sharedCol}]
			}
			if hasVal || formulaR1C1 != "" {
				setCell(r, c, func(cell *Cell) {
					if formulaR1C1 != "" {
						sylkFormulas[[2]int{r, c}] = formulaR1C1
						cell.Formula = sylkR1C1ToA1(formulaR1C1, r, c)
					}
					if hasVal {
						parseSYLKValue(valStr, cell, wb)
					}
				})
			}
		}
	}

	var rows []Row
	for rIdx, cols := range rowCells {
		var cells []Cell
		for _, cell := range cols {
			if cell.Type == CellNumber || cell.Type == CellDate {
				numFmt := ""
				if cell.StyleIdx >= 0 && cell.StyleIdx < len(wb.Styles) {
					numFmt = wb.Styles[cell.StyleIdx].NumFmt
				}
				if IsDateFormat(numFmt) {
					cell.Type = CellDate
				}
				disp, dCol := FormatCellValue(&cell, numFmt, wb.Date1904)
				cell.Display = disp
				cell.DisplayColor = dCol
			}
			cells = append(cells, cell)
		}
		sort.Slice(cells, func(i, j int) bool { return cells[i].Col < cells[j].Col })
		rows = append(rows, Row{Index: rIdx, Cells: cells})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Index < rows[j].Index })
	sh.Rows = rows

	wb.Sheets = []Sheet{sh}
	return wb, nil
}

func splitSYLKFields(line string) []string {
	var fields []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == ';' {
			if i+1 < len(line) && line[i+1] == ';' {
				cur.WriteString(";;")
				i++
				continue
			}
			fields = append(fields, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	fields = append(fields, cur.String())
	return fields
}

func unescapeSYLK(s string) string {
	return strings.ReplaceAll(s, ";;", ";")
}

func parseSYLKValue(raw string, cell *Cell, _ *Workbook) {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		txt := unescapeSYLK(s[1 : len(s)-1])
		cell.Type = CellString
		cell.Raw = txt
		cell.Display = txt
		return
	}
	if strings.EqualFold(s, "TRUE") {
		cell.Type = CellBool
		cell.Bool = true
		cell.Raw = "TRUE"
		cell.Display = "TRUE"
		return
	}
	if strings.EqualFold(s, "FALSE") {
		cell.Type = CellBool
		cell.Bool = false
		cell.Raw = "FALSE"
		cell.Display = "FALSE"
		return
	}
	if strings.HasPrefix(s, "#") {
		cell.Type = CellError
		cell.Raw = s
		cell.Display = s
		return
	}
	if num, err := strconv.ParseFloat(s, 64); err == nil {
		if !isFiniteFloat(num) {
			cell.Type = CellError
			cell.Num = 0
			cell.Raw = "#NUM!"
			cell.Display = "#NUM!"
			return
		}
		cell.Type = CellNumber
		cell.Num = num
		cell.Raw = s
		cell.Display = formatGeneralFloat(num)
		return
	}
	txt := unescapeSYLK(s)
	cell.Type = CellString
	cell.Raw = txt
	cell.Display = txt
}

// sylkR1C1ToA1 converts SYLK R1C1 formulas into A1 notation while preserving string literals,
// function names containing `R`/`C` (e.g. `SEARCH`, `PERCENTILE`), `$` anchors, and `R`-/`C`-only refs.
func sylkR1C1ToA1(formula string, curRow, curCol int) string {
	var out strings.Builder
	n := len(formula)
	for i := 0; i < n; {
		ch := formula[i]
		if ch == '"' {
			j := i + 1
			for j < n {
				if formula[j] == '"' {
					if j+1 < n && formula[j+1] == '"' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			out.WriteString(formula[i:j])
			i = j
			continue
		}
		if (ch == 'R' || ch == 'C') && (i == 0 || !isIdentCharOrDot(formula[i-1])) {
			if endTok, a1, ok := tryParseR1C1Token(formula, i, curRow, curCol); ok {
				out.WriteString(a1)
				i = endTok
				continue
			}
		}
		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func parseR1C1AxisOffset(f string, p int, cur int, maxBound int) (nextPos int, val int, abs bool, specified bool, oob bool) {
	n := len(f)
	if p < n && f[p] == '[' {
		closeIdx := strings.IndexByte(f[p+1:], ']')
		if closeIdx >= 0 {
			numStr := f[p+1 : p+1+closeIdx]
			if delta, err := strconv.Atoi(numStr); err == nil {
				v := cur + delta
				return p + 1 + closeIdx + 1, v, false, true, v < 0 || v >= maxBound
			}
		}
		return p, cur, false, false, false
	}
	s := p
	for p < n && f[p] >= '0' && f[p] <= '9' {
		p++
	}
	if p > s {
		absIdx, err := strconv.Atoi(f[s:p])
		if err != nil {
			return s, cur, false, false, false
		}
		v := absIdx - 1
		return p, v, true, true, v < 0 || v >= maxBound
	}
	return p, cur, false, false, false
}

func tryParseR1C1Token(f string, start, curRow, curCol int) (int, string, bool) {
	n := len(f)
	p := start

	hasR := false
	var rowVal int
	var absR, specR, oobR bool

	if p < n && f[p] == 'R' {
		hasR = true
		p, rowVal, absR, specR, oobR = parseR1C1AxisOffset(f, p+1, curRow, MaxRows)
	}

	hasC := false
	var colVal int
	var absC, specC, oobC bool
	if p < n && f[p] == 'C' {
		hasC = true
		p, colVal, absC, specC, oobC = parseR1C1AxisOffset(f, p+1, curCol, MaxCols)
	}

	if !hasR && !hasC {
		return 0, "", false
	}
	// If followed immediately by identifier char or `(`, it is a function/identifier (e.g. `ROWS(`, `COS(`, `RC_NAME`).
	if p < n && (isIdentCharOrDot(f[p]) || f[p] == '(') {
		return 0, "", false
	}
	// Standalone `R` or `C` with no offset and without both `R` and `C`? Only convert standalone `R` (row ref) or `C` (col ref)
	// if not part of anything else, or when at least `R`+`C` or bracketed/numbered. Actually in SYLK, `R[-1]` alone means whole row, `C[-1]` alone means whole col.
	if oobR || oobC {
		return p, "#REF!", true
	}

	if hasR && hasC {
		var b strings.Builder
		if absC {
			b.WriteByte('$')
		}
		b.WriteString(ColToLetters(colVal))
		if absR {
			b.WriteByte('$')
		}
		b.WriteString(strconv.Itoa(rowVal + 1))
		_ = specR
		_ = specC
		return p, b.String(), true
	}
	if hasR && specR {
		if absR {
			return p, "$" + strconv.Itoa(rowVal+1), true
		}
		return p, strconv.Itoa(rowVal + 1), true
	}
	if hasC && specC {
		if absC {
			return p, "$" + ColToLetters(colVal), true
		}
		return p, ColToLetters(colVal), true
	}
	return 0, "", false
}
