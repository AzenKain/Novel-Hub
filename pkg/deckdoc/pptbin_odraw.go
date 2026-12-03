package deckdoc

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf16"
)

// [MS-PPT] / [MS-ODRAW] Record Type Constants
const (
	pptRecDocumentContainer      = 0x03E8
	pptRecDocumentAtom           = 0x03E9
	pptRecSlideContainer         = 0x03EE
	pptRecSlideAtom              = 0x03EF
	pptRecNotesContainer         = 0x03F0
	pptRecNotesAtom              = 0x03F1
	pptRecEnvironment            = 0x03F2
	pptRecSlidePersistAtom       = 0x03F3
	pptRecMainMasterContainer    = 0x03F8
	pptRecSlideShowSlideInfoAtom = 0x03F9
	pptRecDrawingGroup           = 0x040B
	pptRecPPDrawing              = 0x040C
	pptRecFontCollection         = 0x07D5
	pptRecColorSchemeAtom        = 0x07F0
	pptRecOEPlaceholderAtom      = 0x0BC3
	pptRecOutlineTextRefAtom     = 0x0F9E
	pptRecTextHeaderAtom         = 0x0F9F
	pptRecTextCharsAtom          = 0x0FA0
	pptRecStyleTextPropAtom      = 0x0FA1
	pptRecTxMasterStyleAtom      = 0x0FA3
	pptRecTextRulerAtom          = 0x0FA6
	pptRecTextBytesAtom          = 0x0FA8
	pptRecFontEntityAtom         = 0x0FB7
	pptRecStyleTextProp9Atom     = 0x0FC0
	pptRecSlideListWithText      = 0x0FF0
	pptRecUserEditAtom           = 0x0FF5
	pptRecCurrentUserAtom        = 0x0FF6
	pptRecPersistPtrFull         = 0x1771
	pptRecPersistPtrIncremental  = 0x1772
	pptRecCryptSession           = 0x2F14

	odrawRecDggContainer    = 0xF000
	odrawRecBStoreContainer = 0xF001
	odrawRecDgContainer     = 0xF002
	odrawRecSpgrContainer   = 0xF003
	odrawRecSpContainer     = 0xF004
	odrawRecFBSE            = 0xF007
	odrawRecSpgr            = 0xF009
	odrawRecSp              = 0xF00A
	odrawRecOpt             = 0xF00B
	odrawRecClientTextbox   = 0xF00D
	odrawRecChildAnchor     = 0xF00F
	odrawRecClientAnchor    = 0xF010
	odrawRecClientData      = 0xF011
	odrawRecBlipStart       = 0xF018
	odrawRecBlipEnd         = 0xF117
	odrawRecTertiaryOpt     = 0xF122
)

type pptOutlineBlock struct {
	textType   uint32
	fullText   string
	styleData  []byte
	style9Data []byte
}

type pptRecHeader struct {
	verInst uint16
	recVer  uint8
	recInst uint16
	recType uint16
	recLen  uint32
	payload []byte
	nextOff int
}

func readPPTHeader(data []byte, off int) (pptRecHeader, bool) {
	if off < 0 || off+8 > len(data) {
		return pptRecHeader{}, false
	}
	vi := binary.LittleEndian.Uint16(data[off : off+2])
	rt := binary.LittleEndian.Uint16(data[off+2 : off+4])
	rl := binary.LittleEndian.Uint32(data[off+4 : off+8])
	end := off + 8 + int(rl)
	if rl > uint32(len(data)) || end > len(data) || end < off+8 {
		end = len(data)
	}
	return pptRecHeader{
		verInst: vi,
		recVer:  uint8(vi & 0x000F),
		recInst: (vi >> 4) & 0x0FFF,
		recType: rt,
		recLen:  rl,
		payload: data[off+8 : end],
		nextOff: end,
	}, true
}

func isPPTContainer(h pptRecHeader) bool {
	return h.recVer == 0x0F
}

func iterPPTRecords(data []byte, fn func(h pptRecHeader) bool) {
	off := 0
	for off+8 <= len(data) {
		h, ok := readPPTHeader(data, off)
		if !ok {
			break
		}
		if h.nextOff <= off {
			break
		}
		if !fn(h) {
			break
		}
		off = h.nextOff
	}
}

// resolvePPTColor converts an MS-PPT COLORREF (4 bytes: R, G, B, index) to "#RRGGBB".
func resolvePPTColor(raw uint32, scheme [8]string) (string, bool) {
	r := uint8(raw & 0xFF)
	g := uint8((raw >> 8) & 0xFF)
	b := uint8((raw >> 16) & 0xFF)
	idx := uint8((raw >> 24) & 0xFF)
	switch {
	case idx == 0xFE || idx == 0x00 && (r != 0 || g != 0 || b != 0):
		return fmt.Sprintf("#%02X%02X%02X", r, g, b), true
	case idx == 0x08:
		slot := int(r)
		if slot >= 0 && slot < len(scheme) && scheme[slot] != "" {
			return scheme[slot], true
		}
		return "", false
	case idx == 0xFF:
		return "", false
	case idx < 8 && scheme[idx] != "":
		return scheme[idx], true
	default:
		return fmt.Sprintf("#%02X%02X%02X", r, g, b), true
	}
}

// resolveODrawColor converts an OfficeArtCOLORREF from ODRAW OPT records (0x0181, 0x0183, 0x01C0).
// Unlike PPT COLORREF, explicit RGB (idx == 0x00) includes #000000 black verbatim.
func resolveODrawColor(raw uint32, scheme [8]string) (string, bool) {
	r := uint8(raw & 0xFF)
	g := uint8((raw >> 8) & 0xFF)
	b := uint8((raw >> 16) & 0xFF)
	idx := uint8((raw >> 24) & 0xFF)
	switch {
	case idx == 0xFF:
		return "", false
	case idx == 0x08:
		slot := int(r)
		if slot >= 0 && slot < len(scheme) && scheme[slot] != "" {
			return scheme[slot], true
		}
		return "", false
	case idx == 0x00 || idx == 0xFE:
		return fmt.Sprintf("#%02X%02X%02X", r, g, b), true
	case idx < 8 && scheme[idx] != "":
		return scheme[idx], true
	default:
		return fmt.Sprintf("#%02X%02X%02X", r, g, b), true
	}
}

func parseODrawOptPropsInto(payload []byte, recInst uint16, out map[uint16]uint32) {
	parseODrawOptPropsWithComplexInto(payload, recInst, out, nil)
}

func parseODrawOptPropsWithComplexInto(payload []byte, recInst uint16, out map[uint16]uint32, complexOut map[uint16][]byte) {
	n := int(recInst)
	if n*6 > len(payload) {
		n = len(payload) / 6
	}
	complexOff := n * 6
	for i := 0; i < n; i++ {
		off := i * 6
		pidFlag := binary.LittleEndian.Uint16(payload[off : off+2])
		val := binary.LittleEndian.Uint32(payload[off+2 : off+6])
		pid := pidFlag & 0x3FFF
		isComplex := pidFlag&0x8000 != 0
		if !isComplex {
			out[pid] = val
		} else if complexOff+int(val) <= len(payload) && int(val) > 0 {
			if complexOut != nil {
				complexOut[pid] = payload[complexOff : complexOff+int(val)]
			}
			complexOff += int(val)
		}
	}
}

func parseODrawOptProps(payload []byte, recInst uint16) map[uint16]uint32 {
	out := make(map[uint16]uint32)
	parseODrawOptPropsInto(payload, recInst, out)
	return out
}

func utf16CodeUnitLen(s string) int {
	units := 0
	for _, r := range s {
		if r >= 0x10000 {
			units += 2
		} else {
			units++
		}
	}
	return units
}

