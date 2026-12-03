package worddoc

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

type docxTheme struct {
	MajorLatin string
	MinorLatin string
	MajorEA    string
	MinorEA    string
	MajorCS    string
	MinorCS    string
	Colors     map[string]string // normalized OOXML scheme names ("dk1","lt1","accent1"...) -> "RRGGBB"
}

func newDocxTheme() *docxTheme {
	return &docxTheme{
		Colors: make(map[string]string),
	}
}

func parseDocxThemeXML(data []byte) *docxTheme {
	theme := newDocxTheme()
	if len(data) == 0 {
		return theme
	}
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	var stack []string
	var curClrSlot string

	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			stack = append(stack, name)
			switch name {
			case "latin":
				tf := attrVal(t.Attr, "typeface")
				if tf != "" {
					if inStack(stack, "majorFont") && theme.MajorLatin == "" {
						theme.MajorLatin = tf
					} else if inStack(stack, "minorFont") && theme.MinorLatin == "" {
						theme.MinorLatin = tf
					}
				}
			case "ea":
				tf := attrVal(t.Attr, "typeface")
				if tf != "" {
					if inStack(stack, "majorFont") && theme.MajorEA == "" {
						theme.MajorEA = tf
					} else if inStack(stack, "minorFont") && theme.MinorEA == "" {
						theme.MinorEA = tf
					}
				}
			case "cs":
				tf := attrVal(t.Attr, "typeface")
				if tf != "" {
					if inStack(stack, "majorFont") && theme.MajorCS == "" {
						theme.MajorCS = tf
					} else if inStack(stack, "minorFont") && theme.MinorCS == "" {
						theme.MinorCS = tf
					}
				}
			case "dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink":
				if inStack(stack, "clrScheme") {
					curClrSlot = name
				}
			case "srgbClr":
				if curClrSlot != "" {
					if v := normalizeHexColor(attrVal(t.Attr, "val")); v != "" {
						theme.Colors[curClrSlot] = v
					}
				}
			case "sysClr":
				if curClrSlot != "" {
					if v := normalizeHexColor(attrVal(t.Attr, "lastClr")); v != "" {
						theme.Colors[curClrSlot] = v
					} else if strings.EqualFold(attrVal(t.Attr, "val"), "windowText") {
						theme.Colors[curClrSlot] = "000000"
					} else if strings.EqualFold(attrVal(t.Attr, "val"), "window") {
						theme.Colors[curClrSlot] = "FFFFFF"
					}
				}
			}
		case xml.EndElement:
			name := t.Name.Local
			if name == curClrSlot {
				curClrSlot = ""
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	// Map OOXML themeColor aliases (text1->dk1, background1->lt1, etc.).
	if v, ok := theme.Colors["dk1"]; ok {
		theme.Colors["text1"] = v
	}
	if v, ok := theme.Colors["lt1"]; ok {
		theme.Colors["background1"] = v
	}
	if v, ok := theme.Colors["dk2"]; ok {
		theme.Colors["text2"] = v
	}
	if v, ok := theme.Colors["lt2"]; ok {
		theme.Colors["background2"] = v
	}
	if v, ok := theme.Colors["hlink"]; ok {
		theme.Colors["hyperlink"] = v
	}
	if v, ok := theme.Colors["folHlink"]; ok {
		theme.Colors["followedHyperlink"] = v
	}
	return theme
}

func (th *docxTheme) resolveThemeFont(slot string) string {
	if th == nil || slot == "" {
		return ""
	}
	switch slot {
	case "majorHAnsi", "majorAscii":
		return th.MajorLatin
	case "minorHAnsi", "minorAscii":
		return th.MinorLatin
	case "majorEastAsia":
		if th.MajorEA != "" {
			return th.MajorEA
		}
		return th.MajorLatin
	case "minorEastAsia":
		if th.MinorEA != "" {
			return th.MinorEA
		}
		return th.MinorLatin
	case "majorBidi":
		if th.MajorCS != "" {
			return th.MajorCS
		}
		return "Times New Roman"
	case "minorBidi":
		if th.MinorCS != "" {
			return th.MinorCS
		}
		return "Times New Roman"
	default:
		return ""
	}
}

func (th *docxTheme) resolveThemeColor(name, tintHex, shadeHex string) string {
	if name == "" {
		return ""
	}
	base := ""
	if th != nil {
		base = th.Colors[name]
	}
	if base == "" {
		// Standard Office fallback palette.
		switch name {
		case "dk1", "text1":
			base = "000000"
		case "lt1", "background1":
			base = "FFFFFF"
		case "dk2", "text2":
			base = "44546A"
		case "lt2", "background2":
			base = "E7E6E6"
		case "accent1":
			base = "4472C4"
		case "accent2":
			base = "ED7D31"
		case "accent3":
			base = "A5A5A5"
		case "accent4":
			base = "FFC000"
		case "accent5":
			base = "5B9BD5"
		case "accent6":
			base = "70AD47"
		case "hlink", "hyperlink":
			base = "0563C1"
		case "folHlink", "followedHyperlink":
			base = "954F72"
		default:
			return ""
		}
	}
	if tintHex != "" {
		if factor, err := strconv.ParseInt(tintHex, 16, 32); err == nil && factor >= 0 && factor <= 255 {
			return applyThemeHSL(base, float64(factor)/255.0, true)
		}
	}
	if shadeHex != "" {
		if factor, err := strconv.ParseInt(shadeHex, 16, 32); err == nil && factor >= 0 && factor <= 255 {
			return applyThemeHSL(base, float64(factor)/255.0, false)
		}
	}
	return base
}

func applyThemeHSL(hexRGB string, factor float64, tint bool) string {
	if len(hexRGB) != 6 {
		return hexRGB
	}
	parseCh := func(s string) float64 {
		v, err := strconv.ParseUint(s, 16, 8)
		if err != nil {
			return 0
		}
		return float64(v) / 255.0
	}
	r, g, b := parseCh(hexRGB[0:2]), parseCh(hexRGB[2:4]), parseCh(hexRGB[4:6])
	h, s, l := rgbToHSL(r, g, b)
	if tint {
		l = l*factor + (1.0 - factor)
	} else {
		l = l * factor
	}
	if l < 0 {
		l = 0
	} else if l > 1 {
		l = 1
	}
	rr, gg, bb := hslToRGB(h, s, l)
	return fmt.Sprintf("%02X%02X%02X", rr, gg, bb)
}

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	l = (maxC + minC) / 2.0
	if maxC == minC {
		return 0, 0, l
	}
	d := maxC - minC
	if l > 0.5 {
		s = d / (2.0 - maxC - minC)
	} else {
		s = d / (maxC + minC)
	}
	switch {
	case maxC == r:
		h = (g - b) / d
		if g < b {
			h += 6.0
		}
	case maxC == g:
		h = (b-r)/d + 2.0
	default:
		h = (r-g)/d + 4.0
	}
	return h / 6.0, s, l
}

