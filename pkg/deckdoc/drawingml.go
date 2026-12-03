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
	return normalizeSymbolText(charStr, fontName, true)
}

func normalizeSymbolText(s, fontName string, bulletFallback bool) string {
	if s == "" {
		return ""
	}
	lowFont := strings.ToLower(strings.TrimSpace(fontName))
	isW3 := strings.Contains(lowFont, "wingdings 3")
	isW2 := !isW3 && strings.Contains(lowFont, "wingdings 2")
	isW1 := !isW2 && !isW3 && strings.Contains(lowFont, "wingdings")
	isWeb := strings.Contains(lowFont, "webdings")
	isSort := strings.Contains(lowFont, "monotype sorts") || strings.Contains(lowFont, "zapf")
	isSym := strings.Contains(lowFont, "symbol")
	isAnySym := isW1 || isW2 || isW3 || isWeb || isSort || isSym

	var sb strings.Builder
	for _, r := range s {
		mapped := r
		switch {
		case r >= 0xF000 && r <= 0xF0FF:
			code := byte(r & 0x00FF)
			if isW3 {
				if m, ok := mapWingdings3Code(code); ok {
					mapped = m
					break
				}
			} else if isW2 {
				if m, ok := mapWingdings2Code(code); ok {
					mapped = m
					break
				}
			} else if isWeb {
				if m, ok := mapWebdingsCode(code); ok {
					mapped = m
					break
				}
			} else if isSort {
				if m, ok := mapMonotypeSortsCode(code); ok {
					mapped = m
					break
				}
			} else if isSym {
				if m, ok := mapAdobeSymbolCode(code); ok {
					mapped = m
					break
				}
			}
			if m, ok := mapWingdings1OrGenericCode(code); ok {
				mapped = m
			} else if m, ok := mapAdobeSymbolCode(code); ok && !isW1 {
				mapped = m
			} else if bulletFallback {
				mapped = '•'
			}
		case isAnySym && r >= 0x20 && r <= 0xFF:
			code := byte(r)
			switch {
			case isW3:
				if m, ok := mapWingdings3Code(code); ok {
					mapped = m
				}
			case isW2:
				if m, ok := mapWingdings2Code(code); ok {
					mapped = m
				}
			case isWeb:
				if m, ok := mapWebdingsCode(code); ok {
					mapped = m
				} else if m, ok := mapWingdings1OrGenericCode(code); ok {
					mapped = m
				}
			case isSort:
				if m, ok := mapMonotypeSortsCode(code); ok {
					mapped = m
				}
			case isW1:
				if m, ok := mapWingdings1OrGenericCode(code); ok {
					mapped = m
				} else {
					mapped = mapWingdingsASCII(r)
				}
			case isSym:
				if m, ok := mapAdobeSymbolCode(code); ok {
					mapped = m
				} else {
					mapped = mapSymbolASCII(r)
				}
			}
		}
		sb.WriteRune(mapped)
	}
	return sb.String()
}

func mapWingdings1OrGenericCode(code byte) (rune, bool) {
	switch code {
	case 0x2B:
		return '+', true
	case 0x2D:
		return '–', true
	case 0x4A:
		return '☺', true
	case 0x4B:
		return '😐', true
	case 0x4C:
		return '☹', true
	case 0x6C, 0x77, 0x78:
		return '●', true
	case 0x6D:
		return '❍', true
	case 0x6E, 0x71, 0xA7:
		return '▪', true
	case 0x6F, 0xA1:
		return '○', true
	case 0x70:
		return '□', true
	case 0x72:
		return '❐', true
	case 0x73, 0x74:
		return '◊', true
	case 0x75, 0x76:
		return '❖', true
	case 0x9F, 0xB7:
		return '•', true
	case 0xA8:
		return '◼', true
	case 0xAA, 0xAB, 0xAC:
		return '★', true
	case 0xD8, 0xE0, 0xE8, 0xF0, 0xFE:
		return '➢', true
	case 0xDF:
		return '←', true
	case 0xE1:
		return '↑', true
	case 0xE2:
		return '↓', true
	case 0xFB:
		return '✕', true
	case 0xFC:
		return '✓', true
	case 0xFD:
		return '☒', true
	default:
		return 0, false
	}
}

func mapWingdings2Code(code byte) (rune, bool) {
	switch code {
	case 0x50:
		return '✓', true
	case 0x51:
		return '✔', true
	case 0x52:
		return '✕', true
	case 0x97, 0x99:
		return '•', true
	case 0x98, 0x9B:
		return '●', true
	case 0x9A:
		return '○', true
	case 0xA2, 0xA6:
		return '▪', true
	case 0xA3, 0xA7:
		return '□', true
	case 0xCB, 0xCF, 0xD2:
		return '★', true
	default:
		return 0, false
	}
}

func mapWingdings3Code(code byte) (rune, bool) {
	switch code {
	case 0x21, 0x22, 0x3C, 0x66:
		return '←', true
	case 0x23, 0x24, 0x3E, 0x67, 0x70, 0x8F:
		return '→', true
	case 0x25, 0x26, 0x68:
		return '↑', true
	case 0x27, 0x28, 0x69:
		return '↓', true
	case 0x71:
		return '▸', true
	case 0x72:
		return '▾', true
	case 0x73:
		return '▴', true
	case 0x74:
		return '◂', true
	default:
		return 0, false
	}
}

func mapWebdingsCode(code byte) (rune, bool) {
	switch code {
	case 0x33:
		return '◀', true
	case 0x34:
		return '▶', true
	case 0x35:
		return '▲', true
	case 0x36:
		return '▼', true
	case 0x3D:
		return '•', true
	case 0x61:
		return '✓', true
	case 0x67:
		return '■', true
	case 0x6E:
		return '●', true
	case 0x72:
		return '✕', true
	case 0x99:
		return '★', true
	default:
		return 0, false
	}
}

func mapMonotypeSortsCode(code byte) (rune, bool) {
	switch code {
	case 0x33, 0x34:
		return '✓', true
	case 0x37, 0x38:
		return '✕', true
	case 0x48, 0x49, 0x4A:
		return '★', true
	case 0x6C, 0x6D:
		return '●', true
	case 0x6E, 0x6F, 0x70:
		return '▪', true
	case 0x76:
		return '❖', true
	case 0xD8, 0xDC, 0xE0:
		return '➢', true
	default:
		return 0, false
	}
}

