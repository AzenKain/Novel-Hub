package griddoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type zipBudget struct {
	totalRead int64
}

type zipIndex struct {
	files  map[string]*zip.File
	budget *zipBudget
}

func buildZipIndex(zr *zip.Reader) (zipIndex, error) {
	if len(zr.File) > MaxZipEntries {
		return zipIndex{}, fmt.Errorf("archive exceeds max entry count (%d)", MaxZipEntries)
	}
	files := make(map[string]*zip.File, len(zr.File)*2)
	for _, f := range zr.File {
		norm := strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		files[norm] = f
		files[strings.ToLower(norm)] = f
	}
	return zipIndex{files: files, budget: &zipBudget{}}, nil
}

func readZipPart(idx zipIndex, name string) ([]byte, error) {
	norm := strings.TrimLeft(path.Clean(strings.ReplaceAll(name, "\\", "/")), "/")
	f, ok := idx.files[norm]
	if !ok {
		f, ok = idx.files[strings.ToLower(norm)]
	}
	if !ok {
		return nil, fmt.Errorf("missing part %q", norm)
	}
	if f.UncompressedSize64 > MaxPartBytes {
		return nil, fmt.Errorf("part %q exceeds size limit", norm)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	remaining := MaxPartBytes
	if idx.budget != nil {
		remTotal := int64(MaxTotalDecompressedBytes) - idx.budget.totalRead
		if remTotal <= 0 {
			return nil, fmt.Errorf("workbook exceeded decompressed size budget (%d bytes)", MaxTotalDecompressedBytes)
		}
		if int(remTotal) < remaining {
			remaining = int(remTotal)
		}
	}

	data, err := io.ReadAll(io.LimitReader(rc, int64(remaining)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > remaining {
		return nil, fmt.Errorf("part %q exceeds decompression budget", norm)
	}
	if idx.budget != nil {
		idx.budget.totalRead += int64(len(data))
	}
	return data, nil
}

type opcRel struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

func parseRelsPart(idx zipIndex, partPath string) map[string]opcRel {
	dir := path.Dir(partPath)
	base := path.Base(partPath)
	relsPath := path.Join(dir, "_rels", base+".rels")
	if dir == "." {
		relsPath = path.Join("_rels", base+".rels")
	}
	data, err := readZipPart(idx, relsPath)
	if err != nil {
		return nil
	}
	rels := make(map[string]opcRel)
	dec := newBoundedXMLDecoder(data)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
			id := attrVal(se.Attr, "Id")
			target := attrVal(se.Attr, "Target")
			mode := attrVal(se.Attr, "TargetMode")
			resolved := target
			if !strings.EqualFold(mode, "External") && target != "" {
				if strings.HasPrefix(target, "/") {
					resolved = strings.TrimLeft(path.Clean(target), "/")
				} else {
					resolved = strings.TrimLeft(path.Clean(path.Join(dir, target)), "/")
				}
			}
			rels[id] = opcRel{
				ID:         id,
				Type:       attrVal(se.Attr, "Type"),
				Target:     resolved,
				TargetMode: mode,
			}
		}
	}
	return rels
}

func parseCorePropsXML(data []byte, wb *Workbook) {
	if len(data) == 0 {
		return
	}
	dec := newBoundedXMLDecoder(data)
	var cur string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			cur = t.Name.Local
		case xml.EndElement:
			cur = ""
		case xml.CharData:
			val := strings.TrimSpace(string(t))
			if val == "" {
				continue
			}
			switch cur {
			case "title":
				if wb.Title == "" {
					wb.Title = val
				}
			case "creator":
				if wb.Author == "" {
					wb.Author = val
				}
			case "subject":
				if wb.Subject == "" {
					wb.Subject = val
				}
			case "description":
				if wb.Description == "" {
					wb.Description = val
				}
			}
		}
	}
}

func parseXLSXSharedStrings(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	var out []string
	dec := newBoundedXMLDecoder(data)
	inSI := false
	inT := false
	inRPh := false
	var buf strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				if len(out) >= MaxSSTEntries {
					return out
				}
				inSI = true
				buf.Reset()
			case "rPh":
				inRPh = true
			case "t":
				if inSI && !inRPh {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				if inSI {
					out = append(out, decodeOOXMLXString(buf.String()))
					inSI = false
				}
			case "rPh":
				inRPh = false
			case "t":
				inT = false
			}
		case xml.CharData:
			if inSI && inT && !inRPh {
				buf.Write(t)
			}
		}
	}
	return out
}

type xlsxSheetEntry struct {
	name       string
	visibility string
	relID      string
}

func parseXLSXBytes(data []byte, format string) (*Workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open xlsx zip: %w", err)
	}
	return parseXLSXZip(zr, format)
}

func parseXLSXZip(zr *zip.Reader, format string) (*Workbook, error) {
	idx, err := buildZipIndex(zr)
	if err != nil {
		return nil, err
	}
	wb := &Workbook{
		Format: format,
		Assets: make(map[string][]byte),
	}
	if format == "" {
		wb.Format = "xlsx"
	}

	if coreData, err := readZipPart(idx, "docProps/core.xml"); err == nil {
		parseCorePropsXML(coreData, wb)
	}

	wbPath := "xl/workbook.xml"
	if rootRels := parseRelsPart(idx, ""); len(rootRels) > 0 {
		for _, r := range rootRels {
			if strings.HasSuffix(strings.ToLower(r.Type), "/officedocument") && r.Target != "" {
				wbPath = r.Target
				break
			}
		}
	}

	wbData, err := readZipPart(idx, wbPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", wbPath, err)
	}
	wbRels := parseRelsPart(idx, wbPath)

	var sheetsMeta []xlsxSheetEntry
	dec := newBoundedXMLDecoder(wbData)
	inDefinedName := false
	var curDN DefinedName
	var dnBuf strings.Builder

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "workbookPr":
				wb.Date1904 = attrBool(t.Attr, "date1904", false)
			case "calcPr":
				wb.fullCalcOnLoad = attrBool(t.Attr, "fullCalcOnLoad", false)
				if rm := attrVal(t.Attr, "refMode"); rm != "" {
					wb.RefMode = rm
				}
			case "workbookView":
				if tabStr := attrVal(t.Attr, "activeTab"); tabStr != "" {
					if tab, perr := strconv.Atoi(tabStr); perr == nil && tab >= 0 {
						wb.ActiveSheet = tab
					}
				}
			case "sheet":
				if len(sheetsMeta) < MaxSheets {
					vis := attrVal(t.Attr, "state")
					if vis == "" {
						vis = "visible"
					}
					sheetsMeta = append(sheetsMeta, xlsxSheetEntry{
						name:       decodeOOXMLXString(attrVal(t.Attr, "name")),
						visibility: vis,
						relID:      attrVal(t.Attr, "id"),
					})
				}
			case "definedName":
				inDefinedName = true
				dnBuf.Reset()
				curDN = DefinedName{
					Name:   attrVal(t.Attr, "name"),
					Hidden: attrBool(t.Attr, "hidden", false),
				}
				if sStr := attrVal(t.Attr, "localSheetId"); sStr != "" {
					if si, perr := strconv.Atoi(sStr); perr == nil {
						curDN.Scope = &si
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "definedName" && inDefinedName {
				curDN.Formula = strings.TrimSpace(dnBuf.String())
				if curDN.Name != "" && !strings.HasPrefix(strings.ToLower(curDN.Name), "_xlnm.") {
					wb.DefinedNames = append(wb.DefinedNames, curDN)
				}
				inDefinedName = false
			}
		case xml.CharData:
			if inDefinedName {
				dnBuf.Write(t)
			}
		}
	}

	// Persons list for threadedComments
	persons := make(map[string]string)
	for _, r := range wbRels {
		if strings.HasSuffix(strings.ToLower(r.Type), "/person") {
			if pData, perr := readZipPart(idx, r.Target); perr == nil {
				parseXLSXPersons(pData, persons)
			}
		}
	}

	// Theme & Styles
	theme := DefaultOfficeTheme
	for _, r := range wbRels {
		if strings.HasSuffix(strings.ToLower(r.Type), "/theme") {
			if tData, terr := readZipPart(idx, r.Target); terr == nil {
				theme = parseXLSXTheme(tData)
			}
			break
		}
	}
	palette := ExcelIndexedPalette[:]
	var numFmts map[int]string
	if styleData, serr := readZipPart(idx, "xl/styles.xml"); serr == nil {
		wb.Styles, numFmts, palette = parseXLSXStylesWithPalette(styleData, theme)
		wb.dxfs = parseXLSXDxfs(styleData, theme, palette, numFmts)
	} else {
		for _, r := range wbRels {
			if strings.HasSuffix(strings.ToLower(r.Type), "/styles") {
				if styleData, serr := readZipPart(idx, r.Target); serr == nil {
					wb.Styles, numFmts, palette = parseXLSXStylesWithPalette(styleData, theme)
					wb.dxfs = parseXLSXDxfs(styleData, theme, palette, numFmts)
				}
				break
			}
		}
	}
	ensureDefaultStyle(wb)

	// Shared Strings
	var sharedStrings []string
	for _, r := range wbRels {
		if strings.HasSuffix(strings.ToLower(r.Type), "/sharedstrings") {
			if ssData, sserr := readZipPart(idx, r.Target); sserr == nil {
				sharedStrings = parseXLSXSharedStrings(ssData)
			}
			break
		}
	}
	if sharedStrings == nil {
		if ssData, sserr := readZipPart(idx, "xl/sharedStrings.xml"); sserr == nil {
			sharedStrings = parseXLSXSharedStrings(ssData)
		}
	}

	richImages := parseXLSXRichCellImages(wbRels, idx, wb)

	if len(sheetsMeta) == 0 {
		return nil, fmt.Errorf("workbook contains no worksheets")
	}

	cellBudget := MaxExpandedCells
	for i, sm := range sheetsMeta {
		rel, ok := wbRels[sm.relID]
		if !ok || rel.Target == "" {
			wb.addWarning(fmt.Sprintf("Skipped worksheet %q: missing relationship %s", sm.name, sm.relID))
			continue
		}
		if strings.Contains(strings.ToLower(rel.Type), "chartsheet") {
			wb.addWarning(fmt.Sprintf("Chart sheet %q was skipped", sm.name))
			continue
		}
		sheetData, serr := readZipPart(idx, rel.Target)
		if serr != nil {
			wb.addWarning(fmt.Sprintf("Skipped unreadable sheet %q: %v", sm.name, serr))
			continue
		}
		sheetRels := parseRelsPart(idx, rel.Target)
		sh, parsedCells := parseXLSXSheet(sheetData, sm, sheetRels, idx, wb, sharedStrings, persons, richImages, theme, palette, numFmts, cellBudget)
		cellBudget -= parsedCells
		if cellBudget < 0 {
			cellBudget = 0
		}
		if sh.Name == "" {
			sh.Name = fmt.Sprintf("Sheet%d", i+1)
		}
		wb.Sheets = append(wb.Sheets, sh)
	}

	if wb.ActiveSheet >= len(wb.Sheets) {
		wb.ActiveSheet = 0
	}
	evaluateUncachedFormulas(wb)
	resolveChartReferences(wb)
	applyConditionalFormatting(wb)
	return wb, nil
}

func mapAutoFilterOp(op string) string {
	switch op {
	case "lessThan":
		return "<"
	case "lessThanOrEqual":
		return "<="
	case "notEqual":
		return "<>"
	case "greaterThanOrEqual":
		return ">="
	case "greaterThan":
		return ">"
	default:
		return "="
	}
}

type sharedFormulaBase struct {
	baseRow int
	baseCol int
	formula string
}

