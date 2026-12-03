package services

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"novelhub/internal/dtos/request"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/cache"
	"novelhub/pkg/database"
)

type bookRequestWebhookStub struct {
	WebhookService
	events []string
	last   map[string]any
}

func (s *bookRequestWebhookStub) DispatchEvent(_ context.Context, eventType string, payload any) {
	s.events = append(s.events, eventType)
	if m, ok := payload.(map[string]any); ok {
		s.last = m
	}
}

func TestBookRequestService_LifecycleAndPermissions(t *testing.T) {
	t.Setenv("SQLITE_DB_PATH", filepath.Join(t.TempDir(), "book-requests.db"))
	sqlDB, err := database.NewSQLiteDB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, database.ApplySchema(sqlDB))

	ctx := context.Background()

	_, err = sqlDB.Exec(`
		INSERT INTO users (id, email, password_hash, full_name, is_deleted)
		VALUES
		  ('u-req-1', 'requester@example.com', 'hash', 'Reader One', 0),
		  ('u-req-2', 'other@example.com', 'hash', 'Reader Two', 0),
		  ('u-admin-1', 'admin@example.com', 'hash', 'Admin User', 0)
	`)
	require.NoError(t, err)

	ramCache := cache.NewRamCache()

	reqRepo := repositories.NewBookRequestRepository(sqlDB, ramCache)
	bookRepo := repositories.NewBookDBRepository(sqlDB, ramCache)
	userRepo := repositories.NewUserRepository(sqlDB, ramCache)

	svc := NewBookRequestService(reqRepo, bookRepo, userRepo, nil, nil)
	wh := &bookRequestWebhookStub{}
	svc.SetWebhookService(wh)

	author := "Tappei Nagatsuki"
	source := "anilist"
	created, err := svc.Create(ctx, "u-req-1", &request.CreateBookRequestDto{
		Title:  "Re:Zero Vol. 25",
		Author: &author,
		Source: &source,
	})
	require.NoError(t, err)
	require.Equal(t, "pending", created.Status)
	require.Equal(t, []string{"request.created"}, wh.events)
	require.Equal(t, "Reader One", wh.last["requester"])

	// Second user creates a request too.
	_, err = svc.Create(ctx, "u-req-2", &request.CreateBookRequestDto{Title: "Other Book"})
	require.NoError(t, err)

	// Non-manager cannot request scope=all.
	_, _, err = svc.List(ctx, "u-req-1", false, &request.ListBookRequestsQuery{Scope: "all"})
	require.Error(t, err)
	require.True(t, errors.Is(err, apperrors.ErrForbidden))

	// Non-manager sees only their own request with scope=mine.
	mine, totalMine, err := svc.List(ctx, "u-req-1", false, &request.ListBookRequestsQuery{Scope: "mine"})
	require.NoError(t, err)
	require.Equal(t, int64(1), totalMine)
	require.Len(t, mine, 1)

	// Manager sees all requests with scope=all.
	allItems, totalAll, err := svc.List(ctx, "u-admin-1", true, &request.ListBookRequestsQuery{Scope: "all"})
	require.NoError(t, err)
	require.Equal(t, int64(2), totalAll)
	require.Len(t, allItems, 2)

	// Other non-manager cannot delete someone else's request.
	err = svc.Delete(ctx, created.ID, "u-req-2", false)
	require.Error(t, err)
	require.True(t, errors.Is(err, apperrors.ErrForbidden))

	// Manager approves, dispatching request.approved webhook.
	note := "Ordered for next release"
	approved, err := svc.Review(ctx, created.ID, "u-admin-1", &request.UpdateBookRequestStatusDto{
		Status:    "approved",
		AdminNote: &note,
	})
	require.NoError(t, err)
	require.Equal(t, "approved", approved.Status)
	require.Equal(t, []string{"request.created", "request.created", "request.approved"}, wh.events)

	// Non-manager cannot delete an already approved request.
	err = svc.Delete(ctx, created.ID, "u-req-1", false)
	require.Error(t, err)
	require.True(t, errors.Is(err, apperrors.ErrBadRequest))

	// Fulfilling with an unknown book fails cleanly.
	missingBook := "nonexistent-book"
	_, err = svc.Review(ctx, created.ID, "u-admin-1", &request.UpdateBookRequestStatusDto{
		Status:          "fulfilled",
		FulfilledBookID: &missingBook,
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, apperrors.ErrBadRequest))

	// Manager can delete any request cleanly.
	require.NoError(t, svc.Delete(ctx, created.ID, "u-admin-1", true))
	_, err = svc.GetByID(ctx, created.ID, "u-admin-1", true)
	require.Error(t, err)
}
