package griddoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func parseODSBytes(data []byte, format string) (*Workbook, error) {
	trimmed := bytes.TrimSpace(data)
	isFlat := bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<office:document"))
	if format == "" {
		if isFlat {
			format = "fods"
		} else {
			format = "ods"
		}
	}

	if isFlat {
		return parseODSContent(format, true, zipIndex{}, data, data, data)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open ods zip: %w", err)
	}
	idx, ierr := buildZipIndex(zr)
	if ierr != nil {
		return nil, ierr
	}
	return parseODSZipIndex(idx, format)
}

func parseODSZipIndex(idx zipIndex, format string) (*Workbook, error) {
	if format == "" {
		format = "ods"
	}
	if manData, err := readZipPart(idx, "META-INF/manifest.xml"); err == nil {
		if bytes.Contains(manData, []byte("encryption-data")) {
			return nil, fmt.Errorf("encrypted ODS files are not supported")
		}
	}
	contentXML, err := readZipPart(idx, "content.xml")
	if err != nil {
		return nil, fmt.Errorf("read ods content.xml: %w", err)
	}
	stylesXML, _ := readZipPart(idx, "styles.xml")
	metaXML, _ := readZipPart(idx, "meta.xml")
	return parseODSContent(format, false, idx, contentXML, stylesXML, metaXML)
}

