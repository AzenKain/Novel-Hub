package pdfdoc

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

type cmapKey struct {
	byteLen uint8
	code    uint32
}

type cidRange struct {
	byteLen  uint8
	low      uint32
	high     uint32
	cidStart uint32
}

type codespaceRange struct {
	low  []byte
	high []byte
}

func (r codespaceRange) matches(raw []byte) bool {
	if len(raw) < len(r.low) || len(r.low) == 0 {
		return false
	}
	for i := 0; i < len(r.low); i++ {
		if raw[i] < r.low[i] || raw[i] > r.high[i] {
			return false
		}
	}
	return true
}

type fontDecoder struct {
	name               string
	subtype            string
	std14Name          string
	isTwoByte          bool
	isVertical         bool
	isIdentityEncoding bool
	predefinedUTF16    bool
	predefinedUTF8     bool
	isBold             bool
	isItalic           bool
	fontMatrixScale    float64
	type3HasExtent     bool
	type3YLo           float64
	type3YHi           float64
	toUnicode          map[cmapKey]string
	cidRanges          []cidRange
	codespaces         []codespaceRange
	codeByteLens       []int
	predefinedCJK      encoding.Encoding
	singleByteMap      [256]string
	singleByteUnmapped [256]bool
	widths             map[uint32]float64
	fastWidths         [256]float64
	hasFastWidth       [256]bool
	defaultWidth       float64
	verticalWidths     map[uint32]float64
	verticalDefaultW   float64
	spaceCode          uint32
	hasSpaceCode       bool
}

var (
	winAnsiStrTable     [256]string
	macRomanStrTable    [256]string
	macExpertStrTable   [256]string
	pdfDocStrTable      [256]string
	standardStrTable    [256]string
	symbolStrTable      [256]string
	zapfDingbatsStrTbl  [256]string
)

func init() {
	for i := 0; i < 256; i++ {
		if r := winAnsiEncoding[i]; r != 0 {
			winAnsiStrTable[i] = string(r)
		}
		if r := macRomanEncoding[i]; r != 0 {
			macRomanStrTable[i] = string(r)
		} else if i >= 0x20 && i < 0x7f {
			macRomanStrTable[i] = string(rune(i))
		}
		if r := macExpertEncoding[i]; r != 0 {
			macExpertStrTable[i] = string(r)
		}
		if r := pdfDocEncoding[i]; r != 0 {
			pdfDocStrTable[i] = string(r)
		}
		if r := standardEncoding[i]; r != 0 {
			standardStrTable[i] = string(r)
		}
		if r := symbolEncoding[i]; r != 0 {
			symbolStrTable[i] = string(r)
		}
		if r := zapfDingbatsEncoding[i]; r != 0 {
			zapfDingbatsStrTbl[i] = string(r)
		}
	}
}

func newFontDecoder(doc *Document, fontObj Object) *fontDecoder {
	fd := &fontDecoder{
		widths:           make(map[uint32]float64),
		verticalWidths:   make(map[uint32]float64),
		defaultWidth:     500,
		verticalDefaultW: 1000,
		fontMatrixScale:  1.0,
	}
	dict, ok := AsDict(doc.Resolve(fontObj))
	if !ok || dict == nil {
		fd.initSingleByteEncoding("WinAnsiEncoding")
		return fd
	}

	baseFont, _ := dict.GetName("BaseFont")
	subtype, _ := dict.GetName("Subtype")
	fd.name = baseFont
	fd.subtype = subtype
	fd.std14Name = normalizeStandard14Name(baseFont)
	fd.detectStyle(doc, dict, baseFont)

	if subtype == "Type0" {
		fd.isTwoByte = true
		fd.defaultWidth = 1000
		fd.parseType0Metrics(doc, dict)
		fd.parseType0Encoding(doc, dict)
	} else {
		// Initialize single-byte encoding BEFORE Standard-14 width lookup so non-ASCII widths map cleanly.
		fd.parseEncoding(doc, dict)
		fd.parseSimpleMetrics(doc, dict)
	}

	// /ToUnicode CMap always takes priority when available.
	if tuObj := dict.Get("ToUnicode"); tuObj != nil {
		resolvedTU := doc.Resolve(tuObj)
		if stm, ok := AsStream(resolvedTU); ok {
			if raw, err := doc.DecodeStream(stm); err == nil {
				fd.parseToUnicodeCMap(raw)
			}
		} else if tuName, ok := AsName(resolvedTU); ok && strings.HasPrefix(tuName, "Identity-") {
			fd.predefinedUTF16 = true
			fd.addCodeByteLen(2)
		}
	}
	if subtype == "Type0" && len(fd.toUnicode) == 0 && !fd.predefinedUTF16 && !fd.predefinedUTF8 && fd.isIdentityEncoding {
		fd.tryPopulateFromEmbeddedTTF(doc, dict)
	}

	if len(fd.codeByteLens) == 0 {
		if fd.isTwoByte {
			fd.codeByteLens = []int{2}
		} else {
			fd.codeByteLens = []int{1}
		}
	}
	for code, w := range fd.widths {
		if code < 256 {
			fd.fastWidths[code] = w
			fd.hasFastWidth[code] = true
		}
	}
	return fd
}

