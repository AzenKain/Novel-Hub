package pdfdoc

import (
	"fmt"
	"math"
	"strings"
)

type matrix [6]float64

func identityMatrix() matrix {
	return matrix{1, 0, 0, 1, 0, 0}
}

func mulMatrix(a, b matrix) matrix {
	return matrix{
		a[0]*b[0] + a[1]*b[2],
		a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2],
		a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4],
		a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

func (m matrix) transform(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

// TextRun represents a decoded text span positioned in upright CropBox page space (y up, points).
type TextRun struct {
	Text       string
	Rect       [4]float64 // [x0, y0, x1, y1]
	FontSize   float64
	Bold       bool
	Italic     bool
	Color      [3]float64
	Rotation   float64
	IsArtifact bool
}

// PlacedImage records an image XObject reference painted on a page.
type PlacedImage struct {
	Name      string
	Ref       Ref
	Obj       *Stream
	Resources Dict
	Rect      [4]float64
}

// PageContent holds raw extracted runs, image placements, and ruled lines for one page.
type PageContent struct {
	Width  float64
	Height float64
	Runs   []TextRun
	Images []PlacedImage
	Rules  [][4]float64
}

type graphicsState struct {
	ctm        matrix
	fontName   string
	gsFontKey  string
	curFont    *fontDecoder
	fontSize   float64
	charSpace  float64
	wordSpace  float64
	hScale     float64 // percentage, default 100
	leading    float64
	rise       float64
	renderMode int
	fillCS     string
	fillColor  [3]float64
}

type textState struct {
	tm  matrix
	tlm matrix
}

type markedContentFrame struct {
	tag           string
	isArtifact    bool
	hasActualText bool
	actualText    string
	originals     []TextRun
	hasPaint      bool
	paintRect     [4]float64
}

func (f *markedContentFrame) addPaintRect(r [4]float64, pageW, pageH float64) {
	if r[2] <= r[0] || r[3] <= r[1] {
		return
	}
	// Ignore geometry wholly outside visible page bounds or NaN/Inf.
	if math.IsNaN(r[0]) || math.IsNaN(r[1]) || math.IsNaN(r[2]) || math.IsNaN(r[3]) {
		return
	}
	x0 := math.Max(r[0], 0)
	y0 := math.Max(r[1], 0)
	x1 := math.Min(r[2], pageW)
	y1 := math.Min(r[3], pageH)
	if x1 <= x0 || y1 <= y0 {
		return
	}
	if !f.hasPaint {
		f.paintRect = [4]float64{x0, y0, x1, y1}
		f.hasPaint = true
		return
	}
	f.paintRect[0] = math.Min(f.paintRect[0], x0)
	f.paintRect[1] = math.Min(f.paintRect[1], y0)
	f.paintRect[2] = math.Max(f.paintRect[2], x1)
	f.paintRect[3] = math.Max(f.paintRect[3], y1)
}

func pageNormMatrix(box [4]float64, rotate int) (matrix, float64, float64) {
	bw := box[2] - box[0]
	bh := box[3] - box[1]
	if bw <= 0 {
		bw = 612
	}
	if bh <= 0 {
		bh = 792
	}
	rot := ((rotate % 360) + 360) % 360
	switch rot {
	case 90:
		return matrix{0, -1, 1, 0, -box[1], box[2]}, bh, bw
	case 180:
		return matrix{-1, 0, 0, -1, box[2], box[3]}, bw, bh
	case 270:
		return matrix{0, 1, -1, 0, box[3], -box[0]}, bh, bw
	default:
		return matrix{1, 0, 0, 1, -box[0], -box[1]}, bw, bh
	}
}

func (p *Page) ExtractContent() (*PageContent, error) {
	if p.doc != nil && p.doc.pageContents != nil {
		if cached, ok := p.doc.pageContents[p.Index]; ok {
			return cached, nil
		}
	}

	raw, err := p.PageContentRaw()
	if err != nil {
		return nil, err
	}
	box := p.CropBox
	if box[2]-box[0] <= 0 || box[3]-box[1] <= 0 {
		box = p.MediaBox
	}
	normMat, w, h := pageNormMatrix(box, p.Rotate)

	pc := &PageContent{
		Width:  w,
		Height: h,
	}
	if len(raw) > 0 {
		gs := graphicsState{
			ctm:      normMat,
			fontSize: 12,
			hScale:   100,
		}
		interp := &contentInterpreter{
			doc:             p.doc,
			fontCache:       make(map[int]*fontDecoder),
			inlineFontCache: make(map[string]*fontDecoder),
			out:             pc,
		}
		interp.runStream(raw, p.Resources, gs, 0)
		// Flush unclosed /ActualText frames before page annotations (never merge annotations into open content replacement).
		interp.flushAllActualText()
		pc.Runs = dedupeRedrawnRuns(pc.Runs)
	}
	if len(pc.Runs) == 0 && len(raw) > 0 {
		// Still ensure annotations run cleanly even when content stream had zero text.
	}
	p.extractAnnotationRuns(pc, normMat)

	if p.doc != nil && p.doc.pageContents != nil {
		p.doc.pageContents[p.Index] = pc
	}
	return pc, nil
}

type contentInterpreter struct {
	doc             *Document
	fontCache       map[int]*fontDecoder
	inlineFontCache map[string]*fontDecoder
	out             *PageContent
	formCount       int
	mcStack         []markedContentFrame
	artifactDepth   int
}

const maxFormInvocationsPerPage = 20_000

func (ci *contentInterpreter) runStream(raw []byte, res Dict, gs graphicsState, depth int) {
	if depth > 16 || len(raw) == 0 {
		return
	}
	var stack []graphicsState
	ts := textState{tm: identityMatrix(), tlm: identityMatrix()}
	inText := false
	var pathBox [4]float64
	var pathSegs [][4]float64
	var curPX, curPY, subStartX, subStartY float64
	var hasCurPt bool
	hasPath := false
	addPathPt := func(x, y float64) {
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			return
		}
		if !hasPath {
			pathBox = [4]float64{x, y, x, y}
			hasPath = true
			return
		}
		pathBox[0] = math.Min(pathBox[0], x)
		pathBox[1] = math.Min(pathBox[1], y)
		pathBox[2] = math.Max(pathBox[2], x)
		pathBox[3] = math.Max(pathBox[3], y)
	}
	addRuleSeg := func(x0, y0, x1, y1 float64) {
		if len(pathSegs) < 64 {
			pathSegs = append(pathSegs, [4]float64{x0, y0, x1, y1})
		}
	}
	flushPaintedRules := func(op string) {
		if ci.out == nil || len(ci.out.Rules) >= 4096 {
			return
		}
		for _, seg := range pathSegs {
			tx0, ty0 := gs.ctm.transform(seg[0], seg[1])
			tx1, ty1 := gs.ctm.transform(seg[2], seg[3])
			r := [4]float64{math.Min(tx0, tx1), math.Min(ty0, ty1), math.Max(tx0, tx1), math.Max(ty0, ty1)}
			rw, rh := r[2]-r[0], r[3]-r[1]
			if (rw >= 6.0 && rh <= 3.0) || (rh >= 6.0 && rw <= 3.0) {
				if len(ci.out.Rules) < 4096 {
					ci.out.Rules = append(ci.out.Rules, r)
				}
			}
		}
		_ = op
	}

	fontMap := ci.subDict(res, "Font")
	xobjMap := ci.subDict(res, "XObject")
	gsMap := ci.subDict(res, "ExtGState")
	propMap := ci.subDict(res, "Properties")

	curFont := gs.curFont
	if curFont == nil && gs.fontName != "" {
		curFont = ci.getFont(fontMap, gs.fontName)
		gs.curFont = curFont
	}

	operands := make([]Object, 0, 16)
	lex := newLexer(raw, 0)

	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF {
			break
		}
		switch tok.kind {
		case tokInt:
			operands = append(operands, Int(tok.intVal))
		case tokFloat:
			operands = append(operands, Float(tok.fltVal))
		case tokName:
			operands = append(operands, Name(tok.str))
		case tokLiteralString:
			operands = append(operands, String{Bytes: tok.raw, IsHex: false})
		case tokHexString:
			operands = append(operands, String{Bytes: tok.raw, IsHex: true})
		case tokArrayStart:
			operands = append(operands, ci.readInlineArray(lex, depth+1))
		case tokDictStart:
			operands = append(operands, ci.readInlineDict(lex, depth+1))
		case tokKeyword:
			op := tok.str
			if op == "true" {
				operands = append(operands, Bool(true))
				continue
			}
			if op == "false" {
				operands = append(operands, Bool(false))
				continue
			}
			if op == "null" {
				operands = append(operands, Null{})
				continue
			}
			if op == "-" || op == "--" || op == "-+" || op == "+-" {
				operands = append(operands, Int(0))
				continue
			}
			if op == "BI" {
				ci.skipInlineImage(lex)
				operands = operands[:0]
				continue
			}

			switch op {
			case "q":
				if len(stack) < 64 {
					stack = append(stack, gs)
				}
			case "Q":
				if len(stack) > 0 {
					gs = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					curFont = gs.curFont
					if curFont == nil && gs.fontName != "" {
						curFont = ci.getFont(fontMap, gs.fontName)
						gs.curFont = curFont
					}
				}
			case "cm":
				if len(operands) >= 6 {
					m := matrixFromOperands(operands[len(operands)-6:])
					gs.ctm = mulMatrix(m, gs.ctm)
				}
			case "gs":
				if len(operands) >= 1 && gsMap != nil {
					if gname, ok := AsName(operands[len(operands)-1]); ok {
						if gsDict, ok := AsDict(ci.doc.Resolve(gsMap.Get(Name(gname)))); ok && gsDict != nil {
							if fArr, ok := AsArray(ci.doc.Resolve(gsDict.Get("Font"))); ok && len(fArr) >= 2 {
								var fd *fontDecoder
								if ref, ok := AsRef(fArr[0]); ok && ref.Num > 0 {
									if cached := ci.fontCache[ref.Num]; cached != nil {
										fd = cached
									} else {
										fd = ci.doc.getOrBuildFontDecoder(fArr[0])
										ci.fontCache[ref.Num] = fd
									}
									gs.gsFontKey = ""
								} else {
									key := fmt.Sprintf("gs:%s:%d", gname, ci.formCount)
									if cached := ci.inlineFontCache[key]; cached != nil {
										fd = cached
									} else {
										fd = ci.doc.getOrBuildFontDecoder(fArr[0])
										ci.inlineFontCache[key] = fd
									}
									gs.gsFontKey = key
								}
								curFont = fd
								gs.curFont = fd
								gs.fontName = ""
								if sz, ok := AsFloat(ci.doc.Resolve(fArr[1])); ok {
									gs.fontSize = sz
								}
							}
						}
					}
				}
			case "BMC":
				tag := ""
				if len(operands) >= 1 {
					tag, _ = AsName(operands[len(operands)-1])
				}
				frame := markedContentFrame{tag: tag, isArtifact: tag == "Artifact"}
				if frame.isArtifact {
					ci.artifactDepth++
				}
				ci.mcStack = append(ci.mcStack, frame)
			case "BDC":
				var tag string
				var props Dict
				if len(operands) >= 2 {
					tag, _ = AsName(operands[len(operands)-2])
					switch p := operands[len(operands)-1].(type) {
					case Dict:
						props = p
					case Name:
						if propMap != nil {
							props, _ = AsDict(ci.doc.Resolve(propMap.Get(p)))
						}
					}
				}
				frame := markedContentFrame{tag: tag, isArtifact: tag == "Artifact"}
				if props != nil {
					if atBytes, ok := AsString(ci.doc.Resolve(props.Get("ActualText"))); ok {
						frame.hasActualText = true
						frame.actualText = DecodePDFTextString(atBytes)
					}
				}
				if frame.isArtifact {
					ci.artifactDepth++
				}
				ci.mcStack = append(ci.mcStack, frame)
			case "EMC":
				if len(ci.mcStack) > 0 {
					top := ci.mcStack[len(ci.mcStack)-1]
					ci.mcStack = ci.mcStack[:len(ci.mcStack)-1]
					if top.isArtifact && ci.artifactDepth > 0 {
						ci.artifactDepth--
					}
					ci.flushActualTextFrame(&top)
				}
			case "BT":
				inText = true
				ts = textState{tm: identityMatrix(), tlm: identityMatrix()}
			case "ET":
				inText = false
			case "Tf":
				if len(operands) >= 2 {
					if fn, ok := AsName(operands[len(operands)-2]); ok {
						gs.fontName = fn
						gs.gsFontKey = ""
						curFont = ci.getFont(fontMap, fn)
						gs.curFont = curFont
					}
					if sz, ok := AsFloat(operands[len(operands)-1]); ok {
						gs.fontSize = sz
					}
				}
			case "Tc":
				if len(operands) >= 1 {
					if v, ok := AsFloat(operands[len(operands)-1]); ok {
						gs.charSpace = v
					}
				}
			case "Tw":
				if len(operands) >= 1 {
					if v, ok := AsFloat(operands[len(operands)-1]); ok {
						gs.wordSpace = v
					}
				}
			case "Tz":
				if len(operands) >= 1 {
					if v, ok := AsFloat(operands[len(operands)-1]); ok && v != 0 {
						gs.hScale = v
					}
				}
			case "TL":
				if len(operands) >= 1 {
					if v, ok := AsFloat(operands[len(operands)-1]); ok {
						gs.leading = v
					}
				}
			case "Ts":
				if len(operands) >= 1 {
					if v, ok := AsFloat(operands[len(operands)-1]); ok {
						gs.rise = v
					}
				}
			case "Tr":
				if len(operands) >= 1 {
					if v, ok := AsInt(operands[len(operands)-1]); ok {
						gs.renderMode = int(v)
					}
				}
			case "cs":
				if len(operands) >= 1 {
					if csName, ok := AsName(operands[len(operands)-1]); ok {
						gs.fillCS = csName
					}
				}
			case "sc", "scn":
				if nums := trailingFloats(operands, 4); len(nums) > 0 {
					switch {
					case len(nums) >= 4 && (gs.fillCS == "DeviceCMYK" || gs.fillCS == "" || len(nums) == 4):
						base := nums[len(nums)-4:]
						gs.fillColor = cmykToRGB(base[0], base[1], base[2], base[3])
					case len(nums) >= 3 && (gs.fillCS == "DeviceRGB" || gs.fillCS == "" || len(nums) == 3):
						base := nums[len(nums)-3:]
						gs.fillColor = [3]float64{base[0], base[1], base[2]}
					default:
						v := nums[len(nums)-1]
						gs.fillColor = [3]float64{v, v, v}
					}
				}
			case "Td":
				if len(operands) >= 2 && inText {
					tx, _ := AsFloat(operands[len(operands)-2])
					ty, _ := AsFloat(operands[len(operands)-1])
					ts.tlm = mulMatrix(matrix{1, 0, 0, 1, tx, ty}, ts.tlm)
					ts.tm = ts.tlm
				}
			case "TD":
				if len(operands) >= 2 && inText {
					tx, _ := AsFloat(operands[len(operands)-2])
					ty, _ := AsFloat(operands[len(operands)-1])
					gs.leading = -ty
					ts.tlm = mulMatrix(matrix{1, 0, 0, 1, tx, ty}, ts.tlm)
					ts.tm = ts.tlm
				}
			case "Tm":
				if len(operands) >= 6 && inText {
					m := matrixFromOperands(operands[len(operands)-6:])
					ts.tm = m
					ts.tlm = m
				}
			case "T*":
				if inText {
					ts.tlm = mulMatrix(matrix{1, 0, 0, 1, 0, -gs.leading}, ts.tlm)
					ts.tm = ts.tlm
				}
			case "g":
				if len(operands) >= 1 {
					if g, ok := AsFloat(operands[len(operands)-1]); ok {
						gs.fillColor = [3]float64{g, g, g}
					}
				}
			case "rg":
				if len(operands) >= 3 {
					r, _ := AsFloat(operands[len(operands)-3])
					g, _ := AsFloat(operands[len(operands)-2])
					b, _ := AsFloat(operands[len(operands)-1])
					gs.fillColor = [3]float64{r, g, b}
				}
			case "k":
				if len(operands) >= 4 {
					c, _ := AsFloat(operands[len(operands)-4])
					m, _ := AsFloat(operands[len(operands)-3])
					y, _ := AsFloat(operands[len(operands)-2])
					k, _ := AsFloat(operands[len(operands)-1])
					gs.fillColor = cmykToRGB(c, m, y, k)
				}
			case "Tj":
				if len(operands) >= 1 && inText {
					if rawStr, ok := AsString(operands[len(operands)-1]); ok {
						ci.emitTextBytes(rawStr, curFont, &gs, &ts)
					}
				}
			case "'":
				if len(operands) >= 1 && inText {
					ts.tlm = mulMatrix(matrix{1, 0, 0, 1, 0, -gs.leading}, ts.tlm)
					ts.tm = ts.tlm
					if rawStr, ok := AsString(operands[len(operands)-1]); ok {
						ci.emitTextBytes(rawStr, curFont, &gs, &ts)
					}
				}
			case "\"":
				if len(operands) >= 3 && inText {
					if aw, ok := AsFloat(operands[len(operands)-3]); ok {
						gs.wordSpace = aw
					}
					if ac, ok := AsFloat(operands[len(operands)-2]); ok {
						gs.charSpace = ac
					}
					ts.tlm = mulMatrix(matrix{1, 0, 0, 1, 0, -gs.leading}, ts.tlm)
					ts.tm = ts.tlm
					if rawStr, ok := AsString(operands[len(operands)-1]); ok {
						ci.emitTextBytes(rawStr, curFont, &gs, &ts)
					}
				}
			case "TJ":
				if len(operands) >= 1 && inText {
					if arr, ok := AsArray(operands[len(operands)-1]); ok {
						ci.emitTJArray(arr, curFont, &gs, &ts)
					}
				}
			case "m":
				if len(operands) >= 2 {
					x, _ := AsFloat(operands[len(operands)-2])
					y, _ := AsFloat(operands[len(operands)-1])
					addPathPt(x, y)
					curPX, curPY = x, y
					subStartX, subStartY = x, y
					hasCurPt = true
				}
			case "l":
				if len(operands) >= 2 {
					x, _ := AsFloat(operands[len(operands)-2])
					y, _ := AsFloat(operands[len(operands)-1])
					addPathPt(x, y)
					if hasCurPt {
						addRuleSeg(curPX, curPY, x, y)
					}
					curPX, curPY = x, y
					hasCurPt = true
				}
			case "h":
				if hasCurPt {
					addRuleSeg(curPX, curPY, subStartX, subStartY)
					curPX, curPY = subStartX, subStartY
				}
			case "c":
				if len(operands) >= 6 {
					for pi := len(operands) - 6; pi < len(operands); pi += 2 {
						x, _ := AsFloat(operands[pi])
						y, _ := AsFloat(operands[pi+1])
						addPathPt(x, y)
						curPX, curPY = x, y
					}
					hasCurPt = true
				}
			case "v", "y":
				if len(operands) >= 4 {
					for pi := len(operands) - 4; pi < len(operands); pi += 2 {
						x, _ := AsFloat(operands[pi])
						y, _ := AsFloat(operands[pi+1])
						addPathPt(x, y)
						curPX, curPY = x, y
					}
					hasCurPt = true
				}
			case "re":
				if len(operands) >= 4 {
					x, _ := AsFloat(operands[len(operands)-4])
					y, _ := AsFloat(operands[len(operands)-3])
					w, _ := AsFloat(operands[len(operands)-2])
					h, _ := AsFloat(operands[len(operands)-1])
					addPathPt(x, y)
					addPathPt(x+w, y+h)
					rx0, ry0 := math.Min(x, x+w), math.Min(y, y+h)
					rx1, ry1 := math.Max(x, x+w), math.Max(y, y+h)
					rw, rh := rx1-rx0, ry1-ry0
					if (rw >= 6 && rh <= 3) || (rh >= 6 && rw <= 3) {
						addRuleSeg(rx0, ry0, rx1, ry1)
					} else if rw >= 6 && rh >= 6 {
						addRuleSeg(rx0, ry0, rx1, ry0)
						addRuleSeg(rx0, ry1, rx1, ry1)
						addRuleSeg(rx0, ry0, rx0, ry1)
						addRuleSeg(rx1, ry0, rx1, ry1)
					}
					curPX, curPY = x, y
					subStartX, subStartY = x, y
					hasCurPt = true
				}
			case "S", "s", "f", "F", "f*", "B", "B*", "b", "b*":
				if hasPath {
					flushPaintedRules(op)
					if af := ci.outerActualFrame(); af != nil {
						tr := transformRectBox(gs.ctm, pathBox)
						af.addPaintRect(tr, ci.out.Width, ci.out.Height)
					}
					hasPath = false
					pathSegs = pathSegs[:0]
					hasCurPt = false
				}
			case "n":
				hasPath = false
				pathSegs = pathSegs[:0]
				hasCurPt = false
			case "Do":
				if len(operands) >= 1 {
					if xname, ok := AsName(operands[len(operands)-1]); ok {
						ci.handleDo(xname, xobjMap, res, gs, depth)
					}
				}
			}
			operands = operands[:0]
		}
	}
}

