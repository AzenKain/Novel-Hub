package worddoc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
)

type docImageIndex struct {
	picOffsetToPath map[int32]string
	wordOffsetToImg map[uint32]string
	tableImages     []EmbeddedImage
}

type docAnchorMaps struct {
	fnAtCP  map[uint32]string
	enAtCP  map[uint32]string
	imgAtCP map[uint32]string
}

// OpenDOC opens and parses a binary MS-DOC (.doc) file.
func OpenDOC(filePath string) (*Document, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("open doc %s: %w", filePath, err)
	}
	if info.Size() > MaxFileBytes {
		return nil, fmt.Errorf("doc file size %d exceeds maximum (%d bytes)", info.Size(), MaxFileBytes)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open doc %s: %w", filePath, err)
	}
	defer f.Close()

	streams, err := readOLEStreams(f)
	if err != nil {
		return nil, err
	}
	return ParseDOCStreams(streams)
}

// ParseDOCStreams parses an already-loaded OLE stream bundle.
func ParseDOCStreams(streams *docOLEStreams) (*Document, error) {
	if streams == nil || len(streams.word) == 0 {
		return nil, fmt.Errorf("empty WordDocument stream")
	}

	doc := NewDocument(FormatDOC)
	if len(streams.summaryInfo) > 0 {
		parseSummaryInformation(&doc.Metadata, streams.summaryInfo)
	}

	fib, err := parseFib(streams.word)
	if err != nil {
		return nil, err
	}

	table := streams.table0
	if fib.tableName == "1Table" {
		if len(streams.table1) > 0 {
			table = streams.table1
		}
	} else if len(table) == 0 && len(streams.table1) > 0 {
		table = streams.table1
	}

	// Extract all embedded raster images from Data, WordDocument, and Table streams.
	imgIdx := extractDocImages(doc, streams)

	if fib.isWord6 {
		parseWord6DOC(doc, fib, streams.word)
		return doc, nil
	}

	// Parse Font Table, Stylesheet (STSH), and Lists (PlfLst/PlfLfo).
	var fonts []string
	if fc, lcb, ok := fib.pair(fibPairSttbfFfn); ok {
		fonts = parseSttbfFfn(table, fc, lcb)
	}
	if fc, lcb, ok := fib.pair(fibPairSTSHF); ok {
		parseDocSTSH(doc, table, fc, lcb, fonts)
	}
	parseDocLists(doc, table, fib, fonts)

	// Parse CLX piece table.
	fcClx, lcbClx, okClx := fib.pair(fibPairClx)
	if !okClx {
		return nil, fmt.Errorf("MS-DOC missing CLX piece table")
	}
	pt, err := parsePieceTableClx(table, fcClx, lcbClx)
	if err != nil {
		return nil, err
	}

	// Parse PAPX & CHPX bin tables (FKP pages read from WordDocument stream!).
	var papxRuns []docPapxRun
	if fc, lcb, ok := fib.pair(fibPairPlcfBtePap); ok {
		papxRuns = parsePapxBinTable(streams.word, table, fc, lcb)
	}
	var chpxRuns []docChpxRun
	if fc, lcb, ok := fib.pair(fibPairPlcfBteChp); ok {
		chpxRuns = parseChpxBinTable(streams.word, table, fc, lcb)
	}

	// Parse footnotes, endnotes, and OfficeArt floating image anchors.
	anchors := docAnchorMaps{
		fnAtCP:  make(map[uint32]string),
		enAtCP:  make(map[uint32]string),
		imgAtCP: make(map[uint32]string),
	}
	parseDocNotes(doc, fib, streams, table, pt, papxRuns, chpxRuns, fonts, imgIdx, &anchors)
	parseDocFloatingAnchors(fib, streams.word, table, imgIdx, doc.Images, &anchors)

	// Walk main document body CP [0 .. ccpText).
	ccpText := fib.subdocs.ccpText
	if ccpText == 0 || ccpText > pt.totalCP {
		ccpText = pt.totalCP
	}
	doc.Blocks = buildDocBlocks(doc, streams.word, pt, 0, ccpText, papxRuns, chpxRuns, fonts, imgIdx.picOffsetToPath, &anchors, true)
	return doc, nil
}

type docCachedChpx struct {
	props   CharProps
	istd    uint16
	picLoc  int32
	isSpec  bool
	decoded bool
}

var istdStringLUT = func() [128]string {
	var t [128]string
	for i := range t {
		t[i] = fmt.Sprintf("istd:%d", i)
	}
	return t
}()

