package worddoc

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// MS-DOC SPRM opcodes matching craft-libs/crates/doc-binary/src/fmt.rs & table.rs.
const (
	sprmPChgTabs = 0xC615
	sprmTDefTbl  = 0xD608

	// Character SPRMs
	sprmCFBold      = 0x0835
	sprmCFItalic    = 0x0836
	sprmCFStrike    = 0x0837
	sprmCFSmallCaps = 0x083A
	sprmCFCaps      = 0x083B
	sprmCFVanish    = 0x083C
	sprmCKul        = 0x2A3E
	sprmCIco        = 0x2A42
	sprmCCv         = 0x6870
	sprmCHps        = 0x4A43
	sprmCHpsPos     = 0x4845
	sprmCFtc0       = 0x4A4F
	sprmCFtc1       = 0x4A50
	sprmCFtcBi      = 0x4A5E
	sprmCHighlight  = 0x2A0C
	sprmCIstd       = 0x4A30
	sprmCFSpec      = 0x0855
	sprmCPicLoc     = 0x6A03
	sprmCFDStrike   = 0x2A53

	// Paragraph SPRMs
	sprmPJc          = 0x2461
	sprmPJc80        = 0x2403
	sprmPDxaLeft     = 0x845E
	sprmPDxaLeft80   = 0x840F
	sprmPDxaRight    = 0x845D
	sprmPDxaRight80  = 0x840E
	sprmPDxaLeft1    = 0x8460
	sprmPDxaLeft1_80 = 0x8411
	sprmPDyaBefore   = 0xA413
	sprmPDyaAfter    = 0xA414
	sprmPDyaLine     = 0x6412
	sprmPKeep        = 0x2405
	sprmPKeepFollow  = 0x2406
	sprmPPageBreak   = 0x2407
	sprmPOutLvl      = 0x2640
	sprmPIlvl        = 0x260A
	sprmPIlfo        = 0x460B
	sprmPFInTable    = 0x2416
	sprmPFTtp        = 0x2417
	sprmPItap        = 0x6649
	sprmPShd80       = 0x442D
	sprmPShd         = 0xC64D
	sprmPBrcLeft80   = 0x6425
	sprmPBrcLeft     = 0xC64F

	// Table SPRMs
	sprmTJc            = 0x5400
	sprmTJc90          = 0x548A
	sprmTTableHeader   = 0x3404
	sprmTMerge         = 0x5624
	sprmTVertMerge     = 0xD62B
	sprmTVertAlign     = 0xD62C
	sprmTDefTableShd80 = 0xD609
	sprmTDefTableShd   = 0xD612
	sprmTDefTableShd2  = 0xD616
	sprmTDefTableShd3  = 0xD60C
	sprmTDefTableRaw   = 0xD670
	sprmTDefTableRaw2  = 0xD671
	sprmTDefTableRaw3  = 0xD672
	sprmTSetShd        = 0xD62D
)

type sprmPrl struct {
	op      uint16
	operand []byte
}

// iterSprms decodes a grpprl stream using exact MS-DOC spra sizing rules (craft-libs/sprm.rs).
func iterSprms(grpprl []byte) []sprmPrl {
	var out []sprmPrl
	i := 0
	for i+2 <= len(grpprl) {
		op := binary.LittleEndian.Uint16(grpprl[i : i+2])
		i += 2
		spra := op >> 13
		var opLen int
		switch spra {
		case 0, 1:
			opLen = 1
		case 2, 4, 5:
			opLen = 2
		case 3:
			opLen = 4
		case 7:
			opLen = 3
		case 6:
			switch op {
			case sprmPChgTabs:
				if i >= len(grpprl) {
					return out
				}
				cb := int(grpprl[i])
				if cb == 255 {
					if i+1 >= len(grpprl) {
						return out
					}
					del := int(grpprl[i+1])
					addOff := i + 2 + 4*del
					if addOff >= len(grpprl) {
						return out
					}
					add := int(grpprl[addOff])
					opLen = 1 + 1 + 4*del + 1 + 3*add
				} else {
					opLen = 1 + cb
				}
			case sprmTDefTbl:
				if i+2 > len(grpprl) {
					return out
				}
				cb := int(binary.LittleEndian.Uint16(grpprl[i : i+2]))
				opLen = 1 + cb
			default:
				if i >= len(grpprl) {
					return out
				}
				opLen = 1 + int(grpprl[i])
				i++
				opLen-- // normal spra=6: cb byte itself not in operand slice
			}
		}
		if i+opLen > len(grpprl) {
			break
		}
		out = append(out, sprmPrl{op: op, operand: grpprl[i : i+opLen]})
		i += opLen
	}
	return out
}

