package worddoc

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// ResolvedParagraph holds fully cascaded properties for a single paragraph.
type ResolvedParagraph struct {
	Para         ParaProps
	BaseChar     CharProps
	HeadingLevel int // 0 = non-heading, 1..6 = h1..h6
	IsTitle      bool
	ListNumID    *int
	ListLevel    int
	ListFormat   string
	ListMarker   string
	ListCounter  int
	IsListItem   bool
}

// ResolvedChar holds fully cascaded character formatting for a single run.
type ResolvedChar struct {
	FontFamily   string
	FontSizePt   float64
	HasSizeDiff  bool
	Bold         bool
	DirectBold   bool
	Italic       bool
	Underline      bool
	UnderlineStyle string
	Strike         bool
	Caps         bool
	SmallCaps    bool
	Hidden       bool
	WebHidden    bool
	RTL          bool
	ColorHex     string
	HighlightHex string
	VertAlign    string // "", "superscript", "subscript"
}

func findStyle(doc *Document, id string) *Style {
	if doc == nil || id == "" {
		return nil
	}
	if st, ok := doc.Styles[id]; ok {
		return st
	}
	if mapped, ok := doc.StyleAliases[normalizeStyleKey(id)]; ok {
		return doc.Styles[mapped]
	}
	return nil
}

// EffectiveBodyFontSize returns the document's baseline body font size in pt.
func EffectiveBodyFontSize(doc *Document) float64 {
	if doc == nil {
		return 11.0
	}
	if st := findStyle(doc, "Normal"); st != nil && st.Char.FontSizePt != nil && *st.Char.FontSizePt > 0 {
		return *st.Char.FontSizePt
	}
	if st := findStyle(doc, "Standard"); st != nil && st.Char.FontSizePt != nil && *st.Char.FontSizePt > 0 {
		return *st.Char.FontSizePt
	}
	if doc.Defaults.Char.FontSizePt != nil && *doc.Defaults.Char.FontSizePt > 0 {
		return *doc.Defaults.Char.FontSizePt
	}
	if doc.Defaults.BodyFontSizePt > 0 {
		return doc.Defaults.BodyFontSizePt
	}
	return 11.0
}

// EffectiveBodyFontFamily returns the document's baseline font family if defined.
func EffectiveBodyFontFamily(doc *Document) string {
	if doc == nil {
		return ""
	}
	if st := findStyle(doc, "Normal"); st != nil && st.Char.FontFamily != "" {
		return st.Char.FontFamily
	}
	if st := findStyle(doc, "Standard"); st != nil && st.Char.FontFamily != "" {
		return st.Char.FontFamily
	}
	return doc.Defaults.Char.FontFamily
}

// ResolveStyle walks a style's BasedOn inheritance chain (base -> derived)
// starting from docDefaults and returns merged ParaProps and CharProps.
func ResolveStyle(doc *Document, styleID string) (ParaProps, CharProps) {
	if doc == nil {
		return ParaProps{}, CharProps{}
	}
	chain := collectStyleChain(doc, styleID)
	para := doc.Defaults.Para
	char := doc.Defaults.Char
	for _, st := range chain {
		para = mergeParaProps(para, st.Para)
		char = mergeCharProps(char, st.Char)
	}
	return para, char
}

