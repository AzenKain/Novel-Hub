import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { useShallow } from "zustand/react/shallow";

import "@/styles/reader.css";
import { NotFoundView } from "@/components/common/NotFoundView";
import {
  ReaderOverlays,
  ReaderReadAlongBar,
  ReaderSidebar,
  ReaderStage,
  ReaderTopBar,
} from "@/components/reader";
import { getReaderThemeClasses } from "@/config/readerTheme";
import { ensureReaderFontLoaded } from "@/utils/readerFonts";
import { useAudiobookChaptersQuery } from "@/hooks/useAudiobookQueries";
import { useAutoScroll } from "@/hooks/useAutoScroll";
import { useBookSeriesQuery } from "@/hooks/useBooksQuery";
import { useReaderBookmarks } from "@/hooks/useReaderBookmarks";
import { useReaderHighlights } from "@/hooks/useReaderHighlights";
import { useReaderNavigation } from "@/hooks/useReaderNavigation";
import { useReaderPagination } from "@/hooks/useReaderPagination";
import { useReaderSelection } from "@/hooks/useReaderSelection";
import {
  deriveReaderFormatFlags,
  useReaderSession,
} from "@/hooks/useReaderSession";
import { useReaderShortcuts } from "@/hooks/useReaderShortcuts";
import { useReaderSync } from "@/hooks/useReaderSync";
import { useReaderTTS } from "@/hooks/useReaderTTS";
import { useReaderETAQuery, useReadingStats } from "@/hooks/useReadingStats";
import { useReadListNextQuery } from "@/hooks/useReadListQueries";
import { usePublicSettings } from "@/hooks/useSettings";
import {
  extractRangeText,
  scrollToSearchMatch,
  type SavedSelection,
} from "@/lib/readerHighlight";
import { useAuthStore, useReaderStore } from "@/stores";
import type { Chapter, SearchSnippet } from "@/types";
import { hasPermission } from "@/utils/permission";

