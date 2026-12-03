// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WordDocument } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mockWordState = vi.hoisted(() => ({
  data: undefined as WordDocument | undefined,
  isLoading: false,
  error: null as Error | null,
}));

vi.mock("@/hooks", () => ({
  useWordQuery: () => mockWordState,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (
      key: string,
      defaultOrOpts?: string | Record<string, unknown>,
      opts?: Record<string, unknown>,
    ) => {
      let msg = typeof defaultOrOpts === "string" ? defaultOrOpts : key;
      const vars =
        typeof defaultOrOpts === "object" && defaultOrOpts !== null
          ? defaultOrOpts
          : opts;
      if (vars) {
        for (const [k, v] of Object.entries(vars)) {
          msg = msg.replace(new RegExp(`\\{\\{${k}\\}\\}`, "g"), String(v));
        }
      }
      return msg;
    },
  }),
}));

import { buildDomTtsTextMap, highlightTtsTextMapRange } from "@/lib/readerHighlight";
import { WordReader } from "./WordReader";

function buildSampleWordDoc(): WordDocument {
  return {
    format: "docx",
    metadata: {
      title: "KHOA LUAN TOT NGHIEP",
      author: "Do Duy Khanh",
    },
    page: {
      width_pt: 595.35,
      height_pt: 842,
      margin_top_pt: 56.7,
      margin_right_pt: 56.7,
      margin_bottom_pt: 56.7,
      margin_left_pt: 72,
      content_width_pt: 466.65,
      body_size_pt: 13,
      body_family: "Times New Roman, serif",
    },
    outline: [
      { title: "TRANG BIA", level: 1, section_index: 0, id: "sec_cover" },
      {
        title: "CHUONG 1. GIOI THIEU",
        level: 1,
        section_index: 1,
        id: "sec_ch1",
      },
    ],
    sections: [
      {
        index: 0,
        title: "TRANG BIA",
        level: 1,
        blocks: [
          {
            kind: "paragraph",
            paragraph: {
              id: "sec_cover",
              tag: "p",
              align: "center",
              post_rules: [{ width_pt: 180, align: "center", below: true }],
              runs: [{ text: "TRUONG DAI HOC THANG LONG", bold: true }],
            },
          },
          {
            kind: "paragraph",
            paragraph: {
              tag: "p",
              tabs: [
                { pos_pt: 63.8, align: "left" },
                { pos_pt: 255.15, align: "left" },
              ],
              runs: [
                { is_tab: true },
                { text: "GIANG VIEN HUONG DAN:", bold: true },
                { is_tab: true },
                { text: "ThS. NGO MANH CUONG" },
              ],
            },
          },
          {
            kind: "paragraph",
            paragraph: {
              tag: "p",
              indent_left_pt: 360,
              runs: [{ text: "SINH VIEN - Do Duy Khanh", italic: true }],
            },
          },
          { kind: "page_break" },
          {
            kind: "paragraph",
            paragraph: {
              tag: "p",
              align: "center",
              runs: [{ text: "LOI CAM ON", bold: true }],
            },
          },
          {
            kind: "paragraph",
            paragraph: {
              tag: "p",
              class_name: "worddoc-toc",
              in_toc: true,
              indent_left_pt: 42.5,
              first_line_pt: -28.4,
              tabs: [
                { pos_pt: 63.8, align: "left" },
                { pos_pt: 467.25, align: "right", leader: "dot" },
              ],
              runs: [
                { text: "1.1.", hyperlink: "#sec_ch1" },
                { is_tab: true, hyperlink: "#sec_ch1" },
                { text: "Phat bieu bai toan", hyperlink: "#sec_ch1" },
                { is_tab: true, hyperlink: "#sec_ch1" },
                { text: "12", hyperlink: "#sec_ch1" },
              ],
            },
          },
        ],
      },
      {
        index: 1,
        title: "CHUONG 1. GIOI THIEU",
        level: 1,
        blocks: [
          {
            kind: "paragraph",
            section_layout_idx: 1,
            paragraph: {
              id: "sec_ch1",
              tag: "h1",
              indent_left_pt: 1699 / 20,
              first_line_pt: -1699 / 20,
              runs: [{ text: "CHUONG 1. GIOI THIEU", bold: true }],
            },
          },
          {
            kind: "paragraph",
            section_layout_idx: 1,
            paragraph: {
              tag: "p",
              runs: [
                { text: "He thong AI Agent ho tro tu van hoc vu." },
                { footnote_id: "1" },
              ],
            },
          },
          {
            kind: "paragraph",
            section_layout_idx: 1,
            paragraph: {
              tag: "p",
              runs: [
                {
                  image_url: "/api/v1/reader/b1/asset/word/media/logo.png",
                  image_alt: "University Logo",
                  image_width_pt: 140,
                },
              ],
            },
          },
          {
            kind: "table",
            section_layout_idx: 1,
            table: {
              rows: [
                {
                  cells: [
                    { blocks: [{ kind: "paragraph", paragraph: { tag: "p", runs: [{ text: "[1]" }] } }] },
                    { blocks: [{ kind: "paragraph", paragraph: { tag: "p", runs: [{ text: "Tai lieu A." }] } }] },
                  ],
                },
              ],
            },
          },
        ],
      },
    ],
    footer_profiles: [
      {},
      {
        page_num_start: 1,
        blocks: [
          {
            kind: "paragraph",
            paragraph: {
              tag: "p",
              align: "center",
              runs: [{ text: "2", field_type: "page" }],
            },
          },
        ],
      },
    ],
    footnotes: {
      "1": [
        {
          kind: "paragraph",
          paragraph: {
            tag: "p",
            runs: [{ text: "Tai lieu tham khao so 1." }],
          },
        },
      ],
    },
  };
}