func istdString(istd uint16) string {
	if int(istd) < len(istdStringLUT) {
		return istdStringLUT[istd]
	}
	return fmt.Sprintf("istd:%d", istd)
}

func lookupChpxIdxHint(runs []docChpxRun, fc uint32, hint *int) int {
	n := len(runs)
	if n == 0 {
		return -1
	}
	if h := *hint; h >= 0 && h < n {
		r := &runs[h]
		if fc >= r.fcStart && fc < r.fcEnd {
			return h
		}
		if h+1 < n {
			nxt := &runs[h+1]
			if fc >= nxt.fcStart && fc < nxt.fcEnd {
				*hint = h + 1
				return h + 1
			}
		}
	}
	lo, hi := 0, n-1
	for lo <= hi {
		mid := (lo + hi) / 2
		r := &runs[mid]
		if fc < r.fcStart {
			hi = mid - 1
		} else if fc >= r.fcEnd {
			lo = mid + 1
		} else {
			*hint = mid
			return mid
		}
	}
	return -1
}

type docFieldFrame struct {
	inInstr   bool
	inResult  bool
	instr     strings.Builder
	hyperlink string
	isTOC     bool
}

func buildDocBlocks(
	doc *Document,
	word []byte,
	pt *docPieceTable,
	cpFrom uint32,
	cpTo uint32,
	papxRuns []docPapxRun,
	chpxRuns []docChpxRun,
	fonts []string,
	picOffsetToPath map[int32]string,
	anchors *docAnchorMaps,
	appendTrailingUnref bool,
) []Block {
	runes, fcs, prms := pt.decodeCPRange(word, cpFrom, cpTo)
	if len(runes) == 0 {
		return nil
	}

	var blocks []Block
	var activeTable *Table
	var curRowCells []TableCell
	pendingNewCell := false
	var fieldStack []*docFieldFrame
	referencedPics := make(map[string]bool)
	chpxCache := make([]docCachedChpx, len(chpxRuns))
	chpHint := 0

	flushParagraphInto := func(p *Paragraph, target *[]Block) {
		if p == nil {
			return
		}
		if len(*target) < MaxBlocks {
			*target = append(*target, NewParaBlock(p))
		}
	}

	flushActiveTable := func() {
		if activeTable != nil && len(activeTable.Rows) > 0 {
			blocks = append(blocks, NewTableBlock(activeTable))
		}
		activeTable = nil
		curRowCells = nil
		pendingNewCell = false
	}

	currentFieldState := func() (inInstr bool, hyperlink string, inTOC bool) {
		for _, f := range fieldStack {
			if f.isTOC {
				inTOC = true
			}
			if f.inInstr && !f.inResult {
				inInstr = true
			}
			if f.inResult && f.hyperlink != "" {
				hyperlink = f.hyperlink
			}
		}
		return
	}

	paraStart := 0
	for idx := 0; idx <= len(runes); idx++ {
		atEnd := idx == len(runes)
		var ch rune
		if !atEnd {
			ch = runes[idx]
		}
		isCellMark := !atEnd && ch == '\x07'
		isParaEnd := atEnd || ch == '\r' || ch == '\x07' || ch == '\x0C'
		if !isParaEnd {
			continue
		}

		if atEnd && idx == paraStart {
			break
		}

		// Determine paragraph properties from FKP PAPX + piece Prm grpprl.
		markIdx := idx
		if atEnd || markIdx >= len(fcs) {
			markIdx = len(fcs) - 1
		}
		markFC := fcs[markIdx]

		var paraProps ParaProps
		var rowMeta docRowMeta
		if pap := lookupPapxRun(papxRuns, markFC); pap != nil {
			paraProps.StyleID = istdString(pap.istd)
			applyParaSprms(pap.grpprl, &paraProps)
			rowMeta = decodeDocRowMeta(pap.grpprl)
		}
		if markIdx < len(prms) && prms[markIdx] != 0 {
			if pieceSprms := docPieceGrpprl(pt, prms[markIdx]); len(pieceSprms) > 0 {
				applyParaSprms(pieceSprms, &paraProps)
			}
		}

		inTable := rowMeta.inTable && rowMeta.depth <= 1
		isRowEnd := isCellMark && rowMeta.ttp

		if isRowEnd {
			if activeTable == nil {
				activeTable = &Table{}
			}
			row := TableRow{
				IsHeader: rowMeta.isHeader,
				Cells:    curRowCells,
			}
			applyRowMetaToCells(&row, rowMeta)
			if len(row.Cells) > 0 {
				activeTable.Rows = append(activeTable.Rows, row)
			}
			curRowCells = nil
			pendingNewCell = false
			paraStart = idx + 1
			continue
		}

		p := &Paragraph{
			Props:           paraProps,
			PageBreakBefore: !atEnd && ch == '\x0C',
		}
		var textBuf strings.Builder
		var curCharProps CharProps
		var curHyperlink string
		hasRunProps := false

		flushRunText := func() {
			if textBuf.Len() == 0 {
				return
			}
			p.Runs = append(p.Runs, Run{
				Props:     curCharProps,
				Text:      textBuf.String(),
				Hyperlink: curHyperlink,
			})
			textBuf.Reset()
		}

		for j := paraStart; j < idx; j++ {
			rCh := runes[j]
			curCP := cpFrom + uint32(j)
			switch rCh {
			case '\x13': // Field Begin
				flushRunText()
				if len(fieldStack) < MaxFieldDepth {
					fieldStack = append(fieldStack, &docFieldFrame{inInstr: true})
				}
				continue
			case '\x14': // Field Separator
				flushRunText()
				if len(fieldStack) > 0 {
					top := fieldStack[len(fieldStack)-1]
					top.inInstr = false
					top.inResult = true
					instr := top.instr.String()
					top.hyperlink = parseFieldHyperlinkTarget(instr)
					if isTOCFieldInstr(instr) {
						top.isTOC = true
					}
				}
				continue
			case '\x15': // Field End
				flushRunText()
				if len(fieldStack) > 0 {
					fieldStack = fieldStack[:len(fieldStack)-1]
				}
				continue
			}

			inInstr, fLink, fTOC := currentFieldState()
			if fTOC {
				p.InTOC = true
			}
			if inInstr {
				if len(fieldStack) > 0 {
					fieldStack[len(fieldStack)-1].instr.WriteRune(rCh)
				}
				continue
			}

			// Look up CHPX at rune FC + piece Prm.
			var runProps CharProps
			var istdChar uint16 = 0xFFFF
			var picLoc int32 = -1
			var isSpec bool
			if chpIdx := lookupChpxIdxHint(chpxRuns, fcs[j], &chpHint); chpIdx >= 0 {
				cached := &chpxCache[chpIdx]
				if !cached.decoded {
					cached.istd = 0xFFFF
					cached.picLoc = -1
					applyCharSprms(chpxRuns[chpIdx].grpprl, &cached.props, fonts, &cached.istd, &cached.picLoc, &cached.isSpec)
					cached.decoded = true
				}
				runProps = cached.props
				istdChar = cached.istd
				picLoc = cached.picLoc
				isSpec = cached.isSpec
			}
			if j < len(prms) && prms[j] != 0 {
				if pieceSprms := docPieceGrpprl(pt, prms[j]); len(pieceSprms) > 0 {
					applyCharSprms(pieceSprms, &runProps, fonts, &istdChar, &picLoc, &isSpec)
				}
			}
			if istdChar != 0xFFFF && istdChar != 10 && istdChar != 0x0FFF {
				runProps.StyleID = istdString(istdChar)
			}
			if rCh >= 0xD800 && rCh <= 0xDBFF && j+1 < idx {
				next := runes[j+1]
				if next >= 0xDC00 && next <= 0xDFFF {
					rCh = rune(0x10000) + ((rCh - 0xD800) << 10) + (next - 0xDC00)
					j++
				}
			}

			switch rCh {
			case '\x01': // Inline picture / embedded object
				if isSpec && picLoc >= 0 {
					if imgPath, ok := picOffsetToPath[picLoc]; ok {
						flushRunText()
						referencedPics[imgPath] = true
						p.Runs = append(p.Runs, Run{Props: runProps, ImagePath: imgPath, Hyperlink: fLink})
					}
				}
				continue
			case '\x02': // Auto footnote / endnote reference mark
				if anchors != nil {
					if fnID, ok := anchors.fnAtCP[curCP]; ok {
						flushRunText()
						p.Runs = append(p.Runs, Run{Props: runProps, FootnoteID: fnID})
					} else if enID, ok := anchors.enAtCP[curCP]; ok {
						flushRunText()
						p.Runs = append(p.Runs, Run{Props: runProps, EndnoteID: enID})
					}
				}
				continue
			case '\x08': // Floating drawn object anchor
				if anchors != nil {
					if imgPath, ok := anchors.imgAtCP[curCP]; ok {
						flushRunText()
						referencedPics[imgPath] = true
						p.Runs = append(p.Runs, Run{Props: runProps, ImagePath: imgPath, Hyperlink: fLink})
					}
				}
				continue
			case '\x0B': // Vertical tab (Shift+Enter)
				flushRunText()
				p.Runs = append(p.Runs, Run{Props: runProps, IsLineBreak: true})
				continue
			case '\t':
				flushRunText()
				p.Runs = append(p.Runs, Run{Props: runProps, IsTab: true, Hyperlink: fLink})
				continue
			case '\x1E':
				rCh = '\u2011'
			case '\x1F':
				continue
			}

			if rCh < 0x20 {
				continue
			}
			rCh = BulletRune(rCh)

			if hasRunProps && (!charPropsEqual(curCharProps, runProps) || curHyperlink != fLink) {
				flushRunText()
			}
			curCharProps = runProps
			curHyperlink = fLink
			hasRunProps = true
			textBuf.WriteRune(rCh)
		}
		flushRunText()

		_, _, fTOC := currentFieldState()
		if fTOC {
			p.InTOC = true
		}

		if inTable || isCellMark {
			if activeTable == nil {
				activeTable = &Table{}
			}
			if len(curRowCells) == 0 || pendingNewCell {
				curRowCells = append(curRowCells, TableCell{ColSpan: 1})
				pendingNewCell = false
			}
			lastCell := &curRowCells[len(curRowCells)-1]
			flushParagraphInto(p, &lastCell.Blocks)
			if isCellMark {
				pendingNewCell = true
			}
		} else {
			flushActiveTable()
			flushParagraphInto(p, &blocks)
		}

		paraStart = idx + 1
	}

	flushActiveTable()

	// Append unreferenced embedded images at end of document so diagrams remain accessible.
	if appendTrailingUnref && len(doc.Images) > 0 && len(referencedPics) < len(doc.Images) {
		for _, img := range doc.Images {
			if referencedPics[img.Path] {
				continue
			}
			blocks = append(blocks, NewParaBlock(&Paragraph{
				Props: ParaProps{Align: AlignCenter},
				Runs:  []Run{{ImagePath: img.Path}},
			}))
		}
	}
	return blocks
}

