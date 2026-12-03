package deckdoc

import (
	"maps"
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"path"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ParsePPTXBytes parses an OOXML presentation (.pptx, .pptm, .potx, .potm, .ppsx, .ppsm).
func ParsePPTXBytes(data []byte) (*Deck, error) {
	return parsePPTXBytesWithOpts(data, false)
}

// ParsePPTXBytesForRender parses slides/layouts/charts without decompressing embedded ppt/media binary assets.
func ParsePPTXBytesForRender(data []byte) (*Deck, error) {
	return parsePPTXBytesWithOpts(data, true)
}

func parsePPTXBytesWithOpts(data []byte, skipAssets bool) (*Deck, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty pptx data")
	}
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("pptx size %d exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return nil, fmt.Errorf("presentation appears to be OLE2 binary or RM/DRM-encrypted (EncryptedPackage)")
	}
	zr, err := openZipReaderBounded(data)
	if err != nil {
		return nil, fmt.Errorf("open pptx zip: %w", err)
	}
	return parsePPTXZipWithOpts(zr, skipAssets)
}

func parsePPTXZip(zr *zip.Reader) (*Deck, error) {
	return parsePPTXZipWithOpts(zr, false)
}

func parsePPTXZipWithOpts(zr *zip.Reader, skipAssets bool) (*Deck, error) {
	files := readZipFileMap(zr)
	deck := NewDeck(FormatPPTX)
	docAssets := make(map[string]struct{})
	assetOrder := make([]string, 0)

	// 1. Package metadata (core.xml, app.xml)
	parsePPTXMetadata(files, &deck.Metadata)

	// 2. Presentation root + rels
	presBytes, ok := readZipEntry(files, "ppt/presentation.xml")
	if !ok {
		return nil, fmt.Errorf("pptx missing ppt/presentation.xml")
	}
	presRels := parseRelsFile(files, "ppt/presentation.xml")

	// Resolve global/default theme first if present
	var primaryTheme Theme
	var hasPrimaryTheme bool
	for _, rel := range presRels {
		if strings.HasSuffix(strings.ToLower(rel.Type), "/theme") {
			if tb, tok := readZipEntry(files, rel.Target); tok {
				primaryTheme = parsePPTXThemeXML(tb)
				hasPrimaryTheme = true
				break
			}
		}
	}
	if !hasPrimaryTheme {
		if tb, tok := readZipEntry(files, "ppt/theme/theme1.xml"); tok {
			primaryTheme = parsePPTXThemeXML(tb)
		} else {
			primaryTheme = deck.Theme
		}
	}
	deck.Theme = primaryTheme

	var slideOrderPaths []string
	dec := xml.NewDecoder(bytes.NewReader(presBytes))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "sldSz":
			if cx, ok := xAttrInt(se.Attr, "cx"); ok && cx > 0 {
				deck.SlideWidthPt = emuToPt(cx)
			}
			if cy, ok := xAttrInt(se.Attr, "cy"); ok && cy > 0 {
				deck.SlideHeightPt = emuToPt(cy)
			}
		case "defaultTextStyle":
			deck.Theme.DefaultText = parseTextListStyle(dec, "defaultTextStyle", deck.Theme, deck.Theme.ColorMap, &pptxParseCtx{rels: presRels, theme: deck.Theme, clrMap: deck.Theme.ColorMap})
		case "sldId":
			rid := xAttr(se.Attr, "id")
			for _, a := range se.Attr {
				if a.Name.Local == "id" && strings.Contains(a.Name.Space, "relationships") {
					rid = a.Value
					break
				}
			}
			if rel, found := presRels[rid]; found && rel.Target != "" {
				slideOrderPaths = append(slideOrderPaths, rel.Target)
			}
		}
	}

	if len(slideOrderPaths) == 0 {
		for k := range files {
			low := strings.ToLower(k)
			if strings.HasPrefix(low, "ppt/slides/slide") && strings.HasSuffix(low, ".xml") {
				slideOrderPaths = append(slideOrderPaths, k)
			}
		}
		sort.Slice(slideOrderPaths, func(i, j int) bool {
			return extractNumericSuffix(slideOrderPaths[i]) < extractNumericSuffix(slideOrderPaths[j])
		})
	}

	if len(slideOrderPaths) > MaxSlides {
		slideOrderPaths = slideOrderPaths[:MaxSlides]
	}

	masterCache := make(map[string]*pptxMaster)
	layoutCache := make(map[string]*pptxLayout)
	themeCache := make(map[string]Theme)
	var tableStyles map[string]*pptxTableStyleDef
	if tsb, ok := readZipEntry(files, "ppt/tableStyles.xml"); ok {
		tableStyles = parsePPTXTableStylesDefsXML(tsb)
	}
	slidePathToNum := make(map[string]int, len(slideOrderPaths))
	for i, sp := range slideOrderPaths {
		norm := strings.ToLower(strings.TrimLeft(path.Clean(strings.ReplaceAll(sp, "\\", "/")), "/"))
		slidePathToNum[norm] = i + 1
	}

	loadTheme := func(themePath string) Theme {
		if themePath == "" {
			return deck.Theme
		}
		if th, exists := themeCache[themePath]; exists {
			return th
		}
		if tb, ok := readZipEntry(files, themePath); ok {
			th := parsePPTXThemeXML(tb)
			if deck.Theme.DefaultText != nil {
				th.DefaultText = deck.Theme.DefaultText
			}
			themeCache[themePath] = th
			return th
		}
		return deck.Theme
	}

	clrMapCacheKey := func(path string, clrMap map[string]string) string {
		if len(clrMap) == 0 {
			return path
		}
		var b strings.Builder
		b.WriteString(path)
		for _, k := range []string{"bg1", "tx1", "bg2", "tx2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"} {
			b.WriteByte('|')
			b.WriteString(clrMap[k])
		}
		return b.String()
	}

	var loadMasterWithClrMap func(masterPath string, overrideClrMap map[string]string) *pptxMaster
	loadMasterWithClrMap = func(masterPath string, overrideClrMap map[string]string) *pptxMaster {
		if masterPath == "" {
			return nil
		}
		cacheKey := clrMapCacheKey(masterPath, overrideClrMap)
		if m, exists := masterCache[cacheKey]; exists {
			return m
		}
		raw, ok := readZipEntry(files, masterPath)
		if !ok {
			return nil
		}
		rels := parseRelsFile(files, masterPath)
		themePath := ""
		for _, r := range rels {
			if strings.HasSuffix(strings.ToLower(r.Type), "/theme") {
				themePath = r.Target
				break
			}
		}
		th := loadTheme(themePath)
		m := parsePPTXMasterXMLWithClrMap(raw, masterPath, themePath, th, overrideClrMap, rels, files, docAssets, &assetOrder)
		masterCache[cacheKey] = m
		return m
	}

	loadLayout := func(layoutPath string, overrideClrMap map[string]string) *pptxLayout {
		if layoutPath == "" {
			return nil
		}
		cacheKey := clrMapCacheKey(layoutPath, overrideClrMap)
		if l, exists := layoutCache[cacheKey]; exists {
			return l
		}
		raw, ok := readZipEntry(files, layoutPath)
		if !ok {
			return nil
		}
		rels := parseRelsFile(files, layoutPath)
		masterPath := ""
		for _, r := range rels {
			if strings.HasSuffix(strings.ToLower(r.Type), "/slidemaster") {
				masterPath = r.Target
				break
			}
		}
		master := loadMasterWithClrMap(masterPath, overrideClrMap)
		th := deck.Theme
		clrMap := copyColorMap(deck.Theme.ColorMap)
		if master != nil {
			th = loadTheme(master.ThemePath)
			if master.ColorMap != nil {
				clrMap = copyColorMap(master.ColorMap)
			}
		}
		if overrideClrMap != nil {
			maps.Copy(clrMap, overrideClrMap)
		}
		l := parsePPTXLayoutXML(raw, layoutPath, masterPath, th, clrMap, master, rels, files, docAssets, &assetOrder)
		// If layout itself overrides master clrMap without external slide override, re-resolve master with layout's clrMap.
		if overrideClrMap == nil && master != nil && clrMapCacheKey("", l.ColorMap) != clrMapCacheKey("", master.ColorMap) {
			master2 := loadMasterWithClrMap(masterPath, l.ColorMap)
			l = parsePPTXLayoutXML(raw, layoutPath, masterPath, th, l.ColorMap, master2, rels, files, docAssets, &assetOrder)
		}
		layoutCache[cacheKey] = l
		return l
	}

	// 3. Resolve shared layout/master/theme dependencies cleanly, then parse slides concurrently.
	type slideJob struct {
		idx       int
		slidePath string
		raw       []byte
		rels      map[string]pptxRel
		layout    *pptxLayout
		master    *pptxMaster
		theme     Theme
		clrMap    map[string]string
		notesRaw  []byte
		notesRels map[string]pptxRel
	}
	jobs := make([]slideJob, 0, len(slideOrderPaths))
	for idx, slidePath := range slideOrderPaths {
		raw, ok := readZipEntry(files, slidePath)
		if !ok {
			continue
		}
		rels := parseRelsFile(files, slidePath)
		var layoutPath, notesPath string
		for _, r := range rels {
			lowT := strings.ToLower(r.Type)
			if strings.HasSuffix(lowT, "/slidelayout") && layoutPath == "" {
				layoutPath = r.Target
			} else if strings.HasSuffix(lowT, "/notesslide") && notesPath == "" {
				notesPath = r.Target
			}
		}
		layout := loadLayout(layoutPath, nil)
		var master *pptxMaster
		if layout != nil && layout.MasterPath != "" {
			master = loadMasterWithClrMap(layout.MasterPath, layout.ColorMap)
		}

		th := deck.Theme
		clrMap := copyColorMap(deck.Theme.ColorMap)
		if master != nil {
			th = loadTheme(master.ThemePath)
			if master.ColorMap != nil {
				clrMap = copyColorMap(master.ColorMap)
			}
		}
		if layout != nil && layout.ColorMap != nil {
			clrMap = copyColorMap(layout.ColorMap)
		}
		if bytes.Contains(raw, []byte("overrideClrMapping")) {
			slideClrMap := copyColorMap(clrMap)
			scanClrMapAttrs(raw, "overrideClrMapping", slideClrMap)
			if clrMapCacheKey("", slideClrMap) != clrMapCacheKey("", clrMap) {
				clrMap = slideClrMap
				if layoutPath != "" {
					layout = loadLayout(layoutPath, clrMap)
					if layout != nil && layout.MasterPath != "" {
						master = loadMasterWithClrMap(layout.MasterPath, clrMap)
					}
				} else if master != nil {
					master = loadMasterWithClrMap(master.Path, clrMap)
				}
			}
		}
		var notesRaw []byte
		var notesRels map[string]pptxRel
		if notesPath != "" {
			if nb, nok := readZipEntry(files, notesPath); nok {
				notesRaw = nb
				notesRels = parseRelsFile(files, notesPath)
			}
		}
		jobs = append(jobs, slideJob{
			idx:       idx,
			slidePath: slidePath,
			raw:       raw,
			rels:      rels,
			layout:    layout,
			master:    master,
			theme:     th,
			clrMap:    clrMap,
			notesRaw:  notesRaw,
			notesRels: notesRels,
		})
	}

	parsedSlides := make([]Slide, len(jobs))
	slideAssets := make([][]string, len(jobs))
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if len(jobs) < workers {
		workers = len(jobs)
	}
	if workers <= 1 {
		for jIdx, job := range jobs {
			var localAssets []string
			sl := parsePPTXSlideXML(job.idx, job.raw, job.slidePath, job.theme, job.clrMap, job.master, job.layout, job.rels, files, tableStyles, slidePathToNum, nil, &localAssets)
			if len(job.notesRaw) > 0 {
				sl.Notes, sl.NotesParagraphs = parsePPTXNotesXML(job.notesRaw, job.theme, job.clrMap, job.notesRels)
			}
			parsedSlides[jIdx] = sl
			slideAssets[jIdx] = localAssets
		}
	} else {
		jobCh := make(chan int, len(jobs))
		for jIdx := range jobs {
			jobCh <- jIdx
		}
		close(jobCh)
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for jIdx := range jobCh {
					job := jobs[jIdx]
					var localAssets []string
					sl := parsePPTXSlideXML(job.idx, job.raw, job.slidePath, job.theme, job.clrMap, job.master, job.layout, job.rels, files, tableStyles, slidePathToNum, nil, &localAssets)
					if len(job.notesRaw) > 0 {
						sl.Notes, sl.NotesParagraphs = parsePPTXNotesXML(job.notesRaw, job.theme, job.clrMap, job.notesRels)
					}
					parsedSlides[jIdx] = sl
					slideAssets[jIdx] = localAssets
				}
			}()
		}
		wg.Wait()
	}
	deck.Slides = append(deck.Slides, parsedSlides...)

	if !skipAssets {
		for _, localAssets := range slideAssets {
			for _, ap := range localAssets {
				if _, exists := docAssets[ap]; !exists {
					docAssets[ap] = struct{}{}
					assetOrder = append(assetOrder, ap)
				}
			}
		}

		// 4. Register all encountered assets cleanly in order
		seenAssets := make(map[string]struct{})
		for _, ap := range assetOrder {
			norm := strings.TrimLeft(path.Clean(strings.ReplaceAll(ap, "\\", "/")), "/")
			if _, dup := seenAssets[norm]; dup {
				continue
			}
			seenAssets[norm] = struct{}{}
			if data, ok := readZipEntry(files, norm); ok {
				_, data = decompressMetafileIfGzip(norm, data)
				deck.AddAsset(EmbeddedAsset{
					Path:      norm,
					MediaType: MediaTypeForExt(norm),
					Data:      data,
				})
			}
		}
		// Include any unreferenced media/thumbnails in ppt/media/ so ListImages covers full archive assets
		var extra []string
		for k := range files {
			low := strings.ToLower(k)
			if strings.HasPrefix(low, "ppt/media/") && ClassifyMediaExt(low) != "" {
				if _, dup := seenAssets[k]; !dup {
					extra = append(extra, k)
				}
			}
		}
		sort.Strings(extra)
		for _, k := range extra {
			if data, ok := readZipEntry(files, k); ok {
				deck.AddAsset(EmbeddedAsset{
					Path:      k,
					MediaType: MediaTypeForExt(k),
					Data:      data,
				})
			}
		}
	}

	return deck, nil
}

func extractNumericSuffix(p string) int {
	base := path.Base(p)
	var num strings.Builder
	for _, r := range base {
		if r >= '0' && r <= '9' {
			num.WriteRune(r)
		}
	}
	if num.Len() == 0 {
		return 0
	}
	v, _ := strconv.Atoi(num.String())
	return v
}

func copyColorMap(in map[string]string) map[string]string {
	out := defaultColorMap()
	for k, v := range in {
		out[k] = v
	}
	return out
}

func applyClrMapAttrs(attrs []xml.Attr, clrMap map[string]string) {
	keys := []string{"bg1", "tx1", "bg2", "tx2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}
	for _, k := range keys {
		if v := xAttr(attrs, k); v != "" {
			clrMap[k] = v
		}
	}
}

func scanClrMapAttrs(raw []byte, targetLocal string, clrMap map[string]string) {
	if !bytes.Contains(raw, []byte(targetLocal)) {
		return
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == targetLocal {
			applyClrMapAttrs(se.Attr, clrMap)
			return
		}
	}
}

func parsePPTXMetadata(files map[string]*zip.File, meta *Metadata) {
	if coreBytes, ok := readZipEntry(files, "docProps/core.xml"); ok {
		dec := xml.NewDecoder(bytes.NewReader(coreBytes))
		var cur string
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				cur = t.Name.Local
			case xml.EndElement:
				cur = ""
			case xml.CharData:
				txt := strings.TrimSpace(string(t))
				if txt == "" {
					continue
				}
				switch cur {
				case "title":
					meta.Title += txt
				case "creator":
					meta.Author += txt
				case "subject":
					meta.Subject += txt
				case "description":
					meta.Description += txt
				case "keywords":
					meta.Keywords += txt
				}
			}
		}
	}
}

type pptxParseCtx struct {
	theme          Theme
	clrMap         map[string]string
	rels           map[string]pptxRel
	files          map[string]*zip.File
	master         *pptxMaster
	layout         *pptxLayout
	tableStyles    map[string]*pptxTableStyleDef
	slidePathToNum map[string]int
	slideNum       int
	docAssets      map[string]struct{}
	assetOrder     *[]string
	vmlImages      map[string]string
}

func (ctx *pptxParseCtx) recordAsset(ap string) {
	if ap == "" {
		return
	}
	if ctx.docAssets != nil {
		ctx.docAssets[ap] = struct{}{}
	}
	if ctx.assetOrder != nil {
		*ctx.assetOrder = append(*ctx.assetOrder, ap)
	}
}

