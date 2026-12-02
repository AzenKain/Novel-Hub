package deckdoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
)

type pptxPlaceholderTpl struct {
	Type        string
	Idx         int
	HasIdx      bool
	X           float64
	Y           float64
	Width       float64
	Height      float64
	HasXfrm     bool
	RotationDeg float64
	HasRot      bool
	FlipH       bool
	HasFlipH    bool
	FlipV       bool
	HasFlipV    bool
	PrstGeom    string
	CustGeomAst *custGeomAst
	Avs         map[string]float64
	Fill        *Fill
	Stroke      *Stroke
	Shadow      *Shadow
	FontRef     *TextLevelProps
	BodyPr      pptxBodyProps
	LstStyle    *TextListStyle
}

type pptxBodyProps struct {
	VertAlign      string
	Wrap           bool
	HasWrap        bool
	MarginLeftPt   *float64
	MarginRightPt  *float64
	MarginTopPt    *float64
	MarginBottomPt *float64
	FontScale      float64
	LnSpcReduction float64
	NormAutofit    bool
	HasAutofit     bool
}

type pptxMaster struct {
	Path         string
	ThemePath    string
	ColorMap     map[string]string
	Bg           *Fill
	BgShapes     []Element
	Placeholders []pptxPlaceholderTpl
	TitleStyle   *TextListStyle
	BodyStyle    *TextListStyle
	OtherStyle   *TextListStyle
}

type pptxLayout struct {
	Path         string
	Name         string
	MasterPath   string
	ColorMap     map[string]string
	ShowMasterSp bool
	Bg           *Fill
	BgShapes     []Element
	Placeholders []pptxPlaceholderTpl
}

func readZipFileMap(zr *zip.Reader) map[string]*zip.File {
	out := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		norm := strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		out[norm] = f
	}
	return out
}

func readZipEntry(files map[string]*zip.File, target string) ([]byte, bool) {
	norm := strings.TrimLeft(path.Clean(strings.ReplaceAll(target, "\\", "/")), "/")
	if f, ok := files[norm]; ok {
		return readZipFileBytes(f)
	}
	for k, f := range files {
		if strings.EqualFold(k, norm) {
			return readZipFileBytes(f)
		}
	}
	return nil, false
}

func readZipFileBytes(f *zip.File) ([]byte, bool) {
	if f.UncompressedSize64 > uint64(MaxAssetSize) {
		return nil, false
	}
	rc, err := f.Open()
	if err != nil {
		return nil, false
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, MaxAssetSize+1))
	if err != nil || int64(len(data)) > MaxAssetSize {
		return nil, false
	}
	return data, true
}

type pptxRel struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

func parseRelsFile(files map[string]*zip.File, partPath string) map[string]pptxRel {
	out := make(map[string]pptxRel)
	dir := path.Dir(partPath)
	base := path.Base(partPath)
	var relsPath string
	if dir == "." || dir == "" {
		relsPath = "_rels/" + base + ".rels"
	} else {
		relsPath = dir + "/_rels/" + base + ".rels"
	}
	raw, ok := readZipEntry(files, relsPath)
	if !ok {
		return out
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		id := xAttr(se.Attr, "Id")
		relType := xAttr(se.Attr, "Type")
		tgt := xAttr(se.Attr, "Target")
		mode := xAttr(se.Attr, "TargetMode")
		if id != "" {
			if !strings.EqualFold(mode, "External") && tgt != "" {
				if strings.HasPrefix(tgt, "/") {
					tgt = strings.TrimLeft(tgt, "/")
				} else if dir != "." && dir != "" {
					tgt = path.Clean(dir + "/" + tgt)
				} else {
					tgt = path.Clean(tgt)
				}
			}
			out[id] = pptxRel{
				ID:         id,
				Type:       relType,
				Target:     tgt,
				TargetMode: mode,
			}
		}
	}
	return out
}

func xAttr(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func xAttrInt(attrs []xml.Attr, local string) (int64, bool) {
	s := strings.TrimSpace(xAttr(attrs, local))
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func xAttrBool(attrs []xml.Attr, local string) (bool, bool) {
	s := strings.TrimSpace(strings.ToLower(xAttr(attrs, local)))
	switch s {
	case "1", "true", "on":
		return true, true
	case "0", "false", "off":
		return false, true
	default:
		return false, false
	}
}

func skipXMLElement(dec *xml.Decoder) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
}

func parseColorAttr100k(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "%") {
		num := strings.TrimSpace(strings.TrimSuffix(s, "%"))
		v, err := strconv.ParseFloat(num, 64)
		if err != nil {
			return 0, false
		}
		return v * 1000.0, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func resolveHSLClrAttrs(attrs []xml.Attr) string {
	hueRaw, _ := parseColorAttr100k(xAttr(attrs, "hue"))
	satRaw, _ := parseColorAttr100k(xAttr(attrs, "sat"))
	lumRaw, _ := parseColorAttr100k(xAttr(attrs, "lum"))
	h := math.Mod(hueRaw/60000.0/360.0, 1.0)
	if h < 0 {
		h += 1.0
	}
	r, g, b := hslToRGB(h, clamp01(satRaw/100000.0), clamp01(lumRaw/100000.0))
	return fmt.Sprintf("%02X%02X%02X", r, g, b)
}

// parseDrawingMLColor reads one DrawingML color element (<a:srgbClr>, <a:schemeClr>, etc.) until its EndElement.
func parseDrawingMLColor(dec *xml.Decoder, start xml.StartElement, phClr string, theme Theme, clrMap map[string]string) (string, float64) {
	var kind, val string
	switch start.Name.Local {
	case "srgbClr":
		kind = "srgbClr"
		val = xAttr(start.Attr, "val")
	case "schemeClr":
		kind = "schemeClr"
		val = xAttr(start.Attr, "val")
	case "sysClr":
		kind = "sysClr"
		val = xAttr(start.Attr, "lastClr")
		if val == "" {
			val = xAttr(start.Attr, "val")
		}
	case "prstClr":
		kind = "prstClr"
		val = xAttr(start.Attr, "val")
	case "hslClr":
		kind = "srgbClr"
		val = resolveHSLClrAttrs(start.Attr)
	case "scrgbClr":
		kind = "srgbClr"
		r, _ := parseColorAttr100k(xAttr(start.Attr, "r"))
		g, _ := parseColorAttr100k(xAttr(start.Attr, "g"))
		b, _ := parseColorAttr100k(xAttr(start.Attr, "b"))
		val = fmt.Sprintf("%02X%02X%02X",
			uint8(clamp01(r/100000.0)*255),
			uint8(clamp01(g/100000.0)*255),
			uint8(clamp01(b/100000.0)*255))
	}

	var transforms []ColorTransform
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			v, ok := parseColorAttr100k(xAttr(t.Attr, "val"))
			if ok {
				transforms = append(transforms, ColorTransform{Name: t.Name.Local, Value: v})
			} else if t.Name.Local == "comp" || t.Name.Local == "inv" || t.Name.Local == "gray" || t.Name.Local == "gamma" || t.Name.Local == "invGamma" {
				transforms = append(transforms, ColorTransform{Name: t.Name.Local})
			}
		case xml.EndElement:
			depth--
		}
	}
	return ResolveThemeColor(kind, val, phClr, theme, clrMap, transforms)
}