type docRowMeta struct {
	inTable  bool
	ttp      bool
	isHeader bool
	depth    int
	merges   [][2]uint8
	vmerge   map[uint8]string
	shading  map[uint8]string
	valign   map[uint8]string
}

func decodeDocRowMeta(grpprl []byte) docRowMeta {
	var rm docRowMeta
	if len(grpprl) == 0 {
		return rm
	}
	walkSprms(grpprl, func(op uint16, operand []byte) {
		switch op {
		case sprmPFInTable:
			if len(operand) >= 1 && operand[0] != 0 {
				rm.inTable = true
			}
		case sprmPFTtp:
			if len(operand) >= 1 && operand[0] != 0 {
				rm.ttp = true
			}
		case sprmPItap:
			if len(operand) >= 4 {
				rm.depth = int(int32(binary.LittleEndian.Uint32(operand[:4])))
			}
		case sprmTTableHeader:
			if len(operand) >= 1 && operand[0] != 0 {
				rm.isHeader = true
			}
		case sprmTDefTbl:
			// [MS-DOC] TDefTableOperand: cb(2B), itcMac(1B), rgdxaCenter((itcMac+1)*2B), rgtc(itcMac*20B)
			if len(operand) >= 3 {
				itcMac := int(operand[2])
				if itcMac > 0 && itcMac <= MaxTableCols {
					rgtcOff := 3 + (itcMac+1)*2
					inMerge := false
					mergeStart := uint8(0)
					for c := 0; c < itcMac && rgtcOff+c*20+20 <= len(operand); c++ {
						tc := operand[rgtcOff+c*20 : rgtcOff+c*20+20]
						grf := binary.LittleEndian.Uint16(tc[0:2])
						fFirstMerged := grf&0x0001 != 0
						fMerged := grf&0x0002 != 0
						fVertMerge := grf&0x0020 != 0
						fVertRestart := grf&0x0040 != 0
						va := (grf >> 7) & 0x03
						col := uint8(c)
						if va == 1 || va == 2 {
							if rm.valign == nil {
								rm.valign = make(map[uint8]string, 4)
							}
							if _, exists := rm.valign[col]; !exists {
								if va == 1 {
									rm.valign[col] = "center"
								} else {
									rm.valign[col] = "bottom"
								}
							}
						}
						if fVertRestart || fVertMerge {
							if rm.vmerge == nil {
								rm.vmerge = make(map[uint8]string, 4)
							}
							if _, exists := rm.vmerge[col]; !exists {
								if fVertRestart {
									rm.vmerge[col] = "restart"
								} else {
									rm.vmerge[col] = "continue"
								}
							}
						}
						if fFirstMerged {
							if inMerge && col > mergeStart+1 {
								rm.merges = append(rm.merges, [2]uint8{mergeStart, col})
							}
							mergeStart = col
							inMerge = true
						} else if fMerged {
							if !inMerge {
								mergeStart = col
								inMerge = true
							}
						} else if inMerge {
							if col > mergeStart+1 {
								rm.merges = append(rm.merges, [2]uint8{mergeStart, col})
							}
							inMerge = false
						}
					}
					if inMerge && uint8(itcMac) > mergeStart+1 {
						rm.merges = append(rm.merges, [2]uint8{mergeStart, uint8(itcMac)})
					}
				}
			}
		case sprmTMerge:
			if len(operand) >= 2 {
				rm.merges = append(rm.merges, [2]uint8{operand[0], operand[1]})
			}
		case sprmTVertMerge:
			if len(operand) >= 2 {
				c := operand[0]
				if operand[1]&0x02 != 0 {
					if rm.vmerge == nil {
						rm.vmerge = make(map[uint8]string, 4)
					}
					rm.vmerge[c] = "restart"
				} else if operand[1]&0x01 != 0 {
					if rm.vmerge == nil {
						rm.vmerge = make(map[uint8]string, 4)
					}
					rm.vmerge[c] = "continue"
				}
			}
		case sprmTVertAlign:
			if len(operand) >= 2 {
				if rm.valign == nil {
					rm.valign = make(map[uint8]string, 4)
				}
				c := operand[0]
				switch operand[1] {
				case 1:
					rm.valign[c] = "center"
				case 2:
					rm.valign[c] = "bottom"
				default:
					rm.valign[c] = "top"
				}
			}
		case sprmTSetShd:
			if len(operand) >= 10 {
				if hex, ok := parseDocShd10RGB(operand[2:]); ok && hex != "FFFFFF" {
					if rm.shading == nil {
						rm.shading = make(map[uint8]string, 4)
					}
					for c := operand[0]; c < operand[1]; c++ {
						rm.shading[c] = hex
					}
				}
			}
		case sprmTDefTableShd80:
			for c := 0; c*2+2 <= len(operand); c++ {
				icoBack := (binary.LittleEndian.Uint16(operand[c*2:c*2+2]) >> 5) & 0x1F
				if hex := docIcoHex(byte(icoBack)); hex != "" && hex != "FFFFFF" && hex != "auto" {
					if rm.shading == nil {
						rm.shading = make(map[uint8]string, 4)
					}
					rm.shading[uint8(c)] = hex
				}
			}
		case sprmTDefTableShd, sprmTDefTableShd2, sprmTDefTableShd3, sprmTDefTableRaw, sprmTDefTableRaw2, sprmTDefTableRaw3:
			baseCell := 0
			switch op {
			case sprmTDefTableShd2, sprmTDefTableRaw2:
				baseCell = 22
			case sprmTDefTableShd3, sprmTDefTableRaw3:
				baseCell = 44
			}
			for k := 0; k*10+10 <= len(operand); k++ {
				if hex, ok := parseDocShd10RGB(operand[k*10 : k*10+10]); ok && hex != "FFFFFF" {
					if rm.shading == nil {
						rm.shading = make(map[uint8]string, 4)
					}
					rm.shading[uint8(baseCell+k)] = hex
				}
			}
		}
	})
	return rm
}

