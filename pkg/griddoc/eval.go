package griddoc

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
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

type pendingSpill struct {
	sheetIdx  int
	anchorRow int
	anchorCol int
	arr       *evalArray
}

type rangeArea struct {
	sheetIdx int
	r1       int
	c1       int
	r2       int
	c2       int
}

type tableIndexEntry struct {
	sheetIdx  int
	r1, c1    int
	r2, c2    int
	dataR1    int
	dataR2    int
	hasHeader bool
	hasTotals bool
	colByLC   map[string]int
}

type formulaEvalCtx struct {
	wb              *Workbook
	sheetByLC       map[string]int
	tablesByLC      map[string]tableIndexEntry
	tablesBySheet   [][]tableIndexEntry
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
	spilledOverlay  map[cellCoord]evalVal
	spillOwned      map[cellCoord]map[[2]int]bool
	pendingSpills   []pendingSpill
	sawCycle        bool
}

// evaluateUncachedFormulas evaluates formulas for cells that have a Formula
// without a cached value (common in programmatically generated XLSX files like openpyxl).
// Cells that already have a cached value/type are left untouched unless they are multi-cell t="array" anchors.
func evaluateUncachedFormulas(wb *Workbook) {
	if wb == nil || len(wb.Sheets) == 0 {
		return
	}

	hasWork := false
	for si := range wb.Sheets {
		if wb.Sheets[si].hasArrayAnchors {
			hasWork = true
			break
		}
		for ri := range wb.Sheets[si].Rows {
			for ci := range wb.Sheets[si].Rows[ri].Cells {
				c := &wb.Sheets[si].Rows[ri].Cells[ci]
				if c.Type == CellEmpty && strings.TrimSpace(c.Formula) != "" {
					hasWork = true
					break
				}
			}
			if hasWork {
				break
			}
		}
		if hasWork {
			break
		}
	}
	if !hasWork {
		return
	}

	ctx := newFormulaEvalCtx(wb)

	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		for ri := range sh.Rows {
			r := &sh.Rows[ri]
			for ci := range r.Cells {
				c := &r.Cells[ci]
				if strings.TrimSpace(c.Formula) == "" {
					continue
				}
				if c.Type == CellEmpty || c.arraySpillRef != "" {
					_, _ = ctx.resolveCell(si, r.Index, c.Col, 0)
				}
			}
		}
	}
	ctx.flushPendingSpills()
}

func newFormulaEvalCtx(wb *Workbook) *formulaEvalCtx {
	ctx := &formulaEvalCtx{
		wb:              wb,
		sheetByLC:       make(map[string]int, len(wb.Sheets)),
		tablesByLC:      make(map[string]tableIndexEntry),
		tablesBySheet:   make([][]tableIndexEntry, len(wb.Sheets)),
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
		spilledOverlay:  make(map[cellCoord]evalVal),
		spillOwned:      make(map[cellCoord]map[[2]int]bool),
	}
	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		ctx.sheetByLC[strings.ToLower(strings.TrimSpace(sh.Name))] = si
		for _, tbl := range sh.Tables {
			tr1, tc1, tr2, tc2, ok := ParseRangeRef(tbl.Ref)
			if !ok {
				continue
			}
			hc := tbl.HeaderCount
			if hc < 0 {
				hc = 0
			}
			dataR1 := tr1 + hc
			dataR2 := tr2
			if tbl.HasTotals && dataR2 >= dataR1 {
				dataR2--
			}
			colMap := make(map[string]int, len(tbl.Columns))
			for ci, cn := range tbl.Columns {
				if key := strings.ToLower(strings.TrimSpace(cn)); key != "" {
					colMap[key] = tc1 + ci
				}
			}
			entry := tableIndexEntry{
				sheetIdx:  si,
				r1:        tr1,
				c1:        tc1,
				r2:        tr2,
				c2:        tc2,
				dataR1:    dataR1,
				dataR2:    dataR2,
				hasHeader: hc > 0,
				hasTotals: tbl.HasTotals,
				colByLC:   colMap,
			}
			if tn := strings.ToLower(strings.TrimSpace(tbl.Name)); tn != "" {
				ctx.tablesByLC[tn] = entry
			}
			ctx.tablesBySheet[si] = append(ctx.tablesBySheet[si], entry)
		}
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
				if c.arraySpillRef != "" {
					if r1, c1, r2, c2, ok := ParseRangeRef(c.arraySpillRef); ok && (r2-r1+1)*(c2-c1+1) <= 100_000 {
						owned := make(map[[2]int]bool, (r2-r1+1)*(c2-c1+1))
						for rr := r1; rr <= r2; rr++ {
							for cc := c1; cc <= c2; cc++ {
								owned[[2]int{rr, cc}] = true
							}
						}
						ctx.spillOwned[cellCoord{sheet: si, row: r.Index, col: c.Col}] = owned
					}
				}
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
	return ctx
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

func (ctx *formulaEvalCtx) applyScalarToCell(c *Cell, val evalVal) evalVal {
	if c == nil {
		return val
	}
	if val.kind == evalArr {
		val = val.scalar()
	}
	if val.kind == evalBlank {
		return evalVal{kind: evalBlank}
	}
	if val.kind == evalErr {
		code := val.str
		if code == "" {
			code = "#VALUE!"
		}
		c.Type = CellError
		c.Raw = code
		c.Display = code
		return errVal(code)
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
			return errVal("#NUM!")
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
		return val
	}
	if val.kind == evalStr {
		c.Type = CellString
		c.Raw = val.str
		c.Display = val.str
		return val
	}
	return val
}

func (ctx *formulaEvalCtx) flushPendingSpills() {
	if ctx == nil || len(ctx.pendingSpills) == 0 {
		return
	}
	for _, ps := range ctx.pendingSpills {
		if ps.arr == nil || ps.sheetIdx < 0 || ps.sheetIdx >= len(ctx.wb.Sheets) {
			continue
		}
		sh := &ctx.wb.Sheets[ps.sheetIdx]
		rowMap := make(map[int]int, len(sh.Rows))
		for ri := range sh.Rows {
			rowMap[sh.Rows[ri].Index] = ri
		}
		for dr := 0; dr < ps.arr.rows; dr++ {
			rr := ps.anchorRow + dr
			ri, existsR := rowMap[rr]
			if !existsR {
				pos := sort.Search(len(sh.Rows), func(i int) bool { return sh.Rows[i].Index >= rr })
				sh.Rows = append(sh.Rows, Row{})
				copy(sh.Rows[pos+1:], sh.Rows[pos:])
				sh.Rows[pos] = Row{Index: rr}
				ri = pos
				for k := range sh.Rows {
					rowMap[sh.Rows[k].Index] = k
				}
			}
			if rr+1 > sh.MaxRow {
				sh.MaxRow = rr + 1
			}
			for dc := 0; dc < ps.arr.cols; dc++ {
				if dr == 0 && dc == 0 {
					continue
				}
				cc := ps.anchorCol + dc
				v := ps.arr.data[dr*ps.arr.cols+dc]
				if v.kind == evalBlank {
					continue
				}
				r := &sh.Rows[ri]
				cPos := sort.Search(len(r.Cells), func(j int) bool { return r.Cells[j].Col >= cc })
				if cPos >= len(r.Cells) || r.Cells[cPos].Col != cc {
					r.Cells = append(r.Cells, Cell{})
					copy(r.Cells[cPos+1:], r.Cells[cPos:])
					r.Cells[cPos] = Cell{Col: cc, Type: CellEmpty}
				}
				ctx.applyScalarToCell(&r.Cells[cPos], v)
				if cc+1 > sh.MaxCol {
					sh.MaxCol = cc + 1
				}
			}
		}
	}
}

func (ctx *formulaEvalCtx) resolveCell(sheetIdx, row, col, depth int) (evalVal, bool) {
	if depth > maxFormulaEvalDepth || sheetIdx < 0 || sheetIdx >= len(ctx.cellMaps) {
		return evalVal{}, false
	}
	coord := cellCoord{sheet: sheetIdx, row: row, col: col}
	if sv, okSp := ctx.spilledOverlay[coord]; okSp {
		return sv, true
	}
	c, ok := ctx.cellMaps[sheetIdx][[2]int{row, col}]
	if !ok || c == nil {
		return evalVal{kind: evalBlank}, true
	}

	isArrayAnchor := c.arraySpillRef != ""
	if !isArrayAnchor {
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
	}

	fml := strings.TrimSpace(c.Formula)
	if fml == "" {
		return evalVal{kind: evalBlank}, true
	}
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
		if isArrayAnchor && c.Type != CellEmpty {
			// Legacy cached CSE array anchor using an unimplemented function: preserve cached cell value.
			c.arraySpillRef = ""
			return ctx.resolveCell(sheetIdx, row, col, depth)
		}
		if !innerCycle {
			ctx.blankMemo[coord] = struct{}{}
		}
		return evalVal{}, false
	}

	if val.kind == evalArr {
		if val.arr == nil || len(val.arr.data) == 0 || val.arr.rows <= 0 || val.arr.cols <= 0 {
			c.arraySpillRef = ""
			return ctx.applyScalarToCell(c, errVal("#CALC!")), true
		}
		if val.arr.rows == 1 && val.arr.cols == 1 {
			c.arraySpillRef = ""
			return ctx.applyScalarToCell(c, val.arr.data[0]), true
		}
		if row+val.arr.rows > MaxRows || col+val.arr.cols > MaxCols {
			c.arraySpillRef = ""
			return ctx.applyScalarToCell(c, errVal("#SPILL!")), true
		}
		owned := ctx.spillOwned[coord]
		blocked := false
		for dr := 0; dr < val.arr.rows && !blocked; dr++ {
			for dc := 0; dc < val.arr.cols; dc++ {
				if dr == 0 && dc == 0 {
					continue
				}
				tc := cellCoord{sheet: sheetIdx, row: row + dr, col: col + dc}
				if _, dupSp := ctx.spilledOverlay[tc]; dupSp {
					blocked = true
					break
				}
				if existing := ctx.cellMaps[sheetIdx][[2]int{row + dr, col + dc}]; existing != nil {
					if existing.Type != CellEmpty || strings.TrimSpace(existing.Formula) != "" {
						if owned == nil || !owned[[2]int{row + dr, col + dc}] {
							blocked = true
							break
						}
					}
				}
			}
		}
		if blocked {
			c.arraySpillRef = ""
			return ctx.applyScalarToCell(c, errVal("#SPILL!")), true
		}
		c.arraySpillRef = ""
		ctx.applyScalarToCell(c, val.arr.data[0])
		for dr := 0; dr < val.arr.rows; dr++ {
			for dc := 0; dc < val.arr.cols; dc++ {
				if dr == 0 && dc == 0 {
					continue
				}
				v := val.arr.data[dr*val.arr.cols+dc]
				ctx.spilledOverlay[cellCoord{sheet: sheetIdx, row: row + dr, col: col + dc}] = v
			}
		}
		ctx.pendingSpills = append(ctx.pendingSpills, pendingSpill{sheetIdx: sheetIdx, anchorRow: row, anchorCol: col, arr: val.arr})
		return val, true
	}

	c.arraySpillRef = ""
	return ctx.applyScalarToCell(c, val), true
}

