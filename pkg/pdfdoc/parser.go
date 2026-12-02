package pdfdoc

import (
	"bytes"
	"fmt"
)

type lengthResolver func(ref Ref) (int64, bool)

const maxParserASTNodes = 2_000_000

type parser struct {
	lex       *lexer
	ring      [4]token
	head      int
	count     int
	maxDepth  int
	maxNodes  int
	nodeCount int
	resolve   lengthResolver
}

func newParser(data []byte, pos int, maxDepth int, resolve lengthResolver) *parser {
	if maxDepth <= 0 {
		maxDepth = 64
	}
	return &parser{
		lex:      newLexer(data, pos),
		maxDepth: maxDepth,
		maxNodes: maxParserASTNodes,
		resolve:  resolve,
	}
}

func (p *parser) peek(offset int) token {
	for p.count <= offset {
		idx := (p.head + p.count) & 3
		p.ring[idx] = p.lex.nextToken()
		p.count++
	}
	return p.ring[(p.head+offset)&3]
}

func (p *parser) next() token {
	tok := p.peek(0)
	p.head = (p.head + 1) & 3
	p.count--
	return tok
}

func (p *parser) parseObject(depth int) (Object, error) {
	if depth > p.maxDepth {
		return nil, ErrDepthLimit
	}
	p.nodeCount++
	if p.maxNodes > 0 && p.nodeCount > p.maxNodes {
		return nil, ErrObjectLimit
	}
	tok := p.peek(0)
	switch tok.kind {
	case tokEOF:
		return nil, fmt.Errorf("unexpected EOF while parsing PDF object at %d", tok.pos)
	case tokInt:
		t1 := p.peek(1)
		t2 := p.peek(2)
		if t1.kind == tokInt && t2.kind == tokKeyword && t2.str == "R" && tok.intVal >= 0 && t1.intVal >= 0 {
			p.next()
			p.next()
			p.next()
			return Ref{Num: int(tok.intVal), Gen: int(t1.intVal)}, nil
		}
		p.next()
		return Int(tok.intVal), nil
	case tokFloat:
		p.next()
		return Float(tok.fltVal), nil
	case tokName:
		p.next()
		return Name(tok.str), nil
	case tokLiteralString:
		p.next()
		return String{Bytes: tok.raw, IsHex: false}, nil
	case tokHexString:
		p.next()
		return String{Bytes: tok.raw, IsHex: true}, nil
	case tokArrayStart:
		return p.parseArray(depth)
	case tokDictStart:
		dict, err := p.parseDict(depth)
		if err != nil {
			return nil, err
		}
		nextTok := p.peek(0)
		if nextTok.kind == tokKeyword && nextTok.str == "stream" {
			p.next()
			raw, err := p.readStreamData(dict, nextTok.endPos)
			if err != nil {
				return nil, err
			}
			return &Stream{Dict: dict, Raw: raw}, nil
		}
		return dict, nil
	case tokKeyword:
		p.next()
		switch tok.str {
		case "true":
			return Bool(true), nil
		case "false":
			return Bool(false), nil
		case "null":
			return Null{}, nil
		default:
			return nil, fmt.Errorf("unexpected keyword %q at %d", tok.str, tok.pos)
		}
	default:
		p.next()
		return nil, fmt.Errorf("unexpected token kind %d at %d", tok.kind, tok.pos)
	}
}

func (p *parser) parseArray(depth int) (Array, error) {
	p.next() // consume '['
	var arr Array
	for {
		tok := p.peek(0)
		if tok.kind == tokEOF {
			return nil, fmt.Errorf("unterminated array at %d", tok.pos)
		}
		if tok.kind == tokArrayEnd {
			p.next()
			return arr, nil
		}
		item, err := p.parseObject(depth + 1)
		if err != nil {
			return nil, err
		}
		arr = append(arr, item)
	}
}

func (p *parser) parseDict(depth int) (Dict, error) {
	p.next() // consume '<<'
	dict := make(Dict)
	for {
		tok := p.peek(0)
		if tok.kind == tokEOF {
			return nil, fmt.Errorf("unterminated dict at %d", tok.pos)
		}
		if tok.kind == tokDictEnd {
			p.next()
			return dict, nil
		}
		if tok.kind != tokName {
			return nil, fmt.Errorf("expected dict key name at %d, got %q", tok.pos, tok.str)
		}
		keyTok := p.next()
		val, err := p.parseObject(depth + 1)
		if err != nil {
			return nil, err
		}
		dict[Name(keyTok.str)] = val
	}
}

func (p *parser) readStreamData(dict Dict, streamKeywordEnd int) ([]byte, error) {
	// Reset lexer buffer and position right after "stream".
	p.head = 0
	p.count = 0
	data := p.lex.data
	pos := streamKeywordEnd

	// Skip exact single EOL after "stream": CRLF or LF (or CR if non-standard).
	if pos < len(data) && data[pos] == '\r' {
		pos++
		if pos < len(data) && data[pos] == '\n' {
			pos++
		}
	} else if pos < len(data) && data[pos] == '\n' {
		pos++
	}

	var length int64 = -1
	switch lv := dict.Get("Length").(type) {
	case Int:
		length = int64(lv)
	case Ref:
		if p.resolve != nil {
			if resolved, ok := p.resolve(lv); ok {
				length = resolved
			}
		}
	}

	if length >= 0 && length <= int64(len(data)-pos) {
		end := pos + int(length)
		// Verify endstream follows shortly after end (allowing whitespace); otherwise scan.
		if endstreamNearby(data, end) {
			raw := data[pos:end]
			p.lex.pos = skipEndstream(data, end)
			return raw, nil
		}
	}

	// Fallback: scan for endstream marker.
	idx := bytes.Index(data[pos:], []byte("endstream"))
	if idx < 0 {
		// Graceful truncation if malformed
		raw := data[pos:]
		p.lex.pos = len(data)
		return raw, nil
	}
	end := pos + idx
	// Trim single preceding EOL before endstream
	if end > pos && data[end-1] == '\n' {
		end--
	}
	if end > pos && data[end-1] == '\r' {
		end--
	}
	raw := data[pos:end]
	p.lex.pos = pos + idx + len("endstream")
	return raw, nil
}

func endstreamNearby(data []byte, pos int) bool {
	scan := pos
	for scan < len(data) && scan < pos+32 && isPDFWhitespace(data[scan]) {
		scan++
	}
	return bytes.HasPrefix(data[scan:], []byte("endstream"))
}

func skipEndstream(data []byte, pos int) int {
	scan := pos
	for scan < len(data) && isPDFWhitespace(data[scan]) {
		scan++
	}
	if bytes.HasPrefix(data[scan:], []byte("endstream")) {
		return scan + len("endstream")
	}
	return pos
}
