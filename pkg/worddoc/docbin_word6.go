package worddoc

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
)

const (
	w6OffChse    = 0x14
	w6OffFcMin   = 0x18
	w6OffFcMac   = 0x1C
	w6OffCcpText = 0x34
	w6OffPairs   = 0x58
	w6Pairs      = 34

	w6MaxBins   = 100_000
	w6MaxRuns   = 1_000_000
	w6MaxCCP    = 100_000_000
	w6MaxFonts  = 0x10000
	w6MaxStyles = 0x0FFE
	w6PageSize  = 512
	w6PapxBx    = 7
	w6MaxCells  = 63

	w6CodePageMacRoman uint16 = 10000
)

type word6Font struct {
	name    string
	charset byte
}

type word6RawRun struct {
	lo     uint32
	hi     uint32
	istd   uint16
	grpprl []byte
}

type word6StyleFacts struct {
	base    uint16
	font    uint16
	hasFont bool
	lid     uint16
	hasLid  bool
}

func word6CharsetCodePage(charset byte) (uint16, bool) {
	switch charset {
	case 2:
		return wordSymbolCodePage, true
	case 77:
		return w6CodePageMacRoman, true
	case 128:
		return 932, true
	case 129:
		return 949, true
	case 134:
		return 936, true
	case 136:
		return 950, true
	case 161:
		return 1253, true
	case 162:
		return 1254, true
	case 163:
		return 1258, true
	case 177:
		return 1255, true
	case 178:
		return 1256, true
	case 186:
		return 1257, true
	case 204:
		return 1251, true
	case 222:
		return 874, true
	case 238:
		return 1250, true
	case 254, 255:
		return 437, true
	default:
		return 0, false
	}
}

func word6IsMultibyteCodePage(cp uint16) bool {
	return cp == 932 || cp == 936 || cp == 949 || cp == 950
}

func word6LidCodePage(lid uint16) uint16 {
	switch lid & 0x03FF {
	case 0x1A:
		if lid == 0x0C1A || lid == 0x1C1A {
			return 1251
		}
		return 1250
	case 0x02, 0x19, 0x22, 0x23, 0x2F, 0x3F, 0x40, 0x44, 0x50:
		return 1251
	case 0x05, 0x0E, 0x15, 0x18, 0x1B, 0x1C, 0x24:
		return 1250
	case 0x08:
		return 1253
	case 0x1F:
		return 1254
	case 0x0D:
		return 1255
	case 0x01, 0x20, 0x29:
		return 1256
	case 0x25, 0x26, 0x27:
		return 1257
	case 0x2A:
		return 1258
	case 0x1E:
		return 874
	case 0x11:
		return 932
	case 0x12:
		return 949
	case 0x04:
		if lid == 0x0804 || lid == 0x1004 {
			return 936
		}
		return 950
	default:
		return 1252
	}
}

func walkWord6Sprms(grpprl []byte, fn func(op byte, operand []byte)) {
	rest := grpprl
	for len(rest) > 0 {
		op := rest[0]
		after := rest[1:]
		var vlen int
		switch {
		case op == 0x05 || op == 0x08 || op == 0x0D || op == 0x0E || op == 0x18 || op == 0x19 ||
			op == 0x1D || op == 0x25 || op == 0x2C || op == 0x33 ||
			(op >= 0x55 && op <= 0x5C) || op == 0x5E || op == 0x62 || op == 0x68 || op == 0x75 || op == 0xB7 || op == 0xB9:
			vlen = 1
		case op == 0x10 || op == 0x11 || op == 0x13 || op == 0x15 || op == 0x16 || op == 0x1A || op == 0x1B ||
			op == 0x26 || op == 0x27 || op == 0x28 || op == 0x29 || op == 0x2F || op == 0x50 || op == 0x5D ||
			op == 0x60 || op == 0x61 || op == 0x63 || op == 0x6B || op == 0xB6 || op == 0xB8 || op == 0xBD || op == 0xC0:
			vlen = 2
		case op == 0x14:
			vlen = 4
		case op == 0x0C || op == 0x0F || op == 0x44 || op == 0xBF:
			if len(after) < 1 {
				return
			}
			vlen = 1 + int(after[0])
		case op == 0xBE:
			if len(after) < 2 {
				return
			}
			cb := int(binary.LittleEndian.Uint16(after[0:2]))
			if cb > 0 {
				cb--
			}
			vlen = 2 + cb
		default:
			return
		}
		if len(after) < vlen {
			return
		}
		fn(op, after[:vlen])
		rest = after[vlen:]
	}
}

