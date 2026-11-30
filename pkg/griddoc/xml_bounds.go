package griddoc

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf16"
)

// boundedXMLDecoder wraps encoding/xml.Decoder with strict nesting depth and token count budgets
// to prevent billion-node XML bombs and stack/memory exhaustion on malformed OOXML/ODF parts.
type boundedXMLDecoder struct {
	dec       *xml.Decoder
	depth     int
	tokens    int
	maxDepth  int
	maxTokens int
}

func newBoundedXMLDecoder(data []byte) *boundedXMLDecoder {
	return newBoundedXMLDecoderWithLimits(data, MaxXMLTokens, MaxXMLDepth)
}

func newBoundedXMLDecoderWithLimits(data []byte, maxTokens, maxDepth int) *boundedXMLDecoder {
	if maxTokens <= 0 {
		maxTokens = MaxXMLTokens
	}
	if maxDepth <= 0 {
		maxDepth = MaxXMLDepth
	}
	return &boundedXMLDecoder{
		dec:       xml.NewDecoder(bytes.NewReader(data)),
		maxTokens: maxTokens,
		maxDepth:  maxDepth,
	}
}

func (b *boundedXMLDecoder) Token() (xml.Token, error) {
	tok, err := b.dec.Token()
	if err != nil {
		return tok, err
	}
	b.tokens++
	if b.tokens > b.maxTokens {
		return nil, fmt.Errorf("xml token budget exceeded (%d)", b.maxTokens)
	}
	switch tok.(type) {
	case xml.StartElement:
		b.depth++
		if b.depth > b.maxDepth {
			return nil, fmt.Errorf("xml depth limit exceeded (%d)", b.maxDepth)
		}
	case xml.EndElement:
		if b.depth > 0 {
			b.depth--
		}
	}
	return tok, nil
}

// decodeOOXMLXString decodes ECMA-376 ST_Xstring `_xHHHH_` escapes (including surrogate pairs)
// left-to-right in a single pass so escaped literals like `_x005F_x000A_` decode to `_x000A_`.
func decodeOOXMLXString(s string) string {
	if !strings.Contains(s, "_x") {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	n := len(s)
	for i := 0; i < n; {
		if i+6 < n && s[i] == '_' && s[i+1] == 'x' && s[i+6] == '_' {
			if hi, ok := parseHex4(s[i+2 : i+6]); ok {
				if hi >= 0xD800 && hi <= 0xDBFF && i+13 < n && s[i+7] == '_' && s[i+8] == 'x' && s[i+13] == '_' {
					if lo, okLo := parseHex4(s[i+9 : i+13]); okLo && lo >= 0xDC00 && lo <= 0xDFFF {
						out.WriteRune(utf16.DecodeRune(rune(hi), rune(lo)))
						i += 14
						continue
					}
				}
				if !(hi >= 0xD800 && hi <= 0xDFFF) {
					out.WriteRune(rune(hi))
				}
				i += 7
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func parseHex4(s string) (uint16, bool) {
	if len(s) != 4 {
		return 0, false
	}
	var v uint16
	for i := 0; i < 4; i++ {
		c := s[i]
		var d uint16
		switch {
		case c >= '0' && c <= '9':
			d = uint16(c - '0')
		case c >= 'a' && c <= 'f':
			d = uint16(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			d = uint16(c - 'A' + 10)
		default:
			return 0, false
		}
		v = (v << 4) | d
	}
	return v, true
}
