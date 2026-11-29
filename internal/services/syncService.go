package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/constants"
	"novelhub/pkg/crypto"
	"novelhub/pkg/kosync"
)

type SyncService interface {
	GetProgress(ctx context.Context, userID string, bookID string, claims *response.JWTClaims) (*response.ReadingProgressResponse, error)
	UpdateProgress(ctx context.Context, userID string, dto *request.ProgressSyncDto, claims *response.JWTClaims) (*response.ReadingProgressResponse, error)

	EnsureKosyncSetup(ctx context.Context, userID, baseURL string) (*response.KosyncSetupResponse, error)
	RegenerateKosyncSetup(ctx context.Context, userID, baseURL string) (*response.KosyncSetupResponse, error)
	RevokeKosyncSetup(ctx context.Context, userID string) error

	KosyncGetProgress(ctx context.Context, userID string, document string, claims *response.JWTClaims) (map[string]any, error)
	KosyncPushProgress(ctx context.Context, userID string, dto *request.KosyncPushProgressDto, claims *response.JWTClaims) (*response.KosyncPushResponse, error)
}

type syncService struct {
	featureService FeatureService
	bookService    BookService
	bookRepo       repositories.BookDBRepository
	kosyncRepo     repositories.KosyncRepository
	userRepo       repositories.UserRepository
	permissions    PermissionCache
}

func NewSyncService(
	featureService FeatureService,
	bookService BookService,
	bookRepo repositories.BookDBRepository,
	kosyncRepo repositories.KosyncRepository,
	userRepo repositories.UserRepository,
	permissions PermissionCache,
) SyncService {
	return &syncService{
		featureService: featureService,
		bookService:    bookService,
		bookRepo:       bookRepo,
		kosyncRepo:     kosyncRepo,
		userRepo:       userRepo,
		permissions:    permissions,
	}
}

func (s *syncService) checkAccess(ctx context.Context, bookID string, claims *response.JWTClaims) error {
	resolved := resolveClaims(claims)
	book, err := s.bookService.GetBook(ctx, bookID)
	if err != nil || book == nil {
		return apperrors.New(apperrors.ErrNotFound, "Book not found")
	}
	if !s.bookService.CanReadBook(ctx, book, resolved) {
		return apperrors.New(apperrors.ErrForbidden, "Book is not accessible")
	}
	if !s.permissions.CanRoles(resolved.RoleIDs, resolved.Roles, constants.PermTrackerSync, map[string]any{"library_id": book.LibraryID}) {
		return apperrors.New(apperrors.ErrForbidden, "Permission denied to sync reading progress")
	}
	return nil
}

func (s *syncService) GetProgress(ctx context.Context, userID string, bookID string, claims *response.JWTClaims) (*response.ReadingProgressResponse, error) {
	if userID == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}
	if err := s.checkAccess(ctx, bookID, claims); err != nil {
		return nil, err
	}
	return s.featureService.GetReadingProgress(ctx, userID, bookID)
}

func (s *syncService) UpdateProgress(ctx context.Context, userID string, dto *request.ProgressSyncDto, claims *response.JWTClaims) (*response.ReadingProgressResponse, error) {
	if userID == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}
	if err := s.checkAccess(ctx, dto.BookID, claims); err != nil {
		return nil, err
	}
	chapterIndex := int64(0)
	if dto.ChapterIndex != nil {
		chapterIndex = *dto.ChapterIndex
	}
	chapterTitle := ""
	if dto.ChapterTitle != nil {
		chapterTitle = *dto.ChapterTitle
	}

	input := models.ReadingActivityInput{
		UserID:          userID,
		BookID:          dto.BookID,
		ChapterID:       dto.BookID,
		ChapterTitle:    chapterTitle,
		ChapterIndex:    chapterIndex,
		ProgressPercent: dto.ProgressPercent,
		LocationCfi:     dto.LocationCfi,
		LocationType:    dto.LocationType,
		EventType:       "progress_sync",
	}

	res, err := s.featureService.RecordReadingActivity(ctx, input, claims)
	if err != nil {
		return nil, err
	}
	if res == nil || res.Progress == nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to record reading progress")
	}
	return res.Progress, nil
}

func (s *syncService) EnsureKosyncSetup(ctx context.Context, userID, baseURL string) (*response.KosyncSetupResponse, error) {
	if userID == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}
	existing, err := s.kosyncRepo.GetCredentialByUser(ctx, userID)
	if err == nil && existing != nil {
		syncKey, decErr := crypto.DecryptAES(existing.SyncKeyEncrypted)
		if decErr != nil {
			return nil, apperrors.New(apperrors.ErrInternalError, "Failed to decrypt KOReader sync key; please regenerate it")
		}
		return buildKosyncSetupResponse(baseURL, existing.Username, syncKey, &existing.CreatedAt, existing.LastUsedAt), nil
	}
	if err != nil && !apperrors.IsNotFound(err) {
		return nil, err
	}
	return s.RegenerateKosyncSetup(ctx, userID, baseURL)
}

