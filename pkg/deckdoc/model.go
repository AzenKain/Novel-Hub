package deckdoc

import (
	"path/filepath"
	"strings"
)

// Format identifies the source presentation format.
type Format string

const (
	FormatUnknown Format = ""
	FormatPPTX    Format = "pptx"
	FormatPPT     Format = "ppt"
	FormatODP     Format = "odp"
)

// Structural and memory bounds for untrusted presentation files.
const (
	DefaultSlideWidthPt  = 960.0
	DefaultSlideHeightPt = 540.0

	MaxSlides           = 2000
	MaxElementsPerSlide = 5000
	MaxGroupDepth       = 16
	MaxFileBytes        = 128 << 20 // 128 MiB
	MaxAssetSize        = 64 << 20  // 64 MiB
	MaxZipEntries       = 20_000
	MaxZipTotalBytes    = 256 << 20
	MaxOLEStreams       = 4096
	MaxStyleChainDepth  = 16
	MaxChartPoints      = 10_000
	MaxODPSpaceCount    = 1024
)

// SafeHyperlink validates external/fragment link URLs with an allowlist
// (#..., http://, https://, mailto:) and rejects control-character smuggling.
func SafeHyperlink(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	for i := 0; i < len(u); i++ {
		if u[i] < 0x20 || u[i] == 0x7f {
			return ""
		}
	}
	if strings.HasPrefix(u, "#") {
		if len(strings.TrimSpace(u)) > 1 {
			return u
		}
		return ""
	}
	colon := strings.IndexByte(u, ':')
	if colon <= 0 {
		return ""
	}
	scheme := strings.ToLower(u[:colon])
	rest := u[colon+1:]
	switch scheme {
	case "http", "https":
		if !strings.HasPrefix(rest, "//") {
			return ""
		}
		after := rest[2:]
		auth := after
		if idx := strings.IndexAny(after, "/?#\\"); idx >= 0 {
			auth = after[:idx]
		}
		if at := strings.LastIndexByte(auth, '@'); at >= 0 {
			auth = auth[at+1:]
		}
		host := auth
		if strings.HasPrefix(auth, "[") {
			if closeIdx := strings.IndexByte(auth, ']'); closeIdx > 1 {
				host = auth[1:closeIdx]
			} else {
				return ""
			}
		} else if colIdx := strings.IndexByte(auth, ':'); colIdx >= 0 {
			host = auth[:colIdx]
		}
		if host != "" {
			return u
		}
		return ""
	case "mailto":
		toPart := rest
		query := ""
		if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
			toPart = rest[:qIdx]
			query = rest[qIdx+1:]
		}
		if strings.TrimSpace(toPart) != "" {
			return u
		}
		for _, kv := range strings.Split(query, "&") {
			k, v, ok := strings.Cut(kv, "=")
			if ok && strings.EqualFold(k, "to") && strings.TrimSpace(v) != "" {
				return u
			}
		}
		return ""
	default:
		return ""
	}
}

// Metadata holds deck-level document properties.
type Metadata struct {
	Title       string `json:"title"`
	Author      string `json:"author"`
	Subject     string `json:"subject,omitempty"`
	Description string `json:"description,omitempty"`
	Keywords    string `json:"keywords,omitempty"`
	Creator     string `json:"creator,omitempty"`
}

// GradientStop defines a color stop inside a linear or radial gradient fill.
type GradientStop struct {
	Position float64 `json:"position"` // 0..1
	Color    string  `json:"color"`    // "#RRGGBB"
	Opacity  float64 `json:"opacity"`  // 0..1
}

// Fill describes background, shape, or table cell fill styling.
type Fill struct {
	Kind           string         `json:"kind"` // "none" | "solid" | "linear" | "radial" | "picture"
	Color          string         `json:"color,omitempty"`
	PatternPreset  string         `json:"pattern_preset,omitempty"`
	PatternBgColor string         `json:"pattern_bg_color,omitempty"`
	Opacity        float64        `json:"opacity"`
	AngleDeg       float64        `json:"angle_deg,omitempty"`
	Stops          []GradientStop `json:"stops,omitempty"`
	AssetPath      string         `json:"asset_path,omitempty"`
	AssetURL       string         `json:"asset_url,omitempty"`
	Tile           bool           `json:"tile,omitempty"`
}

