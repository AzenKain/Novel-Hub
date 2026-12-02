// @vitest-environment jsdom
import React, { act } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createInstance, type TFunction } from "i18next";
import { createRoot, type Root } from "react-dom/client";
import { I18nextProvider, initReactI18next } from "react-i18next";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ReaderSettingsPanel } from "./ReaderSettingsPanel";
import { ReaderTopBar } from "./ReaderTopBar";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const identityT = ((
  key: string,
  fallback?: string | Record<string, unknown>,
) => (typeof fallback === "string" ? fallback : key)) as unknown as TFunction;

function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        enabled: false,
        retry: false,
      },
    },
  });
}

function makeTestI18n() {
  const instance = createInstance();
  void instance.use(initReactI18next).init({
    lng: "en",
    resources: { en: { translation: {} } },
    initAsync: false,
    react: { useSuspense: false },
  });
  return instance;
}

function basePanelProps(
  overrides: Partial<React.ComponentProps<typeof ReaderSettingsPanel>> = {},
): React.ComponentProps<typeof ReaderSettingsPanel> {
  return {
    t: identityT,
    theme: "dark",
    fontFamily: "'Lora', serif",
    fontSize: 18,
    lineHeight: 1.8,
    maxWidth: 920,
    textAlign: "original",
    effectiveReadingMode: "single",
    canUseDoubleMode: true,
    isVisualContent: false,
    isCustomStage: false,
    readingDirection: "ltr",
    pageFit: "height",
    pageAnimation: "eink",
    setTheme: vi.fn(),
    setFontFamily: vi.fn(),
    setFontSize: vi.fn(),
    setLineHeight: vi.fn(),
    setMaxWidth: vi.fn(),
    setTextAlign: vi.fn(),
    setReadingMode: vi.fn(),
    setReadingDirection: vi.fn(),
    setPageFit: vi.fn(),
    setPageAnimation: vi.fn(),
    resetSettings: vi.fn(),
    ...overrides,
  };
}

