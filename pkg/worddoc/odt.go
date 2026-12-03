package worddoc

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// OpenODT opens and parses an OpenDocument Text file (.odt, .ott, or Flat .fodt).
func OpenODT(filePath string) (*Document, error) {
	data, err := readFileBounded(filePath, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("open odt %s: %w", filePath, err)
	}
	return ParseODTBytes(data)
}

// ParseODTBytes parses ODT/OTT ZIP bytes or Flat ODT (.fodt) XML bytes into a Document.
func ParseODTBytes(data []byte) (*Document, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("odt data %d bytes exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	if len(data) < 4 {
		return nil, fmt.Errorf("odt data too small")
	}
	doc := NewDocument(FormatODT)
	if data[0] == 'P' && data[1] == 'K' {
		zr, err := openZipReaderBounded(data)
		if err != nil {
			return nil, fmt.Errorf("open odt zip: %w", err)
		}
		return parseODTZipPackage(newZipDocxPackage(zr))
	}

	// Flat OpenDocument XML (.fodt / .ott XML)
	noBOM := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(noBOM)
	if bytes.HasPrefix(trimmed, []byte("<")) {
		parseODTMetaXML(&doc.Metadata, noBOM)
		listIDMap := make(map[string]int)
		fontFaces := make(map[string]string)
		parseODTStylesXML(doc, noBOM, listIDMap, fontFaces)
		parseODTMasterPages(doc, noBOM, listIDMap)
		blocks, err := parseODTBodyXML(doc, noBOM, listIDMap)
		if err != nil {
			return nil, err
		}
		doc.Blocks = blocks
		return doc, nil
	}

	return nil, fmt.Errorf("unsupported odt container")
}

func parseODTZipPackage(pkg *zipDocxPackage) (*Document, error) {
	doc := NewDocument(FormatODT)
	if metaXML, ok := pkg.read("meta.xml"); ok {
		parseODTMetaXML(&doc.Metadata, metaXML)
	}
	listIDMap := make(map[string]int)
	fontFaces := make(map[string]string)
	if stylesXML, ok := pkg.read("styles.xml"); ok {
		parseODTStylesXML(doc, stylesXML, listIDMap, fontFaces)
		parseODTMasterPages(doc, stylesXML, listIDMap)
	}
	contentXML, ok := pkg.read("content.xml")
	if !ok {
		return nil, fmt.Errorf("odt archive missing content.xml")
	}
	parseODTStylesXML(doc, contentXML, listIDMap, fontFaces)

	for _, imgName := range pkg.listPrefix("Pictures/") {
		if imgData, ok := pkg.read(imgName); ok && len(imgData) > 0 && hasWebImageExt(imgName) {
			doc.AddImage(EmbeddedImage{
				Path:      imgName,
				MediaType: MediaTypeForExt(imgName),
				Data:      imgData,
			})
		}
	}

	blocks, err := parseODTBodyXMLWithPkg(doc, contentXML, listIDMap, pkg)
	if err != nil {
		return nil, err
	}
	doc.Blocks = blocks
	return doc, nil
}

func parseODTMetaXML(meta *Metadata, data []byte) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	var field string
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "body" {
				return
			}
			field = t.Name.Local
		case xml.CharData:
			val := strings.TrimSpace(string(t))
			if val == "" || field == "" {
				continue
			}
			switch field {
			case "title":
				meta.Title = appendVal(meta.Title, val)
			case "creator", "initial-creator":
				if meta.Author == "" {
					meta.Author = val
				}
			case "description":
				meta.Description = appendVal(meta.Description, val)
			case "language":
				meta.Language = val
			case "creation-date":
				meta.Created = val
			case "date":
				meta.Modified = val
			case "keyword":
				meta.Keywords = append(meta.Keywords, val)
			}
		case xml.EndElement:
			if t.Name.Local == "meta" {
				return
			}
			field = ""
		}
	}
}

