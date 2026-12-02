package worddoc

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

type docxPackage interface {
	read(name string) ([]byte, bool)
	listPrefix(prefix string) []string
}

type zipDocxPackage struct {
	files     map[string]*zip.File
	names     []string
	totalRead int64
}

func newZipDocxPackage(zr *zip.Reader) *zipDocxPackage {
	p := &zipDocxPackage{files: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		clean := cleanZipMemberPath(f.Name)
		p.files[strings.ToLower(clean)] = f
		p.names = append(p.names, clean)
	}
	return p
}

func (z *zipDocxPackage) read(name string) ([]byte, bool) {
	clean := strings.ToLower(cleanZipMemberPath(name))
	f, ok := z.files[clean]
	if !ok {
		return nil, false
	}
	if z.totalRead >= MaxZipTotalBytes {
		return nil, false
	}
	if f.UncompressedSize64 > uint64(MaxZipEntryBytes) {
		return nil, false
	}
	rc, err := f.Open()
	if err != nil {
		return nil, false
	}
	defer rc.Close()
	remTotal := MaxZipTotalBytes - z.totalRead
	readLimit := int64(MaxZipEntryBytes)
	if remTotal < readLimit {
		readLimit = remTotal
	}
	data, err := io.ReadAll(io.LimitReader(rc, readLimit+1))
	if err != nil || int64(len(data)) > readLimit {
		return nil, false
	}
	z.totalRead += int64(len(data))
	return data, true
}

func (z *zipDocxPackage) listPrefix(prefix string) []string {
	lowPref := strings.ToLower(strings.TrimLeft(prefix, "/"))
	var out []string
	for _, n := range z.names {
		if strings.HasPrefix(strings.ToLower(n), lowPref) {
			out = append(out, n)
		}
	}
	return out
}

type memDocxPackage struct {
	parts map[string][]byte
	names []string
}

func (m *memDocxPackage) read(name string) ([]byte, bool) {
	clean := strings.ToLower(strings.TrimLeft(strings.ReplaceAll(name, "\\", "/"), "/"))
	b, ok := m.parts[clean]
	return b, ok
}

func (m *memDocxPackage) listPrefix(prefix string) []string {
	lowPref := strings.ToLower(strings.TrimLeft(prefix, "/"))
	var out []string
	for _, n := range m.names {
		if strings.HasPrefix(strings.ToLower(n), lowPref) {
			out = append(out, n)
		}
	}
	return out
}

// OpenDOCX opens and parses an OOXML (.docx/.docm/.dotx), Flat OPC XML, or WordML 2003 file.
func OpenDOCX(filePath string) (*Document, error) {
	data, err := readFileBounded(filePath, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("open docx %s: %w", filePath, err)
	}
	return ParseDOCXBytes(data)
}

// ParseDOCXBytes parses OOXML ZIP bytes, Flat OPC XML bytes, or WordML 2003 XML bytes.
func ParseDOCXBytes(data []byte) (*Document, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("docx data %d bytes exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	if len(data) < 4 {
		return nil, fmt.Errorf("docx data too small")
	}
	// Detect encrypted OOXML stored inside an OLE2 container (EncryptedPackage / EncryptionInfo).
	if len(data) >= 8 && bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		if _, err := readOLEStreams(bytes.NewReader(data)); err != nil {
			return nil, err
		}
	}
	// Check ZIP magic "PK"
	if data[0] == 'P' && data[1] == 'K' {
		zr, err := openZipReaderBounded(data)
		if err != nil {
			return nil, fmt.Errorf("open docx zip: %w", err)
		}
		return parseOOXMLPackage(newZipDocxPackage(zr), FormatDOCX)
	}

	// XML-based formats: Flat OPC XML or WordML 2003
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<")) {
		if bytes.Contains(trimmed[:minInt(len(trimmed), 2048)], []byte("http://schemas.microsoft.com/office/2006/xmlPackage")) {
			pkg, err := parseFlatOPC(data)
			if err != nil {
				return nil, err
			}
			return parseOOXMLPackage(pkg, FormatFlatOPC)
		}
		if bytes.Contains(trimmed[:minInt(len(trimmed), 2048)], []byte("wordDocument")) {
			return parseWordML2003(data)
		}
	}

	return nil, fmt.Errorf("unsupported or invalid docx container")
}

// ParseDOCXFragment parses a standalone <w:document> or <w:body> XML snippet (useful for tests/streaming fragments).
func ParseDOCXFragment(data []byte) (*Document, error) {
	doc := NewDocument(FormatDOCX)
	blocks, err := parseDocxStoryXML(data, newDocxTheme(), nil, "body")
	if err != nil {
		return nil, err
	}
	doc.Blocks = blocks
	return doc, nil
}

