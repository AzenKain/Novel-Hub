// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PdfOutlineItem } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mocks = vi.hoisted(() => {
  const outlines: PdfOutlineItem[] = [
    { title: "Intro", pageNumber: 1, children: [] },
    { title: "Chapter 1", pageNumber: 3, children: [] },
  ];
  const mockStreamTextContent = vi.fn(() => new ReadableStream());
  const mockGetPage = vi.fn(async (pageNum: number) => ({
    pageNumber: pageNum,
    rotate: 0,
    userUnit: mocks.userUnit,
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
    render: () => ({
      promise: Promise.resolve(),
      cancel: vi.fn(),
    }),
    streamTextContent: mockStreamTextContent,
  }));

  const mockDocDestroy = vi.fn(async () => {});

  const mockGetDocument = vi.fn((opts: { password?: string }) => {
    if (opts?.password === undefined && mocks.requirePassword) {
      const err = Object.assign(new Error("Need password"), {
        name: "PasswordException",
        code: 1,
      });
      return { promise: Promise.reject(err), destroy: vi.fn() };
    }
    if (mocks.requirePassword && opts?.password !== "secret") {
      const err = Object.assign(new Error("Wrong password"), {
        name: "PasswordException",
        code: 2,
      });
      return { promise: Promise.reject(err), destroy: vi.fn() };
    }
    return {
      promise: Promise.resolve({
        numPages: 5,
        getPage: mockGetPage,
        destroy: mockDocDestroy,
        cleanup: vi.fn(),
      }),
      destroy: vi.fn(),
    };
  });

  return {
    outlines,
    requirePassword: false,
    userUnit: 1,
    textLayerCtor: undefined as
      | (new (opts: {
          textContentSource: unknown;
          container: HTMLElement;
          viewport: unknown;
        }) => { render: () => Promise<void>; cancel: () => void })
      | undefined,
    mockStreamTextContent,
    mockGetPage,
    mockGetDocument,
    mockDocDestroy,
    mockExtractOutlines: vi.fn(async () => outlines),
  };
});

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string | Record<string, unknown>) =>
      typeof fallback === "string" ? fallback : key,
  }),
  initReactI18next: { type: "3rdParty", init: () => {} },
}));

vi.mock("@/i18n", () => ({
  default: { language: "en" },
}));

vi.mock("pdfjs-dist/web/pdf_viewer.css", () => ({}));

vi.mock("@/lib/pdfWorker", () => ({
  pdfjsLib: {
    getDocument: mocks.mockGetDocument,
    get TextLayer() {
      return mocks.textLayerCtor;
    },
  },
  extractPdfOutlines: mocks.mockExtractOutlines,
  getPdfAssetUrls: () => ({
    wasmUrl: "/pdfjs/wasm/",
    cMapUrl: "/pdfjs/cmaps/",
    cMapPacked: true,
    standardFontDataUrl: "/pdfjs/standard_fonts/",
    iccUrl: "/pdfjs/iccs/",
  }),
}));

import { PdfReader } from "./PdfReader";

async function flush() {
  await act(async () => {
    await new Promise((r) => setTimeout(r, 20));
  });
}

