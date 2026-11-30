import { useCallback, useState } from "react";

import { MIN_DOUBLE_PAGE_WIDTH, READER_PAGE_GAP } from "@/constants";
import type { UseReaderPaginationArgs } from "@/types";
import { useReaderPaging } from "./useReaderPaging";

/**
 * Coordinates reader layout geometry, reflowable text pagination, and comic page stepping.
 */
export function useReaderPagination({
  contentRef,
  columnsRef,
  pageFrameRef,
  pendingLandingRef,
  htmlContent,
  maxWidth,
  readingMode,
  readingDirection,
  isVisualContent,
  pageAnimation,
  pageIndex,
  pageFrameWidth,
  setPageIndex,
  setPageFrameWidth,
  canGoPrev,
  canGoNext,
  onChapterNext,
  onChapterPrev,
}: UseReaderPaginationArgs) {
  const [comicPage, setComicPage] = useState(0);
  const [comicTotalPages, setComicTotalPages] = useState(0);

  const isMobileScreen =
    typeof window !== "undefined" &&
    (window.innerWidth < 768 || window.screen.width < 768);
  const doublePageWidth =
    pageFrameWidth > 0 ? Math.floor((pageFrameWidth - READER_PAGE_GAP) / 2) : 0;
  const canUseDoubleMode =
    !isMobileScreen &&
    (pageFrameWidth === 0
      ? typeof window !== "undefined" && window.innerWidth >= 768
      : doublePageWidth >= MIN_DOUBLE_PAGE_WIDTH);
  const effectiveReadingMode =
    readingMode === "double" && !canUseDoubleMode ? "single" : readingMode;

  const scrollLayout =
    effectiveReadingMode === "scroll" || effectiveReadingMode === "webtoon";
  const rtlPaging = isVisualContent && readingDirection === "rtl";

  const visiblePages = effectiveReadingMode === "double" ? 2 : 1;
  const defaultPadding =
    typeof window !== "undefined" && window.innerWidth < 640 ? 32 : 160;
  const rawFrameWidth =
    pageFrameWidth > 0
      ? pageFrameWidth
      : typeof window !== "undefined"
        ? Math.max(0, Math.min(window.innerWidth - defaultPadding, maxWidth))
        : 920;
  const pageWidth = scrollLayout
    ? 0
    : Math.max(
        1,
        Math.floor(
          (rawFrameWidth - READER_PAGE_GAP * (visiblePages - 1)) / visiblePages,
        ),
      );

  const comicStep = effectiveReadingMode === "double" ? 2 : 1;

  const handleComicPagePrev = useCallback(() => {
    if (comicPage > 0) {
      setComicPage(Math.max(0, comicPage - comicStep));
    } else if (canGoPrev) {
      onChapterPrev();
    }
  }, [comicPage, comicStep, canGoPrev, onChapterPrev]);

  const handleComicPageNext = useCallback(() => {
    if (comicPage + comicStep < comicTotalPages) {
      setComicPage(comicPage + comicStep);
    } else if (canGoNext) {
      onChapterNext();
    }
  }, [comicPage, comicStep, comicTotalPages, canGoNext, onChapterNext]);

  const paging = useReaderPaging({
    contentRef,
    columnsRef,
    pageFrameRef,
    pendingLandingRef,
    htmlContent,
    maxWidth,
    scrollLayout,
    effectiveReadingMode,
    rtlPaging,
    pageAnimation,
    pageIndex,
    setPageIndex,
    setPageFrameWidth,
    onChapterNext,
    onChapterPrev,
  });

  return {
    ...paging,
    canUseDoubleMode,
    effectiveReadingMode,
    scrollLayout,
    rtlPaging,
    pageWidth,
    comicPage,
    setComicPage,
    comicTotalPages,
    setComicTotalPages,
    comicStep,
    handleComicPagePrev,
    handleComicPageNext,
  };
}
