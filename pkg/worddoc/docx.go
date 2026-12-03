package worddoc

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"slices"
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
	blocks, err := parseDocxStoryXML(doc, data, newDocxTheme(), nil, "body")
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

	// Comments & CommentsExtended.
	var commentParaIDs map[string]string
	cmPath := findRelTarget(docRels, "/comments")
	if cmPath == "" {
		if _, ok := pkg.read("word/comments.xml"); ok {
			cmPath = "word/comments.xml"
		}
	}
	if cmPath != "" {
		if cmData, ok := pkg.read(cmPath); ok {
			cmRels := loadSiblingRels(pkg, cmPath)
			commentParaIDs = parseDocxCommentsXML(doc, theme, cmRels, cmData)
		}
	}
	cmExPath := findRelTarget(docRels, "/commentsExtended")
	if cmExPath == "" {
		if _, ok := pkg.read("word/commentsExtended.xml"); ok {
			cmExPath = "word/commentsExtended.xml"
		}
	}
	if cmExPath != "" && len(commentParaIDs) > 0 {
		if cmExData, ok := pkg.read(cmExPath); ok {
			applyDocxCommentsExtended(doc, cmExData, commentParaIDs)
		}
	}

	// Main document body.
	docData, ok := pkg.read(mainPath)
	if !ok {
		return nil, fmt.Errorf("docx missing main document part %q", mainPath)
	}
	parseDocxSectionsHF(pkg, doc, theme, docRels, docData)
	blocks, err := parseDocxStoryXMLWithPkg(doc, docData, theme, docRels, "body", pkg)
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
			} else if b.Kind == BlockTextBox && b.TextBox != nil {
				collectBlockImages(b.TextBox.Blocks)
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
	for _, cm := range doc.Comments {
		if cm != nil {
			collectBlockImages(cm.Blocks)
		}
	}
	for _, tbBlks := range doc.TextBoxes {
		collectBlockImages(tbBlks)
	}
	for _, hfs := range doc.Headers {
		collectBlockImages(hfs.Default)
		collectBlockImages(hfs.First)
		collectBlockImages(hfs.Even)
	}
	for _, hfs := range doc.Footers {
		collectBlockImages(hfs.Default)
		collectBlockImages(hfs.First)
		collectBlockImages(hfs.Even)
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
		blks := parseBlocksUntilEnd(doc, dec, targetTag, theme, rels, false)
		if id != "" && len(blks) > 0 {
			if isEndnote {
				doc.Endnotes[id] = blks
			} else {
				doc.Footnotes[id] = blks
			}
		}
	}
}

func parseDocxCommentsXML(doc *Document, theme *docxTheme, rels map[string]docxRel, data []byte) map[string]string {
	paraToComment := make(map[string]string)
	dec := xml.NewDecoder(bytes.NewReader(data))
	ctr := newBoundedXMLCounter(dec)
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "comment" {
			continue
		}
		id := attrVal(se.Attr, "id")
		author := attrVal(se.Attr, "author")
		initials := attrVal(se.Attr, "initials")
		date := attrVal(se.Attr, "date")
		blks := parseBlocksUntilEnd(doc, dec, "comment", theme, rels, false)
		if id == "" {
			continue
		}
		doc.AddComment(&Comment{
			ID:       id,
			Author:   author,
			Initials: initials,
			Date:     date,
			Blocks:   blks,
		})
		// Record last paragraph paraId if present inside raw attributes on sub-scan below.
	}
	// Quick lightweight scan of <w:p w14:paraId="..."> inside each <w:comment w:id="..."> for threading
	dec2 := xml.NewDecoder(bytes.NewReader(data))
	ctr2 := newBoundedXMLCounter(dec2)
	var curCID string
	for {
		tok, err := ctr2.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "comment" {
				curCID = attrVal(t.Attr, "id")
			} else if t.Name.Local == "p" && curCID != "" {
				if pid := attrVal(t.Attr, "paraId"); pid != "" {
					paraToComment[pid] = curCID
				}
			}
		case xml.EndElement:
			if t.Name.Local == "comment" {
				curCID = ""
			}
		}
	}
	return paraToComment
}

func applyDocxCommentsExtended(doc *Document, data []byte, paraToComment map[string]string) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(data)))
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "commentEx" {
			continue
		}
		pid := attrVal(se.Attr, "paraId")
		cid := paraToComment[pid]
		if cid == "" {
			continue
		}
		c := doc.Comments[cid]
		if c == nil {
			continue
		}
		if pParent := attrVal(se.Attr, "paraIdParent"); pParent != "" {
			if pcid := paraToComment[pParent]; pcid != "" {
				c.ParentID = pcid
			}
		}
		if done := strings.ToLower(attrVal(se.Attr, "done")); done == "1" || done == "true" {
			c.Resolved = true
		}
	}
}