func hslToRGB(h, s, l float64) (uint8, uint8, uint8) {
	clampByte := func(v float64) uint8 {
		v = math.Round(v * 255.0)
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	if s == 0 {
		v := clampByte(l)
		return v, v, v
	}
	var q float64
	if l < 0.5 {
		q = l * (1.0 + s)
	} else {
		q = l + s - l*s
	}
	p := 2.0*l - q
	hue2rgb := func(t float64) uint8 {
		t = math.Mod(t, 1.0)
		if t < 0 {
			t += 1.0
		}
		var v float64
		switch {
		case t < 1.0/6.0:
			v = p + (q-p)*6.0*t
		case t < 0.5:
			v = q
		case t < 2.0/3.0:
			v = p + (q-p)*(2.0/3.0-t)*6.0
		default:
			v = p
		}
		return clampByte(v)
	}
	return hue2rgb(h + 1.0/3.0), hue2rgb(h), hue2rgb(h - 1.0/3.0)
}

func applyLuminance(hexRGB string, factor float64, tint bool) string {
	if len(hexRGB) != 6 {
		return hexRGB
	}
	parseCh := func(s string) float64 {
		v, _ := strconv.ParseUint(s, 16, 8)
		return float64(v) / 255.0
	}
	srgbToLin := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	linToSrgb := func(l float64) uint8 {
		if l <= 0 {
			return 0
		}
		if l >= 1 {
			return 255
		}
		var s float64
		if l <= 0.0031308 {
			s = l * 12.92
		} else {
			s = 1.055*math.Pow(l, 1.0/2.4) - 0.055
		}
		return uint8(math.Round(s * 255.0))
	}
	r := srgbToLin(parseCh(hexRGB[0:2]))
	g := srgbToLin(parseCh(hexRGB[2:4]))
	b := srgbToLin(parseCh(hexRGB[4:6]))
	adjust := func(c float64) uint8 {
		var out float64
		if tint {
			out = c*factor + 1.0*(1.0-factor)
		} else {
			out = c * factor
		}
		return linToSrgb(out)
	}
	return fmt.Sprintf("%02X%02X%02X", adjust(r), adjust(g), adjust(b))
}

func applyDocxSettingsClrMap(theme *docxTheme, data []byte) {
	if theme == nil || len(data) == 0 {
		return
	}
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "clrSchemeMapping" {
			continue
		}
		pairs := [][2]string{
			{"bg1", "background1"},
			{"tx1", "text1"},
			{"bg2", "background2"},
			{"tx2", "text2"},
			{"accent1", "accent1"},
			{"accent2", "accent2"},
			{"accent3", "accent3"},
			{"accent4", "accent4"},
			{"accent5", "accent5"},
			{"accent6", "accent6"},
			{"hyperlink", "hyperlink"},
			{"followedHyperlink", "followedHyperlink"},
		}
		for _, p := range pairs {
			if slot := attrVal(se.Attr, p[0]); slot != "" {
				switch slot {
				case "light1":
					slot = "lt1"
				case "dark1":
					slot = "dk1"
				case "light2":
					slot = "lt2"
				case "dark2":
					slot = "dk2"
				}
				if col, exists := theme.Colors[slot]; exists {
					theme.Colors[p[1]] = col
				}
			}
		}
	}
}