// Stroke describes outline / border / connector stroke styling.
type Stroke struct {
	Color     string  `json:"color"`
	Opacity   float64 `json:"opacity"`
	WidthPt   float64 `json:"width_pt"`
	Dash      string  `json:"dash,omitempty"`       // "solid" | "dash" | "dot" | "dashDot" | "lgDash"
	HeadArrow string  `json:"head_arrow,omitempty"` // "" | "triangle" | "stealth" | "diamond" | "oval" | "open"
	TailArrow string  `json:"tail_arrow,omitempty"`
}

// Shadow describes outer drop shadow styling.
type Shadow struct {
	Color     string  `json:"color"`
	Opacity   float64 `json:"opacity"`
	BlurPt    float64 `json:"blur_pt"`
	OffsetXPt float64 `json:"offset_x_pt"`
	OffsetYPt float64 `json:"offset_y_pt"`
}

// TextLevelProps holds resolved per-level paragraph & run defaults in lstStyle / txStyles.
type TextLevelProps struct {
	Align           string
	BulletType      string // "none" | "char" | "auto"
	BulletChar      string
	BulletFont      string
	AutoNumType     string
	AutoNumStart    int
	BulletColor     string
	MarginLeftPt    *float64
	IndentPt        *float64
	SpaceBeforePt   *float64
	SpaceAfterPt    *float64
	LineSpacingMult *float64
	FontFamily      string
	FontSizePt      *float64
	Bold            *bool
	Italic          *bool
	Underline       *bool
	Strike          *bool
	Caps            string
	Color           string
	subLevels       [9]*TextLevelProps
}

// TextListStyle holds level-0..8 defaults (9 levels per ECMA-376 DrawingML).
type TextListStyle struct {
	Default *TextLevelProps
	Levels  [9]*TextLevelProps
}

type themeColorSpec struct {
	kind       string
	val        string
	transforms []ColorTransform
}

type themeStopTemplate struct {
	pos   float64
	color themeColorSpec
}

type themeFillTemplate struct {
	kind      string
	angleDeg  float64
	color     *themeColorSpec
	stops     []themeStopTemplate
	assetPath string
	tile      bool
}

type themeLineTemplate struct {
	stroke Stroke
	color  *themeColorSpec
}

// Theme captures resolved PresentationML/ODF/PPT theme scheme & typography.
type Theme struct {
	Name            string              `json:"name,omitempty"`
	Colors          map[string]string   `json:"colors,omitempty"`    // "dk1","lt1","dk2","lt2","accent1".."accent6","hlink","folHlink"
	ColorMap        map[string]string   `json:"color_map,omitempty"` // "bg1"->"lt1","tx1"->"dk1",...
	MajorFont       string              `json:"major_font,omitempty"`
	MinorFont       string              `json:"minor_font,omitempty"`
	fillTemplates   []themeFillTemplate `json:"-"`
	lineTemplates   []themeLineTemplate `json:"-"`
	bgFillTemplates []themeFillTemplate `json:"-"`
	effectTemplates []*Shadow           `json:"-"`
	DefaultText     *TextListStyle      `json:"-"`
	TitleStyle      *TextListStyle      `json:"-"`
	BodyStyle       *TextListStyle      `json:"-"`
	OtherStyle      *TextListStyle      `json:"-"`
}

// TextRun represents an inline styled run or explicit line break within a paragraph.
type TextRun struct {
	Text       string  `json:"text"`
	Break      bool    `json:"break,omitempty"`
	FontFamily string  `json:"font_family,omitempty"`
	FontSizePt float64 `json:"font_size_pt,omitempty"`
	Bold       bool    `json:"bold,omitempty"`
	Italic     bool    `json:"italic,omitempty"`
	Underline  bool    `json:"underline,omitempty"`
	Strike     bool    `json:"strike,omitempty"`
	Caps       string  `json:"caps,omitempty"` // "" | "all" | "small"
	Color      string  `json:"color,omitempty"`
	Highlight  string  `json:"highlight,omitempty"`
	VertAlign  string  `json:"vert_align,omitempty"` // "" | "superscript" | "subscript"
	Hyperlink  string  `json:"hyperlink,omitempty"`
}

