# クライアント接続ガイド (Client Setup Guides)

NovelHub は標準プロトコルを通じて、専用電子書籍リーダー、コミックビューア、および各種モバイル／デスクトップアプリと連携できます。LAN 内やインターネット越しに端末から接続する前に、**管理 → 設定 → サーバー URL (`Server URL`)** に端末から到達可能な `http://` または `https://` のベース URL が設定されていることを確認してください（`localhost` は使用不可）。

| クライアント | プロトコル / 連携 | 主なエンドポイント | 必要な権限 |
| --- | --- | --- | --- |
| **Kobo** | Kobo Sync API | `/kobo/<token>` | `kobo.sync` |
| **KOReader** | OPDS 1.2 + KOSync | `/api/opds/v1` & `/api/v1/sync/koreader` | `opds.read`, `opds.download`, `tracker.sync` |
| **Mihon / Tachiyomi** | Komga REST API (v1/v2) | `/komga` | `komga.sync`, `book.read` |
| **WebDAV クライアント / OS** | WebDAV (RFC 4918) | `/webdav/` (または `/api/webdav/`) | `webdav.read`, `webdav.download` |
| **Calibre Companion** | Calibre Content Server API | `/calibre` | `library.read`, `book.read`, `book.download` |
| **VBook (Android)** | VBook Extension API | `/api/v1/vbook/plugin.json` | `book.read` (またはゲストアクセス) |

---

## 1. Kobo 電子書籍リーダー (Wi-Fi 同期)

NovelHub は Kobo の同期 API をエミュレートし、同期時に EPUB をリアルタイムで KePub 形式へ変換しつつ、読書進捗を双方向に同期します。

1. ブラウザで NovelHub を開き、サインインします。
2. **プロフィール → デバイスと同期 → Kobo 電子書籍リーダー Wi-Fi 同期**（`/profile?tab=devices`）を開きます。
3. 生成された **Kobo API エンドポイント URL**（`https://<ホスト>/kobo/<token>`）、またはカード上の `[FeatureSettings]` 設定スニペットをコピーします。
   > **セキュリティ上の注意:** Kobo 端末は `Authorization` ヘッダーを送らないため、この URL 自体にユーザー専用のシークレットトークンが含まれます。他人と共有せず、漏洩した場合は **URL を再生成** または **アクセス権を取り消す** を実行してください。
4. USB ケーブルで Kobo をパソコンに接続します。
5. テキストエディタで `.kobo/Kobo/Kobo eReader.conf` を開きます（macOS/Linux では隠しファイルを表示してください）。
6. `[FeatureSettings]` セクション（なければ末尾に追加）に `api_endpoint` を記述します。

```ini
[FeatureSettings]
api_endpoint=https://<ホスト>/kobo/<token>
```

7. ファイルを保存して安全に USB を取り外し、Kobo 本体で Wi-Fi 接続の **同期** をタップします。
8. **任意 — 読書リスト連携:** 読書リスト（Read Lists）の書籍も読書位置の同期とあわせて利用できます。

---

## 2. KOReader (OPDS カタログ + 双方向 KOSync)

KOReader では書籍の閲覧・ダウンロード用の **OPDS 1.2** と、端末間の読書位置同期用の **KOSync** の 2 つを設定します。

### パート A — 書籍の閲覧・ダウンロード (OPDS 1.2)

1. **プロフィール → デバイスと同期 → OPDS 1.2 & 2.0 カタログフィード**（`/profile?tab=devices`）から **OPDS 1.2 カタログフィード** URL（`https://<ホスト>/api/opds/v1`）をコピーします。
2. KOReader で上部メニュー → **検索（虫眼鏡アイコン）** → **OPDS カタログ** → **+ カタログを追加** を開きます。
3. `https://<ホスト>/api/opds/v1` を貼り付け、名前を入力し、**NovelHub のメールアドレス** と **アカウントパスワード**（HTTP Basic 認証）でサインインします。

### パート B — 双方向進捗同期 (KOSync)

NovelHub はインポート時に KOReader 互換の部分 MD5 ハッシュ（`koreader_md5`）を自動計算して保存するため、端末上のファイルと正確に一致して同期されます。

1. ロールに `tracker.sync` 権限があることを確認してください。
2. NovelHub で **プロフィール → デバイスと同期 → KOReader 双方向進捗同期 (Kosync)** を開きます。
3. **同期パスワードを生成**（または **同期パスワードを再生成**）をクリックし、ログインパスワードとは独立した専用の同期パスワードを発行します。
4. KOReader 側の設定:
   - 上部メニュー → **設定（歯車アイコン）** → **進捗同期（Progress sync）** を開きます。
   - **Progress sync** を有効にし、**カスタム同期サーバー（Custom sync server）** をタップします。
   - プロフィールに表示されている **Kosync 同期サーバー URL**（`https://<ホスト>/api/v1/sync/koreader`）を入力するか、QR コードをスキャンします。
   - **ログイン（Login）** を選択します（**Register（登録）は選ばないでください** — `/users/create` 経由の端末登録は意図的に無効化されています）。
   - プロフィールカードに表示された **KOReader ユーザー名** と **同期パスワード** を入力します。
5. **進捗を送信 / 進捗を取得**（または自動同期）で同期できることを確認します。

---

## 3. Mihon / Tachiyomi (Komga 拡張)

クライアントの改造やパッチ版 APK は不要です。NovelHub は Mihon 公式の **Komga** 拡張機能が通信する Komga REST API を直接提供し、`.cbz` / `.cbr` / `.cbt` / `.cb7` / `.zip` / `.rar` / `.7z` や PDF からページを配信して既読位置を双方向同期します。