func word6LastFont(grpprl []byte) (uint16, bool) {
	var out uint16
	var ok bool
	walkWord6Sprms(grpprl, func(op byte, v []byte) {
		if op == 0x5D && len(v) >= 2 {
			out = binary.LittleEndian.Uint16(v[0:2])
			ok = true
		}
	})
	return out, ok
}

func word6LastLid(grpprl []byte) (uint16, bool) {
	var out uint16
	var ok bool
	walkWord6Sprms(grpprl, func(op byte, v []byte) {
		if op == 0x61 && len(v) >= 2 {
			out = binary.LittleEndian.Uint16(v[0:2])
			ok = true
		}
	})
	return out, ok
}

func appendPrl(out []byte, op uint16, v []byte) []byte {
	var hdr [2]byte
	binary.LittleEndian.PutUint16(hdr[:], op)
	out = append(out, hdr[:]...)
	return append(out, v...)
}

func translateWord6Chp(grpprl []byte) []byte {
	var out []byte
	walkWord6Sprms(grpprl, func(op byte, v []byte) {
		switch op {
		case 0x55: // Bold
			out = appendPrl(out, sprmCFBold, v)
		case 0x56: // Italic
			out = appendPrl(out, sprmCFItalic, v)
		case 0x5A: // SmallCaps
			out = appendPrl(out, sprmCFSmallCaps, v)
		case 0x5B: // Caps
			out = appendPrl(out, sprmCFCaps, v)
		case 0x5E: // Underline (0 or 1 seen)
			if len(v) == 1 && (v[0] == 0 || v[0] == 1) {
				out = appendPrl(out, sprmCKul, v)
			}
		case 0x62: // Color (Ico)
			out = appendPrl(out, sprmCIco, v)
		case 0x63: // Size (hps)
			out = appendPrl(out, sprmCHps, v)
		case 0x5D: // Font (ftc)
			out = appendPrl(out, sprmCFtc0, v)
		}
	})
	return out
}

func translateWord6DefTable(out []byte, v []byte) []byte {
	if len(v) < 3 {
		return out
	}
	itc := int(v[2])
	if itc > w6MaxCells {
		itc = w6MaxCells
	}
	edgesEnd := 3 + 2*(itc+1)
	if edgesEnd > len(v) {
		return out
	}
	edges := v[3:edgesEnd]
	// Emits Word 97 sprmTDefTbl with minimal 1 + edges operand, plus sprmTMerge for horizontal merges.
	// Wait: decodeDocRowMeta reads rgtc from operand[3+(itcMac+1)*2 : ...] (each TC = 20B), whereas Word 6 TC is 10B!
	// So emit full Word 97 TDefTable (20-byte TCs carrying fFirstMerged/fMerged bits!) so decodeDocRowMeta sees horizontal merges cleanly!
	rgtcLen := itc * 20
	cb := uint16(1 + len(edges) + rgtcLen + 1)
	var hdr [4]byte
	binary.LittleEndian.PutUint16(hdr[0:2], sprmTDefTbl)
	binary.LittleEndian.PutUint16(hdr[2:4], cb)
	out = append(out, hdr[:]...)
	out = append(out, byte(itc))
	out = append(out, edges...)

	cells := v[edgesEnd:]
	rgtc := make([]byte, rgtcLen)
	for i := 0; i < itc; i++ {
		if 10*i+2 <= len(cells) {
			copy(rgtc[i*20:i*20+2], cells[10*i:10*i+2])
		}
	}
	out = append(out, rgtc...)
	return out
}