func parseODSContent(format string, isFlat bool, idx zipIndex, contentXML, stylesXML, metaXML []byte) (*Workbook, error) {
	wb := &Workbook{
		Format: format,
		Assets: make(map[string][]byte),
	}

	if len(metaXML) > 0 {
		parseCorePropsXML(metaXML, wb)
	}

	rawStyles := make(map[string]odsStyleNode)
	dataStyles := make(map[string]string)
	colWidthMap := make(map[string]float64)
	rowHeightMap := make(map[string]float64)

	if len(stylesXML) > 0 {
		parseODSStylesXMLWithData(stylesXML, rawStyles, dataStyles, colWidthMap, rowHeightMap)
	}
	parseODSStylesXMLWithData(contentXML, rawStyles, dataStyles, colWidthMap, rowHeightMap)
	for nm, node := range rawStyles {
		if node.dataStyle != "" && node.style.NumFmt == "" {
			if nf := dataStyles[node.dataStyle]; nf != "" {
				node.style.NumFmt = nf
				rawStyles[nm] = node
			}
		}
	}

	resolvedStyles := resolveODSStyleParents(rawStyles)
	styleIndex := make(map[string]int)
	styleNameIdx := make(map[string]int, len(resolvedStyles))

	ensureDefaultStyle(wb)
	getStyleIdx := func(name string) int {
		if name == "" {
			return 0
		}
		if idxVal, ok := styleNameIdx[name]; ok {
			return idxVal
		}
		st, ok := resolvedStyles[name]
		if !ok {
			styleNameIdx[name] = 0
			return 0
		}
		key := odsStyleKey(st)
		if i, exists := styleIndex[key]; exists {
			styleNameIdx[name] = i
			return i
		}
		wb.Styles = append(wb.Styles, st)
		newIdx := len(wb.Styles) - 1
		styleIndex[key] = newIdx
		styleNameIdx[name] = newIdx
		return newIdx
	}

	dec := newBoundedXMLDecoder(contentXML)
	var curSheet *Sheet
	var curRowIdx int
	var curRowHeight float64
	var curRowHidden bool
	var curRowRepeat int
	var curRowCells []Cell
	var curRowMerges []MergeRange
	var curColCursor int

	inSpreadsheets := isFlat
	inTable := false
	inRow := false
	inCell := false
	inAnnotation := false
	inTextP := false
	explicitSpaceEnd := false
	implicitSpaceEnd := false
	var curColDefStyles []string
	var textBuf strings.Builder
	var annoBuf strings.Builder
	var cellLink string

	activeTextState := func() *strings.Builder {
		if inAnnotation {
			return &annoBuf
		}
		return &textBuf
	}

	writeCollapsedODFText := func(raw string) {
		buf := activeTextState()
		for i := 0; i < len(raw); i++ {
			ch := raw[i]
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				if buf.Len() == 0 || explicitSpaceEnd || implicitSpaceEnd {
					continue
				}
				buf.WriteByte(' ')
				implicitSpaceEnd = true
				continue
			}
			buf.WriteByte(ch)
			explicitSpaceEnd = false
			implicitSpaceEnd = false
		}
	}

	trimTrailingImplicitSpace := func() {
		if implicitSpaceEnd && !explicitSpaceEnd {
			buf := activeTextState()
			s := buf.String()
			if strings.HasSuffix(s, " ") {
				buf.Reset()
				buf.WriteString(s[:len(s)-1])
			}
		}
		implicitSpaceEnd = false
		explicitSpaceEnd = false
	}

	type odsCellPending struct {
		valType   string
		valStr    string
		strVal    string
		dateVal   string
		timeVal   string
		boolVal   string
		currency  string
		formula   string
		styleName string
		repeat    int
		colSpan   int
		rowSpan   int
		isCovered bool
	}
	var pending odsCellPending
	expandedCells := 0

	flushRowToSheet := func() {
		if curSheet == nil {
			return
		}
		rep := curRowRepeat
		if rep < 1 {
			rep = 1
		}
		// Trim trailing empty cells unless they carry a visible fill/border style.
		for len(curRowCells) > 0 {
			last := curRowCells[len(curRowCells)-1]
			if last.Type == CellEmpty && last.Formula == "" && last.Comment == nil && last.Hyperlink == "" && !odsHasVisibleCellStyle(wb, last.StyleIdx) {
				curRowCells = curRowCells[:len(curRowCells)-1]
			} else {
				break
			}
		}

		// Never materialize empty repeated rows or blank rows with no visible cells
		if len(curRowCells) == 0 && !curRowHidden && (rep > 1 || curRowHeight == 0) {
			curRowIdx = addBoundedCursor(curRowIdx, rep, MaxRows)
			return
		}
		if curRowIdx >= MaxRows {
			return
		}
		// Even for rep == 1 empty styled row with default height (LibreOffice trailing row 1048576),
		// skip materialization unless hidden or later rows exist; trailing empty rows are trimmed after table ends anyway.
		matRep := rep
		if matRep > 10000 {
			if len(curRowCells) > 0 {
				wb.addWarning(fmt.Sprintf("Sheet %q clipped repeated non-empty row at 10000 rows", curSheet.Name))
			}
			matRep = 10000
		}
		for k := 0; k < matRep && curRowIdx+k < MaxRows; k++ {
			if expandedCells+len(curRowCells) > MaxExpandedCells {
				break
			}
			expandedCells += len(curRowCells)
			cellsCopy := make([]Cell, len(curRowCells))
			copy(cellsCopy, curRowCells)
			rPos := curRowIdx + k
			row := Row{
				Index:    rPos,
				HeightPx: curRowHeight,
				Hidden:   curRowHidden,
				Cells:    cellsCopy,
			}
			if curRowHeight > 0 {
				curSheet.RowHeights[rPos] = curRowHeight
			}
			if curRowHidden {
				curSheet.HiddenRows[rPos] = true
			}
			curSheet.Rows = append(curSheet.Rows, row)
			for _, m := range curRowMerges {
				curSheet.Merges = append(curSheet.Merges, MergeRange{
					StartRow: rPos,
					StartCol: m.StartCol,
					EndRow:   rPos + m.EndRow,
					EndCol:   m.EndCol,
				})
			}
		}
		// Advance curRowIdx safely without signed integer wrap.
		curRowIdx = addBoundedCursor(curRowIdx, rep, MaxRows)
	}

	finalizeSheetBounds := func(sh *Sheet) {
		// Trim trailing rows that have zero cells and are not hidden (e.g. LibreOffice trailing ro1 row at 1048575)
		for len(sh.Rows) > 0 {
			last := sh.Rows[len(sh.Rows)-1]
			if len(last.Cells) == 0 && !last.Hidden {
				delete(sh.RowHeights, last.Index)
				sh.Rows = sh.Rows[:len(sh.Rows)-1]
			} else {
				break
			}
		}
		sh.MaxRow = 0
		sh.MaxCol = 0
		for _, r := range sh.Rows {
			if r.Index+1 > sh.MaxRow {
				sh.MaxRow = r.Index + 1
			}
			for _, c := range r.Cells {
				if c.Col+1 > sh.MaxCol {
					sh.MaxCol = c.Col + 1
				}
			}
		}
		for _, m := range sh.Merges {
			if m.EndRow+1 > sh.MaxRow {
				sh.MaxRow = m.EndRow + 1
			}
			if m.EndCol+1 > sh.MaxCol {
				sh.MaxCol = m.EndCol + 1
			}
		}
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "spreadsheet":
				inSpreadsheets = true
			case "table":
				if !inSpreadsheets || len(wb.Sheets) >= MaxSheets {
					continue
				}
				inTable = true
				showGrid := true
				vis := "visible"
				if attrVal(t.Attr, "display") == "false" {
					vis = "hidden"
				}
				sh := Sheet{
					Name:               attrVal(t.Attr, "name"),
					Visibility:         vis,
					DefaultColWidthPx:  DefaultColWidthPx,
					DefaultRowHeightPx: DefaultRowHeightPx,
					RowHeights:         make(map[int]float64),
					HiddenRows:         make(map[int]bool),
					ShowGridLines:      &showGrid,
				}
				if sh.Name == "" {
					sh.Name = fmt.Sprintf("Sheet%d", len(wb.Sheets)+1)
				}
				curSheet = &sh
				curRowIdx = 0
				curColCursor = 0
			case "table-column":
				if inTable && curSheet != nil {
					rep := parseODSRepeatCount(attrVal(t.Attr, "number-columns-repeated"), MaxCols)
					stName := attrVal(t.Attr, "style-name")
					defCellSt := attrVal(t.Attr, "default-cell-style-name")
					vis := attrVal(t.Attr, "visibility")
					wPx := colWidthMap[stName]
					hidden := vis == "collapse" || vis == "filter"
					var defIdx int
					if defCellSt != "" {
						defIdx = getStyleIdx(defCellSt)
					}
					if defCellSt != "" && curColCursor < 1024 {
						endC := curColCursor + rep
						if endC > 1024 {
							endC = 1024
						}
						for len(curColDefStyles) < endC {
							curColDefStyles = append(curColDefStyles, "")
						}
						for c := curColCursor; c < endC; c++ {
							curColDefStyles[c] = defCellSt
						}
					}
					if curColCursor < 1024 && (wPx > 0 || hidden || defIdx > 0) {
						end := curColCursor + rep - 1
						if end >= 1024 {
							end = 1023
						}
						if wPx <= 0 {
							wPx = DefaultColWidthPx
						}
						curSheet.Cols = append(curSheet.Cols, ColDef{
							Start:    curColCursor,
							End:      end,
							WidthPx:  wPx,
							Hidden:   hidden,
							StyleIdx: defIdx,
						})
					}
					curColCursor = addBoundedCursor(curColCursor, rep, MaxCols)
				}
			case "table-row":
				if inTable {
					inRow = true
					curRowCells = curRowCells[:0]
					curRowMerges = curRowMerges[:0]
					curRowRepeat = parseODSRepeatCount(attrVal(t.Attr, "number-rows-repeated"), MaxRows)
					curRowHeight = rowHeightMap[attrVal(t.Attr, "style-name")]
					vis := attrVal(t.Attr, "visibility")
					curRowHidden = vis == "collapse" || vis == "filter"
					curColCursor = 0
				}
			case "table-cell", "covered-table-cell":
				if inRow {
					inCell = true
					rep := parseODSRepeatCount(attrVal(t.Attr, "number-columns-repeated"), MaxCols)
					cs, _ := strconv.Atoi(attrVal(t.Attr, "number-columns-spanned"))
					rs, _ := strconv.Atoi(attrVal(t.Attr, "number-rows-spanned"))
					cellStyle := attrVal(t.Attr, "style-name")
					if cellStyle == "" && curColCursor >= 0 && curColCursor < len(curColDefStyles) {
						cellStyle = curColDefStyles[curColCursor]
					}
					pending = odsCellPending{
						valType:   attrVal(t.Attr, "value-type"),
						valStr:    attrVal(t.Attr, "value"),
						strVal:    attrVal(t.Attr, "string-value"),
						dateVal:   attrVal(t.Attr, "date-value"),
						timeVal:   attrVal(t.Attr, "time-value"),
						boolVal:   attrVal(t.Attr, "boolean-value"),
						currency:  attrVal(t.Attr, "currency"),
						formula:   cleanODSFormula(attrVal(t.Attr, "formula")),
						styleName: cellStyle,
						repeat:    rep,
						colSpan:   cs,
						rowSpan:   rs,
						isCovered: t.Name.Local == "covered-table-cell",
					}
					textBuf.Reset()
					annoBuf.Reset()
					cellLink = ""
				}
			case "annotation":
				if inCell {
					inAnnotation = true
				}
			case "p", "h":
				if inCell {
					inTextP = true
					explicitSpaceEnd = false
					implicitSpaceEnd = false
					if textBuf.Len() > 0 && !inAnnotation {
						textBuf.WriteByte('\n')
					}
					if annoBuf.Len() > 0 && inAnnotation {
						annoBuf.WriteByte('\n')
					}
				}
			case "s":
				if inCell && inTextP {
					cnt, _ := strconv.Atoi(attrVal(t.Attr, "c"))
					if cnt < 1 {
						cnt = 1
					}
					if cnt > 256 {
						cnt = 256
					}
					spaces := strings.Repeat(" ", cnt)
					if inAnnotation {
						annoBuf.WriteString(spaces)
					} else {
						textBuf.WriteString(spaces)
					}
					explicitSpaceEnd = true
					implicitSpaceEnd = false
				}
			case "tab":
				if inCell && inTextP {
					if inAnnotation {
						annoBuf.WriteByte('\t')
					} else {
						textBuf.WriteByte('\t')
					}
					explicitSpaceEnd = true
					implicitSpaceEnd = false
				}
			case "line-break":
				if inCell && inTextP {
					trimTrailingImplicitSpace()
					if inAnnotation {
						annoBuf.WriteByte('\n')
					} else {
						textBuf.WriteByte('\n')
					}
					explicitSpaceEnd = true
					implicitSpaceEnd = false
				}
			case "a":
				if inCell && !inAnnotation {
					if href := SafeHyperlink(attrVal(t.Attr, "href")); href != "" {
						cellLink = href
					}
				}
			case "image":
				if inTable && curSheet != nil && idx.files != nil {
					href := strings.TrimLeft(filepath.ToSlash(attrVal(t.Attr, "href")), "/")
					if href != "" {
						if imgData, ierr := readZipPart(idx, href); ierr == nil {
							wb.Assets[href] = imgData
							curSheet.Images = append(curSheet.Images, EmbeddedImage{
								AssetPath: href,
								AnchorCol: curColCursor,
								AnchorRow: curRowIdx,
								WidthPx:   320,
								HeightPx:  200,
							})
						}
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "spreadsheet":
				inSpreadsheets = false
			case "table":
				if inTable && curSheet != nil {
					finalizeSheetBounds(curSheet)
					wb.Sheets = append(wb.Sheets, *curSheet)
					curSheet = nil
					inTable = false
				}
			case "table-row":
				if inRow {
					flushRowToSheet()
					inRow = false
				}
			case "annotation":
				inAnnotation = false
			case "p", "h":
				if inCell && inTextP {
					trimTrailingImplicitSpace()
				}
				inTextP = false
			case "table-cell", "covered-table-cell":
				if inCell && curSheet != nil {
					rep := pending.repeat
					if pending.isCovered {
						curColCursor = addBoundedCursor(curColCursor, rep, MaxCols)
						inCell = false
						continue
					}
					txt := strings.TrimRight(textBuf.String(), "\r\n")
					if txt == "" && pending.strVal != "" {
						txt = pending.strVal
					}
					anno := strings.TrimSpace(annoBuf.String())
					stIdx := getStyleIdx(pending.styleName)
					cell := buildODSCell(pending.valType, pending.valStr, pending.dateVal, pending.timeVal, pending.boolVal, pending.currency, pending.formula, txt, stIdx, wb.Date1904)
					if anno != "" {
						cell.Comment = &Comment{Text: anno}
					}
					if cellLink != "" {
						cell.Hyperlink = cellLink
					}

					hasValue := cell.Type != CellEmpty || cell.Formula != "" || cell.Comment != nil || cell.Hyperlink != ""
					// Skip unstyled empty cells, large LibreOffice trailing repeat fillers (>256), and invisible font-only styles.
					if !hasValue && (cell.StyleIdx == 0 || rep > 256 || !odsHasVisibleCellStyle(wb, cell.StyleIdx)) {
						curColCursor = addBoundedCursor(curColCursor, rep, MaxCols)
					} else {
						matRep := rep
						if matRep > 256 {
							if hasValue {
								wb.addWarning(fmt.Sprintf("Sheet %q clipped repeated non-empty cell at 256 columns", curSheet.Name))
							}
							matRep = 256
						}
						for k := 0; k < matRep && curColCursor+k < MaxCols; k++ {
							cPos := curColCursor + k
							cCopy := cell
							cCopy.Col = cPos
							curRowCells = append(curRowCells, cCopy)
							if pending.colSpan > 1 || pending.rowSpan > 1 {
								cs := pending.colSpan
								rs := pending.rowSpan
								if cs < 1 {
									cs = 1
								}
								if rs < 1 {
									rs = 1
								}
								curRowMerges = append(curRowMerges, MergeRange{
									StartRow: 0,
									StartCol: cPos,
									EndRow:   rs - 1,
									EndCol:   cPos + cs - 1,
								})
							}
						}
						// Advance curColCursor safely without signed integer wrap.
						curColCursor = addBoundedCursor(curColCursor, rep, MaxCols)
					}
					inCell = false
				}
			}
		case xml.CharData:
			if inCell && inTextP {
				writeCollapsedODFText(string(t))
			}
		}
	}

	if len(wb.Sheets) == 0 {
		return nil, fmt.Errorf("ODS workbook contains no tables")
	}
	evaluateUncachedFormulas(wb)
	return wb, nil
}

