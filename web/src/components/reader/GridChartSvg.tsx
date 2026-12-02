import React from "react";
import type { GridChartSvgProps } from "@/types";

export const GRID_CHART_PALETTE = [
  "#4F81BD",
  "#C0504D",
  "#9BBB59",
  "#8064A2",
  "#4BACC6",
  "#F79646",
  "#2C4D75",
  "#772C2A",
  "#5F7530",
  "#4D3B62",
];

function niceAxisTicks(minV: number, maxV: number, targetSteps = 5): number[] {
  const hi = Math.max(maxV, 0);
  const lo = Math.min(minV, 0);
  const rawSpan = Math.max(hi - lo, 1e-6);
  const roughStep = rawSpan / Math.max(1, targetSteps);
  const pow10 = Math.pow(10, Math.floor(Math.log10(roughStep)));
  const frac = roughStep / pow10;
  const niceFrac = frac <= 1 ? 1 : frac <= 2 ? 2 : frac <= 5 ? 5 : 10;
  const step = niceFrac * pow10;
  const niceMin = lo < 0 ? Math.floor(lo / step) * step : 0;
  const niceMax = Math.ceil(hi / step) * step;
  const ticks: number[] = [];
  for (let v = niceMin; v <= niceMax + step * 0.001 && ticks.length < 16; v += step) {
    ticks.push(Math.abs(v) < 1e-9 ? 0 : Number(v.toPrecision(12)));
  }
  if (ticks.length < 2) {
    return [0, Math.max(1, hi)];
  }
  return ticks;
}

function formatTickValue(v: number): string {
  if (Math.abs(v) >= 1000) {
    return Math.round(v).toLocaleString("en-US");
  }
  if (Number.isInteger(v)) {
    return String(v);
  }
  return Number(v.toFixed(2)).toString();
}

function truncateLabel(text: string, maxChars: number): string {
  if (text.length <= maxChars) return text;
  if (maxChars <= 3) return text.slice(0, maxChars);
  return `${text.slice(0, maxChars - 1)}…`;
}

