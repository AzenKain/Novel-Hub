package griddoc

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

func resolveChartReferences(wb *Workbook) {
	if wb == nil || len(wb.Sheets) == 0 {
		return
	}
	hasCharts := false
	for si := range wb.Sheets {
		if len(wb.Sheets[si].Charts) > 0 {
			hasCharts = true
			break
		}
	}
	if !hasCharts {
		return
	}

	sheetByLC := make(map[string]int, len(wb.Sheets))
	cellMaps := make([]map[[2]int]*Cell, len(wb.Sheets))
	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		sheetByLC[strings.ToLower(strings.TrimSpace(sh.Name))] = si
		m := make(map[[2]int]*Cell, len(sh.Rows)*4)
		for ri := range sh.Rows {
			r := &sh.Rows[ri]
			for ci := range r.Cells {
				c := &r.Cells[ci]
				m[[2]int{r.Index, c.Col}] = c
			}
		}
		cellMaps[si] = m
	}

	resolveRefRange := func(formula string, defaultSheet int) (sheetIdx, r1, c1, r2, c2 int, ok bool) {
		raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(formula), "="))
		if raw == "" {
			return 0, 0, 0, 0, 0, false
		}
		// Take first area if comma-separated union.
		sheetIdx = defaultSheet
		rest := raw
		if strings.HasPrefix(rest, "'") {
			i := 1
			var sName strings.Builder
			closed := false
			for i < len(rest) {
				if rest[i] == '\'' {
					if i+1 < len(rest) && rest[i+1] == '\'' {
						sName.WriteByte('\'')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				sName.WriteByte(rest[i])
				i++
			}
			if !closed || i >= len(rest) || rest[i] != '!' {
				return 0, 0, 0, 0, 0, false
			}
			si, exists := sheetByLC[strings.ToLower(strings.TrimSpace(sName.String()))]
			if !exists {
				return 0, 0, 0, 0, 0, false
			}
			sheetIdx = si
			rest = strings.TrimSpace(rest[i+1:])
		} else if bang := strings.IndexByte(rest, '!'); bang > 0 {
			sName := strings.ToLower(strings.TrimSpace(rest[:bang]))
			si, exists := sheetByLC[sName]
			if !exists {
				return 0, 0, 0, 0, 0, false
			}
			sheetIdx = si
			rest = strings.TrimSpace(rest[bang+1:])
		}

		// Strip optional repeated sheet prefix on the right side of `:`, e.g. Sheet1!A1:Sheet1!A5
		if colon := strings.IndexByte(rest, ':'); colon > 0 {
			left := strings.TrimSpace(rest[:colon])
			right := strings.TrimSpace(rest[colon+1:])
			if bang := strings.LastIndexByte(right, '!'); bang >= 0 {
				right = strings.TrimSpace(right[bang+1:])
			}
			r1, c1, ok1 := ParseCellRef(left)
			r2, c2, ok2 := ParseCellRef(right)
			if !ok1 || !ok2 {
				return 0, 0, 0, 0, 0, false
			}
			if r1 > r2 {
				r1, r2 = r2, r1
			}
			if c1 > c2 {
				c1, c2 = c2, c1
			}
			if (r2-r1+1)*(c2-c1+1) > MaxChartPoints {
				return 0, 0, 0, 0, 0, false
			}
			return sheetIdx, r1, c1, r2, c2, true
		}

		r1, c1, ok1 := ParseCellRef(rest)
		if !ok1 {
			return 0, 0, 0, 0, 0, false
		}
		return sheetIdx, r1, c1, r1, c1, true
	}

	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		if len(sh.Charts) == 0 {
			continue
		}
		keptCharts := make([]Chart, 0, len(sh.Charts))
		for ci := range sh.Charts {
			ch := sh.Charts[ci]
			keptSeries := make([]ChartSeries, 0, len(ch.Series))
			for _, ser := range ch.Series {
				if ser.Name == "" && ser.nameFormula != "" {
					if targetSI, r1, c1, _, _, ok := resolveRefRange(ser.nameFormula, si); ok {
						if cell := cellMaps[targetSI][[2]int{r1, c1}]; cell != nil {
							if cell.Display != "" {
								ser.Name = cell.Display
							} else {
								ser.Name = cell.Raw
							}
						}
					}
				}
				if len(ser.Values) == 0 && ser.valFormula != "" {
					if targetSI, r1, c1, r2, c2, ok := resolveRefRange(ser.valFormula, si); ok {
						vals := make([]float64, 0, (r2-r1+1)*(c2-c1+1))
						hasNumeric := false
						for rr := r1; rr <= r2; rr++ {
							for cc := c1; cc <= c2; cc++ {
								cell := cellMaps[targetSI][[2]int{rr, cc}]
								if cell == nil {
									vals = append(vals, 0)
									continue
								}
								switch cell.Type {
								case CellNumber, CellDate:
									if isFiniteFloat(cell.Num) {
										vals = append(vals, cell.Num)
										hasNumeric = true
									} else {
										vals = append(vals, 0)
									}
								default:
									if n, perr := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(cell.Display, ",", "")), 64); perr == nil && isFiniteFloat(n) {
										vals = append(vals, n)
										hasNumeric = true
									} else {
										vals = append(vals, 0)
									}
								}
							}
						}
						if hasNumeric {
							ser.Values = vals
						}
					}
				}
				if len(ch.Categories) == 0 && ser.catFormula != "" {
					if targetSI, r1, c1, r2, c2, ok := resolveRefRange(ser.catFormula, si); ok {
						cats := make([]string, 0, (r2-r1+1)*(c2-c1+1))
						for rr := r1; rr <= r2; rr++ {
							for cc := c1; cc <= c2; cc++ {
								if cell := cellMaps[targetSI][[2]int{rr, cc}]; cell != nil {
									cats = append(cats, cell.Display)
								} else {
									cats = append(cats, "")
								}
							}
						}
						if len(cats) > 0 {
							ch.Categories = cats
						}
					}
				}
				if len(ser.XValues) == 0 && ser.xValFormula != "" {
					if targetSI, r1, c1, r2, c2, ok := resolveRefRange(ser.xValFormula, si); ok {
						xvals := make([]float64, 0, (r2-r1+1)*(c2-c1+1))
						hasNumeric := false
						for rr := r1; rr <= r2; rr++ {
							for cc := c1; cc <= c2; cc++ {
								cell := cellMaps[targetSI][[2]int{rr, cc}]
								if cell != nil && (cell.Type == CellNumber || cell.Type == CellDate) && isFiniteFloat(cell.Num) {
									xvals = append(xvals, cell.Num)
									hasNumeric = true
								} else {
									xvals = append(xvals, 0)
								}
							}
						}
						if hasNumeric {
							ser.XValues = xvals
						}
					}
				}
				if len(ser.Values) > 0 {
					keptSeries = append(keptSeries, ser)
				}
			}
			ch.Series = keptSeries
			if len(ch.Series) > 0 {
				keptCharts = append(keptCharts, ch)
			}
		}
		sh.Charts = keptCharts
	}
}

