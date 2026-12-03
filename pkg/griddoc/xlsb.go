package griddoc

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
	"unicode/utf16"
)

// BIFF12 record IDs (MS-XLSB)
const (
	brtRowHdr             = 0x0000
	brtCellBlank          = 0x0001
	brtCellRk             = 0x0002
	brtCellError          = 0x0003
	brtCellBool           = 0x0004
	brtCellReal           = 0x0005
	brtCellSt             = 0x0006
	brtCellIsst           = 0x0007
	brtFmlaString         = 0x0008
	brtFmlaNum            = 0x0009
	brtFmlaBool           = 0x000A
	brtFmlaError          = 0x000B
	brtSSTItem            = 0x0013
	brtFRTBegin           = 0x0023
	brtFRTEnd             = 0x0024
	brtACBegin            = 0x0025
	brtACEnd              = 0x0026
	brtName               = 0x0027
	brtFont               = 0x002B
	brtFmt                = 0x002C
	brtFill               = 0x002D
	brtBorder             = 0x002E
	brtXF                 = 0x002F
	brtColInfo            = 0x003C
	brtCellRString        = 0x003E
	brtPane               = 0x0097
	brtWbProp             = 0x0099
	brtBundleSh           = 0x009C
	brtBookView           = 0x009E
	brtMergeCell          = 0x00B0
	brtSupBookSrc         = 0x0163
	brtSupSelf            = 0x0165
	brtSupSame            = 0x0166
	brtExternSheet        = 0x016A
	brtArrFmla            = 0x01AA
	brtShrFmla            = 0x01AB
	brtIndexedColor       = 0x01DB
	brtWsFmtInfo          = 0x01E5
	brtDXF                = 0x01FB
	brtBeginIndexedColors = 0x0235
	brtEndIndexedColors   = 0x0236
	brtBeginCellXFs       = 0x0269
	brtEndCellXFs         = 0x026A
	brtBeginCommentAuthor = 0x0278
	brtBeginComment       = 0x027B
	brtCommentText        = 0x027D
	brtSupAddin           = 0x029B
)

func parseXLSBBytes(data []byte) (*Workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open xlsb zip: %w", err)
	}
	return parseXLSBZip(zr)
}