func (ci *contentInterpreter) readInlineArray(lex *lexer, depth int) Array {
	if depth > 32 {
		return nil
	}
	var out Array
	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF || tok.kind == tokArrayEnd {
			return out
		}
		switch tok.kind {
		case tokInt:
			out = append(out, Int(tok.intVal))
		case tokFloat:
			out = append(out, Float(tok.fltVal))
		case tokName:
			out = append(out, Name(tok.str))
		case tokLiteralString:
			out = append(out, String{Bytes: tok.raw, IsHex: false})
		case tokHexString:
			out = append(out, String{Bytes: tok.raw, IsHex: true})
		case tokArrayStart:
			out = append(out, ci.readInlineArray(lex, depth+1))
		case tokDictStart:
			out = append(out, ci.readInlineDict(lex, depth+1))
		}
	}
}

func (ci *contentInterpreter) readInlineDict(lex *lexer, depth int) Dict {
	if depth > 32 {
		return nil
	}
	d := make(Dict)
	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF || tok.kind == tokDictEnd {
			return d
		}
		if tok.kind != tokName {
			continue
		}
		valTok := lex.nextToken()
		var val Object = Null{}
		switch valTok.kind {
		case tokInt:
			val = Int(valTok.intVal)
		case tokFloat:
			val = Float(valTok.fltVal)
		case tokName:
			val = Name(valTok.str)
		case tokLiteralString:
			val = String{Bytes: valTok.raw, IsHex: false}
		case tokHexString:
			val = String{Bytes: valTok.raw, IsHex: true}
		case tokArrayStart:
			val = ci.readInlineArray(lex, depth+1)
		case tokDictStart:
			val = ci.readInlineDict(lex, depth+1)
		case tokKeyword:
			switch valTok.str {
			case "true":
				val = Bool(true)
			case "false":
				val = Bool(false)
			}
		}
		d[Name(tok.str)] = val
	}
}

