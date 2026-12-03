package deckdoc

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/png"
	"math"
	"path"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"novelhub/pkg/ebookparse/defaultcover"
)

var deckCoverTheme = defaultcover.CardTheme{
	IDPrefix:  "dc",
	BgTop:     "#C2410C",
	BgBottom:  "#9A3412",
	HeaderBg:  "#C2410C",
	BadgeBg:   "#FDBA74",
	BadgeText: "#431407",
	SubColor:  "#FED7AA",
}

// RenderCoverSVG generates a DeckCraft-styled SVG presentation cover thumbnail.
func (d *Deck) RenderCoverSVG() []byte {
	return d.RenderCoverSVGWithMeta("", "", "")
}

// RenderCoverSVGWithMeta generates a DeckCraft-styled SVG presentation cover with resolved format/title/author metadata.
func (d *Deck) RenderCoverSVGWithMeta(format, title, author string) []byte {
	if d == nil {
		return RenderFallbackCoverSVG(format, title, author)
	}

	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = strings.ToUpper(strings.TrimSpace(string(d.Format)))
	}
	if badge == "" {
		badge = "PPTX"
	}

	resolvedTitle := strings.TrimSpace(title)
	if resolvedTitle == "" {
		resolvedTitle = strings.TrimSpace(d.Metadata.Title)
	}
	if resolvedTitle == "" && len(d.Slides) > 0 {
		resolvedTitle = strings.TrimSpace(d.Slides[0].Title)
	}
	if resolvedTitle == "" {
		resolvedTitle = "Presentation"
	}

	resolvedAuthor := strings.TrimSpace(author)
	if resolvedAuthor == "" {
		resolvedAuthor = strings.TrimSpace(d.Metadata.Author)
	}

	sub := buildDeckSubtitle(resolvedAuthor, len(d.Slides))
	bodySVG := d.renderDeckPreviewBody(resolvedTitle)

	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        deckCoverTheme,
		Badge:        badge,
		Title:        resolvedTitle,
		Subtitle:     sub,
		SectionLabel: "SLIDE DECK PREVIEW",
		BodySVG:      bodySVG,
	})
}

// RenderFallbackCoverSVG generates a DeckCraft coral cover when a presentation cannot be parsed.
func RenderFallbackCoverSVG(format, title, author string) []byte {
	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = "PPTX"
	}
	sub := strings.TrimSpace(author)
	if sub == "" {
		sub = "Presentation deck"
	}
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        deckCoverTheme,
		Badge:        badge,
		Title:        title,
		Subtitle:     sub,
		SectionLabel: "SLIDE DECK PREVIEW",
		BodySVG:      defaultcover.RenderSkeletonBody("#EA580C", "#FFF7ED", "#9A3412", "Presentation"),
	})
}

func buildDeckSubtitle(author string, slideCount int) string {
	var parts []string
	slidePart := fmt.Sprintf("%d slide", slideCount)
	if slideCount != 1 {
		slidePart += "s"
	}
	parts = append(parts, slidePart)
	if author != "" {
		parts = append(parts, defaultcover.TruncateRunes(author, 24))
	}
	return strings.Join(parts, " · ")
}

