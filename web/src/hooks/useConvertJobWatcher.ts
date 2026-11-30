import { useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { operationsService } from "@/services";
import { useConvertJobStore } from "@/stores";
import i18n from "@/i18n";
import { toast } from "react-toastify";

export function useConvertJobWatcher() {
  const queryClient = useQueryClient();
  const activeJobs = useConvertJobStore((state) => state.activeJobs);
  const finishJob = useConvertJobStore((state) => state.finishJob);
  const isCheckingRef = useRef(false);

  useEffect(() => {
    const entries = Object.values(activeJobs);
    if (entries.length === 0) return;

    const pollJobs = async () => {
      if (isCheckingRef.current) return;
      isCheckingRef.current = true;

      let finishedAny = false;
      try {
        for (const entry of entries) {
          try {
            const res = await operationsService.getJob(entry.jobId);
            if (!res.status || !res.data) {
              // Stop polling if forbidden or job row disappeared.
              finishJob(entry.jobId);
              continue;
            }
            const job = res.data;
            if (job.status === "completed") {
              finishJob(entry.jobId);
              finishedAny = true;
              toast.success(
                i18n.t("book.convert_done", "Conversion finished"),
                { toastId: `convert-job-${entry.jobId}` },
              );
            } else if (job.status === "failed") {
              finishJob(entry.jobId);
              const detail = job.error_msg || job.errorMsg;
              toast.error(
                detail || i18n.t("book.convert_failed", "Conversion failed"),
                { toastId: `convert-job-${entry.jobId}` },
              );
            }
          } catch {
            // Transient network error: wait for next interval tick.
          }
        }
        if (finishedAny) {
          void queryClient.invalidateQueries({ queryKey: ["books"] });
          void queryClient.invalidateQueries({ queryKey: ["book"] });
          void queryClient.invalidateQueries({ queryKey: ["library"] });
        }
      } finally {
        isCheckingRef.current = false;
      }
    };

    const intervalId = setInterval(() => {
      void pollJobs();
    }, 2500);

    return () => clearInterval(intervalId);
  }, [activeJobs, finishJob, queryClient]);
}