func parseDocxSectionsHF(pkg docxPackage, doc *Document, theme *docxTheme, docRels map[string]docxRel, docData []byte) {
	ctr := newBoundedXMLCounter(xml.NewDecoder(bytes.NewReader(docData)))
	hfCache := make(map[string][]Block)
	loadHF := func(rID string, rootTag string) []Block {
		rel, ok := docRels[rID]
		if !ok || rel.Target == "" || strings.EqualFold(rel.TargetMode, "External") {
			return nil
		}
		if cached, hit := hfCache[rel.Target]; hit {
			return cached
		}
		raw, okR := pkg.read(rel.Target)
		if !okR {
			hfCache[rel.Target] = nil
			return nil
		}
		subRels := loadSiblingRels(pkg, rel.Target)
		blks, _ := parseDocxStoryXML(doc, raw, theme, subRels, rootTag)
		hfCache[rel.Target] = blks
		return blks
	}

	var curHdr HeaderFooterSet
	var curFtr HeaderFooterSet
	var curPgNumStart *int
	curTitlePg := false
	hasHF := false
	flushSection := func() {
		doc.SectionLayouts = append(doc.SectionLayouts, SectionLayout{
			Header:     curHdr,
			Footer:     curFtr,
			PgNumStart: curPgNumStart,
			TitlePg:    curTitlePg,
		})
		if hasHF {
			doc.Headers = append(doc.Headers, curHdr)
			doc.Footers = append(doc.Footers, curFtr)
		}
		curHdr = HeaderFooterSet{}
		curFtr = HeaderFooterSet{}
		curPgNumStart = nil
		curTitlePg = false
		hasHF = false
	}

	inSectPr := false
	pgW, pgH, marT, marR, marB, marL := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
	for {
		tok, err := ctr.next()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sectPr":
				inSectPr = true
				pgW, pgH, marT, marR, marB, marL = 0, 0, 0, 0, 0, 0
				curPgNumStart = nil
				curTitlePg = false
			case "titlePg":
				if inSectPr {
					curTitlePg = true
				}
			case "pgNumType":
				if inSectPr {
					if v := attrVal(t.Attr, "start"); v != "" {
						if n, convErr := strconv.Atoi(v); convErr == nil && n >= 0 {
							curPgNumStart = intPtr(n)
						}
					}
				}
			case "pgSz":
				if inSectPr {
					if v, ok := twipsAttr(t.Attr, "w"); ok && v > 0 {
						pgW = v
					}
					if v, ok := twipsAttr(t.Attr, "h"); ok && v > 0 {
						pgH = v
					}
				}
			case "pgMar":
				if inSectPr {
					if v, ok := twipsAttr(t.Attr, "top"); ok && v >= 0 {
						marT = v
					}
					if v, ok := twipsAttr(t.Attr, "right"); ok && v >= 0 {
						marR = v
					}
					if v, ok := twipsAttr(t.Attr, "bottom"); ok && v >= 0 {
						marB = v
					}
					if v, ok := twipsAttr(t.Attr, "left"); ok && v >= 0 {
						marL = v
					}
				}
			case "headerReference":
				if inSectPr {
					typ := strings.ToLower(attrVal(t.Attr, "type"))
					rid := attrVal(t.Attr, "id")
					blks := loadHF(rid, "hdr")
					if len(blks) > 0 {
						hasHF = true
						switch typ {
						case "first":
							curHdr.First = blks
						case "even":
							curHdr.Even = blks
						default:
							curHdr.Default = blks
						}
					}
				}
			case "footerReference":
				if inSectPr {
					typ := strings.ToLower(attrVal(t.Attr, "type"))
					rid := attrVal(t.Attr, "id")
					blks := loadHF(rid, "ftr")
					if len(blks) > 0 {
						hasHF = true
						switch typ {
						case "first":
							curFtr.First = blks
						case "even":
							curFtr.Even = blks
						default:
							curFtr.Default = blks
						}
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "sectPr" {
				if pgW > 0 {
					cw := pgW - marL - marR
					if cw > 72 && doc.ContentWidthPt == 0 {
						doc.PageWidthPt = pgW
						doc.PageHeightPt = pgH
						doc.MarginTopPt = marT
						doc.MarginRightPt = marR
						doc.MarginBottomPt = marB
						doc.MarginLeftPt = marL
						doc.ContentWidthPt = cw
					}
				}
				inSectPr = false
				flushSection()
			}
		}
	}
}

func parseDocxStoryXML(doc *Document, data []byte, theme *docxTheme, rels map[string]docxRel, rootContainer string) ([]Block, error) {
	return parseDocxStoryXMLWithPkg(doc, data, theme, rels, rootContainer, nil)
}

func parseDocxStoryXMLWithPkg(doc *Document, data []byte, theme *docxTheme, rels map[string]docxRel, rootContainer string, pkg docxPackage) ([]Block, error) {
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
				dec:           ctr.dec,
				ctr:           ctr,
				doc:           doc,
				theme:         theme,
				rels:          rels,
				pkg:           pkg,
				trackSect:     rootContainer == "body",
				commentsEnded: make(map[string]bool),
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
	fieldType string
	isTOC     bool
}

type docxStoryParser struct {
	dec           *xml.Decoder
	ctr           *xmlTokenCounter
	doc           *Document
	theme         *docxTheme
	rels          map[string]docxRel
	pkg           docxPackage
	inTOC         bool
	wordSect      int
	trackSect     bool
	fields        []*docxFieldFrame
	altChoice     int
	storyDepth    int
	xmlDepth      int
	commentsEnded map[string]bool
}

func (sp *docxStoryParser) nextToken() (xml.Token, error) {
	if sp.ctr == nil {
		sp.ctr = newBoundedXMLCounter(sp.dec)
	}
	return sp.ctr.next()
}

func parseBlocksUntilEnd(doc *Document, dec *xml.Decoder, endLocal string, theme *docxTheme, rels map[string]docxRel, inTOC bool) []Block {
	sp := &docxStoryParser{
		dec:           dec,
		ctr:           newBoundedXMLCounter(dec),
		doc:           doc,
		theme:         theme,
		rels:          rels,
		inTOC:         inTOC,
		commentsEnded: make(map[string]bool),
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
					blk := NewParaBlock(p)
					if sp.trackSect && tableDepth == 0 {
						blk.WordSection = sp.wordSect
						if p.WordSectionEnd {
							sp.wordSect++
						}
					}
					blocks = append(blocks, blk)
				}
			case "tbl":
				if tableDepth < MaxTableDepth {
					tbl := sp.readTable(tableDepth + 1)
					if tbl != nil && len(tbl.Rows) > 0 {
						blk := NewTableBlock(tbl)
						if sp.trackSect && tableDepth == 0 {
							blk.WordSection = sp.wordSect
						}
						blocks = append(blocks, blk)
					}
				} else {
					skipElementBounded(sp.dec, sp.ctr)
				}
			case "sdt":
				// Structured Document Tag: inspect <w:sdtPr> for TOC gallery, then read <w:sdtContent>.
				sdtBlocks := sp.readSDT(tableDepth)
				if sp.trackSect && tableDepth == 0 {
					for i := range sdtBlocks {
						sdtBlocks[i].WordSection = sp.wordSect
						if sdtBlocks[i].Paragraph != nil && sdtBlocks[i].Paragraph.WordSectionEnd {
							sp.wordSect++
						}
					}
				}
				blocks = append(blocks, sdtBlocks...)
			case "altChunk":
				if rid := attrVal(t.Attr, "id"); rid != "" && sp.rels != nil && sp.pkg != nil {
					if rel, ok := sp.rels[rid]; ok && rel.Target != "" {
						if chunkData, okRead := sp.pkg.read(rel.Target); okRead {
							blocks = append(blocks, parseDocxAltChunkBlocks(chunkData)...)
						}
					}
				}
				skipElementBounded(sp.dec, sp.ctr)
			case "del", "moveFrom":
				skipElementBounded(sp.dec, sp.ctr)
			case "AlternateContent":
				altStack = append(altStack, altBlockState{beforeCount: len(blocks)})
			case "Choice":
				if len(altStack) > 0 && !altStack[len(altStack)-1].choiceDone && docxRequiresSupported(t.Attr) {
					altStack[len(altStack)-1].beforeCount = len(blocks)
				} else {
					skipElementBounded(sp.dec, sp.ctr)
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

func docxRequiresSupported(attrs []xml.Attr) bool {
	req := attrVal(attrs, "Requires")
	for _, prefix := range strings.Fields(req) {
		switch prefix {
		case "wps", "wpg", "wpc", "wpi", "w14", "w15", "wp14", "a14",
			"w16se", "w16cid", "w16", "w16cex", "w16sdtdh", "v", "m":
		default:
			return false
		}
	}
	return true
}

func (sp *docxStoryParser) skipCurrent(_ string) {
	skipElementBounded(sp.dec, sp.ctr)
}

func (sp *docxStoryParser) readSDT(tableDepth int) []Block {
	isTOC := false
	showingPlcHdr := false
	isCheckbox := false
	checked := false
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
				isTOC, showingPlcHdr, isCheckbox, checked = checkSDTPr(sp.dec)
			case "sdtContent":
				if showingPlcHdr {
					skipElementBounded(sp.dec, sp.ctr)
					continue
				}
				prev := sp.inTOC
				if isTOC {
					sp.inTOC = true
				}
				blocks = sp.readBlocks("sdtContent", tableDepth)
				sp.inTOC = prev
				if isCheckbox {
					sym := "☐"
					if checked {
						sym = "☑"
					}
					if len(blocks) == 0 {
						blocks = append(blocks, NewParaBlock(&Paragraph{Runs: []Run{{Text: sym}}}))
					} else if blocks[0].Kind == BlockParagraph && blocks[0].Paragraph != nil {
						blocks[0].Paragraph.Runs = append([]Run{{Text: sym + " "}}, blocks[0].Paragraph.Runs...)
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "sdt" {
				return blocks
			}
		}
	}
	return blocks
}

func checkSDTPr(dec *xml.Decoder) (isTOC, showingPlcHdr, isCheckbox, checked bool) {
	inCheckbox := false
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
			case "docPartGallery":
				val := strings.ToLower(attrVal(t.Attr, "val"))
				if strings.Contains(val, "table of contents") || val == "toc" {
					isTOC = true
				}
			case "showingPlcHdr":
				if parseOOXMLBool(t.Attr) != TriFalse {
					showingPlcHdr = true
				}
			case "checkbox":
				isCheckbox = true
				inCheckbox = true
			case "checked":
				if inCheckbox && parseOOXMLBool(t.Attr) == TriTrue {
					checked = true
				}
			}
		case xml.EndElement:
			if t.Name.Local == "checkbox" {
				inCheckbox = false
			}
			depth--
		}
	}
	return isTOC, showingPlcHdr, isCheckbox, checked
}

