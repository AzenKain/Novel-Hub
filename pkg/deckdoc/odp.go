package deckdoc

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
)

type odpStyleDef struct {
	Name        string
	Parent      string
	Family      string
	FillKind    string // "", "none", "solid", "gradient", "bitmap"
	FillColor   string
	FillGrad    string
	FillImg     string
	Opacity     float64
	HasOpacity  bool
	StrokeKind  string // "", "none", "solid", "dash"
	StrokeColor string
	StrokeWidth float64
	VertAlign   string
	PadL, PadR  *float64
	PadT, PadB  *float64
	ColWidthPt  *float64
	RowHeightPt *float64
	BorderTop   *Stroke
	BorderRight *Stroke
	BorderBot   *Stroke
	BorderLeft  *Stroke
	ParaAlign   string
	MarginLeft  *float64
	Indent      *float64
	SpaceBef    *float64
	SpaceAft    *float64
	LineMult    *float64
	FontFamily  string
	FontSizePt  *float64
	Bold        *bool
	Italic      *bool
	Underline   *bool
	Strike      *bool
	TextColor   string
}

type odpGradient struct {
	StartColor string
	EndColor   string
	AngleDeg   float64
	Style      string
}

type odpMasterPage struct {
	Name           string
	PageLayoutName string
	DrawStyleName  string
	Shapes         []Element
}

type odpContext struct {
	version       string
	files         map[string]*zip.File
	fontFaces     map[string]string
	pageLayouts   map[string][2]float64 // layoutName -> [wPt, hPt]
	gradients     map[string]odpGradient
	fillImages    map[string]string // fill-image name -> asset path
	styles        map[string]*odpStyleDef
	defaultStyles map[string]*odpStyleDef
	listBullets   map[string]map[int]odpListLvl
	masters       map[string]*odpMasterPage
	masterOrder   []string
	docAssets     map[string]struct{}
	assetOrder    *[]string
	inlineAssets  []EmbeddedAsset
	defaultColors []string
	resolvedCache map[string]*odpStyleDef
}

func (ctx *odpContext) putStyle(st *odpStyleDef) {
	if st == nil || st.Name == "" {
		return
	}
	if st.Family != "" {
		ctx.styles[st.Family+":"+st.Name] = st
	}
	if _, exists := ctx.styles[st.Name]; !exists {
		ctx.styles[st.Name] = st
	}
}

type odpListLvl struct {
	isNum   bool
	bullet  string
	numFmt  string
	startAt int
}

// ParseODPBytes parses an ODF presentation (.odp, .otp, or flat .fodp).
func ParseODPBytes(data []byte) (*Deck, error) {
	return parseODPBytesWithOpts(data, false)
}

func parseODPBytesWithOpts(data []byte, skipAssets bool) (*Deck, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty odp data")
	}
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("odp data %d bytes exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<office:document")) {
		return parseODPContentSet(nil, data, data, data, skipAssets)
	}
	zr, err := openZipReaderBounded(data)
	if err != nil {
		return nil, fmt.Errorf("open odp zip: %w", err)
	}
	return parseODPZipWithOpts(zr, skipAssets)
}

func parseODPZipWithOpts(zr *zip.Reader, skipAssets bool) (*Deck, error) {
	files := readZipFileMap(zr)
	stylesXML, _ := readZipEntry(files, "styles.xml")
	contentXML, _ := readZipEntry(files, "content.xml")
	metaXML, _ := readZipEntry(files, "meta.xml")
	if len(contentXML) == 0 {
		return nil, fmt.Errorf("odp archive missing content.xml")
	}
	return parseODPContentSet(files, stylesXML, contentXML, metaXML, skipAssets)
}

func parseODPContentSet(files map[string]*zip.File, stylesXML, contentXML, metaXML []byte, skipAssets bool) (*Deck, error) {
	deck := NewDeck(FormatODP)
	assetOrder := make([]string, 0)
	ctx := &odpContext{
		files:         files,
		fontFaces:     make(map[string]string),
		pageLayouts:   make(map[string][2]float64),
		gradients:     make(map[string]odpGradient),
		fillImages:    make(map[string]string),
		styles:        make(map[string]*odpStyleDef),
		defaultStyles: make(map[string]*odpStyleDef),
		listBullets:   make(map[string]map[int]odpListLvl),
		masters:       make(map[string]*odpMasterPage),
		docAssets:     make(map[string]struct{}),
		assetOrder:    &assetOrder,
		defaultColors: []string{"#4472C4", "#ED7D31", "#A5A5A5", "#FFC000", "#5B9BD5", "#70AD47"},
		resolvedCache: make(map[string]*odpStyleDef),
	}

	if len(metaXML) > 0 {
		parseODPMetaXML(metaXML, &deck.Metadata)
	}
	if len(stylesXML) > 0 {
		parseODPStylesAndMasters(stylesXML, ctx)
	}
	if len(contentXML) > 0 {
		// Automatic styles in content.xml extend styles.xml
		parseODPAutomaticStyles(contentXML, ctx)
	}

	// Resolve slide dimensions from first non-handout master-page's page-layout!
	dimResolved := false
	for _, mName := range ctx.masterOrder {
		if m := ctx.masters[mName]; m != nil && m.PageLayoutName != "" {
			if dims, ok := ctx.pageLayouts[m.PageLayoutName]; ok && dims[0] > 0 && dims[1] > 0 {
				deck.SlideWidthPt, deck.SlideHeightPt = dims[0], dims[1]
				dimResolved = true
				break
			}
		}
	}
	if !dimResolved {
		// Fallback to widest landscape page-layout
		bestW := 0.0
		for _, dims := range ctx.pageLayouts {
			if dims[0] > bestW && dims[1] > 0 {
				bestW = dims[0]
				deck.SlideWidthPt, deck.SlideHeightPt = dims[0], dims[1]
			}
		}
	}

	// Parse <office:presentation> slides
	if len(contentXML) > 0 {
		parseODPPresentationBody(contentXML, ctx, deck)
	}

	if !skipAssets {
		// Register encountered + archive raster/media assets cleanly (ignoring non-web .svm files)
		seen := make(map[string]struct{})
		addODPAsset := func(ap string) {
			norm := strings.TrimLeft(path.Clean(strings.ReplaceAll(strings.TrimPrefix(ap, "./"), "\\", "/")), "/")
			if norm == "" || ClassifyMediaExt(norm) == "" {
				return
			}
			if _, dup := seen[norm]; dup {
				return
			}
			seen[norm] = struct{}{}
			if b, ok := readZipEntry(ctx.files, norm); ok {
				deck.AddAsset(EmbeddedAsset{Path: norm, MediaType: MediaTypeForExt(norm), Data: b})
			}
		}
		for _, ap := range assetOrder {
			addODPAsset(ap)
		}
		if ctx.files != nil {
			var extras []string
			for k := range ctx.files {
				low := strings.ToLower(k)
				if (strings.HasPrefix(low, "pictures/") || strings.HasPrefix(low, "media/") || low == "thumbnails/thumbnail.png") && ClassifyMediaExt(low) != "" {
					if _, dup := seen[k]; !dup {
						extras = append(extras, k)
					}
				}
			}
			sort.Strings(extras)
			for _, k := range extras {
				addODPAsset(k)
			}
		}

		for _, a := range ctx.inlineAssets {
			if a.Path != "" && len(a.Data) > 0 {
				deck.AddAsset(a)
				seen[a.Path] = struct{}{}
			}
		}
	}

	return deck, nil
}