type evalKind uint8

const (
	evalBlank evalKind = iota
	evalNum
	evalStr
	evalErr
	evalArr
)

type evalArray struct {
	rows int
	cols int
	data []evalVal
}

type evalVal struct {
	kind   evalKind
	num    float64
	str    string
	isBool bool
	arr    *evalArray
}

func (v evalVal) scalar() evalVal {
	if v.kind != evalArr {
		return v
	}
	if v.arr == nil || len(v.arr.data) == 0 {
		return evalVal{kind: evalBlank}
	}
	return v.arr.data[0]
}

func arrVal(rows, cols int, data []evalVal) evalVal {
	return evalVal{kind: evalArr, arr: &evalArray{rows: rows, cols: cols, data: data}}
}

func errVal(code string) evalVal {
	if code == "" {
		code = "#VALUE!"
	}
	return evalVal{kind: evalErr, str: code}
}

func (v evalVal) asFloat() (float64, bool) {
	v = v.scalar()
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
	v = v.scalar()
	switch v.kind {
	case evalErr:
		return 0, v.str
	case evalNum:
		return v.num, ""
	case evalBlank:
		return 0, ""
	case evalStr:
		n, ok := parseExcelNumericString(v.str, false)
		if !ok || !isFiniteFloat(n) {
			return 0, "#VALUE!"
		}
		return n, ""
	}
	return 0, "#VALUE!"
}

var excelMonthNames = map[string]time.Month{
	"jan": time.January, "january": time.January,
	"feb": time.February, "february": time.February,
	"mar": time.March, "march": time.March,
	"apr": time.April, "april": time.April,
	"may": time.May,
	"jun": time.June, "june": time.June,
	"jul": time.July, "july": time.July,
	"aug": time.August, "august": time.August,
	"sep": time.September, "sept": time.September, "september": time.September,
	"oct": time.October, "october": time.October,
	"nov": time.November, "november": time.November,
	"dec": time.December, "december": time.December,
}

func normalizeExcelYear(y int, twoDigit bool) (int, bool) {
	if twoDigit {
		if y < 30 {
			y += 2000
		} else {
			y += 1900
		}
	}
	if y < 1900 || y > 9999 {
		return 0, false
	}
	return y, true
}

func validYMD(y int, m time.Month, d int) (time.Time, bool) {
	if y < 1900 || y > 9999 || m < time.January || m > time.December || d < 1 || d > 31 {
		return time.Time{}, false
	}
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if t.Year() != y || t.Month() != m || t.Day() != d {
		return time.Time{}, false
	}
	return t, true
}

func parseExcelDateOnly(s string, date1904 bool) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	nowYear := time.Now().UTC().Year()

	// 1. ISO YYYY-MM-DD
	if parts := strings.Split(s, "-"); len(parts) == 3 && len(parts[0]) == 4 {
		y, e1 := strconv.Atoi(parts[0])
		m, e2 := strconv.Atoi(parts[1])
		d, e3 := strconv.Atoi(parts[2])
		if e1 == nil && e2 == nil && e3 == nil {
			if t, ok := validYMD(y, time.Month(m), d); ok {
				return TimeToSerial(t, date1904), true
			}
		}
	}
	// 2. Slash date: M/D/YYYY, M/D/YY, M/D
	if parts := strings.Split(s, "/"); len(parts) == 2 || len(parts) == 3 {
		m, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		d, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if e1 == nil && e2 == nil {
			y := nowYear
			if len(parts) == 3 {
				yp := strings.TrimSpace(parts[2])
				yv, e3 := strconv.Atoi(yp)
				if e3 != nil {
					return 0, false
				}
				var okY bool
				y, okY = normalizeExcelYear(yv, len(yp) <= 2)
				if !okY {
					return 0, false
				}
			}
			if t, ok := validYMD(y, time.Month(m), d); ok {
				return TimeToSerial(t, date1904), true
			}
		}
	}
	// 3. Dash date with month name: D-MMM-YYYY, D-MMM-YY, D-MMM, MMM-YY
	if parts := strings.Split(s, "-"); len(parts) == 2 || len(parts) == 3 {
		if mon, isMon0 := excelMonthNames[strings.ToLower(strings.TrimSpace(parts[0]))]; isMon0 && len(parts) == 2 {
			yp := strings.TrimSpace(parts[1])
			if yv, e := strconv.Atoi(yp); e == nil {
				if y, okY := normalizeExcelYear(yv, len(yp) <= 2); okY {
					if t, ok := validYMD(y, mon, 1); ok {
						return TimeToSerial(t, date1904), true
					}
				}
			}
		} else if len(parts) >= 2 {
			d, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			if mon, okM := excelMonthNames[strings.ToLower(strings.TrimSpace(parts[1]))]; e1 == nil && okM {
				y := nowYear
				if len(parts) == 3 {
					yp := strings.TrimSpace(parts[2])
					yv, e3 := strconv.Atoi(yp)
					if e3 != nil {
						return 0, false
					}
					var okY bool
					y, okY = normalizeExcelYear(yv, len(yp) <= 2)
					if !okY {
						return 0, false
					}
				}
				if t, ok := validYMD(y, mon, d); ok {
					return TimeToSerial(t, date1904), true
				}
			}
		}
	}
	// 4. Textual date: "Mar 4, 2026" or "4 March 2026"
	clean := strings.ReplaceAll(s, ",", " ")
	flds := strings.Fields(clean)
	if len(flds) == 3 {
		if mon, ok := excelMonthNames[strings.ToLower(flds[0])]; ok {
			d, e1 := strconv.Atoi(flds[1])
			y, e2 := strconv.Atoi(flds[2])
			if e1 == nil && e2 == nil {
				if yn, okY := normalizeExcelYear(y, len(flds[2]) <= 2); okY {
					if t, okT := validYMD(yn, mon, d); okT {
						return TimeToSerial(t, date1904), true
					}
				}
			}
		}
		if mon, ok := excelMonthNames[strings.ToLower(flds[1])]; ok {
			d, e1 := strconv.Atoi(flds[0])
			y, e2 := strconv.Atoi(flds[2])
			if e1 == nil && e2 == nil {
				if yn, okY := normalizeExcelYear(y, len(flds[2]) <= 2); okY {
					if t, okT := validYMD(yn, mon, d); okT {
						return TimeToSerial(t, date1904), true
					}
				}
			}
		}
	}
	return 0, false
}

func parseExcelTimeOnly(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || !strings.Contains(s, ":") {
		return 0, false
	}
	ampm := ""
	low := strings.ToLower(s)
	if strings.HasSuffix(low, " am") || strings.HasSuffix(low, " pm") {
		ampm = low[len(low)-2:]
		s = strings.TrimSpace(s[:len(s)-2])
	} else if len(low) > 2 && (strings.HasSuffix(low, "am") || strings.HasSuffix(low, "pm")) {
		ampm = low[len(low)-2:]
		s = strings.TrimSpace(s[:len(s)-2])
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	hh, e1 := strconv.Atoi(parts[0])
	mm, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || hh < 0 || mm < 0 || mm >= 60 {
		return 0, false
	}
	ss := 0.0
	if len(parts) == 3 {
		v, e3 := strconv.ParseFloat(parts[2], 64)
		if e3 != nil || v < 0 || v >= 60 || !isFiniteFloat(v) {
			return 0, false
		}
		ss = v
	}
	if ampm != "" {
		if hh < 1 || hh > 12 {
			return 0, false
		}
		if ampm == "am" && hh == 12 {
			hh = 0
		} else if ampm == "pm" && hh < 12 {
			hh += 12
		}
	}
	return (float64(hh)*3600.0 + float64(mm)*60.0 + ss) / 86400.0, true
}

func parseExcelDateTimeString(s string, date1904 bool) (serial float64, hasDate bool, hasTime bool, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false, false, false
	}
	if ds, okD := parseExcelDateOnly(s, date1904); okD {
		return ds, true, false, true
	}
	if ts, okT := parseExcelTimeOnly(s); okT {
		return ts, false, true, true
	}
	if sp := strings.IndexAny(s, " T"); sp > 0 {
		// Split date and time (supporting optional "AM/PM" after space inside time part)
		if ds, okD := parseExcelDateOnly(s[:sp], date1904); okD {
			if ts, okT := parseExcelTimeOnly(s[sp+1:]); okT {
				return ds + ts, true, true, true
			}
		}
		// Fallback: handle "Mar 4, 2026 10:30 PM" by finding time start
		for i := len(s) - 1; i > 0; i-- {
			if s[i] == ':' {
				j := i - 1
				for j >= 0 && s[j] >= '0' && s[j] <= '9' {
					j--
				}
				if j > 0 && s[j] == ' ' {
					if ds, okD := parseExcelDateOnly(s[:j], date1904); okD {
						if ts, okT := parseExcelTimeOnly(s[j+1:]); okT {
							return ds + ts, true, true, true
						}
					}
				}
				break
			}
		}
	}
	return 0, false, false, false
}