func parseODTStylesXML(doc *Document, data []byte, listIDMap map[string]int, fontFaces map[string]string) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	var curStyle *Style
	var isDefaultPara bool
	var curListStyle *AbstractNum
	pctSizes := make(map[string]float64)

	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "body" {
				goto resolvePct
			}
			switch t.Name.Local {
			case "font-face":
				if fontFaces != nil {
					name := attrVal(t.Attr, "name")
					fam := strings.Trim(attrVal(t.Attr, "font-family"), `'" `)
					if name != "" && fam != "" {
						fontFaces[name] = fam
					}
				}
			case "default-style":
				fam := attrVal(t.Attr, "family")
				if fam == "paragraph" || fam == "text" {
					isDefaultPara = true
					curStyle = &Style{ID: "__default_" + fam, Type: fam, IsDefault: true}
				}
			case "style":
				fam := attrVal(t.Attr, "family")
				name := attrVal(t.Attr, "name")
				if name != "" {
					curStyle = &Style{
						ID:      name,
						Name:    attrVal(t.Attr, "display-name"),
						Type:    fam,
						BasedOn: attrVal(t.Attr, "parent-style-name"),
					}
					if curStyle.Name == "" {
						curStyle.Name = name
					}
					if olStr := attrVal(t.Attr, "default-outline-level"); olStr != "" {
						if ol, err := strconv.Atoi(olStr); err == nil && ol >= 1 && ol <= 9 {
							v := ol - 1
							curStyle.Para.OutlineLevel = &v
						}
					}
				}
			case "paragraph-properties":
				if curStyle != nil {
					parseODTParaProps(t.Attr, &curStyle.Para)
				}
			case "text-properties":
				if curStyle != nil {
					parseODTCharProps(t.Attr, &curStyle.Char, fontFaces)
					if szStr := strings.TrimSpace(attrVal(t.Attr, "font-size")); strings.HasSuffix(szStr, "%") {
						if pct, err := strconv.ParseFloat(strings.TrimSuffix(szStr, "%"), 64); err == nil && isFinitePositiveFloat(pct) {
							pctSizes[curStyle.ID] = pct / 100.0
						}
					}
				}
			case "table-cell-properties":
				if curStyle != nil {
					if bg := normalizeHexColor(attrVal(t.Attr, "background-color")); bg != "" {
						curStyle.Para.ShadingHex = bg
						curStyle.TableCellShading = bg
					}
					if va := parseTableCellVAlign(attrVal(t.Attr, "vertical-align")); va != "" {
						curStyle.TableCellVAlign = va
					}
				}
			case "table-column-properties":
				if curStyle != nil && doc != nil {
					if cw, ok := odtLenPt(attrVal(t.Attr, "column-width")); ok && cw > 0 {
						doc.StyleAliases["__odt_colw:"+strings.ToLower(curStyle.ID)] = fmt.Sprintf("%.3f", cw)
					}
				}
			case "section-properties":
				if curStyle != nil && doc != nil {
					if strings.EqualFold(attrVal(t.Attr, "display"), "none") {
						doc.StyleAliases["__odt_sec_hide:"+strings.ToLower(curStyle.ID)] = "1"
					}
				}
			case "graphic-properties":
				if curStyle != nil && doc != nil {
					if clip := parseODTClipCSS(attrVal(t.Attr, "clip")); clip != "" {
						doc.StyleAliases["__odt_clip:"+strings.ToLower(curStyle.ID)] = clip
					}
				}
			case "list-style":
				name := attrVal(t.Attr, "name")
				if name != "" && doc.Numbering != nil {
					if _, ok := listIDMap[name]; !ok {
						id := len(listIDMap) + 1
						listIDMap[name] = id
						curListStyle = &AbstractNum{ID: id, Levels: make(map[int]*NumLevel)}
					}
				}
			case "list-level-style-bullet":
				if curListStyle != nil {
					lvl, _ := strconv.Atoi(attrVal(t.Attr, "level"))
					lvlIdx := max0(lvl - 1)
					ch := attrVal(t.Attr, "bullet-char")
					if ch == "" {
						ch = "•"
					} else {
						ch = NormalizeBulletString(ch)
					}
					curListStyle.Levels[lvlIdx] = &NumLevel{
						Level:     lvlIdx,
						Start:     1,
						Format:    "bullet",
						LevelText: ch,
					}
				}
			case "list-level-style-number":
				if curListStyle != nil {
					lvl, _ := strconv.Atoi(attrVal(t.Attr, "level"))
					lvlIdx := max0(lvl - 1)
					start, _ := strconv.Atoi(attrVal(t.Attr, "start-value"))
					if start <= 0 {
						start = 1
					}
					fmtStr := odtNumFormat(attrVal(t.Attr, "num-format"))
					prefix := attrVal(t.Attr, "num-prefix")
					suffix := attrVal(t.Attr, "num-suffix")
					disp, _ := strconv.Atoi(attrVal(t.Attr, "display-levels"))
					var lvlText string
					if disp > 1 || prefix != "" || suffix != "" {
						if disp <= 0 {
							disp = 1
						}
						startLvl := lvlIdx - disp + 1
						if startLvl < 0 {
							startLvl = 0
						}
						var lb strings.Builder
						lb.WriteString(prefix)
						for i := startLvl; i <= lvlIdx; i++ {
							if i > startLvl {
								lb.WriteByte('.')
							}
							lb.WriteByte('%')
							lb.WriteString(strconv.Itoa(i + 1))
						}
						lb.WriteString(suffix)
						lvlText = lb.String()
					}
					curListStyle.Levels[lvlIdx] = &NumLevel{
						Level:     lvlIdx,
						Start:     start,
						Format:    fmtStr,
						LevelText: lvlText,
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "default-style":
				if isDefaultPara && curStyle != nil {
					doc.Defaults.Para = mergeParaProps(doc.Defaults.Para, curStyle.Para)
					doc.Defaults.Char = mergeCharProps(doc.Defaults.Char, curStyle.Char)
					if doc.Defaults.Char.FontSizePt != nil && *doc.Defaults.Char.FontSizePt > 0 {
						doc.Defaults.BodyFontSizePt = *doc.Defaults.Char.FontSizePt
					}
				}
				isDefaultPara = false
				curStyle = nil
			case "style":
				if curStyle != nil {
					doc.AddStyle(curStyle)
					if strings.EqualFold(curStyle.ID, "Standard") {
						doc.StyleAliases["normal"] = curStyle.ID
					}
					curStyle = nil
				}
			case "list-style":
				if curListStyle != nil && doc.Numbering != nil {
					doc.Numbering.Abstracts[curListStyle.ID] = curListStyle
					doc.Numbering.Nums[curListStyle.ID] = &NumInstance{
						NumID:          curListStyle.ID,
						AbstractNumID:  curListStyle.ID,
						StartOverrides: make(map[int]int),
					}
					curListStyle = nil
				}
			}
		}
	}

resolvePct:
	// Resolve percentage font sizes relative to parent or document body font size.
	for id, mult := range pctSizes {
		st := findStyle(doc, id)
		if st == nil || st.Char.FontSizePt != nil {
			continue
		}
		baseSz := EffectiveBodyFontSize(doc)
		if st.BasedOn != "" {
			_, parentChar := ResolveStyle(doc, st.BasedOn)
			if parentChar.FontSizePt != nil && *parentChar.FontSizePt > 0 {
				baseSz = *parentChar.FontSizePt
			}
		}
		sz := baseSz * mult
		st.Char.FontSizePt = &sz
	}
}

func parseODTParaProps(attrs []xml.Attr, p *ParaProps) {
	if ta := strings.ToLower(attrVal(attrs, "text-align")); ta != "" {
		switch ta {
		case "left", "start":
			p.Align = AlignLeft
		case "center":
			p.Align = AlignCenter
		case "right", "end":
			p.Align = AlignRight
		case "justify":
			p.Align = AlignJustify
		}
	}
	if v, ok := odtLenPt(attrVal(attrs, "margin-left")); ok {
		p.IndentLeftPt = &v
	}
	if v, ok := odtLenPt(attrVal(attrs, "margin-right")); ok {
		p.IndentRightPt = &v
	}
	if v, ok := odtLenPt(attrVal(attrs, "text-indent")); ok {
		p.FirstLinePt = &v
	}
	if v, ok := odtLenPt(attrVal(attrs, "margin-top")); ok {
		p.SpaceBeforePt = &v
	}
	if v, ok := odtLenPt(attrVal(attrs, "margin-bottom")); ok {
		p.SpaceAfterPt = &v
	}
	if bg := normalizeHexColor(attrVal(attrs, "background-color")); bg != "" && !strings.EqualFold(bg, "transparent") {
		p.ShadingHex = bg
	}
	if b := attrVal(attrs, "border-left"); b != "" && !strings.EqualFold(b, "none") {
		p.HasLeftBorder = true
	}
	if strings.EqualFold(attrVal(attrs, "break-before"), "page") {
		p.PageBreakBefore = TriTrue
	}
}