describe("WordReader", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    mockWordState.data = buildSampleWordDoc();
    mockWordState.isLoading = false;
    mockWordState.error = null;
    Element.prototype.scrollIntoView = vi.fn();
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
  });

  it("renders centered cover heading with external rule, tab-stop metadata row, proportional signature indent, and left-aligned chapter heading in Paper view", async () => {
    const onImageClick = vi.fn();
    await act(async () => {
      root.render(
        <WordReader
          bookId="b1"
          title="Thesis"
          theme="light"
          initialSection={1}
          onImageClick={onImageClick}
        />,
      );
    });

    const paper1 = host.querySelector('[data-testid="word-paper-1-1"]') as HTMLElement | null;
    const paper2 = host.querySelector('[data-testid="word-paper-1-2"]') as HTMLElement | null;
    expect(paper1).not.toBeNull();
    expect(paper2).not.toBeNull();
    expect(paper2?.textContent).toContain("LOI CAM ON");
    // Paper mode toolbar shows total paginated paper count (3 pages: 2 in Sec1 + 1 in Sec2)
    expect(host.textContent).toContain("/ 3");

    // TOC row shows page number 12 without blue hyperlink underline
    const tocLink = Array.from(paper2?.querySelectorAll("a") ?? []).find((a) =>
      a.textContent?.includes("Phat bieu bai toan"),
    ) as HTMLElement | undefined;
    expect(tocLink).not.toBeUndefined();
    expect(tocLink?.className).toContain("no-underline");
    expect(paper2?.textContent).toContain("12");

    // Centered university line stays intact with <hr> outside <p>
    const coverP = host.querySelector('#sec_cover') as HTMLElement | null;
    expect(coverP?.tagName).toBe("P");
    expect(coverP?.style.textAlign).toBe("center");
    expect(coverP?.querySelector("hr")).toBeNull();
    expect(host.querySelector(".worddoc-p-wrap hr")).not.toBeNull();

    // Tab stops produce aligned column structure
    expect(host.querySelector(".worddoc-tab-row")).not.toBeNull();
    expect(host.textContent).toContain("GIANG VIEN HUONG DAN:");
    expect(host.textContent).toContain("ThS. NGO MANH CUONG");

    // Large right signature indent uses proportional percentage instead of 12em clamp
    const sigP = Array.from(host.querySelectorAll("p")).find((el) =>
      el.textContent?.includes("SINH VIEN"),
    ) as HTMLElement | undefined;
    expect(sigP?.style.marginLeft).toContain("%");

    // Chapter heading with left == -hanging resolves to 0 left indent and left align
    const h1 = host.querySelector("#sec_ch1") as HTMLElement | null;
    expect(h1?.style.textAlign).toBe("left");
    expect(h1?.style.textIndent).toBe("");

    // Borderless reference table cells have no forced 1px grid border
    const refCell = Array.from(host.querySelectorAll("td")).find((td) =>
      td.textContent?.includes("Tai lieu A."),
    ) as HTMLElement | undefined;
    expect(refCell?.style.borderTop).toBe("");

    // Cover page (layout 0) has no footer, while Chapter 1 (layout 1, start=1) displays centered footer page number 1
    expect(paper1?.querySelector("footer")).toBeNull();
    const ch1Paper = host.querySelector('[data-testid="word-paper-2-1"]');
    expect(ch1Paper?.querySelector("footer")?.textContent).toBe("1");

    // Image click callback fires
    const img = host.querySelector("img") as HTMLImageElement | null;
    expect(img).not.toBeNull();
    act(() => {
      img?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(onImageClick).toHaveBeenCalledTimes(1);
  });

  it("switches to Flow view, highlights search matches, navigates outline/sections, and opens Notes drawer", async () => {
    const onSectionChange = vi.fn();
    await act(async () => {
      root.render(
        <WordReader
          bookId="b1"
          title="Thesis"
          theme="dark"
          initialSection={1}
          onSectionChange={onSectionChange}
        />,
      );
    });

    expect(onSectionChange).toHaveBeenCalledWith(1, 2);

    // Toggle paper brightness switches dark paper theme vs crisp white sheet
    const inkBtn = host.querySelector(
      'button[aria-label="Toggle paper brightness"]',
    );
    expect(inkBtn).not.toBeNull();
    act(() => {
      inkBtn?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    const darkPaper = host.querySelector('[data-testid="word-paper-1-1"]') as HTMLElement | null;
    expect(darkPaper?.style.backgroundColor).toBe("rgb(27, 31, 41)");

    // Switch to Flow view
    const flowBtn = host.querySelector('button[title="Reflow view"]');
    expect(flowBtn).not.toBeNull();
    act(() => {
      flowBtn?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(host.querySelector('[data-testid="word-flow-section-1"]')).not.toBeNull();

    // Search highlights matching text
    const searchInput = host.querySelector(
      'input[type="search"]',
    ) as HTMLInputElement | null;
    expect(searchInput).not.toBeNull();
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      )?.set;
      setter?.call(searchInput, "AI Agent");
      searchInput?.dispatchEvent(new Event("input", { bubbles: true }));
    });
    expect(host.querySelectorAll("mark[data-word-match]").length).toBe(1);

    // Open Footnotes drawer
    const notesBtn = host.querySelector('button[aria-label="Notes"]');
    expect(notesBtn).not.toBeNull();
    act(() => {
      notesBtn?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(host.querySelector('[data-testid="word-notes-panel"]')?.textContent).toContain(
      "Tai lieu tham khao so 1.",
    );

    // Next section updates section state
    const nextBtn = host.querySelector('button[aria-label="Next section"]');
    act(() => {
      nextBtn?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(onSectionChange).toHaveBeenLastCalledWith(2, 2);
  });

  it("exposes TTS scroll viewport and body-only surfaces excluding headers/footers", async () => {
    const store = new Map<string, { ranges: Range[] }>();
    const prevCss = (globalThis as unknown as { CSS?: unknown }).CSS;
    const prevHighlight = (window as unknown as { Highlight?: unknown }).Highlight;
    class FakeHighlight {
      ranges: Range[];
      priority = 0;
      constructor(...ranges: Range[]) {
        this.ranges = ranges;
      }
    }
    (globalThis as unknown as { CSS: unknown }).CSS = { highlights: store };
    (window as unknown as { Highlight: unknown }).Highlight = FakeHighlight;

    try {
      await act(async () => {
        root.render(<WordReader bookId="b1" title="Thesis" theme="light" />);
      });

      expect(
        host.querySelector('[data-tts-scroll-viewport="true"]'),
      ).not.toBeNull();
      const surfaces = host.querySelectorAll('[data-word-tts-surface="true"]');
      expect(surfaces.length).toBeGreaterThanOrEqual(2);

      // Build DOM TTS map across rendered pages: should read cover & chapter bodies, not footer numbers
      const map = buildDomTtsTextMap(host, { mode: "visible" });
      expect(map.text).toContain("TRUONG DAI HOC THANG LONG");
      expect(map.text).toContain("CHUONG 1. GIOI THIEU");

      const wordIdx = map.text.indexOf("CHUONG");
      expect(wordIdx).toBeGreaterThanOrEqual(0);
      highlightTtsTextMapRange(map, wordIdx, 6, host);
      expect(store.get("tts-active-word")?.ranges[0].toString()).toBe("CHUONG");

      // Re-rendering with same props should preserve inner paper DOM nodes (React.memo)
      const paperBefore = host.querySelector('[data-testid="word-paper-1-1"]');
      await act(async () => {
        root.render(<WordReader bookId="b1" title="Thesis" theme="light" />);
      });
      const paperAfter = host.querySelector('[data-testid="word-paper-1-1"]');
      expect(paperAfter).toBe(paperBefore);
    } finally {
      (globalThis as unknown as { CSS?: unknown }).CSS = prevCss;
      (window as unknown as { Highlight?: unknown }).Highlight = prevHighlight;
    }
  });
});