func parsePlainNumericCoercion(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	neg := false
	hasSign := false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		hasSign = true
		s = strings.TrimSpace(s[1:])
	}
	hasCurrency := false
	if strings.HasPrefix(s, "$") {
		hasCurrency = true
		s = strings.TrimSpace(s[1:])
		if !hasSign && strings.HasPrefix(s, "-") {
			neg = true
			s = strings.TrimSpace(s[1:])
		}
	}
	hasPct := false
	if strings.HasSuffix(s, "%") {
		hasPct = true
		s = strings.TrimSpace(s[:len(s)-1])
	}
	if (hasCurrency && hasPct) || s == "" {
		return 0, false
	}
	if strings.ContainsRune(s, ',') {
		intPart := s
		if dot := strings.IndexByte(s, '.'); dot >= 0 {
			intPart = s[:dot]
			if strings.ContainsRune(s[dot+1:], ',') {
				return 0, false
			}
		}
		if eIdx := strings.IndexAny(intPart, "eE"); eIdx >= 0 {
			return 0, false
		}
		groups := strings.Split(intPart, ",")
		if len(groups[0]) < 1 || len(groups[0]) > 3 {
			return 0, false
		}
		for gi := 1; gi < len(groups); gi++ {
			if len(groups[gi]) != 3 {
				return 0, false
			}
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if s == "" || ((s[0] < '0' || s[0] > '9') && s[0] != '.') {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || !isFiniteFloat(n) {
		return 0, false
	}
	if neg {
		n = -n
	}
	if hasPct {
		n /= 100.0
	}
	return n, isFiniteFloat(n)
}

// parseExcelNumericString coerces Excel formatted numeric strings (commas, $, %, accounting parens, fractions, dates/times).
func parseExcelNumericString(s string, date1904 bool) (float64, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, false
	}
	// 1. Accounting parentheses: (100), $(100), (5)%
	if strings.HasPrefix(trimmed, "(") || strings.HasPrefix(trimmed, "$(") {
		prefixCurr := strings.HasPrefix(trimmed, "$(")
		body := trimmed
		if prefixCurr {
			body = body[1:]
		}
		pct := false
		if !prefixCurr && strings.HasSuffix(body, ")%") {
			pct = true
			body = body[:len(body)-1]
		}
		if strings.HasPrefix(body, "(") && strings.HasSuffix(body, ")") {
			inner := strings.TrimSpace(body[1 : len(body)-1])
			if inner == "" || strings.ContainsAny(inner, "()") || strings.HasPrefix(inner, "+") || strings.HasPrefix(inner, "-") || (prefixCurr && strings.HasPrefix(inner, "$")) {
				return 0, false
			}
			if prefixCurr {
				inner = "$" + inner
			}
			if pct {
				inner += "%"
			}
			if n, ok := parsePlainNumericCoercion(inner); ok && n >= 0 {
				return -n, true
			}
		}
		return 0, false
	}
	// 2. Plain numeric with optional $, %, validated thousands commas
	if n, ok := parsePlainNumericCoercion(trimmed); ok {
		return n, true
	}
	// 3. Mixed fraction "1 1/2", "-0 3/4"
	if sp := strings.IndexByte(trimmed, ' '); sp > 0 {
		if sl := strings.IndexByte(trimmed[sp+1:], '/'); sl > 0 {
			wholeStr := strings.TrimSpace(trimmed[:sp])
			fracPart := strings.TrimSpace(trimmed[sp+1:])
			numStr, denStr, found := strings.Cut(fracPart, "/")
			if found && !strings.ContainsRune(denStr, '/') {
				whole, e1 := strconv.ParseInt(wholeStr, 10, 64)
				num, e2 := strconv.ParseInt(strings.TrimSpace(numStr), 10, 64)
				den, e3 := strconv.ParseInt(strings.TrimSpace(denStr), 10, 64)
				if e1 == nil && e2 == nil && e3 == nil && num >= 0 && den > 0 {
					sign := 1.0
					if strings.HasPrefix(wholeStr, "-") {
						sign = -1.0
						whole = -whole
					}
					v := sign * (float64(whole) + float64(num)/float64(den))
					if isFiniteFloat(v) {
						return v, true
					}
				}
			}
		}
	}
	// 4. Date / Time strings
	if ds, _, _, ok := parseExcelDateTimeString(trimmed, date1904); ok {
		return ds, true
	}
	return 0, false
}

func (v evalVal) asString() string {
	v = v.scalar()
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

func evalShape(v evalVal) (rows, cols int) {
	if v.kind != evalArr || v.arr == nil {
		return 1, 1
	}
	return v.arr.rows, v.arr.cols
}

func evalAtOrScalar(v evalVal, r, c int) evalVal {
	if v.kind != evalArr || v.arr == nil || len(v.arr.data) == 0 {
		return v
	}
	rr, cc := r, c
	if v.arr.rows == 1 {
		rr = 0
	}
	if v.arr.cols == 1 {
		cc = 0
	}
	return v.arr.data[rr*v.arr.cols+cc]
}

func broadcastDims(r1, c1, r2, c2 int) (rows, cols int, ok bool) {
	rows = r1
	if r1 == 1 {
		rows = r2
	} else if r2 != 1 && r2 != r1 {
		return 0, 0, false
	}
	cols = c1
	if c1 == 1 {
		cols = c2
	} else if c2 != 1 && c2 != c1 {
		return 0, 0, false
	}
	return rows, cols, rows > 0 && cols > 0 && rows*cols <= 100_000
}

func broadcastBinaryOp(left, right evalVal, fn func(a, b evalVal) (evalVal, bool)) (evalVal, bool) {
	if left.kind != evalArr && right.kind != evalArr {
		return fn(left, right)
	}
	r1, c1 := evalShape(left)
	r2, c2 := evalShape(right)
	rows, cols, ok := broadcastDims(r1, c1, r2, c2)
	if !ok {
		if r1 <= 0 || c1 <= 0 || r2 <= 0 || c2 <= 0 || (r1 != 1 && r2 != 1 && r1 != r2) || (c1 != 1 && c2 != 1 && c1 != c2) {
			return errVal("#VALUE!"), true
		}
		return errVal("#NUM!"), true
	}
	data := make([]evalVal, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			v, okStep := fn(evalAtOrScalar(left, r, c), evalAtOrScalar(right, r, c))
			if !okStep {
				return evalVal{}, false
			}
			data[r*cols+c] = v
		}
	}
	return arrVal(rows, cols, data), true
}

func broadcastUnaryOp(v evalVal, fn func(x evalVal) (evalVal, bool)) (evalVal, bool) {
	if v.kind != evalArr {
		return fn(v)
	}
	if v.arr == nil || len(v.arr.data) == 0 {
		return errVal("#VALUE!"), true
	}
	data := make([]evalVal, len(v.arr.data))
	for i, item := range v.arr.data {
		res, ok := fn(item)
		if !ok {
			return evalVal{}, false
		}
		data[i] = res
	}
	return arrVal(v.arr.rows, v.arr.cols, data), true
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
	for {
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
		var cmpErr bool
		left, cmpErr = broadcastBinaryOp(left, right, func(a, b evalVal) (evalVal, bool) {
			cmp, validCmp, eCode := evalCompareValues(a, b)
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
		})
		if !cmpErr {
			return evalVal{}, false
		}
	}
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
		left, ok = broadcastBinaryOp(left, right, func(a, b evalVal) (evalVal, bool) {
			if a.kind == evalErr {
				return a, true
			}
			if b.kind == evalErr {
				return b, true
			}
			return evalVal{kind: evalStr, str: a.asString() + b.asString()}, true
		})
		if !ok {
			return evalVal{}, false
		}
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
		left, ok = broadcastBinaryOp(left, right, func(a, b evalVal) (evalVal, bool) {
			if a.kind == evalErr {
				return a, true
			}
			if b.kind == evalErr {
				return b, true
			}
			ln, e1 := a.asMathFloat()
			if e1 != "" {
				return errVal(e1), true
			}
			rn, e2 := b.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			if op == '+' {
				return evalVal{kind: evalNum, num: ln + rn}, true
			}
			return evalVal{kind: evalNum, num: ln - rn}, true
		})
		if !ok {
			return evalVal{}, false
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
		left, ok = broadcastBinaryOp(left, right, func(a, b evalVal) (evalVal, bool) {
			if a.kind == evalErr {
				return a, true
			}
			if b.kind == evalErr {
				return b, true
			}
			ln, e1 := a.asMathFloat()
			if e1 != "" {
				return errVal(e1), true
			}
			rn, e2 := b.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			if op == '*' {
				return evalVal{kind: evalNum, num: ln * rn}, true
			}
			if rn == 0 {
				return errVal("#DIV/0!"), true
			}
			return evalVal{kind: evalNum, num: ln / rn}, true
		})
		if !ok {
			return evalVal{}, false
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
		return broadcastBinaryOp(left, right, func(a, b evalVal) (evalVal, bool) {
			if a.kind == evalErr {
				return a, true
			}
			if b.kind == evalErr {
				return b, true
			}
			ln, e1 := a.asMathFloat()
			if e1 != "" {
				return errVal(e1), true
			}
			rn, e2 := b.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			if ln == 0 && rn == 0 {
				return errVal("#NUM!"), true
			}
			res := math.Pow(ln, rn)
			if !isFiniteFloat(res) {
				return errVal("#NUM!"), true
			}
			return evalVal{kind: evalNum, num: res}, true
		})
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
		return broadcastUnaryOp(v, func(x evalVal) (evalVal, bool) {
			if x.kind == evalErr {
				return x, true
			}
			if op == '+' && x.kind == evalStr {
				return x, true
			}
			n, e := x.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			if op == '-' {
				n = -n
			}
			return evalVal{kind: evalNum, num: n}, true
		})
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
		v, ok = broadcastUnaryOp(v, func(x evalVal) (evalVal, bool) {
			if x.kind == evalErr {
				return x, true
			}
			n, e := x.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			return evalVal{kind: evalNum, num: n / 100.0}, true
		})
		if !ok {
			return evalVal{}, false
		}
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

func (p *formulaParser) materializeArg(arg funcArgItem) (evalVal, bool) {
	if !arg.ok {
		return evalVal{}, false
	}
	if !arg.isRange {
		return arg.val, true
	}
	ars := arg.allAreas()
	if len(ars) == 0 {
		return evalVal{}, false
	}
	if len(ars) > 1 {
		return errVal("#VALUE!"), true
	}
	a := ars[0]
	if a.r1 == a.r2 && a.c1 == a.c2 {
		return p.ctx.resolveCell(a.sheetIdx, a.r1, a.c1, p.depth)
	}
	return p.ctx.materializeRange(a.sheetIdx, a.r1, a.c1, a.r2, a.c2, p.depth), true
}

func (p *formulaParser) parsePrimary() (evalVal, bool) {
	p.skipWS()
	if p.pos >= len(p.s) {
		return evalVal{}, false
	}
	ch := p.s[p.pos]
	if ch == '@' {
		p.pos++
		p.skipWS()
		savedAt := p.pos
		if rng, ok := p.tryParseRefExpr(false); ok {
			return p.implicitIntersectArg(rng), true
		}
		p.pos = savedAt
		v, ok := p.parsePostfix()
		if !ok {
			return evalVal{}, false
		}
		return p.implicitIntersectVal(v), true
	}
	if ch == '{' {
		return p.parseArrayLiteral()
	}
	if ch == '(' {
		savedPar := p.pos
		p.pos++
		if rng, okR := p.tryParseRefExpr(true); okR {
			p.skipWS()
			if p.pos < len(p.s) && p.s[p.pos] == ')' {
				p.pos++
				return p.materializeArg(rng)
			}
		}
		p.pos = savedPar + 1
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

	// Structured table reference, 3D sheet ref, range expression, or defined name.
	savedRef := p.pos
	if rng, ok := p.tryParseRefExpr(false); ok {
		return p.materializeArg(rng)
	}
	p.pos = savedRef

	ident := p.scanIdent()
	if ident == "" {
		return evalVal{}, false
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
	switch strings.ToUpper(ident) {
	case "_TRO_NONE":
		return evalVal{kind: evalNum, num: 0}, true
	case "_TRO_LEADING":
		return evalVal{kind: evalNum, num: 1}, true
	case "_TRO_TRAILING":
		return evalVal{kind: evalNum, num: 2}, true
	case "_TRO_ALL":
		return evalVal{kind: evalNum, num: 3}, true
	}
	if r, c, ok := ParseCellRef(ident); ok {
		return p.ctx.resolveCell(p.sheetIdx, r, c, p.depth)
	}
	if dnFml, ok := p.ctx.lookupDefinedName(p.sheetIdx, ident); ok {
		res, okDN := p.evalDefinedNameRefOrVal(p.sheetIdx, ident, dnFml, true)
		if !okDN {
			return evalVal{}, false
		}
		return p.materializeArg(res)
	}
	return evalVal{}, false
}

func (p *formulaParser) parseArrayLiteral() (evalVal, bool) {
	p.pos++ // skip '{'
	p.skipWS()
	if p.pos >= len(p.s) || p.s[p.pos] == '}' {
		return errVal("#VALUE!"), p.pos < len(p.s)
	}
	var rowsData [][]evalVal
	curRow := make([]evalVal, 0, 4)
	expectedCols := -1
	for {
		el, ok := p.parseComparison()
		if !ok {
			return evalVal{}, false
		}
		if el.kind == evalArr {
			return errVal("#VALUE!"), true
		}
		curRow = append(curRow, el)
		p.skipWS()
		if p.pos >= len(p.s) {
			return evalVal{}, false
		}
		switch p.s[p.pos] {
		case ',':
			p.pos++
			continue
		case ';':
			if expectedCols < 0 {
				expectedCols = len(curRow)
			} else if len(curRow) != expectedCols {
				return errVal("#VALUE!"), true
			}
			rowsData = append(rowsData, curRow)
			curRow = make([]evalVal, 0, expectedCols)
			p.pos++
			continue
		case '}':
			if expectedCols < 0 {
				expectedCols = len(curRow)
			} else if len(curRow) != expectedCols {
				return errVal("#VALUE!"), true
			}
			rowsData = append(rowsData, curRow)
			p.pos++
			nRows := len(rowsData)
			if nRows == 0 || expectedCols <= 0 {
				return errVal("#VALUE!"), true
			}
			flat := make([]evalVal, 0, nRows*expectedCols)
			for _, rd := range rowsData {
				flat = append(flat, rd...)
			}
			return arrVal(nRows, expectedCols, flat), true
		default:
			return evalVal{}, false
		}
	}
}

func (ctx *formulaEvalCtx) materializeRange(sheetIdx, r1, c1, r2, c2, depth int) evalVal {
	nRows := r2 - r1 + 1
	nCols := c2 - c1 + 1
	if nRows <= 0 || nCols <= 0 || nRows*nCols > 100_000 {
		return errVal("#NUM!")
	}
	data := make([]evalVal, nRows*nCols)
	for dr := 0; dr < nRows; dr++ {
		for dc := 0; dc < nCols; dc++ {
			v, ok := ctx.resolveCell(sheetIdx, r1+dr, c1+dc, depth)
			if !ok {
				v = evalVal{kind: evalBlank}
			}
			data[dr*nCols+dc] = v
		}
	}
	if nRows == 1 && nCols == 1 {
		return data[0]
	}
	return arrVal(nRows, nCols, data)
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
					return 0, -1, false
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
	areas    []rangeArea
	val      evalVal
}

func (a funcArgItem) allAreas() []rangeArea {
	if len(a.areas) > 0 {
		return a.areas
	}
	if a.isRange {
		return []rangeArea{{sheetIdx: a.sheetIdx, r1: a.r1, c1: a.c1, r2: a.r2, c2: a.c2}}
	}
	return nil
}

func makeRangeArg(areas ...rangeArea) funcArgItem {
	if len(areas) == 0 {
		return funcArgItem{}
	}
	first := areas[0]
	return funcArgItem{
		isRange:  true,
		ok:       true,
		sheetIdx: first.sheetIdx,
		r1:       first.r1,
		c1:       first.c1,
		r2:       first.r2,
		c2:       first.c2,
		areas:    areas,
	}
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
	return p.ctx.evalExprAt(trimmed, p.sheetIdx, p.curRow, p.curCol, p.depth+1)
}

func isRefAcceptingArg(fn string, argIdx int) bool {
	if argIdx != 0 {
		return false
	}
	switch fn {
	case "OFFSET", "ROW", "COLUMN", "AREAS", "SHEET", "SHEETS", "INDEX", "TRIMRANGE", "SINGLE":
		return true
	default:
		return false
	}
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
			var arg funcArgItem
			var ok bool
			if isRefAcceptingArg(fn, len(args)) {
				arg, ok = p.tryParseRefOrRangeArg()
				if ok {
					p.skipWS()
					if p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != ')' {
						ok = false
					}
				}
			}
			if !ok {
				p.pos = argStart
				arg, ok = p.parseFuncArg()
			}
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
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] == ',' || p.s[p.pos] == ')' {
			if ars := rng.allAreas(); !rng.isRange || len(ars) != 1 || ars[0].r1 != ars[0].r2 || ars[0].c1 != ars[0].c2 {
				return rng, true
			}
		}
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

func parseR1C1Axis(tok string, prefix byte, cur, maxLimit int) (int, string, bool) {
	if len(tok) == 0 || (tok[0] != prefix && tok[0] != prefix+('a'-'A')) {
		return 0, "", false
	}
	s := tok[1:]
	if len(s) == 0 {
		return cur, "", cur >= 0 && cur < maxLimit
	}
	if s[0] == '[' {
		end := strings.IndexByte(s, ']')
		if end <= 1 {
			return 0, "", false
		}
		off, err := strconv.Atoi(s[1:end])
		if err != nil {
			return 0, "", false
		}
		idx := cur + off
		if idx < 0 || idx >= maxLimit {
			return 0, "", false
		}
		return idx, s[end+1:], true
	}
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return cur, s, cur >= 0 && cur < maxLimit
	}
	abs, err := strconv.Atoi(s[:end])
	if err != nil || abs < 1 || abs > maxLimit {
		return 0, "", false
	}
	return abs - 1, s[end:], true
}

func parseR1C1Cell(tok string, curRow, curCol int) (int, int, bool) {
	tok = strings.TrimSpace(tok)
	r, rest, ok := parseR1C1Axis(tok, 'R', curRow, MaxRows)
	if !ok {
		return 0, 0, false
	}
	c, rest2, ok := parseR1C1Axis(rest, 'C', curCol, MaxCols)
	if !ok || rest2 != "" {
		return 0, 0, false
	}
	return r, c, true
}

// resolveIndirectTarget parses an A1 or R1C1 target string for INDIRECT(), supporting single cells, ranges, sheets, and defined names.
func (p *formulaParser) resolveIndirectTarget(refText string, a1 bool) (sheetIdx, r1, c1, r2, c2 int, isRange bool, errCode string) {
	s := strings.TrimSpace(refText)
	if s == "" {
		return 0, 0, 0, 0, 0, false, "#REF!"
	}
	targetSheet := p.sheetIdx
	rest := s
	if strings.HasPrefix(s, "'") {
		sub := &formulaParser{ctx: p.ctx, sheetIdx: p.sheetIdx, s: s}
		si, nextPos, ok := sub.parseQuotedSheetPrefix()
		if !ok {
			return 0, 0, 0, 0, 0, false, "#REF!"
		}
		targetSheet = si
		rest = strings.TrimSpace(s[nextPos:])
	} else if bang := strings.LastIndexByte(s, '!'); bang > 0 {
		shName := strings.ToLower(strings.TrimSpace(s[:bang]))
		si, exists := p.ctx.sheetByLC[shName]
		if !exists {
			return 0, 0, 0, 0, 0, false, "#REF!"
		}
		targetSheet = si
		rest = strings.TrimSpace(s[bang+1:])
	}
	if rest == "" {
		return 0, 0, 0, 0, 0, false, "#REF!"
	}

	if !a1 {
		if left, right, hasColon := strings.Cut(rest, ":"); hasColon {
			r1, c1, ok1 := parseR1C1Cell(left, p.curRow, p.curCol)
			r2, c2, ok2 := parseR1C1Cell(right, p.curRow, p.curCol)
			if ok1 && ok2 {
				if r1 > r2 {
					r1, r2 = r2, r1
				}
				if c1 > c2 {
					c1, c2 = c2, c1
				}
				return targetSheet, r1, c1, r2, c2, true, ""
			}
			return 0, 0, 0, 0, 0, false, "#REF!"
		}
		if r, c, ok := parseR1C1Cell(rest, p.curRow, p.curCol); ok {
			return targetSheet, r, c, r, c, false, ""
		}
		if dnFml, ok := p.ctx.lookupDefinedName(targetSheet, rest); ok {
			sub := &formulaParser{ctx: p.ctx, sheetIdx: targetSheet, curRow: p.curRow, curCol: p.curCol, depth: p.depth + 1, s: strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(dnFml), "="))}
			if rng, okR := sub.tryParseRangeArg(); okR {
				return rng.sheetIdx, rng.r1, rng.c1, rng.r2, rng.c2, true, ""
			}
		}
		return 0, 0, 0, 0, 0, false, "#REF!"
	}

	if strings.ContainsRune(rest, ':') {
		sub := &formulaParser{ctx: p.ctx, sheetIdx: targetSheet, curRow: p.curRow, curCol: p.curCol, depth: p.depth + 1, s: rest}
		if rng, okR := sub.tryParseRangeArg(); okR {
			return rng.sheetIdx, rng.r1, rng.c1, rng.r2, rng.c2, true, ""
		}
		return 0, 0, 0, 0, 0, false, "#REF!"
	}
	if r, c, ok := ParseCellRef(rest); ok {
		return targetSheet, r, c, r, c, false, ""
	}
	if dnFml, ok := p.ctx.lookupDefinedName(targetSheet, rest); ok {
		sub := &formulaParser{ctx: p.ctx, sheetIdx: targetSheet, curRow: p.curRow, curCol: p.curCol, depth: p.depth + 1, s: strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(dnFml), "="))}
		if rng, okR := sub.tryParseRangeArg(); okR {
			return rng.sheetIdx, rng.r1, rng.c1, rng.r2, rng.c2, true, ""
		}
		if r, c, okC := ParseCellRef(sub.s); okC {
			return targetSheet, r, c, r, c, false, ""
		}
	}
	return 0, 0, 0, 0, 0, false, "#REF!"
}

func (p *formulaParser) tryParseRangeArg() (funcArgItem, bool) {
	return p.tryParseRefExpr(false)
}

func (p *formulaParser) tryParseRefOrRangeArg() (funcArgItem, bool) {
	return p.tryParseRefExpr(false)
}

func (p *formulaParser) tryParseRefExpr(allowUnion bool) (funcArgItem, bool) {
	item, ok := p.tryParseRefIntersect()
	if !ok {
		return funcArgItem{}, false
	}
	if !allowUnion {
		return item, true
	}
	for {
		saved := p.pos
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != ',' {
			p.pos = saved
			return item, true
		}
		p.pos++
		nextItem, ok2 := p.tryParseRefIntersect()
		if !ok2 {
			p.pos = saved
			return funcArgItem{}, false
		}
		if !item.isRange {
			return item, true
		}
		if !nextItem.isRange {
			return nextItem, true
		}
		combined := append(append([]rangeArea(nil), item.allAreas()...), nextItem.allAreas()...)
		item = makeRangeArg(combined...)
	}
}

func (p *formulaParser) tryParseRefIntersect() (funcArgItem, bool) {
	left, ok := p.tryParseRefColon()
	if !ok {
		return funcArgItem{}, false
	}
	for {
		saved := p.pos
		wsStart := p.pos
		p.skipWS()
		if p.pos == wsStart || p.pos >= len(p.s) {
			p.pos = saved
			return left, true
		}
		ch := p.s[p.pos]
		// Reject operator or delimiter chars immediately after whitespace
		if ch == '+' || ch == '-' || ch == '*' || ch == '/' || ch == '^' || ch == '&' ||
			ch == '=' || ch == '<' || ch == '>' || ch == ',' || ch == ')' || ch == ';' || ch == '}' || ch == '%' {
			p.pos = saved
			return left, true
		}
		right, okR := p.tryParseRefColon()
		if !okR {
			p.pos = saved
			return left, true
		}
		if !left.isRange {
			if left.val.kind == evalErr {
				continue
			}
			p.pos = saved
			return left, true
		}
		if !right.isRange {
			if right.val.kind == evalErr {
				left = right
				continue
			}
			p.pos = saved
			return left, true
		}
		inter := intersectAreaLists(left.allAreas(), right.allAreas())
		if len(inter) == 0 {
			left = funcArgItem{ok: true, val: errVal("#NULL!")}
		} else {
			left = makeRangeArg(inter...)
		}
	}
}

func intersectAreaLists(aList, bList []rangeArea) []rangeArea {
	var out []rangeArea
	for _, a := range aList {
		for _, b := range bList {
			if a.sheetIdx != b.sheetIdx {
				continue
			}
			r1 := a.r1
			if b.r1 > r1 {
				r1 = b.r1
			}
			c1 := a.c1
			if b.c1 > c1 {
				c1 = b.c1
			}
			r2 := a.r2
			if b.r2 < r2 {
				r2 = b.r2
			}
			c2 := a.c2
			if b.c2 < c2 {
				c2 = b.c2
			}
			if r1 <= r2 && c1 <= c2 {
				out = append(out, rangeArea{sheetIdx: a.sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2})
			}
		}
	}
	return out
}

func (p *formulaParser) tryParseRefColon() (funcArgItem, bool) {
	saved := p.pos
	left, sheetsLeft, leftTok, ok := p.tryParseRefAtomWithTok()
	if !ok {
		p.pos = saved
		return funcArgItem{}, false
	}

	// Check range / trim-range operators: `.:.`, `.:`, `:.`, `:`
	opPos := p.pos
	trimMode := 0 // 0 = ':', 1 = '.:', 2 = ':.', 3 = '.:.'
	opLen := 0
	if p.pos+3 <= len(p.s) && p.s[p.pos:p.pos+3] == ".:." {
		trimMode = 3
		opLen = 3
	} else if p.pos+2 <= len(p.s) && p.s[p.pos:p.pos+2] == ".:" {
		trimMode = 1
		opLen = 2
	} else if p.pos+2 <= len(p.s) && p.s[p.pos:p.pos+2] == ":." {
		trimMode = 2
		opLen = 2
	} else if p.pos < len(p.s) && p.s[p.pos] == ':' {
		trimMode = 0
		opLen = 1
	}

	if opLen == 0 {
		// Propagate sheet-prefix single-cell ref across 3D sheet span if needed
		if len(sheetsLeft) > 1 && left.isRange && len(left.allAreas()) == 1 {
			base := left.allAreas()[0]
			expanded := make([]rangeArea, len(sheetsLeft))
			for i, si := range sheetsLeft {
				expanded[i] = rangeArea{sheetIdx: si, r1: base.r1, c1: base.c1, r2: base.r2, c2: base.c2}
			}
			return makeRangeArg(expanded...), true
		}
		return left, true
	}

	p.pos = opPos + opLen

	// Optional column-only or row-only range (`A:C`, `1:5`, `Sheet1!A:B`, `Sheet1:Sheet3!A:B`)
	if leftTok != "" && !left.isRange && left.val.kind == evalBlank {
		targetSheets := sheetsLeft
		if len(targetSheets) == 0 {
			targetSheets = []int{p.sheetIdx}
		}
		p.trySkipOptionalSheetPrefix(targetSheets[0])
		rightTok := p.readRefToken()
		var r1, c1, r2, c2 int
		validColRow := false
		col1, isCol1 := parseColTokenOnly(leftTok)
		col2, isCol2 := parseColTokenOnly(rightTok)
		if isCol1 && isCol2 {
			c1, c2 = col1, col2
			r1 = 0
			r2 = p.ctx.maxRowIdx[targetSheets[0]]
			if trimMode > 0 && len(targetSheets) == 1 {
				r2 = MaxRows - 1
			}
			validColRow = true
		} else {
			row1, isRow1 := parseRowTokenOnly(leftTok)
			row2, isRow2 := parseRowTokenOnly(rightTok)
			if isRow1 && isRow2 {
				r1, r2 = row1, row2
				c1 = 0
				c2 = p.ctx.maxColIdx[targetSheets[0]]
				validColRow = true
			}
		}
		if !validColRow {
			p.pos = saved
			return funcArgItem{}, false
		}
		if r1 > r2 {
			r1, r2 = r2, r1
		}
		if c1 > c2 {
			c1, c2 = c2, c1
		}
		if trimMode > 0 {
			ar := p.trimAndClampArea(rangeArea{sheetIdx: targetSheets[0], r1: r1, c1: c1, r2: r2, c2: c2}, trimMode, trimMode)
			return ar, true
		}
		if (r2-r1+1)*(c2-c1+1) > 50_000 {
			if !p.clampUsedExtent(targetSheets[0], &r1, &c1, &r2, &c2) {
				p.pos = saved
				return funcArgItem{}, false
			}
		}
		areas := make([]rangeArea, len(targetSheets))
		for i, si := range targetSheets {
			areas[i] = rangeArea{sheetIdx: si, r1: r1, c1: c1, r2: r2, c2: c2}
		}
		return makeRangeArg(areas...), true
	}

	if !left.isRange {
		if left.val.kind == evalErr {
			return left, true
		}
		p.pos = opPos
		return left, true
	}

	right, sheetsRight, _, okR := p.tryParseRefAtomWithTok()
	if !okR || !right.isRange {
		if okR && !right.isRange && right.val.kind == evalErr {
			return right, true
		}
		p.pos = opPos
		return left, true
	}
	_ = sheetsRight

	lAreas := left.allAreas()
	rAreas := right.allAreas()
	if len(lAreas) == 0 || len(rAreas) == 0 {
		p.pos = opPos
		return left, true
	}
	a := lAreas[0]
	b := rAreas[0]
	r1, c1 := minInt(a.r1, b.r1), minInt(a.c1, b.c1)
	r2, c2 := maxInt(a.r2, b.r2), maxInt(a.c2, b.c2)
	if len(sheetsLeft) > 1 {
		areas := make([]rangeArea, len(sheetsLeft))
		for i, si := range sheetsLeft {
			areas[i] = rangeArea{sheetIdx: si, r1: r1, c1: c1, r2: r2, c2: c2}
		}
		return makeRangeArg(areas...), true
	}
	if trimMode > 0 {
		return p.trimAndClampArea(rangeArea{sheetIdx: a.sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2}, trimMode, trimMode), true
	}
	if (r2-r1+1)*(c2-c1+1) > 50_000 {
		if !p.clampUsedExtent(a.sheetIdx, &r1, &c1, &r2, &c2) {
			return funcArgItem{ok: true, val: errVal("#NUM!")}, true
		}
	}
	return makeRangeArg(rangeArea{sheetIdx: a.sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2}), true
}

func (p *formulaParser) clampUsedExtent(si int, r1, c1, r2, c2 *int) bool {
	if mr := p.ctx.maxRowIdx[si]; *r2 > mr {
		if mr < *r1 {
			*r2 = *r1
		} else {
			*r2 = mr
		}
	}
	if mc := p.ctx.maxColIdx[si]; *c2 > mc {
		if mc < *c1 {
			*c2 = *c1
		} else {
			*c2 = mc
		}
	}
	return (*r2-*r1+1)*(*c2-*c1+1) <= 50_000
}

func (p *formulaParser) trimAndClampArea(ar rangeArea, trimRows, trimCols int) funcArgItem {
	// Restrict large infinite/column ranges cleanly to sheet populated bounds first
	if ar.sheetIdx >= 0 && ar.sheetIdx < len(p.ctx.maxRowIdx) {
		if mr := p.ctx.maxRowIdx[ar.sheetIdx]; (trimRows == 2 || trimRows == 3) && ar.r2 > mr {
			if mr >= ar.r1 {
				ar.r2 = mr
			} else {
				return funcArgItem{ok: true, val: errVal("#CALC!")}
			}
		}
		if mc := p.ctx.maxColIdx[ar.sheetIdx]; (trimCols == 2 || trimCols == 3) && ar.c2 > mc {
			if mc >= ar.c1 {
				ar.c2 = mc
			} else {
				return funcArgItem{ok: true, val: errVal("#CALC!")}
			}
		}
	}
	if (ar.r2-ar.r1+1)*(ar.c2-ar.c1+1) > 50_000 {
		if !p.clampUsedExtent(ar.sheetIdx, &ar.r1, &ar.c1, &ar.r2, &ar.c2) {
			return funcArgItem{ok: true, val: errVal("#NUM!")}
		}
	}
	minR, minC := ar.r2+1, ar.c2+1
	maxR, maxC := ar.r1-1, ar.c1-1
	cellNonBlank := func(r, c int) bool {
		v, ok := p.ctx.resolveCell(ar.sheetIdx, r, c, p.depth)
		if !ok || v.kind == evalBlank {
			return false
		}
		if v.kind == evalStr && v.str == "" {
			return false
		}
		return true
	}
	for r := ar.r1; r <= ar.r2; r++ {
		for c := ar.c1; c <= ar.c2; c++ {
			if cellNonBlank(r, c) {
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if c < minC {
					minC = c
				}
				if c > maxC {
					maxC = c
				}
			}
		}
	}
	if maxR < minR || maxC < minC {
		return funcArgItem{ok: true, val: errVal("#CALC!")}
	}
	out := ar
	if trimRows == 1 || trimRows == 3 {
		out.r1 = minR
	}
	if trimRows == 2 || trimRows == 3 {
		out.r2 = maxR
	}
	if trimCols == 1 || trimCols == 3 {
		out.c1 = minC
	}
	if trimCols == 2 || trimCols == 3 {
		out.c2 = maxC
	}
	if out.r1 > out.r2 || out.c1 > out.c2 {
		return funcArgItem{ok: true, val: errVal("#CALC!")}
	}
	return makeRangeArg(out)
}

func (p *formulaParser) tryParseRefAtomWithTok() (item funcArgItem, sheets []int, colRowTok string, ok bool) {
	saved := p.pos
	if p.pos >= len(p.s) {
		return funcArgItem{}, nil, "", false
	}
	if p.s[p.pos] == '(' {
		p.pos++
		inner, okIn := p.tryParseRefExpr(true)
		p.skipWS()
		if okIn && p.pos < len(p.s) && p.s[p.pos] == ')' {
			p.pos++
			return inner, nil, "", true
		}
		p.pos = saved
		return funcArgItem{}, nil, "", false
	}

	// Table-less structured ref starting with `[`
	if p.s[p.pos] == '[' {
		if stItem, errCode, matched := p.tryParseStructuredRef(""); matched {
			if errCode != "" {
				return funcArgItem{ok: true, val: errVal(errCode)}, nil, "", true
			}
			return stItem, nil, "", true
		}
		p.pos = saved
		return funcArgItem{}, nil, "", false
	}

	// Reference-producing functions: INDIRECT, OFFSET, TRIMRANGE, INDEX (when targeting a ref)
	if res, okFn := p.tryParseRefFunction(); okFn {
		return res, nil, "", true
	}
	p.pos = saved

	// Optional sheet or 3D sheet span prefix (`Sheet1!`, `'Sheet 1'!`, `Sheet1:Sheet3!`, `'A:B'!`)
	targetSheets := []int{p.sheetIdx}
	hasSheetPrefix := false
	if parsedSheets, nextPos, errCode, matched := p.parseSheetSpanPrefix(); matched {
		hasSheetPrefix = true
		p.pos = nextPos
		if errCode != "" {
			// Advance past identifier after `!` so expression parser finishes cleanly
			_ = p.readRefToken()
			return funcArgItem{ok: true, val: errVal(errCode)}, nil, "", true
		}
		targetSheets = parsedSheets
	}
	_ = hasSheetPrefix

	// Structured ref with table name (`Table1[Col]` or `Sheet1!Table1[Col]`)
	if len(targetSheets) == 1 {
		beforeTbl := p.pos
		if stItem, errCode, matched := p.tryParseTableNameStructuredRef(); matched {
			if errCode != "" {
				return funcArgItem{ok: true, val: errVal(errCode)}, nil, "", true
			}
			return stItem, nil, "", true
		}
		p.pos = beforeTbl
	}

	tokPos := p.pos
	tok := p.readRefToken()
	if tok != "" {
		if r, c, okCell := ParseCellRef(tok); okCell {
			// Guard against `Table1[...]` or `LOG10(` or identifier followed by `!`
			if p.pos < len(p.s) && (p.s[p.pos] == '(' || p.s[p.pos] == '!' || p.s[p.pos] == '[') {
				p.pos = saved
				return funcArgItem{}, nil, "", false
			}
			si := targetSheets[0]
			if len(targetSheets) == 1 {
				return makeRangeArg(rangeArea{sheetIdx: si, r1: r, c1: c, r2: r, c2: c}), targetSheets, "", true
			}
			areas := make([]rangeArea, len(targetSheets))
			for i, sIdx := range targetSheets {
				areas[i] = rangeArea{sheetIdx: sIdx, r1: r, c1: c, r2: r, c2: c}
			}
			return makeRangeArg(areas...), targetSheets, "", true
		}
		// Column-only or row-only left token (only valid when followed by `:` / `.:` / `:.` / `.:.`)
		if _, isC := parseColTokenOnly(tok); isC && p.pos < len(p.s) && (p.s[p.pos] == ':' || (p.pos+2 <= len(p.s) && p.s[p.pos:p.pos+2] == ".:")) {
			return funcArgItem{ok: true, val: evalVal{kind: evalBlank}}, targetSheets, tok, true
		}
		if _, isR := parseRowTokenOnly(tok); isR && p.pos < len(p.s) && (p.s[p.pos] == ':' || (p.pos+2 <= len(p.s) && p.s[p.pos:p.pos+2] == ".:")) {
			return funcArgItem{ok: true, val: evalVal{kind: evalBlank}}, targetSheets, tok, true
		}
	}

	// Defined name lookup (error #REF! if 3D sheet prefix)
	p.pos = tokPos
	ident := p.scanIdent()
	if ident != "" && (p.pos >= len(p.s) || (p.s[p.pos] != '(' && p.s[p.pos] != '[')) {
		if len(targetSheets) > 1 {
			return funcArgItem{ok: true, val: errVal("#REF!")}, nil, "", true
		}
		si := targetSheets[0]
		if dnFml, okDN := p.ctx.lookupDefinedName(si, ident); okDN {
			res, okEval := p.evalDefinedNameRefOrVal(si, ident, dnFml, true)
			if okEval {
				return res, targetSheets, "", true
			}
		}
		// Bare table name (e.g. `Table1`) returns table data range
		if tbl, okTbl := p.ctx.tablesByLC[strings.ToLower(ident)]; okTbl {
			return tableDataArea(tbl), nil, "", true
		}
	}
	if hasSheetPrefix {
		// Unrecognized name after valid sheet prefix
		return funcArgItem{}, nil, "", false
	}
	p.pos = saved
	return funcArgItem{}, nil, "", false
}

func (p *formulaParser) tryParseRefFunction() (funcArgItem, bool) {
	saved := p.pos
	id := normalizeFuncName(p.scanIdent())
	if id != "INDIRECT" && id != "OFFSET" && id != "TRIMRANGE" && id != "INDEX" && id != "SINGLE" {
		p.pos = saved
		return funcArgItem{}, false
	}
	p.skipWS()
	if p.pos >= len(p.s) || p.s[p.pos] != '(' {
		p.pos = saved
		return funcArgItem{}, false
	}
	p.pos++
	p.skipWS()
	var args []funcArgItem
	if p.pos < len(p.s) && p.s[p.pos] != ')' {
		for {
			argStart := p.pos
			var a funcArgItem
			var okA bool
			if isRefAcceptingArg(id, len(args)) {
				a, okA = p.tryParseRefOrRangeArg()
				if okA {
					p.skipWS()
					if p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != ')' {
						okA = false
					}
				}
			}
			if !okA {
				p.pos = argStart
				a, okA = p.parseFuncArg()
			}
			if !okA {
				p.pos = saved
				return funcArgItem{}, false
			}
			args = append(args, a)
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
		p.pos = saved
		return funcArgItem{}, false
	}
	p.pos++

	switch id {
	case "INDIRECT":
		if len(args) < 1 || len(args) > 2 || args[0].isRange || args[0].val.kind != evalStr {
			p.pos = saved
			return funcArgItem{}, false
		}
		a1 := true
		if len(args) == 2 && !args[1].isRange && args[1].val.kind != evalBlank {
			if b, errB := args[1].val.asMathFloat(); errB == "" {
				a1 = b != 0
			} else {
				a1 = false
			}
		}
		si, r1, c1, r2, c2, _, errCode := p.resolveIndirectTarget(args[0].val.str, a1)
		if errCode != "" {
			return funcArgItem{ok: true, val: errVal(errCode)}, true
		}
		return makeRangeArg(rangeArea{sheetIdx: si, r1: r1, c1: c1, r2: r2, c2: c2}), true

	case "OFFSET":
		rng, errCode, okOff := evalOffsetToRange(args)
		if !okOff {
			p.pos = saved
			return funcArgItem{}, false
		}
		if errCode != "" {
			return funcArgItem{ok: true, val: errVal(errCode)}, true
		}
		return rng, true

	case "TRIMRANGE":
		if len(args) < 1 || len(args) > 3 {
			return funcArgItem{ok: true, val: errVal("#VALUE!")}, true
		}
		if !args[0].isRange {
			if args[0].val.kind == evalErr {
				return funcArgItem{ok: true, val: args[0].val}, true
			}
			p.pos = saved
			return funcArgItem{}, false
		}
		ars := args[0].allAreas()
		if len(ars) != 1 {
			return funcArgItem{ok: true, val: errVal("#VALUE!")}, true
		}
		tRows, tCols := 3, 3
		if len(args) >= 2 && args[1].val.kind != evalBlank {
			v, e := args[1].val.asMathFloat()
			if e != "" {
				return funcArgItem{ok: true, val: errVal(e)}, true
			}
			tRows = int(math.Trunc(v))
		}
		if len(args) >= 3 && args[2].val.kind != evalBlank {
			v, e := args[2].val.asMathFloat()
			if e != "" {
				return funcArgItem{ok: true, val: errVal(e)}, true
			}
			tCols = int(math.Trunc(v))
		}
		if tRows < 0 || tRows > 3 || tCols < 0 || tCols > 3 {
			return funcArgItem{ok: true, val: errVal("#VALUE!")}, true
		}
		return p.trimAndClampArea(ars[0], tRows, tCols), true

	case "SINGLE":
		if len(args) != 1 {
			return funcArgItem{ok: true, val: errVal("#VALUE!")}, true
		}
		return funcArgItem{ok: true, val: p.implicitIntersectArg(args[0])}, true

	case "INDEX":
		if len(args) < 2 || len(args) > 4 || !args[0].isRange || args[1].isRange {
			p.pos = saved
			return funcArgItem{}, false
		}
		ars := args[0].allAreas()
		if len(ars) == 0 {
			p.pos = saved
			return funcArgItem{}, false
		}
		areaIdx := 1
		if len(args) == 4 && args[3].val.kind != evalBlank {
			if args[3].isRange {
				p.pos = saved
				return funcArgItem{}, false
			}
			an, ea := args[3].val.asMathFloat()
			if ea != "" {
				return funcArgItem{ok: true, val: errVal(ea)}, true
			}
			areaIdx = int(math.Trunc(an))
		}
		if areaIdx < 1 || areaIdx > len(ars) {
			return funcArgItem{ok: true, val: errVal("#REF!")}, true
		}
		base := ars[areaIdx-1]
		nRows := base.r2 - base.r1 + 1
		nCols := base.c2 - base.c1 + 1
		rowN, e1 := args[1].val.asMathFloat()
		if e1 != "" {
			return funcArgItem{ok: true, val: errVal(e1)}, true
		}
		rIdx := int(math.Trunc(rowN))
		cIdx := 1
		cExplicit := len(args) >= 3
		if cExplicit {
			if args[2].isRange {
				p.pos = saved
				return funcArgItem{}, false
			}
			colN, e2 := args[2].val.asMathFloat()
			if e2 != "" {
				return funcArgItem{ok: true, val: errVal(e2)}, true
			}
			cIdx = int(math.Trunc(colN))
		}
		if !cExplicit && nRows == 1 && nCols > 1 {
			cIdx = rIdx
			rIdx = 1
		}
		if rIdx < 0 || cIdx < 0 || (!cExplicit && rIdx == 0) {
			return funcArgItem{ok: true, val: errVal("#VALUE!")}, true
		}
		if rIdx > nRows || cIdx > nCols {
			return funcArgItem{ok: true, val: errVal("#REF!")}, true
		}
		r1, r2 := base.r1, base.r2
		if rIdx > 0 {
			r1, r2 = base.r1+rIdx-1, base.r1+rIdx-1
		}
		c1, c2 := base.c1, base.c2
		if cIdx > 0 {
			c1, c2 = base.c1+cIdx-1, base.c1+cIdx-1
		}
		return makeRangeArg(rangeArea{sheetIdx: base.sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2}), true
	}
	p.pos = saved
	return funcArgItem{}, false
}

func (p *formulaParser) evalDefinedNameRefOrVal(scopeSheet int, name, dnFml string, allowUnion bool) (funcArgItem, bool) {
	dnKey := strconv.Itoa(scopeSheet) + ":" + strings.ToLower(strings.TrimSpace(name))
	if p.ctx.visitingNames[dnKey] {
		return funcArgItem{}, false
	}
	clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(dnFml), "="))
	if clean == "" {
		return funcArgItem{}, false
	}
	shifted := shiftFormulaA1Wrapping(clean, p.curRow, p.curCol)
	p.ctx.visitingNames[dnKey] = true
	defer delete(p.ctx.visitingNames, dnKey)

	sub := &formulaParser{
		ctx:      p.ctx,
		sheetIdx: scopeSheet,
		curRow:   p.curRow,
		curCol:   p.curCol,
		depth:    p.depth + 1,
		s:        shifted,
	}
	if rng, okR := sub.tryParseRefExpr(allowUnion); okR {
		sub.skipWS()
		if sub.pos == len(sub.s) {
			return rng, true
		}
	}
	sub.pos = 0
	if v, okV := sub.parseComparison(); okV {
		sub.skipWS()
		if sub.pos == len(sub.s) {
			return funcArgItem{ok: true, val: v}, true
		}
	}
	return funcArgItem{}, false
}

