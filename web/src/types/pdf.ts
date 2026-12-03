import type { TFunction } from "i18next";
import type { PDFDocumentProxy } from "pdfjs-dist";
import type { ReaderTheme } from "@/stores";
import type { Highlight } from "./book";

export interface PdfOutlineItem {
  title: string;
  pageNumber: number | null;
  children: PdfOutlineItem[];
}

export interface FlatPdfOutlineItem {
  title: string;
  pageNumber: number | null;
  depth: number;
}

export interface RawPdfOutlineNode {
  title: string;
  dest: string | unknown[] | null;
  items?: RawPdfOutlineNode[];
}

export type PdfFitMode = "width" | "page" | "custom";
export type PdfViewMode = "single" | "scroll";

export interface PdfPageCanvasProps {
  pdfDoc: PDFDocumentProxy;
  pageNumber: number;
  scale: number;
  rotation: number;
  filterStyle: string;
  highlightCount?: number;
  onPageDimensions?: (pageNumber: number, width: number, height: number) => void;
}

export interface PdfToolbarProps {
  t: TFunction;
  currentPage: number;
  totalPages: number;
  scale: number;
  fitMode: PdfFitMode;
  viewMode: PdfViewMode;
  theme: ReaderTheme;
  originalColors: boolean;
  onPrevPage: () => void;
  onNextPage: () => void;
  onJumpToPage: (page: number) => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onSelectFitMode: (mode: "width" | "page") => void;
  onToggleViewMode: () => void;
  onRotate: () => void;
  onToggleOriginalColors: () => void;
}

export interface PdfReaderProps {
  url: string;
  title: string;
  theme: ReaderTheme;
  initialPage?: number;
  jumpToPage?: number | null;
  onJumpHandled?: () => void;
  onPageChange?: (page: number, totalPages: number) => void;
  onOutlinesLoaded?: (outlines: PdfOutlineItem[]) => void;
  allowHighlights?: boolean;
  highlights?: Highlight[];
  onCreateHighlight?: (
    text: string,
    pageNumber: number,
    color: string,
    note?: string,
    isShared?: boolean,
  ) => void;
  onOpenQuoteCard?: (text: string) => void;
  ttsSupported?: boolean;
  onReadSelection?: (text: string, range: Range | null) => void;
  onReadFromHere?: (text: string, range: Range | null) => void;
}