func parseFlatOPC(data []byte) (docxPackage, error) {
	pkg := &memDocxPackage{parts: make(map[string][]byte)}
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	var curName string
	var isBinary bool
	var captureXML bool
	var binBuf strings.Builder
	var xmlBuf bytes.Buffer
	var xmlDepth int

	for {
		tok, err := ctr.next()
		if err != nil {
			if err != io.EOF {
				return nil, err
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "part" {
				curName = strings.TrimLeft(attrVal(t.Attr, "name"), "/")
				isBinary = false
				captureXML = false
				binBuf.Reset()
				xmlBuf.Reset()
				xmlDepth = 0
			} else if t.Name.Local == "binaryData" && curName != "" {
				isBinary = true
				binBuf.Reset()
			} else if t.Name.Local == "xmlData" && curName != "" {
				captureXML = true
				xmlDepth = 0
				xmlBuf.Reset()
			} else if captureXML {
				xmlDepth++
				if xmlDepth <= MaxXMLDepth && xmlBuf.Len() < MaxZipEntryBytes {
					writeXMLStart(&xmlBuf, t)
				}
			}
		case xml.CharData:
			if isBinary && curName != "" {
				if binBuf.Len()+len(t) <= MaxZipEntryBytes*2 {
					binBuf.Write(t)
				}
			} else if captureXML && xmlBuf.Len()+len(t) <= MaxZipEntryBytes {
				_ = xml.EscapeText(&xmlBuf, t)
			}
		case xml.EndElement:
			if t.Name.Local == "binaryData" {
				if isBinary && curName != "" && binBuf.Len() > 0 {
					cleaned := strings.TrimSpace(binBuf.String())
					if decBytes, err := base64.StdEncoding.DecodeString(cleaned); err == nil && len(decBytes) <= MaxZipEntryBytes {
						pkg.parts[strings.ToLower(curName)] = decBytes
						pkg.names = append(pkg.names, curName)
					}
				}
				binBuf.Reset()
				isBinary = false
			} else if t.Name.Local == "xmlData" && captureXML {
				captureXML = false
				if curName != "" && xmlBuf.Len() > 0 {
					cp := append([]byte(nil), xmlBuf.Bytes()...)
					pkg.parts[strings.ToLower(curName)] = cp
					pkg.names = append(pkg.names, curName)
				}
			} else if captureXML && xmlDepth > 0 {
				if xmlDepth <= MaxXMLDepth && xmlBuf.Len() < MaxZipEntryBytes {
					xmlBuf.WriteString("</")
					xmlBuf.WriteString(t.Name.Local)
					xmlBuf.WriteString(">")
				}
				xmlDepth--
			} else if t.Name.Local == "part" {
				curName = ""
			}
		}
	}
	if len(pkg.parts) == 0 {
		return nil, fmt.Errorf("flat opc package contained no parts")
	}
	return pkg, nil
}

func writeXMLStart(buf *bytes.Buffer, t xml.StartElement) {
	buf.WriteByte('<')
	if t.Name.Space != "" {
		buf.WriteString(t.Name.Local)
	} else {
		buf.WriteString(t.Name.Local)
	}
	for _, a := range t.Attr {
		buf.WriteByte(' ')
		buf.WriteString(a.Name.Local)
		buf.WriteString(`="`)
		buf.WriteString(htmlEscapeAttr(a.Value))
		buf.WriteByte('"')
	}
	buf.WriteByte('>')
}

func htmlEscapeAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return s
}

type docxRel struct {
	Target     string
	Type       string
	TargetMode string
}

func parseRelsBytes(data []byte, baseDir string) map[string]docxRel {
	out := make(map[string]docxRel)
	if len(data) == 0 {
		return out
	}
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		id := attrVal(se.Attr, "Id")
		target := attrVal(se.Attr, "Target")
		relType := attrVal(se.Attr, "Type")
		mode := attrVal(se.Attr, "TargetMode")
		if id == "" || target == "" {
			continue
		}
		resolved := target
		if !strings.EqualFold(mode, "External") && !strings.Contains(target, "://") {
			if strings.HasPrefix(target, "/") {
				resolved = strings.TrimLeft(target, "/")
			} else if baseDir != "" {
				resolved = path.Clean(baseDir + "/" + target)
			} else {
				resolved = path.Clean(target)
			}
		}
		out[id] = docxRel{Target: resolved, Type: relType, TargetMode: mode}
	}
	return out
}

func parseOOXMLPackage(pkg docxPackage, fmtKind Format) (*Document, error) {
	doc := NewDocument(fmtKind)

	// Locate main document path from _rels/.rels if present.
	mainPath := "word/document.xml"
	if rootRelsData, ok := pkg.read("_rels/.rels"); ok {
		rootRels := parseRelsBytes(rootRelsData, "")
		for _, r := range rootRels {
			if strings.HasSuffix(r.Type, "/officeDocument") && r.Target != "" {
				mainPath = strings.TrimLeft(r.Target, "/")
				break
			}
		}
	}
	mainDir := path.Dir(mainPath)
	if mainDir == "." {
		mainDir = ""
	}
	mainBase := path.Base(mainPath)
	docRelsPath := path.Join(mainDir, "_rels", mainBase+".rels")

	docRels := map[string]docxRel{}
	if relData, ok := pkg.read(docRelsPath); ok {
		docRels = parseRelsBytes(relData, mainDir)
	} else if relData, ok := pkg.read("word/_rels/document.xml.rels"); ok {
		docRels = parseRelsBytes(relData, "word")
	}

	// Metadata (docProps/core.xml + app.xml).
	if coreData, ok := pkg.read("docProps/core.xml"); ok {
		parseOOXMLCoreProps(&doc.Metadata, coreData)
	}
	if appData, ok := pkg.read("docProps/app.xml"); ok {
		parseOOXMLAppProps(&doc.Metadata, appData)
	}

	// Theme (resolve via rels first, fallback word/theme/theme1.xml).
	themePath := findRelTarget(docRels, "/theme")
	if themePath == "" {
		themePath = "word/theme/theme1.xml"
	}
	themeData, _ := pkg.read(themePath)
	theme := parseDocxThemeXML(themeData)
	if settingsPath := findRelTarget(docRels, "/settings"); settingsPath != "" {
		if sData, ok := pkg.read(settingsPath); ok {
			applyDocxSettingsClrMap(theme, sData)
		}
	} else if sData, ok := pkg.read("word/settings.xml"); ok {
		applyDocxSettingsClrMap(theme, sData)
	}

	// Styles.
	stylesPath := findRelTarget(docRels, "/styles")
	if stylesPath == "" {
		stylesPath = "word/styles.xml"
	}
	if stylesData, ok := pkg.read(stylesPath); ok {
		parseDocxStylesXML(doc, theme, stylesData)
	}

	// Numbering.
	numPath := findRelTarget(docRels, "/numbering")
	if numPath == "" {
		numPath = "word/numbering.xml"
	}
	if numData, ok := pkg.read(numPath); ok {
		parseDocxNumberingXML(doc, theme, numData)
	}

	// Footnotes & Endnotes.
	if fnPath := findRelTarget(docRels, "/footnotes"); fnPath != "" {
		if fnData, ok := pkg.read(fnPath); ok {
			fnRels := loadSiblingRels(pkg, fnPath)
			parseDocxNotesXML(doc, theme, fnRels, fnData, false)
		}
	} else if fnData, ok := pkg.read("word/footnotes.xml"); ok {
		fnRels := loadSiblingRels(pkg, "word/footnotes.xml")
		parseDocxNotesXML(doc, theme, fnRels, fnData, false)
	}
	if enPath := findRelTarget(docRels, "/endnotes"); enPath != "" {
		if enData, ok := pkg.read(enPath); ok {
			enRels := loadSiblingRels(pkg, enPath)
			parseDocxNotesXML(doc, theme, enRels, enData, true)
		}
	} else if enData, ok := pkg.read("word/endnotes.xml"); ok {
		enRels := loadSiblingRels(pkg, "word/endnotes.xml")
		parseDocxNotesXML(doc, theme, enRels, enData, true)
	}

	// Main document body.
	docData, ok := pkg.read(mainPath)
	if !ok {
		return nil, fmt.Errorf("docx missing main document part %q", mainPath)
	}
	blocks, err := parseDocxStoryXML(docData, theme, docRels, "body")
	if err != nil {
		return nil, err
	}
	doc.Blocks = blocks

	// Add embedded images in document encounter order first (so cover/first picture comes first),
	// then append any remaining images in word/media/* sorted alphabetically.
	addedPaths := make(map[string]bool)
	addFromPath := func(target string) {
		clean := strings.TrimLeft(strings.ReplaceAll(target, "\\", "/"), "/")
		if clean == "" || addedPaths[strings.ToLower(clean)] {
			return
		}
		if imgData, ok := pkg.read(clean); ok && len(imgData) > 0 {
			addedPaths[strings.ToLower(clean)] = true
			doc.AddImage(EmbeddedImage{
				Path:      clean,
				MediaType: MediaTypeForExt(clean),
				Data:      imgData,
			})
		}
	}
	var collectBlockImages func(blks []Block)
	collectBlockImages = func(blks []Block) {
		for _, b := range blks {
			if b.Kind == BlockParagraph && b.Paragraph != nil {
				for _, r := range b.Paragraph.Runs {
					if r.ImagePath != "" {
						addFromPath(r.ImagePath)
					}
				}
			} else if b.Kind == BlockTable && b.Table != nil {
				for _, row := range b.Table.Rows {
					for _, cell := range row.Cells {
						collectBlockImages(cell.Blocks)
					}
				}
			}
		}
	}
	collectBlockImages(doc.Blocks)
	for _, noteBlks := range doc.Footnotes {
		collectBlockImages(noteBlks)
	}
	for _, noteBlks := range doc.Endnotes {
		collectBlockImages(noteBlks)
	}
	mediaFiles := pkg.listPrefix("word/media/")
	sortStrings(mediaFiles)
	for _, name := range mediaFiles {
		addFromPath(name)
	}
	for _, rel := range docRels {
		if strings.HasSuffix(rel.Type, "/image") && !strings.EqualFold(rel.TargetMode, "External") {
			addFromPath(rel.Target)
		}
	}

	return doc, nil
}