func (p *formulaParser) parseSheetSpanPrefix() (sheets []int, nextPos int, errCode string, matched bool) {
	n := len(p.s)
	readQuoted := func(pos int) (string, int, bool) {
		if pos >= n || p.s[pos] != '\'' {
			return "", pos, false
		}
		i := pos + 1
		var b strings.Builder
		for i < n {
			if p.s[i] == '\'' {
				if i+1 < n && p.s[i+1] == '\'' {
					b.WriteByte('\'')
					i += 2
					continue
				}
				return b.String(), i + 1, true
			}
			b.WriteByte(p.s[i])
			i++
		}
		return "", pos, false
	}
	readUnquoted := func(pos int) (string, int) {
		i := pos
		for i < n {
			r, w := utf8.DecodeRuneInString(p.s[i:])
			if unicode.IsLetter(r) || (r >= '0' && r <= '9') || r == '_' || r == '.' {
				i += w
				continue
			}
			break
		}
		return p.s[pos:i], i
	}
	expand := func(n1, n2 string) ([]int, string) {
		s1, ok1 := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(n1))]
		s2, ok2 := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(n2))]
		if !ok1 || !ok2 {
			return nil, "#REF!"
		}
		lo, hi := s1, s2
		if lo > hi {
			lo, hi = hi, lo
		}
		out := make([]int, 0, hi-lo+1)
		for s := lo; s <= hi; s++ {
			out = append(out, s)
		}
		return out, ""
	}

	if p.pos < n && p.s[p.pos] == '\'' {
		first, afterQ, okQ := readQuoted(p.pos)
		if !okQ {
			return nil, 0, "", false
		}
		if afterQ < n && p.s[afterQ] == '!' {
			if idx, ok := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(first))]; ok {
				return []int{idx}, afterQ + 1, "", true
			}
			if left, right, hasColon := strings.Cut(first, ":"); hasColon {
				span, ec := expand(left, right)
				return span, afterQ + 1, ec, true
			}
			return nil, afterQ + 1, "#NAME?", true
		}
		if afterQ < n && p.s[afterQ] == ':' {
			var second string
			var after2 int
			if afterQ+1 < n && p.s[afterQ+1] == '\'' {
				var ok2 bool
				second, after2, ok2 = readQuoted(afterQ + 1)
				if !ok2 {
					return nil, 0, "", false
				}
			} else {
				second, after2 = readUnquoted(afterQ + 1)
			}
			if after2 < n && p.s[after2] == '!' {
				span, ec := expand(first, second)
				return span, after2 + 1, ec, true
			}
		}
		return nil, 0, "", false
	}

	first, after1 := readUnquoted(p.pos)
	if first == "" {
		return nil, 0, "", false
	}
	if after1 < n && p.s[after1] == '!' {
		idx, ok := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(first))]
		if !ok {
			return nil, after1 + 1, "#NAME?", true
		}
		return []int{idx}, after1 + 1, "", true
	}
	if after1 < n && p.s[after1] == ':' {
		var second string
		var after2 int
		if after1+1 < n && p.s[after1+1] == '\'' {
			var ok2 bool
			second, after2, ok2 = readQuoted(after1 + 1)
			if !ok2 {
				return nil, 0, "", false
			}
		} else {
			second, after2 = readUnquoted(after1 + 1)
		}
		if second != "" && after2 < n && p.s[after2] == '!' {
			span, ec := expand(first, second)
			return span, after2 + 1, ec, true
		}
	}
	return nil, 0, "", false
}