func applyParaSprms(grpprl []byte, p *ParaProps) {
	if p == nil || len(grpprl) == 0 {
		return
	}
	for _, prl := range iterSprms(grpprl) {
		switch prl.op {
		case sprmPJc, sprmPJc80:
			if len(prl.operand) >= 1 {
				switch prl.operand[0] {
				case 0:
					p.Align = AlignLeft
				case 1:
					p.Align = AlignCenter
				case 2:
					p.Align = AlignRight
				case 3, 4:
					p.Align = AlignJustify
				}
			}
		case sprmPOutLvl:
			if len(prl.operand) >= 1 {
				ol := int(prl.operand[0])
				p.OutlineLevel = &ol
			}
		case sprmPDxaLeft, sprmPDxaLeft80:
			if len(prl.operand) >= 2 {
				v := float64(int16(binary.LittleEndian.Uint16(prl.operand[:2]))) / 20.0
				p.IndentLeftPt = &v
			}
		case sprmPDxaRight, sprmPDxaRight80:
			if len(prl.operand) >= 2 {
				v := float64(int16(binary.LittleEndian.Uint16(prl.operand[:2]))) / 20.0
				p.IndentRightPt = &v
			}
		case sprmPDxaLeft1, sprmPDxaLeft1_80:
			if len(prl.operand) >= 2 {
				v := float64(int16(binary.LittleEndian.Uint16(prl.operand[:2]))) / 20.0
				p.FirstLinePt = &v
			}
		case sprmPDyaBefore:
			if len(prl.operand) >= 2 {
				v := float64(binary.LittleEndian.Uint16(prl.operand[:2])) / 20.0
				p.SpaceBeforePt = &v
			}
		case sprmPDyaAfter:
			if len(prl.operand) >= 2 {
				v := float64(binary.LittleEndian.Uint16(prl.operand[:2])) / 20.0
				p.SpaceAfterPt = &v
			}
		case sprmPDyaLine:
			if len(prl.operand) >= 4 {
				dya := int16(binary.LittleEndian.Uint16(prl.operand[0:2]))
				fMult := binary.LittleEndian.Uint16(prl.operand[2:4])
				if fMult == 1 && dya > 0 {
					m := float64(dya) / 240.0
					p.LineSpacingMult = &m
				} else if dya != 0 {
					pt := float64(dya) / 20.0
					if pt < 0 {
						pt = -pt
					}
					p.LineSpacingPt = &pt
				}
			}
		case sprmPKeepFollow:
			if len(prl.operand) >= 1 {
				p.KeepNext = p.KeepNext.Toggle(prl.operand[0])
			}
		case sprmPPageBreak:
			if len(prl.operand) >= 1 {
				p.PageBreakBefore = p.PageBreakBefore.Toggle(prl.operand[0])
			}
		case sprmPIlvl:
			if len(prl.operand) >= 1 {
				lvl := int(prl.operand[0])
				p.NumLevel = &lvl
			}
		case sprmPIlfo:
			if len(prl.operand) >= 2 {
				ilfo := int(binary.LittleEndian.Uint16(prl.operand[:2]))
				p.NumID = &ilfo
			}
		case sprmPBrcLeft80, sprmPBrcLeft:
			if len(prl.operand) >= 4 {
				// Non-zero border type indicates border present.
				if prl.operand[1] != 0 && prl.operand[1] != 0xFF {
					p.HasLeftBorder = true
				}
			}
		case sprmPShd80:
			if len(prl.operand) >= 2 {
				icoBack := (binary.LittleEndian.Uint16(prl.operand[:2]) >> 5) & 0x1F
				if hex := docIcoHex(byte(icoBack)); hex != "" && hex != "FFFFFF" {
					p.ShadingHex = hex
				}
			}
		case sprmPShd:
			if len(prl.operand) >= 8 {
				cvBack := prl.operand[4:8]
				if cvBack[3] == 0 {
					hex := fmt.Sprintf("%02X%02X%02X", cvBack[0], cvBack[1], cvBack[2])
					if hex != "FFFFFF" {
						p.ShadingHex = hex
					}
				}
			}
		}
	}
}