export const GridChartSvg: React.FC<GridChartSvgProps> = ({
  chart,
  width = 480,
  height = 300,
  compact = false,
}) => {
  const w = Math.max(220, Math.round(width));
  const h = Math.max(150, Math.round(height));
  const showTitle = Boolean(chart.title && !compact);
  const titleH = showTitle ? 28 : 8;

  const isPie = chart.kind === "pie" || chart.kind === "doughnut";
  const isStacked =
    chart.grouping === "stacked" || chart.grouping === "percentStacked";
  const isPercentStacked = chart.grouping === "percentStacked";

  const cats = chart.categories || [];
  const pointCount = Math.max(
    ...chart.series.map((s) => s.values.length),
    cats.length,
    1,
  );

  // Legend geometry
  const legendPos = chart.legend_pos || (isPie ? "r" : "none");
  const showInlineLegend =
    !compact &&
    legendPos !== "none" &&
    ((isPie && cats.length > 0) || (!isPie && chart.series.length > 1));
  const legendItems = isPie
    ? cats.map((c, idx) => ({
        label: c || `Slice ${idx + 1}`,
        color:
          chart.series[0]?.point_colors?.[idx] ||
          chart.series[idx]?.color ||
          GRID_CHART_PALETTE[idx % GRID_CHART_PALETTE.length],
      }))
    : chart.series.map((s, sIdx) => ({
        label: s.name || `Series ${sIdx + 1}`,
        color: s.color || GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length],
      }));

  const legendRightW =
    showInlineLegend && (legendPos === "r" || legendPos === "tr")
      ? Math.min(120, Math.max(72, Math.max(...legendItems.map((l) => l.label.length)) * 6.5 + 24))
      : 0;
  const legendBottomH = showInlineLegend && legendPos === "b" ? 22 : 0;

  // Axis extremes
  let rawMin = 0;
  let rawMax = 0;
  if (isPercentStacked) {
    rawMin = 0;
    rawMax = 100;
  } else if (isStacked) {
    for (let i = 0; i < pointCount; i++) {
      let posSum = 0;
      let negSum = 0;
      for (const s of chart.series) {
        const v = s.values[i] ?? 0;
        if (v >= 0) posSum += v;
        else negSum += v;
      }
      if (posSum > rawMax) rawMax = posSum;
      if (negSum < rawMin) rawMin = negSum;
    }
  } else {
    for (const s of chart.series) {
      for (const v of s.values) {
        if (v > rawMax) rawMax = v;
        if (v < rawMin) rawMin = v;
      }
    }
  }
  const ticks = niceAxisTicks(rawMin, rawMax, compact ? 4 : 6);
  const axisMin = ticks[0];
  const axisMax = ticks[ticks.length - 1];
  const span = Math.max(axisMax - axisMin, 1);

  const renderLegendRight = () =>
    showInlineLegend && (legendPos === "r" || legendPos === "tr") ? (
      <g transform={`translate(${w - legendRightW + 4}, ${titleH + Math.max(12, (h - titleH - legendItems.length * 18) / 2)})`}>
        {legendItems.slice(0, 12).map((item, idx) => (
          <g key={idx} transform={`translate(0, ${idx * 18})`}>
            <rect x={0} y={2} width={9} height={9} rx={1.5} fill={item.color} />
            <text x={14} y={10} fontSize={10.5} fill="#1e293b">
              {truncateLabel(item.label, 16)}
            </text>
          </g>
        ))}
      </g>
    ) : null;

  const renderTitle = () =>
    showTitle ? (
      <text
        x={w / 2}
        y={20}
        textAnchor="middle"
        fontSize={Math.min(15, Math.max(12, w * 0.032))}
        fontWeight={700}
        fill="#0f172a"
      >
        {truncateLabel(chart.title || "", Math.floor(w / 8))}
      </text>
    ) : null;

  // PIE & DOUGHNUT
  if (isPie) {
    const rawValues = chart.series[0]?.values || [];
    const total = rawValues.reduce((acc, v) => acc + Math.max(0, v), 0) || 1;
    const availW = w - legendRightW - 16;
    const availH = h - titleH - legendBottomH - 12;
    const cx = 8 + availW / 2;
    const cy = titleH + availH / 2;
    const r = Math.max(16, Math.min(availW, availH) * 0.45);
    const holeRatio =
      chart.hole_size_pct && chart.hole_size_pct > 0 && chart.hole_size_pct < 95
        ? chart.hole_size_pct / 100
        : 0.48;
    const innerR = chart.kind === "doughnut" ? r * holeRatio : 0;
    const firstAngDeg = chart.first_slice_angle ?? 0;
    const startAngleRad = ((firstAngDeg - 90) * Math.PI) / 180;

    const sliceColor = (idx: number) =>
      chart.series[0]?.point_colors?.[idx] ||
      chart.series[idx]?.color ||
      (chart.series.length === 1 && idx === 0 && !chart.vary_colors && chart.series[0]?.color
        ? chart.series[0].color
        : GRID_CHART_PALETTE[idx % GRID_CHART_PALETTE.length]);

    const nonZeroCount = rawValues.filter((v) => v > 0).length;
    let angle = startAngleRad;

    return (
      <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full block">
        {renderTitle()}
        {nonZeroCount <= 1 ? (
          <circle
            cx={cx}
            cy={cy}
            r={r}
            fill={sliceColor(Math.max(0, rawValues.findIndex((v) => v > 0)))}
            stroke="#ffffff"
            strokeWidth={1.2}
          />
        ) : (
          rawValues.map((v, i) => {
            if (v <= 0) return null;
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
                stroke="#ffffff"
                strokeWidth={1.2}
              />
            );
          })
        )}
        {innerR > 0 && <circle cx={cx} cy={cy} r={innerR} fill="#ffffff" />}
        {renderLegendRight()}
      </svg>
    );
  }

  // RADAR
  if (chart.kind === "radar") {
    const availW = w - legendRightW - 24;
    const availH = h - titleH - legendBottomH - 24;
    const cx = 12 + availW / 2;
    const cy = titleH + 12 + availH / 2;
    const r = Math.max(20, Math.min(availW, availH) * 0.4);
    const nAxes = Math.max(3, pointCount);
    const rMax = Math.max(rawMax, 1);

    return (
      <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full block">
        {renderTitle()}
        {[0.25, 0.5, 0.75, 1].map((frac, ri) => {
          const pts = Array.from({ length: nAxes }, (_, ai) => {
            const ang = -Math.PI / 2 + (ai / nAxes) * Math.PI * 2;
            return `${(cx + r * frac * Math.cos(ang)).toFixed(1)},${(cy + r * frac * Math.sin(ang)).toFixed(1)}`;
          }).join(" ");
          return <polygon key={ri} points={pts} fill="none" stroke="#cbd5e1" strokeWidth={0.8} />;
        })}
        {chart.series.map((ser, sIdx) => {
          const color = ser.color || GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length];
          const pts = Array.from({ length: nAxes }, (_, ai) => {
            const v = Math.max(0, ser.values[ai] ?? 0);
            const ang = -Math.PI / 2 + (ai / nAxes) * Math.PI * 2;
            const rad = (v / rMax) * r;
            return `${(cx + rad * Math.cos(ang)).toFixed(1)},${(cy + rad * Math.sin(ang)).toFixed(1)}`;
          }).join(" ");
          return (
            <polygon
              key={sIdx}
              points={pts}
              fill={color}
              fillOpacity={0.22}
              stroke={color}
              strokeWidth={1.8}
            />
          );
        })}
        {renderLegendRight()}
      </svg>
    );
  }

  // HORIZONTAL BAR CHART (Excel barDir="bar")
  if (chart.kind === "bar") {
    const hasCatTitle = Boolean(chart.cat_axis_title && !compact);
    const maxCatLen = cats.reduce((m, s) => Math.max(m, s.length), 0);
    const maxLeftChars = compact ? 14 : Math.min(34, Math.max(14, Math.floor((w * 0.38) / 5.4)));
    const catLabelW =
      cats.length > 0
        ? Math.min(w * 0.42, Math.max(compact ? 64 : 90, Math.min(maxCatLen, maxLeftChars) * 5.2 + 12))
        : 16;
    const padL = (hasCatTitle ? 20 : 8) + catLabelW;
    const padR = 16 + legendRightW;
    const padT = titleH + 6;
    const padB = (chart.val_axis_title && !compact ? 36 : 24) + legendBottomH;
    const plotW = Math.max(40, w - padL - padR);
    const plotH = Math.max(40, h - padT - padB);
    const zeroX = padL + ((0 - axisMin) / span) * plotW;
    const groupH = plotH / pointCount;
    const barH = Math.max(
      3,
      (groupH * 0.68) / (isStacked ? 1 : Math.max(1, chart.series.length)),
    );
    const posAccum = new Array<number>(pointCount).fill(0);
    const negAccum = new Array<number>(pointCount).fill(0);

    return (
      <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full block">
        {renderTitle()}
        {hasCatTitle && (
          <text
            x={13}
            y={padT + plotH / 2}
            textAnchor="middle"
            fontSize={10}
            fontWeight={600}
            fill="#334155"
            transform={`rotate(-90 13 ${padT + plotH / 2})`}
          >
            {truncateLabel(chart.cat_axis_title || "", 24)}
          </text>
        )}
        {/* Vertical Gridlines & X-Axis Tick Labels */}
        {ticks.map((tk, idx) => {
          const x = padL + ((tk - axisMin) / span) * plotW;
          return (
            <g key={idx}>
              <line
                x1={x}
                y1={padT}
                x2={x}
                y2={padT + plotH}
                stroke="#cbd5e1"
                strokeWidth={tk === 0 ? 1.1 : 0.7}
              />
              <text
                x={x}
                y={padT + plotH + 14}
                textAnchor="middle"
                fontSize={9.5}
                fill="#475569"
              >
                {formatTickValue(tk)}
              </text>
            </g>
          );
        })}
        {/* Y-Axis Baseline */}
        <line
          x1={zeroX}
          y1={padT}
          x2={zeroX}
          y2={padT + plotH}
          stroke="#64748b"
          strokeWidth={1}
        />
        {/* Category Labels (Excel minMax draws index 0 at bottom -> N-1 at top) */}
        {Array.from({ length: pointCount }, (_, i) => {
          const catText = cats[i];
          if (!catText) return null;
          const rowSlot = pointCount - 1 - i;
          const cy = padT + rowSlot * groupH + groupH / 2;
          return (
            <text
              key={i}
              x={padL - 6}
              y={cy + 3.5}
              textAnchor="end"
              fontSize={compact ? 8.5 : 9.5}
              fill="#1e293b"
            >
              {truncateLabel(catText, maxLeftChars)}
            </text>
          );
        })}
        {/* Horizontal Bars */}
        {chart.series.map((ser, sIdx) => {
          const baseColor = ser.color || GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length];
          return Array.from({ length: pointCount }, (_, i) => {
            const raw = ser.values[i] ?? 0;
            const rowSlot = pointCount - 1 - i;
            let vStart = 0;
            let vEnd = raw;
            if (isStacked) {
              let val = raw;
              if (isPercentStacked) {
                const rowSum = chart.series.reduce((acc, s) => acc + Math.abs(s.values[i] ?? 0), 0) || 1;
                val = (raw / rowSum) * 100;
              }
              if (val >= 0) {
                vStart = posAccum[i];
                vEnd = vStart + val;
                posAccum[i] = vEnd;
              } else {
                vStart = negAccum[i];
                vEnd = vStart + val;
                negAccum[i] = vEnd;
              }
            }
            const xStart = padL + ((Math.min(vStart, vEnd) - axisMin) / span) * plotW;
            const xEnd = padL + ((Math.max(vStart, vEnd) - axisMin) / span) * plotW;
            const bw = Math.max(raw !== 0 ? 2 : 0, xEnd - xStart);
            const y =
              padT +
              rowSlot * groupH +
              groupH * 0.16 +
              (isStacked ? 0 : sIdx * barH);
            const fill = ser.point_colors?.[i] || baseColor;
            return (
              <rect
                key={`${sIdx}-${i}`}
                x={xStart}
                y={y}
                width={bw}
                height={barH}
                rx={1}
                fill={fill}
              />
            );
          });
        })}
        {renderLegendRight()}
      </svg>
    );
  }

  // VERTICAL COLUMN, LINE, AREA, SCATTER
  const maxTickW = Math.max(...ticks.map((tk) => formatTickValue(tk).length)) * 5.6 + 8;
  const padL = (chart.val_axis_title && !compact ? 18 : 6) + Math.min(58, Math.max(30, maxTickW));
  const padR = 14 + legendRightW;
  const padT = titleH + 8;
  const padB = (cats.length > 0 ? 28 : 16) + legendBottomH;
  const plotW = Math.max(40, w - padL - padR);
  const plotH = Math.max(40, h - padT - padB);
  const zeroY = padT + ((axisMax - 0) / span) * plotH;
  const baselineY = Math.max(padT, Math.min(padT + plotH, zeroY));

  const xStep = Math.max(1, Math.ceil(pointCount / Math.max(4, Math.floor(plotW / 54))));

  return (
    <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full block">
      {renderTitle()}
      {chart.val_axis_title && !compact && (
        <text
          x={12}
          y={padT + plotH / 2}
          textAnchor="middle"
          fontSize={10}
          fontWeight={600}
          fill="#334155"
          transform={`rotate(-90 12 ${padT + plotH / 2})`}
        >
          {truncateLabel(chart.val_axis_title, 24)}
        </text>
      )}
      {ticks.map((tk, idx) => {
        const y = padT + ((axisMax - tk) / span) * plotH;
        return (
          <g key={idx}>
            <line
              x1={padL}
              y1={y}
              x2={padL + plotW}
              y2={y}
              stroke="#cbd5e1"
              strokeWidth={tk === 0 ? 1.1 : 0.7}
            />
            <text
              x={padL - 5}
              y={y + 3.5}
              textAnchor="end"
              fontSize={9}
              fill="#475569"
            >
              {formatTickValue(tk)}
            </text>
          </g>
        );
      })}
      <line x1={padL} y1={padT} x2={padL} y2={padT + plotH} stroke="#64748b" strokeWidth={1} />

      {chart.kind === "scatter" ? (
        (() => {
          const allX = chart.series.flatMap((s, si) =>
            s.x_values && s.x_values.length === s.values.length
              ? s.x_values
              : s.values.map((_, i) => i),
          );
          const xMin = Math.min(...allX, 0);
          const xMax = Math.max(...allX, 1);
          const xSpan = Math.max(xMax - xMin, 1);
          return chart.series.map((ser, sIdx) => {
            const color = ser.color || GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length];
            return (
              <g key={sIdx}>
                {ser.values.map((v, i) => {
                  const xv =
                    ser.x_values && ser.x_values[i] !== undefined ? ser.x_values[i] : i;
                  const cx = padL + ((xv - xMin) / xSpan) * plotW;
                  const cy = padT + ((axisMax - v) / span) * plotH;
                  return (
                    <circle
                      key={i}
                      cx={cx.toFixed(1)}
                      cy={cy.toFixed(1)}
                      r={3.5}
                      fill={color}
                      fillOpacity={0.85}
                      stroke="#ffffff"
                      strokeWidth={0.8}
                    />
                  );
                })}
              </g>
            );
          });
        })()
      ) : chart.kind === "line" || chart.kind === "area" ? (
        chart.series.map((ser, sIdx) => {
          const color = ser.color || GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length];
          const coords = ser.values.map((v, i) => ({
            x: padL + (pointCount > 1 ? (i / (pointCount - 1)) * plotW : plotW / 2),
            y: padT + ((axisMax - v) / span) * plotH,
          }));
          const pts = coords.map((pt) => `${pt.x.toFixed(1)},${pt.y.toFixed(1)}`);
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
              <polyline fill="none" stroke={color} strokeWidth={2} points={pts.join(" ")} />
            </g>
          );
        })
      ) : (
        (() => {
          const groupW = plotW / pointCount;
          const barW = Math.max(
            3,
            (groupW * 0.68) / (isStacked ? 1 : Math.max(1, chart.series.length)),
          );
          const posAccum = new Array<number>(pointCount).fill(0);
          const negAccum = new Array<number>(pointCount).fill(0);
          return chart.series.map((ser, sIdx) => {
            const color = ser.color || GRID_CHART_PALETTE[sIdx % GRID_CHART_PALETTE.length];
            return Array.from({ length: pointCount }, (_, i) => {
              const raw = ser.values[i] ?? 0;
              let vStart = 0;
              let vEnd = raw;
              if (isStacked) {
                let val = raw;
                if (isPercentStacked) {
                  const rowSum = chart.series.reduce((acc, s) => acc + Math.abs(s.values[i] ?? 0), 0) || 1;
                  val = (raw / rowSum) * 100;
                }
                if (val >= 0) {
                  vStart = posAccum[i];
                  vEnd = vStart + val;
                  posAccum[i] = vEnd;
                } else {
                  vStart = negAccum[i];
                  vEnd = vStart + val;
                  negAccum[i] = vEnd;
                }
              }
              const yTop = padT + ((axisMax - Math.max(vStart, vEnd)) / span) * plotH;
              const yBot = padT + ((axisMax - Math.min(vStart, vEnd)) / span) * plotH;
              const bh = Math.max(raw !== 0 ? 2 : 0, yBot - yTop);
              const x =
                padL + i * groupW + groupW * 0.16 + (isStacked ? 0 : sIdx * barW);
              return (
                <rect
                  key={`${sIdx}-${i}`}
                  x={x}
                  y={yTop}
                  width={barW}
                  height={bh}
                  rx={1}
                  fill={ser.point_colors?.[i] || color}
                />
              );
            });
          });
        })()
      )}

      {/* X-Axis Category Labels (all categories rendered with clean thinning if dense) */}
      {cats.map((cat, idx) => {
        if (idx % xStep !== 0) return null;
        const x =
          chart.kind === "line" || chart.kind === "area"
            ? padL + (pointCount > 1 ? (idx / (pointCount - 1)) * plotW : plotW / 2)
            : padL + ((idx + 0.5) / pointCount) * plotW;
        return (
          <text
            key={idx}
            x={x}
            y={padT + plotH + 14}
            textAnchor="middle"
            fontSize={9}
            fill="#475569"
          >
            {truncateLabel(cat, compact ? 8 : 12)}
          </text>
        );
      })}
      {renderLegendRight()}
    </svg>
  );
};