func (d *Deck) renderDeckPreviewBody(fallbackTitle string) string {
	if len(d.Slides) == 0 {
		return defaultcover.RenderSkeletonBody("#EA580C", "#FFF7ED", "#9A3412", fallbackTitle)
	}

	slideW := d.SlideWidthPt
	slideH := d.SlideHeightPt
	if slideW <= 0 || slideH <= 0 {
		slideW, slideH = DefaultSlideWidthPt, DefaultSlideHeightPt
	}

	sl := d.Slides[0]
	var defs strings.Builder
	var stage strings.Builder

	defs.WriteString(`<clipPath id="dc-s1-clip"><rect x="44" y="194" width="312" height="176" rx="8"/></clipPath>`)

	// Render Slide 1 background accurately inside the 960x540 (or custom) stage.
	bgAttr, isDark := buildDeckFillAttr(sl.Background, "dc-s1-bg", &defs)
	if bgAttr == "" {
		bgAttr = "#FFFFFF"
	}
	fmt.Fprintf(&stage, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="%s"/>`, slideW, slideH, bgAttr)
	gradCounter := 0
	if sl.Background != nil && sl.Background.Kind == "picture" && sl.Background.AssetPath != "" {
		if sl.Background.Tile {
			gradCounter++
			patID := fmt.Sprintf("dc-bgpat-%d", gradCounter)
			if patVal := d.buildTiledBlipPattern(sl.Background, patID, &defs, 250*1024); patVal != "" {
				fmt.Fprintf(&stage, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="%s"/>`, slideW, slideH, patVal)
			}
		} else if imgTag := d.renderDeckImageTagWithEffects(sl.Background.AssetPath, 0, 0, slideW, slideH, "xMidYMid slice", 250*1024, sl.Background.BlipEffects); imgTag != "" {
			stage.WriteString(imgTag)
		}
	}

	// Render Slide 1 elements in real Z-order at their exact slide coordinates.
	const maxShapePathBytes = 42_000
	pathBytes := 0
	imgBudget := 300 * 1024
	imgCount := 0

	for _, el := range sl.Elements {
		if el.Width <= 0 && el.Height <= 0 && el.Text == nil {
			continue
		}
		var wrapOpen, wrapClose string
		if math.Abs(el.RotationDeg) > 0.1 {
			cx := el.X + el.Width/2
			cy := el.Y + el.Height/2
			wrapOpen = fmt.Sprintf(`<g transform="rotate(%.1f %.1f %.1f)">`, el.RotationDeg, cx, cy)
			wrapClose = `</g>`
		}

		switch el.Kind {
		case ElementPicture:
			if el.AssetPath != "" && imgCount < 4 && imgBudget > 0 {
				if imgTag := d.renderDeckImageTag(el.AssetPath, el.X, el.Y, el.Width, el.Height, "xMidYMid meet", imgBudget); imgTag != "" {
					if a := findDeckAsset(d, el.AssetPath); a != nil {
						imgBudget -= len(a.Data)
					}
					imgCount++
					stage.WriteString(wrapOpen)
					stage.WriteString(imgTag)
					stage.WriteString(wrapClose)
				}
			}

		case ElementTable:
			if el.Table != nil && len(el.Table.Rows) > 0 {
				stage.WriteString(wrapOpen)
				renderDeckTableSVG(&stage, el)
				stage.WriteString(wrapClose)
			}

		case ElementChart:
			if el.Chart != nil {
				stage.WriteString(wrapOpen)
				renderDeckChartSVG(&stage, el)
				stage.WriteString(wrapClose)
			}

		case ElementShape, ElementConnector:
			if el.SVGPath != "" && el.Width > 0 && el.Height > 0 {
				hasFill := el.Fill != nil && ((el.Fill.Kind == "solid" && el.Fill.Opacity > 0) ||
					((el.Fill.Kind == "linear" || el.Fill.Kind == "radial") && len(el.Fill.Stops) > 0) ||
					el.Fill.Kind == "pattern" ||
					(el.Fill.Kind == "picture" && el.Fill.AssetPath != ""))
				hasStroke := el.Stroke != nil && el.Stroke.Color != "" && el.Stroke.Color != "none" && el.Stroke.WidthPt > 0 && el.Stroke.Opacity > 0
				if hasFill || hasStroke {
					compact := compactSVGPath(el.SVGPath)
					important := (el.Width*el.Height > 6000) || (el.Fill != nil && len(el.Fill.Stops) > 1) || el.Text != nil
					if pathBytes+len(compact) <= maxShapePathBytes || (important && len(compact) <= 28_000 && pathBytes+len(compact) <= maxShapePathBytes+20_000) {
						gradCounter++
						fillID := fmt.Sprintf("dc-ef-%d", gradCounter)
						var fillVal string
						var fillOp float64
						if el.Fill != nil && el.Fill.Kind == "picture" && el.Fill.AssetPath != "" {
							fillVal = d.buildTiledBlipPattern(el.Fill, fillID, &defs, imgBudget)
							fillOp = 1.0
						} else {
							fillVal, fillOp = buildShapeFillSpec(el.Fill, fillID, &defs)
						}
						filterAttr := ""
						if fltID := buildEffectFilterDef(el.Effects, el.Shadow, el.Shape3D, fillID, &defs); fltID != "" {
							filterAttr = fmt.Sprintf(` filter="url(#%s)"`, fltID)
						}
						opAttr := ""
						if fillVal != "none" && fillOp > 0 && fillOp < 0.99 {
							opAttr = fmt.Sprintf(` fill-opacity="%.2f"`, fillOp)
						}
						if el.Opacity > 0 && el.Opacity < 0.99 && opAttr == "" {
							opAttr = fmt.Sprintf(` fill-opacity="%.2f"`, el.Opacity)
						}
						strokeAttr := ""
						if hasStroke {
							sw := math.Max(0.5, el.Stroke.WidthPt)
							strokeAttr = fmt.Sprintf(` stroke="%s" stroke-width="%.1f"`, html.EscapeString(el.Stroke.Color), sw)
							if el.Stroke.Opacity > 0 && el.Stroke.Opacity < 0.99 {
								strokeAttr += fmt.Sprintf(` stroke-opacity="%.2f"`, el.Stroke.Opacity)
							}
							switch el.Stroke.Cap {
							case "rnd":
								strokeAttr += ` stroke-linecap="round"`
							case "sq":
								strokeAttr += ` stroke-linecap="square"`
							case "flat":
								strokeAttr += ` stroke-linecap="butt"`
							}
							if len(el.Stroke.CustomDash) >= 2 {
								var dashParts []string
								for _, m := range el.Stroke.CustomDash {
									dashParts = append(dashParts, fmt.Sprintf("%.1f", math.Max(0.5, m*sw)))
								}
								strokeAttr += fmt.Sprintf(` stroke-dasharray="%s"`, strings.Join(dashParts, " "))
							}
						}
						vw, vh := el.ViewBoxW, el.ViewBoxH
						if vw <= 0 {
							vw = el.Width
						}
						if vh <= 0 {
							vh = el.Height
						}
						sx := el.Width / vw
						sy := el.Height / vh
						stage.WriteString(wrapOpen)
						if len(el.SVGSubPaths) > 0 {
							fmt.Fprintf(&stage, `<g transform="translate(%.1f %.1f) scale(%.4f %.4f)"%s>`, el.X, el.Y, sx, sy, filterAttr)
							for _, sp := range el.SVGSubPaths {
								spFill := adjustSVGSubPathFill(fillVal, sp.FillMode)
								spOp := opAttr
								if spFill == "none" {
									spOp = ""
								}
								spStroke := strokeAttr
								if !sp.Stroke {
									spStroke = ""
								}
								fmt.Fprintf(&stage, `<path d="%s" fill="%s"%s%s/>`, html.EscapeString(compactSVGPath(sp.Path)), spFill, spOp, spStroke)
							}
							stage.WriteString(`</g>`)
						} else {
							fmt.Fprintf(&stage, `<g transform="translate(%.1f %.1f) scale(%.4f %.4f)"%s><path d="%s" fill="%s"%s%s/></g>`,
								el.X, el.Y, sx, sy, filterAttr, html.EscapeString(compact), fillVal, opAttr, strokeAttr)
						}
						stage.WriteString(wrapClose)
						pathBytes += len(compact)
					}
				}
			}
			if el.Text != nil {
				stage.WriteString(wrapOpen)
				renderDeckTextBodySVG(&stage, el, isDark)
				stage.WriteString(wrapClose)
			}
		}
	}

	// Fallback if Slide 1 had zero rendered elements and only metadata title
	if len(sl.Elements) == 0 {
		fg := "#0F172A"
		if isDark {
			fg = "#F8FAFC"
		}
		for i, line := range defaultcover.WrapLines(fallbackTitle, 24, 3) {
			fmt.Fprintf(&stage, `<text x="%.1f" y="%.1f" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="38" font-weight="700" fill="%s">%s</text>`,
				slideW/2, slideH*0.42+float64(i)*48, fg, defaultcover.EscapeXML(line))
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<defs>%s</defs>`, defs.String())
	b.WriteString(`<rect x="44" y="194" width="312" height="176" rx="8" fill="#FFFFFF" stroke="#CBD5E1" stroke-width="1"/>`)
	b.WriteString(`<g clip-path="url(#dc-s1-clip)">`)
	fmt.Fprintf(&b, `<svg x="44" y="194" width="312" height="176" viewBox="0 0 %.1f %.1f" preserveAspectRatio="xMidYMid slice">%s</svg>`,
		slideW, slideH, stage.String())
	b.WriteString(`</g>`)

	// Filmstrip row of subsequent slides (y=382..478, taller now without engine watermark)
	const stripY = 382
	if len(d.Slides) > 1 {
		maxCards := min(3, len(d.Slides)-1)
		const cardW = 98
		const cardH = 92
		const gap = 9
		for i := 0; i < maxCards; i++ {
			slideIdx := i + 1
			x := 44 + i*(cardW+gap)
			sHex, sDark := resolveSlidePreviewBg(d.Slides[slideIdx].Background)
			stripeColor := "#FB923C"
			if sDark && isValidHexColor(sHex) {
				stripeColor = sHex
			}
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="6" fill="#F8FAFC" stroke="#E2E8F0" stroke-width="1"/>`,
				x, stripY, cardW, cardH)
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="5" rx="2" fill="%s"/>`, x, stripY, cardW, stripeColor)

			label := fmt.Sprintf("SLIDE %d", slideIdx+1)
			if i == maxCards-1 && len(d.Slides) > 4 {
				label = fmt.Sprintf("+%d MORE", len(d.Slides)-3)
			}
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="8.5" font-weight="700" fill="#C2410C">%s</text>`,
				x+8, stripY+21, label)

			cardTitle := defaultcover.SanitizeText(d.Slides[slideIdx].Title)
			if cardTitle == "" {
				cardTitle = fmt.Sprintf("Slide %d", slideIdx+1)
			}
			titleWrapped := defaultcover.WrapLines(cardTitle, 13, 3)
			for li, line := range titleWrapped {
				fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="9.5" fill="#334155">%s</text>`,
					x+8, stripY+38+li*14, defaultcover.EscapeXML(line))
			}
		}
	} else {
		b.WriteString(`<rect x="44" y="382" width="312" height="92" rx="6" fill="#F8FAFC" stroke="#E2E8F0" stroke-width="1"/>`)
		notes := defaultcover.SanitizeText(sl.Notes)
		if notes == "" {
			notes = fmt.Sprintf("Single-slide presentation · %.0f × %.0f pt", slideW, slideH)
		}
		b.WriteString(`<text x="56" y="402" font-family="system-ui,-apple-system,sans-serif" font-size="9.5" font-weight="700" fill="#C2410C">SLIDE NOTES</text>`)
		for li, line := range defaultcover.WrapLines(notes, 38, 3) {
			fmt.Fprintf(&b, `<text x="56" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" fill="#475569">%s</text>`,
				422+li*15, defaultcover.EscapeXML(line))
		}
	}

	aspect := aspectRatioLabel(slideW, slideH)
	fmt.Fprintf(&b, `<text x="44" y="498" font-family="system-ui,-apple-system,sans-serif" font-size="10" fill="#94A3B8">%s · %.0f × %.0f pt</text>`,
		aspect, slideW, slideH)

	return b.String()
}

