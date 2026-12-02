import React from "react";
import {
  AlertTriangle,
  BarChart3,
  ChevronDown,
  ChevronUp,
  Grid,
  Maximize2,
  Minimize2,
  Search,
  Sigma,
  WrapText,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import type { GridToolbarProps } from "@/types";

export const GridToolbar: React.FC<GridToolbarProps> = ({
  t,
  format,
  maxRow,
  maxCol,
  searchQuery,
  matchCount,
  activeMatchIdx,
  showFormulas,
  wrapText,
  showGridLines,
  showCharts,
  mediaCount,
  zoom,
  isFullscreen,
  warningsCount,
  onSearchChange,
  onPrevMatch,
  onNextMatch,
  onToggleFormulas,
  onToggleWrap,
  onToggleGridLines,
  onToggleCharts,
  onZoomIn,
  onZoomOut,
  onResetZoom,
  onToggleFullscreen,
}) => {
  return (
    <div
      data-testid="grid-toolbar"
      className="grid-reader-toolbar flex flex-wrap items-center justify-between gap-1.5 sm:gap-2 px-2 sm:px-3 py-1.5 sm:py-2 border-b text-xs"
    >
      <div className="flex items-center gap-1.5 sm:gap-2 min-w-0">
        <span className="px-2 py-0.5 rounded font-semibold uppercase tracking-wide bg-emerald-600 text-white">
          {format || "GRID"}
        </span>
        <span className="opacity-75 whitespace-nowrap hidden min-[420px]:inline">
          {t("reader.grid.rows_cols", "{{rows}} × {{cols}}", {
            rows: maxRow,
            cols: maxCol,
          })}
        </span>
        {warningsCount > 0 && (
          <span
            className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-600 dark:text-amber-400"
            title={t("reader.grid.warnings", "Import notices: {{count}}", {
              count: warningsCount,
            })}
          >
            <AlertTriangle className="w-3.5 h-3.5" />
            <span>{warningsCount}</span>
          </span>
        )}
      </div>

      {/* In-sheet search */}
      <div className="flex items-center gap-1 flex-1 max-w-sm min-w-27.5 sm:min-w-45">
        <div className="relative flex-1">
          <Search className="w-3.5 h-3.5 absolute left-2 top-1/2 -translate-y-1/2 opacity-50 pointer-events-none" />
          <input
            type="search"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={t(
              "reader.grid.search_placeholder",
              "Find in sheet...",
            )}
            aria-label={t("reader.grid.search_placeholder", "Find in sheet...")}
            className="w-full pl-7 pr-2 py-1 rounded border text-xs bg-transparent border-current/20 focus:outline-none focus:border-emerald-500"
          />
        </div>
        {searchQuery.trim() !== "" && (
          <>
            <span className="px-1.5 opacity-80 whitespace-nowrap tabular-nums">
              {matchCount > 0
                ? t("reader.grid.search_matches", "{{current}} / {{total}}", {
                    current: activeMatchIdx + 1,
                    total: matchCount,
                  })
                : "0 / 0"}
            </span>
            <button
              type="button"
              onClick={onPrevMatch}
              disabled={matchCount === 0}
              title={t("reader.grid.prev_match", "Previous match")}
              aria-label={t("reader.grid.prev_match", "Previous match")}
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 disabled:opacity-30"
            >
              <ChevronUp className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={onNextMatch}
              disabled={matchCount === 0}
              title={t("reader.grid.next_match", "Next match")}
              aria-label={t("reader.grid.next_match", "Next match")}
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 disabled:opacity-30"
            >
              <ChevronDown className="w-3.5 h-3.5" />
            </button>
          </>
        )}
      </div>

      {/* View & display toggles */}
      <div className="flex items-center gap-1 flex-nowrap sm:flex-wrap overflow-x-auto no-scrollbar max-w-full">
        <button
          type="button"
          onClick={onToggleFormulas}
          aria-pressed={showFormulas}
          title={t("reader.grid.toggle_formulas", "Show formulas")}
          className={`inline-flex items-center gap-1 px-2 py-1 rounded border transition-colors ${
            showFormulas
              ? "bg-emerald-600 text-white border-emerald-600"
              : "border-current/20 hover:bg-black/5 dark:hover:bg-white/10"
          }`}
        >
          <Sigma className="w-3.5 h-3.5" />
          <span className="hidden sm:inline">fx</span>
        </button>

        <button
          type="button"
          onClick={onToggleWrap}
          aria-pressed={wrapText}
          title={t("reader.grid.toggle_wrap", "Wrap text")}
          className={`p-1.5 rounded border transition-colors ${
            wrapText
              ? "bg-emerald-600 text-white border-emerald-600"
              : "border-current/20 hover:bg-black/5 dark:hover:bg-white/10"
          }`}
        >
          <WrapText className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={onToggleGridLines}
          aria-pressed={showGridLines}
          title={t("reader.grid.toggle_gridlines", "Toggle gridlines")}
          className={`p-1.5 rounded border transition-colors ${
            showGridLines
              ? "bg-emerald-600 text-white border-emerald-600"
              : "border-current/20 hover:bg-black/5 dark:hover:bg-white/10"
          }`}
        >
          <Grid className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={onToggleCharts}
          aria-pressed={showCharts}
          title={t("reader.grid.toggle_charts", "Charts & Media")}
          className={`inline-flex items-center gap-1 px-2 py-1 rounded border transition-colors ${
            showCharts
              ? "bg-emerald-600 text-white border-emerald-600"
              : "border-current/20 hover:bg-black/5 dark:hover:bg-white/10"
          }`}
        >
          <BarChart3 className="w-3.5 h-3.5" />
          {mediaCount > 0 && (
            <span className="px-1 rounded-full text-[10px] bg-black/15 dark:bg-white/20">
              {mediaCount}
            </span>
          )}
        </button>

        <div className="flex items-center border border-current/20 rounded overflow-hidden">
          <button
            type="button"
            onClick={onZoomOut}
            title={t("reader.grid.zoom_out", "Zoom out")}
            aria-label={t("reader.grid.zoom_out", "Zoom out")}
            className="p-1.5 hover:bg-black/5 dark:hover:bg-white/10"
          >
            <ZoomOut className="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            onClick={onResetZoom}
            title={t("reader.grid.reset_zoom", "Reset zoom")}
            className="px-1.5 py-1 tabular-nums hover:bg-black/5 dark:hover:bg-white/10"
          >
            {Math.round(zoom * 100)}%
          </button>
          <button
            type="button"
            onClick={onZoomIn}
            title={t("reader.grid.zoom_in", "Zoom in")}
            aria-label={t("reader.grid.zoom_in", "Zoom in")}
            className="p-1.5 hover:bg-black/5 dark:hover:bg-white/10"
          >
            <ZoomIn className="w-3.5 h-3.5" />
          </button>
        </div>

        <button
          type="button"
          onClick={onToggleFullscreen}
          title={
            isFullscreen
              ? t("reader.grid.exit_fullscreen", "Exit fullscreen")
              : t("reader.grid.fullscreen", "Fullscreen")
          }
          aria-label={
            isFullscreen
              ? t("reader.grid.exit_fullscreen", "Exit fullscreen")
              : t("reader.grid.fullscreen", "Fullscreen")
          }
          className="p-1.5 rounded border border-current/20 hover:bg-black/5 dark:hover:bg-white/10"
        >
          {isFullscreen ? (
            <Minimize2 className="w-3.5 h-3.5" />
          ) : (
            <Maximize2 className="w-3.5 h-3.5" />
          )}
        </button>
      </div>
    </div>
  );
};
