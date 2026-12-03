import { bookService, featureService, libraryService } from "@/services";
import { useConvertJobStore } from "@/stores";
import {
  DEFAULT_CONVERT_TARGETS,
  type ClubMember,
  type Collection,
  type ConvertBookPayload,
  type BulkConvertPayload,
  DuplicateGroupResult,
  Library,
  LibraryStats,
  MergeBooksPayload,
  PotentialDuplicateResult,
  ReadingHistory,
  SmartCollection,
  SmartCollectionRule,
  type UpsertClubMemberPayload,
} from "@/types";
import i18n from "@/i18n";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { toast } from "react-toastify";

export function useLibrariesQuery() {
  return useQuery<Library[]>({
    queryKey: ["libraries"],
    queryFn: async () => {
      const res = await libraryService.getLibraries();
      if (!res.status)
        throw new Error(res.message || "Failed to fetch libraries");
      return res.data || [];
    },
  });
}

const invalidateLibraries = (
  queryClient: ReturnType<typeof useQueryClient>,
) => {
  void queryClient.invalidateQueries({ queryKey: ["libraries"] });
  void queryClient.invalidateQueries({ queryKey: ["library"] });
};

export function useCreateLibraryMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (name: string) => {
      const res = await libraryService.createLibrary({ name });
      if (!res.status)
        throw new Error(res.message || "Failed to create library");
      return res.data;
    },
    onSuccess: () => invalidateLibraries(queryClient),
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t(
              "admin.library_create_failed",
              "Could not create the library",
            ),
      );
    },
  });
}

export function useUpdateLibraryMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, name }: { id: string; name: string }) => {
      const res = await libraryService.updateLibrary(id, { name });
      if (!res.status)
        throw new Error(res.message || "Failed to rename library");
      return res.data;
    },
    onSuccess: () => invalidateLibraries(queryClient),
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t(
              "admin.library_rename_failed",
              "Could not rename the library",
            ),
      );
    },
  });
}

export function useDeleteLibraryMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await libraryService.deleteLibrary(id);
      if (!res.status)
        throw new Error(res.message || "Failed to delete library");
      return res;
    },
    onSuccess: () => {
      invalidateLibraries(queryClient);
      void queryClient.invalidateQueries({ queryKey: ["books"] });
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t(
              "admin.library_delete_failed",
              "Could not delete the library",
            ),
      );
    },
  });
}

export function useLibraryStatsQuery() {
  return useQuery<LibraryStats>({
    queryKey: ["library", "stats"],
    queryFn: async () => {
      const res = await featureService.getLibraryStats();
      if (!res.status)
        throw new Error(res.message || "Failed to fetch library stats");
      return res.data || { total_books: 0, need_review: 0, series_tracked: 0 };
    },
  });
}

export function useCollectionsQuery(enabled = true) {
  return useInfiniteQuery({
    queryKey: ["collections"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await featureService.getCollections(pageParam, 50);
      if (!res.status)
        throw new Error(res.message || "Failed to fetch collections");
      return res;
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor || undefined,
    enabled,
  });
}

export function useSmartCollectionsQuery(enabled = true) {
  return useQuery<SmartCollection[]>({
    queryKey: ["smart-collections"],
    queryFn: async () => {
      const res = await featureService.getSmartCollections();
      if (!res.status)
        throw new Error(res.message || "Failed to fetch smart collections");
      return res.data || [];
    },
    enabled,
  });
}

export function useCreateSmartCollectionMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      name,
      rule,
    }: {
      name: string;
      rule: SmartCollectionRule;
    }) => {
      const res = await featureService.createSmartCollection(name, rule);
      if (!res.status)
        throw new Error(res.message || "Failed to create smart collection");
      return res.data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["smart-collections"] });
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t(
              "library.smart_collection_create_failed",
              "Could not save the smart collection",
            ),
      );
    },
  });
}

export function useUpdateSmartCollectionMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      name,
      rule,
    }: {
      id: string;
      name: string;
      rule: SmartCollectionRule;
    }) => {
      const res = await featureService.updateSmartCollection(id, name, rule);
      if (!res.status)
        throw new Error(res.message || "Failed to update smart collection");
      return res.data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["smart-collections"] });
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t(
              "library.smart_collection_update_failed",
              "Could not update the smart collection",
            ),
      );
    },
  });
}

export function useDeleteSmartCollectionMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await featureService.deleteSmartCollection(id);
      if (!res.status)
        throw new Error(res.message || "Failed to delete smart collection");
      return res;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["smart-collections"] });
    },
    onError: (err) => {
      toast.error(
        err instanceof Error
          ? err.message
          : i18n.t(
              "library.smart_collection_delete_failed",
              "Could not delete the smart collection",
            ),
      );
    },
  });
}

