import * as pdfjsLib from "pdfjs-dist";
import type { PDFDocumentProxy } from "pdfjs-dist";
import type { PdfOutlineItem } from "@/types";

pdfjsLib.GlobalWorkerOptions.workerSrc = new URL(
  "pdfjs-dist/build/pdf.worker.min.mjs",
  import.meta.url,
).toString();

export { pdfjsLib };
export type { PDFDocumentProxy };

type RawOutlineNode = {
  title: string;
  dest: string | unknown[] | null;
  items?: RawOutlineNode[];
};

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
    const raw = (await doc.getOutline()) as RawOutlineNode[] | null;
    if (!raw || raw.length === 0) {
      return [];
    }
    const mapNodes = async (
      nodes: RawOutlineNode[],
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