func applyCharSprms(grpprl []byte, c *CharProps, fonts []string, istdStyle *uint16, picLoc *int32, isSpec *bool) {
	if c == nil || len(grpprl) == 0 {
		return
	}
	for _, prl := range iterSprms(grpprl) {
		switch prl.op {
		case sprmCIstd:
			if istdStyle != nil && len(prl.operand) >= 2 {
				*istdStyle = binary.LittleEndian.Uint16(prl.operand[:2])
			}
		case sprmCFBold:
			if len(prl.operand) >= 1 {
				c.Bold = c.Bold.Toggle(prl.operand[0])
			}
		case sprmCFItalic:
			if len(prl.operand) >= 1 {
				c.Italic = c.Italic.Toggle(prl.operand[0])
			}
		case sprmCFStrike, sprmCFDStrike:
			if len(prl.operand) >= 1 {
				c.Strike = c.Strike.Toggle(prl.operand[0])
			}
		case sprmCFSmallCaps:
			if len(prl.operand) >= 1 {
				c.SmallCaps = c.SmallCaps.Toggle(prl.operand[0])
			}
		case sprmCFCaps:
			if len(prl.operand) >= 1 {
				c.Caps = c.Caps.Toggle(prl.operand[0])
			}
		case sprmCFVanish:
			if len(prl.operand) >= 1 {
				c.Hidden = c.Hidden.Toggle(prl.operand[0])
			}
		case sprmCKul:
			if len(prl.operand) >= 1 {
				if prl.operand[0] == 0 {
					c.Underline = "none"
				} else {
					c.Underline = "single"
				}
			}
		case sprmCIco:
			if len(prl.operand) >= 1 {
				if hex := docIcoHex(prl.operand[0]); hex != "" {
					c.ColorHex = hex
				}
			}
		case sprmCCv:
			if len(prl.operand) >= 4 {
				if prl.operand[3] != 0xFF {
					c.ColorHex = fmt.Sprintf("%02X%02X%02X", prl.operand[0], prl.operand[1], prl.operand[2])
				} else {
					c.ColorHex = "auto"
				}
			}
		case sprmCHps:
			if len(prl.operand) >= 2 {
				sz := float64(binary.LittleEndian.Uint16(prl.operand[:2])) / 2.0
				if sz > 0 && sz < 400 {
					c.FontSizePt = &sz
				}
			}
		case sprmCHpsPos:
			if len(prl.operand) >= 2 {
				pos := int16(binary.LittleEndian.Uint16(prl.operand[:2]))
				if pos > 0 {
					c.VertAlign = "superscript"
				} else if pos < 0 {
					c.VertAlign = "subscript"
				} else {
					c.VertAlign = "baseline"
				}
			}
		case sprmCFtc0, sprmCFtc1, sprmCFtcBi:
			if len(prl.operand) >= 2 && prl.op == sprmCFtc0 {
				ftc := int(binary.LittleEndian.Uint16(prl.operand[:2]))
				if ftc >= 0 && ftc < len(fonts) && fonts[ftc] != "" {
					c.FontFamily = fonts[ftc]
				}
			} else if len(prl.operand) >= 2 && c.FontFamily == "" {
				ftc := int(binary.LittleEndian.Uint16(prl.operand[:2]))
				if ftc >= 0 && ftc < len(fonts) && fonts[ftc] != "" {
					c.FontFamily = fonts[ftc]
				}
			}
		case sprmCHighlight:
			if len(prl.operand) >= 1 {
				if prl.operand[0] == 0 {
					c.HighlightHex = "none"
				} else if hex := docIcoHex(prl.operand[0]); hex != "" {
					c.HighlightHex = hex
				}
			}
		case sprmCFSpec:
			if isSpec != nil && len(prl.operand) >= 1 {
				*isSpec = prl.operand[0] != 0
			}
		case sprmCPicLoc:
			if picLoc != nil && len(prl.operand) >= 4 {
				*picLoc = int32(binary.LittleEndian.Uint32(prl.operand[:4]))
			}
		}
	}
}

func docIcoHex(ico byte) string {
	switch ico {
	case 0:
		return "auto"
	case 1:
		return "000000"
	case 2:
		return "0000FF"
	case 3:
		return "00FFFF"
	case 4:
		return "00FF00"
	case 5:
		return "FF00FF"
	case 6:
		return "FF0000"
	case 7:
		return "FFFF00"
	case 8:
		return "FFFFFF"
	case 9:
		return "000080"
	case 10:
		return "008080"
	case 11:
		return "008000"
	case 12:
		return "800080"
	case 13:
		return "800000"
	case 14:
		return "808000"
	case 15:
		return "808080"
	case 16:
		return "C0C0C0"
	default:
		return ""
	}
}

// ---------- FKP Bin Tables ----------