func (fd *fontDecoder) detectStyle(doc *Document, dict Dict, baseFont string) {
	lower := strings.ToLower(baseFont)
	if strings.Contains(lower, "bold") || strings.Contains(lower, "black") || strings.Contains(lower, "heavy") || strings.Contains(lower, "demi") {
		fd.isBold = true
	}
	if strings.Contains(lower, "italic") || strings.Contains(lower, "oblique") || strings.Contains(lower, "slant") {
		fd.isItalic = true
	}

	if descObj := dict.Get("FontDescriptor"); descObj != nil {
		if desc, ok := AsDict(doc.Resolve(descObj)); ok {
			if fw, ok := AsFloat(doc.Resolve(desc.Get("FontWeight"))); ok && fw >= 600 {
				fd.isBold = true
			}
			if flags, ok := AsInt(doc.Resolve(desc.Get("Flags"))); ok && (flags&(1<<6)) != 0 {
				fd.isItalic = true
			}
			if ia, ok := AsFloat(doc.Resolve(desc.Get("ItalicAngle"))); ok && ia != 0 {
				fd.isItalic = true
			}
		}
	}
}

func (fd *fontDecoder) parseSimpleMetrics(doc *Document, dict Dict) {
	if fd.subtype == "Type3" {
		b, d, f := 0.0, 0.001, 0.0
		if fmArr, ok := AsArray(doc.Resolve(dict.Get("FontMatrix"))); ok && len(fmArr) >= 1 {
			if a, ok := AsFloat(doc.Resolve(fmArr[0])); ok && a > 0 {
				fd.fontMatrixScale = a * 1000.0
			}
			if len(fmArr) >= 6 {
				if bv, ok := AsFloat(doc.Resolve(fmArr[1])); ok {
					b = bv
				}
				if dv, ok := AsFloat(doc.Resolve(fmArr[3])); ok {
					d = dv
				}
				if fv, ok := AsFloat(doc.Resolve(fmArr[5])); ok {
					f = fv
				}
			}
		}
		if lo, hi, ok := parseType3YExtent(doc, dict, b, d, f); ok {
			fd.type3HasExtent = true
			fd.type3YLo = lo
			fd.type3YHi = hi
		}
	}

	// Seed Standard-14 AFM widths first so missing /Widths or partial ranges use real Adobe metrics.
	if fd.std14Name != "" {
		for c := uint32(0); c < 256; c++ {
			if w, ok := lookupStd14Width(fd.std14Name, c, fd.singleByteMap); ok {
				fd.widths[c] = w
			}
		}
	}

	firstChar, _ := AsInt(doc.Resolve(dict.Get("FirstChar")))
	hasExplicitWidths := false
	if wArr, ok := AsArray(doc.Resolve(dict.Get("Widths"))); ok && len(wArr) > 0 {
		for i, wObj := range wArr {
			if w, ok := AsFloat(doc.Resolve(wObj)); ok {
				fd.widths[uint32(firstChar)+uint32(i)] = w * fd.fontMatrixScale
				hasExplicitWidths = true
			}
		}
	}
	if descObj := dict.Get("FontDescriptor"); descObj != nil {
		if desc, ok := AsDict(doc.Resolve(descObj)); ok {
			if mw, ok := AsFloat(doc.Resolve(desc.Get("MissingWidth"))); ok && mw > 0 {
				fd.defaultWidth = mw
			}
			if !hasExplicitWidths {
				fd.applySimpleEmbeddedWidths(doc, desc)
			}
		}
	}
}

func (fd *fontDecoder) applySimpleEmbeddedWidths(doc *Document, desc Dict) {
	if doc == nil || desc == nil {
		return
	}
	var ttfBytes []byte
	for _, key := range []Name{"FontFile2", "FontFile3"} {
		if fObj := desc.Get(key); fObj != nil {
			if stm, ok := AsStream(doc.Resolve(fObj)); ok && stm != nil {
				if raw, err := doc.DecodeStream(stm); err == nil && len(raw) >= 12 {
					ttfBytes = raw
					break
				}
			}
		}
	}
	if len(ttfBytes) < 12 {
		return
	}
	gidWidths := parseTTFHmtxWidths(ttfBytes)
	if len(gidWidths) == 0 {
		return
	}
	subs, uniSub := parseTTFCmapSubtables(ttfBytes)
	isSub := isSubsetFontName(fd.name)
	symOffsets := [4]uint32{0, 0xF000, 0xF100, 0xF200}

	for code := 0; code < 256; code++ {
		var gid uint16
		if uniSub != nil {
			if s := fd.singleByteMap[code]; s != "" && utf8.RuneCountInString(s) == 1 {
				r, _ := utf8.DecodeRuneInString(s)
				gid = uniSub.lookupGID(uint32(r))
			}
		}
		if gid == 0 {
			for i := range subs {
				for _, off := range symOffsets {
					if g := subs[i].lookupGID(uint32(code) + off); g != 0 {
						gid = g
						break
					}
				}
				if gid != 0 {
					break
				}
			}
		}
		if gid == 0 && isSub {
			fd.widths[uint32(code)] = 0
		} else {
			fd.widths[uint32(code)] = hmtxWidthAt(gidWidths, gid)
		}
	}
}