func parseDocxStylesXML(doc *Document, theme *docxTheme, data []byte) {
	if doc == nil || len(data) == 0 {
		return
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	var inDefaults bool
	var curStyle *Style
	var defaultParaID string

	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "docDefaults":
				inDefaults = true
			case "rPrDefault":
				if inDefaults {
					parseDocxRPrInto(dec, theme, &doc.Defaults.Char)
				}
			case "pPrDefault":
				if inDefaults {
					parseDocxPPrInto(dec, theme, &doc.Defaults.Para)
				}
			case "style":
				stType := attrVal(t.Attr, "type")
				stID := attrVal(t.Attr, "styleId")
				isDef := attrVal(t.Attr, "default") == "1" || strings.EqualFold(attrVal(t.Attr, "default"), "true")
				curStyle = &Style{
					ID:        stID,
					Type:      stType,
					IsDefault: isDef,
				}
			case "name":
				if curStyle != nil {
					curStyle.Name = attrVal(t.Attr, "val")
				}
			case "basedOn":
				if curStyle != nil {
					curStyle.BasedOn = attrVal(t.Attr, "val")
				}
			case "link":
				if curStyle != nil {
					curStyle.LinkedStyleID = attrVal(t.Attr, "val")
				}
			case "pPr":
				if curStyle != nil {
					parseDocxPPrInto(dec, theme, &curStyle.Para)
				}
			case "rPr":
				if curStyle != nil {
					parseDocxRPrInto(dec, theme, &curStyle.Char)
				}
			case "tcPr":
				if curStyle != nil {
					parseDocxStyleTcPrInto(dec, theme, &curStyle.TableCellShading, &curStyle.TableCellVAlign, &curStyle.Para.Align, &curStyle.TableBorders)
				} else {
					skipElement(dec)
				}
			case "tblPr":
				if curStyle != nil {
					parseDocxStyleTblPrInto(dec, theme, &curStyle.TableCellShading, &curStyle.Para.Align, &curStyle.TableBorders)
				} else {
					skipElement(dec)
				}
			case "trPr", "pPrChange", "rPrChange":
				skipElement(dec)
			case "tblStylePr":
				if curStyle != nil {
					tp := attrVal(t.Attr, "type")
					part := parseDocxTblStylePr(dec, theme, tp)
					if tp != "" && part != nil {
						if curStyle.TableStyleParts == nil {
							curStyle.TableStyleParts = make(map[string]*TableStylePart)
						}
						curStyle.TableStyleParts[tp] = part
					}
				} else {
					skipElement(dec)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "docDefaults":
				inDefaults = false
			case "style":
				if curStyle != nil {
					if curStyle.Type == "paragraph" {
						nameLow := strings.ToLower(strings.TrimSpace(curStyle.Name))
						if nameLow == "" {
							nameLow = strings.ToLower(strings.TrimSpace(curStyle.ID))
						}
						if curStyle.IsDefault && defaultParaID == "" {
							defaultParaID = curStyle.ID
						}
						if curStyle.Para.OutlineLevel == nil && strings.HasPrefix(nameLow, "heading") {
							rest := strings.TrimSpace(strings.TrimPrefix(nameLow, "heading"))
							if lvl, err := strconv.Atoi(rest); err == nil && lvl >= 1 && lvl <= 9 {
								curStyle.Para.OutlineLevel = intPtr(lvl - 1)
								doc.StyleAliases["heading"+strconv.Itoa(lvl)] = curStyle.ID
								doc.StyleAliases["heading "+strconv.Itoa(lvl)] = curStyle.ID
							}
						}
						if nameLow == "toc heading" || strings.HasPrefix(nameLow, "toc ") || (strings.HasPrefix(nameLow, "toc") && len(nameLow) == 4 && nameLow[3] >= '1' && nameLow[3] <= '9') {
							if curStyle.Para.HeadingRole == "" {
								curStyle.Para.HeadingRole = "toc"
							}
							doc.StyleAliases[nameLow] = curStyle.ID
						}
					}
					doc.AddStyle(curStyle)
					curStyle = nil
				}
			}
		}
	}

	// Alias localized default paragraph style to "Normal" per craft-libs/docx/src/read/styles.rs.
	if defaultParaID != "" && findStyle(doc, "Normal") == nil {
		doc.StyleAliases["normal"] = defaultParaID
	}
	if doc.Defaults.Char.FontSizePt != nil && *doc.Defaults.Char.FontSizePt > 0 {
		doc.Defaults.BodyFontSizePt = *doc.Defaults.Char.FontSizePt
	} else {
		doc.Defaults.BodyFontSizePt = 10.0 // OOXML fallback when docDefaults omits w:sz
	}
}

