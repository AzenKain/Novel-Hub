package epub

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
)

type Parser struct{}

func NewParser() *Parser {
	return &Parser{}
}

type Container struct {
	XMLName   xml.Name   `xml:"container"`
	Rootfiles []Rootfile `xml:"rootfiles>rootfile"`
}

type Rootfile struct {
	FullPath  string `xml:"full-path,attr"`
	MediaType string `xml:"media-type,attr"`
}

type Package struct {
	XMLName  xml.Name `xml:"package"`
	Metadata Metadata `xml:"metadata"`
	Manifest Manifest `xml:"manifest"`
	Spine    Spine    `xml:"spine"`
	Guide    Guide    `xml:"guide"`
}

type Metadata struct {
	Titles       []TextValue  `xml:"title"`
	Creators     []TextValue  `xml:"creator"`
	Contributors []TextValue  `xml:"contributor"`
	Descriptions []TextValue  `xml:"description"`
	Publishers   []TextValue  `xml:"publisher"`
	Languages    []TextValue  `xml:"language"`
	Dates        []TextValue  `xml:"date"`
	Subjects     []TextValue  `xml:"subject"`
	Identifiers  []Identifier `xml:"identifier"`
	Meta         []Meta       `xml:"meta"`
}

type TextValue struct {
	ID     string `xml:"id,attr" json:"id,omitempty"`
	FileAs string `xml:"file-as,attr" json:"fileAs,omitempty"`
	Role   string `xml:"role,attr" json:"role,omitempty"`
	Value  string `xml:",chardata" json:"value,omitempty"`
}

type Identifier struct {
	ID     string `xml:"id,attr" json:"id,omitempty"`
	Scheme string `xml:"scheme,attr" json:"scheme,omitempty"`
	Value  string `xml:",chardata" json:"value,omitempty"`
}

type Meta struct {
	ID       string `xml:"id,attr" json:"id,omitempty"`
	Name     string `xml:"name,attr" json:"name,omitempty"`
	Content  string `xml:"content,attr" json:"content,omitempty"`
	Property string `xml:"property,attr" json:"property,omitempty"`
	Refines  string `xml:"refines,attr" json:"refines,omitempty"`
	Scheme   string `xml:"scheme,attr" json:"scheme,omitempty"`
	Value    string `xml:",chardata" json:"value,omitempty"`
}

type NormalizedMetadata struct {
	Title        string       `json:"title,omitempty"`
	Creator      string       `json:"creator,omitempty"`
	Creators     []string     `json:"creators,omitempty"`
	Contributors []string     `json:"contributors,omitempty"`
	Description  string       `json:"description,omitempty"`
	Publisher    string       `json:"publisher,omitempty"`
	Publishers   []string     `json:"publishers,omitempty"`
	Language     string       `json:"language,omitempty"`
	Languages    []string     `json:"languages,omitempty"`
	Date         string       `json:"date,omitempty"`
	Dates        []string     `json:"dates,omitempty"`
	Subject      []string     `json:"subject,omitempty"`
	Identifier   []Identifier `json:"identifier,omitempty"`
	Meta         []Meta       `json:"meta,omitempty"`
	Series       string       `json:"series,omitempty"`
	SeriesIndex  string       `json:"seriesIndex,omitempty"`
}

type Manifest struct {
	Items []Item `xml:"item"`
}

type Item struct {
	ID           string `xml:"id,attr"`
	Href         string `xml:"href,attr"`
	MediaType    string `xml:"media-type,attr"`
	Properties   string `xml:"properties,attr"`
	MediaOverlay string `xml:"media-overlay,attr"`
}

type Spine struct {
	TOC      string    `xml:"toc,attr"`
	Itemrefs []Itemref `xml:"itemref"`
}

type Itemref struct {
	IDRef  string `xml:"idref,attr"`
	Linear string `xml:"linear,attr"`
}

type Guide struct {
	References []GuideReference `xml:"reference"`
}

type GuideReference struct {
	Type  string `xml:"type,attr"`
	Title string `xml:"title,attr"`
	Href  string `xml:"href,attr"`
}

var (
	htmlTagRegexp      = regexp.MustCompile(`<[^>]*>`)
	navTagRegex        = regexp.MustCompile(`(?is)<nav\b[^>]*>|</nav\s*>`)
	epubTypeAttrRegex  = regexp.MustCompile(`(?is)\b(?:\w+:)?type\s*=\s*["']([^"']*)["']`)
	idAttrRegex        = regexp.MustCompile(`(?is)\bid\s*=\s*["']([^"']*)["']`)
	coverHTMLImgRegex  = regexp.MustCompile(`(?is)<(?:img|image)\b[^>]*(?:\b(?:src|xlink:href|href))\s*=\s*["']([^"']+)["']`)
	genericSplitRegex  = regexp.MustCompile(`(?i)^(index[_-]?)?split[_-]?\d+|(part|section|chunk|page|chapter|text)[_-]?\d+$`)
	tocHrefAnchorRegex = regexp.MustCompile(`(?is)<a\b[^>]*\bhref\s*=\s*["']([^"']*)["'][^>]*>(.*?)</a>`)
)

