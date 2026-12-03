package deckdoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

type odpEquationDef struct {
	name    string
	formula string
}

// evalODPEnhancedGeometry evaluates ODF draw:enhanced-geometry attributes and child draw:equation formulas
// into an SVG path scaled into [0..targetW] x [0..targetH].
func evalODPEnhancedGeometry(viewBox, enhancedPath, modifiers string, equations []odpEquationDef, targetW, targetH float64) string {
	enhancedPath = strings.TrimSpace(enhancedPath)
	if enhancedPath == "" {
		return ""
	}
	vx, vy, vw, vh := 0.0, 0.0, 21600.0, 21600.0
	if fields := strings.Fields(viewBox); len(fields) >= 4 {
		x0, e0 := strconv.ParseFloat(fields[0], 64)
		y0, e1 := strconv.ParseFloat(fields[1], 64)
		w0, e2 := strconv.ParseFloat(fields[2], 64)
		h0, e3 := strconv.ParseFloat(fields[3], 64)
		if e0 == nil && e1 == nil && e2 == nil && e3 == nil && w0 > 0 && h0 > 0 {
			vx, vy, vw, vh = x0, y0, w0, h0
		}
	}
	if targetW <= 0 {
		targetW = 1
	}
	if targetH <= 0 {
		targetH = 1
	}

	vars := map[string]float64{
		"left":      vx,
		"top":       vy,
		"right":     vx + vw,
		"bottom":    vy + vh,
		"width":     vw,
		"height":    vh,
		"xstretch":  targetW / math.Max(1e-9, vw),
		"ystretch":  targetH / math.Max(1e-9, vh),
		"hasstroke": 1,
		"hasfill":   1,
		"logwidth":  vw,
		"logheight": vh,
		"pi":        math.Pi,
	}

	var mods []float64
	for _, mf := range strings.Fields(modifiers) {
		if v, err := strconv.ParseFloat(mf, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			mods = append(mods, v)
		}
	}

	for _, eq := range equations {
		if eq.name == "" {
			continue
		}
		vars[eq.name] = evalODFFormula(eq.formula, vars, mods)
	}

	sx := targetW / vw
	sy := targetH / vh
	mapX := func(x float64) float64 { return (x - vx) * sx }
	mapY := func(y float64) float64 { return (y - vy) * sy }

	toks := tokenizeODFPath(enhancedPath)
	if len(toks) == 0 {
		return ""
	}

	var sb strings.Builder
	readNum := func(idx *int) (float64, bool) {
		if *idx >= len(toks) || isODFPathCmd(toks[*idx]) {
			return 0, false
		}
		v := resolveODFPathToken(toks[*idx], vars, mods)
		*idx++
		return v, true
	}

	curCmd := byte(0)
	var curX, curY float64
	i := 0
	for i < len(toks) && sb.Len() < 256*1024 {
		tok := toks[i]
		if isODFPathCmd(tok) {
			curCmd = tok[0]
			i++
			switch curCmd {
			case 'Z', 'z':
				sb.WriteString("Z ")
				curCmd = 0
			case 'N', 'n', 'F', 'f', 'S', 's':
				// End-of-subpath / fill / stroke directives: no coordinate args.
				curCmd = 0
			}
			continue
		}
		if curCmd == 0 {
			break
		}
		switch curCmd {
		case 'M', 'm':
			x, ok1 := readNum(&i)
			y, ok2 := readNum(&i)
			if !ok1 || !ok2 {
				break
			}
			curX, curY = x, y
			fmt.Fprintf(&sb, "M %.2f %.2f ", mapX(x), mapY(y))
			curCmd = 'L'
		case 'L', 'l':
			x, ok1 := readNum(&i)
			y, ok2 := readNum(&i)
			if !ok1 || !ok2 {
				break
			}
			curX, curY = x, y
			fmt.Fprintf(&sb, "L %.2f %.2f ", mapX(x), mapY(y))
		case 'C', 'c':
			x1, o1 := readNum(&i)
			y1, o2 := readNum(&i)
			x2, o3 := readNum(&i)
			y2, o4 := readNum(&i)
			x, o5 := readNum(&i)
			y, o6 := readNum(&i)
			if !o1 || !o2 || !o3 || !o4 || !o5 || !o6 {
				break
			}
			curX, curY = x, y
			fmt.Fprintf(&sb, "C %.2f %.2f %.2f %.2f %.2f %.2f ", mapX(x1), mapY(y1), mapX(x2), mapY(y2), mapX(x), mapY(y))
		case 'Q', 'q':
			x1, o1 := readNum(&i)
			y1, o2 := readNum(&i)
			x, o3 := readNum(&i)
			y, o4 := readNum(&i)
			if !o1 || !o2 || !o3 || !o4 {
				break
			}
			curX, curY = x, y
			fmt.Fprintf(&sb, "Q %.2f %.2f %.2f %.2f ", mapX(x1), mapY(y1), mapX(x), mapY(y))
		case 'X', 'x', 'Y', 'y':
			// ODF elliptical quadrant X (x first) / Y (y first)
			x, o1 := readNum(&i)
			y, o2 := readNum(&i)
			if !o1 || !o2 {
				break
			}
			rx := math.Abs(x - curX)
			ry := math.Abs(y - curY)
			if rx > 1e-6 && ry > 1e-6 {
				sweep := 1
				if ((x - curX) * (y - curY)) < 0 {
					sweep = 0
				}
				if curCmd == 'Y' || curCmd == 'y' {
					sweep = 1 - sweep
				}
				fmt.Fprintf(&sb, "A %.2f %.2f 0 0 %d %.2f %.2f ", rx*sx, ry*sy, sweep, mapX(x), mapY(y))
			} else {
				fmt.Fprintf(&sb, "L %.2f %.2f ", mapX(x), mapY(y))
			}
			curX, curY = x, y
		case 'A', 'B', 'W', 'V', 'a', 'b', 'w', 'v':
			// (x1 y1 x2 y2 x3 y3 x4 y4) bounding box + start/end points
			x1, o1 := readNum(&i)
			y1, o2 := readNum(&i)
			x2, o3 := readNum(&i)
			y2, o4 := readNum(&i)
			x3, o5 := readNum(&i)
			y3, o6 := readNum(&i)
			x4, o7 := readNum(&i)
			y4, o8 := readNum(&i)
			if !o1 || !o2 || !o3 || !o4 || !o5 || !o6 || !o7 || !o8 {
				break
			}
			rx := math.Max(1e-6, math.Abs(x2-x1)*0.5*sx)
			ry := math.Max(1e-6, math.Abs(y2-y1)*0.5*sy)
			if sb.Len() == 0 {
				fmt.Fprintf(&sb, "M %.2f %.2f ", mapX(x3), mapY(y3))
			} else if curCmd == 'A' || curCmd == 'W' || curCmd == 'a' || curCmd == 'w' {
				fmt.Fprintf(&sb, "L %.2f %.2f ", mapX(x3), mapY(y3))
			} else {
				fmt.Fprintf(&sb, "M %.2f %.2f ", mapX(x3), mapY(y3))
			}
			sweep := 0
			if curCmd == 'W' || curCmd == 'V' || curCmd == 'w' || curCmd == 'v' {
				sweep = 1
			}
			fmt.Fprintf(&sb, "A %.2f %.2f 0 0 %d %.2f %.2f ", rx, ry, sweep, mapX(x4), mapY(y4))
			curX, curY = x4, y4
		case 'T', 'U', 't', 'u':
			// (cx cy rx ry startDeg endDeg)
			cx0, o1 := readNum(&i)
			cy0, o2 := readNum(&i)
			rx0, o3 := readNum(&i)
			ry0, o4 := readNum(&i)
			stDeg, o5 := readNum(&i)
			enDeg, o6 := readNum(&i)
			if !o1 || !o2 || !o3 || !o4 || !o5 || !o6 {
				break
			}
			a0 := stDeg * math.Pi / 180.0
			a1 := enDeg * math.Pi / 180.0
			xStart := cx0 + rx0*math.Cos(a0)
			yStart := cy0 + ry0*math.Sin(a0)
			xEnd := cx0 + rx0*math.Cos(a1)
			yEnd := cy0 + ry0*math.Sin(a1)
			if sb.Len() == 0 || curCmd == 'U' || curCmd == 'u' {
				fmt.Fprintf(&sb, "M %.2f %.2f ", mapX(xStart), mapY(yStart))
			} else {
				fmt.Fprintf(&sb, "L %.2f %.2f ", mapX(xStart), mapY(yStart))
			}
			sweep := 1
			large := 0
			if math.Abs(enDeg-stDeg) > 180 {
				large = 1
			}
			if enDeg < stDeg {
				sweep = 0
			}
			fmt.Fprintf(&sb, "A %.2f %.2f 0 %d %d %.2f %.2f ", math.Abs(rx0)*sx, math.Abs(ry0)*sy, large, sweep, mapX(xEnd), mapY(yEnd))
			curX, curY = xEnd, yEnd
		default:
			i++
		}
	}

	out := strings.TrimSpace(sb.String())
	if !strings.HasPrefix(out, "M") {
		return ""
	}
	return out
}

