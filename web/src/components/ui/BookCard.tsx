import { getMediaUrl } from "@/config/api";
import { parseMetadata } from "@/lib/bookDetail";
import type { BookCardProps } from "@/types";
import React, { useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";

const GRADIENTS = [
  "from-[#e85d83] via-[#4657b8] to-[#182033]",
  "from-[#1f9a94] via-[#5c6de0] to-[#20315f]",
  "from-[#c38a28] via-[#e85d83] to-[#4e4a95]",
  "from-[#7f8bd9] via-[#f08ca7] to-[#213255]",
  "from-[#182033] via-[#4657b8] to-[#1f9a94]",
  "from-[#df6071] via-[#c38a28] to-[#35418d]",
];

export const BookCard: React.FC<BookCardProps> = React.memo(
  ({
    book,
    onClick,
    compact,
    priority = false,
    selected,
    selectionIndex,
    onSelectToggle,
  }) => {
    const { t } = useTranslation();
    const coverSrc = useMemo(
      () =>
        book.cover_url
          ? getMediaUrl(book.cover_url, book.id, book.updated_at)
          : "",
      [book.cover_url, book.id, book.updated_at],
    );
    const imgRef = useRef<HTMLImageElement | null>(null);
    const [imageState, setImageState] = useState<{
      src: string;
      status: "loaded" | "failed";
    } | null>(null);

    // Sync cached/complete images without clobbering an onLoad that fired before effects ran.
    useLayoutEffect(() => {
      const img = imgRef.current;
      setImageState((prev) => {
        if (!coverSrc) return null;
        if (img && img.complete && img.naturalWidth > 0) {
          return prev?.src === coverSrc && prev.status === "loaded"
            ? prev
            : { src: coverSrc, status: "loaded" };
        }
        return prev?.src === coverSrc ? prev : null;
      });
    }, [coverSrc]);

    const charCode = book.id ? book.id.charCodeAt(0) : 0;
    const gradientClass = GRADIENTS[charCode % 6];
    const format = (book.files?.[0]?.format || "BOOK").toUpperCase();

    const meta = useMemo(
      () => (book.metadata_json ? parseMetadata(book.metadata_json) : {}),
      [book.metadata_json],
    );
    const series = meta.series;
    const authorName =
      book.author_name ||
      book.author_id ||
      t("library.unknown_author", "Unknown");

    const imageFailed = Boolean(
      coverSrc && imageState?.src === coverSrc && imageState.status === "failed",
    );
    const imageLoaded = Boolean(
      coverSrc &&
        (priority ||
          (imageState?.src === coverSrc && imageState.status === "loaded")),
    );
    const showCover = Boolean(coverSrc && !imageFailed);

    return (
      <article
        onClick={() => onClick(book)}
        className={`group relative card card-compact bg-base-100 shadow-xs cursor-pointer rounded-xl overflow-hidden transition-all duration-300 ease-[cubic-bezier(0.16,1,0.3,1)] hover:-translate-y-1 hover:shadow-lg hover:shadow-primary/5 active:scale-[0.985] focus-within:ring-2 focus-within:ring-primary/40 h-full flex flex-col justify-between ${
          selected
            ? "border-primary ring-2 ring-primary/20 bg-primary/5"
            : "border border-base-200/80 hover:border-primary/30"
        }`}
      >
        {onSelectToggle && (
          <button
            type="button"
            role="checkbox"
            aria-checked={Boolean(selected)}
            aria-label={t("library.select_book", "Select {{title}}", {
              title: book.title,
            })}
            className="absolute top-2 left-2 z-20 cursor-pointer rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            onClick={(e) => {
              e.stopPropagation();
              onSelectToggle(book);
            }}
          >
            <span
              className={`h-6 min-w-6 rounded-full flex items-center justify-center border-2 shadow-md transition-all select-none ${
                selected
                  ? `bg-primary border-primary text-primary-content scale-100 ${
                      selectionIndex && selectionIndex >= 100
                        ? "px-1.5"
                        : "px-0.5"
                    }`
                  : "bg-base-100/80 backdrop-blur-xs border-base-content/25 text-transparent hover:border-base-content/50 hover:scale-105 w-6"
              }`}
            >
              {selected &&
              typeof selectionIndex === "number" &&
              selectionIndex > 0 ? (
                <span
                  className={`font-black leading-none tabular-nums text-center flex items-center justify-center tracking-tight ${
                    selectionIndex >= 100
                      ? "text-[10px]"
                      : selectionIndex >= 10
                        ? "text-[11px]"
                        : "text-xs"
                  }`}
                >
                  {selectionIndex}
                </span>
              ) : (
                <svg
                  className="w-3.5 h-3.5 stroke-[3.5]"
                  fill="none"
                  viewBox="0 0 24 24"
                  stroke="currentColor"
                  aria-hidden="true"
                >
                  <path
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    d="M4.5 12.75l6 6 9-13.5"
                  />
                </svg>
              )}
            </span>
          </button>
        )}
        <figure
          className={`relative cursor-pointer ${compact ? "aspect-3/4" : "aspect-[3/4.12]"} w-full text-white flex flex-col justify-between ${compact ? "p-2.5" : "p-4"} bg-linear-to-br ${gradientClass} shrink-0 overflow-hidden`}
        >
          {showCover ? (
            <>
              <img
                key={coverSrc}
                ref={imgRef}
                src={coverSrc}
                alt=""
                width={200}
                height={275}
                loading={priority ? "eager" : "lazy"}
                fetchPriority={priority ? "high" : undefined}
                decoding="async"
                draggable={false}
                onLoad={() =>
                  setImageState({ src: coverSrc, status: "loaded" })
                }
                onError={() =>
                  setImageState({ src: coverSrc, status: "failed" })
                }
                className={`absolute inset-0 w-full h-full object-cover transition-all duration-300 ease-[cubic-bezier(0.16,1,0.3,1)] motion-reduce:transition-none group-hover:scale-[1.04] group-hover:brightness-105 select-none pointer-events-none ${
                  imageLoaded ? "opacity-100" : "opacity-0"
                }`}
              />
              <span
                className="absolute inset-0 bg-primary/0 transition-colors duration-200 ease-out group-hover:bg-primary/5 pointer-events-none"
                aria-hidden="true"
              />
            </>
          ) : (
            <>
              <div className="absolute inset-0 bg-black/25 pointer-events-none" />
              <small
                className={`z-10 font-black ${compact ? "text-[8px]" : "text-[10px]"} tracking-wider opacity-90`}
              >
                {t("book.novel_label")}
              </small>
              <strong
                className={`z-10 ${compact ? "text-sm" : "text-lg"} leading-tight line-clamp-3 font-bold`}
                style={{ textShadow: "0 2px 4px rgba(0,0,0,0.5)" }}
              >
                {book.title}
              </strong>
              <small
                className={`z-10 font-black ${compact ? "text-[8px]" : "text-[10px]"} tracking-wider opacity-90 self-end`}
              >
                {format}
              </small>
            </>
          )}
        </figure>
        <div
          className={`static ${compact ? "p-1.5 gap-0.5 min-h-14" : "p-2 gap-1 min-h-19"} flex-1 flex flex-col justify-start`}
        >
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onClick(book);
            }}
            className="text-left cursor-pointer focus-visible:outline-none focus-visible:underline"
          >
            <strong
              className={`${compact ? "text-xs" : "text-base"} line-clamp-2 leading-tight transition-colors duration-150 group-hover:text-primary block`}
              title={book.title}
            >
              {book.title}
            </strong>
          </button>
          <Link
            to={`/?nav=authors&facet=author&name=${encodeURIComponent(authorName)}`}
            className={`relative z-10 cursor-pointer ${compact ? "text-[11px]" : "text-sm"} text-base-content/75 truncate hover:text-primary hover:underline w-fit max-w-full focus-visible:outline-none focus-visible:underline`}
            title={authorName}
            onClick={(e) => e.stopPropagation()}
          >
            {authorName}
          </Link>
          {series && (
            <Link
              to={`/?nav=series&facet=series&name=${encodeURIComponent(series)}`}
              className={`relative z-10 cursor-pointer ${compact ? "text-[11px]" : "text-sm"} text-secondary font-medium truncate hover:underline w-fit max-w-full focus-visible:outline-none focus-visible:underline`}
              title={series}
              onClick={(e) => e.stopPropagation()}
            >
              {series}
            </Link>
          )}
        </div>
      </article>
    );
  },
);
