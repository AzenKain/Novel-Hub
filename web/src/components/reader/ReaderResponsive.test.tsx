// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DeckDocument, GridWorkbook, PdfOutlineItem } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const stateMocks = vi.hoisted(() => {
  const outlines: PdfOutlineItem[] = [];
  const mockGetPage = vi.fn(async (pageNum: number) => ({
    pageNumber: pageNum,
    rotate: 0,
    userUnit: 1,
    getViewport: ({
      scale,
      rotation = 0,
    }: {
      scale: number;
      rotation?: number;
    }) => {
      const quarterTurn = ((rotation % 180) + 180) % 180 !== 0;
      const w = quarterTurn ? 800 : 600;
      const h = quarterTurn ? 600 : 800;
      return {
        width: w * scale,
        height: h * scale,
        scale,
        rotation,
      };
    },
    render: () => ({ promise: Promise.resolve(), cancel: vi.fn() }),
    streamTextContent: vi.fn(() => new ReadableStream()),
  }));

  return {
    deck: undefined as DeckDocument | undefined,
    grid: undefined as GridWorkbook | undefined,
    pdfGetDocument: vi.fn(() => ({
      promise: Promise.resolve({
        numPages: 4,
        getPage: mockGetPage,
        destroy: vi.fn(async () => {}),
        cleanup: vi.fn(),
      }),
      destroy: vi.fn(),
    })),
    pdfExtractOutlines: vi.fn(async () => outlines),
  };
});

