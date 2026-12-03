import { useQuery } from "@tanstack/react-query";
import { readerService } from "@/services/readerService";

export function useWordQuery(
  bookId: string | undefined,
  fileId?: string,
  enabled = true,
) {
  return useQuery({
    queryKey: ["reader-word", bookId, fileId || "default"],
    queryFn: async () => {
      if (!bookId) {
        throw new Error("Missing book ID");
      }
      const res = await readerService.getWord(bookId, fileId);
      if (!res.status || !res.data) {
        throw new Error(res.message || "Failed to load Word document");
      }
      return res.data;
    },
    enabled: Boolean(bookId && enabled),
    staleTime: 5 * 60 * 1000,
  });
}
