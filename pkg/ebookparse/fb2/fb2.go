package fb2

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"os"
	"strings"

	"novelhub/pkg/constants"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
)

const maxFB2FileBytes = 256 << 20

type Parser struct{}

type fictionBook struct {
	Description fb2Description `xml:"description"`
	Bodies      []fb2Body      `xml:"body"`
	Binaries    []fb2Binary    `xml:"binary"`
}

type fb2Description struct {
	TitleInfo   fb2TitleInfo   `xml:"title-info"`
	PublishInfo fb2PublishInfo `xml:"publish-info"`
}

type fb2TitleInfo struct {
	Genres     []string      `xml:"genre"`
	Authors    []fb2Author   `xml:"author"`
	BookTitle  string        `xml:"book-title"`
	Annotation fb2Annotation `xml:"annotation"`
	Keywords   string        `xml:"keywords"`
	Date       fb2Date       `xml:"date"`
	Lang       string        `xml:"lang"`
	Sequences  []fb2Sequence `xml:"sequence"`
	Coverpage  fb2Coverpage  `xml:"coverpage"`
}

type fb2PublishInfo struct {
	BookName  string `xml:"book-name"`
	Publisher string `xml:"publisher"`
	City      string `xml:"city"`
	Year      string `xml:"year"`
	ISBN      string `xml:"isbn"`
}

type fb2Date struct {
	Value string `xml:"value,attr"`
	Text  string `xml:",chardata"`
}

type fb2Author struct {
	FirstName  string `xml:"first-name"`
	MiddleName string `xml:"middle-name"`
	LastName   string `xml:"last-name"`
	NickName   string `xml:"nickname"`
}

type fb2Annotation struct {
	Paragraphs []fb2Paragraph `xml:"p"`
}

type fb2Sequence struct {
	Name   string `xml:"name,attr"`
	Number string `xml:"number,attr"`
}

type fb2Coverpage struct {
	Images []fb2Image `xml:"image"`
}

type fb2Body struct {
	Name     string       `xml:"name,attr"`
	Title    fb2Title     `xml:"title"`
	Sections []fb2Section `xml:"section"`
}

type fb2BlockKind uint8

const (
	blockParagraph fb2BlockKind = iota + 1
	blockSubtitle
	blockImage
	blockEmptyLine
	blockPoem
	blockCite
	blockEpigraph
	blockTable
	blockSection
	blockVerse
	blockTextAuthor
	blockDate
)

type fb2Block struct {
	Kind       fb2BlockKind
	Paragraph  fb2Paragraph
	Image      fb2Image
	Poem       *fb2Poem
	Epigraph   *fb2Epigraph
	Cite       *fb2Cite
	Table      *fb2Table
	Section    *fb2Section
	TextAuthor fb2Paragraph
	Date       string
}

type fb2Section struct {
	ID         string
	Title      fb2Title
	Epigraphs  []fb2Epigraph
	Blocks     []fb2Block
	Paragraphs []fb2Paragraph
	Subtitles  []fb2Paragraph
	Images     []fb2Image
	Sections   []fb2Section
}

type fb2Epigraph struct {
	ID         string
	Paragraphs []fb2Paragraph
	Blocks     []fb2Block
}

type fb2Cite struct {
	ID         string
	Blocks     []fb2Block
	TextAuthor []fb2Paragraph
}

type fb2Poem struct {
	ID         string
	Title      fb2Title
	Epigraphs  []fb2Epigraph
	Stanzas    []fb2Stanza
	TextAuthor []fb2Paragraph
	Date       string
}

type fb2Stanza struct {
	Title    fb2Title
	Subtitle fb2Paragraph
	Verses   []fb2Paragraph
}

type fb2Table struct {
	ID   string
	Rows []fb2TableRow
}

type fb2TableRow struct {
	Align string
	Cells []fb2TableCell
}

type fb2TableCell struct {
	IsHeader bool
	ColSpan  string
	RowSpan  string
	Align    string
	VAlign   string
	Paragraph fb2Paragraph
}

type fb2Title struct {
	Paragraphs []fb2Paragraph `xml:"p"`
}

type fb2Paragraph struct {
	ID       string `xml:"id,attr"`
	InnerXML string `xml:",innerxml"`
	Text     string `xml:",chardata"`
}

type fb2Image struct {
	Href string
	Alt  string
}

type fb2Binary struct {
	ID          string `xml:"id,attr"`
	ContentType string `xml:"content-type,attr"`
	Data        string `xml:",chardata"`
}

func NewParser() *Parser {
	return &Parser{}
}