func msosptToPreset(spType uint16) string {
	switch spType {
	case 0, 1, 75, 201, 202:
		return "rect"
	case 2:
		return "roundRect"
	case 3:
		return "ellipse"
	case 4:
		return "diamond"
	case 5:
		return "triangle"
	case 6:
		return "rtTriangle"
	case 7:
		return "parallelogram"
	case 8:
		return "trapezoid"
	case 9:
		return "hexagon"
	case 10:
		return "octagon"
	case 11:
		return "plus"
	case 12:
		return "star5"
	case 13, 14:
		return "rightArrow"
	case 15:
		return "homePlate"
	case 16:
		return "cube"
	case 17:
		return "wedgeRoundRectCallout"
	case 18:
		return "star16"
	case 19:
		return "arc"
	case 20:
		return "line"
	case 21:
		return "plaque"
	case 22:
		return "can"
	case 23:
		return "donut"
	case 32:
		return "straightConnector1"
	case 33:
		return "bentConnector2"
	case 34:
		return "bentConnector3"
	case 35:
		return "bentConnector4"
	case 36:
		return "bentConnector5"
	case 37:
		return "curvedConnector2"
	case 38:
		return "curvedConnector3"
	case 39:
		return "curvedConnector4"
	case 40:
		return "curvedConnector5"
	case 41, 178:
		return "callout1"
	case 42:
		return "callout2"
	case 43:
		return "callout3"
	case 44, 179:
		return "accentCallout1"
	case 45:
		return "accentCallout2"
	case 46:
		return "accentCallout3"
	case 47, 180:
		return "borderCallout1"
	case 48:
		return "borderCallout2"
	case 49:
		return "borderCallout3"
	case 50, 181:
		return "accentBorderCallout1"
	case 51:
		return "accentBorderCallout2"
	case 52:
		return "accentBorderCallout3"
	case 53:
		return "ribbon"
	case 54:
		return "ribbon2"
	case 55:
		return "chevron"
	case 56:
		return "pentagon"
	case 57:
		return "noSmoking"
	case 58:
		return "star8"
	case 59:
		return "star16"
	case 60:
		return "star32"
	case 61:
		return "wedgeRectCallout"
	case 62:
		return "wedgeRoundRectCallout"
	case 63:
		return "wedgeEllipseCallout"
	case 64:
		return "wave"
	case 65:
		return "foldedCorner"
	case 66:
		return "leftArrow"
	case 67:
		return "downArrow"
	case 68:
		return "upArrow"
	case 69:
		return "leftRightArrow"
	case 70:
		return "upDownArrow"
	case 71:
		return "irregularSeal1"
	case 72:
		return "irregularSeal2"
	case 73:
		return "lightningBolt"
	case 74:
		return "heart"
	case 76:
		return "quadArrow"
	case 77:
		return "leftArrowCallout"
	case 78:
		return "rightArrowCallout"
	case 79:
		return "upArrowCallout"
	case 80:
		return "downArrowCallout"
	case 81:
		return "leftRightArrowCallout"
	case 82:
		return "upDownArrowCallout"
	case 83:
		return "quadArrowCallout"
	case 84:
		return "bevel"
	case 85:
		return "leftBracket"
	case 86:
		return "rightBracket"
	case 87:
		return "leftBrace"
	case 88:
		return "rightBrace"
	case 89:
		return "leftUpArrow"
	case 90:
		return "bentUpArrow"
	case 91:
		return "bentArrow"
	case 92:
		return "star24"
	case 93:
		return "stripedRightArrow"
	case 94:
		return "notchedRightArrow"
	case 95:
		return "blockArc"
	case 96:
		return "smileyFace"
	case 97:
		return "verticalScroll"
	case 98:
		return "horizontalScroll"
	case 99, 100:
		return "circularArrow"
	case 101:
		return "uturnArrow"
	case 102:
		return "curvedRightArrow"
	case 103:
		return "curvedLeftArrow"
	case 104:
		return "curvedUpArrow"
	case 105:
		return "curvedDownArrow"
	case 106:
		return "cloudCallout"
	case 107:
		return "ellipseRibbon"
	case 108:
		return "ellipseRibbon2"
	case 109:
		return "flowChartProcess"
	case 110:
		return "flowChartDecision"
	case 111:
		return "flowChartInputOutput"
	case 112:
		return "flowChartPredefinedProcess"
	case 113:
		return "flowChartInternalStorage"
	case 114:
		return "flowChartDocument"
	case 115:
		return "flowChartMultidocument"
	case 116:
		return "flowChartTerminator"
	case 117:
		return "flowChartPreparation"
	case 118:
		return "flowChartManualInput"
	case 119:
		return "flowChartManualOperation"
	case 120:
		return "flowChartConnector"
	case 121:
		return "flowChartPunchedCard"
	case 122:
		return "flowChartPunchedTape"
	case 123:
		return "flowChartSummingJunction"
	case 124:
		return "flowChartOr"
	case 125:
		return "flowChartCollate"
	case 126:
		return "flowChartSort"
	case 127:
		return "flowChartExtract"
	case 128:
		return "flowChartMerge"
	case 129:
		return "flowChartOfflineStorage"
	case 130:
		return "flowChartOnlineStorage"
	case 131:
		return "flowChartMagneticTape"
	case 132:
		return "flowChartMagneticDisk"
	case 133:
		return "flowChartMagneticDrum"
	case 134:
		return "flowChartDisplay"
	case 135:
		return "flowChartDelay"
	case 176:
		return "flowChartAlternateProcess"
	case 177:
		return "flowChartOffpageConnector"
	case 182:
		return "leftRightUpArrow"
	case 183:
		return "sun"
	case 184:
		return "moon"
	case 185:
		return "bracketPair"
	case 186:
		return "bracePair"
	case 187:
		return "star4"
	case 188:
		return "doubleWave"
	case 189:
		return "actionButtonBlank"
	case 190:
		return "actionButtonHome"
	case 191:
		return "actionButtonHelp"
	case 192:
		return "actionButtonInformation"
	case 193:
		return "actionButtonForwardNext"
	case 194:
		return "actionButtonBackPrevious"
	case 195:
		return "actionButtonEnd"
	case 196:
		return "actionButtonBeginning"
	case 197:
		return "actionButtonReturn"
	case 198:
		return "actionButtonDocument"
	case 199:
		return "actionButtonSound"
	case 200:
		return "actionButtonMovie"
	default:
		return "rect"
	}
}

func parsePPTClientAnchor(payload []byte) (x, y, w, h float64, ok bool) {
	if len(payload) == 8 {
		// [MS-PPT] §2.7.2 SmallRect: top(i16), left(i16), right(i16), bottom(i16)
		t := int64(int16(binary.LittleEndian.Uint16(payload[0:2])))
		l := int64(int16(binary.LittleEndian.Uint16(payload[2:4])))
		r := int64(int16(binary.LittleEndian.Uint16(payload[4:6])))
		b := int64(int16(binary.LittleEndian.Uint16(payload[6:8])))
		return masterToPt(l), masterToPt(t), math.Max(0, masterToPt(r-l)), math.Max(0, masterToPt(b-t)), true
	}
	if len(payload) >= 16 {
		t := int64(int32(binary.LittleEndian.Uint32(payload[0:4])))
		l := int64(int32(binary.LittleEndian.Uint32(payload[4:8])))
		r := int64(int32(binary.LittleEndian.Uint32(payload[8:12])))
		b := int64(int32(binary.LittleEndian.Uint32(payload[12:16])))
		return masterToPt(l), masterToPt(t), math.Max(0, masterToPt(r-l)), math.Max(0, masterToPt(b-t)), true
	}
	return 0, 0, 0, 0, false
}

func parseODrawChildAnchor(payload []byte) (x, y, w, h float64, ok bool) {
	if len(payload) >= 16 {
		l := float64(int32(binary.LittleEndian.Uint32(payload[0:4])))
		t := float64(int32(binary.LittleEndian.Uint32(payload[4:8])))
		r := float64(int32(binary.LittleEndian.Uint32(payload[8:12])))
		b := float64(int32(binary.LittleEndian.Uint32(payload[12:16])))
		return l, t, math.Max(0, r-l), math.Max(0, b-t), true
	}
	return 0, 0, 0, 0, false
}

type pptParaStyle struct {
	count          int
	level          int
	align          string
	hasBullet      bool
	hasBulSet      bool
	bulletChar     string
	bulletColorRaw uint32
	hasBulletColor bool
	marginLeftPt   float64
	hasMarginLeft  bool
	indentPt       float64
	hasIndent      bool
	spaceBefPt     float64
	spaceAftPt     float64
	lineMult       float64
}

type pptCharStyle struct {
	count      int
	bold       bool
	boldSet    bool
	italic     bool
	underline  bool
	vertAlign  string
	fontFamily string
	fontSizePt float64
	color      string
	pp9rt      int
	hasPP9RT   bool
}

