package services

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/repositories"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
)

func seedClubUsersAndBook(t *testing.T, db *sql.DB, libID, bookID string, users [][2]string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES (?, ?)`, libID, "Club Library"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES (?, ?, ?, 'active')`, bookID, libID, "Book Club Novel"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO chapters (id, book_id, title, content_path, chapter_index) VALUES (?, ?, 'Chapter 1', 'ch1.xhtml', 0)`, bookID+"-ch1", bookID); err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if _, err := db.Exec(`INSERT INTO users (id, email, full_name, is_deleted) VALUES (?, ?, ?, 0)`, u[0], u[1], u[1]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClubSharing_CollectionsReadListsAndHighlights(t *testing.T) {
	t.Setenv("SQLITE_DB_PATH", filepath.Join(t.TempDir(), "club-sharing.db"))
	db, err := database.NewSQLiteDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.ApplySchema(db); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	c := cache.NewRamCache()

	seedClubUsersAndBook(t, db, "lib-club", "book-club-1", [][2]string{
		{"u-alice", "alice@example.com"},
		{"u-bob", "bob@example.com"},
		{"u-carol", "carol@example.com"},
	})

	bookRepo := repositories.NewBookDBRepository(db, c)
	featureRepo := repositories.NewFeatureRepository(db, c)
	readListRepo := repositories.NewReadListRepository(db, c)
	hlRepo := repositories.NewHighlightRepository(db, c)
	userRepo := repositories.NewUserRepository(db, c)
	settingsRepo := repositories.NewSettingsRepository(db, c)
	txMgr := database.NewTxManager(db)
	permCache := allowAllPermissions{}
	settingsSvc := NewSettingsService(settingsRepo, txMgr, permCache)

	bookSvc := NewBookService(bookRepo, nil, nil, nil, ebookparse.NewRegistry(), txMgr, settingsSvc, permCache, nil, nil)
	featureSvc := NewFeatureService(featureRepo, bookRepo, settingsSvc, permCache, txMgr)
	featureSvc.SetUserRepository(userRepo)
	rlSvc := NewReadListService(readListRepo, bookRepo, bookSvc, txMgr)
	rlSvc.SetUserRepository(userRepo)
	hlSvc := NewHighlightService(hlRepo, bookRepo, permCache)

	adminClaims := func(uid string) *response.JWTClaims {
		return &response.JWTClaims{UId: uid, Roles: []constants.RoleType{constants.RoleTypeAdmin}}
	}

	// 1. Create a shared collection with highlight sharing enabled and invite Bob as editor.
	col, err := featureSvc.CreateCollectionWithOptions(ctx, request.CreateCollectionDto{
		Name:            "Family Reading Club",
		Description:     "Weekly book club",
		Visibility:      "shared",
		ShareHighlights: true,
	}, "u-alice")
	if err != nil {
		t.Fatalf("CreateCollectionWithOptions: %v", err)
	}
	if col.Visibility != "shared" || !col.ShareHighlights || col.AccessRole != "owner" {
		t.Fatalf("unexpected collection metadata: %+v", col)
	}

	members, err := featureSvc.UpsertCollectionMember(ctx, col.ID, "u-alice", request.UpsertClubMemberDto{
		Email: "bob@example.com",
		Role:  "editor",
	})
	if err != nil || len(members) != 1 || members[0].Role != "editor" {
		t.Fatalf("UpsertCollectionMember: members=%+v err=%v", members, err)
	}

	// Editor Bob can add a book to Alice's shared collection; Carol cannot see it.
	if err := featureSvc.AddBookToCollection(ctx, "u-bob", col.ID, "book-club-1"); err != nil {
		t.Fatalf("editor AddBookToCollection failed: %v", err)
	}
	bobCols, err := featureSvc.GetUserCollectionsWithOptions(ctx, "u-bob", true, nil, "", 20)
	if err != nil || len(bobCols) != 1 || bobCols[0].AccessRole != "editor" {
		t.Fatalf("Bob expected 1 shared collection as editor, got %+v err=%v", bobCols, err)
	}
	carolCols, err := featureSvc.GetUserCollectionsWithOptions(ctx, "u-carol", true, nil, "", 20)
	if err != nil || len(carolCols) != 0 {
		t.Fatalf("Carol should not see private/unshared collection, got %+v err=%v", carolCols, err)
	}

	// 2. Shared highlight by Alice is visible to Bob, hidden from Carol, and Alice's unshared highlight stays private.
	_, err = hlSvc.CreateHighlight(ctx, "u-alice", &request.CreateHighlightDto{
		BookID:      "book-club-1",
		ChapterID:   "book-club-1-ch1",
		TextContent: "Shared club quote",
		StartIndex:  0,
		EndIndex:    17,
		Color:       "#fef08a",
		IsShared:    true,
	}, adminClaims("u-alice"))
	if err != nil {
		t.Fatalf("CreateHighlight shared: %v", err)
	}
	_, err = hlSvc.CreateHighlight(ctx, "u-alice", &request.CreateHighlightDto{
		BookID:      "book-club-1",
		ChapterID:   "book-club-1-ch1",
		TextContent: "Private note",
		StartIndex:  20,
		EndIndex:    32,
		Color:       "#bfdbfe",
		IsShared:    false,
	}, adminClaims("u-alice"))
	if err != nil {
		t.Fatalf("CreateHighlight private: %v", err)
	}

	bobHL, err := hlSvc.GetHighlights(ctx, "u-bob", "", "book-club-1", adminClaims("u-bob"))
	if err != nil || len(bobHL) != 1 || !bobHL[0].IsClubShared || bobHL[0].TextContent != "Shared club quote" {
		t.Fatalf("Bob expected 1 shared club highlight, got %+v err=%v", bobHL, err)
	}
	carolHL, err := hlSvc.GetHighlights(ctx, "u-carol", "book-club-1-ch1", "", adminClaims("u-carol"))
	if err != nil || len(carolHL) != 0 {
		t.Fatalf("Carol expected 0 highlights on shared-only club, got %+v err=%v", carolHL, err)
	}

	// 3. Shared/public Read List permissions + member invite.
	rl, err := rlSvc.CreateReadList(ctx, "u-alice", request.CreateReadListDto{
		Name:            "Public Sci-Fi Syllabus",
		Visibility:      "public",
		ShareHighlights: false,
	})
	if err != nil || rl.Visibility != "public" {
		t.Fatalf("CreateReadList: %+v err=%v", rl, err)
	}
	if err := rlSvc.AddBook(ctx, rl.ID, "u-alice", "book-club-1", adminClaims("u-alice")); err != nil {
		t.Fatalf("AddBook: %v", err)
	}
	carolLists, err := rlSvc.GetUserReadListsWithOptions(ctx, "u-carol", true, nil, "", 20)
	if err != nil || len(carolLists) != 1 || carolLists[0].AccessRole != "viewer" {
		t.Fatalf("Carol expected 1 public read list as viewer, got %+v err=%v", carolLists, err)
	}
	if err := rlSvc.AddBook(ctx, rl.ID, "u-carol", "book-club-1", adminClaims("u-carol")); err == nil {
		t.Fatalf("viewer should not be allowed to mutate public read list")
	}
}