func parseXLSXSheet(data []byte, meta xlsxSheetEntry, rels map[string]opcRel, idx zipIndex, wb *Workbook, sst []string, persons map[string]string, richImages []CellImage, theme [12]uint32, palette []uint32, numFmts map[int]string, cellBudget int) (Sheet, int) {
	showGrid := true
	sh := Sheet{
		Name:               meta.name,
		Visibility:         meta.visibility,
		DefaultColWidthPx:  DefaultColWidthPx,
		DefaultRowHeightPx: DefaultRowHeightPx,
		RowHeights:         make(map[int]float64),
		HiddenRows:         make(map[int]bool),
		ShowGridLines:      &showGrid,
	}

	sharedFormulas := make(map[string]sharedFormulaBase)
	sharedFormulaBytes := 0
	sharedFormulaLimitWarned := false
	hyperlinks := make(map[[2]int]string)

	var drawingTargets []string
	commentsMap := make(map[[2]int]Comment)
	for _, rel := range rels {
		lowType := strings.ToLower(rel.Type)
		switch {
		case strings.HasSuffix(lowType, "/comments"):
			if cData, err := readZipPart(idx, rel.Target); err == nil {
				parseXLSXComments(cData, commentsMap)
			}
		case strings.HasSuffix(lowType, "/threadedcomments"):
			if tcData, err := readZipPart(idx, rel.Target); err == nil {
				parseXLSXThreadedComments(tcData, persons, commentsMap)
			}
		case strings.HasSuffix(lowType, "/table"):
			if tData, err := readZipPart(idx, rel.Target); err == nil {
				if tbl, ok := parseXLSXTable(tData); ok {
					sh.Tables = append(sh.Tables, tbl)
				}
			}
		case strings.HasSuffix(lowType, "/drawing"):
			if rel.Target != "" {
				drawingTargets = append(drawingTargets, rel.Target)
			}
		}
	}

	dec := newBoundedXMLDecoder(data)
	var curRow *Row
	curRowStyleIdx := 0
	nextRowIdx := 0
	nextColIdx := 0
	parsedCount := 0

	var curCell *Cell
	var curCellRow, curCellCol int
	var curCellType string
	var curCellVM int
	inF := false
	inV := false
	hasV := false
	inIS := false
	inIST := false
	inISRPh := false
	var fBuf, vBuf, isBuf strings.Builder
	var curFType, curFSI, curFRef string
	type xlsxArrayRange struct {
		sr, sc, r1, c1, r2, c2 int
	}
	var arrayRanges []xlsxArrayRange
	var arrayChecks int

	inCondFmt := false
	inX14CFs := false
	curCFSqref := ""
	var curCFRule *xlsxCFRule
	var x14CFBlockRules []xlsxCFRule
	inCFDataBar := false
	inCFColorScale := false
	inCFIconSet := false
	inCFCFVO := false
	inCFFormula := false
	inCFExtID := false
	inX14CFSqref := false
	var cfFormulaBuf, cfExtIDBuf, x14SqrefBuf strings.Builder

	inAutoFilter := false
	var curAFCol *AutoFilterColumn
	inAFFilters := false
	inAFCustom := false

	inDVs := false
	var curDV *DataValidation
	inDVF1 := false
	inDVF2 := false
	inDVSqref := false
	var dvBuf strings.Builder

	flushRow := func() {
		if curRow == nil {
			return
		}
		if len(curRow.Cells) > 0 || curRow.HeightPx > 0 || curRow.Hidden || curRow.OutlineLevel > 0 || curRow.Collapsed {
			if curRow.Index+1 > sh.MaxRow {
				sh.MaxRow = curRow.Index + 1
			}
			sh.Rows = append(sh.Rows, *curRow)
		}
		curRow = nil
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tabColor":
				if col := resolveColorSpec(captureColorSpec(t.Attr), theme, palette, false); col != "" {
					sh.TabColor = col
				}
			case "sheetView":
				if sg := attrVal(t.Attr, "showGridLines"); sg != "" {
					b := sg == "1" || strings.EqualFold(sg, "true")
					sh.ShowGridLines = &b
				}
				if tl := attrVal(t.Attr, "topLeftCell"); tl != "" {
					sh.TopLeftCell = tl
				}
				if zs := attrVal(t.Attr, "zoomScale"); zs != "" {
					if z, zerr := strconv.Atoi(zs); zerr == nil && z >= 10 && z <= 400 {
						sh.ZoomScale = z
					}
				}
				if sf := attrVal(t.Attr, "showFormulas"); sf != "" {
					sh.ShowFormulas = attrBool(t.Attr, "showFormulas", false)
				}
				if sz := attrVal(t.Attr, "showZeros"); sz != "" {
					b := attrBool(t.Attr, "showZeros", true)
					sh.ShowZeros = &b
				}
				if rtl := attrVal(t.Attr, "rightToLeft"); rtl != "" {
					sh.RightToLeft = attrBool(t.Attr, "rightToLeft", false)
				}
			case "selection":
				if ac := attrVal(t.Attr, "activeCell"); ac != "" && sh.ActiveCell == "" {
					sh.ActiveCell = ac
				}
			case "pane":
				if tl := attrVal(t.Attr, "topLeftCell"); tl != "" && sh.TopLeftCell == "" {
					sh.TopLeftCell = tl
				}
				if state := attrVal(t.Attr, "state"); state == "frozen" || state == "frozenSplit" {
					xs, okX := parseFiniteFloat(attrVal(t.Attr, "xSplit"))
					ys, okY := parseFiniteFloat(attrVal(t.Attr, "ySplit"))
					if !okX || xs < 0 || xs > float64(MaxCols) {
						xs = 0
					}
					if !okY || ys < 0 || ys > float64(MaxRows) {
						ys = 0
					}
					if xs > 0 || ys > 0 {
						sh.Freeze = &FreezePane{
							Cols: int(xs),
							Rows: int(ys),
						}
					}
				}
			case "outlinePr":
				sb := attrBool(t.Attr, "summaryBelow", true)
				sr := attrBool(t.Attr, "summaryRight", true)
				sh.SummaryBelow = &sb
				sh.SummaryRight = &sr
			case "sheetFormatPr":
				if wStr := attrVal(t.Attr, "defaultColWidth"); wStr != "" {
					if w, ok := parseFiniteFloat(wStr); ok && w > 0 {
						sh.DefaultColWidthPx = ColWidthToPx(w)
					}
				}
				if hStr := attrVal(t.Attr, "defaultRowHeight"); hStr != "" {
					if h, ok := parseFiniteFloat(hStr); ok && h > 0 {
						sh.DefaultRowHeightPx = PtToPx(h)
					}
				}
				if olr, ok := strconv.Atoi(attrVal(t.Attr, "outlineLevelRow")); ok == nil && olr > 0 {
					if olr > 7 {
						olr = 7
					}
					sh.OutlineLevelRow = olr
				}
				if olc, ok := strconv.Atoi(attrVal(t.Attr, "outlineLevelCol")); ok == nil && olc > 0 {
					if olc > 7 {
						olc = 7
					}
					sh.OutlineLevelCol = olc
				}
			case "col":
				minC, err1 := strconv.Atoi(attrVal(t.Attr, "min"))
				maxC, err2 := strconv.Atoi(attrVal(t.Attr, "max"))
				if err1 == nil && err2 == nil && minC >= 1 && maxC >= minC {
					start := minC - 1
					end := maxC - 1
					if start >= MaxCols {
						continue
					}
					if end >= MaxCols {
						end = MaxCols - 1
					}
					widthPt := sh.DefaultColWidthPx
					if wStr := attrVal(t.Attr, "width"); wStr != "" {
						if w, ok := parseFiniteFloat(wStr); ok && w > 0 {
							widthPt = ColWidthToPx(w)
						}
					}
					hidden := attrBool(t.Attr, "hidden", false)
					colStyleIdx := 0
					if sStr := attrVal(t.Attr, "style"); sStr != "" {
						if sParsed, perr := strconv.Atoi(sStr); perr == nil && sParsed > 0 && sParsed < len(wb.Styles) {
							colStyleIdx = sParsed
						}
					}
					colOutline := 0
					if ol, oerr := strconv.Atoi(attrVal(t.Attr, "outlineLevel")); oerr == nil && ol > 0 {
						if ol > 7 {
							ol = 7
						}
						colOutline = ol
						if ol > sh.OutlineLevelCol {
							sh.OutlineLevelCol = ol
						}
					}
					colCollapsed := attrBool(t.Attr, "collapsed", false)
					if end > 512 && !hidden && widthPt == sh.DefaultColWidthPx && colStyleIdx == 0 && colOutline == 0 && !colCollapsed {
						continue
					}
					sh.Cols = append(sh.Cols, ColDef{
						Start:        start,
						End:          end,
						WidthPx:      widthPt,
						Hidden:       hidden,
						StyleIdx:     colStyleIdx,
						OutlineLevel: colOutline,
						Collapsed:    colCollapsed,
					})
				}
			case "row":
				flushRow()
				rIdx := nextRowIdx
				if rStr := attrVal(t.Attr, "r"); rStr != "" {
					if parsed, perr := strconv.Atoi(rStr); perr == nil && parsed > 0 {
						rIdx = parsed - 1
					}
				}
				nextRowIdx = rIdx + 1
				nextColIdx = 0
				curRowStyleIdx = 0
				if attrBool(t.Attr, "customFormat", false) || attrVal(t.Attr, "s") != "" {
					if sParsed, perr := strconv.Atoi(attrVal(t.Attr, "s")); perr == nil && sParsed >= 0 && sParsed < len(wb.Styles) {
						curRowStyleIdx = sParsed
					}
				}
				if rIdx >= MaxRows {
					continue
				}
				row := Row{Index: rIdx}
				if htStr := attrVal(t.Attr, "ht"); htStr != "" {
					if ht, ok := parseFiniteFloat(htStr); ok && ht > 0 {
						row.HeightPx = PtToPx(ht)
						sh.RowHeights[rIdx] = row.HeightPx
					}
				}
				if attrBool(t.Attr, "hidden", false) {
					row.Hidden = true
					sh.HiddenRows[rIdx] = true
				}
				if ol, oerr := strconv.Atoi(attrVal(t.Attr, "outlineLevel")); oerr == nil && ol > 0 {
					if ol > 7 {
						ol = 7
					}
					row.OutlineLevel = ol
					if ol > sh.OutlineLevelRow {
						sh.OutlineLevelRow = ol
					}
				}
				if attrBool(t.Attr, "collapsed", false) {
					row.Collapsed = true
				}
				curRow = &row
			case "c":
				if curRow == nil || parsedCount >= cellBudget {
					curCell = nil
					continue
				}
				ref := attrVal(t.Attr, "r")
				rowIdx := curRow.Index
				colIdx := nextColIdx
				if r, c, ok := ParseCellRef(ref); ok {
					rowIdx = r
					colIdx = c
				}
				nextColIdx = colIdx + 1
				if colIdx < 0 || colIdx >= MaxCols {
					continue
				}
				curCellRow = rowIdx
				curCellCol = colIdx
				curCellType = attrVal(t.Attr, "t")
				if curCellType == "" {
					curCellType = "n"
				}
				styleIdx := curRowStyleIdx
				if styleIdx == 0 && len(sh.Cols) > 0 {
					for ci := len(sh.Cols) - 1; ci >= 0; ci-- {
						cd := &sh.Cols[ci]
						if colIdx >= cd.Start && colIdx <= cd.End {
							if cd.StyleIdx > 0 {
								styleIdx = cd.StyleIdx
							}
							break
						}
					}
				}
				if sStr := attrVal(t.Attr, "s"); sStr != "" {
					if sParsed, perr := strconv.Atoi(sStr); perr == nil && sParsed >= 0 && sParsed < len(wb.Styles) {
						styleIdx = sParsed
					}
				}
				curCell = &Cell{
					Col:      colIdx,
					Type:     CellEmpty,
					StyleIdx: styleIdx,
				}
				curCellVM = 0
				if vmStr := attrVal(t.Attr, "vm"); vmStr != "" {
					if vm, verr := strconv.Atoi(vmStr); verr == nil && vm > 0 {
						curCellVM = vm
					}
				}
				fBuf.Reset()
				vBuf.Reset()
				isBuf.Reset()
				hasV = false
				curFType = ""
				curFSI = ""
				curFRef = ""
			case "f":
				if curCell != nil {
					inF = true
					curFType = attrVal(t.Attr, "t")
					curFSI = attrVal(t.Attr, "si")
					curFRef = attrVal(t.Attr, "ref")
				} else if inDVF1 || inDVF2 {
					dvBuf.Reset()
				} else if inCFCFVO && curCFRule != nil {
					inCFFormula = true
					cfFormulaBuf.Reset()
				} else if inX14CFs && curCFRule != nil {
					inCFFormula = true
					cfFormulaBuf.Reset()
				}
			case "v":
				if curCell != nil {
					inV = true
					hasV = true
				}
			case "is":
				if curCell != nil {
					inIS = true
					inISRPh = false
				}
			case "rPh":
				if inIS {
					inISRPh = true
				}
			case "t":
				if inIS && !inISRPh {
					inIST = true
				}
			case "mergeCell":
				if r1, c1, r2, c2, ok := ParseRangeRef(attrVal(t.Attr, "ref")); ok {
					sh.Merges = append(sh.Merges, MergeRange{StartRow: r1, StartCol: c1, EndRow: r2, EndCol: c2})
					if r2+1 > sh.MaxRow {
						sh.MaxRow = r2 + 1
					}
					if c2+1 > sh.MaxCol {
						sh.MaxCol = c2 + 1
					}
				}
			case "autoFilter":
				inAutoFilter = true
				if ref := attrVal(t.Attr, "ref"); ref != "" && sh.AutoFilter == "" {
					sh.AutoFilter = ref
				}
			case "filterColumn":
				if inAutoFilter {
					if colID, err := strconv.Atoi(attrVal(t.Attr, "colId")); err == nil && colID >= 0 {
						curAFCol = &AutoFilterColumn{ColID: colID}
					}
				}
			case "filters":
				if curAFCol != nil {
					curAFCol.Kind = "values"
					curAFCol.Blanks = attrBool(t.Attr, "blank", false)
					inAFFilters = true
				}
			case "filter":
				if curAFCol != nil && inAFFilters {
					curAFCol.Values = append(curAFCol.Values, attrVal(t.Attr, "val"))
				}
			case "customFilters":
				if curAFCol != nil {
					curAFCol.Kind = "custom"
					curAFCol.And = attrBool(t.Attr, "and", false)
					inAFCustom = true
				}
			case "customFilter":
				if curAFCol != nil && inAFCustom && len(curAFCol.Custom) < 2 {
					op := mapAutoFilterOp(attrVal(t.Attr, "operator"))
					curAFCol.Custom = append(curAFCol.Custom, AutoFilterCustomCond{
						Op:  op,
						Val: attrVal(t.Attr, "val"),
					})
				}
			case "top10":
				if curAFCol != nil {
					cnt := 10.0
					if vStr := attrVal(t.Attr, "val"); vStr != "" {
						if fv, ok := parseFiniteFloat(vStr); ok && fv > 0 {
							cnt = fv
						}
					}
					curAFCol.Kind = "top10"
					curAFCol.Bottom = !attrBool(t.Attr, "top", true)
					curAFCol.Percent = attrBool(t.Attr, "percent", false)
					curAFCol.Count = cnt
				}
			case "dynamicFilter":
				if curAFCol != nil {
					switch attrVal(t.Attr, "type") {
					case "aboveAverage":
						b := true
						curAFCol.Kind = "aboveAverage"
						curAFCol.AboveAverage = &b
					case "belowAverage":
						b := false
						curAFCol.Kind = "aboveAverage"
						curAFCol.AboveAverage = &b
					}
				}
			case "colorFilter":
				if curAFCol != nil {
					cellColor := attrBool(t.Attr, "cellColor", true)
					if dID, err := strconv.Atoi(attrVal(t.Attr, "dxfId")); err == nil && dID >= 0 && dID < len(wb.dxfs) {
						dxf := wb.dxfs[dID]
						if cellColor {
							curAFCol.Kind = "fillColor"
							curAFCol.Color = dxf.FillColor
						} else {
							curAFCol.Kind = "fontColor"
							curAFCol.Color = dxf.FontColor
						}
					}
				}
			case "iconFilter":
				if curAFCol != nil {
					curAFCol.Kind = "icon"
					curAFCol.IconSet = attrVal(t.Attr, "iconSet")
					if idStr := attrVal(t.Attr, "iconId"); idStr != "" {
						if idV, err := strconv.Atoi(idStr); err == nil {
							curAFCol.IconID = &idV
						}
					}
				}
			case "dataValidations":
				inDVs = true
			case "dataValidation":
				if inDVs {
					tp := attrVal(t.Attr, "type")
					if tp == "" {
						tp = "none"
					}
					curDV = &DataValidation{
						Sqref:          strings.TrimSpace(attrVal(t.Attr, "sqref")),
						Type:           tp,
						Operator:       attrVal(t.Attr, "operator"),
						AllowBlank:     attrBool(t.Attr, "allowBlank", false),
						InCellDropdown: !attrBool(t.Attr, "showDropDown", false),
						ShowInput:      attrBool(t.Attr, "showInputMessage", false),
						InputTitle:     attrVal(t.Attr, "promptTitle"),
						InputMessage:   attrVal(t.Attr, "prompt"),
						ShowError:      attrBool(t.Attr, "showErrorMessage", false),
						ErrorStyle:     attrVal(t.Attr, "errorStyle"),
						ErrorTitle:     attrVal(t.Attr, "errorTitle"),
						ErrorMessage:   attrVal(t.Attr, "error"),
					}
					if curDV.Operator == "" {
						curDV.Operator = "between"
					}
					if curDV.ErrorStyle == "" {
						curDV.ErrorStyle = "stop"
					}
				}
			case "formula1":
				if curDV != nil {
					inDVF1 = true
					dvBuf.Reset()
				}
			case "formula2":
				if curDV != nil {
					inDVF2 = true
					dvBuf.Reset()
				}
			case "sqref":
				if curDV != nil {
					inDVSqref = true
					dvBuf.Reset()
				} else if inX14CFs && inCondFmt {
					inX14CFSqref = true
					x14SqrefBuf.Reset()
				}
			case "hyperlink":
				ref := attrVal(t.Attr, "ref")
				rid := attrVal(t.Attr, "id")
				loc := attrVal(t.Attr, "location")
				var target string
				if rid != "" {
					if rel, ok := rels[rid]; ok {
						target = rel.Target
					}
				}
				if target != "" && loc != "" {
					target += "#" + loc
				} else if target == "" && loc != "" {
					target = "#" + loc
				}
				if safe := SafeHyperlink(target); safe != "" {
					if r1, c1, r2, c2, ok := ParseRangeRef(ref); ok {
						for rr := r1; rr <= r2 && rr-r1 < 100; rr++ {
							for cc := c1; cc <= c2 && cc-c1 < 100; cc++ {
								hyperlinks[[2]int{rr, cc}] = safe
							}
						}
					}
				}
			case "conditionalFormattings":
				inX14CFs = true
			case "conditionalFormatting":
				inCondFmt = true
				curCFSqref = strings.TrimSpace(attrVal(t.Attr, "sqref"))
				curCFRule = nil
				x14CFBlockRules = nil
				inCFDataBar = false
				inCFColorScale = false
				inCFIconSet = false
			case "cfRule":
				if inCondFmt {
					typ := attrVal(t.Attr, "type")
					if typ != "" {
						pri, _ := strconv.Atoi(attrVal(t.Attr, "priority"))
						r := &xlsxCFRule{
							ID:         attrVal(t.Attr, "id"),
							Sqref:      curCFSqref,
							RuleType:   typ,
							Priority:   pri,
							StopIfTrue: attrBool(t.Attr, "stopIfTrue", false),
							Operator:   attrVal(t.Attr, "operator"),
							TimePeriod: attrVal(t.Attr, "timePeriod"),
							Text:       attrVal(t.Attr, "text"),
							Bottom:     attrBool(t.Attr, "bottom", false),
							Percent:    attrBool(t.Attr, "percent", false),
						}
						if dxfStr := attrVal(t.Attr, "dxfId"); dxfStr != "" {
							if dID, err := strconv.Atoi(dxfStr); err == nil && dID >= 0 {
								r.DxfID = &dID
							}
						}
						if rkStr := attrVal(t.Attr, "rank"); rkStr != "" {
							r.Rank, _ = strconv.Atoi(rkStr)
						}
						if aaStr := attrVal(t.Attr, "aboveAverage"); aaStr != "" {
							b := aaStr == "1" || strings.EqualFold(aaStr, "true")
							r.AboveAvg = &b
						}
						r.EqualAvg = attrBool(t.Attr, "equalAverage", false)
						if sdStr := attrVal(t.Attr, "stdDev"); sdStr != "" {
							r.StdDev, _ = strconv.Atoi(sdStr)
						}
						curCFRule = r
					}
				}
			case "id":
				if curCFRule != nil && curCFRule.ID == "" && !inX14CFs {
					inCFExtID = true
					cfExtIDBuf.Reset()
				}
			case "dxf":
				if inX14CFs && curCFRule != nil {
					dxf := parseSingleDxfElement(dec, theme, palette, numFmts)
					newID := len(wb.dxfs)
					wb.dxfs = append(wb.dxfs, dxf)
					curCFRule.DxfID = &newID
				}
			case "formula":
				if curCFRule != nil {
					inCFFormula = true
					cfFormulaBuf.Reset()
				}
			case "dataBar":
				if curCFRule != nil && curCFRule.RuleType == "dataBar" {
					inCFDataBar = true
					if sv := strings.TrimSpace(attrVal(t.Attr, "showValue")); sv != "" {
						b := sv == "1" || strings.EqualFold(sv, "true")
						curCFRule.ShowValue = &b
					}
					if gr := strings.TrimSpace(attrVal(t.Attr, "gradient")); gr != "" {
						b := gr == "1" || strings.EqualFold(gr, "true")
						curCFRule.Gradient = &b
					}
				}
			case "colorScale":
				if curCFRule != nil && curCFRule.RuleType == "colorScale" {
					inCFColorScale = true
				}
			case "iconSet":
				if curCFRule != nil && curCFRule.RuleType == "iconSet" {
					inCFIconSet = true
					if is := attrVal(t.Attr, "iconSet"); is != "" {
						curCFRule.IconSet = is
					} else if curCFRule.IconSet == "" {
						curCFRule.IconSet = "3TrafficLights1"
					}
					if sv := strings.TrimSpace(attrVal(t.Attr, "showValue")); sv != "" {
						b := sv == "1" || strings.EqualFold(sv, "true")
						curCFRule.ShowValue = &b
					}
					curCFRule.Reverse = attrBool(t.Attr, "reverse", false)
				}
			case "cfvo":
				if curCFRule != nil && (inCFDataBar || inCFColorScale || inCFIconSet) {
					inCFCFVO = true
					var gtePtr *bool
					if gStr := strings.TrimSpace(attrVal(t.Attr, "gte")); gStr != "" {
						gb := gStr == "1" || strings.EqualFold(gStr, "true")
						gtePtr = &gb
					}
					curCFRule.CFVOs = append(curCFRule.CFVOs, xlsxCFVO{
						Type: attrVal(t.Attr, "type"),
						Val:  attrVal(t.Attr, "val"),
						Gte:  gtePtr,
					})
				}
			case "color", "fillColor":
				if curCFRule != nil && (inCFDataBar || inCFColorScale) {
					colHex := resolveColorSpec(captureColorSpec(t.Attr), theme, palette, false)
					if inCFDataBar && curCFRule.Color == "" && colHex != "" {
						curCFRule.Color = colHex
					}
					if inCFColorScale {
						curCFRule.Colors = append(curCFRule.Colors, colHex)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "filters":
				inAFFilters = false
			case "customFilters":
				inAFCustom = false
			case "filterColumn":
				if curAFCol != nil && curAFCol.Kind != "" {
					sh.AutoFilterCols = append(sh.AutoFilterCols, *curAFCol)
				}
				curAFCol = nil
				inAFFilters = false
				inAFCustom = false
			case "autoFilter":
				inAutoFilter = false
				curAFCol = nil
			case "formula1":
				if inDVF1 && curDV != nil {
					curDV.Formula1 = strings.TrimSpace(dvBuf.String())
				}
				inDVF1 = false
			case "formula2":
				if inDVF2 && curDV != nil {
					curDV.Formula2 = strings.TrimSpace(dvBuf.String())
				}
				inDVF2 = false
			case "sqref":
				if inDVSqref && curDV != nil {
					curDV.Sqref = strings.TrimSpace(dvBuf.String())
					inDVSqref = false
				} else if inX14CFSqref {
					curCFSqref = strings.TrimSpace(x14SqrefBuf.String())
					inX14CFSqref = false
				}
			case "dataValidation":
				if curDV != nil && curDV.Sqref != "" {
					sh.DataValidations = append(sh.DataValidations, *curDV)
				}
				curDV = nil
				inDVF1 = false
				inDVF2 = false
				inDVSqref = false
			case "dataValidations":
				inDVs = false
				curDV = nil
			case "id":
				if inCFExtID && curCFRule != nil {
					curCFRule.ID = strings.TrimSpace(cfExtIDBuf.String())
				}
				inCFExtID = false
			case "formula":
				if inCFFormula && curCFRule != nil {
					curCFRule.Formulas = append(curCFRule.Formulas, strings.TrimSpace(cfFormulaBuf.String()))
				}
				inCFFormula = false
			case "cfvo":
				inCFCFVO = false
			case "dataBar":
				inCFDataBar = false
			case "colorScale":
				inCFColorScale = false
			case "iconSet":
				inCFIconSet = false
			case "cfRule":
				if curCFRule != nil {
					if inX14CFs {
						x14CFBlockRules = append(x14CFBlockRules, *curCFRule)
					} else if curCFRule.Sqref != "" {
						sh.cfRules = append(sh.cfRules, *curCFRule)
					}
				}
				curCFRule = nil
				inCFDataBar = false
				inCFColorScale = false
				inCFIconSet = false
				inCFCFVO = false
				inCFFormula = false
				inCFExtID = false
			case "conditionalFormatting":
				if inX14CFs && len(x14CFBlockRules) > 0 {
					for i := range x14CFBlockRules {
						xr := x14CFBlockRules[i]
						if xr.ID != "" && xr.RuleType == "dataBar" {
							merged := false
							for si := range sh.cfRules {
								if sh.cfRules[si].ID == xr.ID {
									if xr.Gradient != nil {
										sh.cfRules[si].Gradient = xr.Gradient
									}
									if sh.cfRules[si].Color == "" && xr.Color != "" {
										sh.cfRules[si].Color = xr.Color
									}
									merged = true
									break
								}
							}
							if merged {
								continue
							}
						}
						if xr.Sqref == "" {
							xr.Sqref = curCFSqref
						}
						if xr.Sqref != "" {
							sh.cfRules = append(sh.cfRules, xr)
						}
					}
				}
				inCondFmt = false
				curCFSqref = ""
				curCFRule = nil
				x14CFBlockRules = nil
				inCFDataBar = false
				inCFColorScale = false
				inCFIconSet = false
				inCFCFVO = false
				inCFFormula = false
				inCFExtID = false
				inX14CFSqref = false
			case "conditionalFormattings":
				inX14CFs = false
			case "f":
				if inF {
					inF = false
					if curCell != nil {
						if curFType == "dataTable" {
							curCell.Formula = ""
							break
						}
						fmla := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fBuf.String()), "="))
						if curFType == "array" && fmla != "" {
							curCell.Formula = fmla
							if curFRef != "" {
								if r1, c1, r2, c2, ok := ParseRangeRef(curFRef); ok && !(r1 == r2 && c1 == c2) {
									curCell.arraySpillRef = curFRef
									sh.hasArrayAnchors = true
									if len(arrayRanges) < 65536 {
										arrayRanges = append(arrayRanges, xlsxArrayRange{
											sr: curCellRow, sc: curCellCol,
											r1: r1, c1: c1, r2: r2, c2: c2,
										})
									}
								}
							}
							break
						}
						if curFType == "shared" && curFSI != "" {
							if fmla != "" {
								sharedFormulas[curFSI] = sharedFormulaBase{
									baseRow: curCellRow,
									baseCol: curCellCol,
									formula: fmla,
								}
								if sharedFormulaBytes+len(fmla) <= MaxSharedFormulaBytes {
									sharedFormulaBytes += len(fmla)
									curCell.Formula = fmla
								}
							} else if base, ok := sharedFormulas[curFSI]; ok {
								if sharedFormulaBytes >= MaxSharedFormulaBytes {
									if !sharedFormulaLimitWarned {
										wb.addWarning("Shared formula expansion byte limit reached")
										sharedFormulaLimitWarned = true
									}
								} else {
									shifted := shiftFormulaA1(base.formula, curCellRow-base.baseRow, curCellCol-base.baseCol)
									if sharedFormulaBytes+len(shifted) <= MaxSharedFormulaBytes {
										sharedFormulaBytes += len(shifted)
										curCell.Formula = shifted
									} else if !sharedFormulaLimitWarned {
										wb.addWarning("Shared formula expansion byte limit reached")
										sharedFormulaLimitWarned = true
									}
								}
							}
						} else if fmla != "" {
							curCell.Formula = fmla
						}
					}
				} else if inDVF1 {
					curDV.Formula1 = strings.TrimSpace(dvBuf.String())
				} else if inDVF2 {
					curDV.Formula2 = strings.TrimSpace(dvBuf.String())
				} else if inCFCFVO && inCFFormula && curCFRule != nil && len(curCFRule.CFVOs) > 0 {
					curCFRule.CFVOs[len(curCFRule.CFVOs)-1].Val = strings.TrimSpace(cfFormulaBuf.String())
					inCFFormula = false
				} else if inX14CFs && inCFFormula && curCFRule != nil {
					curCFRule.Formulas = append(curCFRule.Formulas, strings.TrimSpace(cfFormulaBuf.String()))
					inCFFormula = false
				}
			case "v":
				inV = false
			case "rPh":
				inISRPh = false
			case "t":
				inIST = false
			case "is":
				inIS = false
				inISRPh = false
			case "c":
				if curCell != nil && curRow != nil {
					rawV := vBuf.String()
					inlineV := isBuf.String()
					if curCell.Formula == "" && len(arrayRanges) > 0 && arrayChecks < 16_000_000 {
						inSpillFollower := false
						for ai := len(arrayRanges) - 1; ai >= 0; ai-- {
							arrayChecks++
							ar := arrayRanges[ai]
							if curCellRow >= ar.r1 && curCellRow <= ar.r2 && curCellCol >= ar.c1 && curCellCol <= ar.c2 && !(curCellRow == ar.sr && curCellCol == ar.sc) {
								inSpillFollower = true
								break
							}
							if arrayChecks >= 16_000_000 {
								break
							}
						}
						if inSpillFollower {
							rawV = ""
							inlineV = ""
							hasV = false
							curCellType = "n"
						}
					}
					numFmt := ""
					if curCell.StyleIdx >= 0 && curCell.StyleIdx < len(wb.Styles) {
						numFmt = wb.Styles[curCell.StyleIdx].NumFmt
					}

					switch curCellType {
					case "s":
						if idx, perr := strconv.Atoi(strings.TrimSpace(rawV)); perr == nil && idx >= 0 && idx < len(sst) {
							curCell.Type = CellString
							curCell.Raw = sst[idx]
							curCell.Display = sst[idx]
						}
					case "inlineStr":
						decVal := decodeOOXMLXString(inlineV)
						curCell.Type = CellString
						curCell.Raw = decVal
						curCell.Display = decVal
					case "str":
						if curCell.Formula != "" && (!hasV || (rawV == "" && wb.fullCalcOnLoad)) {
							break
						}
						decVal := decodeOOXMLXString(rawV)
						curCell.Type = CellString
						curCell.Raw = decVal
						curCell.Display = decVal
					case "b":
						if curCell.Formula != "" && strings.TrimSpace(rawV) == "" {
							break
						}
						curCell.Type = CellBool
						curCell.Bool = strings.TrimSpace(rawV) == "1" || strings.EqualFold(strings.TrimSpace(rawV), "true")
						if curCell.Bool {
							curCell.Raw = "TRUE"
							curCell.Display = "TRUE"
						} else {
							curCell.Raw = "FALSE"
							curCell.Display = "FALSE"
						}
					case "e":
						if curCell.Formula != "" && strings.TrimSpace(rawV) == "" {
							break
						}
						curCell.Type = CellError
						curCell.Raw = strings.TrimSpace(rawV)
						curCell.Display = curCell.Raw
					case "d":
						if curCell.Formula != "" && strings.TrimSpace(rawV) == "" {
							break
						}
						iso := strings.TrimSpace(rawV)
						curCell.Type = CellDate
						curCell.Raw = iso
						if serial, hasTime, ok := parseODSISO8601Date(iso, wb.Date1904); ok {
							curCell.Num = serial
							if numFmt != "" && !strings.EqualFold(numFmt, "General") {
								disp, dCol := FormatCellValue(curCell, numFmt, wb.Date1904)
								curCell.Display = disp
								curCell.DisplayColor = dCol
							} else if hasTime {
								curCell.Display, _ = FormatNumber(serial, "yyyy-mm-dd hh:mm:ss", wb.Date1904)
							} else {
								curCell.Display, _ = FormatNumber(serial, "yyyy-mm-dd", wb.Date1904)
							}
						} else {
							curCell.Display = iso
						}
					default:
						if strings.TrimSpace(rawV) != "" {
							if num, perr := strconv.ParseFloat(strings.TrimSpace(rawV), 64); perr == nil {
								if !isFiniteFloat(num) {
									curCell.Type = CellError
									curCell.Num = 0
									curCell.Raw = "#NUM!"
									curCell.Display = "#NUM!"
									break
								}
								curCell.Num = num
								curCell.Raw = strings.TrimSpace(rawV)
								if IsDateFormat(numFmt) {
									curCell.Type = CellDate
								} else {
									curCell.Type = CellNumber
								}
								disp, dCol := FormatCellValue(curCell, numFmt, wb.Date1904)
								curCell.Display = disp
								curCell.DisplayColor = dCol
							} else {
								curCell.Type = CellString
								curCell.Raw = rawV
								curCell.Display = rawV
							}
						}
					}

					if cm, ok := commentsMap[[2]int{curCellRow, curCellCol}]; ok {
						copyCM := cm
						curCell.Comment = &copyCM
					}
					if hl, ok := hyperlinks[[2]int{curCellRow, curCellCol}]; ok {
						curCell.Hyperlink = hl
					}
					if curCellVM > 0 && curCellVM <= len(richImages) {
						img := richImages[curCellVM-1]
						if img.AssetPath != "" {
							imgCopy := img
							curCell.Image = &imgCopy
						}
					}

					if curCell.Type != CellEmpty || curCell.Formula != "" || curCell.StyleIdx > 0 || curCell.Comment != nil || curCell.Hyperlink != "" || curCell.Image != nil {
						if curCellCol+1 > sh.MaxCol {
							sh.MaxCol = curCellCol + 1
						}
						curRow.Cells = append(curRow.Cells, *curCell)
						parsedCount++
					}
					curCell = nil
				}
			case "row":
				flushRow()
			}
		case xml.CharData:
			if inCFExtID {
				cfExtIDBuf.Write(t)
			} else if inX14CFSqref {
				x14SqrefBuf.Write(t)
			} else if inDVF1 || inDVF2 || inDVSqref {
				dvBuf.Write(t)
			} else if inCFFormula {
				cfFormulaBuf.Write(t)
			} else if inF {
				fBuf.Write(t)
			} else if inV {
				vBuf.Write(t)
			} else if inIS && inIST && !inISRPh {
				isBuf.Write(t)
			}
		}
	}
	flushRow()

	if parsedCount >= cellBudget {
		wb.addWarning(fmt.Sprintf("Sheet %q reached workbook cell cap (%d)", sh.Name, MaxExpandedCells))
	}

	// Parse drawings after sheet column widths & row heights are populated so twoCellAnchor bounds resolve accurately.
	for _, target := range drawingTargets {
		if dData, derr := readZipPart(idx, target); derr == nil {
			drawingRels := parseRelsPart(idx, target)
			parseXLSXDrawing(dData, drawingRels, idx, wb, &sh, theme)
		}
	}

	// Attach hyperlinks parsed after <sheetData>
	if len(hyperlinks) > 0 {
		rowLookup := make(map[int]int, len(sh.Rows))
		for ri := range sh.Rows {
			rowLookup[sh.Rows[ri].Index] = ri
		}
		for pos, hl := range hyperlinks {
			ri, exists := rowLookup[pos[0]]
			if !exists {
				sh.Rows = append(sh.Rows, Row{
					Index: pos[0],
					Cells: []Cell{{Col: pos[1], Type: CellString, Raw: hl, Display: hl, Hyperlink: hl}},
				})
				rowLookup[pos[0]] = len(sh.Rows) - 1
				if pos[0]+1 > sh.MaxRow {
					sh.MaxRow = pos[0] + 1
				}
				if pos[1]+1 > sh.MaxCol {
					sh.MaxCol = pos[1] + 1
				}
				continue
			}
			found := false
			for ci := range sh.Rows[ri].Cells {
				if sh.Rows[ri].Cells[ci].Col == pos[1] {
					sh.Rows[ri].Cells[ci].Hyperlink = hl
					found = true
					break
				}
			}
			if !found {
				sh.Rows[ri].Cells = append(sh.Rows[ri].Cells, Cell{Col: pos[1], Type: CellString, Raw: hl, Display: hl, Hyperlink: hl})
				if pos[1]+1 > sh.MaxCol {
					sh.MaxCol = pos[1] + 1
				}
			}
		}
	}

	sort.Slice(sh.Rows, func(i, j int) bool { return sh.Rows[i].Index < sh.Rows[j].Index })
	for i := range sh.Rows {
		sort.Slice(sh.Rows[i].Cells, func(a, b int) bool {
			return sh.Rows[i].Cells[a].Col < sh.Rows[i].Cells[b].Col
		})
	}
	return sh, parsedCount
}

