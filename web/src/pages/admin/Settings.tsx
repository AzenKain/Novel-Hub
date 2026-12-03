import { LibraryMultiSelect } from "@/components/admin/settings/LibraryMultiSelect";
import { GUEST_MODES, SIDEBAR_LABELS } from "@/constants";
import {
  useAdminSettingsQuery,
  useLibrariesQuery,
  useUpdateAdminSettingsMutation,
} from "@/hooks";
import { useDocumentTitle } from "@/hooks/useDocumentTitle";
import { invalidatePublicSettings } from "@/hooks/useSettings";
import { adminService } from "@/services";
import { useSettingsAdminStore } from "@/stores";
import {
  Eye,
  Globe,
  Home,
  Layout,
  Loader2,
  Mail,
  Palette,
  RefreshCw,
  RotateCcw,
  Save,
  Settings as SettingsIcon,
  Shield,
  Sparkles,
  Upload,
  UserPlus,
  Webhook,
} from "lucide-react";
import { lazy, Suspense, SyntheticEvent, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router-dom";
import { toast } from "react-toastify";
import { useShallow } from "zustand/react/shallow";
import { useQueryClient } from "@tanstack/react-query";

const RuntimeLimitsCard = lazy(() =>
  import("@/components/admin/settings/RuntimeLimitsCard").then((m) => ({
    default: m.RuntimeLimitsCard,
  })),
);
const ImageCropperModal = lazy(() =>
  import("@/components/common/ImageCropperModal").then((m) => ({
    default: m.ImageCropperModal,
  })),
);
const SmtpSettingsTab = lazy(() =>
  import("@/components/admin/settings/SmtpSettingsTab").then((m) => ({
    default: m.SmtpSettingsTab,
  })),
);
const WebhooksTab = lazy(() =>
  import("@/components/admin/settings/WebhooksTab").then((m) => ({
    default: m.WebhooksTab,
  })),
);
const CustomizationTab = lazy(() =>
  import("@/components/admin/settings/CustomizationTab").then((m) => ({
    default: m.CustomizationTab,
  })),
);

type SettingsTabId = "general" | "access" | "email" | "webhooks" | "customization";
const VALID_SETTINGS_TABS = new Set<SettingsTabId>([
  "general",
  "access",
  "email",
  "webhooks",
  "customization",
]);

export function Settings() {
  const { t } = useTranslation();
  useDocumentTitle(t("settings.title", "Settings"));
  const [searchParams, setSearchParams] = useSearchParams();
  const rawTab = searchParams.get("tab") as SettingsTabId | null;
  const activeTab: SettingsTabId =
    rawTab && VALID_SETTINGS_TABS.has(rawTab) ? rawTab : "general";
  const queryClient = useQueryClient();
  const {
    data: adminSettings,
    isLoading: settingsLoading,
    isFetching: settingsFetching,
    refetch: refetchSettings,
  } = useAdminSettingsQuery();
  const {
    data: librariesList = [],
    isLoading: librariesLoading,
    isFetching: librariesFetching,
    refetch: refetchLibraries,
  } = useLibrariesQuery();
  const updateSettingsMutation = useUpdateAdminSettingsMutation();

  const {
    site,
    setSite,
    serverUrl,
    setServerUrl,
    sidebarItems,
    setSidebarItems,
    homeSections,
    setHomeSections,
    registration,
    setRegistration,
    loginRequired,
    setLoginRequired,
    requireEmailVerify,
    setRequireEmailVerify,
    passwordResetEnabled,
    setPasswordResetEnabled,
    guestMode,
    setGuestMode,
    guestLibraryIds,
    setGuestLibraryIds,
    inBookSearch,
    setInBookSearch,
    customFontUpload,
    setCustomFontUpload,
    anilistTracking,
    setAnilistTracking,
    hardcoverEnabled,
    setHardcoverEnabled,
    hardcoverClientId,
    setHardcoverClientId,
    hardcoverClientSecret,
    setHardcoverClientSecret,
    autoEnrich,
    setAutoEnrich,
    webpCover,
    setWebpCover,
    savingSection,
    setSavingSection,
    uploadingLogo,
    setUploadingLogo,
    uploadingFavicon,
    setUploadingFavicon,
    selectedCropImage,
    setSelectedCropImage,
    cropTarget,
    setCropTarget,
    initFromSettings,
    proxyAuth,
    setProxyAuth,
  } = useSettingsAdminStore(
    useShallow((state) => ({
      site: state.site,
      setSite: state.setSite,
      serverUrl: state.serverUrl,
      setServerUrl: state.setServerUrl,
      sidebarItems: state.sidebarItems,
      setSidebarItems: state.setSidebarItems,
      homeSections: state.homeSections,
      setHomeSections: state.setHomeSections,
      registration: state.registration,
      setRegistration: state.setRegistration,
      loginRequired: state.loginRequired,
      setLoginRequired: state.setLoginRequired,
      requireEmailVerify: state.requireEmailVerify,
      setRequireEmailVerify: state.setRequireEmailVerify,
      passwordResetEnabled: state.passwordResetEnabled,
      setPasswordResetEnabled: state.setPasswordResetEnabled,
      guestMode: state.guestMode,
      setGuestMode: state.setGuestMode,
      guestLibraryIds: state.guestLibraryIds,
      setGuestLibraryIds: state.setGuestLibraryIds,
      inBookSearch: state.inBookSearch,
      setInBookSearch: state.setInBookSearch,
      customFontUpload: state.customFontUpload,
      setCustomFontUpload: state.setCustomFontUpload,
      anilistTracking: state.anilistTracking,
      setAnilistTracking: state.setAnilistTracking,
      hardcoverEnabled: state.hardcoverEnabled,
      setHardcoverEnabled: state.setHardcoverEnabled,
      hardcoverClientId: state.hardcoverClientId,
      setHardcoverClientId: state.setHardcoverClientId,
      hardcoverClientSecret: state.hardcoverClientSecret,
      setHardcoverClientSecret: state.setHardcoverClientSecret,
      autoEnrich: state.autoEnrich,
      setAutoEnrich: state.setAutoEnrich,
      webpCover: state.webpCover,
      setWebpCover: state.setWebpCover,
      savingSection: state.savingSection,
      setSavingSection: state.setSavingSection,
      uploadingLogo: state.uploadingLogo,
      setUploadingLogo: state.setUploadingLogo,
      uploadingFavicon: state.uploadingFavicon,
      setUploadingFavicon: state.setUploadingFavicon,
      selectedCropImage: state.selectedCropImage,
      setSelectedCropImage: state.setSelectedCropImage,
      cropTarget: state.cropTarget,
      setCropTarget: state.setCropTarget,
      initFromSettings: state.initFromSettings,
      proxyAuth: state.proxyAuth,
      setProxyAuth: state.setProxyAuth,
    })),
  );

  const loading = settingsLoading || librariesLoading;
  const libraries = librariesList;

  useEffect(() => {
    if (adminSettings) {
      initFromSettings(adminSettings);
    }
  }, [adminSettings, initFromSettings]);

  function saveSection(section: string, data: Record<string, unknown>) {
    setSavingSection(section);
    updateSettingsMutation.mutate(data, {
      onSuccess: async () => {
        toast.success(t("settings.saved_success", "Saved successfully"));
        await invalidatePublicSettings();
        setSavingSection(null);
      },
      onError: (err) => {
        toast.error(err instanceof Error ? err.message : String(err));
        setSavingSection(null);
      },
    });
  }

  const handleUploadLink = async (type: "logo" | "favicon") => {
    const url = site[type];
    if (!url || !url.startsWith("http")) return;

    if (type === "logo") setUploadingLogo(true);
    else setUploadingFavicon(true);

    const fd = new FormData();
    fd.append("url", url);
    fd.append("target", type);
    try {
      const res = await adminService.uploadAdminLogo(fd);
      if (res.status && res.data?.url) {
        setSite({ ...site, [type]: res.data.url });
      } else {
        toast.error(res.message || `Failed to fetch ${type}`);
      }
    } catch {
      toast.error(`Failed to fetch ${type}`);
    } finally {
      if (type === "logo") setUploadingLogo(false);
      else setUploadingFavicon(false);
    }
  };

  const handleFileUpload = async (
    e: React.ChangeEvent<HTMLInputElement>,
    type: "logo" | "favicon",
  ) => {
    const file = e.target.files?.[0];
    if (!file) return;

    const reader = new FileReader();
    reader.onload = (event) => {
      if (event.target?.result) {
        setSelectedCropImage(event.target.result as string);
        setCropTarget(type);
      }
    };
    reader.readAsDataURL(file);
    e.target.value = "";
  };

  const handleCropApply = async (base64: string) => {
    const target = cropTarget;
    setSelectedCropImage(null);
    setCropTarget(null);
    if (!target) return;

    if (target === "logo") setUploadingLogo(true);
    else setUploadingFavicon(true);

    try {
      const resBlob = await fetch(base64);
      const blob = await resBlob.blob();

      const fd = new FormData();
      fd.append("file", blob, `${target}.png`);
      fd.append("target", target);

      const res = await adminService.uploadAdminLogo(fd);
      if (res.status && res.data?.url) {
        setSite({ ...site, [target]: res.data.url });
      } else {
        toast.error(res.message || `Failed to upload ${target}`);
      }
    } catch {
      toast.error(`Failed to upload ${target}`);
    } finally {
      if (target === "logo") setUploadingLogo(false);
      else setUploadingFavicon(false);
    }
  };

  function handleSiteSave(e: SyntheticEvent) {
    e.preventDefault();
    void saveSection("Site settings", {
      "site.title": site.title,
      "site.description": site.description,
      "site.favicon": site.favicon,
      "site.logo": site.logo,
      "site.meta_description": site.meta_description,
      "server.url": serverUrl.trim(),
    });
  }

  function handleSidebarSave() {
    void saveSection("Sidebar", { "sidebar.visible_items": sidebarItems });
  }

  function handleHomeSave() {
    void saveSection("Home sections", { "home.sections": homeSections });
  }

  function handleReaderFeaturesSave() {
    void saveSection("Reader features", {
      "reader.enable_in_book_search": inBookSearch,
      "font.enable_custom_font_upload": customFontUpload,
      "tracker.anilist_enabled": anilistTracking,
      "hardcover.enabled": hardcoverEnabled,
      "hardcover.client_id": hardcoverClientId.trim(),
      ...(hardcoverClientSecret.trim()
        ? { "hardcover.client_secret": hardcoverClientSecret.trim() }
        : {}),
    });
  }

  function handleMetadataSave() {
    void saveSection("Metadata settings", {
      "metadata.auto_enrich_enabled": autoEnrich,
      "metadata.webp_cover_enabled": webpCover,
    });
  }

  function handleRegistrationSave() {
    void saveSection("Registration & Guest", {
      "auth.registration_enabled": registration,
      "auth.login_required": loginRequired,
      "auth.require_email_verify": requireEmailVerify,
      "auth.password_reset_enabled": passwordResetEnabled,
      "guest_access.mode": guestMode,
      "guest_access.library_ids":
        guestMode === "selected_libraries" ? guestLibraryIds : [],
    });
  }

  function handleProxyAuthSave() {
    void saveSection("Proxy Auth", {
      "auth.proxy_auth_enabled": proxyAuth.enabled,
      "auth.proxy_auth_headers": proxyAuth.header_names,
      "auth.proxy_auth_trusted_proxies": proxyAuth.trusted_proxies,
      "auth.proxy_auth_auto_create": proxyAuth.auto_create,
    });
  }

  if (loading) {
    return (
      <div className="flex h-full items-center justify-center bg-base-100">
        <Loader2 className="h-8 w-8 animate-spin text-primary" />
      </div>
    );
  }

  const isSaving = (s: string) => savingSection === s;

  const settingsTabs: {
    id: SettingsTabId;
    label: string;
    icon: typeof SettingsIcon;
  }[] = [
    {
      id: "general",
      label: t("admin.general_config", "General"),
      icon: SettingsIcon,
    },
    {
      id: "access",
      label: t("settings.registration_guest", "Registration & Guest Access"),
      icon: Shield,
    },
    {
      id: "email",
      label: t("settings.smtp_tab", "Email / SMTP"),
      icon: Mail,
    },
    {
      id: "webhooks",
      label: t("settings.webhooks_tab", "Webhooks"),
      icon: Webhook,
    },
    {
      id: "customization",
      label: t("settings.customization_tab", "Customization"),
      icon: Palette,
    },
  ];

  const tabSuspenseFallback = (
    <div className="flex justify-center py-12">
      <Loader2 className="h-6 w-6 animate-spin text-primary" />
    </div>
  );

  return (
    <div className="flex flex-col h-full bg-base-100">
      {/* Header */}
      <header className="px-4 pt-4 sm:px-6 lg:px-8 lg:pt-6 border-b border-base-200 bg-base-100/50 backdrop-blur-xl sticky top-0 z-10">
        <div className="flex items-center justify-between gap-3 sm:gap-4 pb-3">
          <div className="min-w-0 flex-1">
            <h1 className="text-xl sm:text-2xl font-bold tracking-tight">
              {t("settings.title", "Settings")}
            </h1>
            <p className="text-xs sm:text-sm text-base-content/60 mt-0.5 sm:mt-1 line-clamp-1 sm:line-clamp-none">
              {t(
                "settings.subtitle",
                "Website customization, policies, and access control",
              )}
            </p>
          </div>
          <button
            type="button"
            onClick={async () => {
              await queryClient.invalidateQueries({
                queryKey: ["admin", "settings"],
              });
              await queryClient.invalidateQueries({ queryKey: ["libraries"] });
              await Promise.all([refetchSettings(), refetchLibraries()]);
              toast.info(t("common.refreshed", "Data refreshed"));
            }}
            className="btn btn-square btn-ghost btn-sm sm:btn-md shrink-0"
            title={t("settings.refresh", "Refresh")}
            aria-label={t("settings.refresh", "Refresh")}
            disabled={settingsFetching || librariesFetching}
          >
            <RefreshCw
              className={`h-4 w-4 sm:h-5 sm:w-5 ${settingsFetching || librariesFetching ? "animate-spin" : ""}`}
            />
          </button>
        </div>

        <nav
          role="tablist"
          aria-label={t("settings.title", "Settings")}
          className="flex items-center gap-1 overflow-x-auto no-scrollbar -mb-px"
        >
          {settingsTabs.map((tab) => {
            const Icon = tab.icon;
            const selected = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                id={`settings-tab-${tab.id}`}
                aria-selected={selected}
                aria-controls={`settings-panel-${tab.id}`}
                onClick={() => setSearchParams({ tab: tab.id }, { replace: true })}
                className={`flex items-center gap-2 px-3.5 py-2.5 text-xs sm:text-sm font-semibold border-b-2 whitespace-nowrap transition-colors ${
                  selected
                    ? "border-primary text-primary"
                    : "border-transparent text-base-content/65 hover:text-base-content hover:border-base-300"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{tab.label}</span>
              </button>
            );
          })}
        </nav>
      </header>

      <div className="flex-1 overflow-auto p-4 sm:p-6 lg:p-8">
        <div className="max-w-7xl mx-auto w-full space-y-3">
          {activeTab === "general" && (
            <div
              role="tabpanel"
              id="settings-panel-general"
              aria-labelledby="settings-tab-general"
              className="space-y-3"
            >
          {/* ────── Site Settings ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <form onSubmit={handleSiteSave} className="flex flex-col gap-3">
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 pb-2 border-b border-base-200/60">
                  <div>
                    <div className="flex items-center gap-2 mb-0.5">
                      <Globe className="h-5 w-5 text-primary" />
                      <h2 className="card-title text-lg">
                        {t("settings.site_info", "Site Information")}
                      </h2>
                    </div>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.site_info_desc",
                        "Customize how your library appears to visitors.",
                      )}
                    </p>
                  </div>
                  <button
                    type="submit"
                    disabled={isSaving("Site settings")}
                    className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                  >
                    {isSaving("Site settings") ? (
                      <Loader2 className="h-4 w-4 animate-spin" />
                    ) : (
                      <Save className="h-4 w-4" />
                    )}
                    {t("settings.save_site", "Save Site")}
                  </button>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
                  <div className="flex flex-col gap-1.5">
                    <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                      {t("settings.title_label", "Title")}
                    </label>
                    <input
                      type="text"
                      className="input input-bordered w-full"
                      value={site.title}
                      onChange={(e) =>
                        setSite({ ...site, title: e.target.value })
                      }
                    />
                  </div>
                  <div className="flex flex-col gap-1.5">
                    <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                      {t("settings.meta_desc_label", "Meta Description")}
                    </label>
                    <input
                      type="text"
                      className="input input-bordered w-full"
                      value={site.meta_description}
                      onChange={(e) =>
                        setSite({ ...site, meta_description: e.target.value })
                      }
                    />
                  </div>
                  <div className="flex flex-col gap-1.5 col-span-1 sm:col-span-2">
                    <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                      {t("settings.server_url_label", "Server URL")}
                    </label>
                    <input
                      type="text"
                      className="input input-bordered w-full"
                      value={serverUrl}
                      onChange={(e) => setServerUrl(e.target.value)}
                      placeholder="https://books.example.com"
                    />
                    <p className="text-xs text-base-content/50 pl-1">
                      {t(
                        "settings.server_url_desc",
                        "Absolute base URL used in OPDS catalog and Kobo sync links. Leave empty to detect it from each request — set it only if the detected host is wrong, for example behind a path-rewriting proxy.",
                      )}
                    </p>
                  </div>
                  <div className="flex flex-col gap-1.5 col-span-1 sm:col-span-2">
                    <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                      {t("settings.logo_url_label", "Logo URL")}
                    </label>
                    <div className="flex gap-2 items-start">
                      <div className="flex flex-col gap-2 flex-1">
                        <div className="join w-full">
                          <input
                            type="text"
                            className="input input-bordered join-item w-full h-12"
                            value={site.logo}
                            onChange={(e) =>
                              setSite({ ...site, logo: e.target.value })
                            }
                            placeholder="https://..."
                          />
                          <button
                            type="button"
                            className="btn btn-primary join-item h-12"
                            onClick={() => handleUploadLink("logo")}
                            disabled={
                              !site.logo.startsWith("http") || uploadingLogo
                            }
                          >
                            {uploadingLogo ? (
                              <Loader2 className="w-4 h-4 animate-spin" />
                            ) : (
                              t("settings.fetch", "Fetch")
                            )}
                          </button>
                        </div>
                        <div className="flex items-center gap-2">
                          <label className="btn btn-sm btn-outline btn-primary gap-1.5 font-medium cursor-pointer shadow-xs">
                            <Upload className="w-3.5 h-3.5 shrink-0" />
                            {t("settings.upload_logo", "Upload Logo")}
                            <input
                              type="file"
                              accept="image/*"
                              className="hidden"
                              onChange={(e) => handleFileUpload(e, "logo")}
                            />
                          </label>
                          <button
                            type="button"
                            className="btn btn-sm bg-base-200 hover:bg-base-300 text-base-content border border-base-content/20 gap-1.5 font-medium shadow-xs"
                            onClick={() =>
                              setSite({ ...site, logo: "/logo.svg" })
                            }
                          >
                            <RotateCcw className="w-3.5 h-3.5 shrink-0 opacity-70" />
                            {t("settings.use_default", "Use Default")}
                          </button>
                        </div>
                      </div>
                      <div className="w-auto h-12 px-3 rounded-lg bg-base-200 border border-base-300 flex items-center justify-center overflow-hidden shrink-0">
                        {site.logo ? (
                          <div className="flex items-center gap-2">
                            <img
                              src={site.logo}
                              alt={t("common.alt_logo_preview")}
                              className="w-8 h-8 rounded"
                              onError={(e) => {
                                e.currentTarget.style.display = "none";
                                e.currentTarget.nextElementSibling?.classList.remove(
                                  "hidden",
                                );
                              }}
                              onLoad={(e) => {
                                e.currentTarget.style.display = "block";
                                e.currentTarget.nextElementSibling?.classList.add(
                                  "hidden",
                                );
                              }}
                            />
                            <div className={`w-5 h-5 opacity-40 hidden`} />
                            <span className="font-bold whitespace-nowrap">
                              {site.title || "NovelHub"}
                            </span>
                          </div>
                        ) : (
                          <div className="flex items-center gap-2">
                            <div className="w-5 h-5 bg-base-300 rounded opacity-40" />
                            <span className="font-bold whitespace-nowrap">
                              {site.title || "NovelHub"}
                            </span>
                          </div>
                        )}
                      </div>
                    </div>
                  </div>

                  <div className="flex flex-col gap-1.5 col-span-1 sm:col-span-2">
                    <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                      {t("settings.favicon_url_label", "Favicon URL")}
                    </label>
                    <div className="flex gap-2 items-start">
                      <div className="flex flex-col gap-2 flex-1">
                        <div className="join w-full">
                          <input
                            type="text"
                            className="input input-bordered join-item w-full h-12"
                            value={site.favicon}
                            onChange={(e) =>
                              setSite({ ...site, favicon: e.target.value })
                            }
                            placeholder="https://..."
                          />
                          <button
                            type="button"
                            className="btn btn-primary join-item h-12"
                            onClick={() => handleUploadLink("favicon")}
                            disabled={
                              !site.favicon.startsWith("http") ||
                              uploadingFavicon
                            }
                          >
                            {uploadingFavicon ? (
                              <Loader2 className="w-4 h-4 animate-spin" />
                            ) : (
                              t("settings.fetch", "Fetch")
                            )}
                          </button>
                        </div>
                        <div className="flex items-center gap-2">
                          <label className="btn btn-sm btn-outline btn-primary gap-1.5 font-medium cursor-pointer shadow-xs">
                            <Upload className="w-3.5 h-3.5 shrink-0" />
                            {t("settings.upload_favicon", "Upload Favicon")}
                            <input
                              type="file"
                              accept="image/*"
                              className="hidden"
                              onChange={(e) => handleFileUpload(e, "favicon")}
                            />
                          </label>
                          <button
                            type="button"
                            className="btn btn-sm bg-base-200 hover:bg-base-300 text-base-content border border-base-content/20 gap-1.5 font-medium shadow-xs"
                            onClick={() =>
                              setSite({ ...site, favicon: "/favicon.ico" })
                            }
                          >
                            <RotateCcw className="w-3.5 h-3.5 shrink-0 opacity-70" />
                            {t("settings.use_default", "Use Default")}
                          </button>
                        </div>
                      </div>
                      <div className="w-12 h-12 rounded-lg bg-base-200 border border-base-300 flex items-center justify-center overflow-hidden shrink-0">
                        {site.favicon ? (
                          <img
                            src={site.favicon}
                            alt={t("common.alt_favicon_preview")}
                            className="w-8 h-8 rounded"
                            onError={(e) => {
                              e.currentTarget.style.display = "none";
                              e.currentTarget.nextElementSibling?.classList.remove(
                                "hidden",
                              );
                            }}
                            onLoad={(e) => {
                              e.currentTarget.style.display = "block";
                              e.currentTarget.nextElementSibling?.classList.add(
                                "hidden",
                              );
                            }}
                          />
                        ) : null}
                        <div
                          className={`w-5 h-5 bg-base-300 rounded opacity-40 ${site.favicon ? "hidden" : ""}`}
                        />
                      </div>
                    </div>
                  </div>
                </div>
                <div className="flex flex-col gap-1.5">
                  <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                    {t("settings.description_label", "Description")}
                  </label>
                  <textarea
                    className="textarea textarea-bordered w-full"
                    value={site.description}
                    onChange={(e) =>
                      setSite({ ...site, description: e.target.value })
                    }
                    rows={2}
                  />
                </div>
              </form>
            </div>
          </div>

          {/* ────── Sidebar Visibility ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-3">
                <div>
                  <div className="flex items-center gap-2 mb-0.5">
                    <Layout className="h-5 w-5 text-primary" />
                    <h2 className="card-title text-lg">
                      {t("settings.sidebar_nav", "Sidebar Navigation")}
                    </h2>
                  </div>
                  <p className="text-xs text-base-content/50">
                    {t(
                      "settings.sidebar_nav_desc",
                      "Choose which navigation items appear in the library sidebar.",
                    )}
                  </p>
                </div>
                <button
                  onClick={handleSidebarSave}
                  disabled={isSaving("Sidebar")}
                  className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                >
                  {isSaving("Sidebar") ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  {t("settings.save_sidebar", "Save Sidebar")}
                </button>
              </div>

              <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2">
                {(adminSettings?.available_sidebar_items || []).map(
                  (key: string) => (
                    <label
                      key={key}
                      className={`cursor-pointer flex items-center gap-2 p-2 rounded-lg border transition-colors ${
                        sidebarItems.includes(key)
                          ? "border-primary/30 bg-primary/5"
                          : "border-base-200 hover:bg-base-200/50"
                      }`}
                    >
                      <input
                        type="checkbox"
                        className="checkbox checkbox-xs checkbox-primary"
                        checked={sidebarItems.includes(key)}
                        onChange={() =>
                          setSidebarItems((prev) =>
                            prev.includes(key)
                              ? prev.filter((i) => i !== key)
                              : [...prev, key],
                          )
                        }
                      />
                      <span className="text-xs font-medium">
                        {t(SIDEBAR_LABELS[key]) || key}
                      </span>
                    </label>
                  ),
                )}
              </div>
            </div>
          </div>

          {/* ────── Home Sections ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-3">
                <div>
                  <div className="flex items-center gap-2 mb-0.5">
                    <Home className="h-5 w-5 text-primary" />
                    <h2 className="card-title text-lg">
                      {t("settings.home_sections", "Home Page Sections")}
                    </h2>
                  </div>
                  <p className="text-xs text-base-content/50">
                    {t(
                      "settings.home_sections_desc",
                      "Enable or disable sections on the library home page.",
                    )}
                  </p>
                </div>
                <button
                  onClick={handleHomeSave}
                  disabled={isSaving("Home sections")}
                  className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                >
                  {isSaving("Home sections") ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  {t("settings.save_home", "Save Home")}
                </button>
              </div>

              <div className="flex flex-col gap-2.5">
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={homeSections.random_books}
                    onChange={(e) =>
                      setHomeSections({
                        ...homeSections,
                        random_books: e.target.checked,
                      })
                    }
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t("settings.random_books", "Random Books")}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.random_books_desc",
                        "Show random books section on the home page.",
                      )}
                    </p>
                  </div>
                </label>
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={homeSections.top_books}
                    onChange={(e) =>
                      setHomeSections({
                        ...homeSections,
                        top_books: e.target.checked,
                      })
                    }
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t("settings.top_books", "Top Books")}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.top_books_desc",
                        "Show top rated / most read books section.",
                      )}
                    </p>
                  </div>
                </label>
              </div>
            </div>
          </div>

          {/* ────── Reader Features & Custom Fonts ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-3">
                <div>
                  <div className="flex items-center gap-2 mb-0.5">
                    <Layout className="h-5 w-5 text-primary" />
                    <h2 className="card-title text-lg">
                      {t("settings.reader_features", "Reader Features & Fonts")}
                    </h2>
                  </div>
                  <p className="text-xs text-base-content/50">
                    {t(
                      "settings.reader_features_desc",
                      "Toggle advanced reader search and server font uploads.",
                    )}
                  </p>
                </div>
                <button
                  onClick={handleReaderFeaturesSave}
                  disabled={isSaving("Reader features")}
                  className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                >
                  {isSaving("Reader features") ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  {t("settings.save_reader", "Save Reader Settings")}
                </button>
              </div>

              <div className="flex flex-col gap-2.5">
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={inBookSearch}
                    onChange={(e) => setInBookSearch(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t("settings.in_book_search", "Enable In-Book Search")}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.in_book_search_desc",
                        "Allow readers to search text inside open books (On-demand disk scan).",
                      )}
                    </p>
                  </div>
                </label>
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={customFontUpload}
                    onChange={(e) => setCustomFontUpload(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t(
                        "settings.custom_font_upload",
                        "Enable Server Custom Font Uploads",
                      )}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.custom_font_upload_desc",
                        "Allow authorized users to upload custom fonts to server (default is local IndexedDB font storage).",
                      )}
                    </p>
                  </div>
                </label>
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={anilistTracking}
                    onChange={(e) => setAnilistTracking(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t(
                        "settings.anilist_tracking",
                        "Enable AniList Tracking",
                      )}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.anilist_tracking_desc",
                        "Allow users to connect AniList and sync reading progress.",
                      )}
                    </p>
                  </div>
                </label>

                <div className="p-3 bg-base-200/50 rounded-lg space-y-3">
                  <label className="flex items-center gap-3 cursor-pointer">
                    <input
                      type="checkbox"
                      className="toggle toggle-primary"
                      checked={hardcoverEnabled}
                      onChange={(e) => setHardcoverEnabled(e.target.checked)}
                    />
                    <div>
                      <span className="text-sm font-medium">
                        {t(
                          "settings.hardcover_tracking",
                          "Enable Hardcover Scrobbling",
                        )}
                      </span>
                      <p className="text-xs text-base-content/50">
                        {t(
                          "settings.hardcover_tracking_desc",
                          "Allow users to connect Hardcover and sync reading progress. Requires a Hardcover developer app (OAuth client ID & secret).",
                        )}
                      </p>
                    </div>
                  </label>
                  <div className="grid gap-2 sm:grid-cols-2">
                    <label className="block">
                      <span className="text-xs font-bold uppercase tracking-wider text-base-content/70">
                        {t("settings.hardcover_client_id", "Client ID")}
                      </span>
                      <input
                        type="text"
                        className="input input-bordered input-sm w-full mt-1"
                        value={hardcoverClientId}
                        onChange={(e) => setHardcoverClientId(e.target.value)}
                        placeholder={t(
                          "settings.hardcover_client_id_placeholder",
                          "e.g. hc_app_01j7abc123 or Client ID",
                        )}
                      />
                    </label>
                    <label className="block">
                      <span className="text-xs font-bold uppercase tracking-wider text-base-content/70">
                        {t("settings.hardcover_client_secret", "Client Secret")}
                      </span>
                      <input
                        type="password"
                        className="input input-bordered input-sm w-full mt-1"
                        value={hardcoverClientSecret}
                        onChange={(e) =>
                          setHardcoverClientSecret(e.target.value)
                        }
                        placeholder={t(
                          "settings.hardcover_client_secret_placeholder",
                          "Leave blank to keep current secret",
                        )}
                      />
                    </label>
                  </div>
                  <a
                    href="https://hardcover.app/account/developer"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="text-xs text-primary hover:underline"
                  >
                    {t(
                      "settings.hardcover_dev_link",
                      "Create a Hardcover developer app ↗",
                    )}
                  </a>
                </div>
              </div>
            </div>
          </div>

          {/* ────── Metadata & Covers ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-3">
                <div>
                  <div className="flex items-center gap-2 mb-0.5">
                    <Sparkles className="h-5 w-5 text-primary" />
                    <h2 className="card-title text-lg">
                      {t("settings.metadata_covers", "Metadata & Covers")}
                    </h2>
                  </div>
                  <p className="text-xs text-base-content/50">
                    {t(
                      "settings.metadata_covers_desc",
                      "Configure automatic metadata enrichment and cover image optimization.",
                    )}
                  </p>
                </div>
                <button
                  onClick={handleMetadataSave}
                  disabled={isSaving("Metadata settings")}
                  className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                >
                  {isSaving("Metadata settings") ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  {t("settings.save_metadata", "Save Settings")}
                </button>
              </div>

              <div className="flex flex-col gap-2.5">
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={autoEnrich}
                    onChange={(e) => setAutoEnrich(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t("settings.auto_enrich", "Auto-enrich Book Metadata")}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.auto_enrich_desc",
                        "Automatically retrieve metadata from AniList, OpenLibrary, and Google Books APIs on book import.",
                      )}
                    </p>
                  </div>
                </label>
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={webpCover}
                    onChange={(e) => setWebpCover(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t("settings.webp_cover", "Compress Covers to WebP")}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.webp_cover_desc",
                        "Compress cover images to high-performance WebP format when extracting or uploading book files.",
                      )}
                    </p>
                  </div>
                </label>
              </div>
            </div>
          </div>

          <Suspense fallback={tabSuspenseFallback}>
            <RuntimeLimitsCard />
          </Suspense>
            </div>
          )}

          {activeTab === "access" && (
            <div
              role="tabpanel"
              id="settings-panel-access"
              aria-labelledby="settings-tab-access"
              className="space-y-3"
            >
          {/* ────── Registration & Guest ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-3">
                <div>
                  <div className="flex items-center gap-2 mb-0.5">
                    <UserPlus className="h-5 w-5 text-primary" />
                    <h2 className="card-title text-lg">
                      {t(
                        "settings.registration_guest",
                        "Registration & Guest Access",
                      )}
                    </h2>
                  </div>
                  <p className="text-xs text-base-content/50">
                    {t(
                      "settings.registration_guest_desc",
                      "Control who can register and what guests can see.",
                    )}
                  </p>
                </div>
                <button
                  onClick={handleRegistrationSave}
                  disabled={isSaving("Registration & Guest")}
                  className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                >
                  {isSaving("Registration & Guest") ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  {t("settings.save_access", "Save Access")}
                </button>
              </div>

              <div className="flex flex-col gap-3">
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={registration}
                    onChange={(e) => setRegistration(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t(
                        "settings.public_registration",
                        "Enable Public Registration",
                      )}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.public_registration_desc",
                        "Allow new users to create accounts.",
                      )}
                    </p>
                  </div>
                </label>

                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={requireEmailVerify}
                    onChange={(e) => setRequireEmailVerify(e.target.checked)}
                    disabled={!adminSettings?.smtp?.enabled}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t(
                        "settings.require_email_verify",
                        "Require Email Verification",
                      )}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {adminSettings?.smtp?.enabled
                        ? t(
                            "settings.require_email_verify_desc",
                            "New accounts must confirm an emailed code before they are created.",
                          )
                        : t(
                            "settings.needs_smtp",
                            "Configure SMTP below to enable this.",
                          )}
                    </p>
                  </div>
                </label>

                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={passwordResetEnabled}
                    onChange={(e) => setPasswordResetEnabled(e.target.checked)}
                    disabled={!adminSettings?.smtp?.enabled}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t(
                        "settings.password_reset_enabled",
                        "Enable Password Reset by Email",
                      )}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {adminSettings?.smtp?.enabled
                        ? t(
                            "settings.password_reset_enabled_desc",
                            'Shows a "Forgot password?" link and lets users reset with an emailed code.',
                          )
                        : t(
                            "settings.needs_smtp",
                            "Configure SMTP below to enable this.",
                          )}
                    </p>
                  </div>
                </label>

                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={loginRequired}
                    onChange={(e) => setLoginRequired(e.target.checked)}
                  />
                  <div>
                    <span className="text-sm font-medium">
                      {t("settings.login_required", "Require Login")}
                    </span>
                    <p className="text-xs text-base-content/50">
                      {t(
                        "settings.login_required_desc",
                        "Force all users to sign in to access any content.",
                      )}
                    </p>
                  </div>
                </label>

                <div className="flex flex-col gap-1.5">
                  <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1 flex items-center gap-1">
                    <Eye className="h-3 w-3" />{" "}
                    {t("settings.guest_mode", "Guest Access Mode")}
                  </label>
                  <select
                    className="select select-bordered w-full"
                    aria-label={t("settings.guest_mode", "Guest Access Mode")}
                    value={guestMode}
                    onChange={(e) => setGuestMode(e.target.value)}
                    disabled={loginRequired}
                  >
                    {GUEST_MODES.map((m) => (
                      <option key={m.value} value={m.value}>
                        {t(m.labelKey)}
                      </option>
                    ))}
                  </select>
                </div>
                {guestMode === "selected_libraries" && (
                  <div className="flex flex-col gap-1.5">
                    <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                      {t("settings.allowed_libraries", "Allowed Libraries")}
                    </label>
                    <LibraryMultiSelect
                      ids={guestLibraryIds}
                      libraries={libraries}
                      onChange={setGuestLibraryIds}
                    />
                  </div>
                )}
              </div>
            </div>
          </div>

          {/* ────── Reverse Proxy Auth Settings ────── */}
          <div className="card bg-base-100 border border-base-200 shadow-sm">
            <div className="card-body p-4 sm:p-5">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 mb-3">
                <div>
                  <div className="flex items-center gap-2 mb-0.5">
                    <Shield className="h-5 w-5 text-primary" />
                    <h2 className="card-title text-lg">
                      {t(
                        "settings.proxy_auth",
                        "Reverse Proxy Header Authentication",
                      )}
                    </h2>
                  </div>
                  <p className="text-xs text-base-content/50">
                    {t(
                      "settings.proxy_auth_desc",
                      "Authenticate users automatically via HTTP headers behind Authelia/NGINX/Caddy.",
                    )}
                  </p>
                </div>
                <button
                  onClick={handleProxyAuthSave}
                  disabled={isSaving("Proxy Auth")}
                  className="btn btn-primary btn-sm gap-1 shrink-0 self-start sm:self-center"
                >
                  {isSaving("Proxy Auth") ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  {t("settings.save_proxy_auth", "Save Settings")}
                </button>
              </div>

              <div className="flex flex-col gap-4">
                <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                  <input
                    type="checkbox"
                    className="toggle toggle-primary"
                    checked={proxyAuth.enabled}
                    onChange={(e) =>
                      setProxyAuth((prev) => ({
                        ...prev,
                        enabled: e.target.checked,
                      }))
                    }
                  />
                  <div className="flex flex-col">
                    <span className="text-sm font-medium">
                      {t(
                        "settings.enable_proxy_auth",
                        "Enable Proxy Header Login",
                      )}
                    </span>
                    <span className="text-xs text-base-content/60">
                      {t(
                        "settings.enable_proxy_auth_desc",
                        "Trust headers from configured reverse proxies to authenticate users.",
                      )}
                    </span>
                  </div>
                </label>

                {proxyAuth.enabled && (
                  <>
                    <div className="flex flex-col gap-1.5">
                      <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                        {t("settings.proxy_headers", "HTTP Header Names")}
                      </label>
                      <input
                        type="text"
                        className="input input-bordered w-full"
                        placeholder="X-Forwarded-User, Remote-User"
                        value={proxyAuth.header_names.join(", ")}
                        onChange={(e) => {
                          const val = e.target.value;
                          const list = val
                            .split(",")
                            .map((s) => s.trim())
                            .filter(Boolean);
                          setProxyAuth((prev) => ({
                            ...prev,
                            header_names: list,
                          }));
                        }}
                      />
                      <span className="text-xs text-base-content/50 pl-1">
                        {t(
                          "settings.proxy_headers_desc",
                          "Comma-separated list of headers checked in order for user identifiers (email or username).",
                        )}
                      </span>
                    </div>

                    <div className="flex flex-col gap-1.5">
                      <label className="text-xs font-bold uppercase tracking-wider opacity-60 pl-1">
                        {t("settings.trusted_proxies", "Trusted Proxy IPs")}
                      </label>
                      <input
                        type="text"
                        className="input input-bordered w-full"
                        placeholder="127.0.0.1, ::1"
                        value={proxyAuth.trusted_proxies.join(", ")}
                        onChange={(e) => {
                          const val = e.target.value;
                          const list = val
                            .split(",")
                            .map((s) => s.trim())
                            .filter(Boolean);
                          setProxyAuth((prev) => ({
                            ...prev,
                            trusted_proxies: list,
                          }));
                        }}
                      />
                      <span className="text-xs text-base-content/50 pl-1">
                        {t(
                          "settings.trusted_proxies_desc",
                          "Comma-separated list of IP addresses or subnets (CIDR) permitted to send proxy authentication headers.",
                        )}
                      </span>
                    </div>

                    <label className="flex items-center gap-3 cursor-pointer p-3 bg-base-200/50 rounded-lg">
                      <input
                        type="checkbox"
                        className="toggle toggle-primary"
                        checked={proxyAuth.auto_create}
                        onChange={(e) =>
                          setProxyAuth((prev) => ({
                            ...prev,
                            auto_create: e.target.checked,
                          }))
                        }
                      />
                      <div className="flex flex-col">
                        <span className="text-sm font-medium">
                          {t(
                            "settings.proxy_auto_create",
                            "Automatic User Provisioning",
                          )}
                        </span>
                        <span className="text-xs text-base-content/60">
                          {t(
                            "settings.proxy_auto_create_desc",
                            "Create a new user account with default role automatically if user does not exist in NovelHub database.",
                          )}
                        </span>
                      </div>
                    </label>
                  </>
                )}
              </div>
            </div>
          </div>
            </div>
          )}

          {activeTab === "email" && (
            <div
              role="tabpanel"
              id="settings-panel-email"
              aria-labelledby="settings-tab-email"
              className="space-y-3"
            >
              <div className="card bg-base-100 border border-base-200 shadow-sm">
                <div className="card-body p-4 sm:p-5">
                  <Suspense fallback={tabSuspenseFallback}>
                    <SmtpSettingsTab settings={adminSettings} />
                  </Suspense>
                </div>
              </div>
            </div>
          )}

          {activeTab === "webhooks" && (
            <div
              role="tabpanel"
              id="settings-panel-webhooks"
              aria-labelledby="settings-tab-webhooks"
              className="space-y-3"
            >
              {/* ────── Webhooks Integration ────── */}
              <div className="card bg-base-100 border border-base-200 shadow-sm">
                <div className="card-body p-4 sm:p-5">
                  <Suspense fallback={tabSuspenseFallback}>
                    <WebhooksTab />
                  </Suspense>
                </div>
              </div>
            </div>
          )}

          {activeTab === "customization" && (
            <div
              role="tabpanel"
              id="settings-panel-customization"
              aria-labelledby="settings-tab-customization"
              className="space-y-3"
            >
              {/* ────── Customization Defaults (Soundscapes, Fonts & Themes) ────── */}
              <Suspense fallback={tabSuspenseFallback}>
                <CustomizationTab />
              </Suspense>
            </div>
          )}
        </div>
      </div>

      {selectedCropImage && (
        <Suspense fallback={null}>
          <ImageCropperModal
            imageSrc={selectedCropImage}
            onCrop={handleCropApply}
            onCancel={() => setSelectedCropImage(null)}
            cropSize={512}
          />
        </Suspense>
      )}
    </div>
  );
}