type docPapxRun struct {
	fcStart uint32
	fcEnd   uint32
	istd    uint16
	grpprl  []byte
}

type docChpxRun struct {
	fcStart uint32
	fcEnd   uint32
	grpprl  []byte
}

// parsePapxBinTable reads PlcBtePapx from Table stream and decodes 512-byte FKPs from WordDocument!
func parsePapxBinTable(word []byte, table []byte, fc uint32, lcb uint32) []docPapxRun {
	if lcb < 8 || uint64(fc)+uint64(lcb) > uint64(len(table)) || (lcb-4)%8 != 0 {
		return nil
	}
	n := int((lcb - 4) / 8)
	base := int(fc)
	pnBase := base + (n+1)*4
	var runs []docPapxRun

	for i := 0; i < n; i++ {
		pn := binary.LittleEndian.Uint32(table[pnBase+i*4:pnBase+i*4+4]) & 0x003FFFFF
		pageOff := int(pn) * 512
		if pageOff < 0 || pageOff+512 > len(word) {
			continue
		}
		page := word[pageOff : pageOff+512]
		crun := int(page[511])
		if crun == 0 || (crun+1)*4+crun*13 > 511 {
			continue
		}
		bxBase := (crun + 1) * 4
		for j := 0; j < crun; j++ {
			rStart := binary.LittleEndian.Uint32(page[j*4 : j*4+4])
			rEnd := binary.LittleEndian.Uint32(page[(j+1)*4 : (j+1)*4+4])
			bOff := int(page[bxBase+j*13]) * 2
			if bOff == 0 || bOff >= 511 {
				runs = append(runs, docPapxRun{fcStart: rStart, fcEnd: rEnd})
				continue
			}
			cw := int(page[bOff])
			var dataStart, dataEnd int
			if cw == 0 {
				if bOff+1 >= 512 {
					continue
				}
				cb := int(page[bOff+1]) * 2
				dataStart = bOff + 2
				dataEnd = minInt(dataStart+cb, 511)
			} else {
				cb := cw*2 - 1
				dataStart = bOff + 1
				dataEnd = minInt(dataStart+cb, 511)
			}
			if dataEnd-dataStart < 2 {
				continue
			}
			istd := binary.LittleEndian.Uint16(page[dataStart : dataStart+2])
			runs = append(runs, docPapxRun{
				fcStart: rStart,
				fcEnd:   rEnd,
				istd:    istd,
				grpprl:  page[dataStart+2 : dataEnd],
			})
		}
	}
	return runs
}

// parseChpxBinTable reads PlcBteChpx from Table stream and decodes 512-byte FKPs from WordDocument!
func parseChpxBinTable(word []byte, table []byte, fc uint32, lcb uint32) []docChpxRun {
	if lcb < 8 || uint64(fc)+uint64(lcb) > uint64(len(table)) || (lcb-4)%8 != 0 {
		return nil
	}
	n := int((lcb - 4) / 8)
	base := int(fc)
	pnBase := base + (n+1)*4
	var runs []docChpxRun

	for i := 0; i < n; i++ {
		pn := binary.LittleEndian.Uint32(table[pnBase+i*4:pnBase+i*4+4]) & 0x003FFFFF
		pageOff := int(pn) * 512
		if pageOff < 0 || pageOff+512 > len(word) {
			continue
		}
		page := word[pageOff : pageOff+512]
		crun := int(page[511])
		if crun == 0 || (crun+1)*4+crun > 511 {
			continue
		}
		rgbBase := (crun + 1) * 4
		for j := 0; j < crun; j++ {
			rStart := binary.LittleEndian.Uint32(page[j*4 : j*4+4])
			rEnd := binary.LittleEndian.Uint32(page[(j+1)*4 : (j+1)*4+4])
			bOff := int(page[rgbBase+j]) * 2
			if bOff == 0 || bOff >= 511 {
				runs = append(runs, docChpxRun{fcStart: rStart, fcEnd: rEnd})
				continue
			}
			cb := int(page[bOff])
			grpEnd := minInt(bOff+1+cb, 511)
			runs = append(runs, docChpxRun{
				fcStart: rStart,
				fcEnd:   rEnd,
				grpprl:  page[bOff+1 : grpEnd],
			})
		}
	}
	return runs
}

func lookupPapxRun(runs []docPapxRun, fc uint32) *docPapxRun {
	lo, hi := 0, len(runs)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		r := &runs[mid]
		if fc < r.fcStart {
			hi = mid - 1
		} else if fc >= r.fcEnd {
			lo = mid + 1
		} else {
			return r
		}
	}
	return nil
}

