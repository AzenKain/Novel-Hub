import {
  ChevronLeft,
  ChevronRight,
  Columns2,
  Eye,
  Maximize2,
  Minimize2,
  RotateCw,
  ScrollText,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import React, { useEffect, useState } from "react";
import type { PdfToolbarProps } from "@/types";

export const PdfToolbar: React.FC<PdfToolbarProps> = ({
  t,
  currentPage,
  totalPages,
  scale,
  fitMode,
  viewMode,
  theme,
  originalColors,
  onPrevPage,
  onNextPage,
  onJumpToPage,
  onZoomIn,
  onZoomOut,
  onSelectFitMode,
  onToggleViewMode,
  onRotate,
  onToggleOriginalColors,
}) => {
  const [pageInput, setPageInput] = useState(String(currentPage));

  useEffect(() => {
    setPageInput(String(currentPage));
  }, [currentPage]);

  const commitPageInput = () => {
    const parsed = Number.parseInt(pageInput, 10);
    if (Number.isFinite(parsed) && parsed >= 1 && parsed <= totalPages) {
      onJumpToPage(parsed);
    } else {
      setPageInput(String(currentPage));
    }
  };

  const supportsThemeFilter = theme !== "light" && theme !== "custom";

  return (
    <div
      data-testid="pdf-toolbar"
      className="shrink-0 z-20 flex flex-nowrap sm:flex-wrap items-center justify-between gap-1.5 sm:gap-2 px-2 sm:px-3 py-1.5 sm:py-2 border-b border-(--reader-ui-border) bg-(--reader-ui-surface) text-(--reader-ui-text) text-xs shadow-xs overflow-x-auto no-scrollbar"
    >
      <div className="flex items-center gap-1 sm:gap-1.5 shrink-0">
        <button
          type="button"
          onClick={onPrevPage}
          disabled={currentPage <= 1}
          aria-label={t("reader.pdf_prev_page", "Previous page")}
          title={t("reader.pdf_prev_page", "Previous page")}
          className="btn btn-ghost btn-xs btn-square disabled:opacity-35"
        >
          <ChevronLeft className="w-4 h-4" />
        </button>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            commitPageInput();
          }}
          className="flex items-center gap-1.5"
        >
          <input
            type="text"
            inputMode="numeric"
            aria-label={t("reader.pdf_page_of", "Page {{current}} of {{total}}", {
              current: currentPage,
              total: totalPages,
            })}
            value={pageInput}
            onChange={(e) => setPageInput(e.target.value)}
            onBlur={commitPageInput}
            className="input input-xs w-12 text-center font-mono bg-(--reader-ui-soft) border-(--reader-ui-border) text-(--reader-ui-text)"
          />
          <span className="opacity-70 font-mono">/ {totalPages}</span>
        </form>

        <button
          type="button"
          onClick={onNextPage}
          disabled={currentPage >= totalPages}
          aria-label={t("reader.pdf_next_page", "Next page")}
          title={t("reader.pdf_next_page", "Next page")}
          className="btn btn-ghost btn-xs btn-square disabled:opacity-35"
        >
          <ChevronRight className="w-4 h-4" />
        </button>
      </div>

      <div className="flex flex-nowrap sm:flex-wrap items-center gap-1 shrink-0">
        <button
          type="button"
          onClick={onZoomOut}
          aria-label={t("reader.pdf_zoom_out", "Zoom out")}
          title={t("reader.pdf_zoom_out", "Zoom out")}
          className="btn btn-ghost btn-xs btn-square"
        >
          <ZoomOut className="w-3.5 h-3.5" />
        </button>
        <span className="min-w-11 text-center font-mono text-[11px] opacity-85">
          {Math.round(scale * 100)}%
        </span>
        <button
          type="button"
          onClick={onZoomIn}
          aria-label={t("reader.pdf_zoom_in", "Zoom in")}
          title={t("reader.pdf_zoom_in", "Zoom in")}
          className="btn btn-ghost btn-xs btn-square"
        >
          <ZoomIn className="w-3.5 h-3.5" />
        </button>

        <div className="h-4 w-px bg-(--reader-ui-border) mx-1 hidden sm:block" />

        <button
          type="button"
          onClick={() => onSelectFitMode("width")}
          aria-label={t("reader.pdf_fit_width", "Fit width")}
          title={t("reader.pdf_fit_width", "Fit width")}
          aria-pressed={fitMode === "width"}
          className={`btn btn-xs gap-1 ${fitMode === "width" ? "btn-primary btn-outline" : "btn-ghost"}`}
        >
          <Maximize2 className="w-3.5 h-3.5" />
          <span className="hidden md:inline">
            {t("reader.pdf_fit_width", "Fit width")}
          </span>
        </button>

        <button
          type="button"
          onClick={() => onSelectFitMode("page")}
          aria-label={t("reader.pdf_fit_page", "Fit page")}
          title={t("reader.pdf_fit_page", "Fit page")}
          aria-pressed={fitMode === "page"}
          className={`btn btn-xs gap-1 ${fitMode === "page" ? "btn-primary btn-outline" : "btn-ghost"}`}
        >
          <Minimize2 className="w-3.5 h-3.5" />
          <span className="hidden md:inline">
            {t("reader.pdf_fit_page", "Fit page")}
          </span>
        </button>

        <button
          type="button"
          onClick={onToggleViewMode}
          aria-label={
            viewMode === "scroll"
              ? t("reader.pdf_view_single", "Single page")
              : t("reader.pdf_view_scroll", "Scroll")
          }
          title={
            viewMode === "scroll"
              ? t("reader.pdf_view_single", "Single page")
              : t("reader.pdf_view_scroll", "Scroll")
          }
          className="btn btn-ghost btn-xs gap-1"
        >
          {viewMode === "scroll" ? (
            <ScrollText className="w-3.5 h-3.5" />
          ) : (
            <Columns2 className="w-3.5 h-3.5" />
          )}
          <span className="hidden md:inline">
            {viewMode === "scroll"
              ? t("reader.pdf_view_scroll", "Scroll")
              : t("reader.pdf_view_single", "Single page")}
          </span>
        </button>

        <button
          type="button"
          onClick={onRotate}
          aria-label={t("reader.pdf_rotate", "Rotate")}
          title={t("reader.pdf_rotate", "Rotate")}
          className="btn btn-ghost btn-xs btn-square"
        >
          <RotateCw className="w-3.5 h-3.5" />
        </button>

        {supportsThemeFilter && (
          <button
            type="button"
            onClick={onToggleOriginalColors}
            aria-label={
              originalColors
                ? t("reader.pdf_themed_colors", "Theme filter")
                : t("reader.pdf_original_colors", "Original colors")
            }
            title={
              originalColors
                ? t("reader.pdf_themed_colors", "Theme filter")
                : t("reader.pdf_original_colors", "Original colors")
            }
            className={`btn btn-xs gap-1 ${originalColors ? "btn-ghost" : "btn-primary btn-outline"}`}
          >
            <Eye className="w-3.5 h-3.5" />
            <span className="hidden lg:inline">
              {originalColors
                ? t("reader.pdf_original_colors", "Original colors")
                : t("reader.pdf_themed_colors", "Theme filter")}
            </span>
          </button>
        )}
      </div>
    </div>
  );
};