var adobeSymbolTable = map[byte]rune{
	0x22: '∀', 0x24: '∃', 0x27: '∋', 0x2A: '∗', 0x2D: '−',
	0x40: '≅', 0x41: 'Α', 0x42: 'Β', 0x43: 'Χ', 0x44: 'Δ', 0x45: 'Ε', 0x46: 'Φ',
	0x47: 'Γ', 0x48: 'Η', 0x49: 'Ι', 0x4A: 'ϑ', 0x4B: 'Κ', 0x4C: 'Λ', 0x4D: 'Μ',
	0x4E: 'Ν', 0x4F: 'Ο', 0x50: 'Π', 0x51: 'Θ', 0x52: 'Ρ', 0x53: 'Σ', 0x54: 'Τ',
	0x55: 'Υ', 0x56: 'ς', 0x57: 'Ω', 0x58: 'Ξ', 0x59: 'Ψ', 0x5A: 'Ζ',
	0x5C: '∴', 0x5E: '⊥', 0x60: '‾',
	0x61: 'α', 0x62: 'β', 0x63: 'χ', 0x64: 'δ', 0x65: 'ε', 0x66: 'φ', 0x67: 'γ',
	0x68: 'η', 0x69: 'ι', 0x6A: 'ϕ', 0x6B: 'κ', 0x6C: 'λ', 0x6D: 'μ', 0x6E: 'ν',
	0x6F: 'ο', 0x70: 'π', 0x71: 'θ', 0x72: 'ρ', 0x73: 'σ', 0x74: 'τ', 0x75: 'υ',
	0x76: 'ϖ', 0x77: 'ω', 0x78: 'ξ', 0x79: 'ψ', 0x7A: 'ζ', 0x7E: '∼',
	0xA0: '€', 0xA1: 'ϒ', 0xA2: '′', 0xA3: '≤', 0xA4: '⁄', 0xA5: '∞', 0xA6: 'ƒ',
	0xA7: '♣', 0xA8: '♦', 0xA9: '♥', 0xAA: '♠', 0xAB: '↔', 0xAC: '←', 0xAD: '↑',
	0xAE: '→', 0xAF: '↓', 0xB0: '°', 0xB1: '±', 0xB2: '″', 0xB3: '≥', 0xB4: '×',
	0xB5: '∝', 0xB6: '∂', 0xB7: '•', 0xB8: '÷', 0xB9: '≠', 0xBA: '≡', 0xBB: '≈',
	0xBC: '…', 0xBD: '│', 0xBE: '─', 0xBF: '↵',
	0xC0: 'ℵ', 0xC1: 'ℑ', 0xC2: 'ℜ', 0xC3: '℘', 0xC4: '⊗', 0xC5: '⊕', 0xC6: '∅',
	0xC7: '∩', 0xC8: '∪', 0xC9: '⊃', 0xCA: '⊇', 0xCB: '⊄', 0xCC: '⊂', 0xCD: '⊆',
	0xCE: '∈', 0xCF: '∉', 0xD0: '∠', 0xD1: '∇', 0xD2: '®', 0xD3: '©', 0xD4: '™',
	0xD5: '∏', 0xD6: '√', 0xD7: '⋅', 0xD8: '¬', 0xD9: '∧', 0xDA: '∨', 0xDB: '⇔',
	0xDC: '⇐', 0xDD: '⇑', 0xDE: '⇒', 0xDF: '⇓', 0xE0: '◊',
	0xE1: '⟨', 0xE2: '®', 0xE3: '©', 0xE4: '™', 0xE5: '∑',
	0xF1: '⟩', 0xF2: '∫', 0xF3: '⌠', 0xF4: '│', 0xF5: '⌡',
}

func mapAdobeSymbolCode(code byte) (rune, bool) {
	r, ok := adobeSymbolTable[code]
	return r, ok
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

// aff2D represents an SVG/2D affine matrix: x' = a*x + c*y + tx, y' = b*x + d*y + ty.
type aff2D [6]float64

func affIdentity() aff2D { return aff2D{1, 0, 0, 1, 0, 0} }

func affTranslate(tx, ty float64) aff2D { return aff2D{1, 0, 0, 1, tx, ty} }

func affScale(sx, sy float64) aff2D { return aff2D{sx, 0, 0, sy, 0, 0} }

func affRotateDeg(deg float64) aff2D {
	rad := deg * math.Pi / 180.0
	c, s := math.Cos(rad), math.Sin(rad)
	return aff2D{c, s, -s, c, 0, 0}
}

func (m aff2D) mul(n aff2D) aff2D {
	return aff2D{
		m[0]*n[0] + m[2]*n[1],
		m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3],
		m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4],
		m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m aff2D) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

func xfrmAffine(x, y, w, h, rotDeg float64, flipH, flipV bool) aff2D {
	sx, sy := 1.0, 1.0
	if flipH {
		sx = -1.0
	}
	if flipV {
		sy = -1.0
	}
	return affTranslate(x+w/2, y+h/2).mul(affRotateDeg(rotDeg)).mul(affScale(sx, sy)).mul(affTranslate(-w/2, -h/2))
}

type pptxCamera3D struct {
	Prst string
	Lat  float64 // degrees
	Lon  float64
	Rev  float64
	Dist float64 // relative focal distance (11.0 for perspective presets)
}

