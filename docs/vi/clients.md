# Hướng dẫn Kết nối Client (Client Setup Guides)

NovelHub hỗ trợ kết nối với máy đọc sách chuyên dụng, ứng dụng đọc truyện và app di động/máy tính thông qua các giao thức tiêu chuẩn. Trước khi cấu hình thiết bị trong mạng LAN hoặc qua internet, hãy đảm bảo mục **Admin → Settings → URL máy chủ (`Server URL`)** đã được điền địa chỉ `http://` hoặc `https://` có thể truy cập được từ thiết bị (không để `localhost`).

| Ứng dụng / Thiết bị | Giao thức / Tích hợp | Endpoint chính | Quyền yêu cầu |
| --- | --- | --- | --- |
| **Kobo** | Kobo Sync API | `/kobo/<token>` | `kobo.sync` |
| **KOReader** | OPDS 1.2 + KOSync | `/api/opds/v1` & `/api/v1/sync/koreader` | `opds.read`, `opds.download`, `tracker.sync` |
| **Mihon / Tachiyomi** | Komga REST API (v1/v2) | `/komga` | `komga.sync`, `book.read` |
| **Ứng dụng WebDAV & OS** | WebDAV (RFC 4918) | `/webdav/` (hoặc `/api/webdav/`) | `webdav.read`, `webdav.download` |
| **Calibre Companion** | Calibre Content Server API | `/calibre` | `library.read`, `book.read`, `book.download` |
| **VBook (Android)** | VBook Extension API | `/api/v1/vbook/plugin.json` | `book.read` (hoặc chế độ Guest) |

---

## 1. Máy đọc sách Kobo (Wi-Fi Sync)

NovelHub giả lập API đồng bộ của Kobo, tự động chuyển đổi EPUB sang chuẩn KePub khi tải về máy và đồng bộ vị trí đọc hai chiều.

1. Mở NovelHub trên trình duyệt và đăng nhập.
2. Vào **Trang cá nhân → Thiết bị & Đồng bộ → Kobo E-Reader Wi-Fi Sync** (`/profile?tab=devices`).
3. Sao chép **URL Kobo API Endpoint** đã tạo (`https://<host-của-bạn>/kobo/<token>`), hoặc sao chép đoạn `[FeatureSettings]` hiển thị trên thẻ.
   > **Lưu ý bảo mật:** Đường dẫn này chứa token bí mật cá nhân vì máy Kobo không gửi header `Authorization`. Không chia sẻ link này; nếu bị lộ hãy bấm **Tạo lại URL** hoặc **Thu hồi quyền truy cập**.
4. Cắm cáp USB kết nối máy Kobo với máy tính.
5. Mở file `.kobo/Kobo/Kobo eReader.conf` bằng trình soạn thảo văn bản thuần (bật hiển thị file ẩn trên macOS/Linux).
6. Tìm mục `[FeatureSettings]` (hoặc thêm xuống cuối file) và cập nhật `api_endpoint`:

```ini
[FeatureSettings]
api_endpoint=https://<host-của-bạn>/kobo/<token>
```

7. Lưu file, ngắt kết nối USB an toàn rồi bấm **Sync** qua Wi-Fi trên Kobo.
8. **Tùy chọn — Đồng bộ Read List:** Các danh sách đọc (Read Lists) cũng được đồng bộ cùng tiến độ đọc.

---

## 2. KOReader (OPDS Catalog + Đồng bộ 2 chiều KOSync)

KOReader dùng hai kết nối riêng biệt: **OPDS 1.2** để duyệt/tải sách và **KOSync** để đồng bộ tiến độ đọc giữa các thiết bị.

### Phần A — Duyệt & Tải sách (OPDS 1.2)

1. Vào **Trang cá nhân → Thiết bị & Đồng bộ → OPDS 1.2 & 2.0 Catalog Feeds** (`/profile?tab=devices`), sao chép URL **OPDS 1.2 Catalog Feed** (`https://<host-của-bạn>/api/opds/v1`).
2. Trên KOReader, mở menu trên cùng → chọn **Tìm kiếm (kính lúp)** → **OPDS catalog** → **+ Thêm catalog**.
3. Dán URL `https://<host-của-bạn>/api/opds/v1`, đặt tên tùy ý và đăng nhập bằng **email** và **mật khẩu tài khoản NovelHub** (HTTP Basic Auth).