func collectStyleChain(doc *Document, styleID string) []*Style {
	if doc == nil || styleID == "" {
		return nil
	}
	visited := make(map[string]bool)
	var rev []*Style
	curID := styleID
	for depth := 0; depth < MaxStyleChainDepth && curID != ""; depth++ {
		st := findStyle(doc, curID)
		if st == nil || visited[st.ID] {
			break
		}
		visited[st.ID] = true
		rev = append(rev, st)
		curID = st.BasedOn
	}
	// Reverse to get base -> derived order.
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func mergeParaProps(base ParaProps, over ParaProps) ParaProps {
	out := base
	if over.StyleID != "" {
		out.StyleID = over.StyleID
	}
	if over.Align != AlignUnset {
		out.Align = over.Align
	}
	if over.OutlineLevel != nil {
		out.OutlineLevel = intPtr(*over.OutlineLevel)
	}
	if over.HeadingRole != "" {
		out.HeadingRole = over.HeadingRole
	}
	if over.IndentLeftPt != nil {
		out.IndentLeftPt = floatPtr(*over.IndentLeftPt)
	}
	if over.IndentRightPt != nil {
		out.IndentRightPt = floatPtr(*over.IndentRightPt)
	}
	if over.FirstLinePt != nil {
		out.FirstLinePt = floatPtr(*over.FirstLinePt)
	}
	if over.IndentLeftChars != nil {
		out.IndentLeftChars = floatPtr(*over.IndentLeftChars)
	}
	if over.IndentRightChars != nil {
		out.IndentRightChars = floatPtr(*over.IndentRightChars)
	}
	if over.FirstLineChars != nil {
		out.FirstLineChars = floatPtr(*over.FirstLineChars)
	}
	if over.SpaceBeforePt != nil {
		out.SpaceBeforePt = floatPtr(*over.SpaceBeforePt)
	}
	if over.SpaceAfterPt != nil {
		out.SpaceAfterPt = floatPtr(*over.SpaceAfterPt)
	}
	if over.LineSpacingMult != nil {
		out.LineSpacingMult = floatPtr(*over.LineSpacingMult)
	}
	if over.LineSpacingPt != nil {
		out.LineSpacingPt = floatPtr(*over.LineSpacingPt)
	}
	if over.ShadingHex != "" {
		out.ShadingHex = over.ShadingHex
	}
	if over.HasLeftBorder {
		out.HasLeftBorder = true
	}
	if over.Borders != nil {
		out.Borders = mergeBorderBoxes(out.Borders, over.Borders)
	}
	if len(over.Tabs) > 0 {
		out.Tabs = over.Tabs
	}
	out.KeepLines = out.KeepLines.Apply(over.KeepLines)
	out.KeepNext = out.KeepNext.Apply(over.KeepNext)
	out.PageBreakBefore = out.PageBreakBefore.Apply(over.PageBreakBefore)
	out.Bidi = out.Bidi.Apply(over.Bidi)
	out.MarkHidden = out.MarkHidden.Apply(over.MarkHidden)
	if over.DropCap != "" {
		out.DropCap = over.DropCap
	}
	if over.DropCapLines > 0 {
		out.DropCapLines = over.DropCapLines
	}
	if over.NumID != nil {
		out.NumID = intPtr(*over.NumID)
	}
	if over.NumLevel != nil {
		out.NumLevel = intPtr(*over.NumLevel)
	}
	if over.SuppressNum {
		out.SuppressNum = true
	}
	return out
}

func mergeCharProps(base CharProps, over CharProps) CharProps {
	out := base
	if over.StyleID != "" {
		out.StyleID = over.StyleID
	}
	if over.FontFamily != "" {
		out.FontFamily = over.FontFamily
	}
	if over.FontEastAsia != "" {
		out.FontEastAsia = over.FontEastAsia
	}
	if over.FontCS != "" {
		out.FontCS = over.FontCS
	}
	if over.FontSizePt != nil {
		out.FontSizePt = floatPtr(*over.FontSizePt)
	}
	if over.FontSizeCSPt != nil {
		out.FontSizeCSPt = floatPtr(*over.FontSizeCSPt)
	}
	out.Bold = out.Bold.Apply(over.Bold)
	out.BoldCS = out.BoldCS.Apply(over.BoldCS)
	out.Italic = out.Italic.Apply(over.Italic)
	out.ItalicCS = out.ItalicCS.Apply(over.ItalicCS)
	out.Strike = out.Strike.Apply(over.Strike)
	out.Caps = out.Caps.Apply(over.Caps)
	out.SmallCaps = out.SmallCaps.Apply(over.SmallCaps)
	out.Hidden = out.Hidden.Apply(over.Hidden)
	out.WebHidden = out.WebHidden.Apply(over.WebHidden)
	out.RTL = out.RTL.Apply(over.RTL)
	if over.Underline != "" {
		out.Underline = over.Underline
	}
	if over.ColorHex != "" {
		out.ColorHex = over.ColorHex
	}
	if over.HighlightHex != "" {
		out.HighlightHex = over.HighlightHex
	}
	if over.VertAlign != "" {
		out.VertAlign = over.VertAlign
	}
	return out
}

// ResolveParagraph computes effective paragraph & base character properties,
// heading level, and list metadata (without advancing stateful counters).
func mergeListLevelIntoStylePara(stylePara ParaProps, lvl *NumLevel, isStyledHeading bool) ParaProps {
	if lvl == nil || (isStyledHeading && lvl.Format == "none") {
		return stylePara
	}
	if !isStyledHeading {
		return mergeParaProps(stylePara, lvl.Para)
	}
	// When a numbered heading style defines its own explicit indent (e.g. u1 w:left="1699" w:hanging="1699"),
	// ECMA-376 gives the paragraph style priority over the abstract numbering level's fallback indent.
	savedLeft, savedFirst := stylePara.IndentLeftPt, stylePara.FirstLinePt
	merged := mergeParaProps(stylePara, lvl.Para)
	if savedLeft != nil {
		merged.IndentLeftPt = savedLeft
	}
	if savedFirst != nil {
		merged.FirstLinePt = savedFirst
	}
	return merged
}

func ResolveParagraph(doc *Document, p *Paragraph) ResolvedParagraph {
	if p == nil {
		return ResolvedParagraph{}
	}
	styleID := p.Props.StyleID
	if (styleID == "" || findStyle(doc, styleID) == nil) && doc != nil {
		if findStyle(doc, "Normal") != nil {
			styleID = "Normal"
		} else if findStyle(doc, "Standard") != nil {
			styleID = "Standard"
		}
	}
	stylePara, styleChar := ResolveStyle(doc, styleID)

	// Inherit list level paragraph indent before direct paragraph overrides,
	// unless the paragraph is a heading with numFmt="none" (e.g. LibreOffice outline list).
	preMerged := mergeParaProps(stylePara, p.Props)
	lvl := lookupListLevel(doc, preMerged.NumID, preMerged.NumLevel)
	isStyledHeading := stylePara.OutlineLevel != nil || stylePara.HeadingRole == "title"
	stylePara = mergeListLevelIntoStylePara(stylePara, lvl, isStyledHeading)

	effPara := mergeParaProps(stylePara, p.Props)

	// Non-zero OOXML *Chars indents override twips indents, scaled by resolved style font size.
	charSizePt := EffectiveBodyFontSize(doc)
	if charSizePt <= 0 {
		charSizePt = 12.0
	}
	if styleChar.FontSizePt != nil && *styleChar.FontSizePt > 0 {
		charSizePt = *styleChar.FontSizePt
	}
	if charSizePt < 1.0 {
		charSizePt = 1.0
	} else if charSizePt > 1638.0 {
		charSizePt = 1638.0
	}
	clampInd := func(pt float64) float64 {
		if pt < -1584.0 {
			return -1584.0
		}
		if pt > 1584.0 {
			return 1584.0
		}
		return pt
	}
	if effPara.IndentLeftChars != nil && *effPara.IndentLeftChars != 0 {
		effPara.IndentLeftPt = floatPtr(clampInd(*effPara.IndentLeftChars * charSizePt))
	}
	if effPara.IndentRightChars != nil && *effPara.IndentRightChars != 0 {
		effPara.IndentRightPt = floatPtr(clampInd(*effPara.IndentRightChars * charSizePt))
	}
	if effPara.FirstLineChars != nil && *effPara.FirstLineChars != 0 {
		effPara.FirstLinePt = floatPtr(clampInd(*effPara.FirstLineChars * charSizePt))
	}

	res := ResolvedParagraph{
		Para:     effPara,
		BaseChar: styleChar,
	}

	// Heading calculation: TOC paragraphs NEVER become headings.
	if !p.InTOC && effPara.HeadingRole != "toc" {
		if effPara.OutlineLevel != nil {
			ol := *effPara.OutlineLevel
			if ol >= 0 && ol <= 8 {
				lvlOut := ol + 1
				if lvlOut > 6 {
					lvlOut = 6
				}
				res.HeadingLevel = lvlOut
			}
			// ol == 9 explicitly marks body text per ECMA-376.
		} else if effPara.HeadingRole == "title" {
			res.HeadingLevel = 1
			res.IsTitle = true
		}
	}

	// List resolution: NumID == 0 or SuppressNum disables list rendering.
	if !effPara.SuppressNum && effPara.NumID != nil && *effPara.NumID > 0 {
		lvlIdx := 0
		if effPara.NumLevel != nil && *effPara.NumLevel >= 0 && *effPara.NumLevel <= 8 {
			lvlIdx = *effPara.NumLevel
		}
		res.ListNumID = intPtr(*effPara.NumID)
		res.ListLevel = lvlIdx
		if lvl != nil {
			res.ListFormat = lvl.Format
			if lvl.Format != "none" {
				res.IsListItem = true
			}
		} else {
			res.ListFormat = "bullet"
			res.IsListItem = true
		}
	} else if !effPara.SuppressNum && effPara.NumID == nil && effPara.NumLevel != nil {
		// Synthetic documents/fragments with bare <w:ilvl> and no styles/numbering fall back to bullet list.
		res.ListLevel = *effPara.NumLevel
		res.ListFormat = "bullet"
		res.ListMarker = "•"
		res.IsListItem = true
	}

	return res
}

func rgbHex(r, g, b byte) string {
	const digits = "0123456789ABCDEF"
	var buf [6]byte
	buf[0] = digits[r>>4]
	buf[1] = digits[r&0x0F]
	buf[2] = digits[g>>4]
	buf[3] = digits[g&0x0F]
	buf[4] = digits[b>>4]
	buf[5] = digits[b&0x0F]
	return string(buf[:])
}

func mergeBorderBoxes(base, over *BorderBox) *BorderBox {
	if over == nil {
		return base
	}
	if base == nil {
		cp := *over
		return &cp
	}
	cp := *base
	if over.Top != nil {
		cp.Top = over.Top
	}
	if over.Left != nil {
		cp.Left = over.Left
	}
	if over.Bottom != nil {
		cp.Bottom = over.Bottom
	}
	if over.Right != nil {
		cp.Right = over.Right
	}
	if over.InsideH != nil {
		cp.InsideH = over.InsideH
	}
	if over.InsideV != nil {
		cp.InsideV = over.InsideV
	}
	if over.Between != nil {
		cp.Between = over.Between
	}
	return &cp
}

type resolvedStylePair struct {
	para ParaProps
	char CharProps
}

type styleCache struct {
	doc            *Document
	bodySizePt     float64
	defaultStyleID string
	styles         map[string]resolvedStylePair
	charDiffs      map[string]CharProps
}

func newStyleCache(doc *Document) *styleCache {
	defID := ""
	if doc != nil {
		if findStyle(doc, "Normal") != nil {
			defID = "Normal"
		} else if findStyle(doc, "Standard") != nil {
			defID = "Standard"
		}
	}
	return &styleCache{
		doc:            doc,
		bodySizePt:     EffectiveBodyFontSize(doc),
		defaultStyleID: defID,
		styles:         make(map[string]resolvedStylePair, 16),
		charDiffs:      make(map[string]CharProps, 16),
	}
}

func (sc *styleCache) resolveStyle(styleID string) (ParaProps, CharProps) {
	if sc == nil || sc.doc == nil {
		return ParaProps{}, CharProps{}
	}
	if pair, ok := sc.styles[styleID]; ok {
		return pair.para, pair.char
	}
	para, char := ResolveStyle(sc.doc, styleID)
	sc.styles[styleID] = resolvedStylePair{para: para, char: char}
	return para, char
}

func (sc *styleCache) resolveParagraph(p *Paragraph) ResolvedParagraph {
	if sc == nil || p == nil {
		return ResolveParagraph(nil, p)
	}
	styleID := p.Props.StyleID
	if (styleID == "" || findStyle(sc.doc, styleID) == nil) && sc.defaultStyleID != "" {
		styleID = sc.defaultStyleID
	}
	stylePara, styleChar := sc.resolveStyle(styleID)

	preMerged := mergeParaProps(stylePara, p.Props)
	lvl := lookupListLevel(sc.doc, preMerged.NumID, preMerged.NumLevel)
	isStyledHeading := stylePara.OutlineLevel != nil || stylePara.HeadingRole == "title"
	stylePara = mergeListLevelIntoStylePara(stylePara, lvl, isStyledHeading)

	effPara := mergeParaProps(stylePara, p.Props)
	res := ResolvedParagraph{
		Para:     effPara,
		BaseChar: styleChar,
	}

	if !p.InTOC && effPara.HeadingRole != "toc" {
		if effPara.OutlineLevel != nil {
			ol := *effPara.OutlineLevel
			if ol >= 0 && ol <= 8 {
				lvlOut := ol + 1
				if lvlOut > 6 {
					lvlOut = 6
				}
				res.HeadingLevel = lvlOut
			}
		} else if effPara.HeadingRole == "title" {
			res.HeadingLevel = 1
			res.IsTitle = true
		}
	}

	if !effPara.SuppressNum && effPara.NumID != nil && *effPara.NumID > 0 {
		lvlIdx := 0
		if effPara.NumLevel != nil && *effPara.NumLevel >= 0 && *effPara.NumLevel <= 8 {
			lvlIdx = *effPara.NumLevel
		}
		res.ListNumID = intPtr(*effPara.NumID)
		res.ListLevel = lvlIdx
		if lvl != nil {
			res.ListFormat = lvl.Format
			if lvl.Format != "none" {
				res.IsListItem = true
			}
		} else {
			res.ListFormat = "bullet"
			res.IsListItem = true
		}
	} else if !effPara.SuppressNum && effPara.NumID == nil && effPara.NumLevel != nil {
		res.ListLevel = *effPara.NumLevel
		res.ListFormat = "bullet"
		res.ListMarker = "•"
		res.IsListItem = true
	}

	return res
}

func (sc *styleCache) resolveRun(paraChar CharProps, r *Run) ResolvedChar {
	eff := paraChar
	if r != nil {
		if r.Props.StyleID != "" {
			diff, ok := sc.charDiffs[r.Props.StyleID]
			if !ok {
				diff = explicitCharStyleDiff(sc.doc, r.Props.StyleID, CharProps{})
				sc.charDiffs[r.Props.StyleID] = diff
			}
			eff = mergeCharProps(eff, diff)
		}
		eff = mergeCharProps(eff, r.Props)
	}
	return finalizeResolvedChar(eff, r, sc.bodySizePt)
}

// ResolveRun cascades paragraph base character props -> character style chain -> direct run props.
func ResolveRun(doc *Document, paraChar CharProps, r *Run) ResolvedChar {
	eff := paraChar
	if r != nil {
		if r.Props.StyleID != "" {
			// Only apply explicit properties set by character style chain over paraChar.
			eff = mergeCharProps(eff, explicitCharStyleDiff(doc, r.Props.StyleID, CharProps{}))
		}
		eff = mergeCharProps(eff, r.Props)
	}
	return finalizeResolvedChar(eff, r, EffectiveBodyFontSize(doc))
}

func containsComplexScript(s string) bool {
	for _, r := range s {
		if (r >= 0x0590 && r <= 0x0EFF) || (r >= 0xFB1D && r <= 0xFEFF) {
			return true
		}
	}
	return false
}

func containsCJK(s string) bool {
	for _, r := range s {
		if (r >= 0x3040 && r <= 0x30FF) || (r >= 0x3400 && r <= 0x9FFF) || (r >= 0xAC00 && r <= 0xD7AF) {
			return true
		}
	}
	return false
}

func finalizeResolvedChar(eff CharProps, r *Run, bodySize float64) ResolvedChar {
	isCS := eff.RTL.IsTrue() || (r != nil && containsComplexScript(r.Text))
	isCJK := !isCS && r != nil && containsCJK(r.Text)

	fontSize := bodySize
	hasSizeDiff := false
	sizePtr := eff.FontSizePt
	if isCS && eff.FontSizeCSPt != nil && *eff.FontSizeCSPt > 0 {
		sizePtr = eff.FontSizeCSPt
	} else if sizePtr == nil && eff.FontSizeCSPt != nil {
		sizePtr = eff.FontSizeCSPt
	}
	if sizePtr != nil && *sizePtr > 0 {
		fontSize = *sizePtr
		ratio := fontSize / bodySize
		if ratio < 0.92 || ratio > 1.08 {
			hasSizeDiff = true
		}
	}

	fontFamily := eff.FontFamily
	if isCS {
		if eff.FontCS != "" {
			fontFamily = eff.FontCS
		} else if fontFamily == "" {
			fontFamily = eff.FontEastAsia
		}
	} else if isCJK {
		if eff.FontEastAsia != "" {
			fontFamily = eff.FontEastAsia
		} else if fontFamily == "" {
			fontFamily = eff.FontCS
		}
	} else if fontFamily == "" {
		if eff.FontEastAsia != "" {
			fontFamily = eff.FontEastAsia
		} else {
			fontFamily = eff.FontCS
		}
	}

	bold := eff.Bold.IsTrue()
	if isCS && eff.BoldCS != TriUnset {
		bold = eff.BoldCS.IsTrue()
	}
	italic := eff.Italic.IsTrue()
	if isCS && eff.ItalicCS != TriUnset {
		italic = eff.ItalicCS.IsTrue()
	}

	color := normalizeHexColor(eff.ColorHex)
	if isNearBlackHex(color) {
		color = ""
	}
	highlight := normalizeHexColor(eff.HighlightHex)

	va := ""
	if eff.VertAlign == "superscript" || eff.VertAlign == "subscript" {
		va = eff.VertAlign
	}

	return ResolvedChar{
		FontFamily:     fontFamily,
		FontSizePt:     fontSize,
		HasSizeDiff:    hasSizeDiff,
		Bold:           bold,
		DirectBold:     r != nil && r.Props.Bold.IsTrue(),
		Italic:         italic,
		Underline:      eff.Underline != "" && eff.Underline != "none",
		UnderlineStyle: eff.Underline,
		Strike:         eff.Strike.IsTrue(),
		Caps:           eff.Caps.IsTrue(),
		SmallCaps:      eff.SmallCaps.IsTrue(),
		Hidden:         eff.Hidden.IsTrue(),
		WebHidden:      eff.WebHidden.IsTrue(),
		RTL:            eff.RTL.IsTrue(),
		ColorHex:       color,
		HighlightHex:   highlight,
		VertAlign:      va,
	}
}

func explicitCharStyleDiff(doc *Document, styleID string, _ CharProps) CharProps {
	var out CharProps
	for _, st := range collectStyleChain(doc, styleID) {
		out = mergeCharProps(out, st.Char)
	}
	return out
}

func lookupListLevel(doc *Document, numID *int, numLevel *int) *NumLevel {
	if doc == nil || doc.Numbering == nil || numID == nil || *numID <= 0 {
		return nil
	}
	inst, ok := doc.Numbering.Nums[*numID]
	if !ok {
		// Fall back directly to Abstracts[numID] for simplified synthetic definitions (e.g. ODT).
		abs, okAbs := doc.Numbering.Abstracts[*numID]
		if !okAbs {
			return nil
		}
		lvlIdx := 0
		if numLevel != nil {
			lvlIdx = *numLevel
		}
		return abs.Levels[lvlIdx]
	}
	abs, ok := doc.Numbering.Abstracts[inst.AbstractNumID]
	if !ok {
		return nil
	}
	lvlIdx := 0
	if numLevel != nil {
		lvlIdx = *numLevel
	}
	if inst.LevelOverrides != nil {
		if ovLvl, okOv := inst.LevelOverrides[lvlIdx]; okOv && ovLvl != nil {
			return ovLvl
		}
	}
	return abs.Levels[lvlIdx]
}

// listTracker maintains per-numId/per-level counters across paragraphs in document order.
type listTracker struct {
	doc      *Document
	counters map[int][9]int
	started  map[int][9]bool
}

func newListTracker(doc *Document) *listTracker {
	return &listTracker{
		doc:      doc,
		counters: make(map[int][9]int),
		started:  make(map[int][9]bool),
	}
}

func (lt *listTracker) nextMarker(numID int, lvlIdx int) string {
	m, _ := lt.nextMarkerWithCount(numID, lvlIdx)
	return m
}

func (lt *listTracker) nextMarkerWithCount(numID int, lvlIdx int) (string, int) {
	if lvlIdx < 0 {
		lvlIdx = 0
	}
	if lvlIdx > 8 {
		lvlIdx = 8
	}
	c := lt.counters[numID]
	s := lt.started[numID]

	startVal := 1
	lvl := lookupListLevel(lt.doc, &numID, &lvlIdx)
	if lvl != nil && lvl.Start > 0 {
		startVal = lvl.Start
	}
	if lt.doc != nil && lt.doc.Numbering != nil {
		if inst, ok := lt.doc.Numbering.Nums[numID]; ok {
			if ov, okOv := inst.StartOverrides[lvlIdx]; okOv {
				startVal = ov
			}
		}
	}

	if !s[lvlIdx] {
		c[lvlIdx] = startVal
		s[lvlIdx] = true
	} else {
		c[lvlIdx]++
	}
	// Reset deeper levels when advancing an ancestor level, honoring lvlRestart when present.
	for d := lvlIdx + 1; d < 9; d++ {
		dLvl := lookupListLevel(lt.doc, &numID, &d)
		shouldReset := true
		if dLvl != nil && dLvl.LvlRestart != nil {
			if *dLvl.LvlRestart == 0 {
				shouldReset = false
			} else {
				shouldReset = (lvlIdx + 1) <= *dLvl.LvlRestart
			}
		}
		if shouldReset {
			s[d] = false
			c[d] = 0
		}
	}
	lt.counters[numID] = c
	lt.started[numID] = s
	countVal := c[lvlIdx]

	if lvl == nil {
		return "•", countVal
	}
	if lvl.Format == "none" {
		return "", countVal
	}
	if lvl.Format == "bullet" {
		b := NormalizeBulletString(lvl.LevelText)
		if b == "" {
			return "•", countVal
		}
		return b, countVal
	}

	if lvl.LevelText == "" {
		return FormatCounter(lvl.Format, c[lvlIdx]) + ".", countVal
	}

	out := lvl.LevelText
	for i := 0; i < 9; i++ {
		placeholder := "%" + strconv.Itoa(i+1)
		if !strings.Contains(out, placeholder) {
			continue
		}
		stepLvl := lookupListLevel(lt.doc, &numID, &i)
		val := c[i]
		if !s[i] {
			val = 1
			if stepLvl != nil && stepLvl.Start > 0 {
				val = stepLvl.Start
			}
		}
		fmtName := "decimal"
		if lvl.IsLegal && i < lvlIdx {
			fmtName = "decimal"
		} else if stepLvl != nil && stepLvl.Format != "" {
			fmtName = stepLvl.Format
		}
		out = strings.ReplaceAll(out, placeholder, FormatCounter(fmtName, val))
	}
	return out, countVal
}

// FormatCounter formats a 1-based counter according to OOXML/MSONFC numbering styles.
func FormatCounter(format string, value int) string {
	if value <= 0 {
		value = 1
	}
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "bullet":
		return "•"
	case "none":
		return ""
	case "decimalzero":
		if value < 10 {
			return fmt.Sprintf("0%d", value)
		}
		return strconv.Itoa(value)
	case "lowerletter":
		return toAlphaCounter(value, false)
	case "upperletter":
		return toAlphaCounter(value, true)
	case "lowerroman":
		return strings.ToLower(toRomanCounter(value))
	case "upperroman":
		return toRomanCounter(value)
	case "ordinal":
		return formatOrdinalCounter(value)
	default:
		return strconv.Itoa(value)
	}
}

