import { useCallback, useEffect, useRef } from "react";

import {
  clearHighlight,
  extractTextFromHtml,
  getVisibleTtsStartPoint,
  highlightTextRangeFromNode,
  type TtsStartPoint,
} from "@/lib/readerHighlight";
import type { UseReaderTTSArgs } from "@/types";
import { useTTS } from "./useTTS";

/**
 * Orchestrates reader text-to-speech playback, voice/rate store synchronization,
 * word-boundary highlighting, and seamless chapter-to-chapter continuation.
 */
export function useReaderTTS({
  columnsRef,
  contentRef,
  htmlContent,
  ttsVoiceName,
  ttsRate,
  setTtsVoiceName,
  setTtsRate,
  canGoNext,
  onAutoAdvanceChapter,
}: UseReaderTTSArgs) {
  const ttsStartPointRef = useRef<TtsStartPoint | null>(null);
  const ttsAutoContinueNextChapterRef = useRef<boolean>(false);
  const onAutoAdvanceRef = useRef<() => void>(onAutoAdvanceChapter);
  const canGoNextRef = useRef<boolean>(canGoNext);

  onAutoAdvanceRef.current = onAutoAdvanceChapter;
  canGoNextRef.current = canGoNext;

  const {
    isSupported,
    isPlaying,
    isPaused,
    speak,
    pause,
    resume,
    stop,
    voices,
    selectedVoice,
    setSelectedVoice,
    rate,
    setRate,
  } = useTTS({
    onEnd: () => {
      clearHighlight();
      ttsStartPointRef.current = null;
      if (canGoNextRef.current) {
        ttsAutoContinueNextChapterRef.current = true;
        onAutoAdvanceRef.current();
      }
    },
    onError: (e) => {
      if (e?.error && e.error !== "interrupted" && e.error !== "canceled") {
        console.warn("[TTS] Synthesis error:", e.error);
      }
    },
    onBoundary: (e) => {
      if (columnsRef.current && (e.name === "word" || !e.name)) {
        highlightTextRangeFromNode(
          columnsRef.current,
          ttsStartPointRef.current,
          e.charIndex,
          e.charLength || 1,
        );
      }
    },
  });

  const handleTtsStop = useCallback(() => {
    ttsAutoContinueNextChapterRef.current = false;
    stop();
    clearHighlight();
    ttsStartPointRef.current = null;
  }, [stop]);

  const stopForChapterLoad = useCallback(() => {
    if (!ttsAutoContinueNextChapterRef.current) {
      handleTtsStop();
    } else {
      stop();
      clearHighlight();
      ttsStartPointRef.current = null;
    }
  }, [handleTtsStop, stop]);

  const cancelAutoContinue = useCallback(() => {
    ttsAutoContinueNextChapterRef.current = false;
  }, []);

  useEffect(() => {
    if (ttsRate && ttsRate !== rate) {
      setRate(ttsRate);
    }
  }, [ttsRate, rate, setRate]);

  useEffect(() => {
    if (voices.length > 0 && ttsVoiceName) {
      const found = voices.find((v) => v.name === ttsVoiceName);
      if (found && selectedVoice?.name !== found.name) {
        setSelectedVoice(found);
      }
    }
  }, [voices, ttsVoiceName, selectedVoice?.name, setSelectedVoice]);

  const handleTtsVoiceChange = useCallback(
    (voice: SpeechSynthesisVoice | null) => {
      setSelectedVoice(voice);
      setTtsVoiceName(voice?.name || null);
    },
    [setSelectedVoice, setTtsVoiceName],
  );

  const handleTtsRateChange = useCallback(
    (newRate: number) => {
      setRate(newRate);
      setTtsRate(newRate);
    },
    [setRate, setTtsRate],
  );

  const handleTtsPlayPause = useCallback(() => {
    if (isPlaying) {
      pause();
    } else if (isPaused) {
      resume();
    } else if (htmlContent && columnsRef.current) {
      clearHighlight();
      const { text, startPoint } = getVisibleTtsStartPoint(
        columnsRef.current,
        contentRef.current,
      );
      if (text.trim()) {
        ttsStartPointRef.current = startPoint;
        speak(text);
      }
    } else if (htmlContent) {
      ttsStartPointRef.current = null;
      clearHighlight();
      const text = extractTextFromHtml(htmlContent, columnsRef.current);
      if (text.trim()) {
        speak(text);
      }
    }
  }, [
    isPlaying,
    isPaused,
    htmlContent,
    columnsRef,
    contentRef,
    pause,
    resume,
    speak,
  ]);

  useEffect(() => {
    if (!isPlaying && !isPaused) {
      clearHighlight();
    }
  }, [isPlaying, isPaused]);

  useEffect(() => {
    if (!htmlContent || !ttsAutoContinueNextChapterRef.current) return;
    ttsAutoContinueNextChapterRef.current = false;

    const timer = setTimeout(() => {
      const container = columnsRef.current;
      if (container) {
        clearHighlight();
        const { text, startPoint } = getVisibleTtsStartPoint(
          container,
          contentRef.current,
        );
        if (text.trim()) {
          ttsStartPointRef.current = startPoint;
          speak(text);
        }
      }
    }, 250);

    return () => clearTimeout(timer);
  }, [htmlContent, columnsRef, contentRef, speak]);

  return {
    ttsStartPointRef,
    isSupported,
    isPlaying,
    isPaused,
    speak,
    stop,
    voices,
    selectedVoice,
    rate,
    handleTtsPlayPause,
    handleTtsStop,
    stopForChapterLoad,
    cancelAutoContinue,
    handleTtsVoiceChange,
    handleTtsRateChange,
  };
}
