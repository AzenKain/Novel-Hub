import { queryClient } from "@/config/queryClient";
import { settingsService } from "@/services/settingsService";
import { useSettingsStore } from "@/stores/settingsStore";
import type { PublicSettings } from "@/types";
import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";

const PUBLIC_SETTINGS_KEY = ["publicSettings"] as const;

export function applySiteSettingsToDOM(settings: PublicSettings | null): void {
  if (typeof document === "undefined" || !settings?.site) return;
  const site = settings.site;

  if (site.title && (!document.title || document.title === "NovelHub")) {
    document.title = site.title;
  }

  if (site.description) {
    const metaDesc = document.querySelector("meta[name='description']");
    if (metaDesc) {
      metaDesc.setAttribute("content", site.description);
    }
  }

  if (site.favicon) {
    let link = document.querySelector("link[rel~='icon']") as HTMLLinkElement | null;
    if (!link) {
      link = document.createElement("link");
      link.rel = "icon";
      document.head.appendChild(link);
    }
    link.href = site.favicon;
  }
}

/**
 * Shared cached public settings hook backed by React Query so consumers don't
 * trigger duplicate fetches or redundant DOM mutations on auth transitions.
 */
export function usePublicSettings(): PublicSettings | null {
  const storeSettings = useSettingsStore((s) => s.publicSettings);

  const { data } = useQuery({
    queryKey: PUBLIC_SETTINGS_KEY,
    queryFn: async () => {
      const res = await settingsService.getPublic();
      const next = res.data || null;
      useSettingsStore.getState().setPublicSettings(next);
      return next;
    },
    staleTime: 5 * 60 * 1000,
    gcTime: 10 * 60 * 1000,
    retry: 1,
  });

  return data ?? storeSettings;
}

/**
 * Syncs public site metadata (title, description, favicon) to `document` once at root.
 */
export function useSyncPublicSettingsDOM(): void {
  const settings = usePublicSettings();

  useEffect(() => {
    applySiteSettingsToDOM(settings);
  }, [settings]);
}

export async function invalidatePublicSettings(): Promise<void> {
  try {
    const res = await settingsService.getPublic();
    const next = res.data || null;
    useSettingsStore.getState().setPublicSettings(next);
    queryClient.setQueryData(PUBLIC_SETTINGS_KEY, next);
    applySiteSettingsToDOM(next);
  } catch {
    useSettingsStore.getState().setPublicSettings(null);
    await queryClient.invalidateQueries({ queryKey: PUBLIC_SETTINGS_KEY });
  }
}