func formatOrdinalCounter(n int) string {
	mod100 := n % 100
	if mod100 >= 11 && mod100 <= 13 {
		return strconv.Itoa(n) + "th"
	}
	switch n % 10 {
	case 1:
		return strconv.Itoa(n) + "st"
	case 2:
		return strconv.Itoa(n) + "nd"
	case 3:
		return strconv.Itoa(n) + "rd"
	default:
		return strconv.Itoa(n) + "th"
	}
}

func toAlphaCounter(n int, upper bool) string {
	if n <= 0 {
		return ""
	}
	idx := (n - 1) % 26
	repeat := ((n - 1) / 26) + 1
	ch := byte('a' + idx)
	if upper {
		ch = byte('A' + idx)
	}
	return strings.Repeat(string(ch), repeat)
}

func toRomanCounter(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i := range vals {
		for n >= vals[i] {
			b.WriteString(syms[i])
			n -= vals[i]
		}
	}
	return b.String()
}

// BulletRune maps Symbol / Wingdings private-use glyphs to standard Unicode bullets.
func BulletRune(r rune) rune {
	if r >= 0xF000 && r <= 0xF0FF {
		switch r & 0x00FF {
		case 0xB7, 0x9F:
			return '•'
		case 0xA7, 0x6E, 0x71:
			return '▪'
		case 0x6F, 0xA1:
			return '○'
		case 0x77, 0x78, 0x6C:
			return '●'
		case 0xD8, 0xE0, 0xFE:
			return '➢'
		case 0xFC:
			return '✓'
		case 0x76, 0x75:
			return '❖'
		case 0x2B:
			return '+'
		case 0x2D:
			return '–'
		default:
			return '•'
		}
	}
	return r
}

