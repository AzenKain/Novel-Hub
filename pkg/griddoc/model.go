package griddoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	MaxPartBytes              = 128 << 20 // 128 MiB cap per ZIP/XML part
	MaxTotalDecompressedBytes = 256 << 20 // 256 MiB total budget per workbook
	MaxZipEntries             = 4096
	MaxSSTEntries             = 2_000_000
	MaxChartPoints            = 10_000
	MaxSheets                 = 256
	MaxRows                   = 1048576
	MaxCols                   = 16384
	MaxExpandedCells          = 2_000_000
	MaxXMLDepth               = 256
	MaxXMLTokens              = 20_000_000
	MaxSharedFormulaBytes     = 16 << 20 // 16 MiB cap on expanded shared formula text

	DefaultRowHeightPx = 22.0
	DefaultColWidthPx  = 96.0
)

// CellType identifies the normalized value type of a spreadsheet cell.
type CellType string

const (
	CellEmpty  CellType = "empty"
	CellNumber CellType = "number"
	CellString CellType = "string"
	CellBool   CellType = "bool"
	CellError  CellType = "error"
	CellDate   CellType = "date"
)

// BorderSide describes a single edge border on a cell.
type BorderSide struct {
	Style string `json:"style,omitempty"` // thin, medium, thick, dashed, dotted, double
	Color string `json:"color,omitempty"` // #RRGGBB
}

// Style holds resolved visual and formatting attributes for cells.
type Style struct {
	NumFmt       string      `json:"num_fmt,omitempty"`
	FontName     string      `json:"font_name,omitempty"`
	FontSize     float64     `json:"font_size,omitempty"`
	Bold         bool        `json:"bold,omitempty"`
	Italic       bool        `json:"italic,omitempty"`
	Underline    bool        `json:"underline,omitempty"`
	Strike       bool        `json:"strike,omitempty"`
	FontColor    string      `json:"font_color,omitempty"`
	FillColor    string      `json:"fill_color,omitempty"`
	HAlign       string      `json:"h_align,omitempty"` // left, center, right, justify
	VAlign       string      `json:"v_align,omitempty"` // top, middle, bottom
	WrapText     bool        `json:"wrap_text,omitempty"`
	Indent       int         `json:"indent,omitempty"`
	Rotation     int         `json:"rotation,omitempty"`
	BorderTop    *BorderSide `json:"border_top,omitempty"`
	BorderRight  *BorderSide `json:"border_right,omitempty"`
	BorderBottom *BorderSide `json:"border_bottom,omitempty"`
	BorderLeft   *BorderSide `json:"border_left,omitempty"`
}

// Comment stores a cell annotation/note.
type Comment struct {
	Author string `json:"author,omitempty"`
	Text   string `json:"text"`
}

// CellDataBar stores resolved conditional-formatting data bar metadata for a cell.
type CellDataBar struct {
	Ratio     float64 `json:"p"`
	Color     string  `json:"c"`
	ShowValue *bool   `json:"v,omitempty"`
	Gradient  *bool   `json:"g,omitempty"`
}

// CellIcon stores resolved conditional-formatting icon-set metadata for a cell.
type CellIcon struct {
	Set       string `json:"s"`
	Index     int    `json:"i"`
	ShowValue *bool  `json:"v,omitempty"`
}

// CellImage stores embedded rich-value cell image metadata (Excel "Place in Cell" / XLRICHVALUE).
type CellImage struct {
	AssetPath string `json:"asset_path"`
	AssetURL  string `json:"asset_url,omitempty"`
	Alt       string `json:"alt,omitempty"`
}

// Cell represents a single populated or styled cell inside a sparse Row.
type Cell struct {
	Col           int          `json:"c"`
	Type          CellType     `json:"t"`
	Raw           string       `json:"r,omitempty"`
	Num           float64      `json:"n,omitempty"`
	Bool          bool         `json:"b,omitempty"`
	Display       string       `json:"d"`
	DisplayColor  string       `json:"dc,omitempty"`
	CondBg        string       `json:"bg,omitempty"`
	DataBar       *CellDataBar `json:"db,omitempty"`
	Icon          *CellIcon    `json:"ic,omitempty"`
	Image         *CellImage   `json:"img,omitempty"`
	Formula       string       `json:"f,omitempty"`
	StyleIdx      int          `json:"s,omitempty"`
	Comment       *Comment     `json:"cm,omitempty"`
	Hyperlink     string       `json:"hl,omitempty"`
	arraySpillRef string
}