func parseODTCharProps(attrs []xml.Attr, c *CharProps, fontFaces map[string]string) {
	if fw := strings.ToLower(attrVal(attrs, "font-weight")); fw != "" {
		switch fw {
		case "bold", "700", "800", "900":
			c.Bold = TriTrue
		case "normal", "400":
			c.Bold = TriFalse
		}
	}
	if fs := strings.ToLower(attrVal(attrs, "font-style")); fs != "" {
		switch fs {
		case "italic", "oblique":
			c.Italic = TriTrue
		case "normal":
			c.Italic = TriFalse
		}
	}
	if us := strings.ToLower(attrVal(attrs, "text-underline-style")); us != "" {
		if us == "none" {
			c.Underline = "none"
		} else {
			c.Underline = "single"
		}
	}
	if ls := strings.ToLower(attrVal(attrs, "text-line-through-style")); ls != "" {
		if ls == "none" {
			c.Strike = TriFalse
		} else {
			c.Strike = TriTrue
		}
	}
	if fn := attrVal(attrs, "font-name"); fn != "" {
		if fontFaces != nil && fontFaces[fn] != "" {
			c.FontFamily = fontFaces[fn]
		} else {
			c.FontFamily = fn
		}
	} else if ff := attrVal(attrs, "font-family"); ff != "" {
		c.FontFamily = strings.Trim(ff, `'"`)
	}
	if sz, ok := odtLenPt(attrVal(attrs, "font-size")); ok && sz > 0 {
		c.FontSizePt = &sz
	}
	if col := normalizeHexColor(attrVal(attrs, "color")); col != "" {
		c.ColorHex = col
	}
	if bg := normalizeHexColor(attrVal(attrs, "background-color")); bg != "" && !strings.EqualFold(bg, "transparent") {
		c.HighlightHex = bg
	}
	if tp := strings.ToLower(strings.TrimSpace(attrVal(attrs, "text-position"))); tp != "" {
		if strings.HasPrefix(tp, "super") {
			c.VertAlign = "superscript"
		} else if strings.HasPrefix(tp, "sub") {
			c.VertAlign = "subscript"
		} else if flds := strings.Fields(tp); len(flds) > 0 {
			pctStr := strings.TrimSuffix(flds[0], "%")
			if v, err := strconv.ParseFloat(pctStr, 64); err == nil {
				if v > 0 {
					c.VertAlign = "superscript"
				} else if v < 0 {
					c.VertAlign = "subscript"
				}
			}
		}
	}
	if strings.EqualFold(attrVal(attrs, "text-transform"), "uppercase") {
		c.Caps = TriTrue
	}
	if strings.EqualFold(attrVal(attrs, "font-variant"), "small-caps") {
		c.SmallCaps = TriTrue
	}
	if strings.EqualFold(attrVal(attrs, "display"), "none") {
		c.Hidden = TriTrue
	}
}

type odtBodyParser struct {
	doc               *Document
	pkg               docxPackage
	dec               *xml.Decoder
	ctr               *xmlTokenCounter
	listIDMap         map[string]int
	listStack         []int // stack of list numIDs matching nesting level
	itemParaSeen      []bool
	usedNumIDs        map[int]bool
	lastListIDByStyle map[string]int
	lastListIDAny     int
	listIDByXMLID     map[string]int
	namedAnnotations  map[string]string
	nextSynthListID   int
	inTOC             bool
	xmlDepth          int
}

func (op *odtBodyParser) nextToken() (xml.Token, error) {
	if op.ctr == nil {
		op.ctr = newBoundedXMLCounter(op.dec)
	}
	return op.ctr.next()
}

func parseODTMasterPages(doc *Document, data []byte, listIDMap map[string]int) {
	if doc == nil || len(data) == 0 {
		return
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	maxID := 10000
	for _, id := range listIDMap {
		if id >= maxID {
			maxID = id + 1
		}
	}
	inMasterPage := false
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "master-page":
				inMasterPage = true
			case "header", "header-left", "header-first", "footer", "footer-left", "footer-first":
				if !inMasterPage {
					continue
				}
				if strings.EqualFold(attrVal(t.Attr, "display"), "false") {
					skipElementBounded(dec, ctr)
					continue
				}
				op := &odtBodyParser{
					doc:               doc,
					dec:               dec,
					ctr:               ctr,
					listIDMap:         listIDMap,
					usedNumIDs:        make(map[int]bool),
					lastListIDByStyle: make(map[string]int),
					listIDByXMLID:     make(map[string]int),
					namedAnnotations:  make(map[string]string),
					nextSynthListID:   maxID,
				}
				blks := op.readBlocks(t.Name.Local, 0)
				maxID = op.nextSynthListID
				if len(blks) == 0 {
					continue
				}
				isFooter := strings.HasPrefix(t.Name.Local, "footer")
				var target *[]HeaderFooterSet
				if isFooter {
					target = &doc.Footers
				} else {
					target = &doc.Headers
				}
				if len(*target) == 0 {
					*target = append(*target, HeaderFooterSet{})
				}
				hf := &(*target)[len(*target)-1]
				switch t.Name.Local {
				case "header-first", "footer-first":
					hf.First = blks
				case "header-left", "footer-left":
					hf.Even = blks
				default:
					hf.Default = blks
				}
			}
		case xml.EndElement:
			if t.Name.Local == "master-page" {
				inMasterPage = false
			}
		}
	}
}

func parseODTBodyXML(doc *Document, data []byte, listIDMap map[string]int) ([]Block, error) {
	return parseODTBodyXMLWithPkg(doc, data, listIDMap, nil)
}

func parseODTBodyXMLWithPkg(doc *Document, data []byte, listIDMap map[string]int, pkg docxPackage) ([]Block, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	maxID := 10000
	for _, id := range listIDMap {
		if id >= maxID {
			maxID = id + 1
		}
	}
	for {
		tok, err := ctr.next()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("decode odt content: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if ok && se.Name.Local == "text" {
			op := &odtBodyParser{
				doc:               doc,
				pkg:               pkg,
				dec:               dec,
				ctr:               ctr,
				listIDMap:         listIDMap,
				usedNumIDs:        make(map[int]bool),
				lastListIDByStyle: make(map[string]int),
				listIDByXMLID:     make(map[string]int),
				namedAnnotations:  make(map[string]string),
				nextSynthListID:   maxID,
			}
			return op.readBlocks("text", 0), nil
		}
	}
	return nil, nil
}