// NormalizeBulletString replaces private-use Symbol/Wingdings runes inside a string.
func NormalizeBulletString(s string) string {
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(BulletRune(r))
	}
	return strings.TrimSpace(b.String())
}

// CleanOfficeArtifacts normalizes garbled Word/Symbol bullet artifacts without hurting Unicode/Vietnamese text.
func CleanOfficeArtifacts(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	lines := strings.Split(s, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		for _, prefix := range []string{"□?", "□ ?", "o\t", "\uF0B7", "\uF0A7", "\uF06F", "\uF076", "\uF0D8"} {
			if strings.HasPrefix(trimmed, prefix) {
				rest := strings.TrimLeftFunc(strings.TrimPrefix(trimmed, prefix), unicode.IsSpace)
				trimmed = "• " + rest
				break
			}
		}
		lines[i] = trimmed
	}
	return strings.Join(lines, "\n")
}

func hexNibble(b byte) byte {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	default:
		return 0xFF
	}
}

func isNearBlackHex(c string) bool {
	if len(c) != 6 {
		return false
	}
	r0, r1 := hexNibble(c[0]), hexNibble(c[1])
	g0, g1 := hexNibble(c[2]), hexNibble(c[3])
	b0, b1 := hexNibble(c[4]), hexNibble(c[5])
	if (r0|r1|g0|g1|b0|b1)&0xF0 != 0 {
		return false
	}
	return (r0<<4|r1) <= 0x1A && (g0<<4|g1) <= 0x1A && (b0<<4|b1) <= 0x1A
}

