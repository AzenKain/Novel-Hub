package deckdoc

import (
	"fmt"
	"html"
	"strconv"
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
		EngineFooter: "NovelHub DeckCraft Engine",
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
		EngineFooter: "NovelHub DeckCraft Engine",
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

	var b strings.Builder
	// Main Slide 1 miniature stage (312 x 176, 16:9 ratio).
	const (
		stageX = 44.0
		stageY = 194.0
		stageW = 312.0
		stageH = 176.0
	)
	slideW := d.SlideWidthPt
	slideH := d.SlideHeightPt
	if slideW <= 0 || slideH <= 0 {
		slideW, slideH = DefaultSlideWidthPt, DefaultSlideHeightPt
	}

	sl := d.Slides[0]
	bgHex, isDark := resolveSlidePreviewBg(sl.Background)

	b.WriteString(`<defs><clipPath id="dc-s1-clip"><rect x="44" y="194" width="312" height="176" rx="8"/></clipPath></defs>`)
	fmt.Fprintf(&b, `<rect x="44" y="194" width="312" height="176" rx="8" fill="%s" stroke="#CBD5E1" stroke-width="1"/>`, html.EscapeString(bgHex))
	b.WriteString(`<g clip-path="url(#dc-s1-clip)">`)

	// Subtle decorative vector shapes from Slide 1 scaled cleanly into the 312x176 stage.
	fmt.Fprintf(&b, `<svg x="44" y="194" width="312" height="176" viewBox="0 0 %.1f %.1f" preserveAspectRatio="xMidYMid slice">`, slideW, slideH)
	for _, el := range sl.Elements {
		if el.Kind != ElementShape || el.SVGPath == "" || el.Width <= 0 || el.Height <= 0 {
			continue
		}
		fillHex, fillOp := resolveElementPreviewFill(el.Fill)
		strokeHex := "none"
		sw := 0.0
		if el.Stroke != nil && el.Stroke.Color != "" && el.Stroke.Color != "none" && el.Stroke.Opacity > 0 {
			strokeHex = el.Stroke.Color
			sw = el.Stroke.WidthPt
		}
		if fillHex == "none" && strokeHex == "none" {
			continue
		}
		vw, vh := el.ViewBoxW, el.ViewBoxH
		if vw <= 0 {
			vw = el.Width
		}
		if vh <= 0 {
			vh = el.Height
		}
		// Keep accent shapes gentle so overlaid slide title/bullets stay legible.
		opAttr := ""
		if fillHex != "none" {
			effectiveOp := fillOp * 0.25
			if effectiveOp < 0.08 {
				effectiveOp = 0.08
			}
			opAttr = fmt.Sprintf(` fill-opacity="%.2f"`, effectiveOp)
		}
		fmt.Fprintf(&b, `<svg x="%.1f" y="%.1f" width="%.1f" height="%.1f" viewBox="0 0 %.1f %.1f" preserveAspectRatio="none"><path d="%s" fill="%s"%s stroke="%s" stroke-width="%.1f" stroke-opacity="0.35"/></svg>`,
			el.X, el.Y, el.Width, el.Height, vw, vh,
			html.EscapeString(el.SVGPath), html.EscapeString(fillHex), opAttr, html.EscapeString(strokeHex), sw)
	}
	b.WriteString(`</svg>`)

	// Accent top rule on Slide 1 stage
	b.WriteString(`<rect x="44" y="194" width="312" height="4" fill="#EA580C"/>`)

	titleFill := "#0F172A"
	bodyFill := "#475569"
	pillBg := "#FFF7ED"
	pillFg := "#9A3412"
	if isDark {
		titleFill = "#F8FAFC"
		bodyFill = "#CBD5E1"
		pillBg = "#431407"
		pillFg = "#FDBA74"
	}

	slideTitle, slideLines := collectSlidePreviewText(sl, fallbackTitle)
	fmt.Fprintf(&b, `<rect x="60" y="210" width="58" height="18" rx="4" fill="%s"/>`, pillBg)
	fmt.Fprintf(&b, `<text x="89" y="222" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="9" font-weight="700" fill="%s">SLIDE 1</text>`, pillFg)

	curY := 250
	for _, tl := range defaultcover.WrapLines(slideTitle, 26, 2) {
		fmt.Fprintf(&b, `<text x="60" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="14" font-weight="700" fill="%s">%s</text>`,
			curY, titleFill, defaultcover.EscapeXML(tl))
		curY += 18
	}
	curY += 4
	for _, bl := range slideLines {
		if curY > 356 {
			break
		}
		for _, wrapped := range defaultcover.WrapLines(bl, 38, 1) {
			if curY > 356 {
				break
			}
			fmt.Fprintf(&b, `<text x="60" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" fill="%s">%s</text>`,
				curY, bodyFill, defaultcover.EscapeXML(wrapped))
			curY += 15
		}
	}
	b.WriteString(`</g>`)

	// Filmstrip row of subsequent slides (y=384..456)
	stripY := 386
	if len(d.Slides) > 1 {
		maxCards := min(3, len(d.Slides)-1)
		const cardW = 98
		const gap = 9
		for i := 0; i < maxCards; i++ {
			slideIdx := i + 1
			x := 44 + i*(cardW+gap)
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="72" rx="6" fill="#F8FAFC" stroke="#E2E8F0" stroke-width="1"/>`,
				x, stripY, cardW)
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="3" rx="1.5" fill="#FB923C"/>`, x, stripY, cardW)
			label := fmt.Sprintf("SLIDE %d", slideIdx+1)
			if i == maxCards-1 && len(d.Slides) > 4 {
				label = fmt.Sprintf("+%d MORE", len(d.Slides)-3)
			}
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="8.5" font-weight="700" fill="#C2410C">%s</text>`,
				x+8, stripY+18, label)

			cardTitle := defaultcover.SanitizeText(d.Slides[slideIdx].Title)
			if cardTitle == "" {
				cardTitle, _ = collectSlidePreviewText(d.Slides[slideIdx], fmt.Sprintf("Slide %d", slideIdx+1))
			}
			titleWrapped := defaultcover.WrapLines(cardTitle, 13, 2)
			for li, line := range titleWrapped {
				fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="9.5" fill="#334155">%s</text>`,
					x+8, stripY+34+li*13, defaultcover.EscapeXML(line))
			}
		}
	} else {
		// Single-slide presentation summary footer inside preview area
		b.WriteString(`<rect x="44" y="386" width="312" height="72" rx="6" fill="#F8FAFC" stroke="#E2E8F0" stroke-width="1"/>`)
		notes := defaultcover.SanitizeText(sl.Notes)
		if notes == "" {
			notes = fmt.Sprintf("Single-slide deck · %.0f × %.0f pt", slideW, slideH)
		}
		b.WriteString(`<text x="56" y="404" font-family="system-ui,-apple-system,sans-serif" font-size="9" font-weight="700" fill="#C2410C">OVERVIEW</text>`)
		for li, line := range defaultcover.WrapLines(notes, 38, 2) {
			fmt.Fprintf(&b, `<text x="56" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" fill="#475569">%s</text>`,
				422+li*15, defaultcover.EscapeXML(line))
		}
	}

	// Subtle slide dimensions meta strip at bottom of preview
	fmt.Fprintf(&b, `<text x="44" y="476" font-family="system-ui,-apple-system,sans-serif" font-size="10" fill="#94A3B8">Canvas: %.0f × %.0f pt</text>`,
		slideW, slideH)

	return b.String()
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

