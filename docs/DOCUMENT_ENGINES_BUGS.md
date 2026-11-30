# Document Engines — Danh sách Bug & Hạng mục Cần Sửa

Tài liệu tổng hợp toàn bộ bug, lỗ hổng bảo mật/DoS, sai lệch so với `storytold` (`pdfcraft`, `wordcraft`, `deckcraft`, `gridcraft`, `craft-libs`), và các vấn đề tích hợp Frontend/Backend/Tests cần xử lý cho 4 module `pkg/pdfdoc`, `pkg/worddoc`, `pkg/deckdoc`, `pkg/griddoc`.

> **Quy ước mức độ ưu tiên:**
> - **P0 (Critical):** Crash/panic, OOM DoS từ input nhỏ, Stored XSS / URL scheme injection, sai/hỏng dữ liệu cốt lõi hoặc vỡ JSON response.
> - **P1 (High / Medium):** Thiếu resource budget (ZIP/XML/OLE/formula bomb), sai lệch fidelity lớn so với `storytold` & đặc tả, race condition / lỗi API tích hợp.
> - **P2 (Low / Hygiene / Tests):** Hiệu năng & UX Frontend, tuân thủ `AGENTS.md`, test coverage gaps, dead code & pre-existing controller failures.

---

## Mục lục nhanh theo Priority

- **P0 — Đã hoàn thành (`[x]`):** `PDF-01`–`PDF-02`, `WORD-01`–`WORD-03`, `DECK-01`–`DECK-03`, `GRID-01`–`GRID-02`
- **P1 — Đã hoàn thành (`[x]`):** `PDF-03`–`PDF-07`, `WORD-04`–`WORD-11`, `DECK-04`–`DECK-07`, `GRID-03`–`GRID-09`, `INT-01`–`INT-02`
- **P2 — Đã hoàn thành (`[x]`):** `PDF-08`–`PDF-09`, `DECK-08`, `GRID-10`–`GRID-11`, `TEST-01`–`TEST-02`

---

## 1. Module `pkg/pdfdoc` (vs `storytold/pdfcraft` & `craft-libs/crates/pdf`)

### P0
- [x] **`PDF-01` [Critical — Corruption] CCITT black run `60` trùng tiền tố `57` & `58`**
  - **Vị trí:** `pkg/pdfdoc/filters_ccitt.go:78-79`
  - **Chi tiết:** Mã black run `60` (`"000000101100"`) là tiền tố (prefix) của `57` (`"0000001011000"`) và `58` (`"0000001011001"`), gây match sai và làm hỏng dữ liệu giải mã fax khi gặp run 57/58.
  - **Đã sửa:** Chuẩn hóa mã ITU-T T.4 black run `57` -> `"000001011000"` và `58` -> `"000001011001"` trong `filters_ccitt.go`; thêm `TestCCITTBlackRun57_58_60PrefixFreeAndDecode` xác minh toàn bộ bảng không trùng prefix và decode chính xác 57/58/60.

- [x] **`PDF-02` [Critical — OOM DoS] TIFF Predictor 2 vượt kiểm tra tràn gây cấp phát ~2 GiB**
  - **Vị trí:** `pkg/pdfdoc/filters.go:163-175, 211-214`
  - **Chi tiết:** Với `Predictor=2, Colors=1, BitsPerComponent=1, Columns=268435456`, điều kiện `cols > (1<<28)/(colors*bpc)` cho qua, sau đó `samples := make([]int, cols*colors)` cấp phát 268.4M `int` (~2 GiB RAM) chỉ từ một stream zlib 1-2 byte.
  - **Đã sửa:** Kiểm tra `rowBytes64` và buffer mẫu `cols * colors` theo `MaxStreamDecodeBytes` / `budget.checkAlloc(...)` (ngay cả khi `budget == nil`), chuyển `samples` sub-byte từ `[]int` sang `[]byte` và skip nếu `len(data) < rowBytes`; thêm test `TIFFPredictor2SubByteHugeColumns`.

### P1
- [x] **`PDF-03` [High — Data Loss] Hybrid `/XRefStm` bị classic `xrefFree` che khuất**
  - **Vị trí:** `pkg/pdfdoc/xref.go:136-142, 219-221, 319-321`
  - **Chi tiết:** Classic xref table ghi `xrefFree` (`f`) trước khi đọc `/XRefStm`; khi `parseXRefStreamAt` gặp `exists` thì `continue`, làm mất object nén trong `/ObjStm`. (Đối chiếu `craft-libs/crates/pdf/src/cos/document/xref.rs:171-178`: chỉ bỏ qua `hybrid` nếu `primary` không phải `None | Free`).
  - **Đã sửa:** `parseClassicXRef` trả về `addedFree` và `parseXRefStreamAt` cho phép hybrid `/XRefStm` cùng revision ghi đè entry `xrefFree`; thêm test trong `TestPDFP1HybridXRefBudgetsASCII85CryptAndContentLayout`.