func parseXLSBZip(zr *zip.Reader) (*Workbook, error) {
	idx, err := buildZipIndex(zr)
	if err != nil {
		return nil, err
	}
	wb := &Workbook{
		Format: "xlsb",
		Assets: make(map[string][]byte),
	}
	if coreData, err := readZipPart(idx, "docProps/core.xml"); err == nil {
		parseCorePropsXML(coreData, wb)
	}

	wbBinPath := "xl/workbook.bin"
	wbData, err := readZipPart(idx, wbBinPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", wbBinPath, err)
	}
	wbRels := parseRelsPart(idx, wbBinPath)

	type pendingXlsbName struct {
		name   string
		scope  *int
		hidden bool
		rgce   []byte
		rgcb   []byte
	}
	var sheetsMeta []xlsxSheetEntry
	var links biffFormulaLinks
	var pendingNames []pendingXlsbName

	walkBIFF12(wbData, func(recID uint32, payload []byte) bool {
		switch recID {
		case brtWbProp:
			if len(payload) >= 4 {
				flags := binary.LittleEndian.Uint32(payload[0:4])
				wb.Date1904 = (flags & 0x01) != 0
			}
		case brtBookView:
			// xWin(4), yWin(4), dxWin(4), dyWin(4), dTabRatio(4), itabFirst(4), itabCur(4)
			if len(payload) >= 28 {
				tabCur := int(binary.LittleEndian.Uint32(payload[24:28]))
				if tabCur >= 0 {
					wb.ActiveSheet = tabCur
				}
			}
		case brtSupSelf, brtSupSame, brtSupAddin, brtSupBookSrc:
			links.books = append(links.books, biffSupBookInfo{
				internal: recID == brtSupSelf || recID == brtSupSame,
				addin:    recID == brtSupAddin,
			})
		case brtExternSheet:
			if len(payload) >= 4 {
				cnt := int(binary.LittleEndian.Uint32(payload[0:4]))
				for k := 0; k < cnt && 4+(k+1)*12 <= len(payload); k++ {
					off := 4 + k*12
					links.xti = append(links.xti, biffXTI{
						book:  uint16(binary.LittleEndian.Uint32(payload[off : off+4])),
						first: int16(int32(binary.LittleEndian.Uint32(payload[off+4 : off+8]))),
						last:  int16(int32(binary.LittleEndian.Uint32(payload[off+8 : off+12]))),
					})
				}
			}
		case brtName:
			if len(payload) >= 17 && len(links.names) < MaxZipEntries {
				flags := binary.LittleEndian.Uint32(payload[0:4])
				itab := binary.LittleEndian.Uint32(payload[5:9])
				nm, off := readBiff12Str(payload, 9)
				if (flags & 0x20) != 0 {
					nm = "_xlnm." + nm
				}
				links.names = append(links.names, nm)
				if off+4 <= len(payload) {
					cce := int(binary.LittleEndian.Uint32(payload[off : off+4]))
					off += 4
					if cce > 0 && off+cce <= len(payload) {
						rgce := append([]byte(nil), payload[off:off+cce]...)
						off += cce
						var rgcb []byte
						if off+4 <= len(payload) {
							cb := int(binary.LittleEndian.Uint32(payload[off : off+4]))
							off += 4
							if cb > 0 && off+cb <= len(payload) {
								rgcb = append([]byte(nil), payload[off:off+cb]...)
							}
						}
						var scopePtr *int
						if itab != 0xFFFFFFFF {
							sc := int(itab)
							scopePtr = &sc
						}
						pendingNames = append(pendingNames, pendingXlsbName{
							name:   nm,
							scope:  scopePtr,
							hidden: (flags & 0x01) != 0,
							rgce:   rgce,
							rgcb:   rgcb,
						})
					}
				}
			}
		case brtBundleSh:
			if len(payload) < 12 || len(sheetsMeta) >= MaxSheets {
				return true
			}
			hsState := binary.LittleEndian.Uint32(payload[0:4])
			vis := "visible"
			switch hsState {
			case 1:
				vis = "hidden"
			case 2:
				vis = "veryHidden"
			}
			relID, off := readBiff12Str(payload, 8)
			name, _ := readBiff12Str(payload, off)
			sheetsMeta = append(sheetsMeta, xlsxSheetEntry{
				name:       name,
				visibility: vis,
				relID:      relID,
			})
			links.sheets = append(links.sheets, name)
		}
		return true
	})

	for _, pn := range pendingNames {
		if fml := decompileBIFFFormula(pn.rgce, pn.rgcb, 0, 0, false, &links, true); fml != "" {
			wb.DefinedNames = append(wb.DefinedNames, DefinedName{
				Name:    pn.name,
				Formula: fml,
				Scope:   pn.scope,
				Hidden:  pn.hidden,
			})
		}
	}

	if len(sheetsMeta) == 0 {
		return nil, fmt.Errorf("xlsb workbook contains no worksheets")
	}

	// Theme (optional xl/theme/theme1.xml for color resolution)
	var theme [12]uint32
	themePath := ""
	for _, r := range wbRels {
		if strings.HasSuffix(strings.ToLower(r.Type), "/theme") {
			themePath = r.Target
			break
		}
	}
	if themePath == "" {
		themePath = "xl/theme/theme1.xml"
	}
	if tData, err := readZipPart(idx, themePath); err == nil {
		theme = parseXLSXTheme(tData)
	}

	// Shared strings
	var sst []string
	if ssData, err := readZipPart(idx, "xl/sharedStrings.bin"); err == nil {
		walkBIFF12(ssData, func(recID uint32, payload []byte) bool {
			if len(sst) >= MaxSSTEntries {
				return false
			}
			if recID == brtSSTItem && len(payload) >= 5 {
				txt, _ := readBiff12Str(payload, 1)
				sst = append(sst, txt)
			}
			return true
		})
	}

	// Styles (formats, fonts, fills, borders, indexed palette, XFs + AC 2007 localized blocks)
	customFmts := make(map[int]string)
	idxPalette := append([]uint32(nil), ExcelIndexedPalette[:]...)
	type xlsbFont struct {
		name      string
		size      float64
		bold      bool
		italic    bool
		underline bool
		strike    bool
		color     string
	}
	type xlsbBorder struct {
		top, bottom, left, right *BorderSide
	}
	var fonts []xlsbFont
	var fills []string
	var borders []xlsbBorder
	inCellXFs := false
	inIndexed := false
	if styleData, err := readZipPart(idx, "xl/styles.bin"); err == nil {
		walkBIFF12WithAC(styleData, true, func(recID uint32, payload []byte) bool {
			switch recID {
			case brtFmt:
				if len(payload) >= 6 {
					fmtID := int(binary.LittleEndian.Uint16(payload[0:2]))
					code, _ := readBiff12Str(payload, 2)
					customFmts[fmtID] = code
				}
			case brtBeginIndexedColors:
				inIndexed = true
				idxPalette = idxPalette[:0]
			case brtEndIndexedColors:
				inIndexed = false
			case brtIndexedColor:
				if inIndexed && len(payload) >= 4 && len(idxPalette) < 256 {
					idxPalette = append(idxPalette, (uint32(payload[0])<<16)|(uint32(payload[1])<<8)|uint32(payload[2]))
				}
			case brtFont:
				if len(payload) >= 25 && len(fonts) < 65536 {
					ht := float64(binary.LittleEndian.Uint16(payload[0:2])) / 20.0
					fl := binary.LittleEndian.Uint16(payload[2:4])
					wt := binary.LittleEndian.Uint16(payload[4:6])
					uls := payload[8]
					col := parseBIFF12ColorHex(payload[12:20], theme, idxPalette)
					nm, _ := readBiff12Str(payload, 21)
					fonts = append(fonts, xlsbFont{
						name:      nm,
						size:      ht,
						bold:      wt >= 0x2BC,
						italic:    (fl & 0x02) != 0,
						underline: uls != 0,
						strike:    (fl & 0x08) != 0,
						color:     col,
					})
				}
			case brtFill:
				if len(payload) >= 20 && len(fills) < 65536 {
					fls := binary.LittleEndian.Uint32(payload[0:4])
					fg := parseBIFF12ColorHex(payload[4:12], theme, idxPalette)
					bg := parseBIFF12ColorHex(payload[12:20], theme, idxPalette)
					fc := ""
					if fls == 1 {
						fc = fg
					} else if fls >= 2 && fls != 0x28 {
						fc = bg
						if fc == "" {
							fc = fg
						}
					}
					fills = append(fills, fc)
				}
			case brtBorder:
				if len(payload) >= 51 && len(borders) < 65536 {
					parseEdge := func(off int) *BorderSide {
						dg := payload[off]
						if dg == 0 {
							return nil
						}
						return &BorderSide{
							Style: biffBorderStyle(uint32(dg)),
							Color: parseBIFF12ColorHex(payload[off+2:off+10], theme, idxPalette),
						}
					}
					borders = append(borders, xlsbBorder{
						top:    parseEdge(1),
						bottom: parseEdge(11),
						left:   parseEdge(21),
						right:  parseEdge(31),
					})
				}
			case brtBeginCellXFs:
				inCellXFs = true
			case brtEndCellXFs:
				inCellXFs = false
			case brtXF:
				if inCellXFs && len(payload) >= 16 {
					fmtID := int(binary.LittleEndian.Uint16(payload[2:4]))
					fontID := int(binary.LittleEndian.Uint16(payload[4:6]))
					fillID := int(binary.LittleEndian.Uint16(payload[6:8]))
					borderID := int(binary.LittleEndian.Uint16(payload[8:10]))
					rot := int(payload[10])
					if rot > 90 && rot <= 180 {
						rot = -(rot - 90)
					}
					ind := int(payload[11])
					flags := binary.LittleEndian.Uint16(payload[12:14])
					code := customFmts[fmtID]
					if code == "" {
						code = BuiltinNumFmt(fmtID)
					}
					st := Style{
						FontSize: 11,
						NumFmt:   code,
						WrapText: (flags & 0x40) != 0,
						Indent:   ind,
						Rotation: rot,
					}
					hCodes := []string{"", "left", "center", "right", "fill", "justify", "center", "distributed"}
					vCodes := []string{"top", "middle", "bottom", "justify", "distributed"}
					if hc := int(flags & 7); hc < len(hCodes) {
						st.HAlign = hCodes[hc]
					}
					if vc := int((flags >> 3) & 7); vc < len(vCodes) && vc != 2 {
						st.VAlign = vCodes[vc]
					}
					if fontID >= 0 && fontID < len(fonts) {
						f := fonts[fontID]
						st.FontName = f.name
						if f.size > 0 {
							st.FontSize = f.size
						}
						st.Bold = f.bold
						st.Italic = f.italic
						st.Underline = f.underline
						st.Strike = f.strike
						st.FontColor = f.color
					}
					if fillID >= 0 && fillID < len(fills) {
						st.FillColor = fills[fillID]
					}
					if borderID >= 0 && borderID < len(borders) {
						b := borders[borderID]
						st.BorderTop = b.top
						st.BorderBottom = b.bottom
						st.BorderLeft = b.left
						st.BorderRight = b.right
					}
					wb.Styles = append(wb.Styles, st)
				}
			}
			return true
		})
	}
	ensureDefaultStyle(wb)

	cellBudget := MaxExpandedCells
	for i, sm := range sheetsMeta {
		target := ""
		if rel, ok := wbRels[sm.relID]; ok {
			if strings.Contains(strings.ToLower(rel.Type), "chartsheet") {
				wb.addWarning(fmt.Sprintf("Chart sheet %q was skipped", sm.name))
				continue
			}
			target = rel.Target
		}
		if target == "" {
			candidate := fmt.Sprintf("xl/worksheets/sheet%d.bin", i+1)
			if _, ok := idx.files[candidate]; ok {
				target = candidate
			}
		}
		if target == "" {
			continue
		}
		sheetData, serr := readZipPart(idx, path.Clean(target))
		if serr != nil {
			wb.addWarning(fmt.Sprintf("Skipped XLSB sheet %q: %v", sm.name, serr))
			continue
		}
		sh, parsedCells := parseXLSBSheetWithLinks(sheetData, sm, wb, sst, &links, cellBudget)
		cellBudget -= parsedCells
		if cellBudget < 0 {
			cellBudget = 0
		}
		// Sheet comments (.bin) or drawings from rels
		sheetRels := parseRelsPart(idx, path.Clean(target))
		for _, sr := range sheetRels {
			if strings.HasSuffix(strings.ToLower(sr.Type), "/comments") && sr.Target != "" {
				if cData, err := readZipPart(idx, sr.Target); err == nil {
					applyXLSBComments(&sh, cData)
				}
			}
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
	applyConditionalFormatting(wb)
	wb.addWarning("Imported XLSB binary data (formula evaluation, shared/array formulas & styles enabled).")
	return wb, nil
}

type xlsbPendingShared struct {
	row, col int
	anchor   [2]int
}

func parseXLSBSheet(data []byte, meta xlsxSheetEntry, wb *Workbook, sst []string, cellBudget int) (Sheet, int) {
	return parseXLSBSheetWithLinks(data, meta, wb, sst, nil, cellBudget)
}

func parseXLSBSheetWithLinks(data []byte, meta xlsxSheetEntry, wb *Workbook, sst []string, links *biffFormulaLinks, cellBudget int) (Sheet, int) {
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

	rowMap := make(map[int]*Row)
	curRowIdx := 0
	parsedCount := 0
	var lastFormulaPos [2]int
	hasLastFormula := false
	type xlsbRangeFormula struct {
		isArray bool
		r0, r1  int
		c0, c1  int
		rgce    []byte
		rgcb    []byte
	}
	rangeFmlas := make(map[[2]int]xlsbRangeFormula)
	var pendingShared []xlsbPendingShared

	getRow := func(rIdx int) *Row {
		if r, ok := rowMap[rIdx]; ok {
			return r
		}
		r := &Row{Index: rIdx}
		if h, ok := sh.RowHeights[rIdx]; ok {
			r.HeightPx = h
		}
		if sh.HiddenRows[rIdx] {
			r.Hidden = true
		}
		rowMap[rIdx] = r
		return r
	}

	addCell := func(rIdx, cIdx, styleIdx int, c Cell) {
		if parsedCount >= cellBudget || rIdx < 0 || rIdx >= MaxRows || cIdx < 0 || cIdx >= MaxCols {
			return
		}
		if styleIdx < 0 || styleIdx >= len(wb.Styles) {
			styleIdx = 0
		}
		c.Col = cIdx
		c.StyleIdx = styleIdx
		if (c.Type == CellNumber || c.Type == CellDate) && !isFiniteFloat(c.Num) {
			c.Type = CellError
			c.Num = 0
			c.Raw = "#NUM!"
			c.Display = "#NUM!"
			c.DisplayColor = ""
		}
		numFmt := wb.Styles[styleIdx].NumFmt
		if c.Type == CellNumber || c.Type == CellDate {
			if IsDateFormat(numFmt) {
				c.Type = CellDate
			}
			disp, dCol := FormatCellValue(&c, numFmt, wb.Date1904)
			c.Display = disp
			c.DisplayColor = dCol
		}
		if c.Type != CellEmpty || c.StyleIdx > 0 || c.Formula != "" {
			r := getRow(rIdx)
			r.Cells = append(r.Cells, c)
			parsedCount++
			if rIdx+1 > sh.MaxRow {
				sh.MaxRow = rIdx + 1
			}
			if cIdx+1 > sh.MaxCol {
				sh.MaxCol = cIdx + 1
			}
		}
	}

	walkBIFF12(data, func(recID uint32, payload []byte) bool {
		switch recID {
		case brtWsFmtInfo:
			if len(payload) >= 12 {
				defW := binary.LittleEndian.Uint32(payload[0:4])
				twips := binary.LittleEndian.Uint16(payload[6:8])
				flags := binary.LittleEndian.Uint16(payload[8:10])
				if defW != 0xFFFFFFFF && defW > 0 {
					sh.DefaultColWidthPx = ColWidthToPx(float64(defW) / 256.0)
				}
				if twips > 0 && (flags&0x02) == 0 {
					sh.DefaultRowHeightPx = PtToPx(float64(twips) / 20.0)
				}
				if olR := int(payload[10]); olR > 0 && olR <= 7 {
					sh.OutlineLevelRow = olR
				}
				if olC := int(payload[11]); olC > 0 && olC <= 7 {
					sh.OutlineLevelCol = olC
				}
			}
		case brtRowHdr:
			if len(payload) >= 12 {
				rIdx := int(binary.LittleEndian.Uint32(payload[0:4]))
				curRowIdx = rIdx
				htTwips := binary.LittleEndian.Uint16(payload[8:10])
				// MS-XLSB §2.4.745: flags byte (payload[11]) bits 0..2 = iOutLevel, bit 3 (0x08) = collapsed, bit 4 (0x10) = hidden, bit 5 (0x20) = unsynced
				flags := payload[11]
				if (flags&0x20) != 0 && htTwips > 0 {
					sh.RowHeights[rIdx] = PtToPx(float64(htTwips) / 20.0)
				}
				if (flags & 0x10) != 0 {
					sh.HiddenRows[rIdx] = true
				}
				ol := int(flags & 0x07)
				collapsed := (flags & 0x08) != 0
				if ol > 0 || collapsed {
					r := getRow(rIdx)
					r.OutlineLevel = ol
					r.Collapsed = collapsed
				}
			}
		case brtColInfo:
			if len(payload) >= 14 {
				firstCol := int(binary.LittleEndian.Uint32(payload[0:4]))
				lastCol := int(binary.LittleEndian.Uint32(payload[4:8]))
				coldx := binary.LittleEndian.Uint32(payload[8:12])
				hidden := false
				var colOL int
				var colCollapsed bool
				if len(payload) >= 18 {
					colFlags := binary.LittleEndian.Uint16(payload[16:18])
					hidden = (colFlags & 0x01) != 0
					colOL = int((colFlags >> 8) & 0x07)
					colCollapsed = (colFlags & 0x1000) != 0
				}
				if firstCol >= 0 && lastCol >= firstCol && firstCol < MaxCols {
					if lastCol >= MaxCols {
						lastCol = MaxCols - 1
					}
					widthChars := float64(coldx) / 256.0
					sh.Cols = append(sh.Cols, ColDef{
						Start:        firstCol,
						End:          lastCol,
						WidthPx:      ColWidthToPx(widthChars),
						Hidden:       hidden,
						OutlineLevel: colOL,
						Collapsed:    colCollapsed,
					})
				}
			}
		case brtPane:
			// MS-XLSB §2.4.732: BrtPane is 29 bytes: xSplit(8), ySplit(8), rwTop(4), colLeft(4), pnnAct(4), flags(1)
			if len(payload) >= 29 {
				xSplit := math.Float64frombits(binary.LittleEndian.Uint64(payload[0:8]))
				ySplit := math.Float64frombits(binary.LittleEndian.Uint64(payload[8:16]))
				flags := payload[28]
				if (flags&0x01) != 0 && isFiniteFloat(xSplit) && isFiniteFloat(ySplit) {
					cols := int(xSplit)
					rows := int(ySplit)
					if xSplit < 0 || xSplit > float64(MaxCols) {
						cols = 0
					}
					if ySplit < 0 || ySplit > float64(MaxRows) {
						rows = 0
					}
					if cols > 0 || rows > 0 {
						sh.Freeze = &FreezePane{Cols: cols, Rows: rows}
					}
				}
			}
		case brtMergeCell:
			if len(payload) >= 16 {
				r1 := int(binary.LittleEndian.Uint32(payload[0:4]))
				r2 := int(binary.LittleEndian.Uint32(payload[4:8]))
				c1 := int(binary.LittleEndian.Uint32(payload[8:12]))
				c2 := int(binary.LittleEndian.Uint32(payload[12:16]))
				if r2 >= r1 && c2 >= c1 && r2 < MaxRows && c2 < MaxCols {
					sh.Merges = append(sh.Merges, MergeRange{StartRow: r1, StartCol: c1, EndRow: r2, EndCol: c2})
					if r2+1 > sh.MaxRow {
						sh.MaxRow = r2 + 1
					}
					if c2+1 > sh.MaxCol {
						sh.MaxCol = c2 + 1
					}
				}
			}
		case brtCellBlank:
			if len(payload) >= 8 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				if styleIdx > 0 {
					addCell(curRowIdx, col, styleIdx, Cell{Type: CellEmpty})
				}
			}
		case brtCellRk:
			if len(payload) >= 12 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				num := decodeRK(binary.LittleEndian.Uint32(payload[8:12]))
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellNumber, Num: num, Raw: formatGeneralFloat(num)})
			}
		case brtCellReal, brtFmlaNum:
			if len(payload) >= 16 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				num := math.Float64frombits(binary.LittleEndian.Uint64(payload[8:16]))
				var fml string
				if recID == brtFmlaNum {
					lastFormulaPos = [2]int{curRowIdx, col}
					hasLastFormula = true
					fml, pendingShared = parseXLSBFmlaCell(payload, 16, curRowIdx, col, links, pendingShared)
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellNumber, Num: num, Raw: formatGeneralFloat(num), Formula: fml})
			}
		case brtCellBool, brtFmlaBool:
			if len(payload) >= 9 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				b := payload[8] != 0
				disp := "FALSE"
				if b {
					disp = "TRUE"
				}
				var fml string
				if recID == brtFmlaBool {
					lastFormulaPos = [2]int{curRowIdx, col}
					hasLastFormula = true
					fml, pendingShared = parseXLSBFmlaCell(payload, 9, curRowIdx, col, links, pendingShared)
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellBool, Bool: b, Raw: disp, Display: disp, Formula: fml})
			}
		case brtCellError, brtFmlaError:
			if len(payload) >= 9 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				errStr := biffErrorText(payload[8])
				var fml string
				if recID == brtFmlaError {
					lastFormulaPos = [2]int{curRowIdx, col}
					hasLastFormula = true
					fml, pendingShared = parseXLSBFmlaCell(payload, 9, curRowIdx, col, links, pendingShared)
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellError, Raw: errStr, Display: errStr, Formula: fml})
			}
		case brtCellSt, brtFmlaString:
			if len(payload) >= 12 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				txt, nextOff := readBiff12Str(payload, 8)
				var fml string
				cType := CellString
				if recID == brtFmlaString {
					lastFormulaPos = [2]int{curRowIdx, col}
					hasLastFormula = true
					fml, pendingShared = parseXLSBFmlaCell(payload, nextOff, curRowIdx, col, links, pendingShared)
					if txt == "" {
						cType = CellEmpty
					}
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: cType, Raw: txt, Display: txt, Formula: fml})
			}
		case brtCellRString:
			if len(payload) >= 13 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				txt, _ := readBiff12Str(payload, 9)
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellString, Raw: txt, Display: txt})
			}
		case brtShrFmla, brtArrFmla:
			if hasLastFormula && len(payload) >= 24 {
				r0 := int(binary.LittleEndian.Uint32(payload[0:4]))
				r1 := int(binary.LittleEndian.Uint32(payload[4:8]))
				c0 := int(binary.LittleEndian.Uint32(payload[8:12]))
				c1 := int(binary.LittleEndian.Uint32(payload[12:16]))
				off := 16
				if recID == brtArrFmla {
					off = 17
				}
				if off+4 <= len(payload) {
					cce := int(binary.LittleEndian.Uint32(payload[off : off+4]))
					off += 4
					if cce > 0 && off+cce <= len(payload) {
						rgce := append([]byte(nil), payload[off:off+cce]...)
						off += cce
						var rgcb []byte
						if off+4 <= len(payload) {
							cb := int(binary.LittleEndian.Uint32(payload[off : off+4]))
							off += 4
							if cb > 0 && off+cb <= len(payload) {
								rgcb = append([]byte(nil), payload[off:off+cb]...)
							}
						}
						rf := xlsbRangeFormula{
							isArray: recID == brtArrFmla,
							r0:      r0,
							r1:      r1,
							c0:      c0,
							c1:      c1,
							rgce:    rgce,
							rgcb:    rgcb,
						}
						rangeFmlas[lastFormulaPos] = rf
						anchorRow, anchorCol := lastFormulaPos[0], lastFormulaPos[1]
						if rf.isArray {
							anchorRow, anchorCol = r0, c0
						}
						if fml := decompileBIFFFormula(rgce, rgcb, anchorRow, anchorCol, !rf.isArray, links, true); fml != "" {
							if rowPtr, exists := rowMap[lastFormulaPos[0]]; exists {
								for ci := range rowPtr.Cells {
									if rowPtr.Cells[ci].Col == lastFormulaPos[1] {
										rowPtr.Cells[ci].Formula = fml
										if rf.isArray && r0 == lastFormulaPos[0] && c0 == lastFormulaPos[1] {
											rowPtr.Cells[ci].arraySpillRef = ColToLetters(c0) + fmt.Sprintf("%d:%s%d", r0+1, ColToLetters(c1), r1+1)
											sh.hasArrayAnchors = true
										}
										break
									}
								}
							}
						}
					}
				}
			}
		case brtCellIsst:
			if len(payload) >= 12 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				sstIdx := int(binary.LittleEndian.Uint32(payload[8:12]))
				txt := ""
				if sstIdx >= 0 && sstIdx < len(sst) {
					txt = sst[sstIdx]
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellString, Raw: txt, Display: txt})
			}
		}
		return parsedCount < cellBudget
	})

	if len(pendingShared) > 0 && len(rangeFmlas) > 0 {
		sharedBytes := 0
		for _, ps := range pendingShared {
			if sharedBytes >= MaxSharedFormulaBytes {
				break
			}
			rf, ok := rangeFmlas[ps.anchor]
			if !ok {
				continue
			}
			if rf.isArray {
				// Array follower cell: blank stale cached value only when anchor handles spill, keeping cached if formula blank
				continue
			}
			if fml := decompileBIFFFormula(rf.rgce, rf.rgcb, ps.row, ps.col, true, links, true); fml != "" {
				if rowPtr, exists := rowMap[ps.row]; exists {
					for ci := range rowPtr.Cells {
						if rowPtr.Cells[ci].Col == ps.col && rowPtr.Cells[ci].Formula == "" {
							rowPtr.Cells[ci].Formula = fml
							sharedBytes += len(fml)
							break
						}
					}
				}
			}
		}
	}

	for _, r := range rowMap {
		sort.Slice(r.Cells, func(i, j int) bool { return r.Cells[i].Col < r.Cells[j].Col })
		sh.Rows = append(sh.Rows, *r)
	}
	sort.Slice(sh.Rows, func(i, j int) bool { return sh.Rows[i].Index < sh.Rows[j].Index })
	return sh, parsedCount
}