func (ci *contentInterpreter) skipInlineImage(lex *lexer) {
	// Consume dictionary entries cleanly up to the "ID" keyword.
	for {
		tok := lex.nextToken()
		if tok.kind == tokEOF {
			return
		}
		if tok.kind == tokKeyword && tok.str == "ID" {
			break
		}
		switch tok.kind {
		case tokArrayStart:
			_ = ci.readInlineArray(lex, 1)
		case tokDictStart:
			_ = ci.readInlineDict(lex, 1)
		}
	}

	data := lex.data
	if lex.pos < len(data) && isPDFWhitespace(data[lex.pos]) {
		lex.pos++
	}
	for lex.pos+1 < len(data) {
		if data[lex.pos] == 'E' && data[lex.pos+1] == 'I' &&
			(lex.pos == 0 || isPDFWhitespace(data[lex.pos-1]) || isPDFDelimiter(data[lex.pos-1])) &&
			(lex.pos+2 == len(data) || isPDFWhitespace(data[lex.pos+2]) || isPDFDelimiter(data[lex.pos+2])) {
			after := lex.pos + 2
			scan := after
			for scan < len(data) && isPDFWhitespace(data[scan]) {
				scan++
			}
			// Guard against random binary "EI" bytes inside compressed inline images by checking next stream token is EOF or printable PDF ASCII.
			if scan == len(data) || (data[scan] >= 0x21 && data[scan] <= 0x7E) {
				lex.pos = after
				return
			}
		}
		lex.pos++
	}
	lex.pos = len(data)
}

