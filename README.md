# NovelHub

<p align="center">
  <img src="docs/assets/novelhub_demo.gif" alt="NovelHub Demo Walkthrough" width="100%" />
</p>

Self-hosted, local-first digital book, audiobook, and podcast library manager. Organize, read, and listen to your entire collection — EPUB, MOBI, PDF, audiobooks, podcasts, and more — from a single, high-performance web interface.

**Docs:** [English](docs/en/configuration.md) · [Tiếng Việt](docs/vi/configuration.md) · [日本語](docs/ja/configuration.md) · [한국어](docs/ko/configuration.md) · [简体中文](docs/zh/configuration.md) · [Client Setup Guides](docs/en/clients.md)

---

## Features

### 📖 Reading Experience

- **Universal Multi-Format Reader**: Render EPUB, KePub, MOBI, AZW, AZW3, PDF (`pdfjs-dist` with TOC, annotations/highlights, Dark/Sepia/E-Ink filters, fit-width/zoom, and password unlock), DOCX/DOCM/DOTX/DOTM, DOC, ODT/OTT/FODT, RTF, FB2, FBZ, Comic CBZ/CBR/CBT/CB7, TXT, MD, HTML, PPTX/PPT/ODP, XLSX/XLSB/XLS/ODS/SYLK, CSV/TSV, and LaTeX (`.tex`) natively
- **High-Fidelity Typography & DTP Layout**: Preserves inline styling (bold, italic, underline, strikethrough, small-caps), paragraph alignment (left, center, right, justify), multi-column responsive tables, presentation slide decks, and embedded audio/video
- **Pure 1-Bit E-Ink Mode**: High-contrast, zero-transition, flash pagination theme optimized for e-paper displays (Kindle, Kobo, Boox) and distraction-free reading across both eBooks and Audiobooks
- **Custom Themes, Fonts & CSS**: Built-in themes plus a custom theme builder (custom background, text, accent colors, and scoped CSS), custom font uploads (WOFF2/TTF/OTF or stylesheet URL), and user CSS overrides configurable from Profile or Admin Settings
- **Ambient Soundscapes**: Built-in Web Audio ambient synthesizer (`White Noise`, `Pink Noise`, `Brown Noise`, `Rain & Storm`, `Ocean Waves`) plus personal and server-wide ambient tracks with an interactive multi-layer volume mixer inside the reader
- **Inline Translation**: Instant inline text translation directly from the reader selection toolbar supporting 31 languages with automatic fallback across Google Translate, MyMemory, and Lingva
- **Enhanced Text-to-Speech (TTS)**: Multi-voice reader with speech speed control, active sentence and word highlighting, toolbar playback controls, and automatic text-scrolling synchronization
- **Configurable Text Alignment**: Select between `Original` (preserves publisher's native book CSS), `Left`, `Center`, `Right`, or `Justify`
- **Quote Card Generator**: Highlight any text passage in the reader to generate beautifully styled quote cards with cover art, author, and multiple aesthetic themes for instant sharing
- **Book Doctor & EPUB Repair Engine**: Deep structural diagnostic and auto-repair for EPUB files (deduplicates manifests, fixes missing spine refs, resolves unmanifested files, cleans broken links, repairs malformed XHTML/mimetypes, upgrades EPUB2 to EPUB3, and rebuilds TOC/NCX)
- **eBook Converter**: Built-in pure-Go converter between EPUB, KePub, MOBI, AZW, PDF, DOCX, FB2, CBZ, and TXT formats
- **PWA & Offline Reading**: Progressive Web App with browser-level IndexedDB storage for offline reading
- **Highlights & Notes**: Text selection highlights, inline annotations, and Readwise export
- **Book Archival**: Archive books to hide them from the main bookshelves without deleting files

### 🎧 Audio & Podcast Support

- **Native Audio Streaming**: Play MP3, M4A, M4B, FLAC, OGG, WAV, and AAC files natively without FFmpeg or HLS dependencies (with tag and chapter probing via `waxflow`)
- **Full-Screen Audio Player**: Distraction-free listening canvas with chapter scrubber, skip forward/back (15s), sleep timer, playback speed control, audio bookmarks, and E-ink support
- **Audiobook Merger**: Combine multiple audio tracks into a chaptered M4B audiobook natively
- **ASIN Chapter Lookup**: Automatic audiobook chapter metadata lookup via Audnexus API
- **Podcast Manager**: Subscribe to RSS XML feeds, auto-refresh feeds, and download episodes as books with full transactional database integrity

### 📱 Integrations & Sync

- **KOReader 2-Way Progress Sync (KOSync)**: Standard KOSync protocol (`/api/v1/sync/koreader`) using partial MD5 file matching (`koreader_md5`) and dedicated per-user sync keys
- **Kobo Wi-Fi Sync**: Sync library, bookmarks, Read Lists, reading progress, and on-the-fly KePub conversion over Wi-Fi
- **Mihon / Tachiyomi Sync**: Komga-compatible REST API (`/komga/api/v1` & `/v2`) for comic streaming and two-way progress sync
- **Native WebDAV Server (RFC 4918)**: Mount and browse your entire library directly from macOS Finder, Windows Explorer, Linux file managers, or third-party reader apps (Moon+ Reader, KyBook 3, FBReader, Foliate, Zotero) via `/webdav/`
- **Calibre Content Server API Emulation**: Full compatibility with Calibre ecosystem clients (Calibre Companion, Aldiko, etc.) via `/calibre/ajax/*` and `/calibre/get/:what/:book_id` with HTTP Basic Auth, Bearer token, query `?token=...`, cookie, and guest mode
- **VBook Android Integration**: Native plugin registry API (`/api/v1/vbook/plugin.json`) and downloadable ZIP bundles (`plugin.zip` for novels/comics, `plugin-audio.zip` for audiobooks)
- **OPDS 1.2 & 2.0 Server**: Server-wide OPDS catalogs (`/api/opds/v1` & `/api/opds/v2/catalog`) for KOReader, Moon+ Reader, Thorium, Cantook, Yomu, and other OPDS clients
- **Anki Flashcard Deck Export**: Export reading highlights and vocabulary directly to `.apkg` (Anki SQLite package) or `.csv` files, alongside live AnkiConnect sync
- **Tracker Scrobbling**: Two-way progress sync with AniList, MyAnimeList, and Hardcover.app
- **Readwise Export**: Direct highlights sync to Readwise (plus Markdown exports)
- **Webhooks**: Automated event delivery (`book.created`, `book.deleted`, `metadata.updated`, `reading.completed`, `job.failed`) formatted for Discord, Slack, Telegram, Email, or Generic JSON with optional HMAC-SHA256 signatures (`X-NovelHub-Signature`)
- **Send-to-Kindle**: E-mail delivery of eBooks via secure SMTP with attachment size control

### 🔍 Discovery & Organization

- **Fluid Responsive Bookshelves**: Proportional 2/3/4/5/6-column grid with touch & mouse drag-to-scroll momentum, mouse wheel horizontal translation, and page-aligned batching (LCM=60)
- **Bulk Metadata & Title Cleaner**: Batch cleaning and formatting tool for titles and authors (strip brackets/parentheses, title casing, author/title split rules, custom regex patterns, live preview, and batch apply)
- **Advanced Faceted Search**: Multi-facet filtering by authors, publishers, languages, formats, tags, series, and ratings
- **Deep Full-Text Search**: Unicode FTS5 search across all chapter contents (including reconstructed PDF sections)
- **Smart Filters & Collections**: Create rule-based dynamic shelves pinned to home or sidebar
- **Private Read Lists**: Sequenced reading lists with CBL (ComicRack) file importing
- **Fuzzy Duplicate Management**: Jaro-Winkler/Dice duplicate detection and file merging tool
- **Calibre Import**: Full library metadata import from Calibre's `metadata.db`

### 📊 Analytics & Engagement

- **Reading Analytics Dashboard**: Personal heatmaps, sessions, daily/annual goals, and library breakdowns
- **Shareable Reading Cards**: Generate and export customizable social reading achievement cards (period, aspect ratio, themes like Aurora, Cyberpunk, Sepia, E-ink) with reading stats and GitHub-style heatmaps
- **Estimated Reading Time (ETA)**: Accurate reading speed calculations per book
- **Book Reviews & Ratings**: User-written reviews, stars, and shareable public links

### 🔒 Security & Access

- **Replay-Protected TOTP**: Two-factor authentication with counter tracking, concurrency locking, and replay window validation
- **CSRF Protection**: Hardened CSRF token validation with automatic client-side sync and exemptions for tokenized mobile/sync APIs
- **OAuth2, OIDC & Reverse Proxy Auth**: Authenticate via external identity providers (Google, GitHub, Discord, Keycloak, etc.) or trusted proxy headers (`X-Forwarded-User`, `Remote-User`)
- **PIN-Protected Kids Mode**: Toggle visibility of mature books based on G/PG/R/R18 ratings
- **Magic Code Login**: 6-digit passwordless login for e-readers and smart devices
- **Granular RBAC**: Role-based access control with 47 precise permissions
- **SSRF & Path Traversal Prevention**: Socket-level network and file path hardening

### ⚙️ Operations & Architecture

- **Single Binary Deployment**: Frontend and SQLite schema/migrations compiled into a single binary
- **Versioned Migrations & Pre-Migration Snapshots**: Locked baseline schema (`db/schema.lock.json`), append-only versioned migrations (`db/migrations/`), integrity verification, and automatic SQLite online backups prior to applying migrations
- **Zero-Downtime Backups**: SQLite online snapshots and staged integrity-verified restores
- **Audit Logs**: Queryable administrative audit log (`Admin → Operations → Audit Logs`) tracking user, role, settings, backup, bulk book, and 2FA mutations with 90-day retention pruning
- **Job Scheduler & Maintenance**: Queue engine with cron-like task schedulers (batch EPUB repair, orphaned upload GC, library inbox scanner, background metadata enrichment, audit pruning)
- **Admin System Logs**: Live tail log viewer with rotating log files
- **First-Run Setup Wizard**: Intuitive administrator setup and logo/favicon cropper
- **Multi-Language UI**: i18n support for 16 languages

---

## Quick Start

### Docker

```bash
cp .env.example .env
openssl rand -hex 32   # three times — one per secret in .env
docker compose up -d
```

### Run Locally

```bash
cp .env.example .env
make run
```

Open `http://127.0.0.1:3434`. The Setup Wizard (`/setup`) runs on first launch
and creates the root administrator.

Behind a reverse proxy, add `TRUST_PROXY=true` to `.env` and forward
`X-Forwarded-For` and `X-Forwarded-Proto` — see
[Reverse Proxy](docs/en/reverse-proxy.md). The compose file already defaults it to
`true`; set `TRUST_PROXY=false` if you publish the port straight to the internet
with no proxy in front, or clients can forge those headers.

---

## Development

```bash
# Full-stack dev (Go API on :3434 + Vite HMR on :5173)
make dev

# Or run each side individually
make api-dev
make web-dev
```

### Make Targets

| Target         | Description                                                            |
| -------------- | ---------------------------------------------------------------------- |
| `make dev`     | Start Go API (:3434) and Vite frontend (:5173) dev servers concurrently |
| `make api-dev` | Start Go backend API dev server only                                   |
| `make web-dev` | Start Vite frontend dev server only                                    |
| `make run`     | Build frontend with Bun and start Go server serving embedded assets    |
| `make build`   | Build frontend assets and compile standalone binary                    |
| `make test`    | Run all Go (`test-go`) and frontend Vitest (`test-web`) tests          |
| `make sqlc`    | Regenerate SQLC database models                                        |
| `make vet`     | Run `go vet` static analysis                                           |
| `make format`  | Format Go and frontend source files                                    |
| `make check`   | Run full verification (`sqlc`, `vet`, `web-typecheck`, `test`, `build`) |

---

## Project Structure

```
novelhub/
├── AGENTS.md            # Architecture rules for AI coding agents
├── cmd/api/             # Application entry point & embedded web UI
├── internal/
│   ├── controllers/     # Fiber v3 HTTP handlers & DTO validation
│   ├── dtos/            # Request / Response payload definitions
│   ├── gen/sqlc/        # Type-safe generated database code
│   ├── middlewares/     # JWT auth, RBAC permissions, rate limit, body limit
│   ├── models/          # Domain entities (FromSqlc / ToResponse helpers)
│   ├── repositories/    # Persistence layer with RAM Cache-by-IDs pattern
│   ├── routes/          # Route registration & per-route middleware wiring
│   └── services/        # Domain business logic & multi-format parsers
├── pkg/
│   ├── anki/            # Anki .apkg deck & CSV export generator
│   ├── apperrors/       # Application error definitions
│   ├── cache/           # In-memory RAM cache (`theine-go`) & key builders
│   ├── calibre/         # Calibre metadata.db import engine
│   ├── config/          # Environment variable access with defaults
│   ├── constants/       # Cache keys, TTLs, limits, permission constants
│   ├── convert/         # ID parsing, null conversion & cursor helpers
│   ├── crypto/          # AES-256-GCM encryption for stored credentials
│   ├── database/        # SQLite pragmas, locked baseline, versioned migrations & snapshots
│   ├── deckdoc/         # Pure-Go PPTX/PPT/ODP slide-scene parser & SVG generator
│   ├── ebookconv/       # Pure-Go eBook converter & Kobo KePub streaming
│   ├── ebookparse/      # Format parser engines (EPUB, MOBI, PDF, FB2, TeX, etc.)
│   ├── griddoc/         # Pure-Go XLSX/XLSB/XLS/ODS/CSV/SYLK spreadsheet parser
│   ├── jsonx/           # High-performance JSON engine (sonic with std fallback)
│   ├── kobo/            # Kobo sync protocol types & constants
│   ├── kosync/          # KOReader partial MD5 hashing & sync helpers
│   ├── localfs/         # Path traversal prevention using SafeJoin & filepath.Rel
│   ├── logging/         # Structured logging with file rotation
│   ├── mailer/          # SMTP delivery with STARTTLS / implicit TLS
│   ├── netx/            # SSRF-safe HTTP client with IP validation
│   ├── oauth/           # OAuth2 / OIDC identity provider helpers
│   ├── opds/            # OPDS 1.2 / 2.0 feed types
│   ├── pdfdoc/          # Pure-Go PDF parser (COS/XRef, crypt R2–R6, CMap, layout, cover)
│   ├── systemgate/      # Startup gating for staged database restores
│   ├── totp/            # TOTP two-factor authentication
│   ├── validator/       # DTO struct validation engine
│   ├── waxflow/         # Native audio container & metadata/chapter probe
│   ├── webdav/          # RFC 4918 WebDAV XML & path helpers
│   ├── worddoc/         # Pure-Go DOCX/DOC/ODT/RTF parser & semantic HTML renderer
│   └── worker/          # Bounded background worker pool
├── db/
│   ├── embed.go         # //go:embed schema/*.sql migrations/*.sql schema.lock.json
│   ├── migrations/      # Append-only versioned SQL migrations
│   ├── query/           # Type-safe SQLC query definitions (explicit column projections)
│   ├── schema/          # Locked baseline SQLite schema
│   └── schema.lock.json # Baseline schema integrity lockfile
└── web/                 # React 19 + Vite + TailwindCSS + DaisyUI (Bun)
    ├── public/locales/  # i18n translation datasets (en, vi, ja, ko, zh-CN, zh-TW, es, fr, de, pt, ru, ar, hi, id, th, it)
    └── src/             # Components, Pages, Hooks, Services, Stores (Zustand)
```

Baseline tables live in `db/schema/` and are locked via `db/schema.lock.json`; schema
changes are delivered as append-only versioned migrations in `db/migrations/`. Both are
embedded in the binary via `db/embed.go`, and before applying new migrations on an
existing database, NovelHub automatically takes a consistent online SQLite backup under
`DATA_DIR/backups/pre-migrations/`.

---

## Configuration

Four environment variables matter — three secrets and one proxy setting.
Everything else auto-tunes or is configured in the admin UI.

```bash
cp .env.example .env
openssl rand -hex 32   # run three times, one per secret
```

| Variable             | Description                                                                                                                                            |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `JWT_SECRET`         | **Required.** Signs access tokens                                                                                                                      |
| `JWT_REFRESH_SECRET` | **Required.** Signs refresh tokens                                                                                                                     |
| `DB_ENCRYPTION_KEY`  | **Required.** Encrypts tracker/OAuth secrets, TOTP secrets, KOReader sync keys, and the SMTP password in the database                |
| `TRUST_PROXY`        | `false` when run directly, `true`, or a list of proxy IPs/CIDRs. Set when behind nginx/Caddy/Cloudflare. The Docker compose file defaults it to `true` |

Site identity, server URL, registration, guest access, permissions, SMTP,
trackers, webhooks, upload limits and rate limits are all set in the setup wizard and admin
Settings — not in `.env`.

Full reference: **[Configuration](docs/en/configuration.md)** ·
**[Deployment](docs/en/deployment.md)** ·
**[Reverse Proxy](docs/en/reverse-proxy.md)** ·
**[Client Setup Guides](docs/en/clients.md)**

Other languages:
[Tiếng Việt](docs/vi/configuration.md) ([Client](docs/vi/clients.md)) ·
[日本語](docs/ja/configuration.md) ([Client](docs/ja/clients.md)) ·
[한국어](docs/ko/configuration.md) ([Client](docs/ko/clients.md)) ·
[简体中文](docs/zh/configuration.md) ([Client](docs/zh/clients.md))

---

## Client Setup Guides

Set **Admin → Settings → Server URL** to a network-reachable `http://` or `https://` URL before connecting remote devices. Detailed walkthroughs are available in **[Client Setup Guides](docs/en/clients.md)**.

- **Kobo (Wi-Fi Sync):** Open **User Profile → Devices & Sync → Kobo E-Reader Wi-Fi Sync**, copy your generated URL (`https://<host>/kobo/<token>`), connect Kobo over USB, set `[FeatureSettings] api_endpoint=...` inside `.kobo/Kobo/Kobo eReader.conf`, eject, and tap **Sync** (`kobo.sync` permission).
- **KOReader (OPDS + KOSync):** Add `https://<host>/api/opds/v1` under **OPDS catalog** with your NovelHub email & password; then enable **Progress sync → Custom sync server** at `https://<host>/api/v1/sync/koreader` and choose **Login** using the **KOReader Username** and generated **Sync Password** from **Profile → Devices & Sync** (`tracker.sync` permission).
- **Mihon / Tachiyomi:** Install the official **Komga** extension, set the server address to `https://<host>/komga` (do not append `/api/v1`), and sign in with your NovelHub email & password (`komga.sync` permission).
- **WebDAV (Moon+ Reader, KyBook 3, Foliate, Finder, Explorer):** Connect to `https://<host>/webdav/` with HTTP Basic Auth (NovelHub email & password), Bearer token, or `?token=<jwt>` (`webdav.read` + `webdav.download` permissions).
- **Calibre Companion:** Connect via **Calibre Content Server** using `https://<host>/calibre` and your NovelHub credentials (Basic Auth, Bearer token, `?token=...`, or Guest mode if enabled).
- **VBook (Android):** From **Profile → Devices & Sync → VBook Plugin**, download `plugin.zip` (books/comics) or `plugin-audio.zip` (audiobooks) and import via VBook's **⋮ → Extension Manager**, or scan the QR code for `/api/v1/vbook/plugin.json`.

---

## Supported Formats

| Format                    | Extensions                                                                                | Reader                    | Metadata         | Typography & Formatting                            | Cover                     |
| ------------------------- | ----------------------------------------------------------------------------------------- | ------------------------- | ---------------- | -------------------------------------------------- | ------------------------- |
| **EPUB / KePub**          | `.epub`, `.kepub.epub`                                                                    | ✅ HTML                   | ✅ Full          | Bold, Italic, Tables, Figures, Images, Audio/Video | ✅ Embedded / Auto SVG    |
| **MOBI / AZW / AZW3**     | `.mobi`, `.azw`, `.azw3`, `.amz`                                                          | ✅ HTML                   | ✅ EXTH          | Bold, Italic, Caps, Tables, Images                 | ✅ EXTH / Auto SVG        |
| **Microsoft Word**        | `.docx`, `.docm`, `.dotx`, `.dotm`, `.doc`                                                | ✅ HTML                   | ✅ Full          | Bold, Italic, Underline, Alignment, Images         | ✅ Embedded / Auto SVG    |
| **OpenDocument Text**     | `.odt`, `.ott`, `.fodt`                                                                   | ✅ HTML                   | ✅ Full          | Bold, Italic, Underline, Alignment, Images         | ✅ Embedded / Auto SVG    |
| **Rich Text Format**      | `.rtf`                                                                                    | ✅ HTML                   | ✅ Full          | Bold, Italic, Underline, Alignment                 | ✅ Embedded / Auto SVG    |
| **FictionBook**           | `.fb2`, `.fbz`                                                                            | ✅ HTML                   | ✅ Full          | Bold, Italic, Figures, Images, TOC                 | ✅ Embedded / Auto SVG    |
| **Presentations**         | `.pptx`, `.pptm`, `.potx`, `.potm`, `.ppsx`, `.ppsm`, `.ppt`, `.pot`, `.pps`, `.odp`, `.otp`, `.fodp` | ✅ Slide Deck             | ✅ Full          | Multi-Slide, Bold, Alignment, Images, Media        | ✅ Thumbnail / Slide SVG  |
| **Spreadsheets**          | `.xlsx`, `.xlsm`, `.xltx`, `.xltm`, `.xlsb`, `.xls`, `.xlt`, `.ods`, `.ots`, `.fods`, `.slk`, `.sylk` | ✅ Table View             | ✅ Full          | Responsive Tables, Sheet Tabs, Charts, Formulas    | ✅ Sheet / Auto SVG       |
| **Tabular Data**          | `.csv`, `.tsv`, `.tab`                                                                    | ✅ Table View             | ✅ Full          | Responsive Tables, Delimiter Detection             | ✅ Auto SVG               |
| **LaTeX / TeX**           | `.tex`, `.latex`, `.ltx`                                                                  | ✅ HTML                   | ✅ Full          | Headings, Math, Figures, Images                    | ✅ Local Img / Auto SVG   |
| **PDF**                   | `.pdf`                                                                                    | ✅ Native PDF (`pdfjs`)   | ✅ Info/XMP/FTS5 | Vector Render, TOC, Highlights, Dark/Sepia/E-Ink   | ✅ Extracted / Auto SVG   |
| **Audiobooks**            | `.mp3`, `.m4a`, `.m4b`, `.flac`, `.ogg`, `.wav`, `.aac`                                   | ✅ Audio Stream           | ✅ ID3 / Waxflow | Native Player, Chapters, Track Playback            | ✅ Tag / Auto SVG         |
| **Comics / Manga**        | `.cbz`, `.cbr`, `.cbt`, `.cb7`                                                            | ✅ Comic Viewer           | ✅ ComicInfo/XML | Double Page, RTL Manga Mode, Webtoon               | ✅ First / Front Cover    |
| **HTML Documents**        | `.html`, `.htm`                                                                           | ✅ HTML                   | ⚠️ Basic         | Full HTML/CSS formatting, Charset Detection        | ✅ Local Img / Auto SVG   |
| **Archived Books**        | `.zip`, `.rar`, `.7z`, `.fbz`                                                             | ✅ Auto Detect            | ⚠️ Delegated     | Archive unpacking and comic gallery fallback       | ✅ Wrapped / First Page   |
| **Plain Text / Markdown** | `.txt`, `.md`, `.markdown`                                                                | ✅ HTML                   | ⚠️ Frontmatter   | Headings, Code Blocks, Lists                       | ✅ Local Img / Auto SVG   |

---

## License

MIT