func lookupChpxRun(runs []docChpxRun, fc uint32) *docChpxRun {
	lo, hi := 0, len(runs)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		r := &runs[mid]
		if fc < r.fcStart {
			hi = mid - 1
		} else if fc >= r.fcEnd {
			lo = mid + 1
		} else {
			return r
		}
	}
	return nil
}

// ---------- Font Table (SttbfFfn) & Stylesheet (STSH) ----------

func parseSttbfFfn(table []byte, fc uint32, lcb uint32) []string {
	if lcb < 4 || uint64(fc)+uint64(lcb) > uint64(len(table)) {
		return nil
	}
	b := table[fc : fc+lcb]
	// SttbfFfn in Word 97+ begins with cData (u16) + cbExtra (u16), rarely with 0xFFFF fExtend marker.
	// Each record is an FFN starting with cbFfnM1 (u8, len-1): >= 42 bytes -> 40-byte header + UTF-16LE xszFfn.
	off := 4
	count := int(binary.LittleEndian.Uint16(b[0:2]))
	if count == 0xFFFF && len(b) >= 6 {
		count = int(binary.LittleEndian.Uint16(b[2:4]))
		off = 6
	}
	if count > 4096 {
		count = 4096
	}
	fonts := make([]string, 0, count)
	for i := 0; i < count && off < len(b); i++ {
		cbFfn := int(b[off]) + 1
		if cbFfn >= 42 && off+cbFfn <= len(b) {
			rec := b[off : off+cbFfn]
			off += cbFfn
			fonts = append(fonts, decodeUTF16Z(rec[40:]))
			continue
		}
		// Word 6.0 / 95 legacy FFN fallback (1-byte total length byte followed by 5 header bytes + ASCII name)
		legacyLen := int(b[off])
		if off+1+legacyLen > len(b) {
			break
		}
		rec := b[off+1 : off+1+legacyLen]
		off += 1 + legacyLen
		if len(rec) > 5 {
			end := 5
			for end < len(rec) && rec[end] != 0 {
				end++
			}
			fonts = append(fonts, strings.TrimSpace(string(rec[5:end])))
		} else {
			fonts = append(fonts, "")
		}
	}
	return fonts
}

// Built-in MS-DOC style names indexed by sti (from craft-libs/crates/doc-binary/src/stsh.rs).
var msDocBuiltInNames = map[uint16]string{
	0:   "Normal",
	1:   "heading 1",
	2:   "heading 2",
	3:   "heading 3",
	4:   "heading 4",
	5:   "heading 5",
	6:   "heading 6",
	7:   "heading 7",
	8:   "heading 8",
	9:   "heading 9",
	19:  "toc 1",
	20:  "toc 2",
	21:  "toc 3",
	22:  "toc 4",
	23:  "toc 5",
	24:  "toc 6",
	25:  "toc 7",
	26:  "toc 8",
	27:  "toc 9",
	29:  "footnote text",
	34:  "caption",
	38:  "footnote reference",
	42:  "endnote reference",
	43:  "endnote text",
	62:  "Title",
	65:  "Default Paragraph Font",
	66:  "Body Text",
	74:  "Subtitle",
	84:  "Block Text",
	85:  "Hyperlink",
	86:  "FollowedHyperlink",
	87:  "Strong",
	88:  "Emphasis",
	105: "Normal Table",
	181: "Quote",
	182: "Intense Quote",
	266: "TOC Heading",
}

