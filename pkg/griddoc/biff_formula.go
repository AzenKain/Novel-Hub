package griddoc

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	maxBiffRGCE  = 8192
	maxBiffDepth = 256
)

type biffSupBookInfo struct {
	internal bool
	addin    bool
	names    []string
}

type biffXTI struct {
	book  uint16
	first int16
	last  int16
}

type biffFormulaLinks struct {
	sheets []string
	names  []string
	books  []biffSupBookInfo
	xti    []biffXTI
}

type biffExprNode struct {
	text  string
	depth int
	prec  int // higher binds tighter; 100 = atom/call/paren
}

func biffPushExpr(stack *[]biffExprNode, kidsDepth int, text string, prec int) bool {
	d := kidsDepth + 1
	if d > maxBiffDepth || len(*stack) > maxBiffRGCE {
		return false
	}
	*stack = append(*stack, biffExprNode{text: text, depth: d, prec: prec})
	return true
}

func biffPopExpr(stack *[]biffExprNode, maxKids *int) (biffExprNode, bool) {
	if len(*stack) == 0 {
		return biffExprNode{}, false
	}
	top := (*stack)[len(*stack)-1]
	*stack = (*stack)[:len(*stack)-1]
	if top.depth > *maxKids {
		*maxKids = top.depth
	}
	return top, true
}

func biffPopNExpr(stack *[]biffExprNode, n int, maxKids *int) ([]biffExprNode, bool) {
	if n < 0 || len(*stack) < n {
		return nil, false
	}
	start := len(*stack) - n
	out := make([]biffExprNode, n)
	copy(out, (*stack)[start:])
	*stack = (*stack)[:start]
	for _, node := range out {
		if node.depth > *maxKids {
			*maxKids = node.depth
		}
	}
	return out, true
}

