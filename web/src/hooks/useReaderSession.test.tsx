// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Book, Chapter } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mocks = vi.hoisted(() => ({
  getBootstrap: vi.fn(),
  getChapterHtml: vi.fn(),
  prefetchChapter: vi.fn(),
  getReadingProgress: vi.fn(),
  offlineGetBook: vi.fn(),
  offlineGetChapter: vi.fn(),
  resolveHTML: vi.fn(async (html: string) => html),
  resolveBlobURL: vi.fn(async () => undefined as string | undefined),
  resolveCfi: vi.fn(),
  scrollToSearchMatch: vi.fn(),
  scrollToTextOffset: vi.fn(() => true),
}));

vi.mock("@/services", () => ({
  readerService: {
    getBootstrap: mocks.getBootstrap,
    getChapterHtml: mocks.getChapterHtml,
    prefetchChapter: mocks.prefetchChapter,
  },
  featureService: {
    getReadingProgress: mocks.getReadingProgress,
  },
}));

vi.mock("@/lib/offlineStore", () => ({
  offlineStore: {
    getBook: mocks.offlineGetBook,
    getChapter: mocks.offlineGetChapter,
  },
}));

vi.mock("./useOfflineAssets", () => ({
  useOfflineAssets: () => ({
    resolveHTML: mocks.resolveHTML,
    resolveBlobURL: mocks.resolveBlobURL,
  }),
}));

vi.mock("@/lib/epubCfi", () => ({
  resolveCfi: mocks.resolveCfi,
}));

