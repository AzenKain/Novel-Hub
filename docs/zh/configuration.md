# 配置

NovelHub 把配置分成两部分。环境变量负责那些在数据库打开之前就必须知道的东西 ——
或者那些用来保护数据库、因此不能存在数据库里的东西。其余全部在管理后台里设置,
改完无需重启即可生效。

真正重要的只有四个变量。其余都有可用的默认值,而且大多会根据机器自动调优。

---

## 必填

把 `.env.example` 复制为 `.env`,填入三个密钥。没有它们,服务器不会签发令牌。

```bash
cp .env.example .env
openssl rand -hex 32   # run three times, one value each
```

| 变量 | 用途 |
| --- | --- |
| `JWT_SECRET` | 为访问令牌签名 |
| `JWT_REFRESH_SECRET` | 为刷新令牌签名 |
| `DB_ENCRYPTION_KEY` | 加密存放在数据库里的追踪器/OAuth 密钥（AniList、MAL、Hardcover）、TOTP 密钥、KOReader 同步密钥以及 SMTP 密码 |

每个都要用不同的随机值。

**之后再修改。** 修改任意一个 JWT 密钥会让所有人被登出 —— 不会丢失数据。修改
`DB_ENCRYPTION_KEY` 会让已加密的追踪器令牌和已保存的 SMTP 密码永久无法解读;用户必须
重新关联那些账号,管理员也必须重新输入 SMTP 密码。
动手之前先备份数据库。

它们之所以保留为环境变量,是因为它们签名和加密的正是数据库*里面*的内容。把它们存进
数据库会形成循环依赖。

---

## 反向代理

```bash
TRUST_PROXY=false
```

它决定 NovelHub 是否相信代理发来的这两个请求头:

- `X-Forwarded-For` —— 客户端到底是谁,用于限流
- `X-Forwarded-Proto` —— 原始请求是否为 HTTPS,它决定登录 Cookie 是否带上
  `Secure` 标记

| 取值 | 适用场景 | 信任范围 |
| --- | --- | --- |
| `false` | 浏览器直连 NovelHub | 什么都不信任 |
| `true` | nginx/Caddy 与 NovelHub 在同一台主机,或是同一 Docker 网络内的另一个容器 | 回环、私有和链路本地地址:`127.0.0.0/8`、`::1`、`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`fc00::/7`、`169.254.0.0/16` |
| `1.2.3.0/24,5.6.7.8` | 代理位于公网地址上 —— 最常见的是 Cloudflare | 仅信任列出的 IP 和 CIDR |

前面没有真正的代理时,不要设成 `true`。否则任何客户端都能自己伪造这些头:每个请求
都能拿到一个全新的限流计数桶(登录限流器彻底失效),还能伪造 `https` 声明,让在
纯 HTTP 上下发的 Cookie 带上 `Secure`,而浏览器会静默丢弃这样的 Cookie。

设好它只完成了一半 —— 你的代理还得真的把这些头发出来。各代理的具体配置以及如何验证,
参见[反向代理](reverse-proxy.md)。

`TRUST_PROXY` 只在启动时读取一次,而且不能做成管理后台设置项:它决定登录 Cookie 是否
带 `Secure`,所以一旦数据库里存了错误的值,你就得先登录才能修好那个正在阻止你登录的
东西。

---

## 可选

下面所有项在 `.env.example` 里都是注释掉的。只取消注释你确实需要覆盖的那些。

### 网络

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SERVER_HOST` | `127.0.0.1` | Docker 会设为 `0.0.0.0`;不要在那里覆盖它,否则映射出去的端口无法访问 |
| `SERVER_PORT` | `3434` | |