func biffQuoteSheet(name string) string {
	needs := name == ""
	for i := 0; i < len(name) && !needs; i++ {
		c := name[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
			needs = true
		}
	}
	if !needs {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func (l *biffFormulaLinks) sheetPrefix(ixti uint16) (prefix string, deleted bool, ok bool) {
	if l == nil || int(ixti) >= len(l.xti) {
		return "", false, false
	}
	x := l.xti[ixti]
	if int(x.book) >= len(l.books) {
		return "", false, false
	}
	if !l.books[x.book].internal {
		return "", false, false
	}
	if x.first < 0 || x.last < 0 || int(x.first) >= len(l.sheets) || int(x.last) >= len(l.sheets) {
		return "", true, true
	}
	if x.first == x.last {
		return biffQuoteSheet(l.sheets[x.first]) + "!", false, true
	}
	joined := l.sheets[x.first] + ":" + l.sheets[x.last]
	return biffQuoteSheet(joined) + "!", false, true
}

func (l *biffFormulaLinks) externName(ixti uint16, index uint32) (string, bool) {
	if l == nil || int(ixti) >= len(l.xti) {
		return "", false
	}
	x := l.xti[ixti]
	if int(x.book) >= len(l.books) {
		return "", false
	}
	bk := l.books[x.book]
	if !bk.internal && !bk.addin {
		return "", false
	}
	if index == 0 || int(index-1) >= len(bk.names) {
		return "", false
	}
	return bk.names[index-1], true
}

func biffFormatAnchor(row, col int, rowAbs, colAbs bool) string {
	var b strings.Builder
	if colAbs {
		b.WriteByte('$')
	}
	b.WriteString(ColToLetters(col))
	if rowAbs {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(row + 1))
	return b.String()
}

func biffDecodeAnchor(rowRaw uint32, colPacked uint16, baseRow, baseCol int, relative, isBIFF12 bool) (row, col int, rowAbs, colAbs bool) {
	c := int(colPacked & 0x3FFF)
	colRel := (colPacked & 0x4000) != 0
	rowRel := (colPacked & 0x8000) != 0
	if isBIFF12 {
		if relative {
			if rowRel {
				row = int(uint32(baseRow)+rowRaw) & 0xFFFFF
			} else {
				row = int(rowRaw) & 0xFFFFF
			}
			if colRel {
				c = (c + baseCol) & 0x3FFF
			}
		} else {
			row = int(rowRaw) & 0xFFFFF
		}
		return row, c, !rowRel, !colRel
	}
	if relative {
		if rowRel {
			row = int(uint32(baseRow)+rowRaw) & 0xFFFF
		} else {
			row = int(rowRaw) & 0xFFFF
		}
		if colRel {
			c = (c + baseCol) & 0xFF
		} else {
			c &= 0xFF
		}
	} else {
		row = int(rowRaw) & 0xFFFF
		c &= 0xFF
	}
	return row, c, !rowRel, !colRel
}

func biffFormatArea(r0, r1 uint32, c0, c1 uint16, baseRow, baseCol int, relative, isBIFF12 bool) string {
	row0, col0, ra0, ca0 := biffDecodeAnchor(r0, c0, baseRow, baseCol, relative, isBIFF12)
	row1, col1, ra1, ca1 := biffDecodeAnchor(r1, c1, baseRow, baseCol, relative, isBIFF12)
	maxR := 0xFFFF
	maxC := 0xFF
	if isBIFF12 {
		maxR = 0xFFFFF
		maxC = 0x3FFF
	}
	if row0 == 0 && row1 == maxR {
		var b strings.Builder
		if ca0 {
			b.WriteByte('$')
		}
		b.WriteString(ColToLetters(col0))
		b.WriteByte(':')
		if ca1 {
			b.WriteByte('$')
		}
		b.WriteString(ColToLetters(col1))
		return b.String()
	}
	if col0 == 0 && col1 == maxC {
		var b strings.Builder
		if ra0 {
			b.WriteByte('$')
		}
		b.WriteString(strconv.Itoa(row0 + 1))
		b.WriteByte(':')
		if ra1 {
			b.WriteByte('$')
		}
		b.WriteString(strconv.Itoa(row1 + 1))
		return b.String()
	}
	return biffFormatAnchor(row0, col0, ra0, ca0) + ":" + biffFormatAnchor(row1, col1, ra1, ca1)
}

func biffCleanFuncName(name string) string {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if strings.HasPrefix(upper, "_XLFN.") {
		upper = strings.TrimPrefix(upper, "_XLFN.")
	} else if strings.HasPrefix(upper, "_XLWS.") {
		upper = strings.TrimPrefix(upper, "_XLWS.")
	}
	return upper
}

func biffQuoteTextLiteral(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// decompileBIFFFormula converts BIFF8 (isBIFF12=false) or BIFF12 (isBIFF12=true) rgce bytes
// back into an Excel formula string (without leading '='). Returns "" if unsupported or invalid.
func decompileBIFFFormula(rgce, rgcb []byte, baseRow, baseCol int, shared bool, links *biffFormulaLinks, isBIFF12 bool) string {
	if len(rgce) == 0 || len(rgce) > maxBiffRGCE {
		return ""
	}
	pos := 0
	extraPos := 0
	var stack []biffExprNode

	takeExtra := func(n int) ([]byte, bool) {
		if n < 0 || extraPos+n > len(rgcb) {
			return nil, false
		}
		b := rgcb[extraPos : extraPos+n]
		extraPos += n
		return b, true
	}

	take := func(n int) ([]byte, bool) {
		if n < 0 || pos+n > len(rgce) {
			return nil, false
		}
		b := rgce[pos : pos+n]
		pos += n
		return b, true
	}
	takeU8 := func() (byte, bool) {
		if pos >= len(rgce) {
			return 0, false
		}
		v := rgce[pos]
		pos++
		return v, true
	}
	takeU16 := func() (uint16, bool) {
		b, ok := take(2)
		if !ok {
			return 0, false
		}
		return binary.LittleEndian.Uint16(b), true
	}
	takeU32 := func() (uint32, bool) {
		b, ok := take(4)
		if !ok {
			return 0, false
		}
		return binary.LittleEndian.Uint32(b), true
	}
	takeRow := func() (uint32, bool) {
		if isBIFF12 {
			return takeU32()
		}
		r, ok := takeU16()
		return uint32(r), ok
	}

	for pos < len(rgce) {
		ptg, _ := takeU8()
		id := ptg
		if (ptg & 0x60) != 0 {
			id = 0x20 | (ptg & 0x1F)
		}
		var kids int
		switch {
		case id >= 0x03 && id <= 0x11:
			sym, prec := biffBinOpMeta(id)
			b, okB := biffPopExpr(&stack, &kids)
			a, okA := biffPopExpr(&stack, &kids)
			if !okA || !okB {
				return ""
			}
			left, right := a.text, b.text
			if a.prec < prec {
				left = "(" + left + ")"
			}
			if b.prec <= prec && prec < 10 {
				// Preserve grouping on subtraction/division/power when precedence matches or is tighter
				if b.prec < prec || id == 0x04 || id == 0x06 || id == 0x07 {
					right = "(" + right + ")"
				}
			}
			if !biffPushExpr(&stack, kids, left+sym+right, prec) {
				return ""
			}
		case id >= 0x12 && id <= 0x14:
			x, ok := biffPopExpr(&stack, &kids)
			if !ok {
				return ""
			}
			var txt string
			switch id {
			case 0x12:
				if x.prec < 8 {
					txt = "+(" + x.text + ")"
				} else {
					txt = "+" + x.text
				}
			case 0x13:
				if x.prec < 8 {
					txt = "-(" + x.text + ")"
				} else {
					txt = "-" + x.text
				}
			case 0x14:
				if x.prec < 9 {
					txt = "(" + x.text + ")%"
				} else {
					txt = x.text + "%"
				}
			}
			if !biffPushExpr(&stack, kids, txt, 8) {
				return ""
			}
		case id == 0x15: // PtgParen
			x, ok := biffPopExpr(&stack, &kids)
			if !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, "("+x.text+")", 100) {
				return ""
			}
		case id == 0x16: // PtgMissArg
			if !biffPushExpr(&stack, kids, "", 100) {
				return ""
			}
		case id == 0x17: // PtgStr
			var s string
			if isBIFF12 {
				cch, ok := takeU16()
				if !ok {
					return ""
				}
				raw, ok := take(int(cch) * 2)
				if !ok {
					return ""
				}
				u16 := make([]uint16, int(cch))
				for i := 0; i < int(cch); i++ {
					u16[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
				}
				s = string(utf16.Decode(u16))
			} else {
				cch, ok1 := takeU8()
				flags, ok2 := takeU8()
				if !ok1 || !ok2 {
					return ""
				}
				high := (flags & 0x01) != 0
				need := int(cch)
				if high {
					need *= 2
				}
				raw, ok := take(need)
				if !ok {
					return ""
				}
				if high {
					u16 := make([]uint16, int(cch))
					for i := 0; i < int(cch); i++ {
						u16[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
					}
					s = string(utf16.Decode(u16))
				} else {
					s = decodeBIFF8Latin1(raw)
				}
			}
			if !biffPushExpr(&stack, kids, biffQuoteTextLiteral(s), 100) {
				return ""
			}
		case id == 0x19: // PtgAttr
			kind, ok := takeU8()
			if !ok {
				return ""
			}
			if (kind & 0x04) != 0 { // CHOOSE jump table
				nOff, ok := takeU16()
				if !ok {
					return ""
				}
				if _, ok := take((int(nOff) + 1) * 2); !ok {
					return ""
				}
			} else {
				if _, ok := take(2); !ok {
					return ""
				}
			}
			if (kind & 0x10) != 0 { // PtgAttrSum
				x, ok := biffPopExpr(&stack, &kids)
				if !ok {
					return ""
				}
				if !biffPushExpr(&stack, kids, "SUM("+x.text+")", 100) {
					return ""
				}
			}
		case id == 0x1C: // PtgErr
			eCode, ok := takeU8()
			if !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, biffErrorText(eCode), 100) {
				return ""
			}
		case id == 0x1D: // PtgBool
			v, ok := takeU8()
			if !ok {
				return ""
			}
			txt := "FALSE"
			if v != 0 {
				txt = "TRUE"
			}
			if !biffPushExpr(&stack, kids, txt, 100) {
				return ""
			}
		case id == 0x1E: // PtgInt
			v, ok := takeU16()
			if !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, strconv.Itoa(int(v)), 100) {
				return ""
			}
		case id == 0x1F: // PtgNum
			raw, ok := take(8)
			if !ok {
				return ""
			}
			n := math.Float64frombits(binary.LittleEndian.Uint64(raw))
			if !isFiniteFloat(n) {
				return ""
			}
			if !biffPushExpr(&stack, kids, formatGeneralFloat(n), 100) {
				return ""
			}
		case id == 0x20: // PtgArray (BIFF12: 14B placeholder + rgcb; BIFF8: 7B placeholder + rgcb)
			skip := 7
			if isBIFF12 {
				skip = 14
			}
			if _, ok := take(skip); !ok {
				return ""
			}
			arrTxt, ok := parseBiffArrayLiteral(takeExtra, isBIFF12)
			if !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, arrTxt, 100) {
				return ""
			}
		case id == 0x21: // PtgFunc
			iftab, ok := takeU16()
			if !ok {
				return ""
			}
			meta, found := biffFtab[iftab]
			if !found || meta.argc < 0 {
				return ""
			}
			args, ok := biffPopNExpr(&stack, meta.argc, &kids)
			if !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, biffFormatCall(meta.name, args), 100) {
				return ""
			}
		case id == 0x22: // PtgFuncVar
			argc, ok1 := takeU8()
			tab, ok2 := takeU16()
			if !ok1 || !ok2 || (tab&0x8000) != 0 {
				return ""
			}
			args, ok := biffPopNExpr(&stack, int(argc), &kids)
			if !ok {
				return ""
			}
			iftab := tab & 0x7FFF
			var fnName string
			if iftab == 0x00FF {
				if len(args) == 0 {
					return ""
				}
				fnName = biffCleanFuncName(args[0].text)
				args = args[1:]
			} else {
				meta, found := biffFtab[iftab]
				if !found {
					return ""
				}
				fnName = meta.name
			}
			if !biffPushExpr(&stack, kids, biffFormatCall(fnName, args), 100) {
				return ""
			}
		case id == 0x23: // PtgName
			idx, ok := takeU32()
			if !ok || links == nil || idx == 0 || int(idx-1) >= len(links.names) {
				return ""
			}
			if !isBIFF12 && len(rgcb) == 0 && len(links.names[idx-1]) == 0 {
				return ""
			}
			name := links.names[idx-1]
			if name == "" {
				return ""
			}
			if !biffPushExpr(&stack, kids, name, 100) {
				return ""
			}
		case id == 0x24 || id == 0x2C: // PtgRef / PtgRefN
			r, ok1 := takeRow()
			c, ok2 := takeU16()
			if !ok1 || !ok2 {
				return ""
			}
			rel := id == 0x2C || (!isBIFF12 && shared)
			row, col, ra, ca := biffDecodeAnchor(r, c, baseRow, baseCol, rel, isBIFF12)
			if !biffPushExpr(&stack, kids, biffFormatAnchor(row, col, ra, ca), 100) {
				return ""
			}
		case id == 0x25 || id == 0x2D: // PtgArea / PtgAreaN
			r0, ok1 := takeRow()
			r1, ok2 := takeRow()
			c0, ok3 := takeU16()
			c1, ok4 := takeU16()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return ""
			}
			rel := id == 0x2D || (!isBIFF12 && shared)
			if !biffPushExpr(&stack, kids, biffFormatArea(r0, r1, c0, c1, baseRow, baseCol, rel, isBIFF12), 100) {
				return ""
			}
		case id == 0x26: // PtgMemArea
			if _, ok := take(6); !ok {
				return ""
			}
			if len(rgcb) > 0 {
				if isBIFF12 {
					if cb, ok := takeExtra(4); ok {
						n := int(binary.LittleEndian.Uint32(cb))
						if n > 0 && n <= 1024 {
							_, _ = takeExtra(n * 16)
						}
					}
				} else {
					if cb, ok := takeExtra(2); ok {
						n := int(binary.LittleEndian.Uint16(cb))
						if n > 0 {
							_, _ = takeExtra(n * 8)
						}
					}
				}
			}
		case id == 0x27 || id == 0x28: // PtgMemErr / PtgMemNoMem
			if _, ok := take(6); !ok {
				return ""
			}
		case id == 0x29: // PtgMemFunc
			if _, ok := take(2); !ok {
				return ""
			}
		case id == 0x2A: // PtgRefErr
			skip := 4
			if isBIFF12 {
				skip = 6
			}
			if _, ok := take(skip); !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, "#REF!", 100) {
				return ""
			}
		case id == 0x2B: // PtgAreaErr
			skip := 8
			if isBIFF12 {
				skip = 12
			}
			if _, ok := take(skip); !ok {
				return ""
			}
			if !biffPushExpr(&stack, kids, "#REF!", 100) {
				return ""
			}
		case id == 0x39: // PtgNameX
			ixti, ok1 := takeU16()
			idx, ok2 := takeU32()
			if !ok1 || !ok2 {
				return ""
			}
			name, ok := links.externName(ixti, idx)
			if !ok || name == "" {
				return ""
			}
			if !biffPushExpr(&stack, kids, name, 100) {
				return ""
			}
		case id == 0x3A: // PtgRef3d
			ixti, ok1 := takeU16()
			r, ok2 := takeRow()
			c, ok3 := takeU16()
			if !ok1 || !ok2 || !ok3 {
				return ""
			}
			prefix, deleted, ok := links.sheetPrefix(ixti)
			if !ok {
				return ""
			}
			if deleted {
				if !biffPushExpr(&stack, kids, "#REF!", 100) {
					return ""
				}
				continue
			}
			row, col, ra, ca := biffDecodeAnchor(r, c, baseRow, baseCol, false, isBIFF12)
			if !biffPushExpr(&stack, kids, prefix+biffFormatAnchor(row, col, ra, ca), 100) {
				return ""
			}
		case id == 0x3B: // PtgArea3d
			ixti, ok1 := takeU16()
			r0, ok2 := takeRow()
			r1, ok3 := takeRow()
			c0, ok4 := takeU16()
			c1, ok5 := takeU16()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
				return ""
			}
			prefix, deleted, ok := links.sheetPrefix(ixti)
			if !ok {
				return ""
			}
			if deleted {
				if !biffPushExpr(&stack, kids, "#REF!", 100) {
					return ""
				}
				continue
			}
			if !biffPushExpr(&stack, kids, prefix+biffFormatArea(r0, r1, c0, c1, baseRow, baseCol, false, isBIFF12), 100) {
				return ""
			}
		case id == 0x3C: // PtgRefErr3d
			ixti, ok1 := takeU16()
			skip := 4
			if isBIFF12 {
				skip = 6
			}
			if _, ok2 := take(skip); !ok1 || !ok2 {
				return ""
			}
			txt := "#REF!"
			if prefix, deleted, ok := links.sheetPrefix(ixti); !ok {
				return ""
			} else if !deleted {
				txt = prefix + "#REF!"
			}
			if !biffPushExpr(&stack, kids, txt, 100) {
				return ""
			}
		case id == 0x3D: // PtgAreaErr3d
			ixti, ok1 := takeU16()
			skip := 8
			if isBIFF12 {
				skip = 12
			}
			if _, ok2 := take(skip); !ok1 || !ok2 {
				return ""
			}
			txt := "#REF!"
			if prefix, deleted, ok := links.sheetPrefix(ixti); !ok {
				return ""
			} else if !deleted {
				txt = prefix + "#REF!"
			}
			if !biffPushExpr(&stack, kids, txt, 100) {
				return ""
			}
		default:
			return ""
		}
	}

	if len(stack) != 1 {
		return ""
	}
	return stack[0].text
}

