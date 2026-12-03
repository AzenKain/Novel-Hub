package pdfdoc

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type xrefKind int

const (
	xrefFree xrefKind = iota + 1
	xrefUncompressed
	xrefCompressed
)

type xrefEntry struct {
	kind   xrefKind
	offset int64 // byte offset (type 1) or ObjStm number (type 2)
	gen    int   // gen (type 1) or index inside ObjStm (type 2)
}

var objHeaderRE = regexp.MustCompile(`(?m)(?:^|[\r\n])\s*(\d+)\s+(\d+)\s+obj\b`)

type xrefTable struct {
	entries     map[int]xrefEntry
	trailer     Dict
	revisions   int
	fromScan    bool
	setAside    map[int]bool
	shiftedEnds map[int]bool
	located     map[int]xrefEntry
}

func looksLikeObj1Header(data []byte, offset int64) bool {
	if offset < 0 || int(offset) >= len(data) {
		return false
	}
	lex := newLexer(data, int(offset))
	t0 := lex.nextToken()
	t1 := lex.nextToken()
	t2 := lex.nextToken()
	return t0.kind == tokInt && t0.intVal == 1 && t1.kind == tokInt && t2.kind == tokKeyword && t2.str == "obj"
}

func (t *xrefTable) markSetAside(objNum int) {
	if objNum == 0 {
		return
	}
	if t.setAside == nil {
		t.setAside = make(map[int]bool)
	}
	t.setAside[objNum] = true
}

func (t *xrefTable) markShiftedEnd(count int) {
	if count <= 0 {
		return
	}
	if t.shiftedEnds == nil {
		t.shiftedEnds = make(map[int]bool)
	}
	t.shiftedEnds[count] = true
}

func findHeaderOffset(data []byte) int64 {
	limit := len(data)
	if limit > 1024 {
		limit = 1024
	}
	if idx := bytes.Index(data[:limit], []byte("%PDF-")); idx > 0 {
		return int64(idx)
	}
	return 0
}

func resolveXRefOffset(data []byte, headerOff, rawOff int64) int64 {
	if rawOff < 0 {
		return -1
	}
	if headerOff > 0 {
		adj := headerOff + rawOff
		if adj >= 0 && adj < int64(len(data)) {
			if bytes.HasPrefix(bytes.TrimLeft(data[adj:], " \t\r\n"), []byte("xref")) || looksLikeObjHeader(data, adj) {
				return adj
			}
		}
	}
	if rawOff < int64(len(data)) {
		return rawOff
	}
	return -1
}

func looksLikeObjHeader(data []byte, offset int64) bool {
	if offset < 0 || offset >= int64(len(data)) {
		return false
	}
	lex := newLexer(data, int(offset))
	t0 := lex.nextToken()
	t1 := lex.nextToken()
	t2 := lex.nextToken()
	return t0.kind == tokInt && t1.kind == tokInt && t2.kind == tokKeyword && t2.str == "obj"
}

func loadXRefAndTrailer(data []byte, limits Limits, budget *budgetTracker) (*xrefTable, error) {
	tbl := &xrefTable{
		entries: make(map[int]xrefEntry),
	}
	headerOff := findHeaderOffset(data)

	startOffset, ok := findStartXRef(data)
	if ok {
		resolvedOff := resolveXRefOffset(data, headerOff, startOffset)
		if resolvedOff >= 0 && int(resolvedOff) < len(data) {
			if err := parseXRefChain(data, resolvedOff, headerOff, tbl, limits, budget); err == nil && len(tbl.entries) > 0 && tbl.trailer != nil {
				fillXRefGaps(data, tbl, limits)
				return tbl, nil
			}
		}
	}

	// Fallback repair mode: scan entire file for "N G obj" headers and last trailer/XRef dict.
	return repairXRefByScan(data, limits, budget)
}

func findStartXRef(data []byte) (int64, bool) {
	tailStart := len(data) - 2048
	if tailStart < 0 {
		tailStart = 0
	}
	idx := bytes.LastIndex(data[tailStart:], []byte("startxref"))
	if idx < 0 {
		idx = bytes.LastIndex(data, []byte("startxref"))
		if idx < 0 {
			return 0, false
		}
		tailStart = 0
	}
	lex := newLexer(data, tailStart+idx+len("startxref"))
	tok := lex.nextToken()
	if tok.kind != tokInt {
		return 0, false
	}
	return tok.intVal, true
}

