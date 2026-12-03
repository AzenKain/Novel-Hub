import { getMediaUrl } from "@/config/api";
import {
  useBookRequestsQuery,
  useDebounce,
  useDeleteBookRequestMutation,
  useReviewBookRequestMutation,
} from "@/hooks";
import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import type { BookRequest, BookRequestStatus } from "@/types";
import {
  BookOpen,
  BookPlus,
  Check,
  Loader2,
  Search,
  Trash2,
  X,
} from "lucide-react";
import React, { lazy, Suspense, useState } from "react";
import { useTranslation } from "react-i18next";

const DeleteConfirmModal = lazy(() =>
  import("@/components/admin/books/DeleteConfirmModal").then((m) => ({
    default: m.DeleteConfirmModal,
  })),
);

export const Requests: React.FC = () => {
  const { t } = useTranslation();
  useDocumentTitle(t("admin.requests", "Book Requests"));
  const [statusFilter, setStatusFilter] = useState<BookRequestStatus | "">("");
  const [searchQuery, setSearchQuery] = useState("");
  const debouncedSearch = useDebounce(searchQuery, 300);
  const [reviewing, setReviewing] = useState<BookRequest | null>(null);
  const [reviewStatus, setReviewStatus] =
    useState<BookRequestStatus>("approved");
  const [adminNote, setAdminNote] = useState("");
  const [fulfilledBookId, setFulfilledBookId] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<BookRequest | null>(null);

  const query = useBookRequestsQuery({
    scope: "all",
    status: statusFilter,
    q: debouncedSearch,
    limit: 50,
    offset: 0,
  });

  const reviewMutation = useReviewBookRequestMutation();
  const deleteMutation = useDeleteBookRequestMutation();

  const openReview = (item: BookRequest, initialStatus?: BookRequestStatus) => {
    setReviewing(item);
    setReviewStatus(initialStatus || item.status);
    setAdminNote(item.admin_note || "");
    setFulfilledBookId(item.fulfilled_book_id || "");
  };

  const handleSaveReview = (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewing) return;
    reviewMutation.mutate(
      {
        id: reviewing.id,
        payload: {
          status: reviewStatus,
          admin_note: adminNote.trim() || undefined,
          fulfilled_book_id: fulfilledBookId.trim() || undefined,
        },
      },
      {
        onSuccess: () => setReviewing(null),
      },
    );
  };

  const items = query.data?.data || [];

  return (
    <div className="flex flex-col h-full bg-base-100">
      <header className="px-4 py-4 sm:px-6 lg:px-8 lg:py-6 border-b border-base-200 flex flex-col sm:flex-row sm:items-center justify-between gap-3 sm:gap-4 bg-base-100/50 backdrop-blur-xl sticky top-0 z-10">
        <div className="min-w-0">
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight flex items-center gap-2">
            <BookPlus className="h-5 w-5 sm:h-6 sm:w-6 text-primary shrink-0" />
            <span className="truncate">
              {t("admin.requests", "Book Requests")}
            </span>
          </h1>
          <p className="text-xs sm:text-sm text-base-content/60 mt-0.5 line-clamp-2 sm:line-clamp-none">
            {t(
              "admin.requests_subtitle",
              "Review reader requests, link fulfilled books, and trigger notifications.",
            )}
          </p>
        </div>

        <div className="flex flex-col sm:flex-row items-stretch sm:items-center gap-2 w-full sm:w-auto shrink-0">
          <div className="relative flex-1 sm:flex-initial">
            <Search className="h-4 w-4 absolute left-2.5 top-1/2 -translate-y-1/2 text-base-content/50 pointer-events-none" />
            <input
              type="text"
              className="input input-bordered input-sm pl-8 w-full sm:w-56"
              placeholder={t("common.search", "Search...")}
              aria-label={t("common.search", "Search")}
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
          </div>
          <select
            className="select select-bordered select-sm w-full sm:w-auto"
            aria-label={t("common.status", "Status")}
            value={statusFilter}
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
      </header>

      <div className="flex-1 overflow-auto p-4 sm:p-6 lg:p-8 bg-base-200/30">
        <div className="max-w-7xl mx-auto w-full space-y-5">
          {query.isLoading ? (
            <div className="flex justify-center py-12">
              <Loader2 className="h-6 w-6 animate-spin text-primary" />
            </div>
          ) : items.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-base-300 bg-base-100 p-8 sm:p-10 text-center text-sm text-base-content/60">
              {t("admin.requests_empty", "No matching book requests.")}
            </div>
          ) : (
            <>
              {/* Mobile card layout (< 640px) */}
              <div className="grid grid-cols-1 gap-3 sm:hidden">
                {items.map((item) => (
                  <div
                    key={item.id}
                    className="rounded-2xl border border-base-200 bg-base-100 p-3.5 shadow-2xs space-y-2.5"
                  >
                    <div className="flex items-start gap-3">
                      {item.cover_url ? (
                        <img
                          src={getMediaUrl(item.cover_url)}
                          alt={item.title}
                          width={40}
                          height={56}
                          loading="lazy"
                          decoding="async"
                          className="h-14 w-10 object-cover rounded shrink-0"
                        />
                      ) : (
                        <div className="h-14 w-10 rounded bg-base-200 grid place-items-center shrink-0">
                          <BookOpen className="h-4 w-4 opacity-40" />
                        </div>
                      )}
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0 flex-1">
                            <div className="font-bold text-sm wrap-break-word">
                              {item.title}
                            </div>
                            {item.author && (
                              <div className="text-xs text-base-content/60 truncate">
                                {item.author}
                              </div>
                            )}
                          </div>
                          <span className="badge badge-sm shrink-0">
                            {t(`requests.status_${item.status}`, item.status)}
                          </span>
                        </div>
                        <div className="text-xs text-base-content/60 truncate">
                          {t("requests.requester", "Requester")}:{" "}
                          {item.user_name || item.user_email || item.user_id}
                        </div>
                      </div>
                    </div>

                    {(item.note || item.admin_note) && (
                      <p className="text-xs text-base-content/70 bg-base-200/50 rounded-lg px-2.5 py-1.5 wrap-break-word">
                        {item.note || item.admin_note}
                      </p>
                    )}

                    <div className="flex items-center justify-end gap-1.5 pt-1 border-t border-base-200">
                      <button
                        type="button"
                        className="btn btn-ghost btn-xs text-success gap-1"
                        onClick={() => openReview(item, "approved")}
                        title={t("requests.review_btn", "Review")}
                        aria-label={t("requests.review_btn", "Review")}
                      >
                        <Check className="h-3.5 w-3.5" />
                      </button>
                      <button
                        type="button"
                        className="btn btn-ghost btn-xs"
                        onClick={() => openReview(item)}
                      >
                        {t("common.edit", "Edit")}
                      </button>
                      <button
                        type="button"
                        className="btn btn-ghost btn-xs text-error"
                        onClick={() => setDeleteTarget(item)}
                        aria-label={t("common.delete", "Delete")}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>

              {/* Tablet / Desktop table layout (>= 640px) */}
              <div className="hidden sm:block overflow-x-auto rounded-2xl border border-base-200 bg-base-100 shadow-2xs">
                <table className="table table-sm">
                  <thead>
                    <tr>
                      <th>{t("book.title", "Title")}</th>
                      <th>{t("requests.requester", "Requester")}</th>
                      <th>{t("common.status", "Status")}</th>
                      <th>{t("requests.note_label", "Note")}</th>
                      <th className="text-right">
                        {t("common.actions", "Actions")}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {items.map((item) => (
                      <tr key={item.id}>
                        <td>
                          <div className="flex items-center gap-2.5">
                            {item.cover_url ? (
                              <img
                                src={getMediaUrl(item.cover_url)}
                                alt={item.title}
                                width={32}
                                height={44}
                                loading="lazy"
                                decoding="async"
                                className="h-11 w-8 object-cover rounded shrink-0"
                              />
                            ) : (
                              <div className="h-11 w-8 rounded bg-base-200 grid place-items-center shrink-0">
                                <BookOpen className="h-3.5 w-3.5 opacity-40" />
                              </div>
                            )}
                            <div className="min-w-0">
                              <div className="font-bold">{item.title}</div>
                              {item.author && (
                                <div className="text-xs text-base-content/60">
                                  {item.author}
                                </div>
                              )}
                            </div>
                          </div>
                        </td>
                        <td>
                          <div className="text-xs font-medium">
                            {item.user_name || item.user_email || item.user_id}
                          </div>
                        </td>
                        <td>
                          <span className="badge badge-sm">
                            {t(`requests.status_${item.status}`, item.status)}
                          </span>
                        </td>
                        <td className="max-w-xs truncate text-xs text-base-content/70">
                          {item.note || item.admin_note || "—"}
                        </td>
                        <td className="text-right">
                          <div className="inline-flex items-center gap-1">
                            <button
                              type="button"
                              className="btn btn-ghost btn-xs text-success"
                              onClick={() => openReview(item, "approved")}
                              title={t("requests.review_btn", "Review")}
                              aria-label={t("requests.review_btn", "Review")}
                            >
                              <Check className="h-3.5 w-3.5" />
                            </button>
                            <button
                              type="button"
                              className="btn btn-ghost btn-xs"
                              onClick={() => openReview(item)}
                            >
                              {t("common.edit", "Edit")}
                            </button>
                            <button
                              type="button"
                              className="btn btn-ghost btn-xs text-error"
                              onClick={() => setDeleteTarget(item)}
                              aria-label={t("common.delete", "Delete")}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </div>
      </div>

      {reviewing && (
        <dialog
          className="modal modal-open"
          aria-label={reviewing.title}
        >
          <div className="modal-box w-[95vw] sm:w-full max-w-md max-h-[90dvh] overflow-y-auto space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-lg truncate">{reviewing.title}</h3>
              <button
                type="button"
                className="btn btn-sm btn-circle btn-ghost"
                onClick={() => setReviewing(null)}
                aria-label={t("common.close", "Close")}
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <form onSubmit={handleSaveReview} className="space-y-3">
              <div className="form-control">
                <label className="label py-1">
                  <span className="label-text text-xs font-medium">
                    {t("common.status", "Status")}
                  </span>
                </label>
                <select
                  className="select select-bordered select-sm w-full"
                  aria-label={t("common.status", "Status")}
                  value={reviewStatus}
                  onChange={(e) =>
                    setReviewStatus(e.target.value as BookRequestStatus)
                  }
                >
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
              <div className="form-control">
                <label className="label py-1">
                  <span className="label-text text-xs font-medium">
                    {t(
                      "requests.fulfilled_book_id",
                      "Fulfilled Book ID (optional)",
                    )}
                  </span>
                </label>
                <input
                  type="text"
                  className="input input-bordered input-sm w-full"
                  placeholder={t(
                    "requests.fulfilled_book_id_placeholder",
                    "UUID of added book in library",
                  )}
                  value={fulfilledBookId}
                  onChange={(e) => setFulfilledBookId(e.target.value)}
                />
              </div>
              <div className="form-control">
                <label className="label py-1">
                  <span className="label-text text-xs font-medium">
                    {t("requests.staff_note", "Staff Note")}
                  </span>
                </label>
                <textarea
                  rows={2}
                  className="textarea textarea-bordered textarea-sm w-full"
                  value={adminNote}
                  onChange={(e) => setAdminNote(e.target.value)}
                />
              </div>
              <div className="modal-action">
                <button
                  type="button"
                  className="btn btn-ghost btn-sm"
                  onClick={() => setReviewing(null)}
                >
                  {t("common.cancel", "Cancel")}
                </button>
                <button
                  type="submit"
                  className="btn btn-primary btn-sm"
                  disabled={reviewMutation.isPending}
                >
                  {t("common.save", "Save")}
                </button>
              </div>
            </form>
          </div>
          <div
            className="modal-backdrop bg-black/50"
            onClick={() => setReviewing(null)}
          />
        </dialog>
      )}

      {deleteTarget && (
        <Suspense fallback={null}>
          <DeleteConfirmModal
            open
            title={t("requests.delete_title", "Delete Request")}
            message={t(
              "requests.delete_confirm",
              "Are you sure you want to delete this book request?",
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
        </Suspense>
      )}
    </div>
  );
};