func parseXLSBFmlaCell(payload []byte, offsetAfterVal, row, col int, links *biffFormulaLinks, pending []xlsbPendingShared) (string, []xlsbPendingShared) {
	if offsetAfterVal+6 > len(payload) {
		return "", pending
	}
	cce := int(binary.LittleEndian.Uint32(payload[offsetAfterVal+2 : offsetAfterVal+6]))
	start := offsetAfterVal + 6
	if cce <= 0 || start+cce > len(payload) {
		return "", pending
	}
	rgce := payload[start : start+cce]
	if rgce[0] == 0x01 && len(rgce) >= 9 {
		ar := int(binary.LittleEndian.Uint32(rgce[1:5]))
		ac := int(binary.LittleEndian.Uint32(rgce[5:9]))
		pending = append(pending, xlsbPendingShared{row: row, col: col, anchor: [2]int{ar, ac}})
		return "", pending
	}
	var rgcb []byte
	rgcbOff := start + cce
	if rgcbOff+4 <= len(payload) {
		cb := int(binary.LittleEndian.Uint32(payload[rgcbOff : rgcbOff+4]))
		if cb > 0 && rgcbOff+4+cb <= len(payload) {
			rgcb = payload[rgcbOff+4 : rgcbOff+4+cb]
		}
	}
	return decompileBIFFFormula(rgce, rgcb, row, col, false, links, true), pending
}

