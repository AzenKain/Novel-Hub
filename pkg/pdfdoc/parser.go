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
		if p.peek(0).kind == tokDictEnd {
			dict[Name(keyTok.str)] = Null{}
			p.next()
			return dict, nil
		}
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

	// Skip spaces/tabs immediately before EOL after "stream" (e.g. Microsoft Reporting Services "stream \r\n"),
	// then skip exact single EOL: CRLF, LF, or standalone CR.
	eol := pos
	for eol < len(data) && (data[eol] == ' ' || data[eol] == '\t') {
		eol++
	}
	if eol < len(data) && (data[eol] == '\r' || data[eol] == '\n') {
		pos = eol
	}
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
		// Verify endstream (or misspelled endstrea / omitted endobj) follows after end; otherwise scan.
		if endstreamNearby(data, end) {
			raw := data[pos:end]
			p.lex.pos = skipEndstream(data, end)
			return raw, nil
		}
	}

	// Fallback: scan for a whole-token "endstream" marker.
	idx := findWholeEndstreamToken(data[pos:])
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

func isWholeKeywordAt(data []byte, pos int, kw []byte) bool {
	if pos < 0 || pos+len(kw) > len(data) || !bytes.Equal(data[pos:pos+len(kw)], kw) {
		return false
	}
	if pos+len(kw) < len(data) && pdfCharClass[data[pos+len(kw)]] == 0 {
		return false
	}
	return true
}

func findWholeEndstreamToken(data []byte) int {
	kw := []byte("endstream")
	searchFrom := 0
	for {
		rel := bytes.Index(data[searchFrom:], kw)
		if rel < 0 {
			return -1
		}
		at := searchFrom + rel
		if at+len(kw) >= len(data) || pdfCharClass[data[at+len(kw)]] != 0 {
			return at
		}
		searchFrom = at + len(kw)
	}
}

func endstreamNearby(data []byte, pos int) bool {
	scan := pos
	for scan < len(data) && scan < pos+32 && isPDFWhitespace(data[scan]) {
		scan++
	}
	if isWholeKeywordAt(data, scan, []byte("endstream")) {
		return true
	}
	if scan >= len(data) {
		return true
	}
	if isWholeKeywordAt(data, scan, []byte("endstrea")) {
		scan += len("endstrea")
	} else if isWholeKeywordAt(data, scan, []byte("endobj")) {
		scan += len("endobj")
	} else {
		return false
	}
	for scan < len(data) && isPDFWhitespace(data[scan]) {
		scan++
	}
	if scan >= len(data) {
		return true
	}
	if isWholeKeywordAt(data, scan, []byte("xref")) ||
		isWholeKeywordAt(data, scan, []byte("trailer")) ||
		isWholeKeywordAt(data, scan, []byte("startxref")) ||
		isWholeKeywordAt(data, scan, []byte("endobj")) {
		return true
	}
	// Accept "N G obj" object header following endstrea/endobj.
	lx := &lexer{data: data, pos: scan}
	t1 := lx.nextToken()
	t2 := lx.nextToken()
	t3 := lx.nextToken()
	return t1.kind == tokInt && t2.kind == tokInt && t3.kind == tokKeyword && t3.str == "obj"
}

func skipEndstream(data []byte, pos int) int {
	scan := pos
	for scan < len(data) && isPDFWhitespace(data[scan]) {
		scan++
	}
	if isWholeKeywordAt(data, scan, []byte("endstream")) {
		return scan + len("endstream")
	}
	if isWholeKeywordAt(data, scan, []byte("endstrea")) {
		return scan + len("endstrea")
	}
	return pos
}