type zipEntryIndex struct {
	files       []*zip.File
	byExact     map[string]*zip.File
	byNorm      map[string]*zip.File
	byNormLower map[string]*zip.File
}

func newZipEntryIndex(r *zip.ReadCloser) *zipEntryIndex {
	idx := &zipEntryIndex{
		files:       r.File,
		byExact:     make(map[string]*zip.File, len(r.File)),
		byNorm:      make(map[string]*zip.File, len(r.File)),
		byNormLower: make(map[string]*zip.File, len(r.File)),
	}
	for _, f := range r.File {
		if _, exists := idx.byExact[f.Name]; !exists {
			idx.byExact[f.Name] = f
		}
		if nf, ok := ebookparse.NormalizeArchiveEntryPath(f.Name); ok {
			if _, exists := idx.byNorm[nf]; !exists {
				idx.byNorm[nf] = f
			}
			low := strings.ToLower(nf)
			if _, exists := idx.byNormLower[low]; !exists {
				idx.byNormLower[low] = f
			}
		}
	}
	return idx
}

func (idx *zipEntryIndex) lookup(name string) (*zip.File, error) {
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	if f, ok := idx.byExact[name]; ok {
		return f, nil
	}
	if normTarget, ok := ebookparse.NormalizeArchiveEntryPath(name); ok {
		if f, exists := idx.byExact[normTarget]; exists {
			return f, nil
		}
		if f, exists := idx.byNorm[normTarget]; exists {
			return f, nil
		}
		if f, exists := idx.byNormLower[strings.ToLower(normTarget)]; exists {
			return f, nil
		}
	}
	return nil, errors.New("file not found in zip: " + name)
}

func openEPUBArchive(filePath string) (*zip.ReadCloser, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, err
	}
	if err := ebookparse.ValidateZIPBudget(r.File); err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

func decodeXML(r io.Reader, dst any) error {
	dec := xml.NewDecoder(io.LimitReader(r, constants.MaxArchiveAssetSize))
	dec.CharsetReader = ebookparse.XMLCharsetReader
	return dec.Decode(dst)
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	idx := newZipEntryIndex(r)
	opfPath, pkg, err := parsePackageFromIndex(idx)
	if err != nil {
		return nil, err
	}
	return buildMetadataFromPackage(idx, opfPath, pkg, filePath), nil
}

func parsePackageFromIndex(idx *zipEntryIndex) (string, Package, error) {
	opfPath, err := findOPFPath(idx)
	if err != nil {
		return "", Package{}, err
	}
	opfFile, err := idx.lookup(opfPath)
	if err != nil {
		return "", Package{}, err
	}
	rc, err := opfFile.Open()
	if err != nil {
		return "", Package{}, err
	}
	defer rc.Close()

	var pkg Package
	if err := decodeXML(rc, &pkg); err != nil {
		return "", Package{}, err
	}
	return opfPath, pkg, nil
}

func buildMetadataFromPackage(idx *zipEntryIndex, opfPath string, pkg Package, filePath string) *ebookparse.BookMetadata {
	normalized := normalizeMetadata(pkg.Metadata)
	title := normalized.Title
	if strings.TrimSpace(title) == "" {
		title = ebookparse.TitleFromPath(filePath)
	}
	normalized.Title = title
	meta := &ebookparse.BookMetadata{
		Title:       title,
		Author:      normalized.Creator,
		Description: normalized.Description,
		Publisher:   normalized.Publisher,
		Language:    normalized.Language,
		Date:        normalized.Date,
		Subjects:    normalized.Subject,
		Series:      normalized.Series,
		SeriesIndex: normalized.SeriesIndex,
	}
	meta.MetadataJSON, _ = jsonx.MarshalString(normalized)

	baseDir := posixDir(opfPath)
	coverData, coverType := resolveEPUBCover(idx, baseDir, pkg)
	if len(coverData) > 0 {
		meta.CoverData = coverData
		meta.CoverType = ebookparse.NormalizeImageMIME(coverType, coverData)
	}

	if len(meta.CoverData) == 0 {
		meta.CoverData = defaultcover.GenerateSVG(meta.Title, meta.Author)
		meta.IsDefaultCover = true
		meta.CoverType = "image/svg+xml"
	}

	return meta
}