func (op *odtBodyParser) readBlocks(endLocal string, tableDepth int) []Block {
	if op.xmlDepth >= MaxXMLDepth {
		skipElementBounded(op.dec, op.ctr)
		return nil
	}
	op.xmlDepth++
	defer func() { op.xmlDepth-- }()

	var blocks []Block
	var pendingBookmarks []string
	for len(blocks) < MaxBlocks {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tracked-changes":
				skipElementBounded(op.dec, op.ctr)
			case "annotation":
				if id, _, _ := op.readODTAnnotation(t); id != "" {
					blocks = append(blocks, NewParaBlock(&Paragraph{
						Runs: []Run{{CommentStartID: id, CommentEndID: id, CommentID: id}},
					}))
				}
			case "annotation-end":
				skipElementBounded(op.dec, op.ctr)
			case "bookmark", "bookmark-start":
				if nm := attrVal(t.Attr, "name"); nm != "" {
					pendingBookmarks = append(pendingBookmarks, nm)
				}
				skipElement(op.dec)
			case "table-of-content":
				prevTOC := op.inTOC
				op.inTOC = true
				tocBlks := op.readBlocks("table-of-content", tableDepth)
				blocks = append(blocks, tocBlks...)
				op.inTOC = prevTOC
			case "section":
				disp := strings.ToLower(attrVal(t.Attr, "display"))
				stNm := strings.ToLower(attrVal(t.Attr, "style-name"))
				hidden := disp == "none" || (stNm != "" && op.doc != nil && op.doc.StyleAliases["__odt_sec_hide:"+stNm] == "1")
				if hidden {
					skipElementBounded(op.dec, op.ctr)
				} else {
					blocks = append(blocks, op.readBlocks("section", tableDepth)...)
				}
			case "list":
				numID := op.resolveListOpenNumID(t.Attr)
				op.listStack = append(op.listStack, numID)
				listBlks := op.readBlocks("list", tableDepth)
				if len(op.listStack) > 0 {
					op.listStack = op.listStack[:len(op.listStack)-1]
				}
				blocks = append(blocks, listBlks...)
			case "list-item":
				op.itemParaSeen = append(op.itemParaSeen, false)
				itemBlks := op.readBlocks("list-item", tableDepth)
				if len(op.itemParaSeen) > 0 {
					op.itemParaSeen = op.itemParaSeen[:len(op.itemParaSeen)-1]
				}
				blocks = append(blocks, itemBlks...)
			case "list-header":
				hdrBlks := op.readBlocks("list-header", tableDepth)
				for _, hb := range hdrBlks {
					if hb.Kind == BlockParagraph && hb.Paragraph != nil {
						hb.Paragraph.Props.SuppressNum = true
					}
					blocks = append(blocks, hb)
				}
			case "h", "p":
				p := op.readParagraph(t)
				if p != nil {
					if len(pendingBookmarks) > 0 {
						p.Bookmarks = append(pendingBookmarks, p.Bookmarks...)
						pendingBookmarks = nil
					}
					blocks = append(blocks, NewParaBlock(p))
				}
			case "frame":
				var frameRuns []Run
				op.readDrawFrameInline(t, "", &frameRuns, CharProps{}, tableDepth)
				if len(frameRuns) > 0 {
					if len(frameRuns) == 1 && frameRuns[0].TextBoxID != "" && op.doc != nil {
						blocks = append(blocks, NewTextBoxBlock(&TextBox{
							ID:     frameRuns[0].TextBoxID,
							Blocks: op.doc.TextBoxes[frameRuns[0].TextBoxID],
						}))
					} else {
						p := &Paragraph{Runs: frameRuns}
						if len(pendingBookmarks) > 0 {
							p.Bookmarks = pendingBookmarks
							pendingBookmarks = nil
						}
						blocks = append(blocks, NewParaBlock(p))
					}
				}
			case "g":
				grpBlks := op.readBlocks("g", tableDepth)
				blocks = append(blocks, grpBlks...)
			case "custom-shape":
				shapeBlks := op.readODTCustomShapeBlocks(tableDepth)
				if len(shapeBlks) > 0 && op.doc != nil {
					if tbID := op.doc.AddTextBox(shapeBlks); tbID != "" {
						blocks = append(blocks, NewTextBoxBlock(&TextBox{
							ID:     tbID,
							Blocks: op.doc.TextBoxes[tbID],
						}))
					}
				}
			case "table":
				if tableDepth < MaxTableDepth {
					tbl := op.readTable(tableDepth + 1)
					if tbl != nil && len(tbl.Rows) > 0 {
						blocks = append(blocks, NewTableBlock(tbl))
					}
				} else {
					skipElementBounded(op.dec, op.ctr)
				}
			}
		case xml.EndElement:
			if t.Name.Local == endLocal {
				return blocks
			}
		}
	}
	return blocks
}

func (op *odtBodyParser) resolveListOpenNumID(attrs []xml.Attr) int {
	styleName := attrVal(attrs, "style-name")
	if len(op.listStack) > 0 {
		if styleName == "" {
			return op.listStack[len(op.listStack)-1]
		}
		return op.resolveListNumID(styleName)
	}

	contNum := strings.EqualFold(attrVal(attrs, "continue-numbering"), "true")
	contList := attrVal(attrs, "continue-list")
	xmlID := attrVal(attrs, "id")

	var numID int
	if contList != "" {
		if prev, ok := op.listIDByXMLID[contList]; ok {
			numID = prev
		}
	}
	if numID == 0 && contNum {
		if styleName != "" {
			if prev, ok := op.lastListIDByStyle[styleName]; ok {
				numID = prev
			}
		}
		if numID == 0 && op.lastListIDAny > 0 {
			numID = op.lastListIDAny
		}
	}
	if numID == 0 {
		baseID := op.resolveListNumID(styleName)
		if !op.usedNumIDs[baseID] {
			numID = baseID
		} else if op.doc != nil && op.doc.Numbering != nil && len(op.doc.Numbering.Nums) < MaxLists {
			newID := op.nextSynthListID
			op.nextSynthListID++
			absID := baseID
			if inst, ok := op.doc.Numbering.Nums[baseID]; ok {
				absID = inst.AbstractNumID
			}
			op.doc.Numbering.Nums[newID] = &NumInstance{
				NumID:          newID,
				AbstractNumID:  absID,
				StartOverrides: make(map[int]int),
			}
			numID = newID
		} else {
			numID = baseID
		}
	}

	op.usedNumIDs[numID] = true
	op.lastListIDAny = numID
	if styleName != "" {
		op.lastListIDByStyle[styleName] = numID
	}
	if xmlID != "" {
		op.listIDByXMLID[xmlID] = numID
	}
	return numID
}