func parsePPTXMasterXMLWithClrMap(raw []byte, masterPath, themePath string, theme Theme, overrideClrMap map[string]string, rels map[string]pptxRel, files map[string]*zip.File, docAssets map[string]struct{}, assetOrder *[]string) *pptxMaster {
	m := &pptxMaster{
		Path:      masterPath,
		ThemePath: themePath,
		ColorMap:  copyColorMap(theme.ColorMap),
	}
	// Pre-scan clrMap so colors in <p:bg> or <p:spTree> use the master map regardless of element order.
	scanClrMapAttrs(raw, "clrMap", m.ColorMap)
	for k, v := range overrideClrMap {
		m.ColorMap[k] = v
	}
	ctx := &pptxParseCtx{
		theme:      theme,
		clrMap:     m.ColorMap,
		rels:       rels,
		files:      files,
		docAssets:  docAssets,
		assetOrder: assetOrder,
	}

	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "clrMap":
			applyClrMapAttrs(se.Attr, m.ColorMap)
			for k, v := range overrideClrMap {
				m.ColorMap[k] = v
			}
			ctx.clrMap = m.ColorMap
		case "bg":
			m.Bg = parsePPTXBg(dec, ctx)
		case "spTree":
			elems, phs := parseSpTree(dec, ctx, true)
			m.BgShapes = elems
			m.Placeholders = phs
		case "titleStyle":
			m.TitleStyle = parseTextListStyle(dec, "titleStyle", ctx.theme, ctx.clrMap, ctx)
		case "bodyStyle":
			m.BodyStyle = parseTextListStyle(dec, "bodyStyle", ctx.theme, ctx.clrMap, ctx)
		case "otherStyle":
			m.OtherStyle = parseTextListStyle(dec, "otherStyle", ctx.theme, ctx.clrMap, ctx)
		}
	}
	return m
}

func parsePPTXLayoutXML(raw []byte, layoutPath, masterPath string, theme Theme, clrMap map[string]string, master *pptxMaster, rels map[string]pptxRel, files map[string]*zip.File, docAssets map[string]struct{}, assetOrder *[]string) *pptxLayout {
	l := &pptxLayout{
		Path:             layoutPath,
		Type:             "cust",
		MasterPath:       masterPath,
		ColorMap:         copyColorMap(clrMap),
		ShowMasterSp:     true,
		ShowMasterPhAnim: true,
	}
	scanClrMapAttrs(raw, "overrideClrMapping", l.ColorMap)
	ctx := &pptxParseCtx{
		theme:      theme,
		clrMap:     l.ColorMap,
		rels:       rels,
		files:      files,
		master:     master,
		docAssets:  docAssets,
		assetOrder: assetOrder,
	}

	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "sldLayout":
			if tp := xAttr(se.Attr, "type"); tp != "" {
				l.Type = tp
			}
			if v, ok := xAttrBool(se.Attr, "showMasterSp"); ok {
				l.ShowMasterSp = v
			}
			if v, ok := xAttrBool(se.Attr, "showMasterPhAnim"); ok {
				l.ShowMasterPhAnim = v
			}
			if nm := xAttr(se.Attr, "matchingName"); nm != "" {
				l.Name = nm
			}
		case "cSld":
			if nm := xAttr(se.Attr, "name"); nm != "" && l.Name == "" {
				l.Name = nm
			}
		case "overrideClrMapping":
			applyClrMapAttrs(se.Attr, l.ColorMap)
			ctx.clrMap = l.ColorMap
		case "bg":
			l.Bg = parsePPTXBg(dec, ctx)
		case "spTree":
			elems, phs := parseSpTree(dec, ctx, true)
			l.BgShapes = elems
			l.Placeholders = phs
		}
	}
	return l
}

func parsePPTXSlideXML(idx int, raw []byte, slidePath string, theme Theme, clrMap map[string]string, master *pptxMaster, layout *pptxLayout, rels map[string]pptxRel, files map[string]*zip.File, tableStyles map[string]*pptxTableStyleDef, slidePathToNum map[string]int, docAssets map[string]struct{}, assetOrder *[]string) Slide {
	sl := Slide{
		Index:  idx,
		Number: idx + 1,
	}
	effClrMap := copyColorMap(clrMap)
	showMasterPhAnim := true
	hasShowMasterPhAnim := false
	if layout != nil {
		sl.LayoutName = layout.Name
		sl.LayoutType = layout.Type
		showMasterPhAnim = layout.ShowMasterPhAnim
		if !layout.ShowMasterPhAnim {
			hasShowMasterPhAnim = true
		}
		if layout.ColorMap != nil {
			effClrMap = copyColorMap(layout.ColorMap)
		}
	}
	scanClrMapAttrs(raw, "overrideClrMapping", effClrMap)

	slideShowMasterSp := true
	layoutShowMasterSp := true
	if layout != nil && !layout.ShowMasterSp {
		layoutShowMasterSp = false
	}

	ctx := &pptxParseCtx{
		theme:          theme,
		clrMap:         effClrMap,
		rels:           rels,
		files:          files,
		master:         master,
		layout:         layout,
		tableStyles:    tableStyles,
		slidePathToNum: slidePathToNum,
		slideNum:       idx + 1,
		docAssets:      docAssets,
		assetOrder:     assetOrder,
	}
	for _, r := range rels {
		if strings.HasSuffix(strings.ToLower(r.Type), "/vmldrawing") && !strings.EqualFold(r.TargetMode, "External") {
			for spid, tgt := range parseVMLDrawingImages(files, r.Target) {
				if ctx.vmlImages == nil {
					ctx.vmlImages = make(map[string]string)
				}
				ctx.vmlImages[spid] = tgt
			}
		}
	}

	var slideBg *Fill
	var slideElems []Element

	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "sld":
			if v, ok := xAttrBool(se.Attr, "show"); ok && !v {
				sl.Hidden = true
			}
			if v, ok := xAttrBool(se.Attr, "showMasterSp"); ok && !v {
				slideShowMasterSp = false
			}
			if v, ok := xAttrBool(se.Attr, "showMasterPhAnim"); ok {
				showMasterPhAnim = v
				hasShowMasterPhAnim = true
			}
		case "overrideClrMapping":
			applyClrMapAttrs(se.Attr, ctx.clrMap)
		case "transition":
			sl.Transition = parsePPTXTransition(dec, se)
		case "bg":
			slideBg = parsePPTXBg(dec, ctx)
		case "spTree":
			slideElems, _ = parseSpTree(dec, ctx, false)
		}
	}

	// Resolve Background cascade: Slide -> Layout -> Master -> White/bg1
	if hasShowMasterPhAnim {
		v := showMasterPhAnim
		sl.ShowMasterPhAnim = &v
	}
	switch {
	case slideBg != nil:
		sl.Background = slideBg
	case layout != nil && layout.Bg != nil:
		sl.Background = layout.Bg
	case master != nil && master.Bg != nil:
		sl.Background = master.Bg
	default:
		bgHex, _ := ResolveThemeColor("schemeClr", "bg1", "", ctx.theme, ctx.clrMap, nil)
		if bgHex == "" {
			bgHex = "#FFFFFF"
		}
		sl.Background = &Fill{Kind: "solid", Color: bgHex, Opacity: 1}
	}

	// Compose Master non-placeholder shapes (only if both slide & layout allow) + Layout non-placeholder shapes (if slide allows) + Slide shapes
	if slideShowMasterSp && layoutShowMasterSp && master != nil {
		sl.Elements = append(sl.Elements, master.BgShapes...)
	}
	if slideShowMasterSp && layout != nil {
		sl.Elements = append(sl.Elements, layout.BgShapes...)
	}
	sl.Elements = append(sl.Elements, slideElems...)
	if sl.Background != nil {
		for i := range sl.Elements {
			if sl.Elements[i].Fill != nil && sl.Elements[i].Fill.Kind == "background" {
				bgCopy := *sl.Background
				sl.Elements[i].Fill = &bgCopy
			}
		}
	}

	// Extract Slide Title from title/ctrTitle placeholder or first large heading run
	sl.Title = extractSlideTitle(sl.Elements)
	return sl
}

func extractSlideTitle(elems []Element) string {
	for _, el := range elems {
		if (el.PlaceholderType == "title" || el.PlaceholderType == "ctrTitle") && el.Text != nil {
			if t := textBodyPlainText(el.Text); t != "" {
				return firstLine(t, 120)
			}
		}
	}

	bestTitle := ""
	bestScore := -1.0
	for _, el := range elems {
		if el.Text == nil {
			continue
		}
		t := textBodyPlainText(el.Text)
		if t == "" {
			continue
		}
		line := firstLine(t, 120)
		low := strings.ToLower(strings.TrimSpace(line))
		if low == "" {
			continue
		}

		maxFont := 0.0
		for _, p := range el.Text.Paragraphs {
			for _, r := range p.Runs {
				if strings.TrimSpace(r.Text) != "" && r.FontSizePt > maxFont {
					maxFont = r.FontSizePt
				}
			}
		}

		score := maxFont
		if score <= 0 {
			score = 12.0
		}
		if el.PlaceholderType == "subTitle" {
			score -= 6.0
		}
		// Demote URL/template footers and pure slide-number boxes in favor of real display headings.
		if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "www.") {
			score -= 100.0
		} else if isDigitsOnly(low) && len(low) <= 4 {
			score -= 100.0
		}
		if el.Y > 470 && maxFont > 0 && maxFont <= 12 {
			score -= 40.0
		}
		if score > bestScore {
			bestScore = score
			bestTitle = line
		}
	}
	return bestTitle
}

func isDigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func textBodyPlainText(tb *TextBody) string {
	if tb == nil {
		return ""
	}
	var sb strings.Builder
	for i, p := range tb.Paragraphs {
		if i > 0 && sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		for _, r := range p.Runs {
			if r.Break {
				sb.WriteByte('\n')
			} else {
				sb.WriteString(r.Text)
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func firstLine(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	r := []rune(s)
	if len(r) > maxLen {
		return string(r[:maxLen]) + "..."
	}
	return s
}

func parsePPTXTransition(dec *xml.Decoder, start xml.StartElement) *Transition {
	tr := &Transition{}
	if dur, ok := xAttrInt(start.Attr, "dur"); ok && dur > 0 {
		tr.DurationMs = int(dur)
	} else {
		switch xAttr(start.Attr, "spd") {
		case "slow":
			tr.DurationMs = 1000
		case "fast":
			tr.DurationMs = 250
		default:
			tr.DurationMs = 500
		}
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 1 && tr.Type == "" {
				tr.Type = t.Name.Local
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if tr.Type == "" {
		tr.Type = "fade"
	}
	return tr
}

func parsePPTXBg(dec *xml.Decoder, ctx *pptxParseCtx) *Fill {
	var fill *Fill
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "noFill", "solidFill", "gradFill", "blipFill", "pattFill":
				fill = parseFillElement(dec, t, "", ctx.theme, ctx.clrMap, ctx.rels, ctx.docAssets)
				if fill != nil && fill.AssetPath != "" {
					ctx.recordAsset(fill.AssetPath)
				}
			case "bgRef":
				idx, _ := xAttrInt(t.Attr, "idx")
				phClr, op := parseColorContainer(dec, "bgRef", "", ctx.theme, ctx.clrMap)
				if idx >= 1001 {
					bgIdx := int(idx - 1001)
					if bgIdx >= 0 && bgIdx < len(ctx.theme.bgFillTemplates) {
						f := resolveThemeFillTemplate(ctx.theme.bgFillTemplates[bgIdx], phClr, op, ctx.theme, ctx.clrMap)
						fill = &f
					}
				} else if idx >= 1 && idx <= 999 {
					fIdx := int(idx - 1)
					if fIdx >= 0 && fIdx < len(ctx.theme.fillTemplates) {
						f := resolveThemeFillTemplate(ctx.theme.fillTemplates[fIdx], phClr, op, ctx.theme, ctx.clrMap)
						fill = &f
					}
				}
				if fill == nil && phClr != "" {
					fill = &Fill{Kind: "solid", Color: phClr, Opacity: op}
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return fill
}

func parseSpTree(dec *xml.Decoder, ctx *pptxParseCtx, collectPlaceholders bool) ([]Element, []pptxPlaceholderTpl) {
	return parseSpTreeDepth(dec, "spTree", ctx, collectPlaceholders, 0)
}

type altContentFrame struct {
	inChoice    bool
	choiceCount int
}

func parseSpTreeDepth(dec *xml.Decoder, endTag string, ctx *pptxParseCtx, collectPlaceholders bool, grpDepth int) ([]Element, []pptxPlaceholderTpl) {
	var elems []Element
	var phs []pptxPlaceholderTpl
	var altStack []altContentFrame

	emitElems := func(n int) {
		if n > 0 && len(altStack) > 0 && altStack[len(altStack)-1].inChoice {
			altStack[len(altStack)-1].choiceCount += n
		}
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sp":
				useBgFill, _ := xAttrBool(t.Attr, "useBgFill")
				el, extraTx, phTpl, isPh, hidden := parsePPTXShape(dec, ctx, ElementShape, nil)
				if hidden {
					continue
				}
				if useBgFill && el.Fill == nil {
					el.Fill = &Fill{Kind: "background"}
				}
				if isPh && collectPlaceholders {
					phs = append(phs, phTpl)
					emitElems(1)
				} else if !isPh && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
					emitElems(1)
					if extraTx != nil && len(elems) < MaxElementsPerSlide {
						elems = append(elems, *extraTx)
						emitElems(1)
					}
				} else if isPh && !collectPlaceholders && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
					emitElems(1)
					if extraTx != nil && len(elems) < MaxElementsPerSlide {
						elems = append(elems, *extraTx)
						emitElems(1)
					}
				}
			case "cxnSp":
				el, extraTx, _, _, hidden := parsePPTXShape(dec, ctx, ElementConnector, nil)
				if !hidden && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
					emitElems(1)
					if extraTx != nil && len(elems) < MaxElementsPerSlide {
						elems = append(elems, *extraTx)
						emitElems(1)
					}
				}
			case "pic":
				if el, ok := parsePPTXPic(dec, ctx); ok && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
					emitElems(1)
				}
			case "graphicFrame":
				if gElems, ok := parsePPTXGraphicFrame(dec, ctx); ok {
					for _, el := range gElems {
						if len(elems) < MaxElementsPerSlide {
							elems = append(elems, el)
							emitElems(1)
						}
					}
				}
			case "grpSp":
				if grpDepth < MaxGroupDepth {
					children := parsePPTXGroup(dec, ctx, collectPlaceholders, grpDepth+1, nil)
					for _, ch := range children {
						if len(elems) < MaxElementsPerSlide {
							elems = append(elems, ch)
							emitElems(1)
						}
					}
				} else {
					skipXMLElement(dec)
				}
			case "AlternateContent":
				altStack = append(altStack, altContentFrame{})
				depth++
			case "Choice":
				req := xAttr(t.Attr, "Requires")
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceCount == 0 && pptxRequiresSupported(req) {
					altStack[len(altStack)-1].inChoice = true
					depth++
				} else {
					skipXMLElement(dec)
				}
			case "Fallback":
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceCount > 0 {
					skipXMLElement(dec)
				} else {
					if len(altStack) > 0 {
						altStack[len(altStack)-1].inChoice = false
					}
					depth++
				}
			default:
				depth++
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Choice":
				if len(altStack) > 0 {
					altStack[len(altStack)-1].inChoice = false
				}
			case "AlternateContent":
				if len(altStack) > 0 {
					altStack = altStack[:len(altStack)-1]
				}
			}
			if depth == 1 && t.Name.Local == endTag {
				return elems, phs
			}
			depth--
		}
	}
	return elems, phs
}

func parsePPTXGroup(dec *xml.Decoder, ctx *pptxParseCtx, collectPlaceholders bool, grpDepth int, parentGrpFill *Fill) []Element {
	var pX, pY, pW, pH, chX, chY, chW, chH, grpRot float64
	var grpFlipH, grpFlipV bool
	var hasGrpXfrm bool
	var grpHidden bool
	var hasExplicitGrpFill bool
	var rawChildren []Element
	var altStack []altContentFrame
	var grpShadow *Shadow
	var grpStyleFill *Fill
	var grpStyleShadow *Shadow
	var grpCam *pptxCamera3D
	effectiveGrpFill := parentGrpFill

	emitElems := func(n int) {
		if n > 0 && len(altStack) > 0 && altStack[len(altStack)-1].inChoice {
			altStack[len(altStack)-1].choiceCount += n
		}
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "cNvPr":
				if depth <= 2 {
					if h, ok := xAttrBool(t.Attr, "hidden"); ok && h {
						grpHidden = true
					}
				}
				skipXMLElement(dec)
			case "grpSpPr":
				gDepth := 1
				for gDepth > 0 {
					gtok, gerr := dec.Token()
					if gerr != nil {
						break
					}
					switch gt := gtok.(type) {
					case xml.StartElement:
						switch gt.Name.Local {
						case "xfrm":
							pX, pY, pW, pH, chX, chY, chW, chH, grpRot, grpFlipH, grpFlipV = parseXfrmElement(dec, gt)
							hasGrpXfrm = pW > 0 || pH > 0
						case "noFill", "solidFill", "gradFill", "blipFill", "pattFill":
							gf := parseFillElement(dec, gt, "", ctx.theme, ctx.clrMap, ctx.rels, ctx.docAssets)
							if gf != nil && gf.AssetPath != "" {
								ctx.recordAsset(gf.AssetPath)
							}
							hasExplicitGrpFill = true
							if gf != nil && gf.Kind == "none" {
								effectiveGrpFill = nil
							} else if gf != nil {
								effectiveGrpFill = gf
							}
						case "grpFill":
							skipXMLElement(dec)
							hasExplicitGrpFill = true
							effectiveGrpFill = parentGrpFill
						case "effectLst":
							if ef := parseEffectList(dec, ctx.theme, ctx.clrMap); ef != nil {
								grpShadow = effectListPrimaryShadow(ef)
							}
						case "scene3d":
							grpCam = parseScene3DCamera(dec)
						default:
							gDepth++
						}
					case xml.EndElement:
						gDepth--
					}
				}
			case "style":
				grpStyleFill, _, _, grpStyleShadow = parseShapeStyleRef(dec, ctx)
				if !hasExplicitGrpFill && grpStyleFill != nil {
					effectiveGrpFill = grpStyleFill
				}
			case "sp":
				useBgFill, _ := xAttrBool(t.Attr, "useBgFill")
				el, extraTx, _, isPh, hidden := parsePPTXShape(dec, ctx, ElementShape, effectiveGrpFill)
				if useBgFill && el.Fill == nil {
					el.Fill = &Fill{Kind: "background"}
				}
				if !hidden && (!collectPlaceholders || !isPh) {
					rawChildren = append(rawChildren, el)
					emitElems(1)
					if extraTx != nil {
						rawChildren = append(rawChildren, *extraTx)
						emitElems(1)
					}
				}
			case "cxnSp":
				el, extraTx, _, _, hidden := parsePPTXShape(dec, ctx, ElementConnector, effectiveGrpFill)
				if !hidden {
					rawChildren = append(rawChildren, el)
					emitElems(1)
					if extraTx != nil {
						rawChildren = append(rawChildren, *extraTx)
						emitElems(1)
					}
				}
			case "pic":
				if el, ok := parsePPTXPic(dec, ctx); ok {
					rawChildren = append(rawChildren, el)
					emitElems(1)
				}
			case "graphicFrame":
				if gElems, ok := parsePPTXGraphicFrame(dec, ctx); ok {
					rawChildren = append(rawChildren, gElems...)
					emitElems(len(gElems))
				}
			case "grpSp":
				if grpDepth < MaxGroupDepth {
					nested := parsePPTXGroup(dec, ctx, collectPlaceholders, grpDepth+1, effectiveGrpFill)
					rawChildren = append(rawChildren, nested...)
					emitElems(len(nested))
				} else {
					skipXMLElement(dec)
				}
			case "AlternateContent":
				altStack = append(altStack, altContentFrame{})
				depth++
			case "Choice":
				req := xAttr(t.Attr, "Requires")
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceCount == 0 && pptxRequiresSupported(req) {
					altStack[len(altStack)-1].inChoice = true
					depth++
				} else {
					skipXMLElement(dec)
				}
			case "Fallback":
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceCount > 0 {
					skipXMLElement(dec)
				} else {
					if len(altStack) > 0 {
						altStack[len(altStack)-1].inChoice = false
					}
					depth++
				}
			default:
				depth++
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Choice":
				if len(altStack) > 0 {
					altStack[len(altStack)-1].inChoice = false
				}
			case "AlternateContent":
				if len(altStack) > 0 {
					altStack = altStack[:len(altStack)-1]
				}
			}
			depth--
		}
	}

	if grpHidden {
		return nil
	}
	if grpShadow == nil && grpStyleShadow != nil {
		grpShadow = grpStyleShadow
	}
	if grpShadow != nil {
		for i := range rawChildren {
			if rawChildren[i].Shadow == nil {
				shCopy := *grpShadow
				rawChildren[i].Shadow = &shCopy
			}
		}
	}
	if !hasGrpXfrm {
		return rawChildren
	}
	for i := range rawChildren {
		composeGroupElementWithCamera(&rawChildren[i], pX, pY, pW, pH, chX, chY, chW, chH, grpRot, grpFlipH, grpFlipV, grpCam, nil)
	}
	return rawChildren
}

