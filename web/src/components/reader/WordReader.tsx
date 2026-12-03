import { ChevronLeft, ChevronRight, X } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWordQuery } from "@/hooks";
import type {
  WordBlock,
  WordDocument,
  WordOutlineItem,
  WordReaderProps,
  WordViewMode,
} from "@/types";
import { getWordThemePalette, WordBlockView } from "./WordBlockView";
import { WordFlowSection, WordPaperSheet } from "./WordPageViews";
import { WordToolbar } from "./WordToolbar";

const PT_TO_PX = 96 / 72;

function countTextMatches(text: string | undefined, lowerQuery: string): number {
  if (!text || !lowerQuery) return 0;
  const lower = text.toLowerCase();
  let count = 0;
  let pos = 0;
  while ((pos = lower.indexOf(lowerQuery, pos)) !== -1) {
    count++;
    pos += lowerQuery.length;
  }
  return count;
}

function countBlockMatches(blocks: WordBlock[], lowerQuery: string): number {
  if (!lowerQuery || blocks.length === 0) return 0;
  let total = 0;
  for (const blk of blocks) {
    if (blk.kind === "paragraph" && blk.paragraph) {
      for (const r of blk.paragraph.runs || []) {
        total += countTextMatches(r.text, lowerQuery);
        if (r.textbox?.length) total += countBlockMatches(r.textbox, lowerQuery);
      }
    } else if (blk.kind === "table" && blk.table) {
      for (const row of blk.table.rows) {
        for (const cell of row.cells) {
          total += countBlockMatches(cell.blocks, lowerQuery);
        }
      }
    } else if (blk.kind === "textbox" && blk.textbox) {
      total += countBlockMatches(blk.textbox, lowerQuery);
    }
  }
  return total;
}

function clampSection(sec: number, total: number): number {
  if (total <= 0) return 1;
  return Math.max(1, Math.min(total, sec));
}

function collectBlockSearchText(blk: WordBlock): string {
  if (blk.kind === "paragraph" && blk.paragraph) {
    return (blk.paragraph.runs || []).map((r) => r.text || "").join("");
  }
  if (blk.kind === "table" && blk.table) {
    return blk.table.rows
      .flatMap((row) => row.cells)
      .flatMap((cell) => cell.blocks)
      .map(collectBlockSearchText)
      .join(" ");
  }
  if (blk.kind === "textbox" && blk.textbox) {
    return blk.textbox.map(collectBlockSearchText).join(" ");
  }
  return "";
}

function splitBlocksIntoPages(blocks: WordBlock[]): WordBlock[][] {
  const pages: WordBlock[][] = [];
  let current: WordBlock[] = [];
  for (const blk of blocks) {
    if (blk.kind === "page_break") {
      if (current.length > 0) {
        pages.push(current);
        current = [];
      }
      continue;
    }
    if (
      blk.kind === "paragraph" &&
      blk.paragraph?.page_break_before &&
      current.length > 0
    ) {
      pages.push(current);
      current = [blk];
    } else {
      current.push(blk);
    }
  }
  if (current.length > 0 || pages.length === 0) {
    pages.push(current);
  }
  return pages;
}

