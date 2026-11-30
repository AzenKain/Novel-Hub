package controllers

import (
	"context"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/services"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/validator"
)

type KomgaController struct {
	komgaService services.KomgaService
}

func NewKomgaController(komgaService services.KomgaService) *KomgaController {
	return &KomgaController{komgaService: komgaService}
}

func komgaContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

func (ctrl *KomgaController) claims(c fiber.Ctx) (*response.JWTClaims, error) {
	claims, ok := getUserClaims(c)
	if !ok {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "Authentication required")
	}
	return claims, nil
}

func (ctrl *KomgaController) ListSeries(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	dto := &request.KomgaListSeriesQueryDto{Size: 20}
	if errs := validator.ValidateQueryDto(c, dto); errs != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{
			Status: false,
			Errors: errs,
		})
	}

	page := dto.Page
	size := dto.Size
	if size <= 0 || size > 100 {
		size = 20
	}
	if dto.Unpaged {
		size = 100
	}

	res, err := ctrl.komgaService.ListSeries(ctx, dto.Search, page, size, claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) GetSeries(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.GetSeries(ctx, c.Params("seriesId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) ListSeriesBooks(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	books, err := ctrl.komgaService.ListSeriesBooks(ctx, c.Params("seriesId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	count := int64(len(books))
	return c.JSON(response.KomgaPageWrapper[response.KomgaBook]{
		Content:          books,
		Empty:            count == 0,
		First:            true,
		Last:             true,
		Number:           0,
		NumberOfElements: count,
		Size:             count,
		TotalElements:    count,
		TotalPages:       1,
	})
}

func (ctrl *KomgaController) GetBook(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.GetBook(ctx, c.Params("bookId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) ListBookPages(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	zeroBased := c.Query("zero_based") == "true"
	pages, err := ctrl.komgaService.ListBookPages(ctx, c.Params("bookId"), zeroBased, claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(pages)
}

func (ctrl *KomgaController) GetBookPage(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	pageNumber, convErr := strconv.Atoi(c.Params("pageNumber"))
	if convErr != nil {
		return apperrors.HandleError(c, apperrors.New(apperrors.ErrBadRequest, "Invalid page number"))
	}
	zeroBased := c.Query("zero_based") == "true"
	asset, err := ctrl.komgaService.GetBookPage(ctx, c.Params("bookId"), pageNumber, zeroBased, claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	c.Set(fiber.HeaderContentType, asset.ContentType)
	c.Set("Cache-Control", "private, max-age=3600")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(asset.Data)
}

func (ctrl *KomgaController) ListLibraries(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	libs, err := ctrl.komgaService.ListLibraries(ctx, claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(libs)
}

func (ctrl *KomgaController) GetSeriesProgress(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.SeriesProgress(ctx, c.Params("seriesId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) UpdateSeriesProgress(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	var payload response.KomgaReadProgressUpdateV2
	if err := jsonx.Unmarshal(c.Body(), &payload); err != nil {
		return apperrors.HandleError(c, apperrors.New(apperrors.ErrBadRequest, "Invalid read progress payload"))
	}
	if err := ctrl.komgaService.MarkSeriesReadUpTo(ctx, c.Params("seriesId"), payload.LastBookNumberSortRead, claims); err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (ctrl *KomgaController) GetSeriesThumbnail(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	path, err := ctrl.komgaService.SeriesCoverPath(ctx, c.Params("seriesId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return SendLocalFile(c, path)
}

func (ctrl *KomgaController) GetBookThumbnail(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	path, err := ctrl.komgaService.BookCoverPath(ctx, c.Params("bookId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return SendLocalFile(c, path)
}

func (ctrl *KomgaController) GetUserMe(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.GetUserMe(ctx, claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) GetSeriesProgressV1(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.SeriesProgressV1(ctx, c.Params("seriesId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) GetBookReadProgress(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.GetBookReadProgress(ctx, c.Params("bookId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) UpdateBookReadProgress(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	var payload response.KomgaBookReadProgressUpdate
	if err := jsonx.Unmarshal(c.Body(), &payload); err != nil {
		return apperrors.HandleError(c, apperrors.New(apperrors.ErrBadRequest, "Invalid read progress payload"))
	}
	if err := ctrl.komgaService.UpdateBookReadProgress(ctx, c.Params("bookId"), payload.Page, payload.Completed, claims); err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (ctrl *KomgaController) DeleteBookReadProgress(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if err := ctrl.komgaService.DeleteBookReadProgress(ctx, c.Params("bookId"), claims); err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (ctrl *KomgaController) ListReadLists(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	dto := &request.KomgaListBooksQueryDto{Size: 20}
	if errs := validator.ValidateQueryDto(c, dto); errs != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{
			Status: false,
			Errors: errs,
		})
	}
	page := dto.Page
	size := dto.Size
	if size <= 0 || size > 100 {
		size = 20
	}
	res, err := ctrl.komgaService.ListReadLists(ctx, page, size, claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) GetReadList(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	res, err := ctrl.komgaService.GetReadList(ctx, c.Params("readListId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *KomgaController) GetReadListBooks(c fiber.Ctx) error {
	ctx, cancel := komgaContext()
	defer cancel()

	claims, err := ctrl.claims(c)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	books, err := ctrl.komgaService.GetReadListBooks(ctx, c.Params("readListId"), claims)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	count := int64(len(books))
	return c.JSON(response.KomgaPageWrapper[response.KomgaBook]{
		Content:          books,
		Empty:            count == 0,
		First:            true,
		Last:             true,
		Number:           0,
		NumberOfElements: count,
		Size:             count,
		TotalElements:    count,
		TotalPages:       1,
	})
}