export function useReadingHistoryQuery(enabled = true) {
  return useInfiniteQuery({
    queryKey: ["reading", "history"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const res = await featureService.getRecentReadingHistory(pageParam, 20);
      if (!res.status)
        throw new Error(res.message || "Failed to fetch reading history");
      return res;
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor || undefined,
    enabled,
    staleTime: 0,
  });
}

export function useDuplicatesQuery() {
  return useQuery<DuplicateGroupResult[]>({
    queryKey: ["duplicates"],
    queryFn: async () => {
      const res = await bookService.getDuplicates();
      if (!res.status)
        throw new Error(res.message || "Failed to fetch duplicates");
      return res.data || [];
    },
  });
}

export function usePotentialDuplicatesQuery() {
  return useQuery<PotentialDuplicateResult[]>({
    queryKey: ["potential-duplicates"],
    queryFn: async () => {
      const res = await bookService.getPotentialDuplicates();
      if (!res.status)
        throw new Error(res.message || "Failed to fetch potential duplicates");
      return res.data || [];
    },
  });
}

export function useMergeBooksMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (payload: MergeBooksPayload) => {
      const res = await bookService.mergeBooks(payload);
      if (!res.status) throw new Error(res.message || "Failed to merge books");
      return res;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["duplicates"] });
      void queryClient.invalidateQueries({
        queryKey: ["potential-duplicates"],
      });
    },
  });
}

export function useDeleteBookFileMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (file_id: string) => {
      const res = await bookService.deleteBookFile(file_id);
      if (!res.status) throw new Error(res.message || "Failed to delete file");
      return res;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["duplicates"] });
      void queryClient.invalidateQueries({ queryKey: ["books"] });
      void queryClient.invalidateQueries({ queryKey: ["library"] });
      void queryClient.invalidateQueries({ queryKey: ["podcasts"] });
      void queryClient.invalidateQueries({ queryKey: ["podcastEpisodes"] });
    },
  });
}

export function useConvertTargetsQuery() {
  return useQuery<string[]>({
    queryKey: ["bookConvertTargets"],
    queryFn: async () => {
      const res = await bookService.getConvertTargets();
      if (!res.status || !res.data?.targets?.length) {
        return [...DEFAULT_CONVERT_TARGETS];
      }
      return res.data.targets;
    },
    staleTime: 5 * 60 * 1000,
    initialData: [...DEFAULT_CONVERT_TARGETS],
  });
}

export function useConvertBookMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      payload,
    }: {
      id: string;
      payload: ConvertBookPayload;
    }) => {
      const res = await bookService.convertBook(id, payload);
      if (!res.status) throw new Error(res.message || "Failed to convert book");
      return res;
    },
    onSuccess: (res, variables) => {
      const jobId = res.data?.job_id;
      if (jobId) {
        useConvertJobStore
          .getState()
          .trackJobs([{ jobId, bookId: variables.id }]);
      } else {
        void queryClient.invalidateQueries({ queryKey: ["books"] });
        void queryClient.invalidateQueries({ queryKey: ["book"] });
        void queryClient.invalidateQueries({ queryKey: ["library"] });
      }
    },
  });
}

export function useCollectionMembersQuery(
  id: string | undefined,
  enabled = true,
) {
  return useQuery<ClubMember[]>({
    queryKey: ["collection", id, "members"],
    queryFn: async () => {
      const res = await featureService.getCollectionMembers(id!);
      if (!res.status)
        throw new Error(res.message || "Failed to fetch collection members");
      return res.data || [];
    },
    enabled: Boolean(id && enabled),
  });
}

export function useUpsertCollectionMemberMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      payload,
    }: {
      id: string;
      payload: UpsertClubMemberPayload;
    }) => {
      const res = await featureService.upsertCollectionMember(id, payload);
      if (!res.status)
        throw new Error(res.message || "Failed to update collection member");
      return res.data || [];
    },
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
      void queryClient.invalidateQueries({
        queryKey: ["collection", variables.id, "members"],
      });
    },
  });
}

export function useRemoveCollectionMemberMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      memberUserId,
    }: {
      id: string;
      memberUserId: string;
    }) => {
      const res = await featureService.removeCollectionMember(id, memberUserId);
      if (!res.status)
        throw new Error(res.message || "Failed to remove collection member");
      return res;
    },
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
      void queryClient.invalidateQueries({
        queryKey: ["collection", variables.id, "members"],
      });
    },
  });
}

export function useBulkConvertBookMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (payload: BulkConvertPayload) => {
      const res = await bookService.bulkConvertBooks(payload);
      if (!res.status)
        throw new Error(res.message || "Failed to convert books");
      return res.data;
    },
    onSuccess: (data, variables) => {
      const jobIds = data?.job_ids || [];
      if (jobIds.length > 0) {
        useConvertJobStore.getState().trackJobs(
          jobIds.map((jobId, idx) => ({
            jobId,
            bookId: variables.items[idx]?.book_id,
          })),
        );
      } else {
        void queryClient.invalidateQueries({ queryKey: ["books"] });
        void queryClient.invalidateQueries({ queryKey: ["book"] });
        void queryClient.invalidateQueries({ queryKey: ["library"] });
      }
    },
  });
}