describe("ReaderSettingsPanel & ReaderTopBar format capability filtering", () => {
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

  it("hides typography, alignment, width, and reading-mode controls when isCustomStage is true (PDF/PPTX/XLSX)", () => {
    const queryClient = makeQueryClient();
    const setTheme = vi.fn();
    const resetSettings = vi.fn();

    act(() => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <ReaderSettingsPanel
            {...basePanelProps({
              isCustomStage: true,
              effectiveReadingMode: "single",
              setTheme,
              resetSettings,
            })}
          />
        </QueryClientProvider>,
      );
    });

    const text = host.textContent || "";
    expect(text).toContain("Reader Settings");
    expect(text).toContain("Theme & Appearance");
    expect(text).toContain("Reset settings");

    expect(text).not.toContain("Font Family");
    expect(text).not.toContain("Font Size");
    expect(text).not.toContain("Line Height");
    expect(text).not.toContain("Content Width");
    expect(text).not.toContain("Text Alignment");
    expect(text).not.toContain("Reading Mode");
    expect(text).not.toContain("Reading Direction");
    expect(text).not.toContain("Page Animation");
    expect(host.querySelector("select")).toBeNull();

    const sepiaBtn = Array.from(host.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("Sepia"),
    );
    expect(sepiaBtn).toBeTruthy();
    act(() => {
      sepiaBtn?.click();
    });
    expect(setTheme).toHaveBeenCalledWith("sepia");

    const resetBtn = Array.from(host.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("Reset settings"),
    );
    act(() => {
      resetBtn?.click();
    });
    expect(resetSettings).toHaveBeenCalledTimes(1);
  });

  it("shows custom color pickers in custom document stage when theme is custom", () => {
    const queryClient = makeQueryClient();

    act(() => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <ReaderSettingsPanel
            {...basePanelProps({
              isCustomStage: true,
              theme: "custom",
            })}
          />
        </QueryClientProvider>,
      );
    });

    const text = host.textContent || "";
    expect(text).toContain("Background");
    expect(text).toContain("Text");
    expect(text).toContain("Accent");
    expect(host.querySelectorAll('input[type="color"]').length).toBe(3);
  });

  it("keeps all reflowable typography, alignment, and reading-mode controls for standard text books", () => {
    const queryClient = makeQueryClient();

    act(() => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <ReaderSettingsPanel
            {...basePanelProps({
              isCustomStage: false,
              isVisualContent: false,
              effectiveReadingMode: "single",
            })}
          />
        </QueryClientProvider>,
      );
    });

    const text = host.textContent || "";
    expect(text).toContain("Font Family");
    expect(text).toContain("Font Size");
    expect(text).toContain("Line Height");
    expect(text).toContain("Content Width");
    expect(text).toContain("Text Alignment");
    expect(text).toContain("Reading Mode");
    expect(text).toContain("Reading Direction");
    expect(text).toContain("Page Animation");
    expect(text).not.toContain("Page Fit");
  });

  it("keeps comic layout controls when isVisualContent is true and hides novel-only font controls", () => {
    const queryClient = makeQueryClient();

    act(() => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <ReaderSettingsPanel
            {...basePanelProps({
              isCustomStage: false,
              isVisualContent: true,
              effectiveReadingMode: "double",
            })}
          />
        </QueryClientProvider>,
      );
    });

    const text = host.textContent || "";
    expect(text).toContain("Comic / Manga Settings");
    expect(text).toContain("Content Width");
    expect(text).toContain("Reading Mode");
    expect(text).toContain("Night Mode");
    expect(text).toContain("Reading Direction");
    expect(text).toContain("Page Fit");
    expect(text).toContain("Page Animation");
    expect(text).not.toContain("Font Family");
    expect(text).not.toContain("Font Size");
    expect(text).not.toContain("Line Height");
    expect(text).not.toContain("Text Alignment");
  });

  it("keeps Auto Scroll and TTS controls visible on ReaderTopBar while filtering ReaderSettingsPanel when isCustomStage is true", () => {
    const queryClient = makeQueryClient();
    const testI18n = makeTestI18n();

    const renderBar = (isCustomStage: boolean) => {
      act(() => {
        root.render(
          <QueryClientProvider client={queryClient}>
            <I18nextProvider i18n={testI18n}>
              <ReaderTopBar
                t={identityT}
                title="Deck"
                headerBg="bg-base-100"
                canGoPrev={false}
                canGoNext={false}
                settingsOpen={true}
                theme="dark"
                fontFamily="'Lora', serif"
                fontSize={18}
                lineHeight={1.8}
                maxWidth={920}
                effectiveReadingMode="scroll"
                canUseDoubleMode={true}
                isVisualContent={false}
                isCustomStage={isCustomStage}
                readingDirection="ltr"
                pageFit="height"
                pageAnimation="eink"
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
                ttsSupported={true}
                onTtsPlayPause={vi.fn()}
                onToggleAutoScroll={vi.fn()}
              />
            </I18nextProvider>
          </QueryClientProvider>,
        );
      });
    };

    renderBar(true);
    expect(host.querySelector('button[aria-label="Auto Scroll"]')).not.toBeNull();
    expect(host.querySelector('button[aria-label="Read Aloud"]')).not.toBeNull();
    expect(host.querySelector('button[aria-label="Voice & Speed"]')).not.toBeNull();
    expect(host.querySelector('button[aria-label="Settings"]')).not.toBeNull();
    expect(host.textContent).toContain("Theme & Appearance");
    expect(host.textContent).not.toContain("Font Family");

    renderBar(false);
    expect(host.querySelector('button[aria-label="Auto Scroll"]')).not.toBeNull();
    expect(host.querySelector('button[aria-label="Read Aloud"]')).not.toBeNull();
    expect(host.querySelector('button[aria-label="Voice & Speed"]')).not.toBeNull();
    expect(host.textContent).toContain("Font Family");
  });
});