func (s *syncService) RegenerateKosyncSetup(ctx context.Context, userID, baseURL string) (*response.KosyncSetupResponse, error) {
	if userID == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "User not found")
	}
	username := strings.ToLower(strings.TrimSpace(user.Email))
	if username == "" {
		username = user.ID
	}

	syncKey, err := crypto.GenerateRandomHex(16)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to generate KOReader sync key")
	}
	encrypted, err := crypto.EncryptAES(syncKey)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to encrypt KOReader sync key")
	}

	record, err := s.kosyncRepo.UpsertCredential(ctx, userID, username, encrypted, kosync.KeyMD5(syncKey))
	if err != nil {
		return nil, err
	}
	return buildKosyncSetupResponse(baseURL, record.Username, syncKey, &record.CreatedAt, record.LastUsedAt), nil
}

func (s *syncService) RevokeKosyncSetup(ctx context.Context, userID string) error {
	if userID == "" {
		return apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}
	return s.kosyncRepo.DeleteCredential(ctx, userID)
}

func buildKosyncSetupResponse(baseURL, username, syncKey string, createdAt, lastUsedAt *time.Time) *response.KosyncSetupResponse {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	serverURL := baseURL + "/api/v1/sync/koreader"
	lower := strings.ToLower(serverURL)
	return &response.KosyncSetupResponse{
		ServerURL: serverURL,
		Username:  username,
		SyncKey:   syncKey,
		IsLocalAddress: strings.Contains(lower, "//localhost") ||
			strings.Contains(lower, "//127.0.0.1") ||
			strings.Contains(lower, "//[::1]"),
		Configured: true,
		CreatedAt:  createdAt,
		LastUsedAt: lastUsedAt,
	}
}

func (s *syncService) resolveDocumentBook(ctx context.Context, document string, claims *response.JWTClaims) (bookID string, fileID string, err error) {
	document = strings.TrimSpace(document)
	if document == "" {
		return "", "", apperrors.New(apperrors.ErrBadRequest, "document is required")
	}

	if s.bookRepo != nil {
		if file, fileErr := s.bookRepo.GetBookFileByKOReaderMD5(ctx, strings.ToLower(document)); fileErr == nil && file != nil {
			book, bookErr := s.bookService.GetBook(ctx, file.BookID)
			if bookErr == nil && book != nil {
				resolved := resolveClaims(claims)
				if !s.bookService.CanReadBook(ctx, book, resolved) {
					return "", "", apperrors.New(apperrors.ErrForbidden, "Book is not accessible")
				}
				if !s.permissions.CanRoles(resolved.RoleIDs, resolved.Roles, constants.PermTrackerSync, map[string]any{"library_id": book.LibraryID}) {
					return "", "", apperrors.New(apperrors.ErrForbidden, "Permission denied to sync reading progress")
				}
				return file.BookID, file.ID, nil
			}
		}
	}

	// Fallback: direct book ID lookup for backwards compatibility.
	if book, bookErr := s.bookService.GetBook(ctx, document); bookErr == nil && book != nil {
		resolved := resolveClaims(claims)
		if !s.bookService.CanReadBook(ctx, book, resolved) {
			return "", "", apperrors.New(apperrors.ErrForbidden, "Book is not accessible")
		}
		if !s.permissions.CanRoles(resolved.RoleIDs, resolved.Roles, constants.PermTrackerSync, map[string]any{"library_id": book.LibraryID}) {
			return "", "", apperrors.New(apperrors.ErrForbidden, "Permission denied to sync reading progress")
		}
		return book.ID, "", nil
	}

	return "", "", nil
}