func resolveEPUBCover(idx *zipEntryIndex, baseDir string, pkg Package) ([]byte, string) {
	var coverID string
	for _, m := range pkg.Metadata.Meta {
		if strings.EqualFold(m.Name, "cover") || strings.EqualFold(m.Property, "cover") {
			coverID = cleanMetadataText(m.Content)
			if coverID == "" {
				coverID = cleanMetadataText(m.Value)
			}
			if coverID != "" {
				break
			}
		}
	}

	tryReadCoverImage := func(itemHref, mediaType string) ([]byte, string, bool) {
		coverPath := resolveEPUBHref(baseDir, itemHref)
		f, err := idx.lookup(coverPath)
		if err != nil {
			return nil, "", false
		}
		data, err := ebookparse.ReadZIPFileLimit(f, constants.MaxCoverBytes)
		if err != nil || len(data) == 0 {
			return nil, "", false
		}
		return data, ebookparse.NormalizeImageMIME(mediaType, data), true
	}

	tryCoverHTMLPage := func(htmlHref string) ([]byte, string, bool) {
		pagePath := resolveEPUBHref(baseDir, htmlHref)
		f, err := idx.lookup(pagePath)
		if err != nil {
			return nil, "", false
		}
		data, err := ebookparse.ReadZIPFileLimit(f, constants.MaxArchiveAssetSize)
		if err != nil {
			return nil, "", false
		}
		pageDir := posixDir(pagePath)
		for _, m := range coverHTMLImgRegex.FindAllStringSubmatch(string(data), -1) {
			if len(m) < 2 {
				continue
			}
			imgHref := strings.TrimSpace(m[1])
			if imgHref == "" || strings.HasPrefix(strings.ToLower(imgHref), "data:") {
				continue
			}
			imgPath := resolveEPUBHref(pageDir, imgHref)
			if imgFile, err := idx.lookup(imgPath); err == nil {
				if imgData, rerr := ebookparse.ReadZIPFileLimit(imgFile, constants.MaxCoverBytes); rerr == nil && len(imgData) > 0 {
					return imgData, ebookparse.NormalizeImageMIME(imgPath, imgData), true
				}
			}
		}
		return nil, "", false
	}

	// 1. EPUB3 properties="cover-image"
	for _, item := range pkg.Manifest.Items {
		if hasPropertyToken(item.Properties, "cover-image") && isImageItem(item) {
			if data, mime, ok := tryReadCoverImage(item.Href, item.MediaType); ok {
				return data, mime
			}
		}
	}
	// 2. EPUB2 <meta name="cover" content="cover-id"> pointing directly to an image
	for _, item := range pkg.Manifest.Items {
		if coverID != "" && item.ID == coverID && isImageItem(item) {
			if data, mime, ok := tryReadCoverImage(item.Href, item.MediaType); ok {
				return data, mime
			}
		}
	}
	// 3. EPUB2 <meta name="cover"> or guide "cover" pointing to an HTML/XHTML cover wrapper
	for _, item := range pkg.Manifest.Items {
		if coverID != "" && item.ID == coverID && isHTMLItem(item) {
			if data, mime, ok := tryCoverHTMLPage(item.Href); ok {
				return data, mime
			}
		}
	}
	// 4. Manifest image with "cover" in ID or Href
	for _, item := range pkg.Manifest.Items {
		if !isImageItem(item) {
			continue
		}
		lower := strings.ToLower(item.ID + " " + item.Href)
		if strings.Contains(lower, "cover") {
			if data, mime, ok := tryReadCoverImage(item.Href, item.MediaType); ok {
				return data, mime
			}
		}
	}
	// 5. Guide cover reference (image or XHTML wrapper)
	for _, ref := range pkg.Guide.References {
		if strings.EqualFold(ref.Type, "cover") && strings.TrimSpace(ref.Href) != "" {
			if item, ok := findImageManifestItemByHref(pkg.Manifest.Items, ref.Href); ok {
				if data, mime, ok := tryReadCoverImage(item.Href, item.MediaType); ok {
					return data, mime
				}
			}
			if data, mime, ok := tryCoverHTMLPage(ref.Href); ok {
				return data, mime
			}
		}
	}
	// 6. Any manifest image fallback
	for _, item := range pkg.Manifest.Items {
		if isImageItem(item) {
			if data, mime, ok := tryReadCoverImage(item.Href, item.MediaType); ok {
				return data, mime
			}
		}
	}
	return nil, ""
}

func isImageItem(item Item) bool {
	return strings.HasPrefix(strings.ToLower(item.MediaType), "image/") || looksLikeImagePath(item.Href)
}

func isHTMLItem(item Item) bool {
	mt := strings.ToLower(strings.TrimSpace(item.MediaType))
	if strings.Contains(mt, "html") {
		return true
	}
	if mt != "" {
		return false
	}
	ext := strings.ToLower(path.Ext(strings.SplitN(item.Href, "?", 2)[0]))
	return ext == ".xhtml" || ext == ".html" || ext == ".htm"
}

func hasTokenCI(list, token string) bool {
	for _, f := range strings.Fields(list) {
		if strings.EqualFold(f, token) {
			return true
		}
	}
	return false
}