func buildODSCell(valType, valStr, dateVal, timeVal, boolVal, currency, formula, text string, styleIdx int, date1904 bool) Cell {
	c := Cell{
		Type:     CellEmpty,
		Formula:  formula,
		StyleIdx: styleIdx,
	}
	switch valType {
	case "float", "percentage", "currency":
		if num, err := strconv.ParseFloat(strings.TrimSpace(valStr), 64); err == nil {
			if !isFiniteFloat(num) {
				c.Type = CellError
				c.Num = 0
				c.Raw = "#NUM!"
				c.Display = "#NUM!"
				return c
			}
			c.Type = CellNumber
			c.Num = num
			c.Raw = valStr
			if text != "" {
				c.Display = text
			} else {
				switch valType {
				case "percentage":
					c.Display, _ = FormatNumber(num, "0.00%", date1904)
				case "currency":
					sym := "$"
					if currency != "" && currency != "USD" {
						sym = currency + " "
					}
					disp, _ := FormatNumber(num, "#,##0.00", date1904)
					c.Display = sym + disp
				default:
					c.Display = formatGeneralFloat(num)
				}
			}
			return c
		}
	case "date":
		if serial, hasTime, ok := parseODSISO8601Date(dateVal, date1904); ok {
			c.Type = CellDate
			c.Num = serial
			c.Raw = dateVal
			if text != "" {
				c.Display = text
			} else if hasTime {
				c.Display, _ = FormatNumber(serial, "yyyy-mm-dd hh:mm:ss", date1904)
			} else {
				c.Display, _ = FormatNumber(serial, "yyyy-mm-dd", date1904)
			}
			return c
		}
	case "time":
		if serial, ok := parseODSTimeDuration(timeVal); ok {
			c.Type = CellDate
			c.Num = serial
			c.Raw = timeVal
			if text != "" {
				c.Display = text
			} else {
				c.Display, _ = FormatNumber(serial, "[h]:mm:ss", date1904)
			}
			return c
		}
	case "boolean":
		trimBool := strings.TrimSpace(boolVal)
		trimTxt := strings.TrimSpace(text)
		b := trimBool == "1" || strings.EqualFold(trimBool, "true") || trimTxt == "1" || strings.EqualFold(trimTxt, "true")
		c.Type = CellBool
		c.Bool = b
		if b {
			c.Raw = "TRUE"
			c.Display = "TRUE"
		} else {
			c.Raw = "FALSE"
			c.Display = "FALSE"
		}
		return c
	case "error":
		errTxt := strings.TrimSpace(text)
		if errTxt == "" {
			errTxt = strings.TrimSpace(valStr)
		}
		if errTxt == "" {
			errTxt = "#VALUE!"
		}
		c.Type = CellError
		c.Raw = errTxt
		c.Display = errTxt
		return c
	}

	if text != "" {
		c.Type = CellString
		c.Raw = text
		c.Display = text
	} else if valStr != "" {
		c.Type = CellString
		c.Raw = valStr
		c.Display = valStr
	}
	return c
}