func (s *fb2Section) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		if attr.Name.Local == "id" {
			s.ID = attr.Value
			break
		}
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "title":
				var t fb2Title
				if err := decoder.DecodeElement(&t, &el); err != nil {
					return err
				}
				s.Title = t
			case "epigraph":
				var ep fb2Epigraph
				if err := decoder.DecodeElement(&ep, &el); err != nil {
					return err
				}
				s.Epigraphs = append(s.Epigraphs, ep)
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockEpigraph, Epigraph: &ep})
			case "image":
				var img fb2Image
				if err := img.UnmarshalXML(decoder, el); err != nil {
					return err
				}
				s.Images = append(s.Images, img)
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockImage, Image: img})
			case "subtitle":
				var sub fb2Paragraph
				if err := decoder.DecodeElement(&sub, &el); err != nil {
					return err
				}
				s.Subtitles = append(s.Subtitles, sub)
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockSubtitle, Paragraph: sub})
			case "p":
				var p fb2Paragraph
				if err := decoder.DecodeElement(&p, &el); err != nil {
					return err
				}
				s.Paragraphs = append(s.Paragraphs, p)
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockParagraph, Paragraph: p})
			case "empty-line":
				if err := decoder.Skip(); err != nil {
					return err
				}
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockEmptyLine})
			case "poem":
				var poem fb2Poem
				if err := decoder.DecodeElement(&poem, &el); err != nil {
					return err
				}
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockPoem, Poem: &poem})
			case "cite":
				var cite fb2Cite
				if err := decoder.DecodeElement(&cite, &el); err != nil {
					return err
				}
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockCite, Cite: &cite})
			case "table":
				var tbl fb2Table
				if err := decoder.DecodeElement(&tbl, &el); err != nil {
					return err
				}
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockTable, Table: &tbl})
			case "section":
				var child fb2Section
				if err := child.UnmarshalXML(decoder, el); err != nil {
					return err
				}
				s.Sections = append(s.Sections, child)
				childCopy := child
				s.Blocks = append(s.Blocks, fb2Block{Kind: blockSection, Section: &childCopy})
			default:
				if err := decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (ep *fb2Epigraph) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		if attr.Name.Local == "id" {
			ep.ID = attr.Value
			break
		}
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "p":
				var p fb2Paragraph
				if err := decoder.DecodeElement(&p, &el); err != nil {
					return err
				}
				ep.Paragraphs = append(ep.Paragraphs, p)
				ep.Blocks = append(ep.Blocks, fb2Block{Kind: blockParagraph, Paragraph: p})
			case "poem":
				var poem fb2Poem
				if err := decoder.DecodeElement(&poem, &el); err != nil {
					return err
				}
				ep.Blocks = append(ep.Blocks, fb2Block{Kind: blockPoem, Poem: &poem})
			case "cite":
				var cite fb2Cite
				if err := decoder.DecodeElement(&cite, &el); err != nil {
					return err
				}
				ep.Blocks = append(ep.Blocks, fb2Block{Kind: blockCite, Cite: &cite})
			case "empty-line":
				if err := decoder.Skip(); err != nil {
					return err
				}
				ep.Blocks = append(ep.Blocks, fb2Block{Kind: blockEmptyLine})
			case "text-author":
				var ta fb2Paragraph
				if err := decoder.DecodeElement(&ta, &el); err != nil {
					return err
				}
				ep.Blocks = append(ep.Blocks, fb2Block{Kind: blockTextAuthor, TextAuthor: ta})
			default:
				if err := decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (c *fb2Cite) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		if attr.Name.Local == "id" {
			c.ID = attr.Value
			break
		}
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "p":
				var p fb2Paragraph
				if err := decoder.DecodeElement(&p, &el); err != nil {
					return err
				}
				c.Blocks = append(c.Blocks, fb2Block{Kind: blockParagraph, Paragraph: p})
			case "subtitle":
				var sub fb2Paragraph
				if err := decoder.DecodeElement(&sub, &el); err != nil {
					return err
				}
				c.Blocks = append(c.Blocks, fb2Block{Kind: blockSubtitle, Paragraph: sub})
			case "poem":
				var poem fb2Poem
				if err := decoder.DecodeElement(&poem, &el); err != nil {
					return err
				}
				c.Blocks = append(c.Blocks, fb2Block{Kind: blockPoem, Poem: &poem})
			case "empty-line":
				if err := decoder.Skip(); err != nil {
					return err
				}
				c.Blocks = append(c.Blocks, fb2Block{Kind: blockEmptyLine})
			case "table":
				var tbl fb2Table
				if err := decoder.DecodeElement(&tbl, &el); err != nil {
					return err
				}
				c.Blocks = append(c.Blocks, fb2Block{Kind: blockTable, Table: &tbl})
			case "text-author":
				var ta fb2Paragraph
				if err := decoder.DecodeElement(&ta, &el); err != nil {
					return err
				}
				c.TextAuthor = append(c.TextAuthor, ta)
				c.Blocks = append(c.Blocks, fb2Block{Kind: blockTextAuthor, TextAuthor: ta})
			default:
				if err := decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (poem *fb2Poem) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		if attr.Name.Local == "id" {
			poem.ID = attr.Value
			break
		}
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "title":
				var t fb2Title
				if err := decoder.DecodeElement(&t, &el); err != nil {
					return err
				}
				poem.Title = t
			case "epigraph":
				var ep fb2Epigraph
				if err := decoder.DecodeElement(&ep, &el); err != nil {
					return err
				}
				poem.Epigraphs = append(poem.Epigraphs, ep)
			case "stanza":
				var st fb2Stanza
				if err := decoder.DecodeElement(&st, &el); err != nil {
					return err
				}
				poem.Stanzas = append(poem.Stanzas, st)
			case "text-author":
				var ta fb2Paragraph
				if err := decoder.DecodeElement(&ta, &el); err != nil {
					return err
				}
				poem.TextAuthor = append(poem.TextAuthor, ta)
			case "date":
				var d fb2Date
				if err := decoder.DecodeElement(&d, &el); err != nil {
					return err
				}
				if val := clean(d.Text); val != "" {
					poem.Date = val
				} else if val := clean(d.Value); val != "" {
					poem.Date = val
				}
			default:
				if err := decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (st *fb2Stanza) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "title":
				var t fb2Title
				if err := decoder.DecodeElement(&t, &el); err != nil {
					return err
				}
				st.Title = t
			case "subtitle":
				var sub fb2Paragraph
				if err := decoder.DecodeElement(&sub, &el); err != nil {
					return err
				}
				st.Subtitle = sub
			case "v":
				var v fb2Paragraph
				if err := decoder.DecodeElement(&v, &el); err != nil {
					return err
				}
				st.Verses = append(st.Verses, v)
			default:
				if err := decoder.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (tbl *fb2Table) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		if attr.Name.Local == "id" {
			tbl.ID = attr.Value
			break
		}
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "tr" {
				var row fb2TableRow
				if err := decoder.DecodeElement(&row, &el); err != nil {
					return err
				}
				tbl.Rows = append(tbl.Rows, row)
			} else if err := decoder.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (row *fb2TableRow) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		if attr.Name.Local == "align" {
			row.Align = attr.Value
		}
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "td" || el.Name.Local == "th" {
				cell := fb2TableCell{IsHeader: el.Name.Local == "th"}
				for _, attr := range el.Attr {
					switch attr.Name.Local {
					case "colspan":
						cell.ColSpan = attr.Value
					case "rowspan":
						cell.RowSpan = attr.Value
					case "align":
						cell.Align = attr.Value
					case "valign":
						cell.VAlign = attr.Value
					}
				}
				var p fb2Paragraph
				if err := decoder.DecodeElement(&p, &el); err != nil {
					return err
				}
				cell.Paragraph = p
				row.Cells = append(row.Cells, cell)
			} else if err := decoder.Skip(); err != nil {
				return err
			}
		case xml.EndElement:
			if el.Name == start.Name {
				return nil
			}
		}
	}
}

