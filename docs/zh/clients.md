# 客户端连接指南 (Client Setup Guides)

NovelHub 支持通过标准协议连接电子墨水屏阅读器、漫画阅读器以及各类桌面/移动端应用。在局域网或公网连接远程设备前，请先确认 **管理后台 → 设置 → 服务器 URL (`Server URL`)** 已填写设备可访问的 `http://` 或 `https://` 地址（切勿保留 `localhost`）。

| 客户端 | 协议 / 集成方式 | 主要端点 | 所需权限 |
| --- | --- | --- | --- |
| **Kobo** | Kobo Sync API | `/kobo/<token>` | `kobo.sync` |
| **KOReader** | OPDS 1.2 + KOSync | `/api/opds/v1` & `/api/v1/sync/koreader` | `opds.read`, `opds.download`, `tracker.sync` |
| **Mihon / Tachiyomi** | Komga REST API (v1/v2) | `/komga` | `komga.sync`, `book.read` |
| **WebDAV 应用与系统** | WebDAV (RFC 4918) | `/webdav/`（或 `/api/webdav/`） | `webdav.read`, `webdav.download` |
| **Calibre Companion** | Calibre Content Server API | `/calibre` | `library.read`, `book.read`, `book.download` |
| **VBook (Android)** | VBook Extension API | `/api/v1/vbook/plugin.json` | `book.read`（或访客模式） |

---

## 1. Kobo 电子书阅读器 (Wi-Fi 同步)

NovelHub 模拟 Kobo 官方同步 API，可在同步过程中实时将 EPUB 转换为 KePub，并实现阅读进度双向同步。

1. 在浏览器中打开并登录 NovelHub。
2. 前往 **个人资料 → 设备与同步 → Kobo E-Reader Wi-Fi 同步**（`/profile?tab=devices`）。
3. 复制生成的 **Kobo API 端点 URL**（`https://<你的主机>/kobo/<token>`），或直接复制卡片中展示的 `[FeatureSettings]` 配置片段。
   > **安全提醒：** Kobo 设备不会发送 `Authorization` 请求头，因此该 URL 本身即包含你的个人密钥令牌。请妥善保管；如发生泄露，请及时点击 **重新生成 URL** 或 **撤销访问**。
4. 使用 USB 数据线将 Kobo 阅读器连接至电脑。
5. 用纯文本编辑器打开 `.kobo/Kobo/Kobo eReader.conf`（在 macOS/Linux 上需开启显示隐藏文件）。
6. 找到 `[FeatureSettings]` 区块（若没有则添加到文件末尾），设置 `api_endpoint`：

```ini
[FeatureSettings]
api_endpoint=https://<你的主机>/kobo/<token>
```

7. 保存文件并安全弹出设备，然后在 Kobo 上连接 Wi-Fi 点击 **同步 (Sync)**。
8. **可选 — 阅读列表联动：** 你在 NovelHub 中的阅读列表（Read Lists）也会随阅读状态一同同步。

---

## 2. KOReader (OPDS 书库目录 + KOSync 双向进度同步)

KOReader 需要分别配置 **OPDS 1.2**（用于浏览和下载书籍）与 **KOSync**（用于多设备间同步阅读进度）。

### 第一部分 — 浏览与下载书籍 (OPDS 1.2)

1. 前往 **个人资料 → 设备与同步 → OPDS 1.2 & 2.0 目录源**（`/profile?tab=devices`），复制 **OPDS 1.2 目录地址**（`https://<你的主机>/api/opds/v1`）。
2. 在 KOReader 中打开顶部菜单 → **搜索（放大镜图标）** → **OPDS 目录** → **+ 添加目录**。
3. 粘贴 `https://<你的主机>/api/opds/v1`，命名目录并使用你的 **NovelHub 邮箱** 与 **账号密码**（HTTP Basic 认证）登录。

### 第二部分 — 双向阅读进度同步 (KOSync)

NovelHub 会在书籍入库时自动计算 KOReader 标准部分 MD5 哈希（`koreader_md5`），从而在多设备间精准匹配本地书籍文件。

1. 确认你的角色具备 `tracker.sync` 权限。
2. 在 NovelHub 前往 **个人资料 → 设备与同步 → KOReader 双向进度同步 (Kosync)**。
3. 点击 **生成同步密码**（或 **重新生成同步密码**），签发与主登录密码隔离的专用 KOSync 同步密码。
4. 在 KOReader 上配置：
   - 打开顶部菜单 → **设置（齿轮图标）** → **进度同步 (Progress sync)**。
   - 启用 **Progress sync**，然后点击 **自定义同步服务器 (Custom sync server)**。
   - 填入个人资料页显示的 **Kosync 进度同步服务器 URL**（`https://<你的主机>/api/v1/sync/koreader`），或扫描二维码导入。
   - 选择 **登录 (Login)**（**切勿**点击 *注册 Register* — `/users/create` 客户端注册接口已刻意禁用）。
   - 输入个人资料卡片中显示的 **KOReader 用户名** 与专用 **同步密码**。
5. 点击 **推送进度** / **拉取进度**（或开启自动同步）验证连接成功。

---

## 3. Mihon / Tachiyomi (Komga 扩展)

无需使用第三方修改版安装包。NovelHub 原生实现了 Mihon 官方 **Komga** 扩展所使用的 REST API，直接从 `.cbz`、`.cbr`、`.cbt`、`.cb7`、`.zip`、`.rar`、`.7z` 和 PDF 中逐页流式输出图片，并双向同步阅读进度。