func parseDocxNumberingXML(doc *Document, theme *docxTheme, data []byte) {
	if doc == nil || len(data) == 0 {
		return
	}
	if doc.Numbering == nil {
		doc.Numbering = NewNumbering()
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	var curAbs *AbstractNum
	var curLvl *NumLevel
	var curNum *NumInstance
	var overrideLvl *int
	var overrideCurLvl *NumLevel
	numStyleLinks := make(map[int]string)    // abstractNumId -> styleId
	styleLinks := make(map[string]int)       // styleId -> abstractNumId
	lvlParaStyles := make(map[string][2]int) // styleId -> [abstractId, ilvl]

	activeLvl := func() *NumLevel {
		if overrideCurLvl != nil {
			return overrideCurLvl
		}
		return curLvl
	}

	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "abstractNum":
				if len(doc.Numbering.Abstracts) < MaxLists {
					id, err := strconv.Atoi(attrVal(t.Attr, "abstractNumId"))
					if err == nil {
						curAbs = &AbstractNum{ID: id, Levels: make(map[int]*NumLevel)}
					}
				}
			case "numStyleLink":
				if curAbs != nil {
					if stID := attrVal(t.Attr, "val"); stID != "" {
						numStyleLinks[curAbs.ID] = stID
					}
				}
			case "styleLink":
				if curAbs != nil {
					if stID := attrVal(t.Attr, "val"); stID != "" {
						styleLinks[stID] = curAbs.ID
					}
				}
			case "lvl":
				lvlIdx, err := strconv.Atoi(attrVal(t.Attr, "ilvl"))
				if err == nil && lvlIdx >= 0 && lvlIdx <= 8 {
					nl := &NumLevel{Level: lvlIdx, Start: 1, Format: "decimal"}
					if curNum != nil && overrideLvl != nil {
						overrideCurLvl = nl
					} else if curAbs != nil {
						curLvl = nl
					}
				}
			case "pStyle":
				if curLvl != nil && curAbs != nil {
					if stID := attrVal(t.Attr, "val"); stID != "" {
						lvlParaStyles[stID] = [2]int{curAbs.ID, curLvl.Level}
					}
				}
			case "start":
				if al := activeLvl(); al != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						al.Start = v
					}
				}
			case "numFmt":
				if al := activeLvl(); al != nil {
					if v := attrVal(t.Attr, "val"); v != "" {
						al.Format = v
					}
				}
			case "lvlText":
				if al := activeLvl(); al != nil {
					al.LevelText = attrVal(t.Attr, "val")
				}
			case "suff":
				if al := activeLvl(); al != nil {
					al.Suffix = attrVal(t.Attr, "val")
				}
			case "lvlRestart":
				if al := activeLvl(); al != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && v >= 0 {
						al.LvlRestart = intPtr(v)
					}
				}
			case "isLgl":
				if al := activeLvl(); al != nil {
					v := strings.TrimSpace(strings.ToLower(attrVal(t.Attr, "val")))
					al.IsLegal = v != "0" && v != "false" && v != "off"
				}
			case "pPr":
				if al := activeLvl(); al != nil {
					parseDocxPPrInto(dec, theme, &al.Para)
				}
			case "rPr":
				if al := activeLvl(); al != nil {
					parseDocxRPrInto(dec, theme, &al.Char)
				}
			case "num":
				if len(doc.Numbering.Nums) < MaxLists {
					id, err := strconv.Atoi(attrVal(t.Attr, "numId"))
					if err == nil {
						curNum = &NumInstance{
							NumID:          id,
							StartOverrides: make(map[int]int),
							LevelOverrides: make(map[int]*NumLevel),
						}
					}
				}
			case "abstractNumId":
				if curNum != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						curNum.AbstractNumID = v
					}
				}
			case "lvlOverride":
				if curNum != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "ilvl")); err == nil {
						overrideLvl = &v
					}
				}
			case "startOverride":
				if curNum != nil && overrideLvl != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						curNum.StartOverrides[*overrideLvl] = v
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "lvl":
				if curNum != nil && overrideLvl != nil && overrideCurLvl != nil {
					if curNum.LevelOverrides == nil {
						curNum.LevelOverrides = make(map[int]*NumLevel)
					}
					curNum.LevelOverrides[*overrideLvl] = overrideCurLvl
					overrideCurLvl = nil
				} else if curAbs != nil && curLvl != nil {
					curAbs.Levels[curLvl.Level] = curLvl
					curLvl = nil
				}
			case "abstractNum":
				if curAbs != nil {
					doc.Numbering.Abstracts[curAbs.ID] = curAbs
					curAbs = nil
				}
			case "lvlOverride":
				overrideLvl = nil
			case "num":
				if curNum != nil {
					doc.Numbering.Nums[curNum.NumID] = curNum
					curNum = nil
				}
			}
		}
	}

	// Resolve w:numStyleLink -> linked abstractNum levels & w:lvl/w:pStyle back-links.
	for absID, stID := range numStyleLinks {
		if targetAbsID, ok := styleLinks[stID]; ok {
			if abs := doc.Numbering.Abstracts[absID]; abs != nil {
				if targetAbs := doc.Numbering.Abstracts[targetAbsID]; targetAbs != nil && len(abs.Levels) == 0 {
					for lk, lv := range targetAbs.Levels {
						abs.Levels[lk] = lv
					}
				}
			}
		}
	}
	absToNum := make(map[int]int)
	for nID, inst := range doc.Numbering.Nums {
		if _, exists := absToNum[inst.AbstractNumID]; !exists {
			absToNum[inst.AbstractNumID] = nID
		}
	}
	for stID, pair := range lvlParaStyles {
		if st := findStyle(doc, stID); st != nil && st.Para.NumID == nil {
			if nID, ok := absToNum[pair[0]]; ok {
				st.Para.NumID = intPtr(nID)
				st.Para.NumLevel = intPtr(pair[1])
			}
		}
	}
}