func (img *fb2Image) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "href":
			img.Href = strings.TrimPrefix(strings.TrimSpace(attr.Value), "#")
		case "alt":
			img.Alt = attr.Value
		}
	}
	return decoder.Skip()
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return nil, err
	}
	return buildFB2Metadata(book, filePath), nil
}

func buildFB2Metadata(book *fictionBook, filePath string) *ebookparse.BookMetadata {
	info := book.Description.TitleInfo
	pub := book.Description.PublishInfo

	subjects := cleanList(info.Genres)
	if kw := strings.TrimSpace(info.Keywords); kw != "" {
		seen := make(map[string]bool, len(subjects))
		for _, s := range subjects {
			seen[strings.ToLower(s)] = true
		}
		for _, part := range strings.Split(kw, ",") {
			if s := clean(part); s != "" && !seen[strings.ToLower(s)] {
				seen[strings.ToLower(s)] = true
				subjects = append(subjects, s)
			}
		}
	}

	dateStr := clean(info.Date.Text)
	if dateStr == "" {
		dateStr = clean(info.Date.Value)
	}
	if dateStr == "" {
		dateStr = clean(pub.Year)
	}

	meta := &ebookparse.BookMetadata{
		Title:       clean(info.BookTitle),
		Author:      strings.Join(authorNames(info.Authors), ", "),
		Description: annotationText(info.Annotation),
		Publisher:   clean(pub.Publisher),
		Language:    clean(info.Lang),
		Date:        dateStr,
		Subjects:    subjects,
	}
	if meta.Title == "" {
		meta.Title = ebookparse.TitleFromPath(filePath)
	}
	if len(info.Sequences) > 0 {
		meta.Series = clean(info.Sequences[0].Name)
		meta.SeriesIndex = clean(info.Sequences[0].Number)
	}
	if coverID := firstCoverID(info.Coverpage); coverID != "" {
		if data, contentType, ok := findBinary(book, coverID); ok && len(data) > 0 {
			meta.CoverData = data
			meta.CoverType = ebookparse.NormalizeImageMIME(contentType, data)
		}
	}
	if len(meta.CoverData) == 0 && len(book.Binaries) > 0 {
		for _, b := range book.Binaries {
			if data, contentType, ok := findBinary(book, b.ID); ok && len(data) > 0 {
				meta.CoverData = data
				meta.CoverType = ebookparse.NormalizeImageMIME(contentType, data)
				break
			}
		}
	}

	metaPayload := map[string]any{
		"title":       meta.Title,
		"creator":     meta.Author,
		"description": meta.Description,
		"publisher":   meta.Publisher,
		"language":    meta.Language,
		"date":        meta.Date,
		"subject":     meta.Subjects,
		"series":      meta.Series,
		"seriesIndex": meta.SeriesIndex,
		"format":      "fb2",
	}
	if isbn := clean(pub.ISBN); isbn != "" {
		metaPayload["isbn"] = isbn
	}
	metaJSON, _ := jsonx.MarshalString(metaPayload)
	meta.MetadataJSON = metaJSON

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return nil, err
	}
	return buildFB2Spine(book, filePath), nil
}

