package services

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"novelhub/internal/dtos/request"
	"novelhub/internal/repositories"
	"novelhub/pkg/cache"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/epub"
)

func TestReadAlongService_PairBooksAndMediaOverlay(t *testing.T) {
	t.Setenv("SQLITE_DB_PATH", filepath.Join(t.TempDir(), "readalong.db"))
	sqlDB, err := database.NewSQLiteDB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, database.ApplySchema(sqlDB))

	ctx := context.Background()
	c := cache.NewRamCache()

	_, err = sqlDB.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-ra', 'Read Along Lib')`)
	require.NoError(t, err)
	_, err = sqlDB.Exec(`INSERT INTO users (id, email, full_name, is_deleted) VALUES ('u-ra-1', 'ra@example.com', 'RA User', 0)`)
	require.NoError(t, err)
	_, err = sqlDB.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('eb-1', 'lib-ra', 'Solo Leveling LN', 'active'), ('ab-1', 'lib-ra', 'Solo Leveling Audio', 'active')`)
	require.NoError(t, err)

	tmpDir := t.TempDir()
	epubPath := filepath.Join(tmpDir, "book.epub")
	f, err := os.Create(epubPath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OEBPS/content.opf":      `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Solo</dc:title></metadata><manifest><item id="ch1" href="Text/ch1.xhtml" media-type="application/xhtml+xml" media-overlay="ch1_smil"/><item id="ch1_smil" href="SMIL/ch1.smil" media-type="application/smil+xml"/><item id="aud" href="Audio/ch1.mp3" media-type="audio/mpeg"/></manifest><spine><itemref idref="ch1"/></spine></package>`,
		"OEBPS/Text/ch1.xhtml":   `<html><body><p id="s1">Arise.</p></body></html>`,
		"OEBPS/SMIL/ch1.smil":    `<smil version="3.0"><body><par><text src="../Text/ch1.xhtml#s1"/><audio src="../Audio/ch1.mp3" clipBegin="1.5s" clipEnd="4.0s"/></par></body></smil>`,
		"OEBPS/Audio/ch1.mp3":    "MP3DATA",
	} {
		w, wErr := zw.Create(name)
		require.NoError(t, wErr)
		_, wErr = w.Write([]byte(body))
		require.NoError(t, wErr)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	_, err = sqlDB.Exec(`INSERT INTO book_files (id, book_id, format, path, size_bytes, mod_time) VALUES ('bf-eb1', 'eb-1', 'epub', ?, 1024, CURRENT_TIMESTAMP)`, epubPath)
	require.NoError(t, err)
	_, err = sqlDB.Exec(`INSERT INTO chapters (id, book_id, title, content_path, chapter_index) VALUES ('ch-eb1', 'eb-1', 'Ch 1', 'OEBPS/Text/ch1.xhtml', 0)`)
	require.NoError(t, err)

	bookRepo := repositories.NewBookDBRepository(sqlDB, c)
	bookFileRepo := repositories.NewBookDBRepository(sqlDB, c)
	settingsRepo := repositories.NewSettingsRepository(sqlDB, c)
	txMgr := database.NewTxManager(sqlDB)
	permCache := allowAllPermissions{}
	settingsSvc := NewSettingsService(settingsRepo, txMgr, permCache)
	reg := ebookparse.NewRegistry()
	reg.Register(epub.NewParser(), ".epub")

	bookSvc := NewBookService(bookRepo, nil, nil, nil, reg, txMgr, settingsSvc, permCache, nil, nil)
	_ = bookFileRepo

	overlay, err := bookSvc.GetMediaOverlay(ctx, "eb-1", "ch-eb1", "")
	require.NoError(t, err)
	require.True(t, overlay.HasSmil)
	require.Len(t, overlay.Segments, 1)
	require.Equal(t, "s1", overlay.Segments[0].FragmentID)
	require.Equal(t, "/api/v1/reader/eb-1/asset/OEBPS/Audio/ch1.mp3", overlay.Segments[0].AudioURL)

	raRepo := repositories.NewReadAlongRepository(sqlDB, c)
	raSvc := NewReadAlongService(raRepo, bookRepo, bookSvc)

	linked, err := raSvc.Link(ctx, "u-ra-1", "eb-1", request.UpsertReadAlongDto{
		PartnerBookID: "ab-1",
		PartnerRole:   "audiobook",
	})
	require.NoError(t, err)
	require.Equal(t, "eb-1", linked.EbookID)
	require.Equal(t, "ab-1", linked.AudiobookID)

	// Query from audiobook side returns same pairing bidirectionally.
	abLinks, err := raSvc.ListForBook(ctx, "ab-1", nil)
	require.NoError(t, err)
	require.Len(t, abLinks, 1)
	require.Equal(t, "Solo Leveling LN", abLinks[0].EbookTitle)

	require.NoError(t, raSvc.Unlink(ctx, "u-ra-1", "eb-1", linked.ID, false))
	after, err := raSvc.ListForBook(ctx, "eb-1", nil)
	require.NoError(t, err)
	require.Empty(t, after)
}