const WordReaderInner: React.FC<WordReaderProps> = ({
  bookId,
  fileId,
  title,
  theme,
  initialSection = 1,
  jumpToSection,
  onJumpHandled,
  onSectionChange,
  onImageClick,
}) => {
  const { t } = useTranslation();
  const { data: doc, isLoading, error } = useWordQuery(bookId, fileId, true);

  const containerRef = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const sectionRefs = useRef<Record<number, HTMLElement | null>>({});
  const pageRefs = useRef<Record<number, HTMLDivElement | null>>({});
  const scrollRafRef = useRef<number | null>(null);
  const pinchRef = useRef<{ dist: number; startZoom: number } | null>(null);
  const onSectionChangeRef = useRef(onSectionChange);
  onSectionChangeRef.current = onSectionChange;

  const sections = doc?.sections ?? [];
  const totalSections = sections.length;

  const paperPages = useMemo(() => {
    const flat: {
      pageNumber: number;
      sectionNumber: number;
      sectionIndex: number;
      pageIndexInSection: number;
      totalInSection: number;
      blocks: WordBlock[];
      footerBlocks?: WordBlock[];
      printedPage?: string;
    }[] = [];
    let pageNum = 1;
    let lastLayout = -1;
    let printedCounter = 0;
    const profiles = doc?.footer_profiles;

    for (const sec of sections) {
      const secPages = splitBlocksIntoPages(sec.blocks);
      for (let pIdx = 0; pIdx < secPages.length; pIdx++) {
        const blocks = secPages[pIdx];
        const layoutIdx =
          blocks.find((b) => (b.section_layout_idx ?? 0) > 0)?.section_layout_idx ??
          blocks[0]?.section_layout_idx ??
          0;
        const isFirstOfLayout = layoutIdx !== lastLayout;
        if (isFirstOfLayout && profiles?.[layoutIdx]?.page_num_start !== undefined) {
          printedCounter = profiles[layoutIdx].page_num_start!;
        } else {
          printedCounter += 1;
        }
        lastLayout = layoutIdx;

        const prof = profiles?.[layoutIdx];
        const footerBlocks = prof
          ? isFirstOfLayout && prof.title_page
            ? prof.first_blocks
            : prof.blocks
          : doc?.footers;

        flat.push({
          pageNumber: pageNum++,
          sectionNumber: sec.index + 1,
          sectionIndex: sec.index,
          pageIndexInSection: pIdx,
          totalInSection: secPages.length,
          blocks,
          footerBlocks,
          printedPage: String(printedCounter),
        });
      }
    }
    return flat;
  }, [sections, doc?.footer_profiles, doc?.footers]);

  const [activeSection, setActiveSection] = useState(() =>
    clampSection(initialSection, totalSections || initialSection),
  );
  const [activePage, setActivePage] = useState(1);
  const activePosRef = useRef({ section: activeSection, page: activePage });
  activePosRef.current = { section: activeSection, page: activePage };
  const [viewMode, setViewMode] = useState<WordViewMode>("paper");
  const [useOriginalPaper, setUseOriginalPaper] = useState(true);
  const [zoom, setZoom] = useState(1);
  const [stageWidth, setStageWidth] = useState(900);
  const [outlineOpen, setOutlineOpen] = useState(false);
  const [notesOpen, setNotesOpen] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchMatchIndex, setSearchMatchIndex] = useState(0);
  const [pendingAnchorId, setPendingAnchorId] = useState<string | null>(null);

  const palette = useMemo(() => {
    const base = getWordThemePalette(theme);
    if (!useOriginalPaper) return base;
    return {
      paperBg: "#ffffff",
      deskBg: base.deskBg,
      text: "#181c23",
      muted: "#5b6472",
      border: "#d1d5db",
      link: "#1d4ed8",
      isDark: false,
    };
  }, [theme, useOriginalPaper]);

  // Keep active section synchronized if initialSection changes on bootstrap
  useEffect(() => {
    if (totalSections > 0) {
      const clampedSec = clampSection(initialSection, totalSections);
      setActiveSection(clampedSec);
      const firstPageOfSec = paperPages.find((p) => p.sectionNumber === clampedSec);
      if (firstPageOfSec) {
        setActivePage(firstPageOfSec.pageNumber);
      }
    }
  }, [initialSection, totalSections, paperPages]);

  // Measure viewport width for responsive fit-to-width scaling in Paper mode
  useEffect(() => {
    const updateSize = () => {
      if (!stageRef.current) return;
      setStageWidth(stageRef.current.clientWidth || 900);
    };
    updateSize();
    const rafId = window.requestAnimationFrame(updateSize);
    window.addEventListener("resize", updateSize);
    window.addEventListener("orientationchange", updateSize);
    let ro: ResizeObserver | null = null;
    if (typeof ResizeObserver !== "undefined" && stageRef.current) {
      ro = new ResizeObserver(updateSize);
      ro.observe(stageRef.current);
    }
    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener("resize", updateSize);
      window.removeEventListener("orientationchange", updateSize);
      ro?.disconnect();
    };
  }, [outlineOpen, notesOpen, viewMode, isFullscreen, totalSections]);

  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(document.fullscreenElement === containerRef.current);
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  // Scroll to target section when jumped from sidebar or outline
  const scrollToSection = useCallback(
    (sectionNum: number, instant = false) => {
      const clamped = clampSection(sectionNum, totalSections);
      const isFarSection = Math.abs(clamped - activePosRef.current.section) > 1;
      setActiveSection(clamped);
      const targetPage = paperPages.find((p) => p.sectionNumber === clamped);
      const isFarPage = targetPage
        ? Math.abs(targetPage.pageNumber - activePosRef.current.page) > 2
        : false;
      if (targetPage) {
        setActivePage(targetPage.pageNumber);
      }
      const el =
        viewMode === "paper" && targetPage
          ? pageRefs.current[targetPage.pageNumber]
          : sectionRefs.current[clamped];
      if (el) {
        const useInstant =
          instant || (viewMode === "paper" ? isFarPage : isFarSection);
        el.scrollIntoView({
          behavior: useInstant ? "auto" : "smooth",
          block: "start",
        });
      }
    },
    [totalSections, paperPages, viewMode],
  );

  // Scroll to target physical A4 page in Paper mode
  const scrollToPage = useCallback(
    (pageNum: number, instant = false) => {
      const totalP = paperPages.length || 1;
      const clamped = Math.max(1, Math.min(totalP, pageNum));
      const useInstant = instant || Math.abs(clamped - activePosRef.current.page) > 2;
      setActivePage(clamped);
      const entry = paperPages[clamped - 1];
      if (entry) {
        setActiveSection(entry.sectionNumber);
      }
      const el = pageRefs.current[clamped];
      if (el) {
        el.scrollIntoView({
          behavior: useInstant ? "auto" : "smooth",
          block: "start",
        });
      }
    },
    [paperPages],
  );

  useEffect(() => {
    if (jumpToSection == null || totalSections <= 0) return;
    scrollToSection(jumpToSection);
    onJumpHandled?.();
  }, [jumpToSection, totalSections, scrollToSection, onJumpHandled]);

  // Scroll initial restored section once refs mount
  const didInitialScrollRef = useRef(false);
  useEffect(() => {
    if (didInitialScrollRef.current || totalSections <= 0) return;
    didInitialScrollRef.current = true;
    if (initialSection > 1) {
      window.requestAnimationFrame(() => scrollToSection(initialSection, true));
    }
  }, [initialSection, totalSections, scrollToSection]);

  useEffect(() => {
    if (totalSections > 0) {
      onSectionChangeRef.current?.(
        clampSection(activeSection, totalSections),
        totalSections,
      );
    }
  }, [activeSection, totalSections]);

  // Search match tracking across all sections
  const searchMatchSections = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return [];
    const results: number[] = [];
    for (const sec of sections) {
      for (const blk of sec.blocks) {
        const txt = collectBlockSearchText(blk).toLowerCase();
        if (!txt) continue;
        let pos = 0;
        while ((pos = txt.indexOf(q, pos)) !== -1) {
          results.push(sec.index + 1);
          pos += q.length;
        }
      }
    }
    return results;
  }, [sections, searchQuery]);

  useEffect(() => {
    setSearchMatchIndex(0);
  }, [searchQuery]);

  useEffect(() => {
    if (!searchQuery.trim() || searchMatchSections.length === 0) return;
    const clampedIdx = Math.max(
      0,
      Math.min(searchMatchSections.length - 1, searchMatchIndex),
    );
    const el = stageRef.current?.querySelector(
      `[data-word-match="${clampedIdx}"]`,
    ) as HTMLElement | null;
    if (el) {
      el.scrollIntoView({ behavior: "smooth", block: "center" });
    }
  }, [searchMatchIndex, searchMatchSections, searchQuery]);

  // Pending bookmark/TOC anchor scroll after switching or opening
  useEffect(() => {
    if (!pendingAnchorId || !stageRef.current) return;
    const target = stageRef.current.querySelector(
      `[data-word-id="${CSS.escape ? CSS.escape(pendingAnchorId) : pendingAnchorId}"]`,
    ) as HTMLElement | null;
    if (target) {
      target.scrollIntoView({ behavior: "smooth", block: "start" });
      setPendingAnchorId(null);
    }
  }, [pendingAnchorId, activeSection, viewMode]);

  const outlineItems: WordOutlineItem[] = useMemo(() => {
    if (doc?.outline && doc.outline.length > 0) return doc.outline;
    return sections.map((s) => ({
      title: s.title,
      level: s.level || 1,
      section_index: s.index,
    }));
  }, [doc?.outline, sections]);

  const handleJumpAnchor = useCallback(
    (anchorId: string) => {
      if (!anchorId || !stageRef.current) return;
      const escaped =
        typeof CSS !== "undefined" && typeof CSS.escape === "function"
          ? CSS.escape(anchorId)
          : anchorId;
      const direct = stageRef.current.querySelector(
        `[data-word-id="${escaped}"]`,
      ) as HTMLElement | null;
      if (direct) {
        direct.scrollIntoView({ behavior: "smooth", block: "start" });
        return;
      }
      const matchItem = outlineItems.find((item) => item.id === anchorId);
      if (matchItem) {
        setPendingAnchorId(anchorId);
        scrollToSection(matchItem.section_index + 1);
      }
    },
    [outlineItems, scrollToSection],
  );

  // Track active page / section while scrolling using rAF + binary search
  const handleStageScroll = useCallback(() => {
    if (scrollRafRef.current !== null) return;
    scrollRafRef.current = window.requestAnimationFrame(() => {
      scrollRafRef.current = null;
      const container = stageRef.current;
      if (!container) return;
      const topThreshold = container.getBoundingClientRect().top + 80;
      if (viewMode === "paper" && paperPages.length > 0) {
        let lo = 0;
        let hi = paperPages.length - 1;
        let currentIdx = 0;
        while (lo <= hi) {
          const mid = (lo + hi) >> 1;
          const el = pageRefs.current[paperPages[mid].pageNumber];
          if (!el) {
            lo = mid + 1;
            continue;
          }
          if (el.getBoundingClientRect().top <= topThreshold) {
            currentIdx = mid;
            lo = mid + 1;
          } else {
            hi = mid - 1;
          }
        }
        const currentP = paperPages[currentIdx]?.pageNumber ?? 1;
        setActivePage((prev) => (prev === currentP ? prev : currentP));
        const matchedSec = paperPages[currentIdx]?.sectionNumber;
        if (matchedSec) {
          setActiveSection((prev) => (prev === matchedSec ? prev : matchedSec));
        }
        return;
      }
      if (totalSections <= 1) return;
      let lo = 1;
      let hi = totalSections;
      let current = 1;
      while (lo <= hi) {
        const mid = (lo + hi) >> 1;
        const el = sectionRefs.current[mid];
        if (!el) {
          lo = mid + 1;
          continue;
        }
        if (el.getBoundingClientRect().top <= topThreshold) {
          current = mid;
          lo = mid + 1;
        } else {
          hi = mid - 1;
        }
      }
      setActiveSection((prev) => (prev === current ? prev : current));
    });
  }, [totalSections, viewMode, paperPages]);

  useEffect(() => {
    return () => {
      if (scrollRafRef.current !== null) {
        window.cancelAnimationFrame(scrollRafRef.current);
      }
    };
  }, []);

  const handlePageRef = useCallback(
    (pageNumber: number, el: HTMLDivElement | null) => {
      pageRefs.current[pageNumber] = el;
    },
    [],
  );

  const handleSectionRef = useCallback(
    (sectionNumber: number, el: HTMLElement | null) => {
      sectionRefs.current[sectionNumber] = el;
    },
    [],
  );

  const handleOpenNotes = useCallback(() => setNotesOpen(true), []);

  const toggleFullscreen = useCallback(() => {
    const root = containerRef.current;
    if (!root) return;
    if (document.fullscreenElement === root) {
      void document.exitFullscreen?.().catch(() => setIsFullscreen(false));
      return;
    }
    if (typeof root.requestFullscreen === "function") {
      void root.requestFullscreen().catch(() => setIsFullscreen((v) => !v));
    } else {
      setIsFullscreen((v) => !v);
    }
  }, []);

  // Keyboard shortcuts
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.isContentEditable)
      ) {
        return;
      }
      if ((e.ctrlKey || e.metaKey) && e.key === "=") {
        e.preventDefault();
        setZoom((z) => Math.min(2.4, Number((z + 0.15).toFixed(2))));
      } else if ((e.ctrlKey || e.metaKey) && e.key === "-") {
        e.preventDefault();
        setZoom((z) => Math.max(0.5, Number((z - 0.15).toFixed(2))));
      } else if (e.key === "Escape" && isFullscreen) {
        void document.exitFullscreen?.();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [isFullscreen]);

  const footnoteEntries = useMemo(
    () => Object.entries(doc?.footnotes ?? {}),
    [doc?.footnotes],
  );
  const endnoteEntries = useMemo(
    () => Object.entries(doc?.endnotes ?? {}),
    [doc?.endnotes],
  );
  const hasNotes = footnoteEntries.length > 0 || endnoteEntries.length > 0;

  // Sheet geometry calculation
  const pageWidthPt = doc?.page.width_pt && doc.page.width_pt > 72 ? doc.page.width_pt : 595.35;
  const pageHeightPt = doc?.page.height_pt && doc.page.height_pt > 72 ? doc.page.height_pt : 842;
  const padTopPt = doc?.page.margin_top_pt ?? 56.7;
  const padRightPt = doc?.page.margin_right_pt ?? 56.7;
  const padBottomPt = doc?.page.margin_bottom_pt ?? 56.7;
  const padLeftPt = doc?.page.margin_left_pt ?? 72;
  const contentWidthPt =
    doc?.page.content_width_pt && doc.page.content_width_pt > 72
      ? doc.page.content_width_pt
      : Math.max(120, pageWidthPt - padLeftPt - padRightPt);
  const bodySizePt = doc?.page.body_size_pt && doc.page.body_size_pt > 0 ? doc.page.body_size_pt : 11;

  const pageWidthPx = pageWidthPt * PT_TO_PX;
  const horizontalMarginPx = stageWidth < 640 ? 20 : 64;
  const fitScale = useMemo(() => {
    if (viewMode !== "paper") return 1;
    const avail = Math.max(240, stageWidth - horizontalMarginPx);
    return Math.min(1, avail / pageWidthPx);
  }, [viewMode, stageWidth, horizontalMarginPx, pageWidthPx]);

  const effectiveScale = viewMode === "paper" ? fitScale * zoom : zoom;

  const matchLayout = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    const pageOffsets = new Map<number, number>();
    const pageCounts = new Map<number, number>();
    const sectionOffsets = new Map<number, number>();
    const sectionCounts = new Map<number, number>();
    if (!q) {
      return { pageOffsets, pageCounts, sectionOffsets, sectionCounts };
    }
    if (viewMode === "paper") {
      let running = 0;
      for (const p of paperPages) {
        pageOffsets.set(p.pageNumber, running);
        const cnt = countBlockMatches(p.blocks, q);
        pageCounts.set(p.pageNumber, cnt);
        running += cnt;
      }
    } else {
      let running = 0;
      for (const s of sections) {
        sectionOffsets.set(s.index, running);
        const cnt = countBlockMatches(s.blocks, q);
        sectionCounts.set(s.index, cnt);
        running += cnt;
      }
    }
    return { pageOffsets, pageCounts, sectionOffsets, sectionCounts };
  }, [searchQuery, viewMode, paperPages, sections]);

  const trimmedSearchQuery = searchQuery.trim();

  if (isLoading) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-3 p-8 opacity-75">
        <span className="loading loading-spinner loading-lg text-primary" />
        <p className="text-sm">
          {t("reader.word_loading", "Loading Word document...")}
        </p>
      </div>
    );
  }

  if (error || !doc) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-2 p-8 text-center">
        <p className="text-error font-medium">
          {t("reader.word_load_error", "Unable to display this Word document.")}
        </p>
        {error instanceof Error && (
          <p className="text-xs opacity-70 max-w-md">{error.message}</p>
        )}
      </div>
    );
  }

  const normalizedDoc: WordDocument = doc;
  const totalPagesText = String(paperPages.length);

  return (
    <div
      ref={containerRef}
      data-testid="word-reader"
      className="flex-1 min-h-0 flex flex-col overflow-hidden select-text"
      style={{ backgroundColor: palette.deskBg, color: palette.text }}
    >
      <WordToolbar
        t={t}
        doc={normalizedDoc}
        activeSection={viewMode === "paper" ? activePage : activeSection}
        totalSections={viewMode === "paper" ? paperPages.length || 1 : totalSections || 1}
        viewMode={viewMode}
        useOriginalPaper={useOriginalPaper}
        zoom={zoom}
        fitScale={fitScale}
        outlineOpen={outlineOpen}
        notesOpen={notesOpen}
        isFullscreen={isFullscreen}
        hasNotes={hasNotes}
        searchQuery={searchQuery}
        searchMatchIndex={searchMatchIndex}
        searchMatchCount={searchMatchSections.length}
        onToggleOutline={() => setOutlineOpen((v) => !v)}
        onToggleNotes={() => setNotesOpen((v) => !v)}
        onTogglePaperMode={() => setUseOriginalPaper((v) => !v)}
        onPrevSection={() =>
          viewMode === "paper"
            ? scrollToPage(activePage - 1)
            : scrollToSection(activeSection - 1)
        }
        onNextSection={() =>
          viewMode === "paper"
            ? scrollToPage(activePage + 1)
            : scrollToSection(activeSection + 1)
        }
        onSelectSection={(n) =>
          viewMode === "paper" ? scrollToPage(n) : scrollToSection(n)
        }
        onChangeViewMode={setViewMode}
        onSearchQueryChange={setSearchQuery}
        onSearchPrev={() =>
          setSearchMatchIndex((i) =>
            searchMatchSections.length > 0
              ? (i - 1 + searchMatchSections.length) % searchMatchSections.length
              : 0,
          )
        }
        onSearchNext={() =>
          setSearchMatchIndex((i) =>
            searchMatchSections.length > 0
              ? (i + 1) % searchMatchSections.length
              : 0,
          )
        }
        onZoomIn={() =>
          setZoom((z) => Math.min(2.4, Number((z + 0.15).toFixed(2))))
        }
        onZoomOut={() =>
          setZoom((z) => Math.max(0.5, Number((z - 0.15).toFixed(2))))
        }
        onZoomFit={() => setZoom(1)}
        onToggleFullscreen={toggleFullscreen}
      />

      <div className="flex-1 min-h-0 flex relative overflow-hidden">
        {/* Outline drawer / sidebar */}
        {outlineOpen && (
          <aside
            data-testid="word-outline-panel"
            className="w-64 sm:w-72 shrink-0 border-r border-(--reader-ui-border) bg-(--reader-ui-surface) text-(--reader-ui-text) flex flex-col z-20 absolute inset-y-0 left-0 lg:static shadow-xl lg:shadow-none min-h-0"
          >
            <div className="flex items-center justify-between gap-2 px-3 py-2 border-b border-(--reader-ui-border) shrink-0">
              <span
                title={title || doc.metadata.title || undefined}
                className="font-semibold text-xs uppercase tracking-wider opacity-75 truncate min-w-0 flex-1"
              >
                {t("reader.word_outline", "Outline")}
              </span>
              <button
                type="button"
                onClick={() => setOutlineOpen(false)}
                aria-label={t("common.close", "Close")}
                className="btn btn-ghost btn-xs btn-square shrink-0"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <nav className="flex-1 overflow-y-auto p-2 space-y-0.5 text-xs">
              {outlineItems.map((item, idx) => {
                const targetSec = item.section_index + 1;
                const isActive = targetSec === activeSection;
                return (
                  <button
                    key={`${item.id || "sec"}-${idx}`}
                    type="button"
                    onClick={() => {
                      if (item.id) {
                        setPendingAnchorId(item.id);
                      }
                      scrollToSection(targetSec);
                      if (window.innerWidth < 1024) setOutlineOpen(false);
                    }}
                    style={{
                      paddingLeft: `${Math.max(0, Math.min(4, (item.level || 1) - 1)) * 12 + 8}px`,
                    }}
                    className={`w-full text-left py-1.5 pr-2 rounded-md transition-colors truncate block ${
                      isActive
                        ? "bg-primary/15 text-primary font-semibold"
                        : "hover:bg-(--reader-ui-soft) opacity-85"
                    }`}
                  >
                    {item.title}
                  </button>
                );
              })}
            </nav>
          </aside>
        )}

        {/* Main document stage */}
        <div
          ref={stageRef}
          data-testid="word-stage"
          data-tts-scroll-viewport="true"
          onScroll={handleStageScroll}
          onTouchStart={(e) => {
            if (e.touches.length === 2) {
              const dist = Math.hypot(
                e.touches[0].clientX - e.touches[1].clientX,
                e.touches[0].clientY - e.touches[1].clientY,
              );
              pinchRef.current = { dist: Math.max(1, dist), startZoom: zoom };
            }
          }}
          onTouchMove={(e) => {
            if (!pinchRef.current || e.touches.length !== 2) return;
            const dist = Math.hypot(
              e.touches[0].clientX - e.touches[1].clientX,
              e.touches[0].clientY - e.touches[1].clientY,
            );
            const next = Math.max(
              0.5,
              Math.min(
                2.4,
                Number(
                  (pinchRef.current.startZoom * (dist / pinchRef.current.dist)).toFixed(2),
                ),
              ),
            );
            setZoom(next);
          }}
          onTouchEnd={(e) => {
            if (e.touches.length < 2) pinchRef.current = null;
          }}
          className="flex-1 min-h-0 overflow-auto py-3 sm:py-6 px-2 sm:px-6"
        >
          <div className="flex flex-col items-center gap-4 sm:gap-6 mx-auto">
            {sections.map((sec) => {
              const secNumber = sec.index + 1;
              if (viewMode === "flow") {
                const secOffset = matchLayout.sectionOffsets.get(sec.index) ?? 0;
                const secCnt = matchLayout.sectionCounts.get(sec.index) ?? 0;
                const secActiveMatch =
                  trimmedSearchQuery &&
                  searchMatchIndex >= secOffset &&
                  searchMatchIndex < secOffset + secCnt
                    ? searchMatchIndex
                    : -1;
                return (
                  <WordFlowSection
                    key={sec.index}
                    sectionNumber={secNumber}
                    sectionIndex={sec.index}
                    blocks={sec.blocks}
                    contentWidthPt={contentWidthPt}
                    bodySizePt={bodySizePt}
                    bodyFamily={doc.page.body_family}
                    zoom={zoom}
                    palette={palette}
                    searchQuery={searchQuery}
                    activeMatchIndex={secActiveMatch}
                    matchStartOffset={secOffset}
                    onSectionRef={handleSectionRef}
                    onJumpAnchor={handleJumpAnchor}
                    onImageClick={onImageClick}
                    onOpenNotes={handleOpenNotes}
                  />
                );
              }

              const pages = paperPages.filter((p) => p.sectionNumber === secNumber);
              return (
                <div
                  key={sec.index}
                  ref={(el) => {
                    sectionRefs.current[secNumber] = el;
                  }}
                  data-testid={`word-section-${secNumber}`}
                  className="flex flex-col items-center gap-4 sm:gap-6"
                >
                  {pages.map((pageItem) => {
                    const pIdx = pageItem.pageIndexInSection;
                    const pOffset =
                      matchLayout.pageOffsets.get(pageItem.pageNumber) ?? 0;
                    const pCnt =
                      matchLayout.pageCounts.get(pageItem.pageNumber) ?? 0;
                    const pageActiveMatch =
                      trimmedSearchQuery &&
                      searchMatchIndex >= pOffset &&
                      searchMatchIndex < pOffset + pCnt
                        ? searchMatchIndex
                        : -1;
                    return (
                      <WordPaperSheet
                        key={pageItem.pageNumber}
                        pageNumber={pageItem.pageNumber}
                        sectionNumber={secNumber}
                        sectionIndex={sec.index}
                        pageIndexInSection={pIdx}
                        isLastInSection={pIdx === pages.length - 1}
                        isMultiPageInSection={pages.length > 1}
                        blocks={pageItem.blocks}
                        headers={doc.headers}
                        footerBlocks={pageItem.footerBlocks}
                        printedPage={pageItem.printedPage || ""}
                        totalPagesText={totalPagesText}
                        pageWidthPt={pageWidthPt}
                        pageHeightPt={pageHeightPt}
                        padTopPt={padTopPt}
                        padRightPt={padRightPt}
                        padBottomPt={padBottomPt}
                        padLeftPt={padLeftPt}
                        contentWidthPt={contentWidthPt}
                        bodySizePt={bodySizePt}
                        bodyFamily={doc.page.body_family}
                        effectiveScale={effectiveScale}
                        palette={palette}
                        searchQuery={searchQuery}
                        activeMatchIndex={pageActiveMatch}
                        matchStartOffset={pOffset}
                        onPageRef={handlePageRef}
                        onJumpAnchor={handleJumpAnchor}
                        onImageClick={onImageClick}
                        onOpenNotes={handleOpenNotes}
                      />
                    );
                  })}
                </div>
              );
            })}
          </div>

          {totalSections > 1 && (
            <div className="flex items-center justify-center gap-3 pt-5 pb-3">
              <button
                type="button"
                disabled={activeSection <= 1}
                onClick={() => scrollToSection(activeSection - 1)}
                className="btn btn-sm btn-outline gap-1"
              >
                <ChevronLeft className="w-4 h-4" />
                {t("reader.word_prev_section", "Previous section")}
              </button>
              <button
                type="button"
                disabled={activeSection >= totalSections}
                onClick={() => scrollToSection(activeSection + 1)}
                className="btn btn-sm btn-primary gap-1"
              >
                {t("reader.word_next_section", "Next section")}
                <ChevronRight className="w-4 h-4" />
              </button>
            </div>
          )}
        </div>

        {/* Footnotes & Endnotes drawer */}
        {notesOpen && hasNotes && (
          <aside
            data-testid="word-notes-panel"
            className="w-72 sm:w-80 shrink-0 border-l border-(--reader-ui-border) bg-(--reader-ui-surface) text-(--reader-ui-text) flex flex-col z-20 absolute inset-y-0 right-0 lg:static shadow-xl lg:shadow-none"
          >
            <div className="flex items-center justify-between px-3 py-2 border-b border-(--reader-ui-border)">
              <span className="font-semibold text-xs uppercase tracking-wider opacity-75">
                {t("reader.word_notes", "Notes")}
              </span>
              <button
                type="button"
                onClick={() => setNotesOpen(false)}
                aria-label={t("common.close", "Close")}
                className="btn btn-ghost btn-xs btn-square"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto p-3 space-y-4 text-xs">
              {footnoteEntries.length > 0 && (
                <div>
                  <h4 className="font-semibold mb-2 opacity-80">
                    {t("reader.word_footnotes", "Footnotes")}
                  </h4>
                  <div className="space-y-2">
                    {footnoteEntries.map(([id, blks]) => (
                      <div
                        key={`fn-${id}`}
                        className="p-2 rounded bg-(--reader-ui-soft)"
                      >
                        <span className="font-bold mr-1">[{id}]</span>
                        <WordBlockView
                          blocks={blks}
                          sectionIndex={0}
                          contentWidthPt={220}
                          bodySizePt={10}
                          viewMode="flow"
                          palette={palette}
                          searchQuery=""
                          activeMatchIndex={-1}
                          onJumpAnchor={handleJumpAnchor}
                        />
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {endnoteEntries.length > 0 && (
                <div>
                  <h4 className="font-semibold mb-2 opacity-80">
                    {t("reader.word_endnotes", "Endnotes")}
                  </h4>
                  <div className="space-y-2">
                    {endnoteEntries.map(([id, blks]) => (
                      <div
                        key={`en-${id}`}
                        className="p-2 rounded bg-(--reader-ui-soft)"
                      >
                        <span className="font-bold mr-1">[{id}]</span>
                        <WordBlockView
                          blocks={blks}
                          sectionIndex={0}
                          contentWidthPt={220}
                          bodySizePt={10}
                          viewMode="flow"
                          palette={palette}
                          searchQuery=""
                          activeMatchIndex={-1}
                          onJumpAnchor={handleJumpAnchor}
                        />
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </aside>
        )}
      </div>
    </div>
  );
};

export const WordReader = React.memo(WordReaderInner);