func readPPTPFProps(data []byte, off int, indentLvl int, cnt int) (pptParaStyle, int, bool) {
	if off+4 > len(data) {
		return pptParaStyle{}, off, false
	}
	masks := binary.LittleEndian.Uint32(data[off : off+4])
	off += 4
	ps := pptParaStyle{count: cnt, level: indentLvl}
	if masks&0x000F != 0 { // hasBullet / bulletFlags bits share a single 2-byte field
		if off+2 > len(data) {
			return ps, off, false
		}
		bulFlags := binary.LittleEndian.Uint16(data[off : off+2])
		if masks&0x0001 != 0 {
			ps.hasBulSet = true
			ps.hasBullet = bulFlags&0x0001 != 0
		}
		off += 2
	}
	if masks&0x0080 != 0 && off+2 <= len(data) { // bulletChar
		u := binary.LittleEndian.Uint16(data[off : off+2])
		ps.bulletChar = string(rune(u))
		off += 2
	}
	if masks&0x0010 != 0 && off+2 <= len(data) { // bulletFontRef
		off += 2
	}
	if masks&0x0040 != 0 && off+2 <= len(data) { // bulletSize
		off += 2
	}
	if masks&0x0020 != 0 && off+4 <= len(data) { // bulletColor
		ps.bulletColorRaw = binary.LittleEndian.Uint32(data[off : off+4])
		ps.hasBulletColor = true
		off += 4
	}
	if masks&0x0800 != 0 && off+2 <= len(data) { // alignment
		al := binary.LittleEndian.Uint16(data[off : off+2])
		off += 2
		switch al {
		case 0:
			ps.align = "left"
		case 1:
			ps.align = "center"
		case 2:
			ps.align = "right"
		case 3, 4:
			ps.align = "justify"
		}
	}
	if masks&0x1000 != 0 && off+2 <= len(data) { // lineSpacing
		ls := int16(binary.LittleEndian.Uint16(data[off : off+2]))
		if ls > 0 {
			ps.lineMult = float64(ls) / 100.0
		}
		off += 2
	}
	if masks&0x2000 != 0 && off+2 <= len(data) { // spaceBefore
		sb := int16(binary.LittleEndian.Uint16(data[off : off+2]))
		if sb < 0 {
			ps.spaceBefPt = masterToPt(int64(-sb))
		}
		off += 2
	}
	if masks&0x4000 != 0 && off+2 <= len(data) { // spaceAfter
		sa := int16(binary.LittleEndian.Uint16(data[off : off+2]))
		if sa < 0 {
			ps.spaceAftPt = masterToPt(int64(-sa))
		}
		off += 2
	}
	if masks&0x0100 != 0 && off+2 <= len(data) { // leftMargin
		ml := int16(binary.LittleEndian.Uint16(data[off : off+2]))
		ps.marginLeftPt = masterToPt(int64(ml))
		ps.hasMarginLeft = true
		off += 2
	}
	if masks&0x0400 != 0 && off+2 <= len(data) { // indent
		ind := int16(binary.LittleEndian.Uint16(data[off : off+2]))
		ps.indentPt = masterToPt(int64(ind))
		ps.hasIndent = true
		off += 2
	}
	if masks&0x8000 != 0 && off+2 <= len(data) { // defaultTabSize
		off += 2
	}
	if masks&0x00100000 != 0 && off+2 <= len(data) { // tabStops array
		cntTabs := int(binary.LittleEndian.Uint16(data[off : off+2]))
		off += 2 + cntTabs*4
	}
	if masks&0x00010000 != 0 && off+2 <= len(data) { // fontAlign
		off += 2
	}
	if masks&0x000E0000 != 0 && off+2 <= len(data) { // charWrap|wordWrap|overflow share ONE 2-byte wrapFlags field
		off += 2
	}
	if masks&0x00200000 != 0 && off+2 <= len(data) { // textDirection
		off += 2
	}
	return ps, off, true
}

func readPPTCFProps(data []byte, off int, cnt int, fonts []string, scheme [8]string) (pptCharStyle, int, bool) {
	if off+4 > len(data) {
		return pptCharStyle{}, off, false
	}
	masks := binary.LittleEndian.Uint32(data[off : off+4])
	off += 4
	cs := pptCharStyle{count: cnt}
	if masks&0x0000FFFF != 0 && off+2 <= len(data) {
		cf := binary.LittleEndian.Uint16(data[off : off+2])
		off += 2
		cs.boldSet = masks&0x0001 != 0
		cs.bold = cf&0x0001 != 0
		cs.italic = cf&0x0002 != 0
		cs.underline = cf&0x0004 != 0
		if masks&0x3C00 != 0 {
			cs.pp9rt = int((cf >> 10) & 0xF)
			cs.hasPP9RT = true
		}
	}
	if masks&0x00010000 != 0 && off+2 <= len(data) { // bit 16: typeface
		idx := int(binary.LittleEndian.Uint16(data[off : off+2]))
		if idx >= 0 && idx < len(fonts) && fonts[idx] != "" {
			cs.fontFamily = fonts[idx]
		}
		off += 2
	}
	if masks&0x00200000 != 0 && off+2 <= len(data) { // bit 21: oldEATypeface
		off += 2
	}
	if masks&0x00400000 != 0 && off+2 <= len(data) { // bit 22: ansiTypeface
		off += 2
	}
	if masks&0x00800000 != 0 && off+2 <= len(data) { // bit 23: symbolTypeface
		off += 2
	}
	if masks&0x00020000 != 0 && off+2 <= len(data) { // bit 17: size
		sz := binary.LittleEndian.Uint16(data[off : off+2])
		if sz > 0 && sz < 400 {
			cs.fontSizePt = float64(sz)
		}
		off += 2
	}
	if masks&0x00040000 != 0 && off+4 <= len(data) { // bit 18: color
		rawC := binary.LittleEndian.Uint32(data[off : off+4])
		if hex, ok := resolvePPTColor(rawC, scheme); ok {
			cs.color = hex
		}
		off += 4
	}
	if masks&0x00080000 != 0 && off+2 <= len(data) { // bit 19: position
		pos := int16(binary.LittleEndian.Uint16(data[off : off+2]))
		if pos > 0 {
			cs.vertAlign = "superscript"
		} else if pos < 0 {
			cs.vertAlign = "subscript"
		}
		off += 2
	}
	// PPT 2002+ extended TextCFException fields in bit order:
	if masks&0x00100000 != 0 && off+4 <= len(data) { // bit 20: pp10ext
		off += 4
	}
	if masks&0x01000000 != 0 && off+2 <= len(data) { // bit 24: newEAFontRef
		off += 2
	}
	if masks&0x02000000 != 0 && off+2 <= len(data) { // bit 25: csFontRef
		off += 2
	}
	if masks&0x04000000 != 0 && off+4 <= len(data) { // bit 26: pp11ext
		off += 4
	}
	return cs, off, true
}

func parseTxMasterStyleAtom(payload []byte, fonts []string, scheme [8]string) *TextLevelProps {
	return parseTxMasterStyleAtomInst(payload, 0, fonts, scheme)
}

func parseTxMasterStyleAtomInst(payload []byte, recInst uint16, fonts []string, scheme [8]string) *TextLevelProps {
	if len(payload) < 10 {
		return nil
	}
	cLevels := int(binary.LittleEndian.Uint16(payload[0:2]))
	if cLevels <= 0 {
		return nil
	}
	if cLevels > 9 {
		cLevels = 9
	}
	off := 2
	var root *TextLevelProps
	var levels [9]*TextLevelProps

	for i := 0; i < cLevels && off < len(payload); i++ {
		lvlIdx := i
		if recInst >= 5 {
			if off+2 > len(payload) {
				break
			}
			lvlIdx = int(binary.LittleEndian.Uint16(payload[off : off+2]))
			off += 2
		}
		_, nextOff, ok := readPPTPFProps(payload, off, 0, 0)
		if !ok {
			break
		}
		off = nextOff
		cs, nextCF, ok := readPPTCFProps(payload, off, 0, fonts, scheme)
		if !ok {
			break
		}
		off = nextCF
		lvl := &TextLevelProps{Color: cs.color, FontFamily: cs.fontFamily}
		if cs.fontSizePt > 0 {
			sz := cs.fontSizePt
			lvl.FontSizePt = &sz
		}
		if cs.boldSet {
			b := cs.bold
			lvl.Bold = &b
		} else if cs.bold {
			b := true
			lvl.Bold = &b
		}
		if lvlIdx >= 0 && lvlIdx < 9 && levels[lvlIdx] == nil {
			levels[lvlIdx] = lvl
		}
		if root == nil {
			root = lvl
		}
	}
	if root != nil {
		root.subLevels = levels
	}
	return root
}