- [x] **`PDF-04` [High — DoS Budgets] Filter chain, `decodeFlate` retry 3x, `readLimited` budget leak, CCITT `Columns`, `ObjStm` offset-0**
  - **Vị trí:**
    - `pkg/pdfdoc/filters.go:12-52` (không giới hạn độ dài `/Filter` chain; upstream giới hạn chain tối đa).
    - `pkg/pdfdoc/filters.go:86-104, 106-137` (`readLimited` chỉ trừ `totalDecoded` khi decode thành công dưới `maxBytes`; `decodeFlate` thử lại tới 3 lần cả khi lần 1 đã trả `ErrDecodeBudget`).
    - `pkg/pdfdoc/filters.go:465-501` (`RunLength`/`LZW` cũng chỉ charge `reserveStreamBytes` ở cuối khi thành công).
    - `pkg/pdfdoc/filters_ccitt.go:242-261` (`Columns <= 1<<24` cấp phát hai buffer `refLine`/`curLine` tới 16 MiB/mỗi buffer dù stream chỉ có vài byte).
    - `pkg/pdfdoc/document.go:315-345` (`loadObjectStream` truyền `budget=nil` vào `newParser` và cho phép 500k cặp trỏ trùng về cùng offset `0`).
  - **Đã sửa:** Giới hạn `maxFilterChainDepth = 8`, dừng retry `decodeFlate` khi gặp `ErrDecodeBudget`, charge `totalDecoded` qua `checkStreamOutLimit`/`readLimited`, giới hạn `maxCCITTColumns = 1<<18`, thêm `maxParserASTNodes = 2_000_000` và khử trùng lặp `parsedByOff` trong `loadObjectStream`.

- [x] **`PDF-05` [High — Compatibility/Format] `decodeASCII85` thiếu `<~` và overflow check ở tuple cuối**
  - **Vị trí:** `pkg/pdfdoc/filters.go:399-456`
  - **Chi tiết:** Gặp `<~` mở đầu bị báo lỗi ký tự không hợp lệ; tuple cuối 2..4 byte padding `'u'` chưa kiểm tra `val > 0xFFFFFFFF` (`uuuu~>`).
  - **Đã sửa:** Skip `<~` mở đầu và kiểm tra `val > 0xFFFFFFFF` cho tuple cuối `decodeASCII85`; kiểm chứng qua `PDF05_ASCII85PrefixAndTrailingOverflow`.

- [x] **`PDF-06` [High — Crypt] R2–R6 password encoding, `/CF/<name>/Length` & silent crypt fallback**
  - **Vị trí:** `pkg/pdfdoc/crypt.go:64-83, 155-206, 528-579`
  - **Chi tiết:** Bỏ qua `/CF/<name>/Length` khi `V=4`; hạ `/CFM` không hỗ trợ về `cryptNone`; `padPassword` chỉ lấy raw UTF-8 byte mà thiếu **PDFDocEncoding** (R2–R4) và **SASLprep** RFC 4013 (R5–R6) (đối chiếu `craft-libs/crates/pdf/src/crypt.rs:540-584`); `decryptObject` nuốt lỗi từ `decryptBytes`.
  - **Đã sửa:** Thêm `cryptUnsupported`, tôn trọng V4 `/CF/<name>/Length`, bổ sung `encodePDFDocPassword` & `saslPrepPassword` (NFKC + RFC 3454), sửa R3/R4 owner short-key hash `ownerKey[:keyLen]` và trả lỗi từ `decryptObject`.

- [x] **`PDF-07` [Medium — Text/Layout Fidelity] `/ExtGState /Font` bị mất khi `Q`, `/ActualText ()` rỗng, `skipInlineImage` `EI`, `ExtractSections` lệch index ảnh, `winAnsiEncoding[0xAD]`**
  - **Vị trí:**
    - `pkg/pdfdoc/content.go:225-261` (lưu `gs` không giữ resolved font ref cho `/gs`, nên `Q` reset `curFont = nil` nếu `gs.fontName == ""`).
    - `pkg/pdfdoc/content.go:288-293` (`/ActualText ()` rỗng không đặt `hasActualText = true` để thay/ẩn glyph bên trong).
    - `pkg/pdfdoc/content.go:538-545` (inline image có byte ngẫu nhiên khớp delimiter+`EI`+delimiter dừng sớm).
    - `pkg/pdfdoc/layout.go:133-156` (index ảnh fallback có thể lệch thứ tự nếu có ảnh lỗi bị skip).
    - `pkg/pdfdoc/font_tables.go:234` (`winAnsiEncoding[0xAD]`).
  - **Đã sửa:** Lưu `gsFontKey` trong `graphicsState`, hỗ trợ `/ActualText ()` rỗng ẩn glyph bên trong, kiểm tra token PDF ASCII hợp lệ sau `EI`, dùng `extractImagesWithKeys()` trong `layout.go`, chuẩn hóa `winAnsiEncoding[0xAD] = '-'`.

### P2
- [x] **`PDF-08` [P2 — Frontend Memory & Perf] `PdfReader` leak worker (`cleanup` vs `destroy`) & re-render 5 canvas khi lật trang**
  - **Vị trí:** `web/src/components/reader/PdfReader.tsx:124, 162, 182-194`; `web/src/components/reader/PdfPageCanvas.tsx:111`
  - **Chi tiết:** Gọi `doc.cleanup?.()` thay vì `doc.destroy?.()` khi unmount/đổi file; `handlePageDimensions` phụ thuộc `[currentPage]` khiến effect của `PdfPageCanvas` re-render toàn bộ 5 trang đang mount mỗi khi cuộn qua trang mới.
  - **Đã sửa:** Bổ sung `destroyPdfDocument` gọi `.destroy()` (fallback `.cleanup()`) cùng `setPdfDoc(null)` khi unmount/hủy; bỏ phụ thuộc `[currentPage]` ở `handlePageDimensions` (đọc `currentPageRef` + sync `pageDimsMap` qua `useEffect`) và ổn định `onPageDimensionsRef` trong `PdfPageCanvas.tsx`; kiểm chứng qua `PdfReader.test.tsx`.