// Row represents a sparse row containing only non-empty or styled cells.
type Row struct {
	Index        int     `json:"r"`
	HeightPx     float64 `json:"h,omitempty"`
	Hidden       bool    `json:"hidden,omitempty"`
	OutlineLevel int     `json:"outline_level,omitempty"`
	Collapsed    bool    `json:"collapsed,omitempty"`
	Cells        []Cell  `json:"cells"`
}

// ColDef stores column width/visibility/default-style overrides across a column span [Start..End] (0-based).
type ColDef struct {
	Start        int     `json:"start"`
	End          int     `json:"end"`
	WidthPx      float64 `json:"width_px"`
	Hidden       bool    `json:"hidden,omitempty"`
	StyleIdx     int     `json:"style_idx,omitempty"`
	OutlineLevel int     `json:"outline_level,omitempty"`
	Collapsed    bool    `json:"collapsed,omitempty"`
}

// MergeRange represents a rectangular merged region (0-based inclusive bounds).
type MergeRange struct {
	StartRow int `json:"r1"`
	StartCol int `json:"c1"`
	EndRow   int `json:"r2"`
	EndCol   int `json:"c2"`
}

// FreezePane describes frozen rows/columns from the top/left edge.
type FreezePane struct {
	Rows int `json:"rows,omitempty"`
	Cols int `json:"cols,omitempty"`
}

// TableDef describes a named Excel table region.
type TableDef struct {
	Name        string   `json:"name"`
	Ref         string   `json:"ref"`
	Columns     []string `json:"columns,omitempty"`
	HasTotals   bool     `json:"has_totals,omitempty"`
	HeaderCount int      `json:"header_count,omitempty"`
}

// ChartSeries stores a plotted series extracted from chart XML caches.
type ChartSeries struct {
	Name        string    `json:"name,omitempty"`
	Values      []float64 `json:"values"`
	XValues     []float64 `json:"x_values,omitempty"`
	Color       string    `json:"color,omitempty"`
	PointColors []string  `json:"point_colors,omitempty"`
	nameFormula string
	catFormula  string
	valFormula  string
	xValFormula string
}

// Chart represents an embedded worksheet chart.
type Chart struct {
	Title           string        `json:"title,omitempty"`
	Kind            string        `json:"kind"` // bar, column, line, pie, area, scatter, doughnut, radar
	Grouping        string        `json:"grouping,omitempty"`
	LegendPos       string        `json:"legend_pos,omitempty"`
	CatAxisTitle    string        `json:"cat_axis_title,omitempty"`
	ValAxisTitle    string        `json:"val_axis_title,omitempty"`
	VaryColors      bool          `json:"vary_colors,omitempty"`
	ShowGridlines   bool          `json:"show_gridlines,omitempty"`
	FirstSliceAngle int           `json:"first_slice_angle,omitempty"`
	HoleSizePct     int           `json:"hole_size_pct,omitempty"`
	Categories      []string      `json:"categories,omitempty"`
	Series          []ChartSeries `json:"series"`
	AnchorCol       int           `json:"anchor_col"`
	AnchorRow       int           `json:"anchor_row"`
	AnchorDxPx      float64       `json:"anchor_dx_px,omitempty"`
	AnchorDyPx      float64       `json:"anchor_dy_px,omitempty"`
	WidthPx         float64       `json:"width_px,omitempty"`
	HeightPx        float64       `json:"height_px,omitempty"`
}

// EmbeddedImage represents an image anchored on a worksheet.
type EmbeddedImage struct {
	AssetPath  string  `json:"asset_path"`
	AssetURL   string  `json:"asset_url,omitempty"`
	Alt        string  `json:"alt,omitempty"`
	AnchorCol  int     `json:"anchor_col"`
	AnchorRow  int     `json:"anchor_row"`
	AnchorDxPx float64 `json:"anchor_dx_px,omitempty"`
	AnchorDyPx float64 `json:"anchor_dy_px,omitempty"`
	WidthPx    float64 `json:"width_px,omitempty"`
	HeightPx   float64 `json:"height_px,omitempty"`
}

type dxfStyle struct {
	FillColor    string
	FontColor    string
	FontName     string
	FontSize     *float64
	Bold         *bool
	Italic       *bool
	Underline    *bool
	Strike       *bool
	NumFmt       string
	HAlign       string
	VAlign       string
	WrapText     *bool
	Indent       *int
	Rotation     *int
	BorderTop    *BorderSide
	BorderRight  *BorderSide
	BorderBottom *BorderSide
	BorderLeft   *BorderSide
}