func parseDocSTSH(doc *Document, table []byte, fc uint32, lcb uint32, fonts []string) {
	if doc == nil || lcb < 8 || uint64(fc)+uint64(lcb) > uint64(len(table)) {
		return
	}
	stsh := table[fc : fc+lcb]
	cbStshi := int(binary.LittleEndian.Uint16(stsh[0:2]))
	if 2+cbStshi > len(stsh) || cbStshi < 4 {
		return
	}
	stshi := stsh[2 : 2+cbStshi]
	cstd := int(binary.LittleEndian.Uint16(stshi[0:2]))
	cbStdBase := int(binary.LittleEndian.Uint16(stshi[2:4]))
	if cbStdBase != 18 {
		cbStdBase = 10
	}
	if len(stshi) >= 14 {
		ftcAscii := int(binary.LittleEndian.Uint16(stshi[12:14]))
		if ftcAscii >= 0 && ftcAscii < len(fonts) && fonts[ftcAscii] != "" {
			doc.Defaults.Char.FontFamily = fonts[ftcAscii]
		}
	}
	defaultSz := 10.0
	doc.Defaults.Char.FontSizePt = &defaultSz
	doc.Defaults.BodyFontSizePt = 10.0

	if cstd > MaxStyles {
		cstd = MaxStyles
	}
	off := 2 + cbStshi
	for istd := 0; istd < cstd && off+2 <= len(stsh); istd++ {
		cbStd := int(binary.LittleEndian.Uint16(stsh[off : off+2]))
		off += 2
		if cbStd == 0 {
			continue
		}
		if off+cbStd > len(stsh) {
			break
		}
		std := stsh[off : off+cbStd]
		off += cbStd
		if len(std) < cbStdBase+2 {
			continue
		}

		// StdfBase:
		// 0..2: sti (12 bits) | flags
		// 2..4: stk (4 bits) | istdBase (12 bits)
		// 4..6: cupx (4 bits) | istdNext (12 bits)
		w0 := binary.LittleEndian.Uint16(std[0:2])
		w2 := binary.LittleEndian.Uint16(std[2:4])
		w4 := binary.LittleEndian.Uint16(std[4:6])
		sti := w0 & 0x0FFF
		stk := w2 & 0x000F
		istdBase := (w2 >> 4) & 0x0FFF
		cupx := int(w4 & 0x000F)

		p := cbStdBase
		// Style name: Xstz (cch u16 + chars + NUL)
		if p+2 > len(std) {
			continue
		}
		cch := int(binary.LittleEndian.Uint16(std[p : p+2]))
		p += 2
		nameBytesEnd := p + (cch+1)*2
		if nameBytesEnd > len(std) {
			continue
		}
		storedName := decodeUTF16Fixed(std[p : p+cch*2])
		p = nameBytesEnd
		if p%2 == 1 {
			p++
		}

		stType := "paragraph"
		switch stk {
		case 2:
			stType = "character"
		case 3:
			stType = "table"
		case 4:
			stType = "numbering"
		}

		styleName := storedName
		if builtIn, ok := msDocBuiltInNames[sti]; ok {
			styleName = builtIn
		}
		if styleName == "" {
			styleName = storedName
		}

		st := &Style{
			ID:   fmt.Sprintf("istd:%d", istd),
			Name: styleName,
			Type: stType,
		}
		if istdBase != 0x0FFF && int(istdBase) < cstd {
			st.BasedOn = fmt.Sprintf("istd:%d", istdBase)
		}

		var papxGrpprl, chpxGrpprl []byte
		// Collect UPXs according to stk:
		// stk=1 (para): UPX[0]=PAPX (starts with 2-byte istd), UPX[1]=CHPX
		// stk=2 (char): UPX[0]=CHPX
		// stk=3 (table): UPX[0]=TAPX, UPX[1]=PAPX, UPX[2]=CHPX
		for u := 0; u < cupx && p+2 <= len(std); u++ {
			cbUpx := int(binary.LittleEndian.Uint16(std[p : p+2]))
			p += 2
			if p+cbUpx > len(std) {
				break
			}
			upx := std[p : p+cbUpx]
			p += cbUpx
			if p%2 == 1 && p < len(std) {
				p++
			}
			if stk == 1 {
				if u == 0 && len(upx) >= 2 {
					papxGrpprl = upx[2:]
				} else if u == 1 {
					chpxGrpprl = upx
				}
			} else if stk == 2 {
				if u == 0 {
					chpxGrpprl = upx
				}
			} else if stk == 3 {
				if u == 1 && len(upx) >= 2 {
					papxGrpprl = upx[2:]
				} else if u == 2 {
					chpxGrpprl = upx
				}
			}
		}

		applyParaSprms(papxGrpprl, &st.Para)
		// Apply [MS-DOC] built-in style identifier semantics purely by binary sti enum (no string matching).
		if sti >= 1 && sti <= 9 && st.Para.OutlineLevel == nil {
			ol := int(sti - 1)
			st.Para.OutlineLevel = &ol
		}
		if (sti >= 19 && sti <= 27) || sti == 266 {
			st.Para.HeadingRole = "toc"
		} else if sti == 74 {
			st.Para.HeadingRole = "subtitle"
		} else if sti == 84 || sti == 181 || sti == 182 {
			st.Para.HeadingRole = "quote"
		}
		applyCharSprms(chpxGrpprl, &st.Char, fonts, nil, nil, nil)
		doc.AddStyle(st)
		if sti == 0 && st.Type == "paragraph" {
			doc.StyleAliases["normal"] = st.ID
		}
	}
}

// ---------- Lists (PlfLst + PlfLfo) ----------

