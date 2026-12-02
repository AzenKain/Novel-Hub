package griddoc

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxFormulaEvalDepth = 128

type cellCoord struct {
	sheet int
	row   int
	col   int
}

type lookupRangeKey struct {
	sheetIdx int
	r1       int
	c1       int
	r2       int
	c2       int
	byRow    bool
}

type cachedRangeLookup struct {
	nums  map[float64]int
	bools [2]int // index+1 (0 = not present) for [false, true]
	strs  map[string]int
}

type formulaEvalCtx struct {
	wb              *Workbook
	sheetByLC       map[string]int
	cellMaps        []map[[2]int]*Cell
	sheetSorted     []bool
	maxRowIdx       []int
	maxColIdx       []int
	blankMemo       map[cellCoord]struct{}
	visiting        map[cellCoord]bool
	visitingNames   map[string]bool
	globalNames     map[string]string
	sheetNames      map[int]map[string]string
	exactLookups    map[lookupRangeKey]*cachedRangeLookup
	buildingLookups map[lookupRangeKey]bool
	sawCycle        bool
}

// evaluateUncachedFormulas evaluates formulas for cells that have a Formula
// without a cached value (common in programmatically generated XLSX files like openpyxl).
// Cells that already have a cached value/type are left untouched.
func evaluateUncachedFormulas(wb *Workbook) {
	if wb == nil || len(wb.Sheets) == 0 {
		return
	}

	hasUncached := false
	for si := range wb.Sheets {
		for ri := range wb.Sheets[si].Rows {
			for ci := range wb.Sheets[si].Rows[ri].Cells {
				c := &wb.Sheets[si].Rows[ri].Cells[ci]
				if c.Type == CellEmpty && strings.TrimSpace(c.Formula) != "" {
					hasUncached = true
					break
				}
			}
			if hasUncached {
				break
			}
		}
		if hasUncached {
			break
		}
	}
	if !hasUncached {
		return
	}

	ctx := &formulaEvalCtx{
		wb:              wb,
		sheetByLC:       make(map[string]int, len(wb.Sheets)),
		cellMaps:        make([]map[[2]int]*Cell, len(wb.Sheets)),
		sheetSorted:     make([]bool, len(wb.Sheets)),
		maxRowIdx:       make([]int, len(wb.Sheets)),
		maxColIdx:       make([]int, len(wb.Sheets)),
		blankMemo:       make(map[cellCoord]struct{}),
		visiting:        make(map[cellCoord]bool),
		visitingNames:   make(map[string]bool),
		globalNames:     make(map[string]string, len(wb.DefinedNames)),
		sheetNames:      make(map[int]map[string]string),
		exactLookups:    make(map[lookupRangeKey]*cachedRangeLookup),
		buildingLookups: make(map[lookupRangeKey]bool),
	}
	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		ctx.sheetByLC[strings.ToLower(strings.TrimSpace(sh.Name))] = si
		m := make(map[[2]int]*Cell, len(sh.Rows)*4)
		sorted := true
		maxR := sh.MaxRow - 1
		maxC := sh.MaxCol - 1
		for ri := range sh.Rows {
			r := &sh.Rows[ri]
			if r.Index > maxR {
				maxR = r.Index
			}
			if ri > 0 && r.Index <= sh.Rows[ri-1].Index {
				sorted = false
			}
			for ci := range r.Cells {
				c := &r.Cells[ci]
				if c.Col > maxC {
					maxC = c.Col
				}
				if ci > 0 && c.Col <= r.Cells[ci-1].Col {
					sorted = false
				}
				m[[2]int{r.Index, c.Col}] = c
			}
		}
		if maxR < 0 {
			maxR = 0
		}
		if maxC < 0 {
			maxC = 0
		}
		ctx.cellMaps[si] = m
		ctx.sheetSorted[si] = sorted
		ctx.maxRowIdx[si] = maxR
		ctx.maxColIdx[si] = maxC
	}
	for _, dn := range wb.DefinedNames {
		key := strings.ToLower(strings.TrimSpace(dn.Name))
		fml := strings.TrimSpace(dn.Formula)
		if key == "" || fml == "" {
			continue
		}
		if dn.Scope != nil {
			sm := ctx.sheetNames[*dn.Scope]
			if sm == nil {
				sm = make(map[string]string)
				ctx.sheetNames[*dn.Scope] = sm
			}
			sm[key] = fml
		} else {
			ctx.globalNames[key] = fml
		}
	}

	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		for ri := range sh.Rows {
			r := &sh.Rows[ri]
			for ci := range r.Cells {
				c := &r.Cells[ci]
				if c.Type == CellEmpty && strings.TrimSpace(c.Formula) != "" {
					_, _ = ctx.resolveCell(si, r.Index, c.Col, 0)
				}
			}
		}
	}
}