func (fd *fontDecoder) parseType0Metrics(doc *Document, dict Dict) {
	descArr, ok := AsArray(doc.Resolve(dict.Get("DescendantFonts")))
	if !ok || len(descArr) == 0 {
		return
	}
	cidFont, ok := AsDict(doc.Resolve(descArr[0]))
	if !ok || cidFont == nil {
		return
	}
	if dw, ok := AsFloat(doc.Resolve(cidFont.Get("DW"))); ok && dw > 0 {
		fd.defaultWidth = dw
	}
	if dw2Arr, ok := AsArray(doc.Resolve(cidFont.Get("DW2"))); ok && len(dw2Arr) >= 2 {
		if w1y, ok := AsFloat(doc.Resolve(dw2Arr[1])); ok && w1y != 0 {
			fd.verticalDefaultW = math.Abs(w1y)
		}
	}
	fd.detectStyle(doc, cidFont, fd.name)

	if wArr, ok := AsArray(doc.Resolve(cidFont.Get("W"))); ok {
		for i := 0; i < len(wArr); {
			cStart, ok := AsInt(doc.Resolve(wArr[i]))
			if !ok {
				i++
				continue
			}
			if i+1 >= len(wArr) {
				break
			}
			second := doc.Resolve(wArr[i+1])
			if arr, ok := AsArray(second); ok {
				for j, wObj := range arr {
					if w, ok := AsFloat(doc.Resolve(wObj)); ok {
						fd.widths[uint32(cStart)+uint32(j)] = w
					}
				}
				i += 2
				continue
			}
			if cEnd, ok := AsInt(second); ok && i+2 < len(wArr) {
				if w, ok := AsFloat(doc.Resolve(wArr[i+2])); ok {
					for c := cStart; c <= cEnd && c-cStart < 65536; c++ {
						fd.widths[uint32(c)] = w
					}
				}
				i += 3
				continue
			}
			i++
		}
	}

	if w2Arr, ok := AsArray(doc.Resolve(cidFont.Get("W2"))); ok {
		for i := 0; i < len(w2Arr); {
			cStart, ok := AsInt(doc.Resolve(w2Arr[i]))
			if !ok {
				i++
				continue
			}
			if i+1 >= len(w2Arr) {
				break
			}
			second := doc.Resolve(w2Arr[i+1])
			if arr, ok := AsArray(second); ok {
				for j := 0; j+2 < len(arr); j += 3 {
					if w1y, ok := AsFloat(doc.Resolve(arr[j])); ok {
						fd.verticalWidths[uint32(cStart)+uint32(j/3)] = math.Abs(w1y)
					}
				}
				i += 2
				continue
			}
			if cEnd, ok := AsInt(second); ok && i+4 < len(w2Arr) {
				if w1y, ok := AsFloat(doc.Resolve(w2Arr[i+2])); ok {
					absW := math.Abs(w1y)
					for c := cStart; c <= cEnd && c-cStart < 65536; c++ {
						fd.verticalWidths[uint32(c)] = absW
					}
				}
				i += 5
				continue
			}
			i++
		}
	}
}

func (fd *fontDecoder) lookupCID(byteLen int, code uint32) uint32 {
	for _, r := range fd.cidRanges {
		if int(r.byteLen) == byteLen && code >= r.low && code <= r.high {
			return r.cidStart + (code - r.low)
		}
	}
	return code
}

func (fd *fontDecoder) parseType0Encoding(doc *Document, dict Dict) {
	encObj := doc.Resolve(dict.Get("Encoding"))
	if stm, ok := AsStream(encObj); ok && stm != nil {
		if wm, ok := AsInt(doc.Resolve(stm.Dict.Get("WMode"))); ok && wm == 1 {
			fd.isVertical = true
		}
		if raw, err := doc.DecodeStream(stm); err == nil {
			fd.parseCMapStreamCIDs(raw)
		}
		return
	}
	encName, _ := AsName(encObj)
	if encName == "" {
		fd.isIdentityEncoding = true
		return
	}
	upper := strings.ToUpper(encName)
	if strings.HasSuffix(upper, "-V") {
		fd.isVertical = true
	}
	switch {
	case strings.Contains(upper, "UTF16") || strings.Contains(upper, "UCS2"):
		fd.predefinedUTF16 = true
		fd.addCodeByteLen(2)
	case strings.Contains(upper, "UTF8"):
		fd.predefinedUTF8 = true
	case strings.HasPrefix(encName, "Identity-"):
		fd.isIdentityEncoding = true
		fd.addCodeByteLen(2)
	case strings.Contains(upper, "RKSJ"):
		fd.predefinedCJK = japanese.ShiftJIS
		fd.addCodeByteLen(2)
		fd.addCodeByteLen(1)
	case strings.Contains(upper, "GBK-EUC") || strings.Contains(upper, "GB-EUC") || strings.Contains(upper, "GBPC-EUC"):
		fd.predefinedCJK = simplifiedchinese.GBK
		fd.addCodeByteLen(2)
		fd.addCodeByteLen(1)
	case strings.Contains(upper, "ETEN-B5") || strings.Contains(upper, "B5PC") || strings.Contains(upper, "HKSCS-B5"):
		fd.predefinedCJK = traditionalchinese.Big5
		fd.addCodeByteLen(2)
		fd.addCodeByteLen(1)
	case strings.Contains(upper, "KSCMS-UHC") || strings.Contains(upper, "KSC-EUC"):
		fd.predefinedCJK = korean.EUCKR
		fd.addCodeByteLen(2)
		fd.addCodeByteLen(1)
	}
}