func (ci *contentInterpreter) outerActualFrame() *markedContentFrame {
	for i := 0; i < len(ci.mcStack); i++ {
		if ci.mcStack[i].hasActualText {
			return &ci.mcStack[i]
		}
	}
	return nil
}

func (ci *contentInterpreter) flushAllActualText() {
	for i := len(ci.mcStack) - 1; i >= 0; i-- {
		frame := ci.mcStack[i]
		if frame.isArtifact && ci.artifactDepth > 0 {
			ci.artifactDepth--
		}
		ci.flushActualTextFrame(&frame)
	}
	ci.mcStack = nil
}

func canMergeActualRuns(runs []TextRun) bool {
	if len(runs) <= 1 {
		return true
	}
	base := runs[0]
	rad := base.Rotation * math.Pi / 180.0
	u0x, u0y := math.Cos(rad), math.Sin(rad)
	nx, ny := -u0y, u0x
	cx0 := (base.Rect[0] + base.Rect[2]) * 0.5
	cy0 := (base.Rect[1] + base.Rect[3]) * 0.5
	firstH := math.Max(math.Abs(base.Rect[3]-base.Rect[1]), math.Max(base.FontSize, 6.0))
	tMin := cx0*nx + cy0*ny
	tMax := tMin
	for _, r := range runs[1:] {
		rRad := r.Rotation * math.Pi / 180.0
		ux, uy := math.Cos(rRad), math.Sin(rRad)
		dot := u0x*ux + u0y*uy
		cross := math.Abs(u0x*uy - u0y*ux)
		if dot <= 0 || cross > 0.15 {
			return false
		}
		cx := (r.Rect[0] + r.Rect[2]) * 0.5
		cy := (r.Rect[1] + r.Rect[3]) * 0.5
		t := cx*nx + cy*ny
		if t < tMin {
			tMin = t
		}
		if t > tMax {
			tMax = t
		}
		if tMax-tMin > 2.0*firstH {
			return false
		}
	}
	return true
}