func normalizeMetadata(metadata Metadata) NormalizedMetadata {
	creators := extractPrimaryCreators(metadata.Creators, metadata.Meta)
	publishers := textValues(metadata.Publishers)
	languages := textValues(metadata.Languages)
	dates := textValues(metadata.Dates)
	series, seriesIndex := extractSeries(metadata.Meta)

	descParts := textValues(metadata.Descriptions)
	for i := range descParts {
		descParts[i] = cleanDescriptionText(descParts[i])
	}

	return NormalizedMetadata{
		Title:        firstTextValue(metadata.Titles),
		Creator:      strings.Join(creators, ", "),
		Creators:     creators,
		Contributors: textValues(metadata.Contributors),
		Description:  strings.Join(descParts, "\n\n"),
		Publisher:    strings.Join(publishers, ", "),
		Publishers:   publishers,
		Language:     strings.Join(languages, ", "),
		Languages:    languages,
		Date:         firstTextValue(metadata.Dates),
		Dates:        dates,
		Subject:      textValues(metadata.Subjects),
		Identifier:   normalizeIdentifiers(metadata.Identifiers),
		Meta:         normalizeMeta(metadata.Meta),
		Series:       series,
		SeriesIndex:  seriesIndex,
	}
}

func extractPrimaryCreators(creators []TextValue, meta []Meta) []string {
	roleByID := make(map[string]string)
	for _, m := range meta {
		if strings.EqualFold(m.Property, "role") && m.Refines != "" {
			id := strings.TrimPrefix(strings.TrimSpace(m.Refines), "#")
			role := strings.ToLower(cleanMetadataText(m.Value))
			if id != "" && role != "" {
				roleByID[id] = role
			}
		}
	}
	var authors []TextValue
	for _, c := range creators {
		role := strings.ToLower(strings.TrimSpace(c.Role))
		if role == "" && c.ID != "" {
			role = roleByID[c.ID]
		}
		if role == "aut" {
			authors = append(authors, c)
		}
	}
	if len(authors) > 0 {
		return textValues(authors)
	}
	return textValues(creators)
}

func cleanDescriptionText(raw string) string {
	stripped := htmlTagRegexp.ReplaceAllString(raw, " ")
	return ebookparse.CleanChapterTitle(stripped)
}

