import React from "react";
import { Table2, X } from "lucide-react";
import type { GridChartsPanelProps, GridChartSvgProps } from "@/types";

const CHART_PALETTE = [
  "#147A40",
  "#2563EB",
  "#D97706",
  "#DC2626",
  "#7C3AED",
  "#0891B2",
];

const ChartSVG: React.FC<GridChartSvgProps> = ({ chart }) => {
  const width = 320;
  const height = 180;
  const padL = 36;
  const padR = 12;
  const padT = 16;
  const padB = 28;
  const plotW = width - padL - padR;
  const plotH = height - padT - padB;

  const allVals = chart.series.flatMap((s) => s.values);
  const maxVal = Math.max(...allVals, 0);
  const minVal = Math.min(...allVals, 0);
  const span = Math.max(maxVal - minVal, 1);
  const zeroY = padT + (maxVal / span) * plotH;
  const zeroX = padL + (-minVal / span) * plotW;

  if (chart.kind === "pie" || chart.kind === "doughnut") {
    const vals = (chart.series[0]?.values || []).filter((v) => v > 0);
    const total = vals.reduce((acc, v) => acc + v, 0) || 1;
    const cx = width / 2;
    const cy = height / 2;
    const r = Math.min(plotW, plotH) * 0.45;
    const sliceColor = (idx: number) =>
      (idx === 0 && chart.series[0]?.color) ||
      chart.series[idx]?.color ||
      CHART_PALETTE[idx % CHART_PALETTE.length];

    // SVG arcs with identical start/end endpoints vanish when a single slice equals 100%.
    if (vals.length === 1) {
      return (
        <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-auto">
          <circle
            cx={cx}
            cy={cy}
            r={r}
            fill={sliceColor(0)}
            stroke="#fff"
            strokeWidth={1}
          />
          {chart.kind === "doughnut" && (
            <circle cx={cx} cy={cy} r={r * 0.48} fill="var(--grid-surface, #ffffff)" />
          )}
        </svg>
      );
    }

    let angle = -Math.PI / 2;
    return (
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-auto">
        {vals.map((v, i) => {
          const slice = (v / total) * Math.PI * 2;
          const x1 = cx + r * Math.cos(angle);
          const y1 = cy + r * Math.sin(angle);
          angle += slice;
          const x2 = cx + r * Math.cos(angle);
          const y2 = cy + r * Math.sin(angle);
          const largeArc = slice > Math.PI ? 1 : 0;
          const path = `M ${cx} ${cy} L ${x1} ${y1} A ${r} ${r} 0 ${largeArc} 1 ${x2} ${y2} Z`;
          return (
            <path
              key={i}
              d={path}
              fill={sliceColor(i)}
              stroke="#fff"
              strokeWidth={1}
            />
          );
        })}
        {chart.kind === "doughnut" && (
          <circle cx={cx} cy={cy} r={r * 0.48} fill="var(--grid-surface, #ffffff)" />
        )}
      </svg>
    );
  }

  const pointCount = Math.max(
    ...chart.series.map((s) => s.values.length),
    chart.categories?.length ?? 0,
    1,
  );

  if (chart.kind === "bar") {
    const groupH = plotH / pointCount;
    const barH = Math.max(
      4,
      (groupH * 0.72) / Math.max(1, chart.series.length),
    );
    return (
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-auto">
        <line
          x1={zeroX}
          y1={padT}
          x2={zeroX}
          y2={padT + plotH}
          stroke="currentColor"
          strokeOpacity={0.25}
        />
        <line
          x1={padL}
          y1={padT + plotH}
          x2={padL + plotW}
          y2={padT + plotH}
          stroke="currentColor"
          strokeOpacity={0.25}
        />
        {chart.series.map((ser, sIdx) => {
          const color = ser.color || CHART_PALETTE[sIdx % CHART_PALETTE.length];
          return ser.values.map((v, i) => {
            const w = Math.max(2, (Math.abs(v) / span) * plotW);
            const x = v >= 0 ? zeroX : zeroX - w;
            const y = padT + i * groupH + groupH * 0.14 + sIdx * barH;
            return (
              <rect
                key={`${sIdx}-${i}`}
                x={x}
                y={y}
                width={w}
                height={barH}
                rx={1.5}
                fill={color}
              />
            );
          });
        })}
      </svg>
    );
  }

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-auto">
      <line
        x1={padL}
        y1={zeroY}
        x2={padL + plotW}
        y2={zeroY}
        stroke="currentColor"
        strokeOpacity={0.25}
      />
      <line
        x1={padL}
        y1={padT}
        x2={padL}
        y2={padT + plotH}
        stroke="currentColor"
        strokeOpacity={0.25}
      />
      {chart.kind === "scatter"
        ? chart.series.map((ser, sIdx) => {
            const color = ser.color || CHART_PALETTE[sIdx % CHART_PALETTE.length];
            return (
              <g key={sIdx}>
                {ser.values.map((v, i) => {
                  const x =
                    padL +
                    (pointCount > 1 ? (i / (pointCount - 1)) * plotW : plotW / 2);
                  const y = padT + plotH - ((v - minVal) / span) * plotH;
                  return (
                    <circle
                      key={i}
                      cx={x.toFixed(1)}
                      cy={y.toFixed(1)}
                      r={3.5}
                      fill={color}
                      fillOpacity={0.85}
                      stroke="#fff"
                      strokeWidth={0.75}
                    />
                  );
                })}
              </g>
            );
          })
        : chart.kind === "line" || chart.kind === "area"
          ? chart.series.map((ser, sIdx) => {
              const color = ser.color || CHART_PALETTE[sIdx % CHART_PALETTE.length];
              const coords = ser.values.map((v, i) => ({
                x:
                  padL +
                  (pointCount > 1 ? (i / (pointCount - 1)) * plotW : plotW / 2),
                y: padT + plotH - ((v - minVal) / span) * plotH,
              }));
              const pts = coords.map((pt) => `${pt.x.toFixed(1)},${pt.y.toFixed(1)}`);
              const baselineY = Math.max(padT, Math.min(padT + plotH, zeroY));
              return (
                <g key={sIdx}>
                  {chart.kind === "area" && coords.length > 0 && (
                    <polygon
                      fill={color}
                      fillOpacity={0.22}
                      points={[
                        `${coords[0].x.toFixed(1)},${baselineY.toFixed(1)}`,
                        ...pts,
                        `${coords[coords.length - 1].x.toFixed(1)},${baselineY.toFixed(1)}`,
                      ].join(" ")}
                    />
                  )}
                  <polyline
                    fill="none"
                    stroke={color}
                    strokeWidth={2}
                    points={pts.join(" ")}
                  />
                </g>
              );
            })
        : chart.series.map((ser, sIdx) => {
            const color = ser.color || CHART_PALETTE[sIdx % CHART_PALETTE.length];
            const groupW = plotW / pointCount;
            const barW = Math.max(
              4,
              (groupW * 0.72) / Math.max(1, chart.series.length),
            );
            return ser.values.map((v, i) => {
              const h = Math.max(2, (Math.abs(v) / span) * plotH);
              const x = padL + i * groupW + groupW * 0.14 + sIdx * barW;
              const y = v >= 0 ? zeroY - h : zeroY;
              return (
                <rect
                  key={`${sIdx}-${i}`}
                  x={x}
                  y={y}
                  width={barW}
                  height={h}
                  rx={1.5}
                  fill={color}
                />
              );
            });
          })}
      {chart.categories &&
        chart.categories.slice(0, 8).map((cat, idx) => {
          const x =
            padL +
            ((idx + 0.5) / Math.max(1, chart.categories?.length ?? 1)) * plotW;
          return (
            <text
              key={idx}
              x={x}
              y={height - 8}
              textAnchor="middle"
              fontSize={9}
              fill="currentColor"
              opacity={0.65}
            >
              {cat.slice(0, 8)}
            </text>
          );
        })}
    </svg>
  );
};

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
    <aside
      data-testid="grid-charts-panel"
      className="grid-reader-charts w-80 border-l flex flex-col overflow-hidden shrink-0"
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
            <ChartSVG chart={ch} />
            <div className="flex flex-wrap gap-2 text-[11px]">
              {ch.series.map((s, sIdx) => (
                <span key={sIdx} className="inline-flex items-center gap-1">
                  <span
                    className="w-2.5 h-2.5 rounded-sm inline-block"
                    style={{
                      backgroundColor:
                        s.color || CHART_PALETTE[sIdx % CHART_PALETTE.length],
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
  );
};