// shiftFormulaA1 translates relative A1, A:B, and 1:5 references cleanly while preserving
// string literals, single-quoted sheet names, identifiers (LOG10, SALES2024), function calls, and scientific literals.
func shiftFormulaA1(formula string, dRow, dCol int) string {
	return shiftFormulaA1WithWrap(formula, dRow, dCol, false)
}

func shiftFormulaA1Wrapping(formula string, dRow, dCol int) string {
	return shiftFormulaA1WithWrap(formula, dRow, dCol, true)
}

func shiftFormulaA1WithWrap(formula string, dRow, dCol int, wrap bool) string {
	if dRow == 0 && dCol == 0 {
		return formula
	}
	var out strings.Builder
	n := len(formula)
	for i := 0; i < n; {
		ch := formula[i]
		// Double-quoted string literal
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
		// Single-quoted sheet name `'Q1'!`
		if ch == '\'' {
			j := i + 1
			for j < n {
				if formula[j] == '\'' {
					if j+1 < n && formula[j+1] == '\'' {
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
		// Structured table reference `[Column]` or external workbook `[Book.xlsx]`; skip bracketed content verbatim.
		if ch == '[' {
			depth := 1
			j := i + 1
			for j < n && depth > 0 {
				if formula[j] == '[' {
					depth++
				} else if formula[j] == ']' {
					depth--
				}
				j++
			}
			out.WriteString(formula[i:j])
			i = j
			continue
		}

		// Try A1 reference (`[$]LETTERS[$]DIGITS`) or column range (`[$]LETTERS:[$]LETTERS`)
		if ch == '$' || isASCIILetter(ch) {
			// Ensure boundary before token: must not be preceded by identifier char or `:` handled as pair
			if i > 0 {
				prev := formula[i-1]
				if isASCIILetter(prev) || (prev >= '0' && prev <= '9') || prev == '_' || prev == '.' {
					out.WriteByte(ch)
					i++
					continue
				}
			}

			// Check if unquoted sheet prefix (`Sheet2!`) precedes
			if endTok, shifted, ok := tryShiftA1OrColToken(formula, i, dRow, dCol, wrap); ok {
				out.WriteString(shifted)
				i = endTok
				continue
			}
		}

		// Row-only range (`$?12:$?34`)
		if (ch == '$' || (ch >= '0' && ch <= '9')) && (i == 0 || !isIdentCharOrDot(formula[i-1])) {
			if endTok, shifted, ok := tryShiftRowRange(formula, i, dRow, wrap); ok {
				out.WriteString(shifted)
				i = endTok
				continue
			}
		}

		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isIdentCharOrDot(b byte) bool {
	return isASCIILetter(b) || (b >= '0' && b <= '9') || b == '_' || b == '.'
}

func tryShiftA1OrColToken(f string, start, dRow, dCol int, wrap bool) (int, string, bool) {
	n := len(f)
	p := start
	absCol := false
	if p < n && f[p] == '$' {
		absCol = true
		p++
	}
	colStart := p
	for p < n && isASCIILetter(f[p]) {
		p++
	}
	colLen := p - colStart
	if colLen == 0 || colLen > 3 {
		return 0, "", false
	}
	colStr := f[colStart:p]
	colIdx, okCol := LettersToCol(colStr)
	if !okCol {
		return 0, "", false
	}

	// Column-only range e.g. `$A:B` or `A:$B`
	if p < n && f[p] == ':' && !absCol && p+1 < n && (f[p+1] == '$' || isASCIILetter(f[p+1])) {
		// Wait to see if next side lacks digits (pure column range)
		if end2, col2, ok2 := parseColEndpoint(f, p+1); ok2 && (end2 == n || (!isIdentCharOrDot(f[end2]) && f[end2] != '(' && f[end2] != '!')) {
			c1 := shiftColBounded(colIdx, false, dCol, wrap)
			c2 := shiftColBounded(col2.idx, col2.abs, dCol, wrap)
			if c1 == "#REF!" || c2 == "#REF!" {
				return end2, "#REF!", true
			}
			return end2, c1 + ":" + c2, true
		}
	}
	if absCol && p < n && f[p] == ':' && p+1 < n && (f[p+1] == '$' || isASCIILetter(f[p+1])) {
		if end2, col2, ok2 := parseColEndpoint(f, p+1); ok2 && (end2 == n || (!isIdentCharOrDot(f[end2]) && f[end2] != '(' && f[end2] != '!')) {
			c1 := shiftColBounded(colIdx, true, dCol, wrap)
			c2 := shiftColBounded(col2.idx, col2.abs, dCol, wrap)
			if c1 == "#REF!" || c2 == "#REF!" {
				return end2, "#REF!", true
			}
			return end2, c1 + ":" + c2, true
		}
	}

	absRow := false
	if p < n && f[p] == '$' {
		absRow = true
		p++
	}
	rowStart := p
	for p < n && f[p] >= '0' && f[p] <= '9' {
		p++
	}
	if p == rowStart {
		return 0, "", false
	}
	// Reject function names (`LOG10(`) or sheet names (`Sheet1!`) or longer identifiers (`SALES2024X`)
	if p < n && (f[p] == '(' || f[p] == '!' || isIdentCharOrDot(f[p])) {
		return 0, "", false
	}
	rowNum, err := strconv.Atoi(f[rowStart:p])
	if err != nil || rowNum < 1 || rowNum > MaxRows {
		return 0, "", false
	}

	newCol := shiftColBounded(colIdx, absCol, dCol, wrap)
	newRow := shiftRowBounded(rowNum, absRow, dRow, wrap)
	if newCol == "#REF!" || newRow == "#REF!" {
		return p, "#REF!", true
	}
	return p, newCol + newRow, true
}

type colEndpt struct {
	abs bool
	idx int
}

func parseColEndpoint(f string, p int) (int, colEndpt, bool) {
	n := len(f)
	abs := false
	if p < n && f[p] == '$' {
		abs = true
		p++
	}
	s := p
	for p < n && isASCIILetter(f[p]) {
		p++
	}
	if p == s || p-s > 3 {
		return 0, colEndpt{}, false
	}
	// Reject if digits immediately follow (then it's a cell range, handled per cell)
	if p < n && (f[p] == '$' || (f[p] >= '0' && f[p] <= '9')) {
		return 0, colEndpt{}, false
	}
	idx, ok := LettersToCol(f[s:p])
	if !ok {
		return 0, colEndpt{}, false
	}
	return p, colEndpt{abs: abs, idx: idx}, true
}

func tryShiftRowRange(f string, start, dRow int, wrap bool) (int, string, bool) {
	n := len(f)
	parseRowEndpt := func(p int) (int, int, bool, bool) {
		abs := false
		if p < n && f[p] == '$' {
			abs = true
			p++
		}
		s := p
		for p < n && f[p] >= '0' && f[p] <= '9' {
			p++
		}
		if p == s {
			return 0, 0, false, false
		}
		r, err := strconv.Atoi(f[s:p])
		if err != nil || r < 1 || r > MaxRows {
			return 0, 0, false, false
		}
		return p, r, abs, true
	}
	p1, r1, a1, ok1 := parseRowEndpt(start)
	if !ok1 || p1 >= n || f[p1] != ':' {
		return 0, "", false
	}
	p2, r2, a2, ok2 := parseRowEndpt(p1 + 1)
	if !ok2 || (p2 < n && (isIdentCharOrDot(f[p2]) || f[p2] == '!')) {
		return 0, "", false
	}
	s1 := shiftRowBounded(r1, a1, dRow, wrap)
	s2 := shiftRowBounded(r2, a2, dRow, wrap)
	if s1 == "#REF!" || s2 == "#REF!" {
		return p2, "#REF!", true
	}
	return p2, s1 + ":" + s2, true
}

func shiftColBounded(col int, abs bool, dCol int, wrap bool) string {
	if !abs {
		if wrap {
			col = ((col+dCol)%MaxCols + MaxCols) % MaxCols
		} else {
			col += dCol
		}
	}
	if col < 0 || col >= MaxCols {
		return "#REF!"
	}
	prefix := ""
	if abs {
		prefix = "$"
	}
	return prefix + ColToLetters(col)
}

func shiftRowBounded(row1Based int, abs bool, dRow int, wrap bool) string {
	if !abs {
		if wrap {
			row0 := ((row1Based-1+dRow)%MaxRows + MaxRows) % MaxRows
			row1Based = row0 + 1
		} else {
			row1Based += dRow
		}
	}
	if row1Based < 1 || row1Based > MaxRows {
		return "#REF!"
	}
	prefix := ""
	if abs {
		prefix = "$"
	}
	return prefix + strconv.Itoa(row1Based)
}

func parseXLSXComments(data []byte, dst map[[2]int]Comment) {
	dec := newBoundedXMLDecoder(data)
	var authors []string
	inAuthor := false
	inComment := false
	inText := false
	inRPh := false
	var authorBuf, textBuf strings.Builder
	var curRef string
	var curAuthorID int
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "author":
				inAuthor = true
				authorBuf.Reset()
			case "comment":
				inComment = true
				curRef = attrVal(t.Attr, "ref")
				curAuthorID, _ = strconv.Atoi(attrVal(t.Attr, "authorId"))
				textBuf.Reset()
			case "rPh":
				inRPh = true
			case "t":
				if inComment && !inRPh {
					inText = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "author":
				if inAuthor {
					authors = append(authors, strings.TrimSpace(authorBuf.String()))
					inAuthor = false
				}
			case "rPh":
				inRPh = false
			case "t":
				inText = false
			case "comment":
				if inComment {
					if r, c, ok := ParseCellRef(curRef); ok {
						author := ""
						if curAuthorID >= 0 && curAuthorID < len(authors) {
							author = decodeOOXMLXString(authors[curAuthorID])
						}
						txt := decodeOOXMLXString(strings.TrimSpace(textBuf.String()))
						if author != "" && strings.HasPrefix(txt, author+":") {
							txt = strings.TrimSpace(strings.TrimPrefix(txt, author+":"))
						}
						if txt != "" {
							dst[[2]int{r, c}] = Comment{Author: author, Text: txt}
						}
					}
					inComment = false
					inRPh = false
				}
			}
		case xml.CharData:
			if inAuthor {
				authorBuf.Write(t)
			} else if inComment && inText && !inRPh {
				textBuf.Write(t)
			}
		}
	}
}

func parseXLSXPersons(data []byte, persons map[string]string) {
	dec := newBoundedXMLDecoder(data)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "person" {
			id := attrVal(se.Attr, "id")
			name := decodeOOXMLXString(attrVal(se.Attr, "displayName"))
			if id != "" && name != "" {
				persons[id] = name
			}
		}
	}
}

func parseXLSXThreadedComments(data []byte, persons map[string]string, dst map[[2]int]Comment) {
	dec := newBoundedXMLDecoder(data)
	inComment := false
	inText := false
	var curRef, curAuthor string
	var textBuf strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "threadedComment":
				inComment = true
				curRef = attrVal(t.Attr, "ref")
				pid := attrVal(t.Attr, "personId")
				curAuthor = persons[pid]
				textBuf.Reset()
			case "text":
				if inComment {
					inText = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "text":
				inText = false
			case "threadedComment":
				if inComment {
					if r, c, ok := ParseCellRef(curRef); ok {
						txt := decodeOOXMLXString(strings.TrimSpace(textBuf.String()))
						if txt != "" {
							key := [2]int{r, c}
							if existing, has := dst[key]; has && existing.Text != "" {
								if curAuthor != "" {
									existing.Text += "\n" + curAuthor + ": " + txt
								} else {
									existing.Text += "\n" + txt
								}
								dst[key] = existing
							} else {
								dst[key] = Comment{Author: curAuthor, Text: txt}
							}
						}
					}
					inComment = false
				}
			}
		case xml.CharData:
			if inComment && inText {
				textBuf.Write(t)
			}
		}
	}
}

func parseXLSXTable(data []byte) (TableDef, bool) {
	dec := newBoundedXMLDecoder(data)
	var tbl TableDef
	found := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "table":
				found = true
				tbl.Name = attrVal(se.Attr, "displayName")
				if tbl.Name == "" {
					tbl.Name = attrVal(se.Attr, "name")
				}
				tbl.Ref = attrVal(se.Attr, "ref")
				tbl.HasTotals = attrBool(se.Attr, "totalsRowCount", false) || attrVal(se.Attr, "totalsRowShown") == "1"
				if hc, err := strconv.Atoi(attrVal(se.Attr, "headerRowCount")); err == nil {
					tbl.HeaderCount = hc
				} else {
					tbl.HeaderCount = 1
				}
			case "tableColumn":
				if n := attrVal(se.Attr, "name"); n != "" {
					tbl.Columns = append(tbl.Columns, n)
				}
			}
		}
	}
	return tbl, found && tbl.Ref != ""
}

