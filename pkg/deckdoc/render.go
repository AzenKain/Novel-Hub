package deckdoc

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// ToRenderDTO produces a JSON-ready presentation DTO with resolved asset URLs for FE DeckReader.
func (d *Deck) ToRenderDTO(assetURLPrefix string, fileID string) *RenderDeckDTO {
	if d == nil {
		return nil
	}
	resolveURL := func(assetPath string) string {
		if assetPath == "" {
			return ""
		}
		clean := strings.TrimLeft(filepath.ToSlash(assetPath), "/")
		parts := strings.Split(clean, "/")
		for i, seg := range parts {
			parts[i] = url.PathEscape(seg)
		}
		u := strings.TrimRight(assetURLPrefix, "/") + "/" + strings.Join(parts, "/")
		if fileID != "" {
			u += "?file_id=" + url.QueryEscape(fileID)
		}
		return u
	}

	var resolveFill func(f *Fill) *Fill
	resolveFill = func(f *Fill) *Fill {
		if f == nil {
			return nil
		}
		cp := *f
		if len(f.Stops) > 0 {
			cp.Stops = append([]GradientStop(nil), f.Stops...)
		}
		if cp.AssetPath != "" {
			cp.AssetURL = resolveURL(cp.AssetPath)
		}
		return &cp
	}

	var mapElem func(el Element) Element
	mapElem = func(el Element) Element {
		cp := el
		cp.Fill = resolveFill(el.Fill)
		if cp.AssetPath != "" {
			cp.AssetURL = resolveURL(cp.AssetPath)
		}
		if el.Table != nil {
			tbl := *el.Table
			tbl.ColWidthsPt = append([]float64(nil), el.Table.ColWidthsPt...)
			tbl.Rows = make([]TableRow, len(el.Table.Rows))
			for ri, r := range el.Table.Rows {
				rc := TableRow{HeightPt: r.HeightPt, Cells: make([]TableCell, len(r.Cells))}
				for ci, c := range r.Cells {
					cc := c
					cc.Fill = resolveFill(c.Fill)
					rc.Cells[ci] = cc
				}
				tbl.Rows[ri] = rc
			}
			cp.Table = &tbl
		}
		return cp
	}

	slides := make([]Slide, len(d.Slides))
	for i, s := range d.Slides {
		sc := s
		sc.Background = resolveFill(s.Background)
		sc.Elements = make([]Element, len(s.Elements))
		for j, el := range s.Elements {
			sc.Elements[j] = mapElem(el)
		}
		slides[i] = sc
	}

	return &RenderDeckDTO{
		Format:        d.Format,
		Metadata:      d.Metadata,
		SlideWidthPt:  d.SlideWidthPt,
		SlideHeightPt: d.SlideHeightPt,
		SlideCount:    len(slides),
		Slides:        slides,
	}
}

// RenderSlideHTML renders a single slide to semantic HTML (used by OPDS/search/EPUB conversion fallback).
func (d *Deck) RenderSlideHTML(slideIdx int, opts RenderOptions) string {
	if d == nil || slideIdx < 0 || slideIdx >= len(d.Slides) {
		return `<article class="deckdoc-slide"><p>Slide not found.</p></article>`
	}
	sl := d.Slides[slideIdx]
	var out strings.Builder
	out.WriteString(`<article class="deckdoc-slide novelhub-presentation-slide">`)

	if len(sl.Elements) == 0 && sl.Notes == "" {
		out.WriteString(`<p>(Blank slide)</p></article>`)
		return out.String()
	}

	for _, el := range sl.Elements {
		renderElementHTML(&out, el, opts)
	}

	if opts.IncludeNotes && strings.TrimSpace(sl.Notes) != "" {
		out.WriteString(`<aside class="deckdoc-notes"><hr /><p><strong>Speaker Notes:</strong> `)
		out.WriteString(html.EscapeString(sl.Notes))
		out.WriteString(`</p></aside>`)
	}
	out.WriteString(`</article>`)
	return out.String()
}

