package pdfdoc

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Options configures PDF opening and security behavior.
type Options struct {
	Password string
	Limits   Limits
}

// Metadata contains normalized document-level PDF metadata from /Info and XMP.
type Metadata struct {
	Title        string
	Author       string
	Subject      string
	Description  string
	Keywords     []string
	Language     string
	Publisher    string
	Creator      string
	Producer     string
	CreationDate string
	ModDate      string
}

// OutlineItem represents one bookmark / table-of-contents node.
type OutlineItem struct {
	Title     string
	PageIndex int // 0-based page index, or -1 if unresolved
	Children  []OutlineItem
}

// Page represents a single resolved PDF page dictionary and inherited attributes.
type Page struct {
	Index     int
	Ref       Ref
	Dict      Dict
	MediaBox  [4]float64
	CropBox   [4]float64
	Rotate    int
	Resources Dict
	doc       *Document
}

// Document represents an opened, bounded PDF document.
type Document struct {
	data         []byte
	limits       Limits
	budget       *budgetTracker
	xref         *xrefTable
	sec          *securityHandler
	objects      map[int]Object
	objStms      map[int]map[int]Object
	pages        []*Page
	pageByID     map[int]int
	pageContents map[int]*PageContent
	fontMu       sync.RWMutex
	fontDecoders map[int]*fontDecoder
	defaultFont  *fontDecoder
}

// OpenFile reads and opens a PDF file respecting DefaultLimits.
func OpenFile(path string) (*Document, error) {
	return OpenFileWithOptions(path, Options{})
}

