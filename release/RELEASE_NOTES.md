# NovelHub v1.1.0

## What's New

### Pure-Go Document Engines & Dedicated Readers

- **PDF Engine & Reader (`pdfdoc` + `pdfjs-dist`)**: Added a pure-Go PDF parsing engine alongside an integrated `pdfjs-dist` viewer and a standalone concurrent-safe JBIG2 decoder (`pkg/jbig2`), with blank/inline cover filtering and hardened XRef/CCITT/TIFF/ASCII85/crypt DoS budgets.
- **Word Document Engine (`worddoc` + `WordReader`)**: Added full support for DOCX, DOC binary, ODT, and RTF documents with dedicated `WordReader` rendering, improved list/table/math/codepage fidelity, and synchronized TTS auto-scroll and active sentence highlighting.
- **Presentation Engine (`deckdoc` + `DeckReader`)**: Added PPTX/PPT/ODP parsing and slide-virtualized deck reading with support for group transforms, shapes/custom geometry, tables, gradients, charts, and theme color resolution.
- **Spreadsheet Engine (`griddoc` + `GridReader`)**: Added XLSX/XLS/XLSB/ODS/CSV/SYLK formula evaluation and grid rendering featuring horizontal virtualization, freeze/carry rows, cross-sheet navigation, interactive AutoFilter, and area/scatter/pie charts.
- **Unified Fallback SVG Covers**: Unified document preview and dark-studio audio SVG covers across `pdfdoc`, `worddoc`, `deckdoc`, `griddoc`, and audiobook adapters via shared `pkg/ebookparse/defaultcover` primitives.

### Social, Library & Reader Experience

- **Read-Along & Shared Book Clubs**: Added synchronized Read-Along playback/highlighting across book clubs, shared highlights, club member roles, and visibility controls.
- **Requests Wishlist**: Added a user book request and admin fulfillment workflow (`book_requests`) across backend APIs and UI.
- **Audio & `waxflow` Upgrade**: Ported upstream `waxflow` codecs and containers (HE-AAC v1/v2, APE, WavPack, Musepack, WMA/Pro/Lossless/Voice, G.711, ADPCM) with progressive MP4/m3u8 support and context-aware audiobook probing.
- **Modularized Reader Workspace & UI Interactions**: Refactored `ReaderWorkspace` into focused hooks/sub-components, improved `BookCard` click delegation and hover states, and refined `HorizontalBookShelf` drag thresholds and mobile edge tooltips.

### Ebook Parsing, Conversion & Sync Protocols

- **`ebookparse` & `ebookconv` Hardening**: Merged `pkg/kepub` into `pkg/ebookconv`, renamed `bookparser` to `ebookparse`, and strengthened KF8/Huff MOBI, EPUB3 nav, FB2, TeX, archive traversal limits, and atomic conversion job tracking.
- **KOReader Sync Standardization**: Standardized `kosync` protocol handling and added `koreader_md5` schema backfill migration.
- **Real-Time Inbox Watcher (`fsnotify`) & Windows Compatibility**: Added `fsnotify`-based library inbox monitoring, plus Windows volume path fixes for `fasthttp` downloads/streaming and dropdown path selectors.

### Deployment, Database & Infrastructure

- **Subpath Hosting (`BASE_PATH`)**: Added end-to-end runtime `BASE_PATH` rewriting for API routes, reader assets, OPDS/Kobo URLs, and embedded frontend bundles/manifests.
- **Database Schema Lock & Safe Migrations**: Locked baseline SQLite schema checksums, introduced versioned migrations, and added automatic pre-migration SQLite snapshots with safety rollback checks.
- **Cross-Platform System Memory Introspection (`pkg/sysmem`)**: Unified host/container RAM detection across Windows (`GlobalMemoryStatusEx`), macOS (`hw.memsize` via `unix.SysctlUint64`), and Linux (walking `/proc/self/cgroup` v1/v2 hierarchies up to mount roots with `syscall.Sysinfo` fallback) to auto-size `RamCache`, `ByteCache`, and SQLite buffers accurately across distros and containers.

### Performance, Code Quality & Documentation

- **Backend Hot-Path & Cache Optimizations**: Cached lazy JWT handlers and pre-parsed proxy auth CIDRs/IPs, throttled Kobo/KoSync credential touches, added single-pass `DelByPatterns`, batched repository `MGet`/`Del` lookups with `singleflight` protection, eliminated service N+1 queries, optimized duplicate-title matching, hoisted parser regexes, and removed confirmed unused Go code reported by `gopls`.
- **Frontend Performance & Strict Lint**: Added route/reader/modal `React.lazy` code-splitting and Vite `manualChunks`, tightened Lighthouse Performance/A11y/SEO metrics, synchronized i18n keys across all 16 locales, and enforced strict `tsc` (`noUnusedLocals`/`noUnusedParameters`) + `oxlint` checks.
- **Docs & Dev Tooling**: Updated multi-language documentation and client setup guides, and aligned `Makefile` targets for full-stack development.

---

## How to Update

### Docker Compose Update

To upgrade your existing NovelHub instance to **v1.1.0**, run the following commands in the directory containing your `docker-compose.yml`:

```bash
# 1. Pull the latest image
docker compose pull

# 2. Recreate the container with zero data loss
docker compose up -d

# 3. (Optional) Remove old dangling images
docker image prune -f
```

### Docker CLI / Standalone Container Update

```bash
# 1. Pull latest image
docker pull azenkain/novel-hub:latest

# 2. Stop and remove the old container
docker stop novelhub
docker rm novelhub

# 3. Start the new container with your existing volume
docker run -d \
  --name novelhub \
  --restart unless-stopped \
  -p 3434:3434 \
  -e JWT_SECRET=your_jwt_secret \
  -e JWT_REFRESH_SECRET=your_jwt_refresh_secret \
  -e DB_ENCRYPTION_KEY=your_db_key \
  -e TRUST_PROXY=true \
  -v $(pwd)/data:/data \
  azenkain/novel-hub:latest
```

### Standalone Native Binary Update

1. Download the new executable (`v1.1.0`) matching your OS/Arch from the **Assets** section.
2. Stop the running NovelHub service/process.
3. Replace the executable with the new binary.
4. Restart NovelHub (database migrations and automatic pre-migration snapshots run automatically).

---

## Verification & Checksums

All release binaries are accompanied by a `checksums.txt` file containing SHA-256 hashes in the Assets section.