func (fd *fontDecoder) parseCMapStreamCIDs(raw []byte) {
	lex := newLexer(raw, 0)
	readHexBytes := func(t token) ([]byte, bool) {
		if t.kind != tokHexString {
			return nil, false
		}
		return t.raw, true
	}
	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF {
			break
		}
		if tok.kind != tokKeyword {
			continue
		}
		switch tok.str {
		case "begincodespacerange":
			fd.readCodespaceRangeBlock(lex)
		case "begincidchar":
			for {
				srcTok := lex.nextToken()
				if srcTok.kind == tokEOF || (srcTok.kind == tokKeyword && srcTok.str == "endcidchar") {
					break
				}
				cidTok := lex.nextToken()
				if srcB, ok := readHexBytes(srcTok); ok && len(srcB) > 0 && len(srcB) <= 4 && cidTok.kind == tokInt {
					fd.addCodeByteLen(len(srcB))
					c := bytesToUint32(srcB)
					if len(fd.cidRanges) < 65536 {
						fd.cidRanges = append(fd.cidRanges, cidRange{
							byteLen:  uint8(len(srcB)),
							low:      c,
							high:     c,
							cidStart: uint32(cidTok.intVal),
						})
					}
				}
			}
		case "begincidrange":
			for {
				startTok := lex.nextToken()
				if startTok.kind == tokEOF || (startTok.kind == tokKeyword && startTok.str == "endcidrange") {
					break
				}
				endTok := lex.nextToken()
				cidTok := lex.nextToken()
				startB, ok1 := readHexBytes(startTok)
				endB, ok2 := readHexBytes(endTok)
				if ok1 && ok2 && len(startB) > 0 && len(startB) <= 4 && len(endB) == len(startB) && cidTok.kind == tokInt {
					fd.addCodeByteLen(len(startB))
					sCode := bytesToUint32(startB)
					eCode := bytesToUint32(endB)
					if eCode >= sCode && len(fd.cidRanges) < 65536 {
						fd.cidRanges = append(fd.cidRanges, cidRange{
							byteLen:  uint8(len(startB)),
							low:      sCode,
							high:     eCode,
							cidStart: uint32(cidTok.intVal),
						})
					}
				}
			}
		}
	}
}

func (fd *fontDecoder) parseEncoding(doc *Document, dict Dict) {
	encObj := doc.Resolve(dict.Get("Encoding"))
	baseName := ""
	hasExplicitBase := false
	if name, ok := AsName(encObj); ok && name != "" {
		baseName = name
		hasExplicitBase = true
	}
	encDict, isEncDict := AsDict(encObj)
	if isEncDict && encDict != nil {
		if bn, ok := AsName(doc.Resolve(encDict.Get("BaseEncoding"))); ok && bn != "" {
			baseName = bn
			hasExplicitBase = true
		}
	}
	if baseName == "" {
		switch fd.std14Name {
		case "Symbol":
			baseName = "SymbolEncoding"
		case "ZapfDingbats":
			baseName = "ZapfDingbatsEncoding"
		default:
			if fd.subtype == "Type1" || fd.subtype == "MMType1" {
				baseName = "StandardEncoding"
			} else {
				baseName = "WinAnsiEncoding"
			}
		}
	}
	fd.initSingleByteEncoding(baseName)
	if !hasExplicitBase && fd.std14Name != "Symbol" && fd.std14Name != "ZapfDingbats" {
		fd.applySimpleSymbolicTTFEncoding(doc, dict)
	}

	if isEncDict && encDict != nil {
		if diffs, ok := AsArray(doc.Resolve(encDict.Get("Differences"))); ok {
			curCode := 0
			for _, item := range diffs {
				item = doc.Resolve(item)
				if n, ok := AsInt(item); ok {
					curCode = int(n)
				} else if gname, ok := AsName(item); ok {
					if curCode >= 0 && curCode < 256 {
						u := glyphNameToUnicode(gname)
						fd.singleByteMap[curCode] = u
						fd.singleByteUnmapped[curCode] = (u == "")
					}
					curCode++
				}
			}
		}
	}
}

func (fd *fontDecoder) applySimpleSymbolicTTFEncoding(doc *Document, dict Dict) {
	if doc == nil || dict == nil {
		return
	}
	descObj := dict.Get("FontDescriptor")
	if descObj == nil {
		return
	}
	desc, ok := AsDict(doc.Resolve(descObj))
	if !ok || desc == nil {
		return
	}
	// Nonsymbolic bit 6 (32): only run symbolic TrueType fallback when Nonsymbolic bit is clear.
	if flags, ok := AsInt(doc.Resolve(desc.Get("Flags"))); ok && (flags&32) != 0 {
		return
	}
	ff2Obj := desc.Get("FontFile2")
	if ff2Obj == nil {
		return
	}
	stm, ok := AsStream(doc.Resolve(ff2Obj))
	if !ok || stm == nil {
		return
	}
	ttfBytes, err := doc.DecodeStream(stm)
	if err != nil || len(ttfBytes) < 12 {
		return
	}
	subs, _ := parseTTFCmapSubtables(ttfBytes)
	if len(subs) == 0 {
		return
	}

	symOffsets := [4]uint32{0, 0xF000, 0xF100, 0xF200}
	postVer, postNames, hasPost := parseTTFPostNames(ttfBytes)
	if hasPost && len(postNames) > 0 {
		for code := 0; code < 256; code++ {
			var gid uint16
			for i := range subs {
				sub := &subs[i]
				if sub.plat == 3 && (sub.enc == 0 || sub.enc == 1) {
					for _, off := range symOffsets {
						if g := sub.lookupGID(uint32(code) + off); g != 0 {
							gid = g
							break
						}
					}
				} else if (sub.plat == 1 || sub.plat == 0) && sub.enc == 0 {
					gid = sub.lookupGID(uint32(code))
				}
				if gid != 0 {
					break
				}
			}
			if gid == 0 {
				continue
			}
			u := ""
			if int(gid) < len(postNames) {
				u = glyphNameToUnicode(postNames[gid])
			}
			if u == "" {
				u = winAnsiStrTable[code]
			}
			if u != "" {
				fd.singleByteMap[code] = u
				fd.singleByteUnmapped[code] = false
			}
		}
		return
	}

	// Fallback: MacRoman sanity check when 'post' lacks v1.0/v2.0 glyph names and sfnt is non-CFF.
	if _, hasCFF := findSFNTTable(ttfBytes, "CFF "); hasCFF || postVer == 0x00010000 || postVer == 0x00020000 {
		return
	}
	var macSub *ttfCmapSubtable
	for i := range subs {
		if subs[i].plat == 1 && subs[i].enc == 0 {
			macSub = &subs[i]
			break
		}
	}
	if macSub == nil {
		return
	}
	for code := 0; code < 256; code++ {
		var drawn uint16
		for i := range subs {
			sub := &subs[i]
			if sub.plat == 3 && (sub.enc == 0 || sub.enc == 1) {
				for _, off := range symOffsets {
					if g := sub.lookupGID(uint32(code) + off); g != 0 {
						drawn = g
						break
					}
				}
			}
			if drawn != 0 {
				break
			}
		}
		if drawn == 0 {
			for i := range subs {
				sub := &subs[i]
				if (sub.plat == 1 || sub.plat == 0) && sub.enc == 0 {
					if g := sub.lookupGID(uint32(code)); g != 0 {
						drawn = g
						break
					}
				}
			}
		}
		macGID := macSub.lookupGID(uint32(code))
		if drawn == 0 || drawn != macGID || int(drawn) >= len(macStandardGlyphNames) {
			continue
		}
		c := macRomanStrTable[code]
		if c == "" {
			continue
		}
		std := macStandardGlyphNames[drawn]
		if glyphNameToUnicode(std) == c || (code == 0xCA && std == "nonbreakingspace") {
			fd.singleByteMap[code] = c
			fd.singleByteUnmapped[code] = false
		}
	}
}

