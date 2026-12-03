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

- [x] **3. Rà soát & cải thiện toàn diện các bộ parser định dạng file khác (`pkg/ebookparse`)**
  - Rà soát kết quả parse thực tế trên bộ dữ liệu kiểm thử tại `sample_file/` (metadata, bìa sách, mục lục/chương, ảnh nhúng, định dạng bảng/style/encoding tiếng Việt & đa ngôn ngữ).
  - Bổ sung bộ helper dùng chung (`pkg/ebookparse/encoding.go`, `zipbudget.go`, `html.go`, `textclean.go`, `defaultcover/generator.go`): hỗ trợ `UTF-8`/`UTF-16` BOM, `Windows-1252`/`CP1251`/`ISO-8859-1`, XML `CharsetReader`, cắt chuỗi an toàn theo rune cho tiếng Việt, sanitize HTML (`<script>`, `<iframe>`, `on*`, `javascript:`), chuẩn hóa MIME ảnh và giới hạn ngân sách giải nén ZIP.
  - Nhóm eBook (`mobi`, `epub`/`kepub`, `fb2`): hỗ trợ giải nén **HUFF/CDIC** & lọc byte thừa `ExtraDataFlags` trong MOBI/AZW, sửa lỗi `<head[^>]*>` làm mất 98% chương `<header>` trong KF8 (`anna-katharine-green_hand-and-ring.azw3`: từ 6 → **53 chương**), giải mã index `kindle:embed` base-32, tách luồng CSS/SVG `FDST`, trích xuất EXTH Language (`524`/locale) & encoding `1252`; lọc `<nav epub:type="landmarks">` khỏi EPUB3 TOC (`.kepub.epub`/`.epub` khớp 53 chương), cover wrapper XHTML, sửa OPF namespace `<opf:metadata>`; hỗ trợ giữ đúng thứ tự khối FB2 (`<epigraph>`, `<poem>/<stanza>`, `<cite>`, `<table>`, `<empty-line/>`, `<body name="notes">`, `windows-1251`, `<publish-info>`).
  - Nhóm Tài liệu & Markup (`tex`, `htmlfile`, `plain`, `doc`, `docx`, `odt`, `rtf`): nâng cấp parser LaTeX hỗ trợ ngoặc nhọn lồng nhau, comment `%` vs `\%`, `tabular`, `verbatim`, `description`, `\href{url}{text}`, `\input` sandbox qua `localfs.SafeJoin`; sanitize XSS & đọc `<meta charset>` trong `htmlfile`; tách chương Project Gutenberg/Markdown, đọc YAML frontmatter, bỏ qua ảnh trong fenced code blocks tại `plain`; chuẩn hóa preview theo rune tại `doc` và `rtf`.
  - Nhóm Lưu trữ, Truyện tranh & Audiobook (`archivebook`, `comic`, `audiobook`, `registry`): bổ sung đọc `.rar` / `.7z` và `.tex` trong `archivebook`, tự động fallback gallery truyện tranh cho file nén chỉ chứa ảnh; hỗ trợ `.cbt` nén gzip, tìm `ComicInfo.xml` không phân biệt hoa/thường & `FrontCover`, so sánh số lớn không tràn số; tích hợp `waxflow` Probe trong `audiobook` (MP3/M4A/M4B/FLAC/OGG/WAV/AAC) và đồng bộ đăng ký `.ogg`, `.wav`, `.aac` trên server & CLI audit.
  - Xây dựng đầy đủ unit tests + regression suite trên 31 file mẫu `sample_file/` (`cmd/parsecheck/main_test.go`, `pkg/ebookparse/...`).

- [x] **4. Cơ chế Database Migration an toàn trước khi public**
  - Khóa lại các file schema nền trong `db/schema/` và chuyển sang quy trình versioned migrations chỉ-thêm-mới (`ALTER TABLE`, đánh số version rõ ràng).
  - Cập nhật `pkg/database/db.go` để tự động chụp SQLite snapshot backup trước khi áp dụng migration mới (đảm bảo `docker compose pull` nâng cấp không mất dữ liệu).
  - Cập nhật tài liệu hướng dẫn nâng cấp an toàn trong `docs/`.

