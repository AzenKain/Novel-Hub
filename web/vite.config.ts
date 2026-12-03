/// <reference types="vitest/config" />
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

import { VitePWA } from "vite-plugin-pwa";

import fs from "fs";
import path from "path";

const rawEnvBasePath = (process.env.BASE_PATH || "").trim();
const normalizedEnvBase =
  rawEnvBasePath && rawEnvBasePath !== "/"
    ? `/${rawEnvBasePath.replace(/^\/+|\/+$/g, "")}`
    : "";
const viteBase = normalizedEnvBase ? `${normalizedEnvBase}/` : "/";
const basePrefixRegex = normalizedEnvBase.replace(
  /[.*+?^${}()|[\]\\]/g,
  "\\$&",
);

const PDFJS_ASSET_DIRS = ["wasm", "cmaps", "standard_fonts", "iccs"] as const;
const PDFJS_MIME_BY_EXT: Record<string, string> = {
  ".wasm": "application/wasm",
  ".js": "application/javascript; charset=utf-8",
  ".mjs": "application/javascript; charset=utf-8",
  ".bcmap": "application/octet-stream",
  ".icc": "application/octet-stream",
  ".pfb": "application/octet-stream",
  ".ttf": "font/ttf",
  ".properties": "text/plain; charset=utf-8",
};

function pdfjsAssetsPlugin(): Plugin {
  const pkgRoot = path.resolve(import.meta.dirname, "node_modules/pdfjs-dist");
  let resolvedOutDir = path.resolve(import.meta.dirname, "../cmd/api/dist");
  let shouldCopyOnBundle = false;

  return {
    name: "novelhub-pdfjs-assets",
    configResolved(config) {
      resolvedOutDir = path.resolve(config.root, config.build.outDir);
      shouldCopyOnBundle =
        config.command === "build" &&
        config.mode !== "test" &&
        !process.env.VITEST;
    },
    configureServer(server) {
      server.middlewares.use(`${normalizedEnvBase}/pdfjs`, (req, res, next) => {
        if (req.method !== "GET" && req.method !== "HEAD") {
          next();
          return;
        }
        const rawPath = (req.url || "/").split("?")[0];
        let decodedPath: string;
        try {
          decodedPath = decodeURIComponent(rawPath);
        } catch {
          res.statusCode = 400;
          res.end("Bad Request");
          return;
        }
        const trimmed = decodedPath.replace(/^\/+/, "");
        const slashIdx = trimmed.indexOf("/");
        if (slashIdx <= 0) {
          next();
          return;
        }
        const category = trimmed.slice(0, slashIdx);
        if (!PDFJS_ASSET_DIRS.includes(category as (typeof PDFJS_ASSET_DIRS)[number])) {
          next();
          return;
        }
        const relFile = trimmed.slice(slashIdx + 1);
        const categoryRoot = path.resolve(pkgRoot, category);
        const targetPath = path.resolve(categoryRoot, relFile);
        const relCheck = path.relative(categoryRoot, targetPath);
        if (!relCheck || relCheck.startsWith("..") || path.isAbsolute(relCheck)) {
          res.statusCode = 403;
          res.end("Forbidden");
          return;
        }
        let stat: fs.Stats;
        try {
          stat = fs.lstatSync(targetPath);
        } catch {
          res.statusCode = 404;
          res.end("Not Found");
          return;
        }
        if (!stat.isFile()) {
          res.statusCode = 404;
          res.end("Not Found");
          return;
        }
        const ext = path.extname(targetPath).toLowerCase();
        res.setHeader(
          "Content-Type",
          PDFJS_MIME_BY_EXT[ext] || "application/octet-stream",
        );
        res.setHeader("Cache-Control", "public, max-age=300");
        if (req.method === "HEAD") {
          res.statusCode = 200;
          res.end();
          return;
        }
        fs.createReadStream(targetPath).pipe(res);
      });
    },
    closeBundle() {
      if (!shouldCopyOnBundle) {
        return;
      }
      const targetBase = path.resolve(resolvedOutDir, "pdfjs");
      fs.mkdirSync(targetBase, { recursive: true });
      for (const dir of PDFJS_ASSET_DIRS) {
        const srcDir = path.resolve(pkgRoot, dir);
        if (!fs.existsSync(srcDir)) continue;
        fs.cpSync(srcDir, path.resolve(targetBase, dir), { recursive: true });
      }
    },
  };
}