func loadSiblingRels(pkg docxPackage, partPath string) map[string]docxRel {
	dir := path.Dir(partPath)
	base := path.Base(partPath)
	relsPath := path.Join(dir, "_rels", base+".rels")
	if data, ok := pkg.read(relsPath); ok {
		return parseRelsBytes(data, dir)
	}
	return nil
}

func findRelTarget(rels map[string]docxRel, typeSuffix string) string {
	for _, r := range rels {
		if strings.HasSuffix(r.Type, typeSuffix) && !strings.EqualFold(r.TargetMode, "External") {
			return r.Target
		}
	}
	return ""
}

func parseOOXMLCoreProps(meta *Metadata, data []byte) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	var field string
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			field = t.Name.Local
		case xml.CharData:
			val := strings.TrimSpace(string(t))
			if val == "" || field == "" {
				continue
			}
			switch field {
			case "title":
				meta.Title = appendVal(meta.Title, val)
			case "creator":
				meta.Author = appendVal(meta.Author, val)
			case "description":
				meta.Description = appendVal(meta.Description, val)
			case "subject":
				meta.Subject = appendVal(meta.Subject, val)
			case "language":
				meta.Language = appendVal(meta.Language, val)
			case "created":
				meta.Created = appendVal(meta.Created, val)
			case "modified":
				meta.Modified = appendVal(meta.Modified, val)
			case "keywords":
				for _, kw := range strings.FieldsFunc(val, func(r rune) bool { return r == ',' || r == ';' }) {
					if trimmed := strings.TrimSpace(kw); trimmed != "" {
						meta.Keywords = append(meta.Keywords, trimmed)
					}
				}
			}
		case xml.EndElement:
			field = ""
		}
	}
}

func parseOOXMLAppProps(meta *Metadata, data []byte) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	var field string
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			field = t.Name.Local
		case xml.CharData:
			if field == "Application" {
				if val := strings.TrimSpace(string(t)); val != "" {
					meta.CreatorApp = val
				}
			}
		case xml.EndElement:
			field = ""
		}
	}
}

func appendVal(cur, add string) string {
	if cur == "" {
		return add
	}
	return cur + " " + add
}

func parseDocxNotesXML(doc *Document, theme *docxTheme, rels map[string]docxRel, data []byte, isEndnote bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		targetTag := "footnote"
		if isEndnote {
			targetTag = "endnote"
		}
		if se.Name.Local != targetTag {
			continue
		}
		noteType := strings.ToLower(attrVal(se.Attr, "type"))
		if noteType == "separator" || noteType == "continuationseparator" || noteType == "continuationnotice" {
			skipElement(dec)
			continue
		}
		id := attrVal(se.Attr, "id")
		blks := parseBlocksUntilEnd(dec, targetTag, theme, rels, false)
		if id != "" && len(blks) > 0 {
			if isEndnote {
				doc.Endnotes[id] = blks
			} else {
				doc.Footnotes[id] = blks
			}
		}
	}
}

func parseDocxStoryXML(data []byte, theme *docxTheme, rels map[string]docxRel, rootContainer string) ([]Block, error) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	for {
		tok, err := ctr.next()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("decode docx story: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if ok && se.Name.Local == rootContainer {
			sp := &docxStoryParser{
				dec:   ctr.dec,
				ctr:   ctr,
				theme: theme,
				rels:  rels,
			}
			return sp.readBlocks(rootContainer, 0), nil
		}
	}
	return nil, nil
}