vi.mock("@/hooks/useDeckQuery", () => ({
  useDeckQuery: () => ({
    data: stateMocks.deck,
    isLoading: false,
    isError: false,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/hooks/useGridQuery", () => ({
  useGridQuery: () => ({
    data: stateMocks.grid,
    isLoading: false,
    isError: false,
    refetch: vi.fn(),
  }),
}));

vi.mock("pdfjs-dist/web/pdf_viewer.css", () => ({}));

vi.mock("@/lib/pdfWorker", () => ({
  pdfjsLib: {
    getDocument: stateMocks.pdfGetDocument,
    get TextLayer() {
      return undefined;
    },
  },
  extractPdfOutlines: stateMocks.pdfExtractOutlines,
  getPdfAssetUrls: () => ({
    wasmUrl: "/pdfjs/wasm/",
    cMapUrl: "/pdfjs/cmaps/",
    cMapPacked: true,
    standardFontDataUrl: "/pdfjs/standard_fonts/",
    iccUrl: "/pdfjs/iccs/",
  }),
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
  initReactI18next: { type: "3rdParty", init: () => {} },
}));

vi.mock("@/i18n", () => ({
  default: { language: "en" },
}));

import { DeckReader } from "./DeckReader";
import { GridReader } from "./GridReader";
import { PdfReader } from "./PdfReader";

interface ViewportProfile {
  name: string;
  width: number;
  height: number;
}

const VIEWPORTS: ViewportProfile[] = [
  { name: "mobile-se", width: 320, height: 568 },
  { name: "mobile-portrait", width: 390, height: 844 },
  { name: "mobile-landscape", width: 667, height: 375 },
  { name: "tablet-portrait", width: 768, height: 1024 },
  { name: "tablet-landscape", width: 1024, height: 768 },
  { name: "laptop-hd", width: 1280, height: 720 },
  { name: "desktop-fhd", width: 1920, height: 1080 },
  { name: "ultrawide", width: 2560, height: 1080 },
  { name: "portrait-monitor", width: 1080, height: 1920 },
];

function buildDeck(widthPt: number, heightPt: number): DeckDocument {
  return {
    format: "pptx",
    metadata: { title: "Responsive Deck", author: "Alice" },
    slide_width_pt: widthPt,
    slide_height_pt: heightPt,
    slide_count: 3,
    slides: [1, 2, 3].map((num, idx) => ({
      index: idx,
      number: num,
      title: `Slide ${num}`,
      background: { kind: "solid", color: "#FFFFFF", opacity: 1 },
      notes: `Notes for slide ${num}`,
      elements: [
        {
          kind: "shape",
          x: 20,
          y: 20,
          width: widthPt - 40,
          height: 60,
          preset_geom: "rect",
          text: {
            wrap: true,
            paragraphs: [{ runs: [{ text: `Slide ${num} Heading`, bold: true }] }],
          },
        },
      ],
    })),
  };
}

function buildGridWorkbook(): GridWorkbook {
  return {
    title: "Responsive Grid",
    format: "xlsx",
    sheet_count: 2,
    active_sheet: 0,
    sheets: [
      { index: 0, name: "Sheet 1", visibility: "visible", max_row: 6, max_col: 6 },
      { index: 1, name: "Sheet 2", visibility: "visible", max_row: 4, max_col: 4 },
    ],
    styles: [{ h_align: "left" }],
    sheet: {
      index: 0,
      name: "Sheet 1",
      visibility: "visible",
      max_row: 6,
      max_col: 6,
      row_start: 0,
      row_count: 6,
      total_rows: 6,
      has_more: false,
      default_col_width_px: 120,
      default_row_height_px: 26,
      show_grid_lines: true,
      freeze: { rows: 1, cols: 4 },
      auto_filter: "A1:C4",
      rows: [
        {
          r: 0,
          cells: [
            { c: 0, t: "string", d: "ID" },
            { c: 1, t: "string", d: "Category" },
            { c: 2, t: "string", d: "Amount" },
            { c: 3, t: "string", d: "Notes" },
          ],
        },
        {
          r: 1,
          cells: [
            { c: 0, t: "number", n: 1, d: "1" },
            { c: 1, t: "string", d: "Hardware" },
            { c: 2, t: "number", n: 500, d: "500" },
            { c: 3, t: "string", d: "OK" },
          ],
        },
        {
          r: 2,
          cells: [
            { c: 0, t: "number", n: 2, d: "2" },
            { c: 1, t: "string", d: "Software" },
            { c: 2, t: "number", n: 200, d: "200" },
            { c: 3, t: "string", d: "Renewal" },
          ],
        },
      ],
      charts: [
        {
          title: "Spend",
          kind: "column",
          categories: ["Hardware", "Software"],
          series: [{ name: "Amount", values: [500, 200] }],
          anchor_row: 3,
          anchor_col: 0,
          width_px: 360,
          height_px: 220,
        },
      ],
      images: [],
    },
  };
}

async function flushAsync() {
  await act(async () => {
    await new Promise((r) => setTimeout(r, 25));
  });
}

describe("Responsive multi-viewport reader suite (PPTX, PDF, XLSX)", () => {
  let host: HTMLDivElement;
  let root: Root;
  let viewport = { width: 1280, height: 720 };
  let roCallbacks: ResizeObserverCallback[] = [];

  const applyViewport = (w: number, h: number) => {
    viewport = { width: w, height: h };
    Object.defineProperty(window, "innerWidth", {
      configurable: true,
      writable: true,
      value: w,
    });
    Object.defineProperty(window, "innerHeight", {
      configurable: true,
      writable: true,
      value: h,
    });
    act(() => {
      window.dispatchEvent(new Event("resize"));
      window.dispatchEvent(new Event("orientationchange"));
      for (const cb of roCallbacks) {
        cb([], {} as ResizeObserver);
      }
    });
  };

  beforeEach(() => {
    vi.clearAllMocks();
    roCallbacks = [];
    viewport = { width: 1280, height: 720 };

    Object.defineProperty(window, "innerWidth", {
      configurable: true,
      writable: true,
      value: viewport.width,
    });
    Object.defineProperty(window, "innerHeight", {
      configurable: true,
      writable: true,
      value: viewport.height,
    });

    (
      globalThis as unknown as { ResizeObserver: typeof ResizeObserver }
    ).ResizeObserver = class {
      constructor(cb: ResizeObserverCallback) {
        roCallbacks.push(cb);
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver;

    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(
      function (this: HTMLElement) {
        if (this.getAttribute("data-testid") === "grid-charts-panel") return 320;
        if (
          this.className?.includes("overflow-auto") ||
          this.getAttribute("role") === "grid"
        ) {
          return viewport.width;
        }
        return viewport.width;
      },
    );
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockImplementation(
      function (this: HTMLElement) {
        if (
          this.className?.includes("overflow-auto") ||
          this.getAttribute("role") === "grid"
        ) {
          return Math.max(200, viewport.height - 80);
        }
        return viewport.height;
      },
    );
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
      function (this: HTMLElement) {
        const isFullscreen =
          Boolean(this.closest('[data-fullscreen="true"]'));
        const w = viewport.width;
        const h = isFullscreen
          ? viewport.height
          : Math.max(200, viewport.height - 88);
        return {
          x: 0,
          y: 0,
          top: 0,
          left: 0,
          right: w,
          bottom: h,
          width: w,
          height: h,
          toJSON: () => ({}),
        } as DOMRect;
      },
    );

    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.restoreAllMocks();
  });

  it("fits PPTX normal & Present/Preview modes across all 9 screen sizes and slide aspect ratios", async () => {
    const aspectRatios: Array<{ label: string; w: number; h: number }> = [
      { label: "16:9", w: 960, h: 540 },
      { label: "4:3", w: 720, h: 540 },
      { label: "9:16 portrait", w: 540, h: 960 },
    ];

    for (const ratio of aspectRatios) {
      stateMocks.deck = buildDeck(ratio.w, ratio.h);

      act(() => {
        root.render(
          <DeckReader
            key={ratio.label}
            bookId={`deck-resp-${ratio.label}`}
            title={`Deck ${ratio.label}`}
            theme="light"
          />,
        );
      });

      // Normal mode across all 9 screen sizes
      for (const vp of VIEWPORTS) {
        applyViewport(vp.width, vp.height);
        await flushAsync();

        const stageSurface = host.querySelector(
          '[data-testid="deck-slide-frame"] .deck-slide-surface',
        ) as HTMLElement;
        expect(stageSurface, `${ratio.label} normal @ ${vp.name}`).toBeTruthy();

        const renderedW = parseFloat(stageSurface.style.width);
        const renderedH = parseFloat(stageSurface.style.height);
        expect(renderedW, `${ratio.label} width @ ${vp.name}`).toBeLessThanOrEqual(
          vp.width,
        );
        expect(renderedH, `${ratio.label} height @ ${vp.name}`).toBeLessThanOrEqual(
          Math.max(200, vp.height - 88),
        );
      }

      // Zoom in manually first, then enter Present/Preview mode to confirm auto-fit resets zoom!
      const zoomInBtn = host.querySelector(
        'button[aria-label="Zoom in"]',
      ) as HTMLButtonElement;
      act(() => {
        zoomInBtn.click();
        zoomInBtn.click();
      });

      const presentBtn = Array.from(host.querySelectorAll("button")).find(
        (b) => b.getAttribute("title") === "Present",
      ) as HTMLButtonElement;
      expect(presentBtn).toBeTruthy();

      act(() => {
        presentBtn.click();
      });
      await flushAsync();

      const rootEl = host.querySelector('[data-testid="deck-reader"]') as HTMLElement;
      expect(rootEl.dataset.fullscreen).toBe("true");
      expect(rootEl.className).toContain("fixed");
      expect(rootEl.className).not.toContain("relative");

      for (const vp of VIEWPORTS) {
        applyViewport(vp.width, vp.height);
        await flushAsync();

        const slideSurface = host.querySelector(
          '[data-testid="deck-slide-frame"] .deck-slide-surface',
        ) as HTMLElement;
        expect(slideSurface, `${ratio.label} present @ ${vp.name}`).toBeTruthy();

        const renderedW = parseFloat(slideSurface.style.width);
        const renderedH = parseFloat(slideSurface.style.height);
        const pillClearance = vp.height < 480 ? 58 : 76;

        expect(renderedW, `${ratio.label} presentW @ ${vp.name}`).toBeLessThanOrEqual(
          vp.width,
        );
        expect(renderedH, `${ratio.label} presentH @ ${vp.name}`).toBeLessThanOrEqual(
          vp.height - pillClearance + 1,
        );

        const pill = host.querySelector(
          '[data-testid="deck-present-controls"]',
        ) as HTMLElement;
        expect(pill).toBeTruthy();
        expect(pill.className).toContain("max-w-[calc(100vw-16px)]");
      }

      // Exit Present mode before next aspect ratio
      const exitBtn = host.querySelector(
        '[data-testid="deck-present-controls"] button[aria-label="Exit"]',
      ) as HTMLButtonElement;
      act(() => {
        exitBtn.click();
      });
      await flushAsync();
      expect(
        (host.querySelector('[data-testid="deck-reader"]') as HTMLElement).dataset
          .fullscreen,
      ).toBe("false");
    }
  });

  it("handles PPTX grid view thumbnails and mobile filmstrip drawer on narrow phones", async () => {
    stateMocks.deck = buildDeck(960, 540);
    applyViewport(320, 568);

    act(() => {
      root.render(<DeckReader bookId="deck-grid" title="Deck Mobile" theme="dark" />);
    });
    await flushAsync();

    // Mobile Fit button must stay visible so zoomed users can reset on 320px phone
    const fitBtn = Array.from(host.querySelectorAll("button")).find(
      (b) => b.getAttribute("title") === "Fit to screen",
    ) as HTMLButtonElement;
    expect(fitBtn).toBeTruthy();
    expect(fitBtn.className).not.toContain("hidden sm:inline-flex");

    // Mobile filmstrip toggle renders drawer + backdrop
    const filmstripToggle = host.querySelector(
      'button[aria-label="Thumbnails"]',
    ) as HTMLButtonElement;
    expect(filmstripToggle).toBeTruthy();
    act(() => {
      filmstripToggle.click();
    });
    expect(
      host.querySelector('[data-testid="deck-filmstrip-backdrop"]'),
    ).toBeTruthy();

    // Switch to Grid view across 320px..2560px viewports
    const gridBtn = Array.from(host.querySelectorAll("button")).find(
      (b) => b.getAttribute("title") === "Grid",
    ) as HTMLButtonElement;
    act(() => {
      gridBtn.click();
    });
    await flushAsync();

    for (const vp of [VIEWPORTS[0], VIEWPORTS[2], VIEWPORTS[3], VIEWPORTS[5], VIEWPORTS[7]]) {
      applyViewport(vp.width, vp.height);
      await flushAsync();
      const cards = host.querySelectorAll(".deck-slide-surface");
      expect(cards.length).toBe(3);
      const w = parseFloat((cards[0] as HTMLElement).style.width);
      expect(w).toBeLessThan(vp.width);
    }
  });

  it("scales PdfReader accurately across mobile/tablet/desktop viewports and supports pinch-to-zoom", async () => {
    applyViewport(320, 568);

    act(() => {
      root.render(
        <PdfReader
          url="https://example.com/sample.pdf"
          title="PDF Sample"
          theme="light"
        />,
      );
    });
    await flushAsync();

    const toolbar = host.querySelector('[data-testid="pdf-toolbar"]') as HTMLElement;
    expect(toolbar.className).toContain("overflow-x-auto");

    for (const vp of [VIEWPORTS[0], VIEWPORTS[2], VIEWPORTS[3], VIEWPORTS[6]]) {
      applyViewport(vp.width, vp.height);
      await flushAsync();
      const canvas = host.querySelector("canvas") as HTMLCanvasElement;
      expect(canvas).toBeTruthy();
      expect(canvas.width).toBeLessThanOrEqual(vp.width);
    }

    // Pinch-to-zoom on scroll container zooms in cleanly without changing page
    const scrollBox = host.querySelector(
      '[data-testid="pdf-scroll-container"]',
    ) as HTMLElement;
    const zoomSpan = host.querySelector(
      '[data-testid="pdf-toolbar"] span.min-w-11',
    ) as HTMLElement;
    const beforePct = parseInt(zoomSpan.textContent || "0", 10);

    const makeTouchEvent = (
      type: string,
      touches: Array<{ clientX: number; clientY: number }>,
    ) => {
      const ev = new Event(type, { bubbles: true, cancelable: true }) as unknown as TouchEvent;
      Object.defineProperty(ev, "touches", { value: touches });
      Object.defineProperty(ev, "changedTouches", { value: touches });
      return ev;
    };

    act(() => {
      scrollBox.dispatchEvent(
        makeTouchEvent("touchstart", [
          { clientX: 100, clientY: 100 },
          { clientX: 200, clientY: 100 },
        ]),
      );
      scrollBox.dispatchEvent(
        makeTouchEvent("touchmove", [
          { clientX: 50, clientY: 100 },
          { clientX: 250, clientY: 100 },
        ]),
      );
      scrollBox.dispatchEvent(makeTouchEvent("touchend", []));
    });
    await flushAsync();

    const afterPct = parseInt(zoomSpan.textContent || "0", 10);
    expect(afterPct).toBeGreaterThan(beforePct);
  });

  it("adapts GridReader charts drawer, frozen columns, AutoFilter menu, and fullscreen across screen sizes", async () => {
    stateMocks.grid = buildGridWorkbook();

    // Desktop 1280x720: keep all 4 frozen columns
    applyViewport(1280, 720);
    act(() => {
      root.render(
        <GridReader bookId="grid-1" title="Budget Grid" theme="dark" />,
      );
    });
    await flushAsync();

    const desktopStickyCells = host.querySelectorAll(
      '[role="gridcell"].sticky',
    );
    expect(desktopStickyCells.length).toBeGreaterThanOrEqual(4);

    // Phone portrait 375x667: heavy freeze.cols caps cleanly so grid stays scrollable
    applyViewport(375, 667);
    await flushAsync();

    const mobileHeaderRow = host.querySelectorAll('[role="row"]')[0];
    const mobileStickyInRow = mobileHeaderRow
      ? mobileHeaderRow.querySelectorAll('[role="gridcell"].sticky').length
      : 0;
    expect(mobileStickyInRow).toBeLessThanOrEqual(2);

    // Charts & Media panel renders as responsive slide-over drawer with backdrop on < lg
    const chartsToggle = Array.from(host.querySelectorAll("button")).find(
      (b) => b.getAttribute("title") === "Charts & Media",
    ) as HTMLButtonElement;
    act(() => {
      chartsToggle.click();
    });
    const drawer = host.querySelector(
      '[data-testid="grid-charts-panel"]',
    ) as HTMLElement;
    const backdrop = host.querySelector(
      '[data-testid="grid-charts-backdrop"]',
    ) as HTMLElement;
    expect(drawer).toBeTruthy();
    expect(backdrop).toBeTruthy();
    expect(drawer.className).toContain("fixed");
    expect(drawer.className).toContain("w-[min(22rem,92vw)]");

    // Close drawer via backdrop click
    act(() => {
      backdrop.click();
    });
    expect(host.querySelector('[data-testid="grid-charts-panel"]')).toBeNull();

    // AutoFilter menu fits strictly within tiny 320x568 phone screen
    applyViewport(320, 568);
    await flushAsync();
    const afBtn = host.querySelector(
      '[data-testid="grid-autofilter-btn"][data-col="1"]',
    ) as HTMLButtonElement;
    expect(afBtn).toBeTruthy();
    act(() => {
      afBtn.click();
    });
    const afMenu = document.body.querySelector(
      '[data-testid="grid-autofilter-menu"]',
    ) as HTMLElement;
    expect(afMenu).toBeTruthy();
    expect(parseFloat(afMenu.style.width)).toBeLessThanOrEqual(304);
    expect(parseFloat(afMenu.style.maxHeight)).toBeLessThanOrEqual(552);

    // GridReader fullscreen toggle uses clean fixed inset-0 without relative conflict
    const fsBtn = Array.from(host.querySelectorAll("button")).find(
      (b) => b.getAttribute("title") === "Fullscreen",
    ) as HTMLButtonElement;
    act(() => {
      fsBtn.click();
    });
    const gridRoot = host.querySelector('[data-testid="grid-reader"]') as HTMLElement;
    expect(gridRoot.dataset.fullscreen).toBe("true");
    expect(gridRoot.className).toContain("fixed");
    expect(gridRoot.className).not.toContain("relative");
  });
});