func renderDeckTextBodySVG(out *strings.Builder, el Element, slideIsDark bool) {
	tb := el.Text
	if tb == nil || len(tb.Paragraphs) == 0 {
		return
	}
	w := el.Width
	if w <= 10 {
		w = 240
	}
	h := el.Height
	if h <= 10 {
		h = 40
	}
	padL := math.Max(4, tb.MarginLeftPt)
	padR := math.Max(4, tb.MarginRightPt)
	padT := math.Max(2, tb.MarginTopPt)
	padB := math.Max(2, tb.MarginBottomPt)
	availW := math.Max(24, w-padL-padR)
	scale := 1.0
	if tb.NormAutofit && tb.FontScale > 0.25 && tb.FontScale < 1.0 {
		scale = tb.FontScale
	}

	boxIsDark := slideIsDark
	if el.Fill != nil {
		if el.Fill.Kind == "solid" && el.Fill.Opacity > 0.35 && isValidHexColor(el.Fill.Color) {
			boxIsDark = hexLuminance(el.Fill.Color) < 0.45
		} else if el.Fill.Kind == "pattern" && isValidHexColor(el.Fill.PatternBgColor) {
			boxIsDark = hexLuminance(el.Fill.PatternBgColor) < 0.45
		} else if el.Fill.Kind == "pattern" && isValidHexColor(el.Fill.Color) {
			boxIsDark = hexLuminance(el.Fill.Color) < 0.45
		} else if (el.Fill.Kind == "linear" || el.Fill.Kind == "radial") && len(el.Fill.Stops) > 0 && isValidHexColor(el.Fill.Stops[0].Color) {
			boxIsDark = hexLuminance(el.Fill.Stops[0].Color) < 0.45
		}
	}
	defaultFg := "#0F172A"
	if boxIsDark {
		defaultFg = "#FFFFFF"
	}

	type visualLine struct {
		text      string
		align     string
		fontSize  float64
		bold      bool
		italic    bool
		underline bool
		color     string
		lineH     float64
	}

	var allLines []visualLine
	autoNum := 1
	for _, p := range tb.Paragraphs {
		txt := defaultcover.SanitizeText(paragraphPlainText(p))
		if txt == "" {
			continue
		}
		if p.BulletType == "char" && p.BulletChar != "" {
			txt = p.BulletChar + " " + txt
		} else if p.BulletType == "auto" {
			txt = fmt.Sprintf("%d. %s", autoNum, txt)
			autoNum++
		}

		fontSize := 16.0
		var bold, italic, underline bool
		fg := defaultFg
		for _, r := range p.Runs {
			if strings.TrimSpace(r.Text) == "" {
				continue
			}
			if r.FontSizePt > 0 {
				fontSize = r.FontSizePt
			}
			bold = r.Bold
			italic = r.Italic
			underline = r.Underline
			if isValidHexColor(r.Color) {
				fg = r.Color
			}
			break
		}
		fontSize = math.Max(9.5, fontSize*scale)
		lineH := fontSize * 1.18 * (1.0 - clampRange(tb.LnSpcReduction, 0, 0.2))
		maxRunes := max(8, int(availW/(fontSize*0.52)))
		wrapped := defaultcover.WrapLines(txt, maxRunes, 6)
		for _, wl := range wrapped {
			allLines = append(allLines, visualLine{
				text:      wl,
				align:     p.Align,
				fontSize:  fontSize,
				bold:      bold,
				italic:    italic,
				underline: underline,
				color:     fg,
				lineH:     lineH,
			})
		}
	}
	if len(allLines) == 0 {
		return
	}

	totalH := 0.0
	for _, ln := range allLines {
		totalH += ln.lineH
	}
	usableH := math.Max(10, h-padT-padB)
	if totalH > usableH && totalH > 0 {
		shrink := math.Max(0.55, usableH/totalH)
		for i := range allLines {
			allLines[i].fontSize = math.Max(7.0, allLines[i].fontSize*shrink)
			allLines[i].lineH *= shrink
		}
		totalH *= shrink
	}
	startY := el.Y + padT
	if totalH < usableH {
		switch tb.VertAlign {
		case "middle":
			startY = el.Y + padT + (usableH-totalH)/2.0
		case "bottom":
			startY = el.Y + h - padB - totalH
		}
	}

	curY := startY
	for _, ln := range allLines {
		baseY := curY + ln.fontSize*0.86
		if baseY > el.Y+h+ln.fontSize {
			break
		}
		anchor := "start"
		x := el.X + padL
		switch ln.align {
		case "center":
			anchor = "middle"
			x = el.X + w/2.0
		case "right":
			anchor = "end"
			x = el.X + w - padR
		}
		fw := ""
		if ln.bold {
			fw = ` font-weight="700"`
		}
		fi := ""
		if ln.italic {
			fi = ` font-style="italic"`
		}
		td := ""
		if ln.underline {
			td = ` text-decoration="underline"`
		}
		fmt.Fprintf(out, `<text x="%.1f" y="%.1f" text-anchor="%s" font-family="system-ui,-apple-system,sans-serif" font-size="%.1f"%s%s%s fill="%s">%s</text>`,
			x, baseY, anchor, ln.fontSize, fw, fi, td, ln.color, defaultcover.EscapeXML(ln.text))
		curY += ln.lineH
	}
}