func (op *odtBodyParser) resolveListNumID(styleName string) int {
	if styleName == "" && len(op.listStack) > 0 {
		return op.listStack[len(op.listStack)-1]
	}
	if id, ok := op.listIDMap[styleName]; ok {
		return id
	}
	// Fallback synthetic bullet list
	if op.doc != nil && op.doc.Numbering != nil {
		id := 9999
		if _, ok := op.doc.Numbering.Nums[id]; !ok {
			abs := &AbstractNum{ID: id, Levels: map[int]*NumLevel{
				0: {Level: 0, Start: 1, Format: "bullet", LevelText: "•"},
			}}
			op.doc.Numbering.Abstracts[id] = abs
			op.doc.Numbering.Nums[id] = &NumInstance{NumID: id, AbstractNumID: id, StartOverrides: map[int]int{}}
		}
		return id
	}
	return 0
}

func (op *odtBodyParser) readParagraph(start xml.StartElement) *Paragraph {
	p := &Paragraph{InTOC: op.inTOC}
	p.Props.StyleID = attrVal(start.Attr, "style-name")
	if start.Name.Local == "h" {
		olStr := attrVal(start.Attr, "outline-level")
		ol := 1
		if v, err := strconv.Atoi(olStr); err == nil && v >= 1 && v <= 9 {
			ol = v
		}
		v := ol - 1
		p.Props.OutlineLevel = &v
	} else if len(op.listStack) > 0 {
		// Inside a <text:list-item>, only the first paragraph carries the list marker; subsequent paragraphs are body continuations.
		if len(op.itemParaSeen) > 0 {
			topIdx := len(op.itemParaSeen) - 1
			if !op.itemParaSeen[topIdx] {
				op.itemParaSeen[topIdx] = true
				nid := op.listStack[len(op.listStack)-1]
				lvl := len(op.listStack) - 1
				if lvl > 8 {
					lvl = 8
				}
				p.Props.NumID = &nid
				p.Props.NumLevel = &lvl
			} else {
				p.Props.SuppressNum = true
			}
		} else {
			nid := op.listStack[len(op.listStack)-1]
			lvl := len(op.listStack) - 1
			if lvl > 8 {
				lvl = 8
			}
			p.Props.NumID = &nid
			p.Props.NumLevel = &lvl
		}
	}

	op.readInlineNodes(start.Name.Local, "", &p.Runs, &p.Bookmarks, CharProps{})
	return p
}

func (op *odtBodyParser) readInlineNodes(endLocal string, curLink string, runs *[]Run, bookmarks *[]string, curProps CharProps) {
	if op.xmlDepth >= MaxXMLDepth {
		skipElementBounded(op.dec, op.ctr)
		return
	}
	op.xmlDepth++
	defer func() { op.xmlDepth-- }()

	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tracked-changes":
				skipElement(op.dec)
			case "annotation":
				if id, hasName, closedImmediate := op.readODTAnnotation(t); id != "" {
					r := Run{Props: curProps, CommentStartID: id, CommentID: id}
					if !hasName || closedImmediate {
						r.CommentEndID = id
					}
					*runs = append(*runs, r)
				}
			case "annotation-end":
				nm := attrVal(t.Attr, "name")
				skipElement(op.dec)
				if nm != "" && op.namedAnnotations != nil {
					if id := op.namedAnnotations[nm]; id != "" {
						*runs = append(*runs, Run{Props: curProps, CommentEndID: id})
					}
				}
			case "bookmark", "bookmark-start":
				if bookmarks != nil {
					if nm := attrVal(t.Attr, "name"); nm != "" {
						*bookmarks = append(*bookmarks, nm)
					}
				}
				skipElement(op.dec)
			case "span":
				nextProps := curProps
				if stName := attrVal(t.Attr, "style-name"); stName != "" {
					cDiff := explicitCharStyleDiff(op.doc, stName, CharProps{})
					nextProps = mergeCharProps(curProps, cDiff)
					nextProps.StyleID = ""
				}
				op.readInlineNodes("span", curLink, runs, bookmarks, nextProps)
			case "a":
				href := attrVal(t.Attr, "href")
				if href == "" {
					href = curLink
				}
				nextProps := curProps
				if stName := attrVal(t.Attr, "style-name"); stName != "" {
					cDiff := explicitCharStyleDiff(op.doc, stName, CharProps{})
					nextProps = mergeCharProps(curProps, cDiff)
					nextProps.StyleID = ""
				}
				op.readInlineNodes("a", href, runs, bookmarks, nextProps)
			case "s":
				c := 1
				if nStr := attrVal(t.Attr, "c"); nStr != "" {
					if v, err := strconv.Atoi(nStr); err == nil && v > 0 && v <= 1024 {
						c = v
					}
				}
				*runs = append(*runs, Run{
					Props:     curProps,
					Text:      strings.Repeat(" ", c),
					Hyperlink: curLink,
				})
				skipElement(op.dec)
			case "tab":
				*runs = append(*runs, Run{Props: curProps, IsTab: true, Hyperlink: curLink})
				skipElement(op.dec)
			case "line-break":
				*runs = append(*runs, Run{Props: curProps, IsLineBreak: true})
				skipElement(op.dec)
			case "ruby":
				baseTxt, rtTxt := op.readODTRuby()
				if baseTxt != "" {
					*runs = append(*runs, Run{
						Props:     curProps,
						Text:      baseTxt,
						RubyText:  rtTxt,
						Hyperlink: curLink,
					})
				}
			case "alphabetical-index-mark", "alphabetical-index-mark-start", "alphabetical-index-mark-end",
				"toc-mark", "toc-mark-start", "toc-mark-end",
				"user-index-mark", "user-index-mark-start", "user-index-mark-end":
				skipElement(op.dec)
			case "placeholder":
				op.readInlineNodes("placeholder", curLink, runs, bookmarks, curProps)
			case "frame":
				op.readDrawFrameInline(t, curLink, runs, curProps, 0)
			case "g":
				op.readDrawGroupInline(curLink, runs, curProps, 0)
			case "custom-shape":
				shapeBlks := op.readODTCustomShapeBlocks(0)
				if len(shapeBlks) > 0 && op.doc != nil {
					if tbID := op.doc.AddTextBox(shapeBlks); tbID != "" {
						*runs = append(*runs, Run{Props: curProps, TextBoxID: tbID, Hyperlink: curLink})
					}
				}
			case "image":
				op.readODTImage(t, curLink, runs, curProps)
			case "note":
				noteClass := strings.ToLower(attrVal(t.Attr, "note-class"))
				id := attrVal(t.Attr, "id")
				if id == "" {
					id = fmt.Sprintf("%d", len(op.doc.Footnotes)+len(op.doc.Endnotes)+1)
				}
				blks := op.readNoteBody("note")
				if len(blks) > 0 {
					if noteClass == "endnote" {
						op.doc.Endnotes[id] = blks
						*runs = append(*runs, Run{Props: curProps, EndnoteID: id})
					} else {
						op.doc.Footnotes[id] = blks
						*runs = append(*runs, Run{Props: curProps, FootnoteID: id})
					}
				}
			}
		case xml.CharData:
			txt := string(t)
			if txt != "" {
				*runs = append(*runs, Run{
					Props:     curProps,
					Text:      txt,
					Hyperlink: curLink,
				})
			}
		case xml.EndElement:
			if t.Name.Local == endLocal {
				return
			}
		}
	}
}

