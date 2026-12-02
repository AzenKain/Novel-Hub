// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const mocks = vi.hoisted(() => {
  const speak = vi.fn();
  const pause = vi.fn();
  const resume = vi.fn();
  const stop = vi.fn();
  const setSelectedVoice = vi.fn();
  const setRate = vi.fn();
  const clearHighlight = vi.fn();
  const highlightTextRangeFromNode = vi.fn();
  const highlightTtsTextMapRange = vi.fn();
  const buildDomTtsTextMap = vi.fn(() => ({ text: "", segments: [] as unknown[] }));
  const extractTextFromHtml = vi.fn(() => "extracted fallback text");
  const getVisibleTtsStartPoint = vi.fn(() => ({
    text: "visible paragraph text",
    startPoint: { nodeIndex: 0, offset: 0 },
  }));

  const state = {
    isSupported: true,
    isPlaying: false,
    isPaused: false,
    voices: [
      { name: "Voice A", lang: "en-US", default: true },
      { name: "Voice B", lang: "vi-VN", default: false },
    ] as unknown as SpeechSynthesisVoice[],
    selectedVoice: null as SpeechSynthesisVoice | null,
    rate: 1.0,
    lastOptions: null as {
      onEnd?: () => void;
      onError?: (e: unknown) => void;
      onBoundary?: (e: unknown) => void;
    } | null,
  };

  return {
    speak,
    pause,
    resume,
    stop,
    setSelectedVoice,
    setRate,
    clearHighlight,
    highlightTextRangeFromNode,
    highlightTtsTextMapRange,
    buildDomTtsTextMap,
    extractTextFromHtml,
    getVisibleTtsStartPoint,
    state,
  };
});

vi.mock("./useTTS", () => ({
  useTTS: (opts: typeof mocks.state.lastOptions) => {
    mocks.state.lastOptions = opts;
    return {
      isSupported: mocks.state.isSupported,
      hasVoices: mocks.state.voices.length > 0,
      voices: mocks.state.voices,
      selectedVoice: mocks.state.selectedVoice,
      setSelectedVoice: mocks.setSelectedVoice,
      isPlaying: mocks.state.isPlaying,
      isPaused: mocks.state.isPaused,
      rate: mocks.state.rate,
      setRate: mocks.setRate,
      pitch: 1,
      setPitch: vi.fn(),
      volume: 1,
      setVolume: vi.fn(),
      speak: mocks.speak,
      pause: mocks.pause,
      resume: mocks.resume,
      stop: mocks.stop,
    };
  },
}));

vi.mock("@/lib/readerHighlight", () => ({
  clearHighlight: mocks.clearHighlight,
  highlightTextRangeFromNode: mocks.highlightTextRangeFromNode,
  highlightTtsTextMapRange: mocks.highlightTtsTextMapRange,
  buildDomTtsTextMap: mocks.buildDomTtsTextMap,
  extractTextFromHtml: mocks.extractTextFromHtml,
  getVisibleTtsStartPoint: mocks.getVisibleTtsStartPoint,
}));

import { useReaderTTS } from "./useReaderTTS";

