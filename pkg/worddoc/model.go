package worddoc

import (
	"strings"
)

// Format identifies the source Word-family document format.
type Format string

const (
	FormatDOCX    Format = "docx"
	FormatDOC     Format = "doc"
	FormatRTF     Format = "rtf"
	FormatODT     Format = "odt"
	FormatFlatOPC Format = "flatopc"
	FormatWordML  Format = "wordml"
)

// Structural and memory-safety limits modeled on craft-libs/wordmodel.
const (
	MaxStyles          = 4096
	MaxBlocks          = 200000
	MaxTableCols       = 64
	MaxTableDepth      = 16
	MaxStyleChainDepth = 32
	MaxImageBytes      = 32 << 20
	MaxLists           = 2000
	MaxFieldDepth      = 32
	MaxXMLTokens       = 5_000_000
	MaxXMLDepth        = 256
	MaxFileBytes       = 128 << 20
	MaxZipEntries      = 20_000
	MaxZipEntryBytes   = 64 << 20
	MaxZipTotalBytes   = 256 << 20
	MaxRTFGroupDepth   = 256
)

// TriBool distinguishes unset vs explicit false vs explicit true in property cascades.
type TriBool uint8

const (
	TriUnset TriBool = iota
	TriFalse
	TriTrue
	TriToggle
)

// Apply merges an override onto a parent TriBool.
func (t TriBool) Apply(override TriBool) TriBool {
	switch override {
	case TriUnset:
		return t
	case TriToggle:
		if t == TriTrue {
			return TriFalse
		}
		return TriTrue
	default:
		return override
	}
}

// Toggle applies an MS-DOC toggle operand (0x00=Off, 0x01=On, 0x80=Keep, 0x81=Invert).
func (t TriBool) Toggle(op byte) TriBool {
	switch op {
	case 0x00:
		return TriFalse
	case 0x01:
		return TriTrue
	case 0x80:
		return t
	case 0x81:
		if t == TriTrue {
			return TriFalse
		}
		return TriTrue
	default:
		if op == 0 {
			return TriFalse
		}
		return TriTrue
	}
}

// IsTrue returns true only when explicitly TriTrue.
func (t TriBool) IsTrue() bool {
	return t == TriTrue
}

// Align represents horizontal paragraph/table/cell alignment.
type Align uint8

const (
	AlignUnset Align = iota
	AlignLeft
	AlignCenter
	AlignRight
	AlignJustify
)

// String returns the HTML/CSS alignment keyword or empty when unset.
func (a Align) String() string {
	switch a {
	case AlignLeft:
		return "left"
	case AlignCenter:
		return "center"
	case AlignRight:
		return "right"
	case AlignJustify:
		return "justify"
	default:
		return ""
	}
}

// Metadata captures core document properties.
type Metadata struct {
	Title       string
	Author      string
	Subject     string
	Description string
	Keywords    []string
	Language    string
	Created     string
	Modified    string
	CreatorApp  string
}

// StyleDefaults holds document-level default paragraph and character properties.
type StyleDefaults struct {
	Para           ParaProps
	Char           CharProps
	BodyFontSizePt float64
}

// Document is the unified Word Document intermediate representation (IR).
type Document struct {
	Format       Format
	Metadata     Metadata
	Defaults     StyleDefaults
	Styles       map[string]*Style
	StyleAliases map[string]string
	Numbering    *Numbering
	Blocks       []Block
	Footnotes    map[string][]Block
	Endnotes     map[string][]Block
	Images       []EmbeddedImage
	imageIdx     map[string]struct{}
}

// NewDocument initializes an empty Document with initialized maps and defaults.
func NewDocument(format Format) *Document {
	return &Document{
		Format: format,
		Defaults: StyleDefaults{
			BodyFontSizePt: 11.0,
		},
		Styles:       make(map[string]*Style),
		StyleAliases: make(map[string]string),
		Numbering:    NewNumbering(),
		Footnotes:    make(map[string][]Block),
		Endnotes:     make(map[string][]Block),
	}
}

// AddStyle registers a style if within MaxStyles.
func (d *Document) AddStyle(st *Style) {
	if d == nil || st == nil || st.ID == "" || len(d.Styles) >= MaxStyles {
		return
	}
	d.Styles[st.ID] = st
	if d.StyleAliases != nil {
		norm := normalizeStyleKey(st.ID)
		if _, exists := d.StyleAliases[norm]; !exists {
			d.StyleAliases[norm] = st.ID
		}
		if st.Name != "" {
			normName := normalizeStyleKey(st.Name)
			if _, exists := d.StyleAliases[normName]; !exists {
				d.StyleAliases[normName] = st.ID
			}
		}
	}
}

// AddImage appends an embedded image if unique and within size limits.
func (d *Document) AddImage(img EmbeddedImage) {
	if d == nil || img.Path == "" || len(img.Data) == 0 || len(img.Data) > MaxImageBytes {
		return
	}
	if d.imageIdx == nil {
		d.imageIdx = make(map[string]struct{}, len(d.Images)+4)
	}
	if len(d.imageIdx) < len(d.Images) {
		for _, existing := range d.Images {
			d.imageIdx[strings.ToLower(existing.Path)] = struct{}{}
		}
	}
	key := strings.ToLower(img.Path)
	if _, exists := d.imageIdx[key]; exists {
		return
	}
	d.imageIdx[key] = struct{}{}
	d.Images = append(d.Images, img)
}

// TableStylePart captures conditional formatting inside a Word table style (<w:tblStylePr w:type="...">).
type TableStylePart struct {
	Type        string
	Para        ParaProps
	Char        CharProps
	Align       Align
	CellShading string
	CellVAlign  string
}

