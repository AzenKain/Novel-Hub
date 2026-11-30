import React from "react";
import { Check, Copy, MessageSquare } from "lucide-react";
import type { GridFormulaBarProps } from "@/types";
import { cellAddress } from "./gridUtils";

export const GridFormulaBar: React.FC<GridFormulaBarProps> = ({
  t,
  selectedPos,
  selectedCell,
  showFormulas,
  copied,
  onCopy,
}) => {
  const addr = selectedPos ? cellAddress(selectedPos.row, selectedPos.col) : "—";
  const contentText = selectedCell
    ? selectedCell.f
      ? `=${selectedCell.f}${!showFormulas && selectedCell.d ? `   →   ${selectedCell.d}` : ""}`
      : selectedCell.d || selectedCell.r || ""
    : "";

  return (
    <div
      aria-label={t("reader.grid.formula_bar", "Formula bar")}
      className="grid-reader-formulabar flex items-center gap-2 px-3 py-1.5 border-b text-xs"
    >
      <div
        data-testid="grid-name-box"
        className="px-2 py-0.5 rounded border border-current/20 font-mono font-semibold min-w-[54px] text-center"
      >
        {addr}
      </div>
      <span className="font-serif italic font-semibold opacity-60 px-1">fx</span>
      <div
        data-testid="grid-formula-value"
        className="flex-1 min-w-0 truncate font-mono opacity-90"
        title={contentText || t("reader.grid.cell_empty", "(Empty)")}
      >
        {contentText || (
          <span className="opacity-45 font-sans">
            {t("reader.grid.cell_empty", "(Empty)")}
          </span>
        )}
      </div>

      {selectedCell?.cm && (
        <div
          className="hidden md:inline-flex items-center gap-1 px-2 py-0.5 rounded bg-amber-500/15 text-amber-700 dark:text-amber-300 max-w-[260px] truncate"
          title={`${selectedCell.cm.author ? `${selectedCell.cm.author}: ` : ""}${selectedCell.cm.text}`}
        >
          <MessageSquare className="w-3 h-3 shrink-0" />
          <span className="truncate">{selectedCell.cm.text}</span>
        </div>
      )}

      {selectedPos && (
        <button
          type="button"
          onClick={onCopy}
          title={t("reader.grid.copy_cell", "Copy value")}
          className="inline-flex items-center gap-1 px-2 py-0.5 rounded border border-current/20 hover:bg-black/5 dark:hover:bg-white/10 shrink-0"
        >
          {copied ? (
            <>
              <Check className="w-3 h-3 text-emerald-500" />
              <span>{t("reader.grid.copied", "Copied")}</span>
            </>
          ) : (
            <>
              <Copy className="w-3 h-3" />
              <span className="hidden sm:inline">
                {t("reader.grid.copy_cell", "Copy value")}
              </span>
            </>
          )}
        </button>
      )}
    </div>
  );
};
