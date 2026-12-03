package deckdoc

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// PowerPoint 95 (PowerPoint 7.0) 16-byte record stream parser.
const (
	ppt95RecRoot            = 3
	ppt95RecDocument        = 1000
	ppt95RecDocumentAtom    = 1001
	ppt95RecSlideBox        = 1005
	ppt95RecSlide           = 1006
	ppt95RecSlideAtom       = 1007
	ppt95RecNotes           = 1008
	ppt95RecMainMaster      = 1016
	ppt95RecList            = 2000
	ppt95RecColorScheme     = 2031
	ppt95RecObjects         = 3000
	ppt95RecGroup           = 3001
	ppt95RecFormat          = 3005
	ppt95RecArrowheads      = 3007
	ppt95RecShape           = 3008
	ppt95RecGeometry        = 3009
	ppt95RecPlaceholder     = 3010
	ppt95RecPlaceholderAtom = 3011
	ppt95RecLine            = 3014
	ppt95RecLineAtom        = 3015
	ppt95RecFreeform        = 3016
	ppt95RecFreeformAtom    = 3017
	ppt95RecPoints          = 3035
	ppt95RecText            = 4001
	ppt95RecTextBody        = 4002
	ppt95RecTextAtom        = 4003
)

type ppt95Rec struct {
	kind     uint32
	instance uint32
	tag      uint32
	data     []byte
}

func readPPT95Rec(b []byte, at int) (ppt95Rec, int, bool) {
	if at < 0 || at+16 > len(b) {
		return ppt95Rec{}, at, false
	}
	kind := binary.LittleEndian.Uint32(b[at : at+4])
	inst := binary.LittleEndian.Uint32(b[at+4 : at+8])
	length := binary.LittleEndian.Uint32(b[at+8 : at+12])
	tag := binary.LittleEndian.Uint32(b[at+12 : at+16])
	start := at + 16
	end := start + int(length)
	if int(length) < 0 || end > len(b) || end < start {
		end = len(b)
	}
	return ppt95Rec{kind: kind, instance: inst, tag: tag, data: b[start:end]}, end, true
}

func iterPPT95Records(b []byte, fn func(ppt95Rec) bool) {
	off := 0
	for off+16 <= len(b) {
		r, next, ok := readPPT95Rec(b, off)
		if !ok || next <= off {
			break
		}
		if !fn(r) {
			break
		}
		off = next
	}
}

func findPPT95Child(b []byte, kind uint32) (ppt95Rec, bool) {
	var found ppt95Rec
	var ok bool
	iterPPT95Records(b, func(r ppt95Rec) bool {
		if r.kind == kind {
			found = r
			ok = true
			return false
		}
		return true
	})
	return found, ok
}

// isPPT95DocumentStream detects a PowerPoint 95 binary stream (16-byte record tree
// starting with root type 3 -> Document 1000 with instance 0xFFFF and DocumentAtom 1001).
func isPPT95DocumentStream(stream []byte) bool {
	if len(stream) < 48 {
		return false
	}
	root, _, ok := readPPT95Rec(stream, 0)
	if !ok || root.kind != ppt95RecRoot {
		return false
	}
	doc, _, ok := readPPT95Rec(root.data, 0)
	if !ok || doc.kind != ppt95RecDocument || doc.instance != 0xFFFF {
		return false
	}
	atom, hasAtom := findPPT95Child(doc.data, ppt95RecDocumentAtom)
	return hasAtom && len(atom.data) >= 36
}