func parseXLSBFmlaExpr(payload []byte, offsetAfterVal, row, col int) string {
	if offsetAfterVal+6 > len(payload) {
		return ""
	}
	cce := int(binary.LittleEndian.Uint32(payload[offsetAfterVal+2 : offsetAfterVal+6]))
	start := offsetAfterVal + 6
	if cce <= 0 || start+cce > len(payload) {
		return ""
	}
	rgce := payload[start : start+cce]
	if rgce[0] == 0x01 {
		return ""
	}
	return decompileBIFFFormula(rgce, payload[start+cce:], row, col, false, nil, true)
}

func parseBIFF12ColorHex(b []byte, theme [12]uint32, idxPalette []uint32) string {
	if len(b) < 8 {
		return ""
	}
	kind := b[0] >> 1
	index := int(b[1])
	tint := float64(int16(binary.LittleEndian.Uint16(b[2:4]))) / 32767.0
	switch kind {
	case 1: // Indexed
		if index == 64 || index == 65 || index == 0x7F || index < 0 || index >= len(idxPalette) {
			return ""
		}
		return formatRGB(applyColorTint(idxPalette[index], tint))
	case 2: // RGB (r, g, b, a)
		return formatRGB((uint32(b[4]) << 16) | (uint32(b[5]) << 8) | uint32(b[6]))
	case 3: // Theme
		if index >= 0 && index < len(theme) {
			return formatRGB(applyColorTint(theme[index], tint))
		}
	}
	return ""
}

