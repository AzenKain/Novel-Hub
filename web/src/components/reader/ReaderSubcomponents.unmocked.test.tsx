// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { createInstance, type TFunction } from "i18next";
import { I18nextProvider, initReactI18next } from "react-i18next";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DeckChartSvg } from "./DeckChartSvg";
import { DeckSlideCanvas } from "./DeckSlideCanvas";
import { GridChartsPanel } from "./GridChartsPanel";
import { PdfToolbar } from "./PdfToolbar";
import { ReaderTopBar } from "./ReaderTopBar";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const identityT = ((
  key: string,
  fallback?: string | Record<string, unknown>,
) => (typeof fallback === "string" ? fallback : key)) as unknown as TFunction;

describe("Unmocked Reader Subcomponents", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
  });

  it("renders DeckSlideCanvas groups, shapes, and DeckChartSvg doughnut point colors without any module mocks", () => {
    act(() => {
      root.render(
        <>
          <DeckSlideCanvas
            slide={{
              index: 0,
              number: 1,
              title: "Unmocked Slide",
              elements: [
                {
                  kind: "group",
                  x: 10,
                  y: 10,
                  width: 300,
                  height: 120,
                  children: [
                    {
                      kind: "shape",
                      x: 0,
                      y: 0,
                      width: 140,
                      height: 60,
                      fill: { kind: "solid", color: "#EEF2FF", opacity: 1 },
                      text: {
                        wrap: true,
                        paragraphs: [{ runs: [{ text: "Direct Group Child" }] }],
                      },
                    },
                  ],
                },
              ],
            }}
            slideWidthPt={960}
            slideHeightPt={540}
            scale={1}
            interactive
          />
          <DeckChartSvg
            width={300}
            height={180}
            chart={{
              chart_type: "doughnut",
              title: "Direct Doughnut",
              categories: ["A", "B"],
              series: [
                {
                  name: "Share",
                  values: [65, 35],
                  point_colors: ["#010203", "#040506"],
                },
              ],
              show_legend: true,
            }}
          />
        </>,
      );
    });

    expect(host.textContent).toContain("Direct Group Child");
    expect(host.textContent).toContain("Direct Doughnut");
    const sliceFills = Array.from(host.querySelectorAll("svg path")).map((p) =>
      p.getAttribute("fill")?.toLowerCase(),
    );
    expect(sliceFills).toContain("#010203");
    expect(sliceFills).toContain("#040506");
  });

  it("renders PdfToolbar navigation and GridChartsPanel interactions without mocks", () => {
    const onNextPage = vi.fn();
    const onSelectFitMode = vi.fn();
    const onSelectTable = vi.fn();

    act(() => {
      root.render(
        <>
          <PdfToolbar
            t={identityT}
            currentPage={1}
            totalPages={10}
            scale={1.25}
            fitMode="width"
            viewMode="single"
            theme="dark"
            originalColors={false}
            onPrevPage={vi.fn()}
            onNextPage={onNextPage}
            onJumpToPage={vi.fn()}
            onZoomIn={vi.fn()}
            onZoomOut={vi.fn()}
            onSelectFitMode={onSelectFitMode}
            onToggleViewMode={vi.fn()}
            onRotate={vi.fn()}
            onToggleOriginalColors={vi.fn()}
          />
          <GridChartsPanel
            t={identityT}
            tables={[{ name: "Revenue", ref: "C3:E12" }]}
            charts={[
              {
                title: "Scatter",
                kind: "scatter",
                series: [{ name: "Pts", values: [2, 8], color: "#147A40" }],
              },
            ]}
            images={[]}
            onSelectTable={onSelectTable}
            onClose={vi.fn()}
          />
        </>,
      );
    });

    const nextPageBtn = host.querySelector(
      'button[aria-label="Next page"]',
    ) as HTMLButtonElement;
    act(() => {
      nextPageBtn.click();
    });
    expect(onNextPage).toHaveBeenCalledTimes(1);

    const fitPageBtn = host.querySelector(
      'button[aria-label="Fit page"]',
    ) as HTMLButtonElement;
    act(() => {
      fitPageBtn.click();
    });
    expect(onSelectFitMode).toHaveBeenCalledWith("page");

    const revBtn = Array.from(host.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("Revenue"),
    ) as HTMLButtonElement;
    act(() => {
      revBtn.click();
    });
    expect(onSelectTable).toHaveBeenCalledWith("C3:E12");
  });

  it("aligns edge tooltips inward on ReaderTopBar so edge buttons do not clip", () => {
    const testI18n = createInstance();
    void testI18n.use(initReactI18next).init({
      lng: "en",
      resources: { en: { translation: {} } },
      initAsync: false,
      react: { useSuspense: false },
    });

    act(() => {
      root.render(
        <I18nextProvider i18n={testI18n}>
          <ReaderTopBar
            t={identityT}
            title="Sample Book"
            headerBg="bg-base-100"
            canGoPrev={true}
            canGoNext={true}
            settingsOpen={false}
            theme="light"
            fontFamily="sans"
            fontSize={18}
            lineHeight={1.6}
            maxWidth={720}
            effectiveReadingMode="scroll"
            canUseDoubleMode={false}
            isVisualContent={false}
            readingDirection="ltr"
            pageFit="width"
            pageAnimation="none"
            onPrev={vi.fn()}
            onNext={vi.fn()}
            setSettingsOpen={vi.fn()}
            setTheme={vi.fn()}
            setFontFamily={vi.fn()}
            setFontSize={vi.fn()}
            setLineHeight={vi.fn()}
            setMaxWidth={vi.fn()}
            setReadingMode={vi.fn()}
            setReadingDirection={vi.fn()}
            setPageFit={vi.fn()}
            setPageAnimation={vi.fn()}
            resetSettings={vi.fn()}
          />
        </I18nextProvider>,
      );
    });

    const header = host.querySelector('header[data-reader-toolbar="true"]');
    expect(header).not.toBeNull();

    const tocTooltip = header
      ?.querySelector('label[for="reader-drawer"], label[aria-label="Contents"]')
      ?.closest(".tooltip");
    expect(tocTooltip?.classList.contains("tooltip-start")).toBe(true);
    expect(tocTooltip?.classList.contains("tooltip-bottom")).toBe(true);

    const settingsTooltip = header
      ?.querySelector('button[aria-label="Settings"]')
      ?.closest(".tooltip");
    expect(settingsTooltip?.classList.contains("tooltip-end")).toBe(true);

    const fullscreenTooltip = header
      ?.querySelector('button[aria-label="Fullscreen"]')
      ?.closest(".tooltip");
    expect(fullscreenTooltip?.classList.contains("tooltip-end")).toBe(true);
  });
});
