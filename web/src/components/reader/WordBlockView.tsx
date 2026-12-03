import React from "react";
import type {
  WordBlock,
  WordParagraph,
  WordRule,
  WordRun,
  WordTable,
  WordTabStop,
  WordViewMode,
} from "@/types";
import { getMediaUrl } from "@/config/api";
import type { ReaderTheme } from "@/stores";

export interface WordThemePalette {
  paperBg: string;
  deskBg: string;
  text: string;
  muted: string;
  border: string;
  link: string;
  isDark: boolean;
}

export function getWordThemePalette(theme: ReaderTheme): WordThemePalette {
  switch (theme) {
    case "sepia":
    case "warm":
      return {
        paperBg: "#fbf6ec",
        deskBg: "#ece1cd",
        text: "#3a2e21",
        muted: "#705d49",
        border: "#cbb99f",
        link: "#8b4513",
        isDark: false,
      };
    case "eink":
      return {
        paperBg: "#f6f6f4",
        deskBg: "#e3e3de",
        text: "#111111",
        muted: "#4a4a4a",
        border: "#b8b8b2",
        link: "#1f2937",
        isDark: false,
      };
    case "coffee":
      return {
        paperBg: "#251c17",
        deskBg: "#17110d",
        text: "#ead9c9",
        muted: "#b59b84",
        border: "#46352a",
        link: "#e6a86c",
        isDark: true,
      };
    case "dim":
      return {
        paperBg: "#222733",
        deskBg: "#161a23",
        text: "#dde3ee",
        muted: "#9aa5b8",
        border: "#363e50",
        link: "#7db3ff",
        isDark: true,
      };
    case "dark":
      return {
        paperBg: "#1b1f29",
        deskBg: "#11141b",
        text: "#e4e8f0",
        muted: "#9ca5b8",
        border: "#343b4a",
        link: "#7db3ff",
        isDark: true,
      };
    default:
      return {
        paperBg: "#ffffff",
        deskBg: "#e6eaf0",
        text: "#181c23",
        muted: "#5b6472",
        border: "#cfd6e0",
        link: "#1d4ed8",
        isDark: false,
      };
  }
}

