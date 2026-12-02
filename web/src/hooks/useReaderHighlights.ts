import { useCallback, useEffect } from "react";

import { parsePdfHighlightPage } from "@/lib/pdfTheme";
import { applyUserHighlights, scrollToTextOffset } from "@/lib/readerHighlight";
import type { Highlight, UseReaderHighlightsArgs } from "@/types";
import { useHighlights } from "./useHighlights";

/**
 * Coordinates highlight persistence, responsive DOM mark re-rendering across layout
 * transitions, and sidebar highlight navigation for both reflowable text and PDFs.
 */
export function useReaderHighlights({
  bookId,
  currentChapter,
  chapters,
  currentChapterExists,
  allowHighlights,
  columnsRef,
  contentRef,
  pendingTextOffsetRef,
  isPdf,
  isCustomStage = false,
  setPdfJumpPage,
  loadChapter,
  onCloseSidebarAndRestoreFocus,
  htmlContent,
  theme,
  effectiveReadingMode,
  pageWidth,
  fontSize,
  lineHeight,
  fontFamily,
  proseClass,
  readerBg,
  readingDirection,
  pageFit,
  maxWidth,
  sidebarOpen,
  settingsOpen,
  pageIndex,
  selectionRange,
  isPlaying,
  isPaused,
  scrollLayout,
  autoScrollActive,
}: UseReaderHighlightsArgs) {
  const { highlights, addHighlight, updateHighlight, removeHighlight } =
    useHighlights(bookId, currentChapter?.id, allowHighlights && currentChapterExists);

  const skipDomHighlights = isPdf || isCustomStage;

  useEffect(() => {
    if (skipDomHighlights) return;
    const container = columnsRef.current || contentRef.current;
    if (!container || !highlights) return;

    let rafId: number;
    const reapply = () => {
      cancelAnimationFrame(rafId);
      rafId = requestAnimationFrame(() => {
        const target = columnsRef.current || contentRef.current;
        if (target) {
          const currentChapterHighlights = highlights.filter(
            (h) => !h.chapter_id || h.chapter_id === currentChapter?.id,
          );
          applyUserHighlights(target, currentChapterHighlights);
        }
      });
    };

    reapply();
    const timerId1 = setTimeout(reapply, 60);
    const timerId2 = setTimeout(reapply, 200);
    const timerId3 = setTimeout(reapply, 600);

    const observer = new ResizeObserver(() => {
      reapply();
    });
    observer.observe(container);

    return () => {
      cancelAnimationFrame(rafId);
      clearTimeout(timerId1);
      clearTimeout(timerId2);
      clearTimeout(timerId3);
      observer.disconnect();
    };
  }, [
    highlights,
    htmlContent,
    currentChapter?.id,
    theme,
    effectiveReadingMode,
    pageWidth,
    fontSize,
    lineHeight,
    fontFamily,
    proseClass,
    readerBg,
    readingDirection,
    pageFit,
    maxWidth,
    sidebarOpen,
    settingsOpen,
    pageIndex,
    skipDomHighlights,
    columnsRef,
    contentRef,
  ]);

  useEffect(() => {
    if (skipDomHighlights) return;
    const container = columnsRef.current || contentRef.current;
    if (container && highlights && highlights.length > 0) {
      const currentChapterHighlights = highlights.filter(
        (h) => !h.chapter_id || h.chapter_id === currentChapter?.id,
      );
      applyUserHighlights(container, currentChapterHighlights);
    }
  }, [
    selectionRange,
    isPlaying,
    isPaused,
    highlights,
    currentChapter?.id,
    scrollLayout,
    autoScrollActive,
    pageIndex,
    skipDomHighlights,
    columnsRef,
    contentRef,
  ]);

  const handleSelectHighlight = useCallback(
    (highlight: Highlight) => {
      if (isPdf) {
        const pdfPage = parsePdfHighlightPage(highlight);
        if (pdfPage) {
          setPdfJumpPage(pdfPage);
        }
        onCloseSidebarAndRestoreFocus();
        return;
      }

      if (highlight.chapter_id && highlight.chapter_id !== currentChapter?.id) {
        const targetChapter = chapters.find((c) => c.id === highlight.chapter_id);
        if (targetChapter) {
          pendingTextOffsetRef.current = highlight.start_index;
          void loadChapter(targetChapter);
          onCloseSidebarAndRestoreFocus();
          return;
        }
      }

      const container = columnsRef.current || contentRef.current;
      if (container && highlight.start_index >= 0) {
        scrollToTextOffset(container, highlight.start_index);
        onCloseSidebarAndRestoreFocus();
      }
    },
    [
      isPdf,
      setPdfJumpPage,
      onCloseSidebarAndRestoreFocus,
      currentChapter?.id,
      chapters,
      pendingTextOffsetRef,
      loadChapter,
      columnsRef,
      contentRef,
    ],
  );

  return {
    highlights,
    addHighlight,
    updateHighlight,
    removeHighlight,
    handleSelectHighlight,
  };
}
