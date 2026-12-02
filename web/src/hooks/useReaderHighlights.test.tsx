// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Chapter, Highlight } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

globalThis.ResizeObserver = class ResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver;

const mocks = vi.hoisted(() => ({
  highlights: [] as Highlight[],
  addHighlight: vi.fn(),
  updateHighlight: vi.fn(),
  removeHighlight: vi.fn(),
  applyUserHighlights: vi.fn(),
  scrollToTextOffset: vi.fn(),
  parsePdfHighlightPage: vi.fn(),
}));

vi.mock("./useHighlights", () => ({
  useHighlights: () => ({
    highlights: mocks.highlights,
    addHighlight: mocks.addHighlight,
    updateHighlight: mocks.updateHighlight,
    removeHighlight: mocks.removeHighlight,
  }),
}));

vi.mock("@/lib/readerHighlight", () => ({
  applyUserHighlights: mocks.applyUserHighlights,
  scrollToTextOffset: mocks.scrollToTextOffset,
}));

vi.mock("@/lib/pdfTheme", () => ({
  parsePdfHighlightPage: mocks.parsePdfHighlightPage,
}));

import { useReaderHighlights } from "./useReaderHighlights";

const sampleChapters: Chapter[] = [
  {
    id: "ch1",
    book_id: "b1",
    chapter_index: 0,
    title: "Ch 1",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    id: "ch2",
    book_id: "b1",
    chapter_index: 1,
    title: "Ch 2",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
];

describe("useReaderHighlights", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    vi.useFakeTimers();
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    mocks.highlights = [
      {
        id: "h1",
        user_id: "u1",
        book_id: "b1",
        chapter_id: "ch1",
        text_content: "first",
        start_index: 10,
        end_index: 15,
        color: "yellow",
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
      },
      {
        id: "h2",
        user_id: "u1",
        book_id: "b1",
        chapter_id: "ch2",
        text_content: "second",
        start_index: 42,
        end_index: 48,
        color: "green",
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
      },
    ];
    vi.clearAllMocks();
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.useRealTimers();
  });

  function mountHighlights(
    overrides: Partial<Parameters<typeof useReaderHighlights>[0]> = {},
  ) {
    let api: ReturnType<typeof useReaderHighlights>;
    const columnsRef = { current: document.createElement("div") };
    const contentRef = { current: document.createElement("div") };
    const pendingTextOffsetRef = { current: null as number | null };
    const setPdfJumpPage = vi.fn();
    const loadChapter = vi.fn();
    const onCloseSidebarAndRestoreFocus = vi.fn();

    const baseProps: Parameters<typeof useReaderHighlights>[0] = {
      bookId: "b1",
      currentChapter: sampleChapters[0],
      chapters: sampleChapters,
      currentChapterExists: true,
      allowHighlights: true,
      columnsRef,
      contentRef,
      pendingTextOffsetRef,
      isPdf: false,
      setPdfJumpPage,
      loadChapter,
      onCloseSidebarAndRestoreFocus,
      htmlContent: "<p>hello</p>",
      theme: "light",
      effectiveReadingMode: "scroll",
      pageWidth: 0,
      fontSize: 18,
      lineHeight: 1.8,
      fontFamily: "'Lora', serif",
      proseClass: "prose",
      readerBg: "bg-base-100",
      readingDirection: "ltr",
      pageFit: "height",
      maxWidth: 920,
      sidebarOpen: false,
      settingsOpen: false,
      pageIndex: 0,
      selectionRange: null,
      isPlaying: false,
      isPaused: false,
      scrollLayout: true,
      autoScrollActive: false,
      ...overrides,
    };

    const Harness = (props: Parameters<typeof useReaderHighlights>[0]) => {
      api = useReaderHighlights(props);
      return null;
    };

    act(() => {
      root.render(<Harness {...baseProps} />);
    });

    return {
      getApi: () => api,
      pendingTextOffsetRef,
      setPdfJumpPage,
      loadChapter,
      onCloseSidebarAndRestoreFocus,
      columnsRef,
    };
  }

  it("filters applied DOM highlights strictly to the active chapter", () => {
    const { columnsRef } = mountHighlights();
    act(() => {
      vi.advanceTimersByTime(60);
    });

    expect(mocks.applyUserHighlights).toHaveBeenCalled();
    const lastCall =
      mocks.applyUserHighlights.mock.calls[
        mocks.applyUserHighlights.mock.calls.length - 1
      ];
    expect(lastCall[0]).toBe(columnsRef.current);
    expect(lastCall[1].map((h: Highlight) => h.id)).toEqual(["h1"]);
  });

  it("routes highlight selection across PDF pages, remote chapters, and same-chapter offsets", () => {
    const {
      getApi,
      pendingTextOffsetRef,
      loadChapter,
      onCloseSidebarAndRestoreFocus,
      columnsRef,
    } = mountHighlights({ isPdf: false });

    // Same chapter highlight scrolls directly.
    act(() => {
      getApi().handleSelectHighlight(mocks.highlights[0]);
    });
    expect(mocks.scrollToTextOffset).toHaveBeenCalledWith(columnsRef.current, 10);
    expect(onCloseSidebarAndRestoreFocus).toHaveBeenCalledTimes(1);

    // Other chapter queues offset and switches chapter.
    act(() => {
      getApi().handleSelectHighlight(mocks.highlights[1]);
    });
    expect(pendingTextOffsetRef.current).toBe(42);
    expect(loadChapter).toHaveBeenCalledWith(sampleChapters[1]);

    // PDF jumps directly to parsed page without running DOM text-node highlight walks.
    mocks.applyUserHighlights.mockClear();
    mocks.parsePdfHighlightPage.mockReturnValueOnce(7);
    const pdfHarness = mountHighlights({
      isPdf: true,
      selectionRange: document.createRange(),
    });
    act(() => {
      vi.advanceTimersByTime(700);
    });
    expect(mocks.applyUserHighlights).not.toHaveBeenCalled();

    act(() => {
      pdfHarness.getApi().handleSelectHighlight(mocks.highlights[0]);
    });
    expect(pdfHarness.setPdfJumpPage).toHaveBeenCalledWith(7);
    expect(pdfHarness.onCloseSidebarAndRestoreFocus).toHaveBeenCalled();

    // Non-PDF custom stages (PPTX/XLSX/Audio) also skip DOM text-node highlight walks.
    mocks.applyUserHighlights.mockClear();
    mountHighlights({
      isPdf: false,
      isCustomStage: true,
      selectionRange: document.createRange(),
    });
    act(() => {
      vi.advanceTimersByTime(700);
    });
    expect(mocks.applyUserHighlights).not.toHaveBeenCalled();
  });
});
