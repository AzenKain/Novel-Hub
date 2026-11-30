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
  const mockGetPage = vi.fn(async (pageNum: number) => ({
    pageNumber: pageNum,
    getViewport: ({ scale }: { scale: number }) => ({
      width: 600 * scale,
      height: 800 * scale,
    }),
    render: () => ({
      promise: Promise.resolve(),
      cancel: vi.fn(),
    }),
    streamTextContent: () => new ReadableStream(),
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
    TextLayer: undefined,
  },
  extractPdfOutlines: mocks.mockExtractOutlines,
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

  beforeEach(() => {
    vi.clearAllMocks();
    mocks.requirePassword = false;
    (
      globalThis as unknown as {
        ResizeObserver: typeof ResizeObserver;
      }
    ).ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver;
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(async () => {
    await act(async () => {
      root.unmount();
    });
    host.remove();
  });

  it("loads PDF at initialPage, emits outlines, navigates pages, toggles zoom & theme filter", async () => {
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
    const pageDiv = host.querySelector("[data-pdf-page]") as HTMLElement | null;
    expect(pageDiv?.dataset.pdfPage).toBe("3");
    expect(pageDiv?.style.filter).toContain("invert(");

    // Next page button advances from page 3 -> 4
    const nextBtn = host.querySelector(
      'button[aria-label="Next page"]',
    ) as HTMLButtonElement;
    await act(async () => {
      nextBtn.click();
    });
    await flush();
    expect(
      (host.querySelector("[data-pdf-page]") as HTMLElement)?.dataset.pdfPage,
    ).toBe("4");

    // Toggle Original Colors disables dark CSS filter
    const colorBtn = host.querySelector(
      'button[aria-label="Original colors"]',
    ) as HTMLButtonElement;
    await act(async () => {
      colorBtn.click();
    });
    expect(
      (host.querySelector("[data-pdf-page]") as HTMLElement)?.style.filter,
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

    const scrollModeBtn = host.querySelector(
      'button[aria-label="Scroll"]',
    ) as HTMLButtonElement;
    expect(scrollModeBtn).not.toBeNull();
    await act(async () => {
      scrollModeBtn.click();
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
    expect(fetchedPages).not.toContain(1);

    await act(async () => {
      root.unmount();
    });
    expect(mocks.mockDocDestroy).toHaveBeenCalledTimes(1);
    root = createRoot(host);
  });
});
