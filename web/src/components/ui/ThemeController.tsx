import { Theme, useSettingsStore } from "@/stores";
import {
  Coffee,
  Heart,
  Monitor,
  Moon,
  Sun,
  Sparkles,
  Flame,
  Zap,
  Compass,
  TreePine,
  Radio,
  Eye,
  Palette,
} from "lucide-react";
import React, { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";

export const ThemeController = React.memo(
  ({
    className = "dropdown-start sm:dropdown-end",
    buttonClassName,
  }: {
    className?: string;
    buttonClassName?: string;
  }) => {
    const { t } = useTranslation();
    const { theme, setTheme } = useSettingsStore(
      useShallow((state) => ({ theme: state.theme, setTheme: state.setTheme })),
    );

    const themes: { value: Theme; label: string; icon: React.ReactNode }[] =
      useMemo(
        () => [
          {
            value: "system",
            label: t("common.system", "System"),
            icon: <Monitor className="w-4 h-4 text-primary" aria-hidden="true" />,
          },
          {
            value: "winter",
            label: t("common.winter", "Winter"),
            icon: <Sun className="w-4 h-4 text-blue-400" aria-hidden="true" />,
          },
          {
            value: "night",
            label: t("common.night", "Night"),
            icon: <Moon className="w-4 h-4 text-indigo-400" aria-hidden="true" />,
          },
          {
            value: "nord",
            label: "Nord",
            icon: <Compass className="w-4 h-4 text-cyan-400" aria-hidden="true" />,
          },
          {
            value: "dracula",
            label: "Dracula",
            icon: <Sparkles className="w-4 h-4 text-purple-400" aria-hidden="true" />,
          },
          {
            value: "sunset",
            label: "Sunset",
            icon: <Flame className="w-4 h-4 text-orange-400" aria-hidden="true" />,
          },
          {
            value: "cyberpunk",
            label: "Cyberpunk",
            icon: <Zap className="w-4 h-4 text-yellow-400" aria-hidden="true" />,
          },
          {
            value: "catppuccin",
            label: "Catppuccin",
            icon: <Palette className="w-4 h-4 text-pink-400" aria-hidden="true" />,
          },
          {
            value: "emerald",
            label: "Emerald",
            icon: <TreePine className="w-4 h-4 text-emerald-400" aria-hidden="true" />,
          },
          {
            value: "synthwave",
            label: "Synthwave",
            icon: <Radio className="w-4 h-4 text-fuchsia-400" aria-hidden="true" />,
          },
          {
            value: "cupcake",
            label: t("common.cupcake", "Cupcake"),
            icon: <Heart className="w-4 h-4 text-rose-400" aria-hidden="true" />,
          },
          {
            value: "coffee",
            label: t("common.coffee", "Coffee"),
            icon: <Coffee className="w-4 h-4 text-amber-600" aria-hidden="true" />,
          },
          {
            value: "dim",
            label: "Dim",
            icon: <Eye className="w-4 h-4 text-slate-400" aria-hidden="true" />,
          },
        ],
        [t],
      );

    const activeIcon = themes.find((item) => item.value === theme)?.icon || (
      <Palette className="w-4 h-4" aria-hidden="true" />
    );

    return (
      <div className={`dropdown ${className}`}>
        <button
          type="button"
          tabIndex={0}
          aria-haspopup="menu"
          className={
            buttonClassName ||
            "btn btn-ghost btn-circle btn-sm sm:btn-md text-base-content/75 hover:text-primary"
          }
          title={t("common.theme", "Theme")}
          aria-label={t("common.theme", "Theme")}
        >
          {activeIcon}
        </button>
        <ul
          tabIndex={0}
          className="dropdown-content z-50 menu p-2 shadow-xl bg-base-100 rounded-box w-48 max-h-80 overflow-y-auto border border-base-200 flex-nowrap"
        >
          {themes.map((tItem) => (
            <li key={tItem.value}>
              <button
                type="button"
                onClick={() => {
                  setTheme(tItem.value);
                  (document.activeElement as HTMLElement)?.blur();
                }}
                className={`flex items-center gap-2 text-sm ${theme === tItem.value ? "active font-semibold" : ""}`}
              >
                {tItem.icon}
                <span>{tItem.label}</span>
              </button>
            </li>
          ))}
        </ul>
      </div>
    );
  },
);