// DefinedName stores workbook named ranges/formulas.
type DefinedName struct {
	Name    string `json:"name"`
	Formula string `json:"formula"`
	Scope   *int   `json:"scope,omitempty"`
	Hidden  bool   `json:"hidden,omitempty"`
}

// AutoFilterCustomCond describes one custom filter predicate inside <customFilter>.
type AutoFilterCustomCond struct {
	Op  string `json:"op"`
	Val string `json:"val"`
}

// AutoFilterColumn describes filter criteria on one column inside an AutoFilter range.
type AutoFilterColumn struct {
	ColID        int                    `json:"col_id"`
	Kind         string                 `json:"kind"` // values, custom, top10, aboveAverage, fillColor, fontColor, icon
	Values       []string               `json:"values,omitempty"`
	Blanks       bool                   `json:"blanks,omitempty"`
	And          bool                   `json:"and,omitempty"`
	Custom       []AutoFilterCustomCond `json:"custom,omitempty"`
	Bottom       bool                   `json:"bottom,omitempty"`
	Percent      bool                   `json:"percent,omitempty"`
	Count        float64                `json:"count,omitempty"`
	AboveAverage *bool                  `json:"above_average,omitempty"`
	Color        string                 `json:"color,omitempty"`
	IconSet      string                 `json:"icon_set,omitempty"`
	IconID       *int                   `json:"icon_id,omitempty"`
}

// DataValidation stores worksheet cell validation constraints and prompts.
type DataValidation struct {
	Sqref          string `json:"sqref"`
	Type           string `json:"type"` // none, whole, decimal, list, date, time, textLength, custom
	Operator       string `json:"operator,omitempty"`
	Formula1       string `json:"formula1,omitempty"`
	Formula2       string `json:"formula2,omitempty"`
	AllowBlank     bool   `json:"allow_blank,omitempty"`
	InCellDropdown bool   `json:"in_cell_dropdown,omitempty"`
	ShowInput      bool   `json:"show_input,omitempty"`
	InputTitle     string `json:"input_title,omitempty"`
	InputMessage   string `json:"input_message,omitempty"`
	ShowError      bool   `json:"show_error,omitempty"`
	ErrorStyle     string `json:"error_style,omitempty"` // stop, warning, information
	ErrorTitle     string `json:"error_title,omitempty"`
	ErrorMessage   string `json:"error_message,omitempty"`
}

type xlsxCFVO struct {
	Type string
	Val  string
	Gte  *bool
}

type xlsxCFRule struct {
	ID         string
	Sqref      string
	RuleType   string
	Priority   int
	StopIfTrue bool
	DxfID      *int
	Operator   string
	TimePeriod string
	Formulas   []string
	Text       string
	Rank       int
	Bottom     bool
	Percent    bool
	AboveAvg   *bool
	EqualAvg   bool
	StdDev     int
	ShowValue  *bool
	Gradient   *bool
	Color      string
	IconSet    string
	Reverse    bool
	CFVOs      []xlsxCFVO
	Colors     []string
}

// Sheet represents a single worksheet within a Workbook.
type Sheet struct {
	Name               string
	Visibility         string // visible, hidden, veryHidden
	MaxRow             int
	MaxCol             int
	DefaultColWidthPx  float64
	DefaultRowHeightPx float64
	OutlineLevelRow    int
	OutlineLevelCol    int
	SummaryBelow       *bool
	SummaryRight       *bool
	Cols               []ColDef
	RowHeights         map[int]float64
	HiddenRows         map[int]bool
	Rows               []Row
	Merges             []MergeRange
	Freeze             *FreezePane
	AutoFilter         string
	AutoFilterCols     []AutoFilterColumn
	DataValidations    []DataValidation
	Tables             []TableDef
	Charts             []Chart
	Images             []EmbeddedImage
	ShowGridLines      *bool
	TopLeftCell        string
	ActiveCell         string
	ZoomScale          int
	ShowFormulas       bool
	ShowZeros          *bool
	RightToLeft        bool
	TabColor           string
	cfRules            []xlsxCFRule
	hasArrayAnchors    bool
}

// Workbook is the normalized multi-format spreadsheet document model.
type Workbook struct {
	Title          string
	Author         string
	Subject        string
	Description    string
	Format         string
	Date1904       bool
	ActiveSheet    int
	RefMode        string
	Styles         []Style
	Sheets         []Sheet
	DefinedNames   []DefinedName
	Assets         map[string][]byte
	Warnings       []string
	dxfs           []dxfStyle
	fullCalcOnLoad bool
}