func translateWord6Pap(grpprl []byte) []byte {
	var out []byte
	walkWord6Sprms(grpprl, func(op byte, v []byte) {
		switch op {
		case 0x05: // JC
			if len(v) == 1 && v[0] <= 3 {
				out = appendPrl(out, sprmPJc80, v)
			}
		case 0x08: // KEEP_NEXT
			out = appendPrl(out, sprmPKeepFollow, v)
		case 0x10: // RIGHT
			out = appendPrl(out, sprmPDxaRight80, v)
		case 0x11: // LEFT
			out = appendPrl(out, sprmPDxaLeft80, v)
		case 0x13: // FIRST
			out = appendPrl(out, sprmPDxaLeft1_80, v)
		case 0x14: // LINE
			if len(v) == 4 && v[2] == 0 && v[3] == 0 && int16(binary.LittleEndian.Uint16(v[0:2])) > 0 {
				out = appendPrl(out, sprmPDyaLine, v)
			}
		case 0x18: // IN_TABLE
			out = appendPrl(out, sprmPFInTable, v)
		case 0x19: // TTP
			out = appendPrl(out, sprmPFTtp, v)
		case 0xB6: // ROW_JC
			out = appendPrl(out, sprmTJc, v)
		case 0xBD: // ROW_HEIGHT
			// 0x9407 sprmTDyaRowHeight (ignored in current docbin table row props, harmless)
		case 0xBE: // DEF_TABLE
			out = translateWord6DefTable(out, v)
		}
	})
	return out
}

func translateWord6Prc(grpprl []byte) []byte {
	c := translateWord6Chp(grpprl)
	p := translateWord6Pap(grpprl)
	out := make([]byte, 0, len(c)+len(p))
	out = append(out, c...)
	out = append(out, p...)
	return out
}

func parseWord6Fonts(word []byte, fc, lcb uint32) []word6Font {
	if uint64(fc)+uint64(lcb) > uint64(len(word)) || lcb < 2 {
		return nil
	}
	table := word[fc : fc+lcb]
	size := int(binary.LittleEndian.Uint16(table[0:2]))
	if size < len(table) {
		table = table[:size]
	}
	var fonts []word6Font
	at := 2
	for at < len(table) && len(fonts) < w6MaxFonts {
		cbM1 := int(table[at])
		next := at + cbM1 + 1
		if next > len(table) {
			break
		}
		entry := table[at:next]
		if len(entry) < 7 {
			break
		}
		charset := entry[4]
		rawName := entry[6:]
		end := len(rawName)
		for idx, b := range rawName {
			if b == 0 {
				end = idx
				break
			}
		}
		fonts = append(fonts, word6Font{
			name:    string(rawName[:end]), // Latin-1
			charset: charset,
		})
		at = next
	}
	return fonts
}