var odfCellBracketRe = regexp.MustCompile(`\[([^.\]]*)\.(\$?[A-Z]{1,3}\$?[0-9]+)(?::([^.\]]*)\.(\$?[A-Z]{1,3}\$?[0-9]+))?\]`)

func cleanODSFormula(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, prefix := range []string{"of:=", "oooc:=", "msoxl:=", "="} {
		if strings.HasPrefix(strings.ToLower(s), prefix) {
			s = s[len(prefix):]
			break
		}
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "="))
	s = odfCellBracketRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := odfCellBracketRe.FindStringSubmatch(m)
		if len(sub) < 5 {
			return m
		}
		s1, ref1, ref2 := sub[1], sub[2], sub[4]
		if s1 != "" {
			if ref2 != "" {
				return s1 + "!" + ref1 + ":" + ref2
			}
			return s1 + "!" + ref1
		}
		if ref2 != "" {
			return ref1 + ":" + ref2
		}
		return ref1
	})
	return s
}

func parseODSISO8601Date(raw string, date1904 bool) (float64, bool, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false, false
	}
	layouts := []struct {
		layout  string
		hasTime bool
	}{
		{"2006-01-02T15:04:05.999999999", true},
		{"2006-01-02T15:04:05", true},
		{"2006-01-02 15:04:05", true},
		{"2006-01-02", false},
	}
	for _, l := range layouts {
		if t, err := time.Parse(l.layout, raw); err == nil {
			return TimeToSerial(t, date1904), l.hasTime, true
		}
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return TimeToSerial(t, date1904), true, true
	}
	return 0, false, false
}