### Phần B — Đồng bộ tiến độ 2 chiều (KOSync)

NovelHub tự động tính sẵn mã hash MD5 từng phần (`koreader_md5`) chuẩn KOReader ngay khi nhập sách để khớp chính xác file giữa thiết bị và server.

1. Đảm bảo vai trò của bạn có quyền `tracker.sync`.
2. Trên NovelHub, vào **Trang cá nhân → Thiết bị & Đồng bộ → KOReader 2-Way Progress Sync (Kosync)**.
3. Bấm **Tạo mật khẩu đồng bộ** (hoặc **Tạo lại mật khẩu đồng bộ**) để cấp mật khẩu sync riêng (tách biệt hoàn toàn với mật khẩu đăng nhập chính).
4. Trên KOReader:
   - Mở menu trên cùng → **Cài đặt (biểu tượng bánh răng)** → **Progress sync (Đồng bộ tiến trình)**.
   - Bật **Progress sync** → vào **Custom sync server (Máy chủ đồng bộ tùy chỉnh)**.
   - Nhập **URL máy chủ Kosync** (`https://<host-của-bạn>/api/v1/sync/koreader`) hoặc quét mã QR từ Trang cá nhân.
   - Chọn **Đăng nhập (Login)** (**không** chọn *Register* — API đăng ký qua `/users/create` được cố tình vô hiệu hóa).
   - Nhập đúng **KOReader Username** và **Sync Password** hiển thị trên thẻ ở Trang cá nhân.
5. Nhấn **Push progress** / **Pull progress** (hoặc bật đồng bộ tự động) để kiểm tra đồng bộ.

---

## 3. Mihon / Tachiyomi (Extension Komga)

Không cần cài bản chỉnh sửa riêng. NovelHub đáp ứng đúng chuẩn REST API của Komga mà extension **Komga** chính thức trên Mihon sử dụng, phát ảnh trực tiếp từ file `.cbz`, `.cbr`, `.cbt`, `.cb7`, `.zip`, `.rar`, `.7z`, PDF và đồng bộ trạng thái đọc 2 chiều.

1. Đảm bảo tài khoản có quyền `komga.sync` và `book.read`.
2. Trong **Mihon** (hoặc Tachiyomi): vào **Khám phá → Tiện ích mở rộng (Extensions)**, tìm **Komga** và cài đặt.
3. Mở **Khám phá → Nguồn → Komga → Cài đặt extension**:
   - **Địa chỉ / URL máy chủ:** `https://<host-của-bạn>/komga`
     > **Quan trọng:** Không tự thêm `/api/v1` vào cuối URL — extension Komga sẽ tự nối `/api/v1`.
   - **Tên đăng nhập:** Email tài khoản NovelHub.
   - **Mật khẩu:** Mật khẩu tài khoản NovelHub (HTTP Basic Auth; hệ thống cũng hỗ trợ header `X-API-Key: <email>:<mật khẩu>`).
4. Lưu cài đặt và duyệt trực tiếp các thư viện, bộ truyện và Read List trong nguồn Komga.
5. Tiến độ đọc từng chương tự động đồng bộ 2 chiều qua tracker Komga tích hợp (`/komga/api/v1/books/:bookId/read-progress` và `/komga/api/v1|v2/series/:seriesId/read-progress/tachiyomi`).

---

## 4. WebDAV (Moon+ Reader, KyBook 3, Foliate, Zotero & Trình quản lý tệp)

NovelHub cung cấp máy chủ WebDAV chỉ-đọc chuẩn RFC 4918 sắp xếp thư mục theo cấu trúc `/webdav/<Tên Library>/<Tên sách>.<đuôi>`.

### Endpoint & Xác thực

- **URL Endpoint:** `https://<host-của-bạn>/webdav/` (lấy từ **Trang cá nhân → Thiết bị & Đồng bộ → Máy chủ WebDAV**)
- **Xác thực:** Email và mật khẩu NovelHub (HTTP Basic Auth — hỗ trợ tự động email đã mã hóa URL), Bearer token, hoặc tham số `?token=<jwt>`.
- **Phân quyền:** Yêu cầu quyền `webdav.read` để duyệt thư mục và `webdav.download` để tải file sách (hoặc bật quyền cho Guest).

