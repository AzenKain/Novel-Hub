package pdfdoc

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"novelhub/pkg/ebookparse/defaultcover"
)

var pdfCoverTheme = defaultcover.CardTheme{
	IDPrefix:  "pc",
	BgTop:     "#B91C1C",
	BgBottom:  "#7F1D1D",
	HeaderBg:  "#B91C1C",
	BadgeBg:   "#FCA5A5",
	BadgeText: "#450A0A",
	SubColor:  "#FECACA",
}

// RenderCoverSVG generates a PDFCraft-styled crimson SVG document cover with miniature Page 1 layout preview.
func (d *Document) RenderCoverSVG(title, author string) []byte {
	if d == nil {
		return RenderFallbackCoverSVG(title, author)
	}

	pdfMeta := d.Metadata()
	resolvedTitle := strings.TrimSpace(title)
	if resolvedTitle == "" {
		resolvedTitle = strings.TrimSpace(pdfMeta.Title)
	}
	if resolvedTitle == "" {
		resolvedTitle = "PDF Document"
	}

	resolvedAuthor := strings.TrimSpace(author)
	if resolvedAuthor == "" {
		resolvedAuthor = strings.TrimSpace(pdfMeta.Author)
	}

	sub := buildPDFSubtitle(d.PageCount(), resolvedAuthor)
	bodySVG := renderPDFPage1Body(d)

	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        pdfCoverTheme,
		Badge:        "PDF",
		Title:        resolvedTitle,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		BodySVG:      bodySVG,
	})
}

// RenderFallbackCoverSVG generates a PDFCraft crimson cover when a PDF cannot be opened or decrypted.
func RenderFallbackCoverSVG(title, author string) []byte {
	sub := strings.TrimSpace(author)
	if sub == "" {
		sub = "PDF document"
	}
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        pdfCoverTheme,
		Badge:        "PDF",
		Title:        title,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		BodySVG:      defaultcover.RenderSkeletonBody("#DC2626", "#FEF2F2", "#991B1B", "PDF Document"),
	})
}

// FirstPageTextLength returns the approximate character count of extracted prose on Page 1.
func (d *Document) FirstPageTextLength() int {
	if d == nil || len(d.pages) == 0 {
		return 0
	}
	blocks, err := d.ExtractPageBlocks(0)
	if err != nil {
		return 0
	}
	total := 0
	for _, blk := range blocks {
		total += utf8.RuneCountInString(strings.TrimSpace(blk.Text))
	}
	return total
}

