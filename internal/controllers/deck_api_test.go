package controllers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"novelhub/internal/dtos/response"
	"novelhub/internal/models"
	"novelhub/internal/services"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/deckdoc"
	"novelhub/pkg/jsonx"
)

type stubDeckBookService struct {
	services.BookService
	canRead bool
	deck    *response.DeckDocumentResponse
	deckErr error
	bookErr error
}

func (s *stubDeckBookService) GetBook(_ context.Context, id string) (*models.BookEntity, error) {
	if s.bookErr != nil {
		return nil, s.bookErr
	}
	return &models.BookEntity{ID: id, Title: "Sample Deck"}, nil
}

func (s *stubDeckBookService) CanReadBook(_ context.Context, _ *models.BookEntity, _ *response.JWTClaims) bool {
	return s.canRead
}

func (s *stubDeckBookService) GetPresentationDeck(_ context.Context, _ string, _ string) (*response.DeckDocumentResponse, error) {
	if s.deckErr != nil {
		return nil, s.deckErr
	}
	return s.deck, nil
}

func TestReaderControllerGetDeck(t *testing.T) {
	setupApp := func(svc services.BookService) *fiber.App {
		app := fiber.New()
		ctrl := NewReaderController(svc, nil, nil)
		app.Get("/api/v1/reader/:id/deck", ctrl.GetDeck)
		return app
	}

	t.Run("success returns normalized deck payload", func(t *testing.T) {
		svc := &stubDeckBookService{
			canRead: true,
			deck: &response.DeckDocumentResponse{
				Format:        deckdoc.FormatPPTX,
				Metadata:      deckdoc.Metadata{Title: "Quarterly Review"},
				SlideWidthPt:  960,
				SlideHeightPt: 540,
				SlideCount:    1,
				Slides: []deckdoc.Slide{{
					Index:  0,
					Number: 1,
					Title:  "Intro",
				}},
			},
		}
		app := setupApp(svc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/deck?file_id=file-1", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if cc := resp.Header.Get(fiber.HeaderCacheControl); cc != "private, max-age=3600" {
			t.Fatalf("Cache-Control = %q", cc)
		}
		rawBody, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read response: %v", err)
		}
		var env struct {
			Status bool                          `json:"status"`
			Data   response.DeckDocumentResponse `json:"data"`
		}
		if err := jsonx.Unmarshal(rawBody, &env); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !env.Status || env.Data.SlideCount != 1 || env.Data.SlideWidthPt != 960 || env.Data.Slides[0].Title != "Intro" {
			t.Fatalf("unexpected envelope: %+v", env)
		}
	})

	t.Run("forbidden when user lacks read permission", func(t *testing.T) {
		svc := &stubDeckBookService{canRead: false}
		app := setupApp(svc)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/deck", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("bad request when deck parsing fails", func(t *testing.T) {
		svc := &stubDeckBookService{
			canRead: true,
			deckErr: apperrors.New(apperrors.ErrBadRequest, "invalid deck"),
		}
		app := setupApp(svc)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/deck", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
	})
}
