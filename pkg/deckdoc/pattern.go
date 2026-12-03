package deckdoc

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"
)

// All 54 DrawingML preset pattern fills (ECMA-376 ST_PresetPatternVal), 8x8 bitmasks.
// Bit 7 of each row is the leftmost cell; each cell is 0.75 pt (1 px at 96 dpi).
var drawingMLPatternTiles = map[string][8]byte{
	"pct5":       {0x80, 0x00, 0x00, 0x00, 0x08, 0x00, 0x00, 0x00},
	"pct10":      {0x80, 0x00, 0x08, 0x00, 0x80, 0x00, 0x08, 0x00},
	"pct20":      {0x88, 0x00, 0x22, 0x00, 0x88, 0x00, 0x22, 0x00},
	"pct25":      {0x88, 0x22, 0x88, 0x22, 0x88, 0x22, 0x88, 0x22},
	"pct30":      {0xAA, 0x44, 0xAA, 0x11, 0xAA, 0x44, 0xAA, 0x11},
	"pct40":      {0xAA, 0x55, 0xAA, 0x51, 0xAA, 0x55, 0xAA, 0x15},
	"pct50":      {0xAA, 0x55, 0xAA, 0x55, 0xAA, 0x55, 0xAA, 0x55},
	"pct60":      {0xEE, 0x55, 0xBB, 0x55, 0xEE, 0x55, 0xBB, 0x55},
	"pct70":      {0x77, 0xDD, 0x77, 0xDD, 0x77, 0xDD, 0x77, 0xDD},
	"pct75":      {0x77, 0xFF, 0xDD, 0xFF, 0x77, 0xFF, 0xDD, 0xFF},
	"pct80":      {0xEF, 0xFF, 0xFE, 0xFF, 0xEF, 0xFF, 0xFE, 0xFF},
	"pct90":      {0xFF, 0xFF, 0xFF, 0xF7, 0xFF, 0xFF, 0xFF, 0x7F},
	"horz":       {0xFF, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	"vert":       {0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80},
	"ltHorz":     {0xFF, 0x00, 0x00, 0x00, 0xFF, 0x00, 0x00, 0x00},
	"ltVert":     {0x88, 0x88, 0x88, 0x88, 0x88, 0x88, 0x88, 0x88},
	"dkHorz":     {0xFF, 0xFF, 0x00, 0x00, 0xFF, 0xFF, 0x00, 0x00},
	"dkVert":     {0xCC, 0xCC, 0xCC, 0xCC, 0xCC, 0xCC, 0xCC, 0xCC},
	"narHorz":    {0xFF, 0x00, 0xFF, 0x00, 0xFF, 0x00, 0xFF, 0x00},
	"narVert":    {0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55},
	"dashHorz":   {0xF0, 0x00, 0x00, 0x00, 0x0F, 0x00, 0x00, 0x00},
	"dashVert":   {0x80, 0x80, 0x80, 0x80, 0x08, 0x08, 0x08, 0x08},
	"cross":      {0xFF, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80},
	"dnDiag":     {0x80, 0x40, 0x20, 0x10, 0x08, 0x04, 0x02, 0x01},
	"upDiag":     {0x01, 0x02, 0x04, 0x08, 0x10, 0x20, 0x40, 0x80},
	"ltDnDiag":   {0x88, 0x44, 0x22, 0x11, 0x88, 0x44, 0x22, 0x11},
	"ltUpDiag":   {0x11, 0x22, 0x44, 0x88, 0x11, 0x22, 0x44, 0x88},
	"dkDnDiag":   {0xCC, 0x66, 0x33, 0x99, 0xCC, 0x66, 0x33, 0x99},
	"dkUpDiag":   {0x33, 0x66, 0xCC, 0x99, 0x33, 0x66, 0xCC, 0x99},
	"wdDnDiag":   {0xC1, 0xE0, 0x70, 0x38, 0x1C, 0x0E, 0x07, 0x83},
	"wdUpDiag":   {0x83, 0x07, 0x0E, 0x1C, 0x38, 0x70, 0xE0, 0xC1},
	"dashDnDiag": {0x00, 0x00, 0x88, 0x44, 0x22, 0x11, 0x00, 0x00},
	"dashUpDiag": {0x00, 0x00, 0x11, 0x22, 0x44, 0x88, 0x00, 0x00},
	"diagCross":  {0x81, 0x42, 0x24, 0x18, 0x18, 0x24, 0x42, 0x81},
	"smCheck":    {0x99, 0x66, 0x66, 0x99, 0x99, 0x66, 0x66, 0x99},
	"lgCheck":    {0xF0, 0xF0, 0xF0, 0xF0, 0x0F, 0x0F, 0x0F, 0x0F},
	"smGrid":     {0xFF, 0x88, 0x88, 0x88, 0xFF, 0x88, 0x88, 0x88},
	"lgGrid":     {0xFF, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80},
	"dotGrid":    {0xAA, 0x00, 0x80, 0x00, 0x80, 0x00, 0x80, 0x00},
	"smConfetti": {0x80, 0x08, 0x40, 0x02, 0x10, 0x01, 0x20, 0x04},
	"lgConfetti": {0xB1, 0x30, 0x03, 0x1B, 0xD8, 0xC0, 0x0C, 0x8D},
	"horzBrick":  {0xFF, 0x80, 0x80, 0x80, 0xFF, 0x08, 0x08, 0x08},
	"diagBrick":  {0x01, 0x02, 0x04, 0x08, 0x18, 0x24, 0x42, 0x81},
	"solidDmnd":  {0x10, 0x38, 0x7C, 0xFE, 0x7C, 0x38, 0x10, 0x00},
	"openDmnd":   {0x82, 0x44, 0x28, 0x10, 0x28, 0x44, 0x82, 0x01},
	"dotDmnd":    {0x80, 0x00, 0x22, 0x00, 0x08, 0x00, 0x22, 0x00},
	"plaid":      {0xAA, 0x55, 0xAA, 0x55, 0xF0, 0xF0, 0xF0, 0xF0},
	"sphere":     {0x77, 0x89, 0x8F, 0x8F, 0x77, 0x98, 0xF8, 0xF8},
	"weave":      {0x88, 0x54, 0x22, 0x45, 0x88, 0x14, 0x22, 0x51},
	"divot":      {0x00, 0x10, 0x08, 0x10, 0x00, 0x80, 0x01, 0x80},
	"shingle":    {0x03, 0x84, 0x48, 0x30, 0x0C, 0x02, 0x01, 0x01},
	"wave":       {0x00, 0x18, 0x25, 0xC0, 0x00, 0x18, 0x25, 0xC0},
	"trellis":    {0xFF, 0x66, 0xFF, 0x99, 0xFF, 0x66, 0xFF, 0x99},
	"zigZag":     {0x81, 0x42, 0x24, 0x18, 0x81, 0x42, 0x24, 0x18},
}

// patternPresetTile returns the 8x8 bitmask for a DrawingML pattern preset (defaults to pct50).
func patternPresetTile(name string) [8]byte {
	if tile, ok := drawingMLPatternTiles[name]; ok {
		return tile
	}
	return drawingMLPatternTiles["pct50"]
}

// renderSVGPatternDef emits an SVG <pattern id="..."> element for an 8x8 DrawingML pattern fill.
func renderSVGPatternDef(id, preset, fg, bg string, fgOpacity float64) string {
	tile := patternPresetTile(preset)
	if !isValidHexColor(fg) {
		fg = "#000000"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<pattern id="%s" width="6" height="6" patternUnits="userSpaceOnUse">`, html.EscapeString(id))
	if isValidHexColor(bg) {
		fmt.Fprintf(&b, `<rect width="6" height="6" fill="%s"/>`, bg)
	}
	opAttr := ""
	if fgOpacity > 0 && fgOpacity < 0.99 {
		opAttr = fmt.Sprintf(` fill-opacity="%.2f"`, clamp01(fgOpacity))
	}
	const cell = 0.75
	for y := 0; y < 8; y++ {
		row := tile[y]
		x := 0
		for x < 8 {
			if row&(0x80>>uint(x)) == 0 {
				x++
				continue
			}
			runEnd := x + 1
			for runEnd < 8 && (row&(0x80>>uint(runEnd)) != 0) {
				runEnd++
			}
			fmt.Fprintf(&b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s"%s/>`,
				float64(x)*cell, float64(y)*cell, float64(runEnd-x)*cell, cell, fg, opAttr)
			x = runEnd
		}
	}
	b.WriteString(`</pattern>`)
	return b.String()
}