func parseScene3DCamera(dec *xml.Decoder) *pptxCamera3D {
	var cam *pptxCamera3D
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "camera":
				prst := xAttr(t.Attr, "prst")
				c := pptxCamera3D{Prst: prst}
				if p, ok := camera3DPresets[prst]; ok {
					c.Lat, c.Lon, c.Rev, c.Dist = p[0], p[1], p[2], p[3]
				} else if strings.Contains(strings.ToLower(prst), "perspective") {
					c.Dist = 11.0
				}
				cDepth := 1
				for cDepth > 0 {
					ct, cerr := dec.Token()
					if cerr != nil {
						break
					}
					switch ce := ct.(type) {
					case xml.StartElement:
						if ce.Name.Local == "rot" {
							if v, ok := xAttrInt(ce.Attr, "lat"); ok {
								c.Lat = -angle60kToDeg(v)
							}
							if v, ok := xAttrInt(ce.Attr, "lon"); ok {
								c.Lon = -angle60kToDeg(v)
							}
							if v, ok := xAttrInt(ce.Attr, "rev"); ok {
								c.Rev = angle60kToDeg(v)
							}
						}
						cDepth++
					case xml.EndElement:
						cDepth--
					}
				}
				cam = &c
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return cam
}

func parseXfrmElement(dec *xml.Decoder, start xml.StartElement) (x, y, w, h, chX, chY, chW, chH, rot float64, flipH, flipV bool) {
	if r, ok := xAttrInt(start.Attr, "rot"); ok {
		rot = angle60kToDeg(r)
	}
	if b, ok := xAttrBool(start.Attr, "flipH"); ok {
		flipH = b
	}
	if b, ok := xAttrBool(start.Attr, "flipV"); ok {
		flipV = b
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "off":
				if xv, ok := xAttrInt(t.Attr, "x"); ok {
					x = emuToPt(xv)
				}
				if yv, ok := xAttrInt(t.Attr, "y"); ok {
					y = emuToPt(yv)
				}
				skipXMLElement(dec)
			case "ext":
				if cx, ok := xAttrInt(t.Attr, "cx"); ok {
					w = emuToPt(cx)
				}
				if cy, ok := xAttrInt(t.Attr, "cy"); ok {
					h = emuToPt(cy)
				}
				skipXMLElement(dec)
			case "chOff":
				if xv, ok := xAttrInt(t.Attr, "x"); ok {
					chX = emuToPt(xv)
				}
				if yv, ok := xAttrInt(t.Attr, "y"); ok {
					chY = emuToPt(yv)
				}
				skipXMLElement(dec)
			case "chExt":
				if cx, ok := xAttrInt(t.Attr, "cx"); ok {
					chW = emuToPt(cx)
				}
				if cy, ok := xAttrInt(t.Attr, "cy"); ok {
					chH = emuToPt(cy)
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return
}

func placeholderCompatible(slideType, otherType string) bool {
	if slideType == "" || otherType == "" {
		return slideType == otherType
	}
	switch slideType {
	case "title", "ctrTitle":
		return otherType == "title" || otherType == "ctrTitle"
	case "subTitle", "body", "obj", "chart", "tbl", "clipArt", "dgm", "media", "pic":
		switch otherType {
		case "title", "ctrTitle", "dt", "ftr", "sldNum", "hdr":
			return false
		default:
			return true
		}
	default:
		return slideType == otherType
	}
}

func masterPlaceholderTargetType(kind string) string {
	switch kind {
	case "title", "ctrTitle":
		return "title"
	case "dt", "ftr", "sldNum", "hdr":
		return kind
	default:
		return "body"
	}
}

func pptxRequiresSupported(req string) bool {
	for _, prefix := range strings.Fields(req) {
		switch prefix {
		case "p", "p14", "p15", "p16", "a", "a14", "a15", "a16",
			"c", "c14", "c15", "c16", "dgm", "dsp", "mc", "r",
			"pic", "v", "o", "lc", "wpg", "wps", "cx":
		default:
			return false
		}
	}
	return true
}

func lookupPlaceholderChain(ctx *pptxParseCtx, phType string, phIdx int, hasIdx bool) (layoutPh *pptxPlaceholderTpl, masterPh *pptxPlaceholderTpl, txStyle *TextListStyle, resolvedType string) {
	resolvedType = phType
	normType := func(t string) string {
		switch t {
		case "ctrTitle":
			return "title"
		case "subTitle", "obj", "pic", "chart", "tbl", "clipArt", "dgm", "media":
			return "body"
		default:
			return t
		}
	}
	findIn := func(list []pptxPlaceholderTpl, targetType string) *pptxPlaceholderTpl {
		if hasIdx {
			for i := range list {
				if list[i].HasIdx && list[i].Idx == phIdx && (targetType == "" || placeholderCompatible(targetType, list[i].Type)) {
					return &list[i]
				}
			}
		}
		if targetType != "" {
			for i := range list {
				if list[i].Type == targetType && (!hasIdx || phIdx == 0 || list[i].Idx == phIdx || targetType == "title" || targetType == "ctrTitle") {
					return &list[i]
				}
			}
			for i := range list {
				if list[i].Type == targetType {
					return &list[i]
				}
			}
			for i := range list {
				if placeholderCompatible(targetType, list[i].Type) {
					return &list[i]
				}
			}
		}
		return nil
	}

	if ctx.layout != nil {
		layoutPh = findIn(ctx.layout.Placeholders, phType)
		if resolvedType == "" && layoutPh != nil && layoutPh.Type != "" {
			resolvedType = layoutPh.Type
		}
	}
	if ctx.master != nil {
		wantMasterType := masterPlaceholderTargetType(resolvedType)
		for i := range ctx.master.Placeholders {
			if ctx.master.Placeholders[i].Type == wantMasterType {
				masterPh = &ctx.master.Placeholders[i]
				break
			}
		}
		if masterPh == nil {
			masterPh = findIn(ctx.master.Placeholders, resolvedType)
		}
		if resolvedType == "" && masterPh != nil && masterPh.Type != "" {
			resolvedType = masterPh.Type
		}
		switch normType(resolvedType) {
		case "title":
			txStyle = ctx.master.TitleStyle
		case "body":
			txStyle = ctx.master.BodyStyle
		default:
			txStyle = ctx.master.OtherStyle
		}
	}
	return layoutPh, masterPh, txStyle, resolvedType
}

func resolvePPTXHlink(attrs []xml.Attr, ctx *pptxParseCtx) string {
	if ctx == nil {
		return ""
	}
	rid := xAttr(attrs, "id")
	action := strings.ToLower(xAttr(attrs, "action"))
	if rel, ok := ctx.rels[rid]; ok && rel.Target != "" {
		if strings.EqualFold(rel.TargetMode, "External") {
			return SafeHyperlink(rel.Target)
		}
		if strings.HasSuffix(strings.ToLower(rel.Type), "/slide") && ctx.slidePathToNum != nil {
			norm := strings.ToLower(strings.TrimLeft(path.Clean(strings.ReplaceAll(rel.Target, "\\", "/")), "/"))
			if num, exists := ctx.slidePathToNum[norm]; exists && num > 0 {
				return fmt.Sprintf("#slide-%d", num)
			}
		}
	}
	if strings.Contains(action, "nextslide") {
		return fmt.Sprintf("#slide-%d", ctx.slideNum+1)
	}
	if strings.Contains(action, "prevslide") && ctx.slideNum > 1 {
		return fmt.Sprintf("#slide-%d", ctx.slideNum-1)
	}
	if strings.Contains(action, "firstslide") {
		return "#slide-1"
	}
	return ""
}

func parsePPTXShape(dec *xml.Decoder, ctx *pptxParseCtx, defaultKind ElementKind, grpFill *Fill) (Element, *Element, pptxPlaceholderTpl, bool, bool) {
	el := Element{Kind: defaultKind, Opacity: 1}
	var tpl pptxPlaceholderTpl
	var elCam *pptxCamera3D
	var isPh, hidden, isTextBox bool
	var hasXfrm bool
	var hasTxXfrm bool
	var txX, txY, txW, txH, txRot float64
	var custGeomAst *custGeomAst
	var avs map[string]float64
	var styleFill *Fill
	var styleStroke *Stroke
	var styleShadow *Shadow
	var fontRefStyle *TextLevelProps
	var shapeLink string
	var hasRawTxBody bool
	var rawTxBody []byte

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "cNvSpPr":
				if tb, ok := xAttrBool(t.Attr, "txBox"); ok && tb {
					isTextBox = true
				}
				skipXMLElement(dec)
			case "cNvPr":
				el.ID = xAttr(t.Attr, "id")
				el.Name = xAttr(t.Attr, "name")
				if h, ok := xAttrBool(t.Attr, "hidden"); ok && h {
					hidden = true
				}
				cDepth := 1
				for cDepth > 0 {
					ct, cerr := dec.Token()
					if cerr != nil {
						break
					}
					switch ce := ct.(type) {
					case xml.StartElement:
						if ce.Name.Local == "hlinkClick" {
							if hl := resolvePPTXHlink(ce.Attr, ctx); hl != "" && shapeLink == "" {
								shapeLink = hl
							}
						}
						cDepth++
					case xml.EndElement:
						cDepth--
					}
				}
			case "ph":
				isPh = true
				el.PlaceholderType = xAttr(t.Attr, "type")
				tpl.Type = el.PlaceholderType
				if v, ok := xAttrInt(t.Attr, "idx"); ok {
					el.PlaceholderIdx = int(v)
					tpl.Idx = int(v)
					tpl.HasIdx = true
				}
				skipXMLElement(dec)
			case "spPr":
				parseSpPrElement(dec, ctx, &el, &tpl, &hasXfrm, &custGeomAst, &avs, grpFill, &elCam)
			case "txXfrm":
				txX, txY, txW, txH, _, _, _, _, txRot, _, _ = parseXfrmElement(dec, t)
				hasTxXfrm = txW > 0 && txH > 0
			case "style":
				styleFill, styleStroke, fontRefStyle, styleShadow = parseShapeStyleRef(dec, ctx)
			case "txBody":
				// Capture raw XML of txBody so we can apply resolved placeholder inheritance AFTER spPr & ph are parsed!
				hasRawTxBody = true
				rawTxBody = readSubtreeXML(dec, t)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}

	// Inherit missing geometry / styling from placeholder chain
	var layPh, mstPh *pptxPlaceholderTpl
	var txMasterStyle *TextListStyle
	if isPh {
		var resolvedType string
		layPh, mstPh, txMasterStyle, resolvedType = lookupPlaceholderChain(ctx, el.PlaceholderType, el.PlaceholderIdx, tpl.HasIdx)
		if el.PlaceholderType == "" && resolvedType != "" {
			el.PlaceholderType = resolvedType
			tpl.Type = resolvedType
		}
		applyPh := func(p *pptxPlaceholderTpl) {
			if p == nil {
				return
			}
			if !hasXfrm && p.HasXfrm {
				el.X, el.Y, el.Width, el.Height = p.X, p.Y, p.Width, p.Height
				hasXfrm = true
			}
			if !tpl.HasRot && p.HasRot {
				el.RotationDeg = p.RotationDeg
				tpl.RotationDeg = p.RotationDeg
				tpl.HasRot = true
			}
			if !tpl.HasFlipH && p.HasFlipH {
				el.FlipH = p.FlipH
				tpl.FlipH = p.FlipH
				tpl.HasFlipH = true
			}
			if !tpl.HasFlipV && p.HasFlipV {
				el.FlipV = p.FlipV
				tpl.FlipV = p.FlipV
				tpl.HasFlipV = true
			}
			if el.PresetGeom == "" && p.PrstGeom != "" {
				el.PresetGeom = p.PrstGeom
				if len(avs) == 0 && len(p.Avs) > 0 {
					avs = p.Avs
				}
			}
			if custGeomAst == nil && p.CustGeomAst != nil && el.PresetGeom == "" {
				custGeomAst = p.CustGeomAst
			}
			if el.Fill == nil && p.Fill != nil {
				fc := *p.Fill
				el.Fill = &fc
			}
			el.Stroke = mergeStroke(p.Stroke, el.Stroke)
			if el.Shadow == nil && p.Shadow != nil {
				shc := *p.Shadow
				el.Shadow = &shc
			}
			if fontRefStyle == nil && p.FontRef != nil {
				fr := *p.FontRef
				fontRefStyle = &fr
			}
		}
		applyPh(layPh)
		applyPh(mstPh)
	} else if ctx.master != nil {
		txMasterStyle = ctx.master.OtherStyle
	}

	if el.Fill == nil && styleFill != nil {
		el.Fill = styleFill
	} else if el.Fill != nil && (el.Fill.Kind == "linear" || el.Fill.Kind == "radial") && len(el.Fill.Stops) == 0 && styleFill != nil && len(styleFill.Stops) > 0 {
		el.Fill.Stops = append([]GradientStop(nil), styleFill.Stops...)
		el.Fill.Color = el.Fill.Stops[0].Color
	}
	el.Stroke = mergeStroke(styleStroke, el.Stroke)
	if el.Shadow == nil && styleShadow != nil {
		el.Shadow = styleShadow
	}
	if el.Stroke != nil && el.Stroke.Color == "" {
		el.Stroke.Color = "#000000"
	}
	if el.Stroke != nil && el.Stroke.Dash == "" {
		el.Stroke.Dash = "solid"
	}
	// Preserve explicit noFill / noLine sentinels and resolved geometry on template before clearing for final rendering.
	tpl.Fill = el.Fill
	tpl.Stroke = el.Stroke
	tpl.CustGeomAst = custGeomAst
	tpl.Avs = avs
	tpl.Shadow = el.Shadow
	tpl.FontRef = fontRefStyle
	if el.Fill != nil && el.Fill.Kind == "none" {
		el.Fill = nil
	}
	if el.Stroke != nil && el.Stroke.Color == "none" {
		el.Stroke = nil
	}

	// Compile SVG Path for shape / connector AFTER placeholder xfrm inheritance
	if custGeomAst != nil {
		el.SVGPath, el.SVGSubPaths = evalCustGeomAstSubPaths(custGeomAst, el.Width, el.Height)
	} else if el.Width > 0 || el.Height > 0 {
		el.SVGPath = PresetGeomSVGPath(el.PresetGeom, el.Width, el.Height, avs)
	}
	el.ViewBoxW = math.Max(1, el.Width)
	el.ViewBoxH = math.Max(1, el.Height)
	if elCam != nil {
		applyShapeCamera3D(&el, elCam)
	}

	// Parse captured <p:txBody> with full text style inheritance!
	var extraTextEl *Element
	if hasRawTxBody {
		isTitlePh := el.PlaceholderType == "title" || el.PlaceholderType == "ctrTitle"
		tb, bp, ls := parsePPTXTxBody(rawTxBody, ctx, isTitlePh, layPh, mstPh, txMasterStyle, ctx.theme.DefaultText, fontRefStyle)
		if tb != nil {
			if isTextBox && !bp.HasAutofit && tb.AutoFit == "" {
				tb.AutoFit = "shape"
			}
			if shapeLink != "" {
				for pi := range tb.Paragraphs {
					for ri := range tb.Paragraphs[pi].Runs {
						if tb.Paragraphs[pi].Runs[ri].Hyperlink == "" && !tb.Paragraphs[pi].Runs[ri].Break {
							tb.Paragraphs[pi].Runs[ri].Hyperlink = shapeLink
						}
					}
				}
			}
			el.Text = tb
		}
		tpl.BodyPr = bp
		tpl.LstStyle = ls
	}

	// SmartArt <dsp:txXfrm> positioning (inset margins on upright shape vs detached frameless text sibling).
	if hasTxXfrm && el.Text != nil && !hidden {
		upright := func(deg float64) bool {
			d := math.Mod(deg, 360)
			if d < 0 {
				d += 360
			}
			return d <= 0.01 || math.Abs(d-360) <= 0.01
		}
		txCX, txCY := txX+txW/2, txY+txH/2
		shCX, shCY := el.X+el.Width/2, el.Y+el.Height/2
		dx, dy := txCX-shCX, txCY-shCY
		if !upright(el.RotationDeg) {
			rad := -el.RotationDeg * math.Pi / 180.0
			cos, sin := math.Cos(rad), math.Sin(rad)
			dx, dy = dx*cos-dy*sin, dx*sin+dy*cos
		}
		l := el.Width/2 + dx - txW/2
		top := el.Height/2 + dy - txH/2
		r := l + txW
		b := top + txH
		extraL, extraT, extraR, extraB := l, top, el.Width-r, el.Height-b
		if !el.FlipH && !el.FlipV && upright(txRot) && extraL >= -0.01 && extraT >= -0.01 && extraR >= -0.01 && extraB >= -0.01 {
			el.Text.MarginLeftPt += math.Max(0, extraL)
			el.Text.MarginTopPt += math.Max(0, extraT)
			el.Text.MarginRightPt += math.Max(0, extraR)
			el.Text.MarginBottomPt += math.Max(0, extraB)
		} else {
			extraTextEl = &Element{
				ID:          el.ID,
				Name:        el.Name,
				Kind:        ElementShape,
				X:           txX,
				Y:           txY,
				Width:       txW,
				Height:      txH,
				RotationDeg: math.Mod(math.Mod(el.RotationDeg+txRot, 360)+360, 360),
				Text:        el.Text,
				SVGPath:     PresetGeomSVGPath("rect", txW, txH, nil),
				ViewBoxW:    math.Max(1, txW),
				ViewBoxH:    math.Max(1, txH),
				Opacity:     1,
			}
			el.Text = nil
		}
	}

	return el, extraTextEl, tpl, isPh, hidden
}

func parseSpPrElement(dec *xml.Decoder, ctx *pptxParseCtx, el *Element, tpl *pptxPlaceholderTpl, hasXfrm *bool, custGeom **custGeomAst, avs *map[string]float64, grpFill *Fill, camOut **pptxCamera3D) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "xfrm":
				x, y, w, h, _, _, _, _, rot, fh, fv := parseXfrmElement(dec, t)
				el.X, el.Y, el.Width, el.Height = x, y, w, h
				el.RotationDeg = rot
				el.FlipH, el.FlipV = fh, fv
				*hasXfrm = w > 0 || h > 0 || x != 0 || y != 0
				tpl.X, tpl.Y, tpl.Width, tpl.Height = x, y, w, h
				tpl.HasXfrm = *hasXfrm
				if xAttr(t.Attr, "rot") != "" {
					tpl.RotationDeg = rot
					tpl.HasRot = true
				}
				if xAttr(t.Attr, "flipH") != "" {
					tpl.FlipH = fh
					tpl.HasFlipH = true
				}
				if xAttr(t.Attr, "flipV") != "" {
					tpl.FlipV = fv
					tpl.HasFlipV = true
				}
			case "prstGeom":
				el.PresetGeom = xAttr(t.Attr, "prst")
				tpl.PrstGeom = el.PresetGeom
				*avs = parseAvLst(dec)
			case "custGeom":
				*custGeom = parseCustGeomAst(dec)
			case "noFill", "solidFill", "gradFill", "blipFill", "pattFill":
				el.Fill = parseFillElement(dec, t, "", ctx.theme, ctx.clrMap, ctx.rels, ctx.docAssets)
				if el.Fill != nil && el.Fill.AssetPath != "" {
					ctx.recordAsset(el.Fill.AssetPath)
				}
			case "grpFill":
				skipXMLElement(dec)
				if grpFill != nil {
					fc := *grpFill
					el.Fill = &fc
				} else {
					el.Fill = &Fill{Kind: "none"}
				}
			case "ln":
				el.Stroke = parseLineElementOpt(dec, t, "", ctx.theme, ctx.clrMap, true)
			case "effectLst":
				el.Effects = parseEffectList(dec, ctx.theme, ctx.clrMap)
				el.Shadow = effectListPrimaryShadow(el.Effects)
			case "sp3d":
				el.Shape3D = parseShape3D(dec, t, ctx.theme, ctx.clrMap)
			case "scene3d":
				c := parseScene3DCamera(dec)
				if camOut != nil && c != nil {
					*camOut = c
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
}

func parseAvLst(dec *xml.Decoder) map[string]float64 {
	out := make(map[string]float64)
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "gd" {
				nm := xAttr(t.Attr, "name")
				fmla := xAttr(t.Attr, "fmla")
				if strings.HasPrefix(fmla, "val ") {
					if v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(fmla, "val ")), 64); err == nil {
						out[nm] = v
					}
				}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return out
}

