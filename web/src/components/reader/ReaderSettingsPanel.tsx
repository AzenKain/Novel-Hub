import type { TFunction } from "i18next";
import {
  AlignCenter,
  AlignLeft,
  AlignRight,
  BookText,
  Eye,
  Minus,
  Moon,
  Palette,
  Plus,
  RotateCcw,
  Sun,
  SunMoon,
} from "lucide-react";
import React, { useEffect } from "react";

import type {
  PageAnimation,
  PageFit,
  ReaderTheme,
  ReadingDirection,
  ReadingMode,
  TextAlignment,
} from "@/stores";
import { useReaderStore } from "@/stores/readerStore";
import {
  useCustomFontsQuery,
  useCustomThemesQuery,
} from "@/hooks/useCustomization";

type ReaderSettingsPanelProps = {
  t: TFunction;
  theme: ReaderTheme;
  fontFamily: string;
  fontSize: number;
  lineHeight: number;
  maxWidth: number;
  textAlign?: TextAlignment;
  effectiveReadingMode: ReadingMode;
  canUseDoubleMode: boolean;
  isVisualContent: boolean;
  isCustomStage?: boolean;
  readingDirection: ReadingDirection;
  pageFit: PageFit;
  pageAnimation: PageAnimation;
  setTheme: (theme: ReaderTheme) => void;
  setFontFamily: (family: string) => void;
  setFontSize: (size: number | ((prev: number) => number)) => void;
  setLineHeight: (height: number | ((prev: number) => number)) => void;
  setMaxWidth: (width: number | ((prev: number) => number)) => void;
  setTextAlign?: (align: TextAlignment) => void;
  setReadingMode: (mode: ReadingMode) => void;
  setReadingDirection: (direction: ReadingDirection) => void;
  setPageFit: (fit: PageFit) => void;
  setPageAnimation: (anim: PageAnimation) => void;
  resetSettings: () => void;
};

type ThemeChoice = {
  id: ReaderTheme;
  labelKey: string;
  fallback: string;
  renderIcon: () => React.ReactNode;
};

const STANDARD_THEME_CHOICES: ThemeChoice[] = [
  {
    id: "light",
    labelKey: "reader.theme_light",
    fallback: "Light",
    renderIcon: () => <Sun className="h-4 w-4" />,
  },
  {
    id: "sepia",
    labelKey: "reader.theme_sepia",
    fallback: "Sepia",
    renderIcon: () => <AlignLeft className="h-4 w-4" />,
  },
  {
    id: "warm",
    labelKey: "reader.theme_warm",
    fallback: "Warm",
    renderIcon: () => <span className="text-xs font-bold">W</span>,
  },
  {
    id: "coffee",
    labelKey: "common.coffee",
    fallback: "Coffee",
    renderIcon: () => <span className="text-xs font-bold">C</span>,
  },
  {
    id: "dark",
    labelKey: "reader.theme_dark",
    fallback: "Dark",
    renderIcon: () => <Moon className="h-4 w-4" />,
  },
  {
    id: "dim",
    labelKey: "reader.theme_dim",
    fallback: "Dim",
    renderIcon: () => <span className="text-xs font-bold opacity-75">D</span>,
  },
  {
    id: "eink",
    labelKey: "reader.eink",
    fallback: "E-Ink",
    renderIcon: () => <Eye className="h-4 w-4" />,
  },
  {
    id: "custom",
    labelKey: "reader.theme_custom",
    fallback: "Custom",
    renderIcon: () => <Palette className="h-4 w-4" />,
  },
];

const COMIC_THEME_ORDER: ReaderTheme[] = [
  "dark",
  "dim",
  "light",
  "sepia",
  "warm",
  "coffee",
  "eink",
  "custom",
];

const COMIC_THEME_CHOICES: ThemeChoice[] = COMIC_THEME_ORDER.map(
  (id) => STANDARD_THEME_CHOICES.find((choice) => choice.id === id)!,
);

const PANEL_CONTAINER_CLASS =
  "reader-settings-panel absolute right-0 top-full z-50 mt-2 max-h-[80dvh] w-[80vw] max-w-[80vw] sm:w-96 md:w-[440px] sm:max-w-md overflow-y-auto rounded-2xl border p-3.5 sm:p-5 shadow-2xl transition-colors duration-300";

const SEGMENT_BTN_CLASS =
  "reader-segment-btn btn h-auto min-h-7.5 flex items-center justify-center rounded-lg px-1 py-1.5 text-center text-[11px] leading-tight";