func (ctx *formulaEvalCtx) forEachPopulatedCell(sheetIdx, r1, c1, r2, c2, depth int, fn func(r, c int, v evalVal) bool) (visited int, sparseOK bool) {
	if ctx == nil || sheetIdx < 0 || sheetIdx >= len(ctx.sheetSorted) || !ctx.sheetSorted[sheetIdx] {
		return 0, false
	}
	if r2 < r1 || c2 < c1 {
		return 0, true
	}
	rows := ctx.wb.Sheets[sheetIdx].Rows
	riStart := sort.Search(len(rows), func(i int) bool {
		return rows[i].Index >= r1
	})
	for ri := riStart; ri < len(rows) && rows[ri].Index <= r2; ri++ {
		row := &rows[ri]
		cells := row.Cells
		ciStart := sort.Search(len(cells), func(j int) bool {
			return cells[j].Col >= c1
		})
		for ci := ciStart; ci < len(cells) && cells[ci].Col <= c2; ci++ {
			colIdx := cells[ci].Col
			v, ok := ctx.resolveCell(sheetIdx, row.Index, colIdx, depth)
			if !ok {
				v = evalVal{kind: evalBlank}
			}
			visited++
			if !fn(row.Index, colIdx, v) {
				return visited, true
			}
		}
	}
	return visited, true
}

func (ctx *formulaEvalCtx) exactLookupMatch(sheetIdx, r1, c1, r2, c2 int, byRow bool, length int, key evalVal, wildcardExact bool, depth int) (idx int, usedFast bool) {
	if ctx == nil || length < 8 {
		return -1, false
	}
	if key.kind == evalErr || key.kind == evalBlank {
		return -1, true
	}
	if wildcardExact && key.kind == evalStr && strings.ContainsAny(key.str, "*?~") {
		return -1, false
	}
	rk := lookupRangeKey{sheetIdx: sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2, byRow: byRow}
	idxMap, ok := ctx.exactLookups[rk]
	if !ok {
		if ctx.buildingLookups[rk] {
			return -1, false
		}
		ctx.buildingLookups[rk] = true
		idxMap = &cachedRangeLookup{}
		for i := 0; i < length; i++ {
			rr, cc := r1+i, c1
			if byRow {
				rr, cc = r1, c1+i
			}
			cand, resOK := ctx.resolveCell(sheetIdx, rr, cc, depth)
			if !resOK || cand.kind == evalErr || cand.kind == evalBlank {
				continue
			}
			switch cand.kind {
			case evalNum:
				if cand.isBool {
					bIdx := 0
					if cand.num != 0 {
						bIdx = 1
					}
					if idxMap.bools[bIdx] == 0 {
						idxMap.bools[bIdx] = i + 1
					}
				} else {
					num := cand.num
					if num == 0 {
						num = 0
					}
					if idxMap.nums == nil {
						idxMap.nums = make(map[float64]int, length)
					}
					if _, exists := idxMap.nums[num]; !exists {
						idxMap.nums[num] = i
					}
				}
			case evalStr:
				low := strings.ToLower(cand.str)
				if idxMap.strs == nil {
					idxMap.strs = make(map[string]int, length)
				}
				if _, exists := idxMap.strs[low]; !exists {
					idxMap.strs[low] = i
				}
			}
		}
		delete(ctx.buildingLookups, rk)
		ctx.exactLookups[rk] = idxMap
	}

	switch key.kind {
	case evalNum:
		if key.isBool {
			bIdx := 0
			if key.num != 0 {
				bIdx = 1
			}
			if pos := idxMap.bools[bIdx]; pos > 0 {
				return pos - 1, true
			}
			return -1, true
		}
		if idxMap.nums == nil {
			return -1, true
		}
		k := key.num
		if k == 0 {
			k = 0
		}
		if pos, ok := idxMap.nums[k]; ok {
			return pos, true
		}
		return -1, true
	case evalStr:
		if idxMap.strs == nil {
			return -1, true
		}
		if pos, ok := idxMap.strs[strings.ToLower(key.str)]; ok {
			return pos, true
		}
		return -1, true
	default:
		return -1, true
	}
}

func (ctx *formulaEvalCtx) lookupDefinedName(sheetIdx int, name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return "", false
	}
	if sm := ctx.sheetNames[sheetIdx]; sm != nil {
		if f, ok := sm[key]; ok {
			return f, true
		}
	}
	if f, ok := ctx.globalNames[key]; ok {
		return f, true
	}
	return "", false
}

