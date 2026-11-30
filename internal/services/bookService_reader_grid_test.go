package services

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"novelhub/internal/repositories"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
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
