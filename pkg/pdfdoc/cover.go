package pdfdoc

import (
	"fmt"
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

// RenderCoverSVG generates a PDFCraft-styled crimson SVG document cover with Page 1 content preview.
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
	previewBlocks := collectPDFPreviewBlocks(d)
	emptyLabel := "PDF Document"
	if d.PageCount() > 0 {
		emptyLabel = fmt.Sprintf("Page 1 of %d", d.PageCount())
	}

	bodySVG := defaultcover.RenderDocumentPreviewBody("#DC2626", "#FEF2F2", "#991B1B", previewBlocks, emptyLabel)
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        pdfCoverTheme,
		Badge:        "PDF",
		Title:        resolvedTitle,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		EngineFooter: "NovelHub PDFCraft Engine",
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
		EngineFooter: "NovelHub PDFCraft Engine",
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

func collectPDFPreviewBlocks(d *Document) []defaultcover.PreviewBlock {
	const maxBlocks = 14
	var out []defaultcover.PreviewBlock

	maxScanPages := min(2, len(d.pages))
	for p := 0; p < maxScanPages && len(out) == 0; p++ {
		blocks, err := d.ExtractPageBlocks(p)
		if err != nil || len(blocks) == 0 {
			continue
		}
		for idx, blk := range blocks {
			txt := defaultcover.SanitizeText(blk.Text)
			if txt == "" {
				continue
			}
			isHeading := blk.Heading > 0 || (idx == 0 && blk.Bold && len([]rune(txt)) <= 70)
			if blk.IsBullet && !strings.HasPrefix(txt, "•") && !strings.HasPrefix(txt, "-") {
				txt = "• " + txt
			}
			out = append(out, defaultcover.PreviewBlock{
				Text:      txt,
				IsHeading: isHeading,
			})
			if len(out) >= maxBlocks {
				break
			}
		}
	}

	if len(out) == 0 {
		// Fall back to PDF bookmarks/outlines when Page 1 has no extractable text (e.g. vector curves).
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
	}
	return out
}
