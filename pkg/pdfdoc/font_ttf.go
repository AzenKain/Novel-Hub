package pdfdoc

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// macStandardGlyphNames is the 258-entry OpenType/TrueType standard Macintosh glyph ordering (post v1.0 / v2.0).
var macStandardGlyphNames = [258]string{
	".notdef", ".null", "nonmarkingreturn", "space", "exclam", "quotedbl", "numbersign", "dollar",
	"percent", "ampersand", "quotesingle", "parenleft", "parenright", "asterisk", "plus", "comma",
	"hyphen", "period", "slash", "zero", "one", "two", "three", "four",
	"five", "six", "seven", "eight", "nine", "colon", "semicolon", "less",
	"equal", "greater", "question", "at", "A", "B", "C", "D",
	"E", "F", "G", "H", "I", "J", "K", "L",
	"M", "N", "O", "P", "Q", "R", "S", "T",
	"U", "V", "W", "X", "Y", "Z", "bracketleft", "backslash",
	"bracketright", "asciicircum", "underscore", "grave", "a", "b", "c", "d",
	"e", "f", "g", "h", "i", "j", "k", "l",
	"m", "n", "o", "p", "q", "r", "s", "t",
	"u", "v", "w", "x", "y", "z", "braceleft", "bar",
	"braceright", "asciitilde", "Adieresis", "Aring", "Ccedilla", "Eacute", "Ntilde", "Odieresis",
	"Udieresis", "aacute", "agrave", "acircumflex", "adieresis", "atilde", "aring", "ccedilla",
	"eacute", "egrave", "ecircumflex", "edieresis", "iacute", "igrave", "icircumflex", "idieresis",
	"ntilde", "oacute", "ograve", "ocircumflex", "odieresis", "otilde", "uacute", "ugrave",
	"ucircumflex", "udieresis", "dagger", "degree", "cent", "sterling", "section", "bullet",
	"paragraph", "germandbls", "registered", "copyright", "trademark", "acute", "dieresis", "notequal",
	"AE", "Oslash", "infinity", "plusminus", "lessequal", "greaterequal", "yen", "mu",
	"partialdiff", "summation", "product", "pi", "integral", "ordfeminine", "ordmasculine", "Omega",
	"ae", "oslash", "questiondown", "exclamdown", "logicalnot", "radical", "florin", "approxequal",
	"Delta", "guillemotleft", "guillemotright", "ellipsis", "nonbreakingspace", "Agrave", "Atilde", "Otilde",
	"OE", "oe", "endash", "emdash", "quotedblleft", "quotedblright", "quoteleft", "quoteright",
	"divide", "lozenge", "ydieresis", "Ydieresis", "fraction", "currency", "guilsinglleft", "guilsinglright",
	"fi", "fl", "daggerdbl", "periodcentered", "quotesinglbase", "quotedblbase", "perthousand", "Acircumflex",
	"Ecircumflex", "Aacute", "Edieresis", "Egrave", "Iacute", "Icircumflex", "Idieresis", "Igrave",
	"Oacute", "Ocircumflex", "apple", "Ograve", "Uacute", "Ucircumflex", "Ugrave", "dotlessi",
	"circumflex", "tilde", "macron", "breve", "dotaccent", "ring", "cedilla", "hungarumlaut",
	"ogonek", "caron", "Lslash", "lslash", "Scaron", "scaron", "Zcaron", "zcaron",
	"brokenbar", "Eth", "eth", "Yacute", "yacute", "Thorn", "thorn", "minus",
	"multiply", "onesuperior", "twosuperior", "threesuperior", "onehalf", "onequarter", "threequarters", "franc",
	"Gbreve", "gbreve", "Idotaccent", "Scedilla", "scedilla", "Cacute", "cacute", "Ccaron",
	"ccaron", "dcroat",
}

func findSFNTTable(ttf []byte, tag string) ([]byte, bool) {
	if len(ttf) < 12 || len(tag) != 4 {
		return nil, false
	}
	numTables := int(binary.BigEndian.Uint16(ttf[4:6]))
	if numTables <= 0 || len(ttf) < 12+numTables*16 {
		return nil, false
	}
	for i := 0; i < numTables; i++ {
		rec := ttf[12+i*16:]
		if string(rec[0:4]) == tag {
			off := uint64(binary.BigEndian.Uint32(rec[8:12]))
			length := uint64(binary.BigEndian.Uint32(rec[12:16]))
			if off > uint64(len(ttf)) || length > uint64(len(ttf))-off {
				return nil, false
			}
			return ttf[off : off+length], true
		}
	}
	return nil, false
}