var camera3DPresets = map[string][4]float64{
	"orthographicFront":                  {0, 0, 0, 0},
	"isometricLeftDown":                  {35, -45, 0, 0},
	"isometricRightUp":                   {-35, 45, 0, 0},
	"isometricTopUp":                     {-35, -45, 60, 0},
	"isometricTopDown":                   {35, 45, 60, 0},
	"isometricBottomUp":                  {-35, 45, -60, 0},
	"isometricBottomDown":                {35, -45, -60, 0},
	"isometricOffAxis1Left":              {18, -64, 0, 0},
	"isometricOffAxis1Right":             {18, 64, 0, 0},
	"isometricOffAxis1Top":               {-18, -32, 32, 0},
	"isometricOffAxis2Left":              {20, -25, 0, 0},
	"isometricOffAxis2Right":             {20, 25, 0, 0},
	"isometricOffAxis2Top":               {-20, -60, 48, 0},
	"isometricOffAxis3Left":              {25, -45, 0, 0},
	"isometricOffAxis3Right":             {25, 45, 0, 0},
	"isometricOffAxis3Bottom":            {25, 45, -35, 0},
	"isometricOffAxis4Left":              {40, -25, 0, 0},
	"isometricOffAxis4Right":             {40, 25, 0, 0},
	"isometricOffAxis4Bottom":            {40, -45, -35, 0},
	"legacyObliqueTopLeft":               {0, 0, 0, 0},
	"perspectiveFront":                   {0, 0, 0, 11},
	"perspectiveLeft":                    {0, -20, 0, 11},
	"perspectiveRight":                   {0, 20, 0, 11},
	"perspectiveAbove":                   {20, 0, 0, 11},
	"perspectiveBelow":                   {-20, 0, 0, 11},
	"perspectiveContrastingLeftFacing":   {12, -45, 0, 11},
	"perspectiveContrastingRightFacing":  {12, 45, 0, 11},
	"perspectiveHeroicLeftFacing":        {-15, -45, 0, 11},
	"perspectiveHeroicRightFacing":       {-15, 45, 0, 11},
	"perspectiveHeroicExtremeLeftFacing": {-25, -55, 0, 11},
	"perspectiveHeroicExtremeRightFacing":{-25, 55, 0, 11},
	"perspectiveRelaxed":                 {35, 0, 0, 11},
	"perspectiveRelaxedModerately":       {20, 0, 0, 11},
}

func cameraAffine(cam *pptxCamera3D, w, h float64) (aff2D, bool) {
	if cam == nil || w <= 0 || h <= 0 {
		return affIdentity(), false
	}
	normMod := func(d float64) float64 {
		m := math.Mod(d, 360)
		if m < 0 {
			m += 360
		}
		return m
	}
	if normMod(cam.Lat) < 1e-4 && normMod(cam.Lon) < 1e-4 && normMod(cam.Rev) < 1e-4 {
		return affIdentity(), false
	}
	lat := cam.Lat * math.Pi / 180.0
	lon := cam.Lon * math.Pi / 180.0
	rev := cam.Rev * math.Pi / 180.0
	// Project 4 corners (±w/2, ±h/2, 0) via Rz(-rev) * Rx(lat) * Ry(lon)
	cLat, sLat := math.Cos(lat), math.Sin(lat)
	cLon, sLon := math.Cos(lon), math.Sin(lon)
	cRev, sRev := math.Cos(-rev), math.Sin(-rev)

	hw, hh := w/2.0, h/2.0
	d := cam.Dist * math.Max(w, h)
	var px, py [4]float64
	sx := [4]float64{-hw, hw, hw, -hw}
	sy := [4]float64{-hh, -hh, hh, hh}
	for i := 0; i < 4; i++ {
		// Ry(lon) on (x, 0, 0) -> (x*cLon, 0, -x*sLon)
		x1 := sx[i] * cLon
		y1 := sy[i]
		z1 := -sx[i] * sLon
		// Rx(lat)
		x2 := x1
		y2 := y1*cLat - z1*sLat
		z2 := y1*sLat + z1*cLat
		// Rz(-rev)
		x3 := x2*cRev - y2*sRev
		y3 := x2*sRev + y2*cRev
		if d > 0 && d-z2 > 1e-3 {
			persp := d / (d - z2)
			x3 *= persp
			y3 *= persp
		}
		px[i] = x3 + hw
		py[i] = y3 + hh
	}
	// Least-squares fit for the symmetric centered rectangle
	a := ((px[1] - px[0]) + (px[2] - px[3])) / (2 * w)
	b := ((py[1] - py[0]) + (py[2] - py[3])) / (2 * w)
	c := ((px[3] - px[0]) + (px[2] - px[1])) / (2 * h)
	dm := ((py[3] - py[0]) + (py[2] - py[1])) / (2 * h)
	cx := (px[0] + px[1] + px[2] + px[3]) / 4.0
	cy := (py[0] + py[1] + py[2] + py[3]) / 4.0
	tx := cx - a*hw - c*hh
	ty := cy - b*hw - dm*hh
	return aff2D{a, b, c, dm, tx, ty}, true
}

func composeGroupElement(el *Element, pX, pY, pW, pH, chX, chY, chW, chH, grpRot float64, grpFlipH, grpFlipV bool) {
	composeGroupElementWithCamera(el, pX, pY, pW, pH, chX, chY, chW, chH, grpRot, grpFlipH, grpFlipV, nil, nil)
}

func composeGroupElementWithCamera(el *Element, pX, pY, pW, pH, chX, chY, chW, chH, grpRot float64, grpFlipH, grpFlipV bool, grpCam *pptxCamera3D, elCam *pptxCamera3D) {
	if el == nil {
		return
	}
	sx, sy := 1.0, 1.0
	if chW > 0 && chH > 0 {
		sx = pW / chW
		sy = pH / chH
	}
	grpAff := xfrmAffine(pX, pY, pW, pH, grpRot, grpFlipH, grpFlipV)
	if cm, ok := cameraAffine(grpCam, pW, pH); ok {
		grpAff = grpAff.mul(cm)
	}
	gm := grpAff.mul(affScale(sx, sy)).mul(affTranslate(-chX, -chY))
	applyElementAffine(el, gm.mul(xfrmAffine(el.X, el.Y, el.Width, el.Height, el.RotationDeg, el.FlipH, el.FlipV)), elCam)
}

func applyShapeCamera3D(el *Element, cam *pptxCamera3D) {
	if el == nil || cam == nil {
		return
	}
	if _, ok := cameraAffine(cam, el.Width, el.Height); !ok {
		return
	}
	m := xfrmAffine(el.X, el.Y, el.Width, el.Height, el.RotationDeg, el.FlipH, el.FlipV)
	applyElementAffine(el, m, cam)
}

