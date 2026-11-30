import { ChevronLeft, ChevronRight, Minimize2 } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useDeckQuery } from "@/hooks/useDeckQuery";
import type { DeckReaderProps, DeckViewMode } from "@/types";
import { DeckSlideCanvas } from "./DeckSlideCanvas";
import { DeckToolbar } from "./DeckToolbar";

function clampSlide(slide: number, total: number): number {
  if (total <= 0) return 1;
  return Math.max(1, Math.min(total, slide));
}

const DECK_VIRTUAL_THRESHOLD = 24;

function isSlideInVirtualWindow(
  zeroIdx: number,
  total: number,
  activeOneBased: number,
  focusZeroIdx: number | null,
  radius: number,
): boolean {
  if (total <= DECK_VIRTUAL_THRESHOLD) return true;
  if (Math.abs(zeroIdx - (activeOneBased - 1)) <= 2) return true;
  const center = focusZeroIdx ?? activeOneBased - 1;
  return Math.abs(zeroIdx - center) <= radius;
}

export const DeckReader: React.FC<DeckReaderProps> = ({
  bookId,
  fileId,
  title,
  theme,
  initialSlide = 1,
  jumpToSlide,
  onJumpHandled,
  onSlideChange,
  onImageClick,
}) => {
  const { t } = useTranslation();
  const { data: deck, isLoading, isError, refetch } = useDeckQuery(
    bookId,
    fileId,
  );

  const totalSlides = deck?.slides?.length ?? 0;

  const [currentSlide, setCurrentSlide] = useState(() =>
    Math.max(1, initialSlide),
  );
  const [viewMode, setViewMode] = useState<DeckViewMode>("single");
  const [fitToScreen, setFitToScreen] = useState(true);
  const [manualZoom, setManualZoom] = useState(1);
  const [showFilmstrip, setShowFilmstrip] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth >= 1024 : true,
  );
  const [showNotes, setShowNotes] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [stageSize, setStageSize] = useState({ width: 960, height: 540 });
  const [filmstripFocusIdx, setFilmstripFocusIdx] = useState<number | null>(null);
  const [stageFocusIdx, setStageFocusIdx] = useState<number | null>(null);

  const containerRef = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const filmstripRef = useRef<HTMLElement>(null);
  const scrollSlideRefs = useRef<Record<number, HTMLDivElement | null>>({});
  const touchStartXRef = useRef<number | null>(null);
  const onSlideChangeRef = useRef(onSlideChange);
  onSlideChangeRef.current = onSlideChange;

  useEffect(() => {
    setCurrentSlide((prev) => clampSlide(initialSlide || prev, totalSlides || initialSlide));
  }, [initialSlide, totalSlides]);

  useEffect(() => {
    const el = stageRef.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const updateSize = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        setStageSize({ width: rect.width, height: rect.height });
      }
    };
    updateSize();
    const ro = new ResizeObserver(updateSize);
    ro.observe(el);
    return () => ro.disconnect();
  }, [totalSlides, showFilmstrip, showNotes, isFullscreen, viewMode]);

  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(document.fullscreenElement === containerRef.current);
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  useEffect(() => {
    setFilmstripFocusIdx(null);
    setStageFocusIdx(null);
  }, [currentSlide, viewMode]);

  useEffect(() => {
    if (jumpToSlide == null || totalSlides <= 0) return;
    const target = clampSlide(jumpToSlide, totalSlides);
    setCurrentSlide(target);
    if (viewMode === "scroll") {
      scrollSlideRefs.current[target]?.scrollIntoView?.({
        behavior: "smooth",
        block: "center",
      });
    }
    onJumpHandled?.();
  }, [jumpToSlide, totalSlides, viewMode, onJumpHandled]);

  useEffect(() => {
    if (totalSlides > 0) {
      onSlideChangeRef.current?.(
        clampSlide(currentSlide, totalSlides),
        totalSlides,
      );
    }
  }, [currentSlide, totalSlides]);

  const goToSlide = useCallback(
    (slide: number) => {
      const target = clampSlide(slide, totalSlides);
      setCurrentSlide(target);
      if (viewMode === "scroll") {
        scrollSlideRefs.current[target]?.scrollIntoView?.({
          behavior: "smooth",
          block: "center",
        });
      }
    },
    [totalSlides, viewMode],
  );

  const goPrev = useCallback(() => {
    setCurrentSlide((prev) => clampSlide(prev - 1, totalSlides));
  }, [totalSlides]);

  const goNext = useCallback(() => {
    setCurrentSlide((prev) => clampSlide(prev + 1, totalSlides));
  }, [totalSlides]);

  const toggleFullscreen = useCallback(() => {
    const root = containerRef.current;
    if (!root) return;
    if (document.fullscreenElement === root) {
      if (typeof document.exitFullscreen === "function") {
        void document.exitFullscreen().catch(() => setIsFullscreen(false));
      } else {
        setIsFullscreen(false);
      }
      return;
    }
    if (typeof root.requestFullscreen === "function") {
      void root.requestFullscreen().catch(() => setIsFullscreen((v) => !v));
    } else {
      setIsFullscreen((v) => !v);
    }
  }, []);

  useEffect(() => {
    if (totalSlides <= 0) return;
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      const isInteractiveFocus =
        target != null &&
        (target.tagName === "BUTTON" ||
          target.tagName === "A" ||
          (typeof target.closest === "function" &&
            Boolean(target.closest("button, a"))));

      if (
        (e.key === "ArrowLeft" || e.key === "PageUp") &&
        (viewMode === "single" || isFullscreen)
      ) {
        e.preventDefault();
        goPrev();
      } else if (
        (e.key === "ArrowRight" ||
          e.key === "PageDown" ||
          (e.key === " " && !isInteractiveFocus)) &&
        (viewMode === "single" || isFullscreen)
      ) {
        e.preventDefault();
        goNext();
      } else if (e.key === "Home") {
        e.preventDefault();
        goToSlide(1);
      } else if (e.key === "End") {
        e.preventDefault();
        goToSlide(totalSlides);
      } else if (e.key === "g" || e.key === "G") {
        e.preventDefault();
        setViewMode((m) => (m === "grid" ? "single" : "grid"));
      } else if (e.key === "n" || e.key === "N") {
        e.preventDefault();
        setShowNotes((v) => !v);
      } else if (e.key === "f" || e.key === "F") {
        e.preventDefault();
        toggleFullscreen();
      } else if (e.key === "Escape") {
        if (isFullscreen) {
          e.preventDefault();
          toggleFullscreen();
        } else if (viewMode === "grid") {
          e.preventDefault();
          setViewMode("single");
        }
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [
    totalSlides,
    viewMode,
    isFullscreen,
    goPrev,
    goNext,
    goToSlide,
    toggleFullscreen,
  ]);

  const slideWidthPt = deck?.slide_width_pt || 960;
  const slideHeightPt = deck?.slide_height_pt || 540;

  const activeScale = useMemo(() => {
    if (!fitToScreen) return manualZoom;
    const pad = isFullscreen ? 16 : 32;
    const availW = Math.max(200, stageSize.width - pad);
    const availH = Math.max(160, stageSize.height - pad);
    const raw = Math.min(availW / slideWidthPt, availH / slideHeightPt);
    return Math.max(0.2, Math.min(3.0, raw));
  }, [fitToScreen, manualZoom, isFullscreen, stageSize, slideWidthPt, slideHeightPt]);

  const scalePercent = Math.round(activeScale * 100);
  const clampedSlide = clampSlide(currentSlide, totalSlides);
  const activeSlide =
    deck?.slides?.[clampedSlide - 1] ?? deck?.slides?.[0] ?? null;

  const handleZoomIn = () => {
    setFitToScreen(false);
    setManualZoom((z) => Math.min(3.0, Number((Math.max(0.4, activeScale) + 0.2).toFixed(2))));
  };

  const handleZoomOut = () => {
    setFitToScreen(false);
    setManualZoom((z) => Math.max(0.4, Number((Math.min(3.0, activeScale) - 0.2).toFixed(2))));
  };

  const handleToggleFit = () => {
    if (fitToScreen) {
      setManualZoom(Number(activeScale.toFixed(2)));
      setFitToScreen(false);
    } else {
      setFitToScreen(true);
    }
  };

  if (isLoading) {
    return (
      <div
        className="flex-1 flex flex-col items-center justify-center gap-3 p-6 text-(--reader-ui-text)"
        aria-label={title}
      >
        <span className="loading loading-spinner loading-md text-primary" />
        <p className="text-sm opacity-75">
          {t("reader.deck_loading", "Loading presentation...")}
        </p>
      </div>
    );
  }

  if (isError) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-3 p-6 text-(--reader-ui-text) text-center">
        <p className="text-sm font-medium text-error">
          {t("reader.deck_load_error", "Failed to load presentation.")}
        </p>
        <button
          type="button"
          onClick={() => void refetch()}
          className="btn btn-primary btn-sm"
        >
          {t("reader.deck_retry", "Retry")}
        </button>
      </div>
    );
  }

  if (!deck || deck.slides.length === 0 || !activeSlide) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center p-6 text-(--reader-ui-text) opacity-70">
        <p className="text-sm">
          {t("reader.deck_empty", "No slides found in this presentation.")}
        </p>
      </div>
    );
  }

  const thumbScale = 148 / Math.max(100, slideWidthPt);
  const scrollScale = Math.min(1.25, activeScale);

  return (
    <div
      ref={containerRef}
      data-reader-theme={theme}
      aria-label={title}
      className={`deck-stage flex-1 min-h-0 flex flex-col relative overflow-hidden ${
        isFullscreen ? "fixed inset-0 z-50 bg-black text-white" : ""
      }`}
    >
      {!isFullscreen && (
        <DeckToolbar
          t={t}
          currentSlide={clampedSlide}
          totalSlides={totalSlides}
          viewMode={viewMode}
          scalePercent={scalePercent}
          fitToScreen={fitToScreen}
          showFilmstrip={showFilmstrip}
          showNotes={showNotes}
          hasNotes={Boolean(activeSlide.notes?.trim())}
          isFullscreen={isFullscreen}
          onPrevSlide={goPrev}
          onNextSlide={goNext}
          onJumpToSlide={goToSlide}
          onChangeViewMode={setViewMode}
          onZoomIn={handleZoomIn}
          onZoomOut={handleZoomOut}
          onToggleFit={handleToggleFit}
          onToggleFilmstrip={() => setShowFilmstrip((v) => !v)}
          onToggleNotes={() => setShowNotes((v) => !v)}
          onToggleFullscreen={toggleFullscreen}
        />
      )}

      <div className="flex-1 min-h-0 flex overflow-hidden">
        {showFilmstrip && viewMode !== "grid" && !isFullscreen && (
          <aside
            ref={filmstripRef}
            onScroll={(e) => {
              if (totalSlides <= DECK_VIRTUAL_THRESHOLD) return;
              const el = e.currentTarget;
              const thumbH = Math.max(80, Math.round(slideHeightPt * thumbScale) + 34);
              const approxIdx = Math.floor(
                (el.scrollTop + el.clientHeight / 2) / thumbH,
              );
              setFilmstripFocusIdx(Math.max(0, Math.min(totalSlides - 1, approxIdx)));
            }}
            className="deck-filmstrip hidden sm:flex flex-col gap-2.5 w-44 shrink-0 overflow-y-auto p-2.5 border-r border-(--reader-ui-border) bg-(--reader-ui-surface)"
          >
            {deck.slides.map((slide, idx) => {
              const num = idx + 1;
              const active = num === clampedSlide;
              const shouldMount = isSlideInVirtualWindow(
                idx,
                totalSlides,
                clampedSlide,
                filmstripFocusIdx,
                8,
              );
              const thumbBoxW = Math.round(slideWidthPt * thumbScale);
              const thumbBoxH = Math.round(slideHeightPt * thumbScale);
              return (
                <button
                  key={slide.number || num}
                  type="button"
                  onClick={() => goToSlide(num)}
                  aria-current={active ? "page" : undefined}
                  aria-label={t(
                    "reader.deck_slide_of",
                    "Slide {{current}} of {{total}}",
                    { current: num, total: totalSlides },
                  )}
                  className={`group flex flex-col items-start gap-1 p-1.5 rounded-lg border text-left transition-all cursor-pointer ${
                    active
                      ? "border-primary ring-2 ring-primary/35 bg-primary/5"
                      : "border-(--reader-ui-border) hover:border-primary/50"
                  }`}
                >
                  <div className="w-full overflow-hidden rounded border border-black/10 bg-white shadow-xs">
                    {shouldMount ? (
                      <DeckSlideCanvas
                        slide={slide}
                        slideWidthPt={slideWidthPt}
                        slideHeightPt={slideHeightPt}
                        scale={thumbScale}
                        interactive={false}
                      />
                    ) : (
                      <div
                        data-deck-filmstrip-placeholder={num}
                        className="flex items-center justify-center text-[11px] font-mono opacity-40 bg-black/5"
                        style={{ width: `${thumbBoxW}px`, height: `${thumbBoxH}px` }}
                      >
                        {num}
                      </div>
                    )}
                  </div>
                  <div className="flex items-center justify-between w-full px-0.5 text-[11px] font-mono opacity-80">
                    <span>{num}</span>
                    {slide.hidden && (
                      <span className="badge badge-xs badge-ghost">
                        {t("reader.deck_hidden_slide", "Hidden")}
                      </span>
                    )}
                  </div>
                </button>
              );
            })}
          </aside>
        )}

        <div
          ref={stageRef}
          onScroll={(e) => {
            if (totalSlides <= DECK_VIRTUAL_THRESHOLD || viewMode === "single" || isFullscreen) {
              return;
            }
            const el = e.currentTarget;
            if (viewMode === "scroll") {
              const itemH = Math.max(160, Math.round(slideHeightPt * scrollScale) + 52);
              const approxIdx = Math.floor(
                (el.scrollTop + el.clientHeight / 2) / itemH,
              );
              setStageFocusIdx(Math.max(0, Math.min(totalSlides - 1, approxIdx)));
            } else if (viewMode === "grid") {
              const w = stageSize.width || 960;
              const cols = w >= 1280 ? 4 : w >= 1024 ? 3 : w >= 640 ? 2 : 1;
              const gScale = Math.min(0.32, 240 / Math.max(100, slideWidthPt));
              const rowH = Math.max(120, Math.round(slideHeightPt * gScale) + 52);
              const approxRow = Math.floor(
                (el.scrollTop + el.clientHeight / 2) / rowH,
              );
              setStageFocusIdx(
                Math.max(0, Math.min(totalSlides - 1, approxRow * cols)),
              );
            }
          }}
          className="flex-1 min-h-0 overflow-auto relative flex flex-col"
          onTouchStart={(e) => {
            if (viewMode === "single" || isFullscreen) {
              touchStartXRef.current = e.touches[0]?.clientX ?? null;
            }
          }}
          onTouchEnd={(e) => {
            if (
              touchStartXRef.current == null ||
              (viewMode !== "single" && !isFullscreen)
            ) {
              return;
            }
            const endX = e.changedTouches[0]?.clientX ?? touchStartXRef.current;
            const delta = endX - touchStartXRef.current;
            touchStartXRef.current = null;
            if (delta > 50) goPrev();
            else if (delta < -50) goNext();
          }}
        >
          {(viewMode === "single" || isFullscreen) && (
            <div className="flex-1 min-h-full flex items-center justify-center p-4 relative">
              <div className="deck-slide-frame rounded shadow-xl border border-black/10 bg-white relative">
                <DeckSlideCanvas
                  slide={activeSlide}
                  slideWidthPt={slideWidthPt}
                  slideHeightPt={slideHeightPt}
                  scale={activeScale}
                  interactive={true}
                  onImageClick={onImageClick}
                />
              </div>

              {clampedSlide > 1 && (
                <button
                  type="button"
                  onClick={goPrev}
                  aria-label={t("reader.deck_prev_slide", "Previous slide")}
                  className="btn btn-circle btn-sm bg-(--reader-ui-surface)/85 hover:bg-(--reader-ui-surface) border border-(--reader-ui-border) shadow-md absolute left-3 top-1/2 -translate-y-1/2 opacity-0 hover:opacity-100 focus:opacity-100 transition-opacity"
                >
                  <ChevronLeft className="w-4 h-4" />
                </button>
              )}
              {clampedSlide < totalSlides && (
                <button
                  type="button"
                  onClick={goNext}
                  aria-label={t("reader.deck_next_slide", "Next slide")}
                  className="btn btn-circle btn-sm bg-(--reader-ui-surface)/85 hover:bg-(--reader-ui-surface) border border-(--reader-ui-border) shadow-md absolute right-3 top-1/2 -translate-y-1/2 opacity-0 hover:opacity-100 focus:opacity-100 transition-opacity"
                >
                  <ChevronRight className="w-4 h-4" />
                </button>
              )}
            </div>
          )}

          {viewMode === "scroll" && !isFullscreen && (
            <div className="flex flex-col items-center gap-6 py-6 px-4">
              {deck.slides.map((slide, idx) => {
                const num = idx + 1;
                const shouldMount = isSlideInVirtualWindow(
                  idx,
                  totalSlides,
                  clampedSlide,
                  stageFocusIdx,
                  4,
                );
                const boxW = Math.round(slideWidthPt * scrollScale);
                const boxH = Math.round(slideHeightPt * scrollScale);
                return (
                  <div
                    key={slide.number || num}
                    ref={(el) => {
                      scrollSlideRefs.current[num] = el;
                    }}
                    onClick={() => setCurrentSlide(num)}
                    className={`flex flex-col items-center gap-2 ${
                      num === clampedSlide ? "ring-2 ring-primary/40 rounded-lg p-1" : ""
                    }`}
                  >
                    <div className="deck-slide-frame rounded shadow-md border border-black/10 bg-white">
                      {shouldMount ? (
                        <DeckSlideCanvas
                          slide={slide}
                          slideWidthPt={slideWidthPt}
                          slideHeightPt={slideHeightPt}
                          scale={scrollScale}
                          interactive={true}
                          onImageClick={onImageClick}
                        />
                      ) : (
                        <div
                          data-deck-scroll-placeholder={num}
                          className="flex items-center justify-center text-sm font-mono opacity-40 bg-black/5"
                          style={{ width: `${boxW}px`, height: `${boxH}px` }}
                        >
                          {num} / {totalSlides}
                        </div>
                      )}
                    </div>
                    <span className="text-xs font-mono opacity-70">
                      {num} / {totalSlides}
                      {slide.title ? ` — ${slide.title}` : ""}
                    </span>
                  </div>
                );
              })}
            </div>
          )}

          {viewMode === "grid" && !isFullscreen && (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4 p-4">
              {deck.slides.map((slide, idx) => {
                const num = idx + 1;
                const gridThumbScale = Math.min(0.32, 240 / Math.max(100, slideWidthPt));
                const gridBoxW = Math.round(slideWidthPt * gridThumbScale);
                const gridBoxH = Math.round(slideHeightPt * gridThumbScale);
                const shouldMount = isSlideInVirtualWindow(
                  idx,
                  totalSlides,
                  clampedSlide,
                  stageFocusIdx,
                  12,
                );
                return (
                  <button
                    key={slide.number || num}
                    type="button"
                    onClick={() => {
                      setCurrentSlide(num);
                      setViewMode("single");
                    }}
                    className={`flex flex-col items-center gap-2 p-2.5 rounded-xl border bg-(--reader-ui-surface) hover:border-primary transition-all cursor-pointer ${
                      num === clampedSlide
                        ? "border-primary ring-2 ring-primary/35"
                        : "border-(--reader-ui-border)"
                    }`}
                  >
                    <div className="overflow-hidden rounded border border-black/10 bg-white shadow-xs">
                      {shouldMount ? (
                        <DeckSlideCanvas
                          slide={slide}
                          slideWidthPt={slideWidthPt}
                          slideHeightPt={slideHeightPt}
                          scale={gridThumbScale}
                          interactive={false}
                        />
                      ) : (
                        <div
                          data-deck-grid-placeholder={num}
                          className="flex items-center justify-center text-xs font-mono opacity-40 bg-black/5"
                          style={{ width: `${gridBoxW}px`, height: `${gridBoxH}px` }}
                        >
                          {num}
                        </div>
                      )}
                    </div>
                    <div className="flex items-center justify-between w-full px-1 text-xs font-mono">
                      <span className="truncate font-sans font-medium">
                        {slide.title ||
                          t(
                            "reader.deck_slide_of",
                            "Slide {{current}} of {{total}}",
                            { current: num, total: totalSlides },
                          )}
                      </span>
                      <span className="opacity-70 shrink-0 ml-2">{num}</span>
                    </div>
                  </button>
                );
              })}
            </div>
          )}

          {isFullscreen && (
            <div className="fixed bottom-4 left-1/2 -translate-x-1/2 z-50 flex items-center gap-2 px-3 py-1.5 rounded-full bg-black/75 text-white border border-white/15 backdrop-blur-sm text-xs shadow-lg">
              <button
                type="button"
                onClick={goPrev}
                disabled={clampedSlide <= 1}
                aria-label={t("reader.deck_prev_slide", "Previous slide")}
                className="btn btn-ghost btn-xs btn-square text-white disabled:opacity-35"
              >
                <ChevronLeft className="w-4 h-4" />
              </button>
              <span className="font-mono px-1">
                {clampedSlide} / {totalSlides}
              </span>
              <button
                type="button"
                onClick={goNext}
                disabled={clampedSlide >= totalSlides}
                aria-label={t("reader.deck_next_slide", "Next slide")}
                className="btn btn-ghost btn-xs btn-square text-white disabled:opacity-35"
              >
                <ChevronRight className="w-4 h-4" />
              </button>
              <div className="w-px h-4 bg-white/20" />
              <button
                type="button"
                onClick={toggleFullscreen}
                aria-label={t("reader.deck_exit_present", "Exit")}
                className="btn btn-ghost btn-xs gap-1 text-white"
              >
                <Minimize2 className="w-3.5 h-3.5" />
                <span>{t("reader.deck_exit_present", "Exit")}</span>
              </button>
            </div>
          )}
        </div>
      </div>

      {showNotes && !isFullscreen && (
        <div className="shrink-0 h-36 border-t border-(--reader-ui-border) bg-(--reader-ui-surface) text-(--reader-ui-text) flex flex-col">
          <div className="px-4 py-1.5 border-b border-(--reader-ui-border) text-xs font-semibold opacity-80 flex items-center justify-between">
            <span>{t("reader.deck_notes", "Speaker notes")}</span>
            <span className="font-mono opacity-65">
              {clampedSlide} / {totalSlides}
            </span>
          </div>
          <div className="flex-1 overflow-y-auto px-4 py-2 text-sm leading-relaxed">
            {activeSlide.notes?.trim() ? (
              <p className="whitespace-pre-wrap">{activeSlide.notes}</p>
            ) : (
              <p className="opacity-60 italic">
                {t("reader.deck_no_notes", "No speaker notes for this slide.")}
              </p>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
