import { API_BASE } from "@/config/api";
import {
  useAudiobookChaptersQuery,
  useMediaOverlayQuery,
  useReadAlongLinksQuery,
} from "@/hooks";
import type { AudiobookChapter } from "@/types";
import {
  ArrowLeftRight,
  Headphones,
  Pause,
  Play,
  SkipBack,
  SkipForward,
  X,
} from "lucide-react";
import React, { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";

interface ReaderReadAlongBarProps {
  bookId: string;
  fileId?: string;
  chapterId?: string;
  chapterIndex: number;
  totalChapters: number;
  isAudioMode: boolean;
  audioChapters?: AudiobookChapter[];
  currentAudioTimeSec?: number;
  hasTextCompanion?: boolean;
  hasSmilCapable?: boolean;
  htmlContent?: string;
  contentRef: React.RefObject<HTMLDivElement | null>;
  columnsRef: React.RefObject<HTMLDivElement | null>;
  initialOpen?: boolean;
  onSelectChapterIndex?: (idx: number) => void;
}

const SPEEDS = [0.75, 1, 1.25, 1.5, 1.75, 2];

export const ReaderReadAlongBar: React.FC<ReaderReadAlongBarProps> = ({
  bookId,
  fileId,
  chapterId,
  chapterIndex,
  totalChapters,
  isAudioMode,
  audioChapters = [],
  currentAudioTimeSec = 0,
  hasSmilCapable = true,
  htmlContent,
  contentRef,
  columnsRef,
  initialOpen = false,
  onSelectChapterIndex,
}) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const audioRef = useRef<HTMLAudioElement>(null);

  const linksQuery = useReadAlongLinksQuery(bookId);
  const links = linksQuery.data || [];
  const activeLink = links[0] || null;

  const smilQuery = useMediaOverlayQuery(
    bookId,
    chapterId,
    fileId,
    !isAudioMode && hasSmilCapable && Boolean(chapterId),
  );
  const smil = smilQuery.data;
  const hasSmil = Boolean(smil?.has_smil && smil.segments.length > 0);

  const companionAudioBookId =
    !isAudioMode && activeLink && activeLink.ebook_id === bookId
      ? activeLink.audiobook_id
      : undefined;
  const companionEbookId =
    isAudioMode && activeLink && activeLink.audiobook_id === bookId
      ? activeLink.ebook_id
      : undefined;

  const companionAudioChaptersQuery = useAudiobookChaptersQuery(
    companionAudioBookId || "",
  );
  const companionAudioChapters = companionAudioChaptersQuery.data || [];

  const [barOpen, setBarOpen] = useState(initialOpen || hasSmil);
  const [playing, setPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [rateIdx, setRateIdx] = useState(1);
  const [activeFragId, setActiveFragId] = useState<string | null>(null);

  const audioSrc = useMemo(() => {
    if (hasSmil && smil?.audio_url) {
      // smil.audio_url starts with "/api/v1/reader/..." -> strip "/api/v1" cleanly or prepend API_BASE root
      const baseOrigin = API_BASE.replace(/\/api\/v1\/?$/, "");
      return `${baseOrigin}${smil.audio_url}`;
    }
    if (companionAudioBookId) {
      const fParam = activeLink?.audio_file_id
        ? `?file_id=${encodeURIComponent(activeLink.audio_file_id)}`
        : "";
      return `${API_BASE}/reader/${encodeURIComponent(companionAudioBookId)}/file${fParam}`;
    }
    return "";
  }, [hasSmil, smil?.audio_url, companionAudioBookId, activeLink?.audio_file_id]);

  // Open bar automatically if SMIL segments exist or query requested read_along=1.
  useEffect(() => {
    if (hasSmil || initialOpen) {
      setBarOpen(true);
    }
  }, [hasSmil, initialOpen]);

  // Inject subtle highlight styling rule for active SMIL sentence once.
  useEffect(() => {
    const id = "novelhub-smil-highlight-style";
    if (document.getElementById(id)) return;
    const style = document.createElement("style");
    style.id = id;
    style.textContent = `
      [data-smil-active="true"] {
        background-color: rgba(56, 189, 248, 0.28);
        border-radius: 4px;
        transition: background-color 150ms ease;
      }
    `;
    document.head.appendChild(style);
  }, []);

  // Synchronize active SMIL fragment class & auto-scroll inside reader DOM.
  useEffect(() => {
    const container = columnsRef.current || contentRef.current;
    if (!container) return;

    const prev = container.querySelectorAll('[data-smil-active="true"]');
    prev.forEach((el) => el.removeAttribute("data-smil-active"));

    if (!activeFragId) return;
    const escaped =
      typeof CSS !== "undefined" && typeof CSS.escape === "function"
        ? CSS.escape(activeFragId)
        : activeFragId.replace(/"/g, '\\"');
    const target = container.querySelector(`[id="${escaped}"]`);
    if (target) {
      target.setAttribute("data-smil-active", "true");
      if (typeof target.scrollIntoView === "function") {
        target.scrollIntoView({ behavior: "smooth", block: "center" });
      }
    }
  }, [activeFragId, htmlContent, columnsRef, contentRef]);

  // Allow clicking any SMIL-annotated element to seek audio to that sentence!
  useEffect(() => {
    if (!hasSmil || !smil) return;
    const container = columnsRef.current || contentRef.current;
    if (!container) return;

    const handleClick = (ev: MouseEvent) => {
      let node = ev.target as HTMLElement | null;
      while (node && node !== container) {
        if (node.id) {
          const seg = smil.segments.find((s) => s.fragment_id === node!.id);
          if (seg && audioRef.current) {
            audioRef.current.currentTime = seg.clip_begin_sec;
            setActiveFragId(seg.fragment_id);
            void audioRef.current.play();
            setPlaying(true);
            return;
          }
        }
        node = node.parentElement;
      }
    };

    container.addEventListener("click", handleClick);
    return () => container.removeEventListener("click", handleClick);
  }, [hasSmil, smil, htmlContent, columnsRef, contentRef]);

  // Keep companion audiobook synchronized when switching chapters manually in Read-Along mode.
  const syncAudioToCurrentChapter = () => {
    if (!audioRef.current || companionAudioChapters.length === 0) return;
    const targetCh =
      companionAudioChapters[Math.min(chapterIndex, companionAudioChapters.length - 1)];
    if (targetCh) {
      audioRef.current.currentTime = targetCh.start_sec;
      setCurrentTime(targetCh.start_sec);
    }
  };

  // Switch cleanly from Audio mode to paired eBook mode at the current chapter spot.
  // Positioned top-right below the ReaderTopBar so it never overlaps AudioPlayer's sticky bottom dock.
  if (isAudioMode) {
    if (!companionEbookId) return null;
    return (
      <div className="fixed top-[4.25rem] right-3 sm:right-6 z-40 max-w-[calc(100vw-1.5rem)]">
        <button
          type="button"
          className="btn btn-primary btn-xs sm:btn-sm rounded-full shadow-lg gap-1.5"
          onClick={() => {
            let targetIdx = 0;
            if (audioChapters.length > 0 && currentAudioTimeSec >= 0) {
              const matched = audioChapters.find(
                (ch) =>
                  currentAudioTimeSec >= ch.start_sec &&
                  (ch.end_sec == null || currentAudioTimeSec < ch.end_sec),
              );
              if (matched) targetIdx = Math.max(0, matched.chapter_index);
            }
            navigate(
              `/reader/${encodeURIComponent(companionEbookId)}?chapter_index=${targetIdx}&read_along=1`,
            );
          }}
        >
          <ArrowLeftRight className="w-3.5 h-3.5 sm:w-4 sm:h-4 shrink-0" />
          <span className="truncate">
            {t("read_along.switch_to_ebook", "Switch to eBook Reader")}
          </span>
        </button>
      </div>
    );
  }

  if (!hasSmil && !companionAudioBookId) return null;

  if (!barOpen) {
    return (
      <div className="fixed bottom-[max(1rem,env(safe-area-inset-bottom))] right-3 sm:right-4 z-40 max-w-[calc(100vw-1.5rem)]">
        <button
          type="button"
          className="btn btn-primary btn-sm rounded-full shadow-lg gap-2"
          onClick={() => setBarOpen(true)}
        >
          <Headphones className="w-4 h-4 shrink-0" />
          <span className="truncate">
            {hasSmil
              ? t("read_along.open_smil", "Read-Along Audio")
              : t("read_along.open_companion", "Companion Audio")}
          </span>
        </button>
      </div>
    );
  }

  const togglePlay = () => {
    const el = audioRef.current;
    if (!el) return;
    if (el.paused) {
      void el.play();
      setPlaying(true);
    } else {
      el.pause();
      setPlaying(false);
    }
  };

  const handleTimeUpdate = () => {
    const el = audioRef.current;
    if (!el) return;
    const tSec = el.currentTime;
    setCurrentTime(tSec);

    if (hasSmil && smil) {
      const seg = smil.segments.find(
        (s) =>
          tSec >= s.clip_begin_sec &&
          (s.clip_end_sec <= 0 || tSec <= s.clip_end_sec),
      );
      if (seg && seg.fragment_id !== activeFragId) {
        setActiveFragId(seg.fragment_id);
      }
    }
  };

  const switchToAudioPlayer = () => {
    if (!companionAudioBookId) return;
    const seekSec =
      audioRef.current?.currentTime ??
      companionAudioChapters[chapterIndex]?.start_sec ??
      0;
    navigate(
      `/reader/${encodeURIComponent(companionAudioBookId)}?t=${Math.floor(seekSec)}`,
    );
  };

  return (
    <div className="fixed bottom-[max(0.75rem,env(safe-area-inset-bottom))] left-1/2 -translate-x-1/2 z-40 w-[94vw] max-w-2xl rounded-2xl border border-base-300 bg-base-100/95 backdrop-blur-md shadow-2xl px-3 py-2 sm:px-4 sm:py-2.5 flex flex-wrap sm:flex-nowrap items-center justify-between gap-2 sm:gap-3">
      {audioSrc && (
        <audio
          ref={audioRef}
          src={audioSrc}
          onTimeUpdate={handleTimeUpdate}
          onLoadedMetadata={() => {
            if (audioRef.current) {
              setDuration(audioRef.current.duration || 0);
              audioRef.current.playbackRate = SPEEDS[rateIdx];
              if (!hasSmil) syncAudioToCurrentChapter();
            }
          }}
          onEnded={() => setPlaying(false)}
          preload="metadata"
        />
      )}

      <div className="flex items-center gap-1 sm:gap-1.5 order-2 sm:order-1">
        <button
          type="button"
          className="btn btn-circle btn-xs btn-ghost"
          onClick={() => {
            if (audioRef.current) {
              audioRef.current.currentTime = Math.max(
                0,
                audioRef.current.currentTime - 15,
              );
            }
          }}
          title="-15s"
        >
          <SkipBack className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          className="btn btn-circle btn-sm btn-primary"
          onClick={togglePlay}
          aria-label={playing ? t("audio.pause", "Pause") : t("audio.play", "Play")}
        >
          {playing ? (
            <Pause className="w-4 h-4" />
          ) : (
            <Play className="w-4 h-4" />
          )}
        </button>

        <button
          type="button"
          className="btn btn-circle btn-xs btn-ghost"
          onClick={() => {
            if (audioRef.current) {
              audioRef.current.currentTime = Math.min(
                duration || audioRef.current.currentTime + 15,
                audioRef.current.currentTime + 15,
              );
            }
          }}
          title="+15s"
        >
          <SkipForward className="w-3.5 h-3.5" />
        </button>
      </div>

      <div className="w-full sm:w-auto sm:flex-1 min-w-0 order-1 sm:order-2">
        <div className="flex items-center justify-between gap-2 text-[11px] font-medium mb-0.5">
          <span className="truncate">
            {hasSmil
              ? t("read_along.smil_badge", "EPUB3 Synchronized Read-Along")
              : activeLink?.audiobook_title ||
                t("read_along.paired_audiobook", "Paired Audiobook")}
          </span>
          <span className="font-mono text-[10px] opacity-60 shrink-0">
            {Math.floor(currentTime / 60)}:
            {String(Math.floor(currentTime % 60)).padStart(2, "0")}
            {duration > 0
              ? ` / ${Math.floor(duration / 60)}:${String(Math.floor(duration % 60)).padStart(2, "0")}`
              : ""}
          </span>
        </div>
        <input
          type="range"
          min={0}
          max={Math.max(duration, 1)}
          step={0.5}
          value={currentTime}
          onChange={(e) => {
            const val = Number(e.target.value);
            if (audioRef.current) audioRef.current.currentTime = val;
            setCurrentTime(val);
          }}
          className="range range-xs range-primary w-full"
        />
      </div>

      <div className="flex items-center gap-1 shrink-0 order-3">
        <button
          type="button"
          className="btn btn-ghost btn-xs font-mono"
          onClick={() => {
            const next = (rateIdx + 1) % SPEEDS.length;
            setRateIdx(next);
            if (audioRef.current) audioRef.current.playbackRate = SPEEDS[next];
          }}
        >
          {SPEEDS[rateIdx]}x
        </button>

        {!hasSmil && companionAudioChapters.length > 0 && onSelectChapterIndex && (
          <button
            type="button"
            className="btn btn-ghost btn-xs"
            onClick={() => {
              const idx = companionAudioChapters.findIndex(
                (ch) =>
                  currentTime >= ch.start_sec &&
                  (ch.end_sec == null || currentTime < ch.end_sec),
              );
              if (idx >= 0 && idx < totalChapters) {
                onSelectChapterIndex(idx);
              }
            }}
            title={t(
              "read_along.sync_chapter",
              "Jump eBook to current audio chapter",
            )}
          >
            <ArrowLeftRight className="w-3.5 h-3.5" />
          </button>
        )}

        {companionAudioBookId && (
          <button
            type="button"
            className="btn btn-outline btn-xs rounded-lg gap-1"
            onClick={switchToAudioPlayer}
            title={t("read_along.switch_to_audio", "Open in Audio Player")}
          >
            <Headphones className="w-3 h-3" />
            <span className="hidden sm:inline">
              {t("read_along.switch_to_audio_short", "Audio")}
            </span>
          </button>
        )}

        <button
          type="button"
          className="btn btn-ghost btn-xs btn-circle"
          onClick={() => setBarOpen(false)}
          aria-label={t("common.close", "Close")}
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>
    </div>
  );
};