func parseShapeStyleRef(dec *xml.Decoder, ctx *pptxParseCtx) (*Fill, *Stroke, *TextLevelProps, *Shadow) {
	var fill *Fill
	var stroke *Stroke
	var fontRef *TextLevelProps
	var shadow *Shadow
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "fillRef":
				idx, _ := xAttrInt(t.Attr, "idx")
				c, op := parseColorContainer(dec, "fillRef", "", ctx.theme, ctx.clrMap)
				if idx > 0 && c != "" {
					fIdx := int(idx - 1)
					if fIdx >= 0 && fIdx < len(ctx.theme.fillTemplates) {
						f := resolveThemeFillTemplate(ctx.theme.fillTemplates[fIdx], c, op, ctx.theme, ctx.clrMap)
						if f.Kind != "none" {
							fill = &f
						}
					} else {
						fill = &Fill{Kind: "solid", Color: c, Opacity: op}
					}
				}
			case "lnRef":
				idx, _ := xAttrInt(t.Attr, "idx")
				c, op := parseColorContainer(dec, "lnRef", "", ctx.theme, ctx.clrMap)
				if idx > 0 && c != "" {
					lIdx := int(idx - 1)
					if lIdx >= 0 && lIdx < len(ctx.theme.lineTemplates) {
						stroke = resolveThemeLineTemplate(ctx.theme.lineTemplates[lIdx], c, op, ctx.theme, ctx.clrMap)
					} else {
						stroke = &Stroke{Color: c, Opacity: op, WidthPt: 1.0, Dash: "solid"}
					}
				}
			case "effectRef":
				idx, _ := xAttrInt(t.Attr, "idx")
				c, op := parseColorContainer(dec, "effectRef", "", ctx.theme, ctx.clrMap)
				if idx > 0 {
					eIdx := int(idx - 1)
					if eIdx >= 0 && eIdx < len(ctx.theme.effectTemplates) && ctx.theme.effectTemplates[eIdx] != nil {
						shCopy := *ctx.theme.effectTemplates[eIdx]
						if c != "" {
							shCopy.Color = c
							shCopy.Opacity = op
						}
						shadow = &shCopy
					}
				}
			case "fontRef":
				idx := strings.ToLower(strings.TrimSpace(xAttr(t.Attr, "idx")))
				c, _ := parseColorContainer(dec, "fontRef", "", ctx.theme, ctx.clrMap)
				var fam string
				switch idx {
				case "major":
					fam = ctx.theme.MajorFont
				case "minor":
					fam = ctx.theme.MinorFont
				}
				if fam != "" || c != "" {
					fontRef = &TextLevelProps{FontFamily: fam, Color: c}
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return fill, stroke, fontRef, shadow
}

func readSubtreeXML(dec *xml.Decoder, start xml.StartElement) []byte {
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	_ = enc.EncodeToken(start)
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		_ = enc.EncodeToken(tok)
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	_ = enc.Flush()
	return buf.Bytes()
}

func parsePPTXTxBody(raw []byte, ctx *pptxParseCtx, isTitlePh bool, layPh, mstPh *pptxPlaceholderTpl, txMaster, defText *TextListStyle, fontRef *TextLevelProps) (*TextBody, pptxBodyProps, *TextListStyle) {
	tb := &TextBody{Wrap: true, FontScale: 1.0}
	var bp pptxBodyProps
	var shapeLst *TextListStyle

	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "bodyPr":
			bp = parseBodyPr(dec, se)
		case "lstStyle":
			shapeLst = parseTextListStyle(dec, "lstStyle", ctx.theme, ctx.clrMap, ctx)
		case "p":
			p := parsePPTXParagraph(dec, ctx, isTitlePh, layPh, mstPh, txMaster, defText, shapeLst, fontRef)
			tb.Paragraphs = append(tb.Paragraphs, p)
		}
	}

	// Merge bodyPr: Master Ph -> Layout Ph -> Shape bodyPr
	effBP := pptxBodyProps{VertAlign: "top", Wrap: true, FontScale: 1.0}
	applyBP := func(src pptxBodyProps) {
		if src.VertAlign != "" {
			effBP.VertAlign = src.VertAlign
		}
		if src.VertDir != "" {
			effBP.VertDir = src.VertDir
		}
		if src.HasTextRot {
			effBP.TextRotDeg = src.TextRotDeg
			effBP.HasTextRot = true
		}
		if src.NumCol > 0 {
			effBP.NumCol = src.NumCol
		}
		if src.ColSpacingPt > 0 {
			effBP.ColSpacingPt = src.ColSpacingPt
		}
		if src.HasRTLCol {
			effBP.RTLCol = src.RTLCol
			effBP.HasRTLCol = true
		}
		if src.HasWrap {
			effBP.Wrap = src.Wrap
			effBP.HasWrap = true
		}
		if src.MarginLeftPt != nil {
			v := *src.MarginLeftPt
			effBP.MarginLeftPt = &v
		}
		if src.MarginRightPt != nil {
			v := *src.MarginRightPt
			effBP.MarginRightPt = &v
		}
		if src.MarginTopPt != nil {
			v := *src.MarginTopPt
			effBP.MarginTopPt = &v
		}
		if src.MarginBottomPt != nil {
			v := *src.MarginBottomPt
			effBP.MarginBottomPt = &v
		}
		if src.HasAutofit {
			effBP.HasAutofit = true
			effBP.AutoFit = src.AutoFit
			effBP.NormAutofit = src.NormAutofit
			if src.NormAutofit {
				if src.FontScale > 0 {
					effBP.FontScale = src.FontScale
				}
				effBP.LnSpcReduction = src.LnSpcReduction
			} else {
				effBP.FontScale = 1.0
				effBP.LnSpcReduction = 0
			}
		}
	}
	if mstPh != nil {
		applyBP(mstPh.BodyPr)
	}
	if layPh != nil {
		applyBP(layPh.BodyPr)
	}
	applyBP(bp)

	tb.VertAlign = effBP.VertAlign
	tb.VertDir = effBP.VertDir
	tb.TextRotDeg = effBP.TextRotDeg
	tb.NumCol = effBP.NumCol
	tb.ColSpacingPt = effBP.ColSpacingPt
	tb.RTLCol = effBP.RTLCol
	tb.Wrap = effBP.Wrap
	tb.AutoFit = effBP.AutoFit
	tb.NormAutofit = effBP.NormAutofit
	if effBP.FontScale > 0 {
		tb.FontScale = effBP.FontScale
	}
	tb.LnSpcReduction = clampRange(effBP.LnSpcReduction, 0, 0.2)
	// DrawingML default body margins: 0.1 in LR (7.2 pt), 0.05 in TB (3.6 pt) when omitted
	tb.MarginLeftPt, tb.MarginRightPt = 7.2, 7.2
	tb.MarginTopPt, tb.MarginBottomPt = 3.6, 3.6
	if effBP.MarginLeftPt != nil {
		tb.MarginLeftPt = *effBP.MarginLeftPt
	}
	if effBP.MarginRightPt != nil {
		tb.MarginRightPt = *effBP.MarginRightPt
	}
	if effBP.MarginTopPt != nil {
		tb.MarginTopPt = *effBP.MarginTopPt
	}
	if effBP.MarginBottomPt != nil {
		tb.MarginBottomPt = *effBP.MarginBottomPt
	}

	if len(tb.Paragraphs) == 0 {
		return nil, bp, shapeLst
	}
	return tb, bp, shapeLst
}

