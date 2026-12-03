package griddoc

import (
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
)

// ExcelIndexedPalette holds the standard 64-entry BIFF8/OOXML legacy indexed RGB palette.
var ExcelIndexedPalette = [64]uint32{
	0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
	0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
	0x800000, 0x008000, 0x000080, 0x808000, 0x800080, 0x008080, 0xC0C0C0, 0x808080,
	0x9999FF, 0x993366, 0xFFFFCC, 0xCCFFFF, 0x660066, 0xFF8080, 0x0066CC, 0xCCCCFF,
	0x000080, 0xFF00FF, 0xFFFF00, 0x00FFFF, 0x800080, 0x800000, 0x008080, 0x0000FF,
	0x00CCFF, 0xCCFFFF, 0xCCFFCC, 0xFFFF99, 0x99CCFF, 0xFF99CC, 0xCC99FF, 0xFFCC99,
	0x3366FF, 0x33CCCC, 0x99CC00, 0xFFCC00, 0xFF9900, 0xFF6600, 0x666699, 0x969696,
	0x003366, 0x339966, 0x003300, 0x333300, 0x993300, 0x993366, 0x333399, 0x333333,
}

// DefaultOfficeTheme contains the Office 2013+ default color scheme mapped by cell `theme` index:
// 0=lt1, 1=dk1, 2=lt2, 3=dk2, 4..9=accent1..6, 10=hlink, 11=folHlink.
var DefaultOfficeTheme = [12]uint32{
	0xFFFFFF, // 0 lt1
	0x000000, // 1 dk1
	0xE7E6E6, // 2 lt2
	0x44546A, // 3 dk2
	0x4472C4, // 4 accent1
	0xED7D31, // 5 accent2
	0xA5A5A5, // 6 accent3
	0xFFC000, // 7 accent4
	0x5B9BD5, // 8 accent5
	0x70AD47, // 9 accent6
	0x0563C1, // 10 hlink
	0x954F72, // 11 folHlink
}

var themeSlotOrder = map[string]int{
	"lt1":      0,
	"dk1":      1,
	"lt2":      2,
	"dk2":      3,
	"accent1":  4,
	"accent2":  5,
	"accent3":  6,
	"accent4":  7,
	"accent5":  8,
	"accent6":  9,
	"hlink":    10,
	"folHlink": 11,
}