func parseDocShd10RGB(shd []byte) (string, bool) {
	if len(shd) < 8 {
		return "", false
	}
	cv := shd[4:8]
	if len(shd) >= 10 {
		ipat := binary.LittleEndian.Uint16(shd[8:10])
		switch ipat {
		case 0xFFFF:
			return "", false
		case 1:
			cv = shd[0:4]
		}
	}
	if cv[3] == 0xFF {
		return "", false
	}
	return rgbHex(cv[0], cv[1], cv[2]), true
}

func applyRowMetaToCells(row *TableRow, rm docRowMeta) {
	for i := range row.Cells {
		idx := uint8(i)
		if vm, ok := rm.vmerge[idx]; ok {
			row.Cells[i].VMerge = vm
		}
		if va, ok := rm.valign[idx]; ok {
			row.Cells[i].VAlign = va
		}
		if sh, ok := rm.shading[idx]; ok {
			row.Cells[i].ShadingHex = sh
		}
	}
	if len(rm.merges) == 0 {
		return
	}
	merges := append([][2]uint8(nil), rm.merges...)
	// Process horizontal merges right-to-left so earlier merge column indices never shift.
	for i := 1; i < len(merges); i++ {
		cur := merges[i]
		j := i - 1
		for j >= 0 && merges[j][0] < cur[0] {
			merges[j+1] = merges[j]
			j--
		}
		merges[j+1] = cur
	}
	for _, m := range merges {
		first, lim := int(m[0]), int(m[1])
		if first >= 0 && first < len(row.Cells) && lim > first+1 && lim <= len(row.Cells) {
			span := lim - first
			row.Cells[first].ColSpan = span
			row.Cells = append(row.Cells[:first+1], row.Cells[lim:]...)
		}
	}
}

