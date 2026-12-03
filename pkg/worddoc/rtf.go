package worddoc

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type rtfDest uint8

const (
	rtfDestBody rtfDest = iota
	rtfDestSkip
	rtfDestFontTbl
	rtfDestFontEntry
	rtfDestColorTbl
	rtfDestStylesheet
	rtfDestStyleEntry
	rtfDestInfo
	rtfDestInfoField
	rtfDestInfoDate
	rtfDestListTable
	rtfDestListEntry
	rtfDestListLevel
	rtfDestListLevelText
	rtfDestListOverrideTbl
	rtfDestListOverride
	rtfDestPict
	rtfDestFieldInst
	rtfDestFootnote
	rtfDestShp
	rtfDestShpInst
	rtfDestShpProp
	rtfDestShpName
	rtfDestShpVal
	rtfDestAtnID
	rtfDestAtnAuthor
	rtfDestAtnDate
	rtfDestBkmkStart
	rtfDestObject
)

type rtfSubKind uint8

const (
	rtfSubFootnote rtfSubKind = iota
	rtfSubHeaderFooter
	rtfSubComment
	rtfSubTextBox
)

type rtfFontEntry struct {
	id      int
	name    string
	charset int
	cpg     uint16
}

type rtfStyleEntry struct {
	id           int
	name         string
	basedOn      int
	hasBasedOn   bool
	outlineLevel *int
	para         ParaProps
	char         CharProps
}

type rtfGroupState struct {
	dest        rtfDest
	infoField   string
	ucSkip      int
	fontID      int
	bold        TriBool
	italic      TriBool
	underline   string
	strike      TriBool
	caps        TriBool
	smallCaps   TriBool
	hidden      TriBool
	fontSizePt  *float64
	colorIdx    int
	highlightIx int
	vertAlign   string
	codepage    uint16
	hyperlink   string

	// Paragraph state (reset on \pard)
	paraStyleID     int
	hasParaStyle    bool
	align           Align
	outlineLvl      *int
	indentLeft      *float64
	indentRight     *float64
	firstLine       *float64
	spaceBefore     *float64
	spaceAfter      *float64
	lineSpacingRaw  int
	lineSpacingMult int
	shadingHex      string
	ls              *int
	ilvl            *int
	keepNext        TriBool
	pageBreakBef    TriBool
	hasLeftBorder   bool
	inTable         bool
	itap            int
	inNestProps     bool
	inTOC           bool
}

type rtfTableCellDef struct {
	shadingHex string
	vmerge     string
	vAlign     string
	mergeFirst bool
	mergeCont  bool
	right      int
}

type rtfTableFrame struct {
	table       *Table
	rowCells    []TableCell
	cellBlks    []Block
	rowHeader   bool
	cellDefs    []rtfTableCellDef
	cellIdx     int
	tableRights [][]int
}

type rtfSubState struct {
	kind     rtfSubKind
	depth    int
	endnote  bool
	isFooter bool
	hfSlot   string // "default", "first", "even"
	blocks   []Block
	curPara  *Paragraph
	runTxt   string
	runChar  CharProps
	runLink  string
	hasRun   bool
	frames   []*rtfTableFrame
}

type rtfParser struct {
	src string
	pos int
	doc *Document

	defaultCodepage uint16
	fonts           map[int]*rtfFontEntry
	colors          []string
	styles          map[int]*rtfStyleEntry

	// active building state
	state       rtfGroupState
	stack       []rtfGroupState
	excessDepth int

	// header builders
	curFontID     int
	curFontName   strings.Builder
	curFontCS     int
	curFontCPG    uint16
	defaultFontID int
	hasDeff       bool
	curColorR     int
	curColorG     int
	curColorB     int
	curColorValid bool
	curStyle      *rtfStyleEntry
	curStyleName  strings.Builder
	infoText      strings.Builder
	fieldInst     strings.Builder
	sub           *rtfSubState
	footnoteCnt   int
	endnoteCnt    int
	commentCnt    int
	pictBin       []byte

	pendingCmtID                            strings.Builder
	pendingCmtAuthor                        strings.Builder
	pendingCmtDate                          strings.Builder
	curBkmk                                 strings.Builder
	cmtYr, cmtMo, cmtDy, cmtHr, cmtMin      int
	infoDateField                           string
	infoYr, infoMo, infoDy, infoHr, infoMin int
	shpRead                                 bool
	sawShpPict                              bool
	shpLeft, shpTop, shpRight, shpBottom    int
	hasShpRect                              bool
	shpShapeType                            int
	hasShpType                              bool
	shpPropName                             strings.Builder
	shpPropVal                              strings.Builder
	curShpPropName                          string
	curHeaders                              HeaderFooterSet
	curFooters                              HeaderFooterSet
	hasCurHF                                bool

	// list builders
	curAbsList           *AbstractNum
	curListLvl           *NumLevel
	curListLvlIdx        int
	curListLvlFmt        int
	curListLvlTextHasLen bool
	curListName          strings.Builder
	curLFO               *NumInstance

	// pict builder
	pictExt  string
	pictHex  strings.Builder
	pictCnt  int
	pictSkip bool

	// document content builders
	blocks          []Block
	curPara         *Paragraph
	curRunText      strings.Builder
	curRunChar      CharProps
	curRunLink      string
	hasCurRun       bool
	charPropsValid  bool
	cachedCharProps CharProps

	// nested table stack (index 0 = outer table, index >= 1 = nested tables)
	tableFrames []*rtfTableFrame
}

// OpenRTF opens and parses an RTF document file.
func OpenRTF(filePath string) (*Document, error) {
	data, err := readFileBounded(filePath, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("open rtf %s: %w", filePath, err)
	}
	return ParseRTFBytes(data)
}

// ParseRTFBytes parses RTF bytes into a Document.
func ParseRTFBytes(data []byte) (*Document, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("rtf size %d exceeds maximum (%d bytes)", len(data), MaxFileBytes)
	}
	p := &rtfParser{
		src:             string(data),
		doc:             NewDocument(FormatRTF),
		defaultCodepage: 1252,
		fonts:           make(map[int]*rtfFontEntry),
		styles:          make(map[int]*rtfStyleEntry),
		state: rtfGroupState{
			dest:        rtfDestBody,
			ucSkip:      1,
			fontID:      -1,
			colorIdx:    -1,
			highlightIx: -1,
			codepage:    1252,
		},
	}
	p.parse()
	if p.sub != nil {
		p.finishSubFootnote()
	}
	p.finalizeStyles()
	p.flushParagraph()
	p.flushTable()
	p.commitSectionHF()
	p.doc.Blocks = p.blocks
	return p.doc, nil
}