func (ctx *formulaEvalCtx) resolveCell(sheetIdx, row, col, depth int) (evalVal, bool) {
	if depth > maxFormulaEvalDepth || sheetIdx < 0 || sheetIdx >= len(ctx.cellMaps) {
		return evalVal{}, false
	}
	c, ok := ctx.cellMaps[sheetIdx][[2]int{row, col}]
	if !ok || c == nil {
		return evalVal{kind: evalBlank}, true
	}

	switch c.Type {
	case CellNumber, CellDate:
		return evalVal{kind: evalNum, num: c.Num}, true
	case CellString:
		return evalVal{kind: evalStr, str: c.Display}, true
	case CellBool:
		if c.Bool {
			return evalVal{kind: evalNum, num: 1, str: "TRUE", isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, str: "FALSE", isBool: true}, true
	case CellError:
		code := c.Display
		if code == "" {
			code = c.Raw
		}
		if code == "" {
			code = "#VALUE!"
		}
		return errVal(code), true
	}

	fml := strings.TrimSpace(c.Formula)
	if fml == "" {
		return evalVal{kind: evalBlank}, true
	}
	coord := cellCoord{sheet: sheetIdx, row: row, col: col}
	if _, blank := ctx.blankMemo[coord]; blank {
		return evalVal{}, false
	}
	if ctx.visiting[coord] {
		ctx.sawCycle = true
		return evalVal{}, false
	}
	prevCycle := ctx.sawCycle
	ctx.sawCycle = false
	ctx.visiting[coord] = true
	val, valid := ctx.evalExprAt(fml, sheetIdx, row, col, depth+1)
	delete(ctx.visiting, coord)
	innerCycle := ctx.sawCycle
	ctx.sawCycle = prevCycle || innerCycle
	if !valid || val.kind == evalBlank {
		if !innerCycle {
			ctx.blankMemo[coord] = struct{}{}
		}
		return evalVal{}, false
	}

	if val.kind == evalErr {
		code := val.str
		if code == "" {
			code = "#VALUE!"
		}
		c.Type = CellError
		c.Raw = code
		c.Display = code
		return errVal(code), true
	}

	numFmt := ""
	if c.StyleIdx >= 0 && c.StyleIdx < len(ctx.wb.Styles) {
		numFmt = ctx.wb.Styles[c.StyleIdx].NumFmt
	}
	if val.kind == evalNum {
		if !isFiniteFloat(val.num) {
			c.Type = CellError
			c.Raw = "#NUM!"
			c.Display = "#NUM!"
			return errVal("#NUM!"), true
		}
		if val.isBool {
			c.Type = CellBool
			c.Bool = val.num != 0
			if c.Bool {
				c.Raw = "TRUE"
				c.Display = "TRUE"
			} else {
				c.Raw = "FALSE"
				c.Display = "FALSE"
			}
		} else {
			c.Num = val.num
			c.Raw = strconv.FormatFloat(val.num, 'f', -1, 64)
			if IsDateFormat(numFmt) {
				c.Type = CellDate
			} else {
				c.Type = CellNumber
			}
			disp, dCol := FormatCellValue(c, numFmt, ctx.wb.Date1904)
			c.Display = disp
			c.DisplayColor = dCol
		}
		return val, true
	}
	if val.kind == evalStr {
		c.Type = CellString
		c.Raw = val.str
		c.Display = val.str
		return val, true
	}
	return evalVal{}, false
}

type evalKind uint8

const (
	evalBlank evalKind = iota
	evalNum
	evalStr
	evalErr
)

type evalVal struct {
	kind   evalKind
	num    float64
	str    string
	isBool bool
}

func errVal(code string) evalVal {
	if code == "" {
		code = "#VALUE!"
	}
	return evalVal{kind: evalErr, str: code}
}

func (v evalVal) asFloat() (float64, bool) {
	switch v.kind {
	case evalNum:
		return v.num, true
	case evalBlank:
		return 0, true
	case evalStr:
		if strings.TrimSpace(v.str) == "" {
			return 0, true
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(v.str), 64)
		return n, err == nil && isFiniteFloat(n)
	}
	return 0, false
}

// asMathFloat converts an operand for Excel arithmetic/unary operators,
// propagating evalErr and returning #VALUE! for non-numeric strings (including "").
func (v evalVal) asMathFloat() (float64, string) {
	switch v.kind {
	case evalErr:
		return 0, v.str
	case evalNum:
		return v.num, ""
	case evalBlank:
		return 0, ""
	case evalStr:
		trimmed := strings.TrimSpace(v.str)
		if trimmed == "" {
			return 0, "#VALUE!"
		}
		n, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || !isFiniteFloat(n) {
			return 0, "#VALUE!"
		}
		return n, ""
	}
	return 0, "#VALUE!"
}

func (v evalVal) asString() string {
	switch v.kind {
	case evalStr, evalErr:
		return v.str
	case evalNum:
		if v.isBool {
			if v.num != 0 {
				return "TRUE"
			}
			return "FALSE"
		}
		return strconv.FormatFloat(v.num, 'f', -1, 64)
	default:
		return ""
	}
}

type formulaParser struct {
	ctx      *formulaEvalCtx
	sheetIdx int
	curRow   int
	curCol   int
	depth    int
	s        string
	pos      int
}

func (ctx *formulaEvalCtx) evalExpr(expr string, sheetIdx, depth int) (evalVal, bool) {
	return ctx.evalExprAt(expr, sheetIdx, 0, 0, depth)
}

func (ctx *formulaEvalCtx) evalExprAt(expr string, sheetIdx, row, col, depth int) (evalVal, bool) {
	if depth > maxFormulaEvalDepth {
		return evalVal{}, false
	}
	expr = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(expr), "="))
	if expr == "" {
		return evalVal{}, false
	}
	p := &formulaParser{
		ctx:      ctx,
		sheetIdx: sheetIdx,
		curRow:   row,
		curCol:   col,
		depth:    depth,
		s:        expr,
	}
	v, ok := p.parseComparison()
	if !ok {
		return evalVal{}, false
	}
	p.skipWS()
	if p.pos != len(p.s) {
		return evalVal{}, false
	}
	return v, true
}