func parseDocLvl(table []byte, at int, fonts []string, j int) (*NumLevel, int, bool) {
	if at+28 > len(table) {
		return nil, 0, false
	}
	lvlf := table[at : at+28]
	start := int(binary.LittleEndian.Uint32(lvlf[0:4]))
	nfc := lvlf[4]
	var rgbxchNums [9]byte
	copy(rgbxchNums[:], lvlf[6:15])
	cbChpx := int(lvlf[24])
	cbPapx := int(lvlf[25])
	cur := at + 28
	if cur+cbPapx+cbChpx+2 > len(table) {
		return nil, 0, false
	}
	papx := table[cur : cur+cbPapx]
	cur += cbPapx
	chpx := table[cur : cur+cbChpx]
	cur += cbChpx
	cch := int(binary.LittleEndian.Uint16(table[cur : cur+2]))
	if cch > 64 {
		cch = 64
	}
	cur += 2
	if cur+cch*2 > len(table) {
		return nil, 0, false
	}
	xstUnits := make([]uint16, cch)
	for k := 0; k < cch; k++ {
		xstUnits[k] = binary.LittleEndian.Uint16(table[cur+k*2 : cur+k*2+2])
	}
	nextOff := cur + cch*2

	nl := &NumLevel{
		Level:  j,
		Start:  start,
		Format: msonfcFormat(nfc),
	}
	var tmpl strings.Builder
	for k, u := range xstUnits {
		isPlaceholder := false
		for _, pos := range rgbxchNums {
			if pos == byte(k+1) && u <= 8 {
				isPlaceholder = true
				break
			}
		}
		if isPlaceholder {
			tmpl.WriteString(fmt.Sprintf("%%%d", u+1))
		} else {
			tmpl.WriteRune(BulletRune(rune(u)))
		}
	}
	if tmpl.Len() > 0 {
		nl.LevelText = tmpl.String()
	} else if nl.Format == "bullet" {
		nl.LevelText = "•"
	}
	applyParaSprms(papx, &nl.Para)
	applyCharSprms(chpx, &nl.Char, fonts, nil, nil, nil)
	return nl, nextOff - at, true
}

func skipDocLfoDatas(table []byte, off int, n int) int {
	for i := 0; i < n; i++ {
		if off+8 > len(table) {
			return off
		}
		fFmt := (table[off+4] & 0x20) != 0
		off += 8
		if fFmt {
			if _, consumed, ok := parseDocLvl(table, off, nil, 0); ok {
				off += consumed
			}
		}
	}
	return off
}