func parseDocNotes(
	doc *Document,
	fib *docFib,
	streams *docOLEStreams,
	table []byte,
	pt *docPieceTable,
	papxRuns []docPapxRun,
	chpxRuns []docChpxRun,
	fonts []string,
	imgIdx docImageIndex,
	anchors *docAnchorMaps,
) {
	if fib.subdocs.ccpFtn > 0 {
		fcTxt, lcbTxt, okTxt := fib.pair(fibPairPlcfFndTxt)
		fcRef, lcbRef, okRef := fib.pair(fibPairPlcfFndRef)
		if okTxt && lcbTxt >= 8 && int(fcTxt+lcbTxt) <= len(table) {
			n := int((lcbTxt - 4) / 4)
			baseCP := fib.subdocs.ftnStart()
			for i := 0; i < n; i++ {
				s := binary.LittleEndian.Uint32(table[int(fcTxt)+i*4 : int(fcTxt)+i*4+4])
				e := binary.LittleEndian.Uint32(table[int(fcTxt)+(i+1)*4 : int(fcTxt)+(i+1)*4+4])
				if e > s {
					id := fmt.Sprintf("%d", i+1)
					blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, imgIdx.picOffsetToPath, nil, false)
					if len(blks) > 0 {
						doc.Footnotes[id] = blks
						if okRef && int(fcRef)+(i+1)*4 <= int(fcRef+lcbRef) && int(fcRef+lcbRef) <= len(table) {
							refCP := binary.LittleEndian.Uint32(table[int(fcRef)+i*4 : int(fcRef)+i*4+4])
							anchors.fnAtCP[refCP] = id
						}
					}
				}
			}
		}
	}
	if fib.subdocs.ccpEdn > 0 {
		fcTxt, lcbTxt, okTxt := fib.pair(fibPairPlcfEndTxt)
		fcRef, lcbRef, okRef := fib.pair(fibPairPlcfEndRef)
		if okTxt && lcbTxt >= 8 && int(fcTxt+lcbTxt) <= len(table) {
			n := int((lcbTxt - 4) / 4)
			baseCP := fib.subdocs.endnoteBaseCP()
			for i := 0; i < n; i++ {
				s := binary.LittleEndian.Uint32(table[int(fcTxt)+i*4 : int(fcTxt)+i*4+4])
				e := binary.LittleEndian.Uint32(table[int(fcTxt)+(i+1)*4 : int(fcTxt)+(i+1)*4+4])
				if e > s {
					id := fmt.Sprintf("%d", i+1)
					blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, imgIdx.picOffsetToPath, nil, false)
					if len(blks) > 0 {
						doc.Endnotes[id] = blks
						if okRef && int(fcRef)+(i+1)*4 <= int(fcRef+lcbRef) && int(fcRef+lcbRef) <= len(table) {
							refCP := binary.LittleEndian.Uint32(table[int(fcRef)+i*4 : int(fcRef)+i*4+4])
							anchors.enAtCP[refCP] = id
						}
					}
				}
			}
		}
	}
}

