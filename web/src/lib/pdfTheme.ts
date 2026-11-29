import type { ReaderTheme } from "@/stores";
import type { Highlight, PdfOutlineItem } from "@/types";

export function getPdfPageFilter(
  theme: ReaderTheme,
  originalColors: boolean,
): string {
  if (originalColors) {
    return "none";
  }
  switch (theme) {
    case "dark":
      return "invert(0.88) hue-rotate(180deg) contrast(0.95)";
    case "dim":
      return "invert(0.82) hue-rotate(180deg) brightness(0.92)";
    case "coffee":
      return "invert(0.86) hue-rotate(180deg) sepia(0.28) brightness(0.92)";
    case "sepia":
      return "sepia(0.35) brightness(0.96) contrast(0.96)";
    case "warm":
      return "sepia(0.16) brightness(0.99)";
    case "eink":
      return "grayscale(1) contrast(1.22)";
    case "light":
    case "custom":
    default:
      return "none";
  }
}

export function parsePdfPageFromLocation(raw?: string | null): number {
  if (!raw) {
    return 1;
  }
  const trimmed = raw.trim();
  const match =
    /^(?:pdf:page=|pdf:|page:)?(\d+)$/i.exec(trimmed) ||
    /pdf:page=(\d+)/i.exec(trimmed);
  if (!match) {
    return 1;
  }
  const parsed = Number.parseInt(match[1], 10);
  return Number.isFinite(parsed) && parsed >= 1 ? parsed : 1;
}

export function parsePdfHighlightPage(h: Highlight): number | null {
  if (h.cfi_range) {
    const match = /pdf:page=(\d+)/i.exec(h.cfi_range.trim());
    if (match) {
      const p = Number.parseInt(match[1], 10);
      if (Number.isFinite(p) && p >= 1) {
        return p;
      }
    }
  }
  if (Number.isFinite(h.start_index) && h.start_index >= 1) {
    return Math.floor(h.start_index);
  }
  return null;
}

export interface FlatPdfOutlineItem {
  title: string;
  pageNumber: number | null;
  depth: number;
}

export function flattenPdfOutlines(
  items: PdfOutlineItem[],
  depth = 0,
): FlatPdfOutlineItem[] {
  const out: FlatPdfOutlineItem[] = [];
  for (const item of items) {
    out.push({
      title: item.title,
      pageNumber: item.pageNumber,
      depth,
    });
    if (item.children?.length) {
      out.push(...flattenPdfOutlines(item.children, depth + 1));
    }
  }
  return out;
}