func parseBodyPr(dec *xml.Decoder, start xml.StartElement) pptxBodyProps {
	bp := pptxBodyProps{FontScale: 1.0}
	switch xAttr(start.Attr, "anchor") {
	case "ctr":
		bp.VertAlign = "middle"
	case "b":
		bp.VertAlign = "bottom"
	case "t":
		bp.VertAlign = "top"
	}
	if vd := xAttr(start.Attr, "vert"); vd != "" {
		bp.VertDir = vd
	}
	if rot, ok := xAttrInt(start.Attr, "rot"); ok {
		bp.TextRotDeg = angle60kToDeg(rot)
		bp.HasTextRot = true
	}
	if nc, ok := xAttrInt(start.Attr, "numCol"); ok && nc > 0 {
		if nc > 16 {
			nc = 16
		}
		bp.NumCol = int(nc)
	}
	if sc, ok := xAttrInt(start.Attr, "spcCol"); ok && sc > 0 {
		bp.ColSpacingPt = emuToPt(sc)
	}
	if rc, ok := xAttrBool(start.Attr, "rtlCol"); ok {
		bp.RTLCol = rc
		bp.HasRTLCol = true
	}
	if wr := xAttr(start.Attr, "wrap"); wr != "" {
		bp.HasWrap = true
		bp.Wrap = wr != "none"
	}
	if v, ok := xAttrInt(start.Attr, "lIns"); ok {
		pt := emuToPt(v)
		bp.MarginLeftPt = &pt
	}
	if v, ok := xAttrInt(start.Attr, "rIns"); ok {
		pt := emuToPt(v)
		bp.MarginRightPt = &pt
	}
	if v, ok := xAttrInt(start.Attr, "tIns"); ok {
		pt := emuToPt(v)
		bp.MarginTopPt = &pt
	}
	if v, ok := xAttrInt(start.Attr, "bIns"); ok {
		pt := emuToPt(v)
		bp.MarginBottomPt = &pt
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "normAutofit":
				bp.HasAutofit = true
				bp.AutoFit = "norm"
				bp.NormAutofit = true
				if fs, ok := xAttrInt(t.Attr, "fontScale"); ok && fs > 0 {
					bp.FontScale = float64(fs) / 100000.0
				}
				if lsr, ok := xAttrInt(t.Attr, "lnSpcReduction"); ok && lsr > 0 {
					bp.LnSpcReduction = clampRange(float64(lsr)/100000.0, 0, 0.2)
				}
			case "spAutoFit":
				bp.HasAutofit = true
				bp.AutoFit = "shape"
				bp.NormAutofit = false
				bp.FontScale = 1.0
				bp.LnSpcReduction = 0
			case "noAutofit":
				bp.HasAutofit = true
				bp.AutoFit = "none"
				bp.NormAutofit = false
				bp.FontScale = 1.0
				bp.LnSpcReduction = 0
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return bp
}

type pptxRunParsed struct {
	run          TextRun
	boldSet      bool
	italicSet    bool
	underlineSet bool
	strikeSet    bool
	capsSet      bool
	colorSet     bool
}

func parsePPTXParagraph(dec *xml.Decoder, ctx *pptxParseCtx, isTitlePh bool, layPh, mstPh *pptxPlaceholderTpl, txMaster, defText, shapeLst *TextListStyle, fontRef *TextLevelProps) TextParagraph {
	p := TextParagraph{}
	var directPPr *TextLevelProps
	var levelIdx int
	var parsedRuns []pptxRunParsed

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "pPr":
				if lv, ok := xAttrInt(t.Attr, "lvl"); ok && lv >= 0 && lv <= 8 {
					levelIdx = int(lv)
				}
				directPPr = parseTextLevelProps(dec, t, ctx.theme, ctx.clrMap, ctx)
			case "r":
				pr := parsePPTXRun(dec, ctx, "")
				parsedRuns = append(parsedRuns, pr)
			case "fld":
				fldType := xAttr(t.Attr, "type")
				pr := parsePPTXRun(dec, ctx, fldType)
				parsedRuns = append(parsedRuns, pr)
			case "m", "oMathPara", "oMath":
				pr := parsePPTXMathRun(dec, ctx)
				if pr.run.Text != "" {
					parsedRuns = append(parsedRuns, pr)
				}
			case "br":
				parsedRuns = append(parsedRuns, pptxRunParsed{run: TextRun{Break: true, Text: "\n"}})
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}

	var layLst, mstLst *TextListStyle
	if layPh != nil {
		layLst = layPh.LstStyle
	}
	if mstPh != nil {
		mstLst = mstPh.LstStyle
	}
	eff := resolveLevelCascade(levelIdx, defText, txMaster, mstLst, layLst, shapeLst)
	if directPPr != nil {
		eff = mergeTextLevelProps(eff, directPPr)
	}

	p.Level = levelIdx
	if eff != nil {
		p.Align = eff.Align
		p.BulletType = eff.BulletType
		p.BulletChar = eff.BulletChar
		p.BulletFont = eff.BulletFont
		p.BulletAssetPath = eff.BulletAssetPath
		if p.BulletAssetPath != "" {
			ctx.recordAsset(p.BulletAssetPath)
		}
		p.AutoNumType = eff.AutoNumType
		p.AutoNumStart = eff.AutoNumStart
		p.BulletColor = eff.BulletColor
		if eff.MarginLeftPt != nil {
			p.MarginLeftPt = *eff.MarginLeftPt
		}
		if eff.MarginRightPt != nil {
			p.MarginRightPt = *eff.MarginRightPt
		}
		if eff.IndentPt != nil {
			p.IndentPt = *eff.IndentPt
		}
		if eff.DefaultTabPt != nil {
			p.DefaultTabPt = *eff.DefaultTabPt
		}
		if eff.SpaceBeforePt != nil {
			p.SpaceBeforePt = *eff.SpaceBeforePt
		}
		if eff.SpaceAfterPt != nil {
			p.SpaceAfterPt = *eff.SpaceAfterPt
		}
		if eff.LineSpacingMult != nil {
			p.LineSpacingMult = *eff.LineSpacingMult
		}
		if eff.RTL != nil {
			p.RTL = *eff.RTL
		}
		if len(eff.Tabs) > 0 {
			p.Tabs = append([]TabStop(nil), eff.Tabs...)
		}
	}

	// Default font/size/color inheritance onto runs: eff -> shape fontRef -> theme default
	defaultFont := ctx.theme.MinorFont
	if isTitlePh && ctx.theme.MajorFont != "" {
		defaultFont = ctx.theme.MajorFont
	}
	if fontRef != nil && fontRef.FontFamily != "" {
		defaultFont = fontRef.FontFamily
	}
	defaultColor, _ := ResolveThemeColor("schemeClr", "tx1", "", ctx.theme, ctx.clrMap, nil)
	if fontRef != nil && fontRef.Color != "" {
		defaultColor = fontRef.Color
	}
	if defaultColor == "" {
		defaultColor = "#000000"
	}

	p.Runs = make([]TextRun, 0, len(parsedRuns))
	for _, pr := range parsedRuns {
		r := pr.run
		if r.Break {
			p.Runs = append(p.Runs, r)
			continue
		}
		if r.FontFamily == "" {
			if eff != nil && eff.FontFamily != "" {
				r.FontFamily = eff.FontFamily
			} else {
				r.FontFamily = defaultFont
			}
		}
		if r.FontEA == "" && eff != nil && eff.FontEA != "" {
			r.FontEA = eff.FontEA
		}
		if r.FontCS == "" && eff != nil && eff.FontCS != "" {
			r.FontCS = eff.FontCS
		}
		if r.FontSym == "" && eff != nil && eff.FontSym != "" {
			r.FontSym = eff.FontSym
		}
		if r.Hyperlink == "" && eff != nil && eff.Hyperlink != "" {
			r.Hyperlink = eff.Hyperlink
		}
		if r.FontSizePt == 0 {
			if eff != nil && eff.FontSizePt != nil && *eff.FontSizePt > 0 {
				r.FontSizePt = *eff.FontSizePt
			} else if fontRef != nil && fontRef.FontSizePt != nil && *fontRef.FontSizePt > 0 {
				r.FontSizePt = *fontRef.FontSizePt
			} else {
				r.FontSizePt = 18.0
			}
		}
		if r.Color == "" {
			if r.Hyperlink != "" {
				hlinkHex, _ := ResolveThemeColor("schemeClr", "hlink", "", ctx.theme, ctx.clrMap, nil)
				if hlinkHex == "" {
					hlinkHex = "#0563C1"
				}
				r.Color = hlinkHex
			} else if eff != nil && eff.Color != "" {
				r.Color = eff.Color
			} else {
				r.Color = defaultColor
			}
		}
		if !pr.boldSet {
			if eff != nil && eff.Bold != nil {
				r.Bold = *eff.Bold
			} else if fontRef != nil && fontRef.Bold != nil {
				r.Bold = *fontRef.Bold
			}
		}
		if !pr.italicSet {
			if eff != nil && eff.Italic != nil {
				r.Italic = *eff.Italic
			} else if fontRef != nil && fontRef.Italic != nil {
				r.Italic = *fontRef.Italic
			}
		}
		if !pr.underlineSet {
			if r.Hyperlink != "" && (eff == nil || eff.Underline == nil) {
				r.Underline = true
			} else if eff != nil && eff.Underline != nil {
				r.Underline = *eff.Underline
			}
		}
		if eff != nil {
			if !pr.strikeSet && eff.Strike != nil {
				r.Strike = *eff.Strike
			}
			if !pr.capsSet && r.Caps == "" && eff.Caps != "" {
				r.Caps = eff.Caps
			}
		}
		p.Runs = append(p.Runs, r)
	}
	return p
}

func parsePPTXRun(dec *xml.Decoder, ctx *pptxParseCtx, fldType string) pptxRunParsed {
	var parsed pptxRunParsed
	parsed.run.FieldType = fldType
	var lang string
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rPr":
				lang = xAttr(t.Attr, "lang")
				parseRunDirectProps(dec, t, &parsed, ctx)
			case "t":
				parsed.run.Text += readCharText(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	if strings.EqualFold(fldType, "slidenum") && ctx.slideNum > 0 {
		trimmed := strings.TrimSpace(parsed.run.Text)
		if trimmed == "" || trimmed == "‹#›" || trimmed == "<#>" {
			parsed.run.Text = strconv.Itoa(ctx.slideNum)
		}
	} else if (fldType == "datetime" || fldType == "datetimeFigureOut" || strings.HasPrefix(fldType, "datetime")) && strings.TrimSpace(parsed.run.Text) == "" {
		parsed.run.Text = formatPPTXDateTimeField(fldType, lang, time.Now())
	}
	if parsed.run.FontSym != "" {
		parsed.run.Text = normalizeSymbolText(parsed.run.Text, parsed.run.FontSym, false)
	}
	return parsed
}

func parsePPTXMathRun(dec *xml.Decoder, ctx *pptxParseCtx) pptxRunParsed {
	var parsed pptxRunParsed
	parsed.run.FieldType = "math"
	var sb strings.Builder
	depth := 1
	inText := 0
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				if inText == 0 {
					sb.WriteString(readCharText(dec))
					continue
				}
				inText++
				depth++
			case "rPr":
				if t.Name.Space == "" || strings.Contains(t.Name.Space, "drawingml") {
					parseRunDirectProps(dec, t, &parsed, ctx)
					continue
				}
				depth++
			default:
				depth++
			}
		case xml.CharData:
			if inText > 0 {
				sb.Write(t)
			}
		case xml.EndElement:
			if inText > 0 && t.Name.Local == "t" {
				inText--
			}
			depth--
		}
	}
	parsed.run.Text = sb.String()
	return parsed
}

func formatPPTXDateTimeField(kind, lang string, t time.Time) string {
	lowLang := strings.ToLower(strings.TrimSpace(lang))
	usDate := lowLang == "" || strings.HasPrefix(lowLang, "en-us")
	shortDate := func() string {
		if usDate {
			return fmt.Sprintf("%d/%d/%d", int(t.Month()), t.Day(), t.Year())
		}
		return fmt.Sprintf("%02d/%02d/%d", t.Day(), int(t.Month()), t.Year())
	}
	switch kind {
	case "datetime", "datetimeFigureOut", "datetime1":
		return shortDate()
	case "datetime2":
		return t.Format("Monday, January 2, 2006")
	case "datetime3":
		return t.Format("2 January 2006")
	case "datetime4":
		return t.Format("January 2, 2006")
	case "datetime5":
		return t.Format("2-Jan-06")
	case "datetime6":
		return t.Format("Jan-06")
	case "datetime7":
		return t.Format("06-Jan")
	case "datetime8":
		return shortDate() + " " + t.Format("3:04 PM")
	case "datetime9":
		return shortDate() + " " + t.Format("3:04:05 PM")
	case "datetime10":
		return t.Format("15:04")
	case "datetime11":
		return t.Format("15:04:05")
	case "datetime12":
		return t.Format("3:04 PM")
	case "datetime13":
		return t.Format("3:04:05 PM")
	default:
		return shortDate()
	}
}

func readCharText(dec *xml.Decoder) string {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			sb.Write(t)
		}
	}
	return sb.String()
}

