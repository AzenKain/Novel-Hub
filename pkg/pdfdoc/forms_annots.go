package pdfdoc

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"io"
	"strings"
	"unicode/utf16"
)

const (
	maxAnnotsPerPage = 2000
	maxFormFields    = 4096
	maxXFABytes      = 8 << 20
	maxXFATextBytes  = 4 << 20
)

func (p *Page) extractAnnotationRuns(pc *PageContent, normMat matrix) {
	if p == nil || p.doc == nil || p.Dict == nil || pc == nil {
		return
	}
	annotsArr, ok := AsArray(p.doc.Resolve(p.Dict.Get("Annots")))
	if !ok || len(annotsArr) == 0 {
		return
	}
	limit := len(annotsArr)
	if limit > maxAnnotsPerPage {
		limit = maxAnnotsPerPage
	}

	needAppearances := p.doc.acroFormNeedAppearances()
	seenRefs := make(map[int]bool)

	for i := 0; i < limit; i++ {
		if ref, isRef := AsRef(annotsArr[i]); isRef && ref.Num > 0 {
			if seenRefs[ref.Num] {
				continue
			}
			seenRefs[ref.Num] = true
		}
		aDict, ok := AsDict(p.doc.Resolve(annotsArr[i]))
		if !ok || aDict == nil {
			continue
		}
		// Skip Hidden (bit 1 = 2) and NoView (bit 5 = 32) annotations.
		if f, hasF := AsInt(p.doc.Resolve(aDict.Get("F"))); hasF && (f&(2|32)) != 0 {
			continue
		}
		subtype, _ := aDict.GetName("Subtype")
		switch subtype {
		case "Popup", "Screen", "Movie", "RichMedia", "3D", "PrinterMark", "TrapNet", "Watermark":
			continue
		}

		rawBox, hasBox := p.doc.parseBox(aDict.Get("Rect"))
		if !hasBox {
			continue
		}
		rect := transformRectBox(normMat, rawBox)
		if rect[2] <= rect[0] && rect[3] <= rect[1] {
			continue
		}

		// Collect fallback text before deciding whether /AP /N suffices.
		var fallback string
		isWidget := subtype == "Widget"
		if isWidget {
			fallback = p.doc.widgetFallbackText(aDict)
		} else {
			if ct, ok := AsString(p.doc.Resolve(aDict.Get("Contents"))); ok {
				fallback = strings.TrimSpace(normalizePDFNewlines(DecodePDFTextString(ct)))
			}
		}

		var apRuns []TextRun
		if !(isWidget && needAppearances) {
			apRuns = p.extractAnnotAppearanceRuns(aDict, rect)
		}
		if len(apRuns) > 0 {
			pc.Runs = append(pc.Runs, apRuns...)
			continue
		}
		if fallback != "" {
			h := rect[3] - rect[1]
			fs := h * 0.65
			if fs < 8 {
				fs = 8
			} else if fs > 18 {
				fs = 18
			}
			pc.Runs = append(pc.Runs, TextRun{
				Text:     fallback,
				Rect:     rect,
				FontSize: fs,
			})
		}
	}
}

