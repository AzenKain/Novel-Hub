import React, { useEffect, useMemo, useRef, useState } from "react";
import { ArrowDown, ArrowUp, ArrowUpDown, ExternalLink } from "lucide-react";
import type {
  GridCanvasProps,
  GridCell,
  GridMerge,
  GridRow,
  GridStyle,
} from "@/types";
import {
  cellAddress,
  colToLetters,
  formatBorderCss,
  resolveColWidths,
} from "./gridUtils";

const BASE_ROW_HEADER_WIDTH = 48;
const BASE_COL_HEADER_HEIGHT = 28;
const OVERSCAN_ROWS = 10;

function parseInternalHref(hl: string): { sheetName: string | null; cellRef: string } {
  const raw = hl.slice(1).trim();
  const bang = raw.lastIndexOf("!");
  if (bang < 0) {
    return { sheetName: null, cellRef: raw };
  }
  let sName = raw.slice(0, bang).trim();
  if (sName.startsWith("'") && sName.endsWith("'") && sName.length >= 2) {
    sName = sName.slice(1, -1).replace(/''/g, "'");
  }
  return { sheetName: sName || null, cellRef: raw.slice(bang + 1).trim() };
}

export const GridCanvas: React.FC<GridCanvasProps> = ({
  t,
  sheet,
  rows,
  styles,
  theme,
  zoom,
  showFormulas,
  wrapText,
  showGridLines,
  selectedPos,
  searchMatches,
  activeMatchIdx,
  sortState,
  customColWidths,
  scrollToRowSignal,
  onSelectCell,
  onToggleSort,
  onResizeCol,
  onNavigateInternalLink,
}) => {
  const scrollRef = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewportH, setViewportH] = useState(600);

  const isDarkTheme =
    theme === "dark" ||
    theme === "dim" ||
    theme === "coffee" ||
    theme === "custom";
  const gridBorderColor = isDarkTheme
    ? "rgba(148, 163, 184, 0.2)"
    : "rgba(15, 23, 42, 0.12)";

  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    const updateHeight = () => {
      if (el.clientHeight > 0) {
        setViewportH(el.clientHeight);
      }
    };
    updateHeight();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(updateHeight);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // Reset scroll offsets cleanly when switching sheet or row window
  useEffect(() => {
    setScrollTop(0);
    if (scrollRef.current) {
      scrollRef.current.scrollTop = 0;
      scrollRef.current.scrollLeft = 0;
    }
  }, [sheet.index, sheet.row_start]);

  const rowHeaderWidth = Math.round(BASE_ROW_HEADER_WIDTH * zoom);
  const colHeaderHeight = Math.round(BASE_COL_HEADER_HEIGHT * zoom);

  const colCount = Math.max(sheet.max_col, 1);
  const baseColWidths = useMemo(
    () =>
      resolveColWidths(
        colCount,
        sheet.default_col_width_px,
        sheet.cols,
        customColWidths,
      ),
    [colCount, sheet.default_col_width_px, sheet.cols, customColWidths],
  );

  // Scale widths directly by zoom instead of CSS transform so scroll extents and sticky panes stay exact!
  const colWidths = useMemo(
    () => baseColWidths.map((w) => (w <= 0 ? 0 : Math.round(w * zoom))),
    [baseColWidths, zoom],
  );

  const totalColsWidth = useMemo(
    () => colWidths.reduce((acc, w) => acc + w, 0),
    [colWidths],
  );

  const freezeRowCount = Math.max(0, sheet.freeze?.rows ?? 0);
  const freezeColCount = Math.min(
    colCount,
    Math.max(0, sheet.freeze?.cols ?? 0),
  );

  const { frozenRows, bodyRows } = useMemo(() => {
    if (freezeRowCount <= 0) {
      return { frozenRows: [] as GridRow[], bodyRows: rows };
    }
    const frozen: GridRow[] = [];
    const body: GridRow[] = [];
    for (const r of rows) {
      if (r.r < freezeRowCount) {
        frozen.push(r);
      } else {
        body.push(r);
      }
    }
    return { frozenRows: frozen, bodyRows: body };
  }, [rows, freezeRowCount]);

  const rowHeightFor = (row: GridRow) => {
    if (row.hidden) return 0;
    const base = row.h || sheet.default_row_height_px || 22;
    const unscaled = wrapText ? Math.max(base, 26) : base;
    return Math.round(unscaled * zoom);
  };

  // Cumulative heights for virtualized body rows
  const { bodyOffsets, totalBodyHeight, bodyIndexByRowNum, frozenHeightTotal } =
    useMemo(() => {
      const offsets = new Float64Array(bodyRows.length + 1);
      const idxMap = new Map<number, number>();
      for (let i = 0; i < bodyRows.length; i++) {
        idxMap.set(bodyRows[i].r, i);
        offsets[i + 1] = offsets[i] + rowHeightFor(bodyRows[i]);
      }
      const frozenSum = frozenRows.reduce((s, r) => s + rowHeightFor(r), 0);
      return {
        bodyOffsets: offsets,
        totalBodyHeight: offsets[bodyRows.length],
        bodyIndexByRowNum: idxMap,
        frozenHeightTotal: frozenSum,
      };
    }, [bodyRows, frozenRows, sheet.default_row_height_px, wrapText, zoom]);

  // Scroll to row when search or keyboard navigation jumps
  useEffect(() => {
    if (!scrollToRowSignal || !scrollRef.current) return;
    const bIdx = bodyIndexByRowNum.get(scrollToRowSignal.row);
    if (bIdx === undefined) return;
    const topPx = bodyOffsets[bIdx];
    const bottomPx = bodyOffsets[bIdx + 1];
    const el = scrollRef.current;
    const effectiveH = el.clientHeight > 0 ? el.clientHeight : viewportH;
    const frozenOffset = colHeaderHeight + frozenHeightTotal;
    if (topPx < el.scrollTop) {
      el.scrollTop = Math.max(0, topPx);
    } else if (bottomPx + frozenOffset > el.scrollTop + effectiveH) {
      el.scrollTop = Math.max(0, bottomPx + frozenOffset - effectiveH);
    }
  }, [scrollToRowSignal]);

  // Visible slice via binary search on scaled coordinates
  const { startBodyIdx, endBodyIdx } = useMemo(() => {
    if (bodyRows.length === 0) return { startBodyIdx: 0, endBodyIdx: 0 };
    const top = Math.max(0, scrollTop);
    const bottom = top + (viewportH || 600);

    let lo = 0;
    let hi = bodyRows.length - 1;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (bodyOffsets[mid + 1] <= top) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    const start = Math.max(0, lo - OVERSCAN_ROWS);

    lo = start;
    hi = bodyRows.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (bodyOffsets[mid] < bottom) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    const end = Math.min(bodyRows.length, lo + OVERSCAN_ROWS);
    return { startBodyIdx: start, endBodyIdx: Math.max(start, end) };
  }, [bodyRows.length, bodyOffsets, scrollTop, viewportH]);

  const colLeftOffsets = useMemo(() => {
    const out = new Array<number>(colCount).fill(rowHeaderWidth);
    for (let c = 1; c < colCount; c++) {
      out[c] = out[c - 1] + colWidths[c - 1];
    }
    return out;
  }, [colCount, colWidths, rowHeaderWidth]);

  // Fast lookups for merges (when not sorted), cell data by `(r,c)`, and search matches
  const { masterMerges, coveredSet } = useMemo(() => {
    const masters = new Map<string, GridMerge>();
    const covered = new Set<string>();
    if (!sortState && sheet.merges) {
      for (const m of sheet.merges) {
        masters.set(`${m.r1}:${m.c1}`, m);
        for (let r = m.r1; r <= m.r2 && r - m.r1 < 100; r++) {
          for (let c = m.c1; c <= m.c2 && c - m.c1 < 64; c++) {
            covered.add(`${r}:${c}`);
          }
        }
      }
    }
    return { masterMerges: masters, coveredSet: covered };
  }, [sheet.merges, sortState]);

  const rowByNum = useMemo(() => {
    const map = new Map<number, GridRow>();
    for (const r of rows) {
      map.set(r.r, r);
    }
    return map;
  }, [rows]);

  const matchSet = useMemo(() => {
    const s = new Set<string>();
    for (const m of searchMatches) {
      s.add(`${m.row}:${m.col}`);
    }
    return s;
  }, [searchMatches]);

  const activeMatchKey =
    activeMatchIdx >= 0 && activeMatchIdx < searchMatches.length
      ? `${searchMatches[activeMatchIdx].row}:${searchMatches[activeMatchIdx].col}`
      : "";

  const startResize = (colIdx: number, startX: number) => {
    const initialBaseW = baseColWidths[colIdx] || 96;
    const onMove = (ev: MouseEvent) => {
      const delta = (ev.clientX - startX) / zoom;
      onResizeCol(
        colIdx,
        Math.max(32, Math.min(600, Math.round(initialBaseW + delta))),
      );
    };
    const onUp = () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  };

  const renderCellContent = (
    rowNum: number,
    colIdx: number,
    cell: GridCell | undefined,
    st: GridStyle | undefined,
    width: number,
    height: number,
    isFrozenCell: boolean,
    leftStickyPx: number | undefined,
    zIdx: number,
    extraStyle?: React.CSSProperties,
  ) => {
    const key = `${rowNum}:${colIdx}`;
    const isSelected =
      selectedPos?.row === rowNum && selectedPos?.col === colIdx;
    const isMatch = matchSet.has(key);
    const isActiveMatch = activeMatchKey === key;

    const rawDisplay =
      showFormulas && cell?.f ? `=${cell.f}` : cell?.d ?? "";

    const textAlign =
      st?.h_align ||
      (cell && (cell.t === "number" || cell.t === "date") && !showFormulas
        ? "right"
        : cell?.t === "bool" || cell?.t === "error"
          ? "center"
          : "left");

    const cellBg = isActiveMatch
      ? "rgba(245, 158, 11, 0.38)"
      : isMatch
        ? "rgba(251, 191, 36, 0.22)"
        : st?.fill_color || (isFrozenCell ? "var(--grid-bg)" : undefined);

    const explicitFill = Boolean(st?.fill_color);
    const condColor = cell?.dc;
    const textColor =
      condColor ||
      (st?.font_color &&
      !(isDarkTheme && !explicitFill && st.font_color === "#000000")
        ? st.font_color
        : explicitFill && !st?.font_color
          ? "#111827"
          : cell?.t === "error"
            ? "#DC2626"
            : undefined);

    const decoration =
      [st?.underline ? "underline" : "", st?.strike ? "line-through" : ""]
        .filter(Boolean)
        .join(" ") || undefined;

    const baseGridBorder = showGridLines
      ? `1px solid ${gridBorderColor}`
      : "1px solid transparent";

    const fontPx = st?.font_size
      ? Math.max(9, Math.min(28, st.font_size * 1.15 * zoom))
      : Math.max(9, 12 * zoom);

    return (
      <div
        key={`${key}-cell`}
        role="gridcell"
        data-cell-addr={cellAddress(rowNum, colIdx)}
        onClick={() => onSelectCell({ row: rowNum, col: colIdx })}
        title={
          cell?.cm
            ? `${cell.cm.author ? `${cell.cm.author}: ` : ""}${cell.cm.text}`
            : rawDisplay || undefined
        }
        className={`grid-reader-cell relative px-1.5 select-text cursor-cell flex items-center overflow-hidden ${
          wrapText || st?.wrap_text
            ? "whitespace-normal break-words leading-tight"
            : "whitespace-nowrap text-ellipsis"
        } ${leftStickyPx !== undefined ? "sticky" : ""}`}
        style={{
          width,
          height,
          flexShrink: 0,
          left: leftStickyPx,
          zIndex: zIdx,
          justifyContent:
            textAlign === "right"
              ? "flex-end"
              : textAlign === "center"
                ? "center"
                : "flex-start",
          alignItems:
            st?.v_align === "top"
              ? "flex-start"
              : st?.v_align === "bottom"
                ? "flex-end"
                : "center",
          backgroundColor: cellBg,
          color: textColor,
          fontFamily: st?.font_name || undefined,
          fontSize: `${fontPx.toFixed(1)}px`,
          fontWeight: st?.bold ? 700 : undefined,
          fontStyle: st?.italic ? "italic" : undefined,
          textDecoration: decoration,
          paddingLeft: st?.indent ? `${(6 + st.indent * 10) * zoom}px` : undefined,
          borderTop: formatBorderCss(st?.border_top) ?? baseGridBorder,
          borderRight: formatBorderCss(st?.border_right) ?? baseGridBorder,
          borderBottom: formatBorderCss(st?.border_bottom) ?? baseGridBorder,
          borderLeft: formatBorderCss(st?.border_left) ?? baseGridBorder,
          boxShadow: isSelected
            ? "inset 0 0 0 2px #147A40"
            : isActiveMatch
              ? "inset 0 0 0 2px #D97706"
              : undefined,
          ...extraStyle,
        }}
      >
        {cell?.hl ? (
          cell.hl.startsWith("#") ? (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                const parsed = parseInternalHref(cell.hl!);
                onNavigateInternalLink?.(parsed.sheetName, parsed.cellRef);
              }}
              className="inline-flex items-center gap-1 underline text-emerald-600 dark:text-emerald-400 hover:opacity-80 truncate text-left"
            >
              <span className="truncate">{rawDisplay || cell.hl}</span>
            </button>
          ) : (
            <a
              href={cell.hl}
              target="_blank"
              rel="noopener noreferrer"
              onClick={(e) => e.stopPropagation()}
              className="inline-flex items-center gap-1 underline text-emerald-600 dark:text-emerald-400 hover:opacity-80 truncate"
            >
              <span className="truncate">{rawDisplay || cell.hl}</span>
              <ExternalLink className="w-2.5 h-2.5 shrink-0" />
            </a>
          )
        ) : (
          <span
            className="truncate w-full"
            style={{
              textAlign: textAlign as React.CSSProperties["textAlign"],
            }}
          >
            {rawDisplay}
          </span>
        )}

        {cell?.cm && (
          <span
            aria-label={t("reader.grid.comment", "Comment")}
            className="absolute top-0 right-0 w-0 h-0 border-t-[6px] border-l-[6px] border-t-amber-500 border-l-transparent pointer-events-none"
          />
        )}
      </div>
    );
  };

  const renderRowElement = (row: GridRow, topOffset: number, isFrozenRow: boolean) => {
    const h = rowHeightFor(row);
    if (h <= 0) return null;
    const cellMap = new Map<number, GridCell>();
    for (const cell of row.cells) {
      cellMap.set(cell.c, cell);
    }

    return (
      <div
        key={`${isFrozenRow ? "f" : "b"}-${row.r}`}
        role="row"
        aria-rowindex={row.r + 1}
        className="flex absolute left-0 right-0"
        style={{
          top: isFrozenRow ? topOffset : undefined,
          transform: !isFrozenRow ? `translateY(${topOffset}px)` : undefined,
          height: h,
          width: rowHeaderWidth + totalColsWidth,
          zIndex: isFrozenRow ? 15 : 1,
        }}
      >
        <div
          className="grid-reader-rowhdr sticky left-0 shrink-0 flex items-center justify-center text-[11px] font-mono select-none border-b border-r"
          style={{
            width: rowHeaderWidth,
            height: h,
            borderColor: gridBorderColor,
            zIndex: isFrozenRow ? 25 : 10,
          }}
        >
          {row.r + 1}
        </div>

        {colWidths.map((cw, cIdx) => {
          if (cw <= 0) return null;
          const key = `${row.r}:${cIdx}`;
          if (coveredSet.has(key) && !masterMerges.has(key)) {
            return (
              <div
                key={cIdx}
                style={{ width: cw, height: h, flexShrink: 0 }}
                aria-hidden="true"
              />
            );
          }
          // Body merges are painted unclipped in the dedicated merge overlay layer.
          if (!isFrozenRow && masterMerges.has(key)) {
            return (
              <div
                key={cIdx}
                style={{ width: cw, height: h, flexShrink: 0 }}
                aria-hidden="true"
              />
            );
          }

          const cell = cellMap.get(cIdx);
          const st =
            cell?.s !== undefined && cell.s >= 0 && cell.s < styles.length
              ? styles[cell.s]
              : undefined;
          const isFrozenCol = cIdx < freezeColCount;
          return renderCellContent(
            row.r,
            cIdx,
            cell,
            st,
            cw,
            h,
            isFrozenRow || isFrozenCol,
            isFrozenCol ? colLeftOffsets[cIdx] : undefined,
            isFrozenCol ? 8 : 1,
          );
        })}
      </div>
    );
  };

  // Compute unclipped merged overlays for non-frozen body ranges intersecting visible slice.
  const visibleBodyMerges = useMemo(() => {
    if (sortState || !sheet.merges || sheet.merges.length === 0 || bodyRows.length === 0) {
      return [];
    }
    const visMinRow = bodyRows[startBodyIdx]?.r ?? 0;
    const visMaxRow = bodyRows[Math.max(startBodyIdx, endBodyIdx - 1)]?.r ?? 0;

    const out: Array<{
      merge: GridMerge;
      top: number;
      left: number;
      width: number;
      height: number;
      cell?: GridCell;
      style?: GridStyle;
    }> = [];

    for (const m of sheet.merges) {
      if (m.r1 < freezeRowCount) continue; // Frozen header merges render inside frozen band
      if (m.r2 < visMinRow || m.r1 > visMaxRow) continue;
      const startBi = bodyIndexByRowNum.get(m.r1);
      if (startBi === undefined) continue;

      let width = 0;
      for (let mc = m.c1; mc <= m.c2 && mc < colWidths.length; mc++) {
        width += colWidths[mc];
      }
      if (width <= 0) continue;

      let height = 0;
      for (let mr = m.r1; mr <= m.r2; mr++) {
        const r = rowByNum.get(mr);
        height += r ? rowHeightFor(r) : Math.round((sheet.default_row_height_px || 22) * zoom);
      }
      if (height <= 0) continue;

      const masterRow = rowByNum.get(m.r1);
      const cell = masterRow?.cells.find((c) => c.c === m.c1);
      const st =
        cell?.s !== undefined && cell.s >= 0 && cell.s < styles.length
          ? styles[cell.s]
          : undefined;
      out.push({
        merge: m,
        top: bodyOffsets[startBi],
        left: colLeftOffsets[m.c1] ?? rowHeaderWidth,
        width,
        height,
        cell,
        style: st,
      });
    }
    return out;
  }, [
    sortState,
    sheet.merges,
    sheet.default_row_height_px,
    bodyRows,
    startBodyIdx,
    endBodyIdx,
    freezeRowCount,
    bodyIndexByRowNum,
    bodyOffsets,
    colWidths,
    colLeftOffsets,
    rowHeaderWidth,
    rowByNum,
    styles,
    wrapText,
    zoom,
  ]);

  if (rows.length === 0) {
    return (
      <div className="flex-1 flex items-center justify-center text-sm opacity-60 p-8">
        {t("reader.grid.empty_sheet", "This worksheet is empty.")}
      </div>
    );
  }

  let frozenTopAcc = colHeaderHeight;

  return (
    <div
      ref={scrollRef}
      role="grid"
      aria-label={sheet.name}
      aria-rowcount={rows.length}
      aria-colcount={colCount}
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
      className="grid-reader-canvas flex-1 overflow-auto relative select-none focus:outline-none"
    >
      <div
        style={{
          width: rowHeaderWidth + totalColsWidth,
          height: colHeaderHeight + frozenHeightTotal + totalBodyHeight,
          position: "relative",
        }}
      >
        {/* Sticky Column Headers */}
        <div
          className="grid-reader-colhdrs sticky top-0 left-0 flex border-b"
          style={{
            height: colHeaderHeight,
            width: rowHeaderWidth + totalColsWidth,
            borderColor: gridBorderColor,
            zIndex: 30,
          }}
        >
          <div
            className="grid-reader-corner sticky left-0 shrink-0 border-r"
            style={{
              width: rowHeaderWidth,
              height: colHeaderHeight,
              borderColor: gridBorderColor,
              zIndex: 35,
            }}
          />
          {colWidths.map((cw, cIdx) => {
            if (cw <= 0) return null;
            const sorted = sortState?.col === cIdx ? sortState.direction : null;
            const isFrozenCol = cIdx < freezeColCount;
            return (
              <div
                key={cIdx}
                role="columnheader"
                style={{
                  width: cw,
                  height: colHeaderHeight,
                  left: isFrozenCol ? colLeftOffsets[cIdx] : undefined,
                  borderColor: gridBorderColor,
                  zIndex: isFrozenCol ? 32 : 1,
                }}
                className={`relative shrink-0 border-r flex items-center justify-center text-[11px] font-semibold group ${
                  isFrozenCol ? "sticky" : ""
                }`}
              >
                <button
                  type="button"
                  onClick={() => onToggleSort(cIdx)}
                  title={
                    sorted === "asc"
                      ? t("reader.grid.sort_desc", "Sort descending")
                      : sorted === "desc"
                        ? t("reader.grid.clear_sort", "Clear sort")
                        : t("reader.grid.sort_asc", "Sort ascending")
                  }
                  className="w-full h-full px-2 flex items-center justify-center gap-1 hover:bg-black/5 dark:hover:bg-white/10"
                >
                  <span>{colToLetters(cIdx)}</span>
                  {sorted === "asc" ? (
                    <ArrowUp className="w-3 h-3 text-emerald-600" />
                  ) : sorted === "desc" ? (
                    <ArrowDown className="w-3 h-3 text-emerald-600" />
                  ) : (
                    <ArrowUpDown className="w-2.5 h-2.5 opacity-0 group-hover:opacity-45 transition-opacity" />
                  )}
                </button>
                <div
                  role="separator"
                  onMouseDown={(e) => {
                    e.stopPropagation();
                    startResize(cIdx, e.clientX);
                  }}
                  className="absolute top-0 right-0 w-1.5 h-full cursor-col-resize hover:bg-emerald-500/60"
                />
              </div>
            );
          })}
        </div>

        {/* Sticky Frozen Header Rows */}
        {frozenRows.map((fr) => {
          const top = frozenTopAcc;
          frozenTopAcc += rowHeightFor(fr);
          return (
            <div
              key={`fwrap-${fr.r}`}
              className="sticky left-0"
              style={{ top, zIndex: 20, height: 0 }}
            >
              {renderRowElement(fr, 0, true)}
            </div>
          );
        })}

        {/* Virtualized Scrolling Rows & Merged Overlay Layer */}
        <div
          className="relative"
          style={{
            marginTop: frozenHeightTotal,
            height: totalBodyHeight,
          }}
        >
          {bodyRows
            .slice(startBodyIdx, endBodyIdx)
            .map((r, relIdx) =>
              renderRowElement(r, bodyOffsets[startBodyIdx + relIdx], false),
            )}

          {visibleBodyMerges.map((vm) =>
            renderCellContent(
              vm.merge.r1,
              vm.merge.c1,
              vm.cell,
              vm.style,
              vm.width,
              vm.height,
              vm.merge.c1 < freezeColCount,
              undefined,
              6,
              {
                position: "absolute",
                top: vm.top,
                left: vm.left,
                backgroundColor:
                  vm.style?.fill_color || "var(--grid-bg, #ffffff)",
              },
            ),
          )}
        </div>
      </div>
    </div>
  );
};