// parseXLSXTheme parses `xl/theme/theme1.xml` into the 12-slot theme color array.
func parseXLSXTheme(data []byte) [12]uint32 {
	theme := DefaultOfficeTheme
	if len(data) == 0 {
		return theme
	}
	dec := newBoundedXMLDecoder(data)
	inClrScheme := false
	currentSlot := -1
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "clrScheme" {
				inClrScheme = true
				continue
			}
			if !inClrScheme {
				continue
			}
			if slot, ok := themeSlotOrder[t.Name.Local]; ok {
				currentSlot = slot
				continue
			}
			if currentSlot >= 0 {
				if t.Name.Local == "srgbClr" {
					if v := attrVal(t.Attr, "val"); v != "" {
						if parsed, perr := strconv.ParseUint(strings.TrimSpace(v), 16, 32); perr == nil {
							theme[currentSlot] = uint32(parsed) & 0xFFFFFF
						}
					}
				} else if t.Name.Local == "sysClr" {
					if v := attrVal(t.Attr, "lastClr"); v != "" {
						if parsed, perr := strconv.ParseUint(strings.TrimSpace(v), 16, 32); perr == nil {
							theme[currentSlot] = uint32(parsed) & 0xFFFFFF
						}
					} else if attrVal(t.Attr, "val") == "windowText" {
						theme[currentSlot] = 0x000000
					} else if attrVal(t.Attr, "val") == "window" {
						theme[currentSlot] = 0xFFFFFF
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "clrScheme" {
				inClrScheme = false
				currentSlot = -1
			} else if _, ok := themeSlotOrder[t.Name.Local]; ok {
				currentSlot = -1
			}
		}
	}
	return theme
}

// applyColorTint applies OOXML HSL luminance tint [-1..1] to an RGB24 color.
func applyColorTint(rgb uint32, tint float64) uint32 {
	if math.Abs(tint) < 1e-6 {
		return rgb & 0xFFFFFF
	}
	r := float64((rgb>>16)&0xFF) / 255.0
	g := float64((rgb>>8)&0xFF) / 255.0
	b := float64(rgb&0xFF) / 255.0

	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	l := (maxC + minC) / 2.0
	var h, s float64
	if maxC != minC {
		d := maxC - minC
		if l > 0.5 {
			s = d / (2.0 - maxC - minC)
		} else {
			s = d / (maxC + minC)
		}
		switch maxC {
		case r:
			h = (g - b) / d
			if g < b {
				h += 6
			}
		case g:
			h = (b-r)/d + 2
		case b:
			h = (r-g)/d + 4
		}
		h /= 6.0
	}

	if tint < 0 {
		l = l * (1.0 + tint)
	} else {
		l = l*(1.0-tint) + tint
	}
	if l < 0 {
		l = 0
	} else if l > 1 {
		l = 1
	}

	var nr, ng, nb float64
	if s == 0 {
		nr, ng, nb = l, l, l
	} else {
		var q float64
		if l < 0.5 {
			q = l * (1 + s)
		} else {
			q = l + s - l*s
		}
		p := 2*l - q
		nr = hue2rgb(p, q, h+1.0/3.0)
		ng = hue2rgb(p, q, h)
		nb = hue2rgb(p, q, h-1.0/3.0)
	}
	ri := uint32(math.Round(nr * 255))
	gi := uint32(math.Round(ng * 255))
	bi := uint32(math.Round(nb * 255))
	return ((ri & 0xFF) << 16) | ((gi & 0xFF) << 8) | (bi & 0xFF)
}

func hue2rgb(p, q, t float64) float64 {
	if t < 0 {
		t += 1
	}
	if t > 1 {
		t -= 1
	}
	if t < 1.0/6.0 {
		return p + (q-p)*6*t
	}
	if t < 0.5 {
		return q
	}
	if t < 2.0/3.0 {
		return p + (q-p)*(2.0/3.0-t)*6
	}
	return p
}

// rawColorSpec stores unresolved OOXML color attributes so palette overrides
// parsed later in styles.xml apply cleanly in a post-pass.
type rawColorSpec struct {
	set        bool
	auto       bool
	rgb        string
	hasTheme   bool
	themeIdx   int
	hasTint    bool
	tint       float64
	hasIndexed bool
	indexedIdx int
}

func captureColorSpec(attrs []xml.Attr) rawColorSpec {
	spec := rawColorSpec{set: true}
	if attrBool(attrs, "auto", false) {
		spec.auto = true
		return spec
	}
	if rgb := attrVal(attrs, "rgb"); rgb != "" {
		spec.rgb = SanitizeColorHex(rgb)
		return spec
	}
	if tStr := attrVal(attrs, "theme"); tStr != "" {
		if tIdx, err := strconv.Atoi(tStr); err == nil {
			spec.hasTheme = true
			spec.themeIdx = tIdx
			if tintStr := attrVal(attrs, "tint"); tintStr != "" {
				if tint, ok := parseFiniteFloat(tintStr); ok {
					spec.hasTint = true
					spec.tint = tint
				}
			}
			return spec
		}
	}
	if iStr := attrVal(attrs, "indexed"); iStr != "" {
		if idx, err := strconv.Atoi(iStr); err == nil {
			spec.hasIndexed = true
			spec.indexedIdx = idx
			return spec
		}
	}
	spec.set = false
	return spec
}

func resolveColorSpec(spec rawColorSpec, theme [12]uint32, palette []uint32, ignoreDefaultDk1 bool) string {
	if !spec.set || spec.auto {
		return ""
	}
	if spec.rgb != "" {
		return spec.rgb
	}
	if spec.hasTheme && spec.themeIdx >= 0 && spec.themeIdx < len(theme) {
		if ignoreDefaultDk1 && spec.themeIdx == 1 && !spec.hasTint {
			return ""
		}
		base := theme[spec.themeIdx]
		if spec.hasTint {
			base = applyColorTint(base, spec.tint)
		}
		return formatRGB(base)
	}
	if spec.hasIndexed && spec.indexedIdx >= 0 && spec.indexedIdx < len(palette) {
		if spec.indexedIdx == 64 {
			return ""
		}
		return formatRGB(palette[spec.indexedIdx])
	}
	return ""
}

type rawFont struct {
	name      string
	size      float64
	bold      bool
	italic    bool
	underline bool
	strike    bool
	color     string
	colorSpec rawColorSpec
}

type rawBorderSide struct {
	style     string
	color     string
	colorSpec rawColorSpec
}

type rawBorder struct {
	top    *rawBorderSide
	right  *rawBorderSide
	bottom *rawBorderSide
	left   *rawBorderSide
}

type rawFill struct {
	pattern   string
	colorSpec rawColorSpec
}

type rawXF struct {
	numFmtID  int
	fontID    int
	fillID    int
	borderID  int
	hAlign    string
	vAlign    string
	wrapText  bool
	indent    int
	rotation  int
}

// parseXLSXStyles parses `xl/styles.xml` into resolved Style entries and numFmt lookup map.
func parseXLSXStyles(data []byte, theme [12]uint32) ([]Style, map[int]string) {
	styles, numFmts, _ := parseXLSXStylesWithPalette(data, theme)
	return styles, numFmts
}

// parseXLSXStylesWithPalette parses `xl/styles.xml` and also returns the resolved 64-entry indexed color palette.
func parseXLSXStylesWithPalette(data []byte, theme [12]uint32) ([]Style, map[int]string, []uint32) {
	palette := make([]uint32, len(ExcelIndexedPalette))
	copy(palette, ExcelIndexedPalette[:])
	numFmts := make(map[int]string)
	if len(data) == 0 {
		return []Style{{FontSize: 11}}, numFmts, palette
	}

	var fonts []rawFont
	var fills []rawFill
	var borders []rawBorder
	var xfs []rawXF

	dec := newBoundedXMLDecoder(data)
	var section string
	inIndexedColors := false
	customIdx := 0

	var curFont *rawFont
	var curFill *rawFill
	var curBorder *rawBorder
	var borderEdge string

	var inCellXfs bool
	var curXF *rawXF

	for {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numFmt":
				if idStr := attrVal(t.Attr, "numFmtId"); idStr != "" {
					if id, perr := strconv.Atoi(idStr); perr == nil {
						numFmts[id] = attrVal(t.Attr, "formatCode")
					}
				}
			case "indexedColors":
				inIndexedColors = true
				customIdx = 0
			case "rgbColor":
				if inIndexedColors && customIdx < len(palette) {
					if rgb := SanitizeColorHex(attrVal(t.Attr, "rgb")); rgb != "" {
						if val, perr := strconv.ParseUint(strings.TrimPrefix(rgb, "#"), 16, 32); perr == nil {
							palette[customIdx] = uint32(val)
						}
					}
					customIdx++
				}
			case "fonts", "fills", "borders":
				section = t.Name.Local
			case "cellXfs":
				inCellXfs = true
				section = "cellXfs"
			case "cellStyleXfs":
				inCellXfs = false
				section = "cellStyleXfs"
			case "font":
				if section == "fonts" {
					f := rawFont{size: 11}
					curFont = &f
				}
			case "name", "rFont":
				if curFont != nil {
					curFont.name = attrVal(t.Attr, "val")
				}
			case "sz":
				if curFont != nil {
					if sz, ok := parseFiniteFloat(attrVal(t.Attr, "val")); ok && sz > 0 && sz <= 4096 {
						curFont.size = sz
					}
				}
			case "b":
				if curFont != nil {
					curFont.bold = attrBool(t.Attr, "val", true)
				}
			case "i":
				if curFont != nil {
					curFont.italic = attrBool(t.Attr, "val", true)
				}
			case "u":
				if curFont != nil {
					val := attrVal(t.Attr, "val")
					curFont.underline = val != "none"
				}
			case "strike":
				if curFont != nil {
					curFont.strike = attrBool(t.Attr, "val", true)
				}
			case "fill":
				if section == "fills" {
					fl := rawFill{}
					curFill = &fl
				}
			case "patternFill":
				if curFill != nil {
					curFill.pattern = attrVal(t.Attr, "patternType")
				}
			case "gradientFill":
				if curFill != nil {
					curFill.pattern = "solid"
				}
			case "fgColor":
				if curFill != nil && (curFill.pattern == "solid" || curFill.pattern == "") {
					curFill.colorSpec = captureColorSpec(t.Attr)
				}
			case "border":
				if section == "borders" {
					b := rawBorder{}
					curBorder = &b
				}
			case "top", "right", "bottom", "left", "start", "end":
				if curBorder != nil {
					edge := t.Name.Local
					if edge == "start" {
						edge = "left"
					} else if edge == "end" {
						edge = "right"
					}
					borderEdge = edge
					st := attrVal(t.Attr, "style")
					if st != "" && st != "none" {
						side := &rawBorderSide{style: mapBorderStyle(st)}
						switch borderEdge {
						case "top":
							curBorder.top = side
						case "right":
							curBorder.right = side
						case "bottom":
							curBorder.bottom = side
						case "left":
							curBorder.left = side
						}
					}
				}
			case "color":
				if curFont != nil {
					curFont.colorSpec = captureColorSpec(t.Attr)
				} else if curFill != nil && !curFill.colorSpec.set && curFill.pattern == "solid" {
					// First <stop><color> of <gradientFill>
					curFill.colorSpec = captureColorSpec(t.Attr)
				} else if curBorder != nil && borderEdge != "" {
					spec := captureColorSpec(t.Attr)
					switch borderEdge {
					case "top":
						if curBorder.top != nil {
							curBorder.top.colorSpec = spec
						}
					case "right":
						if curBorder.right != nil {
							curBorder.right.colorSpec = spec
						}
					case "bottom":
						if curBorder.bottom != nil {
							curBorder.bottom.colorSpec = spec
						}
					case "left":
						if curBorder.left != nil {
							curBorder.left.colorSpec = spec
						}
					}
				}
			case "xf":
				if inCellXfs {
					xf := rawXF{}
					xf.numFmtID, _ = strconv.Atoi(attrVal(t.Attr, "numFmtId"))
					xf.fontID, _ = strconv.Atoi(attrVal(t.Attr, "fontId"))
					xf.fillID, _ = strconv.Atoi(attrVal(t.Attr, "fillId"))
					xf.borderID, _ = strconv.Atoi(attrVal(t.Attr, "borderId"))
					curXF = &xf
				}
			case "alignment":
				if curXF != nil {
					curXF.hAlign = mapHAlign(attrVal(t.Attr, "horizontal"))
					curXF.vAlign = mapVAlign(attrVal(t.Attr, "vertical"))
					curXF.wrapText = attrBool(t.Attr, "wrapText", false)
					if ind, err := strconv.Atoi(attrVal(t.Attr, "indent")); err == nil && ind > 0 {
						curXF.indent = ind
					}
					if rot, err := strconv.Atoi(attrVal(t.Attr, "textRotation")); err == nil && rot != 0 {
						if rot > 90 && rot <= 180 {
							rot = -(rot - 90)
						}
						curXF.rotation = rot
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "indexedColors":
				inIndexedColors = false
				if customIdx > 0 && customIdx < len(palette) {
					palette = palette[:customIdx]
				}
			case "fonts", "fills", "borders":
				section = ""
			case "cellXfs":
				inCellXfs = false
				section = ""
			case "cellStyleXfs":
				section = ""
			case "font":
				if curFont != nil {
					fonts = append(fonts, *curFont)
					curFont = nil
				}
			case "fill":
				if curFill != nil {
					fills = append(fills, *curFill)
					curFill = nil
				}
			case "top", "right", "bottom", "left", "start", "end", "diagonal":
				borderEdge = ""
			case "border":
				if curBorder != nil {
					borders = append(borders, *curBorder)
					curBorder = nil
				}
			case "xf":
				if curXF != nil {
					xfs = append(xfs, *curXF)
					curXF = nil
				}
			}
		}
	}

	// Post-pass color & XF resolution so trailing <indexedColors> overrides take effect everywhere,
	// and cellXfs font/fill/border/numFmt/alignment are applied unconditionally (matching ECMA-376 / GridCraft).
	resolvedFills := make([]string, len(fills))
	for i, fl := range fills {
		if fl.pattern == "solid" {
			resolvedFills[i] = resolveColorSpec(fl.colorSpec, theme, palette, false)
		}
	}

	styles := make([]Style, 0, len(xfs))
	for _, xf := range xfs {
		code := BuiltinNumFmt(xf.numFmtID)
		if c, ok := numFmts[xf.numFmtID]; ok {
			code = c
		}
		s := Style{
			NumFmt:   code,
			FontSize: 11,
			HAlign:   xf.hAlign,
			VAlign:   xf.vAlign,
			WrapText: xf.wrapText,
			Indent:   xf.indent,
			Rotation: xf.rotation,
		}
		if xf.fontID >= 0 && xf.fontID < len(fonts) {
			f := fonts[xf.fontID]
			s.FontName = f.name
			if f.size > 0 {
				s.FontSize = f.size
			}
			s.Bold = f.bold
			s.Italic = f.italic
			s.Underline = f.underline
			s.Strike = f.strike
			s.FontColor = resolveColorSpec(f.colorSpec, theme, palette, true)
		}
		if xf.fillID >= 0 && xf.fillID < len(resolvedFills) {
			s.FillColor = resolvedFills[xf.fillID]
		}
		if xf.borderID >= 0 && xf.borderID < len(borders) {
			b := borders[xf.borderID]
			if b.top != nil {
				s.BorderTop = &BorderSide{Style: b.top.style, Color: resolveColorSpec(b.top.colorSpec, theme, palette, false)}
			}
			if b.right != nil {
				s.BorderRight = &BorderSide{Style: b.right.style, Color: resolveColorSpec(b.right.colorSpec, theme, palette, false)}
			}
			if b.bottom != nil {
				s.BorderBottom = &BorderSide{Style: b.bottom.style, Color: resolveColorSpec(b.bottom.colorSpec, theme, palette, false)}
			}
			if b.left != nil {
				s.BorderLeft = &BorderSide{Style: b.left.style, Color: resolveColorSpec(b.left.colorSpec, theme, palette, false)}
			}
		}
		styles = append(styles, s)
	}

	if len(styles) == 0 {
		styles = []Style{{FontSize: 11}}
	}
	return styles, numFmts, palette
}

func parseXLSXDxfs(data []byte, theme [12]uint32, palette []uint32, numFmts map[int]string) []dxfStyle {
	if len(data) == 0 {
		return nil
	}
	dec := newBoundedXMLDecoder(data)
	var out []dxfStyle
	inDxfs := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dxfs":
				inDxfs = true
			case "dxf":
				if inDxfs {
					out = append(out, parseSingleDxfElement(dec, theme, palette, numFmts))
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dxfs" {
				inDxfs = false
			}
		}
	}
	return out
}

