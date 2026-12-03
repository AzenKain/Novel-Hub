import { useCallback, useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify";

import { queryClient } from "@/config/queryClient";
import { generateCfi } from "@/lib/epubCfi";
import { parsePdfPageFromLocation } from "@/lib/pdfTheme";
import { featureService } from "@/services";
import { useGuestStore } from "@/stores";
import type {
  Chapter,
  InitialRestoreResult,
  ReadingProgress,
  UseReaderSyncArgs,
} from "@/types";
import { isNavOnlyChapter } from "@/utils/readerHtml";

/**
 * Computes initial chapter and format-specific location restore coordinates from server progress
 * or local guest reading history.
 */
export function resolveInitialRestoreTarget(
  sortedChapters: Chapter[],
  progress: ReadingProgress | null | undefined,
  bookId: string,
  startOver: boolean,
  isAuthenticated: boolean,
): InitialRestoreResult {
  let targetChapter =
    sortedChapters.find((ch) => !isNavOnlyChapter(ch.title)) || sortedChapters[0];
  let locationCfi: string | undefined;
  let pdfInitialPage = 1;
  let deckInitialSlide = 1;
  let gridInitialSheet: number | undefined;
  let wordInitialSection: number | undefined;

  if (!startOver) {
    if (progress) {
      const found = sortedChapters.find((ch) => ch.id === progress.chapter_id);
      if (found && !isNavOnlyChapter(found.title)) {
        targetChapter = found;
        const cfi = progress.location_cfi;
        if (cfi && cfi.startsWith("epubcfi(")) {
          locationCfi = cfi;
        } else if (cfi && progress.location_type === "scroll") {
          locationCfi = `scroll:${cfi}`;
        } else if (cfi && progress.location_type === "page") {
          locationCfi = `page:${cfi}`;
        } else if (cfi && progress.location_type === "pdf") {
          locationCfi = `pdf:${cfi}`;
          pdfInitialPage = parsePdfPageFromLocation(cfi);
        } else if (cfi && progress.location_type === "audio") {
          locationCfi = `audio:${cfi}`;
        } else if (cfi && progress.location_type === "deck") {
          const deckSlide = Number.parseInt(cfi, 10);
          if (Number.isFinite(deckSlide) && deckSlide >= 1) {
            deckInitialSlide = deckSlide;
          }
          locationCfi = `deck:${cfi}`;
        } else if (cfi && progress.location_type === "grid") {
          const gridSheet = Number.parseInt(cfi, 10);
          if (Number.isFinite(gridSheet) && gridSheet >= 1) {
            gridInitialSheet = gridSheet;
          }
          locationCfi = `grid:${cfi}`;
        } else if (cfi && progress.location_type === "word") {
          const wordSec = Number.parseInt(cfi, 10);
          if (Number.isFinite(wordSec) && wordSec >= 1) {
            wordInitialSection = wordSec;
          }
          locationCfi = `word:${cfi}`;
        } else if (cfi) {
          locationCfi = cfi;
        }
      }
    } else if (!isAuthenticated) {
      const guestHist = useGuestStore
        .getState()
        .getReadingHistory()
        .find((h) => h.book_id === bookId);
      if (guestHist) {
        const found = sortedChapters.find((ch) => ch.id === guestHist.chapter_id);
        if (found && !isNavOnlyChapter(found.title)) {
          targetChapter = found;
        }
      }
    }
  }

  if (!locationCfi && targetChapter?.content_path?.startsWith("slide:")) {
    const chapSlide = Number.parseInt(targetChapter.content_path.slice(6), 10) + 1;
    if (Number.isFinite(chapSlide) && chapSlide >= 1) {
      deckInitialSlide = chapSlide;
    }
  } else if (!locationCfi && targetChapter?.content_path?.startsWith("sheet:")) {
    const chapSheet = Number.parseInt(targetChapter.content_path.slice(6), 10) + 1;
    if (Number.isFinite(chapSheet) && chapSheet >= 1) {
      gridInitialSheet = chapSheet;
    }
  } else if (!locationCfi && targetChapter?.content_path) {
    const wordMatch = targetChapter.content_path.match(
      /^(?:docx|doc|odt|rtf)-section:(\d+)/i,
    );
    if (wordMatch) {
      const chapSec = Number.parseInt(wordMatch[1], 10) + 1;
      if (Number.isFinite(chapSec) && chapSec >= 1) {
        wordInitialSection = chapSec;
      }
    }
  }

  return {
    targetChapter,
    locationCfi,
    pdfInitialPage,
    deckInitialSlide,
    gridInitialSheet,
    wordInitialSection,
  };
}

/**
 * Extracts visible DOM text node CFI within paged or scroll containers.
 */
function findVisibleReaderCfi(
  container: HTMLDivElement | null,
  chapters: Chapter[],
  currentChapter: Chapter | null,
  scrollLayout: boolean,
): string {
  if (!container || !currentChapter) return "";

  const children = Array.from(
    container.querySelectorAll("p, h1, h2, h3, h4, h5, h6, li, figure, img, div"),
  );
  const containerRect = container.getBoundingClientRect();

  let visibleNode: Node | null = null;
  for (const child of children) {
    if (
      child.tagName === "DIV" &&
      child.querySelector("p, h1, h2, h3, h4, h5, h6, li, figure, img")
    ) {
      continue;
    }
    const rect = child.getBoundingClientRect();
    if (!scrollLayout) {
      if (rect.right > containerRect.left && rect.left < containerRect.right) {
        visibleNode = child;
        break;
      }
    } else if (rect.bottom > containerRect.top && rect.top < containerRect.bottom) {
      visibleNode = child;
      break;
    }
  }

  if (!visibleNode) {
    const treeWalker = document.createTreeWalker(
      container,
      NodeFilter.SHOW_TEXT,
      null,
    );
    visibleNode = treeWalker.nextNode() || container;
  }

  let targetNode = visibleNode;
  if (visibleNode.nodeType === Node.ELEMENT_NODE) {
    const treeWalker = document.createTreeWalker(
      visibleNode,
      NodeFilter.SHOW_TEXT,
      null,
    );
    const firstText = treeWalker.nextNode();
    if (firstText) {
      targetNode = firstText;
    }
  }

  const chapterIdx = chapters.findIndex((c) => c.id === currentChapter.id);
  return generateCfi(
    container,
    targetNode,
    0,
    chapterIdx >= 0 ? chapterIdx : 0,
    currentChapter.id,
  );
}

/**
 * Handles reading progress synchronization for authenticated and guest sessions across
 * reflowable text, PDF, presentation deck, spreadsheet grid, and audiobook stages.
 */
export function useReaderSync({
  bookId,
  fileId,
  activeFile,
  user,
  book,
  chapters,
  currentChapter,
  scrollLayout,
  effectiveReadingMode,
  pageIndex,
  contentRef,
  columnsRef,
  pendingFragmentRef,
  getLocationFraction,
}: UseReaderSyncArgs) {
  const { t } = useTranslation();
  const scrollTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const progressWarnedRef = useRef(false);
  const deckProgressTimerRef = useRef<number | null>(null);
  const deckLastReportedSlideRef = useRef<number | null>(null);
  const gridProgressTimerRef = useRef<number | null>(null);
  const gridLastReportedSheetRef = useRef<number | null>(null);
  const wordProgressTimerRef = useRef<number | null>(null);
  const wordLastReportedSectionRef = useRef<number | null>(null);
  const lastAudioProgressRef = useRef<number>(0);

  const resetSyncTrackers = useCallback(() => {
    deckLastReportedSlideRef.current = null;
    gridLastReportedSheetRef.current = null;
    wordLastReportedSectionRef.current = null;
  }, []);

  useEffect(() => {
    return () => {
      if (scrollTimeoutRef.current) {
        clearTimeout(scrollTimeoutRef.current);
      }
      if (deckProgressTimerRef.current !== null) {
        window.clearTimeout(deckProgressTimerRef.current);
      }
      if (gridProgressTimerRef.current !== null) {
        window.clearTimeout(gridProgressTimerRef.current);
      }
      if (wordProgressTimerRef.current !== null) {
        window.clearTimeout(wordProgressTimerRef.current);
      }
    };
  }, []);

  const invalidateProgressQueries = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ["reading"] });
    void queryClient.invalidateQueries({
      queryKey: ["trackerReadingProgress"],
    });
    void queryClient.invalidateQueries({
      queryKey: ["bookUserState", bookId],
    });
  }, [bookId]);

  const reportProgressFailure = useCallback(
    (error: unknown) => {
      console.debug("Failed to record reading activity", error);
      if (progressWarnedRef.current) return;
      progressWarnedRef.current = true;
      toast.warning(
        t(
          "reader.progress_sync_failed",
          "Reading progress is not being saved right now",
        ),
      );
    },
    [t],
  );

  useEffect(() => {
    return () => {
      void queryClient.invalidateQueries({ queryKey: ["reading"] });
      void queryClient.invalidateQueries({ queryKey: ["books"] });
      void queryClient.invalidateQueries({ queryKey: ["library"] });
      void queryClient.invalidateQueries({
        queryKey: ["trackerReadingProgress"],
      });
      void queryClient.invalidateQueries({ queryKey: ["bookUserState"] });
    };
  }, []);

  const computeProgressPercent = useCallback((): number => {
    const chapterPosition = chapters.findIndex(
      (c) => c.id === currentChapter?.id,
    );
    if (chapterPosition < 0 || chapters.length === 0) return 0;
    const fraction = getLocationFraction();
    return Math.min(
      100,
      Math.round(((chapterPosition + fraction) / chapters.length) * 100),
    );
  }, [chapters, currentChapter?.id, getLocationFraction]);

  const getVisibleCfi = useCallback((): string => {
    const container = scrollLayout ? contentRef.current : columnsRef.current;
    return findVisibleReaderCfi(container, chapters, currentChapter, scrollLayout);
  }, [scrollLayout, contentRef, columnsRef, chapters, currentChapter]);

  const recordGuestOrRemote = useCallback(
    (
      eventType: "chapter_open" | "progress_update",
      locationType?: "scroll" | "page",
    ) => {
      if (!currentChapter || !bookId) return;
      const progress_percent = computeProgressPercent();

      if (!user) {
        useGuestStore.getState().recordReading({
          book_id: bookId,
          file_id: fileId,
          chapter_id: currentChapter.id,
          chapter_title: currentChapter.title,
          chapter_index: currentChapter.chapter_index,
          progress_percent,
          book_title: book?.title,
          author_name: book?.author_name,
          cover_url: book?.cover_url,
          updated_at: new Date().toISOString(),
        });
        return;
      }

      void featureService
        .recordReadingActivity({
          book_id: bookId,
          file_id: fileId,
          chapter_id: currentChapter.id,
          chapter_title: currentChapter.title,
          chapter_index: currentChapter.chapter_index,
          progress_percent,
          ...(locationType
            ? {
                location_cfi: getVisibleCfi(),
                location_type: locationType,
              }
            : {}),
          event_type: eventType,
        })
        .then(() => {
          invalidateProgressQueries();
        })
        .catch(reportProgressFailure);
    },
    [
      currentChapter,
      bookId,
      computeProgressPercent,
      user,
      fileId,
      book,
      getVisibleCfi,
      invalidateProgressQueries,
      reportProgressFailure,
    ],
  );

  // Sync chapter open.
  useEffect(() => {
    if (!currentChapter || !bookId) return;
    recordGuestOrRemote("chapter_open");
  }, [user, bookId, fileId, currentChapter?.id, chapters.length, book]);

  // Sync scroll layout progress after inactivity.
  const handleScroll = useCallback(() => {
    if (!scrollLayout || !contentRef.current || !currentChapter || !bookId) {
      return;
    }

    if (scrollTimeoutRef.current) {
      clearTimeout(scrollTimeoutRef.current);
    }

    scrollTimeoutRef.current = setTimeout(() => {
      recordGuestOrRemote("progress_update", "scroll");
    }, 2000);
  }, [scrollLayout, contentRef, currentChapter, bookId, recordGuestOrRemote]);

  // Sync paged text layout progress.
  useEffect(() => {
    if (scrollLayout || !currentChapter || !bookId) return;
    recordGuestOrRemote("progress_update", "page");
  }, [
    user,
    pageIndex,
    effectiveReadingMode,
    currentChapter?.id,
    bookId,
    chapters.length,
    book,
    scrollLayout,
  ]);

  const handlePdfPageChange = useCallback(
    (page: number, total: number) => {
      pendingFragmentRef.current = `pdf:${page}`;
      if (!user) return;
      const progress_percent =
        total > 0 ? Math.min(100, Math.round((page / total) * 100)) : 0;
      void featureService
        .recordReadingActivity({
          book_id: bookId || "",
          file_id: activeFile?.id || fileId || "",
          chapter_id: currentChapter?.id || "",
          chapter_title: currentChapter?.title || "",
          chapter_index: currentChapter?.chapter_index || 0,
          progress_percent,
          location_cfi: String(page),
          location_type: "pdf",
          event_type: "progress_update",
        })
        .catch(() => {});
    },
    [
      pendingFragmentRef,
      user,
      bookId,
      activeFile?.id,
      fileId,
      currentChapter?.id,
      currentChapter?.title,
      currentChapter?.chapter_index,
    ],
  );

  const scheduleIndexedStageReport = useCallback(
    (
      kind: "deck" | "grid" | "word",
      prefix: "slide:" | "sheet:" | "section:",
      indexNumber: number,
      total: number,
      timerRef: React.MutableRefObject<number | null>,
      lastReportedRef: React.MutableRefObject<number | null>,
    ) => {
      pendingFragmentRef.current = `${kind}:${indexNumber}`;
      if (!user) return;
      if (lastReportedRef.current === indexNumber) return;
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
      const targetChapter =
        chapters.find((ch) =>
          kind === "word"
            ? /^(?:docx|doc|odt|rtf)-section:\d+/i.test(ch.content_path || "") &&
              Number.parseInt((ch.content_path || "").split(":")[1] || "", 10) ===
                indexNumber - 1
            : ch.content_path === `${prefix}${indexNumber - 1}`,
        ) ||
        chapters[indexNumber - 1] ||
        currentChapter;
      const progress_percent =
        total > 0 ? Math.min(100, Math.round((indexNumber / total) * 100)) : 0;
      timerRef.current = window.setTimeout(() => {
        lastReportedRef.current = indexNumber;
        void featureService
          .recordReadingActivity({
            book_id: bookId || "",
            file_id: activeFile?.id || fileId || "",
            chapter_id: targetChapter?.id || "",
            chapter_title: targetChapter?.title || "",
            chapter_index: Math.max(0, indexNumber - 1),
            progress_percent,
            location_cfi: String(indexNumber),
            location_type: kind,
            event_type: "progress_update",
          })
          .catch(() => {});
      }, 400);
    },
    [pendingFragmentRef, user, chapters, currentChapter, bookId, activeFile?.id, fileId],
  );

  const handleDeckSlideChange = useCallback(
    (slideNumber: number, total: number) => {
      scheduleIndexedStageReport(
        "deck",
        "slide:",
        slideNumber,
        total,
        deckProgressTimerRef,
        deckLastReportedSlideRef,
      );
    },
    [scheduleIndexedStageReport],
  );

  const handleGridSheetChange = useCallback(
    (sheetNumber: number, total: number) => {
      scheduleIndexedStageReport(
        "grid",
        "sheet:",
        sheetNumber,
        total,
        gridProgressTimerRef,
        gridLastReportedSheetRef,
      );
    },
    [scheduleIndexedStageReport],
  );

  const handleWordSectionChange = useCallback(
    (sectionNumber: number, total: number) => {
      scheduleIndexedStageReport(
        "word",
        "section:",
        sectionNumber,
        total,
        wordProgressTimerRef,
        wordLastReportedSectionRef,
      );
    },
    [scheduleIndexedStageReport],
  );

  const handleAudioTimeUpdate = useCallback(
    (time: number) => {
      pendingFragmentRef.current = `audio:${time}`;
      const now = Date.now();
      if (now - lastAudioProgressRef.current < 10_000) return;
      lastAudioProgressRef.current = now;
      const chapterPosition = chapters.findIndex(
        (c) => c.id === currentChapter?.id,
      );
      const progress_percent =
        chapterPosition >= 0
          ? Math.round(((chapterPosition + 1) / chapters.length) * 100)
          : 0;

      void featureService
        .recordReadingActivity({
          book_id: bookId || "",
          file_id: fileId || "",
          chapter_id: currentChapter?.id || "",
          chapter_title: currentChapter?.title || "",
          chapter_index: currentChapter?.chapter_index || 0,
          progress_percent,
          location_cfi: String(time),
          location_type: "audio",
          event_type: "progress_update",
        })
        .catch(() => {});
    },
    [
      pendingFragmentRef,
      chapters,
      currentChapter?.id,
      currentChapter?.title,
      currentChapter?.chapter_index,
      bookId,
      fileId,
    ],
  );

  return {
    resetSyncTrackers,
    handleScroll,
    handlePdfPageChange,
    handleDeckSlideChange,
    handleGridSheetChange,
    handleWordSectionChange,
    handleAudioTimeUpdate,
  };
}