func parseRunDirectProps(dec *xml.Decoder, start xml.StartElement, parsed *pptxRunParsed, ctx *pptxParseCtx) {
	run := &parsed.run
	if sz, ok := xAttrInt(start.Attr, "sz"); ok && sz > 0 {
		run.FontSizePt = float64(sz) / 100.0
	}
	if b, ok := xAttrBool(start.Attr, "b"); ok {
		parsed.boldSet = true
		run.Bold = b
	}
	if it, ok := xAttrBool(start.Attr, "i"); ok {
		parsed.italicSet = true
		run.Italic = it
	}
	if u := xAttr(start.Attr, "u"); u != "" {
		parsed.underlineSet = true
		run.Underline = u != "none"
	}
	if st := xAttr(start.Attr, "strike"); st != "" {
		parsed.strikeSet = true
		run.Strike = st != "noStrike"
	}
	if cp := xAttr(start.Attr, "cap"); cp != "" {
		parsed.capsSet = true
		if cp != "none" {
			run.Caps = cp
		}
	}
	if bl, ok := xAttrInt(start.Attr, "baseline"); ok && bl != 0 {
		if bl > 0 {
			run.VertAlign = "superscript"
		} else {
			run.VertAlign = "subscript"
		}
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "solidFill":
				c, _ := parseColorContainer(dec, "solidFill", "", ctx.theme, ctx.clrMap)
				if c != "" {
					run.Color = c
					parsed.colorSet = true
				}
			case "highlight":
				c, _ := parseColorContainer(dec, "highlight", "", ctx.theme, ctx.clrMap)
				if c != "" {
					run.Highlight = c
				}
			case "latin":
				if tf := resolveFontAlias(xAttr(t.Attr, "typeface"), ctx.theme); tf != "" && run.FontFamily == "" {
					run.FontFamily = tf
				}
				skipXMLElement(dec)
			case "ea":
				if tf := resolveFontAlias(xAttr(t.Attr, "typeface"), ctx.theme); tf != "" {
					if run.FontEA == "" {
						run.FontEA = tf
					}
					if run.FontFamily == "" {
						run.FontFamily = tf
					}
				}
				skipXMLElement(dec)
			case "cs":
				if tf := resolveFontAlias(xAttr(t.Attr, "typeface"), ctx.theme); tf != "" {
					if run.FontCS == "" {
						run.FontCS = tf
					}
					if run.FontFamily == "" {
						run.FontFamily = tf
					}
				}
				skipXMLElement(dec)
			case "sym":
				if tf := resolveFontAlias(xAttr(t.Attr, "typeface"), ctx.theme); tf != "" {
					if run.FontSym == "" {
						run.FontSym = tf
					}
					if run.FontFamily == "" {
						run.FontFamily = tf
					}
				}
				skipXMLElement(dec)
			case "hlinkClick":
				if safe := resolvePPTXHlink(t.Attr, ctx); safe != "" {
					run.Hyperlink = safe
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
}

func parsePPTXPic(dec *xml.Decoder, ctx *pptxParseCtx) (Element, bool) {
	el := Element{Kind: ElementPicture, Opacity: 1}
	var dummyTpl pptxPlaceholderTpl
	var hasXfrm, hidden, isPh bool
	var phType string
	var phIdx int
	var hasIdx bool
	var custGeomAst *custGeomAst
	var avs map[string]float64

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "cNvPr":
				el.ID = xAttr(t.Attr, "id")
				el.Name = xAttr(t.Attr, "name")
				el.AltText = xAttr(t.Attr, "descr")
				if h, ok := xAttrBool(t.Attr, "hidden"); ok && h {
					hidden = true
				}
				skipXMLElement(dec)
			case "ph":
				isPh = true
				phType = xAttr(t.Attr, "type")
				el.PlaceholderType = phType
				if v, ok := xAttrInt(t.Attr, "idx"); ok {
					phIdx = int(v)
					el.PlaceholderIdx = phIdx
					hasIdx = true
				}
				skipXMLElement(dec)
			case "audioFile":
				rid := xAttr(t.Attr, "link")
				if rel, ok := ctx.rels[rid]; ok {
					el.Kind = ElementMedia
					el.MediaKind = "audio"
					el.AssetPath = rel.Target
					ctx.recordAsset(rel.Target)
				}
				skipXMLElement(dec)
			case "videoFile":
				rid := xAttr(t.Attr, "link")
				if rel, ok := ctx.rels[rid]; ok {
					el.Kind = ElementMedia
					el.MediaKind = "video"
					el.AssetPath = rel.Target
					ctx.recordAsset(rel.Target)
				}
				skipXMLElement(dec)
			case "media":
				rid := xAttr(t.Attr, "embed")
				if rid == "" {
					rid = xAttr(t.Attr, "link")
				}
				if rel, ok := ctx.rels[rid]; ok {
					if mk := ClassifyMediaExt(rel.Target); mk == "audio" || mk == "video" {
						el.Kind = ElementMedia
						el.MediaKind = mk
						el.AssetPath = rel.Target
						ctx.recordAsset(rel.Target)
					}
				}
				skipXMLElement(dec)
			case "blip":
				rid := xAttr(t.Attr, "embed")
				if rid == "" {
					rid = xAttr(t.Attr, "link")
				}
				if rel, ok := ctx.rels[rid]; ok && !strings.EqualFold(rel.TargetMode, "External") {
					if el.Kind != ElementMedia {
						el.AssetPath = rel.Target
						el.MediaKind = ClassifyMediaExt(rel.Target)
						ctx.recordAsset(rel.Target)
					}
				}
				bDepth := 1
				for bDepth > 0 {
					bt, bErr := dec.Token()
					if bErr != nil {
						break
					}
					switch be := bt.(type) {
					case xml.StartElement:
						switch be.Name.Local {
						case "alphaModFix":
							if amt, ok := xAttrInt(be.Attr, "amt"); ok && amt >= 0 {
								el.Opacity = clamp01(el.Opacity * float64(amt) / 100000.0)
							}
						case "svgBlip":
							svgRID := xAttr(be.Attr, "embed")
							if svgRID == "" {
								svgRID = xAttr(be.Attr, "link")
							}
							if svgRel, ok := ctx.rels[svgRID]; ok && !strings.EqualFold(svgRel.TargetMode, "External") && el.Kind != ElementMedia {
								el.AssetPath = svgRel.Target
								el.MediaKind = ClassifyMediaExt(svgRel.Target)
								ctx.recordAsset(svgRel.Target)
							}
						}
						bDepth++
					case xml.EndElement:
						bDepth--
					}
				}
			case "srcRect":
				if v, ok := xAttrInt(t.Attr, "l"); ok {
					el.CropLeft = clamp01(float64(v) / 100000.0)
				}
				if v, ok := xAttrInt(t.Attr, "t"); ok {
					el.CropTop = clamp01(float64(v) / 100000.0)
				}
				if v, ok := xAttrInt(t.Attr, "r"); ok {
					el.CropRight = clamp01(float64(v) / 100000.0)
				}
				if v, ok := xAttrInt(t.Attr, "b"); ok {
					el.CropBottom = clamp01(float64(v) / 100000.0)
				}
				skipXMLElement(dec)
			case "spPr":
				parseSpPrElement(dec, ctx, &el, &dummyTpl, &hasXfrm, &custGeomAst, &avs, nil, nil)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	if hidden {
		return el, false
	}
	if isPh {
		layPh, mstPh, _, resolvedType := lookupPlaceholderChain(ctx, phType, phIdx, hasIdx)
		if el.PlaceholderType == "" && resolvedType != "" {
			el.PlaceholderType = resolvedType
		}
		for _, p := range []*pptxPlaceholderTpl{layPh, mstPh} {
			if p == nil {
				continue
			}
			if !hasXfrm && p.HasXfrm {
				el.X, el.Y, el.Width, el.Height = p.X, p.Y, p.Width, p.Height
				hasXfrm = true
			}
			if !dummyTpl.HasRot && p.HasRot {
				el.RotationDeg = p.RotationDeg
				dummyTpl.HasRot = true
			}
			if !dummyTpl.HasFlipH && p.HasFlipH {
				el.FlipH = p.FlipH
				dummyTpl.HasFlipH = true
			}
			if !dummyTpl.HasFlipV && p.HasFlipV {
				el.FlipV = p.FlipV
				dummyTpl.HasFlipV = true
			}
		}
	}
	return el, true
}

func parsePPTXGraphicFrame(dec *xml.Decoder, ctx *pptxParseCtx) ([]Element, bool) {
	el := Element{Opacity: 1}
	var outElems []Element
	var hidden, hasXfrm, isPh, hasIdx bool
	var phType string
	var phIdx int
	var hasTbl, hasChart, hasSmartArt bool

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "cNvPr":
				el.ID = xAttr(t.Attr, "id")
				el.Name = xAttr(t.Attr, "name")
				if h, ok := xAttrBool(t.Attr, "hidden"); ok && h {
					hidden = true
				}
				skipXMLElement(dec)
			case "ph":
				isPh = true
				phType = xAttr(t.Attr, "type")
				el.PlaceholderType = phType
				if v, ok := xAttrInt(t.Attr, "idx"); ok {
					phIdx = int(v)
					el.PlaceholderIdx = phIdx
					hasIdx = true
				}
				skipXMLElement(dec)
			case "xfrm":
				x, y, w, h, _, _, _, _, rot, fh, fv := parseXfrmElement(dec, t)
				el.X, el.Y, el.Width, el.Height = x, y, w, h
				el.RotationDeg, el.FlipH, el.FlipV = rot, fh, fv
				hasXfrm = w > 0 || h > 0 || x != 0 || y != 0
			case "tbl":
				el.Kind = ElementTable
				el.Table = parsePPTXTable(dec, ctx)
				hasTbl = true
			case "oleObj":
				spid := xAttr(t.Attr, "spid")
				oleName := xAttr(t.Attr, "name")
				var olePic Element
				var hasOlePic bool
				oDepth := 1
				for oDepth > 0 {
					ot, oErr := dec.Token()
					if oErr != nil {
						break
					}
					switch oe := ot.(type) {
					case xml.StartElement:
						if oe.Name.Local == "pic" && !hasOlePic {
							if picEl, pok := parsePPTXPic(dec, ctx); pok {
								olePic = picEl
								hasOlePic = true
							}
						} else {
							oDepth++
						}
					case xml.EndElement:
						oDepth--
					}
				}
				if hasOlePic && olePic.AssetPath != "" {
					el.Kind = ElementPicture
					el.AssetPath = olePic.AssetPath
					el.MediaKind = olePic.MediaKind
					el.CropLeft, el.CropTop, el.CropRight, el.CropBottom = olePic.CropLeft, olePic.CropTop, olePic.CropRight, olePic.CropBottom
					if el.AltText == "" {
						el.AltText = olePic.AltText
					}
					if el.Name == "" {
						el.Name = oleName
					}
					hasChart = true
				} else if spid != "" && ctx.vmlImages != nil {
					if vmlTgt := ctx.vmlImages[spid]; vmlTgt != "" {
						el.Kind = ElementPicture
						el.AssetPath = vmlTgt
						el.MediaKind = ClassifyMediaExt(vmlTgt)
						if el.Name == "" {
							el.Name = oleName
						}
						ctx.recordAsset(vmlTgt)
						hasChart = true
					}
				}
			case "chart":
				rid := xAttr(t.Attr, "id")
				if rel, ok := ctx.rels[rid]; ok {
					if cb, cok := readZipEntry(ctx.files, rel.Target); cok {
						el.Kind = ElementChart
						el.Chart = parseOOXMLChartWithClrMap(cb, ctx.theme, ctx.clrMap)
						hasChart = el.Chart != nil
					}
				}
				skipXMLElement(dec)
			case "relIds":
				// SmartArt: prefer rendered drawing*.xml shapes, fallback to data*.xml text extraction
				dmRid := xAttr(t.Attr, "dm")
				drawingPath := findSmartArtDrawingPath(ctx, dmRid)
				if drawingPath != "" {
					if db, dok := readZipEntry(ctx.files, drawingPath); dok {
						if dElems := parseSmartArtDrawingXML(db, drawingPath, ctx); len(dElems) > 0 {
							outElems = dElems
							hasSmartArt = true
						}
					}
				}
				if !hasSmartArt {
					if rel, ok := ctx.rels[dmRid]; ok {
						if db, dok := readZipEntry(ctx.files, rel.Target); dok {
							if txt := extractSmartArtText(db); txt != "" {
								el.Kind = ElementShape
								el.Text = &TextBody{
									Wrap:      true,
									FontScale: 1,
									Paragraphs: []TextParagraph{{
										Runs: []TextRun{{Text: txt, FontSizePt: 14, Color: "#1F2937"}},
									}},
								}
								hasChart = true
							}
						}
					}
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	if hidden {
		return nil, false
	}
	if isPh && !hasXfrm {
		layPh, mstPh, _, resolvedType := lookupPlaceholderChain(ctx, phType, phIdx, hasIdx)
		if el.PlaceholderType == "" && resolvedType != "" {
			el.PlaceholderType = resolvedType
		}
		for _, p := range []*pptxPlaceholderTpl{layPh, mstPh} {
			if p != nil && p.HasXfrm {
				el.X, el.Y, el.Width, el.Height = p.X, p.Y, p.Width, p.Height
				if el.RotationDeg == 0 && p.HasRot {
					el.RotationDeg = p.RotationDeg
				}
				break
			}
		}
	}
	if hasSmartArt {
		// Re-base SmartArt drawing elements if drawing root started near (0,0) and frame has offset
		if el.X != 0 || el.Y != 0 {
			minX, minY := outElems[0].X, outElems[0].Y
			for _, se := range outElems[1:] {
				if se.X < minX {
					minX = se.X
				}
				if se.Y < minY {
					minY = se.Y
				}
			}
			// Only offset if drawing elements are relative to origin (< 20pt) while frame sits further right/down
			if minX < 20 && minY < 20 && (el.X > 20 || el.Y > 20) {
				for i := range outElems {
					outElems[i].X += el.X
					outElems[i].Y += el.Y
				}
			}
		}
		return outElems, true
	}
	if hasTbl || hasChart {
		return []Element{el}, true
	}
	return nil, false
}

func findSmartArtDrawingPath(ctx *pptxParseCtx, dmRid string) string {
	// First check dataN.xml for <dsp:dataModelExt relId="..."/> resolved against the slide's rels.
	if rel, ok := ctx.rels[dmRid]; ok && rel.Target != "" {
		if db, dok := readZipEntry(ctx.files, rel.Target); dok {
			dec := xml.NewDecoder(bytes.NewReader(db))
			for {
				tok, err := dec.Token()
				if err != nil {
					break
				}
				if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "dataModelExt" {
					if drawRid := xAttr(se.Attr, "relId"); drawRid != "" {
						if dRel, ok := ctx.rels[drawRid]; ok && dRel.Target != "" {
							return dRel.Target
						}
					}
				}
			}
		}
		// Fallback: pair diagram dataN.xml -> drawingN.xml so slides with multiple SmartArt frames stay separated.
		base := path.Base(rel.Target)
		if strings.HasPrefix(strings.ToLower(base), "data") {
			candidate := path.Join(path.Dir(rel.Target), "drawing"+base[4:])
			if _, ok := readZipEntry(ctx.files, candidate); ok {
				return candidate
			}
		}
		if dmRels := parseRelsFile(ctx.files, rel.Target); len(dmRels) > 0 {
			for _, dr := range dmRels {
				if strings.Contains(strings.ToLower(dr.Type), "diagramdrawing") && dr.Target != "" {
					return dr.Target
				}
			}
		}
	}
	var drawingRel string
	count := 0
	for _, rel := range ctx.rels {
		if strings.Contains(strings.ToLower(rel.Type), "diagramdrawing") && rel.Target != "" {
			drawingRel = rel.Target
			count++
		}
	}
	if count == 1 {
		return drawingRel
	}
	return ""
}

func parseSmartArtDrawingXML(raw []byte, drawingPath string, ctx *pptxParseCtx) []Element {
	dCtx := *ctx
	dCtx.rels = parseRelsFile(ctx.files, drawingPath)
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if ok && se.Name.Local == "spTree" {
			elems, _ := parseSpTreeDepth(dec, "spTree", &dCtx, false, 0)
			return elems
		}
	}
	return nil
}

type pptxTableFillDef struct {
	kind  string // "", "none", "fillRef", "solid", "grad"
	idx   int
	color *themeColorSpec
	fill  *themeFillTemplate
}

type pptxTableBorderDef struct {
	line    *themeLineTemplate
	lnRefID int
	lnColor *themeColorSpec
}

type pptxTablePartStyleDef struct {
	fill      *pptxTableFillDef
	borders   [6]*pptxTableBorderDef // 0=top, 1=right, 2=bottom, 3=left, 4=insideH, 5=insideV
	bold      *bool
	italic    *bool
	txColor   *themeColorSpec
	txFontRef string
}

type pptxTableStyleDef struct {
	wholeTbl *pptxTablePartStyleDef
	firstRow *pptxTablePartStyleDef
	lastRow  *pptxTablePartStyleDef
	firstCol *pptxTablePartStyleDef
	lastCol  *pptxTablePartStyleDef
	band1H   *pptxTablePartStyleDef
	band2H   *pptxTablePartStyleDef
	band1V   *pptxTablePartStyleDef
	band2V   *pptxTablePartStyleDef
	nwCell   *pptxTablePartStyleDef
	neCell   *pptxTablePartStyleDef
	swCell   *pptxTablePartStyleDef
	seCell   *pptxTablePartStyleDef
}

type pptxTablePartStyle struct {
	fill    *Fill
	border  [6]*Stroke // 0=top, 1=right, 2=bottom, 3=left, 4=insideH, 5=insideV
	txStyle *TextLevelProps
}

type pptxTableStyle struct {
	wholeTbl pptxTablePartStyle
	firstRow pptxTablePartStyle
	lastRow  pptxTablePartStyle
	firstCol pptxTablePartStyle
	lastCol  pptxTablePartStyle
	band1H   pptxTablePartStyle
	band2H   pptxTablePartStyle
	band1V   pptxTablePartStyle
	band2V   pptxTablePartStyle
	nwCell   pptxTablePartStyle
	neCell   pptxTablePartStyle
	swCell   pptxTablePartStyle
	seCell   pptxTablePartStyle
}

func parsePPTXTableStylesDefsXML(raw []byte) map[string]*pptxTableStyleDef {
	out := make(map[string]*pptxTableStyleDef)
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var curID string
	var curStyle *pptxTableStyleDef
	var partName string
	var part *pptxTablePartStyleDef

	parseBorderSide := func() *pptxTableBorderDef {
		bd := &pptxTableBorderDef{}
		bDepth := 1
		for bDepth > 0 {
			bt, berr := dec.Token()
			if berr != nil {
				break
			}
			switch be := bt.(type) {
			case xml.StartElement:
				switch be.Name.Local {
				case "ln":
					lt := themeLineTemplate{stroke: Stroke{WidthPt: 1, Dash: "solid", Opacity: 1}}
					if w, ok := xAttrInt(be.Attr, "w"); ok && w > 0 {
						lt.stroke.WidthPt = emuToPt(w)
					}
					var noFill bool
					lDepth := 1
					for lDepth > 0 {
						lk, lErr := dec.Token()
						if lErr != nil {
							break
						}
						switch ls := lk.(type) {
						case xml.StartElement:
							switch ls.Name.Local {
							case "noFill":
								noFill = true
								skipXMLElement(dec)
							case "solidFill":
								lt.color = parseColorSpecContainer(dec)
							case "prstDash":
								if v := xAttr(ls.Attr, "val"); v != "" {
									lt.stroke.Dash = v
								}
								skipXMLElement(dec)
							default:
								lDepth++
							}
						case xml.EndElement:
							lDepth--
						}
					}
					if noFill {
						lt.stroke = Stroke{Color: "none", WidthPt: 0, Opacity: 0}
					}
					bd.line = &lt
				case "lnRef":
					if idx, ok := xAttrInt(be.Attr, "idx"); ok {
						bd.lnRefID = int(idx)
					}
					bd.lnColor = parseColorSpecContainer(dec)
				default:
					bDepth++
				}
			case xml.EndElement:
				bDepth--
			}
		}
		return bd
	}

	assignPart := func(ts *pptxTableStyleDef, name string, p *pptxTablePartStyleDef) {
		if ts == nil || p == nil {
			return
		}
		switch name {
		case "wholeTbl":
			ts.wholeTbl = p
		case "firstRow":
			ts.firstRow = p
		case "lastRow":
			ts.lastRow = p
		case "firstCol":
			ts.firstCol = p
		case "lastCol":
			ts.lastCol = p
		case "band1H":
			ts.band1H = p
		case "band2H":
			ts.band2H = p
		case "band1V":
			ts.band1V = p
		case "band2V":
			ts.band2V = p
		case "nwCell":
			ts.nwCell = p
		case "neCell":
			ts.neCell = p
		case "swCell":
			ts.swCell = p
		case "seCell":
			ts.seCell = p
		}
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblStyle":
				curID = strings.TrimSpace(xAttr(t.Attr, "styleId"))
				curStyle = &pptxTableStyleDef{}
			case "wholeTbl", "firstRow", "lastRow", "firstCol", "lastCol", "band1H", "band2H", "band1V", "band2V", "nwCell", "neCell", "swCell", "seCell":
				if curID != "" {
					partName = t.Name.Local
					part = &pptxTablePartStyleDef{}
				}
			case "tcTxStyle":
				if part != nil {
					if b, ok := xAttrBool(t.Attr, "b"); ok {
						part.bold = &b
					}
					if it, ok := xAttrBool(t.Attr, "i"); ok {
						part.italic = &it
					}
					txDepth := 1
					for txDepth > 0 {
						tt, terr := dec.Token()
						if terr != nil {
							break
						}
						switch te := tt.(type) {
						case xml.StartElement:
							if isColorNodeName(te.Name.Local) {
								c := parseColorToken(dec, te)
								part.txColor = &c
							} else if te.Name.Local == "fontRef" {
								part.txFontRef = strings.ToLower(strings.TrimSpace(xAttr(te.Attr, "idx")))
								if c := parseColorSpecContainer(dec); c != nil && part.txColor == nil {
									part.txColor = c
								}
							} else {
								txDepth++
							}
						case xml.EndElement:
							txDepth--
						}
					}
				}
			case "fill":
				if part != nil {
					fDepth := 1
					for fDepth > 0 {
						ft, ferr := dec.Token()
						if ferr != nil {
							break
						}
						switch fe := ft.(type) {
						case xml.StartElement:
							switch fe.Name.Local {
							case "noFill":
								skipXMLElement(dec)
								part.fill = &pptxTableFillDef{kind: "none"}
							case "solidFill":
								cs := parseColorSpecContainer(dec)
								if cs != nil {
									part.fill = &pptxTableFillDef{kind: "solid", color: cs}
								} else {
									part.fill = &pptxTableFillDef{kind: "none"}
								}
							case "gradFill":
								tpls := parseThemeFillStyleList(dec, "fill")
								// If parsed via gradFill sub-decoder we handle stops inline cleanly:
								_ = tpls
								part.fill = &pptxTableFillDef{kind: "none"}
							default:
								fDepth++
							}
						case xml.EndElement:
							fDepth--
						}
					}
				}
			case "fillRef":
				if part != nil {
					idx, _ := xAttrInt(t.Attr, "idx")
					cs := parseColorSpecContainer(dec)
					if idx > 0 {
						part.fill = &pptxTableFillDef{kind: "fillRef", idx: int(idx), color: cs}
					}
				}
			case "top", "right", "bottom", "left", "insideH", "insideV":
				if part != nil {
					idx := 0
					switch t.Name.Local {
					case "right":
						idx = 1
					case "bottom":
						idx = 2
					case "left":
						idx = 3
					case "insideH":
						idx = 4
					case "insideV":
						idx = 5
					}
					part.borders[idx] = parseBorderSide()
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "wholeTbl", "firstRow", "lastRow", "firstCol", "lastCol", "band1H", "band2H", "band1V", "band2V", "nwCell", "neCell", "swCell", "seCell":
				if partName == t.Name.Local && curStyle != nil && part != nil {
					assignPart(curStyle, partName, part)
					partName = ""
					part = nil
				}
			case "tblStyle":
				if curID != "" && curStyle != nil {
					out[curID] = curStyle
					curID = ""
					curStyle = nil
				}
			}
		}
	}
	return out
}

func resolvePPTXTableStyleDef(def *pptxTableStyleDef, theme Theme, clrMap map[string]string) pptxTableStyle {
	resolvePart := func(p *pptxTablePartStyleDef) pptxTablePartStyle {
		var out pptxTablePartStyle
		if p == nil {
			return out
		}
		if p.fill != nil {
			switch p.fill.kind {
			case "none":
				out.fill = &Fill{Kind: "none"}
			case "solid":
				if p.fill.color != nil {
					c, a := ResolveThemeColor(p.fill.color.kind, p.fill.color.val, "", theme, clrMap, p.fill.color.transforms)
					if c != "" {
						out.fill = &Fill{Kind: "solid", Color: c, Opacity: a}
					}
				}
			case "fillRef":
				var phC string
				var phA float64 = 1
				if p.fill.color != nil {
					phC, phA = ResolveThemeColor(p.fill.color.kind, p.fill.color.val, "", theme, clrMap, p.fill.color.transforms)
				}
				fIdx := p.fill.idx - 1
				if fIdx >= 0 && fIdx < len(theme.fillTemplates) {
					f := resolveThemeFillTemplate(theme.fillTemplates[fIdx], phC, phA, theme, clrMap)
					out.fill = &f
				} else if phC != "" {
					out.fill = &Fill{Kind: "solid", Color: phC, Opacity: phA}
				}
			}
		}
		for i, bd := range p.borders {
			if bd == nil {
				continue
			}
			if bd.line != nil {
				if bd.line.stroke.Color == "none" {
					sc := bd.line.stroke
					out.border[i] = &sc
				} else {
					out.border[i] = resolveThemeLineTemplate(*bd.line, "", 1, theme, clrMap)
				}
			} else if bd.lnRefID > 0 {
				var phC string
				var phA float64 = 1
				if bd.lnColor != nil {
					phC, phA = ResolveThemeColor(bd.lnColor.kind, bd.lnColor.val, "", theme, clrMap, bd.lnColor.transforms)
				}
				lIdx := bd.lnRefID - 1
				if lIdx >= 0 && lIdx < len(theme.lineTemplates) {
					out.border[i] = resolveThemeLineTemplate(theme.lineTemplates[lIdx], phC, phA, theme, clrMap)
				} else if phC != "" {
					out.border[i] = &Stroke{Color: phC, Opacity: phA, WidthPt: 1.0, Dash: "solid"}
				}
			}
		}
		if p.bold != nil || p.italic != nil || p.txColor != nil || p.txFontRef != "" {
			tx := &TextLevelProps{
				Bold:   p.bold,
				Italic: p.italic,
			}
			if p.txColor != nil {
				c, _ := ResolveThemeColor(p.txColor.kind, p.txColor.val, "", theme, clrMap, p.txColor.transforms)
				tx.Color = c
			}
			if p.txFontRef == "major" && theme.MajorFont != "" {
				tx.FontFamily = theme.MajorFont
			} else if p.txFontRef == "minor" && theme.MinorFont != "" {
				tx.FontFamily = theme.MinorFont
			}
			out.txStyle = tx
		}
		return out
	}

	if def == nil {
		return pptxTableStyle{}
	}
	return pptxTableStyle{
		wholeTbl: resolvePart(def.wholeTbl),
		firstRow: resolvePart(def.firstRow),
		lastRow:  resolvePart(def.lastRow),
		firstCol: resolvePart(def.firstCol),
		lastCol:  resolvePart(def.lastCol),
		band1H:   resolvePart(def.band1H),
		band2H:   resolvePart(def.band2H),
		band1V:   resolvePart(def.band1V),
		band2V:   resolvePart(def.band2V),
		nwCell:   resolvePart(def.nwCell),
		neCell:   resolvePart(def.neCell),
		swCell:   resolvePart(def.swCell),
		seCell:   resolvePart(def.seCell),
	}
}

func builtinPPTXTableStyleDef(styleID string) *pptxTableStyleDef {
	accentForGUID := map[string]string{
		"{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}": "accent1", // Medium Style 2 - Accent 1
		"{21E4AEA4-8DFA-4A89-87EB-49C32662AFE0}": "accent2", // Medium Style 2 - Accent 2
		"{F5AB1C69-6EDB-4FF4-983F-18BD219EF322}": "accent3", // Medium Style 2 - Accent 3
		"{00A15C55-8517-42AA-B614-E9B94910E393}": "accent4", // Medium Style 2 - Accent 4
		"{7DF18680-E054-41AD-82C1-D2D1DC09427B}": "accent5", // Medium Style 2 - Accent 5
		"{93296810-A885-4BE3-A3E7-6D5BEEA58F35}": "accent6", // Medium Style 2 - Accent 6
	}
	upperID := strings.ToUpper(strings.TrimSpace(styleID))
	whiteBdr := &pptxTableBorderDef{line: &themeLineTemplate{
		stroke: Stroke{WidthPt: 1, Dash: "solid", Opacity: 1},
		color:  &themeColorSpec{kind: "schemeClr", val: "lt1"},
	}}
	gridBdr := &pptxTableBorderDef{line: &themeLineTemplate{
		stroke: Stroke{WidthPt: 1, Dash: "solid", Opacity: 1},
		color:  &themeColorSpec{kind: "schemeClr", val: "tx1"},
	}}
	if acc, ok := accentForGUID[upperID]; ok {
		bTrue := true
		return &pptxTableStyleDef{
			wholeTbl: &pptxTablePartStyleDef{
				fill:    &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc, transforms: []ColorTransform{{Name: "tint", Value: 20000}}}},
				borders: [6]*pptxTableBorderDef{whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr},
			},
			firstRow: &pptxTablePartStyleDef{
				fill:    &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc}},
				borders: [6]*pptxTableBorderDef{whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr},
				bold:    &bTrue,
				txColor: &themeColorSpec{kind: "schemeClr", val: "lt1"},
			},
			lastRow: &pptxTablePartStyleDef{
				fill:    &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc}},
				borders: [6]*pptxTableBorderDef{whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr},
				bold:    &bTrue,
				txColor: &themeColorSpec{kind: "schemeClr", val: "lt1"},
			},
			firstCol: &pptxTablePartStyleDef{
				fill:    &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc}},
				borders: [6]*pptxTableBorderDef{whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr},
				bold:    &bTrue,
				txColor: &themeColorSpec{kind: "schemeClr", val: "lt1"},
			},
			lastCol: &pptxTablePartStyleDef{
				fill:    &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc}},
				borders: [6]*pptxTableBorderDef{whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr, whiteBdr},
				bold:    &bTrue,
				txColor: &themeColorSpec{kind: "schemeClr", val: "lt1"},
			},
			band1H: &pptxTablePartStyleDef{
				fill: &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc, transforms: []ColorTransform{{Name: "tint", Value: 40000}}}},
			},
			band1V: &pptxTablePartStyleDef{
				fill: &pptxTableFillDef{kind: "solid", color: &themeColorSpec{kind: "schemeClr", val: acc, transforms: []ColorTransform{{Name: "tint", Value: 40000}}}},
			},
		}
	}
	if upperID == "{5940675A-B579-460E-94D1-54222C63F5DA}" { // No Style, Table Grid
		return &pptxTableStyleDef{
			wholeTbl: &pptxTablePartStyleDef{
				borders: [6]*pptxTableBorderDef{gridBdr, gridBdr, gridBdr, gridBdr, gridBdr, gridBdr},
			},
		}
	}
	return nil
}

