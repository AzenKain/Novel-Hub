// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { GridWorkbook } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mockGridState = vi.hoisted(() => ({
  data: undefined as GridWorkbook | undefined,
  isLoading: false,
  isError: false,
  refetch: vi.fn(),
  lastArgs: undefined as { sheet?: number; rowStart?: number } | undefined,
}));

vi.mock("@/hooks/useGridQuery", () => ({
  useGridQuery: (
    _bookId: string,
    _fileId?: string,
    sheet?: number,
    rowStart?: number,
  ) => {
    mockGridState.lastArgs = { sheet, rowStart };
    return mockGridState;
  },
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (
      key: string,
      defaultOrOpts?: string | Record<string, unknown>,
      opts?: Record<string, unknown>,
    ) => {
      let msg = typeof defaultOrOpts === "string" ? defaultOrOpts : key;
      const vars =
        typeof defaultOrOpts === "object" && defaultOrOpts !== null
          ? defaultOrOpts
          : opts;
      if (vars) {
        for (const [k, v] of Object.entries(vars)) {
          msg = msg.replace(new RegExp(`\\{\\{${k}\\}\\}`, "g"), String(v));
        }
      }
      return msg;
    },
  }),
}));

import { GridReader } from "./GridReader";

function buildSampleWorkbook(hasMore = false): GridWorkbook {
  return {
    title: "Annual Budget",
    author: "Finance",
    format: "xlsx",
    sheet_count: 2,
    active_sheet: 0,
    sheets: [
      { index: 0, name: "Summary", visibility: "visible", max_row: 4, max_col: 3 },
      { index: 1, name: "Details", visibility: "visible", max_row: 120, max_col: 4 },
    ],
    styles: [
      { font_size: 11 },
      { font_size: 11, bold: true, fill_color: "#E6F4EA" },
    ],
    sheet: {
      index: 0,
      name: "Summary",
      visibility: "visible",
      max_row: 4,
      max_col: 3,
      row_start: 0,
      row_count: 4,
      total_rows: hasMore ? 10000 : 4,
      has_more: hasMore,
      default_col_width_px: 96,
      default_row_height_px: 22,
      show_grid_lines: true,
      freeze: { rows: 1 },
      merges: [{ r1: 3, c1: 0, r2: 3, c2: 1 }],
      rows: [
        {
          r: 0,
          cells: [
            { c: 0, t: "string", d: "Category", s: 1 },
            { c: 1, t: "string", d: "Amount", s: 1 },
          ],
        },
        {
          r: 1,
          cells: [
            { c: 0, t: "string", d: "Hosting" },
            {
              c: 1,
              t: "number",
              n: 200,
              d: "$200.00",
              dc: "#FF0000",
              f: "B2*1",
              cm: { author: "Alice", text: "Verified invoice" },
            },
          ],
        },
        {
          r: 2,
          cells: [
            { c: 0, t: "string", d: "Analytics" },
            { c: 1, t: "number", n: 50, d: "$50.00" },
          ],
        },
        {
          r: 3,
          cells: [
            { c: 0, t: "string", d: "Merged Note", hl: "#Details!B2" },
          ],
        },
      ],
      charts: [
        {
          title: "Spend Breakdown",
          kind: "column",
          categories: ["Hosting", "Analytics"],
          series: [{ values: [200, 50] }],
        },
      ],
      images: [
        {
          asset_path: "xl/media/logo.png",
          asset_url: "/api/v1/reader/b1/asset/xl/media/logo.png",
          alt: "Company Logo",
        },
      ],
    },
  };
}