type docxFieldFrame struct {
	instr     strings.Builder
	inInstr   bool
	inResult  bool
	hyperlink string
	isTOC     bool
}

type docxStoryParser struct {
	dec        *xml.Decoder
	ctr        *xmlTokenCounter
	theme      *docxTheme
	rels       map[string]docxRel
	inTOC      bool
	fields     []*docxFieldFrame
	altChoice  int
	storyDepth int
	xmlDepth   int
}

func (sp *docxStoryParser) nextToken() (xml.Token, error) {
	if sp.ctr == nil {
		sp.ctr = newBoundedXMLCounter(sp.dec)
	}
	return sp.ctr.next()
}

func parseBlocksUntilEnd(dec *xml.Decoder, endLocal string, theme *docxTheme, rels map[string]docxRel, inTOC bool) []Block {
	sp := &docxStoryParser{
		dec:   dec,
		ctr:   newBoundedXMLCounter(dec),
		theme: theme,
		rels:  rels,
		inTOC: inTOC,
	}
	return sp.readBlocks(endLocal, 0)
}

func (sp *docxStoryParser) readBlocks(endLocal string, tableDepth int) []Block {
	if sp.xmlDepth >= MaxXMLDepth {
		sp.skipCurrent(endLocal)
		return nil
	}
	sp.xmlDepth++
	defer func() { sp.xmlDepth-- }()

	var blocks []Block
	var pendingBookmarks []string
	type altBlockState struct {
		beforeCount int
		choiceDone  bool
	}
	var altStack []altBlockState
	for len(blocks) < MaxBlocks {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "bookmarkStart":
				if nm := attrVal(t.Attr, "name"); nm != "" && nm != "_GoBack" {
					pendingBookmarks = append(pendingBookmarks, nm)
				}
			case "p":
				p := sp.readParagraph()
				if p != nil {
					if len(pendingBookmarks) > 0 {
						p.Bookmarks = append(pendingBookmarks, p.Bookmarks...)
						pendingBookmarks = nil
					}
					blocks = append(blocks, NewParaBlock(p))
				}
			case "tbl":
				if tableDepth < MaxTableDepth {
					tbl := sp.readTable(tableDepth + 1)
					if tbl != nil && len(tbl.Rows) > 0 {
						blocks = append(blocks, NewTableBlock(tbl))
					}
				} else {
					skipElementBounded(sp.dec, sp.ctr)
				}
			case "sdt":
				// Structured Document Tag: inspect <w:sdtPr> for TOC gallery, then read <w:sdtContent>.
				sdtBlocks := sp.readSDT(tableDepth)
				blocks = append(blocks, sdtBlocks...)
			case "del", "moveFrom":
				skipElementBounded(sp.dec, sp.ctr)
			case "AlternateContent":
				altStack = append(altStack, altBlockState{beforeCount: len(blocks)})
			case "Choice":
				if len(altStack) > 0 {
					altStack[len(altStack)-1].beforeCount = len(blocks)
				}
			case "Fallback":
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceDone {
					skipElementBounded(sp.dec, sp.ctr)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Choice":
				if len(altStack) > 0 {
					top := &altStack[len(altStack)-1]
					top.choiceDone = len(blocks) > top.beforeCount
				}
			case "AlternateContent":
				if len(altStack) > 0 {
					altStack = altStack[:len(altStack)-1]
				}
			}
			if t.Name.Local == endLocal {
				return blocks
			}
		}
	}
	return blocks
}

func (sp *docxStoryParser) skipCurrent(_ string) {
	skipElementBounded(sp.dec, sp.ctr)
}

func (sp *docxStoryParser) readSDT(tableDepth int) []Block {
	isTOC := false
	var blocks []Block
	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sdtPr":
				if checkSDTIsTOC(sp.dec) {
					isTOC = true
				}
			case "sdtContent":
				prev := sp.inTOC
				if isTOC {
					sp.inTOC = true
				}
				blocks = sp.readBlocks("sdtContent", tableDepth)
				sp.inTOC = prev
			}
		case xml.EndElement:
			if t.Name.Local == "sdt" {
				return blocks
			}
		}
	}
	return blocks
}

func checkSDTIsTOC(dec *xml.Decoder) bool {
	isTOC := false
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "docPartGallery" {
				val := strings.ToLower(attrVal(t.Attr, "val"))
				if strings.Contains(val, "table of contents") || val == "toc" {
					isTOC = true
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	return isTOC
}

func (sp *docxStoryParser) currentFieldState() (inInstr bool, hyperlink string, inTOC bool) {
	if sp.inTOC {
		inTOC = true
	}
	for _, f := range sp.fields {
		if f.isTOC {
			inTOC = true
		}
		if f.inInstr && !f.inResult {
			inInstr = true
		}
		if f.inResult && f.hyperlink != "" {
			hyperlink = f.hyperlink
		}
	}
	return inInstr, hyperlink, inTOC
}

func (sp *docxStoryParser) readParagraph() *Paragraph {
	p := &Paragraph{InTOC: sp.inTOC}
	var linkStack []string

	currentLink := func() string {
		if len(linkStack) > 0 {
			return linkStack[len(linkStack)-1]
		}
		_, fLink, _ := sp.currentFieldState()
		return fLink
	}

	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "pPr":
				parseDocxPPrInto(sp.dec, sp.theme, &p.Props)
			case "del", "moveFrom", "delText", "sdtPr", "sdtEndPr", "pPrChange", "rPrChange", "permStart", "permEnd", "proofErr":
				skipElement(sp.dec)
			case "bookmarkStart":
				if nm := attrVal(t.Attr, "name"); nm != "" && nm != "_GoBack" {
					p.Bookmarks = append(p.Bookmarks, nm)
				}
			case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent":
				// Descend transparently into wrapper elements.
			case "hyperlink":
				href := ""
				if rID := attrVal(t.Attr, "id"); rID != "" && sp.rels != nil {
					if rel, ok := sp.rels[rID]; ok && rel.Target != "" {
						href = rel.Target
					}
				} else if anchor := attrVal(t.Attr, "anchor"); anchor != "" {
					href = "#" + anchor
				}
				linkStack = append(linkStack, href)
			case "fldSimple":
				instr := attrVal(t.Attr, "instr")
				href := parseFieldHyperlinkTarget(instr)
				if href != "" {
					linkStack = append(linkStack, href)
					sp.readSimpleFieldRuns(p, &linkStack, t.Name.Local)
					linkStack = linkStack[:len(linkStack)-1]
				} else {
					sp.readSimpleFieldRuns(p, &linkStack, t.Name.Local)
				}
			case "r":
				runs := sp.readRun(currentLink())
				_, _, fTOC := sp.currentFieldState()
				if fTOC {
					p.InTOC = true
				}
				p.Runs = append(p.Runs, runs...)
			case "oMath", "oMathPara":
				if mathTxt := readMathText(sp.dec, t.Name.Local); mathTxt != "" {
					p.Runs = append(p.Runs, Run{Text: mathTxt})
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "hyperlink":
				if len(linkStack) > 0 {
					linkStack = linkStack[:len(linkStack)-1]
				}
			case "p":
				_, _, fTOC := sp.currentFieldState()
				if fTOC {
					p.InTOC = true
				}
				return p
			}
		}
	}
	return p
}