func (p *formulaParser) skipWS() {
	for p.pos < len(p.s) {
		r, w := utf8.DecodeRuneInString(p.s[p.pos:])
		if !unicode.IsSpace(r) {
			break
		}
		p.pos += w
	}
}

func evalTypeRank(v evalVal) int {
	if v.kind == evalNum {
		if v.isBool {
			return 2
		}
		return 0
	}
	if v.kind == evalStr {
		return 1
	}
	return -1
}

func evalCompareValues(left, right evalVal) (cmp int, comparable bool, errCode string) {
	if left.kind == evalErr {
		return 0, false, left.str
	}
	if right.kind == evalErr {
		return 0, false, right.str
	}
	if left.kind == evalBlank && right.kind == evalBlank {
		return 0, true, ""
	}
	if left.kind == evalBlank {
		switch right.kind {
		case evalStr:
			left = evalVal{kind: evalStr, str: ""}
		case evalNum:
			left = evalVal{kind: evalNum, num: 0, isBool: right.isBool}
		}
	} else if right.kind == evalBlank {
		switch left.kind {
		case evalStr:
			right = evalVal{kind: evalStr, str: ""}
		case evalNum:
			right = evalVal{kind: evalNum, num: 0, isBool: left.isBool}
		}
	}

	r1 := evalTypeRank(left)
	r2 := evalTypeRank(right)
	if r1 < 0 || r2 < 0 {
		return 0, false, ""
	}
	if r1 != r2 {
		if r1 < r2 {
			return -1, true, ""
		}
		return 1, true, ""
	}
	switch r1 {
	case 0:
		if left.num < right.num {
			return -1, true, ""
		}
		if left.num > right.num {
			return 1, true, ""
		}
		return 0, true, ""
	case 1:
		ls := strings.ToLower(left.str)
		rs := strings.ToLower(right.str)
		if ls < rs {
			return -1, true, ""
		}
		if ls > rs {
			return 1, true, ""
		}
		return 0, true, ""
	case 2:
		lb := left.num != 0
		rb := right.num != 0
		if !lb && rb {
			return -1, true, ""
		}
		if lb && !rb {
			return 1, true, ""
		}
		return 0, true, ""
	}
	return 0, false, ""
}

func (p *formulaParser) parseComparison() (evalVal, bool) {
	left, ok := p.parseConcat()
	if !ok {
		return evalVal{}, false
	}
	p.skipWS()
	if p.pos >= len(p.s) {
		return left, true
	}
	var op string
	switch {
	case strings.HasPrefix(p.s[p.pos:], "<="), strings.HasPrefix(p.s[p.pos:], ">="), strings.HasPrefix(p.s[p.pos:], "<>"):
		op = p.s[p.pos : p.pos+2]
	case p.s[p.pos] == '=', p.s[p.pos] == '<', p.s[p.pos] == '>':
		op = p.s[p.pos : p.pos+1]
	default:
		return left, true
	}
	p.pos += len(op)
	right, ok := p.parseConcat()
	if !ok {
		return evalVal{}, false
	}
	cmp, validCmp, eCode := evalCompareValues(left, right)
	if eCode != "" {
		return errVal(eCode), true
	}
	if !validCmp {
		return evalVal{}, false
	}
	var res bool
	switch op {
	case "=":
		res = cmp == 0
	case "<>":
		res = cmp != 0
	case "<":
		res = cmp < 0
	case "<=":
		res = cmp <= 0
	case ">":
		res = cmp > 0
	case ">=":
		res = cmp >= 0
	}
	if res {
		return evalVal{kind: evalNum, num: 1, isBool: true}, true
	}
	return evalVal{kind: evalNum, num: 0, isBool: true}, true
}

func (p *formulaParser) parseConcat() (evalVal, bool) {
	left, ok := p.parseAddSub()
	if !ok {
		return evalVal{}, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != '&' {
			break
		}
		p.pos++
		right, ok := p.parseAddSub()
		if !ok {
			return evalVal{}, false
		}
		if left.kind == evalErr {
			return left, true
		}
		if right.kind == evalErr {
			return right, true
		}
		left = evalVal{kind: evalStr, str: left.asString() + right.asString()}
	}
	return left, true
}

func (p *formulaParser) parseAddSub() (evalVal, bool) {
	left, ok := p.parseMulDiv()
	if !ok {
		return evalVal{}, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '+' && op != '-' {
			break
		}
		p.pos++
		right, ok := p.parseMulDiv()
		if !ok {
			return evalVal{}, false
		}
		if left.kind == evalErr {
			return left, true
		}
		if right.kind == evalErr {
			return right, true
		}
		ln, e1 := left.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rn, e2 := right.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		if op == '+' {
			left = evalVal{kind: evalNum, num: ln + rn}
		} else {
			left = evalVal{kind: evalNum, num: ln - rn}
		}
	}
	return left, true
}