func renderPDFPage1Body(d *Document) string {
	var blocks []Block
	pageIdx := 0
	for p := 0; p < min(2, len(d.pages)); p++ {
		if b, err := d.ExtractPageBlocks(p); err == nil && len(b) > 0 {
			blocks = b
			pageIdx = p
			break
		}
	}

	if len(blocks) == 0 {
		outlines := collectPDFOutlineBlocks(d)
		emptyLabel := "PDF Document"
		if d.PageCount() > 0 {
			emptyLabel = fmt.Sprintf("Page 1 of %d", d.PageCount())
		}
		return defaultcover.RenderDocumentPreviewBody("#DC2626", "#FEF2F2", "#991B1B", outlines, emptyLabel)
	}

	pageW, pageH := d.PageSize(pageIdx)
	var pageContent strings.Builder

	for _, blk := range blocks {
		txt := defaultcover.SanitizeText(blk.Text)
		if txt == "" {
			continue
		}
		if blk.IsBullet && !strings.HasPrefix(txt, "•") && !strings.HasPrefix(txt, "-") {
			txt = "• " + txt
		}

		x0 := math.Max(8.0, math.Min(blk.Rect[0], pageW-36))
		boxW := blk.Rect[2] - x0
		if boxW < 24 {
			boxW = pageW - x0 - 14
		}

		rawSize := blk.FontSize
		if rawSize <= 0 {
			rawSize = 10.0
		}
		drawSize := math.Max(8.2, rawSize)
		boxH := blk.Rect[3] - blk.Rect[1]

		fill := "#334155"
		fw := ""
		if blk.Bold || blk.Heading > 0 {
			fill = "#0F172A"
			fw = ` font-weight="700"`
		}
		if blk.Heading == 1 {
			fill = "#991B1B"
		}
		fi := ""
		if blk.Italic {
			fi = ` font-style="italic"`
		}

		// Subtle horizontal rule beneath major section headings on dense resumes/papers.
		if blk.Heading > 0 && blk.Rect[0] < pageW*0.25 && boxH < rawSize*2.0 && rawSize >= 8.0 {
			ruleY := clampFloat(pageH-blk.Rect[1]+2.5, 4, pageH-4)
			if blk.Heading <= 2 || strings.ToUpper(txt) == txt {
				fmt.Fprintf(&pageContent, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#E2E8F0" stroke-width="0.9"/>`,
					x0, ruleY, math.Min(pageW-x0, x0+pageW*0.86), ruleY)
			}
		}

		if boxH <= math.Max(rawSize, drawSize)*1.8 {
			// Single visual row — keep exact 2D column position (e.g. left title + right date on same row).
			baseY := clampFloat(pageH-blk.Rect[1]-rawSize*0.12, drawSize+3, pageH-5)
			maxRunes := max(6, int(boxW/(drawSize*0.48))+4)
			line := defaultcover.TruncateRunes(txt, maxRunes)
			fmt.Fprintf(&pageContent,
				`<text x="%.1f" y="%.1f" font-family="system-ui,-apple-system,sans-serif" font-size="%.1f"%s%s fill="%s">%s</text>`,
				x0, baseY, drawSize, fw, fi, fill, defaultcover.EscapeXML(line))
			continue
		}

		// Multi-line reflowed paragraph within its PDF column/box width.
		lineH := drawSize * 1.25
		maxLines := max(2, int((boxH+drawSize*0.5)/lineH)+1)
		maxRunes := max(14, int(boxW/(drawSize*0.50)))
		lines := defaultcover.WrapLines(txt, maxRunes, maxLines)
		topY := pageH - blk.Rect[3]
		for li, line := range lines {
			baseY := topY + drawSize*0.88 + float64(li)*lineH
			if baseY > pageH-5 {
				break
			}
			fmt.Fprintf(&pageContent,
				`<text x="%.1f" y="%.1f" font-family="system-ui,-apple-system,sans-serif" font-size="%.1f"%s%s fill="%s">%s</text>`,
				x0, clampFloat(baseY, drawSize+2, pageH-5), drawSize, fw, fi, fill, defaultcover.EscapeXML(line))
		}
	}

	var out strings.Builder
	out.WriteString(`<rect x="44" y="194" width="312" height="320" rx="8" fill="#FFFFFF" stroke="#CBD5E1" stroke-width="1"/>`)
	out.WriteString(`<rect x="44" y="194" width="312" height="4" rx="2" fill="#DC2626"/>`)
	fmt.Fprintf(&out, `<svg x="48" y="200" width="304" height="310" viewBox="0 0 %.1f %.1f" preserveAspectRatio="xMidYMin meet">`,
		pageW, pageH)
	out.WriteString(pageContent.String())
	out.WriteString(`</svg>`)
	return out.String()
}

func collectPDFOutlineBlocks(d *Document) []defaultcover.PreviewBlock {
	var out []defaultcover.PreviewBlock
	for _, item := range d.Outlines() {
		t := defaultcover.SanitizeText(item.Title)
		if t == "" {
			continue
		}
		label := t
		if item.PageIndex >= 0 {
			label = fmt.Sprintf("%s (p. %d)", t, item.PageIndex+1)
		}
		out = append(out, defaultcover.PreviewBlock{
			Text:      label,
			IsHeading: len(out) == 0,
		})
		if len(out) >= 10 {
			break
		}
	}
	return out
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func buildPDFSubtitle(pageCount int, author string) string {
	var parts []string
	if pageCount > 0 {
		unit := "pages"
		if pageCount == 1 {
			unit = "page"
		}
		parts = append(parts, fmt.Sprintf("%d %s", pageCount, unit))
	}
	if author != "" {
		parts = append(parts, defaultcover.TruncateRunes(author, 22))
	}
	if len(parts) == 0 {
		return "PDF document"
	}
	return strings.Join(parts, " · ")
}