func renderElementHTML(out *strings.Builder, el Element, opts RenderOptions) {
	switch el.Kind {
	case ElementPicture:
		if el.AssetPath != "" {
			src := resolveHTMLAssetSrc(el.AssetPath, opts)
			alt := html.EscapeString(el.AltText)
			out.WriteString(`<p><img src="`)
			out.WriteString(html.EscapeString(src))
			out.WriteString(`" alt="`)
			out.WriteString(alt)
			out.WriteString(`" /></p>`)
		}
	case ElementMedia:
		if el.AssetPath != "" {
			src := resolveHTMLAssetSrc(el.AssetPath, opts)
			switch el.MediaKind {
			case "audio":
				out.WriteString(`<p><audio controls preload="metadata" src="`)
				out.WriteString(html.EscapeString(src))
				out.WriteString(`"></audio></p>`)
			case "video":
				out.WriteString(`<p><video controls preload="metadata" src="`)
				out.WriteString(html.EscapeString(src))
				out.WriteString(`" style="max-width:100%;"></video></p>`)
			}
		}
	case ElementTable:
		if el.Table != nil && len(el.Table.Rows) > 0 {
			out.WriteString(`<div class="novelhub-table-wrapper"><table class="novelhub-table">`)
			for rIdx, row := range el.Table.Rows {
				out.WriteString("<tr>")
				for _, cell := range row.Cells {
					if cell.Merged {
						continue
					}
					tag := "td"
					if el.Table.HeaderRow && rIdx == 0 {
						tag = "th"
					}
					out.WriteString("<")
					out.WriteString(tag)
					if cell.ColSpan > 1 {
						out.WriteString(fmt.Sprintf(` colspan="%d"`, cell.ColSpan))
					}
					if cell.RowSpan > 1 {
						out.WriteString(fmt.Sprintf(` rowspan="%d"`, cell.RowSpan))
					}
					out.WriteString(">")
					if cell.Text != nil {
						out.WriteString(html.EscapeString(textBodyPlainText(cell.Text)))
					}
					out.WriteString("</")
					out.WriteString(tag)
					out.WriteString(">")
				}
				out.WriteString("</tr>")
			}
			out.WriteString(`</table></div>`)
		}
	case ElementChart:
		if el.Chart != nil {
			out.WriteString(`<div class="novelhub-table-wrapper">`)
			if el.Chart.Title != "" {
				out.WriteString(`<h4>`)
				out.WriteString(html.EscapeString(el.Chart.Title))
				out.WriteString(`</h4>`)
			}
			out.WriteString(`<table class="novelhub-table"><tr><th>Category</th>`)
			for _, s := range el.Chart.Series {
				out.WriteString(`<th>`)
				out.WriteString(html.EscapeString(s.Name))
				out.WriteString(`</th>`)
			}
			out.WriteString(`</tr>`)
			maxLen := len(el.Chart.Categories)
			for _, s := range el.Chart.Series {
				if len(s.Values) > maxLen {
					maxLen = len(s.Values)
				}
			}
			for i := 0; i < maxLen; i++ {
				cat := fmt.Sprintf("#%d", i+1)
				if i < len(el.Chart.Categories) && el.Chart.Categories[i] != "" {
					cat = el.Chart.Categories[i]
				}
				out.WriteString(`<tr><td>`)
				out.WriteString(html.EscapeString(cat))
				out.WriteString(`</td>`)
				for _, s := range el.Chart.Series {
					val := ""
					if i < len(s.Values) {
						val = strconv.FormatFloat(s.Values[i], 'f', -1, 64)
					}
					out.WriteString(`<td>`)
					out.WriteString(val)
					out.WriteString(`</td>`)
				}
				out.WriteString(`</tr>`)
			}
			out.WriteString(`</table></div>`)
		}
	case ElementShape, ElementConnector:
		if el.Text != nil {
			isTitle := el.PlaceholderType == "title" || el.PlaceholderType == "ctrTitle"
			inList := false
			for _, p := range el.Text.Paragraphs {
				txt := paragraphPlainText(p)
				if strings.TrimSpace(txt) == "" {
					continue
				}
				isBullet := p.BulletType == "char" || p.BulletType == "auto"
				if isBullet && !inList {
					out.WriteString("<ul>")
					inList = true
				} else if !isBullet && inList {
					out.WriteString("</ul>")
					inList = false
				}

				if inList {
					out.WriteString("<li>")
					renderRunsHTML(out, p.Runs)
					out.WriteString("</li>")
				} else if isTitle {
					out.WriteString("<h2>")
					renderRunsHTML(out, p.Runs)
					out.WriteString("</h2>")
				} else {
					out.WriteString("<p")
					if p.Align == "center" || p.Align == "right" || p.Align == "justify" {
						out.WriteString(` align="`)
						out.WriteString(p.Align)
						out.WriteString(`"`)
					}
					out.WriteString(">")
					renderRunsHTML(out, p.Runs)
					out.WriteString("</p>")
				}
			}
			if inList {
				out.WriteString("</ul>")
			}
		}
	}
}

