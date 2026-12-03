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

type wildTok struct {
	kind uint8 // 0=literal, 1=any(?), 2=star(*)
	ch   rune
}

type compiledWildcard struct {
	toks         []wildTok
	noWild       bool
	lowerLiteral string
}

func compileExcelWildcard(pattern string) compiledWildcard {
	if !strings.ContainsAny(pattern, "*?~") {
		return compiledWildcard{noWild: true, lowerLiteral: strings.ToLower(pattern)}
	}
	var toks []wildTok
	pRunes := []rune(strings.ToLower(pattern))
	for i := 0; i < len(pRunes); i++ {
		switch pRunes[i] {
		case '~':
			if i+1 < len(pRunes) {
				i++
				toks = append(toks, wildTok{kind: 0, ch: pRunes[i]})
			} else {
				toks = append(toks, wildTok{kind: 0, ch: '~'})
			}
		case '?':
			toks = append(toks, wildTok{kind: 1})
		case '*':
			if len(toks) == 0 || toks[len(toks)-1].kind != 2 {
				toks = append(toks, wildTok{kind: 2})
			}
		default:
			toks = append(toks, wildTok{kind: 0, ch: pRunes[i]})
		}
	}
	return compiledWildcard{toks: toks}
}

func (cw *compiledWildcard) match(text string) bool {
	if cw.noWild {
		return strings.EqualFold(text, cw.lowerLiteral)
	}
	pToks := cw.toks
	ti, pi := 0, 0
	starIdx, matchIdx := -1, 0
	// Zero-alloc ASCII fast path when text fits pure ASCII (<= 0x7F).
	isASCII := true
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			isASCII = false
			break
		}
	}
	if isASCII {
		n := len(text)
		for ti < n {
			ch := text[ti]
			if ch >= 'A' && ch <= 'Z' {
				ch += 'a' - 'A'
			}
			if pi < len(pToks) && (pToks[pi].kind == 1 || (pToks[pi].kind == 0 && pToks[pi].ch == rune(ch))) {
				ti++
				pi++
			} else if pi < len(pToks) && pToks[pi].kind == 2 {
				starIdx = pi
				matchIdx = ti
				pi++
			} else if starIdx != -1 {
				pi = starIdx + 1
				matchIdx++
				ti = matchIdx
			} else {
				return false
			}
		}
		for pi < len(pToks) && pToks[pi].kind == 2 {
			pi++
		}
		return pi == len(pToks)
	}

	tRunes := []rune(strings.ToLower(text))
	for ti < len(tRunes) {
		if pi < len(pToks) && (pToks[pi].kind == 1 || (pToks[pi].kind == 0 && pToks[pi].ch == tRunes[ti])) {
			ti++
			pi++
		} else if pi < len(pToks) && pToks[pi].kind == 2 {
			starIdx = pi
			matchIdx = ti
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			ti = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pToks) && pToks[pi].kind == 2 {
		pi++
	}
	return pi == len(pToks)
}

func matchExcelWildcard(text, pattern string) bool {
	cw := compileExcelWildcard(pattern)
	return cw.match(text)
}

type compiledCriteria struct {
	crit         evalVal
	isDirectVal  bool
	isEmptyStr   bool
	op           string
	rhs          string
	lowerRHS     string
	hasBoolRHS   bool
	rhsBool      bool
	hasNumRHS    bool
	rhsNum       float64
	wild         compiledWildcard
	matchesBlank bool
}

func compileCriteria(crit evalVal) compiledCriteria {
	cc := compiledCriteria{crit: crit}
	if crit.kind == evalErr || crit.kind == evalBlank || crit.kind == evalNum {
		cc.isDirectVal = true
		cc.matchesBlank = crit.kind == evalBlank
		return cc
	}
	raw := crit.str
	var op, rhs string
	switch {
	case strings.HasPrefix(raw, ">="), strings.HasPrefix(raw, "<="), strings.HasPrefix(raw, "<>"):
		op = raw[:2]
		rhs = raw[2:]
	case strings.HasPrefix(raw, ">"), strings.HasPrefix(raw, "<"), strings.HasPrefix(raw, "="):
		op = raw[:1]
		rhs = raw[1:]
	default:
		op = "="
		rhs = raw
	}
	cc.op = op
	cc.rhs = rhs
	if rhs == "" && (op == "=" || op == "<>") {
		cc.isEmptyStr = true
		cc.matchesBlank = (op == "=")
		return cc
	}
	trimmed := strings.TrimSpace(rhs)
	if strings.EqualFold(trimmed, "TRUE") {
		cc.hasBoolRHS = true
		cc.rhsBool = true
	} else if strings.EqualFold(trimmed, "FALSE") {
		cc.hasBoolRHS = true
		cc.rhsBool = false
	}
	if rn, err := strconv.ParseFloat(trimmed, 64); err == nil && isFiniteFloat(rn) {
		cc.hasNumRHS = true
		cc.rhsNum = rn
	} else {
		cc.lowerRHS = strings.ToLower(rhs)
		if op == "=" || op == "<>" {
			cc.wild = compileExcelWildcard(rhs)
		}
		if op == "<>" {
			cc.matchesBlank = true
		}
	}
	return cc
}

func (cc *compiledCriteria) match(v evalVal) bool {
	if cc.isDirectVal {
		switch cc.crit.kind {
		case evalErr:
			return v.kind == evalErr && strings.EqualFold(v.str, cc.crit.str)
		case evalBlank:
			if v.kind == evalErr {
				return false
			}
			return v.kind == evalBlank || (v.kind == evalStr && v.str == "")
		case evalNum:
			if v.kind == evalErr {
				return false
			}
			if cc.crit.isBool {
				return v.kind == evalNum && v.isBool && (v.num != 0) == (cc.crit.num != 0)
			}
			return v.kind == evalNum && !v.isBool && v.num == cc.crit.num
		}
	}
	if v.kind == evalErr {
		return false
	}
	if cc.isEmptyStr {
		isBlank := v.kind == evalBlank || (v.kind == evalStr && v.str == "")
		if cc.op == "=" {
			return isBlank
		}
		return !isBlank
	}
	if cc.hasBoolRHS && v.kind == evalNum && v.isBool {
		if cc.op == "=" {
			return (v.num != 0) == cc.rhsBool
		}
		if cc.op == "<>" {
			return (v.num != 0) != cc.rhsBool
		}
	}
	if cc.hasNumRHS {
		if v.kind == evalNum && !v.isBool {
			switch cc.op {
			case "=":
				return v.num == cc.rhsNum
			case "<>":
				return v.num != cc.rhsNum
			case ">":
				return v.num > cc.rhsNum
			case ">=":
				return v.num >= cc.rhsNum
			case "<":
				return v.num < cc.rhsNum
			case "<=":
				return v.num <= cc.rhsNum
			}
		}
		if cc.op != "<>" {
			return false
		}
		return v.kind != evalBlank
	}
	if v.kind == evalBlank {
		return cc.op == "<>"
	}
	ls := v.asString()
	switch cc.op {
	case "=":
		return cc.wild.match(ls)
	case "<>":
		return !cc.wild.match(ls)
	case ">":
		return strings.ToLower(ls) > cc.lowerRHS
	case ">=":
		return strings.ToLower(ls) >= cc.lowerRHS
	case "<":
		return strings.ToLower(ls) < cc.lowerRHS
	case "<=":
		return strings.ToLower(ls) <= cc.lowerRHS
	}
	return false
}

func evalCriteriaMatch(v, crit evalVal) bool {
	cc := compileCriteria(crit)
	return cc.match(v)
}

func sameRangeShape(a, b funcArgItem) bool {
	return (a.r2 - a.r1) == (b.r2 - b.r1) && (a.c2 - a.c1) == (b.c2 - b.c1)
}

func (p *formulaParser) collectNumericArgs(args []funcArgItem) ([]float64, string) {
	var nums []float64
	for _, arg := range args {
		if !arg.isRange {
			if arg.val.kind == evalArr && arg.val.arr != nil {
				for _, v := range arg.val.arr.data {
					if v.kind == evalErr {
						return nil, v.str
					}
					if v.kind == evalNum && !v.isBool {
						nums = append(nums, v.num)
					}
				}
				continue
			}
			if arg.val.kind == evalErr {
				return nil, arg.val.str
			}
			if arg.val.kind == evalBlank {
				continue
			}
			if arg.val.kind == evalNum {
				nums = append(nums, arg.val.num)
				continue
			}
			if arg.val.kind == evalStr {
				n, e := arg.val.asMathFloat()
				if e != "" {
					return nil, e
				}
				nums = append(nums, n)
			}
			continue
		}
		for _, ar := range arg.allAreas() {
			for r := ar.r1; r <= ar.r2; r++ {
				for c := ar.c1; c <= ar.c2; c++ {
					v, ok := p.ctx.resolveCell(ar.sheetIdx, r, c, p.depth)
					if !ok {
						continue
					}
					if v.kind == evalErr {
						return nil, v.str
					}
					if v.kind == evalNum && !v.isBool {
						nums = append(nums, v.num)
					}
				}
			}
		}
	}
	return nums, ""
}

