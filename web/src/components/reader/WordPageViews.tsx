import React, { useMemo } from "react";
import type { WordBlock } from "@/types";
import { WordBlockView, type WordThemePalette } from "./WordBlockView";

export interface WordPaperSheetProps {
  pageNumber: number;
  sectionNumber: number;
  sectionIndex: number;
  pageIndexInSection: number;
  isLastInSection: boolean;
  isMultiPageInSection: boolean;
  blocks: WordBlock[];
  headers?: WordBlock[];
  footerBlocks?: WordBlock[];
  printedPage: string;
  totalPagesText: string;
  pageWidthPt: number;
  pageHeightPt: number;
  padTopPt: number;
  padRightPt: number;
  padBottomPt: number;
  padLeftPt: number;
  contentWidthPt: number;
  bodySizePt: number;
  bodyFamily?: string;
  effectiveScale: number;
  palette: WordThemePalette;
  searchQuery: string;
  activeMatchIndex: number;
  matchStartOffset: number;
  onPageRef: (pageNumber: number, el: HTMLDivElement | null) => void;
  onJumpAnchor: (anchorId: string) => void;
  onImageClick?: (target: { image_url: string; x?: number; y?: number }) => void;
  onOpenNotes: () => void;
}

export const WordPaperSheet: React.FC<WordPaperSheetProps> = React.memo(
  ({
    pageNumber,
    sectionNumber,
    sectionIndex,
    pageIndexInSection,
    isLastInSection,
    isMultiPageInSection,
    blocks,
    headers,
    footerBlocks,
    printedPage,
    totalPagesText,
    pageWidthPt,
    pageHeightPt,
    padTopPt,
    padRightPt,
    padBottomPt,
    padLeftPt,
    contentWidthPt,
    bodySizePt,
    bodyFamily,
    effectiveScale,
    palette,
    searchQuery,
    activeMatchIndex,
    matchStartOffset,
    onPageRef,
    onJumpAnchor,
    onImageClick,
    onOpenNotes,
  }) => {
    const isSearching = searchQuery.trim().length > 0;

    const wrapperStyle = useMemo<React.CSSProperties | undefined>(() => {
      if (isSearching) return undefined;
      return {
        contentVisibility: "auto",
        containIntrinsicBlockSize: `${Math.round(pageHeightPt * effectiveScale)}pt`,
      };
    }, [isSearching, pageHeightPt, effectiveScale]);

    const sheetStyle = useMemo<React.CSSProperties>(
      () => ({
        width: `${pageWidthPt}pt`,
        minHeight:
          isMultiPageInSection && !isLastInSection
            ? `${pageHeightPt}pt`
            : `${Math.round(pageHeightPt * 0.45)}pt`,
        paddingTop: `${padTopPt}pt`,
        paddingRight: `${padRightPt}pt`,
        paddingBottom: `${padBottomPt}pt`,
        paddingLeft: `${padLeftPt}pt`,
        backgroundColor: palette.paperBg,
        color: palette.text,
        borderColor: palette.border,
        fontFamily: bodyFamily || "var(--reader-font-family, serif)",
        fontSize: `${bodySizePt}pt`,
        zoom: Math.abs(effectiveScale - 1) > 0.005 ? effectiveScale : undefined,
        boxSizing: "border-box",
      }),
      [
        pageWidthPt,
        pageHeightPt,
        isMultiPageInSection,
        isLastInSection,
        padTopPt,
        padRightPt,
        padBottomPt,
        padLeftPt,
        palette,
        bodyFamily,
        bodySizePt,
        effectiveScale,
      ],
    );

    return (
      <div
        ref={(el) => onPageRef(pageNumber, el)}
        data-testid={`word-page-${pageNumber}`}
        data-word-page={pageNumber}
        style={wrapperStyle}
        className="relative w-fit max-w-full flex justify-center"
      >
        <article
          data-testid={`word-paper-${sectionNumber}-${pageIndexInSection + 1}`}
          className="rounded-sm shadow-md border flex flex-col"
          style={sheetStyle}
        >
          {headers && headers.length > 0 && pageIndexInSection === 0 && (
            <header
              className="mb-3 pb-1.5 border-b text-[0.85em] opacity-70"
              style={{ borderColor: palette.border }}
            >
              <WordBlockView
                blocks={headers}
                sectionIndex={sectionIndex}
                contentWidthPt={contentWidthPt}
                bodySizePt={bodySizePt}
                viewMode="paper"
                palette={palette}
                searchQuery=""
                activeMatchIndex={-1}
                onJumpAnchor={onJumpAnchor}
                onImageClick={onImageClick}
                onSelectNote={onOpenNotes}
              />
            </header>
          )}

          <div className="flex-1" data-word-tts-surface="true">
            <WordBlockView
              blocks={blocks}
              sectionIndex={sectionIndex}
              contentWidthPt={contentWidthPt}
              bodySizePt={bodySizePt}
              viewMode="paper"
              palette={palette}
              searchQuery={searchQuery}
              activeMatchIndex={activeMatchIndex}
              matchStartOffset={matchStartOffset}
              onJumpAnchor={onJumpAnchor}
              onImageClick={onImageClick}
              onSelectNote={onOpenNotes}
            />
          </div>

          {footerBlocks && footerBlocks.length > 0 && (
            <footer className="mt-auto pt-4 text-[0.88em] opacity-70">
              <WordBlockView
                blocks={footerBlocks}
                sectionIndex={sectionIndex}
                contentWidthPt={contentWidthPt}
                bodySizePt={bodySizePt}
                viewMode="paper"
                palette={palette}
                searchQuery=""
                activeMatchIndex={-1}
                pageNumberText={printedPage}
                totalPagesText={totalPagesText}
                onJumpAnchor={onJumpAnchor}
                onImageClick={onImageClick}
                onSelectNote={onOpenNotes}
              />
            </footer>
          )}
        </article>
      </div>
    );
  },
);