export default defineConfig({
  base: viteBase,
  plugins: [
    pdfjsAssetsPlugin(),
    react(),
    tailwindcss(),
    VitePWA({
      registerType: "prompt",
      includeAssets: [
        "favicon.ico",
        "logo.svg",
        "pwa-192x192.png",
        "pwa-512x512.png",
      ],
      manifest: {
        id: viteBase,
        name: "NovelHub",
        short_name: "NovelHub",
        description: "A modern, local light novel library and reader.",
        theme_color: "#1d232a",
        background_color: "#1d232a",
        display: "standalone",
        start_url: viteBase,
        scope: viteBase,
        icons: [
          {
            src: `${viteBase}pwa-192x192.png`,
            sizes: "192x192",
            type: "image/png",
          },
          {
            src: `${viteBase}pwa-512x512.png`,
            sizes: "512x512",
            type: "image/png",
          },
          {
            src: `${viteBase}pwa-512x512.png`,
            sizes: "512x512",
            type: "image/png",
            purpose: "maskable",
          },
        ],
      },
      workbox: {
        globPatterns: ["**/*.{js,css,html,ico,png,svg,woff2}"],
        globIgnores: [
          "pdfjs/**",
          "assets/PdfReader-*.js",
          "assets/vendor-pdf-*.js",
          "assets/WordReader-*.js",
          "assets/DeckReader-*.js",
          "assets/GridReader-*.js",
          "assets/ReadingCardModal-*.js",
          "assets/html2canvas-*.js",
        ],
        // Never cache /api: cookie auth, no per-user cache key — user A would get user B's library.
        navigateFallback: `${viteBase}index.html`,
        navigateFallbackDenylist: [
          new RegExp(`^${basePrefixRegex}\\/api\\/`),
          new RegExp(`^${basePrefixRegex}\\/uploads\\/`),
          new RegExp(`^${basePrefixRegex}\\/covers\\/`),
          new RegExp(`^${basePrefixRegex}\\/storage\\/`),
          new RegExp(`^${basePrefixRegex}\\/public\\/`),
          new RegExp(`^${basePrefixRegex}\\/pdfjs\\/`),
          new RegExp(`^${basePrefixRegex}\\/robots\\.txt$`),
        ],
        runtimeCaching: [
          {
            urlPattern: new RegExp(`^${basePrefixRegex}\\/assets\\/.*\\.(?:js|css)$`),
            handler: "CacheFirst",
            options: {
              cacheName: "lazy-assets",
              expiration: { maxEntries: 80, maxAgeSeconds: 60 * 60 * 24 * 30 },
              cacheableResponse: { statuses: [0, 200] },
            },
          },
          {
            urlPattern: new RegExp(`^${basePrefixRegex}\\/locales\\/.*\\.json$`),
            handler: "StaleWhileRevalidate",
            options: { cacheName: "locales" },
          },
          {
            urlPattern: /^https:\/\/fonts\.googleapis\.com\/.*/,
            handler: "StaleWhileRevalidate",
            options: {
              cacheName: "google-fonts-stylesheets",
            },
          },
          {
            urlPattern: /^https:\/\/fonts\.gstatic\.com\/.*/,
            handler: "CacheFirst",
            options: {
              cacheName: "google-fonts-webfonts",
              expiration: { maxEntries: 30, maxAgeSeconds: 60 * 60 * 24 * 365 },
              cacheableResponse: { statuses: [0, 200] },
            },
          },
        ],
      },
    }),
  ],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  build: {
    outDir: "../cmd/api/dist",
    emptyOutDir: true,
    chunkSizeWarningLimit: 800,
    rollupOptions: {
      output: {
        manualChunks(id) {
          const normalized = id.replace(/\\/g, "/");
          if (!normalized.includes("/node_modules/")) {
            return;
          }
          if (
            normalized.includes("/react/") ||
            normalized.includes("/react-dom/") ||
            normalized.includes("/react-router") ||
            normalized.includes("/scheduler/")
          ) {
            return "vendor-react";
          }
          if (normalized.includes("/@tanstack/")) {
            return "vendor-query";
          }
          if (normalized.includes("/pdfjs-dist/")) {
            return "vendor-pdf";
          }
          if (
            normalized.includes("/i18next") ||
            normalized.includes("/react-i18next/")
          ) {
            return "vendor-i18n";
          }
          if (
            normalized.includes("/lucide-react/") ||
            normalized.includes("/react-toastify/") ||
            normalized.includes("/zustand/")
          ) {
            return "vendor-ui";
          }
        },
      },
      onwarn(warning, warn) {
        if (
          warning.message?.includes("externalized for browser compatibility") ||
          warning.code === "MODULE_LEVEL_DIRECTIVE"
        ) {
          return;
        }
        warn(warning);
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      "/api": "http://127.0.0.1:3434",
      "/uploads": "http://127.0.0.1:3434",
      "/covers": "http://127.0.0.1:3434",
      "/storage": "http://127.0.0.1:3434",
      "/public": "http://127.0.0.1:3434",
    },
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
  },
});