func tableDataArea(tbl tableIndexEntry) funcArgItem {
	r1, r2 := tbl.dataR1, tbl.dataR2
	if r2 < r1 {
		r1, r2 = tbl.r1, tbl.r2
	}
	return makeRangeArg(rangeArea{sheetIdx: tbl.sheetIdx, r1: r1, c1: tbl.c1, r2: r2, c2: tbl.c2})
}

func (p *formulaParser) tryParseTableNameStructuredRef() (funcArgItem, string, bool) {
	saved := p.pos
	name := p.scanIdent()
	if name == "" || p.pos >= len(p.s) || p.s[p.pos] != '[' {
		p.pos = saved
		return funcArgItem{}, "", false
	}
	return p.tryParseStructuredRef(name)
}

func (p *formulaParser) tryParseStructuredRef(tableName string) (funcArgItem, string, bool) {
	saved := p.pos
	if p.pos >= len(p.s) || p.s[p.pos] != '[' {
		return funcArgItem{}, "", false
	}
	// Extract balanced top-level [...] slice
	depth := 0
	i := p.pos
	for i < len(p.s) {
		switch p.s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				i++
				goto parsedBracket
			}
		case '\'':
			if i+1 < len(p.s) {
				i++
			}
		}
		i++
	}
	p.pos = saved
	return funcArgItem{}, "", false

