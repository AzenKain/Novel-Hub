import type React from "react";
import type { TFunction } from "i18next";

import type {
  PageAnimation,
  PageFit,
  ReaderTheme,
  ReadingDirection,
  ReadingMode,
  TextAlignment,
} from "@/stores";
import type {
  ActiveImageTarget,
  AudioBookmark,
  AudiobookChapter,
  Book,
  BookFile,
  Chapter,
  Highlight,
  NextInSeries,
  PdfOutlineItem,
} from "@/types";

export interface ReaderFormatFlags {
  activeFile?: BookFile;
  isComicFormat: boolean;
  isVisualContent: boolean;
  isPdf: boolean;
  isAudio: boolean;
  isPdfAudio: boolean;
  isPresentation: boolean;
  isSpreadsheet: boolean;
  isWord: boolean;
  isCustomStage: boolean;
  rawFileUrl: string;
}

export interface UseReaderSessionArgs {
  bookId?: string;
  fileId?: string;
  startOver: boolean;
  user: unknown;
  book: Book | null;
  chapters: Chapter[];
  htmlContent: string;
  siteTitle?: string;
  formatFlags: ReaderFormatFlags;
  scrollLayout: boolean;
  contentRef: React.RefObject<HTMLDivElement | null>;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  pendingFragmentRef: React.RefObject<string | null>;
  pendingTextOffsetRef: React.RefObject<number | null>;
  pendingSearchMatchRef: React.RefObject<{
    query: string;
    snippet?: string;
  } | null>;
  scrollToPageIndex: (targetIndex: number, instant?: boolean) => void;
  scrollToFragmentRef: React.RefObject<(fragment: string) => void>;
  setBook: (book: Book | null) => void;
  setChapters: (chapters: Chapter[]) => void;
  setCurrentChapter: (chapter: Chapter | null) => void;
  setHtmlContent: (html: string) => void;
  setLoading: (loading: boolean) => void;
  resetStore: () => void;
  stopTtsForChapterLoad: () => void;
  cancelTtsAutoContinue: () => void;
  onResetSyncTrackers: () => void;
}

export interface UseReaderBookmarksArgs {
  bookId?: string;
  htmlContent: string;
  currentChapter: Chapter | null;
  chapters: Chapter[];
  loadChapter: (chapter: Chapter) => void | Promise<void>;
  isComicFormat: boolean;
  isVisualContent: boolean;
  isPresentation: boolean;
  isSpreadsheet: boolean;
  isWord?: boolean;
  comicPage: number;
  setComicPage: (page: number) => void;
  contentRef: React.RefObject<HTMLDivElement | null>;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  onCloseSidebarAndRestoreFocus: () => void;
}

export interface UseReaderPaginationArgs {
  contentRef: React.RefObject<HTMLDivElement | null>;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  pageFrameRef: React.RefObject<HTMLDivElement | null>;
  pendingLandingRef: React.RefObject<string | null>;
  htmlContent: string;
  maxWidth: number;
  readingMode: ReadingMode;
  readingDirection: ReadingDirection;
  isVisualContent: boolean;
  pageAnimation: PageAnimation;
  pageIndex: number;
  pageFrameWidth: number;
  setPageIndex: (index: number) => void;
  setPageFrameWidth: (width: number) => void;
  canGoPrev: boolean;
  canGoNext: boolean;
  onChapterNext: () => void;
  onChapterPrev: () => void;
}

export interface UseReaderTTSArgs {
  columnsRef: React.RefObject<HTMLDivElement | null>;
  contentRef: React.RefObject<HTMLDivElement | null>;
  htmlContent: string;
  ttsVoiceName: string | null;
  ttsRate: number;
  setTtsVoiceName: (voiceName: string | null) => void;
  setTtsRate: (rate: number) => void;
  canGoNext: boolean;
  onAutoAdvanceChapter: () => void;
}