func (p *formulaParser) parseMulDiv() (evalVal, bool) {
	left, ok := p.parsePower()
	if !ok {
		return evalVal{}, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '*' && op != '/' {
			break
		}
		p.pos++
		right, ok := p.parsePower()
		if !ok {
			return evalVal{}, false
		}
		if left.kind == evalErr {
			return left, true
		}
		if right.kind == evalErr {
			return right, true
		}
		ln, e1 := left.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rn, e2 := right.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		if op == '*' {
			left = evalVal{kind: evalNum, num: ln * rn}
		} else {
			if rn == 0 {
				return errVal("#DIV/0!"), true
			}
			left = evalVal{kind: evalNum, num: ln / rn}
		}
	}
	return left, true
}

func (p *formulaParser) parsePower() (evalVal, bool) {
	left, ok := p.parseUnary()
	if !ok {
		return evalVal{}, false
	}
	p.skipWS()
	if p.pos < len(p.s) && p.s[p.pos] == '^' {
		p.pos++
		right, ok := p.parsePower()
		if !ok {
			return evalVal{}, false
		}
		if left.kind == evalErr {
			return left, true
		}
		if right.kind == evalErr {
			return right, true
		}
		ln, e1 := left.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rn, e2 := right.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		res := math.Pow(ln, rn)
		if !isFiniteFloat(res) {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: res}, true
	}
	return left, true
}

func (p *formulaParser) parseUnary() (evalVal, bool) {
	p.skipWS()
	if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
		op := p.s[p.pos]
		p.pos++
		v, ok := p.parseUnary()
		if !ok {
			return evalVal{}, false
		}
		if v.kind == evalErr {
			return v, true
		}
		n, e := v.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		if op == '-' {
			n = -n
		}
		return evalVal{kind: evalNum, num: n}, true
	}
	return p.parsePostfix()
}

func (p *formulaParser) parsePostfix() (evalVal, bool) {
	v, ok := p.parsePrimary()
	if !ok {
		return evalVal{}, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != '%' {
			break
		}
		p.pos++
		if v.kind == evalErr {
			return v, true
		}
		n, e := v.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		v = evalVal{kind: evalNum, num: n / 100.0}
	}
	return v, true
}

func (p *formulaParser) scanIdent() string {
	start := p.pos
	for p.pos < len(p.s) {
		r, w := utf8.DecodeRuneInString(p.s[p.pos:])
		if unicode.IsLetter(r) || (r >= '0' && r <= '9') || r == '_' || r == '$' || r == '.' {
			p.pos += w
			continue
		}
		break
	}
	return p.s[start:p.pos]
}

func (p *formulaParser) parsePrimary() (evalVal, bool) {
	p.skipWS()
	if p.pos >= len(p.s) {
		return evalVal{}, false
	}
	ch := p.s[p.pos]
	if ch == '(' {
		p.pos++
		v, ok := p.parseComparison()
		if !ok {
			return evalVal{}, false
		}
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return evalVal{}, false
		}
		p.pos++
		return v, true
	}
	if ch == '"' {
		p.pos++
		var sb strings.Builder
		for p.pos < len(p.s) {
			c := p.s[p.pos]
			p.pos++
			if c == '"' {
				if p.pos < len(p.s) && p.s[p.pos] == '"' {
					sb.WriteByte('"')
					p.pos++
					continue
				}
				return evalVal{kind: evalStr, str: sb.String()}, true
			}
			sb.WriteByte(c)
		}
		return evalVal{}, false
	}
	if ch == '#' {
		for _, errLit := range []string{"#DIV/0!", "#VALUE!", "#NAME?", "#NULL!", "#NUM!", "#REF!", "#N/A"} {
			if len(p.s)-p.pos >= len(errLit) && strings.EqualFold(p.s[p.pos:p.pos+len(errLit)], errLit) {
				p.pos += len(errLit)
				return errVal(errLit), true
			}
		}
		return evalVal{}, false
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		start := p.pos
		for p.pos < len(p.s) && ((p.s[p.pos] >= '0' && p.s[p.pos] <= '9') || p.s[p.pos] == '.') {
			p.pos++
		}
		if p.pos < len(p.s) && (p.s[p.pos] == 'e' || p.s[p.pos] == 'E') {
			p.pos++
			if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
				p.pos++
			}
			for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
				p.pos++
			}
		}
		n, err := strconv.ParseFloat(p.s[start:p.pos], 64)
		if err != nil || !isFiniteFloat(n) {
			return evalVal{}, false
		}
		return evalVal{kind: evalNum, num: n}, true
	}

	// Single-quoted sheet reference `'Sheet Name'!A1`
	if ch == '\'' {
		targetSheet, nextPos, ok := p.parseQuotedSheetPrefix()
		if !ok {
			return evalVal{}, false
		}
		p.pos = nextPos
		refTok := p.readRefToken()
		r, c, ok := ParseCellRef(refTok)
		if !ok {
			return evalVal{}, false
		}
		return p.ctx.resolveCell(targetSheet, r, c, p.depth)
	}

	ident := p.scanIdent()
	if ident == "" {
		return evalVal{}, false
	}

	// SheetName!Ref
	if p.pos < len(p.s) && p.s[p.pos] == '!' {
		si, exists := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(ident))]
		if !exists {
			return evalVal{}, false
		}
		p.pos++
		refTok := p.readRefToken()
		r, c, ok := ParseCellRef(refTok)
		if !ok {
			return evalVal{}, false
		}
		return p.ctx.resolveCell(si, r, c, p.depth)
	}

	p.skipWS()
	if p.pos < len(p.s) && p.s[p.pos] == '(' {
		return p.parseFuncCall(normalizeFuncName(ident))
	}

	if strings.EqualFold(ident, "TRUE") {
		return evalVal{kind: evalNum, num: 1, isBool: true}, true
	}
	if strings.EqualFold(ident, "FALSE") {
		return evalVal{kind: evalNum, num: 0, isBool: true}, true
	}
	if r, c, ok := ParseCellRef(ident); ok {
		return p.ctx.resolveCell(p.sheetIdx, r, c, p.depth)
	}
	if dnFml, ok := p.ctx.lookupDefinedName(p.sheetIdx, ident); ok {
		dnKey := strings.ToLower(ident)
		if p.ctx.visitingNames[dnKey] {
			return evalVal{}, false
		}
		p.ctx.visitingNames[dnKey] = true
		v, ok := p.ctx.evalExpr(dnFml, p.sheetIdx, p.depth+1)
		delete(p.ctx.visitingNames, dnKey)
		return v, ok
	}
	return evalVal{}, false
}