func applyConditionalFormatting(wb *Workbook) {
	if wb == nil {
		return
	}
	for si := range wb.Sheets {
		sh := &wb.Sheets[si]
		if len(sh.cfRules) == 0 {
			continue
		}
		sort.SliceStable(sh.cfRules, func(i, j int) bool {
			return sh.cfRules[i].Priority < sh.cfRules[j].Priority
		})

		cellMap := make(map[[2]int]*Cell)
		rowsSorted := true
		for ri := range sh.Rows {
			if ri > 0 && sh.Rows[ri].Index <= sh.Rows[ri-1].Index {
				rowsSorted = false
				break
			}
		}
		if !rowsSorted {
			cellMap = make(map[[2]int]*Cell, len(sh.Rows)*4)
			for ri := range sh.Rows {
				r := &sh.Rows[ri]
				for ci := range r.Cells {
					c := &r.Cells[ci]
					cellMap[[2]int{r.Index, c.Col}] = c
				}
			}
		}

		stopped := make(map[*Cell]bool)
		cfOverlays := make(map[*Cell]*dxfStyle)
		var cfOverlayCells []*Cell
		var cfCtx *formulaEvalCtx
		type cfCellCoord struct {
			row, col int
			cell     *Cell
		}
		parseCFNum := func(fml string) (float64, bool) {
			s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fml), "="))
			return parseFiniteFloat(s)
		}
		parseCFStr := func(fml string) string {
			s := strings.TrimSpace(fml)
			if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
				return s[1 : len(s)-1]
			}
			return s
		}

		for _, rule := range sh.cfRules {
			var ranges []MergeRange
			for _, part := range strings.Fields(rule.Sqref) {
				if r1, c1, r2, c2, ok := ParseRangeRef(part); ok {
					ranges = append(ranges, MergeRange{StartRow: r1, StartCol: c1, EndRow: r2, EndCol: c2})
				}
			}
			if len(ranges) == 0 {
				continue
			}

			var allCells []*Cell
			var allCoords []cfCellCoord
			var targetCells []*Cell
			var sortedVals []float64
			firstRow, firstCol := ranges[0].StartRow, ranges[0].StartCol
			for _, rng := range ranges {
				if rng.StartRow < firstRow {
					firstRow = rng.StartRow
				}
				if rng.StartCol < firstCol {
					firstCol = rng.StartCol
				}
				if rowsSorted {
					riStart := sort.Search(len(sh.Rows), func(i int) bool {
						return sh.Rows[i].Index >= rng.StartRow
					})
					for ri := riStart; ri < len(sh.Rows) && sh.Rows[ri].Index <= rng.EndRow; ri++ {
						r := &sh.Rows[ri]
						for ci := range r.Cells {
							c := &r.Cells[ci]
							if c.Col < rng.StartCol || c.Col > rng.EndCol {
								continue
							}
							allCells = append(allCells, c)
							allCoords = append(allCoords, cfCellCoord{row: r.Index, col: c.Col, cell: c})
							if (c.Type != CellNumber && c.Type != CellDate) || !isFiniteFloat(c.Num) {
								continue
							}
							targetCells = append(targetCells, c)
							sortedVals = append(sortedVals, c.Num)
						}
					}
				} else {
					for rr := rng.StartRow; rr <= rng.EndRow; rr++ {
						for cc := rng.StartCol; cc <= rng.EndCol; cc++ {
							c := cellMap[[2]int{rr, cc}]
							if c == nil {
								continue
							}
							allCells = append(allCells, c)
							allCoords = append(allCoords, cfCellCoord{row: rr, col: cc, cell: c})
							if (c.Type != CellNumber && c.Type != CellDate) || !isFiniteFloat(c.Num) {
								continue
							}
							targetCells = append(targetCells, c)
							sortedVals = append(sortedVals, c.Num)
						}
					}
				}
			}
			if len(allCells) == 0 {
				continue
			}
			sort.Float64s(sortedVals)

			applyDxfToCell := func(c *Cell) {
				if rule.DxfID == nil || *rule.DxfID < 0 || *rule.DxfID >= len(wb.dxfs) {
					return
				}
				dxf := wb.dxfs[*rule.DxfID]
				if dxf.FillColor != "" && c.CondBg == "" {
					c.CondBg = dxf.FillColor
				}
				if dxf.FontColor != "" && c.DisplayColor == "" {
					c.DisplayColor = dxf.FontColor
				}
				if dxfHasNonColorFields(dxf) {
					ov, exists := cfOverlays[c]
					if !exists {
						ov = &dxfStyle{}
						cfOverlays[c] = ov
						cfOverlayCells = append(cfOverlayCells, c)
					}
					mergeDxfOverlay(ov, dxf)
				}
				if rule.StopIfTrue {
					stopped[c] = true
				}
			}

			switch rule.RuleType {
			case "dataBar":
				if len(sortedVals) == 0 {
					continue
				}
				minBound := sortedVals[0]
				maxBound := sortedVals[len(sortedVals)-1]
				minType := "min"
				if len(rule.CFVOs) >= 1 {
					minType = strings.ToLower(strings.TrimSpace(rule.CFVOs[0].Type))
					minBound = resolveCFVOThreshold(rule.CFVOs[0], sortedVals, sortedVals[0])
				}
				if len(rule.CFVOs) >= 2 {
					maxBound = resolveCFVOThreshold(rule.CFVOs[1], sortedVals, sortedVals[len(sortedVals)-1])
				}
				color := rule.Color
				if color == "" {
					color = "#638EC6"
				}
				for _, c := range targetCells {
					if c.DataBar != nil {
						continue
					}
					var ratio float64
					if maxBound <= minBound {
						if c.Num > 0 {
							ratio = 1
						} else {
							ratio = 0
						}
					} else if minType == "min" || minType == "" {
						norm := (c.Num - minBound) / (maxBound - minBound)
						ratio = clamp01(0.06 + 0.94*clamp01(norm))
					} else {
						ratio = clamp01((c.Num - minBound) / (maxBound - minBound))
					}
					c.DataBar = &CellDataBar{
						Ratio:     math.Round(ratio*10000) / 10000,
						Color:     color,
						ShowValue: rule.ShowValue,
						Gradient:  rule.Gradient,
					}
				}

			case "colorScale":
				if len(sortedVals) == 0 || len(rule.CFVOs) < 2 || len(rule.Colors) < len(rule.CFVOs) {
					continue
				}
				thresholds := make([]float64, len(rule.CFVOs))
				for i, cfvo := range rule.CFVOs {
					def := sortedVals[0]
					if i == len(rule.CFVOs)-1 {
						def = sortedVals[len(sortedVals)-1]
					} else if i > 0 && len(rule.CFVOs) == 3 {
						def = sortedVals[len(sortedVals)/2]
					}
					thresholds[i] = resolveCFVOThreshold(cfvo, sortedVals, def)
				}
				for _, c := range targetCells {
					if c.CondBg != "" {
						continue
					}
					if hex := interpolateColorScale(c.Num, thresholds, rule.Colors); hex != "" {
						c.CondBg = hex
					}
				}

			case "cellIs":
				if len(rule.Formulas) == 0 {
					continue
				}
				v1, ok1 := parseCFNum(rule.Formulas[0])
				var v2 float64
				var ok2 bool
				if len(rule.Formulas) >= 2 {
					v2, ok2 = parseCFNum(rule.Formulas[1])
				}
				s1 := strings.ToLower(parseCFStr(rule.Formulas[0]))
				for _, c := range allCells {
					if stopped[c] {
						continue
					}
					matched := false
					if ok1 && (c.Type == CellNumber || c.Type == CellDate) {
						switch rule.Operator {
						case "equal":
							matched = c.Num == v1
						case "notEqual":
							matched = c.Num != v1
						case "greaterThan":
							matched = c.Num > v1
						case "greaterThanOrEqual":
							matched = c.Num >= v1
						case "lessThan":
							matched = c.Num < v1
						case "lessThanOrEqual":
							matched = c.Num <= v1
						case "between":
							if ok2 {
								lo, hi := math.Min(v1, v2), math.Max(v1, v2)
								matched = c.Num >= lo && c.Num <= hi
							}
						case "notBetween":
							if ok2 {
								lo, hi := math.Min(v1, v2), math.Max(v1, v2)
								matched = c.Num < lo || c.Num > hi
							}
						}
					} else if s1 != "" {
						dispLow := strings.ToLower(c.Display)
						switch rule.Operator {
						case "equal":
							matched = dispLow == s1
						case "notEqual":
							matched = dispLow != s1
						}
					}
					if matched {
						applyDxfToCell(c)
					}
				}

			case "containsText", "notContainsText", "beginsWith", "endsWith":
				needle := strings.ToLower(rule.Text)
				if needle == "" {
					continue
				}
				for _, c := range allCells {
					if stopped[c] {
						continue
					}
					hay := strings.ToLower(c.Display)
					matched := false
					switch rule.RuleType {
					case "containsText":
						matched = strings.Contains(hay, needle)
					case "notContainsText":
						matched = !strings.Contains(hay, needle)
					case "beginsWith":
						matched = strings.HasPrefix(hay, needle)
					case "endsWith":
						matched = strings.HasSuffix(hay, needle)
					}
					if matched {
						applyDxfToCell(c)
					}
				}

			case "containsBlanks", "notContainsBlanks", "containsErrors", "notContainsErrors":
				for _, c := range allCells {
					if stopped[c] {
						continue
					}
					isBlank := c.Type == CellEmpty || strings.TrimSpace(c.Display) == ""
					isErr := c.Type == CellError
					matched := false
					switch rule.RuleType {
					case "containsBlanks":
						matched = isBlank
					case "notContainsBlanks":
						matched = !isBlank
					case "containsErrors":
						matched = isErr
					case "notContainsErrors":
						matched = !isErr
					}
					if matched {
						applyDxfToCell(c)
					}
				}

			case "duplicateValues", "uniqueValues":
				counts := make(map[string]int, len(allCells))
				for _, c := range allCells {
					key := strings.ToLower(strings.TrimSpace(c.Display))
					if key != "" {
						counts[key]++
					}
				}
				for _, c := range allCells {
					if stopped[c] {
						continue
					}
					key := strings.ToLower(strings.TrimSpace(c.Display))
					if key == "" {
						continue
					}
					cnt := counts[key]
					if (rule.RuleType == "duplicateValues" && cnt > 1) || (rule.RuleType == "uniqueValues" && cnt == 1) {
						applyDxfToCell(c)
					}
				}

			case "top10":
				if len(sortedVals) == 0 {
					continue
				}
				rank := rule.Rank
				if rank <= 0 {
					rank = 10
				}
				nTake := rank
				if rule.Percent {
					nTake = int(math.Floor(float64(len(sortedVals)) * float64(rank) / 100.0))
					if nTake < 1 {
						nTake = 1
					}
				}
				if nTake > len(sortedVals) {
					nTake = len(sortedVals)
				}
				cutoff := sortedVals[len(sortedVals)-nTake]
				if rule.Bottom {
					cutoff = sortedVals[nTake-1]
				}
				for _, c := range targetCells {
					if stopped[c] {
						continue
					}
					matched := c.Num >= cutoff
					if rule.Bottom {
						matched = c.Num <= cutoff
					}
					if matched {
						applyDxfToCell(c)
					}
				}

			case "aboveAverage":
				if len(sortedVals) == 0 {
					continue
				}
				sum := 0.0
				for _, v := range sortedVals {
					sum += v
				}
				nVals := float64(len(sortedVals))
				avg := sum / nVals
				above := true
				if rule.AboveAvg != nil {
					above = *rule.AboveAvg
				}
				threshold := avg
				if rule.StdDev > 0 {
					if len(sortedVals) < 2 {
						continue
					}
					sqDiff := 0.0
					for _, v := range sortedVals {
						d := v - avg
						sqDiff += d * d
					}
					sd := math.Sqrt(sqDiff / (nVals - 1))
					if above {
						threshold = avg + float64(rule.StdDev)*sd
					} else {
						threshold = avg - float64(rule.StdDev)*sd
					}
				}
				for _, c := range targetCells {
					if stopped[c] {
						continue
					}
					var matched bool
					if above {
						if rule.EqualAvg && rule.StdDev == 0 {
							matched = c.Num >= threshold
						} else {
							matched = c.Num > threshold
						}
					} else {
						if rule.EqualAvg && rule.StdDev == 0 {
							matched = c.Num <= threshold
						} else {
							matched = c.Num < threshold
						}
					}
					if matched {
						applyDxfToCell(c)
					}
				}

			case "expression":
				if len(rule.Formulas) == 0 || strings.TrimSpace(rule.Formulas[0]) == "" {
					continue
				}
				if cfCtx == nil {
					cfCtx = newFormulaEvalCtx(wb)
				}
				baseFml := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rule.Formulas[0]), "="))
				for _, entry := range allCoords {
					if stopped[entry.cell] {
						continue
					}
					expr := shiftFormulaA1(baseFml, entry.row-firstRow, entry.col-firstCol)
					v, ok := cfCtx.evalExprAt(expr, si, entry.row, entry.col, 0)
					if !ok {
						continue
					}
					matched := (v.kind == evalNum && v.num != 0) ||
						(v.kind == evalStr && strings.EqualFold(strings.TrimSpace(v.str), "TRUE"))
					if matched {
						applyDxfToCell(entry.cell)
					}
				}

			case "timePeriod":
				if len(targetCells) == 0 {
					continue
				}
				nowUTC := time.Now().UTC()
				todayDate := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
				today := math.Floor(TimeToSerial(todayDate, wb.Date1904))
				weekStart := today - float64(todayDate.Weekday())
				tp := rule.TimePeriod
				if tp == "" {
					tp = "today"
				}
				lastMonDate := todayDate.AddDate(0, -1, 0)
				nextMonDate := todayDate.AddDate(0, 1, 0)
				for _, c := range targetCells {
					if stopped[c] {
						continue
					}
					day := math.Floor(c.Num)
					matched := false
					switch tp {
					case "yesterday":
						matched = day == today-1
					case "today":
						matched = day == today
					case "tomorrow":
						matched = day == today+1
					case "last7Days":
						matched = day > today-7 && day <= today
					case "lastWeek":
						matched = day >= weekStart-7 && day < weekStart
					case "thisWeek":
						matched = day >= weekStart && day < weekStart+7
					case "nextWeek":
						matched = day >= weekStart+7 && day < weekStart+14
					case "lastMonth":
						if ct, okT := SerialToTime(day, wb.Date1904); okT {
							matched = ct.Year() == lastMonDate.Year() && ct.Month() == lastMonDate.Month()
						}
					case "thisMonth":
						if ct, okT := SerialToTime(day, wb.Date1904); okT {
							matched = ct.Year() == todayDate.Year() && ct.Month() == todayDate.Month()
						}
					case "nextMonth":
						if ct, okT := SerialToTime(day, wb.Date1904); okT {
							matched = ct.Year() == nextMonDate.Year() && ct.Month() == nextMonDate.Month()
						}
					}
					if matched {
						applyDxfToCell(c)
					}
				}

			case "iconSet":
				if len(sortedVals) == 0 {
					continue
				}
				set := rule.IconSet
				if set == "" {
					set = "3TrafficLights1"
				}
				k := 3
				if len(set) > 0 && set[0] >= '3' && set[0] <= '5' {
					k = int(set[0] - '0')
				}
				type iconCut struct {
					val float64
					gte bool
				}
				var cuts []iconCut
				switch {
				case len(rule.CFVOs) == k:
					for _, cfvo := range rule.CFVOs[1:] {
						v := resolveCFVOThreshold(cfvo, sortedVals, sortedVals[0])
						gte := cfvo.Gte == nil || *cfvo.Gte
						cuts = append(cuts, iconCut{val: v, gte: gte})
					}
				case len(rule.CFVOs) == k-1:
					for _, cfvo := range rule.CFVOs {
						v := resolveCFVOThreshold(cfvo, sortedVals, sortedVals[0])
						gte := cfvo.Gte == nil || *cfvo.Gte
						cuts = append(cuts, iconCut{val: v, gte: gte})
					}
				default:
					for i := 1; i < k; i++ {
						pct := math.Round(float64(i) * 100.0 / float64(k))
						v := resolveCFVOThreshold(xlsxCFVO{Type: "percent", Val: strconv.FormatFloat(pct, 'f', -1, 64)}, sortedVals, sortedVals[0])
						cuts = append(cuts, iconCut{val: v, gte: true})
					}
				}
				for _, c := range targetCells {
					if c.Icon != nil {
						continue
					}
					idx := 0
					for _, cut := range cuts {
						if (cut.gte && c.Num >= cut.val) || (!cut.gte && c.Num > cut.val) {
							idx++
						}
					}
					if idx >= k {
						idx = k - 1
					}
					if rule.Reverse {
						idx = k - 1 - idx
					}
					c.Icon = &CellIcon{
						Set:       set,
						Index:     idx,
						ShowValue: rule.ShowValue,
					}
				}
			}
		}
		if len(cfOverlayCells) > 0 {
			applyDxfStyleOverlays(wb, cfOverlayCells, cfOverlays)
		}
	}
}