// PowerPoint's 17-entry S-curve interpolation weights across two gradient stops (linear-light RGB).
var pptSCurveWeights = [17]float64{
	0.0, 0.008, 0.032, 0.072, 0.128, 0.200, 0.288, 0.392, 0.500,
	0.608, 0.712, 0.800, 0.872, 0.928, 0.968, 0.992, 1.0,
}

func sampleGradientStops(stops []GradientStop, t float64) color.NRGBA {
	if len(stops) == 0 {
		return color.NRGBA{}
	}
	t = clamp01(t)
	if len(stops) == 2 && math.Abs(stops[0].Position-stops[1].Position) > 1e-6 {
		lo, hi := stops[0], stops[1]
		if hi.Position < lo.Position {
			lo, hi = hi, lo
		}
		u := clamp01((t - lo.Position) / (hi.Position - lo.Position))
		seg := u * 16.0
		idx := int(math.Floor(seg))
		if idx >= 16 {
			u = 1.0
		} else {
			frac := seg - float64(idx)
			u = pptSCurveWeights[idx]*(1-frac) + pptSCurveWeights[idx+1]*frac
		}
		return lerpHexNRGBA(lo, hi, u)
	}
	first := stops[0]
	last := stops[len(stops)-1]
	if t <= first.Position {
		return stopToNRGBA(first)
	}
	if t >= last.Position {
		return stopToNRGBA(last)
	}
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		if t <= b.Position || i+1 == len(stops)-1 {
			span := b.Position - a.Position
			u := 0.0
			if span > 1e-6 {
				u = clamp01((t - a.Position) / span)
			}
			return lerpHexNRGBA(a, b, u)
		}
	}
	return stopToNRGBA(last)
}