func parseDocxAltChunkBlocks(data []byte) []Block {
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' {
		if sub, err := ParseDOCXBytes(data); err == nil && sub != nil {
			return sub.Blocks
		}
		return nil
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	var blocks []Block
	var cur strings.Builder
	flush := func() {
		txt := strings.TrimSpace(cur.String())
		cur.Reset()
		if txt != "" {
			blocks = append(blocks, NewParaBlock(&Paragraph{Runs: []Run{{Text: txt}}}))
		}
	}
	skipDepth := 0
	for len(blocks) < MaxBlocks {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			low := strings.ToLower(t.Name.Local)
			if low == "script" || low == "style" || low == "head" {
				skipDepth++
				continue
			}
			if skipDepth > 0 {
				skipDepth++
				continue
			}
			if low == "p" || low == "div" || low == "li" || low == "tr" || (len(low) == 2 && low[0] == 'h' && low[1] >= '1' && low[1] <= '6') {
				flush()
			} else if low == "br" {
				cur.WriteByte('\n')
			}
		case xml.CharData:
			if skipDepth == 0 {
				cur.Write(t)
			}
		case xml.EndElement:
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			low := strings.ToLower(t.Name.Local)
			if low == "p" || low == "div" || low == "li" || low == "tr" || (len(low) == 2 && low[0] == 'h' && low[1] >= '1' && low[1] <= '6') {
				flush()
			}
		}
	}
	flush()
	return blocks
}

func (sp *docxStoryParser) currentFieldState() (inInstr bool, hyperlink string, inTOC bool, fieldType string) {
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
		if f.inResult {
			if f.hyperlink != "" {
				hyperlink = f.hyperlink
			}
			if f.fieldType != "" {
				fieldType = f.fieldType
			}
		}
	}
	return inInstr, hyperlink, inTOC, fieldType
}

