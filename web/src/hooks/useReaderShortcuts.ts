import { useEffect } from "react";

import type { UseReaderShortcutsArgs } from "@/types";

/**
 * Handles reader global keyboard navigation (Escape dismissal, left/right paging arrows)
 * and pointer-down outside sidebar closing behavior.
 */
export function useReaderShortcuts({
  sidebarRef,
  sidebarOpen,
  setSidebarOpen,
  settingsOpen,
  setSettingsOpen,
  searchOpen,
  onCloseSearch,
  onCloseSidebarAndRestoreFocus,
  onRestoreFocus,
  selectionRange,
  setSelectionRange,
  scrollLayout,
  isCustomStage,
  isComicFormat,
  rtlPaging,
  onPagePrev,
  onPageNext,
}: UseReaderShortcutsArgs) {
  useEffect(() => {
    if (!sidebarOpen) return;

    const handlePointerDownOutside = (event: PointerEvent) => {
      const target = event.target;
      if (!(target instanceof Node)) return;
      if (sidebarRef.current?.contains(target)) return;
      if (
        target instanceof Element &&
        target.closest('.modal, [role="dialog"], [data-reader-modal="true"]')
      ) {
        return;
      }
      setSidebarOpen(false);
    };

    document.addEventListener("pointerdown", handlePointerDownOutside, true);
    return () => {
      document.removeEventListener(
        "pointerdown",
        handlePointerDownOutside,
        true,
      );
    };
  }, [sidebarOpen, sidebarRef, setSidebarOpen]);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      if (e.key === "Escape") {
        if (selectionRange) {
          setSelectionRange(null);
          window.getSelection()?.removeAllRanges();
          return;
        }
        if (searchOpen) {
          onCloseSearch();
          return;
        }
        if (settingsOpen) {
          setSettingsOpen(false);
          onRestoreFocus();
          return;
        }
        if (sidebarOpen) {
          onCloseSidebarAndRestoreFocus();
          return;
        }
        return;
      }
      if (scrollLayout || isCustomStage || isComicFormat) return;
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        if (rtlPaging) {
          onPageNext();
        } else {
          onPagePrev();
        }
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        if (rtlPaging) {
          onPagePrev();
        } else {
          onPageNext();
        }
      }
    };

    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [
    selectionRange,
    searchOpen,
    settingsOpen,
    sidebarOpen,
    scrollLayout,
    isCustomStage,
    isComicFormat,
    rtlPaging,
    onCloseSearch,
    onRestoreFocus,
    onCloseSidebarAndRestoreFocus,
    setSelectionRange,
    setSettingsOpen,
    onPageNext,
    onPagePrev,
  ]);
}