func stopToNRGBA(s GradientStop) color.NRGBA {
	r, g, b := parseHexTriplet(s.Color)
	return color.NRGBA{R: r, G: g, B: b, A: uint8(math.Round(clamp01(s.Opacity) * 255.0))}
}

func parseHexTriplet(hexStr string) (uint8, uint8, uint8) {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return 0, 0, 0
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return uint8((v >> 16) & 0xFF), uint8((v >> 8) & 0xFF), uint8(v & 0xFF)
}

func srgbToLin(c uint8) float64 {
	u := float64(c) / 255.0
	if u <= 0.04045 {
		return u / 12.92
	}
	return math.Pow((u+0.055)/1.055, 2.4)
}

func linToSRGB(v float64) uint8 {
	v = clamp01(v)
	var u float64
	if v <= 0.0031308 {
		u = 12.92 * v
	} else {
		u = 1.055*math.Pow(v, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(clamp01(u) * 255.0))
}

func lerpHexNRGBA(a, b GradientStop, u float64) color.NRGBA {
	ar, ag, ab := parseHexTriplet(a.Color)
	br, bg, bb := parseHexTriplet(b.Color)
	r := linToSRGB(srgbToLin(ar)*(1-u) + srgbToLin(br)*u)
	g := linToSRGB(srgbToLin(ag)*(1-u) + srgbToLin(bg)*u)
	bl := linToSRGB(srgbToLin(ab)*(1-u) + srgbToLin(bb)*u)
	al := clamp01(a.Opacity)*(1-u) + clamp01(b.Opacity)*u
	return color.NRGBA{R: r, G: g, B: bl, A: uint8(math.Round(al * 255.0))}
}

// rasterPathGradientPNG renders a 32x32 PNG data URI for DrawingML "rect" or "shape" path gradients.
func rasterPathGradientPNG(f *Fill) string {
	if f == nil || len(f.Stops) == 0 {
		return ""
	}
	const sz = 32
	fx, fy := 0.5, 0.5
	if f.FillToRect != nil {
		fx = clamp01((f.FillToRect[0] + (1.0 - f.FillToRect[2])) * 0.5)
		fy = clamp01((f.FillToRect[1] + (1.0 - f.FillToRect[3])) * 0.5)
	}
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	maxDx := math.Max(fx, 1.0-fx)
	maxDy := math.Max(fy, 1.0-fy)
	if maxDx < 1e-4 {
		maxDx = 1e-4
	}
	if maxDy < 1e-4 {
		maxDy = 1e-4
	}
	for y := 0; y < sz; y++ {
		py := (float64(y) + 0.5) / float64(sz)
		dy := math.Abs(py-fy) / maxDy
		for x := 0; x < sz; x++ {
			px := (float64(x) + 0.5) / float64(sz)
			dx := math.Abs(px-fx) / maxDx
			t := math.Max(dx, dy)
			if f.GradPath == "shape" {
				t = clamp01(math.Sqrt(dx*dx+dy*dy) / math.Sqrt2)
			}
			img.SetNRGBA(x, y, sampleGradientStops(f.Stops, t))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// applyBlipEffectsToImage applies DrawingML blip image color/alpha adjustments on PNG/JPEG assets
// and returns (mime, encodedDataURIBytes) when modified, or ("", nil) when unchanged/unsupported.
func applyBlipEffectsToImage(raw []byte, fx *BlipEffects) (string, []byte) {
	if fx == nil || len(raw) < 8 || !hasActiveBlipEffects(fx) {
		return "", nil
	}
	isPNG := bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G'})
	isJPG := bytes.HasPrefix(raw, []byte{0xFF, 0xD8, 0xFF})
	if !isPNG && !isJPG {
		return "", nil
	}
	var src image.Image
	var err error
	if isPNG {
		src, err = png.Decode(bytes.NewReader(raw))
	} else {
		src, err = jpeg.Decode(bytes.NewReader(raw))
	}
	if err != nil || src == nil {
		return "", nil
	}
	b := src.Bounds()
	// Bound recolor raster size for memory safety
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx()*b.Dy() > 2_000_000 {
		return "", nil
	}
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, bl16, a16 := src.At(x, y).RGBA()
			var r, g, bl, a float64
			if a16 > 0 {
				invA := 1.0 / float64(a16)
				r = float64(r16) * invA
				g = float64(g16) * invA
				bl = float64(bl16) * invA
				a = float64(a16) / 65535.0
			}
			ru, gu, blu := uint8(math.Round(r*255)), uint8(math.Round(g*255)), uint8(math.Round(bl*255))
			if fx.ClrChangeFrom != "" {
				fr, fg, fb := parseHexTriplet(fx.ClrChangeFrom)
				if absDiffU8(ru, fr) <= 8 && absDiffU8(gu, fg) <= 8 && absDiffU8(blu, fb) <= 8 {
					if fx.ClrChangeTo == "" {
						a = 0
					} else {
						tr, tg, tb := parseHexTriplet(fx.ClrChangeTo)
						r, g, bl = float64(tr)/255.0, float64(tg)/255.0, float64(tb)/255.0
						a = clamp01(fx.ClrChangeToOpacity)
					}
				}
			}
			if fx.Grayscale {
				yLum := 0.2126*r + 0.7152*g + 0.0722*bl
				r, g, bl = yLum, yLum, yLum
			}
			if fx.BiLevelThreshold != nil {
				yLum := 0.2126*r + 0.7152*g + 0.0722*bl
				if yLum >= *fx.BiLevelThreshold {
					r, g, bl = 1, 1, 1
				} else {
					r, g, bl = 0, 0, 0
				}
			}
			if fx.LumBright != 0 || fx.LumContrast != 0 {
				bright := fx.LumBright
				contrast := fx.LumContrast
				adj := func(v float64) float64 {
					v = (v-0.5)*(1.0+contrast) + 0.5 + bright
					return clamp01(v)
				}
				r, g, bl = adj(r), adj(g), adj(bl)
			}
			if fx.DuotoneColor1 != "" && fx.DuotoneColor2 != "" {
				yLum := clamp01(0.2126*r + 0.7152*g + 0.0722*bl)
				c1r, c1g, c1b := parseHexTriplet(fx.DuotoneColor1)
				c2r, c2g, c2b := parseHexTriplet(fx.DuotoneColor2)
				r = (float64(c1r)*(1-yLum) + float64(c2r)*yLum) / 255.0
				g = (float64(c1g)*(1-yLum) + float64(c2g)*yLum) / 255.0
				bl = (float64(c1b)*(1-yLum) + float64(c2b)*yLum) / 255.0
			}
			if fx.AlphaInv {
				a = 1.0 - a
			}
			if fx.AlphaModFix != nil {
				a = clamp01(a * (*fx.AlphaModFix))
			}
			dst.SetNRGBA(x-b.Min.X, y-b.Min.Y, color.NRGBA{
				R: uint8(math.Round(clamp01(r) * 255)),
				G: uint8(math.Round(clamp01(g) * 255)),
				B: uint8(math.Round(clamp01(bl) * 255)),
				A: uint8(math.Round(clamp01(a) * 255)),
			})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return "", nil
	}
	return "image/png", out.Bytes()
}

func hasActiveBlipEffects(fx *BlipEffects) bool {
	if fx == nil {
		return false
	}
	return fx.AlphaModFix != nil || fx.AlphaInv || fx.Grayscale || fx.BiLevelThreshold != nil ||
		fx.LumBright != 0 || fx.LumContrast != 0 || fx.ClrChangeFrom != "" ||
		(fx.DuotoneColor1 != "" && fx.DuotoneColor2 != "")
}

func absDiffU8(a, b uint8) uint8 {
	if a >= b {
		return a - b
	}
	return b - a
}