func buildFB2Spine(book *fictionBook, filePath string) []ebookparse.ChapterData {
	sections := allSections(book)
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for index, section := range sections {
		title := sectionTitle(section)
		if title == "" {
			title = fmt.Sprintf("Section %d", index+1)
		}
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       title,
			ContentPath: fmt.Sprintf("section:%d", index),
			Index:       index,
		})
	}
	if len(chapters) == 0 {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       ebookparse.TitleFromPath(filePath),
			ContentPath: "section:0",
			Index:       0,
		})
	}
	return chapters
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return nil, err
	}
	meta := buildFB2Metadata(book, filePath)
	chapters := buildFB2Spine(book, filePath)
	sections := allSections(book)
	sectionIndexByID := buildFB2SectionIndexMap(sections)

	for i := range chapters {
		chapters[i].Content = renderFB2SectionHTML(book, sections, sectionIndexByID, chapters[i].Index)
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return "", err
	}
	sections := allSections(book)
	index := 0
	if strings.HasPrefix(contentPath, "section:") {
		_, _ = fmt.Sscanf(contentPath, "section:%d", &index)
	}
	if len(sections) > 0 && (index < 0 || index >= len(sections)) {
		return "", fmt.Errorf("fb2 section %d not found", index)
	}
	sectionIndexByID := buildFB2SectionIndexMap(sections)
	return renderFB2SectionHTML(book, sections, sectionIndexByID, index), nil
}

func renderFB2SectionHTML(book *fictionBook, sections []fb2Section, sectionIndexByID map[string]int, index int) string {
	var out strings.Builder
	out.WriteString(`<article class="novelhub-fb2">`)
	if len(sections) == 0 {
		for _, body := range book.Bodies {
			writeTitle(&out, body.Title, 1)
			for _, section := range body.Sections {
				writeSection(&out, section, 2, 0, sectionIndexByID)
			}
		}
	} else if index >= 0 && index < len(sections) {
		writeSection(&out, sections[index], 1, index, sectionIndexByID)
	}
	out.WriteString(`</article>`)
	return out.String()
}

func (p *Parser) GetAssets(filePath string, assetPaths []string) (map[string][]byte, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(assetPaths))
	byID := make(map[string]*fb2Binary, len(book.Binaries))
	for i := range book.Binaries {
		b := &book.Binaries[i]
		byID[strings.ToLower(b.ID)] = b
	}
	for _, ap := range assetPaths {
		id := strings.TrimPrefix(ap, "images/")
		id = strings.TrimPrefix(id, "#")
		b := byID[strings.ToLower(id)]
		if b == nil {
			continue
		}
		raw := b.Data
		if strings.ContainsAny(raw, " \t\r\n") {
			raw = strings.Join(strings.Fields(raw), "")
		}
		data, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || int64(len(data)) > constants.MaxArchiveAssetSize {
			continue
		}
		out[ap] = data
	}
	return out, nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return nil, err
	}
	id := strings.TrimPrefix(assetPath, "images/")
	id = strings.TrimPrefix(id, "#")
	if data, _, ok := findBinary(book, id); ok {
		return data, nil
	}
	return nil, fmt.Errorf("fb2 asset %q not found", assetPath)
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	book, err := readFB2(filePath)
	if err != nil {
		return nil, err
	}
	images := make([]string, 0, len(book.Binaries))
	for _, binary := range book.Binaries {
		if strings.HasPrefix(strings.ToLower(binary.ContentType), "image/") || len(binary.Data) > 0 {
			if strings.HasPrefix(strings.ToLower(binary.ContentType), "image/") {
				images = append(images, "images/"+binary.ID)
			}
		}
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func readFB2(filePath string) (*fictionBook, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("read fb2: %w", err)
	}
	defer f.Close()

	data, err := ebookparse.ReadAllLimit(f, maxFB2FileBytes)
	if err != nil {
		return nil, fmt.Errorf("read fb2: %w", err)
	}
	var book fictionBook
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = ebookparse.XMLCharsetReader
	if err := decoder.Decode(&book); err != nil {
		return nil, fmt.Errorf("decode fb2: %w", err)
	}
	return &book, nil
}

