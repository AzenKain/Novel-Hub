package defaultcover

import (
	"fmt"
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CardTheme defines the color palette for a Craft engine document cover card.
type CardTheme struct {
	IDPrefix  string
	BgTop     string
	BgBottom  string
	HeaderBg  string
	BadgeBg   string
	BadgeText string
	SubColor  string
}

// CardSpec describes all content rendered into a 400x560 portrait document cover SVG.
type CardSpec struct {
	Theme        CardTheme
	Badge        string
	Title        string
	Subtitle     string
	SectionLabel string
	EngineFooter string
	BodySVG      string
}

// PreviewBlock represents one logical heading, paragraph, or table summary line in a document preview.
type PreviewBlock struct {
	Text      string
	IsHeading bool
	IsMuted   bool
}

// SanitizeText ensures valid UTF-8 and strips XML 1.0 illegal control characters.
func SanitizeText(s string) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if r == '\uFFFE' || r == '\uFFFF' {
			continue
		}
		if r < 0x20 {
			if r == '\t' || r == '\n' || r == '\r' {
				r = ' '
			} else {
				continue
			}
		}
		if unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

// EscapeXML sanitizes and XML-escapes text for safe SVG embedding.
func EscapeXML(s string) string {
	return html.EscapeString(SanitizeText(s))
}

// TruncateRunes truncates s to at most maxRunes runes, appending "..." if trimmed.
func TruncateRunes(s string, maxRunes int) string {
	s = SanitizeText(s)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return trimLineWithEllipsis(s, maxRunes)
}

// WrapLines splits s into at most maxLines lines, each at most maxRunesPerLine runes wide.
func WrapLines(s string, maxRunesPerLine, maxLines int) []string {
	s = SanitizeText(s)
	if s == "" || maxRunesPerLine <= 0 || maxLines <= 0 {
		return nil
	}
	lines := wrapText(s, maxRunesPerLine)
	if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
		return nil
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = trimLineWithEllipsis(lines[maxLines-1], maxRunesPerLine)
	}
	return lines
}

