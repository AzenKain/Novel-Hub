# NovelHub

<p align="center">
  <img src="docs/assets/novelhub_demo.gif" alt="NovelHub Demo Walkthrough" width="100%" />
</p>

Self-hosted, local-first digital book, audiobook, and podcast library manager. Organize, read, and listen to your entire collection — EPUB, MOBI, PDF, audiobooks, podcasts, and more — from a single, high-performance web interface.

**Docs:** [English](docs/en/configuration.md) · [Tiếng Việt](docs/vi/configuration.md) · [日本語](docs/ja/configuration.md) · [한국어](docs/ko/configuration.md) · [简体中文](docs/zh/configuration.md)

---

## Features

### 📖 Reading Experience

- **Universal Multi-Format Reader**: Render EPUB, KePub, MOBI, AZW, AZW3, PDF, DOCX, DOC, ODT, RTF, FB2, FBZ, Comic CBZ/CBR/CBT/CB7, TXT, MD, HTML, PPTX, PPT, ODP, XLSX, XLS, ODS, CSV, TSV, and LaTeX (`.tex`) natively
- **High-Fidelity Typography & DTP Layout**: Preserves inline styling (bold, italic, underline, strikethrough, small-caps), paragraph alignment (left, center, right, justify), multi-column responsive tables, presentation slide decks, and embedded audio/video
- **Pure 1-Bit E-Ink Mode**: High-contrast, zero-transition, flash pagination theme optimized for e-paper displays (Kindle, Kobo, Boox) and distraction-free reading across both eBooks and Audiobooks
- **Enhanced Text-to-Speech (TTS)**: Multi-voice reader with speech speed control, active sentence and word highlighting, toolbar playback controls, and automatic text-scrolling synchronization
- **Configurable Text Alignment**: Select between `Original` (preserves publisher's native book CSS), `Left`, `Center`, `Right`, or `Justify`
- **Quote Card Generator**: Highlight any text passage in the reader to generate beautifully styled quote cards with cover art, author, and multiple aesthetic themes for instant sharing
- **Book Doctor & EPUB Repair Engine**: Deep structural diagnostic and auto-repair for EPUB files (deduplicates manifests, fixes missing spine refs, resolves unmanifested files, cleans broken links, repairs malformed XHTML/mimetypes, upgrades EPUB2 to EPUB3, and rebuilds TOC/NCX)
- **eBook Converter**: Built-in pure-Go converter between EPUB, MOBI, KePub, PDF, DOCX, FB2, CBZ, TXT formats
- **PWA & Offline Reading**: Progressive Web App with browser-level IndexedDB storage for offline reading
- **Custom CSS & Fonts**: Support for user-defined CSS styles and custom font file uploads
- **Highlights & Notes**: Text selection highlights, inline annotations, and Readwise export
- **Book Archival**: Archive books to hide them from the main bookshelves without deleting files

### 🎧 Audio & Podcast Support

- **Native Audio Streaming**: Play MP3, M4A, M4B, and FLAC files without FFmpeg or HLS dependencies
- **Full-Screen Audio Player**: Distraction-free listening canvas with chapter scrubber, skip forward/back (15s), sleep timer, playback speed control, audio bookmarks, and E-ink support
- **Audiobook Merger**: Combine multiple audio tracks into a chaptered M4B audiobook natively
- **ASIN Chapter Lookup**: Automatic audiobook chapter metadata lookup via Audnexus API
- **Podcast Manager**: Subscribe to RSS XML feeds, auto-refresh feeds, and download episodes as books with full transactional database integrity

### 📱 Integrations & Sync

- **Calibre Content Server API Emulation**: Full compatibility with Calibre ecosystem clients (Calibre Companion, Aldiko, etc.) via `/calibre/ajax/*` and `/calibre/get/:what/:book_id` with HTTP Basic Auth, Bearer token, query `?token=...`, cookie, and guest mode
- **Native WebDAV Server (RFC 4918)**: Mount and browse your entire library directly from macOS Finder, Windows Explorer, Linux file managers, or third-party reader apps (Moon+ Reader, KyBook 3, FBReader, Foliate, Zotero) via `/webdav`
- **Anki Flashcard Deck Export**: Export reading highlights and vocabulary directly to `.apkg` (Anki SQLite package) or `.csv` files, alongside live AnkiConnect sync
- **Kobo Wi-Fi Sync**: Sync library, bookmarks, reading progress, and KePub conversion over Wi-Fi
- **Mihon / Tachiyomi Sync**: Komga-compatible REST API for comic reading progress sync
- **VBook Android Integration**: Built-in plugin registry API and downloadable ZIP package for VBook
- **OPDS 1.2 & 2.0 Server**: Server-wide OPDS catalogs for KOReader, Moon+ Reader, Thorium, etc.
- **Tracker Scrobbling**: Two-way progress sync with AniList, MyAnimeList, and Hardcover.app
- **Readwise Export**: Direct highlights sync to Readwise (plus Markdown exports)
- **Send-to-Kindle**: E-mail delivery of eBooks via secure SMTP with attachment size control

### 🔍 Discovery & Organization

- **Fluid Responsive Bookshelves**: Proportional 2/3/4/5/6-column grid with touch & mouse drag-to-scroll momentum, mouse wheel horizontal translation, and page-aligned batching (LCM=60)
- **Bulk Metadata & Title Cleaner**: Batch cleaning and formatting tool for titles and authors (strip brackets/parentheses, title casing, author/title split rules, custom regex patterns, live preview, and batch apply)
- **Advanced Faceted Search**: Multi-facet filtering by authors, publishers, languages, formats, tags, series, and ratings
- **Deep Full-Text Search**: Unicode FTS5 search across all chapter contents of all books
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
- **OAuth2 & OIDC Support**: Authenticate using external identity providers (Google, GitHub, Keycloak, Authelia, etc.)
- **PIN-Protected Kids Mode**: Toggle visibility of mature books based on G/PG/R/R18 ratings
- **Magic Code Login**: 6-digit passwordless login for e-readers and smart devices
- **Granular RBAC**: Role-based access control with 39 precise permissions
- **SSRF & Path Traversal Prevention**: Socket-level network and file path hardening

### ⚙️ Operations & Architecture

- **Single Binary Deployment**: Frontend and SQLite WAL schema compiled into a single file
- **Zero-Downtime Backups**: SQLite online snapshots and staged integrity-verified restores
- **Job Scheduler & Maintenance**: Queue engine with cron-like task schedulers (batch EPUB repair, orphaned upload GC, library inbox scanner, background metadata enrichment)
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
# Frontend dev (port 5173 with Bun)
cd web && bun install && bun run dev

# Backend dev
go run ./cmd/api
```

### Make Targets

| Target       | Description                                                 |
| ------------ | ----------------------------------------------------------- |
| `make run`   | Build frontend with Bun and start Go server                 |
| `make test`  | Run all Go unit tests                                       |
| `make sqlc`  | Regenerate SQLC database models                             |
| `make check` | Run full verification (sqlc + tests + web-build + go build) |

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
│   ├── apperrors/       # Application error definitions
│   ├── cache/           # In-memory RAM cache (`theine-go`) & key builders
│   ├── calibre/         # Calibre metadata.db import engine
│   ├── config/          # Environment variable access with defaults
│   ├── constants/       # Cache keys, TTLs, limits, permission constants
│   ├── convert/         # ID parsing, null conversion & cursor helpers
│   ├── crypto/          # AES-256-GCM encryption for stored credentials
│   ├── database/        # SQLite pragmas, schema apply & TxManager
│   ├── ebookconv/       # Pure-Go eBook converter & Kobo KePub streaming
│   ├── ebookparse/      # Format parser engines (EPUB, MOBI, PDF, FB2, etc.)
│   ├── jsonx/           # High-performance JSON engine (sonic with std fallback)
│   ├── kobo/            # Kobo sync protocol types & constants
│   ├── localfs/         # Path traversal prevention using SafeJoin & filepath.Rel
│   ├── logging/         # Structured logging with file rotation
│   ├── mailer/          # SMTP delivery with STARTTLS / implicit TLS
│   ├── netx/            # SSRF-safe HTTP client with IP validation
│   ├── opds/            # OPDS 1.2 / 2.0 feed types
│   ├── systemgate/      # Startup gating for staged database restores
│   ├── totp/            # TOTP two-factor authentication
│   ├── validator/       # DTO struct validation engine
│   └── worker/          # Bounded background worker pool
├── db/
│   ├── embed.go         # //go:embed schema/*.sql — schema ships in the binary
│   ├── schema/          # SQLite schema, applied on first launch
│   └── query/           # Type-safe SQLC query definitions (explicit column projections)
└── web/                 # React 19 + Vite + TailwindCSS + DaisyUI (Bun)
    ├── public/locales/  # i18n translation datasets (en, vi, ja, ko, zh-CN, zh-TW, es, fr, de, pt, ru, ar, hi, id, th, it)
    └── src/             # Components, Pages, Services, Stores (Zustand)
```

The project is not yet public, so `db/schema/` carries no migration history: schema files are
edited in place and the database is recreated. Because the schema is embedded at compile time,
a missing schema file is a build error rather than a runtime failure on someone else's machine.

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
| `DB_ENCRYPTION_KEY`  | **Required.** Encrypts tracker tokens, TOTP secrets and the SMTP password stored in the database                                                       |
| `TRUST_PROXY`        | `false` when run directly, `true`, or a list of proxy IPs/CIDRs. Set when behind nginx/Caddy/Cloudflare. The Docker compose file defaults it to `true` |

Site identity, server URL, registration, guest access, permissions, SMTP,
trackers, upload limits and rate limits are all set in the setup wizard and admin
Settings — not in `.env`.

Full reference: **[Configuration](docs/en/configuration.md)** ·
**[Deployment](docs/en/deployment.md)** ·
**[Reverse Proxy](docs/en/reverse-proxy.md)**

Other languages: [Tiếng Việt](docs/vi/configuration.md) ·
[日本語](docs/ja/configuration.md) ·
[한국어](docs/ko/configuration.md) ·
[简体中文](docs/zh/configuration.md)

---

## Supported Formats

| Format                    | Extensions                       | Reader          | Metadata    | Typography & Formatting                            | Cover         |
| ------------------------- | -------------------------------- | --------------- | ----------- | -------------------------------------------------- | ------------- |
| **EPUB / KePub**          | `.epub`, `.kepub.epub`           | ✅ HTML         | ✅ Full     | Bold, Italic, Tables, Figures, Images, Audio/Video | ✅ Full       |
| **MOBI / AZW / AZW3**     | `.mobi`, `.azw`, `.azw3`, `.amz` | ✅ HTML         | ✅ EXTH     | Bold, Italic, Caps, Tables, Images                 | ✅ EXTH       |
| **Microsoft Word**        | `.docx`, `.doc`                  | ✅ HTML         | ✅ Full     | Bold, Italic, Underline, Alignment, Images         | ✅ Full       |
| **OpenDocument Text**     | `.odt`                           | ✅ HTML         | ✅ Full     | Bold, Italic, Underline, Alignment, Images         | ✅ Full       |
| **Rich Text Format**      | `.rtf`                           | ✅ HTML         | ✅ Full     | Bold, Italic, Underline, Alignment                 | ✅ Full       |
| **FictionBook**           | `.fb2`, `.fbz`                   | ✅ HTML         | ✅ Full     | Bold, Italic, Figures, Images, TOC                 | ✅ Full       |
| **Presentations**         | `.pptx`, `.ppt`, `.odp`          | ✅ Slide Deck   | ✅ Full     | Multi-Slide, Bold, Alignment, Images, Media        | ✅ Full       |
| **Spreadsheets**          | `.xlsx`, `.xls`, `.ods`          | ✅ Table View   | ✅ Full     | Responsive Tables, Sheet Tabs, ODS Thumbnails      | ✅ Full       |
| **Tabular Data**          | `.csv`, `.tsv`                   | ✅ Table View   | ✅ Full     | Responsive Tables, Delimiter Detection             | ✅ Auto SVG   |
| **LaTeX / TeX**           | `.tex`, `.latex`, `.ltx`         | ✅ HTML         | ✅ Full     | Headings, Math, Figures, Images                    | ✅ Auto SVG   |
| **PDF**                   | `.pdf`                           | ✅ Native PDF   | ⚠️ Basic    | Vector PDF Render                                  | ❌            |
| **Audiobooks**            | `.mp3`, `.m4a`, `.m4b`, `.flac`  | ✅ Audio Stream | ✅ Full ID3 | Native Player, Chapters, Track Playback            | ✅ Tag / SVG  |
| **Comics / Manga**        | `.cbz`, `.cbr`, `.cbt`, `.cb7`   | ✅ Comic Viewer | ⚠️ Basic    | Double Page, RTL Manga Mode, Webtoon               | ✅ First Page |
| **HTML Documents**        | `.html`, `.htm`                  | ✅ HTML         | ⚠️ Basic    | Full HTML/CSS formatting                           | ❌            |
| **Archived Books**        | `.zip`, `.rar`, `.7z`            | ✅ Auto Detect  | ⚠️ Basic    | Archive unpacking and extraction                   | ❌            |
| **Plain Text / Markdown** | `.txt`, `.md`, `.markdown`       | ✅ HTML         | ⚠️ Basic    | Headings, Code Blocks, Lists                       | ✅ Auto SVG   |

---

## License

MIT
