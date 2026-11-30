// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MIN_DOUBLE_PAGE_WIDTH, READER_PAGE_GAP } from "@/constants";
import { useReaderPagination } from "./useReaderPagination";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

globalThis.ResizeObserver = class ResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver;

describe("useReaderPagination", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    Object.defineProperty(window, "innerWidth", {
      configurable: true,
      value: 1440,
    });
    Object.defineProperty(window.screen, "width", {
      configurable: true,
      value: 1440,
    });
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
  });

  function mountPagination(
    overrides: Partial<Parameters<typeof useReaderPagination>[0]> = {},
  ) {
    let api: ReturnType<typeof useReaderPagination>;
    const contentRef = { current: document.createElement("div") };
    const columnsRef = { current: document.createElement("div") };
    const pageFrameRef = { current: document.createElement("div") };
    const pendingLandingRef = { current: null as string | null };

    const onChapterNext = vi.fn();
    const onChapterPrev = vi.fn();
    const setPageIndex = vi.fn();
    const setPageFrameWidth = vi.fn();

    const baseProps: Parameters<typeof useReaderPagination>[0] = {
      contentRef,
      columnsRef,
      pageFrameRef,
      pendingLandingRef,
      htmlContent: "<p>hello</p>",
      maxWidth: 1000,
      readingMode: "single",
      readingDirection: "ltr",
      isVisualContent: false,
      pageAnimation: "eink",
      pageIndex: 0,
      pageFrameWidth: 1000,
      setPageIndex,
      setPageFrameWidth,
      canGoPrev: true,
      canGoNext: true,
      onChapterNext,
      onChapterPrev,
      ...overrides,
    };

    const Harness = (props: Parameters<typeof useReaderPagination>[0]) => {
      api = useReaderPagination(props);
      return null;
    };

    act(() => {
      root.render(<Harness {...baseProps} />);
    });

    const rerender = (
      nextOverrides: Partial<Parameters<typeof useReaderPagination>[0]>,
    ) => {
      act(() => {
        root.render(<Harness {...baseProps} {...nextOverrides} />);
      });
    };

    return {
      getApi: () => api,
      rerender,
      onChapterNext,
      onChapterPrev,
    };
  }

  it("downgrades double mode to single when frame width is below double threshold", () => {
    const narrowFrameWidth = MIN_DOUBLE_PAGE_WIDTH * 2 - READER_PAGE_GAP - 10;
    const { getApi } = mountPagination({
      readingMode: "double",
      pageFrameWidth: narrowFrameWidth,
    });

    expect(getApi().canUseDoubleMode).toBe(false);
    expect(getApi().effectiveReadingMode).toBe("single");
    expect(getApi().scrollLayout).toBe(false);
    expect(getApi().pageWidth).toBe(narrowFrameWidth);
  });

  it("allows double mode and splits page width cleanly on wide desktop frame", () => {
    const wideFrameWidth = MIN_DOUBLE_PAGE_WIDTH * 2 + READER_PAGE_GAP + 100;
    const { getApi } = mountPagination({
      readingMode: "double",
      pageFrameWidth: wideFrameWidth,
    });

    expect(getApi().canUseDoubleMode).toBe(true);
    expect(getApi().effectiveReadingMode).toBe("double");
    expect(getApi().comicStep).toBe(2);
    expect(getApi().pageWidth).toBe(
      Math.floor((wideFrameWidth - READER_PAGE_GAP) / 2),
    );
  });

  it("treats webtoon and scroll modes as scrollLayout with zero pageWidth and enables rtlPaging only for visual content", () => {
    const { getApi, rerender } = mountPagination({
      readingMode: "webtoon",
      readingDirection: "rtl",
      isVisualContent: false,
    });

    expect(getApi().scrollLayout).toBe(true);
    expect(getApi().pageWidth).toBe(0);
    expect(getApi().rtlPaging).toBe(false);

    rerender({
      readingMode: "single",
      readingDirection: "rtl",
      isVisualContent: true,
    });

    expect(getApi().scrollLayout).toBe(false);
    expect(getApi().rtlPaging).toBe(true);
  });

  it("steps comic pages by comicStep and forwards boundary turns to chapter callbacks", () => {
    const { getApi, onChapterNext, onChapterPrev } = mountPagination({
      readingMode: "double",
      pageFrameWidth: 1200,
      isVisualContent: true,
      canGoPrev: true,
      canGoNext: true,
    });

    act(() => {
      getApi().setComicTotalPages(4);
    });

    act(() => {
      getApi().handleComicPageNext();
    });
    expect(getApi().comicPage).toBe(2);
    expect(onChapterNext).not.toHaveBeenCalled();

    act(() => {
      getApi().handleComicPageNext();
    });
    expect(onChapterNext).toHaveBeenCalledTimes(1);

    act(() => {
      getApi().handleComicPagePrev();
    });
    expect(getApi().comicPage).toBe(0);
    expect(onChapterPrev).not.toHaveBeenCalled();

    act(() => {
      getApi().handleComicPagePrev();
    });
    expect(onChapterPrev).toHaveBeenCalledTimes(1);
  });
});
