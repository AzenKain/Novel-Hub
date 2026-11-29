import { describe, expect, it } from "vitest";
import type { ReaderTheme } from "@/stores";
import type { Highlight, PdfOutlineItem } from "@/types";
import {
  flattenPdfOutlines,
  getPdfPageFilter,
  parsePdfHighlightPage,
  parsePdfPageFromLocation,
} from "./pdfTheme";

describe("pdfTheme helpers", () => {
  it("computes visual CSS filters for all reader themes and respects originalColors override", () => {
    const themes: ReaderTheme[] = [
      "light",
      "dark",
      "sepia",
      "warm",
      "coffee",
      "dim",
      "eink",
      "custom",
    ];
    for (const th of themes) {
      expect(getPdfPageFilter(th, true)).toBe("none");
    }
    expect(getPdfPageFilter("light", false)).toBe("none");
    expect(getPdfPageFilter("custom", false)).toBe("none");
    expect(getPdfPageFilter("dark", false)).toContain("invert(");
    expect(getPdfPageFilter("dim", false)).toContain("invert(");
    expect(getPdfPageFilter("coffee", false)).toContain("sepia(");
    expect(getPdfPageFilter("sepia", false)).toContain("sepia(");
    expect(getPdfPageFilter("warm", false)).toContain("sepia(");
    expect(getPdfPageFilter("eink", false)).toContain("grayscale(1)");
  });

  it("parses PDF page numbers safely from location strings", () => {
    expect(parsePdfPageFromLocation("pdf:12")).toBe(12);
    expect(parsePdfPageFromLocation("page:5")).toBe(5);
    expect(parsePdfPageFromLocation("pdf:page=9")).toBe(9);
    expect(parsePdfPageFromLocation("7")).toBe(7);
    expect(parsePdfPageFromLocation("")).toBe(1);
    expect(parsePdfPageFromLocation(null)).toBe(1);
    expect(parsePdfPageFromLocation("0")).toBe(1);
    expect(parsePdfPageFromLocation("-3")).toBe(1);
    expect(parsePdfPageFromLocation("invalid")).toBe(1);
  });

  it("extracts highlight page from cfi_range or start_index fallback", () => {
    const base: Highlight = {
      id: "h1",
      user_id: "u1",
      book_id: "b1",
      chapter_id: "c1",
      text_content: "Sample",
      start_index: 4,
      end_index: 4,
      color: "#fef08a",
      created_at: "",
      updated_at: "",
    };
    expect(parsePdfHighlightPage({ ...base, cfi_range: "pdf:page=8" })).toBe(8);
    expect(parsePdfHighlightPage(base)).toBe(4);
    expect(parsePdfHighlightPage({ ...base, start_index: 0 })).toBeNull();
  });

  it("flattens nested 3-level PDF outlines preserving hierarchy depth", () => {
    const outlines: PdfOutlineItem[] = [
      {
        title: "Part 1",
        pageNumber: 1,
        children: [
          {
            title: "Chapter 1",
            pageNumber: 2,
            children: [{ title: "Section 1.1", pageNumber: 3, children: [] }],
          },
        ],
      },
      { title: "Appendix", pageNumber: null, children: [] },
    ];
    expect(flattenPdfOutlines(outlines)).toEqual([
      { title: "Part 1", pageNumber: 1, depth: 0 },
      { title: "Chapter 1", pageNumber: 2, depth: 1 },
      { title: "Section 1.1", pageNumber: 3, depth: 2 },
      { title: "Appendix", pageNumber: null, depth: 0 },
    ]);
  });
});