export interface UseReaderHighlightsArgs {
  bookId: string;
  currentChapter: Chapter | null;
  chapters: Chapter[];
  currentChapterExists: boolean;
  allowHighlights: boolean;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  contentRef: React.RefObject<HTMLDivElement | null>;
  pendingTextOffsetRef: React.RefObject<number | null>;
  isPdf: boolean;
  isCustomStage?: boolean;
  setPdfJumpPage: (page: number | null) => void;
  loadChapter: (chapter: Chapter) => void | Promise<void>;
  onCloseSidebarAndRestoreFocus: () => void;
  htmlContent: string;
  theme: ReaderTheme;
  effectiveReadingMode: ReadingMode;
  pageWidth: number;
  fontSize: number;
  lineHeight: number;
  fontFamily: string;
  proseClass: string;
  readerBg: string;
  readingDirection: ReadingDirection;
  pageFit: PageFit;
  maxWidth: number;
  sidebarOpen: boolean;
  settingsOpen: boolean;
  pageIndex: number;
  selectionRange: Range | null;
  isPlaying: boolean;
  isPaused: boolean;
  scrollLayout: boolean;
  autoScrollActive: boolean;
}

export interface InitialRestoreResult {
  targetChapter: Chapter;
  locationCfi?: string;
  pdfInitialPage: number;
  deckInitialSlide: number;
  gridInitialSheet?: number;
  wordInitialSection?: number;
}

export interface UseReaderSyncArgs {
  bookId?: string;
  fileId?: string;
  activeFile?: BookFile;
  user: unknown;
  book: Book | null;
  chapters: Chapter[];
  currentChapter: Chapter | null;
  scrollLayout: boolean;
  effectiveReadingMode: ReadingMode;
  pageIndex: number;
  contentRef: React.RefObject<HTMLDivElement | null>;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  pendingFragmentRef: React.RefObject<string | null>;
  getLocationFraction: () => number;
}

export interface ReaderNextBookCardProps {
  t: TFunction;
  nextInReadList?: Book;
  nextInSeries?: NextInSeries;
  onGoToNextInReadList: () => void;
  onGoToNextInSeries: () => void;
}

export interface ReaderDocumentStageProps {
  t: TFunction;
  book: Book;
  bookId: string;
  fileId?: string;
  rawUrl: string;
  theme: ReaderTheme;
  isPdf: boolean;
  isPresentation: boolean;
  isSpreadsheet: boolean;
  isWord: boolean;
  isAudio: boolean;
  pdfInitialPage: number;
  pdfJumpPage: number | null;
  onPdfJumpHandled: () => void;
  onPdfOutlinesLoaded: (outlines: PdfOutlineItem[]) => void;
  onPdfPageChange: (page: number, totalPages: number) => void;
  allowHighlights: boolean;
  highlights: Highlight[];
  onCreatePdfHighlight: (
    text: string,
    pageNumber: number,
    color: string,
    note?: string,
    isShared?: boolean,
  ) => void;
  onOpenQuoteCard: (text: string) => void;
  ttsSupported?: boolean;
  onPdfReadSelection?: (text: string, range: Range | null) => void;
  onPdfReadFromHere?: (text: string, range: Range | null) => void;
  deckInitialSlide: number;
  deckJumpSlide: number | null;
  onDeckJumpHandled: () => void;
  onDeckSlideChange: (slideNumber: number, totalSlides: number) => void;
  gridInitialSheet?: number;
  gridJumpSheet: number | null;
  onGridJumpHandled: () => void;
  onGridSheetChange: (sheetNumber: number, totalSheets: number) => void;
  wordInitialSection?: number;
  wordJumpSection: number | null;
  onWordJumpHandled: () => void;
  onWordSectionChange: (sectionNumber: number, totalSections: number) => void;
  onDocumentImageClick: (target: {
    image_url: string;
    x?: number;
    y?: number;
  }) => void;
  audiobookChapters?: AudiobookChapter[];
  audioInitialTime: number;
  audioSeekTime: number | null;
  onAudioBookmarksChange: (bookmarks: AudioBookmark[]) => void;
  onRegisterAudioDeleteBookmark: (fn: (id: string) => void) => void;
  onAudioTimeUpdate: (time: number) => void;
  etaMinutes?: number;
}

