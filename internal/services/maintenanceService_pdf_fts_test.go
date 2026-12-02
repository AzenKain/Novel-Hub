package services

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"novelhub/internal/repositories"
	"novelhub/pkg/cache"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
	pdfparser "novelhub/pkg/ebookparse/pdf"
)

func buildMultiSectionTestPDF(t *testing.T) []byte {
	t.Helper()
	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R /Outlines 3 0 R >>`,
		`<< /Type /Pages /Kids [4 0 R 5 0 R] /Count 2 >>`,
		`<< /Type /Outlines /First << /Title (Section One) /Dest [4 0 R /Fit] /Next << /Title (Section Two) /Dest [5 0 R /Fit] >> >> >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 6 0 R >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 7 0 R >>`,
		`<< /Length 58 >>` + "\nstream\nBT /F1 12 Tf 72 700 Td (AlphaDragonFirstSectionToken) Tj ET\nendstream",
		`<< /Length 58 >>` + "\nstream\nBT /F1 12 Tf 72 700 Td (OmegaPhoenixSecondSectionToken) Tj ET\nendstream",
	}
	var out strings.Builder
	out.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objs)+1)
	for i, b := range objs {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, b)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return []byte(out.String())
}

func TestMaintenanceService_MultiSectionPDF_FTS5SyncAndCleanup(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "pdf_fts.db")+"?_pragma=foreign_keys(ON)&_pragma=trusted_schema(OFF)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	fileRepo, err := repositories.NewBookFileRepository(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bookRepo := repositories.NewBookDBRepository(db, cache.NewRamCache())
	reg := ebookparse.NewRegistry()
	reg.Register(pdfparser.NewParser(), "pdf")
	maint := NewMaintenanceService(bookRepo, fileRepo, nil, reg, database.NewTxManager(db))

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-pdf', 'PDF Lib')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('bk-pdf', 'lib-pdf', 'Two Section PDF', 'active')`); err != nil {
		t.Fatal(err)
	}
	pdfData := buildMultiSectionTestPDF(t)
	saved, err := fileRepo.SaveBook(ctx, "bk-pdf", "book.pdf", strings.NewReader(string(pdfData)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO book_files (id, book_id, path, format, size_bytes, mod_time) VALUES ('bf-pdf', 'bk-pdf', ?, 'pdf', ?, ?)`,
		saved.Path, saved.SizeBytes, saved.ModTime.Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO chapters (id, book_id, title, chapter_index, content_path) VALUES ('ch-pdf-0', 'bk-pdf', 'Two Section PDF', 0, ?)`,
		ebookparse.RawFileContentPath); err != nil {
		t.Fatal(err)
	}

	if err := maint.IndexBook(ctx, "bk-pdf"); err != nil {
		t.Fatalf("IndexBook: %v", err)
	}

	liveChapters, err := bookRepo.ListChaptersByBook(ctx, "bk-pdf")
	if err != nil || len(liveChapters) != 1 {
		t.Fatalf("expected 1 live chapter for PDF, got %+v err=%v", liveChapters, err)
	}

	// Both Section 1 AND Section 2 terms must be searchable inside the book!
	for _, term := range []string{"AlphaDragonFirstSectionToken", "OmegaPhoenixSecondSectionToken"} {
		hits, err := bookRepo.SearchFTSInBook(ctx, "bk-pdf", term)
		if err != nil {
			t.Fatalf("SearchFTSInBook(%q): %v", term, err)
		}
		if len(hits) != 1 || hits[0].ChapterID != liveChapters[0].ID {
			t.Fatalf("expected 1 SearchFTSInBook hit for %q linked to %s, got %+v", term, liveChapters[0].ID, hits)
		}
	}

	// Verify exact rowid alignment between fts_chapters and chapters.
	var syncedCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM fts_chapters f JOIN chapters c ON c.rowid = f.rowid WHERE f.book_id = 'bk-pdf' AND f.chapter_id = c.id`).Scan(&syncedCount); err != nil {
		t.Fatal(err)
	}
	if syncedCount != 1 {
		t.Fatalf("expected 1 synced rowid+chapter_id FTS entry, got %d", syncedCount)
	}

	// Re-indexing must NOT duplicate FTS rows.
	if err := maint.IndexBook(ctx, "bk-pdf"); err != nil {
		t.Fatalf("re-IndexBook: %v", err)
	}
	var ftsCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM fts_chapters WHERE book_id = 'bk-pdf'`).Scan(&ftsCount); err != nil {
		t.Fatal(err)
	}
	if ftsCount != 1 {
		t.Fatalf("expected exactly 1 FTS row after re-index (no orphans/duplicates), got %d", ftsCount)
	}

	// DeleteFTSBook must clean up 100% of rows with 0 orphaned FTS entries.
	if err := bookRepo.DeleteFTSBook(ctx, "bk-pdf"); err != nil {
		t.Fatalf("DeleteFTSBook: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM fts_chapters WHERE book_id = 'bk-pdf'`).Scan(&ftsCount); err != nil {
		t.Fatal(err)
	}
	if ftsCount != 0 {
		t.Fatalf("expected 0 FTS rows after DeleteFTSBook, got %d", ftsCount)
	}
}