func (p *rtfParser) parse() {
	n := len(p.src)
	skipChars := 0
	var pendingHighSurrogate uint16

	flushSurrogate := func() {
		if pendingHighSurrogate != 0 {
			p.appendTextRune(rune(pendingHighSurrogate))
			pendingHighSurrogate = 0
		}
	}

	for p.pos < n {
		ch := p.src[p.pos]
		switch ch {
		case '{':
			flushSurrogate()
			skipChars = 0
			p.pushGroup()
			p.pos++
		case '}':
			flushSurrogate()
			skipChars = 0
			p.popGroup()
			p.pos++
		case '\r', '\n':
			p.pos++
		case '\\':
			p.pos++
			if p.pos >= n {
				break
			}
			esc := p.src[p.pos]
			switch esc {
			case '\\', '{', '}':
				p.pos++
				if skipChars > 0 {
					skipChars--
					continue
				}
				flushSurrogate()
				p.emitRune(rune(esc))
			case ' ':
				p.pos++
				if skipChars > 0 {
					skipChars--
					continue
				}
				flushSurrogate()
				p.emitRune('\u00A0')
			case '~':
				p.pos++
				if skipChars > 0 {
					skipChars--
					continue
				}
				flushSurrogate()
				p.emitRune('\u00A0')
			case '-':
				p.pos++
				if skipChars > 0 {
					skipChars--
					continue
				}
				flushSurrogate()
				p.emitRune('\u00AD')
			case '_':
				p.pos++
				if skipChars > 0 {
					skipChars--
					continue
				}
				flushSurrogate()
				p.emitRune('\u2011')
			case '*':
				p.pos++
				// Ignorable destination marker \*
				if p.pos < n && p.src[p.pos] == '\\' {
					ctrl, hasParam, param := p.readControlWord()
					// Handle whitelisted \* destinations (\shppict, \listtable, \listoverridetable, \fldinst).
					if !p.handleStarDestination(ctrl, hasParam, param) {
						p.state.dest = rtfDestSkip
					}
				} else {
					p.state.dest = rtfDestSkip
				}
			case '\'':
				p.pos++
				if p.pos+2 <= n {
					if bVal, err := hex.DecodeString(p.src[p.pos : p.pos+2]); err == nil && len(bVal) == 1 {
						p.pos += 2
						if skipChars > 0 {
							skipChars--
							continue
						}
						flushSurrogate()
						hexBuf := []byte{bVal[0]}
						for p.pos+4 <= n && p.src[p.pos] == '\\' && p.src[p.pos+1] == '\'' {
							if nb, err2 := hex.DecodeString(p.src[p.pos+2 : p.pos+4]); err2 == nil && len(nb) == 1 {
								hexBuf = append(hexBuf, nb[0])
								p.pos += 4
							} else {
								break
							}
						}
						cp := p.activeCodepage()
						if cp == 65001 && utf8.Valid(hexBuf) {
							for _, r := range string(hexBuf) {
								p.emitRune(r)
							}
						} else {
							decoded := decodeSingleByteCodepage(hexBuf, cp)
							for _, r := range decoded {
								p.emitRune(r)
							}
						}
						continue
					}
				}
			default:
				if (esc >= 'a' && esc <= 'z') || (esc >= 'A' && esc <= 'Z') {
					p.pos-- // step back onto '\' for readControlWord
					ctrl, hasParam, param := p.readControlWord()
					if ctrl == "bin" && hasParam && param > 0 {
						flushSurrogate()
						skipChars = 0
						avail := n - p.pos
						skip := param
						if skip > avail {
							skip = avail
						}
						if p.state.dest == rtfDestPict && len(p.pictBin) < MaxImageBytes {
							take := skip
							if rem := MaxImageBytes - len(p.pictBin); take > rem {
								take = rem
							}
							p.pictBin = append(p.pictBin, p.src[p.pos:p.pos+take]...)
						}
						p.pos += skip
						continue
					}
					if ctrl == "u" && hasParam {
						// Convert signed 16-bit \uN to uint16
						code := uint16(int16(param))
						if code >= 0xD800 && code <= 0xDBFF {
							flushSurrogate()
							pendingHighSurrogate = code
						} else if code >= 0xDC00 && code <= 0xDFFF && pendingHighSurrogate != 0 {
							r := utf16.DecodeRune(rune(pendingHighSurrogate), rune(code))
							pendingHighSurrogate = 0
							p.emitRune(r)
						} else {
							flushSurrogate()
							p.emitRune(rune(code))
						}
						skipChars = p.state.ucSkip
						continue
					}
					flushSurrogate()
					skipChars = 0
					p.handleControlWord(ctrl, hasParam, param)
				} else {
					p.pos++
				}
			}
		default:
			if p.state.dest == rtfDestPict {
				if (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F') {
					p.pictHex.WriteByte(ch)
				}
				p.pos++
				continue
			}
			if ch < 0x80 {
				if p.state.dest == rtfDestBody && skipChars == 0 && ch >= 0x20 {
					start := p.pos
					p.pos++
					for p.pos < n {
						c2 := p.src[p.pos]
						if c2 < 0x20 || c2 >= 0x80 || c2 == '{' || c2 == '}' || c2 == '\\' {
							break
						}
						p.pos++
					}
					flushSurrogate()
					p.appendASCII(p.src[start:p.pos])
					continue
				}
				p.pos++
				if skipChars > 0 {
					skipChars--
					continue
				}
				flushSurrogate()
				p.emitRune(rune(ch))
				continue
			}
			cp := p.activeCodepage()
			// Only interpret multi-byte UTF-8 when the active RTF codepage is UTF-8 (65001) or unspecified.
			if cp == 65001 || cp == 0 {
				r, size := utf8.DecodeRuneInString(p.src[p.pos:])
				if !(r == utf8.RuneError && size == 1) {
					p.pos += size
					if skipChars > 0 {
						skipChars--
						continue
					}
					flushSurrogate()
					p.emitRune(r)
					continue
				}
			}
			// Batch contiguous high bytes so multi-byte DBCS codepages (932/936/949/950) decode whole characters cleanly.
			rawStart := p.pos
			for p.pos < n && p.src[p.pos] >= 0x80 && (p.pos-rawStart) < 4096 {
				p.pos++
			}
			rawSeg := []byte(p.src[rawStart:p.pos])
			if skipChars > 0 {
				if skipChars >= len(rawSeg) {
					skipChars -= len(rawSeg)
					continue
				}
				rawSeg = rawSeg[skipChars:]
				skipChars = 0
			}
			flushSurrogate()
			for _, dr := range decodeSingleByteCodepage(rawSeg, cp) {
				p.emitRune(dr)
			}
		}
	}
	flushSurrogate()
}

func (p *rtfParser) readControlWord() (name string, hasParam bool, param int) {
	n := len(p.src)
	if p.pos < n && p.src[p.pos] == '\\' {
		p.pos++
	}
	start := p.pos
	for p.pos < n {
		c := p.src[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			p.pos++
		} else {
			break
		}
	}
	name = p.src[start:p.pos]
	if p.pos < n {
		c := p.src[p.pos]
		if c == '-' || (c >= '0' && c <= '9') {
			pStart := p.pos
			p.pos++
			for p.pos < n && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
				p.pos++
			}
			v, err := strconv.Atoi(p.src[pStart:p.pos])
			if err == nil {
				hasParam = true
				param = v
			}
		}
	}
	// Single optional trailing space delimits control word.
	if p.pos < n && p.src[p.pos] == ' ' {
		p.pos++
	}
	return name, hasParam, param
}

func (p *rtfParser) pushGroup() {
	p.charPropsValid = false
	if len(p.stack) >= MaxRTFGroupDepth {
		p.excessDepth++
		return
	}
	cp := p.state
	p.stack = append(p.stack, cp)
}

