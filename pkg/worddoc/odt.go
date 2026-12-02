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

	// Flat OpenDocument XML (.fodt)
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<")) {
		parseODTMetaXML(&doc.Metadata, data)
		listIDMap := make(map[string]int)
		fontFaces := make(map[string]string)
		parseODTStylesXML(doc, data, listIDMap, fontFaces)
		blocks, err := parseODTBodyXML(doc, data, listIDMap)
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

	blocks, err := parseODTBodyXML(doc, contentXML, listIDMap)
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
	dec               *xml.Decoder
	ctr               *xmlTokenCounter
	listIDMap         map[string]int
	listStack         []int // stack of list numIDs matching nesting level
	itemParaSeen      []bool
	usedNumIDs        map[int]bool
	lastListIDByStyle map[string]int
	lastListIDAny     int
	listIDByXMLID     map[string]int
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

func parseODTBodyXML(doc *Document, data []byte, listIDMap map[string]int) ([]Block, error) {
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
				dec:               dec,
				ctr:               ctr,
				listIDMap:         listIDMap,
				usedNumIDs:        make(map[int]bool),
				lastListIDByStyle: make(map[string]int),
				listIDByXMLID:     make(map[string]int),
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
			case "tracked-changes", "annotation", "annotation-end":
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
				op.readDrawFrameInline("", &frameRuns, CharProps{}, tableDepth)
				if len(frameRuns) > 0 {
					p := &Paragraph{Runs: frameRuns}
					if len(pendingBookmarks) > 0 {
						p.Bookmarks = pendingBookmarks
						pendingBookmarks = nil
					}
					blocks = append(blocks, NewParaBlock(p))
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
			case "tracked-changes", "annotation", "annotation-end":
				skipElement(op.dec)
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
			case "frame":
				op.readDrawFrameInline(curLink, runs, curProps, 0)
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
	return "", "", false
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

func (op *odtBodyParser) readDrawFrameInline(curLink string, runs *[]Run, curProps CharProps, tableDepth int) {
	var altTitle, altDesc string
	imgStart := len(*runs)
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
				for _, bb := range boxBlks {
					if bb.Kind == BlockParagraph && bb.Paragraph != nil {
						if len(*runs) > imgStart {
							*runs = append(*runs, Run{Props: curProps, IsLineBreak: true})
						}
						*runs = append(*runs, bb.Paragraph.Runs...)
					} else if bb.Kind == BlockTable && bb.Table != nil {
						for _, row := range bb.Table.Rows {
							for _, cell := range row.Cells {
								for _, cb := range cell.Blocks {
									if cb.Kind == BlockParagraph && cb.Paragraph != nil {
										if len(*runs) > imgStart {
											*runs = append(*runs, Run{Props: curProps, IsLineBreak: true})
										}
										*runs = append(*runs, cb.Paragraph.Runs...)
									}
								}
							}
						}
					}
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
				if alt != "" {
					for i := imgStart; i < len(*runs); i++ {
						if (*runs)[i].ImagePath != "" && (*runs)[i].ImageAlt == "" {
							(*runs)[i].ImageAlt = alt
						}
					}
				}
				return
			}
		}
	}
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
					if rep, err := strconv.Atoi(attrVal(t.Attr, "number-columns-repeated")); err == nil && rep > 1 {
						emptyCell := len(cell.Blocks) == 0 && cell.ShadingHex == ""
						if !(emptyCell && rep > 16) {
							for k := 1; k < rep && len(row.Cells) < MaxTableCols; k++ {
								row.Cells = append(row.Cells, cell)
							}
						}
					}
				} else {
					skipElement(op.dec)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "table-row" {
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
		strings.HasSuffix(lower, ".svg")
}

func max0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}