func parseFieldKind(instr string) string {
	fields := strings.Fields(instr)
	if len(fields) == 0 {
		return ""
	}
	switch strings.ToUpper(fields[0]) {
	case "PAGE":
		return "page"
	case "NUMPAGES":
		return "numpages"
	}
	return ""
}

func (sp *docxStoryParser) readParagraph() *Paragraph {
	p := &Paragraph{InTOC: sp.inTOC}
	var linkStack []string
	type altParaState struct {
		beforeRuns int
		choiceDone bool
	}
	var altStack []altParaState

	currentLink := func() string {
		if len(linkStack) > 0 {
			return linkStack[len(linkStack)-1]
		}
		_, fLink, _, _ := sp.currentFieldState()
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
				if p.Props.HasSectPr {
					p.WordSectionEnd = true
				}
			case "del", "moveFrom", "delText", "sdtPr", "sdtEndPr", "pPrChange", "rPrChange", "permStart", "permEnd", "proofErr":
				skipElement(sp.dec)
			case "bookmarkStart":
				if nm := attrVal(t.Attr, "name"); nm != "" && nm != "_GoBack" {
					p.Bookmarks = append(p.Bookmarks, nm)
				}
			case "commentRangeStart":
				if cid := attrVal(t.Attr, "id"); cid != "" {
					p.Runs = append(p.Runs, Run{CommentStartID: cid, CommentID: cid})
				}
			case "commentRangeEnd":
				if cid := attrVal(t.Attr, "id"); cid != "" {
					if sp.commentsEnded != nil {
						sp.commentsEnded[cid] = true
					}
					p.Runs = append(p.Runs, Run{CommentEndID: cid})
				}
			case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent":
				// Descend transparently into wrapper elements.
			case "AlternateContent":
				altStack = append(altStack, altParaState{beforeRuns: len(p.Runs)})
			case "Choice":
				if len(altStack) > 0 && !altStack[len(altStack)-1].choiceDone && docxRequiresSupported(t.Attr) {
					altStack[len(altStack)-1].beforeRuns = len(p.Runs)
				} else {
					skipElement(sp.dec)
				}
			case "Fallback":
				if len(altStack) > 0 && altStack[len(altStack)-1].choiceDone {
					skipElement(sp.dec)
				}
			case "hyperlink", "hlink":
				href := ""
				if rID := attrVal(t.Attr, "id"); rID != "" && sp.rels != nil {
					if rel, ok := sp.rels[rID]; ok && rel.Target != "" {
						href = rel.Target
					}
				} else if dest := attrVal(t.Attr, "dest"); dest != "" {
					href = dest
				} else if anchor := attrVal(t.Attr, "anchor"); anchor != "" {
					href = "#" + anchor
				} else if bkmk := attrVal(t.Attr, "bookmark"); bkmk != "" {
					href = "#" + bkmk
				}
				linkStack = append(linkStack, href)
			case "fldSimple":
				instr := attrVal(t.Attr, "instr")
				href := parseFieldHyperlinkTarget(instr)
				fk := parseFieldKind(instr)
				if fk != "" && len(sp.fields) < MaxFieldDepth {
					sp.fields = append(sp.fields, &docxFieldFrame{inResult: true, fieldType: fk, hyperlink: href})
					sp.readSimpleFieldRuns(p, &linkStack, t.Name.Local)
					sp.fields = sp.fields[:len(sp.fields)-1]
				} else if href != "" {
					linkStack = append(linkStack, href)
					sp.readSimpleFieldRuns(p, &linkStack, t.Name.Local)
					linkStack = linkStack[:len(linkStack)-1]
				} else {
					sp.readSimpleFieldRuns(p, &linkStack, t.Name.Local)
				}
			case "r":
				runs := sp.readRun(currentLink())
				_, _, fTOC, _ := sp.currentFieldState()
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
			case "Choice":
				if len(altStack) > 0 {
					top := &altStack[len(altStack)-1]
					top.choiceDone = len(p.Runs) > top.beforeRuns
				}
			case "AlternateContent":
				if len(altStack) > 0 {
					altStack = altStack[:len(altStack)-1]
				}
			case "hyperlink", "hlink":
				if len(linkStack) > 0 {
					linkStack = linkStack[:len(linkStack)-1]
				}
			case "p":
				_, _, fTOC, _ := sp.currentFieldState()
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
		inInstr, _, _, fieldType := sp.currentFieldState()
		if !inInstr {
			runs = append(runs, Run{
				Props:     rPr,
				Text:      curText.String(),
				Hyperlink: inheritedLink,
				FieldType: fieldType,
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
				if len(altStack) > 0 && !altStack[len(altStack)-1].choiceDone && docxRequiresSupported(t.Attr) {
					altStack[len(altStack)-1].beforeRuns = len(runs)
					altStack[len(altStack)-1].beforeText = curText.Len()
				} else {
					skipElement(sp.dec)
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
						top.fieldType = parseFieldKind(instr)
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
			case "tab", "ptab":
				flushText()
				inInstr, _, _, _ := sp.currentFieldState()
				if !inInstr {
					runs = append(runs, Run{Props: rPr, IsTab: true, Hyperlink: inheritedLink})
				}
			case "br":
				flushText()
				inInstr, _, _, _ := sp.currentFieldState()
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
				inInstr, _, _, _ := sp.currentFieldState()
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
			case "commentReference":
				flushText()
				if id := attrVal(t.Attr, "id"); id != "" {
					if sp.commentsEnded == nil || !sp.commentsEnded[id] {
						runs = append(runs, Run{Props: rPr, CommentID: id})
					}
				}
			case "footnote", "endnote":
				flushText()
				if attrVal(t.Attr, "type") != "" || sp.doc == nil {
					skipElement(sp.dec)
					break
				}
				isEndnote := t.Name.Local == "endnote"
				noteBlocks := sp.readBlocks(t.Name.Local, 0)
				if isEndnote {
					if len(sp.doc.Endnotes) < 50000 {
						id := strconv.Itoa(len(sp.doc.Endnotes) + 1)
						sp.doc.Endnotes[id] = noteBlocks
						runs = append(runs, Run{Props: rPr, EndnoteID: id})
					}
				} else {
					if len(sp.doc.Footnotes) < 50000 {
						id := strconv.Itoa(len(sp.doc.Footnotes) + 1)
						sp.doc.Footnotes[id] = noteBlocks
						runs = append(runs, Run{Props: rPr, FootnoteID: id})
					}
				}
			case "ruby":
				flushText()
				baseTxt, rtTxt, baseProps := sp.readRuby(rPr)
				if baseTxt != "" {
					runs = append(runs, Run{
						Props:     baseProps,
						Text:      baseTxt,
						RubyText:  rtTxt,
						Hyperlink: inheritedLink,
					})
				}
			case "drawing", "pict", "object":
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
	isHR := false
	var lineCX, lineCY int64 = 0, -1
	inPosV := false
	var posVOffsetPt float64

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
				if !docxRequiresSupported(t.Attr) {
					skipElement(sp.dec)
				} else {
					altChoiceSeen = true
				}
			case "positionV":
				inPosV = true
			case "posOffset":
				if inPosV {
					var b strings.Builder
					for {
						ptok, perr := sp.nextToken()
						if perr != nil {
							break
						}
						if cd, ok := ptok.(xml.CharData); ok {
							b.Write(cd)
						} else if ee, ok := ptok.(xml.EndElement); ok && ee.Name.Local == "posOffset" {
							break
						}
					}
					if emu, ok := strconv.ParseInt(strings.TrimSpace(b.String()), 10, 64); ok == nil {
						posVOffsetPt = float64(emu) / 12700.0
					}
				}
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
			case "shape":
				if hr := strings.ToLower(attrVal(t.Attr, "hr")); hr == "t" || hr == "true" || hr == "1" {
					isHR = true
				}
			case "blip":
				if rID := attrVal(t.Attr, "embed"); rID != "" && !seen[rID] {
					seen[rID] = true
					rIDs = append(rIDs, rID)
				} else if rID := attrVal(t.Attr, "link"); rID != "" && !seen[rID] {
					seen[rID] = true
					rIDs = append(rIDs, rID)
				}
			case "binData":
				binName := attrVal(t.Attr, "name")
				var b64 strings.Builder
				for {
					btok, berr := sp.nextToken()
					if berr != nil {
						break
					}
					if cd, ok := btok.(xml.CharData); ok {
						if b64.Len() < 8*1024*1024 {
							b64.Write(cd)
						}
					} else if ee, ok := btok.(xml.EndElement); ok && ee.Name.Local == "binData" {
						break
					}
				}
				if binName != "" && b64.Len() > 0 && sp.doc != nil {
					cleanB64 := strings.Map(func(r rune) rune {
						if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
							return -1
						}
						return r
					}, b64.String())
					if decoded, derr := base64.StdEncoding.DecodeString(cleanB64); derr == nil && len(decoded) > 0 {
						baseNm := path.Base(strings.TrimPrefix(binName, "wordml://"))
						if baseNm == "" || baseNm == "." || baseNm == "/" {
							baseNm = fmt.Sprintf("wordml-%d.png", len(sp.doc.Images)+1)
						}
						relTarget := "media/" + baseNm
						if sp.rels == nil {
							sp.rels = make(map[string]docxRel)
						}
						sp.rels[binName] = docxRel{Target: relTarget}
						sp.doc.AddImage(EmbeddedImage{
							Path:      relTarget,
							MediaType: MediaTypeForExt(relTarget),
							Data:      decoded,
						})
					}
				}
			case "imagedata":
				rID := attrVal(t.Attr, "id")
				if rID == "" {
					rID = attrVal(t.Attr, "src")
				}
				if rID != "" && !seen[rID] {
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
					if len(boxBlocks) > 0 && sp.doc != nil {
						if tbID := sp.doc.AddTextBox(boxBlocks); tbID != "" {
							runs = append(runs, Run{Props: rPr, TextBoxID: tbID, Hyperlink: inheritedLink})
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
				var imgW, imgH float64
				if lineCX > 0 {
					imgW = float64(lineCX) / 12700.0
				}
				if lineCY > 0 {
					imgH = float64(lineCY) / 12700.0
				}
				for _, id := range rIDs {
					if rel, ok := sp.rels[id]; ok && rel.Target != "" {
						runs = append(runs, Run{
							Props:         rPr,
							ImagePath:     rel.Target,
							ImageAlt:      altText,
							ImageWidthPt:  imgW,
							ImageHeightPt: imgH,
							Hyperlink:     inheritedLink,
						})
					}
				}
				if len(rIDs) == 0 && len(runs) == 0 && (isHR || (isLineGeom && lineCX > 0 && lineCY >= 0 && lineCY <= 25400)) {
					runs = append(runs, Run{
						Props:       rPr,
						IsRule:      true,
						RuleWidthPt: float64(lineCX) / 12700.0,
						RuleBelow:   posVOffsetPt > 8.0,
					})
				}
				return runs
			} else if t.Name.Local == "positionV" {
				inPosV = false
			}
		}
	}
	return runs
}

func parseDocxTableWidth(attrs []xml.Attr) (pt, pct float64) {
	tp := strings.ToLower(strings.TrimSpace(attrVal(attrs, "type")))
	wStr := strings.TrimSpace(attrVal(attrs, "w"))
	if wStr == "" {
		return 0, 0
	}
	v, err := strconv.ParseFloat(wStr, 64)
	if err != nil || !isFinitePositiveFloat(v) {
		return 0, 0
	}
	switch tp {
	case "pct":
		pct = v / 50.0
		if pct > 100 {
			pct = 100
		}
		return 0, pct
	case "nil", "auto":
		return 0, 0
	default: // "dxa" or unset
		pt = v / 20.0
		if pt > 1584 {
			pt = 1584
		}
		return pt, 0
	}
}

func (sp *docxStoryParser) readTable(tableDepth int) *Table {
	tbl := &Table{}
	inGrid := false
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
			case "tblGrid":
				inGrid = true
			case "gridCol":
				if inGrid && len(tbl.ColWidthsPt) < MaxTableCols {
					if cw, ok := twipsAttr(t.Attr, "w"); ok && cw > 0 {
						tbl.ColWidthsPt = append(tbl.ColWidthsPt, cw)
					}
				}
			case "tr":
				row := sp.readTableRow(tableDepth)
				if len(row.Cells) > 0 {
					tbl.Rows = append(tbl.Rows, row)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "tblGrid":
				inGrid = false
			case "tbl":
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
			case "tblW":
				if wPt, wPct := parseDocxTableWidth(t.Attr); wPct > 0 {
					tbl.WidthPct = wPct
					tbl.WidthPt = 0
				} else if wPt > 0 {
					tbl.WidthPt = wPt
					tbl.WidthPct = 0
				}
			case "tblInd":
				if ind, ok := twipsAttr(t.Attr, "w"); ok {
					tbl.IndentPt = ind
				}
			case "tblBorders":
				inTblBorders = true
			case "top", "left", "start", "bottom", "right", "end", "insideH", "insideV":
				if inTblBorders {
					applyDocxBorderEdge(&tbl.Borders, t.Name.Local, parseDocxBorder(t.Attr, sp.theme))
				}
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
	gridBefore, gridAfter := 0, 0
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
						case "cantSplit":
							if parseOOXMLBool(t2.Attr) != TriFalse {
								row.CantSplit = true
							}
						case "trHeight":
							if hPt, ok := twipsAttr(t2.Attr, "val"); ok && hPt > 0 {
								if hPt > 1584 {
									hPt = 1584
								}
								row.HeightPt = hPt
								rule := strings.ToLower(attrVal(t2.Attr, "hRule"))
								if rule == "exact" {
									row.HeightRule = "exact"
								} else {
									row.HeightRule = "atLeast"
								}
							}
						case "gridBefore":
							if n, err := strconv.Atoi(attrVal(t2.Attr, "val")); err == nil && n > 0 && n <= MaxTableCols {
								gridBefore = n
							}
						case "gridAfter":
							if n, err := strconv.Atoi(attrVal(t2.Attr, "val")); err == nil && n > 0 && n <= MaxTableCols {
								gridAfter = n
							}
						case "cnfStyle":
							row.CnfStyle = attrVal(t2.Attr, "val")
						}
					case xml.EndElement:
						depth--
					}
				}
				if gridBefore > 0 && len(row.Cells) == 0 {
					for k := 0; k < gridBefore && len(row.Cells) < MaxTableCols; k++ {
						row.Cells = append(row.Cells, TableCell{ColSpan: 1})
					}
					gridBefore = 0
				}
			case "tc":
				if len(row.Cells) < MaxTableCols {
					cell, hMergeCont := sp.readTableCellWithMerge(tableDepth)
					if hMergeCont && len(row.Cells) > 0 && cell.ColSpan <= 1 {
						row.Cells[len(row.Cells)-1].ColSpan++
					} else {
						row.Cells = append(row.Cells, cell)
					}
				} else {
					skipElement(sp.dec)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tr" {
				for k := 0; k < gridBefore && len(row.Cells) < MaxTableCols; k++ {
					row.Cells = append([]TableCell{{ColSpan: 1}}, row.Cells...)
				}
				for k := 0; k < gridAfter && len(row.Cells) < MaxTableCols; k++ {
					row.Cells = append(row.Cells, TableCell{ColSpan: 1})
				}
				return row
			}
		}
	}
	return row
}

