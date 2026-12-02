package deckdoc

import (
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"path"
	"strings"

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
	if sl.Background != nil && sl.Background.Kind == "picture" && sl.Background.AssetPath != "" {
		if imgTag := d.renderDeckImageTag(sl.Background.AssetPath, 0, 0, slideW, slideH, "xMidYMid slice", 250*1024); imgTag != "" {
			stage.WriteString(imgTag)
		}
	}

	// Render Slide 1 elements in real Z-order at their exact slide coordinates.
	const maxShapePathBytes = 42_000
	pathBytes := 0
	gradCounter := 0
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
				hasFill := el.Fill != nil && ((el.Fill.Kind == "solid" && el.Fill.Opacity > 0) || ((el.Fill.Kind == "linear" || el.Fill.Kind == "radial") && len(el.Fill.Stops) > 0))
				hasStroke := el.Stroke != nil && el.Stroke.Color != "" && el.Stroke.Color != "none" && el.Stroke.WidthPt > 0 && el.Stroke.Opacity > 0
				if hasFill || hasStroke {
					compact := compactSVGPath(el.SVGPath)
					important := (el.Width*el.Height > 6000) || (el.Fill != nil && len(el.Fill.Stops) > 1) || el.Text != nil
					if pathBytes+len(compact) <= maxShapePathBytes || (important && len(compact) <= 28_000 && pathBytes+len(compact) <= maxShapePathBytes+20_000) {
						gradCounter++
						fillID := fmt.Sprintf("dc-ef-%d", gradCounter)
						fillVal, fillOp := buildShapeFillSpec(el.Fill, fillID, &defs)
						opAttr := ""
						if fillVal != "none" && fillOp > 0 && fillOp < 0.99 {
							opAttr = fmt.Sprintf(` fill-opacity="%.2f"`, fillOp)
						}
						if el.Opacity > 0 && el.Opacity < 0.99 && opAttr == "" {
							opAttr = fmt.Sprintf(` fill-opacity="%.2f"`, el.Opacity)
						}
						strokeAttr := ""
						if hasStroke {
							strokeAttr = fmt.Sprintf(` stroke="%s" stroke-width="%.1f"`, html.EscapeString(el.Stroke.Color), math.Max(0.5, el.Stroke.WidthPt))
							if el.Stroke.Opacity > 0 && el.Stroke.Opacity < 0.99 {
								strokeAttr += fmt.Sprintf(` stroke-opacity="%.2f"`, el.Stroke.Opacity)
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
						fmt.Fprintf(&stage, `<g transform="translate(%.1f %.1f) scale(%.4f %.4f)"><path d="%s" fill="%s"%s%s/></g>`,
							el.X, el.Y, sx, sy, html.EscapeString(compact), fillVal, opAttr, strokeAttr)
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
		lineH := fontSize * 1.18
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
	startY := el.Y + padT
	usableH := math.Max(10, h-padT-padB)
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
	a := findDeckAsset(d, assetPath)
	if a == nil || len(a.Data) == 0 || len(a.Data) > maxBytes {
		return ""
	}
	mime := strings.ToLower(strings.TrimSpace(a.MediaType))
	if mime == "" || mime == "application/octet-stream" {
		mime = MediaTypeForExt(a.Path)
	}
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return ""
	}
	enc := base64.StdEncoding.EncodeToString(a.Data)
	return fmt.Sprintf(`<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="data:%s;base64,%s" preserveAspectRatio="%s"/>`,
		x, y, w, h, html.EscapeString(mime), enc, preserve)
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
	bars := 5
	if len(el.Chart.Categories) > 0 && len(el.Chart.Categories) < bars {
		bars = len(el.Chart.Categories)
	}
	bw := (el.Width * 0.72) / float64(max(1, bars))
	for i := 0; i < bars; i++ {
		frac := 0.35 + 0.45*float64((i*2+1)%max(2, bars))/float64(max(2, bars))
		bh := (el.Height - 28) * frac
		bx := el.X + el.Width*0.14 + float64(i)*bw
		by := el.Y + el.Height - 12 - bh
		fmt.Fprintf(out, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#EA580C" fill-opacity="0.8"/>`,
			bx+bw*0.12, by, bw*0.76, bh)
	}
}

func buildDeckFillAttr(f *Fill, id string, defs *strings.Builder) (attr string, isDark bool) {
	if f == nil || f.Kind == "" || f.Kind == "none" || f.Kind == "picture" {
		return "#FFFFFF", false
	}
	if f.Kind == "solid" && isValidHexColor(f.Color) && f.Opacity > 0.05 {
		return f.Color, hexLuminance(f.Color) < 0.45
	}
	if (f.Kind == "linear" || f.Kind == "radial") && len(f.Stops) > 0 {
		if len(f.Stops) == 1 || f.Kind == "radial" {
			c := f.Stops[0].Color
			if isValidHexColor(c) {
				return c, hexLuminance(c) < 0.45
			}
			return "#FFFFFF", false
		}
		rad := f.AngleDeg * math.Pi / 180.0
		dx := math.Cos(rad) * 50.0
		dy := math.Sin(rad) * 50.0
		fmt.Fprintf(defs, `<linearGradient id="%s" x1="%.1f%%" y1="%.1f%%" x2="%.1f%%" y2="%.1f%%">`,
			id, 50-dx, 50-dy, 50+dx, 50+dy)
		for _, st := range f.Stops {
			if !isValidHexColor(st.Color) {
				continue
			}
			fmt.Fprintf(defs, `<stop offset="%.1f%%" stop-color="%s" stop-opacity="%.2f"/>`,
				st.Position*100.0, st.Color, clamp01(st.Opacity))
		}
		defs.WriteString(`</linearGradient>`)
		return "url(#" + id + ")", hexLuminance(f.Stops[0].Color) < 0.45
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
	if (f.Kind == "linear" || f.Kind == "radial") && len(f.Stops) > 0 {
		if len(f.Stops) == 1 {
			if isValidHexColor(f.Stops[0].Color) {
				return f.Stops[0].Color, clamp01(f.Stops[0].Opacity)
			}
			return "none", 0
		}
		rad := f.AngleDeg * math.Pi / 180.0
		dx := math.Cos(rad) * 50.0
		dy := math.Sin(rad) * 50.0
		fmt.Fprintf(defs, `<linearGradient id="%s" x1="%.1f%%" y1="%.1f%%" x2="%.1f%%" y2="%.1f%%">`,
			id, 50-dx, 50-dy, 50+dx, 50+dy)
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