func parseODSTimeDuration(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	if !strings.HasPrefix(s, "P") || len(s) < 2 {
		return 0, false
	}
	datePart, timePart, hasT := strings.Cut(s[1:], "T")
	var days, h, m, sec float64
	if datePart != "" {
		var buf strings.Builder
		for i := 0; i < len(datePart); i++ {
			ch := datePart[i]
			if (ch >= '0' && ch <= '9') || ch == '.' {
				buf.WriteByte(ch)
				continue
			}
			v, ok := parseFiniteFloat(buf.String())
			buf.Reset()
			if !ok {
				return 0, false
			}
			switch ch {
			case 'D':
				days += v
			case 'W':
				days += v * 7
			default:
				return 0, false
			}
		}
	}
	if hasT {
		var buf strings.Builder
		for i := 0; i < len(timePart); i++ {
			ch := timePart[i]
			if (ch >= '0' && ch <= '9') || ch == '.' {
				buf.WriteByte(ch)
				continue
			}
			v, ok := parseFiniteFloat(buf.String())
			buf.Reset()
			if !ok {
				v = 0
			}
			switch ch {
			case 'H':
				h = v
			case 'M':
				m = v
			case 'S':
				sec = v
			}
		}
	}
	serial := days + (h*3600+m*60+sec)/86400.0
	if neg {
		serial = -serial
	}
	return serial, true
}