func (op *odtBodyParser) readNoteBody(endLocal string) []Block {
	var blks []Block
	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "note-body" {
				blks = op.readBlocks("note-body", 0)
			}
		case xml.EndElement:
			if t.Name.Local == endLocal {
				return blks
			}
		}
	}
	return blks
}

func odtReadElementText(dec *xml.Decoder, endLocal string) string {
	var b strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			depth--
			if depth == 0 && t.Name.Local == endLocal {
				return strings.TrimSpace(b.String())
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func detectODTBinaryImageType(data []byte) (ext, mediaType string, ok bool) {
	if len(data) >= 8 && string(data[:4]) == "\x89PNG" {
		return "png", "image/png", true
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "jpg", "image/jpeg", true
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return "gif", "image/gif", true
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp", "image/webp", true
	}
	if len(data) >= 4 && ((data[0] == 'I' && data[1] == 'I' && data[2] == 0x2A && data[3] == 0x00) || (data[0] == 'M' && data[1] == 'M' && data[2] == 0x00 && data[3] == 0x2A)) {
		return "tif", "image/tiff", true
	}
	if len(data) >= 4 && data[0] == 0x01 && data[1] == 0x00 && data[2] == 0x00 && data[3] == 0x00 {
		return "emf", "image/emf", true
	}
	if len(data) >= 4 && data[0] == 0xD7 && data[1] == 0xCD && data[2] == 0xC6 && data[3] == 0x9A {
		return "wmf", "image/wmf", true
	}
	return "", "", false
}

func (op *odtBodyParser) readODTRuby() (baseTxt, rtTxt string) {
	var baseBuf, rtBuf strings.Builder
	inBase, inRT := false, false
	depth := 1
	for depth > 0 {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "ruby-base":
				inBase = true
			case "ruby-text":
				inRT = true
			}
		case xml.CharData:
			if inRT {
				rtBuf.Write(t)
			} else if inBase {
				baseBuf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "ruby-base":
				inBase = false
			case "ruby-text":
				inRT = false
			}
			depth--
		}
	}
	return strings.TrimSpace(baseBuf.String()), strings.TrimSpace(rtBuf.String())
}

func extractODTMathMLText(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			txt := strings.TrimSpace(string(cd))
			if txt != "" {
				if b.Len() > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(txt)
			}
		}
	}
	return b.String()
}

func (op *odtBodyParser) readODTImage(start xml.StartElement, curLink string, runs *[]Run, curProps CharProps) {
	href := strings.TrimLeft(path.Clean(strings.ReplaceAll(attrVal(start.Attr, "href"), "\\", "/")), "/")
	var binB64 strings.Builder
	inBin := false
	depth := 1
	for depth > 0 {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "binary-data" {
				inBin = true
			}
		case xml.CharData:
			if inBin && binB64.Len() < MaxImageBytes*2 {
				binB64.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "binary-data" {
				inBin = false
			}
			depth--
		}
	}
	if href != "" && hasWebImageExt(href) {
		*runs = append(*runs, Run{Props: curProps, ImagePath: href, Hyperlink: curLink})
		return
	}
	if binB64.Len() > 0 && op.doc != nil {
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, binB64.String())
		raw, err := base64.StdEncoding.DecodeString(cleaned)
		if err == nil && len(raw) > 0 && len(raw) <= MaxImageBytes {
			if ext, mt, ok := detectODTBinaryImageType(raw); ok {
				imgPath := fmt.Sprintf("fodt/image_%d.%s", len(op.doc.Images)+1, ext)
				op.doc.AddImage(EmbeddedImage{Path: imgPath, MediaType: mt, Data: raw})
				*runs = append(*runs, Run{Props: curProps, ImagePath: imgPath, Hyperlink: curLink})
			}
		}
	}
}

func (op *odtBodyParser) readODTAnnotation(start xml.StartElement) (id string, hasName bool, closedImmediate bool) {
	name := attrVal(start.Attr, "name")
	resolved := strings.EqualFold(attrVal(start.Attr, "resolved"), "true")
	var author, initials, date, parentName string
	var blocks []Block
	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "creator":
				author = odtReadElementText(op.dec, "creator")
			case "creator-initials":
				initials = odtReadElementText(op.dec, "creator-initials")
			case "date":
				date = odtReadElementText(op.dec, "date")
			case "parent-name":
				parentName = odtReadElementText(op.dec, "parent-name")
			case "p":
				if p := op.readParagraph(t); p != nil {
					blocks = append(blocks, NewParaBlock(p))
				}
			case "list":
				numID := op.resolveListOpenNumID(t.Attr)
				op.listStack = append(op.listStack, numID)
				blks := op.readBlocks("list", 0)
				if len(op.listStack) > 0 {
					op.listStack = op.listStack[:len(op.listStack)-1]
				}
				blocks = append(blocks, blks...)
			default:
				skipElement(op.dec)
			}
		case xml.EndElement:
			if t.Name.Local == "annotation" {
				if op.doc == nil {
					return "", name != "", true
				}
				id = name
				if id == "" {
					id = fmt.Sprintf("cm-%d", len(op.doc.Comments)+1)
				} else if op.namedAnnotations != nil {
					op.namedAnnotations[name] = id
				}
				op.doc.AddComment(&Comment{
					ID:       id,
					Author:   author,
					Initials: initials,
					Date:     date,
					ParentID: parentName,
					Resolved: resolved,
					Blocks:   blocks,
				})
				return id, name != "", false
			}
		}
	}
	return "", name != "", true
}

