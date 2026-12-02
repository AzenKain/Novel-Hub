import React, { useId } from "react";
import type { DeckChartPattern, DeckChartSvgProps } from "@/types";

const PALETTE = [
  "#2563EB",
  "#EA580C",
  "#16A34A",
  "#EAB308",
  "#0EA5E9",
  "#9333EA",
];

function renderChartPatternDef(id: string, pat: DeckChartPattern) {
  const prst = (pat.preset || "").toLowerCase();
  const fg = pat.fg_color || "#A6A6A6";
  const bg = pat.bg_color || "#FFFFFF";
  const isDense = prst.startsWith("dk") || prst.startsWith("wd");
  const sw = isDense ? 1.8 : 1.15;

  if (prst.includes("dndiag")) {
    return (
      <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="5" height="5">
        <rect width="5" height="5" fill={bg} />
        <path d="M -1 1 L 1 -1 M 0 5 L 5 0 M 4 6 L 6 4" stroke={fg} strokeWidth={sw} />
      </pattern>
    );
  }
  if (prst.includes("updiag")) {
    return (
      <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="5" height="5">
        <rect width="5" height="5" fill={bg} />
        <path d="M -1 4 L 1 6 M 0 0 L 5 5 M 4 -1 L 6 1" stroke={fg} strokeWidth={sw} />
      </pattern>
    );
  }
  if (prst.includes("diagcross")) {
    return (
      <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="5" height="5">
        <rect width="5" height="5" fill={bg} />
        <path d="M 0 5 L 5 0 M 0 0 L 5 5" stroke={fg} strokeWidth={sw} />
      </pattern>
    );
  }
  if (prst.includes("horz")) {
    return (
      <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="4" height="4">
        <rect width="4" height="4" fill={bg} />
        <line x1="0" y1="2" x2="4" y2="2" stroke={fg} strokeWidth={sw} />
      </pattern>
    );
  }
  if (prst.includes("vert")) {
    return (
      <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="4" height="4">
        <rect width="4" height="4" fill={bg} />
        <line x1="2" y1="0" x2="2" y2="4" stroke={fg} strokeWidth={sw} />
      </pattern>
    );
  }
  if (prst.includes("cross")) {
    return (
      <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="5" height="5">
        <rect width="5" height="5" fill={bg} />
        <path d="M 2.5 0 L 2.5 5 M 0 2.5 L 5 2.5" stroke={fg} strokeWidth={sw} />
      </pattern>
    );
  }
  return (
    <pattern key={id} id={id} patternUnits="userSpaceOnUse" width="4" height="4">
      <rect width="4" height="4" fill={bg} />
      <circle cx="1.5" cy="1.5" r="0.9" fill={fg} />
    </pattern>
  );
}