1. 确保你的角色拥有 `komga.sync` 和 `book.read` 权限。
2. 在 **Mihon**（或 Tachiyomi）中前往 **浏览 → 扩展插件**，搜索并安装 **Komga**。
3. 打开 **浏览 → 图源 → Komga → 扩展设置**：
   - **服务器地址 / URL：** `https://<你的主机>/komga`
     > **重要：** 请**不要**自行在末尾添加 `/api/v1` — Komga 扩展会自动拼接 `/api/v1`。
   - **用户名：** 你的 NovelHub 账号邮箱。
   - **密码：** 你的 NovelHub 账号密码（支持 HTTP Basic 认证及 `X-API-Key: <邮箱>:<密码>` 请求头）。
4. 保存设置后即可在 Komga 图源中浏览书库、系列和阅读列表。
5. 阅读进度会通过 Mihon 内置的 Komga 追踪器自动双向同步（`/komga/api/v1/books/:bookId/read-progress` 与 `/komga/api/v1|v2/series/:seriesId/read-progress/tachiyomi`）。

---

## 4. WebDAV (Moon+ Reader、KyBook 3、Foliate、Zotero 及系统文件管理器)

NovelHub 提供只读的 RFC 4918 WebDAV 服务，目录结构按书库组织：`/webdav/<书库名称>/<书名>.<扩展名>`。

### 端点与认证

- **端点 URL：** `https://<你的主机>/webdav/`（可在 **个人资料 → 设备与同步 → WebDAV 服务器** 复制）
- **认证方式：** NovelHub 邮箱与密码（HTTP Basic 认证，自动兼容 URL 编码邮箱）、Bearer 令牌或 `?token=<jwt>` 查询参数。
- **权限要求：** 浏览目录需要 `webdav.read`，下载书籍文件需要 `webdav.download`（开启访客访问时按访客角色权限执行）。

### 常见客户端连接步骤

- **静读天下 Moon+ Reader (Android)：** 打开 **网上书库** → **添加 WebDAV** → 填入 `https://<你的主机>/webdav/` 及 NovelHub 邮箱与密码。
- **KyBook 3 (iOS / iPadOS)：** 打开 **Cloud / Network** → **Add Account → WebDAV** → 填写 `https://<你的主机>/webdav/` 与账号凭据。
- **FBReader / Foliate / Zotero：** 添加 WebDAV 书库源，地址填写 `https://<你的主机>/webdav/` 并输入 NovelHub 凭据。
- **macOS 访达 Finder / Linux 文件管理器：** 在访达按 `Cmd+K`（或在 Linux 选择“其他位置”）输入 `davs://<你的主机>/webdav/`，使用 Basic 认证登录。
- **Windows 资源管理器：** 使用“映射网络驱动器”并填写 `https://<你的主机>/webdav/`（建议通过 HTTPS 反代访问，因为 Windows WebClient 默认禁用纯 HTTP 下的 Basic 认证）。

---

## 5. Calibre Companion (Calibre Content Server API)

NovelHub 兼容 Calibre Content Server 的 JSON 接口（`/calibre/ajax/*`）和封面/书籍下载接口（`/calibre/get/:what/:book_id`）。

1. 打开 **个人资料 → 设备与同步 → Calibre Content Server API**（`/profile?tab=devices`）。
2. 复制 **Content Server 基础 URL**：`https://<你的主机>/calibre`。
3. 在 **Calibre Companion**（或 Aldiko）中：
   - 选择 **连接 → 作为 Calibre Content Server 连接**。
   - 输入指向 `/calibre` 路径的地址与端口（例如经由 HTTPS 反向代理的 `443` 端口，或局域网内的 `http://<lan-ip>:3434/calibre`）。
   - 弹出认证窗口时输入你的 **NovelHub 邮箱** 与 **密码**（支持 HTTP Basic 认证、Bearer 令牌、`?token=...`、会话 Cookie 及开启后的访客模式）。
4. 即可按作者、标签、系列、格式分类浏览、检索并下载图书至本地设备。
5. *(反向操作 — 从桌面端 Calibre 导入到 NovelHub)*：将包含 `metadata.db` 的 Calibre 书库放入 `$DATA_DIR/calibre`（或 `CALIBRE_IMPORT_DIR` 指定的目录），然后在 **管理后台 → 图书与书库 → 从 Calibre 导入** 触发导入（需要 `calibre.sync` 权限）。

---

## 6. VBook (Android)

NovelHub 直接从你的服务器下发适配文本阅读/漫画与有声书的 VBook 官方插件包。

1. 打开 **个人资料 → 设备与同步 → VBook 插件**（`/profile?tab=devices`）。
2. 根据需要在 Android 手机下载对应的插件包：
   - **下载小说插件**（`/api/v1/vbook/plugin.zip`）— 用于电子书与漫画。
   - **下载有声书插件**（`/api/v1/vbook/plugin-audio.zip`）— 用于有声书流媒体播放。
3. 在 Android 端打开 **VBook**：
   - 点击右上角 **三点菜单 (`⋮`)** → **扩展管理 (Extensions)** → **导入扩展 (ZIP)**。
   - 选择刚才下载的 `plugin.zip` 文件。
4. *(备选方式 — 注册地址 / 二维码)*：也可复制或扫码导入个人资料页中的 **VBook 插件 URL**（`https://<你的主机>/api/v1/vbook/plugin.json`）。
5. 如果服务器启用了 **必须登录**，请在扩展设置中配置你的 NovelHub 账号认证（支持 Basic 认证、Bearer / `?token=` 或会话 Cookie）；允许访客访问的书库可直接浏览阅读。