// normalizeHexColor strictly accepts 6-digit (or 3-digit shorthand) RGB hex strings
// and returns uppercase RRGGBB, or "" for any non-hex value (e.g. "auto", "none", or untrusted input).
func normalizeHexColor(c string) string {
	c = strings.TrimSpace(strings.TrimPrefix(c, "#"))
	isHex := func(b byte) bool {
		return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
	}
	switch len(c) {
	case 6:
		hasLower := false
		for i := 0; i < 6; i++ {
			b := c[i]
			if b >= '0' && b <= '9' || b >= 'A' && b <= 'F' {
				continue
			}
			if b >= 'a' && b <= 'f' {
				hasLower = true
				continue
			}
			return ""
		}
		if !hasLower {
			return c
		}
		return strings.ToUpper(c)
	case 3:
		for i := 0; i < 3; i++ {
			if !isHex(c[i]) {
				return ""
			}
		}
		up := strings.ToUpper(c)
		return string([]byte{up[0], up[0], up[1], up[1], up[2], up[2]})
	default:
		return ""
	}
}

func parseTableCellVAlign(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "top":
		return "top"
	case "center", "middle":
		return "center"
	case "bottom":
		return "bottom"
	case "baseline":
		return "baseline"
	default:
		return ""
	}
}

func renderVAlignCSS(raw string) string {
	switch parseTableCellVAlign(raw) {
	case "top":
		return "top"
	case "center":
		return "middle"
	case "bottom":
		return "bottom"
	case "baseline":
		return "baseline"
	default:
		return ""
	}
}
