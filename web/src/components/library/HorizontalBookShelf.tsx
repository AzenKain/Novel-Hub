import React, { useRef, useEffect, useState, useCallback } from "react";
import { ChevronRight, ChevronLeft } from "lucide-react";
import { useTranslation } from "react-i18next";
import { BookCard } from "@/components/ui/BookCard";
import type { Book } from "@/types";

interface HorizontalBookShelfProps {
  books: Book[];
  onBookClick: (book: Book) => void;
  title?: React.ReactNode;
  subtitle?: React.ReactNode;
  icon?: React.ReactNode;
  headerActions?: React.ReactNode;
  onViewAll?: () => void;
  viewAllText?: string;
  emptyMessage?: string;
  itemWidthClass?: string;
  className?: string;
  noCard?: boolean;
  priority?: boolean;
}

export const HorizontalBookShelf: React.FC<HorizontalBookShelfProps> = React.memo(({
  books,
  onBookClick,
  title,
  subtitle,
  icon,
  headerActions,
  onViewAll,
  viewAllText,
  emptyMessage,
  itemWidthClass = "w-36 sm:w-44",
  className = "",
  noCard = false,
  priority = false,
}) => {
  const { t } = useTranslation();
  const containerRef = useRef<HTMLDivElement>(null);
  const isDraggingRef = useRef(false);
  const isDownRef = useRef(false);
  const startXRef = useRef(0);
  const scrollLeftRef = useRef(0);
  const lastXRef = useRef(0);
  const lastTimeRef = useRef(0);
  const velocityRef = useRef(0);
  const animIdRef = useRef<number | null>(null);
  const scrollRafRef = useRef<number | null>(null);

  const [canScrollLeft, setCanScrollLeft] = useState(false);
  const [canScrollRight, setCanScrollRight] = useState(false);

  const updateScrollButtons = useCallback(() => {
    const el = containerRef.current;
    if (!el) return;
    const nextLeft = el.scrollLeft > 10;
    const nextRight = el.scrollLeft < el.scrollWidth - el.clientWidth - 10;
    setCanScrollLeft((prev) => (prev === nextLeft ? prev : nextLeft));
    setCanScrollRight((prev) => (prev === nextRight ? prev : nextRight));
  }, []);

  const scheduleScrollButtonsUpdate = useCallback(() => {
    if (scrollRafRef.current !== null) return;
    scrollRafRef.current = requestAnimationFrame(() => {
      scrollRafRef.current = null;
      updateScrollButtons();
    });
  }, [updateScrollButtons]);

  useEffect(() => {
    updateScrollButtons();
  }, [books, updateScrollButtons]);

  const stopInertia = () => {
    if (animIdRef.current !== null) {
      cancelAnimationFrame(animIdRef.current);
      animIdRef.current = null;
    }
  };

  const scrollByAmount = (offset: number) => {
    if (containerRef.current) {
      containerRef.current.scrollBy({
        left: offset,
        behavior: "smooth",
      });
      setTimeout(updateScrollButtons, 350);
    }
  };

  const handleMouseDown = (e: React.MouseEvent) => {
    const el = containerRef.current;
    if (!el) return;
    if (e.button !== 0) return;

    stopInertia();
    isDownRef.current = true;
    isDraggingRef.current = false;
    startXRef.current = e.pageX;
    scrollLeftRef.current = el.scrollLeft;
    lastXRef.current = e.pageX;
    lastTimeRef.current = performance.now();
    velocityRef.current = 0;

    const onMouseMove = (moveEvent: MouseEvent) => {
      const track = containerRef.current;
      if (!isDownRef.current || !track) return;
      const currentX = moveEvent.pageX;
      const deltaX = currentX - startXRef.current;

      if (!isDraggingRef.current) {
        if (Math.abs(deltaX) <= 8) return;
        isDraggingRef.current = true;
        track.style.scrollBehavior = "auto";
        track.style.scrollSnapType = "none";
        track.classList.add("cursor-grabbing");
        track.classList.remove("cursor-grab");
      }

      const now = performance.now();
      const dt = Math.max(now - lastTimeRef.current, 1);
      const dx = currentX - lastXRef.current;
      velocityRef.current = dx / dt;

      lastXRef.current = currentX;
      lastTimeRef.current = now;

      track.scrollLeft = scrollLeftRef.current - deltaX;
      scheduleScrollButtonsUpdate();
    };

    const onMouseUp = () => {
      isDownRef.current = false;
      window.removeEventListener("mousemove", onMouseMove);
      window.removeEventListener("mouseup", onMouseUp);

      if (!isDraggingRef.current) return;

      const trackEl = containerRef.current;
      if (trackEl) {
        trackEl.classList.remove("cursor-grabbing");
        trackEl.classList.add("cursor-grab");

        let velocity = velocityRef.current * 16;
        if (Math.abs(velocity) > 1.2) {
          const stepInertia = () => {
            const track = containerRef.current;
            if (!track) return;
            track.scrollLeft -= velocity;
            velocity *= 0.94;

            if (Math.abs(velocity) > 0.3) {
              animIdRef.current = requestAnimationFrame(stepInertia);
            } else {
              track.style.scrollBehavior = "";
              track.style.scrollSnapType = "";
              animIdRef.current = null;
              updateScrollButtons();
            }
          };
          animIdRef.current = requestAnimationFrame(stepInertia);
        } else {
          trackEl.style.scrollBehavior = "";
          trackEl.style.scrollSnapType = "";
          updateScrollButtons();
        }
      }

      setTimeout(() => {
        isDraggingRef.current = false;
      }, 60);
    };

    window.addEventListener("mousemove", onMouseMove, { passive: true });
    window.addEventListener("mouseup", onMouseUp);
  };

  useEffect(() => {
    return () => {
      stopInertia();
      if (scrollRafRef.current !== null) {
        cancelAnimationFrame(scrollRafRef.current);
      }
    };
  }, []);

  const handleBookClick = useCallback(
    (book: Book) => {
      if (isDraggingRef.current) return;
      onBookClick(book);
    },
    [onBookClick],
  );

  const content = (
    <>
      {title && (
        <div className="mb-2.5 sm:mb-4 flex items-center justify-between gap-2.5 sm:gap-3">
          <div className="flex items-center gap-2.5 sm:gap-3 min-w-0">
            {icon}
            <div className="min-w-0">
              <h3 className="text-base sm:text-lg font-black truncate">
                {title}
              </h3>
              {subtitle && (
                <p className="text-xs sm:text-sm text-base-content/65 truncate">
                  {subtitle}
                </p>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2 sm:gap-3 shrink-0">
            {headerActions}
            {onViewAll && (
              <button
                type="button"
                onClick={onViewAll}
                className="btn btn-ghost btn-xs text-xs font-bold text-primary hover:bg-primary/10 gap-1 rounded-lg cursor-pointer transition-colors"
              >
                <span>{viewAllText || t("common.view_all", "View All")}</span>
                <ChevronRight className="w-3.5 h-3.5" aria-hidden="true" />
              </button>
            )}
          </div>
        </div>
      )}

      {!title && headerActions && (
        <div className="flex items-center justify-end gap-1 mb-2">
          {headerActions}
        </div>
      )}

      {!books || books.length === 0 ? (
        emptyMessage ? (
          <div className="rounded-xl border border-dashed border-base-300 bg-base-100 p-6 sm:p-8 text-center text-sm text-base-content/60 shadow-2xs">
            {emptyMessage}
          </div>
        ) : null
      ) : (
        <div className="relative group/shelf">
          {canScrollLeft && (
            <button
              type="button"
              aria-label={t("common.scroll_left", "Scroll left")}
              onClick={() => scrollByAmount(-480)}
              className="hidden sm:flex absolute -left-3 top-1/2 -translate-y-1/2 z-20 w-9 h-9 items-center justify-center rounded-full bg-base-100/90 hover:bg-base-100 border border-base-200/80 shadow-md text-base-content/80 hover:text-primary backdrop-blur-md transition-all duration-200 opacity-0 group-hover/shelf:opacity-100 focus-visible:opacity-100 hover:scale-110 active:scale-95 cursor-pointer"
            >
              <ChevronLeft className="w-5 h-5" aria-hidden="true" />
            </button>
          )}

          {canScrollRight && (
            <button
              type="button"
              aria-label={t("common.scroll_right", "Scroll right")}
              onClick={() => scrollByAmount(480)}
              className="hidden sm:flex absolute -right-3 top-1/2 -translate-y-1/2 z-20 w-9 h-9 items-center justify-center rounded-full bg-base-100/90 hover:bg-base-100 border border-base-200/80 shadow-md text-base-content/80 hover:text-primary backdrop-blur-md transition-all duration-200 opacity-0 group-hover/shelf:opacity-100 focus-visible:opacity-100 hover:scale-110 active:scale-95 cursor-pointer"
            >
              <ChevronRight className="w-5 h-5" aria-hidden="true" />
            </button>
          )}

          <div
            ref={containerRef}
            onScroll={scheduleScrollButtonsUpdate}
            onMouseDown={handleMouseDown}
            onClickCapture={(e) => {
              if (isDraggingRef.current) {
                e.preventDefault();
                e.stopPropagation();
              }
            }}
            onDragStart={(e) => e.preventDefault()}
            className="flex gap-3 sm:gap-4 overflow-x-auto pb-1 scrollbar-none snap-x snap-mandatory items-stretch select-none cursor-grab active:cursor-grabbing -mx-1 px-1"
            style={{ scrollbarWidth: "none", msOverflowStyle: "none" }}
          >
            {books.map((book, idx) => (
              <div
                key={book.id}
                className={`${itemWidthClass} shrink-0 flex flex-col snap-start pointer-events-auto`}
              >
                <BookCard
                  book={book}
                  onClick={handleBookClick}
                  priority={priority && idx < 4}
                />
              </div>
            ))}
          </div>
        </div>
      )}
    </>
  );

  if (title && !noCard) {
    return (
      <section
        className={`rounded-2xl bg-base-100 shadow-sm border border-base-200 p-3 sm:p-5 transition-shadow duration-300 ${className}`}
      >
        {content}
      </section>
    );
  }

  return <div className={`relative ${className}`}>{content}</div>;
});