func (ci *contentInterpreter) flushActualTextFrame(frame *markedContentFrame) {
	if frame == nil || !frame.hasActualText {
		return
	}
	// If nested inside an outer /ActualText frame, only the outermost /ActualText controls emissions.
	if outer := ci.outerActualFrame(); outer != nil {
		outer.originals = append(outer.originals, frame.originals...)
		if frame.hasPaint {
			outer.addPaintRect(frame.paintRect, ci.out.Width, ci.out.Height)
		}
		return
	}
	if frame.actualText == "" {
		// Empty /ActualText () suppresses enclosed visual text.
		return
	}
	if len(frame.originals) > 0 {
		if !canMergeActualRuns(frame.originals) {
			ci.out.Runs = append(ci.out.Runs, frame.originals...)
			return
		}
		merged := frame.originals[0]
		merged.Text = frame.actualText
		for _, r := range frame.originals[1:] {
			merged.Rect[0] = math.Min(merged.Rect[0], r.Rect[0])
			merged.Rect[1] = math.Min(merged.Rect[1], r.Rect[1])
			merged.Rect[2] = math.Max(merged.Rect[2], r.Rect[2])
			merged.Rect[3] = math.Max(merged.Rect[3], r.Rect[3])
		}
		if frame.isArtifact {
			merged.IsArtifact = true
		}
		ci.out.Runs = append(ci.out.Runs, merged)
		return
	}
	// Fallback for /ActualText wrapping vector paths or images without Unicode glyphs.
	if frame.hasPaint {
		w := frame.paintRect[2] - frame.paintRect[0]
		h := frame.paintRect[3] - frame.paintRect[1]
		if w > 0 && h > 0 && w <= 512 && h <= 512 {
			fs := h
			if fs < 6 {
				fs = 6
			} else if fs > 72 {
				fs = 72
			}
			ci.out.Runs = append(ci.out.Runs, TextRun{
				Text:       frame.actualText,
				Rect:       frame.paintRect,
				FontSize:   fs,
				IsArtifact: frame.isArtifact,
			})
		}
	}
}

