import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  FileText,
  ListTree,
  Maximize2,
  Minimize2,
  Moon,
  ScrollText,
  Search,
  StickyNote,
  Sun,
  X,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import React, { useEffect, useState } from "react";
import type { WordToolbarProps } from "@/types";

export const WordToolbar: React.FC<WordToolbarProps> = ({
  t,
  doc,
  activeSection,
  totalSections,
  viewMode,
  useOriginalPaper,
  zoom,
  fitScale,
  outlineOpen,
  notesOpen,
  isFullscreen,
  hasNotes,
  searchQuery,
  searchMatchIndex,
  searchMatchCount,
  onToggleOutline,
  onToggleNotes,
  onTogglePaperMode,
  onPrevSection,
  onNextSection,
  onSelectSection,
  onChangeViewMode,
  onSearchQueryChange,
  onSearchPrev,
  onSearchNext,
  onZoomIn,
  onZoomOut,
  onZoomFit,
  onToggleFullscreen,
}) => {
  const [sectionInput, setSectionInput] = useState(String(activeSection));
  const [mobileSearchOpen, setMobileSearchOpen] = useState(false);

  useEffect(() => {
    setSectionInput(String(activeSection));
  }, [activeSection]);

  const commitSectionInput = () => {
    const parsed = Number.parseInt(sectionInput, 10);
    if (Number.isFinite(parsed) && parsed >= 1 && parsed <= totalSections) {
      onSelectSection(parsed);
    } else {
      setSectionInput(String(activeSection));
    }
  };

  const displayZoomPct = Math.round(
    (viewMode === "paper" ? fitScale * zoom : zoom) * 100,
  );

  return (
    <div className="shrink-0 z-20 flex flex-col border-b border-(--reader-ui-border) bg-(--reader-ui-surface) text-(--reader-ui-text) text-xs shadow-xs">
      <div className="flex flex-nowrap sm:flex-wrap items-center justify-between gap-1.5 sm:gap-2 px-2 sm:px-3 py-1.5 overflow-x-auto no-scrollbar">
        {/* Left: Outline + Section navigation */}
        <div className="flex items-center gap-1 sm:gap-1.5 shrink-0">
          <button
            type="button"
            onClick={onToggleOutline}
            aria-pressed={outlineOpen}
            aria-label={t("reader.word_outline", "Outline")}
            title={t("reader.word_outline", "Outline")}
            className={`btn btn-xs gap-1 px-2 ${
              outlineOpen ? "btn-primary" : "btn-ghost"
            }`}
          >
            <ListTree className="w-3.5 h-3.5" />
            <span className="hidden lg:inline">
              {t("reader.word_outline", "Outline")}
            </span>
          </button>

          <button
            type="button"
            onClick={onPrevSection}
            disabled={activeSection <= 1}
            aria-label={t("reader.word_prev_section", "Previous section")}
            title={t("reader.word_prev_section", "Previous section")}
            className="btn btn-ghost btn-xs btn-square disabled:opacity-35"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              commitSectionInput();
            }}
            className="flex items-center gap-1"
          >
            <input
              type="text"
              inputMode="numeric"
              aria-label={t(
                "reader.word_section_of",
                "Section {{current}} of {{total}}",
                { current: activeSection, total: totalSections },
              )}
              value={sectionInput}
              onChange={(e) => setSectionInput(e.target.value)}
              onBlur={commitSectionInput}
              className="input input-xs w-10 text-center font-mono bg-(--reader-ui-soft) border-(--reader-ui-border) text-(--reader-ui-text)"
            />
            <span className="opacity-70 font-mono">/ {totalSections}</span>
          </form>

          <button
            type="button"
            onClick={onNextSection}
            disabled={activeSection >= totalSections}
            aria-label={t("reader.word_next_section", "Next section")}
            title={t("reader.word_next_section", "Next section")}
            className="btn btn-ghost btn-xs btn-square disabled:opacity-35"
          >
            <ChevronRight className="w-4 h-4" />
          </button>

          {doc.format && (
            <span className="hidden xl:inline-flex badge badge-xs badge-ghost uppercase tracking-wide opacity-75">
              {doc.format}
            </span>
          )}
        </div>

        {/* Center: View mode segmented control + desktop search */}
        <div className="flex items-center gap-1.5 sm:gap-2 shrink-0">
          <div className="flex items-center rounded-lg p-0.5 bg-(--reader-ui-soft) border border-(--reader-ui-border)">
            <button
              type="button"
              onClick={() => onChangeViewMode("paper")}
              aria-pressed={viewMode === "paper"}
              title={t("reader.word_view_paper", "Paper view")}
              className={`btn btn-xs gap-1 px-2 border-0 ${
                viewMode === "paper"
                  ? "bg-(--reader-ui-surface) shadow-xs font-semibold"
                  : "btn-ghost opacity-75"
              }`}
            >
              <FileText className="w-3.5 h-3.5" />
              <span className="hidden md:inline">
                {t("reader.word_view_paper", "Paper")}
              </span>
            </button>
            <button
              type="button"
              onClick={() => onChangeViewMode("flow")}
              aria-pressed={viewMode === "flow"}
              title={t("reader.word_view_flow", "Reflow view")}
              className={`btn btn-xs gap-1 px-2 border-0 ${
                viewMode === "flow"
                  ? "bg-(--reader-ui-surface) shadow-xs font-semibold"
                  : "btn-ghost opacity-75"
              }`}
            >
              <ScrollText className="w-3.5 h-3.5" />
              <span className="hidden md:inline">
                {t("reader.word_view_flow", "Flow")}
              </span>
            </button>
          </div>

          {/* Search box (visible sm+) */}
          <div className="hidden sm:flex items-center gap-1 rounded-lg px-2 py-0.5 bg-(--reader-ui-soft) border border-(--reader-ui-border)">
            <Search className="w-3.5 h-3.5 opacity-60 shrink-0" />
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => onSearchQueryChange(e.target.value)}
              placeholder={t("reader.word_search_placeholder", "Find in doc...")}
              aria-label={t("reader.word_search_placeholder", "Find in doc...")}
              className="bg-transparent outline-none w-28 md:w-36 text-xs"
            />
            {searchQuery && (
              <>
                <span className="text-[11px] font-mono opacity-75 whitespace-nowrap">
                  {searchMatchCount > 0
                    ? `${searchMatchIndex + 1}/${searchMatchCount}`
                    : "0/0"}
                </span>
                <button
                  type="button"
                  onClick={onSearchPrev}
                  disabled={searchMatchCount === 0}
                  aria-label={t("reader.word_search_prev", "Previous match")}
                  className="btn btn-ghost btn-xs btn-square h-5 w-5 min-h-0"
                >
                  <ChevronUp className="w-3 h-3" />
                </button>
                <button
                  type="button"
                  onClick={onSearchNext}
                  disabled={searchMatchCount === 0}
                  aria-label={t("reader.word_search_next", "Next match")}
                  className="btn btn-ghost btn-xs btn-square h-5 w-5 min-h-0"
                >
                  <ChevronDown className="w-3 h-3" />
                </button>
                <button
                  type="button"
                  onClick={() => onSearchQueryChange("")}
                  aria-label={t("common.clear", "Clear")}
                  className="btn btn-ghost btn-xs btn-square h-5 w-5 min-h-0"
                >
                  <X className="w-3 h-3" />
                </button>
              </>
            )}
          </div>
        </div>

        {/* Right: Zoom, mobile search toggle, notes, fullscreen */}
        <div className="flex items-center gap-1 shrink-0">
          <button
            type="button"
            onClick={() => setMobileSearchOpen((v) => !v)}
            aria-pressed={mobileSearchOpen}
            aria-label={t("reader.word_search_placeholder", "Find in doc...")}
            className="sm:hidden btn btn-ghost btn-xs btn-square"
          >
            <Search className="w-3.5 h-3.5" />
          </button>

          <button
            type="button"
            onClick={onZoomOut}
            aria-label={t("reader.zoom_out", "Zoom out")}
            title={t("reader.zoom_out", "Zoom out")}
            className="btn btn-ghost btn-xs btn-square"
          >
            <ZoomOut className="w-3.5 h-3.5" />
          </button>

          <button
            type="button"
            onClick={onZoomFit}
            title={t("reader.word_zoom_fit", "Fit to screen")}
            className={`btn btn-xs font-mono px-1.5 min-w-12 ${
              Math.abs(zoom - 1) < 0.02 ? "btn-primary btn-soft" : "btn-ghost"
            }`}
          >
            {displayZoomPct}%
          </button>

          <button
            type="button"
            onClick={onZoomIn}
            aria-label={t("reader.zoom_in", "Zoom in")}
            title={t("reader.zoom_in", "Zoom in")}
            className="btn btn-ghost btn-xs btn-square"
          >
            <ZoomIn className="w-3.5 h-3.5" />
          </button>

          <button
            type="button"
            onClick={onTogglePaperMode}
            aria-pressed={useOriginalPaper}
            aria-label={t("reader.word_paper_ink", "Toggle paper brightness")}
            title={t("reader.word_paper_ink", "Toggle paper brightness")}
            className={`btn btn-xs btn-square ${
              useOriginalPaper ? "btn-ghost" : "btn-primary btn-soft"
            }`}
          >
            {useOriginalPaper ? (
              <Sun className="w-3.5 h-3.5" />
            ) : (
              <Moon className="w-3.5 h-3.5" />
            )}
          </button>

          {hasNotes && (
            <button
              type="button"
              onClick={onToggleNotes}
              aria-pressed={notesOpen}
              aria-label={t("reader.word_notes", "Notes")}
              title={t("reader.word_notes", "Notes")}
              className={`btn btn-xs gap-1 px-1.5 ${
                notesOpen ? "btn-primary" : "btn-ghost"
              }`}
            >
              <StickyNote className="w-3.5 h-3.5" />
              <span className="hidden lg:inline">
                {t("reader.word_notes", "Notes")}
              </span>
            </button>
          )}

          <button
            type="button"
            onClick={onToggleFullscreen}
            aria-pressed={isFullscreen}
            aria-label={t("reader.deck_fullscreen", "Fullscreen")}
            title={t("reader.deck_fullscreen", "Fullscreen")}
            className="btn btn-ghost btn-xs btn-square"
          >
            {isFullscreen ? (
              <Minimize2 className="w-3.5 h-3.5" />
            ) : (
              <Maximize2 className="w-3.5 h-3.5" />
            )}
          </button>
        </div>
      </div>

      {/* Mobile collapsible search row */}
      {mobileSearchOpen && (
        <div className="sm:hidden flex items-center gap-1.5 px-2 pb-1.5 pt-0.5 border-t border-(--reader-ui-border)/60">
          <div className="flex-1 flex items-center gap-1 rounded-md px-2 py-1 bg-(--reader-ui-soft) border border-(--reader-ui-border)">
            <Search className="w-3.5 h-3.5 opacity-60 shrink-0" />
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => onSearchQueryChange(e.target.value)}
              placeholder={t("reader.word_search_placeholder", "Find in doc...")}
              className="bg-transparent outline-none flex-1 text-xs"
            />
            {searchQuery && (
              <button
                type="button"
                onClick={() => onSearchQueryChange("")}
                className="opacity-70"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            )}
          </div>
          {searchQuery && (
            <div className="flex items-center gap-0.5 shrink-0">
              <span className="text-[11px] font-mono opacity-75 px-1">
                {searchMatchCount > 0
                  ? `${searchMatchIndex + 1}/${searchMatchCount}`
                  : "0/0"}
              </span>
              <button
                type="button"
                onClick={onSearchPrev}
                disabled={searchMatchCount === 0}
                className="btn btn-ghost btn-xs btn-square"
              >
                <ChevronUp className="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                onClick={onSearchNext}
                disabled={searchMatchCount === 0}
                className="btn btn-ghost btn-xs btn-square"
              >
                <ChevronDown className="w-3.5 h-3.5" />
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