func textValues(values []TextValue) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, item := range values {
		value := cleanMetadataText(item.Value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

func firstTextValue(values []TextValue) string {
	list := textValues(values)
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func cleanMetadataText(value string) string {
	return ebookparse.CleanChapterTitle(value)
}

func normalizeIdentifiers(items []Identifier) []Identifier {
	result := make([]Identifier, 0, len(items))
	for _, item := range items {
		item.ID = strings.TrimSpace(item.ID)
		item.Scheme = strings.TrimSpace(item.Scheme)
		item.Value = cleanMetadataText(item.Value)
		if item.ID == "" && item.Scheme == "" && item.Value == "" {
			continue
		}
		result = append(result, item)
	}
	return result
}

func normalizeMeta(items []Meta) []Meta {
	result := make([]Meta, 0, len(items))
	for _, item := range items {
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.Content = cleanMetadataText(item.Content)
		item.Property = strings.TrimSpace(item.Property)
		item.Refines = strings.TrimSpace(item.Refines)
		item.Scheme = strings.TrimSpace(item.Scheme)
		item.Value = cleanMetadataText(item.Value)
		if item.ID == "" && item.Name == "" && item.Content == "" && item.Property == "" && item.Value == "" {
			continue
		}
		result = append(result, item)
	}
	return result
}

func extractSeries(items []Meta) (string, string) {
	var calibreSeries, calibreIdx string
	type epub3Collection struct {
		name  string
		ctype string
		pos   string
	}
	byID := make(map[string]*epub3Collection)
	var collections []*epub3Collection

	getOrCreate := func(id string) *epub3Collection {
		if c, ok := byID[id]; ok {
			return c
		}
		c := &epub3Collection{}
		byID[id] = c
		return c
	}

	var fallbackCollection, fallbackGroupPos string

	for _, item := range items {
		name := strings.ToLower(strings.TrimSpace(item.Name))
		property := strings.ToLower(strings.TrimSpace(item.Property))
		content := cleanMetadataText(item.Content)
		if content == "" {
			content = cleanMetadataText(item.Value)
		}
		refID := strings.TrimPrefix(strings.TrimSpace(item.Refines), "#")

		switch {
		case name == "calibre:series" && content != "":
			calibreSeries = content
		case name == "calibre:series_index" && content != "":
			calibreIdx = content
		case property == "belongs-to-collection" && content != "":
			if item.ID != "" {
				c := getOrCreate(item.ID)
				c.name = content
				collections = append(collections, c)
			} else if fallbackCollection == "" {
				fallbackCollection = content
			}
		case property == "collection-type" && content != "" && refID != "":
			getOrCreate(refID).ctype = strings.ToLower(content)
		case property == "group-position" && content != "":
			if refID != "" {
				getOrCreate(refID).pos = content
			} else if fallbackGroupPos == "" {
				fallbackGroupPos = content
			}
		}
	}

	if calibreSeries != "" {
		return calibreSeries, calibreIdx
	}
	// Prefer collection explicitly typed as "series", then first named collection.
	for _, c := range collections {
		if c.name != "" && c.ctype == "series" {
			pos := c.pos
			if pos == "" {
				pos = fallbackGroupPos
			}
			return c.name, pos
		}
	}
	for _, c := range collections {
		if c.name != "" {
			pos := c.pos
			if pos == "" {
				pos = fallbackGroupPos
			}
			return c.name, pos
		}
	}
	return fallbackCollection, fallbackGroupPos
}

func findImageManifestItemByHref(items []Item, href string) (Item, bool) {
	target := strings.TrimLeft(resolveEPUBHref("", href), "/")
	for _, item := range items {
		if !isImageItem(item) {
			continue
		}
		itemHref := strings.TrimLeft(resolveEPUBHref("", item.Href), "/")
		if itemHref == target || strings.HasSuffix(target, "/"+itemHref) || strings.HasSuffix(itemHref, "/"+target) {
			return item, true
		}
	}
	return Item{}, false
}

type TOCItem struct {
	Title string
	Href  string
}

type NCX struct {
	XMLName xml.Name `xml:"ncx"`
	NavMap  NavMap   `xml:"navMap"`
}

type NavMap struct {
	NavPoints []NavPoint `xml:"navPoint"`
}

type NavPoint struct {
	NavLabel  NavLabel   `xml:"navLabel"`
	Content   NCXContent `xml:"content"`
	NavPoints []NavPoint `xml:"navPoint"`
}

type NavLabel struct {
	Text string `xml:"text"`
}

type NCXContent struct {
	Src string `xml:"src,attr"`
}

func parseNCXTOCEntries(idx *zipEntryIndex, ncxPath string) []TOCItem {
	var items []TOCItem
	ncxFile, err := idx.lookup(ncxPath)
	if err != nil {
		return items
	}
	rc, err := ncxFile.Open()
	if err != nil {
		return items
	}
	defer rc.Close()

	var ncx NCX
	if err := decodeXML(rc, &ncx); err != nil {
		return items
	}
	ncxBaseDir := posixDir(ncxPath)
	var walk func(points []NavPoint)
	walk = func(points []NavPoint) {
		for _, pt := range points {
			text := ebookparse.CleanChapterTitle(pt.NavLabel.Text)
			src := strings.TrimSpace(pt.Content.Src)
			if text != "" && src != "" {
				resolved := resolveEPUBHrefWithAnchor(ncxBaseDir, src)
				items = append(items, TOCItem{
					Title: text,
					Href:  resolved,
				})
			}
			if len(pt.NavPoints) > 0 {
				walk(pt.NavPoints)
			}
		}
	}
	walk(ncx.NavMap.NavPoints)
	return items
}

// extractPrimaryTOCNavHTML locates only the primary <nav epub:type="toc"> (or fallback id="toc")
// element so <nav epub:type="landmarks"> and <nav epub:type="page-list"> do not pollute TOC.
func extractPrimaryTOCNavHTML(doc string) string {
	matches := navTagRegex.FindAllStringIndex(doc, -1)
	if len(matches) == 0 {
		return doc
	}

	type navSpan struct {
		start int
		end   int
		open  string
	}
	var stack []int
	var navs []navSpan
	for _, m := range matches {
		token := doc[m[0]:m[1]]
		if strings.HasPrefix(strings.ToLower(token), "</nav") {
			if len(stack) > 0 {
				startIdx := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					// Find end of opening tag for type inspection.
					gt := strings.IndexByte(doc[startIdx:], '>')
					openTag := ""
					if gt >= 0 {
						openTag = doc[startIdx : startIdx+gt+1]
					}
					navs = append(navs, navSpan{start: startIdx, end: m[1], open: openTag})
				}
			}
		} else {
			if !strings.HasSuffix(strings.TrimSpace(strings.TrimSuffix(token, ">")), "/") {
				stack = append(stack, m[0])
			}
		}
	}
	if len(navs) == 0 {
		return doc
	}

	// Pass 1: explicit epub:type="toc" (or type="toc")
	for _, n := range navs {
		if m := epubTypeAttrRegex.FindStringSubmatch(n.open); len(m) >= 2 && hasTokenCI(m[1], "toc") {
			return doc[n.start:n.end]
		}
	}
	// Pass 2: explicit id="toc"
	for _, n := range navs {
		if m := idAttrRegex.FindStringSubmatch(n.open); len(m) >= 2 && strings.EqualFold(strings.TrimSpace(m[1]), "toc") {
			return doc[n.start:n.end]
		}
	}
	// Pass 3: first <nav> that isn't landmarks/page-list/loi/lot
	for _, n := range navs {
		isAux := false
		if m := epubTypeAttrRegex.FindStringSubmatch(n.open); len(m) >= 2 {
			if hasTokenCI(m[1], "landmarks") || hasTokenCI(m[1], "page-list") {
				isAux = true
			}
		}
		if !isAux {
			return doc[n.start:n.end]
		}
	}
	return ""
}

func parseEPUB3NavTOCEntries(idx *zipEntryIndex, navPath string) []TOCItem {
	var items []TOCItem
	navFile, err := idx.lookup(navPath)
	if err != nil {
		return items
	}
	data, err := ebookparse.ReadZIPFileLimit(navFile, constants.MaxArchiveAssetSize)
	if err != nil {
		return items
	}
	navBaseDir := posixDir(navPath)
	tocHTML := extractPrimaryTOCNavHTML(string(data))
	for _, m := range tocHrefAnchorRegex.FindAllStringSubmatch(tocHTML, -1) {
		if len(m) < 3 {
			continue
		}
		href := strings.TrimSpace(m[1])
		if href == "" || strings.HasPrefix(href, "#") {
			continue
		}
		text := ebookparse.CleanChapterTitle(htmlTagRegexp.ReplaceAllString(m[2], ""))
		if text != "" {
			resolved := resolveEPUBHrefWithAnchor(navBaseDir, href)
			items = append(items, TOCItem{
				Title: text,
				Href:  resolved,
			})
		}
	}
	return items
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	idx := newZipEntryIndex(r)
	opfPath, pkg, err := parsePackageFromIndex(idx)
	if err != nil {
		return nil, err
	}
	return buildSpineFromPackage(idx, opfPath, pkg)
}

func buildSpineFromPackage(idx *zipEntryIndex, opfPath string, pkg Package) ([]ebookparse.ChapterData, error) {
	baseDir := posixDir(opfPath)
	itemsMap := make(map[string]Item)
	var ncxPath string
	var navPath string

	for _, item := range pkg.Manifest.Items {
		itemsMap[item.ID] = item
		lowerMT := strings.ToLower(strings.TrimSpace(item.MediaType))
		if lowerMT == "application/x-dtbncx+xml" || item.ID == pkg.Spine.TOC || strings.HasSuffix(strings.ToLower(item.Href), ".ncx") {
			if ncxPath == "" || item.ID == pkg.Spine.TOC || lowerMT == "application/x-dtbncx+xml" {
				ncxPath = resolveEPUBHref(baseDir, item.Href)
			}
		}
		if hasTokenCI(item.Properties, "nav") {
			navPath = resolveEPUBHref(baseDir, item.Href)
		}
	}

	var tocEntries []TOCItem
	if ncxPath != "" {
		tocEntries = parseNCXTOCEntries(idx, ncxPath)
	}
	if len(tocEntries) == 0 && navPath != "" {
		tocEntries = parseEPUB3NavTOCEntries(idx, navPath)
	}

	coverHrefs := make(map[string]struct{})
	for _, ref := range pkg.Guide.References {
		refType := strings.ToLower(ref.Type)
		if refType == "cover" || refType == "title-page" || refType == "titlepage" {
			coverHrefs[resolveEPUBHref(baseDir, ref.Href)] = struct{}{}
		}
	}

	chapters := []ebookparse.ChapterData{}
	index := 0

	if len(tocEntries) > 0 {
		coveredPaths := make(map[string]bool, len(tocEntries))
		for _, tc := range tocEntries {
			cleanPath, _, _ := strings.Cut(tc.Href, "#")
			coveredPaths[cleanPath] = true
		}

		firstTOCHrefClean, _, _ := strings.Cut(tocEntries[0].Href, "#")
		var coverPath string
		for _, ref := range pkg.Spine.Itemrefs {
			item, ok := itemsMap[ref.IDRef]
			if !ok || !isHTMLItem(item) {
				continue
			}
			chPath := resolveEPUBHref(baseDir, item.Href)
			if chPath == firstTOCHrefClean {
				break
			}
			if _, isCover := coverHrefs[chPath]; isCover || strings.Contains(strings.ToLower(item.ID), "titlepage") || strings.Contains(strings.ToLower(item.Href), "titlepage") {
				coverPath = chPath
				break
			}
		}

		if coverPath != "" && !coveredPaths[coverPath] {
			chapters = append(chapters, ebookparse.ChapterData{
				Title:       "Cover",
				ContentPath: coverPath,
				Index:       index,
			})
			coveredPaths[coverPath] = true
			index++
		}

		for _, tc := range tocEntries {
			chapters = append(chapters, ebookparse.ChapterData{
				Title:       tc.Title,
				ContentPath: tc.Href,
				Index:       index,
			})
			index++
		}

		// Preserve any linear OPF spine chapters missing from the TOC (excluding navigation docs).
		for _, ref := range pkg.Spine.Itemrefs {
			if strings.EqualFold(ref.Linear, "no") {
				continue
			}
			item, ok := itemsMap[ref.IDRef]
			if !ok || !isHTMLItem(item) || hasTokenCI(item.Properties, "nav") {
				continue
			}
			chPath := resolveEPUBHref(baseDir, item.Href)
			if coveredPaths[chPath] {
				continue
			}
			title := extractChapterTitleFromIndex(idx, chPath, item, coverHrefs, index)
			chapters = append(chapters, ebookparse.ChapterData{
				Title:       title,
				ContentPath: chPath,
				Index:       index,
			})
			coveredPaths[chPath] = true
			index++
		}

		return chapters, nil
	}

	for _, ref := range pkg.Spine.Itemrefs {
		item, ok := itemsMap[ref.IDRef]
		if !ok || !isHTMLItem(item) {
			continue
		}
		chPath := resolveEPUBHref(baseDir, item.Href)
		title := extractChapterTitleFromIndex(idx, chPath, item, coverHrefs, index)
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: chPath,
			Index:       index,
		})
		index++
	}

	return chapters, nil
}

