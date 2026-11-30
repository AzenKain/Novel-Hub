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

const PRESENTATION_FORMATS = [
  "pptx",
  "pptm",
  "potx",
  "potm",
  "ppsx",
  "ppsm",
  "ppt",
  "pot",
  "pps",
  "odp",
  "otp",
  "fodp",
];

const SPREADSHEET_FORMATS = [
  "xlsx",
  "xlsm",
  "xltx",
  "xltm",
  "xlsb",
  "xls",
  "xlt",
  "ods",
  "ots",
  "fods",
  "csv",
  "tsv",
  "tab",
  "slk",
  "sylk",
];

describe("Word/ODF, Presentation, and Spreadsheet format support in bookDetail & constants", () => {
  it("treats all supported Word, ODF, Presentation, and Spreadsheet formats as readable by format or extension", () => {
    for (const fmt of [...WORD_FORMATS, ...PRESENTATION_FORMATS, ...SPREADSHEET_FORMATS]) {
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

  it("includes every supported Word, ODF, Presentation, and Spreadsheet extension in BOOK_FILE_ACCEPT", () => {
    const accepted = new Set(BOOK_FILE_ACCEPT.split(","));
    for (const fmt of [...WORD_FORMATS, ...PRESENTATION_FORMATS, ...SPREADSHEET_FORMATS]) {
      expect(accepted.has(`.${fmt}`)).toBe(true);
    }
  });
});