type odsStyleNode struct {
	parent    string
	dataStyle string
	style     Style
}

func parseODSStylesXML(data []byte, rawStyles map[string]odsStyleNode, colWidths map[string]float64, rowHeights map[string]float64) {
	parseODSStylesXMLWithData(data, rawStyles, nil, colWidths, rowHeights)
}

func parseODSStylesXMLWithData(data []byte, rawStyles map[string]odsStyleNode, dataStyles map[string]string, colWidths map[string]float64, rowHeights map[string]float64) {
	dec := newBoundedXMLDecoder(data)
	var curName, curParent, curFamily, curDataStyle string
	var curStyle Style
	inStyle := false

	inDataStyle := false
	curDSName := ""
	curDSKind := ""
	var dsBuf strings.Builder
	inCurrencySym := false
	inDSText := false

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "body":
				return
			case "number-style", "currency-style", "percentage-style", "date-style", "time-style":
				if dataStyles != nil {
					inDataStyle = true
					curDSName = attrVal(t.Attr, "name")
					curDSKind = t.Name.Local
					dsBuf.Reset()
				}
			case "currency-symbol":
				if inDataStyle {
					inCurrencySym = true
				}
			case "text":
				if inDataStyle {
					inDSText = true
				}
			case "number":
				if inDataStyle {
					dp := 0
					if v, err := strconv.Atoi(attrVal(t.Attr, "decimal-places")); err == nil && v > 0 && v <= 10 {
						dp = v
					}
					minInt := 1
					if v, err := strconv.Atoi(attrVal(t.Attr, "min-integer-digits")); err == nil && v >= 0 && v <= 10 {
						minInt = v
					}
					grouping := attrVal(t.Attr, "grouping") == "true"
					if grouping {
						dsBuf.WriteString("#,##")
					}
					if minInt == 0 {
						dsBuf.WriteByte('#')
					} else {
						dsBuf.WriteString(strings.Repeat("0", minInt))
					}
					if dp > 0 {
						dsBuf.WriteByte('.')
						dsBuf.WriteString(strings.Repeat("0", dp))
					}
					if curDSKind == "percentage-style" {
						dsBuf.WriteByte('%')
					}
				}
			case "year":
				if inDataStyle {
					if attrVal(t.Attr, "style") == "long" {
						dsBuf.WriteString("yyyy")
					} else {
						dsBuf.WriteString("yy")
					}
				}
			case "month":
				if inDataStyle {
					if attrVal(t.Attr, "textual") == "true" {
						if attrVal(t.Attr, "style") == "long" {
							dsBuf.WriteString("mmmm")
						} else {
							dsBuf.WriteString("mmm")
						}
					} else if attrVal(t.Attr, "style") == "long" {
						dsBuf.WriteString("mm")
					} else {
						dsBuf.WriteByte('m')
					}
				}
			case "day":
				if inDataStyle {
					if attrVal(t.Attr, "style") == "long" {
						dsBuf.WriteString("dd")
					} else {
						dsBuf.WriteByte('d')
					}
				}
			case "hours":
				if inDataStyle {
					if attrVal(t.Attr, "style") == "long" {
						dsBuf.WriteString("hh")
					} else {
						dsBuf.WriteByte('h')
					}
				}
			case "minutes":
				if inDataStyle {
					if attrVal(t.Attr, "style") == "long" {
						dsBuf.WriteString("mm")
					} else {
						dsBuf.WriteByte('m')
					}
				}
			case "seconds":
				if inDataStyle {
					if attrVal(t.Attr, "style") == "long" {
						dsBuf.WriteString("ss")
					} else {
						dsBuf.WriteByte('s')
					}
				}
			case "am-pm":
				if inDataStyle {
					dsBuf.WriteString("AM/PM")
				}
			case "style":
				curName = attrVal(t.Attr, "name")
				curParent = attrVal(t.Attr, "parent-style-name")
				curFamily = attrVal(t.Attr, "family")
				curDataStyle = attrVal(t.Attr, "data-style-name")
				curStyle = Style{}
				if dataStyles != nil && curDataStyle != "" {
					curStyle.NumFmt = dataStyles[curDataStyle]
				}
				inStyle = curName != ""
			case "table-column-properties":
				if inStyle && curFamily == "table-column" {
					if px := parseODFLengthPx(attrVal(t.Attr, "column-width")); px > 0 {
						colWidths[curName] = px
					}
				}
			case "table-row-properties":
				if inStyle && curFamily == "table-row" {
					if px := parseODFLengthPx(attrVal(t.Attr, "row-height")); px > 0 {
						rowHeights[curName] = px
					}
				}
			case "table-cell-properties":
				if inStyle {
					if bg := SanitizeColorHex(attrVal(t.Attr, "background-color")); bg != "" {
						curStyle.FillColor = bg
					}
					switch attrVal(t.Attr, "vertical-align") {
					case "top":
						curStyle.VAlign = "top"
					case "middle":
						curStyle.VAlign = "middle"
					case "bottom":
						curStyle.VAlign = "bottom"
					}
					if attrVal(t.Attr, "wrap-option") == "wrap" {
						curStyle.WrapText = true
					}
					if bAll := parseODSBorder(attrVal(t.Attr, "border")); bAll != nil {
						curStyle.BorderTop = bAll
						curStyle.BorderRight = bAll
						curStyle.BorderBottom = bAll
						curStyle.BorderLeft = bAll
					}
					if b := parseODSBorder(attrVal(t.Attr, "border-top")); b != nil {
						curStyle.BorderTop = b
					}
					if b := parseODSBorder(attrVal(t.Attr, "border-right")); b != nil {
						curStyle.BorderRight = b
					}
					if b := parseODSBorder(attrVal(t.Attr, "border-bottom")); b != nil {
						curStyle.BorderBottom = b
					}
					if b := parseODSBorder(attrVal(t.Attr, "border-left")); b != nil {
						curStyle.BorderLeft = b
					}
				}
			case "text-properties":
				if inStyle {
					if c := SanitizeColorHex(attrVal(t.Attr, "color")); c != "" {
						curStyle.FontColor = c
					}
					if attrVal(t.Attr, "font-weight") == "bold" {
						curStyle.Bold = true
					}
					if attrVal(t.Attr, "font-style") == "italic" {
						curStyle.Italic = true
					}
					if fs := parseODFLengthPt(attrVal(t.Attr, "font-size")); fs > 0 {
						curStyle.FontSize = fs
					}
					if fn := attrVal(t.Attr, "font-name"); fn != "" {
						curStyle.FontName = fn
					}
				}
			case "paragraph-properties":
				if inStyle {
					switch attrVal(t.Attr, "text-align") {
					case "start", "left":
						curStyle.HAlign = "left"
					case "center":
						curStyle.HAlign = "center"
					case "end", "right":
						curStyle.HAlign = "right"
					case "justify":
						curStyle.HAlign = "justify"
					}
				}
			}
		case xml.CharData:
			if inCurrencySym || inDSText {
				dsBuf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "currency-symbol":
				inCurrencySym = false
			case "text":
				inDSText = false
			case "number-style", "currency-style", "percentage-style", "date-style", "time-style":
				if inDataStyle && dataStyles != nil && curDSName != "" {
					nf := strings.TrimSpace(dsBuf.String())
					if nf != "" {
						dataStyles[curDSName] = nf
					}
				}
				inDataStyle = false
				curDSName = ""
			case "style":
				if inStyle {
					if curFamily == "table-cell" {
						rawStyles[curName] = odsStyleNode{parent: curParent, dataStyle: curDataStyle, style: curStyle}
					}
					inStyle = false
				}
			}
		}
	}
}