func extractChapterTitleFromIndex(idx *zipEntryIndex, chPath string, item Item, coverHrefs map[string]struct{}, index int) string {
	var title string
	if _, isCover := coverHrefs[chPath]; isCover || strings.Contains(strings.ToLower(item.ID), "titlepage") || strings.Contains(strings.ToLower(item.Href), "titlepage") {
		title = "Cover"
	} else {
		title = extractTitleFromIndex(idx, chPath)
	}
	if title == "" {
		base := strings.TrimSuffix(filepath.Base(item.Href), filepath.Ext(item.Href))
		if genericSplitRegex.MatchString(base) {
			title = "Chương " + strconv.Itoa(index+1)
		} else {
			base = strings.ReplaceAll(base, "_", " ")
			base = strings.ReplaceAll(base, "-", " ")
			title = base
		}
	}
	return ebookparse.CleanChapterTitle(title)
}

func extractTitleFromIndex(idx *zipEntryIndex, filePath string) string {
	f, err := idx.lookup(filePath)
	if err != nil {
		return ""
	}
	data, err := ebookparse.ReadZIPFileLimit(f, 32*1024)
	if err != nil && len(data) == 0 {
		// Read prefix if chapter is larger than 32KB? No, ReadZIPFileLimit rejects >32KB; instead stream 16KB safely.
		rc, oerr := f.Open()
		if oerr != nil {
			return ""
		}
		buf := make([]byte, 16384)
		n, _ := io.ReadFull(rc, buf)
		_ = rc.Close()
		data = buf[:n]
	}
	doc := ebookparse.DecodeText(data, "utf-8")
	lowerHTML := strings.ToLower(doc)

	for _, tag := range []string{"h1", "h2", "h3"} {
		openTag := "<" + tag
		start := strings.Index(lowerHTML, openTag)
		if start != -1 {
			gt := strings.Index(lowerHTML[start:], ">")
			if gt != -1 {
				startTagEnd := start + gt + 1
				closeTag := "</" + tag + ">"
				end := strings.Index(lowerHTML[startTagEnd:], closeTag)
				if end != -1 {
					rawText := doc[startTagEnd : startTagEnd+end]
					cleaned := strings.TrimSpace(htmlTagRegexp.ReplaceAllString(rawText, ""))
					if cleaned != "" {
						return cleaned
					}
				}
			}
		}
	}

	start := strings.Index(lowerHTML, "<title>")
	if start != -1 {
		start += len("<title>")
		end := strings.Index(lowerHTML[start:], "</title>")
		if end != -1 {
			title := strings.TrimSpace(doc[start : start+end])
			lower := strings.ToLower(title)
			if title != "" && lower != "unknown" && lower != "untitled" && lower != "table of contents" {
				return title
			}
		}
	}

	return ""
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	idx := newZipEntryIndex(r)

	opfPath, pkg, err := parsePackageFromIndex(idx)
	if err != nil {
		return nil, err
	}
	meta := buildMetadataFromPackage(idx, opfPath, pkg, filePath)
	spine, err := buildSpineFromPackage(idx, opfPath, pkg)
	if err != nil {
		return nil, err
	}

	for i := range spine {
		if data, aerr := getAssetFromIndex(idx, spine[i].ContentPath); aerr == nil {
			spine[i].Content = string(data)
		}
	}

	return &ebookparse.BookData{
		Metadata: *meta,
		Chapters: spine,
	}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	data, err := p.GetAsset(filePath, contentPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (p *Parser) GetAssets(filePath string, assetPaths []string) (map[string][]byte, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	idx := newZipEntryIndex(r)
	out := make(map[string][]byte, len(assetPaths))
	for _, ap := range assetPaths {
		if data, aerr := getAssetFromIndex(idx, ap); aerr == nil {
			out[ap] = data
		}
	}
	return out, nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	assetPathClean, _, _ := strings.Cut(assetPath, "#")
	assetPathClean, _, _ = strings.Cut(assetPathClean, "?")
	f, err := lookupZIPFileDirect(r.File, assetPathClean)
	if err != nil {
		return nil, err
	}
	return ebookparse.ReadZIPFileLimit(f, constants.MaxArchiveAssetSize)
}

// lookupZIPFileDirect matches zipEntryIndex.lookup precedence without allocating archive-wide maps.
func lookupZIPFileDirect(files []*zip.File, name string) (*zip.File, error) {
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	for _, f := range files {
		if f.Name == name {
			return f, nil
		}
	}
	if normTarget, ok := ebookparse.NormalizeArchiveEntryPath(name); ok {
		lowTarget := strings.ToLower(normTarget)
		var firstNorm, firstNormLower *zip.File
		for _, f := range files {
			if f.Name == normTarget {
				return f, nil
			}
			nf, nok := ebookparse.NormalizeArchiveEntryPath(f.Name)
			if !nok {
				continue
			}
			if firstNorm == nil && nf == normTarget {
				firstNorm = f
			}
			if firstNormLower == nil && strings.ToLower(nf) == lowTarget {
				firstNormLower = f
			}
		}
		if firstNorm != nil {
			return firstNorm, nil
		}
		if firstNormLower != nil {
			return firstNormLower, nil
		}
	}
	return nil, errors.New("file not found in zip: " + name)
}

func getAssetFromIndex(idx *zipEntryIndex, assetPath string) ([]byte, error) {
	assetPathClean, _, _ := strings.Cut(assetPath, "#")
	assetPathClean, _, _ = strings.Cut(assetPathClean, "?")
	f, err := idx.lookup(assetPathClean)
	if err != nil {
		return nil, err
	}
	return ebookparse.ReadZIPFileLimit(f, constants.MaxArchiveAssetSize)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	idx := newZipEntryIndex(r)

	opfPath, pkg, err := parsePackageFromIndex(idx)
	if err != nil {
		return nil, err
	}

	baseDir := posixDir(opfPath)
	var images []string
	seen := make(map[string]bool)
	for _, item := range pkg.Manifest.Items {
		if isImageManifestItem(idx, baseDir, item) {
			imgPath := resolveEPUBHref(baseDir, item.Href)
			if imgPath != "" && !seen[imgPath] {
				seen[imgPath] = true
				images = append(images, imgPath)
			}
		}
	}

	return images, nil
}

func isImageManifestItem(idx *zipEntryIndex, baseDir string, item Item) bool {
	if strings.HasPrefix(strings.ToLower(item.MediaType), "image/") {
		return true
	}
	if strings.TrimSpace(item.MediaType) != "" {
		return false
	}
	p := resolveEPUBHref(baseDir, item.Href)
	f, err := idx.lookup(p)
	if err != nil {
		return false
	}
	rc, err := f.Open()
	if err != nil {
		return false
	}
	defer rc.Close()
	buf := make([]byte, 512)
	n, _ := io.ReadFull(rc, buf)
	return strings.HasPrefix(http.DetectContentType(buf[:n]), "image/")
}

func findOPFPath(idx *zipEntryIndex) (string, error) {
	containerFile, err := idx.lookup("META-INF/container.xml")
	if err == nil {
		rc, oerr := containerFile.Open()
		if oerr == nil {
			var container Container
			derr := decodeXML(rc, &container)
			_ = rc.Close()
			if derr == nil {
				for _, rf := range container.Rootfiles {
					mt := strings.ToLower(strings.TrimSpace(rf.MediaType))
					if mt == "application/oebps-package+xml" || (mt == "" && strings.HasSuffix(strings.ToLower(rf.FullPath), ".opf")) {
						if norm, ok := ebookparse.NormalizeArchiveEntryPath(rf.FullPath); ok {
							return norm, nil
						}
					}
				}
				if len(container.Rootfiles) > 0 {
					if norm, ok := ebookparse.NormalizeArchiveEntryPath(container.Rootfiles[0].FullPath); ok {
						return norm, nil
					}
				}
			}
		}
	}

	// Fallback: scan archive for any .opf file if container.xml is missing or malformed.
	for _, f := range idx.files {
		if strings.HasSuffix(strings.ToLower(f.Name), ".opf") {
			if norm, ok := ebookparse.NormalizeArchiveEntryPath(f.Name); ok {
				return norm, nil
			}
		}
	}
	return "", errors.New("no OPF file found")
}

func looksLikeImagePath(href string) bool {
	ext := strings.ToLower(path.Ext(strings.SplitN(href, "?", 2)[0]))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".svg", ".avif":
		return true
	}
	return false
}

func resolveEPUBHref(baseDir string, href string) string {
	href, _, _ = strings.Cut(strings.TrimSpace(href), "#")
	href, _, _ = strings.Cut(href, "?")
	href = strings.ReplaceAll(href, "\\", "/")
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	if strings.HasPrefix(href, "/") {
		norm, _ := ebookparse.NormalizeArchiveEntryPath(strings.TrimLeft(href, "/"))
		return norm
	}
	joined := path.Join(baseDir, href)
	norm, _ := ebookparse.NormalizeArchiveEntryPath(joined)
	return norm
}

func resolveEPUBHrefWithAnchor(baseDir string, rawHref string) string {
	rawHref = strings.TrimSpace(rawHref)
	parts := strings.SplitN(rawHref, "#", 2)
	resolvedPath := resolveEPUBHref(baseDir, parts[0])
	if len(parts) > 1 && parts[1] != "" {
		return resolvedPath + "#" + parts[1]
	}
	return resolvedPath
}
