import { Lock, RefreshCw } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  getToolbarPosition,
  getVisibleSelectionRect,
} from "@/hooks/useReaderSelection";
import {
  getPdfPageFilter,
  parsePdfHighlightPage,
} from "@/lib/pdfTheme";
import {
  extractPdfOutlines,
  getPdfAssetUrls,
  pdfjsLib,
  type PDFDocumentProxy,
} from "@/lib/pdfWorker";
import type { PdfFitMode, PdfReaderProps, PdfViewMode } from "@/types";
import { PdfPageCanvas } from "./PdfPageCanvas";
import { PdfToolbar } from "./PdfToolbar";
import { ReaderSelectionToolbar } from "./ReaderSelectionToolbar";

export const PdfReader: React.FC<PdfReaderProps> = ({
  url,
  theme,
  initialPage = 1,
  jumpToPage,
  onJumpHandled,
  onPageChange,
  onOutlinesLoaded,
  allowHighlights = false,
  highlights = [],
  onCreateHighlight,
  onOpenQuoteCard,
  ttsSupported = false,
  onReadSelection,
  onReadFromHere,
}) => {
  const { t } = useTranslation();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [containerEl, setContainerEl] = useState<HTMLDivElement | null>(null);
  const swipeStartXRef = useRef<number | null>(null);
  const swipeStartYRef = useRef<number | null>(null);
  const pageChangeTimerRef = useRef<number | null>(null);
  const pageRefs = useRef<Map<number, HTMLDivElement>>(new Map());
  const pendingScrollPageRef = useRef<number | null>(null);
  const programmaticScrollUntilRef = useRef<number>(0);

  const setScrollContainerRef = useCallback((node: HTMLDivElement | null) => {
    containerRef.current = node;
    setContainerEl(node);
  }, []);

  const [pdfDoc, setPdfDoc] = useState<PDFDocumentProxy | null>(null);
  const [totalPages, setTotalPages] = useState(0);
  const [currentPage, setCurrentPage] = useState(Math.max(1, initialPage));
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [passwordNeeded, setPasswordNeeded] = useState(false);
  const [passwordWrong, setPasswordWrong] = useState(false);
  const [passwordInput, setPasswordInput] = useState("");
  const [submittedPassword, setSubmittedPassword] = useState<string | undefined>(
    undefined,
  );
  const [reloadToken, setReloadToken] = useState(0);

  const [fitMode, setFitMode] = useState<PdfFitMode>("width");
  const [viewMode, setViewMode] = useState<PdfViewMode>("scroll");
  const [customScale, setCustomScale] = useState(1.0);
  const [rotation, setRotation] = useState(0);
  const [originalColors, setOriginalColors] = useState(true);
  const [containerSize, setContainerSize] = useState({ width: 800, height: 900 });
  const pinchRef = useRef<{ dist: number; startScale: number } | null>(null);
  const [baseDims, setBaseDims] = useState({ width: 612, height: 792 });
  const [pageDimsMap, setPageDimsMap] = useState<
    Record<number, { width: number; height: number }>
  >({});

  const [selectionState, setSelectionState] = useState<{
    text: string;
    pageNumber: number;
    top: number;
    left: number;
    placement: "above" | "below";
    range: Range | null;
  } | null>(null);

  const highlightsPerPage = useMemo(() => {
    const counts = new Map<number, number>();
    for (const h of highlights) {
      const p = parsePdfHighlightPage(h);
      if (p) {
        counts.set(p, (counts.get(p) || 0) + 1);
      }
    }
    return counts;
  }, [highlights]);

  const filterStyle = useMemo(
    () => getPdfPageFilter(theme, originalColors),
    [theme, originalColors],
  );

  // Track viewport size for responsive fit-width / fit-page scale computation.
  useEffect(() => {
    if (!containerEl) return;
    const measure = () => {
      const rect = containerEl.getBoundingClientRect();
      const rawW = containerEl.clientWidth > 0 ? containerEl.clientWidth : rect.width;
      const rawH = containerEl.clientHeight > 0 ? containerEl.clientHeight : rect.height;
      if (rawW <= 0 || rawH <= 0) return;

      const cs = window.getComputedStyle(containerEl);
      const computedPadX =
        (Number.parseFloat(cs.paddingLeft) || 0) +
        (Number.parseFloat(cs.paddingRight) || 0);
      const computedPadY =
        (Number.parseFloat(cs.paddingTop) || 0) +
        (Number.parseFloat(cs.paddingBottom) || 0);
      const fallbackPad = rawW < 640 ? 16 : 48;
      const padX = computedPadX > 0 ? computedPadX : fallbackPad;
      const padY = computedPadY > 0 ? computedPadY : fallbackPad;

      const innerW = Math.max(120, Math.floor(rawW - padX - 2));
      const innerH = Math.max(120, Math.floor(rawH - padY - 2));
      setContainerSize((prev) =>
        prev.width === innerW && prev.height === innerH
          ? prev
          : { width: innerW, height: innerH },
      );
    };
    measure();
    window.addEventListener("resize", measure);
    window.addEventListener("orientationchange", measure);
    let ro: ResizeObserver | null = null;
    if (typeof ResizeObserver !== "undefined") {
      ro = new ResizeObserver(measure);
      ro.observe(containerEl);
    }
    return () => {
      window.removeEventListener("resize", measure);
      window.removeEventListener("orientationchange", measure);
      ro?.disconnect();
    };
  }, [containerEl]);

  // Load PDF document and outlines.
  useEffect(() => {
    let cancelled = false;
    let activeDoc: PDFDocumentProxy | null = null;
    setLoading(true);
    setLoadError(null);
    setPasswordNeeded(false);

    const loadingTask = pdfjsLib.getDocument({
      url,
      withCredentials: !url.startsWith("blob:"),
      password: submittedPassword,
      ...getPdfAssetUrls(),
    });

    const destroyPdfDocument = (doc: PDFDocumentProxy | null | undefined) => {
      if (!doc) return;
      const destroyable = doc as PDFDocumentProxy & { destroy?: () => Promise<void> };
      void (destroyable.destroy ? destroyable.destroy() : doc.cleanup?.());
    };

    loadingTask.promise
      .then(async (doc) => {
        if (cancelled) {
          destroyPdfDocument(doc);
          return;
        }
        activeDoc = doc;
        setPdfDoc(doc);
        setTotalPages(doc.numPages);
        setPageDimsMap({});
        const clamped = Math.min(Math.max(1, initialPage), Math.max(1, doc.numPages));
        setCurrentPage(clamped);
        pendingScrollPageRef.current = clamped > 1 ? clamped : null;
        try {
          const firstPage = await doc.getPage(clamped);
          if (!cancelled) {
            const vp = firstPage.getViewport({ scale: 1 });
            setBaseDims({ width: vp.width, height: vp.height });
            setPageDimsMap({ [clamped]: { width: vp.width, height: vp.height } });
          }
        } catch {
          // Non-fatal: page dimensions will still be reported on canvas mount.
        }
        if (cancelled) return;
        setPasswordNeeded(false);
        setPasswordWrong(false);
        setLoading(false);

        const outlines = await extractPdfOutlines(doc);
        if (!cancelled) {
          onOutlinesLoaded?.(outlines);
        }
      })
      .catch((err) => {
        if (cancelled) return;
        const name = (err as { name?: string; code?: number })?.name;
        const code = (err as { code?: number })?.code;
        if (name === "PasswordException" || code === 1 || code === 2) {
          setPasswordNeeded(true);
          setPasswordWrong(code === 2);
          setLoading(false);
          return;
        }
        setLoadError(
          (err as Error)?.message ||
            t("reader.pdf_load_error", "Failed to load PDF document."),
        );
        setLoading(false);
      });

    return () => {
      cancelled = true;
      setPdfDoc(null);
      void loadingTask.destroy?.();
      destroyPdfDocument(activeDoc);
    };
  }, [url, submittedPassword, reloadToken]);

  const currentPageRef = useRef(currentPage);
  currentPageRef.current = currentPage;

  useEffect(() => {
    const dims = pageDimsMap[currentPage];
    if (dims) {
      setBaseDims(dims);
    }
  }, [currentPage, pageDimsMap]);

  const isQuarterTurn = rotation % 180 !== 0;

  const activeScale = useMemo(() => {
    if (fitMode === "custom") {
      return customScale;
    }
    const pageW = Math.max(1, isQuarterTurn ? baseDims.height : baseDims.width);
    const pageH = Math.max(1, isQuarterTurn ? baseDims.width : baseDims.height);
    const wScale = containerSize.width / pageW;
    if (fitMode === "width") {
      return Math.min(5.0, Math.max(0.1, wScale));
    }
    const hScale = containerSize.height / pageH;
    return Math.min(5.0, Math.max(0.1, Math.min(wScale, hScale)));
  }, [fitMode, customScale, containerSize, baseDims, isQuarterTurn]);

  const handlePageDimensions = useCallback(
    (pNum: number, width: number, height: number) => {
      setPageDimsMap((prev) => {
        const cur = prev[pNum];
        if (cur && cur.width === width && cur.height === height) return prev;
        return { ...prev, [pNum]: { width, height } };
      });
      if (pNum === currentPageRef.current) {
        setBaseDims({ width, height });
      }
    },
    [],
  );

  // Sync page changes with 1.2s debounce + flush on unmount.
  const latestPageRef = useRef({ page: currentPage, total: totalPages });
  latestPageRef.current = { page: currentPage, total: totalPages };
  const onPageChangeRef = useRef(onPageChange);
  onPageChangeRef.current = onPageChange;

  useEffect(() => {
    if (totalPages <= 0) return;
    if (pageChangeTimerRef.current) {
      window.clearTimeout(pageChangeTimerRef.current);
    }
    pageChangeTimerRef.current = window.setTimeout(() => {
      onPageChangeRef.current?.(currentPage, totalPages);
    }, 1200);
    return () => {
      if (pageChangeTimerRef.current) {
        window.clearTimeout(pageChangeTimerRef.current);
      }
    };
  }, [currentPage, totalPages]);

  useEffect(() => {
    return () => {
      if (latestPageRef.current.total > 0) {
        onPageChangeRef.current?.(
          latestPageRef.current.page,
          latestPageRef.current.total,
        );
      }
    };
  }, []);

  const goToPage = useCallback(
    (target: number) => {
      if (totalPages <= 0) return;
      const clamped = Math.min(Math.max(1, target), totalPages);
      setCurrentPage(clamped);
      setSelectionState(null);
      if (viewMode === "scroll") {
        const node = pageRefs.current.get(clamped);
        if (node) {
          programmaticScrollUntilRef.current = performance.now() + 450;
          node.scrollIntoView?.({
            behavior: Math.abs(clamped - currentPage) > 2 ? "auto" : "smooth",
            block: "start",
          });
        } else {
          pendingScrollPageRef.current = clamped;
        }
      } else if (containerRef.current) {
        containerRef.current.scrollTop = 0;
      }
    },
    [totalPages, viewMode],
  );

  // Handle external jumps from sidebar outlines / bookmarks / highlights.
  useEffect(() => {
    if (jumpToPage != null && totalPages > 0) {
      goToPage(jumpToPage);
      onJumpHandled?.();
    }
  }, [jumpToPage, totalPages, goToPage, onJumpHandled]);

  // Execute pending scroll once page placeholders mount in scroll mode.
  useEffect(() => {
    if (
      viewMode !== "scroll" ||
      !containerEl ||
      pendingScrollPageRef.current == null ||
      totalPages <= 0
    ) {
      return;
    }
    const target = pendingScrollPageRef.current;
    pendingScrollPageRef.current = null;
    requestAnimationFrame(() => {
      const node = pageRefs.current.get(target);
      if (node) {
        programmaticScrollUntilRef.current = performance.now() + 450;
        node.scrollIntoView?.({ behavior: "auto", block: "start" });
      }
    });
  }, [viewMode, containerEl, totalPages, pdfDoc]);

  // Update active page during continuous scroll based on visible viewport overlap.
  useEffect(() => {
    if (viewMode !== "scroll" || !containerEl || totalPages <= 0) return;

    let rafId = 0;
    const updateActivePage = () => {
      if (performance.now() < programmaticScrollUntilRef.current) return;
      const rootRect = containerEl.getBoundingClientRect();
      if (rootRect.height <= 0 || rootRect.width <= 0) return;
      let bestPage: number | null = null;
      let bestOverlap = 0;
      pageRefs.current.forEach((node, pNum) => {
        const rect = node.getBoundingClientRect();
        const overlap =
          Math.min(rect.bottom, rootRect.bottom) -
          Math.max(rect.top, rootRect.top);
        if (overlap > bestOverlap) {
          bestOverlap = overlap;
          bestPage = pNum;
        }
      });
      if (bestPage != null && bestOverlap > 0) {
        setCurrentPage(bestPage);
      }
    };

    const onScroll = () => {
      if (rafId !== 0) return;
      rafId = window.requestAnimationFrame(() => {
        rafId = 0;
        updateActivePage();
      });
    };

    containerEl.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      containerEl.removeEventListener("scroll", onScroll);
      if (rafId !== 0) {
        window.cancelAnimationFrame(rafId);
      }
    };
  }, [viewMode, containerEl, totalPages, pdfDoc]);

  // Keyboard navigation in single-page mode.
  useEffect(() => {
    if (viewMode !== "single" || passwordNeeded) return;
    const onKeyDown = (e: KeyboardEvent) => {
      const activeTag = document.activeElement?.tagName.toLowerCase();
      if (activeTag === "input" || activeTag === "textarea") return;
      if (e.key === "ArrowRight" || e.key === "PageDown") {
        e.preventDefault();
        goToPage(currentPage + 1);
      } else if (e.key === "ArrowLeft" || e.key === "PageUp") {
        e.preventDefault();
        goToPage(currentPage - 1);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [viewMode, passwordNeeded, currentPage, goToPage]);

  const handleTextSelectionCheck = () => {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed) {
      setSelectionState(null);
      return;
    }
    const text = sel.toString().trim();
    if (!text) {
      setSelectionState(null);
      return;
    }
    const anchor = sel.anchorNode;
    const el =
      anchor instanceof HTMLElement ? anchor : anchor?.parentElement || null;
    const pageHost = el?.closest("[data-pdf-page]") as HTMLElement | null;
    const pageNum = pageHost?.dataset.pdfPage
      ? Number.parseInt(pageHost.dataset.pdfPage, 10)
      : currentPage;

    const range = sel.rangeCount > 0 ? sel.getRangeAt(0) : null;
    const pos = range
      ? getToolbarPosition(
          getVisibleSelectionRect(range),
          window.innerWidth,
          window.innerHeight,
        )
      : {
          top: 120,
          left: Math.max(8, containerSize.width / 2 - 180),
          placement: "below" as const,
        };
    setSelectionState({
      text,
      pageNumber: Number.isFinite(pageNum) ? pageNum : currentPage,
      top: pos.top,
      left: pos.left,
      placement: pos.placement,
      range: range ? range.cloneRange() : null,
    });
  };

  useEffect(() => {
    if (!selectionState) return;
    const onEscape = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        window.getSelection()?.removeAllRanges();
        setSelectionState(null);
      }
    };
    window.addEventListener("keydown", onEscape);
    return () => window.removeEventListener("keydown", onEscape);
  }, [selectionState]);

  if (passwordNeeded) {
    return (
      <div className="flex-1 flex items-center justify-center p-6">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setSubmittedPassword(passwordInput);
          }}
          className="w-full max-w-sm rounded-2xl border border-(--reader-ui-border) bg-(--reader-ui-surface) p-6 shadow-md space-y-4"
        >
          <div className="flex items-center gap-2.5">
            <Lock className="w-5 h-5 text-primary" />
            <h3 className="font-semibold text-sm">
              {t("reader.pdf_password_required", "This PDF is password protected")}
            </h3>
          </div>
          {passwordWrong && (
            <p className="text-xs text-error">
              {t("reader.pdf_wrong_password", "Incorrect password. Please try again.")}
            </p>
          )}
          <input
            type="password"
            value={passwordInput}
            onChange={(e) => setPasswordInput(e.target.value)}
            placeholder={t(
              "reader.pdf_password_placeholder",
              "Enter PDF password...",
            )}
            className="input input-sm w-full bg-(--reader-ui-soft) border-(--reader-ui-border)"
            autoFocus
          />
          <button type="submit" className="btn btn-primary btn-sm w-full">
            {t("reader.pdf_unlock", "Unlock PDF")}
          </button>
        </form>
      </div>
    );
  }

  if (loading) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-3 opacity-75">
        <span className="loading loading-spinner loading-md text-primary" />
        <p className="text-sm">{t("reader.pdf_loading", "Loading PDF...")}</p>
      </div>
    );
  }

  if (loadError || !pdfDoc) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-3 p-6 text-center">
        <p className="text-sm text-error">
          {loadError || t("reader.pdf_load_error", "Failed to load PDF document.")}
        </p>
        <button
          type="button"
          onClick={() => setReloadToken((v) => v + 1)}
          className="btn btn-sm btn-outline gap-1.5"
        >
          <RefreshCw className="w-3.5 h-3.5" />
          <span>{t("reader.pdf_retry", "Retry")}</span>
        </button>
      </div>
    );
  }

  const pagesArray = Array.from({ length: totalPages }, (_, i) => i + 1);

  return (
    <div className="flex-1 min-h-0 flex flex-col w-full h-full relative">
      <PdfToolbar
        t={t}
        currentPage={currentPage}
        totalPages={totalPages}
        scale={activeScale}
        fitMode={fitMode}
        viewMode={viewMode}
        theme={theme}
        originalColors={originalColors}
        onPrevPage={() => goToPage(currentPage - 1)}
        onNextPage={() => goToPage(currentPage + 1)}
        onJumpToPage={goToPage}
        onZoomIn={() => {
          setFitMode("custom");
          setCustomScale(Math.min(4.0, Number((activeScale + 0.15).toFixed(2))));
        }}
        onZoomOut={() => {
          setFitMode("custom");
          setCustomScale(Math.max(0.25, Number((activeScale - 0.15).toFixed(2))));
        }}
        onSelectFitMode={(mode) => setFitMode(mode)}
        onToggleViewMode={() => {
          const next: PdfViewMode = viewMode === "single" ? "scroll" : "single";
          pendingScrollPageRef.current = next === "scroll" ? currentPage : null;
          setViewMode(next);
        }}
        onRotate={() => setRotation((r) => (r + 90) % 360)}
        onToggleOriginalColors={() => setOriginalColors((v) => !v)}
      />

      <div
        ref={setScrollContainerRef}
        data-testid="pdf-scroll-container"
        data-tts-scroll-viewport="true"
        className="flex-1 min-h-0 overflow-auto p-2 sm:p-6 flex flex-col gap-4"
        onMouseDown={(e) => {
          const target = e.target as HTMLElement | null;
          if (!target?.closest?.('[data-reader-toolbar="true"]')) {
            setSelectionState((prev) => (prev !== null ? null : prev));
          }
        }}
        onMouseUp={handleTextSelectionCheck}
        onTouchStart={(e) => {
          if (e.touches.length === 2) {
            swipeStartXRef.current = null;
            swipeStartYRef.current = null;
            const dist = Math.hypot(
              e.touches[0].clientX - e.touches[1].clientX,
              e.touches[0].clientY - e.touches[1].clientY,
            );
            pinchRef.current = {
              dist: Math.max(1, dist),
              startScale: activeScale,
            };
            return;
          }
          if (viewMode !== "single" || e.touches.length !== 1) return;
          swipeStartXRef.current = e.touches[0].clientX;
          swipeStartYRef.current = e.touches[0].clientY;
        }}
        onTouchMove={(e) => {
          if (!pinchRef.current || e.touches.length !== 2) return;
          const dist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY,
          );
          const next = Math.min(
            4.0,
            Math.max(
              0.25,
              Number(
                (pinchRef.current.startScale * (dist / pinchRef.current.dist)).toFixed(
                  2,
                ),
              ),
            ),
          );
          setFitMode("custom");
          setCustomScale(next);
        }}
        onTouchEnd={(e) => {
          if (e.touches.length < 2) {
            pinchRef.current = null;
          }
          handleTextSelectionCheck();
          if (
            viewMode !== "single" ||
            swipeStartXRef.current == null ||
            swipeStartYRef.current == null
          ) {
            return;
          }
          const dx = e.changedTouches[0].clientX - swipeStartXRef.current;
          const dy = e.changedTouches[0].clientY - swipeStartYRef.current;
          swipeStartXRef.current = null;
          swipeStartYRef.current = null;
          if (Math.abs(dx) > 55 && Math.abs(dx) > Math.abs(dy) * 1.4) {
            if (dx < 0) goToPage(currentPage + 1);
            else goToPage(currentPage - 1);
          }
        }}
      >
        {viewMode === "single" ? (
          <div className="shrink-0 mx-auto my-auto">
            <PdfPageCanvas
              pdfDoc={pdfDoc}
              pageNumber={currentPage}
              scale={activeScale}
              rotation={rotation}
              filterStyle={filterStyle}
              highlightCount={highlightsPerPage.get(currentPage) || 0}
              onPageDimensions={handlePageDimensions}
            />
          </div>
        ) : (
          pagesArray.map((pNum) => {
            const shouldMountCanvas = Math.abs(pNum - currentPage) <= 2;
            const dims = pageDimsMap[pNum] || baseDims;
            const effW = isQuarterTurn ? dims.height : dims.width;
            const effH = isQuarterTurn ? dims.width : dims.height;
            const estW = Math.floor(effW * activeScale);
            const estH = Math.floor(effH * activeScale);
            return (
              <div
                key={pNum}
                data-page-num={pNum}
                ref={(el) => {
                  if (el) pageRefs.current.set(pNum, el);
                  else pageRefs.current.delete(pNum);
                }}
                style={{ minHeight: `${estH}px`, minWidth: `${estW}px` }}
                className="flex justify-center shrink-0 mx-auto"
              >
                {shouldMountCanvas ? (
                  <PdfPageCanvas
                    pdfDoc={pdfDoc}
                    pageNumber={pNum}
                    scale={activeScale}
                    rotation={rotation}
                    filterStyle={filterStyle}
                    highlightCount={highlightsPerPage.get(pNum) || 0}
                    onPageDimensions={handlePageDimensions}
                  />
                ) : (
                  <div
                    className="rounded-sm bg-white/10 border border-(--reader-ui-border) flex items-center justify-center text-xs opacity-50"
                    style={{ width: `${estW}px`, height: `${estH}px` }}
                  >
                    {pNum}
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>

      {selectionState && (
        <ReaderSelectionToolbar
          t={t}
          toolbarPos={{
            top: selectionState.top,
            left: selectionState.left,
            placement: selectionState.placement,
          }}
          isSupported={Boolean(
            ttsSupported && (onReadSelection || onReadFromHere),
          )}
          selectedText={selectionState.text}
          onReadSelection={() => {
            onReadSelection?.(selectionState.text, selectionState.range);
            window.getSelection()?.removeAllRanges();
            setSelectionState(null);
          }}
          onReadFromHere={() => {
            onReadFromHere?.(selectionState.text, selectionState.range);
            window.getSelection()?.removeAllRanges();
            setSelectionState(null);
          }}
          onCopyText={() => {
            if (navigator.clipboard?.writeText) {
              void navigator.clipboard.writeText(selectionState.text);
            }
            window.getSelection()?.removeAllRanges();
            setSelectionState(null);
          }}
          onHighlight={
            allowHighlights && onCreateHighlight
              ? (color, note, isShared) => {
                  onCreateHighlight(
                    selectionState.text,
                    selectionState.pageNumber,
                    color,
                    note,
                    isShared,
                  );
                  window.getSelection()?.removeAllRanges();
                  setSelectionState(null);
                }
              : undefined
          }
          onOpenQuoteCard={
            onOpenQuoteCard
              ? (txt) => {
                  onOpenQuoteCard(txt || selectionState.text);
                  setSelectionState(null);
                }
              : undefined
          }
        />
      )}
    </div>
  );
};

export default PdfReader;
