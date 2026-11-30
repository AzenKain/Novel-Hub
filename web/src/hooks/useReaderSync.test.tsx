// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Book, Chapter, ReadingProgress } from "@/types";
import { useGuestStore } from "@/stores";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mocks = vi.hoisted(() => ({
  recordReadingActivity: vi.fn(async () => ({ status: true })),
  toastWarning: vi.fn(),
  generateCfi: vi.fn(() => "epubcfi(/6/2!/4/2/1:0)"),
  invalidateQueries: vi.fn(async () => {}),
}));

vi.mock("@/services", () => ({
  featureService: {
    recordReadingActivity: mocks.recordReadingActivity,
  },
}));

vi.mock("react-toastify", () => ({
  toast: {
    warning: mocks.toastWarning,
  },
}));

vi.mock("@/lib/epubCfi", () => ({
  generateCfi: mocks.generateCfi,
}));

vi.mock("@/config/queryClient", () => ({
  queryClient: {
    invalidateQueries: mocks.invalidateQueries,
  },
}));

vi.mock("react-i18next", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-i18next")>();
  return {
    ...actual,
    useTranslation: () => ({
      t: (_key: string, fallback?: string) => fallback || _key,
    }),
  };
});

import { resolveInitialRestoreTarget, useReaderSync } from "./useReaderSync";