func normalizeFuncName(ident string) string {
	fn := strings.ToUpper(strings.TrimSpace(ident))
	for _, prefix := range []string{"_XLFN.", "_XLWS."} {
		fn = strings.TrimPrefix(fn, prefix)
	}
	return fn
}

func (p *formulaParser) parseQuotedSheetPrefix() (int, int, bool) {
	if p.pos >= len(p.s) || p.s[p.pos] != '\'' {
		return 0, 0, false
	}
	i := p.pos + 1
	var name strings.Builder
	for i < len(p.s) {
		if p.s[i] == '\'' {
			if i+1 < len(p.s) && p.s[i+1] == '\'' {
				name.WriteByte('\'')
				i += 2
				continue
			}
			i++
			if i < len(p.s) && p.s[i] == '!' {
				si, exists := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(name.String()))]
				if !exists {
					return 0, 0, false
				}
				return si, i + 1, true
			}
			return 0, 0, false
		}
		name.WriteByte(p.s[i])
		i++
	}
	return 0, 0, false
}

func (p *formulaParser) readRefToken() string {
	start := p.pos
	for p.pos < len(p.s) {
		b := p.s[p.pos]
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '$' {
			p.pos++
			continue
		}
		break
	}
	return p.s[start:p.pos]
}

type funcArgItem struct {
	isRange  bool
	ok       bool
	sheetIdx int
	r1, c1   int
	r2, c2   int
	val      evalVal
}

func (p *formulaParser) skipFuncArgRemainder() {
	depth := 0
	inQuote := byte(0)
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if inQuote != 0 {
			p.pos++
			if c == inQuote {
				if p.pos < len(p.s) && p.s[p.pos] == inQuote {
					p.pos++
					continue
				}
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			p.pos++
			continue
		}
		if c == '(' {
			depth++
			p.pos++
			continue
		}
		if c == ')' {
			if depth == 0 {
				return
			}
			depth--
			p.pos++
			continue
		}
		if c == ',' && depth == 0 {
			return
		}
		p.pos++
	}
}

func isLazySpecialForm(fn string) bool {
	switch fn {
	case "IF", "IFERROR", "IFNA", "IFS", "SWITCH", "CHOOSE":
		return true
	default:
		return false
	}
}

func (p *formulaParser) evalRawArgSubstr(raw string) (evalVal, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return evalVal{kind: evalBlank}, true
	}
	return p.ctx.evalExpr(trimmed, p.sheetIdx, p.depth+1)
}

func (p *formulaParser) parseFuncCall(fn string) (evalVal, bool) {
	p.pos++ // skip '('
	p.skipWS()
	if isLazySpecialForm(fn) {
		var rawArgs []string
		if p.pos < len(p.s) && p.s[p.pos] != ')' {
			for {
				argStart := p.pos
				p.skipFuncArgRemainder()
				rawArgs = append(rawArgs, p.s[argStart:p.pos])
				p.skipWS()
				if p.pos < len(p.s) && p.s[p.pos] == ',' {
					p.pos++
					continue
				}
				break
			}
		}
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return evalVal{}, false
		}
		p.pos++
		return p.evalLazySpecialForm(fn, rawArgs)
	}

	var args []funcArgItem
	if p.pos < len(p.s) && p.s[p.pos] != ')' {
		for {
			argStart := p.pos
			arg, ok := p.parseFuncArg()
			if ok {
				p.skipWS()
				if p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != ')' {
					ok = false
				}
			}
			if !ok {
				p.pos = argStart
				p.skipFuncArgRemainder()
				arg = funcArgItem{ok: false}
			} else {
				arg.ok = true
			}
			args = append(args, arg)
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ',' {
				p.pos++
				continue
			}
			break
		}
	}
	p.skipWS()
	if p.pos >= len(p.s) || p.s[p.pos] != ')' {
		return evalVal{}, false
	}
	p.pos++
	return p.evalFunction(fn, args)
}

