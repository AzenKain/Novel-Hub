import type React from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "react-toastify";

import { getSideTapRatio, READER_PAGE_GAP } from "@/constants";
import type {
  ActiveImageTarget,
  AudioBookmark,
  ImageBookmark,
  UseReaderBookmarksArgs,
} from "@/types";

/**
 * Manages image bookmarks (localStorage-backed) and audio bookmark references/seeking
 * across reflowable chapters, comics, decks, grids, and audiobooks.
 */
export function useReaderBookmarks({
  bookId,
  htmlContent,
  currentChapter,
  chapters,
  loadChapter,
  isComicFormat,
  isVisualContent,
  isPresentation,
  isSpreadsheet,
  isWord,
  comicPage,
  setComicPage,
  contentRef,
  columnsRef,
  onCloseSidebarAndRestoreFocus,
}: UseReaderBookmarksArgs) {
  const { t } = useTranslation();

  const [audioBookmarks, setAudioBookmarks] = useState<AudioBookmark[]>([]);
  const [audioSeekTime, setAudioSeekTime] = useState<number | null>(null);
  const audioDeleteBookmarkRef = useRef<((id: string) => void) | null>(null);
  const audioSeekTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const imageScrollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (audioSeekTimerRef.current) clearTimeout(audioSeekTimerRef.current);
      if (imageScrollTimerRef.current) clearTimeout(imageScrollTimerRef.current);
    };
  }, []);

  const [imageBookmarks, setImageBookmarks] = useState<ImageBookmark[]>(() => {
    try {
      const raw = localStorage.getItem(`img-bm-${bookId}`);
      return raw ? JSON.parse(raw) : [];
    } catch {
      return [];
    }
  });
  const [activeImageTarget, setActiveImageTarget] =
    useState<ActiveImageTarget | null>(null);

  const saveImageBookmarks = useCallback(
    (list: ImageBookmark[]) => {
      setImageBookmarks(list);
      try {
        localStorage.setItem(`img-bm-${bookId}`, JSON.stringify(list));
      } catch {}
    },
    [bookId],
  );

  const handleSaveImageBookmark = useCallback(
    (bm: Omit<ImageBookmark, "id" | "created_at">) => {
      const newBm: ImageBookmark = {
        ...bm,
        id: Date.now().toString(),
        created_at: new Date().toISOString(),
      };
      const updated = [newBm, ...imageBookmarks];
      saveImageBookmarks(updated);
      toast.success(t("reader.image_bookmarked", "Image bookmarked!"));
    },
    [imageBookmarks, saveImageBookmarks, t],
  );

  const handleDeleteImageBookmark = useCallback(
    (id: string) => {
      const updated = imageBookmarks.filter((b) => b.id !== id);
      saveImageBookmarks(updated);
    },
    [imageBookmarks, saveImageBookmarks],
  );

  const handleSelectImageBookmark = useCallback(
    (bm: ImageBookmark) => {
      if (bm.chapter_id && bm.chapter_id !== currentChapter?.id) {
        const ch = chapters.find((c) => c.id === bm.chapter_id);
        if (ch) {
          void loadChapter(ch);
        }
      }
      if (isVisualContent && bm.page_index !== undefined) {
        setComicPage(bm.page_index);
      } else {
        if (imageScrollTimerRef.current) {
          clearTimeout(imageScrollTimerRef.current);
        }
        imageScrollTimerRef.current = setTimeout(() => {
          const container = columnsRef.current || contentRef.current;
          if (!container) return;
          const imgs = Array.from(container.querySelectorAll("img"));
          const matched = imgs.find(
            (img) =>
              img.src === bm.image_url ||
              img.getAttribute("src") === bm.image_url,
          );
          if (!matched) return;
          const isPaged =
            container.classList?.contains("reader-mode-single") ||
            container.classList?.contains("reader-mode-double");
          const pagedContainer = (container.querySelector("body") ||
            container) as HTMLElement;
          if (isPaged && pagedContainer.clientWidth > 0) {
            const rangeRect = matched.getBoundingClientRect();
            const containerRect = pagedContainer.getBoundingClientRect();
            const scrollStep = pagedContainer.clientWidth + READER_PAGE_GAP;
            const currentScrollLeft = pagedContainer.scrollLeft;
            const relativeLeft =
              rangeRect.left - containerRect.left + currentScrollLeft;
            const pageIdx = Math.max(0, Math.floor(relativeLeft / scrollStep));
            pagedContainer.scrollTo({
              left: pageIdx * scrollStep,
              behavior: "smooth",
            });
          } else {
            matched.scrollIntoView({ block: "center", behavior: "smooth" });
          }
        }, 250);
      }
      onCloseSidebarAndRestoreFocus();
    },
    [
      currentChapter?.id,
      chapters,
      loadChapter,
      isVisualContent,
      setComicPage,
      columnsRef,
      contentRef,
      onCloseSidebarAndRestoreFocus,
    ],
  );

  const handleContentClickCapture = useCallback(
    (e: React.MouseEvent) => {
      if (isComicFormat || isPresentation || isSpreadsheet || isWord) return;

      const target = e.target as HTMLElement;
      if (target && target.tagName.toLowerCase() === "img") {
        const img = target as HTMLImageElement;
        const src = img.currentSrc || img.src;
        if (src) {
          const screenWidth =
            typeof window !== "undefined" ? window.innerWidth : 1024;
          const sideRatio = getSideTapRatio(screenWidth);
          if (sideRatio > 0) {
            const clickRatio = e.clientX / screenWidth;
            if (clickRatio < sideRatio || clickRatio > 1 - sideRatio) {
              return;
            }
          }
          setActiveImageTarget({
            image_url: src,
            chapter_id: currentChapter?.id,
            chapter_title: currentChapter?.title,
            x: e.clientX,
            y: e.clientY,
          });
          return;
        }
      }
      if (activeImageTarget) {
        setActiveImageTarget(null);
      }
    },
    [
      isComicFormat,
      isPresentation,
      isSpreadsheet,
      isWord,
      currentChapter?.id,
      currentChapter?.title,
      activeImageTarget,
    ],
  );

  const comicImageTarget = useMemo(() => {
    if (!isComicFormat || !htmlContent) return null;
    const div = document.createElement("div");
    div.innerHTML = htmlContent;
    const imgs = Array.from(div.querySelectorAll("img"));
    const urls = imgs
      .map((img) => img.getAttribute("src") || "")
      .filter(Boolean);
    const url = urls[comicPage] || urls[0];
    if (!url) return null;
    return {
      image_url: url,
      chapter_id: currentChapter?.id,
      chapter_title: currentChapter?.title,
      page_index: comicPage,
    };
  }, [isComicFormat, htmlContent, comicPage, currentChapter]);

  const effectiveActiveImageTarget = activeImageTarget || comicImageTarget;

  useEffect(() => {
    setActiveImageTarget(null);
  }, [comicPage]);

  const handleSelectAudioBookmark = useCallback((time: number) => {
    setAudioSeekTime(time);
    if (audioSeekTimerRef.current) {
      clearTimeout(audioSeekTimerRef.current);
    }
    audioSeekTimerRef.current = setTimeout(() => setAudioSeekTime(null), 100);
  }, []);

  const handleDeleteAudioBookmark = useCallback((id: string) => {
    audioDeleteBookmarkRef.current?.(id);
  }, []);

  return {
    audioBookmarks,
    setAudioBookmarks,
    audioSeekTime,
    audioDeleteBookmarkRef,
    handleSelectAudioBookmark,
    handleDeleteAudioBookmark,
    imageBookmarks,
    effectiveActiveImageTarget,
    setActiveImageTarget,
    handleSaveImageBookmark,
    handleDeleteImageBookmark,
    handleSelectImageBookmark,
    handleContentClickCapture,
  };
}