func (ctx *odpContext) recordAsset(href string) string {
	norm := strings.TrimLeft(path.Clean(strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(href), "./"), "\\", "/")), "/")
	if norm == "" || ClassifyMediaExt(norm) == "" {
		return ""
	}
	if ctx.assetOrder != nil {
		*ctx.assetOrder = append(*ctx.assetOrder, norm)
	}
	return norm
}

func parseODPMetaXML(data []byte, meta *Metadata) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var cur string
	inMeta := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "body" {
				return
			}
			if t.Name.Local == "meta" {
				inMeta = true
				continue
			}
			if inMeta {
				cur = t.Name.Local
			}
		case xml.EndElement:
			if t.Name.Local == "meta" {
				return
			}
			cur = ""
		case xml.CharData:
			if !inMeta || cur == "" {
				continue
			}
			s := strings.TrimSpace(string(t))
			if s == "" {
				continue
			}
			switch cur {
			case "title":
				meta.Title += s
			case "creator", "initial-creator":
				meta.Author += s
			case "subject":
				meta.Subject += s
			case "description":
				meta.Description += s
			case "keyword":
				if meta.Keywords != "" {
					meta.Keywords += ", "
				}
				meta.Keywords += s
			}
		}
	}
}

func parseODFAngleToDrawingMLDeg(raw string, version string) float64 {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 90
	}
	var odfDeg float64
	switch {
	case strings.HasSuffix(s, "deg"):
		v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "deg")), 64)
		odfDeg = v
	case strings.HasSuffix(s, "grad"):
		v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "grad")), 64)
		odfDeg = v * 0.9
	case strings.HasSuffix(s, "rad"):
		v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "rad")), 64)
		odfDeg = v * 180.0 / math.Pi
	default:
		// ODF 1.3 treats unitless numbers as degrees; pre-1.3 (or omitted) uses integer tenths of a degree.
		v, _ := strconv.ParseFloat(s, 64)
		if version >= "1.3" {
			odfDeg = v
		} else {
			odfDeg = v / 10.0
		}
	}
	// ODF 0deg points downward/vertical (DrawingML 90deg) and +angle rotates CCW -> DrawingML = 90 - odfDeg.
	dml := math.Mod(90.0-odfDeg, 360.0)
	if dml < 0 {
		dml += 360.0
	}
	return dml
}

func cleanODFBorder(s *Stroke) *Stroke {
	if s == nil || s.Color == "" || s.Color == "none" || s.WidthPt <= 0 || s.Opacity <= 0 {
		return nil
	}
	return s
}

func parseODFBorder(raw string) *Stroke {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return nil
	}
	if s == "none" || strings.HasPrefix(s, "none ") {
		return &Stroke{Color: "none", WidthPt: 0, Opacity: 0}
	}
	st := &Stroke{Color: "#000000", WidthPt: 0.75, Opacity: 1, Dash: "solid"}
	for _, tok := range strings.Fields(raw) {
		low := strings.ToLower(tok)
		if w, ok := ParseCSSLengthPt(low); ok && w >= 0 {
			st.WidthPt = w
			continue
		}
		switch low {
		case "dashed":
			st.Dash = "dash"
		case "dotted":
			st.Dash = "dot"
		case "solid", "double":
			st.Dash = "solid"
		case "none", "hidden":
			return &Stroke{Color: "none", WidthPt: 0, Opacity: 0}
		default:
			if hx := normalizeHex6(tok); hx != "" {
				st.Color = "#" + hx
			}
		}
	}
	if st.WidthPt == 0 {
		return &Stroke{Color: "none", WidthPt: 0, Opacity: 0}
	}
	return st
}

func parseODPStylesAndMasters(data []byte, ctx *odpContext) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var curPL string
	var curMaster *odpMasterPage
	var inMasterStyles, inHandout bool

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "body":
				return
			case "document", "document-styles", "document-content":
				if ver := xAttr(t.Attr, "version"); ver != "" && ctx.version == "" {
					ctx.version = ver
				}
			case "font-face":
				nm := xAttr(t.Attr, "name")
				ff := strings.Trim(xAttr(t.Attr, "font-family"), `"' `)
				if nm != "" && ff != "" {
					ctx.fontFaces[nm] = ff
				}
			case "page-layout":
				curPL = xAttr(t.Attr, "name")
			case "page-layout-properties":
				if curPL != "" {
					w, wOk := ParseCSSLengthPt(xAttr(t.Attr, "page-width"))
					h, hOk := ParseCSSLengthPt(xAttr(t.Attr, "page-height"))
					if wOk && hOk && w > 0 && h > 0 {
						ctx.pageLayouts[curPL] = [2]float64{w, h}
					}
				}
			case "gradient":
				nm := xAttr(t.Attr, "name")
				if nm != "" {
					ctx.gradients[nm] = odpGradient{
						StartColor: "#" + normalizeHex6(xAttr(t.Attr, "start-color")),
						EndColor:   "#" + normalizeHex6(xAttr(t.Attr, "end-color")),
						AngleDeg:   parseODFAngleToDrawingMLDeg(xAttr(t.Attr, "angle"), ctx.version),
						Style:      xAttr(t.Attr, "style"),
					}
				}
			case "fill-image":
				nm := xAttr(t.Attr, "name")
				href := xAttr(t.Attr, "href")
				if nm != "" && href != "" {
					if ap := ctx.recordAsset(href); ap != "" {
						ctx.fillImages[nm] = ap
					}
				}
			case "default-style":
				st := parseODPStyleElement(dec, t, ctx)
				if st.Family != "" {
					ctx.defaultStyles[st.Family] = st
				}
			case "style":
				st := parseODPStyleElement(dec, t, ctx)
				ctx.putStyle(st)
			case "list-style":
				parseODPListStyle(dec, t, ctx)
			case "master-styles":
				inMasterStyles = true
			case "handout-master":
				if inMasterStyles {
					inHandout = true
					skipXMLElement(dec)
					inHandout = false
				}
			case "master-page":
				if inMasterStyles && !inHandout {
					nm := xAttr(t.Attr, "name")
					curMaster = &odpMasterPage{
						Name:           nm,
						PageLayoutName: xAttr(t.Attr, "page-layout-name"),
						DrawStyleName:  xAttr(t.Attr, "style-name"),
					}
					if nm != "" {
						ctx.masters[nm] = curMaster
						ctx.masterOrder = append(ctx.masterOrder, nm)
					}
					curMaster.Shapes = parseODPPageChildren(dec, "master-page", ctx, true, 0)
					curMaster = nil
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "page-layout":
				curPL = ""
			case "master-styles":
				inMasterStyles = false
			}
		}
	}
}

func parseODPAutomaticStyles(data []byte, ctx *odpContext) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	inAuto := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "body":
				return
			case "document", "document-styles", "document-content":
				if ver := xAttr(t.Attr, "version"); ver != "" && ctx.version == "" {
					ctx.version = ver
				}
			case "font-face":
				nm := xAttr(t.Attr, "name")
				ff := strings.Trim(xAttr(t.Attr, "font-family"), `"' `)
				if nm != "" && ff != "" {
					ctx.fontFaces[nm] = ff
				}
			case "automatic-styles":
				inAuto = true
			case "gradient":
				nm := xAttr(t.Attr, "name")
				if nm != "" {
					ctx.gradients[nm] = odpGradient{
						StartColor: "#" + normalizeHex6(xAttr(t.Attr, "start-color")),
						EndColor:   "#" + normalizeHex6(xAttr(t.Attr, "end-color")),
						AngleDeg:   parseODFAngleToDrawingMLDeg(xAttr(t.Attr, "angle"), ctx.version),
						Style:      xAttr(t.Attr, "style"),
					}
				}
			case "fill-image":
				nm := xAttr(t.Attr, "name")
				href := xAttr(t.Attr, "href")
				if nm != "" && href != "" {
					if ap := ctx.recordAsset(href); ap != "" {
						ctx.fillImages[nm] = ap
					}
				}
			case "style":
				if inAuto {
					st := parseODPStyleElement(dec, t, ctx)
					ctx.putStyle(st)
				}
			case "list-style":
				if inAuto {
					parseODPListStyle(dec, t, ctx)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "automatic-styles" {
				inAuto = false
			}
		}
	}
}

