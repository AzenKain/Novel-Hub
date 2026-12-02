import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronDown,
  ExternalLink,
  Filter,
} from "lucide-react";
import type {
  GridCanvasProps,
  GridCell,
  GridMerge,
  GridObjectLayoutOverride,
  GridRow,
  GridStyle,
} from "@/types";
import { sanitizeSafeHref } from "@/utils/readerHtml";
import { GridAutoFilterMenu } from "./GridAutoFilterMenu";
import { GridFloatingObjectsLayer } from "./GridFloatingObjectsLayer";
import {
  cellAddress,
  colToLetters,
  formatBorderCss,
  getAutoFilterChoices,
  getSheetAutoFilterRange,
  resolveColWidths,
} from "./gridUtils";

const BASE_ROW_HEADER_WIDTH = 48;
const BASE_COL_HEADER_HEIGHT = 28;
const OVERSCAN_ROWS = 10;
const OVERSCAN_COLS = 6;

function liftDarkModeInk(color: string): string {
  const m = /^#?([0-9a-f]{6}|[0-9a-f]{3})$/i.exec(color.trim());
  if (!m) return color;
  let hex = m[1];
  if (hex.length === 3) {
    hex = hex[0] + hex[0] + hex[1] + hex[1] + hex[2] + hex[2];
  }
  const r = parseInt(hex.slice(0, 2), 16) / 255;
  const g = parseInt(hex.slice(2, 4), 16) / 255;
  const b = parseInt(hex.slice(4, 6), 16) / 255;
  const relLum = 0.299 * r + 0.587 * g + 0.114 * b;
  if (relLum >= 0.35) return color;

  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  let h = 0;
  let s = 0;
  if (max !== min) {
    const d = max - min;
    const l = (max + min) / 2;
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    switch (max) {
      case r:
        h = (g - b) / d + (g < b ? 6 : 0);
        break;
      case g:
        h = (b - r) / d + 2;
        break;
      default:
        h = (r - g) / d + 4;
        break;
    }
    h /= 6;
  }
  const targetL = 0.78;
  const hue2rgb = (p: number, q: number, t: number) => {
    let tt = t;
    if (tt < 0) tt += 1;
    if (tt > 1) tt -= 1;
    if (tt < 1 / 6) return p + (q - p) * 6 * tt;
    if (tt < 1 / 2) return q;
    if (tt < 2 / 3) return p + (q - p) * (2 / 3 - tt) * 6;
    return p;
  };
  let nr = targetL;
  let ng = targetL;
  let nb = targetL;
  if (s > 0) {
    const q = targetL < 0.5 ? targetL * (1 + s) : targetL + s - targetL * s;
    const p = 2 * targetL - q;
    nr = hue2rgb(p, q, h + 1 / 3);
    ng = hue2rgb(p, q, h);
    nb = hue2rgb(p, q, h - 1 / 3);
  }
  const toHex = (v: number) =>
    Math.round(Math.max(0, Math.min(255, v * 255)))
      .toString(16)
      .padStart(2, "0");
  return `#${toHex(nr)}${toHex(ng)}${toHex(nb)}`;
}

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
  allRows,
  activeFilters,
  scrollToRowSignal,
  onSelectCell,
  onToggleSort,
  onSetSort,
  onApplyColumnFilter,
  onResizeCol,
  onNavigateInternalLink,
  onImageClick,
}) => {
  const scrollRef = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [scrollLeft, setScrollLeft] = useState(0);
  const [viewportH, setViewportH] = useState(600);
  const [viewportW, setViewportW] = useState(1000);
  const [openFilterMenu, setOpenFilterMenu] = useState<{
    col: number;
    colLabel: string;
    anchorRect: {
      top: number;
      left: number;
      bottom: number;
      right: number;
      width: number;
      height: number;
    };
  } | null>(null);
  const [objectOverrides, setObjectOverrides] = useState<
    Record<string, GridObjectLayoutOverride>
  >({});

  useEffect(() => {
    setOpenFilterMenu(null);
    setObjectOverrides({});
  }, [sheet.index]);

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
    const updateSize = () => {
      const rect = el.getBoundingClientRect();
      const w = el.clientWidth > 0 ? el.clientWidth : rect.width;
      const h = el.clientHeight > 0 ? el.clientHeight : rect.height;
      if (h > 0) {
        setViewportH(h);
      }
      if (w > 0) {
        setViewportW(w);
      }
    };
    updateSize();
    window.addEventListener("resize", updateSize);
    window.addEventListener("orientationchange", updateSize);
    const ro =
      typeof ResizeObserver !== "undefined"
        ? new ResizeObserver(updateSize)
        : null;
    ro?.observe(el);
    return () => {
      window.removeEventListener("resize", updateSize);
      window.removeEventListener("orientationchange", updateSize);
      ro?.disconnect();
    };
  }, []);

  const baseRowHeaderWidth =
    viewportW > 0 && viewportW < 520 ? 36 : BASE_ROW_HEADER_WIDTH;
  const rowHeaderWidth = Math.round(baseRowHeaderWidth * zoom);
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

  const rawFreezeRows = Math.max(0, sheet.freeze?.rows ?? 0);
  const freezeRowCount = useMemo(() => {
    if (rawFreezeRows <= 0 || viewportH <= 0) return rawFreezeRows;
    const maxFreezeH = viewportH * 0.55;
    const rowMap = new Map<number, GridRow>();
    for (const r of sheet.frozen_rows || []) {
      rowMap.set(r.r, r);
    }
    for (const r of rows) {
      if (r.r < rawFreezeRows) {
        rowMap.set(r.r, r);
      }
    }
    let sum = 0;
    let allowed = 0;
    const defBase = sheet.default_row_height_px || 22;
    for (let rIdx = 0; rIdx < rawFreezeRows; rIdx++) {
      const rObj = rowMap.get(rIdx);
      const h = rObj?.hidden
        ? 0
        : Math.round(
            (wrapText ? Math.max(rObj?.h || defBase, 26) : rObj?.h || defBase) *
              zoom,
          );
      if (sum + h > maxFreezeH && h > 0) break;
      sum += h;
      allowed++;
    }
    return allowed;
  }, [
    rawFreezeRows,
    viewportH,
    sheet.frozen_rows,
    rows,
    sheet.default_row_height_px,
    wrapText,
    zoom,
  ]);

  const rawFreezeCols = Math.min(colCount, Math.max(0, sheet.freeze?.cols ?? 0));
  const freezeColCount = useMemo(() => {
    if (rawFreezeCols <= 0 || viewportW <= 0) return rawFreezeCols;
    const maxFreezeW = viewportW * 0.55;
    let sum = rowHeaderWidth;
    let allowed = 0;
    for (let c = 0; c < rawFreezeCols; c++) {
      const cw = colWidths[c] || 0;
      if (sum + cw > maxFreezeW && cw > 0) break;
      sum += cw;
      allowed++;
    }
    return allowed;
  }, [rawFreezeCols, viewportW, rowHeaderWidth, colWidths]);
  const autoFilter = useMemo(() => getSheetAutoFilterRange(sheet), [sheet]);
  const hasActiveFilters = Boolean(
    activeFilters && Object.keys(activeFilters).length > 0,
  );

  const { frozenRows, bodyRows } = useMemo(() => {
    const frozenMap = new Map<number, GridRow>();
    if (freezeRowCount > 0 && sheet.frozen_rows) {
      for (const fr of sheet.frozen_rows) {
        if (fr.r < freezeRowCount) {
          frozenMap.set(fr.r, fr);
        }
      }
    }
    const rawBody: GridRow[] = [];
    for (const r of rows) {
      if (freezeRowCount > 0 && r.r < freezeRowCount) {
        frozenMap.set(r.r, r);
      } else {
        rawBody.push(r);
      }
    }
    const frozen =
      freezeRowCount > 0
        ? Array.from(frozenMap.values()).sort((a, b) => a.r - b.r)
        : [];

    // Keep exact caller order when sorting or filtering is active
    if (sortState != null || hasActiveFilters) {
      return { frozenRows: frozen, bodyRows: rawBody };
    }

    let maxObjRow = -1;
    if (!sheet.has_more) {
      const defH = sheet.default_row_height_px || 22;
      for (const ch of sheet.charts || []) {
        if (ch.anchor_row !== undefined || ch.anchor_col !== undefined) {
          const ar = ch.anchor_row ?? 0;
          const endR =
            ar +
            Math.ceil(((ch.anchor_dy_px || 0) + (ch.height_px || 300)) / defH) +
            1;
          if (endR > maxObjRow) maxObjRow = endR;
        }
      }
      for (const img of sheet.images || []) {
        if (img.anchor_row !== undefined || img.anchor_col !== undefined) {
          const ar = img.anchor_row ?? 0;
          const endR =
            ar +
            Math.ceil(((img.anchor_dy_px || 0) + (img.height_px || 220)) / defH) +
            1;
          if (endR > maxObjRow) maxObjRow = endR;
        }
      }
    }

    if (rawBody.length === 0 && maxObjRow < freezeRowCount) {
      return { frozenRows: frozen, bodyRows: rawBody };
    }

    const rowMap = new Map<number, GridRow>();
    for (const r of rawBody) {
      rowMap.set(r.r, r);
    }

    const firstBodyR =
      rawBody.length > 0
        ? (sheet.row_start ?? 0) === 0
          ? freezeRowCount
          : rawBody[0].r
        : freezeRowCount;
    let lastBodyR = rawBody.length > 0 ? rawBody[rawBody.length - 1].r : -1;
    if (!sheet.has_more) {
      lastBodyR = Math.max(lastBodyR, (sheet.max_row || 0) - 1, maxObjRow);
    }

    if (lastBodyR < firstBodyR) {
      return { frozenRows: frozen, bodyRows: rawBody };
    }

    const cappedLast = Math.min(lastBodyR, firstBodyR + 10000);
    const contiguous: GridRow[] = [];
    for (let rIdx = firstBodyR; rIdx <= cappedLast; rIdx++) {
      contiguous.push(rowMap.get(rIdx) ?? { r: rIdx, cells: [] });
    }
    if (lastBodyR > cappedLast) {
      for (const r of rawBody) {
        if (r.r > cappedLast) contiguous.push(r);
      }
    }
    return { frozenRows: frozen, bodyRows: contiguous };
  }, [
    rows,
    sheet.frozen_rows,
    sheet.has_more,
    sheet.max_row,
    sheet.row_start,
    sheet.default_row_height_px,
    sheet.charts,
    sheet.images,
    freezeRowCount,
    sortState,
    hasActiveFilters,
  ]);

  const rowHeightFor = (row: GridRow) => {
    if (row.hidden) return 0;
    const base = row.h || sheet.default_row_height_px || 22;
    const unscaled = wrapText ? Math.max(base, 26) : base;
    return Math.round(unscaled * zoom);
  };

  // Cumulative heights for frozen and virtualized body rows
  const {
    frozenOffsets,
    frozenIndexByRowNum,
    frozenHeightTotal,
    bodyOffsets,
    totalBodyHeight,
    bodyIndexByRowNum,
  } = useMemo(() => {
    const fOffsets = new Float64Array(frozenRows.length + 1);
    const fIdxMap = new Map<number, number>();
    for (let i = 0; i < frozenRows.length; i++) {
      fIdxMap.set(frozenRows[i].r, i);
      fOffsets[i + 1] = fOffsets[i] + rowHeightFor(frozenRows[i]);
    }
    const offsets = new Float64Array(bodyRows.length + 1);
    const idxMap = new Map<number, number>();
    for (let i = 0; i < bodyRows.length; i++) {
      idxMap.set(bodyRows[i].r, i);
      offsets[i + 1] = offsets[i] + rowHeightFor(bodyRows[i]);
    }
    return {
      frozenOffsets: fOffsets,
      frozenIndexByRowNum: fIdxMap,
      frozenHeightTotal: fOffsets[frozenRows.length],
      bodyOffsets: offsets,
      totalBodyHeight: offsets[bodyRows.length],
      bodyIndexByRowNum: idxMap,
    };
  }, [bodyRows, frozenRows, sheet.default_row_height_px, wrapText, zoom]);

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

  const { canvasContentWidth, canvasContentHeight } = useMemo(() => {
    const baseW = rowHeaderWidth + totalColsWidth;
    const baseH = colHeaderHeight + frozenHeightTotal + totalBodyHeight;
    if (sortState) {
      return { canvasContentWidth: baseW, canvasContentHeight: baseH };
    }
    let maxRight = baseW;
    let maxBottom = baseH;
    const defColW = Math.round((sheet.default_col_width_px || 96) * zoom);
    const colLeftAt = (c: number) =>
      c < colCount
        ? (colLeftOffsets[c] ?? rowHeaderWidth)
        : rowHeaderWidth + totalColsWidth + (c - colCount) * defColW;
    const rowTopCanvasAt = (ar: number) => {
      if (ar < freezeRowCount) {
        return (
          colHeaderHeight + (frozenOffsets[frozenIndexByRowNum.get(ar) ?? 0] ?? 0)
        );
      }
      const bi = bodyIndexByRowNum.get(ar);
      if (bi === undefined) return null;
      return colHeaderHeight + frozenHeightTotal + bodyOffsets[bi];
    };

    (sheet.charts || []).forEach((ch, idx) => {
      if (ch.anchor_row === undefined && ch.anchor_col === undefined) return;
      const ov = objectOverrides[`chart-${idx}`];
      const dx = Math.round(((ch.anchor_dx_px || 0) + (ov?.dx ?? 0)) * zoom);
      const dy = Math.round(((ch.anchor_dy_px || 0) + (ov?.dy ?? 0)) * zoom);
      const wPx = Math.max(
        180,
        Math.round((ov?.widthPx ?? ch.width_px ?? 480) * zoom),
      );
      const hPx = Math.max(
        140,
        Math.round((ov?.heightPx ?? ch.height_px ?? 300) * zoom),
      );
      const right =
        Math.max(rowHeaderWidth, colLeftAt(ch.anchor_col ?? 0) + dx) + wPx + 16;
      if (right > maxRight) maxRight = right;
      const topBase = rowTopCanvasAt(ch.anchor_row ?? 0);
      if (topBase !== null) {
        const bottom =
          Math.max(colHeaderHeight + frozenHeightTotal, topBase + dy) + hPx + 16;
        if (bottom > maxBottom) maxBottom = bottom;
      }
    });

    (sheet.images || []).forEach((img, idx) => {
      if (
        !img.asset_url ||
        (img.anchor_row === undefined && img.anchor_col === undefined)
      ) {
        return;
      }
      const ov = objectOverrides[`image-${idx}`];
      const dx = Math.round(((img.anchor_dx_px || 0) + (ov?.dx ?? 0)) * zoom);
      const dy = Math.round(((img.anchor_dy_px || 0) + (ov?.dy ?? 0)) * zoom);
      const wPx = Math.max(
        80,
        Math.round((ov?.widthPx ?? img.width_px ?? 260) * zoom),
      );
      const hPx = Math.max(
        60,
        Math.round((ov?.heightPx ?? img.height_px ?? 200) * zoom),
      );
      const right =
        Math.max(rowHeaderWidth, colLeftAt(img.anchor_col ?? 0) + dx) + wPx + 16;
      if (right > maxRight) maxRight = right;
      const topBase = rowTopCanvasAt(img.anchor_row ?? 0);
      if (topBase !== null) {
        const bottom =
          Math.max(colHeaderHeight + frozenHeightTotal, topBase + dy) + hPx + 16;
        if (bottom > maxBottom) maxBottom = bottom;
      }
    });

    return { canvasContentWidth: maxRight, canvasContentHeight: maxBottom };
  }, [
    rowHeaderWidth,
    totalColsWidth,
    colHeaderHeight,
    frozenHeightTotal,
    totalBodyHeight,
    sortState,
    sheet.default_col_width_px,
    sheet.charts,
    sheet.images,
    zoom,
    colCount,
    colLeftOffsets,
    freezeRowCount,
    frozenOffsets,
    frozenIndexByRowNum,
    bodyOffsets,
    bodyIndexByRowNum,
    objectOverrides,
  ]);

  const frozenColsWidth = useMemo(() => {
    let sum = 0;
    for (let c = 0; c < freezeColCount; c++) {
      sum += colWidths[c] || 0;
    }
    return sum;
  }, [colWidths, freezeColCount]);

  // Visible non-frozen columns via binary search for horizontal virtualization
  const { bodyStartCol, bodyEndCol, leftColSpacerW } = useMemo(() => {
    if (freezeColCount >= colCount) {
      return { bodyStartCol: colCount, bodyEndCol: colCount, leftColSpacerW: 0 };
    }
    const bodyBaseLeft = rowHeaderWidth + frozenColsWidth;
    const visLeft = bodyBaseLeft + Math.max(0, scrollLeft);
    const visRight = visLeft + Math.max(viewportW, 600);

    let lo = freezeColCount;
    let hi = colCount - 1;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (colLeftOffsets[mid] + colWidths[mid] <= visLeft) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    const start = Math.max(freezeColCount, lo - OVERSCAN_COLS);

    lo = start;
    hi = colCount;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (colLeftOffsets[mid] < visRight) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    const end = Math.min(colCount, Math.max(start, lo + OVERSCAN_COLS));
    const spacerW = Math.max(0, colLeftOffsets[start] - bodyBaseLeft);
    return { bodyStartCol: start, bodyEndCol: end, leftColSpacerW: spacerW };
  }, [
    freezeColCount,
    colCount,
    colLeftOffsets,
    colWidths,
    rowHeaderWidth,
    frozenColsWidth,
    scrollLeft,
    viewportW,
  ]);

  // Reset scroll offsets cleanly when switching sheet or row window unless a jump signal targets it
  useEffect(() => {
    if (
      scrollToRowSignal &&
      (scrollToRowSignal.sheetIndex === undefined ||
        scrollToRowSignal.sheetIndex === sheet.index) &&
      (bodyIndexByRowNum.has(scrollToRowSignal.row) ||
        scrollToRowSignal.row < freezeRowCount)
    ) {
      return;
    }
    setScrollTop(0);
    setScrollLeft(0);
    if (scrollRef.current) {
      scrollRef.current.scrollTop = 0;
      scrollRef.current.scrollLeft = 0;
    }
  }, [sheet.index, sheet.row_start]);

  // Scroll to cell/row when search, keyboard navigation, table jump, or internal link jumps
  useEffect(() => {
    if (!scrollToRowSignal || !scrollRef.current) return;
    if (
      scrollToRowSignal.sheetIndex !== undefined &&
      scrollToRowSignal.sheetIndex !== sheet.index
    ) {
      return;
    }
    const el = scrollRef.current;
    const bIdx = bodyIndexByRowNum.get(scrollToRowSignal.row);
    if (bIdx !== undefined) {
      const topPx = bodyOffsets[bIdx];
      const bottomPx = bodyOffsets[bIdx + 1];
      const effectiveH = el.clientHeight > 0 ? el.clientHeight : viewportH;
      const frozenOffset = colHeaderHeight + frozenHeightTotal;
      if (topPx < el.scrollTop) {
        el.scrollTop = Math.max(0, topPx);
      } else if (bottomPx + frozenOffset > el.scrollTop + effectiveH) {
        el.scrollTop = Math.max(0, bottomPx + frozenOffset - effectiveH);
      }
      setScrollTop(el.scrollTop);
    } else if (scrollToRowSignal.row < freezeRowCount) {
      el.scrollTop = 0;
      setScrollTop(0);
    }

    if (
      scrollToRowSignal.col !== undefined &&
      scrollToRowSignal.col >= freezeColCount &&
      scrollToRowSignal.col < colCount
    ) {
      const targetCol = scrollToRowSignal.col;
      const bodyBaseLeft = rowHeaderWidth + frozenColsWidth;
      const colLeft = colLeftOffsets[targetCol] - bodyBaseLeft;
      const colRight = colLeft + colWidths[targetCol];
      const effBodyW = Math.max(
        100,
        (el.clientWidth > 0 ? el.clientWidth : viewportW) - bodyBaseLeft,
      );
      if (colLeft < el.scrollLeft) {
        el.scrollLeft = Math.max(0, colLeft);
      } else if (colRight > el.scrollLeft + effBodyW) {
        el.scrollLeft = Math.max(0, colRight - effBodyW);
      }
      setScrollLeft(el.scrollLeft);
    }
  }, [scrollToRowSignal, sheet.index, sheet.row_start]);

  // Fast lookups for merges (preserve static/single-row merges when sorting/filtering), cell data by `(r,c)`, and search matches
  const { masterMerges, coveredSet } = useMemo(() => {
    const masters = new Map<string, GridMerge>();
    const covered = new Set<string>();
    if (sheet.merges) {
      const sortingOrFiltering = Boolean(sortState || hasActiveFilters);
      for (const m of sheet.merges) {
        if (
          sortingOrFiltering &&
          m.r1 !== m.r2 &&
          !(autoFilter && (m.r2 <= autoFilter.r1 || m.r1 > autoFilter.r2))
        ) {
          continue;
        }
        masters.set(`${m.r1}:${m.c1}`, m);
        for (let r = m.r1; r <= m.r2 && r - m.r1 < 100; r++) {
          for (let c = m.c1; c <= m.c2 && c - m.c1 < 64; c++) {
            covered.add(`${r}:${c}`);
          }
        }
      }
    }
    return { masterMerges: masters, coveredSet: covered };
  }, [sheet.merges, sortState, hasActiveFilters, autoFilter]);

  const rowByNum = useMemo(() => {
    const map = new Map<number, GridRow>();
    if (sheet.carry_rows) {
      for (const r of sheet.carry_rows) {
        map.set(r.r, r);
      }
    }
    for (const r of frozenRows) {
      map.set(r.r, r);
    }
    for (const r of rows) {
      map.set(r.r, r);
    }
    return map;
  }, [sheet.carry_rows, frozenRows, rows]);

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
    overflowWidth?: number,
  ) => {
    const key = `${rowNum}:${colIdx}`;
    const isSelected =
      selectedPos?.row === rowNum && selectedPos?.col === colIdx;
    const isMatch = matchSet.has(key);
    const isActiveMatch = activeMatchKey === key;

    const rawDisplay =
      showFormulas && cell?.f
        ? `=${cell.f}`
        : !showFormulas && cell?.db?.v === false
          ? ""
          : cell?.d ?? "";

    const rawAlign =
      st?.h_align ||
      (cell && (cell.t === "number" || cell.t === "date") && !showFormulas
        ? "right"
        : cell?.t === "bool" || cell?.t === "error"
          ? "center"
          : "left");
    const isCenterContinuous = rawAlign === "centerContinuous";
    const textAlign = isCenterContinuous ? "center" : rawAlign;

    const cellBg = isActiveMatch
      ? "rgba(245, 158, 11, 0.38)"
      : isMatch
        ? "rgba(251, 191, 36, 0.22)"
        : cell?.bg || st?.fill_color || (isFrozenCell ? "var(--grid-bg)" : undefined);

    const explicitFill = Boolean(cell?.bg || st?.fill_color);
    const condColor = cell?.dc;
    const resolvedStyleInk =
      st?.font_color && isDarkTheme && !explicitFill
        ? liftDarkModeInk(st.font_color)
        : st?.font_color;
    const textColor =
      condColor ||
      (resolvedStyleInk
        ? resolvedStyleInk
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

    const canOverflowRight = Boolean(
      overflowWidth &&
        overflowWidth > 0 &&
        !wrapText &&
        !st?.wrap_text &&
        textAlign !== "right" &&
        !cell?.hl &&
        !(
          autoFilter &&
          rowNum === autoFilter.r1 &&
          colIdx >= autoFilter.c1 &&
          colIdx <= autoFilter.c2
        ) &&
        rawDisplay,
    );
    const hasRotation = Boolean(
      st?.rotation && st.rotation !== 0 && Math.abs(st.rotation) <= 90,
    );
    const isAutoFilterCell = Boolean(
      autoFilter &&
        rowNum === autoFilter.r1 &&
        colIdx >= autoFilter.c1 &&
        colIdx <= autoFilter.c2,
    );
    const isColFiltered = Boolean(
      isAutoFilterCell && activeFilters && activeFilters[colIdx] !== undefined,
    );
    const isColSorted = Boolean(isAutoFilterCell && sortState?.col === colIdx);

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
        className={`grid-reader-cell relative px-1.5 select-text cursor-cell flex items-center ${
          canOverflowRight ? "overflow-visible" : "overflow-hidden"
        } ${
          wrapText || st?.wrap_text
            ? "whitespace-normal break-words leading-tight"
            : "whitespace-nowrap text-ellipsis"
        } ${leftStickyPx !== undefined ? "sticky" : ""}`}
        style={{
          width,
          height,
          flexShrink: 0,
          left: leftStickyPx,
          zIndex: canOverflowRight ? (zIdx || 1) + 2 : zIdx,
          justifyContent:
            textAlign === "right"
              ? "flex-end"
              : textAlign === "center"
                ? isCenterContinuous && canOverflowRight
                  ? "flex-start"
                  : "center"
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
        {cell?.db && !showFormulas && cell.db.p > 0 && (
          <div
            data-testid="grid-cell-databar"
            aria-hidden="true"
            className="pointer-events-none absolute top-[2px] bottom-[2px] left-[2px] rounded-[2px]"
            style={{
              width: `calc(${(Math.max(0, Math.min(1, cell.db.p)) * 100).toFixed(2)}% - 4px)`,
              background: `linear-gradient(90deg, ${cell.db.c} 0%, ${cell.db.c}33 100%)`,
              zIndex: 0,
            }}
          />
        )}
        {cell?.hl && sanitizeSafeHref(cell.hl) ? (
          cell.hl.trim().startsWith("#") ? (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                const parsed = parseInternalHref(cell.hl!.trim());
                onNavigateInternalLink?.(parsed.sheetName, parsed.cellRef);
              }}
              className="relative z-[1] inline-flex items-center gap-1 underline text-emerald-600 dark:text-emerald-400 hover:opacity-80 truncate text-left"
            >
              <span className="truncate">{rawDisplay || cell.hl}</span>
            </button>
          ) : (
            <a
              href={sanitizeSafeHref(cell.hl)}
              target="_blank"
              rel="noopener noreferrer"
              onClick={(e) => e.stopPropagation()}
              className="relative z-[1] inline-flex items-center gap-1 underline text-emerald-600 dark:text-emerald-400 hover:opacity-80 truncate"
            >
              <span className="truncate">{rawDisplay || cell.hl}</span>
              <ExternalLink className="w-2.5 h-2.5 shrink-0" />
            </a>
          )
        ) : (
          <span
            className={
              canOverflowRight
                ? "relative z-[2] pointer-events-none"
                : `relative z-[1] truncate w-full ${isAutoFilterCell ? "pr-5" : ""}`
            }
            style={{
              textAlign: textAlign as React.CSSProperties["textAlign"],
              ...(canOverflowRight
                ? {
                    display: "inline-block",
                    maxWidth: Math.max(width - 8, width + (overflowWidth || 0) - 8),
                    width: isCenterContinuous
                      ? Math.max(width - 8, width + (overflowWidth || 0) - 8)
                      : "max-content",
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                    whiteSpace: "nowrap",
                  }
                : {}),
              ...(hasRotation
                ? {
                    display: "inline-block",
                    transform: `rotate(${-(st?.rotation || 0)}deg)`,
                    transformOrigin: "center center",
                  }
                : {}),
            }}
          >
            {rawDisplay}
          </span>
        )}

        {isAutoFilterCell && (
          <button
            type="button"
            data-testid="grid-autofilter-btn"
            data-col={colIdx}
            aria-label={t("reader.grid.filter_menu", "Filter {{col}}", {
              col: rawDisplay || colToLetters(colIdx),
            })}
            title={t("reader.grid.filter_menu", "Filter {{col}}", {
              col: rawDisplay || colToLetters(colIdx),
            })}
            onClick={(e) => {
              e.stopPropagation();
              const rect = e.currentTarget.getBoundingClientRect();
              const headerLabel = rawDisplay || colToLetters(colIdx);
              setOpenFilterMenu((prev) =>
                prev && prev.col === colIdx
                  ? null
                  : {
                      col: colIdx,
                      colLabel: headerLabel,
                      anchorRect: {
                        top: rect.top,
                        left: rect.left,
                        bottom: rect.bottom,
                        right: rect.right,
                        width: rect.width,
                        height: rect.height,
                      },
                    },
              );
            }}
            className={`absolute right-0.5 top-1/2 -translate-y-1/2 z-[4] w-[18px] h-[18px] rounded-[2px] border flex items-center justify-center transition-colors cursor-pointer ${
              isColFiltered || isColSorted
                ? "bg-emerald-600 text-white border-emerald-500 hover:bg-emerald-700"
                : "bg-slate-200/90 text-slate-700 border-slate-400/70 hover:bg-slate-300"
            }`}
          >
            {isColFiltered ? (
              <Filter className="w-2.5 h-2.5" />
            ) : (
              <ChevronDown className="w-3 h-3" />
            )}
          </button>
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

  const renderRowColCell = (
    rowNum: number,
    h: number,
    cellMap: Map<number, GridCell>,
    isFrozenRow: boolean,
    cIdx: number,
  ) => {
    const cw = colWidths[cIdx];
    if (!cw || cw <= 0) return null;
    const key = `${rowNum}:${cIdx}`;
    if (coveredSet.has(key) && !masterMerges.has(key)) {
      return (
        <div
          key={cIdx}
          style={{ width: cw, height: h, flexShrink: 0 }}
          aria-hidden="true"
        />
      );
    }
    // Merged master cells (both frozen and body) are painted unclipped in dedicated merge overlay layers.
    if (masterMerges.has(key)) {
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

    let overflowWidth = 0;
    const hasDisplay = Boolean((showFormulas && cell?.f) || cell?.d);
    const align =
      st?.h_align ||
      (cell && (cell.t === "number" || cell.t === "date") && !showFormulas
        ? "right"
        : "left");
    if (hasDisplay && !wrapText && !st?.wrap_text && align !== "right" && !cell?.hl) {
      const scanLimit = isFrozenCol
        ? Math.min(freezeColCount, cIdx + 12)
        : Math.min(colCount, cIdx + 12);
      for (let nc = cIdx + 1; nc < scanLimit; nc++) {
        if (coveredSet.has(`${rowNum}:${nc}`)) break;
        const nCell = cellMap.get(nc);
        if (nCell && (nCell.d !== "" || nCell.f)) break;
        overflowWidth += colWidths[nc] || 0;
      }
    }

    return renderCellContent(
      rowNum,
      cIdx,
      cell,
      st,
      cw,
      h,
      isFrozenRow || isFrozenCol,
      isFrozenCol ? colLeftOffsets[cIdx] : undefined,
      isFrozenCol ? 8 : 1,
      undefined,
      overflowWidth,
    );
  };

  const renderRowElement = (row: GridRow, topOffset: number, isFrozenRow: boolean) => {
    const h = rowHeightFor(row);
    if (h <= 0) return null;
    const cellMap = new Map<number, GridCell>();
    for (const cell of row.cells) {
      cellMap.set(cell.c, cell);
    }

    const frozenCells: React.ReactNode[] = [];
    for (let cIdx = 0; cIdx < freezeColCount; cIdx++) {
      frozenCells.push(renderRowColCell(row.r, h, cellMap, isFrozenRow, cIdx));
    }
    const bodyCells: React.ReactNode[] = [];
    for (let cIdx = bodyStartCol; cIdx < bodyEndCol; cIdx++) {
      bodyCells.push(renderRowColCell(row.r, h, cellMap, isFrozenRow, cIdx));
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
          zIndex: isFrozenRow ? undefined : 1,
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

        {frozenCells}
        {leftColSpacerW > 0 && (
          <div style={{ width: leftColSpacerW, height: h, flexShrink: 0 }} aria-hidden="true" />
        )}
        {bodyCells}
      </div>
    );
  };

  // Compute unclipped merged overlays for frozen header rows.
  const visibleFrozenMerges = useMemo(() => {
    if (!sheet.merges || sheet.merges.length === 0 || frozenRows.length === 0) {
      return [];
    }
    const sortingOrFiltering = Boolean(sortState || hasActiveFilters);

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
      if (m.r1 >= freezeRowCount) continue;
      if (
        sortingOrFiltering &&
        m.r1 !== m.r2 &&
        !(autoFilter && (m.r2 <= autoFilter.r1 || m.r1 > autoFilter.r2))
      ) {
        continue;
      }
      if (m.c1 >= freezeColCount && (m.c2 < bodyStartCol || m.c1 >= bodyEndCol)) {
        continue;
      }

      let startFi = frozenIndexByRowNum.get(m.r1);
      let firstRow = m.r1;
      if (startFi === undefined) {
        startFi = frozenRows.findIndex((fr) => fr.r >= m.r1 && fr.r <= m.r2);
        if (startFi === -1) continue;
        firstRow = frozenRows[startFi].r;
      }

      let width = 0;
      for (let mc = m.c1; mc <= m.c2 && mc < colWidths.length; mc++) {
        width += colWidths[mc];
      }
      if (width <= 0) continue;

      let height = 0;
      const lastFrozenRow = Math.min(m.r2, freezeRowCount - 1);
      for (let mr = firstRow; mr <= lastFrozenRow; mr++) {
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
        top: frozenOffsets[startFi],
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
    hasActiveFilters,
    autoFilter,
    sheet.merges,
    sheet.default_row_height_px,
    frozenRows,
    freezeRowCount,
    freezeColCount,
    bodyStartCol,
    bodyEndCol,
    frozenIndexByRowNum,
    frozenOffsets,
    colWidths,
    colLeftOffsets,
    rowHeaderWidth,
    rowByNum,
    styles,
    wrapText,
    zoom,
  ]);

  // Compute unclipped merged overlays for non-frozen body ranges intersecting visible slice.
  const visibleBodyMerges = useMemo(() => {
    if (!sheet.merges || sheet.merges.length === 0 || bodyRows.length === 0) {
      return [];
    }
    const sortingOrFiltering = Boolean(sortState || hasActiveFilters);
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
      if (
        sortingOrFiltering &&
        m.r1 !== m.r2 &&
        !(autoFilter && (m.r2 <= autoFilter.r1 || m.r1 > autoFilter.r2))
      ) {
        continue;
      }
      if (!sortingOrFiltering && (m.r2 < visMinRow || m.r1 > visMaxRow)) {
        continue;
      }
      if (m.c1 >= freezeColCount && (m.c2 < bodyStartCol || m.c1 >= bodyEndCol)) {
        continue;
      }

      let startBi = bodyIndexByRowNum.get(m.r1);
      let firstVisibleRowNum = m.r1;
      if (sortingOrFiltering) {
        if (startBi === undefined || startBi < startBodyIdx || startBi >= endBodyIdx) {
          continue;
        }
      } else if (startBi === undefined) {
        if (m.r1 >= bodyRows[0].r) continue;
        startBi = bodyRows.findIndex((br) => br.r >= m.r1 && br.r <= m.r2);
        if (startBi === -1) continue;
        firstVisibleRowNum = bodyRows[startBi].r;
      }

      let width = 0;
      for (let mc = m.c1; mc <= m.c2 && mc < colWidths.length; mc++) {
        width += colWidths[mc];
      }
      if (width <= 0) continue;

      let height = 0;
      for (let mr = firstVisibleRowNum; mr <= m.r2; mr++) {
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
    hasActiveFilters,
    autoFilter,
    sheet.merges,
    sheet.default_row_height_px,
    bodyRows,
    startBodyIdx,
    endBodyIdx,
    freezeRowCount,
    freezeColCount,
    bodyStartCol,
    bodyEndCol,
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

  if (rows.length === 0 && frozenRows.length === 0 && bodyRows.length === 0) {
    return (
      <div className="flex-1 flex items-center justify-center text-sm opacity-60 p-8">
        {t("reader.grid.empty_sheet", "This worksheet is empty.")}
      </div>
    );
  }

  const renderColumnHeader = (cIdx: number) => {
    const cw = colWidths[cIdx];
    if (!cw || cw <= 0) return null;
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
  };

  const frozenHeaders: React.ReactNode[] = [];
  for (let cIdx = 0; cIdx < freezeColCount; cIdx++) {
    frozenHeaders.push(renderColumnHeader(cIdx));
  }
  const bodyHeaders: React.ReactNode[] = [];
  for (let cIdx = bodyStartCol; cIdx < bodyEndCol; cIdx++) {
    bodyHeaders.push(renderColumnHeader(cIdx));
  }

  return (
    <div
      ref={scrollRef}
      role="grid"
      aria-label={sheet.name}
      aria-rowcount={rows.length}
      aria-colcount={colCount}
      onScroll={(e) => {
        setScrollTop(e.currentTarget.scrollTop);
        setScrollLeft(e.currentTarget.scrollLeft);
      }}
      className="grid-reader-canvas flex-1 overflow-auto relative select-none focus:outline-none"
    >
      <div
        style={{
          width: canvasContentWidth,
          height: canvasContentHeight,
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
          {frozenHeaders}
          {leftColSpacerW > 0 && (
            <div style={{ width: leftColSpacerW, height: colHeaderHeight, flexShrink: 0 }} aria-hidden="true" />
          )}
          {bodyHeaders}
        </div>

        {/* Sticky Frozen Header Rows & Merged Overlay Layer */}
        {frozenRows.length > 0 && (
          <div
            className="sticky left-0"
            style={{
              top: colHeaderHeight,
              zIndex: 20,
              height: 0,
            }}
          >
            {frozenRows.map((fr, idx) =>
              renderRowElement(fr, frozenOffsets[idx], true),
            )}
            {visibleFrozenMerges.map((vm) =>
              renderCellContent(
                vm.merge.r1,
                vm.merge.c1,
                vm.cell,
                vm.style,
                vm.width,
                vm.height,
                true,
                undefined,
                vm.merge.c1 < freezeColCount ? 22 : 18,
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
        )}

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

          {/* Anchored Floating Charts & Images Overlay (draggable & resizable) */}
          {!sortState &&
            ((sheet.charts && sheet.charts.length > 0) ||
              (sheet.images && sheet.images.length > 0)) && (
              <GridFloatingObjectsLayer
                t={t}
                sheet={sheet}
                zoom={zoom}
                colCount={colCount}
                rowHeaderWidth={rowHeaderWidth}
                totalColsWidth={totalColsWidth}
                colLeftOffsets={colLeftOffsets}
                freezeRowCount={freezeRowCount}
                frozenOffsets={frozenOffsets}
                frozenIndexByRowNum={frozenIndexByRowNum}
                frozenHeightTotal={frozenHeightTotal}
                bodyOffsets={bodyOffsets}
                bodyIndexByRowNum={bodyIndexByRowNum}
                overrides={objectOverrides}
                onChangeOverride={(key, next) =>
                  setObjectOverrides((prev) => ({ ...prev, [key]: next }))
                }
                onResetOverride={(key) =>
                  setObjectOverrides((prev) => {
                    const copy = { ...prev };
                    delete copy[key];
                    return copy;
                  })
                }
                onImageClick={onImageClick}
              />
            )}
        </div>
      </div>

      {openFilterMenu && autoFilter && (
        <GridAutoFilterMenu
          t={t}
          theme={theme}
          col={openFilterMenu.col}
          colLabel={openFilterMenu.colLabel}
          anchorRect={openFilterMenu.anchorRect}
          options={getAutoFilterChoices(
            allRows ?? rows,
            autoFilter,
            openFilterMenu.col,
            activeFilters ?? {},
          )}
          selectedValues={activeFilters?.[openFilterMenu.col] ?? null}
          sortDirection={
            sortState?.col === openFilterMenu.col ? sortState.direction : null
          }
          onSort={(dir) => {
            if (onSetSort) {
              onSetSort({ col: openFilterMenu.col, direction: dir });
            } else {
              onToggleSort(openFilterMenu.col);
            }
          }}
          onApply={(allowed) =>
            onApplyColumnFilter?.(openFilterMenu.col, allowed)
          }
          onClear={() => onApplyColumnFilter?.(openFilterMenu.col, null)}
          onClose={() => setOpenFilterMenu(null)}
        />
      )}
    </div>
  );
};