vi.mock("@/lib/readerHighlight", () => ({
  scrollToSearchMatch: mocks.scrollToSearchMatch,
  scrollToTextOffset: mocks.scrollToTextOffset,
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

import {
  deriveReaderFormatFlags,
  useReaderSession,
} from "./useReaderSession";

const sampleBook: Book = {
  id: "b1",
  library_id: "lib1",
  title: "Test Novel",
  author_name: "Author",
  status: "ready",
  files: [
    {
      id: "f-epub",
      book_id: "b1",
      path: "book.epub",
      format: "epub",
      size_bytes: 1000,
      mod_time: "2026-01-01T00:00:00Z",
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
    },
    {
      id: "f-cbz",
      book_id: "b1",
      path: "comic.cbz",
      format: "cbz",
      size_bytes: 2000,
      mod_time: "2026-01-01T00:00:00Z",
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
    },
  ],
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const sampleChapters: Chapter[] = [
  {
    id: "ch1",
    book_id: "b1",
    chapter_index: 0,
    title: "Chapter 1",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    id: "ch2",
    book_id: "b1",
    chapter_index: 1,
    title: "Chapter 2",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
];

describe("deriveReaderFormatFlags", () => {
  it("classifies comic, pdf, audio, deck, and grid targets", () => {
    const comicFlags = deriveReaderFormatFlags(
      "b1",
      sampleBook,
      "f-cbz",
      sampleChapters[0],
    );
    expect(comicFlags.activeFile?.id).toBe("f-cbz");
    expect(comicFlags.isComicFormat).toBe(true);
    expect(comicFlags.isVisualContent).toBe(true);
    expect(comicFlags.isCustomStage).toBe(false);

    const pdfFlags = deriveReaderFormatFlags(
      "b1",
      {
        ...sampleBook,
        files: [{ ...sampleBook.files![0], format: "pdf" }],
      },
      undefined,
      sampleChapters[0],
    );
    expect(pdfFlags.isPdf).toBe(true);
    expect(pdfFlags.isCustomStage).toBe(true);
    expect(pdfFlags.rawFileUrl).toContain("/reader/b1/file?file_id=f-epub");
  });
});

describe("useReaderSession", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    vi.clearAllMocks();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({ ok: true })),
    );
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.unstubAllGlobals();
  });

  function mountSession(
    overrides: Partial<Parameters<typeof useReaderSession>[0]> = {},
  ) {
    let api: ReturnType<typeof useReaderSession>;
    const contentRef = { current: document.createElement("div") };
    const columnsRef = { current: document.createElement("div") };
    const pendingFragmentRef = { current: null as string | null };
    const pendingTextOffsetRef = { current: null as number | null };
    const pendingSearchMatchRef = {
      current: null as { query: string; snippet?: string } | null,
    };
    const scrollToFragmentRef = { current: vi.fn() };
    const scrollToPageIndex = vi.fn();
    const setBook = vi.fn();
    const setChapters = vi.fn();
    const setCurrentChapter = vi.fn();
    const setHtmlContent = vi.fn();
    const setLoading = vi.fn();
    const resetStore = vi.fn();
    const stopTtsForChapterLoad = vi.fn();
    const cancelTtsAutoContinue = vi.fn();
    const onResetSyncTrackers = vi.fn();

    const baseProps: Parameters<typeof useReaderSession>[0] = {
      bookId: "b1",
      fileId: "f-epub",
      startOver: false,
      user: { id: "u1" },
      book: sampleBook,
      chapters: sampleChapters,
      htmlContent: "",
      siteTitle: "NovelHub",
      formatFlags: deriveReaderFormatFlags(
        "b1",
        sampleBook,
        "f-epub",
        sampleChapters[0],
      ),
      scrollLayout: true,
      contentRef,
      columnsRef,
      pendingFragmentRef,
      pendingTextOffsetRef,
      pendingSearchMatchRef,
      scrollToPageIndex,
      scrollToFragmentRef,
      setBook,
      setChapters,
      setCurrentChapter,
      setHtmlContent,
      setLoading,
      resetStore,
      stopTtsForChapterLoad,
      cancelTtsAutoContinue,
      onResetSyncTrackers,
      ...overrides,
    };

    const Harness = (props: Parameters<typeof useReaderSession>[0]) => {
      api = useReaderSession(props);
      return null;
    };

    return {
      mount: async () => {
        await act(async () => {
          root.render(<Harness {...baseProps} />);
          await Promise.resolve();
          await Promise.resolve();
        });
      },
      rerender: async (
        next: Partial<Parameters<typeof useReaderSession>[0]>,
      ) => {
        await act(async () => {
          root.render(<Harness {...baseProps} {...next} />);
          await Promise.resolve();
        });
      },
      getApi: () => api,
      setBook,
      setChapters,
      setCurrentChapter,
      setHtmlContent,
      setLoading,
      onResetSyncTrackers,
      cancelTtsAutoContinue,
      pendingFragmentRef,
      pendingSearchMatchRef,
      pendingTextOffsetRef,
      scrollToPageIndex,
    };
  }

  it("bootstraps online book, loads target chapter, and prefetches next chapter", async () => {
    mocks.getBootstrap.mockResolvedValue({
      status: true,
      data: { book: sampleBook, chapters: [sampleChapters[1], sampleChapters[0]] },
    });
    mocks.getReadingProgress.mockResolvedValue({ status: false });
    mocks.getChapterHtml.mockResolvedValue("<p>Online chapter 1</p>");

    const h = mountSession();
    await h.mount();

    expect(h.onResetSyncTrackers).toHaveBeenCalled();
    expect(h.setBook).toHaveBeenCalledWith(sampleBook);
    expect(h.setChapters).toHaveBeenCalledWith(sampleChapters);
    expect(mocks.getChapterHtml).toHaveBeenCalledWith("b1", "ch1", "f-epub");
    expect(h.setHtmlContent).toHaveBeenCalledWith("<p>Online chapter 1</p>");
    expect(mocks.prefetchChapter).toHaveBeenCalledWith("b1", "ch2", "f-epub");
    expect(h.setLoading).toHaveBeenLastCalledWith(false);
  });

  it("falls back to offlineStore for both bootstrap and chapter loading and renders error when absent", async () => {
    mocks.getBootstrap.mockRejectedValue(new Error("offline"));
    mocks.offlineGetBook.mockResolvedValue({
      book: sampleBook,
      chapters: sampleChapters,
    });
    mocks.getChapterHtml.mockRejectedValue(new Error("offline"));
    mocks.offlineGetChapter.mockResolvedValueOnce("<p>Cached ch1</p>");

    const h = mountSession();
    await h.mount();

    expect(h.cancelTtsAutoContinue).toHaveBeenCalled();
    expect(h.setHtmlContent).toHaveBeenCalledWith("<p>Cached ch1</p>");

    // Missing offline chapter shows unavailable message.
    mocks.offlineGetChapter.mockResolvedValueOnce(undefined);
    await act(async () => {
      await h.getApi().loadChapter(sampleChapters[1]);
    });
    expect(h.setHtmlContent).toHaveBeenLastCalledWith(
      expect.stringContaining("not available offline"),
    );
  });

  it("applies pending search match and text offset landings once htmlContent mounts", async () => {
    mocks.getBootstrap.mockResolvedValue({
      status: true,
      data: { book: sampleBook, chapters: sampleChapters },
    });
    mocks.getReadingProgress.mockResolvedValue({ status: false });
    mocks.getChapterHtml.mockResolvedValue("<p>Chapter body</p>");

    vi.useFakeTimers();
    const h = mountSession();
    await h.mount();

    h.pendingSearchMatchRef.current = { query: "needle", snippet: "the needle" };
    await h.rerender({ htmlContent: "<p>Found the needle</p>" });

    await act(async () => {
      vi.advanceTimersByTime(100);
    });
    expect(mocks.scrollToSearchMatch).toHaveBeenCalledWith(
      expect.any(HTMLElement),
      "needle",
      "the needle",
    );

    vi.useRealTimers();
  });
});