- [x] **`PDF-09` [P2 — `AGENTS.md` Type Hygiene] Inline TypeScript interfaces trong 4 file PDF frontend**
  - **Vị trí:** `web/src/components/reader/PdfPageCanvas.tsx:9-17`, `web/src/components/reader/PdfToolbar.tsx:18-36`, `web/src/lib/pdfTheme.ts:62-66`, `web/src/lib/pdfWorker.ts:13-17`
  - **Đã sửa:** Di chuyển `FlatPdfOutlineItem`, `RawPdfOutlineNode`, `PdfPageCanvasProps`, `PdfToolbarProps` sang `web/src/types/pdf.ts` và re-export qua `web/src/types/index.ts`; pass `bun run typecheck`.

---

## 2. Module `pkg/worddoc` (vs `storytold/wordcraft` & `craft-libs`)

### P0
- [x] **`WORD-01` [Critical — Stored XSS] `normalizeHexColor` trả nguyên giá trị lạ & `TableCell.VAlign` chèn thô vào HTML `style=""`**
  - **Vị trí:** `pkg/worddoc/resolve.go:611-623`, `pkg/worddoc/docx.go:1239`, `pkg/worddoc/render.go:830-848`
  - **Chi tiết:** `normalizeHexColor` khi chuỗi không dài đúng 6 hex lại trả nguyên chuỗi `return c` đưa vào CSS `style="..."`; `docx.go:1239` gán thẳng `attrVal(t.Attr, "val")` vào `cell.VAlign` không kiểm tra danh sách hợp lệ rồi `render.go:839-847` ghép thẳng vào `style="..."` không escape, cho phép CSS injection / HTML attribute breakout XSS.
  - **Đã sửa:** Siết `normalizeHexColor` chỉ trả 6-hex hợp lệ (mở rộng an toàn 3-hex -> 6-hex) hoặc `""`, siết `sanitizeFontName`, và whitelist `VAlign` qua `parseTableCellVAlign`/`renderVAlignCSS` ở cả parse & render; thêm `TestHTMLSanitizationAndXSSPrevention` & `TestDOCXTableVAlignColorAndLinkSanitization`.

- [x] **`WORD-02` [Critical — Unsafe URL Scheme] `safeHref` dùng blacklist dễ bypass**
  - **Vị trí:** `pkg/worddoc/render.go:1027-1036`
  - **Chi tiết:** Dùng `strings.HasPrefix` blacklist (`javascript:`, `vbscript:`, `data:`) nên dễ bị qua mặt bằng `java\tscript:`, `java\nscript:`, đồng thời cho phép `file://`, `//`, `\\`.
  - **Đã sửa:** Thay bằng strict allowlist (`#...`, `http://` / `https://` có host, `mailto:` có recipient) và từ chối mọi ASCII control char (`< 0x20`, `0x7f`) trong `safeHref`; kiểm chứng qua `TestHTMLSanitizationAndXSSPrevention`.

- [x] **`WORD-03` [Critical — Crash/Panic DoS] RTF `\binN` tràn `int` gây panic slice âm**
  - **Vị trí:** `pkg/worddoc/rtf.go:286-297`
  - **Chi tiết:** Khi `\bin9223372036854775807`, `endPos := p.pos + param` tràn số nguyên âm, lọt qua `if endPos > n`, dẫn tới `p.src[p.pos:endPos]` panic runtime.
  - **Đã sửa:** Kiểm tra chống tràn `avail := n - p.pos; if skip > avail { skip = avail }` và giới hạn `p.pictBin` theo `MaxImageBytes`; thêm `TestRTFBinHugeParamNoOverflowPanic`.

### P1
- [x] **`WORD-04` [High — DoS Budgets] Thiếu file/ZIP/XML/RTF caps & biến chết `MaxXMLTokens`**
  - **Vị trí:** `pkg/worddoc/open.go:15, 47`; `pkg/worddoc/model.go:29`; `pkg/worddoc/odt.go:530-558`; `pkg/worddoc/rtf.go:397-400`; `pkg/worddoc/docx_styles.go:703`
  - **Đã sửa:** Thêm `pkg/worddoc/limits.go` cùng `MaxFileBytes`/`MaxZipEntries`/`MaxZipEntryBytes`/`MaxZipTotalBytes`/`MaxXMLDepth`/`MaxRTFGroupDepth` ở `model.go`, enforce `MaxXMLTokens` trên mọi `xml.Decoder`, giới hạn depth ODT/DOCX/RTF (`excessDepth`) và lọc `NaN`/`Inf` trên `w:sz`, `w:spacing`, `twipsAttr`, `odtLenPt`.