func isColorNodeName(name string) bool {
	switch name {
	case "srgbClr", "schemeClr", "sysClr", "prstClr", "scrgbClr", "hslClr":
		return true
	default:
		return false
	}
}

// parseColorContainer reads until `endName` and returns the first resolved DrawingML color inside.
func parseColorContainer(dec *xml.Decoder, endName string, phClr string, theme Theme, clrMap map[string]string) (string, float64) {
	var col string
	var alpha float64 = 1
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if isColorNodeName(t.Name.Local) && col == "" {
				col, alpha = parseDrawingMLColor(dec, t, phClr, theme, clrMap)
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return col, alpha
}

func parseFillElement(dec *xml.Decoder, start xml.StartElement, phClr string, theme Theme, clrMap map[string]string, rels map[string]pptxRel, docAssets map[string]struct{}) *Fill {
	switch start.Name.Local {
	case "noFill":
		skipXMLElement(dec)
		return &Fill{Kind: "none"}
	case "solidFill":
		col, op := parseColorContainer(dec, "solidFill", phClr, theme, clrMap)
		if col == "" {
			return &Fill{Kind: "none"}
		}
		return &Fill{Kind: "solid", Color: col, Opacity: op}
	case "gradFill":
		fill := &Fill{Kind: "linear", Opacity: 1}
		depth := 1
		for depth > 0 {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "gs":
					posRaw, _ := xAttrInt(t.Attr, "pos")
					c, op := parseColorContainer(dec, "gs", phClr, theme, clrMap)
					if c != "" {
						fill.Stops = append(fill.Stops, GradientStop{
							Position: clamp01(float64(posRaw) / 100000.0),
							Color:    c,
							Opacity:  op,
						})
					}
				case "lin":
					if ang, ok := xAttrInt(t.Attr, "ang"); ok {
						fill.AngleDeg = angle60kToDeg(ang)
					}
					skipXMLElement(dec)
				case "path":
					if xAttr(t.Attr, "path") != "" {
						fill.Kind = "radial"
					}
					skipXMLElement(dec)
				default:
					depth++
				}
			case xml.EndElement:
				depth--
			}
		}
		if len(fill.Stops) > 0 {
			fill.Color = fill.Stops[0].Color
		}
		return fill
	case "blipFill":
		fill := &Fill{Kind: "picture", Opacity: 1}
		depth := 1
		for depth > 0 {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "blip":
					rid := xAttr(t.Attr, "embed")
					if rid == "" {
						rid = xAttr(t.Attr, "link")
					}
					if rel, ok := rels[rid]; ok && !strings.EqualFold(rel.TargetMode, "External") && !strings.EqualFold(path.Ext(rel.Target), ".svg") {
						fill.AssetPath = rel.Target
						if docAssets != nil {
							docAssets[rel.Target] = struct{}{}
						}
					}
					skipXMLElement(dec)
				case "tile":
					fill.Tile = true
					skipXMLElement(dec)
				default:
					depth++
				}
			case xml.EndElement:
				depth--
			}
		}
		if fill.AssetPath == "" {
			return nil
		}
		return fill
	case "pattFill":
		prst := xAttr(start.Attr, "prst")
		var fg, bg string
		var op float64 = 1
		depth := 1
		for depth > 0 {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "fgClr":
					fg, op = parseColorContainer(dec, "fgClr", phClr, theme, clrMap)
				case "bgClr":
					bg, _ = parseColorContainer(dec, "bgClr", phClr, theme, clrMap)
				default:
					depth++
				}
			case xml.EndElement:
				depth--
			}
		}
		primary := fg
		if primary == "" {
			primary = bg
		}
		if primary != "" || prst != "" {
			return &Fill{
				Kind:           "solid",
				Color:          primary,
				PatternPreset:  prst,
				PatternBgColor: bg,
				Opacity:        op,
			}
		}
		return nil
	default:
		skipXMLElement(dec)
		return nil
	}
}

func parseLineElement(dec *xml.Decoder, start xml.StartElement, phClr string, theme Theme, clrMap map[string]string) *Stroke {
	return parseLineElementOpt(dec, start, phClr, theme, clrMap, false)
}

func parseTableBorderLine(dec *xml.Decoder, start xml.StartElement, phClr string, theme Theme, clrMap map[string]string) *Stroke {
	return parseLineElementOpt(dec, start, phClr, theme, clrMap, true)
}

func mergeStroke(base, over *Stroke) *Stroke {
	if over == nil {
		if base == nil {
			return nil
		}
		cp := *base
		return &cp
	}
	if over.Color == "none" {
		cp := *over
		return &cp
	}
	if base == nil || base.Color == "none" {
		cp := *over
		return &cp
	}
	out := *base
	if over.Color != "" {
		out.Color = over.Color
		out.Opacity = over.Opacity
	}
	if over.WidthPt > 0 {
		out.WidthPt = over.WidthPt
	}
	if over.Dash != "" {
		out.Dash = over.Dash
	}
	if over.HeadArrow != "" {
		out.HeadArrow = over.HeadArrow
	}
	if over.TailArrow != "" {
		out.TailArrow = over.TailArrow
	}
	return &out
}

