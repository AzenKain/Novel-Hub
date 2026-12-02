import {
  ChevronLeft,
  ChevronRight,
  LayoutGrid,
  Maximize2,
  Minimize2,
  PanelLeft,
  Play,
  ScrollText,
  Square,
  StickyNote,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import React, { useEffect, useState } from "react";
import type { DeckToolbarProps } from "@/types";

export const DeckToolbar: React.FC<DeckToolbarProps> = ({
  t,
  currentSlide,
  totalSlides,
  viewMode,
  scalePercent,
  fitToScreen,
  showFilmstrip,
  showNotes,
  hasNotes,
  isFullscreen,
  onPrevSlide,
  onNextSlide,
  onJumpToSlide,
  onChangeViewMode,
  onZoomIn,
  onZoomOut,
  onToggleFit,
  onToggleFilmstrip,
  onToggleNotes,
  onToggleFullscreen,
}) => {
  const [slideInput, setSlideInput] = useState(String(currentSlide));

  useEffect(() => {
    setSlideInput(String(currentSlide));
  }, [currentSlide]);

  const commitSlideInput = () => {
    const parsed = Number.parseInt(slideInput, 10);
    if (Number.isFinite(parsed) && parsed >= 1 && parsed <= totalSlides) {
      onJumpToSlide(parsed);
    } else {
      setSlideInput(String(currentSlide));
    }
  };

  return (
    <div className="shrink-0 z-20 flex flex-nowrap sm:flex-wrap items-center justify-between gap-1.5 sm:gap-2 px-2 sm:px-3 py-1.5 sm:py-2 border-b border-(--reader-ui-border) bg-(--reader-ui-surface) text-(--reader-ui-text) text-xs shadow-xs overflow-x-auto no-scrollbar">
      {/* Left: Filmstrip + Slide pagination */}
      <div className="flex items-center gap-1 sm:gap-1.5 shrink-0">
        <button
          type="button"
          onClick={onToggleFilmstrip}
          aria-pressed={showFilmstrip}
          aria-label={t("reader.deck_filmstrip", "Thumbnails")}
          title={t("reader.deck_filmstrip", "Thumbnails")}
          className={`btn btn-xs btn-square inline-flex ${
            showFilmstrip ? "btn-primary" : "btn-ghost"
          }`}
        >
          <PanelLeft className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={onPrevSlide}
          disabled={currentSlide <= 1}
          aria-label={t("reader.deck_prev_slide", "Previous slide")}
          title={t("reader.deck_prev_slide", "Previous slide")}
          className="btn btn-ghost btn-xs btn-square disabled:opacity-35"
        >
          <ChevronLeft className="w-4 h-4" />
        </button>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            commitSlideInput();
          }}
          className="flex items-center gap-1"
        >
          <input
            type="text"
            inputMode="numeric"
            aria-label={t(
              "reader.deck_slide_of",
              "Slide {{current}} of {{total}}",
              { current: currentSlide, total: totalSlides },
            )}
            value={slideInput}
            onChange={(e) => setSlideInput(e.target.value)}
            onBlur={commitSlideInput}
            className="input input-xs w-11 text-center font-mono bg-(--reader-ui-soft) border-(--reader-ui-border) text-(--reader-ui-text)"
          />
          <span className="opacity-70 font-mono">/ {totalSlides}</span>
        </form>

        <button
          type="button"
          onClick={onNextSlide}
          disabled={currentSlide >= totalSlides}
          aria-label={t("reader.deck_next_slide", "Next slide")}
          title={t("reader.deck_next_slide", "Next slide")}
          className="btn btn-ghost btn-xs btn-square disabled:opacity-35"
        >
          <ChevronRight className="w-4 h-4" />
        </button>
      </div>

      {/* Center: View mode segmented control */}
      <div className="flex items-center shrink-0 rounded-lg p-0.5 bg-(--reader-ui-soft) border border-(--reader-ui-border)">
        <button
          type="button"
          onClick={() => onChangeViewMode("single")}
          aria-pressed={viewMode === "single"}
          title={t("reader.deck_view_single", "Single slide")}
          className={`btn btn-xs gap-1 px-2 border-0 ${
            viewMode === "single"
              ? "bg-(--reader-ui-surface) shadow-xs font-semibold"
              : "btn-ghost opacity-75"
          }`}
        >
          <Square className="w-3.5 h-3.5" />
          <span className="hidden md:inline">
            {t("reader.deck_view_single", "Single")}
          </span>
        </button>
        <button
          type="button"
          onClick={() => onChangeViewMode("scroll")}
          aria-pressed={viewMode === "scroll"}
          title={t("reader.deck_view_scroll", "Scroll")}
          className={`btn btn-xs gap-1 px-2 border-0 ${
            viewMode === "scroll"
              ? "bg-(--reader-ui-surface) shadow-xs font-semibold"
              : "btn-ghost opacity-75"
          }`}
        >
          <ScrollText className="w-3.5 h-3.5" />
          <span className="hidden md:inline">
            {t("reader.deck_view_scroll", "Scroll")}
          </span>
        </button>
        <button
          type="button"
          onClick={() => onChangeViewMode("grid")}
          aria-pressed={viewMode === "grid"}
          title={t("reader.deck_view_grid", "Grid")}
          className={`btn btn-xs gap-1 px-2 border-0 ${
            viewMode === "grid"
              ? "bg-(--reader-ui-surface) shadow-xs font-semibold"
              : "btn-ghost opacity-75"
          }`}
        >
          <LayoutGrid className="w-3.5 h-3.5" />
          <span className="hidden md:inline">
            {t("reader.deck_view_grid", "Grid")}
          </span>
        </button>
      </div>

      {/* Right: Zoom, Speaker Notes, Present Fullscreen */}
      <div className="flex items-center gap-1 shrink-0">
        {viewMode !== "grid" && (
          <>
            <button
              type="button"
              onClick={onZoomOut}
              aria-label={t("reader.deck_zoom_out", "Zoom out")}
              title={t("reader.deck_zoom_out", "Zoom out")}
              className="btn btn-ghost btn-xs btn-square"
            >
              <ZoomOut className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={onToggleFit}
              title={t("reader.deck_fit", "Fit to screen")}
              className={`btn btn-xs px-1.5 sm:px-2 font-mono inline-flex gap-1 ${
                fitToScreen ? "btn-primary" : "btn-ghost"
              }`}
            >
              {fitToScreen ? (
                <Minimize2 className="w-3 h-3" />
              ) : (
                <Maximize2 className="w-3 h-3" />
              )}
              <span>{scalePercent}%</span>
            </button>
            <button
              type="button"
              onClick={onZoomIn}
              aria-label={t("reader.deck_zoom_in", "Zoom in")}
              title={t("reader.deck_zoom_in", "Zoom in")}
              className="btn btn-ghost btn-xs btn-square"
            >
              <ZoomIn className="w-3.5 h-3.5" />
            </button>
            <div className="w-px h-4 bg-(--reader-ui-border) mx-0.5" />
          </>
        )}

        <button
          type="button"
          onClick={onToggleNotes}
          aria-pressed={showNotes}
          title={t("reader.deck_notes", "Speaker notes")}
          className={`btn btn-xs gap-1 px-2 relative ${
            showNotes ? "btn-primary" : "btn-ghost"
          }`}
        >
          <StickyNote className="w-3.5 h-3.5" />
          <span className="hidden lg:inline">
            {t("reader.deck_notes", "Notes")}
          </span>
          {hasNotes && !showNotes && (
            <span
              className="w-1.5 h-1.5 rounded-full bg-primary inline-block"
              aria-hidden="true"
            />
          )}
        </button>

        <button
          type="button"
          onClick={onToggleFullscreen}
          aria-pressed={isFullscreen}
          title={
            isFullscreen
              ? t("reader.deck_exit_present", "Exit present")
              : t("reader.deck_present", "Present")
          }
          className={`btn btn-xs gap-1 px-2.5 ${
            isFullscreen ? "btn-primary" : "btn-soft btn-primary"
          }`}
        >
          <Play className="w-3.5 h-3.5" />
          <span className="hidden md:inline">
            {isFullscreen
              ? t("reader.deck_exit_present", "Exit")
              : t("reader.deck_present", "Present")}
          </span>
        </button>
      </div>
    </div>
  );
};
