package worddoc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
)

type docAnchorMaps struct {
	fnAtCP map[uint32]string
	enAtCP map[uint32]string
	cmAtCP map[uint32]string
	tbAtCP map[uint32]string
	imgAtCP map[uint32]string
}

// OpenDOC opens and parses a binary MS-DOC (.doc) file.
func OpenDOC(filePath string) (*Document, error) {
	return OpenDOCWithPassword(filePath, "")
}

// OpenDOCWithPassword opens and parses a binary MS-DOC (.doc) file,
// decrypting XOR-obfuscated or RC4/CryptoAPI encrypted streams using password.
func OpenDOCWithPassword(filePath string, password string) (*Document, error) {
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
	return ParseDOCStreamsWithPassword(streams, password)
}

// ParseDOCStreams parses an already-loaded OLE stream bundle.
func ParseDOCStreams(streams *docOLEStreams) (*Document, error) {
	return ParseDOCStreamsWithPassword(streams, "")
}

// ParseDOCStreamsWithPassword parses an already-loaded OLE stream bundle using password when encrypted.
func ParseDOCStreamsWithPassword(streams *docOLEStreams, password string) (*Document, error) {
	if streams == nil || len(streams.word) == 0 {
		return nil, fmt.Errorf("empty WordDocument stream")
	}

	doc := NewDocument(FormatDOC)
	if len(streams.summaryInfo) > 0 {
		parseSummaryInformation(&doc.Metadata, streams.summaryInfo)
	}

	fib, err := parseFibMode(streams.word, false)
	if err != nil {
		return nil, err
	}
	if fib.encrypted {
		streams, err = decryptDocStreams(streams, fib, password)
		if err != nil {
			return nil, err
		}
		fib, err = parseFibMode(streams.word, true)
		if err != nil {
			return nil, err
		}
	}

	table := streams.table0
	if fib.tableName == "1Table" {
		if len(streams.table1) > 0 {
			table = streams.table1
		}
	} else if len(table) == 0 && len(streams.table1) > 0 {
		table = streams.table1
	}

	if fib.isWord6 {
		if err := parseWord6DOC(doc, fib, streams.word); err != nil {
			return nil, err
		}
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

	// Structured OfficeArt store & media resolver (separating main vs header/deleted shapes).
	var oa oaContent
	if fcDgg, lcbDgg, okDgg := fib.pair(fibPairDggInfo); okDgg && uint64(fcDgg)+uint64(lcbDgg) <= uint64(len(table)) {
		oa = parseOAContent(table[fcDgg : fcDgg+lcbDgg])
	}
	media := newDocMediaStore(doc, streams, oa.bstore)

	// Parse footnotes, endnotes, comments, headers/footers, textboxes, and OfficeArt floating anchors.
	anchors := docAnchorMaps{
		fnAtCP:  make(map[uint32]string),
		enAtCP:  make(map[uint32]string),
		cmAtCP:  make(map[uint32]string),
		tbAtCP:  make(map[uint32]string),
		imgAtCP: make(map[uint32]string),
	}
	parseDocNotes(doc, fib, streams, table, pt, papxRuns, chpxRuns, fonts, media, &anchors)
	parseDocComments(doc, fib, streams, table, pt, papxRuns, chpxRuns, fonts, media, &anchors)
	parseDocHeadersFooters(doc, fib, streams, table, pt, papxRuns, chpxRuns, fonts, media)
	spidToTB := parseDocTextBoxes(doc, fib, streams, table, pt, papxRuns, chpxRuns, fonts, media)
	parseDocFloatingAnchors(fib, table, media, oa, spidToTB, &anchors)

	// Walk main document body CP [0 .. ccpText).
	ccpText := fib.subdocs.ccpText
	if ccpText == 0 || ccpText > pt.totalCP {
		ccpText = pt.totalCP
	}
	doc.Blocks = buildDocBlocks(doc, streams.word, pt, 0, ccpText, papxRuns, chpxRuns, fonts, media, &anchors)
	return doc, nil
}

type docCachedChpx struct {
	props     CharProps
	istd      uint16
	picLoc    int32
	isSpec    bool
	isDeleted bool
	symRune   rune
	decoded   bool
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
	media *docMediaStore,
	anchors *docAnchorMaps,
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

	currentFieldState := func() (instrTarget *docFieldFrame, hyperlink string, inTOC bool) {
		for _, f := range fieldStack {
			if f.isTOC {
				inTOC = true
			}
			if f.inInstr && !f.inResult {
				instrTarget = f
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
				mergeDocRowMetaFromGrpprl(&rowMeta, pieceSprms)
			}
		}

		inTable := rowMeta.inTable && rowMeta.depth <= 1
		isRowEnd := isCellMark && rowMeta.ttp

		if isRowEnd {
			if activeTable == nil {
				activeTable = &Table{}
			}
			if rowMeta.align != AlignUnset && activeTable.Align == AlignUnset {
				activeTable.Align = rowMeta.align
			}
			if rowMeta.indentPt != nil && activeTable.IndentPt == 0 {
				activeTable.IndentPt = *rowMeta.indentPt
			}
			if rowMeta.borders != nil && activeTable.Borders == nil {
				activeTable.Borders = rowMeta.borders
			}
			if len(rowMeta.colWidths) > len(activeTable.ColWidthsPt) {
				activeTable.ColWidthsPt = rowMeta.colWidths
			}
			row := TableRow{
				IsHeader:   rowMeta.isHeader,
				CantSplit:  rowMeta.cantSplit,
				HeightPt:   rowMeta.heightPt,
				HeightRule: rowMeta.heightRule,
				Cells:      curRowCells,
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

			instrTarget, fLink, fTOC := currentFieldState()
			if fTOC {
				p.InTOC = true
			}
			if instrTarget != nil {
				// Only record instruction runes into the currently active instruction frame
				// (so nested inner results don't overwrite the inner frame's already-closed instr).
				if len(fieldStack) > 0 && fieldStack[len(fieldStack)-1] == instrTarget {
					instrTarget.instr.WriteRune(rCh)
				} else {
					instrTarget.instr.WriteRune(rCh)
				}
				continue
			}

			// Look up CHPX at rune FC + piece Prm.
			var runProps CharProps
			var istdChar uint16 = 0xFFFF
			var picLoc int32 = -1
			var isSpec bool
			var isDeleted bool
			var symRune rune
			if chpIdx := lookupChpxIdxHint(chpxRuns, fcs[j], &chpHint); chpIdx >= 0 {
				cached := &chpxCache[chpIdx]
				if !cached.decoded {
					cached.istd = 0xFFFF
					cached.picLoc = -1
					applyCharSprmsWithDeleted(chpxRuns[chpIdx].grpprl, &cached.props, fonts, &cached.istd, &cached.picLoc, &cached.isSpec, &cached.isDeleted, &cached.symRune)
					cached.decoded = true
				}
				runProps = cached.props
				istdChar = cached.istd
				picLoc = cached.picLoc
				isSpec = cached.isSpec
				isDeleted = cached.isDeleted
				symRune = cached.symRune
			}
			if j < len(prms) && prms[j] != 0 {
				if pieceSprms := docPieceGrpprl(pt, prms[j]); len(pieceSprms) > 0 {
					applyCharSprmsWithDeleted(pieceSprms, &runProps, fonts, &istdChar, &picLoc, &isSpec, &isDeleted, &symRune)
				}
			}
			if isDeleted {
				continue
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
				if isSpec && picLoc >= 0 && media != nil {
					if imgPath := media.ResolveInline(uint32(picLoc)); imgPath != "" {
						flushRunText()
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
			case '\x05': // Comment annotation reference mark
				if anchors != nil {
					if cmID, ok := anchors.cmAtCP[curCP]; ok {
						flushRunText()
						p.Runs = append(p.Runs, Run{Props: runProps, CommentID: cmID})
					}
				}
				continue
			case '\x08': // Floating drawn object anchor
				if anchors != nil {
					if tbID, ok := anchors.tbAtCP[curCP]; ok {
						flushRunText()
						p.Runs = append(p.Runs, Run{Props: runProps, TextBoxID: tbID})
					} else if imgPath, ok := anchors.imgAtCP[curCP]; ok {
						flushRunText()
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
			if rCh == '(' && symRune != 0 {
				rCh = symRune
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

		if inTable || (isCellMark && rowMeta.depth <= 1) {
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
	return blocks
}

type docRowMeta struct {
	inTable    bool
	ttp        bool
	isHeader   bool
	cantSplit  bool
	depth      int
	align      Align
	indentPt   *float64
	heightPt   float64
	heightRule string
	borders    *BorderBox
	colWidths  []float64
	merges     [][2]uint8
	vmerge     map[uint8]string
	shading    map[uint8]string
	valign     map[uint8]string
	widths     map[uint8]float64
	widthPcts  map[uint8]float64
}

func mergeDocRowMetaFromGrpprl(rm *docRowMeta, grpprl []byte) {
	if rm == nil || len(grpprl) == 0 {
		return
	}
	part := decodeDocRowMeta(grpprl)
	if part.inTable {
		rm.inTable = true
	}
	if part.ttp {
		rm.ttp = true
	}
	if part.depth > 0 {
		rm.depth = part.depth
	}
	if part.isHeader {
		rm.isHeader = true
	}
	if part.cantSplit {
		rm.cantSplit = true
	}
	if part.align != AlignUnset {
		rm.align = part.align
	}
	if part.indentPt != nil {
		v := *part.indentPt
		rm.indentPt = &v
	}
	if part.heightPt > 0 {
		rm.heightPt = part.heightPt
		rm.heightRule = part.heightRule
	}
	if part.borders != nil {
		rm.borders = part.borders
	}
	if len(part.colWidths) > 0 {
		rm.colWidths = part.colWidths
	}
}

func decodeDocRowMeta(grpprl []byte) docRowMeta {
	var rm docRowMeta
	if len(grpprl) == 0 {
		return rm
	}
	var dxaLeft *int16
	var gapHalf int16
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
		case sprmTCantSplit, sprmTCantSplit90:
			if len(operand) >= 1 && operand[0] != 0 {
				rm.cantSplit = true
			}
		case sprmTJc, sprmTJc90:
			if len(operand) >= 2 {
				switch binary.LittleEndian.Uint16(operand[:2]) {
				case 1:
					rm.align = AlignCenter
				case 2:
					rm.align = AlignRight
				default:
					rm.align = AlignLeft
				}
			}
		case sprmTDxaLeft:
			if len(operand) >= 2 {
				v := int16(binary.LittleEndian.Uint16(operand[:2]))
				dxaLeft = &v
			}
		case sprmTDxaGapHalf:
			if len(operand) >= 2 {
				gapHalf = int16(binary.LittleEndian.Uint16(operand[:2]))
			}
		case sprmTRowHeight:
			if len(operand) >= 2 {
				v := int16(binary.LittleEndian.Uint16(operand[:2]))
				if v < 0 {
					rm.heightRule = "exact"
					rm.heightPt = float64(-int32(v)) / 20.0
				} else if v > 0 {
					rm.heightRule = "atLeast"
					rm.heightPt = float64(v) / 20.0
				}
				if rm.heightPt > 1584 {
					rm.heightPt = 1584
				}
			}
		case sprmTTableBorders80:
			if len(operand) >= 16 {
				var bb BorderBox
				bb.Top = decodeDocBrc80(operand[0:4])
				bb.Left = decodeDocBrc80(operand[4:8])
				bb.Bottom = decodeDocBrc80(operand[8:12])
				bb.Right = decodeDocBrc80(operand[12:16])
				if len(operand) >= 20 {
					bb.InsideH = decodeDocBrc80(operand[16:20])
				}
				if len(operand) >= 24 {
					bb.InsideV = decodeDocBrc80(operand[20:24])
				}
				rm.borders = &bb
			}
		case sprmTTableBorders:
			if len(operand) >= 32 {
				var bb BorderBox
				bb.Top = decodeDocBrc(operand[0:8])
				bb.Left = decodeDocBrc(operand[8:16])
				bb.Bottom = decodeDocBrc(operand[16:24])
				bb.Right = decodeDocBrc(operand[24:32])
				if len(operand) >= 40 {
					bb.InsideH = decodeDocBrc(operand[32:40])
				}
				if len(operand) >= 48 {
					bb.InsideV = decodeDocBrc(operand[40:48])
				}
				rm.borders = &bb
			}
		case sprmTDefTbl:
			// [MS-DOC] TDefTableOperand: cb(2B), itcMac(1B), rgdxaCenter((itcMac+1)*2B), rgtc(itcMac*20B)
			if len(operand) >= 3 {
				itcMac := int(operand[2])
				if itcMac > 0 && itcMac <= MaxTableCols {
					dxaEnd := 3 + (itcMac+1)*2
					if dxaEnd <= len(operand) {
						cols := make([]float64, 0, itcMac)
						prev := int16(binary.LittleEndian.Uint16(operand[3:5]))
						for c := 0; c < itcMac; c++ {
							cur := int16(binary.LittleEndian.Uint16(operand[3+(c+1)*2 : 3+(c+2)*2]))
							wPt := float64(cur-prev) / 20.0
							if wPt < 0 {
								wPt = 0
							}
							cols = append(cols, wPt)
							prev = cur
						}
						rm.colWidths = cols
					}
					rgtcOff := dxaEnd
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
		case sprmTCellWidth:
			// [MS-DOC] §2.9.290: itcFirst(1B), itcLim(1B), ftsWidth(1B), wWidth(2B)
			if len(operand) >= 5 {
				a, b, fts := operand[0], operand[1], operand[2]
				wRaw := binary.LittleEndian.Uint16(operand[3:5])
				if b > MaxTableCols {
					b = MaxTableCols
				}
				switch fts {
				case 3: // twips
					wPt := float64(int16(wRaw)) / 20.0
					if wPt > 0 {
						if wPt > 1584 {
							wPt = 1584
						}
						if rm.widths == nil {
							rm.widths = make(map[uint8]float64, 4)
						}
						for c := a; c < b; c++ {
							rm.widths[c] = wPt
						}
					}
				case 2: // 50ths of a percent
					pct := float64(wRaw) / 50.0
					if pct > 0 {
						if pct > 100 {
							pct = 100
						}
						if rm.widthPcts == nil {
							rm.widthPcts = make(map[uint8]float64, 4)
						}
						for c := a; c < b; c++ {
							rm.widthPcts[c] = pct
						}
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
			if len(operand) >= 3 {
				if rm.valign == nil {
					rm.valign = make(map[uint8]string, 4)
				}
				va := "top"
				if operand[2] == 1 {
					va = "center"
				} else if operand[2] == 2 {
					va = "bottom"
				}
				for c := operand[0]; c < operand[1]; c++ {
					rm.valign[c] = va
				}
			} else if len(operand) >= 2 {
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
	if dxaLeft != nil {
		ind := (float64(*dxaLeft) - float64(gapHalf)) / 20.0
		if ind < -1584 {
			ind = -1584
		} else if ind > 1584 {
			ind = 1584
		}
		rm.indentPt = &ind
	}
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
		if w, ok := rm.widths[idx]; ok {
			row.Cells[i].WidthPt = w
		}
		if wp, ok := rm.widthPcts[idx]; ok {
			row.Cells[i].WidthPct = wp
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
	media *docMediaStore,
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
					blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, media, nil)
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
					blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, media, nil)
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

// parseDocFloatingAnchors binds PlcSpaMom (26-byte SPA) floating anchors (\x08) to non-deleted main shapes
// (dgglbl == 0) from OfficeArtContent, without leaking header/deleted/orphan images into the body.
func parseDocFloatingAnchors(fib *docFib, table []byte, media *docMediaStore, oa oaContent, spidToTB map[uint32]string, anchors *docAnchorMaps) {
	if fib == nil || anchors == nil || media == nil {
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

	dataAt := (nSpa + 1) * 4
	for i := 0; i < nSpa; i++ {
		cp := binary.LittleEndian.Uint32(spaBlob[i*4 : i*4+4])
		spa := spaBlob[dataAt+i*cbSpa : dataAt+(i+1)*cbSpa]
		spid := binary.LittleEndian.Uint32(spa[0:4])
		if tbID := spidToTB[spid]; tbID != "" {
			if sp, exists := oa.main[spid]; !exists || !sp.deleted() {
				anchors.tbAtCP[cp] = tbID
				continue
			}
		}
		sp, ok := oa.main[spid]
		if !ok || !sp.props.hasPib || sp.deleted() {
			continue
		}
		if imgPath := media.ResolveBStore(sp.props.pib); imgPath != "" {
			anchors.imgAtCP[cp] = imgPath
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