- [x] **`WORD-05` [Medium — DOCX Styles] Thứ tự `w:ascii` vs `w:asciiTheme` & `w:themeTint`/`w:themeShade` HSL vs Linear**
  - **Vị trí:** `pkg/worddoc/docx_styles.go:214-255, 681-694`
  - **Đã sửa:** Ưu tiên `asciiTheme` trước `ascii` và `hAnsiTheme` trước `hAnsi` theo ECMA-376 §17.3.2.26; bổ sung `applyThemeHSL` (`rgbToHSL`/`hslToRGB`) cho `resolveThemeColor`.

- [x] **`WORD-06` [Medium — FlatOPC] `parseFlatOPC` lỗi split Base64 & unescaped `xml.CharData`**
  - **Vị trí:** `pkg/worddoc/docx.go:177-205`
  - **Đã sửa:** Gom toàn bộ `<pkg:binaryData>` vào `strings.Builder` rồi decode khi gặp `</pkg:binaryData>` và escape CharData bằng `xml.EscapeText`.

- [x] **`WORD-07` [Medium — DOC Binary] `sprmTSetShd` lệch 1 byte RGB**
  - **Vị trí:** `pkg/worddoc/docbin.go:481-490`
  - **Đã sửa:** Tách `parseDocShd10RGB` đọc đúng 10-byte `Shd` từ `prl.operand[2:]` (`cvBack` 6:10 / `cvFore` 2:6 khi `ipat=1`).

- [x] **`WORD-08` [Medium — DOC Binary] `applyRowMetaToCells` hỏng chỉ số khi >=2 merge ngang & xóa cột cuối rỗng**
  - **Vị trí:** `pkg/worddoc/docbin.go:520-547`
  - **Đã sửa:** Bỏ push cell giả ở `buildDocBlocks` bằng `pendingNewCell`, không cắt `len(last.Blocks) == 0` ở `applyRowMetaToCells`, và duyệt `merges` theo thứ tự `first` giảm dần.

- [x] **`WORD-09` [Medium — RTF] `utf8.DecodeRuneInString` chạy trước `decodeSingleByteCodepage`**
  - **Vị trí:** `pkg/worddoc/rtf.go:334-355`
  - **Đã sửa:** Decode single-byte codepage cho byte `>= 0x80` khi codepage không phải UTF-8 (`65001`) hoặc unspecified (`0`); hỗ trợ `\cpg` và `\ansicpg65001`.

- [x] **`WORD-10` [Medium — ODT] List counter & multi-paragraph list item**
  - **Vị trí:** `pkg/worddoc/odt.go:443-450, 483-526`
  - **Đã sửa:** Xử lý `continue-numbering` / `continue-list` qua `resolveListOpenNumID` (cấp `NumID` mới nếu danh sách độc lập) và `itemParaSeen` cho `<text:list-item>` để chỉ đoạn đầu mang số/bullet; thêm `WordP1` tests.

- [x] **`WORD-11` [Medium — Adapter Gap] `pkg/ebookparse/docx` thiếu fallback bìa / xử lý lỗi đồng nhất & `doc_text.go` dead code**
  - **Vị trí:** `pkg/ebookparse/doc/doc_text.go` (312 dòng), `pkg/ebookparse/doc/doc_test.go:1-51`
  - **Đã sửa:** Bổ sung fallback `defaultcover.GenerateSVG` cho `pkg/ebookparse/docx`, xóa dead code `pkg/ebookparse/doc/doc_text.go` và cập nhật `pkg/ebookparse/doc/doc_test.go` test trực tiếp `doc.NewParser()`.

---

## 3. Module `pkg/deckdoc` (vs `storytold/deckcraft` & `craft-libs`)

### P0
- [x] **`DECK-01` [Critical — OOM DoS] `pptx.go` cấp phát không giới hạn từ `<c:pt idx="...">`**
  - **Vị trí:** `pkg/deckdoc/pptx.go:2292-2362`
  - **Chi tiết:** `curPtIdx` không bị chặn cận trên hay âm (`curPtIdx < 0 || curPtIdx >= MaxChartPoints`), nên một `<c:pt idx="2000000000"/>` làm vòng lặp `for len(chart.Categories) <= curPtIdx` / `for len(curSer.Values) <= curPtIdx` treo & OOM server (trong khi `griddoc/xlsx.go:1585,1597` đã chặn `idx < MaxChartPoints`).
  - **Đã sửa:** Thêm `MaxChartPoints = 10_000` ở `model.go`, tách helper `resolveIdx` với `hasPtIdx` kiểm tra `0 <= idx < MaxChartPoints` và chặn `NaN`/`Inf` chart floats ở `pptx.go`; thêm `TestPPTXChartPointIndexOverflowAndHyperlinkSanitization`.

- [x] **`DECK-02` [Critical — OOM DoS] `odp.go` `strings.Repeat(" ", c)` không giới hạn**
  - **Vị trí:** `pkg/deckdoc/odp.go:1701-1706`
  - **Chi tiết:** `<text:s text:c="2000000000"/>` gọi thẳng `strings.Repeat(" ", c)` cấp phát ~2 GB RAM (trong khi `worddoc/odt.go:562` đã giới hạn `v <= 1024`).
  - **Đã sửa:** Giới hạn `MaxODPSpaceCount = 1024` trong `odp.go`; thêm `TestODPSpaceRepeatBoundAndHyperlinkSanitization`.