func parseWord6STSH(doc *Document, word []byte, fc, lcb uint32, fonts []string) []word6StyleFacts {
	if uint64(fc)+uint64(lcb) > uint64(len(word)) || lcb < 6 {
		return nil
	}
	st := word[fc : fc+lcb]
	cbHeader := int(binary.LittleEndian.Uint16(st[0:2]))
	cstd := int(binary.LittleEndian.Uint16(st[2:4]))
	cbBase := int(binary.LittleEndian.Uint16(st[4:6]))
	if cstd > w6MaxStyles {
		cstd = w6MaxStyles
	}
	defaultSz := 10.0
	doc.Defaults.Char.FontSizePt = &defaultSz
	doc.Defaults.BodyFontSizePt = 10.0
	if len(fonts) > 0 && fonts[0] != "" {
		doc.Defaults.Char.FontFamily = fonts[0]
	}

	facts := make([]word6StyleFacts, 0, cstd)
	at := 2 + cbHeader
	for istd := 0; istd < cstd && at+2 <= len(st); istd++ {
		cb := int(binary.LittleEndian.Uint16(st[at : at+2]))
		at += 2
		if at+cb > len(st) {
			break
		}
		std := st[at : at+cb]
		at += cb

		fact := word6StyleFacts{base: 0x0FFF}
		if cbBase < 8 || len(std) <= cbBase {
			facts = append(facts, fact)
			continue
		}
		w0 := binary.LittleEndian.Uint16(std[0:2])
		w2 := binary.LittleEndian.Uint16(std[2:4])
		w4 := binary.LittleEndian.Uint16(std[4:6])
		sti := w0 & 0x0FFF
		stk := w2 & 0x000F
		istdBase := (w2 >> 4) & 0x0FFF
		cupx := int(w4 & 0x000F)

		nameLen := int(std[cbBase])
		if cbBase+1+nameLen > len(std) {
			facts = append(facts, fact)
			continue
		}
		storedName := decodeSingleByteCodepage(std[cbBase+1:cbBase+1+nameLen], 1252)
		styleName := storedName
		if builtIn, ok := msDocBuiltInNames[sti]; ok {
			styleName = builtIn
		}
		if styleName == "" {
			styleName = storedName
		}

		var upxs [][]byte
		j := cbBase + 1 + nameLen + 1
		if cupx > 3 {
			cupx = 3
		}
		for u := 0; u < cupx; u++ {
			j += j % 2
			if j+2 > len(std) {
				break
			}
			n := int(binary.LittleEndian.Uint16(std[j : j+2]))
			if j+2+n > len(std) {
				break
			}
			upxs = append(upxs, std[j+2:j+2+n])
			j += 2 + n
		}

		var rawPapx, rawChpx []byte
		if stk == 1 {
			if len(upxs) > 0 && len(upxs[0]) >= 2 {
				rawPapx = upxs[0][2:]
			}
			if len(upxs) > 1 {
				rawChpx = upxs[1]
			}
		} else if len(upxs) > 0 {
			rawChpx = upxs[0]
		}

		fnt, hasF := word6LastFont(rawChpx)
		lid, hasL := word6LastLid(rawChpx)
		fact = word6StyleFacts{
			base:    istdBase,
			font:    fnt,
			hasFont: hasF,
			lid:     lid,
			hasLid:  hasL,
		}
		facts = append(facts, fact)

		stType := "paragraph"
		switch stk {
		case 2:
			stType = "character"
		case 3:
			stType = "table"
		}
		st := &Style{
			ID:   fmt.Sprintf("istd:%d", istd),
			Name: styleName,
			Type: stType,
		}
		if istdBase != 0x0FFF && int(istdBase) < cstd {
			st.BasedOn = fmt.Sprintf("istd:%d", istdBase)
		}
		applyParaSprms(translateWord6Pap(rawPapx), &st.Para)
		if sti >= 1 && sti <= 9 && st.Para.OutlineLevel == nil {
			ol := int(sti - 1)
			st.Para.OutlineLevel = &ol
		}
		applyCharSprms(translateWord6Chp(rawChpx), &st.Char, fonts, nil, nil, nil)
		doc.AddStyle(st)
		if sti == 0 && st.Type == "paragraph" {
			doc.StyleAliases["normal"] = st.ID
		}
	}
	return facts
}

