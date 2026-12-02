import "pdfjs-dist/web/pdf_viewer.css";

import { Highlighter } from "lucide-react";
import React, { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { pdfjsLib } from "@/lib/pdfWorker";
import type { PdfPageCanvasProps } from "@/types";

const MAX_CANVAS_PIXELS = 8_388_608;
const MAX_CANVAS_DIM = 4096;

const PdfPageCanvasInner: React.FC<PdfPageCanvasProps> = ({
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
  const onPageDimensionsRef = useRef(onPageDimensions);
  onPageDimensionsRef.current = onPageDimensions;
  const [size, setSize] = useState<{ width: number; height: number } | null>(
    null,
  );

  useEffect(() => {
    let cancelled = false;
    let renderTask: { cancel: () => void; promise: Promise<unknown> } | null =
      null;
    let textLayerInstance: { cancel?: () => void } | null = null;
    let cleanupSelectionListeners: (() => void) | null = null;

    const renderPage = async () => {
      try {
        const page = await pdfDoc.getPage(pageNumber);
        if (cancelled) return;

        const naturalViewport = page.getViewport({ scale: 1 });
        onPageDimensionsRef.current?.(
          pageNumber,
          naturalViewport.width,
          naturalViewport.height,
        );

        const pageRotate = (page as { rotate?: number }).rotate || 0;
        const effectiveRotation = (pageRotate + rotation) % 360;
        const viewport = page.getViewport({
          scale,
          rotation: effectiveRotation,
        });
        const displayWidth = Math.max(1, Math.floor(viewport.width));
        const displayHeight = Math.max(1, Math.floor(viewport.height));
        setSize({
          width: displayWidth,
          height: displayHeight,
        });

        const canvas = canvasRef.current;
        if (!canvas) return;
        const rawDpr = Math.min(
          typeof window !== "undefined" ? window.devicePixelRatio || 1 : 1,
          2,
        );
        const pixelArea = Math.max(1, viewport.width * viewport.height);
        const areaDpr = Math.sqrt(MAX_CANVAS_PIXELS / pixelArea);
        const dimDpr = MAX_CANVAS_DIM / Math.max(1, viewport.width, viewport.height);
        const dpr = Math.max(0.5, Math.min(rawDpr, areaDpr, dimDpr));
        canvas.width = Math.max(1, Math.floor(viewport.width * dpr));
        canvas.height = Math.max(1, Math.floor(viewport.height * dpr));
        canvas.style.width = `${displayWidth}px`;
        canvas.style.height = `${displayHeight}px`;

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
          textContainer.replaceChildren();
          textContainer.style.width = "";
          textContainer.style.height = "";
          const userUnit = (page as { userUnit?: number }).userUnit || 1;
          const totalScale = scale * userUnit;
          textContainer.style.setProperty("--scale-factor", String(scale));
          textContainer.style.setProperty("--user-unit", String(userUnit));
          textContainer.style.setProperty(
            "--total-scale-factor",
            String(totalScale),
          );
          textContainer.style.setProperty("--scale-round-x", "1px");
          textContainer.style.setProperty("--scale-round-y", "1px");

          const tl = new pdfjsLib.TextLayer({
            textContentSource: page.streamTextContent({
              includeMarkedContent: false,
            }),
            container: textContainer,
            viewport,
          });
          textLayerInstance = tl;
          await tl.render();
          if (cancelled) return;

          const endOfContent = document.createElement("div");
          endOfContent.className = "endOfContent";
          textContainer.append(endOfContent);

          const onMouseDown = () => {
            textContainer.classList.add("selecting");
          };
          const onPointerEnd = () => {
            textContainer.classList.remove("selecting");
          };
          textContainer.addEventListener("mousedown", onMouseDown);
          window.addEventListener("pointerup", onPointerEnd);
          window.addEventListener("mouseup", onPointerEnd);
          cleanupSelectionListeners = () => {
            textContainer.removeEventListener("mousedown", onMouseDown);
            window.removeEventListener("pointerup", onPointerEnd);
            window.removeEventListener("mouseup", onPointerEnd);
            textContainer.classList.remove("selecting");
          };
        }
      } catch (err) {
        const name = (err as { name?: string })?.name;
        if (
          name !== "RenderingCancelledException" &&
          name !== "AbortException" &&
          !cancelled
        ) {
          console.error(`Failed to render PDF page ${pageNumber}`, err);
        }
      }
    };

    void renderPage();

    return () => {
      cancelled = true;
      cleanupSelectionListeners?.();
      try {
        renderTask?.cancel();
      } catch {}
      try {
        textLayerInstance?.cancel?.();
      } catch {}
    };
  }, [pdfDoc, pageNumber, scale, rotation]);

  return (
    <div
      data-pdf-page={pageNumber}
      className="pdf-page-surface relative shrink-0 mx-auto bg-white shadow-md rounded-sm overflow-hidden select-text"
      style={{
        width: size ? `${size.width}px` : undefined,
        height: size ? `${size.height}px` : undefined,
        filter: filterStyle !== "none" ? filterStyle : undefined,
      }}
    >
      <div className="pdf-canvas-wrapper">
        <canvas ref={canvasRef} className="block max-w-none" />
      </div>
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

export const PdfPageCanvas = React.memo(PdfPageCanvasInner);
