import React from "react";
import { Table2, X } from "lucide-react";
import type { GridChartsPanelProps } from "@/types";
import { GRID_CHART_PALETTE, GridChartSvg } from "./GridChartSvg";

export const GridChartsPanel: React.FC<GridChartsPanelProps> = ({
  t,
  charts,
  images,
  tables = [],
  onSelectTable,
  onClose,
  onImageClick,
}) => {
  const closeLabel = t("reader.grid.close_charts", "Close panel");
  return (
    <>
      <div
        data-testid="grid-charts-backdrop"
        className="fixed inset-0 z-30 bg-black/45 lg:hidden"
        onClick={onClose}
      />
      <aside
        data-testid="grid-charts-panel"
        className="grid-reader-charts border-l flex flex-col overflow-hidden shrink-0 fixed inset-y-0 right-0 z-40 w-[min(22rem,92vw)] shadow-2xl lg:static lg:z-auto lg:w-80 lg:shadow-none"
      >
      <div className="flex items-center justify-between px-3 py-2 border-b text-xs font-semibold">
        <span>{t("reader.grid.charts_and_media", "Charts & Media")}</span>
        <button
          type="button"
          onClick={onClose}
          title={closeLabel}
          aria-label={closeLabel}
          className="p-1 rounded hover:bg-black/5 dark:hover:bg-white/10"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>

      <div className="flex-1 overflow-y-auto p-3 space-y-4">
        {charts.length === 0 && images.length === 0 && tables.length === 0 && (
          <p className="text-xs opacity-60">
            {t("reader.grid.no_charts", "No embedded charts or media in this sheet.")}
          </p>
        )}

        {tables.length > 0 && (
          <div className="space-y-1.5">
            <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wide opacity-75">
              <Table2 className="w-3.5 h-3.5" />
              <span>{t("reader.grid.tables_heading", "Tables")}</span>
            </div>
            <div className="space-y-1">
              {tables.map((tbl, idx) => (
                <button
                  key={`${tbl.name}-${idx}`}
                  type="button"
                  onClick={() => onSelectTable?.(tbl.ref)}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded border border-current/15 hover:bg-black/5 dark:hover:bg-white/10 text-left text-xs"
                >
                  <span className="font-medium truncate">{tbl.name}</span>
                  <span className="font-mono text-[11px] opacity-70 shrink-0">
                    {tbl.ref}
                  </span>
                </button>
              ))}
            </div>
          </div>
        )}

        {charts.map((ch, idx) => (
          <div
            key={idx}
            className="rounded-lg border border-current/15 p-2.5 space-y-2"
          >
            {ch.title && (
              <div className="text-xs font-semibold truncate">{ch.title}</div>
            )}
            <div className="rounded bg-white text-slate-900 p-1">
              <GridChartSvg chart={ch} width={320} height={180} compact />
            </div>
            <div className="flex flex-wrap gap-2 text-[11px]">
              {(ch.kind === "pie" || ch.kind === "doughnut") &&
              ch.categories &&
              ch.categories.length > 0
                ? ch.categories.map((cat, cIdx) => (
                    <span key={cIdx} className="inline-flex items-center gap-1">
                      <span
                        className="w-2.5 h-2.5 rounded-sm inline-block"
                        style={{
                          backgroundColor:
                            ch.series[0]?.point_colors?.[cIdx] ||
                            ch.series[cIdx]?.color ||
                            GRID_CHART_PALETTE[cIdx % GRID_CHART_PALETTE.length],
                        }}
                      />
                      <span>{cat}</span>
                    </span>
                  ))
                : ch.series.map((s, sIdx) => (
                    <span key={sIdx} className="inline-flex items-center gap-1">
                      <span
                        className="w-2.5 h-2.5 rounded-sm inline-block"
                        style={{
                          backgroundColor:
                            s.color ||
                            GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length],
                        }}
                      />
                      <span>
                        {s.name ||
                          t("reader.grid.series_fallback", "Series {{index}}", {
                            index: sIdx + 1,
                          })}
                      </span>
                    </span>
                  ))}
            </div>
          </div>
        ))}

        {images.map((img, idx) =>
          img.asset_url ? (
            <button
              key={idx}
              type="button"
              onClick={() => onImageClick?.(img.asset_url!, img.alt)}
              className="block w-full rounded-lg border border-current/15 overflow-hidden hover:opacity-90 text-left"
            >
              <img
                src={img.asset_url}
                alt={img.alt || img.asset_path}
                className="w-full h-auto object-contain max-h-48 bg-white/5"
              />
              {img.alt && (
                <div className="px-2 py-1 text-[11px] opacity-75 truncate">
                  {img.alt}
                </div>
              )}
            </button>
          ) : null,
        )}
      </div>
    </aside>
    </>
  );
};
