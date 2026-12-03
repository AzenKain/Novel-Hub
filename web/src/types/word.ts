import type { TFunction } from "i18next";
import type { ReaderTheme } from "@/stores";

export type WordViewMode = "paper" | "flow";

export interface WordMetadata {
  title: string;
  author?: string;
  subject?: string;
  description?: string;
  keywords?: string[];
  language?: string;
}

export interface WordPageLayout {
  width_pt: number;
  height_pt: number;
  margin_top_pt: number;
  margin_right_pt: number;
  margin_bottom_pt: number;
  margin_left_pt: number;
  content_width_pt: number;
  body_size_pt: number;
  body_family?: string;
}

export interface WordSection {
  index: number;
  title: string;
  level: number;
  blocks: WordBlock[];
}

export interface WordOutlineItem {
  title: string;
  level: number;
  section_index: number;
  id?: string;
}

export interface WordBlock {
  kind: "paragraph" | "table" | "textbox" | "rule" | "page_break";
  section_layout_idx?: number;
  paragraph?: WordParagraph;
  table?: WordTable;
  textbox?: WordBlock[];
  rule?: WordRule;
}

export interface WordFooterProfile {
  blocks?: WordBlock[];
  first_blocks?: WordBlock[];
  page_num_start?: number;
  title_page?: boolean;
}

export interface WordRule {
  width_pt?: number;
  align?: string;
  below?: boolean;
}

export interface WordTabStop {
  pos_pt: number;
  align?: string;
  leader?: string;
}

export interface WordParagraph {
  id?: string;
  tag: "p" | "h1" | "h2" | "h3" | "h4" | "h5" | "h6" | "blockquote";
  class_name?: string;
  is_title?: boolean;
  align?: string;
  rtl?: boolean;
  in_toc?: boolean;
  page_break_before?: boolean;
  is_list_item?: boolean;
  list_marker?: string;
  list_format?: string;
  list_level?: number;
  list_num_id?: number;
  list_counter?: number;
  indent_left_pt?: number;
  indent_right_pt?: number;
  first_line_pt?: number;
  space_before_pt?: number;
  space_after_pt?: number;
  line_height?: string;
  shading?: string;
  border_top?: string;
  border_right?: string;
  border_bottom?: string;
  border_left?: string;
  tabs?: WordTabStop[];
  runs?: WordRun[];
  pre_rules?: WordRule[];
  post_rules?: WordRule[];
  bookmarks?: string[];
}

export interface WordRun {
  text?: string;
  ruby_text?: string;
  hyperlink?: string;
  field_type?: string;
  image_url?: string;
  image_alt?: string;
  image_clip?: string;
  image_width_pt?: number;
  image_height_pt?: number;
  footnote_id?: string;
  endnote_id?: string;
  textbox?: WordBlock[];
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  underline_style?: string;
  strike?: boolean;
  caps?: boolean;
  small_caps?: boolean;
  vert_align?: string;
  color?: string;
  highlight?: string;
  font_size_pt?: number;
  font_family?: string;
  rtl?: boolean;
  is_line_break?: boolean;
  is_tab?: boolean;
}

export interface WordTable {
  align?: string;
  width_pt?: number;
  width_pct?: number;
  indent_pt?: number;
  col_widths_pt?: number[];
  border_top?: string;
  border_right?: string;
  border_bottom?: string;
  border_left?: string;
  rows: WordTableRow[];
}

export interface WordTableRow {
  is_header?: boolean;
  height_pt?: number;
  cells: WordTableCell[];
}

export interface WordTableCell {
  col_span?: number;
  row_span?: number;
  is_header?: boolean;
  align?: string;
  valign?: string;
  shading?: string;
  border_top?: string;
  border_right?: string;
  border_bottom?: string;
  border_left?: string;
  width_pt?: number;
  blocks: WordBlock[];
}

export interface WordDocument {
  format: string;
  metadata: WordMetadata;
  page: WordPageLayout;
  sections: WordSection[];
  outline?: WordOutlineItem[];
  footnotes?: Record<string, WordBlock[]>;
  endnotes?: Record<string, WordBlock[]>;
  headers?: WordBlock[];
  footers?: WordBlock[];
  footer_profiles?: WordFooterProfile[];
}

export interface WordReaderProps {
  bookId: string;
  fileId?: string;
  title?: string;
  theme: ReaderTheme;
  initialSection?: number;
  jumpToSection?: number | null;
  onJumpHandled?: () => void;
  onSectionChange?: (sectionNumber: number, totalSections: number) => void;
  onImageClick?: (target: { image_url: string; x?: number; y?: number }) => void;
}

export interface WordToolbarProps {
  t: TFunction;
  doc: WordDocument;
  activeSection: number;
  totalSections: number;
  viewMode: WordViewMode;
  useOriginalPaper: boolean;
  zoom: number;
  fitScale: number;
  outlineOpen: boolean;
  notesOpen: boolean;
  isFullscreen: boolean;
  hasNotes: boolean;
  searchQuery: string;
  searchMatchIndex: number;
  searchMatchCount: number;
  onToggleOutline: () => void;
  onToggleNotes: () => void;
  onTogglePaperMode: () => void;
  onPrevSection: () => void;
  onNextSection: () => void;
  onSelectSection: (sectionNumber: number) => void;
  onChangeViewMode: (mode: WordViewMode) => void;
  onSearchQueryChange: (value: string) => void;
  onSearchPrev: () => void;
  onSearchNext: () => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onZoomFit: () => void;
  onToggleFullscreen: () => void;
}