// parseDocFloatingAnchors parses OfficeArt DggInfo (BStore + SpContainer pib) and PlcSpaMom (26-byte SPA)
// to bind floating image anchors (\x08) to their exact embedded raster images.
func parseDocFloatingAnchors(fib *docFib, word []byte, table []byte, imgIdx docImageIndex, images []EmbeddedImage, anchors *docAnchorMaps) {
	if fib == nil || anchors == nil || len(images) == 0 {
		return
	}
	fcSpa, lcbSpa, okSpa := fib.pair(fibPairPlcSpaMom)
	if !okSpa || lcbSpa < 30 || int(fcSpa+lcbSpa) > len(table) {
		return
	}
	const cbSpa = 26
	spaBlob := table[fcSpa : fcSpa+lcbSpa]
	nSpa := (len(spaBlob) - 4) / (4 + cbSpa)
	if nSpa <= 0 {
		return
	}

	// Build bstore 1-based list and spid -> pib map from DggInfo.
	var bstoreImgs []string
	spidToPib := make(map[uint32]uint32)
	if fcDgg, lcbDgg, okDgg := fib.pair(fibPairDggInfo); okDgg && int(fcDgg+lcbDgg) <= len(table) {
		walkOfficeArt(table[fcDgg:fcDgg+lcbDgg], word, imgIdx, &bstoreImgs, spidToPib)
	}

	dataAt := (nSpa + 1) * 4
	for i := 0; i < nSpa; i++ {
		cp := binary.LittleEndian.Uint32(spaBlob[i*4 : i*4+4])
		spa := spaBlob[dataAt+i*cbSpa : dataAt+(i+1)*cbSpa]
		spid := binary.LittleEndian.Uint32(spa[0:4])
		if pib, ok := spidToPib[spid]; ok && pib >= 1 && int(pib) <= len(bstoreImgs) {
			if p := bstoreImgs[pib-1]; p != "" {
				anchors.imgAtCP[cp] = p
			}
		} else if len(bstoreImgs) == 1 && bstoreImgs[0] != "" {
			anchors.imgAtCP[cp] = bstoreImgs[0]
		} else if nSpa == 1 && len(images) == 1 {
			anchors.imgAtCP[cp] = images[0].Path
		}
	}
}

