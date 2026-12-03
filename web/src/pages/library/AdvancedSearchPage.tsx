import React, { useState, useEffect, useMemo, useCallback } from "react";
import { useSearchParams, useNavigate, Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import {
  Search,
  Filter,
  X,
  RotateCcw,
  BookOpen,
  SlidersHorizontal,
  Layers,
  User,
  Building2,
  Globe,
  FileType,
  Sparkles,
  ArrowLeft,
} from "lucide-react";

import { TopNav } from "@/components/common/TopNav";
import { BookGrid, BookGridSkeleton } from "@/components/ui/BookGrid";
import { useBooksQuery } from "@/hooks/useBooksQuery";
import { useAdvancedSearchFacets } from "@/hooks/useAdvancedSearchQueries";
import { useDebounce } from "@/hooks/useDebounce";
import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import type { Book, MetadataCount } from "@/types";

export const AdvancedSearchPage: React.FC = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const [queryInput, setQueryInput] = useState(
    searchParams.get("q") || searchParams.get("search") || "",
  );
  const debouncedQuery = useDebounce(queryInput, 400);
  const [selectedFormat, setSelectedFormat] = useState(
    searchParams.get("format") || "",
  );
  const [selectedSeries, setSelectedSeries] = useState(
    searchParams.get("series") || "",
  );
  const [selectedAuthor, setSelectedAuthor] = useState(
    searchParams.get("author") || "",
  );
  const [selectedPublisher, setSelectedPublisher] = useState(
    searchParams.get("publisher") || "",
  );
  const [selectedLanguage, setSelectedLanguage] = useState(
    searchParams.get("language") || "",
  );
  const [selectedTag, setSelectedTag] = useState(searchParams.get("tag") || "");
  const [selectedSort, setSelectedSort] = useState(
    searchParams.get("sort") || "title_asc",
  );

  const [isFilterPanelOpen, setIsFilterPanelOpen] = useState(true);
  const [showAllFormats, setShowAllFormats] = useState(false);

  useDocumentTitle(t("search.advanced_title", "Advanced Search"));

  const handleBookClick = useCallback(
    (book: Book) => navigate(`/books/${encodeURIComponent(book.id)}`),
    [navigate],
  );

  useEffect(() => {
    setQueryInput(searchParams.get("q") || searchParams.get("search") || "");
    setSelectedFormat(searchParams.get("format") || "");
    setSelectedSeries(searchParams.get("series") || "");
    setSelectedAuthor(searchParams.get("author") || "");
    setSelectedPublisher(searchParams.get("publisher") || "");
    setSelectedLanguage(searchParams.get("language") || "");
    setSelectedTag(searchParams.get("tag") || "");
    setSelectedSort(searchParams.get("sort") || "title_asc");
  }, [searchParams]);

  const updateUrlParams = (updates: Record<string, string>) => {
    const params = new URLSearchParams(searchParams);
    Object.entries(updates).forEach(([key, val]) => {
      if (val) {
        params.set(key, val);
      } else {
        params.delete(key);
      }
    });
    setSearchParams(params, { replace: true });
  };

  const { formats, series, authors, publishers, languages } =
    useAdvancedSearchFacets();

  const apiQueryParams = useMemo(() => {
    const params: Record<string, unknown> = {
      limit: 24,
    };
    if (debouncedQuery.trim()) params.search = debouncedQuery.trim();
    if (selectedFormat) params.chip = selectedFormat;
    if (selectedSeries) {
      params.facet = "series";
      params.facet_id = selectedSeries;
    } else if (selectedAuthor) {
      params.facet = "authors";
      params.facet_id = selectedAuthor;
    } else if (selectedPublisher) {
      params.facet = "publishers";
      params.facet_id = selectedPublisher;
    } else if (selectedLanguage) {
      params.facet = "languages";
      params.facet_id = selectedLanguage;
    } else if (selectedTag) {
      params.facet = "tags";
      params.facet_id = selectedTag;
    }
    return params;
  }, [
    debouncedQuery,
    selectedFormat,
    selectedSeries,
    selectedAuthor,
    selectedPublisher,
    selectedLanguage,
    selectedTag,
  ]);

  const {
    data: searchResultsData,
    isLoading,
    isFetchingNextPage,
    hasNextPage,
    fetchNextPage,
  } = useBooksQuery(apiQueryParams);

  const books = useMemo(() => {
    let allBooks =
      searchResultsData?.pages.flatMap((page) => page.data || []) || [];
    if (selectedFormat) {
      allBooks = allBooks.filter((b) =>
        b.file_path?.toLowerCase().endsWith(`.${selectedFormat.toLowerCase()}`),
      );
    }
    // Client-side sort options if needed
    if (selectedSort === "title_desc") {
      allBooks = [...allBooks].sort((a, b) => b.title.localeCompare(a.title));
    } else if (selectedSort === "title_asc") {
      allBooks = [...allBooks].sort((a, b) => a.title.localeCompare(b.title));
    }
    return allBooks;
  }, [searchResultsData, selectedFormat, selectedSort]);

  const availableFormats = useMemo(() => {
    const fetchedFormats = formats.map((f) => f.name.toLowerCase());
    // Fallback list ensures chips always appear even before API responds
    const defaultFormats = [
      "epub",
      "pdf",
      "mobi",
      "azw3",
      "fb2",
      "cbz",
      "cbr",
      "doc",
      "docx",
      "docm",
      "dotx",
      "dotm",
      "odt",
      "ott",
      "fodt",
      "html",
      "txt",
      "rtf",
      "djvu",
      "chm",
      "mp3",
      "m4b",
      "flac",
      "zip",
      "rar",
      "csv",
      "tex",
      "pptx",
      "pptm",
      "potx",
      "potm",
      "ppsx",
      "ppsm",
      "ppt",
      "pot",
      "pps",
      "odp",
      "otp",
      "fodp",
      "xlsx",
      "xlsm",
      "xlsb",
      "xls",
      "ods",
      "tsv",
      "slk",
    ];
    const set = new Set([...fetchedFormats, ...defaultFormats]);
    return Array.from(set);
  }, [formats]);

  const formatCountMap = useMemo(() => {
    const map = new Map<string, number>();
    for (const f of formats) {
      map.set(f.name.toLowerCase(), f.book_count);
    }
    return map;
  }, [formats]);

  const visibleFormats = useMemo(() => {
    if (showAllFormats) return availableFormats;
    const populated = availableFormats.filter(
      (fmt) => formatCountMap.has(fmt) || fmt === selectedFormat.toLowerCase(),
    );
    if (populated.length >= 10) return populated;
    const result = [...populated];
    for (const fmt of availableFormats) {
      if (result.length >= 10) break;
      if (!result.includes(fmt)) result.push(fmt);
    }
    return result;
  }, [availableFormats, formatCountMap, selectedFormat, showAllFormats]);

  const hasActiveFilters = Boolean(
    debouncedQuery.trim() ||
    selectedFormat ||
    selectedSeries ||
    selectedAuthor ||
    selectedPublisher ||
    selectedLanguage ||
    selectedTag,
  );

  const handleResetFilters = () => {
    setQueryInput("");
    setSelectedFormat("");
    setSelectedSeries("");
    setSelectedAuthor("");
    setSelectedPublisher("");
    setSelectedLanguage("");
    setSelectedTag("");
    setSelectedSort("title_asc");
    setSearchParams({}, { replace: true });
  };

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    updateUrlParams({ q: queryInput.trim() });
  };

  return (
    <div className="min-h-screen bg-base-200/40 flex flex-col font-sans text-base-content">
      <TopNav showSidebarToggle={false} />

      <main
        id="main-content"
        className="flex-1 container mx-auto p-4 sm:p-6 lg:p-8 max-w-[1700px] w-full flex flex-col gap-4 sm:gap-6"
      >
          {/* Page Header — matches PodcastsPage / OfflineBooksPage pattern */}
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
              <h1 className="flex items-center gap-2 text-lg sm:text-xl font-black text-base-content">
                <Sparkles className="h-5 w-5 text-primary shrink-0" />
                <span>{t("search.advanced_title", "Advanced Search")}</span>
                {books.length > 0 && (
                  <span className="badge badge-ghost badge-sm font-semibold">
                    {books.length}
                  </span>
                )}
              </h1>
            </div>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setIsFilterPanelOpen(!isFilterPanelOpen)}
                className={`btn btn-sm sm:btn-md gap-2 rounded-xl transition-all ${
                  isFilterPanelOpen
                    ? "btn-primary"
                    : "btn-outline btn-neutral"
                }`}
              >
                <SlidersHorizontal className="w-4 h-4" />
                <span>{t("search.filters", "Filters")}</span>
                {hasActiveFilters && (
                  <span className="badge badge-xs badge-secondary font-bold">
                    !
                  </span>
                )}
              </button>
              {hasActiveFilters && (
                <button
                  type="button"
                  onClick={handleResetFilters}
                  className="btn btn-ghost btn-sm sm:btn-md text-error hover:bg-error/10 rounded-xl gap-1.5"
                  title={t("search.reset_filters", "Reset Filters")}
                >
                  <RotateCcw className="w-4 h-4" />
                  <span className="hidden sm:inline">
                    {t("search.reset_filters", "Reset")}
                  </span>
                </button>
              )}
            </div>
          </div>

          {/* Search Input — flex row, no absolute overlap */}
          <form onSubmit={handleSearchSubmit} className="flex gap-2 sm:gap-3 w-full">
            <div className="relative flex-1 min-w-0">
              <div className="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none text-base-content/40 z-10">
                <Search className="w-5 h-5" />
              </div>
              <input
                type="text"
                placeholder={t(
                  "search.input_placeholder",
                  "Enter title, author, description, or keyword...",
                )}
                aria-label={t(
                  "search.input_placeholder",
                  "Enter title, author, description, or keyword...",
                )}
                className="input input-bordered input-md w-full pl-12 pr-10 rounded-xl bg-base-100 shadow-2xs font-medium text-sm transition-all"
                value={queryInput}
                onChange={(e) => setQueryInput(e.target.value)}
              />
              {queryInput && (
                <button
                  type="button"
                  onClick={() => {
                    setQueryInput("");
                    updateUrlParams({ q: "" });
                  }}
                  aria-label={t("common.clear", "Clear search")}
                  className="absolute inset-y-0 right-0 pr-3 flex items-center text-base-content/50 hover:text-base-content transition-colors"
                >
                  <X className="w-4 h-4" aria-hidden="true" />
                </button>
              )}
            </div>
            <button
              type="submit"
              className="btn btn-primary btn-md rounded-xl font-bold px-5 shrink-0"
            >
              <Search className="w-4 h-4" />
              <span className="hidden sm:inline">{t("common.search", "Search")}</span>
            </button>
          </form>

          {/* Filter Panel (Collapsible) */}
          {isFilterPanelOpen && (
            <div className="bg-base-100 border border-base-200 shadow-sm rounded-3xl p-5 space-y-5 animate-in fade-in slide-in-from-top-3">
              <div className="flex items-center justify-between border-b border-base-200 pb-3">
                <h2 className="text-sm font-bold uppercase tracking-wider text-base-content/75 flex items-center gap-2">
                  <Filter className="w-4 h-4 text-primary" aria-hidden="true" />
                  {t("search.filter_options", "Refine Results")}
                </h2>
                {hasActiveFilters && (
                  <span className="text-xs text-primary font-medium">
                    {t("search.active_filters_count", "Filters applied")}
                  </span>
                )}
              </div>

              {/* Format Filter Chips */}
              <div className="space-y-2">
                <span className="text-xs font-bold uppercase tracking-wider text-base-content/65 flex items-center gap-1.5">
                  <FileType className="w-3.5 h-3.5" aria-hidden="true" />
                  {t("search.format", "File Format")}
                </span>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedFormat("");
                      updateUrlParams({ format: "" });
                    }}
                    className={`btn btn-xs sm:btn-sm rounded-xl font-semibold transition-all ${
                      !selectedFormat
                        ? "btn-primary"
                        : "btn-ghost bg-base-200/60"
                    }`}
                  >
                    {t("common.all", "All Formats")}
                  </button>
                  {visibleFormats.map((fmt) => {
                    const count = formatCountMap.get(fmt.toLowerCase());
                    return (
                      <button
                        key={fmt}
                        type="button"
                        onClick={() => {
                          const val = selectedFormat === fmt ? "" : fmt;
                          setSelectedFormat(val);
                          updateUrlParams({ format: val });
                        }}
                        className={`btn btn-xs sm:btn-sm rounded-xl font-semibold uppercase transition-all ${
                          selectedFormat === fmt
                            ? "btn-primary shadow-xs"
                            : "btn-ghost bg-base-200/60 hover:bg-base-200"
                        }`}
                      >
                        {fmt} {count !== undefined ? `(${count})` : ""}
                      </button>
                    );
                  })}
                  {availableFormats.length > visibleFormats.length || showAllFormats ? (
                    <button
                      type="button"
                      onClick={() => setShowAllFormats((prev) => !prev)}
                      className="btn btn-xs sm:btn-sm btn-ghost text-primary rounded-xl"
                    >
                      {showAllFormats
                        ? t("common.show_less", "Show less")
                        : t("common.show_all", "Show all ({{count}})", {
                            count: availableFormats.length,
                          })}
                    </button>
                  ) : null}
                </div>
              </div>

              {/* Facet Dropdowns Grid */}
              <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-4 gap-4">
                {/* Series Select */}
                <div className="space-y-1.5">
                  <label
                    htmlFor="adv-series-select"
                    className="text-xs font-bold text-base-content/70 flex items-center gap-1.5"
                  >
                    <Layers className="w-3.5 h-3.5 text-primary" aria-hidden="true" />
                    {t("library.facets.series", "Series")}
                  </label>
                  <select
                    id="adv-series-select"
                    className="select select-bordered select-md w-full rounded-xl bg-base-100 shadow-2xs text-sm font-medium"
                    value={selectedSeries}
                    onChange={(e) => {
                      setSelectedSeries(e.target.value);
                      updateUrlParams({ series: e.target.value });
                    }}
                  >
                    <option value="">
                      {t("search.all_series", "All Series")}
                    </option>
                    {series.map((item: MetadataCount) => (
                      <option key={item.name} value={item.name}>
                        {item.name} ({item.book_count})
                      </option>
                    ))}
                  </select>
                </div>

                {/* Author Select */}
                <div className="space-y-1.5">
                  <label
                    htmlFor="adv-author-select"
                    className="text-xs font-bold text-base-content/70 flex items-center gap-1.5"
                  >
                    <User className="w-3.5 h-3.5 text-primary" aria-hidden="true" />
                    {t("library.facets.authors", "Author")}
                  </label>
                  <select
                    id="adv-author-select"
                    className="select select-bordered select-md w-full rounded-xl bg-base-100 shadow-2xs text-sm font-medium"
                    value={selectedAuthor}
                    onChange={(e) => {
                      setSelectedAuthor(e.target.value);
                      updateUrlParams({ author: e.target.value });
                    }}
                  >
                    <option value="">
                      {t("search.all_authors", "All Authors")}
                    </option>
                    {authors.map((item: MetadataCount) => (
                      <option key={item.name} value={item.name}>
                        {item.name} ({item.book_count})
                      </option>
                    ))}
                  </select>
                </div>

                {/* Publisher Select */}
                <div className="space-y-1.5">
                  <label
                    htmlFor="adv-publisher-select"
                    className="text-xs font-bold text-base-content/70 flex items-center gap-1.5"
                  >
                    <Building2 className="w-3.5 h-3.5 text-primary" aria-hidden="true" />
                    {t("library.facets.publishers", "Publisher")}
                  </label>
                  <select
                    id="adv-publisher-select"
                    className="select select-bordered select-md w-full rounded-xl bg-base-100 shadow-2xs text-sm font-medium"
                    value={selectedPublisher}
                    onChange={(e) => {
                      setSelectedPublisher(e.target.value);
                      updateUrlParams({ publisher: e.target.value });
                    }}
                  >
                    <option value="">
                      {t("search.all_publishers", "All Publishers")}
                    </option>
                    {publishers.map((item: MetadataCount) => (
                      <option key={item.name} value={item.name}>
                        {item.name} ({item.book_count})
                      </option>
                    ))}
                  </select>
                </div>

                {/* Language Select */}
                <div className="space-y-1.5">
                  <label
                    htmlFor="adv-language-select"
                    className="text-xs font-bold text-base-content/70 flex items-center gap-1.5"
                  >
                    <Globe className="w-3.5 h-3.5 text-primary" aria-hidden="true" />
                    {t("library.facets.languages", "Language")}
                  </label>
                  <select
                    id="adv-language-select"
                    className="select select-bordered select-md w-full rounded-xl bg-base-100 shadow-2xs text-sm font-medium"
                    value={selectedLanguage}
                    onChange={(e) => {
                      setSelectedLanguage(e.target.value);
                      updateUrlParams({ language: e.target.value });
                    }}
                  >
                    <option value="">
                      {t("search.all_languages", "All Languages")}
                    </option>
                    {languages.map((item: MetadataCount) => (
                      <option key={item.name} value={item.name}>
                        {item.name} ({item.book_count})
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              {/* Active Filter Badges */}
              {hasActiveFilters && (
                <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-base-200">
                  <span className="text-xs font-bold text-base-content/60 uppercase mr-1">
                    {t("search.applied", "Applied:")}
                  </span>
                  {queryInput && (
                    <span className="badge badge-primary badge-sm gap-1.5 py-2 px-3 rounded-lg font-medium">
                      {t("search.query_label", "Query")}: "{queryInput}"
                      <button
                        type="button"
                        onClick={() => {
                          setQueryInput("");
                          updateUrlParams({ q: "" });
                        }}
                        aria-label={t("common.remove", "Remove filter")}
                        className="hover:opacity-80"
                      >
                        <X className="w-3 h-3" aria-hidden="true" />
                      </button>
                    </span>
                  )}
                  {selectedFormat && (
                    <span className="badge badge-secondary badge-sm gap-1.5 py-2 px-3 rounded-lg uppercase font-bold">
                      {t("search.format", "Format")}: {selectedFormat}
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedFormat("");
                          updateUrlParams({ format: "" });
                        }}
                        aria-label={t("common.remove", "Remove filter")}
                        className="hover:opacity-80"
                      >
                        <X className="w-3 h-3" aria-hidden="true" />
                      </button>
                    </span>
                  )}
                  {selectedSeries && (
                    <span className="badge badge-accent badge-sm gap-1.5 py-2 px-3 rounded-lg font-medium">
                      {t("library.facets.series", "Series")}: {selectedSeries}
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedSeries("");
                          updateUrlParams({ series: "" });
                        }}
                        aria-label={t("common.remove", "Remove filter")}
                        className="hover:opacity-80"
                      >
                        <X className="w-3 h-3" aria-hidden="true" />
                      </button>
                    </span>
                  )}
                  {selectedAuthor && (
                    <span className="badge badge-info badge-sm gap-1.5 py-2 px-3 rounded-lg font-medium">
                      {t("library.facets.authors", "Author")}: {selectedAuthor}
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedAuthor("");
                          updateUrlParams({ author: "" });
                        }}
                        aria-label={t("common.remove", "Remove filter")}
                        className="hover:opacity-80"
                      >
                        <X className="w-3 h-3" aria-hidden="true" />
                      </button>
                    </span>
                  )}
                  {selectedPublisher && (
                    <span className="badge badge-neutral badge-sm gap-1.5 py-2 px-3 rounded-lg font-medium">
                      {t("library.facets.publishers", "Publisher")}:{" "}
                      {selectedPublisher}
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedPublisher("");
                          updateUrlParams({ publisher: "" });
                        }}
                        aria-label={t("common.remove", "Remove filter")}
                        className="hover:opacity-80"
                      >
                        <X className="w-3 h-3" aria-hidden="true" />
                      </button>
                    </span>
                  )}
                  {selectedLanguage && (
                    <span className="badge badge-ghost badge-sm gap-1.5 py-2 px-3 rounded-lg font-medium">
                      {t("library.facets.languages", "Language")}:{" "}
                      {selectedLanguage}
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedLanguage("");
                          updateUrlParams({ language: "" });
                        }}
                        aria-label={t("common.remove", "Remove filter")}
                        className="hover:opacity-80"
                      >
                        <X className="w-3 h-3" aria-hidden="true" />
                      </button>
                    </span>
                  )}
                </div>
              )}
            </div>
          )}

          {/* Results Grid Section */}
          <div className="space-y-4">
            <div className="flex items-center justify-between px-1">
              <div className="text-sm font-bold text-base-content/70">
                {isLoading
                  ? t("common.loading", "Searching books...")
                  : books.length > 0
                    ? t("search.found_books_count", "Found {{count}} books", {
                        count: books.length,
                      })
                    : t("search.no_books_found", "No books found")}
              </div>
            </div>

            {isLoading ? (
              <BookGridSkeleton count={12} compact />
            ) : books.length > 0 ? (
              <>
                <BookGrid
                  books={books}
                  onBookClick={handleBookClick}
                  compact
                  priorityCount={6}
                />
                {hasNextPage && (
                  <div className="text-center pt-6">
                    <button
                      type="button"
                      onClick={() => fetchNextPage()}
                      disabled={isFetchingNextPage}
                      className="btn btn-outline btn-primary rounded-xl px-8 font-bold"
                    >
                      {isFetchingNextPage ? (
                        <>
                          <span className="loading loading-spinner loading-xs mr-2"></span>
                          {t("common.loading", "Loading...")}
                        </>
                      ) : (
                        t("common.load_more", "Load More Books")
                      )}
                    </button>
                  </div>
                )}
              </>
            ) : (
              <div className="bg-base-100 border border-base-200 rounded-3xl p-12 text-center space-y-4">
                <div className="w-16 h-16 rounded-full bg-primary/10 text-primary grid place-items-center mx-auto">
                  <BookOpen className="w-8 h-8" aria-hidden="true" />
                </div>
                <div className="max-w-md mx-auto space-y-1">
                  <h2 className="text-lg font-bold text-base-content">
                    {t("search.no_results_title", "No matching books found")}
                  </h2>
                  <p className="text-xs text-base-content/60">
                    {t(
                      "search.no_results_desc",
                      "Try adjusting your search query, clearing filter options, or searching by a different term.",
                    )}
                  </p>
                </div>
                {hasActiveFilters && (
                  <button
                    type="button"
                    onClick={handleResetFilters}
                    className="btn btn-primary btn-sm rounded-xl font-bold gap-2"
                  >
                    <RotateCcw className="w-4 h-4" aria-hidden="true" />
                    {t("search.reset_filters", "Clear All Filters")}
                  </button>
                )}
              </div>
            )}
          </div>
      </main>
    </div>
  );
};