func applyXLSBComments(sh *Sheet, data []byte) {
	if sh == nil || len(data) == 0 {
		return
	}
	var authors []string
	curAuthorID := -1
	curRow, curCol := -1, -1
	cellIdx := make(map[[2]int]*Cell)
	for ri := range sh.Rows {
		r := &sh.Rows[ri]
		for ci := range r.Cells {
			cellIdx[[2]int{r.Index, r.Cells[ci].Col}] = &r.Cells[ci]
		}
	}
	walkBIFF12(data, func(recID uint32, payload []byte) bool {
		switch recID {
		case brtBeginCommentAuthor:
			nm, _ := readBiff12Str(payload, 0)
			authors = append(authors, nm)
		case brtBeginComment:
			if len(payload) >= 20 {
				curAuthorID = int(binary.LittleEndian.Uint32(payload[0:4]))
				curRow = int(binary.LittleEndian.Uint32(payload[4:8]))
				curCol = int(binary.LittleEndian.Uint32(payload[12:16]))
			}
		case brtCommentText:
			if curRow >= 0 && curCol >= 0 && len(payload) >= 5 {
				txt, _ := readBiff12Str(payload, 1)
				if txt != "" {
					if c, ok := cellIdx[[2]int{curRow, curCol}]; ok {
						auth := ""
						if curAuthorID >= 0 && curAuthorID < len(authors) {
							auth = authors[curAuthorID]
						}
						c.Comment = &Comment{Author: auth, Text: txt}
					}
				}
				curRow, curCol = -1, -1
			}
		}
		return true
	})
}