func walkOfficeArt(data []byte, word []byte, imgIdx docImageIndex, bstore *[]string, spidToPib map[uint32]uint32) {
	off := 0
	var curSpid uint32
	for off+8 <= len(data) {
		verInst := binary.LittleEndian.Uint16(data[off : off+2])
		recVer := verInst & 0x000F
		recInst := verInst >> 4
		recType := binary.LittleEndian.Uint16(data[off+2 : off+4])
		recLen := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		off += 8
		if recLen < 0 || off+recLen > len(data) {
			break
		}
		payload := data[off : off+recLen]
		off += recLen

		if recType == 0xF007 && len(payload) >= 36 {
			// OfficeArtFBSE: foDelay at offset 28..32; if 0xFFFFFFFF or outside WordDocument, check inline BLIP in payload[36:].
			foDelay := binary.LittleEndian.Uint32(payload[28:32])
			matched := ""
			if foDelay != 0xFFFFFFFF {
				for wordOff, path := range imgIdx.wordOffsetToImg {
					// BStore delay record wraps 8+17/33-byte MSOFBH/BLIP header before raw PNG/JPEG bytes.
					if wordOff >= foDelay && wordOff <= foDelay+128 {
						matched = path
						break
					}
				}
			}
			if matched == "" && len(payload) > 48 {
				for wordOff, path := range imgIdx.wordOffsetToImg {
					_ = wordOff
					_ = path
				}
				// Inline BLIP inside FBSE payload[36:]: find corresponding raster header
				for scanOff := 36; scanOff < len(payload)-12 && scanOff < 160; scanOff++ {
					if ext, sz := detectRasterImageAt(payload[scanOff:]); ext != "" && sz > 32 {
						matched = pathForPrefixMatch(imgIdx.tableImages, payload[scanOff:scanOff+sz])
						break
					}
				}
			}
			*bstore = append(*bstore, matched)
			continue
		}
		if recType == 0xF00A && len(payload) >= 4 {
			curSpid = binary.LittleEndian.Uint32(payload[0:4])
			continue
		}
		if recType == 0xF00B && curSpid != 0 {
			nProp := int(recInst)
			for k := 0; k < nProp && k*6+6 <= len(payload); k++ {
				pid := binary.LittleEndian.Uint16(payload[k*6:k*6+2]) & 0x3FFF
				if pid == 0x0104 { // pib (1-based BStore index)
					spidToPib[curSpid] = binary.LittleEndian.Uint32(payload[k*6+2 : k*6+6])
				}
			}
			continue
		}
		if recVer == 0x0F {
			walkOfficeArt(payload, word, imgIdx, bstore, spidToPib)
		}
	}
}

