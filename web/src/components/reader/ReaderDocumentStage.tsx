import React from "react";

import { API_BASE } from "@/config/api";
import type { ReaderDocumentStageProps } from "@/types";

const AudioPlayer = React.lazy(() =>
  import("./AudioPlayer").then((m) => ({
    default: m.AudioPlayer,
  })),
);

const PdfReader = React.lazy(() =>
  import("./PdfReader").then((m) => ({
    default: m.PdfReader,
  })),
);
const DeckReader = React.lazy(() =>
  import("./DeckReader").then((m) => ({
    default: m.DeckReader,
  })),
);
const GridReader = React.lazy(() =>
  import("./GridReader").then((m) => ({
    default: m.GridReader,
  })),
);
const WordReader = React.lazy(() =>
  import("./WordReader").then((m) => ({
    default: m.WordReader,
  })),
);

const stageSuspenseFallback = (
  <div className="flex-1 flex items-center justify-center opacity-70">
    <span className="loading loading-spinner loading-md text-primary" />
  </div>
);

/**
 * Format-specific stage router for lazy-loaded custom document viewers (PDF, Deck, Grid)
 * and native Audiobook player.
 */
export const ReaderDocumentStage: React.FC<ReaderDocumentStageProps> = ({
  t,
  book,
  bookId,
  fileId,
  rawUrl,
  theme,
  isPdf,
  isPresentation,
  isSpreadsheet,
  isWord,
  isAudio,
  pdfInitialPage,
  pdfJumpPage,
  onPdfJumpHandled,
  onPdfOutlinesLoaded,
  onPdfPageChange,
  allowHighlights,
  highlights,
  onCreatePdfHighlight,
  onOpenQuoteCard,
  ttsSupported,
  onPdfReadSelection,
  onPdfReadFromHere,
  deckInitialSlide,
  deckJumpSlide,
  onDeckJumpHandled,
  onDeckSlideChange,
  gridInitialSheet,
  gridJumpSheet,
  onGridJumpHandled,
  onGridSheetChange,
  wordInitialSection,
  wordJumpSection,
  onWordJumpHandled,
  onWordSectionChange,
  onDocumentImageClick,
  audiobookChapters,
  audioInitialTime,
  audioSeekTime,
  onAudioBookmarksChange,
  onRegisterAudioDeleteBookmark,
  onAudioTimeUpdate,
  etaMinutes,
}) => {
  if (isPdf) {
    return (
      <React.Suspense fallback={stageSuspenseFallback}>
        <PdfReader
          url={rawUrl}
          title={book.title}
          theme={theme}
          initialPage={pdfInitialPage}
          jumpToPage={pdfJumpPage}
          onJumpHandled={onPdfJumpHandled}
          onOutlinesLoaded={onPdfOutlinesLoaded}
          onPageChange={onPdfPageChange}
          allowHighlights={allowHighlights}
          highlights={highlights}
          onCreateHighlight={onCreatePdfHighlight}
          onOpenQuoteCard={onOpenQuoteCard}
          ttsSupported={ttsSupported}
          onReadSelection={onPdfReadSelection}
          onReadFromHere={onPdfReadFromHere}
        />
      </React.Suspense>
    );
  }

  if (isPresentation) {
    return (
      <React.Suspense fallback={stageSuspenseFallback}>
        <DeckReader
          bookId={bookId}
          fileId={fileId}
          title={book.title}
          theme={theme}
          initialSlide={deckInitialSlide}
          jumpToSlide={deckJumpSlide}
          onJumpHandled={onDeckJumpHandled}
          onSlideChange={onDeckSlideChange}
          onImageClick={onDocumentImageClick}
        />
      </React.Suspense>
    );
  }

  if (isSpreadsheet) {
    return (
      <React.Suspense fallback={stageSuspenseFallback}>
        <GridReader
          bookId={bookId}
          fileId={fileId}
          title={book.title}
          theme={theme}
          initialSheet={gridInitialSheet}
          jumpToSheet={gridJumpSheet}
          onJumpHandled={onGridJumpHandled}
          onSheetChange={onGridSheetChange}
          onImageClick={(src) => onDocumentImageClick({ image_url: src })}
        />
      </React.Suspense>
    );
  }

  if (isWord) {
    return (
      <React.Suspense fallback={stageSuspenseFallback}>
        <WordReader
          bookId={bookId}
          fileId={fileId}
          title={book.title}
          theme={theme}
          initialSection={wordInitialSection}
          jumpToSection={wordJumpSection}
          onJumpHandled={onWordJumpHandled}
          onSectionChange={onWordSectionChange}
          onImageClick={onDocumentImageClick}
        />
      </React.Suspense>
    );
  }

  if (isAudio) {
    return (
      <div className="flex-1 w-full h-full">
        <React.Suspense fallback={stageSuspenseFallback}>
          <AudioPlayer
            rawUrl={rawUrl}
            title={book.title}
            author={book.author_name || "Unknown"}
            cover_url={book.cover_url || `${API_BASE}/books/${book.id}/cover`}
            chapters={audiobookChapters?.map((c) => ({
              title: c.title,
              start_sec: c.start_sec,
              end_sec: c.end_sec,
            }))}
            initialTime={audioInitialTime}
            seekToTime={audioSeekTime}
            onBookmarksChange={onAudioBookmarksChange}
            onRegisterDeleteBookmark={onRegisterAudioDeleteBookmark}
            onTimeUpdate={onAudioTimeUpdate}
          />
        </React.Suspense>
        {etaMinutes !== undefined && etaMinutes > 0 && (
          <p className="text-center text-xs text-(--reader-ui-muted) mt-2">
            {t("reader.eta_left", "~{{minutes}} min left", {
              minutes: Math.max(1, etaMinutes),
            })}
          </p>
        )}
      </div>
    );
  }

  return null;
};