type pptPF9 struct {
	hasAuto bool
	scheme  string
	startAt int
}

func pptAutoNumberSchemeName(v uint16) string {
	switch v {
	case 0:
		return "alphaLcPeriod"
	case 1:
		return "alphaUcPeriod"
	case 2:
		return "arabicParenR"
	case 3:
		return "arabicPeriod"
	case 4:
		return "romanLcParenBoth"
	case 5:
		return "romanLcParenR"
	case 6:
		return "romanLcPeriod"
	case 7:
		return "romanUcPeriod"
	case 8:
		return "alphaLcParenBoth"
	case 9:
		return "alphaLcParenR"
	case 10:
		return "alphaUcParenBoth"
	case 11:
		return "alphaUcParenR"
	case 12:
		return "arabicParenBoth"
	case 13:
		return "arabicPlain"
	case 14:
		return "romanUcParenBoth"
	case 15:
		return "romanUcParenR"
	default:
		return "arabicPeriod"
	}
}

func parseStyleTextProp9Atom(data []byte) []pptPF9 {
	var out []pptPF9
	off := 0
	for len(out) < 16 && off+4 <= len(data) {
		mPF := binary.LittleEndian.Uint32(data[off : off+4])
		off += 4
		var entry pptPF9
		if mPF&(1<<23) != 0 {
			if off+2 > len(data) {
				break
			}
			off += 2 // bulletBlipRef
		}
		hasAuto := false
		if mPF&(1<<25) != 0 {
			if off+2 > len(data) {
				break
			}
			hasAuto = binary.LittleEndian.Uint16(data[off:off+2]) != 0
			off += 2
		}
		schemeVal := uint16(3)
		startAt := 1
		if mPF&(1<<24) != 0 {
			if off+4 > len(data) {
				break
			}
			schemeVal = binary.LittleEndian.Uint16(data[off : off+2])
			startAt = int(int16(binary.LittleEndian.Uint16(data[off+2 : off+4])))
			off += 4
		}
		if mPF&(1<<26) != 0 {
			if off+4 > len(data) {
				break
			}
			off += 4 // pp10ext
		}
		if hasAuto {
			entry.hasAuto = true
			entry.scheme = pptAutoNumberSchemeName(schemeVal)
			if startAt <= 0 {
				startAt = 1
			}
			entry.startAt = startAt
		}
		out = append(out, entry)

		// TextCFException9
		if off+4 > len(data) {
			break
		}
		mCF := binary.LittleEndian.Uint32(data[off : off+4])
		off += 4
		if mCF&^uint32((1<<20)|(1<<24)|(1<<25)|(1<<26)) != 0 {
			break
		}
		if mCF&(1<<20) != 0 {
			if off+4 > len(data) {
				break
			}
			off += 4
		}
		if mCF&(1<<24) != 0 {
			if off+2 > len(data) {
				break
			}
			off += 2
		}
		if mCF&(1<<25) != 0 {
			if off+2 > len(data) {
				break
			}
			off += 2
		}
		if mCF&(1<<26) != 0 {
			if off+4 > len(data) {
				break
			}
			off += 4
		}

		// TextSIException
		if off+4 > len(data) {
			break
		}
		mSI := binary.LittleEndian.Uint32(data[off : off+4])
		off += 4
		if mSI&^uint32(0x027F) != 0 {
			break
		}
		for _, bitIdx := range []uint32{0, 1, 2, 6} {
			if mSI&(1<<bitIdx) != 0 {
				if off+2 > len(data) {
					return out
				}
				off += 2
			}
		}
		if mSI&(1<<5) != 0 {
			if off+4 > len(data) {
				return out
			}
			off += 4
		}
		if mSI&(1<<9) != 0 {
			if off+4 > len(data) {
				return out
			}
			n := int(binary.LittleEndian.Uint32(data[off : off+4]))
			off += 4
			if n < 0 || off+n*4 > len(data) {
				return out
			}
			off += n * 4
		}
	}
	return out
}

type pptRulerLevel struct {
	hasLeft   bool
	leftPt    float64
	hasIndent bool
	indentPt  float64
}

func parsePPTTextRulerAtom(data []byte) [5]pptRulerLevel {
	var out [5]pptRulerLevel
	if len(data) < 4 {
		return out
	}
	m := binary.LittleEndian.Uint32(data[0:4])
	off := 4
	if m&(1<<1) != 0 { // defaultTabSize
		if off+2 > len(data) {
			return out
		}
		off += 2
	}
	if m&(1<<0) != 0 { // cLevels
		if off+2 > len(data) {
			return out
		}
		off += 2
	}
	if m&(1<<2) != 0 { // tabStops
		if off+2 > len(data) {
			return out
		}
		n := int(binary.LittleEndian.Uint16(data[off : off+2]))
		off += 2
		if n < 0 || off+n*4 > len(data) {
			return out
		}
		off += n * 4
	}
	for l := 0; l < 5; l++ {
		if m&(1<<uint(3+l)) != 0 {
			if off+2 > len(data) {
				return out
			}
			v := int16(binary.LittleEndian.Uint16(data[off : off+2]))
			out[l].hasLeft = true
			out[l].leftPt = masterToPt(int64(v))
			off += 2
		}
		if m&(1<<uint(8+l)) != 0 {
			if off+2 > len(data) {
				return out
			}
			v := int16(binary.LittleEndian.Uint16(data[off : off+2]))
			out[l].hasIndent = true
			out[l].indentPt = masterToPt(int64(v))
			off += 2
		}
	}
	return out
}