- [x] **`DECK-03` [High/Critical — XSS / Unsafe Href] Thiếu `SafeHyperlink` ở PPTX, ODP, `render.go` và `DeckSlideCanvas.tsx`**
  - **Vị trí:** `pkg/deckdoc/pptx.go:1648-1651`, `pkg/deckdoc/odp.go:1691`, `pkg/deckdoc/render.go:276-280`, `web/src/components/reader/DeckSlideCanvas.tsx:307-319`
  - **Chi tiết:** `pptx.go` gán trực tiếp `rel.Target` khi `TargetMode="External"` (nhận cả `javascript:`/`data:`); `odp.go:1691` dùng `strings.HasPrefix(href, "http")` (nhận cả `http:foo`, trượt `HTTPS://`); cả `render.go` và React `DeckSlideCanvas` render trực tiếp `<a href={...}>` không lọc scheme.
  - **Đã sửa:** Thêm `deckdoc.SafeHyperlink` áp dụng ở `pptx.go`, `odp.go` và `render.go`; thêm `sanitizeSafeHref` trong `web/src/utils/readerHtml.ts` áp dụng cho cả `DeckSlideCanvas.tsx` lẫn `GridCanvas.tsx`, kèm unit test Go & Vitest (`readerHtml.test.ts`, `DeckReader.test.tsx`).

### P1
- [x] **`DECK-04` [High — DoS Budgets] Đệ quy `<draw:g>` vô hạn & vượt `MaxElementsPerSlide`; thiếu cap ZIP/OLE**
  - **Vị trí:** `pkg/deckdoc/odp.go:1031-1032`, `pkg/deckdoc/open.go:14-59`
  - **Đã sửa:** Thêm `MaxFileBytes`/`MaxZipEntries`/`MaxZipTotalBytes`/`MaxOLEStreams`, `readFileBounded`/`openZipReaderBounded` (cùng check `UncompressedSize64`), giới hạn `readPPTStreams`, và truyền `grpDepth` + `MaxElementsPerSlide` cho `parseODPPageChildren` / `parseODPPageWithNotes`.

- [x] **`DECK-05` [High — PPT Binary] `msosptToPreset` lệch hàng loạt shape ID**
  - **Vị trí:** `pkg/deckdoc/pptbin_odraw.go:190-232` (đối chiếu `craft-libs/crates/ppt-binary/src/geom.rs:59-72`)
  - **Đã sửa:** Đồng bộ toàn bộ bảng `msosptToPreset` (`58`=`star8`, `59`=`star16`, `66..73`, `76..135`, `176..200`) theo `craft-libs/crates/ppt-binary/src/geom.rs`.

- [x] **`DECK-06` [Medium — DrawingML Geometry] `custGeom` coordinate space, `arcTo` góc elip, `close` cursor & preset coverage**
  - **Vị trí:** `pkg/deckdoc/pptx_styles.go:1258-1301, 1490-1515`; `pkg/deckdoc/drawingml.go`
  - **Đã sửa:** Đánh giá `avLst`/`gdLst` theo không gian từng `<a:path w h>` (thêm `sqrt`/`mod`/`at2`/`cat2`/`sat2`), chuyển góc `arcTo` sang góc tham số elip `atan2(wR*sin, hR*cos)`, khôi phục `(curX, curY) = (subX, subY)` tại `<a:close/>`, và bổ sung thêm các preset SVG trong `drawingml.go`.

- [x] **`DECK-07` [Medium — PPTX Chart/Color/Placeholder] Single-pass `clrMap`, `<c:errBars>` val, multi-SmartArt & `noFill`**
  - **Vị trí:** `pkg/deckdoc/pptx.go` (`parsePPTXChart` 2274-2366, `clrMap` / placeholder resolution)
  - **Đã sửa:** Cô lập `<c:errBars>` trong `parseOOXMLChart`, pre-scan `clrMap`/`overrideClrMapping` bằng `scanClrMapAttrs`, lưu `tpl.Fill`/`tpl.Stroke` trước khi xóa `"none"`, và ưu tiên cặp `dataN.xml` -> `drawingN.xml` trong `findSmartArtDrawingPath`; thêm `deckdoc_p1_test.go`.

### P2
- [x] **`DECK-08` [P2 — Frontend Perf & Render Fidelity]**
  - **Vị trí:** `web/src/components/reader/DeckReader.tsx:331, 434, 469`; `web/src/components/reader/DeckChartSvg.tsx:68-84`; `web/src/types/deck.ts:143, 172`
  - **Đã sửa:** Bổ sung `PointColors` trong `pkg/deckdoc` + `point_colors` trong `DeckChartSvg` cho pie/doughnut slice + legend; hỗ trợ render đệ quy `kind === "group"` (`children` với prefix gradient ID độc lập) ở `DeckSlideCanvas.tsx`; thêm sliding-window virtualization (`DECK_VIRTUAL_THRESHOLD = 24`) ở `DeckReader.tsx` cho filmstrip/scroll/grid; kiểm chứng qua `go test ./pkg/deckdoc` & `DeckReader.test.tsx`.

---

## 4. Module `pkg/griddoc` (vs `storytold/gridcraft` & `craft-libs`)