func sheetColSpanPx(sh *Sheet, cStart, cEnd int) float64 {
	if sh == nil || cEnd <= cStart {
		return 0
	}
	defW := sh.DefaultColWidthPx
	if defW <= 0 {
		defW = DefaultColWidthPx
	}
	total := float64(cEnd-cStart) * defW
	for _, c := range sh.Cols {
		lo := c.Start
		if lo < cStart {
			lo = cStart
		}
		hi := c.End + 1
		if hi > cEnd {
			hi = cEnd
		}
		if hi <= lo {
			continue
		}
		overlap := float64(hi - lo)
		w := c.WidthPx
		if c.Hidden {
			w = 0
		}
		total += overlap * (w - defW)
	}
	return total
}

func sheetRowSpanPx(sh *Sheet, rStart, rEnd int) float64 {
	if sh == nil || rEnd <= rStart {
		return 0
	}
	defH := sh.DefaultRowHeightPx
	if defH <= 0 {
		defH = DefaultRowHeightPx
	}
	total := float64(rEnd-rStart) * defH
	for rIdx, hidden := range sh.HiddenRows {
		if hidden && rIdx >= rStart && rIdx < rEnd {
			total -= defH
		}
	}
	for rIdx, ht := range sh.RowHeights {
		if rIdx >= rStart && rIdx < rEnd && !sh.HiddenRows[rIdx] {
			total += ht - defH
		}
	}
	return total
}