// parsePPTClientTextbox extracts paragraphs from ClientTextbox atoms: TextHeaderAtom, OutlineTextRefAtom, TextCharsAtom/TextBytesAtom, StyleTextPropAtom, TextRulerAtom, StyleTextProp9Atom.
func parsePPTClientTextbox(payload []byte, fonts []string, scheme [8]string, txMasters map[uint16]*TextLevelProps, outlineBlocks []pptOutlineBlock) (*TextBody, uint32) {
	var textType uint32 = 4 // Other by default
	var fullText string
	var styleData []byte
	var style9Data []byte
	var rulerData []byte
	var outlineIdx int = -1

	iterPPTRecords(payload, func(h pptRecHeader) bool {
		switch h.recType {
		case pptRecTextHeaderAtom:
			if len(h.payload) >= 4 {
				textType = binary.LittleEndian.Uint32(h.payload[:4])
			}
		case pptRecOutlineTextRefAtom:
			if len(h.payload) >= 4 {
				outlineIdx = int(int32(binary.LittleEndian.Uint32(h.payload[:4])))
			}
		case pptRecTextCharsAtom:
			fullText = decodePPTUTF16LE(h.payload)
		case pptRecTextBytesAtom:
			fullText = decodePPTCP1252(h.payload)
		case pptRecStyleTextPropAtom:
			styleData = h.payload
		case pptRecStyleTextProp9Atom:
			style9Data = h.payload
		case pptRecTextRulerAtom:
			rulerData = h.payload
		}
		return true
	})

	if fullText == "" && outlineIdx >= 0 && outlineIdx < len(outlineBlocks) {
		blk := outlineBlocks[outlineIdx]
		textType = blk.textType
		fullText = blk.fullText
		if len(styleData) == 0 {
			styleData = blk.styleData
		}
		if len(style9Data) == 0 {
			style9Data = blk.style9Data
		}
	}

	var ruler [5]pptRulerLevel
	if len(rulerData) > 0 {
		ruler = parsePPTTextRulerAtom(rulerData)
	}
	var pf9s []pptPF9
	if len(style9Data) > 0 {
		pf9s = parseStyleTextProp9Atom(style9Data)
	}

	if strings.TrimSpace(fullText) == "" {
		return nil, textType
	}

	// Count MS-PPT UTF-16 code units BEFORE CRLF collapsing so StyleTextPropAtom character counts never drift.
	totalUnits := utf16CodeUnitLen(fullText) + 1

	// Normalize CRLF / CR / VT to \n
	fullText = strings.ReplaceAll(fullText, "\r\n", "\n")
	fullText = strings.ReplaceAll(fullText, "\r", "\n")

	var pRuns []pptParaStyle
	var cRuns []pptCharStyle

	if len(styleData) > 0 {
		off := 0
		coveredP := 0
		for off+10 <= len(styleData) && coveredP < totalUnits {
			cnt := int(binary.LittleEndian.Uint32(styleData[off : off+4]))
			off += 4
			if cnt <= 0 {
				break
			}
			coveredP += cnt
			indentLvl := int(binary.LittleEndian.Uint16(styleData[off : off+2]))
			off += 2
			ps, nextOff, ok := readPPTPFProps(styleData, off, indentLvl, cnt)
			if !ok {
				break
			}
			off = nextOff
			pRuns = append(pRuns, ps)
		}

		// Character runs immediately follow paragraph runs
		coveredC := 0
		for off+8 <= len(styleData) && coveredC < totalUnits {
			cnt := int(binary.LittleEndian.Uint32(styleData[off : off+4]))
			off += 4
			if cnt <= 0 {
				break
			}
			coveredC += cnt
			cs, nextOff, ok := readPPTCFProps(styleData, off, cnt, fonts, scheme)
			if !ok {
				break
			}
			off = nextOff
			cRuns = append(cRuns, cs)
		}
	}

	// Build Paragraphs & split Character runs cleanly across character offsets
	defSz := 18.0
	defBold := false
	defColor := scheme[1]
	if defColor == "" {
		defColor = "#000000"
	}
	switch textType {
	case 0, 6: // Title / CenterTitle
		defSz = 32.0
		if scheme[3] != "" {
			defColor = scheme[3]
		}
	case 5: // CenterBody
		defSz = 22.0
	}
	if tm := txMasters[uint16(textType)]; tm != nil {
		if tm.FontSizePt != nil && *tm.FontSizePt > 0 {
			defSz = *tm.FontSizePt
		}
		if tm.Bold != nil && *tm.Bold {
			defBold = true
		}
		if tm.Color != "" {
			defColor = tm.Color
		}
	}

	pIdx, pEnd := 0, 0
	if len(pRuns) > 0 {
		pEnd = pRuns[0].count
	}
	paraAt := func(charPos int) pptParaStyle {
		for pIdx < len(pRuns) && charPos >= pEnd {
			pIdx++
			if pIdx < len(pRuns) {
				pEnd += pRuns[pIdx].count
			}
		}
		if pIdx < len(pRuns) {
			return pRuns[pIdx]
		}
		return pptParaStyle{}
	}
	cIdx, cEnd := 0, 0
	if len(cRuns) > 0 {
		cEnd = cRuns[0].count
	}
	charAt := func(charPos int) pptCharStyle {
		for cIdx < len(cRuns) && charPos >= cEnd {
			cIdx++
			if cIdx < len(cRuns) {
				cEnd += cRuns[cIdx].count
			}
		}
		if cIdx < len(cRuns) {
			return cRuns[cIdx]
		}
		return pptCharStyle{}
	}

	allRunes := []rune(fullText)
	tb := &TextBody{Wrap: true, FontScale: 1.0, MarginLeftPt: 7.2, MarginRightPt: 7.2, MarginTopPt: 3.6, MarginBottomPt: 3.6}

	start := 0
	for start <= len(allRunes) {
		end := start
		for end < len(allRunes) && allRunes[end] != '\n' {
			end++
		}
		lineRunes := allRunes[start:end]
		if len(lineRunes) > 0 || start < len(allRunes) {
			ps := paraAt(start)
			lvlDefSz, lvlDefBold, lvlDefColor, lvlDefFont := defSz, defBold, defColor, ""
			if ps.level >= 0 && ps.level < 9 {
				if tm := txMasters[uint16(textType)]; tm != nil {
					if lt := tm.subLevels[ps.level]; lt != nil {
						if lt.FontSizePt != nil && *lt.FontSizePt > 0 {
							lvlDefSz = *lt.FontSizePt
						}
						if lt.Bold != nil {
							lvlDefBold = *lt.Bold
						}
						if lt.Color != "" {
							lvlDefColor = lt.Color
						}
						if lt.FontFamily != "" {
							lvlDefFont = lt.FontFamily
						}
					}
				}
			}
			tp := TextParagraph{
				Align:           ps.align,
				Level:           ps.level,
				MarginLeftPt:    ps.marginLeftPt,
				IndentPt:        ps.indentPt,
				SpaceBeforePt:   ps.spaceBefPt,
				SpaceAfterPt:    ps.spaceAftPt,
				LineSpacingMult: ps.lineMult,
			}
			if ps.level >= 0 && ps.level < 5 {
				rl := ruler[ps.level]
				if !ps.hasMarginLeft && rl.hasLeft {
					tp.MarginLeftPt = rl.leftPt
				}
				if !ps.hasIndent && rl.hasIndent {
					tp.IndentPt = rl.indentPt
				}
			}
			csStart := charAt(start)
			if len(pf9s) > 0 && csStart.hasPP9RT && csStart.pp9rt >= 0 && csStart.pp9rt < len(pf9s) && pf9s[csStart.pp9rt].hasAuto {
				tp.BulletType = "auto"
				tp.AutoNumType = pf9s[csStart.pp9rt].scheme
				tp.AutoNumStart = pf9s[csStart.pp9rt].startAt
			} else if ps.hasBulSet {
				if ps.hasBullet {
					tp.BulletType = "char"
					if ps.bulletChar != "" {
						tp.BulletChar = ps.bulletChar
					} else {
						tp.BulletChar = "•"
					}
					if ps.hasBulletColor {
						if bc, ok := resolvePPTColor(ps.bulletColorRaw, scheme); ok {
							tp.BulletColor = bc
						}
					}
				} else {
					tp.BulletType = "none"
				}
			}

			// Slice into styled TextRuns (handles internal \v soft line breaks cleanly)
			i := 0
			for i < len(lineRunes) {
				if lineRunes[i] == '\v' {
					tp.Runs = append(tp.Runs, TextRun{Break: true, Text: "\n"})
					i++
					continue
				}
				cs := charAt(start + i)
				j := i + 1
				for j < len(lineRunes) && lineRunes[j] != '\v' && charAt(start+j) == cs {
					j++
				}
				sz := cs.fontSizePt
				if sz == 0 {
					sz = lvlDefSz
				}
				col := cs.color
				if col == "" {
					col = lvlDefColor
				}
				ff := cs.fontFamily
				if ff == "" {
					ff = lvlDefFont
				}
				if ff == "" && len(fonts) > 0 {
					ff = fonts[0]
				}
				b := cs.bold || lvlDefBold
				if cs.boldSet {
					b = cs.bold
				}
				tp.Runs = append(tp.Runs, TextRun{
					Text:       string(lineRunes[i:j]),
					FontFamily: ff,
					FontSizePt: sz,
					Bold:       b,
					Italic:     cs.italic,
					Underline:  cs.underline,
					VertAlign:  cs.vertAlign,
					Color:      col,
				})
				i = j
			}
			if len(tp.Runs) > 0 {
				tb.Paragraphs = append(tb.Paragraphs, tp)
			}
		}
		if end >= len(allRunes) {
			break
		}
		start = end + 1
	}

	if len(tb.Paragraphs) == 0 {
		return nil, textType
	}
	return tb, textType
}

func parseODrawDgContainer(data []byte, assets []EmbeddedAsset, fonts []string, scheme [8]string, txMasters map[uint16]*TextLevelProps, outlineBlocks []pptOutlineBlock) (*Fill, []Element) {
	var bgFill *Fill
	var elems []Element

	iterPPTRecords(data, func(h pptRecHeader) bool {
		if h.recType == odrawRecDgContainer {
			bg, els := parseODrawGroupPayload(h.payload, assets, fonts, scheme, txMasters, outlineBlocks, false, 0, 0, 0, 0, 0, 0, 0, 0, 0)
			if bg != nil {
				bgFill = bg
			}
			elems = append(elems, els...)
		}
		return true
	})
	return bgFill, elems
}