// Style represents a named paragraph, character, table, or numbering style.
type Style struct {
	ID               string
	Name             string
	Type             string // "paragraph", "character", "table", "numbering"
	BasedOn          string
	LinkedStyleID    string
	IsDefault        bool
	Para             ParaProps
	Char             CharProps
	TableCellShading string
	TableCellVAlign  string
	TableStyleParts  map[string]*TableStylePart
}

// ParaProps captures inheritable paragraph-level properties.
type ParaProps struct {
	StyleID         string
	Align           Align
	OutlineLevel    *int // 0..8 => H1..H9; 9 => explicit body text
	HeadingRole     string
	IndentLeftPt    *float64
	IndentRightPt   *float64
	FirstLinePt     *float64 // negative indicates hanging indent
	SpaceBeforePt   *float64
	SpaceAfterPt    *float64
	LineSpacingMult *float64
	LineSpacingPt   *float64
	ShadingHex      string
	HasLeftBorder   bool
	KeepNext        TriBool
	PageBreakBefore TriBool
	NumID           *int // 0 explicitly cancels list numbering
	NumLevel        *int
	SuppressNum     bool
}

// CharProps captures inheritable character-level properties.
type CharProps struct {
	StyleID      string
	FontFamily   string
	FontSizePt   *float64
	Bold         TriBool
	Italic       TriBool
	Strike       TriBool
	Caps         TriBool
	SmallCaps    TriBool
	Hidden       TriBool
	Underline    string // "", "none", "single", "double", etc.
	ColorHex     string // "", "auto", or "RRGGBB"
	HighlightHex string // "", "none", or "RRGGBB"
	VertAlign    string // "", "baseline", "superscript", "subscript"
}

// BlockKind identifies a Block union variant.
type BlockKind uint8

const (
	BlockParagraph BlockKind = iota
	BlockTable
)

// Block is either a Paragraph or a Table.
type Block struct {
	Kind      BlockKind
	Paragraph *Paragraph
	Table     *Table
}

// NewParaBlock wraps a Paragraph as a Block.
func NewParaBlock(p *Paragraph) Block {
	return Block{Kind: BlockParagraph, Paragraph: p}
}

// NewTableBlock wraps a Table as a Block.
func NewTableBlock(t *Table) Block {
	return Block{Kind: BlockTable, Table: t}
}

// Paragraph represents a single paragraph and its runs.
type Paragraph struct {
	Props               ParaProps
	Runs                []Run
	Bookmarks           []string
	InTOC               bool
	PageBreakBefore     bool
	SoftPageBreakBefore bool
}

// Run represents a contiguous span of text or inline content with shared CharProps.
type Run struct {
	Props           CharProps
	Text            string
	Hyperlink       string
	ImagePath       string
	ImageAlt        string
	FootnoteID      string
	EndnoteID       string
	IsLineBreak     bool
	IsTab           bool
	IsPageBreak     bool
	IsSoftPageBreak bool
	IsRule          bool
}

// TableLook captures the active conditional formatting flags on a table (<w:tblLook>).
type TableLook struct {
	HasLook  bool
	FirstRow bool
	LastRow  bool
	FirstCol bool
	LastCol  bool
	NoHBand  bool
	NoVBand  bool
}

// Table represents a grid of rows and cells.
type Table struct {
	StyleID    string
	Align      Align
	Look       TableLook
	ShadingHex string
	Rows       []TableRow
}

// TableRow represents a single row in a Table.
type TableRow struct {
	IsHeader bool
	CnfStyle string
	Cells    []TableCell
}

// TableCell represents a single cell in a TableRow.
type TableCell struct {
	ColSpan    int
	RowSpan    int
	VMerge     string // "", "restart", "continue"
	Align      Align
	VAlign     string // "", "top", "center", "bottom"
	ShadingHex string
	CnfStyle   string
	Blocks     []Block
}

// Numbering holds abstract list definitions and concrete numbering instances.
type Numbering struct {
	Abstracts map[int]*AbstractNum
	Nums      map[int]*NumInstance
}

// NewNumbering constructs an initialized Numbering registry.
func NewNumbering() *Numbering {
	return &Numbering{
		Abstracts: make(map[int]*AbstractNum),
		Nums:      make(map[int]*NumInstance),
	}
}

// AbstractNum defines multi-level list formatting.
type AbstractNum struct {
	ID     int
	Levels map[int]*NumLevel
}

// NumLevel defines formatting for a single list level (0..8).
type NumLevel struct {
	Level      int
	Start      int
	Format     string // "decimal", "decimalZero", "bullet", "lowerLetter", "upperLetter", "lowerRoman", "upperRoman", "ordinal", "none"
	LevelText  string // e.g. "%1.%2." or "\u2022"
	Suffix     string // "tab", "space", "nothing"
	LvlRestart *int
	IsLegal    bool
	Para       ParaProps
	Char       CharProps
}

// NumInstance binds a concrete numId to an abstractNumId plus start/level overrides.
type NumInstance struct {
	NumID          int
	AbstractNumID  int
	StartOverrides map[int]int
	LevelOverrides map[int]*NumLevel
}

// EmbeddedImage holds binary image data extracted from a document.
type EmbeddedImage struct {
	Path      string
	MediaType string
	Data      []byte
}

func intPtr(v int) *int          { return &v }
func floatPtr(v float64) *float64 { return &v }

func normalizeStyleKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// MediaTypeForExt returns a standard MIME image content type for a filename/ext.
func MediaTypeForExt(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".gif"):
		return "image/gif"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".bmp"):
		return "image/bmp"
	case strings.HasSuffix(lower, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(lower, ".tif"), strings.HasSuffix(lower, ".tiff"):
		return "image/tiff"
	default:
		return "application/octet-stream"
	}
}