### 存储

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DATA_DIR` | `./data` | 下面所有内容的根目录 |
| `SQLITE_DB_PATH` | `$DATA_DIR/novelhub.db` | |
| `CALIBRE_IMPORT_DIR` | `$DATA_DIR/calibre` | 只有位于该根目录下的目录才能导入。如果你的 Calibre 库在别处，请把它指向那里。 |

`DATA_DIR` 包含:

```
data/
├── novelhub.db      SQLite database
├── books/           imported books and covers
├── calibre/         Calibre libraries available for import
├── inbox/           drop files here for automatic import
├── uploads/         in-progress chunked uploads
├── public/          uploaded site logo and favicon
├── logs/            rotating application logs
└── backups/         database backups & pre-migration snapshots
```

备份了 `DATA_DIR`,就等于备份了整套安装。

### 性能

这些全部会自动调优。只有当你想刻意限制资源占用时才去设置。

| 变量 | 默认值 |
| --- | --- |
| `SQLITE_CACHE_SIZE_KB` | 按系统内存计算(64 MB–512 MB) |
| `SQLITE_MMAP_SIZE_BYTES` | 按系统内存计算(256 MB–2 GB) |
| `SQLITE_MAX_OPEN_CONNS` | CPU 核数 × 2,限制在 4–16 之间 |
| `SQLITE_MAX_IDLE_CONNS` | 与最大打开连接数相同 |
| `CACHE_MAX_COST_BYTES` | 按系统内存计算 |
| `ASSET_CACHE_MAX_COST_BYTES` | 系统内存 ÷ 32,限制在 32 MB–512 MB —— 漫画页与封面,以原始字节存放在独立预算中,因此不会挤掉书目记录 |
| `JOB_WORKERS` | `1` —— 后台任务并发数 |
| `GOGC` | `200` —— Go GC 目标值;调低是用 CPU 换内存 |
| `FIBER_CONCURRENCY` | Fiber 默认值 |
| `FIBER_READ_BUFFER_SIZE` | Fiber 默认值 |
| `FIBER_WRITE_BUFFER_SIZE` | Fiber 默认值 |

### 日志

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `LOG_MAX_SIZE_MB` | `10` | 当前日志文件达到该大小时轮转 |
| `LOG_MAX_FILES` | `5` | 保留的轮转文件数 |
| `DISABLE_REQUEST_LOG` | `true` | 关闭逐请求日志以提升吞吐 |
| `DISABLE_STARTUP_MESSAGE` | `false` | |

这些保留为环境变量,是因为日志在数据库打开之前就已启动 —— 数据库出问题时必须还能被
记录下来。

### 行为

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TOKEN_VERSION_CACHE` | `true` | 多个实例共用一个数据库时设为 `false`,那种情况下内存缓存会变成过期的脏数据 |
| `DISABLE_RESPONSE_COMPRESSION` | `false` | |
| `ENABLE_PREFORK` | `false` | 多进程 worker。会禁用令牌版本缓存 |
| `RESTORE_AUTO_RESTART` | `false` | 暂存数据库恢复后退出进程,让 Docker 或 systemd 重启并应用它。Docker 中设为 `true` |
| `SQLITE_PRE_MIGRATION_BACKUP` | `true` | 在对已有数据库执行待应用的迁移前，自动将一致的在线 SQLite 快照保存到 `$DATA_DIR/backups/pre-migrations/`（保留最新 10 份）。设为 `false` 可禁用 |

---

## 在管理后台中配置

这些不是环境变量。首次启动时通过安装向导设置,之后在 **管理后台 → 设置** 中修改。
改动立即生效。