func parseXRefChain(data []byte, offset, headerOff int64, tbl *xrefTable, limits Limits, budget *budgetTracker) error {
	visited := make(map[int64]bool)
	curOffset := offset

	for curOffset >= 0 && curOffset < int64(len(data)) {
		if visited[curOffset] {
			break
		}
		visited[curOffset] = true
		tbl.revisions++

		lex := newLexer(data, int(curOffset))
		tok := lex.nextToken()

		var stepTrailer Dict
		if tok.kind == tokKeyword && tok.str == "xref" {
			tr, classicFree, err := parseClassicXRef(data, lex, headerOff, tbl, limits)
			if err != nil {
				return err
			}
			stepTrailer = tr

			// Hybrid PDFs (PDF 1.5) may specify /XRefStm alongside classic xref; allow /XRefStm
			// to fill compressed/uncompressed entries for objects marked free ('f') in this table.
			if xrefStmOff, ok := tr.GetInt("XRefStm"); ok && xrefStmOff > 0 {
				resolvedStmOff := resolveXRefOffset(data, headerOff, xrefStmOff)
				if resolvedStmOff >= 0 && !visited[resolvedStmOff] {
					visited[resolvedStmOff] = true
					_, _ = parseXRefStreamAt(data, resolvedStmOff, headerOff, tbl, limits, budget, classicFree)
				}
			}
		} else {
			tr, err := parseXRefStreamAt(data, curOffset, headerOff, tbl, limits, budget, nil)
			if err != nil {
				return err
			}
			stepTrailer = tr
		}

		if tbl.trailer == nil {
			tbl.trailer = stepTrailer.Clone()
		} else {
			for k, v := range stepTrailer {
				if tbl.trailer.Get(k) == nil {
					tbl.trailer[k] = v
				}
			}
		}
		prev, ok := stepTrailer.GetInt("Prev")
		if !ok {
			if prevRef, isRef := AsRef(stepTrailer.Get("Prev")); isRef {
				if entry, exists := tbl.entries[prevRef.Num]; exists && entry.kind == xrefUncompressed && entry.offset > 0 && int(entry.offset) < len(data) {
					rp := newParser(data, int(entry.offset), limits.MaxRecursionDepth, nil)
					_ = rp.next()
					_ = rp.next()
					_ = rp.next()
					if pObj, err := rp.parseObject(0); err == nil {
						if iv, iok := AsInt(pObj); iok {
							prev, ok = iv, true
						}
					}
				}
			}
		}
		if !ok || prev <= 0 {
			break
		}
		nextOff := resolveXRefOffset(data, headerOff, prev)
		if nextOff < 0 {
			break
		}
		curOffset = nextOff
	}
	return nil
}

func checkXRefObjectBudget(existing int, addCount int64, limits Limits) error {
	if addCount < 0 {
		return fmt.Errorf("invalid negative xref count %d", addCount)
	}
	if addCount > int64(limits.MaxObjects) || int64(existing) > int64(limits.MaxObjects)-addCount {
		return ErrObjectLimit
	}
	return nil
}