func (fd *fontDecoder) initSingleByteEncoding(encName string) {
	clear(fd.singleByteUnmapped[:])
	switch encName {
	case "MacRomanEncoding":
		fd.singleByteMap = macRomanStrTable
	case "PDFDocEncoding":
		fd.singleByteMap = pdfDocStrTable
	case "StandardEncoding":
		fd.singleByteMap = standardStrTable
	case "SymbolEncoding":
		fd.singleByteMap = symbolStrTable
	case "ZapfDingbatsEncoding":
		fd.singleByteMap = zapfDingbatsStrTbl
	case "MacExpertEncoding":
		fd.singleByteMap = macExpertStrTable
	default: // WinAnsiEncoding
		fd.singleByteMap = winAnsiStrTable
	}
}

func (fd *fontDecoder) readCodespaceRangeBlock(lex *lexer) {
	for {
		t1 := lex.nextToken()
		if t1.kind == tokEOF || (t1.kind == tokKeyword && t1.str == "endcodespacerange") {
			break
		}
		t2 := lex.nextToken()
		if t1.kind == tokHexString && t2.kind == tokHexString && len(t1.raw) > 0 && len(t1.raw) == len(t2.raw) {
			fd.codespaces = append(fd.codespaces, codespaceRange{
				low:  append([]byte(nil), t1.raw...),
				high: append([]byte(nil), t2.raw...),
			})
			fd.addCodeByteLen(len(t1.raw))
		}
	}
}

func (fd *fontDecoder) setToUnicodeMapping(key cmapKey, val string) {
	val = strings.ReplaceAll(val, "\x00", "")
	if val == "" {
		return
	}
	fd.toUnicode[key] = val
	if val == " " && !fd.hasSpaceCode {
		fd.spaceCode = key.code
		fd.hasSpaceCode = true
	}
}