describe("PdfReader", () => {
  let host: HTMLDivElement;
  let root: Root;
  let roObserved: Element[];
  let roCallbacks: ResizeObserverCallback[];
  let mockContainerDims: { width: number; height: number } | null;

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.requirePassword = false;
    mocks.userUnit = 1;
    mocks.textLayerCtor = undefined;
    roObserved = [];
    roCallbacks = [];
    mockContainerDims = null;
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(
      function (this: HTMLElement) {
        if (
          mockContainerDims &&
          this.className?.includes("overflow-auto")
        ) {
          return mockContainerDims.width;
        }
        return 0;
      },
    );
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockImplementation(
      function (this: HTMLElement) {
        if (
          mockContainerDims &&
          this.className?.includes("overflow-auto")
        ) {
          return mockContainerDims.height;
        }
        return 0;
      },
    );
    (
      globalThis as unknown as {
        ResizeObserver: typeof ResizeObserver;
      }
    ).ResizeObserver = class {
      private cb: ResizeObserverCallback;
      constructor(cb: ResizeObserverCallback) {
        this.cb = cb;
        roCallbacks.push(cb);
      }
      observe(el: Element) {
        roObserved.push(el);
      }
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver;
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(async () => {
    vi.restoreAllMocks();
    await act(async () => {
      root.unmount();
    });
    host.remove();
  });

  it("defaults to scroll mode and original colors, emits outlines, navigates pages, and toggles theme filter", async () => {
    const onOutlinesLoaded = vi.fn();
    const onPageChange = vi.fn();

    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/book-1/file",
          title: "Sample Book",
          theme: "dark",
          initialPage: 3,
          onOutlinesLoaded,
          onPageChange,
        }),
      );
    });
    await flush();

    expect(onOutlinesLoaded).toHaveBeenCalledWith(mocks.outlines);
    expect(
      host.querySelector('button[aria-label="Single page"]'),
    ).not.toBeNull();
    const pageDiv = host.querySelector(
      '[data-pdf-page="3"]',
    ) as HTMLElement | null;
    expect(pageDiv).not.toBeNull();
    expect(pageDiv?.style.filter).toBe("");

    // Next page button advances from page 3 -> 4
    const nextBtn = host.querySelector(
      'button[aria-label="Next page"]',
    ) as HTMLButtonElement;
    await act(async () => {
      nextBtn.click();
    });
    await flush();
    expect(
      (host.querySelector('input[inputmode="numeric"]') as HTMLInputElement)
        ?.value,
    ).toBe("4");

    // Toggle Theme filter enables dark CSS filter, then Original colors restores none
    const filterBtn = host.querySelector(
      'button[aria-label="Theme filter"]',
    ) as HTMLButtonElement;
    expect(filterBtn).not.toBeNull();
    await act(async () => {
      filterBtn.click();
    });
    expect(
      (host.querySelector('[data-pdf-page="4"]') as HTMLElement)?.style.filter,
    ).toContain("invert(");

    const originalBtn = host.querySelector(
      'button[aria-label="Original colors"]',
    ) as HTMLButtonElement;
    await act(async () => {
      originalBtn.click();
    });
    expect(
      (host.querySelector('[data-pdf-page="4"]') as HTMLElement)?.style.filter,
    ).toBe("");

    // Wait for debounced onPageChange callback
    await act(async () => {
      await new Promise((r) => setTimeout(r, 1300));
    });
    expect(onPageChange).toHaveBeenCalledWith(4, 5);
  });

  it("renders password prompt on PasswordException and unlocks on correct password", async () => {
    mocks.requirePassword = true;
    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/locked/file",
          title: "Locked Book",
          theme: "light",
        }),
      );
    });
    await flush();

    const input = host.querySelector(
      'input[type="password"]',
    ) as HTMLInputElement;
    expect(input).not.toBeNull();

    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      )?.set;
      setter?.call(input, "secret");
      input.dispatchEvent(new Event("input", { bubbles: true }));
    });

    const form = host.querySelector("form") as HTMLFormElement;
    await act(async () => {
      form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    });
    await flush();

    expect(host.querySelector('input[type="password"]')).toBeNull();
    expect(host.querySelector("[data-pdf-page]")).not.toBeNull();
  });

  it("destroys PDF document worker on unmount and avoids redundant scroll-mode canvas re-renders", async () => {
    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/book-1/file",
          title: "Scroll Stability",
          theme: "light",
          initialPage: 1,
        }),
      );
    });
    await flush();

    // Clear initial render counts once scroll mode pages (1..3) are mounted
    mocks.mockGetPage.mockClear();
    const nextBtn = host.querySelector(
      'button[aria-label="Next page"]',
    ) as HTMLButtonElement;
    await act(async () => {
      nextBtn.click();
    });
    await flush();

    // Changing currentPage to 2 mounts newly entering window page 4, not page 1 again
    const fetchedPages = mocks.mockGetPage.mock.calls.map((args) => args[0]);
    expect(fetchedPages).toContain(4);
    expect(fetchedPages).not.toContain(1);

    await act(async () => {
      root.unmount();
    });
    expect(mocks.mockDocDestroy).toHaveBeenCalledTimes(1);
    root = createRoot(host);
  });

  it("observes scroll container after load and computes Fit width / Fit page accurately in scroll and single-page modes", async () => {
    mockContainerDims = { width: 1970, height: 1050 };

    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/book-1/file",
          title: "Fit Scaling Test",
          theme: "light",
          initialPage: 1,
        }),
      );
    });
    await flush();

    const scrollViewport = host.querySelector(
      ".overflow-auto",
    ) as HTMLElement | null;
    expect(scrollViewport).not.toBeNull();
    expect(roObserved).toContain(scrollViewport);
    expect(scrollViewport?.className).not.toContain("items-center");

    // 1970 - 48 (fallback pad) - 2 = 1920px available width -> 1920 / 600 = 3.2 (320%)
    const page1 = host.querySelector('[data-pdf-page="1"]') as HTMLElement;
    expect(page1.style.width).toBe("1920px");
    expect(page1.style.height).toBe("2560px");

    // Simulate viewport resize to 950 x 850 (inner: 900 x 800)
    mockContainerDims = { width: 950, height: 850 };
    await act(async () => {
      for (const cb of roCallbacks) {
        cb([], {} as ResizeObserver);
      }
    });
    await flush();

    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.width,
    ).toBe("900px");
    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.height,
    ).toBe("1200px");

    // Click Fit page in scroll mode -> min(900/600, 800/800) = 1.0 -> 600 x 800
    const fitPageBtn = host.querySelector(
      'button[aria-label="Fit page"]',
    ) as HTMLButtonElement;
    await act(async () => {
      fitPageBtn.click();
    });
    await flush();

    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.width,
    ).toBe("600px");
    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.height,
    ).toBe("800px");

    // Switch to Single page mode: non-shrinking wrapper + Fit page preserved
    const singleModeBtn = host.querySelector(
      'button[aria-label="Single page"]',
    ) as HTMLButtonElement;
    await act(async () => {
      singleModeBtn.click();
    });
    await flush();

    const singlePageEl = host.querySelector(
      '[data-pdf-page="1"]',
    ) as HTMLElement;
    expect(singlePageEl.parentElement?.className).toContain("shrink-0");
    expect(singlePageEl.style.width).toBe("600px");
    expect(singlePageEl.style.height).toBe("800px");

    // Fit width in Single page mode -> 900 x 1200
    const fitWidthBtn = host.querySelector(
      'button[aria-label="Fit width"]',
    ) as HTMLButtonElement;
    await act(async () => {
      fitWidthBtn.click();
    });
    await flush();

    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.width,
    ).toBe("900px");
    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.height,
    ).toBe("1200px");

    // Rotate 90deg in Single page Fit width mode -> rotated 800 x 600 -> 900 / 800 = 1.125 -> 900 x 675
    const rotateBtn = host.querySelector(
      'button[aria-label="Rotate"]',
    ) as HTMLButtonElement;
    await act(async () => {
      rotateBtn.click();
    });
    await flush();

    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.width,
    ).toBe("900px");
    expect(
      (host.querySelector('[data-pdf-page="1"]') as HTMLElement).style.height,
    ).toBe("675px");
  });

  it("configures PDF.js TextLayer scaling vars, streamTextContent params, endOfContent, and selecting state", async () => {
    mocks.userUnit = 1.5;
    mocks.textLayerCtor = class {
      private container: HTMLElement;
      constructor(opts: {
        textContentSource: unknown;
        container: HTMLElement;
        viewport: unknown;
      }) {
        this.container = opts.container;
      }
      async render() {
        const span = document.createElement("span");
        span.textContent = "DO DUY KHANH";
        this.container.appendChild(span);
      }
      cancel() {}
    };

    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/book-1/file",
          title: "TextLayer Book",
          theme: "light",
          initialPage: 1,
        }),
      );
    });
    await flush();

    expect(mocks.mockStreamTextContent).toHaveBeenCalledWith({
      includeMarkedContent: false,
    });

    const pageEl = host.querySelector('[data-pdf-page="1"]') as HTMLElement;
    expect(pageEl.className).toContain("pdf-page-surface");
    expect(pageEl.className).toContain("shrink-0");
    expect(pageEl.querySelector(".pdf-canvas-wrapper canvas")).not.toBeNull();

    const textLayer = pageEl.querySelector(".textLayer") as HTMLElement;
    expect(textLayer.style.getPropertyValue("--scale-round-x")).toBe("1px");
    expect(textLayer.style.getPropertyValue("--scale-round-y")).toBe("1px");
    expect(textLayer.style.getPropertyValue("--user-unit")).toBe("1.5");
    expect(
      Number(textLayer.style.getPropertyValue("--total-scale-factor")),
    ).toBeCloseTo(
      Number(textLayer.style.getPropertyValue("--scale-factor")) * 1.5,
      4,
    );
    expect(textLayer.querySelector(".endOfContent")).not.toBeNull();

    await act(async () => {
      textLayer.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
    });
    expect(textLayer.classList.contains("selecting")).toBe(true);

    await act(async () => {
      window.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    });
    expect(textLayer.classList.contains("selecting")).toBe(false);
  });

  it("renders a single viewport-clamped selection toolbar and dismisses on mousedown outside or Escape", async () => {
    mocks.textLayerCtor = class {
      private container: HTMLElement;
      constructor(opts: {
        textContentSource: unknown;
        container: HTMLElement;
        viewport: unknown;
      }) {
        this.container = opts.container;
      }
      async render() {
        const span = document.createElement("span");
        span.textContent = "DO DUY KHANH Software Engineer";
        this.container.appendChild(span);
      }
      cancel() {}
    };

    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/book-1/file",
          title: "Selection Toolbar Test",
          theme: "light",
          initialPage: 1,
          allowHighlights: true,
        }),
      );
    });
    await flush();

    const span = host.querySelector(
      '[data-pdf-page="1"] .textLayer span',
    ) as HTMLElement;
    expect(span).not.toBeNull();

    const mockRect = {
      top: 140,
      bottom: 165,
      left: 80,
      right: 320,
      width: 240,
      height: 25,
      x: 80,
      y: 140,
      toJSON: () => ({}),
    } as DOMRect;
    const range = document.createRange();
    range.selectNodeContents(span);
    range.getClientRects = () => [mockRect] as unknown as DOMRectList;
    range.getBoundingClientRect = () => mockRect;

    const removeAllRangesSpy = vi.fn();
    const getSelectionSpy = vi.spyOn(window, "getSelection").mockReturnValue({
      isCollapsed: false,
      toString: () => "DO DUY KHANH",
      anchorNode: span.firstChild,
      rangeCount: 1,
      getRangeAt: () => range,
      removeAllRanges: removeAllRangesSpy,
    } as unknown as Selection);

    const scrollViewport = host.querySelector(".overflow-auto") as HTMLElement;
    await act(async () => {
      scrollViewport.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    });
    await flush();

    const toolbars = host.querySelectorAll(".reader-selection-toolbar");
    expect(toolbars).toHaveLength(1);
    const toolbar = toolbars[0] as HTMLElement;
    expect(Number.parseFloat(toolbar.style.top)).toBeGreaterThanOrEqual(64);
    expect(Number.parseFloat(toolbar.style.left)).toBeGreaterThanOrEqual(8);

    // Mousedown outside dismisses toolbar
    await act(async () => {
      scrollViewport.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
    });
    expect(host.querySelectorAll(".reader-selection-toolbar")).toHaveLength(0);

    // Trigger again and dismiss with Escape
    await act(async () => {
      scrollViewport.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    });
    expect(host.querySelectorAll(".reader-selection-toolbar")).toHaveLength(1);

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(host.querySelectorAll(".reader-selection-toolbar")).toHaveLength(0);
    expect(removeAllRangesSpy).toHaveBeenCalled();

    getSelectionSpy.mockRestore();
  });

  it("renders Read Selection and Read From Here TTS actions on PDF toolbar when ttsSupported is true", async () => {
    mocks.textLayerCtor = class {
      private container: HTMLElement;
      constructor(opts: {
        textContentSource: unknown;
        container: HTMLElement;
        viewport: unknown;
      }) {
        this.container = opts.container;
      }
      async render() {
        const span = document.createElement("span");
        span.textContent = "PDF Speech Target";
        this.container.appendChild(span);
      }
      cancel() {}
    };

    const onReadSelection = vi.fn();
    const onReadFromHere = vi.fn();
    await act(async () => {
      root.render(
        React.createElement(PdfReader, {
          url: "/api/reader/book-1/file",
          title: "PDF TTS Toolbar",
          theme: "light",
          initialPage: 1,
          ttsSupported: true,
          onReadSelection,
          onReadFromHere,
        }),
      );
    });
    await flush();

    const span = host.querySelector(
      '[data-pdf-page="1"] .textLayer span',
    ) as HTMLElement;
    const mockRect = {
      top: 140,
      bottom: 165,
      left: 80,
      right: 320,
      width: 240,
      height: 25,
      x: 80,
      y: 140,
      toJSON: () => ({}),
    } as DOMRect;
    const range = document.createRange();
    range.selectNodeContents(span);
    range.getClientRects = () => [mockRect] as unknown as DOMRectList;
    range.getBoundingClientRect = () => mockRect;
    const getSelectionSpy = vi.spyOn(window, "getSelection").mockReturnValue({
      isCollapsed: false,
      toString: () => "PDF Speech Target",
      anchorNode: span.firstChild,
      rangeCount: 1,
      getRangeAt: () => range,
      removeAllRanges: vi.fn(),
    } as unknown as Selection);

    const scrollViewport = host.querySelector(".overflow-auto") as HTMLElement;
    await act(async () => {
      scrollViewport.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    });

    const readSelBtn = host.querySelector(
      'button[aria-label="Read Selection"]',
    ) as HTMLButtonElement;
    expect(readSelBtn).not.toBeNull();
    await act(async () => {
      readSelBtn.click();
    });
    expect(onReadSelection).toHaveBeenCalledTimes(1);
    expect(onReadSelection.mock.calls[0][0]).toBe("PDF Speech Target");
    expect(onReadSelection.mock.calls[0][1]).toBeInstanceOf(Range);

    await act(async () => {
      scrollViewport.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    });
    const readFromHereBtn = host.querySelector(
      'button[aria-label="Read From Here"]',
    ) as HTMLButtonElement;
    expect(readFromHereBtn).not.toBeNull();
    await act(async () => {
      readFromHereBtn.click();
    });
    expect(onReadFromHere).toHaveBeenCalledTimes(1);
    expect(onReadFromHere.mock.calls[0][0]).toBe("PDF Speech Target");
    expect(onReadFromHere.mock.calls[0][1]).toBeInstanceOf(Range);

    getSelectionSpy.mockRestore();
  });
});