func (p *formulaParser) evalLazySpecialForm(fn string, rawArgs []string) (evalVal, bool) {
	switch fn {
	case "IFERROR":
		if len(rawArgs) != 2 {
			return evalVal{}, false
		}
		if v0, ok := p.evalRawArgSubstr(rawArgs[0]); ok && v0.kind != evalErr {
			return v0, true
		}
		return p.evalRawArgSubstr(rawArgs[1])

	case "IFNA":
		if len(rawArgs) != 2 {
			return evalVal{}, false
		}
		v0, ok := p.evalRawArgSubstr(rawArgs[0])
		if !ok {
			return evalVal{}, false
		}
		if v0.kind == evalErr && strings.EqualFold(v0.str, "#N/A") {
			return p.evalRawArgSubstr(rawArgs[1])
		}
		return v0, true

	case "IF":
		if len(rawArgs) < 2 || len(rawArgs) > 3 {
			return evalVal{}, false
		}
		condVal, ok := p.evalRawArgSubstr(rawArgs[0])
		if !ok {
			return evalVal{}, false
		}
		if condVal.kind == evalErr {
			return condVal, true
		}
		cond, eCode := condVal.asMathFloat()
		if eCode != "" {
			return errVal(eCode), true
		}
		if cond != 0 {
			return p.evalRawArgSubstr(rawArgs[1])
		}
		if len(rawArgs) == 3 {
			return p.evalRawArgSubstr(rawArgs[2])
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "IFS":
		if len(rawArgs) < 2 || len(rawArgs)%2 != 0 {
			return evalVal{}, false
		}
		for i := 0; i < len(rawArgs); i += 2 {
			condVal, ok := p.evalRawArgSubstr(rawArgs[i])
			if !ok {
				return evalVal{}, false
			}
			if condVal.kind == evalErr {
				return condVal, true
			}
			cond, eCode := condVal.asMathFloat()
			if eCode != "" {
				return errVal(eCode), true
			}
			if cond != 0 {
				return p.evalRawArgSubstr(rawArgs[i+1])
			}
		}
		return errVal("#N/A"), true

	case "SWITCH":
		if len(rawArgs) < 3 {
			return evalVal{}, false
		}
		target, ok := p.evalRawArgSubstr(rawArgs[0])
		if !ok {
			return evalVal{}, false
		}
		if target.kind == evalErr {
			return target, true
		}
		pairsEnd := len(rawArgs)
		hasDefault := (len(rawArgs)-1)%2 == 1
		if hasDefault {
			pairsEnd = len(rawArgs) - 1
		}
		for i := 1; i+1 < pairsEnd; i += 2 {
			cand, okC := p.evalRawArgSubstr(rawArgs[i])
			if !okC {
				return evalVal{}, false
			}
			if cand.kind == evalErr {
				continue
			}
			cmp, validCmp, _ := evalCompareValues(target, cand)
			if validCmp && cmp == 0 {
				return p.evalRawArgSubstr(rawArgs[i+1])
			}
		}
		if hasDefault {
			return p.evalRawArgSubstr(rawArgs[len(rawArgs)-1])
		}
		return errVal("#N/A"), true

	case "CHOOSE":
		if len(rawArgs) < 2 {
			return evalVal{}, false
		}
		idxVal, ok := p.evalRawArgSubstr(rawArgs[0])
		if !ok {
			return evalVal{}, false
		}
		if idxVal.kind == evalErr {
			return idxVal, true
		}
		n, eCode := idxVal.asMathFloat()
		if eCode != "" {
			return errVal(eCode), true
		}
		idx := int(math.Trunc(n))
		if idx < 1 || idx >= len(rawArgs) {
			return errVal("#VALUE!"), true
		}
		return p.evalRawArgSubstr(rawArgs[idx])
	}
	return evalVal{}, false
}

func (p *formulaParser) parseFuncArg() (funcArgItem, bool) {
	p.skipWS()
	saved := p.pos
	if rng, ok := p.tryParseRangeArg(); ok {
		return rng, true
	}
	p.pos = saved
	v, ok := p.parseComparison()
	if !ok {
		return funcArgItem{}, false
	}
	return funcArgItem{ok: true, val: v}, true
}

func parseColTokenOnly(tok string) (int, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(tok), "$")
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) {
			return 0, false
		}
	}
	return LettersToCol(s)
}

func parseRowTokenOnly(tok string) (int, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(tok), "$")
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > MaxRows {
		return 0, false
	}
	return n - 1, true
}

func sheetMaxRowIdx(wb *Workbook, sheetIdx int) int {
	if wb == nil || sheetIdx < 0 || sheetIdx >= len(wb.Sheets) {
		return 0
	}
	sh := &wb.Sheets[sheetIdx]
	maxR := sh.MaxRow - 1
	for _, r := range sh.Rows {
		if r.Index > maxR {
			maxR = r.Index
		}
	}
	if maxR < 0 {
		return 0
	}
	return maxR
}