func parseWord6FkpRuns(word []byte, fc, lcb uint32, papx bool) []word6RawRun {
	if uint64(fc)+uint64(lcb) > uint64(len(word)) || lcb < 4 || (lcb-4)%6 != 0 {
		return nil
	}
	plc := word[fc : fc+lcb]
	n := int((lcb - 4) / 6)
	capped := n
	if capped > w6MaxBins {
		capped = w6MaxBins
	}
	pns := make([]int, 0, capped)
	pnOff := 4 * (n + 1)
	for i := 0; i < capped; i++ {
		pn := int(binary.LittleEndian.Uint16(plc[pnOff+2*i : pnOff+2*i+2]))
		pns = append(pns, pn)
	}
	sort.Ints(pns)
	entry := 1
	if papx {
		entry = w6PapxBx
	}

	var runs []word6RawRun
	prevPN := -1
	for _, pn := range pns {
		if pn == prevPN {
			continue
		}
		prevPN = pn
		if len(runs) >= w6MaxRuns {
			break
		}
		at := pn * w6PageSize
		if at < 0 || at+w6PageSize > len(word) {
			continue
		}
		page := word[at : at+w6PageSize]
		crun := int(page[w6PageSize-1])
		if crun == 0 || 4*(crun+1)+entry*crun >= w6PageSize {
			continue
		}
		for k := 0; k < crun && len(runs) < w6MaxRuns; k++ {
			lo := binary.LittleEndian.Uint32(page[4*k : 4*k+4])
			hi := binary.LittleEndian.Uint32(page[4*(k+1) : 4*(k+1)+4])
			off := int(page[4*(crun+1)+entry*k]) * 2
			var istd uint16
			var grp []byte
			if off > 0 && off < w6PageSize-1 {
				if !papx {
					cb := int(page[off])
					end := minInt(off+1+cb, w6PageSize-1)
					if end > off+1 {
						grp = page[off+1 : end]
					}
				} else {
					cw := int(page[off])
					end := minInt(off+1+2*cw, w6PageSize-1)
					if end >= off+3 {
						istd = binary.LittleEndian.Uint16(page[off+1 : off+3])
						grp = page[off+3 : end]
					}
				}
			}
			runs = append(runs, word6RawRun{lo: lo, hi: hi, istd: istd, grpprl: grp})
		}
	}
	return runs
}

func word6ResolveStyleFacts(facts []word6StyleFacts, istd uint16) (uint16, bool, uint16, bool) {
	var fnt, lid uint16
	var hasF, hasL bool
	at := istd
	for depth := 0; depth < 16; depth++ {
		if int(at) >= len(facts) {
			break
		}
		f := facts[at]
		if !hasF && f.hasFont {
			fnt = f.font
			hasF = true
		}
		if !hasL && f.hasLid {
			lid = f.lid
			hasL = true
		}
		if hasF && hasL {
			break
		}
		at = f.base
	}
	return fnt, hasF, lid, hasL
}

func word6FontCodePage(fonts []word6Font, fontIdx uint16) (uint16, bool) {
	if int(fontIdx) >= len(fonts) {
		return 0, false
	}
	return word6CharsetCodePage(fonts[fontIdx].charset)
}

func word6TextCodePage(fonts []word6Font, facts []word6StyleFacts, istd uint16, runFont uint16, hasRunFont bool, runLid uint16, hasRunLid bool) uint16 {
	sFont, hasSFont, sLid, hasSLid := word6ResolveStyleFacts(facts, istd)
	if hasRunFont {
		if cp, ok := word6FontCodePage(fonts, runFont); ok {
			return cp
		}
	} else if hasSFont {
		if cp, ok := word6FontCodePage(fonts, sFont); ok {
			return cp
		}
	}
	if hasRunLid {
		return word6LidCodePage(runLid)
	}
	if hasSLid {
		return word6LidCodePage(sLid)
	}
	return 1252
}

