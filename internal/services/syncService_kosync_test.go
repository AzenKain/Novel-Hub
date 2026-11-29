package services

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/kosync"
)

type syncTestEnv struct {
	syncSvc    SyncService
	featureSvc FeatureService
	bookRepo   repositories.BookDBRepository
	kosyncRepo repositories.KosyncRepository
	db         *sql.DB
	claims     *response.JWTClaims
}

func setupSyncTestEnv(t *testing.T) *syncTestEnv {
	t.Helper()
	t.Setenv("DB_ENCRYPTION_KEY", "sync-test-encryption-key-32-bytes!!")

	tempDir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(tempDir, "sync_test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := database.ApplySchema(db); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO users (id, email, full_name, password_hash) VALUES ('user-1', 'reader@example.com', 'Reader One', 'hash')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT 'user-1', id FROM roles WHERE name = 'USER' LIMIT 1`); err != nil {
		t.Fatalf("assign role: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-1', 'Main Library')`); err != nil {
		t.Fatalf("insert library: %v", err)
	}

	ramCache := cache.NewRamCache()
	bookRepo := repositories.NewBookDBRepository(db, ramCache)
	diskRepo, err := repositories.NewBookFileRepository(tempDir)
	if err != nil {
		t.Fatalf("diskRepo: %v", err)
	}
	settingsRepo := repositories.NewSettingsRepository(db, ramCache)
	roleRepo := repositories.NewRoleRepository(db, ramCache)
	featureRepo := repositories.NewFeatureRepository(db, ramCache)
	userRepo := repositories.NewUserRepository(db, ramCache)
	kosyncRepo := repositories.NewKosyncRepository(db, ramCache)

	permissionCache := NewPermissionCache(roleRepo)
	if err := permissionCache.Reload(context.Background()); err != nil {
		t.Fatalf("reload perms: %v", err)
	}

	txManager := database.NewTxManager(db)
	settingsService := NewSettingsService(settingsRepo, txManager, permissionCache)
	bookService := NewBookService(bookRepo, featureRepo, nil, diskRepo, ebookparse.NewRegistry(), txManager, settingsService, permissionCache, nil, nil)
	featureService := NewFeatureService(featureRepo, bookRepo, settingsService, permissionCache, txManager)
	syncSvc := NewSyncService(featureService, bookService, bookRepo, kosyncRepo, userRepo, permissionCache)

	user, err := userRepo.GetByID(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	claims := &response.JWTClaims{UId: user.ID, TokenVersion: user.TokenVersion}
	for _, r := range user.Roles {
		claims.RoleIDs = append(claims.RoleIDs, r.ID)
		claims.Roles = append(claims.Roles, constants.RoleType(r.Name))
	}

	return &syncTestEnv{
		syncSvc:    syncSvc,
		featureSvc: featureService,
		bookRepo:   bookRepo,
		kosyncRepo: kosyncRepo,
		db:         db,
		claims:     claims,
	}
}

func TestSyncService_KosyncCredentialLifecycle(t *testing.T) {
	env := setupSyncTestEnv(t)
	ctx := context.Background()

	setup1, err := env.syncSvc.EnsureKosyncSetup(ctx, "user-1", "https://books.example.com")
	if err != nil {
		t.Fatalf("EnsureKosyncSetup: %v", err)
	}
	if setup1.Username != "reader@example.com" || setup1.SyncKey == "" || !setup1.Configured {
		t.Fatalf("unexpected setup1: %+v", setup1)
	}
	if setup1.ServerURL != "https://books.example.com/api/v1/sync/koreader" {
		t.Fatalf("unexpected server_url: %s", setup1.ServerURL)
	}
	if setup1.IsLocalAddress {
		t.Fatalf("expected IsLocalAddress=false for public domain")
	}

	// Second call must return identical key.
	setup2, err := env.syncSvc.EnsureKosyncSetup(ctx, "user-1", "http://localhost:3434")
	if err != nil {
		t.Fatalf("second EnsureKosyncSetup: %v", err)
	}
	if setup2.SyncKey != setup1.SyncKey {
		t.Fatalf("expected stable sync key, got %q != %q", setup2.SyncKey, setup1.SyncKey)
	}
	if !setup2.IsLocalAddress {
		t.Fatalf("expected IsLocalAddress=true for localhost")
	}

	// Verify MD5 stored in repo matches kosync.KeyMD5(syncKey).
	cred, err := env.kosyncRepo.GetCredentialByUsername(ctx, "reader@example.com")
	if err != nil {
		t.Fatalf("GetCredentialByUsername: %v", err)
	}
	if cred.AuthKeyMD5 != kosync.KeyMD5(setup1.SyncKey) {
		t.Fatalf("auth_key_md5 mismatch: %s != %s", cred.AuthKeyMD5, kosync.KeyMD5(setup1.SyncKey))
	}

	// Regenerate produces a new sync key.
	regen, err := env.syncSvc.RegenerateKosyncSetup(ctx, "user-1", "https://books.example.com")
	if err != nil {
		t.Fatalf("RegenerateKosyncSetup: %v", err)
	}
	if regen.SyncKey == "" || regen.SyncKey == setup1.SyncKey {
		t.Fatalf("expected regenerated sync key to differ")
	}

	// Revoke removes credential.
	if err := env.syncSvc.RevokeKosyncSetup(ctx, "user-1"); err != nil {
		t.Fatalf("RevokeKosyncSetup: %v", err)
	}
	if _, err := env.kosyncRepo.GetCredentialByUser(ctx, "user-1"); !apperrors.IsNotFound(err) {
		t.Fatalf("expected not found after revoke, got %v", err)
	}
}

func TestSyncService_KosyncBidirectionalSyncByKOReaderMD5(t *testing.T) {
	env := setupSyncTestEnv(t)
	ctx := context.Background()

	const docMD5 = "0123456789abcdef0123456789abcdef"
	err := env.bookRepo.CreateBookWithFile(ctx, &models.BookEntity{
		ID:        "book-1",
		LibraryID: "lib-1",
		Title:     "Test Book",
		Status:    "active",
		AgeRating: "G",
	}, &sqlc.CreateBookFileParams{
		ID:          "file-1",
		BookID:      "book-1",
		Path:        "book-1/test.epub",
		Format:      "epub",
		SizeBytes:   12345,
		ModTime:     time.Now().UTC(),
		KoreaderMd5: sql.NullString{String: docMD5, Valid: true},
	})
	if err != nil {
		t.Fatalf("CreateBookWithFile: %v", err)
	}

	// 1. Initial GET returns empty object per KOSync spec.
	emptyRes, err := env.syncSvc.KosyncGetProgress(ctx, "user-1", docMD5, env.claims)
	if err != nil {
		t.Fatalf("initial KosyncGetProgress: %v", err)
	}
	if len(emptyRes) != 0 {
		t.Fatalf("expected empty map when no progress exists, got: %#v", emptyRes)
	}

	// 2. Push from KOReader with XPointer string and 0..1 percentage.
	xpointer := "/body/DocFragment[3]/body/p[12]/text().0"
	pushRes, err := env.syncSvc.KosyncPushProgress(ctx, "user-1", &request.KosyncPushProgressDto{
		Document:   docMD5,
		Progress:   request.FlexString(xpointer),
		Percentage: 0.35,
		Device:     "Kobo Libra 2",
		DeviceID:   "kobo-device-abc",
	}, env.claims)
	if err != nil {
		t.Fatalf("KosyncPushProgress: %v", err)
	}
	if pushRes.Document != docMD5 || pushRes.Timestamp == 0 {
		t.Fatalf("unexpected pushRes: %+v", pushRes)
	}

	// Verify reading_progress in NovelHub updated on 0..100 scale.
	webProg, err := env.featureSvc.GetReadingProgress(ctx, "user-1", "book-1")
	if err != nil {
		t.Fatalf("GetReadingProgress: %v", err)
	}
	if webProg.ProgressPercent == nil || *webProg.ProgressPercent != 35 {
		t.Fatalf("expected web progress 35, got %v", webProg.ProgressPercent)
	}
	if webProg.LocationCfi == nil || *webProg.LocationCfi != xpointer {
		t.Fatalf("expected location_cfi=%q, got %v", xpointer, webProg.LocationCfi)
	}

	// Verify GET returns KOReader device & XPointer intact.
	gotKo, err := env.syncSvc.KosyncGetProgress(ctx, "user-1", docMD5, env.claims)
	if err != nil {
		t.Fatalf("KosyncGetProgress after push: %v", err)
	}
	if gotKo["progress"] != xpointer || gotKo["percentage"] != 0.35 || gotKo["device_id"] != "kobo-device-abc" {
		t.Fatalf("unexpected gotKo: %#v", gotKo)
	}

	// 3. Simulate Web Reader advancing progress later (bump synced_at back so web is newer).
	if _, err := env.db.Exec(`UPDATE kosync_progress SET synced_at = synced_at - 10 WHERE user_id = 'user-1' AND document = ?`, docMD5); err != nil {
		t.Fatalf("backdate kosync_progress: %v", err)
	}
	newPct := 68.5
	newCFI := "epubcfi(/6/8!/4/2/10)"
	newLocType := "epubcfi"
	if _, err := env.featureSvc.RecordReadingActivity(ctx, models.ReadingActivityInput{
		UserID:          "user-1",
		BookID:          "book-1",
		ChapterID:       "ch-4",
		ChapterTitle:    "Chapter 4",
		ChapterIndex:    3,
		ProgressPercent: &newPct,
		LocationCfi:     &newCFI,
		LocationType:    &newLocType,
		EventType:       "progress_sync",
	}, env.claims); err != nil {
		t.Fatalf("RecordReadingActivity: %v", err)
	}

	gotFromWeb, err := env.syncSvc.KosyncGetProgress(ctx, "user-1", docMD5, env.claims)
	if err != nil {
		t.Fatalf("KosyncGetProgress after web read: %v", err)
	}
	if gotFromWeb["percentage"] != 0.685 || gotFromWeb["device"] != "NovelHub" || gotFromWeb["progress"] != newCFI {
		t.Fatalf("expected web progress to win, got: %#v", gotFromWeb)
	}
}

func TestSyncService_KosyncUnmatchedDocumentAndFlexString(t *testing.T) {
	env := setupSyncTestEnv(t)
	ctx := context.Background()

	// Numeric progress (PDF page number) unmarshals cleanly via FlexString.
	var dto request.KosyncPushProgressDto
	if err := jsonx.Unmarshal([]byte(`{"document":"ffffffffffffffffffffffffffffffff","progress":42,"percentage":0.5,"device":"Boox","device_id":"boox-1"}`), &dto); err != nil {
		t.Fatalf("unmarshal numeric progress failed: %v", err)
	}
	if string(dto.Progress) != "42" {
		t.Fatalf("expected progress=\"42\", got %q", dto.Progress)
	}

	// Unmatched document (e.g., sideloaded via USB) still syncs across KOReader devices.
	if _, err := env.syncSvc.KosyncPushProgress(ctx, "user-1", &dto, env.claims); err != nil {
		t.Fatalf("KosyncPushProgress unmatched doc: %v", err)
	}
	got, err := env.syncSvc.KosyncGetProgress(ctx, "user-1", dto.Document, env.claims)
	if err != nil {
		t.Fatalf("KosyncGetProgress unmatched doc: %v", err)
	}
	if got["progress"] != "42" || got["percentage"] != 0.5 || got["device_id"] != "boox-1" {
		t.Fatalf("unexpected unmatched doc progress: %#v", got)
	}
}
