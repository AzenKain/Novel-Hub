import React from "react";
import { ChevronLeft, ChevronRight, EyeOff } from "lucide-react";
import type { GridSheetTabsProps } from "@/types";

export const GridSheetTabs: React.FC<GridSheetTabsProps> = ({
  t,
  sheets,
  activeSheet,
  sheetData,
  onSelectSheet,
  onPrevRows,
  onNextRows,
}) => {
  const showWindowControls =
    sheetData != null && sheetData.total_rows > sheetData.row_count;

  const firstShown = sheetData ? sheetData.row_start + 1 : 0;
  const lastShown = sheetData
    ? sheetData.row_start + sheetData.row_count
    : 0;

  return (
    <div className="grid-reader-tabs flex items-center justify-between gap-2 px-3 py-1.5 border-t text-xs">
      <div
        role="tablist"
        aria-label={t("reader.grid.sheets", "Sheets")}
        className="flex items-center gap-1 overflow-x-auto no-scrollbar min-w-0"
      >
        {sheets.map((sh) => {
          const active = sh.index === activeSheet;
          const hidden = sh.visibility && sh.visibility !== "visible";
          return (
            <button
              key={sh.index}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => onSelectSheet(sh.index)}
              className={`inline-flex items-center gap-1.5 px-3 py-1 rounded-t border-b-2 whitespace-nowrap transition-colors ${
                active
                  ? "border-emerald-600 bg-emerald-600/12 font-semibold text-emerald-700 dark:text-emerald-300"
                  : "border-transparent opacity-75 hover:opacity-100 hover:bg-black/5 dark:hover:bg-white/10"
              }`}
            >
              <span>{sh.name}</span>
              {hidden && (
                <span title={t("reader.grid.sheet_hidden", "Hidden sheet")}>
                  <EyeOff className="w-3 h-3 opacity-60" />
                </span>
              )}
            </button>
          );
        })}
      </div>

      {showWindowControls && sheetData && (
        <div className="flex items-center gap-1.5 shrink-0">
          <span className="opacity-75 tabular-nums hidden sm:inline">
            {t("reader.grid.showing_rows", "Rows {{from}}–{{to}} of {{total}}", {
              from: firstShown,
              to: lastShown,
              total: sheetData.total_rows,
            })}
          </span>
          <button
            type="button"
            onClick={onPrevRows}
            disabled={sheetData.row_start <= 0}
            className="inline-flex items-center gap-0.5 px-2 py-0.5 rounded border border-current/20 hover:bg-black/5 dark:hover:bg-white/10 disabled:opacity-35"
          >
            <ChevronLeft className="w-3.5 h-3.5" />
            <span>{t("reader.grid.prev_rows", "Prev")}</span>
          </button>
          <button
            type="button"
            onClick={onNextRows}
            disabled={!sheetData.has_more}
            className="inline-flex items-center gap-0.5 px-2 py-0.5 rounded border border-current/20 hover:bg-black/5 dark:hover:bg-white/10 disabled:opacity-35"
          >
            <span>{t("reader.grid.next_rows", "Next")}</span>
            <ChevronRight className="w-3.5 h-3.5" />
          </button>
        </div>
      )}
    </div>
  );
};