func parsePPT95Stream(ppDoc []byte, streams map[string][]byte) (*Deck, error) {
	root, _, ok := readPPT95Rec(ppDoc, 0)
	if !ok {
		return nil, fmt.Errorf("invalid PPT95 root record")
	}
	docRec, _, ok := readPPT95Rec(root.data, 0)
	if !ok || docRec.kind != ppt95RecDocument {
		return nil, fmt.Errorf("missing PPT95 document record")
	}

	deck := NewDeck(FormatPPT)
	if summary, ok := streams["\x05SummaryInformation"]; ok {
		parseOLESummaryMeta(summary, &deck.Metadata)
	}

	if atom, hasAtom := findPPT95Child(docRec.data, ppt95RecDocumentAtom); hasAtom && len(atom.data) >= 8 {
		sx := int64(int32(binary.LittleEndian.Uint32(atom.data[0:4])))
		sy := int64(int32(binary.LittleEndian.Uint32(atom.data[4:8])))
		if sx > 0 && sy > 0 {
			deck.SlideWidthPt = masterToPt(sx)
			deck.SlideHeightPt = masterToPt(sy)
		}
	}

	defaultScheme := [8]string{"#FFFFFF", "#000000", "#969696", "#000000", "#00CC99", "#3333CC", "#CCCCFF", "#B2B2B2"}
	masterSchemes := make(map[uint32][8]string)
	var firstMasterScheme *[8]string

	var slides []ppt95Rec
	iterPPT95Records(docRec.data, func(r ppt95Rec) bool {
		if r.kind != ppt95RecList {
			return true
		}
		iterPPT95Records(r.data, func(item ppt95Rec) bool {
			switch item.kind {
			case ppt95RecMainMaster:
				if len(masterSchemes) < 256 {
					id := uint32(0)
					if sa, ok := findPPT95Child(item.data, ppt95RecSlideAtom); ok && len(sa.data) >= 4 {
						id = binary.LittleEndian.Uint32(sa.data[0:4])
					}
					sc := parsePPT95Scheme(item.data, defaultScheme)
					masterSchemes[id] = sc
					if firstMasterScheme == nil {
						cp := sc
						firstMasterScheme = &cp
					}
				}
			case ppt95RecSlide:
				if len(slides) < MaxSlides {
					slides = append(slides, item)
				}
			}
			return true
		})
		return true
	})

	cx := deck.SlideWidthPt * 0.5
	cy := deck.SlideHeightPt * 0.5

	for idx, sr := range slides {
		if idx >= MaxSlides {
			break
		}
		sa, hasSA := findPPT95Child(sr.data, ppt95RecSlideAtom)
		if !hasSA || len(sa.data) < 4 {
			continue
		}
		scheme := defaultScheme
		if firstMasterScheme != nil {
			scheme = *firstMasterScheme
		}
		if len(sa.data) >= 8 {
			mID := binary.LittleEndian.Uint32(sa.data[4:8])
			if mSc, ok := masterSchemes[mID]; ok {
				scheme = mSc
			}
		}
		if len(findPPT95SchemeCandidate(sr.data)) >= 32 {
			scheme = parsePPT95Scheme(sr.data, scheme)
		}

		sl := Slide{
			Index:      idx,
			Number:     idx + 1,
			Background: &Fill{Kind: "solid", Color: scheme[0], Opacity: 1},
		}
		if sl.Background.Color == "" {
			sl.Background.Color = "#FFFFFF"
		}

		if objs, ok := findPPT95Child(sr.data, ppt95RecObjects); ok {
			sl.Elements = parsePPT95Objects(objs.data, cx, cy, scheme, 0)
		}

		if notes, ok := findPPT95Child(sr.data, ppt95RecNotes); ok {
			if objs, ok := findPPT95Child(notes.data, ppt95RecObjects); ok {
				var lines []string
				for _, nel := range parsePPT95Objects(objs.data, cx, cy, scheme, 0) {
					if nel.Text != nil {
						if t := strings.TrimSpace(textBodyPlainText(nel.Text)); t != "" {
							lines = append(lines, t)
						}
					}
				}
				sl.Notes = strings.Join(lines, "\n")
			}
		}

		sl.Title = extractSlideTitle(sl.Elements)
		deck.Slides = append(deck.Slides, sl)
	}
	return deck, nil
}

