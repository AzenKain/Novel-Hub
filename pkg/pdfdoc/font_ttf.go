package pdfdoc

import (
	"encoding/binary"
	"unicode/utf16"
)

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
		if gid == 0 || r == 0 || (utf16.IsSurrogate(r) && r > 0xFFFF) {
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
