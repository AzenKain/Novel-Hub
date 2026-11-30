// @vitest-environment jsdom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useReaderShortcuts } from "./useReaderShortcuts";

(
  globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

describe("useReaderShortcuts", () => {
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

  function mountShortcuts(
    overrides: Partial<Parameters<typeof useReaderShortcuts>[0]> = {},
  ) {
    const sidebarEl = document.createElement("aside");
    const sidebarRef = { current: sidebarEl as HTMLElement | null };
    const setSidebarOpen = vi.fn();
    const setSettingsOpen = vi.fn();
    const onCloseSearch = vi.fn();
    const onCloseSidebarAndRestoreFocus = vi.fn();
    const onRestoreFocus = vi.fn();
    const setSelectionRange = vi.fn();
    const onPagePrev = vi.fn();
    const onPageNext = vi.fn();

    const baseProps: Parameters<typeof useReaderShortcuts>[0] = {
      sidebarRef,
      sidebarOpen: false,
      setSidebarOpen,
      settingsOpen: false,
      setSettingsOpen,
      searchOpen: false,
      onCloseSearch,
      onCloseSidebarAndRestoreFocus,
      onRestoreFocus,
      selectionRange: null,
      setSelectionRange,
      scrollLayout: false,
      isCustomStage: false,
      isComicFormat: false,
      rtlPaging: false,
      onPagePrev,
      onPageNext,
      ...overrides,
    };

    const Harness = (props: Parameters<typeof useReaderShortcuts>[0]) => {
      useReaderShortcuts(props);
      return null;
    };

    act(() => {
      root.render(<Harness {...baseProps} />);
    });

    const rerender = (
      next: Partial<Parameters<typeof useReaderShortcuts>[0]>,
    ) => {
      act(() => {
        root.render(<Harness {...baseProps} {...next} />);
      });
    };

    return {
      sidebarEl,
      rerender,
      setSidebarOpen,
      setSettingsOpen,
      onCloseSearch,
      onCloseSidebarAndRestoreFocus,
      onRestoreFocus,
      setSelectionRange,
      onPagePrev,
      onPageNext,
    };
  }

  it("handles Escape dismissal priority and ignores inputs", () => {
    const {
      rerender,
      setSelectionRange,
      onCloseSearch,
      setSettingsOpen,
      onRestoreFocus,
      onCloseSidebarAndRestoreFocus,
    } = mountShortcuts({
      selectionRange: document.createRange(),
      searchOpen: true,
      settingsOpen: true,
      sidebarOpen: true,
    });

    // Input target is ignored.
    const input = document.createElement("input");
    host.appendChild(input);
    act(() => {
      input.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
      );
    });
    expect(setSelectionRange).not.toHaveBeenCalled();

    // 1. Selection clears first.
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(setSelectionRange).toHaveBeenCalledWith(null);
    expect(onCloseSearch).not.toHaveBeenCalled();

    // 2. Search closes next.
    rerender({
      selectionRange: null,
      searchOpen: true,
      settingsOpen: true,
      sidebarOpen: true,
    });
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(onCloseSearch).toHaveBeenCalledTimes(1);

    // 3. Settings closes next.
    rerender({
      selectionRange: null,
      searchOpen: false,
      settingsOpen: true,
      sidebarOpen: true,
    });
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(setSettingsOpen).toHaveBeenCalledWith(false);
    expect(onRestoreFocus).toHaveBeenCalledTimes(1);

    // 4. Sidebar closes last.
    rerender({
      selectionRange: null,
      searchOpen: false,
      settingsOpen: false,
      sidebarOpen: true,
    });
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(onCloseSidebarAndRestoreFocus).toHaveBeenCalledTimes(1);
  });

  it("navigates paged views with ArrowLeft/ArrowRight respecting RTL and closes sidebar on outside pointerdown", () => {
    const {
      sidebarEl,
      rerender,
      setSidebarOpen,
      onPagePrev,
      onPageNext,
    } = mountShortcuts({
      sidebarOpen: true,
      rtlPaging: false,
    });

    host.appendChild(sidebarEl);
    const outsideDiv = document.createElement("div");
    const modalDiv = document.createElement("div");
    modalDiv.setAttribute("role", "dialog");
    host.appendChild(outsideDiv);
    host.appendChild(modalDiv);

    // Clicking inside sidebar or a modal keeps sidebar open.
    act(() => {
      sidebarEl.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      modalDiv.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    });
    expect(setSidebarOpen).not.toHaveBeenCalled();

    // Clicking outside closes sidebar.
    act(() => {
      outsideDiv.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    });
    expect(setSidebarOpen).toHaveBeenCalledWith(false);

    // LTR arrow keys.
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft" }));
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight" }));
    });
    expect(onPagePrev).toHaveBeenCalledTimes(1);
    expect(onPageNext).toHaveBeenCalledTimes(1);

    // RTL flips directions.
    rerender({ rtlPaging: true });
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft" }));
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight" }));
    });
    expect(onPageNext).toHaveBeenCalledTimes(2);
    expect(onPagePrev).toHaveBeenCalledTimes(2);

    // Scroll/custom/comic stages ignore arrow keys.
    rerender({ scrollLayout: true });
    act(() => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight" }));
    });
    expect(onPageNext).toHaveBeenCalledTimes(2);
  });
});
