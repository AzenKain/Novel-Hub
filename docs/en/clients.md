# Client Setup Guides

NovelHub works with dedicated e-readers, comic apps, and third-party mobile or desktop clients via standard protocols. Before connecting a remote device on your LAN or over the internet, make sure **Admin → Settings → Server URL** is set to a reachable `http://` or `https://` address (never `localhost`).

| Client | Protocol / Integration | Primary Endpoint | Required Permission |
| --- | --- | --- | --- |
| **Kobo** | Kobo Sync API | `/kobo/<token>` | `kobo.sync` |
| **KOReader** | OPDS 1.2 + KOSync | `/api/opds/v1` & `/api/v1/sync/koreader` | `opds.read`, `opds.download`, `tracker.sync` |
| **Mihon / Tachiyomi** | Komga REST API (v1/v2) | `/komga` | `komga.sync`, `book.read` |
| **WebDAV Apps & OS** | WebDAV (RFC 4918) | `/webdav/` (or `/api/webdav/`) | `webdav.read`, `webdav.download` |
| **Calibre Companion** | Calibre Content Server API | `/calibre` | `library.read`, `book.read`, `book.download` |
| **VBook (Android)** | VBook Extension API | `/api/v1/vbook/plugin.json` | `book.read` (or Guest mode) |

---

## 1. Kobo E-Reader (Wi-Fi Sync)

NovelHub emulates Kobo's sync API, converts EPUB books to KePub on the fly during sync, and synchronizes reading progress two ways.

1. Open NovelHub in your browser and sign in.
2. Go to **User Profile → Devices & Sync → Kobo E-Reader Wi-Fi Sync** (`/profile?tab=devices`).
3. Copy the generated **Kobo API Endpoint URL** (`https://<your-host>/kobo/<token>`), or copy the `[FeatureSettings]` snippet shown on the card.
   > **Security note:** The URL contains your personal secret token because Kobo devices do not send an `Authorization` header. Keep it private and click **Regenerate URL** or **Revoke access** if it leaks.
4. Connect your Kobo e-reader to your computer via USB.
5. Open `.kobo/Kobo/Kobo eReader.conf` in a plain-text editor (enable hidden files on macOS/Linux).
6. Locate `[FeatureSettings]` (or create it at the bottom) and set `api_endpoint`:

```ini
[FeatureSettings]
api_endpoint=https://<your-host>/kobo/<token>
```

7. Save the file, safely eject the Kobo, and tap **Sync** over Wi-Fi.
8. **Optional — Read List sync:** Books in your Read Lists sync cleanly alongside reading position updates.

---

## 2. KOReader (OPDS Catalog + 2-Way KOSync)

KOReader uses two separate integrations: **OPDS 1.2** to browse/download books and **KOSync** to sync reading position across devices.

### Part A — Browse & Download Books (OPDS 1.2)

1. Open **User Profile → Devices & Sync → OPDS 1.2 & 2.0 Catalog Feeds** (`/profile?tab=devices`) and copy the **OPDS 1.2 Catalog Feed** URL (`https://<your-host>/api/opds/v1`).
2. In KOReader, open the top menu → tap **Search (magnifying glass)** → **OPDS catalog** → **+ Add catalog**.
3. Paste `https://<your-host>/api/opds/v1`, enter a catalog name, and sign in with your **NovelHub email** and **account password** (HTTP Basic Auth).

### Part B — Two-Way Progress Sync (KOSync)

NovelHub calculates KOReader partial MD5 hashes (`koreader_md5`) automatically at import so progress matches your exact file across devices.

1. Ensure your role has the `tracker.sync` permission.
2. In NovelHub, go to **User Profile → Devices & Sync → KOReader 2-Way Progress Sync (Kosync)**.
3. Click **Generate Sync Password** (or **Regenerate Sync Password**) to issue a dedicated sync password (kept separate from your login password).
4. In KOReader:
   - Open top menu → **Settings (gear icon)** → **Progress sync**.
   - Enable **Progress sync**, then open **Custom sync server**.
   - Enter the **Kosync Progress Sync Server URL** (`https://<your-host>/api/v1/sync/koreader`) or scan the QR code from Profile.
   - Tap **Login** (**do not** select *Register* — client-side registration at `/users/create` is intentionally disabled).
   - Enter the **KOReader Username** and **KOReader Sync Password** shown on your Profile card.
5. Tap **Push progress** / **Pull progress** (or enable automatic sync) to verify sync works.

---

## 3. Mihon / Tachiyomi (Komga Extension)

No custom APK is required. NovelHub speaks the standard Komga REST API that Mihon's official Komga extension uses, streaming pages directly from `.cbz`, `.cbr`, `.cbt`, `.cb7`, `.zip`, `.rar`, `.7z`, and PDF archives and syncing read progress two ways.

