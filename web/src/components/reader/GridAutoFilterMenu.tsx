import React, { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ArrowDownZA, ArrowUpAZ, FilterX, Search } from "lucide-react";
import type { GridAutoFilterMenuProps } from "@/types";

const MENU_WIDTH = 260;
const MENU_EST_HEIGHT = 390;

export const GridAutoFilterMenu: React.FC<GridAutoFilterMenuProps> = ({
  t,
  theme,
  col,
  colLabel,
  anchorRect,
  options,
  selectedValues,
  sortDirection,
  onSort,
  onApply,
  onClear,
  onClose,
}) => {
  const menuRef = useRef<HTMLDivElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const selectAllRef = useRef<HTMLInputElement>(null);

  const [search, setSearch] = useState("");
  const [checkedSet, setCheckedSet] = useState<Set<string>>(() =>
    selectedValues === null
      ? new Set(options.map((o) => o.value))
      : new Set(selectedValues),
  );

  useEffect(() => {
    setSearch("");
    setCheckedSet(
      selectedValues === null
        ? new Set(options.map((o) => o.value))
        : new Set(selectedValues),
    );
  }, [col, options, selectedValues]);

  useEffect(() => {
    const id = window.requestAnimationFrame(() => {
      searchInputRef.current?.focus();
    });
    return () => window.cancelAnimationFrame(id);
  }, [col]);

  useEffect(() => {
    const onPointerDown = (ev: PointerEvent) => {
      const target = ev.target as HTMLElement | null;
      if (menuRef.current && target && menuRef.current.contains(target)) {
        return;
      }
      if (
        target?.closest?.(
          `[data-testid="grid-autofilter-btn"][data-col="${col}"]`,
        )
      ) {
        return;
      }
      onClose();
    };
    document.addEventListener("pointerdown", onPointerDown, true);
    return () =>
      document.removeEventListener("pointerdown", onPointerDown, true);
  }, [col, onClose]);

  const blanksLabel = t("reader.grid.filter_blanks", "(Blanks)");
  const trimmedSearch = search.trim().toLowerCase();

  const visibleOptions = useMemo(() => {
    if (!trimmedSearch) return options;
    return options.filter((opt) => {
      const label = opt.value === "" ? blanksLabel : opt.value;
      return label.toLowerCase().includes(trimmedSearch);
    });
  }, [options, trimmedSearch, blanksLabel]);

  const allVisibleChecked =
    visibleOptions.length > 0 &&
    visibleOptions.every((o) => checkedSet.has(o.value));
  const someVisibleChecked =
    visibleOptions.some((o) => checkedSet.has(o.value)) && !allVisibleChecked;

  useEffect(() => {
    if (selectAllRef.current) {
      selectAllRef.current.indeterminate = someVisibleChecked;
    }
  }, [someVisibleChecked]);

  const finalAllowed = useMemo(() => {
    const next: string[] = [];
    for (const o of visibleOptions) {
      if (checkedSet.has(o.value)) {
        next.push(o.value);
      }
    }
    return next;
  }, [visibleOptions, checkedSet]);

  const canApply = finalAllowed.length > 0;

  const handleToggleAll = () => {
    setCheckedSet((prev) => {
      const next = new Set(prev);
      if (allVisibleChecked) {
        for (const o of visibleOptions) {
          next.delete(o.value);
        }
      } else {
        for (const o of visibleOptions) {
          next.add(o.value);
        }
      }
      return next;
    });
  };

  const handleToggleValue = (val: string) => {
    setCheckedSet((prev) => {
      const next = new Set(prev);
      if (next.has(val)) {
        next.delete(val);
      } else {
        next.add(val);
      }
      return next;
    });
  };

  const handleApply = () => {
    if (!canApply) return;
    if (!trimmedSearch && finalAllowed.length === options.length) {
      onApply(null);
    } else {
      onApply(finalAllowed);
    }
    onClose();
  };

  const vw = typeof window !== "undefined" ? window.innerWidth : 1280;
  const vh = typeof window !== "undefined" ? window.innerHeight : 800;
  const menuWidth = Math.min(MENU_WIDTH, Math.max(200, vw - 16));
  const maxMenuHeight = Math.min(MENU_EST_HEIGHT, Math.max(220, vh - 16));
  const left = Math.max(
    8,
    Math.min(anchorRect.right - menuWidth, vw - menuWidth - 8),
  );
  const top =
    anchorRect.bottom + 2 + maxMenuHeight <= vh
      ? anchorRect.bottom + 2
      : Math.max(8, vh - maxMenuHeight - 8);

  const isDark =
    theme === "dark" ||
    theme === "dim" ||
    theme === "coffee" ||
    theme === "custom";

  const surfaceCls = isDark
    ? "bg-slate-900 text-slate-100 border-slate-700 shadow-2xl"
    : "bg-white text-slate-800 border-slate-300 shadow-xl";
  const hoverCls = isDark ? "hover:bg-slate-800" : "hover:bg-slate-100";
  const borderSubCls = isDark ? "border-slate-700" : "border-slate-200";
  const inputCls = isDark
    ? "bg-slate-800 border-slate-600 text-slate-100 placeholder:text-slate-400"
    : "bg-white border-slate-300 text-slate-800 placeholder:text-slate-400";

  const menuEl = (
    <div
      ref={menuRef}
      role="dialog"
      aria-label={t("reader.grid.filter_menu", "Filter {{col}}", {
        col: colLabel,
      })}
      data-testid="grid-autofilter-menu"
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === "Escape") {
          e.preventDefault();
          onClose();
        }
      }}
      style={{
        top,
        left,
        width: menuWidth,
        maxHeight: maxMenuHeight,
        zIndex: 9999,
      }}
      className={`fixed rounded-md border text-xs select-none flex flex-col overflow-y-auto ${surfaceCls}`}
    >
      <div className={`p-1.5 border-b ${borderSubCls} flex flex-col gap-0.5`}>
        <button
          type="button"
          onClick={() => {
            onSort("asc");
            onClose();
          }}
          className={`flex items-center gap-2 w-full px-2 py-1.5 rounded text-left ${hoverCls} ${
            sortDirection === "asc" ? "text-emerald-500 font-medium" : ""
          }`}
        >
          <ArrowUpAZ className="w-4 h-4 shrink-0" />
          <span>{t("reader.grid.filter_sort_az", "Sort A to Z")}</span>
        </button>

        <button
          type="button"
          onClick={() => {
            onSort("desc");
            onClose();
          }}
          className={`flex items-center gap-2 w-full px-2 py-1.5 rounded text-left ${hoverCls} ${
            sortDirection === "desc" ? "text-emerald-500 font-medium" : ""
          }`}
        >
          <ArrowDownZA className="w-4 h-4 shrink-0" />
          <span>{t("reader.grid.filter_sort_za", "Sort Z to A")}</span>
        </button>

        <div className={`my-1 border-t ${borderSubCls}`} />

        <button
          type="button"
          disabled={selectedValues === null}
          onClick={() => {
            onClear();
            onClose();
          }}
          className={`flex items-center gap-2 w-full px-2 py-1.5 rounded text-left truncate ${
            selectedValues === null
              ? "opacity-45 cursor-not-allowed"
              : hoverCls
          }`}
        >
          <FilterX className="w-4 h-4 shrink-0" />
          <span className="truncate">
            {t("reader.grid.filter_clear_col", 'Clear filter from "{{col}}"', {
              col: colLabel,
            })}
          </span>
        </button>
      </div>

      <div className="p-2 flex flex-col gap-2">
        <div className="relative">
          <Search className="w-3.5 h-3.5 opacity-55 absolute left-2 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            ref={searchInputRef}
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && canApply) {
                e.preventDefault();
                handleApply();
              }
            }}
            placeholder={t("reader.grid.filter_search_placeholder", "Search")}
            className={`w-full pl-7 pr-2 py-1 rounded border text-xs focus:outline-none focus:ring-1 focus:ring-emerald-500 ${inputCls}`}
          />
        </div>

        <div
          className={`rounded border ${borderSubCls} max-h-48 overflow-y-auto p-1 flex flex-col gap-0.5`}
        >
          {visibleOptions.length > 0 && (
            <label
              className={`flex items-center gap-2 px-1.5 py-1 rounded cursor-pointer font-medium ${hoverCls}`}
            >
              <input
                ref={selectAllRef}
                type="checkbox"
                checked={allVisibleChecked}
                onChange={handleToggleAll}
                className="accent-emerald-600 rounded"
              />
              <span className="truncate">
                {trimmedSearch
                  ? t(
                      "reader.grid.filter_select_all_search",
                      "(Select All Search Results)",
                    )
                  : t("reader.grid.filter_select_all", "(Select All)")}
              </span>
            </label>
          )}

          {visibleOptions.length === 0 ? (
            <div className="px-2 py-3 text-center opacity-60">
              {t("reader.grid.filter_no_matches", "No matching values")}
            </div>
          ) : (
            visibleOptions.map((opt) => {
              const label = opt.value === "" ? blanksLabel : opt.value;
              const isChecked = checkedSet.has(opt.value);
              return (
                <label
                  key={opt.value || "__blank__"}
                  className={`flex items-center justify-between gap-2 px-1.5 py-1 rounded cursor-pointer ${hoverCls}`}
                  title={label}
                >
                  <span className="flex items-center gap-2 min-w-0">
                    <input
                      type="checkbox"
                      checked={isChecked}
                      onChange={() => handleToggleValue(opt.value)}
                      className="accent-emerald-600 rounded shrink-0"
                    />
                    <span className="truncate">{label}</span>
                  </span>
                  <span className="text-[10px] opacity-55 shrink-0">
                    {opt.count}
                  </span>
                </label>
              );
            })
          )}
        </div>

        <div className="flex items-center justify-end gap-1.5 pt-0.5">
          <button
            type="button"
            data-testid="grid-autofilter-apply"
            disabled={!canApply}
            onClick={handleApply}
            className="px-3 py-1 rounded bg-emerald-600 text-white font-medium hover:bg-emerald-700 disabled:opacity-45 disabled:cursor-not-allowed"
          >
            {t("reader.grid.filter_apply", "OK")}
          </button>
          <button
            type="button"
            data-testid="grid-autofilter-cancel"
            onClick={onClose}
            className={`px-3 py-1 rounded border ${borderSubCls} ${hoverCls}`}
          >
            {t("reader.grid.filter_cancel", "Cancel")}
          </button>
        </div>
      </div>
    </div>
  );

  if (typeof document !== "undefined" && document.body) {
    return createPortal(menuEl, document.body);
  }
  return menuEl;
};