func sheetMaxColIdx(wb *Workbook, sheetIdx int) int {
	if wb == nil || sheetIdx < 0 || sheetIdx >= len(wb.Sheets) {
		return 0
	}
	sh := &wb.Sheets[sheetIdx]
	maxC := sh.MaxCol - 1
	for _, r := range sh.Rows {
		for _, c := range r.Cells {
			if c.Col > maxC {
				maxC = c.Col
			}
		}
	}
	if maxC < 0 {
		return 0
	}
	return maxC
}

func (p *formulaParser) trySkipOptionalSheetPrefix(defaultSheet int) int {
	if p.pos < len(p.s) && p.s[p.pos] == '\'' {
		if sIdx, nextPos, ok := p.parseQuotedSheetPrefix(); ok {
			p.pos = nextPos
			return sIdx
		}
		return defaultSheet
	}
	probe := p.pos
	for probe < len(p.s) {
		r, w := utf8.DecodeRuneInString(p.s[probe:])
		if unicode.IsLetter(r) || (r >= '0' && r <= '9') || r == '_' || r == '.' {
			probe += w
			continue
		}
		break
	}
	if probe > p.pos && probe < len(p.s) && p.s[probe] == '!' {
		if idx, exists := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(p.s[p.pos:probe]))]; exists {
			p.pos = probe + 1
			return idx
		}
	}
	return defaultSheet
}

func (p *formulaParser) tryParseRangeArg() (funcArgItem, bool) {
	si := p.sheetIdx
	hasPrefix := false
	if p.pos < len(p.s) && p.s[p.pos] == '\'' {
		sIdx, nextPos, ok := p.parseQuotedSheetPrefix()
		if !ok {
			return funcArgItem{}, false
		}
		si = sIdx
		p.pos = nextPos
		hasPrefix = true
	} else {
		probe := p.pos
		for probe < len(p.s) {
			r, w := utf8.DecodeRuneInString(p.s[probe:])
			if unicode.IsLetter(r) || (r >= '0' && r <= '9') || r == '_' || r == '.' {
				probe += w
				continue
			}
			break
		}
		if probe > p.pos && probe < len(p.s) && p.s[probe] == '!' {
			idx, exists := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(p.s[p.pos:probe]))]
			if !exists {
				return funcArgItem{}, false
			}
			si = idx
			p.pos = probe + 1
			hasPrefix = true
		}
	}

	identStart := p.pos
	left := p.readRefToken()
	if left == "" {
		return funcArgItem{}, false
	}

	// Single identifier matching a DefinedName representing a range
	if !hasPrefix && (p.pos >= len(p.s) || p.s[p.pos] != ':') {
		p.pos = identStart
		ident := p.scanIdent()
		p.skipWS()
		if ident != "" && (p.pos >= len(p.s) || p.s[p.pos] == ',' || p.s[p.pos] == ')') {
			if _, _, okCell := ParseCellRef(ident); !okCell {
				if dnFml, ok := p.ctx.lookupDefinedName(p.sheetIdx, ident); ok {
					dnKey := strings.ToLower(ident)
					if !p.ctx.visitingNames[dnKey] {
						p.ctx.visitingNames[dnKey] = true
						sub := &formulaParser{
							ctx:      p.ctx,
							sheetIdx: p.sheetIdx,
							depth:    p.depth + 1,
							s:        strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(dnFml), "=")),
						}
						rng, okRng := sub.tryParseRangeArg()
						delete(p.ctx.visitingNames, dnKey)
						if okRng {
							return rng, true
						}
					}
				}
			}
		}
		return funcArgItem{}, false
	}

	if p.pos >= len(p.s) || p.s[p.pos] != ':' {
		return funcArgItem{}, false
	}
	p.pos++
	p.trySkipOptionalSheetPrefix(si)
	right := p.readRefToken()

	var r1, c1, r2, c2 int
	r1, c1, ok1 := ParseCellRef(left)
	r2, c2, ok2 := ParseCellRef(right)
	switch {
	case ok1 && ok2:
	default:
		col1, isCol1 := parseColTokenOnly(left)
		col2, isCol2 := parseColTokenOnly(right)
		if isCol1 && isCol2 {
			c1, c2 = col1, col2
			r1 = 0
			r2 = p.ctx.maxRowIdx[si]
		} else {
			row1, isRow1 := parseRowTokenOnly(left)
			row2, isRow2 := parseRowTokenOnly(right)
			if !isRow1 || !isRow2 {
				return funcArgItem{}, false
			}
			r1, r2 = row1, row2
			c1 = 0
			c2 = p.ctx.maxColIdx[si]
		}
	}

	p.skipWS()
	if p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != ')' {
		return funcArgItem{}, false
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	if (r2-r1+1)*(c2-c1+1) > 50_000 {
		return funcArgItem{}, false
	}
	return funcArgItem{isRange: true, ok: true, sheetIdx: si, r1: r1, c1: c1, r2: r2, c2: c2}, true
}