// parseDocxPPrInto consumes tokens inside an already-opened <w:pPr> element until </w:pPr>.
func parseDocxPPrInto(dec *xml.Decoder, theme *docxTheme, out *ParaProps) {
	depth := 1
	inNumPr := false
	inListPr := false
	inPBdr := false
	inTabs := false

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "pPrChange", "sectPrChange", "tblPr":
				skipElement(dec)
				depth--
			case "sectPr":
				out.HasSectPr = true
				skipElement(dec)
				depth--
			case "rPr":
				var markChar CharProps
				parseDocxRPrInto(dec, theme, &markChar)
				if markChar.Hidden != TriUnset {
					out.MarkHidden = markChar.Hidden
				}
				depth--
			case "framePr":
				dc := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "dropCap")))
				if dc == "drop" || dc == "margin" {
					out.DropCap = dc
					if lnStr := attrVal(t.Attr, "lines"); lnStr != "" {
						if ln, err := strconv.Atoi(lnStr); err == nil && ln > 0 && ln <= 20 {
							out.DropCapLines = ln
						}
					}
				}
			case "pStyle":
				out.StyleID = attrVal(t.Attr, "val")
			case "jc":
				switch strings.ToLower(attrVal(t.Attr, "val")) {
				case "left", "start":
					out.Align = AlignLeft
				case "center":
					out.Align = AlignCenter
				case "right", "end":
					out.Align = AlignRight
				case "both", "distribute", "lowkashida", "mediumkashida", "highkashida":
					out.Align = AlignJustify
				}
			case "bidi":
				out.Bidi = parseOOXMLBool(t.Attr)
			case "outlineLvl", "outline-lvl":
				if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
					out.OutlineLevel = intPtr(v)
				}
			case "ind":
				if v, ok := twipsAttr(t.Attr, "left", "start"); ok {
					out.IndentLeftPt = floatPtr(v)
				}
				if v, ok := twipsAttr(t.Attr, "right", "end"); ok {
					out.IndentRightPt = floatPtr(v)
				}
				if v, ok := twipsAttr(t.Attr, "hanging"); ok {
					out.FirstLinePt = floatPtr(-v)
				} else if v, ok := twipsAttr(t.Attr, "firstLine", "first-line"); ok {
					out.FirstLinePt = floatPtr(v)
				}
				if v, ok := charsAttr(t.Attr, "leftChars", "startChars", "left-chars"); ok {
					out.IndentLeftChars = floatPtr(v)
				}
				if v, ok := charsAttr(t.Attr, "rightChars", "endChars", "right-chars"); ok {
					out.IndentRightChars = floatPtr(v)
				}
				hc, hasHC := charsAttr(t.Attr, "hangingChars", "hanging-chars")
				fc, hasFC := charsAttr(t.Attr, "firstLineChars", "first-line-chars")
				if hasHC && (hc != 0 || !hasFC) {
					out.FirstLineChars = floatPtr(-hc)
				} else if hasFC {
					out.FirstLineChars = floatPtr(fc)
				}
			case "spacing":
				if v, ok := twipsAttr(t.Attr, "before"); ok {
					out.SpaceBeforePt = floatPtr(v)
				}
				if bAuto := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "beforeAutospacing"))); bAuto == "1" || bAuto == "true" || bAuto == "on" {
					out.SpaceBeforePt = floatPtr(14.0)
				} else if bAuto := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "before-autospacing"))); bAuto == "1" || bAuto == "true" || bAuto == "on" {
					out.SpaceBeforePt = floatPtr(14.0)
				}
				if v, ok := twipsAttr(t.Attr, "after"); ok {
					out.SpaceAfterPt = floatPtr(v)
				}
				if aAuto := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "afterAutospacing"))); aAuto == "1" || aAuto == "true" || aAuto == "on" {
					out.SpaceAfterPt = floatPtr(14.0)
				} else if aAuto := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "after-autospacing"))); aAuto == "1" || aAuto == "true" || aAuto == "on" {
					out.SpaceAfterPt = floatPtr(14.0)
				}
				if vStr := attrVal(t.Attr, "line"); vStr != "" {
					if v, err := strconv.ParseFloat(vStr, 64); err == nil && isFiniteFloat(v) {
						rule := strings.ToLower(attrVal(t.Attr, "lineRule"))
						if rule == "" {
							rule = strings.ToLower(attrVal(t.Attr, "line-rule"))
						}
						if rule == "exact" || rule == "atleast" {
							out.LineSpacingPt = floatPtr(v / 20.0)
						} else if v > 0 {
							out.LineSpacingMult = floatPtr(v / 240.0)
						}
					}
				}
			case "shd":
				if !inPBdr {
					if norm := resolveDocxShdHex(t.Attr, theme); norm != "" {
						out.ShadingHex = norm
					}
				}
			case "pBdr":
				inPBdr = true
			case "top", "left", "start", "bottom", "right", "end", "between":
				if inPBdr {
					b := parseDocxBorder(t.Attr, theme)
					if out.Borders == nil {
						out.Borders = &BorderBox{}
					}
					switch t.Name.Local {
					case "top":
						out.Borders.Top = b
					case "left", "start":
						out.Borders.Left = b
						if b != nil && b.Style != "none" && b.Style != "" {
							out.HasLeftBorder = true
						}
					case "bottom":
						out.Borders.Bottom = b
					case "right", "end":
						out.Borders.Right = b
					case "between":
						out.Borders.InsideH = b
					}
				}
			case "tabs":
				inTabs = true
			case "tab":
				if inTabs {
					val := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "val")))
					leader := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "leader")))
					if posPt, ok := twipsAttr(t.Attr, "pos"); ok {
						if val == "clear" {
							filtered := out.Tabs[:0]
							for _, ts := range out.Tabs {
								if math.Abs(ts.PosPt-posPt) > 0.5 {
									filtered = append(filtered, ts)
								}
							}
							out.Tabs = filtered
						} else {
							if val == "" {
								val = "left"
							}
							if len(out.Tabs) < 64 {
								out.Tabs = append(out.Tabs, TabStop{PosPt: posPt, Align: val, Leader: leader})
							}
						}
					}
				}
			case "keepNext", "keep-next":
				out.KeepNext = parseOOXMLBool(t.Attr)
			case "keepLines", "keep-lines":
				out.KeepLines = parseOOXMLBool(t.Attr)
			case "pageBreakBefore", "page-break-before":
				out.PageBreakBefore = parseOOXMLBool(t.Attr)
			case "suppressAutoHyphens", "suppress-auto-hyphens":
				// ignore
			case "numPr":
				inNumPr = true
			case "listPr":
				inListPr = true
			case "numId":
				if inNumPr {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						out.NumID = intPtr(v)
					}
				}
			case "ilfo":
				if inListPr {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						out.NumID = intPtr(v)
					}
				}
			case "ilvl":
				if inNumPr || inListPr {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						out.NumLevel = intPtr(v)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "numPr":
				inNumPr = false
			case "listPr":
				inListPr = false
			case "pBdr":
				inPBdr = false
			case "tabs":
				inTabs = false
			}
			depth--
		}
	}
}