func isODFPathCmd(tok string) bool {
	if len(tok) != 1 {
		return false
	}
	switch tok[0] {
	case 'M', 'm', 'L', 'l', 'C', 'c', 'Z', 'z', 'N', 'n', 'F', 'f', 'S', 's',
		'T', 't', 'U', 'u', 'A', 'a', 'B', 'b', 'W', 'w', 'V', 'v', 'X', 'x', 'Y', 'y', 'Q', 'q':
		return true
	}
	return false
}

func tokenizeODFPath(s string) []string {
	var toks []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if unicode.IsSpace(rune(ch)) || ch == ',' {
			flush()
			continue
		}
		if ((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) && ch != 'e' && ch != 'E' && cur.Len() == 0 {
			toks = append(toks, string(ch))
			continue
		}
		if ((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) && cur.Len() > 0 && cur.String()[0] != '?' {
			// Scientific notation like 1.5e-3 keeps 'e' inside number
			prev := cur.String()[cur.Len()-1]
			if (ch == 'e' || ch == 'E') && (prev >= '0' && prev <= '9' || prev == '.') {
				cur.WriteByte(ch)
				continue
			}
			flush()
			toks = append(toks, string(ch))
			continue
		}
		cur.WriteByte(ch)
	}
	flush()
	return toks
}

func resolveODFPathToken(tok string, vars map[string]float64, mods []float64) float64 {
	if strings.HasPrefix(tok, "?") {
		if v, ok := vars[tok[1:]]; ok {
			return v
		}
		return 0
	}
	if strings.HasPrefix(tok, "$") {
		idx, err := strconv.Atoi(tok[1:])
		if err == nil && idx >= 0 && idx < len(mods) {
			return mods[idx]
		}
		return 0
	}
	v, _ := strconv.ParseFloat(tok, 64)
	return v
}

func evalODFFormula(expr string, vars map[string]float64, mods []float64) float64 {
	p := odfFormulaParser{src: expr, vars: vars, mods: mods}
	v := p.parseExpr()
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

type odfFormulaParser struct {
	src  string
	pos  int
	vars map[string]float64
	mods []float64
}

func (p *odfFormulaParser) skipWS() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *odfFormulaParser) peek() byte {
	p.skipWS()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *odfFormulaParser) parseExpr() float64 {
	lhs := p.parseTerm()
	for {
		c := p.peek()
		if c != '+' && c != '-' {
			return lhs
		}
		p.pos++
		rhs := p.parseTerm()
		if c == '+' {
			lhs += rhs
		} else {
			lhs -= rhs
		}
	}
}

func (p *odfFormulaParser) parseTerm() float64 {
	lhs := p.parseUnary()
	for {
		c := p.peek()
		if c != '*' && c != '/' {
			return lhs
		}
		p.pos++
		rhs := p.parseUnary()
		if c == '*' {
			lhs *= rhs
		} else if rhs != 0 {
			lhs /= rhs
		} else {
			lhs = 0
		}
	}
}

func (p *odfFormulaParser) parseUnary() float64 {
	c := p.peek()
	if c == '-' {
		p.pos++
		return -p.parseUnary()
	}
	if c == '+' {
		p.pos++
		return p.parseUnary()
	}
	return p.parsePrimary()
}

func (p *odfFormulaParser) parsePrimary() float64 {
	c := p.peek()
	if c == '(' {
		p.pos++
		v := p.parseExpr()
		if p.peek() == ')' {
			p.pos++
		}
		return v
	}
	if c == '$' {
		p.pos++
		start := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
		idx, err := strconv.Atoi(p.src[start:p.pos])
		if err == nil && idx >= 0 && idx < len(p.mods) {
			return p.mods[idx]
		}
		return 0
	}
	if c == '?' {
		p.pos++
		start := p.pos
		for p.pos < len(p.src) && (unicode.IsLetter(rune(p.src[p.pos])) || unicode.IsDigit(rune(p.src[p.pos])) || p.src[p.pos] == '_') {
			p.pos++
		}
		if v, ok := p.vars[p.src[start:p.pos]]; ok {
			return v
		}
		return 0
	}
	if (c >= '0' && c <= '9') || c == '.' {
		start := p.pos
		for p.pos < len(p.src) {
			ch := p.src[p.pos]
			if (ch >= '0' && ch <= '9') || ch == '.' || ch == 'e' || ch == 'E' {
				p.pos++
				if (ch == 'e' || ch == 'E') && p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
					p.pos++
				}
			} else {
				break
			}
		}
		v, _ := strconv.ParseFloat(p.src[start:p.pos], 64)
		return v
	}
	if unicode.IsLetter(rune(c)) {
		start := p.pos
		for p.pos < len(p.src) && (unicode.IsLetter(rune(p.src[p.pos])) || unicode.IsDigit(rune(p.src[p.pos])) || p.src[p.pos] == '_') {
			p.pos++
		}
		ident := strings.ToLower(p.src[start:p.pos])
		if p.peek() == '(' {
			p.pos++
			var args []float64
			for p.peek() != ')' && p.peek() != 0 {
				args = append(args, p.parseExpr())
				if p.peek() == ',' {
					p.pos++
				} else {
					break
				}
			}
			if p.peek() == ')' {
				p.pos++
			}
			return evalODFFunc(ident, args)
		}
		if v, ok := p.vars[p.src[start:p.pos]]; ok {
			return v
		}
		if v, ok := p.vars[ident]; ok {
			return v
		}
	}
	if p.pos < len(p.src) {
		p.pos++
	}
	return 0
}

func evalODFFunc(name string, args []float64) float64 {
	arg := func(i int) float64 {
		if i < len(args) {
			return args[i]
		}
		return 0
	}
	switch name {
	case "abs":
		return math.Abs(arg(0))
	case "sqrt":
		if arg(0) <= 0 {
			return 0
		}
		return math.Sqrt(arg(0))
	case "sin":
		return math.Sin(arg(0))
	case "cos":
		return math.Cos(arg(0))
	case "tan":
		return math.Tan(arg(0))
	case "atan2":
		return math.Atan2(arg(0), arg(1))
	case "min":
		return math.Min(arg(0), arg(1))
	case "max":
		return math.Max(arg(0), arg(1))
	case "if":
		if arg(0) > 0 {
			return arg(1)
		}
		return arg(2)
	default:
		return 0
	}
}
