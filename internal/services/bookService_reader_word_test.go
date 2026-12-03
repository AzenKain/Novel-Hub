package services

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"novelhub/internal/repositories"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/docx"
)

func TestBookServiceGetWordDocumentAndCache(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "word_reader.db"))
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
	reg.Register(docx.NewParser(), "docx")
	bookRepo := repositories.NewBookDBRepository(db, cache.NewRamCache())
	assetCache, err := cache.NewByteCache(0, constants.NormalCacheDuration)
	if err != nil {
		t.Fatal(err)
	}

	svc := NewBookService(bookRepo, nil, nil, fileRepo, reg, database.NewTxManager(db), nil, nil, nil, assetCache)

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-word', 'WordLib')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('book-word', 'lib-word', 'Thesis DOCX', 'ready')`); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	add("word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>THANG LONG UNIVERSITY</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/><w:outlineLvl w:val="0"/></w:pPr><w:r><w:t>Chapter 1</w:t></w:r></w:p>
    <w:sectPr><w:pgSz w:w="11907" w:h="16840"/><w:pgMar w:left="1440" w:right="1440"/></w:sectPr>
  </w:body>
</w:document>`)
	_ = zw.Close()

	saved, err := fileRepo.SaveBook(context.Background(), "book-word", "thesis.docx", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO book_files (id, book_id, path, format, size_bytes, mod_time) VALUES ('bf-word', 'book-word', ?, 'docx', ?, ?)`,
		saved.Path, saved.SizeBytes, saved.ModTime.Format("2006-01-02 15:04:05"),
	); err != nil {
		t.Fatal(err)
	}

	dto, err := svc.GetWordDocument(context.Background(), "book-word", "bf-word")
	if err != nil {
		t.Fatalf("GetWordDocument failed: %v", err)
	}
	if dto.Format != "docx" || len(dto.Sections) == 0 {
		t.Fatalf("unexpected Word DTO: %+v", dto)
	}

	if err := os.Remove(saved.Path); err != nil {
		t.Fatal(err)
	}
	cachedDTO, err := svc.GetWordDocument(context.Background(), "book-word", "bf-word")
	if err != nil {
		t.Fatalf("GetWordDocument cache hit failed: %v", err)
	}
	if len(cachedDTO.Sections) != len(dto.Sections) {
		t.Fatalf("cached Word DTO section count mismatch: got %d want %d", len(cachedDTO.Sections), len(dto.Sections))
	}
}
