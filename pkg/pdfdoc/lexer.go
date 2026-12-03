package pdfdoc

import (
	"strconv"
	"strings"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokDictStart
	tokDictEnd
	tokArrayStart
	tokArrayEnd
	tokName
	tokLiteralString
	tokHexString
	tokInt
	tokFloat
	tokKeyword
)

type token struct {
	kind    tokenKind
	raw     []byte
	str     string
	intVal  int64
	fltVal  float64
	pos     int
	endPos  int
}

type lexer struct {
	data []byte
	pos  int
}

func newLexer(data []byte, pos int) *lexer {
	if pos < 0 {
		pos = 0
	}
	if pos > len(data) {
		pos = len(data)
	}
	return &lexer{data: data, pos: pos}
}

var (
	pdfCharClass [256]uint8 // 1 = whitespace, 2 = delimiter
	hexNibbleLUT [256]int8
)

func init() {
	for _, b := range []byte{0x00, 0x09, 0x0A, 0x0C, 0x0D, 0x20} {
		pdfCharClass[b] = 1
	}
	for _, b := range []byte{'(', ')', '<', '>', '[', ']', '{', '}', '/', '%'} {
		pdfCharClass[b] = 2
	}
	for i := range hexNibbleLUT {
		hexNibbleLUT[i] = -1
	}
	for b := byte('0'); b <= '9'; b++ {
		hexNibbleLUT[b] = int8(b - '0')
	}
	for b := byte('a'); b <= 'f'; b++ {
		hexNibbleLUT[b] = int8(b - 'a' + 10)
	}
	for b := byte('A'); b <= 'F'; b++ {
		hexNibbleLUT[b] = int8(b - 'A' + 10)
	}
}

func isPDFWhitespace(b byte) bool {
	return pdfCharClass[b] == 1
}

func isPDFDelimiter(b byte) bool {
	return pdfCharClass[b] == 2
}

func hexNibble(b byte) (byte, bool) {
	v := hexNibbleLUT[b]
	return byte(v), v >= 0
}

func (l *lexer) skipWSAndComments() {
	for l.pos < len(l.data) {
		b := l.data[l.pos]
		if isPDFWhitespace(b) {
			l.pos++
			continue
		}
		if b == '%' {
			l.pos++
			for l.pos < len(l.data) && l.data[l.pos] != '\n' && l.data[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		break
	}
}

func (l *lexer) nextToken() token {
	l.skipWSAndComments()
	if l.pos >= len(l.data) {
		return token{kind: tokEOF, pos: l.pos, endPos: l.pos}
	}

	start := l.pos
	b := l.data[l.pos]

	switch b {
	case '[':
		l.pos++
		return token{kind: tokArrayStart, pos: start, endPos: l.pos}
	case ']':
		l.pos++
		return token{kind: tokArrayEnd, pos: start, endPos: l.pos}
	case '<':
		if l.pos+1 < len(l.data) && l.data[l.pos+1] == '<' {
			l.pos += 2
			return token{kind: tokDictStart, pos: start, endPos: l.pos}
		}
		return l.readHexString()
	case '>':
		if l.pos+1 < len(l.data) && l.data[l.pos+1] == '>' {
			l.pos += 2
			return token{kind: tokDictEnd, pos: start, endPos: l.pos}
		}
		l.pos++
		return token{kind: tokKeyword, str: ">", pos: start, endPos: l.pos}
	case '(':
		return l.readLiteralString()
	case '/':
		return l.readName()
	case '{', '}', ')':
		l.pos++
		return token{kind: tokKeyword, str: string(b), pos: start, endPos: l.pos}
	}

	// Regular token (number or keyword)
	for l.pos < len(l.data) && pdfCharClass[l.data[l.pos]] == 0 {
		l.pos++
	}
	rawWord := l.data[start:l.pos]
	if normalized, isFloat, ok := parsePDFNumericBytes(rawWord); ok {
		if !isFloat {
			if iv, err := strconv.ParseInt(string(normalized), 10, 64); err == nil {
				return token{kind: tokInt, intVal: iv, pos: start, endPos: l.pos}
			}
		}
		if fv, err := strconv.ParseFloat(string(normalized), 64); err == nil {
			return token{kind: tokFloat, fltVal: fv, pos: start, endPos: l.pos}
		}
	}
	return token{kind: tokKeyword, str: string(rawWord), pos: start, endPos: l.pos}
}

func parsePDFNumericBytes(s []byte) ([]byte, bool, bool) {
	if len(s) == 0 {
		return nil, false, false
	}
	// Tolerate buggy doubled leading signs like "--123" or "++12" -> "-123" / "+12".
	if len(s) >= 2 && ((s[0] == '-' && s[1] == '-') || (s[0] == '+' && s[1] == '+')) {
		s = s[1:]
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	if i >= len(s) {
		return nil, false, false
	}
	digits := 0
	dots := 0
	hasExp := false
	for ; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			digits++
		} else if c == '.' && dots == 0 && !hasExp {
			dots++
		} else if (c == 'e' || c == 'E') && !hasExp && digits > 0 {
			hasExp = true
			if i+1 < len(s) && (s[i+1] == '+' || s[i+1] == '-') {
				i++
			}
			if i+1 >= len(s) || s[i+1] < '0' || s[i+1] > '9' {
				return nil, false, false
			}
		} else if digits > 0 && ((c == '.' && dots > 0) || c == '-' || c == '+') {
			// Tolerate damaged real prefixes such as "1.2.3" (-> "1.2") or "5-" (-> "5").
			s = s[:i]
			break
		} else {
			return nil, false, false
		}
	}
	if digits == 0 {
		return nil, false, false
	}
	return s, dots > 0 || hasExp, true
}

func (l *lexer) readName() token {
	start := l.pos
	l.pos++ // skip '/'
	nameStart := l.pos
	hasEscape := false
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if pdfCharClass[c] != 0 {
			break
		}
		if c == '#' {
			hasEscape = true
		}
		l.pos++
	}
	if !hasEscape {
		return token{kind: tokName, str: string(l.data[nameStart:l.pos]), pos: start, endPos: l.pos}
	}
	var out strings.Builder
	out.Grow(l.pos - nameStart)
	for p := nameStart; p < l.pos; {
		c := l.data[p]
		if c == '#' && p+2 < l.pos {
			h1, ok1 := hexNibble(l.data[p+1])
			h2, ok2 := hexNibble(l.data[p+2])
			if ok1 && ok2 {
				out.WriteByte((h1 << 4) | h2)
				p += 3
				continue
			}
		}
		out.WriteByte(c)
		p++
	}
	return token{kind: tokName, str: out.String(), pos: start, endPos: l.pos}
}