parsedBracket:
	raw := strings.TrimSpace(p.s[p.pos+1 : i-1])
	p.pos = i

	var tbl tableIndexEntry
	foundTbl := false
	if tableName == "" {
		if p.sheetIdx >= 0 && p.sheetIdx < len(p.ctx.tablesBySheet) {
			for _, cand := range p.ctx.tablesBySheet[p.sheetIdx] {
				if p.curRow >= cand.r1 && p.curRow <= cand.r2 && p.curCol >= cand.c1 && p.curCol <= cand.c2 {
					tbl = cand
					foundTbl = true
					break
				}
			}
		}
		if !foundTbl {
			return funcArgItem{}, "#VALUE!", true
		}
	} else {
		t, ok := p.ctx.tablesByLC[strings.ToLower(strings.TrimSpace(tableName))]
		if !ok {
			return funcArgItem{}, "#NAME?", true
		}
		tbl = t
	}

	// Tokenize structured ref items: `[@Col]`, `[#All]`, `[#Data],[Col1]:[Col2]`
	hasAll, hasHeaders, hasData, hasTotals, hasThisRow := false, false, false, false, false
	var colNames []string
	var colRange [2]string
	hasColRange := false

	unescapeItem := func(s string) string {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
		return strings.ReplaceAll(strings.ReplaceAll(s, "'[", "["), "']", "]")
	}

	// Support `@Col` or `[[#This Row],[Col]]` or comma-separated bracket segments
	handleToken := func(tok string) {
		t := unescapeItem(tok)
		if strings.HasPrefix(t, "@") {
			hasThisRow = true
			rest := strings.TrimSpace(t[1:])
			if rest != "" {
				colNames = append(colNames, unescapeItem(rest))
			}
			return
		}
		switch strings.ToLower(t) {
		case "#all":
			hasAll = true
		case "#headers":
			hasHeaders = true
		case "#data":
			hasData = true
		case "#totals":
			hasTotals = true
		case "#this row":
			hasThisRow = true
		default:
			if t != "" {
				colNames = append(colNames, t)
			}
		}
	}

	if !strings.Contains(raw, "[") {
		handleToken(raw)
	} else {
		// Parse top-level comma segments inside outer [...] respecting inner [...] and col1]:[col2
		var segs []string
		segStart := 0
		bDepth := 0
		for j := 0; j < len(raw); j++ {
			switch raw[j] {
			case '[':
				bDepth++
			case ']':
				bDepth--
			case ',':
				if bDepth == 0 {
					segs = append(segs, strings.TrimSpace(raw[segStart:j]))
					segStart = j + 1
				}
			}
		}
		segs = append(segs, strings.TrimSpace(raw[segStart:]))
		for _, seg := range segs {
			// Check for `[Col1]:[Col2]`
			if b1End := strings.Index(seg, "]:["); strings.HasPrefix(seg, "[") && b1End > 0 && strings.HasSuffix(seg, "]") {
				colRange[0] = unescapeItem(seg[:b1End+1])
				colRange[1] = unescapeItem(seg[b1End+2:])
				hasColRange = true
			} else {
				handleToken(seg)
			}
		}
	}

	r1, r2 := tbl.dataR1, tbl.dataR2
	if hasThisRow {
		if p.curRow < tbl.r1 || p.curRow > tbl.r2 {
			return funcArgItem{}, "#VALUE!", true
		}
		r1, r2 = p.curRow, p.curRow
	} else if hasAll || (hasHeaders && hasData && hasTotals) {
		r1, r2 = tbl.r1, tbl.r2
	} else if hasHeaders && hasData {
		if !tbl.hasHeader {
			return funcArgItem{}, "#REF!", true
		}
		r1, r2 = tbl.r1, tbl.dataR2
	} else if hasData && hasTotals {
		if !tbl.hasTotals {
			return funcArgItem{}, "#REF!", true
		}
		r1, r2 = tbl.dataR1, tbl.r2
	} else if hasHeaders {
		if !tbl.hasHeader {
			return funcArgItem{}, "#REF!", true
		}
		r1, r2 = tbl.r1, tbl.r1
	} else if hasTotals {
		if !tbl.hasTotals {
			return funcArgItem{}, "#REF!", true
		}
		r1, r2 = tbl.r2, tbl.r2
	}
	if r2 < r1 {
		return funcArgItem{}, "#REF!", true
	}

	c1, c2 := tbl.c1, tbl.c2
	if hasColRange {
		idx1, ok1 := tbl.colByLC[strings.ToLower(colRange[0])]
		idx2, ok2 := tbl.colByLC[strings.ToLower(colRange[1])]
		if !ok1 || !ok2 {
			return funcArgItem{}, "#REF!", true
		}
		if idx1 > idx2 {
			idx1, idx2 = idx2, idx1
		}
		c1, c2 = idx1, idx2
	} else if len(colNames) > 0 {
		if idx, okC := tbl.colByLC[strings.ToLower(colNames[len(colNames)-1])]; okC {
			c1, c2 = idx, idx
		} else {
			return funcArgItem{}, "#REF!", true
		}
	}
	return makeRangeArg(rangeArea{sheetIdx: tbl.sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2}), "", true
}

