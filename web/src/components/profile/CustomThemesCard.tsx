import React, { useState } from "react";
import { useTranslation } from "react-i18next";
import { Palette, Sparkles, Trash2, Eye, Plus } from "lucide-react";
import { toast } from "react-toastify";
import { useCustomization } from "@/hooks/useCustomization";
import { hasPermission } from "@/utils/permission";
import { useAuthStore } from "@/stores";
import { ConfirmModal } from "@/components/common";

export const CustomThemesCard: React.FC = () => {
  const { t } = useTranslation();
  const { user } = useAuthStore();
  const {
    customThemes,
    isThemesLoading,
    createCustomTheme,
    deleteCustomTheme,
  } = useCustomization();

  const [themeToDelete, setThemeToDelete] = useState<{
    id: string;
    name: string;
  } | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const [name, setName] = useState("");
  const [bgColor, setBgColor] = useState("#1e1e2e");
  const [textColor, setTextColor] = useState("#cdd6f4");
  const [accentColor, setAccentColor] = useState("#89b4fa");
  const [customCss, setCustomCss] = useState("");

  const canManage =
    hasPermission(user, "user.theme.manage") ||
    hasPermission(user, "admin.theme.manage");

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      toast.error(t("theme.name_required", "Theme name is required"));
      return;
    }

    try {
      await createCustomTheme({
        name: name.trim(),
        bg_color: bgColor,
        text_color: textColor,
        accent_color: accentColor,
        custom_css: customCss.trim(),
      });

      toast.success(
        t("theme.create_success", "Custom theme created successfully"),
      );
      setName("");
      setCustomCss("");
      setIsCreating(false);
    } catch (err: any) {
      toast.error(
        err?.response?.data?.message ||
          t("theme.create_failed", "Failed to create theme"),
      );
    }
  };

  const confirmDelete = async () => {
    if (!themeToDelete) return;
    try {
      setIsDeleting(true);
      await deleteCustomTheme(themeToDelete.id);
      toast.success(t("theme.delete_success", "Custom theme deleted"));
      setThemeToDelete(null);
    } catch (err: any) {
      toast.error(
        err?.response?.data?.message ||
          t("theme.delete_failed", "Failed to delete theme"),
      );
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <div className="card bg-base-100 shadow-sm border border-base-300">
      <div className="card-body p-5 sm:p-6">
        <div className="flex items-start justify-between border-b border-base-200 pb-3 sm:pb-4 gap-3">
          <div className="flex items-start gap-3 min-w-0 flex-1">
            <div className="p-2 sm:p-2.5 rounded-xl bg-accent/10 text-accent shrink-0 mt-0.5">
              <Palette className="w-5 h-5" />
            </div>
            <div className="min-w-0 flex-1">
              <h2 className="text-base sm:text-lg font-bold text-base-content leading-snug">
                <span>{t("theme.personal_themes", "Reader Themes & Custom CSS")}</span>{" "}
                <span className="badge badge-accent badge-outline badge-xs font-normal align-middle ml-1.5 shrink-0">
                  {customThemes.length} {t("theme.themes", "Themes")}
                </span>
              </h2>
              <p className="text-xs text-base-content/60 mt-1 leading-relaxed">
                {t(
                  "theme.personal_desc",
                  "Design bespoke color palettes and fine-tuned CSS rules for your reading experience.",
                )}
              </p>
            </div>
          </div>
          {canManage && !isCreating && (
            <button
              type="button"
              onClick={() => setIsCreating(true)}
              className="btn btn-primary btn-sm rounded-lg gap-1.5 shrink-0"
              title={t("theme.new_theme", "New Theme")}
            >
              <Plus className="w-4 h-4" />
              <span className="hidden sm:inline">
                {t("theme.new_theme", "New Theme")}
              </span>
            </button>
          )}
        </div>

        {isCreating && (
          <form
            onSubmit={handleCreate}
            className="mt-4 pt-4 border-t border-base-200 space-y-4"
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-bold uppercase tracking-wider opacity-70">
                {t("theme.create_title", "Create Reader Theme")}
              </span>
              <button
                type="button"
                onClick={() => setIsCreating(false)}
                className="btn btn-ghost btn-xs"
              >
                {t("common.cancel", "Cancel")}
              </button>
            </div>

            <div>
              <label htmlFor="custom-theme-name" className="label label-text text-xs p-1">
                {t("theme.name", "Theme Name")}
              </label>
              <input
                id="custom-theme-name"
                type="text"
                placeholder="e.g. Midnight Cyberpunk, Forest Emerald"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="input input-bordered input-sm w-full"
                required
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <label htmlFor="custom-theme-bg" className="label label-text text-xs p-1">
                  {t("theme.bg_color", "Background Color")}
                </label>
                <div className="flex items-center gap-2">
                  <input
                    id="custom-theme-bg"
                    type="color"
                    value={bgColor}
                    onChange={(e) => setBgColor(e.target.value)}
                    className="w-8 h-8 rounded border border-base-content/20 cursor-pointer p-0"
                  />
                  <input
                    type="text"
                    aria-label={t("theme.bg_color", "Background Color")}
                    value={bgColor}
                    onChange={(e) => setBgColor(e.target.value)}
                    className="input input-bordered input-sm font-mono flex-1 uppercase"
                  />
                </div>
              </div>

              <div>
                <label htmlFor="custom-theme-text" className="label label-text text-xs p-1">
                  {t("theme.text_color", "Text Color")}
                </label>
                <div className="flex items-center gap-2">
                  <input
                    id="custom-theme-text"
                    type="color"
                    value={textColor}
                    onChange={(e) => setTextColor(e.target.value)}
                    className="w-8 h-8 rounded border border-base-content/20 cursor-pointer p-0"
                  />
                  <input
                    type="text"
                    aria-label={t("theme.text_color", "Text Color")}
                    value={textColor}
                    onChange={(e) => setTextColor(e.target.value)}
                    className="input input-bordered input-sm font-mono flex-1 uppercase"
                  />
                </div>
              </div>

              <div>
                <label htmlFor="custom-theme-accent" className="label label-text text-xs p-1">
                  {t("theme.accent_color", "Accent / Highlight Color")}
                </label>
                <div className="flex items-center gap-2">
                  <input
                    id="custom-theme-accent"
                    type="color"
                    value={accentColor}
                    onChange={(e) => setAccentColor(e.target.value)}
                    className="w-8 h-8 rounded border border-base-content/20 cursor-pointer p-0"
                  />
                  <input
                    type="text"
                    aria-label={t("theme.accent_color", "Accent / Highlight Color")}
                    value={accentColor}
                    onChange={(e) => setAccentColor(e.target.value)}
                    className="input input-bordered input-sm font-mono flex-1 uppercase"
                  />
                </div>
              </div>
            </div>

            <div
              className="p-4 rounded-xl border transition-all"
              style={{
                backgroundColor: bgColor,
                color: textColor,
                borderColor: accentColor,
              }}
            >
              <div className="flex items-center justify-between text-xs mb-2 opacity-80">
                <span className="font-bold flex items-center gap-1.5">
                  <Eye className="w-3.5 h-3.5" aria-hidden="true" />
                  {t("theme.preview", "Live Preview")}:{" "}
                  {name || t("theme.untitled_theme")}
                </span>
                <span
                  className="px-2 py-0.5 rounded text-[10px] font-bold"
                  style={{ backgroundColor: accentColor, color: bgColor }}
                >
                  {t("theme.preview_accent_badge")}
                </span>
              </div>
              <h3 className="text-base font-bold mb-1">
                {t("theme.preview_title")}
              </h3>
              <p className="text-xs opacity-90 leading-relaxed">
                {t("theme.preview_text")}
              </p>
            </div>

            <div>
              <label htmlFor="custom-theme-css" className="label label-text text-xs p-1">
                {t("theme.custom_css", "Extra Custom CSS (Optional)")}
              </label>
              <textarea
                id="custom-theme-css"
                placeholder=".reader-content p { text-indent: 1.5em; }"
                value={customCss}
                onChange={(e) => setCustomCss(e.target.value)}
                rows={2}
                className="textarea textarea-bordered textarea-sm w-full font-mono text-xs"
              />
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setIsCreating(false)}
                className="btn btn-ghost btn-sm"
              >
                {t("common.cancel", "Cancel")}
              </button>
              <button
                type="submit"
                className="btn btn-primary btn-sm rounded-xl gap-1.5"
              >
                <Sparkles className="w-4 h-4" />
                {t("theme.save_theme", "Save Theme")}
              </button>
            </div>
          </form>
        )}

        <div className="mt-4 space-y-2">
          <span className="text-xs font-bold uppercase tracking-wider opacity-70 block mb-2">
            {t("theme.saved_themes_list", "Saved Custom Themes")}
          </span>

          {isThemesLoading ? (
            <div className="flex justify-center p-6">
              <span className="loading loading-spinner text-primary" />
            </div>
          ) : customThemes.length === 0 ? (
            <div className="text-center p-6 text-xs opacity-50 bg-base-200/40 rounded-xl">
              {t("theme.empty", "No custom themes created yet.")}
            </div>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {customThemes.map((th) => {
                const isOwner = user && th.user_id === user.id;

                return (
                  <div
                    key={th.id}
                    className="p-4 rounded-xl border shadow-2xs transition-all relative group"
                    style={{
                      backgroundColor: th.bg_color,
                      color: th.text_color,
                      borderColor: `${th.accent_color}40`,
                    }}
                  >
                    <div className="flex items-center justify-between mb-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-bold text-sm">{th.name}</span>
                        {th.is_system && (
                          <span className="badge badge-info badge-xs text-[9px]">
                            {t("common.system", "System")}
                          </span>
                        )}
                      </div>

                      {(isOwner ||
                        hasPermission(user, "admin.theme.manage")) && (
                        <button
                          type="button"
                          onClick={() =>
                            setThemeToDelete({ id: th.id, name: th.name })
                          }
                          className="btn btn-ghost btn-circle btn-xs text-error opacity-60 hover:opacity-100"
                          title={t("common.delete", "Delete")}
                          aria-label={`${t("common.delete", "Delete")}: ${th.name}`}
                        >
                          <Trash2 className="w-3.5 h-3.5" aria-hidden="true" />
                        </button>
                      )}
                    </div>

                    <div className="flex items-center gap-2 text-[11px] opacity-75 font-mono mb-2">
                      <span className="flex items-center gap-1">
                        <span
                          className="w-2.5 h-2.5 rounded-full inline-block border"
                          style={{ backgroundColor: th.bg_color }}
                        />
                        {th.bg_color}
                      </span>
                      <span className="flex items-center gap-1">
                        <span
                          className="w-2.5 h-2.5 rounded-full inline-block border"
                          style={{ backgroundColor: th.text_color }}
                        />
                        {th.text_color}
                      </span>
                      <span className="flex items-center gap-1">
                        <span
                          className="w-2.5 h-2.5 rounded-full inline-block border"
                          style={{ backgroundColor: th.accent_color }}
                        />
                        {th.accent_color}
                      </span>
                    </div>

                    <p className="text-xs opacity-85 line-clamp-2 leading-relaxed">
                      {t("theme.preview_sample")}
                    </p>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {themeToDelete && (
        <ConfirmModal
          open={Boolean(themeToDelete)}
          title={t("theme.delete_title", "Delete Custom Theme?")}
          message={
            <div className="space-y-2">
              <p>
                {t(
                  "theme.delete_confirm",
                  "Are you sure you want to delete this custom theme?",
                )}
              </p>
              <div className="p-3 rounded-xl bg-base-200/60 font-semibold text-base-content">
                {themeToDelete.name}
              </div>
            </div>
          }
          variant="danger"
          loading={isDeleting}
          confirmText={t("common.delete", "Delete")}
          cancelText={t("common.cancel", "Cancel")}
          onConfirm={confirmDelete}
          onClose={() => setThemeToDelete(null)}
        />
      )}
    </div>
  );
};