func (p *rtfParser) popGroup() {
	if p.excessDepth > 0 {
		p.excessDepth--
		return
	}
	if len(p.stack) == 0 {
		return
	}
	closing := p.state
	if p.sub != nil && len(p.stack) == p.sub.depth {
		p.finishSubFootnote()
	}
	prev := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]

	switch closing.dest {
	case rtfDestFontEntry:
		if p.curFontID >= 0 {
			name := strings.TrimSpace(strings.TrimSuffix(p.curFontName.String(), ";"))
			if name != "" || p.curFontCS >= 0 || p.curFontCPG > 0 {
				p.fonts[p.curFontID] = &rtfFontEntry{
					id:      p.curFontID,
					name:    name,
					charset: p.curFontCS,
					cpg:     p.curFontCPG,
				}
			}
		}
		p.curFontID = -1
		p.curFontName.Reset()
		p.curFontCS = -1
		p.curFontCPG = 0
	case rtfDestFontTbl:
		if p.hasDeff {
			if fe, ok := p.fonts[p.defaultFontID]; ok {
				if fe.cpg > 0 {
					p.defaultCodepage = fe.cpg
				} else if fe.charset >= 0 {
					if cp := charsetToCodepage(fe.charset); cp > 0 {
						p.defaultCodepage = cp
					}
				}
			}
		}
	case rtfDestStyleEntry:
		if p.curStyle != nil {
			name := strings.TrimSpace(strings.TrimSuffix(p.curStyleName.String(), ";"))
			p.curStyle.name = name
			p.curStyle.para = p.paraPropsFromGroup(closing)
			p.curStyle.char = p.charPropsFromGroup(closing)
			p.styles[p.curStyle.id] = p.curStyle
			p.curStyle = nil
		}
		p.curStyleName.Reset()
	case rtfDestInfoField:
		val := strings.TrimSpace(closing.infoField)
		txt := strings.TrimSpace(p.infoText.String())
		if txt != "" {
			switch val {
			case "title":
				p.doc.Metadata.Title = txt
			case "author":
				p.doc.Metadata.Author = txt
			case "subject":
				p.doc.Metadata.Subject = txt
			case "doccomm":
				p.doc.Metadata.Description = txt
			case "keywords":
				for _, kw := range strings.FieldsFunc(txt, func(r rune) bool { return r == ',' || r == ';' }) {
					if t := strings.TrimSpace(kw); t != "" {
						p.doc.Metadata.Keywords = append(p.doc.Metadata.Keywords, t)
					}
				}
			}
		}
		p.infoText.Reset()
	case rtfDestInfoDate:
		if p.infoYr > 0 && p.infoMo > 0 && p.infoDy > 0 {
			formatted := fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:00", p.infoYr, p.infoMo, p.infoDy, p.infoHr, p.infoMin)
			switch p.infoDateField {
			case "creatim":
				p.doc.Metadata.Created = formatted
			case "revtim":
				p.doc.Metadata.Modified = formatted
			}
		}
		p.infoDateField = ""
	case rtfDestFieldInst:
		instr := p.fieldInst.String()
		p.fieldInst.Reset()
		if link := parseFieldHyperlinkTarget(instr); link != "" {
			prev.hyperlink = link
		}
		if isTOCFieldInstr(instr) {
			prev.inTOC = true
		}
	case rtfDestShp:
		if !p.shpRead && ((p.hasShpType && (p.shpShapeType == 20 || p.shpShapeType == 32)) || (p.hasShpRect && p.shpBottom == p.shpTop && p.shpRight > p.shpLeft)) {
			p.flushRunText()
			p.ensurePara()
			p.curPara.Runs = append(p.curPara.Runs, Run{IsRule: true})
		}
		p.shpRead = false
		p.hasShpRect = false
		p.hasShpType = false
		p.curShpPropName = ""
	case rtfDestShpProp:
		p.curShpPropName = ""
	case rtfDestShpName:
		p.curShpPropName = strings.TrimSpace(p.shpPropName.String())
		p.shpPropName.Reset()
	case rtfDestShpVal:
		val := strings.TrimSpace(p.shpPropVal.String())
		p.shpPropVal.Reset()
		if strings.EqualFold(p.curShpPropName, "shapeType") {
			if st, err := strconv.Atoi(val); err == nil {
				p.shpShapeType = st
				p.hasShpType = true
			}
		}
	case rtfDestAtnDate:
		if p.cmtYr > 0 {
			p.pendingCmtDate.Reset()
			p.pendingCmtDate.WriteString(fmt.Sprintf("%04d-%02d-%02d %02d:%02d", p.cmtYr, p.cmtMo, p.cmtDy, p.cmtHr, p.cmtMin))
		}
	case rtfDestPict:
		p.finishPict()
	case rtfDestBkmkStart:
		bm := strings.TrimSpace(p.curBkmk.String())
		p.curBkmk.Reset()
		if bm != "" && bm != "_GoBack" {
			p.ensurePara()
			p.curPara.Bookmarks = append(p.curPara.Bookmarks, bm)
		}
	case rtfDestListLevelText:
		// Trim RTF string delimiter ';' and length byte already filtered in emitRune.
		txt := strings.TrimSuffix(p.curListName.String(), ";")
		p.curListName.Reset()
		p.curListName.WriteString(txt)
	case rtfDestListLevel:
		if p.curAbsList != nil && p.curListLvl != nil {
			if p.curListName.Len() > 0 {
				txt := strings.TrimSuffix(p.curListName.String(), ";")
				if txt != "" {
					p.curListLvl.LevelText = txt
				}
			}
			p.curAbsList.Levels[p.curListLvlIdx] = p.curListLvl
			p.curListLvl = nil
			p.curListLvlIdx++
		}
		p.curListName.Reset()
	case rtfDestListEntry:
		if p.curAbsList != nil {
			if p.doc.Numbering == nil {
				p.doc.Numbering = NewNumbering()
			}
			p.doc.Numbering.Abstracts[p.curAbsList.ID] = p.curAbsList
			p.curAbsList = nil
		}
	case rtfDestListOverride:
		if p.curLFO != nil {
			if p.doc.Numbering == nil {
				p.doc.Numbering = NewNumbering()
			}
			p.doc.Numbering.Nums[p.curLFO.NumID] = p.curLFO
			p.curLFO = nil
		}
	}

	p.charPropsValid = false
	p.state = prev
}

func (p *rtfParser) handleStarDestination(ctrl string, hasParam bool, param int) bool {
	switch ctrl {
	case "shppict":
		p.sawShpPict = true
		return true
	case "fldrslt":
		return true
	case "fldinst":
		p.state.dest = rtfDestFieldInst
		p.fieldInst.Reset()
		return true
	case "listtable":
		p.state.dest = rtfDestListTable
		return true
	case "listoverridetable":
		p.state.dest = rtfDestListOverrideTbl
		return true
	case "nesttableprops":
		p.state.inNestProps = true
		p.state.inTable = true
		if p.state.itap < 2 {
			p.state.itap = 2
		}
		return true
	case "annotation", "atnid", "atnauthor", "atndate", "shpinst", "bkmkstart", "object":
		p.handleControlWord(ctrl, hasParam, param)
		return true
	case "objdata", "objclass", "objname", "bkmkend", "revtbl":
		p.state.dest = rtfDestSkip
		return true
	default:
		_ = hasParam
		_ = param
		return false
	}
}