func computeTwoCellDimensions(sh *Sheet, fromCol, fromRow, toCol, toRow int, fromColOffPx, fromRowOffPx, toColOffPx, toRowOffPx float64) (float64, float64) {
	if sh == nil {
		return 0, 0
	}
	var wPx float64
	if toCol >= fromCol {
		wPx = sheetColSpanPx(sh, fromCol, toCol) + toColOffPx - fromColOffPx
	} else {
		wPx = -sheetColSpanPx(sh, toCol, fromCol) + toColOffPx - fromColOffPx
	}
	var hPx float64
	if toRow >= fromRow {
		hPx = sheetRowSpanPx(sh, fromRow, toRow) + toRowOffPx - fromRowOffPx
	} else {
		hPx = -sheetRowSpanPx(sh, toRow, fromRow) + toRowOffPx - fromRowOffPx
	}
	if wPx < 0 {
		wPx = 0
	}
	if hPx < 0 {
		hPx = 0
	}
	return math.Round(wPx), math.Round(hPx)
}

func expandSheetBoundsForAnchor(sh *Sheet, isTwoCell, hasTo bool, fromCol, fromRow, toCol, toRow int, dxPx, dyPx, wPx, hPx float64) {
	if sh == nil {
		return
	}
	endRow := fromRow + 1
	endCol := fromCol + 1
	if isTwoCell && hasTo {
		if toRow+1 > endRow {
			endRow = toRow + 1
		}
		if toCol+1 > endCol {
			endCol = toCol + 1
		}
	} else {
		defRowH := sh.DefaultRowHeightPx
		if defRowH <= 0 {
			defRowH = 22
		}
		defColW := sh.DefaultColWidthPx
		if defColW <= 0 {
			defColW = 72
		}
		if hPx > 0 {
			rowsSpanned := int(math.Ceil((dyPx + hPx) / defRowH))
			if fromRow+rowsSpanned > endRow {
				endRow = fromRow + rowsSpanned
			}
		}
		if wPx > 0 {
			colsSpanned := int(math.Ceil((dxPx + wPx) / defColW))
			if fromCol+colsSpanned > endCol {
				endCol = fromCol + colsSpanned
			}
		}
	}
	if endRow > MaxRows {
		endRow = MaxRows
	}
	if endCol > MaxCols {
		endCol = MaxCols
	}
	if endRow > sh.MaxRow {
		sh.MaxRow = endRow
	}
	if endCol > sh.MaxCol {
		sh.MaxCol = endCol
	}
}