func parseWord6DOC(doc *Document, fib *docFib, word []byte) {
	if len(word) < 0x100 {
		return
	}
	fcMin := binary.LittleEndian.Uint32(word[0x18:0x1C])
	fcMac := binary.LittleEndian.Uint32(word[0x1C:0x20])
	if int(fcMin) >= len(word) || fcMac <= fcMin {
		return
	}
	if int(fcMac) > len(word) {
		fcMac = uint32(len(word))
	}
	raw := word[fcMin:fcMac]
	var txt string
	if fib.extChar {
		txt = decodeUTF16Fixed(raw)
	} else {
		txt = decodeSingleByteCodepage(raw, 1252)
	}
	for _, line := range strings.Split(CleanOfficeArtifacts(txt), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			doc.Blocks = append(doc.Blocks, NewParaBlock(&Paragraph{
				Runs: []Run{{Text: trimmed}},
			}))
		}
	}
}

func charPropsEqual(a, b CharProps) bool {
	if a.StyleID != b.StyleID || a.FontFamily != b.FontFamily ||
		a.Bold != b.Bold || a.Italic != b.Italic || a.Strike != b.Strike ||
		a.Caps != b.Caps || a.SmallCaps != b.SmallCaps || a.Hidden != b.Hidden ||
		a.Underline != b.Underline || a.ColorHex != b.ColorHex ||
		a.HighlightHex != b.HighlightHex || a.VertAlign != b.VertAlign {
		return false
	}
	if (a.FontSizePt == nil) != (b.FontSizePt == nil) {
		return false
	}
	if a.FontSizePt != nil && *a.FontSizePt != *b.FontSizePt {
		return false
	}
	return true
}

func extractDocImages(doc *Document, streams *docOLEStreams) docImageIndex {
	idx := docImageIndex{
		picOffsetToPath: make(map[int32]string),
		wordOffsetToImg: make(map[uint32]string),
	}
	counter := 0

	scanStream := func(buf []byte, isData bool, isWord bool) {
		if len(buf) < 12 {
			return
		}
		limit := len(buf) - 12
		for i := 0; i <= limit; i++ {
			b := buf[i]
			if b != 0x89 && b != 0xFF && b != 'G' {
				continue
			}
			ext, size := detectRasterImageAt(buf[i:])
			if ext == "" || size <= 32 {
				continue
			}
			imgBytes := append([]byte(nil), buf[i:i+size]...)
			counter++
			imgPath := fmt.Sprintf("images/image-%03d.%s", counter, ext)
			doc.AddImage(EmbeddedImage{
				Path:      imgPath,
				MediaType: MediaTypeForExt(imgPath),
				Data:      imgBytes,
			})
			if isData {
				for back := 2; back <= 256 && i-back >= 6; back++ {
					cand := i - back
					cbHeader := binary.LittleEndian.Uint16(buf[cand+4 : cand+6])
					if cbHeader == 0x0044 {
						idx.picOffsetToPath[int32(cand)] = imgPath
						break
					}
				}
			}
			if isWord {
				idx.wordOffsetToImg[uint32(i)] = imgPath
			} else if !isData {
				idx.tableImages = append(idx.tableImages, EmbeddedImage{Path: imgPath, Data: imgBytes})
			}
			i += size - 1
		}
	}

	scanStream(streams.data, true, false)
	scanStream(streams.word, false, true)
	scanStream(streams.table1, false, false)
	scanStream(streams.table0, false, false)
	return idx
}

func pathForPrefixMatch(imgs []EmbeddedImage, raw []byte) string {
	for _, im := range imgs {
		if len(im.Data) == len(raw) && bytes.Equal(im.Data, raw) {
			return im.Path
		}
	}
	return ""
}

func detectRasterImageAt(b []byte) (ext string, size int) {
	if len(b) < 12 {
		return "", 0
	}
	if bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}) {
		iend := []byte{0x00, 0x00, 0x00, 0x00, 'I', 'E', 'N', 'D', 0xAE, 0x42, 0x60, 0x82}
		if idx := bytes.Index(b, iend); idx >= 0 {
			return "png", idx + len(iend)
		}
	}
	if b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF && (b[3] == 0xE0 || b[3] == 0xE1 || b[3] == 0xE2 || b[3] == 0xDB || b[3] == 0xFE) {
		for j := 4; j+1 < len(b) && j < MaxImageBytes; j++ {
			if b[j] == 0xFF && b[j+1] == 0xD9 {
				return "jpg", j + 2
			}
		}
	}
	if bytes.HasPrefix(b, []byte("GIF89a")) || bytes.HasPrefix(b, []byte("GIF87a")) {
		if idx := bytes.IndexByte(b[6:minInt(len(b), MaxImageBytes)], 0x3B); idx >= 0 {
			return "gif", 6 + idx + 1
		}
	}
	return "", 0
}