func parseClassicXRef(data []byte, lex *lexer, headerOff int64, tbl *xrefTable, limits Limits) (Dict, map[int]bool, error) {
	var addedFree map[int]bool
	firstSubsection := true
	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF {
			return nil, nil, fmt.Errorf("unexpected EOF in classic xref")
		}
		if tok.kind == tokKeyword && tok.str == "trailer" {
			p := newParser(data, lex.pos, limits.MaxRecursionDepth, nil)
			obj, err := p.parseObject(0)
			if err != nil {
				return nil, nil, fmt.Errorf("parse trailer: %w", err)
			}
			tr, ok := AsDict(obj)
			if !ok {
				return nil, nil, fmt.Errorf("trailer is not a dict")
			}
			return tr, addedFree, nil
		}
		if tok.kind != tokInt {
			return nil, nil, fmt.Errorf("unexpected token %q in xref", tok.str)
		}
		startObj := int(tok.intVal)
		cntTok := lex.nextToken()
		if cntTok.kind != tokInt || cntTok.intVal < 0 {
			return nil, nil, fmt.Errorf("invalid xref subsection count")
		}
		if err := checkXRefObjectBudget(len(tbl.entries), cntTok.intVal, limits); err != nil {
			return nil, nil, err
		}
		count := int(cntTok.intVal)

		// Recover off-by-one classic subsections declared as "1 N" when row 0 is the free obj 0 marker.
		if startObj == 1 && count >= 2 {
			peek := *lex
			off0, gen0, flag0 := peek.nextToken(), peek.nextToken(), peek.nextToken()
			off1, gen1, flag1 := peek.nextToken(), peek.nextToken(), peek.nextToken()
			if off0.kind == tokInt && off0.intVal == 0 && gen0.kind == tokInt && gen0.intVal == 65535 &&
				flag0.kind == tokKeyword && flag0.str == "f" &&
				off1.kind == tokInt && off1.intVal > 0 && gen1.kind == tokInt &&
				flag1.kind == tokKeyword && flag1.str == "n" {
				if looksLikeObj1Header(data, off1.intVal) || (headerOff > 0 && looksLikeObj1Header(data, headerOff+off1.intVal)) {
					startObj = 0
				}
			}
		} else if firstSubsection && startObj == 0 && count > 0 {
			peek := *lex
			off0, gen0, flag0 := peek.nextToken(), peek.nextToken(), peek.nextToken()
			if off0.kind == tokInt && off0.intVal > 0 && gen0.kind == tokInt && flag0.kind == tokKeyword && flag0.str == "n" {
				tbl.markShiftedEnd(count)
			}
		}
		firstSubsection = false

		for i := 0; i < count; i++ {
			offTok := lex.nextToken()
			genTok := lex.nextToken()
			flagTok := lex.nextToken()
			if offTok.kind != tokInt || genTok.kind != tokInt || flagTok.kind != tokKeyword {
				return nil, nil, fmt.Errorf("malformed classic xref entry")
			}
			objNum := startObj + i
			if _, exists := tbl.entries[objNum]; exists {
				continue
			}
			switch flagTok.str {
			case "f":
				tbl.entries[objNum] = xrefEntry{kind: xrefFree}
				if addedFree == nil {
					addedFree = make(map[int]bool)
				}
				addedFree[objNum] = true
			case "n":
				if offTok.intVal > 0 {
					entryOff := adjustHeaderOffset(data, headerOff, offTok.intVal)
					tbl.entries[objNum] = xrefEntry{
						kind:   xrefUncompressed,
						offset: entryOff,
						gen:    int(genTok.intVal),
					}
				} else {
					tbl.markSetAside(objNum)
				}
			}
		}
	}
}

func parseXRefStreamAt(data []byte, offset, headerOff int64, tbl *xrefTable, limits Limits, budget *budgetTracker, hybridClassicFree map[int]bool) (Dict, error) {
	p := newParser(data, int(offset), limits.MaxRecursionDepth, nil)
	t0 := p.next()
	t1 := p.next()
	t2 := p.next()
	if t0.kind != tokInt || t1.kind != tokInt || t2.kind != tokKeyword || t2.str != "obj" {
		return nil, fmt.Errorf("xref stream object header missing at %d", offset)
	}
	obj, err := p.parseObject(0)
	if err != nil {
		return nil, err
	}
	stm, ok := AsStream(obj)
	if !ok {
		return nil, fmt.Errorf("xref object at %d is not a stream", offset)
	}
	if tp, _ := stm.Dict.GetName("Type"); tp != "XRef" {
		return nil, fmt.Errorf("object at %d has Type %q, want XRef", offset, tp)
	}

	decoded, err := decodeFilters(stm.Raw, stm.Dict, budget)
	if err != nil {
		return nil, fmt.Errorf("decode xref stream: %w", err)
	}

	wArr, ok := stm.Dict.GetArray("W")
	if !ok || len(wArr) < 3 {
		return nil, fmt.Errorf("xref stream missing /W")
	}
	var w [3]int
	for i := 0; i < 3; i++ {
		iv, ok := AsInt(wArr[i])
		if !ok || iv < 0 || iv > 8 {
			return nil, fmt.Errorf("invalid /W[%d] in xref stream", i)
		}
		w[i] = int(iv)
	}
	entrySize := w[0] + w[1] + w[2]
	if entrySize <= 0 {
		return nil, fmt.Errorf("empty xref stream entry size")
	}

	sizeVal, _ := stm.Dict.GetInt("Size")
	type idxPair struct {
		start int64
		count int64
	}
	var pairs []idxPair
	if idxArr, ok := stm.Dict.GetArray("Index"); ok && len(idxArr) >= 2 {
		for i := 0; i+1 < len(idxArr); i += 2 {
			start, ok1 := AsInt(idxArr[i])
			cnt, ok2 := AsInt(idxArr[i+1])
			if ok1 && ok2 && start >= 0 && cnt >= 0 {
				pairs = append(pairs, idxPair{start: start, count: cnt})
			}
		}
	} else {
		pairs = []idxPair{{start: 0, count: sizeVal}}
	}

	pos := 0
	for _, pair := range pairs {
		if err := checkXRefObjectBudget(len(tbl.entries), pair.count, limits); err != nil {
			return nil, err
		}
		startObj := int(pair.start)
		count := int(pair.count)
		for i := 0; i < count; i++ {
			if pos+entrySize > len(decoded) {
				break
			}
			f0 := uint64(1) // default type 1 per PDF 1.7 §7.5.8.2 when w[0]==0
			if w[0] > 0 {
				f0 = readUintBE(decoded[pos : pos+w[0]])
			}
			f1 := readUintBE(decoded[pos+w[0] : pos+w[0]+w[1]])
			f2 := readUintBE(decoded[pos+w[0]+w[1] : pos+entrySize])
			pos += entrySize

			objNum := startObj + i
			if existing, exists := tbl.entries[objNum]; exists {
				if !(hybridClassicFree != nil && hybridClassicFree[objNum] && existing.kind == xrefFree && f0 != 0) {
					continue
				}
			}
			switch f0 {
			case 0:
				tbl.entries[objNum] = xrefEntry{kind: xrefFree}
			case 1:
				if f1 > 0 {
					entryOff := adjustHeaderOffset(data, headerOff, int64(f1))
					tbl.entries[objNum] = xrefEntry{
						kind:   xrefUncompressed,
						offset: entryOff,
						gen:    int(f2),
					}
				} else {
					tbl.markSetAside(objNum)
				}
			case 2:
				tbl.entries[objNum] = xrefEntry{
					kind:   xrefCompressed,
					offset: int64(f1), // ObjStm obj num
					gen:    int(f2),   // index inside ObjStm
				}
			}
		}
	}

	return stm.Dict, nil
}