1. ロールに `komga.sync` と `book.read` 権限があることを確認してください。
2. **Mihon**（または Tachiyomi）で **ブラウズ → 拡張機能** を開き、**Komga** を検索してインストールします。
3. **ブラウズ → ソース → Komga → 拡張機能設定** を開きます:
   - **サーバー URL / アドレス:** `https://<ホスト>/komga`
     > **重要:** 末尾に `/api/v1` を自分で付けないでください — Komga 拡張が自動的に `/api/v1` を付与します。
   - **ユーザー名:** NovelHub アカウントのメールアドレス。
   - **パスワード:** NovelHub アカウントのパスワード（HTTP Basic 認証、`X-API-Key: <email>:<password>` ヘッダーも利用可）。
4. 設定を保存すると、ライブラリ、シリーズ、読書リストを Komga ソースから直接閲覧できます。
5. 閲覧したチャプターは内蔵の Komga トラッカー経由で NovelHub と双方向に自動同期されます（`/komga/api/v1/books/:bookId/read-progress` および `/komga/api/v1|v2/series/:seriesId/read-progress/tachiyomi`）。

---

## 4. WebDAV (Moon+ Reader、KyBook 3、Foliate、Zotero、OS ファイルマネージャー)

NovelHub は `/webdav/<ライブラリ名>/<書籍タイトル>.<拡張子>` 構成の読み取り専用 RFC 4918 WebDAV サーバーを提供します。

### エンドポイントと認証

- **エンドポイント URL:** `https://<ホスト>/webdav/`（**プロフィール → デバイスと同期 → WebDAV サーバー** で確認可能）
- **認証方式:** NovelHub のメールアドレスとパスワード（HTTP Basic 認証、URL エンコード済みメールも自動デコード）、Bearer トークン、または `?token=<jwt>` クエリ。
- **権限:** 一覧参照に `webdav.read`、ファイル取得に `webdav.download` が必要です（ゲストアクセス有効時はゲスト権限に従います）。

### クライアント別の接続方法

- **Moon+ Reader (Android):** **ネットライブラリ（Net Library）** → **WebDAV を追加** → `https://<ホスト>/webdav/` と NovelHub のメール・パスワードを入力。
- **KyBook 3 (iOS / iPadOS):** **Cloud / Network** → **Add Account → WebDAV** → サーバー URL `https://<ホスト>/webdav/` と認証情報を入力。
- **FBReader / Foliate / Zotero:** WebDAV ソースとして `https://<ホスト>/webdav/` と NovelHub 認証情報を追加。
- **macOS Finder / Linux:** `Cmd+K`（Finder）または「他の場所」（`davs://<ホスト>/webdav/`）で Basic 認証ログイン。
- **Windows エクスプローラー:** 「ネットワーク ドライブの割り当て」に `https://<ホスト>/webdav/` を指定（Windows の WebClient は既定で平文 HTTP の Basic 認証をブロックするため HTTPS 経由を推奨）。

---

## 5. Calibre Companion (Calibre Content Server API)

NovelHub は Calibre Content Server の JSON API（`/calibre/ajax/*`）およびファイル取得エンドポイント（`/calibre/get/:what/:book_id`）を実装しています。

1. **プロフィール → デバイスと同期 → Calibre Content Server API**（`/profile?tab=devices`）を開きます。
2. **Content Server ベース URL**（`https://<ホスト>/calibre`）を確認します。
3. **Calibre Companion**（または Aldiko）で:
   - **接続 → Calibre Content Server** を選択します。
   - `/calibre` を指すアドレスとパスを設定します（HTTPS リバースプロキシ経由のポート `443`、または LAN 内の `http://<lan-ip>:3434/calibre` など）。
   - 認証プロンプトが表示されたら **NovelHub のメールアドレス** と **パスワード** を入力します（HTTP Basic 認証、Bearer トークン、`?token=...`、セッションクッキー、有効化時のゲストモードに対応）。
4. 著者・タグ・シリーズ・形式ごとの分類閲覧、検索、端末への直接ダウンロードが可能です。
5. *(逆方向 — デスクトップ Calibre から NovelHub への取り込み)*: 既存の Calibre ライブラリ（`metadata.db`）を取り込む場合は、`$DATA_DIR/calibre`（または `CALIBRE_IMPORT_DIR`）配下に配置し、**管理 → 書籍とライブラリ → Calibre からインポート** を実行してください（`calibre.sync` 権限が必要）。

---

## 6. VBook (Android)

NovelHub は電子書籍・コミック用およびオーディオブック用の VBook 拡張パッケージをサーバーから直接配信します。

1. **プロフィール → デバイスと同期 → VBook プラグイン**（`/profile?tab=devices`）を開きます。
2. 用途に応じたプラグイン ZIP を Android 端末へダウンロードします:
   - **Novel プラグインをダウンロード**（`/api/v1/vbook/plugin.zip`）— 電子書籍・コミック用。
   - **Audio プラグインをダウンロード**（`/api/v1/vbook/plugin-audio.zip`）— オーディオブック用。
3. Android の **VBook** アプリで:
   - 右上の **3 点メニュー（⋮）** → **拡張機能管理（Extensions）** → **拡張機能をインポート（ZIP）** をタップします。
   - ダウンロードした `plugin.zip` を選択します。
4. *(代替方法 — レジストリ URL / QR コード)*: プロフィールに表示された **VBook プラグイン URL**（`https://<ホスト>/api/v1/vbook/plugin.json`）をコピーまたは QR スキャンします。
5. サーバー側で **ログイン必須** が有効な場合は、拡張機能設定から NovelHub アカウントで認証してください（Basic 認証、Bearer / `?token=`、セッションクッキー対応）。ゲスト公開時はそのまま閲覧できます。
