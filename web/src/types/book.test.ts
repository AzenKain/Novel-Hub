import { describe, expect, it } from "vitest";
import {
  DEFAULT_CONVERT_TARGETS,
  isConvertibleBookFile,
  normalizeBookFormat,
} from "./book";
import { useConvertJobStore } from "@/stores";

describe("book convert helpers & job store", () => {
  it("normalizes formats consistently", () => {
    expect(normalizeBookFormat(" .EPUB ")).toBe("epub");
    expect(normalizeBookFormat("KEPUB.EPUB")).toBe("kepub.epub");
    expect(normalizeBookFormat(undefined)).toBe("");
  });

  it("excludes audio formats from convertible source files", () => {
    expect(isConvertibleBookFile({ format: "epub" })).toBe(true);
    expect(isConvertibleBookFile({ format: "kepub.epub" })).toBe(true);
    expect(isConvertibleBookFile({ format: "PDF" })).toBe(true);
    expect(isConvertibleBookFile({ format: "mp3" })).toBe(false);
    expect(isConvertibleBookFile({ format: ".M4B" })).toBe(false);
    expect(isConvertibleBookFile({ format: "flac" })).toBe(false);
    expect(isConvertibleBookFile({ format: "" })).toBe(false);
  });

  it("includes all 9 supported targets", () => {
    expect(DEFAULT_CONVERT_TARGETS).toEqual([
      "epub",
      "fb2",
      "txt",
      "docx",
      "cbz",
      "kepub.epub",
      "mobi",
      "azw",
      "pdf",
    ]);
  });

  it("tracks and finishes convert jobs in Zustand store", () => {
    const store = useConvertJobStore.getState();
    store.trackJobs([
      { jobId: "job-1", bookId: "book-1" },
      { jobId: "job-2", bookId: "book-2" },
    ]);
    expect(Object.keys(useConvertJobStore.getState().activeJobs)).toEqual([
      "job-1",
      "job-2",
    ]);

    store.finishJob("job-1");
    expect(Object.keys(useConvertJobStore.getState().activeJobs)).toEqual([
      "job-2",
    ]);

    store.finishJob("job-2");
    expect(Object.keys(useConvertJobStore.getState().activeJobs)).toEqual([]);
  });
});