// RenderCard renders a unified 400x560 GridCraft-style portrait SVG document cover.
func RenderCard(spec CardSpec) []byte {
	prefix := SanitizeText(spec.Theme.IDPrefix)
	if prefix == "" {
		prefix = "dc"
	}

	badge := strings.ToUpper(TruncateRunes(spec.Badge, 10))
	if badge == "" {
		badge = "DOC"
	}
	badgeRunes := utf8.RuneCountInString(badge)
	badgeWidth := 66
	if badgeRunes > 4 {
		badgeWidth = min(136, max(66, badgeRunes*9+22))
	} else if badgeRunes < 3 {
		badgeWidth = 56
	}
	badgeCenterX := 44 + badgeWidth/2

	title := SanitizeText(spec.Title)
	if title == "" {
		title = "Document"
	}
	titleLines := WrapLines(title, 25, 2)
	if len(titleLines) == 0 {
		titleLines = []string{"Document"}
	}

	subtitle := TruncateRunes(spec.Subtitle, 44)
	sectionLabel := strings.ToUpper(TruncateRunes(spec.SectionLabel, 36))
	if sectionLabel == "" {
		sectionLabel = "DOCUMENT PREVIEW"
	}
	footer := TruncateRunes(spec.EngineFooter, 42)
	if footer == "" {
		footer = "NovelHub Document Engine"
	}

	var titleSVG strings.Builder
	subY := 124
	if len(titleLines) == 1 {
		fmt.Fprintf(&titleSVG,
			`<text x="44" y="96" font-family="system-ui,-apple-system,sans-serif" font-size="20" font-weight="700" fill="#FFFFFF">%s</text>`,
			EscapeXML(titleLines[0]))
	} else {
		fmt.Fprintf(&titleSVG,
			`<text x="44" y="88" font-family="system-ui,-apple-system,sans-serif" font-size="17" font-weight="700" fill="#FFFFFF">%s</text>`+
				`<text x="44" y="109" font-family="system-ui,-apple-system,sans-serif" font-size="17" font-weight="700" fill="#FFFFFF">%s</text>`,
			EscapeXML(titleLines[0]), EscapeXML(titleLines[1]))
		subY = 130
	}

	var subSVG string
	if subtitle != "" {
		subSVG = fmt.Sprintf(
			`<text x="44" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="12" fill="%s">%s</text>`,
			subY, html.EscapeString(spec.Theme.SubColor), EscapeXML(subtitle))
	}

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 560" width="400" height="560">
  <defs>
    <linearGradient id="%[1]s-bg" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%%" stop-color="%[2]s"/>
      <stop offset="100%%" stop-color="%[3]s"/>
    </linearGradient>
    <clipPath id="%[1]s-hdr-clip">
      <rect x="24" y="24" width="352" height="120" rx="12"/>
    </clipPath>
    <clipPath id="%[1]s-body-clip">
      <rect x="40" y="186" width="320" height="304"/>
    </clipPath>
  </defs>
  <rect width="400" height="560" rx="16" fill="url(#%[1]s-bg)"/>
  <rect x="24" y="24" width="352" height="512" rx="12" fill="#FFFFFF" opacity="0.97"/>
  <rect x="24" y="24" width="352" height="120" rx="12" fill="%[4]s"/>
  <rect x="24" y="128" width="352" height="16" fill="%[4]s"/>
  <g clip-path="url(#%[1]s-hdr-clip)">
    <rect x="44" y="42" width="%[5]d" height="24" rx="6" fill="%[6]s"/>
    <text x="%[7]d" y="58" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="12" font-weight="700" fill="%[8]s">%[9]s</text>
    %[10]s
    %[11]s
  </g>
  <text x="44" y="178" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="600" fill="#64748B">%[12]s</text>
  <g clip-path="url(#%[1]s-body-clip)">
    %[13]s
  </g>
  <text x="200" y="512" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="11" fill="#94A3B8">%[14]s</text>
</svg>`,
		html.EscapeString(prefix),
		html.EscapeString(spec.Theme.BgTop),
		html.EscapeString(spec.Theme.BgBottom),
		html.EscapeString(spec.Theme.HeaderBg),
		badgeWidth,
		html.EscapeString(spec.Theme.BadgeBg),
		badgeCenterX,
		html.EscapeString(spec.Theme.BadgeText),
		EscapeXML(badge),
		titleSVG.String(),
		subSVG,
		EscapeXML(sectionLabel),
		spec.BodySVG,
		EscapeXML(footer),
	)

	return []byte(svg)
}

// RenderSkeletonBody renders a clean paper preview card with subtle placeholder bars and status text.
func RenderSkeletonBody(accentBarColor, tintBg, tintText, label string) string {
	var b strings.Builder
	b.WriteString(`<rect x="44" y="194" width="312" height="284" rx="8" fill="#F8FAFC" stroke="#E2E8F0" stroke-width="1"/>`)
	fmt.Fprintf(&b, `<rect x="44" y="194" width="312" height="4" rx="2" fill="%s"/>`, html.EscapeString(accentBarColor))
	if label = SanitizeText(label); label != "" {
		fmt.Fprintf(&b, `<rect x="60" y="216" width="280" height="28" rx="6" fill="%s"/>`, html.EscapeString(tintBg))
		fmt.Fprintf(&b, `<text x="72" y="234" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="700" fill="%s">%s</text>`,
			html.EscapeString(tintText), EscapeXML(TruncateRunes(label, 34)))
	}
	widths := []int{268, 240, 280, 220, 260, 190}
	y := 264
	for _, w := range widths {
		fmt.Fprintf(&b, `<rect x="60" y="%d" width="%d" height="10" rx="4" fill="#E2E8F0"/>`, y, w)
		y += 28
	}
	return b.String()
}

// RenderDocumentPreviewBody renders clean, readable heading bands and wrapped text paragraphs inside a 312x284 paper inset.
func RenderDocumentPreviewBody(accentColor, tintBg, headingColor string, blocks []PreviewBlock, emptyLabel string) string {
	var items strings.Builder
	y := 214
	rendered := 0

	for _, blk := range blocks {
		txt := SanitizeText(blk.Text)
		if txt == "" {
			continue
		}

		if blk.IsHeading {
			lines := WrapLines(txt, 29, 2)
			if len(lines) == 0 {
				continue
			}
			boxH := len(lines)*16 + 10
			if y+boxH > 468 {
				break
			}
			fmt.Fprintf(&items, `<rect x="56" y="%d" width="288" height="%d" rx="4" fill="%s"/>`,
				y, boxH, html.EscapeString(tintBg))
			fmt.Fprintf(&items, `<rect x="56" y="%d" width="3" height="%d" rx="1.5" fill="%s"/>`,
				y, boxH, html.EscapeString(accentColor))
			for li, line := range lines {
				fmt.Fprintf(&items, `<text x="66" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="11.5" font-weight="700" fill="%s">%s</text>`,
					y+16+li*16, html.EscapeString(headingColor), EscapeXML(line))
			}
			y += boxH + 8
			rendered++
			continue
		}

		lines := WrapLines(txt, 40, 3)
		if len(lines) == 0 {
			continue
		}
		textFill := "#334155"
		if blk.IsMuted {
			textFill = "#64748B"
		}
		drawn := 0
		for _, line := range lines {
			if y+13 > 466 {
				break
			}
			fmt.Fprintf(&items, `<text x="58" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" fill="%s">%s</text>`,
				y+11, textFill, EscapeXML(line))
			y += 15
			drawn++
			rendered++
		}
		if drawn < len(lines) {
			break
		}
		y += 6
	}

	if rendered == 0 {
		return RenderSkeletonBody(accentColor, tintBg, headingColor, emptyLabel)
	}

	var out strings.Builder
	out.WriteString(`<rect x="44" y="194" width="312" height="284" rx="8" fill="#F8FAFC" stroke="#E2E8F0" stroke-width="1"/>`)
	fmt.Fprintf(&out, `<rect x="44" y="194" width="312" height="4" rx="2" fill="%s"/>`, html.EscapeString(accentColor))
	out.WriteString(items.String())
	return out.String()
}