func resolveODSStyleParents(nodes map[string]odsStyleNode) map[string]Style {
	resolved := make(map[string]Style, len(nodes))
	var resolve func(name string, depth int) Style
	resolve = func(name string, depth int) Style {
		if st, ok := resolved[name]; ok {
			return st
		}
		node, ok := nodes[name]
		if !ok || depth > 8 {
			return Style{FontSize: 11}
		}
		var base Style
		if node.parent != "" && node.parent != name {
			base = resolve(node.parent, depth+1)
		} else {
			base = Style{FontSize: 11}
		}
		cur := node.style
		if cur.FontName != "" {
			base.FontName = cur.FontName
		}
		if cur.FontSize > 0 {
			base.FontSize = cur.FontSize
		}
		if cur.Bold {
			base.Bold = true
		}
		if cur.Italic {
			base.Italic = true
		}
		if cur.FontColor != "" {
			base.FontColor = cur.FontColor
		}
		if cur.FillColor != "" {
			base.FillColor = cur.FillColor
		}
		if cur.HAlign != "" {
			base.HAlign = cur.HAlign
		}
		if cur.VAlign != "" {
			base.VAlign = cur.VAlign
		}
		if cur.WrapText {
			base.WrapText = true
		}
		if cur.BorderTop != nil {
			base.BorderTop = cur.BorderTop
		}
		if cur.BorderRight != nil {
			base.BorderRight = cur.BorderRight
		}
		if cur.BorderBottom != nil {
			base.BorderBottom = cur.BorderBottom
		}
		if cur.BorderLeft != nil {
			base.BorderLeft = cur.BorderLeft
		}
		if cur.NumFmt != "" {
			base.NumFmt = cur.NumFmt
		}
		resolved[name] = base
		return base
	}
	for name := range nodes {
		resolve(name, 0)
	}
	return resolved
}