func (fd *fontDecoder) parseToUnicodeCMap(raw []byte) {
	if fd.toUnicode == nil {
		fd.toUnicode = make(map[cmapKey]string)
	}
	lex := newLexer(raw, 0)

	readHexBytes := func(t token) ([]byte, bool) {
		if t.kind != tokHexString {
			return nil, false
		}
		return t.raw, true
	}

	consumeBFRangeTarget := func() token {
		return lex.nextToken()
	}
	discardArray := func() {
		for {
			elem := lex.nextToken()
			if elem.kind == tokEOF || elem.kind == tokArrayEnd {
				break
			}
		}
	}

	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF {
			break
		}
		if tok.kind != tokKeyword {
			continue
		}
		switch tok.str {
		case "begincodespacerange":
			fd.readCodespaceRangeBlock(lex)

		case "beginbfchar":
			for {
				srcTok := lex.nextToken()
				if srcTok.kind == tokEOF || (srcTok.kind == tokKeyword && srcTok.str == "endbfchar") {
					break
				}
				dstTok := lex.nextToken()
				srcB, ok1 := readHexBytes(srcTok)
				dstB, ok2 := readHexBytes(dstTok)
				if ok1 && ok2 && len(srcB) > 0 && len(srcB) <= 4 {
					fd.addCodeByteLen(len(srcB))
					key := cmapKey{byteLen: uint8(len(srcB)), code: bytesToUint32(srcB)}
					fd.setToUnicodeMapping(key, decodeCMapTarget(dstB))
				}
			}

		case "begincidchar":
			for {
				srcTok := lex.nextToken()
				if srcTok.kind == tokEOF || (srcTok.kind == tokKeyword && srcTok.str == "endcidchar") {
					break
				}
				cidTok := lex.nextToken()
				if srcB, ok := readHexBytes(srcTok); ok && len(srcB) > 0 && len(srcB) <= 4 && cidTok.kind == tokInt {
					fd.addCodeByteLen(len(srcB))
					c := bytesToUint32(srcB)
					if len(fd.cidRanges) < 65536 {
						fd.cidRanges = append(fd.cidRanges, cidRange{
							byteLen:  uint8(len(srcB)),
							low:      c,
							high:     c,
							cidStart: uint32(cidTok.intVal),
						})
					}
				}
			}

		case "begincidrange":
			for {
				startTok := lex.nextToken()
				if startTok.kind == tokEOF || (startTok.kind == tokKeyword && startTok.str == "endcidrange") {
					break
				}
				endTok := lex.nextToken()
				cidTok := lex.nextToken()
				startB, ok1 := readHexBytes(startTok)
				endB, ok2 := readHexBytes(endTok)
				if ok1 && ok2 && len(startB) > 0 && len(startB) <= 4 && len(endB) == len(startB) && cidTok.kind == tokInt {
					fd.addCodeByteLen(len(startB))
					sCode := bytesToUint32(startB)
					eCode := bytesToUint32(endB)
					if eCode >= sCode && len(fd.cidRanges) < 65536 {
						fd.cidRanges = append(fd.cidRanges, cidRange{
							byteLen:  uint8(len(startB)),
							low:      sCode,
							high:     eCode,
							cidStart: uint32(cidTok.intVal),
						})
					}
				}
			}

		case "beginbfrange":
			for {
				startTok := lex.nextToken()
				if startTok.kind == tokEOF || (startTok.kind == tokKeyword && startTok.str == "endbfrange") {
					break
				}
				endTok := lex.nextToken()
				dstTok := consumeBFRangeTarget()

				startB, ok1 := readHexBytes(startTok)
				endB, ok2 := readHexBytes(endTok)
				if !ok1 || !ok2 || len(startB) == 0 || len(startB) > 4 {
					if dstTok.kind == tokArrayStart {
						discardArray()
					}
					continue
				}
				bLen := uint8(len(startB))
				fd.addCodeByteLen(len(startB))
				sCode := bytesToUint32(startB)
				eCode := bytesToUint32(endB)
				if eCode < sCode || eCode-sCode > 65536 {
					if dstTok.kind == tokArrayStart {
						discardArray()
					}
					continue
				}

				if dstTok.kind == tokHexString {
					base := dstTok.raw
					const maxToUnicodeEntries = 262144
					for code := sCode; code <= eCode; code++ {
						if len(fd.toUnicode) >= maxToUnicodeEntries {
							break
						}
						key := cmapKey{byteLen: bLen, code: code}
						fd.setToUnicodeMapping(key, decodeCMapTarget(incrementCMapBytes(base, int(code-sCode))))
					}
				} else if dstTok.kind == tokArrayStart {
					code := sCode
					const maxToUnicodeEntries = 262144
					for {
						elem := lex.nextToken()
						if elem.kind == tokEOF || elem.kind == tokArrayEnd {
							break
						}
						if code <= eCode && elem.kind == tokHexString && len(fd.toUnicode) < maxToUnicodeEntries {
							fd.setToUnicodeMapping(cmapKey{byteLen: bLen, code: code}, decodeCMapTarget(elem.raw))
						}
						code++
					}
				}
			}
		}
	}
}

func (fd *fontDecoder) addCodeByteLen(n int) {
	if n <= 0 || n > 4 {
		return
	}
	for _, existing := range fd.codeByteLens {
		if existing == n {
			return
		}
	}
	fd.codeByteLens = append(fd.codeByteLens, n)
}

func bytesToUint32(b []byte) uint32 {
	var v uint32
	for _, x := range b {
		v = (v << 8) | uint32(x)
	}
	return v
}

func incrementCMapBytes(base []byte, delta int) []byte {
	if len(base) == 0 || delta == 0 {
		return base
	}
	out := append([]byte(nil), base...)
	if len(out) == 4 {
		hi := binary.BigEndian.Uint16(out[0:2])
		lo := binary.BigEndian.Uint16(out[2:4])
		if hi >= 0xD800 && hi <= 0xDBFF && lo >= 0xDC00 && lo <= 0xDFFF {
			r := utf16.DecodeRune(rune(hi), rune(lo))
			rNext := r + rune(delta)
			if rNext <= 0x10FFFF {
				r1, r2 := utf16.EncodeRune(rNext)
				binary.BigEndian.PutUint16(out[0:2], uint16(r1))
				binary.BigEndian.PutUint16(out[2:4], uint16(r2))
				return out
			}
		}
		// Increment only the trailing 16-bit unit so multi-rune ligature prefixes never carry corruptly.
		binary.BigEndian.PutUint16(out[2:4], lo+uint16(delta))
		return out
	}
	if len(out) == 2 {
		v := binary.BigEndian.Uint16(out) + uint16(delta)
		binary.BigEndian.PutUint16(out, v)
		return out
	}
	carry := delta
	for i := len(out) - 1; i >= 0 && carry > 0; i-- {
		sum := int(out[i]) + carry
		out[i] = byte(sum & 0xFF)
		carry = sum >> 8
	}
	return out
}

func decodeCMapTarget(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b) == 1 {
		if b[0] == 0 {
			return ""
		}
		return string(rune(b[0]))
	}
	if len(b)%2 == 1 {
		padded := make([]byte, len(b)+1)
		copy(padded[1:], b)
		b = padded
	}
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u16 = append(u16, binary.BigEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(u16))
}