func transformRectBox(m matrix, b [4]float64) [4]float64 {
	x0, y0 := m.transform(b[0], b[1])
	x1, y1 := m.transform(b[2], b[1])
	x2, y2 := m.transform(b[0], b[3])
	x3, y3 := m.transform(b[2], b[3])
	return [4]float64{
		math.Min(math.Min(x0, x1), math.Min(x2, x3)),
		math.Min(math.Min(y0, y1), math.Min(y2, y3)),
		math.Max(math.Max(x0, x1), math.Max(x2, x3)),
		math.Max(math.Max(y0, y1), math.Max(y2, y3)),
	}
}

func (ci *contentInterpreter) appendRunWithActualText(run TextRun) {
	if ci.artifactDepth > 0 {
		run.IsArtifact = true
	}
	if af := ci.outerActualFrame(); af != nil {
		af.originals = append(af.originals, run)
		return
	}
	ci.out.Runs = append(ci.out.Runs, run)
}

func computeRunMetrics(trm matrix, fontSize float64) (effSize, rot float64) {
	yScale := math.Hypot(trm[2], trm[3])
	xScale := math.Hypot(trm[0], trm[1])
	if yScale <= 1e-4 && xScale > 1e-4 {
		yScale = xScale
	}
	effSize = math.Abs(fontSize) * yScale
	if effSize <= 0.1 {
		effSize = math.Max(math.Abs(fontSize), yScale)
	}
	if effSize <= 0.1 {
		effSize = 12
	}
	rot = math.Atan2(trm[1], trm[0]) * 180.0 / math.Pi
	return effSize, rot
}

func (ci *contentInterpreter) emitTextBytes(raw []byte, fd *fontDecoder, gs *graphicsState, ts *textState) {
	if len(raw) == 0 {
		return
	}
	if fd == nil {
		fd = &fontDecoder{defaultWidth: 500}
		fd.initSingleByteEncoding("WinAnsiEncoding")
	}

	txt, advance, _ := fd.DecodeStringDetailed(raw, gs.charSpace, gs.wordSpace, gs.fontSize, gs.hScale)
	trm := mulMatrix(ts.tm, gs.ctm)

	var x0, y0, x1, y1 float64
	if fd.isVertical {
		x0, y0 = trm.transform(0, -advance)
		x1, y1 = trm.transform(gs.fontSize, 0)
		ts.tm[4] += -advance * ts.tm[2]
		ts.tm[5] += -advance * ts.tm[3]
	} else {
		yLo, yHi := 0.0, 1.0
		if fd.type3HasExtent {
			yLo, yHi = fd.type3YLo, fd.type3YHi
		}
		x0, y0 = trm.transform(0, gs.rise+gs.fontSize*yLo)
		x1, y1 = trm.transform(advance, gs.rise+gs.fontSize*yHi)
		ts.tm[4] += advance * ts.tm[0]
		ts.tm[5] += advance * ts.tm[1]
	}

	if txt == "" {
		return
	}
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	effSize, rot := computeRunMetrics(trm, gs.fontSize)
	if fd.type3HasExtent {
		effSize *= (fd.type3YHi - fd.type3YLo)
	}
	ci.appendRunWithActualText(TextRun{
		Text:     txt,
		Rect:     [4]float64{x0, y0, x1, y1},
		FontSize: effSize,
		Bold:     fd.isBold || gs.renderMode == 2,
		Italic:   fd.isItalic,
		Color:    gs.fillColor,
		Rotation: rot,
	})
}

