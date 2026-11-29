import "pdfjs-dist/web/pdf_viewer.css";

import { Highlighter } from "lucide-react";
import React, { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { pdfjsLib, type PDFDocumentProxy } from "@/lib/pdfWorker";

interface PdfPageCanvasProps {
  pdfDoc: PDFDocumentProxy;
  pageNumber: number;
  scale: number;
  rotation: number;
  filterStyle: string;
  highlightCount?: number;
  onPageDimensions?: (pageNumber: number, width: number, height: number) => void;
}

export const PdfPageCanvas: React.FC<PdfPageCanvasProps> = ({
  pdfDoc,
  pageNumber,
  scale,
  rotation,
  filterStyle,
  highlightCount = 0,
  onPageDimensions,
}) => {
  const { t } = useTranslation();
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const textLayerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState<{ width: number; height: number } | null>(
    null,
  );

  useEffect(() => {
    let cancelled = false;
    let renderTask: { cancel: () => void; promise: Promise<unknown> } | null =
      null;
    let textLayerInstance: { cancel?: () => void } | null = null;

    const renderPage = async () => {
      try {
        const page = await pdfDoc.getPage(pageNumber);
        if (cancelled) return;

        const baseViewport = page.getViewport({ scale: 1, rotation });
        onPageDimensions?.(pageNumber, baseViewport.width, baseViewport.height);

        const viewport = page.getViewport({ scale, rotation });
        setSize({
          width: Math.floor(viewport.width),
          height: Math.floor(viewport.height),
        });

        const canvas = canvasRef.current;
        if (!canvas) return;
        const dpr = Math.min(
          typeof window !== "undefined" ? window.devicePixelRatio || 1 : 1,
          2.5,
        );
        canvas.width = Math.max(1, Math.floor(viewport.width * dpr));
        canvas.height = Math.max(1, Math.floor(viewport.height * dpr));
        canvas.style.width = `${Math.floor(viewport.width)}px`;
        canvas.style.height = `${Math.floor(viewport.height)}px`;

        const transform =
          dpr !== 1 ? [dpr, 0, 0, dpr, 0, 0] : undefined;
        renderTask = page.render({
          canvas,
          viewport,
          transform,
        });
        await renderTask.promise;
        if (cancelled) return;

        const textContainer = textLayerRef.current;
        if (
          textContainer &&
          typeof pdfjsLib.TextLayer === "function" &&
          typeof page.streamTextContent === "function"
        ) {
          textContainer.innerHTML = "";
          textContainer.style.setProperty("--total-scale-factor", String(scale));
          const tl = new pdfjsLib.TextLayer({
            textContentSource: page.streamTextContent(),
            container: textContainer,
            viewport,
          });
          textLayerInstance = tl;
          await tl.render();
        }
      } catch (err) {
        const name = (err as { name?: string })?.name;
        if (name !== "RenderingCancelledException" && !cancelled) {
          console.error(`Failed to render PDF page ${pageNumber}`, err);
        }
      }
    };

    void renderPage();

    return () => {
      cancelled = true;
      try {
        renderTask?.cancel();
      } catch {}
      try {
        textLayerInstance?.cancel?.();
      } catch {}
    };
  }, [pdfDoc, pageNumber, scale, rotation, onPageDimensions]);

  return (
    <div
      data-pdf-page={pageNumber}
      className="relative mx-auto bg-white shadow-md rounded-sm overflow-hidden select-text"
      style={{
        width: size ? `${size.width}px` : undefined,
        height: size ? `${size.height}px` : undefined,
        filter: filterStyle !== "none" ? filterStyle : undefined,
      }}
    >
      <canvas ref={canvasRef} className="block" />
      <div ref={textLayerRef} className="textLayer" />
      {highlightCount > 0 && (
        <div
          className="pointer-events-none absolute top-2 right-2 z-10 flex items-center gap-1 rounded-full bg-amber-500/90 px-2 py-0.5 text-[11px] font-semibold text-white shadow"
          title={t("reader.pdf_page_highlights", "{{count}} highlight(s)", {
            count: highlightCount,
          })}
        >
          <Highlighter className="w-3 h-3" />
          <span>{highlightCount}</span>
        </div>
      )}
    </div>
  );
};
