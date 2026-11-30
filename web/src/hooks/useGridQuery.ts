import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { readerService } from "@/services/readerService";

export function useGridQuery(
  bookId: string | undefined,
  fileId?: string,
  sheet?: number,
  rowStart = 0,
  rowLimit = 5000,
  enabled = true,
) {
  return useQuery({
    queryKey: [
      "reader-grid",
      bookId,
      fileId || "default",
      sheet ?? "default",
      rowStart,
      rowLimit,
    ],
    queryFn: async () => {
      if (!bookId) {
        throw new Error("Missing book ID");
      }
      const res = await readerService.getGrid(bookId, {
        file_id: fileId,
        sheet,
        row_start: rowStart,
        row_limit: rowLimit,
      });
      if (!res.status || !res.data) {
        throw new Error(res.message || "Failed to load spreadsheet");
      }
      return res.data;
    },
    enabled: Boolean(bookId && enabled),
    staleTime: 5 * 60 * 1000,
    placeholderData: keepPreviousData,
  });
}