func (d *Deck) renderDeckImageTag(assetPath string, x, y, w, h float64, preserve string, maxBytes int) string {
	return d.renderDeckImageTagWithEffects(assetPath, x, y, w, h, preserve, maxBytes, nil)
}

func transcodeCoverRasterIfNeeded(mime string, data []byte) (string, []byte, bool) {
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml":
		return mime, data, true
	case "image/bmp", "image/tiff":
		var img image.Image
		var err error
		if mime == "image/bmp" {
			img, err = bmp.Decode(bytes.NewReader(data))
		} else {
			img, err = tiff.Decode(bytes.NewReader(data))
		}
		if err != nil || img == nil {
			if mime == "image/bmp" {
				return mime, data, true
			}
			return mime, nil, false
		}
		b := img.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 || int64(b.Dx())*int64(b.Dy()) > 16_000_000 {
			return mime, nil, false
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			return mime, nil, false
		}
		return "image/png", out.Bytes(), true
	default:
		return mime, nil, false
	}
}

func (d *Deck) renderDeckImageTagWithEffects(assetPath string, x, y, w, h float64, preserve string, maxBytes int, fx *BlipEffects) string {
	a := findDeckAsset(d, assetPath)
	if a == nil || len(a.Data) == 0 || len(a.Data) > maxBytes {
		return ""
	}
	mime := strings.ToLower(strings.TrimSpace(a.MediaType))
	if mime == "" || mime == "application/octet-stream" {
		mime = MediaTypeForExt(a.Path)
	}
	effMime, data, ok := transcodeCoverRasterIfNeeded(mime, a.Data)
	if !ok {
		return ""
	}
	mime = effMime
	if modMime, modData := applyBlipEffectsToImage(data, fx); len(modData) > 0 {
		mime = modMime
		data = modData
	}
	enc := base64.StdEncoding.EncodeToString(data)
	return fmt.Sprintf(`<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="data:%s;base64,%s" preserveAspectRatio="%s"/>`,
		x, y, w, h, html.EscapeString(mime), enc, preserve)
}