func (p *rtfParser) handleControlWord(ctrl string, hasParam bool, param int) {
	p.charPropsValid = false
	// Always handle nested destination changes cleanly.
	if p.state.dest == rtfDestSkip {
		return
	}
	if (ctrl == "ansicpg" || ctrl == "cpg") && hasParam {
		if p.state.dest == rtfDestFontEntry {
			p.curFontCPG = uint16(param)
			return
		}
		if ctrl == "ansicpg" {
			p.defaultCodepage = uint16(param)
		}
		p.state.codepage = uint16(param)
		return
	}
	if ctrl == "mac" && p.state.dest == rtfDestBody {
		p.defaultCodepage = 10000
		p.state.codepage = 10000
		return
	}
	if ctrl == "pc" && p.state.dest == rtfDestBody {
		p.defaultCodepage = 437
		p.state.codepage = 437
		return
	}
	if ctrl == "pca" && p.state.dest == rtfDestBody {
		p.defaultCodepage = 850
		p.state.codepage = 850
		return
	}
	if ctrl == "deff" && hasParam && p.state.dest == rtfDestBody {
		p.defaultFontID = param
		p.hasDeff = true
		p.state.fontID = param
		return
	}
	if ctrl == "uc" && hasParam {
		p.state.ucSkip = param
		return
	}

	switch ctrl {
	case "fonttbl":
		p.state.dest = rtfDestFontTbl
		return
	case "colortbl":
		p.state.dest = rtfDestColorTbl
		p.colors = nil
		p.curColorR, p.curColorG, p.curColorB = 0, 0, 0
		p.curColorValid = false
		return
	case "stylesheet":
		p.state.dest = rtfDestStylesheet
		return
	case "info":
		p.state.dest = rtfDestInfo
		return
	case "listtable":
		p.state.dest = rtfDestListTable
		return
	case "listoverridetable":
		p.state.dest = rtfDestListOverrideTbl
		return
	case "pict":
		if p.state.dest == rtfDestShp || p.state.dest == rtfDestShpInst || p.state.dest == rtfDestShpProp || p.state.dest == rtfDestShpName || p.state.dest == rtfDestShpVal {
			p.state.dest = rtfDestSkip
			return
		}
		p.flushRunText()
		p.state.dest = rtfDestPict
		p.pictExt = "png"
		p.pictHex.Reset()
		p.pictBin = nil
		p.pictSkip = false
		return
	case "nonshppict":
		if p.sawShpPict {
			p.sawShpPict = false
			p.state.dest = rtfDestSkip
		}
		return
	case "bkmkstart":
		p.state.dest = rtfDestBkmkStart
		p.curBkmk.Reset()
		return
	case "object":
		p.state.dest = rtfDestObject
		return
	case "result":
		if p.state.dest == rtfDestObject {
			p.state.dest = rtfDestBody
		}
		return
	case "objdata", "objclass", "objname", "nonesttables", "listtext", "pntext", "falt",
		"ftnsep", "ftnsepc", "ftncn", "aftnsep", "aftnsepc", "aftncn",
		"xe", "tc", "rxe", "bkmkend",
		"themedata", "colorschememapping", "latentstyles", "datastore", "generator":
		p.state.dest = rtfDestSkip
		return
	case "header", "headerl", "headerr", "headerf", "footer", "footerl", "footerr", "footerf":
		if p.state.dest != rtfDestBody || p.sub != nil || p.excessDepth > 0 || p.state.inTable {
			p.state.dest = rtfDestSkip
			return
		}
		isFooter := strings.HasPrefix(ctrl, "footer")
		slot := "default"
		if strings.HasSuffix(ctrl, "l") {
			slot = "even"
		} else if strings.HasSuffix(ctrl, "f") {
			slot = "first"
		}
		p.startSubState(rtfSubHeaderFooter)
		p.sub.isFooter = isFooter
		p.sub.hfSlot = slot
		return
	case "annotation":
		if p.state.dest != rtfDestBody || p.sub != nil || p.excessDepth > 0 || len(p.doc.Comments) >= 50000 {
			p.state.dest = rtfDestSkip
			return
		}
		p.startSubState(rtfSubComment)
		return
	case "atnid":
		p.state.dest = rtfDestAtnID
		p.pendingCmtID.Reset()
		return
	case "atnauthor":
		p.state.dest = rtfDestAtnAuthor
		p.pendingCmtAuthor.Reset()
		return
	case "atndate":
		p.state.dest = rtfDestAtnDate
		p.pendingCmtDate.Reset()
		p.cmtYr, p.cmtMo, p.cmtDy, p.cmtHr, p.cmtMin = 0, 0, 0, 0, 0
		return
	case "atrfstart", "atrfend", "atnref":
		p.state.dest = rtfDestSkip
		return
	case "shp":
		if p.state.dest == rtfDestBody && p.sub == nil && p.excessDepth == 0 {
			p.state.dest = rtfDestShp
			p.shpRead = false
			p.hasShpRect = false
			p.hasShpType = false
			p.shpLeft, p.shpTop, p.shpRight, p.shpBottom = 0, 0, 0, 0
			p.shpShapeType = 0
			p.curShpPropName = ""
		} else {
			p.state.dest = rtfDestSkip
		}
		return
	case "footnote":
		if p.state.dest != rtfDestBody || p.sub != nil || p.excessDepth > 0 || len(p.doc.Footnotes)+len(p.doc.Endnotes) >= 5000 {
			p.state.dest = rtfDestSkip
			return
		}
		p.startSubState(rtfSubFootnote)
		return
	case "field":
		p.state.hyperlink = ""
		return
	case "fldinst":
		p.state.dest = rtfDestFieldInst
		p.fieldInst.Reset()
		return
	case "fldrslt":
		p.state.dest = rtfDestBody
		return
	}

	switch p.state.dest {
	case rtfDestFontTbl:
		if ctrl == "f" && hasParam {
			p.state.dest = rtfDestFontEntry
			p.curFontID = param
			p.curFontName.Reset()
			p.curFontCS = -1
			p.curFontCPG = 0
		}
		return
	case rtfDestFontEntry:
		if ctrl == "fcharset" && hasParam {
			p.curFontCS = param
		} else if ctrl == "cpg" && hasParam {
			p.curFontCPG = uint16(param)
		}
		return
	case rtfDestColorTbl:
		switch ctrl {
		case "red":
			p.curColorR = clampInt(param, 0, 255)
			p.curColorValid = true
		case "green":
			p.curColorG = clampInt(param, 0, 255)
			p.curColorValid = true
		case "blue":
			p.curColorB = clampInt(param, 0, 255)
			p.curColorValid = true
		}
		return
	case rtfDestStylesheet:
		if (ctrl == "s" || ctrl == "cs") && hasParam {
			p.state.dest = rtfDestStyleEntry
			p.curStyle = &rtfStyleEntry{id: param}
			if ctrl == "s" {
				p.state.paraStyleID = param
				p.state.hasParaStyle = true
			}
			p.curStyleName.Reset()
			p.handleParaCharControl(ctrl, hasParam, param)
		}
		return
	case rtfDestStyleEntry:
		if ctrl == "sbasedon" && hasParam && p.curStyle != nil {
			p.curStyle.basedOn = param
			p.curStyle.hasBasedOn = true
			return
		}
		p.handleParaCharControl(ctrl, hasParam, param)
		return
	case rtfDestInfo:
		switch ctrl {
		case "title", "author", "subject", "keywords", "doccomm":
			p.state.dest = rtfDestInfoField
			p.state.infoField = ctrl
			p.infoText.Reset()
		case "creatim", "revtim":
			p.state.dest = rtfDestInfoDate
			p.infoDateField = ctrl
			p.infoYr, p.infoMo, p.infoDy, p.infoHr, p.infoMin = 0, 0, 0, 0, 0
		}
		return
	case rtfDestInfoDate:
		if hasParam {
			switch ctrl {
			case "yr":
				p.infoYr = param
			case "mo":
				p.infoMo = param
			case "dy":
				p.infoDy = param
			case "hr":
				p.infoHr = param
			case "min":
				p.infoMin = param
			}
		}
		return
	case rtfDestListTable:
		if ctrl == "list" {
			p.state.dest = rtfDestListEntry
			p.curAbsList = &AbstractNum{Levels: make(map[int]*NumLevel)}
			p.curListLvlIdx = 0
		}
		return
	case rtfDestListEntry:
		switch ctrl {
		case "listid":
			if hasParam && p.curAbsList != nil {
				p.curAbsList.ID = param
			}
		case "listlevel":
			p.state.dest = rtfDestListLevel
			p.curListLvl = &NumLevel{Level: p.curListLvlIdx, Start: 1, Format: "decimal"}
			p.curListName.Reset()
		}
		return
	case rtfDestListLevelText:
		return
	case rtfDestListLevel:
		switch ctrl {
		case "leveltext":
			p.state.dest = rtfDestListLevelText
			p.curListName.Reset()
			p.curListLvlTextHasLen = false
		case "levelnumbers":
			p.state.dest = rtfDestSkip
		case "levelnfc":
			if p.curListLvl != nil {
				p.curListLvl.Format = msonfcFormat(byte(param))
			}
		case "levelstartat":
			if p.curListLvl != nil {
				p.curListLvl.Start = param
			}
		}
		return
	case rtfDestListOverrideTbl:
		if ctrl == "listoverride" {
			p.state.dest = rtfDestListOverride
			p.curLFO = &NumInstance{StartOverrides: make(map[int]int)}
		}
		return
	case rtfDestListOverride:
		if p.curLFO != nil {
			switch ctrl {
			case "listid":
				p.curLFO.AbstractNumID = param
			case "ls":
				p.curLFO.NumID = param
			}
		}
		return
	case rtfDestShp:
		switch ctrl {
		case "shpinst":
			p.state.dest = rtfDestShpInst
		case "shpleft":
			if hasParam {
				p.shpLeft = param
				p.hasShpRect = true
			}
		case "shptop":
			if hasParam {
				p.shpTop = param
				p.hasShpRect = true
			}
		case "shpright":
			if hasParam {
				p.shpRight = param
				p.hasShpRect = true
			}
		case "shpbottom":
			if hasParam {
				p.shpBottom = param
				p.hasShpRect = true
			}
		case "shptxt":
			if p.sub == nil && p.excessDepth == 0 {
				p.startSubState(rtfSubTextBox)
			} else {
				p.state.dest = rtfDestSkip
			}
		case "shprslt":
			p.state.dest = rtfDestSkip
		}
		return
	case rtfDestShpInst:
		switch ctrl {
		case "shpleft":
			if hasParam {
				p.shpLeft = param
				p.hasShpRect = true
			}
		case "shptop":
			if hasParam {
				p.shpTop = param
				p.hasShpRect = true
			}
		case "shpright":
			if hasParam {
				p.shpRight = param
				p.hasShpRect = true
			}
		case "shpbottom":
			if hasParam {
				p.shpBottom = param
				p.hasShpRect = true
			}
		case "sp":
			p.state.dest = rtfDestShpProp
			p.curShpPropName = ""
		case "sn":
			p.state.dest = rtfDestShpName
			p.shpPropName.Reset()
		case "sv":
			p.state.dest = rtfDestShpVal
			p.shpPropVal.Reset()
		case "shptxt":
			if p.sub == nil && p.excessDepth == 0 {
				p.startSubState(rtfSubTextBox)
			} else {
				p.state.dest = rtfDestSkip
			}
		case "shprslt":
			p.state.dest = rtfDestSkip
		}
		return
	case rtfDestShpProp:
		switch ctrl {
		case "sn":
			p.state.dest = rtfDestShpName
			p.shpPropName.Reset()
		case "sv":
			p.state.dest = rtfDestShpVal
			p.shpPropVal.Reset()
		}
		return
	case rtfDestShpName, rtfDestShpVal:
		return
	case rtfDestAtnID, rtfDestAtnAuthor:
		return
	case rtfDestAtnDate:
		if hasParam {
			switch ctrl {
			case "yr":
				p.cmtYr = param
			case "mo":
				p.cmtMo = param
			case "dy":
				p.cmtDy = param
			case "hr":
				p.cmtHr = param
			case "min":
				p.cmtMin = param
			}
		}
		return
	case rtfDestPict:
		switch ctrl {
		case "pngblip":
			p.pictExt = "png"
		case "jpegblip":
			p.pictExt = "jpg"
		case "dibitmap", "wbitmap":
			p.pictExt = "bmp"
		case "emfblip":
			p.pictExt = "emf"
		case "wmetafile":
			p.pictExt = "wmf"
		}
		return
	case rtfDestFieldInst:
		return
	}

	if p.sub != nil {
		switch ctrl {
		case "ftnalt":
			p.sub.endnote = true
			return
		case "chftn":
			return
		}
	}

	// Body processing:
	switch ctrl {
	case "par", "line":
		if ctrl == "line" {
			p.flushRunText()
			p.ensurePara()
			p.curPara.Runs = append(p.curPara.Runs, Run{Props: p.charPropsFromGroup(p.state), IsLineBreak: true})
		} else {
			p.flushParagraph()
		}
	case "sect":
		if p.state.dest == rtfDestBody && p.sub == nil && !p.state.inTable {
			p.flushParagraph()
			p.flushTable()
			p.commitSectionHF()
		}
	case "page":
		p.flushParagraph()
		p.blocks = append(p.blocks, NewParaBlock(&Paragraph{PageBreakBefore: true, Runs: []Run{{IsPageBreak: true}}}))
	case "tab":
		p.flushRunText()
		p.ensurePara()
		p.curPara.Runs = append(p.curPara.Runs, Run{Props: p.charPropsFromGroup(p.state), IsTab: true, Hyperlink: p.state.hyperlink})
	case "emdash":
		p.appendTextRune('\u2014')
	case "endash":
		p.appendTextRune('\u2013')
	case "lquote":
		p.appendTextRune('\u2018')
	case "rquote":
		p.appendTextRune('\u2019')
	case "ldblquote":
		p.appendTextRune('\u201C')
	case "rdblquote":
		p.appendTextRune('\u201D')
	case "bullet":
		p.appendTextRune('•')
	case "trowd":
		p.flushParagraph()
		f := p.targetTableFrame()
		f.rowHeader = false
		f.cellDefs = nil
		f.cellIdx = 0
		if f.table == nil {
			f.table = &Table{}
		}
	case "trhdr":
		p.targetTableFrame().rowHeader = true
	case "clmgf":
		p.ensureCellDef().mergeFirst = true
	case "clmrg":
		p.ensureCellDef().mergeCont = true
	case "clvmgf":
		p.ensureCellDef().vmerge = "restart"
	case "clvmrg":
		p.ensureCellDef().vmerge = "continue"
	case "clvertalt":
		p.ensureCellDef().vAlign = "top"
	case "clvertalc":
		p.ensureCellDef().vAlign = "center"
	case "clvertalb":
		p.ensureCellDef().vAlign = "bottom"
	case "clcbpat":
		if hasParam && param >= 0 && param < len(p.colors) && p.colors[param] != "" {
			p.ensureCellDef().shadingHex = p.colors[param]
		}
	case "cellx":
		def := p.ensureCellDef()
		if hasParam {
			def.right = param
		}
		f := p.targetTableFrame()
		if len(f.cellDefs) < MaxTableCols {
			f.cellDefs = append(f.cellDefs, rtfTableCellDef{})
		}
	case "intbl":
		p.state.inTable = true
		if p.state.itap == 0 {
			p.state.itap = 1
		}
	case "itap":
		if hasParam && param >= 0 {
			p.state.itap = param
			if param <= 1 {
				p.collapseTableFramesTo(1)
			}
		}
	case "cell":
		p.collapseTableFramesTo(1)
		p.flushCell(0)
	case "nestcell":
		p.flushCell(p.nestedFrameIdx())
	case "row":
		p.collapseTableFramesTo(1)
		p.flushTableRow(0)
	case "nestrow":
		p.flushTableRow(p.nestedFrameIdx())
	default:
		p.handleParaCharControl(ctrl, hasParam, param)
	}
}

