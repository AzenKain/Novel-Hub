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
		for r := arg.r1; r <= arg.r2; r++ {
			for c := arg.c1; c <= arg.c2; c++ {
				v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth)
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
				if eCode, hasErr := visitVal(arg.val, false); hasErr {
					return errVal(eCode), true
				}
				continue
			}
			var errCode string
			visited, sparseOK := p.ctx.forEachPopulatedCell(arg.sheetIdx, arg.r1, arg.c1, arg.r2, arg.c2, p.depth, func(_, _ int, v evalVal) bool {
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
				totalCells := (arg.r2 - arg.r1 + 1) * (arg.c2 - arg.c1 + 1)
				if totalCells > visited {
					countBlank += totalCells - visited
				}
				continue
			}
			for r := arg.r1; r <= arg.r2; r++ {
				for c := arg.c1; c <= arg.c2; c++ {
					v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth)
					if !ok {
						v = evalVal{kind: evalBlank}
					}
					if eCode, hasErr := visitVal(v, true); hasErr && !ignoreCellErr {
						return errVal(eCode), true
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

	case "VLOOKUP", "HLOOKUP", "XLOOKUP", "INDEX", "MATCH", "ROWS", "COLUMNS":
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
		"CEILING", "FLOOR", "MROUND", "LN", "LOG", "LOG10", "EXP", "PI", "MEDIAN", "LARGE", "SMALL":
		return p.evalMathStats(fn, args)

	case "LEN", "TRIM", "UPPER", "LOWER", "PROPER", "LEFT", "RIGHT", "MID", "FIND", "SEARCH",
		"SUBSTITUTE", "REPLACE", "CONCAT", "CONCATENATE", "TEXTJOIN", "EXACT", "REPT", "VALUE", "TEXT":
		return p.evalText(fn, args)

	case "DATE", "YEAR", "MONTH", "DAY", "WEEKDAY", "EDATE", "EOMONTH":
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
		var hiddenMap map[int]bool
		if skipHidden && arg.sheetIdx >= 0 && arg.sheetIdx < len(p.ctx.wb.Sheets) {
			hiddenMap = p.ctx.wb.Sheets[arg.sheetIdx].HiddenRows
		}
		for r := arg.r1; r <= arg.r2; r++ {
			if hiddenMap != nil && hiddenMap[r] {
				continue
			}
			for c := arg.c1; c <= arg.c2; c++ {
				v, ok := p.ctx.resolveCell(arg.sheetIdx, r, c, p.depth)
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
	hasRange := false
	for _, a := range args {
		if a.isRange {
			rCnt := a.r2 - a.r1 + 1
			cCnt := a.c2 - a.c1 + 1
			if !hasRange {
				rows, cols = rCnt, cCnt
				hasRange = true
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
				if a.isRange {
					var ok bool
					v, ok = p.ctx.resolveCell(a.sheetIdx, a.r1+dr, a.c1+dc, p.depth)
					if !ok {
						v = evalVal{kind: evalBlank}
					}
				} else {
					v = a.val
				}
				if v.kind == evalErr {
					return v, true
				}
				if v.kind == evalNum && !v.isBool {
					prod *= v.num
				} else if v.kind == evalNum && v.isBool && !a.isRange {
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
		if len(args) != 1 || !args[0].isRange {
			return evalVal{}, false
		}
		return evalVal{kind: evalNum, num: float64(args[0].r2 - args[0].r1 + 1)}, true

	case "COLUMNS":
		if len(args) != 1 || !args[0].isRange {
			return evalVal{}, false
		}
		return evalVal{kind: evalNum, num: float64(args[0].c2 - args[0].c1 + 1)}, true

	case "INDEX":
		if len(args) < 2 || len(args) > 3 || !args[0].isRange || args[1].isRange {
			return evalVal{}, false
		}
		rng := args[0]
		rowN, e1 := args[1].val.asMathFloat()
		if e1 != "" {
			return errVal(e1), true
		}
		rIdx := int(math.Trunc(rowN))
		cIdx := 1
		if len(args) == 3 {
			if args[2].isRange {
				return evalVal{}, false
			}
			colN, e2 := args[2].val.asMathFloat()
			if e2 != "" {
				return errVal(e2), true
			}
			cIdx = int(math.Trunc(colN))
		}
		nRows := rng.r2 - rng.r1 + 1
		nCols := rng.c2 - rng.c1 + 1
		if len(args) == 2 && nRows == 1 && nCols > 1 {
			cIdx = rIdx
			rIdx = 1
		}
		if rIdx < 1 || cIdx < 1 {
			return errVal("#VALUE!"), true
		}
		if rIdx > nRows || cIdx > nCols {
			return errVal("#REF!"), true
		}
		v, ok := p.ctx.resolveCell(rng.sheetIdx, rng.r1+rIdx-1, rng.c1+cIdx-1, p.depth)
		if !ok {
			return evalVal{kind: evalBlank}, true
		}
		return v, true

	case "MATCH":
		if len(args) < 2 || len(args) > 3 || args[0].isRange || !args[1].isRange {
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
		rng := args[1]
		nRows := rng.r2 - rng.r1 + 1
		nCols := rng.c2 - rng.c1 + 1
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
		if matchType == 0 {
			idx, usedFast = p.ctx.exactLookupMatch(rng.sheetIdx, rng.r1, rng.c1, rng.r2, rng.c2, byRow, length, args[0].val, true, p.depth)
		}
		if !usedFast {
			getAt := func(i int) evalVal {
				rr, cc := rng.r1+i, rng.c1
				if byRow {
					rr, cc = rng.r1, rng.c1+i
				}
				v, ok := p.ctx.resolveCell(rng.sheetIdx, rr, cc, p.depth)
				if !ok {
					return evalVal{kind: evalBlank}
				}
				return v
			}
			idx = findLookupMatch(args[0].val, length, getAt, matchType, true)
		}
		if idx < 0 {
			return errVal("#N/A"), true
		}
		return evalVal{kind: evalNum, num: float64(idx + 1)}, true

	case "VLOOKUP", "HLOOKUP":
		if len(args) < 3 || len(args) > 4 || args[0].isRange || !args[1].isRange || args[2].isRange {
			return evalVal{}, false
		}
		key := args[0].val
		tbl := args[1]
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
		nRows := tbl.r2 - tbl.r1 + 1
		nCols := tbl.c2 - tbl.c1 + 1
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
			if matchType == 0 {
				idx, usedFast = p.ctx.exactLookupMatch(tbl.sheetIdx, tbl.r1, tbl.c1, tbl.r2, tbl.c1, false, nRows, key, true, p.depth)
			}
			if !usedFast {
				idx = findLookupMatch(key, nRows, func(i int) evalVal {
					v, ok := p.ctx.resolveCell(tbl.sheetIdx, tbl.r1+i, tbl.c1, p.depth)
					if !ok {
						return evalVal{kind: evalBlank}
					}
					return v
				}, matchType, true)
			}
			if idx < 0 {
				return errVal("#N/A"), true
			}
			res, ok := p.ctx.resolveCell(tbl.sheetIdx, tbl.r1+idx, tbl.c1+offset-1, p.depth)
			if !ok {
				return evalVal{kind: evalBlank}, true
			}
			return res, true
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
		if matchType == 0 {
			idx, usedFast = p.ctx.exactLookupMatch(tbl.sheetIdx, tbl.r1, tbl.c1, tbl.r1, tbl.c2, true, nCols, key, true, p.depth)
		}
		if !usedFast {
			idx = findLookupMatch(key, nCols, func(i int) evalVal {
				v, ok := p.ctx.resolveCell(tbl.sheetIdx, tbl.r1, tbl.c1+i, p.depth)
				if !ok {
					return evalVal{kind: evalBlank}
				}
				return v
			}, matchType, true)
		}
		if idx < 0 {
			return errVal("#N/A"), true
		}
		res, ok := p.ctx.resolveCell(tbl.sheetIdx, tbl.r1+offset-1, tbl.c1+idx, p.depth)
		if !ok {
			return evalVal{kind: evalBlank}, true
		}
		return res, true

	case "XLOOKUP":
		if len(args) < 3 || len(args) > 6 || args[0].isRange || !args[1].isRange || !args[2].isRange {
			return evalVal{}, false
		}
		key := args[0].val
		lRng := args[1]
		rRng := args[2]
		lRows := lRng.r2 - lRng.r1 + 1
		lCols := lRng.c2 - lRng.c1 + 1
		rRows := rRng.r2 - rRng.r1 + 1
		rCols := rRng.c2 - rRng.c1 + 1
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
		if matchMode == 0 && searchMode >= 0 {
			idx, usedFast = p.ctx.exactLookupMatch(lRng.sheetIdx, lRng.r1, lRng.c1, lRng.r2, lRng.c2, lCols > 1, length, key, false, p.depth)
		}
		if !usedFast {
			getLookup := func(i int) evalVal {
				rr, cc := lRng.r1+i, lRng.c1
				if lCols > 1 {
					rr, cc = lRng.r1, lRng.c1+i
				}
				v, ok := p.ctx.resolveCell(lRng.sheetIdx, rr, cc, p.depth)
				if !ok {
					return evalVal{kind: evalBlank}
				}
				return v
			}
			idx = findXLookupMatch(key, length, getLookup, matchMode, searchMode)
		}
		if idx < 0 {
			if len(args) >= 4 && args[3].val.kind != evalBlank {
				return args[3].val, true
			}
			return errVal("#N/A"), true
		}
		rr, cc := rRng.r1+idx, rRng.c1
		if lCols > 1 {
			rr, cc = rRng.r1, rRng.c1+idx
		}
		res, ok := p.ctx.resolveCell(rRng.sheetIdx, rr, cc, p.depth)
		if !ok {
			return evalVal{kind: evalBlank}, true
		}
		return res, true
	}
	return evalVal{}, false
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
	}
	return evalVal{}, false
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
		if args[0].val.kind == evalNum {
			return evalVal{kind: evalNum, num: args[0].val.num}, true
		}
		raw := strings.TrimSpace(args[0].val.asString())
		isPct := false
		if strings.HasSuffix(raw, "%") {
			isPct = true
			raw = strings.TrimSpace(strings.TrimSuffix(raw, "%"))
		}
		raw = strings.ReplaceAll(raw, ",", "")
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil || !isFiniteFloat(n) {
			return errVal("#VALUE!"), true
		}
		if isPct {
			n /= 100.0
		}
		return evalVal{kind: evalNum, num: n}, true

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
	}
	return evalVal{}, false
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
			if nper == 0 {
				return errVal("#NUM!"), true
			}
			if rate == 0 {
				return evalVal{kind: evalNum, num: -(v3 + v4) / nper}, true
			}
			pow := math.Pow(1+rate, nper)
			pmt := (rate * (v3*pow + v4)) / ((1 + rate*typ) * (pow - 1))
			return evalVal{kind: evalNum, num: -pmt}, true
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
			pow := math.Pow(1+rate, nper)
			fv := -(v4*pow + v3*(1+rate*typ)*((pow-1)/rate))
			return evalVal{kind: evalNum, num: fv}, true
		}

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
	}
	return evalVal{}, false
}