describe("GridReader", () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
    mockGridState.isLoading = false;
    mockGridState.isError = false;
    mockGridState.data = buildSampleWorkbook(false);
    mockGridState.lastArgs = undefined;
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    container.remove();
  });

  it("renders worksheet cells, updates formula bar on selection, and toggles formula view", () => {
    act(() => {
      root.render(
        <GridReader
          bookId="b1"
          title="Annual Budget"
          theme="light"
        />,
      );
    });

    const b2 = container.querySelector('[data-cell-addr="B2"]') as HTMLElement;
    expect(b2).not.toBeNull();
    expect(b2.textContent).toContain("$200.00");

    act(() => {
      b2.click();
    });

    const nameBox = container.querySelector('[data-testid="grid-name-box"]');
    const formulaVal = container.querySelector('[data-testid="grid-formula-value"]');
    expect(nameBox?.textContent).toBe("B2");
    expect(formulaVal?.textContent).toContain("=B2*1");

    const fxBtn = container.querySelector('button[title="Show formulas"]') as HTMLButtonElement;
    act(() => {
      fxBtn.click();
    });
    expect(b2.textContent).toContain("=B2*1");
  });

  it("supports in-sheet search, column sorting, and sheet tab switching", () => {
    const onSheetChange = vi.fn();
    act(() => {
      root.render(
        <GridReader
          bookId="b1"
          title="Annual Budget"
          theme="dark"
          onSheetChange={onSheetChange}
        />,
      );
    });

    expect(onSheetChange).toHaveBeenCalledWith(1, 2);

    // Search
    const searchInput = container.querySelector(
      'input[type="search"]',
    ) as HTMLInputElement;
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(
        HTMLInputElement.prototype,
        "value",
      )?.set;
      setter?.call(searchInput, "Analytics");
      searchInput.dispatchEvent(new Event("input", { bubbles: true }));
    });
    expect(container.textContent).toContain("1 / 1");

    // Sort by column B ascending -> row with 50 appears before row with 200
    const sortButtons = container.querySelectorAll('[role="columnheader"] button');
    act(() => {
      (sortButtons[1] as HTMLButtonElement).click();
    });
    const rows = Array.from(container.querySelectorAll('[role="row"]'));
    expect(rows[1].textContent).toContain("Analytics");
    expect(rows[2].textContent).toContain("Hosting");

    // Switch to Details sheet tab
    const tabs = container.querySelectorAll('[role="tab"]');
    expect(tabs).toHaveLength(2);
    act(() => {
      (tabs[1] as HTMLButtonElement).click();
    });
    expect(mockGridState.lastArgs?.sheet).toBe(1);
  });

  it("toggles charts & media drawer and renders row pagination controls when truncated", () => {
    mockGridState.data = buildSampleWorkbook(true);
    const onImageClick = vi.fn();

    act(() => {
      root.render(
        <GridReader
          bookId="b1"
          title="Annual Budget"
          theme="light"
          onImageClick={onImageClick}
        />,
      );
    });

    // Pagination window controls visible
    expect(container.textContent).toContain("Rows 1–4 of 10000");
    const nextRowsBtn = Array.from(container.querySelectorAll("button")).find(
      (b) => b.textContent?.includes("Next"),
    );
    expect(nextRowsBtn).toBeDefined();
    act(() => {
      nextRowsBtn?.click();
    });
    expect(mockGridState.lastArgs?.rowStart).toBe(4);

    // Merged cell renders unclipped spanning both columns (width = 192px) and supports internal sheet links
    const mergedCell = container.querySelector('[data-cell-addr="A4"]') as HTMLElement;
    expect(mergedCell).not.toBeNull();
    expect(mergedCell.style.width).toBe("192px");
    const internalBtn = mergedCell.querySelector("button") as HTMLButtonElement;
    expect(internalBtn).not.toBeNull();
    act(() => {
      internalBtn.click();
    });
    expect(mockGridState.lastArgs?.sheet).toBe(1);

    // Conditional number color dc is applied
    const b2 = container.querySelector('[data-cell-addr="B2"]') as HTMLElement;
    expect(b2.style.color).toBe("rgb(255, 0, 0)");

    // Open charts/media panel & verify localized fallback label
    const chartsBtn = container.querySelector(
      'button[title="Charts & Media"]',
    ) as HTMLButtonElement;
    act(() => {
      chartsBtn.click();
    });
    const panel = container.querySelector('[data-testid="grid-charts-panel"]');
    expect(panel).not.toBeNull();
    expect(panel?.textContent).toContain("Spend Breakdown");
    expect(panel?.textContent).toContain("Series 1");

    const imgBtn = panel?.querySelector("img")?.closest("button") as HTMLButtonElement;
    act(() => {
      imgBtn?.click();
    });
    expect(onImageClick).toHaveBeenCalledWith(
      "/api/v1/reader/b1/asset/xl/media/logo.png",
      "Company Logo",
    );
  });

  it("preserves frozen header and spanning carry merges when paginated (row_start > 0) and virtualizes wide columns", () => {
    mockGridState.data = {
      title: "Wide Paginated Sheet",
      author: "QA",
      format: "xlsx",
      sheet_count: 1,
      active_sheet: 0,
      sheets: [
        { index: 0, name: "Ledger", visibility: "visible", max_row: 6000, max_col: 120 },
      ],
      styles: [{ font_size: 11, bold: true, fill_color: "#D1FAE5" }],
      sheet: {
        index: 0,
        name: "Ledger",
        visibility: "visible",
        max_row: 6000,
        max_col: 120,
        row_start: 5000,
        row_count: 2,
        total_rows: 6000,
        has_more: true,
        default_col_width_px: 96,
        default_row_height_px: 22,
        show_grid_lines: true,
        freeze: { rows: 1, cols: 1 },
        merges: [{ r1: 4999, c1: 1, r2: 5001, c2: 2 }],
        frozen_rows: [
          {
            r: 0,
            cells: [
              { c: 0, t: "string", d: "Frozen ID", s: 0 },
              { c: 1, t: "string", d: "Frozen Account", s: 0 },
            ],
          },
        ],
        carry_rows: [
          {
            r: 4999,
            cells: [{ c: 1, t: "string", d: "Carry Merge Banner", s: 0 }],
          },
        ],
        rows: [
          {
            r: 5000,
            cells: [
              { c: 0, t: "string", d: "R5001" },
              { c: 3, t: "number", n: 42, d: "42" },
            ],
          },
          {
            r: 5001,
            cells: [
              { c: 0, t: "string", d: "R5002" },
              { c: 3, t: "number", n: 84, d: "84" },
            ],
          },
        ],
      },
    };

    act(() => {
      root.render(<GridReader bookId="b-wide" title="Wide Paginated Sheet" theme="light" />);
    });

    // Frozen header row & spanning merge carried from row 4999 are both visible on page 2
    expect(container.textContent).toContain("Frozen ID");
    expect(container.textContent).toContain("Carry Merge Banner");

    // Horizontal virtualization mounts far fewer column headers than all 120 columns
    const renderedHeaders = container.querySelectorAll('[role="columnheader"]');
    expect(renderedHeaders.length).toBeGreaterThan(2);
    expect(renderedHeaders.length).toBeLessThan(40);
    const grid = container.querySelector('[role="grid"]');
    expect(grid?.getAttribute("aria-colcount")).toBe("120");
  });

  it("supports keyboard cell navigation and async cross-sheet hyperlink scrolling without resetting scrollTop", () => {
    const baseWb = buildSampleWorkbook(false);
    // Point internal link to row 150 (0-based 149) on Details sheet
    baseWb.sheet!.rows[3].cells[0].hl = "#Details!B150";
    mockGridState.data = baseWb;

    act(() => {
      root.render(<GridReader bookId="b1" title="Annual Budget" theme="light" />);
    });

    const readerRoot = container.querySelector('[data-testid="grid-reader"]') as HTMLElement;
    const gridEl = container.querySelector('[role="grid"]') as HTMLElement;
    Object.defineProperty(gridEl, "clientHeight", { value: 120, configurable: true });
    Object.defineProperty(gridEl, "clientWidth", { value: 320, configurable: true });

    // Keyboard navigation moves selection across columns and rows
    act(() => {
      readerRoot.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
    });
    expect(container.querySelector('[data-testid="grid-name-box"]')?.textContent).toBe("B1");

    act(() => {
      readerRoot.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }));
    });
    expect(container.querySelector('[data-testid="grid-name-box"]')?.textContent).toBe("B2");

    act(() => {
      readerRoot.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true }));
    });
    expect(container.querySelector('[data-testid="grid-name-box"]')?.textContent).toBe("C2");

    act(() => {
      readerRoot.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));
    });
    act(() => {
      readerRoot.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowUp", bubbles: true }));
    });
    expect(container.querySelector('[data-testid="grid-name-box"]')?.textContent).toBe("B1");

    // Click #Details!B150 internal link -> switches active sheet to 1, then loads Details data
    const mergedBtn = container.querySelector('[data-cell-addr="A4"] button') as HTMLButtonElement;
    act(() => {
      mergedBtn.click();
    });
    expect(mockGridState.lastArgs?.sheet).toBe(1);

    const detailsRows = Array.from({ length: 180 }, (_, idx) => ({
      r: idx,
      cells: [
        { c: 0, t: "string" as const, d: `Item ${idx + 1}` },
        { c: 1, t: "string" as const, d: idx === 149 ? "Target Cell B150" : `Val ${idx + 1}` },
      ],
    }));

    mockGridState.data = {
      ...baseWb,
      active_sheet: 1,
      sheet: {
        index: 1,
        name: "Details",
        visibility: "visible",
        max_row: 180,
        max_col: 4,
        row_start: 0,
        row_count: 180,
        total_rows: 180,
        has_more: false,
        default_col_width_px: 96,
        default_row_height_px: 22,
        show_grid_lines: true,
        rows: detailsRows,
      },
    };

    act(() => {
      root.render(<GridReader bookId="b1" title="Annual Budget" theme="light" />);
    });

    expect(container.querySelector('[data-testid="grid-name-box"]')?.textContent).toBe("B150");
    expect(gridEl.scrollTop).toBeGreaterThan(2000);
    expect(container.textContent).toContain("Target Cell B150");
  });

  it("renders area polygons, scatter circles, custom pie colors, and navigable worksheet tables", () => {
    const wb = buildSampleWorkbook(false);
    wb.sheet!.tables = [{ name: "SpendTable", ref: "B2:C4" }];
    wb.sheet!.charts = [
      {
        title: "Area Trend",
        kind: "area",
        categories: ["Jan", "Feb", "Mar"],
        series: [{ name: "Cost", values: [10, 30, 20], color: "#0ea5e9" }],
      },
      {
        title: "Scatter Points",
        kind: "scatter",
        categories: ["P1", "P2", "P3"],
        series: [{ name: "Samples", values: [5, 15, 25], color: "#9333ea" }],
      },
      {
        title: "Pie Custom Slice0",
        kind: "pie",
        categories: ["Primary", "Secondary"],
        series: [{ name: "Mix", values: [70, 30], color: "#ff5500" }],
      },
    ];
    mockGridState.data = wb;

    act(() => {
      root.render(<GridReader bookId="b1" title="Annual Budget" theme="light" />);
    });

    const chartsBtn = container.querySelector(
      'button[title="Charts & Media"]',
    ) as HTMLButtonElement;
    act(() => {
      chartsBtn.click();
    });

    const panel = container.querySelector('[data-testid="grid-charts-panel"]')!;
    const svgs = Array.from(panel.querySelectorAll('svg[viewBox="0 0 320 180"]'));
    expect(svgs).toHaveLength(3);

    // Area chart renders filled polygon + polyline
    expect(svgs[0].querySelectorAll("polygon").length).toBe(1);
    expect(svgs[0].querySelectorAll("polyline").length).toBe(1);

    // Scatter chart renders circles without polyline
    expect(svgs[1].querySelectorAll("circle").length).toBe(3);
    expect(svgs[1].querySelectorAll("polyline").length).toBe(0);

    // Pie slice 0 uses series[0].color
    const piePaths = Array.from(svgs[2].querySelectorAll("path"));
    expect(piePaths[0].getAttribute("fill")).toBe("#ff5500");

    // Table entry navigates to top-left cell of table ref
    expect(panel.textContent).toContain("Tables");
    const tableBtn = Array.from(panel.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("SpendTable"),
    );
    expect(tableBtn).toBeDefined();
    act(() => {
      tableBtn!.click();
    });
    expect(container.querySelector('[data-testid="grid-name-box"]')?.textContent).toBe("B2");
  });
});
