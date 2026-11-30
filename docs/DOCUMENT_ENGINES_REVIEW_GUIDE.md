# NovelHub Document Engines & Readers Review Guide (`pdfdoc`, `worddoc`, `deckdoc`, `griddoc`)

Tài liệu này tổng hợp đầy đủ bản đồ file Backend (Pure-Go engines, `pkg/ebookparse`, `internal/` Reader API) và Frontend (`web/` Readers), kèm liên kết đối chiếu tới các repository gốc của **ArtCraft / storytold** trên GitHub và danh sách file mẫu / lệnh kiểm thử để agent review đọc và đối chiếu nhanh chóng.

---

## 1. Tổng quan Commit & Upstream Repositories (`storytold`)

| Engine Package | Formats hỗ trợ | Commit | Upstream Reference (`storytold`) | Reader Stage trên FE |
| :--- | :--- | :--- | :--- | :--- |
| `pkg/pdfdoc` | `.pdf` | `c967f2a` | [`storytold/pdfcraft`](https://github.com/storytold/pdfcraft) | `PdfReader` (`pdfjs-dist` + BE FTS/metadata/cover) |
| `pkg/worddoc` | `.docx`, `.docm`, `.dotx`, `.dotm`, `.doc`, `.odt`, `.ott`, `.fodt`, `.rtf` | `eca8b7d` | [`storytold/wordcraft`](https://github.com/storytold/wordcraft) | Semantic HTML Reader (`ReaderWorkspace`) |
| `pkg/deckdoc` | `.pptx`, `.pptm`, `.potx`, `.potm`, `.ppsx`, `.ppsm`, `.ppt`, `.pot`, `.pps`, `.odp`, `.otp`, `.fodp` | `df3d2bf` | [`storytold/deckcraft`](https://github.com/storytold/deckcraft) | `DeckReader` (`/api/v1/reader/:id/deck`) |
| `pkg/griddoc` | `.xlsx`, `.xlsm`, `.xltx`, `.xltm`, `.xlsb`, `.xls`, `.xlt`, `.ods`, `.ots`, `.fods`, `.csv`, `.tsv`, `.tab`, `.slk`, `.sylk` | `af16d8a` | [`storytold/gridcraft`](https://github.com/storytold/gridcraft) | `GridReader` (`/api/v1/reader/:id/grid`) |
| Shared Binary/XML/Format Crates | OLE2/CFB, MS-OFFCRYPTO, Binary DOC/PPT/XLS, ODF, CSV/SYLK, DrawingML, SpreadsheetML | — | [`storytold/craft-libs`](https://github.com/storytold/craft-libs) | Dùng chung bởi 4 app upstream |

> **Lưu ý khi fetch GitHub trên Windows PowerShell 5.1**: luôn dùng `curl.exe -sL` (không dùng `curl`, vì `curl` mặc định alias sang `Invoke-WebRequest`), và nối lệnh bằng `;` thay vì `&&`.

---

## 2. Chi tiết từng Engine Pure-Go & Mapping Upstream

### A. `pkg/pdfdoc` ↔ [`storytold/pdfcraft`](https://github.com/storytold/pdfcraft)

Thư viện parse PDF thuần Go (không dùng cgo/poppler/pdfcpu ngoài), phục vụ tách metadata, TOC/outline, render SVG cover trang 1, trích xuất text/FTS có lọc watermark/header/footer lặp lại, stream filters và giải mã encryption.

| File trong `pkg/pdfdoc/` | Tác dụng chính | Tham chiếu bên `storytold/pdfcraft` |
| :--- | :--- | :--- |
| `pkg/pdfdoc/lexer.go` | Tokenizer PDF cấp thấp (numbers, strings literal/hex, names `/...`, arrays, dicts, streams, comments) | [`crates/cos`](https://github.com/storytold/pdfcraft/tree/main/crates/cos) |
| `pkg/pdfdoc/object.go` | Kiểu dữ liệu COS objects (`Null`, `Bool`, `Int`, `Real`, `Name`, `String`, `Array`, `Dict`, `Stream`, `Ref`) & resolver | [`crates/cos`](https://github.com/storytold/pdfcraft/tree/main/crates/cos) |
| `pkg/pdfdoc/xref.go` | Đọc Classic XRef tables, XRef streams (`/Type /XRef`), hybrid XRef, incremental updates, trailer | [`crates/cos`](https://github.com/storytold/pdfcraft/tree/main/crates/cos) |
| `pkg/pdfdoc/parser.go` | Parser tài liệu PDF top-level (`Open`, `ParseBytes`), indirect object resolution & page tree traversal | [`crates/cos`](https://github.com/storytold/pdfcraft/tree/main/crates/cos), [`crates/model`](https://github.com/storytold/pdfcraft/tree/main/crates/model) |
| `pkg/pdfdoc/crypt.go` | Kiểm tra & giải mã `/Encrypt` (Standard R2–R6 RC4 40/128-bit & AES-128/AES-256, `/StmF`/`/StrF`, user/owner key) | [`crates/crypt`](https://github.com/storytold/pdfcraft/tree/main/crates/crypt) |
| `pkg/pdfdoc/filters.go` | Giải nén stream filters: `FlateDecode` (+ PNG/TIFF Predictors), `ASCIIHexDecode`, `ASCII85Decode`, `LZWDecode`, `RunLengthDecode` | [`crates/filters`](https://github.com/storytold/pdfcraft/tree/main/crates/filters) |
| `pkg/pdfdoc/filters_ccitt.go` | Giải mã ảnh đen trắng Fax `CCITTFaxDecode` (Group 3 1D/2D & Group 4) | [`crates/filters`](https://github.com/storytold/pdfcraft/tree/main/crates/filters) |
| `pkg/pdfdoc/font.go` & `pkg/pdfdoc/font_tables.go` | Parse `/Font` (Type0/CIDFont, Type1, TrueType, Type3), bảng glyph chuẩn (WinAnsi/MacRoman/PDFDoc/Symbol), `/Encoding` `/Differences`, `/ToUnicode` CMap (`beginbfchar`/`beginbfrange`) | [`crates/fonts`](https://github.com/storytold/pdfcraft/tree/main/crates/fonts), [`crates/content`](https://github.com/storytold/pdfcraft/tree/main/crates/content) |
| `pkg/pdfdoc/content.go` | Content stream interpreter (`BT`/`ET`, `Tj`/`TJ`/`'`/`"`, `cm`/`Tm`/`Td`/`TD`/`T*`, CTM graphics state stack, `Do` XObject) | [`crates/content`](https://github.com/storytold/pdfcraft/tree/main/crates/content) |
| `pkg/pdfdoc/layout.go` | Layout text reconstruction (ghép ký tự thành word/line/paragraph, đọc nhiều cột, lọc lặp header/footer/watermark giữa các trang, reading order) | [`crates/content`](https://github.com/storytold/pdfcraft/tree/main/crates/content), [`crates/export`](https://github.com/storytold/pdfcraft/tree/main/crates/export) |
| `pkg/pdfdoc/images.go` | Trích xuất XObject Images & ghép JPEG/PNG/raw bitmap + tạo ảnh cover hoặc thumbnail SVG trang đầu | [`crates/render`](https://github.com/storytold/pdfcraft/tree/main/crates/render) |
| `pkg/pdfdoc/document.go` | Public API: Metadata (`/Info` + XMP), Outlines (`/Outlines`), `ExtractText`, `RenderCoverSVG`, `SearchText`, `PageCount` | [`crates/engine`](https://github.com/storytold/pdfcraft/tree/main/crates/engine), [`crates/model`](https://github.com/storytold/pdfcraft/tree/main/crates/model) |
| `pkg/pdfdoc/budget.go` | Giới hạn an toàn chống zip-bomb / stream bomb / recursion depth | [`crates/cos`](https://github.com/storytold/pdfcraft/tree/main/crates/cos) |
| `pkg/pdfdoc/pdfdoc_test.go`, `pdfdoc_advanced_test.go` | Unit tests + integration test trên PDF mã hóa, CMap, CCITT, predictors, layout đa cột | [`crates/testkit`](https://github.com/storytold/pdfcraft/tree/main/crates/testkit) |

**Kết nối Backend & Frontend cho PDF**:
- `pkg/ebookparse/pdf/pdf.go` & `pdf_test.go` — Wrapper `ebookparse.Parser` dùng `pkg/pdfdoc`.
- `internal/services/maintenanceService.go` & `maintenanceService_pdf_fts_test.go` — Tích hợp FTS repair/indexing cho PDF.
- `pkg/ebookconv/pdf_roundtrip_test.go` — Kiểm thử chuyển đổi PDF.
- `web/src/components/reader/PdfReader.tsx`, `PdfPageCanvas.tsx`, `PdfToolbar.tsx`, `PdfReader.test.tsx` — PDF reader dùng `pdfjs-dist`.
- `web/src/lib/pdfWorker.ts`, `web/src/lib/pdfTheme.ts`, `web/src/lib/pdfTheme.test.ts`, `web/src/types/pdf.ts`.
- `web/vite.config.ts`, `web/package.json` (`pdfjs-dist`).

---

### B. `pkg/worddoc` ↔ [`storytold/wordcraft`](https://github.com/storytold/wordcraft)

Thư viện đọc tài liệu Word chuẩn hóa sang mô hình IR thống nhất rồi render semantic HTML + SVG cover cho trình đọc NovelHub.

| File trong `pkg/worddoc/` | Tác dụng chính | Tham chiếu bên `storytold/wordcraft` |
| :--- | :--- | :--- |
| `pkg/worddoc/model.go` | Domain IR cho Word (`Document`, `Section`, `Paragraph`, `Run`, `Table`, `Footnote`, `Comment`, `ImageAsset`, styles) | [`crates/engine`](https://github.com/storytold/wordcraft/tree/main/crates/engine), [`crates/layout`](https://github.com/storytold/wordcraft/tree/main/crates/layout) |
| `pkg/worddoc/open.go` | `Open` / `ParseBytes` tự động sniff magic signature (OLE2 vs ZIP vs Flat XML `.fodt` vs `{\rtf`) + `ReadAsset` | [`crates/formats`](https://github.com/storytold/wordcraft/tree/main/crates/formats), [`crates/engine`](https://github.com/storytold/wordcraft/tree/main/crates/engine) |
| `pkg/worddoc/docx.go` & `docx_styles.go` | Đọc OOXML `.docx`/`.docm`/`.dotx`/`.dotm` (`document.xml`, `styles.xml`, `numbering.xml`, `footnotes.xml`, `endnotes.xml`, `comments.xml`, `header`/`footer`, DrawingML images, relationships) | [`crates/docx`](https://github.com/storytold/wordcraft/tree/main/crates/docx) |
| `pkg/worddoc/docbin_fib.go` | Giải mã MS-DOC binary header **FIB** (File Information Block `FibBase`, `FibRgLw97`, `FibRgFcLcb97` pointers sang Table/WordDocument/Data streams) | [`crates/docbin`](https://github.com/storytold/wordcraft/tree/main/crates/docbin) (và `craft-doc` trong `craft-libs`) |
| `pkg/worddoc/docbin_sprm.go` | Giải mã **SPRM** (Single Property Modifiers — CHP/PAP/TAP/SEP) & FKP property pages | [`crates/docbin`](https://github.com/storytold/wordcraft/tree/main/crates/docbin) |
| `pkg/worddoc/docbin.go` | MS-DOC `.doc` parser hoàn chỉnh qua OLE2 `mscfb` (`Clx` Piece Table, compressed vs UTF-16LE FCs, `PlcfBtePapx`/`Chpx`, tables, lists, pictures) | [`crates/doc`](https://github.com/storytold/wordcraft/tree/main/crates/doc), [`crates/docbin`](https://github.com/storytold/wordcraft/tree/main/crates/docbin) |
| `pkg/worddoc/odt.go` | Đọc OpenDocument `.odt`/`.ott` (ZIP) và `.fodt` (Flat XML): styles/parent-styles, headings, lists, tables, footnotes, annotations, embedded media | [`crates/formats`](https://github.com/storytold/wordcraft/tree/main/crates/formats) |
| `pkg/worddoc/rtf.go` | Parser RTF state machine (`\fonttbl`, `\colortbl`, `\stylesheet`, `\ansicpg` codepage, Unicode `\uN` + `\uc`, `\bin`, `\pict`, tables, lists, footnotes) | [`crates/formats`](https://github.com/storytold/wordcraft/tree/main/crates/formats) |
| `pkg/worddoc/resolve.go` & `render.go` | Style cascade resolver (Normal → style → numbering → direct run/para props), split chapters theo Heading, render semantic HTML & cover SVG | [`crates/render`](https://github.com/storytold/wordcraft/tree/main/crates/render), [`crates/layout`](https://github.com/storytold/wordcraft/tree/main/crates/layout) |
| `pkg/worddoc/*_test.go` | `docx_test.go`, `docbin_test.go`, `resolve_test.go`, `rtf_odt_test.go`, `samples_integration_test.go` (test trực tiếp trên `sample_file/`) | [`crates/validate`](https://github.com/storytold/wordcraft/tree/main/crates/validate) |

**Kết nối `pkg/ebookparse` & Frontend cho Word**:
- `pkg/ebookparse/docx/docx.go`, `docx_test.go` (đọc `.docx`, `.docm`, `.dotx`, `.dotm`)
- `pkg/ebookparse/doc/doc.go`, `doc_text.go`, `doc_test.go` (đọc `.doc`)
- `pkg/ebookparse/odt/odt.go`, `odt_test.go` (đọc `.odt`, `.ott`, `.fodt`)
- `pkg/ebookparse/rtf/rtf.go`, `rtf_test.go` (đọc `.rtf`)

---

### C. `pkg/deckdoc` ↔ [`storytold/deckcraft`](https://github.com/storytold/deckcraft)

Thư viện đọc bài thuyết trình PowerPoint / OpenDocument Presentation thành JSON slide-scene graph đầy đủ hình khối vector/DrawingML, gradient, bảng biểu, biểu đồ, SmartArt/group transforms, audio/video/ảnh nhúng và ghi chú diễn giả.

| File trong `pkg/deckdoc/` | Tác dụng chính | Tham chiếu bên `storytold/deckcraft` |
| :--- | :--- | :--- |
| `pkg/deckdoc/model.go` | Domain model bài thuyết trình (`Deck`, `Slide`, `Element`, `Fill`, `Stroke`, `Shadow`, `TextBody`/`Paragraph`/`Run`, `Table`, `Chart`, `RenderDeckDTO`) | [`crates/model`](https://github.com/storytold/deckcraft/tree/main/crates/model) |
| `pkg/deckdoc/open.go` | Auto-detect magic bytes (`D0 CF` OLE2 vs `PK` ZIP PPTX/ODP vs `<office:document` FODP) + `ReadAsset` trực tiếp trong ZIP | [`crates/format`](https://github.com/storytold/deckcraft/tree/main/crates/format) |
| `pkg/deckdoc/pptx_styles.go` | Theme parser (`theme1.xml`), `clrMap`/color scheme/tint/shade/lumMod/lumOff, text style inheritance (`master → layout → placeholder → shape`) | [`crates/color`](https://github.com/storytold/deckcraft/tree/main/crates/color), [`crates/pptx`](https://github.com/storytold/deckcraft/tree/main/crates/pptx) |
| `pkg/deckdoc/drawingml.go` | Bộ hình học DrawingML (`presetGeom` > 100 preset shapes sang SVG path + `custGeom` custom bezier/arc paths + adjust values `avLst`) | [`crates/geom`](https://github.com/storytold/deckcraft/tree/main/crates/geom), `craft-drawingml` |
| `pkg/deckdoc/pptx.go` | OOXML PresentationML parser (`.pptx`/`.pptm`/`.potx`/`.potm`/`.ppsx`/`.ppsm`): slideMasters, slideLayouts, hidden slides, groups `grpSp` transform, tables, charts (`chart*.xml`), notes, media assets | [`crates/pptx`](https://github.com/storytold/deckcraft/tree/main/crates/pptx) |
| `pkg/deckdoc/pptbin.go` & `pptbin_odraw.go` | MS-PPT Binary (`.ppt`/`.pot`/`.pps`) qua `mscfb`: Record walker (`Current User`, `PowerPoint Document`, `Pictures`), `PersistDirectory`, Atom texts (`TextCharsAtom`/`TextBytesAtom`), master/slide atoms, OfficeArt `Escher`/`ODraw` shape/group/anchor/blip records | [`crates/ppt`](https://github.com/storytold/deckcraft/tree/main/crates/ppt) |
| `pkg/deckdoc/odp.go` | OpenDocument Presentation (`.odp`/`.ots`/`.fodp`): `styles.xml` master-page, `content.xml` `draw:page`, frames, text/lists, tables, SVG paths, `draw:image`, presentation notes | [`crates/format`](https://github.com/storytold/deckcraft/tree/main/crates/format) |
| `pkg/deckdoc/render.go` | `ToRenderDTO` (rewrite asset URL thành `/api/v1/reader/:id/asset/...`), `RenderSlideHTML` (OPDS/FTS/fallback), `RenderCoverSVG` | [`crates/render`](https://github.com/storytold/deckcraft/tree/main/crates/render) |
| `pkg/deckdoc/*_test.go` | `drawingml_test.go`, `pptx_test.go`, `pptbin_test.go`, `odp_test.go`, `samples_integration_test.go` | Upstream unit/fixture tests |

**Kết nối Backend & Frontend cho Presentation**:
- `pkg/ebookparse/presentation/presentation.go`, `presentation_test.go`
- `internal/dtos/response/deck.go` (`DeckDocumentResponse`)
- `internal/routes/readerRoutes.go` (`GET /:id/deck`)
- `internal/controllers/readerController.go` (`GetDeck`) & `internal/controllers/deck_api_test.go`
- `internal/services/bookService.go`, `bookService_reader.go` (`GetPresentationDeck` + `CacheKeyReaderDeck`)
- `web/src/types/deck.ts` & `web/src/hooks/useDeckQuery.ts`
- `web/src/components/reader/DeckReader.tsx`, `DeckSlideCanvas.tsx`, `DeckToolbar.tsx`, `DeckChartSvg.tsx`, `DeckReader.test.tsx`

---

### D. `pkg/griddoc` ↔ [`storytold/gridcraft`](https://github.com/storytold/gridcraft)

Thư viện đọc bảng tính thuần Go hỗ trợ đầy đủ 15 đuôi file bảng tính (OOXML, XLSB nhị phân, XLS BIFF8, ODF, CSV/TSV và SYLK), tách DTO từng sheet + phân trang theo cửa sổ dòng (`row_start`/`row_limit`).

| File trong `pkg/griddoc/` | Tác dụng chính | Tham chiếu bên `storytold/gridcraft` |
| :--- | :--- | :--- |
| `pkg/griddoc/model.go` | Workbook/Sheet/Sparse Row & Cell IR, Styles/Borders, Merges, FreezePane, Charts, Images, `RenderWorkbookDTO`, helpers `ColToLetters`/`ParseCellRef`/`ParseRangeRef`, budgets an toàn | [`crates/core`](https://github.com/storytold/gridcraft/tree/main/crates/core), [`crates/model`](https://github.com/storytold/gridcraft/tree/main/crates/model) |
| `pkg/griddoc/numfmt.go` | Bộ định dạng số Excel: built-in `0..49`, ngày 1900 (gồm leap-year serial 60) & 1904, 4-section & điều kiện `[>x]`/`[<x]`, màu `[Red]`/`[ColorN]`, currency `[$USD-409]`, accounting, percentage, fraction, scientific/engineering, elapsed `[h]:mm:ss` & `mmss.0` | [`crates/numfmt`](https://github.com/storytold/gridcraft/tree/main/crates/numfmt) |
| `pkg/griddoc/xlsx_styles.go` | Parse `theme1.xml` (`lt1/dk1/lt2/dk2` slot order + HSL tint) và `styles.xml` (deferred post-pass color resolution để giữ `<indexedColors>`, `fonts`, `fills`, `borders`, `cellXfs`, `alignment`) | [`crates/xlsx/src/styles.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/styles.rs), [`theme.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/theme.rs) |
| `pkg/griddoc/xlsx.go` | Đọc `.xlsx`/`.xlsm`/`.xltx`/`.xltm` streaming XML: `sharedStrings`, `sharedFormula` A1 shifting quote/identifier-aware, `<c t="d">` ISO dates, merges, freeze panes, tables, legacy + threaded comments, hyperlinks, drawings & charts (bar/col/line/pie/doughnut/area/scatter) | [`crates/xlsx/src/read.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/read.rs), [`sheet_read.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/sheet_read.rs), [`chart.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/chart.rs), [`drawing.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/drawing.rs) |
| `pkg/griddoc/xlsb.go` | Reader BIFF12 nhị phân cho `.xlsb` (`BrtBundleSh`, `BrtBookView`, `BrtSSTItem`, `BrtFmt`/`BrtXF`, `BrtRowHdr` bit `fDyZero`/`fUnsynced`, `BrtColInfo`, 29-byte `BrtPane`, `BrtCell*`/`BrtFmla*`, RK decoder) | [`crates/xlsx/src/xlsb.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/xlsb.rs) |
| `pkg/griddoc/xlsbin.go` | Reader MS-XLS BIFF8 (`.xls`/`.xlt`) qua `mscfb`: chống file encrypt `FILEPASS`, `SST` + `CONTINUE` compression-flag mid-string, ISO-8859-1 compressed strings, custom `PALETTE` post-pass, `FONT` index 4, `XF`, `WINDOW2`+`PANE`, `RK`/`MULRK`/`MULBLANK`/`FORMULA`+`SHRFMLA`+`STRING` | [`crates/xlsx/src/xls.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/xls.rs) |
| `pkg/griddoc/ods.go` | Đọc `.ods`/`.ots` (ZIP) & `.fods` (Flat XML): an toàn trước LibreOffice `number-rows-repeated="1048576"`, alignment khi skip repeat, `covered-table-cell`, `<text:s>`/`<text:tab>`/`<text:line-break>`, borders, parent styles, dates/durations, formula cleanup | [`crates/xlsx/src/ods.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/ods.rs) |
| `pkg/griddoc/delimited.go` | Đọc `.csv`/`.tsv`/`.tab` (UTF-8/16 BOM & CP1252, `sep=`, delimiter sniffing, `DateRule` MDY/DMY/Conflict theo cột, giữ ZIP/SKU `0` đầu mà không chặn ngày `01/15/2026`) và `.slk`/`.sylk` (SYLK `ID/P/F/C/E`, R1C1 → A1 tokenizer) | [`crates/xlsx/src/csv.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/csv.rs), [`crates/engine/src/io/sylk.rs`](https://github.com/storytold/gridcraft/blob/main/crates/engine/src/io/sylk.rs) |
| `pkg/griddoc/open.go` & `render.go` | Auto-detect magic signature (ưu tiên `.csv`/`.tsv` trước SYLK), `ReadAsset`, `ToRenderDTO` cửa sổ dòng, `RenderSheetHTML`, rune-safe `RenderCoverSVG` | [`crates/xlsx/src/lib.rs`](https://github.com/storytold/gridcraft/blob/main/crates/xlsx/src/lib.rs), [`crates/engine/src/io.rs`](https://github.com/storytold/gridcraft/blob/main/crates/engine/src/io.rs) |
| `pkg/griddoc/griddoc_test.go` | Unit tests + regression tests + test trên 4 file mẫu 5.000 dòng (`XLSX`, `XLS`, `ODS`, `CSV`) | `crates/numfmt/src/tests.rs`, `crates/xlsx/src/tests/` |

**Kết nối Backend & Frontend cho Spreadsheet**:
- `pkg/ebookparse/spreadsheet/spreadsheet.go` & `spreadsheet_test.go`
- `pkg/ebookparse/csv/csv.go` & `csv_test.go`
- `internal/dtos/request/book.go` (`ReaderGridQueryDto`), `internal/dtos/response/grid.go` (`GridDocumentResponse`)
- `internal/routes/readerRoutes.go` (`GET /:id/grid`), `internal/controllers/readerController.go` (`GetGrid`), `readerController_grid_test.go`
- `internal/services/bookService.go`, `bookService_reader.go` (`GetSpreadsheet` + `gridWbLRU` + `CacheKeyReaderGrid`), `bookService_reader_grid_test.go`
- `web/src/types/grid.ts`, `web/src/hooks/useGridQuery.ts`
- `web/src/components/reader/GridReader.tsx`, `GridCanvas.tsx` (virtualized grid, unclipped merge overlay, zoom theo dimension, frozen headers, internal links), `GridToolbar.tsx`, `GridFormulaBar.tsx`, `GridSheetTabs.tsx`, `GridChartsPanel.tsx`, `gridUtils.ts`, `GridReader.test.tsx`

---

## 3. Các file tích hợp chung toàn dự án

- **Parser Registry & Archive Support**:
  - `pkg/ebookparse/registry.go` (`IsAllowedBookFormat` chứa toàn bộ đuôi file của 4 engine)
  - `pkg/ebookparse/archivebook/archivebook.go` (giải nén và chọn parser cho file nén `.zip`)
  - `cmd/api/server.go`, `cmd/deepaudit/main.go`, `cmd/parsecheck/main.go` (đăng ký đầy đủ format vào `ebookparse.Registry`)
- **Backend Reader Infrastructure**:
  - `pkg/constants/cache_keys.go` (`CacheKeyReaderDeck`, `CacheKeyReaderGrid`)
  - `internal/routes/readerRoutes.go` (`/:id/deck`, `/:id/grid`, `/:id/asset/*`, `/:id/chapter/:chapterId`, `/:id/file`)
  - `internal/controllers/readerController.go` (`rawFileContentType`, `GetDeck`, `GetGrid`, `GetChapter`, `GetAsset`)
- **Frontend Shared Integration**:
  - `web/src/pages/reader/ReaderWorkspace.tsx` (lazy-load `PdfReader`, `DeckReader`, `GridReader`; đồng bộ tiến độ `location_type: "pdf" | "deck" | "grid"`; TOC sidebar jump)
  - `web/src/components/reader/index.ts` (KHÔNG export `DeckReader`/`GridReader` để giữ `React.lazy` tách chunk)
  - `web/src/services/readerService.ts` (`getDeck`, `getGrid`)
  - `web/src/types/index.ts`, `web/src/constants/index.ts` (`BOOK_FILE_ACCEPT`), `web/src/lib/bookDetail.ts` (`READABLE_FORMATS`), `web/src/lib/bookDetail.test.ts`
  - `web/src/pages/library/AdvancedSearchPage.tsx` (`defaultFormats`), `web/src/styles.css` (`.deck-*`, `.grid-*`), `web/public/locales/*.json` (đủ 16 ngôn ngữ)

---

## 4. File mẫu thực tế trong `sample_file/`

- **PDF**: các test tự sinh trong `pkg/pdfdoc/`
- **Word**: `sample_file/Báo_cáo_thực_tập.docx`, `file-sample_1MB.docx`, `file-sample_1MB.doc`, `file-sample_1MB.odt`, `file-sample_1MB.rtf`
- **Presentation**: `sample_file/sample-5.pptx`, `file_example_PPT_1MB.ppt`, `file_example_ODP_1MB.odp`
- **Spreadsheet**: `sample_file/file_example_XLSX_5000.xlsx`, `file_example_XLS_5000.xls`, `file_example_ODS_5000.ods`, `sample_file/sample-1.csv`

---

## 5. Lệnh chạy Audit & Kiểm thử (Windows PowerShell 5.1)

```powershell
# 1. Chạy toàn bộ Go unit + real-sample tests cho 4 engine và ebookparse
go test -count=1 -v ./pkg/pdfdoc/... ./pkg/worddoc/... ./pkg/deckdoc/... ./pkg/griddoc/...
go test -count=1 -v ./pkg/ebookparse/pdf/... ./pkg/ebookparse/docx/... ./pkg/ebookparse/doc/... ./pkg/ebookparse/odt/... ./pkg/ebookparse/rtf/... ./pkg/ebookparse/presentation/... ./pkg/ebookparse/spreadsheet/... ./pkg/ebookparse/csv/... ./pkg/ebookparse/archivebook/...

# 2. Chạy API & service tests cho Deck/Grid & PDF FTS
go test -count=1 -v ./internal/controllers/... -run "TestReaderControllerGet(Grid|Deck)"
go test -count=1 -v ./internal/services/... -run "TestBookServiceGetSpreadsheet|TestMaintenanceService"

# 3. Build kiểm tra tất cả binaries
go build ./cmd/api ./cmd/deepaudit ./cmd/parsecheck

# 4. Kiểm tra cấm encoding/json & raw SQL (AGENTS.md)
Select-String -Path "pkg\pdfdoc\*.go","pkg\worddoc\*.go","pkg\deckdoc\*.go","pkg\griddoc\*.go","internal\services\bookService_reader.go","internal\controllers\readerController.go" -Pattern 'encoding/json'

# 5. Kiểm tra Frontend (Bun only)
cd web; bun run typecheck; bun run test -- --run; bun run build

# 6. Ví dụ fetch file upstream từ GitHub để đối chiếu
curl.exe -sL "https://raw.githubusercontent.com/storytold/gridcraft/main/crates/xlsx/src/xls.rs" | Select-Object -First 80
```

---

## 6. Checklist trọng tâm cho Agent Review

1. **Tuân thủ `AGENTS.md`**:
   - Tuyệt đối không dùng `encoding/json` hay `bytedance/sonic` (chỉ dùng `pkg/jsonx`).
   - Không inline SQL trong code ứng dụng.
   - Backend 3 lớp strict (`Controller -> Service -> pkg/...`), cache RAM dùng `s.assetCache.GetOrLoad` + key tại `pkg/constants/cache_keys.go`.
   - Frontend: toàn bộ interface/type đặt trong `web/src/types/`, mọi UI string qua `t(...)` đồng bộ đủ 16 file `web/public/locales/*.json`, không lỗi chunking `React.lazy`.
2. **An toàn & Chống DoS**:
   - Kiểm tra cap ZIP entries, tổng dung lượng giải nén, độ sâu lồng XML/COS, `SafeHyperlink` (chặn `javascript:`/`vbscript:`), path traversal trong `GetAsset`/`ReadAsset`.
3. **Độ chính xác so với upstream & file mẫu**:
   - PDF: decrypt R2–R6, CMap `ToUnicode`, CCITT Fax, lọc watermark/header/footer trong `ExtractText`.
   - Word: Piece table FC/CP compression, SPRM tables/lists, OOXML style cascade, RTF codepage + Unicode.
   - Deck: Theme/tint colors, DrawingML preset/custom geometry, BIFF PPT Escher/ODraw, ODP master styles, chart data caches.
   - Grid: Excel `numfmt` (currencies/dates/conditionals), BIFF8 `SST`+`CONTINUE` & `WINDOW2`/`PANE`, XLSB 29-byte `BrtPane`, ODS `number-rows-repeated`/`number-columns-repeated` bounds, CSV BOM/delimiter/DateRule & SYLK R1C1→A1, Frontend virtualization + merged overlay + zoom scroll.