// RenderSheetSummaryDTO is lightweight sheet metadata for tab bars & sidebar TOC.
type RenderSheetSummaryDTO struct {
	Index      int    `json:"index"`
	Name       string `json:"name"`
	Visibility string `json:"visibility,omitempty"`
	MaxRow     int    `json:"max_row"`
	MaxCol     int    `json:"max_col"`
}

// RenderSheetDTO is a windowed worksheet payload ready for the frontend GridReader.
type RenderSheetDTO struct {
	Index              int             `json:"index"`
	Name               string          `json:"name"`
	Visibility         string          `json:"visibility,omitempty"`
	MaxRow             int             `json:"max_row"`
	MaxCol             int             `json:"max_col"`
	RowStart           int             `json:"row_start"`
	RowCount           int             `json:"row_count"`
	TotalRows          int             `json:"total_rows"`
	HasMore            bool            `json:"has_more"`
	DefaultColWidthPx  float64            `json:"default_col_width_px"`
	DefaultRowHeightPx float64            `json:"default_row_height_px"`
	OutlineLevelRow    int                `json:"outline_level_row,omitempty"`
	OutlineLevelCol    int                `json:"outline_level_col,omitempty"`
	SummaryBelow       *bool              `json:"summary_below,omitempty"`
	SummaryRight       *bool              `json:"summary_right,omitempty"`
	ShowGridLines      bool               `json:"show_grid_lines"`
	Cols               []ColDef           `json:"cols,omitempty"`
	FrozenRows         []Row              `json:"frozen_rows,omitempty"`
	CarryRows          []Row              `json:"carry_rows,omitempty"`
	Rows               []Row              `json:"rows"`
	Merges             []MergeRange       `json:"merges,omitempty"`
	Freeze             *FreezePane        `json:"freeze,omitempty"`
	AutoFilter         string             `json:"auto_filter,omitempty"`
	AutoFilterCols     []AutoFilterColumn `json:"auto_filter_cols,omitempty"`
	DataValidations    []DataValidation   `json:"data_validations,omitempty"`
	Tables             []TableDef         `json:"tables,omitempty"`
	Charts             []Chart         `json:"charts,omitempty"`
	Images             []EmbeddedImage `json:"images,omitempty"`
}

// RenderWorkbookDTO is the JSON payload served by GET /api/v1/reader/:id/grid.
type RenderWorkbookDTO struct {
	Title       string                  `json:"title,omitempty"`
	Author      string                  `json:"author,omitempty"`
	Format      string                  `json:"format"`
	Date1904    bool                    `json:"date_1904,omitempty"`
	SheetCount  int                     `json:"sheet_count"`
	ActiveSheet int                     `json:"active_sheet"`
	Sheets      []RenderSheetSummaryDTO `json:"sheets"`
	Styles      []Style                 `json:"styles,omitempty"`
	Sheet       *RenderSheetDTO         `json:"sheet,omitempty"`
	Warnings    []string                `json:"warnings,omitempty"`
}

// ColToLetters converts a 0-based column index to Excel column letters (0 -> "A", 25 -> "Z", 26 -> "AA").
func ColToLetters(col int) string {
	if col < 0 {
		return ""
	}
	var buf [8]byte
	i := len(buf)
	n := col
	for n >= 0 {
		i--
		buf[i] = byte('A' + (n % 26))
		n = n/26 - 1
	}
	return string(buf[i:])
}

// LettersToCol converts Excel column letters ("A".."XFD") into a 0-based column index.
func LettersToCol(s string) (int, bool) {
	if len(s) == 0 || len(s) > 4 {
		return 0, false
	}
	col := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			return 0, false
		}
		col = col*26 + int(ch-'A'+1)
	}
	col--
	if col < 0 || col >= MaxCols {
		return 0, false
	}
	return col, true
}

