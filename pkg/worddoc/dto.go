package worddoc

import (
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// RenderWordDTO is the normalized JSON payload returned by GET /api/v1/reader/:id/word
// for the dedicated WordReader UI across docx, doc, odt, and rtf documents.
type RenderWordDTO struct {
	Format    string                    `json:"format"`
	Metadata  WordMetadataDTO           `json:"metadata"`
	Page      WordPageLayoutDTO         `json:"page"`
	Sections  []WordSectionDTO          `json:"sections"`
	Outline   []WordOutlineItemDTO      `json:"outline,omitempty"`
	Footnotes map[string][]WordBlockDTO `json:"footnotes,omitempty"`
	Endnotes  map[string][]WordBlockDTO `json:"endnotes,omitempty"`
	Headers        []WordBlockDTO            `json:"headers,omitempty"`
	Footers        []WordBlockDTO            `json:"footers,omitempty"`
	FooterProfiles []WordFooterProfileDTO    `json:"footer_profiles,omitempty"`
}

type WordFooterProfileDTO struct {
	Blocks       []WordBlockDTO `json:"blocks,omitempty"`
	FirstBlocks  []WordBlockDTO `json:"first_blocks,omitempty"`
	PageNumStart *int           `json:"page_num_start,omitempty"`
	TitlePage    bool           `json:"title_page,omitempty"`
}

type WordMetadataDTO struct {
	Title       string   `json:"title"`
	Author      string   `json:"author,omitempty"`
	Subject     string   `json:"subject,omitempty"`
	Description string   `json:"description,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
	Language    string   `json:"language,omitempty"`
}

type WordPageLayoutDTO struct {
	WidthPt        float64 `json:"width_pt"`
	HeightPt       float64 `json:"height_pt"`
	MarginTopPt    float64 `json:"margin_top_pt"`
	MarginRightPt  float64 `json:"margin_right_pt"`
	MarginBottomPt float64 `json:"margin_bottom_pt"`
	MarginLeftPt   float64 `json:"margin_left_pt"`
	ContentWidthPt float64 `json:"content_width_pt"`
	BodySizePt     float64 `json:"body_size_pt"`
	BodyFamily     string  `json:"body_family,omitempty"`
}

type WordSectionDTO struct {
	Index  int            `json:"index"`
	Title  string         `json:"title"`
	Level  int            `json:"level"`
	Blocks []WordBlockDTO `json:"blocks"`
}

type WordOutlineItemDTO struct {
	Title        string `json:"title"`
	Level        int    `json:"level"`
	SectionIndex int    `json:"section_index"`
	ID           string `json:"id,omitempty"`
}

type WordBlockDTO struct {
	Kind             string            `json:"kind"` // "paragraph" | "table" | "textbox" | "rule" | "page_break"
	SectionLayoutIdx int               `json:"section_layout_idx,omitempty"`
	Paragraph        *WordParagraphDTO `json:"paragraph,omitempty"`
	Table            *WordTableDTO     `json:"table,omitempty"`
	TextBox          []WordBlockDTO    `json:"textbox,omitempty"`
	Rule             *WordRuleDTO      `json:"rule,omitempty"`
}

type WordRuleDTO struct {
	WidthPt float64 `json:"width_pt,omitempty"`
	Align   string  `json:"align,omitempty"`
	Below   bool    `json:"below,omitempty"`
}

type WordTabStopDTO struct {
	PosPt  float64 `json:"pos_pt"`
	Align  string  `json:"align,omitempty"`
	Leader string  `json:"leader,omitempty"`
}

type WordParagraphDTO struct {
	ID              string           `json:"id,omitempty"`
	Tag             string           `json:"tag"` // "p" | "h1".."h6" | "blockquote"
	ClassName       string           `json:"class_name,omitempty"`
	IsTitle         bool             `json:"is_title,omitempty"`
	Align           string           `json:"align,omitempty"`
	RTL             bool             `json:"rtl,omitempty"`
	InTOC           bool             `json:"in_toc,omitempty"`
	PageBreakBefore bool             `json:"page_break_before,omitempty"`
	IsListItem      bool             `json:"is_list_item,omitempty"`
	ListMarker      string           `json:"list_marker,omitempty"`
	ListFormat      string           `json:"list_format,omitempty"`
	ListLevel       int              `json:"list_level,omitempty"`
	ListNumID       int              `json:"list_num_id,omitempty"`
	ListCounter     int              `json:"list_counter,omitempty"`
	IndentLeftPt    float64          `json:"indent_left_pt,omitempty"`
	IndentRightPt   float64          `json:"indent_right_pt,omitempty"`
	FirstLinePt     float64          `json:"first_line_pt,omitempty"`
	SpaceBeforePt   float64          `json:"space_before_pt,omitempty"`
	SpaceAfterPt    float64          `json:"space_after_pt,omitempty"`
	LineHeight      string           `json:"line_height,omitempty"`
	Shading         string           `json:"shading,omitempty"`
	BorderTop       string           `json:"border_top,omitempty"`
	BorderRight     string           `json:"border_right,omitempty"`
	BorderBottom    string           `json:"border_bottom,omitempty"`
	BorderLeft      string           `json:"border_left,omitempty"`
	Tabs            []WordTabStopDTO `json:"tabs,omitempty"`
	Runs            []WordRunDTO     `json:"runs,omitempty"`
	PreRules        []WordRuleDTO    `json:"pre_rules,omitempty"`
	PostRules       []WordRuleDTO    `json:"post_rules,omitempty"`
	Bookmarks       []string         `json:"bookmarks,omitempty"`
}

type WordRunDTO struct {
	Text           string         `json:"text,omitempty"`
	RubyText       string         `json:"ruby_text,omitempty"`
	Hyperlink      string         `json:"hyperlink,omitempty"`
	FieldType      string         `json:"field_type,omitempty"`
	ImageURL       string         `json:"image_url,omitempty"`
	ImageAlt       string         `json:"image_alt,omitempty"`
	ImageClip      string         `json:"image_clip,omitempty"`
	ImageWidthPt   float64        `json:"image_width_pt,omitempty"`
	ImageHeightPt  float64        `json:"image_height_pt,omitempty"`
	FootnoteID     string         `json:"footnote_id,omitempty"`
	EndnoteID      string         `json:"endnote_id,omitempty"`
	TextBox        []WordBlockDTO `json:"textbox,omitempty"`
	Bold           bool           `json:"bold,omitempty"`
	Italic         bool           `json:"italic,omitempty"`
	Underline      bool           `json:"underline,omitempty"`
	UnderlineStyle string         `json:"underline_style,omitempty"`
	Strike         bool           `json:"strike,omitempty"`
	Caps           bool           `json:"caps,omitempty"`
	SmallCaps      bool           `json:"small_caps,omitempty"`
	VertAlign      string         `json:"vert_align,omitempty"`
	Color          string         `json:"color,omitempty"`
	Highlight      string         `json:"highlight,omitempty"`
	FontSizePt     float64        `json:"font_size_pt,omitempty"`
	FontFamily     string         `json:"font_family,omitempty"`
	RTL            bool           `json:"rtl,omitempty"`
	IsLineBreak    bool           `json:"is_line_break,omitempty"`
	IsTab          bool           `json:"is_tab,omitempty"`
}

type WordTableDTO struct {
	Align        string            `json:"align,omitempty"`
	WidthPt      float64           `json:"width_pt,omitempty"`
	WidthPct     float64           `json:"width_pct,omitempty"`
	IndentPt     float64           `json:"indent_pt,omitempty"`
	ColWidthsPt  []float64         `json:"col_widths_pt,omitempty"`
	BorderTop    string            `json:"border_top,omitempty"`
	BorderRight  string            `json:"border_right,omitempty"`
	BorderBottom string            `json:"border_bottom,omitempty"`
	BorderLeft   string            `json:"border_left,omitempty"`
	Rows         []WordTableRowDTO `json:"rows"`
}

type WordTableRowDTO struct {
	IsHeader bool               `json:"is_header,omitempty"`
	HeightPt float64            `json:"height_pt,omitempty"`
	Cells    []WordTableCellDTO `json:"cells"`
}

type WordTableCellDTO struct {
	ColSpan      int            `json:"col_span,omitempty"`
	RowSpan      int            `json:"row_span,omitempty"`
	IsHeader     bool           `json:"is_header,omitempty"`
	Align        string         `json:"align,omitempty"`
	VAlign       string         `json:"valign,omitempty"`
	Shading      string         `json:"shading,omitempty"`
	BorderTop    string         `json:"border_top,omitempty"`
	BorderRight  string         `json:"border_right,omitempty"`
	BorderBottom string         `json:"border_bottom,omitempty"`
	BorderLeft   string         `json:"border_left,omitempty"`
	WidthPt      float64        `json:"width_pt,omitempty"`
	Blocks       []WordBlockDTO `json:"blocks"`
}

type dtoBuilder struct {
	doc            *Document
	cache          *styleCache
	assetPrefix    string
	fileID         string
	bodySizePt     float64
	bodyFamily     string
	contentWidthPt float64
	seenTB         map[string]bool
	seenFN         map[string]bool
	seenEN         map[string]bool
	footnoteOrder  []string
	endnoteOrder   []string
}

// ToRenderDTO converts a parsed Word Document into a normalized RenderWordDTO
// suitable for dedicated WordReader rendering on frontend.
func (d *Document) ToRenderDTO(assetPrefix string, fileID string) *RenderWordDTO {
	if d == nil {
		return &RenderWordDTO{Sections: []WordSectionDTO{}}
	}
	cache := newStyleCache(d)
	pageW := d.PageWidthPt
	if pageW <= 72 {
		pageW = 595.35 // A4 width default
	}
	pageH := d.PageHeightPt
	if pageH <= 72 {
		pageH = 842.0 // A4 height default
	}
	marT, marR, marB, marL := d.MarginTopPt, d.MarginRightPt, d.MarginBottomPt, d.MarginLeftPt
	if marL == 0 && marR == 0 && d.ContentWidthPt == 0 {
		marT, marR, marB, marL = 56.7, 56.7, 56.7, 72.0
	}
	contentW := d.ContentWidthPt
	if contentW <= 72 {
		contentW = pageW - marL - marR
		if contentW <= 72 {
			contentW = 468.0
		}
	}

	b := &dtoBuilder{
		doc:            d,
		cache:          cache,
		assetPrefix:    strings.TrimRight(assetPrefix, "/"),
		fileID:         fileID,
		bodySizePt:     cache.bodySizePt,
		bodyFamily:     EffectiveBodyFontFamily(d),
		contentWidthPt: contentW,
		seenTB:         make(map[string]bool),
		seenFN:         make(map[string]bool),
		seenEN:         make(map[string]bool),
	}
	if b.bodySizePt <= 0 {
		b.bodySizePt = 11.0
	}

	resolved := d.resolveTopBlocks()
	splitLevel := chooseSplitLevel(resolved)

	var sections []WordSectionDTO
	var outline []WordOutlineItemDTO

	addSectionBlocks := func(title string, level int, slice []resolvedBlock) {
		secIdx := len(sections)
		blks := b.convertResolvedBlocks(slice, false)
		for _, blk := range blks {
			if blk.Kind == "paragraph" && blk.Paragraph != nil && strings.HasPrefix(blk.Paragraph.Tag, "h") && len(blk.Paragraph.Tag) == 2 {
				lvl := int(blk.Paragraph.Tag[1] - '0')
				txt := strings.TrimSpace(paragraphDTOPlainText(blk.Paragraph))
				if txt != "" {
					outline = append(outline, WordOutlineItemDTO{
						Title:        txt,
						Level:        lvl,
						SectionIndex: secIdx,
						ID:           blk.Paragraph.ID,
					})
				}
			}
		}
		sections = append(sections, WordSectionDTO{
			Index:  secIdx,
			Title:  title,
			Level:  level,
			Blocks: blks,
		})
	}

	if splitLevel == 0 {
		title := fallbackSectionTitle(d, resolved)
		if title == "" {
			title = d.Metadata.Title
		}
		if title == "" {
			title = "Document"
		}
		addSectionBlocks(title, 1, resolved)
	} else {
		start := 0
		curTitle := ""
		curLevel := 1
		flush := func(end int) {
			if end <= start {
				return
			}
			slice := resolved[start:end]
			if !hasVisibleContent(slice) {
				return
			}
			title := strings.TrimSpace(curTitle)
			if title == "" {
				title = fallbackSectionTitle(d, slice)
			}
			addSectionBlocks(title, curLevel, slice)
		}
		for i, rb := range resolved {
			if rb.block.Kind != BlockParagraph || rb.block.Paragraph == nil {
				continue
			}
			if rb.para.HeadingLevel == splitLevel && !rb.para.IsTitle {
				ht := strings.TrimSpace(paragraphTextWithMarker(rb.block.Paragraph, rb.para))
				if ht == "" {
					continue
				}
				if i > start {
					flush(i)
				}
				start = i
				curTitle = ht
				curLevel = rb.para.HeadingLevel
			}
		}
		flush(len(resolved))
		if len(sections) == 0 {
			addSectionBlocks(fallbackSectionTitle(d, resolved), 1, resolved)
		}
	}

	out := &RenderWordDTO{
		Format: string(d.Format),
		Metadata: WordMetadataDTO{
			Title:       d.Metadata.Title,
			Author:      d.Metadata.Author,
			Subject:     d.Metadata.Subject,
			Description: d.Metadata.Description,
			Keywords:    append([]string(nil), d.Metadata.Keywords...),
			Language:    d.Metadata.Language,
		},
		Page: WordPageLayoutDTO{
			WidthPt:        pageW,
			HeightPt:       pageH,
			MarginTopPt:    marT,
			MarginRightPt:  marR,
			MarginBottomPt: marB,
			MarginLeftPt:   marL,
			ContentWidthPt: contentW,
			BodySizePt:     b.bodySizePt,
			BodyFamily:     formatCSSFontFamily(b.bodyFamily),
		},
		Sections: sections,
		Outline:  outline,
	}

	if len(b.footnoteOrder) > 0 && len(d.Footnotes) > 0 {
		out.Footnotes = make(map[string][]WordBlockDTO, len(b.footnoteOrder))
		for _, id := range b.footnoteOrder {
			if blks := d.Footnotes[id]; len(blks) > 0 {
				out.Footnotes[id] = b.convertRawBlocks(blks, CharProps{})
			}
		}
	}
	if len(b.endnoteOrder) > 0 && len(d.Endnotes) > 0 {
		out.Endnotes = make(map[string][]WordBlockDTO, len(b.endnoteOrder))
		for _, id := range b.endnoteOrder {
			if blks := d.Endnotes[id]; len(blks) > 0 {
				out.Endnotes[id] = b.convertRawBlocks(blks, CharProps{})
			}
		}
	}
	if len(d.Headers) > 0 && len(d.Headers[0].Default) > 0 {
		out.Headers = b.convertRawBlocks(d.Headers[0].Default, CharProps{})
	}
	if len(d.Footers) > 0 && len(d.Footers[0].Default) > 0 {
		out.Footers = b.convertRawBlocks(d.Footers[0].Default, CharProps{})
	}
	if len(d.SectionLayouts) > 0 {
		out.FooterProfiles = make([]WordFooterProfileDTO, len(d.SectionLayouts))
		for i, sl := range d.SectionLayouts {
			prof := WordFooterProfileDTO{
				PageNumStart: sl.PgNumStart,
				TitlePage:    sl.TitlePg,
			}
			if len(sl.Footer.Default) > 0 {
				prof.Blocks = b.convertRawBlocks(sl.Footer.Default, CharProps{})
			}
			if len(sl.Footer.First) > 0 {
				prof.FirstBlocks = b.convertRawBlocks(sl.Footer.First, CharProps{})
			}
			out.FooterProfiles[i] = prof
		}
	}

	return out
}

func (b *dtoBuilder) formatImageURL(imgPath string) string {
	if imgPath == "" {
		return ""
	}
	clean := strings.TrimLeft(filepath.ToSlash(imgPath), "/")
	if b.assetPrefix == "" {
		return clean
	}
	segs := strings.Split(clean, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	u := b.assetPrefix + "/" + strings.Join(segs, "/")
	if b.fileID != "" {
		u += "?file_id=" + url.QueryEscape(b.fileID)
	}
	return u
}

func (b *dtoBuilder) resolveSlice(blocks []Block, inheritedChar CharProps) []resolvedBlock {
	tracker := newListTracker(b.doc)
	out := make([]resolvedBlock, 0, len(blocks))
	for _, blk := range blocks {
		if blk.Kind == BlockParagraph && blk.Paragraph != nil {
			p := blk.Paragraph
			if inheritedChar.FontSizePt != nil || inheritedChar.ColorHex != "" || inheritedChar.FontFamily != "" {
				cp := *p
				runsCopy := make([]Run, len(p.Runs))
				for i, r := range p.Runs {
					r.Props = mergeCharProps(inheritedChar, r.Props)
					runsCopy[i] = r
				}
				cp.Runs = runsCopy
				p = &cp
			}
			rp := b.cache.resolveParagraph(p)
			if rp.ListNumID != nil && *rp.ListNumID > 0 {
				rp.ListMarker, rp.ListCounter = tracker.nextMarkerWithCount(*rp.ListNumID, rp.ListLevel)
			}
			out = append(out, resolvedBlock{block: Block{Kind: BlockParagraph, Paragraph: p, WordSection: blk.WordSection}, para: rp})
		} else {
			out = append(out, resolvedBlock{block: blk})
		}
	}
	return out
}

func (b *dtoBuilder) convertRawBlocks(blocks []Block, inheritedChar CharProps) []WordBlockDTO {
	return b.convertResolvedBlocks(b.resolveSlice(blocks, inheritedChar), true)
}

func (b *dtoBuilder) convertResolvedBlocks(blocks []resolvedBlock, inTableCell bool) []WordBlockDTO {
	out := make([]WordBlockDTO, 0, len(blocks))
	for _, rb := range blocks {
		startIdx := len(out)
		switch rb.block.Kind {
		case BlockTable:
			if rb.block.Table != nil {
				out = append(out, WordBlockDTO{
					Kind:  "table",
					Table: b.convertTable(rb.block.Table),
				})
			}
		case BlockTextBox:
			if rb.block.TextBox != nil && len(rb.block.TextBox.Blocks) > 0 {
				if rb.block.TextBox.ID == "" || !b.seenTB[rb.block.TextBox.ID] {
					if rb.block.TextBox.ID != "" {
						b.seenTB[rb.block.TextBox.ID] = true
					}
					out = append(out, WordBlockDTO{
						Kind:    "textbox",
						TextBox: b.convertRawBlocks(rb.block.TextBox.Blocks, CharProps{}),
					})
				}
			}
		case BlockParagraph:
			if rb.block.Paragraph != nil {
				out = append(out, b.convertParagraph(rb.block.Paragraph, rb.para, inTableCell)...)
			}
		}
		if rb.block.WordSection > 0 {
			for k := startIdx; k < len(out); k++ {
				out[k].SectionLayoutIdx = rb.block.WordSection
			}
		}
	}
	return out
}

func (b *dtoBuilder) convertParagraph(p *Paragraph, rp ResolvedParagraph, inTableCell bool) []WordBlockDTO {
	hasPageBreak := p.PageBreakBefore || rp.Para.PageBreakBefore.IsTrue()
	for _, r := range p.Runs {
		if r.IsPageBreak {
			hasPageBreak = true
			break
		}
	}

	var splitRuns [][]WordRunDTO
	var runs []WordRunDTO
	var preRules []WordRuleDTO
	var postRules []WordRuleDTO
	seenInline := false

	for i := range p.Runs {
		r := &p.Runs[i]
		res := b.cache.resolveRun(rp.BaseChar, r)
		if res.Hidden {
			continue
		}
		if r.IsRule {
			rule := WordRuleDTO{
				WidthPt: r.RuleWidthPt,
				Align:   rp.Para.Align.String(),
				Below:   r.RuleBelow,
			}
			if r.RuleBelow || seenInline {
				postRules = append(postRules, rule)
			} else {
				preRules = append(preRules, rule)
			}
			continue
		}
		if r.IsPageBreak || r.IsSoftPageBreak {
			if !inTableCell && seenInline {
				splitRuns = append(splitRuns, runs)
				runs = nil
				seenInline = false
			} else if r.IsPageBreak || (!inTableCell && len(splitRuns) == 0) {
				hasPageBreak = true
			}
			continue
		}
		if r.FootnoteID != "" {
			if !b.seenFN[r.FootnoteID] {
				b.seenFN[r.FootnoteID] = true
				b.footnoteOrder = append(b.footnoteOrder, r.FootnoteID)
			}
			seenInline = true
			runs = append(runs, WordRunDTO{FootnoteID: r.FootnoteID})
			continue
		}
		if r.EndnoteID != "" {
			if !b.seenEN[r.EndnoteID] {
				b.seenEN[r.EndnoteID] = true
				b.endnoteOrder = append(b.endnoteOrder, r.EndnoteID)
			}
			seenInline = true
			runs = append(runs, WordRunDTO{EndnoteID: r.EndnoteID})
			continue
		}
		if r.ImagePath != "" {
			mt := MediaTypeForExt(r.ImagePath)
			if mt == "image/emf" || mt == "image/wmf" || mt == "image/x-pict" {
				continue
			}
			seenInline = true
			runs = append(runs, WordRunDTO{
				ImageURL:      b.formatImageURL(r.ImagePath),
				ImageAlt:      r.ImageAlt,
				ImageClip:     r.ImageClip,
				ImageWidthPt:  r.ImageWidthPt,
				ImageHeightPt: r.ImageHeightPt,
				Hyperlink:     safeHyperlink(r.Hyperlink),
			})
			continue
		}
		if r.TextBoxID != "" && b.doc != nil {
			if !b.seenTB[r.TextBoxID] {
				if tbBlks := b.doc.TextBoxes[r.TextBoxID]; len(tbBlks) > 0 {
					b.seenTB[r.TextBoxID] = true
					seenInline = true
					runs = append(runs, WordRunDTO{
						TextBox: b.convertRawBlocks(tbBlks, r.Props),
					})
				}
			}
			continue
		}
		if r.IsLineBreak {
			seenInline = true
			runs = append(runs, WordRunDTO{IsLineBreak: true})
			continue
		}
		if r.IsTab {
			seenInline = true
			runs = append(runs, WordRunDTO{IsTab: true})
			continue
		}
		if r.Text == "" {
			continue
		}
		seenInline = true

		dtoRun := WordRunDTO{
			Text:       r.Text,
			RubyText:   r.RubyText,
			Hyperlink:  safeHyperlink(r.Hyperlink),
			FieldType:  r.FieldType,
			Bold:       (rp.HeadingLevel == 0 && res.Bold) || (rp.HeadingLevel > 0 && (res.DirectBold || rp.BaseChar.Bold.IsTrue())),
			Italic:     res.Italic,
			Underline:  res.Underline,
			Strike:     res.Strike,
			Caps:       res.Caps,
			SmallCaps:  res.SmallCaps,
			VertAlign:  res.VertAlign,
			RTL:        res.RTL,
		}
		if res.Underline && res.UnderlineStyle != "" {
			dtoRun.UnderlineStyle = res.UnderlineStyle
		}
		if res.ColorHex != "" {
			dtoRun.Color = "#" + res.ColorHex
		}
		if res.HighlightHex != "" {
			dtoRun.Highlight = "#" + res.HighlightHex
		}
		if rp.HeadingLevel == 0 && res.HasSizeDiff && res.FontSizePt > 0 {
			dtoRun.FontSizePt = res.FontSizePt
		}
		if res.FontFamily != "" && !strings.EqualFold(res.FontFamily, b.bodyFamily) && rp.HeadingLevel == 0 {
			if ff := formatCSSFontFamily(res.FontFamily); ff != "" {
				dtoRun.FontFamily = ff
			}
		}
		runs = append(runs, dtoRun)
	}

	if rp.Para.MarkHidden.IsTrue() && len(runs) == 0 && len(splitRuns) == 0 {
		return nil
	}
	if len(runs) == 0 && len(splitRuns) == 0 && len(preRules) == 0 && len(postRules) == 0 && !hasPageBreak && rp.Para.ShadingHex == "" {
		return nil
	}

	var out []WordBlockDTO
	if hasPageBreak && len(runs) == 0 && len(splitRuns) == 0 && len(preRules) == 0 && len(postRules) == 0 {
		out = append(out, WordBlockDTO{Kind: "page_break"})
		return out
	}

	if len(runs) == 0 && len(splitRuns) == 0 && (len(preRules) > 0 || len(postRules) > 0) {
		for i := range preRules {
			r := preRules[i]
			out = append(out, WordBlockDTO{Kind: "rule", Rule: &r})
		}
		for i := range postRules {
			r := postRules[i]
			out = append(out, WordBlockDTO{Kind: "rule", Rule: &r})
		}
		return out
	}

	tag := "p"
	className := ""
	onlyLeftBorder := rp.Para.HasLeftBorder && (rp.Para.Borders == nil || (rp.Para.Borders.Top == nil && rp.Para.Borders.Right == nil && rp.Para.Borders.Bottom == nil))
	if rp.HeadingLevel > 0 {
		tag = "h" + string('0'+byte(clampInt(rp.HeadingLevel, 1, 6)))
	} else {
		switch {
		case rp.Para.HeadingRole == "quote" || onlyLeftBorder:
			tag = "blockquote"
			className = "worddoc-blockquote"
		case rp.Para.HeadingRole == "subtitle":
			className = "worddoc-subtitle"
		case rp.Para.HeadingRole == "toc" || p.InTOC:
			className = "worddoc-toc"
		}
	}

	if len(splitRuns) > 0 {
		// Split multi-page paragraph into continuation blocks across Word page breaks.
		allChunks := append(splitRuns, runs)
		for idx, chunk := range allChunks {
			if len(chunk) == 0 {
				continue
			}
			dtoChunk := &WordParagraphDTO{
				Tag:             tag,
				ClassName:       className,
				IsTitle:         idx == 0 && rp.IsTitle,
				Align:           rp.Para.Align.String(),
				RTL:             rp.Para.Bidi.IsTrue(),
				InTOC:           p.InTOC,
				PageBreakBefore: (idx == 0 && hasPageBreak) || idx > 0,
				Runs:            chunk,
			}
			if idx == 0 {
				dtoChunk.PreRules = preRules
				if len(p.Bookmarks) > 0 {
					dtoChunk.ID = sanitizeBookmarkID(p.Bookmarks[0])
				}
				if rp.HeadingLevel == 0 && rp.IsListItem {
					dtoChunk.IsListItem = true
					dtoChunk.ListMarker = rp.ListMarker
				}
			} else {
				dtoChunk.Tag = "p"
			}
			if idx == len(allChunks)-1 {
				dtoChunk.PostRules = postRules
			}
			if !inTableCell {
				leftPt, firstPt := resolveEffectiveLeftAndFirstPt(rp)
				dtoChunk.IndentLeftPt = leftPt
				if idx == 0 {
					dtoChunk.FirstLinePt = firstPt
				}
			}
			out = append(out, WordBlockDTO{Kind: "paragraph", Paragraph: dtoChunk})
		}
		return out
	}

	dtoP := &WordParagraphDTO{
		Tag:             tag,
		ClassName:       className,
		IsTitle:         rp.IsTitle,
		Align:           rp.Para.Align.String(),
		RTL:             rp.Para.Bidi.IsTrue(),
		InTOC:           p.InTOC,
		PageBreakBefore: hasPageBreak,
		Runs:            runs,
		PreRules:        preRules,
		PostRules:       postRules,
	}
	if len(p.Bookmarks) > 0 {
		dtoP.ID = sanitizeBookmarkID(p.Bookmarks[0])
		dtoP.Bookmarks = make([]string, 0, len(p.Bookmarks))
		for _, bm := range p.Bookmarks {
			if id := sanitizeBookmarkID(bm); id != "" {
				dtoP.Bookmarks = append(dtoP.Bookmarks, id)
			}
		}
	}
	if rp.HeadingLevel == 0 && rp.IsListItem {
		dtoP.IsListItem = true
		dtoP.ListMarker = rp.ListMarker
		dtoP.ListFormat = rp.ListFormat
		dtoP.ListLevel = rp.ListLevel
		if rp.ListNumID != nil {
			dtoP.ListNumID = *rp.ListNumID
		}
		dtoP.ListCounter = rp.ListCounter
	} else if rp.HeadingLevel > 0 && rp.ListMarker != "" && rp.ListFormat != "bullet" && rp.ListFormat != "none" {
		// Prepend heading number marker inline cleanly (e.g. "CHƯƠNG 1. ", "1.1. ")
		dtoP.Runs = append([]WordRunDTO{{Text: rp.ListMarker + " ", Bold: rp.BaseChar.Bold.IsTrue()}}, dtoP.Runs...)
	}

	if !inTableCell {
		leftPt, firstPt := resolveEffectiveLeftAndFirstPt(rp)
		dtoP.IndentLeftPt = leftPt
		dtoP.FirstLinePt = firstPt
		if rp.Para.IndentRightPt != nil && *rp.Para.IndentRightPt > 1.0 {
			dtoP.IndentRightPt = *rp.Para.IndentRightPt
		}
		if rp.HeadingLevel == 0 {
			if rp.Para.SpaceBeforePt != nil && *rp.Para.SpaceBeforePt > 1.0 {
				dtoP.SpaceBeforePt = *rp.Para.SpaceBeforePt
			}
			if rp.Para.SpaceAfterPt != nil && *rp.Para.SpaceAfterPt > 1.0 {
				dtoP.SpaceAfterPt = *rp.Para.SpaceAfterPt
			}
		}
	}

	if shd := normalizeHexColor(rp.Para.ShadingHex); shd != "" && !strings.EqualFold(shd, "auto") && !strings.EqualFold(shd, "FFFFFF") {
		dtoP.Shading = "#" + shd
	}
	if rp.Para.LineSpacingPt != nil && *rp.Para.LineSpacingPt > 0 {
		dtoP.LineHeight = formatFloatPt(clampFloat(*rp.Para.LineSpacingPt, 6, 120))
	} else if rp.Para.LineSpacingMult != nil && *rp.Para.LineSpacingMult > 0 {
		dtoP.LineHeight = formatFloatPlain(clampFloat(*rp.Para.LineSpacingMult, 0.8, 3.0))
	}
	if rp.Para.Borders != nil && !(rp.Para.HasLeftBorder && rp.Para.Borders.Top == nil && rp.Para.Borders.Right == nil && rp.Para.Borders.Bottom == nil) {
		dtoP.BorderTop = formatBorderCSS(rp.Para.Borders.Top)
		dtoP.BorderRight = formatBorderCSS(rp.Para.Borders.Right)
		dtoP.BorderBottom = formatBorderCSS(rp.Para.Borders.Bottom)
		dtoP.BorderLeft = formatBorderCSS(rp.Para.Borders.Left)
	}
	if len(rp.Para.Tabs) > 0 {
		sorted := append([]TabStop(nil), rp.Para.Tabs...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].PosPt < sorted[j].PosPt })
		dtoP.Tabs = make([]WordTabStopDTO, len(sorted))
		for i, ts := range sorted {
			dtoP.Tabs[i] = WordTabStopDTO{
				PosPt:  ts.PosPt,
				Align:  ts.Align,
				Leader: ts.Leader,
			}
		}
	}

	out = append(out, WordBlockDTO{Kind: "paragraph", Paragraph: dtoP})
	return out
}

func (b *dtoBuilder) convertTable(tbl *Table) *WordTableDTO {
	if tbl == nil || len(tbl.Rows) == 0 {
		return nil
	}
	rowSpans := computeTableRowSpans(tbl)
	styleChain := collectTableStyleChain(b.doc, tbl.StyleID)

	totalCols := 0
	for _, r := range tbl.Rows {
		c := 0
		for _, cell := range r.Cells {
			cs := cell.ColSpan
			if cs < 1 {
				cs = 1
			}
			c += cs
		}
		if c > totalCols {
			totalCols = c
		}
	}

	dto := &WordTableDTO{
		Align:       tbl.Align.String(),
		WidthPt:     tbl.WidthPt,
		WidthPct:    tbl.WidthPct,
		IndentPt:    tbl.IndentPt,
		ColWidthsPt: append([]float64(nil), tbl.ColWidthsPt...),
		Rows:        make([]WordTableRowDTO, 0, len(tbl.Rows)),
	}
	if tbl.Borders != nil {
		dto.BorderTop = formatBorderCSS(tbl.Borders.Top)
		dto.BorderRight = formatBorderCSS(tbl.Borders.Right)
		dto.BorderBottom = formatBorderCSS(tbl.Borders.Bottom)
		dto.BorderLeft = formatBorderCSS(tbl.Borders.Left)
	}

	totalRows := len(tbl.Rows)
	for rIdx, row := range tbl.Rows {
		rowDTO := WordTableRowDTO{
			IsHeader: row.IsHeader,
			HeightPt: row.HeightPt,
			Cells:    make([]WordTableCellDTO, 0, len(row.Cells)),
		}
		colIdx := 0
		for cIdx, cell := range row.Cells {
			cs := cell.ColSpan
			if cs < 1 {
				cs = 1
			}
			if cell.VMerge == "continue" {
				colIdx += cs
				continue
			}
			rs := 1
			if rIdx < len(rowSpans) && cIdx < len(rowSpans[rIdx]) && rowSpans[rIdx][cIdx] > 1 {
				rs = rowSpans[rIdx][cIdx]
			}
			stShading, stVAlign, stAlign, stChar, _, stBorders := resolveCellTableStyle(styleChain, tbl, row, cell, rIdx, totalRows, colIdx, totalCols)
			shd := cell.ShadingHex
			if shd == "" {
				shd = stShading
			}
			shdNorm := ""
			if n := normalizeHexColor(shd); n != "" && !strings.EqualFold(n, "auto") {
				shdNorm = "#" + n
			}
			va := renderVAlignCSS(cell.VAlign)
			if va == "" {
				va = renderVAlignCSS(stVAlign)
			}
			borders := mergeBorderBoxes(stBorders, cell.Borders)

			cDTO := WordTableCellDTO{
				ColSpan:  cs,
				RowSpan:  rs,
				IsHeader: row.IsHeader,
				VAlign:   va,
				Shading:  shdNorm,
				WidthPt:  cell.WidthPt,
				Blocks:   b.convertRawBlocks(cell.Blocks, stChar),
			}
			if stAlign != AlignUnset {
				cDTO.Align = stAlign.String()
			}
			if borders != nil {
				cDTO.BorderTop = formatBorderCSS(borders.Top)
				cDTO.BorderRight = formatBorderCSS(borders.Right)
				cDTO.BorderBottom = formatBorderCSS(borders.Bottom)
				cDTO.BorderLeft = formatBorderCSS(borders.Left)
			}
			rowDTO.Cells = append(rowDTO.Cells, cDTO)
			colIdx += cs
		}
		dto.Rows = append(dto.Rows, rowDTO)
	}
	return dto
}

func safeHyperlink(raw string) string {
	h := strings.TrimSpace(raw)
	if h == "" || !safeHref(h) {
		return ""
	}
	return h
}

func paragraphDTOPlainText(p *WordParagraphDTO) string {
	if p == nil {
		return ""
	}
	var sb strings.Builder
	for _, r := range p.Runs {
		if r.Text != "" {
			sb.WriteString(r.Text)
		}
	}
	return sb.String()
}

func formatFloatPt(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64) + "pt"
}

func formatFloatPlain(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