func (sp *docxStoryParser) readSimpleFieldRuns(p *Paragraph, linkStack *[]string, endLocal string) {
	href := ""
	if len(*linkStack) > 0 {
		href = (*linkStack)[len(*linkStack)-1]
	}
	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "r":
				p.Runs = append(p.Runs, sp.readRun(href)...)
			case "del":
				skipElement(sp.dec)
			}
		case xml.EndElement:
			if t.Name.Local == endLocal {
				return
			}
		}
	}
}

func (sp *docxStoryParser) readRun(inheritedLink string) []Run {
	var rPr CharProps
	var runs []Run
	var curText strings.Builder
	var curFieldInstr strings.Builder
	inT := false
	inInstrText := false
	type altRunState struct {
		beforeRuns int
		beforeText int
		choiceDone bool
	}
	var altStack []altRunState

	flushText := func() {
		if curText.Len() == 0 {
			return
		}
		inInstr, _, _ := sp.currentFieldState()
		if !inInstr {
			runs = append(runs, Run{
				Props:     rPr,
				Text:      curText.String(),
				Hyperlink: inheritedLink,
			})
		}
		curText.Reset()
	}

	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rPr":
				parseDocxRPrInto(sp.dec, sp.theme, &rPr)
			case "rPrChange":
				skipElement(sp.dec)
			case "AlternateContent":
				altStack = append(altStack, altRunState{beforeRuns: len(runs), beforeText: curText.Len()})
			case "Choice":
				if len(altStack) > 0 {
					altStack[len(altStack)-1].beforeRuns = len(runs)
					altStack[len(altStack)-1].beforeText = curText.Len()
				}
			case "Fallback":
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceDone {
					skipElement(sp.dec)
				}
			case "fldChar":
				ftype := strings.ToLower(attrVal(t.Attr, "fldCharType"))
				switch ftype {
				case "begin":
					flushText()
					if len(sp.fields) < MaxFieldDepth {
						sp.fields = append(sp.fields, &docxFieldFrame{inInstr: true})
					}
				case "separate":
					flushText()
					if len(sp.fields) > 0 {
						top := sp.fields[len(sp.fields)-1]
						top.inInstr = false
						top.inResult = true
						instr := top.instr.String()
						top.hyperlink = parseFieldHyperlinkTarget(instr)
						if isTOCFieldInstr(instr) {
							top.isTOC = true
						}
					}
				case "end":
					flushText()
					if len(sp.fields) > 0 {
						sp.fields = sp.fields[:len(sp.fields)-1]
					}
				}
			case "instrText":
				inInstrText = true
				curFieldInstr.Reset()
			case "t":
				inT = true
			case "delText", "delInstrText":
				skipElement(sp.dec)
			case "tab":
				flushText()
				inInstr, _, _ := sp.currentFieldState()
				if !inInstr {
					runs = append(runs, Run{Props: rPr, IsTab: true, Hyperlink: inheritedLink})
				}
			case "br":
				flushText()
				inInstr, _, _ := sp.currentFieldState()
				if !inInstr {
					if strings.EqualFold(attrVal(t.Attr, "type"), "page") {
						runs = append(runs, Run{Props: rPr, IsPageBreak: true})
					} else {
						runs = append(runs, Run{Props: rPr, IsLineBreak: true})
					}
				}
			case "lastRenderedPageBreak":
				flushText()
				runs = append(runs, Run{Props: rPr, IsSoftPageBreak: true})
			case "cr":
				flushText()
				inInstr, _, _ := sp.currentFieldState()
				if !inInstr {
					runs = append(runs, Run{Props: rPr, IsLineBreak: true})
				}
			case "noBreakHyphen":
				curText.WriteRune('\u2011')
			case "softHyphen":
				// omit optional hyphen
			case "sym":
				flushText()
				if chHex := attrVal(t.Attr, "char"); chHex != "" {
					if code, err := strconv.ParseUint(chHex, 16, 32); err == nil {
						r := BulletRune(rune(code))
						if r != 0 {
							curText.WriteRune(r)
						}
					}
				}
			case "footnoteReference":
				flushText()
				if id := attrVal(t.Attr, "id"); id != "" {
					runs = append(runs, Run{Props: rPr, FootnoteID: id})
				}
			case "endnoteReference":
				flushText()
				if id := attrVal(t.Attr, "id"); id != "" {
					runs = append(runs, Run{Props: rPr, EndnoteID: id})
				}
			case "drawing", "pict":
				flushText()
				imgRuns := sp.readDrawingOrPict(t.Name.Local, rPr, inheritedLink)
				runs = append(runs, imgRuns...)
			}
		case xml.CharData:
			if inT {
				curText.Write(t)
			} else if inInstrText && len(sp.fields) > 0 {
				curFieldInstr.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "instrText":
				inInstrText = false
				if len(sp.fields) > 0 {
					sp.fields[len(sp.fields)-1].instr.WriteString(curFieldInstr.String())
				}
				curFieldInstr.Reset()
			case "Choice":
				if len(altStack) > 0 {
					top := &altStack[len(altStack)-1]
					top.choiceDone = len(runs) > top.beforeRuns || curText.Len() > top.beforeText
				}
			case "AlternateContent":
				if len(altStack) > 0 {
					altStack = altStack[:len(altStack)-1]
				}
			case "r":
				flushText()
				return runs
			}
		}
	}
	flushText()
	return runs
}