func (p *rtfParser) nestedFrameIdx() int {
	depth := p.state.itap
	if depth < 2 {
		depth = 2
	}
	if depth > MaxTableDepth {
		depth = MaxTableDepth
	}
	return depth - 1
}

func (p *rtfParser) frameAt(idx int) *rtfTableFrame {
	if idx < 0 {
		idx = 0
	}
	if idx >= MaxTableDepth {
		idx = MaxTableDepth - 1
	}
	for len(p.tableFrames) <= idx {
		p.tableFrames = append(p.tableFrames, &rtfTableFrame{table: &Table{}})
	}
	return p.tableFrames[idx]
}

func (p *rtfParser) targetTableFrame() *rtfTableFrame {
	if p.state.inNestProps {
		return p.frameAt(p.nestedFrameIdx())
	}
	if p.state.itap >= 2 {
		return p.frameAt(p.nestedFrameIdx())
	}
	return p.frameAt(0)
}

func (p *rtfParser) ensureCellDef() *rtfTableCellDef {
	f := p.targetTableFrame()
	if len(f.cellDefs) == 0 {
		f.cellDefs = append(f.cellDefs, rtfTableCellDef{})
	}
	return &f.cellDefs[len(f.cellDefs)-1]
}

func (p *rtfParser) handleParaCharControl(ctrl string, hasParam bool, param int) {
	switch ctrl {
	case "pard":
		p.state.align = AlignUnset
		p.state.hasParaStyle = false
		p.state.paraStyleID = 0
		p.state.outlineLvl = nil
		p.state.indentLeft = nil
		p.state.indentRight = nil
		p.state.firstLine = nil
		p.state.spaceBefore = nil
		p.state.spaceAfter = nil
		p.state.lineSpacingRaw = 0
		p.state.lineSpacingMult = 0
		p.state.shadingHex = ""
		p.state.ls = nil
		p.state.ilvl = nil
		p.state.keepNext = TriUnset
		p.state.pageBreakBef = TriUnset
		p.state.hasLeftBorder = false
		p.state.inTable = false
		p.state.itap = 0
	case "plain":
		p.state.bold = TriUnset
		p.state.italic = TriUnset
		p.state.underline = ""
		p.state.strike = TriUnset
		p.state.caps = TriUnset
		p.state.smallCaps = TriUnset
		p.state.hidden = TriUnset
		p.state.fontSizePt = nil
		p.state.colorIdx = -1
		p.state.highlightIx = -1
		p.state.vertAlign = ""
	case "s":
		if hasParam {
			p.state.paraStyleID = param
			p.state.hasParaStyle = true
		}
	case "ql":
		p.state.align = AlignLeft
	case "qc":
		p.state.align = AlignCenter
	case "qr":
		p.state.align = AlignRight
	case "qj":
		p.state.align = AlignJustify
	case "outlinelevel":
		if hasParam {
			v := param
			p.state.outlineLvl = &v
		}
	case "li":
		if hasParam {
			v := float64(param) / 20.0
			p.state.indentLeft = &v
		}
	case "ri":
		if hasParam {
			v := float64(param) / 20.0
			p.state.indentRight = &v
		}
	case "fi":
		if hasParam {
			v := float64(param) / 20.0
			p.state.firstLine = &v
		}
	case "sb":
		if hasParam {
			v := float64(param) / 20.0
			p.state.spaceBefore = &v
		}
	case "sa":
		if hasParam {
			v := float64(param) / 20.0
			p.state.spaceAfter = &v
		}
	case "sl":
		if hasParam {
			p.state.lineSpacingRaw = param
		}
	case "slmult":
		if hasParam {
			p.state.lineSpacingMult = param
		}
	case "ls":
		if hasParam {
			v := param
			p.state.ls = &v
		}
	case "ilvl":
		if hasParam {
			v := param
			p.state.ilvl = &v
		}
	case "keepn":
		if hasParam && param == 0 {
			p.state.keepNext = TriFalse
		} else {
			p.state.keepNext = TriTrue
		}
	case "pagebb":
		if hasParam && param == 0 {
			p.state.pageBreakBef = TriFalse
		} else {
			p.state.pageBreakBef = TriTrue
		}
	case "brdrl":
		p.state.hasLeftBorder = true
	case "b":
		if hasParam && param == 0 {
			p.state.bold = TriFalse
		} else {
			p.state.bold = TriTrue
		}
	case "i":
		if hasParam && param == 0 {
			p.state.italic = TriFalse
		} else {
			p.state.italic = TriTrue
		}
	case "ul", "uldb", "ulw":
		if hasParam && param == 0 {
			p.state.underline = "none"
		} else {
			p.state.underline = "single"
		}
	case "ulnone":
		p.state.underline = "none"
	case "strike":
		if hasParam && param == 0 {
			p.state.strike = TriFalse
		} else {
			p.state.strike = TriTrue
		}
	case "caps":
		if hasParam && param == 0 {
			p.state.caps = TriFalse
		} else {
			p.state.caps = TriTrue
		}
	case "scaps":
		if hasParam && param == 0 {
			p.state.smallCaps = TriFalse
		} else {
			p.state.smallCaps = TriTrue
		}
	case "v":
		if hasParam && param == 0 {
			p.state.hidden = TriFalse
		} else {
			p.state.hidden = TriTrue
		}
	case "super":
		p.state.vertAlign = "superscript"
	case "sub":
		p.state.vertAlign = "subscript"
	case "nosupersub":
		p.state.vertAlign = "baseline"
	case "fs":
		if hasParam && param > 0 {
			sz := float64(param) / 2.0
			p.state.fontSizePt = &sz
		}
	case "f":
		if hasParam {
			p.state.fontID = param
			if fe, ok := p.fonts[param]; ok {
				if fe.cpg > 0 {
					p.state.codepage = fe.cpg
				} else if fe.charset >= 0 {
					if cp := charsetToCodepage(fe.charset); cp > 0 {
						p.state.codepage = cp
					}
				}
			}
		}
	case "cf":
		if hasParam {
			p.state.colorIdx = param
		}
	case "highlight", "chcbpat":
		if hasParam {
			p.state.highlightIx = param
		}
	case "cbpat":
		if hasParam && param >= 0 && param < len(p.colors) && p.colors[param] != "" {
			p.state.shadingHex = p.colors[param]
		}
	}
}