func parseODrawGroupPayload(payload []byte, assets []EmbeddedAsset, fonts []string, scheme [8]string, txMasters map[uint16]*TextLevelProps, outlineBlocks []pptOutlineBlock, hasBox bool, pX, pY, pW, pH, chX, chY, chW, chH float64, grpDepth int) (*Fill, []Element) {
	var bgFill *Fill
	var elems []Element
	if grpDepth > MaxGroupDepth {
		return nil, nil
	}

	iterPPTRecords(payload, func(h pptRecHeader) bool {
		switch h.recType {
		case odrawRecSpgrContainer:
			bg, childEls := parseODrawSpgr(h.payload, assets, fonts, scheme, txMasters, outlineBlocks, hasBox, pX, pY, pW, pH, chX, chY, chW, chH, grpDepth+1)
			if bg != nil && bgFill == nil {
				bgFill = bg
			}
			elems = append(elems, childEls...)
		case odrawRecSpContainer:
			bg, el, ok := parseODrawSp(h.payload, assets, fonts, scheme, txMasters, outlineBlocks, hasBox, pX, pY, pW, pH, chX, chY, chW, chH)
			if bg != nil && bgFill == nil {
				bgFill = bg
			}
			if ok && len(elems) < MaxElementsPerSlide {
				elems = append(elems, el)
			}
		}
		return true
	})
	return bgFill, elems
}

func parseODrawSpgr(payload []byte, assets []EmbeddedAsset, fonts []string, scheme [8]string, txMasters map[uint16]*TextLevelProps, outlineBlocks []pptOutlineBlock, parentHasBox bool, ppX, ppY, ppW, ppH, pchX, pchY, pchW, pchH float64, grpDepth int) (*Fill, []Element) {
	var grpSpgrX, grpSpgrY, grpSpgrW, grpSpgrH float64
	var boxX, boxY, boxW, boxH float64
	var hasOwnBox, isTableGrp bool

	// Peek group's first SpContainer to get group bounds (Spgr + ClientAnchor / ChildAnchor + fIsTable)
	first := true
	var subElems []Element
	var bgFill *Fill

	iterPPTRecords(payload, func(h pptRecHeader) bool {
		if first && h.recType == odrawRecSpContainer {
			first = false
			var hasAnchor bool
			iterPPTRecords(h.payload, func(sh pptRecHeader) bool {
				switch sh.recType {
				case odrawRecSpgr:
					if x, y, w, hi, ok := parseODrawChildAnchor(sh.payload); ok {
						grpSpgrX, grpSpgrY, grpSpgrW, grpSpgrH = x, y, w, hi
					}
				case odrawRecClientAnchor:
					if x, y, w, hi, ok := parsePPTClientAnchor(sh.payload); ok {
						boxX, boxY, boxW, boxH = x, y, w, hi
						hasAnchor = true
					}
				case odrawRecChildAnchor:
					if !hasAnchor {
						if x, y, w, hi, ok := parseODrawChildAnchor(sh.payload); ok {
							if parentHasBox {
								boxX, boxY, boxW, boxH = composeGroupBox(ppX, ppY, ppW, ppH, pchX, pchY, pchW, pchH, x, y, w, hi)
							} else {
								boxX, boxY, boxW, boxH = masterToPt(int64(x)), masterToPt(int64(y)), masterToPt(int64(w)), masterToPt(int64(hi))
							}
							hasAnchor = true
						}
					}
				case odrawRecTertiaryOpt:
					props := parseODrawOptProps(sh.payload, sh.recInst)
					if props[0x039F]&0x0001 != 0 {
						isTableGrp = true
					}
				}
				return true
			})
			hasOwnBox = hasAnchor && (grpSpgrW > 0 || grpSpgrH > 0)
			return true
		}

		switch h.recType {
		case odrawRecSpContainer:
			b, el, ok := parseODrawSp(h.payload, assets, fonts, scheme, txMasters, outlineBlocks, hasOwnBox, boxX, boxY, boxW, boxH, grpSpgrX, grpSpgrY, grpSpgrW, grpSpgrH)
			if b != nil && bgFill == nil {
				bgFill = b
			}
			if ok {
				subElems = append(subElems, el)
			}
		case odrawRecSpgrContainer:
			if grpDepth < MaxGroupDepth {
				b, nested := parseODrawSpgr(h.payload, assets, fonts, scheme, txMasters, outlineBlocks, hasOwnBox, boxX, boxY, boxW, boxH, grpSpgrX, grpSpgrY, grpSpgrW, grpSpgrH, grpDepth+1)
				if b != nil && bgFill == nil {
					bgFill = b
				}
				subElems = append(subElems, nested...)
			}
		}
		return true
	})

	if isTableGrp && len(subElems) > 0 && hasOwnBox {
		if tblEl, ok := reconstructPPTTable(subElems, boxX, boxY, boxW, boxH); ok {
			return bgFill, []Element{tblEl}
		}
	}
	return bgFill, subElems
}

func reconstructPPTTable(cells []Element, x, y, w, h float64) (Element, bool) {
	// Filter cell rectangles with valid areas
	var rects []Element
	for _, el := range cells {
		if el.Kind == ElementShape && el.Width > 1 && el.Height > 1 {
			rects = append(rects, el)
		}
	}
	if len(rects) < 2 {
		return Element{}, false
	}

	// Cluster Y coordinates into rows (tolerance 2pt)
	sort.Slice(rects, func(i, j int) bool {
		if math.Abs(rects[i].Y-rects[j].Y) > 2.0 {
			return rects[i].Y < rects[j].Y
		}
		return rects[i].X < rects[j].X
	})

	var rowBands [][]Element
	for _, r := range rects {
		if len(rowBands) == 0 || math.Abs(r.Y-rowBands[len(rowBands)-1][0].Y) > 2.5 {
			rowBands = append(rowBands, []Element{r})
		} else {
			last := len(rowBands) - 1
			rowBands[last] = append(rowBands[last], r)
		}
	}
	if len(rowBands) < 1 {
		return Element{}, false
	}

	tbl := &Table{HeaderRow: true}
	for cIdx, c := range rowBands[0] {
		_ = cIdx
		tbl.ColWidthsPt = append(tbl.ColWidthsPt, c.Width)
	}
	for _, band := range rowBands {
		sort.Slice(band, func(i, j int) bool { return band[i].X < band[j].X })
		var tr TableRow
		tr.HeightPt = band[0].Height
		for _, cellEl := range band {
			tc := TableCell{
				ColSpan:   1,
				RowSpan:   1,
				Fill:      cellEl.Fill,
				Text:      cellEl.Text,
				VertAlign: "middle",
			}
			if cellEl.Stroke != nil {
				s := *cellEl.Stroke
				tc.BorderTop, tc.BorderRight, tc.BorderBottom, tc.BorderLeft = &s, &s, &s, &s
			}
			tr.Cells = append(tr.Cells, tc)
		}
		tbl.Rows = append(tbl.Rows, tr)
	}
	return Element{
		Kind:   ElementTable,
		X:      x,
		Y:      y,
		Width:  w,
		Height: h,
		Table:  tbl,
	}, true
}