func (p *Page) extractAnnotAppearanceRuns(aDict Dict, pageRect [4]float64) []TextRun {
	apDict, ok := AsDict(p.doc.Resolve(aDict.Get("AP")))
	if !ok || apDict == nil {
		return nil
	}
	nObj := apDict.Get("N")
	if nObj == nil {
		return nil
	}
	var apStm *Stream
	resolvedN := p.doc.Resolve(nObj)
	switch v := resolvedN.(type) {
	case *Stream:
		apStm = v
	case Dict:
		asName, okAS := aDict.GetName("AS")
		if okAS && asName != "" && asName != "Off" {
			if st, okSt := AsStream(p.doc.Resolve(v.Get(Name(asName)))); okSt {
				apStm = st
			}
		}
		if apStm == nil {
			for k, sub := range v {
				if k == "Off" {
					continue
				}
				if st, okSt := AsStream(p.doc.Resolve(sub)); okSt {
					apStm = st
					break
				}
			}
		}
	}
	if apStm == nil {
		return nil
	}
	decoded, err := p.doc.DecodeStream(apStm)
	if err != nil || len(decoded) == 0 {
		return nil
	}
	bbox := [4]float64{0, 0, pageRect[2] - pageRect[0], pageRect[3] - pageRect[1]}
	if b, okB := p.doc.parseBox(apStm.Dict.Get("BBox")); okB && b[2] > b[0] && b[3] > b[1] {
		bbox = b
	}
	mat := identityMatrix()
	if mArr, okM := AsArray(p.doc.Resolve(apStm.Dict.Get("Matrix"))); okM && len(mArr) >= 6 {
		mat = matrixFromOperands(mArr)
	}
	tb := transformRectBox(mat, bbox)
	bw, bh := tb[2]-tb[0], tb[3]-tb[1]
	rw, rh := pageRect[2]-pageRect[0], pageRect[3]-pageRect[1]
	if bw <= 0 || bh <= 0 || rw <= 0 || rh <= 0 {
		return nil
	}
	sx, sy := rw/bw, rh/bh
	fit := matrix{sx, 0, 0, sy, pageRect[0] - tb[0]*sx, pageRect[1] - tb[1]*sy}
	apCTM := mulMatrix(mat, fit)

	var apRes Dict
	if fr, okR := AsDict(p.doc.Resolve(apStm.Dict.Get("Resources"))); okR && fr != nil {
		apRes = p.doc.mergeResourceDicts(p.Resources, fr)
	} else {
		apRes = p.Resources
	}

	subPC := &PageContent{}
	ci := &contentInterpreter{
		doc:             p.doc,
		fontCache:       make(map[int]*fontDecoder),
		inlineFontCache: make(map[string]*fontDecoder),
		out:             subPC,
	}
	gs := graphicsState{ctm: apCTM, fontSize: 12, hScale: 100}
	ci.runStream(decoded, apRes, gs, 1)
	ci.flushAllActualText()
	return subPC.Runs
}

func (d *Document) acroFormDict() Dict {
	root := d.rootDict()
	if root == nil {
		return nil
	}
	af, _ := AsDict(d.Resolve(root.Get("AcroForm")))
	return af
}

func (d *Document) acroFormNeedAppearances() bool {
	af := d.acroFormDict()
	if af == nil {
		return false
	}
	b, _ := AsBool(d.Resolve(af.Get("NeedAppearances")))
	return b
}

func (d *Document) lookupInheritedFieldObj(dDict Dict, key Name) Object {
	cur := dDict
	for depth := 0; depth < 32 && cur != nil; depth++ {
		if v := cur.Get(key); v != nil {
			return d.Resolve(v)
		}
		parentRef := cur.Get("Parent")
		if parentRef == nil {
			break
		}
		parent, ok := AsDict(d.Resolve(parentRef))
		if !ok {
			break
		}
		cur = parent
	}
	return nil
}

func (d *Document) widgetFallbackText(aDict Dict) string {
	ftObj := d.lookupInheritedFieldObj(aDict, "FT")
	ft, _ := AsName(ftObj)
	ffObj := d.lookupInheritedFieldObj(aDict, "Ff")
	ff, _ := AsInt(ffObj)

	switch ft {
	case "Btn":
		// PushButton (bit 16 = 1<<16): label caption /MK /CA; CheckBox/Radio keep appearance-only unless active value isn't useful text.
		if ff&(1<<16) != 0 {
			if mk, okMK := AsDict(d.Resolve(aDict.Get("MK"))); okMK && mk != nil {
				if ca, okCA := AsString(d.Resolve(mk.Get("CA"))); okCA {
					return strings.TrimSpace(DecodePDFTextString(ca))
				}
			}
		}
		return ""
	case "Tx":
		if ff&(1<<13) != 0 { // Password field
			return ""
		}
		vObj := d.lookupInheritedFieldObj(aDict, "V")
		return d.fieldValueString(vObj)
	case "Ch":
		optObj := d.lookupInheritedFieldObj(aDict, "Opt")
		vObj := d.lookupInheritedFieldObj(aDict, "V")
		if disp := d.choiceDisplayText(optObj, d.lookupInheritedFieldObj(aDict, "I"), vObj); disp != "" {
			return disp
		}
		return d.fieldValueString(vObj)
	case "Sig":
		return ""
	default:
		// Generic widget with /V fallback if /FT omitted
		if vObj := d.lookupInheritedFieldObj(aDict, "V"); vObj != nil {
			return d.fieldValueString(vObj)
		}
	}
	return ""
}