func (s *syncService) KosyncGetProgress(ctx context.Context, userID string, document string, claims *response.JWTClaims) (map[string]any, error) {
	if userID == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}

	bookID, _, err := s.resolveDocumentBook(ctx, document, claims)
	if err != nil {
		return nil, err
	}

	var koProgress *models.KosyncProgressEntity
	if s.kosyncRepo != nil {
		if kp, kpErr := s.kosyncRepo.GetProgress(ctx, userID, document); kpErr == nil {
			koProgress = kp
		} else if !apperrors.IsNotFound(kpErr) {
			return nil, kpErr
		}
	}

	var webProgress *response.ReadingProgressResponse
	if bookID != "" {
		if wp, wpErr := s.featureService.GetReadingProgress(ctx, userID, bookID); wpErr == nil {
			webProgress = wp
		}
	}

	if koProgress == nil && webProgress == nil {
		// Official KOSync spec returns 200 {} when no progress exists yet.
		return map[string]any{}, nil
	}

	if webProgress != nil {
		var webUnix int64
		if webProgress.UpdatedAt != nil {
			webUnix = webProgress.UpdatedAt.Unix()
		}
		if koProgress == nil || webUnix > koProgress.SyncedAt {
			pct := 0.0
			if webProgress.ProgressPercent != nil {
				pct = clampUnitFraction(*webProgress.ProgressPercent / 100.0)
			}
			prog := fmt.Sprintf("%.4f", pct)
			if webProgress.LocationCfi != nil && strings.TrimSpace(*webProgress.LocationCfi) != "" {
				prog = *webProgress.LocationCfi
			}
			return map[string]any{
				"document":   document,
				"progress":   prog,
				"percentage": pct,
				"device":     "NovelHub",
				"device_id":  "novelhub-web",
				"timestamp":  webUnix,
			}, nil
		}
	}

	res := map[string]any{
		"document":   koProgress.Document,
		"progress":   koProgress.Progress,
		"percentage": koProgress.Percentage,
		"device":     koProgress.Device,
		"timestamp":  koProgress.SyncedAt,
	}
	if koProgress.DeviceID != "" {
		res["device_id"] = koProgress.DeviceID
	}
	return res, nil
}

func (s *syncService) KosyncPushProgress(ctx context.Context, userID string, dto *request.KosyncPushProgressDto, claims *response.JWTClaims) (*response.KosyncPushResponse, error) {
	if userID == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "User authentication required")
	}

	bookID, fileID, err := s.resolveDocumentBook(ctx, dto.Document, claims)
	if err != nil {
		return nil, err
	}

	pctUnit := normalizeKosyncPercentage(dto.Percentage)
	progStr := strings.TrimSpace(string(dto.Progress))
	device := strings.TrimSpace(dto.Device)
	if device == "" {
		device = "KOReader"
	}
	deviceID := strings.TrimSpace(dto.DeviceID)
	nowUnix := time.Now().UTC().Unix()

	var bookIDNull sql.NullString
	if bookID != "" {
		bookIDNull = sql.NullString{String: bookID, Valid: true}
	}

	if s.kosyncRepo != nil {
		if _, err := s.kosyncRepo.UpsertProgress(ctx, sqlc.UpsertKosyncProgressParams{
			UserID:     userID,
			Document:   dto.Document,
			BookID:     bookIDNull,
			Progress:   progStr,
			Percentage: pctUnit,
			Device:     device,
			DeviceID:   deviceID,
			SyncedAt:   nowUnix,
		}); err != nil {
			return nil, err
		}
	}

	if bookID != "" {
		pct100 := pctUnit * 100.0
		locType := "koreader"
		chapterID := bookID
		chapterTitle := "KOReader Sync"
		var chapterIndex int64
		var fileIDPtr *string
		if fileID != "" {
			fileIDPtr = &fileID
		}

		if existing, getErr := s.featureService.GetReadingProgress(ctx, userID, bookID); getErr == nil && existing != nil {
			if existing.ChapterID != "" {
				chapterID = existing.ChapterID
			}
			if existing.ChapterTitle != "" {
				chapterTitle = existing.ChapterTitle
			}
			chapterIndex = existing.ChapterIndex
			if fileIDPtr == nil && existing.FileID != nil {
				fileIDPtr = existing.FileID
			}
		}

		var cfiPtr *string
		if progStr != "" {
			cfiPtr = &progStr
		}
		_, err := s.featureService.RecordReadingActivity(ctx, models.ReadingActivityInput{
			UserID:          userID,
			BookID:          bookID,
			FileID:          fileIDPtr,
			ChapterID:       chapterID,
			ChapterTitle:    chapterTitle,
			ChapterIndex:    chapterIndex,
			ProgressPercent: &pct100,
			LocationCfi:     cfiPtr,
			LocationType:    &locType,
			EventType:       "koreader_sync",
		}, claims)
		if err != nil {
			return nil, err
		}
	}

	return &response.KosyncPushResponse{
		Document:  dto.Document,
		Timestamp: nowUnix,
	}, nil
}

func normalizeKosyncPercentage(raw float64) float64 {
	if raw > 1.0 && raw <= 100.0 {
		raw /= 100.0
	}
	return clampUnitFraction(raw)
}

func clampUnitFraction(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