// ParseCellRef parses an A1 reference (with optional $ anchors) into 0-based (row, col).
func ParseCellRef(ref string) (row int, col int, ok bool) {
	ref = strings.TrimSpace(ref)
	n := len(ref)
	if n < 2 {
		return 0, 0, false
	}
	colAcc := 0
	colLen := 0
	rowAcc := 0
	rowLen := 0
	seenDigit := false
	for i := 0; i < n; i++ {
		ch := ref[i]
		if ch == '$' {
			continue
		}
		if !seenDigit && ((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) {
			if ch >= 'a' {
				ch -= 'a' - 'A'
			}
			colLen++
			if colLen > 4 {
				return 0, 0, false
			}
			colAcc = colAcc*26 + int(ch-'A'+1)
			continue
		}
		if ch >= '0' && ch <= '9' {
			seenDigit = true
			rowLen++
			if rowAcc > MaxRows {
				return 0, 0, false
			}
			rowAcc = rowAcc*10 + int(ch-'0')
			continue
		}
		return 0, 0, false
	}
	if colLen == 0 || rowLen == 0 {
		return 0, 0, false
	}
	col = colAcc - 1
	if col < 0 || col >= MaxCols || rowAcc <= 0 || rowAcc > MaxRows {
		return 0, 0, false
	}
	return rowAcc - 1, col, true
}

// ParseRangeRef parses "A1:C5" or single cell "A1" into 0-based inclusive bounds.
func ParseRangeRef(ref string) (r1, c1, r2, c2 int, ok bool) {
	ref = strings.TrimSpace(ref)
	if idx := strings.LastIndexByte(ref, '!'); idx >= 0 {
		ref = ref[idx+1:]
	}
	parts := strings.Split(ref, ":")
	switch len(parts) {
	case 1:
		r, c, valid := ParseCellRef(parts[0])
		return r, c, r, c, valid
	case 2:
		sr, sc, ok1 := ParseCellRef(parts[0])
		er, ec, ok2 := ParseCellRef(parts[1])
		if !ok1 || !ok2 {
			return 0, 0, 0, 0, false
		}
		if er < sr {
			sr, er = er, sr
		}
		if ec < sc {
			sc, ec = ec, sc
		}
		return sr, sc, er, ec, true
	default:
		return 0, 0, 0, 0, false
	}
}

// CellAddress formats 0-based (row, col) as "A1".
func CellAddress(row, col int) string {
	return ColToLetters(col) + strconv.Itoa(row+1)
}

// ColWidthToPx converts Excel character widths to approximate pixels.
func ColWidthToPx(chars float64) float64 {
	if chars <= 0 || math.IsNaN(chars) || math.IsInf(chars, 0) {
		return DefaultColWidthPx
	}
	px := math.Round(chars*7.5 + 8)
	if px < 28 {
		return 28
	}
	if px > 600 {
		return 600
	}
	return px
}

// PtToPx converts typographic points (72 dpi) to CSS pixels (96 dpi).
func PtToPx(pt float64) float64 {
	if pt <= 0 || math.IsNaN(pt) || math.IsInf(pt, 0) {
		return DefaultRowHeightPx
	}
	px := math.Round(pt * (96.0 / 72.0))
	if px < 14 {
		return 14
	}
	if px > 540 {
		return 540
	}
	return px
}

// SanitizeColorHex normalizes 6- or 8-hex-digit color strings (AARRGGBB / RRGGBB) to "#RRGGBB".
func SanitizeColorHex(raw string) string {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "#"))
	if len(s) == 8 {
		// Excel encodes opaque white/color as FF...; treat 00000000 as empty/transparent.
		if strings.EqualFold(s, "00000000") {
			return ""
		}
		s = s[2:]
	}
	if len(s) != 6 {
		return ""
	}
	for i := 0; i < 6; i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'F') || (ch >= 'a' && ch <= 'f')) {
			return ""
		}
	}
	return "#" + strings.ToUpper(s)
}

// SafeHyperlink allows only safe URL schemes (http, https, mailto, or local #).
func SafeHyperlink(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:") || strings.HasPrefix(low, "#") {
		return u
	}
	return ""
}

func (wb *Workbook) addWarning(msg string) {
	if msg == "" || len(wb.Warnings) >= 64 {
		return
	}
	for _, existing := range wb.Warnings {
		if existing == msg {
			return
		}
	}
	wb.Warnings = append(wb.Warnings, msg)
}

func ensureDefaultStyle(wb *Workbook) {
	if len(wb.Styles) == 0 {
		wb.Styles = []Style{{FontSize: 11}}
	}
}

func formatRGB(rgb uint32) string {
	return fmt.Sprintf("#%06X", rgb&0xFFFFFF)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(r[:maxRunes-1]) + "…"
}

func isFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func parseFiniteFloat(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !isFiniteFloat(v) {
		return 0, false
	}
	return v, true
}

func addBoundedCursor(cur, delta, limit int) int {
	if delta < 1 {
		delta = 1
	}
	if cur >= limit {
		return limit
	}
	if delta > limit-cur {
		return limit
	}
	return cur + delta
}