func parseBiffArrayLiteral(takeExtra func(int) ([]byte, bool), isBIFF12 bool) (string, bool) {
	var rows, cols int
	if isBIFF12 {
		hdr, ok := takeExtra(8)
		if !ok {
			return "", false
		}
		rows = int(binary.LittleEndian.Uint32(hdr[0:4]))
		cols = int(binary.LittleEndian.Uint32(hdr[4:8]))
	} else {
		hdr, ok := takeExtra(3)
		if !ok {
			return "", false
		}
		cols = int(hdr[0]) + 1
		rows = int(binary.LittleEndian.Uint16(hdr[1:3])) + 1
	}
	if rows <= 0 || cols <= 0 || rows*cols > 1024 {
		return "", false
	}
	var out strings.Builder
	out.WriteByte('{')
	for r := 0; r < rows; r++ {
		if r > 0 {
			out.WriteByte(';')
		}
		for c := 0; c < cols; c++ {
			if c > 0 {
				out.WriteByte(',')
			}
			tp, ok := takeExtra(1)
			if !ok {
				return "", false
			}
			k := tp[0]
			if isBIFF12 {
				switch k {
				case 0x00:
					raw, ok := takeExtra(8)
					if !ok {
						return "", false
					}
					n := math.Float64frombits(binary.LittleEndian.Uint64(raw))
					if !isFiniteFloat(n) {
						return "", false
					}
					out.WriteString(formatGeneralFloat(n))
				case 0x01:
					cchB, ok := takeExtra(2)
					if !ok {
						return "", false
					}
					cch := int(binary.LittleEndian.Uint16(cchB))
					if cch > 255 {
						return "", false
					}
					raw, ok := takeExtra(cch * 2)
					if !ok {
						return "", false
					}
					u := make([]uint16, cch)
					for i := 0; i < cch; i++ {
						u[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
					}
					s := strings.ReplaceAll(string(utf16.Decode(u)), `"`, `""`)
					out.WriteByte('"')
					out.WriteString(s)
					out.WriteByte('"')
				case 0x02:
					vb, ok := takeExtra(1)
					if !ok {
						return "", false
					}
					if vb[0] != 0 {
						out.WriteString("TRUE")
					} else {
						out.WriteString("FALSE")
					}
				case 0x04:
					eb, ok := takeExtra(4)
					if !ok {
						return "", false
					}
					out.WriteString(biffErrorText(eb[0]))
				default:
					return "", false
				}
			} else {
				switch k {
				case 0x00:
					if _, ok := takeExtra(8); !ok {
						return "", false
					}
					out.WriteString(`""`)
				case 0x01:
					raw, ok := takeExtra(8)
					if !ok {
						return "", false
					}
					n := math.Float64frombits(binary.LittleEndian.Uint64(raw))
					if !isFiniteFloat(n) {
						return "", false
					}
					out.WriteString(formatGeneralFloat(n))
				case 0x02:
					hdrS, ok := takeExtra(3)
					if !ok {
						return "", false
					}
					cch := int(binary.LittleEndian.Uint16(hdrS[0:2]))
					high := (hdrS[2] & 1) != 0
					byteLen := cch
					if high {
						byteLen *= 2
					}
					raw, ok := takeExtra(byteLen)
					if !ok {
						return "", false
					}
					var s string
					if high {
						u := make([]uint16, cch)
						for i := 0; i < cch; i++ {
							u[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
						}
						s = string(utf16.Decode(u))
					} else {
						runes := make([]rune, cch)
						for i, b := range raw {
							runes[i] = rune(b)
						}
						s = string(runes)
					}
					out.WriteByte('"')
					out.WriteString(strings.ReplaceAll(s, `"`, `""`))
					out.WriteByte('"')
				case 0x04:
					vb, ok := takeExtra(8)
					if !ok {
						return "", false
					}
					if vb[0] != 0 {
						out.WriteString("TRUE")
					} else {
						out.WriteString("FALSE")
					}
				case 0x10:
					eb, ok := takeExtra(8)
					if !ok {
						return "", false
					}
					out.WriteString(biffErrorText(eb[0]))
				default:
					return "", false
				}
			}
		}
	}
	out.WriteByte('}')
	return out.String(), true
}

func biffFormatCall(name string, args []biffExprNode) string {
	var b strings.Builder
	b.WriteString(name)
	b.WriteByte('(')
	for i, a := range args {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(a.text)
	}
	b.WriteByte(')')
	return b.String()
}

func biffBinOpMeta(id byte) (string, int) {
	switch id {
	case 0x03:
		return "+", 4
	case 0x04:
		return "-", 4
	case 0x05:
		return "*", 5
	case 0x06:
		return "/", 5
	case 0x07:
		return "^", 6
	case 0x08:
		return "&", 3
	case 0x09:
		return "<", 2
	case 0x0A:
		return "<=", 2
	case 0x0B:
		return "=", 2
	case 0x0C:
		return ">=", 2
	case 0x0D:
		return ">", 2
	case 0x0E:
		return "<>", 2
	case 0x0F:
		return " ", 10
	case 0x10:
		return ",", 9
	case 0x11:
		return ":", 11
	default:
		return "", 0
	}
}

type biffFtabEntry struct {
	name string
	argc int
}

// Subset & complete core MS-XLS §2.5.198.17 Ftab entries for BIFF8/BIFF12 formula decompilation.
var biffFtab = map[uint16]biffFtabEntry{
	0: {"COUNT", -1}, 1: {"IF", -1}, 2: {"ISNA", 1}, 3: {"ISERROR", 1}, 4: {"SUM", -1},
	5: {"AVERAGE", -1}, 6: {"MIN", -1}, 7: {"MAX", -1}, 8: {"ROW", -1}, 9: {"COLUMN", -1},
	10: {"NA", 0}, 11: {"NPV", -1}, 12: {"STDEV", -1}, 13: {"DOLLAR", -1}, 14: {"FIXED", -1},
	15: {"SIN", 1}, 16: {"COS", 1}, 17: {"TAN", 1}, 18: {"ATAN", 1}, 19: {"PI", 0},
	20: {"SQRT", 1}, 21: {"EXP", 1}, 22: {"LN", 1}, 23: {"LOG10", 1}, 24: {"ABS", 1},
	25: {"INT", 1}, 26: {"SIGN", 1}, 27: {"ROUND", 2}, 28: {"LOOKUP", -1}, 29: {"INDEX", -1},
	30: {"REPT", 2}, 31: {"MID", 3}, 32: {"LEN", 1}, 33: {"VALUE", 1}, 34: {"TRUE", 0},
	35: {"FALSE", 0}, 36: {"AND", -1}, 37: {"OR", -1}, 38: {"NOT", 1}, 39: {"MOD", 2},
	40: {"DCOUNT", 3}, 41: {"DSUM", 3}, 42: {"DAVERAGE", 3}, 43: {"DMIN", 3}, 44: {"DMAX", 3},
	45: {"DSTDEV", 3}, 46: {"VAR", -1}, 47: {"DVAR", 3}, 48: {"TEXT", 2}, 49: {"LINEST", -1},
	50: {"TREND", -1}, 51: {"LOGEST", -1}, 52: {"GROWTH", -1}, 56: {"PV", -1}, 57: {"FV", -1},
	58: {"NPER", -1}, 59: {"PMT", -1}, 60: {"RATE", -1}, 61: {"MIRR", 3}, 62: {"IRR", -1},
	63: {"RAND", 0}, 64: {"MATCH", -1}, 65: {"DATE", 3}, 66: {"TIME", 3}, 67: {"DAY", 1},
	68: {"MONTH", 1}, 69: {"YEAR", 1}, 70: {"WEEKDAY", -1}, 71: {"HOUR", 1}, 72: {"MINUTE", 1},
	73: {"SECOND", 1}, 74: {"NOW", 0}, 75: {"AREAS", 1}, 76: {"ROWS", 1}, 77: {"COLUMNS", 1},
	78: {"OFFSET", -1}, 82: {"SEARCH", -1}, 83: {"TRANSPOSE", 1}, 86: {"TYPE", 1},
	97: {"ATAN2", 2}, 98: {"ASIN", 1}, 99: {"ACOS", 1}, 100: {"CHOOSE", -1}, 101: {"HLOOKUP", -1},
	102: {"VLOOKUP", -1}, 105: {"ISREF", 1}, 109: {"LOG", -1}, 111: {"CHAR", 1}, 112: {"LOWER", 1},
	113: {"UPPER", 1}, 114: {"PROPER", 1}, 115: {"LEFT", -1}, 116: {"RIGHT", -1}, 117: {"EXACT", 2},
	118: {"TRIM", 1}, 119: {"REPLACE", 4}, 120: {"SUBSTITUTE", -1}, 121: {"CODE", 1}, 124: {"FIND", -1},
	125: {"CELL", -1}, 126: {"ISERR", 1}, 127: {"ISTEXT", 1}, 128: {"ISNUMBER", 1}, 129: {"ISBLANK", 1},
	130: {"T", 1}, 131: {"N", 1}, 140: {"DATEVALUE", 1}, 141: {"TIMEVALUE", 1}, 142: {"SLN", 3},
	143: {"SYD", 4}, 144: {"DDB", -1}, 148: {"INDIRECT", -1}, 162: {"CLEAN", 1}, 163: {"MDETERM", 1},
	164: {"MINVERSE", 1}, 165: {"MMULT", 2}, 167: {"IPMT", -1}, 168: {"PPMT", -1}, 169: {"COUNTA", -1},
	183: {"PRODUCT", -1}, 184: {"FACT", 1}, 189: {"DPRODUCT", 3}, 190: {"ISNONTEXT", 1}, 193: {"STDEVP", -1},
	194: {"VARP", -1}, 195: {"DSTDEVP", 3}, 196: {"DVARP", 3}, 197: {"TRUNC", -1}, 198: {"ISLOGICAL", 1},
	199: {"DCOUNTA", 3}, 205: {"FINDB", -1}, 206: {"SEARCHB", -1}, 207: {"REPLACEB", 4}, 208: {"LEFTB", -1},
	209: {"RIGHTB", -1}, 210: {"MIDB", 3}, 211: {"LENB", 1}, 212: {"ROUNDUP", 2}, 213: {"ROUNDDOWN", 2},
	214: {"ASC", 1}, 215: {"DBCS", 1}, 216: {"RANK", -1}, 219: {"ADDRESS", -1}, 220: {"DAYS360", -1},
	221: {"TODAY", 0}, 222: {"VDB", -1}, 227: {"MEDIAN", -1}, 228: {"SUMPRODUCT", -1}, 229: {"SINH", 1},
	230: {"COSH", 1}, 231: {"TANH", 1}, 232: {"ASINH", 1}, 233: {"ACOSH", 1}, 234: {"ATANH", 1},
	235: {"DGET", 3}, 244: {"INFO", 1}, 247: {"DB", -1}, 252: {"FREQUENCY", 2}, 261: {"ERROR.TYPE", 1},
	269: {"AVEDEV", -1}, 270: {"BETADIST", -1}, 271: {"GAMMALN", 1}, 272: {"BETAINV", -1}, 273: {"BINOMDIST", 4},
	274: {"CHIDIST", 2}, 275: {"CHIINV", 2}, 276: {"COMBIN", 2}, 277: {"CONFIDENCE", 3}, 278: {"CRITBINOM", 3},
	279: {"EVEN", 1}, 280: {"EXPONDIST", 3}, 281: {"FDIST", 3}, 282: {"FINV", 3}, 283: {"FISHER", 1},
	284: {"FISHERINV", 1}, 285: {"FLOOR", 2}, 286: {"GAMMADIST", 4}, 287: {"GAMMAINV", 3}, 288: {"CEILING", 2},
	289: {"HYPGEOMDIST", 4}, 290: {"LOGNORMDIST", 3}, 291: {"LOGINV", 3}, 292: {"NEGBINOMDIST", 3}, 293: {"NORMDIST", 4},
	294: {"NORMSDIST", 1}, 295: {"NORMINV", 3}, 296: {"NORMSINV", 1}, 297: {"STANDARDIZE", 3}, 298: {"ODD", 1},
	299: {"PERMUT", 2}, 300: {"POISSON", 3}, 301: {"TDIST", 3}, 302: {"WEIBULL", 4}, 303: {"SUMXMY2", 2},
	304: {"SUMX2MY2", 2}, 305: {"SUMX2PY2", 2}, 306: {"CHITEST", 2}, 307: {"CORREL", 2}, 308: {"COVAR", 2},
	309: {"FORECAST", 3}, 310: {"FTEST", 2}, 311: {"INTERCEPT", 2}, 312: {"PEARSON", 2}, 313: {"RSQ", 2},
	314: {"STEYX", 2}, 315: {"SLOPE", 2}, 316: {"TTEST", 4}, 317: {"PROB", -1}, 318: {"DEVSQ", -1},
	319: {"GEOMEAN", -1}, 320: {"HARMEAN", -1}, 321: {"SUMSQ", -1}, 322: {"KURT", -1}, 323: {"SKEW", -1},
	324: {"ZTEST", -1}, 325: {"LARGE", 2}, 326: {"SMALL", 2}, 327: {"QUARTILE", 2}, 328: {"PERCENTILE", 2},
	329: {"PERCENTRANK", -1}, 330: {"MODE", -1}, 331: {"TRIMMEAN", 2}, 332: {"TINV", 2}, 336: {"CONCATENATE", -1},
	337: {"POWER", 2}, 342: {"RADIANS", 1}, 343: {"DEGREES", 1}, 344: {"SUBTOTAL", -1}, 345: {"SUMIF", -1},
	346: {"COUNTIF", 2}, 347: {"COUNTBLANK", 1}, 350: {"ISPMT", 4}, 351: {"DATEDIF", 3}, 354: {"ROMAN", -1},
	358: {"GETPIVOTDATA", -1}, 359: {"HYPERLINK", -1}, 360: {"PHONETIC", 1}, 361: {"AVERAGEA", -1},
	362: {"MAXA", -1}, 363: {"MINA", -1}, 364: {"STDEVPA", -1}, 365: {"VARPA", -1}, 366: {"STDEVA", -1},
	367: {"VARA", -1},
}

func fmtBIFFFloatDebug(v float64) string {
	return fmt.Sprintf("%g", v)
}