func (l *lexer) readHexString() token {
	start := l.pos
	l.pos++ // skip '<'
	var out []byte
	var high byte
	hasHigh := false
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		l.pos++
		if c == '>' {
			break
		}
		if isPDFWhitespace(c) {
			continue
		}
		n, ok := hexNibble(c)
		if !ok {
			continue
		}
		if !hasHigh {
			high = n
			hasHigh = true
		} else {
			out = append(out, (high<<4)|n)
			hasHigh = false
		}
	}
	if hasHigh {
		out = append(out, high<<4)
	}
	return token{kind: tokHexString, raw: out, pos: start, endPos: l.pos}
}

func (l *lexer) readLiteralString() token {
	start := l.pos
	l.pos++ // skip '('
	depth := 1
	var out []byte
	for l.pos < len(l.data) && depth > 0 {
		c := l.data[l.pos]
		l.pos++
		switch c {
		case '(':
			depth++
			out = append(out, '(')
		case ')':
			depth--
			if depth > 0 {
				out = append(out, ')')
			}
		case '\r':
			if l.pos < len(l.data) && l.data[l.pos] == '\n' {
				l.pos++
			}
			out = append(out, '\n')
		case '\\':
			if l.pos >= len(l.data) {
				break
			}
			esc := l.data[l.pos]
			l.pos++
			switch esc {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '(', ')', '\\':
				out = append(out, esc)
			case '\r':
				if l.pos < len(l.data) && l.data[l.pos] == '\n' {
					l.pos++
				}
			case '\n':
				// line continuation: omit
			default:
				if esc >= '0' && esc <= '7' {
					val := int(esc - '0')
					for k := 0; k < 2 && l.pos < len(l.data); k++ {
						d := l.data[l.pos]
						if d < '0' || d > '7' {
							break
						}
						val = (val << 3) | int(d-'0')
						l.pos++
					}
					out = append(out, byte(val))
				} else {
					out = append(out, esc)
				}
			}
		default:
			out = append(out, c)
		}
	}
	return token{kind: tokLiteralString, raw: out, pos: start, endPos: l.pos}
}