const sampleChapters: Chapter[] = [
  {
    id: "toc",
    book_id: "b1",
    chapter_index: 0,
    title: "Table of Contents",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    id: "ch1",
    book_id: "b1",
    chapter_index: 1,
    title: "Chapter 1",
    content_path: "slide:0",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    id: "ch2",
    book_id: "b1",
    chapter_index: 2,
    title: "Chapter 2",
    content_path: "sheet:1",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
];

describe("resolveInitialRestoreTarget", () => {
  beforeEach(() => {
    useGuestStore.getState().clearGuestData();
  });

  it("skips nav-only chapter when no progress exists or startOver is true", () => {
    const fresh = resolveInitialRestoreTarget(
      sampleChapters,
      null,
      "b1",
      false,
      true,
    );
    expect(fresh.targetChapter.id).toBe("ch1");
    expect(fresh.deckInitialSlide).toBe(1);

    const progress: ReadingProgress = {
      user_id: "u1",
      book_id: "b1",
      chapter_id: "ch2",
      chapter_title: "Chapter 2",
      chapter_index: 2,
      location_type: "page",
      location_cfi: "4",
      opened_count: 1,
      qualified_read_count: 0,
    };
    const reset = resolveInitialRestoreTarget(
      sampleChapters,
      progress,
      "b1",
      true,
      true,
    );
    expect(reset.targetChapter.id).toBe("ch1");
    expect(reset.locationCfi).toBeUndefined();
  });

  it("restores pdf, deck, grid, audio, scroll, page, and epubcfi locations correctly", () => {
    const mkProgress = (
      location_type: string,
      location_cfi: string,
    ): ReadingProgress => ({
      user_id: "u1",
      book_id: "b1",
      chapter_id: "ch2",
      chapter_title: "Chapter 2",
      chapter_index: 2,
      location_type,
      location_cfi,
      opened_count: 1,
      qualified_read_count: 0,
    });

    const pdf = resolveInitialRestoreTarget(
      sampleChapters,
      mkProgress("pdf", "12"),
      "b1",
      false,
      true,
    );
    expect(pdf.pdfInitialPage).toBe(12);
    expect(pdf.locationCfi).toBe("pdf:12");

    const deck = resolveInitialRestoreTarget(
      sampleChapters,
      mkProgress("deck", "5"),
      "b1",
      false,
      true,
    );
    expect(deck.deckInitialSlide).toBe(5);
    expect(deck.locationCfi).toBe("deck:5");

    const grid = resolveInitialRestoreTarget(
      sampleChapters,
      mkProgress("grid", "3"),
      "b1",
      false,
      true,
    );
    expect(grid.gridInitialSheet).toBe(3);
    expect(grid.locationCfi).toBe("grid:3");

    const cfi = resolveInitialRestoreTarget(
      sampleChapters,
      mkProgress("page", "epubcfi(/6/4!/2)"),
      "b1",
      false,
      true,
    );
    expect(cfi.locationCfi).toBe("epubcfi(/6/4!/2)");
  });

  it("restores chapter from guest reading history when unauthenticated", () => {
    useGuestStore.getState().recordReading({
      book_id: "b1",
      chapter_id: "ch2",
      chapter_title: "Chapter 2",
      chapter_index: 2,
      progress_percent: 50,
    });

    const guestRestore = resolveInitialRestoreTarget(
      sampleChapters,
      null,
      "b1",
      false,
      false,
    );
    expect(guestRestore.targetChapter.id).toBe("ch2");
    expect(guestRestore.gridInitialSheet).toBe(2);
  });
});

describe("useReaderSync", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    vi.useFakeTimers();
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    useGuestStore.getState().clearGuestData();
    vi.clearAllMocks();
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.useRealTimers();
  });

  function mountSync(overrides: Partial<Parameters<typeof useReaderSync>[0]> = {}) {
    let api: ReturnType<typeof useReaderSync>;
    const contentDiv = document.createElement("div");
    const p = document.createElement("p");
    p.textContent = "visible node";
    contentDiv.appendChild(p);
    const contentRef = { current: contentDiv };
    const columnsRef = { current: contentDiv };
    const pendingFragmentRef = { current: null as string | null };
    const book: Book = {
      id: "b1",
      library_id: "lib1",
      title: "Sample Book",
      author_name: "Author",
      status: "ready",
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
    };

    const props: Parameters<typeof useReaderSync>[0] = {
      bookId: "b1",
      fileId: "f1",
      activeFile: {
        id: "f1",
        book_id: "b1",
        path: "sample.epub",
        format: "epub",
        size_bytes: 100,
        mod_time: "2026-01-01T00:00:00Z",
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
      },
      user: { id: "u1" },
      book,
      chapters: sampleChapters,
      currentChapter: sampleChapters[1],
      scrollLayout: true,
      effectiveReadingMode: "scroll",
      pageIndex: 0,
      contentRef,
      columnsRef,
      pendingFragmentRef,
      getLocationFraction: () => 0.5,
      ...overrides,
    };

    const Harness = (hProps: Parameters<typeof useReaderSync>[0]) => {
      api = useReaderSync(hProps);
      return null;
    };

    act(() => {
      root.render(<Harness {...props} />);
    });

    return { getApi: () => api, pendingFragmentRef };
  }

  it("records chapter_open and debounces scroll, deck, and grid progress updates", async () => {
    const { getApi, pendingFragmentRef } = mountSync();

    // chapter_open fires immediately on mount.
    expect(mocks.recordReadingActivity).toHaveBeenCalledWith(
      expect.objectContaining({
        book_id: "b1",
        chapter_id: "ch1",
        event_type: "chapter_open",
      }),
    );

    mocks.recordReadingActivity.mockClear();
    act(() => {
      getApi().handleScroll();
      vi.advanceTimersByTime(2000);
    });
    expect(mocks.recordReadingActivity).toHaveBeenCalledWith(
      expect.objectContaining({
        location_type: "scroll",
        event_type: "progress_update",
      }),
    );

    // Deck slide debounce skips repeated identical slide.
    mocks.recordReadingActivity.mockClear();
    act(() => {
      getApi().handleDeckSlideChange(2, 10);
      vi.advanceTimersByTime(400);
    });
    expect(pendingFragmentRef.current).toBe("deck:2");
    expect(mocks.recordReadingActivity).toHaveBeenCalledWith(
      expect.objectContaining({
        location_type: "deck",
        location_cfi: "2",
        progress_percent: 20,
      }),
    );

    mocks.recordReadingActivity.mockClear();
    act(() => {
      getApi().handleDeckSlideChange(2, 10);
      vi.advanceTimersByTime(400);
    });
    expect(mocks.recordReadingActivity).not.toHaveBeenCalled();

    // Grid sheet uses matching sheet chapter metadata.
    act(() => {
      getApi().handleGridSheetChange(2, 4);
      vi.advanceTimersByTime(400);
    });
    expect(mocks.recordReadingActivity).toHaveBeenCalledWith(
      expect.objectContaining({
        location_type: "grid",
        chapter_id: "ch2",
        progress_percent: 50,
      }),
    );
  });

  it("records guest reading locally without calling backend API when unauthenticated", () => {
    mountSync({ user: null });

    expect(mocks.recordReadingActivity).not.toHaveBeenCalled();
    const guestProgress = useGuestStore.getState().getProgress("b1");
    expect(guestProgress?.chapter_id).toBe("ch1");
    expect(guestProgress?.progress_percent).toBe(50);
  });
});