func parseODPStyleElement(dec *xml.Decoder, start xml.StartElement, ctx *odpContext) *odpStyleDef {
	st := &odpStyleDef{
		Name:    xAttr(start.Attr, "name"),
		Parent:  xAttr(start.Attr, "parent-style-name"),
		Family:  xAttr(start.Attr, "family"),
		Opacity: 1,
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
			case "drawing-page-properties", "graphic-properties", "table-cell-properties":
				if fl := strings.ToLower(xAttr(t.Attr, "fill")); fl != "" {
					st.FillKind = fl
				}
				if fc := normalizeHex6(xAttr(t.Attr, "fill-color")); fc != "" {
					st.FillColor = "#" + fc
				}
				if bg := strings.ToLower(xAttr(t.Attr, "background-color")); bg == "transparent" {
					if st.FillKind == "" {
						st.FillKind = "none"
					}
				} else if bgh := normalizeHex6(bg); bgh != "" {
					st.FillKind = "solid"
					st.FillColor = "#" + bgh
				}
				if gn := xAttr(t.Attr, "fill-gradient-name"); gn != "" {
					st.FillGrad = gn
				}
				if fi := xAttr(t.Attr, "fill-image-name"); fi != "" {
					st.FillImg = fi
				}
				if opStr := strings.TrimSuffix(strings.TrimSpace(xAttr(t.Attr, "opacity")), "%"); opStr != "" {
					if v, err := strconv.ParseFloat(opStr, 64); err == nil {
						st.Opacity = clamp01(v / 100.0)
						st.HasOpacity = true
					}
				}
				if sk := strings.ToLower(xAttr(t.Attr, "stroke")); sk != "" {
					st.StrokeKind = sk
				}
				if sc := normalizeHex6(xAttr(t.Attr, "stroke-color")); sc != "" {
					st.StrokeColor = "#" + sc
				}
				if sw, ok := ParseCSSLengthPt(xAttr(t.Attr, "stroke-width")); ok && sw > 0 {
					st.StrokeWidth = sw
				}
				if va := strings.ToLower(xAttr(t.Attr, "textarea-vertical-align")); va != "" {
					st.VertAlign = va
				}
				if va := strings.ToLower(xAttr(t.Attr, "vertical-align")); va != "" {
					st.VertAlign = va
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "padding-left")); ok {
					st.PadL = &v
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "padding-right")); ok {
					st.PadR = &v
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "padding-top")); ok {
					st.PadT = &v
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "padding-bottom")); ok {
					st.PadB = &v
				}
				if bAll := parseODFBorder(xAttr(t.Attr, "border")); bAll != nil {
					st.BorderTop = bAll
					st.BorderRight = bAll
					st.BorderBot = bAll
					st.BorderLeft = bAll
				}
				if bt := parseODFBorder(xAttr(t.Attr, "border-top")); bt != nil {
					st.BorderTop = bt
				}
				if br := parseODFBorder(xAttr(t.Attr, "border-right")); br != nil {
					st.BorderRight = br
				}
				if bb := parseODFBorder(xAttr(t.Attr, "border-bottom")); bb != nil {
					st.BorderBot = bb
				}
				if bl := parseODFBorder(xAttr(t.Attr, "border-left")); bl != nil {
					st.BorderLeft = bl
				}
			case "table-column-properties":
				if cw, ok := ParseCSSLengthPt(xAttr(t.Attr, "column-width")); ok && cw > 0 {
					st.ColWidthPt = &cw
				}
			case "table-row-properties":
				if rh, ok := ParseCSSLengthPt(xAttr(t.Attr, "row-height")); ok && rh > 0 {
					st.RowHeightPt = &rh
				} else if mrh, ok := ParseCSSLengthPt(xAttr(t.Attr, "min-row-height")); ok && mrh > 0 {
					st.RowHeightPt = &mrh
				}
			case "paragraph-properties":
				if ta := strings.ToLower(xAttr(t.Attr, "text-align")); ta != "" {
					switch ta {
					case "start", "left":
						st.ParaAlign = "left"
					case "center":
						st.ParaAlign = "center"
					case "end", "right":
						st.ParaAlign = "right"
					case "justify":
						st.ParaAlign = "justify"
					}
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "margin-left")); ok {
					st.MarginLeft = &v
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "text-indent")); ok {
					st.Indent = &v
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "margin-top")); ok {
					st.SpaceBef = &v
				}
				if v, ok := ParseCSSLengthPt(xAttr(t.Attr, "margin-bottom")); ok {
					st.SpaceAft = &v
				}
				if lh := strings.TrimSpace(xAttr(t.Attr, "line-height")); strings.HasSuffix(lh, "%") {
					if pct, err := strconv.ParseFloat(strings.TrimSuffix(lh, "%"), 64); err == nil && pct > 0 {
						m := pct / 100.0
						st.LineMult = &m
					}
				}
			case "text-properties":
				if fn := xAttr(t.Attr, "font-name"); fn != "" {
					if mapped, ok := ctx.fontFaces[fn]; ok {
						st.FontFamily = mapped
					} else {
						st.FontFamily = fn
					}
				} else if ff := strings.Trim(xAttr(t.Attr, "font-family"), `"' `); ff != "" {
					st.FontFamily = ff
				}
				if sz, ok := ParseCSSLengthPt(xAttr(t.Attr, "font-size")); ok && sz > 0 {
					st.FontSizePt = &sz
				}
				if fw := strings.ToLower(xAttr(t.Attr, "font-weight")); fw != "" {
					b := fw == "bold" || fw == "700" || fw == "800" || fw == "900"
					st.Bold = &b
				}
				if fs := strings.ToLower(xAttr(t.Attr, "font-style")); fs != "" {
					it := fs == "italic" || fs == "oblique"
					st.Italic = &it
				}
				if ul := strings.ToLower(xAttr(t.Attr, "text-underline-style")); ul != "" {
					u := ul != "none"
					st.Underline = &u
				}
				if lt := strings.ToLower(xAttr(t.Attr, "text-line-through-style")); lt != "" {
					s := lt != "none"
					st.Strike = &s
				}
				if col := normalizeHex6(xAttr(t.Attr, "color")); col != "" {
					st.TextColor = "#" + col
				}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return st
}

func (ctx *odpContext) resolveStyle(name string) *odpStyleDef {
	return ctx.resolveStyleFamily("", name)
}