func (p *rtfParser) emitRune(r rune) {
	switch p.state.dest {
	case rtfDestBody:
		p.appendTextRune(r)
	case rtfDestFontEntry:
		p.curFontName.WriteRune(r)
	case rtfDestColorTbl:
		if r == ';' {
			if p.curColorValid {
				p.colors = append(p.colors, rgbHex(byte(p.curColorR), byte(p.curColorG), byte(p.curColorB)))
			} else {
				p.colors = append(p.colors, "")
			}
			p.curColorR, p.curColorG, p.curColorB = 0, 0, 0
			p.curColorValid = false
		}
	case rtfDestStyleEntry:
		p.curStyleName.WriteRune(r)
	case rtfDestInfoField:
		p.infoText.WriteRune(r)
	case rtfDestFieldInst:
		p.fieldInst.WriteRune(r)
	case rtfDestListLevelText:
		if !p.curListLvlTextHasLen {
			p.curListLvlTextHasLen = true
			if r <= 0xFF {
				return
			}
		}
		if r >= 0 && r <= 8 {
			p.curListName.WriteString(fmt.Sprintf("%%%d", int(r)+1))
		} else if r >= 0x20 {
			p.curListName.WriteRune(BulletRune(r))
		}
	case rtfDestListLevel:
		p.curListName.WriteRune(BulletRune(r))
	case rtfDestAtnID:
		p.pendingCmtID.WriteRune(r)
	case rtfDestAtnAuthor:
		p.pendingCmtAuthor.WriteRune(r)
	case rtfDestAtnDate:
		p.pendingCmtDate.WriteRune(r)
	case rtfDestBkmkStart:
		p.curBkmk.WriteRune(r)
	case rtfDestShpName:
		p.shpPropName.WriteRune(r)
	case rtfDestShpVal:
		p.shpPropVal.WriteRune(r)
	}
}

func (p *rtfParser) activeCharProps() CharProps {
	if !p.charPropsValid {
		p.cachedCharProps = p.charPropsFromGroup(p.state)
		p.charPropsValid = true
	}
	return p.cachedCharProps
}

func (p *rtfParser) appendASCII(s string) {
	if s == "" {
		return
	}
	p.ensurePara()
	cp := p.activeCharProps()
	link := p.state.hyperlink
	if p.hasCurRun && (!charPropsEqual(p.curRunChar, cp) || p.curRunLink != link) {
		p.flushRunText()
	}
	p.curRunChar = cp
	p.curRunLink = link
	p.hasCurRun = true
	p.curRunText.WriteString(s)
}

func (p *rtfParser) appendTextRune(r rune) {
	if r < 0x20 && r != '\t' {
		return
	}
	r = BulletRune(r)
	p.ensurePara()
	cp := p.activeCharProps()
	link := p.state.hyperlink
	if p.hasCurRun && (!charPropsEqual(p.curRunChar, cp) || p.curRunLink != link) {
		p.flushRunText()
	}
	p.curRunChar = cp
	p.curRunLink = link
	p.hasCurRun = true
	p.curRunText.WriteRune(r)
}

func (p *rtfParser) ensurePara() {
	if p.curPara == nil {
		p.curPara = &Paragraph{
			Props: p.paraPropsFromGroup(p.state),
			InTOC: p.state.inTOC,
		}
	}
}

func (p *rtfParser) flushRunText() {
	if p.curRunText.Len() == 0 {
		return
	}
	p.ensurePara()
	p.curPara.Runs = append(p.curPara.Runs, Run{
		Props:     p.curRunChar,
		Text:      p.curRunText.String(),
		Hyperlink: p.curRunLink,
	})
	p.curRunText.Reset()
	p.hasCurRun = false
}

func (p *rtfParser) flushParagraph() {
	p.flushRunText()
	if p.curPara == nil {
		return
	}
	// Apply latest paragraph state props cleanly (RTF often writes \qc or \outlinelevel anywhere before \par).
	latest := p.paraPropsFromGroup(p.state)
	p.curPara.Props = latest
	para := p.curPara
	p.curPara = nil

	if p.state.inTable || len(p.tableFrames) > 0 {
		if !p.state.inTable {
			p.flushTable()
			p.blocks = append(p.blocks, NewParaBlock(para))
			return
		}
		targetDepth := p.state.itap
		if targetDepth < 1 {
			targetDepth = 1
		}
		if len(p.tableFrames) > targetDepth {
			p.collapseTableFramesTo(targetDepth)
		}
		f := p.frameAt(targetDepth - 1)
		f.cellBlks = append(f.cellBlks, NewParaBlock(para))
		return
	}
	p.blocks = append(p.blocks, NewParaBlock(para))
}

func (p *rtfParser) flushCell(frameIdx int) {
	p.flushRunText()
	f := p.frameAt(frameIdx)
	if p.curPara != nil {
		p.curPara.Props = p.paraPropsFromGroup(p.state)
		f.cellBlks = append(f.cellBlks, NewParaBlock(p.curPara))
		p.curPara = nil
	}
	cell := TableCell{
		ColSpan: 1,
		Blocks:  f.cellBlks,
	}
	if f.cellIdx < len(f.cellDefs) {
		def := f.cellDefs[f.cellIdx]
		cell.ShadingHex = def.shadingHex
		cell.VMerge = def.vmerge
		cell.VAlign = def.vAlign
	}
	f.rowCells = append(f.rowCells, cell)
	f.cellBlks = nil
	f.cellIdx++
}

