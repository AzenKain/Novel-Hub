// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import type { TFunction } from "i18next";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Book, Chapter } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

vi.mock("./PdfReader", () => ({
  PdfReader: (props: { title: string; initialPage?: number }) => (
    <div data-testid="stub-pdf">{`${props.title}@${props.initialPage}`}</div>
  ),
}));
vi.mock("./DeckReader", () => ({
  DeckReader: (props: { title: string; initialSlide?: number }) => (
    <div data-testid="stub-deck">{`${props.title}@${props.initialSlide}`}</div>
  ),
}));
vi.mock("./GridReader", () => ({
  GridReader: (props: { title: string; initialSheet?: number }) => (
    <div data-testid="stub-grid">{`${props.title}@${props.initialSheet}`}</div>
  ),
}));
vi.mock("./WordReader", () => ({
  WordReader: (props: { title: string; initialSection?: number }) => (
    <div data-testid="stub-word">{`${props.title}@${props.initialSection}`}</div>
  ),
}));
vi.mock("./AudioPlayer", () => ({
  AudioPlayer: (props: { title: string; initialTime?: number }) => (
    <div data-testid="stub-audio">{`${props.title}@${props.initialTime}`}</div>
  ),
}));
vi.mock("./ComicReader", () => ({
  ComicReader: (props: { currentPage?: number }) => (
    <div data-testid="stub-comic">{`comic@${props.currentPage}`}</div>
  ),
}));
vi.mock("./ReaderContent", () => ({
  ReaderContent: (props: { htmlContent: string }) => (
    <div data-testid="stub-html">{props.htmlContent}</div>
  ),
}));

import { ReaderStage } from "./ReaderStage";

const identityT = ((
  key: string,
  fallback?: string | Record<string, unknown>,
  vars?: Record<string, unknown>,
) => {
  if (typeof fallback === "string") {
    if (vars) {
      return Object.entries(vars).reduce(
        (acc, [k, v]) => acc.replace(`{{${k}}}`, String(v)),
        fallback,
      );
    }
    return fallback;
  }
  return key;
}) as unknown as TFunction;

