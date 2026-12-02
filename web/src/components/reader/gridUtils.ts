import type {
  GridBorderSide,
  GridCell,
  GridColDef,
  GridColumnFilters,
  GridFilterValueOption,
  GridRange,
  GridRow,
  GridSheetData,
  GridSortState,
} from "@/types";

export function colToLetters(col: number): string {
  if (col < 0) return "";
  let res = "";
  let n = col;
  while (n >= 0) {
    res = String.fromCharCode(65 + (n % 26)) + res;
    n = Math.floor(n / 26) - 1;
  }
  return res;
}

export function cellAddress(row: number, col: number): string {
  return `${colToLetters(col)}${row + 1}`;
}

export function resolveColWidths(
  maxCol: number,
  defaultPx: number,
  defs?: GridColDef[],
  customWidths?: Record<number, number>,
): number[] {
  const count = Math.max(maxCol, 1);
  const widths = new Array<number>(count).fill(defaultPx || 96);
  if (defs) {
    for (const d of defs) {
      const start = Math.max(0, d.start);
      const end = Math.min(count - 1, d.end);
      for (let c = start; c <= end; c++) {
        if (d.hidden) {
          widths[c] = 0;
        } else if (d.width_px > 0) {
          widths[c] = d.width_px;
        }
      }
    }
  }
  if (customWidths) {
    for (const [colStr, w] of Object.entries(customWidths)) {
      const idx = Number(colStr);
      if (idx >= 0 && idx < count && Number.isFinite(w) && w >= 28) {
        widths[idx] = w;
      }
    }
  }
  return widths;
}

export function formatBorderCss(
  side?: GridBorderSide,
  fallbackColor = "rgba(148,163,184,0.35)",
): string | undefined {
  if (!side) return undefined;
  const color = side.color || fallbackColor;
  switch (side.style) {
    case "medium":
      return `2px solid ${color}`;
    case "thick":
      return `3px solid ${color}`;
    case "dashed":
      return `1px dashed ${color}`;
    case "dotted":
      return `1px dotted ${color}`;
    case "double":
      return `3px double ${color}`;
    default:
      return `1px solid ${color}`;
  }
}

export function compareGridCells(
  a: GridCell | undefined,
  b: GridCell | undefined,
  dir: "asc" | "desc",
): number {
  const mult = dir === "asc" ? 1 : -1;
  const emptyA = !a || a.t === "empty" || a.d === "";
  const emptyB = !b || b.t === "empty" || b.d === "";
  if (emptyA && emptyB) return 0;
  if (emptyA) return 1;
  if (emptyB) return -1;

  if (
    (a.t === "number" || a.t === "date") &&
    (b.t === "number" || b.t === "date")
  ) {
    const na = a.n ?? 0;
    const nb = b.n ?? 0;
    return (na - nb) * mult;
  }

  return (
    a.d.localeCompare(b.d, undefined, { numeric: true, sensitivity: "base" }) *
    mult
  );
}

export function parseAutoFilterRef(ref?: string): GridRange | null {
  if (!ref) return null;
  const clean = ref.includes("!") ? ref.slice(ref.lastIndexOf("!") + 1) : ref;
  const m = /^\$?([A-Z]+)\$?([0-9]+):\$?([A-Z]+)\$?([0-9]+)$/i.exec(
    clean.trim(),
  );
  if (!m) return null;
  const colToIdx = (col: string) => {
    let n = 0;
    for (const ch of col.toUpperCase()) {
      n = n * 26 + (ch.charCodeAt(0) - 64);
    }
    return n - 1;
  };
  const c1 = colToIdx(m[1]);
  const r1 = parseInt(m[2], 10) - 1;
  const c2 = colToIdx(m[3]);
  const r2 = parseInt(m[4], 10) - 1;
  if (c1 < 0 || r1 < 0 || c2 < c1 || r2 < r1) return null;
  return { r1, c1, r2, c2 };
}

export function getSheetAutoFilterRange(
  sheet?: GridSheetData,
): GridRange | null {
  if (!sheet) return null;
  if (sheet.auto_filter) {
    return parseAutoFilterRef(sheet.auto_filter);
  }
  if (sheet.tables && sheet.tables.length > 0) {
    for (const tbl of sheet.tables) {
      if (tbl.ref && tbl.header_count !== 0) {
        const parsed = parseAutoFilterRef(tbl.ref);
        if (parsed) {
          if (tbl.has_totals && parsed.r2 > parsed.r1) {
            return { ...parsed, r2: parsed.r2 - 1 };
          }
          return parsed;
        }
      }
    }
  }
  return null;
}

export function getCellFilterValue(
  row: GridRow | undefined,
  col: number,
): string {
  return row?.cells.find((c) => c.c === col)?.d ?? "";
}

