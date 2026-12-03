package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/constants"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/mailer"
	"novelhub/pkg/worker"
)

type BookRequestService interface {
	Create(ctx context.Context, userID string, req *request.CreateBookRequestDto) (*response.BookRequestResponse, error)
	GetByID(ctx context.Context, id, userID string, canManage bool) (*response.BookRequestResponse, error)
	List(ctx context.Context, userID string, canManage bool, query *request.ListBookRequestsQuery) ([]*response.BookRequestResponse, int64, error)
	Review(ctx context.Context, id, reviewerID string, req *request.UpdateBookRequestStatusDto) (*response.BookRequestResponse, error)
	Delete(ctx context.Context, id, userID string, canManage bool) error
	ExecuteSendRequestEmailJob(ctx context.Context, payloadJSON string) error
	SetWebhookService(wh WebhookService)
}

type sendRequestEmailPayload struct {
	Recipient string `json:"recipient"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
}

type bookRequestService struct {
	repo     repositories.BookRequestRepository
	bookRepo repositories.BookCatalogRepository
	userRepo repositories.UserRepository
	settings SettingsService
	jobQueue *worker.Queue
	webhooks WebhookService
}

func NewBookRequestService(
	repo repositories.BookRequestRepository,
	bookRepo repositories.BookCatalogRepository,
	userRepo repositories.UserRepository,
	settings SettingsService,
	jobQueue *worker.Queue,
) BookRequestService {
	return &bookRequestService{
		repo:     repo,
		bookRepo: bookRepo,
		userRepo: userRepo,
		settings: settings,
		jobQueue: jobQueue,
	}
}

func (s *bookRequestService) SetWebhookService(wh WebhookService) {
	s.webhooks = wh
}

func trimOptionalPtr(ptr *string) *string {
	if ptr == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*ptr)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *bookRequestService) Create(ctx context.Context, userID string, req *request.CreateBookRequestDto) (*response.BookRequestResponse, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, apperrors.New(apperrors.ErrBadRequest, "Title is required")
	}

	entity := &models.BookRequestEntity{
		ID:          uuid.Must(uuid.NewV7()).String(),
		UserID:      userID,
		Title:       title,
		Author:      trimOptionalPtr(req.Author),
		ISBN:        trimOptionalPtr(req.ISBN),
		Series:      trimOptionalPtr(req.Series),
		Language:    trimOptionalPtr(req.Language),
		CoverURL:    trimOptionalPtr(req.CoverURL),
		Description: trimOptionalPtr(req.Description),
		Source:      trimOptionalPtr(req.Source),
		ExternalID:  trimOptionalPtr(req.ExternalID),
		Note:        trimOptionalPtr(req.Note),
		Status:      "pending",
	}

	created, err := s.repo.Create(ctx, entity)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to create book request")
	}

	if s.webhooks != nil {
		s.webhooks.DispatchEvent(ctx, "request.created", buildBookRequestWebhookPayload(created))
	}

	return created.ToResponse(), nil
}

func (s *bookRequestService) GetByID(ctx context.Context, id, userID string, canManage bool) (*response.BookRequestResponse, error) {
	entity, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book request not found")
		}
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to fetch book request")
	}
	if !canManage && entity.UserID != userID {
		return nil, apperrors.New(apperrors.ErrForbidden, "Insufficient permission")
	}
	return entity.ToResponse(), nil
}

func (s *bookRequestService) List(ctx context.Context, userID string, canManage bool, query *request.ListBookRequestsQuery) ([]*response.BookRequestResponse, int64, error) {
	limit := int64(20)
	offset := int64(0)
	var filterUserID, statusFilter, qFilter string

	if query != nil {
		if query.Limit > 0 && query.Limit <= 100 {
			limit = int64(query.Limit)
		}
		if query.Offset >= 0 {
			offset = int64(query.Offset)
		}
		statusFilter = strings.TrimSpace(query.Status)
		qFilter = strings.TrimSpace(query.Query)
		if query.Scope == "all" {
			if !canManage {
				return nil, 0, apperrors.New(apperrors.ErrForbidden, "Insufficient permission")
			}
		} else {
			filterUserID = userID
		}
	} else {
		filterUserID = userID
	}

	items, total, err := s.repo.ListIDsAndCount(ctx, repositories.BookRequestFilter{
		UserID: filterUserID,
		Status: statusFilter,
		Query:  qFilter,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, 0, apperrors.New(apperrors.ErrInternalError, "Failed to list book requests")
	}

	res := make([]*response.BookRequestResponse, len(items))
	for i, item := range items {
		res[i] = item.ToResponse()
	}
	return res, total, nil
}

func (s *bookRequestService) Review(ctx context.Context, id, reviewerID string, req *request.UpdateBookRequestStatusDto) (*response.BookRequestResponse, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book request not found")
		}
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to fetch book request")
	}

	fulfilledBookID := trimOptionalPtr(req.FulfilledBookID)
	if fulfilledBookID != nil && s.bookRepo != nil {
		book, bErr := s.bookRepo.GetBook(ctx, *fulfilledBookID)
		if bErr != nil || book == nil {
			return nil, apperrors.New(apperrors.ErrBadRequest, "Fulfilled book not found")
		}
	}

	adminNote := trimOptionalPtr(req.AdminNote)
	updated, err := s.repo.UpdateStatus(ctx, existing.ID, req.Status, adminNote, fulfilledBookID, &reviewerID)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to update book request")
	}

	if updated.Status != existing.Status {
		eventType := ""
		switch updated.Status {
		case "approved":
			eventType = "request.approved"
		case "fulfilled":
			eventType = "request.fulfilled"
		case "rejected":
			eventType = "request.rejected"
		}
		if eventType != "" {
			if s.webhooks != nil {
				s.webhooks.DispatchEvent(ctx, eventType, buildBookRequestWebhookPayload(updated))
			}
			s.enqueueStatusNotificationEmail(ctx, updated)
		}
	}

	return updated.ToResponse(), nil
}

func (s *bookRequestService) Delete(ctx context.Context, id, userID string, canManage bool) error {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apperrors.New(apperrors.ErrNotFound, "Book request not found")
		}
		return apperrors.New(apperrors.ErrInternalError, "Failed to fetch book request")
	}
	if !canManage {
		if existing.UserID != userID {
			return apperrors.New(apperrors.ErrForbidden, "Insufficient permission")
		}
		if existing.Status != "pending" {
			return apperrors.New(apperrors.ErrBadRequest, "Only pending requests can be deleted")
		}
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return apperrors.New(apperrors.ErrInternalError, "Failed to delete book request")
	}
	return nil
}

func (s *bookRequestService) enqueueStatusNotificationEmail(ctx context.Context, reqEntity *models.BookRequestEntity) {
	if s.settings == nil || reqEntity == nil {
		return
	}
	recipient := strings.TrimSpace(reqEntity.UserEmail)
	if recipient == "" && s.userRepo != nil {
		if user, err := s.userRepo.GetByID(ctx, reqEntity.UserID); err == nil && user != nil {
			recipient = strings.TrimSpace(user.Email)
		}
	}
	if recipient == "" {
		return
	}
	// Check SMTP is configured before enqueuing background email job.
	if _, err := s.settings.SMTP(ctx); err != nil {
		return
	}

	subject := fmt.Sprintf("[NovelHub] Book request update: %s (%s)", reqEntity.Title, reqEntity.Status)
	var body strings.Builder
	fmt.Fprintf(&body, "Hello %s,\n\n", fallbackString(reqEntity.UserName, recipient))
	fmt.Fprintf(&body, "Your book request \"%s\"", reqEntity.Title)
	if reqEntity.Author != nil && *reqEntity.Author != "" {
		fmt.Fprintf(&body, " by %s", *reqEntity.Author)
	}
	fmt.Fprintf(&body, " is now: %s.\n", strings.ToUpper(reqEntity.Status))
	if reqEntity.FulfilledBookTitle != "" {
		fmt.Fprintf(&body, "Added to library: %s\n", reqEntity.FulfilledBookTitle)
	}
	if reqEntity.AdminNote != nil && *reqEntity.AdminNote != "" {
		fmt.Fprintf(&body, "Note from staff: %s\n", *reqEntity.AdminNote)
	}

	payloadStr, err := jsonx.MarshalString(sendRequestEmailPayload{
		Recipient: recipient,
		Subject:   subject,
		Body:      body.String(),
	})
	if err != nil {
		return
	}

	if s.jobQueue != nil {
		if err := s.jobQueue.Enqueue(ctx, worker.Job{
			ID:      uuid.Must(uuid.NewV7()).String(),
			Type:    "send_book_request_email",
			Payload: payloadStr,
		}); err != nil {
			log.Warn().Err(err).Str("request_id", reqEntity.ID).Msg("failed to enqueue request notification email")
		}
		return
	}

	_ = s.ExecuteSendRequestEmailJob(ctx, payloadStr)
}

func (s *bookRequestService) ExecuteSendRequestEmailJob(ctx context.Context, payloadJSON string) error {
	if s.settings == nil {
		return nil
	}
	var payload sendRequestEmailPayload
	if err := jsonx.UnmarshalString(payloadJSON, &payload); err != nil {
		return apperrors.New(apperrors.ErrBadRequest, "Invalid email payload")
	}
	cfg, err := s.settings.SMTP(ctx)
	if err != nil {
		return nil
	}
	return mailer.NewSMTPMailer(cfg).SendEmail(payload.Recipient, payload.Subject, payload.Body, nil)
}

func buildBookRequestWebhookPayload(req *models.BookRequestEntity) map[string]any {
	payload := map[string]any{
		"id":      req.ID,
		"title":   req.Title,
		"status":  req.Status,
		"user_id": req.UserID,
	}
	if req.UserName != "" {
		payload["requester"] = req.UserName
	}
	if req.Author != nil && *req.Author != "" {
		payload["author"] = *req.Author
	}
	if req.Series != nil && *req.Series != "" {
		payload["series"] = *req.Series
	}
	if req.Language != nil && *req.Language != "" {
		payload["language"] = *req.Language
	}
	if req.CoverURL != nil && *req.CoverURL != "" {
		payload["cover_url"] = *req.CoverURL
	}
	if req.Description != nil && *req.Description != "" {
		payload["description"] = *req.Description
	}
	if req.AdminNote != nil && *req.AdminNote != "" {
		payload["admin_note"] = *req.AdminNote
	}
	return payload
}

func fallbackString(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

// Keep reference to PermBookRequestManage in case callers validate via service helper.
var _ = constants.PermBookRequestManage