const sampleBook: Book = {
  id: "b1",
  library_id: "lib1",
  title: "Modular Book",
  author_name: "Author",
  status: "ready",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const sampleChapter: Chapter = {
  id: "ch1",
  book_id: "b1",
  chapter_index: 0,
  title: "Chapter 1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

function makeStageProps(
  overrides: Partial<React.ComponentProps<typeof ReaderStage>> = {},
): React.ComponentProps<typeof ReaderStage> {
  return {
    t: identityT,
    book: sampleBook,
    bookId: "b1",
    fileId: "f1",
    currentChapter: sampleChapter,
    htmlContent: "<p>Hello</p>",
    rawUrl: "/api/v1/reader/b1/file",
    theme: "dark",
    proseClass: "prose",
    linkColor: "#fff",
    linkColorHover: "#ccc",
    fontSize: 18,
    fontFamily: "'Lora', serif",
    lineHeight: 1.8,
    maxWidth: 920,
    textAlign: "original",
    effectiveReadingMode: "scroll",
    readingDirection: "ltr",
    pageWidth: 0,
    scrollLayout: true,
    rtlPaging: false,
    isCustomStage: false,
    isComicFormat: false,
    isVisualContent: false,
    isPdf: false,
    isPresentation: false,
    isSpreadsheet: false,
    isWord: false,
    isAudio: false,
    settingsOpen: false,
    contentRef: { current: null },
    pageFrameRef: { current: null },
    columnsRef: { current: null },
    pendingLandingRef: { current: null },
    onDismissSettings: vi.fn(),
    onContentClickCapture: vi.fn(),
    onContentClick: vi.fn(),
    onScroll: vi.fn(),
    onImageTargetClick: vi.fn(),
    canGoPrev: false,
    canGoNext: true,
    onPrevChapter: vi.fn(),
    onNextChapter: vi.fn(),
    onPagePrev: vi.fn(),
    onPageNext: vi.fn(),
    comicPage: 0,
    comicTotalPages: 5,
    comicStep: 1,
    onComicPageChange: vi.fn(),
    onComicTotalPagesChange: vi.fn(),
    onComicPagePrev: vi.fn(),
    onComicPageNext: vi.fn(),
    documentStageProps: {
      pdfInitialPage: 3,
      pdfJumpPage: null,
      onPdfJumpHandled: vi.fn(),
      onPdfOutlinesLoaded: vi.fn(),
      onPdfPageChange: vi.fn(),
      allowHighlights: true,
      highlights: [],
      onCreatePdfHighlight: vi.fn(),
      onOpenQuoteCard: vi.fn(),
      deckInitialSlide: 2,
      deckJumpSlide: null,
      onDeckJumpHandled: vi.fn(),
      onDeckSlideChange: vi.fn(),
      gridInitialSheet: 4,
      gridJumpSheet: null,
      onGridJumpHandled: vi.fn(),
      onGridSheetChange: vi.fn(),
      wordInitialSection: 3,
      wordJumpSection: null,
      onWordJumpHandled: vi.fn(),
      onWordSectionChange: vi.fn(),
      onDocumentImageClick: vi.fn(),
      audioInitialTime: 15,
      audioSeekTime: null,
      onAudioBookmarksChange: vi.fn(),
      onRegisterAudioDeleteBookmark: vi.fn(),
      onAudioTimeUpdate: vi.fn(),
      etaMinutes: 12,
    },
    onGoToNextInReadList: vi.fn(),
    onGoToNextInSeries: vi.fn(),
    etaMinutes: 12,
    ...overrides,
  };
}

describe("ReaderStage format routing", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
  });

  it("routes PDF, Presentation, Spreadsheet, Audio, Comic, and HTML formats to their dedicated stages", async () => {
    // PDF (lazy Suspense resolves asynchronously)
    await act(async () => {
      root.render(
        <ReaderStage {...makeStageProps({ isCustomStage: true, isPdf: true })} />,
      );
    });
    expect(host.querySelector('[data-testid="stub-pdf"]')?.textContent).toBe(
      "Modular Book@3",
    );

    // Presentation
    await act(async () => {
      root.render(
        <ReaderStage
          {...makeStageProps({ isCustomStage: true, isPresentation: true })}
        />,
      );
    });
    expect(host.querySelector('[data-testid="stub-deck"]')?.textContent).toBe(
      "Modular Book@2",
    );

    // Spreadsheet
    await act(async () => {
      root.render(
        <ReaderStage
          {...makeStageProps({ isCustomStage: true, isSpreadsheet: true })}
        />,
      );
    });
    expect(host.querySelector('[data-testid="stub-grid"]')?.textContent).toBe(
      "Modular Book@4",
    );

    // Word Document
    await act(async () => {
      root.render(
        <ReaderStage
          {...makeStageProps({ isCustomStage: true, isWord: true })}
        />,
      );
    });
    expect(host.querySelector('[data-testid="stub-word"]')?.textContent).toBe(
      "Modular Book@3",
    );

    // Audio
    await act(async () => {
      root.render(
        <ReaderStage
          {...makeStageProps({ isCustomStage: true, isAudio: true })}
        />,
      );
    });
    expect(host.querySelector('[data-testid="stub-audio"]')?.textContent).toBe(
      "Modular Book@15",
    );
    expect(host.textContent).toContain("~12 min left");

    // Comic in paged mode with floating controls
    await act(async () => {
      root.render(
        <ReaderStage
          {...makeStageProps({
            isComicFormat: true,
            isVisualContent: true,
            effectiveReadingMode: "single",
            scrollLayout: false,
            comicPage: 2,
          })}
        />,
      );
    });
    expect(host.querySelector('[data-testid="stub-comic"]')?.textContent).toBe(
      "comic@2",
    );
    expect(
      host.querySelector('button[aria-label="Next Page"]'),
    ).not.toBeNull();
  });

  it("renders ReadList / Next-Volume cards and scroll ETA footer in reflowable HTML mode", async () => {
    const onGoToNextInSeries = vi.fn();
    await act(async () => {
      root.render(
        <ReaderStage
          {...makeStageProps({
            nextInSeries: {
              series_id: "s1",
              series_name: "Saga",
              book_id: "b2",
              title: "Volume 2",
              series_index: "2",
            },
            onGoToNextInSeries,
          })}
        />,
      );
    });

    expect(host.querySelector('[data-testid="stub-html"]')?.textContent).toBe(
      "<p>Hello</p>",
    );
    expect(host.textContent).toContain("Volume 2");
    expect(host.textContent).toContain("Saga #2");
    expect(host.textContent).toContain("~12 min left");

    const nextVolBtn = Array.from(host.querySelectorAll("button")).find((btn) =>
      btn.textContent?.includes("Read Next Volume"),
    );
    expect(nextVolBtn).toBeDefined();
    act(() => {
      nextVolBtn?.click();
    });
    expect(onGoToNextInSeries).toHaveBeenCalledTimes(1);
  });
});
