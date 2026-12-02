package deckdoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	emuPerPoint    = 12700.0
	emuPerInch     = 914400.0
	masterPerPoint = 8.0 // MS-PPT master units: 576 units/inch = 8 units/point (72 pt/inch)
)

func emuToPt(v int64) float64 {
	return float64(v) / emuPerPoint
}

func masterToPt(v int64) float64 {
	return float64(v) / masterPerPoint
}

func angle60kToDeg(v int64) float64 {
	return float64(v) / 60000.0
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ParseCSSLengthPt converts ODF/CSS lengths ("28.002cm", "14pt", "2in", "10mm", "96px") to points.
func ParseCSSLengthPt(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, false
	}
	var unit string
	var mult float64
	switch {
	case strings.HasSuffix(s, "pt"):
		unit, mult = "pt", 1.0
	case strings.HasSuffix(s, "cm"):
		unit, mult = "cm", 72.0/2.54
	case strings.HasSuffix(s, "mm"):
		unit, mult = "mm", 72.0/25.4
	case strings.HasSuffix(s, "in"):
		unit, mult = "in", 72.0
	case strings.HasSuffix(s, "px"):
		unit, mult = "px", 72.0/96.0
	case strings.HasSuffix(s, "pc"):
		unit, mult = "pc", 12.0
	default:
		// Bare number interpreted as pt in OOXML/SVG contexts when positive.
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, true
		}
		return 0, false
	}
	numStr := strings.TrimSpace(strings.TrimSuffix(s, unit))
	v, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, false
	}
	return v * mult, true
}

// ColorTransform stores DrawingML color modifier child tags (<a:lumMod>, <a:tint>, etc.).
type ColorTransform struct {
	Name  string // "lumMod", "lumOff", "tint", "shade", "satMod", "satOff", "alpha", "alphaMod", "alphaOff", "comp", "inv"
	Value float64
}

// ResolveThemeColor resolves a DrawingML color token + modifier chain against theme + colorMap.
func ResolveThemeColor(kind string, rawVal string, phClr string, theme Theme, clrMapOverride map[string]string, transforms []ColorTransform) (string, float64) {
	var baseHex string
	switch kind {
	case "srgbClr":
		baseHex = normalizeHex6(rawVal)
	case "sysClr":
		baseHex = normalizeHex6(rawVal) // lastClr attribute preferred
		if baseHex == "" {
			if strings.EqualFold(rawVal, "windowText") {
				baseHex = "000000"
			} else if strings.EqualFold(rawVal, "window") {
				baseHex = "FFFFFF"
			}
		}
	case "prstClr":
		baseHex = presetColorHex(rawVal)
	case "schemeClr":
		if strings.EqualFold(rawVal, "phClr") {
			baseHex = strings.TrimPrefix(phClr, "#")
		} else {
			slot := rawVal
			if clrMapOverride != nil {
				if mapped, ok := clrMapOverride[slot]; ok && mapped != "" {
					slot = mapped
				}
			}
			if slot == rawVal && theme.ColorMap != nil {
				if mapped, ok := theme.ColorMap[slot]; ok && mapped != "" {
					slot = mapped
				}
			}
			if hex, ok := theme.Colors[slot]; ok {
				baseHex = strings.TrimPrefix(hex, "#")
			} else if hex, ok := theme.Colors[strings.ToLower(slot)]; ok {
				baseHex = strings.TrimPrefix(hex, "#")
			}
		}
	}

	if baseHex == "" {
		return "", 0
	}
	r, g, b := parseHexRGB(baseHex)
	alpha := 1.0

	for _, tr := range transforms {
		v := tr.Value / 100000.0
		switch tr.Name {
		case "alpha":
			alpha = clamp01(v)
		case "alphaMod":
			alpha = clamp01(alpha * v)
		case "alphaOff":
			alpha = clamp01(alpha + v)
		case "lumMod":
			h, s, l := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(h, s, clamp01(l*v))
		case "lumOff":
			h, s, l := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(h, s, clamp01(l+v))
		case "satMod":
			h, s, l := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(h, clamp01(s*v), l)
		case "satOff":
			h, s, l := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(h, clamp01(s+v), l)
		case "tint":
			r, g, b = applyLinearTintShade(r, g, b, v, true)
		case "shade":
			r, g, b = applyLinearTintShade(r, g, b, v, false)
		case "inv":
			r, g, b = 255-r, 255-g, 255-b
		case "comp":
			h, s, l := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(math.Mod(h+0.5, 1.0), s, l)
		case "gray":
			y := uint8(math.Round(0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)))
			r, g, b = y, y, y
		case "hueMod":
			h, s, l := rgbToHSL(r, g, b)
			nh := math.Mod(h*v, 1.0)
			if nh < 0 {
				nh += 1.0
			}
			r, g, b = hslToRGB(nh, s, l)
		case "hueOff":
			// OOXML angle in 60000ths of a degree: normalize to [0..1) turn
			h, s, l := rgbToHSL(r, g, b)
			deg := tr.Value / 60000.0
			nh := math.Mod(h+deg/360.0, 1.0)
			if nh < 0 {
				nh += 1.0
			}
			r, g, b = hslToRGB(nh, s, l)
		case "redMod":
			r = uint8(math.Round(clamp01(float64(r)/255.0*v) * 255.0))
		case "red":
			r = uint8(math.Round(clamp01(v) * 255.0))
		case "redOff":
			r = uint8(math.Round(clamp01(float64(r)/255.0+v) * 255.0))
		case "greenMod":
			g = uint8(math.Round(clamp01(float64(g)/255.0*v) * 255.0))
		case "green":
			g = uint8(math.Round(clamp01(v) * 255.0))
		case "greenOff":
			g = uint8(math.Round(clamp01(float64(g)/255.0+v) * 255.0))
		case "blueMod":
			b = uint8(math.Round(clamp01(float64(b)/255.0*v) * 255.0))
		case "blue":
			b = uint8(math.Round(clamp01(v) * 255.0))
		case "blueOff":
			b = uint8(math.Round(clamp01(float64(b)/255.0+v) * 255.0))
		case "lum":
			h, s, _ := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(h, s, clamp01(v))
		case "sat":
			h, _, l := rgbToHSL(r, g, b)
			r, g, b = hslToRGB(h, clamp01(v), l)
		case "hue":
			_, s, l := rgbToHSL(r, g, b)
			deg := tr.Value / 60000.0
			nh := math.Mod(deg/360.0, 1.0)
			if nh < 0 {
				nh += 1.0
			}
			r, g, b = hslToRGB(nh, s, l)
		case "gamma":
			r = srgbGammaEncode(float64(r) / 255.0)
			g = srgbGammaEncode(float64(g) / 255.0)
			b = srgbGammaEncode(float64(b) / 255.0)
		case "invGamma":
			r = srgbGammaDecode(float64(r) / 255.0)
			g = srgbGammaDecode(float64(g) / 255.0)
			b = srgbGammaDecode(float64(b) / 255.0)
		}
	}

	return fmt.Sprintf("#%02X%02X%02X", r, g, b), alpha
}