func readUintBE(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = (v << 8) | uint64(x)
	}
	return v
}

func findStreamByteRanges(data []byte) [][2]int {
	var spans [][2]int
	pos := 0
	for pos < len(data) {
		idx := bytes.Index(data[pos:], []byte("stream"))
		if idx < 0 {
			break
		}
		sStart := pos + idx
		// Must be preceded by whitespace or delimiter, and followed immediately by LF or CRLF.
		after := sStart + len("stream")
		isStream := after < len(data) && (data[after] == '\n' || (data[after] == '\r' && after+1 < len(data) && data[after+1] == '\n'))
		if isStream && (sStart == 0 || isPDFWhitespace(data[sStart-1]) || isPDFDelimiter(data[sStart-1])) {
			endIdx := bytes.Index(data[after:], []byte("endstream"))
			if endIdx > 0 {
				ePos := after + endIdx
				spans = append(spans, [2]int{after, ePos})
				pos = ePos + len("endstream")
				continue
			}
		}
		pos = after
	}
	return spans
}

func offsetInSpans(pos int, spans [][2]int) bool {
	if len(spans) == 0 {
		return false
	}
	i := sort.Search(len(spans), func(idx int) bool {
		return spans[idx][1] > pos
	})
	return i < len(spans) && pos >= spans[i][0] && pos < spans[i][1]
}

type scannedObjHeader struct {
	num    int
	gen    int
	offset int64
}

func scanObjectHeaders(data []byte, limits Limits) ([]scannedObjHeader, [][2]int, map[int]xrefEntry, error) {
	matches := objHeaderRE.FindAllSubmatchIndex(data, -1)
	if len(matches) == 0 {
		return nil, nil, nil, fmt.Errorf("not a valid PDF: no objects found")
	}
	if len(matches) > limits.MaxObjects {
		return nil, nil, nil, ErrObjectLimit
	}
	streamSpans := findStreamByteRanges(data)
	scanned := make([]scannedObjHeader, 0, len(matches))
	located := make(map[int]xrefEntry, len(matches))
	for _, m := range matches {
		headerStart := m[2]
		if offsetInSpans(headerStart, streamSpans) {
			continue
		}
		objStr := strings.TrimSpace(string(data[m[2]:m[3]]))
		genStr := strings.TrimSpace(string(data[m[4]:m[5]]))
		objNum, err1 := strconv.Atoi(objStr)
		genNum, err2 := strconv.Atoi(genStr)
		if err1 != nil || err2 != nil {
			continue
		}
		scanned = append(scanned, scannedObjHeader{num: objNum, gen: genNum, offset: int64(headerStart)})
		located[objNum] = xrefEntry{
			kind:   xrefUncompressed,
			offset: int64(headerStart),
			gen:    genNum,
		}
	}
	if len(scanned) == 0 {
		return nil, streamSpans, nil, fmt.Errorf("not a valid PDF: no objects found outside streams")
	}
	return scanned, streamSpans, located, nil
}