func applyElementAffine(el *Element, m aff2D, elCam *pptxCamera3D) {
	origW, origH := el.Width, el.Height
	hasCam := false
	if elCam != nil && origW > 0 && origH > 0 {
		if cm, ok := cameraAffine(elCam, origW, origH); ok {
			m = m.mul(cm)
			hasCam = true
		}
	}
	sx := math.Hypot(m[0], m[1])
	rot := math.Atan2(m[1], m[0])
	cosR, sinR := math.Cos(rot), math.Sin(rot)
	c2 := cosR*m[2] + sinR*m[3]
	d2 := -sinR*m[2] + cosR*m[3]
	shear := 0.0
	if math.Abs(d2) > 1e-9 {
		shear = c2 / d2
	}
	if !hasCam && math.Abs(shear) <= 1e-6 && sx > 1e-9 && math.Abs(d2) > 1e-9 {
		newW := origW * sx
		newH := origH * math.Abs(d2)
		cx, cy := m.apply(origW/2, origH/2)
		el.Width = newW
		el.Height = newH
		el.X = cx - newW/2
		el.Y = cy - newH/2
		el.RotationDeg = rot * 180.0 / math.Pi
		el.FlipH = false
		el.FlipV = d2 < 0
		if el.PresetGeom != "" && len(el.SVGSubPaths) == 0 && (math.Abs(sx-math.Abs(d2)) > 1e-4) {
			el.SVGPath = PresetGeomSVGPath(el.PresetGeom, el.Width, el.Height, nil)
			el.ViewBoxW = math.Max(1, el.Width)
			el.ViewBoxH = math.Max(1, el.Height)
		}
		return
	}
	// Sheared or 3D-camera shape: bake the affine transform directly into SVGPath/SVGSubPaths
	if el.SVGPath == "" && len(el.SVGSubPaths) == 0 {
		cx, cy := m.apply(origW/2, origH/2)
		el.Width = math.Max(1, origW*sx)
		el.Height = math.Max(1, origH*math.Abs(d2))
		el.X = cx - el.Width/2
		el.Y = cy - el.Height/2
		el.RotationDeg = rot * 180.0 / math.Pi
		el.FlipH = false
		el.FlipV = d2 < 0
		return
	}
	vbW, vbH := el.ViewBoxW, el.ViewBoxH
	if vbW <= 0 {
		vbW = math.Max(1, origW)
	}
	if vbH <= 0 {
		vbH = math.Max(1, origH)
	}
	pathM := m.mul(affScale(origW/vbW, origH/vbH))
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	updateBounds := func(pts [][2]float64) {
		for _, pt := range pts {
			if pt[0] < minX {
				minX = pt[0]
			}
			if pt[1] < minY {
				minY = pt[1]
			}
			if pt[0] > maxX {
				maxX = pt[0]
			}
			if pt[1] > maxY {
				maxY = pt[1]
			}
		}
	}
	var allPts [][2]float64
	if el.SVGPath != "" {
		_, pts := transformSVGPathPoints(el.SVGPath, pathM)
		allPts = append(allPts, pts...)
	}
	for i := range el.SVGSubPaths {
		_, pts := transformSVGPathPoints(el.SVGSubPaths[i].Path, pathM)
		allPts = append(allPts, pts...)
	}
	if len(allPts) == 0 {
		return
	}
	updateBounds(allPts)
	if math.IsInf(minX, 0) {
		return
	}
	normM := affTranslate(-minX, -minY).mul(pathM)
	if el.SVGPath != "" {
		el.SVGPath, _ = transformSVGPathPoints(el.SVGPath, normM)
	}
	for i := range el.SVGSubPaths {
		el.SVGSubPaths[i].Path, _ = transformSVGPathPoints(el.SVGSubPaths[i].Path, normM)
	}
	el.X = minX
	el.Y = minY
	el.Width = math.Max(1, maxX-minX)
	el.Height = math.Max(1, maxY-minY)
	el.ViewBoxW = el.Width
	el.ViewBoxH = el.Height
	el.RotationDeg = 0
	el.FlipH = false
	el.FlipV = false
}

func transformSVGPathPoints(d string, m aff2D) (string, [][2]float64) {
	tokens := tokenizeSVGPath(d)
	var out []byte
	var pts [][2]float64
	var cmd byte
	curX, curY := 0.0, 0.0
	startX, startY := 0.0, 0.0

	isNum := func(idx int) bool {
		if idx >= len(tokens) {
			return false
		}
		ch := tokens[idx][0]
		return (ch >= '0' && ch <= '9') || ch == '-' || ch == '+' || ch == '.'
	}
	readFloat := func(idx *int) (float64, bool) {
		if !isNum(*idx) {
			return 0, false
		}
		v, err := strconv.ParseFloat(tokens[*idx], 64)
		*idx++
		return v, err == nil
	}
	emitCmd := func(c byte) {
		if len(out) > 0 {
			out = append(out, ' ')
		}
		out = append(out, c)
	}
	emitTransformed := func(x, y float64) {
		tx, ty := m.apply(x, y)
		pts = append(pts, [2]float64{tx, ty})
		out = append(out, ' ')
		out = appendPt(out, tx, ty)
	}

	i := 0
	for i < len(tokens) {
		if !isNum(i) {
			cmd = tokens[i][0]
			i++
			if cmd == 'Z' || cmd == 'z' {
				emitCmd('Z')
				curX, curY = startX, startY
			}
			continue
		}
		switch cmd {
		case 'M', 'm', 'L', 'l':
			first := true
			for isNum(i) {
				x, ok1 := readFloat(&i)
				y, ok2 := readFloat(&i)
				if !ok1 || !ok2 {
					break
				}
				if cmd == 'm' || cmd == 'l' {
					x += curX
					y += curY
				}
				if (cmd == 'M' || cmd == 'm') && first {
					emitCmd('M')
					startX, startY = x, y
				} else {
					emitCmd('L')
				}
				first = false
				curX, curY = x, y
				emitTransformed(x, y)
			}
		case 'H', 'h':
			for isNum(i) {
				x, ok := readFloat(&i)
				if !ok {
					break
				}
				if cmd == 'h' {
					x += curX
				}
				curX = x
				emitCmd('L')
				emitTransformed(curX, curY)
			}
		case 'V', 'v':
			for isNum(i) {
				y, ok := readFloat(&i)
				if !ok {
					break
				}
				if cmd == 'v' {
					y += curY
				}
				curY = y
				emitCmd('L')
				emitTransformed(curX, curY)
			}
		case 'C', 'c':
			for isNum(i) {
				x1, o1 := readFloat(&i)
				y1, o2 := readFloat(&i)
				x2, o3 := readFloat(&i)
				y2, o4 := readFloat(&i)
				x, o5 := readFloat(&i)
				y, o6 := readFloat(&i)
				if !(o1 && o2 && o3 && o4 && o5 && o6) {
					break
				}
				if cmd == 'c' {
					x1 += curX
					y1 += curY
					x2 += curX
					y2 += curY
					x += curX
					y += curY
				}
				emitCmd('C')
				emitTransformed(x1, y1)
				emitTransformed(x2, y2)
				emitTransformed(x, y)
				curX, curY = x, y
			}
		case 'Q', 'q':
			for isNum(i) {
				x1, o1 := readFloat(&i)
				y1, o2 := readFloat(&i)
				x, o3 := readFloat(&i)
				y, o4 := readFloat(&i)
				if !(o1 && o2 && o3 && o4) {
					break
				}
				if cmd == 'q' {
					x1 += curX
					y1 += curY
					x += curX
					y += curY
				}
				emitCmd('Q')
				emitTransformed(x1, y1)
				emitTransformed(x, y)
				curX, curY = x, y
			}
		case 'A', 'a':
			for isNum(i) {
				rx, o1 := readFloat(&i)
				ry, o2 := readFloat(&i)
				xRot, o3 := readFloat(&i)
				largeArc, o4 := readFloat(&i)
				sweep, o5 := readFloat(&i)
				x, o6 := readFloat(&i)
				y, o7 := readFloat(&i)
				if !(o1 && o2 && o3 && o4 && o5 && o6 && o7) {
					break
				}
				if cmd == 'a' {
					x += curX
					y += curY
				}
				cubics := arcToCubicBeziers(curX, curY, rx, ry, xRot, largeArc != 0, sweep != 0, x, y)
				if len(cubics) == 0 {
					emitCmd('L')
					emitTransformed(x, y)
				} else {
					for _, cb := range cubics {
						emitCmd('C')
						emitTransformed(cb[0], cb[1])
						emitTransformed(cb[2], cb[3])
						emitTransformed(cb[4], cb[5])
					}
				}
				curX, curY = x, y
			}
		default:
			i++
		}
	}
	return string(out), pts
}