func parseODrawSp(payload []byte, assets []EmbeddedAsset, fonts []string, scheme [8]string, txMasters map[uint16]*TextLevelProps, outlineBlocks []pptOutlineBlock, grpHasBox bool, pX, pY, pW, pH, chX, chY, chW, chH float64) (*Fill, Element, bool) {
	el := Element{Kind: ElementShape, Opacity: 1}
	var spFlags uint32
	var spType uint16
	props := make(map[uint16]uint32)
	complexProps := make(map[uint16][]byte)
	var hasClientAnchor bool
	var hasChildAnchor bool

	iterPPTRecords(payload, func(h pptRecHeader) bool {
		switch h.recType {
		case odrawRecSp:
			if len(h.payload) >= 8 {
				spid := binary.LittleEndian.Uint32(h.payload[0:4])
				spFlags = binary.LittleEndian.Uint32(h.payload[4:8])
				el.ID = fmt.Sprintf("sp%d", spid)
				spType = h.recInst
			}
		case odrawRecOpt, odrawRecTertiaryOpt:
			parseODrawOptPropsWithComplexInto(h.payload, h.recInst, props, complexProps)
		case odrawRecClientAnchor:
			if x, y, w, hi, ok := parsePPTClientAnchor(h.payload); ok {
				el.X, el.Y, el.Width, el.Height = x, y, w, hi
				hasClientAnchor = true
			}
		case odrawRecChildAnchor:
			if x, y, w, hi, ok := parseODrawChildAnchor(h.payload); ok {
				if grpHasBox {
					el.X, el.Y, el.Width, el.Height = composeGroupBox(pX, pY, pW, pH, chX, chY, chW, chH, x, y, w, hi)
				} else {
					el.X, el.Y, el.Width, el.Height = masterToPt(int64(x)), masterToPt(int64(y)), masterToPt(int64(w)), masterToPt(int64(hi))
				}
				hasChildAnchor = true
			}
		case odrawRecClientData:
			iterPPTRecords(h.payload, func(cd pptRecHeader) bool {
				if cd.recType == pptRecOEPlaceholderAtom && len(cd.payload) >= 6 {
					phID := cd.payload[4]
					// [MS-PPT] §2.13.20 PlaceholderEnum
					switch phID {
					case 1, 13: // MasterTitle, Title
						el.PlaceholderType = "title"
					case 2, 14, 18: // MasterBody, Body, VerticalBody
						el.PlaceholderType = "body"
					case 3, 15: // MasterCenterTitle, CenterTitle
						el.PlaceholderType = "ctrTitle"
					case 4, 16: // MasterSubTitle, Subtitle
						el.PlaceholderType = "subTitle"
					case 5, 11: // MasterNotesSlideImage, NotesSlideImage
						el.PlaceholderType = "sldImg"
					case 6, 12: // MasterNotesBody, NotesBody
						el.PlaceholderType = "notesBody"
					case 7: // MasterDate
						el.PlaceholderType = "dt"
					case 8: // MasterSlideNumber
						el.PlaceholderType = "sldNum"
					case 9: // MasterFooter
						el.PlaceholderType = "ftr"
					case 10: // MasterHeader
						el.PlaceholderType = "hdr"
					case 17: // VerticalTitle
						el.PlaceholderType = "title"
					case 21: // Table
						el.PlaceholderType = "tbl"
					case 24: // MediaClip
						el.PlaceholderType = "media"
					case 19, 22, 23, 25: // Object, ClipArt, OrgChart, VerticalObject
						el.PlaceholderType = "obj"
					case 20: // Graph (Chart)
						el.PlaceholderType = "chart"
					case 26: // Picture
						el.Kind = ElementPicture
						el.PlaceholderType = "pic"
					default:
						el.PlaceholderType = "ph"
					}
				}
				return true
			})
		case odrawRecClientTextbox:
			tb, _ := parsePPTClientTextbox(h.payload, fonts, scheme, txMasters, outlineBlocks)
			if tb != nil {
				el.Text = tb
			}
		}
		return true
	})

	isBg := spFlags&0x0400 != 0
	// [MS-ODRAW] §2.2.40 OfficeArtFSP: bit 3 (0x0008) = fDeleted, whereas bit 5 (0x0020) = fHaveMaster.
	isDeleted := spFlags&0x0008 != 0
	// GROUP_BOOLS (0x03BF): fUsefHidden (0x00020000) & fHidden (0x00000002)
	isHidden := (props[0x03BF]&0x00020000 != 0) && (props[0x03BF]&0x00000002 != 0)
	if isDeleted || isHidden {
		return nil, Element{}, false
	}
	el.FlipH = spFlags&0x0040 != 0
	el.FlipV = spFlags&0x0080 != 0

	if rotRaw, ok := props[0x0004]; ok && rotRaw != 0 {
		el.RotationDeg = float64(int32(rotRaw)) / 65536.0
		if el.Width > 0 && el.Height > 0 {
			rotMod := math.Mod(math.Abs(el.RotationDeg), 360.0)
			if (rotMod >= 45.0 && rotMod <= 135.0) || (rotMod >= 225.0 && rotMod <= 315.0) {
				cx := el.X + el.Width/2.0
				cy := el.Y + el.Height/2.0
				el.Width, el.Height = el.Height, el.Width
				el.X = cx - el.Width/2.0
				el.Y = cy - el.Height/2.0
			}
		}
	}

	// Fill resolution
	var fill *Fill
	fillFlags := props[0x01BF]
	hasFill := (fillFlags&0x0010 != 0) || (fillFlags&0x00100000 == 0 && (props[0x0181] != 0 || props[0x0180] != 0))
	if fBit, present := props[0x01BF]; present {
		// In Opt boolean bitfield: upper word is fUseFlags mask, lower word is values!
		fUseFilled := fBit & 0x00100000
		fValFilled := fBit & 0x00000010
		if fUseFilled != 0 {
			hasFill = fValFilled != 0
		}
	}
	if hasFill {
		fillType := props[0x0180]
		var c1 string
		var ok1 bool
		if fcRaw, hasFc := props[0x0181]; hasFc {
			c1, ok1 = resolveODrawColor(fcRaw, scheme)
		}
		if !ok1 && !isBg {
			if fBit, ok := props[0x01BF]; ok && (fBit&0x00100000) == 0 {
				hasFill = false
			}
		}
		if hasFill {
			op := 1.0
			if opRaw, ok := props[0x0182]; ok && opRaw > 0 && opRaw <= 65536 {
				op = float64(opRaw) / 65536.0
			}
			switch fillType {
			case 3: // Blip / picture fill
				if blipID, ok := props[0x0186]; ok && blipID >= 1 && int(blipID) <= len(assets) && assets[blipID-1].Path != "" {
					ap := assets[blipID-1].Path
					fill = &Fill{Kind: "picture", AssetPath: ap, Opacity: op}
				}
			case 4, 5, 6, 7: // Gradient / Shade
				c2, ok2 := resolveODrawColor(props[0x0183], scheme)
				if !ok2 || c2 == "" {
					c2 = "#FFFFFF"
				}
				if c1 == "" {
					c1 = scheme[4]
					if c1 == "" {
						c1 = "#4472C4"
					}
				}
				ang := 90.0
				if angRaw, ok := props[0x018B]; ok && angRaw != 0 {
					ang = float64(int32(angRaw)) / 65536.0
				}
				fill = &Fill{
					Kind:     "linear",
					Color:    c1,
					Opacity:  op,
					AngleDeg: ang,
					Stops: []GradientStop{
						{Position: 0, Color: c1, Opacity: op},
						{Position: 1, Color: c2, Opacity: op},
					},
				}
			default:
				if c1 != "" {
					fill = &Fill{Kind: "solid", Color: c1, Opacity: op}
				}
			}
		}
	}

	if isBg {
		return fill, Element{}, false
	}

	// Stroke resolution
	lineFlags := props[0x01FF]
	hasLine := (lineFlags&0x00080000 != 0 && lineFlags&0x00000008 != 0)
	lcRaw, hasLineColorProp := props[0x01C0]
	if !hasLine && (hasLineColorProp || spType == 20 || spType == 32 || spType == 33 || spType == 34) {
		if lineFlags&0x00080000 == 0 {
			hasLine = true
		}
	}
	if hasLine {
		var lc string
		var lok bool
		if hasLineColorProp {
			lc, lok = resolveODrawColor(lcRaw, scheme)
		}
		if !lok || lc == "" {
			lc = scheme[1]
			if lc == "" {
				lc = "#000000"
			}
		}
		lw := 0.75
		if wRaw, ok := props[0x01CB]; ok && wRaw > 0 {
			lw = emuToPt(int64(wRaw))
		}
		el.Stroke = &Stroke{Color: lc, Opacity: 1, WidthPt: lw, Dash: "solid"}
		if dash, ok := props[0x01CE]; ok && dash > 0 {
			el.Stroke.Dash = "dash"
		}
		if props[0x01D0] > 0 {
			el.Stroke.HeadArrow = "triangle"
		}
		if props[0x01D1] > 0 {
			el.Stroke.TailArrow = "triangle"
		}
	}

	el.Fill = fill
	if pib, ok := props[0x0104]; ok && pib >= 1 && int(pib) <= len(assets) && assets[pib-1].Path != "" {
		el.Kind = ElementPicture
		el.AssetPath = assets[pib-1].Path
		el.MediaKind = ClassifyMediaExt(el.AssetPath)
	}

	if !hasClientAnchor && !hasChildAnchor {
		if el.Text == nil && el.AssetPath == "" {
			return nil, Element{}, false
		}
	}
	if el.Width <= 0 && el.Height <= 0 && el.Text == nil && el.AssetPath == "" {
		return nil, Element{}, false
	}

	if spType == 20 || spType == 32 || spType == 33 || spType == 34 {
		el.Kind = ElementConnector
	}
	el.PresetGeom = msosptToPreset(spType)
	if el.Kind == ElementShape || el.Kind == ElementConnector {
		if spType == 0 {
			if freeSVG := parseODrawFreeformSVG(props, complexProps, el.Width, el.Height); freeSVG != "" {
				el.PresetGeom = ""
				el.SVGPath = freeSVG
			}
		}
		if el.SVGPath == "" {
			geomName := el.PresetGeom
			var avs map[string]float64
			if spType == 8 {
				geomName = "officeTrapezoid"
				if adjRaw, ok := props[0x0147]; ok {
					a := clampRange(float64(int32(adjRaw)), 0, 10800.0) / 21600.0 * 100000.0
					avs = map[string]float64{"adj": a}
				}
			} else if spType == 2 {
				if adjRaw, ok := props[0x0147]; ok {
					a := clampRange(float64(int32(adjRaw)), 0, 10800.0) / 21600.0 * 100000.0
					avs = map[string]float64{"adj": a}
				}
			}
			el.SVGPath = PresetGeomSVGPath(geomName, el.Width, el.Height, avs)
		}
		el.ViewBoxW = math.Max(1, el.Width)
		el.ViewBoxH = math.Max(1, el.Height)
	}
	return nil, el, true
}