func (p *formulaParser) implicitIntersectArg(arg funcArgItem) evalVal {
	if !arg.ok {
		return errVal("#VALUE!")
	}
	if !arg.isRange {
		return p.implicitIntersectVal(arg.val)
	}
	ars := arg.allAreas()
	if len(ars) != 1 {
		return errVal("#VALUE!")
	}
	a := ars[0]
	if a.r1 == a.r2 && a.c1 == a.c2 {
		v, ok := p.ctx.resolveCell(a.sheetIdx, a.r1, a.c1, p.depth)
		if !ok {
			return evalVal{kind: evalBlank}
		}
		return v
	}
	if a.c1 == a.c2 {
		if p.curRow >= a.r1 && p.curRow <= a.r2 {
			v, ok := p.ctx.resolveCell(a.sheetIdx, p.curRow, a.c1, p.depth)
			if !ok {
				return evalVal{kind: evalBlank}
			}
			return v
		}
		return errVal("#VALUE!")
	}
	if a.r1 == a.r2 {
		if p.curCol >= a.c1 && p.curCol <= a.c2 {
			v, ok := p.ctx.resolveCell(a.sheetIdx, a.r1, p.curCol, p.depth)
			if !ok {
				return evalVal{kind: evalBlank}
			}
			return v
		}
		return errVal("#VALUE!")
	}
	return errVal("#VALUE!")
}