func (op *odtBodyParser) readDrawFrameInline(start xml.StartElement, curLink string, runs *[]Run, curProps CharProps, tableDepth int) {
	var altTitle, altDesc string
	imgStart := len(*runs)
	clipCSS := parseODTClipCSS(attrVal(start.Attr, "clip"))
	if clipCSS == "" && op.doc != nil {
		if stNm := strings.ToLower(attrVal(start.Attr, "style-name")); stNm != "" {
			clipCSS = op.doc.StyleAliases["__odt_clip:"+stNm]
		}
	}
	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "image":
				op.readODTImage(t, curLink, runs, curProps)
			case "text-box":
				boxBlks := op.readBlocks("text-box", tableDepth)
				if len(boxBlks) > 0 && op.doc != nil {
					if tbID := op.doc.AddTextBox(boxBlks); tbID != "" {
						*runs = append(*runs, Run{Props: curProps, TextBoxID: tbID, Hyperlink: curLink})
					}
				}
			case "object":
				href := strings.TrimLeft(strings.TrimPrefix(path.Clean(strings.ReplaceAll(attrVal(t.Attr, "href"), "\\", "/")), "./"), "/")
				inlineMath := strings.TrimSpace(odtReadElementText(op.dec, "object"))
				if inlineMath == "" && href != "" && op.pkg != nil {
					cand := strings.TrimSuffix(href, "/") + "/content.xml"
					if rawObj, ok := op.pkg.read(cand); ok {
						inlineMath = extractODTMathMLText(rawObj)
					} else if rawObj, ok := op.pkg.read(href); ok {
						inlineMath = extractODTMathMLText(rawObj)
					}
				}
				if inlineMath != "" {
					*runs = append(*runs, Run{Props: curProps, Text: inlineMath, Hyperlink: curLink})
				}
			case "desc":
				if altDesc == "" {
					altDesc = odtReadElementText(op.dec, "desc")
				} else {
					skipElement(op.dec)
				}
			case "title":
				if altTitle == "" {
					altTitle = odtReadElementText(op.dec, "title")
				} else {
					skipElement(op.dec)
				}
			default:
				skipElement(op.dec)
			}
		case xml.EndElement:
			if t.Name.Local == "frame" {
				alt := altDesc
				if alt == "" {
					alt = altTitle
				}
				for i := imgStart; i < len(*runs); i++ {
					if (*runs)[i].ImagePath != "" {
						if alt != "" && (*runs)[i].ImageAlt == "" {
							(*runs)[i].ImageAlt = alt
						}
						if clipCSS != "" && (*runs)[i].ImageClip == "" {
							(*runs)[i].ImageClip = clipCSS
						}
					}
				}
				return
			}
		}
	}
}

func (op *odtBodyParser) readDrawGroupInline(curLink string, runs *[]Run, curProps CharProps, tableDepth int) {
	if op.xmlDepth >= MaxXMLDepth {
		skipElementBounded(op.dec, op.ctr)
		return
	}
	op.xmlDepth++
	defer func() { op.xmlDepth-- }()

	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "frame":
				op.readDrawFrameInline(t, curLink, runs, curProps, tableDepth)
			case "g":
				op.readDrawGroupInline(curLink, runs, curProps, tableDepth)
			case "custom-shape":
				shapeBlks := op.readODTCustomShapeBlocks(tableDepth)
				if len(shapeBlks) > 0 && op.doc != nil {
					if tbID := op.doc.AddTextBox(shapeBlks); tbID != "" {
						*runs = append(*runs, Run{Props: curProps, TextBoxID: tbID, Hyperlink: curLink})
					}
				}
			default:
				skipElement(op.dec)
			}
		case xml.EndElement:
			if t.Name.Local == "g" {
				return
			}
		}
	}
}

func (op *odtBodyParser) readODTCustomShapeBlocks(tableDepth int) []Block {
	if op.xmlDepth >= MaxXMLDepth {
		skipElementBounded(op.dec, op.ctr)
		return nil
	}
	op.xmlDepth++
	defer func() { op.xmlDepth-- }()

	var blocks []Block
	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p", "h":
				if p := op.readParagraph(t); p != nil {
					blocks = append(blocks, NewParaBlock(p))
				}
			case "list":
				numID := op.resolveListOpenNumID(t.Attr)
				op.listStack = append(op.listStack, numID)
				blks := op.readBlocks("list", tableDepth)
				if len(op.listStack) > 0 {
					op.listStack = op.listStack[:len(op.listStack)-1]
				}
				blocks = append(blocks, blks...)
			case "enhanced-geometry":
				skipElement(op.dec)
			default:
				skipElement(op.dec)
			}
		case xml.EndElement:
			if t.Name.Local == "custom-shape" {
				return blocks
			}
		}
	}
	return blocks
}

func parseODTClipCSS(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) < 6 || !strings.EqualFold(s[:5], "rect(") || !strings.HasSuffix(s, ")") {
		return ""
	}
	inner := strings.TrimSpace(s[5 : len(s)-1])
	parts := strings.Split(inner, ",")
	if len(parts) != 4 {
		parts = strings.Fields(inner)
	}
	if len(parts) != 4 {
		return ""
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" || strings.EqualFold(parts[i], "auto") {
			parts[i] = "0"
		}
	}
	return fmt.Sprintf("inset(%s %s %s %s)", parts[0], parts[1], parts[2], parts[3])
}