func (fd *fontDecoder) matchNextCode(raw []byte, pos int) (int, uint32, string, bool) {
	rem := raw[pos:]
	if len(fd.codespaces) > 0 {
		for _, cs := range fd.codespaces {
			if cs.matches(rem) {
				n := len(cs.low)
				code := bytesToUint32(rem[:n])
				// When both a shorter and longer range could apply, confirm direct map hit if needed.
				if u, ok := fd.toUnicode[cmapKey{byteLen: uint8(n), code: code}]; ok {
					return n, code, u, true
				}
			}
		}
		for _, cs := range fd.codespaces {
			if cs.matches(rem) {
				n := len(cs.low)
				return n, bytesToUint32(rem[:n]), "", false
			}
		}
	}
	if len(fd.codeByteLens) > 1 {
		for _, n := range fd.codeByteLens {
			if n <= len(rem) {
				code := bytesToUint32(rem[:n])
				if u, ok := fd.toUnicode[cmapKey{byteLen: uint8(n), code: code}]; ok {
					return n, code, u, true
				}
			}
		}
		n := fd.codeByteLens[0]
		for _, candidate := range fd.codeByteLens[1:] {
			if candidate < n {
				n = candidate
			}
		}
		if n > len(rem) {
			n = len(rem)
		}
		code := bytesToUint32(rem[:n])
		u, ok := fd.toUnicode[cmapKey{byteLen: uint8(n), code: code}]
		return n, code, u, ok
	}
	n := 1
	if len(fd.codeByteLens) == 1 {
		n = fd.codeByteLens[0]
	} else if fd.isTwoByte {
		n = 2
	}
	if n > len(rem) {
		n = len(rem)
	}
	code := bytesToUint32(rem[:n])
	if len(fd.toUnicode) > 0 {
		if u, ok := fd.toUnicode[cmapKey{byteLen: uint8(n), code: code}]; ok {
			return n, code, u, true
		}
	}
	return n, code, "", false
}

// DecodeStringDetailed decodes PDF character codes and returns:
// - Unicode text,
// - horizontal displacement in unscaled-rotated text space (incorporating Tc, Tw on 1-byte 0x20, fontSize, and hScale),
// - decoded glyph code count.
func (fd *fontDecoder) DecodeStringDetailed(raw []byte, charSpace, wordSpace, fontSize, hScale float64) (string, float64, int) {
	if len(raw) == 0 {
		return "", 0, 0
	}
	scaleX := hScale / 100.0
	var b strings.Builder
	b.Grow(len(raw))
	var advance float64
	glyphCount := 0
	var pendingHighSurrogate uint16

	flushSurrogate := func() {
		if pendingHighSurrogate != 0 {
			b.WriteRune(rune(pendingHighSurrogate))
			pendingHighSurrogate = 0
		}
	}

	if fd.predefinedUTF8 && len(fd.toUnicode) == 0 {
		s := string(raw)
		if !utf8.ValidString(s) {
			s = strings.ToValidUTF8(s, "")
		}
		for _, r := range s {
			glyphCount++
			b.WriteRune(r)
			w := fd.defaultWidth
			if r >= 0 && r < 256 && fd.hasFastWidth[r] {
				w = fd.fastWidths[r]
			} else if gw, ok := fd.widths[uint32(r)]; ok {
				w = gw
			}
			ws := 0.0
			if r == ' ' {
				ws = wordSpace
			}
			advance += ((w/1000.0)*fontSize + charSpace + ws) * scaleX
		}
		return b.String(), advance, glyphCount
	}

	if fd.predefinedCJK != nil && len(fd.toUnicode) == 0 && len(raw) > 0 {
		if decoded, err := fd.predefinedCJK.NewDecoder().Bytes(raw); err == nil && len(decoded) > 0 {
			for i := 0; i < len(raw); {
				codeLen, code, _, _ := fd.matchNextCode(raw, i)
				i += codeLen
				glyphCount++
				cid := fd.lookupCID(codeLen, code)
				w := fd.defaultWidth
				if fd.isVertical {
					if fd.verticalDefaultW > 0 {
						w = fd.verticalDefaultW
					}
					if vw, ok := fd.verticalWidths[cid]; ok {
						w = vw
					}
				} else if gw, ok := fd.widths[cid]; ok {
					w = gw
				}
				ws := 0.0
				if codeLen == 1 && code == 0x20 {
					ws = wordSpace
				}
				advance += ((w/1000.0)*fontSize + charSpace + ws) * scaleX
			}
			return decomposeCompatibilityLigatures(string(decoded)), advance, glyphCount
		}
	}

	for i := 0; i < len(raw); {
		codeLen, code, uniStr, hasUni := fd.matchNextCode(raw, i)
		i += codeLen
		glyphCount++
		cid := fd.lookupCID(codeLen, code)

		if hasUni {
			flushSurrogate()
			b.WriteString(uniStr)
		} else if fd.isTwoByte {
			if fd.predefinedUTF16 && codeLen == 2 {
				u := uint16(code)
				if u >= 0xD800 && u <= 0xDBFF {
					flushSurrogate()
					pendingHighSurrogate = u
				} else if u >= 0xDC00 && u <= 0xDFFF && pendingHighSurrogate != 0 {
					r := utf16.Decode([]uint16{pendingHighSurrogate, u})
					for _, ch := range r {
						b.WriteRune(ch)
					}
					pendingHighSurrogate = 0
				} else {
					flushSurrogate()
					if u != 0 {
						b.WriteRune(rune(u))
					}
				}
			}
			// Do not fall back to single-byte WinAnsi for Type0 fonts without /ToUnicode.
		} else if code < 256 && fd.singleByteMap[code] != "" {
			b.WriteString(fd.singleByteMap[code])
		} else if !(code < 256 && fd.singleByteUnmapped[code]) && code >= 0x20 && code < 0x7f {
			b.WriteByte(byte(code))
		}

		w := fd.defaultWidth
		if fd.isVertical {
			if fd.verticalDefaultW > 0 {
				w = fd.verticalDefaultW
			}
			if vw, ok := fd.verticalWidths[cid]; ok {
				w = vw
			}
		} else if cid < 256 && fd.hasFastWidth[cid] {
			w = fd.fastWidths[cid]
		} else if gw, ok := fd.widths[cid]; ok {
			w = gw
		}
		ws := 0.0
		if (codeLen == 1 && code == 0x20) || (fd.hasSpaceCode && code == fd.spaceCode) {
			ws = wordSpace
		}
		advance += ((w/1000.0)*fontSize + charSpace + ws) * scaleX
	}
	flushSurrogate()
	return decomposeCompatibilityLigatures(b.String()), advance, glyphCount
}

