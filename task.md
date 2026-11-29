# NovelHub — Lộ trình Cải thiện & Phát triển Tính năng

Danh sách các hạng mục cải thiện và tính năng mới cho dự án NovelHub, được sắp xếp theo thứ tự ưu tiên để triển khai lần lượt từng bước.

---

## Phần 1: Cải thiện tính năng hiện có & Chuẩn bị release v1.0

- [x] **1. Chuẩn hóa KOReader Sync (KOSync)**
  - Bổ sung cột/trường `koreader_md5` cho `book_files` (tính partial MD5 chuẩn KOReader khi import và backfill cho sách cũ).
  - Hỗ trợ xác thực chuẩn KOSync qua header `x-auth-user` / `x-auth-key` (cùng các endpoint `GET /users/auth`, `POST /users/create` nếu cần tương thích client).
  - Cập nhật `internal/routes/syncRoutes.go` và `internal/services/syncService.go` để ánh xạ `koreader_md5 <-> book_id`, lưu và trả tiến độ dạng XPointer / page.
  - Cập nhật UI hướng dẫn tại `web/src/components/profile/KOReaderSyncCard.tsx` và viết đầy đủ unit tests (`*_test.go`).

- [x] **2. Nâng cấp trình đọc & xử lý PDF**
  - Thay thế `<iframe>` trong `web/src/pages/reader/ReaderWorkspace.tsx` bằng `pdfjs-dist` (hỗ trợ lưu số trang hiện tại, mục lục TOC, highlight/note, bộ lọc Dark / Sepia / E-Ink và responsive/fit-width trên mobile).
  - Xây dựng thư viện pure-Go `pkg/pdfdoc` (COS/XRef/ObjStm, Flate/LZW/ASCII85/ASCIIHex/RunLength/CCITTFaxDecode, mã hóa R2–R6, CMap/Standard-14/AGL, layout reconstruction học hỏi `pdfcraft`) và tích hợp vào `pkg/ebookparse/pdf/pdf.go` + FTS5.
  - Bổ sung unit tests cho `pkg/pdfdoc`, parser PDF, đồng bộ FTS5, và component đọc PDF (`Vitest`).

- [ ] **3. Rà soát & cải thiện toàn diện các bộ parser định dạng file khác (`pkg/ebookparse`)**
  - Rà soát kết quả parse thực tế trên bộ dữ liệu kiểm thử tại `sample_file/` (metadata, bìa sách, mục lục/chương, ảnh nhúng, định dạng bảng/style/encoding tiếng Việt & đa ngôn ngữ).
  - Nhóm eBook (`mobi`, `azw`/`azw3`/KF8, `epub`/`kepub`, `fb2`): sửa lỗi tách chương, giải mã ảnh/cover EXTH, xử lý font/CSS nội bộ và liên kết nội dung.
  - Nhóm Tài liệu văn bản (`doc`, `docx`, `odt`, `rtf`, `tex`, `htmlfile`, `plain`): cải thiện giữ nguyên cấu trúc heading/mục lục, bảng biểu, danh sách, ảnh nhúng, công thức LaTeX, encoding ký tự (Windows-1252/UTF-8/tiếng Việt) và tránh mất chữ hoặc vỡ layout.
  - Nhóm Trình chiếu & Bảng tính (`ppt`, `pptx`, `odp`, `xls`, `xlsx`, `ods`, `csv`): cải thiện trích xuất slide/ảnh/layout, xử lý file bảng tính lớn (5000+ dòng, nhiều sheet, gộp ô, định dạng số/ngày) và phân trang mượt trong reader.
  - Nhóm Lưu trữ & Truyện tranh (`archivebook` `.zip`/`.rar`/`.7z`, `comic`): cải thiện auto-detect định dạng bên trong, sắp xếp trang tự nhiên (natural sort), đọc `ComicInfo.xml` và xử lý ảnh lỗi.
  - Xây dựng bộ test hồi quy (regression/golden tests) chạy trực tiếp trên `sample_file/` để kiểm soát chất lượng parse lâu dài.

- [ ] **4. Cơ chế Database Migration an toàn trước khi public**
  - Khóa lại các file schema nền trong `db/schema/` và chuyển sang quy trình versioned migrations chỉ-thêm-mới (`ALTER TABLE`, đánh số version rõ ràng).
  - Cập nhật `pkg/database/db.go` để tự động chụp SQLite snapshot backup trước khi áp dụng migration mới (đảm bảo `docker compose pull` nâng cấp không mất dữ liệu).
  - Cập nhật tài liệu hướng dẫn nâng cấp an toàn trong `docs/`.