| 区域 | 涵盖内容 |
| --- | --- |
| 站点 | 标题、描述、Logo、favicon、侧边栏项目、首页板块 |
| 服务器 URL | OPDS 目录和 Kobo 同步链接使用的绝对基础 URL。留空则按每个请求自动探测;仅当探测到的主机不正确时才需设置,例如位于代理之后 |
| 访问 | 注册开关、是否必须登录、访客访问模式、按书库的访客可见性 |
| 权限 | 按角色控制全部 47 项权限 —— 阅读、个人功能、书库内容、集成、自定义、管理 |
| 邮件 (SMTP) | 主机、端口、用户名、密码、发件地址、TLS 模式、最大附件大小 (MB，默认 50MB)、是否允许连接私有网络,以及连接测试。邮箱验证与密码重置的开关也在这里 |
| 阅读器功能 | 书内深度搜索、自定义字体上传、自定义阅读器主题、环境白噪音 (Soundscapes)、划词内联翻译、封面上显示哪些互动统计、自定义用户 CSS |
| OAuth / SSO | Google、GitHub、Discord 和自定义 OIDC (OpenID Connect) 客户端凭据配置、重定向和发行者 URL |
| 代理认证 | 反向代理 HTTP 头认证（`X-Forwarded-User`、`Remote-User`）、受信任代理 IP 与自动创建账号 |
| Webhooks | 事件触发的外部通知（Discord、Slack、Telegram、邮件、通用 JSON）与 HMAC-SHA256 签名 |
| 追踪器 | 启用/禁用与 AniList、MyAnimeList 和 Hardcover.app 的阅读进度同步与认证 |
| 上传限制 | 分片大小、分片数量、并发会话数、总大小、会话 TTL、封面与站点素材大小 |
| 限流 | 每个时间窗内的登录与 OPDS 尝试次数,以及时间窗长度 |

### 限流

NovelHub 只对两件事限流,而且两者共用同一对设置:**登录**(`/api/v1/auth/*`)和
**OPDS**(`/api/opds/*`)。

两者都会执行 bcrypt 密码校验,每次大约消耗 50–100 ms 的 CPU —— 差不多是同一个请求里
其他所有工作总和的 600 倍。这才是值得保护的资源。OPDS 也算在内,是因为它使用
HTTP Basic 认证,不携带会话,所以*每个*请求都要跑一次 bcrypt。

默认值:每 60 秒 5 次尝试,按客户端 IP 计数。

对 OPDS 只统计失败的尝试。阅读器应用带着正确凭据轮询目录属于正常流量,永远不会被
限流。

这里刻意没有设置通用的 API 限流。一个漫画章节每页都渲染为一个图片请求,所以打开一卷
200 页的书正常就会发出 200 个请求 —— 通用限流只会限住读者,而不是攻击者。

---

### OPDS 1.2 & 2.0 服务器

NovelHub 内置了完整的 OPDS 1.2 (Atom XML) 和 OPDS 2.0 (JSON) 书目目录服务器:

- **OPDS 1.2 目录**: `/api/opds/v1` (Atom XML 格式,完美兼容 KOReader、Moon+ Reader、Calibre、PocketBook、Aldiko)。包含导航 Feed (`/recent`、`/authors`、`/series`、`/tags`)、OpenSearch XML (`/api/opds/v1/opensearch.xml`) 及全文搜索 (`/api/opds/v1/search?q={searchTerms}`)。
- **OPDS 2.0 目录**: `/api/opds/v2/catalog` (JSON 格式 `application/opds+json`,兼容 Thorium 等现代阅读器)。包含根导航链接、作品元数据、封面图片链接及获取/下载链接。
- **身份验证**: 支持 HTTP Basic Auth(使用用户邮箱和密码)以及在管理设置中按书库配置的访客访问策略。

### PWA 与离线阅读

NovelHub 是一套完整的渐进式 Web 应用 (PWA),支持原生应用安装:

- **离线引擎**: 用户可将整本书籍、章节及嵌入图片直接保存至浏览器的 IndexedDB 存储中,在无网络连接下实现 100% 离线阅读。
- **Service Worker 与更新**: 由 `vite-plugin-pwa` 和 `workbox` 驱动,具备自动更新通知横幅及存储空间用量监控。
- **权限控制**: 离线保存书籍功能通过 `book.offline` 权限按角色精细化控制。

### OAuth / SSO (单点登录)

在 **管理 → 设置 → OAuth** 下配置第三方认证服务。

