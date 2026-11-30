import { describe, it, expect } from "vitest";
import {
  isPdfReaderTarget,
  isPresentationReaderTarget,
  isSpreadsheetReaderTarget,
  sanitizeReaderHtml,
  sanitizeSafeHref,
} from "./readerHtml";

describe("sanitizeReaderHtml", () => {
  it("preserves Word document alignment, headings, tables, list attributes, links, footnotes, and inline images inside .worddoc-content", () => {
    const raw = `<article class="worddoc-content">
      <h1 align="center">Báo cáo thực tập</h1>
      <p align="justify" style="margin-left: 1.5em; text-indent: 1.2em;">Nội dung căn đều hai bên<a class="worddoc-fn-ref" href="#fn-1"><sup>[1]</sup></a>.</p>
      <p style="text-align: justify;">Đoạn dùng style justify <a href="https://example.com" target="_blank" rel="noopener noreferrer">ext</a>.</p>
      <p align="center"><img src="/api/v1/reader/book/asset/word/media/logo.png" alt="Logo" /></p>
      <ol type="i" start="3"><li>Mục iii</li></ol>
      <table><tr><td colspan="2" rowspan="3">Merged cell</td></tr></table>
      <section class="worddoc-footnotes"><hr /><ol><li id="fn-1"><p>Chú thích 1</p></li></ol></section>
    </article>`;

    const out = sanitizeReaderHtml(raw);
    expect(out).toContain(`<h1 align="center">Báo cáo thực tập</h1>`);
    expect(out).toContain(`align="justify"`);
    expect(out).toContain(`text-align: justify`);
    expect(out).toContain(`rel="noopener noreferrer"`);
    expect(out).toContain(`href="#fn-1"`);
    expect(out).toContain(`id="fn-1"`);
    expect(out).toContain(`colspan="2"`);
    expect(out).toContain(`rowspan="3"`);
    expect(out).toContain(`type="i"`);
    expect(out).toContain(`start="3"`);
    expect(out).not.toContain(`reader-image-page`);
  });

  it("wraps standalone non-worddoc images in .reader-image-page and normalizes non-worddoc justified blocks", () => {
    const raw = `<div class="epub-body"><p align="justify" style="text-align: justify;">Legacy chapter</p><p><img src="/api/v1/reader/book/asset/illus.jpg" /></p><script>alert(1)</script><p hidden>Secret</p></div>`;
    const out = sanitizeReaderHtml(raw);
    expect(out).not.toContain(`align="justify"`);
    expect(out).not.toContain(`text-align: justify`);
    expect(out).toContain(`align="left"`);
    expect(out).toContain(`class="reader-image-page"`);
    expect(out).not.toContain(`<script>`);
    expect(out).not.toContain(`Secret`);
  });

  it("sanitizeSafeHref allows safe web/mail/fragment links and blocks control chars or unsafe schemes", () => {
    expect(sanitizeSafeHref("https://example.com/a?x=1")).toBe("https://example.com/a?x=1");
    expect(sanitizeSafeHref("http://localhost:8080/x")).toBe("http://localhost:8080/x");
    expect(sanitizeSafeHref("mailto:reader@example.com")).toBe("mailto:reader@example.com");
    expect(sanitizeSafeHref("#slide-2")).toBe("#slide-2");

    for (const bad of [
      "",
      "#",
      "javascript:alert(1)",
      "java\tscript:alert(1)",
      "vbscript:msgbox(1)",
      "data:text/html,<script>",
      "file:///etc/passwd",
      "//evil.com",
      "https://",
      "http:nohost",
    ]) {
      expect(sanitizeSafeHref(bad)).toBe("");
    }
  });

  it("detects presentation, spreadsheet, and pdf targets for direct files and zip-wrapped archives", () => {
    expect(isPresentationReaderTarget("pptx", null)).toBe(true);
    expect(isPresentationReaderTarget("zip", "slides/deck.odp/slide/1")).toBe(
      true,
    );
    expect(isPresentationReaderTarget("zip", "docs/readme.md")).toBe(false);

    expect(isSpreadsheetReaderTarget("xlsb", null)).toBe(true);
    expect(isSpreadsheetReaderTarget("zip", "finance/q1.xlsx/sheet/0")).toBe(
      true,
    );
    expect(isSpreadsheetReaderTarget("zip", "finance/data.sylk")).toBe(true);
    expect(isSpreadsheetReaderTarget("zip", "notes/book.epub")).toBe(false);

    expect(isPdfReaderTarget("pdf", null)).toBe(true);
    expect(isPdfReaderTarget("zip", "papers/paper.pdf/1")).toBe(true);
  });
});