func (ctx *odpContext) resolveStyleFamily(family, name string) *odpStyleDef {
	var cacheKey string
	if ctx.resolvedCache != nil {
		cacheKey = family + "\x00" + name
		if cached, ok := ctx.resolvedCache[cacheKey]; ok {
			return cached
		}
	}
	lookup := func(fam, nm string) (*odpStyleDef, bool) {
		if fam != "" {
			if st, ok := ctx.styles[fam+":"+nm]; ok {
				return st, true
			}
		}
		if st, ok := ctx.styles[nm]; ok {
			return st, true
		}
		return nil, false
	}

	var chain []*odpStyleDef
	visited := make(map[string]bool)
	curFam := family
	cur := name
	for i := 0; i < MaxStyleChainDepth && cur != "" && !visited[cur]; i++ {
		visited[cur] = true
		if st, ok := lookup(curFam, cur); ok {
			chain = append(chain, st)
			if st.Family != "" {
				curFam = st.Family
			}
			cur = st.Parent
		} else {
			break
		}
	}
	if curFam != "" {
		if defSt, ok := ctx.defaultStyles[curFam]; ok && defSt != nil {
			chain = append(chain, defSt)
		}
	} else if family == "" && len(chain) == 0 && name == "" {
		def := &odpStyleDef{Opacity: 1}
		if ctx.resolvedCache != nil {
			ctx.resolvedCache[cacheKey] = def
		}
		return def
	}

	out := &odpStyleDef{Opacity: 1}
	for i := len(chain) - 1; i >= 0; i-- {
		s := chain[i]
		if s.FillKind != "" {
			out.FillKind = s.FillKind
		}
		if s.FillColor != "" {
			out.FillColor = s.FillColor
		}
		if s.FillGrad != "" {
			out.FillGrad = s.FillGrad
		}
		if s.FillImg != "" {
			out.FillImg = s.FillImg
		}
		if s.HasOpacity {
			out.Opacity = s.Opacity
			out.HasOpacity = true
		}
		if s.StrokeKind != "" {
			out.StrokeKind = s.StrokeKind
		}
		if s.StrokeColor != "" {
			out.StrokeColor = s.StrokeColor
		}
		if s.StrokeWidth > 0 {
			out.StrokeWidth = s.StrokeWidth
		}
		if s.VertAlign != "" {
			out.VertAlign = s.VertAlign
		}
		if s.PadL != nil {
			out.PadL = s.PadL
		}
		if s.PadR != nil {
			out.PadR = s.PadR
		}
		if s.PadT != nil {
			out.PadT = s.PadT
		}
		if s.PadB != nil {
			out.PadB = s.PadB
		}
		if s.ColWidthPt != nil {
			out.ColWidthPt = s.ColWidthPt
		}
		if s.RowHeightPt != nil {
			out.RowHeightPt = s.RowHeightPt
		}
		if s.BorderTop != nil {
			out.BorderTop = s.BorderTop
		}
		if s.BorderRight != nil {
			out.BorderRight = s.BorderRight
		}
		if s.BorderBot != nil {
			out.BorderBot = s.BorderBot
		}
		if s.BorderLeft != nil {
			out.BorderLeft = s.BorderLeft
		}
		if s.ParaAlign != "" {
			out.ParaAlign = s.ParaAlign
		}
		if s.MarginLeft != nil {
			out.MarginLeft = s.MarginLeft
		}
		if s.Indent != nil {
			out.Indent = s.Indent
		}
		if s.SpaceBef != nil {
			out.SpaceBef = s.SpaceBef
		}
		if s.SpaceAft != nil {
			out.SpaceAft = s.SpaceAft
		}
		if s.LineMult != nil {
			out.LineMult = s.LineMult
		}
		if s.FontFamily != "" {
			out.FontFamily = s.FontFamily
		}
		if s.FontSizePt != nil {
			out.FontSizePt = s.FontSizePt
		}
		if s.Bold != nil {
			out.Bold = s.Bold
		}
		if s.Italic != nil {
			out.Italic = s.Italic
		}
		if s.Underline != nil {
			out.Underline = s.Underline
		}
		if s.Strike != nil {
			out.Strike = s.Strike
		}
		if s.TextColor != "" {
			out.TextColor = s.TextColor
		}
	}
	if ctx.resolvedCache != nil {
		ctx.resolvedCache[cacheKey] = out
	}
	return out
}

func (ctx *odpContext) buildFill(st *odpStyleDef) *Fill {
	if st == nil {
		return nil
	}
	op := st.Opacity
	if op <= 0 && !st.HasOpacity {
		op = 1
	}
	switch st.FillKind {
	case "none":
		return nil
	case "solid":
		if st.FillColor != "" {
			return &Fill{Kind: "solid", Color: st.FillColor, Opacity: op}
		}
	case "gradient":
		if g, ok := ctx.gradients[st.FillGrad]; ok {
			sc, ec := g.StartColor, g.EndColor
			if sc == "#" || sc == "" {
				sc = "#FFFFFF"
			}
			if ec == "#" || ec == "" {
				ec = "#E5E7EB"
			}
			kind := "linear"
			stops := []GradientStop{
				{Position: 0, Color: sc, Opacity: op},
				{Position: 1, Color: ec, Opacity: op},
			}
			if g.Style == "radial" || g.Style == "ellipsoid" {
				kind = "radial"
				// ODF radial gradients place start-color at outer boundary and end-color at center.
				stops = []GradientStop{
					{Position: 0, Color: ec, Opacity: op},
					{Position: 1, Color: sc, Opacity: op},
				}
			}
			return &Fill{
				Kind:     kind,
				Color:    stops[0].Color,
				Opacity:  op,
				AngleDeg: g.AngleDeg,
				Stops:    stops,
			}
		}
	case "bitmap":
		if ap := ctx.fillImages[st.FillImg]; ap != "" {
			return &Fill{Kind: "picture", AssetPath: ap, Opacity: op}
		}
	}
	return nil
}

func (ctx *odpContext) buildStroke(st *odpStyleDef) *Stroke {
	if st == nil || st.StrokeKind == "" || st.StrokeKind == "none" {
		return nil
	}
	col := st.StrokeColor
	if col == "" {
		col = "#374151"
	}
	w := st.StrokeWidth
	if w <= 0 {
		w = 1.0
	}
	dash := "solid"
	if st.StrokeKind == "dash" {
		dash = "dash"
	}
	return &Stroke{Color: col, Opacity: 1, WidthPt: w, Dash: dash}
}

func parseODPListStyle(dec *xml.Decoder, start xml.StartElement, ctx *odpContext) {
	nm := xAttr(start.Attr, "name")
	lvls := make(map[int]odpListLvl)
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "list-level-style-bullet":
				lv, _ := strconv.Atoi(xAttr(t.Attr, "level"))
				ch := xAttr(t.Attr, "bullet-char")
				if ch == "" {
					ch = "•"
				}
				lvls[max0(lv-1)] = odpListLvl{bullet: ch}
			case "list-level-style-number":
				lv, _ := strconv.Atoi(xAttr(t.Attr, "level"))
				nf := xAttr(t.Attr, "num-format")
				sv, _ := strconv.Atoi(xAttr(t.Attr, "start-value"))
				if sv <= 0 {
					sv = 1
				}
				lvls[max0(lv-1)] = odpListLvl{isNum: true, numFmt: nf, startAt: sv}
			case "list-level-style-image":
				lv, _ := strconv.Atoi(xAttr(t.Attr, "level"))
				lvls[max0(lv-1)] = odpListLvl{bullet: "•"}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if nm != "" {
		ctx.listBullets[nm] = lvls
	}
}

func max0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

func parseODPPresentationBody(data []byte, ctx *odpContext, deck *Deck) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	idx := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "page" {
			continue
		}
		if idx >= MaxSlides {
			break
		}

		sl := Slide{
			Index:      idx,
			Number:     idx + 1,
			Hidden:     strings.EqualFold(xAttr(se.Attr, "visibility"), "hidden"),
			LayoutName: xAttr(se.Attr, "presentation-page-layout-name"),
		}
		styleName := xAttr(se.Attr, "style-name")
		masterName := xAttr(se.Attr, "master-page-name")

		// Background resolution: draw:style-name -> master.DrawStyleName -> White
		if bg := ctx.buildFill(ctx.resolveStyle(styleName)); bg != nil {
			sl.Background = bg
		} else if mst := ctx.masters[masterName]; mst != nil {
			if mbg := ctx.buildFill(ctx.resolveStyle(mst.DrawStyleName)); mbg != nil {
				sl.Background = mbg
			}
		}
		if sl.Background == nil {
			sl.Background = &Fill{Kind: "solid", Color: "#FFFFFF", Opacity: 1}
		}

		if mst := ctx.masters[masterName]; mst != nil && len(mst.Shapes) > 0 {
			sl.Elements = append(sl.Elements, mst.Shapes...)
		}

		elems, notes := parseODPPageWithNotes(dec, ctx)
		sl.Elements = append(sl.Elements, elems...)
		sl.Notes = notes
		sl.Title = extractSlideTitle(sl.Elements)
		if sl.Title == "" {
			if pName := xAttr(se.Attr, "name"); pName != "" && !strings.HasPrefix(strings.ToLower(pName), "page") {
				sl.Title = pName
			}
		}

		deck.Slides = append(deck.Slides, sl)
		idx++
	}
}