- **支持的服务商**: Google、GitHub、Discord、OIDC (OpenID Connect)。
- **设置**: 输入 Client ID、Client Secret、重定向 URI（必须与 `/api/v1/auth/oauth/:provider/callback` 一致）以及发行者 URL（用于 OIDC）。
- **行为**: 经由第三方登录的账户，如果系统允许注册，则会自动创建新账号，若邮箱已存在且已验证，则会自动映射到该账户。

### 播客 (Podcasts)

在 **管理 → 设置 → Podcasts**（或播客页面）下订阅和管理 RSS 播客源。

- 输入绝对 RSS 订阅源 URL 进行订阅。
- 系统具备 Jekyll/Liquid 模板检测机制，自动拦截未编译的模板源，避免订阅出错。
- 原生支持下载和解析高达 250MB 的巨型 RSS XML 播客源。
- 可以设置定时调度自动刷新，或手动触发后台任务下载最新单集音频文件为图书。

### 儿童模式 & 年龄分级 (Kids Mode)

根据内容分级限制未成年人接触的内容。

- **内容分级**: G、PG、R、R18。
- **儿童模式**: 在 **个人资料 → 儿童模式** 中设定 6 位数字 PIN 码启用。启用后，所有评级超出限制的书籍在书架和搜索结果中将被自动隐藏。解除该模式需输入正确的 PIN 码。

### VBook 联动

支持直接在 Android 端 VBook 应用中浏览和阅读电子书、漫画与有声书。

- **设置**: 在 **个人资料 → 设备与同步** 中复制 VBook plugin JSON 链接，或下载 `plugin.zip`（电子书/漫画）和 `plugin-audio.zip`（有声书）。
- **注册点**: `/api/v1/vbook/plugin.json` 提供插件元数据，`/api/v1/vbook/plugin.zip` 与 `/api/v1/vbook/plugin-audio.zip` 提供对应扩展包下载。

### KOReader 双向进度同步 (KOSync)

与 KOReader 内置进度同步 (Kosync) 客户端完全兼容的实时双向同步服务。

- **接口地址**: `/api/v1/sync/koreader`（`GET /healthcheck`、`GET /users/auth`、`GET /syncs/progress/:document`、`PUT /syncs/progress`）。客户端自助注册（`POST /users/create`）已刻意禁用，请在 **个人资料 → 设备与同步 → KOReader 双向进度同步 (Kosync)** 中生成专用同步凭据。
- **文件匹配**: 入库时自动计算并回填 KOReader 标准部分 MD5 哈希（`koreader_md5`）。
- **认证与权限**: 通过 `x-auth-user` / `x-auth-key` 请求头提交独立于主登录密码的专用同步密码，并受 `tracker.sync` 权限控制。详细操作步骤见[客户端连接指南](clients.md)。

### 环境白噪音与声景 (Ambient Soundscapes)

内置于阅读器工具栏的多层背景音效混音器。

- **内置 Web Audio 合成器**: 无需外网请求即可在浏览器端实时合成 `White Noise`、`Pink Noise (Deep Focus)`、`Brown Noise (Cozy Rumble)`、`Rain & Storm` 和 `Ocean Waves`。
- **自定义音效**: 用户（`user.soundscape.manage`）与管理员（`admin.soundscape.manage`）可在 `/profile?tab=customization` 或 **管理后台 → 设置 → 自定义**（`/api/v1/soundscapes*`）上传音频文件或绑定外链音频流。
- **混音控制**: 支持同时开启多个音轨，独立调节单轨音量与总音量。

### 划词内联翻译 (Inline Translation)

无需离开阅读页面即可直接在阅读器内翻译选中的文字。

- **使用方式**: 在电子书阅读器中划选单词或段落后，点击浮动工具栏中的 **翻译** 图标。
- **语种与容灾降级**: 支持 31 种目标语言（`SUPPORTED_LANGUAGES`），自动记住浏览器偏好语种，并依次在 Google Translate、MyMemory 与 Lingva 间自动降级切换。

### 自定义主题、字体与 CSS (Custom Themes)