func parseLineElementOpt(dec *xml.Decoder, start xml.StartElement, phClr string, theme Theme, clrMap map[string]string, preserveNoFill bool) *Stroke {
	st := &Stroke{Opacity: 1}
	hasW := false
	if w, ok := xAttrInt(start.Attr, "w"); ok && w > 0 {
		st.WidthPt = emuToPt(w)
		hasW = true
	}
	var noFill bool
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "noFill":
				noFill = true
				skipXMLElement(dec)
			case "solidFill":
				c, op := parseColorContainer(dec, "solidFill", phClr, theme, clrMap)
				if c != "" {
					st.Color = c
					st.Opacity = op
				}
			case "gradFill":
				fill := parseFillElement(dec, t, phClr, theme, clrMap, nil, nil)
				if fill != nil && fill.Color != "" {
					st.Color = fill.Color
					st.Opacity = fill.Opacity
				}
			case "prstDash":
				if v := xAttr(t.Attr, "val"); v != "" {
					st.Dash = v
				}
				skipXMLElement(dec)
			case "headEnd":
				if tp := xAttr(t.Attr, "type"); tp != "" && tp != "none" {
					st.HeadArrow = tp
				}
				skipXMLElement(dec)
			case "tailEnd":
				if tp := xAttr(t.Attr, "type"); tp != "" && tp != "none" {
					st.TailArrow = tp
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	if noFill {
		if preserveNoFill {
			return &Stroke{Color: "none", WidthPt: 0, Opacity: 0}
		}
		return nil
	}
	hasPartial := hasW || st.Dash != "" || st.HeadArrow != "" || st.TailArrow != ""
	if st.Color == "" {
		if phClr != "" {
			st.Color = phClr
		} else if !hasPartial {
			return nil
		} else if !preserveNoFill {
			st.Color = "#000000"
		}
	}
	if st.Dash == "" && !preserveNoFill {
		st.Dash = "solid"
	}
	if st.WidthPt <= 0 && (!preserveNoFill || st.Color != "") {
		st.WidthPt = 1.0
	}
	return st
}

func parseEffectLstShadow(dec *xml.Decoder, theme Theme, clrMap map[string]string) *Shadow {
	var sh *Shadow
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "outerShdw" {
				blur, _ := xAttrInt(t.Attr, "blurRad")
				dist, _ := xAttrInt(t.Attr, "dist")
				dir, _ := xAttrInt(t.Attr, "dir")
				col, op := parseColorContainer(dec, "outerShdw", "", theme, clrMap)
				if col != "" {
					rad := angle60kToDeg(dir) * math.Pi / 180.0
					dPt := emuToPt(dist)
					sh = &Shadow{
						Color:     col,
						Opacity:   op,
						BlurPt:    emuToPt(blur),
						OffsetXPt: dPt * math.Cos(rad),
						OffsetYPt: dPt * math.Sin(rad),
					}
				}
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return sh
}

func parsePPTXThemeXML(data []byte) Theme {
	th := Theme{
		Colors:   defaultThemeColors(),
		ColorMap: defaultColorMap(),
	}
	if len(data) == 0 {
		return th
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []string
	var curSlot string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			switch t.Name.Local {
			case "theme":
				if nm := xAttr(t.Attr, "name"); nm != "" {
					th.Name = nm
				}
			case "dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink":
				if inXMLStack(stack, "clrScheme") {
					curSlot = t.Name.Local
				}
			case "srgbClr":
				if curSlot != "" {
					if hex := normalizeHex6(xAttr(t.Attr, "val")); hex != "" {
						th.Colors[curSlot] = "#" + hex
					}
				}
			case "sysClr":
				if curSlot != "" {
					if hex := normalizeHex6(xAttr(t.Attr, "lastClr")); hex != "" {
						th.Colors[curSlot] = "#" + hex
					} else if strings.EqualFold(xAttr(t.Attr, "val"), "windowText") {
						th.Colors[curSlot] = "#000000"
					} else if strings.EqualFold(xAttr(t.Attr, "val"), "window") {
						th.Colors[curSlot] = "#FFFFFF"
					}
				}
			case "latin":
				tf := xAttr(t.Attr, "typeface")
				if tf != "" {
					if inXMLStack(stack, "majorFont") && th.MajorFont == "" {
						th.MajorFont = tf
					} else if inXMLStack(stack, "minorFont") && th.MinorFont == "" {
						th.MinorFont = tf
					}
				}
			case "fillStyleLst":
				th.fillTemplates = parseThemeFillStyleList(dec, "fillStyleLst")
				stack = stack[:len(stack)-1]
			case "bgFillStyleLst":
				th.bgFillTemplates = parseThemeFillStyleList(dec, "bgFillStyleLst")
				stack = stack[:len(stack)-1]
			case "lnStyleLst":
				th.lineTemplates = parseThemeLineStyleList(dec)
				stack = stack[:len(stack)-1]
			case "effectStyleLst":
				th.effectTemplates = parseThemeEffectStyleList(dec, th)
				stack = stack[:len(stack)-1]
			}
		case xml.EndElement:
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				if top == curSlot {
					curSlot = ""
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	return th
}

func parseColorToken(dec *xml.Decoder, start xml.StartElement) themeColorSpec {
	var spec themeColorSpec
	switch start.Name.Local {
	case "srgbClr":
		spec.kind = "srgbClr"
		spec.val = xAttr(start.Attr, "val")
	case "schemeClr":
		spec.kind = "schemeClr"
		spec.val = xAttr(start.Attr, "val")
	case "sysClr":
		spec.kind = "sysClr"
		spec.val = xAttr(start.Attr, "lastClr")
		if spec.val == "" {
			spec.val = xAttr(start.Attr, "val")
		}
	case "prstClr":
		spec.kind = "prstClr"
		spec.val = xAttr(start.Attr, "val")
	case "hslClr":
		spec.kind = "srgbClr"
		spec.val = resolveHSLClrAttrs(start.Attr)
	case "scrgbClr":
		spec.kind = "srgbClr"
		r, _ := parseColorAttr100k(xAttr(start.Attr, "r"))
		g, _ := parseColorAttr100k(xAttr(start.Attr, "g"))
		b, _ := parseColorAttr100k(xAttr(start.Attr, "b"))
		spec.val = fmt.Sprintf("%02X%02X%02X",
			uint8(clamp01(r/100000.0)*255),
			uint8(clamp01(g/100000.0)*255),
			uint8(clamp01(b/100000.0)*255))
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
			v, ok := parseColorAttr100k(xAttr(t.Attr, "val"))
			if ok {
				spec.transforms = append(spec.transforms, ColorTransform{Name: t.Name.Local, Value: v})
			} else if t.Name.Local == "comp" || t.Name.Local == "inv" || t.Name.Local == "gray" || t.Name.Local == "gamma" || t.Name.Local == "invGamma" {
				spec.transforms = append(spec.transforms, ColorTransform{Name: t.Name.Local})
			}
		case xml.EndElement:
			depth--
		}
	}
	return spec
}

func parseColorSpecContainer(dec *xml.Decoder) *themeColorSpec {
	var spec *themeColorSpec
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if isColorNodeName(t.Name.Local) && spec == nil {
				s := parseColorToken(dec, t)
				spec = &s
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return spec
}

func parseThemeFillStyleList(dec *xml.Decoder, endTag string) []themeFillTemplate {
	var out []themeFillTemplate
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "noFill":
				skipXMLElement(dec)
				out = append(out, themeFillTemplate{kind: "none"})
			case "solidFill":
				cs := parseColorSpecContainer(dec)
				if cs == nil {
					out = append(out, themeFillTemplate{kind: "none"})
				} else {
					out = append(out, themeFillTemplate{kind: "solid", color: cs})
				}
			case "gradFill":
				tpl := themeFillTemplate{kind: "linear"}
				gDepth := 1
				for gDepth > 0 {
					gt, gErr := dec.Token()
					if gErr != nil {
						break
					}
					switch g := gt.(type) {
					case xml.StartElement:
						switch g.Name.Local {
						case "gs":
							posRaw, _ := xAttrInt(g.Attr, "pos")
							if cs := parseColorSpecContainer(dec); cs != nil {
								tpl.stops = append(tpl.stops, themeStopTemplate{
									pos:   clamp01(float64(posRaw) / 100000.0),
									color: *cs,
								})
							}
						case "lin":
							if ang, ok := xAttrInt(g.Attr, "ang"); ok {
								tpl.angleDeg = angle60kToDeg(ang)
							}
							skipXMLElement(dec)
						case "path":
							if xAttr(g.Attr, "path") != "" {
								tpl.kind = "radial"
							}
							skipXMLElement(dec)
						default:
							gDepth++
						}
					case xml.EndElement:
						gDepth--
					}
				}
				out = append(out, tpl)
			case "blipFill":
				skipXMLElement(dec)
				out = append(out, themeFillTemplate{kind: "none"})
			case "pattFill":
				var fg *themeColorSpec
				pDepth := 1
				for pDepth > 0 {
					pt, pErr := dec.Token()
					if pErr != nil {
						break
					}
					switch p := pt.(type) {
					case xml.StartElement:
						if p.Name.Local == "fgClr" {
							fg = parseColorSpecContainer(dec)
						} else {
							pDepth++
						}
					case xml.EndElement:
						pDepth--
					}
				}
				if fg != nil {
					out = append(out, themeFillTemplate{kind: "solid", color: fg})
				} else {
					out = append(out, themeFillTemplate{kind: "none"})
				}
			default:
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == endTag || depth == 1 {
				return out
			}
			depth--
		}
	}
	return out
}

func parseThemeEffectStyleList(dec *xml.Decoder, theme Theme) []*Shadow {
	var out []*Shadow
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "effectStyle":
				var sh *Shadow
				eDepth := 1
				for eDepth > 0 {
					ek, eErr := dec.Token()
					if eErr != nil {
						break
					}
					switch es := ek.(type) {
					case xml.StartElement:
						if es.Name.Local == "effectLst" {
							if s := parseEffectLstShadow(dec, theme, nil); s != nil {
								sh = s
							}
						} else {
							eDepth++
						}
					case xml.EndElement:
						eDepth--
					}
				}
				out = append(out, sh)
			default:
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "effectStyleLst" || depth == 1 {
				return out
			}
			depth--
		}
	}
	return out
}