// allSections collects reading body sections followed by notes/comments bodies as note chapters
// so footnote links target real rendered sections cleanly.
func allSections(book *fictionBook) []fb2Section {
	if book == nil {
		return nil
	}
	var main []fb2Section
	var notes []fb2Section
	for _, body := range book.Bodies {
		if strings.EqualFold(body.Name, "notes") || strings.EqualFold(body.Name, "comments") {
			if len(body.Sections) > 0 {
				blocks := make([]fb2Block, 0, len(body.Sections))
				for i := range body.Sections {
					secCopy := body.Sections[i]
					blocks = append(blocks, fb2Block{Kind: blockSection, Section: &secCopy})
				}
				notes = append(notes, fb2Section{
					Title:    notesBodyTitle(body),
					Sections: body.Sections,
					Blocks:   blocks,
				})
			}
			continue
		}
		main = append(main, body.Sections...)
	}
	return append(main, notes...)
}

func notesBodyTitle(body fb2Body) fb2Title {
	if len(titleParagraphs(body.Title)) > 0 {
		return body.Title
	}
	label := "Notes"
	if strings.EqualFold(body.Name, "comments") {
		label = "Comments"
	}
	return fb2Title{Paragraphs: []fb2Paragraph{{Text: label}}}
}

func sectionTitle(section fb2Section) string {
	if t := clean(strings.Join(titleParagraphs(section.Title), " ")); t != "" {
		return t
	}
	if len(section.Subtitles) > 0 {
		if sub := clean(stripXML(section.Subtitles[0])); sub != "" && len([]rune(sub)) <= 120 {
			return sub
		}
	}
	if len(section.Paragraphs) > 0 {
		pText := clean(stripXML(section.Paragraphs[0]))
		if isHeadingLikeText(pText) {
			return pText
		}
	}
	if len(section.Sections) > 0 {
		if subTitle := sectionTitle(section.Sections[0]); subTitle != "" {
			return subTitle
		}
	}
	return ""
}

func isHeadingLikeText(s string) bool {
	if s == "" || len([]rune(s)) > 100 {
		return false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "chapter") ||
		strings.HasPrefix(lower, "chương") ||
		strings.HasPrefix(lower, "part") ||
		strings.HasPrefix(lower, "book") ||
		strings.HasPrefix(lower, "section") ||
		strings.HasPrefix(lower, "act") ||
		strings.HasPrefix(lower, "scene") ||
		strings.HasPrefix(lower, "prologue") ||
		strings.HasPrefix(lower, "epilogue") ||
		strings.HasPrefix(lower, "introduction") ||
		strings.HasPrefix(lower, "conclusion") ||
		strings.HasPrefix(lower, "appendix") ||
		strings.HasPrefix(lower, "contents") ||
		strings.HasPrefix(lower, "illustration") {
		return true
	}
	if len([]rune(s)) <= 60 && !strings.Contains(s, ". ") && !strings.Contains(s, ", ") {
		return true
	}
	return false
}

func writeSection(out *strings.Builder, section fb2Section, level int, currentTopIndex int, sectionIndexByID map[string]int) {
	if level < 1 {
		level = 1
	}
	if level > 6 {
		level = 6
	}
	out.WriteString("<section")
	if section.ID != "" {
		out.WriteString(` id="`)
		out.WriteString(html.EscapeString(section.ID))
		out.WriteString(`"`)
	}
	out.WriteString(">")
	hasExplicitTitle := len(titleParagraphs(section.Title)) > 0
	writeTitle(out, section.Title, level)

	// Render blocks in exact document order when available (via UnmarshalXML).
	promotedFirstHeading := false
	prevEmptyLine := false
	for idx, blk := range section.Blocks {
		if blk.Kind != blockEmptyLine {
			prevEmptyLine = false
		}
		switch blk.Kind {
		case blockEmptyLine:
			if !prevEmptyLine {
				out.WriteString(`<div class="fb2-empty-line" aria-hidden="true"><br /></div>`)
				prevEmptyLine = true
			}
		case blockEpigraph:
			if blk.Epigraph != nil {
				writeEpigraph(out, *blk.Epigraph, currentTopIndex, sectionIndexByID)
			}
		case blockImage:
			writeImage(out, blk.Image)
		case blockSubtitle:
			tag := fmt.Sprintf("h%d", min(level+1, 6))
			out.WriteString("<" + tag + ">")
			out.WriteString(inlineXMLToHTML(blk.Paragraph, currentTopIndex, sectionIndexByID))
			out.WriteString("</" + tag + ">")
		case blockParagraph:
			if !hasExplicitTitle && !promotedFirstHeading && idx <= 1 {
				plain := clean(stripXML(blk.Paragraph))
				if plain != "" && isHeadingLikeText(plain) && !strings.Contains(strings.ToLower(blk.Paragraph.InnerXML), "<image") {
					promotedFirstHeading = true
					tag := fmt.Sprintf("h%d", min(level, 6))
					out.WriteString("<" + tag + ">")
					out.WriteString(html.EscapeString(plain))
					out.WriteString("</" + tag + ">")
					continue
				}
			}
			writeParagraphOrFigure(out, blk.Paragraph, currentTopIndex, sectionIndexByID)
		case blockPoem:
			if blk.Poem != nil {
				writePoem(out, *blk.Poem, currentTopIndex, sectionIndexByID)
			}
		case blockCite:
			if blk.Cite != nil {
				writeCite(out, *blk.Cite, currentTopIndex, sectionIndexByID)
			}
		case blockTable:
			if blk.Table != nil {
				writeTable(out, *blk.Table, currentTopIndex, sectionIndexByID)
			}
		case blockSection:
			if blk.Section != nil {
				writeSection(out, *blk.Section, level+1, currentTopIndex, sectionIndexByID)
			}
		}
	}

	out.WriteString("</section>")
}