// parseDocxRPrInto consumes tokens inside an already-opened <w:rPr> element until </w:rPr>.
func parseDocxRPrInto(dec *xml.Decoder, theme *docxTheme, out *CharProps) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "rPrChange":
				skipElement(dec)
				depth--
			case "rStyle":
				out.StyleID = attrVal(t.Attr, "val")
			case "rFonts":
				// ECMA-376 §17.3.2.26: track Latin (ascii/hAnsi), East Asian, and Complex Script
				// font slots independently so w:cs / w:eastAsia overrides do not clobber inherited Latin fonts.
				var latinFont string
				if thSlot := attrVal(t.Attr, "asciiTheme"); thSlot != "" {
					latinFont = theme.resolveThemeFont(thSlot)
				}
				if latinFont == "" {
					latinFont = attrVal(t.Attr, "ascii")
				}
				if latinFont == "" {
					if thSlot := attrVal(t.Attr, "hAnsiTheme"); thSlot != "" {
						latinFont = theme.resolveThemeFont(thSlot)
					}
				}
				if latinFont == "" {
					latinFont = attrVal(t.Attr, "hAnsi")
					if latinFont == "" {
						latinFont = attrVal(t.Attr, "h-ansi")
					}
				}
				if latinFont != "" {
					out.FontFamily = latinFont
				}

				var eaFont string
				if thSlot := attrVal(t.Attr, "eastAsiaTheme"); thSlot != "" {
					eaFont = theme.resolveThemeFont(thSlot)
				}
				if eaFont == "" {
					eaFont = attrVal(t.Attr, "eastAsia")
					if eaFont == "" {
						eaFont = attrVal(t.Attr, "fareast")
					}
				}
				if eaFont != "" {
					out.FontEastAsia = eaFont
				}

				var csFont string
				if thSlot := attrVal(t.Attr, "cstheme"); thSlot != "" {
					csFont = theme.resolveThemeFont(thSlot)
				}
				if csFont == "" {
					csFont = attrVal(t.Attr, "cs")
				}
				if csFont != "" {
					out.FontCS = csFont
				}
			case "sz":
				if v, err := strconv.ParseFloat(attrVal(t.Attr, "val"), 64); err == nil && isFinitePositiveFloat(v) {
					out.FontSizePt = floatPtr(v / 2.0)
				}
			case "szCs", "sz-cs":
				if v, err := strconv.ParseFloat(attrVal(t.Attr, "val"), 64); err == nil && isFinitePositiveFloat(v) {
					out.FontSizeCSPt = floatPtr(v / 2.0)
				}
			case "b":
				out.Bold = parseOOXMLBool(t.Attr)
			case "bCs", "b-cs":
				out.BoldCS = parseOOXMLBool(t.Attr)
			case "i":
				out.Italic = parseOOXMLBool(t.Attr)
			case "iCs", "i-cs":
				out.ItalicCS = parseOOXMLBool(t.Attr)
			case "rtl":
				out.RTL = parseOOXMLBool(t.Attr)
			case "strike", "dstrike":
				out.Strike = parseOOXMLBool(t.Attr)
			case "caps":
				out.Caps = parseOOXMLBool(t.Attr)
			case "smallCaps", "small-caps":
				out.SmallCaps = parseOOXMLBool(t.Attr)
			case "vanish":
				out.Hidden = parseOOXMLBool(t.Attr)
			case "webHidden", "web-hidden":
				out.WebHidden = parseOOXMLBool(t.Attr)
			case "u":
				val := strings.ToLower(attrVal(t.Attr, "val"))
				if val == "" {
					val = "single"
				}
				out.Underline = val
			case "color":
				col := attrVal(t.Attr, "val")
				if tc := attrVal(t.Attr, "themeColor"); tc != "" {
					if resolved := theme.resolveThemeColor(tc, attrVal(t.Attr, "themeTint"), attrVal(t.Attr, "themeShade")); resolved != "" {
						col = resolved
					}
				}
				if col != "" {
					out.ColorHex = col
				}
			case "highlight":
				if h := ooxmlHighlightHex(attrVal(t.Attr, "val")); h != "" {
					out.HighlightHex = h
				}
			case "shd":
				if out.HighlightHex == "" {
					fill := resolveDocxShdHex(t.Attr, theme)
					if fill != "" && !strings.EqualFold(fill, "FFFFFF") {
						out.HighlightHex = fill
					}
				}
			case "vertAlign", "vert-align":
				va := strings.ToLower(attrVal(t.Attr, "val"))
				if va == "superscript" || va == "subscript" || va == "baseline" {
					out.VertAlign = va
				}
			}
		case xml.EndElement:
			depth--
		}
	}
}