func parseDocLists(doc *Document, table []byte, fib *docFib, fonts []string) {
	if doc == nil || fib == nil {
		return
	}
	fcLst, lcbLst, ok := fib.pair(fibPairPlfLst)
	if !ok || lcbLst < 2 || int(fcLst)+2 > len(table) {
		return
	}
	if doc.Numbering == nil {
		doc.Numbering = NewNumbering()
	}

	at := int(fcLst)
	cLst := int(binary.LittleEndian.Uint16(table[at : at+2]))
	if cLst <= 0 || cLst > MaxLists {
		return
	}
	off := at + 2
	if off+cLst*28 > len(table) {
		return
	}
	counts := make([]int, cLst)
	for i := 0; i < cLst; i++ {
		f := off + i*28
		simple := (table[f+26] & 1) != 0
		if simple {
			counts[i] = 1
		} else {
			counts[i] = 9
		}
	}
	off += cLst * 28

	// LVLs immediately follow the LSTF array (lcbPlfLst excludes LVLs per [MS-DOC]!).
	for absIdx := 0; absIdx < cLst; absIdx++ {
		abs := &AbstractNum{ID: absIdx, Levels: make(map[int]*NumLevel)}
		for j := 0; j < counts[absIdx]; j++ {
			nl, consumed, okLvl := parseDocLvl(table, off, fonts, j)
			if !okLvl {
				break
			}
			off += consumed
			abs.Levels[j] = nl
		}
		doc.Numbering.Abstracts[absIdx] = abs
	}

	// Map lsid -> abstractIdx for PlfLfo resolution.
	lsidToAbs := make(map[int32]int, cLst)
	for i := 0; i < cLst; i++ {
		f := at + 2 + i*28
		lsid := int32(binary.LittleEndian.Uint32(table[f : f+4]))
		lsidToAbs[lsid] = i
	}

	fcLfo, lcbLfo, okLfo := fib.pair(fibPairPlfLfo)
	if !okLfo || lcbLfo < 4 || int(fcLfo)+4 > len(table) {
		return
	}
	lfoOff := int(fcLfo)
	cLfo := int(binary.LittleEndian.Uint32(table[lfoOff : lfoOff+4]))
	if cLfo <= 0 || cLfo > MaxLists {
		return
	}
	lfoOff += 4
	if lfoOff+cLfo*16 > len(table) {
		return
	}

	type rawLFO struct {
		lsid    int32
		clfolvl int
	}
	lfos := make([]rawLFO, 0, cLfo)
	for i := 0; i < cLfo; i++ {
		rec := table[lfoOff+i*16 : lfoOff+(i+1)*16]
		lfos = append(lfos, rawLFO{
			lsid:    int32(binary.LittleEndian.Uint32(rec[0:4])),
			clfolvl: int(rec[12]),
		})
	}

	dataOff := lfoOff + cLfo*16
	for i, lfo := range lfos {
		baseAbsID, hasBase := lsidToAbs[lfo.lsid]
		if !hasBase {
			dataOff = skipDocLfoDatas(table, dataOff+4, lfo.clfolvl)
			continue
		}
		startOverrides := make(map[int]int)
		var lvlOverrides []*NumLevel
		dataOff += 4 // cp u32
		capped := lfo.clfolvl
		if capped > 9 {
			capped = 9
		}
		for k := 0; k < capped; k++ {
			if dataOff+8 > len(table) {
				break
			}
			iStart := int(binary.LittleEndian.Uint32(table[dataOff : dataOff+4]))
			flags := table[dataOff+4]
			lvl := int(flags & 0x0F)
			fStart := (flags & 0x10) != 0
			fFmt := (flags & 0x20) != 0
			dataOff += 8
			if fStart && lvl <= 8 {
				startOverrides[lvl] = iStart
			}
			if fFmt {
				if nl, consumed, okLvl := parseDocLvl(table, dataOff, fonts, lvl); okLvl {
					lvlOverrides = append(lvlOverrides, nl)
					dataOff += consumed
				}
			}
		}
		if lfo.clfolvl > capped {
			dataOff = skipDocLfoDatas(table, dataOff, lfo.clfolvl-capped)
		}

		absID := baseAbsID
		if len(lvlOverrides) > 0 {
			newID := len(doc.Numbering.Abstracts) + 1000
			cloned := &AbstractNum{ID: newID, Levels: make(map[int]*NumLevel)}
			if baseAbs := doc.Numbering.Abstracts[baseAbsID]; baseAbs != nil {
				for lk, lv := range baseAbs.Levels {
					cloned.Levels[lk] = lv
				}
			}
			for _, ov := range lvlOverrides {
				cloned.Levels[ov.Level] = ov
			}
			doc.Numbering.Abstracts[newID] = cloned
			absID = newID
		}
		// sprmPIlfo is 1-based!
		doc.Numbering.Nums[i+1] = &NumInstance{
			NumID:          i + 1,
			AbstractNumID:  absID,
			StartOverrides: startOverrides,
		}
	}
}

// docPieceGrpprl returns the effective SPRM bytes encoded by a piece's Prm0 or Prm1.
func docPieceGrpprl(pt *docPieceTable, prm uint16) []byte {
	if prm == 0 {
		return nil
	}
	if prm&1 == 1 {
		idx := int(prm >> 1)
		if pt != nil && idx >= 0 && idx < len(pt.prcGrpprls) {
			return pt.prcGrpprls[idx]
		}
		return nil
	}
	isprm := byte((prm >> 1) & 0x7F)
	val := byte(prm >> 8)
	var op uint16
	switch isprm {
	case 0x05:
		op = sprmPJc
	case 0x07:
		op = sprmPKeep
	case 0x08:
		op = sprmPKeepFollow
	case 0x09:
		op = sprmPPageBreak
	case 0x78:
		op = sprmPOutLvl
	case 0x4D:
		op = sprmCHighlight
	default:
		return nil
	}
	return []byte{byte(op), byte(op >> 8), val}
}

func msonfcFormat(nfc byte) string {
	switch nfc {
	case 0x00:
		return "decimal"
	case 0x01:
		return "upperRoman"
	case 0x02:
		return "lowerRoman"
	case 0x03:
		return "upperLetter"
	case 0x04:
		return "lowerLetter"
	case 0x16:
		return "decimalZero"
	case 0x17:
		return "bullet"
	case 0xFF:
		return "none"
	default:
		return "decimal"
	}
}

func decodeUTF16Z(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return strings.TrimSpace(string(utf16.Decode(u)))
}

func decodeUTF16Fixed(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}