func findPPT95SchemeCandidate(data []byte) []byte {
	var cand []byte
	iterPPT95Records(data, func(r ppt95Rec) bool {
		if r.kind == ppt95RecColorScheme && len(r.data) >= 32 {
			cand = r.data
			return false
		}
		return true
	})
	return cand
}

func parsePPT95Scheme(data []byte, fallback [8]string) [8]string {
	raw := findPPT95SchemeCandidate(data)
	if len(raw) < 32 {
		return fallback
	}
	return parsePPTColorSchemeAtom(raw[:32], fallback)
}

func parsePPT95Objects(data []byte, cx, cy float64, scheme [8]string, depth int) []Element {
	if depth >= MaxGroupDepth {
		return nil
	}
	var out []Element
	iterPPT95Records(data, func(r ppt95Rec) bool {
		if len(out) >= MaxElementsPerSlide {
			return false
		}
		switch r.kind {
		case ppt95RecShape, ppt95RecPlaceholder:
			if el, ok := parsePPT95Shape(r, cx, cy, scheme); ok {
				out = append(out, el)
			}
		case ppt95RecLine:
			if el, ok := parsePPT95Line(r, cx, cy, scheme); ok {
				out = append(out, el)
			}
		case ppt95RecFreeform:
			if el, ok := parsePPT95Freeform(r, cx, cy, scheme); ok {
				out = append(out, el)
			}
		case ppt95RecGroup:
			if list, ok := findPPT95Child(r.data, ppt95RecList); ok {
				for _, sub := range parsePPT95Objects(list.data, cx, cy, scheme, depth+1) {
					if len(out) < MaxElementsPerSlide {
						out = append(out, sub)
					}
				}
			}
		}
		return true
	})
	return out
}

func ppt95CenterBoxToSlide(l, t, r, b int32, cx, cy float64) (float64, float64, float64, float64) {
	x1 := cx + masterToPt(int64(l))
	y1 := cy + masterToPt(int64(t))
	x2 := cx + masterToPt(int64(r))
	y2 := cy + masterToPt(int64(b))
	x := math.Min(x1, x2)
	y := math.Min(y1, y2)
	w := math.Max(1, math.Abs(x2-x1))
	h := math.Max(1, math.Abs(y2-y1))
	return x, y, w, h
}

func ppt95ShapeCodeToPreset(code uint8) string {
	switch code {
	case 0:
		return "rect"
	case 1:
		return "roundRect"
	case 2:
		return "ellipse"
	case 3:
		return "diamond"
	case 4:
		return "triangle"
	case 5:
		return "rtTriangle"
	case 6:
		return "parallelogram"
	case 7:
		return "trapezoid"
	case 8:
		return "hexagon"
	case 9:
		return "octagon"
	case 10:
		return "plus"
	case 11:
		return "star5"
	case 12, 13:
		return "rightArrow"
	case 14:
		return "homePlate"
	case 15:
		return "cube"
	case 16:
		return "wedgeRoundRectCallout"
	case 17:
		return "star16"
	case 18:
		return "arc"
	case 20:
		return "plaque"
	case 21:
		return "can"
	default:
		return "rect"
	}
}

func parsePPT95Format(data []byte, scheme [8]string) (*Fill, *Stroke) {
	rec, ok := findPPT95Child(data, ppt95RecFormat)
	if !ok || len(rec.data) < 8 {
		return nil, nil
	}
	var fill *Fill
	if raw := binary.LittleEndian.Uint32(rec.data[0:4]); raw != 0 && rec.data[3] != 0xFF {
		if hex, hok := resolvePPTColor(raw, scheme); hok {
			fill = &Fill{Kind: "solid", Color: hex, Opacity: 1}
		}
	}
	var stroke *Stroke
	if len(rec.data) >= 16 {
		lraw := binary.LittleEndian.Uint32(rec.data[8:12])
		if rec.data[11] != 0xFF {
			if lhex, lok := resolvePPTColor(lraw, scheme); lok {
				stroke = &Stroke{Color: lhex, Opacity: 1, WidthPt: 1.0, Dash: "solid"}
			}
		}
	}
	return fill, stroke
}