func parseXLSXDrawing(data []byte, rels map[string]opcRel, idx zipIndex, wb *Workbook, sh *Sheet, theme [12]uint32) {
	dec := newBoundedXMLDecoder(data)
	inAnchor := false
	isTwoCell := false
	inFrom := false
	inTo := false
	hasTo := false
	altDepth := 0
	altChoiceSeen := false
	inFallback := false
	var curTag string
	var anchorCol, anchorRow, toCol, toRow int
	var fromColOffPx, fromRowOffPx, toColOffPx, toRowOffPx float64
	var anchorWidthPx, anchorHeightPx float64
	var colBuf, rowBuf, offBuf strings.Builder
	var altDesc string

	resolveAnchorSize := func() (float64, float64) {
		if isTwoCell && hasTo {
			if w, h := computeTwoCellDimensions(sh, anchorCol, anchorRow, toCol, toRow, fromColOffPx, fromRowOffPx, toColOffPx, toRowOffPx); w > 0 || h > 0 {
				return w, h
			}
		}
		return anchorWidthPx, anchorHeightPx
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			curTag = t.Name.Local
			switch curTag {
			case "AlternateContent":
				altDepth++
				altChoiceSeen = false
				continue
			case "Choice":
				if altDepth > 0 {
					altChoiceSeen = true
				}
				continue
			case "Fallback":
				if altDepth > 0 && altChoiceSeen {
					inFallback = true
				}
				continue
			}
			if inFallback {
				continue
			}
			switch curTag {
			case "twoCellAnchor", "oneCellAnchor", "absoluteAnchor":
				inAnchor = true
				isTwoCell = curTag == "twoCellAnchor"
				hasTo = false
				anchorCol, anchorRow, toCol, toRow = 0, 0, 0, 0
				fromColOffPx, fromRowOffPx, toColOffPx, toRowOffPx = 0, 0, 0, 0
				anchorWidthPx, anchorHeightPx = 0, 0
				altDesc = ""
			case "from":
				if inAnchor {
					inFrom = true
					inTo = false
				}
			case "to":
				if inAnchor {
					inTo = true
					inFrom = false
					hasTo = true
				}
			case "col":
				if inFrom || inTo {
					colBuf.Reset()
				}
			case "row":
				if inFrom || inTo {
					rowBuf.Reset()
				}
			case "colOff", "rowOff":
				if inFrom || inTo {
					offBuf.Reset()
				}
			case "ext":
				if inAnchor && !inFrom && !inTo {
					if cx, ok := parseFiniteFloat(attrVal(t.Attr, "cx")); ok && cx > 0 {
						anchorWidthPx = cx / 9525.0
					}
					if cy, ok := parseFiniteFloat(attrVal(t.Attr, "cy")); ok && cy > 0 {
						anchorHeightPx = cy / 9525.0
					}
				}
			case "cNvPr":
				if inAnchor {
					altDesc = attrVal(t.Attr, "descr")
					if altDesc == "" {
						altDesc = attrVal(t.Attr, "name")
					}
				}
			case "blip":
				if inAnchor {
					rid := attrVal(t.Attr, "embed")
					if rel, ok := rels[rid]; ok && rel.Target != "" {
						if imgData, ierr := readZipPart(idx, rel.Target); ierr == nil {
							normPath := filepath.ToSlash(rel.Target)
							wb.Assets[normPath] = imgData
							wPx, hPx := resolveAnchorSize()
							if wPx <= 0 {
								wPx = 320
							}
							if hPx <= 0 {
								hPx = 200
							}
							sh.Images = append(sh.Images, EmbeddedImage{
								AssetPath:  normPath,
								Alt:        altDesc,
								AnchorCol:  anchorCol,
								AnchorRow:  anchorRow,
								AnchorDxPx: fromColOffPx,
								AnchorDyPx: fromRowOffPx,
								WidthPx:    wPx,
								HeightPx:   hPx,
							})
							expandSheetBoundsForAnchor(sh, isTwoCell, hasTo, anchorCol, anchorRow, toCol, toRow, fromColOffPx, fromRowOffPx, wPx, hPx)
						}
					}
				}
			case "chart":
				if inAnchor {
					rid := attrVal(t.Attr, "id")
					if rel, ok := rels[rid]; ok && rel.Target != "" {
						if cData, cerr := readZipPart(idx, rel.Target); cerr == nil {
							if ch, ok := parseXLSXChartWithTheme(cData, theme); ok {
								ch.AnchorCol = anchorCol
								ch.AnchorRow = anchorRow
								ch.AnchorDxPx = fromColOffPx
								ch.AnchorDyPx = fromRowOffPx
								rw, rh := resolveAnchorSize()
								if rw > 0 {
									ch.WidthPx = rw
								} else if ch.WidthPx == 0 {
									ch.WidthPx = 480
								}
								if rh > 0 {
									ch.HeightPx = rh
								} else if ch.HeightPx == 0 {
									ch.HeightPx = 300
								}
								sh.Charts = append(sh.Charts, ch)
								expandSheetBoundsForAnchor(sh, isTwoCell, hasTo, anchorCol, anchorRow, toCol, toRow, fromColOffPx, fromRowOffPx, ch.WidthPx, ch.HeightPx)
							}
						}
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Fallback":
				inFallback = false
			case "AlternateContent":
				if altDepth > 0 {
					altDepth--
				}
				altChoiceSeen = false
				inFallback = false
			case "col":
				if !inFallback {
					if inFrom {
						anchorCol, _ = strconv.Atoi(strings.TrimSpace(colBuf.String()))
					} else if inTo {
						toCol, _ = strconv.Atoi(strings.TrimSpace(colBuf.String()))
					}
				}
			case "row":
				if !inFallback {
					if inFrom {
						anchorRow, _ = strconv.Atoi(strings.TrimSpace(rowBuf.String()))
					} else if inTo {
						toRow, _ = strconv.Atoi(strings.TrimSpace(rowBuf.String()))
					}
				}
			case "colOff":
				if !inFallback {
					if emu, ok := parseFiniteFloat(offBuf.String()); ok {
						if inFrom {
							fromColOffPx = emu / 9525.0
						} else if inTo {
							toColOffPx = emu / 9525.0
						}
					}
				}
			case "rowOff":
				if !inFallback {
					if emu, ok := parseFiniteFloat(offBuf.String()); ok {
						if inFrom {
							fromRowOffPx = emu / 9525.0
						} else if inTo {
							toRowOffPx = emu / 9525.0
						}
					}
				}
			case "from":
				inFrom = false
			case "to":
				inTo = false
			case "twoCellAnchor", "oneCellAnchor", "absoluteAnchor":
				inAnchor = false
				isTwoCell = false
			}
			curTag = ""
		case xml.CharData:
			if (inFrom || inTo) && !inFallback {
				switch curTag {
				case "col":
					colBuf.Write(t)
				case "row":
					rowBuf.Write(t)
				case "colOff", "rowOff":
					offBuf.Write(t)
				}
			}
		}
	}
}

func parseXLSXChart(data []byte) (Chart, bool) {
	return parseXLSXChartWithTheme(data, DefaultOfficeTheme)
}

func parseXLSXChartWithTheme(data []byte, theme [12]uint32) (Chart, bool) {
	ch := Chart{Kind: "column", LegendPos: "none"}
	dec := newBoundedXMLDecoder(data)
	var stack []string
	inChartTitle := false
	inLegend := false
	inCatAx := false
	inValAx := false
	inAxTitle := false
	var axTitleBuf strings.Builder
	inSer := false
	inSerSpPr := false
	inDPt := false
	curDPtIdx := -1
	inDPtSpPr := false
	inSerTx := false
	inCat := false
	inXVal := false
	inVal := false
	var curSer *ChartSeries
	var catSlots []string
	var valSlots []float64
	var xValSlots []float64
	var serPtColors map[int]string
	curPtIdx := -1
	var txtBuf strings.Builder
	curSchemeIdx := -1
	curSchemeSlotTarget := "" // "ser" or "dpt"

	parentTag := func() string {
		if len(stack) >= 2 {
			return stack[len(stack)-2]
		}
		return ""
	}

	resolveThemeSlotHex := func(slotName string) string {
		if idx, ok := themeSlotOrder[slotName]; ok && idx >= 0 && idx < len(theme) {
			return formatRGB(theme[idx])
		}
		return ""
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			loc := t.Name.Local
			stack = append(stack, loc)
			switch loc {
			case "barChart", "bar3DChart":
				ch.Kind = "column"
			case "barDir":
				if attrVal(t.Attr, "val") == "bar" {
					ch.Kind = "bar"
				}
			case "grouping":
				if g := attrVal(t.Attr, "val"); g != "" && ch.Grouping == "" {
					ch.Grouping = g
				}
			case "varyColors":
				if attrBool(t.Attr, "val", true) {
					ch.VaryColors = true
				}
			case "firstSliceAng":
				if ang, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
					ch.FirstSliceAngle = ang
				}
			case "holeSize":
				if hs, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && hs > 0 && hs < 100 {
					ch.HoleSizePct = hs
				}
			case "legend":
				inLegend = true
				if ch.LegendPos == "none" {
					ch.LegendPos = "r"
				}
			case "legendPos":
				if inLegend {
					if lp := attrVal(t.Attr, "val"); lp != "" {
						ch.LegendPos = lp
					}
				}
			case "majorGridlines":
				ch.ShowGridlines = true
			case "catAx", "dateAx", "serAx":
				inCatAx = true
			case "valAx":
				inValAx = true
			case "lineChart", "line3DChart":
				ch.Kind = "line"
			case "pieChart", "pie3DChart", "ofPieChart":
				ch.Kind = "pie"
			case "doughnutChart":
				ch.Kind = "doughnut"
			case "areaChart", "area3DChart":
				ch.Kind = "area"
			case "scatterChart", "bubbleChart":
				ch.Kind = "scatter"
			case "radarChart":
				ch.Kind = "radar"
			case "title":
				if parentTag() == "chart" && !inSer {
					inChartTitle = true
				} else if (inCatAx || inValAx) && !inSer {
					inAxTitle = true
					axTitleBuf.Reset()
				}
			case "ser":
				inSer = true
				inSerSpPr = false
				inDPt = false
				inDPtSpPr = false
				s := ChartSeries{}
				curSer = &s
				catSlots = nil
				valSlots = nil
				xValSlots = nil
				serPtColors = make(map[int]string)
			case "dPt":
				if inSer {
					inDPt = true
					curDPtIdx = -1
				}
			case "idx":
				if inDPt {
					if idx, perr := strconv.Atoi(attrVal(t.Attr, "val")); perr == nil && idx >= 0 && idx < MaxChartPoints {
						curDPtIdx = idx
					}
				}
			case "spPr":
				if inDPt {
					inDPtSpPr = true
				} else if inSer {
					inSerSpPr = true
				}
			case "srgbClr":
				if col := SanitizeColorHex(attrVal(t.Attr, "val")); col != "" {
					if inDPt && inDPtSpPr && curDPtIdx >= 0 {
						serPtColors[curDPtIdx] = col
					} else if inSer && inSerSpPr && curSer != nil && curSer.Color == "" {
						curSer.Color = col
					}
				}
			case "schemeClr":
				val := attrVal(t.Attr, "val")
				if slot, ok := themeSlotOrder[val]; ok {
					curSchemeIdx = slot
					hex := resolveThemeSlotHex(val)
					if inDPt && inDPtSpPr && curDPtIdx >= 0 && serPtColors[curDPtIdx] == "" {
						curSchemeSlotTarget = "dpt"
						serPtColors[curDPtIdx] = hex
					} else if inSer && inSerSpPr && curSer != nil && curSer.Color == "" {
						curSchemeSlotTarget = "ser"
						curSer.Color = hex
					}
				}
			case "tint", "shade", "lumMod", "lumOff":
				if curSchemeIdx >= 0 && curSchemeIdx < len(theme) && curSchemeSlotTarget != "" {
					if v, ok := parseFiniteFloat(attrVal(t.Attr, "val")); ok {
						tintRatio := 0.0
						switch loc {
						case "tint":
							tintRatio = 1.0 - (v / 100000.0)
						case "shade":
							tintRatio = -(1.0 - (v / 100000.0))
						case "lumMod":
							tintRatio = -(1.0 - (v / 100000.0))
						case "lumOff":
							tintRatio = v / 100000.0
						}
						col := formatRGB(applyColorTint(theme[curSchemeIdx], tintRatio))
						if curSchemeSlotTarget == "dpt" && curDPtIdx >= 0 {
							serPtColors[curDPtIdx] = col
						} else if curSchemeSlotTarget == "ser" && curSer != nil {
							curSer.Color = col
						}
					}
				}
			case "tx":
				if inSer {
					inSerTx = true
				}
			case "cat":
				if inSer {
					inCat = true
				}
			case "xVal":
				if inSer {
					inXVal = true
				}
			case "val", "yVal":
				if inSer {
					inVal = true
				}
			case "pt":
				if inSer && (inCat || inXVal || inVal) {
					if idx, perr := strconv.Atoi(attrVal(t.Attr, "idx")); perr == nil && idx >= 0 && idx < MaxChartPoints {
						curPtIdx = idx
					} else {
						curPtIdx = -1
					}
				}
			case "t", "v", "f":
				txtBuf.Reset()
			}
		case xml.EndElement:
			loc := t.Name.Local
			switch loc {
			case "schemeClr":
				curSchemeIdx = -1
				curSchemeSlotTarget = ""
			case "f":
				val := strings.TrimSpace(txtBuf.String())
				if inSer && curSer != nil && val != "" {
					if inSerTx && curSer.nameFormula == "" {
						curSer.nameFormula = val
					} else if inCat && curSer.catFormula == "" {
						curSer.catFormula = val
					} else if inXVal && curSer.xValFormula == "" {
						curSer.xValFormula = val
					} else if inVal && curSer.valFormula == "" {
						curSer.valFormula = val
					}
				}
			case "t":
				if inChartTitle && !inSer && !inAxTitle {
					val := strings.TrimSpace(txtBuf.String())
					if val != "" {
						if ch.Title != "" {
							ch.Title += " "
						}
						ch.Title += val
					}
				} else if inAxTitle && !inSer {
					val := strings.TrimSpace(txtBuf.String())
					if val != "" {
						if axTitleBuf.Len() > 0 {
							axTitleBuf.WriteByte(' ')
						}
						axTitleBuf.WriteString(val)
					}
				}
			case "v":
				val := strings.TrimSpace(txtBuf.String())
				if inSer && curSer != nil {
					if inSerTx {
						curSer.Name = val
					} else if inCat {
						idx := curPtIdx
						if idx < 0 {
							idx = len(catSlots)
						}
						if idx < MaxChartPoints {
							for len(catSlots) <= idx {
								catSlots = append(catSlots, "")
							}
							catSlots[idx] = val
						}
					} else if inXVal {
						if num, ok := parseFiniteFloat(val); ok {
							idx := curPtIdx
							if idx < 0 {
								idx = len(xValSlots)
							}
							if idx < MaxChartPoints {
								for len(xValSlots) <= idx {
									xValSlots = append(xValSlots, 0)
								}
								xValSlots[idx] = num
							}
						}
					} else if inVal {
						if num, ok := parseFiniteFloat(val); ok {
							idx := curPtIdx
							if idx < 0 {
								idx = len(valSlots)
							}
							if idx < MaxChartPoints {
								for len(valSlots) <= idx {
									valSlots = append(valSlots, 0)
								}
								valSlots[idx] = num
							}
						}
					}
				}
			case "pt":
				curPtIdx = -1
			case "spPr":
				if inDPtSpPr {
					inDPtSpPr = false
				} else {
					inSerSpPr = false
				}
			case "dPt":
				inDPt = false
				inDPtSpPr = false
				curDPtIdx = -1
			case "tx":
				inSerTx = false
			case "cat":
				inCat = false
			case "xVal":
				inXVal = false
			case "val", "yVal":
				inVal = false
			case "ser":
				if curSer != nil && (len(valSlots) > 0 || curSer.valFormula != "") {
					curSer.Values = valSlots
					curSer.XValues = xValSlots
					if len(serPtColors) > 0 {
						maxIdx := 0
						for idx := range serPtColors {
							if idx > maxIdx {
								maxIdx = idx
							}
						}
						pts := make([]string, maxIdx+1)
						for idx, col := range serPtColors {
							pts[idx] = col
						}
						curSer.PointColors = pts
					}
					ch.Series = append(ch.Series, *curSer)
					if len(ch.Categories) == 0 && len(catSlots) > 0 {
						ch.Categories = catSlots
					}
				}
				catSlots = nil
				valSlots = nil
				xValSlots = nil
				serPtColors = nil
				curSer = nil
				inSer = false
				inSerSpPr = false
				inDPt = false
				inDPtSpPr = false
			case "title":
				if inAxTitle {
					axT := strings.TrimSpace(axTitleBuf.String())
					if inCatAx && ch.CatAxisTitle == "" {
						ch.CatAxisTitle = axT
					} else if inValAx && ch.ValAxisTitle == "" {
						ch.ValAxisTitle = axT
					}
					inAxTitle = false
					axTitleBuf.Reset()
				}
				inChartTitle = false
			case "legend":
				inLegend = false
			case "catAx", "dateAx", "serAx":
				inCatAx = false
			case "valAx":
				inValAx = false
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				if top == "t" || top == "v" || top == "f" {
					txtBuf.Write(t)
				}
			}
		}
	}
	return ch, len(ch.Series) > 0
}