func word6CodePageRuns(chp, pap []word6RawRun, facts []word6StyleFacts, fonts []word6Font, defCP uint16) []docCodePageRun {
	type spanIdx struct {
		lo  uint32
		hi  uint32
		idx int
	}
	buildSorted := func(in []word6RawRun) []spanIdx {
		out := make([]spanIdx, 0, len(in))
		for i, r := range in {
			if r.lo < r.hi {
				out = append(out, spanIdx{lo: r.lo, hi: r.hi, idx: i})
			}
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].lo != out[j].lo {
				return out[i].lo < out[j].lo
			}
			if out[i].hi != out[j].hi {
				return out[i].hi < out[j].hi
			}
			return out[i].idx < out[j].idx
		})
		return out
	}
	covering := func(v []spanIdx, fc uint32) int {
		k := sort.Search(len(v), func(i int) bool { return v[i].lo > fc })
		if k == 0 {
			return -1
		}
		cand := v[k-1]
		if fc < cand.hi {
			return cand.idx
		}
		return -1
	}
	chpS := buildSorted(chp)
	papS := buildSorted(pap)
	if len(chpS) == 0 && len(papS) == 0 {
		return nil
	}
	cuts := make([]uint32, 0, (len(chpS)+len(papS))*2)
	for _, s := range chpS {
		cuts = append(cuts, s.lo, s.hi)
	}
	for _, s := range papS {
		cuts = append(cuts, s.lo, s.hi)
	}
	sort.Slice(cuts, func(i, j int) bool { return cuts[i] < cuts[j] })
	w := 0
	for _, c := range cuts {
		if w == 0 || cuts[w-1] != c {
			cuts[w] = c
			w++
		}
	}
	cuts = cuts[:w]

	var out []docCodePageRun
	for i := 0; i+1 < len(cuts); i++ {
		lo, hi := cuts[i], cuts[i+1]
		if lo >= hi {
			continue
		}
		ci := covering(chpS, lo)
		pi := covering(papS, lo)
		if ci < 0 && pi < 0 {
			continue
		}
		var runFont uint16
		var hasRunFont bool
		var runLid uint16
		var hasRunLid bool
		if ci >= 0 {
			runFont, hasRunFont = word6LastFont(chp[ci].grpprl)
			runLid, hasRunLid = word6LastLid(chp[ci].grpprl)
		}
		var istd uint16
		if pi >= 0 {
			istd = pap[pi].istd
		}
		cp := word6TextCodePage(fonts, facts, istd, runFont, hasRunFont, runLid, hasRunLid)
		if cp == defCP {
			continue
		}
		if n := len(out); n > 0 && out[n-1].hi == lo && out[n-1].codePage == cp {
			out[n-1].hi = hi
		} else {
			out = append(out, docCodePageRun{lo: lo, hi: hi, codePage: cp})
		}
	}
	return out
}