func parseODPPageWithNotes(dec *xml.Decoder, ctx *odpContext) ([]Element, string) {
	var elems []Element
	var notesText string
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "notes":
				notesText = parseODPNotes(dec, ctx)
			case "frame":
				if el, ok := parseODPFrame(dec, t, ctx); ok && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
				}
			case "custom-shape":
				if el, ok := parseODPCustomShape(dec, t, ctx); ok && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
				}
			case "rect", "ellipse", "circle", "line", "connector", "path", "polygon", "polyline":
				if el, ok := parseODPBasicShape(dec, t, ctx); ok && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
				}
			case "g":
				groupEls := parseODPPageChildren(dec, "g", ctx, false, 1)
				for _, ge := range groupEls {
					if len(elems) < MaxElementsPerSlide {
						elems = append(elems, ge)
					}
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return elems, notesText
}

func parseODPPageChildren(dec *xml.Decoder, endTag string, ctx *odpContext, skipPlaceholders bool, grpDepth int) []Element {
	if grpDepth > MaxGroupDepth {
		skipXMLElement(dec)
		return nil
	}
	var elems []Element
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			isPh := xAttr(t.Attr, "placeholder") == "true" || xAttr(t.Attr, "class") != ""
			switch t.Name.Local {
			case "frame":
				el, ok := parseODPFrame(dec, t, ctx)
				if ok && (!skipPlaceholders || !isPh) && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
				}
			case "custom-shape":
				el, ok := parseODPCustomShape(dec, t, ctx)
				if ok && (!skipPlaceholders || !isPh) && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
				}
			case "rect", "ellipse", "circle", "line", "connector", "path", "polygon", "polyline":
				el, ok := parseODPBasicShape(dec, t, ctx)
				if ok && (!skipPlaceholders || !isPh) && len(elems) < MaxElementsPerSlide {
					elems = append(elems, el)
				}
			case "g":
				if grpDepth < MaxGroupDepth {
					children := parseODPPageChildren(dec, "g", ctx, skipPlaceholders, grpDepth+1)
					for _, ch := range children {
						if len(elems) < MaxElementsPerSlide {
							elems = append(elems, ch)
						}
					}
				} else {
					skipXMLElement(dec)
				}
			default:
				depth++
			}
		case xml.EndElement:
			if depth == 1 && t.Name.Local == endTag {
				return elems
			}
			depth--
		}
	}
	return elems
}

func parseODPNotes(dec *xml.Decoder, ctx *odpContext) string {
	els := parseODPPageChildren(dec, "notes", ctx, false, 0)
	var lines []string
	for _, el := range els {
		if el.Text != nil {
			if s := textBodyPlainText(el.Text); s != "" {
				lines = append(lines, s)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func parseODPBoxAttrs(attrs []xml.Attr) (x, y, w, h, rot float64) {
	x, _ = ParseCSSLengthPt(xAttr(attrs, "x"))
	y, _ = ParseCSSLengthPt(xAttr(attrs, "y"))
	w, _ = ParseCSSLengthPt(xAttr(attrs, "width"))
	h, _ = ParseCSSLengthPt(xAttr(attrs, "height"))
	if tr := xAttr(attrs, "transform"); tr != "" {
		// e.g. rotate (0.5) translate (10cm 5cm): ODF rotates around top-left (0,0) then translates.
		var hasRot, hasTrans bool
		var theta, tx, ty float64
		if idx := strings.Index(tr, "rotate"); idx >= 0 {
			sub := tr[idx:]
			if l := strings.IndexByte(sub, '('); l >= 0 {
				if r := strings.IndexByte(sub[l:], ')'); r > 0 {
					if rad, err := strconv.ParseFloat(strings.TrimSpace(sub[l+1:l+r]), 64); err == nil {
						theta = -rad
						rot = theta * 180.0 / math.Pi
						hasRot = true
					}
				}
			}
		}
		if idx := strings.Index(tr, "translate"); idx >= 0 {
			sub := tr[idx:]
			if l := strings.IndexByte(sub, '('); l >= 0 {
				if r := strings.IndexByte(sub[l:], ')'); r > 0 {
					parts := strings.Fields(sub[l+1 : l+r])
					if len(parts) >= 2 {
						tx, _ = ParseCSSLengthPt(parts[0])
						ty, _ = ParseCSSLengthPt(parts[1])
						hasTrans = true
					}
				}
			}
		}
		if hasRot && hasTrans {
			// Compensate top-left (0,0) rotation to center-origin CSS rotation box
			cx := tx + (w/2)*math.Cos(theta) - (h/2)*math.Sin(theta)
			cy := ty + (w/2)*math.Sin(theta) + (h/2)*math.Cos(theta)
			x = cx - w/2
			y = cy - h/2
		} else if hasTrans {
			x = tx
			y = ty
		}
	}
	return
}

func sniffInlineImageExt(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}):
		return "png"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "jpg"
	case bytes.HasPrefix(data, []byte("GIF8")):
		return "gif"
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "webp"
	case bytes.HasPrefix(data, []byte("BM")):
		return "bmp"
	default:
		return ""
	}
}

func readODPBinaryData(dec *xml.Decoder) []byte {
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
	raw := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, sb.String())
	if raw == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil
	}
	return b
}

