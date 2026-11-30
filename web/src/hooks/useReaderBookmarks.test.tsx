// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Chapter } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mocks = vi.hoisted(() => ({
  toastSuccess: vi.fn(),
}));

vi.mock("react-toastify", () => ({
  toast: {
    success: mocks.toastSuccess,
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

import { useReaderBookmarks } from "./useReaderBookmarks";

const chapters: Chapter[] = [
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

describe("useReaderBookmarks", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    vi.useFakeTimers();
    localStorage.clear();
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    Object.defineProperty(window, "innerWidth", {
      configurable: true,
      value: 1280,
    });
    vi.clearAllMocks();
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.useRealTimers();
  });

  function mountBookmarks(
    overrides: Partial<Parameters<typeof useReaderBookmarks>[0]> = {},
  ) {
    let api: ReturnType<typeof useReaderBookmarks>;
    const contentRef = { current: document.createElement("div") };
    const columnsRef = { current: document.createElement("div") };
    const loadChapter = vi.fn();
    const setComicPage = vi.fn();
    const onCloseSidebarAndRestoreFocus = vi.fn();

    const baseProps: Parameters<typeof useReaderBookmarks>[0] = {
      bookId: "b1",
      htmlContent: '<p><img src="https://example.com/a.jpg" /></p>',
      currentChapter: chapters[0],
      chapters,
      loadChapter,
      isComicFormat: false,
      isVisualContent: false,
      isPresentation: false,
      isSpreadsheet: false,
      comicPage: 0,
      setComicPage,
      contentRef,
      columnsRef,
      onCloseSidebarAndRestoreFocus,
      ...overrides,
    };

    const Harness = (props: Parameters<typeof useReaderBookmarks>[0]) => {
      api = useReaderBookmarks(props);
      return null;
    };

    act(() => {
      root.render(<Harness {...baseProps} />);
    });

    return {
      getApi: () => api,
      columnsRef,
      loadChapter,
      setComicPage,
      onCloseSidebarAndRestoreFocus,
    };
  }

  it("saves, persists, deletes, and selects comic image bookmarks", () => {
    const {
      getApi,
      loadChapter,
      setComicPage,
      onCloseSidebarAndRestoreFocus,
    } = mountBookmarks({
      isComicFormat: true,
      isVisualContent: true,
      htmlContent:
        '<div><img src="/page0.jpg" /><img src="/page1.jpg" /></div>',
      comicPage: 1,
    });

    // Derives active comic image target from comicPage.
    expect(getApi().effectiveActiveImageTarget).toMatchObject({
      image_url: "/page1.jpg",
      chapter_id: "ch1",
      page_index: 1,
    });

    // Save + persist to localStorage.
    act(() => {
      getApi().handleSaveImageBookmark({
        image_url: "/page1.jpg",
        chapter_id: "ch2",
        chapter_title: "Chapter 2",
        page_index: 3,
      });
    });
    expect(getApi().imageBookmarks).toHaveLength(1);
    expect(mocks.toastSuccess).toHaveBeenCalled();
    expect(JSON.parse(localStorage.getItem("img-bm-b1") || "[]")).toHaveLength(1);

    // Select visual bookmark switches chapter and updates comic page.
    const saved = getApi().imageBookmarks[0];
    act(() => {
      getApi().handleSelectImageBookmark(saved);
    });
    expect(loadChapter).toHaveBeenCalledWith(chapters[1]);
    expect(setComicPage).toHaveBeenCalledWith(3);
    expect(onCloseSidebarAndRestoreFocus).toHaveBeenCalled();

    // Delete bookmark updates state and storage.
    act(() => {
      getApi().handleDeleteImageBookmark(saved.id);
    });
    expect(getApi().imageBookmarks).toHaveLength(0);
    expect(JSON.parse(localStorage.getItem("img-bm-b1") || "[]")).toHaveLength(0);
  });

  it("scrolls matching image into view when selecting a reflowable HTML image bookmark", () => {
    const { getApi, columnsRef, onCloseSidebarAndRestoreFocus } =
      mountBookmarks();
    const img = document.createElement("img");
    img.src = "https://example.com/a.jpg";
    img.scrollIntoView = vi.fn();
    columnsRef.current?.appendChild(img);

    act(() => {
      getApi().handleSelectImageBookmark({
        id: "bm2",
        image_url: "https://example.com/a.jpg",
        created_at: "2026-01-01T00:00:00Z",
      });
      vi.advanceTimersByTime(250);
    });

    expect(img.scrollIntoView).toHaveBeenCalledWith({
      block: "center",
      behavior: "smooth",
    });
    expect(onCloseSidebarAndRestoreFocus).toHaveBeenCalled();
  });

  it("captures center image clicks and manages audio bookmark seek/delete refs", () => {
    const { getApi } = mountBookmarks();
    const imgEl = document.createElement("img");
    imgEl.src = "https://example.com/inline.png";

    act(() => {
      getApi().handleContentClickCapture({
        target: imgEl,
        clientX: 640,
        clientY: 320,
      } as unknown as React.MouseEvent);
    });
    expect(getApi().effectiveActiveImageTarget).toMatchObject({
      image_url: "https://example.com/inline.png",
      x: 640,
      y: 320,
    });

    // Clicking non-image clears activeImageTarget.
    const pEl = document.createElement("p");
    act(() => {
      getApi().handleContentClickCapture({
        target: pEl,
        clientX: 640,
        clientY: 320,
      } as unknown as React.MouseEvent);
    });
    expect(getApi().effectiveActiveImageTarget).toBeNull();

    // Audio bookmark seek resets after 100ms and delete delegates to registered callback.
    const delSpy = vi.fn();
    getApi().audioDeleteBookmarkRef.current = delSpy;
    act(() => {
      getApi().handleSelectAudioBookmark(42.5);
    });
    expect(getApi().audioSeekTime).toBe(42.5);
    act(() => {
      vi.advanceTimersByTime(100);
    });
    expect(getApi().audioSeekTime).toBeNull();

    act(() => {
      getApi().handleDeleteAudioBookmark("abm-1");
    });
    expect(delSpy).toHaveBeenCalledWith("abm-1");
  });
});
