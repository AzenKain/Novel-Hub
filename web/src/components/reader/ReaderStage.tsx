import React from "react";

import { READER_CONTENT_MEASURE, READER_PAGE_GAP } from "@/constants";
import type { ReaderStageProps } from "@/types";
import { ReaderContent } from "./ReaderContent";
import { ReaderDocumentStage } from "./ReaderDocumentStage";
import { ReaderNextBookCard } from "./ReaderNextBookCard";
import { ReaderPageControls } from "./ReaderPageControls";

const ComicReader = React.lazy(() =>
  import("./ComicReader").then((m) => ({
    default: m.ComicReader,
  })),
);

/**
 * Main reader viewport wrapper that computes layout CSS variables, routes between
 * custom document stages (PDF/Deck/Grid/Audio), comic strips/pages, and reflowable HTML,
 * and displays navigation controls and next-book handoff cards.
 */
export const ReaderStage: React.FC<ReaderStageProps> = ({
  t,
  book,
  bookId,
  fileId,
  currentChapter,
  htmlContent,
  rawUrl,
  theme,
  proseClass,
  linkColor,
  linkColorHover,
  fontSize,
  fontFamily,
  lineHeight,
  maxWidth,
  textAlign,
  effectiveReadingMode,
  readingDirection,
  pageWidth,
  scrollLayout,
  rtlPaging,
  isCustomStage,
  isComicFormat,
  isVisualContent,
  isPdf,
  isPresentation,
  isSpreadsheet,
  isWord,
  isAudio,
  settingsOpen,
  contentRef,
  pageFrameRef,
  columnsRef,
  pendingLandingRef,
  onDismissSettings,
  onContentClickCapture,
  onContentClick,
  onScroll,
  onImageTargetClick,
  canGoPrev,
  canGoNext,
  onPrevChapter,
  onNextChapter,
  onPagePrev,
  onPageNext,
  comicPage,
  comicTotalPages,
  comicStep,
  onComicPageChange,
  onComicTotalPagesChange,
  onComicPagePrev,
  onComicPageNext,
  documentStageProps,
  nextInReadList,
  nextInSeries,
  onGoToNextInReadList,
  onGoToNextInSeries,
  etaMinutes,
}) => {
  const viewportOverflowClass = isCustomStage
    ? "overflow-hidden flex flex-col p-0"
    : effectiveReadingMode === "webtoon"
      ? "overflow-y-auto p-0"
      : scrollLayout
        ? "overflow-y-auto pt-6 pb-24 px-4 sm:px-8"
        : isComicFormat
          ? "overflow-hidden flex flex-col p-0"
          : "overflow-hidden flex flex-col pt-4 pb-6 px-4 sm:px-20";

  const frameSizeClass = isCustomStage
    ? "h-full flex-1 min-h-0 flex flex-col"
    : scrollLayout
      ? "h-auto"
      : "flex-1 min-h-0 flex flex-col";

  const frameMaxWidth =
    isCustomStage || effectiveReadingMode === "webtoon" || isVisualContent
      ? "100%"
      : maxWidth >= 1600
        ? "100%"
        : `${maxWidth}px`;

  return (
    <main
      id="main-content"
      ref={contentRef}
      className={`flex-1 min-h-0 ${viewportOverflowClass} relative`}
      onClick={() => {
        if (settingsOpen) onDismissSettings();
      }}
      onClickCapture={onContentClickCapture}
      onScroll={onScroll}
    >
      <div
        ref={pageFrameRef}
        data-align={textAlign}
        className={`w-full mx-auto ${frameSizeClass}`}
        style={
          {
            maxWidth: frameMaxWidth,
            fontSize: `${fontSize}px`,
            lineHeight,
            "--reader-font-family": fontFamily,
            "--reader-text-align":
              textAlign === "original" ? undefined : textAlign,
            "--reader-link-color": linkColor,
            "--reader-link-color-hover": linkColorHover,
            "--reader-page-gap": `${READER_PAGE_GAP}px`,
            "--reader-page-width":
              pageWidth > 0 ? `${pageWidth}px` : undefined,
            "--reader-page-height": "calc(100vh - 100px)",
            "--reader-line-height": lineHeight,
            "--reader-content-measure": `${READER_CONTENT_MEASURE}ch`,
          } as React.CSSProperties
        }
      >
        {isCustomStage ? (
          <ReaderDocumentStage
            t={t}
            book={book}
            bookId={bookId}
            fileId={fileId}
            rawUrl={rawUrl}
            theme={theme}
            isPdf={isPdf}
            isPresentation={isPresentation}
            isSpreadsheet={isSpreadsheet}
            isWord={isWord}
            isAudio={isAudio}
            {...documentStageProps}
          />
        ) : htmlContent && isComicFormat ? (
          <React.Suspense
            fallback={
              <div className="flex-1 flex items-center justify-center opacity-70">
                <span className="loading loading-spinner loading-md text-primary" />
              </div>
            }
          >
            <ComicReader
              htmlContent={htmlContent}
              onContentClick={onContentClick}
              onImageClick={(target) => {
                onImageTargetClick({
                  ...target,
                  chapter_id: currentChapter?.id,
                  chapter_title: currentChapter?.title,
                });
              }}
              onPrevChapter={canGoPrev ? () => onPrevChapter(true) : undefined}
              onNextChapter={canGoNext ? onNextChapter : undefined}
              canGoPrevChapter={canGoPrev}
              canGoNextChapter={canGoNext}
              initialLanding={pendingLandingRef.current}
              currentPage={comicPage}
              onPageChange={onComicPageChange}
              onTotalPagesChange={onComicTotalPagesChange}
            />
          </React.Suspense>
        ) : htmlContent ? (
          <ReaderContent
            htmlContent={htmlContent}
            proseClass={proseClass}
            textAlign={textAlign}
            effectiveReadingMode={effectiveReadingMode}
            readingDirection={readingDirection}
            pageWidth={pageWidth}
            columnsRef={columnsRef}
            onContentClick={onContentClick}
          />
        ) : (
          <div className="flex justify-center items-center h-64 opacity-50">
            {t("common.loading", "Loading content...")}
          </div>
        )}

        {!isCustomStage && scrollLayout && (
          <ReaderNextBookCard
            t={t}
            nextInReadList={nextInReadList}
            nextInSeries={nextInSeries}
            onGoToNextInReadList={onGoToNextInReadList}
            onGoToNextInSeries={onGoToNextInSeries}
          />
        )}

        {!isCustomStage &&
          scrollLayout &&
          effectiveReadingMode !== "webtoon" &&
          !isVisualContent && (
            <ReaderPageControls
              t={t}
              mode="footer"
              canGoPrev={canGoPrev}
              canGoNext={canGoNext}
              onPrev={onPrevChapter}
              onNext={onNextChapter}
            />
          )}

        {!isCustomStage &&
          scrollLayout &&
          etaMinutes !== undefined &&
          etaMinutes > 0 && (
            <p className="text-center text-xs text-(--reader-ui-muted) mt-2">
              {t("reader.eta_left", "~{{minutes}} min left", {
                minutes: Math.max(1, etaMinutes),
              })}
            </p>
          )}
      </div>

      {!isCustomStage && !scrollLayout && htmlContent && (
        <ReaderPageControls
          t={t}
          mode="floating"
          canGoPrev={isComicFormat ? comicPage > 0 || canGoPrev : true}
          canGoNext={
            isComicFormat
              ? comicPage + comicStep < comicTotalPages || canGoNext
              : true
          }
          onPrev={
            isComicFormat
              ? rtlPaging
                ? onComicPageNext
                : onComicPagePrev
              : onPagePrev
          }
          onNext={
            isComicFormat
              ? rtlPaging
                ? onComicPagePrev
                : onComicPageNext
              : onPageNext
          }
        />
      )}
    </main>
  );
};
