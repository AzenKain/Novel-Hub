// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DeckDocument } from "@/types";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mockDeckState = vi.hoisted(() => ({
  data: undefined as DeckDocument | undefined,
  isLoading: false,
  isError: false,
  refetch: vi.fn(),
}));

vi.mock("@/hooks/useDeckQuery", () => ({
  useDeckQuery: () => mockDeckState,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, defaultOrOpts?: string | Record<string, unknown>, opts?: Record<string, unknown>) => {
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

import { DeckReader } from "./DeckReader";

function buildSampleDeck(): DeckDocument {
  return {
    format: "pptx",
    metadata: { title: "Quarterly Deck", author: "Alice" },
    slide_width_pt: 960,
    slide_height_pt: 540,
    slide_count: 3,
    slides: [
      {
        index: 0,
        number: 1,
        title: "Overview Slide",
        background: { kind: "solid", color: "#FFFFFF", opacity: 1 },
        notes: "Speaker memo for slide one.",
        elements: [
          {
            kind: "shape",
            x: 40,
            y: 30,
            width: 500,
            height: 60,
            preset_geom: "rect",
            svg_path: "M 0 0 L 100 0 L 100 100 L 0 100 Z",
            view_box_w: 100,
            view_box_h: 100,
            fill: { kind: "solid", color: "#EEF2FF", opacity: 1 },
            text: {
              wrap: true,
              paragraphs: [
                {
                  runs: [{ text: "Q1 Architecture Overview", bold: true, font_size_pt: 24 }],
                },
              ],
            },
          },
          {
            kind: "picture",
            x: 560,
            y: 40,
            width: 300,
            height: 200,
            asset_url: "/api/v1/reader/book1/asset/ppt/media/hero.png",
            alt_text: "Hero Banner",
          },
          {
            kind: "table",
            x: 40,
            y: 120,
            width: 480,
            height: 160,
            table: {
              col_widths_pt: [240, 240],
              header_row: true,
              rows: [
                {
                  height_pt: 40,
                  cells: [
                    { text: { wrap: true, paragraphs: [{ runs: [{ text: "Metric" }] }] } },
                    { text: { wrap: true, paragraphs: [{ runs: [{ text: "Score" }] }] } },
                  ],
                },
                {
                  height_pt: 40,
                  cells: [
                    { text: { wrap: true, paragraphs: [{ runs: [{ text: "Latency" }] }] } },
                    { text: { wrap: true, paragraphs: [{ runs: [{ text: "12ms" }] }] } },
                  ],
                },
              ],
            },
          },
          {
            kind: "chart",
            x: 40,
            y: 300,
            width: 420,
            height: 200,
            chart: {
              chart_type: "col",
              title: "Growth",
              categories: ["Jan", "Feb"],
              series: [{ name: "Users", color: "#2563EB", values: [10, 25] }],
              show_legend: true,
            },
          },
        ],
      },
      {
        index: 1,
        number: 2,
        title: "Details Slide",
        elements: [
          {
            kind: "shape",
            x: 50,
            y: 50,
            width: 600,
            height: 100,
            text: {
              wrap: true,
              paragraphs: [{ runs: [{ text: "Deep Dive Second Slide" }] }],
            },
          },
        ],
      },
      {
        index: 2,
        number: 3,
        title: "Summary Slide",
        hidden: true,
        elements: [
          {
            kind: "shape",
            x: 50,
            y: 50,
            width: 600,
            height: 100,
            text: {
              wrap: true,
              paragraphs: [{ runs: [{ text: "Final Takeaways" }] }],
            },
          },
        ],
      },
    ],
  };
}

describe("DeckReader", () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
    mockDeckState.data = buildSampleDeck();
    mockDeckState.isLoading = false;
    mockDeckState.isError = false;
    mockDeckState.refetch = vi.fn();
  });

  afterEach(async () => {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    vi.clearAllMocks();
  });

  it("renders loading, error retry, and empty presentation states", async () => {
    mockDeckState.isLoading = true;
    mockDeckState.data = undefined;
    await act(async () => {
      root.render(<DeckReader bookId="b1" title="My Deck" theme="light" />);
    });
    expect(container.textContent).toContain("Loading presentation...");

    mockDeckState.isLoading = false;
    mockDeckState.isError = true;
    await act(async () => {
      root.render(<DeckReader bookId="b1" title="My Deck" theme="light" />);
    });
    expect(container.textContent).toContain("Failed to load presentation.");
    const retryBtn = Array.from(container.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("Retry"),
    );
    expect(retryBtn).toBeTruthy();
    await act(async () => {
      retryBtn!.click();
    });
    expect(mockDeckState.refetch).toHaveBeenCalledTimes(1);

    mockDeckState.isError = false;
    mockDeckState.data = {
      format: "pptx",
      metadata: { title: "Empty", author: "" },
      slide_width_pt: 960,
      slide_height_pt: 540,
      slide_count: 0,
      slides: [],
    };
    await act(async () => {
      root.render(<DeckReader bookId="b1" title="Empty" theme="light" />);
    });
    expect(container.textContent).toContain("No slides found in this presentation.");
  });

  it("renders slide elements, tables, charts, and triggers image click callback", async () => {
    const onImageClick = vi.fn();
    await act(async () => {
      root.render(
        <DeckReader
          bookId="b1"
          title="Quarterly Deck"
          theme="light"
          onImageClick={onImageClick}
        />,
      );
    });

    expect(container.textContent).toContain("Q1 Architecture Overview");
    expect(container.textContent).toContain("Metric");
    expect(container.textContent).toContain("12ms");
    expect(container.textContent).toContain("Growth");

    const heroImg = container.querySelector(
      '.deck-slide-frame img[alt="Hero Banner"]',
    ) as HTMLImageElement | null;
    expect(heroImg).toBeTruthy();
    await act(async () => {
      heroImg!.dispatchEvent(
        new MouseEvent("click", { bubbles: true, clientX: 120, clientY: 80 }),
      );
    });
    expect(onImageClick).toHaveBeenCalledWith({
      image_url: "/api/v1/reader/book1/asset/ppt/media/hero.png",
      x: 120,
      y: 80,
    });
  });

  it("supports button navigation, keyboard navigation, and jumpToSlide synchronization", async () => {
    const onSlideChange = vi.fn();
    const onJumpHandled = vi.fn();

    await act(async () => {
      root.render(
        <DeckReader
          bookId="b1"
          title="Quarterly Deck"
          theme="light"
          onSlideChange={onSlideChange}
          jumpToSlide={null}
          onJumpHandled={onJumpHandled}
        />,
      );
    });
    expect(onSlideChange).toHaveBeenLastCalledWith(1, 3);

    const nextBtn = container.querySelector('button[aria-label="Next slide"]') as HTMLButtonElement;
    await act(async () => {
      nextBtn.click();
    });
    expect(onSlideChange).toHaveBeenLastCalledWith(2, 3);
    expect(container.textContent).toContain("Deep Dive Second Slide");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "End", bubbles: true }));
    });
    expect(onSlideChange).toHaveBeenLastCalledWith(3, 3);
    expect(container.textContent).toContain("Final Takeaways");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Home", bubbles: true }));
    });
    expect(onSlideChange).toHaveBeenLastCalledWith(1, 3);

    await act(async () => {
      root.render(
        <DeckReader
          bookId="b1"
          title="Quarterly Deck"
          theme="light"
          onSlideChange={onSlideChange}
          jumpToSlide={2}
          onJumpHandled={onJumpHandled}
        />,
      );
    });
    expect(onJumpHandled).toHaveBeenCalledTimes(1);
    expect(onSlideChange).toHaveBeenLastCalledWith(2, 3);
  });

  it("switches view modes (Grid -> Single) and toggles speaker notes drawer", async () => {
    await act(async () => {
      root.render(<DeckReader bookId="b1" title="Quarterly Deck" theme="light" />);
    });

    const notesBtn = Array.from(container.querySelectorAll("button")).find((b) =>
      b.getAttribute("title") === "Speaker notes",
    );
    expect(notesBtn).toBeTruthy();
    await act(async () => {
      notesBtn!.click();
    });
    expect(container.textContent).toContain("Speaker memo for slide one.");

    const gridBtn = Array.from(container.querySelectorAll("button")).find((b) =>
      b.getAttribute("title") === "Grid",
    );
    expect(gridBtn).toBeTruthy();
    await act(async () => {
      gridBtn!.click();
    });
    expect(container.textContent).toContain("Details Slide");
    expect(container.textContent).toContain("Summary Slide");

    const cardBtn = Array.from(container.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("Details Slide"),
    );
    expect(cardBtn).toBeTruthy();
    await act(async () => {
      cardBtn!.click();
    });
    expect(container.textContent).toContain("No speaker notes for this slide.");
  });

  it("isolates flip transforms to geometry/image, computes OOXML crop, supports picture-fill & scatter negative charts", async () => {
    mockDeckState.data = {
      format: "pptx",
      metadata: { title: "Parity Regression", author: "QA" },
      slide_width_pt: 960,
      slide_height_pt: 540,
      slide_count: 1,
      slides: [
        {
          index: 0,
          number: 1,
          elements: [
            {
              kind: "shape",
              x: 20,
              y: 20,
              width: 200,
              height: 80,
              flip_h: true,
              svg_path: "M 0 0 L 200 40 L 0 80 Z",
              fill: { kind: "picture", opacity: 1, asset_url: "/api/img/tex.png" },
              text: {
                wrap: true,
                paragraphs: [
                  {
                    runs: [
                      { text: "Readable Unflipped Text" },
                      { text: "UnsafeJSLink", hyperlink: "javascript:alert(1)" },
                      { text: "SafeExtLink", hyperlink: "https://example.com/safe" },
                    ],
                  },
                ],
              },
            },
            {
              kind: "picture",
              x: 240,
              y: 20,
              width: 200,
              height: 100,
              asset_url: "/api/img/photo.png",
              alt_text: "Cropped Photo",
              crop_left: 0.25,
              crop_right: 0.25,
            },
            {
              kind: "chart",
              x: 20,
              y: 140,
              width: 400,
              height: 220,
              chart: {
                chart_type: "scatter",
                title: "Scatter Negatives",
                series: [
                  { name: "Trend", x_values: [1, 2, 3], values: [-5, 0, 10] },
                ],
                show_legend: true,
              },
            },
          ],
        },
      ],
    };

    await act(async () => {
      root.render(<DeckReader bookId="b1" title="Parity Regression" theme="light" />);
    });

    // 1. Flipped shape must NOT mirror the text container; only the SVG is scaleX(-1)
    const stageFrame = container.querySelector(".deck-slide-frame");
    expect(stageFrame).toBeTruthy();
    const textEl = Array.from(stageFrame!.querySelectorAll("span")).find((el) =>
      el.textContent?.includes("Readable Unflipped Text"),
    );
    expect(textEl).toBeTruthy();
    let cur: HTMLElement | null = textEl!.parentElement;
    while (cur && cur !== stageFrame) {
      expect(cur.style.transform).not.toContain("scaleX(-1)");
      cur = cur.parentElement;
    }
    const flippedSvg = Array.from(stageFrame!.querySelectorAll("svg")).find((s) =>
      s.style.transform.includes("scaleX(-1)"),
    );
    expect(flippedSvg).toBeTruthy();

    // 2. Shape picture fill renders SVG <pattern> + <image>
    const patImg = stageFrame!.querySelector('pattern image[href="/api/img/tex.png"]');
    expect(patImg).toBeTruthy();

    // 3. Picture crop uses OOXML scaling/offset (200% width, -50% left), NOT clipPath: inset
    const cropImg = stageFrame!.querySelector('img[alt="Cropped Photo"]') as HTMLImageElement;
    expect(cropImg).toBeTruthy();
    expect(cropImg.style.width).toBe("200%");
    expect(cropImg.style.left).toBe("-50%");
    expect(cropImg.style.clipPath).toBe("");

    // 4. Scatter chart renders circle points
    const circles = stageFrame!.querySelectorAll("svg circle");
    expect(circles.length).toBeGreaterThanOrEqual(3);

    // 5. Hyperlinks are filtered via allowlist: javascript: renders as <span>, https: renders as <a>
    const anchors = Array.from(stageFrame!.querySelectorAll("a"));
    expect(anchors.some((a) => a.textContent?.includes("UnsafeJSLink"))).toBe(false);
    expect(stageFrame!.textContent).toContain("UnsafeJSLink");
    const safeAnchor = anchors.find((a) => a.textContent?.includes("SafeExtLink"));
    expect(safeAnchor?.getAttribute("href")).toBe("https://example.com/safe");
  });

  it("renders nested group children, pie slice point_colors, and virtualizes large slide decks", async () => {
    const slides = Array.from({ length: 30 }, (_, idx) => ({
      index: idx,
      number: idx + 1,
      title: `Slide ${idx + 1}`,
      elements:
        idx === 0
          ? [
              {
                kind: "group" as const,
                x: 20,
                y: 20,
                width: 300,
                height: 120,
                children: [
                  {
                    kind: "shape" as const,
                    x: 10,
                    y: 10,
                    width: 120,
                    height: 80,
                    svg_path: "M 0 0 L 120 0 L 120 80 L 0 80 Z",
                    fill: {
                      kind: "linear" as const,
                      opacity: 1,
                      stops: [
                        { position: 0, color: "#112233", opacity: 1 },
                        { position: 1, color: "#445566", opacity: 1 },
                      ],
                    },
                    text: { wrap: true, paragraphs: [{ runs: [{ text: "Grouped Alpha" }] }] },
                  },
                  {
                    kind: "shape" as const,
                    x: 150,
                    y: 10,
                    width: 120,
                    height: 80,
                    svg_path: "M 0 0 L 120 0 L 120 80 L 0 80 Z",
                    fill: {
                      kind: "linear" as const,
                      opacity: 1,
                      stops: [
                        { position: 0, color: "#778899", opacity: 1 },
                        { position: 1, color: "#aabbcc", opacity: 1 },
                      ],
                    },
                    text: { wrap: true, paragraphs: [{ runs: [{ text: "Grouped Beta" }] }] },
                  },
                ],
              },
              {
                kind: "chart" as const,
                x: 340,
                y: 20,
                width: 320,
                height: 200,
                chart: {
                  chart_type: "pie" as const,
                  title: "Market Share",
                  categories: ["Alpha", "Beta"],
                  series: [
                    {
                      name: "Share",
                      values: [60, 40],
                      color: "#123456",
                      point_colors: ["#aa11bb", "#22ccdd"],
                    },
                  ],
                  show_legend: true,
                },
              },
            ]
          : [
              {
                kind: "shape" as const,
                x: 20,
                y: 20,
                width: 200,
                height: 40,
                text: { wrap: true, paragraphs: [{ runs: [{ text: `Slide Body ${idx + 1}` }] }] },
              },
            ],
    }));

    mockDeckState.data = {
      format: "pptx",
      metadata: { title: "Large Deck", author: "QA" },
      slide_width_pt: 960,
      slide_height_pt: 540,
      slide_count: slides.length,
      slides,
    };

    await act(async () => {
      root.render(<DeckReader bookId="b-large" title="Large Deck" theme="light" />);
    });

    // Nested group renders both children and gives each gradient a unique ID
    expect(container.textContent).toContain("Grouped Alpha");
    expect(container.textContent).toContain("Grouped Beta");
    const gradIds = Array.from(container.querySelectorAll("linearGradient")).map((g) => g.id);
    expect(gradIds.length).toBeGreaterThanOrEqual(2);
    expect(new Set(gradIds).size).toBe(gradIds.length);

    // Pie slice fills honor custom point_colors instead of collapsing onto fallback palette
    const paths = Array.from(container.querySelectorAll("svg path")).map((p) =>
      p.getAttribute("fill")?.toLowerCase(),
    );
    expect(paths).toContain("#aa11bb");
    expect(paths).toContain("#22ccdd");

    // Large deck virtualizes distant filmstrip/grid thumbnails behind lightweight placeholders
    const filmstripPlaceholders = container.querySelectorAll("[data-deck-filmstrip-placeholder]");
    expect(filmstripPlaceholders.length).toBeGreaterThan(0);

    const gridBtn = Array.from(container.querySelectorAll("button")).find(
      (b) => b.getAttribute("title") === "Grid",
    );
    await act(async () => {
      gridBtn!.click();
    });
    expect(container.querySelectorAll("[data-deck-grid-placeholder]").length).toBeGreaterThan(0);
  });

  it("prevents last-line text clipping, avoids 16px strut inflation, clamps sub-1px connector viewBox, and applies evenodd on custGeom", async () => {
    const deck = buildSampleDeck();
    deck.slides = [
      {
        index: 0,
        number: 1,
        title: "Regression Slide",
        elements: [
          {
            kind: "shape",
            name: "BodyBox",
            x: 20,
            y: 20,
            width: 240,
            height: 44,
            preset_geom: "rect",
            svg_path: "M 0 0 L 240 0 L 240 44 L 0 44 Z",
            view_box_w: 240,
            view_box_h: 44,
            text: {
              wrap: true,
              paragraphs: [
                {
                  runs: [{ text: "Last line must remain visible", font_size_pt: 12 }],
                },
              ],
            },
          },
          {
            kind: "connector",
            name: "ThinLine",
            x: 300,
            y: 100,
            width: 85,
            height: 0.00008,
            preset_geom: "line",
            svg_path: "M 0 0 L 85.00 0.00",
            view_box_w: 85,
            view_box_h: 0.00008,
            stroke: { color: "#BFBFBF", width_pt: 1.5, opacity: 1 },
          },
          {
            kind: "shape",
            name: "GearRing",
            x: 420,
            y: 80,
            width: 50,
            height: 50,
            preset_geom: "",
            svg_path: "M 0 0 L 50 0 L 50 50 L 0 50 Z M 15 15 L 35 15 L 35 35 L 15 35 Z",
            view_box_w: 50,
            view_box_h: 50,
            fill: { kind: "solid", color: "#FFFFFF", opacity: 1 },
          },
        ],
      },
    ];
    mockDeckState.data = deck;

    await act(async () => {
      root.render(<DeckReader bookId="b-fix" title="Regression" theme="light" />);
    });

    // 1. Text box uses overflow-visible and paragraph sets exact fontSize 12px + 1.15 line-height
    const textSpan = Array.from(container.querySelectorAll("span")).find(
      (s) => s.textContent === "Last line must remain visible",
    );
    expect(textSpan).toBeTruthy();
    const paraDiv = textSpan!.parentElement as HTMLElement;
    const textContainer = paraDiv.parentElement as HTMLElement;
    expect(textContainer.className).toContain("overflow-visible");
    expect(textContainer.className).not.toContain("overflow-hidden");
    expect(paraDiv.style.fontSize).toBe("12px");
    expect(paraDiv.style.lineHeight).toBe("1.15");

    // 2. Degenerate connector viewBox clamps height >= 1 instead of blowing up stroke by 12,700x
    const svgs = Array.from(container.querySelectorAll(".deck-slide-frame svg"));
    const lineSvg = svgs.find((s) =>
      (s.getAttribute("viewBox") || "").startsWith("0 0 85 "),
    );
    expect(lineSvg).toBeTruthy();
    const vbParts = (lineSvg!.getAttribute("viewBox") || "").split(" ").map(Number);
    expect(vbParts[3]).toBeGreaterThanOrEqual(1);

    // 3. Custom geometry shape with cutouts renders fill-rule="evenodd"
    const gearSvg = svgs.find((s) => s.getAttribute("viewBox") === "0 0 50 50");
    expect(gearSvg).toBeTruthy();
    const gearPath = gearSvg!.querySelector("path");
    expect(gearPath?.getAttribute("fill-rule")).toBe("evenodd");
  });

  it("renders compact doughnut charts with full ring radius and ltDnDiag pattern fills", async () => {
    const deck = buildSampleDeck();
    deck.slides = [
      {
        index: 0,
        number: 1,
        title: "Mini KPI",
        elements: [
          {
            id: "d1",
            name: "Chart 7",
            kind: "chart",
            x: 49.6,
            y: 195.4,
            width: 72.8,
            height: 78.4,
            chart: {
              chart_type: "doughnut",
              hole_size_pct: 84,
              categories: ["colored", "blank"],
              series: [
                {
                  name: "%",
                  color: "#0680C3",
                  point_colors: ["#FBA200", "#A6A6A6"],
                  point_patterns: [
                    { preset: "" },
                    { preset: "ltDnDiag", fg_color: "#A6A6A6", bg_color: "#F2F2F2" },
                  ],
                  values: [80, 20],
                },
              ],
            },
          },
        ],
      },
    ];
    mockDeckState.data = deck;

    await act(async () => {
      root.render(<DeckReader bookId="b-donut" title="Mini Donut" theme="light" />);
    });

    const chartSvg = container.querySelector('.deck-slide-frame svg[viewBox="0 0 72.8 78.4"]');
    expect(chartSvg).toBeTruthy();
    const pat = chartSvg!.querySelector("defs pattern");
    expect(pat).toBeTruthy();
    const patPaths = Array.from(chartSvg!.querySelectorAll("path")).filter(
      (p) => !p.closest("defs"),
    );
    expect(patPaths).toHaveLength(2);
    expect(patPaths[0].getAttribute("fill")).toBe("#FBA200");
    expect(patPaths[1].getAttribute("fill")).toBe(`url(#${pat!.id})`);
    // Thin KPI ring avoids 1px white slice borders eating the hatched arc
    expect(patPaths[0].getAttribute("stroke-width")).toBe("0");
  });

  it("syncs filmstrip scroll and mounts visible thumbnails immediately when opening a distant slide", async () => {
    const base = buildSampleDeck();
    const deck = {
      ...base,
      slide_count: 40,
      slides: Array.from({ length: 40 }, (_, idx) => ({
        index: idx,
        number: idx + 1,
        title: `Slide ${idx + 1}`,
        elements: [
          {
            kind: "shape" as const,
            x: 20,
            y: 20,
            width: 200,
            height: 40,
            text: { wrap: true, paragraphs: [{ runs: [{ text: `Slide Body ${idx + 1}` }] }] },
          },
        ],
      })),
    };
    mockDeckState.data = deck;

    const scrolledItems: string[] = [];
    const origScrollIntoView = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = function () {
      const id = this.getAttribute?.("data-deck-filmstrip-item");
      if (id) scrolledItems.push(id);
    };

    try {
      await act(async () => {
        root.render(
          <DeckReader
            bookId="b-deep"
            title="Deep Deck"
            theme="light"
            initialSlide={35}
          />,
        );
      });

      expect(scrolledItems).toContain("35");
      // With jsdom scrollTop=0, visible top thumbnails (Slide 1) are synced instead of stuck blank white
      const slide1Btn = container.querySelector('[data-deck-filmstrip-item="1"]');
      expect(slide1Btn?.textContent).toContain("Slide Body 1");
      expect(
        slide1Btn?.querySelector('[data-deck-filmstrip-placeholder="1"]'),
      ).toBeNull();
    } finally {
      Element.prototype.scrollIntoView = origScrollIntoView;
    }
  });
});
