import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { READER_PAGE_GAP } from "@/constants";
import { API_BASE } from "@/config/api";
import { resolveCfi } from "@/lib/epubCfi";
import { offlineStore } from "@/lib/offlineStore";
import { scrollToSearchMatch, scrollToTextOffset } from "@/lib/readerHighlight";
import { featureService, readerService } from "@/services";
import { useReaderStore } from "@/stores";
import type {
  Book,
  Chapter,
  PdfOutlineItem,
  ReaderFormatFlags,
  UseReaderSessionArgs,
} from "@/types";
import {
  isPdfReaderTarget,
  isPresentationReaderTarget,
  isSpreadsheetReaderTarget,
  isWordReaderTarget,
} from "@/utils/readerHtml";
import { useOfflineAssets } from "./useOfflineAssets";
import { rawFileKey } from "./useOfflineBook";
import { resolveInitialRestoreTarget } from "./useReaderSync";

/**
 * Derives format classification flags and raw asset stream URL for the active book file.
 */
export function deriveReaderFormatFlags(
  bookId: string | undefined,
  book: Book | null,
  fileId: string | undefined,
  currentChapter: Chapter | null,
): ReaderFormatFlags {
  const activeFile = fileId
    ? book?.files?.find((f) => f.id === fileId)
    : book?.files?.[0];
  const isComicFormat = !!activeFile?.format.match(/^(cbz|cbr|cbt|cb7)$/i);
  const isVisualContent = isComicFormat;
  const isPdf = isPdfReaderTarget(
    activeFile?.format,
    currentChapter?.content_path,
  );
  const isAudio = !!activeFile?.format.match(/^(mp3|m4a|m4b|flac)$/i);
  const isPdfAudio = isPdf || isAudio;
  const isPresentation = isPresentationReaderTarget(
    activeFile?.format,
    currentChapter?.content_path,
  );
  const isSpreadsheet = isSpreadsheetReaderTarget(
    activeFile?.format,
    currentChapter?.content_path,
  );
  const isWord = isWordReaderTarget(
    activeFile?.format,
    currentChapter?.content_path,
  );
  const isCustomStage = isPdfAudio || isPresentation || isSpreadsheet || isWord;
  const rawFileUrl = `${API_BASE}/reader/${encodeURIComponent(bookId || "")}/file?file_id=${encodeURIComponent(activeFile?.id || fileId || "")}`;

  return {
    activeFile,
    isComicFormat,
    isVisualContent,
    isPdf,
    isAudio,
    isPdfAudio,
    isPresentation,
    isSpreadsheet,
    isWord,
    isCustomStage,
    rawFileUrl,
  };
}

/**
 * Manages book bootstrap, offline raw asset fallback, chapter loading/prefetching,
 * format-specific document navigation state, document title, and initial
 * fragment/search/offset landing.
 */