func parseODPFrame(dec *xml.Decoder, start xml.StartElement, ctx *odpContext) (Element, bool) {
	x, y, w, h, rot := parseODPBoxAttrs(start.Attr)
	st := ctx.resolveStyleFamily("presentation", xAttr(start.Attr, "style-name"))
	if st.FillKind == "" && st.StrokeKind == "" && st.TextColor == "" {
		st = ctx.resolveStyle(xAttr(start.Attr, "style-name"))
	}
	textStName := xAttr(start.Attr, "text-style-name")
	phClass := xAttr(start.Attr, "class")

	el := Element{
		Name:            xAttr(start.Attr, "name"),
		Kind:            ElementShape,
		X:               x,
		Y:               y,
		Width:           w,
		Height:          h,
		RotationDeg:     rot,
		PlaceholderType: mapODPPhClass(phClass),
		Fill:            ctx.buildFill(st),
		Stroke:          ctx.buildStroke(st),
		Opacity:         1,
		PresetGeom:      "rect",
		SVGPath:         PresetGeomSVGPath("rect", w, h, nil),
		ViewBoxW:        math.Max(1, w),
		ViewBoxH:        math.Max(1, h),
	}

	var hasRasterImg, hasChart, hasTbl, hasPlugin bool
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "text-box":
				tb := parseODPTextBody(dec, "text-box", ctx, st, textStName)
				if tb != nil {
					el.Text = tb
				}
			case "table":
				tbl := parseODPTable(dec, ctx)
				if tbl != nil && len(tbl.Rows) > 0 {
					el.Kind = ElementTable
					el.Table = tbl
					hasTbl = true
				}
			case "object":
				href := xAttr(t.Attr, "href")
				if ch := parseODPEmbeddedChart(href, ctx); ch != nil {
					el.Kind = ElementChart
					el.Chart = ch
					hasChart = true
				}
				skipXMLElement(dec)
			case "image":
				href := xAttr(t.Attr, "href")
				var binData []byte
				iDepth := 1
				for iDepth > 0 {
					it, iErr := dec.Token()
					if iErr != nil {
						break
					}
					switch ie := it.(type) {
					case xml.StartElement:
						if ie.Name.Local == "binary-data" {
							binData = readODPBinaryData(dec)
						} else {
							iDepth++
						}
					case xml.EndElement:
						iDepth--
					}
				}
				if !hasChart && !hasTbl {
					if href != "" {
						if !strings.EqualFold(path.Ext(href), ".svg") {
							if ap := ctx.recordAsset(href); ap != "" {
								el.Kind = ElementPicture
								el.AssetPath = ap
								el.MediaKind = ClassifyMediaExt(ap)
								hasRasterImg = true
							}
						}
					} else if len(binData) > 0 && !hasRasterImg {
						if ext := sniffInlineImageExt(binData); ext != "" {
							ap := fmt.Sprintf("Pictures/inline-%03d.%s", len(ctx.inlineAssets)+1, ext)
							ctx.inlineAssets = append(ctx.inlineAssets, EmbeddedAsset{
								Path:      ap,
								MediaType: MediaTypeForExt(ap),
								Data:      binData,
							})
							el.Kind = ElementPicture
							el.AssetPath = ap
							el.MediaKind = ClassifyMediaExt(ap)
							hasRasterImg = true
						}
					}
				}
			case "plugin":
				href := xAttr(t.Attr, "href")
				if ap := ctx.recordAsset(href); ap != "" {
					if mk := ClassifyMediaExt(ap); mk == "audio" || mk == "video" {
						el.Kind = ElementMedia
						el.MediaKind = mk
						el.AssetPath = ap
						hasPlugin = true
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

	ok := el.Text != nil || hasRasterImg || hasChart || hasTbl || hasPlugin || el.Fill != nil || el.Stroke != nil
	return el, ok
}

func mapODPPhClass(c string) string {
	switch strings.ToLower(c) {
	case "title":
		return "title"
	case "subtitle":
		return "subTitle"
	case "outline", "notes":
		return "body"
	default:
		return ""
	}
}

func parseODPCustomShape(dec *xml.Decoder, start xml.StartElement, ctx *odpContext) (Element, bool) {
	x, y, w, h, rot := parseODPBoxAttrs(start.Attr)
	st := ctx.resolveStyle(xAttr(start.Attr, "style-name"))
	textStName := xAttr(start.Attr, "text-style-name")
	el := Element{
		Name:        xAttr(start.Attr, "name"),
		Kind:        ElementShape,
		X:           x,
		Y:           y,
		Width:       w,
		Height:      h,
		RotationDeg: rot,
		Fill:        ctx.buildFill(st),
		Stroke:      ctx.buildStroke(st),
		Opacity:     1,
		PresetGeom:  "rect",
	}

	var paras []TextParagraph
	var enhViewBox, enhPath, enhModifiers string
	var enhEqs []odpEquationDef
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "enhanced-geometry":
				if dt := xAttr(t.Attr, "type"); dt != "" {
					el.PresetGeom = mapODPGeomType(dt)
				}
				if vb := xAttr(t.Attr, "viewBox"); vb != "" {
					enhViewBox = vb
				}
				if ep := xAttr(t.Attr, "enhanced-path"); ep != "" {
					enhPath = ep
				}
				if md := xAttr(t.Attr, "modifiers"); md != "" {
					enhModifiers = md
				}
				gDepth := 1
				for gDepth > 0 {
					gt, gErr := dec.Token()
					if gErr != nil {
						break
					}
					switch ge := gt.(type) {
					case xml.StartElement:
						if ge.Name.Local == "equation" {
							nm := xAttr(ge.Attr, "name")
							fm := xAttr(ge.Attr, "formula")
							if nm != "" {
								enhEqs = append(enhEqs, odpEquationDef{name: nm, formula: fm})
							}
						}
						gDepth++
					case xml.EndElement:
						gDepth--
					}
				}
			case "p", "h":
				paras = append(paras, parseODPParagraph(dec, t, ctx, st, textStName, "", 0))
			case "list":
				listName := xAttr(t.Attr, "style-name")
				paras = append(paras, parseODPList(dec, ctx, st, textStName, listName, 0)...)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	if len(paras) > 0 {
		el.Text = buildODPTextBody(paras, st)
	}
	if customSVG := evalODPEnhancedGeometry(enhViewBox, enhPath, enhModifiers, enhEqs, w, h); customSVG != "" {
		el.SVGPath = customSVG
	} else {
		el.SVGPath = PresetGeomSVGPath(el.PresetGeom, w, h, nil)
	}
	el.ViewBoxW, el.ViewBoxH = math.Max(1, w), math.Max(1, h)
	return el, (w > 0 || h > 0) && (el.Text != nil || el.Fill != nil || el.Stroke != nil)
}

func parseODPBasicShape(dec *xml.Decoder, start xml.StartElement, ctx *odpContext) (Element, bool) {
	x, y, w, h, rot := parseODPBoxAttrs(start.Attr)
	var flipH, flipV bool
	if start.Name.Local == "line" || start.Name.Local == "connector" {
		x1s, y1s, x2s, y2s := xAttr(start.Attr, "x1"), xAttr(start.Attr, "y1"), xAttr(start.Attr, "x2"), xAttr(start.Attr, "y2")
		if x1s != "" || x2s != "" || y1s != "" || y2s != "" {
			x1, _ := ParseCSSLengthPt(x1s)
			y1, _ := ParseCSSLengthPt(y1s)
			x2, _ := ParseCSSLengthPt(x2s)
			y2, _ := ParseCSSLengthPt(y2s)
			x, y = math.Min(x1, x2), math.Min(y1, y2)
			w, h = math.Max(1, math.Abs(x2-x1)), math.Max(1, math.Abs(y2-y1))
			flipH = x2 < x1
			flipV = y2 < y1
		}
	}
	st := ctx.resolveStyle(xAttr(start.Attr, "style-name"))
	textStName := xAttr(start.Attr, "text-style-name")

	prst := "rect"
	kind := ElementShape
	switch start.Name.Local {
	case "ellipse", "circle":
		prst = "ellipse"
	case "line", "connector":
		prst = "straightConnector1"
		kind = ElementConnector
	}

	var paras []TextParagraph
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p", "h":
				paras = append(paras, parseODPParagraph(dec, t, ctx, st, textStName, "", 0))
			case "list":
				paras = append(paras, parseODPList(dec, ctx, st, textStName, xAttr(t.Attr, "style-name"), 0)...)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}

	el := Element{
		Name:        xAttr(start.Attr, "name"),
		Kind:        kind,
		X:           x,
		Y:           y,
		Width:       w,
		Height:      h,
		RotationDeg: rot,
		FlipH:       flipH,
		FlipV:       flipV,
		Fill:        ctx.buildFill(st),
		Stroke:      ctx.buildStroke(st),
		Opacity:     1,
		PresetGeom:  prst,
		SVGPath:     PresetGeomSVGPath(prst, w, h, nil),
		ViewBoxW:    math.Max(1, w),
		ViewBoxH:    math.Max(1, h),
	}
	if kind == ElementConnector && el.Stroke == nil && st.StrokeKind != "none" {
		el.Stroke = &Stroke{Color: "#000000", WidthPt: 1, Opacity: 1, Dash: "solid"}
	}
	if len(paras) > 0 {
		el.Text = buildODPTextBody(paras, st)
	}
	return el, (w > 0 || h > 0) && (el.Text != nil || el.Fill != nil || el.Stroke != nil)
}

func mapODPGeomType(dt string) string {
	s := strings.TrimPrefix(strings.ToLower(dt), "ooxml-")
	switch s {
	case "rectangle":
		return "rect"
	case "round-rectangle", "roundrect":
		return "roundRect"
	case "ellipse":
		return "ellipse"
	case "diamond":
		return "diamond"
	case "isosceles-triangle", "triangle":
		return "triangle"
	case "right-triangle", "rttriangle":
		return "rtTriangle"
	case "right-arrow", "rightarrow":
		return "rightArrow"
	case "left-arrow", "leftarrow":
		return "leftArrow"
	case "up-arrow", "uparrow":
		return "upArrow"
	case "down-arrow", "downarrow":
		return "downArrow"
	case "hexagon":
		return "hexagon"
	case "pentagon":
		return "pentagon"
	case "octagon":
		return "octagon"
	case "star5", "star":
		return "star5"
	case "cloud":
		return "cloud"
	case "heart":
		return "heart"
	default:
		return "rect"
	}
}

func buildODPTextBody(paras []TextParagraph, st *odpStyleDef) *TextBody {
	va := "top"
	if st != nil && st.VertAlign != "" {
		switch st.VertAlign {
		case "middle", "center":
			va = "middle"
		case "bottom":
			va = "bottom"
		}
	}
	tb := &TextBody{
		Paragraphs:   paras,
		VertAlign:    va,
		Wrap:         true,
		FontScale:    1,
		MarginLeftPt: 4, MarginRightPt: 4, MarginTopPt: 2, MarginBottomPt: 2,
	}
	if st != nil {
		if st.PadL != nil {
			tb.MarginLeftPt = *st.PadL
		}
		if st.PadR != nil {
			tb.MarginRightPt = *st.PadR
		}
		if st.PadT != nil {
			tb.MarginTopPt = *st.PadT
		}
		if st.PadB != nil {
			tb.MarginBottomPt = *st.PadB
		}
	}
	return tb
}

func parseODPTextBody(dec *xml.Decoder, endTag string, ctx *odpContext, boxSt *odpStyleDef, textStName string) *TextBody {
	var paras []TextParagraph
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p", "h":
				paras = append(paras, parseODPParagraph(dec, t, ctx, boxSt, textStName, "", 0))
			case "list":
				paras = append(paras, parseODPList(dec, ctx, boxSt, textStName, xAttr(t.Attr, "style-name"), 0)...)
			default:
				depth++
			}
		case xml.EndElement:
			if depth == 1 && t.Name.Local == endTag {
				if len(paras) == 0 {
					return nil
				}
				return buildODPTextBody(paras, boxSt)
			}
			depth--
		}
	}
	return nil
}