func parseThemeLineStyleList(dec *xml.Decoder) []themeLineTemplate {
	var out []themeLineTemplate
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "ln" {
				lt := themeLineTemplate{stroke: Stroke{WidthPt: 1, Dash: "solid", Opacity: 1}}
				if w, ok := xAttrInt(t.Attr, "w"); ok && w > 0 {
					lt.stroke.WidthPt = emuToPt(w)
				}
				lDepth := 1
				for lDepth > 0 {
					lk, lErr := dec.Token()
					if lErr != nil {
						break
					}
					switch ls := lk.(type) {
					case xml.StartElement:
						switch ls.Name.Local {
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
				out = append(out, lt)
			} else {
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "lnStyleLst" || depth == 1 {
				return out
			}
			depth--
		}
	}
	return out
}

func resolveThemeFillTemplate(tpl themeFillTemplate, phClr string, phOpacity float64, theme Theme, clrMap map[string]string) Fill {
	resolveSpec := func(s themeColorSpec) (string, float64) {
		c, a := ResolveThemeColor(s.kind, s.val, phClr, theme, clrMap, s.transforms)
		return c, clamp01(a * phOpacity)
	}
	switch tpl.kind {
	case "none":
		return Fill{Kind: "none"}
	case "solid":
		if tpl.color == nil {
			if phClr != "" {
				return Fill{Kind: "solid", Color: phClr, Opacity: phOpacity}
			}
			return Fill{Kind: "none"}
		}
		c, a := resolveSpec(*tpl.color)
		if c == "" {
			return Fill{Kind: "none"}
		}
		return Fill{Kind: "solid", Color: c, Opacity: a}
	case "linear", "radial":
		f := Fill{
			Kind:     tpl.kind,
			AngleDeg: tpl.angleDeg,
			Opacity:  1,
		}
		for _, st := range tpl.stops {
			c, a := resolveSpec(st.color)
			if c != "" {
				f.Stops = append(f.Stops, GradientStop{
					Position: st.pos,
					Color:    c,
					Opacity:  a,
				})
			}
		}
		if len(f.Stops) > 0 {
			f.Color = f.Stops[0].Color
		} else {
			return Fill{Kind: "none"}
		}
		return f
	default:
		return Fill{Kind: "none"}
	}
}

func resolveThemeLineTemplate(tpl themeLineTemplate, phClr string, phOpacity float64, theme Theme, clrMap map[string]string) *Stroke {
	st := tpl.stroke
	if tpl.color != nil {
		c, a := ResolveThemeColor(tpl.color.kind, tpl.color.val, phClr, theme, clrMap, tpl.color.transforms)
		if c != "" {
			st.Color = c
			st.Opacity = clamp01(a * phOpacity)
		}
	}
	if st.Color == "" && phClr != "" {
		st.Color = phClr
		st.Opacity = phOpacity
	}
	if st.Color == "" {
		return nil
	}
	if st.WidthPt <= 0 {
		st.WidthPt = 1.0
	}
	return &st
}

func inXMLStack(stack []string, name string) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == name {
			return true
		}
	}
	return false
}

