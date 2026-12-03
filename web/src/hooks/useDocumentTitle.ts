import { useEffect } from "react";
import { useSettingsStore } from "@/stores/settingsStore";

/**
 * Sets `document.title` for the active route and restores the configured site title
 * when leaving the page, avoiding stale book/admin titles across SPA navigation.
 */
export function useDocumentTitle(
  pageTitle?: string | null,
  enabled = true,
): void {
  const siteTitle = useSettingsStore((s) => s.publicSettings?.site?.title);
  const resolvedSite = siteTitle?.trim() || "NovelHub";

  useEffect(() => {
    if (!enabled) return;
    const trimmed = pageTitle?.trim();
    document.title = trimmed ? `${trimmed} | ${resolvedSite}` : resolvedSite;
    return () => {
      document.title = resolvedSite;
    };
  }, [pageTitle, resolvedSite, enabled]);
}