func parseODSBorder(raw string) *BorderSide {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "none") {
		return nil
	}
	parts := strings.Fields(s)
	style := "thin"
	color := ""
	for _, p := range parts {
		if c := SanitizeColorHex(p); c != "" {
			color = c
		} else if strings.Contains(p, "dashed") {
			style = "dashed"
		} else if strings.Contains(p, "dotted") {
			style = "dotted"
		} else if strings.Contains(p, "double") {
			style = "double"
		} else if px := parseODFLengthPx(p); px >= 2.5 {
			style = "medium"
		}
	}
	return &BorderSide{Style: style, Color: color}
}

func odsStyleKey(s Style) string {
	bStr := func(b *BorderSide) string {
		if b == nil {
			return ""
		}
		return b.Style + ":" + b.Color
	}
	return fmt.Sprintf("%s|%s|%.1f|%v|%v|%s|%s|%s|%s|%v|%s|%s|%s|%s",
		s.NumFmt, s.FontName, s.FontSize, s.Bold, s.Italic, s.FontColor, s.FillColor,
		s.HAlign, s.VAlign, s.WrapText,
		bStr(s.BorderTop), bStr(s.BorderRight), bStr(s.BorderBottom), bStr(s.BorderLeft),
	)
}

func parseODFLengthPx(raw string) float64 {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return 0
	}
	var mult float64
	var numStr string
	switch {
	case strings.HasSuffix(raw, "cm"):
		mult = 96.0 / 2.54
		numStr = strings.TrimSuffix(raw, "cm")
	case strings.HasSuffix(raw, "mm"):
		mult = 96.0 / 25.4
		numStr = strings.TrimSuffix(raw, "mm")
	case strings.HasSuffix(raw, "in"):
		mult = 96.0
		numStr = strings.TrimSuffix(raw, "in")
	case strings.HasSuffix(raw, "pt"):
		mult = 96.0 / 72.0
		numStr = strings.TrimSuffix(raw, "pt")
	case strings.HasSuffix(raw, "px"):
		mult = 1.0
		numStr = strings.TrimSuffix(raw, "px")
	default:
		return 0
	}
	v, ok := parseFiniteFloat(numStr)
	if !ok || v <= 0 {
		return 0
	}
	px := v * mult
	if px > 600 {
		px = 600
	}
	return px
}

func parseODFLengthPt(raw string) float64 {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if strings.HasSuffix(raw, "pt") {
		if v, ok := parseFiniteFloat(strings.TrimSuffix(raw, "pt")); ok && v > 0 && v <= 4096 {
			return v
		}
	}
	return 0
}

func parseODSRepeatCount(raw string, maxVal int) int {
	if raw == "" {
		return 1
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 1 {
		return 1
	}
	if maxVal > 0 && v > maxVal {
		return maxVal
	}
	return v
}

func odsHasVisibleCellStyle(wb *Workbook, styleIdx int) bool {
	if wb == nil || styleIdx <= 0 || styleIdx >= len(wb.Styles) {
		return false
	}
	st := wb.Styles[styleIdx]
	hasBorder := func(b *BorderSide) bool {
		return b != nil && b.Style != "" && b.Style != "none"
	}
	return st.FillColor != "" || hasBorder(st.BorderTop) || hasBorder(st.BorderRight) || hasBorder(st.BorderBottom) || hasBorder(st.BorderLeft)
}