type pptxCellRawTx struct {
	rawTx   []byte
	margins [4]*float64 // l, r, t, b
}

func parsePPTXTable(dec *xml.Decoder, ctx *pptxParseCtx) *Table {
	tbl := &Table{}
	var styleID string
	var readStyleID bool
	var tblFill *Fill
	var rawCells [][]pptxCellRawTx
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblPr":
				if v, ok := xAttrBool(t.Attr, "firstRow"); ok {
					tbl.HeaderRow = v
				}
				if v, ok := xAttrBool(t.Attr, "lastRow"); ok {
					tbl.LastRow = v
				}
				if v, ok := xAttrBool(t.Attr, "firstCol"); ok {
					tbl.FirstCol = v
				}
				if v, ok := xAttrBool(t.Attr, "lastCol"); ok {
					tbl.LastCol = v
				}
				if v, ok := xAttrBool(t.Attr, "bandRow"); ok {
					tbl.BandedRows = v
				}
				if v, ok := xAttrBool(t.Attr, "bandCol"); ok {
					tbl.BandedCols = v
				}
				depth++
			case "solidFill", "gradFill", "noFill", "blipFill", "pattFill":
				if depth == 2 && tblFill == nil {
					tblFill = parseFillElement(dec, t, "", ctx.theme, ctx.clrMap, ctx.rels, ctx.docAssets)
					if tblFill != nil && tblFill.AssetPath != "" {
						ctx.recordAsset(tblFill.AssetPath)
					}
				} else {
					skipXMLElement(dec)
				}
			case "tableStyleId":
				readStyleID = true
				depth++
			case "gridCol":
				if w, ok := xAttrInt(t.Attr, "w"); ok && w > 0 {
					tbl.ColWidthsPt = append(tbl.ColWidthsPt, emuToPt(w))
				}
				skipXMLElement(dec)
			case "tr":
				row, rtx := parsePPTXTableRow(dec, t, ctx)
				tbl.Rows = append(tbl.Rows, row)
				rawCells = append(rawCells, rtx)
			default:
				depth++
			}
		case xml.CharData:
			if readStyleID {
				styleID += strings.TrimSpace(string(t))
			}
		case xml.EndElement:
			if t.Name.Local == "tableStyleId" {
				readStyleID = false
			}
			depth--
		}
	}

	var ts pptxTableStyle
	if styleID != "" {
		var def *pptxTableStyleDef
		if ctx.tableStyles != nil {
			def = ctx.tableStyles[styleID]
		}
		if def == nil {
			def = builtinPPTXTableStyleDef(styleID)
		}
		if def != nil {
			ts = resolvePPTXTableStyleDef(def, ctx.theme, ctx.clrMap)
		}
	}

	cellTxStyles := applyPPTXTableStyle(tbl, ts, tblFill)

	var otherStyle *TextListStyle
	if ctx.master != nil {
		otherStyle = ctx.master.OtherStyle
	}
	for ri := range tbl.Rows {
		for ci := range tbl.Rows[ri].Cells {
			var cr pptxCellRawTx
			if ri < len(rawCells) && ci < len(rawCells[ri]) {
				cr = rawCells[ri][ci]
			}
			var fontRef *TextLevelProps
			var cellPh *pptxPlaceholderTpl
			if ri < len(cellTxStyles) && ci < len(cellTxStyles[ri]) {
				fontRef = cellTxStyles[ri][ci]
				if fontRef != nil {
					cellPh = &pptxPlaceholderTpl{LstStyle: &TextListStyle{Default: fontRef}}
				}
			}
			if len(cr.rawTx) > 0 {
				tb, bp, _ := parsePPTXTxBody(cr.rawTx, ctx, false, cellPh, nil, otherStyle, ctx.theme.DefaultText, fontRef)
				if tb != nil {
					if cr.margins[0] != nil && bp.MarginLeftPt == nil {
						tb.MarginLeftPt = *cr.margins[0]
					}
					if cr.margins[1] != nil && bp.MarginRightPt == nil {
						tb.MarginRightPt = *cr.margins[1]
					}
					if cr.margins[2] != nil && bp.MarginTopPt == nil {
						tb.MarginTopPt = *cr.margins[2]
					}
					if cr.margins[3] != nil && bp.MarginBottomPt == nil {
						tb.MarginBottomPt = *cr.margins[3]
					}
					tbl.Rows[ri].Cells[ci].Text = tb
				}
			}
			// Clear explicit noFill / noLine sentinels on cell borders/fill after cascade?
			// Note: Keep Border*{Color:"none"} because DeckSlideCanvas treats Color:"none" as suppressed border!
			if c := &tbl.Rows[ri].Cells[ci]; c.Fill != nil && c.Fill.Kind == "none" {
				c.Fill = nil
			}
		}
	}
	return tbl
}

