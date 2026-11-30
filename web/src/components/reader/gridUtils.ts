import type { GridBorderSide, GridCell, GridColDef } from "@/types";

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