// TextParagraph represents a single paragraph in a shape, cell, or speaker note.
type TextParagraph struct {
	Align           string    `json:"align,omitempty"` // "left" | "center" | "right" | "justify"
	Level           int       `json:"level,omitempty"`
	BulletType      string    `json:"bullet_type,omitempty"` // "none" | "char" | "auto"
	BulletChar      string    `json:"bullet_char,omitempty"`
	AutoNumType     string    `json:"auto_num_type,omitempty"`
	AutoNumStart    int       `json:"auto_num_start,omitempty"`
	BulletColor     string    `json:"bullet_color,omitempty"`
	MarginLeftPt    float64   `json:"margin_left_pt,omitempty"`
	IndentPt        float64   `json:"indent_pt,omitempty"`
	SpaceBeforePt   float64   `json:"space_before_pt,omitempty"`
	SpaceAfterPt    float64   `json:"space_after_pt,omitempty"`
	LineSpacingMult float64   `json:"line_spacing_mult,omitempty"`
	Runs            []TextRun `json:"runs"`
}

// TextBody captures rich multi-paragraph text and text-box insets/autofit.
type TextBody struct {
	Paragraphs     []TextParagraph `json:"paragraphs"`
	MarginLeftPt   float64         `json:"margin_left_pt,omitempty"`
	MarginRightPt  float64         `json:"margin_right_pt,omitempty"`
	MarginTopPt    float64         `json:"margin_top_pt,omitempty"`
	MarginBottomPt float64         `json:"margin_bottom_pt,omitempty"`
	VertAlign      string          `json:"vert_align,omitempty"` // "top" | "middle" | "bottom"
	Wrap           bool            `json:"wrap"`
	FontScale      float64         `json:"font_scale,omitempty"`
	NormAutofit    bool            `json:"norm_autofit,omitempty"`
}

// TableCell models a table cell with optional spanning, fill, borders, and text.
type TableCell struct {
	ColSpan      int       `json:"col_span,omitempty"`
	RowSpan      int       `json:"row_span,omitempty"`
	Fill         *Fill     `json:"fill,omitempty"`
	BorderTop    *Stroke   `json:"border_top,omitempty"`
	BorderRight  *Stroke   `json:"border_right,omitempty"`
	BorderBottom *Stroke   `json:"border_bottom,omitempty"`
	BorderLeft   *Stroke   `json:"border_left,omitempty"`
	VertAlign    string    `json:"vert_align,omitempty"`
	Text         *TextBody `json:"text,omitempty"`
	Merged       bool      `json:"merged,omitempty"`
}

// TableRow models one row of TableCells.
type TableRow struct {
	HeightPt float64     `json:"height_pt,omitempty"`
	Cells    []TableCell `json:"cells"`
}

// Table models a structured slide table.
type Table struct {
	ColWidthsPt []float64  `json:"col_widths_pt"`
	Rows        []TableRow `json:"rows"`
	HeaderRow   bool       `json:"header_row,omitempty"`
	LastRow     bool       `json:"last_row,omitempty"`
	FirstCol    bool       `json:"first_col,omitempty"`
	LastCol     bool       `json:"last_col,omitempty"`
	BandedRows  bool       `json:"banded_rows,omitempty"`
	BandedCols  bool       `json:"banded_cols,omitempty"`
}

// ChartSeries represents a single data series inside a native chart.
// ChartPattern captures DrawingML <a:pattFill> preset and foreground/background colors for chart points.
type ChartPattern struct {
	Preset  string `json:"preset"`
	FgColor string `json:"fg_color,omitempty"`
	BgColor string `json:"bg_color,omitempty"`
}

// ChartSeries stores a single data series inside a Chart.
type ChartSeries struct {
	Name          string         `json:"name,omitempty"`
	Color         string         `json:"color,omitempty"`
	PointColors   []string       `json:"point_colors,omitempty"`
	PointPatterns []ChartPattern `json:"point_patterns,omitempty"`
	XValues       []float64      `json:"x_values,omitempty"`
	Values        []float64      `json:"values"`
}

