import type { TFunction } from "i18next";
import type { ReaderTheme } from "@/stores";

export type GridCellType =
  | "empty"
  | "number"
  | "string"
  | "bool"
  | "error"
  | "date";

export interface GridBorderSide {
  style?: string;
  color?: string;
}

export interface GridStyle {
  num_fmt?: string;
  font_name?: string;
  font_size?: number;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  strike?: boolean;
  font_color?: string;
  fill_color?: string;
  h_align?: string;
  v_align?: string;
  wrap_text?: boolean;
  indent?: number;
  rotation?: number;
  border_top?: GridBorderSide;
  border_right?: GridBorderSide;
  border_bottom?: GridBorderSide;
  border_left?: GridBorderSide;
}

export interface GridComment {
  author?: string;
  text: string;
}

export interface GridCell {
  c: number;
  t: GridCellType;
  r?: string;
  n?: number;
  b?: boolean;
  d: string;
  dc?: string;
  f?: string;
  s?: number;
  cm?: GridComment;
  hl?: string;
}

export interface GridRow {
  r: number;
  h?: number;
  hidden?: boolean;
  cells: GridCell[];
}

export interface GridColDef {
  start: number;
  end: number;
  width_px: number;
  hidden?: boolean;
}

export interface GridMerge {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

export interface GridFreezePane {
  rows?: number;
  cols?: number;
}

export interface GridTableDef {
  name: string;
  ref: string;
  columns?: string[];
  has_totals?: boolean;
  header_count?: number;
}

export interface GridChartSeries {
  name?: string;
  values: number[];
  color?: string;
}

export interface GridChart {
  title?: string;
  kind: string;
  categories?: string[];
  series: GridChartSeries[];
  anchor_col?: number;
  anchor_row?: number;
  width_px?: number;
  height_px?: number;
}

export interface GridImage {
  asset_path: string;
  asset_url?: string;
  alt?: string;
  anchor_col?: number;
  anchor_row?: number;
  width_px?: number;
  height_px?: number;
}

export interface GridSheetSummary {
  index: number;
  name: string;
  visibility?: string;
  max_row: number;
  max_col: number;
}

export interface GridSheetData {
  index: number;
  name: string;
  visibility?: string;
  max_row: number;
  max_col: number;
  row_start: number;
  row_count: number;
  total_rows: number;
  has_more: boolean;
  default_col_width_px: number;
  default_row_height_px: number;
  show_grid_lines: boolean;
  cols?: GridColDef[];
  frozen_rows?: GridRow[];
  carry_rows?: GridRow[];
  rows: GridRow[];
  merges?: GridMerge[];
  freeze?: GridFreezePane;
  auto_filter?: string;
  tables?: GridTableDef[];
  charts?: GridChart[];
  images?: GridImage[];
}

export interface GridWorkbook {
  title?: string;
  author?: string;
  format: string;
  date_1904?: boolean;
  sheet_count: number;
  active_sheet: number;
  sheets: GridSheetSummary[];
  styles?: GridStyle[];
  sheet?: GridSheetData;
  warnings?: string[];
}

export interface GridCellPos {
  row: number;
  col: number;
}

export interface GridSortState {
  col: number;
  direction: "asc" | "desc";
}

export interface GridReaderProps {
  bookId: string;
  fileId?: string;
  title: string;
  theme: ReaderTheme;
  initialSheet?: number; // 1-based sheet index
  jumpToSheet?: number | null; // 1-based sheet index
  onJumpHandled?: () => void;
  onSheetChange?: (sheetNumber: number, totalSheets: number) => void;
  onImageClick?: (src: string, alt?: string) => void;
}

export interface GridToolbarProps {
  t: TFunction;
  format: string;
  maxRow: number;
  maxCol: number;
  searchQuery: string;
  matchCount: number;
  activeMatchIdx: number;
  showFormulas: boolean;
  wrapText: boolean;
  showGridLines: boolean;
  showCharts: boolean;
  mediaCount: number;
  zoom: number;
  isFullscreen: boolean;
  warningsCount: number;
  onSearchChange: (q: string) => void;
  onPrevMatch: () => void;
  onNextMatch: () => void;
  onToggleFormulas: () => void;
  onToggleWrap: () => void;
  onToggleGridLines: () => void;
  onToggleCharts: () => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onResetZoom: () => void;
  onToggleFullscreen: () => void;
}

export interface GridFormulaBarProps {
  t: TFunction;
  selectedPos: GridCellPos | null;
  selectedCell: GridCell | null;
  showFormulas: boolean;
  copied: boolean;
  onCopy: () => void;
}

export interface GridSheetTabsProps {
  t: TFunction;
  sheets: GridSheetSummary[];
  activeSheet: number;
  sheetData?: GridSheetData;
  onSelectSheet: (sheetIdx: number) => void;
  onPrevRows: () => void;
  onNextRows: () => void;
}

export interface GridCanvasProps {
  t: TFunction;
  sheet: GridSheetData;
  rows: GridRow[];
  styles: GridStyle[];
  theme: ReaderTheme;
  zoom: number;
  showFormulas: boolean;
  wrapText: boolean;
  showGridLines: boolean;
  selectedPos: GridCellPos | null;
  searchMatches: GridCellPos[];
  activeMatchIdx: number;
  sortState: GridSortState | null;
  customColWidths: Record<number, number>;
  scrollToRowSignal?: {
    row: number;
    col?: number;
    sheetIndex?: number;
    token: number;
  } | null;
  onSelectCell: (pos: GridCellPos) => void;
  onToggleSort: (col: number) => void;
  onResizeCol: (col: number, widthPx: number) => void;
  onNavigateInternalLink?: (sheetName: string | null, cellRef: string) => void;
}

export interface GridChartsPanelProps {
  t: TFunction;
  charts: GridChart[];
  images: GridImage[];
  tables?: GridTableDef[];
  onSelectTable?: (tableRef: string) => void;
  onClose: () => void;
  onImageClick?: (src: string, alt?: string) => void;
}

export interface GridChartSvgProps {
  chart: GridChart;
}