func (sp *docxStoryParser) readTableCell(tableDepth int) TableCell {
	cell, _ := sp.readTableCellWithMerge(tableDepth)
	return cell
}

func (sp *docxStoryParser) readTableCellWithMerge(tableDepth int) (TableCell, bool) {
	cell := TableCell{ColSpan: 1}
	hMergeCont := false
	for {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tcPr":
				hMergeCont = sp.readTableCellProps(&cell)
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
				return cell, hMergeCont
			}
		}
	}
	return cell, hMergeCont
}

func (sp *docxStoryParser) readTableCellProps(cell *TableCell) bool {
	depth := 1
	inTcBorders := false
	hMergeCont := false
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
			case "hMerge":
				v := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "val")))
				if v != "restart" {
					hMergeCont = true
				}
			case "tcW":
				if wPt, wPct := parseDocxTableWidth(t.Attr); wPct > 0 {
					cell.WidthPct = wPct
					cell.WidthPt = 0
				} else if wPt > 0 {
					cell.WidthPt = wPt
					cell.WidthPct = 0
				}
			case "vMerge", "vmerge":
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
			case "top", "left", "start", "bottom", "right", "end":
				if inTcBorders {
					applyDocxBorderEdge(&cell.Borders, t.Name.Local, parseDocxBorder(t.Attr, sp.theme))
				}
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
	return hMergeCont
}