export interface WordFlowSectionProps {
  sectionNumber: number;
  sectionIndex: number;
  blocks: WordBlock[];
  contentWidthPt: number;
  bodySizePt: number;
  bodyFamily?: string;
  zoom: number;
  palette: WordThemePalette;
  searchQuery: string;
  activeMatchIndex: number;
  matchStartOffset: number;
  onSectionRef: (sectionNumber: number, el: HTMLElement | null) => void;
  onJumpAnchor: (anchorId: string) => void;
  onImageClick?: (target: { image_url: string; x?: number; y?: number }) => void;
  onOpenNotes: () => void;
}

export const WordFlowSection: React.FC<WordFlowSectionProps> = React.memo(
  ({
    sectionNumber,
    sectionIndex,
    blocks,
    contentWidthPt,
    bodySizePt,
    bodyFamily,
    zoom,
    palette,
    searchQuery,
    activeMatchIndex,
    matchStartOffset,
    onSectionRef,
    onJumpAnchor,
    onImageClick,
    onOpenNotes,
  }) => {
    const isSearching = searchQuery.trim().length > 0;

    const sectionStyle = useMemo<React.CSSProperties>(
      () => ({
        backgroundColor: palette.paperBg,
        borderColor: palette.border,
        fontFamily: bodyFamily || "var(--reader-font-family, serif)",
        fontSize: `${(bodySizePt * Math.max(0.85, Math.min(1.4, zoom))).toFixed(2)}pt`,
        ...(isSearching
          ? {}
          : {
              contentVisibility: "auto",
              containIntrinsicBlockSize: "640px",
            }),
      }),
      [palette, bodyFamily, bodySizePt, zoom, isSearching],
    );

    return (
      <section
        ref={(el) => onSectionRef(sectionNumber, el)}
        data-testid={`word-flow-section-${sectionNumber}`}
        data-word-tts-surface="true"
        className="w-full max-w-3xl rounded-xl shadow-sm border px-4 sm:px-8 py-5 sm:py-7"
        style={sectionStyle}
      >
        <WordBlockView
          blocks={blocks}
          sectionIndex={sectionIndex}
          contentWidthPt={contentWidthPt}
          bodySizePt={bodySizePt}
          viewMode="flow"
          palette={palette}
          searchQuery={searchQuery}
          activeMatchIndex={activeMatchIndex}
          matchStartOffset={matchStartOffset}
          onJumpAnchor={onJumpAnchor}
          onImageClick={onImageClick}
          onSelectNote={onOpenNotes}
        />
      </section>
    );
  },
);