在内置配色（Light、Dark、Dim、Sepia、Warm、Coffee、E-Ink）之外自由定制阅读器外观。

- **自定义主题**: 在 **个人资料 → 自定义与音频** 或 **管理后台 → 设置 → 自定义** 中创建包含背景色、文字色、强调色（十六进制）与作用域 CSS 规则的命名主题（`user.theme.manage` / `admin.theme.manage`，`/api/v1/themes*`）。
- **自定义字体与 CSS**: 支持上传 WOFF2/TTF/OTF 字体文件或引入样式表 URL（`user.font.manage` / `admin.font.manage`，`/api/v1/fonts*`），并在阅读器设置中直接切换应用。

### Webhooks

在 **管理后台 → 设置 → Webhooks**（`/api/v1/admin/webhooks*`，需 `webhook.manage` 权限）中配置事件通知推送。

- **事件类型**: 支持订阅 `book.created`、`book.deleted`、`metadata.updated`、`reading.completed`、`job.failed` 或通配符 `*`。
- **消息模板**: 内置 **Discord**（可自定义 Embed 颜色、`{title}` 标题模板与字段）、**Slack**、**Telegram**、**邮件 (SMTP)** 及 **通用 JSON** 格式。
- **安全机制**: 通过防 SSRF HTTP 客户端（`netx.NewSafeHTTPClient`）发送请求，支持自定义请求头、配置 Secret 后的 `X-NovelHub-Signature: sha256=...` HMAC 签名以及 **测试推送 (Test Ping)**。

### 审计日志 (Audit Logs)

在 **管理后台 → 运维 → 审计日志**（`/api/v1/admin/audit`，需 `system.log.read` 权限）查看系统安全与管理操作记录。

- **记录范围**: 审计用户增删改恢复、角色与权限变更、系统设置修改、备份恢复、批量图书操作及 2FA 开关等操作，记录执行者邮箱/ID、客户端 IP 与目标对象。
- **筛选与保留**: 支持按动作与执行者筛选及游标分页，后台定期任务 `prune_audit_logs` 会自动清理超过 90 天的历史日志。

### 阅读列表与 `.cbl` 导入

收藏集回答的是"这本书属于哪一组"。阅读列表回答的是"接下来该读哪一本": 每个条目都
带有明确的位置，因此顺序由你决定，而不是文件入库的顺序。

- **按用户隔离**: 阅读列表与收藏集一样,只属于创建它的账号,并由同一个 `book.collection` 权限守卫。
- **重新排序**: 在 `/read-lists` 拖动条目,或使用上/下按钮。整个顺序在一次请求中保存。
- **按顺序阅读**: 打开第一个条目并带上 `?readlist=<id>`。读到最后一章末尾时,阅读器原有的"下一个"按钮不会停下,而是接着跳到列表中的下一本书。已归档(archived)的书会被跳过。阅读位置**不会**被记住 — "按顺序阅读"始终从第一个条目开始。
- **`.cbl` 导入**: 上传 ComicRack 阅读列表(最大 8 MB)。文档顺序*就是*阅读顺序,不会重新排序。条目按系列名称(不区分大小写)加期号匹配,其中 `01`、`1` 和 `1.0` 视为同一个号。由于 books 表没有年份列,`Year` 与 `Volume` 会被忽略。库中不存在的条目会连同系列名与期号一起出现在导入报告里;若有两本书的系列与期号相同,则取先找到的那一本。
- **接口**(全部位于 `/api/v1/read-lists` 之下): `GET /`、`POST /`、`POST /import`、`GET|PUT|DELETE /:id`、`GET|POST /:id/books`、`DELETE /:id/books/:bookId`、`PUT /:id/order`、`GET /:id/next`。

### Book Doctor (EPUB 修复引擎)

NovelHub 内置了针对损坏或非标准 EPUB 电子书文件的自动化深度诊断与修复引擎:

- **结构校验与错误检测**: 全面检查 ZIP 头部、`mimetype` 偏移位置、`container.xml` 结构、`content.opf` 语法、清单重复 ID/href、未登记文件、脊骨(Spine)缺失、失效的内部 XHTML 锚点、未转义的 XML 实体(如 `&nbsp;`)以及 NCX/Nav 目录缺失。
- **自动修复管线**:
  - 重建未压缩的 `mimetype` 并置于 ZIP 归档首字节偏移。
  - 清理清单重复项及指向已删除文件的孤儿清单引用。
  - 自动修复 XML 命名空间并清理失效的内部链接。
  - 自动生成标准目录(`toc.ncx` / `nav.xhtml`),并将旧式 EPUB 2.0 规范平滑升级至现代 EPUB 3.0。
- **哈希同步与缓存刷新**: 修复完成后,系统自动重新计算文件的 SHA-256 哈希并同步至数据库,同时清理对应的 RAM 内存缓存(`book:*`, `book_file:*`, `chapter:*)。
- **后台批量修复作业**: 管理员可在 **管理 → 运维 → 维护** 中配置后台定时任务(`repair_books`),一键对全库 EPUB 文件进行批量修复。

### Calibre Content Server API 兼容层

NovelHub 内置了高性能的 Calibre Content Server API 兼容层，可无缝对接 Calibre 生态的电子书阅读器应用：

- **服务接口**：`/calibre/ajax/*`（AJAX 分类/图书检索与发现）以及 `/calibre/get/:what/:book_id`（封面与图书文件下载）。
- **兼容客户端**：Calibre Companion、Aldiko 以及其他支持 Calibre Content Server JSON 协议的电子阅读器。
- **身份认证**：支持 HTTP Basic 认证、Bearer 令牌、URL 查询参数（`?token=...`）、会话 Cookie 以及公开访客模式（若在管理后台开启）。被封禁的账号将收到严格的 403 Forbidden。
- **权限控制**：依据当前用户的图书库访问权限（`CanReadBook`、`CanDownloadBook`）自动过滤图书与下载行为，并对检索结果实施严格分页限制（上限 100 条）以防范拒绝服务攻击。

### 原生 WebDAV 服务 (RFC 4918)

NovelHub 提供原生 WebDAV 服务端点，支持将图书库直接挂载为本地网络驱动器或与移动端阅读应用实时同步：

- **服务地址**：`http(s)://<你的主机>/webdav`（以及 `/api/webdav`）
- **支持方法**：`OPTIONS`、`PROPFIND`（Depth 0、1 及 infinity）、`GET`（支持 HTTP 206 Partial Content 分块断点续传/流式传输）以及 `HEAD`。
- **支持客户端**：Moon+ Reader、KyBook 3、FBReader、Foliate、Zotero、macOS Finder（“连接服务器”）、Windows 资源管理器（“映射网络驱动器”）以及 Linux 文件管理器（Nautilus/Dolphin/davfs2）。
- **认证与扫码同步**：支持 HTTP Basic 认证、Bearer 令牌或 URL 查询令牌。在 **个人资料 → WebDAV 同步** 卡片中可一键生成移动阅读器适用的连接凭据与快速配置二维码。
- **安全与权限隔离**：受 `webdav.read`（浏览目录）与 `webdav.download`（下载文件）权限保护，当前角色无权访问的书库将自动从 WebDAV 目录树中剔除。

### Anki 卡片与高亮导出

支持将阅读高亮笔记、生词和精彩摘录直接导出至 Anki 记忆卡片组：

- **原生 `.apkg` 牌组包**：将所有划线笔记一键打包导出为独立的 `.apkg` SQLite 牌组文件，无需安装桌面端插件即可直接导入 Anki Desktop、AnkiMobile 和 AnkiDroid。
- **标准 `.csv` 格式导出**：生成结构清晰的逗号分隔文件，自动映射正面（划线原文）、背面（个人笔记/翻译）与上下文（前后文摘录）。
- **AnkiConnect 实时同步**：无缝直连正在运行 AnkiConnect 插件的 Anki 客户端（默认：`http://127.0.0.1:8765`）。

### 图书元数据与书名批量清理器

位于 **管理后台 → 图书与书库 → 批量清理书名**：

- **基于规则的清理**：一键批量剥离方括号标签（如 `[轻小说]`）、圆括号年份或注解（如 `(2024)`）、下划线并将多余空格规范化。
- **书名与作者拆分**：根据常见分隔符（`书名 - 作者` 或 `作者 - 书名`）自动将合并文件名智能拆分为独立的书名与作者字段。
- **自定义正则表达式**：支持输入自定义正则替换规则，并在提交数据库批量变更前提供实时双栏效果对比预览。

### 社交读书卡片与金句卡片

- **阅读成就卡片**：可在 **阅读统计与分析**（`/analytics`）中生成高分辨率社交分享卡片，展示累计阅读字数、连续打卡天数、总阅读时长及年度阅读热力图，支持多种视觉主题（极光 Aurora、赛博朋克 Cyberpunk、复古 Sepia、墨水屏 E-ink）与多种宽高比。
- **精彩金句卡片**：在阅读器内划选任意文字后点击“引言”图标，即可自动生成排版精美的金句卡片，包含图书封面插画、章节出处与作者元数据。

### 纯黑白 1-Bit 墨水屏模式 (E-Ink Mode)

专为电子纸设备（Kindle、Kobo、文石 BOOX、Supernote 等）及追求极简护眼的桌面/移动阅读打造：

- **极致对比度**：纯黑白双色单色调色板（`#ffffff` 背景与 `#000000` 文字），彻底禁用 0ms CSS 过渡动画，移除所有阴影投射并实现瞬间重排版。
- **防残影闪烁刷新**：提供可选的黑白全屏翻页闪烁动画，模拟物理电子纸的残影清除机制。
- **全平台支持**：电子书阅读器（eBook Reader）与沉浸式有声书播放器（Audiobook Player）均全面内置支持。

---

## 认证 Cookie

无需配置;两个属性都按每个请求推导得出。

**`Secure`** 会在请求通过 HTTPS 到达时设置 —— 无论是直连,还是经由受信任代理的
`X-Forwarded-Proto`(见上文 `TRUST_PROXY`)。在纯 HTTP 上则会省略,因为浏览器会在
不安全连接上静默丢弃带 `Secure` 的 Cookie,而表现出来就像是密码错误。

**`Domain`** 从不设置,因此 Cookie 的作用域始终限定在下发它的那台主机上。

**`SameSite`** 为 `Lax`,并且应当保持这个值。放宽成 `None` 等于让攻击者的页面也能
带上你的 Cookie。

**`csrf_token`** 是第三个 Cookie,有意允许 JavaScript 读取。前端把它复制到
`X-CSRF-Token` 请求头,服务端在每个 POST/PUT/PATCH/DELETE 上比对两者。带
`Authorization` 头的请求,以及 `/kobo/`、`/komga/`、`/api/opds/`、`/api/v1/sync/`
这几个前缀不受此限制 —— 它们逐请求认证且不发送 Cookie,没有可伪造的对象。

---

## 验证

```bash
# Server is up
curl http://127.0.0.1:3434/api/v1/health

# Rate limit engages (expect 429 within the first handful)
for i in $(seq 10); do
  curl -s -o /dev/null -w "%{http_code}\n" \
    -X POST http://127.0.0.1:3434/api/v1/auth/signin \
    -H 'Content-Type: application/json' \
    -d '{"email":"nobody@example.com","password":"wrong"}'
done
```

在代理后面时,用 HTTPS 登录,然后查看 **DevTools → Application → Cookies**。
`access_token` 那一行必须显示 `Secure`。如果没有,说明代理没有发送
`X-Forwarded-Proto`,或者 `TRUST_PROXY` 没有覆盖它的地址。