func parsePPT95Text(data []byte, scheme [8]string) *TextBody {
	var textStr string
	defColor := scheme[1]
	if defColor == "" {
		defColor = "#000000"
	}
	iterPPT95Records(data, func(r ppt95Rec) bool {
		switch r.kind {
		case ppt95RecTextBody, ppt95RecText:
			if sub, ok := findPPT95Child(r.data, ppt95RecTextAtom); ok && len(sub.data) > 4 {
				textStr = strings.ReplaceAll(decodePPTCP1252(sub.data[4:]), "\r", "\n")
			} else if tRec, ok := findPPT95Child(r.data, ppt95RecText); ok {
				if sub, ok := findPPT95Child(tRec.data, ppt95RecTextAtom); ok && len(sub.data) > 4 {
					textStr = strings.ReplaceAll(decodePPTCP1252(sub.data[4:]), "\r", "\n")
				}
			}
		case ppt95RecTextAtom:
			if len(r.data) > 4 {
				textStr = strings.ReplaceAll(decodePPTCP1252(r.data[4:]), "\r", "\n")
			}
		}
		return textStr == ""
	})
	textStr = strings.TrimRight(strings.TrimSpace(textStr), "\x00")
	if textStr == "" {
		return nil
	}
	lines := strings.Split(textStr, "\n")
	tb := &TextBody{Wrap: true, FontScale: 1, MarginLeftPt: 7.2, MarginRightPt: 7.2, MarginTopPt: 3.6, MarginBottomPt: 3.6}
	for _, ln := range lines {
		ln = strings.TrimRight(ln, "\x00")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		tb.Paragraphs = append(tb.Paragraphs, TextParagraph{
			Runs: []TextRun{{Text: ln, FontSizePt: 18, Color: defColor}},
		})
	}
	if len(tb.Paragraphs) == 0 {
		return nil
	}
	return tb
}

func parsePPT95Shape(r ppt95Rec, cx, cy float64, scheme [8]string) (Element, bool) {
	geom, ok := findPPT95Child(r.data, ppt95RecGeometry)
	if !ok || len(geom.data) < 24 {
		return Element{}, false
	}
	shapeCode := geom.data[0]
	l := int32(binary.LittleEndian.Uint32(geom.data[8:12]))
	t := int32(binary.LittleEndian.Uint32(geom.data[12:16]))
	rr := int32(binary.LittleEndian.Uint32(geom.data[16:20]))
	b := int32(binary.LittleEndian.Uint32(geom.data[20:24]))
	x, y, w, h := ppt95CenterBoxToSlide(l, t, rr, b, cx, cy)
	prst := ppt95ShapeCodeToPreset(shapeCode)

	fill, stroke := parsePPT95Format(r.data, scheme)
	el := Element{
		Kind:       ElementShape,
		X:          x,
		Y:          y,
		Width:      w,
		Height:     h,
		Opacity:    1,
		PresetGeom: prst,
		SVGPath:    PresetGeomSVGPath(prst, w, h, nil),
		ViewBoxW:   w,
		ViewBoxH:   h,
		Fill:       fill,
		Stroke:     stroke,
		Text:       parsePPT95Text(r.data, scheme),
	}
	if r.kind == ppt95RecPlaceholder {
		if ph, ok := findPPT95Child(r.data, ppt95RecPlaceholderAtom); ok && len(ph.data) >= 1 {
			switch ph.data[0] {
			case 1, 0x0C:
				el.PlaceholderType = "title"
			case 0x0F:
				el.PlaceholderType = "ctrTitle"
			case 0x10:
				el.PlaceholderType = "subTitle"
			case 2, 0x0D:
				el.PlaceholderType = "body"
			case 6:
				el.PlaceholderType = "dt"
			case 7:
				el.PlaceholderType = "sldNum"
			case 8:
				el.PlaceholderType = "ftr"
			}
		}
	}
	return el, el.Text != nil || el.Fill != nil || el.Stroke != nil
}