// parseXLSXRichCellImages resolves Excel xl/metadata.xml + xl/richData/* ("Place in Cell" / XLRICHVALUE)
// into 0-based entries aligned with cell attribute vm="N" (1-based).
func parseXLSXRichCellImages(wbRels map[string]opcRel, idx zipIndex, wb *Workbook) []CellImage {
	findRel := func(subType, fallbackPath string) (string, []byte) {
		for _, r := range wbRels {
			if strings.HasSuffix(strings.ToLower(r.Type), subType) && r.Target != "" {
				if d, err := readZipPart(idx, r.Target); err == nil {
					return r.Target, d
				}
			}
		}
		if fallbackPath != "" {
			if d, err := readZipPart(idx, fallbackPath); err == nil {
				return fallbackPath, d
			}
		}
		return "", nil
	}

	_, metaData := findRel("/sheetmetadata", "xl/metadata.xml")
	if len(metaData) == 0 {
		return nil
	}
	vmToRV := parseRichMetadataVM(metaData)
	if len(vmToRV) == 0 {
		return nil
	}

	_, structData := findRel("/rdrichvaluestructure", "xl/richData/rdrichvaluestructure.xml")
	relDocPath, relDocData := findRel("/richvaluerel", "xl/richData/richValueRel.xml")
	_, rvData := findRel("/rdrichvalue", "xl/richData/rdrichvalue.xml")
	if len(relDocData) == 0 || len(rvData) == 0 {
		return nil
	}

	// 1. Resolve <rel r:id="..."/> sequence via sibling .rels into stored asset paths.
	relRels := parseRelsPart(idx, relDocPath)
	relAssets := make([]string, 0, 16)
	decRel := newBoundedXMLDecoder(relDocData)
	for {
		tok, err := decRel.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "rel" {
			continue
		}
		rID := attrVal(se.Attr, "id")
		assetPath := ""
		if rel, exists := relRels[rID]; exists && rel.Target != "" {
			normPath := strings.TrimLeft(strings.ReplaceAll(rel.Target, "\\", "/"), "/")
			if _, stored := wb.Assets[normPath]; stored {
				assetPath = normPath
			} else if len(wb.Assets) < 4096 {
				if imgBytes, rerr := readZipPart(idx, rel.Target); rerr == nil && len(imgBytes) > 0 {
					wb.Assets[normPath] = imgBytes
					assetPath = normPath
				}
			}
		}
		relAssets = append(relAssets, assetPath)
	}
	if len(relAssets) == 0 {
		return nil
	}

	// 2. Parse <rvStructures> to find which structure index represents images and which field indices carry RelId & AltText.
	type imgStructSpec struct {
		relField int
		altField int
	}
	structSpecs := make(map[int]imgStructSpec)
	if len(structData) > 0 {
		decSt := newBoundedXMLDecoder(structData)
		sIdx := -1
		inS := false
		sType := ""
		keyIdx := 0
		locRelIdx := -1
		altIdx := -1
		for {
			tok, err := decSt.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "s":
					sIdx++
					inS = true
					sType = attrVal(t.Attr, "t")
					keyIdx = 0
					locRelIdx = -1
					altIdx = -1
				case "k":
					if inS {
						kn := attrVal(t.Attr, "n")
						if kn == "_rvRel:LocalImageIdentifier" || strings.HasSuffix(kn, ":LocalImageIdentifier") {
							locRelIdx = keyIdx
						} else if strings.EqualFold(kn, "Text") || strings.EqualFold(kn, "AltText") {
							if altIdx < 0 {
								altIdx = keyIdx
							}
						}
						keyIdx++
					}
				}
			case xml.EndElement:
				if t.Name.Local == "s" && inS {
					if locRelIdx >= 0 || strings.EqualFold(sType, "_localImage") {
						if locRelIdx < 0 {
							locRelIdx = 0
						}
						structSpecs[sIdx] = imgStructSpec{relField: locRelIdx, altField: altIdx}
					}
					inS = false
				}
			}
		}
	}

	// 3. Parse <rvData><rv s="..."><v>...</v></rv> into richValue index -> CellImage.
	rvImages := make([]CellImage, 0, 16)
	decRV := newBoundedXMLDecoder(rvData)
	inRV := false
	curSIdx := 0
	var rvFields []string
	inFieldV := false
	var vText strings.Builder
	for {
		tok, err := decRV.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rv":
				inRV = true
				curSIdx, _ = strconv.Atoi(attrVal(t.Attr, "s"))
				rvFields = rvFields[:0]
			case "v":
				if inRV {
					inFieldV = true
					vText.Reset()
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				if inFieldV {
					rvFields = append(rvFields, strings.TrimSpace(vText.String()))
					inFieldV = false
				}
			case "rv":
				if inRV {
					var ci CellImage
					if spec, ok := structSpecs[curSIdx]; ok {
						if spec.relField >= 0 && spec.relField < len(rvFields) {
							if ri, perr := strconv.Atoi(rvFields[spec.relField]); perr == nil && ri >= 0 && ri < len(relAssets) {
								ci.AssetPath = relAssets[ri]
							}
						}
						if spec.altField >= 0 && spec.altField < len(rvFields) {
							ci.Alt = decodeOOXMLXString(rvFields[spec.altField])
						}
					} else if len(structSpecs) == 0 && len(rvFields) > 0 {
						if ri, perr := strconv.Atoi(rvFields[0]); perr == nil && ri >= 0 && ri < len(relAssets) {
							ci.AssetPath = relAssets[ri]
						}
					}
					rvImages = append(rvImages, ci)
					inRV = false
				}
			}
		case xml.CharData:
			if inFieldV {
				vText.Write(t)
			}
		}
	}
	if len(rvImages) == 0 {
		return nil
	}

	// 4. Map 0-based vm index (vm-1) -> richImages[vm-1]
	out := make([]CellImage, len(vmToRV))
	for i, rvIdx := range vmToRV {
		if rvIdx >= 0 && rvIdx < len(rvImages) {
			out[i] = rvImages[rvIdx]
		}
	}
	return out
}