func srgbGammaEncode(lin float64) uint8 {
	lin = clamp01(lin)
	var s float64
	if lin <= 0.0031308 {
		s = lin * 12.92
	} else {
		s = 1.055*math.Pow(lin, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(clamp01(s) * 255.0))
}

func srgbGammaDecode(s float64) uint8 {
	s = clamp01(s)
	var lin float64
	if s <= 0.04045 {
		lin = s / 12.92
	} else {
		lin = math.Pow((s+0.055)/1.055, 2.4)
	}
	return uint8(math.Round(clamp01(lin) * 255.0))
}

// NormalizeDrawingMLBullet maps Wingdings/Symbol/Webdings/PUA bullet characters to standard Unicode.
func NormalizeDrawingMLBullet(charStr, fontName string) string {
	if charStr == "" {
		return ""
	}
	lowFont := strings.ToLower(strings.TrimSpace(fontName))
	isWingdings := strings.Contains(lowFont, "wingdings")
	isSymbol := strings.Contains(lowFont, "symbol")
	isWebdings := strings.Contains(lowFont, "webdings")

	var sb strings.Builder
	for _, r := range charStr {
		if r >= 0xF000 && r <= 0xF0FF {
			r = mapSymbolWingdingsCode(byte(r & 0x00FF))
		} else if isWingdings || isWebdings {
			if r >= 0x20 && r <= 0xFF {
				r = mapWingdingsASCII(r)
			}
		} else if isSymbol {
			if r >= 0x20 && r <= 0xFF {
				r = mapSymbolASCII(r)
			}
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func mapSymbolWingdingsCode(code byte) rune {
	switch code {
	case 0xB7, 0x9F:
		return '•'
	case 0xA7, 0x6E, 0x71:
		return '▪'
	case 0x6F, 0xA1:
		return '○'
	case 0x6C, 0x77, 0x78:
		return '●'
	case 0xD8, 0xE0, 0xFE:
		return '➢'
	case 0xFC:
		return '✓'
	case 0x75, 0x76:
		return '❖'
	case 0x2B:
		return '+'
	case 0x2D:
		return '–'
	default:
		return '•'
	}
}

func mapWingdingsASCII(r rune) rune {
	switch r {
	case 'l':
		return '●'
	case 'n', 'q', '§':
		return '▪'
	case 'o':
		return '○'
	case 'u', 'v':
		return '❖'
	case 'ü':
		return '✓'
	case 'Ø':
		return '➢'
	case '+':
		return '+'
	case '-':
		return '–'
	case '·':
		return '•'
	default:
		return r
	}
}

func mapSymbolASCII(r rune) rune {
	switch r {
	case '·':
		return '•'
	case '-':
		return '–'
	case '+':
		return '+'
	default:
		return r
	}
}

func normalizeHex6(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return ""
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return ""
		}
	}
	return strings.ToUpper(s)
}

func parseHexRGB(hex6 string) (uint8, uint8, uint8) {
	if len(hex6) != 6 {
		return 0, 0, 0
	}
	rv, _ := strconv.ParseUint(hex6[0:2], 16, 8)
	gv, _ := strconv.ParseUint(hex6[2:4], 16, 8)
	bv, _ := strconv.ParseUint(hex6[4:6], 16, 8)
	return uint8(rv), uint8(gv), uint8(bv)
}

func applyLinearTintShade(r, g, b uint8, factor float64, tint bool) (uint8, uint8, uint8) {
	factor = clamp01(factor)
	srgbToLin := func(u uint8) float64 {
		c := float64(u) / 255.0
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	linToSrgb := func(l float64) uint8 {
		l = clamp01(l)
		var s float64
		if l <= 0.0031308 {
			s = l * 12.92
		} else {
			s = 1.055*math.Pow(l, 1.0/2.4) - 0.055
		}
		return uint8(math.Round(s * 255.0))
	}
	adjust := func(u uint8) uint8 {
		lin := srgbToLin(u)
		if tint {
			return linToSrgb(lin*factor + (1.0 - factor))
		}
		return linToSrgb(lin * factor)
	}
	return adjust(r), adjust(g), adjust(b)
}

func rgbToHSL(ru, gu, bu uint8) (float64, float64, float64) {
	r := float64(ru) / 255.0
	g := float64(gu) / 255.0
	b := float64(bu) / 255.0
	maxV := math.Max(r, math.Max(g, b))
	minV := math.Min(r, math.Min(g, b))
	l := (maxV + minV) / 2.0
	if maxV == minV {
		return 0, 0, l
	}
	d := maxV - minV
	var s float64
	if l > 0.5 {
		s = d / (2.0 - maxV - minV)
	} else {
		s = d / (maxV + minV)
	}
	var h float64
	switch maxV {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6.0
		}
	case g:
		h = (b-r)/d + 2.0
	default:
		h = (r-g)/d + 4.0
	}
	h /= 6.0
	return h, s, l
}

func hslToRGB(h, s, l float64) (uint8, uint8, uint8) {
	if s == 0 {
		u := uint8(math.Round(clamp01(l) * 255.0))
		return u, u, u
	}
	hue2rgb := func(p, q, t float64) float64 {
		if t < 0 {
			t += 1
		}
		if t > 1 {
			t -= 1
		}
		if t < 1.0/6.0 {
			return p + (q-p)*6.0*t
		}
		if t < 0.5 {
			return q
		}
		if t < 2.0/3.0 {
			return p + (q-p)*(2.0/3.0-t)*6.0
		}
		return p
	}
	var q float64
	if l < 0.5 {
		q = l * (1.0 + s)
	} else {
		q = l + s - l*s
	}
	p := 2.0*l - q
	r := uint8(math.Round(clamp01(hue2rgb(p, q, h+1.0/3.0)) * 255.0))
	g := uint8(math.Round(clamp01(hue2rgb(p, q, h)) * 255.0))
	b := uint8(math.Round(clamp01(hue2rgb(p, q, h-1.0/3.0)) * 255.0))
	return r, g, b
}

var drawingMLPresetColors = map[string]string{
	"aliceBlue": "F0F8FF", "antiqueWhite": "FAEBD7", "aqua": "00FFFF", "aquamarine": "7FFFD4",
	"azure": "F0FFFF", "beige": "F5F5DC", "bisque": "FFE4C4", "black": "000000",
	"blanchedAlmond": "FFEBCD", "blue": "0000FF", "blueViolet": "8A2BE2", "brown": "A52A2A",
	"burlyWood": "DEB887", "cadetBlue": "5F9EA0", "chartreuse": "7FFF00", "chocolate": "D2691E",
	"coral": "FF7F50", "cornflowerBlue": "6495ED", "cornsilk": "FFF8DC", "crimson": "DC143C",
	"cyan": "00FFFF", "darkBlue": "00008B", "dkBlue": "00008B", "darkCyan": "008B8B",
	"dkCyan": "008B8B", "darkGoldenrod": "B8860B", "darkGray": "A9A9A9", "dkGray": "A9A9A9",
	"darkGreen": "006400", "dkGreen": "006400", "darkGrey": "A9A9A9", "dkGrey": "A9A9A9",
	"darkKhaki": "BDB76B", "darkMagenta": "8B008B", "dkMagenta": "8B008B", "darkOliveGreen": "556B2F",
	"darkOrange": "FF8C00", "darkOrchid": "9932CC", "darkRed": "8B0000", "dkRed": "8B0000",
	"darkSalmon": "E9967A", "darkSeaGreen": "8FBC8F", "darkSlateBlue": "483D8B", "darkSlateGray": "2F4F4F",
	"dkSlateGray": "2F4F4F", "darkTurquoise": "00CED1", "darkViolet": "9400D3", "dkViolet": "9400D3",
	"deepPink": "FF1493", "deepSkyBlue": "00BFFF", "dimGray": "696969", "dimGrey": "696969",
	"dodgerBlue": "1E90FF", "firebrick": "B22222", "floralWhite": "FFFAF0", "forestGreen": "228B22",
	"fuchsia": "FF00FF", "gainsboro": "DCDCDC", "ghostWhite": "F8F8FF", "gold": "FFD700",
	"goldenrod": "DAA520", "gray": "808080", "grey": "808080", "green": "008000",
	"greenYellow": "ADFF2F", "honeydew": "F0FFF0", "hotPink": "FF69B4", "indianRed": "CD5C5C",
	"indigo": "4B0082", "ivory": "FFFFF0", "khaki": "F0E68C", "lavender": "E6E6FA",
	"lavenderBlush": "FFF0F5", "lawnGreen": "7CFC00", "lemonChiffon": "FFFACD", "lightBlue": "ADD8E6",
	"ltBlue": "ADD8E6", "lightCoral": "F08080", "lightCyan": "E0FFFF", "ltCyan": "E0FFFF",
	"lightGoldenrodYellow": "FAFAD2", "lightGray": "D3D3D3", "ltGray": "D3D3D3", "lightGreen": "90EE90",
	"ltGreen": "90EE90", "lightGrey": "D3D3D3", "ltGrey": "D3D3D3", "lightPink": "FFB6C1",
	"lightSalmon": "FFA07A", "lightSeaGreen": "20B2AA", "lightSkyBlue": "87CEFA", "lightSlateGray": "778899",
	"ltSlateGray": "778899", "lightSteelBlue": "B0C4DE", "lightYellow": "FFFFE0", "ltYellow": "FFFFE0",
	"lime": "00FF00", "limeGreen": "32CD32", "linen": "FAF0E6", "magenta": "FF00FF",
	"maroon": "800000", "medAquamarine": "66CDAA", "medBlue": "0000CD", "medOrchid": "BA55D3",
	"medPurple": "9370DB", "medSeaGreen": "3CB371", "medSlateBlue": "7B68EE", "medSpringGreen": "00FA9A",
	"medTurquoise": "48D1CC", "medVioletRed": "C71585", "midnightBlue": "191970", "mintCream": "F5FFFA",
	"mistyRose": "FFE4E1", "moccasin": "FFE4B5", "navajoWhite": "FFDEAD", "navy": "000080",
	"oldLace": "FDF5E6", "olive": "808000", "oliveDrab": "6B8E23", "orange": "FFA500",
	"orangeRed": "FF4500", "orchid": "DA70D6", "paleGoldenrod": "EEE8AA", "paleGreen": "98FB98",
	"paleTurquoise": "AFEEEE", "paleVioletRed": "DB7093", "papayaWhip": "FFEFD5", "peachPuff": "FFDAB9",
	"peru": "CD853F", "pink": "FFC0CB", "plum": "DDA0DD", "powderBlue": "B0E0E6",
	"purple": "800080", "red": "FF0000", "rosyBrown": "BC8F8F", "royalBlue": "4169E1",
	"saddleBrown": "8B4513", "salmon": "FA8072", "sandyBrown": "F4A460", "seaGreen": "2E8B57",
	"seashell": "FFF5EE", "sienna": "A0522D", "silver": "C0C0C0", "skyBlue": "87CEEB",
	"slateBlue": "6A5ACD", "slateGray": "708090", "snow": "FFFAFA", "springGreen": "00FF7F",
	"steelBlue": "4682B4", "tan": "D2B48C", "teal": "008080", "thistle": "D8BFD8",
	"tomato": "FF6347", "turquoise": "40E0D0", "violet": "EE82EE", "wheat": "F5DEB3",
	"white": "FFFFFF", "whiteSmoke": "F5F5F5", "yellow": "FFFF00", "yellowGreen": "9ACD32",
}

var drawingMLPresetColorsLower = func() map[string]string {
	m := make(map[string]string, len(drawingMLPresetColors))
	for k, v := range drawingMLPresetColors {
		m[strings.ToLower(k)] = v
	}
	return m
}()

func presetColorHex(name string) string {
	if h, ok := drawingMLPresetColors[name]; ok {
		return h
	}
	if h, ok := drawingMLPresetColorsLower[strings.ToLower(name)]; ok {
		return h
	}
	return "000000"
}

// composeGroupBox transforms a child bounding box from group-local coordinates into parent coordinates.
func composeGroupBox(pX, pY, pW, pH, chX, chY, chW, chH, eX, eY, eW, eH float64) (float64, float64, float64, float64) {
	if chW <= 0 || chH <= 0 {
		return pX + (eX - chX), pY + (eY - chY), eW, eH
	}
	sx := pW / chW
	sy := pH / chH
	return pX + (eX-chX)*sx, pY + (eY-chY)*sy, eW * sx, eH * sy
}

func composeGroupElement(el *Element, pX, pY, pW, pH, chX, chY, chW, chH, grpRot float64, grpFlipH, grpFlipV bool) {
	el.X, el.Y, el.Width, el.Height = composeGroupBox(pX, pY, pW, pH, chX, chY, chW, chH, el.X, el.Y, el.Width, el.Height)
	gx, gy := pX+pW/2, pY+pH/2
	cx, cy := el.X+el.Width/2, el.Y+el.Height/2
	if grpFlipH {
		cx = gx - (cx - gx)
		el.FlipH = !el.FlipH
		el.RotationDeg = -el.RotationDeg
	}
	if grpFlipV {
		cy = gy - (cy - gy)
		el.FlipV = !el.FlipV
		el.RotationDeg = -el.RotationDeg
	}
	if grpRot != 0 {
		rad := grpRot * math.Pi / 180.0
		dx, dy := cx-gx, cy-gy
		cos, sin := math.Cos(rad), math.Sin(rad)
		cx = gx + dx*cos - dy*sin
		cy = gy + dx*sin + dy*cos
		el.RotationDeg += grpRot
	}
	el.X = cx - el.Width/2
	el.Y = cy - el.Height/2
}

func appendFloat2(b []byte, v float64) []byte {
	return strconv.AppendFloat(b, v, 'f', 2, 64)
}

func appendPt(b []byte, x, y float64) []byte {
	b = strconv.AppendFloat(b, x, 'f', 2, 64)
	b = append(b, ' ')
	return strconv.AppendFloat(b, y, 'f', 2, 64)
}

// PresetGeomSVGPath generates an SVG path `d` string in [0..w] x [0..h] for 45+ DrawingML preset shapes.
func PresetGeomSVGPath(prst string, w, h float64, avs map[string]float64) string {
	if prst == "line" || prst == "straightConnector1" {
		var buf [48]byte
		b := append(buf[:0], "M 0 0 L "...)
		b = appendPt(b, math.Max(0, w), math.Max(0, h))
		return string(b)
	}
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = 1
	}
	m := math.Min(w, h)
	adj := func(key string, def float64) float64 {
		if avs != nil {
			if v, ok := avs[key]; ok {
				return v
			}
		}
		return def
	}
	f := func(x, y float64) string {
		var buf [32]byte
		return string(appendPt(buf[:0], x, y))
	}

	switch prst {
	case "", "rect", "rectangle":
		var buf [64]byte
		b := append(buf[:0], "M 0 0 L "...)
		b = appendPt(b, w, 0)
		b = append(b, " L "...)
		b = appendPt(b, w, h)
		b = append(b, " L "...)
		b = appendPt(b, 0, h)
		b = append(b, " Z"...)
		return string(b)
	case "roundRect", "round-rectangle":
		ratio := clamp01(adj("adj", 16667.0) / 100000.0)
		r := math.Min(m*ratio, m*0.48)
		if r == 0 {
			var buf [64]byte
			b := append(buf[:0], "M 0 0 L "...)
			b = appendPt(b, w, 0)
			b = append(b, " L "...)
			b = appendPt(b, w, h)
			b = append(b, " L "...)
			b = appendPt(b, 0, h)
			b = append(b, " Z"...)
			return string(b)
		}
		var buf [192]byte
		b := append(buf[:0], "M "...)
		b = appendFloat2(b, r)
		b = append(b, " 0 L "...)
		b = appendFloat2(b, w-r)
		b = append(b, " 0 Q "...)
		b = appendFloat2(b, w)
		b = append(b, " 0 "...)
		b = appendPt(b, w, r)
		b = append(b, " L "...)
		b = appendPt(b, w, h-r)
		b = append(b, " Q "...)
		b = appendPt(b, w, h)
		b = append(b, ' ')
		b = appendPt(b, w-r, h)
		b = append(b, " L "...)
		b = appendPt(b, r, h)
		b = append(b, " Q 0 "...)
		b = appendFloat2(b, h)
		b = append(b, " 0 "...)
		b = appendFloat2(b, h-r)
		b = append(b, " L 0 "...)
		b = appendFloat2(b, r)
		b = append(b, " Q 0 0 "...)
		b = appendFloat2(b, r)
		b = append(b, " 0 Z"...)
		return string(b)
	case "round2SameRect":
		r1 := math.Min(m*clamp01(adj("adj1", 16667.0)/100000.0), m*0.48)
		r2 := math.Min(m*clamp01(adj("adj2", 0.0)/100000.0), m*0.48)
		return roundedCornersRectPath(w, h, r1, r1, r2, r2)
	case "round1Rect":
		r := math.Min(m*clamp01(adj("adj", 16667.0)/100000.0), m*0.48)
		return roundedCornersRectPath(w, h, 0, r, 0, 0)
	case "round2DiagRect":
		r1 := math.Min(m*clamp01(adj("adj1", 16667.0)/100000.0), m*0.48)
		r2 := math.Min(m*clamp01(adj("adj2", 0.0)/100000.0), m*0.48)
		return roundedCornersRectPath(w, h, r1, 0, r2, 0)
	case "snip1Rect":
		s := m * clamp01(adj("adj", 16667.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s Z", f(w-s, 0), f(w, s), f(w, h), f(0, h))
	case "snip2SameRect":
		s := m * clamp01(adj("adj1", 16667.0)/100000.0)
		return fmt.Sprintf("M %s L %s L %s L %s L %s L %s Z", f(s, 0), f(w-s, 0), f(w, s), f(w, h), f(0, h), f(0, s))
	case "snip2DiagRect":
		s1 := m * clamp01(adj("adj1", 0.0)/100000.0)
		s2 := m * clamp01(adj("adj2", 16667.0)/100000.0)
		return fmt.Sprintf("M %s L %s L %s L %s L %s L %s Z",
			f(s1, 0), f(w, 0), f(w, h-s2), f(w-s2, h), f(0, h), f(0, s1))
	case "snipRoundRect":
		r := math.Min(m*clamp01(adj("adj1", 16667.0)/100000.0), m*0.48)
		s := m * clamp01(adj("adj2", 16667.0)/100000.0)
		return fmt.Sprintf("M %.2f 0 L %s L %s L %s L %s L 0 %.2f Q 0 0 %.2f 0 Z",
			r, f(w-s, 0), f(w, s), f(w, h), f(0, h), r, r)
	case "ellipse":
		rx, ry := w/2, h/2
		var buf [128]byte
		b := append(buf[:0], "M "...)
		b = appendFloat2(b, rx)
		b = append(b, " 0 A "...)
		b = appendPt(b, rx, ry)
		b = append(b, " 0 1 0 "...)
		b = appendPt(b, rx, h)
		b = append(b, " A "...)
		b = appendPt(b, rx, ry)
		b = append(b, " 0 1 0 "...)
		b = appendFloat2(b, rx)
		b = append(b, " 0 Z"...)
		return string(b)
	case "donut", "ring":
		rx, ry := w/2, h/2
		thickRatio := clamp01(adj("adj", 25000.0) / 100000.0)
		t := m * thickRatio
		irx, iry := math.Max(0, rx-t), math.Max(0, ry-t)
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z M %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f Z",
			rx, rx, ry, rx, h, rx, ry, rx,
			rx, ry-iry, irx, iry, rx, ry+iry, irx, iry, rx, ry-iry)
	case "blockArc":
		st := adj("adj1", 10800000.0) / 60000.0
		en := adj("adj2", 0.0) / 60000.0
		thick := clamp01(adj("adj3", 25000.0)/100000.0) * m
		return blockArcPath(w, h, st, en, thick)
	case "pie":
		st := adj("adj1", 0.0) / 60000.0
		en := adj("adj2", 16200000.0) / 60000.0
		return pieWedgePath(w, h, st, en, false)
	case "pieWedge":
		return pieWedgePath(w, h, 180.0, 270.0, false)
	case "chord":
		st := adj("adj1", 2700000.0) / 60000.0
		en := adj("adj2", 16200000.0) / 60000.0
		return pieWedgePath(w, h, st, en, true)
	case "teardrop":
		return fmt.Sprintf("M %.2f 0 L %.2f 0 L %.2f %.2f A %.2f %.2f 0 1 1 %.2f 0 Z",
			w/2, w, w, h/2, w/2, h/2, w/2)
	case "frame":
		t := math.Min(m*0.48, m*clamp01(adj("adj1", 12500.0)/100000.0))
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M %s L %s L %s L %s Z",
			f(w, 0), f(w, h), f(0, h), f(t, t), f(t, h-t), f(w-t, h-t), f(w-t, t))
	case "halfFrame":
		hf := clamp01(adj("adj1", 33333.0)/100000.0) * m
		vf := clamp01(adj("adj2", 33333.0)/100000.0) * w
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s L 0 %.2f Z",
			f(w, 0), f(w-vf, hf), f(vf, hf), f(vf, h-hf), h)
	case "corner":
		hf := clamp01(adj("adj1", 50000.0)/100000.0) * m
		vf := clamp01(adj("adj2", 50000.0)/100000.0) * m
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s L 0 %.2f Z",
			f(vf, 0), f(vf, h-hf), f(w, h-hf), f(w, h), h)
	case "triangle", "isoscelesTriangle":
		apex := clamp01(adj("adj", 50000.0)/100000.0) * w
		return fmt.Sprintf("M %s L %s L %s Z", f(apex, 0), f(w, h), f(0, h))
	case "rtTriangle":
		return fmt.Sprintf("M 0 0 L %s L %s Z", f(w, h), f(0, h))
	case "diamond":
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(w/2, 0), f(w, h/2), f(w/2, h), f(0, h/2))
	case "parallelogram":
		dx := w * clamp01(adj("adj", 25000.0)/100000.0)
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(dx, 0), f(w, 0), f(w-dx, h), f(0, h))
	case "trapezoid":
		dx := math.Min(w*0.49, m*clamp01(adj("adj", 25000.0)/100000.0))
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(dx, 0), f(w-dx, 0), f(w, h), f(0, h))
	case "officeTrapezoid":
		dx := math.Min(w*0.49, m*clamp01(adj("adj", 25000.0)/100000.0))
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z", f(w, 0), f(w-dx, h), f(dx, h))
	case "textBox":
		return fmt.Sprintf("M 0 0 H %.2f V %.2f H 0 Z", w, h)
	case "flowChartData":
		dx := w * 0.2
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(dx, 0), f(w, 0), f(w-dx, h), f(0, h))
	case "mathMinus":
		t := h * 0.14
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z", w*0.12, h/2-t, w*0.88, h/2+t, w*0.12)
	case "mathMultiply":
		return PresetGeomSVGPath("plus", w, h, avs)
	case "mathDivide":
		t := h * 0.12
		cr := m * 0.11
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z",
			w*0.12, h/2-t, w*0.88, h/2+t, w*0.12,
			w/2+cr, h*0.24, cr, cr, w/2-cr, h*0.24, cr, cr, w/2+cr, h*0.24,
			w/2+cr, h*0.76, cr, cr, w/2-cr, h*0.76, cr, cr, w/2+cr, h*0.76)
	case "mathEqual", "mathNotEqual":
		t := h * 0.11
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f H %.2f V %.2f H %.2f Z",
			w*0.12, h*0.33-t, w*0.88, h*0.33+t, w*0.12,
			w*0.12, h*0.67-t, w*0.88, h*0.67+t, w*0.12)
	case "smileyFace":
		return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z M %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f",
			w, h/2, w/2, h/2, 0.0, h/2, w/2, h/2, w, h/2,
			w*0.28, h*0.62, w*0.38, h*0.78, w*0.62, h*0.78, w*0.72, h*0.62)
	case "gear6":
		return starPolyPath(6, w, h, 0.72)
	case "leftRightArrowCallout", "upDownArrowCallout", "quadArrowCallout":
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z", w*0.15, h*0.15, w*0.85, h*0.85, w*0.15)
	case "pentagon":
		return regularPolyPath(5, w, h, -math.Pi/2)
	case "hexagon":
		return regularPolyPath(6, w, h, 0)
	case "heptagon":
		return regularPolyPath(7, w, h, -math.Pi/2)
	case "octagon":
		return regularPolyPath(8, w, h, math.Pi/8)
	case "plus", "mathPlus":
		t := m * clamp01(adj("adj", 25000.0)/100000.0)
		if t <= 0 {
			t = m * 0.25
		}
		x1, x2 := t, w-t
		y1, y2 := t, h-t
		return fmt.Sprintf("M %s L %s L %s L %s L %s L %s L %s L %s L %s L %s L %s L %s Z",
			f(x1, 0), f(x2, 0), f(x2, y1), f(w, y1), f(w, y2), f(x2, y2), f(x2, h), f(x1, h), f(x1, y2), f(0, y2), f(0, y1), f(x1, y1))
	case "rightArrow":
		headW := math.Min(w, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftH := h * clamp01(adj("adj1", 50000.0)/100000.0)
		yT, yB := (h-shaftH)/2, (h+shaftH)/2
		return fmt.Sprintf("M 0 %.2f L %.2f %.2f L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			yT, w-headW, yT, w-headW, w, h/2, w-headW, h, w-headW, yB, yB)
	case "leftArrow":
		headW := math.Min(w, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftH := h * clamp01(adj("adj1", 50000.0)/100000.0)
		yT, yB := (h-shaftH)/2, (h+shaftH)/2
		return fmt.Sprintf("M %.2f 0 L 0 %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			headW, h/2, headW, h, headW, yB, w, yB, w, yT, headW, yT)
	case "upArrow":
		headH := math.Min(h, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftW := w * clamp01(adj("adj1", 50000.0)/100000.0)
		xL, xR := (w-shaftW)/2, (w+shaftW)/2
		return fmt.Sprintf("M %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			w/2, w, headH, xR, headH, xR, h, xL, h, xL, headH, headH)
	case "downArrow":
		headH := math.Min(h, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftW := w * clamp01(adj("adj1", 50000.0)/100000.0)
		xL, xR := (w-shaftW)/2, (w+shaftW)/2
		return fmt.Sprintf("M %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f L %.2f %.2f Z",
			xL, xR, xR, h-headH, w, h-headH, w/2, h, h-headH, xL, h-headH)
	case "leftRightArrow":
		headW := math.Min(w*0.48, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftH := h * clamp01(adj("adj1", 50000.0)/100000.0)
		yT, yB := (h-shaftH)/2, (h+shaftH)/2
		return fmt.Sprintf("M 0 %.2f L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			h/2, headW, headW, yT, w-headW, yT, w-headW, w, h/2, w-headW, h, w-headW, yB, headW, yB, headW, h, 0.0, h/2)
	case "upDownArrow":
		headH := math.Min(h*0.48, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftW := w * clamp01(adj("adj1", 50000.0)/100000.0)
		xL, xR := (w-shaftW)/2, (w+shaftW)/2
		return fmt.Sprintf("M %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			w/2, w, headH, xR, headH, xR, h-headH, w, h-headH, w/2, h, h-headH, xL, h-headH, xL, headH, 0.0, headH)
	case "chevron":
		dx := math.Min(w, m*clamp01(adj("adj", 50000.0)/100000.0))
		return fmt.Sprintf("M 0 0 L %s L %s L %s L 0 %.2f L %s Z", f(w-dx, 0), f(w, h/2), f(w-dx, h), h, f(dx, h/2))
	case "homePlate":
		dx := math.Min(w, m*clamp01(adj("adj", 50000.0)/100000.0))
		return fmt.Sprintf("M 0 0 L %s L %s L %s L 0 %.2f Z", f(w-dx, 0), f(w, h/2), f(w-dx, h), h)
	case "notchedRightArrow":
		headW := math.Min(w, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftH := h * clamp01(adj("adj1", 50000.0)/100000.0)
		yT, yB := (h-shaftH)/2, (h+shaftH)/2
		notch := math.Min(w-headW, shaftH*0.5)
		return fmt.Sprintf("M 0 %.2f L %s L %s L %s L %s L %s L 0 %.2f L %s Z",
			yT, f(w-headW, yT), f(w-headW, 0), f(w, h/2), f(w-headW, h), f(w-headW, yB), yB, f(notch, h/2))
	case "star4":
		return starPolyPath(4, w, h, clamp01(adj("adj", 12500.0)/50000.0+0.1))
	case "star5":
		return starPolyPath(5, w, h, clamp01(adj("adj", 19098.0)/50000.0))
	case "star6":
		return starPolyPath(6, w, h, clamp01(adj("adj", 28868.0)/50000.0))
	case "star8":
		return starPolyPath(8, w, h, clamp01(adj("adj", 38268.0)/50000.0))
	case "heart":
		return fmt.Sprintf("M %.2f %.2f C %.2f %.2f 0 %.2f 0 %.2f C 0 %.2f %.2f %.2f %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f Z",
			w/2, h*0.95, w*0.1, h*0.65, h*0.5, h*0.3, h*0.05, w*0.4, h*0.02, w/2, h*0.25, w*0.6, h*0.02, w, h*0.05, w, h*0.3, w, h*0.5, w*0.9, h*0.65, w/2, h*0.95)
	case "cloud":
		return fmt.Sprintf("M %.2f %.2f C %.2f %.2f 0 %.2f 0 %.2f C 0 %.2f %.2f %.2f %.2f %.2f C %.2f 0 %.2f 0 %.2f %.2f C %.2f 0 %.2f 0 %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f Z",
			w*0.2, h*0.8, w*0.05, h*0.8, h*0.65, h*0.55, h*0.4, w*0.1, h*0.3, w*0.2, h*0.3,
			w*0.28, w*0.45, w*0.52, h*0.18, w*0.6, w*0.8, w*0.82, h*0.32,
			w, h*0.35, w, h*0.55, w*0.85, h*0.8, w*0.7, h*0.82, w*0.35, h*0.82, w*0.2, h*0.8)
	case "wedgeRectCallout":
		return fmt.Sprintf("M 0 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			w, w, h*0.78, w*0.4, h*0.78, w*0.22, h, w*0.25, h*0.78, h*0.78)
	case "wedgeRoundRectCallout":
		r := m * 0.08
		b := h * 0.78
		return fmt.Sprintf("M %.2f 0 L %.2f 0 Q %.2f 0 %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Q 0 %.2f 0 %.2f L 0 %.2f Q 0 0 %.2f 0 Z",
			r, w-r, w, w, r, w, b-r, w, b, w-r, b, w*0.4, b, w*0.22, h, w*0.25, b, r, b, b, b-r, r, r)
	case "wedgeEllipseCallout":
		rx, ry := w/2, h*0.4
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f L %.2f %.2f L %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z",
			rx, rx, ry, w*0.25, h*0.72, w*0.15, h, w*0.36, h*0.78, rx, ry, rx)
	case "line", "straightConnector1":
		return fmt.Sprintf("M 0 0 L %s", f(w, h))
	case "bentConnector2":
		return fmt.Sprintf("M 0 0 L %s L %s", f(w, 0), f(w, h))
	case "bentConnector3", "bentConnector4", "bentConnector5":
		midX := w * clamp01(adj("adj1", 50000.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %s L %s L %s", f(midX, 0), f(midX, h), f(w, h))
	case "rightArrowCallout":
		headW := math.Min(w*0.5, m*clamp01(adj("adj2", 25000.0)/100000.0))
		headH := h * clamp01(adj("adj3", 25000.0)/100000.0)
		shaftH := h * clamp01(adj("adj1", 25000.0)/100000.0)
		boxW := math.Min(w-headW, w*clamp01(adj("adj4", 65000.0)/100000.0))
		yST, ySB := (h-shaftH)/2, (h+shaftH)/2
		yHT, yHB := (h-headH)/2, (h+headH)/2
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s L %s L %s L %s L %s L %s L %s Z",
			f(boxW, 0), f(boxW, yST), f(w-headW, yST), f(w-headW, yHT), f(w, h/2), f(w-headW, yHB), f(w-headW, ySB), f(boxW, ySB), f(boxW, h), f(0, h))
	case "leftArrowCallout":
		headW := math.Min(w*0.5, m*clamp01(adj("adj2", 25000.0)/100000.0))
		headH := h * clamp01(adj("adj3", 25000.0)/100000.0)
		shaftH := h * clamp01(adj("adj1", 25000.0)/100000.0)
		boxStart := math.Max(headW, w*(1.0-clamp01(adj("adj4", 65000.0)/100000.0)))
		yST, ySB := (h-shaftH)/2, (h+shaftH)/2
		yHT, yHB := (h-headH)/2, (h+headH)/2
		return fmt.Sprintf("M %s L %s L %s L %s L %s L %s L %s L %s L %s L %s L %s Z",
			f(0, h/2), f(headW, yHT), f(headW, yST), f(boxStart, yST), f(boxStart, 0), f(w, 0), f(w, h), f(boxStart, h), f(boxStart, ySB), f(headW, ySB), f(headW, yHB))
	case "upArrowCallout":
		headH := math.Min(h*0.5, m*clamp01(adj("adj2", 25000.0)/100000.0))
		headW := w * clamp01(adj("adj3", 25000.0)/100000.0)
		shaftW := w * clamp01(adj("adj1", 25000.0)/100000.0)
		boxTop := math.Max(headH, h*(1.0-clamp01(adj("adj4", 65000.0)/100000.0)))
		xSL, xSR := (w-shaftW)/2, (w+shaftW)/2
		xHL, xHR := (w-headW)/2, (w+headW)/2
		return fmt.Sprintf("M %s L %s L %s L %s L %s L %s L %s L %s L %s L %s L %s Z",
			f(w/2, 0), f(xHR, headH), f(xSR, headH), f(xSR, boxTop), f(w, boxTop), f(w, h), f(0, h), f(0, boxTop), f(xSL, boxTop), f(xSL, headH), f(xHL, headH))
	case "downArrowCallout":
		headH := math.Min(h*0.5, m*clamp01(adj("adj2", 25000.0)/100000.0))
		headW := w * clamp01(adj("adj3", 25000.0)/100000.0)
		shaftW := w * clamp01(adj("adj1", 25000.0)/100000.0)
		boxBot := math.Min(h-headH, h*clamp01(adj("adj4", 65000.0)/100000.0))
		xSL, xSR := (w-shaftW)/2, (w+shaftW)/2
		xHL, xHR := (w-headW)/2, (w+headW)/2
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s L %s L %s L %s L %s L %s L %s Z",
			f(w, 0), f(w, boxBot), f(xSR, boxBot), f(xSR, h-headH), f(xHR, h-headH), f(w/2, h), f(xHL, h-headH), f(xSL, h-headH), f(xSL, boxBot), f(0, boxBot))
	case "curvedConnector2", "curvedConnector3", "curvedConnector4", "curvedConnector5":
		return fmt.Sprintf("M 0 0 C %.2f 0 %.2f %.2f %.2f %.2f", w*0.5, w*0.5, h, w, h)
	case "bracePair":
		return fmt.Sprintf("M %.2f 0 Q 0 0 0 %.2f L 0 %.2f Q 0 %.2f %.2f %.2f M %.2f 0 Q %.2f 0 %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f",
			w*0.15, h*0.12, h*0.88, h, w*0.15, h, w*0.85, w, w, h*0.12, w, h*0.88, w, h, w*0.85, h)
	case "bracketPair":
		return fmt.Sprintf("M %.2f 0 L 0 0 L 0 %.2f L %.2f %.2f M %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f",
			w*0.15, h, w*0.15, h, w*0.85, w, w, h, w*0.85, h)
	case "flowChartDecision":
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(w/2, 0), f(w, h/2), f(w/2, h), f(0, h/2))
	case "flowChartTerminator":
		r := math.Min(w, h) * 0.45
		return fmt.Sprintf("M %.2f 0 L %.2f 0 A %.2f %.2f 0 0 1 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 1 %.2f 0 Z",
			r, w-r, r, h/2, w-r, h, r, h, r, h/2, r)
	case "flowChartDocument":
		return fmt.Sprintf("M 0 0 L %.2f 0 L %.2f %.2f Q %.2f %.2f %.2f %.2f T 0 %.2f Z",
			w, w, h*0.85, w*0.75, h*0.7, w*0.5, h*0.88, h*0.88)
	case "flowChartPreparation":
		dx := math.Min(w*0.2, h*0.4)
		return fmt.Sprintf("M %s L %s L %s L %s L %s L %s Z", f(dx, 0), f(w-dx, 0), f(w, h/2), f(w-dx, h), f(dx, h), f(0, h/2))
	case "flowChartInputOutput":
		dx := w * 0.2
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(dx, 0), f(w, 0), f(w-dx, h), f(0, h))
	case "flowChartProcess":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z", f(w, 0), f(w, h), f(0, h))
	case "star16":
		return starPolyPath(16, w, h, 0.35)
	case "star24":
		return starPolyPath(24, w, h, 0.38)
	case "star32":
		return starPolyPath(32, w, h, 0.4)
	case "noSmoking":
		return regularPolyPath(24, w, h, 0)
	case "plaque":
		c := m * 0.16
		return fmt.Sprintf("M %.2f 0 L %.2f 0 A %.2f %.2f 0 0 0 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 0 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 0 0 %.2f L 0 %.2f A %.2f %.2f 0 0 0 %.2f 0 Z",
			c, w-c, c, c, w, c, w, h-c, c, c, w-c, h, c, h, c, c, h-c, c, c, c, c)
	case "bevel":
		b := m * 0.125
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M %s L %s L %s L %s Z",
			f(w, 0), f(w, h), f(0, h), f(b, b), f(w-b, b), f(w-b, h-b), f(b, h-b))
	case "foldedCorner":
		fSz := m * 0.16
		return fmt.Sprintf("M 0 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			w, w, h-fSz, w-fSz, h, h)
	case "can":
		ry := h * 0.12
		return fmt.Sprintf("M 0 %.2f A %.2f %.2f 0 0 1 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 1 0 %.2f Z",
			ry, w/2, ry, w, ry, w, h-ry, w/2, ry, h-ry)
	case "cube":
		d := m * 0.25
		return fmt.Sprintf("M 0 %.2f L %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			d, d, w, w, h-d, w-d, h, h)
	case "sun":
		return starPolyPath(8, w, h, 0.72)
	case "moon":
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 1 %.2f 0 Z",
			w*0.65, w*0.5, h*0.5, w*0.65, h, w*0.35, h*0.5, w*0.65)
	case "arc":
		st := adj("adj1", 16200000.0) / 60000.0
		en := adj("adj2", 0.0) / 60000.0
		rx, ry := w/2, h/2
		cx, cy := w/2, h/2
		a0 := st * math.Pi / 180.0
		a1 := en * math.Pi / 180.0
		sweep := a1 - a0
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
		if sweep > 2*math.Pi {
			sweep = math.Mod(sweep, 2*math.Pi)
		}
		large := 0
		if sweep > math.Pi {
			large = 1
		}
		x0, y0 := cx+rx*math.Cos(a0), cy+ry*math.Sin(a0)
		x1, y1 := cx+rx*math.Cos(a0+sweep), cy+ry*math.Sin(a0+sweep)
		return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 %d 1 %.2f %.2f", x0, y0, rx, ry, large, x1, y1)
	case "lightningBolt":
		return fmt.Sprintf("M %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			w*0.42, w*0.78, w*0.5, h*0.42, w*0.85, h*0.42, w*0.2, h, h*0.56)
	case "wave", "doubleWave":
		return fmt.Sprintf("M 0 %.2f Q %.2f 0 %.2f %.2f T %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f T 0 %.2f Z",
			h*0.18, w*0.25, w*0.5, h*0.18, w, h*0.18, w, h*0.82, w*0.75, h, w*0.5, h*0.82, h*0.82)
	case "irregularSeal1":
		return starPolyPath(10, w, h, 0.6)
	case "irregularSeal2":
		return starPolyPath(14, w, h, 0.58)
	case "quadArrow":
		ah := m * 0.2
		return fmt.Sprintf("M %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f L %.2f %.2f Z",
			w/2, w/2+ah, ah, w/2+ah*0.5, ah, w-ah, h/2-ah*0.5, w-ah, h/2-ah, w, h/2, w-ah, h/2+ah, w-ah, h/2+ah*0.5, w/2+ah*0.5, h-ah, h/2, ah, h/2-ah)
	case "leftRightUpArrow":
		return fmt.Sprintf("M %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %s L %.2f %.2f L 0 %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			w/2, w*0.65, h*0.25, w*0.56, h*0.25, w*0.56, h*0.6, f(w, h*0.75), w*0.75, h, h*0.75, w*0.25, h*0.55, w*0.44, h*0.6, w*0.44, h*0.25)
	case "leftBracket":
		return fmt.Sprintf("M %.2f 0 L 0 0 L 0 %.2f L %.2f %.2f", w*0.5, h, w*0.5, h)
	case "rightBracket":
		return fmt.Sprintf("M %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f", w*0.5, w, w, h, w*0.5, h)
	case "leftBrace":
		return fmt.Sprintf("M %.2f 0 Q 0 0 0 %.2f L 0 %.2f Q 0 %.2f %.2f %.2f", w, h*0.18, h*0.82, h, w, h)
	case "rightBrace":
		return fmt.Sprintf("M 0 0 Q %.2f 0 %.2f %.2f L %.2f %.2f Q %.2f %.2f 0 %.2f", w, w, h*0.18, w, h*0.82, w, h, h)
	case "flowChartConnector", "flowChartSummingJunction", "flowChartOr":
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z",
			w/2, w/2, h/2, w/2, h, w/2, h/2, w/2)
	case "flowChartPredefinedProcess", "flowChartInternalStorage", "flowChartDelay":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z", f(w, 0), f(w, h), f(0, h))
	default:
		// Any unrecognized preset still renders cleanly as its bounding rectangle.
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z", f(w, 0), f(w, h), f(0, h))
	}
}

func regularPolyPath(sides int, w, h, startAngle float64) string {
	cx, cy := w/2, h/2
	rx, ry := w/2, h/2
	var sb strings.Builder
	for i := 0; i < sides; i++ {
		ang := startAngle + 2*math.Pi*float64(i)/float64(sides)
		x := cx + rx*math.Cos(ang)
		y := cy + ry*math.Sin(ang)
		if i == 0 {
			sb.WriteString(fmt.Sprintf("M %.2f %.2f", x, y))
		} else {
			sb.WriteString(fmt.Sprintf(" L %.2f %.2f", x, y))
		}
	}
	sb.WriteString(" Z")
	return sb.String()
}

func roundedCornersRectPath(w, h, rtl, rtr, rbr, rbl float64) string {
	var buf [192]byte
	b := append(buf[:0], "M "...)
	b = appendFloat2(b, rtl)
	b = append(b, " 0 "...)
	if rtr > 0 {
		b = append(b, "L "...)
		b = appendFloat2(b, w-rtr)
		b = append(b, " 0 Q "...)
		b = appendFloat2(b, w)
		b = append(b, " 0 "...)
		b = appendPt(b, w, rtr)
		b = append(b, ' ')
	} else {
		b = append(b, "L "...)
		b = appendFloat2(b, w)
		b = append(b, " 0 "...)
	}
	if rbr > 0 {
		b = append(b, "L "...)
		b = appendPt(b, w, h-rbr)
		b = append(b, " Q "...)
		b = appendPt(b, w, h)
		b = append(b, ' ')
		b = appendPt(b, w-rbr, h)
		b = append(b, ' ')
	} else {
		b = append(b, "L "...)
		b = appendPt(b, w, h)
		b = append(b, ' ')
	}
	if rbl > 0 {
		b = append(b, "L "...)
		b = appendPt(b, rbl, h)
		b = append(b, " Q 0 "...)
		b = appendFloat2(b, h)
		b = append(b, " 0 "...)
		b = appendFloat2(b, h-rbl)
		b = append(b, ' ')
	} else {
		b = append(b, "L 0 "...)
		b = appendFloat2(b, h)
		b = append(b, ' ')
	}
	if rtl > 0 {
		b = append(b, "L 0 "...)
		b = appendFloat2(b, rtl)
		b = append(b, " Q 0 0 "...)
		b = appendFloat2(b, rtl)
		b = append(b, " 0 Z"...)
	} else {
		b = append(b, "L 0 0 Z"...)
	}
	return string(b)
}

func blockArcPath(w, h, stDeg, enDeg, thick float64) string {
	rx, ry := w/2, h/2
	irx, iry := math.Max(0, rx-thick), math.Max(0, ry-thick)
	a0 := stDeg * math.Pi / 180.0
	a1 := enDeg * math.Pi / 180.0
	sweep := a1 - a0
	for sweep <= 0 {
		sweep += 2 * math.Pi
	}
	if sweep >= 2*math.Pi-1e-4 {
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z M %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f Z",
			rx, rx, ry, rx, h, rx, ry, rx,
			rx, ry-iry, irx, iry, rx, ry+iry, irx, iry, rx, ry-iry)
	}
	cx, cy := rx, ry
	x0, y0 := cx+rx*math.Cos(a0), cy+ry*math.Sin(a0)
	x1, y1 := cx+rx*math.Cos(a0+sweep), cy+ry*math.Sin(a0+sweep)
	ix1, iy1 := cx+irx*math.Cos(a0+sweep), cy+iry*math.Sin(a0+sweep)
	ix0, iy0 := cx+irx*math.Cos(a0), cy+iry*math.Sin(a0)
	large := 0
	if sweep > math.Pi {
		large = 1
	}
	return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 %d 1 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 %d 0 %.2f %.2f Z",
		x0, y0, rx, ry, large, x1, y1, ix1, iy1, irx, iry, large, ix0, iy0)
}

func pieWedgePath(w, h, stDeg, enDeg float64, chordOnly bool) string {
	rx, ry := w/2, h/2
	cx, cy := rx, ry
	a0 := stDeg * math.Pi / 180.0
	a1 := enDeg * math.Pi / 180.0
	sweep := a1 - a0
	for sweep <= 0 {
		sweep += 2 * math.Pi
	}
	x0, y0 := cx+rx*math.Cos(a0), cy+ry*math.Sin(a0)
	x1, y1 := cx+rx*math.Cos(a0+sweep), cy+ry*math.Sin(a0+sweep)
	large := 0
	if sweep > math.Pi {
		large = 1
	}
	if chordOnly {
		return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 %d 1 %.2f %.2f Z", x0, y0, rx, ry, large, x1, y1)
	}
	return fmt.Sprintf("M %.2f %.2f L %.2f %.2f A %.2f %.2f 0 %d 1 %.2f %.2f Z", cx, cy, x0, y0, rx, ry, large, x1, y1)
}

func starPolyPath(points int, w, h, innerRatio float64) string {
	cx, cy := w/2, h/2
	rx, ry := w/2, h/2
	total := points * 2
	b := make([]byte, 0, total*16+2)
	for i := 0; i < total; i++ {
		rScale := 1.0
		if i%2 == 1 {
			rScale = innerRatio
		}
		ang := -math.Pi/2 + math.Pi*float64(i)/float64(points)
		x := cx + rx*rScale*math.Cos(ang)
		y := cy + ry*rScale*math.Sin(ang)
		if i == 0 {
			b = append(b, "M "...)
		} else {
			b = append(b, " L "...)
		}
		b = appendPt(b, x, y)
	}
	b = append(b, " Z"...)
	return string(b)
}