func walkBIFF12(data []byte, fn func(recID uint32, payload []byte) bool) {
	walkBIFF12WithAC(data, false, fn)
}

func walkBIFF12WithAC(data []byte, allowAC12 bool, fn func(recID uint32, payload []byte) bool) {
	pos := 0
	frtDepth := 0
	acSkipDepth := 0
	var acStack []bool // true = skipping this AC block, false = reading inner Excel 2007 AC block
	for pos < len(data) {
		recID, nID := readBiff12VarUint(data[pos:])
		if nID == 0 {
			break
		}
		pos += nID
		recLen, nLen := readBiff12VLQ(data[pos:])
		if nLen == 0 || pos+nLen+int(recLen) > len(data) {
			break
		}
		pos += nLen
		payload := data[pos : pos+int(recLen)]
		pos += int(recLen)
		switch recID {
		case brtFRTBegin:
			frtDepth++
			continue
		case brtFRTEnd:
			if frtDepth > 0 {
				frtDepth--
			}
			continue
		case brtACBegin:
			readInner := allowAC12 && acSkipDepth == 0 && len(payload) >= 2 && binary.LittleEndian.Uint16(payload[0:2]) == 12
			acStack = append(acStack, !readInner)
			if !readInner {
				acSkipDepth++
			}
			continue
		case brtACEnd:
			if len(acStack) > 0 {
				skipped := acStack[len(acStack)-1]
				acStack = acStack[:len(acStack)-1]
				if skipped && acSkipDepth > 0 {
					acSkipDepth--
				}
			}
			continue
		}
		if frtDepth > 0 || acSkipDepth > 0 {
			continue
		}
		if !fn(recID, payload) {
			break
		}
	}
}