func writeParagraphOrFigure(out *strings.Builder, paragraph fb2Paragraph, currentTopIndex int, sectionIndexByID map[string]int) {
	inner := inlineXMLToHTML(paragraph, currentTopIndex, sectionIndexByID)
	trimmed := strings.TrimSpace(inner)
	// Avoid empty <p></p> tags or nesting <figure> inside <p>.
	if trimmed == "" {
		return
	}
	if strings.HasPrefix(trimmed, "<figure") && strings.HasSuffix(trimmed, "</figure>") && !strings.Contains(trimmed, "</figure><") {
		out.WriteString(trimmed)
		return
	}
	out.WriteString("<p")
	if paragraph.ID != "" {
		out.WriteString(` id="`)
		out.WriteString(html.EscapeString(paragraph.ID))
		out.WriteString(`"`)
	}
	out.WriteString(">")
	out.WriteString(trimmed)
	out.WriteString("</p>")
}

func writeEpigraph(out *strings.Builder, ep fb2Epigraph, currentTopIndex int, sectionIndexByID map[string]int) {
	out.WriteString(`<blockquote class="fb2-epigraph"`)
	if ep.ID != "" {
		out.WriteString(` id="` + html.EscapeString(ep.ID) + `"`)
	}
	out.WriteString(">")
	for _, blk := range ep.Blocks {
		switch blk.Kind {
		case blockParagraph:
			writeParagraphOrFigure(out, blk.Paragraph, currentTopIndex, sectionIndexByID)
		case blockPoem:
			if blk.Poem != nil {
				writePoem(out, *blk.Poem, currentTopIndex, sectionIndexByID)
			}
		case blockCite:
			if blk.Cite != nil {
				writeCite(out, *blk.Cite, currentTopIndex, sectionIndexByID)
			}
		case blockTextAuthor:
			out.WriteString(`<footer class="fb2-text-author">— ` + inlineXMLToHTML(blk.TextAuthor, currentTopIndex, sectionIndexByID) + `</footer>`)
		case blockEmptyLine:
			out.WriteString(`<div class="fb2-empty-line"><br /></div>`)
		}
	}
	out.WriteString("</blockquote>")
}

func writeCite(out *strings.Builder, c fb2Cite, currentTopIndex int, sectionIndexByID map[string]int) {
	out.WriteString(`<blockquote class="fb2-cite"`)
	if c.ID != "" {
		out.WriteString(` id="` + html.EscapeString(c.ID) + `"`)
	}
	out.WriteString(">")
	for _, blk := range c.Blocks {
		switch blk.Kind {
		case blockParagraph:
			writeParagraphOrFigure(out, blk.Paragraph, currentTopIndex, sectionIndexByID)
		case blockSubtitle:
			out.WriteString(`<h4>` + inlineXMLToHTML(blk.Paragraph, currentTopIndex, sectionIndexByID) + `</h4>`)
		case blockPoem:
			if blk.Poem != nil {
				writePoem(out, *blk.Poem, currentTopIndex, sectionIndexByID)
			}
		case blockTable:
			if blk.Table != nil {
				writeTable(out, *blk.Table, currentTopIndex, sectionIndexByID)
			}
		case blockTextAuthor:
			out.WriteString(`<footer class="fb2-text-author">— ` + inlineXMLToHTML(blk.TextAuthor, currentTopIndex, sectionIndexByID) + `</footer>`)
		case blockEmptyLine:
			out.WriteString(`<div class="fb2-empty-line"><br /></div>`)
		}
	}
	out.WriteString("</blockquote>")
}

func writePoem(out *strings.Builder, poem fb2Poem, currentTopIndex int, sectionIndexByID map[string]int) {
	out.WriteString(`<div class="fb2-poem"`)
	if poem.ID != "" {
		out.WriteString(` id="` + html.EscapeString(poem.ID) + `"`)
	}
	out.WriteString(">")
	writeTitle(out, poem.Title, 3)
	for _, ep := range poem.Epigraphs {
		writeEpigraph(out, ep, currentTopIndex, sectionIndexByID)
	}
	for _, stanza := range poem.Stanzas {
		out.WriteString(`<div class="fb2-stanza">`)
		writeTitle(out, stanza.Title, 4)
		if st := inlineXMLToHTML(stanza.Subtitle, currentTopIndex, sectionIndexByID); st != "" {
			out.WriteString(`<h5>` + st + `</h5>`)
		}
		for _, v := range stanza.Verses {
			out.WriteString(`<p class="fb2-verse"`)
			if v.ID != "" {
				out.WriteString(` id="` + html.EscapeString(v.ID) + `"`)
			}
			out.WriteString(`>` + inlineXMLToHTML(v, currentTopIndex, sectionIndexByID) + `</p>`)
		}
		out.WriteString(`</div>`)
	}
	for _, ta := range poem.TextAuthor {
		out.WriteString(`<p class="fb2-text-author">— ` + inlineXMLToHTML(ta, currentTopIndex, sectionIndexByID) + `</p>`)
	}
	if poem.Date != "" {
		out.WriteString(`<p class="fb2-poem-date">` + html.EscapeString(poem.Date) + `</p>`)
	}
	out.WriteString("</div>")
}