- [ ] **5. Tách nhỏ `ReaderWorkspace.tsx` (~2.039 dòng)**
  - Tách logic ra các custom hooks chuyên biệt (`useReaderPagination`, `useReaderTTS`, `useReaderHighlights`, `useReaderSync`).
  - Tách các sub-view theo định dạng đọc để giảm rủi ro regression khi bảo trì và tuân thủ quy chuẩn modular trong `AGENTS.md`.
  - Đảm bảo `bun run typecheck`, `bun run build` và tests frontend pass sạch.

- [ ] **6. Đồng bộ README, Docs & bổ sung Client Setup Guides**
  - Cập nhật `README.md` và `docs/` (đồng bộ các ngôn ngữ) bổ sung các tính năng hiện có nhưng chưa được liệt kê đầy đủ: Ambient Soundscapes, Inline Translation, Custom Themes, Webhooks, Audit Logs, KOReader Sync.
  - Rà soát và sửa các sai lệch nhỏ trong tài liệu (ví dụ thông tin về PDF cover, yêu cầu phiên bản Go trong `deployment.md`).
  - Bổ sung mục **Client Setup Guides** hướng dẫn từng bước kết nối Kobo, KOReader, Mihon/Tachiyomi, WebDAV, Calibre Companion, VBook.

---

## Phần 2: Tính năng mới mở rộng

- [ ] **7. Read-Along / Ghép cặp eBook + Audiobook (hỗ trợ EPUB3 Media Overlays `.smil`)**
  - Cho phép liên kết một Audiobook với một eBook trong thư viện.
  - Hỗ trợ chuẩn EPUB3 Media Overlays (`.smil`): vừa nghe giọng đọc thật vừa highlight đồng bộ theo câu/đoạn.
  - Cho phép chuyển đổi liền mạch giữa chế độ nghe và đọc tiếp tại đúng vị trí.

- [ ] **8. Từ điển nội bộ (Offline Dictionary StarDict / MDX) & Sổ từ vựng (Vocabulary Builder)**
  - Hỗ trợ nạp và tra cứu từ điển đơn từ (IPA, từ loại, nghĩa gốc, ví dụ) chạy được offline trong PWA.
  - Tích hợp nút 1-click lưu từ vựng kèm câu ngữ cảnh vào sổ từ vựng cá nhân và đồng bộ sang Anki (`.apkg` / AnkiConnect).

- [ ] **9. Chia sẻ Collection / Read List & Book Clubs nhẹ**
  - Thêm chế độ `visibility` (`private` / `shared` / `public`) cho `collections` và `read_lists`.
  - Cho phép chia sẻ lộ trình đọc chung cho gia đình / nhóm bạn và tuỳ chọn chia sẻ highlight trong nhóm đọc (Book Club).

- [ ] **10. Book Requests / Wishlist cho môi trường multi-user**
  - Cho phép người dùng gửi yêu cầu thêm sách/truyện mới (tích hợp tìm kiếm metadata nhanh từ Google Books / OpenLibrary / AniList sẵn có).
  - Xây dựng luồng Admin duyệt yêu cầu, đánh dấu hoàn thành và tự động gửi thông báo qua Webhook / Email.

- [ ] **11. Hỗ trợ chạy dưới Subpath (`BASE_PATH`)**
  - Hỗ trợ cấu hình `BASE_PATH` (ví dụ `example.com/novelhub`) xuyên suốt từ Vite build base path, Fiber router prefix, cookie path đến các redirect/link nội bộ (OPDS, Kobo, WebDAV).
  - Cập nhật tài liệu reverse proxy (`docs/*/reverse-proxy.md`).

- [ ] **12. File Watcher thời gian thực cho thư mục Inbox (`fsnotify`)**
  - Theo dõi thư mục `data/inbox/` theo thời gian thực để tự động import ngay khi thả file vào.
  - Giữ cơ chế debounce 10 giây tránh đọc nhầm file đang copy dở và xử lý an toàn song song với job định kỳ.

- [ ] **13. Trợ lý AI tùy chọn Local-First (Opt-in BYOK / Ollama)**
  - Tắt mặc định, giữ triết lý local-first; cho phép người dùng/Admin kết nối Ollama hoặc endpoint chuẩn OpenAI.
  - Hỗ trợ tóm tắt nhanh *"Previously on..."* không spoiler khi quay lại bộ truyện dài, tra cứu thông tin nhân vật tính đến chương hiện tại, hoặc gợi ý metadata/tags cho sách thiếu thông tin.