func readBiff12VarUint(b []byte) (uint32, int) {
	if len(b) == 0 {
		return 0, 0
	}
	b0 := b[0]
	if (b0 & 0x80) == 0 {
		return uint32(b0), 1
	}
	if len(b) < 2 {
		return 0, 0
	}
	b1 := b[1]
	return uint32(b0&0x7F) | (uint32(b1&0x7F) << 7), 2
}

func readBiff12VLQ(b []byte) (uint32, int) {
	var val uint32
	for i := 0; i < 4 && i < len(b); i++ {
		val |= uint32(b[i]&0x7F) << (7 * i)
		if (b[i] & 0x80) == 0 {
			return val, i + 1
		}
	}
	return 0, 0
}

func readBiff12Str(b []byte, offset int) (string, int) {
	if offset+4 > len(b) {
		return "", len(b)
	}
	cch := int(binary.LittleEndian.Uint32(b[offset : offset+4]))
	offset += 4
	if cch <= 0 || uint32(cch) == 0xFFFFFFFF || offset+cch*2 > len(b) {
		return "", offset
	}
	u16 := make([]uint16, cch)
	for i := 0; i < cch; i++ {
		u16[i] = binary.LittleEndian.Uint16(b[offset+i*2 : offset+i*2+2])
	}
	return string(utf16.Decode(u16)), offset + cch*2
}

func decodeRK(rk uint32) float64 {
	div100 := (rk & 0x01) != 0
	isInt := (rk & 0x02) != 0
	var val float64
	if isInt {
		val = float64(int32(rk) >> 2)
	} else {
		bits := uint64(rk&0xFFFFFFFC) << 32
		val = math.Float64frombits(bits)
	}
	if div100 {
		val /= 100.0
	}
	return val
}

func biffErrorText(code byte) string {
	switch code {
	case 0x00:
		return "#NULL!"
	case 0x07:
		return "#DIV/0!"
	case 0x0F:
		return "#VALUE!"
	case 0x17:
		return "#REF!"
	case 0x1D:
		return "#NAME?"
	case 0x24:
		return "#NUM!"
	case 0x2A:
		return "#N/A"
	case 0x2B:
		return "#GETTING_DATA"
	default:
		return "#VALUE!"
	}
}