func writeTable(out *strings.Builder, tbl fb2Table, currentTopIndex int, sectionIndexByID map[string]int) {
	out.WriteString(`<div style="overflow-x:auto"><table border="1" cellspacing="0" cellpadding="6" style="border-collapse:collapse;width:100%"`)
	if tbl.ID != "" {
		out.WriteString(` id="` + html.EscapeString(tbl.ID) + `"`)
	}
	out.WriteString(">")
	for _, row := range tbl.Rows {
		out.WriteString("<tr")
		if row.Align != "" {
			out.WriteString(` align="` + html.EscapeString(row.Align) + `"`)
		}
		out.WriteString(">")
		for _, cell := range row.Cells {
			tag := "td"
			if cell.IsHeader {
				tag = "th"
			}
			out.WriteString("<" + tag)
			if cell.ColSpan != "" {
				out.WriteString(` colspan="` + html.EscapeString(cell.ColSpan) + `"`)
			}
			if cell.RowSpan != "" {
				out.WriteString(` rowspan="` + html.EscapeString(cell.RowSpan) + `"`)
			}
			if cell.Align != "" {
				out.WriteString(` align="` + html.EscapeString(cell.Align) + `"`)
			}
			out.WriteString(">")
			out.WriteString(inlineXMLToHTML(cell.Paragraph, currentTopIndex, sectionIndexByID))
			out.WriteString("</" + tag + ">")
		}
		out.WriteString("</tr>")
	}
	out.WriteString("</table></div>")
}

func writeTitle(out *strings.Builder, title fb2Title, level int) {
	paragraphs := titleParagraphs(title)
	if len(paragraphs) == 0 {
		return
	}
	if level < 1 {
		level = 1
	}
	if level > 6 {
		level = 6
	}
	out.WriteString("<h")
	out.WriteByte(byte('0' + level))
	out.WriteString(">")
	out.WriteString(html.EscapeString(strings.Join(paragraphs, " ")))
	out.WriteString("</h")
	out.WriteByte(byte('0' + level))
	out.WriteString(">")
}

func writeImageTag(out *strings.Builder, image fb2Image) {
	if image.Href == "" {
		return
	}
	out.WriteString(`<img src="images/`)
	out.WriteString(html.EscapeString(image.Href))
	if image.Alt != "" {
		out.WriteString(`" alt="` + html.EscapeString(image.Alt))
	}
	out.WriteString(`" loading="lazy" />`)
}

func writeImage(out *strings.Builder, image fb2Image) {
	if image.Href == "" {
		return
	}
	out.WriteString(`<figure>`)
	writeImageTag(out, image)
	out.WriteString(`</figure>`)
}

func inlineXMLToHTML(paragraph fb2Paragraph, currentTopIndex int, sectionIndexByID map[string]int) string {
	value := strings.TrimSpace(paragraph.InnerXML)
	if value == "" {
		return html.EscapeString(clean(paragraph.Text))
	}
	if !strings.ContainsAny(value, "<&") {
		return html.EscapeString(value)
	}
	decoder := xml.NewDecoder(strings.NewReader("<root>" + value + "</root>"))
	decoder.CharsetReader = ebookparse.XMLCharsetReader
	var out strings.Builder
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return html.EscapeString(clean(paragraph.Text))
		}
		switch t := token.(type) {
		case xml.CharData:
			out.WriteString(html.EscapeString(string(t)))
		case xml.StartElement:
			switch t.Name.Local {
			case "strong":
				out.WriteString("<strong>")
			case "emphasis":
				out.WriteString("<em>")
			case "strikethrough":
				out.WriteString("<s>")
			case "sub":
				out.WriteString("<sub>")
			case "sup":
				out.WriteString("<sup>")
			case "code":
				out.WriteString("<code>")
			case "a":
				out.WriteString(`<a href="`)
				out.WriteString(html.EscapeString(fb2LinkHref(t.Attr, currentTopIndex, sectionIndexByID)))
				out.WriteString(`">`)
			case "image":
				var image fb2Image
				for _, attr := range t.Attr {
					switch attr.Name.Local {
					case "href":
						image.Href = strings.TrimPrefix(attr.Value, "#")
					case "alt":
						image.Alt = attr.Value
					}
				}
				writeImageTag(&out, image)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "strong":
				out.WriteString("</strong>")
			case "emphasis":
				out.WriteString("</em>")
			case "strikethrough":
				out.WriteString("</s>")
			case "sub":
				out.WriteString("</sub>")
			case "sup":
				out.WriteString("</sup>")
			case "code":
				out.WriteString("</code>")
			case "a":
				out.WriteString("</a>")
			}
		}
	}
	return strings.TrimSpace(out.String())
}