1. Verify your role has `komga.sync` and `book.read` permissions.
2. In **Mihon** (or Tachiyomi): go to **Browse → Extensions**, search for **Komga**, and install it.
3. Open **Browse → Sources → Komga → Extension Settings**:
   - **Server URL / Address:** `https://<your-host>/komga`
     > **Important:** Do **not** append `/api/v1` yourself — the Komga extension appends `/api/v1` automatically.
   - **Username:** Your NovelHub account email.
   - **Password:** Your NovelHub account password (HTTP Basic Auth; `X-API-Key: <email>:<password>` header is also accepted).
4. Save settings and browse your libraries, series, and Read Lists inside the Komga source.
5. Tracked chapters automatically push and pull read state with NovelHub via Komga's tracker endpoints (`/komga/api/v1/books/:bookId/read-progress` and `/komga/api/v1|v2/series/:seriesId/read-progress/tachiyomi`).

---

## 4. WebDAV (Moon+ Reader, KyBook 3, Foliate, Zotero & OS File Managers)

NovelHub exposes a read-only RFC 4918 WebDAV server organized by library: `/webdav/<Library Name>/<Book Title>.<ext>`.

### Endpoint & Authentication

- **Endpoint URL:** `https://<your-host>/webdav/` (copied from **User Profile → Devices & Sync → WebDAV Server**)
- **Credentials:** NovelHub email and password (HTTP Basic Auth), Bearer token, or `?token=<jwt>` query parameter.
- **Permissions:** Requires `webdav.read` to list folders and `webdav.download` to download files (or Guest access if enabled).

### Per-Client Setup

- **Moon+ Reader (Android):** Open **Net Library** → tap **Add WebDAV** → paste `https://<your-host>/webdav/` → enter your NovelHub email & password → save and browse your libraries.
- **KyBook 3 (iOS / iPadOS):** Open **Cloud / Network** → **Add Account → WebDAV** → set server `https://<your-host>/webdav/` and NovelHub credentials.
- **FBReader / Foliate / Zotero:** Add a WebDAV source/storage using `https://<your-host>/webdav/` with your NovelHub credentials.
- **macOS Finder / Linux Files:** Press `Cmd+K` (Finder) or open `+ Other Locations` (`davs://<your-host>/webdav/`) and sign in with Basic Auth.
- **Windows File Explorer:** Use `Map network drive` with `https://<your-host>/webdav/` (HTTPS is recommended because Windows WebClient blocks HTTP Basic Auth by default).

---

## 5. Calibre Companion (Calibre Content Server API)

NovelHub implements Calibre Content Server JSON endpoints (`/calibre/ajax/*`) and asset downloads (`/calibre/get/:what/:book_id`).

1. Open **User Profile → Devices & Sync → Calibre Content Server API** (`/profile?tab=devices`).
2. Note your **Content Server Base URL**: `https://<your-host>/calibre`.
3. In **Calibre Companion** (or Aldiko):
   - Open **Connect → As Calibre Content Server**.
   - Enter your server host and path pointing to `/calibre` (for example behind HTTPS reverse proxy at port `443`, or `http://<lan-ip>:3434/calibre`).
   - Enter your **NovelHub email** and **password** when prompted (supports HTTP Basic Auth, Bearer token, `?token=...`, cookies, or Guest Mode if enabled).
4. Browse categories (authors, tags, series, formats), search, and download books directly to your device.
5. *(Reverse direction — Desktop Calibre → NovelHub)*: To import an existing Calibre library (`metadata.db`) into NovelHub, copy it under `$DATA_DIR/calibre` (or set `CALIBRE_IMPORT_DIR`) and trigger **Admin → Books & Libraries → Import from Calibre** (`calibre.sync` permission).

---

## 6. VBook (Android)

NovelHub serves native VBook extensions for both text books/comics and audiobooks directly from your server.

1. Open **User Profile → Devices & Sync → VBook Plugin** (`/profile?tab=devices`).
2. Choose one or both packages to download onto your Android device:
   - **Download Novel Plugin** (`/api/v1/vbook/plugin.zip`) — eBooks and comics.
   - **Download Audio Plugin** (`/api/v1/vbook/plugin-audio.zip`) — streamed audiobooks.
3. In the **VBook** app on Android:
   - Tap the **3-dots menu (`⋮`)** → **Extension Manager / Extensions** → **Import Extension (ZIP)**.
   - Select the downloaded `plugin.zip` file.
4. *(Alternative — Registry URL / QR Code)*: Copy or scan the **VBook Plugin URL** (`https://<your-host>/api/v1/vbook/plugin.json`) shown in Profile.
5. If **Login Required** is enabled on your server, authenticate inside the extension settings using your NovelHub credentials or session cookie; public/guest-enabled libraries can be browsed right away.