func resolveDocxShdHex(attrs []xml.Attr, theme *docxTheme) string {
	val := strings.ToLower(strings.TrimSpace(attrVal(attrs, "val")))
	if val == "nil" {
		return ""
	}
	fill := attrVal(attrs, "fill")
	if tc := attrVal(attrs, "themeFill"); tc != "" {
		if resolved := theme.resolveThemeColor(tc, attrVal(attrs, "themeFillTint"), attrVal(attrs, "themeFillShade")); resolved != "" {
			fill = resolved
		}
	}
	norm := normalizeHexColor(fill)
	if (norm == "" || strings.EqualFold(norm, "auto")) && val == "solid" {
		fg := attrVal(attrs, "color")
		if tc := attrVal(attrs, "themeColor"); tc != "" {
			if resolved := theme.resolveThemeColor(tc, attrVal(attrs, "themeTint"), attrVal(attrs, "themeShade")); resolved != "" {
				fg = resolved
			}
		}
		norm = normalizeHexColor(fg)
	}
	if norm == "" || strings.EqualFold(norm, "auto") {
		return ""
	}
	return norm
}

func parseDocxBorder(attrs []xml.Attr, theme *docxTheme) *Border {
	val := strings.ToLower(strings.TrimSpace(attrVal(attrs, "val")))
	if val == "" || val == "none" || val == "nil" {
		return &Border{Style: "none"}
	}
	style := "single"
	switch val {
	case "double", "triple", "thinThickSmallGap", "thickThinSmallGap", "thinThickThinSmallGap", "thinThickMediumGap", "thickThinMediumGap":
		style = "double"
	case "dotted":
		style = "dotted"
	case "dashed", "dashSmallGap", "dashDotStroked":
		style = "dashed"
	case "dotDash", "dotDotDash":
		style = "dotDash"
	case "wave", "doubleWave":
		style = "wave"
	case "thick":
		style = "thick"
	}
	wPt := 0.5
	if szStr := attrVal(attrs, "sz"); szStr != "" {
		if sz, err := strconv.ParseFloat(szStr, 64); err == nil && sz > 0 {
			wPt = sz / 8.0
			if wPt < 0.25 {
				wPt = 0.25
			} else if wPt > 12 {
				wPt = 12
			}
		}
	}
	col := attrVal(attrs, "color")
	if tc := attrVal(attrs, "themeColor"); tc != "" {
		if resolved := theme.resolveThemeColor(tc, attrVal(attrs, "themeTint"), attrVal(attrs, "themeShade")); resolved != "" {
			col = resolved
		}
	}
	normCol := normalizeHexColor(col)
	if normCol == "" || strings.EqualFold(normCol, "auto") {
		normCol = "auto"
	}
	var spacePt float64
	if spStr := attrVal(attrs, "space"); spStr != "" {
		if sp, err := strconv.ParseFloat(spStr, 64); err == nil && sp >= 0 {
			spacePt = sp
		}
	}
	return &Border{Style: style, WidthPt: wPt, ColorHex: normCol, SpacePt: spacePt}
}