describe("useReaderTTS", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    vi.useFakeTimers();
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
    mocks.state.isPlaying = false;
    mocks.state.isPaused = false;
    mocks.state.selectedVoice = null;
    mocks.state.rate = 1.0;
    vi.clearAllMocks();
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.useRealTimers();
  });

  function mountTTS(
    overrides: Partial<Parameters<typeof useReaderTTS>[0]> = {},
  ) {
    let api: ReturnType<typeof useReaderTTS>;
    const columnsRef = { current: document.createElement("div") };
    const contentRef = { current: document.createElement("div") };
    const setTtsVoiceName = vi.fn();
    const setTtsRate = vi.fn();
    const onAutoAdvanceChapter = vi.fn();

    const baseProps: Parameters<typeof useReaderTTS>[0] = {
      columnsRef,
      contentRef,
      htmlContent: "<p>Hello world</p>",
      ttsVoiceName: "Voice B",
      ttsRate: 1.5,
      setTtsVoiceName,
      setTtsRate,
      canGoNext: true,
      onAutoAdvanceChapter,
      ...overrides,
    };

    const Harness = (props: Parameters<typeof useReaderTTS>[0]) => {
      api = useReaderTTS(props);
      return null;
    };

    act(() => {
      root.render(<Harness {...baseProps} />);
    });

    const rerender = (
      nextOverrides: Partial<Parameters<typeof useReaderTTS>[0]>,
    ) => {
      act(() => {
        root.render(<Harness {...baseProps} {...nextOverrides} />);
      });
    };

    return {
      getApi: () => api,
      rerender,
      setTtsVoiceName,
      setTtsRate,
      onAutoAdvanceChapter,
    };
  }

  it("syncs rate and named voice from store props and forwards user updates", () => {
    const { getApi, setTtsVoiceName, setTtsRate } = mountTTS();

    expect(mocks.setRate).toHaveBeenCalledWith(1.5);
    expect(mocks.setSelectedVoice).toHaveBeenCalledWith(mocks.state.voices[1]);

    act(() => {
      getApi().handleTtsVoiceChange(mocks.state.voices[0]);
      getApi().handleTtsRateChange(1.25);
    });

    expect(setTtsVoiceName).toHaveBeenCalledWith("Voice A");
    expect(setTtsRate).toHaveBeenCalledWith(1.25);
  });

  it("plays visible text, falls back to full html text when columnsRef is null, and pauses/resumes", () => {
    const { getApi, rerender } = mountTTS();

    act(() => {
      getApi().handleTtsPlayPause();
    });
    expect(mocks.getVisibleTtsStartPoint).toHaveBeenCalled();
    expect(mocks.speak).toHaveBeenCalledWith("visible paragraph text");

    mocks.state.isPlaying = true;
    rerender({});
    act(() => {
      getApi().handleTtsPlayPause();
    });
    expect(mocks.pause).toHaveBeenCalledTimes(1);

    mocks.state.isPlaying = false;
    mocks.state.isPaused = true;
    rerender({});
    act(() => {
      getApi().handleTtsPlayPause();
    });
    expect(mocks.resume).toHaveBeenCalledTimes(1);

    mocks.state.isPaused = false;
    mocks.speak.mockClear();
    rerender({ columnsRef: { current: null } });
    act(() => {
      getApi().handleTtsPlayPause();
    });
    expect(mocks.extractTextFromHtml).toHaveBeenCalled();
    expect(mocks.speak).toHaveBeenCalledWith("extracted fallback text");
  });

  it("auto-advances and speaks next chapter on natural end unless manually stopped", () => {
    const { getApi, rerender, onAutoAdvanceChapter } = mountTTS({
      canGoNext: true,
    });

    // Natural utterance completion -> queues auto-advance.
    act(() => {
      mocks.state.lastOptions?.onEnd?.();
    });
    expect(onAutoAdvanceChapter).toHaveBeenCalledTimes(1);

    act(() => {
      getApi().stopForChapterLoad();
    });
    expect(mocks.stop).toHaveBeenCalled();

    mocks.speak.mockClear();
    rerender({ htmlContent: "<p>Chapter 2 text</p>" });

    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(mocks.speak).toHaveBeenCalledWith("visible paragraph text");

    // Manual stop cancels auto-continue on subsequent chapter render.
    act(() => {
      mocks.state.lastOptions?.onEnd?.();
      getApi().handleTtsStop();
    });
    mocks.speak.mockClear();
    rerender({ htmlContent: "<p>Chapter 3 text</p>" });
    act(() => {
      vi.advanceTimersByTime(300);
    });
    expect(mocks.speak).not.toHaveBeenCalled();
  });

  it("plays custom-stage DOM text (PDF/PPTX/XLSX) and highlights word boundaries via ttsTextMap", () => {
    const fakeNode = document.createTextNode("PDF Page One");
    const mapped = {
      text: "PDF Page One",
      segments: [
        {
          node: fakeNode,
          startOffset: 0,
          endOffset: 12,
          speechStart: 0,
          speechEnd: 12,
        },
      ],
    };
    mocks.buildDomTtsTextMap.mockReturnValueOnce(mapped);

    const contentEl = document.createElement("div");
    const { getApi } = mountTTS({
      columnsRef: { current: null },
      contentRef: { current: contentEl },
      htmlContent: '<div class="novelhub-raw-reader"><iframe /></div>',
    });

    act(() => {
      getApi().handleTtsPlayPause();
    });
    expect(mocks.buildDomTtsTextMap).toHaveBeenCalledWith(contentEl, {
      mode: "visible",
    });
    expect(mocks.speak).toHaveBeenCalledWith("PDF Page One");

    act(() => {
      mocks.state.lastOptions?.onBoundary?.({
        name: "word",
        charIndex: 4,
        charLength: 4,
      });
    });
    expect(mocks.highlightTtsTextMapRange).toHaveBeenCalledWith(
      mapped,
      4,
      4,
      contentEl,
    );

    // speakFromRange triggers mapped speech and range boundary highlight
    mocks.buildDomTtsTextMap.mockReturnValueOnce(mapped);
    const range = document.createRange();
    act(() => {
      getApi().speakFromRange(range, "selection", "Fallback");
    });
    expect(mocks.buildDomTtsTextMap).toHaveBeenCalledWith(contentEl, {
      range,
      mode: "selection",
    });
    expect(mocks.speak).toHaveBeenCalledWith("PDF Page One");
  });
});