func dxfHasNonColorFields(dxf dxfStyle) bool {
	return dxf.FontName != "" || dxf.FontSize != nil || dxf.Bold != nil || dxf.Italic != nil ||
		dxf.Underline != nil || dxf.Strike != nil || dxf.NumFmt != "" || dxf.HAlign != "" ||
		dxf.VAlign != "" || dxf.WrapText != nil || dxf.Indent != nil || dxf.Rotation != nil ||
		dxf.BorderTop != nil || dxf.BorderRight != nil || dxf.BorderBottom != nil || dxf.BorderLeft != nil
}

func mergeDxfOverlay(dst *dxfStyle, src dxfStyle) {
	if dst.FontName == "" {
		dst.FontName = src.FontName
	}
	if dst.FontSize == nil {
		dst.FontSize = src.FontSize
	}
	if dst.Bold == nil {
		dst.Bold = src.Bold
	}
	if dst.Italic == nil {
		dst.Italic = src.Italic
	}
	if dst.Underline == nil {
		dst.Underline = src.Underline
	}
	if dst.Strike == nil {
		dst.Strike = src.Strike
	}
	if dst.NumFmt == "" {
		dst.NumFmt = src.NumFmt
	}
	if dst.HAlign == "" {
		dst.HAlign = src.HAlign
	}
	if dst.VAlign == "" {
		dst.VAlign = src.VAlign
	}
	if dst.WrapText == nil {
		dst.WrapText = src.WrapText
	}
	if dst.Indent == nil {
		dst.Indent = src.Indent
	}
	if dst.Rotation == nil {
		dst.Rotation = src.Rotation
	}
	if dst.BorderTop == nil {
		dst.BorderTop = src.BorderTop
	}
	if dst.BorderRight == nil {
		dst.BorderRight = src.BorderRight
	}
	if dst.BorderBottom == nil {
		dst.BorderBottom = src.BorderBottom
	}
	if dst.BorderLeft == nil {
		dst.BorderLeft = src.BorderLeft
	}
}