export function useReaderSession({
  bookId,
  fileId,
  startOver,
  user,
  book,
  chapters,
  htmlContent,
  siteTitle,
  formatFlags,
  scrollLayout,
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
}: UseReaderSessionArgs) {
  const { t } = useTranslation();
  const { resolveHTML, resolveBlobURL } = useOfflineAssets(bookId);
  const [offlineRawUrl, setOfflineRawUrl] = useState<string | undefined>(
    undefined,
  );

  const [pdfOutlines, setPdfOutlines] = useState<PdfOutlineItem[]>([]);
  const [pdfCurrentPage, setPdfCurrentPage] = useState(1);
  const [pdfJumpPage, setPdfJumpPage] = useState<number | null>(null);
  const [pdfInitialPage, setPdfInitialPage] = useState(1);
  const [deckJumpSlide, setDeckJumpSlide] = useState<number | null>(null);
  const [deckInitialSlide, setDeckInitialSlide] = useState(1);
  const [gridJumpSheet, setGridJumpSheet] = useState<number | null>(null);
  const [gridInitialSheet, setGridInitialSheet] = useState<number | undefined>(
    undefined,
  );
  const [wordJumpSection, setWordJumpSection] = useState<number | null>(null);
  const [wordInitialSection, setWordInitialSection] = useState(1);

  // Document title.
  useEffect(() => {
    if (book?.title) {
      document.title = `${t("reader.reading", "Reading")}: ${book.title} | ${siteTitle || "NovelHub"}`;
    }
  }, [book?.title, siteTitle, t]);

  // Reset store state on unmount.
  useEffect(() => {
    return () => {
      resetStore();
    };
  }, [resetStore]);

  // Resolve offline cached blob URL when raw PDF/Audio endpoint is unreachable.
  useEffect(() => {
    if (!formatFlags.isPdfAudio || !formatFlags.activeFile) {
      setOfflineRawUrl(undefined);
      return;
    }
    let active = true;
    void fetch(formatFlags.rawFileUrl, {
      method: "HEAD",
      credentials: "include",
    })
      .then((res) =>
        res.ok ? undefined : Promise.reject(new Error("unreachable")),
      )
      .catch(() => resolveBlobURL(rawFileKey(formatFlags.activeFile!.id)))
      .then((url) => {
        if (active) setOfflineRawUrl(url || undefined);
      })
      .catch(() => active && setOfflineRawUrl(undefined));
    return () => {
      active = false;
    };
  }, [
    formatFlags.isPdfAudio,
    formatFlags.activeFile,
    formatFlags.rawFileUrl,
    resolveBlobURL,
  ]);

  const loadChapter = useCallback(
    async (chapter: Chapter) => {
      if (!bookId) return;
      setCurrentChapter(chapter);
      setHtmlContent("");
      stopTtsForChapterLoad();

      let rawHtml: string;
      let loadedFromNetwork = false;
      try {
        rawHtml = await readerService.getChapterHtml(
          bookId,
          chapter.id,
          fileId,
        );
        loadedFromNetwork = true;
      } catch (err) {
        console.error("Failed to load chapter content", err);
        cancelTtsAutoContinue();
        const stored = await offlineStore
          .getChapter(bookId, chapter.id)
          .catch(() => undefined);
        if (!stored) {
          setHtmlContent(
            `<div class='text-error p-4'>${t("offline.chapter_unavailable", "This chapter is not available offline. Save the book for offline reading while you are connected.")}</div>`,
          );
          return;
        }
        rawHtml = stored;
      }

      setHtmlContent(await resolveHTML(rawHtml));
      if (contentRef.current) {
        contentRef.current.scrollTop = 0;
        contentRef.current.scrollLeft = 0;
      }
      if (columnsRef.current) {
        columnsRef.current.scrollLeft = 0;
      }

      if (loadedFromNetwork) {
        const currentList =
          chapters.length > 0 ? chapters : useReaderStore.getState().chapters;
        const idx = currentList.findIndex((c) => c.id === chapter.id);
        if (idx >= 0 && idx < currentList.length - 1) {
          readerService.prefetchChapter(
            bookId,
            currentList[idx + 1].id,
            fileId,
          );
        }
      }
    },
    [
      bookId,
      fileId,
      setCurrentChapter,
      setHtmlContent,
      stopTtsForChapterLoad,
      resolveHTML,
      contentRef,
      columnsRef,
      chapters,
      cancelTtsAutoContinue,
      t,
    ],
  );

  // Bootstrap book metadata, chapters, and resume progress on book/file change.
  useEffect(() => {
    if (!bookId) return;
    let active = true;

    resetStore();
    setPdfOutlines([]);
    setPdfCurrentPage(1);
    setPdfJumpPage(null);
    setPdfInitialPage(1);
    setDeckJumpSlide(null);
    setDeckInitialSlide(1);
    setGridJumpSheet(null);
    setGridInitialSheet(undefined);
    setWordJumpSection(null);
    setWordInitialSection(1);
    onResetSyncTrackers();
    setLoading(true);

    const bootstrap = async () => {
      try {
        const [res, progressRes] = await Promise.allSettled([
          readerService.getBootstrap(bookId, fileId),
          user
            ? featureService.getReadingProgress(bookId)
            : Promise.reject("guest"),
        ]);
        if (!active) return;

        const offline =
          res.status === "fulfilled" && res.value.status && res.value.data
            ? null
            : await offlineStore.getBook(bookId).catch(() => undefined);
        if (!active) return;

        const loaded = offline
          ? { book: offline.book, chapters: offline.chapters }
          : res.status === "fulfilled" && res.value.status
            ? res.value.data
            : null;

        if (loaded) {
          setBook(loaded.book);
          const sorted = [...loaded.chapters].sort(
            (a, b) => a.chapter_index - b.chapter_index,
          );
          setChapters(sorted);
          if (sorted.length > 0) {
            const progress =
              progressRes.status === "fulfilled" && progressRes.value.status
                ? progressRes.value.data
                : null;
            const restored = resolveInitialRestoreTarget(
              sorted,
              progress,
              bookId,
              startOver,
              Boolean(user),
            );
            setPdfInitialPage(restored.pdfInitialPage);
            setDeckInitialSlide(restored.deckInitialSlide);
            setGridInitialSheet(restored.gridInitialSheet);
            setWordInitialSection(restored.wordInitialSection || 1);
            if (restored.locationCfi) {
              pendingFragmentRef.current = restored.locationCfi;
            }
            void loadChapter(restored.targetChapter);
          }
        }
      } catch (err) {
        console.error("Failed to load book", err);
      } finally {
        if (active) setLoading(false);
      }
    };

    void bootstrap();
    return () => {
      active = false;
    };
  }, [bookId, fileId]);

  // Apply pending CFI, scroll, page, or fragment anchor once chapter HTML mounts.
  useEffect(() => {
    if (!htmlContent || !pendingFragmentRef.current) return;
    const fragment = pendingFragmentRef.current;
    pendingFragmentRef.current = null;
    requestAnimationFrame(() => {
      if (fragment.startsWith("epubcfi(")) {
        const container = columnsRef.current || contentRef.current;
        if (container) {
          const resolved = resolveCfi(container, fragment);
          if (resolved) {
            const el =
              resolved.node.nodeType === Node.ELEMENT_NODE
                ? (resolved.node as HTMLElement)
                : resolved.node.parentElement;
            if (el) {
              if (scrollLayout) {
                el.scrollIntoView({ block: "center", behavior: "auto" });
              } else {
                const containerRect = container.getBoundingClientRect();
                const width =
                  containerRect.width > 0
                    ? containerRect.width
                    : container.clientWidth;
                const scrollStep = width + READER_PAGE_GAP;
                if (scrollStep > 0) {
                  const rect = el.getBoundingClientRect();
                  let relativeLeft = 0;
                  if (rect.width > 0 || rect.height > 0) {
                    relativeLeft =
                      rect.left - containerRect.left + container.scrollLeft;
                  } else {
                    let offsetLeft = el.offsetLeft;
                    let parent = el.offsetParent as HTMLElement | null;
                    while (
                      parent &&
                      container.contains(parent) &&
                      parent !== container
                    ) {
                      offsetLeft += parent.offsetLeft;
                      parent = parent.offsetParent as HTMLElement | null;
                    }
                    relativeLeft = offsetLeft;
                  }
                  const pIndex = Math.floor(relativeLeft / scrollStep);
                  scrollToPageIndex(pIndex, true);
                }
              }
            }
          }
        }
      } else if (fragment.startsWith("scroll:") && contentRef.current) {
        contentRef.current.scrollTop = parseInt(fragment.slice(7), 10) || 0;
      } else if (fragment.startsWith("page:")) {
        const pIndex = parseInt(fragment.slice(5), 10) || 0;
        scrollToPageIndex(pIndex);
      } else {
        scrollToFragmentRef.current(fragment);
      }
    });
  }, [htmlContent]);

  // Apply pending search match or highlight offset once chapter HTML mounts.
  useEffect(() => {
    if (!htmlContent) return;

    if (pendingSearchMatchRef.current) {
      const match = pendingSearchMatchRef.current;
      pendingSearchMatchRef.current = null;
      requestAnimationFrame(() => {
        setTimeout(() => {
          const container = columnsRef.current || contentRef.current;
          if (container) {
            scrollToSearchMatch(container, match.query, match.snippet);
          }
        }, 80);
      });
      return;
    }

    if (pendingTextOffsetRef.current != null) {
      const offset = pendingTextOffsetRef.current;
      pendingTextOffsetRef.current = null;
      requestAnimationFrame(() => {
        const container = columnsRef.current || contentRef.current;
        if (container && scrollToTextOffset(container, offset)) return;
        if (contentRef.current) {
          contentRef.current.scrollTop = 0;
          contentRef.current.scrollLeft = 0;
        }
      });
    }
  }, [htmlContent]);

  return {
    offlineRawUrl,
    loadChapter,
    pdfOutlines,
    setPdfOutlines,
    pdfCurrentPage,
    setPdfCurrentPage,
    pdfJumpPage,
    setPdfJumpPage,
    pdfInitialPage,
    deckJumpSlide,
    setDeckJumpSlide,
    deckInitialSlide,
    gridJumpSheet,
    setGridJumpSheet,
    gridInitialSheet,
    wordJumpSection,
    setWordJumpSection,
    wordInitialSection,
  };
}
