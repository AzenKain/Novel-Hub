import React, { useCallback, useEffect, useRef, useState } from "react";
import { GripHorizontal, RotateCcw } from "lucide-react";
import type {
  GridFloatingObjectsLayerProps,
  GridObjectLayoutOverride,
} from "@/types";
import { GridChartSvg } from "./GridChartSvg";

interface ResolvedAnchor {
  baseLeft: number;
  baseTop: number;
  baseWidth: number;
  baseHeight: number;
}

export const GridFloatingObjectsLayer: React.FC<
  GridFloatingObjectsLayerProps
> = ({
  t,
  sheet,
  zoom,
  colCount,
  rowHeaderWidth,
  totalColsWidth,
  colLeftOffsets,
  freezeRowCount,
  frozenOffsets,
  frozenIndexByRowNum,
  frozenHeightTotal,
  bodyOffsets,
  bodyIndexByRowNum,
  overrides,
  onChangeOverride,
  onResetOverride,
  onImageClick,
}) => {
  const [activeKey, setActiveKey] = useState<string | null>(null);
  const cleanupRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    return () => {
      cleanupRef.current?.();
      cleanupRef.current = null;
    };
  }, []);

  const resolveAnchor = useCallback(
    (
      anchorRowRaw: number | undefined,
      anchorColRaw: number | undefined,
      dxPxRaw: number | undefined,
      dyPxRaw: number | undefined,
      widthPxRaw: number | undefined,
      heightPxRaw: number | undefined,
      defaultW: number,
      defaultH: number,
    ): ResolvedAnchor | null => {
      if (anchorRowRaw === undefined && anchorColRaw === undefined) {
        return null;
      }
      const anchorRow = anchorRowRaw ?? 0;
      const anchorCol = anchorColRaw ?? 0;
      const topBase =
        anchorRow < freezeRowCount
          ? (frozenOffsets[frozenIndexByRowNum.get(anchorRow) ?? 0] ?? 0) -
            frozenHeightTotal
          : bodyOffsets[bodyIndexByRowNum.get(anchorRow) ?? -1];
      if (topBase === undefined || Number.isNaN(topBase)) return null;

      const colLeft =
        anchorCol < colCount
          ? colLeftOffsets[anchorCol]
          : rowHeaderWidth +
            totalColsWidth +
            (anchorCol - colCount) *
              Math.round((sheet.default_col_width_px || 96) * zoom);

      return {
        baseLeft: colLeft + Math.round((dxPxRaw || 0) * zoom),
        baseTop: topBase + Math.round((dyPxRaw || 0) * zoom),
        baseWidth: widthPxRaw || defaultW,
        baseHeight: heightPxRaw || defaultH,
      };
    },
    [
      freezeRowCount,
      frozenOffsets,
      frozenIndexByRowNum,
      frozenHeightTotal,
      bodyOffsets,
      bodyIndexByRowNum,
      colCount,
      colLeftOffsets,
      rowHeaderWidth,
      totalColsWidth,
      sheet.default_col_width_px,
      zoom,
    ],
  );

  const startDrag = useCallback(
    (
      e: React.PointerEvent,
      key: string,
      anchor: ResolvedAnchor,
      minW: number,
      minH: number,
      onClickOnly?: () => void,
    ) => {
      if (e.button !== 0) return;
      const target = e.target as HTMLElement | null;
      if (target?.closest?.('[data-object-control="true"]')) {
        return;
      }
      if (
        e.pointerType === "touch" &&
        !target?.closest?.('[data-object-drag-handle="true"]')
      ) {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      cleanupRef.current?.();
      setActiveKey(key);

      const safeZoom = zoom > 0 ? zoom : 1;
      const existing: GridObjectLayoutOverride = overrides[key] ?? {
        dx: 0,
        dy: 0,
      };
      const startX = e.clientX;
      const startY = e.clientY;
      let moved = false;

      const onMove = (ev: PointerEvent) => {
        const pxDeltaX = ev.clientX - startX;
        const pxDeltaY = ev.clientY - startY;
        if (!moved && Math.hypot(pxDeltaX, pxDeltaY) > 4) {
          moved = true;
        }
        const rawDx = existing.dx + pxDeltaX / safeZoom;
        const rawDy = existing.dy + pxDeltaY / safeZoom;
        const clampedDx = Math.max(
          (rowHeaderWidth - anchor.baseLeft) / safeZoom,
          rawDx,
        );
        const clampedDy = Math.max(-anchor.baseTop / safeZoom, rawDy);
        onChangeOverride(key, {
          dx: Math.round(clampedDx),
          dy: Math.round(clampedDy),
          widthPx: existing.widthPx,
          heightPx: existing.heightPx,
        });
      };

      const finish = () => {
        window.removeEventListener("pointermove", onMove);
        window.removeEventListener("pointerup", finish);
        window.removeEventListener("pointercancel", finish);
        cleanupRef.current = null;
        if (!moved && onClickOnly) {
          onClickOnly();
        }
      };

      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", finish);
      window.addEventListener("pointercancel", finish);
      cleanupRef.current = finish;

      void minW;
      void minH;
    },
    [zoom, overrides, rowHeaderWidth, onChangeOverride],
  );

  const startResize = useCallback(
    (
      e: React.PointerEvent,
      key: string,
      anchor: ResolvedAnchor,
      minW: number,
      minH: number,
    ) => {
      if (e.button !== 0) return;
      e.preventDefault();
      e.stopPropagation();
      cleanupRef.current?.();
      setActiveKey(key);

      const safeZoom = zoom > 0 ? zoom : 1;
      const existing: GridObjectLayoutOverride = overrides[key] ?? {
        dx: 0,
        dy: 0,
      };
      const origW = existing.widthPx ?? anchor.baseWidth;
      const origH = existing.heightPx ?? anchor.baseHeight;
      const startX = e.clientX;
      const startY = e.clientY;

      const onMove = (ev: PointerEvent) => {
        const deltaW = (ev.clientX - startX) / safeZoom;
        const deltaH = (ev.clientY - startY) / safeZoom;
        onChangeOverride(key, {
          dx: existing.dx,
          dy: existing.dy,
          widthPx: Math.max(minW, Math.round(origW + deltaW)),
          heightPx: Math.max(minH, Math.round(origH + deltaH)),
        });
      };

      const finish = () => {
        window.removeEventListener("pointermove", onMove);
        window.removeEventListener("pointerup", finish);
        window.removeEventListener("pointercancel", finish);
        cleanupRef.current = null;
      };

      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", finish);
      window.addEventListener("pointercancel", finish);
      cleanupRef.current = finish;
    },
    [zoom, overrides, onChangeOverride],
  );

  const renderControlsOverlay = (
    key: string,
    hasOverride: boolean,
    anchor: ResolvedAnchor,
    minW: number,
    minH: number,
  ) => (
    <>
      <div
        className={`absolute top-1.5 right-1.5 z-10 flex items-center gap-1 transition-opacity ${
          hasOverride || activeKey === key
            ? "opacity-95"
            : "opacity-90 sm:opacity-0 sm:group-hover:opacity-95"
        }`}
      >
        <span
          data-object-drag-handle="true"
          title={t("reader.grid.drag_to_move", "Drag to move")}
          className="inline-flex items-center justify-center w-6 h-5 rounded bg-slate-900/75 text-white cursor-grab active:cursor-grabbing shadow-sm touch-none"
        >
          <GripHorizontal className="w-3.5 h-3.5" />
        </span>

        {hasOverride && (
          <button
            type="button"
            data-object-control="true"
            data-testid="grid-object-reset-btn"
            aria-label={t(
              "reader.grid.reset_object_position",
              "Reset position",
            )}
            title={t("reader.grid.reset_object_position", "Reset position")}
            onClick={(ev) => {
              ev.stopPropagation();
              onResetOverride(key);
            }}
            className="inline-flex items-center justify-center w-6 h-5 rounded bg-emerald-600 text-white hover:bg-emerald-700 shadow-sm cursor-pointer"
          >
            <RotateCcw className="w-3 h-3" />
          </button>
        )}
      </div>

      <div
        role="separator"
        aria-orientation="horizontal"
        data-object-control="true"
        data-testid="grid-object-resize-handle"
        title={t("reader.grid.resize_object", "Drag corner to resize")}
        onPointerDown={(ev) => startResize(ev, key, anchor, minW, minH)}
        className={`absolute bottom-0 right-0 z-10 w-6 h-6 sm:w-4 sm:h-4 cursor-nwse-resize flex items-end justify-end p-0.5 touch-none transition-opacity ${
          activeKey === key ? "opacity-100" : "opacity-60 group-hover:opacity-100"
        }`}
      >
        <span className="w-2.5 h-2.5 border-r-2 border-b-2 border-slate-500/80 rounded-br-[1px]" />
      </div>
    </>
  );

  return (
    <div
      className="absolute inset-0 pointer-events-none"
      style={{ zIndex: 14 }}
    >
      {(sheet.images || []).map((img, idx) => {
        if (!img.asset_url) return null;
        const anchor = resolveAnchor(
          img.anchor_row,
          img.anchor_col,
          img.anchor_dx_px,
          img.anchor_dy_px,
          img.width_px,
          img.height_px,
          260,
          200,
        );
        if (!anchor) return null;

        const key = `image-${idx}`;
        const ov = overrides[key];
        const hasOverride = Boolean(
          ov &&
            (ov.dx !== 0 ||
              ov.dy !== 0 ||
              ov.widthPx !== undefined ||
              ov.heightPx !== undefined),
        );
        const minW = 80;
        const minH = 60;
        const wPx = Math.max(
          minW,
          Math.round((ov?.widthPx ?? anchor.baseWidth) * zoom),
        );
        const hPx = Math.max(
          minH,
          Math.round((ov?.heightPx ?? anchor.baseHeight) * zoom),
        );
        const left = Math.max(
          rowHeaderWidth,
          anchor.baseLeft + Math.round((ov?.dx ?? 0) * zoom),
        );
        const top = Math.max(
          0,
          anchor.baseTop + Math.round((ov?.dy ?? 0) * zoom),
        );

        return (
          <div
            key={img.asset_path || key}
            data-testid="grid-canvas-image"
            title={img.alt || undefined}
            onPointerDown={(ev) =>
              startDrag(ev, key, anchor, minW, minH, () =>
                onImageClick?.(img.asset_url!, img.alt),
              )
            }
            className={`group pointer-events-auto absolute bg-white/95 rounded border overflow-hidden cursor-grab active:cursor-grabbing shadow-sm hover:ring-2 hover:ring-emerald-500 ${
              activeKey === key
                ? "border-emerald-500 ring-2 ring-emerald-500/40"
                : "border-slate-300/80"
            }`}
            style={{
              top,
              left,
              width: wPx,
              height: hPx,
              zIndex: activeKey === key ? 25 : 15,
            }}
          >
            <img
              src={img.asset_url}
              alt={img.alt || ""}
              draggable={false}
              className="w-full h-full object-contain pointer-events-none"
            />
            {renderControlsOverlay(key, hasOverride, anchor, minW, minH)}
          </div>
        );
      })}

      {(sheet.charts || []).map((ch, idx) => {
        const anchor = resolveAnchor(
          ch.anchor_row,
          ch.anchor_col,
          ch.anchor_dx_px,
          ch.anchor_dy_px,
          ch.width_px,
          ch.height_px,
          480,
          300,
        );
        if (!anchor) return null;

        const key = `chart-${idx}`;
        const ov = overrides[key];
        const hasOverride = Boolean(
          ov &&
            (ov.dx !== 0 ||
              ov.dy !== 0 ||
              ov.widthPx !== undefined ||
              ov.heightPx !== undefined),
        );
        const minW = 180;
        const minH = 140;
        const wPx = Math.max(
          minW,
          Math.round((ov?.widthPx ?? anchor.baseWidth) * zoom),
        );
        const hPx = Math.max(
          minH,
          Math.round((ov?.heightPx ?? anchor.baseHeight) * zoom),
        );
        const left = Math.max(
          rowHeaderWidth,
          anchor.baseLeft + Math.round((ov?.dx ?? 0) * zoom),
        );
        const top = Math.max(
          0,
          anchor.baseTop + Math.round((ov?.dy ?? 0) * zoom),
        );

        return (
          <div
            key={ch.title ? `${ch.title}-${idx}` : key}
            data-testid="grid-canvas-chart"
            onPointerDown={(ev) => startDrag(ev, key, anchor, minW, minH)}
            className={`group pointer-events-auto absolute rounded border bg-white text-slate-900 shadow-sm overflow-hidden cursor-grab active:cursor-grabbing ${
              activeKey === key
                ? "border-emerald-500 ring-2 ring-emerald-500/40"
                : "border-slate-300/90"
            }`}
            style={{
              top,
              left,
              width: wPx,
              height: hPx,
              zIndex: activeKey === key ? 25 : 15,
            }}
          >
            <GridChartSvg chart={ch} width={wPx} height={hPx} />
            {renderControlsOverlay(key, hasOverride, anchor, minW, minH)}
          </div>
        );
      })}
    </div>
  );
};