func (p *rtfParser) flushTableRow(frameIdx int) {
	p.flushRunText()
	f := p.frameAt(frameIdx)
	if p.curPara != nil {
		f.cellBlks = append(f.cellBlks, NewParaBlock(p.curPara))
		p.curPara = nil
	}
	if len(f.cellBlks) > 0 {
		p.flushCell(frameIdx)
	}
	if f.table == nil {
		f.table = &Table{}
	}
	// Retroactively apply cellDefs if \trowd/\cellx appeared after \nestcell (inside {\*\nesttableprops ...})
	for i := range f.rowCells {
		if i < len(f.cellDefs) {
			def := f.cellDefs[i]
			if f.rowCells[i].ShadingHex == "" && def.shadingHex != "" {
				f.rowCells[i].ShadingHex = def.shadingHex
			}
			if f.rowCells[i].VMerge == "" && def.vmerge != "" {
				f.rowCells[i].VMerge = def.vmerge
			}
			if f.rowCells[i].VAlign == "" && def.vAlign != "" {
				f.rowCells[i].VAlign = def.vAlign
			}
		}
	}
	// Apply horizontal \clmgf/\clmrg merges (only continue when opened by \clmgf) and record \cellxN rights.
	merged := make([]TableCell, 0, len(f.rowCells))
	rights := make([]int, 0, len(f.rowCells))
	inHMerge := false
	for i, c := range f.rowCells {
		var def rtfTableCellDef
		if i < len(f.cellDefs) {
			def = f.cellDefs[i]
		}
		if def.mergeFirst {
			inHMerge = true
		} else if def.mergeCont && inHMerge && len(merged) > 0 {
			if merged[len(merged)-1].ColSpan < MaxTableCols {
				merged[len(merged)-1].ColSpan++
			}
			merged[len(merged)-1].Blocks = append(merged[len(merged)-1].Blocks, c.Blocks...)
			if len(rights) > 0 && def.right > 0 {
				rights[len(rights)-1] = def.right
			}
			continue
		} else {
			inHMerge = false
		}
		merged = append(merged, c)
		rights = append(rights, def.right)
	}
	if len(merged) > 0 {
		f.table.Rows = append(f.table.Rows, TableRow{
			IsHeader: f.rowHeader,
			Cells:    merged,
		})
		f.tableRights = append(f.tableRights, rights)
	}
	f.rowCells = nil
	f.cellIdx = 0
}

func (p *rtfParser) collapseTableFramesTo(keepFrames int) {
	for len(p.tableFrames) > keepFrames {
		topIdx := len(p.tableFrames) - 1
		f := p.tableFrames[topIdx]
		if len(f.rowCells) > 0 || len(f.cellBlks) > 0 {
			p.flushTableRow(topIdx)
		}
		p.tableFrames = p.tableFrames[:topIdx]
		if f.table != nil && len(f.table.Rows) > 0 {
			applyRTFColumnGrid(f.table, f.tableRights)
			if len(p.tableFrames) > 0 {
				parent := p.tableFrames[len(p.tableFrames)-1]
				parent.cellBlks = append(parent.cellBlks, NewTableBlock(f.table))
			} else {
				p.blocks = append(p.blocks, NewTableBlock(f.table))
			}
		}
	}
}

func (p *rtfParser) flushTable() {
	p.collapseTableFramesTo(0)
}

func (p *rtfParser) startSubState(kind rtfSubKind) {
	p.flushRunText()
	p.sub = &rtfSubState{
		kind:    kind,
		depth:   len(p.stack),
		blocks:  p.blocks,
		curPara: p.curPara,
		runTxt:  p.curRunText.String(),
		runChar: p.curRunChar,
		runLink: p.curRunLink,
		hasRun:  p.hasCurRun,
		frames:  p.tableFrames,
	}
	p.blocks = nil
	p.curPara = nil
	p.curRunText.Reset()
	p.curRunChar = CharProps{}
	p.curRunLink = ""
	p.hasCurRun = false
	p.tableFrames = nil
	p.state.inTable = false
	p.state.itap = 0
	p.state.dest = rtfDestBody
}

func (p *rtfParser) commitSectionHF() {
	if !p.hasCurHF {
		return
	}
	if len(p.curHeaders.Default) > 0 || len(p.curHeaders.First) > 0 || len(p.curHeaders.Even) > 0 {
		p.doc.Headers = append(p.doc.Headers, p.curHeaders)
	}
	if len(p.curFooters.Default) > 0 || len(p.curFooters.First) > 0 || len(p.curFooters.Even) > 0 {
		p.doc.Footers = append(p.doc.Footers, p.curFooters)
	}
	p.curHeaders = HeaderFooterSet{}
	p.curFooters = HeaderFooterSet{}
	p.hasCurHF = false
}

func (p *rtfParser) finishSubFootnote() {
	sub := p.sub
	if sub == nil {
		return
	}
	p.sub = nil
	p.flushParagraph()
	p.flushTable()
	noteBlocks := p.blocks
	if len(noteBlocks) > 500 {
		noteBlocks = noteBlocks[:500]
	}

	// Restore outer body/table state
	p.blocks = sub.blocks
	p.curPara = sub.curPara
	p.curRunText.Reset()
	p.curRunText.WriteString(sub.runTxt)
	p.curRunChar = sub.runChar
	p.curRunLink = sub.runLink
	p.hasCurRun = sub.hasRun
	p.tableFrames = sub.frames

	switch sub.kind {
	case rtfSubHeaderFooter:
		if len(noteBlocks) > 0 {
			p.hasCurHF = true
			target := &p.curHeaders
			if sub.isFooter {
				target = &p.curFooters
			}
			switch sub.hfSlot {
			case "first":
				target.First = noteBlocks
			case "even":
				target.Even = noteBlocks
			default:
				target.Default = noteBlocks
			}
		}
	case rtfSubComment:
		author := strings.TrimSpace(p.pendingCmtAuthor.String())
		initials := strings.TrimSpace(p.pendingCmtID.String())
		date := strings.TrimSpace(p.pendingCmtDate.String())
		p.pendingCmtAuthor.Reset()
		p.pendingCmtID.Reset()
		p.pendingCmtDate.Reset()
		if len(noteBlocks) > 0 {
			p.commentCnt++
			id := fmt.Sprintf("cm-%d", p.commentCnt)
			p.doc.AddComment(&Comment{
				ID:       id,
				Author:   author,
				Initials: initials,
				Date:     date,
				Blocks:   noteBlocks,
			})
			p.ensurePara()
			p.curPara.Runs = append(p.curPara.Runs, Run{CommentID: id})
		}
	case rtfSubTextBox:
		p.shpRead = true
		if len(noteBlocks) > 0 {
			if tbID := p.doc.AddTextBox(noteBlocks); tbID != "" {
				p.ensurePara()
				p.curPara.Runs = append(p.curPara.Runs, Run{TextBoxID: tbID})
			}
		}
	default:
		if len(noteBlocks) > 0 {
			p.ensurePara()
			if sub.endnote {
				p.endnoteCnt++
				id := strconv.Itoa(p.endnoteCnt)
				p.doc.Endnotes[id] = noteBlocks
				p.curPara.Runs = append(p.curPara.Runs, Run{EndnoteID: id})
			} else {
				p.footnoteCnt++
				id := strconv.Itoa(p.footnoteCnt)
				p.doc.Footnotes[id] = noteBlocks
				p.curPara.Runs = append(p.curPara.Runs, Run{FootnoteID: id})
			}
		}
	}
}