func resolveElementPreviewFill(f *Fill) (string, float64) {
	if f == nil || f.Kind == "none" || f.Kind == "picture" {
		return "none", 0
	}
	if f.Kind == "solid" && isValidHexColor(f.Color) && f.Opacity > 0 {
		return f.Color, f.Opacity
	}
	if (f.Kind == "linear" || f.Kind == "radial") && len(f.Stops) > 0 && isValidHexColor(f.Stops[0].Color) {
		return f.Stops[0].Color, f.Stops[0].Opacity
	}
	return "none", 0
}

func isValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

func hexLuminance(hex string) float64 {
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 1.0
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func collectSlidePreviewText(sl Slide, fallbackTitle string) (title string, lines []string) {
	title = defaultcover.SanitizeText(sl.Title)
	seen := make(map[string]bool)
	if title != "" {
		seen[strings.ToLower(title)] = true
	}

	for _, el := range sl.Elements {
		if el.Text != nil {
			for _, p := range el.Text.Paragraphs {
				txt := defaultcover.SanitizeText(paragraphPlainText(p))
				if txt == "" {
					continue
				}
				low := strings.ToLower(txt)
				if seen[low] {
					continue
				}
				seen[low] = true
				if title == "" {
					title = txt
					continue
				}
				if p.BulletType == "char" && p.BulletChar != "" {
					txt = p.BulletChar + " " + txt
				} else if p.BulletType == "auto" {
					txt = "• " + txt
				}
				lines = append(lines, txt)
				if len(lines) >= 4 {
					break
				}
			}
		} else if el.Kind == ElementChart && el.Chart != nil {
			label := "Chart"
			if t := defaultcover.SanitizeText(el.Chart.Title); t != "" {
				label = "Chart: " + t
			}
			if !seen[strings.ToLower(label)] {
				seen[strings.ToLower(label)] = true
				lines = append(lines, label)
			}
		} else if el.Kind == ElementTable && el.Table != nil && len(el.Table.Rows) > 0 {
			label := fmt.Sprintf("Table (%d rows)", len(el.Table.Rows))
			if !seen[strings.ToLower(label)] {
				seen[strings.ToLower(label)] = true
				lines = append(lines, label)
			}
		}
		if len(lines) >= 4 {
			break
		}
	}

	if title == "" {
		title = defaultcover.SanitizeText(fallbackTitle)
	}
	if title == "" {
		title = fmt.Sprintf("Slide %d", max(1, sl.Number))
	}
	return title, lines
}