func (sp *docxStoryParser) readDrawingOrPict(endLocal string, rPr CharProps, inheritedLink string) []Run {
	var runs []Run
	var altText string
	var rIDs []string
	seen := make(map[string]bool)
	isLineGeom := false
	var lineCX, lineCY int64 = 0, -1

	altChoiceSeen := false
	txbxChoiceDone := false

	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "AlternateContent":
				altChoiceSeen = false
				txbxChoiceDone = false
			case "Choice":
				altChoiceSeen = true
			case "docPr":
				if altText == "" {
					altText = attrVal(t.Attr, "descr")
					if altText == "" {
						altText = attrVal(t.Attr, "title")
					}
				}
			case "extent", "ext":
				if cxStr := attrVal(t.Attr, "cx"); cxStr != "" {
					if cx, ok := strconv.ParseInt(cxStr, 10, 64); ok == nil && cx > 0 {
						lineCX = cx
						if cy, okY := strconv.ParseInt(attrVal(t.Attr, "cy"), 10, 64); okY == nil {
							lineCY = cy
						} else {
							lineCY = 0
						}
					}
				}
			case "prstGeom":
				if strings.EqualFold(attrVal(t.Attr, "prst"), "line") {
					isLineGeom = true
				}
			case "blip":
				if rID := attrVal(t.Attr, "embed"); rID != "" && !seen[rID] {
					seen[rID] = true
					rIDs = append(rIDs, rID)
				} else if rID := attrVal(t.Attr, "link"); rID != "" && !seen[rID] {
					seen[rID] = true
					rIDs = append(rIDs, rID)
				}
			case "imagedata":
				if rID := attrVal(t.Attr, "id"); rID != "" && !seen[rID] {
					seen[rID] = true
					rIDs = append(rIDs, rID)
				}
			case "txbxContent":
				if sp.storyDepth < 4 {
					sp.storyDepth++
					boxBlocks := sp.readBlocks("txbxContent", 0)
					sp.storyDepth--
					if altChoiceSeen {
						txbxChoiceDone = true
					}
					for bi, bb := range boxBlocks {
						if bb.Kind == BlockParagraph && bb.Paragraph != nil {
							if bi > 0 && len(runs) > 0 {
								runs = append(runs, Run{Props: rPr, IsLineBreak: true})
							}
							runs = append(runs, bb.Paragraph.Runs...)
						} else if bb.Kind == BlockTable && bb.Table != nil {
							for _, row := range bb.Table.Rows {
								for _, cell := range row.Cells {
									for _, cb := range cell.Blocks {
										if cb.Kind == BlockParagraph && cb.Paragraph != nil {
											if len(runs) > 0 {
												runs = append(runs, Run{Props: rPr, IsLineBreak: true})
											}
											runs = append(runs, cb.Paragraph.Runs...)
										}
									}
								}
							}
						}
					}
				} else {
					skipElement(sp.dec)
				}
			case "Fallback":
				if len(rIDs) > 0 || txbxChoiceDone || isLineGeom {
					skipElement(sp.dec)
				}
			}
		case xml.EndElement:
			if t.Name.Local == endLocal {
				for _, id := range rIDs {
					if rel, ok := sp.rels[id]; ok && rel.Target != "" {
						runs = append(runs, Run{
							Props:     rPr,
							ImagePath: rel.Target,
							ImageAlt:  altText,
							Hyperlink: inheritedLink,
						})
					}
				}
				if len(rIDs) == 0 && len(runs) == 0 && isLineGeom && lineCX > 0 && lineCY >= 0 && lineCY <= 25400 {
					runs = append(runs, Run{Props: rPr, IsRule: true})
				}
				return runs
			}
		}
	}
	return runs
}

func (sp *docxStoryParser) readTable(tableDepth int) *Table {
	tbl := &Table{}
	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblPr":
				sp.readTableProps(tbl)
			case "tr":
				row := sp.readTableRow(tableDepth)
				if len(row.Cells) > 0 {
					tbl.Rows = append(tbl.Rows, row)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tbl" {
				return tbl
			}
		}
	}
	return tbl
}

func (sp *docxStoryParser) readTableProps(tbl *Table) {
	depth := 1
	inTblBorders := false
	for depth > 0 {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tblPrChange":
				skipElement(sp.dec)
				depth--
			case "tblStyle":
				tbl.StyleID = attrVal(t.Attr, "val")
			case "tblBorders":
				inTblBorders = true
			case "shd":
				if !inTblBorders {
					if hex := resolveDocxShdHex(t.Attr, sp.theme); hex != "" {
						tbl.ShadingHex = hex
					}
				}
			case "tblLook":
				tbl.Look.HasLook = true
				if vStr := attrVal(t.Attr, "val"); vStr != "" {
					if bits, err := strconv.ParseUint(vStr, 16, 32); err == nil {
						tbl.Look.FirstRow = bits&0x0020 != 0
						tbl.Look.LastRow = bits&0x0040 != 0
						tbl.Look.FirstCol = bits&0x0080 != 0
						tbl.Look.LastCol = bits&0x0100 != 0
						tbl.Look.NoHBand = bits&0x0200 != 0
						tbl.Look.NoVBand = bits&0x0400 != 0
					}
				}
				if v := attrVal(t.Attr, "firstRow"); v != "" {
					tbl.Look.FirstRow = v == "1" || strings.EqualFold(v, "true")
				}
				if v := attrVal(t.Attr, "lastRow"); v != "" {
					tbl.Look.LastRow = v == "1" || strings.EqualFold(v, "true")
				}
				if v := attrVal(t.Attr, "firstColumn"); v != "" {
					tbl.Look.FirstCol = v == "1" || strings.EqualFold(v, "true")
				}
				if v := attrVal(t.Attr, "lastColumn"); v != "" {
					tbl.Look.LastCol = v == "1" || strings.EqualFold(v, "true")
				}
				if v := attrVal(t.Attr, "noHBand"); v != "" {
					tbl.Look.NoHBand = v == "1" || strings.EqualFold(v, "true")
				}
				if v := attrVal(t.Attr, "noVBand"); v != "" {
					tbl.Look.NoVBand = v == "1" || strings.EqualFold(v, "true")
				}
			case "jc":
				switch strings.ToLower(attrVal(t.Attr, "val")) {
				case "center":
					tbl.Align = AlignCenter
				case "right", "end":
					tbl.Align = AlignRight
				case "left", "start":
					tbl.Align = AlignLeft
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tblBorders" {
				inTblBorders = false
			}
			depth--
		}
	}
}

