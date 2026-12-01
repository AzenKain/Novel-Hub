package worddoc

import (
	"fmt"
	"strings"

	"novelhub/pkg/ebookparse/defaultcover"
)

var wordCoverTheme = defaultcover.CardTheme{
	IDPrefix:  "wc",
	BgTop:     "#1D4ED8",
	BgBottom:  "#1E3A8A",
	HeaderBg:  "#1D4ED8",
	BadgeBg:   "#60A5FA",
	BadgeText: "#0F172A",
	SubColor:  "#BFDBFE",
}

// RenderCoverSVG generates a WordCraft-styled blue SVG document cover with opening document preview.
func (d *Document) RenderCoverSVG() []byte {
	return d.RenderCoverSVGWithMeta("", "", "")
}

// RenderCoverSVGWithMeta generates a WordCraft-styled blue SVG document cover using resolved format/title/author metadata.
func (d *Document) RenderCoverSVGWithMeta(format, title, author string) []byte {
	if d == nil {
		return RenderFallbackCoverSVG(format, title, author)
	}

	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = strings.ToUpper(strings.TrimSpace(string(d.Format)))
	}
	if badge == "" {
		badge = "DOCX"
	}

	resolvedTitle := strings.TrimSpace(title)
	if resolvedTitle == "" {
		resolvedTitle = strings.TrimSpace(d.Metadata.Title)
	}
	if resolvedTitle == "" {
		resolvedTitle = "Document"
	}

	resolvedAuthor := strings.TrimSpace(author)
	if resolvedAuthor == "" {
		resolvedAuthor = strings.TrimSpace(d.Metadata.Author)
	}

	wordCount, h1Count, previewBlocks := collectWordCoverStats(d)
	sub := buildWordSubtitle(resolvedAuthor, h1Count, wordCount)

	bodySVG := defaultcover.RenderDocumentPreviewBody("#2563EB", "#EFF6FF", "#1E3A8A", previewBlocks, "Document")
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        wordCoverTheme,
		Badge:        badge,
		Title:        resolvedTitle,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		EngineFooter: "NovelHub WordCraft Engine",
		BodySVG:      bodySVG,
	})
}

// RenderFallbackCoverSVG generates a WordCraft-styled blue fallback cover when a Word document cannot be parsed.
func RenderFallbackCoverSVG(format, title, author string) []byte {
	badge := strings.ToUpper(strings.TrimSpace(format))
	if badge == "" {
		badge = "DOCX"
	}
	sub := strings.TrimSpace(author)
	if sub == "" {
		sub = "Word document"
	}
	return defaultcover.RenderCard(defaultcover.CardSpec{
		Theme:        wordCoverTheme,
		Badge:        badge,
		Title:        title,
		Subtitle:     sub,
		SectionLabel: "DOCUMENT PREVIEW",
		EngineFooter: "NovelHub WordCraft Engine",
		BodySVG:      defaultcover.RenderSkeletonBody("#2563EB", "#EFF6FF", "#1E3A8A", "Document"),
	})
}

func collectWordCoverStats(d *Document) (wordCount int, h1Count int, preview []defaultcover.PreviewBlock) {
	const maxPreviewBlocks = 14
	tracker := newListTracker(d)

	for _, blk := range d.Blocks {
		switch blk.Kind {
		case BlockParagraph:
			if blk.Paragraph == nil {
				continue
			}
			plain := strings.TrimSpace(paragraphPlainText(blk.Paragraph))
			if plain == "" {
				continue
			}
			wordCount += len(strings.Fields(plain))

			rp := ResolveParagraph(d, blk.Paragraph)
			if rp.HeadingLevel == 1 && !rp.IsTitle && !blk.Paragraph.InTOC {
				h1Count++
			}
			if len(preview) >= maxPreviewBlocks || blk.Paragraph.InTOC {
				continue
			}
			txt := plain
			if rp.ListNumID != nil && *rp.ListNumID > 0 {
				marker, _ := tracker.nextMarkerWithCount(*rp.ListNumID, rp.ListLevel)
				if marker != "" {
					txt = marker + " " + txt
				}
			}
			preview = append(preview, defaultcover.PreviewBlock{
				Text:      txt,
				IsHeading: rp.HeadingLevel > 0 || rp.IsTitle,
			})

		case BlockTable:
			if blk.Table == nil || len(blk.Table.Rows) == 0 {
				continue
			}
			for _, row := range blk.Table.Rows {
				for _, cell := range row.Cells {
					if cell.VMerge == "continue" {
						continue
					}
					t := cellPlainText(d, &cell)
					if t != "" {
						wordCount += len(strings.Fields(t))
					}
				}
			}
			if len(preview) < maxPreviewBlocks {
				var rowSnippets []string
				for _, cell := range blk.Table.Rows[0].Cells {
					if t := strings.TrimSpace(cellPlainText(d, &cell)); t != "" {
						rowSnippets = append(rowSnippets, defaultcover.TruncateRunes(t, 16))
						if len(rowSnippets) >= 3 {
							break
						}
					}
				}
				label := fmt.Sprintf("Table · %d rows", len(blk.Table.Rows))
				if len(rowSnippets) > 0 {
					label = strings.Join(rowSnippets, " | ")
				}
				preview = append(preview, defaultcover.PreviewBlock{
					Text:    label,
					IsMuted: true,
				})
			}
		}
	}
	return wordCount, h1Count, preview
}

func buildWordSubtitle(author string, h1Count, wordCount int) string {
	var parts []string
	if author != "" {
		parts = append(parts, defaultcover.TruncateRunes(author, 20))
	}
	if h1Count > 1 {
		parts = append(parts, fmt.Sprintf("%d sections", h1Count))
	}
	if wordCount > 0 {
		parts = append(parts, formatWordCount(wordCount))
	}
	if len(parts) == 0 {
		return "Word document"
	}
	return strings.Join(parts, " · ")
}

func formatWordCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1fk words", float64(n)/1000.0)
	}
	if n == 1 {
		return "1 word"
	}
	return fmt.Sprintf("%d words", n)
}