func (d *Deck) buildTiledBlipPattern(f *Fill, id string, defs *strings.Builder, maxBytes int) string {
	if f == nil || f.AssetPath == "" {
		return "none"
	}
	a := findDeckAsset(d, f.AssetPath)
	if a == nil || len(a.Data) == 0 || len(a.Data) > maxBytes {
		return "none"
	}
	mime := strings.ToLower(strings.TrimSpace(a.MediaType))
	if mime == "" || mime == "application/octet-stream" {
		mime = MediaTypeForExt(a.Path)
	}
	effMime, data, ok := transcodeCoverRasterIfNeeded(mime, a.Data)
	if !ok {
		return "none"
	}
	mime = effMime
	if modMime, modData := applyBlipEffectsToImage(data, f.BlipEffects); len(modData) > 0 {
		mime = modMime
		data = modData
	}
	enc := base64.StdEncoding.EncodeToString(data)
	if !f.Tile {
		fmt.Fprintf(defs, `<pattern id="%s" width="1" height="1" patternContentUnits="objectBoundingBox"><image x="0" y="0" width="1" height="1" href="data:%s;base64,%s" preserveAspectRatio="none"/></pattern>`,
			id, html.EscapeString(mime), enc)
		return "url(#" + id + ")"
	}
	wTile, hTile := 72.0, 72.0
	if cfg, _, err := decodeImageDimensions(data); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		wTile = float64(cfg.Width) * 0.75
		hTile = float64(cfg.Height) * 0.75
	}
	var tx, ty float64
	flipAttr := ""
	if f.TileSpec != nil {
		if f.TileSpec.Sx > 0 {
			wTile *= f.TileSpec.Sx
		}
		if f.TileSpec.Sy > 0 {
			hTile *= f.TileSpec.Sy
		}
		tx, ty = f.TileSpec.TxPt, f.TileSpec.TyPt
		switch f.TileSpec.Flip {
		case "x":
			flipAttr = fmt.Sprintf(` transform="translate(%.2f 0) scale(-1 1)"`, wTile)
		case "y":
			flipAttr = fmt.Sprintf(` transform="translate(0 %.2f) scale(1 -1)"`, hTile)
		case "xy":
			flipAttr = fmt.Sprintf(` transform="translate(%.2f %.2f) scale(-1 -1)"`, wTile, hTile)
		}
	}
	fmt.Fprintf(defs, `<pattern id="%s" x="%.2f" y="%.2f" width="%.2f" height="%.2f" patternUnits="userSpaceOnUse"><image x="0" y="0" width="%.2f" height="%.2f"%s href="data:%s;base64,%s" preserveAspectRatio="none"/></pattern>`,
		id, tx, ty, math.Max(1, wTile), math.Max(1, hTile), math.Max(1, wTile), math.Max(1, hTile), flipAttr, html.EscapeString(mime), enc)
	return "url(#" + id + ")"
}

func decodeImageDimensions(data []byte) (struct{ Width, Height int }, string, error) {
	if len(data) < 24 || !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
		return struct{ Width, Height int }{}, "", fmt.Errorf("not png")
	}
	w := int(data[16])<<24 | int(data[17])<<16 | int(data[18])<<8 | int(data[19])
	h := int(data[20])<<24 | int(data[21])<<16 | int(data[22])<<8 | int(data[23])
	return struct{ Width, Height int }{w, h}, "png", nil
}

func findDeckAsset(d *Deck, relPath string) *EmbeddedAsset {
	if d == nil || relPath == "" {
		return nil
	}
	clean := strings.TrimLeft(path.Clean(strings.ReplaceAll(relPath, "\\", "/")), "/")
	for i := range d.Assets {
		cand := strings.TrimLeft(path.Clean(strings.ReplaceAll(d.Assets[i].Path, "\\", "/")), "/")
		if strings.EqualFold(cand, clean) || strings.EqualFold(strings.TrimPrefix(cand, "ppt/"), clean) {
			return &d.Assets[i]
		}
	}
	return nil
}