func (sp *docxStoryParser) readTableRow(tableDepth int) TableRow {
	var row TableRow
	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "trPr":
				depth := 1
				for depth > 0 {
					tok2, err2 := sp.nextToken()
					if err2 != nil {
						break
					}
					switch t2 := tok2.(type) {
					case xml.StartElement:
						depth++
						switch t2.Name.Local {
						case "trPrChange":
							skipElement(sp.dec)
							depth--
						case "tblHeader":
							if parseOOXMLBool(t2.Attr) != TriFalse {
								row.IsHeader = true
							}
						case "cnfStyle":
							row.CnfStyle = attrVal(t2.Attr, "val")
						}
					case xml.EndElement:
						depth--
					}
				}
			case "tc":
				if len(row.Cells) < MaxTableCols {
					row.Cells = append(row.Cells, sp.readTableCell(tableDepth))
				} else {
					skipElement(sp.dec)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tr" {
				return row
			}
		}
	}
	return row
}

func (sp *docxStoryParser) readTableCell(tableDepth int) TableCell {
	cell := TableCell{ColSpan: 1}
	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tcPr":
				sp.readTableCellProps(&cell)
			case "p":
				p := sp.readParagraph()
				if p != nil {
					cell.Blocks = append(cell.Blocks, NewParaBlock(p))
				}
			case "tbl":
				if tableDepth < MaxTableDepth {
					nested := sp.readTable(tableDepth + 1)
					if nested != nil && len(nested.Rows) > 0 {
						cell.Blocks = append(cell.Blocks, NewTableBlock(nested))
					}
				} else {
					skipElement(sp.dec)
				}
			case "sdt":
				cell.Blocks = append(cell.Blocks, sp.readSDT(tableDepth)...)
			}
		case xml.EndElement:
			if t.Name.Local == "tc" {
				return cell
			}
		}
	}
	return cell
}

func (sp *docxStoryParser) readTableCellProps(cell *TableCell) {
	depth := 1
	inTcBorders := false
	for depth > 0 {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tcPrChange":
				skipElement(sp.dec)
				depth--
			case "cnfStyle":
				cell.CnfStyle = attrVal(t.Attr, "val")
			case "gridSpan":
				if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && v >= 1 && v <= MaxTableCols {
					cell.ColSpan = v
				}
			case "vMerge":
				v := strings.ToLower(attrVal(t.Attr, "val"))
				if v == "restart" {
					cell.VMerge = "restart"
				} else {
					cell.VMerge = "continue"
				}
			case "vAlign":
				cell.VAlign = parseTableCellVAlign(attrVal(t.Attr, "val"))
			case "tcBorders":
				inTcBorders = true
			case "shd":
				if !inTcBorders {
					if hex := resolveDocxShdHex(t.Attr, sp.theme); hex != "" {
						cell.ShadingHex = hex
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tcBorders" {
				inTcBorders = false
			}
			depth--
		}
	}
}

func readMathText(dec *xml.Decoder, endLocal string) string {
	return readMathNode(dec, endLocal, nil, 0)
}

func readMathNode(dec *xml.Decoder, endLocal string, attrs []xml.Attr, nest int) string {
	if nest > 32 {
		skipElement(dec)
		return ""
	}
	var b strings.Builder
	var numStr, denStr, baseStr, supStr, subStr, degStr string
	begChr, endChr := "(", ")"
	naryChr := ""
	inMT := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			ln := t.Name.Local
			switch ln {
			case "t":
				inMT = true
			case "fPr", "sSupPr", "sSubPr", "sSubSupPr", "radPr", "dPr", "naryPr", "rPr", "ctrlPr":
				readMathProps(dec, ln, &begChr, &endChr, &naryChr)
			case "f", "sSup", "sSub", "sSubSup", "rad", "d", "nary":
				b.WriteString(readMathNode(dec, ln, t.Attr, nest+1))
			case "num":
				numStr = readMathNode(dec, "num", t.Attr, nest+1)
			case "den":
				denStr = readMathNode(dec, "den", t.Attr, nest+1)
			case "e":
				child := readMathNode(dec, "e", t.Attr, nest+1)
				if endLocal == "sSup" || endLocal == "sSub" || endLocal == "sSubSup" || endLocal == "rad" || endLocal == "nary" {
					baseStr += child
				} else {
					b.WriteString(child)
				}
			case "sup":
				supStr = readMathNode(dec, "sup", t.Attr, nest+1)
			case "sub":
				subStr = readMathNode(dec, "sub", t.Attr, nest+1)
			case "deg":
				degStr = readMathNode(dec, "deg", t.Attr, nest+1)
			}
		case xml.CharData:
			if inMT {
				b.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inMT = false
			}
			if t.Name.Local == endLocal {
				switch endLocal {
				case "f":
					if numStr != "" || denStr != "" {
						return numStr + "/" + denStr
					}
				case "sSup":
					if supStr != "" {
						return baseStr + "^" + supStr
					}
					return baseStr
				case "sSub":
					if subStr != "" {
						return baseStr + "_" + subStr
					}
					return baseStr
				case "sSubSup":
					out := baseStr
					if subStr != "" {
						out += "_" + subStr
					}
					if supStr != "" {
						out += "^" + supStr
					}
					return out
				case "rad":
					if degStr != "" {
						return degStr + "√(" + baseStr + ")"
					}
					return "√(" + baseStr + ")"
				case "d":
					return begChr + b.String() + endChr
				case "nary":
					out := naryChr
					if subStr != "" {
						out += "_" + subStr
					}
					if supStr != "" {
						out += "^" + supStr
					}
					return out + baseStr
				}
				return b.String()
			}
		}
	}
	return b.String()
}