function formatTick(v: number): string {
  const abs = Math.abs(v);
  if (abs >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}M`;
  if (abs >= 1_000) return `${(v / 1_000).toFixed(1)}K`;
  if (abs > 0 && abs < 10 && Math.abs(v - Math.round(v)) > 0.01) {
    return Number(v.toFixed(2)).toString();
  }
  return Math.round(v).toString();
}

export const DeckChartSvg: React.FC<DeckChartSvgProps> = ({
  chart,
  width,
  height,
}) => {
  const uid = useId().replace(/:/g, "");
  const isPieOrDoughnut =
    chart.chart_type === "pie" || chart.chart_type === "doughnut";
  const w = isPieOrDoughnut ? Math.max(40, width) : Math.max(120, width);
  const h = isPieOrDoughnut ? Math.max(40, height) : Math.max(80, height);
  const series = chart.series || [];
  const cats = chart.categories || [];
  const hasTitle = Boolean(chart.title);
  const hasLegend = Boolean(chart.show_legend && series.length > 0);

  const isHorizontal = chart.chart_type === "bar";
  const padTop = hasTitle ? 28 : 12;
  const padBottom = hasLegend ? 38 : 24;
  const padLeft = isHorizontal ? 54 : 38;
  const padRight = 14;
  const plotW = Math.max(20, w - padLeft - padRight);
  const plotH = Math.max(20, h - padTop - padBottom);

  const seriesColor = (idx: number) =>
    series[idx]?.color || PALETTE[idx % PALETTE.length];

  if (isPieOrDoughnut) {
    const firstSer = series[0];
    const vals = firstSer?.values || [];
    const edgePad = Math.max(2, Math.min(w, h) * 0.05);
    const piePadTop = hasTitle ? 22 : edgePad;
    const piePadBottom = hasLegend ? 26 : edgePad;
    const piePlotW = Math.max(16, w - edgePad * 2);
    const piePlotH = Math.max(16, h - piePadTop - piePadBottom);
    const slicePattern = (idx: number) => {
      const pat = firstSer?.point_patterns?.[idx];
      return pat && pat.preset ? pat : undefined;
    };
    const sliceColor = (idx: number) =>
      firstSer?.point_colors?.[idx] ||
      series[idx]?.color ||
      (idx === 0 ? firstSer?.color : undefined) ||
      PALETTE[idx % PALETTE.length];
    const patternDefs = vals
      .map((_, idx) => {
        const pat = slicePattern(idx);
        return pat ? renderChartPatternDef(`${uid}-pat-${idx}`, pat) : null;
      })
      .filter(Boolean);
    const sliceFill = (idx: number) => {
      const pat = slicePattern(idx);
      return pat ? `url(#${uid}-pat-${idx})` : sliceColor(idx);
    };
    const total = vals.reduce((acc, v) => acc + Math.max(0, v), 0) || 1;
    const cx = w / 2;
    const cy = piePadTop + piePlotH / 2;
    const r = Math.max(10, Math.min(piePlotW, piePlotH) * 0.45);
    const holeRatio =
      chart.hole_size_pct && chart.hole_size_pct > 0 && chart.hole_size_pct < 95
        ? chart.hole_size_pct / 100
        : 0.52;
    const innerR = chart.chart_type === "doughnut" ? r * holeRatio : 0;
    const useSliceBorder = innerR <= 0 || r - innerR >= 8;

    const startDeg =
      chart.first_slice_angle !== undefined
        ? chart.first_slice_angle - 90
        : -90;
    let angle = (startDeg * Math.PI) / 180;
    const slices = vals.map((rawV, idx) => {
      const v = Math.max(0, rawV);
      const frac = v / total;
      const a0 = angle;
      const a1 = angle + frac * Math.PI * 2;
      angle = a1;
      const fill = sliceFill(idx);

      if (frac >= 0.9999) {
        if (innerR > 0) {
          const ringD =
            `M ${cx - r} ${cy} a ${r} ${r} 0 1 0 ${r * 2} 0 a ${r} ${r} 0 1 0 ${-r * 2} 0 Z ` +
            `M ${cx - innerR} ${cy} a ${innerR} ${innerR} 0 1 1 ${innerR * 2} 0 a ${innerR} ${innerR} 0 1 1 ${-innerR * 2} 0 Z`;
          return (
            <path
              key={idx}
              d={ringD}
              fill={fill}
              fillRule="evenodd"
            />
          );
        }
        return (
          <circle
            key={idx}
            cx={cx}
            cy={cy}
            r={r}
            fill={fill}
          />
        );
      }

      const large = frac > 0.5 ? 1 : 0;
      const x0 = cx + r * Math.cos(a0);
      const y0 = cy + r * Math.sin(a0);
      const x1 = cx + r * Math.cos(a1);
      const y1 = cy + r * Math.sin(a1);

      let d: string;
      if (innerR > 0) {
        const ix0 = cx + innerR * Math.cos(a1);
        const iy0 = cy + innerR * Math.sin(a1);
        const ix1 = cx + innerR * Math.cos(a0);
        const iy1 = cy + innerR * Math.sin(a0);
        d = `M ${x0} ${y0} A ${r} ${r} 0 ${large} 1 ${x1} ${y1} L ${ix0} ${iy0} A ${innerR} ${innerR} 0 ${large} 0 ${ix1} ${iy1} Z`;
      } else {
        d = `M ${cx} ${cy} L ${x0} ${y0} A ${r} ${r} 0 ${large} 1 ${x1} ${y1} Z`;
      }
      return (
        <path
          key={idx}
          d={d}
          fill={fill}
          stroke={useSliceBorder ? "#FFFFFF" : "none"}
          strokeWidth={useSliceBorder ? 1 : 0}
        />
      );
    });

    return (
      <svg
        viewBox={`0 0 ${w} ${h}`}
        className="w-full h-full select-none overflow-visible"
      >
        {patternDefs.length > 0 && <defs>{patternDefs}</defs>}
        {hasTitle && (
          <text
            x={w / 2}
            y={18}
            textAnchor="middle"
            fontSize={12}
            fontWeight={600}
            fill="#1F2937"
          >
            {chart.title}
          </text>
        )}
        {slices}
        {hasLegend && (
          <g transform={`translate(${edgePad}, ${h - 10})`}>
            {(cats.length > 0 ? cats : vals.map((_, i) => `#${i + 1}`))
              .slice(0, 6)
              .map((label, idx) => (
                <g
                  key={idx}
                  transform={`translate(${idx * Math.min(82, piePlotW / Math.max(1, Math.min(6, vals.length)))}, 0)`}
                >
                  <rect
                    x={0}
                    y={-8}
                    width={8}
                    height={8}
                    rx={1.5}
                    fill={sliceFill(idx)}
                  />
                  <text x={11} y={0} fontSize={9} fill="#374151">
                    {label.slice(0, 10)}
                  </text>
                </g>
              ))}
          </g>
        )}
      </svg>
    );
  }

  const isRadar = chart.chart_type === "radar";
  const isStacked =
    chart.grouping === "stacked" || chart.grouping === "percentStacked";
  const isPercentStacked = chart.grouping === "percentStacked";

  if (isRadar) {
    const radialCount = Math.max(
      cats.length,
      ...series.map((s) => s.values?.length || 0),
      3,
    );
    const maxRVal = Math.max(
      1,
      ...series.flatMap((s) => (s.values || []).map((v) => Math.max(0, v))),
    );
    const rCx = w / 2;
    const rCy = padTop + plotH / 2;
    const radius = Math.max(18, Math.min(plotW, plotH) * 0.38);
    return (
      <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full select-none">
        {hasTitle && (
          <text
            x={w / 2}
            y={18}
            textAnchor="middle"
            fontSize={12}
            fontWeight={600}
            fill="#1F2937"
          >
            {chart.title}
          </text>
        )}
        {[0.25, 0.5, 0.75, 1].map((ring, ri) => (
          <circle
            key={ri}
            cx={rCx}
            cy={rCy}
            r={radius * ring}
            fill="none"
            stroke="#E5E7EB"
            strokeWidth={0.75}
          />
        ))}
        {Array.from({ length: radialCount }).map((_, ci) => {
          const theta = -Math.PI / 2 + (ci / radialCount) * Math.PI * 2;
          const x2 = rCx + radius * Math.cos(theta);
          const y2 = rCy + radius * Math.sin(theta);
          const lx = rCx + (radius + 11) * Math.cos(theta);
          const ly = rCy + (radius + 11) * Math.sin(theta) + 3;
          return (
            <g key={ci}>
              <line
                x1={rCx}
                y1={rCy}
                x2={x2}
                y2={y2}
                stroke="#E5E7EB"
                strokeWidth={0.75}
              />
              <text
                x={lx}
                y={ly}
                textAnchor="middle"
                fontSize={8}
                fill="#4B5563"
              >
                {(cats[ci] || `${ci + 1}`).slice(0, 10)}
              </text>
            </g>
          );
        })}
        {series.map((s, si) => {
          const pts = Array.from({ length: radialCount }).map((_, ci) => {
            const v = Math.max(0, s.values?.[ci] ?? 0);
            const rr = (v / maxRVal) * radius;
            const theta = -Math.PI / 2 + (ci / radialCount) * Math.PI * 2;
            return `${rCx + rr * Math.cos(theta)},${rCy + rr * Math.sin(theta)}`;
          });
          const color = seriesColor(si);
          return (
            <polygon
              key={si}
              points={pts.join(" ")}
              fill={color}
              fillOpacity={0.18}
              stroke={color}
              strokeWidth={1.75}
            />
          );
        })}
      </svg>
    );
  }

  // Cartesian & scatter charts
  const isScatter = chart.chart_type === "scatter";
  const count = Math.max(
    cats.length,
    ...series.map((s) => s.values?.length || 0),
    1,
  );
  const categoryTotals = Array.from({ length: count }).map((_, ci) =>
    series.reduce((acc, s) => acc + Math.max(0, s.values?.[ci] ?? 0), 0),
  );
  let minVal = 0;
  let maxVal = 0;
  if (isPercentStacked && !isScatter) {
    minVal = 0;
    maxVal = 100;
  } else if (isStacked && !isScatter) {
    for (let ci = 0; ci < count; ci++) {
      let posSum = 0;
      let negSum = 0;
      for (const s of series) {
        const v = s.values?.[ci] ?? 0;
        if (v >= 0) posSum += v;
        else negSum += v;
      }
      if (negSum < minVal) minVal = negSum;
      if (posSum > maxVal) maxVal = posSum;
    }
  } else {
    for (const s of series) {
      for (const v of s.values || []) {
        if (v < minVal) minVal = v;
        if (v > maxVal) maxVal = v;
      }
    }
  }
  if (maxVal === minVal) {
    maxVal = minVal + 1;
  }
  const span = maxVal - minVal || 1;
  const zeroFrac = clamp01Frac((0 - minVal) / span);
  const zeroY = padTop + plotH * (1 - zeroFrac);
  const zeroX = padLeft + plotW * zeroFrac;

  let minX = 0;
  let maxX = 1;
  if (isScatter) {
    const xs = series.flatMap((s) =>
      s.x_values && s.x_values.length > 0
        ? s.x_values
        : (s.values || []).map((_, i) => i + 1),
    );
    if (xs.length > 0) {
      minX = Math.min(0, ...xs);
      maxX = Math.max(...xs);
      if (maxX === minX) maxX = minX + 1;
    }
  }
  const spanX = maxX - minX || 1;

  const gridSteps = [0, 0.25, 0.5, 0.75, 1];

  return (
    <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full select-none">
      {hasTitle && (
        <text
          x={w / 2}
          y={18}
          textAnchor="middle"
          fontSize={12}
          fontWeight={600}
          fill="#1F2937"
        >
          {chart.title}
        </text>
      )}

      {/* Gridlines & value ticks */}
      {!isHorizontal &&
        gridSteps.map((step, i) => {
          const valAt = minVal + span * step;
          const y = padTop + plotH * (1 - step);
          return (
            <g key={i}>
              <line
                x1={padLeft}
                y1={y}
                x2={padLeft + plotW}
                y2={y}
                stroke="#E5E7EB"
                strokeWidth={0.75}
              />
              <text
                x={padLeft - 4}
                y={y + 3}
                textAnchor="end"
                fontSize={8}
                fill="#6B7280"
              >
                {formatTick(valAt)}
              </text>
            </g>
          );
        })}

      {isHorizontal &&
        gridSteps.map((step, i) => {
          const valAt = minVal + span * step;
          const x = padLeft + plotW * step;
          return (
            <g key={i}>
              <line
                x1={x}
                y1={padTop}
                x2={x}
                y2={padTop + plotH}
                stroke="#E5E7EB"
                strokeWidth={0.75}
              />
              <text
                x={x}
                y={padTop + plotH + 11}
                textAnchor="middle"
                fontSize={8}
                fill="#6B7280"
              >
                {formatTick(valAt)}
              </text>
            </g>
          );
        })}

      {/* Axes */}
      <line
        x1={padLeft}
        y1={padTop}
        x2={padLeft}
        y2={padTop + plotH}
        stroke="#9CA3AF"
        strokeWidth={1}
      />
      <line
        x1={padLeft}
        y1={isHorizontal ? padTop + plotH : zeroY}
        x2={padLeft + plotW}
        y2={isHorizontal ? padTop + plotH : zeroY}
        stroke="#9CA3AF"
        strokeWidth={1}
      />
      {isHorizontal && minVal < 0 && maxVal > 0 && (
        <line
          x1={zeroX}
          y1={padTop}
          x2={zeroX}
          y2={padTop + plotH}
          stroke="#6B7280"
          strokeWidth={1}
        />
      )}

      {/* Category / X-axis labels */}
      {isScatter
        ? gridSteps.map((step, i) => {
            const x = padLeft + plotW * step;
            const xv = minX + spanX * step;
            return (
              <text
                key={i}
                x={x}
                y={padTop + plotH + 12}
                textAnchor="middle"
                fontSize={8}
                fill="#4B5563"
              >
                {formatTick(xv)}
              </text>
            );
          })
        : isHorizontal
          ? Array.from({ length: count }).map((_, ci) => {
              const groupH = plotH / count;
              const cy = padTop + groupH * (ci + 0.5) + 3;
              const lbl = cats[ci] || `${ci + 1}`;
              return (
                <text
                  key={ci}
                  x={padLeft - 5}
                  y={cy}
                  textAnchor="end"
                  fontSize={8.5}
                  fill="#4B5563"
                >
                  {lbl.slice(0, 10)}
                </text>
              );
            })
          : Array.from({ length: count }).map((_, ci) => {
              const slotW = plotW / count;
              const cx = padLeft + slotW * (ci + 0.5);
              const lbl = cats[ci] || `${ci + 1}`;
              return (
                <text
                  key={ci}
                  x={cx}
                  y={padTop + plotH + 12}
                  textAnchor="middle"
                  fontSize={8.5}
                  fill="#4B5563"
                >
                  {lbl.slice(0, 12)}
                </text>
              );
            })}

      {/* Series geometry */}
      {isScatter
        ? series.map((s, si) => {
            const color = seriesColor(si);
            const vals = s.values || [];
            const xVals = s.x_values || [];
            return (
              <g key={si}>
                {vals.map((val, pi) => {
                  const xv = xVals[pi] ?? pi + 1;
                  const cx = padLeft + ((xv - minX) / spanX) * plotW;
                  const cy = padTop + plotH * (1 - (val - minVal) / span);
                  return (
                    <circle
                      key={pi}
                      cx={cx}
                      cy={cy}
                      r={3.5}
                      fill={color}
                      fillOpacity={0.88}
                    />
                  );
                })}
              </g>
            );
          })
        : chart.chart_type === "line" || chart.chart_type === "area"
          ? series.map((s, si) => {
              const pts = Array.from({ length: count }).map((_, ci) => {
                const x = padLeft + (plotW / count) * (ci + 0.5);
                const val = s.values?.[ci] ?? 0;
                const y = padTop + plotH * (1 - (val - minVal) / span);
                return { x, y };
              });
              const poly = pts.map((p) => `${p.x},${p.y}`).join(" ");
              const areaD =
                pts.length > 0
                  ? `M ${pts[0].x} ${zeroY} ` +
                    pts.map((p) => `L ${p.x} ${p.y}`).join(" ") +
                    ` L ${pts[pts.length - 1].x} ${zeroY} Z`
                  : "";
              const color = seriesColor(si);
              return (
                <g key={si}>
                  {chart.chart_type === "area" && areaD && (
                    <path d={areaD} fill={color} fillOpacity={0.22} />
                  )}
                  <polyline
                    fill="none"
                    stroke={color}
                    strokeWidth={2}
                    points={poly}
                  />
                  {pts.map((p, pi) => (
                    <circle key={pi} cx={p.x} cy={p.y} r={3} fill={color} />
                  ))}
                </g>
              );
            })
          : isHorizontal
            ? series.map((s, si) => {
                const groupH = plotH / count;
                const barH = isStacked
                  ? Math.max(4, groupH * 0.68)
                  : Math.max(
                      3,
                      (groupH * 0.72) / Math.max(1, series.length),
                    );
                const groupPad = isStacked
                  ? (groupH - barH) / 2
                  : (groupH - barH * series.length) / 2;
                const color = seriesColor(si);
                return (
                  <g key={si}>
                    {Array.from({ length: count }).map((_, ci) => {
                      const rawV = s.values?.[ci] ?? 0;
                      const tot = categoryTotals[ci] || 1;
                      const val = isPercentStacked ? (rawV / tot) * 100 : rawV;
                      let baseV = 0;
                      if (isStacked) {
                        for (let pi = 0; pi < si; pi++) {
                          const pv = series[pi]?.values?.[ci] ?? 0;
                          if ((val >= 0 && pv >= 0) || (val < 0 && pv < 0)) {
                            baseV += isPercentStacked ? (pv / tot) * 100 : pv;
                          }
                        }
                      }
                      const x0 =
                        padLeft + ((baseV - minVal) / span) * plotW;
                      const x1 =
                        padLeft + ((baseV + val - minVal) / span) * plotW;
                      const x = Math.min(x0, x1);
                      const bw = Math.max(1, Math.abs(x1 - x0));
                      const y = isStacked
                        ? padTop + ci * groupH + groupPad
                        : padTop + ci * groupH + groupPad + si * barH;
                      return (
                        <rect
                          key={ci}
                          x={x}
                          y={y}
                          width={bw}
                          height={barH}
                          fill={color}
                          rx={1.5}
                        />
                      );
                    })}
                  </g>
                );
              })
            : series.map((s, si) => {
                const groupW = plotW / count;
                const barW = isStacked
                  ? Math.max(5, groupW * 0.68)
                  : Math.max(
                      4,
                      (groupW * 0.7) / Math.max(1, series.length),
                    );
                const groupPad = isStacked
                  ? (groupW - barW) / 2
                  : (groupW - barW * series.length) / 2;
                const color = seriesColor(si);
                return (
                  <g key={si}>
                    {Array.from({ length: count }).map((_, ci) => {
                      const rawV = s.values?.[ci] ?? 0;
                      const tot = categoryTotals[ci] || 1;
                      const val = isPercentStacked ? (rawV / tot) * 100 : rawV;
                      let baseV = 0;
                      if (isStacked) {
                        for (let pi = 0; pi < si; pi++) {
                          const pv = series[pi]?.values?.[ci] ?? 0;
                          if ((val >= 0 && pv >= 0) || (val < 0 && pv < 0)) {
                            baseV += isPercentStacked ? (pv / tot) * 100 : pv;
                          }
                        }
                      }
                      const y0 =
                        padTop + plotH * (1 - (baseV - minVal) / span);
                      const y1 =
                        padTop + plotH * (1 - (baseV + val - minVal) / span);
                      const x = isStacked
                        ? padLeft + ci * groupW + groupPad
                        : padLeft + ci * groupW + groupPad + si * barW;
                      const y = Math.min(y0, y1);
                      const bh = Math.max(1, Math.abs(y1 - y0));
                      return (
                        <rect
                          key={ci}
                          x={x}
                          y={y}
                          width={barW}
                          height={bh}
                          fill={color}
                          rx={1.5}
                        />
                      );
                    })}
                  </g>
                );
              })}

      {/* Legend */}
      {hasLegend && (
        <g transform={`translate(${padLeft}, ${h - 10})`}>
          {series.slice(0, 5).map((s, si) => (
            <g
              key={si}
              transform={`translate(${si * Math.min(90, plotW / Math.max(1, Math.min(5, series.length)))}, 0)`}
            >
              <rect
                x={0}
                y={-8}
                width={8}
                height={8}
                rx={1.5}
                fill={seriesColor(si)}
              />
              <text x={11} y={0} fontSize={9} fill="#374151">
                {(s.name || `Series ${si + 1}`).slice(0, 12)}
              </text>
            </g>
          ))}
        </g>
      )}
    </svg>
  );
};

function clamp01Frac(v: number): number {
  return Math.max(0, Math.min(1, v));
}