func tokenizeSVGPath(d string) []string {
	var out []string
	n := len(d)
	i := 0
	for i < n {
		c := d[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ',' {
			i++
			continue
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			out = append(out, d[i:i+1])
			i++
			continue
		}
		start := i
		if c == '-' || c == '+' {
			i++
		}
		seenDot := false
		for i < n {
			ch := d[i]
			if ch >= '0' && ch <= '9' {
				i++
			} else if ch == '.' && !seenDot {
				seenDot = true
				i++
			} else if (ch == 'e' || ch == 'E') && i > start {
				i++
				if i < n && (d[i] == '+' || d[i] == '-') {
					i++
				}
			} else {
				break
			}
		}
		if i > start {
			out = append(out, d[start:i])
		} else {
			i++
		}
	}
	return out
}

func arcToCubicBeziers(x1, y1, rx, ry, angleDeg float64, largeArc, sweep bool, x2, y2 float64) [][6]float64 {
	if math.Abs(x1-x2) < 1e-6 && math.Abs(y1-y2) < 1e-6 {
		return nil
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx < 1e-6 || ry < 1e-6 {
		return nil
	}
	phi := angleDeg * math.Pi / 180.0
	cosP, sinP := math.Cos(phi), math.Sin(phi)
	dx2, dy2 := (x1-x2)/2.0, (y1-y2)/2.0
	x1p := cosP*dx2 + sinP*dy2
	y1p := -sinP*dx2 + cosP*dy2

	rx2, ry2 := rx*rx, ry*ry
	x1p2, y1p2 := x1p*x1p, y1p*y1p
	lam := x1p2/rx2 + y1p2/ry2
	if lam > 1.0 {
		s := math.Sqrt(lam)
		rx *= s
		ry *= s
		rx2, ry2 = rx*rx, ry*ry
	}
	num := math.Max(0, rx2*ry2-rx2*y1p2-ry2*x1p2)
	den := rx2*y1p2 + ry2*x1p2
	coef := 0.0
	if den > 1e-12 {
		coef = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx
	cx := cosP*cxp - sinP*cyp + (x1+x2)/2.0
	cy := sinP*cxp + cosP*cyp + (y1+y2)/2.0

	vecAng := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		lenP := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if lenP < 1e-12 {
			return 0
		}
		c := clampRange(dot/lenP, -1, 1)
		ang := math.Acos(c)
		if ux*vy-uy*vx < 0 {
			ang = -ang
		}
		return ang
	}
	theta1 := vecAng(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dTheta := vecAng((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dTheta > 0 {
		dTheta -= 2 * math.Pi
	} else if sweep && dTheta < 0 {
		dTheta += 2 * math.Pi
	}

	segs := int(math.Ceil(math.Abs(dTheta) / (math.Pi / 2.0)))
	if segs < 1 {
		segs = 1
	}
	step := dTheta / float64(segs)
	alpha := (4.0 / 3.0) * math.Tan(step/4.0)
	out := make([][6]float64, 0, segs)
	mapPt := func(ux, uy float64) (float64, float64) {
		px, py := rx*ux, ry*uy
		return cosP*px - sinP*py + cx, sinP*px + cosP*py + cy
	}
	for s := 0; s < segs; s++ {
		t1 := theta1 + float64(s)*step
		t2 := t1 + step
		c1, s1 := math.Cos(t1), math.Sin(t1)
		c2, s2 := math.Cos(t2), math.Sin(t2)
		cx1, cy1 := mapPt(c1-alpha*s1, s1+alpha*c1)
		cx2, cy2 := mapPt(c2+alpha*s2, s2-alpha*c2)
		ex, ey := mapPt(c2, s2)
		out = append(out, [6]float64{cx1, cy1, cx2, cy2, ex, ey})
	}
	return out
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
		r := clamp01(adj("adj", 100000.0)/200000.0) * math.Min(w, h)
		rx, ry := w/2, h/2
		if r <= 0 {
			return fmt.Sprintf("M %s A %.2f %.2f 0 1 1 %s A %.2f %.2f 0 1 1 %s Z", f(rx, 0), rx, ry, f(rx, h), rx, ry, f(rx, 0))
		}
		return fmt.Sprintf("M %.2f 0 L %.2f 0 L %.2f %.2f A %.2f %.2f 0 1 1 %.2f 0 Z",
			w/2, w, w, math.Min(h, r), rx, ry, w/2)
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
		dy := h * clampRange(adj("adj1", 23520.0), 0, 100000.0) / 200000.0
		dx := w * 0.1325
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z", dx, h/2-dy, w-dx, h/2+dy, dx)
	case "mathMultiply":
		th := m * clampRange(adj("adj1", 23520.0), 0, 51965.0) / 100000.0
		dx := w * 0.1325
		dy := h * 0.1325
		d := th * 0.7071
		return fmt.Sprintf("M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			dx, dy+d, dx+d, dy, w/2, h/2-d, w-dx-d, dy, w-dx, dy+d, w/2+d, h/2,
			w-dx, h-dy-d, w-dx-d, h-dy, w/2, h/2+d, dx+d, h-dy, dx, h-dy-d, w/2-d, h/2)
	case "mathDivide":
		a0 := clampRange(adj("adj1", 23520.0), 1000.0, 36745.0)
		a2 := clampRange(adj("adj3", 11760.0), 1000.0, 20000.0)
		dy := h * a0 / 200000.0
		cr := h * a2 / 100000.0
		dx := w * 0.1325
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z",
			dx, h/2-dy, w-dx, h/2+dy, dx,
			w/2+cr, h*0.24, cr, cr, w/2-cr, h*0.24, cr, cr, w/2+cr, h*0.24,
			w/2+cr, h*0.76, cr, cr, w/2-cr, h*0.76, cr, cr, w/2+cr, h*0.76)
	case "mathEqual":
		a0 := clampRange(adj("adj1", 23520.0), 0, 36745.0)
		g := clampRange(adj("adj2", 11760.0), 0, 100000.0-2*a0)
		dy1, dy2 := h*a0/100000.0, h*g/200000.0
		dx := w * 0.1325
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f H %.2f V %.2f H %.2f Z",
			dx, h/2-dy2-dy1, w-dx, h/2-dy2, dx,
			dx, h/2+dy2, w-dx, h/2+dy2+dy1, dx)
	case "mathNotEqual":
		a0 := clampRange(adj("adj1", 23520.0), 0, 50000.0)
		g := clampRange(adj("adj3", 11760.0), 0, 100000.0-2*a0)
		dy1, dy2 := h*a0/100000.0, h*g/200000.0
		dx := w * 0.1325
		sw := w * 0.08
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			dx, h/2-dy2-dy1, w-dx, h/2-dy2, dx,
			dx, h/2+dy2, w-dx, h/2+dy2+dy1, dx,
			w*0.62, h*0.14, w*0.62+sw, h*0.14, w*0.38+sw, h*0.86, w*0.38, h*0.86)
	case "smileyFace":
		return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z M %.2f %.2f C %.2f %.2f %.2f %.2f %.2f %.2f",
			w, h/2, w/2, h/2, 0.0, h/2, w/2, h/2, w, h/2,
			w*0.28, h*0.62, w*0.38, h*0.78, w*0.62, h*0.78, w*0.72, h*0.62)
	case "gear6":
		return gearPolyPath(6, w, h, adj("adj1", 15000.0), adj("adj2", 3526.0))
	case "leftRightArrowCallout", "upDownArrowCallout":
		vertical := prst == "upDownArrowCallout"
		l, t := w, h
		if vertical {
			l, t = h, w
		}
		ss := math.Min(l, t)
		head := math.Min(ss*math.Max(adj("adj2", 25000.0), 0)/100000.0, t/2)
		shaft := math.Min(ss*math.Max(adj("adj1", 25000.0), 0)/100000.0, head*2)
		hl := math.Min(ss*math.Max(adj("adj3", 25000.0), 0)/100000.0, l/2)
		boxl := math.Min(l*math.Max(adj("adj4", 48123.0), 0)/100000.0, l-2*hl)
		c := t / 2
		b0, b1 := (l-boxl)/2, (l+boxl)/2
		s2 := shaft / 2
		pts := [18][2]float64{
			{0, c}, {hl, c - head}, {hl, c - s2}, {b0, c - s2}, {b0, 0}, {b1, 0},
			{b1, c - s2}, {l - hl, c - s2}, {l - hl, c - head}, {l, c},
			{l - hl, c + head}, {l - hl, c + s2}, {b1, c + s2}, {b1, t}, {b0, t},
			{b0, c + s2}, {hl, c + s2}, {hl, c + head},
		}
		var sb strings.Builder
		for i, pt := range pts {
			px, py := pt[0], pt[1]
			if vertical {
				px, py = pt[1], pt[0]
			}
			if i == 0 {
				fmt.Fprintf(&sb, "M %s", f(px, py))
			} else {
				fmt.Fprintf(&sb, " L %s", f(px, py))
			}
		}
		sb.WriteString(" Z")
		return sb.String()
	case "quadArrowCallout":
		ss := math.Min(w, h)
		head := math.Min(ss*math.Max(adj("adj2", 18515.0), 0)/100000.0, ss/2)
		shaft := math.Min(ss*math.Max(adj("adj1", 18515.0), 0)/100000.0, head*2)
		hl := math.Min(ss*math.Max(adj("adj3", 18515.0), 0)/100000.0, ss/2)
		k := clamp01(adj("adj4", 48123.0) / 100000.0)
		bw := math.Max(math.Min(w*k, w-2*hl), shaft)
		bh := math.Max(math.Min(h*k, h-2*hl), shaft)
		cx, cy := w/2, h/2
		bx0, bx1 := cx-bw/2, cx+bw/2
		by0, by1 := cy-bh/2, cy+bh/2
		s2 := shaft / 2
		pts := [32][2]float64{
			{0, cy}, {hl, cy - head}, {hl, cy - s2}, {bx0, cy - s2},
			{bx0, by0}, {cx - s2, by0}, {cx - s2, hl}, {cx - head, hl},
			{cx, 0}, {cx + head, hl}, {cx + s2, hl}, {cx + s2, by0},
			{bx1, by0}, {bx1, cy - s2}, {w - hl, cy - s2}, {w - hl, cy - head},
			{w, cy}, {w - hl, cy + head}, {w - hl, cy + s2}, {bx1, cy + s2},
			{bx1, by1}, {cx + s2, by1}, {cx + s2, h - hl}, {cx + head, h - hl},
			{cx, h}, {cx - head, h - hl}, {cx - s2, h - hl}, {cx - s2, by1},
			{bx0, by1}, {bx0, cy + s2}, {hl, cy + s2}, {hl, cy + head},
		}
		var sb strings.Builder
		for i, pt := range pts {
			if i == 0 {
				fmt.Fprintf(&sb, "M %s", f(pt[0], pt[1]))
			} else {
				fmt.Fprintf(&sb, " L %s", f(pt[0], pt[1]))
			}
		}
		sb.WriteString(" Z")
		return sb.String()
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
		tipX := w/2 + w*adj("adj1", -20833.0)/100000.0
		tipY := h/2 + h*adj("adj2", 62500.0)/100000.0
		return fmt.Sprintf("M 0 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			w, w, h*0.78, w*0.42, h*0.78, tipX, tipY, w*0.24, h*0.78, h*0.78)
	case "wedgeRoundRectCallout":
		tipX := w/2 + w*adj("adj1", -20833.0)/100000.0
		tipY := h/2 + h*adj("adj2", 62500.0)/100000.0
		r := math.Min(m*0.45, m*clamp01(adj("adj3", 16667.0)/100000.0))
		b := h * 0.78
		return fmt.Sprintf("M %.2f 0 L %.2f 0 Q %.2f 0 %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Q 0 %.2f 0 %.2f L 0 %.2f Q 0 0 %.2f 0 Z",
			r, w-r, w, w, r, w, b-r, w, b, w-r, b, w*0.42, b, tipX, tipY, w*0.24, b, r, b, b, b-r, r, r)
	case "wedgeEllipseCallout":
		tipX := w/2 + w*adj("adj1", -20833.0)/100000.0
		tipY := h/2 + h*adj("adj2", 62500.0)/100000.0
		rx, ry := w/2, h*0.4
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f L %.2f %.2f L %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z",
			rx, rx, ry, w*0.25, h*0.72, tipX, tipY, w*0.36, h*0.78, rx, ry, rx)
	case "line", "straightConnector1":
		return fmt.Sprintf("M 0 0 L %s", f(w, h))
	case "bentConnector2":
		return fmt.Sprintf("M 0 0 L %s L %s", f(w, 0), f(w, h))
	case "bentConnector3":
		midX := w * clamp01(adj("adj1", 50000.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %s L %s L %s", f(midX, 0), f(midX, h), f(w, h))
	case "bentConnector4":
		x1 := w * clamp01(adj("adj1", 50000.0)/100000.0)
		y2 := h * clamp01(adj("adj2", 50000.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s", f(x1, 0), f(x1, y2), f(w, y2), f(w, h))
	case "bentConnector5":
		x1 := w * clamp01(adj("adj1", 50000.0)/100000.0)
		y2 := h * clamp01(adj("adj2", 50000.0)/100000.0)
		x3 := w * clamp01(adj("adj3", 50000.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s L %s", f(x1, 0), f(x1, y2), f(x3, y2), f(x3, h), f(w, h))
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
		cx := w * clampRange(adj("adj1", 50000.0), 5000.0, 95000.0) / 100000.0
		return fmt.Sprintf("M 0 0 C %.2f 0 %.2f %.2f %.2f %.2f", cx, cx, h, w, h)
	case "bracePair":
		bw := w * clamp01(adj("adj", 8333.0)/50000.0)
		return fmt.Sprintf("M %.2f 0 Q 0 0 0 %.2f L 0 %.2f Q 0 %.2f %.2f %.2f M %.2f 0 Q %.2f 0 %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f",
			bw, h*0.12, h*0.88, h, bw, h, w-bw, w, w, h*0.12, w, h*0.88, w, h, w-bw, h)
	case "bracketPair":
		bw := w * clamp01(adj("adj", 16667.0)/100000.0)
		return fmt.Sprintf("M %.2f 0 L 0 0 L 0 %.2f L %.2f %.2f M %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f",
			bw, h, bw, h, w-bw, w, w, h, w-bw, h)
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
		return starPolyPath(16, w, h, clamp01(adj("adj", 37500.0)/50000.0))
	case "star24":
		return starPolyPath(24, w, h, clamp01(adj("adj", 37500.0)/50000.0))
	case "star32":
		return starPolyPath(32, w, h, clamp01(adj("adj", 37500.0)/50000.0))
	case "noSmoking":
		t := m * clampRange(adj("adj", 18750.0), 0, 45000.0) / 100000.0
		rx, ry := w/2, h/2
		irx, iry := math.Max(1, rx-t), math.Max(1, ry-t)
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z M %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f Z M %.2f %.2f L %.2f %.2f",
			rx, rx, ry, rx, h, rx, ry, rx,
			rx, ry-iry, irx, iry, rx, ry+iry, irx, iry, rx, ry-iry,
			w*0.2, h*0.2, w*0.8, h*0.8)
	case "plaque":
		c := m * clamp01(adj("adj", 16667.0)/100000.0)
		return fmt.Sprintf("M %.2f 0 L %.2f 0 A %.2f %.2f 0 0 0 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 0 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 0 0 %.2f L 0 %.2f A %.2f %.2f 0 0 0 %.2f 0 Z",
			c, w-c, c, c, w, c, w, h-c, c, c, w-c, h, c, h, c, c, h-c, c, c, c, c)
	case "bevel":
		b := m * clamp01(adj("adj", 12500.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M %s L %s L %s L %s Z",
			f(w, 0), f(w, h), f(0, h), f(b, b), f(w-b, b), f(w-b, h-b), f(b, h-b))
	case "foldedCorner":
		fSz := m * clamp01(adj("adj", 16667.0)/100000.0)
		return fmt.Sprintf("M 0 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			w, w, h-fSz, w-fSz, h, h)
	case "can":
		ry := math.Min(h*0.4, h*clamp01(adj("adj", 25000.0)/100000.0)*0.5)
		return fmt.Sprintf("M 0 %.2f A %.2f %.2f 0 0 1 %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 1 0 %.2f Z",
			ry, w/2, ry, w, ry, w, h-ry, w/2, ry, h-ry)
	case "cube":
		d := m * clamp01(adj("adj", 25000.0)/100000.0)
		return fmt.Sprintf("M 0 %.2f L %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f L 0 %.2f Z",
			d, d, w, w, h-d, w-d, h, h)
	case "sun":
		return starPolyPath(8, w, h, clamp01(1.0-adj("adj", 25000.0)/100000.0))
	case "moon":
		r := clamp01(adj("adj", 50000.0)/100000.0) * 0.7
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 1 %.2f 0 Z",
			w*0.65, w*0.5, h*0.5, w*0.65, h, math.Max(1, w*r), h*0.5, w*0.65)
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
	case "wave":
		amp := h * clampRange(adj("adj1", 12500.0), 0, 20000.0) / 100000.0
		return fmt.Sprintf("M 0 %.2f Q %.2f %.2f %.2f %.2f T %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f T 0 %.2f Z",
			amp, w*0.25, -amp*0.5, w*0.5, amp, w, amp, w, h-amp, w*0.75, h+amp*0.5, w*0.5, h-amp, h-amp)
	case "doubleWave":
		amp := h * clampRange(adj("adj1", 6250.0), 0, 15000.0) / 100000.0
		return fmt.Sprintf("M 0 %.2f Q %.2f 0 %.2f %.2f T %.2f %.2f T %.2f %.2f T %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f T %.2f %.2f T %.2f %.2f T 0 %.2f Z",
			amp*2, w*0.125, w*0.25, amp*2, w*0.5, amp*2, w*0.75, amp*2, w, amp*2,
			w, h-amp*2, w*0.875, h, w*0.75, h-amp*2, w*0.5, h-amp*2, w*0.25, h-amp*2, h-amp*2)
	case "irregularSeal1":
		return starPolyPath(10, w, h, 0.6)
	case "irregularSeal2":
		return starPolyPath(14, w, h, 0.58)
	case "quadArrow":
		shaft := m * clamp01(adj("adj1", 22500.0)/100000.0)
		head := m * clamp01(adj("adj2", 22500.0)/100000.0)
		ah := m * clamp01(adj("adj3", 22500.0)/100000.0)
		s2, h2 := shaft/2, head
		cx, cy := w/2, h/2
		return svgPolyPts(
			[2]float64{cx, 0}, [2]float64{cx + h2, ah}, [2]float64{cx + s2, ah}, [2]float64{cx + s2, cy - s2},
			[2]float64{w - ah, cy - s2}, [2]float64{w - ah, cy - h2}, [2]float64{w, cy}, [2]float64{w - ah, cy + h2}, [2]float64{w - ah, cy + s2}, [2]float64{cx + s2, cy + s2},
			[2]float64{cx + s2, h - ah}, [2]float64{cx + h2, h - ah}, [2]float64{cx, h}, [2]float64{cx - h2, h - ah}, [2]float64{cx - s2, h - ah}, [2]float64{cx - s2, cy + s2},
			[2]float64{ah, cy + s2}, [2]float64{ah, cy + h2}, [2]float64{0, cy}, [2]float64{ah, cy - h2}, [2]float64{ah, cy - s2}, [2]float64{cx - s2, cy - s2}, [2]float64{cx - s2, ah}, [2]float64{cx - h2, ah},
		)
	case "leftRightUpArrow":
		shaft := m * clamp01(adj("adj1", 25000.0)/100000.0)
		head := m * clamp01(adj("adj2", 25000.0)/100000.0)
		ah := m * clamp01(adj("adj3", 25000.0)/100000.0)
		s2 := shaft / 2
		cx, cy := w/2, h-math.Max(head, s2)
		return svgPolyPts(
			[2]float64{cx, 0}, [2]float64{cx + head, ah}, [2]float64{cx + s2, ah}, [2]float64{cx + s2, cy - s2},
			[2]float64{w - ah, cy - s2}, [2]float64{w - ah, cy - head}, [2]float64{w, cy}, [2]float64{w - ah, h}, [2]float64{w - ah, cy + s2},
			[2]float64{ah, cy + s2}, [2]float64{ah, h}, [2]float64{0, cy}, [2]float64{ah, cy - head}, [2]float64{ah, cy - s2}, [2]float64{cx - s2, cy - s2}, [2]float64{cx - s2, ah}, [2]float64{cx - head, ah},
		)
	case "leftBracket":
		return fmt.Sprintf("M %.2f 0 L 0 0 L 0 %.2f L %.2f %.2f", w*0.5, h, w*0.5, h)
	case "rightBracket":
		return fmt.Sprintf("M %.2f 0 L %.2f 0 L %.2f %.2f L %.2f %.2f", w*0.5, w, w, h, w*0.5, h)
	case "leftBrace":
		return fmt.Sprintf("M %.2f 0 Q 0 0 0 %.2f L 0 %.2f Q 0 %.2f %.2f %.2f", w, h*0.18, h*0.82, h, w, h)
	case "rightBrace":
		return fmt.Sprintf("M 0 0 Q %.2f 0 %.2f %.2f L %.2f %.2f Q %.2f %.2f 0 %.2f", w, w, h*0.18, w, h*0.82, w, h, h)
	case "flowChartConnector":
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z",
			w/2, w/2, h/2, w/2, h, w/2, h/2, w/2)
	case "flowChartSummingJunction":
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z M %.2f %.2f L %.2f %.2f M %.2f %.2f L %.2f %.2f",
			w/2, w/2, h/2, w/2, h, w/2, h/2, w/2,
			w*0.15, h*0.15, w*0.85, h*0.85, w*0.85, h*0.15, w*0.15, h*0.85)
	case "flowChartOr":
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z M %.2f 0 L %.2f %.2f M 0 %.2f L %.2f %.2f",
			w/2, w/2, h/2, w/2, h, w/2, h/2, w/2,
			w/2, w/2, h, h/2, w, h/2)
	case "flowChartPredefinedProcess":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M %s L %s M %s L %s",
			f(w, 0), f(w, h), f(0, h), f(w/8, 0), f(w/8, h), f(w*7/8, 0), f(w*7/8, h))
	case "flowChartInternalStorage":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M %s L %s M %s L %s",
			f(w, 0), f(w, h), f(0, h), f(w/8, 0), f(w/8, h), f(0, h/8), f(w, h/8))
	case "flowChartDelay":
		return fmt.Sprintf("M 0 0 L %s A %.2f %.2f 0 0 1 %s L %s Z",
			f(w/2, 0), w/2, h/2, f(w/2, h), f(0, h))
	default:
		if extra, ok := extraPresetGeomSVGPath(prst, w, h, adj); ok {
			return extra
		}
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