func readMathProps(dec *xml.Decoder, endLocal string, begChr, endChr, naryChr *string) {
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
			case "begChr":
				if v := attrVal(t.Attr, "val"); v != "" {
					*begChr = v
				}
			case "endChr":
				if v := attrVal(t.Attr, "val"); v != "" {
					*endChr = v
				}
			case "chr":
				if v := attrVal(t.Attr, "val"); v != "" {
					*naryChr = v
				}
			}
		case xml.EndElement:
			depth--
		}
	}
}

func skipElement(dec *xml.Decoder) {
	skipElementBounded(dec, nil)
}

func parseFieldHyperlinkTarget(instr string) string {
	trimmed := strings.TrimSpace(instr)
	upper := strings.ToUpper(trimmed)
	if !strings.HasPrefix(upper, "HYPERLINK") {
		return ""
	}
	rest := strings.TrimSpace(trimmed[len("HYPERLINK"):])
	var urlTarget, anchor string
	for rest != "" {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(rest), `\l`) && (len(rest) == 2 || rest[2] == ' ' || rest[2] == '\t' || rest[2] == '"') {
			rest = strings.TrimSpace(rest[2:])
			anchor = extractFirstQuotedOrWord(rest)
			rest = advanceAfterFieldArg(rest)
			continue
		}
		if strings.HasPrefix(rest, `\`) {
			// Skip other switches like \o "tooltip" or \t "_blank"
			rest = advanceAfterFieldArg(rest)
			if len(rest) > 0 && !strings.HasPrefix(rest, `\`) {
				rest = advanceAfterFieldArg(rest)
			}
			continue
		}
		tok := extractFirstQuotedOrWord(rest)
		if urlTarget == "" && tok != "" {
			urlTarget = tok
		}
		rest = advanceAfterFieldArg(rest)
	}
	if anchor != "" {
		anchor = strings.TrimPrefix(anchor, "#")
		if urlTarget != "" {
			if strings.Contains(urlTarget, "#") {
				return urlTarget
			}
			return urlTarget + "#" + anchor
		}
		return "#" + anchor
	}
	return urlTarget
}

func advanceAfterFieldArg(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		if idx := strings.IndexByte(s[1:], '"'); idx >= 0 {
			return strings.TrimSpace(s[idx+2:])
		}
		return ""
	}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return strings.TrimSpace(s[i:])
		}
	}
	return ""
}

func extractFirstQuotedOrWord(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		if idx := strings.IndexByte(s[1:], '"'); idx >= 0 {
			return s[1 : 1+idx]
		}
	}
	fields := strings.Fields(s)
	if len(fields) > 0 {
		return strings.Trim(fields[0], `"`)
	}
	return ""
}

func isTOCFieldInstr(instr string) bool {
	fields := strings.Fields(strings.ToUpper(strings.TrimSpace(instr)))
	if len(fields) == 0 {
		return false
	}
	return fields[0] == "TOC" || strings.HasPrefix(fields[0], "PAGEREF")
}

// parseWordML2003 handles Word 2003 XML (<w:wordDocument>) documents.
func parseWordML2003(data []byte) (*Document, error) {
	doc := NewDocument(FormatWordML)
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	var field string
	var curStyle *Style
	var inDocPr bool

	for {
		tok, err := ctr.next()
		if err != nil {
			if err != io.EOF {
				return nil, fmt.Errorf("decode wordml: %w", err)
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "DocumentProperties":
				inDocPr = true
			case "Title", "Author", "Subject", "Description", "Keywords":
				if inDocPr {
					field = t.Name.Local
				}
			case "style":
				curStyle = &Style{
					ID:        attrVal(t.Attr, "styleId"),
					Type:      attrVal(t.Attr, "type"),
					IsDefault: attrVal(t.Attr, "default") == "on" || attrVal(t.Attr, "default") == "1",
				}
			case "name":
				if curStyle != nil {
					curStyle.Name = attrVal(t.Attr, "val")
				}
			case "basedOn":
				if curStyle != nil {
					curStyle.BasedOn = attrVal(t.Attr, "val")
				}
			case "pPr":
				if curStyle != nil {
					parseDocxPPrInto(dec, nil, &curStyle.Para)
				}
			case "rPr":
				if curStyle != nil {
					parseDocxRPrInto(dec, nil, &curStyle.Char)
				}
			case "body":
				doc.Blocks = parseBlocksUntilEnd(dec, "body", nil, nil, false)
			}
		case xml.CharData:
			if inDocPr && field != "" {
				val := strings.TrimSpace(string(t))
				if val != "" {
					switch field {
					case "Title":
						doc.Metadata.Title = appendVal(doc.Metadata.Title, val)
					case "Author":
						doc.Metadata.Author = appendVal(doc.Metadata.Author, val)
					case "Subject":
						doc.Metadata.Subject = appendVal(doc.Metadata.Subject, val)
					case "Description":
						doc.Metadata.Description = appendVal(doc.Metadata.Description, val)
					case "Keywords":
						doc.Metadata.Keywords = append(doc.Metadata.Keywords, val)
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "DocumentProperties":
				inDocPr = false
			case "Title", "Author", "Subject", "Description", "Keywords":
				field = ""
			case "style":
				if curStyle != nil {
					doc.AddStyle(curStyle)
					curStyle = nil
				}
			}
		}
	}
	return doc, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		cur := s[i]
		j := i - 1
		for j >= 0 && s[j] > cur {
			s[j+1] = s[j]
			j--
		}
		s[j+1] = cur
	}
}
