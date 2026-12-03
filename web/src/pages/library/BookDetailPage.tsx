import React, { useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams } from "react-router-dom";
import {
  BookOpen,
  Calendar,
  Download,
  Tag,
  User,
  ArrowLeft,
  ListOrdered,
  Share2,
  Bookmark,
  BookmarkPlus,
  BookmarkMinus,
  Star,
  FolderPlus,
  FolderCheck,
  Check,
  Eye,
  Globe,
  Building,
  Play,
  RotateCcw,
  CloudDownload,
  CheckCircle2,
  Send,
  Layers,
  Copy,
  ListPlus,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import DOMPurify from "dompurify";
import { getMediaUrl } from "@/config/api";
import { bookService, featureService } from "@/services";
import {
  fileNameFromPath,
  formatTruncatedFilename,
  parseMetadata,
  toStringList,
} from "@/lib/bookDetail";
import { copyText } from "@/utils/clipboard";
import {
  InfoLine,
  ShareDialog,
  ReviewSection,
  TrackerMapCard,
  SendToKindleModal,
  SeriesBooksSection,
  AudiobookChaptersCard,
  HighlightsExportCard,
  ReadAlongCard,
} from "@/components/book-detail";
import { OfflineWarningModal, offlineWarningSuppressed } from "@/components/common/OfflineWarningModal";
import { NotFoundView } from "@/components/common/NotFoundView";
import { usePublicSettings } from "@/hooks/useSettings";
import { hasPermission } from "@/utils/permission";
import { toast } from "react-toastify";
import {
  useLibraryStore,
  useAuthStore,
  useGuestStore,
  useDownloadManagerStore,
} from "@/stores";
import { useShallow } from "zustand/react/shallow";
import {
  useBookQuery,
  useBookUserStateQuery,
  useDocumentTitle,
  useTrackerReadingProgressQuery,
  useBookEngagementStatsQuery,
  useToggleBookmarkMutation,
  useAddBookToCollectionMutation,
  useRemoveBookFromCollectionMutation,
  useOfflineBook,
  useBookSeriesQuery,
  useReadListsQuery,
  useAddReadListBookMutation,
} from "@/hooks";

const AUDIO_FILE_FORMATS = new Set(["mp3", "m4b", "m4a", "flac", "ogg", "wav", "aac"]);

export const BookDetailPage: React.FC = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { book_id } = useParams<{ book_id: string }>();
  const queryClient = useQueryClient();
  const { user } = useAuthStore(useShallow((state) => ({ user: state.user })));
  const publicSettings = usePublicSettings();

  const [shareOpen, setShareOpen] = useState(false);
  const [sendModalOpen, setSendModalOpen] = useState(false);
  const [imgError, setImgError] = useState(false);
  const { collections } = useLibraryStore(
    useShallow((state) => ({ collections: state.collections })),
  );
  const [copied, setCopied] = useState(false);
  const [selectedFileId, setSelectedFileId] = useState<string>("");
  const offline = useOfflineBook(book_id, selectedFileId || undefined);
  const { data: seriesContext } = useBookSeriesQuery(book_id || "");
  const [offlineWarningOpen, setOfflineWarningOpen] = useState(false);

  React.useEffect(() => {
    if (book_id) {
      void queryClient.invalidateQueries({
        queryKey: ["trackerReadingProgress", book_id],
      });
    }
  }, [book_id, queryClient]);

  const {
    data: book,
    isLoading: isBookLoading,
    error: bookError,
  } = useBookQuery(book_id || "");
  const { data: userState } = useBookUserStateQuery(book_id || "", !!user);
  const { data: readingProgress } = useTrackerReadingProgressQuery(
    book_id || "",
    !!user,
  );
  const { data: engagementData } = useBookEngagementStatsQuery(
    book_id || "",
    !!user,
  );

  useDocumentTitle(
    book?.title
      ? `${book.title}${book.author_name ? ` - ${book.author_name}` : ""}`
      : undefined,
  );

  // Single source of truth for the active file variant (dropdown == Read).
  const effectiveFileId =
    selectedFileId || readingProgress?.file_id || book?.files?.[0]?.id || "";

  // Chapter markers only apply to audio files; drives the audiobook card + reader cleanup.
  const hasAudioFile = !!book?.files?.some((file) =>
    AUDIO_FILE_FORMATS.has(file.format.toLowerCase()),
  );

  const toggleBookmarkMutation = useToggleBookmarkMutation(book_id || "");
  const addBookToColMutation = useAddBookToCollectionMutation(book_id || "");
  const readListsQuery = useReadListsQuery(!!user);
  const readLists = useMemo(
    () => readListsQuery.data?.pages.flatMap((page) => page.data || []) ?? [],
    [readListsQuery.data],
  );
  const addReadListBookMutation = useAddReadListBookMutation();
  const removeBookFromColMutation = useRemoveBookFromCollectionMutation(
    book_id || "",
  );
  const guestIsBookmarked = useGuestStore((state) =>
    book_id ? state.bookmarks.some((b) => b.book_id === book_id) : false,
  );
  const isBookmarked = user
    ? userState?.bookmarked || false
    : guestIsBookmarked;

  const meta = useMemo(
    () => (book ? parseMetadata(book.metadata_json) : {}),
    [book],
  );
  const sanitizedDescription = useMemo(
    () =>
      DOMPurify.sanitize(
        book?.description ||
          meta.description ||
          t("book.no_description", "No description available."),
      ),
    [book?.description, meta.description, t],
  );
  const tags = useMemo(() => toStringList(meta.subject), [meta.subject]);
  const seriesEntry = seriesContext?.series?.[0];
  const nextInSeries = seriesContext?.next;

  const guestPerms = publicSettings?.guest_permissions;
  const allowCollection = hasPermission(
    user,
    "book.collection",
    book?.library_id,
    guestPerms,
  );
  const allowBookmark = hasPermission(
    user,
    "book.bookmark",
    book?.library_id,
    guestPerms,
  );
  const allowShare = hasPermission(
    user,
    "book.share",
    book?.library_id,
    guestPerms,
  );
  const allowSendEmail = hasPermission(
    user,
    "book.send_email",
    book?.library_id,
    guestPerms,
  );
  const allowDownload = hasPermission(
    user,
    "book.download",
    book?.library_id,
    guestPerms,
  );
  const allowOffline = hasPermission(
    user,
    "book.offline",
    book?.library_id,
    guestPerms,
  );
  const offlineSizeBytes = (book?.files || []).find(
    (file) => file.id === (effectiveFileId || book?.files?.[0]?.id),
  )?.size_bytes;
  const allowReview = hasPermission(
    user,
    "book.review.create",
    book?.library_id,
    guestPerms,
  );
  const allowRead = hasPermission(
    user,
    "book.read",
    book?.library_id,
    guestPerms,
  );
  const allowStats = hasPermission(
    user,
    "user.stats.read",
    book?.library_id,
    guestPerms,
  );

  const showReads = allowStats && allowRead;
  const showDownloads = allowStats && allowDownload;
  const showBookmarks = allowStats && allowBookmark;
  const showCollections = allowStats && allowCollection;
  const showRating = allowStats && allowReview;
  const showShares = allowStats && allowShare;

  const hasAnyStatToShow =
    showReads ||
    showDownloads ||
    showBookmarks ||
    showCollections ||
    showRating ||
    showShares;

  const read_stats = userState?.read_stats || engagementData?.read_stats;
  const download_stats =
    userState?.download_stats || engagementData?.download_stats;
  const social_stats = userState?.social_stats || engagementData?.social_stats;
  const rating_summary =
    userState?.rating_summary ||
    (engagementData?.social_stats
      ? {
          book_id: book_id || "",
          rating_count: engagementData.social_stats.rating_count,
          average_rating: engagementData.social_stats.average_rating,
        }
      : undefined);

  const shareUrl = window.location.href;

  const handleShare = async () => {
    setShareOpen(true);
    if (book_id) {
      try {
        await featureService.recordShare(book_id);
        void queryClient.invalidateQueries({
          queryKey: ["bookUserState", book_id],
        });
        void queryClient.invalidateQueries({
          queryKey: ["bookEngagement", book_id],
        });
      } catch {
        // ignore
      }
    }
  };

  const handleCopy = async () => {
    try {
      const success = await copyText(shareUrl);
      if (success) {
        setCopied(true);
        if (book_id) {
          try {
            await featureService.recordShare(book_id);
            void queryClient.invalidateQueries({
              queryKey: ["bookUserState", book_id],
            });
            void queryClient.invalidateQueries({
              queryKey: ["bookEngagement", book_id],
            });
          } catch {
            // ignore
          }
        }
      }
      setTimeout(() => setCopied(false), 2000);
    } catch (err) {
      console.error("Failed to copy:", err);
    }
  };

  const isLoading = isBookLoading;

  if (isLoading) {
    return (
      <div className="w-full pb-8" aria-busy="true" aria-label={t("common.loading", "Loading...")}>
        <div className="flex items-center justify-between mb-4 mt-2">
          <div className="skeleton h-8 w-20 rounded-lg" />
          <div className="flex gap-2">
            <div className="skeleton h-8 w-24 rounded-lg" />
            <div className="skeleton h-8 w-24 rounded-lg" />
          </div>
        </div>
        <div className="flex flex-col md:flex-row gap-6 lg:gap-8">
          <div className="w-full md:w-1/3 lg:w-1/4 flex flex-col items-center gap-4">
            <div className="skeleton w-48 md:w-full aspect-2/3 rounded-xl" />
            <div className="skeleton w-full h-20 rounded-xl" />
          </div>
          <div className="w-full md:w-2/3 lg:w-3/4 flex flex-col gap-4">
            <div className="skeleton h-10 w-3/4 rounded-lg" />
            <div className="skeleton h-6 w-48 rounded-full" />
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4 my-2">
              <div className="skeleton h-12 w-full rounded-lg" />
              <div className="skeleton h-12 w-full rounded-lg" />
              <div className="skeleton h-12 w-full rounded-lg" />
              <div className="skeleton h-12 w-full rounded-lg" />
            </div>
            <div className="skeleton h-12 w-64 rounded-lg" />
            <div className="skeleton h-40 w-full rounded-xl mt-2" />
          </div>
        </div>
      </div>
    );
  }

  if (bookError || !book) {
    return (
      <NotFoundView
        type="book"
        onGoBack={() => {
          if (window.history.length > 1) {
            navigate(-1);
          } else {
            navigate("/");
          }
        }}
      />
    );
  }

  return (
    <div className="w-full pb-8 animate-page-enter">
      {/* Action Bar */}
      <div className="flex items-center justify-between mb-4 mt-2">
        <button
          type="button"
          onClick={() => navigate("/")}
          className="btn btn-ghost btn-sm"
          title={t("common.back", "Back")}
          aria-label={t("common.back", "Back")}
        >
          <ArrowLeft className="w-4 h-4 mr-1" aria-hidden="true" />
          {t("common.back", "Back")}
        </button>

        <div className="flex items-center gap-1">
          {allowCollection && (
            <div className="dropdown dropdown-center sm:dropdown-end">
              <button
                type="button"
                className={`btn btn-ghost btn-sm ${(userState?.collections?.length || 0) > 0 ? "text-primary" : ""}`}
                title={t("book.collection", "Collection")}
                aria-label={t("book.collection", "Collection")}
                aria-haspopup="menu"
              >
                {(userState?.collections?.length || 0) > 0 ? (
                  <FolderCheck className="w-4 h-4" aria-hidden="true" />
                ) : (
                  <FolderPlus className="w-4 h-4" aria-hidden="true" />
                )}
                <span className="hidden sm:inline ml-1">
                  {t("book.collection", "Collection")}
                </span>
              </button>
              <ul
                tabIndex={0}
                className="dropdown-content z-50 menu p-2 shadow-xl bg-base-100 rounded-2xl w-52 sm:w-56 max-w-[calc(100vw-2rem)] border border-base-200 mt-1.5 max-h-60 overflow-y-auto"
              >
                {collections.length === 0 && (
                  <li className="px-4 py-2 text-sm text-base-content/50 text-center">
                    {t("library.no_collections", "No collections")}
                  </li>
                )}
                {collections.map((col) => {
                  const isInCol = userState?.collections?.includes(col.id);
                  return (
                    <li key={col.id}>
                      <button
                        type="button"
                        onClick={() => {
                          (document.activeElement as HTMLElement)?.blur();
                          if (isInCol) {
                            removeBookFromColMutation.mutate(col.id, {
                              onError: (err: any) => {
                                toast.error(
                                  err.message ||
                                    t(
                                      "error.unknown",
                                      "An unknown error occurred",
                                    ),
                                );
                              },
                            });
                          } else {
                            addBookToColMutation.mutate(col.id, {
                              onError: (err: any) => {
                                toast.error(
                                  err.message ||
                                    t(
                                      "error.unknown",
                                      "An unknown error occurred",
                                    ),
                                );
                              },
                            });
                          }
                        }}
                        className={isInCol ? "text-primary bg-primary/10" : ""}
                      >
                        {isInCol ? (
                          <Check className="w-4 h-4 mr-1" />
                        ) : (
                          <span className="w-4 mr-1 inline-block"></span>
                        )}
                        <span className="truncate">{col.name}</span>
                      </button>
                    </li>
                  );
                })}
              </ul>
            </div>
          )}
          {allowCollection && (
            <div className="dropdown dropdown-center sm:dropdown-end">
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                title={t("library.readlists", "Read Lists")}
                aria-label={t("library.readlists", "Read Lists")}
                aria-haspopup="menu"
              >
                <ListOrdered className="w-4 h-4" aria-hidden="true" />
                <span className="hidden sm:inline ml-1">
                  {t("library.readlists", "Read Lists")}
                </span>
              </button>
              <ul
                tabIndex={0}
                className="dropdown-content z-50 menu p-2 shadow-xl bg-base-100 rounded-2xl w-52 sm:w-56 max-w-[calc(100vw-2rem)] border border-base-200 mt-1.5 max-h-60 overflow-y-auto"
              >
                {readLists.length === 0 && (
                  <li className="px-4 py-2 text-sm text-base-content/50 text-center">
                    {t("library.readlist_empty_short", "No read lists")}
                  </li>
                )}
                {readLists.map((list) => (
                  <li key={list.id}>
                    <button
                      type="button"
                      onClick={() => {
                        (document.activeElement as HTMLElement)?.blur();
                        if (book_id) {
                          addReadListBookMutation.mutate({
                            id: list.id,
                            bookId: book_id,
                          });
                        }
                      }}
                    >
                      <span className="truncate">{list.name}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
          {allowBookmark && (
            <button
              type="button"
              onClick={() => {
                if (!user) {
                  if (book_id) {
                    const added = useGuestStore
                      .getState()
                      .toggleBookmark(book_id);
                    toast.success(
                      added
                        ? t("book.bookmark_updated", "Bookmarked locally")
                        : t("book.bookmark_updated", "Removed local bookmark"),
                    );
                  }
                  return;
                }
                toggleBookmarkMutation.mutate(!isBookmarked, {
                  onSuccess: () => {
                    toast.success(
                      t(
                        "book.bookmark_updated",
                        "Bookmark updated successfully",
                      ),
                    );
                  },
                  onError: (err: any) => {
                    toast.error(
                      err.message ||
                        t("error.unknown", "An unknown error occurred"),
                    );
                  },
                });
              }}
              className={`btn btn-ghost btn-sm ${isBookmarked ? "text-primary" : ""}`}
              disabled={user ? toggleBookmarkMutation.isPending : false}
              title={
                isBookmarked
                  ? t("book.remove_bookmark", "Remove Bookmark")
                  : t("book.add_bookmark", "Bookmark")
              }
              aria-label={
                isBookmarked
                  ? t("book.remove_bookmark", "Remove Bookmark")
                  : t("book.add_bookmark", "Bookmark")
              }
            >
              {isBookmarked ? (
                <BookmarkMinus className="w-4 h-4" aria-hidden="true" />
              ) : (
                <BookmarkPlus className="w-4 h-4" aria-hidden="true" />
              )}
              <span className="hidden sm:inline ml-1">
                {isBookmarked
                  ? t("book.remove_bookmark", "Remove Bookmark")
                  : t("book.add_bookmark", "Bookmark")}
              </span>
            </button>
          )}
          {allowSendEmail && (
            <button
              type="button"
              onClick={() => setSendModalOpen(true)}
              className="btn btn-ghost btn-sm"
              title={t("send_to_device", "Send to Device")}
              aria-label={t("send_to_device", "Send to Device")}
            >
              <Send className="w-4 h-4" aria-hidden="true" />
              <span className="hidden sm:inline ml-1">
                {t("send_to_device", "Send to Device")}
              </span>
            </button>
          )}
          {allowShare && (
            <button
              type="button"
              onClick={handleShare}
              className="btn btn-ghost btn-sm"
              title={t("common.share", "Share")}
              aria-label={t("common.share", "Share")}
            >
              <Share2 className="w-4 h-4" aria-hidden="true" />
              <span className="hidden sm:inline ml-1">
                {t("common.share", "Share")}
              </span>
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-col md:flex-row gap-6 lg:gap-8">
        {/* Left Pane - Cover & Stats */}
        <div className="w-full md:w-1/3 lg:w-1/4 flex flex-col items-center gap-6">
          <div className="w-48 md:w-full aspect-2/3 rounded-xl overflow-hidden shadow-xl border border-base-200 bg-base-200 relative group transition-shadow duration-300">
            {book.cover_url && !imgError ? (
              <img
                src={getMediaUrl(book.cover_url, book.id, book.updated_at)}
                alt={book.title}
                width={280}
                height={420}
                draggable={false}
                loading="eager"
                fetchPriority="high"
                decoding="async"
                onError={() => setImgError(true)}
                className="w-full h-full object-cover transition-transform duration-500 ease-[cubic-bezier(0.16,1,0.3,1)] group-hover:scale-105"
              />
            ) : (
              <div className="w-full h-full flex flex-col items-center justify-center text-base-content/30 p-4 text-center bg-linear-to-br from-base-200 to-base-300">
                <BookOpen className="w-12 h-12 mb-2 opacity-50" />
                <span className="text-sm font-medium">{book.title}</span>
              </div>
            )}
          </div>

          {/* Engagement Stats */}
          {hasAnyStatToShow && (
            <div className="w-full grid grid-cols-3 gap-2 text-center bg-base-100 p-3 rounded-xl border border-base-200 shadow-2xs">
              {showReads && (
                <div className="flex flex-col items-center p-1">
                  <Eye className="w-4 h-4 text-primary mb-1" />
                  <span className="font-bold text-base">
                    {read_stats?.total_open_count || 0}
                  </span>
                  <span className="text-[11px] text-base-content/60">
                    {t("book.reads", "Reads")}
                  </span>
                </div>
              )}
              {showDownloads && (
                <div className="flex flex-col items-center p-1">
                  <Download className="w-4 h-4 text-secondary mb-1" />
                  <span className="font-bold text-base">
                    {download_stats?.total_download_count || 0}
                  </span>
                  <span className="text-[11px] text-base-content/60">
                    {t("book.downloads", "Downloads")}
                  </span>
                </div>
              )}
              {showBookmarks && (
                <div className="flex flex-col items-center p-1">
                  <Bookmark className="w-4 h-4 text-accent mb-1" />
                  <span className="font-bold text-base">
                    {social_stats?.bookmark_count || 0}
                  </span>
                  <span className="text-[11px] text-base-content/60">
                    {t("book.bookmarks", "Bookmarks")}
                  </span>
                </div>
              )}
              {showCollections && (
                <div className="flex flex-col items-center p-1">
                  <FolderPlus className="w-4 h-4 text-success mb-1" />
                  <span className="font-bold text-base">
                    {social_stats?.collection_count ??
                      userState?.collections?.length ??
                      0}
                  </span>
                  <span className="text-[11px] text-base-content/60">
                    {t("book.collections", "Collections")}
                  </span>
                </div>
              )}
              {showRating && (
                <div className="flex flex-col items-center p-1">
                  <Star className="w-4 h-4 text-warning mb-1" />
                  <span className="font-bold text-base">
                    {rating_summary?.average_rating
                      ? rating_summary.average_rating.toFixed(1)
                      : "0.0"}
                  </span>
                  <span className="text-[11px] text-base-content/60">
                    {rating_summary?.rating_count
                      ? `(${rating_summary.rating_count})`
                      : t("book.rating", "Rating")}
                  </span>
                </div>
              )}
              {showShares && (
                <div className="flex flex-col items-center p-1">
                  <Share2 className="w-4 h-4 text-info mb-1" />
                  <span className="font-bold text-base">
                    {social_stats?.share_count || 0}
                  </span>
                  <span className="text-[11px] text-base-content/60">
                    {t("common.share", "Shares")}
                  </span>
                </div>
              )}
            </div>
          )}
        </div>

        {/* Right Pane - Details & Files & Reviews */}
        <div className="w-full md:w-2/3 lg:w-3/4 flex flex-col gap-4">
          <div>
            <div className="flex items-start gap-2 mb-2">
              <h1 className="text-3xl md:text-4xl font-extrabold text-base-content leading-tight wrap-break-word">
                {book.title}
              </h1>
              <button
                type="button"
                onClick={async (e) => {
                  e.stopPropagation();
                  try {
                    const ok = await copyText(book.title);
                    if (ok) {
                      toast.success(
                        t(
                          "book.title_copied",
                          "Book title copied to clipboard",
                        ),
                      );
                    }
                  } catch (err) {
                    console.error("Failed to copy book title:", err);
                  }
                }}
                className="btn btn-ghost btn-circle btn-sm shrink-0 text-base-content/40 hover:text-primary hover:bg-primary/10 mt-1"
                title={t("book.copy_title", "Copy book title")}
                aria-label={t("book.copy_title", "Copy book title")}
              >
                <Copy className="w-4 h-4" />
              </button>
            </div>
            {seriesEntry && (
              <Link
                to={`/?nav=series&facet=series&facet_id=${encodeURIComponent(seriesEntry.series_id)}&name=${encodeURIComponent(seriesEntry.series_name)}`}
                className="badge badge-primary badge-outline mt-1 mb-2 text-sm px-3 py-1.5 h-auto text-left whitespace-normal leading-tight hover:bg-primary hover:text-primary-content max-w-full inline-flex items-center gap-1.5 transition-colors shadow-2xs"
                title={`${seriesEntry.series_name}${seriesEntry.series_index ? ` #${seriesEntry.series_index}` : ""}`}
              >
                <Layers className="w-3.5 h-3.5 shrink-0 opacity-70" aria-hidden="true" />
                <span className="wrap-break-word line-clamp-2">
                  {seriesEntry.series_name}{" "}
                  {seriesEntry.series_index
                    ? `#${seriesEntry.series_index}`
                    : ""}
                </span>
              </Link>
            )}
          </div>

          {/* Tags immediately below title */}
          {tags.length > 0 && (
            <div className="flex flex-wrap gap-2 my-1 max-w-full">
              {tags.map((tag) => (
                <Link
                  key={tag}
                  to={`/?nav=tags&facet=tag&name=${encodeURIComponent(tag)}`}
                  className="badge badge-secondary badge-outline px-2.5 py-1.5 font-medium text-xs hover:bg-secondary hover:text-secondary-content transition-colors shadow-2xs h-auto inline-flex items-center gap-1 max-w-full"
                  title={tag}
                >
                  <Tag className="w-3 h-3 opacity-70 shrink-0" aria-hidden="true" />
                  <span className="wrap-break-word line-clamp-2">{tag}</span>
                </Link>
              ))}
            </div>
          )}

          {/* Author, Publisher, Language Info */}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-x-8 gap-y-3 my-4">
            {/* Author */}
            {(() => {
              const authorVal = book.author_name || meta.creator;
              return (
                <InfoLine
                  icon={<User />}
                  label={t("book.author", "Author")}
                  value={
                    authorVal ? (
                      <Link
                        to={`/?nav=authors&facet=author${book.author_id ? `&facet_id=${encodeURIComponent(book.author_id)}` : ""}&name=${encodeURIComponent(authorVal)}`}
                        className="text-primary font-medium text-sm hover:underline"
                      >
                        {authorVal}
                      </Link>
                    ) : (
                      <span className="text-base-content/60 font-medium text-sm">
                        {t("common.unknown", "Unknown")}
                      </span>
                    )
                  }
                />
              );
            })()}

            {/* Publisher */}
            {(() => {
              const publisherVal = meta.publisher;
              return (
                <InfoLine
                  icon={<Building />}
                  label={t("book.publisher", "Publisher")}
                  value={
                    publisherVal ? (
                      <Link
                        to={`/?nav=publishers&facet=publisher&name=${encodeURIComponent(publisherVal)}`}
                        className="text-primary font-medium text-sm hover:underline"
                      >
                        {publisherVal}
                      </Link>
                    ) : (
                      <span className="text-base-content/60 font-medium text-sm">
                        {t("common.unknown", "Unknown")}
                      </span>
                    )
                  }
                />
              );
            })()}

            {/* Date */}
            {(() => {
              const dateVal = meta.date;
              return (
                <InfoLine
                  icon={<Calendar />}
                  label={t("book.date", "Published Date")}
                  value={
                    dateVal ? (
                      <span className="text-base-content/90 font-medium text-sm">
                        {dateVal}
                      </span>
                    ) : (
                      <span className="text-base-content/60 font-medium text-sm">
                        {t("common.unknown", "Unknown")}
                      </span>
                    )
                  }
                />
              );
            })()}

            {/* Language */}
            {(() => {
              const langVal = meta.language;
              return (
                <InfoLine
                  icon={<Globe />}
                  label={t("book.language", "Language")}
                  value={
                    langVal ? (
                      <Link
                        to={`/?nav=languages&facet=language&name=${encodeURIComponent(langVal)}`}
                        className="text-primary font-medium text-sm hover:underline uppercase"
                      >
                        {langVal}
                      </Link>
                    ) : (
                      <span className="text-base-content/60 font-medium text-sm">
                        {t("common.unknown", "Unknown")}
                      </span>
                    )
                  }
                />
              );
            })()}
          </div>

          {/* Helper for smart file truncation: e.g. "Tap 09 - After...epub" */}
          {(() => {
            const hasReadingHistory = Boolean(
              user &&
              readingProgress &&
              (readingProgress.chapter_id ||
                typeof readingProgress.chapter_index === "number"),
            );

            return (
              <div className="flex flex-col gap-2.5 my-3 w-full">
                {/* Row 1: Primary Action & Smart Truncated File Dropdown */}
                <div className="flex flex-wrap items-center gap-2.5 w-full">
                  {/* Primary Read CTA */}
                  {allowRead && (
                    <button
                      type="button"
                      onClick={() =>
                        navigate(
                          `/reader/${encodeURIComponent(book.id)}?file_id=${encodeURIComponent(
                            effectiveFileId,
                          )}`,
                        )
                      }
                      className="btn btn-primary btn-md gap-2 font-bold text-sm px-6 shadow-xs shrink-0"
                      disabled={!book.files?.length}
                    >
                      {hasReadingHistory ? (
                        <>
                          <Play className="w-4 h-4 fill-current shrink-0" aria-hidden="true" />
                          <span className="whitespace-nowrap">
                            {t("reader.continue_reading", "Continue Reading")}
                          </span>
                        </>
                      ) : (
                        <>
                          <BookOpen className="w-4 h-4 shrink-0" aria-hidden="true" />
                          <span className="whitespace-nowrap">
                            {t("reader.read", "Read Now")}
                          </span>
                        </>
                      )}
                    </button>
                  )}

                  {/* Smart Truncated File Format Dropdown */}
                  <select
                    className="select select-bordered select-md font-medium max-w-52.5 shrink-0"
                    value={effectiveFileId}
                    aria-label={t("book.select_file_variant", "Select book file format")}
                    onChange={(e) => setSelectedFileId(e.target.value)}
                  >
                    {(book.files || []).map((file) => {
                      return (
                        <option
                          key={file.id}
                          value={file.id}
                          title={fileNameFromPath(file.path)}
                        >
                          {formatTruncatedFilename(file.path, 22)}
                        </option>
                      );
                    })}
                  </select>
                </div>

                {/* Reading Progress Subtitle Line (Dedicated Pill Bar) */}
                {hasReadingHistory && readingProgress && (
                  <div className="flex items-center gap-2 text-xs text-base-content/75 font-medium px-3 py-1.5 bg-base-200/60 rounded-lg w-fit max-w-full">
                    <span className="badge badge-primary badge-sm font-bold text-[10px] px-2 py-0.5 shrink-0">
                      {typeof readingProgress.progress_percent === "number" &&
                      readingProgress.progress_percent > 0
                        ? `${readingProgress.progress_percent}%`
                        : "0%"}
                    </span>
                    <span
                      className="truncate max-w-112.5"
                      title={readingProgress.chapter_title || undefined}
                    >
                      <span className="opacity-70 mr-1">
                        {t("reader.reading_chapter", "Currently at")}:
                      </span>
                      <strong className="text-base-content font-semibold">
                        {readingProgress.chapter_title ||
                          t("reader.chapter_num", "Chapter {{num}}", {
                            num: (readingProgress.chapter_index || 0) + 1,
                          })}
                      </strong>
                    </span>
                  </div>
                )}

                {/* Row 2: Secondary Utility Action Buttons Bar */}
                <div className="flex flex-wrap items-center gap-2.5 pt-1.5">
                  {allowRead && hasReadingHistory && (
                    <button
                      type="button"
                      onClick={() =>
                        navigate(
                          `/reader/${encodeURIComponent(book.id)}?file_id=${encodeURIComponent(
                            effectiveFileId,
                          )}&start_over=true`,
                        )
                      }
                      className="btn btn-outline btn-md h-10 min-h-10 px-4 text-sm font-medium gap-2"
                      disabled={!book.files?.length}
                      title={t(
                        "reader.read_from_beginning",
                        "Start from Beginning",
                      )}
                    >
                      <RotateCcw className="w-4 h-4 shrink-0" aria-hidden="true" />
                      <span>{t("reader.start_over", "Start Over")}</span>
                    </button>
                  )}

                  {allowRead && allowOffline && (
                    <button
                      type="button"
                      className="btn btn-outline btn-md h-10 min-h-10 px-4 text-sm font-medium gap-2"
                      disabled={
                        offline.status === "downloading" ||
                        offline.status === "unknown"
                      }
                      onClick={() => {
                        if (offline.status === "ready") {
                          void offline.remove();
                        } else if (offlineWarningSuppressed()) {
                          void offline.download();
                        } else {
                          setOfflineWarningOpen(true);
                        }
                      }}
                      title={offline.error || undefined}
                    >
                      {offline.status === "downloading" ? (
                        <>
                          <span className="loading loading-spinner loading-xs" />
                          <span>{offline.progress}%</span>
                        </>
                      ) : offline.status === "ready" ? (
                        <>
                          <CheckCircle2 className="w-4 h-4 text-success shrink-0" aria-hidden="true" />
                          <span>
                            {t("offline.remove", "Remove offline copy")}
                          </span>
                        </>
                      ) : (
                        <>
                          <CloudDownload className="w-4 h-4 shrink-0" aria-hidden="true" />
                          <span>{t("offline.save", "Save for offline")}</span>
                        </>
                      )}
                    </button>
                  )}

                  {allowDownload && (
                    <>
                      <a
                        href={bookService.getDownloadUrl(
                          book.id,
                          effectiveFileId,
                        )}
                        className="btn btn-outline btn-md h-10 min-h-10 px-4 text-sm font-medium gap-2"
                        download
                        onClick={(e) => {
                          if (!book.files?.length) e.preventDefault();
                          setTimeout(() => {
                            void queryClient.invalidateQueries({
                              queryKey: ["bookUserState", book_id],
                            });
                            void queryClient.invalidateQueries({
                              queryKey: ["bookEngagement", book_id],
                            });
                          }, 1000);
                        }}
                      >
                        <Download className="w-4 h-4 shrink-0" aria-hidden="true" />
                        <span>{t("common.download", "Download")}</span>
                      </a>

                      <button
                        type="button"
                        className="btn btn-outline btn-md h-10 min-h-10 px-4 text-sm font-medium gap-2"
                        onClick={() => {
                          if (!book.files?.length) return;
                          const file =
                            book.files.find((f) => f.id === effectiveFileId) ||
                            book.files[0];
                          const { addDownload } =
                            useDownloadManagerStore.getState();
                          addDownload({
                            bookId: book.id,
                            fileId: file?.id,
                            title: book.title,
                            coverUrl: book.cover_url,
                            format: file?.format || "EPUB",
                            sizeBytes: file?.size_bytes,
                          });
                          toast.success(
                            t(
                              "download_manager.added_to_queue",
                              'Added "{{title}}" to download queue',
                              {
                                title: book.title,
                              },
                            ),
                          );
                        }}
                        title={t(
                          "download_manager.add_to_queue",
                          "Add to download queue",
                        )}
                      >
                        <ListPlus className="w-4 h-4 shrink-0" aria-hidden="true" />
                        <span>
                          {t(
                            "download_manager.add_to_queue_btn",
                            "Add to Queue",
                          )}
                        </span>
                      </button>
                    </>
                  )}
                </div>
              </div>
            );
          })()}

          {/* Synopsis */}
          <div className="mt-4">
            <h2 className="text-xl font-bold mb-3 flex items-center gap-2">
              {t("book.description", "Synopsis")}
            </h2>
            <div
              className="prose prose-sm md:prose-base dark:prose-invert max-w-none text-base-content/80 leading-relaxed"
              dangerouslySetInnerHTML={{
                __html: sanitizedDescription,
              }}
            />
          </div>

          {/* Books in Same Series Section */}
          {seriesEntry && (
            <SeriesBooksSection
              currentBookId={book.id!}
              seriesId={seriesEntry.series_id}
              seriesName={seriesEntry.series_name}
              seriesIndex={seriesEntry.series_index}
            />
          )}

          {nextInSeries && (
            <div className="pt-2 border-t border-base-200 mt-2">
              <p className="text-xs font-semibold uppercase tracking-wide opacity-60 mb-2">
                {t("book.next_in_series", "Next in series")}
              </p>
              <Link
                to={`/books/${encodeURIComponent(nextInSeries.book_id)}`}
                className="flex items-center gap-3 w-full text-left p-3 rounded-xl border border-base-300 bg-base-100 hover:border-primary transition-colors"
              >
                {nextInSeries.cover_url ? (
                  <img
                    src={getMediaUrl(nextInSeries.cover_url)}
                    alt=""
                    width={40}
                    height={56}
                    loading="lazy"
                    decoding="async"
                    className="w-10 h-14 object-cover rounded shrink-0"
                  />
                ) : (
                  <BookOpen className="w-6 h-6 opacity-50 shrink-0" aria-hidden="true" />
                )}
                <div className="min-w-0">
                  <p className="text-sm font-medium truncate">
                    {nextInSeries.title}
                  </p>
                  <p className="text-xs opacity-60 truncate">
                    {nextInSeries.series_name}
                    {nextInSeries.series_index
                      ? ` #${nextInSeries.series_index}`
                      : ""}
                  </p>
                </div>
              </Link>
            </div>
          )}

          {/* Reviews Section */}
          <div className="pt-2 border-t border-base-200 mt-2">
            <TrackerMapCard book_id={book.id!} title={book.title} />
          </div>

          {/* Highlights export Section — text books only; audio has nothing to highlight. */}
          {!hasAudioFile && (
            <div className="pt-2 border-t border-base-200 mt-2">
              <HighlightsExportCard book_id={book.id!} />
            </div>
          )}

          {/* Audiobook chapters Section */}
          {hasAudioFile && (
            <div className="pt-2 border-t border-base-200 mt-2">
              <AudiobookChaptersCard
                book_id={book.id!}
                hasAudio={hasAudioFile}
              />
            </div>
          )}

          {/* Read-Along eBook + Audiobook Pairing Section */}
          <div className="pt-2 border-t border-base-200 mt-2">
            <ReadAlongCard
              bookId={book.id!}
              hasAudio={hasAudioFile}
              ebookFileId={!hasAudioFile ? effectiveFileId || undefined : undefined}
            />
          </div>

          {allowReview && (
            <div className="pt-2 border-t border-base-200 mt-2">
              <ReviewSection
                book_id={book.id!}
                userReview={userState?.my_review}
              />
            </div>
          )}
        </div>
      </div>

      {allowShare && shareOpen && (
        <ShareDialog
          open={shareOpen}
          book={book}
          shareUrl={shareUrl}
          copied={copied}
          t={t}
          onClose={() => setShareOpen(false)}
          onCopy={handleCopy}
        />
      )}

      {allowSendEmail && sendModalOpen && (
        <SendToKindleModal
          open={sendModalOpen}
          book={book}
          t={t}
          onClose={() => setSendModalOpen(false)}
        />
      )}

      {offlineWarningOpen && (
        <OfflineWarningModal
          open={offlineWarningOpen}
          title={book.title}
          sizeBytes={offlineSizeBytes}
          onCancel={() => setOfflineWarningOpen(false)}
          onConfirm={() => {
            setOfflineWarningOpen(false);
            void offline.download();
          }}
        />
      )}
    </div>
  );
};