### P0
- [x] **`GRID-01` [Critical — Runtime JSON Failure] `NaN` / `Inf` float lọt parser làm lỗi `jsonx.Marshal`**
  - **Vị trí:** `pkg/griddoc/xlsx.go:774, 1592`, `pkg/griddoc/ods.go:494, 913`, `pkg/griddoc/xlsx_styles.go:387`, `pkg/griddoc/xlsb.go:344`, `pkg/griddoc/xlsbin.go:581, 667`, `pkg/griddoc/delimited.go:430, 492`
  - **Chi tiết:** Không parser nào chặn `math.IsNaN(v) || math.IsInf(v, 0)` (cả cell number, chart `valSlots`, lẫn `<sz>`/`font-size` `+Inf`). Go JSON encoder (`jsonx.Marshal`) trả lỗi trên `NaN`/`Inf`, làm sập API `GetSpreadsheet` cho toàn bộ workbook chỉ vì 1 ô chứa `"Infinity"` (CSV) hay `<v>NaN</v>` (XLSX) hoặc `<sz val="+Inf"/>`.
  - **Đã sửa:** Thêm `isFiniteFloat`/`parseFiniteFloat` trong `model.go`, chặn mọi `NaN`/`Inf` (chuyển numeric cell lỗi sang `CellError` `#NUM!`, giữ CSV `"NaN"`/`"Infinity"`/`"1_000"` làm `CellString`, fallback style/chart/pane floats) xuyên suốt `xlsx.go`, `xlsx_styles.go`, `xlsb.go`, `xlsbin.go`, `ods.go`, `delimited.go`; kiểm chứng bằng `TestNonFiniteFloatsDoNotBreakJSONMarshal` với `jsonx.Marshal`.

- [x] **`GRID-02` [High/Critical — Signed Overflow & Style Loss] `ods.go` `number-rows-repeated` / `columns-repeated`**
  - **Vị trí:** `pkg/griddoc/ods.go:158-162, 185, 258, 287, 299, 432-464`
  - **Chi tiết:** (1) `strconv.Atoi` có thể nhận số sát `MaxInt` rồi `curRowIdx += rep` bị wrap **âm**; (2) điều kiện `!hasValue && (rep > 1 || cell.StyleIdx == 0)` (`ods.go:432-433`) xóa sạch định dạng nền/viền của ô trống lặp có style (`rep > 1`); (3) dữ liệu repeated không rỗng bị cắt im lặng tại `10000`/`256`.
  - **Đã sửa:** Thêm `parseODSRepeatCount` + `addBoundedCursor` chống tràn chỉ số hàng/cột và `odsHasVisibleCellStyle` giúp giữ ô trống lặp (`rep <= 256`) có fill/border thật trong khi vẫn bỏ qua filler `rep > 256` hay style không nền/viền (`ce1`); thêm `TestODSRepeatOverflowAndEmptyStyledCells`. (Lưu ý: phần còn lại của cắt lặp có giá trị `10000`/`256` không cảnh báo theo dõi tiếp ở `GRID-09`).

### P1
- [x] **`GRID-03` [High — DoS Budgets] Thiếu cap XML depth/nodes, Shared-Formula Bomb, `rawRecords` OOM, `SST` pre-alloc, `Open` size check**
  - **Vị trí:**
    - `pkg/griddoc/open.go:17` (`os.ReadFile` trước khi kiểm tra file size; flat FODS cũng chưa cap `MaxPartBytes`).
    - `pkg/griddoc/xlsx.go:692-702, 1500` & `ods.go` (thiếu `MaxXMLDepth`/`MaxXMLNodes` như `gridcraft/crates/xlsx/src/xml.rs`; shared formula không giới hạn tổng byte formula sinh ra như `sheet_read.rs:157`).
    - `pkg/griddoc/delimited.go:280-325` (`rawRecords` gom tới `1,048,576` dòng vào RAM *trước* khi gặp ngưỡng `MaxExpandedCells`; `strconv.ParseFloat` nhận `"1_000"`, `"NaN"`, `"Inf"`).
    - `pkg/griddoc/xlsbin.go:809-819` (`make([]string, 0, uniqueCount)` pre-allocate tới `2_000_000` string dựa vào uint32 untrusted trước khi đối chiếu kích thước stream).
  - **Đã sửa:** Bổ sung `boundedXMLDecoder` (`MaxXMLDepth=256`, `MaxXMLTokens=20_000_000`) cho toàn bộ XML decoder OOXML/ODF, giới hạn file `Open` (`MaxTotalDecompressedBytes`) & FODS/delimited (`MaxPartBytes`), giới hạn `MaxSharedFormulaBytes=16MiB`, ngắt sớm `parseDelimitedRecords` theo `MaxExpandedCells`, và cap pre-alloc `parseBIFF8SST` theo payload thực tế.

- [x] **`GRID-04` [High — Backend Concurrency & RAM] `gridWbLRU` thiếu `singleflight` và giữ nguyên `wb.Assets`**
  - **Vị trí:** `internal/services/bookService_reader.go:86-112`
  - **Đã sửa:** Dùng `s.gridWbSFG.Do(wbKey, ...)` (`singleflight.Group`), deduplicate khi ghi `s.gridWbLRU`, giải phóng `parsed.Assets = nil` khi đưa vào LRU phân trang, và kiểm chứng bằng `TestBookServiceGetSpreadsheetSingleflightLRUAndAssetsStrip`.