func renderDeckTableSVG(out *strings.Builder, el Element) {
	tbl := el.Table
	if tbl == nil || len(tbl.Rows) == 0 || el.Width <= 0 || el.Height <= 0 {
		return
	}
	maxR := min(6, len(tbl.Rows))
	maxC := min(5, len(tbl.Rows[0].Cells))
	if maxC == 0 {
		return
	}
	rowH := el.Height / float64(maxR)
	colW := el.Width / float64(maxC)
	for ri := 0; ri < maxR; ri++ {
		ry := el.Y + float64(ri)*rowH
		bg := "#FFFFFF"
		if tbl.HeaderRow && ri == 0 {
			bg = "#EA580C"
		} else if ri%2 == 1 {
			bg = "#F8FAFC"
		}
		for ci := 0; ci < maxC; ci++ {
			cx := el.X + float64(ci)*colW
			cellBg := bg
			if ci < len(tbl.Rows[ri].Cells) && tbl.Rows[ri].Cells[ci].Fill != nil && isValidHexColor(tbl.Rows[ri].Cells[ci].Fill.Color) {
				cellBg = tbl.Rows[ri].Cells[ci].Fill.Color
			}
			fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="#CBD5E1" stroke-width="1"/>`,
				cx, ry, colW, rowH, cellBg)
		}
	}
}

func renderDeckChartSVG(out *strings.Builder, el Element) {
	if el.Width <= 0 || el.Height <= 0 || el.Chart == nil {
		return
	}
	fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="6" fill="#FFFFFF" fill-opacity="0.9" stroke="#CBD5E1" stroke-width="1.5"/>`,
		el.X, el.Y, el.Width, el.Height)
	switch el.Chart.ChartType {
	case "funnel":
		steps := 4
		stepH := (el.Height - 24) / float64(steps)
		for i := 0; i < steps; i++ {
			frac := 0.85 - float64(i)*0.16
			w := (el.Width - 24) * frac
			bx := el.X + (el.Width-w)*0.5
			by := el.Y + 12 + float64(i)*stepH
			fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#2563EB" fill-opacity="0.8"/>`,
				bx, by+1, w, math.Max(2, stepH-3))
		}
		return
	case "treemap":
		x0, y0 := el.X+12, el.Y+12
		iw, ih := math.Max(10, el.Width-24), math.Max(10, el.Height-24)
		fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#2563EB" fill-opacity="0.8"/>`, x0, y0, iw*0.55, ih)
		fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#0EA5E9" fill-opacity="0.8"/>`, x0+iw*0.57, y0, iw*0.43, ih*0.52)
		fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#14B8A6" fill-opacity="0.8"/>`, x0+iw*0.57, y0+ih*0.55, iw*0.43, ih*0.45)
		return
	case "sunburst":
		cx, cy := el.X+el.Width*0.5, el.Y+el.Height*0.5
		r := math.Max(6, math.Min(el.Width, el.Height)*0.34)
		fmt.Fprintf(out, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#2563EB" stroke-width="%.1f"/>`, cx, cy, r*0.72, r*0.4)
		fmt.Fprintf(out, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="#0EA5E9" fill-opacity="0.8"/>`, cx, cy, r*0.36)
		return
	}
	chartPalette := [6]string{"#EA580C", "#2563EB", "#16A34A", "#D97706", "#7C3AED", "#0EA5E9"}
	nCats := len(el.Chart.Categories)
	for _, s := range el.Chart.Series {
		if len(s.Values) > nCats {
			nCats = len(s.Values)
		}
	}
	if nCats <= 0 {
		nCats = 5
	}
	maxVal := 1.0
	for _, s := range el.Chart.Series {
		for _, v := range s.Values {
			if av := math.Abs(v); av > maxVal {
				maxVal = av
			}
		}
	}
	plotX, plotY := el.X+el.Width*0.12, el.Y+12
	plotW, plotH := math.Max(10, el.Width*0.76), math.Max(10, el.Height-24)
	slotW := plotW / float64(nCats)

	hasLineOverlay := false
	barCount := 0
	for si, s := range el.Chart.Series {
		st := s.SeriesType
		if st == "" {
			st = el.Chart.ChartType
		}
		if st == "line" || st == "scatter" {
			hasLineOverlay = true
			continue
		}
		barCount++
		_ = si
	}
	if barCount > 0 {
		bIdx := 0
		for si, s := range el.Chart.Series {
			st := s.SeriesType
			if st == "" {
				st = el.Chart.ChartType
			}
			if st == "line" || st == "scatter" {
				continue
			}
			serCol := chartPalette[si%len(chartPalette)]
			if isValidHexColor(s.Color) {
				serCol = s.Color
			}
			subW := (slotW * 0.78) / float64(barCount)
			for i := 0; i < nCats; i++ {
				v := 0.35 + 0.45*float64((i*2+1)%max(2, nCats))/float64(max(2, nCats))
				if i < len(s.Values) {
					v = math.Max(0.05, math.Abs(s.Values[i])/maxVal)
				}
				bh := plotH * v
				bx := plotX + float64(i)*slotW + slotW*0.11 + float64(bIdx)*subW
				by := plotY + plotH - bh
				col := serCol
				if i < len(s.PointColors) && isValidHexColor(s.PointColors[i]) {
					col = s.PointColors[i]
				} else if el.Chart.VaryColors {
					col = chartPalette[(i+si)%len(chartPalette)]
				}
				fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="%s" fill-opacity="0.85"/>`,
					bx, by, math.Max(2, subW-1), bh, col)
			}
			bIdx++
		}
	} else {
		for i := 0; i < min(5, nCats); i++ {
			frac := 0.35 + 0.45*float64((i*2+1)%max(2, nCats))/float64(max(2, nCats))
			bh := plotH * frac
			bx := plotX + float64(i)*slotW
			by := plotY + plotH - bh
			col := "#EA580C"
			if el.Chart.VaryColors {
				col = chartPalette[i%len(chartPalette)]
			}
			fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="%s" fill-opacity="0.8"/>`,
				bx+slotW*0.12, by, slotW*0.76, bh, col)
		}
	}
	if hasLineOverlay {
		for si, s := range el.Chart.Series {
			st := s.SeriesType
			if st == "" {
				st = el.Chart.ChartType
			}
			if st != "line" && st != "scatter" {
				continue
			}
			col := chartPalette[(si+1)%len(chartPalette)]
			if isValidHexColor(s.Color) {
				col = s.Color
			}
			var pts strings.Builder
			for i := 0; i < nCats && i < len(s.Values); i++ {
				px := plotX + float64(i)*slotW + slotW*0.5
				py := plotY + plotH*(1.0-clamp01(math.Abs(s.Values[i])/maxVal))
				if pts.Len() > 0 {
					pts.WriteByte(' ')
				}
				fmt.Fprintf(&pts, "%.1f,%.1f", px, py)
			}
			if pts.Len() > 0 {
				fmt.Fprintf(out, `<polyline fill="none" stroke="%s" stroke-width="2" points="%s"/>`, col, pts.String())
			}
		}
	}
}

func buildDeckFillAttr(f *Fill, id string, defs *strings.Builder) (attr string, isDark bool) {
	if f == nil || f.Kind == "" || f.Kind == "none" || f.Kind == "picture" {
		return "#FFFFFF", false
	}
	if f.Kind == "solid" && isValidHexColor(f.Color) && f.Opacity > 0.05 {
		return f.Color, hexLuminance(f.Color) < 0.45
	}
	if f.Kind == "pattern" {
		fg := f.Color
		if !isValidHexColor(fg) {
			fg = "#000000"
		}
		defs.WriteString(renderSVGPatternDef(id, f.PatternPreset, fg, f.PatternBgColor, f.Opacity))
		bgCand := f.PatternBgColor
		if !isValidHexColor(bgCand) {
			bgCand = fg
		}
		return "url(#" + id + ")", isValidHexColor(bgCand) && hexLuminance(bgCand) < 0.45
	}
	if (f.Kind == "linear" || f.Kind == "radial") && len(f.Stops) > 0 {
		if len(f.Stops) == 1 {
			c := f.Stops[0].Color
			if isValidHexColor(c) {
				return c, hexLuminance(c) < 0.45
			}
			return "#FFFFFF", false
		}
		val, _ := buildShapeFillSpec(f, id, defs)
		if val == "none" {
			return "#FFFFFF", false
		}
		return val, isValidHexColor(f.Stops[0].Color) && hexLuminance(f.Stops[0].Color) < 0.45
	}
	return "#FFFFFF", false
}

func buildShapeFillSpec(f *Fill, id string, defs *strings.Builder) (string, float64) {
	if f == nil || f.Kind == "" || f.Kind == "none" || f.Kind == "picture" {
		return "none", 0
	}
	if f.Kind == "solid" && isValidHexColor(f.Color) && f.Opacity > 0 {
		return f.Color, clamp01(f.Opacity)
	}
	if f.Kind == "pattern" {
		fg := f.Color
		if !isValidHexColor(fg) {
			fg = "#000000"
		}
		op := f.Opacity
		if op <= 0 {
			op = 1.0
		}
		defs.WriteString(renderSVGPatternDef(id, f.PatternPreset, fg, f.PatternBgColor, op))
		return "url(#" + id + ")", 1.0
	}
	if (f.Kind == "linear" || f.Kind == "radial") && len(f.Stops) > 0 {
		if len(f.Stops) == 1 {
			if isValidHexColor(f.Stops[0].Color) {
				return f.Stops[0].Color, clamp01(f.Stops[0].Opacity)
			}
			return "none", 0
		}
		if f.Kind == "radial" {
			if f.GradPath == "rect" || f.GradPath == "shape" {
				if dataURI := rasterPathGradientPNG(f); dataURI != "" {
					fmt.Fprintf(defs, `<pattern id="%s" width="1" height="1" patternContentUnits="objectBoundingBox"><image width="1" height="1" href="%s" preserveAspectRatio="none"/></pattern>`,
						id, dataURI)
					return "url(#" + id + ")", 1.0
				}
			}
			cx, cy := 50.0, 50.0
			if f.FillToRect != nil {
				cx = clamp01((f.FillToRect[0]+(1.0-f.FillToRect[2]))*0.5) * 100.0
				cy = clamp01((f.FillToRect[1]+(1.0-f.FillToRect[3]))*0.5) * 100.0
			}
			fmt.Fprintf(defs, `<radialGradient id="%s" cx="%.1f%%" cy="%.1f%%" r="70.7%%">`, id, cx, cy)
			for _, st := range f.Stops {
				if !isValidHexColor(st.Color) {
					continue
				}
				fmt.Fprintf(defs, `<stop offset="%.1f%%" stop-color="%s" stop-opacity="%.2f"/>`,
					st.Position*100.0, st.Color, clamp01(st.Opacity))
			}
			defs.WriteString(`</radialGradient>`)
			return "url(#" + id + ")", 1.0
		}
		rad := f.AngleDeg * math.Pi / 180.0
		dx := math.Cos(rad) * 50.0
		dy := math.Sin(rad) * 50.0
		spread := ""
		if f.GradFlip == "x" || f.GradFlip == "y" || f.GradFlip == "xy" {
			spread = ` spreadMethod="reflect"`
		}
		fmt.Fprintf(defs, `<linearGradient id="%s" x1="%.1f%%" y1="%.1f%%" x2="%.1f%%" y2="%.1f%%"%s>`,
			id, 50-dx, 50-dy, 50+dx, 50+dy, spread)
		for _, st := range f.Stops {
			if !isValidHexColor(st.Color) {
				continue
			}
			fmt.Fprintf(defs, `<stop offset="%.1f%%" stop-color="%s" stop-opacity="%.2f"/>`,
				st.Position*100.0, st.Color, clamp01(st.Opacity))
		}
		defs.WriteString(`</linearGradient>`)
		return "url(#" + id + ")", 1.0
	}
	return "none", 0
}

func buildEffectFilterDef(fx *EffectList, fallbackShadow *Shadow, s3 *Shape3D, baseID string, defs *strings.Builder) string {
	var sh *Shadow
	var inner *Shadow
	var glow *GlowEffect
	var soft *SoftEdgeEffect
	if fx != nil {
		sh = fx.OuterShadow
		if sh == nil && fx.PresetShadow != nil {
			rad := fx.PresetShadow.DirDeg * math.Pi / 180.0
			sh = &Shadow{
				Color:     fx.PresetShadow.Color,
				Opacity:   fx.PresetShadow.Opacity,
				OffsetXPt: fx.PresetShadow.DistPt * math.Cos(rad),
				OffsetYPt: fx.PresetShadow.DistPt * math.Sin(rad),
			}
		}
		inner = fx.InnerShadow
		glow = fx.Glow
		soft = fx.SoftEdge
	}
	if sh == nil {
		sh = fallbackShadow
	}
	if sh == nil && inner == nil && glow == nil && soft == nil && (s3 == nil || (s3.ExtrusionHPt <= 0 && s3.BevelTopType == "")) {
		return ""
	}
	fid := baseID + "-fx"
	var fb strings.Builder
	hasOp := false
	if soft != nil && soft.RadiusPt > 0 {
		fmt.Fprintf(&fb, `<feGaussianBlur in="SourceAlpha" stdDeviation="%.2f" result="softMask"/><feComposite in="SourceGraphic" in2="softMask" operator="in" result="softOut"/>`,
			soft.RadiusPt/3.0)
		hasOp = true
	}
	baseSrc := "SourceGraphic"
	if hasOp {
		baseSrc = "softOut"
	}
	if glow != nil && isValidHexColor(glow.Color) && glow.RadiusPt > 0 {
		fmt.Fprintf(&fb, `<feGaussianBlur in="SourceAlpha" stdDeviation="%.2f" result="glowBlur"/><feFlood flood-color="%s" flood-opacity="%.2f" result="glowClr"/><feComposite in="glowClr" in2="glowBlur" operator="in" result="glowOut"/><feMerge><feMergeNode in="glowOut"/><feMergeNode in="%s"/></feMerge>`,
			glow.RadiusPt/3.0, glow.Color, clamp01(glow.Opacity), baseSrc)
		hasOp = true
	} else if sh != nil && isValidHexColor(sh.Color) {
		fmt.Fprintf(&fb, `<feDropShadow dx="%.2f" dy="%.2f" stdDeviation="%.2f" flood-color="%s" flood-opacity="%.2f"/>`,
			sh.OffsetXPt, sh.OffsetYPt, math.Max(0, sh.BlurPt/3.0), sh.Color, clamp01(sh.Opacity))
		hasOp = true
	} else if inner != nil && isValidHexColor(inner.Color) {
		fmt.Fprintf(&fb, `<feOffset dx="%.2f" dy="%.2f" in="SourceAlpha" result="iOff"/><feGaussianBlur stdDeviation="%.2f" in="iOff" result="iBlur"/><feComposite in="SourceAlpha" in2="iBlur" operator="out" result="iMask"/><feFlood flood-color="%s" flood-opacity="%.2f" result="iClr"/><feComposite in="iClr" in2="iMask" operator="in" result="iShdw"/><feMerge><feMergeNode in="%s"/><feMergeNode in="iShdw"/></feMerge>`,
			inner.OffsetXPt, inner.OffsetYPt, math.Max(0.5, inner.BlurPt/3.0), inner.Color, clamp01(inner.Opacity), baseSrc)
		hasOp = true
	} else if s3 != nil && (s3.ExtrusionHPt > 0 || s3.BevelTopType != "") {
		extColor := "#334155"
		if isValidHexColor(s3.ExtrusionColor) {
			extColor = s3.ExtrusionColor
		}
		fmt.Fprintf(&fb, `<feDropShadow dx="2.0" dy="2.5" stdDeviation="0.5" flood-color="%s" flood-opacity="0.65"/>`, extColor)
		hasOp = true
	}
	if !hasOp {
		return ""
	}
	fmt.Fprintf(defs, `<filter id="%s" x="-35%%" y="-35%%" width="170%%" height="170%%">%s</filter>`, fid, fb.String())
	return fid
}

func compactSVGPath(d string) string {
	// Collapse redundant ".00" decimals and extra spaces in large DrawingML path data.
	d = strings.ReplaceAll(d, ".00 ", " ")
	d = strings.ReplaceAll(d, " , ", ",")
	return strings.Join(strings.Fields(d), " ")
}

func aspectRatioLabel(w, h float64) string {
	if w <= 0 || h <= 0 {
		return "16:9"
	}
	r := w / h
	switch {
	case math.Abs(r-(16.0/9.0)) < 0.08:
		return "16:9"
	case math.Abs(r-(4.0/3.0)) < 0.08:
		return "4:3"
	case math.Abs(r-(16.0/10.0)) < 0.08:
		return "16:10"
	default:
		return fmt.Sprintf("%.2f:1", r)
	}
}

func resolveSlidePreviewBg(bg *Fill) (hex string, isDark bool) {
	if bg == nil || bg.Kind == "" || bg.Kind == "none" || bg.Kind == "picture" {
		return "#FFFFFF", false
	}
	candidate := ""
	if bg.Kind == "solid" && bg.Color != "" && bg.Opacity > 0.05 {
		candidate = bg.Color
	} else if (bg.Kind == "linear" || bg.Kind == "radial") && len(bg.Stops) > 0 {
		candidate = bg.Stops[0].Color
	}
	if !isValidHexColor(candidate) {
		return "#FFFFFF", false
	}
	return candidate, hexLuminance(candidate) < 0.45
}

func isValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func adjustSVGSubPathFill(baseFill, mode string) string {
	switch mode {
	case "none":
		return "none"
	case "", "norm":
		return baseFill
	}
	if !isValidHexColor(baseFill) {
		return baseFill
	}
	r, g, b := parseHexRGB(strings.TrimPrefix(baseFill, "#"))
	adj := func(c uint8) uint8 {
		f := float64(c)
		switch mode {
		case "lighten":
			f = f + (255-f)*0.4
		case "lightenLess":
			f = f + (255-f)*0.2
		case "darken":
			f = f * 0.6
		case "darkenLess":
			f = f * 0.8
		}
		if f < 0 {
			return 0
		}
		if f > 255 {
			return 255
		}
		return uint8(math.Round(f))
	}
	return fmt.Sprintf("#%02X%02X%02X", adj(r), adj(g), adj(b))
}

func hexNibbleCover(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

func hexLuminance(hex string) float64 {
	if len(hex) < 7 {
		return 1.0
	}
	r0, ok0 := hexNibbleCover(hex[1])
	r1, ok1 := hexNibbleCover(hex[2])
	g0, ok2 := hexNibbleCover(hex[3])
	g1, ok3 := hexNibbleCover(hex[4])
	b0, ok4 := hexNibbleCover(hex[5])
	b1, ok5 := hexNibbleCover(hex[6])
	if !(ok0 && ok1 && ok2 && ok3 && ok4 && ok5) {
		return 1.0
	}
	r := float64(r0<<4|r1) / 255.0
	g := float64(g0<<4|g1) / 255.0
	b := float64(b0<<4|b1) / 255.0
	return 0.2126*r + 0.7152*g + 0.0722*b
}