// Chart represents an extracted native presentation chart.
type Chart struct {
	ChartType       string        `json:"chart_type"` // "col" | "bar" | "line" | "pie" | "doughnut" | "area" | "scatter" | "radar"
	Grouping        string        `json:"grouping,omitempty"`
	Title           string        `json:"title,omitempty"`
	Categories      []string      `json:"categories,omitempty"`
	Series          []ChartSeries `json:"series"`
	ShowLegend      bool          `json:"show_legend,omitempty"`
	HoleSizePct     int           `json:"hole_size_pct,omitempty"`
	FirstSliceAngle int           `json:"first_slice_angle,omitempty"`
}

// ElementKind classifies rendered slide elements.
type ElementKind string

const (
	ElementShape     ElementKind = "shape"
	ElementPicture   ElementKind = "picture"
	ElementTable     ElementKind = "table"
	ElementChart     ElementKind = "chart"
	ElementMedia     ElementKind = "media"
	ElementConnector ElementKind = "connector"
)

// Element represents a positioned visual component in slide coordinates (points).
type Element struct {
	ID              string      `json:"id,omitempty"`
	Name            string      `json:"name,omitempty"`
	Kind            ElementKind `json:"kind"`
	X               float64     `json:"x"`
	Y               float64     `json:"y"`
	Width           float64     `json:"width"`
	Height          float64     `json:"height"`
	RotationDeg     float64     `json:"rotation_deg,omitempty"`
	FlipH           bool        `json:"flip_h,omitempty"`
	FlipV           bool        `json:"flip_v,omitempty"`
	PlaceholderType string      `json:"placeholder_type,omitempty"`
	PlaceholderIdx  int         `json:"placeholder_idx,omitempty"`
	PresetGeom      string      `json:"preset_geom,omitempty"`
	SVGPath         string      `json:"svg_path,omitempty"`
	ViewBoxW        float64     `json:"view_box_w,omitempty"`
	ViewBoxH        float64     `json:"view_box_h,omitempty"`
	Fill            *Fill       `json:"fill,omitempty"`
	Stroke          *Stroke     `json:"stroke,omitempty"`
	Shadow          *Shadow     `json:"shadow,omitempty"`
	Opacity         float64     `json:"opacity,omitempty"`
	Text            *TextBody   `json:"text,omitempty"`
	AssetPath       string      `json:"asset_path,omitempty"`
	AssetURL        string      `json:"asset_url,omitempty"`
	AltText         string      `json:"alt_text,omitempty"`
	MediaKind       string      `json:"media_kind,omitempty"` // "" | "image" | "audio" | "video"
	CropLeft        float64     `json:"crop_left,omitempty"`
	CropTop         float64     `json:"crop_top,omitempty"`
	CropRight       float64     `json:"crop_right,omitempty"`
	CropBottom      float64     `json:"crop_bottom,omitempty"`
	Table           *Table      `json:"table,omitempty"`
	Chart           *Chart      `json:"chart,omitempty"`
}

// Transition stores slide-level transition metadata.
type Transition struct {
	Type       string `json:"type,omitempty"` // "fade" | "push" | "wipe" | "split" | "cover" | "uncover" | "zoom" | "morph"
	DurationMs int    `json:"duration_ms,omitempty"`
}

// Slide represents one resolved slide with background, layered shapes, and notes.
type Slide struct {
	Index           int             `json:"index"`
	Number          int             `json:"number"`
	Title           string          `json:"title,omitempty"`
	Hidden          bool            `json:"hidden,omitempty"`
	LayoutName      string          `json:"layout_name,omitempty"`
	Background      *Fill           `json:"background,omitempty"`
	Elements        []Element       `json:"elements"`
	Notes           string          `json:"notes,omitempty"`
	NotesParagraphs []TextParagraph `json:"notes_paragraphs,omitempty"`
	Transition      *Transition     `json:"transition,omitempty"`
}

// EmbeddedAsset stores binary media extracted from the presentation container.
type EmbeddedAsset struct {
	Path      string
	MediaType string
	Data      []byte
}

// Deck is the complete normalized presentation model parsed from PPTX, PPT, or ODP.
type Deck struct {
	Format        Format
	Metadata      Metadata
	SlideWidthPt  float64
	SlideHeightPt float64
	Theme         Theme
	Slides        []Slide
	Assets        []EmbeddedAsset

	assetIdx map[string]int
}