func (p *formulaParser) evalFunction(fn string, args []funcArgItem) (evalVal, bool) {
	// Info / error inspection that inspects a single resolved value
	switch fn {
	case "ISERROR", "ISERR", "ISNA":
		if len(args) != 1 || args[0].isRange || !args[0].ok {
			return evalVal{}, false
		}
		v := args[0].val
		isErr := false
		if v.kind == evalErr {
			switch fn {
			case "ISERROR":
				isErr = true
			case "ISNA":
				isErr = strings.EqualFold(v.str, "#N/A")
			case "ISERR":
				isErr = !strings.EqualFold(v.str, "#N/A")
			}
		}
		if isErr {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ERROR.TYPE":
		if len(args) != 1 || args[0].isRange || !args[0].ok {
			return evalVal{}, false
		}
		v := args[0].val
		if v.kind != evalErr {
			return errVal("#N/A"), true
		}
		switch strings.ToUpper(strings.TrimSpace(v.str)) {
		case "#NULL!":
			return evalVal{kind: evalNum, num: 1}, true
		case "#DIV/0!":
			return evalVal{kind: evalNum, num: 2}, true
		case "#VALUE!":
			return evalVal{kind: evalNum, num: 3}, true
		case "#REF!":
			return evalVal{kind: evalNum, num: 4}, true
		case "#NAME?":
			return evalVal{kind: evalNum, num: 5}, true
		case "#NUM!":
			return evalVal{kind: evalNum, num: 6}, true
		case "#N/A":
			return evalVal{kind: evalNum, num: 7}, true
		default:
			return evalVal{kind: evalNum, num: 8}, true
		}

	case "TYPE":
		if len(args) != 1 || !args[0].ok {
			return evalVal{}, false
		}
		if args[0].isRange || args[0].val.kind == evalArr {
			return evalVal{kind: evalNum, num: 64}, true
		}
		v := args[0].val
		switch v.kind {
		case evalNum, evalBlank:
			if v.isBool {
				return evalVal{kind: evalNum, num: 4}, true
			}
			return evalVal{kind: evalNum, num: 1}, true
		case evalStr:
			return evalVal{kind: evalNum, num: 2}, true
		case evalErr:
			return evalVal{kind: evalNum, num: 16}, true
		}
		return evalVal{kind: evalNum, num: 1}, true

	case "FILTER", "SORT", "SORTBY", "UNIQUE", "SEQUENCE":
		return p.evalDynamicArrayFunc(fn, args)

	case "AREAS":
		if len(args) != 1 || !args[0].ok {
			return evalVal{}, false
		}
		if !args[0].isRange {
			if args[0].val.kind == evalErr {
				return args[0].val, true
			}
			return errVal("#VALUE!"), true
		}
		return evalVal{kind: evalNum, num: float64(len(args[0].allAreas()))}, true

	case "SHEET":
		if len(args) == 0 {
			return evalVal{kind: evalNum, num: float64(p.sheetIdx + 1)}, true
		}
		if len(args) != 1 || !args[0].ok {
			return evalVal{}, false
		}
		if args[0].isRange {
			ars := args[0].allAreas()
			if len(ars) == 0 {
				return errVal("#N/A"), true
			}
			return evalVal{kind: evalNum, num: float64(ars[0].sheetIdx + 1)}, true
		}
		if args[0].val.kind == evalErr {
			return args[0].val, true
		}
		if args[0].val.kind == evalStr {
			if si, ok := p.ctx.sheetByLC[strings.ToLower(strings.TrimSpace(args[0].val.str))]; ok {
				return evalVal{kind: evalNum, num: float64(si + 1)}, true
			}
			return errVal("#N/A"), true
		}
		return errVal("#VALUE!"), true

	case "SHEETS":
		if len(args) == 0 {
			return evalVal{kind: evalNum, num: float64(len(p.ctx.wb.Sheets))}, true
		}
		if len(args) != 1 || !args[0].ok {
			return evalVal{}, false
		}
		if !args[0].isRange {
			if args[0].val.kind == evalErr {
				return args[0].val, true
			}
			return errVal("#VALUE!"), true
		}
		seen := make(map[int]bool)
		for _, ar := range args[0].allAreas() {
			seen[ar.sheetIdx] = true
		}
		return evalVal{kind: evalNum, num: float64(len(seen))}, true

	case "SINGLE":
		if len(args) != 1 || !args[0].ok {
			return evalVal{}, false
		}
		return p.implicitIntersectArg(args[0]), true

	case "TRIMRANGE":
		if len(args) < 1 || len(args) > 3 || !args[0].ok {
			return evalVal{}, false
		}
		tRows, tCols := 3, 3
		if len(args) >= 2 && args[1].val.kind != evalBlank {
			if args[1].isRange {
				return errVal("#VALUE!"), true
			}
			v, e := args[1].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			tRows = int(math.Trunc(v))
		}
		if len(args) >= 3 && args[2].val.kind != evalBlank {
			if args[2].isRange {
				return errVal("#VALUE!"), true
			}
			v, e := args[2].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			tCols = int(math.Trunc(v))
		}
		if tRows < 0 || tRows > 3 || tCols < 0 || tCols > 3 {
			return errVal("#VALUE!"), true
		}
		if args[0].isRange {
			ars := args[0].allAreas()
			if len(ars) != 1 {
				return errVal("#VALUE!"), true
			}
			res := p.trimAndClampArea(ars[0], tRows, tCols)
			return p.materializeArg(res)
		}
		if args[0].val.kind == evalErr {
			return args[0].val, true
		}
		return args[0].val, true
	}

	for _, arg := range args {
		if !arg.ok {
			return evalVal{}, false
		}
		if !arg.isRange && arg.val.kind == evalErr {
			return arg.val, true
		}
	}

	switch fn {
	case "SUM", "AVERAGE", "AVG", "MIN", "MAX", "COUNT", "COUNTA", "COUNTBLANK", "PRODUCT":
		var sum float64
		prod := 1.0
		var countNum, countNonEmpty, countBlank int
		minVal := math.Inf(1)
		maxVal := math.Inf(-1)

		visitVal := func(v evalVal, fromRange bool) (string, bool) {
			if v.kind == evalErr {
				return v.str, true
			}
			switch v.kind {
			case evalBlank:
				countBlank++
			case evalNum:
				if !v.isBool || !fromRange {
					sum += v.num
					prod *= v.num
					countNum++
					if v.num < minVal {
						minVal = v.num
					}
					if v.num > maxVal {
						maxVal = v.num
					}
				}
				countNonEmpty++
			case evalStr:
				if strings.TrimSpace(v.str) == "" {
					countBlank++
				} else {
					countNonEmpty++
					if !fromRange {
						n, e := v.asMathFloat()
						if e != "" {
							return e, true
						}
						sum += n
						prod *= n
						countNum++
						if n < minVal {
							minVal = n
						}
						if n > maxVal {
							maxVal = n
						}
					}
				}
			}
			return "", false
		}

		ignoreCellErr := fn == "COUNT" || fn == "COUNTA" || fn == "COUNTBLANK"
		for _, arg := range args {
			if !arg.isRange {
				if arg.val.kind == evalArr && arg.val.arr != nil {
					for _, v := range arg.val.arr.data {
						if eCode, hasErr := visitVal(v, true); hasErr && !ignoreCellErr {
							return errVal(eCode), true
						}
					}
					continue
				}
				if eCode, hasErr := visitVal(arg.val, false); hasErr && !ignoreCellErr {
					return errVal(eCode), true
				}
				continue
			}
			for _, ar := range arg.allAreas() {
				var errCode string
				visited, sparseOK := p.ctx.forEachPopulatedCell(ar.sheetIdx, ar.r1, ar.c1, ar.r2, ar.c2, p.depth, func(_, _ int, v evalVal) bool {
					if eCode, hasErr := visitVal(v, true); hasErr && !ignoreCellErr {
						errCode = eCode
						return false
					}
					return true
				})
				if errCode != "" {
					return errVal(errCode), true
				}
				if sparseOK {
					totalCells := (ar.r2 - ar.r1 + 1) * (ar.c2 - ar.c1 + 1)
					if totalCells > visited {
						countBlank += totalCells - visited
					}
					continue
				}
				for r := ar.r1; r <= ar.r2; r++ {
					for c := ar.c1; c <= ar.c2; c++ {
						v, ok := p.ctx.resolveCell(ar.sheetIdx, r, c, p.depth)
						if !ok {
							v = evalVal{kind: evalBlank}
						}
						if eCode, hasErr := visitVal(v, true); hasErr && !ignoreCellErr {
							return errVal(eCode), true
						}
					}
				}
			}
		}

		switch fn {
		case "SUM":
			return evalVal{kind: evalNum, num: sum}, true
		case "PRODUCT":
			if countNum == 0 {
				return evalVal{kind: evalNum, num: 0}, true
			}
			return evalVal{kind: evalNum, num: prod}, true
		case "AVERAGE", "AVG":
			if countNum == 0 {
				return errVal("#DIV/0!"), true
			}
			return evalVal{kind: evalNum, num: sum / float64(countNum)}, true
		case "MIN":
			if countNum == 0 {
				return evalVal{kind: evalNum, num: 0}, true
			}
			return evalVal{kind: evalNum, num: minVal}, true
		case "MAX":
			if countNum == 0 {
				return evalVal{kind: evalNum, num: 0}, true
			}
			return evalVal{kind: evalNum, num: maxVal}, true
		case "COUNT":
			return evalVal{kind: evalNum, num: float64(countNum)}, true
		case "COUNTA":
			return evalVal{kind: evalNum, num: float64(countNonEmpty)}, true
		case "COUNTBLANK":
			return evalVal{kind: evalNum, num: float64(countBlank)}, true
		}

	case "SUBTOTAL":
		return p.evalSubtotal(args)

	case "SUMPRODUCT":
		return p.evalSumProduct(args)

	case "SUMIF", "COUNTIF", "AVERAGEIF":
		if len(args) < 2 || len(args) > 3 || !args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		if fn == "COUNTIF" && len(args) != 2 {
			return evalVal{}, false
		}
		if len(args) == 3 && !args[2].isRange {
			return evalVal{}, false
		}
		critRange := args[0]
		sumRange := critRange
		if len(args) == 3 {
			sumRange = args[2]
		}
		cm := compileCriteria(args[1].val)
		var sum float64
		var count, numCount int
		canSparse := !cm.matchesBlank || fn == "COUNTIF" || len(args) == 2
		sparseUsed := false
		if canSparse {
			visited, sparseOK := p.ctx.forEachPopulatedCell(critRange.sheetIdx, critRange.r1, critRange.c1, critRange.r2, critRange.c2, p.depth, func(rr, cc int, cv evalVal) bool {
				if !cm.match(cv) {
					return true
				}
				count++
				if fn == "SUMIF" || fn == "AVERAGEIF" {
					sv := cv
					if len(args) == 3 {
						var sok bool
						sv, sok = p.ctx.resolveCell(sumRange.sheetIdx, sumRange.r1+(rr-critRange.r1), sumRange.c1+(cc-critRange.c1), p.depth)
						if !sok {
							sv = evalVal{kind: evalBlank}
						}
					}
					if sv.kind == evalNum && !sv.isBool {
						sum += sv.num
						numCount++
					}
				}
				return true
			})
			if sparseOK {
				sparseUsed = true
				if cm.matchesBlank && fn == "COUNTIF" {
					totalCells := (critRange.r2 - critRange.r1 + 1) * (critRange.c2 - critRange.c1 + 1)
					if totalCells > visited {
						count += totalCells - visited
					}
				}
			}
		}
		if !sparseUsed {
			for dr := 0; dr <= critRange.r2-critRange.r1; dr++ {
				for dc := 0; dc <= critRange.c2-critRange.c1; dc++ {
					cv, ok := p.ctx.resolveCell(critRange.sheetIdx, critRange.r1+dr, critRange.c1+dc, p.depth)
					if !ok {
						cv = evalVal{kind: evalBlank}
					}
					if !cm.match(cv) {
						continue
					}
					count++
					if fn == "SUMIF" || fn == "AVERAGEIF" {
						sv := cv
						if len(args) == 3 {
							var sok bool
							sv, sok = p.ctx.resolveCell(sumRange.sheetIdx, sumRange.r1+dr, sumRange.c1+dc, p.depth)
							if !sok {
								sv = evalVal{kind: evalBlank}
							}
						}
						if sv.kind == evalNum && !sv.isBool {
							sum += sv.num
							numCount++
						}
					}
				}
			}
		}
		if fn == "COUNTIF" {
			return evalVal{kind: evalNum, num: float64(count)}, true
		}
		if fn == "AVERAGEIF" {
			if numCount == 0 {
				return errVal("#DIV/0!"), true
			}
			return evalVal{kind: evalNum, num: sum / float64(numCount)}, true
		}
		return evalVal{kind: evalNum, num: sum}, true

	case "COUNTIFS":
		if len(args) < 2 || len(args)%2 != 0 {
			return evalVal{}, false
		}
		base := args[0]
		cms := make([]compiledCriteria, len(args)/2)
		for i := 0; i < len(args); i += 2 {
			if !args[i].isRange || args[i+1].isRange || !sameRangeShape(base, args[i]) {
				return errVal("#VALUE!"), true
			}
			cms[i/2] = compileCriteria(args[i+1].val)
		}
		var count int
		for dr := 0; dr <= base.r2-base.r1; dr++ {
			for dc := 0; dc <= base.c2-base.c1; dc++ {
				matched := true
				for i := 0; i < len(args); i += 2 {
					rng := args[i]
					cv, ok := p.ctx.resolveCell(rng.sheetIdx, rng.r1+dr, rng.c1+dc, p.depth)
					if !ok {
						cv = evalVal{kind: evalBlank}
					}
					if !cms[i/2].match(cv) {
						matched = false
						break
					}
				}
				if matched {
					count++
				}
			}
		}
		return evalVal{kind: evalNum, num: float64(count)}, true

	case "SUMIFS", "AVERAGEIFS", "MAXIFS", "MINIFS":
		if len(args) < 3 || (len(args)-1)%2 != 0 || !args[0].isRange {
			return evalVal{}, false
		}
		target := args[0]
		cms := make([]compiledCriteria, (len(args)-1)/2)
		for i := 1; i < len(args); i += 2 {
			if !args[i].isRange || args[i+1].isRange || !sameRangeShape(target, args[i]) {
				return errVal("#VALUE!"), true
			}
			cms[(i-1)/2] = compileCriteria(args[i+1].val)
		}
		var sum float64
		var count int
		maxVal := math.Inf(-1)
		minVal := math.Inf(1)
		for dr := 0; dr <= target.r2-target.r1; dr++ {
			for dc := 0; dc <= target.c2-target.c1; dc++ {
				matched := true
				for i := 1; i < len(args); i += 2 {
					rng := args[i]
					cv, ok := p.ctx.resolveCell(rng.sheetIdx, rng.r1+dr, rng.c1+dc, p.depth)
					if !ok {
						cv = evalVal{kind: evalBlank}
					}
					if !cms[(i-1)/2].match(cv) {
						matched = false
						break
					}
				}
				if !matched {
					continue
				}
				sv, ok := p.ctx.resolveCell(target.sheetIdx, target.r1+dr, target.c1+dc, p.depth)
				if ok && sv.kind == evalNum && !sv.isBool {
					sum += sv.num
					count++
					if sv.num > maxVal {
						maxVal = sv.num
					}
					if sv.num < minVal {
						minVal = sv.num
					}
				}
			}
		}
		switch fn {
		case "SUMIFS":
			return evalVal{kind: evalNum, num: sum}, true
		case "AVERAGEIFS":
			if count == 0 {
				return errVal("#DIV/0!"), true
			}
			return evalVal{kind: evalNum, num: sum / float64(count)}, true
		case "MAXIFS":
			if count == 0 {
				return evalVal{kind: evalNum, num: 0}, true
			}
			return evalVal{kind: evalNum, num: maxVal}, true
		case "MINIFS":
			if count == 0 {
				return evalVal{kind: evalNum, num: 0}, true
			}
			return evalVal{kind: evalNum, num: minVal}, true
		}

	case "VLOOKUP", "HLOOKUP", "XLOOKUP", "XMATCH", "LOOKUP", "INDEX", "MATCH", "ROWS", "COLUMNS", "ADDRESS", "INDIRECT", "OFFSET":
		return p.evalLookupRef(fn, args)

	case "ISNUMBER":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalNum && !args[0].val.isBool {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ISBLANK":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalBlank {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ISTEXT":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalStr {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ISNONTEXT":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind != evalStr {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ISLOGICAL":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalNum && args[0].val.isBool {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "N":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		v := args[0].val
		if v.kind == evalNum {
			return evalVal{kind: evalNum, num: v.num}, true
		}
		return evalVal{kind: evalNum, num: 0}, true

	case "T":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalStr {
			return args[0].val, true
		}
		return evalVal{kind: evalStr, str: ""}, true

	case "NOT":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		if n == 0 {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "AND", "OR", "XOR":
		if len(args) == 0 {
			return evalVal{}, false
		}
		saw := false
		res := fn == "AND"
		trueCount := 0
		visitLogic := func(v evalVal, fromRange bool) (string, bool) {
			if fromRange && v.kind != evalNum {
				return "", true
			}
			if v.kind == evalBlank {
				return "", true
			}
			n, e := v.asMathFloat()
			if e != "" {
				return e, false
			}
			saw = true
			if n != 0 {
				trueCount++
			}
			if fn == "AND" && n == 0 {
				res = false
			} else if fn == "OR" && n != 0 {
				res = true
			}
			return "", true
		}
		for _, arg := range args {
			if !arg.isRange {
				if arg.val.kind == evalArr && arg.val.arr != nil {
					for _, v := range arg.val.arr.data {
						if e, okL := visitLogic(v, true); !okL {
							return errVal(e), true
						}
					}
					continue
				}
				if e, ok := visitLogic(arg.val, false); !ok {
					return errVal(e), true
				}
				continue
			}
			for r := arg.r1; r <= arg.r2; r++ {
				for c := arg.c1; c <= arg.c2; c++ {
					v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth)
					if ok {
						if e, okL := visitLogic(v, true); !okL {
							return errVal(e), true
						}
					}
				}
			}
		}
		if !saw {
			return errVal("#VALUE!"), true
		}
		if fn == "XOR" {
			res = trueCount%2 == 1
		}
		if res {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ABS", "INT", "SQRT", "SIGN", "MOD", "POWER", "ROUND", "ROUNDUP", "ROUNDDOWN", "TRUNC",
		"CEILING", "FLOOR", "MROUND", "LN", "LOG", "LOG10", "EXP", "PI", "MEDIAN", "LARGE", "SMALL",
		"PERCENTILE", "PERCENTILE.INC", "PERCENTILE.EXC", "QUARTILE", "QUARTILE.INC", "QUARTILE.EXC",
		"MODE", "MODE.SNGL":
		return p.evalMathStats(fn, args)

	case "LEN", "TRIM", "UPPER", "LOWER", "PROPER", "LEFT", "RIGHT", "MID", "FIND", "SEARCH",
		"SUBSTITUTE", "REPLACE", "CONCAT", "CONCATENATE", "TEXTJOIN", "EXACT", "REPT", "VALUE", "TEXT",
		"TEXTBEFORE", "TEXTAFTER", "TEXTSPLIT":
		return p.evalText(fn, args)

	case "DATE", "YEAR", "MONTH", "DAY", "WEEKDAY", "EDATE", "EOMONTH",
		"DATEVALUE", "TIMEVALUE", "NETWORKDAYS", "WORKDAY", "YEARFRAC":
		return p.evalDateFunc(fn, args)
	}
	return p.evalDateFunc(fn, args)
}

func (p *formulaParser) evalSubtotal(args []funcArgItem) (evalVal, bool) {
	if len(args) < 2 || args[0].isRange {
		return evalVal{}, false
	}
	codeF, eCode := args[0].val.asMathFloat()
	if eCode != "" {
		return errVal(eCode), true
	}
	code := int(math.Trunc(codeF))
	skipHidden := code >= 101 && code <= 111
	base := code
	if skipHidden {
		base = code - 100
	}
	if base < 1 || base > 11 {
		return errVal("#VALUE!"), true
	}

	var nums []float64
	var countNonEmpty int
	var sum float64
	prod := 1.0
	minVal := math.Inf(1)
	maxVal := math.Inf(-1)

	for _, arg := range args[1:] {
		if !arg.isRange {
			if arg.val.kind != evalBlank {
				countNonEmpty++
				if arg.val.kind == evalNum {
					nums = append(nums, arg.val.num)
					sum += arg.val.num
					prod *= arg.val.num
					if arg.val.num < minVal {
						minVal = arg.val.num
					}
					if arg.val.num > maxVal {
						maxVal = arg.val.num
					}
				}
			}
			continue
		}
		for _, ar := range arg.allAreas() {
			var hiddenMap map[int]bool
			if skipHidden && ar.sheetIdx >= 0 && ar.sheetIdx < len(p.ctx.wb.Sheets) {
				hiddenMap = p.ctx.wb.Sheets[ar.sheetIdx].HiddenRows
			}
			for r := ar.r1; r <= ar.r2; r++ {
				if hiddenMap != nil && hiddenMap[r] {
					continue
				}
				for c := ar.c1; c <= ar.c2; c++ {
					v, ok := p.ctx.resolveCell(ar.sheetIdx, r, c, p.depth)
					if !ok || v.kind == evalBlank {
						continue
					}
					if v.kind == evalErr {
						return v, true
					}
					if v.kind == evalStr && strings.TrimSpace(v.str) == "" {
						continue
					}
					countNonEmpty++
					if v.kind == evalNum && !v.isBool {
						nums = append(nums, v.num)
						sum += v.num
						prod *= v.num
						if v.num < minVal {
							minVal = v.num
						}
						if v.num > maxVal {
							maxVal = v.num
						}
					}
				}
			}
		}
	}

	switch base {
	case 1:
		if len(nums) == 0 {
			return errVal("#DIV/0!"), true
		}
		return evalVal{kind: evalNum, num: sum / float64(len(nums))}, true
	case 2:
		return evalVal{kind: evalNum, num: float64(len(nums))}, true
	case 3:
		return evalVal{kind: evalNum, num: float64(countNonEmpty)}, true
	case 4:
		if len(nums) == 0 {
			return evalVal{kind: evalNum, num: 0}, true
		}
		return evalVal{kind: evalNum, num: maxVal}, true
	case 5:
		if len(nums) == 0 {
			return evalVal{kind: evalNum, num: 0}, true
		}
		return evalVal{kind: evalNum, num: minVal}, true
	case 6:
		if len(nums) == 0 {
			return evalVal{kind: evalNum, num: 0}, true
		}
		return evalVal{kind: evalNum, num: prod}, true
	case 7, 8, 10, 11:
		if len(nums) == 0 || (len(nums) < 2 && (base == 7 || base == 10)) {
			return errVal("#DIV/0!"), true
		}
		mean := sum / float64(len(nums))
		var ss float64
		for _, n := range nums {
			d := n - mean
			ss += d * d
		}
		denom := float64(len(nums))
		if base == 7 || base == 10 {
			denom = float64(len(nums) - 1)
		}
		variance := ss / denom
		if base == 7 || base == 8 {
			return evalVal{kind: evalNum, num: math.Sqrt(variance)}, true
		}
		return evalVal{kind: evalNum, num: variance}, true
	case 9:
		return evalVal{kind: evalNum, num: sum}, true
	}
	return evalVal{}, false
}

func (p *formulaParser) evalSumProduct(args []funcArgItem) (evalVal, bool) {
	if len(args) == 0 {
		return evalVal{}, false
	}
	rows, cols := 1, 1
	hasGrid := false
	for _, a := range args {
		var rCnt, cCnt int
		var isGrid bool
		if a.isRange {
			rCnt, cCnt, isGrid = a.r2-a.r1+1, a.c2-a.c1+1, true
		} else if a.val.kind == evalArr && a.val.arr != nil {
			rCnt, cCnt, isGrid = a.val.arr.rows, a.val.arr.cols, true
		}
		if isGrid {
			if !hasGrid {
				rows, cols = rCnt, cCnt
				hasGrid = true
			} else if rows != rCnt || cols != cCnt {
				return errVal("#VALUE!"), true
			}
		}
	}
	var total float64
	for dr := 0; dr < rows; dr++ {
		for dc := 0; dc < cols; dc++ {
			prod := 1.0
			for _, a := range args {
				var v evalVal
				fromArr := false
				if a.isRange {
					var ok bool
					v, ok = p.ctx.resolveCell(a.sheetIdx, a.r1+dr, a.c1+dc, p.depth)
					if !ok {
						v = evalVal{kind: evalBlank}
					}
					fromArr = true
				} else if a.val.kind == evalArr && a.val.arr != nil {
					v = a.val.arr.data[dr*cols+dc]
					fromArr = true
				} else {
					v = a.val
				}
				if v.kind == evalErr {
					return v, true
				}
				if v.kind == evalNum && (!v.isBool || !fromArr) {
					prod *= v.num
				} else {
					prod = 0
				}
			}
			total += prod
		}
	}
	return evalVal{kind: evalNum, num: total}, true
}

func (p *formulaParser) evalLookupRef(fn string, args []funcArgItem) (evalVal, bool) {
	switch fn {
	case "ROWS":
		if len(args) != 1 {
			return evalVal{}, false
		}
		if args[0].isRange {
			ars := args[0].allAreas()
			if len(ars) != 1 {
				return errVal("#VALUE!"), true
			}
			return evalVal{kind: evalNum, num: float64(ars[0].r2 - ars[0].r1 + 1)}, true
		}
		if args[0].val.kind == evalArr && args[0].val.arr != nil {
			return evalVal{kind: evalNum, num: float64(args[0].val.arr.rows)}, true
		}
		return evalVal{kind: evalNum, num: 1}, true

	case "COLUMNS":
		if len(args) != 1 {
			return evalVal{}, false
		}
		if args[0].isRange {
			ars := args[0].allAreas()
			if len(ars) != 1 {
				return errVal("#VALUE!"), true
			}
			return evalVal{kind: evalNum, num: float64(ars[0].c2 - ars[0].c1 + 1)}, true
		}
		if args[0].val.kind == evalArr && args[0].val.arr != nil {
			return evalVal{kind: evalNum, num: float64(args[0].val.arr.cols)}, true
		}
		return evalVal{kind: evalNum, num: 1}, true

	case "INDEX":
		if len(args) < 2 || len(args) > 4 || args[1].isRange {
			return evalVal{}, false
		}
		targetArg := args[0]
		if len(args) == 4 && args[3].val.kind != evalBlank {
			if args[3].isRange {
				return evalVal{}, false
			}
			an, ea := args[3].val.asMathFloat()
			if ea != "" {
				return errVal(ea), true
			}
			areaIdx := int(math.Trunc(an))
			ars := targetArg.allAreas()
			if len(ars) == 0 {
				if areaIdx != 1 {
					return errVal("#REF!"), true
				}
			} else {
				if areaIdx < 1 || areaIdx > len(ars) {
					return errVal("#REF!"), true
				}
				targetArg = makeRangeArg(ars[areaIdx-1])
			}
		}
		nRows, nCols, data, eArr := p.argAsArray(targetArg)
		if eArr != "" {
			return errVal(eArr), true
		}
		rowN, e1 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rIdx := int(math.Trunc(rowN))
		cIdx := 1
		cExplicit := len(args) >= 3
		if cExplicit {
			if args[2].isRange {
				return evalVal{}, false
			}
			colN, e2 := args[2].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			cIdx = int(math.Trunc(colN))
		}
		if !cExplicit && nRows == 1 && nCols > 1 {
			cIdx = rIdx
			rIdx = 1
		}
		if rIdx < 0 || cIdx < 0 || (!cExplicit && rIdx == 0) {
			return errVal("#VALUE!"), true
		}
		if rIdx > nRows || cIdx > nCols {
			return errVal("#REF!"), true
		}
		if rIdx == 0 && cIdx == 0 {
			return arrVal(nRows, nCols, data), true
		}
		if rIdx == 0 {
			colSlice := make([]evalVal, nRows)
			for r := 0; r < nRows; r++ {
				colSlice[r] = data[r*nCols+(cIdx-1)]
			}
			if nRows == 1 {
				return colSlice[0], true
			}
			return arrVal(nRows, 1, colSlice), true
		}
		if cIdx == 0 {
			start := (rIdx - 1) * nCols
			rowSlice := append([]evalVal(nil), data[start:start+nCols]...)
			if nCols == 1 {
				return rowSlice[0], true
			}
			return arrVal(1, nCols, rowSlice), true
		}
		return data[(rIdx-1)*nCols+(cIdx-1)], true

	case "MATCH":
		if len(args) < 2 || len(args) > 3 || args[0].isRange {
			return evalVal{}, false
		}
		nRows, nCols, isRng, getGrid, okGrid := p.lookupArgGrid(args[1])
		if !okGrid {
			return evalVal{}, false
		}
		matchType := 1
		if len(args) == 3 {
			if args[2].isRange {
				return evalVal{}, false
			}
			mt, e := args[2].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			matchType = int(math.Trunc(mt))
		}
		if nRows > 1 && nCols > 1 {
			return errVal("#N/A"), true
		}
		length := nRows
		byRow := nCols > 1
		if byRow {
			length = nCols
		}
		idx := -1
		usedFast := false
		if matchType == 0 && isRng {
			rng := args[1]
			idx, usedFast = p.ctx.exactLookupMatch(rng.sheetIdx, rng.r1, rng.c1, rng.r2, rng.c2, byRow, length, args[0].val, true, p.depth)
		}
		if !usedFast {
			idx = findLookupMatch(args[0].val, length, func(i int) evalVal {
				if byRow {
					return getGrid(0, i)
				}
				return getGrid(i, 0)
			}, matchType, true)
		}
		if idx < 0 {
			return errVal("#N/A"), true
		}
		return evalVal{kind: evalNum, num: float64(idx + 1)}, true

	case "VLOOKUP", "HLOOKUP":
		if len(args) < 3 || len(args) > 4 || args[0].isRange || args[2].isRange {
			return evalVal{}, false
		}
		key := args[0].val
		tbl := args[1]
		nRows, nCols, isRng, getGrid, okGrid := p.lookupArgGrid(tbl)
		if !okGrid {
			return evalVal{}, false
		}
		idxN, e1 := args[2].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		offset := int(math.Trunc(idxN))
		if offset < 1 {
			return errVal("#VALUE!"), true
		}
		approx := true
		if len(args) == 4 {
			if args[3].isRange {
				return evalVal{}, false
			}
			b, e2 := args[3].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			approx = b != 0
		}
		if fn == "VLOOKUP" {
			if offset > nCols {
				return errVal("#REF!"), true
			}
			matchType := 0
			if approx {
				matchType = 1
			}
			idx := -1
			usedFast := false
			if matchType == 0 && isRng {
				idx, usedFast = p.ctx.exactLookupMatch(tbl.sheetIdx, tbl.r1, tbl.c1, tbl.r2, tbl.c1, false, nRows, key, true, p.depth)
			}
			if !usedFast {
				idx = findLookupMatch(key, nRows, func(i int) evalVal { return getGrid(i, 0) }, matchType, true)
			}
			if idx < 0 {
				return errVal("#N/A"), true
			}
			return getGrid(idx, offset-1), true
		}
		if offset > nRows {
			return errVal("#REF!"), true
		}
		matchType := 0
		if approx {
			matchType = 1
		}
		idx := -1
		usedFast := false
		if matchType == 0 && isRng {
			idx, usedFast = p.ctx.exactLookupMatch(tbl.sheetIdx, tbl.r1, tbl.c1, tbl.r1, tbl.c2, true, nCols, key, true, p.depth)
		}
		if !usedFast {
			idx = findLookupMatch(key, nCols, func(i int) evalVal { return getGrid(0, i) }, matchType, true)
		}
		if idx < 0 {
			return errVal("#N/A"), true
		}
		return getGrid(offset-1, idx), true

	case "XLOOKUP":
		if len(args) < 3 || len(args) > 6 || args[0].isRange {
			return evalVal{}, false
		}
		key := args[0].val
		lRows, lCols, lIsRng, getL, okL := p.lookupArgGrid(args[1])
		rRows, rCols, _, getR, okR := p.lookupArgGrid(args[2])
		if !okL || !okR {
			return evalVal{}, false
		}
		if lRows > 1 && lCols > 1 {
			return errVal("#VALUE!"), true
		}
		length := lRows
		if lCols > 1 {
			length = lCols
			if rCols != length {
				return errVal("#VALUE!"), true
			}
		} else if rRows != length {
			return errVal("#VALUE!"), true
		}
		matchMode := 0
		if len(args) >= 5 && args[4].val.kind != evalBlank {
			m, e := args[4].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			matchMode = int(math.Trunc(m))
		}
		searchMode := 1
		if len(args) >= 6 && args[5].val.kind != evalBlank {
			sm, e := args[5].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			searchMode = int(math.Trunc(sm))
		}
		idx := -1
		usedFast := false
		if matchMode == 0 && searchMode >= 0 && lIsRng {
			lRng := args[1]
			idx, usedFast = p.ctx.exactLookupMatch(lRng.sheetIdx, lRng.r1, lRng.c1, lRng.r2, lRng.c2, lCols > 1, length, key, false, p.depth)
		}
		if !usedFast {
			idx = findXLookupMatch(key, length, func(i int) evalVal {
				if lCols > 1 {
					return getL(0, i)
				}
				return getL(i, 0)
			}, matchMode, searchMode)
		}
		if idx < 0 {
			if len(args) >= 4 && args[3].val.kind != evalBlank {
				return args[3].val, true
			}
			return errVal("#N/A"), true
		}
		if lCols > 1 {
			return getR(0, idx), true
		}
		return getR(idx, 0), true

	case "XMATCH":
		if len(args) < 2 || len(args) > 4 || args[0].isRange {
			return evalVal{}, false
		}
		nRows, nCols, _, getGrid, okGrid := p.lookupArgGrid(args[1])
		if !okGrid {
			return evalVal{}, false
		}
		if nRows > 1 && nCols > 1 {
			return errVal("#VALUE!"), true
		}
		matchMode := 0
		if len(args) >= 3 && args[2].val.kind != evalBlank {
			m, e := args[2].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			matchMode = int(math.Trunc(m))
		}
		searchMode := 1
		if len(args) >= 4 && args[3].val.kind != evalBlank {
			sm, e := args[3].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			searchMode = int(math.Trunc(sm))
		}
		length := nRows
		byRow := nCols > 1
		if byRow {
			length = nCols
		}
		idx := findXLookupMatch(args[0].val, length, func(i int) evalVal {
			if byRow {
				return getGrid(0, i)
			}
			return getGrid(i, 0)
		}, matchMode, searchMode)
		if idx < 0 {
			return errVal("#N/A"), true
		}
		return evalVal{kind: evalNum, num: float64(idx + 1)}, true

	case "LOOKUP":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || !args[1].isRange {
			return evalVal{}, false
		}
		key := args[0].val
		lRng := args[1]
		lRows := lRng.r2 - lRng.r1 + 1
		lCols := lRng.c2 - lRng.c1 + 1
		byRow := lCols > lRows
		if len(args) == 2 {
			// Array form: search first col/row, return corresponding item from last col/row
			length := lRows
			if byRow {
				length = lCols
			}
			getLookup := func(i int) evalVal {
				rr, cc := lRng.r1+i, lRng.c1
				if byRow {
					rr, cc = lRng.r1, lRng.c1+i
				}
				v, ok := p.ctx.resolveCell(lRng.sheetIdx, rr, cc, p.depth)
				if !ok {
					return evalVal{kind: evalBlank}
				}
				return v
			}
			idx := findLookupMatch(key, length, getLookup, 1, false)
			if idx < 0 {
				return errVal("#N/A"), true
			}
			rr, cc := lRng.r1+idx, lRng.c2
			if byRow {
				rr, cc = lRng.r2, lRng.c1+idx
			}
			res, ok := p.ctx.resolveCell(lRng.sheetIdx, rr, cc, p.depth)
			if !ok {
				return evalVal{kind: evalBlank}, true
			}
			return res, true
		}
		if !args[2].isRange {
			return evalVal{}, false
		}
		rRng := args[2]
		lLen := lRows
		lByRow := lCols > 1
		if lByRow {
			lLen = lCols
		}
		rByRow := (rRng.c2 - rRng.c1) > (rRng.r2 - rRng.r1)
		rLen := rRng.r2 - rRng.r1 + 1
		if rByRow {
			rLen = rRng.c2 - rRng.c1 + 1
		}
		getLookup := func(i int) evalVal {
			rr, cc := lRng.r1+i, lRng.c1
			if lByRow {
				rr, cc = lRng.r1, lRng.c1+i
			}
			v, ok := p.ctx.resolveCell(lRng.sheetIdx, rr, cc, p.depth)
			if !ok {
				return evalVal{kind: evalBlank}
			}
			return v
		}
		idx := findLookupMatch(key, lLen, getLookup, 1, false)
		if idx < 0 || idx >= rLen {
			return errVal("#N/A"), true
		}
		rr, cc := rRng.r1+idx, rRng.c1
		if rByRow {
			rr, cc = rRng.r1, rRng.c1+idx
		}
		res, ok := p.ctx.resolveCell(rRng.sheetIdx, rr, cc, p.depth)
		if !ok {
			return evalVal{kind: evalBlank}, true
		}
		return res, true

	case "ADDRESS":
		if len(args) < 2 || len(args) > 5 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		rf, e1 := args[0].val.asMathFloat()
		cf, e2 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		if e2 != "" {
			return errVal(e2), true
		}
		rowNum := int(math.Trunc(rf))
		colNum := int(math.Trunc(cf))
		if rowNum < 1 || rowNum > MaxRows || colNum < 1 || colNum > MaxCols {
			return errVal("#VALUE!"), true
		}
		absNum := 1
		if len(args) >= 3 && args[2].val.kind != evalBlank {
			if args[2].isRange {
				return evalVal{}, false
			}
			af, e3 := args[2].val.asMathFloat()
			if e3 != "" {
				return errVal(e3), true
			}
			absNum = int(math.Trunc(af))
			if absNum < 1 || absNum > 4 {
				return errVal("#VALUE!"), true
			}
		}
		a1Style := true
		if len(args) >= 4 && args[3].val.kind != evalBlank {
			if args[3].isRange {
				return evalVal{}, false
			}
			bf, e4 := args[3].val.asMathFloat()
			if e4 != "" {
				return errVal(e4), true
			}
			a1Style = bf != 0
		}
		var cellStr string
		if a1Style {
			colStr := ColToLetters(colNum - 1)
			rowStr := strconv.Itoa(rowNum)
			switch absNum {
			case 1:
				cellStr = "$" + colStr + "$" + rowStr
			case 2:
				cellStr = colStr + "$" + rowStr
			case 3:
				cellStr = "$" + colStr + rowStr
			case 4:
				cellStr = colStr + rowStr
			}
		} else {
			switch absNum {
			case 1:
				cellStr = "R" + strconv.Itoa(rowNum) + "C" + strconv.Itoa(colNum)
			case 2:
				cellStr = "R" + strconv.Itoa(rowNum) + "C[" + strconv.Itoa(colNum) + "]"
			case 3:
				cellStr = "R[" + strconv.Itoa(rowNum) + "]C" + strconv.Itoa(colNum)
			case 4:
				cellStr = "R[" + strconv.Itoa(rowNum) + "]C[" + strconv.Itoa(colNum) + "]"
			}
		}
		if len(args) >= 5 && args[4].val.kind != evalBlank {
			if args[4].isRange {
				return evalVal{}, false
			}
			if args[4].val.kind == evalErr {
				return args[4].val, true
			}
			sh := args[4].val.asString()
			return evalVal{kind: evalStr, str: formatAddressSheetPrefix(sh) + cellStr}, true
		}
		return evalVal{kind: evalStr, str: cellStr}, true

	case "INDIRECT":
		if len(args) < 1 || len(args) > 2 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalErr {
			return args[0].val, true
		}
		if args[0].val.kind != evalStr {
			return errVal("#REF!"), true
		}
		a1 := true
		if len(args) == 2 && args[1].val.kind != evalBlank {
			if args[1].isRange {
				return evalVal{}, false
			}
			b, e2 := args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			a1 = b != 0
		}
		si, r1, c1, r2, c2, isRng, errCode := p.resolveIndirectTarget(args[0].val.str, a1)
		if errCode != "" {
			return errVal(errCode), true
		}
		if isRng && (r1 != r2 || c1 != c2) {
			return errVal("#VALUE!"), true
		}
		res, ok := p.ctx.resolveCell(si, r1, c1, p.depth)
		if !ok {
			return evalVal{kind: evalBlank}, true
		}
		return res, true
	case "OFFSET":
		rng, errCode, okOff := evalOffsetToRange(args)
		if !okOff {
			return evalVal{}, false
		}
		if errCode != "" {
			return errVal(errCode), true
		}
		return p.ctx.materializeRange(rng.sheetIdx, rng.r1, rng.c1, rng.r2, rng.c2, p.depth), true
	}
	return evalVal{}, false
}

func formatAddressSheetPrefix(sh string) string {
	if sh == "" {
		return "!"
	}
	if strings.EqualFold(sh, "TRUE") || strings.EqualFold(sh, "FALSE") {
		return sh + "!"
	}
	needsQuote := false
	if sh[0] >= '0' && sh[0] <= '9' {
		needsQuote = true
	}
	if _, _, isCell := ParseCellRef(sh); isCell {
		needsQuote = true
	}
	if !needsQuote {
		for _, r := range sh {
			if !(unicode.IsLetter(r) || (r >= '0' && r <= '9') || r == '_' || r == '.') {
				needsQuote = true
				break
			}
		}
	}
	if needsQuote {
		return "'" + strings.ReplaceAll(sh, "'", "''") + "'!"
	}
	return sh + "!"
}

func findLookupMatch(key evalVal, length int, get func(int) evalVal, matchType int, wildcardExact bool) int {
	if matchType == 0 {
		for i := 0; i < length; i++ {
			cand := get(i)
			if cand.kind == evalErr || cand.kind == evalBlank {
				continue
			}
			if key.kind == evalStr && cand.kind == evalStr && wildcardExact {
				if matchExcelWildcard(cand.str, key.str) {
					return i
				}
				continue
			}
			if evalTypeRank(key) != evalTypeRank(cand) {
				continue
			}
			if cmp, ok, _ := evalCompareValues(cand, key); ok && cmp == 0 {
				return i
			}
		}
		return -1
	}
	if matchType > 0 {
		best := -1
		for i := 0; i < length; i++ {
			cand := get(i)
			if cand.kind == evalErr || cand.kind == evalBlank || evalTypeRank(cand) != evalTypeRank(key) {
				continue
			}
			if cmp, ok, _ := evalCompareValues(cand, key); ok && cmp <= 0 {
				best = i
			} else if ok && cmp > 0 {
				break
			}
		}
		return best
	}
	best := -1
	for i := 0; i < length; i++ {
		cand := get(i)
		if cand.kind == evalErr || cand.kind == evalBlank || evalTypeRank(cand) != evalTypeRank(key) {
			continue
		}
		if cmp, ok, _ := evalCompareValues(cand, key); ok && cmp >= 0 {
			best = i
		} else if ok && cmp < 0 {
			break
		}
	}
	return best
}

func findXLookupMatch(key evalVal, length int, get func(int) evalVal, matchMode, searchMode int) int {
	start, end, step := 0, length, 1
	if searchMode < 0 {
		start, end, step = length-1, -1, -1
	}
	if matchMode == 2 {
		for i := start; i != end; i += step {
			cand := get(i)
			if cand.kind == evalStr && key.kind == evalStr && matchExcelWildcard(cand.str, key.str) {
				return i
			}
			if evalTypeRank(key) == evalTypeRank(cand) {
				if cmp, ok, _ := evalCompareValues(cand, key); ok && cmp == 0 {
					return i
				}
			}
		}
		return -1
	}
	bestIdx := -1
	var bestVal evalVal
	for i := start; i != end; i += step {
		cand := get(i)
		if cand.kind == evalErr || cand.kind == evalBlank || evalTypeRank(key) != evalTypeRank(cand) {
			continue
		}
		cmp, ok, _ := evalCompareValues(cand, key)
		if !ok {
			continue
		}
		if cmp == 0 {
			return i
		}
		if matchMode == -1 && cmp < 0 {
			if bestIdx == -1 {
				bestIdx, bestVal = i, cand
			} else if c2, ok2, _ := evalCompareValues(cand, bestVal); ok2 && c2 > 0 {
				bestIdx, bestVal = i, cand
			}
		} else if matchMode == 1 && cmp > 0 {
			if bestIdx == -1 {
				bestIdx, bestVal = i, cand
			} else if c2, ok2, _ := evalCompareValues(cand, bestVal); ok2 && c2 < 0 {
				bestIdx, bestVal = i, cand
			}
		}
	}
	return bestIdx
}

func (p *formulaParser) evalMathStats(fn string, args []funcArgItem) (evalVal, bool) {
	switch fn {
	case "PI":
		if len(args) != 0 {
			return evalVal{}, false
		}
		return evalVal{kind: evalNum, num: math.Pi}, true

	case "MEDIAN":
		nums, e := p.collectNumericArgs(args)
		if e != "" {
			return errVal(e), true
		}
		if len(nums) == 0 {
			return errVal("#NUM!"), true
		}
		sort.Float64s(nums)
		mid := len(nums) / 2
		if len(nums)%2 == 1 {
			return evalVal{kind: evalNum, num: nums[mid]}, true
		}
		return evalVal{kind: evalNum, num: (nums[mid-1] + nums[mid]) / 2.0}, true

	case "LARGE", "SMALL":
		if len(args) != 2 || args[1].isRange {
			return evalVal{}, false
		}
		nums, e := p.collectNumericArgs([]funcArgItem{args[0]})
		if e != "" {
			return errVal(e), true
		}
		kf, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		k := int(math.Trunc(kf))
		if k < 1 || k > len(nums) {
			return errVal("#NUM!"), true
		}
		sort.Float64s(nums)
		if fn == "SMALL" {
			return evalVal{kind: evalNum, num: nums[k-1]}, true
		}
		return evalVal{kind: evalNum, num: nums[len(nums)-k]}, true

	case "ABS", "INT", "SQRT", "SIGN", "LN", "LOG10", "EXP":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		switch fn {
		case "ABS":
			return evalVal{kind: evalNum, num: math.Abs(n)}, true
		case "INT":
			return evalVal{kind: evalNum, num: math.Floor(n)}, true
		case "SIGN":
			if n > 0 {
				return evalVal{kind: evalNum, num: 1}, true
			}
			if n < 0 {
				return evalVal{kind: evalNum, num: -1}, true
			}
			return evalVal{kind: evalNum, num: 0}, true
		case "SQRT":
			if n < 0 {
				return errVal("#NUM!"), true
			}
			return evalVal{kind: evalNum, num: math.Sqrt(n)}, true
		case "LN":
			if n <= 0 {
				return errVal("#NUM!"), true
			}
			return evalVal{kind: evalNum, num: math.Log(n)}, true
		case "LOG10":
			if n <= 0 {
				return errVal("#NUM!"), true
			}
			return evalVal{kind: evalNum, num: math.Log10(n)}, true
		case "EXP":
			res := math.Exp(n)
			if !isFiniteFloat(res) {
				return errVal("#NUM!"), true
			}
			return evalVal{kind: evalNum, num: res}, true
		}

	case "LOG":
		if len(args) < 1 || len(args) > 2 || args[0].isRange {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		base := 10.0
		if len(args) == 2 {
			if args[1].isRange {
				return evalVal{}, false
			}
			var e2 string
			base, e2 = args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
		}
		if n <= 0 || base <= 0 || base == 1 {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: math.Log(n) / math.Log(base)}, true

	case "MOD":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		a, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		b, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		if b == 0 {
			return errVal("#DIV/0!"), true
		}
		return evalVal{kind: evalNum, num: a - b*math.Floor(a/b)}, true

	case "POWER":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		a, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		b, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		res := math.Pow(a, b)
		if !isFiniteFloat(res) {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: res}, true

	case "ROUND", "ROUNDUP", "ROUNDDOWN", "TRUNC":
		if len(args) < 1 || len(args) > 2 || args[0].isRange {
			return evalVal{}, false
		}
		if fn != "TRUNC" && len(args) != 2 {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		d := 0.0
		if len(args) == 2 {
			if args[1].isRange {
				return evalVal{}, false
			}
			var e2 string
			d, e2 = args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
		}
		if d < -12 || d > 12 {
			return evalVal{}, false
		}
		pow := math.Pow(10, math.Trunc(d))
		switch fn {
		case "ROUND":
			return evalVal{kind: evalNum, num: math.Round(n*pow) / pow}, true
		case "ROUNDUP":
			return evalVal{kind: evalNum, num: math.Copysign(math.Ceil(math.Abs(n)*pow)/pow, n)}, true
		case "ROUNDDOWN", "TRUNC":
			return evalVal{kind: evalNum, num: math.Trunc(n*pow) / pow}, true
		}

	case "CEILING", "FLOOR", "MROUND":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		sig, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		if n == 0 || sig == 0 {
			return evalVal{kind: evalNum, num: 0}, true
		}
		if (n > 0 && sig < 0) || (n < 0 && sig > 0) {
			return errVal("#NUM!"), true
		}
		switch fn {
		case "CEILING":
			return evalVal{kind: evalNum, num: math.Ceil(n/sig) * sig}, true
		case "FLOOR":
			return evalVal{kind: evalNum, num: math.Floor(n/sig) * sig}, true
		case "MROUND":
			return evalVal{kind: evalNum, num: math.Round(n/sig) * sig}, true
		}

	case "PERCENTILE", "PERCENTILE.INC", "PERCENTILE.EXC":
		if len(args) != 2 || args[1].isRange {
			return evalVal{}, false
		}
		nums, e1 := p.collectNumericArgs([]funcArgItem{args[0]})
		if e1 != "" {
			return errVal(e1), true
		}
		k, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		if fn == "PERCENTILE.EXC" {
			return evalPercentileExc(nums, k), true
		}
		return evalPercentileInc(nums, k), true

	case "QUARTILE", "QUARTILE.INC", "QUARTILE.EXC":
		if len(args) != 2 || args[1].isRange {
			return evalVal{}, false
		}
		nums, e1 := p.collectNumericArgs([]funcArgItem{args[0]})
		if e1 != "" {
			return errVal(e1), true
		}
		qf, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		if qf < 0 {
			return errVal("#NUM!"), true
		}
		q := int(math.Trunc(qf))
		if fn == "QUARTILE.EXC" {
			if q < 1 || q > 3 {
				return errVal("#NUM!"), true
			}
			return evalPercentileExc(nums, float64(q)/4.0), true
		}
		if q < 0 || q > 4 {
			return errVal("#NUM!"), true
		}
		return evalPercentileInc(nums, float64(q)/4.0), true

	case "MODE", "MODE.SNGL":
		if len(args) == 0 {
			return evalVal{}, false
		}
		counts := make(map[float64]int)
		var order []float64
		addNum := func(v float64) {
			if v == 0 {
				v = 0 // fold -0.0 into +0.0
			}
			if _, exists := counts[v]; !exists {
				order = append(order, v)
			}
			counts[v]++
		}
		for _, a := range args {
			if !a.isRange {
				switch a.val.kind {
				case evalErr:
					return a.val, true
				case evalBlank:
					return errVal("#VALUE!"), true
				case evalNum:
					if !a.val.isBool {
						addNum(a.val.num)
					}
				}
				continue
			}
			if a.sheetIdx >= 0 {
				for r := a.r1; r <= a.r2; r++ {
					for c := a.c1; c <= a.c2; c++ {
						v, ok := p.ctx.resolveCell(a.sheetIdx, r, c, p.depth)
						if !ok {
							continue
						}
						if v.kind == evalErr {
							return v, true
						}
						if v.kind == evalNum && !v.isBool {
							addNum(v.num)
						}
					}
				}
			}
		}
		bestCount := 1
		var bestVal float64
		for _, v := range order {
			if c := counts[v]; c > bestCount {
				bestCount = c
				bestVal = v
			}
		}
		if bestCount < 2 {
			return errVal("#N/A"), true
		}
		return evalVal{kind: evalNum, num: bestVal}, true
	}
	return evalVal{}, false
}

func evalPercentileInc(nums []float64, k float64) evalVal {
	if len(nums) == 0 || k < 0 || k > 1 {
		return errVal("#NUM!")
	}
	sorted := make([]float64, len(nums))
	copy(sorted, nums)
	sort.Float64s(sorted)
	pos := k * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return evalVal{kind: evalNum, num: sorted[lo]}
	}
	frac := pos - float64(lo)
	return evalVal{kind: evalNum, num: sorted[lo] + frac*(sorted[hi]-sorted[lo])}
}

func evalPercentileExc(nums []float64, k float64) evalVal {
	n := len(nums)
	if n == 0 || k <= 0 || k >= 1 {
		return errVal("#NUM!")
	}
	pos := k * float64(n+1)
	if pos < 1 || pos > float64(n) {
		return errVal("#NUM!")
	}
	sorted := make([]float64, n)
	copy(sorted, nums)
	sort.Float64s(sorted)
	idx := pos - 1.0
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return evalVal{kind: evalNum, num: sorted[lo]}
	}
	frac := idx - float64(lo)
	return evalVal{kind: evalNum, num: sorted[lo] + frac*(sorted[hi]-sorted[lo])}
}

func (p *formulaParser) evalText(fn string, args []funcArgItem) (evalVal, bool) {
	switch fn {
	case "LEN":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		return evalVal{kind: evalNum, num: float64(utf8.RuneCountInString(args[0].val.asString()))}, true

	case "TRIM":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		return evalVal{kind: evalStr, str: strings.Join(strings.Fields(args[0].val.asString()), " ")}, true

	case "UPPER":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		return evalVal{kind: evalStr, str: strings.ToUpper(args[0].val.asString())}, true

	case "LOWER":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		return evalVal{kind: evalStr, str: strings.ToLower(args[0].val.asString())}, true

	case "PROPER":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		inWord := false
		var out strings.Builder
		for _, r := range args[0].val.asString() {
			if unicode.IsLetter(r) {
				if !inWord {
					out.WriteRune(unicode.ToUpper(r))
					inWord = true
				} else {
					out.WriteRune(unicode.ToLower(r))
				}
			} else {
				inWord = false
				out.WriteRune(r)
			}
		}
		return evalVal{kind: evalStr, str: out.String()}, true

	case "EXACT":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		res := args[0].val.asString() == args[1].val.asString()
		if res {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "REPT":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		cf, e := args[1].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		cnt := int(math.Trunc(cf))
		if cnt < 0 || cnt > 32767 {
			return errVal("#VALUE!"), true
		}
		return evalVal{kind: evalStr, str: strings.Repeat(args[0].val.asString(), cnt)}, true

	case "LEFT", "RIGHT":
		if len(args) < 1 || len(args) > 2 || args[0].isRange {
			return evalVal{}, false
		}
		runes := []rune(args[0].val.asString())
		n := 1
		if len(args) == 2 {
			if args[1].isRange {
				return evalVal{}, false
			}
			nf, e := args[1].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			n = int(math.Trunc(nf))
		}
		if n < 0 {
			return errVal("#VALUE!"), true
		}
		if n > len(runes) {
			n = len(runes)
		}
		if fn == "LEFT" {
			return evalVal{kind: evalStr, str: string(runes[:n])}, true
		}
		return evalVal{kind: evalStr, str: string(runes[len(runes)-n:])}, true

	case "MID":
		if len(args) != 3 || args[0].isRange || args[1].isRange || args[2].isRange {
			return evalVal{}, false
		}
		runes := []rune(args[0].val.asString())
		sf, e1 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		lf, e2 := args[2].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		start := int(math.Trunc(sf))
		length := int(math.Trunc(lf))
		if start < 1 || length < 0 {
			return errVal("#VALUE!"), true
		}
		idx := start - 1
		if idx >= len(runes) {
			return evalVal{kind: evalStr, str: ""}, true
		}
		end := idx + length
		if end > len(runes) {
			end = len(runes)
		}
		return evalVal{kind: evalStr, str: string(runes[idx:end])}, true

	case "FIND", "SEARCH":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		needle := args[0].val.asString()
		hay := []rune(args[1].val.asString())
		start := 1
		if len(args) == 3 {
			if args[2].isRange {
				return evalVal{}, false
			}
			sf, e := args[2].val.asMathFloat()
			if e != "" {
				return errVal(e), true
			}
			start = int(math.Trunc(sf))
		}
		if start < 1 || start > len(hay)+1 {
			return errVal("#VALUE!"), true
		}
		if needle == "" {
			return evalVal{kind: evalNum, num: float64(start)}, true
		}
		subHay := string(hay[start-1:])
		if fn == "FIND" {
			byteIdx := strings.Index(subHay, needle)
			if byteIdx < 0 {
				return errVal("#VALUE!"), true
			}
			runeOffset := utf8.RuneCountInString(subHay[:byteIdx])
			return evalVal{kind: evalNum, num: float64(start + runeOffset)}, true
		}
		// SEARCH supports case-insensitive literal and * / ? wildcards
		if !strings.ContainsAny(needle, "*?~") {
			byteIdx := strings.Index(strings.ToLower(subHay), strings.ToLower(needle))
			if byteIdx < 0 {
				return errVal("#VALUE!"), true
			}
			runeOffset := utf8.RuneCountInString(subHay[:byteIdx])
			return evalVal{kind: evalNum, num: float64(start + runeOffset)}, true
		}
		if strings.ContainsAny(needle, "*?~") {
			cw := compileExcelWildcard(needle)
			subRunes := []rune(subHay)
			for pos := 0; pos < len(subRunes); pos++ {
				for end := pos; end <= len(subRunes); end++ {
					if cw.match(string(subRunes[pos:end])) {
						return evalVal{kind: evalNum, num: float64(start + pos)}, true
					}
				}
			}
			return errVal("#VALUE!"), true
		}
		subRunes := []rune(subHay)
		for pos := 0; pos < len(subRunes); pos++ {
			for end := pos; end <= len(subRunes); end++ {
				if strings.EqualFold(string(subRunes[pos:end]), needle) {
					return evalVal{kind: evalNum, num: float64(start + pos)}, true
				}
			}
		}
		return errVal("#VALUE!"), true

	case "SUBSTITUTE":
		if len(args) < 3 || len(args) > 4 || args[0].isRange || args[1].isRange || args[2].isRange {
			return evalVal{}, false
		}
		src := args[0].val.asString()
		oldStr := args[1].val.asString()
		newStr := args[2].val.asString()
		if oldStr == "" {
			return evalVal{kind: evalStr, str: src}, true
		}
		if len(args) == 3 {
			return evalVal{kind: evalStr, str: strings.ReplaceAll(src, oldStr, newStr)}, true
		}
		if args[3].isRange {
			return evalVal{}, false
		}
		instF, e := args[3].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		inst := int(math.Trunc(instF))
		if inst < 1 {
			return errVal("#VALUE!"), true
		}
		pos := 0
		for count := 1; ; count++ {
			idx := strings.Index(src[pos:], oldStr)
			if idx < 0 {
				return evalVal{kind: evalStr, str: src}, true
			}
			if count == inst {
				res := src[:pos+idx] + newStr + src[pos+idx+len(oldStr):]
				return evalVal{kind: evalStr, str: res}, true
			}
			pos += idx + len(oldStr)
		}

	case "REPLACE":
		if len(args) != 4 || args[0].isRange || args[1].isRange || args[2].isRange || args[3].isRange {
			return evalVal{}, false
		}
		runes := []rune(args[0].val.asString())
		sf, e1 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		nf, e2 := args[2].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		start := int(math.Trunc(sf))
		cnt := int(math.Trunc(nf))
		if start < 1 || cnt < 0 {
			return errVal("#VALUE!"), true
		}
		idx := start - 1
		if idx > len(runes) {
			idx = len(runes)
		}
		end := idx + cnt
		if end > len(runes) {
			end = len(runes)
		}
		res := string(runes[:idx]) + args[3].val.asString() + string(runes[end:])
		return evalVal{kind: evalStr, str: res}, true

	case "VALUE":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalErr {
			return args[0].val, true
		}
		if args[0].val.kind == evalNum {
			return evalVal{kind: evalNum, num: args[0].val.num}, true
		}
		date1904 := p.ctx.wb != nil && p.ctx.wb.Date1904
		if n, ok := parseExcelNumericString(args[0].val.asString(), date1904); ok && isFiniteFloat(n) {
			return evalVal{kind: evalNum, num: n}, true
		}
		return errVal("#VALUE!"), true

	case "TEXT":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		fmtCode := args[1].val.asString()
		if args[0].val.kind == evalStr {
			if n, err := strconv.ParseFloat(strings.TrimSpace(args[0].val.str), 64); err == nil && isFiniteFloat(n) {
				s, _ := FormatNumber(n, fmtCode, p.ctx.wb.Date1904)
				return evalVal{kind: evalStr, str: s}, true
			}
			return args[0].val, true
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		s, _ := FormatNumber(n, fmtCode, p.ctx.wb.Date1904)
		return evalVal{kind: evalStr, str: s}, true

	case "CONCAT", "CONCATENATE":
		var sb strings.Builder
		for _, arg := range args {
			if !arg.isRange {
				if arg.val.kind == evalArr && arg.val.arr != nil {
					for _, v := range arg.val.arr.data {
						if v.kind == evalErr {
							return v, true
						}
						sb.WriteString(v.asString())
					}
					continue
				}
				sb.WriteString(arg.val.asString())
				continue
			}
			for r := arg.r1; r <= arg.r2; r++ {
				for c := arg.c1; c <= arg.c2; c++ {
					if v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth); ok {
						if v.kind == evalErr {
							return v, true
						}
						sb.WriteString(v.asString())
					}
				}
			}
		}
		return evalVal{kind: evalStr, str: sb.String()}, true

	case "TEXTJOIN":
		if len(args) < 3 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		delim := args[0].val.asString()
		igF, e := args[1].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		ignoreEmpty := igF != 0
		var parts []string
		for _, arg := range args[2:] {
			if !arg.isRange {
				if arg.val.kind == evalArr && arg.val.arr != nil {
					for _, v := range arg.val.arr.data {
						if v.kind == evalErr {
							return v, true
						}
						s := v.asString()
						if !ignoreEmpty || (v.kind != evalBlank && s != "") {
							parts = append(parts, s)
						}
					}
					continue
				}
				s := arg.val.asString()
				if !ignoreEmpty || (arg.val.kind != evalBlank && s != "") {
					parts = append(parts, s)
				}
				continue
			}
			for r := arg.r1; r <= arg.r2; r++ {
				for c := arg.c1; c <= arg.c2; c++ {
					v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth)
					if !ok {
						v = evalVal{kind: evalBlank}
					}
					if v.kind == evalErr {
						return v, true
					}
					s := v.asString()
					if !ignoreEmpty || (v.kind != evalBlank && s != "") {
						parts = append(parts, s)
					}
				}
			}
		}
		return evalVal{kind: evalStr, str: strings.Join(parts, delim)}, true

	case "TEXTBEFORE", "TEXTAFTER":
		return p.evalTextBeforeAfter(fn, args)
	case "TEXTSPLIT":
		return p.evalTextSplit(args)
	}
	return evalVal{}, false
}

func (p *formulaParser) evalTextBeforeAfter(fn string, args []funcArgItem) (evalVal, bool) {
	if len(args) < 2 || len(args) > 6 || args[0].isRange {
		return evalVal{}, false
	}
	if args[0].val.kind == evalErr {
		return args[0].val, true
	}
	text := args[0].val.asString()

	var delims []string
	if args[1].isRange {
		r := args[1]
		for rr := r.r1; rr <= r.r2; rr++ {
			for cc := r.c1; cc <= r.c2; cc++ {
				v, ok := p.ctx.resolveCell(r.sheetIdx, rr, cc, p.depth)
				if !ok || v.kind == evalBlank {
					continue
				}
				if v.kind == evalErr {
					return v, true
				}
				delims = append(delims, v.asString())
			}
		}
	} else {
		if args[1].val.kind == evalErr {
			return args[1].val, true
		}
		delims = []string{args[1].val.asString()}
	}

	inst := 1
	if len(args) >= 3 && args[2].val.kind != evalBlank {
		if args[2].isRange {
			return evalVal{}, false
		}
		f, e := args[2].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		inst = int(math.Trunc(f))
	}
	runeLen := utf8.RuneCountInString(text)
	maxInst := runeLen
	if maxInst < 1 {
		maxInst = 1
	}
	if inst == 0 || inst > maxInst || -inst > maxInst {
		return errVal("#VALUE!"), true
	}

	matchMode := 0
	if len(args) >= 4 && args[3].val.kind != evalBlank {
		if args[3].isRange {
			return evalVal{}, false
		}
		m, e := args[3].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		matchMode = int(math.Trunc(m))
		if matchMode != 0 && matchMode != 1 {
			return errVal("#VALUE!"), true
		}
	}

	matchEnd := false
	if len(args) >= 5 && args[4].val.kind != evalBlank {
		if args[4].isRange {
			return evalVal{}, false
		}
		me, e := args[4].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		matchEnd = me != 0
	}

	notFound := func() (evalVal, bool) {
		if len(args) >= 6 && args[5].val.kind != evalBlank && !args[5].isRange {
			return args[5].val, true
		}
		return errVal("#N/A"), true
	}

	hasNonEmpty := false
	for _, d := range delims {
		if d != "" {
			hasNonEmpty = true
			break
		}
	}
	if len(delims) == 0 {
		if !matchEnd {
			return notFound()
		}
	} else if !hasNonEmpty {
		if inst > 0 {
			if fn == "TEXTBEFORE" {
				return evalVal{kind: evalStr, str: ""}, true
			}
			return evalVal{kind: evalStr, str: text}, true
		}
		if fn == "TEXTBEFORE" {
			return evalVal{kind: evalStr, str: text}, true
		}
		return evalVal{kind: evalStr, str: ""}, true
	}

	var nonEmptyDelims []string
	for _, d := range delims {
		if d != "" {
			nonEmptyDelims = append(nonEmptyDelims, d)
		}
	}
	foldText := text
	cmpDelims := nonEmptyDelims
	if matchMode == 1 {
		foldText = strings.ToLower(text)
		cmpDelims = make([]string, len(nonEmptyDelims))
		for i, d := range nonEmptyDelims {
			cmpDelims[i] = strings.ToLower(d)
		}
	}

	type span struct{ start, end int }
	var hits []span
	if inst > 0 {
		i := 0
		for i < len(foldText) {
			bestEnd := -1
			for _, cd := range cmpDelims {
				if len(cd) <= len(foldText)-i && foldText[i:i+len(cd)] == cd {
					if i+len(cd) > bestEnd {
						bestEnd = i + len(cd)
					}
				}
			}
			if bestEnd > i {
				// Map folded byte offset carefully when lengths match (ASCII/BMP safe fallback via rune advance if needed).
				if len(foldText) == len(text) {
					hits = append(hits, span{start: i, end: bestEnd})
				}
				i = bestEnd
			} else {
				_, w := utf8.DecodeRuneInString(foldText[i:])
				if w <= 0 {
					w = 1
				}
				i += w
			}
		}
		if len(foldText) != len(text) && matchMode == 1 {
			// Unicode case-folding length mismatch fallback (rune-by-rune compare)
			hits = hits[:0]
			tRunes := []rune(text)
			dRunesList := make([][]rune, len(nonEmptyDelims))
			for idx, d := range nonEmptyDelims {
				dRunesList[idx] = []rune(strings.ToLower(d))
			}
			byteOffs := make([]int, len(tRunes)+1)
			off := 0
			for ri, r := range tRunes {
				byteOffs[ri] = off
				off += utf8.RuneLen(r)
			}
			byteOffs[len(tRunes)] = off
			ri := 0
			for ri < len(tRunes) {
				bestREnd := -1
				for _, dr := range dRunesList {
					if ri+len(dr) <= len(tRunes) {
						ok := true
						for k := 0; k < len(dr); k++ {
							if unicode.ToLower(tRunes[ri+k]) != dr[k] {
								ok = false
								break
							}
						}
						if ok && ri+len(dr) > bestREnd {
							bestREnd = ri + len(dr)
						}
					}
				}
				if bestREnd > ri {
					hits = append(hits, span{start: byteOffs[ri], end: byteOffs[bestREnd]})
					ri = bestREnd
				} else {
					ri++
				}
			}
		}
		if matchEnd {
			hits = append(hits, span{start: len(text), end: len(text)})
		}
		if inst > len(hits) {
			return notFound()
		}
		hit := hits[inst-1]
		if fn == "TEXTBEFORE" {
			return evalVal{kind: evalStr, str: text[:hit.start]}, true
		}
		return evalVal{kind: evalStr, str: text[hit.end:]}, true
	}

	// Negative instance: scan right-to-left non-overlapping, preferring longest delimiter ending at j
	j := len(foldText)
	if len(foldText) == len(text) {
		for j > 0 {
			bestStart := -1
			for _, cd := range cmpDelims {
				if len(cd) <= j && foldText[j-len(cd):j] == cd {
					if bestStart == -1 || j-len(cd) < bestStart {
						bestStart = j - len(cd)
					}
				}
			}
			if bestStart >= 0 {
				hits = append(hits, span{start: bestStart, end: j})
				j = bestStart
			} else {
				_, w := utf8.DecodeLastRuneInString(foldText[:j])
				if w <= 0 {
					w = 1
				}
				j -= w
			}
		}
	} else {
		tRunes := []rune(text)
		dRunesList := make([][]rune, len(nonEmptyDelims))
		for idx, d := range nonEmptyDelims {
			dRunesList[idx] = []rune(strings.ToLower(d))
		}
		byteOffs := make([]int, len(tRunes)+1)
		off := 0
		for ri, r := range tRunes {
			byteOffs[ri] = off
			off += utf8.RuneLen(r)
		}
		byteOffs[len(tRunes)] = off
		rj := len(tRunes)
		for rj > 0 {
			bestRStart := -1
			for _, dr := range dRunesList {
				if len(dr) <= rj {
					s := rj - len(dr)
					ok := true
					for k := 0; k < len(dr); k++ {
						if unicode.ToLower(tRunes[s+k]) != dr[k] {
							ok = false
							break
						}
					}
					if ok && (bestRStart == -1 || s < bestRStart) {
						bestRStart = s
					}
				}
			}
			if bestRStart >= 0 {
				hits = append(hits, span{start: byteOffs[bestRStart], end: byteOffs[rj]})
				rj = bestRStart
			} else {
				rj--
			}
		}
	}
	if matchEnd {
		hits = append(hits, span{start: 0, end: 0})
	}
	k := -inst
	if k > len(hits) {
		return notFound()
	}
	hit := hits[k-1]
	if fn == "TEXTBEFORE" {
		return evalVal{kind: evalStr, str: text[:hit.start]}, true
	}
	return evalVal{kind: evalStr, str: text[hit.end:]}, true
}

func (p *formulaParser) evalDateFunc(fn string, args []funcArgItem) (evalVal, bool) {
	date1904 := p.ctx.wb != nil && p.ctx.wb.Date1904
	switch fn {
	case "DATE":
		if len(args) != 3 || args[0].isRange || args[1].isRange || args[2].isRange {
			return evalVal{}, false
		}
		yf, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		mf, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		df, e3 := args[2].val.asMathFloat()
		if e3 != "" {
			return errVal(e3), true
		}
		y := int(math.Trunc(yf))
		if y >= 0 && y < 1900 {
			y += 1900
		}
		if y < 1900 || y > 9999 {
			return errVal("#NUM!"), true
		}
		t := time.Date(y, time.Month(int(math.Trunc(mf))), int(math.Trunc(df)), 0, 0, 0, 0, time.UTC)
		return evalVal{kind: evalNum, num: TimeToSerial(t, date1904)}, true

	case "YEAR", "MONTH", "DAY":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		t, ok := SerialToTime(n, date1904)
		if !ok {
			return errVal("#NUM!"), true
		}
		switch fn {
		case "YEAR":
			return evalVal{kind: evalNum, num: float64(t.Year())}, true
		case "MONTH":
			return evalVal{kind: evalNum, num: float64(int(t.Month()))}, true
		case "DAY":
			return evalVal{kind: evalNum, num: float64(t.Day())}, true
		}

	case "WEEKDAY":
		if len(args) < 1 || len(args) > 2 || args[0].isRange {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rt := 1
		if len(args) == 2 {
			if args[1].isRange {
				return evalVal{}, false
			}
			rf, e2 := args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			rt = int(math.Trunc(rf))
		}
		t, ok := SerialToTime(n, date1904)
		if !ok {
			return errVal("#NUM!"), true
		}
		wd := int(t.Weekday()) // 0=Sun..6=Sat
		switch rt {
		case 1:
			return evalVal{kind: evalNum, num: float64(wd + 1)}, true
		case 2:
			return evalVal{kind: evalNum, num: float64(((wd + 6) % 7) + 1)}, true
		case 3:
			return evalVal{kind: evalNum, num: float64((wd + 6) % 7)}, true
		default:
			return errVal("#NUM!"), true
		}

	case "EDATE", "EOMONTH":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		mf, e2 := args[1].val.asMathFloat()
		if e2 != "" {
			return errVal(e2), true
		}
		t, ok := SerialToTime(n, date1904)
		if !ok {
			return errVal("#NUM!"), true
		}
		months := int(math.Trunc(mf))
		targetMonthFirst := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
		lastDay := targetMonthFirst.AddDate(0, 1, -1).Day()
		if fn == "EOMONTH" {
			res := time.Date(targetMonthFirst.Year(), targetMonthFirst.Month(), lastDay, 0, 0, 0, 0, time.UTC)
			return evalVal{kind: evalNum, num: TimeToSerial(res, date1904)}, true
		}
		day := t.Day()
		if day > lastDay {
			day = lastDay
		}
		res := time.Date(targetMonthFirst.Year(), targetMonthFirst.Month(), day, 0, 0, 0, 0, time.UTC)
		return evalVal{kind: evalNum, num: TimeToSerial(res, date1904)}, true

	case "TODAY":
		now := time.Now().UTC()
		d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		return evalVal{kind: evalNum, num: TimeToSerial(d, date1904)}, true

	case "NOW":
		return evalVal{kind: evalNum, num: TimeToSerial(time.Now().UTC(), date1904)}, true

	case "DATEVALUE":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalErr {
			return args[0].val, true
		}
		if args[0].val.kind != evalStr {
			return errVal("#VALUE!"), true
		}
		s, hasDate, _, ok := parseExcelDateTimeString(args[0].val.str, date1904)
		if !ok || !hasDate {
			return errVal("#VALUE!"), true
		}
		return evalVal{kind: evalNum, num: math.Floor(s)}, true

	case "TIMEVALUE":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		if args[0].val.kind == evalErr {
			return args[0].val, true
		}
		if args[0].val.kind != evalStr {
			return errVal("#VALUE!"), true
		}
		s, _, _, ok := parseExcelDateTimeString(args[0].val.str, date1904)
		if !ok {
			return errVal("#VALUE!"), true
		}
		return evalVal{kind: evalNum, num: s - math.Floor(s)}, true

	case "NETWORKDAYS":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		sf, e1 := args[0].val.asMathFloat()
		ef, e2 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		if e2 != "" {
			return errVal(e2), true
		}
		sd := math.Floor(sf)
		ed := math.Floor(ef)
		if sd < 0 || sd > 2958465 || ed < 0 || ed > 2958465 {
			return errVal("#NUM!"), true
		}
		var holMap map[int64]bool
		if len(args) == 3 {
			var hErr string
			holMap, hErr = p.collectHolidaySet(args[2])
			if hErr != "" {
				return errVal(hErr), true
			}
		}
		sign := 1.0
		lo, hi := int64(sd), int64(ed)
		if lo > hi {
			lo, hi = hi, lo
			sign = -1.0
		}
		count := int64(0)
		for day := lo; day <= hi; day++ {
			t, okT := SerialToTime(float64(day), date1904)
			if !okT {
				continue
			}
			wd := t.Weekday()
			if wd == time.Saturday || wd == time.Sunday {
				continue
			}
			if holMap[day] {
				continue
			}
			count++
		}
		return evalVal{kind: evalNum, num: sign * float64(count)}, true

	case "WORKDAY":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		sf, e1 := args[0].val.asMathFloat()
		df, e2 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		if e2 != "" {
			return errVal(e2), true
		}
		sd := math.Floor(sf)
		if sd < 0 || sd > 2958465 || math.Abs(df) > 1e7 {
			return errVal("#NUM!"), true
		}
		var holMap map[int64]bool
		if len(args) == 3 {
			var hErr string
			holMap, hErr = p.collectHolidaySet(args[2])
			if hErr != "" {
				return errVal(hErr), true
			}
		}
		cur := int64(sd)
		rem := int64(math.Trunc(df))
		if rem == 0 {
			return evalVal{kind: evalNum, num: float64(cur)}, true
		}
		step := int64(1)
		if rem < 0 {
			step = -1
			rem = -rem
		}
		for rem > 0 {
			cur += step
			if cur < 0 || cur > 2958465 {
				return errVal("#NUM!"), true
			}
			t, okT := SerialToTime(float64(cur), date1904)
			if !okT {
				return errVal("#NUM!"), true
			}
			wd := t.Weekday()
			if wd == time.Saturday || wd == time.Sunday || holMap[cur] {
				continue
			}
			rem--
		}
		return evalVal{kind: evalNum, num: float64(cur)}, true

	case "YEARFRAC":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		sf, e1 := args[0].val.asMathFloat()
		ef, e2 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		if e2 != "" {
			return errVal(e2), true
		}
		basis := 0
		if len(args) == 3 && args[2].val.kind != evalBlank {
			if args[2].isRange {
				return evalVal{}, false
			}
			bf, e3 := args[2].val.asMathFloat()
			if e3 != "" {
				return errVal(e3), true
			}
			if bf < 0 {
				return errVal("#NUM!"), true
			}
			basis = int(math.Trunc(bf))
			if basis < 0 || basis > 4 {
				return errVal("#NUM!"), true
			}
		}
		s := math.Floor(sf)
		e := math.Floor(ef)
		if s < 0 || e < 0 {
			return errVal("#NUM!"), true
		}
		if s > e {
			s, e = e, s
		}
		ts, ok1 := SerialToTime(s, date1904)
		te, ok2 := SerialToTime(e, date1904)
		if !ok1 || !ok2 {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: calcYearFrac(s, e, ts, te, basis, date1904)}, true

	case "ISOWEEKNUM":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		t, ok := SerialToTime(n, date1904)
		if !ok {
			return errVal("#NUM!"), true
		}
		_, wk := t.ISOWeek()
		return evalVal{kind: evalNum, num: float64(wk)}, true

	case "WEEKNUM":
		if len(args) < 1 || len(args) > 2 || args[0].isRange {
			return evalVal{}, false
		}
		n, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rt := 1
		if len(args) == 2 {
			if args[1].isRange {
				return evalVal{}, false
			}
			rf, e2 := args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			rt = int(math.Trunc(rf))
		}
		t, ok := SerialToTime(n, date1904)
		if !ok {
			return errVal("#NUM!"), true
		}
		if rt == 21 {
			_, wk := t.ISOWeek()
			return evalVal{kind: evalNum, num: float64(wk)}, true
		}
		var startDow int
		switch rt {
		case 1, 17:
			startDow = 0 // Sunday
		case 2, 11:
			startDow = 1 // Monday
		case 12:
			startDow = 2 // Tuesday
		case 13:
			startDow = 3 // Wednesday
		case 14:
			startDow = 4 // Thursday
		case 15:
			startDow = 5 // Friday
		case 16:
			startDow = 6 // Saturday
		default:
			return errVal("#NUM!"), true
		}
		jan1 := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		jan1Dow := int(jan1.Weekday())
		offset := (jan1Dow - startDow + 7) % 7
		yday := t.YearDay() - 1
		wk := (yday+offset)/7 + 1
		return evalVal{kind: evalNum, num: float64(wk)}, true

	case "DATEDIF":
		if len(args) != 3 || args[0].isRange || args[1].isRange || args[2].isRange {
			return evalVal{}, false
		}
		s1, e1 := args[0].val.asMathFloat()
		s2, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		if math.Floor(s1) > math.Floor(s2) {
			return errVal("#NUM!"), true
		}
		t1, ok1 := SerialToTime(s1, date1904)
		t2, ok2 := SerialToTime(s2, date1904)
		if !ok1 || !ok2 {
			return errVal("#NUM!"), true
		}
		unit := strings.ToUpper(strings.TrimSpace(args[2].val.str))
		y1, m1, d1 := t1.Date()
		y2, m2, d2 := t2.Date()
		switch unit {
		case "D":
			return evalVal{kind: evalNum, num: math.Floor(s2) - math.Floor(s1)}, true
		case "Y":
			ys := y2 - y1
			if m2 < m1 || (m2 == m1 && d2 < d1) {
				ys--
			}
			return evalVal{kind: evalNum, num: float64(ys)}, true
		case "M":
			ms := (y2-y1)*12 + int(m2-m1)
			if d2 < d1 {
				ms--
			}
			return evalVal{kind: evalNum, num: float64(ms)}, true
		case "YM":
			ms := (y2-y1)*12 + int(m2-m1)
			if d2 < d1 {
				ms--
			}
			return evalVal{kind: evalNum, num: float64(ms % 12)}, true
		case "MD":
			if d2 >= d1 {
				return evalVal{kind: evalNum, num: float64(d2 - d1)}, true
			}
			prevMonthDays := time.Date(y2, m2, 0, 0, 0, 0, 0, time.UTC).Day()
			diff := prevMonthDays - d1 + d2
			if diff < 0 {
				diff = 0
			}
			return evalVal{kind: evalNum, num: float64(diff)}, true
		case "YD":
			anniv := time.Date(y2, m1, d1, 0, 0, 0, 0, time.UTC)
			if m1 == 2 && d1 == 29 && anniv.Month() != 2 {
				anniv = time.Date(y2, 2, 28, 0, 0, 0, 0, time.UTC)
			}
			if anniv.After(time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC)) {
				anniv = time.Date(y2-1, m1, d1, 0, 0, 0, 0, time.UTC)
				if m1 == 2 && d1 == 29 && anniv.Month() != 2 {
					anniv = time.Date(y2-1, 2, 28, 0, 0, 0, 0, time.UTC)
				}
			}
			days := time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC).Sub(anniv).Hours() / 24.0
			return evalVal{kind: evalNum, num: math.Round(days)}, true
		default:
			return errVal("#NUM!"), true
		}

	case "DAYS360":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		s1, e1 := args[0].val.asMathFloat()
		s2, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		euro := false
		if len(args) == 3 && !args[2].isRange && args[2].val.kind != evalBlank {
			ebVal, e3 := args[2].val.asMathFloat()
			if e3 != "" {
				return errVal(e3), true
			}
			euro = ebVal != 0
		}
		t1, ok1 := SerialToTime(s1, date1904)
		t2, ok2 := SerialToTime(s2, date1904)
		if !ok1 || !ok2 {
			return errVal("#NUM!"), true
		}
		y1, m1, d1 := t1.Date()
		y2, m2, d2 := t2.Date()
		isLastFeb := func(y int, m time.Month, d int) bool {
			return m == 2 && d == time.Date(y, 3, 0, 0, 0, 0, 0, time.UTC).Day()
		}
		if euro {
			if d1 == 31 {
				d1 = 30
			}
			if d2 == 31 {
				d2 = 30
			}
		} else {
			if d1 == 31 || isLastFeb(y1, m1, d1) {
				d1 = 30
			}
			if d2 == 31 && d1 >= 30 {
				d2 = 30
			}
		}
		return evalVal{kind: evalNum, num: float64((y2-y1)*360 + int(m2-m1)*30 + (d2 - d1))}, true

	case "TIME":
		if len(args) != 3 || args[0].isRange || args[1].isRange || args[2].isRange {
			return evalVal{}, false
		}
		h, e1 := args[0].val.asMathFloat()
		m, e2 := args[1].val.asMathFloat()
		s, e3 := args[2].val.asMathFloat()
		if e1 != "" || e2 != "" || e3 != "" {
			return errVal("#VALUE!"), true
		}
		totalSec := int(math.Trunc(h))*3600 + int(math.Trunc(m))*60 + int(math.Trunc(s))
		if totalSec < 0 {
			return errVal("#NUM!"), true
		}
		frac := float64(totalSec%86400) / 86400.0
		return evalVal{kind: evalNum, num: frac}, true

	case "HOUR", "MINUTE", "SECOND":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		if n < 0 {
			return errVal("#NUM!"), true
		}
		t, ok := SerialToTime(n, date1904)
		if !ok {
			return errVal("#NUM!"), true
		}
		switch fn {
		case "HOUR":
			return evalVal{kind: evalNum, num: float64(t.Hour())}, true
		case "MINUTE":
			return evalVal{kind: evalNum, num: float64(t.Minute())}, true
		case "SECOND":
			return evalVal{kind: evalNum, num: float64(t.Second())}, true
		}

	case "DAYS":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		endD, e1 := args[0].val.asMathFloat()
		startD, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		return evalVal{kind: evalNum, num: math.Trunc(endD) - math.Trunc(startD)}, true

	case "ROW":
		if len(args) == 0 {
			return evalVal{kind: evalNum, num: float64(p.curRow + 1)}, true
		}
		if len(args) == 1 && args[0].isRange {
			return evalVal{kind: evalNum, num: float64(args[0].r1 + 1)}, true
		}
		return evalVal{}, false

	case "COLUMN":
		if len(args) == 0 {
			return evalVal{kind: evalNum, num: float64(p.curCol + 1)}, true
		}
		if len(args) == 1 && args[0].isRange {
			return evalVal{kind: evalNum, num: float64(args[0].c1 + 1)}, true
		}
		return evalVal{}, false

	case "ISFORMULA":
		if len(args) != 1 || !args[0].isRange {
			return evalVal{kind: evalNum, num: 0, isBool: true}, true
		}
		if args[0].sheetIdx >= 0 && args[0].sheetIdx < len(p.ctx.cellMaps) {
			if c := p.ctx.cellMaps[args[0].sheetIdx][[2]int{args[0].r1, args[0].c1}]; c != nil && strings.TrimSpace(c.Formula) != "" {
				return evalVal{kind: evalNum, num: 1, isBool: true}, true
			}
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "ISEVEN", "ISODD":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		tr := int64(math.Trunc(n))
		isEv := tr%2 == 0
		if fn == "ISODD" {
			isEv = !isEv
		}
		if isEv {
			return evalVal{kind: evalNum, num: 1, isBool: true}, true
		}
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "TRUE":
		return evalVal{kind: evalNum, num: 1, isBool: true}, true

	case "FALSE":
		return evalVal{kind: evalNum, num: 0, isBool: true}, true

	case "NA":
		return errVal("#N/A"), true

	case "CHAR":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		iv := int(math.Trunc(n))
		if iv < 1 || iv > 255 {
			return errVal("#VALUE!"), true
		}
		return evalVal{kind: evalStr, str: string(rune(iv))}, true

	case "CODE":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		s := args[0].val.asString()
		if s == "" {
			return errVal("#VALUE!"), true
		}
		r, _ := utf8.DecodeRuneInString(s)
		return evalVal{kind: evalNum, num: float64(r)}, true

	case "CLEAN":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		var b strings.Builder
		for _, r := range args[0].val.asString() {
			if r >= 32 {
				b.WriteRune(r)
			}
		}
		return evalVal{kind: evalStr, str: b.String()}, true

	case "SIN", "COS", "TAN", "RADIANS", "DEGREES":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		switch fn {
		case "SIN":
			return evalVal{kind: evalNum, num: math.Sin(n)}, true
		case "COS":
			return evalVal{kind: evalNum, num: math.Cos(n)}, true
		case "TAN":
			return evalVal{kind: evalNum, num: math.Tan(n)}, true
		case "RADIANS":
			return evalVal{kind: evalNum, num: n * math.Pi / 180.0}, true
		case "DEGREES":
			return evalVal{kind: evalNum, num: n * 180.0 / math.Pi}, true
		}

	case "FACT":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		iv := int(math.Trunc(n))
		if iv < 0 || iv > 170 {
			return errVal("#NUM!"), true
		}
		res := 1.0
		for k := 2; k <= iv; k++ {
			res *= float64(k)
		}
		return evalVal{kind: evalNum, num: res}, true

	case "COMBIN", "PERMUT":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		nf, e1 := args[0].val.asMathFloat()
		kf, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		nInt, kInt := int(math.Trunc(nf)), int(math.Trunc(kf))
		if nInt < 0 || kInt < 0 || kInt > nInt {
			return errVal("#NUM!"), true
		}
		res := 1.0
		if fn == "COMBIN" {
			if kInt > nInt-kInt {
				kInt = nInt - kInt
			}
			for i := 1; i <= kInt; i++ {
				res = res * float64(nInt-kInt+i) / float64(i)
			}
		} else {
			for i := 0; i < kInt; i++ {
				res *= float64(nInt - i)
			}
		}
		return evalVal{kind: evalNum, num: math.Round(res)}, true

	case "GCD", "LCM":
		nums, e := p.collectNumericArgs(args)
		if e != "" {
			return errVal(e), true
		}
		if len(nums) == 0 {
			return errVal("#NUM!"), true
		}
		gcdPair := func(a, b int64) int64 {
			for b != 0 {
				a, b = b, a%b
			}
			return a
		}
		cur := int64(math.Trunc(nums[0]))
		if cur < 0 {
			return errVal("#NUM!"), true
		}
		for _, v := range nums[1:] {
			iv := int64(math.Trunc(v))
			if iv < 0 {
				return errVal("#NUM!"), true
			}
			if fn == "GCD" {
				cur = gcdPair(cur, iv)
			} else {
				if cur == 0 || iv == 0 {
					cur = 0
				} else {
					cur = (cur / gcdPair(cur, iv)) * iv
				}
			}
		}
		return evalVal{kind: evalNum, num: float64(cur)}, true

	case "QUOTIENT":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		a, e1 := args[0].val.asMathFloat()
		b, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		if b == 0 {
			return errVal("#DIV/0!"), true
		}
		return evalVal{kind: evalNum, num: math.Trunc(a / b)}, true

	case "MROUND":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		num, e1 := args[0].val.asMathFloat()
		mult, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		if mult == 0 {
			return evalVal{kind: evalNum, num: 0}, true
		}
		if (num > 0 && mult < 0) || (num < 0 && mult > 0) {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: math.Round(num/mult) * mult}, true

	case "EVEN", "ODD":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		n, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		if n == 0 {
			if fn == "EVEN" {
				return evalVal{kind: evalNum, num: 0}, true
			}
			return evalVal{kind: evalNum, num: 1}, true
		}
		sign := 1.0
		if n < 0 {
			sign = -1.0
			n = -n
		}
		c := math.Ceil(n)
		if fn == "EVEN" {
			if int64(c)%2 != 0 {
				c++
			}
		} else {
			if int64(c)%2 == 0 {
				c++
			}
		}
		return evalVal{kind: evalNum, num: sign * c}, true

	case "ASIN", "ACOS", "ATAN":
		if len(args) != 1 || args[0].isRange {
			return evalVal{}, false
		}
		x, e := args[0].val.asMathFloat()
		if e != "" {
			return errVal(e), true
		}
		var res float64
		switch fn {
		case "ASIN":
			if x < -1 || x > 1 {
				return errVal("#NUM!"), true
			}
			res = math.Asin(x)
		case "ACOS":
			if x < -1 || x > 1 {
				return errVal("#NUM!"), true
			}
			res = math.Acos(x)
		case "ATAN":
			res = math.Atan(x)
		}
		return evalVal{kind: evalNum, num: res}, true

	case "ATAN2":
		if len(args) != 2 || args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		x, e1 := args[0].val.asMathFloat()
		y, e2 := args[1].val.asMathFloat()
		if e1 != "" || e2 != "" {
			return errVal("#VALUE!"), true
		}
		if x == 0 && y == 0 {
			return errVal("#DIV/0!"), true
		}
		return evalVal{kind: evalNum, num: math.Atan2(y, x)}, true

	case "CORREL", "SLOPE", "INTERCEPT":
		if len(args) != 2 || !args[0].isRange || !args[1].isRange {
			return evalVal{}, false
		}
		yr := args[0]
		xr := args[1]
		yRows, yCols := yr.r2-yr.r1+1, yr.c2-yr.c1+1
		xRows, xCols := xr.r2-xr.r1+1, xr.c2-xr.c1+1
		if yRows != xRows || yCols != xCols || yRows*yCols > 50000 {
			return errVal("#N/A"), true
		}
		var xs, ys []float64
		for dr := 0; dr < yRows; dr++ {
			for dc := 0; dc < yCols; dc++ {
				yv, okY := p.ctx.resolveCell(yr.sheetIdx, yr.r1+dr, yr.c1+dc, p.depth)
				xv, okX := p.ctx.resolveCell(xr.sheetIdx, xr.r1+dr, xr.c1+dc, p.depth)
				if !okY || !okX {
					continue
				}
				if yv.kind == evalErr {
					return yv, true
				}
				if xv.kind == evalErr {
					return xv, true
				}
				if yv.kind == evalNum && !yv.isBool && xv.kind == evalNum && !xv.isBool {
					ys = append(ys, yv.num)
					xs = append(xs, xv.num)
				}
			}
		}
		if len(xs) == 0 {
			return errVal("#DIV/0!"), true
		}
		var sumX, sumY float64
		for i := range xs {
			sumX += xs[i]
			sumY += ys[i]
		}
		meanX := sumX / float64(len(xs))
		meanY := sumY / float64(len(ys))
		var sxx, syy, sxy float64
		for i := range xs {
			dx := xs[i] - meanX
			dy := ys[i] - meanY
			sxx += dx * dx
			syy += dy * dy
			sxy += dx * dy
		}
		switch fn {
		case "CORREL":
			if sxx == 0 || syy == 0 {
				return errVal("#DIV/0!"), true
			}
			return evalVal{kind: evalNum, num: sxy / math.Sqrt(sxx*syy)}, true
		case "SLOPE":
			if sxx == 0 {
				return errVal("#DIV/0!"), true
			}
			return evalVal{kind: evalNum, num: sxy / sxx}, true
		case "INTERCEPT":
			if sxx == 0 {
				return errVal("#DIV/0!"), true
			}
			slope := sxy / sxx
			return evalVal{kind: evalNum, num: meanY - slope*meanX}, true
		}

	case "STDEV", "STDEV.S", "STDEVP", "STDEV.P", "VAR", "VAR.S", "VARP", "VAR.P":
		nums, e := p.collectNumericArgs(args)
		if e != "" {
			return errVal(e), true
		}
		isPop := fn == "STDEVP" || fn == "STDEV.P" || fn == "VARP" || fn == "VAR.P"
		minLen := 2
		if isPop {
			minLen = 1
		}
		if len(nums) < minLen {
			return errVal("#DIV/0!"), true
		}
		mean := 0.0
		for _, v := range nums {
			mean += v
		}
		mean /= float64(len(nums))
		ss := 0.0
		for _, v := range nums {
			d := v - mean
			ss += d * d
		}
		denom := float64(len(nums) - 1)
		if isPop {
			denom = float64(len(nums))
		}
		variance := ss / denom
		if strings.HasPrefix(fn, "STDEV") {
			return evalVal{kind: evalNum, num: math.Sqrt(variance)}, true
		}
		return evalVal{kind: evalNum, num: variance}, true

	case "RANK", "RANK.EQ":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || !args[1].isRange {
			return evalVal{}, false
		}
		x, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		nums, e2 := p.collectNumericArgs([]funcArgItem{args[1]})
		if e2 != "" {
			return errVal(e2), true
		}
		asc := false
		if len(args) == 3 {
			o, e3 := args[2].val.asMathFloat()
			if e3 != "" {
				return errVal(e3), true
			}
			asc = o != 0
		}
		found := false
		rank := 1
		for _, v := range nums {
			if v == x {
				found = true
			} else if (asc && v < x) || (!asc && v > x) {
				rank++
			}
		}
		if !found {
			return errVal("#N/A"), true
		}
		return evalVal{kind: evalNum, num: float64(rank)}, true

	case "PMT", "PV", "FV":
		if len(args) < 3 || len(args) > 5 {
			return evalVal{}, false
		}
		rate, e1 := args[0].val.asMathFloat()
		nper, e2 := args[1].val.asMathFloat()
		v3, e3 := args[2].val.asMathFloat()
		if e1 != "" || e2 != "" || e3 != "" {
			return errVal("#VALUE!"), true
		}
		v4, typ := 0.0, 0.0
		if len(args) >= 4 {
			if f, err := args[3].val.asMathFloat(); err == "" {
				v4 = f
			}
		}
		if len(args) >= 5 {
			if f, err := args[4].val.asMathFloat(); err == "" && f != 0 {
				typ = 1.0
			}
		}
		switch fn {
		case "PMT":
			if nper == 0 || rate <= -1 {
				return errVal("#NUM!"), true
			}
			if rate == 0 {
				return evalVal{kind: evalNum, num: -(v3 + v4) / nper}, true
			}
			return evalVal{kind: evalNum, num: tvmPMT(rate, nper, v3, v4, int(typ))}, true
		case "PV":
			if rate == 0 {
				return evalVal{kind: evalNum, num: -(v3*nper + v4)}, true
			}
			pow := math.Pow(1+rate, nper)
			pv := -(v4 + v3*(1+rate*typ)*((pow-1)/rate)) / pow
			return evalVal{kind: evalNum, num: pv}, true
		case "FV":
			if rate == 0 {
				return evalVal{kind: evalNum, num: -(v4 + v3*nper)}, true
			}
			return evalVal{kind: evalNum, num: tvmFV(rate, nper, v3, v4, int(typ))}, true
		}

	case "NPER":
		if len(args) < 3 || len(args) > 5 {
			return evalVal{}, false
		}
		rate, e1 := args[0].val.asMathFloat()
		pmt, e2 := args[1].val.asMathFloat()
		pv, e3 := args[2].val.asMathFloat()
		if e1 != "" || e2 != "" || e3 != "" {
			return errVal("#VALUE!"), true
		}
		fv, typ := 0.0, 0.0
		if len(args) >= 4 && args[3].val.kind != evalBlank {
			var e4 string
			fv, e4 = args[3].val.asMathFloat()
			if e4 != "" {
				return errVal(e4), true
			}
		}
		if len(args) >= 5 && args[4].val.kind != evalBlank {
			tf, e5 := args[4].val.asMathFloat()
			if e5 != "" {
				return errVal(e5), true
			}
			if tf != 0 {
				typ = 1.0
			}
		}
		if rate == 0 {
			if pmt == 0 {
				return errVal("#NUM!"), true
			}
			return evalVal{kind: evalNum, num: -(pv + fv) / pmt}, true
		}
		if rate <= -1 {
			return errVal("#NUM!"), true
		}
		numer := pmt*(1+rate*typ) - fv*rate
		denom := pv*rate + pmt*(1+rate*typ)
		if denom == 0 {
			return errVal("#NUM!"), true
		}
		q := numer / denom
		if q <= 0 {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: math.Log(q) / math.Log1p(rate)}, true

	case "IPMT", "PPMT":
		if len(args) < 4 || len(args) > 6 {
			return evalVal{}, false
		}
		rate, e1 := args[0].val.asMathFloat()
		per, e2 := args[1].val.asMathFloat()
		nper, e3 := args[2].val.asMathFloat()
		pv, e4 := args[3].val.asMathFloat()
		if e1 != "" || e2 != "" || e3 != "" || e4 != "" {
			return errVal("#VALUE!"), true
		}
		fv := 0.0
		typ := 0
		if len(args) >= 5 && args[4].val.kind != evalBlank {
			var e5 string
			fv, e5 = args[4].val.asMathFloat()
			if e5 != "" {
				return errVal(e5), true
			}
		}
		if len(args) >= 6 && args[5].val.kind != evalBlank {
			tf, e6 := args[5].val.asMathFloat()
			if e6 != "" {
				return errVal(e6), true
			}
			if tf != 0 {
				typ = 1
			}
		}
		if per < 1 || per > nper || nper == 0 || rate <= -1 {
			return errVal("#NUM!"), true
		}
		pVal := tvmPMT(rate, nper, pv, fv, typ)
		var ipmt float64
		if typ == 1 && per == 1 {
			ipmt = 0
		} else {
			bal := tvmFV(rate, per-1, pVal, pv, typ)
			i := bal * rate
			if typ == 1 {
				ipmt = i / (1 + rate)
			} else {
				ipmt = i
			}
		}
		if fn == "IPMT" {
			return evalVal{kind: evalNum, num: ipmt}, true
		}
		return evalVal{kind: evalNum, num: pVal - ipmt}, true

	case "IRR":
		if len(args) < 1 || len(args) > 2 {
			return evalVal{}, false
		}
		guess := 0.1
		if len(args) == 2 && args[1].val.kind != evalBlank {
			var e2 string
			guess, e2 = args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			if guess <= -1.0 {
				return errVal("#VALUE!"), true
			}
		}
		cfs, e1 := p.collectNumericArgs([]funcArgItem{args[0]})
		if e1 != "" {
			return errVal(e1), true
		}
		hasPos, hasNeg := false, false
		for _, c := range cfs {
			if c > 0 {
				hasPos = true
			} else if c < 0 {
				hasNeg = true
			}
		}
		if !hasPos || !hasNeg {
			return errVal("#NUM!"), true
		}
		x := 1.0 / (1.0 + guess)
		for iter := 0; iter < 100; iter++ {
			var s, ds, scale float64
			for i := len(cfs) - 1; i >= 0; i-- {
				c := cfs[i]
				ds = ds*x + s
				s = s*x + c
				scale = scale*math.Abs(x) + math.Abs(c)
			}
			if ds == 0 {
				if s == 0 && x > 0 {
					return evalVal{kind: evalNum, num: 1.0/x - 1.0}, true
				}
				return errVal("#NUM!"), true
			}
			next := x - s/ds
			if !isFiniteFloat(next) {
				return errVal("#NUM!"), true
			}
			if math.Abs(next-x) < 1e-8 && isFiniteFloat(scale) && math.Abs(s) <= 1e-12*scale {
				if next <= 0 {
					return errVal("#NUM!"), true
				}
				return evalVal{kind: evalNum, num: 1.0/next - 1.0}, true
			}
			x = next
		}
		return errVal("#NUM!"), true

	case "NPV":
		if len(args) < 2 || args[0].isRange {
			return evalVal{}, false
		}
		rate, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		if rate <= -1 {
			return errVal("#DIV/0!"), true
		}
		cfs, e2 := p.collectNumericArgs(args[1:])
		if e2 != "" {
			return errVal(e2), true
		}
		npv := 0.0
		for i, cf := range cfs {
			npv += cf / math.Pow(1+rate, float64(i+1))
		}
		return evalVal{kind: evalNum, num: npv}, true

	case "SLN":
		if len(args) != 3 {
			return evalVal{}, false
		}
		cost, e1 := args[0].val.asMathFloat()
		salvage, e2 := args[1].val.asMathFloat()
		life, e3 := args[2].val.asMathFloat()
		if e1 != "" || e2 != "" || e3 != "" {
			return errVal("#VALUE!"), true
		}
		if life == 0 {
			return errVal("#DIV/0!"), true
		}
		return evalVal{kind: evalNum, num: (cost - salvage) / life}, true

	case "SYD":
		if len(args) != 4 {
			return evalVal{}, false
		}
		cost, e1 := args[0].val.asMathFloat()
		salvage, e2 := args[1].val.asMathFloat()
		life, e3 := args[2].val.asMathFloat()
		per, e4 := args[3].val.asMathFloat()
		if e1 != "" || e2 != "" || e3 != "" || e4 != "" {
			return errVal("#VALUE!"), true
		}
		if life <= 0 || per <= 0 || per > life {
			return errVal("#NUM!"), true
		}
		return evalVal{kind: evalNum, num: ((cost - salvage) * (life - per + 1) * 2) / (life * (life + 1))}, true
	case "RATE":
		return p.evalRateFunc(args)
	}
	return evalVal{}, false
}

func (p *formulaParser) collectHolidaySet(arg funcArgItem) (map[int64]bool, string) {
	hol := make(map[int64]bool)
	if !arg.isRange {
		if arg.val.kind == evalErr {
			return nil, arg.val.str
		}
		if arg.val.kind == evalBlank {
			return hol, ""
		}
		f, e := arg.val.asMathFloat()
		if e != "" {
			return nil, e
		}
		hol[int64(math.Floor(f))] = true
		return hol, ""
	}
	for r := arg.r1; r <= arg.r2; r++ {
		for c := arg.c1; c <= arg.c2; c++ {
			v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth)
			if !ok || v.kind == evalBlank {
				continue
			}
			if v.kind == evalErr {
				return nil, v.str
			}
			f, e := v.asMathFloat()
			if e != "" {
				return nil, e
			}
			hol[int64(math.Floor(f))] = true
		}
	}
	return hol, ""
}

func isLeapGregorian(y int) bool {
	return (y%4 == 0 && y%100 != 0) || y%400 == 0
}

func isLastDayOfFeb(t time.Time) bool {
	if t.Month() != time.February {
		return false
	}
	last := 28
	if isLeapGregorian(t.Year()) {
		last = 29
	}
	return t.Day() == last
}

func calcYearFrac(s, e float64, ts, te time.Time, basis int, date1904 bool) float64 {
	y1, m1, d1 := ts.Year(), int(ts.Month()), ts.Day()
	y2, m2, d2 := te.Year(), int(te.Month()), te.Day()
	switch basis {
	case 0: // US / NASD 30/360
		start30 := d1 >= 30
		if isLastDayOfFeb(ts) && isLastDayOfFeb(te) {
			d2 = 30
		}
		if isLastDayOfFeb(ts) || d1 == 31 {
			d1 = 30
		}
		if start30 && d2 == 31 {
			d2 = 30
		}
		return float64((y2-y1)*360+(m2-m1)*30+(d2-d1)) / 360.0
	case 1: // Actual / actual
		withinYear := (y1 == y2) || (y2 == y1+1 && (m1 > m2 || (m1 == m2 && d1 >= d2)))
		if withinYear {
			denom := 365.0
			if y1 == y2 {
				if isLeapGregorian(y1) {
					denom = 366.0
				}
			} else {
				// Check if Feb 29 falls in [s, e] inclusive
				for _, yy := range []int{y1, y2} {
					if isLeapGregorian(yy) {
						feb29 := TimeToSerial(time.Date(yy, time.February, 29, 0, 0, 0, 0, time.UTC), date1904)
						if feb29 >= s && feb29 <= e {
							denom = 366.0
							break
						}
					}
				}
			}
			return (e - s) / denom
		}
		years := float64(y2 - y1 + 1)
		span := TimeToSerial(time.Date(y2+1, time.January, 1, 0, 0, 0, 0, time.UTC), date1904) -
			TimeToSerial(time.Date(y1, time.January, 1, 0, 0, 0, 0, time.UTC), date1904)
		return (e - s) / (span / years)
	case 2: // Actual / 360
		return (e - s) / 360.0
	case 3: // Actual / 365
		return (e - s) / 365.0
	default: // Basis 4: European 30/360
		if d1 > 30 {
			d1 = 30
		}
		if d2 > 30 {
			d2 = 30
		}
		return float64((y2-y1)*360+(m2-m1)*30+(d2-d1)) / 360.0
	}
}

func tvmPMT(rate, nper, pv, fv float64, typ int) float64 {
	if rate == 0 {
		return -(pv + fv) / nper
	}
	m := math.Expm1(nper * math.Log1p(rate))
	pow := 1.0 + m
	return -(rate * (pv*pow + fv)) / ((1.0 + rate*float64(typ)) * m)
}

func tvmFV(rate, nper, pmt, pv float64, typ int) float64 {
	if rate == 0 {
		return -(pv + pmt*nper)
	}
	m := math.Expm1(nper * math.Log1p(rate))
	pow := 1.0 + m
	return -(pv*pow + pmt*(1.0+rate*float64(typ))*(m/rate))
}

func (p *formulaParser) lookupArgGrid(arg funcArgItem) (rows, cols int, isRng bool, get func(dr, dc int) evalVal, ok bool) {
	if arg.isRange {
		ars := arg.allAreas()
		if len(ars) != 1 {
			return 0, 0, false, nil, false
		}
		a := ars[0]
		nRows := a.r2 - a.r1 + 1
		nCols := a.c2 - a.c1 + 1
		if nRows <= 0 || nCols <= 0 {
			return 0, 0, false, nil, false
		}
		return nRows, nCols, true, func(dr, dc int) evalVal {
			v, okC := p.ctx.resolveCell(a.sheetIdx, a.r1+dr, a.c1+dc, p.depth)
			if !okC {
				return evalVal{kind: evalBlank}
			}
			return v
		}, true
	}
	if arg.val.kind == evalArr && arg.val.arr != nil && arg.val.arr.rows > 0 && arg.val.arr.cols > 0 {
		arr := arg.val.arr
		return arr.rows, arr.cols, false, func(dr, dc int) evalVal {
			return arr.data[dr*arr.cols+dc]
		}, true
	}
	return 0, 0, false, nil, false
}

func (p *formulaParser) argAsArray(arg funcArgItem) (rows, cols int, data []evalVal, errCode string) {
	if !arg.ok {
		return 0, 0, nil, "#VALUE!"
	}
	if arg.isRange {
		ars := arg.allAreas()
		if len(ars) != 1 {
			return 0, 0, nil, "#VALUE!"
		}
		a := ars[0]
		nRows := a.r2 - a.r1 + 1
		nCols := a.c2 - a.c1 + 1
		if nRows <= 0 || nCols <= 0 || nRows*nCols > 100_000 {
			return 0, 0, nil, "#NUM!"
		}
		out := make([]evalVal, nRows*nCols)
		for dr := 0; dr < nRows; dr++ {
			for dc := 0; dc < nCols; dc++ {
				v, ok := p.ctx.resolveCell(a.sheetIdx, a.r1+dr, a.c1+dc, p.depth)
				if !ok {
					v = evalVal{kind: evalBlank}
				}
				out[dr*nCols+dc] = v
			}
		}
		return nRows, nCols, out, ""
	}
	if arg.val.kind == evalErr {
		return 0, 0, nil, arg.val.str
	}
	if arg.val.kind == evalArr && arg.val.arr != nil {
		return arg.val.arr.rows, arg.val.arr.cols, arg.val.arr.data, ""
	}
	return 1, 1, []evalVal{arg.val}, ""
}

func transposeGrid(rows, cols int, data []evalVal) (int, int, []evalVal) {
	out := make([]evalVal, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			out[c*rows+r] = data[r*cols+c]
		}
	}
	return cols, rows, out
}

func dynSortTypeRank(v evalVal) int {
	switch v.kind {
	case evalNum:
		if v.isBool {
			return 2
		}
		return 0
	case evalStr:
		return 1
	case evalErr:
		return 3
	default:
		return 4
	}
}

func dynSortCompare(a, b evalVal, order int) int {
	aBlank := a.kind == evalBlank
	bBlank := b.kind == evalBlank
	if aBlank && bBlank {
		return 0
	}
	// Empty cells always sort LAST regardless of ascending/descending order.
	if aBlank {
		return 1
	}
	if bBlank {
		return -1
	}
	ra, rb := dynSortTypeRank(a), dynSortTypeRank(b)
	var c int
	if ra != rb {
		if ra < rb {
			c = -1
		} else {
			c = 1
		}
	} else {
		switch ra {
		case 0:
			if a.num < b.num {
				c = -1
			} else if a.num > b.num {
				c = 1
			}
		case 1:
			la, lb := strings.ToLower(a.str), strings.ToLower(b.str)
			if la < lb {
				c = -1
			} else if la > lb {
				c = 1
			}
		case 2:
			ba, bb := a.num != 0, b.num != 0
			if !ba && bb {
				c = -1
			} else if ba && !bb {
				c = 1
			}
		case 3:
			c = 0 // all errors compare equal in Excel sort order
		}
	}
	if order < 0 {
		return -c
	}
	return c
}

func dynSortKeyList(p *formulaParser, arg funcArgItem) ([]int, string) {
	_, _, data, e := p.argAsArray(arg)
	if e != "" {
		return nil, e
	}
	out := make([]int, len(data))
	for i, v := range data {
		if v.kind == evalErr {
			return nil, v.str
		}
		n, em := v.asMathFloat()
		if em != "" || !isFiniteFloat(n) || math.Abs(n) > 1e15 {
			return nil, "#VALUE!"
		}
		out[i] = int(math.Trunc(n))
	}
	return out, ""
}

func dynUniqueCellKey(v evalVal) string {
	switch v.kind {
	case evalBlank:
		return "e"
	case evalNum:
		if v.isBool {
			if v.num != 0 {
				return "b1"
			}
			return "b0"
		}
		n := v.num
		if n == 0 {
			n = 0
		}
		return "n" + strconv.FormatUint(math.Float64bits(n), 16)
	case evalStr:
		return "t" + strings.ToLower(v.str)
	case evalErr:
		return "x" + strings.ToUpper(v.str)
	default:
		return "e"
	}
}

func (p *formulaParser) evalDynamicArrayFunc(fn string, args []funcArgItem) (evalVal, bool) {
	for _, a := range args {
		if !a.ok {
			return evalVal{}, false
		}
	}
	switch fn {
	case "SEQUENCE":
		if len(args) < 1 || len(args) > 4 {
			return evalVal{}, false
		}
		for i := range args {
			if args[i].isRange {
				return evalVal{}, false
			}
			if args[i].val.kind == evalErr {
				return args[i].val, true
			}
		}
		rf, e1 := args[0].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		cf := 1.0
		if len(args) >= 2 && args[1].val.kind != evalBlank {
			var e2 string
			cf, e2 = args[1].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
		}
		if !isFiniteFloat(rf) || !isFiniteFloat(cf) || rf < 0 || cf < 0 {
			return errVal("#VALUE!"), true
		}
		r := int(math.Trunc(rf))
		c := int(math.Trunc(cf))
		if r == 0 || c == 0 {
			return errVal("#CALC!"), true
		}
		if r > MaxRows || c > MaxCols || r*c > 100_000 {
			return errVal("#NUM!"), true
		}
		start := 1.0
		if len(args) >= 3 && args[2].val.kind != evalBlank {
			var e3 string
			start, e3 = args[2].val.asMathFloat()
			if e3 != "" {
				return errVal(e3), true
			}
		}
		step := 1.0
		if len(args) >= 4 && args[3].val.kind != evalBlank {
			var e4 string
			step, e4 = args[3].val.asMathFloat()
			if e4 != "" {
				return errVal(e4), true
			}
		}
		data := make([]evalVal, r*c)
		for i := range data {
			val := start + step*float64(i)
			if !isFiniteFloat(val) {
				data[i] = errVal("#NUM!")
			} else {
				if val == 0 {
					val = 0
				}
				data[i] = evalVal{kind: evalNum, num: val}
			}
		}
		if r == 1 && c == 1 {
			return data[0], true
		}
		return arrVal(r, c, data), true

	case "FILTER":
		if len(args) < 2 || len(args) > 3 {
			return evalVal{}, false
		}
		aR, aC, aData, eA := p.argAsArray(args[0])
		if eA != "" {
			return errVal(eA), true
		}
		iR, iC, iData, eI := p.argAsArray(args[1])
		if eI != "" {
			return errVal(eI), true
		}
		keepRows := iC == 1 && iR == aR
		keepCols := !keepRows && iR == 1 && iC == aC
		if !keepRows && !keepCols {
			return errVal("#VALUE!"), true
		}
		flags := make([]bool, len(iData))
		for idx, iv := range iData {
			switch iv.kind {
			case evalErr:
				return iv, true
			case evalBlank:
				flags[idx] = false
			case evalStr:
				return errVal("#VALUE!"), true
			case evalNum:
				flags[idx] = iv.num != 0
			default:
				return errVal("#VALUE!"), true
			}
		}
		var out []evalVal
		var outR, outC int
		if keepRows {
			outC = aC
			for r := 0; r < aR; r++ {
				if flags[r] {
					out = append(out, aData[r*aC:(r+1)*aC]...)
					outR++
				}
			}
		} else {
			var keepIdx []int
			for c := 0; c < aC; c++ {
				if flags[c] {
					keepIdx = append(keepIdx, c)
				}
			}
			outR = aR
			outC = len(keepIdx)
			if outC > 0 {
				out = make([]evalVal, 0, outR*outC)
				for r := 0; r < aR; r++ {
					for _, c := range keepIdx {
						out = append(out, aData[r*aC+c])
					}
				}
			}
		}
		if outR == 0 || outC == 0 || len(out) == 0 {
			if len(args) == 3 && (args[2].isRange || args[2].val.kind != evalBlank) {
				if args[2].isRange || args[2].val.kind == evalArr {
					er, ec, ed, ee := p.argAsArray(args[2])
					if ee != "" {
						return errVal(ee), true
					}
					if er == 1 && ec == 1 {
						return ed[0], true
					}
					return arrVal(er, ec, ed), true
				}
				return args[2].val, true
			}
			return errVal("#CALC!"), true
		}
		if outR*outC > 100_000 {
			return errVal("#NUM!"), true
		}
		if outR == 1 && outC == 1 {
			return out[0], true
		}
		return arrVal(outR, outC, out), true

	case "SORT":
		if len(args) < 1 || len(args) > 4 {
			return evalVal{}, false
		}
		nR, nC, data, eA := p.argAsArray(args[0])
		if eA != "" {
			return errVal(eA), true
		}
		byCol := false
		if len(args) >= 4 && args[3].val.kind != evalBlank {
			b, eb := args[3].val.asMathFloat()
			if eb != "" {
				return errVal(eb), true
			}
			byCol = b != 0
		}
		if byCol {
			nR, nC, data = transposeGrid(nR, nC, data)
		}
		indices := []int{1}
		if len(args) >= 2 && (args[1].isRange || args[1].val.kind != evalBlank) {
			var ei string
			indices, ei = dynSortKeyList(p, args[1])
			if ei != "" {
				return errVal(ei), true
			}
		}
		orders := []int{1}
		if len(args) >= 3 && (args[2].isRange || args[2].val.kind != evalBlank) {
			var eo string
			orders, eo = dynSortKeyList(p, args[2])
			if eo != "" {
				return errVal(eo), true
			}
		}
		if len(indices) == 0 {
			return errVal("#VALUE!"), true
		}
		for _, idx := range indices {
			if idx < 1 || idx > nC {
				return errVal("#VALUE!"), true
			}
		}
		for _, ord := range orders {
			if ord != 1 && ord != -1 {
				return errVal("#VALUE!"), true
			}
		}
		if len(orders) > 1 && len(orders) != len(indices) {
			return errVal("#VALUE!"), true
		}
		type keySpec struct{ col, ord int }
		seenCol := make(map[int]bool, len(indices))
		specs := make([]keySpec, 0, len(indices))
		for k, idx := range indices {
			if seenCol[idx] {
				continue
			}
			seenCol[idx] = true
			ord := orders[0]
			if len(orders) > 1 {
				ord = orders[k]
			}
			specs = append(specs, keySpec{col: idx - 1, ord: ord})
		}
		perm := make([]int, nR)
		for r := range perm {
			perm[r] = r
		}
		sort.SliceStable(perm, func(i, j int) bool {
			ri, rj := perm[i], perm[j]
			for _, sp := range specs {
				if cmp := dynSortCompare(data[ri*nC+sp.col], data[rj*nC+sp.col], sp.ord); cmp != 0 {
					return cmp < 0
				}
			}
			return false
		})
		out := make([]evalVal, len(data))
		for r, srcR := range perm {
			copy(out[r*nC:(r+1)*nC], data[srcR*nC:(srcR+1)*nC])
		}
		if byCol {
			nR, nC, out = transposeGrid(nR, nC, out)
		}
		if nR == 1 && nC == 1 {
			return out[0], true
		}
		return arrVal(nR, nC, out), true

	case "SORTBY":
		if len(args) < 2 {
			return evalVal{}, false
		}
		nR, nC, data, eA := p.argAsArray(args[0])
		if eA != "" {
			return errVal(eA), true
		}
		type byKey struct {
			data []evalVal
			ord  int
		}
		var keys []byKey
		var byRows bool
		for i := 1; i < len(args); i += 2 {
			kr, kc, kData, ek := p.argAsArray(args[i])
			if ek != "" {
				return errVal(ek), true
			}
			ord := 1
			if i+1 < len(args) && args[i+1].val.kind != evalBlank {
				if args[i+1].isRange || args[i+1].val.kind == evalArr {
					return errVal("#VALUE!"), true
				}
				of, eo := args[i+1].val.asMathFloat()
				if eo != "" {
					return errVal(eo), true
				}
				ord = int(math.Trunc(of))
				if ord != 1 && ord != -1 {
					return errVal("#VALUE!"), true
				}
			}
			if len(keys) == 0 {
				if kc == 1 && kr == nR {
					byRows = true
				} else if kr == 1 && kc == nC {
					byRows = false
				} else {
					return errVal("#VALUE!"), true
				}
			} else {
				if byRows && !(kc == 1 && kr == nR) {
					return errVal("#VALUE!"), true
				}
				if !byRows && !(kr == 1 && kc == nC) {
					return errVal("#VALUE!"), true
				}
			}
			keys = append(keys, byKey{data: kData, ord: ord})
		}
		if !byRows {
			nR, nC, data = transposeGrid(nR, nC, data)
		}
		perm := make([]int, nR)
		for r := range perm {
			perm[r] = r
		}
		sort.SliceStable(perm, func(i, j int) bool {
			ri, rj := perm[i], perm[j]
			for _, ks := range keys {
				if cmp := dynSortCompare(ks.data[ri], ks.data[rj], ks.ord); cmp != 0 {
					return cmp < 0
				}
			}
			return false
		})
		out := make([]evalVal, len(data))
		for r, srcR := range perm {
			copy(out[r*nC:(r+1)*nC], data[srcR*nC:(srcR+1)*nC])
		}
		if !byRows {
			nR, nC, out = transposeGrid(nR, nC, out)
		}
		if nR == 1 && nC == 1 {
			return out[0], true
		}
		return arrVal(nR, nC, out), true

	case "UNIQUE":
		if len(args) < 1 || len(args) > 3 {
			return evalVal{}, false
		}
		nR, nC, data, eA := p.argAsArray(args[0])
		if eA != "" {
			return errVal(eA), true
		}
		byCol := false
		if len(args) >= 2 && args[1].val.kind != evalBlank {
			b, eb := args[1].val.asMathFloat()
			if eb != "" {
				return errVal(eb), true
			}
			byCol = b != 0
		}
		once := false
		if len(args) >= 3 && args[2].val.kind != evalBlank {
			o, eo := args[2].val.asMathFloat()
			if eo != "" {
				return errVal(eo), true
			}
			once = o != 0
		}
		if byCol {
			nR, nC, data = transposeGrid(nR, nC, data)
		}
		rowKeys := make([]string, nR)
		counts := make(map[string]int, nR)
		var keyBuf strings.Builder
		for r := 0; r < nR; r++ {
			keyBuf.Reset()
			for c := 0; c < nC; c++ {
				ck := dynUniqueCellKey(data[r*nC+c])
				keyBuf.WriteString(strconv.Itoa(len(ck)))
				keyBuf.WriteByte(':')
				keyBuf.WriteString(ck)
			}
			rk := keyBuf.String()
			rowKeys[r] = rk
			counts[rk]++
		}
		seen := make(map[string]bool, nR)
		var out []evalVal
		outR := 0
		for r := 0; r < nR; r++ {
			rk := rowKeys[r]
			if once {
				if counts[rk] != 1 {
					continue
				}
			} else {
				if seen[rk] {
					continue
				}
				seen[rk] = true
			}
			out = append(out, data[r*nC:(r+1)*nC]...)
			outR++
		}
		if outR == 0 {
			return errVal("#CALC!"), true
		}
		if byCol {
			outR, nC, out = transposeGrid(outR, nC, out)
		}
		if outR == 1 && nC == 1 {
			return out[0], true
		}
		return arrVal(outR, nC, out), true
	}
	return evalVal{}, false
}

func (p *formulaParser) evalTextSplit(args []funcArgItem) (evalVal, bool) {
	if len(args) < 2 || len(args) > 6 || args[0].isRange {
		return evalVal{}, false
	}
	if args[0].val.kind == evalErr {
		return args[0].val, true
	}
	text := args[0].val.asString()

	readDelims := func(arg funcArgItem) ([]string, string) {
		_, _, data, e := p.argAsArray(arg)
		if e != "" {
			return nil, e
		}
		var out []string
		for _, v := range data {
			if v.kind == evalErr {
				return nil, v.str
			}
			if s := v.asString(); s != "" {
				out = append(out, s)
			}
		}
		return out, ""
	}
	colDelims, eC := readDelims(args[1])
	if eC != "" {
		return errVal(eC), true
	}
	var rowDelims []string
	if len(args) >= 3 && (args[2].isRange || args[2].val.kind != evalBlank) {
		var eR string
		rowDelims, eR = readDelims(args[2])
		if eR != "" {
			return errVal(eR), true
		}
	}
	if len(colDelims) == 0 && len(rowDelims) == 0 {
		return errVal("#VALUE!"), true
	}
	ignoreEmpty := false
	if len(args) >= 4 && args[3].val.kind != evalBlank {
		ig, eIg := args[3].val.asMathFloat()
		if eIg != "" {
			return errVal(eIg), true
		}
		ignoreEmpty = ig != 0
	}
	matchMode := 0
	if len(args) >= 5 && args[4].val.kind != evalBlank {
		mm, em := args[4].val.asMathFloat()
		if em != "" {
			return errVal(em), true
		}
		matchMode = int(math.Trunc(mm))
		if matchMode != 0 && matchMode != 1 {
			return errVal("#VALUE!"), true
		}
	}
	padVal := errVal("#N/A")
	if len(args) >= 6 && args[5].val.kind != evalBlank {
		padVal = args[5].val.scalar()
	}

	splitAxis := func(s string, delims []string) []string {
		if len(delims) == 0 {
			return []string{s}
		}
		// Sort delimiters longest-first so "--" wins over "-" at the same offset.
		sorted := make([]string, len(delims))
		copy(sorted, delims)
		sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
		var sCmp string
		var dCmp []string
		if matchMode == 1 {
			sCmp = strings.ToLower(s)
			dCmp = make([]string, len(sorted))
			for i, d := range sorted {
				dCmp[i] = strings.ToLower(d)
			}
		} else {
			sCmp = s
			dCmp = sorted
		}
		// Iterate by rune offset in s so we never split mid-UTF8 rune when lengths match.
		var parts []string
		start := 0
		for pos := 0; pos < len(s); {
			matched := false
			for i, dc := range dCmp {
				dLen := len(sorted[i])
				if pos+dLen <= len(s) && strings.HasPrefix(sCmp[pos:], dc) {
					parts = append(parts, s[start:pos])
					pos += dLen
					start = pos
					matched = true
					break
				}
			}
			if !matched {
				_, w := utf8.DecodeRuneInString(s[pos:])
				if w <= 0 {
					w = 1
				}
				pos += w
			}
		}
		parts = append(parts, s[start:])
		return parts
	}

	rawRows := splitAxis(text, rowDelims)
	var rows [][]string
	maxCols := 1
	for _, rr := range rawRows {
		if ignoreEmpty && rr == "" {
			continue
		}
		cols := splitAxis(rr, colDelims)
		if ignoreEmpty {
			kept := cols[:0]
			for _, c := range cols {
				if c != "" {
					kept = append(kept, c)
				}
			}
			cols = kept
			if len(cols) == 0 {
				continue
			}
		}
		if len(cols) > maxCols {
			maxCols = len(cols)
		}
		rows = append(rows, cols)
	}
	if len(rows) == 0 {
		return errVal("#CALC!"), true
	}
	if len(rows)*maxCols > 100_000 {
		return errVal("#NUM!"), true
	}
	out := make([]evalVal, len(rows)*maxCols)
	for r, cols := range rows {
		for c := 0; c < maxCols; c++ {
			if c < len(cols) {
				out[r*maxCols+c] = evalVal{kind: evalStr, str: cols[c]}
			} else {
				out[r*maxCols+c] = padVal
			}
		}
	}
	if len(rows) == 1 && maxCols == 1 {
		return out[0], true
	}
	return arrVal(len(rows), maxCols, out), true
}

func (p *formulaParser) evalRateFunc(args []funcArgItem) (evalVal, bool) {
	if len(args) < 3 || len(args) > 6 {
		return evalVal{}, false
	}
	nper, e1 := args[0].val.asMathFloat()
	pmt, e2 := args[1].val.asMathFloat()
	pv, e3 := args[2].val.asMathFloat()
	if e1 != "" || e2 != "" || e3 != "" {
		return errVal("#VALUE!"), true
	}
	fv := 0.0
	if len(args) >= 4 && args[3].val.kind != evalBlank {
		var e4 string
		fv, e4 = args[3].val.asMathFloat()
		if e4 != "" {
			return errVal(e4), true
		}
	}
	typ := 0.0
	if len(args) >= 5 && args[4].val.kind != evalBlank {
		tVal, e5 := args[4].val.asMathFloat()
		if e5 != "" {
			return errVal(e5), true
		}
		if tVal != 0 {
			typ = 1.0
		}
	}
	guess := 0.1
	if len(args) == 6 && args[5].val.kind != evalBlank {
		var e6 string
		guess, e6 = args[5].val.asMathFloat()
		if e6 != "" {
			return errVal(e6), true
		}
	}
	if nper <= 0 {
		return errVal("#NUM!"), true
	}
	if guess <= -1.0 {
		return errVal("#VALUE!"), true
	}
	const minPositive = 2.2250738585072014e-308
	flushSubnormal := func(x float64) float64 {
		if math.Abs(x) < minPositive {
			return 0
		}
		return x
	}
	evalEq := func(r float64) (y, size float64, ok bool) {
		if r == 0 {
			y = pv + pmt*nper + fv
			size = math.Abs(pv) + math.Abs(pmt*nper) + math.Abs(fv)
			return y, size, isFiniteFloat(y)
		}
		pow := math.Pow(1+r, nper)
		a := pv * pow
		b := pmt * (1.0/r + typ) * (pow - 1.0)
		y = a + b + fv
		size = math.Abs(a) + math.Abs(b) + math.Abs(fv)
		return y, size, isFiniteFloat(y)
	}
	const tol = 1e-7
	const loose = 1e-4
	nearZero := func(y, size float64) bool {
		return math.Abs(y) < tol || math.Abs(y) <= 1e-12*size
	}
	x0 := guess
	f0, _, ok0 := evalEq(x0)
	if !ok0 {
		return errVal("#NUM!"), true
	}
	x1 := guess - 0.001
	if f0 < 0 {
		x1 = guess + 0.001
	}
	f1, size1, ok1 := evalEq(x1)
	if !ok1 {
		return errVal("#NUM!"), true
	}
	for step := 0; step < 200; step++ {
		den := flushSubnormal(f1 - f0)
		if den == 0 {
			if math.Abs(x1-x0) < tol && nearZero(f1, size1) && x1-tol > -1.0 {
				return evalVal{kind: evalNum, num: x1}, true
			}
			return errVal("#NUM!"), true
		}
		x2 := x1 - flushSubnormal(f1*(x1-x0))/den
		if !isFiniteFloat(x2) {
			return errVal("#NUM!"), true
		}
		f2, size2, ok2 := evalEq(x2)
		if !ok2 {
			return errVal("#NUM!"), true
		}
		if math.Abs(x2-x1) < tol && nearZero(f2, size2) {
			if x2-tol > -1.0 {
				return evalVal{kind: evalNum, num: x2}, true
			}
			return errVal("#NUM!"), true
		}
		x0, f0, x1, f1, size1 = x1, f1, x2, f2, size2
	}
	if math.Abs(x1-x0) < loose && math.Abs(f1) < loose && x1-loose > -1.0 {
		return evalVal{kind: evalNum, num: x1}, true
	}
	return errVal("#NUM!"), true
}
