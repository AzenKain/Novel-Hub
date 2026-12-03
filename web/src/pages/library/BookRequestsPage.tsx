import { DeleteConfirmModal } from "@/components/admin/books/DeleteConfirmModal";
import { TopNav } from "@/components/common/TopNav";
import {
  useBookRequestsQuery,
  useCreateBookRequestMutation,
  useDeleteBookRequestMutation,
} from "@/hooks";
import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import { metadataService } from "@/services";
import type { BookRequest, BookRequestStatus, OnlineMetadataResult } from "@/types";
import {
  ArrowLeft,
  BookOpen,
  BookPlus,
  CheckCircle2,
  Clock,
  Globe,
  Loader2,
  Search,
  Send,
  Trash2,
  XCircle,
} from "lucide-react";
import React, { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { toast } from "react-toastify";

function statusBadgeClass(status: BookRequestStatus): string {
  switch (status) {
    case "approved":
      return "badge-info";
    case "fulfilled":
      return "badge-success";
    case "rejected":
      return "badge-error";
    default:
      return "badge-warning";
  }
}

export const BookRequestsPage: React.FC = () => {
  const { t } = useTranslation();
  useDocumentTitle(t("requests.title", "Book Requests & Wishlist"));
  const [statusFilter, setStatusFilter] = useState<BookRequestStatus | "">("");

  const [lookupQuery, setLookupQuery] = useState("");
  const [lookupSource, setLookupSource] = useState("auto");
  const [lookupResults, setLookupResults] = useState<OnlineMetadataResult[]>(
    [],
  );
  const [searchingOnline, setSearchingOnline] = useState(false);

  const [title, setTitle] = useState("");
  const [author, setAuthor] = useState("");
  const [series, setSeries] = useState("");
  const [language, setLanguage] = useState("");
  const [coverUrl, setCoverUrl] = useState("");
  const [description, setDescription] = useState("");
  const [source, setSource] = useState("");
  const [note, setNote] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<BookRequest | null>(null);

  const requestsQuery = useBookRequestsQuery({
    scope: "mine",
    status: statusFilter,
    limit: 50,
    offset: 0,
  });
  const createMutation = useCreateBookRequestMutation();
  const deleteMutation = useDeleteBookRequestMutation();

  const handleSearchOnline = async (e?: React.SyntheticEvent) => {
    if (e) e.preventDefault();
    if (!lookupQuery.trim()) return;
    setSearchingOnline(true);
    try {
      const results = await metadataService.searchOnline(
        lookupQuery.trim(),
        lookupSource,
      );
      setLookupResults(results || []);
      if (!results || results.length === 0) {
        toast.info(
          t(
            "requests.lookup_no_results",
            "No online matches found — you can fill in details manually.",
          ),
        );
      }
    } catch (err) {
      toast.error(
        err instanceof Error
          ? err.message
          : t("requests.lookup_failed", "Online lookup failed"),
      );
    } finally {
      setSearchingOnline(false);
    }
  };

  const applyLookupResult = (item: OnlineMetadataResult) => {
    setTitle(item.title || "");
    setAuthor(item.creator || "");
    setLanguage(item.language || "");
    setCoverUrl(item.cover_image || "");
    setDescription(item.description || "");
    setSource(lookupSource);
    setLookupResults([]);
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    createMutation.mutate(
      {
        title: title.trim(),
        author: author.trim() || undefined,
        series: series.trim() || undefined,
        language: language.trim() || undefined,
        cover_url: coverUrl.trim() || undefined,
        description: description.trim() || undefined,
        source: source.trim() || undefined,
        note: note.trim() || undefined,
      },
      {
        onSuccess: () => {
          setTitle("");
          setAuthor("");
          setSeries("");
          setLanguage("");
          setCoverUrl("");
          setDescription("");
          setSource("");
          setNote("");
        },
      },
    );
  };

  const requests = requestsQuery.data?.data || [];

  return (
    <div className="min-h-screen bg-base-200/40 pb-16">
      <TopNav alwaysShowLogo />
      <main
        id="main-content"
        className="mx-auto max-w-6xl px-4 py-4 sm:py-6 sm:px-6 space-y-5 sm:space-y-6"
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <Link
              to="/"
              className="btn btn-ghost btn-sm btn-circle shrink-0"
              aria-label={t("library.back_to_library", "Back to Library")}
              title={t("library.back_to_library", "Back to Library")}
            >
              <ArrowLeft className="h-4 w-4" aria-hidden="true" />
            </Link>
            <div className="min-w-0">
              <h1 className="text-xl sm:text-2xl font-black tracking-tight flex items-center gap-2">
                <BookPlus className="h-5 w-5 sm:h-6 sm:w-6 text-primary shrink-0" />
                <span className="truncate">
                  {t("requests.title", "Book Requests & Wishlist")}
                </span>
              </h1>
              <p className="text-xs text-base-content/60">
                {t(
                  "requests.subtitle",
                  "Request missing books or search online catalogs to auto-fill details.",
                )}
              </p>
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 sm:gap-6 items-start">
          {/* Request Submission + Online Metadata Lookup */}
          <div className="lg:col-span-5 rounded-2xl border border-base-200 bg-base-100 p-4 sm:p-5 shadow-xs space-y-4">
            <h2 className="text-base font-bold flex items-center gap-2">
              <Globe className="h-4 w-4 text-primary shrink-0" />
              {t("requests.new_request", "New Book Request")}
            </h2>

            <form onSubmit={handleSearchOnline} className="space-y-2">
              <label
                htmlFor="request-lookup-query"
                className="text-xs font-medium text-base-content/70 block"
              >
                {t(
                  "requests.lookup_label",
                  "Quick lookup (Google Books / OpenLibrary / AniList)",
                )}
              </label>
              <div className="flex flex-col sm:flex-row gap-2">
                <input
                  id="request-lookup-query"
                  type="text"
                  className="input input-bordered input-sm w-full sm:flex-1 min-w-0"
                  placeholder={t(
                    "requests.lookup_placeholder",
                    "Search title, author, or ISBN...",
                  )}
                  value={lookupQuery}
                  onChange={(e) => setLookupQuery(e.target.value)}
                />
                <div className="flex gap-2 shrink-0">
                  <select
                    className="select select-bordered select-sm flex-1 sm:flex-initial"
                    value={lookupSource}
                    aria-label={t("common.source", "Metadata lookup source")}
                    onChange={(e) => setLookupSource(e.target.value)}
                  >
                    <option value="auto">{t("common.auto", "Auto")}</option>
                    <option value="google">Google Books</option>
                    <option value="openlibrary">OpenLibrary</option>
                    <option value="anilist">AniList</option>
                  </select>
                  <button
                    type="submit"
                    className="btn btn-sm btn-secondary shrink-0"
                    disabled={!lookupQuery.trim() || searchingOnline}
                    aria-label={t("common.search", "Search online")}
                    title={t("common.search", "Search online")}
                  >
                    {searchingOnline ? (
                      <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                    ) : (
                      <Search className="h-4 w-4" aria-hidden="true" />
                    )}
                  </button>
                </div>
              </div>
            </form>

            {lookupResults.length > 0 && (
              <div className="max-h-56 overflow-y-auto space-y-2 rounded-xl border border-base-200 bg-base-200/40 p-2">
                {lookupResults.map((item, idx) => (
                  <button
                    key={`${item.title}-${idx}`}
                    type="button"
                    onClick={() => applyLookupResult(item)}
                    className="w-full flex items-center gap-3 p-2 rounded-lg hover:bg-base-100 text-left transition-colors"
                  >
                    {item.cover_image ? (
                      <img
                        src={item.cover_image}
                        alt={item.title}
                        width={36}
                        height={48}
                        loading="lazy"
                        decoding="async"
                        className="h-12 w-9 object-cover rounded shrink-0 bg-base-300"
                      />
                    ) : (
                      <div className="h-12 w-9 rounded bg-base-300 grid place-items-center shrink-0">
                        <BookOpen className="h-4 w-4 opacity-50" aria-hidden="true" />
                      </div>
                    )}
                    <div className="min-w-0 flex-1">
                      <p className="text-xs font-bold truncate">{item.title}</p>
                      {item.creator && (
                        <p className="text-[11px] text-base-content/60 truncate">
                          {item.creator}
                        </p>
                      )}
                    </div>
                  </button>
                ))}
              </div>
            )}

            <form onSubmit={handleSubmit} className="space-y-3 border-t border-base-200 pt-3">
              <div className="form-control">
                <label htmlFor="request-title" className="label py-1">
                  <span className="label-text text-xs font-medium">
                    {t("book.title", "Title")} *
                  </span>
                </label>
                <input
                  id="request-title"
                  type="text"
                  className="input input-bordered input-sm w-full"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  required
                />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                <div className="form-control">
                  <label htmlFor="request-author" className="label py-1">
                    <span className="label-text text-xs font-medium">
                      {t("book.author", "Author")}
                    </span>
                  </label>
                  <input
                    id="request-author"
                    type="text"
                    className="input input-bordered input-sm w-full"
                    value={author}
                    onChange={(e) => setAuthor(e.target.value)}
                  />
                </div>
                <div className="form-control">
                  <label htmlFor="request-series" className="label py-1">
                    <span className="label-text text-xs font-medium">
                      {t("book.series", "Series")}
                    </span>
                  </label>
                  <input
                    id="request-series"
                    type="text"
                    className="input input-bordered input-sm w-full"
                    value={series}
                    onChange={(e) => setSeries(e.target.value)}
                  />
                </div>
              </div>

              <div className="form-control">
                <label htmlFor="request-note" className="label py-1">
                  <span className="label-text text-xs font-medium">
                    {t("requests.note_label", "Notes / Edition / Format")}
                  </span>
                </label>
                <textarea
                  id="request-note"
                  rows={2}
                  className="textarea textarea-bordered textarea-sm w-full"
                  placeholder={t(
                    "requests.note_placeholder",
                    "Preferred format (EPUB, PDF, Audiobook) or volume info...",
                  )}
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                />
              </div>

              <button
                type="submit"
                className="btn btn-primary btn-sm w-full gap-1.5"
                disabled={!title.trim() || createMutation.isPending}
              >
                {createMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Send className="h-4 w-4" />
                )}
                {t("requests.submit_btn", "Submit Request")}
              </button>
            </form>
          </div>

          {/* My Requests List */}
          <div className="lg:col-span-7 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-base font-bold">
                {t("requests.my_requests", "My Requests")}
              </h2>
              <select
                className="select select-bordered select-sm"
                value={statusFilter}
                aria-label={t("requests.filter_status", "Filter requests by status")}
                onChange={(e) =>
                  setStatusFilter(e.target.value as BookRequestStatus | "")
                }
              >
                <option value="">{t("common.all", "All")}</option>
                <option value="pending">
                  {t("requests.status_pending", "Pending")}
                </option>
                <option value="approved">
                  {t("requests.status_approved", "Approved")}
                </option>
                <option value="fulfilled">
                  {t("requests.status_fulfilled", "Fulfilled")}
                </option>
                <option value="rejected">
                  {t("requests.status_rejected", "Declined")}
                </option>
              </select>
            </div>

            {requestsQuery.isLoading ? (
              <div className="flex justify-center py-12">
                <Loader2 className="h-6 w-6 animate-spin text-primary" />
              </div>
            ) : requests.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-base-300 bg-base-100 p-10 text-center text-sm text-base-content/60">
                {t(
                  "requests.empty_mine",
                  "You haven't requested any books yet.",
                )}
              </div>
            ) : (
              <div className="space-y-3">
                {requests.map((item) => (
                  <div
                    key={item.id}
                    className="rounded-2xl border border-base-200 bg-base-100 p-4 shadow-2xs flex gap-3.5"
                  >
                    {item.cover_url ? (
                      <img
                        src={item.cover_url}
                        alt={item.title}
                        width={56}
                        height={80}
                        loading="lazy"
                        decoding="async"
                        className="h-20 w-14 object-cover rounded-lg border border-base-200 shrink-0"
                      />
                    ) : (
                      <div className="h-20 w-14 rounded-lg bg-base-200 grid place-items-center shrink-0">
                        <BookOpen className="h-5 w-5 opacity-40" />
                      </div>
                    )}
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-start justify-between gap-2">
                        <div className="min-w-0 flex-1">
                          <h3 className="font-bold text-sm wrap-break-word">
                            {item.title}
                          </h3>
                          {item.author && (
                            <p className="text-xs text-base-content/60 truncate">
                              {item.author}
                            </p>
                          )}
                        </div>
                        <div className="flex items-center gap-2">
                          <span
                            className={`badge badge-sm gap-1 ${statusBadgeClass(item.status)}`}
                          >
                            {item.status === "fulfilled" ? (
                              <CheckCircle2 className="h-3 w-3" />
                            ) : item.status === "rejected" ? (
                              <XCircle className="h-3 w-3" />
                            ) : (
                              <Clock className="h-3 w-3" />
                            )}
                            {t(`requests.status_${item.status}`, item.status)}
                          </span>
                          {item.status === "pending" && (
                            <button
                              type="button"
                              className="btn btn-ghost btn-xs text-error"
                              onClick={() => setDeleteTarget(item)}
                              aria-label={t("common.delete", "Delete")}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          )}
                        </div>
                      </div>
                      {item.note && (
                        <p className="text-xs text-base-content/70">
                          {item.note}
                        </p>
                      )}
                      {item.admin_note && (
                        <p className="text-xs bg-base-200/70 rounded-lg px-2.5 py-1.5 text-base-content/80">
                          <strong>
                            {t("requests.staff_note", "Staff Note")}:
                          </strong>{" "}
                          {item.admin_note}
                        </p>
                      )}
                      {item.fulfilled_book_id && (
                        <div className="pt-1">
                          <Link
                            to={`/books/${item.fulfilled_book_id}`}
                            className="link link-primary text-xs font-semibold"
                          >
                            {t("requests.open_fulfilled", "Open Book")}:{" "}
                            {item.fulfilled_book_title || item.title}
                          </Link>
                        </div>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </main>

      {deleteTarget && (
        <DeleteConfirmModal
          open={Boolean(deleteTarget)}
          title={t("requests.delete_title", "Delete Request")}
          message={t(
            "requests.delete_confirm",
            "Are you sure you want to cancel this book request?",
          )}
          onClose={() => setDeleteTarget(null)}
          onConfirm={() => {
            if (!deleteTarget) return;
            deleteMutation.mutate(deleteTarget.id, {
              onSuccess: () => setDeleteTarget(null),
            });
          }}
          loading={deleteMutation.isPending}
        />
      )}
    </div>
  );
};