type ttfCmapSubtable struct {
	plat   uint16
	enc    uint16
	fmtID  uint16
	raw    []byte
	segCnt int
}

func parseTTFCmapSubtables(ttf []byte) ([]ttfCmapSubtable, *ttfCmapSubtable) {
	cmap, ok := findSFNTTable(ttf, "cmap")
	if !ok || len(cmap) < 4 {
		return nil, nil
	}
	numSub := int(binary.BigEndian.Uint16(cmap[2:4]))
	if numSub <= 0 || 4+numSub*8 > len(cmap) {
		return nil, nil
	}
	subs := make([]ttfCmapSubtable, 0, numSub)
	bestScore := -1
	bestIdx := -1
	for i := 0; i < numSub; i++ {
		rec := cmap[4+i*8:]
		plat := binary.BigEndian.Uint16(rec[0:2])
		enc := binary.BigEndian.Uint16(rec[2:4])
		off := binary.BigEndian.Uint32(rec[4:8])
		if int(off)+4 > len(cmap) {
			continue
		}
		subSlice := cmap[off:]
		fmtID := binary.BigEndian.Uint16(subSlice[0:2])
		segCnt := 0
		if fmtID == 4 && len(subSlice) >= 16 {
			segCnt = int(binary.BigEndian.Uint16(subSlice[6:8])) / 2
		}
		subs = append(subs, ttfCmapSubtable{
			plat:   plat,
			enc:    enc,
			fmtID:  fmtID,
			raw:    subSlice,
			segCnt: segCnt,
		})
		score := -1
		switch {
		case plat == 3 && enc == 10 && fmtID == 12:
			score = 100
		case plat == 0 && enc == 4 && fmtID == 12:
			score = 95
		case plat == 3 && enc == 1 && fmtID == 4:
			score = 80
		case plat == 0 && enc == 3 && fmtID == 4:
			score = 75
		case plat == 0 && fmtID == 12:
			score = 65
		case plat == 0 && fmtID == 4:
			score = 60
		case plat == 0 && fmtID == 6:
			score = 55
		case plat == 0 && fmtID == 0:
			score = 50
		}
		if score > bestScore {
			bestScore = score
			bestIdx = len(subs) - 1
		}
	}
	var uniSub *ttfCmapSubtable
	if bestIdx >= 0 {
		uniSub = &subs[bestIdx]
	}
	return subs, uniSub
}

func (s *ttfCmapSubtable) lookupGID(code uint32) uint16 {
	if s == nil || len(s.raw) < 4 {
		return 0
	}
	switch s.fmtID {
	case 0:
		if len(s.raw) < 262 || code > 255 {
			return 0
		}
		return uint16(s.raw[6+code])
	case 4:
		if code > 0xFFFF || len(s.raw) < 16 || s.segCnt <= 0 {
			return 0
		}
		segCountX2 := s.segCnt * 2
		endCodesOff := 14
		startCodesOff := endCodesOff + segCountX2 + 2
		idDeltaOff := startCodesOff + segCountX2
		idRangeOff := idDeltaOff + segCountX2
		if idRangeOff+segCountX2 > len(s.raw) {
			return 0
		}
		// Binary search on endCode array (segments are sorted ascending by endCode).
		lo, hi := 0, s.segCnt-1
		seg := -1
		for lo <= hi {
			mid := (lo + hi) / 2
			endCode := uint32(binary.BigEndian.Uint16(s.raw[endCodesOff+mid*2:]))
			if code <= endCode {
				seg = mid
				hi = mid - 1
			} else {
				lo = mid + 1
			}
		}
		if seg < 0 {
			return 0
		}
		startCode := uint32(binary.BigEndian.Uint16(s.raw[startCodesOff+seg*2:]))
		if code < startCode || startCode == 0xFFFF {
			return 0
		}
		delta := int16(binary.BigEndian.Uint16(s.raw[idDeltaOff+seg*2:]))
		roPos := idRangeOff + seg*2
		ro := int(binary.BigEndian.Uint16(s.raw[roPos:]))
		if ro == 0 {
			return uint16(int32(code) + int32(delta))
		}
		glyphBytePos := roPos + ro + int(code-startCode)*2
		if glyphBytePos+2 > len(s.raw) {
			return 0
		}
		gid := binary.BigEndian.Uint16(s.raw[glyphBytePos:])
		if gid == 0 {
			return 0
		}
		return uint16(int32(gid) + int32(delta))
	case 6:
		if len(s.raw) < 10 {
			return 0
		}
		firstCode := uint32(binary.BigEndian.Uint16(s.raw[6:8]))
		entryCount := uint32(binary.BigEndian.Uint16(s.raw[8:10]))
		if code < firstCode || code >= firstCode+entryCount {
			return 0
		}
		off := 10 + int(code-firstCode)*2
		if off+2 > len(s.raw) {
			return 0
		}
		return binary.BigEndian.Uint16(s.raw[off : off+2])
	case 12:
		if len(s.raw) < 16 {
			return 0
		}
		nGroups := int(binary.BigEndian.Uint32(s.raw[12:16]))
		if nGroups <= 0 || 16+nGroups*12 > len(s.raw) {
			return 0
		}
		lo, hi := 0, nGroups-1
		for lo <= hi {
			mid := (lo + hi) / 2
			rec := s.raw[16+mid*12:]
			sChar := binary.BigEndian.Uint32(rec[0:4])
			eChar := binary.BigEndian.Uint32(rec[4:8])
			if code < sChar {
				hi = mid - 1
			} else if code > eChar {
				lo = mid + 1
			} else {
				sGID := binary.BigEndian.Uint32(rec[8:12])
				gid32 := sGID + (code - sChar)
				if gid32 > 0xFFFF {
					return 0
				}
				return uint16(gid32)
			}
		}
	}
	return 0
}