### Hướng dẫn theo ứng dụng

- **Moon+ Reader (Android):** Mở **Thư viện mạng (Net Library)** → **Thêm WebDAV** → nhập URL `https://<host-của-bạn>/webdav/` kèm email và mật khẩu NovelHub.
- **KyBook 3 (iOS / iPadOS):** Mở **Cloud / Network** → **Add Account → WebDAV** → điền `https://<host-của-bạn>/webdav/` và thông tin tài khoản.
- **FBReader / Foliate / Zotero:** Thêm nguồn WebDAV bằng địa chỉ `https://<host-của-bạn>/webdav/` cùng tài khoản NovelHub.
- **macOS Finder / Linux Files:** Dùng `Cmd+K` (Finder) hoặc `+ Other Locations` (`davs://<host-của-bạn>/webdav/`) rồi đăng nhập HTTP Basic.
- **Windows File Explorer:** Dùng `Map network drive` với đường dẫn `https://<host-của-bạn>/webdav/` (khuyến nghị chạy qua HTTPS vì Windows WebClient mặc định chặn HTTP Basic Auth).

---

## 5. Calibre Companion (Calibre Content Server API)

NovelHub giả lập đầy đủ các endpoint JSON của Calibre Content Server (`/calibre/ajax/*`) và đường dẫn tải bìa/sách (`/calibre/get/:what/:book_id`).

1. Vào **Trang cá nhân → Thiết bị & Đồng bộ → Calibre Content Server API** (`/profile?tab=devices`).
2. Sao chép **Content Server Base URL**: `https://<host-của-bạn>/calibre`.
3. Trên **Calibre Companion** (hoặc Aldiko):
   - Chọn **Connect → As Calibre Content Server**.
   - Nhập địa chỉ máy chủ trỏ về đường dẫn `/calibre` (ví dụ qua HTTPS reverse proxy cổng `443`, hoặc `http://<lan-ip>:3434/calibre`).
   - Nhập **email** và **mật khẩu** NovelHub khi được hỏi (hỗ trợ Basic Auth, Bearer token, `?token=...`, cookie, hoặc Guest Mode nếu được bật).
4. Duyệt danh mục theo tác giả, thẻ, bộ truyện, định dạng, tìm kiếm và tải sách về máy.
5. *(Chiều ngược lại — Calibre Desktop → NovelHub)*: Để nhập toàn bộ kho Calibre (`metadata.db`) lên NovelHub, đặt thư mục thư viện vào trong `$DATA_DIR/calibre` (hoặc cấu hình `CALIBRE_IMPORT_DIR`) rồi chạy **Admin → Sách & Thư viện → Nhập từ Calibre** (cần quyền `calibre.sync`).

---

## 6. VBook (Android)

NovelHub đóng gói và phục vụ sẵn tiện ích VBook cho cả sách/truyện tranh lẫn sách nói ngay trên máy chủ của bạn.

1. Mở **Trang cá nhân → Thiết bị & Đồng bộ → Tiện ích VBook** (`/profile?tab=devices`).
2. Tải về gói plugin phù hợp trên điện thoại Android:
   - **Tải Plugin Truyện/Sách** (`/api/v1/vbook/plugin.zip`) — dùng cho sách chữ và truyện tranh.
   - **Tải Plugin Audio** (`/api/v1/vbook/plugin-audio.zip`) — dùng cho sách nói (audiobook).
3. Trong ứng dụng **VBook** trên Android:
   - Chạm biểu tượng **menu 3 chấm (`⋮`)** → **Quản lý Extension** → **Import Extension (ZIP)**.
   - Chọn file `plugin.zip` vừa tải xuống.
4. *(Cách khác — URL Registry / Mã QR)*: Sao chép hoặc quét mã QR cho **VBook Plugin URL** (`https://<host-của-bạn>/api/v1/vbook/plugin.json`).
5. Nếu máy chủ bật chế độ **Bắt buộc đăng nhập**, hãy đăng nhập trong cài đặt của extension bằng tài khoản NovelHub (hỗ trợ Basic Auth, Bearer / `?token=`, hoặc session cookie); các thư viện mở cho Khách (Guest) có thể duyệt trực tiếp ngay.