func parseWord6PieceTableClx(word []byte, fc, lcb uint32, wide bool, defCP uint16, cpRuns []docCodePageRun, windows bool, rawFonts []word6Font) (*docPieceTable, error) {
	if uint64(fc)+uint64(lcb) > uint64(len(word)) {
		return nil, fmt.Errorf("Word 6 CLX at %d+%d exceeds WordDocument length %d", fc, lcb, len(word))
	}
	clx := word[fc : fc+lcb]
	pt := &docPieceTable{
		word6:           true,
		defaultCodePage: defCP,
		codePages:       cpRuns,
	}
	i := 0
	for i < len(clx) {
		clxt := clx[i]
		switch clxt {
		case 0x01:
			if i+3 > len(clx) {
				return nil, fmt.Errorf("truncated Word 6 Prc")
			}
			cb := int(binary.LittleEndian.Uint16(clx[i+1 : i+3]))
			stop := i + 3 + cb
			if stop > len(clx) {
				return nil, fmt.Errorf("truncated Word 6 Prc grpprl")
			}
			if len(pt.prcGrpprls) < maxDocPieces {
				pt.prcGrpprls = append(pt.prcGrpprls, clx[i+3:stop])
			}
			i = stop
		case 0x02:
			if i+5 > len(clx) {
				return nil, fmt.Errorf("truncated Word 6 Pcdt")
			}
			lcbPlc := int(binary.LittleEndian.Uint32(clx[i+1 : i+5]))
			plcStart := i + 5
			if plcStart+lcbPlc > len(clx) || lcbPlc < 4 || (lcbPlc-4)%12 != 0 {
				return nil, fmt.Errorf("invalid Word 6 Pcdt plc size %d", lcbPlc)
			}
			n := (lcbPlc - 4) / 12
			if n > maxDocPieces {
				n = maxDocPieces
			}
			pt.pieces = make([]docPiece, 0, n)
			cpArray := clx[plcStart : plcStart+(n+1)*4]
			pcdArray := clx[plcStart+(n+1)*4 : plcStart+lcbPlc]
			var prevCP uint32
			for j := 0; j < n; j++ {
				cpStart := binary.LittleEndian.Uint32(cpArray[j*4 : j*4+4])
				if cpStart < prevCP {
					cpStart = prevCP
				}
				cpEnd := binary.LittleEndian.Uint32(cpArray[(j+1)*4 : (j+1)*4+4])
				if cpEnd < cpStart {
					cpEnd = cpStart
				}
				prevCP = cpEnd
				if cpEnd == cpStart {
					continue
				}
				pcdOff := j * 8
				fcRaw := binary.LittleEndian.Uint32(pcdArray[pcdOff+2 : pcdOff+6])
				prm := binary.LittleEndian.Uint16(pcdArray[pcdOff+6 : pcdOff+8])

				var pieceCP uint16
				if !wide && windows && prm&1 == 1 {
					idx := int(prm >> 1)
					if idx >= 0 && idx < len(pt.prcGrpprls) {
						if f, ok := word6LastFont(pt.prcGrpprls[idx]); ok {
							if cp, okCP := word6FontCodePage(rawFonts, f); okCP {
								if word6IsMultibyteCodePage(cp) {
									return nil, fmt.Errorf("Word 6.0/95 multibyte East Asian code page %d is not supported", cp)
								}
								pieceCP = cp
							}
						}
					}
				}
				pt.pieces = append(pt.pieces, docPiece{
					cpStart:    cpStart,
					cpEnd:      cpEnd,
					fcRaw:      fcRaw,
					byteOffset: fcRaw, // plain byte offset in Word 6.0/95
					compressed: !wide,
					prm:        prm,
					codePage:   pieceCP,
				})
				if cpEnd > pt.totalCP {
					pt.totalCP = cpEnd
				}
			}
			// Translate Prc grpprls from Word 6 1-byte opcodes to Word 97 2-byte opcodes.
			for idx, g := range pt.prcGrpprls {
				pt.prcGrpprls[idx] = translateWord6Prc(g)
			}
			return pt, nil
		default:
			return nil, fmt.Errorf("unexpected Word 6 CLX entry 0x%02X", clxt)
		}
	}
	return nil, fmt.Errorf("Word 6 CLX ended without Pcdt")
}

