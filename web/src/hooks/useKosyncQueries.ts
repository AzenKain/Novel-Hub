import { kosyncService } from "@/services";
import type { KosyncSetup } from "@/types";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

const KOSYNC_SETUP_KEY = ["kosync", "setup"];

export function useKosyncSetupQuery(enabled = true) {
  return useQuery<KosyncSetup | null>({
    queryKey: KOSYNC_SETUP_KEY,
    queryFn: async () => {
      const res = await kosyncService.getSetup();
      if (!res.status)
        throw new Error(res.message || "Failed to load KOReader sync credentials");
      return res.data ?? null;
    },
    enabled,
    staleTime: Infinity,
    retry: false,
  });
}

export function useRegenerateKosyncSetupMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const res = await kosyncService.regenerate();
      if (!res.status || !res.data)
        throw new Error(res.message || "Failed to regenerate KOReader sync credentials");
      return res.data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData(KOSYNC_SETUP_KEY, data);
    },
  });
}

export function useRevokeKosyncSetupMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const res = await kosyncService.revoke();
      if (!res.status)
        throw new Error(res.message || "Failed to revoke KOReader sync credentials");
      return res;
    },
    onSuccess: () => {
      queryClient.setQueryData(KOSYNC_SETUP_KEY, null);
    },
  });
}