// NewDeck initializes an empty Deck with default 16:9 slide dimensions and Office color map.
func NewDeck(format Format) *Deck {
	return &Deck{
		Format:        format,
		SlideWidthPt:  DefaultSlideWidthPt,
		SlideHeightPt: DefaultSlideHeightPt,
		Theme: Theme{
			Colors:   defaultThemeColors(),
			ColorMap: defaultColorMap(),
		},
		assetIdx: make(map[string]int),
	}
}

// AddAsset registers or replaces an asset in encounter order.
func (d *Deck) AddAsset(asset EmbeddedAsset) {
	if d == nil || asset.Path == "" || len(asset.Data) == 0 {
		return
	}
	clean := strings.TrimLeft(filepath.ToSlash(asset.Path), "/")
	if clean == "" {
		return
	}
	asset.Path = clean
	if asset.MediaType == "" {
		asset.MediaType = MediaTypeForExt(clean)
	}
	if d.assetIdx == nil {
		d.assetIdx = make(map[string]int)
	}
	if idx, exists := d.assetIdx[strings.ToLower(clean)]; exists {
		d.Assets[idx] = asset
		return
	}
	d.assetIdx[strings.ToLower(clean)] = len(d.Assets)
	d.Assets = append(d.Assets, asset)
}

// FindAsset retrieves an embedded asset by normalized relative path.
func (d *Deck) FindAsset(assetPath string) (EmbeddedAsset, bool) {
	if d == nil {
		return EmbeddedAsset{}, false
	}
	clean := strings.ToLower(strings.TrimLeft(filepath.ToSlash(assetPath), "/"))
	if idx, ok := d.assetIdx[clean]; ok && idx >= 0 && idx < len(d.Assets) {
		return d.Assets[idx], true
	}
	for _, a := range d.Assets {
		low := strings.ToLower(a.Path)
		if low == clean || strings.HasSuffix(low, "/"+clean) || strings.HasSuffix(clean, "/"+low) {
			return a, true
		}
	}
	return EmbeddedAsset{}, false
}

// MediaTypeForExt returns a safe web MIME type from a filename extension.
func MediaTypeForExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".aac":
		return "audio/aac"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogv":
		return "video/ogg"
	default:
		return "application/octet-stream"
	}
}

// ClassifyMediaExt returns "image", "audio", "video", or "" for unsupported binary blobs (e.g. .svm, .emf, .wmf).
func ClassifyMediaExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp":
		return "image"
	case ".mp3", ".m4a", ".wav", ".ogg", ".aac", ".flac":
		return "audio"
	case ".mp4", ".webm", ".m4v", ".ogv":
		return "video"
	default:
		return ""
	}
}

func defaultThemeColors() map[string]string {
	return map[string]string{
		"dk1":      "#000000",
		"lt1":      "#FFFFFF",
		"dk2":      "#44546A",
		"lt2":      "#E7E6E6",
		"accent1":  "#4472C4",
		"accent2":  "#ED7D31",
		"accent3":  "#A5A5A5",
		"accent4":  "#FFC000",
		"accent5":  "#5B9BD5",
		"accent6":  "#70AD47",
		"hlink":    "#0563C1",
		"folHlink": "#954F72",
	}
}

func defaultColorMap() map[string]string {
	return map[string]string{
		"bg1":      "lt1",
		"tx1":      "dk1",
		"bg2":      "lt2",
		"tx2":      "dk2",
		"accent1":  "accent1",
		"accent2":  "accent2",
		"accent3":  "accent3",
		"accent4":  "accent4",
		"accent5":  "accent5",
		"accent6":  "accent6",
		"hlink":    "hlink",
		"folHlink": "folHlink",
	}
}

// RenderDeckDTO is the lightweight, JSON-ready presentation payload served to the interactive FE DeckReader.
type RenderDeckDTO struct {
	Format        Format   `json:"format"`
	Metadata      Metadata `json:"metadata"`
	SlideWidthPt  float64  `json:"slide_width_pt"`
	SlideHeightPt float64  `json:"slide_height_pt"`
	SlideCount    int      `json:"slide_count"`
	Slides        []Slide  `json:"slides"`
}

// RenderOptions configures HTML output when rendering slides for search/EPUB/legacy readers.
type RenderOptions struct {
	ImagePrefix  string
	IncludeNotes bool
}
