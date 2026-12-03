import { getMediaUrl } from "@/config/api";
import {
  useLinkReadAlongMutation,
  useReadAlongLinksQuery,
  useUnlinkReadAlongMutation,
} from "@/hooks";
import { bookService } from "@/services";
import { useAuthStore } from "@/stores";
import type { Book } from "@/types";
import { hasPermission } from "@/utils/permission";
import { useQuery } from "@tanstack/react-query";
import {
  BookOpen,
  Headphones,
  Link2,
  Loader2,
  Search,
  Trash2,
} from "lucide-react";
import React, { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";

interface ReadAlongCardProps {
  bookId: string;
  hasAudio: boolean;
  ebookFileId?: string;
}

export const ReadAlongCard: React.FC<ReadAlongCardProps> = ({
  bookId,
  hasAudio,
  ebookFileId,
}) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const user = useAuthStore((s) => s.user);
  const canEdit = hasPermission(user, "book.edit") || Boolean(user);

  const [isSearching, setIsSearching] = useState(false);
  const [searchTerm, setSearchTerm] = useState("");
  const [submittedSearch, setSubmittedSearch] = useState("");

  const linksQuery = useReadAlongLinksQuery(bookId);
  const linkMutation = useLinkReadAlongMutation(bookId);
  const unlinkMutation = useUnlinkReadAlongMutation(bookId);

  const candidatesQuery = useQuery<Book[]>({
    queryKey: ["read-along-candidates", submittedSearch],
    queryFn: async () => {
      const res = await bookService.getBooks({
        search: submittedSearch,
        limit: 8,
      });
      return (res.data || []).filter((b) => b.id !== bookId);
    },
    enabled: Boolean(submittedSearch.trim()),
  });

  const links = linksQuery.data || [];

  return (
    <div className="rounded-2xl border border-base-300 bg-base-100 p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Headphones className="w-4 h-4 text-primary" aria-hidden="true" />
          <h2 className="text-sm font-bold">
            {t("read_along.title", "Read-Along & Audio Pairing")}
          </h2>
        </div>
        {canEdit && (
          <button
            type="button"
            className="btn btn-outline btn-xs gap-1 rounded-lg"
            onClick={() => setIsSearching((v) => !v)}
          >
            <Link2 className="w-3.5 h-3.5" />
            {hasAudio
              ? t("read_along.pair_ebook", "Pair eBook")
              : t("read_along.pair_audiobook", "Pair Audiobook")}
          </button>
        )}
      </div>

      {isSearching && (
        <div className="space-y-2 rounded-xl border border-base-200 bg-base-200/40 p-3">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              setSubmittedSearch(searchTerm.trim());
            }}
            className="flex flex-wrap sm:flex-nowrap gap-2"
          >
            <input
              type="text"
              className="input input-bordered input-xs flex-1 min-w-[160px]"
              placeholder={t(
                "read_along.search_partner_placeholder",
                "Search book or audiobook title to link...",
              )}
              aria-label={t(
                "read_along.search_partner_placeholder",
                "Search book or audiobook title to link...",
              )}
              value={searchTerm}
              onChange={(e) => setSearchTerm(e.target.value)}
            />
            <button
              type="submit"
              className="btn btn-primary btn-xs gap-1"
              disabled={!searchTerm.trim()}
            >
              <Search className="w-3 h-3" />
              {t("common.search", "Search")}
            </button>
          </form>

          {candidatesQuery.isFetching ? (
            <div className="py-2 text-xs text-base-content/60 flex items-center gap-1.5">
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
              {t("common.loading", "Loading...")}
            </div>
          ) : (candidatesQuery.data || []).length > 0 ? (
            <div className="space-y-1.5 max-h-48 overflow-y-auto">
              {(candidatesQuery.data || []).map((cand) => (
                <div
                  key={cand.id}
                  className="flex items-center justify-between gap-2 rounded-lg bg-base-100 px-2.5 py-1.5 text-xs border border-base-200"
                >
                  <div className="min-w-0">
                    <p className="font-semibold truncate">{cand.title}</p>
                    {cand.author_name && (
                      <p className="text-[11px] text-base-content/60 truncate">
                        {cand.author_name}
                      </p>
                    )}
                  </div>
                  <button
                    type="button"
                    className="btn btn-primary btn-xs shrink-0"
                    disabled={linkMutation.isPending}
                    onClick={() => {
                      linkMutation.mutate(
                        {
                          partner_book_id: cand.id!,
                          partner_role: hasAudio ? "ebook" : "audiobook",
                          ebook_file_id: hasAudio ? undefined : ebookFileId,
                        },
                        {
                          onSuccess: () => {
                            setIsSearching(false);
                            setSearchTerm("");
                            setSubmittedSearch("");
                          },
                        },
                      );
                    }}
                  >
                    {t("read_along.link_btn", "Link")}
                  </button>
                </div>
              ))}
            </div>
          ) : submittedSearch ? (
            <p className="text-xs text-base-content/50">
              {t("read_along.no_matches", "No matching titles found.")}
            </p>
          ) : null}
        </div>
      )}

      {linksQuery.isLoading ? (
        <div className="text-xs text-base-content/50">
          {t("common.loading", "Loading...")}
        </div>
      ) : links.length === 0 ? (
        <p className="text-xs text-base-content/60">
          {t(
            "read_along.empty_hint",
            "Pair an audiobook with this book to listen & read in sync, or open an EPUB3 with Media Overlays (.smil).",
          )}
        </p>
      ) : (
        <div className="space-y-2">
          {links.map((link) => {
            const partnerIsAudio = link.ebook_id === bookId;
            const partnerId = partnerIsAudio
              ? link.audiobook_id
              : link.ebook_id;
            const partnerTitle = partnerIsAudio
              ? link.audiobook_title
              : link.ebook_title;
            const partnerCover = partnerIsAudio
              ? link.audiobook_cover_url
              : link.ebook_cover_url;
            return (
              <div
                key={link.id}
                className="flex flex-col sm:flex-row sm:items-center justify-between gap-2.5 sm:gap-3 rounded-xl border border-base-200 bg-base-200/30 p-2.5"
              >
                <button
                  type="button"
                  onClick={() => navigate(`/books/${encodeURIComponent(partnerId)}`)}
                  className="flex min-w-0 flex-1 items-center gap-2.5 text-left"
                >
                  {partnerCover ? (
                    <img
                      src={getMediaUrl(partnerCover)}
                      alt={partnerTitle}
                      width={32}
                      height={44}
                      loading="lazy"
                      decoding="async"
                      className="h-11 w-8 rounded object-cover shrink-0"
                    />
                  ) : (
                    <div className="h-11 w-8 rounded bg-primary/10 text-primary grid place-items-center shrink-0">
                      {partnerIsAudio ? (
                        <Headphones className="h-4 w-4" />
                      ) : (
                        <BookOpen className="h-4 w-4" />
                      )}
                    </div>
                  )}
                  <div className="min-w-0 flex-1">
                    <p className="text-xs font-bold truncate">{partnerTitle}</p>
                    <p className="text-[11px] text-base-content/60">
                      {partnerIsAudio
                        ? t("read_along.paired_audiobook", "Paired Audiobook")
                        : t("read_along.paired_ebook", "Paired eBook")}
                    </p>
                  </div>
                </button>
                <div className="flex items-center justify-end sm:justify-start gap-1.5 shrink-0">
                  <button
                    type="button"
                    className="btn btn-primary btn-xs gap-1 rounded-lg"
                    onClick={() =>
                      navigate(`/reader/${encodeURIComponent(link.ebook_id)}?read_along=1`)
                    }
                  >
                    <Headphones className="h-3.5 w-3.5" />
                    {t("read_along.open_read_along", "Read-Along")}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost btn-xs text-error"
                    onClick={() => unlinkMutation.mutate(link.id)}
                    aria-label={t("common.remove", "Remove")}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