// parseTextLevelProps reads <a:pPr>, <a:defPPr>, or <a:lvlNpPr>.
func parseTextLevelProps(dec *xml.Decoder, start xml.StartElement, theme Theme, clrMap map[string]string) *TextLevelProps {
	lvl := &TextLevelProps{}
	if algn := xAttr(start.Attr, "algn"); algn != "" {
		switch algn {
		case "l":
			lvl.Align = "left"
		case "ctr":
			lvl.Align = "center"
		case "r":
			lvl.Align = "right"
		case "just", "justLow", "dist":
			lvl.Align = "justify"
		}
	}
	if ml, ok := xAttrInt(start.Attr, "marL"); ok {
		v := emuToPt(ml)
		lvl.MarginLeftPt = &v
	}
	if ind, ok := xAttrInt(start.Attr, "indent"); ok {
		v := emuToPt(ind)
		lvl.IndentPt = &v
	}

	var spcBefPct, spcAftPct, lnSpcPts float64
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "buNone":
				lvl.BulletType = "none"
				skipXMLElement(dec)
			case "buFont":
				lvl.BulletFont = xAttr(t.Attr, "typeface")
				skipXMLElement(dec)
			case "buChar":
				lvl.BulletType = "char"
				lvl.BulletChar = xAttr(t.Attr, "char")
				skipXMLElement(dec)
			case "buAutoNum":
				lvl.BulletType = "auto"
				lvl.AutoNumType = xAttr(t.Attr, "type")
				if st, ok := xAttrInt(t.Attr, "startAt"); ok && st > 0 {
					lvl.AutoNumStart = int(st)
				} else {
					lvl.AutoNumStart = 1
				}
				skipXMLElement(dec)
			case "buClr":
				c, _ := parseColorContainer(dec, "buClr", "", theme, clrMap)
				if c != "" {
					lvl.BulletColor = c
				}
			case "spcBef":
				if v, isPct := parseSpacingValue(dec, "spcBef"); v > 0 {
					if !isPct {
						lvl.SpaceBeforePt = &v
					} else {
						spcBefPct = v
					}
				}
			case "spcAft":
				if v, isPct := parseSpacingValue(dec, "spcAft"); v > 0 {
					if !isPct {
						lvl.SpaceAfterPt = &v
					} else {
						spcAftPct = v
					}
				}
			case "lnSpc":
				if v, isPct := parseSpacingValue(dec, "lnSpc"); v > 0 {
					if isPct {
						lvl.LineSpacingMult = &v
					} else {
						lnSpcPts = v
					}
				}
			case "defRPr":
				parseRunPropsIntoLevel(dec, t, lvl, theme, clrMap)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	baseFont := 18.0
	if lvl.FontSizePt != nil && *lvl.FontSizePt > 0 {
		baseFont = *lvl.FontSizePt
	}
	if spcBefPct > 0 && lvl.SpaceBeforePt == nil {
		pt := spcBefPct * baseFont * 1.2
		lvl.SpaceBeforePt = &pt
	}
	if spcAftPct > 0 && lvl.SpaceAfterPt == nil {
		pt := spcAftPct * baseFont * 1.2
		lvl.SpaceAfterPt = &pt
	}
	if lnSpcPts > 0 && lvl.LineSpacingMult == nil {
		mult := clampRange(lnSpcPts/baseFont, 0.5, 4.0)
		lvl.LineSpacingMult = &mult
	}
	if lvl.BulletType == "char" && lvl.BulletChar != "" {
		lvl.BulletChar = NormalizeDrawingMLBullet(lvl.BulletChar, lvl.BulletFont)
	}
	return lvl
}