func applyDxfStyleOverlays(wb *Workbook, cells []*Cell, overlays map[*Cell]*dxfStyle) {
	styleKey := func(s Style) string {
		bKey := func(b *BorderSide) string {
			if b == nil {
				return ""
			}
			return b.Style + ":" + b.Color
		}
		return fmt.Sprintf("%s|%s|%.2f|%t|%t|%t|%t|%s|%s|%s|%s|%t|%d|%d|%s|%s|%s|%s",
			s.NumFmt, s.FontName, s.FontSize, s.Bold, s.Italic, s.Underline, s.Strike,
			s.FontColor, s.FillColor, s.HAlign, s.VAlign, s.WrapText, s.Indent, s.Rotation,
			bKey(s.BorderTop), bKey(s.BorderRight), bKey(s.BorderBottom), bKey(s.BorderLeft))
	}
	intern := make(map[string]int, len(wb.Styles))
	for i, s := range wb.Styles {
		intern[styleKey(s)] = i
	}
	for _, c := range cells {
		ov := overlays[c]
		if ov == nil {
			continue
		}
		var base Style
		if c.StyleIdx >= 0 && c.StyleIdx < len(wb.Styles) {
			base = wb.Styles[c.StyleIdx]
		} else {
			base = Style{FontSize: 11}
		}
		if ov.FontName != "" {
			base.FontName = ov.FontName
		}
		if ov.FontSize != nil {
			base.FontSize = *ov.FontSize
		}
		if ov.Bold != nil {
			base.Bold = *ov.Bold
		}
		if ov.Italic != nil {
			base.Italic = *ov.Italic
		}
		if ov.Underline != nil {
			base.Underline = *ov.Underline
		}
		if ov.Strike != nil {
			base.Strike = *ov.Strike
		}
		if ov.NumFmt != "" {
			base.NumFmt = ov.NumFmt
		}
		if ov.HAlign != "" {
			base.HAlign = ov.HAlign
		}
		if ov.VAlign != "" {
			base.VAlign = ov.VAlign
		}
		if ov.WrapText != nil {
			base.WrapText = *ov.WrapText
		}
		if ov.Indent != nil {
			base.Indent = *ov.Indent
		}
		if ov.Rotation != nil {
			base.Rotation = *ov.Rotation
		}
		if ov.BorderTop != nil {
			b := *ov.BorderTop
			base.BorderTop = &b
		}
		if ov.BorderRight != nil {
			b := *ov.BorderRight
			base.BorderRight = &b
		}
		if ov.BorderBottom != nil {
			b := *ov.BorderBottom
			base.BorderBottom = &b
		}
		if ov.BorderLeft != nil {
			b := *ov.BorderLeft
			base.BorderLeft = &b
		}
		k := styleKey(base)
		idx, ok := intern[k]
		if !ok {
			idx = len(wb.Styles)
			wb.Styles = append(wb.Styles, base)
			intern[k] = idx
		}
		c.StyleIdx = idx
		if ov.NumFmt != "" && (c.Type == CellNumber || c.Type == CellDate) {
			if IsDateFormat(ov.NumFmt) {
				c.Type = CellDate
			}
			disp, dCol := FormatCellValue(c, ov.NumFmt, wb.Date1904)
			c.Display = disp
			if c.DisplayColor == "" && dCol != "" {
				c.DisplayColor = dCol
			}
		}
	}
}

