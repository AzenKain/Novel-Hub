import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Filter, X } from "lucide-react";
import { useGridQuery } from "@/hooks/useGridQuery";
import type {
  GridCell,
  GridCellPos,
  GridColumnFilters,
  GridReaderProps,
  GridSortState,
} from "@/types";
import { GridCanvas } from "./GridCanvas";
import { GridChartsPanel } from "./GridChartsPanel";
import { GridFormulaBar } from "./GridFormulaBar";
import { GridSheetTabs } from "./GridSheetTabs";
import { GridToolbar } from "./GridToolbar";
import {
  applyAutoFilterAndSort,
  getSheetAutoFilterRange,
} from "./gridUtils";

const PAGE_ROW_LIMIT = 5000;

function parseCellAddressClient(ref: string): GridCellPos | null {
  const m = /^(\$?)([A-Za-z]{1,3})(\$?)([0-9]+)$/.exec(ref.trim());
  if (!m) return null;
  const colStr = m[2].toUpperCase();
  let col = 0;
  for (let i = 0; i < colStr.length; i++) {
    col = col * 26 + (colStr.charCodeAt(i) - 64);
  }
  col -= 1;
  const row = Number.parseInt(m[4], 10) - 1;
  if (col < 0 || row < 0) return null;
  return { row, col };
}