func parseODPList(dec *xml.Decoder, ctx *odpContext, boxSt *odpStyleDef, textStName, listName string, level int) []TextParagraph {
	var paras []TextParagraph
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p", "h":
				paras = append(paras, parseODPParagraph(dec, t, ctx, boxSt, textStName, listName, level))
			case "list":
				subName := xAttr(t.Attr, "style-name")
				if subName == "" {
					subName = listName
				}
				paras = append(paras, parseODPList(dec, ctx, boxSt, textStName, subName, level+1)...)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return paras
}

func parseODPParagraph(dec *xml.Decoder, start xml.StartElement, ctx *odpContext, boxSt *odpStyleDef, textStName, listName string, listLevel int) TextParagraph {
	pStName := xAttr(start.Attr, "style-name")
	if pStName == "" {
		pStName = textStName
	}
	pSt := ctx.resolveStyle(pStName)

	p := TextParagraph{
		Align: pSt.ParaAlign,
		Level: listLevel,
	}
	if p.Align == "" && boxSt != nil {
		p.Align = boxSt.ParaAlign
	}
	if pSt.MarginLeft != nil {
		p.MarginLeftPt = *pSt.MarginLeft
	}
	if pSt.Indent != nil {
		p.IndentPt = *pSt.Indent
	}
	if pSt.SpaceBef != nil {
		p.SpaceBeforePt = *pSt.SpaceBef
	}
	if pSt.SpaceAft != nil {
		p.SpaceAfterPt = *pSt.SpaceAft
	}
	if pSt.LineMult != nil {
		p.LineSpacingMult = *pSt.LineMult
	}

	if listName != "" {
		if lvMap, ok := ctx.listBullets[listName]; ok {
			if lv, lok := lvMap[listLevel]; lok {
				if lv.isNum {
					p.BulletType = "auto"
					switch lv.numFmt {
					case "a":
						p.AutoNumType = "alphaLcPeriod"
					case "A":
						p.AutoNumType = "alphaUcPeriod"
					case "i":
						p.AutoNumType = "romanLcPeriod"
					case "I":
						p.AutoNumType = "romanUcPeriod"
					default:
						p.AutoNumType = "arabicPeriod"
					}
					if lv.startAt > 0 {
						p.AutoNumStart = lv.startAt
					} else {
						p.AutoNumStart = 1
					}
				} else {
					p.BulletType = "char"
					p.BulletChar = lv.bullet
				}
			}
		}
		if p.BulletType == "" {
			p.BulletType = "char"
			p.BulletChar = "•"
		}
	}

	baseFont := pSt.FontFamily
	if baseFont == "" && boxSt != nil {
		baseFont = boxSt.FontFamily
	}
	baseSz := 18.0
	if pSt.FontSizePt != nil && *pSt.FontSizePt > 0 {
		baseSz = *pSt.FontSizePt
	} else if boxSt != nil && boxSt.FontSizePt != nil && *boxSt.FontSizePt > 0 {
		baseSz = *boxSt.FontSizePt
	}
	baseColor := pSt.TextColor
	if baseColor == "" && boxSt != nil {
		baseColor = boxSt.TextColor
	}
	if baseColor == "" {
		baseColor = "#000000"
	}
	baseBold := (pSt.Bold != nil && *pSt.Bold) || (pSt.Bold == nil && boxSt != nil && boxSt.Bold != nil && *boxSt.Bold)
	baseItalic := (pSt.Italic != nil && *pSt.Italic) || (pSt.Italic == nil && boxSt != nil && boxSt.Italic != nil && *boxSt.Italic)

	type spanFrame struct {
		font   string
		sz     float64
		color  string
		bold   bool
		italic bool
		under  bool
		strike bool
		link   string
	}
	stack := []spanFrame{{font: baseFont, sz: baseSz, color: baseColor, bold: baseBold, italic: baseItalic}}

	pushRun := func(txt string) {
		if txt == "" {
			return
		}
		top := stack[len(stack)-1]
		p.Runs = append(p.Runs, TextRun{
			Text:       txt,
			FontFamily: top.font,
			FontSizePt: top.sz,
			Color:      top.color,
			Bold:       top.bold,
			Italic:     top.italic,
			Underline:  top.under,
			Strike:     top.strike,
			Hyperlink:  top.link,
		})
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "span", "a":
				top := stack[len(stack)-1]
				st := ctx.resolveStyle(xAttr(t.Attr, "style-name"))
				if st.FontFamily != "" {
					top.font = st.FontFamily
				}
				if st.FontSizePt != nil && *st.FontSizePt > 0 {
					top.sz = *st.FontSizePt
				}
				if st.TextColor != "" {
					top.color = st.TextColor
				}
				if st.Bold != nil {
					top.bold = *st.Bold
				}
				if st.Italic != nil {
					top.italic = *st.Italic
				}
				if st.Underline != nil {
					top.under = *st.Underline
				}
				if st.Strike != nil {
					top.strike = *st.Strike
				}
				if t.Name.Local == "a" {
					if safe := SafeHyperlink(xAttr(t.Attr, "href")); safe != "" {
						top.link = safe
					}
					top.under = true
				}
				stack = append(stack, top)
			case "line-break":
				p.Runs = append(p.Runs, TextRun{Break: true, Text: "\n"})
			case "tab":
				pushRun("\t")
			case "s":
				c, _ := strconv.Atoi(xAttr(t.Attr, "c"))
				if c <= 0 {
					c = 1
				} else if c > MaxODPSpaceCount {
					c = MaxODPSpaceCount
				}
				pushRun(strings.Repeat(" ", c))
			}
		case xml.CharData:
			pushRun(string(t))
		case xml.EndElement:
			switch t.Name.Local {
			case "span", "a":
				if len(stack) > 1 {
					stack = stack[:len(stack)-1]
				}
			}
			depth--
		}
	}
	return p
}

