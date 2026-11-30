package services

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"

	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/archivebook"
	csvparser "novelhub/pkg/ebookparse/csv"
)

func TestBookServiceGetSpreadsheetAndCache(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "grid_reader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	booksDir := t.TempDir()
	fileRepo, err := repositories.NewBookFileRepository(booksDir)
	if err != nil {
		t.Fatal(err)
	}

	reg := ebookparse.NewRegistry()
	reg.Register(csvparser.NewParser(), "csv", "tsv", "tab")
	bookRepo := repositories.NewBookDBRepository(db, cache.NewRamCache())
	assetCache, err := cache.NewByteCache(0, constants.NormalCacheDuration)
	if err != nil {
		t.Fatal(err)
	}

	svc := NewBookService(bookRepo, nil, nil, fileRepo, reg, database.NewTxManager(db), nil, nil, nil, assetCache)

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-grid', 'GridLib')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('book-grid', 'lib-grid', 'CSV Ledger', 'ready')`); err != nil {
		t.Fatal(err)
	}

	csvBody := "Account,Balance\nOperating,1200.50\nSavings,3400.00\nReserve,950.25\n"
	saved, err := fileRepo.SaveBook(context.Background(), "book-grid", "ledger.csv", strings.NewReader(csvBody))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO book_files (id, book_id, path, format, size_bytes, mod_time) VALUES ('bf-grid', 'book-grid', ?, 'csv', ?, ?)`,
		saved.Path, saved.SizeBytes, saved.ModTime.Format("2006-01-02 15:04:05"),
	); err != nil {
		t.Fatal(err)
	}

	// First fetch parses file & populates assetCache
	sheet0 := 0
	dto, err := svc.GetSpreadsheet(context.Background(), "book-grid", "bf-grid", &sheet0, 1, 2)
	if err != nil {
		t.Fatalf("GetSpreadsheet failed: %v", err)
	}
	if dto.Format != "csv" || dto.SheetCount != 1 || dto.Sheet == nil {
		t.Fatalf("unexpected DTO metadata: %+v", dto)
	}
	if dto.Sheet.TotalRows != 4 || dto.Sheet.RowStart != 1 || dto.Sheet.RowCount != 2 || !dto.Sheet.HasMore {
		t.Fatalf("unexpected row windowing: %+v", dto.Sheet)
	}

	// Delete file from disk to prove second identical call serves directly from assetCache!
	if err := os.Remove(saved.Path); err != nil {
		t.Fatal(err)
	}
	cachedDTO, err := svc.GetSpreadsheet(context.Background(), "book-grid", "bf-grid", &sheet0, 1, 2)
	if err != nil {
		t.Fatalf("GetSpreadsheet cache hit failed: %v", err)
	}
	if cachedDTO.Sheet == nil || cachedDTO.Sheet.RowCount != 2 || cachedDTO.Sheet.Rows[0].Cells[0].Display != "Operating" {
		t.Fatalf("unexpected cached DTO payload: %+v", cachedDTO.Sheet)
	}
}

func TestBookServiceGetSpreadsheetSingleflightLRUAndAssetsStrip(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "grid_reader_sfg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	booksDir := t.TempDir()
	fileRepo, err := repositories.NewBookFileRepository(booksDir)
	if err != nil {
		t.Fatal(err)
	}
	bookRepo := repositories.NewBookDBRepository(db, cache.NewRamCache())
	// Intentionally pass nil assetCache so every paginated request enters buildDTO -> tests singleflight & gridWbLRU directly!
	svc := NewBookService(bookRepo, nil, nil, fileRepo, ebookparse.NewRegistry(), database.NewTxManager(db), nil, nil, nil, nil).(*bookService)

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-sfg', 'GridSFG')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('book-sfg', 'lib-sfg', 'Multi', 'ready')`); err != nil {
		t.Fatal(err)
	}

	// Save 5 workbooks (> 4 maxCachedWorkbooks) including an XLSX with an embedded image asset
	makeXLSXBytes := func(label string) []byte {
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		add := func(name, content string) {
			w, _ := zw.Create(name)
			_, _ = w.Write([]byte(content))
		}
		add("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/></Types>`)
		add("_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`)
		add("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S1" sheetId="1" r:id="rId1"/></sheets></workbook>`)
		add("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
		add("xl/worksheets/sheet1.xml", fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>%s-1</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>%s-2</t></is></c></row></sheetData><drawing r:id="rD"/></worksheet>`, label, label))
		add("xl/worksheets/_rels/sheet1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rD" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`)
		add("xl/drawings/drawing1.xml", `<?xml version="1.0" encoding="UTF-8"?><xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:row>0</xdr:row></xdr:from><xdr:ext cx="952500" cy="952500"/><xdr:pic><xdr:blipFill><a:blip r:embed="rI"/></xdr:blipFill><xdr:spPr/></xdr:pic></xdr:oneCellAnchor></xdr:wsDr>`)
		add("xl/drawings/_rels/drawing1.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rI" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/img.png"/></Relationships>`)
		add("xl/media/img.png", "binary-png-bytes")
		_ = zw.Close()
		return b.Bytes()
	}

	for i := 0; i < 5; i++ {
		bfID := fmt.Sprintf("bf-%d", i)
		saved, err := fileRepo.SaveBook(context.Background(), "book-sfg", fmt.Sprintf("w%d.xlsx", i), bytes.NewReader(makeXLSXBytes(fmt.Sprintf("F%d", i))))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(
			`INSERT INTO book_files (id, book_id, path, format, size_bytes, mod_time) VALUES (?, 'book-sfg', ?, 'xlsx', ?, ?)`,
			bfID, saved.Path, saved.SizeBytes, saved.ModTime.Format("2006-01-02 15:04:05"),
		); err != nil {
			t.Fatal(err)
		}
	}

	// Concurrent calls for bf-0 must coalesce via singleflight and produce exactly 1 LRU entry with Assets cleared!
	sheet0 := 0
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(rowOff int) {
			defer wg.Done()
			dto, derr := svc.GetSpreadsheet(context.Background(), "book-sfg", "bf-0", &sheet0, rowOff%2, 1)
			if derr != nil {
				errs <- derr
				return
			}
			if dto.Sheet == nil || dto.Sheet.RowCount != 1 {
				errs <- fmt.Errorf("unexpected dto sheet: %+v", dto.Sheet)
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for derr := range errs {
		t.Fatalf("concurrent GetSpreadsheet error: %v", derr)
	}

	svc.gridWbMu.Lock()
	if len(svc.gridWbLRU) != 1 {
		svc.gridWbMu.Unlock()
		t.Fatalf("expected 1 deduplicated gridWbLRU entry after concurrent loads, got %d", len(svc.gridWbLRU))
	}
	if svc.gridWbLRU[0].wb.Assets != nil {
		svc.gridWbMu.Unlock()
		t.Fatalf("expected wb.Assets to be nil inside gridWbLRU to bound memory")
	}
	svc.gridWbMu.Unlock()

	// Load bf-1..bf-4 so bf-0 is evicted when capacity = 4
	for i := 1; i < 5; i++ {
		if _, err := svc.GetSpreadsheet(context.Background(), "book-sfg", fmt.Sprintf("bf-%d", i), &sheet0, 0, 2); err != nil {
			t.Fatal(err)
		}
	}
	svc.gridWbMu.Lock()
	defer svc.gridWbMu.Unlock()
	if len(svc.gridWbLRU) != 4 {
		t.Fatalf("expected gridWbLRU capped at 4 entries, got %d", len(svc.gridWbLRU))
	}
	if !strings.Contains(svc.gridWbLRU[0].key, "|bf-4|") {
		t.Errorf("expected most-recent entry bf-4 at index 0, got %s", svc.gridWbLRU[0].key)
	}
	for _, entry := range svc.gridWbLRU {
		if strings.Contains(entry.key, "|bf-0|") {
			t.Errorf("expected least-recently-used entry bf-0 to be evicted, still present: %v", svc.gridWbLRU)
		}
	}
}

func TestBookServiceZipUnwrapAndGetAssetForbidden(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "grid_int.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	booksDir := t.TempDir()
	fileRepo, err := repositories.NewBookFileRepository(booksDir)
	if err != nil {
		t.Fatal(err)
	}

	reg := ebookparse.NewRegistry()
	reg.Register(archivebook.NewParser("zip"), "zip")
	bookRepo := repositories.NewBookDBRepository(db, cache.NewRamCache())
	svc := NewBookService(bookRepo, nil, nil, fileRepo, reg, database.NewTxManager(db), nil, nil, nil, nil)

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-int', 'IntLib')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('book-int', 'lib-int', 'Zipped Grid', 'ready')`); err != nil {
		t.Fatal(err)
	}

	// Build ZIP wrapping a CSV + a disguised extensionless SVG payload + legitimate binary text asset
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	addZip := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	addZip("reports/ledger.csv", "Item,Qty\nBooks,5\n")
	addZip("payload.bin", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	_ = zw.Close()

	saved, err := fileRepo.SaveBook(context.Background(), "book-int", "bundle.zip", bytes.NewReader(zbuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO book_files (id, book_id, path, format, size_bytes, mod_time) VALUES ('bf-zip', 'book-int', ?, 'zip', ?, ?)`,
		saved.Path, saved.SizeBytes, saved.ModTime.Format("2006-01-02 15:04:05"),
	); err != nil {
		t.Fatal(err)
	}

	// 1. GetSpreadsheet unwraps zip entry cleanly (INT-01)
	s0 := 0
	dto, err := svc.GetSpreadsheet(context.Background(), "book-int", "bf-zip", &s0, 0, 10)
	if err != nil {
		t.Fatalf("GetSpreadsheet zip unwrap failed: %v", err)
	}
	if dto.Format != "csv" || dto.Sheet == nil || len(dto.Sheet.Rows) != 2 || dto.Sheet.Rows[1].Cells[0].Display != "Books" {
		t.Fatalf("unexpected zipped CSV dto: %+v", dto)
	}

	// 2. GetAsset rejects active extension AND octet-stream SVG payload with apperrors.ErrForbidden (403, not 500!) (INT-02)
	if _, err := svc.GetAsset(context.Background(), "book-int", "evil.svg", "bf-zip"); !errors.Is(err, apperrors.ErrForbidden) {
		t.Errorf("GetAsset(.svg) err = %v, want apperrors.ErrForbidden", err)
	}
	if _, err := svc.GetAsset(context.Background(), "book-int", "payload.bin", "bf-zip"); !errors.Is(err, apperrors.ErrForbidden) {
		t.Errorf("GetAsset(extensionless <svg>) err = %v, want apperrors.ErrForbidden", err)
	}
}