func (ci *contentInterpreter) emitTJArray(arr Array, fd *fontDecoder, gs *graphicsState, ts *textState) {
	if fd == nil {
		fd = &fontDecoder{defaultWidth: 500}
		fd.initSingleByteEncoding("WinAnsiEncoding")
	}
	scaleX := gs.hScale / 100.0
	spaceThresh := math.Max(90.0, fd.SpaceWidth()*0.38)
	splitJumpThresh := math.Max(650.0, fd.SpaceWidth()*2.2)

	var chunk strings.Builder
	var trmStart matrix
	var startX, startY, endX, endY float64
	hasText := false

	flushChunk := func() {
		if !hasText {
			return
		}
		x0, x1 := startX, endX
		y0, y1 := startY, endY
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		effSize, rot := computeRunMetrics(trmStart, gs.fontSize)
		if fd.type3HasExtent {
			effSize *= (fd.type3YHi - fd.type3YLo)
		}
		ci.appendRunWithActualText(TextRun{
			Text:     chunk.String(),
			Rect:     [4]float64{x0, y0, x1, y1},
			FontSize: effSize,
			Bold:     fd.isBold || gs.renderMode == 2,
			Italic:   fd.isItalic,
			Color:    gs.fillColor,
			Rotation: rot,
		})
		chunk.Reset()
		hasText = false
	}

	for _, item := range arr {
		switch v := item.(type) {
		case String:
			s, adv, _ := fd.DecodeStringDetailed(v.Bytes, gs.charSpace, gs.wordSpace, gs.fontSize, gs.hScale)
			if s != "" && !hasText {
				trmStart = mulMatrix(ts.tm, gs.ctm)
				startX, startY = trmStart.transform(0, gs.rise)
				endX, endY = startX, startY
			}
			if fd.isVertical {
				ts.tm[4] += -adv * ts.tm[2]
				ts.tm[5] += -adv * ts.tm[3]
			} else {
				ts.tm[4] += adv * ts.tm[0]
				ts.tm[5] += adv * ts.tm[1]
			}
			if s != "" {
				chunk.WriteString(s)
				hasText = true
				curTRM := mulMatrix(ts.tm, gs.ctm)
				var ex, ey float64
				if fd.isVertical {
					ex, ey = curTRM.transform(gs.fontSize, 0)
				} else {
					ex, ey = curTRM.transform(0, gs.rise+gs.fontSize)
				}
				endX, endY = ex, ey
			}
		case Int, Float:
			adj, _ := AsFloat(v)
			// Split into separate TextRun on large column/tab jumps or significant backward reposition.
			if hasText && (-adj >= splitJumpThresh || adj > 200) {
				flushChunk()
			} else if hasText && -adj >= spaceThresh && !strings.HasSuffix(chunk.String(), " ") {
				chunk.WriteByte(' ')
			}
			tx := -(adj / 1000.0) * gs.fontSize * scaleX
			if fd.isVertical {
				ts.tm[4] += -tx * ts.tm[2]
				ts.tm[5] += -tx * ts.tm[3]
			} else {
				ts.tm[4] += tx * ts.tm[0]
				ts.tm[5] += tx * ts.tm[1]
			}
		}
	}
	flushChunk()
}

func dedupeRedrawnRuns(runs []TextRun) []TextRun {
	if len(runs) <= 1 {
		return runs
	}
	drop := make([]bool, len(runs))
	for i := 0; i < len(runs); i++ {
		if drop[i] {
			continue
		}
		ti := strings.TrimSpace(runs[i].Text)
		if ti == "" {
			continue
		}
		tol := 0.18 * math.Max(runs[i].FontSize, 6.0)
		glyphW := math.Max(runs[i].Rect[2]-runs[i].Rect[0], 0.5)
		maxDX := math.Min(tol, 0.45*glyphW)
		limit := i + 9
		if limit > len(runs) {
			limit = len(runs)
		}
		for j := i + 1; j < limit; j++ {
			if drop[j] {
				continue
			}
			if strings.TrimSpace(runs[j].Text) != ti {
				continue
			}
			if math.Abs(runs[j].FontSize-runs[i].FontSize) > 0.5 {
				continue
			}
			dx := math.Abs(runs[j].Rect[0] - runs[i].Rect[0])
			dy := math.Abs(runs[j].Rect[1] - runs[i].Rect[1])
			dxRight := math.Abs(runs[j].Rect[2] - runs[i].Rect[2])
			if dx <= maxDX && dxRight <= maxDX && dy <= tol {
				drop[j] = true
				if dx > 0.01 || dy > 0.01 {
					runs[i].Bold = true
				}
			}
		}
	}
	out := make([]TextRun, 0, len(runs))
	for i, r := range runs {
		if !drop[i] {
			out = append(out, r)
		}
	}
	return out
}