// applyRTFColumnGrid aligns cell ColSpans across rows using RTF \cellxN right-edge twips (matches Craft coarse_edges).
func applyRTFColumnGrid(tbl *Table, tableRights [][]int) {
	if tbl == nil || len(tbl.Rows) == 0 || len(tableRights) != len(tbl.Rows) {
		return
	}
	var all []int
	for _, r := range tableRights {
		for _, x := range r {
			if x > 0 {
				all = append(all, x)
			}
		}
	}
	if len(all) == 0 {
		return
	}
	sort.Ints(all)
	edges := make([]int, 0, len(all))
	for _, x := range all {
		if len(edges) == 0 || edges[len(edges)-1] != x {
			edges = append(edges, x)
		}
	}
	const maxGridCols = 63
	const minColGapTwips = 20
	for len(edges) > 1 {
		narrowIdx := -1
		narrowW := 0
		for i := 0; i < len(edges); i++ {
			prev := 0
			if i > 0 {
				prev = edges[i-1]
			}
			w := edges[i] - prev
			if i == 0 || w < narrowW {
				narrowW = w
				narrowIdx = i
			}
		}
		if len(edges) <= maxGridCols && narrowW > minColGapTwips {
			break
		}
		dropIdx := narrowIdx
		if narrowIdx == len(edges)-1 {
			dropIdx = narrowIdx - 1 // always preserve rightmost table edge
		}
		edges = append(edges[:dropIdx], edges[dropIdx+1:]...)
	}
	gridLen := len(edges)
	if gridLen == 0 {
		return
	}
	nearestEdge := func(x int) int {
		if x <= 0 {
			return 0
		}
		idx := sort.SearchInts(edges, x)
		if idx == 0 {
			return 1
		}
		if idx >= gridLen {
			return gridLen
		}
		if edges[idx]-x < x-edges[idx-1] {
			return idx + 1
		}
		return idx
	}
	for ri := range tbl.Rows {
		row := &tbl.Rows[ri]
		rx := tableRights[ri]
		if len(row.Cells) > gridLen || len(rx) != len(row.Cells) {
			continue
		}
		hasPositive := false
		for _, v := range rx {
			if v > 0 {
				hasPositive = true
				break
			}
		}
		if !hasPositive {
			continue
		}
		ends := make([]int, len(row.Cells))
		prevEnd := 0
		for ci, x := range rx {
			e := nearestEdge(x)
			if e < prevEnd+1 {
				e = prevEnd + 1
			}
			ends[ci] = e
			prevEnd = e
		}
		limit := gridLen
		for ci := len(ends) - 1; ci >= 0; ci-- {
			if ends[ci] > limit {
				ends[ci] = limit
			}
			limit = ends[ci] - 1
			if limit < 0 {
				limit = 0
			}
		}
		left := 0
		for ci := range row.Cells {
			span := ends[ci] - left
			if span < 1 {
				span = 1
			}
			row.Cells[ci].ColSpan = span
			left = ends[ci]
		}
	}
}

func (p *rtfParser) finishPict() {
	if p.pictSkip {
		p.pictHex.Reset()
		p.pictBin = nil
		return
	}
	var raw []byte
	if len(p.pictBin) >= 8 {
		raw = append([]byte(nil), p.pictBin...)
	} else if p.pictHex.Len() >= 16 {
		dec, err := hex.DecodeString(p.pictHex.String())
		if err == nil {
			raw = dec
		}
	}
	p.pictHex.Reset()
	p.pictBin = nil
	if len(raw) < 8 {
		return
	}
	ext := p.pictExt
	if bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G'}) {
		ext = "png"
	} else if bytes.HasPrefix(raw, []byte{0xFF, 0xD8, 0xFF}) {
		ext = "jpg"
	} else if bytes.HasPrefix(raw, []byte("GIF8")) {
		ext = "gif"
	} else if bytes.HasPrefix(raw, []byte("BM")) {
		ext = "bmp"
	} else if bytes.HasPrefix(raw, []byte{0xD7, 0xCD, 0xC6, 0x9A}) {
		ext = "wmf"
	} else if bytes.HasPrefix(raw, []byte{0x01, 0x00, 0x00, 0x00}) && ext != "wmf" {
		ext = "emf"
	}
	p.pictCnt++
	imgPath := fmt.Sprintf("images/pict-%03d.%s", p.pictCnt, ext)
	p.doc.AddImage(EmbeddedImage{
		Path:      imgPath,
		MediaType: MediaTypeForExt(imgPath),
		Data:      raw,
	})
	p.ensurePara()
	p.curPara.Runs = append(p.curPara.Runs, Run{
		ImagePath: imgPath,
	})
}

func (p *rtfParser) paraPropsFromGroup(g rtfGroupState) ParaProps {
	var pp ParaProps
	if g.hasParaStyle {
		pp.StyleID = fmt.Sprintf("s%d", g.paraStyleID)
	}
	pp.Align = g.align
	if g.outlineLvl != nil {
		v := *g.outlineLvl
		pp.OutlineLevel = &v
	}
	if g.indentLeft != nil {
		v := *g.indentLeft
		pp.IndentLeftPt = &v
	}
	if g.indentRight != nil {
		v := *g.indentRight
		pp.IndentRightPt = &v
	}
	if g.firstLine != nil {
		v := *g.firstLine
		pp.FirstLinePt = &v
	}
	pp.KeepNext = g.keepNext
	pp.PageBreakBefore = g.pageBreakBef
	pp.HasLeftBorder = g.hasLeftBorder
	if g.spaceBefore != nil {
		v := *g.spaceBefore
		pp.SpaceBeforePt = &v
	}
	if g.spaceAfter != nil {
		v := *g.spaceAfter
		pp.SpaceAfterPt = &v
	}
	if g.lineSpacingMult == 1 && g.lineSpacingRaw > 0 {
		m := float64(g.lineSpacingRaw) / 240.0
		pp.LineSpacingMult = &m
	} else if g.lineSpacingRaw != 0 {
		rawAbs := g.lineSpacingRaw
		if rawAbs < 0 {
			rawAbs = -rawAbs
		}
		pt := float64(rawAbs) / 20.0
		pp.LineSpacingPt = &pt
	}
	pp.ShadingHex = g.shadingHex
	if g.ls != nil {
		v := *g.ls
		pp.NumID = &v
	}
	if g.ilvl != nil {
		v := *g.ilvl
		pp.NumLevel = &v
	}
	return pp
}

func (p *rtfParser) charPropsFromGroup(g rtfGroupState) CharProps {
	var cp CharProps
	if fe, ok := p.fonts[g.fontID]; ok {
		cp.FontFamily = fe.name
	}
	if g.fontSizePt != nil {
		v := *g.fontSizePt
		cp.FontSizePt = &v
	}
	cp.Bold = g.bold
	cp.Italic = g.italic
	cp.Underline = g.underline
	cp.Strike = g.strike
	cp.Caps = g.caps
	cp.SmallCaps = g.smallCaps
	cp.Hidden = g.hidden
	cp.VertAlign = g.vertAlign
	if g.colorIdx > 0 && g.colorIdx < len(p.colors) && p.colors[g.colorIdx] != "" {
		cp.ColorHex = p.colors[g.colorIdx]
	}
	if g.highlightIx > 0 && g.highlightIx < len(p.colors) && p.colors[g.highlightIx] != "" {
		cp.HighlightHex = p.colors[g.highlightIx]
	}
	return cp
}

func (p *rtfParser) finalizeStyles() {
	for _, se := range p.styles {
		st := &Style{
			ID:   fmt.Sprintf("s%d", se.id),
			Name: se.name,
			Type: "paragraph",
			Para: se.para,
			Char: se.char,
		}
		if se.hasBasedOn && se.basedOn != se.id {
			st.BasedOn = fmt.Sprintf("s%d", se.basedOn)
		}
		if se.id == 0 {
			st.IsDefault = true
			p.doc.StyleAliases["normal"] = st.ID
		}
		p.doc.AddStyle(st)
	}
}

func (p *rtfParser) activeCodepage() uint16 {
	if p.state.codepage != 0 {
		return p.state.codepage
	}
	return p.defaultCodepage
}

func charsetToCodepage(cs int) uint16 {
	switch cs {
	case 0:
		return 1252
	case 77:
		return 10000 // MacRoman
	case 128:
		return 932 // Shift-JIS
	case 129, 130:
		return 949 // Hangul / Johab EUC-KR
	case 134:
		return 936 // GB2312 / GBK
	case 136:
		return 950 // Chinese Big5
	case 161:
		return 1253 // Greek
	case 162:
		return 1254 // Turkish
	case 163:
		return 1258 // Vietnamese
	case 177:
		return 1255 // Hebrew
	case 178:
		return 1256 // Arabic
	case 186:
		return 1257 // Baltic
	case 204:
		return 1251 // Cyrillic
	case 222:
		return 874 // Thai
	case 238:
		return 1250 // East Europe
	case 255:
		return 437 // OEM
	default:
		return 0
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
