import type { ReaderTheme } from "@/stores";
import type { Highlight } from "./book";

export interface PdfOutlineItem {
  title: string;
  pageNumber: number | null;
  children: PdfOutlineItem[];
}

export type PdfFitMode = "width" | "page" | "custom";
export type PdfViewMode = "single" | "scroll";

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
  ) => void;
  onOpenQuoteCard?: (text: string) => void;
}