func (ci *contentInterpreter) handleDo(name string, xobjMap, pageRes Dict, gs graphicsState, depth int) {
	if xobjMap == nil {
		return
	}
	rawRef := xobjMap.Get(Name(name))
	if rawRef == nil {
		return
	}
	ref, _ := AsRef(rawRef)
	stm, ok := AsStream(ci.doc.Resolve(rawRef))
	if !ok || stm == nil {
		return
	}
	subtype, _ := stm.Dict.GetName("Subtype")
	switch subtype {
	case "Image":
		if im, ok := AsBool(ci.doc.Resolve(stm.Dict.Get("ImageMask"))); ok && im {
			return
		}
		x0, y0 := gs.ctm.transform(0, 0)
		x1, y1 := gs.ctm.transform(1, 0)
		x2, y2 := gs.ctm.transform(0, 1)
		x3, y3 := gs.ctm.transform(1, 1)
		minX := math.Min(math.Min(x0, x1), math.Min(x2, x3))
		maxX := math.Max(math.Max(x0, x1), math.Max(x2, x3))
		minY := math.Min(math.Min(y0, y1), math.Min(y2, y3))
		maxY := math.Max(math.Max(y0, y1), math.Max(y2, y3))
		rect := [4]float64{minX, minY, maxX, maxY}
		if af := ci.outerActualFrame(); af != nil {
			af.addPaintRect(rect, ci.out.Width, ci.out.Height)
		}
		ci.out.Images = append(ci.out.Images, PlacedImage{
			Name:      name,
			Ref:       ref,
			Obj:       stm,
			Resources: pageRes,
			Rect:      rect,
		})
	case "Form":
		ci.formCount++
		if ci.formCount > maxFormInvocationsPerPage {
			return
		}
		decoded, err := ci.doc.DecodeStream(stm)
		if err != nil {
			return
		}
		formGS := gs
		if mArr, ok := AsArray(ci.doc.Resolve(stm.Dict.Get("Matrix"))); ok && len(mArr) >= 6 {
			fm := matrixFromOperands(mArr)
			formGS.ctm = mulMatrix(fm, formGS.ctm)
		}
		formRes := pageRes
		if fr, ok := AsDict(ci.doc.Resolve(stm.Dict.Get("Resources"))); ok && fr != nil {
			if ci.doc != nil {
				formRes = ci.doc.mergeResourceDicts(pageRes, fr)
			} else {
				formRes = fr
			}
		}
		savedMCLen := len(ci.mcStack)
		savedArtDepth := ci.artifactDepth
		ci.runStream(decoded, formRes, formGS, depth+1)
		if len(ci.mcStack) > savedMCLen {
			ci.mcStack = ci.mcStack[:savedMCLen]
		}
		ci.artifactDepth = savedArtDepth
	}
}

func trailingFloats(ops []Object, maxN int) []float64 {
	start := len(ops)
	for start > 0 && len(ops)-start < maxN {
		if _, ok := AsFloat(ops[start-1]); !ok {
			break
		}
		start--
	}
	if start == len(ops) {
		return nil
	}
	out := make([]float64, 0, len(ops)-start)
	for _, o := range ops[start:] {
		if f, ok := AsFloat(o); ok {
			out = append(out, f)
		}
	}
	return out
}

func (ci *contentInterpreter) subDict(res Dict, key Name) Dict {
	if res == nil {
		return nil
	}
	d, _ := AsDict(ci.doc.Resolve(res.Get(key)))
	return d
}

func (ci *contentInterpreter) getFont(fontMap Dict, name string) *fontDecoder {
	if fontMap == nil {
		key := "default:" + name
		if fd, ok := ci.inlineFontCache[key]; ok {
			return fd
		}
		fd := ci.doc.getOrBuildFontDecoder(nil)
		ci.inlineFontCache[key] = fd
		return fd
	}
	obj := fontMap.Get(Name(name))
	if ref, ok := AsRef(obj); ok && ref.Num > 0 {
		if fd, ok := ci.fontCache[ref.Num]; ok {
			return fd
		}
		fd := ci.doc.getOrBuildFontDecoder(obj)
		ci.fontCache[ref.Num] = fd
		return fd
	}
	key := fmt.Sprintf("inline:%p:%s", fontMap, name)
	if fd, ok := ci.inlineFontCache[key]; ok {
		return fd
	}
	fd := ci.doc.getOrBuildFontDecoder(obj)
	ci.inlineFontCache[key] = fd
	return fd
}

func matrixFromOperands(ops []Object) matrix {
	m := identityMatrix()
	for i := 0; i < 6 && i < len(ops); i++ {
		if f, ok := AsFloat(ops[i]); ok {
			m[i] = f
		}
	}
	return m
}

func cmykToRGB(c, m, y, k float64) [3]float64 {
	r := (1 - c) * (1 - k)
	g := (1 - m) * (1 - k)
	b := (1 - y) * (1 - k)
	return [3]float64{r, g, b}
}
