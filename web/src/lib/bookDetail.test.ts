import { describe, it, expect } from "vitest";

import { BOOK_FILE_ACCEPT } from "@/constants";
import type { BookFile } from "@/types";
import { isReadableFile } from "./bookDetail";

const WORD_FORMATS = [
  "doc",
  "docx",
  "docm",
  "dotx",
  "dotm",
  "odt",
  "ott",
  "fodt",
  "rtf",
];

describe("Word/ODF format support in bookDetail & constants", () => {
  it("treats all supported Word and ODF formats as readable by format or extension", () => {
    for (const fmt of WORD_FORMATS) {
      const byFormat = {
        id: `f-${fmt}`,
        book_id: "b1",
        format: fmt,
        path: `books/sample`,
        size_bytes: 1024,
      } as BookFile;
      expect(isReadableFile(byFormat)).toBe(true);

      const byExtension = {
        id: `e-${fmt}`,
        book_id: "b1",
        format: "",
        path: `books/sample.${fmt}`,
        size_bytes: 1024,
      } as BookFile;
      expect(isReadableFile(byExtension)).toBe(true);
    }
  });

  it("includes every supported Word and ODF extension in BOOK_FILE_ACCEPT", () => {
    const accepted = new Set(BOOK_FILE_ACCEPT.split(","));
    for (const fmt of WORD_FORMATS) {
      expect(accepted.has(`.${fmt}`)).toBe(true);
    }
  });
});
