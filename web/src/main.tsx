import "@/i18n";
import { ProtectedRoute } from "@/components/common/ProtectedRoute";
import { routerBasename } from "@/config/basePath";
import { queryClient } from "@/config/queryClient";
import { useCurrentUserQuery } from "@/hooks/useAuthQueries";
import { useConvertJobWatcher } from "@/hooks/useConvertJobWatcher";
import { usePodcastDownloadWatcher } from "@/hooks/usePodcastDownloadWatcher";
import { usePublicSettings, useSyncPublicSettingsDOM } from "@/hooks/useSettings";
import { initOfflineSyncManager } from "@/lib/offlineSyncManager";
import { useAuthStore } from "@/stores/authStore";
import { useDownloadManagerStore } from "@/stores/downloadManagerStore";
import { useSettingsStore } from "@/stores/settingsStore";
import { QueryClientProvider } from "@tanstack/react-query";
import React, { Suspense, lazy, memo, useEffect } from "react";
import { createRoot } from "react-dom/client";
import {
  BrowserRouter,
  Navigate,
  Outlet,
  Route,
  Routes,
  useLocation,
} from "react-router-dom";
import { useShallow } from "zustand/react/shallow";
import "./styles.css";

const LoginView = lazy(() =>
  import("@/components/common/LoginView").then((m) => ({ default: m.LoginView })),
);
const RegisterView = lazy(() =>
  import("@/components/common/RegisterView").then((m) => ({
    default: m.RegisterView,
  })),
);
const UpdatePrompt = lazy(() =>
  import("@/components/common/UpdatePrompt").then((m) => ({
    default: m.UpdatePrompt,
  })),
);
const DownloadManagerPanel = lazy(() =>
  import("@/components/common/DownloadManagerPanel").then((m) => ({
    default: m.DownloadManagerPanel,
  })),
);
const ToastContainerLazy = lazy(() =>
  import("react-toastify").then(async (m) => {
    await import("react-toastify/dist/ReactToastify.css");
    return { default: m.ToastContainer };
  }),
);

const AdminLayout = lazy(() =>
  import("@/pages/admin/AdminLayout").then((m) => ({ default: m.AdminLayout })),
);
const Books = lazy(() =>
  import("@/pages/admin/Books").then((m) => ({ default: m.Books })),
);
const Duplicates = lazy(() =>
  import("@/pages/admin/Duplicates").then((m) => ({ default: m.Duplicates })),
);
const OAuthSettings = lazy(() =>
  import("@/pages/admin/OAuthSettings").then((m) => ({
    default: m.OAuthSettings,
  })),
);
const Operations = lazy(() =>
  import("@/pages/admin/Operations").then((m) => ({ default: m.Operations })),
);
const Reviews = lazy(() =>
  import("@/pages/admin/Reviews").then((m) => ({ default: m.Reviews })),
);
const Requests = lazy(() =>
  import("@/pages/admin/Requests").then((m) => ({ default: m.Requests })),
);
const Roles = lazy(() =>
  import("@/pages/admin/Roles").then((m) => ({ default: m.Roles })),
);
const Settings = lazy(() =>
  import("@/pages/admin/Settings").then((m) => ({ default: m.Settings })),
);
const Users = lazy(() =>
  import("@/pages/admin/Users").then((m) => ({ default: m.Users })),
);

const ForgotPasswordPage = lazy(() =>
  import("@/pages/auth/ForgotPasswordPage").then((m) => ({
    default: m.ForgotPasswordPage,
  })),
);
const LoginPage = lazy(() =>
  import("@/pages/auth/LoginPage").then((m) => ({ default: m.LoginPage })),
);
const RegisterPage = lazy(() =>
  import("@/pages/auth/RegisterPage").then((m) => ({
    default: m.RegisterPage,
  })),
);
const SetupWizard = lazy(() =>
  import("@/pages/auth/SetupWizard").then((m) => ({ default: m.SetupWizard })),
);
const ActivateMagicCodePage = lazy(() =>
  import("@/pages/auth/ActivateMagicCodePage").then((m) => ({
    default: m.ActivateMagicCodePage,
  })),
);

