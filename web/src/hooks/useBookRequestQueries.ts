import { bookRequestService } from "@/services";
import type {
  BookRequest,
  CreateBookRequestPayload,
  ListBookRequestsParams,
  PaginatedResponse,
  ReviewBookRequestPayload,
} from "@/types";
import i18n from "@/i18n";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "react-toastify";

export function useBookRequestsQuery(
  params?: ListBookRequestsParams,
  enabled = true,
) {
  return useQuery<PaginatedResponse<BookRequest>>({
    queryKey: ["book-requests", params],
    queryFn: async () => {
      const res = await bookRequestService.list(params);
      if (!res.status) {
        throw new Error(res.message || "Failed to load book requests");
      }
      return res;
    },
    enabled,
  });
}

export function useCreateBookRequestMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (payload: CreateBookRequestPayload) => {
      const res = await bookRequestService.create(payload);
      if (!res.status || !res.data) {
        throw new Error(res.message || "Failed to submit book request");
      }
      return res.data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["book-requests"] });
      toast.success(
        i18n.t("requests.submitted", "Book request submitted!"),
      );
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t("requests.submit_failed", "Failed to submit book request"),
      );
    },
  });
}

export function useReviewBookRequestMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      payload,
    }: {
      id: string;
      payload: ReviewBookRequestPayload;
    }) => {
      const res = await bookRequestService.review(id, payload);
      if (!res.status || !res.data) {
        throw new Error(res.message || "Failed to update request status");
      }
      return res.data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["book-requests"] });
      toast.success(
        i18n.t("requests.updated", "Book request status updated"),
      );
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t("requests.update_failed", "Failed to update request status"),
      );
    },
  });
}

export function useDeleteBookRequestMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await bookRequestService.remove(id);
      if (!res.status) {
        throw new Error(res.message || "Failed to delete book request");
      }
      return res;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["book-requests"] });
      toast.success(
        i18n.t("requests.deleted", "Book request removed"),
      );
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t("requests.delete_failed", "Failed to delete book request"),
      );
    },
  });
}
