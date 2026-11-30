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
	brtRowHdr       = 0x0000
	brtCellBlank    = 0x0001
	brtCellRk       = 0x0002
	brtCellError    = 0x0003
	brtCellBool     = 0x0004
	brtCellReal     = 0x0005
	brtCellSt       = 0x0006
	brtCellIsst     = 0x0007
	brtFmlaString   = 0x0008
	brtFmlaNum      = 0x0009
	brtFmlaBool     = 0x000A
	brtFmlaError    = 0x000B
	brtSSTItem      = 0x0013
	brtFRTBegin     = 0x0023
	brtFRTEnd       = 0x0024
	brtACBegin      = 0x0025
	brtACEnd        = 0x0026
	brtFmt          = 0x002C
	brtXF           = 0x002F
	brtColInfo      = 0x003C
	brtPane         = 0x0097
	brtWbProp       = 0x0099
	brtBundleSh     = 0x009C
	brtBookView     = 0x009E
	brtMergeCell    = 0x00B0
	brtBeginCellXFs = 0x0269
	brtEndCellXFs   = 0x026A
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

	var sheetsMeta []xlsxSheetEntry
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
		}
		return true
	})

	if len(sheetsMeta) == 0 {
		return nil, fmt.Errorf("xlsb workbook contains no worksheets")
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

	// Styles (formats + XFs)
	customFmts := make(map[int]string)
	inCellXFs := false
	if styleData, err := readZipPart(idx, "xl/styles.bin"); err == nil {
		walkBIFF12(styleData, func(recID uint32, payload []byte) bool {
			switch recID {
			case brtFmt:
				if len(payload) >= 6 {
					fmtID := int(binary.LittleEndian.Uint16(payload[0:2]))
					code, _ := readBiff12Str(payload, 2)
					customFmts[fmtID] = code
				}
			case brtBeginCellXFs:
				inCellXFs = true
			case brtEndCellXFs:
				inCellXFs = false
			case brtXF:
				if inCellXFs && len(payload) >= 4 {
					fmtID := int(binary.LittleEndian.Uint16(payload[2:4]))
					code := customFmts[fmtID]
					if code == "" {
						code = BuiltinNumFmt(fmtID)
					}
					wb.Styles = append(wb.Styles, Style{FontSize: 11, NumFmt: code})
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
		sh, parsedCells := parseXLSBSheet(sheetData, sm, wb, sst, cellBudget)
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
	wb.addWarning("Imported XLSB binary data (cached formula results & number formats preserved).")
	return wb, nil
}

func parseXLSBSheet(data []byte, meta xlsxSheetEntry, wb *Workbook, sst []string, cellBudget int) (Sheet, int) {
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
		if c.Type != CellEmpty || c.StyleIdx > 0 {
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
		case brtRowHdr:
			if len(payload) >= 12 {
				rIdx := int(binary.LittleEndian.Uint32(payload[0:4]))
				curRowIdx = rIdx
				htTwips := binary.LittleEndian.Uint16(payload[8:10])
				// MS-XLSB §2.4.745: flags byte (payload[11]) bits 0..2 = iOutLevel, bit 4 (0x10) = fDyZero (hidden), bit 5 (0x20) = fUnsynced
				flags := payload[11]
				if (flags&0x20) != 0 && htTwips > 0 {
					sh.RowHeights[rIdx] = PtToPx(float64(htTwips) / 20.0)
				}
				if (flags & 0x10) != 0 {
					sh.HiddenRows[rIdx] = true
				}
			}
		case brtColInfo:
			if len(payload) >= 14 {
				firstCol := int(binary.LittleEndian.Uint32(payload[0:4]))
				lastCol := int(binary.LittleEndian.Uint32(payload[4:8]))
				coldx := binary.LittleEndian.Uint32(payload[8:12])
				hidden := false
				if len(payload) >= 18 {
					colFlags := binary.LittleEndian.Uint16(payload[16:18])
					hidden = (colFlags & 0x01) != 0
				}
				if firstCol >= 0 && lastCol >= firstCol && firstCol < MaxCols {
					if lastCol >= MaxCols {
						lastCol = MaxCols - 1
					}
					widthChars := float64(coldx) / 256.0
					sh.Cols = append(sh.Cols, ColDef{
						Start:   firstCol,
						End:     lastCol,
						WidthPx: ColWidthToPx(widthChars),
						Hidden:  hidden,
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
					fml = parseXLSBFmlaExpr(payload, 16, curRowIdx, col)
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
					fml = parseXLSBFmlaExpr(payload, 9, curRowIdx, col)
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
					fml = parseXLSBFmlaExpr(payload, 9, curRowIdx, col)
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellError, Raw: errStr, Display: errStr, Formula: fml})
			}
		case brtCellSt, brtFmlaString:
			if len(payload) >= 12 {
				col := int(binary.LittleEndian.Uint32(payload[0:4]))
				styleIdx := int(binary.LittleEndian.Uint32(payload[4:8]) & 0xFFFFFF)
				txt, nextOff := readBiff12Str(payload, 8)
				var fml string
				if recID == brtFmlaString {
					fml = parseXLSBFmlaExpr(payload, nextOff, curRowIdx, col)
				}
				addCell(curRowIdx, col, styleIdx, Cell{Type: CellString, Raw: txt, Display: txt, Formula: fml})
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

	for _, r := range rowMap {
		sort.Slice(r.Cells, func(i, j int) bool { return r.Cells[i].Col < r.Cells[j].Col })
		sh.Rows = append(sh.Rows, *r)
	}
	sort.Slice(sh.Rows, func(i, j int) bool { return sh.Rows[i].Index < sh.Rows[j].Index })
	return sh, parsedCount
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

func walkBIFF12(data []byte, fn func(recID uint32, payload []byte) bool) {
	pos := 0
	frtDepth := 0
	acDepth := 0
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
			acDepth++
			continue
		case brtACEnd:
			if acDepth > 0 {
				acDepth--
			}
			continue
		}
		if frtDepth > 0 || acDepth > 0 {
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
