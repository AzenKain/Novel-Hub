import * as pdfjsLib from "pdfjs-dist";
import type { PDFDocumentProxy } from "pdfjs-dist";
import { withBasePath } from "@/config/basePath";
import type { PdfOutlineItem, RawPdfOutlineNode } from "@/types";

pdfjsLib.GlobalWorkerOptions.workerSrc = new URL(
  "pdfjs-dist/build/pdf.worker.min.mjs",
  import.meta.url,
).toString();

export { pdfjsLib };
export type { PDFDocumentProxy };

function pdfjsAssetDirUrl(subdir: string): string {
  const rel = withBasePath(`/pdfjs/${subdir}/`);
  if (
    typeof window !== "undefined" &&
    window.location?.origin &&
    window.location.origin !== "null"
  ) {
    return `${window.location.origin}${rel}`;
  }
  return rel;
}

/**
 * Returns local self-hosted PDF.js auxiliary asset URLs so WebAssembly image
 * decoders (JBIG2, OpenJPEG/JPEG2000, qcms), CMaps, Standard 14 fonts, and
 * ICC profiles work in both Vite dev and embedded production builds.
 */
export function getPdfAssetUrls() {
  return {
    wasmUrl: pdfjsAssetDirUrl("wasm"),
    cMapUrl: pdfjsAssetDirUrl("cmaps"),
    cMapPacked: true,
    standardFontDataUrl: pdfjsAssetDirUrl("standard_fonts"),
    iccUrl: pdfjsAssetDirUrl("iccs"),
  };
}

async function resolveOutlinePageNumber(
  doc: PDFDocumentProxy,
  dest: string | unknown[] | null,
): Promise<number | null> {
  if (!dest) {
    return null;
  }
  try {
    const resolved =
      typeof dest === "string" ? await doc.getDestination(dest) : dest;
    if (!Array.isArray(resolved) || resolved.length === 0) {
      return null;
    }
    const target = resolved[0];
    if (typeof target === "number" && Number.isFinite(target)) {
      return target + 1;
    }
    if (target && typeof target === "object") {
      const idx = await doc.getPageIndex(
        target as Parameters<PDFDocumentProxy["getPageIndex"]>[0],
      );
      return idx >= 0 ? idx + 1 : null;
    }
  } catch {
    return null;
  }
  return null;
}

export async function extractPdfOutlines(
  doc: PDFDocumentProxy,
): Promise<PdfOutlineItem[]> {
  try {
    const raw = (await doc.getOutline()) as RawPdfOutlineNode[] | null;
    if (!raw || raw.length === 0) {
      return [];
    }
    const mapNodes = async (
      nodes: RawPdfOutlineNode[],
      depth: number,
    ): Promise<PdfOutlineItem[]> => {
      if (depth > 8) return [];
      return Promise.all(
        nodes.map(async (node) => ({
          title: node.title?.trim() || "",
          pageNumber: await resolveOutlinePageNumber(doc, node.dest),
          children: node.items?.length
            ? await mapNodes(node.items, depth + 1)
            : [],
        })),
      );
    };
    return await mapNodes(raw, 0);
  } catch {
    return [];
  }
}