func parseODPTable(dec *xml.Decoder, ctx *odpContext) *Table {
	tbl := &Table{HeaderRow: true}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "table-column":
				rep, _ := strconv.Atoi(xAttr(t.Attr, "number-columns-repeated"))
				if rep <= 0 || rep > 64 {
					rep = 1
				}
				w := 100.0
				st := ctx.resolveStyleFamily("table-column", xAttr(t.Attr, "style-name"))
				if st.ColWidthPt != nil && *st.ColWidthPt > 0 {
					w = *st.ColWidthPt
				}
				for i := 0; i < rep; i++ {
					tbl.ColWidthsPt = append(tbl.ColWidthsPt, w)
				}
				skipXMLElement(dec)
			case "table-row":
				rep, _ := strconv.Atoi(xAttr(t.Attr, "number-rows-repeated"))
				if rep <= 0 {
					rep = 1
				}
				row := parseODPTableRow(dec, t, ctx)
				rowEmpty := true
				for _, c := range row.Cells {
					if odpTextHasContent(c.Text) || c.Fill != nil {
						rowEmpty = false
						break
					}
				}
				if rowEmpty && rep > 16 {
					rep = 1
				} else if rep > 32 {
					rep = 32
				}
				for i := 0; i < rep; i++ {
					tbl.Rows = append(tbl.Rows, row)
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return tbl
}

func odpTextHasContent(tb *TextBody) bool {
	if tb == nil {
		return false
	}
	for _, p := range tb.Paragraphs {
		for _, r := range p.Runs {
			if strings.TrimSpace(r.Text) != "" {
				return true
			}
		}
	}
	return false
}

func parseODPTableRow(dec *xml.Decoder, start xml.StartElement, ctx *odpContext) TableRow {
	var row TableRow
	rowSt := ctx.resolveStyleFamily("table-row", xAttr(start.Attr, "style-name"))
	if rowSt.RowHeightPt != nil && *rowSt.RowHeightPt > 0 {
		row.HeightPt = *rowSt.RowHeightPt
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
			case "table-cell":
				rep, _ := strconv.Atoi(xAttr(t.Attr, "number-columns-repeated"))
				if rep <= 0 {
					rep = 1
				}
				cell := TableCell{ColSpan: 1, RowSpan: 1, VertAlign: "middle"}
				if cs, ok := xAttrInt(t.Attr, "number-columns-spanned"); ok && cs > 1 {
					cell.ColSpan = int(cs)
				}
				if rs, ok := xAttrInt(t.Attr, "number-rows-spanned"); ok && rs > 1 {
					cell.RowSpan = int(rs)
				}
				st := ctx.resolveStyleFamily("table-cell", xAttr(t.Attr, "style-name"))
				cell.Fill = ctx.buildFill(st)
				cell.BorderTop = cleanODFBorder(st.BorderTop)
				cell.BorderRight = cleanODFBorder(st.BorderRight)
				cell.BorderBottom = cleanODFBorder(st.BorderBot)
				cell.BorderLeft = cleanODFBorder(st.BorderLeft)
				if st.VertAlign == "top" || st.VertAlign == "bottom" || st.VertAlign == "middle" {
					cell.VertAlign = st.VertAlign
				}
				cell.Text = parseODPTextBody(dec, "table-cell", ctx, st, "")
				cellEmpty := !odpTextHasContent(cell.Text) && cell.Fill == nil
				if cellEmpty && rep > 16 {
					rep = 1
				} else if rep > 32 {
					rep = 32
				}
				for i := 0; i < rep; i++ {
					row.Cells = append(row.Cells, cell)
				}
			case "covered-table-cell":
				rep, _ := strconv.Atoi(xAttr(t.Attr, "number-columns-repeated"))
				if rep <= 0 {
					rep = 1
				} else if rep > 32 {
					rep = 32
				}
				for i := 0; i < rep; i++ {
					row.Cells = append(row.Cells, TableCell{ColSpan: 1, RowSpan: 1, Merged: true})
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return row
}

func parseODPEmbeddedChart(href string, ctx *odpContext) *Chart {
	if ctx.files == nil || href == "" {
		return nil
	}
	objDir := strings.TrimLeft(path.Clean(strings.ReplaceAll(strings.TrimPrefix(href, "./"), "\\", "/")), "/")
	raw, ok := readZipEntry(ctx.files, objDir+"/content.xml")
	if !ok {
		return nil
	}
	ch := &Chart{ShowLegend: true}
	dec := xml.NewDecoder(bytes.NewReader(raw))

	// Read chart class and local data <table:table> matrix
	var inTable bool
	var rows [][]string
	var curRow []string
	var curCell strings.Builder
	var inP bool
	var seriesCount int

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "chart":
				cls := strings.TrimPrefix(strings.ToLower(xAttr(t.Attr, "class")), "chart:")
				switch cls {
				case "bar":
					ch.ChartType = "col"
				case "line":
					ch.ChartType = "line"
				case "circle":
					ch.ChartType = "pie"
				case "area":
					ch.ChartType = "area"
				case "scatter":
					ch.ChartType = "scatter"
				default:
					ch.ChartType = "col"
				}
			case "series":
				seriesCount++
			case "table":
				inTable = true
			case "table-row":
				if inTable {
					curRow = nil
				}
			case "table-cell":
				if inTable {
					curCell.Reset()
				}
			case "p":
				if inTable {
					inP = true
				}
			}
		case xml.CharData:
			if inP {
				curCell.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				inP = false
			case "table-cell":
				if inTable {
					curRow = append(curRow, strings.TrimSpace(curCell.String()))
				}
			case "table-row":
				if inTable && len(curRow) > 0 {
					rows = append(rows, curRow)
				}
			case "table":
				inTable = false
			}
		}
	}

	if len(rows) >= 2 && len(rows[0]) >= 2 {
		numSeries := len(rows[0]) - 1
		if seriesCount > 0 && seriesCount < numSeries {
			numSeries = seriesCount
		}
		series := make([]ChartSeries, numSeries)
		for s := 0; s < numSeries; s++ {
			series[s] = ChartSeries{
				Name:  rows[0][s+1],
				Color: ctx.defaultColors[s%len(ctx.defaultColors)],
			}
		}
		for r := 1; r < len(rows); r++ {
			row := rows[r]
			if len(row) == 0 {
				continue
			}
			ch.Categories = append(ch.Categories, row[0])
			for s := 0; s < numSeries; s++ {
				var val float64
				if s+1 < len(row) {
					val, _ = strconv.ParseFloat(row[s+1], 64)
				}
				series[s].Values = append(series[s].Values, val)
			}
		}
		ch.Series = series
	}
	if len(ch.Series) == 0 {
		return nil
	}
	return ch
}