func parseRichMetadataVM(metaData []byte) []int {
	dec := newBoundedXMLDecoder(metaData)
	richTypeID := 0
	typeIdx := 0
	inFutureRV := false
	futureDepth := 0
	inValueMeta := false
	inFutureBK := false
	curFutureRVIdx := -1
	var futureToRV []int
	inValueBK := false
	curVMIdx := -1
	var vmToRV []int

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "metadataType":
				typeIdx++
				if strings.EqualFold(attrVal(t.Attr, "name"), "XLRICHVALUE") {
					richTypeID = typeIdx
				}
			case "futureMetadata":
				if strings.EqualFold(attrVal(t.Attr, "name"), "XLRICHVALUE") {
					inFutureRV = true
					futureDepth = 1
				}
			case "valueMetadata":
				inValueMeta = true
			case "bk":
				if inFutureRV {
					inFutureBK = true
					curFutureRVIdx = -1
				} else if inValueMeta {
					inValueBK = true
					curVMIdx = -1
				}
			case "rvb":
				if inFutureBK {
					if iv, perr := strconv.Atoi(attrVal(t.Attr, "i")); perr == nil && iv >= 0 {
						curFutureRVIdx = iv
					}
				}
			case "rc":
				if inValueBK {
					tid, _ := strconv.Atoi(attrVal(t.Attr, "t"))
					vIdx, _ := strconv.Atoi(attrVal(t.Attr, "v"))
					if (richTypeID == 0 || tid == richTypeID) && vIdx >= 0 {
						curVMIdx = vIdx
					}
				}
			default:
				if inFutureRV {
					futureDepth++
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "futureMetadata":
				inFutureRV = false
				futureDepth = 0
			case "valueMetadata":
				inValueMeta = false
			case "bk":
				if inFutureBK {
					futureToRV = append(futureToRV, curFutureRVIdx)
					inFutureBK = false
				} else if inValueBK {
					resolvedRV := -1
					if curVMIdx >= 0 && curVMIdx < len(futureToRV) {
						resolvedRV = futureToRV[curVMIdx]
					}
					vmToRV = append(vmToRV, resolvedRV)
					inValueBK = false
				}
			default:
				if inFutureRV && futureDepth > 1 {
					futureDepth--
				}
			}
		}
	}
	return vmToRV
}
