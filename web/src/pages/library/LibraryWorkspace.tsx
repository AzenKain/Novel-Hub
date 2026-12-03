import { toast } from "react-toastify";
import { RecentlyReadPanel } from "@/components/book-detail/RecentlyReadPanel";
import { ReadingHeatmap } from "@/components/profile/ReadingHeatmap";
import { TopNav } from "@/components/common/TopNav";
import { LibrarySidebar } from "@/components/library/LibrarySidebar";
import { MetadataIndexView } from "@/components/library/MetadataIndexView";
import { HorizontalBookShelf } from "@/components/library/HorizontalBookShelf";
import { SmartFilterShelf } from "@/components/library/SmartFilterShelf";
import { BookGrid, BookGridSkeleton } from "@/components/ui/BookGrid";
import { featureService } from "@/services";
import type {
  Book,
  LibraryNavItem,
  MetadataCount,
  MetadataFacetSection,
  SmartCollectionRule,
  SmartFilter,
} from "@/types";
import { useQueryClient } from "@tanstack/react-query";
import React, { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useNavigate, useParams } from "react-router-dom";
import { useShallow } from "zustand/react/shallow";
import {
  useAuthStore,
  useLibraryStore,
  useGuestStore,
} from "@/stores";

const BookDetailPage = React.lazy(() =>
  import("./BookDetailPage").then((m) => ({ default: m.BookDetailPage })),
);
const UserProfile = React.lazy(() =>
  import("@/pages/user/UserProfile").then((m) => ({ default: m.UserProfile })),
);
const SmartFilterBuilderModal = React.lazy(() =>
  import("@/components/library/SmartFilterBuilderModal").then((m) => ({
    default: m.SmartFilterBuilderModal,
  })),
);
const ClubSharingModal = React.lazy(() =>
  import("@/components/library/ClubSharingModal").then((m) => ({
    default: m.ClubSharingModal,
  })),
);

import { settingsKeyToNavId } from "@/constants";
import {
  useGuestBookmarkedBooksQuery,
  useBooksQuery,
  useCollectionsQuery,
  useCreateSmartCollectionMutation,
  useUpdateSmartCollectionMutation,
  useDebounce,
  useDeleteSmartCollectionMutation,
  useDocumentTitle,
  useHotBooksQuery,
  useLibraryStatsQuery,
  useMetadataFacetQuery,
  usePublicSettings,
  useRandomBooksQuery,
  useReadingHistoryQuery,
  useSmartCollectionsQuery,
  useSmartFiltersQuery,
  useSmartFilterBooksInfiniteQuery,
  useDeleteSmartFilterMutation,
  useReorderSmartFiltersHomeMutation,
} from "@/hooks";
import {
  alphabetFilters,
  sortMetadataItems,
  metadataNavIds,
} from "@/lib/libraryMetadata";
import { hasPermission } from "@/utils/permission";
import {
  getAvailableChips,
  sanitizeChip,
  isCatalogView,
} from "@/utils/libraryFilter";
import {
  Activity,
  Archive,
  ArrowDownAZ,
  ArrowUpAZ,
  Bookmark,
  BookmarkPlus,
  BookOpen,
  Building2,
  Download,
  Eye,
  EyeOff,
  FileType,
  Flame,
  Languages,
  Layers,
  LayoutGrid,
  Search,
  Shuffle,
  Star,
  Users,
  X,
} from "lucide-react";

function isItemVisible(visibleKeys: string[] | undefined, id: string): boolean {
  if (!visibleKeys || visibleKeys.length === 0) return true;
  return visibleKeys.some((key) => (settingsKeyToNavId[key] || key) === id);
}

const EMPTY_ARRAY: any[] = [];
const numberFormatter = new Intl.NumberFormat();