export const GridReader: React.FC<GridReaderProps> = ({
  bookId,
  fileId,
  title,
  theme,
  initialSheet,
  jumpToSheet,
  onJumpHandled,
  onSheetChange,
  onImageClick,
}) => {
  const { t } = useTranslation();

  // Keep undefined when caller did not explicitly specify an initialSheet so workbook's own active_sheet is respected,
  // while preserving explicit initialSheet === 1 saved reading progress.
  const [activeSheet, setActiveSheet] = useState<number | undefined>(() =>
    initialSheet != null && initialSheet >= 1 ? initialSheet - 1 : undefined,
  );
  const [rowStart, setRowStart] = useState(0);

  const {
    data: workbook,
    isLoading,
    isFetching,
    isError,
    refetch,
  } = useGridQuery(bookId, fileId, activeSheet, rowStart, PAGE_ROW_LIMIT);

  const [selectedPos, setSelectedPos] = useState<GridCellPos | null>({
    row: 0,
    col: 0,
  });
  const [searchQuery, setSearchQuery] = useState("");
  const [activeMatchIdx, setActiveMatchIdx] = useState(0);
  const [sortState, setSortState] = useState<GridSortState | null>(null);
  const [columnFilters, setColumnFilters] = useState<GridColumnFilters>({});
  const [showFormulas, setShowFormulas] = useState(false);
  const [wrapText, setWrapText] = useState(false);
  const [gridLinesOverride, setGridLinesOverride] = useState<boolean | null>(
    null,
  );
  const [showCharts, setShowCharts] = useState(false);
  const [zoom, setZoom] = useState(1);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [copied, setCopied] = useState(false);
  const [customColWidths, setCustomColWidths] = useState<Record<number, number>>(
    {},
  );
  const [scrollToRowSignal, setScrollToRowSignal] = useState<{
    row: number;
    col?: number;
    sheetIndex?: number;
    token: number;
  } | null>(null);

  const containerRef = useRef<HTMLDivElement>(null);
  const pendingJumpRef = useRef<{
    sheetIdx: number;
    row: number;
    col: number;
  } | null>(null);
  const onSheetChangeRef = useRef(onSheetChange);
  onSheetChangeRef.current = onSheetChange;

  useEffect(() => {
    setActiveSheet(
      initialSheet != null && initialSheet >= 1 ? initialSheet - 1 : undefined,
    );
    setRowStart(0);
    setColumnFilters({});
  }, [initialSheet, bookId, fileId]);

  useEffect(() => {
    if (jumpToSheet == null) return;
    const targetIdx = Math.max(0, jumpToSheet - 1);
    setActiveSheet(targetIdx);
    setRowStart(0);
    setSortState(null);
    setColumnFilters({});
    setSelectedPos({ row: 0, col: 0 });
    onJumpHandled?.();
  }, [jumpToSheet, onJumpHandled]);

  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(document.fullscreenElement === containerRef.current);
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  const sheetCount = workbook?.sheet_count ?? 0;
  const sheetData = workbook?.sheet;

  useEffect(() => {
    if (sheetCount > 0 && sheetData) {
      onSheetChangeRef.current?.(sheetData.index + 1, sheetCount);
    }
  }, [sheetData?.index, sheetCount]);

  const applySheetReset = useCallback((idx: number, clearPending: boolean) => {
    if (clearPending) {
      pendingJumpRef.current = null;
    }
    setActiveSheet(idx);
    setRowStart(0);
    setSortState(null);
    setColumnFilters({});
    setGridLinesOverride(null);
    setCustomColWidths({});
    setSelectedPos({ row: 0, col: 0 });
    setSearchQuery("");
    setActiveMatchIdx(0);
  }, []);

  const handleSelectSheet = useCallback(
    (idx: number) => {
      applySheetReset(idx, true);
    },
    [applySheetReset],
  );

  const handleNavigateInternalLink = useCallback(
    (sheetName: string | null, cellRef: string) => {
      const targetPos = parseCellAddressClient(cellRef);
      let targetSheetIdx = sheetData?.index ?? 0;
      if (sheetName && workbook?.sheets) {
        const match = workbook.sheets.find(
          (s) => s.name.toLowerCase() === sheetName.toLowerCase(),
        );
        if (match) {
          targetSheetIdx = match.index;
        }
      }
      const targetRow = targetPos?.row ?? 0;
      const targetCol = targetPos?.col ?? 0;
      const targetPageStart =
        Math.floor(targetRow / PAGE_ROW_LIMIT) * PAGE_ROW_LIMIT;

      if (targetSheetIdx !== sheetData?.index) {
        if (targetPos) {
          pendingJumpRef.current = {
            sheetIdx: targetSheetIdx,
            row: targetRow,
            col: targetCol,
          };
        }
        applySheetReset(targetSheetIdx, false);
        if (targetPageStart > 0) {
          setRowStart(targetPageStart);
        }
        return;
      }

      if (!targetPos) return;
      const rowInCurrentWindow =
        Boolean(sheetData?.rows?.some((r) => r.r === targetPos.row)) ||
        Boolean(sheetData?.frozen_rows?.some((r) => r.r === targetPos.row)) ||
        sheetData?.row_start === targetPageStart;

      if (!rowInCurrentWindow) {
        pendingJumpRef.current = {
          sheetIdx: targetSheetIdx,
          row: targetRow,
          col: targetCol,
        };
        setRowStart(targetPageStart);
        return;
      }

      setSelectedPos(targetPos);
      setScrollToRowSignal({
        row: targetPos.row,
        col: targetPos.col,
        sheetIndex: targetSheetIdx,
        token: Date.now(),
      });
    },
    [workbook?.sheets, sheetData, applySheetReset],
  );

  useEffect(() => {
    const pending = pendingJumpRef.current;
    if (!pending || !sheetData || sheetData.index !== pending.sheetIdx) return;
    const expectedPageStart =
      Math.floor(pending.row / PAGE_ROW_LIMIT) * PAGE_ROW_LIMIT;
    const hasRow =
      sheetData.rows?.some((r) => r.r === pending.row) ||
      sheetData.frozen_rows?.some((r) => r.r === pending.row) ||
      sheetData.row_start === expectedPageStart;
    if (!hasRow) return;

    pendingJumpRef.current = null;
    setSelectedPos({ row: pending.row, col: pending.col });
    setScrollToRowSignal({
      row: pending.row,
      col: pending.col,
      sheetIndex: sheetData.index,
      token: Date.now(),
    });
  }, [sheetData]);

  const autoFilterRange = useMemo(
    () => getSheetAutoFilterRange(sheetData),
    [sheetData],
  );

  const {
    rows: displayRows,
    filteredVisibleCount,
    filteredTotalCount,
  } = useMemo(() => {
    if (!sheetData?.rows) {
      return { rows: [], filteredVisibleCount: 0, filteredTotalCount: 0 };
    }
    return applyAutoFilterAndSort(
      sheetData.rows,
      sheetData,
      autoFilterRange,
      columnFilters,
      sortState,
    );
  }, [sheetData, autoFilterRange, columnFilters, sortState]);

  const handleApplyColumnFilter = useCallback(
    (col: number, allowedValues: string[] | null) => {
      setColumnFilters((prev) => {
        const next = { ...prev };
        if (allowedValues === null) {
          delete next[col];
        } else {
          next[col] = allowedValues;
        }
        return next;
      });
    },
    [],
  );

  const handleClearAllFilters = useCallback(() => {
    setColumnFilters({});
  }, []);

  const selectedCell = useMemo(() => {
    if (!selectedPos || !sheetData) return null;
    const sources = [
      sheetData.rows,
      sheetData.frozen_rows,
      sheetData.carry_rows,
    ];
    for (const src of sources) {
      const row = src?.find((r) => r.r === selectedPos.row);
      if (row) {
        return row.cells.find((c) => c.c === selectedPos.col) ?? null;
      }
    }
    return null;
  }, [selectedPos, sheetData]);

  const searchMatches: GridCellPos[] = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q || !displayRows.length) return [];
    const matches: GridCellPos[] = [];
    for (const r of displayRows) {
      for (const c of r.cells) {
        const hay = showFormulas && c.f ? `=${c.f}` : c.d || c.r || "";
        if (hay.toLowerCase().includes(q)) {
          matches.push({ row: r.r, col: c.c });
          if (matches.length >= 2000) return matches;
        }
      }
    }
    return matches;
  }, [searchQuery, displayRows, showFormulas]);

  useEffect(() => {
    setActiveMatchIdx(0);
    if (searchMatches.length > 0) {
      const first = searchMatches[0];
      setSelectedPos(first);
      setScrollToRowSignal({
        row: first.row,
        col: first.col,
        sheetIndex: sheetData?.index,
        token: Date.now(),
      });
    }
  }, [searchQuery, sheetData?.index]);

  const jumpToMatch = useCallback(
    (idx: number) => {
      if (searchMatches.length === 0) return;
      const wrapped =
        ((idx % searchMatches.length) + searchMatches.length) %
        searchMatches.length;
      setActiveMatchIdx(wrapped);
      const target = searchMatches[wrapped];
      setSelectedPos(target);
      setScrollToRowSignal({
        row: target.row,
        col: target.col,
        sheetIndex: sheetData?.index,
        token: Date.now(),
      });
    },
    [searchMatches],
  );

  const handleToggleSort = useCallback((col: number) => {
    setSortState((prev) => {
      if (!prev || prev.col !== col) return { col, direction: "asc" };
      if (prev.direction === "asc") return { col, direction: "desc" };
      return null;
    });
  }, []);

  const handleCopyCell = useCallback(() => {
    const val = selectedCell
      ? showFormulas && selectedCell.f
        ? `=${selectedCell.f}`
        : selectedCell.d || selectedCell.r || ""
      : "";
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
      void navigator.clipboard.writeText(val).catch(() => {});
    }
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  }, [selectedCell, showFormulas]);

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

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent<HTMLDivElement>) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.isContentEditable)
      ) {
        return;
      }
      if (!sheetData) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "c") {
        handleCopyCell();
        return;
      }

      const maxC = Math.max(0, sheetData.max_col - 1);
      const cur = selectedPos ?? { row: 0, col: 0 };
      const curIdx = displayRows.findIndex((r) => r.r === cur.row);

      let next: GridCellPos | null = null;
      switch (e.key) {
        case "ArrowRight":
        case "Tab":
          e.preventDefault();
          next = { row: cur.row, col: Math.min(maxC, cur.col + 1) };
          break;
        case "ArrowLeft":
          e.preventDefault();
          next = { row: cur.row, col: Math.max(0, cur.col - 1) };
          break;
        case "ArrowDown":
        case "Enter":
          e.preventDefault();
          if (curIdx >= 0 && curIdx + 1 < displayRows.length) {
            next = { row: displayRows[curIdx + 1].r, col: cur.col };
          }
          break;
        case "ArrowUp":
          e.preventDefault();
          if (curIdx > 0) {
            next = { row: displayRows[curIdx - 1].r, col: cur.col };
          }
          break;
      }
      if (next) {
        setSelectedPos(next);
        setScrollToRowSignal({
          row: next.row,
          col: next.col,
          sheetIndex: sheetData.index,
          token: Date.now(),
        });
      }
    },
    [sheetData, selectedPos, displayRows, handleCopyCell],
  );

  if (isLoading && !workbook) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-3 p-8 opacity-75">
        <div className="w-8 h-8 border-2 border-emerald-500 border-t-transparent rounded-full animate-spin" />
        <span className="text-sm">
          {t("reader.grid.loading", "Loading spreadsheet...")}
        </span>
      </div>
    );
  }

  if (isError || !workbook) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-sm opacity-80">
          {t("reader.grid.load_error", "Failed to load spreadsheet.")}
        </p>
        <button
          type="button"
          onClick={() => refetch()}
          className="px-4 py-1.5 rounded bg-emerald-600 text-white text-xs font-medium hover:bg-emerald-700"
        >
          {t("reader.grid.retry", "Retry")}
        </button>
      </div>
    );
  }

  if (!sheetData || workbook.sheets.length === 0) {
    return (
      <div className="flex-1 flex items-center justify-center p-8 text-sm opacity-70">
        {t("reader.grid.empty_workbook", "This workbook contains no worksheets.")}
      </div>
    );
  }

  const showGridLines =
    gridLinesOverride !== null ? gridLinesOverride : sheetData.show_grid_lines;
  const charts = sheetData.charts || [];
  const images = sheetData.images || [];
  const tables = sheetData.tables || [];
  const mediaCount = charts.length + images.length + tables.length;

  const activeFilterCount = Object.keys(columnFilters).length;

  return (
    <div
      ref={containerRef}
      tabIndex={0}
      onKeyDown={handleKeyDown}
      data-testid="grid-reader"
      data-fullscreen={isFullscreen ? "true" : "false"}
      data-theme={theme}
      aria-label={title || workbook.title}
      className={`grid-reader-root grid-theme-${theme} flex-1 flex flex-col w-full h-full overflow-hidden focus:outline-none ${
        isFullscreen ? "fixed inset-0 z-50 w-screen h-dvh" : "relative"
      }`}
    >
      <GridToolbar
        t={t}
        format={workbook.format}
        maxRow={sheetData.max_row}
        maxCol={sheetData.max_col}
        searchQuery={searchQuery}
        matchCount={searchMatches.length}
        activeMatchIdx={activeMatchIdx}
        showFormulas={showFormulas}
        wrapText={wrapText}
        showGridLines={showGridLines}
        showCharts={showCharts}
        mediaCount={mediaCount}
        zoom={zoom}
        isFullscreen={isFullscreen}
        warningsCount={workbook.warnings?.length ?? 0}
        onSearchChange={setSearchQuery}
        onPrevMatch={() => jumpToMatch(activeMatchIdx - 1)}
        onNextMatch={() => jumpToMatch(activeMatchIdx + 1)}
        onToggleFormulas={() => setShowFormulas((v) => !v)}
        onToggleWrap={() => setWrapText((v) => !v)}
        onToggleGridLines={() =>
          setGridLinesOverride((prev) =>
            prev === null ? !sheetData.show_grid_lines : !prev,
          )
        }
        onToggleCharts={() => setShowCharts((v) => !v)}
        onZoomIn={() => setZoom((z) => Math.min(2, Number((z + 0.1).toFixed(2))))}
        onZoomOut={() => setZoom((z) => Math.max(0.6, Number((z - 0.1).toFixed(2))))}
        onResetZoom={() => setZoom(1)}
        onToggleFullscreen={toggleFullscreen}
      />

      <GridFormulaBar
        t={t}
        selectedPos={selectedPos}
        selectedCell={selectedCell}
        showFormulas={showFormulas}
        copied={copied}
        onCopy={handleCopyCell}
      />

      {activeFilterCount > 0 && (
        <div
          data-testid="grid-filter-bar"
          className="flex items-center justify-between gap-2 px-3 py-1 text-xs border-b border-emerald-500/30 bg-emerald-500/10 shrink-0"
        >
          <span className="flex items-center gap-1.5 font-medium">
            <Filter className="w-3.5 h-3.5 text-emerald-500 shrink-0" />
            <span>
              {t(
                "reader.grid.filter_active_summary",
                "Filter active: {{visible}} of {{total}} rows",
                {
                  visible: filteredVisibleCount,
                  total: filteredTotalCount,
                },
              )}
            </span>
          </span>
          <button
            type="button"
            data-testid="grid-clear-all-filters"
            onClick={handleClearAllFilters}
            className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-emerald-600/20 hover:bg-emerald-600/30 text-emerald-700 dark:text-emerald-300 font-medium transition-colors"
          >
            <X className="w-3 h-3" />
            <span>{t("reader.grid.filter_clear_all", "Clear filters")}</span>
          </button>
        </div>
      )}

      {isFetching && (
        <div
          aria-hidden="true"
          className="h-0.5 w-full bg-emerald-500/30 overflow-hidden shrink-0"
        >
          <div className="h-full w-1/3 bg-emerald-500 animate-pulse" />
        </div>
      )}

      <div className="flex-1 flex min-h-0 overflow-hidden relative">
        <GridCanvas
          t={t}
          sheet={sheetData}
          rows={displayRows}
          allRows={sheetData.rows}
          styles={workbook.styles || []}
          theme={theme}
          zoom={zoom}
          showFormulas={showFormulas}
          wrapText={wrapText}
          showGridLines={showGridLines}
          selectedPos={selectedPos}
          searchMatches={searchMatches}
          activeMatchIdx={activeMatchIdx}
          sortState={sortState}
          activeFilters={columnFilters}
          customColWidths={customColWidths}
          scrollToRowSignal={scrollToRowSignal}
          onSelectCell={setSelectedPos}
          onToggleSort={handleToggleSort}
          onSetSort={setSortState}
          onApplyColumnFilter={handleApplyColumnFilter}
          onResizeCol={(col, w) =>
            setCustomColWidths((prev) => ({ ...prev, [col]: w }))
          }
          onNavigateInternalLink={handleNavigateInternalLink}
          onImageClick={onImageClick}
        />

        {showCharts && (
          <GridChartsPanel
            t={t}
            charts={charts}
            images={images}
            tables={tables}
            onSelectTable={(tableRef) => {
              const startRef = tableRef.split(":")[0]?.trim();
              if (startRef) {
                handleNavigateInternalLink(null, startRef);
              }
            }}
            onClose={() => setShowCharts(false)}
            onImageClick={onImageClick}
          />
        )}
      </div>

      <GridSheetTabs
        t={t}
        sheets={workbook.sheets}
        activeSheet={sheetData.index}
        sheetData={sheetData}
        onSelectSheet={handleSelectSheet}
        onPrevRows={() => setRowStart((s) => Math.max(0, s - PAGE_ROW_LIMIT))}
        onNextRows={() => {
          if (sheetData.has_more) {
            setRowStart(sheetData.row_start + sheetData.row_count);
          }
        }}
      />
    </div>
  );
};