function hexLuminance(color: string): number | null {
  const m = color.trim().match(/^#([0-9a-f]{6})$/i);
  if (!m) return null;
  const hex = m[1];
  const r = Number.parseInt(hex.slice(0, 2), 16) / 255;
  const g = Number.parseInt(hex.slice(2, 4), 16) / 255;
  const b = Number.parseInt(hex.slice(4, 6), 16) / 255;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function adaptTextColor(
  color: string | undefined,
  palette: WordThemePalette,
  hasLightHighlight: boolean,
): string | undefined {
  if (!color) return undefined;
  if (!palette.isDark || hasLightHighlight) return color;
  const lum = hexLuminance(color);
  if (lum !== null && lum < 0.25) {
    return palette.text;
  }
  return color;
}

function adaptBorderCss(
  border: string | undefined,
  palette: WordThemePalette,
): string | undefined {
  if (!border) return undefined;
  if (!palette.isDark) return border;
  return border.replace(/#([0-9a-f]{6})/gi, (full) => {
    const lum = hexLuminance(full);
    return lum !== null && lum < 0.25 ? palette.border : full;
  });
}

function adaptShading(
  shading: string | undefined,
  palette: WordThemePalette,
): string | undefined {
  if (!shading) return undefined;
  if (!palette.isDark) return shading;
  const lum = hexLuminance(shading);
  if (lum !== null && lum > 0.88) {
    return "rgba(255,255,255,0.06)";
  }
  return shading;
}

function nextTabStop(
  sortedTabs: WordTabStop[],
  curPt: number,
): { posPt: number; align: string; leader: string } {
  for (const tab of sortedTabs) {
    if (tab.pos_pt > curPt + 0.5) {
      return {
        posPt: tab.pos_pt,
        align: (tab.align || "left").toLowerCase(),
        leader: (tab.leader || "").toLowerCase(),
      };
    }
  }
  const step = 36;
  const next = Math.floor(curPt / step + 1) * step;
  return { posPt: next, align: "left", leader: "" };
}

function approxRunsWidthPt(runs: WordRun[], bodySizePt: number): number {
  let w = 0;
  for (const r of runs) {
    if (!r.text) continue;
    const sz = r.font_size_pt && r.font_size_pt > 0 ? r.font_size_pt : bodySizePt;
    w += r.text.length * sz * (r.bold ? 0.54 : 0.49);
  }
  return w;
}

function renderHighlightedText(
  text: string,
  searchQuery: string,
  matchCounter: { current: number },
  activeMatchIndex: number,
  secIdx: number,
): React.ReactNode {
  const q = searchQuery.trim();
  if (!q) return text;
  const lower = text.toLowerCase();
  const qLower = q.toLowerCase();
  if (!lower.includes(qLower)) return text;

  const out: React.ReactNode[] = [];
  let cursor = 0;
  while (cursor < text.length) {
    const idx = lower.indexOf(qLower, cursor);
    if (idx === -1) {
      out.push(text.slice(cursor));
      break;
    }
    if (idx > cursor) {
      out.push(text.slice(cursor, idx));
    }
    const globalIdx = matchCounter.current++;
    const isActive = globalIdx === activeMatchIndex;
    out.push(
      <mark
        key={`m-${secIdx}-${globalIdx}`}
        data-word-match={globalIdx}
        className={
          isActive
            ? "bg-amber-400 text-black rounded-xs px-0.5 ring-2 ring-amber-500"
            : "bg-yellow-200/80 text-black rounded-xs px-0.5"
        }
      >
        {text.slice(idx, idx + q.length)}
      </mark>,
    );
    cursor = idx + q.length;
  }
  return out;
}

function computeLeftIndentStyle(
  pt: number | undefined,
  contentWidthPt: number,
  viewMode: WordViewMode,
): string | undefined {
  if (!pt || Math.abs(pt) < 0.05) return undefined;
  const cw = contentWidthPt > 72 ? contentWidthPt : 468;
  if (pt > 108) {
    const maxPct = viewMode === "paper" ? 78 : 56;
    const pct = Math.min(maxPct, Math.max(0, (pt / cw) * 100));
    return `${pct.toFixed(2)}%`;
  }
  if (viewMode === "flow") {
    const capped = Math.min(48, pt);
    return `${capped.toFixed(2)}pt`;
  }
  return `${pt.toFixed(2)}pt`;
}

export interface WordBlockViewProps {
  blocks: WordBlock[];
  sectionIndex: number;
  contentWidthPt: number;
  bodySizePt: number;
  viewMode: WordViewMode;
  palette: WordThemePalette;
  searchQuery: string;
  activeMatchIndex: number;
  matchStartOffset?: number;
  pageNumberText?: string;
  totalPagesText?: string;
  onJumpAnchor: (anchorId: string) => void;
  onImageClick?: (target: { image_url: string; x?: number; y?: number }) => void;
  onSelectNote?: (kind: "footnote" | "endnote", id: string) => void;
}

const WordRuleBar: React.FC<{
  rule: WordRule;
  contentWidthPt: number;
  palette: WordThemePalette;
}> = ({ rule, contentWidthPt, palette }) => {
  const cw = contentWidthPt > 72 ? contentWidthPt : 468;
  const widthPct =
    rule.width_pt && rule.width_pt > 0
      ? Math.min(100, Math.max(4, (rule.width_pt / cw) * 100))
      : 100;
  const align = (rule.align || "").toLowerCase();
  const ml = align === "center" || align === "right" ? "auto" : "0";
  const mr = align === "center" || align === "left" ? "auto" : "0";
  return (
    <hr
      className="border-0"
      style={{
        width: `${widthPct.toFixed(2)}%`,
        borderTop: `1.5px solid ${palette.isDark ? palette.border : "#4b5563"}`,
        marginLeft: ml,
        marginRight: mr,
        marginTop: rule.below ? "2pt" : "4pt",
        marginBottom: rule.below ? "4pt" : "2pt",
      }}
    />
  );
};

const WordBlockViewInner: React.FC<WordBlockViewProps> = ({
  blocks,
  sectionIndex,
  contentWidthPt,
  bodySizePt,
  viewMode,
  palette,
  searchQuery,
  activeMatchIndex,
  matchStartOffset = 0,
  pageNumberText,
  totalPagesText,
  onJumpAnchor,
  onImageClick,
  onSelectNote,
}) => {
  const matchCounter = { current: matchStartOffset };

  const renderRuns = (
    runs: WordRun[] | undefined,
    inTOC = false,
    curWidthPt = contentWidthPt,
  ) => {
    if (!runs || runs.length === 0) return null;
    return runs.map((run, idx) => renderSingleRun(run, idx, inTOC, curWidthPt));
  };

  const renderSingleRun = (
    run: WordRun,
    idx: number,
    inTOC = false,
    curWidthPt = contentWidthPt,
  ): React.ReactNode => {
    if (run.is_line_break) {
      return <br key={idx} />;
    }
    if (run.is_tab) {
      return (
        <span
          key={idx}
          className={inTOC ? "inline-block w-[0.55em]" : "inline-block w-7"}
        >
          {" "}
        </span>
      );
    }
    if (run.footnote_id) {
      return (
        <sup key={idx} className="ml-0.5 text-[0.75em]">
          <button
            type="button"
            onClick={() => onSelectNote?.("footnote", run.footnote_id!)}
            style={{ color: palette.link }}
            className="hover:underline font-medium cursor-pointer"
          >
            [{run.footnote_id}]
          </button>
        </sup>
      );
    }
    if (run.endnote_id) {
      return (
        <sup key={idx} className="ml-0.5 text-[0.75em]">
          <button
            type="button"
            onClick={() => onSelectNote?.("endnote", run.endnote_id!)}
            style={{ color: palette.link }}
            className="hover:underline font-medium cursor-pointer"
          >
            [{run.endnote_id}]
          </button>
        </sup>
      );
    }
    if (run.textbox && run.textbox.length > 0) {
      return (
        <span
          key={idx}
          className="inline-block align-top my-1.5 px-3 py-2 rounded border"
          style={{ borderColor: palette.border }}
        >
          {renderBlockList(run.textbox, curWidthPt)}
        </span>
      );
    }
    if (run.image_url) {
      const resolvedSrc = getMediaUrl(run.image_url);
      const cw = curWidthPt > 72 ? curWidthPt : 468;
      const imgStyle: React.CSSProperties = {
        maxWidth: "100%",
        height: "auto",
        display: "inline-block",
        verticalAlign: "middle",
        cursor: onImageClick ? "zoom-in" : undefined,
        clipPath: run.image_clip ? `inset(${run.image_clip})` : undefined,
      };
      if (
        run.image_width_pt &&
        run.image_width_pt > 0 &&
        viewMode === "paper"
      ) {
        const pct = Math.min(100, (run.image_width_pt / cw) * 100);
        imgStyle.width = `${pct.toFixed(2)}%`;
      }
      const imgEl = (
        <img
          src={resolvedSrc}
          alt={run.image_alt || ""}
          style={imgStyle}
          loading="lazy"
          onClick={(e) => {
            if (run.hyperlink) return;
            onImageClick?.({
              image_url: resolvedSrc,
              x: e.clientX,
              y: e.clientY,
            });
          }}
        />
      );
      if (run.hyperlink) {
        return (
          <a
            key={idx}
            href={run.hyperlink}
            target={run.hyperlink.startsWith("#") ? undefined : "_blank"}
            rel="noopener noreferrer"
            onClick={(e) => {
              if (run.hyperlink!.startsWith("#")) {
                e.preventDefault();
                onJumpAnchor(run.hyperlink!.slice(1));
              }
            }}
          >
            {imgEl}
          </a>
        );
      }
      return <React.Fragment key={idx}>{imgEl}</React.Fragment>;
    }

    const resolvedText =
      run.field_type === "page" && pageNumberText !== undefined
        ? pageNumberText
        : run.field_type === "numpages" && totalPagesText !== undefined
          ? totalPagesText
          : run.text;

    if (!resolvedText) return null;

    const textDeco: string[] = [];
    if (run.underline) textDeco.push("underline");
    if (run.strike) textDeco.push("line-through");

    const adaptedHighlight = adaptShading(run.highlight, palette);
    const hasLightHighlight = Boolean(
      run.highlight && (hexLuminance(run.highlight) ?? 1) > 0.5,
    );
    const adaptedColor = adaptTextColor(run.color, palette, hasLightHighlight);

    const style: React.CSSProperties = {
      fontWeight: run.bold ? 700 : undefined,
      fontStyle: run.italic ? "italic" : undefined,
      textDecoration: textDeco.length > 0 ? textDeco.join(" ") : undefined,
      textDecorationStyle:
        run.underline && run.underline_style === "double"
          ? "double"
          : run.underline && run.underline_style === "dotted"
            ? "dotted"
            : run.underline && run.underline_style === "dashed"
              ? "dashed"
              : run.underline && run.underline_style === "wavy"
                ? "wavy"
                : undefined,
      textTransform: run.caps ? "uppercase" : undefined,
      fontVariantCaps: run.small_caps ? "small-caps" : undefined,
      color: run.hyperlink && !adaptedColor ? palette.link : adaptedColor,
      backgroundColor: adaptedHighlight,
      fontSize:
        run.font_size_pt && run.font_size_pt > 0
          ? viewMode === "paper"
            ? `${run.font_size_pt.toFixed(2)}pt`
            : `${Math.max(10.5, Math.min(24, run.font_size_pt)).toFixed(1)}pt`
          : undefined,
      fontFamily: run.font_family || undefined,
      direction: run.rtl ? "rtl" : undefined,
    };

    const highlighted = renderHighlightedText(
      resolvedText,
      searchQuery,
      matchCounter,
      activeMatchIndex,
      sectionIndex,
    );

    let inner: React.ReactNode = highlighted;
    if (run.ruby_text) {
      inner = (
        <ruby>
          {highlighted}
          <rt>{run.ruby_text}</rt>
        </ruby>
      );
    }
    if (run.vert_align === "superscript") {
      inner = <sup>{inner}</sup>;
    } else if (run.vert_align === "subscript") {
      inner = <sub>{inner}</sub>;
    }

    if (run.hyperlink) {
      const isHash = run.hyperlink.startsWith("#");
      const linkColor = inTOC
        ? adaptedColor || palette.text
        : style.color || palette.link;
      return (
        <a
          key={idx}
          href={run.hyperlink}
          style={{ ...style, color: linkColor }}
          target={isHash ? undefined : "_blank"}
          rel={isHash ? undefined : "noopener noreferrer"}
          className={inTOC ? "no-underline hover:underline cursor-pointer" : "hover:underline"}
          onClick={(e) => {
            if (isHash) {
              e.preventDefault();
              onJumpAnchor(run.hyperlink!.slice(1));
            }
          }}
        >
          {inner}
        </a>
      );
    }

    return (
      <span key={idx} style={style}>
        {inner}
      </span>
    );
  };

  const renderParagraphBody = (p: WordParagraph): {
    content: React.ReactNode;
    tabLeadPt: number;
  } => {
    const runs = p.runs || [];
    const hasTabs = runs.some((r) => r.is_tab);
    const hasLineBreak = runs.some((r) => r.is_line_break);

    const isTOC = Boolean(p.in_toc || p.class_name === "worddoc-toc");

    // TOC / dotted-leader entry
    if (
      hasTabs &&
      (isTOC ||
        p.tabs?.some(
          (t) =>
            t.leader === "dot" ||
            t.leader === "hyphen" ||
            t.leader === "underscore",
        ))
    ) {
      const lastTabIdx = runs.map((r) => Boolean(r.is_tab)).lastIndexOf(true);
      const leftRuns = runs.slice(0, lastTabIdx);
      const rightRuns = runs.slice(lastTabIdx + 1).filter((r) => !r.is_tab);
      const rightHasContent = rightRuns.some((r) => Boolean(r.text?.trim()));
      const leaderTab = p.tabs?.find((t) => t.leader);
      const leaderStyle =
        leaderTab?.leader === "hyphen"
          ? "dashed"
          : leaderTab?.leader === "underscore"
            ? "solid"
            : "dotted";
      if (rightHasContent || !isTOC) {
        return {
          tabLeadPt: 0,
          content: (
            <span className="flex items-end w-full gap-1.5">
              <span className="min-w-0">{renderRuns(leftRuns, isTOC)}</span>
              {leaderTab?.leader !== "none" && (
                <span
                  className="flex-1 min-w-4 border-b self-end mb-[0.25em] opacity-55"
                  style={{ borderBottomStyle: leaderStyle }}
                  aria-hidden="true"
                />
              )}
              <span className="shrink-0 font-variant-numeric tabular-nums self-end">
                {renderRuns(rightRuns, isTOC)}
              </span>
            </span>
          ),
        };
      }
      return { tabLeadPt: 0, content: renderRuns(runs, isTOC) };
    }

    // Tab-stop column layout (title/author rows, headers, aligned metadata)
    if (
      hasTabs &&
      !hasLineBreak &&
      !p.is_list_item &&
      p.tabs &&
      p.tabs.length > 0 &&
      p.align !== "center"
    ) {
      const sortedTabs = [...p.tabs].sort((a, b) => a.pos_pt - b.pos_pt);
      const cols: { runs: WordRun[]; tabsAfter: number }[] = [];
      let start = 0;
      for (let i = 0; i < runs.length; ) {
        if (!runs[i].is_tab) {
          i++;
          continue;
        }
        let j = i;
        while (j < runs.length && runs[j].is_tab) j++;
        cols.push({ runs: runs.slice(start, i), tabsAfter: j - i });
        start = j;
        i = j;
      }
      cols.push({ runs: runs.slice(start), tabsAfter: 0 });

      if (cols.length >= 2) {
        const baseLeftPt = p.indent_left_pt || 0;
        const firstPt = p.first_line_pt || 0;
        let curPt = Math.max(0, baseLeftPt + firstPt);
        let colStartIdx = 0;
        while (
          colStartIdx < cols.length - 1 &&
          cols[colStartIdx].runs.length === 0
        ) {
          for (let k = 0; k < cols[colStartIdx].tabsAfter; k++) {
            curPt = nextTabStop(sortedTabs, curPt).posPt;
          }
          colStartIdx++;
        }
        const tabLeadPt = curPt > baseLeftPt ? curPt - baseLeftPt : 0;
        const remCols = cols.slice(colStartIdx);

        if (remCols.length === 1) {
          return { tabLeadPt, content: renderRuns(remCols[0].runs) };
        }

        const cw = contentWidthPt > 72 ? contentWidthPt : 468;
        const remWidthPt = Math.max(72, cw - (baseLeftPt + tabLeadPt));
        const bSz = bodySizePt > 0 ? bodySizePt : 11;

        const computedCols = remCols.map((col) => {
          const startPt = curPt;
          curPt += approxRunsWidthPt(col.runs, bSz);
          let targetPt = curPt;
          let tabAlign = "left";
          for (let k = 0; k < col.tabsAfter; k++) {
            const nxt = nextTabStop(sortedTabs, curPt);
            targetPt = nxt.posPt;
            tabAlign = nxt.align;
            curPt = nxt.posPt;
          }
          return { runs: col.runs, startPt, targetPt, tabAlign };
        });

        if (computedCols.length === 2 && computedCols[0].tabAlign === "right") {
          return {
            tabLeadPt,
            content: (
              <span className="flex flex-wrap items-baseline justify-between gap-2 w-full">
                <span>{renderRuns(computedCols[0].runs)}</span>
                <span>{renderRuns(computedCols[1].runs)}</span>
              </span>
            ),
          };
        }

        return {
          tabLeadPt,
          content: (
            <span className="worddoc-tab-row">
              {computedCols.map((co, cIdx) => {
                if (cIdx < computedCols.length - 1) {
                  const spanPt = Math.max(24, co.targetPt - co.startPt);
                  const pct = Math.min(78, Math.max(5, (spanPt / remWidthPt) * 100));
                  return (
                    <span
                      key={cIdx}
                      className="worddoc-tab-cell"
                      style={{
                        flex: viewMode === "paper" ? `0 0 ${pct.toFixed(2)}%` : "0 1 auto",
                        paddingRight: "0.5em",
                      }}
                    >
                      {renderRuns(co.runs)}
                    </span>
                  );
                }
                return (
                  <span
                    key={cIdx}
                    className="worddoc-tab-val"
                    style={{ flex: "1 1 0%", minWidth: "7em" }}
                  >
                    {renderRuns(co.runs)}
                  </span>
                );
              })}
            </span>
          ),
        };
      }
    }

    return { tabLeadPt: 0, content: renderRuns(runs) };
  };

  const renderParagraph = (p: WordParagraph, key: string | number) => {
    const isHeading = p.tag.startsWith("h");
    const alignVal =
      p.align === "center" ||
      p.align === "right" ||
      p.align === "justify" ||
      p.align === "left"
        ? p.align
        : isHeading
          ? "left"
          : undefined;

    const { content, tabLeadPt } = renderParagraphBody(p);
    let leftPt = p.indent_left_pt || 0;
    let firstPt = p.first_line_pt || 0;
    if (
      firstPt < 0 &&
      !p.is_list_item &&
      (isHeading || alignVal === "center" || alignVal === "right" || p.in_toc || p.class_name === "worddoc-toc")
    ) {
      leftPt = Math.max(0, leftPt + firstPt);
      firstPt = 0;
    }
    if (tabLeadPt > 0) {
      leftPt += tabLeadPt;
    }

    const pStyle: React.CSSProperties = {
      textAlign: alignVal,
      direction: p.rtl ? "rtl" : undefined,
      marginLeft: computeLeftIndentStyle(leftPt, contentWidthPt, viewMode),
      marginRight:
        p.indent_right_pt && p.indent_right_pt > 0.05
          ? computeLeftIndentStyle(p.indent_right_pt, contentWidthPt, viewMode)
          : undefined,
      textIndent:
        !p.is_list_item && Math.abs(firstPt) > 0.05
          ? `${firstPt.toFixed(2)}pt`
          : undefined,
      marginTop:
        p.space_before_pt && p.space_before_pt > 0
          ? `${p.space_before_pt.toFixed(1)}pt`
          : isHeading
            ? "10pt"
            : "0pt",
      marginBottom:
        p.space_after_pt !== undefined
          ? `${p.space_after_pt.toFixed(1)}pt`
          : isHeading
            ? "4pt"
            : "0pt",
      lineHeight: p.line_height || "1.45",
      backgroundColor: adaptShading(p.shading, palette),
      borderTop: adaptBorderCss(p.border_top, palette),
      borderRight: adaptBorderCss(p.border_right, palette),
      borderBottom: adaptBorderCss(p.border_bottom, palette),
      borderLeft: adaptBorderCss(p.border_left, palette),
      padding:
        p.border_top || p.border_bottom || p.border_left || p.border_right || p.shading
          ? "4pt 6pt"
          : undefined,
    };

    const Tag = p.tag as keyof React.JSX.IntrinsicElements;
    const isEmpty =
      (!p.runs || p.runs.length === 0) &&
      (!p.pre_rules || p.pre_rules.length === 0) &&
      (!p.post_rules || p.post_rules.length === 0);

    const anchorIds = [p.id, ...(p.bookmarks || [])].filter(
      (v, i, arr): v is string => Boolean(v) && arr.indexOf(v) === i,
    );

    return (
      <div
        key={key}
        className="worddoc-p-wrap relative"
        data-word-id={anchorIds[0]}
      >
        {anchorIds.slice(1).map((bmId) => (
          <span key={bmId} data-word-id={bmId} aria-hidden="true" />
        ))}
        {p.pre_rules?.map((r, rIdx) => (
          <WordRuleBar
            key={`pre-${rIdx}`}
            rule={r}
            contentWidthPt={contentWidthPt}
            palette={palette}
          />
        ))}
        <Tag
          id={p.id}
          style={pStyle}
          className={`${
            isHeading
              ? "font-bold tracking-tight"
              : p.tag === "blockquote"
                ? "pl-3 border-l-2 opacity-90"
                : ""
          } ${p.is_title ? "text-[1.45em]" : p.tag === "h1" ? "text-[1.3em]" : p.tag === "h2" ? "text-[1.15em]" : p.tag === "h3" ? "text-[1.06em]" : ""} wrap-break-word`}
        >
          {p.is_list_item && p.list_marker && (
            <span className="inline-block mr-1.5 select-none">
              {p.list_marker}
            </span>
          )}
          {isEmpty ? <span className="inline-block">&nbsp;</span> : content}
        </Tag>
        {p.post_rules?.map((r, rIdx) => (
          <WordRuleBar
            key={`post-${rIdx}`}
            rule={r}
            contentWidthPt={contentWidthPt}
            palette={palette}
          />
        ))}
      </div>
    );
  };

  const renderTable = (tbl: WordTable, key: string | number) => {
    const tableWidth =
      tbl.width_pct && tbl.width_pct > 0
        ? `${Math.min(100, tbl.width_pct).toFixed(1)}%`
        : tbl.width_pt && tbl.width_pt > 0 && viewMode === "paper"
          ? `${Math.min(100, (tbl.width_pt / (contentWidthPt || 468)) * 100).toFixed(1)}%`
          : "100%";

    const totalColPt =
      tbl.col_widths_pt && tbl.col_widths_pt.length > 0
        ? tbl.col_widths_pt.reduce((s, w) => s + w, 0)
        : 0;

    return (
      <div
        key={key}
        className={`my-2.5 ${viewMode === "flow" ? "overflow-x-auto" : ""}`}
      >
        <table
          className="border-collapse text-[0.94em]"
          style={{
            width: tableWidth,
            marginLeft:
              tbl.align === "center" || tbl.align === "right"
                ? "auto"
                : tbl.indent_pt && tbl.indent_pt > 0 && viewMode === "paper"
                  ? computeLeftIndentStyle(tbl.indent_pt, contentWidthPt, viewMode)
                  : undefined,
            marginRight:
              tbl.align === "center" || tbl.align === "left"
                ? "auto"
                : undefined,
            borderTop: adaptBorderCss(tbl.border_top, palette),
            borderRight: adaptBorderCss(tbl.border_right, palette),
            borderBottom: adaptBorderCss(tbl.border_bottom, palette),
            borderLeft: adaptBorderCss(tbl.border_left, palette),
          }}
        >
          {totalColPt > 0 && (
            <colgroup>
              {tbl.col_widths_pt!.map((cw, cIdx) => (
                <col
                  key={cIdx}
                  style={{ width: `${((cw / totalColPt) * 100).toFixed(2)}%` }}
                />
              ))}
            </colgroup>
          )}
          <tbody>
            {tbl.rows.map((row, rIdx) => (
              <tr
                key={rIdx}
                style={{
                  minHeight: row.height_pt ? `${row.height_pt}pt` : undefined,
                }}
              >
                {row.cells.map((cell, cIdx) => {
                  const CellTag = row.is_header || cell.is_header ? "th" : "td";
                  return (
                    <CellTag
                      key={cIdx}
                      colSpan={cell.col_span && cell.col_span > 1 ? cell.col_span : undefined}
                      rowSpan={cell.row_span && cell.row_span > 1 ? cell.row_span : undefined}
                      className="px-2 py-1 align-top"
                      style={{
                        textAlign:
                          cell.align === "center" ||
                          cell.align === "right" ||
                          cell.align === "left"
                            ? cell.align
                            : undefined,
                        verticalAlign:
                          cell.valign === "middle"
                            ? "middle"
                            : cell.valign === "bottom"
                              ? "bottom"
                              : "top",
                        backgroundColor: adaptShading(cell.shading, palette),
                        borderTop: adaptBorderCss(cell.border_top, palette),
                        borderRight: adaptBorderCss(cell.border_right, palette),
                        borderBottom: adaptBorderCss(cell.border_bottom, palette),
                        borderLeft: adaptBorderCss(cell.border_left, palette),
                      }}
                    >
                      {renderBlockList(
                        cell.blocks,
                        cell.width_pt && cell.width_pt > 36
                          ? cell.width_pt
                          : contentWidthPt,
                      )}
                    </CellTag>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  };

  function renderBlockList(
    subBlocks: WordBlock[],
    subContentWidthPt: number,
  ): React.ReactNode {
    return subBlocks.map((blk, bIdx) => {
      if (blk.kind === "paragraph" && blk.paragraph) {
        return renderParagraph(blk.paragraph, `p-${bIdx}`);
      }
      if (blk.kind === "table" && blk.table) {
        return renderTable(blk.table, `t-${bIdx}`);
      }
      if (blk.kind === "textbox" && blk.textbox) {
        return (
          <aside
            key={`tb-${bIdx}`}
            className="my-2 px-3 py-2 rounded border"
            style={{ borderColor: palette.border }}
          >
            {renderBlockList(blk.textbox, subContentWidthPt)}
          </aside>
        );
      }
      if (blk.kind === "rule" && blk.rule) {
        return (
          <WordRuleBar
            key={`r-${bIdx}`}
            rule={blk.rule}
            contentWidthPt={subContentWidthPt}
            palette={palette}
          />
        );
      }
      return null;
    });
  }

  return <>{renderBlockList(blocks, contentWidthPt)}</>;
};

export const WordBlockView = React.memo(WordBlockViewInner);