export const LibraryWorkspace = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const { book_id } = useParams<{ book_id: string }>();
  const { t } = useTranslation();
  const { user, isProfileModalOpen } = useAuthStore(
    useShallow((state) => ({
      user: state.user,
      isProfileModalOpen: state.isProfileModalOpen,
    })),
  );
  const {
    books,
    setBooks,
    loading,
    setLoading,
    search,
    setSearch,
    selectedBook,
    setSelectedBook,
    activeNav,
    setActiveNav,
    activeCollection,
    setActiveCollection,
    activeChip,
    setActiveChip,
    activeFacet,
    setActiveFacet,
    stats,
    setStats,
    metadataFacets,
    setMetadataFacets,
    collections,
    setCollections,
    addCollection,
    recentHistory,
    setRecentHistory,
    showNewCollectionModal,
    setShowNewCollectionModal,
    newCollectionName,
    setNewCollectionName,
    setCollectionError,
    metadataQuery,
    setMetadataQuery,
    metadataAlpha,
    setMetadataAlpha,
    metadataSort,
    setMetadataSort,
    activeSmartFilterId,
    setActiveSmartFilterId,
    sort,
    setSort,
  } = useLibraryStore(
    useShallow((state) => ({
      books: state.books,
      setBooks: state.setBooks,
      loading: state.loading,
      setLoading: state.setLoading,
      search: state.search,
      setSearch: state.setSearch,
      selectedBook: state.selectedBook,
      setSelectedBook: state.setSelectedBook,
      activeNav: state.activeNav,
      setActiveNav: state.setActiveNav,
      activeCollection: state.activeCollection,
      setActiveCollection: state.setActiveCollection,
      activeChip: state.activeChip,
      setActiveChip: state.setActiveChip,
      activeFacet: state.activeFacet,
      setActiveFacet: state.setActiveFacet,
      stats: state.stats,
      setStats: state.setStats,
      metadataFacets: state.metadataFacets,
      setMetadataFacets: state.setMetadataFacets,
      collections: state.collections,
      setCollections: state.setCollections,
      addCollection: state.addCollection,
      recentHistory: state.recentHistory,
      setRecentHistory: state.setRecentHistory,
      showNewCollectionModal: state.showNewCollectionModal,
      setShowNewCollectionModal: state.setShowNewCollectionModal,
      newCollectionName: state.newCollectionName,
      setNewCollectionName: state.setNewCollectionName,
      collectionError: state.collectionError,
      setCollectionError: state.setCollectionError,
      metadataQuery: state.metadataQuery,
      setMetadataQuery: state.setMetadataQuery,
      metadataAlpha: state.metadataAlpha,
      setMetadataAlpha: state.setMetadataAlpha,
      metadataSort: state.metadataSort,
      setMetadataSort: state.setMetadataSort,
      activeSmartFilterId: state.activeSmartFilterId,
      setActiveSmartFilterId: state.setActiveSmartFilterId,
      sort: state.sort,
      setSort: state.setSort,
    })),
  );

  const [isXl, setIsXl] = useState(() =>
    typeof window !== "undefined"
      ? window.matchMedia("(min-width: 1280px)").matches
      : true,
  );
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1280px)");
    const update = () => setIsXl(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  const publicSettings = usePublicSettings();
  const visibleItems = publicSettings?.sidebar_visible_items;
  const debouncedSearch = useDebounce(search, 500);
  const queryClient = useQueryClient();

  const urlParams = useMemo(
    () => new URLSearchParams(location.search),
    [location.search],
  );
  const urlNav = urlParams.get("nav") || "";
  const urlFacet = urlParams.get("facet") || "";
  const urlFacetId = urlParams.get("facet_id") || "";
  const urlName = urlParams.get("name") || urlParams.get("facet_name") || "";
  const urlCollection = urlParams.get("collection") || "";
  const urlChip = urlParams.get("chip") || "";
  const urlSort = urlParams.get("sort") || "";

  const effectiveNav =
    urlNav ||
    (urlFacet
      ? urlFacet.endsWith("s") || urlFacet === "series"
        ? urlFacet
        : `${urlFacet}s`
      : activeNav);
  const effectiveFacetType = urlFacet
    ? urlFacet.endsWith("s") && urlFacet !== "series"
      ? urlFacet.slice(0, -1)
      : urlFacet
    : activeFacet?.type;
  const effectiveFacetId = urlFacetId || (urlName ? urlName : activeFacet?.id);
  const effectiveCollection =
    urlCollection || (urlNav || urlFacet ? "" : activeCollection);
  const availableChips = useMemo(
    () => getAvailableChips(effectiveNav, activeSmartFilterId),
    [effectiveNav, activeSmartFilterId],
  );

  const effectiveChip = useMemo(
    () => sanitizeChip(urlChip || activeChip, availableChips),
    [urlChip, activeChip, availableChips],
  );
  const effectiveSort = (urlSort as any) || sort;

  const isMetadataNav =
    metadataNavIds.includes(effectiveNav) &&
    !effectiveFacetType &&
    !effectiveFacetId;
  const hasVisibleFacetSection =
    metadataNavIds.includes(effectiveNav) &&
    (!visibleItems || isItemVisible(visibleItems, effectiveNav));
  const isCatalogPage = useMemo(
    () =>
      isCatalogView({
        hasFacetSection: hasVisibleFacetSection,
        activeSmartFilterId,
        effectiveCollection,
        debouncedSearch,
        effectiveNav,
      }),
    [
      hasVisibleFacetSection,
      activeSmartFilterId,
      effectiveCollection,
      debouncedSearch,
      effectiveNav,
    ],
  );

  const { data: hotBooksData } = useHotBooksQuery(12, !book_id && !isCatalogPage);
  const topBooks = hotBooksData || EMPTY_ARRAY;

  const { data: randomBooksData } = useRandomBooksQuery(
    12,
    !book_id && !isCatalogPage,
  );
  const randomBooks = randomBooksData || EMPTY_ARRAY;

  const recentReading = recentHistory.slice(0, 4);

  const openBookDetail = useCallback(
    (book: Book) => {
      setSelectedBook(book);
      navigate(`/books/${encodeURIComponent(book.id)}`);
    },
    [setSelectedBook, navigate],
  );

  const handleNavClick = (nav: string) => {
    setActiveSmartFilterId(null);
    setActiveNav(nav);
    setActiveCollection("");
    setActiveFacet(null);
    setActiveChip("All");
    setMetadataQuery("");
    setMetadataAlpha("All");

    const params = new URLSearchParams();
    if (nav && nav !== "books") params.set("nav", nav);
    if (search) params.set("search", search);
    if (sort && sort !== "recently_added") params.set("sort", sort);
    navigate(`/${params.toString() ? `?${params.toString()}` : ""}`, {
      replace: true,
    });
  };

  const handleCollectionClick = (collection: string) => {
    setActiveSmartFilterId(null);
    setActiveCollection(collection);
    setActiveNav("");
    setActiveFacet(null);
    setActiveChip("All");
    setMetadataQuery("");
    setMetadataAlpha("All");

    const params = new URLSearchParams();
    if (collection) params.set("collection", collection);
    if (search) params.set("search", search);
    if (sort && sort !== "recently_added") params.set("sort", sort);
    navigate(`/${params.toString() ? `?${params.toString()}` : ""}`, {
      replace: true,
    });
  };

  const handleSmartCollectionClick = (rule: SmartCollectionRule) => {
    setActiveSmartFilterId(null);
    setSearch(rule.search || "");
    setActiveNav(rule.nav || "");
    setActiveCollection(rule.collection || "");
    setActiveChip(rule.chip || "All");
    setActiveFacet(
      rule.facet && rule.facet_id
        ? { type: rule.facet, id: rule.facet_id, name: rule.facet_id }
        : null,
    );
    setMetadataQuery("");
    setMetadataAlpha("All");
    if (book_id) navigate("/");
  };

  const handleSmartFilterClick = (id: string) => {
    setActiveSmartFilterId(id);
    setActiveNav("");
    setActiveCollection("");
    setActiveFacet(null);
    setActiveChip("All");
    setMetadataQuery("");
    setMetadataAlpha("All");
    if (book_id) navigate("/");
  };

  const handleFacetClick = (type: string, item: MetadataCount, nav: string) => {
    setActiveSmartFilterId(null);
    setActiveNav(nav);
    setActiveCollection("");
    setActiveFacet({ type, id: item.id, name: item.name });
    setActiveChip("All");

    const singularFacet =
      type.endsWith("s") && type !== "series" ? type.slice(0, -1) : type;
    const params = new URLSearchParams();
    params.set("nav", nav);
    params.set("facet", singularFacet);
    if (item.name) params.set("name", item.name);
    if (item.id) params.set("facet_id", item.id);
    if (search) params.set("search", search);
    if (sort && sort !== "recently_added") params.set("sort", sort);

    navigate(`/${params.toString() ? `?${params.toString()}` : ""}`, {
      replace: true,
    });
  };

  const handleDragStart = (e: React.DragEvent, id: string) => {
    e.dataTransfer.setData("text/plain", id);
    setDraggedShelfId(id);
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
  };

  const handleDrop = (e: React.DragEvent, targetId: string) => {
    e.preventDefault();
    const sourceId = e.dataTransfer.getData("text/plain") || draggedShelfId;
    if (!sourceId || sourceId === targetId) return;

    const pinnedFilters = smartFilters
      .filter((sf) => sf.is_pinned_home)
      .sort((a, b) => a.home_position - b.home_position);

    const sourceIndex = pinnedFilters.findIndex((sf) => sf.id === sourceId);
    const targetIndex = pinnedFilters.findIndex((sf) => sf.id === targetId);
    if (sourceIndex === -1 || targetIndex === -1) return;

    const updatedFilters = [...pinnedFilters];
    const [draggedItem] = updatedFilters.splice(sourceIndex, 1);
    updatedFilters.splice(targetIndex, 0, draggedItem);

    const reorderPayload = updatedFilters.map((sf, idx) => ({
      id: sf.id,
      position: idx,
    }));

    reorderHomeMutation.mutate(reorderPayload, {
      onSuccess: () => {
        toast.success(
          t("library.shelves_reordered", "Homepage shelves reordered"),
        );
      },
    });

    setDraggedShelfId(null);
  };

  const [showSaveSearchModal, setShowSaveSearchModal] = useState(false);
  const [smartCollectionName, setSmartCollectionName] = useState("");
  const { data: smartCollections = [] } = useSmartCollectionsQuery(!!user);
  const createSmartCollection = useCreateSmartCollectionMutation();
  const renameSmartCollection = useUpdateSmartCollectionMutation();
  const deleteSmartCollection = useDeleteSmartCollectionMutation();

  const [showSmartFilterModal, setShowSmartFilterModal] = useState(false);
  const [editingSmartFilter, setEditingSmartFilter] =
    useState<SmartFilter | null>(null);
  const [draggedShelfId, setDraggedShelfId] = useState<string | null>(null);

  const { data: smartFilters = [] } = useSmartFiltersQuery(!!user);
  const deleteSmartFilter = useDeleteSmartFilterMutation();
  const reorderHomeMutation = useReorderSmartFiltersHomeMutation();

  const pinnedHomeSmartFilters = useMemo(
    () =>
      smartFilters
        .filter((sf) => sf.is_pinned_home)
        .sort((a, b) => a.home_position - b.home_position),
    [smartFilters],
  );

  const {
    data: smartFilterBooksRaw,
    isLoading: sfLoading,
    fetchNextPage: fetchNextSfBooks,
    hasNextPage: hasMoreSfBooks,
    isFetchingNextPage: isFetchingMoreSfBooks,
  } = useSmartFilterBooksInfiniteQuery(
    activeSmartFilterId || "",
    undefined,
    20,
    !book_id && !!activeSmartFilterId,
  );

  const smartFilterBooksData = useMemo(() => {
    if (!smartFilterBooksRaw) return EMPTY_ARRAY;
    const all = smartFilterBooksRaw.pages.flatMap((p) => p.data || []);
    const seen = new Set<string>();
    return all.filter((b) => {
      if (!b || !b.id || seen.has(b.id)) return false;
      seen.add(b.id);
      return true;
    });
  }, [smartFilterBooksRaw]);

  const searchParams = useMemo(
    () => ({
      search: debouncedSearch,
      nav: effectiveNav,
      collection: effectiveCollection,
      chip: effectiveChip,
      facet: effectiveFacetType,
      facet_id: effectiveFacetId,
      sort: effectiveSort,
      limit: 60,
    }),
    [
      debouncedSearch,
      effectiveNav,
      effectiveCollection,
      effectiveChip,
      effectiveFacetType,
      effectiveFacetId,
      effectiveSort,
    ],
  );

  const {
    data: booksDataRaw,
    isLoading: normalLoading,
    fetchNextPage: fetchNextBooks,
    hasNextPage: hasMoreBooks,
    isFetchingNextPage: isFetchingMoreBooks,
  } = useBooksQuery(
    searchParams,
    !book_id &&
      !isMetadataNav &&
      (effectiveNav !== "bookmarks" || !!user) &&
      !activeSmartFilterId,
  );
  const booksData = useMemo(() => {
    if (!booksDataRaw) return EMPTY_ARRAY;
    const all = booksDataRaw.pages.flatMap((p) => p.data || []);
    const seen = new Set<string>();
    return all.filter((b) => {
      if (!b || !b.id || seen.has(b.id)) return false;
      seen.add(b.id);
      return true;
    });
  }, [booksDataRaw]);

  const { data: statsData } = useLibraryStatsQuery();
  const {
    data: collectionsData,
    fetchNextPage: fetchNextCollections,
    hasNextPage: hasMoreCollections,
    isFetchingNextPage: isFetchingMoreCollections,
  } = useCollectionsQuery(!!user);
  const {
    data: historyRaw,
  } = useReadingHistoryQuery(!!user);
  const guestProgressMap = useGuestStore((state) => state.progressMap);
  const guestBookmarks = useGuestStore((state) => state.bookmarks);
  const guestBookmarkIds = useMemo(
    () => guestBookmarks.map((b) => b.book_id),
    [guestBookmarks],
  );
  const { data: guestBookmarkedBooks, isLoading: guestBookmarksLoading } =
    useGuestBookmarkedBooksQuery(
      guestBookmarkIds,
      !book_id && effectiveNav === "bookmarks" && !user,
    );

  const historyData = useMemo(() => {
    if (user) {
      return (historyRaw?.pages.flatMap((p) => p.data || []) ||
        EMPTY_ARRAY) as import("@/types").ReadingHistory[];
    }
    const guestList = Object.values(guestProgressMap).sort(
      (a, b) =>
        new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime(),
    );
    return guestList.map((g) => ({
      user_id: "guest",
      book_id: g.book_id,
      file_id: g.file_id,
      book_title: g.book_title || "Untitled",
      book_cover_url: g.cover_url || "",
      chapter_id: g.chapter_id,
      chapter_title: g.chapter_title || "",
      chapter_index: g.chapter_index || 0,
      progress_percent: g.progress_percent,
      updated_at: g.updated_at,
    })) as import("@/types").ReadingHistory[];
  }, [user, historyRaw, guestProgressMap]);

  const activeFacetNav = (
    [
      "authors",
      "series",
      "tags",
      "publishers",
      "languages",
      "formats",
      "ratings",
    ] as const
  ).find((nav) => nav === effectiveNav);
  const debouncedMetadataQuery = useDebounce(metadataQuery, 300);
  const {
    items: activeFacetItems,
    fetchNextPage: fetchNextFacetPage,
    hasNextPage: hasMoreFacetItems,
    isFetchingNextPage: isFetchingMoreFacetItems,
  } = useMetadataFacetQuery(activeFacetNav ?? "authors", {
    search: debouncedMetadataQuery,
    alpha: metadataAlpha,
    enabled: !book_id && Boolean(activeFacetNav),
  });

  useEffect(() => {
    if (isMetadataNav) {
      setBooks([]);
    } else if (effectiveNav === "bookmarks") {
      if (user) {
        if (booksData) {
          setBooks(booksData);
          if (booksData.length > 0 && !selectedBook) {
            setSelectedBook(booksData[0]);
          }
        }
      } else {
        if (guestBookmarkIds.length === 0) {
          setBooks([]);
        } else if (guestBookmarkedBooks) {
          let list = guestBookmarkedBooks;
          if (debouncedSearch) {
            const q = debouncedSearch.toLowerCase();
            list = list.filter(
              (b) =>
                b.title.toLowerCase().includes(q) ||
                b.author_name?.toLowerCase().includes(q),
            );
          }
          if (effectiveChip === "No cover") {
            list = list.filter((b) => !b.cover_url);
          }
          setBooks(list);
          if (list.length > 0 && !selectedBook) {
            setSelectedBook(list[0]);
          }
        }
      }
    } else if (activeSmartFilterId) {
      if (smartFilterBooksData) {
        let list = smartFilterBooksData;
        if (effectiveChip === "No cover") {
          list = list.filter((b) => !b.cover_url);
        }
        setBooks(list);
        if (list.length > 0 && !selectedBook) {
          setSelectedBook(list[0]);
        }
      }
    } else {
      if (booksData) {
        setBooks(booksData);
        if (booksData.length > 0 && !selectedBook) {
          setSelectedBook(booksData[0]);
        }
      }
    }
  }, [
    isMetadataNav,
    effectiveNav,
    activeSmartFilterId,
    booksData,
    smartFilterBooksData,
    guestBookmarkedBooks,
    guestBookmarkIds,
    user,
    debouncedSearch,
    effectiveChip,
    selectedBook,
    setBooks,
    setSelectedBook,
  ]);

  useEffect(() => {
    if (effectiveNav === "bookmarks") {
      setLoading(user ? normalLoading : guestBookmarksLoading);
    } else if (activeSmartFilterId) {
      setLoading(sfLoading);
    } else {
      setLoading(normalLoading);
    }
  }, [
    effectiveNav,
    guestBookmarksLoading,
    user,
    normalLoading,
    sfLoading,
    setLoading,
  ]);

  useEffect(() => {
    if (statsData) setStats(statsData);
  }, [statsData, setStats]);

  useEffect(() => {
    if (collectionsData) {
      const allCollections = collectionsData.pages.flatMap(
        (page) => page.data || [],
      );
      setCollections(allCollections);
    }
  }, [collectionsData, setCollections]);

  useEffect(() => {
    if (historyData) setRecentHistory(historyData);
  }, [historyData, setRecentHistory]);

  useEffect(() => {
    if (!activeFacetNav) return;
    setMetadataFacets({ [activeFacetNav]: activeFacetItems });
  }, [activeFacetNav, activeFacetItems, setMetadataFacets]);

  const [creatingCollection, setCreatingCollection] = useState(false);

  const handleCreateCollectionClub = async (payload: {
    name: string;
    description: string;
    visibility: "private" | "shared" | "public";
    share_highlights: boolean;
  }) => {
    if (!payload.name.trim()) return;
    setCollectionError("");
    setCreatingCollection(true);
    try {
      const res = await featureService.createCollection(payload.name.trim(), {
        description: payload.description,
        visibility: payload.visibility,
        share_highlights: payload.share_highlights,
      });
      if (res.status && res.data) {
        addCollection(res.data);
        setNewCollectionName("");
        setShowNewCollectionModal(false);
        toast.success(
          t("library.collection_created", "Collection created successfully"),
        );
        await queryClient.invalidateQueries({ queryKey: ["collections"] });
      } else {
        const msg =
          res.message ||
          t("library.fail_create_collection", "Failed to create collection");
        setCollectionError(msg);
        toast.error(msg);
      }
    } catch (err: any) {
      const msg =
        err?.message ||
        t("library.fail_create_collection", "Failed to create collection");
      setCollectionError(msg);
      toast.error(msg);
    } finally {
      setCreatingCollection(false);
    }
  };

  const primaryNavItems: LibraryNavItem[] = useMemo(() => {
    const all: LibraryNavItem[] = [
      {
        id: "books",
        label: t("library.books", "Books"),
        icon: <BookOpen className="w-4 h-4 opacity-70" />,
      },
      {
        id: "hot",
        label: t("library.hot_books", "Hot books"),
        icon: <Flame className="w-4 h-4 opacity-70" />,
      },
      {
        id: "downloaded",
        label: t("library.downloaded_books", "Downloaded books"),
        icon: <Download className="w-4 h-4 opacity-70" />,
      },
      {
        id: "top_rated",
        label: t("library.top_rated_books", "Top rated books"),
        icon: <Star className="w-4 h-4 opacity-70" />,
      },
      {
        id: "bookmarks",
        label: t("library.bookmarked_books", "Bookmarked books"),
        icon: <Bookmark className="w-4 h-4 opacity-70" />,
      },
      {
        id: "read",
        label: t("library.read_books", "Read books"),
        icon: <Eye className="w-4 h-4 opacity-70" />,
      },
      {
        id: "unread",
        label: t("library.unread_books", "Unread books"),
        icon: <EyeOff className="w-4 h-4 opacity-70" />,
      },
    ];
    return visibleItems
      ? all.filter((item) => isItemVisible(visibleItems, item.id))
      : all;
  }, [visibleItems, t]);

  const facetSections: MetadataFacetSection[] = useMemo(() => {
    const all: MetadataFacetSection[] = [
      {
        nav: "tags",
        type: "tag",
        label: t("library.subjects", "Subjects"),
        icon: <Bookmark className="w-4 h-4 opacity-70" />,
        items: metadataFacets.tags,
      },
      {
        nav: "series",
        type: "series",
        label: t("library.series", "Series"),
        icon: <Layers className="w-4 h-4 opacity-70" />,
        items: metadataFacets.series,
      },
      {
        nav: "authors",
        type: "author",
        label: t("library.authors", "Authors"),
        icon: <Users className="w-4 h-4 opacity-70" />,
        items: metadataFacets.authors,
      },
      {
        nav: "publishers",
        type: "publisher",
        label: t("library.publishers", "Publishers"),
        icon: <Building2 className="w-4 h-4 opacity-70" />,
        items: metadataFacets.publishers,
      },
      {
        nav: "languages",
        type: "language",
        label: t("library.languages", "Languages"),
        icon: <Languages className="w-4 h-4 opacity-70" />,
        items: metadataFacets.languages,
      },
      {
        nav: "formats",
        type: "format",
        label: t("library.file_formats", "File formats"),
        icon: <FileType className="w-4 h-4 opacity-70" />,
        items: metadataFacets.formats,
      },
      {
        nav: "ratings",
        type: "rating",
        label: t("library.ratings", "Ratings"),
        icon: <Star className="w-4 h-4 opacity-70" />,
        items: metadataFacets.ratings,
      },
    ];
    return visibleItems
      ? all.filter((item) => isItemVisible(visibleItems, item.nav))
      : all;
  }, [visibleItems, metadataFacets, t]);

  const secondaryNavItems: LibraryNavItem[] = useMemo(() => {
    const all: LibraryNavItem[] = [
      {
        id: "archived",
        label: t("library.archived_books", "Archived books"),
        icon: <Archive className="w-4 h-4 opacity-70" />,
      },
    ];
    return visibleItems
      ? all.filter((item) => isItemVisible(visibleItems, item.id))
      : all;
  }, [visibleItems, t]);

  const currentFacetSection = facetSections.find(
    (section) => section.nav === effectiveNav,
  );
  const isMetadataIndex =
    !!currentFacetSection && !effectiveFacetType && !effectiveFacetId;
  const activeNavLabel =
    primaryNavItems.find((item) => item.id === effectiveNav)?.label ||
    currentFacetSection?.label ||
    secondaryNavItems.find((item) => item.id === effectiveNav)?.label;
  const activeSmartFilter = smartFilters.find(
    (sf) => sf.id === activeSmartFilterId,
  );
  const facetDisplayName = activeFacet?.name || urlName || urlFacetId;
  const bookListTitle = activeSmartFilter
    ? activeSmartFilter.name
    : (effectiveFacetType || effectiveFacetId) && facetDisplayName
      ? `${currentFacetSection?.label || activeNavLabel}: ${facetDisplayName}`
      : activeNavLabel || t("library.all_books", "All books");
  useDocumentTitle(isCatalogPage ? bookListTitle : undefined, !book_id);
  const filteredMetadataItems = useMemo(
    () => sortMetadataItems(currentFacetSection?.items || [], metadataSort),
    [currentFacetSection, metadataSort],
  );

  useEffect(() => {
    const params = new URLSearchParams(location.search);
    const nav = params.get("nav") || "";
    const rawFacet = params.get("facet") || "";
    const facetId = params.get("facet_id") || "";
    const name = params.get("name") || params.get("facet_name") || "";
    const searchParam = params.get("search") || params.get("q") || "";
    const collectionParam = params.get("collection") || "";
    const chipParam = params.get("chip") || "";
    const sortParam = params.get("sort") || "recently_added";

    if (searchParam !== search) {
      setSearch(searchParam);
    }
    if (chipParam !== activeChip) {
      const sanitizedChip = availableChips.includes(chipParam)
        ? chipParam
        : "All";
      setActiveChip(sanitizedChip);
    }
    if (sortParam !== sort) {
      setSort(sortParam as any);
    }

    if (collectionParam) {
      if (collectionParam !== activeCollection) {
        setActiveCollection(collectionParam);
      }
      if (activeNav !== "") setActiveNav("");
      if (activeFacet !== null) setActiveFacet(null);
      if (activeSmartFilterId !== null) setActiveSmartFilterId(null);
      return;
    } else if (activeCollection) {
      setActiveCollection("");
    }

    if (!nav && !rawFacet) {
      if (activeNav !== "books" && activeNav !== "") {
        setActiveNav("books");
      }
      if (activeFacet !== null) {
        setActiveFacet(null);
      }
      return;
    }

    const facetType = rawFacet
      ? rawFacet.endsWith("s") || rawFacet === "series"
        ? rawFacet
        : `${rawFacet}s`
      : nav;
    const targetNav = nav || facetType;

    if (!metadataNavIds.includes(targetNav)) {
      if (nav && activeNav !== nav) {
        setActiveNav(nav);
      }
      if (activeFacet !== null) {
        setActiveFacet(null);
      }
      return;
    }

    const section = facetSections.find(
      (item) =>
        item.nav === targetNav ||
        item.type === facetType ||
        item.type === rawFacet,
    );

    const normalizedName = name.trim().toLowerCase();
    const matched = section?.items.find(
      (item) =>
        item.id === facetId ||
        item.name.trim().toLowerCase() === normalizedName,
    );

    if (rawFacet || name || facetId) {
      const targetFacetType =
        section?.type ||
        (rawFacet
          ? rawFacet.endsWith("s") && rawFacet !== "series"
            ? rawFacet.slice(0, -1)
            : rawFacet
          : targetNav.endsWith("s") && targetNav !== "series"
            ? targetNav.slice(0, -1)
            : targetNav);
      const targetFacetId = matched?.id || facetId || name;
      const targetFacetName = matched?.name || name || facetId;

      const isAlreadyActive =
        activeFacet &&
        activeFacet.type === targetFacetType &&
        (activeFacet.id === targetFacetId ||
          (activeFacet.name &&
            activeFacet.name.trim().toLowerCase() === normalizedName)) &&
        activeNav === targetNav;

      if (isAlreadyActive) {
        return;
      }

      if (activeNav !== targetNav) {
        setActiveNav(targetNav);
      }
      if (activeCollection !== "") {
        setActiveCollection("");
      }
      setActiveFacet({
        type: targetFacetType,
        id: targetFacetId,
        name: targetFacetName,
      });
    } else if (nav) {
      if (activeNav !== nav) {
        setActiveNav(nav);
        setMetadataQuery("");
        setMetadataAlpha("All");
      }
      if (activeFacet !== null) {
        setActiveFacet(null);
      }
    }
  }, [location.search, facetSections, availableChips, activeChip, setActiveChip]);

  useEffect(() => {
    if (!availableChips.includes(activeChip)) {
      setActiveChip("All");
    }
  }, [availableChips, activeChip, setActiveChip]);

  const metadataControls = (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <div className="relative w-full max-w-sm">
          <Search
            className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-base-content/55 pointer-events-none z-10"
            aria-hidden="true"
          />
          <input
            value={metadataQuery}
            onChange={(event) => setMetadataQuery(event.target.value)}
            className="input input-bordered input-sm w-full bg-base-100 pl-9.5"
            placeholder={t("library.filter_by_name", "Filter by name...")}
            aria-label={t("library.filter_by_name", "Filter by name...")}
          />
        </div>
        <div className="join">
          <button
            type="button"
            className={`btn btn-sm join-item ${metadataSort === "name-asc" ? "btn-primary" : "btn-outline"}`}
            onClick={() => setMetadataSort("name-asc")}
            title={t("library.sort_name_asc", "Name A-Z")}
            aria-label={t("library.sort_name_asc", "Name A-Z")}
            aria-pressed={metadataSort === "name-asc"}
          >
            <ArrowDownAZ className="h-4 w-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            className={`btn btn-sm join-item ${metadataSort === "name-desc" ? "btn-primary" : "btn-outline"}`}
            onClick={() => setMetadataSort("name-desc")}
            title={t("library.sort_name_desc", "Name Z-A")}
            aria-label={t("library.sort_name_desc", "Name Z-A")}
            aria-pressed={metadataSort === "name-desc"}
          >
            <ArrowUpAZ className="h-4 w-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            className={`btn btn-sm join-item ${metadataSort === "count-desc" ? "btn-primary" : "btn-outline"}`}
            onClick={() => setMetadataSort("count-desc")}
            title={t("library.sort_count_desc", "Most books")}
            aria-pressed={metadataSort === "count-desc"}
          >
            {t("library.count", "Count")}
          </button>
        </div>
      </div>
      <div className="flex flex-wrap gap-1">
        {alphabetFilters.map((letter) => (
          <button
            type="button"
            key={letter}
            className={`btn btn-xs min-w-9 ${metadataAlpha === letter ? "btn-primary" : "btn-outline"}`}
            onClick={() => setMetadataAlpha(letter)}
            aria-pressed={metadataAlpha === letter}
          >
            {letter}
          </button>
        ))}
      </div>
    </div>
  );

  const renderMetadataIndex = () => {
    if (!currentFacetSection) return null;
    return (
      <MetadataIndexView
        section={currentFacetSection}
        filteredItems={filteredMetadataItems}
        controls={metadataControls}
        t={t}
        onFacetClick={handleFacetClick}
        hasMore={hasMoreFacetItems}
        loadingMore={isFetchingMoreFacetItems}
        onLoadMore={() => void fetchNextFacetPage()}
      />
    );
  };

  const showRandomShelf =
    !publicSettings || publicSettings.home_sections.random_books !== false;
  const showTopShelf =
    !publicSettings || publicSettings.home_sections.top_books !== false;
  const canPaginateList =
    (effectiveNav !== "bookmarks" || !!user) &&
    (activeSmartFilterId ? hasMoreSfBooks : hasMoreBooks);
  const isFetchingListMore = activeSmartFilterId
    ? isFetchingMoreSfBooks
    : isFetchingMoreBooks;

  const renderBookList = () => (
    <>
      {isCatalogPage && activeFacet && (
        <section className="rounded-2xl bg-base-100 shadow-sm border border-base-200 p-4 sm:p-6">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h1 className="text-2xl font-black tracking-tight sm:text-3xl">
                {bookListTitle}
              </h1>
              <p className="mt-1 text-sm text-base-content/65">
                {numberFormatter.format(books.length)}{" "}
                {t("library.books_indexed", "books indexed")}
              </p>
            </div>
            <button
              type="button"
              className="btn btn-outline btn-sm w-full sm:w-auto"
              onClick={() => setActiveFacet(null)}
            >
              {t("common.back", "Back")}
            </button>
          </div>
        </section>
      )}

      {!isCatalogPage && (
        <>
          <section className="rounded-2xl bg-base-100 shadow-sm border border-base-200 overflow-hidden">
            <div className="p-3.5 sm:p-6">
              <div className="flex flex-col gap-1.5 sm:gap-2">
                <span className="text-[10px] sm:text-[11px] font-bold uppercase tracking-[0.22em] text-primary">
                  {t("library.local_library", "Local library")}
                </span>
                <h1 className="text-xl sm:text-3xl font-black leading-tight">
                  {t("library.hero_title", "Welcome to NovelHub")}
                </h1>
                <p className="text-xs sm:text-base text-base-content/75 max-w-3xl">
                  {t(
                    "library.hero_desc",
                    "Your personal, fast, and highly customizable local light novel library.",
                  )}
                </p>
              </div>

              <div className="mt-3.5 sm:mt-5 grid grid-cols-3 overflow-hidden rounded-xl border border-base-200 bg-base-100 shadow-2xs">
                <div className="p-2 sm:p-4 text-center sm:text-left">
                  <div className="text-[10px] sm:text-[11px] font-medium uppercase tracking-wider text-base-content/65 truncate">
                    {t("library.books_indexed", "books indexed")}
                  </div>
                  <div className="mt-0.5 sm:mt-1.5 text-lg sm:text-2xl font-black">
                    {stats.total_books || 0}
                  </div>
                </div>
                <div className="border-l border-base-200 p-2 sm:p-4 text-center sm:text-left">
                  <div className="text-[10px] sm:text-[11px] font-medium uppercase tracking-wider text-base-content/65 truncate">
                    {t("library.series_tracked", "series tracked")}
                  </div>
                  <div className="mt-0.5 sm:mt-1.5 text-lg sm:text-2xl font-black">
                    {stats.series_tracked || 0}
                  </div>
                </div>
                <div className="border-l border-base-200 p-2 sm:p-4 text-center sm:text-left">
                  <div className="text-[10px] sm:text-[11px] font-medium uppercase tracking-wider text-base-content/65 truncate">
                    {t("library.need_review", "need review")}
                  </div>
                  <div className="mt-0.5 sm:mt-1.5 text-lg sm:text-2xl font-black text-secondary">
                    {stats.need_review || 0}
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* Mobile & Tablet: Recently Read */}
          {!isXl && (
            <RecentlyReadPanel
              className="mt-0"
              items={recentReading}
              onOpen={(item) =>
                navigate(
                  `/reader/${item.book_id}${item.file_id ? `?file_id=${encodeURIComponent(item.file_id)}` : ""}`,
                )
              }
              t={t}
            />
          )}

          {showRandomShelf && (
            <HorizontalBookShelf
              title={t("library.random_books", "Random books")}
              subtitle={t(
                "library.random_books_hint",
                "Refresh the shelf when you want something unexpected.",
              )}
              icon={
                <span className="grid h-8 w-8 sm:h-10 sm:w-10 place-items-center rounded-lg sm:rounded-xl bg-secondary/10 text-secondary shrink-0">
                  <Shuffle className="h-4 w-4 sm:h-5 sm:w-5" aria-hidden="true" />
                </span>
              }
              books={randomBooks}
              onBookClick={openBookDetail}
              priority
              emptyMessage={t(
                "library.no_random_books",
                "Add books to get random suggestions.",
              )}
            />
          )}

          {showTopShelf && (
            <HorizontalBookShelf
              title={t("library.top_books", "Top books")}
              subtitle={t(
                "library.top_books_hint",
                "Most read books in your library.",
              )}
              icon={
                <span className="grid h-8 w-8 sm:h-10 sm:w-10 place-items-center rounded-lg sm:rounded-xl bg-primary/10 text-primary shrink-0">
                  <Flame className="h-4 w-4 sm:h-5 sm:w-5" aria-hidden="true" />
                </span>
              }
              onViewAll={() => handleNavClick("hot")}
              viewAllText={t("common.view_all", "View All")}
              books={topBooks}
              onBookClick={openBookDetail}
              priority={!showRandomShelf}
              emptyMessage={t(
                "library.no_top_books",
                "Books will appear here once they start getting reads.",
              )}
            />
          )}
          {pinnedHomeSmartFilters.map((sf) => (
            <SmartFilterShelf
              key={sf.id}
              filter={sf}
              onEdit={(filter) => {
                setEditingSmartFilter(filter);
                setShowSmartFilterModal(true);
              }}
              onDelete={(id) => deleteSmartFilter.mutate(id)}
              onBookClick={openBookDetail}
              onDragStart={(e) => handleDragStart(e, sf.id)}
              onDragOver={handleDragOver}
              onDrop={(e) => handleDrop(e, sf.id)}
            />
          ))}

          {/* Mobile & Tablet: Reading Activity / Heatmap */}
          {!isXl && hasPermission(user, "user.stats.read") && (
            <div className="rounded-xl border border-base-300 bg-base-100 p-4 shadow-sm">
              <div className="mb-3 flex items-center justify-between gap-2">
                <h2 className="flex items-center gap-1.5 text-xs font-bold text-base-content/85 whitespace-nowrap overflow-hidden text-ellipsis">
                  <Activity className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                  <span>{t("analytics.short_title", "Activity")}</span>
                </h2>
                <Link
                  to="/analytics"
                  className="text-xs font-semibold text-primary hover:underline shrink-0"
                >
                  {t("common.view_analytics", "Analytics →")}
                </Link>
              </div>
              <ReadingHeatmap />
            </div>
          )}
        </>
      )}

      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-2.5 sm:gap-4">
        <div className="flex flex-wrap gap-1.5 sm:gap-2">
          {availableChips.map((chip) => (
            <button
              type="button"
              key={chip}
              onClick={() => {
                setActiveChip(chip);
                const params = new URLSearchParams(location.search);
                if (chip === "All") {
                  params.delete("chip");
                } else {
                  params.set("chip", chip);
                }
                navigate(`/${params.toString() ? `?${params.toString()}` : ""}`, {
                  replace: true,
                });
              }}
              aria-pressed={effectiveChip === chip}
              className={`btn btn-xs sm:btn-sm rounded-full border-base-300 ${effectiveChip === chip ? "btn-primary" : "btn-ghost bg-base-100 hover:bg-base-200"}`}
            >
              {t(`library.${chip.toLowerCase().replace(" ", "_")}`, chip)}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2 w-full sm:w-auto">
          {user && (
            <button
              type="button"
              className="btn btn-sm btn-outline gap-1 shrink-0"
              onClick={() => {
                setSmartCollectionName(
                  search || activeCollection || activeNav || "",
                );
                setShowSaveSearchModal(true);
              }}
              title={t("library.save_search", "Save current search")}
              aria-label={t("library.save_search", "Save current search")}
            >
              <BookmarkPlus className="h-4 w-4" aria-hidden="true" />
              <span className="hidden sm:inline">
                {t("library.save_search", "Save current search")}
              </span>
            </button>
          )}
          <select
            className="select select-bordered select-sm w-full sm:w-auto bg-base-100"
            value={sort}
            aria-label={t("library.sort_books", "Sort books")}
            onChange={(e) => {
              const newSort = e.target.value as any;
              setSort(newSort);
              const params = new URLSearchParams(location.search);
              if (newSort && newSort !== "recently_added") {
                params.set("sort", newSort);
              } else {
                params.delete("sort");
              }
              navigate(`/${params.toString() ? `?${params.toString()}` : ""}`, {
                replace: true,
              });
            }}
          >
            <option value="recently_added">
              {t("library.recently_added", "Recently added")}
            </option>
            <option value="title_az">
              {t("library.title_az", "Title A-Z")}
            </option>
            <option value="series_order">
              {t("library.series_order", "Series order")}
            </option>
          </select>
        </div>
      </div>

      <section className="rounded-2xl bg-base-100 shadow-sm border border-base-200 p-3 sm:p-5">
        {!activeFacet && (
          <div className="mb-3 sm:mb-4 flex items-center justify-between gap-2.5 sm:gap-3">
            <div className="flex items-center gap-2.5 sm:gap-3">
              <span className="grid h-8 w-8 sm:h-10 sm:w-10 place-items-center rounded-lg sm:rounded-xl bg-primary/10 text-primary shrink-0">
                <LayoutGrid className="h-4 w-4 sm:h-5 sm:w-5" aria-hidden="true" />
              </span>
              <div>
                {isCatalogPage ? (
                  <h1 className="text-base sm:text-lg font-black">
                    {bookListTitle}
                  </h1>
                ) : (
                  <h2 className="text-base sm:text-lg font-black">
                    {bookListTitle}
                  </h2>
                )}
                <p className="text-xs sm:text-sm text-base-content/65">
                  {numberFormatter.format(books.length)}{" "}
                  {t("library.books_indexed", "books indexed")}
                </p>
              </div>
            </div>
          </div>
        )}

        {loading && books.length === 0 ? (
          <BookGridSkeleton count={12} />
        ) : books.length > 0 ? (
          <>
            <BookGrid
              books={books}
              onBookClick={openBookDetail}
              priorityCount={isCatalogPage ? 6 : 0}
            />
            {canPaginateList && (
              <div className="mt-8 flex justify-center">
                <button
                  type="button"
                  className="btn btn-primary btn-outline"
                  onClick={() =>
                    activeSmartFilterId
                      ? fetchNextSfBooks()
                      : fetchNextBooks()
                  }
                  disabled={isFetchingListMore}
                >
                  {isFetchingListMore ? (
                    <span className="loading loading-spinner loading-sm"></span>
                  ) : (
                    t("common.load_more", "Load more")
                  )}
                </button>
              </div>
            )}
          </>
        ) : (
          <div className="rounded-xl border border-dashed border-base-300 bg-base-100 p-12 text-center shadow-2xs">
            <BookOpen className="mx-auto mb-3 h-10 w-10 text-base-content/35" aria-hidden="true" />
            <p className="font-bold text-base-content/75">
              {t("library.no_books_found", "No books found")}
            </p>
            <p className="mt-1 text-sm text-base-content/65">
              {t(
                "library.no_books_found_hint",
                "Try another filter or add books to your library.",
              )}
            </p>
          </div>
        )}
      </section>
    </>
  );

  return (
    <div className="drawer lg:drawer-open bg-base-100 min-h-screen font-sans">
      <input
        id="main-drawer"
        type="checkbox"
        className="drawer-toggle"
        aria-label={t("common.toggle_sidebar", "Toggle sidebar")}
      />

      <div className="drawer-content flex flex-col h-screen overflow-hidden">
        <TopNav showSidebarToggle={true} />

        <div className="flex-1 overflow-y-auto p-3 sm:p-5 lg:p-6">
          <div
            className={`mx-auto grid w-full max-w-[1700px] grid-cols-1 gap-3 sm:gap-5 ${isCatalogPage || book_id ? "" : "xl:grid-cols-[minmax(0,1fr)_300px] 2xl:grid-cols-[minmax(0,1fr)_320px]"}`}
          >
            <main
              id="main-content"
              className="min-w-0 flex flex-col gap-3 sm:gap-5 animate-page-enter"
            >
              {book_id ? (
                <Suspense
                  fallback={
                    <div className="flex min-h-[50vh] items-center justify-center">
                      <span className="loading loading-spinner loading-lg text-primary" />
                    </div>
                  }
                >
                  <BookDetailPage />
                </Suspense>
              ) : isMetadataIndex ? (
                renderMetadataIndex()
              ) : (
                renderBookList()
              )}
            </main>

            {isXl && !isCatalogPage && !book_id && (
              <aside className="flex min-w-0 xl:sticky xl:top-0 xl:self-start flex-col gap-5">
                <RecentlyReadPanel
                  className="mt-0"
                  items={recentReading}
                  onOpen={(item) =>
                    navigate(
                      `/reader/${item.book_id}${item.file_id ? `?file_id=${encodeURIComponent(item.file_id)}` : ""}`,
                    )
                  }
                  t={t}
                />
                {hasPermission(user, "user.stats.read") && (
                  <div className="rounded-xl border border-base-300 bg-base-100 p-4 shadow-sm">
                    <div className="mb-3 flex items-center justify-between gap-2">
                      <h3 className="flex items-center gap-1.5 text-xs font-bold text-base-content/85 whitespace-nowrap overflow-hidden text-ellipsis">
                        <Activity className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                        <span>{t("analytics.short_title", "Activity")}</span>
                      </h3>
                      <Link
                        to="/analytics"
                        className="text-xs font-semibold text-primary hover:underline shrink-0"
                      >
                        {t("common.view_analytics", "Analytics →")}
                      </Link>
                    </div>
                    <ReadingHeatmap />
                  </div>
                )}
              </aside>
            )}
          </div>
        </div>
      </div>

      <LibrarySidebar
        t={t}
        user={user}
        primaryNavItems={primaryNavItems}
        facetSections={facetSections}
        secondaryNavItems={secondaryNavItems}
        collections={collections}
        activeNav={activeNav}
        activeFacet={activeFacet}
        activeCollection={activeCollection}
        onNavClick={handleNavClick}
        onCollectionClick={handleCollectionClick}
        onNewCollection={() => {
          setShowNewCollectionModal(true);
          setCollectionError("");
        }}
        hasMoreCollections={hasMoreCollections}
        onLoadMoreCollections={() => fetchNextCollections()}
        isFetchingMoreCollections={isFetchingMoreCollections}
        smartCollections={smartCollections}
        onSmartCollectionClick={handleSmartCollectionClick}
        onRenameSmartCollection={(id, name) => {
          const target = smartCollections.find((sc) => sc.id === id);
          if (target)
            renameSmartCollection.mutate({ id, name, rule: target.rule });
        }}
        onDeleteSmartCollection={(id) => deleteSmartCollection.mutate(id)}
        smartFilters={smartFilters}
        onSmartFilterClick={handleSmartFilterClick}
        onEditSmartFilter={(sf) => {
          setEditingSmartFilter(sf);
          setShowSmartFilterModal(true);
        }}
        onDeleteSmartFilter={(id) => deleteSmartFilter.mutate(id)}
        onNewSmartFilter={() => {
          setEditingSmartFilter(null);
          setShowSmartFilterModal(true);
        }}
        activeSmartFilterId={activeSmartFilterId || undefined}
      />

      {showSmartFilterModal && (
        <Suspense fallback={null}>
          <SmartFilterBuilderModal
            isOpen={showSmartFilterModal}
            onClose={() => {
              setShowSmartFilterModal(false);
              setEditingSmartFilter(null);
            }}
            filterToEdit={editingSmartFilter}
          />
        </Suspense>
      )}

      {isProfileModalOpen && user && (
        <Suspense fallback={null}>
          <UserProfile />
        </Suspense>
      )}

      {showNewCollectionModal && (
        <Suspense fallback={null}>
          <ClubSharingModal
            isOpen={showNewCollectionModal}
            onClose={() => setShowNewCollectionModal(false)}
            kind="collection"
            initialName={newCollectionName}
            accessRole="owner"
            isSubmitting={creatingCollection}
            onSaveSettings={handleCreateCollectionClub}
          />
        </Suspense>
      )}

      {showSaveSearchModal && (
        <dialog className="modal modal-open">
          <div className="modal-box max-w-md max-h-[80dvh] sm:max-h-[85vh] p-0 overflow-hidden flex flex-col">
            {/* Fixed Header */}
            <div className="px-4 sm:px-6 py-3.5 sm:py-4 border-b border-base-200 flex items-center justify-between gap-3 shrink-0 bg-base-100">
              <h3 className="font-bold text-base sm:text-lg leading-tight truncate">
                {t("library.save_search", "Save current search")}
              </h3>
              <button
                type="button"
                onClick={() => setShowSaveSearchModal(false)}
                className="btn btn-ghost btn-circle btn-sm -mr-1.5 text-base-content/70 hover:text-base-content shrink-0"
                aria-label={t("common.close", "Close")}
              >
                <X className="w-4 h-4 sm:w-5 sm:h-5 stroke-[2.5]" />
              </button>
            </div>

            {/* Scrollable Body */}
            <form
              onSubmit={(event) => {
                event.preventDefault();
                const name = smartCollectionName.trim();
                if (!name) return;
                createSmartCollection.mutate(
                  { name, rule: searchParams as SmartCollectionRule },
                  { onSuccess: () => setShowSaveSearchModal(false) },
                );
              }}
              className="p-4 sm:p-6 overflow-y-auto flex-1 min-h-0 flex flex-col gap-4"
            >
              <div className="flex flex-col gap-1.5 w-full">
                <label
                  htmlFor="smart-collection-name-input"
                  className="text-sm font-medium pl-1"
                >
                  {t("library.smart_collection_name", "Smart collection name")}
                </label>
                <input
                  id="smart-collection-name-input"
                  type="text"
                  className="input input-bordered w-full"
                  value={smartCollectionName}
                  onChange={(e) => setSmartCollectionName(e.target.value)}
                  required
                  autoFocus
                />
                <span className="text-xs text-base-content/65 pl-1">
                  {t(
                    "library.save_search_desc",
                    "Saves the current filters so you can reopen this exact view later.",
                  )}
                </span>
              </div>
              <div className="modal-action border-t border-base-200 pt-4 mt-6">
                <button
                  type="button"
                  onClick={() => setShowSaveSearchModal(false)}
                  className="btn btn-ghost"
                >
                  {t("common.cancel", "Cancel")}
                </button>
                <button
                  type="submit"
                  className="btn btn-primary"
                  disabled={
                    !smartCollectionName.trim() ||
                    createSmartCollection.isPending
                  }
                >
                  {t("common.save", "Save")}
                </button>
              </div>
            </form>
          </div>
          <form method="dialog" className="modal-backdrop" onClick={() => setShowSaveSearchModal(false)}>
            <button type="button">{t("common.close", "Close")}</button>
          </form>
        </dialog>
      )}
    </div>
  );
};
