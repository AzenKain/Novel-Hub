import { create } from "zustand";
import type { ConvertJobEntry } from "@/types";

interface ConvertJobState {
  activeJobs: Record<string, ConvertJobEntry>;
  trackJobs: (entries: ConvertJobEntry[]) => void;
  finishJob: (jobId: string) => void;
}

export const useConvertJobStore = create<ConvertJobState>((set) => ({
  activeJobs: {},
  trackJobs: (entries) =>
    set((state) => {
      if (entries.length === 0) return state;
      const next = { ...state.activeJobs };
      for (const entry of entries) {
        if (entry.jobId) {
          next[entry.jobId] = entry;
        }
      }
      return { activeJobs: next };
    }),
  finishJob: (jobId) =>
    set((state) => {
      if (!state.activeJobs[jobId]) return state;
      const next = { ...state.activeJobs };
      delete next[jobId];
      return { activeJobs: next };
    }),
}));