function rowMatchesFilters(
  row: GridRow,
  filters: Array<readonly [number, Set<string>]>,
): boolean {
  for (const [col, allowed] of filters) {
    if (!allowed.has(getCellFilterValue(row, col))) {
      return false;
    }
  }
  return true;
}

export function getAutoFilterChoices(
  allRows: GridRow[],
  range: GridRange,
  col: number,
  activeFilters: GridColumnFilters,
): GridFilterValueOption[] {
  const otherFilters = Object.entries(activeFilters)
    .map(([k, vals]) => [Number(k), new Set(vals)] as const)
    .filter(([c]) => c !== col);

  const counts = new Map<string, number>();
  for (const row of allRows) {
    if (row.r <= range.r1 || row.r > range.r2) continue;
    if (!rowMatchesFilters(row, otherFilters)) continue;
    const val = getCellFilterValue(row, col);
    counts.set(val, (counts.get(val) ?? 0) + 1);
  }

  return Array.from(counts.entries())
    .map(([value, count]) => ({ value, count }))
    .sort((a, b) => {
      if (a.value === "" && b.value !== "") return 1;
      if (a.value !== "" && b.value === "") return -1;
      return a.value.localeCompare(b.value, undefined, {
        numeric: true,
        sensitivity: "base",
      });
    });
}

export function applyAutoFilterAndSort(
  rows: GridRow[],
  sheet: GridSheetData,
  autoFilter: GridRange | null,
  activeFilters: GridColumnFilters,
  sortState: GridSortState | null,
): {
  rows: GridRow[];
  filteredVisibleCount: number;
  filteredTotalCount: number;
} {
  const filterEntries = Object.entries(activeFilters).map(
    ([k, vals]) => [Number(k), new Set(vals)] as const,
  );
  const cellAt = (row: GridRow, col: number): GridCell | undefined =>
    row.cells.find((c) => c.c === col);

  if (autoFilter != null) {
    const before: GridRow[] = [];
    const inRange: GridRow[] = [];
    const after: GridRow[] = [];
    for (const r of rows) {
      if (r.r <= autoFilter.r1) {
        before.push(r);
      } else if (r.r <= autoFilter.r2) {
        inRange.push(r);
      } else {
        after.push(r);
      }
    }

    const filteredTotalCount = inRange.length;
    const visibleInRange =
      filterEntries.length > 0
        ? inRange.filter((r) => rowMatchesFilters(r, filterEntries))
        : [...inRange];
    const filteredVisibleCount = visibleInRange.length;

    if (sortState != null) {
      if (sortState.col >= autoFilter.c1 && sortState.col <= autoFilter.c2) {
        visibleInRange.sort((a, b) =>
          compareGridCells(
            cellAt(a, sortState.col),
            cellAt(b, sortState.col),
            sortState.direction,
          ),
        );
        return {
          rows: [...before, ...visibleInRange, ...after],
          filteredVisibleCount,
          filteredTotalCount,
        };
      }
      const freezeCount =
        sheet.freeze?.rows ?? (sheet.row_start === 0 ? 1 : 0);
      const allFiltered = [...before, ...visibleInRange, ...after];
      const pinned = allFiltered.filter((r) => r.r < freezeCount);
      const sortable = allFiltered.filter((r) => r.r >= freezeCount);
      sortable.sort((a, b) =>
        compareGridCells(
          cellAt(a, sortState.col),
          cellAt(b, sortState.col),
          sortState.direction,
        ),
      );
      return {
        rows: [...pinned, ...sortable],
        filteredVisibleCount,
        filteredTotalCount,
      };
    }

    return {
      rows:
        filterEntries.length > 0
          ? [...before, ...visibleInRange, ...after]
          : rows,
      filteredVisibleCount,
      filteredTotalCount,
    };
  }

  if (!sortState && filterEntries.length === 0) {
    return {
      rows,
      filteredVisibleCount: rows.length,
      filteredTotalCount: rows.length,
    };
  }

  const freezeCount = sheet.freeze?.rows ?? (sheet.row_start === 0 ? 1 : 0);
  const pinned: GridRow[] = [];
  const sortable: GridRow[] = [];
  for (const r of rows) {
    if (r.r < freezeCount) {
      pinned.push(r);
    } else if (
      filterEntries.length === 0 ||
      rowMatchesFilters(r, filterEntries)
    ) {
      sortable.push(r);
    }
  }
  if (sortState != null) {
    sortable.sort((a, b) =>
      compareGridCells(
        cellAt(a, sortState.col),
        cellAt(b, sortState.col),
        sortState.direction,
      ),
    );
  }
  return {
    rows: [...pinned, ...sortable],
    filteredVisibleCount: sortable.length,
    filteredTotalCount: Math.max(0, rows.length - pinned.length),
  };
}