func parsePPT95Line(r ppt95Rec, cx, cy float64, scheme [8]string) (Element, bool) {
	la, ok := findPPT95Child(r.data, ppt95RecLineAtom)
	if !ok || len(la.data) < 16 {
		return Element{}, false
	}
	x1 := int32(binary.LittleEndian.Uint32(la.data[0:4]))
	y1 := int32(binary.LittleEndian.Uint32(la.data[4:8]))
	x2 := int32(binary.LittleEndian.Uint32(la.data[8:12]))
	y2 := int32(binary.LittleEndian.Uint32(la.data[12:16]))
	x, y, w, h := ppt95CenterBoxToSlide(x1, y1, x2, y2, cx, cy)
	_, stroke := parsePPT95Format(r.data, scheme)
	if stroke == nil {
		stroke = &Stroke{Color: "#000000", WidthPt: 1, Opacity: 1, Dash: "solid"}
	}
	return Element{
		Kind:       ElementConnector,
		X:          x,
		Y:          y,
		Width:      w,
		Height:     h,
		FlipH:      x2 < x1,
		FlipV:      y2 < y1,
		Opacity:    1,
		PresetGeom: "line",
		SVGPath:    PresetGeomSVGPath("line", w, h, nil),
		ViewBoxW:   w,
		ViewBoxH:   h,
		Stroke:     stroke,
	}, true
}

func parsePPT95Freeform(r ppt95Rec, cx, cy float64, scheme [8]string) (Element, bool) {
	fa, ok := findPPT95Child(r.data, ppt95RecFreeformAtom)
	if !ok || len(fa.data) < 16 {
		return Element{}, false
	}
	l := int32(binary.LittleEndian.Uint32(fa.data[0:4]))
	t := int32(binary.LittleEndian.Uint32(fa.data[4:8]))
	rr := int32(binary.LittleEndian.Uint32(fa.data[8:12]))
	b := int32(binary.LittleEndian.Uint32(fa.data[12:16]))
	closed := len(fa.data) >= 34 && (fa.data[33]&1 != 0)
	x, y, w, h := ppt95CenterBoxToSlide(l, t, rr, b, cx, cy)

	ptsRec, hasPts := findPPT95Child(r.data, ppt95RecPoints)
	if !hasPts || len(ptsRec.data) < 10 {
		return Element{}, false
	}
	cnt := int(binary.LittleEndian.Uint16(ptsRec.data[0:2]))
	if cnt <= 0 || cnt > 8192 {
		cnt = (len(ptsRec.data) - 2) / 8
	}
	var sb strings.Builder
	for i := 0; i < cnt && 2+i*8+8 <= len(ptsRec.data); i++ {
		off := 2 + i*8
		px := cx + masterToPt(int64(int32(binary.LittleEndian.Uint32(ptsRec.data[off:off+4])))) - x
		py := cy + masterToPt(int64(int32(binary.LittleEndian.Uint32(ptsRec.data[off+4:off+8])))) - y
		if i == 0 {
			fmt.Fprintf(&sb, "M %.2f %.2f", px, py)
		} else {
			fmt.Fprintf(&sb, " L %.2f %.2f", px, py)
		}
	}
	if closed && sb.Len() > 0 {
		sb.WriteString(" Z")
	}
	fill, stroke := parsePPT95Format(r.data, scheme)
	return Element{
		Kind:       ElementShape,
		X:          x,
		Y:          y,
		Width:      w,
		Height:     h,
		Opacity:    1,
		PresetGeom: "",
		SVGPath:    sb.String(),
		ViewBoxW:   w,
		ViewBoxH:   h,
		Fill:       fill,
		Stroke:     stroke,
	}, sb.Len() > 0
}