func resolveCFVOThreshold(cfvo xlsxCFVO, sortedVals []float64, fallback float64) float64 {
	if len(sortedVals) == 0 {
		return fallback
	}
	minV := sortedVals[0]
	maxV := sortedVals[len(sortedVals)-1]
	switch strings.ToLower(strings.TrimSpace(cfvo.Type)) {
	case "min", "automin":
		return minV
	case "max", "automax":
		return maxV
	case "num":
		if v, ok := parseFiniteFloat(cfvo.Val); ok {
			return v
		}
	case "percent":
		if p, ok := parseFiniteFloat(cfvo.Val); ok {
			p = math.Max(0, math.Min(100, p))
			return minV + (p/100.0)*(maxV-minV)
		}
	case "percentile":
		if p, ok := parseFiniteFloat(cfvo.Val); ok {
			p = math.Max(0, math.Min(100, p))
			if len(sortedVals) == 1 {
				return sortedVals[0]
			}
			pos := (p / 100.0) * float64(len(sortedVals)-1)
			lo := int(math.Floor(pos))
			hi := int(math.Ceil(pos))
			frac := pos - float64(lo)
			return sortedVals[lo]*(1-frac) + sortedVals[hi]*frac
		}
	}
	return fallback
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func parseRGBHex(hex string) (r, g, b int, ok bool) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int((val >> 16) & 0xFF), int((val >> 8) & 0xFF), int(val & 0xFF), true
}

func interpolateColorScale(val float64, thresholds []float64, colors []string) string {
	n := len(thresholds)
	if n < 2 || len(colors) < n {
		return ""
	}
	if val <= thresholds[0] {
		return colors[0]
	}
	if val >= thresholds[n-1] {
		return colors[n-1]
	}
	for i := 0; i < n-1; i++ {
		if val <= thresholds[i+1] || i == n-2 {
			r1, g1, b1, ok1 := parseRGBHex(colors[i])
			r2, g2, b2, ok2 := parseRGBHex(colors[i+1])
			if !ok1 || !ok2 {
				return colors[i]
			}
			span := thresholds[i+1] - thresholds[i]
			t := 0.0
			if span > 0 {
				t = clamp01((val - thresholds[i]) / span)
			}
			rr := int(math.Round(float64(r1)*(1-t) + float64(r2)*t))
			gg := int(math.Round(float64(g1)*(1-t) + float64(g2)*t))
			bb := int(math.Round(float64(b1)*(1-t) + float64(b2)*t))
			return fmt.Sprintf("#%02X%02X%02X", rr, gg, bb)
		}
	}
	return ""
}
