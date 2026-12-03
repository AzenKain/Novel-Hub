declare global {
  interface Window {
    __NOVELHUB_BASE_PATH__?: string;
  }
}

export function normalizeBasePath(raw?: string | null): string {
  if (!raw) return "";
  const trimmed = raw.trim();
  if (!trimmed || trimmed === "/") return "";
  const stripped = trimmed.replace(/^\/+|\/+$/g, "");
  return stripped ? `/${stripped}` : "";
}

function detectRuntimeBasePath(): string {
  if (typeof window !== "undefined") {
    const runtime = window.__NOVELHUB_BASE_PATH__;
    if (typeof runtime === "string") {
      return normalizeBasePath(runtime);
    }
  }
  const viteBase = import.meta.env?.BASE_URL;
  return normalizeBasePath(viteBase);
}

export const APP_BASE_PATH = detectRuntimeBasePath();

export function routerBasename(): string | undefined {
  return APP_BASE_PATH || undefined;
}

export function withBasePath(path: string): string {
  if (!path) return APP_BASE_PATH || "/";
  if (
    path.startsWith("http://") ||
    path.startsWith("https://") ||
    path.startsWith("blob:") ||
    path.startsWith("data:") ||
    path.startsWith("//")
  ) {
    return path;
  }
  const normalized = path.startsWith("/") ? path : `/${path}`;
  if (!APP_BASE_PATH) return normalized;
  if (
    normalized === APP_BASE_PATH ||
    normalized.startsWith(`${APP_BASE_PATH}/`)
  ) {
    return normalized;
  }
  return `${APP_BASE_PATH}${normalized}`;
}

export function stripBasePath(path: string): string {
  if (!APP_BASE_PATH) return path;
  if (path === APP_BASE_PATH) return "/";
  if (path.startsWith(`${APP_BASE_PATH}/`)) {
    return path.slice(APP_BASE_PATH.length) || "/";
  }
  return path;
}