type spyMultiChapterParser struct {
	spine         []ebookparse.ChapterData
	plainChapters []ebookparse.ChapterData
	getChCalls    int
	plainCalls    int
}

func (s *spyMultiChapterParser) ParseMetadata(string) (*ebookparse.BookMetadata, error) {
	return &ebookparse.BookMetadata{Title: "Spy Book"}, nil
}
func (s *spyMultiChapterParser) ParseSpine(string) ([]ebookparse.ChapterData, error) {
	return s.spine, nil
}
func (s *spyMultiChapterParser) ParseBook(string) (*ebookparse.BookData, error) {
	return &ebookparse.BookData{Metadata: ebookparse.BookMetadata{Title: "Spy Book"}, Chapters: s.spine}, nil
}
func (s *spyMultiChapterParser) GetChapterContent(string, string) (string, error) {
	s.getChCalls++
	return "", fmt.Errorf("unexpected per-chapter GetChapterContent call during single-pass index")
}
func (s *spyMultiChapterParser) GetAsset(string, string) ([]byte, error) { return nil, nil }
func (s *spyMultiChapterParser) ListImages(string) ([]string, error)     { return nil, nil }
func (s *spyMultiChapterParser) SaveOriginalMetadataAndFix(string, *ebookparse.BookMetadata) error {
	return nil
}
func (s *spyMultiChapterParser) ExtractPlainTextChapters(string) ([]ebookparse.ChapterData, error) {
	s.plainCalls++
	return s.plainChapters, nil
}

func TestMaintenanceService_MultiChapterUsesSinglePassPlainTextExtractor(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "multi_fts.db")+"?_pragma=foreign_keys(ON)&_pragma=trusted_schema(OFF)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	fileRepo, err := repositories.NewBookFileRepository(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bookRepo := repositories.NewBookDBRepository(db, cache.NewRamCache())
	spy := &spyMultiChapterParser{
		spine: []ebookparse.ChapterData{
			{Title: "Slide 1", ContentPath: "slide:0", Index: 0},
			{Title: "Slide 2", ContentPath: "slide:1", Index: 1},
		},
		plainChapters: []ebookparse.ChapterData{
			{Title: "Slide 1", ContentPath: "slide:0", Content: "SlideZeroAlphaToken", Index: 0},
			{Title: "Slide 2", ContentPath: "slide:1", Content: "SlideOneBetaToken", Index: 1},
		},
	}
	reg := ebookparse.NewRegistry()
	reg.Register(spy, "pptx")
	maint := NewMaintenanceService(bookRepo, fileRepo, nil, reg, database.NewTxManager(db))

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-multi', 'Multi Lib')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('bk-multi', 'lib-multi', 'Multi Slide Deck', 'active')`); err != nil {
		t.Fatal(err)
	}
	saved, err := fileRepo.SaveBook(ctx, "bk-multi", "deck.pptx", strings.NewReader("PK\x03\x04dummy"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO book_files (id, book_id, path, format, size_bytes, mod_time) VALUES ('bf-multi', 'bk-multi', ?, 'pptx', ?, ?)`,
		saved.Path, saved.SizeBytes, saved.ModTime.Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	if err := maint.IndexBook(ctx, "bk-multi"); err != nil {
		t.Fatalf("IndexBook: %v", err)
	}
	if spy.plainCalls != 1 {
		t.Fatalf("ExtractPlainTextChapters calls = %d, want 1", spy.plainCalls)
	}
	if spy.getChCalls != 0 {
		t.Fatalf("GetChapterContent calls = %d, want 0 (single-pass path must avoid per-chapter re-open)", spy.getChCalls)
	}

	liveChapters, err := bookRepo.ListChaptersByBook(ctx, "bk-multi")
	if err != nil || len(liveChapters) != 2 {
		t.Fatalf("expected 2 chapters, got %+v err=%v", liveChapters, err)
	}
	hits0, err := bookRepo.SearchFTSInBook(ctx, "bk-multi", "SlideZeroAlphaToken")
	if err != nil || len(hits0) != 1 || hits0[0].ChapterID != liveChapters[0].ID {
		t.Fatalf("Slide 1 FTS search failed: hits=%+v err=%v", hits0, err)
	}
	hits1, err := bookRepo.SearchFTSInBook(ctx, "bk-multi", "SlideOneBetaToken")
	if err != nil || len(hits1) != 1 || hits1[0].ChapterID != liveChapters[1].ID {
		t.Fatalf("Slide 2 FTS search failed: hits=%+v err=%v", hits1, err)
	}
}