// parseTTFPostNames parses TrueType 'post' v1.0/v2.0 glyph names, repairing ScanSoft's swapped [0,0,0,n] header.
func parseTTFPostNames(ttf []byte) (version uint32, names []string, ok bool) {
	post, found := findSFNTTable(ttf, "post")
	if !found || len(post) < 32 {
		return 0, nil, false
	}
	ver := binary.BigEndian.Uint32(post[0:4])
	if post[0] == 0 && post[1] == 0 && post[2] == 0 && post[3] >= 1 && post[3] <= 3 {
		ver = uint32(post[3]) << 16
	}
	switch ver {
	case 0x00010000:
		out := make([]string, len(macStandardGlyphNames))
		copy(out, macStandardGlyphNames[:])
		return ver, out, true
	case 0x00020000:
		if len(post) < 34 {
			return ver, nil, false
		}
		numGlyphs := int(binary.BigEndian.Uint16(post[32:34]))
		if numGlyphs <= 0 || 34+numGlyphs*2 > len(post) {
			return ver, nil, false
		}
		var custom []string
		pos := 34 + numGlyphs*2
		for pos < len(post) {
			n := int(post[pos])
			pos++
			if pos+n > len(post) {
				break
			}
			custom = append(custom, string(post[pos:pos+n]))
			pos += n
		}
		out := make([]string, numGlyphs)
		for g := 0; g < numGlyphs; g++ {
			idx := int(binary.BigEndian.Uint16(post[34+g*2 : 36+g*2]))
			if idx < len(macStandardGlyphNames) {
				out[g] = macStandardGlyphNames[idx]
			} else if customIdx := idx - len(macStandardGlyphNames); customIdx < len(custom) {
				out[g] = custom[customIdx]
			}
		}
		return ver, out, true
	default:
		return ver, nil, false
	}
}

func hmtxWidthAt(widths []float64, gid uint16) float64 {
	if len(widths) == 0 {
		return 0
	}
	if int(gid) >= len(widths) {
		return widths[len(widths)-1]
	}
	return widths[gid]
}

func isSubsetFontName(baseFont string) bool {
	name := strings.TrimSpace(strings.TrimPrefix(baseFont, "/"))
	return len(name) > 7 && name[6] == '+' && stripFontSubsetPrefix(name) != name
}