func decomposeCompatibilityLigatures(s string) string {
	hasLig := false
	for _, r := range s {
		if r >= 0xFB00 && r <= 0xFB06 {
			hasLig = true
			break
		}
	}
	if !hasLig {
		return s
	}
	var out strings.Builder
	out.Grow(len(s) + 4)
	for _, r := range s {
		switch r {
		case '\uFB00':
			out.WriteString("ff")
		case '\uFB01':
			out.WriteString("fi")
		case '\uFB02':
			out.WriteString("fl")
		case '\uFB03':
			out.WriteString("ffi")
		case '\uFB04':
			out.WriteString("ffl")
		case '\uFB05', '\uFB06':
			out.WriteString("st")
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

func parseType3YExtent(doc *Document, dict Dict, b, d, f float64) (float64, float64, bool) {
	if doc == nil || dict == nil {
		return 0, 0, false
	}
	const maxType3Extent = 10.0
	evalBox := func(llx, lly, urx, ury float64) (float64, float64, bool) {
		ys := [4]float64{
			b*llx + d*lly + f,
			b*urx + d*lly + f,
			b*llx + d*ury + f,
			b*urx + d*ury + f,
		}
		lo, hi := ys[0], ys[0]
		for _, y := range ys[1:] {
			if y < lo {
				lo = y
			}
			if y > hi {
				hi = y
			}
		}
		if math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsNaN(hi) || math.IsInf(hi, 0) || hi <= lo {
			return 0, 0, false
		}
		if lo < -maxType3Extent {
			lo = -maxType3Extent
		}
		if hi > maxType3Extent {
			hi = maxType3Extent
		}
		return lo, hi, true
	}

	// Prefer /CharProcs d1 glyph union when complete, bounded to 64 glyphs; fall back to /FontBBox.
	if procs, ok := AsDict(doc.Resolve(dict.Get("CharProcs"))); ok && len(procs) > 0 {
		var hasUnion bool
		var u [4]float64
		count := 0
		for _, val := range procs {
			if count >= 64 {
				break
			}
			count++
			stm, ok := AsStream(doc.Resolve(val))
			if !ok || stm == nil {
				continue
			}
			raw, err := doc.DecodeStream(stm)
			if err != nil || len(raw) == 0 {
				continue
			}
			if len(raw) > 4096 {
				raw = raw[:4096]
			}
			if box, dok := parseType3D1Box(raw); dok {
				if !hasUnion {
					u = box
					hasUnion = true
				} else {
					u[0] = math.Min(u[0], box[0])
					u[1] = math.Min(u[1], box[1])
					u[2] = math.Max(u[2], box[2])
					u[3] = math.Max(u[3], box[3])
				}
			}
		}
		if hasUnion {
			if lo, hi, ok := evalBox(u[0], u[1], u[2], u[3]); ok {
				return lo, hi, true
			}
		}
	}

	if fbArr, ok := AsArray(doc.Resolve(dict.Get("FontBBox"))); ok && len(fbArr) >= 4 {
		var nums [4]float64
		valid := true
		for i := 0; i < 4; i++ {
			v, ok := AsFloat(doc.Resolve(fbArr[i]))
			if !ok {
				valid = false
				break
			}
			nums[i] = v
		}
		if valid {
			return evalBox(math.Min(nums[0], nums[2]), math.Min(nums[1], nums[3]), math.Max(nums[0], nums[2]), math.Max(nums[1], nums[3]))
		}
	}
	return 0, 0, false
}

func parseType3D1Box(raw []byte) ([4]float64, bool) {
	var box [4]float64
	lex := newLexer(raw, 0)
	var ops [6]float64
	for i := 0; i < 6; i++ {
		tok := lex.nextToken()
		switch tok.kind {
		case tokInt:
			ops[i] = float64(tok.intVal)
		case tokFloat:
			if math.IsNaN(tok.fltVal) || math.IsInf(tok.fltVal, 0) {
				return box, false
			}
			ops[i] = tok.fltVal
		default:
			return box, false
		}
	}
	opTok := lex.nextToken()
	if opTok.kind != tokKeyword || opTok.str != "d1" {
		return box, false
	}
	llx, lly, urx, ury := ops[2], ops[3], ops[4], ops[5]
	return [4]float64{math.Min(llx, urx), math.Min(lly, ury), math.Max(llx, urx), math.Max(lly, ury)}, true
}

// DecodeString decodes raw PDF glyph codes into Unicode text and reports total glyph advance in 1/1000 em units.
func (fd *fontDecoder) DecodeString(raw []byte) (string, float64) {
	txt, adv, _ := fd.DecodeStringDetailed(raw, 0, 0, 1000, 100)
	return txt, adv
}

func (fd *fontDecoder) SpaceWidth() float64 {
	if fd.hasSpaceCode {
		if w, ok := fd.widths[fd.spaceCode]; ok && w > 0 {
			return w
		}
	}
	if !fd.isTwoByte || fd.predefinedUTF16 || fd.predefinedUTF8 {
		if w, ok := fd.widths[0x20]; ok && w > 0 {
			return w
		}
	}
	if fd.isTwoByte {
		return 280
	}
	return 278
}