func fb2LinkHref(attrs []xml.Attr, currentTopIndex int, sectionIndexByID map[string]int) string {
	for _, attr := range attrs {
		if attr.Name.Local != "href" {
			continue
		}
		value := strings.TrimSpace(attr.Value)
		if value == "" {
			return "#"
		}
		if strings.HasPrefix(value, "#") {
			targetID := strings.TrimPrefix(value, "#")
			if targetIndex, ok := sectionIndexByID[targetID]; ok {
				if targetIndex == currentTopIndex {
					return "#" + targetID
				}
				return fmt.Sprintf("section:%d#%s", targetIndex, targetID)
			}
			return "#" + targetID
		}
		lower := strings.ToLower(value)
		if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") {
			return "#"
		}
		return value
	}
	return "#"
}

func buildFB2SectionIndexMap(sections []fb2Section) map[string]int {
	indexByID := make(map[string]int)
	for idx, section := range sections {
		collectFB2SectionIDs(section, idx, indexByID)
	}
	return indexByID
}

func collectFB2SectionIDs(section fb2Section, topIndex int, indexByID map[string]int) {
	if section.ID != "" {
		indexByID[section.ID] = topIndex
	}
	for _, ep := range section.Epigraphs {
		if ep.ID != "" {
			indexByID[ep.ID] = topIndex
		}
		for _, p := range ep.Paragraphs {
			if p.ID != "" {
				indexByID[p.ID] = topIndex
			}
		}
	}
	for _, paragraph := range section.Paragraphs {
		if paragraph.ID != "" {
			indexByID[paragraph.ID] = topIndex
		}
	}
	for _, subtitle := range section.Subtitles {
		if subtitle.ID != "" {
			indexByID[subtitle.ID] = topIndex
		}
	}
	for _, blk := range section.Blocks {
		if blk.Kind == blockCite && blk.Cite != nil && blk.Cite.ID != "" {
			indexByID[blk.Cite.ID] = topIndex
		}
		if blk.Kind == blockPoem && blk.Poem != nil && blk.Poem.ID != "" {
			indexByID[blk.Poem.ID] = topIndex
		}
		if blk.Kind == blockTable && blk.Table != nil && blk.Table.ID != "" {
			indexByID[blk.Table.ID] = topIndex
		}
	}
	for _, child := range section.Sections {
		collectFB2SectionIDs(child, topIndex, indexByID)
	}
}

func titleParagraphs(title fb2Title) []string {
	values := make([]string, 0, len(title.Paragraphs))
	for _, paragraph := range title.Paragraphs {
		value := clean(stripXML(paragraph))
		if value != "" {
			values = append(values, value)
		}
	}
	return values
}

func stripXML(paragraph fb2Paragraph) string {
	if strings.TrimSpace(paragraph.InnerXML) == "" {
		return paragraph.Text
	}
	if !strings.ContainsAny(paragraph.InnerXML, "<&") {
		return paragraph.InnerXML
	}
	decoder := xml.NewDecoder(strings.NewReader("<root>" + paragraph.InnerXML + "</root>"))
	decoder.CharsetReader = ebookparse.XMLCharsetReader
	var out strings.Builder
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return paragraph.Text
		}
		if text, ok := token.(xml.CharData); ok {
			out.WriteString(string(text))
		}
	}
	return out.String()
}

func authorNames(authors []fb2Author) []string {
	names := make([]string, 0, len(authors))
	for _, author := range authors {
		parts := []string{author.FirstName, author.MiddleName, author.LastName}
		name := clean(strings.Join(parts, " "))
		if name == "" {
			name = clean(author.NickName)
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

func annotationText(annotation fb2Annotation) string {
	parts := make([]string, 0, len(annotation.Paragraphs))
	for _, paragraph := range annotation.Paragraphs {
		if value := clean(stripXML(paragraph)); value != "" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, "\n\n")
}

func cleanList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = clean(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func firstCoverID(cover fb2Coverpage) string {
	for _, image := range cover.Images {
		if image.Href != "" {
			return image.Href
		}
	}
	return ""
}

func findBinary(book *fictionBook, id string) ([]byte, string, bool) {
	id = strings.TrimPrefix(id, "#")
	for _, binary := range book.Binaries {
		if binary.ID != id && !strings.EqualFold(binary.ID, id) {
			continue
		}
		raw := binary.Data
		if strings.ContainsAny(raw, " \t\r\n") {
			raw = strings.Join(strings.Fields(raw), "")
		}
		data, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, "", false
		}
		if int64(len(data)) > constants.MaxArchiveAssetSize {
			return nil, "", false
		}
		return data, binary.ContentType, true
	}
	return nil, "", false
}

func clean(value string) string {
	return ebookparse.CleanChapterTitle(value)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