func (fd *fontDecoder) tryPopulateFromEmbeddedTTF(doc *Document, type0Dict Dict) {
	if doc == nil || type0Dict == nil {
		return
	}
	descArr, ok := AsArray(doc.Resolve(type0Dict.Get("DescendantFonts")))
	if !ok || len(descArr) == 0 {
		return
	}
	cidFont, ok := AsDict(doc.Resolve(descArr[0]))
	if !ok || cidFont == nil {
		return
	}
	if fDescObj := cidFont.Get("FontDescriptor"); fDescObj != nil {
		fDesc, ok := AsDict(doc.Resolve(fDescObj))
		if !ok || fDesc == nil {
			return
		}
		ff2Obj := fDesc.Get("FontFile2")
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
		gidToRune := parseTTFCmapGIDToRune(ttfBytes)
		gidWidths := parseTTFHmtxWidths(ttfBytes)

		var cidToGID []uint16
		if ctgObj := cidFont.Get("CIDToGIDMap"); ctgObj != nil {
			if ctgStm, ok := AsStream(doc.Resolve(ctgObj)); ok && ctgStm != nil {
				if rawCTG, err := doc.DecodeStream(ctgStm); err == nil && len(rawCTG) >= 2 {
					count := len(rawCTG) / 2
					if count > 65536 {
						count = 65536
					}
					cidToGID = make([]uint16, count)
					for i := 0; i < count; i++ {
						cidToGID[i] = binary.BigEndian.Uint16(rawCTG[i*2 : i*2+2])
					}
				}
			}
		}

		if len(gidToRune) > 0 {
			if fd.toUnicode == nil {
				fd.toUnicode = make(map[cmapKey]string, len(gidToRune))
			}
			if len(cidToGID) > 0 {
				for cid, gid := range cidToGID {
					if gid == 0 {
						continue
					}
					if r, ok := gidToRune[gid]; ok {
						fd.setToUnicodeMapping(cmapKey{byteLen: 2, code: uint32(cid)}, string(r))
					}
				}
			} else {
				for gid, r := range gidToRune {
					if gid == 0 {
						continue
					}
					fd.setToUnicodeMapping(cmapKey{byteLen: 2, code: uint32(gid)}, string(r))
				}
			}
		}

		if len(gidWidths) > 0 {
			if len(cidToGID) > 0 {
				for cid, gid := range cidToGID {
					if _, exists := fd.widths[uint32(cid)]; !exists {
						if int(gid) < len(gidWidths) {
							fd.widths[uint32(cid)] = gidWidths[gid]
						}
					}
				}
			} else {
				for gid, w := range gidWidths {
					if _, exists := fd.widths[uint32(gid)]; !exists {
						fd.widths[uint32(gid)] = w
					}
				}
			}
		}
	}
}

func parseTTFCmapGIDToRune(ttf []byte) map[uint16]rune {
	if len(ttf) < 12 {
		return nil
	}
	numTables := int(binary.BigEndian.Uint16(ttf[4:6]))
	if numTables <= 0 || len(ttf) < 12+numTables*16 {
		return nil
	}

	var cmapOff, cmapLen uint32
	for i := 0; i < numTables; i++ {
		rec := ttf[12+i*16:]
		if string(rec[0:4]) == "cmap" {
			cmapOff = binary.BigEndian.Uint32(rec[8:12])
			cmapLen = binary.BigEndian.Uint32(rec[12:16])
			break
		}
	}
	if cmapLen < 4 || uint64(cmapOff)+4 > uint64(len(ttf)) {
		return nil
	}
	cmap := ttf[cmapOff:]
	if uint64(cmapLen) < uint64(len(cmap)) {
		cmap = cmap[:cmapLen]
	}

	numSub := int(binary.BigEndian.Uint16(cmap[2:4]))
	if numSub <= 0 || 4+numSub*8 > len(cmap) {
		return nil
	}

	bestScore := -1
	var bestOff uint32
	for i := 0; i < numSub; i++ {
		sub := cmap[4+i*8:]
		plat := binary.BigEndian.Uint16(sub[0:2])
		enc := binary.BigEndian.Uint16(sub[2:4])
		off := binary.BigEndian.Uint32(sub[4:8])
		if int(off)+2 > len(cmap) {
			continue
		}
		fmtID := binary.BigEndian.Uint16(cmap[off : off+2])
		score := -1
		switch {
		case plat == 3 && enc == 10 && fmtID == 12:
			score = 100
		case plat == 0 && enc == 4 && fmtID == 12:
			score = 95
		case plat == 3 && enc == 1 && fmtID == 4:
			score = 80
		case plat == 0 && enc == 3 && fmtID == 4:
			score = 75
		case plat == 0 && fmtID == 4:
			score = 60
		case plat == 0 && fmtID == 12:
			score = 65
		}
		if score > bestScore {
			bestScore = score
			bestOff = off
		}
	}
	if bestScore < 0 || int(bestOff)+4 > len(cmap) {
		return nil
	}

	sub := cmap[bestOff:]
	fmtID := binary.BigEndian.Uint16(sub[0:2])
	out := make(map[uint16]rune)
	record := func(gid uint16, r rune) {
		if gid == 0 || r == 0 || utf16.IsSurrogate(r) {
			return
		}
		if existing, exists := out[gid]; !exists || r < existing {
			out[gid] = r
		}
	}

	switch fmtID {
	case 4:
		if len(sub) < 16 {
			return nil
		}
		segCountX2 := int(binary.BigEndian.Uint16(sub[6:8]))
		segCount := segCountX2 / 2
		endCodesOff := 14
		startCodesOff := endCodesOff + segCountX2 + 2
		idDeltaOff := startCodesOff + segCountX2
		idRangeOff := idDeltaOff + segCountX2
		if idRangeOff+segCountX2 > len(sub) {
			return nil
		}
		for s := 0; s < segCount; s++ {
			endCode := uint32(binary.BigEndian.Uint16(sub[endCodesOff+s*2:]))
			startCode := uint32(binary.BigEndian.Uint16(sub[startCodesOff+s*2:]))
			if startCode == 0xFFFF {
				break
			}
			delta := int16(binary.BigEndian.Uint16(sub[idDeltaOff+s*2:]))
			roPos := idRangeOff + s*2
			ro := int(binary.BigEndian.Uint16(sub[roPos:]))
			for c := startCode; c <= endCode && len(out) < 65536; c++ {
				var gid uint16
				if ro == 0 {
					gid = uint16(int32(c) + int32(delta))
				} else {
					glyphBytePos := roPos + ro + int(c-startCode)*2
					if glyphBytePos+2 > len(sub) {
						break
					}
					gid = binary.BigEndian.Uint16(sub[glyphBytePos:])
					if gid != 0 {
						gid = uint16(int32(gid) + int32(delta))
					}
				}
				record(gid, rune(c))
			}
		}

	case 12:
		if len(sub) < 16 {
			return nil
		}
		nGroups := int(binary.BigEndian.Uint32(sub[12:16]))
		if nGroups <= 0 || 16+nGroups*12 > len(sub) {
			return nil
		}
		for g := 0; g < nGroups && len(out) < 65536; g++ {
			rec := sub[16+g*12:]
			sChar := binary.BigEndian.Uint32(rec[0:4])
			eChar := binary.BigEndian.Uint32(rec[4:8])
			sGID := binary.BigEndian.Uint32(rec[8:12])
			for c := sChar; c <= eChar && len(out) < 65536; c++ {
				gid32 := sGID + (c - sChar)
				if gid32 <= 0xFFFF && c <= 0x10FFFF {
					record(uint16(gid32), rune(c))
				}
			}
		}
	}
	return out
}

