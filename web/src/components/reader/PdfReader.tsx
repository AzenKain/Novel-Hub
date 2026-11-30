import { Lock, RefreshCw } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  getPdfPageFilter,
  parsePdfHighlightPage,
} from "@/lib/pdfTheme";
import {
  extractPdfOutlines,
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
}) => {
  const { t } = useTranslation();
  const containerRef = useRef<HTMLDivElement>(null);
  const swipeStartXRef = useRef<number | null>(null);
  const swipeStartYRef = useRef<number | null>(null);
  const pageChangeTimerRef = useRef<number | null>(null);
  const pageRefs = useRef<Map<number, HTMLDivElement>>(new Map());
  const pendingScrollPageRef = useRef<number | null>(null);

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
  const [viewMode, setViewMode] = useState<PdfViewMode>(() =>
    typeof window !== "undefined" && window.innerWidth < 768
      ? "scroll"
      : "single",
  );
  const [customScale, setCustomScale] = useState(1.0);
  const [rotation, setRotation] = useState(0);
  const [originalColors, setOriginalColors] = useState(false);
  const [containerSize, setContainerSize] = useState({ width: 800, height: 900 });
  const [baseDims, setBaseDims] = useState({ width: 612, height: 792 });
  const [pageDimsMap, setPageDimsMap] = useState<
    Record<number, { width: number; height: number }>
  >({});

  const [selectionState, setSelectionState] = useState<{
    text: string;
    pageNumber: number;
    top: number;
    left: number;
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
    const el = containerRef.current;
    if (!el) return;
    const measure = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        setContainerSize({ width: rect.width, height: rect.height });
      }
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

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
        const clamped = Math.min(Math.max(1, initialPage), Math.max(1, doc.numPages));
        setCurrentPage(clamped);
        pendingScrollPageRef.current = clamped > 1 ? clamped : null;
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

  const activeScale = useMemo(() => {
    if (fitMode === "custom") {
      return customScale;
    }
    const padX = containerSize.width < 640 ? 16 : 48;
    const padY = 32;
    const availW = Math.max(200, containerSize.width - padX);
    const availH = Math.max(240, containerSize.height - padY);
    const wScale = availW / Math.max(1, baseDims.width);
    if (fitMode === "width") {
      return Math.min(2.5, Math.max(0.4, wScale));
    }
    const hScale = availH / Math.max(1, baseDims.height);
    return Math.min(2.5, Math.max(0.4, Math.min(wScale, hScale)));
  }, [fitMode, customScale, containerSize, baseDims]);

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
          node.scrollIntoView?.({ behavior: "smooth", block: "start" });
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
    if (viewMode !== "scroll" || pendingScrollPageRef.current == null || totalPages <= 0) {
      return;
    }
    const target = pendingScrollPageRef.current;
    pendingScrollPageRef.current = null;
    requestAnimationFrame(() => {
      pageRefs.current.get(target)?.scrollIntoView?.({ behavior: "auto", block: "start" });
    });
  }, [viewMode, totalPages, pdfDoc]);

  // Update active page during continuous scroll using IntersectionObserver.
  useEffect(() => {
    if (viewMode !== "scroll" || !containerRef.current || totalPages <= 0) return;
    if (typeof IntersectionObserver === "undefined") return;

    const root = containerRef.current;
    const observer = new IntersectionObserver(
      (entries) => {
        let bestPage: number | null = null;
        let bestRatio = 0;
        for (const entry of entries) {
          if (entry.isIntersecting && entry.intersectionRatio > bestRatio) {
            const pAttr = (entry.target as HTMLElement).dataset.pageNum;
            const p = pAttr ? Number.parseInt(pAttr, 10) : NaN;
            if (Number.isFinite(p)) {
              bestPage = p;
              bestRatio = entry.intersectionRatio;
            }
          }
        }
        if (bestPage != null) {
          setCurrentPage(bestPage);
        }
      },
      { root, threshold: [0.25, 0.55, 0.85] },
    );

    pageRefs.current.forEach((node) => observer.observe(node));
    return () => observer.disconnect();
  }, [viewMode, totalPages, pdfDoc]);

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
    const rect = range?.getBoundingClientRect();
    setSelectionState({
      text,
      pageNumber: Number.isFinite(pageNum) ? pageNum : currentPage,
      top: rect ? Math.max(64, rect.top - 10) : 120,
      left: rect ? rect.left + rect.width / 2 : containerSize.width / 2,
    });
  };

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
          setCustomScale(Math.min(2.5, Number((activeScale + 0.15).toFixed(2))));
        }}
        onZoomOut={() => {
          setFitMode("custom");
          setCustomScale(Math.max(0.4, Number((activeScale - 0.15).toFixed(2))));
        }}
        onToggleFitMode={() =>
          setFitMode((m) => (m === "width" ? "page" : "width"))
        }
        onToggleViewMode={() => {
          const next: PdfViewMode = viewMode === "single" ? "scroll" : "single";
          pendingScrollPageRef.current = next === "scroll" ? currentPage : null;
          setViewMode(next);
        }}
        onRotate={() => setRotation((r) => (r + 90) % 360)}
        onToggleOriginalColors={() => setOriginalColors((v) => !v)}
      />

      <div
        ref={containerRef}
        className="flex-1 min-h-0 overflow-auto p-3 sm:p-6 flex flex-col items-center gap-4"
        onMouseUp={handleTextSelectionCheck}
        onTouchStart={(e) => {
          if (viewMode !== "single" || e.touches.length !== 1) return;
          swipeStartXRef.current = e.touches[0].clientX;
          swipeStartYRef.current = e.touches[0].clientY;
        }}
        onTouchEnd={(e) => {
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
          <PdfPageCanvas
            pdfDoc={pdfDoc}
            pageNumber={currentPage}
            scale={activeScale}
            rotation={rotation}
            filterStyle={filterStyle}
            highlightCount={highlightsPerPage.get(currentPage) || 0}
            onPageDimensions={handlePageDimensions}
          />
        ) : (
          pagesArray.map((pNum) => {
            const shouldMountCanvas = Math.abs(pNum - currentPage) <= 2;
            const dims = pageDimsMap[pNum] || baseDims;
            const estW = Math.floor(dims.width * activeScale);
            const estH = Math.floor(dims.height * activeScale);
            return (
              <div
                key={pNum}
                data-page-num={pNum}
                ref={(el) => {
                  if (el) pageRefs.current.set(pNum, el);
                  else pageRefs.current.delete(pNum);
                }}
                style={{ minHeight: `${estH}px`, minWidth: `${estW}px` }}
                className="flex justify-center shrink-0"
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
            placement: "above",
          }}
          isSupported={false}
          selectedText={selectionState.text}
          onReadSelection={() => {}}
          onReadFromHere={() => {}}
          onCopyText={() => {
            if (navigator.clipboard?.writeText) {
              void navigator.clipboard.writeText(selectionState.text);
            }
            window.getSelection()?.removeAllRanges();
            setSelectionState(null);
          }}
          onHighlight={
            allowHighlights && onCreateHighlight
              ? (color, note) => {
                  onCreateHighlight(
                    selectionState.text,
                    selectionState.pageNumber,
                    color,
                    note,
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