func fillXRefGaps(data []byte, tbl *xrefTable, limits Limits) {
	if tbl == nil {
		return
	}
	needScan := false
	if e0, ok := tbl.entries[0]; ok && e0.kind == xrefUncompressed {
		needScan = true
	} else {
		for num := range tbl.setAside {
			if _, ok := tbl.entries[num]; !ok {
				needScan = true
				break
			}
		}
	}
	if !needScan {
		return
	}
	_, _, located, err := scanObjectHeaders(data, limits)
	if err != nil || len(located) == 0 {
		return
	}
	for num, entry := range located {
		if num == 0 {
			continue
		}
		if _, exists := tbl.entries[num]; !exists && (tbl.shiftedEnds[num] || tbl.setAside[num]) {
			tbl.entries[num] = entry
		}
	}
	tbl.located = located
}

func repairXRefByScan(data []byte, limits Limits, budget *budgetTracker) (*xrefTable, error) {
	scanned, streamSpans, located, err := scanObjectHeaders(data, limits)
	if err != nil {
		return nil, err
	}
	tbl := &xrefTable{
		entries:  located,
		fromScan: true,
	}

	// Sort newest-offset first for deterministic XRef-stream and Catalog inspection.
	sort.Slice(scanned, func(i, j int) bool {
		return scanned[i].offset > scanned[j].offset
	})

	// Locate last trailer dict outside stream spans if present.
	if idx := bytes.LastIndex(data, []byte("trailer")); idx >= 0 && !offsetInSpans(idx, streamSpans) {
		p := newParser(data, idx+len("trailer"), limits.MaxRecursionDepth, nil)
		if obj, err := p.parseObject(0); err == nil {
			if d, ok := AsDict(obj); ok {
				tbl.trailer = d
			}
		}
	}

	var catalogCandidate Dict
	for _, sc := range scanned {
		p := newParser(data, int(sc.offset), limits.MaxRecursionDepth, nil)
		_ = p.next()
		_ = p.next()
		_ = p.next()
		obj, err := p.parseObject(0)
		if err != nil {
			continue
		}
		if stm, ok := AsStream(obj); ok {
			tp, _ := stm.Dict.GetName("Type")
			switch tp {
			case "XRef":
				if tbl.trailer == nil {
					tbl.trailer = stm.Dict
				}
				// Populate any compressed ObjStm entries from this XRef stream.
				_, _ = parseXRefStreamAt(data, sc.offset, 0, tbl, limits, budget, nil)
			case "ObjStm":
				nVal, _ := stm.Dict.GetInt("N")
				firstVal, _ := stm.Dict.GetInt("First")
				if nVal > 0 && firstVal > 0 {
					if decoded, err := decodeFilters(stm.Raw, stm.Dict, budget); err == nil && int(firstVal) <= len(decoded) {
						oLex := newLexer(decoded[:int(firstVal)], 0)
						for oi := 0; oi < int(nVal); oi++ {
							numTok := oLex.nextToken()
							offTok := oLex.nextToken()
							if numTok.kind != tokInt || offTok.kind != tokInt {
								break
							}
							cNum := int(numTok.intVal)
							if cNum > 0 {
								if _, exists := tbl.entries[cNum]; !exists {
									tbl.entries[cNum] = xrefEntry{
										kind:   xrefCompressed,
										offset: int64(sc.num),
										gen:    oi,
									}
								}
							}
						}
					}
				}
			}
		}
		if d, ok := AsDict(obj); ok && catalogCandidate == nil {
			if tp, _ := d.GetName("Type"); tp == "Catalog" {
				catalogCandidate = Dict{"Root": Ref{Num: sc.num, Gen: sc.gen}}
			}
		}
	}

	if tbl.trailer == nil {
		tbl.trailer = catalogCandidate
	} else if tbl.trailer.Get("Root") == nil && catalogCandidate != nil {
		tbl.trailer["Root"] = catalogCandidate["Root"]
	}
	if tbl.trailer == nil {
		return nil, fmt.Errorf("could not locate PDF trailer or Root catalog")
	}
	return tbl, nil
}

func adjustHeaderOffset(data []byte, headerOff, rawOff int64) int64 {
	if headerOff > 0 && headerOff+rawOff < int64(len(data)) {
		if looksLikeObjHeader(data, headerOff+rawOff) || !looksLikeObjHeader(data, rawOff) {
			return headerOff + rawOff
		}
	}
	return rawOff
}