func applyDocxBorderEdge(dst **BorderBox, edge string, b *Border) {
	if dst == nil || b == nil {
		return
	}
	if *dst == nil {
		*dst = &BorderBox{}
	}
	switch edge {
	case "top":
		(*dst).Top = b
	case "left", "start":
		(*dst).Left = b
	case "bottom":
		(*dst).Bottom = b
	case "right", "end":
		(*dst).Right = b
	case "insideH":
		(*dst).InsideH = b
	case "insideV":
		(*dst).InsideV = b
	}
}

func parseDocxStyleTcPrInto(dec *xml.Decoder, theme *docxTheme, shdOut, vaOut *string, alignOut *Align, bordersOut **BorderBox) {
	depth := 1
	inBorders := false
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tcBorders", "tblBorders":
				inBorders = true
			case "top", "left", "start", "bottom", "right", "end", "insideH", "insideV":
				if inBorders && bordersOut != nil {
					applyDocxBorderEdge(bordersOut, t.Name.Local, parseDocxBorder(t.Attr, theme))
				}
			case "shd":
				if !inBorders {
					if hex := resolveDocxShdHex(t.Attr, theme); hex != "" && shdOut != nil {
						*shdOut = hex
					}
				}
			case "vAlign":
				if vaOut != nil {
					switch strings.ToLower(attrVal(t.Attr, "val")) {
					case "top":
						*vaOut = "top"
					case "center":
						*vaOut = "center"
					case "bottom":
						*vaOut = "bottom"
					}
				}
			case "jc":
				if alignOut != nil {
					switch strings.ToLower(attrVal(t.Attr, "val")) {
					case "left", "start":
						*alignOut = AlignLeft
					case "center":
						*alignOut = AlignCenter
					case "right", "end":
						*alignOut = AlignRight
					case "both", "distribute":
						*alignOut = AlignJustify
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tcBorders" || t.Name.Local == "tblBorders" {
				inBorders = false
			}
			depth--
		}
	}
}

func parseDocxStyleTblPrInto(dec *xml.Decoder, theme *docxTheme, shdOut *string, alignOut *Align, bordersOut **BorderBox) {
	parseDocxStyleTcPrInto(dec, theme, shdOut, nil, alignOut, bordersOut)
}

func parseDocxTblStylePr(dec *xml.Decoder, theme *docxTheme, tp string) *TableStylePart {
	part := &TableStylePart{Type: tp}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "pPr":
				parseDocxPPrInto(dec, theme, &part.Para)
				depth--
			case "rPr":
				parseDocxRPrInto(dec, theme, &part.Char)
				depth--
			case "tcPr":
				parseDocxStyleTcPrInto(dec, theme, &part.CellShading, &part.CellVAlign, &part.Align, &part.CellBorders)
				depth--
			case "tblPr":
				parseDocxStyleTblPrInto(dec, theme, &part.CellShading, &part.Align, &part.CellBorders)
				depth--
			case "trPr":
				skipElement(dec)
				depth--
			}
		case xml.EndElement:
			depth--
		}
	}
	return part
}

func parseOOXMLBool(attrs []xml.Attr) TriBool {
	val := strings.TrimSpace(strings.ToLower(attrVal(attrs, "val")))
	switch val {
	case "", "1", "true", "on":
		return TriTrue
	case "0", "false", "off":
		return TriFalse
	default:
		return TriUnset
	}
}

func ooxmlHighlightHex(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "yellow":
		return "FFFF00"
	case "green":
		return "00FF00"
	case "cyan":
		return "00FFFF"
	case "magenta":
		return "FF00FF"
	case "blue":
		return "0000FF"
	case "red":
		return "FF0000"
	case "darkblue":
		return "000080"
	case "darkcyan":
		return "008080"
	case "darkgreen":
		return "008000"
	case "darkmagenta":
		return "800080"
	case "darkred":
		return "800000"
	case "darkyellow":
		return "808000"
	case "darkgray":
		return "808080"
	case "lightgray":
		return "C0C0C0"
	case "black":
		return "000000"
	case "white":
		return "FFFFFF"
	case "none":
		return "none"
	default:
		return ""
	}
}

func attrVal(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func twipsAttr(attrs []xml.Attr, keys ...string) (float64, bool) {
	for _, k := range keys {
		if s := attrVal(attrs, k); s != "" {
			if v, err := strconv.ParseFloat(s, 64); err == nil && isFiniteFloat(v) {
				return v / 20.0, true
			}
		}
	}
	return 0, false
}

func charsAttr(attrs []xml.Attr, keys ...string) (float64, bool) {
	for _, k := range keys {
		if s := attrVal(attrs, k); s != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
				if v > 158400 {
					v = 158400
				} else if v < -158400 {
					v = -158400
				}
				return float64(v) / 100.0, true
			}
		}
	}
	return 0, false
}

func inStack(stack []string, target string) bool {
	for _, s := range stack {
		if s == target {
			return true
		}
	}
	return false
}