const ReaderWorkspaceInner = () => {
  const { book_id } = useParams<{ book_id: string }>();
  const location = useLocation();
  const isOfflineRoute = location.pathname.includes("/offline/");
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const file_id = searchParams.get("file_id") || undefined;
  const readListId = searchParams.get("readlist") || undefined;
  const startOver = searchParams.get("start_over") === "true";
  const initialReadAlong = searchParams.get("read_along") === "1";
  const initialTimeParam = searchParams.get("t");
  const initialChapterIndexParam = searchParams.get("chapter_index");

  const { t } = useTranslation();
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<SearchSnippet[]>([]);
  const [searchSearched, setSearchSearched] = useState(false);
  const [quoteModalOpen, setQuoteModalOpen] = useState(false);
  const [quoteModalText, setQuoteModalText] = useState("");
  const [quoteModalImageUrl, setQuoteModalImageUrl] = useState<
    string | undefined
  >(undefined);

  const savedSelectionRef = useRef<SavedSelection | null>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const columnsRef = useRef<HTMLDivElement>(null);
  const pageFrameRef = useRef<HTMLDivElement>(null);
  const sidebarRef = useRef<HTMLElement>(null);
  const pendingFragmentRef = useRef<string | null>(null);
  const pendingLandingRef = useRef<string | null>(null);
  const pendingTextOffsetRef = useRef<number | null>(null);
  const pendingSearchMatchRef = useRef<{
    query: string;
    snippet?: string;
  } | null>(null);
  const lastFocusedControlRef = useRef<HTMLElement | null>(null);
  const lastAudioTimeRef = useRef<number>(0);
  const appliedInitialChapterRef = useRef(false);

  const handleNextRef = useRef<() => void>(() => {});
  const handlePrevRef = useRef<(startAtEnd?: boolean) => void>(() => {});
  const scrollToFragmentRef = useRef<(fragment: string) => void>(() => {});
  const onResetSyncTrackersRef = useRef<() => void>(() => {});
  const addHighlightRef = useRef<
    (
      text: string,
      start: number,
      end: number,
      color: string,
      cfi_range?: string,
      note?: string,
      is_shared?: boolean,
    ) => Promise<unknown>
  >(async () => null);

  const { user } = useAuthStore(useShallow((state) => ({ user: state.user })));
  const reader = useReaderStore(
    useShallow((s) => ({
      book: s.book,
      chapters: s.chapters,
      currentChapter: s.currentChapter,
      htmlContent: s.htmlContent,
      loading: s.loading,
      sidebarOpen: s.sidebarOpen,
      settingsOpen: s.settingsOpen,
      fontSize: s.fontSize,
      fontFamily: s.fontFamily,
      theme: s.theme,
      lineHeight: s.lineHeight,
      maxWidth: s.maxWidth,
      textAlign: s.textAlign,
      readingMode: s.readingMode,
      readingDirection: s.readingDirection,
      pageFit: s.pageFit,
      pageAnimation: s.pageAnimation,
      pageIndex: s.pageIndex,
      pageFrameWidth: s.pageFrameWidth,
      ttsVoiceName: s.ttsVoiceName,
      ttsRate: s.ttsRate,
    })),
  );
  const readerActions = useReaderStore.getState();

  const {
    readerBg,
    proseClass,
    sidebarBg,
    headerBg,
    linkColor,
    linkColorHover,
  } = getReaderThemeClasses(reader.theme);

  useEffect(() => {
    ensureReaderFontLoaded(reader.fontFamily);
  }, [reader.fontFamily]);

  useReadingStats(reader.book?.id, !reader.settingsOpen);

  const publicSettings = usePublicSettings();
  const guestPerms = publicSettings?.guest_permissions;
  const allowTTS = hasPermission(
    user,
    "book.tts",
    reader.book?.library_id,
    guestPerms,
  );
  const allowHighlights = hasPermission(
    user,
    "book.highlight",
    reader.book?.library_id,
    guestPerms,
  );
  const currentChapterExists = Boolean(
    reader.currentChapter &&
      reader.chapters.some((c) => c.id === reader.currentChapter?.id),
  );

  const formatFlags = deriveReaderFormatFlags(
    book_id,
    reader.book,
    file_id,
    reader.currentChapter,
  );
  const {
    activeFile,
    isComicFormat,
    isVisualContent,
    isPdf,
    isAudio,
    isPresentation,
    isSpreadsheet,
    isWord,
    isCustomStage,
    rawFileUrl,
  } = formatFlags;

  const { data: readerETA } = useReaderETAQuery(
    !isOfflineRoute && user && hasPermission(user, "user.stats.read")
      ? book_id
      : undefined,
  );
  const { data: seriesContext } = useBookSeriesQuery(
    !isOfflineRoute ? book_id || "" : "",
  );
  const { data: audiobookChapters } = useAudiobookChaptersQuery(
    book_id || "",
    isAudio && !isOfflineRoute,
  );
  const readListNext = useReadListNextQuery(
    !isOfflineRoute ? readListId : undefined,
    book_id,
  ).data;

  const currentChapterIndex = reader.chapters.findIndex(
    (ch) => ch.id === reader.currentChapter?.id,
  );
  const canGoPrev = currentChapterIndex > 0;
  const hasNextChapter =
    currentChapterIndex >= 0 && currentChapterIndex < reader.chapters.length - 1;
  const nextInReadList =
    !hasNextChapter && readListNext?.has_next ? readListNext.book : undefined;
  const nextInSeries =
    !hasNextChapter && !nextInReadList && seriesContext?.next
      ? seriesContext.next
      : undefined;
  const canGoNext = hasNextChapter || !!nextInReadList || !!nextInSeries;

  const nextTooltip = useMemo(() => {
    if (hasNextChapter) return t("reader.next_chapter", "Next Chapter");
    if (nextInReadList) {
      return t("reader.readlist_next", "Next: {{title}}", {
        title: nextInReadList.title,
      });
    }
    if (nextInSeries) {
      return t("reader.readlist_next", "Next: {{title}}", {
        title: nextInSeries.title,
      });
    }
    return undefined;
  }, [hasNextChapter, nextInReadList, nextInSeries, t]);

  const pagination = useReaderPagination({
    contentRef,
    columnsRef,
    pageFrameRef,
    pendingLandingRef,
    htmlContent: reader.htmlContent,
    maxWidth: reader.maxWidth,
    readingMode: reader.readingMode,
    readingDirection: reader.readingDirection,
    isVisualContent,
    pageAnimation: reader.pageAnimation,
    pageIndex: reader.pageIndex,
    pageFrameWidth: reader.pageFrameWidth,
    setPageIndex: readerActions.setPageIndex,
    setPageFrameWidth: readerActions.setPageFrameWidth,
    canGoPrev,
    canGoNext,
    onChapterNext: () => handleNextRef.current(),
    onChapterPrev: () => handlePrevRef.current(true),
  });

  const tts = useReaderTTS({
    columnsRef,
    contentRef,
    htmlContent: reader.htmlContent,
    ttsVoiceName: reader.ttsVoiceName,
    ttsRate: reader.ttsRate,
    setTtsVoiceName: readerActions.setTtsVoiceName,
    setTtsRate: readerActions.setTtsRate,
    canGoNext: isCustomStage ? false : canGoNext,
    onAutoAdvanceChapter: () => handleNextRef.current(),
  });

  const session = useReaderSession({
    bookId: book_id,
    fileId: file_id,
    startOver,
    user,
    book: reader.book,
    chapters: reader.chapters,
    htmlContent: reader.htmlContent,
    siteTitle: publicSettings?.site?.title,
    formatFlags,
    scrollLayout: pagination.scrollLayout,
    contentRef,
    columnsRef,
    pendingFragmentRef,
    pendingTextOffsetRef,
    pendingSearchMatchRef,
    scrollToPageIndex: pagination.scrollToPageIndex,
    scrollToFragmentRef,
    setBook: readerActions.setBook,
    setChapters: readerActions.setChapters,
    setCurrentChapter: readerActions.setCurrentChapter,
    setHtmlContent: readerActions.setHtmlContent,
    setLoading: readerActions.setLoading,
    resetStore: readerActions.reset,
    stopTtsForChapterLoad: tts.stopForChapterLoad,
    cancelTtsAutoContinue: tts.cancelAutoContinue,
    onResetSyncTrackers: () => onResetSyncTrackersRef.current(),
  });

  const sync = useReaderSync({
    bookId: book_id,
    fileId: file_id,
    activeFile,
    user,
    book: reader.book,
    chapters: reader.chapters,
    currentChapter: reader.currentChapter,
    scrollLayout: pagination.scrollLayout,
    effectiveReadingMode: pagination.effectiveReadingMode,
    pageIndex: reader.pageIndex,
    contentRef,
    columnsRef,
    pendingFragmentRef,
    getLocationFraction: pagination.getLocationFraction,
  });
  onResetSyncTrackersRef.current = sync.resetSyncTrackers;

  const goToNextInReadList = useCallback(() => {
    if (!readListNext?.book) return;
    navigate(`/reader/${readListNext.book.id}?readlist=${readListId}`);
  }, [readListNext, navigate, readListId]);

  const goToNextInSeries = useCallback(() => {
    if (!seriesContext?.next) return;
    navigate(`/reader/${seriesContext.next.book_id}`);
  }, [seriesContext?.next, navigate]);

  const handleNext = useCallback(() => {
    if (!reader.currentChapter) return;
    const idx = reader.chapters.findIndex(
      (c) => c.id === reader.currentChapter?.id,
    );
    if (idx >= 0 && idx < reader.chapters.length - 1) {
      void session.loadChapter(reader.chapters[idx + 1]);
    } else if (nextInReadList) {
      goToNextInReadList();
    } else if (nextInSeries) {
      goToNextInSeries();
    }
  }, [
    reader.currentChapter,
    reader.chapters,
    session.loadChapter,
    nextInReadList,
    goToNextInReadList,
    nextInSeries,
    goToNextInSeries,
  ]);
  handleNextRef.current = handleNext;

  const handlePrev = useCallback(
    (startAtEnd = false) => {
      if (!reader.currentChapter) return;
      const idx = reader.chapters.findIndex(
        (c) => c.id === reader.currentChapter?.id,
      );
      if (idx > 0) {
        const isPagedMode =
          pagination.effectiveReadingMode === "single" ||
          pagination.effectiveReadingMode === "double";
        pendingLandingRef.current = startAtEnd || isPagedMode ? "end" : null;
        void session.loadChapter(reader.chapters[idx - 1]);
      }
    },
    [
      reader.currentChapter,
      reader.chapters,
      pagination.effectiveReadingMode,
      session.loadChapter,
    ],
  );
  handlePrevRef.current = handlePrev;

  const restoreFocus = useCallback(() => {
    const el = lastFocusedControlRef.current;
    if (el && document.contains(el)) {
      el.focus();
      lastFocusedControlRef.current = null;
    }
  }, []);

  const closeSidebarAndRestoreFocus = useCallback(() => {
    readerActions.setSidebarOpen(false);
    restoreFocus();
  }, [readerActions.setSidebarOpen, restoreFocus]);

  const closeSearch = useCallback(() => {
    setSearchOpen(false);
    restoreFocus();
  }, [restoreFocus]);

  const bookmarks = useReaderBookmarks({
    bookId: book_id,
    htmlContent: reader.htmlContent,
    currentChapter: reader.currentChapter,
    chapters: reader.chapters,
    loadChapter: session.loadChapter,
    isComicFormat,
    isVisualContent,
    isPresentation,
    isSpreadsheet,
    isWord,
    comicPage: pagination.comicPage,
    setComicPage: pagination.setComicPage,
    contentRef,
    columnsRef,
    onCloseSidebarAndRestoreFocus: closeSidebarAndRestoreFocus,
  });

  const { isScrolling: autoScrollActive, toggleScroll: onToggleAutoScroll } =
    useAutoScroll(contentRef);

  const selection = useReaderSelection({
    columnsRef,
    contentRef,
    savedSelectionRef,
    ttsStartPointRef: tts.ttsStartPointRef,
    addHighlight: (...args) => addHighlightRef.current(...args),
    speak: tts.speak,
    speakFromRange: tts.speakFromRange,
    stop: tts.stop,
    chapterIndex: currentChapterIndex >= 0 ? currentChapterIndex : 0,
    chapterId: reader.currentChapter?.id,
    disabled: isPdf,
  });

  const highlightsState = useReaderHighlights({
    bookId: reader.book?.id || "",
    currentChapter: reader.currentChapter,
    chapters: reader.chapters,
    currentChapterExists,
    allowHighlights,
    columnsRef,
    contentRef,
    pendingTextOffsetRef,
    isPdf,
    isCustomStage,
    setPdfJumpPage: session.setPdfJumpPage,
    loadChapter: session.loadChapter,
    onCloseSidebarAndRestoreFocus: closeSidebarAndRestoreFocus,
    htmlContent: reader.htmlContent,
    theme: reader.theme,
    effectiveReadingMode: pagination.effectiveReadingMode,
    pageWidth: pagination.pageWidth,
    fontSize: reader.fontSize,
    lineHeight: reader.lineHeight,
    fontFamily: reader.fontFamily,
    proseClass,
    readerBg,
    readingDirection: reader.readingDirection,
    pageFit: reader.pageFit,
    maxWidth: reader.maxWidth,
    sidebarOpen: reader.sidebarOpen,
    settingsOpen: reader.settingsOpen,
    pageIndex: reader.pageIndex,
    selectionRange: selection.selectionRange,
    isPlaying: tts.isPlaying,
    isPaused: tts.isPaused,
    scrollLayout: pagination.scrollLayout,
    autoScrollActive,
  });
  addHighlightRef.current = highlightsState.addHighlight;

  const { handleContentClick, scrollToFragment } = useReaderNavigation({
    columnsRef,
    pendingFragmentRef,
    chapters: reader.chapters,
    scrollLayout: pagination.scrollLayout,
    loadChapter: session.loadChapter,
    getPagedScrollMetrics: pagination.getPagedScrollMetrics,
    scrollToPageIndex: pagination.scrollToPageIndex,
    onPagePrev: pagination.handlePagePrev,
    onPageNext: pagination.handlePageNext,
    rtlPaging: pagination.rtlPaging,
    onCenterClick: () => {
      readerActions.setSettingsOpen(false);
      readerActions.setSidebarOpen(false);
    },
    onImageClick: (target) => {
      bookmarks.setActiveImageTarget({
        image_url: target.image_url,
        chapter_id: reader.currentChapter?.id,
        chapter_title: reader.currentChapter?.title,
        x: target.x,
        y: target.y,
      });
    },
  });
  scrollToFragmentRef.current = scrollToFragment;

  useReaderShortcuts({
    sidebarRef,
    sidebarOpen: reader.sidebarOpen,
    setSidebarOpen: readerActions.setSidebarOpen,
    settingsOpen: reader.settingsOpen,
    setSettingsOpen: readerActions.setSettingsOpen,
    searchOpen,
    onCloseSearch: closeSearch,
    onCloseSidebarAndRestoreFocus: closeSidebarAndRestoreFocus,
    onRestoreFocus: restoreFocus,
    selectionRange: selection.selectionRange,
    setSelectionRange: selection.setSelectionRange,
    scrollLayout: pagination.scrollLayout,
    isCustomStage,
    isComicFormat,
    rtlPaging: pagination.rtlPaging,
    onPagePrev: pagination.handlePagePrev,
    onPageNext: pagination.handlePageNext,
  });

  const handleReaderBack = () => {
    if (window.history.length > 1) {
      navigate(-1);
    } else {
      navigate("/");
    }
  };

  const handleDocumentImageClick = useCallback(
    (target: { image_url: string; x?: number; y?: number }) => {
      bookmarks.setActiveImageTarget({
        image_url: target.image_url,
        chapter_id: reader.currentChapter?.id,
        chapter_title: reader.currentChapter?.title,
        x: target.x,
        y: target.y,
      });
    },
    [
      bookmarks.setActiveImageTarget,
      reader.currentChapter?.id,
      reader.currentChapter?.title,
    ],
  );

  const handlePdfJumpHandled = useCallback(
    () => session.setPdfJumpPage(null),
    [session.setPdfJumpPage],
  );
  const handleDeckJumpHandled = useCallback(
    () => session.setDeckJumpSlide(null),
    [session.setDeckJumpSlide],
  );
  const handleGridJumpHandled = useCallback(
    () => session.setGridJumpSheet(null),
    [session.setGridJumpSheet],
  );
  const handleWordJumpHandled = useCallback(
    () => session.setWordJumpSection(null),
    [session.setWordJumpSection],
  );

  const handleOpenQuoteCard = (text?: string, imageUrl?: string) => {
    setQuoteModalText(text || "");
    setQuoteModalImageUrl(imageUrl);
    setQuoteModalOpen(true);
  };

  const handleSidebarSelectChapter = (chapter: Chapter) => {
    if (isPresentation || isSpreadsheet || isWord) {
      if (isWord) {
        const match = chapter.content_path?.match(
          /^(?:docx|doc|odt|rtf)-section:(\d+)/i,
        );
        const indexNum = match
          ? Number.parseInt(match[1], 10) + 1
          : chapter.chapter_index + 1;
        if (Number.isFinite(indexNum) && indexNum >= 1) {
          session.setWordJumpSection(indexNum);
        }
      } else {
        const prefix = isPresentation ? "slide:" : "sheet:";
        const indexNum = chapter.content_path?.startsWith(prefix)
          ? Number.parseInt(chapter.content_path.slice(6), 10) + 1
          : chapter.chapter_index + 1;
        if (Number.isFinite(indexNum) && indexNum >= 1) {
          if (isPresentation) session.setDeckJumpSlide(indexNum);
          else session.setGridJumpSheet(indexNum);
        }
      }
      closeSidebarAndRestoreFocus();
      return;
    }
    pendingTextOffsetRef.current = null;
    void session.loadChapter(chapter);
    closeSidebarAndRestoreFocus();
  };

  const handleSearchResultSelect = (res: SearchSnippet) => {
    const ch = reader.chapters.find(
      (c) =>
        c.id === res.chapter_id ||
        (res.chapter_index !== undefined &&
          c.chapter_index === res.chapter_index) ||
        c.id.endsWith(`:${res.chapter_index}`) ||
        (res.chapter_title && c.title === res.chapter_title),
    );
    if (ch) {
      if (reader.currentChapter?.id === ch.id) {
        const container = columnsRef.current || contentRef.current;
        if (container) scrollToSearchMatch(container, searchQuery, res.snippet);
      } else {
        pendingSearchMatchRef.current = {
          query: searchQuery,
          snippet: res.snippet,
        };
        void session.loadChapter(ch);
      }
    }
    closeSearch();
  };

  useEffect(() => {
    if (
      reader.loading ||
      !reader.book ||
      appliedInitialChapterRef.current ||
      initialChapterIndexParam === null ||
      reader.chapters.length === 0
    ) {
      return;
    }
    const idx = parseInt(initialChapterIndexParam, 10);
    if (!Number.isFinite(idx) || idx < 0) return;
    const match =
      reader.chapters.find((c) => c.chapter_index === idx) ||
      reader.chapters[Math.min(idx, reader.chapters.length - 1)];
    if (match && match.id !== reader.currentChapter?.id) {
      appliedInitialChapterRef.current = true;
      void session.loadChapter(match);
    } else {
      appliedInitialChapterRef.current = true;
    }
  }, [
    reader.loading,
    reader.book,
    initialChapterIndexParam,
    reader.chapters,
    reader.currentChapter?.id,
    session.loadChapter,
  ]);

  const documentStageProps = useMemo(
    () => ({
      pdfInitialPage: session.pdfInitialPage,
      pdfJumpPage: session.pdfJumpPage,
      onPdfJumpHandled: handlePdfJumpHandled,
      onPdfOutlinesLoaded: session.setPdfOutlines,
      onPdfPageChange: (page: number, total: number) => {
        session.setPdfCurrentPage(page);
        sync.handlePdfPageChange(page, total);
      },
      allowHighlights: allowHighlights && currentChapterExists,
      highlights: highlightsState.highlights,
      onCreatePdfHighlight: (
        text: string,
        pageNumber: number,
        color: string,
        note?: string,
        isShared?: boolean,
      ) =>
        void highlightsState.addHighlight(
          text,
          pageNumber,
          pageNumber,
          color,
          `pdf:page=${pageNumber}`,
          note,
          isShared,
        ),
      onOpenQuoteCard: (text: string) => handleOpenQuoteCard(text),
      ttsSupported: tts.isSupported && allowTTS,
      onPdfReadSelection: (text: string, range: Range | null) =>
        tts.speakFromRange(range, "selection", text),
      onPdfReadFromHere: (text: string, range: Range | null) =>
        tts.speakFromRange(range, "fromRange", text),
      deckInitialSlide: session.deckInitialSlide,
      deckJumpSlide: session.deckJumpSlide,
      onDeckJumpHandled: handleDeckJumpHandled,
      onDeckSlideChange: sync.handleDeckSlideChange,
      gridInitialSheet: session.gridInitialSheet,
      gridJumpSheet: session.gridJumpSheet,
      onGridJumpHandled: handleGridJumpHandled,
      onGridSheetChange: sync.handleGridSheetChange,
      wordInitialSection: session.wordInitialSection,
      wordJumpSection: session.wordJumpSection,
      onWordJumpHandled: handleWordJumpHandled,
      onWordSectionChange: sync.handleWordSectionChange,
      onDocumentImageClick: handleDocumentImageClick,
      audiobookChapters: audiobookChapters ?? undefined,
      audioInitialTime:
        initialTimeParam !== null && Number.isFinite(parseFloat(initialTimeParam))
          ? parseFloat(initialTimeParam)
          : pendingFragmentRef.current?.startsWith("audio:")
            ? parseFloat(pendingFragmentRef.current.slice(6))
            : 0,
      audioSeekTime: bookmarks.audioSeekTime,
      onAudioBookmarksChange: bookmarks.setAudioBookmarks,
      onRegisterAudioDeleteBookmark: (fn: (id: string) => void) => {
        bookmarks.audioDeleteBookmarkRef.current = fn;
      },
      onAudioTimeUpdate: (sec: number) => {
        lastAudioTimeRef.current = sec;
        sync.handleAudioTimeUpdate(sec);
      },
      etaMinutes: readerETA?.eta_minutes,
    }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [
      session.pdfInitialPage,
      session.pdfJumpPage,
      handlePdfJumpHandled,
      allowHighlights,
      currentChapterExists,
      highlightsState.highlights,
      tts.isSupported,
      allowTTS,
      session.deckInitialSlide,
      session.deckJumpSlide,
      handleDeckJumpHandled,
      session.gridInitialSheet,
      session.gridJumpSheet,
      handleGridJumpHandled,
      session.wordInitialSection,
      session.wordJumpSection,
      handleWordJumpHandled,
      handleDocumentImageClick,
      audiobookChapters,
      initialTimeParam,
      bookmarks.audioSeekTime,
      readerETA?.eta_minutes,
    ],
  );

  if (reader.loading) {
    return (
      <div className="flex h-screen items-center justify-center bg-base-100 text-base-content">
        <span className="loading loading-spinner loading-lg text-primary"></span>
      </div>
    );
  }

  if (!reader.book) {
    return <NotFoundView type="book" onGoBack={handleReaderBack} />;
  }

  const parsedInitialTime =
    initialTimeParam !== null ? parseFloat(initialTimeParam) : NaN;
  const audioInitialTime = Number.isFinite(parsedInitialTime)
    ? parsedInitialTime
    : pendingFragmentRef.current?.startsWith("audio:")
      ? parseFloat(pendingFragmentRef.current.slice(6))
      : 0;
  const selectedText =
    savedSelectionRef.current?.selectedText ||
    (selection.selectionRange
      ? extractRangeText(selection.selectionRange)
      : "") ||
    window.getSelection()?.toString() ||
    "";

  return (
    <div
      className={`reader-ui reader-theme-${reader.theme} drawer h-screen overflow-hidden ${readerBg}`}
    >
      <input
        id="reader-drawer"
        type="checkbox"
        className="drawer-toggle"
        checked={reader.sidebarOpen}
        aria-label={t("common.toggle_sidebar", "Toggle sidebar")}
        onChange={(e) => readerActions.setSidebarOpen(e.target.checked)}
      />

      <div className="drawer-content flex flex-col h-screen overflow-hidden relative">
        <ReaderTopBar
          t={t}
          title={
            reader.currentChapter?.title || t("reader.reading", "Reading")
          }
          headerBg={headerBg}
          canGoPrev={canGoPrev}
          canGoNext={canGoNext}
          settingsOpen={reader.settingsOpen}
          theme={reader.theme}
          fontFamily={reader.fontFamily}
          fontSize={reader.fontSize}
          lineHeight={reader.lineHeight}
          maxWidth={reader.maxWidth}
          effectiveReadingMode={pagination.effectiveReadingMode}
          canUseDoubleMode={pagination.canUseDoubleMode}
          isVisualContent={isVisualContent}
          textAlign={reader.textAlign}
          readingDirection={reader.readingDirection}
          pageFit={reader.pageFit}
          pageAnimation={reader.pageAnimation}
          onPrev={handlePrev}
          onNext={handleNext}
          setSettingsOpen={(open) => {
            if (open) {
              lastFocusedControlRef.current =
                document.activeElement as HTMLElement | null;
            }
            readerActions.setSettingsOpen(open);
            if (!open) restoreFocus();
          }}
          setTheme={readerActions.setTheme}
          setFontFamily={readerActions.setFontFamily}
          setFontSize={readerActions.setFontSize}
          setLineHeight={readerActions.setLineHeight}
          setMaxWidth={readerActions.setMaxWidth}
          setTextAlign={readerActions.setTextAlign}
          setReadingMode={readerActions.setReadingMode}
          setReadingDirection={readerActions.setReadingDirection}
          setPageFit={readerActions.setPageFit}
          setPageAnimation={readerActions.setPageAnimation}
          resetSettings={readerActions.resetSettings}
          ttsSupported={tts.isSupported && allowTTS}
          ttsPlaying={tts.isPlaying}
          ttsPaused={tts.isPaused}
          onTtsPlayPause={tts.handleTtsPlayPause}
          onTtsStop={tts.handleTtsStop}
          ttsVoices={tts.voices}
          ttsSelectedVoice={tts.selectedVoice}
          setTtsSelectedVoice={tts.handleTtsVoiceChange}
          ttsRate={tts.rate}
          setTtsRate={tts.handleTtsRateChange}
          autoScrollActive={autoScrollActive}
          onToggleAutoScroll={onToggleAutoScroll}
          onOpenSearch={
            publicSettings?.enable_in_book_search
              ? () => {
                  lastFocusedControlRef.current =
                    document.activeElement as HTMLElement | null;
                  setSearchOpen(true);
                }
              : undefined
          }
          isAudio={isAudio}
          nextTooltip={nextTooltip}
          isComic={isComicFormat}
          isCustomStage={isCustomStage}
          comicCurrentPage={pagination.comicPage}
          comicTotalPages={pagination.comicTotalPages}
          onComicPageJump={pagination.setComicPage}
          activeImageTarget={bookmarks.effectiveActiveImageTarget}
          onSaveImageBookmark={bookmarks.handleSaveImageBookmark}
          onOpenQuoteCard={handleOpenQuoteCard}
          onCloseImageTarget={() => bookmarks.setActiveImageTarget(null)}
        />

        <ReaderStage
          t={t}
          book={reader.book}
          bookId={book_id || ""}
          fileId={activeFile?.id || file_id}
          currentChapter={reader.currentChapter}
          htmlContent={reader.htmlContent}
          rawUrl={session.offlineRawUrl || rawFileUrl}
          theme={reader.theme}
          proseClass={proseClass}
          linkColor={linkColor}
          linkColorHover={linkColorHover}
          fontSize={reader.fontSize}
          fontFamily={reader.fontFamily}
          lineHeight={reader.lineHeight}
          maxWidth={reader.maxWidth}
          textAlign={reader.textAlign}
          effectiveReadingMode={pagination.effectiveReadingMode}
          readingDirection={reader.readingDirection}
          pageWidth={pagination.pageWidth}
          scrollLayout={pagination.scrollLayout}
          rtlPaging={pagination.rtlPaging}
          isCustomStage={isCustomStage}
          isComicFormat={isComicFormat}
          isVisualContent={isVisualContent}
          isPdf={isPdf}
          isPresentation={isPresentation}
          isSpreadsheet={isSpreadsheet}
          isWord={isWord}
          isAudio={isAudio}
          settingsOpen={reader.settingsOpen}
          contentRef={contentRef}
          pageFrameRef={pageFrameRef}
          columnsRef={columnsRef}
          pendingLandingRef={pendingLandingRef}
          onDismissSettings={() => readerActions.setSettingsOpen(false)}
          onContentClickCapture={bookmarks.handleContentClickCapture}
          onContentClick={handleContentClick}
          onScroll={sync.handleScroll}
          onImageTargetClick={bookmarks.setActiveImageTarget}
          canGoPrev={canGoPrev}
          canGoNext={canGoNext}
          onPrevChapter={handlePrev}
          onNextChapter={handleNext}
          onPagePrev={pagination.handlePagePrev}
          onPageNext={pagination.handlePageNext}
          comicPage={pagination.comicPage}
          comicTotalPages={pagination.comicTotalPages}
          comicStep={pagination.comicStep}
          onComicPageChange={pagination.setComicPage}
          onComicTotalPagesChange={pagination.setComicTotalPages}
          onComicPagePrev={pagination.handleComicPagePrev}
          onComicPageNext={pagination.handleComicPageNext}
          documentStageProps={documentStageProps}
          nextInReadList={nextInReadList}
          nextInSeries={nextInSeries}
          onGoToNextInReadList={goToNextInReadList}
          onGoToNextInSeries={goToNextInSeries}
          etaMinutes={readerETA?.eta_minutes}
        />
      </div>

      <ReaderSidebar
        t={t}
        book={reader.book}
        chapters={reader.chapters}
        currentChapter={reader.currentChapter}
        sidebarBg={sidebarBg}
        sidebarRef={sidebarRef}
        onClose={closeSidebarAndRestoreFocus}
        onBack={handleReaderBack}
        onGoToBookDetail={() => navigate(`/books/${book_id}`)}
        onSelectChapter={handleSidebarSelectChapter}
        highlights={allowHighlights ? highlightsState.highlights : undefined}
        onUpdateHighlight={
          allowHighlights
            ? (id, color, note, isShared) =>
                void highlightsState.updateHighlight(id, color, note, isShared)
            : undefined
        }
        onDeleteHighlight={
          allowHighlights
            ? (id) => void highlightsState.removeHighlight(id)
            : undefined
        }
        onSelectHighlight={highlightsState.handleSelectHighlight}
        isAudio={isAudio}
        audioBookmarks={bookmarks.audioBookmarks}
        onSelectAudioBookmark={bookmarks.handleSelectAudioBookmark}
        onDeleteAudioBookmark={bookmarks.handleDeleteAudioBookmark}
        isVisualContent={isVisualContent}
        imageBookmarks={bookmarks.imageBookmarks}
        onSelectImageBookmark={bookmarks.handleSelectImageBookmark}
        onDeleteImageBookmark={bookmarks.handleDeleteImageBookmark}
        isPdf={isPdf}
        pdfOutlines={session.pdfOutlines}
        pdfCurrentPage={session.pdfCurrentPage}
        onSelectPdfPage={(p) => {
          session.setPdfJumpPage(p);
          closeSidebarAndRestoreFocus();
        }}
        onOpenQuoteCard={handleOpenQuoteCard}
        nextInSeries={seriesContext?.next}
        nextInReadList={readListNext?.has_next ? readListNext.book : undefined}
        onGoToNextInSeries={goToNextInSeries}
        onGoToNextInReadList={goToNextInReadList}
      />

      <ReaderOverlays
        t={t}
        book={reader.book}
        bookId={book_id}
        currentChapter={reader.currentChapter}
        selectionRange={selection.selectionRange}
        toolbarPos={selection.toolbarPos}
        ttsSupported={tts.isSupported && allowTTS}
        selectedText={selectedText}
        allowHighlights={allowHighlights}
        onReadSelection={selection.handleReadSelection}
        onReadFromHere={selection.handleReadFromHere}
        onCopyText={selection.handleCopyText}
        onHighlight={selection.handleHighlight}
        quoteModalOpen={quoteModalOpen}
        quoteModalText={quoteModalText}
        quoteModalImageUrl={quoteModalImageUrl}
        onOpenQuoteCard={handleOpenQuoteCard}
        onCloseQuoteModal={() => {
          setQuoteModalOpen(false);
          setQuoteModalImageUrl(undefined);
        }}
        searchOpen={searchOpen}
        searchQuery={searchQuery}
        setSearchQuery={setSearchQuery}
        searchResults={searchResults}
        setSearchResults={setSearchResults}
        searchSearched={searchSearched}
        setSearchSearched={setSearchSearched}
        onCloseSearch={closeSearch}
        onSelectSearchResult={handleSearchResultSelect}
      />

      {book_id && (
        <ReaderReadAlongBar
          bookId={book_id}
          fileId={activeFile?.id || file_id}
          chapterId={reader.currentChapter?.id}
          chapterIndex={Math.max(0, currentChapterIndex)}
          totalChapters={reader.chapters.length}
          isAudioMode={isAudio}
          audioChapters={audiobookChapters ?? undefined}
          currentAudioTimeSec={lastAudioTimeRef.current || audioInitialTime}
          hasSmilCapable={!isAudio && !isPdf && !isComicFormat && !isPresentation && !isSpreadsheet && !isWord}
          htmlContent={reader.htmlContent}
          contentRef={contentRef}
          columnsRef={columnsRef}
          initialOpen={initialReadAlong}
          onSelectChapterIndex={(idx) => {
            const target = reader.chapters[idx];
            if (target) void session.loadChapter(target);
          }}
        />
      )}
    </div>
  );
};

export const ReaderWorkspace = () => {
  const { book_id } = useParams<{ book_id: string }>();
  return <ReaderWorkspaceInner key={book_id} />;
};