export interface ReaderStageProps {
  t: TFunction;
  book: Book;
  bookId: string;
  fileId?: string;
  currentChapter: Chapter | null;
  htmlContent: string;
  rawUrl: string;
  theme: ReaderTheme;
  proseClass: string;
  linkColor: string;
  linkColorHover: string;
  fontSize: number;
  fontFamily: string;
  lineHeight: number;
  maxWidth: number;
  textAlign: TextAlignment;
  effectiveReadingMode: ReadingMode;
  readingDirection: ReadingDirection;
  pageWidth: number;
  scrollLayout: boolean;
  rtlPaging: boolean;
  isCustomStage: boolean;
  isComicFormat: boolean;
  isVisualContent: boolean;
  isPdf: boolean;
  isPresentation: boolean;
  isSpreadsheet: boolean;
  isWord: boolean;
  isAudio: boolean;
  settingsOpen: boolean;
  contentRef: React.RefObject<HTMLDivElement | null>;
  pageFrameRef: React.RefObject<HTMLDivElement | null>;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  pendingLandingRef: React.RefObject<string | null>;
  onDismissSettings: () => void;
  onContentClickCapture: (e: React.MouseEvent) => void;
  onContentClick: (e: React.MouseEvent<HTMLDivElement>) => void;
  onScroll: () => void;
  onImageTargetClick: (target: ActiveImageTarget) => void;
  canGoPrev: boolean;
  canGoNext: boolean;
  onPrevChapter: (startAtEnd?: boolean) => void;
  onNextChapter: () => void;
  onPagePrev: () => void;
  onPageNext: () => void;
  comicPage: number;
  comicTotalPages: number;
  comicStep: number;
  onComicPageChange: (page: number) => void;
  onComicTotalPagesChange: (total: number) => void;
  onComicPagePrev: () => void;
  onComicPageNext: () => void;
  documentStageProps: Omit<
    ReaderDocumentStageProps,
    | "t"
    | "book"
    | "bookId"
    | "fileId"
    | "rawUrl"
    | "theme"
    | "isPdf"
    | "isPresentation"
    | "isSpreadsheet"
    | "isWord"
    | "isAudio"
  >;
  nextInReadList?: Book;
  nextInSeries?: NextInSeries;
  onGoToNextInReadList: () => void;
  onGoToNextInSeries: () => void;
  etaMinutes?: number;
}

export interface UseReaderShortcutsArgs {
  sidebarRef: React.RefObject<HTMLElement | null>;
  sidebarOpen: boolean;
  setSidebarOpen: (open: boolean) => void;
  settingsOpen: boolean;
  setSettingsOpen: (open: boolean) => void;
  searchOpen: boolean;
  onCloseSearch: () => void;
  onCloseSidebarAndRestoreFocus: () => void;
  onRestoreFocus: () => void;
  selectionRange: Range | null;
  setSelectionRange: (range: Range | null) => void;
  scrollLayout: boolean;
  isCustomStage: boolean;
  isComicFormat: boolean;
  rtlPaging: boolean;
  onPagePrev: () => void;
  onPageNext: () => void;
}

export interface ReaderOverlaysProps {
  t: TFunction;
  book: Book;
  bookId?: string;
  currentChapter: Chapter | null;
  selectionRange: Range | null;
  toolbarPos: {
    top: number;
    left: number;
    placement: "above" | "below";
  };
  ttsSupported: boolean;
  selectedText: string;
  allowHighlights: boolean;
  onReadSelection: () => void;
  onReadFromHere: () => void;
  onCopyText: () => void;
  onHighlight: (color: string, note?: string, isShared?: boolean) => void;
  quoteModalOpen: boolean;
  quoteModalText: string;
  quoteModalImageUrl?: string;
  onOpenQuoteCard: (text?: string, imageUrl?: string) => void;
  onCloseQuoteModal: () => void;
  searchOpen: boolean;
  searchQuery: string;
  setSearchQuery: (q: string) => void;
  searchResults: import("./book").SearchSnippet[];
  setSearchResults: (results: import("./book").SearchSnippet[]) => void;
  searchSearched: boolean;
  setSearchSearched: (searched: boolean) => void;
  onCloseSearch: () => void;
  onSelectSearchResult: (result: import("./book").SearchSnippet) => void;
}