// parseODrawFreeformSVG decodes MS-ODRAW pVertices (0x0145) & pSegmentInfo (0x0146)
// into a scaled SVG path inside [0..w] x [0..h].
func parseODrawFreeformSVG(props map[uint16]uint32, complexProps map[uint16][]byte, w, h float64) string {
	vertsRaw, ok := complexProps[0x0145]
	if !ok || len(vertsRaw) < 6 {
		return ""
	}
	cbVert := int(binary.LittleEndian.Uint16(vertsRaw[4:6]))
	if cbVert != 4 && cbVert != 8 {
		return ""
	}
	vBody := vertsRaw[6:]
	nPts := len(vBody) / cbVert
	if nPts <= 0 {
		return ""
	}
	if nPts > 8192 {
		nPts = 8192
	}
	type pt2 struct{ x, y float64 }
	pts := make([]pt2, nPts)
	for i := 0; i < nPts; i++ {
		off := i * cbVert
		if cbVert == 8 {
			pts[i] = pt2{
				float64(int32(binary.LittleEndian.Uint32(vBody[off : off+4]))),
				float64(int32(binary.LittleEndian.Uint32(vBody[off+4 : off+8]))),
			}
		} else {
			pts[i] = pt2{
				float64(int16(binary.LittleEndian.Uint16(vBody[off : off+2]))),
				float64(int16(binary.LittleEndian.Uint16(vBody[off+2 : off+4]))),
			}
		}
	}

	gLeft := 0.0
	if v, ok := props[0x0140]; ok {
		gLeft = float64(int32(v))
	}
	gTop := 0.0
	if v, ok := props[0x0141]; ok {
		gTop = float64(int32(v))
	}
	gRight := 21600.0
	if v, ok := props[0x0142]; ok {
		gRight = float64(int32(v))
	}
	gBottom := 21600.0
	if v, ok := props[0x0143]; ok {
		gBottom = float64(int32(v))
	}
	gw := math.Max(1.0, math.Abs(gRight-gLeft))
	gh := math.Max(1.0, math.Abs(gBottom-gTop))
	if w <= 0 {
		w = gw
	}
	if h <= 0 {
		h = gh
	}
	sx, sy := w/gw, h/gh
	mapPt := func(p pt2) (float64, float64) {
		return (p.x - gLeft) * sx, (p.y - gTop) * sy
	}

	var sb strings.Builder
	ptIdx := 0
	nextPt := func() (pt2, bool) {
		if ptIdx >= len(pts) {
			return pt2{}, false
		}
		p := pts[ptIdx]
		ptIdx++
		return p, true
	}

	if segsRaw, hasSeg := complexProps[0x0146]; hasSeg && len(segsRaw) >= 6 && binary.LittleEndian.Uint16(segsRaw[4:6]) == 2 && len(segsRaw) > 6 {
		sBody := segsRaw[6:]
		nSegs := len(sBody) / 2
		if nSegs > 65536 {
			nSegs = 65536
		}
		for i := 0; i < nSegs; i++ {
			seg := binary.LittleEndian.Uint16(sBody[i*2 : i*2+2])
			cnt := int(seg & 0x1FFF)
			op := seg >> 13
			switch op {
			case 0: // lineTo
				if cnt < 1 {
					cnt = 1
				}
				for j := 0; j < cnt; j++ {
					p, pok := nextPt()
					if !pok {
						break
					}
					x, y := mapPt(p)
					fmt.Fprintf(&sb, "L %.2f %.2f ", x, y)
				}
			case 1: // curveTo (3 points per cubic)
				if cnt < 1 {
					cnt = 1
				}
				for j := 0; j < cnt; j++ {
					p1, ok1 := nextPt()
					p2, ok2 := nextPt()
					p3, ok3 := nextPt()
					if !ok1 || !ok2 || !ok3 {
						break
					}
					x1, y1 := mapPt(p1)
					x2, y2 := mapPt(p2)
					x3, y3 := mapPt(p3)
					fmt.Fprintf(&sb, "C %.2f %.2f %.2f %.2f %.2f %.2f ", x1, y1, x2, y2, x3, y3)
				}
			case 2: // moveTo
				if p, pok := nextPt(); pok {
					x, y := mapPt(p)
					fmt.Fprintf(&sb, "M %.2f %.2f ", x, y)
				}
			case 3: // close
				sb.WriteString("Z ")
			case 4: // end
				i = nSegs
			case 5: // escape
				escPts := int(seg & 0xFF)
				escCode := (seg >> 8) & 0x1F
				var last pt2
				var hasLast bool
				for j := 0; j < escPts; j++ {
					if p, pok := nextPt(); pok {
						last = p
						hasLast = true
					}
				}
				if escCode >= 0x07 && escCode <= 0x09 && hasLast {
					x, y := mapPt(last)
					fmt.Fprintf(&sb, "L %.2f %.2f ", x, y)
				} else if escCode != 0 && (escCode < 0x0A || escCode > 0x16) {
					i = nSegs
				}
			case 6: // client escape
				if seg&0xFF != 0 {
					i = nSegs
				}
			}
		}
	} else {
		shapePath := uint32(1)
		if v, ok := props[0x0144]; ok {
			shapePath = v
		}
		if p0, pok := nextPt(); pok {
			x0, y0 := mapPt(p0)
			fmt.Fprintf(&sb, "M %.2f %.2f ", x0, y0)
		}
		if shapePath == 2 || shapePath == 3 {
			for ptIdx+2 < len(pts) {
				p1, _ := nextPt()
				p2, _ := nextPt()
				p3, _ := nextPt()
				x1, y1 := mapPt(p1)
				x2, y2 := mapPt(p2)
				x3, y3 := mapPt(p3)
				fmt.Fprintf(&sb, "C %.2f %.2f %.2f %.2f %.2f %.2f ", x1, y1, x2, y2, x3, y3)
			}
		} else {
			for ptIdx < len(pts) {
				p, _ := nextPt()
				x, y := mapPt(p)
				fmt.Fprintf(&sb, "L %.2f %.2f ", x, y)
			}
		}
		if shapePath == 1 || shapePath == 3 {
			sb.WriteString("Z ")
		}
	}

	res := strings.TrimSpace(sb.String())
	if !strings.HasPrefix(res, "M") {
		return ""
	}
	return res
}

func decodePPTUTF16LE(b []byte) string {
	n := len(b) / 2
	u16 := make([]uint16, 0, n)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodePPTCP1252(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, ch := range b {
		switch ch {
		case 0x80:
			sb.WriteRune('€')
		case 0x85:
			sb.WriteRune('…')
		case 0x91:
			sb.WriteRune('‘')
		case 0x92:
			sb.WriteRune('’')
		case 0x93:
			sb.WriteRune('“')
		case 0x94:
			sb.WriteRune('”')
		case 0x95:
			sb.WriteRune('•')
		case 0x96:
			sb.WriteRune('–')
		case 0x97:
			sb.WriteRune('—')
		default:
			sb.WriteRune(rune(ch))
		}
	}
	return sb.String()
}