func (sp *docxStoryParser) readRuby(parentRPr CharProps) (string, string, CharProps) {
	var baseBuf, rtBuf strings.Builder
	baseProps := parentRPr
	gotBaseProps := false
	inBase := false
	inRT := false
	inRun := false
	inT := false
	depth := 1
	const maxRubyChars = 4096

	for depth > 0 {
		tok, err := sp.nextToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "rubyPr", "delText", "delInstrText", "rPrChange":
				skipElement(sp.dec)
				depth--
			case "rubyBase":
				inBase = true
			case "rt":
				inRT = true
			case "r":
				inRun = true
			case "rPr":
				if inBase && inRun && !gotBaseProps {
					parseDocxRPrInto(sp.dec, sp.theme, &baseProps)
					gotBaseProps = true
				} else {
					skipElement(sp.dec)
				}
				depth--
			case "t":
				inT = true
			case "noBreakHyphen":
				if inBase && baseBuf.Len() < maxRubyChars {
					baseBuf.WriteRune('\u2011')
				} else if inRT && rtBuf.Len() < maxRubyChars {
					rtBuf.WriteRune('\u2011')
				}
			}
		case xml.CharData:
			if inT {
				if inBase && baseBuf.Len() < maxRubyChars {
					baseBuf.Write(t)
				} else if inRT && rtBuf.Len() < maxRubyChars {
					rtBuf.Write(t)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "r":
				inRun = false
			case "rubyBase":
				inBase = false
			case "rt":
				inRT = false
			}
			depth--
		}
	}
	return baseBuf.String(), rtBuf.String(), baseProps
}