func parseWord6DOC(doc *Document, fib *docFib, word []byte) error {
	if len(word) < 0x44 {
		return fmt.Errorf("Word 6.0/95 WordDocument stream too small (%d bytes)", len(word))
	}
	fcMin := binary.LittleEndian.Uint32(word[w6OffFcMin : w6OffFcMin+4])
	fcMac := binary.LittleEndian.Uint32(word[w6OffFcMac : w6OffFcMac+4])
	ccpText := binary.LittleEndian.Uint32(word[w6OffCcpText : w6OffCcpText+4])
	if ccpText > w6MaxCCP {
		return fmt.Errorf("Word 6.0/95 document claims %d characters", ccpText)
	}

	// Minimal synthetic header fallback when below full Word 6 FIB pair array size.
	if len(word) < w6OffPairs+w6Pairs*8 {
		if int(fcMin) >= len(word) || fcMac <= fcMin {
			return nil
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
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				doc.Blocks = append(doc.Blocks, NewParaBlock(&Paragraph{
					Runs: []Run{{Text: trimmed}},
				}))
			}
		}
		return nil
	}

	var pairs [w6Pairs]fibPair
	for i := 0; i < w6Pairs; i++ {
		at := w6OffPairs + i*8
		pairs[i] = fibPair{
			fc:  binary.LittleEndian.Uint32(word[at : at+4]),
			lcb: binary.LittleEndian.Uint32(word[at+4 : at+8]),
		}
	}
	pairAt := func(i int) (uint32, uint32, bool) {
		p := pairs[i]
		return p.fc, p.lcb, p.lcb > 0
	}

	var rawFonts []word6Font
	if fc, lcb, ok := pairAt(fibPairSttbfFfn); ok {
		rawFonts = parseWord6Fonts(word, fc, lcb)
	}
	fontNames := make([]string, len(rawFonts))
	for i, f := range rawFonts {
		fontNames[i] = f.name
	}

	var facts []word6StyleFacts
	if fc, lcb, ok := pairAt(fibPairSTSHF); ok {
		facts = parseWord6STSH(doc, word, fc, lcb, fontNames)
	}

	var rawChp []word6RawRun
	if fc, lcb, ok := pairAt(fibPairPlcfBteChp); ok {
		rawChp = parseWord6FkpRuns(word, fc, lcb, false)
	}
	var rawPap []word6RawRun
	if fc, lcb, ok := pairAt(fibPairPlcfBtePap); ok {
		rawPap = parseWord6FkpRuns(word, fc, lcb, true)
	}

	chse := binary.LittleEndian.Uint16(word[w6OffChse : w6OffChse+2])
	windows := chse == 0
	var defCP uint16
	switch chse {
	case 0:
		defCP = word6TextCodePage(rawFonts, facts, 0, 0, false, 0, false)
	case 0x0100:
		defCP = w6CodePageMacRoman
	case 0x0002:
		defCP = wordSymbolCodePage
	default:
		defCP = 0
	}

	var cpRuns []docCodePageRun
	if windows {
		cpRuns = word6CodePageRuns(rawChp, rawPap, facts, rawFonts, defCP)
	}
	if !fib.extChar {
		if word6IsMultibyteCodePage(defCP) {
			return fmt.Errorf("Word 6.0/95 multibyte East Asian code page %d is not supported", defCP)
		}
		for _, cr := range cpRuns {
			if word6IsMultibyteCodePage(cr.codePage) {
				return fmt.Errorf("Word 6.0/95 multibyte East Asian code page %d is not supported", cr.codePage)
			}
		}
	}

	var pt *docPieceTable
	var err error
	if fib.flags&fibFlagComplex != 0 {
		fcClx, lcbClx, okClx := pairAt(fibPairClx)
		if !okClx {
			return fmt.Errorf("fast-saved Word 6.0/95 file missing CLX piece table")
		}
		pt, err = parseWord6PieceTableClx(word, fcClx, lcbClx, fib.extChar, defCP, cpRuns, windows, rawFonts)
		if err != nil {
			return err
		}
	} else {
		unit := uint32(1)
		if fib.extChar {
			unit = 2
		}
		avail := uint32(0)
		if fcMac > fcMin {
			avail = (fcMac - fcMin) / unit
		}
		ccp := ccpText
		if ccp == 0 || (avail > 0 && ccp > avail) {
			ccp = avail
		}
		pt = &docPieceTable{
			pieces: []docPiece{{
				cpStart:    0,
				cpEnd:      ccp,
				fcRaw:      fcMin,
				byteOffset: fcMin,
				compressed: !fib.extChar,
			}},
			totalCP:         ccp,
			word6:           true,
			defaultCodePage: defCP,
			codePages:       cpRuns,
		}
	}

	chpxRuns := make([]docChpxRun, len(rawChp))
	for i, r := range rawChp {
		chpxRuns[i] = docChpxRun{
			fcStart: r.lo,
			fcEnd:   r.hi,
			grpprl:  translateWord6Chp(r.grpprl),
		}
	}
	papxRuns := make([]docPapxRun, len(rawPap))
	for i, r := range rawPap {
		papxRuns[i] = docPapxRun{
			fcStart: r.lo,
			fcEnd:   r.hi,
			istd:    r.istd,
			grpprl:  translateWord6Pap(r.grpprl),
		}
	}

	endCP := ccpText
	if endCP == 0 || endCP > pt.totalCP {
		endCP = pt.totalCP
	}
	doc.Blocks = buildDocBlocks(doc, word, pt, 0, endCP, papxRuns, chpxRuns, fontNames, nil, nil)
	return nil
}
