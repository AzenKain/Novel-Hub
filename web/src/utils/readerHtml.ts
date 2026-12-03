import DOMPurify from "dompurify";

export const isNavOnlyChapter = (title?: string | null) => {
  if (!title) return false;
  return /^\s*(mục lục|table of contents|contents|目次|목차)\s*$/i.test(
    title.trim(),
  );
};

export const sanitizeReaderHtml = (html: string) => {
  const normalized = (html || "").normalize("NFC");
  const stripped = normalized
    .replace(/<title\b[^>]*>[\s\S]*?<\/title>/gi, "")
    .replace(/<meta\b[^>]*>/gi, "")
    .replace(/<\/?(?:html|head|body)\b[^>]*>/gi, "")
    .replace(/<img\b(?![^>]*\bsrc=["'][^"']+)[\s\S]*?>/gi, "")
    .replace(/<img\b[^>]*\bsrc=["']\s*(?:#|about:blank)?\s*["'][^>]*>/gi, "")
    .replace(/<a\b[^>]*>\s*<\/a>/gi, "")
    .replace(/<p\b[^>]*>\s*<\/p>/gi, "");

  const clean = DOMPurify.sanitize(stripped, {
    USE_PROFILES: { html: true, svg: true },
    ADD_TAGS: [
      "svg",
      "image",
      "g",
      "use",
      "figure",
      "figcaption",
      "video",
      "audio",
      "source",
      "track",
    ],
    ADD_ATTR: [
      "target",
      "rel",
      "xlink:href",
      "href",
      "src",
      "viewBox",
      "preserveAspectRatio",
      "width",
      "height",
      "class",
      "align",
      "colspan",
      "rowspan",
      "start",
      "type",
      "id",
      "dir",
      "controls",
      "preload",
      "poster",
      "muted",
      "loop",
      "playsinline",
      "style",
      "hidden",
    ],
    FORBID_TAGS: [
      "script",
      "style",
      "iframe",
      "object",
      "embed",
      "base",
      "frame",
      "frameset",
      "math",
      "link",
    ],
    FORBID_ATTR: ["srcdoc"],
    ALLOWED_URI_REGEXP:
      /^(?:(?:(?:f|ht)tps?|mailto|tel|callto|cid|xmpp|blob|data):|[^a-z]|[a-z+.-]+(?:[^a-z+.-:]|$))/i,
  });

  if (typeof document !== "undefined") {
    const doc = new DOMParser().parseFromString(
      `<body>${clean}</body>`,
      "text/html",
    );

    // Remove explicitly hidden elements (e.g. hidden duplicate titles, hidden watermarks/copyright)
    doc
      .querySelectorAll(
        "[hidden], [style*='display: none'], [style*='display:none'], [style*='visibility: hidden'], [style*='visibility:hidden'], .d-none, .hidden, .invisible",
      )
      .forEach((el) => {
        el.remove();
      });

    doc
      .querySelectorAll('[align="justify" i], [style*="justify" i]')
      .forEach((el) => {
        if (el.closest(".worddoc-content")) {
          return;
        }
        el.setAttribute("align", "left");
        const style = el.getAttribute("style");
        if (style) {
          const cleaned = style
            .replace(/text-align\s*:\s*justify\s*;?/gi, "")
            .replace(/text-justify\s*:\s*[^;]+;?/gi, "")
            .replace(/^\s*;\s*/, "")
            .trim();
          el.setAttribute("style", cleaned);
        }
      });

    const imgs = doc.querySelectorAll("img");
    imgs.forEach((img) => {
      if (img.closest(".worddoc-content")) {
        return;
      }
      let highestOnlyChild: HTMLElement | null = null;
      let current = img.parentElement;
      while (
        current &&
        current.tagName.toLowerCase() !== "body" &&
        current.tagName.toLowerCase() !== "html"
      ) {
        const text = (current.textContent || "").trim();
        const imgCount = current.querySelectorAll("img").length;
        if (imgCount === 1 && text === "") {
          highestOnlyChild = current;
        }
        current = current.parentElement;
      }

      if (highestOnlyChild) {
        let node: HTMLElement | null = img.parentElement;
        while (node && node !== highestOnlyChild.parentElement) {
          node.classList.add("reader-image-page");
          Array.from(node.childNodes).forEach((child) => {
            if (
              child.nodeType === Node.TEXT_NODE &&
              (child.textContent || "").trim() === ""
            ) {
              child.remove();
            } else if (
              child.nodeType === Node.ELEMENT_NODE &&
              (child as HTMLElement).tagName.toLowerCase() === "br"
            ) {
              child.remove();
            }
          });
          node = node.parentElement;
        }
      } else {
        const parent = img.parentElement;
        if (parent && parent.tagName.toLowerCase() === "body") {
          const figure = doc.createElement("figure");
          figure.className = "reader-image-page";
          parent.insertBefore(figure, img);
          figure.appendChild(img);
        }
      }
    });

    return doc.body.innerHTML;
  }

  return clean;
};

/**
 * Validates reader hyperlink targets with an allowlist (`#...`, `http://`, `https://`, `mailto:`),
 * rejecting ASCII control characters (e.g. `java\tscript:`) and unsafe schemes.
 */
export function sanitizeSafeHref(raw?: string | null): string {
  const u = (raw || "").trim();
  if (!u) return "";
  for (let i = 0; i < u.length; i++) {
    const code = u.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return "";
  }
  if (u.startsWith("#")) {
    return u.length > 1 ? u : "";
  }
  const colon = u.indexOf(":");
  if (colon <= 0) return "";
  const scheme = u.slice(0, colon).toLowerCase();
  const rest = u.slice(colon + 1);
  if (scheme === "http" || scheme === "https") {
    if (!rest.startsWith("//")) return "";
    const after = rest.slice(2);
    const sepIdx = after.search(/[/?#\\]/);
    let auth = sepIdx >= 0 ? after.slice(0, sepIdx) : after;
    const at = auth.lastIndexOf("@");
    if (at >= 0) auth = auth.slice(at + 1);
    let host = auth;
    if (auth.startsWith("[")) {
      const closeIdx = auth.indexOf("]");
      if (closeIdx <= 1) return "";
      host = auth.slice(1, closeIdx);
    } else {
      const portIdx = auth.indexOf(":");
      if (portIdx >= 0) host = auth.slice(0, portIdx);
    }
    return host.length > 0 ? u : "";
  }
  if (scheme === "mailto") {
    const qIdx = rest.indexOf("?");
    const toPart = qIdx >= 0 ? rest.slice(0, qIdx) : rest;
    if (toPart.trim().length > 0) return u;
    if (qIdx >= 0) {
      const query = rest.slice(qIdx + 1);
      return query
        .split("&")
        .some((kv) => /^to=\s*\S/i.test(kv))
        ? u
        : "";
    }
    return "";
  }
  return "";
}

const PDF_EXT_RE = /^(pdf)$/i;
const PRESENTATION_EXT_RE =
  /^(pptx|pptm|potx|potm|ppsx|ppsm|ppt|pot|pps|odp|otp|fodp)$/i;
const SPREADSHEET_EXT_RE =
  /^(xlsx|xlsm|xltx|xltm|xlsb|xls|xlt|ods|ots|fods|csv|tsv|tab|slk|sylk)$/i;
const WORD_EXT_RE =
  /^(docx|docm|dotx|dotm|doc|dot|odt|ott|fodt|rtf|wordml|flatopc)$/i;

/**
 * Matches a reader format against either `book_file.format` or an archive-wrapped
 * `chapter.content_path` (e.g. `slides/deck.pptx/slide/1`, `ledger.xlsx/sheet/0`).
 */
export function matchesReaderFormat(
  extPattern: RegExp,
  fileFormat?: string | null,
  chapterContentPath?: string | null,
): boolean {
  if (fileFormat && extPattern.test(fileFormat.trim())) {
    return true;
  }
  if (!chapterContentPath) {
    return false;
  }
  const normalized = chapterContentPath.replace(/\\/g, "/");
  return normalized.split("/").some((segment) => {
    const dot = segment.lastIndexOf(".");
    if (dot < 0) return false;
    return extPattern.test(segment.slice(dot + 1));
  });
}

export const isPdfReaderTarget = (
  fileFormat?: string | null,
  chapterContentPath?: string | null,
) => matchesReaderFormat(PDF_EXT_RE, fileFormat, chapterContentPath);

export const isPresentationReaderTarget = (
  fileFormat?: string | null,
  chapterContentPath?: string | null,
) => matchesReaderFormat(PRESENTATION_EXT_RE, fileFormat, chapterContentPath);

export const isSpreadsheetReaderTarget = (
  fileFormat?: string | null,
  chapterContentPath?: string | null,
) => matchesReaderFormat(SPREADSHEET_EXT_RE, fileFormat, chapterContentPath);

export const isWordReaderTarget = (
  fileFormat?: string | null,
  chapterContentPath?: string | null,
) =>
  matchesReaderFormat(WORD_EXT_RE, fileFormat, chapterContentPath) ||
  /^(docx|doc|odt|rtf)-section:\d+/i.test((chapterContentPath || "").trim());
