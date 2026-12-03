package services

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
)

type ReadAlongService interface {
	ListForBook(ctx context.Context, bookID string, claims *response.JWTClaims) ([]*response.ReadAlongLinkResponse, error)
	Link(ctx context.Context, userID, bookID string, dto request.UpsertReadAlongDto) (*response.ReadAlongLinkResponse, error)
	Unlink(ctx context.Context, userID, bookID, linkID string, canEdit bool) error
}

type readAlongService struct {
	repo        repositories.ReadAlongRepository
	bookRepo    repositories.BookDBRepository
	bookService BookService
}

func NewReadAlongService(repo repositories.ReadAlongRepository, bookRepo repositories.BookDBRepository, bookService BookService) ReadAlongService {
	return &readAlongService{
		repo:        repo,
		bookRepo:    bookRepo,
		bookService: bookService,
	}
}

func isAudioFormatExt(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "mp3", "m4a", "m4b", "flac", "ogg", "opus", "wav", "aac":
		return true
	default:
		return false
	}
}

func (s *readAlongService) bookLooksLikeAudiobook(ctx context.Context, bookID string) bool {
	files, err := s.bookRepo.GetFilesByBookId(ctx, bookID)
	if err != nil || len(files) == 0 {
		return false
	}
	hasAudio := false
	hasText := false
	for _, f := range files {
		ext := f.Format
		if ext == "" {
			ext = filepath.Ext(f.Path)
		}
		if isAudioFormatExt(ext) {
			hasAudio = true
		} else {
			hasText = true
		}
	}
	return hasAudio && !hasText
}

func (s *readAlongService) ListForBook(ctx context.Context, bookID string, claims *response.JWTClaims) ([]*response.ReadAlongLinkResponse, error) {
	book, err := s.bookRepo.GetBook(ctx, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to load book")
	}
	if s.bookService != nil && !s.bookService.CanReadBook(ctx, book, claims) {
		return nil, apperrors.New(apperrors.ErrForbidden, "Insufficient permission")
	}

	links, err := s.repo.ListByBook(ctx, bookID)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to list read-along links")
	}

	out := make([]*response.ReadAlongLinkResponse, 0, len(links))
	for _, link := range links {
		// Filter partner visibility using CanReadBook when BookService is available.
		partnerID := link.AudiobookID
		if link.AudiobookID == bookID {
			partnerID = link.EbookID
		}
		if s.bookService != nil && partnerID != bookID {
			partnerBook, bErr := s.bookRepo.GetBook(ctx, partnerID)
			if bErr != nil || !s.bookService.CanReadBook(ctx, partnerBook, claims) {
				continue
			}
		}
		out = append(out, link.ToResponse())
	}
	return out, nil
}

func (s *readAlongService) Link(ctx context.Context, userID, bookID string, dto request.UpsertReadAlongDto) (*response.ReadAlongLinkResponse, error) {
	partnerID := strings.TrimSpace(dto.PartnerBookID)
	if partnerID == "" {
		return nil, apperrors.New(apperrors.ErrBadRequest, "partner_book_id is required")
	}
	if _, err := s.bookRepo.GetBook(ctx, bookID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to fetch book")
	}
	if _, err := s.bookRepo.GetBook(ctx, partnerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Partner book not found")
		}
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to fetch partner book")
	}

	ebookID := bookID
	audiobookID := partnerID
	switch dto.PartnerRole {
	case "ebook":
		ebookID = partnerID
		audiobookID = bookID
	case "audiobook":
		ebookID = bookID
		audiobookID = partnerID
	default:
		if s.bookLooksLikeAudiobook(ctx, bookID) && !s.bookLooksLikeAudiobook(ctx, partnerID) {
			ebookID = partnerID
			audiobookID = bookID
		}
	}

	entity := &models.ReadAlongLinkEntity{
		ID:          uuid.Must(uuid.NewV7()).String(),
		UserID:      userID,
		EbookID:     ebookID,
		EbookFileID: dto.EbookFileID,
		AudiobookID: audiobookID,
		AudioFileID: dto.AudioFileID,
	}

	saved, err := s.repo.Upsert(ctx, entity)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to save read-along link")
	}
	return saved.ToResponse(), nil
}

func (s *readAlongService) Unlink(ctx context.Context, userID, bookID, linkID string, canEdit bool) error {
	existing, err := s.repo.GetByID(ctx, linkID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apperrors.New(apperrors.ErrNotFound, "Read-along link not found")
		}
		return apperrors.New(apperrors.ErrInternalError, "Failed to load read-along link")
	}
	if existing.EbookID != bookID && existing.AudiobookID != bookID {
		return apperrors.New(apperrors.ErrNotFound, "Read-along link not found for this book")
	}
	if !canEdit && existing.UserID != userID {
		return apperrors.New(apperrors.ErrForbidden, "Insufficient permission")
	}
	if err := s.repo.Delete(ctx, linkID); err != nil {
		return apperrors.New(apperrors.ErrInternalError, "Failed to delete read-along link")
	}
	return nil
}