- [x] **`GRID-05` [Medium — XLSB/XLS Column Limit & Formula] Cắt `ColInfo` ở `< 1024`, thiếu `rgce` formula & record `BLANK` (`0x0201`)**
  - **Vị trí:** `pkg/griddoc/xlsb.go:289`, `pkg/griddoc/xlsbin.go:491`, `pkg/griddoc/xlsb.go:340-371`, `pkg/griddoc/xlsbin.go:565-670`
  - **Đã sửa:** Clamp `ColInfo` về `MaxCols-1`, skip khối `brtFRTBegin..brtFRTEnd` / `brtACBegin..brtACEnd` trong `walkBIFF12`, xử lý `biffBlank (0x0201)`, và thêm `biff_formula.go` giải mã công thức `rgce` BIFF8/BIFF12 & `biffShrFmla`/`SupBook`/`ExternSheet`/`Name`.

- [x] **`GRID-06` [Medium — XLS Border Color & Styles] `icv == 0` map thành `#000000` & thiếu `PATTERN != 1` / `textRotation` / `indent`**
  - **Vị trí:** `pkg/griddoc/xlsbin.go:212-264, 306-325` (đối chiếu `craft-libs/crates/xls/src/styles.rs:218-223, 271-279, 332-339`)
  - **Đã sửa:** Sửa `resolvePaletteColor` xử lý đúng Auto `icv==0`/`0x40`/`0x41`/`0x7FFF` mà vẫn giữ slot đen thật `palette[8]`, hỗ trợ `pattern >= 2` fill fallback `bgIdx -> fgIdx`, và đọc `Style.Rotation` / `Style.Indent`.

- [x] **`GRID-07` [Medium — XLSX Drawing/Formula/Comments] `twoCellAnchor`, `Table1[A1]`, `Author:\n` comments, `_xHHHH_`**
  - **Vị trí:** `pkg/griddoc/xlsx.go:879-1275, 1352-1434`
  - **Đã sửa:** Tính kích thước thật từ `<xdr:to>` + `Cols`/`RowHeights` sau khi đọc `<sheetData>`, bỏ qua ngoặc vuông `[...]` trong `shiftFormulaA1`, tước `"Author:"` ở legacy comments, giữ tên tác giả reply ở `threadedComments`, và thêm `decodeOOXMLXString` cho `_xHHHH_`.

- [x] **`GRID-08` [Medium — `numfmt.go` vs `gridcraft/crates/numfmt`] Loạt sai lệch format số/ngày/phân số**
  - **Vị trí:** `pkg/griddoc/numfmt.go:43, 59, 118-121, 212-254, 344-427, 434, 621-622, 1131, 1154-1173, 1205-1242, 1314`
  - **Đã sửa:** Đặt Builtin ID `14`/`22` thành `"m/d/yyyy"`/`"m/d/yyyy h:mm"`, `"green"` -> `#00FF00`, hỗ trợ `1/0/1900` và dịch `Weekday` cho serial `0..60`, áp dụng `useAbs` trước `IsDateFormat`, hỗ trợ `@` text section cho `CellString` (`formatTextCode`), bỏ qua ngoặc trong `"..."` ở điều kiện section, thêm exponent carry cho engineering sci (`1.0E+3`), dùng liên phân số `approximateFraction` + `fractionHasWholePlaceholder`, và bỏ `TrimSpace` ở `spliceFormattedNumber`/`spliceScientificOrFraction`.

- [x] **`GRID-09` [Medium — ODS & CSV/SYLK Fidelity]**
  - **Vị trí:** `pkg/griddoc/ods.go:544, 569, 612, 623`; `pkg/griddoc/delimited.go:20-30, 94-125, 234, 401, 528-931`
  - **Đã sửa:** ODS nhận `boolean-value="1"`, duration `P[nD]T...`, collapse XML whitespace chuẩn ODF trong `<text:p>` (giữ `<text:s>`/`tab`/`line-break`), và cảnh báo khi cắt repeated non-empty rows/cells; CSV BOM giữ UTF-8 thay vì rơi xuống cp1252, TSV bỏ `sep=`, ngưỡng năm 2 chữ số `<30` -> `20xx`/`19xx`, SYLK hỗ trợ `C;S` shared formula và không coi `"` làm quote trong `splitSYLKFields`.

### P2
- [x] **`GRID-10` [P2 — Frontend Virtualization & Freeze Panes]**
  - **Vị trí:** `web/src/components/reader/GridCanvas.tsx:131, 472, 536, 636`; `web/src/components/reader/GridReader.tsx:20-32, 135-152`
  - **Đã sửa:** Bổ sung `FrozenRows` & `CarryRows` trong `pkg/griddoc` (`ToRenderDTO`) giúp giữ hàng đóng băng (`r < freezeRowCount`) và merge bắc cầu qua trang khi `row_start > 0`; bổ sung virtualize cột ngang (`bodyStartCol..bodyEndCol` + flex spacer) trong `GridCanvas.tsx`; đồng bộ `pendingJumpRef` & điều hướng hàng/cột an toàn giữa các sheet (`#Sheet2!B200`) không bị reset `scrollTop`; kiểm chứng qua `pkg/griddoc` & `GridReader.test.tsx`.