func applyPPTXTableStyle(tbl *Table, ts pptxTableStyle, tblFill *Fill) [][]*TextLevelProps {
	nRows := len(tbl.Rows)
	txOut := make([][]*TextLevelProps, nRows)
	applyEdge := func(dst **Stroke, src *Stroke) {
		if *dst == nil && src != nil {
			sc := *src
			*dst = &sc
		}
	}
	mergeTx := func(dst *TextLevelProps, src *TextLevelProps) *TextLevelProps {
		if src == nil {
			return dst
		}
		if dst == nil {
			cp := *src
			return &cp
		}
		if dst.FontFamily == "" && src.FontFamily != "" {
			dst.FontFamily = src.FontFamily
		}
		if dst.Color == "" && src.Color != "" {
			dst.Color = src.Color
		}
		if dst.Bold == nil && src.Bold != nil {
			b := *src.Bold
			dst.Bold = &b
		}
		if dst.Italic == nil && src.Italic != nil {
			it := *src.Italic
			dst.Italic = &it
		}
		return dst
	}
	applyPart := func(cell *TableCell, curTx **TextLevelProps, p pptxTablePartStyle, isFirstRow, isLastRow, isFirstCol, isLastCol bool) {
		if cell.Fill == nil && p.fill != nil {
			fc := *p.fill
			cell.Fill = &fc
		}
		if isFirstRow {
			applyEdge(&cell.BorderTop, p.border[0])
		} else {
			applyEdge(&cell.BorderTop, p.border[4]) // insideH
			if p.border[4] == nil {
				applyEdge(&cell.BorderTop, p.border[0])
			}
		}
		if isLastRow {
			applyEdge(&cell.BorderBottom, p.border[2])
		} else {
			applyEdge(&cell.BorderBottom, p.border[4])
			if p.border[4] == nil {
				applyEdge(&cell.BorderBottom, p.border[2])
			}
		}
		if isFirstCol {
			applyEdge(&cell.BorderLeft, p.border[3])
		} else {
			applyEdge(&cell.BorderLeft, p.border[5]) // insideV
			if p.border[5] == nil {
				applyEdge(&cell.BorderLeft, p.border[3])
			}
		}
		if isLastCol {
			applyEdge(&cell.BorderRight, p.border[1])
		} else {
			applyEdge(&cell.BorderRight, p.border[5])
			if p.border[5] == nil {
				applyEdge(&cell.BorderRight, p.border[1])
			}
		}
		if p.txStyle != nil {
			*curTx = mergeTx(*curTx, p.txStyle)
		}
	}

	for ri := range tbl.Rows {
		nCols := len(tbl.Rows[ri].Cells)
		txOut[ri] = make([]*TextLevelProps, nCols)
		for ci := range tbl.Rows[ri].Cells {
			cell := &tbl.Rows[ri].Cells[ci]
			isFirstRow := tbl.HeaderRow && ri == 0
			isLastRow := tbl.LastRow && ri == nRows-1 && nRows > 1
			isFirstCol := tbl.FirstCol && ci == 0
			isLastCol := tbl.LastCol && ci == nCols-1 && nCols > 1
			var curTx *TextLevelProps

			// Highest priority -> lowest priority (fill/border only set when nil)
			if isFirstRow && isFirstCol {
				applyPart(cell, &curTx, ts.nwCell, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isFirstRow && isLastCol {
				applyPart(cell, &curTx, ts.neCell, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isLastRow && isFirstCol {
				applyPart(cell, &curTx, ts.swCell, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isLastRow && isLastCol {
				applyPart(cell, &curTx, ts.seCell, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isFirstRow {
				applyPart(cell, &curTx, ts.firstRow, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isLastRow {
				applyPart(cell, &curTx, ts.lastRow, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isFirstCol {
				applyPart(cell, &curTx, ts.firstCol, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if isLastCol {
				applyPart(cell, &curTx, ts.lastCol, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			}
			if tbl.BandedRows && !isFirstRow && !isLastRow {
				bandIdx := ri
				if tbl.HeaderRow {
					bandIdx = ri - 1
				}
				if bandIdx%2 == 0 {
					applyPart(cell, &curTx, ts.band1H, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
				} else {
					applyPart(cell, &curTx, ts.band2H, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
				}
			}
			if tbl.BandedCols && !isFirstCol && !isLastCol {
				bandIdx := ci
				if tbl.FirstCol {
					bandIdx = ci - 1
				}
				if bandIdx%2 == 0 {
					applyPart(cell, &curTx, ts.band1V, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
				} else {
					applyPart(cell, &curTx, ts.band2V, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
				}
			}
			applyPart(cell, &curTx, ts.wholeTbl, ri == 0, ri == nRows-1, ci == 0, ci == nCols-1)
			if cell.Fill == nil && tblFill != nil {
				fc := *tblFill
				cell.Fill = &fc
			}
			txOut[ri][ci] = curTx
		}
	}
	return txOut
}

func parsePPTXTableRow(dec *xml.Decoder, start xml.StartElement, ctx *pptxParseCtx) (TableRow, []pptxCellRawTx) {
	var row TableRow
	var rawCells []pptxCellRawTx
	if h, ok := xAttrInt(start.Attr, "h"); ok && h > 0 {
		row.HeightPt = emuToPt(h)
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "tc" {
				cell, rawTx := parsePPTXTableCell(dec, t, ctx)
				row.Cells = append(row.Cells, cell)
				rawCells = append(rawCells, rawTx)
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return row, rawCells
}

func parsePPTXTableCell(dec *xml.Decoder, start xml.StartElement, ctx *pptxParseCtx) (TableCell, pptxCellRawTx) {
	cell := TableCell{ColSpan: 1, RowSpan: 1, VertAlign: "middle"}
	var rawTx pptxCellRawTx
	if gs, ok := xAttrInt(start.Attr, "gridSpan"); ok && gs > 1 {
		cell.ColSpan = int(gs)
	}
	if rs, ok := xAttrInt(start.Attr, "rowSpan"); ok && rs > 1 {
		cell.RowSpan = int(rs)
	}
	if hm, _ := xAttrBool(start.Attr, "hMerge"); hm {
		cell.Merged = true
	}
	if vm, _ := xAttrBool(start.Attr, "vMerge"); vm {
		cell.Merged = true
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "txBody":
				rawTx.rawTx = readSubtreeXML(dec, t)
			case "tcPr":
				switch xAttr(t.Attr, "anchor") {
				case "t":
					cell.VertAlign = "top"
				case "b":
					cell.VertAlign = "bottom"
				case "ctr":
					cell.VertAlign = "middle"
				}
				if v, ok := xAttrInt(t.Attr, "marL"); ok {
					pt := emuToPt(v)
					rawTx.margins[0] = &pt
				}
				if v, ok := xAttrInt(t.Attr, "marR"); ok {
					pt := emuToPt(v)
					rawTx.margins[1] = &pt
				}
				if v, ok := xAttrInt(t.Attr, "marT"); ok {
					pt := emuToPt(v)
					rawTx.margins[2] = &pt
				}
				if v, ok := xAttrInt(t.Attr, "marB"); ok {
					pt := emuToPt(v)
					rawTx.margins[3] = &pt
				}
				parseTableCellPr(dec, ctx, &cell)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return cell, rawTx
}

func parseTableCellPr(dec *xml.Decoder, ctx *pptxParseCtx, cell *TableCell) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "noFill", "solidFill", "gradFill", "blipFill", "pattFill":
				cell.Fill = parseFillElement(dec, t, "", ctx.theme, ctx.clrMap, ctx.rels, ctx.docAssets)
				if cell.Fill != nil && cell.Fill.AssetPath != "" {
					ctx.recordAsset(cell.Fill.AssetPath)
				}
			case "lnL":
				cell.BorderLeft = parseTableBorderLine(dec, t, "", ctx.theme, ctx.clrMap)
			case "lnR":
				cell.BorderRight = parseTableBorderLine(dec, t, "", ctx.theme, ctx.clrMap)
			case "lnT":
				cell.BorderTop = parseTableBorderLine(dec, t, "", ctx.theme, ctx.clrMap)
			case "lnB":
				cell.BorderBottom = parseTableBorderLine(dec, t, "", ctx.theme, ctx.clrMap)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
}

func parseOOXMLChart(data []byte, theme Theme) *Chart {
	return parseOOXMLChartWithClrMap(data, theme, theme.ColorMap)
}

func parseOOXMLChartWithClrMap(data []byte, theme Theme, clrMap map[string]string) *Chart {
	if len(data) == 0 {
		return nil
	}
	if bytes.Contains(data, []byte("chartSpace")) && (bytes.Contains(data, []byte("plotAreaRegion")) || bytes.Contains(data, []byte("chartData"))) {
		if ex := parseChartExXML(data); ex != nil {
			return ex
		}
	}
	if clrMap == nil {
		clrMap = theme.ColorMap
	}
	chart := &Chart{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var inTitle, inLegend, inPlotArea bool
	var curSer *ChartSeries
	var curPlotType string
	var serBucket string // "tx" | "cat" | "val"
	curPtIdx := -1
	var hasPtIdx bool
	var inDPt bool
	dPtIdx := -1
	var readVal bool
	var ptText strings.Builder
	resolveIdx := func(curLen int) (int, bool) {
		idx := curLen
		if hasPtIdx {
			idx = curPtIdx
		}
		if idx < 0 || idx >= MaxChartPoints {
			return 0, false
		}
		return idx, true
	}

	assignSerColor := func(c string) {
		if curSer == nil || c == "" {
			return
		}
		if inDPt {
			if dPtIdx >= 0 && dPtIdx < MaxChartPoints {
				for len(curSer.PointColors) <= dPtIdx {
					curSer.PointColors = append(curSer.PointColors, "")
				}
				curSer.PointColors[dPtIdx] = c
			}
		} else if curSer.Color == "" {
			curSer.Color = c
		}
	}

	assignSerPattern := func(f *Fill) {
		if curSer == nil || f == nil || f.PatternPreset == "" {
			return
		}
		if inDPt && dPtIdx >= 0 && dPtIdx < MaxChartPoints {
			for len(curSer.PointPatterns) <= dPtIdx {
				curSer.PointPatterns = append(curSer.PointPatterns, ChartPattern{})
			}
			curSer.PointPatterns[dPtIdx] = ChartPattern{
				Preset:  f.PatternPreset,
				FgColor: f.Color,
				BgColor: f.PatternBgColor,
			}
		}
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			nm := t.Name.Local
			switch nm {
			case "title":
				if !inPlotArea {
					inTitle = true
				} else {
					skipXMLElement(dec)
				}
			case "plotArea":
				inPlotArea = true
			case "legend":
				inLegend = true
				chart.ShowLegend = true
			case "barChart", "bar3DChart":
				curPlotType = "col"
				if chart.ChartType == "" {
					chart.ChartType = "col"
				}
			case "barDir":
				if xAttr(t.Attr, "val") == "bar" {
					curPlotType = "bar"
					chart.ChartType = "bar"
				} else {
					curPlotType = "col"
					chart.ChartType = "col"
				}
			case "radarChart":
				curPlotType = "radar"
				if chart.ChartType == "" {
					chart.ChartType = "radar"
				}
			case "lineChart", "line3DChart", "stockChart":
				curPlotType = "line"
				if chart.ChartType == "" {
					chart.ChartType = "line"
				}
			case "grouping":
				if g := xAttr(t.Attr, "val"); g != "" {
					chart.Grouping = g
				}
			case "pieChart", "pie3DChart", "ofPieChart":
				curPlotType = "pie"
				if chart.ChartType == "" {
					chart.ChartType = "pie"
				}
			case "firstSliceAng":
				if a, ok := xAttrInt(t.Attr, "val"); ok {
					chart.FirstSliceAngle = int(a)
				}
			case "doughnutChart":
				curPlotType = "doughnut"
				if chart.ChartType == "" {
					chart.ChartType = "doughnut"
				}
			case "holeSize":
				if hs, ok := xAttrInt(t.Attr, "val"); ok && hs > 0 {
					chart.HoleSizePct = int(hs)
				}
			case "areaChart", "area3DChart", "surfaceChart", "surface3DChart":
				curPlotType = "area"
				if chart.ChartType == "" {
					chart.ChartType = "area"
				}
			case "scatterChart", "bubbleChart":
				curPlotType = "scatter"
				if chart.ChartType == "" {
					chart.ChartType = "scatter"
				}
			case "varyColors":
				if v, ok := xAttrBool(t.Attr, "val"); !ok || v {
					chart.VaryColors = true
				}
			case "ser":
				curSer = &ChartSeries{SeriesType: curPlotType}
			case "dPt":
				if curSer != nil {
					inDPt = true
					dPtIdx = -1
				}
			case "idx":
				if inDPt {
					if idx, ok := xAttrInt(t.Attr, "val"); ok && idx >= 0 && idx < MaxChartPoints {
						dPtIdx = int(idx)
					}
				}
			case "errBars", "dLbls", "trendline", "txPr":
				skipXMLElement(dec)
			case "tx":
				if curSer != nil {
					serBucket = "tx"
				}
			case "cat":
				if curSer != nil {
					serBucket = "cat"
				}
			case "xVal":
				if curSer != nil {
					serBucket = "xval"
				}
			case "val", "yVal":
				if curSer != nil {
					serBucket = "val"
				}
			case "pt":
				hasPtIdx = true
				curPtIdx = -1
				if idx, ok := xAttrInt(t.Attr, "idx"); ok {
					curPtIdx = int(idx)
				}
				ptText.Reset()
			case "v", "t":
				readVal = true
				ptText.Reset()
			case "solidFill":
				if curSer != nil {
					c, _ := parseColorContainer(dec, "solidFill", "", theme, clrMap)
					assignSerColor(c)
				} else {
					skipXMLElement(dec)
				}
			case "pattFill":
				if curSer != nil {
					f := parseFillElement(dec, t, "", theme, clrMap, nil, nil)
					if f != nil {
						assignSerColor(f.Color)
						assignSerPattern(f)
					}
				} else {
					skipXMLElement(dec)
				}
			case "gradFill":
				if curSer != nil {
					f := parseFillElement(dec, t, "", theme, clrMap, nil, nil)
					if f != nil {
						assignSerColor(f.Color)
					}
				} else {
					skipXMLElement(dec)
				}
			}
		case xml.CharData:
			if readVal {
				ptText.Write(t)
			}
		case xml.EndElement:
			nm := t.Name.Local
			switch nm {
			case "title":
				inTitle = false
			case "legend":
				inLegend = false
			case "plotArea":
				inPlotArea = false
			case "v", "t":
				readVal = false
				txt := strings.TrimSpace(ptText.String())
				if inTitle && !inLegend && txt != "" {
					if chart.Title != "" {
						chart.Title += " " + txt
					} else {
						chart.Title = txt
					}
				} else if curSer != nil && txt != "" {
					switch serBucket {
					case "tx":
						if curSer.Name == "" {
							curSer.Name = txt
						}
					case "cat":
						if idx, ok := resolveIdx(len(chart.Categories)); ok {
							for len(chart.Categories) <= idx {
								chart.Categories = append(chart.Categories, "")
							}
							if chart.Categories[idx] == "" {
								chart.Categories[idx] = txt
							}
						}
					case "xval":
						if idx, ok := resolveIdx(len(chart.Categories)); ok {
							for len(chart.Categories) <= idx {
								chart.Categories = append(chart.Categories, "")
							}
							if chart.Categories[idx] == "" {
								chart.Categories[idx] = txt
							}
						}
						if fv, err := strconv.ParseFloat(txt, 64); err == nil && !math.IsNaN(fv) && !math.IsInf(fv, 0) {
							if xIdx, ok := resolveIdx(len(curSer.XValues)); ok {
								for len(curSer.XValues) <= xIdx {
									curSer.XValues = append(curSer.XValues, 0)
								}
								curSer.XValues[xIdx] = fv
							}
						}
					case "val":
						if fv, err := strconv.ParseFloat(txt, 64); err == nil && !math.IsNaN(fv) && !math.IsInf(fv, 0) {
							if vIdx, ok := resolveIdx(len(curSer.Values)); ok {
								for len(curSer.Values) <= vIdx {
									curSer.Values = append(curSer.Values, 0)
								}
								curSer.Values[vIdx] = fv
							}
						}
					}
				}
				ptText.Reset()
			case "dPt":
				inDPt = false
				dPtIdx = -1
			case "pt":
				curPtIdx = -1
				hasPtIdx = false
			case "tx", "cat", "xVal", "val", "yVal":
				serBucket = ""
				curPtIdx = -1
				hasPtIdx = false
			case "ser":
				if curSer != nil {
					if curSer.Color == "" {
						accentKey := fmt.Sprintf("accent%d", (len(chart.Series)%6)+1)
						curSer.Color = theme.Colors[accentKey]
					}
					chart.Series = append(chart.Series, *curSer)
					curSer = nil
				}
			}
		}
	}

	if chart.ChartType == "" {
		chart.ChartType = "col"
	}
	if len(chart.Series) == 0 && len(chart.Categories) == 0 && chart.Title == "" {
		return nil
	}
	return chart
}

func extractSmartArtText(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var items []string
	var inT bool
	var cur strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inT = true
				cur.Reset()
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
				if s := strings.TrimSpace(cur.String()); s != "" {
					items = append(items, s)
				}
			}
		}
	}
	return strings.Join(items, " • ")
}

func parsePPTXNotesXML(raw []byte, theme Theme, clrMap map[string]string, rels map[string]pptxRel) (string, []TextParagraph) {
	ctx := &pptxParseCtx{
		theme:  theme,
		clrMap: copyColorMap(clrMap),
		rels:   rels,
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var paras []TextParagraph
	var lines []string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "sp" {
			continue
		}
		el, _, _, _, hidden := parsePPTXShape(dec, ctx, ElementShape, nil)
		if hidden || el.PlaceholderType == "sldNum" || el.PlaceholderType == "hdr" || el.PlaceholderType == "ftr" || el.PlaceholderType == "dt" || el.PlaceholderType == "sldImg" {
			continue
		}
		if el.Text != nil {
			for _, p := range el.Text.Paragraphs {
				txt := strings.TrimSpace(paragraphPlainText(p))
				if txt != "" {
					paras = append(paras, p)
					lines = append(lines, txt)
				}
			}
		}
	}
	return strings.Join(lines, "\n"), paras
}

func paragraphPlainText(p TextParagraph) string {
	var sb strings.Builder
	for _, r := range p.Runs {
		if r.Break {
			sb.WriteByte('\n')
		} else {
			sb.WriteString(r.Text)
		}
	}
	return sb.String()
}
