import { readAlongService, readerService } from "@/services";
import type {
  MediaOverlayResponse,
  ReadAlongLink,
  UpsertReadAlongPayload,
} from "@/types";
import i18n from "@/i18n";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "react-toastify";

export function useReadAlongLinksQuery(bookId: string, enabled = true) {
  return useQuery<ReadAlongLink[]>({
    queryKey: ["read-along", bookId],
    queryFn: async () => {
      const res = await readAlongService.listForBook(bookId);
      if (!res.status) {
        throw new Error(res.message || "Failed to load read-along links");
      }
      return res.data || [];
    },
    enabled: Boolean(bookId && enabled),
  });
}

export function useLinkReadAlongMutation(bookId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (payload: UpsertReadAlongPayload) => {
      const res = await readAlongService.link(bookId, payload);
      if (!res.status || !res.data) {
        throw new Error(res.message || "Failed to link companion edition");
      }
      return res.data;
    },
    onSuccess: (link) => {
      void queryClient.invalidateQueries({ queryKey: ["read-along", bookId] });
      void queryClient.invalidateQueries({
        queryKey: ["read-along", link.ebook_id],
      });
      void queryClient.invalidateQueries({
        queryKey: ["read-along", link.audiobook_id],
      });
      toast.success(
        i18n.t("read_along.linked", "Paired audiobook and eBook for Read-Along"),
      );
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t("read_along.link_failed", "Failed to link companion edition"),
      );
    },
  });
}

export function useUnlinkReadAlongMutation(bookId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (linkId: string) => {
      const res = await readAlongService.unlink(bookId, linkId);
      if (!res.status) {
        throw new Error(res.message || "Failed to remove Read-Along link");
      }
      return res;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["read-along", bookId] });
      toast.success(
        i18n.t("read_along.unlinked", "Read-Along pairing removed"),
      );
    },
  });
}

export function useMediaOverlayQuery(
  bookId: string | undefined,
  chapterId: string | undefined,
  fileId?: string,
  enabled = true,
) {
  return useQuery<MediaOverlayResponse>({
    queryKey: ["media-overlay", bookId, chapterId, fileId || ""],
    queryFn: async () => {
      const res = await readerService.getMediaOverlay(
        bookId!,
        chapterId!,
        fileId,
      );
      if (!res.status || !res.data) {
        return { segments: [], has_smil: false };
      }
      return res.data;
    },
    enabled: Boolean(bookId && chapterId && enabled),
    staleTime: 5 * 60 * 1000,
  });
}
