import type { TFunction } from "i18next";
import type { ReaderTheme } from "@/stores";

export type DeckViewMode = "single" | "scroll" | "grid";

export interface DeckMetadata {
  title: string;
  author: string;
  subject?: string;
  description?: string;
  keywords?: string;
  creator?: string;
}

export interface DeckGradientStop {
  position: number;
  color: string;
  opacity: number;
}

export interface DeckFill {
  kind: "none" | "solid" | "linear" | "radial" | "picture";
  color?: string;
  pattern_preset?: string;
  pattern_bg_color?: string;
  opacity: number;
  angle_deg?: number;
  stops?: DeckGradientStop[];
  asset_path?: string;
  asset_url?: string;
  tile?: boolean;
}

export interface DeckStroke {
  color: string;
  opacity: number;
  width_pt: number;
  dash?: string;
  head_arrow?: string;
  tail_arrow?: string;
}

export interface DeckShadow {
  color: string;
  opacity: number;
  blur_pt: number;
  offset_x_pt: number;
  offset_y_pt: number;
}

export interface DeckTextRun {
  text: string;
  break?: boolean;
  font_family?: string;
  font_size_pt?: number;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  strike?: boolean;
  caps?: string;
  color?: string;
  highlight?: string;
  vert_align?: string;
  hyperlink?: string;
}

export interface DeckTextParagraph {
  align?: string;
  level?: number;
  bullet_type?: string;
  bullet_char?: string;
  auto_num_type?: string;
  auto_num_start?: number;
  bullet_color?: string;
  margin_left_pt?: number;
  indent_pt?: number;
  space_before_pt?: number;
  space_after_pt?: number;
  line_spacing_mult?: number;
  runs: DeckTextRun[];
}

export interface DeckTextBody {
  paragraphs: DeckTextParagraph[];
  margin_left_pt?: number;
  margin_right_pt?: number;
  margin_top_pt?: number;
  margin_bottom_pt?: number;
  vert_align?: string;
  wrap: boolean;
  font_scale?: number;
  norm_autofit?: boolean;
}

export interface DeckTableCell {
  col_span?: number;
  row_span?: number;
  fill?: DeckFill;
  border_top?: DeckStroke;
  border_right?: DeckStroke;
  border_bottom?: DeckStroke;
  border_left?: DeckStroke;
  vert_align?: string;
  text?: DeckTextBody;
  merged?: boolean;
}

export interface DeckTableRow {
  height_pt?: number;
  cells: DeckTableCell[];
}

export interface DeckTable {
  col_widths_pt: number[];
  rows: DeckTableRow[];
  header_row?: boolean;
  banded_rows?: boolean;
}

export interface DeckChartPattern {
  preset: string;
  fg_color?: string;
  bg_color?: string;
}

export interface DeckChartSeries {
  name?: string;
  color?: string;
  point_colors?: string[];
  point_patterns?: DeckChartPattern[];
  x_values?: number[];
  values: number[];
}

export interface DeckChart {
  chart_type:
    | "col"
    | "bar"
    | "line"
    | "pie"
    | "doughnut"
    | "area"
    | "scatter"
    | "radar";
  grouping?: string;
  title?: string;
  categories?: string[];
  series: DeckChartSeries[];
  show_legend?: boolean;
  hole_size_pct?: number;
  first_slice_angle?: number;
}

export interface DeckElement {
  id?: string;
  name?: string;
  kind:
    | "shape"
    | "picture"
    | "table"
    | "chart"
    | "media"
    | "connector"
    | "group";
  x: number;
  y: number;
  width: number;
  height: number;
  rotation_deg?: number;
  flip_h?: boolean;
  flip_v?: boolean;
  placeholder_type?: string;
  placeholder_idx?: number;
  preset_geom?: string;
  svg_path?: string;
  view_box_w?: number;
  view_box_h?: number;
  fill?: DeckFill;
  stroke?: DeckStroke;
  shadow?: DeckShadow;
  opacity?: number;
  text?: DeckTextBody;
  asset_path?: string;
  asset_url?: string;
  alt_text?: string;
  media_kind?: "image" | "audio" | "video" | "";
  crop_left?: number;
  crop_top?: number;
  crop_right?: number;
  crop_bottom?: number;
  table?: DeckTable;
  chart?: DeckChart;
  children?: DeckElement[];
}

export interface DeckTransition {
  type?: string;
  duration_ms?: number;
}

export interface DeckSlide {
  index: number;
  number: number;
  title?: string;
  hidden?: boolean;
  layout_name?: string;
  background?: DeckFill;
  elements: DeckElement[];
  notes?: string;
  notes_paragraphs?: DeckTextParagraph[];
  transition?: DeckTransition;
}

export interface DeckDocument {
  format: string;
  metadata: DeckMetadata;
  slide_width_pt: number;
  slide_height_pt: number;
  slide_count: number;
  slides: DeckSlide[];
}

export interface DeckReaderProps {
  bookId: string;
  fileId?: string;
  title: string;
  theme: ReaderTheme;
  initialSlide?: number;
  jumpToSlide?: number | null;
  onJumpHandled?: () => void;
  onSlideChange?: (slideNumber: number, totalSlides: number) => void;
  onImageClick?: (target: { image_url: string; x: number; y: number }) => void;
}

export interface DeckSlideCanvasProps {
  slide: DeckSlide;
  slideWidthPt: number;
  slideHeightPt: number;
  scale: number;
  interactive?: boolean;
  onImageClick?: (target: { image_url: string; x: number; y: number }) => void;
}

export interface DeckChartSvgProps {
  chart: DeckChart;
  width: number;
  height: number;
}

export interface DeckToolbarProps {
  t: TFunction;
  currentSlide: number;
  totalSlides: number;
  viewMode: DeckViewMode;
  scalePercent: number;
  fitToScreen: boolean;
  showFilmstrip: boolean;
  showNotes: boolean;
  hasNotes: boolean;
  isFullscreen: boolean;
  onPrevSlide: () => void;
  onNextSlide: () => void;
  onJumpToSlide: (slide: number) => void;
  onChangeViewMode: (mode: DeckViewMode) => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onToggleFit: () => void;
  onToggleFilmstrip: () => void;
  onToggleNotes: () => void;
  onToggleFullscreen: () => void;
}