const LibraryWorkspace = lazy(() =>
  import("@/pages/library/LibraryWorkspace").then((m) => ({
    default: m.LibraryWorkspace,
  })),
);
const ReadListPage = lazy(() =>
  import("@/pages/library/ReadListPage").then((m) => ({
    default: m.ReadListPage,
  })),
);
const BookRequestsPage = lazy(() =>
  import("@/pages/library/BookRequestsPage").then((m) => ({
    default: m.BookRequestsPage,
  })),
);
const AdvancedSearchPage = lazy(() =>
  import("@/pages/library/AdvancedSearchPage").then((m) => ({
    default: m.AdvancedSearchPage,
  })),
);
const PodcastsPage = lazy(() =>
  import("@/pages/podcasts/PodcastsPage").then((m) => ({
    default: m.PodcastsPage,
  })),
);
const ReaderWorkspace = lazy(() =>
  import("@/pages/reader/ReaderWorkspace").then((m) => ({
    default: m.ReaderWorkspace,
  })),
);
const ReadingAnalyticsPage = lazy(() =>
  import("@/pages/user/ReadingAnalyticsPage").then((m) => ({
    default: m.ReadingAnalyticsPage,
  })),
);
const OfflineBooksPage = lazy(() =>
  import("@/pages/user/OfflineBooksPage").then((m) => ({
    default: m.OfflineBooksPage,
  })),
);
const ProfilePage = lazy(() =>
  import("@/pages/user/ProfilePage").then((m) => ({ default: m.ProfilePage })),
);
const NotFoundPage = lazy(() => import("@/pages/NotFoundPage"));

const DARK_THEMES = new Set(["night", "coffee", "dracula", "sunset", "dim", "synthwave"]);

function syncThemeColorMeta(resolvedTheme: string) {
  const meta = document.querySelector("meta[name='theme-color']");
  if (meta) {
    meta.setAttribute(
      "content",
      DARK_THEMES.has(resolvedTheme) ? "#1d232a" : "#ffffff",
    );
  }
}

function ThemeInitializer({ children }: { children: React.ReactNode }) {
  useSyncPublicSettingsDOM();

  const { theme, customCss } = useSettingsStore(
    useShallow((state) => ({
      theme: state.theme,
      customCss: state.customCss,
    })),
  );

  useEffect(() => {
    const root = window.document.documentElement;

    if (theme === "system") {
      const systemTheme = window.matchMedia("(prefers-color-scheme: dark)")
        .matches
        ? "night"
        : "winter";
      root.setAttribute("data-theme", systemTheme);
      syncThemeColorMeta(systemTheme);

      const mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
      const handleChange = (e: MediaQueryListEvent) => {
        const nextTheme = e.matches ? "night" : "winter";
        root.setAttribute("data-theme", nextTheme);
        syncThemeColorMeta(nextTheme);
      };

      mediaQuery.addEventListener("change", handleChange);
      return () => mediaQuery.removeEventListener("change", handleChange);
    } else {
      root.setAttribute("data-theme", theme);
      syncThemeColorMeta(theme);
    }
  }, [theme]);

  useEffect(() => {
    let styleTag = document.getElementById("novelhub-custom-css");
    if (customCss && customCss.trim()) {
      if (!styleTag) {
        styleTag = document.createElement("style");
        styleTag.id = "novelhub-custom-css";
        document.head.appendChild(styleTag);
      }
      styleTag.textContent = customCss;
    } else if (styleTag) {
      styleTag.remove();
    }
  }, [customCss]);

  return <>{children}</>;
}

function SetupGuard({ children }: { children: React.ReactNode }) {
  const settings = usePublicSettings();
  const location = useLocation();

  if (settings) {
    if (settings.setup_completed && location.pathname === "/setup") {
      return <Navigate to="/" replace />;
    }
    if (!settings.setup_completed && location.pathname !== "/setup") {
      return <Navigate to="/setup" replace />;
    }
  }
  return <>{children}</>;
}

function GuestGuard() {
  const settings = usePublicSettings();
  const user = useAuthStore((state) => state.user);

  if (settings && settings.guest_login_required && !user) {
    return <Navigate to="/login" replace />;
  }

  return <Outlet />;
}

const BackgroundWatchers = memo(function BackgroundWatchers() {
  usePodcastDownloadWatcher();
  useConvertJobWatcher();

  useEffect(() => {
    return initOfflineSyncManager();
  }, []);

  return null;
});

function GlobalOverlays() {
  const { isLoginModalOpen, isRegisterModalOpen } = useAuthStore(
    useShallow((s) => ({
      isLoginModalOpen: s.isLoginModalOpen,
      isRegisterModalOpen: s.isRegisterModalOpen,
    })),
  );
  const hasDownloadsOrOpen = useDownloadManagerStore(
    (s) => s.isOpen || s.items.length > 0,
  );

  return (
    <Suspense fallback={null}>
      <ToastContainerLazy
        position="top-right"
        autoClose={3000}
        hideProgressBar
        theme="colored"
      />
      {isLoginModalOpen && <LoginView />}
      {isRegisterModalOpen && <RegisterView />}
      <UpdatePrompt />
      {hasDownloadsOrOpen && <DownloadManagerPanel />}
    </Suspense>
  );
}

