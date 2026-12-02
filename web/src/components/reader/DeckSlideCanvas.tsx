import React, { useId } from "react";
import type {
  DeckElement,
  DeckFill,
  DeckSlideCanvasProps,
  DeckStroke,
  DeckTextBody,
  DeckTextParagraph,
} from "@/types";
import { sanitizeSafeHref } from "@/utils/readerHtml";
import { DeckChartSvg } from "./DeckChartSvg";

// Slide coordinate space matches 1pt via SVG/CSS transform scaling in DeckReader
const PT_TO_PX = 1.0;

function hexWithOpacity(color?: string, opacity?: number): string {
  if (!color || color === "none") return "transparent";
  const op = opacity ?? 1;
  if (op <= 0) return "transparent";
  if (op >= 0.999) return color;
  const clean = color.replace(/^#/, "");
  if (clean.length === 6) {
    const r = Number.parseInt(clean.slice(0, 2), 16);
    const g = Number.parseInt(clean.slice(2, 4), 16);
    const b = Number.parseInt(clean.slice(4, 6), 16);
    if (Number.isFinite(r) && Number.isFinite(g) && Number.isFinite(b)) {
      return `rgba(${r}, ${g}, ${b}, ${Number(op.toFixed(3))})`;
    }
  }
  return color;
}

function linearGradientCoords(angleDeg = 0): {
  x1: string;
  y1: string;
  x2: string;
  y2: string;
} {
  const rad = ((angleDeg ?? 0) * Math.PI) / 180;
  const dx = Math.cos(rad) * 50;
  const dy = Math.sin(rad) * 50;
  return {
    x1: `${(50 - dx).toFixed(1)}%`,
    y1: `${(50 - dy).toFixed(1)}%`,
    x2: `${(50 + dx).toFixed(1)}%`,
    y2: `${(50 + dy).toFixed(1)}%`,
  };
}

function fillToCssBackground(fill?: DeckFill): React.CSSProperties {
  if (!fill || fill.kind === "none") {
    return { backgroundColor: "#FFFFFF" };
  }
  if (fill.kind === "solid" && fill.color) {
    return { backgroundColor: hexWithOpacity(fill.color, fill.opacity) };
  }
  if (fill.kind === "linear" && fill.stops && fill.stops.length > 0) {
    const stops = fill.stops
      .map(
        (s) =>
          `${hexWithOpacity(s.color, s.opacity)} ${Math.round(s.position * 100)}%`,
      )
      .join(", ");
    const cssDeg = Math.round((fill.angle_deg ?? 90) + 90) % 360;
    return { backgroundImage: `linear-gradient(${cssDeg}deg, ${stops})` };
  }
  if (fill.kind === "radial" && fill.stops && fill.stops.length > 0) {
    const stops = fill.stops
      .map(
        (s) =>
          `${hexWithOpacity(s.color, s.opacity)} ${Math.round(s.position * 100)}%`,
      )
      .join(", ");
    return { backgroundImage: `radial-gradient(circle, ${stops})` };
  }
  if (fill.kind === "picture" && fill.asset_url) {
    return {
      backgroundImage: `url("${fill.asset_url}")`,
      backgroundSize: fill.tile ? "auto" : "cover",
      backgroundRepeat: fill.tile ? "repeat" : "no-repeat",
      backgroundPosition: "center",
    };
  }
  return { backgroundColor: "#FFFFFF" };
}

function strokeDashArray(dash?: string, w = 1): string | undefined {
  switch (dash) {
    case "dot":
    case "sysDot":
      return `${w * 1.5} ${w * 2}`;
    case "dash":
    case "sysDash":
      return `${w * 4} ${w * 3}`;
    case "lgDash":
      return `${w * 7} ${w * 3}`;
    case "dashDot":
      return `${w * 4} ${w * 2} ${w * 1.5} ${w * 2}`;
    default:
      return undefined;
  }
}

function renderArrowMarkerShape(kind: string, color: string, isHead: boolean) {
  switch (kind) {
    case "oval":
      return <circle cx="4" cy="4" r="3" fill={color} />;
    case "diamond":
      return <path d="M 4 0.5 L 7.5 4 L 4 7.5 L 0.5 4 Z" fill={color} />;
    case "open":
      return isHead ? (
        <path d="M 7 1 L 1 4 L 7 7" fill="none" stroke={color} strokeWidth="1.4" />
      ) : (
        <path d="M 1 1 L 7 4 L 1 7" fill="none" stroke={color} strokeWidth="1.4" />
      );
    case "stealth":
      return isHead ? (
        <path d="M 8 0.5 L 0 4 L 8 7.5 L 5.8 4 Z" fill={color} />
      ) : (
        <path d="M 0 0.5 L 8 4 L 0 7.5 L 2.2 4 Z" fill={color} />
      );
    default:
      return isHead ? (
        <path d="M 8 0 L 0 4 L 8 8 Z" fill={color} />
      ) : (
        <path d="M 0 0 L 8 4 L 0 8 Z" fill={color} />
      );
  }
}

function borderCss(stroke?: DeckStroke): string | undefined {
  if (!stroke) return undefined;
  if (stroke.color === "none" || stroke.width_pt === 0 || (stroke.opacity ?? 1) <= 0) {
    return "none";
  }
  if (!stroke.color) return undefined;
  return `${Math.max(0.75, stroke.width_pt)}px solid ${hexWithOpacity(stroke.color, stroke.opacity)}`;
}

function toAlphaLetters(n: number, upper: boolean): string {
  let num = Math.max(1, n);
  let res = "";
  while (num > 0) {
    num--;
    const code = (upper ? 65 : 97) + (num % 26);
    res = String.fromCharCode(code) + res;
    num = Math.floor(num / 26);
  }
  return res;
}

function formatAutoBullet(p: DeckTextParagraph, num: number): string {
  if (p.bullet_type === "none" || !p.bullet_type) return "";
  if (p.bullet_type === "char") return p.bullet_char || "•";
  const tp = p.auto_num_type || "arabicPeriod";

  let stem = String(num);
  if (tp.startsWith("alphaLc")) {
    stem = toAlphaLetters(num, false);
  } else if (tp.startsWith("alphaUc")) {
    stem = toAlphaLetters(num, true);
  } else if (tp.startsWith("romanLc")) {
    stem = toRoman(num).toLowerCase();
  } else if (tp.startsWith("romanUc")) {
    stem = toRoman(num);
  }

  if (tp.endsWith("ParenBoth")) return `(${stem})`;
  if (tp.endsWith("ParenR")) return `${stem})`;
  if (tp.endsWith("Plain")) return stem;
  return `${stem}.`;
}

function toRoman(n: number): string {
  const table: Array<[number, string]> = [
    [1000, "M"],
    [900, "CM"],
    [500, "D"],
    [400, "CD"],
    [100, "C"],
    [90, "XC"],
    [50, "L"],
    [40, "XL"],
    [10, "X"],
    [9, "IX"],
    [5, "V"],
    [4, "IV"],
    [1, "I"],
  ];
  let rem = Math.max(1, n);
  let out = "";
  for (const [val, sym] of table) {
    while (rem >= val) {
      out += sym;
      rem -= val;
    }
  }
  return out;
}

const TextBodyView: React.FC<{ body: DeckTextBody; interactive: boolean }> = ({
  body,
  interactive,
}) => {
  const fontScale = body.font_scale && body.font_scale > 0 ? body.font_scale : 1;
  const justifyContent =
    body.vert_align === "middle"
      ? "center"
      : body.vert_align === "bottom"
        ? "flex-end"
        : "flex-start";

  const levelCounters: Record<number, number> = {};
  let prevAutoLevel: number | null = null;
  let prevAutoStart: number | undefined;

  return (
    <div
      className="w-full h-full flex flex-col overflow-visible box-border"
      style={{
        justifyContent,
        paddingLeft: `${(body.margin_left_pt ?? 4) * PT_TO_PX}px`,
        paddingRight: `${(body.margin_right_pt ?? 4) * PT_TO_PX}px`,
        paddingTop: `${(body.margin_top_pt ?? 2) * PT_TO_PX}px`,
        paddingBottom: `${(body.margin_bottom_pt ?? 2) * PT_TO_PX}px`,
        whiteSpace: body.wrap ? "pre-wrap" : "pre",
        overflowWrap: "break-word",
      }}
    >
      {body.paragraphs.map((p, pi) => {
        const hasVisibleRuns = p.runs.some(
          (r) => !r.break && r.text.length > 0,
        );
        if (!hasVisibleRuns) {
          return <div key={pi} style={{ minHeight: "0.6em" }} />;
        }
        const lvl = p.level ?? 0;
        let autoNum = p.auto_num_start || 1;
        if (p.bullet_type === "auto") {
          if (prevAutoLevel !== null && lvl > prevAutoLevel) {
            levelCounters[lvl] = p.auto_num_start || 1;
          } else if (
            levelCounters[lvl] == null ||
            (p.auto_num_start != null &&
              prevAutoStart !== p.auto_num_start &&
              prevAutoLevel === null)
          ) {
            levelCounters[lvl] = p.auto_num_start || 1;
          } else {
            levelCounters[lvl] += 1;
          }
          // Reset deeper levels
          for (const k of Object.keys(levelCounters)) {
            if (Number(k) > lvl) delete levelCounters[Number(k)];
          }
          autoNum = levelCounters[lvl];
          prevAutoLevel = lvl;
          prevAutoStart = p.auto_num_start;
        } else {
          for (const k of Object.keys(levelCounters)) {
            if (Number(k) >= lvl) delete levelCounters[Number(k)];
          }
          prevAutoLevel = null;
        }
        const marker = formatAutoBullet(p, autoNum);
        const firstRunSz =
          p.runs.find((r) => !r.break && r.font_size_pt && r.font_size_pt > 0)
            ?.font_size_pt ?? 16;
        const paraFontPx = firstRunSz * fontScale * PT_TO_PX;

        return (
          <div
            key={pi}
            style={{
              textAlign:
                (p.align as React.CSSProperties["textAlign"]) || "left",
              marginLeft: `${(p.margin_left_pt ?? 0) * PT_TO_PX}px`,
              textIndent: marker
                ? undefined
                : `${(p.indent_pt ?? 0) * PT_TO_PX}px`,
              marginTop: p.space_before_pt
                ? `${p.space_before_pt * PT_TO_PX}px`
                : undefined,
              marginBottom: p.space_after_pt
                ? `${p.space_after_pt * PT_TO_PX}px`
                : undefined,
              fontSize: `${paraFontPx}px`,
              lineHeight:
                p.line_spacing_mult && p.line_spacing_mult > 0
                  ? p.line_spacing_mult
                  : 1.15,
              display: marker ? "flex" : undefined,
              alignItems: marker ? "baseline" : undefined,
              gap: marker ? "0.38em" : undefined,
            }}
          >
            {marker && (
              <span
                className="shrink-0 select-none"
                style={{
                  color: p.bullet_color || p.runs[0]?.color || "inherit",
                  fontSize: p.runs[0]?.font_size_pt
                    ? `${p.runs[0].font_size_pt * fontScale * PT_TO_PX}px`
                    : undefined,
                }}
              >
                {marker}
              </span>
            )}
            <span className={marker ? "min-w-0 flex-1" : undefined}>
              {p.runs.map((r, ri) => {
                if (r.break) {
                  return <br key={ri} />;
                }
                const sz = (r.font_size_pt || 16) * fontScale * PT_TO_PX;
                const deco: string[] = [];
                if (r.underline) deco.push("underline");
                if (r.strike) deco.push("line-through");

                const style: React.CSSProperties = {
                  fontFamily: r.font_family
                    ? `"${r.font_family}", sans-serif`
                    : undefined,
                  fontSize: `${sz}px`,
                  fontWeight: r.bold ? 700 : 400,
                  fontStyle: r.italic ? "italic" : undefined,
                  textDecoration: deco.length > 0 ? deco.join(" ") : undefined,
                  color: r.color || undefined,
                  backgroundColor: r.highlight || undefined,
                  textTransform: r.caps === "all" ? "uppercase" : undefined,
                  fontVariant: r.caps === "small" ? "small-caps" : undefined,
                  verticalAlign:
                    r.vert_align === "superscript"
                      ? "super"
                      : r.vert_align === "subscript"
                        ? "sub"
                        : undefined,
                };

                const safeHref = interactive ? sanitizeSafeHref(r.hyperlink) : "";
                if (safeHref) {
                  return (
                    <a
                      key={ri}
                      href={safeHref}
                      target="_blank"
                      rel="noopener noreferrer"
                      style={style}
                      onClick={(e) => e.stopPropagation()}
                    >
                      {r.text}
                    </a>
                  );
                }
                return (
                  <span key={ri} style={style}>
                    {r.text}
                  </span>
                );
              })}
            </span>
          </div>
        );
      })}
    </div>
  );
};

const DeckSlideCanvasInner: React.FC<DeckSlideCanvasProps> = ({
  slide,
  slideWidthPt,
  slideHeightPt,
  scale,
  interactive = true,
  onImageClick,
}) => {
  const uid = useId().replace(/:/g, "");
  const w = Math.max(100, slideWidthPt || 960);
  const h = Math.max(100, slideHeightPt || 540);
  const bgStyle = fillToCssBackground(slide.background);

  const renderElement = (
    el: DeckElement,
    idx: number,
    keyPrefix = "el",
  ): React.ReactNode => {
    const elKey = `${keyPrefix}-${idx}`;
    const ew = Math.max(1, el.width || 1);
    const eh = Math.max(1, el.height || 1);
    const flipParts: string[] = [];
    if (el.flip_h) flipParts.push("scaleX(-1)");
    if (el.flip_v) flipParts.push("scaleY(-1)");
    const flipTransform =
      flipParts.length > 0 ? flipParts.join(" ") : undefined;
    const combinedTransform =
      [el.rotation_deg ? `rotate(${el.rotation_deg}deg)` : "", flipTransform]
        .filter(Boolean)
        .join(" ") || undefined;

    const boxStyle: React.CSSProperties = {
      position: "absolute",
      left: `${el.x}px`,
      top: `${el.y}px`,
      width: `${ew}px`,
      height: `${eh}px`,
      opacity: el.opacity ?? 1,
      transform: el.rotation_deg ? `rotate(${el.rotation_deg}deg)` : undefined,
      transformOrigin: "center center",
      filter: el.shadow
        ? `drop-shadow(${el.shadow.offset_x_pt}px ${el.shadow.offset_y_pt}px ${el.shadow.blur_pt}px ${hexWithOpacity(el.shadow.color, el.shadow.opacity)})`
        : undefined,
    };

    if (el.kind === "group") {
      const groupChildren = el.children || [];
      return (
        <div
          key={elKey}
          data-deck-group={el.name || el.id || elKey}
          style={{ ...boxStyle, transform: combinedTransform }}
        >
          {groupChildren.map((child, ci) =>
            renderElement(child, ci, `${elKey}-g`),
          )}
        </div>
      );
    }

    if (el.kind === "picture" && el.asset_url) {
      const l = el.crop_left || 0;
      const t = el.crop_top || 0;
      const r = el.crop_right || 0;
      const b = el.crop_bottom || 0;
      const hasCrop = l > 0 || t > 0 || r > 0 || b > 0;
      const visW = Math.max(0.01, 1 - l - r);
      const visH = Math.max(0.01, 1 - t - b);
      return (
        <div key={elKey} style={boxStyle} className="overflow-hidden">
          <img
            src={el.asset_url}
            alt={el.alt_text || el.name || ""}
            draggable={false}
            onClick={(e) => {
              if (!interactive || !onImageClick || !el.asset_url) return;
              e.stopPropagation();
              onImageClick({
                image_url: el.asset_url,
                x: e.clientX,
                y: e.clientY,
              });
            }}
            style={
              hasCrop
                ? {
                    position: "absolute",
                    left: `${(-l / visW) * 100}%`,
                    top: `${(-t / visH) * 100}%`,
                    width: `${(1 / visW) * 100}%`,
                    height: `${(1 / visH) * 100}%`,
                    maxWidth: "none",
                    maxHeight: "none",
                    objectFit: "fill",
                    transform: flipTransform,
                    cursor: interactive && onImageClick ? "pointer" : "default",
                  }
                : {
                    width: "100%",
                    height: "100%",
                    objectFit: "fill",
                    transform: flipTransform,
                    cursor: interactive && onImageClick ? "pointer" : "default",
                  }
            }
          />
        </div>
      );
    }

    if (el.kind === "media" && el.asset_url) {
      return (
        <div
          key={elKey}
          style={boxStyle}
          className="flex items-center justify-center bg-black/80 rounded overflow-hidden"
        >
          {el.media_kind === "audio" ? (
            <audio
              controls={interactive}
              preload="metadata"
              src={el.asset_url}
              className="w-full"
            />
          ) : (
            <video
              controls={interactive}
              preload="metadata"
              src={el.asset_url}
              className="w-full h-full object-contain"
            />
          )}
        </div>
      );
    }

    if (el.kind === "table" && el.table) {
      const tbl = el.table;
      return (
        <div key={elKey} style={boxStyle} className="overflow-hidden">
          <table className="deck-table w-full h-full border-collapse table-fixed">
            {tbl.col_widths_pt && tbl.col_widths_pt.length > 0 && (
              <colgroup>
                {tbl.col_widths_pt.map((cw, ci) => (
                  <col key={ci} style={{ width: `${cw}px` }} />
                ))}
              </colgroup>
            )}
            <tbody>
              {tbl.rows.map((row, ri) => (
                <tr
                  key={ri}
                  style={
                    row.height_pt
                      ? { height: `${row.height_pt}px` }
                      : undefined
                  }
                >
                  {row.cells.map((cell, ci) => {
                    if (cell.merged) return null;
                    const cellBg =
                      cell.fill && cell.fill.kind !== "none"
                        ? fillToCssBackground(cell.fill)
                        : tbl.header_row && ri === 0
                          ? { backgroundColor: "rgba(37, 99, 235, 0.12)" }
                          : tbl.banded_rows && ri % 2 === 1
                            ? { backgroundColor: "rgba(15, 23, 42, 0.04)" }
                            : {};
                    return (
                      <td
                        key={ci}
                        colSpan={cell.col_span && cell.col_span > 1 ? cell.col_span : undefined}
                        rowSpan={cell.row_span && cell.row_span > 1 ? cell.row_span : undefined}
                        style={{
                          ...cellBg,
                          borderTop: borderCss(cell.border_top),
                          borderRight: borderCss(cell.border_right),
                          borderBottom: borderCss(cell.border_bottom),
                          borderLeft: borderCss(cell.border_left),
                          verticalAlign: cell.vert_align || "middle",
                          padding: cell.text ? 0 : "2px 4px",
                        }}
                      >
                        {cell.text && (
                          <TextBodyView
                            body={cell.text}
                            interactive={interactive}
                          />
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    }

    if (el.kind === "chart" && el.chart) {
      return (
        <div key={elKey} style={boxStyle}>
          <DeckChartSvg chart={el.chart} width={ew} height={eh} />
        </div>
      );
    }

    // Vector Shape / Connector + Text overlay
    const gradId = `${uid}-g-${elKey}`;
    const patId = `${uid}-p-${elKey}`;
    const headMarkerId = `${uid}-ah-${elKey}`;
    const tailMarkerId = `${uid}-at-${elKey}`;
    const hasGradient =
      el.fill &&
      (el.fill.kind === "linear" || el.fill.kind === "radial") &&
      el.fill.stops &&
      el.fill.stops.length > 0;
    const hasPictureFill =
      el.fill?.kind === "picture" && Boolean(el.fill.asset_url);
    const svgFill = hasGradient
      ? `url(#${gradId})`
      : hasPictureFill
        ? `url(#${patId})`
        : el.fill?.kind === "solid" && el.fill.color
          ? el.fill.color
          : "none";
    const fillOpacity = el.fill?.opacity ?? 1;
    const strokeColor =
      el.stroke?.color && el.stroke.color !== "none"
        ? hexWithOpacity(el.stroke.color, el.stroke.opacity)
        : el.kind === "connector"
          ? "#1F2937"
          : "none";
    const strokeW =
      el.stroke?.width_pt ?? (el.kind === "connector" ? 1.5 : 0);
    const vbW = Math.max(1, el.view_box_w || ew);
    const vbH = Math.max(1, el.view_box_h || eh);
    const vbScale = ew > 0 && vbW > 0 ? vbW / ew : 1;
    const scaledStrokeW = strokeW * vbScale;
    const linCoords = linearGradientCoords(el.fill?.angle_deg);

    return (
      <div key={elKey} style={boxStyle}>
        {el.svg_path &&
          (el.fill || el.stroke || el.kind === "connector") && (
            <svg
              viewBox={`0 0 ${vbW} ${vbH}`}
              className="absolute inset-0 w-full h-full overflow-visible pointer-events-none"
              preserveAspectRatio="none"
              style={{
                transform: flipTransform,
                transformOrigin: "center center",
              }}
            >
              <defs>
                {hasPictureFill && el.fill?.asset_url && (
                  <pattern
                    id={patId}
                    patternContentUnits="objectBoundingBox"
                    width="1"
                    height="1"
                  >
                    <image
                      href={el.fill.asset_url}
                      width="1"
                      height="1"
                      preserveAspectRatio="xMidYMid slice"
                    />
                  </pattern>
                )}
                {hasGradient && el.fill?.kind === "linear" && (
                  <linearGradient
                    id={gradId}
                    x1={linCoords.x1}
                    y1={linCoords.y1}
                    x2={linCoords.x2}
                    y2={linCoords.y2}
                  >
                    {el.fill.stops!.map((s, si) => (
                      <stop
                        key={si}
                        offset={`${Math.round(s.position * 100)}%`}
                        stopColor={s.color}
                        stopOpacity={s.opacity ?? 1}
                      />
                    ))}
                  </linearGradient>
                )}
                {hasGradient && el.fill?.kind === "radial" && (
                  <radialGradient id={gradId}>
                    {el.fill.stops!.map((s, si) => (
                      <stop
                        key={si}
                        offset={`${Math.round(s.position * 100)}%`}
                        stopColor={s.color}
                        stopOpacity={s.opacity ?? 1}
                      />
                    ))}
                  </radialGradient>
                )}
                {el.stroke?.head_arrow && (
                  <marker
                    id={headMarkerId}
                    viewBox="0 0 8 8"
                    markerWidth="5"
                    markerHeight="5"
                    refX={el.stroke.head_arrow === "oval" || el.stroke.head_arrow === "diamond" ? "4" : "2"}
                    refY="4"
                    orient="auto"
                  >
                    {renderArrowMarkerShape(el.stroke.head_arrow, strokeColor, true)}
                  </marker>
                )}
                {el.stroke?.tail_arrow && (
                  <marker
                    id={tailMarkerId}
                    viewBox="0 0 8 8"
                    markerWidth="5"
                    markerHeight="5"
                    refX={el.stroke.tail_arrow === "oval" || el.stroke.tail_arrow === "diamond" ? "4" : "6"}
                    refY="4"
                    orient="auto"
                  >
                    {renderArrowMarkerShape(el.stroke.tail_arrow, strokeColor, false)}
                  </marker>
                )}
              </defs>
              <path
                d={el.svg_path}
                fill={el.kind === "connector" ? "none" : svgFill}
                fillOpacity={fillOpacity}
                fillRule={!el.preset_geom ? "evenodd" : undefined}
                stroke={strokeColor}
                strokeWidth={scaledStrokeW}
                strokeDasharray={strokeDashArray(el.stroke?.dash, scaledStrokeW)}
                markerStart={
                  el.stroke?.head_arrow ? `url(#${headMarkerId})` : undefined
                }
                markerEnd={
                  el.stroke?.tail_arrow ? `url(#${tailMarkerId})` : undefined
                }
              />
            </svg>
          )}
        {el.text && (
          <div className="relative w-full h-full z-10">
            <TextBodyView body={el.text} interactive={interactive} />
          </div>
        )}
      </div>
    );
  };

  return (
    <div
      className="deck-slide-surface relative overflow-hidden shrink-0"
      style={{
        width: `${w * scale}px`,
        height: `${h * scale}px`,
      }}
    >
      <div
        className={`relative overflow-hidden origin-top-left ${interactive ? "select-text" : "select-none pointer-events-none"}`}
        style={{
          width: `${w}px`,
          height: `${h}px`,
          transform: `scale(${scale})`,
          ...bgStyle,
        }}
      >
        {slide.elements.map((el, idx) => renderElement(el, idx))}
      </div>
    </div>
  );
};

export const DeckSlideCanvas = React.memo(DeckSlideCanvasInner);