type mathPropsState struct {
	begChr  string
	endChr  string
	sepChr  string
	hasBeg  bool
	hasEnd  bool
	hasSep  bool
	chr     string
	pos     string
	show    bool
	degHide bool
	subHide bool
	supHide bool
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
	var numStr, denStr, baseStr, supStr, subStr, degStr, limStr, fNameStr string
	var eItems []string
	var rows [][]string
	var curRow []string
	mp := mathPropsState{
		begChr: "(",
		endChr: ")",
		sepChr: "|",
		show:   true,
	}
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
			case "del", "delText", "moveFrom":
				skipElement(dec)
			case "fPr", "sSupPr", "sSubPr", "sSubSupPr", "radPr", "dPr", "naryPr", "rPr", "ctrlPr",
				"mPr", "mcPr", "barPr", "accPr", "boxPr", "borderBoxPr", "funcPr", "limLowPr",
				"limUppPr", "groupChrPr", "phantPr", "sPrePr", "eqArrPr", "oMathParaPr":
				readMathProps(dec, ln, &mp)
			case "f", "sSup", "sSub", "sSubSup", "rad", "d", "nary",
				"m", "eqArr", "bar", "acc", "box", "borderBox", "func", "limLow", "limUpp", "groupChr", "phant", "sPre":
				b.WriteString(readMathNode(dec, ln, t.Attr, nest+1))
			case "mr":
				rowCells := readMathRow(dec, nest+1)
				rows = append(rows, rowCells)
			case "num":
				numStr = readMathNode(dec, "num", t.Attr, nest+1)
			case "den":
				denStr = readMathNode(dec, "den", t.Attr, nest+1)
			case "fName":
				fNameStr = readMathNode(dec, "fName", t.Attr, nest+1)
			case "lim":
				limStr = readMathNode(dec, "lim", t.Attr, nest+1)
			case "e":
				child := readMathNode(dec, "e", t.Attr, nest+1)
				switch endLocal {
				case "sSup", "sSub", "sSubSup", "rad", "nary", "bar", "acc", "box", "borderBox", "limLow", "limUpp", "groupChr", "phant", "sPre", "func":
					baseStr += child
				case "d", "eqArr":
					eItems = append(eItems, child)
				case "mr":
					curRow = append(curRow, child)
				default:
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
				case "sPre":
					var out strings.Builder
					if subStr != "" {
						out.WriteString("_")
						out.WriteString(subStr)
					}
					if supStr != "" {
						out.WriteString("^")
						out.WriteString(supStr)
					}
					out.WriteString(baseStr)
					return out.String()
				case "rad":
					if !mp.degHide && degStr != "" {
						return degStr + "√(" + baseStr + ")"
					}
					return "√(" + baseStr + ")"
				case "d":
					sep := mp.sepChr
					joined := b.String()
					if len(eItems) > 0 {
						joined = strings.Join(eItems, sep)
					}
					return mp.begChr + joined + mp.endChr
				case "nary":
					op := mp.chr
					if op == "" {
						op = "∫"
					}
					out := op
					if !mp.subHide && subStr != "" {
						out += "_" + subStr
					}
					if !mp.supHide && supStr != "" {
						out += "^" + supStr
					}
					return out + baseStr
				case "func":
					if fNameStr == "" {
						return baseStr
					}
					if strings.HasPrefix(baseStr, "(") || strings.HasPrefix(baseStr, "[") {
						return fNameStr + baseStr
					}
					return fNameStr + "(" + baseStr + ")"
				case "limLow":
					if limStr != "" {
						return baseStr + "_{" + limStr + "}"
					}
					return baseStr
				case "limUpp":
					if limStr != "" {
						return baseStr + "^{" + limStr + "}"
					}
					return baseStr
				case "acc":
					accChr := mp.chr
					if accChr == "" {
						accChr = "\u0302"
					}
					return baseStr + accChr
				case "bar":
					barChr := "\u0304"
					if strings.EqualFold(mp.pos, "bot") {
						barChr = "\u0332"
					}
					return baseStr + barChr
				case "groupChr":
					grpChr := mp.chr
					if grpChr == "" {
						grpChr = "\u23DF"
					}
					if strings.EqualFold(mp.pos, "top") {
						return grpChr + "(" + baseStr + ")"
					}
					return baseStr + grpChr
				case "box", "borderBox":
					return baseStr
				case "phant":
					if !mp.show {
						return ""
					}
					return baseStr
				case "eqArr":
					if len(eItems) > 0 {
						return strings.Join(eItems, "; ")
					}
				case "m":
					if len(rows) > 0 {
						rowStrs := make([]string, len(rows))
						for i, rc := range rows {
							rowStrs[i] = strings.Join(rc, ", ")
						}
						return "[" + strings.Join(rowStrs, "; ") + "]"
					}
				}
				return b.String()
			}
		}
	}
	return b.String()
}