/**
 * Renders the theme grid and inline custom color picker drawer.
 */
const ReaderThemeSection: React.FC<{
  t: TFunction;
  theme: ReaderTheme;
  isVisualContent: boolean;
  setTheme: (theme: ReaderTheme) => void;
}> = ({ t, theme, isVisualContent, setTheme }) => {
  const { customBg, customText, customAccent, customCss, setCustomThemeColors } =
    useReaderStore();
  const { data: customThemes = [] } = useCustomThemesQuery();
  const choices = isVisualContent
    ? COMIC_THEME_CHOICES
    : STANDARD_THEME_CHOICES;
  const einkTitle = isVisualContent
    ? t("reader.eink_title")
    : t("reader.eink_title_fast");

  return (
    <div className="mb-5">
      <div className="mb-2 flex items-center justify-between">
        <span className="text-sm font-medium opacity-80">
          {t("reader.theme", "Theme & Appearance")}
        </span>
      </div>
      <div className="grid grid-cols-4 gap-2">
        {choices.map((choice) => (
          <button
            key={choice.id}
            type="button"
            onClick={() => setTheme(choice.id)}
            title={choice.id === "eink" ? einkTitle : undefined}
            className={`reader-theme-choice flex flex-col items-center justify-center gap-1 rounded-xl border py-2 px-1 transition-all ${
              theme === choice.id ? "reader-theme-choice-active" : ""
            }`}
          >
            {choice.renderIcon()}
            <span className="text-[10px] font-medium">
              {t(choice.labelKey, choice.fallback)}
            </span>
          </button>
        ))}
      </div>

      {theme === "custom" && (
        <div className="mt-3 p-3 rounded-xl bg-base-200/50 border border-current/10 space-y-3 animate-in fade-in duration-200">
          {customThemes.length > 0 && (
            <div>
              <label className="text-[11px] font-semibold opacity-70 block mb-1">
                {t("reader.saved_themes", "Saved Custom Themes")}:
              </label>
              <div className="flex flex-wrap gap-1.5">
                {customThemes.map((th) => (
                  <button
                    key={th.id}
                    type="button"
                    onClick={() =>
                      setCustomThemeColors(
                        th.bg_color,
                        th.text_color,
                        th.accent_color,
                        th.custom_css,
                      )
                    }
                    className="btn btn-xs btn-ghost border border-current/20 rounded-lg text-[11px]"
                    style={{
                      backgroundColor: th.bg_color,
                      color: th.text_color,
                      borderColor: th.accent_color,
                    }}
                  >
                    {th.name}
                  </button>
                ))}
              </div>
            </div>
          )}

          <div className="grid grid-cols-3 gap-2">
            {(
              [
                {
                  labelKey: "reader.bg_color",
                  fallback: "Background",
                  value: customBg,
                  onPick: (val: string) =>
                    setCustomThemeColors(val, customText, customAccent, customCss),
                },
                {
                  labelKey: "reader.text_color",
                  fallback: "Text",
                  value: customText,
                  onPick: (val: string) =>
                    setCustomThemeColors(customBg, val, customAccent, customCss),
                },
                {
                  labelKey: "reader.accent_color",
                  fallback: "Accent",
                  value: customAccent,
                  onPick: (val: string) =>
                    setCustomThemeColors(customBg, customText, val, customCss),
                },
              ] as const
            ).map((picker) => (
              <div key={picker.labelKey}>
                <label className="text-[10px] font-semibold opacity-70 block mb-1">
                  {t(picker.labelKey, picker.fallback)}
                </label>
                <div className="flex items-center gap-1">
                  <input
                    type="color"
                    value={picker.value}
                    onChange={(e) => picker.onPick(e.target.value)}
                    className="w-7 h-7 rounded border border-current/20 cursor-pointer p-0"
                  />
                  <span className="font-mono text-[10px] opacity-70 uppercase">
                    {picker.value}
                  </span>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
};

/**
 * Shared content-width slider used by both comic and reflowable text readers.
 */
const ContentWidthControl: React.FC<{
  t: TFunction;
  maxWidth: number;
  maxContentWidth: number;
  setMaxWidth: (width: number) => void;
}> = ({ t, maxWidth, maxContentWidth, setMaxWidth }) => (
  <div className="mb-4">
    <div className="mb-2 flex items-center justify-between">
      <span className="text-sm font-medium opacity-80">
        {t("reader.content_width", "Content Width")}
      </span>
      <span className="font-mono text-xs opacity-50">
        {maxWidth >= maxContentWidth
          ? `${t("common.full", "Full")} (${maxContentWidth}px)`
          : `${maxWidth}px`}
      </span>
    </div>
    <input
      type="range"
      min="400"
      max={maxContentWidth}
      step="50"
      value={Math.min(maxWidth, maxContentWidth)}
      onChange={(event) => setMaxWidth(parseInt(event.target.value, 10))}
      className="range range-primary range-sm w-full"
    />
  </div>
);

/**
 * Shared direction + page-animation controls for paged modes across comics and text.
 */
const PagedNavigationControls: React.FC<{
  t: TFunction;
  readingDirection: ReadingDirection;
  pageFit: PageFit;
  pageAnimation: PageAnimation;
  showPageFit: boolean;
  setReadingDirection: (dir: ReadingDirection) => void;
  setPageFit: (fit: PageFit) => void;
  setPageAnimation: (anim: PageAnimation) => void;
}> = ({
  t,
  readingDirection,
  pageFit,
  pageAnimation,
  showPageFit,
  setReadingDirection,
  setPageFit,
  setPageAnimation,
}) => (
  <>
    <div className="mt-4 border-t border-current/10 pt-4">
      <div className="mb-2 flex items-center justify-between">
        <span className="text-sm font-medium opacity-80">
          {t("reader.direction", "Reading Direction")}
        </span>
      </div>
      <div className="grid grid-cols-2 gap-1">
        {(
          [
            {
              value: "ltr" as const,
              label: t("reader.direction_ltr", "Left to right"),
            },
            {
              value: "rtl" as const,
              label: t("reader.direction_rtl", "Right to left"),
            },
          ] as const
        ).map((opt) => (
          <button
            key={opt.value}
            type="button"
            onClick={() => setReadingDirection(opt.value)}
            className={`${SEGMENT_BTN_CLASS} ${
              readingDirection === opt.value ? "reader-segment-btn-active" : ""
            }`}
          >
            {opt.label}
          </button>
        ))}
      </div>
    </div>

    {showPageFit && (
      <div className="mt-4 border-t border-current/10 pt-4">
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-medium opacity-80">
            {t("reader.fit", "Page Fit")}
          </span>
        </div>
        <div className="grid grid-cols-3 gap-1">
          {(
            [
              { value: "width" as const, label: t("reader.fit_width", "Width") },
              {
                value: "height" as const,
                label: t("reader.fit_height", "Height"),
              },
              {
                value: "original" as const,
                label: t("reader.fit_original", "Original"),
              },
            ] as const
          ).map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => setPageFit(opt.value)}
              className={`${SEGMENT_BTN_CLASS} ${
                pageFit === opt.value ? "reader-segment-btn-active" : ""
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>
    )}

    <div className="mt-4 border-t border-current/10 pt-4">
      <div className="mb-2 flex items-center justify-between">
        <span className="text-sm font-medium opacity-80">
          {t("reader.page_animation", "Page Animation")}
        </span>
      </div>
      <div className="grid grid-cols-2 gap-1">
        {(
          [
            {
              value: "eink" as const,
              label: t("reader.animation_eink", "E-Ink Flash"),
            },
            {
              value: "none" as const,
              label: t("reader.animation_none", "Instant / None"),
            },
            { value: "fade" as const, label: t("reader.animation_fade", "Fade") },
            {
              value: "slide" as const,
              label: t("reader.animation_slide", "Slide"),
            },
          ] as const
        ).map((opt) => (
          <button
            key={opt.value}
            type="button"
            onClick={() => setPageAnimation(opt.value)}
            className={`${SEGMENT_BTN_CLASS} ${
              pageAnimation === opt.value ? "reader-segment-btn-active" : ""
            }`}
          >
            {opt.label}
          </button>
        ))}
      </div>
    </div>
  </>
);

/**
 * Reader settings popover adapting visible controls to the active document viewer capabilities.
 */
export const ReaderSettingsPanel: React.FC<ReaderSettingsPanelProps> = ({
  t,
  theme,
  fontFamily,
  fontSize,
  lineHeight,
  maxWidth,
  textAlign = "original",
  effectiveReadingMode,
  canUseDoubleMode,
  isVisualContent,
  isCustomStage = false,
  readingDirection,
  pageFit,
  pageAnimation,
  setTheme,
  setFontFamily,
  setFontSize,
  setLineHeight,
  setMaxWidth,
  setTextAlign,
  setReadingMode,
  setReadingDirection,
  setPageFit,
  setPageAnimation,
  resetSettings,
}) => {
  const {
    customBg,
    customText,
    customAccent,
    comicInvertColors,
    setComicInvertColors,
  } = useReaderStore();

  const { data: customFonts = [] } = useCustomFontsQuery();

  const maxContentWidth =
    typeof window !== "undefined"
      ? Math.max(
          600,
          Math.min(
            1800,
            Math.floor(
              (window.innerWidth - (window.innerWidth < 640 ? 32 : 80)) / 50,
            ) * 50,
          ),
        )
      : 1600;

  useEffect(() => {
    if (isCustomStage || isVisualContent) return;
    customFonts.forEach((f) => {
      if (f.source_type === "url" && f.font_url) {
        const linkId = `custom-font-link-${f.id}`;
        if (!document.getElementById(linkId)) {
          const link = document.createElement("link");
          link.id = linkId;
          link.rel = "stylesheet";
          link.href = f.font_url;
          document.head.appendChild(link);
        }
      } else if (f.file_url) {
        const styleId = `custom-font-face-${f.id}`;
        if (!document.getElementById(styleId)) {
          const style = document.createElement("style");
          style.id = styleId;
          style.textContent = `@font-face { font-family: '${f.font_family}'; src: url('${f.file_url}'); }`;
          document.head.appendChild(style);
        }
      }
    });
  }, [customFonts, isCustomStage, isVisualContent]);

  useEffect(() => {
    if (theme === "custom") {
      document.documentElement.style.setProperty(
        "--custom-reader-bg",
        customBg,
      );
      document.documentElement.style.setProperty(
        "--custom-reader-text",
        customText,
      );
      document.documentElement.style.setProperty(
        "--custom-reader-accent",
        customAccent,
      );
    }
  }, [theme, customBg, customText, customAccent]);

  const resetSection = (
    <div className="mt-5 border-t border-current/10 pt-4">
      <button
        type="button"
        onClick={resetSettings}
        className="reader-outline-btn btn btn-sm w-full animate-none gap-2 rounded-xl"
      >
        <RotateCcw className="h-4 w-4" />
        {t("reader.reset_settings", "Reset settings")}
      </button>
    </div>
  );

  // Dedicated viewers (PDF, PPTX/Deck, XLSX/Grid) manage typography, alignment,
  // zoom, and layout in their own toolbars; only theme & reset apply globally.
  if (isCustomStage) {
    return (
      <div className={PANEL_CONTAINER_CLASS}>
        <h3 className="mb-4 text-xs font-bold uppercase tracking-wider opacity-50">
          {t("reader.settings", "Reader Settings")}
        </h3>
        <ReaderThemeSection
          t={t}
          theme={theme}
          isVisualContent={false}
          setTheme={setTheme}
        />
        {resetSection}
      </div>
    );
  }

  const isPagedMode =
    effectiveReadingMode === "single" || effectiveReadingMode === "double";

  // Visual / Comic Reader Settings (Comic / Manga / CBZ)
  if (isVisualContent) {
    return (
      <div className={PANEL_CONTAINER_CLASS}>
        <h3 className="mb-4 text-xs font-bold uppercase tracking-wider opacity-50">
          {t("reader.comic_settings", "Comic / Manga Settings")}
        </h3>

        <ReaderThemeSection
          t={t}
          theme={theme}
          isVisualContent={true}
          setTheme={setTheme}
        />

        <ContentWidthControl
          t={t}
          maxWidth={maxWidth}
          maxContentWidth={maxContentWidth}
          setMaxWidth={setMaxWidth}
        />

        {/* Reading Mode for Comics */}
        <div className="mt-4 border-t border-current/10 pt-4">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-sm font-medium opacity-80">
              {t("reader.mode", "Reading Mode")}
            </span>
          </div>
          <div className="grid grid-cols-3 gap-1">
            <button
              type="button"
              onClick={() => setReadingMode("webtoon")}
              className={`${SEGMENT_BTN_CLASS} ${
                effectiveReadingMode === "webtoon" ||
                effectiveReadingMode === "scroll"
                  ? "reader-segment-btn-active"
                  : ""
              }`}
            >
              {t("reader.mode_webtoon", "Webtoon")}
            </button>
            <button
              type="button"
              onClick={() => setReadingMode("single")}
              className={`${SEGMENT_BTN_CLASS} ${
                effectiveReadingMode === "single"
                  ? "reader-segment-btn-active"
                  : ""
              }`}
            >
              {t("reader.mode_single", "1 Page")}
            </button>
            <button
              type="button"
              disabled={!canUseDoubleMode}
              onClick={() => setReadingMode("double")}
              title={
                !canUseDoubleMode
                  ? t("reader.double_page_unavailable")
                  : undefined
              }
              className={`${SEGMENT_BTN_CLASS} ${
                effectiveReadingMode === "double"
                  ? "reader-segment-btn-active"
                  : ""
              } ${!canUseDoubleMode ? "opacity-40" : ""}`}
            >
              {t("reader.mode_double", "2 Pages")}
            </button>
          </div>
        </div>

        {/* Invert Color (Night Manga reading) */}
        <div className="mt-4 border-t border-current/10 pt-4">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-sm font-medium opacity-80">
              {t("reader.night_mode", "Night Mode")}
            </span>
          </div>
          <button
            type="button"
            onClick={() => setComicInvertColors(!comicInvertColors)}
            className={`reader-segment-btn btn h-auto min-h-9 w-full flex items-center justify-between rounded-xl px-3 py-2 text-xs font-semibold ${
              comicInvertColors
                ? "btn-warning text-warning-content shadow-md"
                : ""
            }`}
          >
            <div className="flex items-center gap-2">
              <SunMoon className="h-4 w-4" />
              <span>
                {t("reader.invert_colors", "Invert Colors (Night Manga)")}
              </span>
            </div>
            <span className="badge badge-sm">
              {comicInvertColors
                ? t("common.on", "ON")
                : t("common.off", "OFF")}
            </span>
          </button>
        </div>

        {isPagedMode && (
          <PagedNavigationControls
            t={t}
            readingDirection={readingDirection}
            pageFit={pageFit}
            pageAnimation={pageAnimation}
            showPageFit={true}
            setReadingDirection={setReadingDirection}
            setPageFit={setPageFit}
            setPageAnimation={setPageAnimation}
          />
        )}

        {resetSection}
      </div>
    );
  }

  // Standard Reflowable Text / Document Reader Settings
  return (
    <div className={PANEL_CONTAINER_CLASS}>
      <h3 className="mb-4 text-xs font-bold uppercase tracking-wider opacity-50">
        {t("reader.settings", "Reader Settings")}
      </h3>

      <ReaderThemeSection
        t={t}
        theme={theme}
        isVisualContent={false}
        setTheme={setTheme}
      />

      {/* Font Family */}
      <div className="mb-4">
        <label className="mb-2 block text-sm font-medium opacity-80">
          <div className="flex items-center justify-between">
            <span>{t("reader.font_family", "Font Family")}</span>
            {customFonts.length > 0 && (
              <span className="text-[11px] opacity-50 font-normal">
                {t("reader.custom_fonts_count", "{{count}} custom fonts", {
                  count: customFonts.length,
                })}
              </span>
            )}
          </div>
        </label>
        <select
          value={fontFamily}
          onChange={(event) => setFontFamily(event.target.value)}
          className="reader-select select select-sm w-full rounded-xl"
        >
          <optgroup label={t("reader.system_fonts", "System & Standard Fonts")}>
            <option value="'Lora', serif">Lora (Serif)</option>
            <option value="'Merriweather', serif">Merriweather (Serif)</option>
            <option value="'Inter', sans-serif">Inter (Sans)</option>
            <option value="'Roboto', sans-serif">Roboto (Sans)</option>
            <option value="'OpenDyslexic', sans-serif">
              OpenDyslexic (Dyslexia-friendly)
            </option>
            <option value="'JetBrains Mono', monospace">
              JetBrains Mono (Monospace)
            </option>
          </optgroup>
          {customFonts.length > 0 && (
            <optgroup label={t("reader.custom_fonts", "Custom Fonts")}>
              {customFonts.map((f) => (
                <option key={f.id} value={`'${f.font_family}', sans-serif`}>
                  {f.name} ({f.font_family})
                </option>
              ))}
            </optgroup>
          )}
        </select>
      </div>

      {/* Font Size */}
      <div className="mb-4">
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-medium opacity-80">
            {t("reader.font_size", "Font Size")}
          </span>
          <span className="font-mono text-xs opacity-50">{fontSize}px</span>
        </div>
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={() => setFontSize((prev) => Math.max(12, prev - 1))}
            className="reader-icon-btn btn btn-circle btn-xs"
            aria-label={t("reader.decrease_font_size", "Decrease font size")}
          >
            <Minus className="h-3.5 w-3.5" />
          </button>
          <input
            type="range"
            min="12"
            max="32"
            value={fontSize}
            onChange={(event) => setFontSize(parseInt(event.target.value, 10))}
            className="range range-primary range-sm flex-1"
          />
          <button
            type="button"
            onClick={() => setFontSize((prev) => Math.min(32, prev + 1))}
            className="reader-icon-btn btn btn-circle btn-xs"
            aria-label={t("reader.increase_font_size", "Increase font size")}
          >
            <Plus className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {/* Line Height */}
      <div className="mb-4">
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-medium opacity-80">
            {t("reader.line_height", "Line Height")}
          </span>
          <span className="font-mono text-xs opacity-50">{lineHeight}</span>
        </div>
        <input
          type="range"
          min="1.2"
          max="2.5"
          step="0.1"
          value={lineHeight}
          onChange={(event) => setLineHeight(parseFloat(event.target.value))}
          className="range range-primary range-sm w-full"
        />
      </div>

      <ContentWidthControl
        t={t}
        maxWidth={maxWidth}
        maxContentWidth={maxContentWidth}
        setMaxWidth={setMaxWidth}
      />

      {/* Text Alignment */}
      <div className="mb-4">
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-medium opacity-80">
            {t("reader.text_align", "Text Alignment")}
          </span>
        </div>
        <div className="grid grid-cols-4 gap-1">
          {(
            [
              {
                value: "original" as const,
                icon: <BookText className="w-3.5 h-3.5" />,
                label: t("reader.align_original_short", "Original"),
                title: t("reader.align_original", "Publisher Default"),
              },
              {
                value: "left" as const,
                icon: <AlignLeft className="w-3.5 h-3.5" />,
                label: t("reader.align_left_short", "Left"),
                title: t("reader.align_left", "Align Left"),
              },
              {
                value: "center" as const,
                icon: <AlignCenter className="w-3.5 h-3.5" />,
                label: t("reader.align_center_short", "Center"),
                title: t("reader.align_center", "Align Center"),
              },
              {
                value: "right" as const,
                icon: <AlignRight className="w-3.5 h-3.5" />,
                label: t("reader.align_right_short", "Right"),
                title: t("reader.align_right", "Align Right"),
              },
            ] as const
          ).map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => setTextAlign?.(opt.value)}
              className={`${SEGMENT_BTN_CLASS} gap-1 cursor-pointer ${
                textAlign === opt.value ? "reader-segment-btn-active" : ""
              }`}
              title={opt.title}
            >
              {opt.icon}
              <span className="hidden sm:inline">{opt.label}</span>
            </button>
          ))}
        </div>
      </div>

      {/* Reading Mode for Novels */}
      <div className="mt-4 border-t border-current/10 pt-4">
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-medium opacity-80">
            {t("reader.mode", "Reading Mode")}
          </span>
        </div>
        <div className="grid grid-cols-3 gap-1">
          <button
            type="button"
            onClick={() => setReadingMode("scroll")}
            className={`${SEGMENT_BTN_CLASS} ${
              effectiveReadingMode === "scroll"
                ? "reader-segment-btn-active"
                : ""
            }`}
          >
            {t("reader.mode_scroll", "Scroll")}
          </button>
          <button
            type="button"
            onClick={() => setReadingMode("single")}
            className={`${SEGMENT_BTN_CLASS} ${
              effectiveReadingMode === "single"
                ? "reader-segment-btn-active"
                : ""
            }`}
          >
            {t("reader.mode_single", "Single Page")}
          </button>
          <button
            type="button"
            disabled={!canUseDoubleMode}
            onClick={() => setReadingMode("double")}
            title={
              !canUseDoubleMode
                ? t("reader.double_page_unavailable")
                : undefined
            }
            className={`${SEGMENT_BTN_CLASS} ${
              effectiveReadingMode === "double"
                ? "reader-segment-btn-active"
                : ""
            } ${!canUseDoubleMode ? "opacity-40" : ""}`}
          >
            {t("reader.mode_double", "Double Page")}
          </button>
        </div>
      </div>

      {isPagedMode && (
        <PagedNavigationControls
          t={t}
          readingDirection={readingDirection}
          pageFit={pageFit}
          pageAnimation={pageAnimation}
          showPageFit={false}
          setReadingDirection={setReadingDirection}
          setPageFit={setPageFit}
          setPageAnimation={setPageAnimation}
        />
      )}

      {resetSection}
    </div>
  );
};