func parseSingleDxfElement(dec *boundedXMLDecoder, theme [12]uint32, palette []uint32, numFmts map[int]string) dxfStyle {
	var cur dxfStyle
	inFill := false
	inFont := false
	inBorder := false
	borderEdge := ""
	patType := ""
	fgHex := ""
	bgHex := ""
	boolPtr := func(v bool) *bool { return &v }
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
			case "fill":
				inFill = true
				patType = ""
				fgHex = ""
				bgHex = ""
			case "patternFill":
				if inFill {
					patType = strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "patternType")))
				}
			case "font":
				inFont = true
			case "border":
				inBorder = true
				borderEdge = ""
			case "top", "right", "bottom", "left", "start", "end":
				if inBorder {
					borderEdge = t.Name.Local
					if st := strings.TrimSpace(attrVal(t.Attr, "style")); st != "" && st != "none" {
						side := &BorderSide{Style: mapBorderStyle(st)}
						switch borderEdge {
						case "top":
							cur.BorderTop = side
						case "right", "end":
							if cur.BorderRight == nil {
								cur.BorderRight = side
							}
						case "bottom":
							cur.BorderBottom = side
						case "left", "start":
							if cur.BorderLeft == nil {
								cur.BorderLeft = side
							}
						}
					}
				}
			case "b":
				if inFont {
					cur.Bold = boolPtr(attrBool(t.Attr, "val", true))
				}
			case "i":
				if inFont {
					cur.Italic = boolPtr(attrBool(t.Attr, "val", true))
				}
			case "u":
				if inFont {
					uVal := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "val")))
					cur.Underline = boolPtr(uVal != "none")
				}
			case "strike":
				if inFont {
					cur.Strike = boolPtr(attrBool(t.Attr, "val", true))
				}
			case "sz":
				if inFont {
					if sz, ok := parseFiniteFloat(attrVal(t.Attr, "val")); ok && sz > 0 && sz <= 409 {
						v := sz
						cur.FontSize = &v
					}
				}
			case "name", "rFont":
				if inFont && cur.FontName == "" {
					if nm := strings.TrimSpace(attrVal(t.Attr, "val")); nm != "" {
						cur.FontName = nm
					}
				}
			case "numFmt":
				if fc := attrVal(t.Attr, "formatCode"); fc != "" {
					cur.NumFmt = fc
				} else if idStr := attrVal(t.Attr, "numFmtId"); idStr != "" {
					if id, perr := strconv.Atoi(idStr); perr == nil {
						if c, ok := numFmts[id]; ok {
							cur.NumFmt = c
						} else if c := BuiltinNumFmt(id); c != "" {
							cur.NumFmt = c
						}
					}
				}
			case "alignment":
				if h := mapHAlign(attrVal(t.Attr, "horizontal")); h != "" {
					cur.HAlign = h
				}
				if v := mapVAlign(attrVal(t.Attr, "vertical")); v != "" {
					cur.VAlign = v
				}
				if attrVal(t.Attr, "wrapText") != "" {
					cur.WrapText = boolPtr(attrBool(t.Attr, "wrapText", false))
				}
				if ind, err := strconv.Atoi(attrVal(t.Attr, "indent")); err == nil && ind >= 0 {
					cur.Indent = &ind
				}
				if rot, err := strconv.Atoi(attrVal(t.Attr, "textRotation")); err == nil && rot != 0 {
					if rot > 90 && rot <= 180 {
						rot = -(rot - 90)
					}
					cur.Rotation = &rot
				}
			case "fgColor":
				if inFill && fgHex == "" {
					if c := resolveColorSpec(captureColorSpec(t.Attr), theme, palette, false); c != "" {
						fgHex = c
					}
				}
			case "bgColor":
				if inFill && bgHex == "" {
					if c := resolveColorSpec(captureColorSpec(t.Attr), theme, palette, false); c != "" {
						bgHex = c
					}
				}
			case "color":
				if inBorder && borderEdge != "" {
					c := resolveColorSpec(captureColorSpec(t.Attr), theme, palette, false)
					if c != "" {
						switch borderEdge {
						case "top":
							if cur.BorderTop != nil {
								cur.BorderTop.Color = c
							}
						case "right", "end":
							if cur.BorderRight != nil {
								cur.BorderRight.Color = c
							}
						case "bottom":
							if cur.BorderBottom != nil {
								cur.BorderBottom.Color = c
							}
						case "left", "start":
							if cur.BorderLeft != nil {
								cur.BorderLeft.Color = c
							}
						}
					}
				} else if inFont && cur.FontColor == "" {
					if c := resolveColorSpec(captureColorSpec(t.Attr), theme, palette, true); c != "" {
						cur.FontColor = c
					}
				}
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "fill":
				if inFill && patType != "none" {
					if patType == "" || patType == "solid" {
						if fgHex != "" {
							cur.FillColor = fgHex
						} else if bgHex != "" {
							cur.FillColor = bgHex
						}
					} else if bgHex != "" {
						cur.FillColor = bgHex
					} else if fgHex != "" {
						cur.FillColor = fgHex
					}
				}
				inFill = false
			case "font":
				inFont = false
			case "top", "right", "bottom", "left", "start", "end":
				borderEdge = ""
			case "border":
				inBorder = false
				borderEdge = ""
			}
		}
	}
	return cur
}

func mapBorderStyle(s string) string {
	switch strings.ToLower(s) {
	case "medium", "mediumdashed", "mediumdashdot":
		return "medium"
	case "thick":
		return "thick"
	case "dashed", "dashdot", "dashdotdot":
		return "dashed"
	case "dotted", "hair":
		return "dotted"
	case "double":
		return "double"
	default:
		return "thin"
	}
}

func mapHAlign(s string) string {
	switch strings.ToLower(s) {
	case "left", "center", "right", "justify", "fill", "distributed":
		return strings.ToLower(s)
	case "centercontinuous":
		return "centerContinuous"
	default:
		return ""
	}
}

func mapVAlign(s string) string {
	switch strings.ToLower(s) {
	case "top":
		return "top"
	case "center":
		return "middle"
	case "bottom":
		return "bottom"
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

func attrBool(attrs []xml.Attr, local string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(attrVal(attrs, local)))
	if v == "" {
		return def
	}
	return v == "1" || v == "true"
}