func (p *formulaParser) implicitIntersectVal(v evalVal) evalVal {
	if v.kind != evalArr || v.arr == nil {
		return v
	}
	if v.arr.rows == 1 && v.arr.cols == 1 && len(v.arr.data) > 0 {
		return v.arr.data[0]
	}
	return errVal("#VALUE!")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func evalOffsetToRange(args []funcArgItem) (funcArgItem, string, bool) {
	if len(args) < 3 || len(args) > 5 {
		return funcArgItem{}, "#VALUE!", true
	}
	if !args[0].isRange {
		if args[0].val.kind == evalErr {
			return funcArgItem{}, args[0].val.str, true
		}
		return funcArgItem{}, "#VALUE!", true
	}
	for i := 1; i < len(args); i++ {
		if args[i].isRange {
			return funcArgItem{}, "#VALUE!", true
		}
		if args[i].val.kind == evalErr {
			return funcArgItem{}, args[i].val.str, true
		}
	}
	rf, e1 := args[1].val.asMathFloat()
	cf, e2 := args[2].val.asMathFloat()
	if e1 != "" {
		return funcArgItem{}, e1, true
	}
	if e2 != "" {
		return funcArgItem{}, e2, true
	}
	rowOff := int(math.Trunc(rf))
	colOff := int(math.Trunc(cf))

	h := args[0].r2 - args[0].r1 + 1
	w := args[0].c2 - args[0].c1 + 1
	if len(args) >= 4 && args[3].val.kind != evalBlank {
		hf, eh := args[3].val.asMathFloat()
		if eh != "" {
			return funcArgItem{}, eh, true
		}
		h = int(math.Trunc(hf))
	}
	if len(args) >= 5 && args[4].val.kind != evalBlank {
		wf, ew := args[4].val.asMathFloat()
		if ew != "" {
			return funcArgItem{}, ew, true
		}
		w = int(math.Trunc(wf))
	}
	if h == 0 || w == 0 {
		return funcArgItem{}, "#REF!", true
	}
	r0 := args[0].r1 + rowOff
	c0 := args[0].c1 + colOff
	var r1, r2, c1, c2 int
	if h > 0 {
		r1, r2 = r0, r0+h-1
	} else {
		r1, r2 = r0+h+1, r0
	}
	if w > 0 {
		c1, c2 = c0, c0+w-1
	} else {
		c1, c2 = c0+w+1, c0
	}
	if r1 < 0 || c1 < 0 || r2 >= MaxRows || c2 >= MaxCols {
		return funcArgItem{}, "#REF!", true
	}
	return funcArgItem{isRange: true, ok: true, sheetIdx: args[0].sheetIdx, r1: r1, c1: c1, r2: r2, c2: c2}, "", true
}
