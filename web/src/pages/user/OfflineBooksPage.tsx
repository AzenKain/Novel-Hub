import { TopNav } from "@/components/common/TopNav";
import { getMediaUrl } from "@/config/api";
import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import { offlineStore, type OfflineBook } from "@/lib/offlineStore";
import { useLibraryStore } from "@/stores";
import {
  ArrowLeft,
  BookOpen,
  CloudDownload,
  CloudOff,
  Search,
  Trash2,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { useShallow } from "zustand/react/shallow";

const formatBytes = (bytes: number) => {
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(0)} KB`;
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`;
};

export const OfflineBooksPage: React.FC = () => {
  const { t } = useTranslation();
  useDocumentTitle(t("offline.title", "Offline Books"));
  const [books, setBooks] = useState<OfflineBook[]>([]);
  const [coverMap, setCoverMap] = useState<Record<string, string>>({});
  const coverUrlsRef = useRef<string[]>([]);
  const [usage, setUsage] = useState<{ usage: number; quota: number } | null>(
    null,
  );

  const { search, setSearch } = useLibraryStore(
    useShallow((state) => ({
      search: state.search,
      setSearch: state.setSearch,
    })),
  );

  const refresh = useCallback(() => {
    void offlineStore
      .listBooks()
      .then(async (list) => {
        setBooks(list);
        const entries = await Promise.all(
          list.map(async (entry) => {
            try {
              const blob = await offlineStore.getBlob(entry.book.id, "cover");
              if (blob) {
                return [entry.book.id, URL.createObjectURL(blob)] as const;
              }
            } catch {
              // ignore
            }
            return null;
          }),
        );
        coverUrlsRef.current.forEach((url) => URL.revokeObjectURL(url));
        const newMap: Record<string, string> = {};
        const nextUrls: string[] = [];
        for (const pair of entries) {
          if (pair) {
            newMap[pair[0]] = pair[1];
            nextUrls.push(pair[1]);
          }
        }
        coverUrlsRef.current = nextUrls;
        setCoverMap(newMap);
      })
      .catch(() => setBooks([]));
    void offlineStore
      .usage()
      .then(setUsage)
      .catch(() => setUsage(null));
  }, []);

  useEffect(() => {
    refresh();
    return () => {
      coverUrlsRef.current.forEach((url) => URL.revokeObjectURL(url));
      coverUrlsRef.current = [];
    };
  }, [refresh]);

  const indexedBooks = useMemo(
    () =>
      books.map((entry) => {
        const parts: string[] = [
          entry.book.title || "",
          entry.book.author_name || "",
          entry.book.description || "",
        ];
        if (entry.book.metadata_json) {
          try {
            const meta = JSON.parse(entry.book.metadata_json);
            if (meta.series) parts.push(String(meta.series));
            if (meta.publisher) parts.push(String(meta.publisher));
            if (Array.isArray(meta.publishers)) parts.push(...meta.publishers);
            if (Array.isArray(meta.creators)) parts.push(...meta.creators);
            if (Array.isArray(meta.subject)) parts.push(...meta.subject);
          } catch {
            // ignore invalid json
          }
        }
        return {
          entry,
          searchText: parts.join(" ").toLowerCase(),
        };
      }),
    [books],
  );

  const filteredBooks = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return books;
    return indexedBooks
      .filter((item) => item.searchText.includes(q))
      .map((item) => item.entry);
  }, [books, indexedBooks, search]);

  return (
    <div className="bg-base-200/40 min-h-screen flex flex-col font-sans">
      <TopNav showSidebarToggle={false} />

      <main
        id="main-content"
        className="flex-1 container mx-auto p-4 sm:p-6 lg:p-8 max-w-[1700px] w-full flex flex-col gap-6"
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2 sm:gap-3">
            <Link
              to="/"
              className="btn btn-ghost btn-sm btn-square sm:w-auto sm:px-3 gap-1.5 text-primary -ml-2 sm:-ml-2.5 shrink-0"
              aria-label={t("library.back_to_library", "Back to Library")}
              title={t("library.back_to_library", "Back to Library")}
            >
              <ArrowLeft className="h-4 w-4" />
              <span className="hidden sm:inline whitespace-nowrap">
                {t("library.back_to_library", "Back to Library")}
              </span>
            </Link>
            <div className="h-5 sm:h-6 w-px bg-base-300 shrink-0" />
            <div className="flex flex-col sm:flex-row sm:items-baseline gap-1 sm:gap-3">
              <h1 className="flex items-center gap-2 text-lg sm:text-xl font-black text-base-content">
                <CloudDownload className="h-5 w-5 text-primary shrink-0" />
                <span>{t("offline.title", "Offline Books")}</span>
              </h1>
              {usage && (
                <span className="text-xs text-base-content/60 font-medium">
                  (
                  {t("offline.usage", {
                    used: formatBytes(usage.usage),
                    quota: formatBytes(usage.quota),
                  })}
                  )
                </span>
              )}
            </div>
          </div>
        </div>

        {books.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 py-20 rounded-2xl border border-dashed border-base-300 bg-base-100 shadow-2xs text-center">
            <div className="grid h-16 w-16 place-items-center rounded-2xl bg-base-200 text-base-content/40">
              <CloudOff className="w-8 h-8" />
            </div>
            <div>
              <p className="font-bold text-base text-base-content/80">
                {t("offline.empty", "No offline books saved yet")}
              </p>
              <p className="text-xs text-base-content/50 mt-1">
                {t(
                  "offline.empty_hint",
                  "Books you save for offline reading will appear here.",
                )}
              </p>
            </div>
          </div>
        ) : filteredBooks.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 py-20 rounded-2xl border border-dashed border-base-300 bg-base-100 shadow-2xs text-center">
            <div className="grid h-16 w-16 place-items-center rounded-2xl bg-base-200 text-base-content/40">
              <Search className="w-8 h-8" />
            </div>
            <div>
              <p className="font-bold text-base text-base-content/80">
                {t("offline.no_match", "No matching offline books found")}
              </p>
              <p className="text-xs text-base-content/50 mt-1">
                {t(
                  "offline.no_match_hint",
                  "Try searching for a different title, author, or tag.",
                )}
              </p>
              <button
                type="button"
                onClick={() => setSearch("")}
                className="btn btn-ghost btn-xs text-primary mt-3"
              >
                {t("common.clear_search", "Clear search")}
              </button>
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 2xl:grid-cols-5 3xl:grid-cols-6 gap-4">
            {filteredBooks.map((entry) => {
              const coverUrl =
                coverMap[entry.book.id] ||
                (entry.book.cover_url
                  ? getMediaUrl(entry.book.cover_url)
                  : null);
              return (
                <div
                  key={entry.book.id}
                  className="group relative flex items-center justify-between gap-3.5 p-3 rounded-2xl border border-base-200 bg-base-100 shadow-2xs hover:shadow-md hover:border-primary/40 transition-all"
                >
                  <Link
                    to={`/offline/reader/${entry.book.id}`}
                    className="min-w-0 flex items-center gap-3.5 flex-1"
                  >
                    <div className="relative aspect-[3/4.2] w-14 shrink-0 rounded-xl overflow-hidden bg-base-200 border border-base-200 shadow-2xs">
                      {coverUrl ? (
                        <img
                          src={coverUrl}
                          alt={entry.book.title}
                          width={56}
                          height={78}
                          loading="lazy"
                          decoding="async"
                          className="w-full h-full object-cover transition-transform duration-200 group-hover:scale-105"
                        />
                      ) : (
                        <div className="grid w-full h-full place-items-center bg-primary/10 text-primary">
                          <BookOpen className="w-6 h-6" />
                        </div>
                      )}
                    </div>
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-bold text-base-content group-hover:text-primary transition-colors truncate">
                        {entry.book.title}
                      </p>
                      {entry.book.author_name && (
                        <p className="text-xs text-base-content/60 truncate mt-0.5">
                          {entry.book.author_name}
                        </p>
                      )}
                      <p className="text-[11px] font-medium text-base-content/45 mt-1">
                        {t("offline.saved_at", {
                          date: new Date(entry.savedAt).toLocaleDateString(),
                        })}
                        {" · "}
                        {t("offline.chapter_count", {
                          count: entry.chapters.length,
                        })}
                      </p>
                    </div>
                  </Link>
                  <button
                    type="button"
                    className="btn btn-sm btn-ghost btn-square text-error hover:bg-error/10 rounded-xl"
                    onClick={() =>
                      void offlineStore.deleteBook(entry.book.id).then(refresh)
                    }
                    aria-label={t("offline.remove", "Remove")}
                    title={t("offline.remove", "Remove")}
                  >
                    <Trash2 className="w-4 h-4" aria-hidden="true" />
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </main>
    </div>
  );
};
