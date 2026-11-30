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
	"novelhub/pkg/griddoc"
	"novelhub/pkg/jsonx"
)

type stubGridBookService struct {
	services.BookService
	canRead    bool
	grid       *response.GridDocumentResponse
	gridErr    error
	bookErr    error
	gotSheet   *int
	gotStart   int
	gotLimit   int
}

func (s *stubGridBookService) GetBook(_ context.Context, id string) (*models.BookEntity, error) {
	if s.bookErr != nil {
		return nil, s.bookErr
	}
	return &models.BookEntity{ID: id, Title: "Sample Workbook"}, nil
}

func (s *stubGridBookService) CanReadBook(_ context.Context, _ *models.BookEntity, _ *response.JWTClaims) bool {
	return s.canRead
}

func (s *stubGridBookService) GetSpreadsheet(_ context.Context, _ string, _ string, sheet *int, rowStart int, rowLimit int) (*response.GridDocumentResponse, error) {
	s.gotSheet = sheet
	s.gotStart = rowStart
	s.gotLimit = rowLimit
	if s.gridErr != nil {
		return nil, s.gridErr
	}
	return s.grid, nil
}

func TestReaderControllerGetGrid(t *testing.T) {
	setupApp := func(svc services.BookService) *fiber.App {
		app := fiber.New()
		ctrl := NewReaderController(svc, nil, nil)
		app.Get("/api/v1/reader/:id/grid", ctrl.GetGrid)
		return app
	}

	t.Run("success forwards query window params and returns grid payload", func(t *testing.T) {
		svc := &stubGridBookService{
			canRead: true,
			grid: &response.GridDocumentResponse{
				Title:       "Budget 2025",
				Format:      "xlsx",
				SheetCount:  2,
				ActiveSheet: 1,
				Sheets: []griddoc.RenderSheetSummaryDTO{
					{Index: 0, Name: "Summary", MaxRow: 20, MaxCol: 5},
					{Index: 1, Name: "Details", MaxRow: 5000, MaxCol: 8},
				},
				Sheet: &griddoc.RenderSheetDTO{
					Index:     1,
					Name:      "Details",
					MaxRow:    5000,
					MaxCol:    8,
					RowStart:  100,
					RowCount:  1,
					TotalRows: 5000,
					HasMore:   true,
					Rows: []griddoc.Row{{
						Index: 100,
						Cells: []griddoc.Cell{{Col: 0, Type: griddoc.CellString, Display: "Row 101"}},
					}},
				},
			},
		}
		app := setupApp(svc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/grid?file_id=file-1&sheet=1&row_start=100&row_limit=500", nil)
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
		if svc.gotSheet == nil || *svc.gotSheet != 1 || svc.gotStart != 100 || svc.gotLimit != 500 {
			t.Fatalf("forwarded params = (sheet=%v, start=%d, limit=%d)", svc.gotSheet, svc.gotStart, svc.gotLimit)
		}
		rawBody, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read response: %v", err)
		}
		var env struct {
			Status bool                          `json:"status"`
			Data   response.GridDocumentResponse `json:"data"`
		}
		if err := jsonx.Unmarshal(rawBody, &env); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !env.Status || env.Data.SheetCount != 2 || env.Data.Sheet == nil || !env.Data.Sheet.HasMore {
			t.Fatalf("unexpected envelope: %+v", env)
		}
	})

	t.Run("forbidden when user lacks read permission", func(t *testing.T) {
		svc := &stubGridBookService{canRead: false}
		app := setupApp(svc)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/grid", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("bad request on negative row_start or invalid sheet query", func(t *testing.T) {
		svc := &stubGridBookService{canRead: true}
		app := setupApp(svc)
		cases := []string{
			"/api/v1/reader/book-1/grid?row_start=-5",
			"/api/v1/reader/book-1/grid?row_start=1048577",
			"/api/v1/reader/book-1/grid?sheet=-1",
			"/api/v1/reader/book-1/grid?sheet=256",
			"/api/v1/reader/book-1/grid?row_limit=10001",
			"/api/v1/reader/book-1/grid?sheet=notanint",
		}
		for _, target := range cases {
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, target, nil))
			if err != nil {
				t.Fatalf("app.Test(%s): %v", target, err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("GET %s status = %d, want 400", target, resp.StatusCode)
			}
		}
	})

	t.Run("not found when book does not exist", func(t *testing.T) {
		svc := &stubGridBookService{
			canRead: true,
			bookErr: apperrors.New(apperrors.ErrNotFound, "book not found"),
		}
		app := setupApp(svc)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/reader/missing/grid", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", resp.StatusCode)
		}
	})

	t.Run("default query forwards nil sheet and zero pagination defaults", func(t *testing.T) {
		svc := &stubGridBookService{
			canRead: true,
			grid: &response.GridDocumentResponse{
				Format:     "csv",
				SheetCount: 1,
				Sheets:     []griddoc.RenderSheetSummaryDTO{{Index: 0, Name: "Sheet1", MaxRow: 1, MaxCol: 1}},
			},
		}
		app := setupApp(svc)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/grid", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if svc.gotSheet != nil || svc.gotStart != 0 || svc.gotLimit != 0 {
			t.Fatalf("expected (nil, 0, 0), got (sheet=%v, start=%d, limit=%d)", svc.gotSheet, svc.gotStart, svc.gotLimit)
		}
	})

	t.Run("bad request when spreadsheet parsing fails", func(t *testing.T) {
		svc := &stubGridBookService{
			canRead: true,
			gridErr: apperrors.New(apperrors.ErrBadRequest, "invalid workbook"),
		}
		app := setupApp(svc)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/reader/book-1/grid", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
	})
}