const FullPageSpinner = (
  <div className="flex h-screen items-center justify-center bg-base-100 text-base-content">
    <span
      className="loading loading-spinner loading-lg text-primary"
      aria-label="Loading"
    />
  </div>
);

function App() {
  const { isLoading: isAuthLoading } = useCurrentUserQuery();
  const booted = useAuthStore((state) => state.booted);

  useEffect(() => {
    const handleUnauthorized = () => {
      useAuthStore.getState().setUser(null);
    };
    window.addEventListener("auth:unauthorized", handleUnauthorized);
    return () => {
      window.removeEventListener("auth:unauthorized", handleUnauthorized);
    };
  }, []);

  if (!booted || isAuthLoading) {
    return FullPageSpinner;
  }

  return (
    <BrowserRouter basename={routerBasename()}>
      <BackgroundWatchers />
      <ThemeInitializer>
        <SetupGuard>
          <Suspense fallback={FullPageSpinner}>
            <Routes>
              <Route path="/offline" element={<OfflineBooksPage />} />
              <Route
                path="/offline/reader/:book_id"
                element={<ReaderWorkspace />}
              />
              <Route element={<GuestGuard />}>
                <Route path="/" element={<LibraryWorkspace />} />
                <Route path="/search" element={<AdvancedSearchPage />} />
                <Route path="/books/:book_id" element={<LibraryWorkspace />} />
                <Route path="/reader/:book_id" element={<ReaderWorkspace />} />
                <Route path="/read-lists" element={<ReadListPage />} />
                <Route
                  element={
                    <ProtectedRoute
                      requiredAnyPermissions={[
                        "book_request.create",
                        "book_request.manage",
                      ]}
                    />
                  }
                >
                  <Route path="/requests" element={<BookRequestsPage />} />
                </Route>
                <Route element={<ProtectedRoute />}>
                  <Route path="/profile" element={<ProfilePage />} />
                </Route>
                <Route
                  element={
                    <ProtectedRoute requiredPermission="podcast.manage" />
                  }
                >
                  <Route path="/podcasts" element={<PodcastsPage />} />
                </Route>
                <Route
                  element={
                    <ProtectedRoute requiredPermission="user.stats.read" />
                  }
                >
                  <Route path="/analytics" element={<ReadingAnalyticsPage />} />
                </Route>
                <Route
                  path="/admin"
                  element={
                    <ProtectedRoute
                      requiredAnyPermissions={[
                        "admin.access",
                        "job.read",
                        "job.manage",
                        "system.log.read",
                        "system.backup",
                        "book_request.manage",
                      ]}
                    />
                  }
                >
                  <Route element={<AdminLayout />}>
                    <Route index element={<Navigate to="books" replace />} />
                    <Route
                      element={
                        <ProtectedRoute requiredPermission="user.manage" />
                      }
                    >
                      <Route path="users" element={<Users />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute requiredPermission="role.manage" />
                      }
                    >
                      <Route path="roles" element={<Roles />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute
                          requiredAnyPermissions={[
                            "book.upload",
                            "book.edit",
                            "book.delete",
                            "book.bulk.manage",
                            "library.manage",
                          ]}
                        />
                      }
                    >
                      <Route path="books" element={<Books />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute requiredPermission="setting.manage" />
                      }
                    >
                      <Route path="settings" element={<Settings />} />
                      <Route path="oauth" element={<OAuthSettings />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute requiredPermission="book.duplicate.manage" />
                      }
                    >
                      <Route path="duplicates" element={<Duplicates />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute
                          requiredAnyPermissions={[
                            "job.read",
                            "job.manage",
                            "system.log.read",
                            "system.backup",
                          ]}
                        />
                      }
                    >
                      <Route path="operations" element={<Operations />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute requiredPermission="book.review.delete" />
                      }
                    >
                      <Route path="reviews" element={<Reviews />} />
                    </Route>
                    <Route
                      element={
                        <ProtectedRoute requiredPermission="book_request.manage" />
                      }
                    >
                      <Route path="requests" element={<Requests />} />
                    </Route>
                  </Route>
                </Route>
              </Route>

              <Route path="/login" element={<LoginPage />} />
              <Route path="/activate" element={<ActivateMagicCodePage />} />
              <Route path="/setup" element={<SetupWizard />} />
              <Route path="/register" element={<RegisterPage />} />
              <Route path="/forgot-password" element={<ForgotPasswordPage />} />

              <Route path="*" element={<NotFoundPage />} />
            </Routes>
          </Suspense>
        </SetupGuard>
        <GlobalOverlays />
      </ThemeInitializer>
    </BrowserRouter>
  );
}

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <React.Suspense fallback={FullPageSpinner}>
        <App />
      </React.Suspense>
    </QueryClientProvider>
  </React.StrictMode>,
);