// OpenFileWithOptions reads and opens a PDF file with explicit options and bounds.
func OpenFileWithOptions(path string, opts Options) (*Document, error) {
	limits := opts.Limits.withDefaults()
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > limits.MaxInputBytes {
		return nil, fmt.Errorf("%w: file size %d > %d", ErrInputLimit, info.Size(), limits.MaxInputBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, limits.MaxInputBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limits.MaxInputBytes {
		return nil, fmt.Errorf("%w: file exceeds %d bytes", ErrInputLimit, limits.MaxInputBytes)
	}
	return OpenWithOptions(data, opts)
}

// Open opens a PDF from memory bytes using DefaultLimits.
func Open(data []byte) (*Document, error) {
	return OpenWithOptions(data, Options{})
}

// OpenWithOptions opens a PDF from memory bytes with explicit limits and optional password.
func OpenWithOptions(data []byte, opts Options) (*Document, error) {
	limits := opts.Limits.withDefaults()
	if int64(len(data)) > limits.MaxInputBytes {
		return nil, fmt.Errorf("%w: input size %d > %d", ErrInputLimit, len(data), limits.MaxInputBytes)
	}

	budget := newBudgetTracker(limits)
	xref, err := loadXRefAndTrailer(data, limits, budget)
	if err != nil {
		return nil, err
	}

	doc := &Document{
		data:         data,
		limits:       limits,
		budget:       budget,
		xref:         xref,
		objects:      make(map[int]Object),
		objStms:      make(map[int]map[int]Object),
		pageByID:     make(map[int]int),
		pageContents: make(map[int]*PageContent),
		fontDecoders: make(map[int]*fontDecoder),
	}

	if err := doc.initSecurity(opts.Password); err != nil {
		return nil, err
	}
	if doc.shouldReconstructAfterSecurity() {
		if repaired, rErr := repairXRefByScan(data, limits, budget); rErr == nil && repaired != nil {
			doc.xref = repaired
			doc.sec = nil
			doc.objects = make(map[int]Object)
			doc.objStms = make(map[int]map[int]Object)
			doc.pageContents = make(map[int]*PageContent)
			doc.fontDecoders = make(map[int]*fontDecoder)
			if err := doc.initSecurity(opts.Password); err != nil {
				return nil, err
			}
		}
	}
	if err := doc.loadPageTree(); err != nil {
		return nil, err
	}
	return doc, nil
}

func (d *Document) shouldReconstructAfterSecurity() bool {
	if d.xref == nil || d.xref.fromScan || d.xref.trailer == nil {
		return false
	}
	rootDict, ok := AsDict(d.Resolve(d.xref.trailer.Get("Root")))
	if !ok || rootDict == nil {
		return true
	}
	tp, _ := rootDict.GetName("Type")
	if tp != "Catalog" && rootDict.Get("Pages") == nil {
		return true
	}
	if d.xref.revisions == 1 {
		pagesDict, pOK := AsDict(d.Resolve(rootDict.Get("Pages")))
		if !pOK || pagesDict == nil {
			if idx1 := bytes.Index(d.data, []byte("startxref")); idx1 >= 0 && bytes.Contains(d.data[idx1+9:], []byte("startxref")) {
				return true
			}
		}
	}
	return false
}

func (d *Document) initSecurity(password string) error {
	if d.xref == nil || d.xref.trailer == nil {
		return nil
	}
	encObj := d.xref.trailer.Get("Encrypt")
	if encObj == nil {
		return nil
	}
	encObjNum := -1
	if ref, ok := AsRef(encObj); ok {
		encObjNum = ref.Num
	}
	resolvedEnc := d.Resolve(encObj)
	encDict, ok := AsDict(resolvedEnc)
	if !ok {
		return nil
	}

	var fileID []byte
	if idArr, ok := AsArray(d.Resolve(d.xref.trailer.Get("ID"))); ok && len(idArr) > 0 {
		if b, ok := AsString(idArr[0]); ok {
			fileID = b
		}
	}

	sec, err := newSecurityHandler(d, encDict, encObjNum, fileID, password)
	if err != nil {
		return err
	}
	d.sec = sec
	// Clear object caches except Encrypt so future resolves return decrypted objects.
	clear(d.objects)
	clear(d.objStms)
	clear(d.pageContents)
	d.fontMu.Lock()
	clear(d.fontDecoders)
	d.defaultFont = nil
	d.fontMu.Unlock()
	return nil
}

func (d *Document) getOrBuildFontDecoder(fontObj Object) *fontDecoder {
	if d == nil {
		return newFontDecoder(nil, fontObj)
	}
	if fontObj == nil {
		d.fontMu.RLock()
		df := d.defaultFont
		d.fontMu.RUnlock()
		if df != nil {
			return df
		}
		df = newFontDecoder(d, nil)
		d.fontMu.Lock()
		if d.defaultFont == nil {
			d.defaultFont = df
		} else {
			df = d.defaultFont
		}
		d.fontMu.Unlock()
		return df
	}
	if ref, ok := AsRef(fontObj); ok && ref.Num > 0 {
		d.fontMu.RLock()
		fd := d.fontDecoders[ref.Num]
		d.fontMu.RUnlock()
		if fd != nil {
			return fd
		}
		fd = newFontDecoder(d, fontObj)
		d.fontMu.Lock()
		if d.fontDecoders == nil {
			d.fontDecoders = make(map[int]*fontDecoder)
		}
		if existing := d.fontDecoders[ref.Num]; existing != nil {
			fd = existing
		} else {
			d.fontDecoders[ref.Num] = fd
		}
		d.fontMu.Unlock()
		return fd
	}
	return newFontDecoder(d, fontObj)
}

// Resolve dereferences Ref chains cleanly with cycle and depth guards.
func (d *Document) Resolve(obj Object) Object {
	return d.resolveDepth(obj, 0, nil)
}

func (d *Document) resolveDepth(obj Object, depth int, seen map[int]bool) Object {
	if d == nil || obj == nil || depth > d.limits.MaxRecursionDepth {
		return obj
	}
	ref, ok := AsRef(obj)
	if !ok {
		return obj
	}
	if seen == nil {
		loaded, err := d.loadObject(ref.Num, ref.Gen, nil)
		if err != nil || loaded == nil {
			return Null{}
		}
		if nextRef, isRef := AsRef(loaded); !isRef {
			return loaded
		} else if nextRef.Num == ref.Num {
			return Null{}
		}
		seen = make(map[int]bool, 4)
		seen[ref.Num] = true
		return d.resolveDepth(loaded, depth+1, seen)
	}
	if seen[ref.Num] {
		return Null{}
	}
	seen[ref.Num] = true

	loaded, err := d.loadObject(ref.Num, ref.Gen, seen)
	if err != nil || loaded == nil {
		return Null{}
	}
	return d.resolveDepth(loaded, depth+1, seen)
}

func (d *Document) loadObject(objNum int, expectedGen int, seen map[int]bool) (Object, error) {
	if d.xref != nil {
		if entry, ok := d.xref.entries[objNum]; ok {
			if expectedGen >= 0 && entry.kind == xrefUncompressed && entry.gen != expectedGen {
				return Null{}, nil
			}
			if expectedGen > 0 && entry.kind == xrefCompressed {
				return Null{}, nil
			}
		}
	}
	if cached, ok := d.objects[objNum]; ok {
		return cached, nil
	}
	if d.xref == nil {
		return Null{}, nil
	}
	entry, ok := d.xref.entries[objNum]
	if !ok {
		return Null{}, nil
	}

	switch entry.kind {
	case xrefFree:
		return Null{}, nil
	case xrefUncompressed:
		obj, err := d.parseIndirectAt(entry.offset, objNum, entry.gen, seen)
		if err != nil && d.xref.located != nil {
			if loc, hasLoc := d.xref.located[objNum]; hasLoc && loc.offset != entry.offset {
				if obj2, err2 := d.parseIndirectAt(loc.offset, objNum, loc.gen, seen); err2 == nil {
					obj, err = obj2, nil
				}
			}
		}
		if err != nil {
			return nil, err
		}
		if d.sec != nil {
			decObj, decErr := d.sec.decryptObject(obj, objNum, entry.gen, 0)
			if decErr != nil {
				return nil, decErr
			}
			obj = decObj
		}
		d.objects[objNum] = obj
		return obj, nil

	case xrefCompressed:
		stmMap, err := d.loadObjectStream(int(entry.offset), seen)
		if err != nil {
			return nil, err
		}
		obj, ok := stmMap[objNum]
		if !ok {
			return Null{}, nil
		}
		d.objects[objNum] = obj
		return obj, nil

	default:
		return Null{}, nil
	}
}

func (d *Document) parseIndirectAt(offset int64, expectedNum int, expectedGen int, seen map[int]bool) (Object, error) {
	if offset < 0 || int(offset) >= len(d.data) {
		return nil, fmt.Errorf("object %d offset %d out of bounds", expectedNum, offset)
	}
	resolveLen := func(ref Ref) (int64, bool) {
		if seen != nil && seen[ref.Num] {
			return 0, false
		}
		nextSeen := make(map[int]bool, len(seen)+1)
		for k, v := range seen {
			nextSeen[k] = v
		}
		nextSeen[expectedNum] = true
		obj := d.resolveDepth(ref, 0, nextSeen)
		return AsInt(obj)
	}

	p := newParser(d.data, int(offset), d.limits.MaxRecursionDepth, resolveLen)
	t0 := p.next()
	t1 := p.next()
	t2 := p.next()
	if t0.kind != tokInt || t1.kind != tokInt || t2.kind != tokKeyword || t2.str != "obj" {
		return nil, fmt.Errorf("missing 'obj' header for %d %d at %d", expectedNum, expectedGen, offset)
	}
	if d.xref != nil && d.xref.located != nil && int(t0.intVal) != expectedNum {
		return nil, fmt.Errorf("object header mismatch: got %d want %d at %d", t0.intVal, expectedNum, offset)
	}
	obj, err := p.parseObject(0)
	if err != nil {
		return nil, err
	}
	if stm, ok := AsStream(obj); ok {
		stm.Obj = Ref{Num: int(t0.intVal), Gen: int(t1.intVal)}
	}
	return obj, nil
}

func (d *Document) loadObjectStream(stmObjNum int, seen map[int]bool) (map[int]Object, error) {
	if cached, ok := d.objStms[stmObjNum]; ok {
		return cached, nil
	}
	if seen != nil && seen[stmObjNum] {
		return nil, fmt.Errorf("cyclic object stream %d", stmObjNum)
	}
	nextSeen := make(map[int]bool, len(seen)+1)
	for k, v := range seen {
		nextSeen[k] = v
	}
	nextSeen[stmObjNum] = true

	rawObj, err := d.loadObject(stmObjNum, 0, nextSeen)
	if err != nil {
		return nil, err
	}
	stm, ok := AsStream(rawObj)
	if !ok {
		return nil, fmt.Errorf("object %d is not an ObjStm", stmObjNum)
	}

	decoded, err := d.DecodeStream(stm)
	if err != nil {
		return nil, err
	}

	nVal, _ := stm.Dict.GetInt("N")
	firstVal, _ := stm.Dict.GetInt("First")
	if nVal < 0 || firstVal < 0 || int(firstVal) > len(decoded) {
		return nil, fmt.Errorf("invalid ObjStm %d header", stmObjNum)
	}

	headerLex := newLexer(decoded[:firstVal], 0)
	type objPair struct {
		num int
		off int
	}
	maxPairs := len(decoded) / 2
	if maxPairs > d.limits.MaxObjects {
		maxPairs = d.limits.MaxObjects
	}
	capHint := maxPairs
	if nVal < int64(capHint) {
		capHint = int(nVal)
	}
	if capHint < 0 {
		capHint = 0
	}
	pairs := make([]objPair, 0, capHint)
	for i := 0; i < capHint; i++ {
		numTok := headerLex.nextToken()
		offTok := headerLex.nextToken()
		if numTok.kind != tokInt || offTok.kind != tokInt {
			break
		}
		pairs = append(pairs, objPair{num: int(numTok.intVal), off: int(firstVal + offTok.intVal)})
	}

	result := make(map[int]Object, len(pairs))
	parsedByOff := make(map[int]Object, len(pairs))
	for _, pair := range pairs {
		if pair.off < 0 || pair.off >= len(decoded) {
			continue
		}
		if _, dupNum := result[pair.num]; dupNum {
			continue
		}
		if cachedObj, seenOff := parsedByOff[pair.off]; seenOff {
			result[pair.num] = cachedObj
			continue
		}
		p := newParser(decoded, pair.off, d.limits.MaxRecursionDepth, nil)
		if obj, err := p.parseObject(0); err == nil {
			parsedByOff[pair.off] = obj
			result[pair.num] = obj
		}
	}
	if extRef, ok := AsRef(stm.Dict.Get("Extends")); ok && extRef.Num > 0 && !nextSeen[extRef.Num] {
		if extMap, err := d.loadObjectStream(extRef.Num, nextSeen); err == nil {
			for k, v := range extMap {
				if _, exists := result[k]; !exists {
					result[k] = v
				}
			}
		}
	}
	d.objStms[stmObjNum] = result
	return result, nil
}

func (d *Document) resolveObjectTreeShallow(obj Object) Object {
	obj = d.Resolve(obj)
	if arr, ok := AsArray(obj); ok {
		resolved := make(Array, len(arr))
		for i, item := range arr {
			resolved[i] = d.Resolve(item)
		}
		return resolved
	}
	return obj
}

// DecodeStream runs the stream's filter pipeline while enforcing document budgets.
func (d *Document) DecodeStream(stm *Stream) ([]byte, error) {
	if stm == nil {
		return nil, nil
	}
	// Resolve indirect /Filter or /DecodeParms (including array elements) if present.
	dict := stm.Dict
	cloned := false
	if fObj := dict.Get("Filter"); fObj != nil {
		if resolved := d.resolveObjectTreeShallow(fObj); resolved != nil {
			dict = dict.Clone()
			cloned = true
			dict["Filter"] = resolved
		}
	}
	if dpObj := dict.Get("DecodeParms"); dpObj != nil {
		if resolved := d.resolveObjectTreeShallow(dpObj); resolved != nil {
			if !cloned {
				dict = dict.Clone()
			}
			dict["DecodeParms"] = resolved
		}
	}
	rows, _ := AsInt(d.Resolve(dict.Get("Height")))
	return decodeFiltersWithOptions(stm.Raw, dict, d.budget, rows, d.Resolve)
}

func (d *Document) rootDict() Dict {
	if d.xref == nil || d.xref.trailer == nil {
		return nil
	}
	root, _ := AsDict(d.Resolve(d.xref.trailer.Get("Root")))
	return root
}

func (d *Document) loadPageTree() error {
	root := d.rootDict()
	if root == nil {
		return fmt.Errorf("pdf missing Root catalog")
	}
	pagesRef := root.Get("Pages")
	if pagesRef == nil {
		return nil
	}

	type queueFrame struct {
		node      Object
		resources Dict
		mediaBox  *[4]float64
		cropBox   *[4]float64
		rotate    int
		depth     int
	}

	visited := make(map[int]bool)
	var walk func(f queueFrame) error
	walk = func(f queueFrame) error {
		if f.depth > d.limits.MaxRecursionDepth {
			return ErrDepthLimit
		}
		var nodeRef Ref
		if r, ok := AsRef(f.node); ok {
			if visited[r.Num] {
				return nil
			}
			visited[r.Num] = true
			nodeRef = r
		}

		dict, ok := AsDict(d.Resolve(f.node))
		if !ok || dict == nil {
			return nil
		}

		// Inherit attributes down the /Pages tree.
		res := f.resources
		if rObj := d.Resolve(dict.Get("Resources")); rObj != nil {
			if rDict, ok := AsDict(rObj); ok {
				res = d.mergeResourceDicts(res, rDict)
			}
		}
		mb := f.mediaBox
		if box, ok := d.parseBox(dict.Get("MediaBox")); ok {
			mb = &box
		}
		cb := f.cropBox
		if box, ok := d.parseBox(dict.Get("CropBox")); ok {
			cb = &box
		}
		rot := f.rotate
		if rv, ok := AsInt(d.Resolve(dict.Get("Rotate"))); ok {
			rot = ((int(rv) % 360) + 360) % 360
		}

		nodeType, _ := AsName(d.Resolve(dict.Get("Type")))
		kidsArr, hasKids := AsArray(d.Resolve(dict.Get("Kids")))
		if nodeType == "Pages" || (nodeType == "" && hasKids) {
			for _, kid := range kidsArr {
				if err := walk(queueFrame{
					node:      kid,
					resources: res,
					mediaBox:  mb,
					cropBox:   cb,
					rotate:    rot,
					depth:     f.depth + 1,
				}); err != nil {
					return err
				}
			}
			return nil
		}

		if len(d.pages) >= d.limits.MaxPages {
			return ErrPageLimit
		}

		finalMB := [4]float64{0, 0, 612, 792}
		if mb != nil && mb[2]-mb[0] > 0 && mb[3]-mb[1] > 0 {
			finalMB = *mb
		}
		finalCB := finalMB
		if cb != nil && cb[2]-cb[0] > 0 && cb[3]-cb[1] > 0 {
			finalCB = *cb
		}

		idx := len(d.pages)
		page := &Page{
			Index:     idx,
			Ref:       nodeRef,
			Dict:      dict,
			MediaBox:  finalMB,
			CropBox:   finalCB,
			Rotate:    rot,
			Resources: res,
			doc:       d,
		}
		d.pages = append(d.pages, page)
		if nodeRef.Num > 0 {
			d.pageByID[nodeRef.Num] = idx
		}
		return nil
	}

	return walk(queueFrame{node: pagesRef})
}

// PageSize returns the normalized upright (width, height) in points for pageIdx.
func (d *Document) PageSize(pageIdx int) (float64, float64) {
	if d == nil || pageIdx < 0 || pageIdx >= len(d.pages) {
		return 595, 842
	}
	p := d.pages[pageIdx]
	box := p.CropBox
	if box[2]-box[0] <= 0 || box[3]-box[1] <= 0 {
		box = p.MediaBox
	}
	_, w, h := pageNormMatrix(box, p.Rotate)
	if w <= 0 || h <= 0 {
		return 595, 842
	}
	return w, h
}

func (d *Document) mergeResourceDicts(parent, child Dict) Dict {
	if parent == nil {
		return child
	}
	if child == nil {
		return parent
	}
	out := parent.Clone()
	for k, v := range child {
		switch k {
		case "Font", "XObject", "ColorSpace", "ExtGState", "Pattern", "Shading", "Properties":
			pSub, ok1 := AsDict(d.Resolve(out[k]))
			cSub, ok2 := AsDict(d.Resolve(v))
			if ok1 && ok2 && pSub != nil && cSub != nil {
				merged := pSub.Clone()
				for sk, sv := range cSub {
					merged[sk] = sv
				}
				out[k] = merged
				continue
			}
		}
		out[k] = v
	}
	return out
}

func (d *Document) parseBox(obj Object) ([4]float64, bool) {
	var box [4]float64
	arr, ok := AsArray(d.Resolve(obj))
	if !ok || len(arr) < 4 {
		return box, false
	}
	for i := 0; i < 4; i++ {
		v, ok := AsFloat(d.Resolve(arr[i]))
		if !ok {
			return box, false
		}
		box[i] = v
	}
	if box[0] > box[2] {
		box[0], box[2] = box[2], box[0]
	}
	if box[1] > box[3] {
		box[1], box[3] = box[3], box[1]
	}
	return box, true
}

func (d *Document) PageCount() int {
	return len(d.pages)
}

func (d *Document) Page(index int) (*Page, error) {
	if index < 0 || index >= len(d.pages) {
		return nil, fmt.Errorf("page index %d out of range [0, %d)", index, len(d.pages))
	}
	return d.pages[index], nil
}

// Metadata extracts normalized metadata from /Info and /Root/Metadata (XMP).
func (d *Document) Metadata() Metadata {
	var m Metadata

	if d.xref != nil && d.xref.trailer != nil {
		if info, ok := AsDict(d.Resolve(d.xref.trailer.Get("Info"))); ok {
			m.Title = d.infoText(info, "Title")
			m.Author = d.infoText(info, "Author")
			m.Subject = d.infoText(info, "Subject")
			m.Creator = d.infoText(info, "Creator")
			m.Producer = d.infoText(info, "Producer")
			m.CreationDate = parsePDFDate(d.infoText(info, "CreationDate"))
			m.ModDate = parsePDFDate(d.infoText(info, "ModDate"))
			if kw := d.infoText(info, "Keywords"); kw != "" {
				m.Keywords = splitKeywords(kw)
			}
		}
	}

	if root := d.rootDict(); root != nil {
		if lang, ok := AsString(d.Resolve(root.Get("Lang"))); ok {
			if valid := validateBCP47LangTag(DecodePDFTextString(lang)); valid != "" {
				m.Language = valid
			}
		}
		if xmpStm, ok := AsStream(d.Resolve(root.Get("Metadata"))); ok {
			if raw, err := d.DecodeStream(xmpStm); err == nil {
				d.mergeXMP(&m, raw)
			}
		}
	}

	if m.Description == "" && m.Subject != "" {
		m.Description = m.Subject
	}
	return m
}

func (d *Document) infoText(info Dict, key Name) string {
	b, ok := AsString(d.Resolve(info.Get(key)))
	if !ok {
		return ""
	}
	return strings.TrimSpace(DecodePDFTextString(b))
}

func (d *Document) mergeXMP(m *Metadata, xmpBytes []byte) {
	dec := xml.NewDecoder(bytes.NewReader(xmpBytes))
	var stack []string
	var langStack []string
	var curText strings.Builder
	var xmpTitle, xmpDesc string
	var xmpTitleDefault, xmpDescDefault bool
	var xmpLang, xmpPub, xmpDate, xmpModDate, xmpCreator, xmpProducer string
	var xmpAuthors, xmpSubjects []string
	const maxXMPTokens = 100_000
	tokCount := 0

	knownXMPNamespace := func(ns string) bool {
		if ns == "" {
			return true
		}
		switch ns {
		case "http://purl.org/dc/elements/1.1/",
			"http://ns.adobe.com/xap/1.0/",
			"http://ns.adobe.com/pdf/1.3/",
			"http://www.w3.org/1999/02/22-rdf-syntax-ns#",
			"adobe:ns:meta/":
			return true
		}
		return false
	}

	for tokCount < maxXMPTokens {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		tokCount++
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, strings.ToLower(t.Name.Local))
			curText.Reset()
			elemLang := ""
			if len(langStack) > 0 {
				elemLang = langStack[len(langStack)-1]
			}
			for _, attr := range t.Attr {
				if strings.EqualFold(attr.Name.Local, "lang") {
					elemLang = strings.TrimSpace(attr.Value)
					continue
				}
				if !knownXMPNamespace(attr.Name.Space) {
					continue
				}
				val := strings.TrimSpace(attr.Value)
				if val == "" {
					continue
				}
				switch strings.ToLower(attr.Name.Local) {
				case "title":
					if xmpTitle == "" {
						xmpTitle = val
					}
				case "creator":
					xmpAuthors = append(xmpAuthors, val)
				case "description":
					if xmpDesc == "" {
						xmpDesc = val
					}
				case "subject":
					xmpSubjects = append(xmpSubjects, val)
				case "language":
					if xmpLang == "" {
						xmpLang = val
					}
				case "publisher":
					if xmpPub == "" {
						xmpPub = val
					}
				case "createdate":
					if xmpDate == "" {
						xmpDate = val
					}
				case "modifydate":
					if xmpModDate == "" {
						xmpModDate = val
					}
				case "creatortool":
					if xmpCreator == "" {
						xmpCreator = val
					}
				case "producer":
					if xmpProducer == "" {
						xmpProducer = val
					}
				case "keywords":
					if len(xmpSubjects) == 0 {
						xmpSubjects = append(xmpSubjects, splitKeywords(val)...)
					}
				}
			}
			langStack = append(langStack, elemLang)
		case xml.CharData:
			curText.Write(t)
		case xml.EndElement:
			local := strings.ToLower(t.Name.Local)
			txt := strings.TrimSpace(curText.String())
			curText.Reset()
			elemLang := ""
			if len(langStack) > 0 {
				elemLang = langStack[len(langStack)-1]
			}
			isDefaultLang := strings.EqualFold(elemLang, "x-default")
			if txt != "" && (local == "li" || knownXMPNamespace(t.Name.Space)) {
				parent := ""
				if len(stack) >= 2 {
					parent = stack[len(stack)-2]
				}
				grandparent := ""
				if len(stack) >= 3 {
					grandparent = stack[len(stack)-3]
				}
				field := local
				if local == "li" {
					field = grandparent
					if field == "" || field == "alt" || field == "seq" || field == "bag" {
						field = parent
					}
				}
				switch field {
				case "title":
					if isDefaultLang && !xmpTitleDefault {
						xmpTitle = txt
						xmpTitleDefault = true
					} else if xmpTitle == "" {
						xmpTitle = txt
					}
				case "creator":
					xmpAuthors = append(xmpAuthors, txt)
				case "description":
					if isDefaultLang && !xmpDescDefault {
						xmpDesc = txt
						xmpDescDefault = true
					} else if xmpDesc == "" {
						xmpDesc = txt
					}
				case "subject":
					xmpSubjects = append(xmpSubjects, txt)
				case "language":
					if xmpLang == "" {
						xmpLang = txt
					}
				case "publisher":
					if xmpPub == "" {
						xmpPub = txt
					}
				case "createdate":
					if xmpDate == "" {
						xmpDate = txt
					}
				case "modifydate":
					if xmpModDate == "" {
						xmpModDate = txt
					}
				case "creatortool":
					if xmpCreator == "" {
						xmpCreator = txt
					}
				case "producer":
					if xmpProducer == "" {
						xmpProducer = txt
					}
				case "keywords":
					if len(xmpSubjects) == 0 {
						xmpSubjects = append(xmpSubjects, splitKeywords(txt)...)
					}
				}
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if len(langStack) > 0 {
				langStack = langStack[:len(langStack)-1]
			}
		}
	}

	xmpAuthor := strings.Join(xmpAuthors, ", ")
	if m.Title == "" && xmpTitle != "" {
		m.Title = xmpTitle
	}
	if m.Author == "" && xmpAuthor != "" {
		m.Author = xmpAuthor
	}
	if m.Description == "" && xmpDesc != "" {
		m.Description = xmpDesc
	}
	if m.Language == "" && xmpLang != "" {
		if valid := validateBCP47LangTag(xmpLang); valid != "" {
			m.Language = valid
		}
	}
	if m.Publisher == "" && xmpPub != "" {
		m.Publisher = xmpPub
	}
	if m.CreationDate == "" && xmpDate != "" {
		m.CreationDate = parsePDFDate(xmpDate)
	}
	if m.ModDate == "" && xmpModDate != "" {
		m.ModDate = parsePDFDate(xmpModDate)
	}
	if m.Creator == "" && xmpCreator != "" {
		m.Creator = xmpCreator
	}
	if m.Producer == "" && xmpProducer != "" {
		m.Producer = xmpProducer
	}
	if len(m.Keywords) == 0 && len(xmpSubjects) > 0 {
		m.Keywords = xmpSubjects
	}
}

func validateBCP47LangTag(raw string) string {
	tag := strings.TrimSpace(raw)
	if len(tag) == 0 || len(tag) > 255 {
		return ""
	}
	parts := strings.Split(tag, "-")
	primary := parts[0]
	if len(primary) < 2 || len(primary) > 3 {
		return ""
	}
	for i := 0; i < len(primary); i++ {
		c := primary[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return ""
		}
	}
	private := false
	singleton := false
	for _, s := range parts[1:] {
		if len(s) < 1 || len(s) > 8 {
			return ""
		}
		for i := 0; i < len(s); i++ {
			c := s[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
				return ""
			}
		}
		if len(s) == 1 && !private {
			if singleton {
				return ""
			}
			private = s[0] == 'x' || s[0] == 'X'
			singleton = true
		} else {
			singleton = false
		}
	}
	if singleton {
		return ""
	}
	return tag
}

func splitKeywords(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

var pdfDateRE = regexp.MustCompile(`^(?:D:)?(\d{4})(?:-?(\d{2})(?:-?(\d{2}))?)?`)

func parsePDFDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if m := pdfDateRE.FindStringSubmatch(raw); len(m) >= 2 {
		out := m[1]
		if m[2] != "" {
			out += "-" + m[2]
			if m[3] != "" {
				out += "-" + m[3]
			}
		}
		return out
	}
	return raw
}

// Outlines resolves the PDF bookmark tree (/Root /Outlines) into a structured TOC.
func (d *Document) Outlines() []OutlineItem {
	root := d.rootDict()
	if root == nil {
		return nil
	}
	outlinesObj := root.Get("Outlines")
	if outlinesObj == nil {
		return nil
	}
	outlinesDict, ok := AsDict(d.Resolve(outlinesObj))
	if !ok || outlinesDict == nil {
		return nil
	}

	destsMap := d.buildNamedDests()
	visited := make(map[int]bool)

	var walkSiblings func(first Object, depth int) []OutlineItem
	walkSiblings = func(first Object, depth int) []OutlineItem {
		if depth > 16 {
			return nil
		}
		var items []OutlineItem
		cur := first
		for cur != nil {
			if ref, ok := AsRef(cur); ok {
				if visited[ref.Num] {
					break
				}
				visited[ref.Num] = true
			}
			dict, ok := AsDict(d.Resolve(cur))
			if !ok || dict == nil {
				break
			}

			var title string
			if raw, ok := AsString(d.Resolve(dict.Get("Title"))); ok {
				title = strings.TrimSpace(DecodePDFTextString(raw))
			}

			pageIdx := d.resolveOutlinePage(dict, destsMap)
			var children []OutlineItem
			if childFirst := dict.Get("First"); childFirst != nil {
				children = walkSiblings(childFirst, depth+1)
			}
			if title != "" {
				items = append(items, OutlineItem{
					Title:     title,
					PageIndex: pageIdx,
					Children:  children,
				})
			} else if len(children) > 0 {
				items = append(items, children...)
			}
			cur = dict.Get("Next")
		}
		return items
	}

	return walkSiblings(outlinesDict.Get("First"), 0)
}

func (d *Document) resolveOutlinePage(dict Dict, named map[string]int) int {
	if dest := dict.Get("Dest"); dest != nil {
		if idx := d.resolveDest(dest, named); idx >= 0 {
			return idx
		}
	}
	curAct := d.Resolve(dict.Get("A"))
	for step := 0; curAct != nil && step < 8; step++ {
		if arr, isArr := AsArray(curAct); isArr {
			for _, elem := range arr {
				if act, ok := AsDict(d.Resolve(elem)); ok && act != nil {
					if s, hasS := act.GetName("S"); s == "GoTo" || (!hasS && act.Get("D") != nil) {
						if idx := d.resolveDest(act.Get("D"), named); idx >= 0 {
							return idx
						}
					}
				}
			}
			break
		}
		act, ok := AsDict(curAct)
		if !ok || act == nil {
			break
		}
		if s, hasS := act.GetName("S"); s == "GoTo" || (!hasS && act.Get("D") != nil) {
			if idx := d.resolveDest(act.Get("D"), named); idx >= 0 {
				return idx
			}
		}
		nextObj := act.Get("Next")
		if nextObj == nil {
			break
		}
		curAct = d.Resolve(nextObj)
	}
	return -1
}

func (d *Document) resolveDest(dest Object, named map[string]int) int {
	resolved := d.Resolve(dest)
	if dict, ok := AsDict(resolved); ok {
		resolved = d.Resolve(dict.Get("D"))
	}
	if arr, ok := AsArray(resolved); ok && len(arr) > 0 {
		if ref, ok := AsRef(arr[0]); ok {
			if idx, ok := d.pageByID[ref.Num]; ok {
				return idx
			}
		}
		if iv, ok := AsInt(d.Resolve(arr[0])); ok && iv >= 0 && int(iv) < len(d.pages) {
			return int(iv)
		}
	}
	if nameStr, ok := AsName(resolved); ok {
		if idx, exists := named[nameStr]; exists {
			return idx
		}
	}
	if raw, ok := AsString(resolved); ok {
		key := string(raw)
		if idx, exists := named[key]; exists {
			return idx
		}
		if idx, exists := named[DecodePDFTextString(raw)]; exists {
			return idx
		}
	}
	return -1
}

func (d *Document) buildNamedDests() map[string]int {
	out := make(map[string]int)
	root := d.rootDict()
	if root == nil {
		return out
	}

	if destsDict, ok := AsDict(d.Resolve(root.Get("Dests"))); ok {
		for k, v := range destsDict {
			if idx := d.resolveDestOnlyArray(v); idx >= 0 {
				out[string(k)] = idx
			}
		}
	}

	if namesDict, ok := AsDict(d.Resolve(root.Get("Names"))); ok {
		if destsTree, ok := AsDict(d.Resolve(namesDict.Get("Dests"))); ok {
			visited := make(map[int]bool)
			d.walkNameTree(destsTree, out, visited, 0)
		}
	}
	return out
}

func (d *Document) walkNameTree(node Dict, out map[string]int, visited map[int]bool, depth int) {
	if node == nil || depth > 32 {
		return
	}
	if namesArr, ok := AsArray(d.Resolve(node.Get("Names"))); ok {
		for i := 0; i+1 < len(namesArr); i += 2 {
			kBytes, ok := AsString(d.Resolve(namesArr[i]))
			if !ok {
				continue
			}
			if idx := d.resolveDestOnlyArray(namesArr[i+1]); idx >= 0 {
				out[string(kBytes)] = idx
				if dec := DecodePDFTextString(kBytes); dec != "" {
					out[dec] = idx
				}
			}
		}
	}
	if kidsArr, ok := AsArray(d.Resolve(node.Get("Kids"))); ok {
		for _, kid := range kidsArr {
			if ref, ok := AsRef(kid); ok {
				if visited[ref.Num] {
					continue
				}
				visited[ref.Num] = true
			}
			if kd, ok := AsDict(d.Resolve(kid)); ok {
				d.walkNameTree(kd, out, visited, depth+1)
			}
		}
	}
}

func (d *Document) resolveDestOnlyArray(v Object) int {
	res := d.Resolve(v)
	if dict, ok := AsDict(res); ok {
		res = d.Resolve(dict.Get("D"))
	}
	if arr, ok := AsArray(res); ok && len(arr) > 0 {
		if ref, ok := AsRef(arr[0]); ok {
			if idx, exists := d.pageByID[ref.Num]; exists {
				return idx
			}
		}
		if iv, ok := AsInt(d.Resolve(arr[0])); ok && iv >= 0 && int(iv) < len(d.pages) {
			return int(iv)
		}
	}
	return -1
}

// PageContentRaw returns the concatenated decoded content stream bytes for the page.
func (p *Page) PageContentRaw() ([]byte, error) {
	if p == nil || p.Dict == nil {
		return nil, nil
	}
	contents := p.Dict.Get("Contents")
	if contents == nil {
		return nil, nil
	}
	resolved := p.doc.Resolve(contents)
	var buf bytes.Buffer
	appendStream := func(obj Object) error {
		stm, ok := AsStream(p.doc.Resolve(obj))
		if !ok {
			return nil
		}
		decoded, err := p.doc.DecodeStream(stm)
		if err != nil {
			return err
		}
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.Write(decoded)
		return nil
	}

	switch v := resolved.(type) {
	case *Stream:
		if err := appendStream(v); err != nil {
			return nil, err
		}
	case Array:
		for _, item := range v {
			if err := appendStream(item); err != nil {
				return nil, err
			}
		}
	}
	return buf.Bytes(), nil
}

// PageLabel returns the formatted /Catalog /PageLabels label for 0-based page idx,
// or "" if the PDF defines no /PageLabels entry covering that page.
func (d *Document) PageLabel(idx int) string {
	if d == nil || idx < 0 {
		return ""
	}
	root := d.rootDict()
	if root == nil {
		return ""
	}
	plObj := d.Resolve(root.Get("PageLabels"))
	if plObj == nil {
		return ""
	}
	type pageLabelRange struct {
		startPage int
		style     string
		prefix    string
		startNum  int
	}
	var ranges []pageLabelRange
	visited := make(map[int]bool)
	var walk func(obj Object, depth int)
	walk = func(obj Object, depth int) {
		if depth > 64 || len(ranges) >= 4096 {
			return
		}
		if ref, ok := AsRef(obj); ok {
			if visited[ref.Num] {
				return
			}
			visited[ref.Num] = true
		}
		dict, ok := AsDict(d.Resolve(obj))
		if !ok {
			return
		}
		if nums, ok := AsArray(d.Resolve(dict.Get("Nums"))); ok {
			for i := 0; i+1 < len(nums) && len(ranges) < 4096; i += 2 {
				sp, ok := AsInt(d.Resolve(nums[i]))
				if !ok || sp < 0 {
					continue
				}
				ld, ok := AsDict(d.Resolve(nums[i+1]))
				if !ok {
					continue
				}
				style, _ := AsName(d.Resolve(ld.Get("S")))
				var prefix string
				if pBytes, ok := AsString(d.Resolve(ld.Get("P"))); ok {
					prefix = DecodePDFTextString(pBytes)
				}
				st := 1
				if stVal, ok := AsInt(d.Resolve(ld.Get("St"))); ok && stVal >= 1 {
					st = int(stVal)
				}
				ranges = append(ranges, pageLabelRange{
					startPage: int(sp),
					style:     style,
					prefix:    prefix,
					startNum:  st,
				})
			}
		}
		if kids, ok := AsArray(d.Resolve(dict.Get("Kids"))); ok {
			for _, kid := range kids {
				walk(kid, depth+1)
			}
		}
	}
	walk(plObj, 0)
	if len(ranges) == 0 {
		return ""
	}
	bestIdx := -1
	for i, r := range ranges {
		if r.startPage <= idx && (bestIdx < 0 || r.startPage >= ranges[bestIdx].startPage) {
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return ""
	}
	r := ranges[bestIdx]
	n := r.startNum + (idx - r.startPage)
	return r.prefix + formatPageLabelNum(r.style, n)
}

func formatPageLabelNum(style string, n int) string {
	switch style {
	case "D":
		return strconv.Itoa(n)
	case "R":
		return toRomanLabel(n, true)
	case "r":
		return toRomanLabel(n, false)
	case "A":
		return toAlphaLabel(n, true)
	case "a":
		return toAlphaLabel(n, false)
	default:
		return ""
	}
}

func toRomanLabel(n int, upper bool) string {
	if n <= 0 || n >= 4000 {
		if n <= 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	vals := [...]int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := [...]string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	if upper {
		return strings.ToUpper(b.String())
	}
	return b.String()
}

func toAlphaLabel(n int, upper bool) string {
	if n <= 0 || n > 10000 {
		return ""
	}
	letter := byte('a' + (n-1)%26)
	rep := (n-1)/26 + 1
	if upper {
		letter = byte('A' + (n-1)%26)
	}
	return strings.Repeat(string(letter), rep)
}

func (d *Document) pageTitleFromNumber(idx int) string {
	if lbl := d.PageLabel(idx); lbl != "" {
		return "Page " + lbl
	}
	return PageTitleFromNumber(idx)
}

// PageTitleFromNumber formats a fallback page title.
func PageTitleFromNumber(idx int) string {
	return "Page " + strconv.Itoa(idx+1)
}