func parseTTFHmtxWidths(ttf []byte) []float64 {
	if len(ttf) < 12 {
		return nil
	}
	numTables := int(binary.BigEndian.Uint16(ttf[4:6]))
	if numTables <= 0 || len(ttf) < 12+numTables*16 {
		return nil
	}

	var headOff, headLen, hheaOff, hheaLen, hmtxOff, hmtxLen uint32
	for i := 0; i < numTables; i++ {
		rec := ttf[12+i*16:]
		tag := string(rec[0:4])
		off := binary.BigEndian.Uint32(rec[8:12])
		length := binary.BigEndian.Uint32(rec[12:16])
		switch tag {
		case "head":
			headOff, headLen = off, length
		case "hhea":
			hheaOff, hheaLen = off, length
		case "hmtx":
			hmtxOff, hmtxLen = off, length
		}
	}
	if headLen < 20 || hheaLen < 36 || hmtxLen < 4 {
		return nil
	}
	if uint64(headOff)+20 > uint64(len(ttf)) || uint64(hheaOff)+36 > uint64(len(ttf)) || uint64(hmtxOff)+uint64(hmtxLen) > uint64(len(ttf)) {
		return nil
	}
	unitsPerEm := binary.BigEndian.Uint16(ttf[headOff+18 : headOff+20])
	if unitsPerEm == 0 {
		return nil
	}
	numHMetrics := int(binary.BigEndian.Uint16(ttf[hheaOff+34 : hheaOff+36]))
	if numHMetrics <= 0 {
		return nil
	}
	maxAvail := int(hmtxLen / 4)
	if numHMetrics > maxAvail {
		numHMetrics = maxAvail
	}
	if numHMetrics > 65536 {
		numHMetrics = 65536
	}
	widths := make([]float64, numHMetrics)
	hmtx := ttf[hmtxOff : hmtxOff+hmtxLen]
	scale := 1000.0 / float64(unitsPerEm)
	for i := 0; i < numHMetrics; i++ {
		adv := binary.BigEndian.Uint16(hmtx[i*4 : i*4+2])
		widths[i] = float64(adv) * scale
	}
	return widths
}