- [x] **5. Tách nhỏ `ReaderWorkspace.tsx` (~2.039 dòng)**
  - Tách logic ra các custom hooks chuyên biệt (`useReaderPagination`, `useReaderTTS`, `useReaderHighlights`, `useReaderSync`).
  - Tách các sub-view theo định dạng đọc để giảm rủi ro regression khi bảo trì và tuân thủ quy chuẩn modular trong `AGENTS.md`.
  - Đảm bảo `bun run typecheck`, `bun run build` và tests frontend pass sạch.

- [x] **6. Đồng bộ README, Docs & bổ sung Client Setup Guides**
  - Cập nhật `README.md` và `docs/` (đồng bộ các ngôn ngữ) bổ sung các tính năng hiện có nhưng chưa được liệt kê đầy đủ: Ambient Soundscapes, Inline Translation, Custom Themes, Webhooks, Audit Logs, KOReader Sync.
  - Rà soát và sửa các sai lệch nhỏ trong tài liệu (ví dụ thông tin về PDF cover, yêu cầu phiên bản Go trong `deployment.md`).
  - Bổ sung mục **Client Setup Guides** hướng dẫn từng bước kết nối Kobo, KOReader, Mihon/Tachiyomi, WebDAV, Calibre Companion, VBook.

---

## Phần 2: Tính năng mới mở rộng

- [x] **7. Read-Along / Ghép cặp eBook + Audiobook (hỗ trợ EPUB3 Media Overlays `.smil`)**
  - Cho phép liên kết một Audiobook với một eBook trong thư viện.
  - Hỗ trợ chuẩn EPUB3 Media Overlays (`.smil`): vừa nghe giọng đọc thật vừa highlight đồng bộ theo câu/đoạn.
  - Cho phép chuyển đổi liền mạch giữa chế độ nghe và đọc tiếp tại đúng vị trí.

- [ ] **8. Từ điển nội bộ (Offline Dictionary StarDict / MDX) & Sổ từ vựng (Vocabulary Builder)**
  - Hỗ trợ nạp và tra cứu từ điển đơn từ (IPA, từ loại, nghĩa gốc, ví dụ) chạy được offline trong PWA.
  - Tích hợp nút 1-click lưu từ vựng kèm câu ngữ cảnh vào sổ từ vựng cá nhân và đồng bộ sang Anki (`.apkg` / AnkiConnect).

- [x] **9. Chia sẻ Collection / Read List & Book Clubs nhẹ**
  - Thêm chế độ `visibility` (`private` / `shared` / `public`) cho `collections` và `read_lists`.
  - Cho phép chia sẻ lộ trình đọc chung cho gia đình / nhóm bạn và tuỳ chọn chia sẻ highlight trong nhóm đọc (Book Club).

- [x] **10. Book Requests / Wishlist cho môi trường multi-user**
  - Cho phép người dùng gửi yêu cầu thêm sách/truyện mới (tích hợp tìm kiếm metadata nhanh từ Google Books / OpenLibrary / AniList sẵn có).
  - Xây dựng luồng Admin duyệt yêu cầu, đánh dấu hoàn thành và tự động gửi thông báo qua Webhook / Email.

- [x] **11. Hỗ trợ chạy dưới Subpath (`BASE_PATH`)**
  - Hỗ trợ cấu hình `BASE_PATH` (ví dụ `example.com/novelhub`) xuyên suốt từ Vite build base path, Fiber router prefix, cookie path đến các redirect/link nội bộ (OPDS, Kobo, WebDAV).
  - Cập nhật tài liệu reverse proxy (`docs/*/reverse-proxy.md`).

- [x] **12. File Watcher thời gian thực cho thư mục Inbox (`fsnotify`)**
  - Theo dõi thư mục `data/inbox/` theo thời gian thực để tự động import ngay khi thả file vào.
  - Giữ cơ chế debounce 10 giây tránh đọc nhầm file đang copy dở và xử lý an toàn song song với job định kỳ.

- [ ] **13. Trợ lý AI tùy chọn Local-First (Opt-in BYOK / Ollama)**
  - Tắt mặc định, giữ triết lý local-first; cho phép người dùng/Admin kết nối Ollama hoặc endpoint chuẩn OpenAI.
  - Hỗ trợ tóm tắt nhanh *"Previously on..."* không spoiler khi quay lại bộ truyện dài, tra cứu thông tin nhân vật tính đến chương hiện tại, hoặc gợi ý metadata/tags cho sách thiếu thông tin.