func (op *odtBodyParser) readTable(tableDepth int) *Table {
	tbl := &Table{}
	inHeaderRows := false

	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "table-column":
				rep, _ := strconv.Atoi(attrVal(t.Attr, "number-columns-repeated"))
				if rep <= 0 {
					rep = 1
				}
				var cwPt float64
				if stNm := strings.ToLower(attrVal(t.Attr, "style-name")); stNm != "" && op.doc != nil {
					if rawW := op.doc.StyleAliases["__odt_colw:"+stNm]; rawW != "" {
						cwPt, _ = strconv.ParseFloat(rawW, 64)
					}
				}
				if cwPt > 0 || rep <= 16 {
					for k := 0; k < rep && len(tbl.ColWidthsPt) < MaxTableCols; k++ {
						tbl.ColWidthsPt = append(tbl.ColWidthsPt, cwPt)
					}
				}
				skipElement(op.dec)
			case "table-header-rows":
				inHeaderRows = true
			case "table-row":
				rep, _ := strconv.Atoi(attrVal(t.Attr, "number-rows-repeated"))
				if rep <= 0 {
					rep = 1
				}
				row := op.readTableRow(inHeaderRows, tableDepth)
				if len(row.Cells) > 0 {
					rowEmpty := true
					for _, c := range row.Cells {
						if len(c.Blocks) > 0 || c.ShadingHex != "" {
							rowEmpty = false
							break
						}
					}
					if rowEmpty && rep > 16 {
						rep = 1
					} else if rep > 64 {
						rep = 64
					}
					for k := 0; k < rep; k++ {
						tbl.Rows = append(tbl.Rows, row)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "table-header-rows":
				inHeaderRows = false
			case "table":
				return tbl
			}
		}
	}
	return tbl
}

func (op *odtBodyParser) readTableRow(isHeader bool, tableDepth int) TableRow {
	row := TableRow{IsHeader: isHeader}
	hCover := 0
	lastRealCount := 0
	trailingHugeEmpty := false
	for {
		tok, err := op.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "covered-table-cell":
				rep, _ := strconv.Atoi(attrVal(t.Attr, "number-columns-repeated"))
				if rep <= 0 {
					rep = 1
				}
				if rep > MaxTableCols {
					rep = MaxTableCols
				}
				if hCover > 0 {
					take := rep
					if take > hCover {
						take = hCover
					}
					hCover -= take
					rep -= take
				}
				for k := 0; k < rep && len(row.Cells) < MaxTableCols; k++ {
					row.Cells = append(row.Cells, TableCell{ColSpan: 1, VMerge: "continue"})
				}
				if rep > 0 {
					lastRealCount = len(row.Cells)
					trailingHugeEmpty = false
				}
				skipElement(op.dec)
			case "table-cell":
				hCover = 0
				if len(row.Cells) < MaxTableCols {
					cell := TableCell{ColSpan: 1}
					if cs, err := strconv.Atoi(attrVal(t.Attr, "number-columns-spanned")); err == nil && cs > 1 {
						cell.ColSpan = cs
						hCover = cs - 1
					}
					if rs, err := strconv.Atoi(attrVal(t.Attr, "number-rows-spanned")); err == nil && rs > 1 {
						cell.RowSpan = rs
					}
					if stName := attrVal(t.Attr, "style-name"); stName != "" {
						if st := findStyle(op.doc, stName); st != nil {
							if st.TableCellShading != "" {
								cell.ShadingHex = st.TableCellShading
							} else if st.Para.ShadingHex != "" {
								cell.ShadingHex = st.Para.ShadingHex
							}
							if st.TableCellVAlign != "" {
								cell.VAlign = st.TableCellVAlign
							}
						}
					}
					cell.Blocks = op.readBlocks("table-cell", tableDepth)
					row.Cells = append(row.Cells, cell)
					emptyCell := len(cell.Blocks) == 0 && cell.ShadingHex == ""
					rep, repErr := strconv.Atoi(attrVal(t.Attr, "number-columns-repeated"))
					if repErr == nil && rep > 1 {
						for k := 1; k < rep && len(row.Cells) < MaxTableCols; k++ {
							row.Cells = append(row.Cells, cell)
						}
					}
					if emptyCell && repErr == nil && rep > 16 {
						trailingHugeEmpty = true
					} else {
						lastRealCount = len(row.Cells)
						trailingHugeEmpty = false
					}
				} else {
					skipElement(op.dec)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "table-row" {
				if trailingHugeEmpty {
					if lastRealCount > 0 && lastRealCount < len(row.Cells) {
						row.Cells = row.Cells[:lastRealCount]
					} else if lastRealCount == 0 && len(row.Cells) > 1 {
						row.Cells = row.Cells[:1]
					}
				}
				return row
			}
		}
	}
	return row
}

func odtLenPt(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, false
	}
	switch {
	case strings.HasSuffix(s, "pt"):
		if v, err := strconv.ParseFloat(strings.TrimSuffix(s, "pt"), 64); err == nil && isFiniteFloat(v) {
			return v, true
		}
	case strings.HasSuffix(s, "cm"):
		if v, err := strconv.ParseFloat(strings.TrimSuffix(s, "cm"), 64); err == nil && isFiniteFloat(v) {
			return v * 28.3465, true
		}
	case strings.HasSuffix(s, "mm"):
		if v, err := strconv.ParseFloat(strings.TrimSuffix(s, "mm"), 64); err == nil && isFiniteFloat(v) {
			return v * 2.83465, true
		}
	case strings.HasSuffix(s, "in"):
		if v, err := strconv.ParseFloat(strings.TrimSuffix(s, "in"), 64); err == nil && isFiniteFloat(v) {
			return v * 72.0, true
		}
	}
	return 0, false
}

func odtNumFormat(f string) string {
	switch strings.TrimSpace(f) {
	case "a":
		return "lowerLetter"
	case "A":
		return "upperLetter"
	case "i":
		return "lowerRoman"
	case "I":
		return "upperRoman"
	case "":
		return "bullet"
	default:
		return "decimal"
	}
}

func hasWebImageExt(p string) bool {
	lower := strings.ToLower(p)
	return strings.HasSuffix(lower, ".png") ||
		strings.HasSuffix(lower, ".jpg") ||
		strings.HasSuffix(lower, ".jpeg") ||
		strings.HasSuffix(lower, ".gif") ||
		strings.HasSuffix(lower, ".webp") ||
		strings.HasSuffix(lower, ".bmp") ||
		strings.HasSuffix(lower, ".svg") ||
		strings.HasSuffix(lower, ".wmf") ||
		strings.HasSuffix(lower, ".emf") ||
		strings.HasSuffix(lower, ".tif") ||
		strings.HasSuffix(lower, ".tiff")
}

func max0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}