func (d *Document) fieldValueString(vObj Object) string {
	switch v := d.Resolve(vObj).(type) {
	case String:
		return strings.TrimSpace(normalizePDFNewlines(DecodePDFTextString(v.Bytes)))
	case *Stream:
		if b, err := d.DecodeStream(v); err == nil {
			return strings.TrimSpace(normalizePDFNewlines(DecodePDFTextString(b)))
		}
	case Array:
		var parts []string
		for _, it := range v {
			if s := d.fieldValueString(it); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	case Name:
		if string(v) != "" && string(v) != "Off" {
			return string(v)
		}
	}
	return ""
}

func (d *Document) choiceDisplayText(optObj, idxObj, vObj Object) string {
	type optPair struct {
		export  string
		display string
	}
	var pairs []optPair
	if optArr, ok := AsArray(d.Resolve(optObj)); ok {
		for _, item := range optArr {
			resolved := d.Resolve(item)
			switch ov := resolved.(type) {
			case String:
				s := strings.TrimSpace(DecodePDFTextString(ov.Bytes))
				pairs = append(pairs, optPair{export: s, display: s})
			case Array:
				if len(ov) >= 2 {
					eStr, _ := AsString(d.Resolve(ov[0]))
					dStr, _ := AsString(d.Resolve(ov[1]))
					pairs = append(pairs, optPair{
						export:  strings.TrimSpace(DecodePDFTextString(eStr)),
						display: strings.TrimSpace(DecodePDFTextString(dStr)),
					})
				} else if len(ov) == 1 {
					eStr, _ := AsString(d.Resolve(ov[0]))
					s := strings.TrimSpace(DecodePDFTextString(eStr))
					pairs = append(pairs, optPair{export: s, display: s})
				}
			}
		}
	}
	if len(pairs) == 0 {
		return ""
	}
	var selected []string
	if vStr := d.fieldValueString(vObj); vStr != "" {
		// Match /V against export value(s).
		for _, p := range pairs {
			if p.export == vStr || p.display == vStr {
				selected = append(selected, p.display)
				break
			}
		}
	}
	if len(selected) == 0 {
		if iArr, okI := AsArray(d.Resolve(idxObj)); okI {
			for _, it := range iArr {
				if idx, okIdx := AsInt(d.Resolve(it)); okIdx && idx >= 0 && int(idx) < len(pairs) {
					selected = append(selected, pairs[idx].display)
				}
			}
		}
	}
	return strings.Join(selected, ", ")
}

func normalizePDFNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// ExtractFormAndXFAText extracts non-empty field values from AcroForm /Fields and XFA packets.
func (d *Document) ExtractFormAndXFAText() []string {
	if d == nil {
		return nil
	}
	af := d.acroFormDict()
	if af == nil {
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	addVal := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}

	// 1. Collect XFA datasets / template static text if /XFA present.
	if xfaObj := af.Get("XFA"); xfaObj != nil {
		for _, txt := range d.extractXFAText(xfaObj) {
			addVal(txt)
		}
	}

	// 2. Collect orphan /AcroForm /Fields values (for headless fields not already bound on page /Annots).
	visited := make(map[int]bool)
	if fieldsArr, ok := AsArray(d.Resolve(af.Get("Fields"))); ok {
		count := 0
		var walkField func(obj Object, depth int)
		walkField = func(obj Object, depth int) {
			if depth > 32 || count >= maxFormFields {
				return
			}
			if ref, isRef := AsRef(obj); isRef && ref.Num > 0 {
				if visited[ref.Num] {
					return
				}
				visited[ref.Num] = true
			}
			fDict, ok := AsDict(d.Resolve(obj))
			if !ok || fDict == nil {
				return
			}
			count++
			if val := d.widgetFallbackText(fDict); val != "" {
				addVal(val)
			}
			if kids, okK := AsArray(d.Resolve(fDict.Get("Kids"))); okK {
				for _, k := range kids {
					walkField(k, depth+1)
				}
			}
		}
		for _, rootF := range fieldsArr {
			walkField(rootF, 0)
		}
	}
	return out
}

func (d *Document) isDynamicXFA(af Dict) bool {
	if af == nil {
		return false
	}
	if xfa := af.Get("XFA"); xfa == nil {
		return false
	}
	if nr, ok := AsBool(d.Resolve(d.rootDict().Get("NeedsRendering"))); ok && nr {
		return true
	}
	fieldsArr, hasFields := AsArray(d.Resolve(af.Get("Fields")))
	return !hasFields || len(fieldsArr) == 0
}

func (d *Document) extractXFAText(xfaObj Object) []string {
	var streams []*Stream
	resolved := d.Resolve(xfaObj)
	switch x := resolved.(type) {
	case *Stream:
		streams = append(streams, x)
	case Array:
		// [name, stream, name, stream, ...]
		for i := 0; i+1 < len(x); i += 2 {
			nameStr, _ := AsString(d.Resolve(x[i]))
			pktName := strings.ToLower(DecodePDFTextString(nameStr))
			if pktName != "" && pktName != "template" && pktName != "datasets" && pktName != "xdp" {
				continue
			}
			if stm, ok := AsStream(d.Resolve(x[i+1])); ok && stm != nil {
				streams = append(streams, stm)
			}
		}
	}

	var out []string
	totalBytes := 0
	for _, stm := range streams {
		raw, err := d.DecodeStream(stm)
		if err != nil || len(raw) == 0 || len(raw) > maxXFABytes {
			continue
		}
		xmlStr := decodeXFAPacketXML(raw)
		if xmlStr == "" {
			continue
		}
		dec := xml.NewDecoder(strings.NewReader(xmlStr))
		var stack []string
		inSkipTag := func() bool {
			for _, tag := range stack {
				switch tag {
				case "script", "calculate", "validate", "bind", "connect", "desc", "extras", "font", "border", "ui", "submit":
					return true
				}
			}
			return false
		}
		var curText strings.Builder
		collectHere := false
		for {
			tok, err := dec.Token()
			if err == io.EOF || err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				local := strings.ToLower(t.Name.Local)
				stack = append(stack, local)
				inDatasets := false
				for _, s := range stack {
					if s == "data" || s == "datasets" {
						inDatasets = true
						break
					}
				}
				collectHere = !inSkipTag() && (local == "text" || local == "value" || local == "p" || local == "span" || inDatasets)
				curText.Reset()
			case xml.CharData:
				if collectHere && !inSkipTag() && totalBytes < maxXFATextBytes {
					curText.Write(t)
				}
			case xml.EndElement:
				if collectHere {
					s := strings.TrimSpace(curText.String())
					if s != "" {
						out = append(out, s)
						totalBytes += len(s)
					}
				}
				curText.Reset()
				collectHere = false
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
		}
	}
	return out
}

func decodeXFAPacketXML(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		b := raw[2:]
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, binary.BigEndian.Uint16(b[i:i+2]))
		}
		return string(utf16.Decode(u))
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		b := raw[2:]
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, binary.LittleEndian.Uint16(b[i:i+2]))
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
}