func renderRunsHTML(out *strings.Builder, runs []TextRun) {
	for _, r := range runs {
		if r.Break {
			out.WriteString("<br />")
			continue
		}
		if r.Text == "" {
			continue
		}
		safeLink := SafeHyperlink(r.Hyperlink)
		if safeLink != "" {
			out.WriteString(`<a href="`)
			out.WriteString(html.EscapeString(safeLink))
			out.WriteString(`" target="_blank" rel="noopener noreferrer">`)
		}
		if r.Bold {
			out.WriteString("<strong>")
		}
		if r.Italic {
			out.WriteString("<em>")
		}
		if r.Underline {
			out.WriteString("<u>")
		}
		out.WriteString(html.EscapeString(r.Text))
		if r.Underline {
			out.WriteString("</u>")
		}
		if r.Italic {
			out.WriteString("</em>")
		}
		if r.Bold {
			out.WriteString("</strong>")
		}
		if safeLink != "" {
			out.WriteString("</a>")
		}
	}
}

func resolveHTMLAssetSrc(ap string, opts RenderOptions) string {
	clean := strings.TrimLeft(filepath.ToSlash(ap), "/")
	if opts.ImagePrefix != "" {
		return strings.TrimRight(opts.ImagePrefix, "/") + "/" + clean
	}
	return clean
}

// RenderCoverSVG generates a clean SVG thumbnail of Slide 1 when no raster cover thumbnail exists.
func (d *Deck) RenderCoverSVG() []byte {
	w := DefaultSlideWidthPt
	h := DefaultSlideHeightPt
	if d != nil && d.SlideWidthPt > 0 && d.SlideHeightPt > 0 {
		w, h = d.SlideWidthPt, d.SlideHeightPt
	}
	bgColor := "#1E293B"
	if d != nil && len(d.Slides) > 0 && d.Slides[0].Background != nil && d.Slides[0].Background.Color != "" {
		bgColor = d.Slides[0].Background.Color
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.1f %.1f" width="%.0f" height="%.0f">`, w, h, w, h))
	sb.WriteString(fmt.Sprintf(`<rect width="%.1f" height="%.1f" fill="%s"/>`, w, h, html.EscapeString(bgColor)))

	if d != nil && len(d.Slides) > 0 {
		sl := d.Slides[0]
		for _, el := range sl.Elements {
			if el.Kind == ElementShape && el.SVGPath != "" {
				fill := "none"
				if el.Fill != nil && el.Fill.Color != "" {
					fill = el.Fill.Color
				}
				stroke := "none"
				sw := 0.0
				if el.Stroke != nil && el.Stroke.Color != "" {
					stroke = el.Stroke.Color
					sw = el.Stroke.WidthPt
				}
				sb.WriteString(fmt.Sprintf(`<g transform="translate(%.1f %.1f)"><path d="%s" fill="%s" stroke="%s" stroke-width="%.1f"/>`,
					el.X, el.Y, html.EscapeString(el.SVGPath), html.EscapeString(fill), html.EscapeString(stroke), sw))
				if el.Text != nil && len(el.Text.Paragraphs) > 0 {
					yTxt := 28.0
					for _, p := range el.Text.Paragraphs {
						line := firstLine(paragraphPlainText(p), 60)
						if line == "" {
							continue
						}
						col := "#111827"
						fs := 16.0
						for _, r := range p.Runs {
							if r.Color != "" {
								col = r.Color
							}
							if r.FontSizePt > 0 {
								fs = r.FontSizePt
							}
							break
						}
						sb.WriteString(fmt.Sprintf(`<text x="12" y="%.1f" font-family="sans-serif" font-size="%.1f" fill="%s">%s</text>`,
							yTxt, fs, html.EscapeString(col), html.EscapeString(line)))
						yTxt += fs * 1.3
						if yTxt > el.Height-8 {
							break
						}
					}
				}
				sb.WriteString(`</g>`)
			}
		}
	} else {
		sb.WriteString(`<text x="48" y="120" font-family="sans-serif" font-size="36" fill="#F8FAFC">Presentation</text>`)
	}
	sb.WriteString(`</svg>`)
	return []byte(sb.String())
}