func clampRange(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func parseSpacingValue(dec *xml.Decoder, endTag string) (float64, bool) {
	var val float64
	var isPct bool
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "spcPct":
				if v, ok := xAttrInt(t.Attr, "val"); ok {
					val = float64(v) / 100000.0
					isPct = true
				}
				skipXMLElement(dec)
			case "spcPts":
				if v, ok := xAttrInt(t.Attr, "val"); ok {
					val = float64(v) / 100.0
					isPct = false
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return val, isPct
}

func parseRunPropsIntoLevel(dec *xml.Decoder, start xml.StartElement, lvl *TextLevelProps, theme Theme, clrMap map[string]string) {
	if sz, ok := xAttrInt(start.Attr, "sz"); ok && sz > 0 {
		v := float64(sz) / 100.0
		lvl.FontSizePt = &v
	}
	if b, ok := xAttrBool(start.Attr, "b"); ok {
		lvl.Bold = &b
	}
	if it, ok := xAttrBool(start.Attr, "i"); ok {
		lvl.Italic = &it
	}
	if u := xAttr(start.Attr, "u"); u != "" {
		uv := u != "none"
		lvl.Underline = &uv
	}
	if st := xAttr(start.Attr, "strike"); st != "" {
		sv := st != "noStrike"
		lvl.Strike = &sv
	}
	if cp := xAttr(start.Attr, "cap"); cp != "" && cp != "none" {
		lvl.Caps = cp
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
				c, _ := parseColorContainer(dec, "solidFill", "", theme, clrMap)
				if c != "" {
					lvl.Color = c
				}
			case "latin":
				if tf := resolveFontAlias(xAttr(t.Attr, "typeface"), theme); tf != "" && lvl.FontFamily == "" {
					lvl.FontFamily = tf
				}
				skipXMLElement(dec)
			case "ea", "cs":
				if lvl.FontFamily == "" {
					if tf := resolveFontAlias(xAttr(t.Attr, "typeface"), theme); tf != "" {
						lvl.FontFamily = tf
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
}

func resolveFontAlias(tf string, theme Theme) string {
	tf = strings.TrimSpace(tf)
	switch tf {
	case "":
		return ""
	case "+mj-lt", "+mj-ea", "+mj-cs":
		return theme.MajorFont
	case "+mn-lt", "+mn-ea", "+mn-cs":
		return theme.MinorFont
	default:
		return tf
	}
}

func parseTextListStyle(dec *xml.Decoder, endTag string, theme Theme, clrMap map[string]string) *TextListStyle {
	ls := &TextListStyle{}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			nm := t.Name.Local
			if nm == "defPPr" {
				ls.Default = parseTextLevelProps(dec, t, theme, clrMap)
			} else if strings.HasPrefix(nm, "lvl") && strings.HasSuffix(nm, "pPr") && len(nm) == 7 {
				idx := int(nm[3] - '1')
				if idx >= 0 && idx < 9 {
					ls.Levels[idx] = parseTextLevelProps(dec, t, theme, clrMap)
				} else {
					skipXMLElement(dec)
				}
			} else {
				depth++
			}
		case xml.EndElement:
			if depth == 1 && t.Name.Local == endTag {
				return ls
			}
			depth--
		}
	}
	return ls
}

func mergeTextLevelProps(base, over *TextLevelProps) *TextLevelProps {
	if base == nil && over == nil {
		return nil
	}
	var out TextLevelProps
	if base != nil {
		out = *base
	}
	if over == nil {
		return &out
	}
	if over.Align != "" {
		out.Align = over.Align
	}
	if over.BulletFont != "" {
		out.BulletFont = over.BulletFont
		if out.BulletType == "char" && out.BulletChar != "" && over.BulletType == "" {
			out.BulletChar = NormalizeDrawingMLBullet(out.BulletChar, out.BulletFont)
		}
	}
	if over.BulletType != "" {
		out.BulletType = over.BulletType
		out.BulletChar = over.BulletChar
		out.AutoNumType = over.AutoNumType
		out.AutoNumStart = over.AutoNumStart
		if out.BulletType == "char" && out.BulletChar != "" {
			out.BulletChar = NormalizeDrawingMLBullet(out.BulletChar, out.BulletFont)
		}
	}
	if over.BulletColor != "" {
		out.BulletColor = over.BulletColor
	}
	if over.MarginLeftPt != nil {
		v := *over.MarginLeftPt
		out.MarginLeftPt = &v
	}
	if over.IndentPt != nil {
		v := *over.IndentPt
		out.IndentPt = &v
	}
	if over.SpaceBeforePt != nil {
		v := *over.SpaceBeforePt
		out.SpaceBeforePt = &v
	}
	if over.SpaceAfterPt != nil {
		v := *over.SpaceAfterPt
		out.SpaceAfterPt = &v
	}
	if over.LineSpacingMult != nil {
		v := *over.LineSpacingMult
		out.LineSpacingMult = &v
	}
	if over.FontFamily != "" {
		out.FontFamily = over.FontFamily
	}
	if over.FontSizePt != nil {
		v := *over.FontSizePt
		out.FontSizePt = &v
	}
	if over.Bold != nil {
		v := *over.Bold
		out.Bold = &v
	}
	if over.Italic != nil {
		v := *over.Italic
		out.Italic = &v
	}
	if over.Underline != nil {
		v := *over.Underline
		out.Underline = &v
	}
	if over.Strike != nil {
		v := *over.Strike
		out.Strike = &v
	}
	if over.Caps != "" {
		out.Caps = over.Caps
	}
	if over.Color != "" {
		out.Color = over.Color
	}
	return &out
}

// resolvePlaceholderStyleChain combines Master txStyles -> Master ph -> Layout ph -> Shape lstStyle for paragraph level `lvl`.
func resolveLevelCascade(lvl int, styles ...*TextListStyle) *TextLevelProps {
	var cur *TextLevelProps
	if lvl < 0 {
		lvl = 0
	}
	if lvl > 8 {
		lvl = 8
	}
	for _, st := range styles {
		if st == nil {
			continue
		}
		if st.Default != nil {
			cur = mergeTextLevelProps(cur, st.Default)
		}
		if st.Levels[lvl] != nil {
			cur = mergeTextLevelProps(cur, st.Levels[lvl])
		}
	}
	return cur
}

type custGuideDef struct {
	name string
	fmla string
}

type custCmdKind uint8

const (
	custCmdMove custCmdKind = iota
	custCmdLine
	custCmdCubic
	custCmdQuad
	custCmdArc
	custCmdClose
)

type custArg struct {
	val   float64
	sym   string
	isNum bool
}

func parseCustArg(s string) custArg {
	s = strings.TrimSpace(s)
	if s == "" {
		return custArg{isNum: true}
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return custArg{val: v, isNum: true}
	}
	return custArg{sym: s}
}

type custCmd struct {
	kind custCmdKind
	args [6]custArg
}

type custPathAst struct {
	pw, ph   float64
	hasSpace bool
	cmds     []custCmd
}

type custGeomAst struct {
	guides   []custGuideDef
	paths    []custPathAst
	needsSym bool
}

func parseCustGeomAst(dec *xml.Decoder) *custGeomAst {
	ast := &custGeomAst{}
	var curPath *custPathAst
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "gd":
				nm := xAttr(t.Attr, "name")
				fmla := xAttr(t.Attr, "fmla")
				if nm != "" && fmla != "" {
					ast.guides = append(ast.guides, custGuideDef{name: nm, fmla: fmla})
				}
				depth++
			case "path":
				p := custPathAst{}
				if vw, ok := xAttrInt(t.Attr, "w"); ok && vw > 0 {
					p.pw = float64(vw)
					p.hasSpace = true
				}
				if vh, ok := xAttrInt(t.Attr, "h"); ok && vh > 0 {
					p.ph = float64(vh)
					p.hasSpace = true
				}
				ast.paths = append(ast.paths, p)
				curPath = &ast.paths[len(ast.paths)-1]
				depth++
			case "moveTo", "lnTo":
				kind := custCmdMove
				if t.Name.Local == "lnTo" {
					kind = custCmdLine
				}
				pDepth := 1
				var cmd custCmd
				cmd.kind = kind
				hasPt := false
				for pDepth > 0 {
					ptTok, pErr := dec.Token()
					if pErr != nil {
						break
					}
					switch pt := ptTok.(type) {
					case xml.StartElement:
						if pt.Name.Local == "pt" && !hasPt {
							cmd.args[0] = parseCustArg(xAttr(pt.Attr, "x"))
							cmd.args[1] = parseCustArg(xAttr(pt.Attr, "y"))
							if !cmd.args[0].isNum || !cmd.args[1].isNum {
								ast.needsSym = true
							}
							hasPt = true
						}
						pDepth++
					case xml.EndElement:
						pDepth--
					}
				}
				if hasPt && curPath != nil {
					curPath.cmds = append(curPath.cmds, cmd)
				}
			case "cubicBezTo", "quadBezTo":
				isCubic := t.Name.Local == "cubicBezTo"
				wantPts := 2
				kind := custCmdQuad
				if isCubic {
					wantPts = 3
					kind = custCmdCubic
				}
				var cmd custCmd
				cmd.kind = kind
				ptCount := 0
				pDepth := 1
				for pDepth > 0 {
					ptTok, pErr := dec.Token()
					if pErr != nil {
						break
					}
					switch pt := ptTok.(type) {
					case xml.StartElement:
						if pt.Name.Local == "pt" && ptCount < 3 {
							ax := parseCustArg(xAttr(pt.Attr, "x"))
							ay := parseCustArg(xAttr(pt.Attr, "y"))
							if !ax.isNum || !ay.isNum {
								ast.needsSym = true
							}
							cmd.args[ptCount*2] = ax
							cmd.args[ptCount*2+1] = ay
							ptCount++
						}
						pDepth++
					case xml.EndElement:
						pDepth--
					}
				}
				if ptCount == wantPts && curPath != nil {
					curPath.cmds = append(curPath.cmds, cmd)
				}
			case "arcTo":
				var cmd custCmd
				cmd.kind = custCmdArc
				cmd.args[0] = parseCustArg(xAttr(t.Attr, "wR"))
				cmd.args[1] = parseCustArg(xAttr(t.Attr, "hR"))
				cmd.args[2] = parseCustArg(xAttr(t.Attr, "stAng"))
				cmd.args[3] = parseCustArg(xAttr(t.Attr, "swAng"))
				for i := 0; i < 4; i++ {
					if !cmd.args[i].isNum {
						ast.needsSym = true
					}
				}
				if curPath != nil {
					curPath.cmds = append(curPath.cmds, cmd)
				}
				skipXMLElement(dec)
			case "close":
				if curPath != nil {
					curPath.cmds = append(curPath.cmds, custCmd{kind: custCmdClose})
				}
				skipXMLElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "path" {
				curPath = nil
			}
			depth--
		}
	}
	return ast
}

func appendSVGCoord(buf []byte, prefix string, vals ...float64) []byte {
	buf = append(buf, prefix...)
	for _, v := range vals {
		buf = append(buf, ' ')
		buf = strconv.AppendFloat(buf, v, 'f', 2, 64)
	}
	return append(buf, ' ')
}

func evalCustGeomAst(ast *custGeomAst, w, h float64) string {
	if ast == nil || len(ast.paths) == 0 {
		return ""
	}
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = 1
	}
	emuW := w * emuPerPoint
	emuH := h * emuPerPoint

	type spaceKey struct {
		w, h float64
	}
	var spaceCache map[spaceKey]map[string]float64
	var getSpaceGuides func(gw, gh float64) map[string]float64

	if ast.needsSym {
		guideDefs := ast.guides
		buildGuides := func(gw, gh float64) map[string]float64 {
			ss := math.Min(gw, gh)
			ls := math.Max(gw, gh)
			guides := map[string]float64{
				"w": gw, "h": gh,
				"wd2": gw / 2, "hd2": gh / 2,
				"wd3": gw / 3, "hd3": gh / 3,
				"wd4": gw / 4, "hd4": gh / 4,
				"wd5": gw / 5, "hd5": gh / 5,
				"wd6": gw / 6, "hd6": gh / 6,
				"wd8": gw / 8, "hd8": gh / 8,
				"wd10": gw / 10, "hd10": gh / 10,
				"wd12": gw / 12, "hd12": gh / 12,
				"l": 0, "t": 0, "r": gw, "b": gh,
				"hc": gw / 2, "vc": gh / 2,
				"ss": ss, "ls": ls,
				"wd32": gw / 32, "hd32": gh / 32,
				"ssd2": ss / 2, "ssd4": ss / 4, "ssd6": ss / 6, "ssd8": ss / 8, "ssd16": ss / 16, "ssd32": ss / 32,
				"cd": 21600000, "cd2": 10800000, "cd4": 5400000, "cd8": 2700000, "3cd4": 16200000, "3cd8": 8100000, "5cd8": 13500000, "7cd8": 18900000,
			}
			resolveLocal := func(s string) float64 {
				s = strings.TrimSpace(s)
				if s == "" {
					return 0
				}
				if v, err := strconv.ParseFloat(s, 64); err == nil {
					return v
				}
				if v, ok := guides[s]; ok {
					return v
				}
				return 0
			}
			evalFmla := func(fmla string) float64 {
				parts := strings.Fields(fmla)
				if len(parts) == 0 {
					return 0
				}
				arg := func(i int) float64 {
					if i < len(parts) {
						return resolveLocal(parts[i])
					}
					return 0
				}
				switch parts[0] {
				case "val":
					return arg(1)
				case "*/":
					den := arg(3)
					if den == 0 {
						return 0
					}
					return arg(1) * arg(2) / den
				case "+-":
					return arg(1) + arg(2) - arg(3)
				case "+/":
					den := arg(3)
					if den == 0 {
						return 0
					}
					return (arg(1) + arg(2)) / den
				case "?:":
					if arg(1) > 0 {
						return arg(2)
					}
					return arg(3)
				case "min":
					return math.Min(arg(1), arg(2))
				case "max":
					return math.Max(arg(1), arg(2))
				case "abs":
					return math.Abs(arg(1))
				case "sqrt":
					return math.Sqrt(math.Max(0, arg(1)))
				case "mod":
					x, y, z := arg(1), arg(2), arg(3)
					return math.Sqrt(x*x + y*y + z*z)
				case "at2":
					return math.Atan2(arg(2), arg(1)) * 180.0 / math.Pi * 60000.0
				case "cat2":
					return arg(1) * math.Cos(math.Atan2(arg(3), arg(2)))
				case "sat2":
					return arg(1) * math.Sin(math.Atan2(arg(3), arg(2)))
				case "sin":
					return arg(1) * math.Sin(arg(2)*math.Pi/(60000.0*180.0))
				case "cos":
					return arg(1) * math.Cos(arg(2)*math.Pi/(60000.0*180.0))
				case "tan":
					return arg(1) * math.Tan(arg(2)*math.Pi/(60000.0*180.0))
				case "pin":
					x, y, z := arg(1), arg(2), arg(3)
					if y < x {
						return x
					}
					if y > z {
						return z
					}
					return y
				default:
					return 0
				}
			}
			for _, gd := range guideDefs {
				if len(guides) < 10_000 {
					guides[gd.name] = evalFmla(gd.fmla)
				}
			}
			return guides
		}
		spaceCache = make(map[spaceKey]map[string]float64)
		getSpaceGuides = func(gw, gh float64) map[string]float64 {
			k := spaceKey{w: gw, h: gh}
			if g, ok := spaceCache[k]; ok {
				return g
			}
			g := buildGuides(gw, gh)
			if len(spaceCache) < 16 {
				spaceCache[k] = g
			}
			return g
		}
	}

	estBytes := 0
	for i := range ast.paths {
		estBytes += len(ast.paths[i].cmds) * 20
	}
	buf := make([]byte, 0, estBytes)

	for i := range ast.paths {
		p := &ast.paths[i]
		if len(p.cmds) == 0 {
			continue
		}
		pw, ph := emuW, emuH
		if p.hasSpace {
			if p.pw > 0 {
				pw = p.pw
			}
			if p.ph > 0 {
				ph = p.ph
			}
		}
		var activeGuides map[string]float64
		if ast.needsSym {
			activeGuides = getSpaceGuides(pw, ph)
		}
		resolveArg := func(a custArg) float64 {
			if a.isNum {
				return a.val
			}
			if activeGuides != nil {
				return activeGuides[a.sym]
			}
			return 0
		}
		sx := w / pw
		sy := h / ph
		if pw <= 0 {
			sx = 1
		}
		if ph <= 0 {
			sy = 1
		}

		var curX, curY, subX, subY float64
		for _, cmd := range p.cmds {
			switch cmd.kind {
			case custCmdMove:
				x, y := resolveArg(cmd.args[0])*sx, resolveArg(cmd.args[1])*sy
				curX, curY = x, y
				subX, subY = x, y
				buf = appendSVGCoord(buf, "M", x, y)
			case custCmdLine:
				x, y := resolveArg(cmd.args[0])*sx, resolveArg(cmd.args[1])*sy
				curX, curY = x, y
				buf = appendSVGCoord(buf, "L", x, y)
			case custCmdCubic:
				x1, y1 := resolveArg(cmd.args[0])*sx, resolveArg(cmd.args[1])*sy
				x2, y2 := resolveArg(cmd.args[2])*sx, resolveArg(cmd.args[3])*sy
				x3, y3 := resolveArg(cmd.args[4])*sx, resolveArg(cmd.args[5])*sy
				curX, curY = x3, y3
				buf = appendSVGCoord(buf, "C", x1, y1, x2, y2, x3, y3)
			case custCmdQuad:
				x1, y1 := resolveArg(cmd.args[0])*sx, resolveArg(cmd.args[1])*sy
				x2, y2 := resolveArg(cmd.args[2])*sx, resolveArg(cmd.args[3])*sy
				curX, curY = x2, y2
				buf = appendSVGCoord(buf, "Q", x1, y1, x2, y2)
			case custCmdArc:
				wr := resolveArg(cmd.args[0])
				hr := resolveArg(cmd.args[1])
				rx := wr * sx
				ry := hr * sy
				stAng := resolveArg(cmd.args[2]) / 60000.0 * math.Pi / 180.0
				swAng := resolveArg(cmd.args[3]) / 60000.0 * math.Pi / 180.0
				if rx > 0 && ry > 0 && swAng != 0 {
					ellipParam := func(ang float64) float64 {
						return math.Atan2(wr*math.Sin(ang), hr*math.Cos(ang))
					}
					t0 := ellipParam(stAng)
					t1 := ellipParam(stAng + swAng)
					if math.Abs(swAng) >= 2*math.Pi-1e-9 {
						if swAng > 0 {
							t1 = t0 + 2*math.Pi
						} else {
							t1 = t0 - 2*math.Pi
						}
					} else {
						for swAng > 0 && t1 < t0 {
							t1 += 2 * math.Pi
						}
						for swAng < 0 && t1 > t0 {
							t1 -= 2 * math.Pi
						}
					}
					cx := curX - rx*math.Cos(t0)
					cy := curY - ry*math.Sin(t0)
					sweep := 1
					if swAng < 0 {
						sweep = 0
					}
					if math.Abs(swAng) >= 2*math.Pi-1e-9 {
						tMid := t0 + math.Pi
						if swAng < 0 {
							tMid = t0 - math.Pi
						}
						midX := cx + rx*math.Cos(tMid)
						midY := cy + ry*math.Sin(tMid)
						endX := cx + rx*math.Cos(t1)
						endY := cy + ry*math.Sin(t1)
						buf = append(buf, "A "...)
						buf = strconv.AppendFloat(buf, rx, 'f', 2, 64)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, ry, 'f', 2, 64)
						buf = append(buf, " 0 1 "...)
						buf = strconv.AppendInt(buf, int64(sweep), 10)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, midX, 'f', 2, 64)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, midY, 'f', 2, 64)
						buf = append(buf, " A "...)
						buf = strconv.AppendFloat(buf, rx, 'f', 2, 64)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, ry, 'f', 2, 64)
						buf = append(buf, " 0 1 "...)
						buf = strconv.AppendInt(buf, int64(sweep), 10)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, endX, 'f', 2, 64)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, endY, 'f', 2, 64)
						buf = append(buf, ' ')
						curX, curY = endX, endY
					} else {
						endX := cx + rx*math.Cos(t1)
						endY := cy + ry*math.Sin(t1)
						largeArc := 0
						if math.Abs(t1-t0) > math.Pi {
							largeArc = 1
						}
						buf = append(buf, "A "...)
						buf = strconv.AppendFloat(buf, rx, 'f', 2, 64)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, ry, 'f', 2, 64)
						buf = append(buf, " 0 "...)
						buf = strconv.AppendInt(buf, int64(largeArc), 10)
						buf = append(buf, ' ')
						buf = strconv.AppendInt(buf, int64(sweep), 10)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, endX, 'f', 2, 64)
						buf = append(buf, ' ')
						buf = strconv.AppendFloat(buf, endY, 'f', 2, 64)
						buf = append(buf, ' ')
						curX, curY = endX, endY
					}
				}
			case custCmdClose:
				buf = append(buf, "Z "...)
				curX, curY = subX, subY
			}
		}
	}
	return string(bytes.TrimSpace(buf))
}

func parseCustGeomSVGBytes(raw []byte, w, h float64) string {
	if len(raw) == 0 {
		return ""
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "custGeom" {
			return evalCustGeomAst(parseCustGeomAst(dec), w, h)
		}
	}
}

func parseCustGeomSVG(dec *xml.Decoder, w, h float64) string {
	return evalCustGeomAst(parseCustGeomAst(dec), w, h)
}