func readMathRow(dec *xml.Decoder, nest int) []string {
	if nest > 32 {
		skipElement(dec)
		return nil
	}
	var cells []string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "e" {
				cells = append(cells, readMathNode(dec, "e", t.Attr, nest+1))
			} else {
				skipElement(dec)
			}
		case xml.EndElement:
			if t.Name.Local == "mr" {
				return cells
			}
		}
	}
	return cells
}

func readMathProps(dec *xml.Decoder, endLocal string, mp *mathPropsState) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			hasVal := false
			val := ""
			for _, a := range t.Attr {
				if a.Name.Local == "val" {
					hasVal = true
					val = a.Value
					break
				}
			}
			switch t.Name.Local {
			case "begChr":
				if hasVal {
					mp.begChr = val
					mp.hasBeg = true
				}
			case "endChr":
				if hasVal {
					mp.endChr = val
					mp.hasEnd = true
				}
			case "sepChr":
				if hasVal {
					mp.sepChr = val
					mp.hasSep = true
				}
			case "chr":
				if val != "" {
					mp.chr = val
				}
			case "pos":
				if val != "" {
					mp.pos = val
				}
			case "show":
				mp.show = val != "0" && !strings.EqualFold(val, "false") && !strings.EqualFold(val, "off")
			case "degHide":
				mp.degHide = val == "" || val == "1" || strings.EqualFold(val, "true") || strings.EqualFold(val, "on")
			case "subHide":
				mp.subHide = val == "" || val == "1" || strings.EqualFold(val, "true") || strings.EqualFold(val, "on")
			case "supHide":
				mp.supHide = val == "" || val == "1" || strings.EqualFold(val, "true") || strings.EqualFold(val, "on")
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
			case "lists":
				parseWordML2003Lists(dec, doc)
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
				sp := &docxStoryParser{
					dec:  dec,
					ctr:  ctr,
					doc:  doc,
					rels: make(map[string]docxRel),
				}
				doc.Blocks = sp.readBlocks("body", 0)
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

func parseWordML2003Lists(dec *xml.Decoder, doc *Document) {
	var curAbs *AbstractNum
	var curLvl *NumLevel
	var curNum *NumInstance
	var overrideLvl *int
	var overrideCurLvl *NumLevel
	depth := 1

	activeLvl := func() *NumLevel {
		if overrideCurLvl != nil {
			return overrideCurLvl
		}
		return curLvl
	}

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "listDef":
				if len(doc.Numbering.Abstracts) < MaxLists {
					if id, err := strconv.Atoi(attrVal(t.Attr, "listDefId")); err == nil {
						curAbs = &AbstractNum{ID: id, Levels: make(map[int]*NumLevel)}
					}
				}
			case "list":
				if len(doc.Numbering.Nums) < MaxLists {
					if id, err := strconv.Atoi(attrVal(t.Attr, "ilfo")); err == nil {
						curNum = &NumInstance{NumID: id, StartOverrides: make(map[int]int)}
					}
				}
			case "ilst":
				if curNum != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						curNum.AbstractNumID = v
					}
				}
			case "lvlOverride":
				if curNum != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "ilvl")); err == nil && v >= 0 && v <= 8 {
						overrideLvl = intPtr(v)
					}
				}
			case "startOverride":
				if curNum != nil && overrideLvl != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						curNum.StartOverrides[*overrideLvl] = v
					}
				}
			case "lvl":
				if v, err := strconv.Atoi(attrVal(t.Attr, "ilvl")); err == nil && v >= 0 && v <= 8 {
					nl := &NumLevel{Level: v, Start: 1, Format: "decimal"}
					if curNum != nil && overrideLvl != nil {
						overrideCurLvl = nl
					} else if curAbs != nil {
						curLvl = nl
					}
				}
			case "start":
				if al := activeLvl(); al != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						al.Start = v
					}
				}
			case "nfc":
				if al := activeLvl(); al != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil {
						al.Format = msonfcFormat(byte(v))
					}
				}
			case "lvlText":
				if al := activeLvl(); al != nil {
					al.LevelText = attrVal(t.Attr, "val")
				}
			case "suff":
				if al := activeLvl(); al != nil {
					al.Suffix = attrVal(t.Attr, "val")
				}
			case "lvlRestart":
				if al := activeLvl(); al != nil {
					if v, err := strconv.Atoi(attrVal(t.Attr, "val")); err == nil && v >= 0 {
						al.LvlRestart = intPtr(v)
					}
				}
			case "isLgl":
				if al := activeLvl(); al != nil {
					al.IsLegal = true
				}
			case "pPr":
				if al := activeLvl(); al != nil {
					parseDocxPPrInto(dec, nil, &al.Para)
					depth--
				}
			case "rPr":
				if al := activeLvl(); al != nil {
					parseDocxRPrInto(dec, nil, &al.Char)
					depth--
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "lvl":
				if overrideCurLvl != nil && curNum != nil && overrideLvl != nil {
					if curNum.LevelOverrides == nil {
						curNum.LevelOverrides = make(map[int]*NumLevel)
					}
					curNum.LevelOverrides[*overrideLvl] = overrideCurLvl
					overrideCurLvl = nil
				} else if curLvl != nil && curAbs != nil {
					curAbs.Levels[curLvl.Level] = curLvl
					curLvl = nil
				}
			case "lvlOverride":
				overrideLvl = nil
				overrideCurLvl = nil
			case "listDef":
				if curAbs != nil {
					doc.Numbering.Abstracts[curAbs.ID] = curAbs
					curAbs = nil
				}
			case "list":
				if curNum != nil {
					doc.Numbering.Nums[curNum.NumID] = curNum
					curNum = nil
				}
			}
			depth--
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func sortStrings(s []string) {
	slices.Sort(s)
}