- [x] **`GRID-11` [P2 — Frontend Chart Fidelity]**
  - **Vị trí:** `web/src/components/reader/GridChartsPanel.tsx:73, 157-178`
  - **Đã sửa:** Phân biệt hiển thị biểu đồ `area` (vùng `<polygon>` + viền `<polyline>`), `scatter` (các điểm `<circle>`), pie/doughnut tôn trọng màu tùy chỉnh `series[0].color`/`series[i].color`, hiển thị danh sách `sheet.tables` có thể bấm nhảy tới ô đầu bảng, và đồng bộ key i18n `reader.grid.tables_heading` trên toàn bộ 16 file locale; kiểm chứng qua `GridReader.test.tsx` & `ReaderSubcomponents.unmocked.test.tsx`.

---

## 5. Vấn đề tích hợp liên module (`INT-*` & `TEST-*`)

### P1
- [x] **`INT-01` [High — Archive Dispatch] `archivebook.go` & `ReaderWorkspace.tsx` thiếu format trong `.zip`**
  - **Vị trí:** `pkg/ebookparse/archivebook/archivebook.go:189, 253-278`; `web/src/pages/reader/ReaderWorkspace.tsx:658-670`
  - **Đã sửa:** Bổ sung đầy đủ `doc`, `docm..dotm`, `odt..fodt`, `pdf`, `pptx..fodp`, `xlsm..sylk` vào `readableArchiveFormats` + `parserForEntry`, xuất `ReadPrimaryEntryBytes` cho `GetPresentationDeck`/`GetSpreadsheet` giải nén `.zip` trước khi parse, và dùng `matchesReaderFormat` kiểm tra cả `chapter.content_path` trong `ReaderWorkspace.tsx` (`readerHtml.ts`).

- [x] **`INT-02` [Medium — HTTP Error Mapping & MIME] `GetAsset` trả 500 & re-detect không lọc lại; `rawFileContentType` thiếu PPTX/ODP**
  - **Vị trí:** `internal/services/bookService.go:1088-1113`; `internal/controllers/readerController.go:267-323`
  - **Đã sửa:** Đổi `GetAsset` sang `apperrors.New(apperrors.ErrForbidden, ...)` và chặn SVG/HTML/JS sau `http.DetectContentType` (qua `isActiveReaderAssetContent`), đồng thời bổ sung MIME cho `.pptx/.pptm/.potx/.potm/.ppsx/.ppsm/.ppt/.pot/.pps/.odp/.otp/.fodp` và `.docm/.dotx/.dotm/.ott/.fodt` trong `rawFileContentType`.

### P2
- [x] **`TEST-01` [P2 — Pre-existing Controller Failures] Sửa hoặc kiểm tra 2 test controller đang fail**
  - **Vị trí:** `internal/controllers/calibreServerController_test.go:187` (`TestCalibreServerController_GetContent`), `internal/controllers/opdsController_test.go:374, 397` (`TestOPDSController_V1CoverAndDownload`) — cả hai đều trả HTTP 403 thay vì 200.
  - **Đã sửa:** Tìm ra nguyên nhân gốc từ `fasthttp v1.80.0` trên Windows từ chối mọi đường dẫn tuyệt đối `C:/...` khi `SendFile` mặc định `osFS`; bổ sung shared helper `sendLocalFile` / `downloadLocalFile` dùng `os.DirFS` theo volume root trên Windows trong `internal/controllers/helper.go` và áp dụng đồng bộ tại các controller (`calibreServer`, `opds`, `book`, `reader`, `vbook`, `webdav`, `customization`, `kobo`, `komga`, `systemOperations`). `go test -count=1 ./internal/controllers/...` pass 100%.

- [x] **`TEST-02` [P2 — Security & Edge-case Tests Backlog]**
  - [x] **Đã xong nhóm P0 vectors:** CCITT `57/58/60`, TIFF Predictor 2 huge `cols`, RTF `\bin` overflow, `worddoc` XSS (`normalizeHexColor`, `VAlign`, `safeHref` `\t`), `deckdoc` `<c:pt idx="2e9">`, `<text:s text:c="2e9">`, PPTX/ODP `javascript:` link, `griddoc` `NaN`/`Inf` JSON marshal, `ods` integer wrap & empty styled repeat.
  - [x] **Đã xong nhóm P1 vectors:** `pdfdoc` hybrid XRef/filters/crypt/content, `worddoc` DoS/theme/DOC binary/RTF codepage/ODT numbering, `ebookparse/doc` `doc.NewParser()` + dọn `doc_text.go`, `deckdoc` ODP depth/MSOSPT/custGeom/chart/clrMap, `griddoc` DoS/XLS/XLSB/XLSX/`numfmt`/ODS/CSV/SYLK, `gridWbLRU` `singleflight` & eviction, `archivebook` & `GetAsset` `ErrForbidden` + `rawFileContentType`.
  - [x] **Còn lại (P2):** Bổ sung boundary tests cho `readerController_grid_test.go` (`sheet`/`row_start`/`row_limit`/404), mở rộng `GridReader.test.tsx` (freeze header & carry merge qua phân trang, virtualize 120 cột, keyboard nav, nhảy hyperlink giữa sheet), mở rộng `DeckReader.test.tsx` & `PdfReader.test.tsx` (group/pie colors/virtualization & worker destroy), và bổ sung `ReaderSubcomponents.unmocked.test.tsx` không mock bất kỳ module nào.
